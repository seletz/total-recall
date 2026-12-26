package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/serve"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/version"
	"github.com/seletz/total-recall/internal/worktime"
)

func (e *env) serveCmd() *cobra.Command {
	var socket, listen string
	c := &cobra.Command{
		Use:   "serve",
		Short: "Serve the archive read-only as a web API for local tools (JSON under /v1)",
		Long: `Answer HTTP requests with JSON under /v1 for local tools (a personal
assistant, a status bar): the archive is opened read-only, nothing is ever
written. Listens on a Unix socket with mode 0600, so only this user can
connect: --socket, else [serve] socket, else serve.sock next to the
database. A socket left by a server that is gone is replaced; a running
one is an error.

Only by configuration ([serve] listen and token_file, or --listen) serve
also listens on a loopback address (127.0.0.1:PORT) for clients that
cannot use a socket. Every request there needs the token of token_file
as "Authorization: Bearer <token>" and a Host header naming that
address (or localhost with its port); total-recall serve token writes a
token file.

  GET /v1/health   status, protocol, version, schema, archive_id, revision,
                   timezone, day_start and features (the further endpoints)
  GET /v1/tenants  sessions per tenant, the review list and the unassigned
                   (only with tenants configured: [[tenant]] or tenant in
                   [[account]])
  GET /v1/worktime?tenant=NAME&from=YYYY-MM-DD&to=YYYY-MM-DD
                   the working time of the tenant's sessions per day and
                   project, as stats --worktime --tenant (at most 92 days),
                   with a revision per day

An error is {"error":{"kind":…,"message":…}} with the HTTP status of its
kind: usage 400, not_found 404, method 405, busy and schema 503, internal
500. serve keeps running through maintenance (it reopens the rebuilt
file) and migrations (503 schema until the archive has this binary's
schema). Refusals are logged to the log file and stderr. Stops on
SIGINT/SIGTERM.

  curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/health`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			if socket == "" {
				socket = cfg.ServeSocket()
			}
			log := logfile.New(cfg.LogPath(), e.app.Now)
			logf := func(f string, a ...any) {
				log.Infof(f, a...)
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), f+"\n", a...)
			}
			if listen == "" {
				listen = cfg.Serve.Listen
			}
			token := ""
			if listen != "" {
				if err := serve.LoopbackAddr(listen); err != nil {
					return errKind(ErrKindConfig, err)
				}
				if cfg.Serve.TokenFile == "" {
					return errKind(ErrKindConfig, fmt.Errorf("serve on %s needs serve.token_file (total-recall serve token writes one)", listen))
				}
				if token, err = readToken(cfg.Serve.TokenFile); err != nil {
					return errKind(ErrKindConfig, err)
				}
			}
			st, err := store.OpenReadOnly(cfg.DB)
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			defer func() { _ = st.Close() }()
			opts, err := serveOptions(cfg, st, logf)
			if err != nil {
				return err
			}
			api := serve.New(opts)
			ln, err := serve.ListenUnix(socket)
			if err != nil {
				return err
			}
			servers := []*http.Server{newAPIServer(api.Handler())}
			listeners := []net.Listener{ln}
			where := "unix:" + socket
			if listen != "" {
				tcp, err := net.Listen("tcp", listen)
				if err != nil {
					_ = ln.Close()
					return err
				}
				addr := tcp.Addr().String()
				servers = append(servers, newAPIServer(api.Guard(api.Handler(), token, serve.AllowedHosts(addr))))
				listeners = append(listeners, tcp)
				where += " and http://" + addr + " (token)"
			}
			note := ""
			if w := st.SchemaWarning(); w != "" {
				note = "; " + w + " (until then requests get 503 schema)"
			}
			logf("serve: listening on %s, archive %s (schema v%d)%s", where, cfg.DB, st.Version(), note)

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			errc := make(chan error, len(servers))
			for i, srv := range servers {
				go func() { errc <- srv.Serve(listeners[i]) }()
			}
			var serr error
			select {
			case serr = <-errc:
			case <-ctx.Done():
			}
			shut, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			for _, srv := range servers {
				if err := srv.Shutdown(shut); err != nil && serr == nil {
					serr = err
				}
			}
			if serr != nil && !errors.Is(serr, http.ErrServerClosed) {
				return serr
			}
			logf("serve: stopped")
			return nil
		},
	}
	c.Flags().StringVar(&socket, "socket", "", "Unix socket to listen on (default [serve] socket, else serve.sock next to the database)")
	c.Flags().StringVar(&listen, "listen", "", "also listen on this loopback address with the token of serve.token_file (default [serve] listen)")
	c.AddCommand(e.serveTokenCmd())
	return c
}

// serveOptions are the options of the API for the archive st under cfg;
// tests build the server the same way. The session objects of
// /v1/changes name logins and projects as sessions and stats --by project
// do; /v1/worktime computes as stats --worktime --tenant.
func serveOptions(cfg *config.Config, st *store.Store, logf func(string, ...any)) (serve.Options, error) {
	accounts, _, err := cfg.AccountResolver()
	if err != nil {
		return serve.Options{}, errKind(ErrKindConfig, err)
	}
	projects, err := cfg.ProjectResolver()
	if err != nil {
		return serve.Options{}, errKind(ErrKindConfig, err)
	}
	return serve.Options{Store: st, Version: version.Version, Timezone: cfg.Timezone, DayStart: cfg.DayStart,
		Location: cfg.Location(), DayStartOffset: cfg.DayStartOffset(), Tenants: cfg.HasTenants,
		TenantNames: func() []string { return configuredTenants(cfg) }, ConfigHash: cfg.APIHash(),
		Account:  func(acc, org string) string { return accounts.Resolve(acc, org).Name },
		Projects: serve.CatalogProjects(st, projects),
		Worktime: func(ctx context.Context, tenant string, since, until time.Time) (worktime.Report, worktime.Settings, error) {
			wt, err := ops.Worktime(ctx, st, cfg, since, until, tenant, "")
			return wt.Report, wt.Settings, err
		},
		Logf: logf}, nil
}

// newAPIServer is the HTTP server of serve with its time limits.
func newAPIServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

func (e *env) serveTokenCmd() *cobra.Command {
	var tokenFile string
	c := &cobra.Command{
		Use:   "token",
		Short: "Write a random token for serve on a loopback address (serve.token_file, mode 0600)",
		Long: `Write a random token to --token-file, else serve.token_file, with mode
0600; an existing file is never replaced (remove it to rotate, then
restart serve). A client on [serve] listen sends it as
"Authorization: Bearer <token>". The token is not printed.`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			if tokenFile == "" {
				tokenFile = cfg.Serve.TokenFile
			}
			if tokenFile == "" {
				return usagef("name the file: --token-file, or serve.token_file in the config")
			}
			tok, err := central.NewToken()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(tokenFile), 0o700); err != nil {
				return err
			}
			if err := writeTokenFile(tokenFile, tok); err != nil {
				if errors.Is(err, fs.ErrExist) {
					return errKind(ErrKindConflict, fmt.Errorf("%s exists; remove it to write a new token", tokenFile))
				}
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "token written to %s (mode 0600)\n", tokenFile)
			return nil
		},
	}
	c.Flags().StringVar(&tokenFile, "token-file", "", "file to write (default serve.token_file)")
	return c
}
