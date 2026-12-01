package cli

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
)

// ExperimentalEnv names the environment variable that switches on
// experimental features: a comma-separated list. "sync" enables the
// live sync of a pool (receive, push) until it is released.
const ExperimentalEnv = "TOTAL_RECALL_EXPERIMENTAL"

// experimental reports whether feature is switched on in ExperimentalEnv.
func (e *env) experimental(feature string) bool {
	return slices.Contains(strings.Split(e.app.Getenv(ExperimentalEnv), ","), feature)
}

// requireSync refuses a live-sync command unless the feature is on.
func (e *env) requireSync() error {
	if !e.experimental("sync") {
		return usagef("the live sync is experimental: set %s=sync to use it", ExperimentalEnv)
	}
	return nil
}

// defaultHostsFile is the hosts file of the receiver: next to the
// default config file.
func (e *env) defaultHostsFile() string {
	home := e.app.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(filepath.Dir(config.DefaultPath(home, e.app.Getenv)), "hosts")
}

// hostsCache reads the hosts file again when its size or mtime changed,
// so a host added, removed or rotated takes effect without a restart. A
// file that cannot be read keeps the last good list (logged).
type hostsCache struct {
	path string
	logf func(string, ...any)
	mu   sync.Mutex
	size int64
	mod  time.Time
	cur  central.Hosts
}

func (h *hostsCache) load() (central.Hosts, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fi, err := os.Stat(h.path)
	if err != nil {
		return h.cur, err
	}
	if h.cur != nil && fi.Size() == h.size && fi.ModTime().Equal(h.mod) {
		return h.cur, nil
	}
	hs, err := central.ReadHosts(h.path)
	if err != nil {
		return h.cur, err
	}
	h.cur, h.size, h.mod = hs, fi.Size(), fi.ModTime()
	return hs, nil
}

func (h *hostsCache) get() central.Hosts {
	hs, err := h.load()
	if err != nil {
		h.logf("receive: hosts file %s: %v (keeping %d hosts)", h.path, err, len(hs))
	}
	return hs
}

func (e *env) receiveCmd() *cobra.Command {
	var listen, hostsFile, cert, key string
	var noTLS bool
	var maxBody int64
	c := &cobra.Command{
		Use:    "receive",
		Short:  "Receive the archives of a pool of hosts into this (central) archive (experimental)",
		Hidden: true,
		Long: `Run the receiver of the live sync on the central host: hosts deliver
what is new in their local archives (total-recall push), and receive writes
it into the archive (--db / config db) under the host name the token stands
for. Tokens are listed as SHA-256 hashes in the hosts file, one
"<host> <sha256>" per line; a change takes effect without a restart.

Serves HTTPS with --tls-cert and --tls-key; --no-tls serves plain HTTP for
a TLS proxy in front (then listen on a loopback address). GET /v1/health
answers without a token. Deliveries are logged to the log file. Stops on
SIGINT/SIGTERM after the running deliveries.

Experimental: set TOTAL_RECALL_EXPERIMENTAL=sync.`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := e.requireSync(); err != nil {
				return err
			}
			if noTLS == (cert != "" || key != "") || (cert == "") != (key == "") {
				return usagef("pass --tls-cert and --tls-key, or --no-tls behind a TLS proxy")
			}
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			if hostsFile == "" {
				hostsFile = e.defaultHostsFile()
			}
			log := logfile.New(cfg.LogPath(), e.app.Now)
			logf := func(f string, a ...any) {
				log.Infof(f, a...)
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), f+"\n", a...)
			}
			hosts := &hostsCache{path: hostsFile, logf: logf}
			hs, err := hosts.load()
			if err != nil {
				return errKind(ErrKindConfig, fmt.Errorf("hosts file: %w", err))
			}
			st, err := ops.OpenWrite(cfg, log)
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			defer func() { _ = st.Close() }()

			var tlsCfg *tls.Config
			if !noTLS {
				pair, err := tls.LoadX509KeyPair(cert, key)
				if err != nil {
					return errKind(ErrKindConfig, fmt.Errorf("TLS: %w", err))
				}
				tlsCfg = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
			}
			ln, err := net.Listen("tcp", listen)
			if err != nil {
				return err
			}
			srv := &http.Server{
				Handler:           (&central.Server{Store: st, Hosts: hosts.get, MaxBody: maxBody, Logf: logf}).Handler(),
				TLSConfig:         tlsCfg,
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       5 * time.Minute,
				WriteTimeout:      5 * time.Minute,
				IdleTimeout:       2 * time.Minute,
				MaxHeaderBytes:    64 << 10,
			}
			scheme := "https"
			if noTLS {
				scheme = "http"
			}
			logf("receive: listening on %s://%s for %d hosts, archive %s (schema v%d)", scheme, ln.Addr(), len(hs), cfg.DB, st.Version())

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			errc := make(chan error, 1)
			go func() {
				if noTLS {
					errc <- srv.Serve(ln)
				} else {
					errc <- srv.ServeTLS(ln, "", "")
				}
			}()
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
			logf("receive: stopped")
			return nil
		},
	}
	c.Flags().StringVar(&listen, "listen", "127.0.0.1:8787", "address to listen on")
	c.Flags().StringVar(&hostsFile, "hosts", "", "hosts file with the token hashes (default hosts next to the config file)")
	c.Flags().StringVar(&cert, "tls-cert", "", "TLS certificate (PEM)")
	c.Flags().StringVar(&key, "tls-key", "", "TLS key (PEM)")
	c.Flags().BoolVar(&noTLS, "no-tls", false, "serve plain HTTP (only behind a TLS proxy)")
	c.Flags().Int64Var(&maxBody, "max-body", central.DefaultMaxBody, "largest compressed delivery in bytes")
	return c
}
