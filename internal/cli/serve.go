package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/serve"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/version"
)

func (e *env) serveCmd() *cobra.Command {
	var socket string
	c := &cobra.Command{
		Use:   "serve",
		Short: "Serve the archive read-only as a web API for local tools (JSON under /v1)",
		Long: `Answer HTTP requests with JSON under /v1 for local tools (a personal
assistant, a status bar): the archive is opened read-only, nothing is ever
written. Listens on a Unix socket with mode 0600, so only this user can
connect: --socket, else [serve] socket, else serve.sock next to the
database. A socket left by a server that is gone is replaced; a running
one is an error.

  GET /v1/health   status, protocol, version, schema, archive_id, revision,
                   timezone, day_start and features (the further endpoints)
  GET /v1/tenants  sessions per tenant, the review list and the unassigned
                   (only with tenants configured: [[tenant]] or tenant in
                   [[account]])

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
			st, err := store.OpenReadOnly(cfg.DB)
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			defer func() { _ = st.Close() }()
			ln, err := serve.ListenUnix(socket)
			if err != nil {
				return err
			}
			srv := &http.Server{
				Handler: serve.New(serve.Options{Store: st, Version: version.Version, Timezone: cfg.Timezone, DayStart: cfg.DayStart,
					Tenants: cfg.HasTenants, Logf: logf}).Handler(),
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       30 * time.Second,
				WriteTimeout:      5 * time.Minute,
				IdleTimeout:       2 * time.Minute,
				MaxHeaderBytes:    64 << 10,
			}
			note := ""
			if w := st.SchemaWarning(); w != "" {
				note = "; " + w + " (until then requests get 503 schema)"
			}
			logf("serve: listening on unix:%s, archive %s (schema v%d)%s", socket, cfg.DB, st.Version(), note)

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			errc := make(chan error, 1)
			go func() { errc <- srv.Serve(ln) }()
			select {
			case err := <-errc:
				return err
			case <-ctx.Done():
			}
			shut, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := srv.Shutdown(shut); err != nil {
				return err
			}
			if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			logf("serve: stopped")
			return nil
		},
	}
	c.Flags().StringVar(&socket, "socket", "", "Unix socket to listen on (default [serve] socket, else serve.sock next to the database)")
	return c
}
