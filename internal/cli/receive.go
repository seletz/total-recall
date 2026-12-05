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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/redact"
	"github.com/seletz/total-recall/internal/store"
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

// centralRules are the central archive's own rules for deliveries:
// --redact applies the [redact] rules of this config (also with
// redact.enabled = false), --refuse-binary leaves out binary blobs.
type centralRules struct {
	redact, refuseBinary bool
}

func (r *centralRules) register(c *cobra.Command) {
	c.Flags().BoolVar(&r.redact, "redact", false, "apply this host's [redact] rules to every delivery on top of the sender's")
	c.Flags().BoolVar(&r.refuseBinary, "refuse-binary", false, "do not store binary blobs (images, PDFs, binary files) that no redaction can mask")
}

func (r centralRules) options(cfg *config.Config) (store.ImportOptions, error) {
	opts := store.ImportOptions{RefuseBinary: r.refuseBinary}
	if r.redact {
		red, err := redact.New(redact.Options{ExtraPatterns: cfg.Redact.ExtraPatterns, Allow: cfg.Redact.Allow})
		if err != nil {
			return opts, errKind(ErrKindConfig, err)
		}
		opts.Redact = red
	}
	return opts, nil
}

// hostsPath is the hosts file: flag, else the default.
func (e *env) hostsPath(flag string) string {
	if flag != "" {
		return flag
	}
	return e.defaultHostsFile()
}

// hostsCache reads the hosts file again when its size or mtime changed,
// so a host added, removed or rotated takes effect without a restart. A
// file that cannot be read keeps the last good list (logged).
type hostsCache struct {
	path string
	logf func(string, ...any)
	mu   sync.Mutex
	fi   os.FileInfo
	cur  central.Hosts
}

func (h *hostsCache) load() (central.Hosts, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fi, err := os.Stat(h.path)
	if err != nil {
		return h.cur, err
	}
	// A host command replaces the file (rename), so a new file identity
	// is a change even within the same mtime and size.
	if h.cur != nil && os.SameFile(fi, h.fi) && fi.Size() == h.fi.Size() && fi.ModTime().Equal(h.fi.ModTime()) {
		return h.cur, nil
	}
	hs, err := central.ReadHosts(h.path)
	if err != nil {
		return h.cur, err
	}
	h.cur, h.fi = hs, fi
	return hs, nil
}

func (h *hostsCache) get() central.Hosts {
	hs, err := h.load()
	if err != nil {
		h.logf("receive: hosts file %s: %v (keeping %s)", h.path, err, plural(len(hs), "host"))
	}
	return hs
}

func (e *env) receiveCmd() *cobra.Command {
	var listen, cert, key string
	hostsFile := new(string)
	var noTLS bool
	var cr centralRules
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
			hostsPath := e.hostsPath(*hostsFile)
			log := logfile.New(cfg.LogPath(), e.app.Now)
			logf := func(f string, a ...any) {
				log.Infof(f, a...)
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), f+"\n", a...)
			}
			hosts := &hostsCache{path: hostsPath, logf: logf}
			hs, err := hosts.load()
			if err != nil {
				return errKind(ErrKindConfig, fmt.Errorf("hosts file: %w", err))
			}
			st, err := ops.OpenWrite(cfg, log)
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			defer func() { _ = st.Close() }()

			// After every import: the inputs another session sent, across
			// hosts, in the imported time range (#437).
			rules, err := cr.options(cfg)
			if err != nil {
				return err
			}
			deps, err := ops.Deps(cfg, st, log)
			if err != nil {
				return errKind(ErrKindConfig, err)
			}
			reclassify := func(ctx context.Context, _ string, res store.ImportResult) (int, error) {
				from, err1 := time.Parse(time.RFC3339Nano, res.From)
				to, err2 := time.Parse(time.RFC3339Nano, res.To)
				if err1 != nil || err2 != nil {
					return 0, nil
				}
				return ingest.MarkDispatched(ctx, deps, from, to)
			}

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
				Handler:           (&central.Server{Store: st, Hosts: hosts.get, MaxBody: maxBody, Logf: logf, AfterImport: reclassify, Import: rules}).Handler(),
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
			logf("receive: listening on %s://%s for %s, archive %s (schema v%d)", scheme, ln.Addr(), plural(len(hs), "host"), cfg.DB, st.Version())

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
	c.PersistentFlags().StringVar(hostsFile, "hosts", "", "hosts file with the token hashes (default hosts next to the config file)")
	c.Flags().StringVar(&cert, "tls-cert", "", "TLS certificate (PEM)")
	c.Flags().StringVar(&key, "tls-key", "", "TLS key (PEM)")
	c.Flags().BoolVar(&noTLS, "no-tls", false, "serve plain HTTP (only behind a TLS proxy)")
	cr.register(c)
	c.Flags().Int64Var(&maxBody, "max-body", central.DefaultMaxBody, "largest compressed delivery in bytes")
	c.AddCommand(e.receiveImportCmd(), e.receiveHostCmd(hostsFile))
	return c
}

// ReceiveImportJSON is the output of `receive import --json`.
type ReceiveImportJSON struct {
	Files    []ReceiveImportFile `json:"files"`
	Received store.ImportResult  `json:"received"`
}

// ReceiveImportFile is one changeset file read by `receive import`.
type ReceiveImportFile struct {
	File     string             `json:"file"`
	Host     string             `json:"host"`
	Received store.ImportResult `json:"received"`
}

func (e *env) receiveImportCmd() *cobra.Command {
	var of outputFlags
	var host string
	var cr centralRules
	c := &cobra.Command{
		Use:   "import PATH...",
		Short: "Read changeset files of the file transport into this (central) archive (experimental)",
		Long: `Read the changeset files a host wrote with push --to DIR (file transport)
into the archive, in the order of their names; a directory stands for the
changeset files in it. Each file names its host; --host refuses files of
another host. Reading a file twice changes nothing.

Experimental: set TOTAL_RECALL_EXPERIMENTAL=sync.`,
		Args: usageArgs(cobra.MinimumNArgs(1)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		if err := e.requireSync(); err != nil {
			return err
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		var files []string
		for _, a := range args {
			fi, err := os.Stat(a)
			if err != nil {
				return err
			}
			if !fi.IsDir() {
				files = append(files, a)
				continue
			}
			fs, err := central.ChangesetFiles(a)
			if err != nil {
				return err
			}
			files = append(files, fs...)
		}
		log := logfile.New(cfg.LogPath(), e.app.Now)
		st, err := ops.OpenWrite(cfg, log)
		if err != nil {
			return errKind(ErrKindDB, err)
		}
		defer func() { _ = st.Close() }()
		rules, err := cr.options(cfg)
		if err != nil {
			return err
		}
		deps, err := ops.Deps(cfg, st, log)
		if err != nil {
			return errKind(ErrKindConfig, err)
		}
		out := ReceiveImportJSON{Files: []ReceiveImportFile{}}
		for _, f := range files {
			h, res, err := central.ImportFile(cmd.Context(), st, f, host, 0, rules)
			if err != nil {
				log.Errorf("receive import %s: %v", f, err)
				return err
			}
			if res.Events+res.Updated > 0 {
				from, _ := time.Parse(time.RFC3339Nano, res.From)
				to, _ := time.Parse(time.RFC3339Nano, res.To)
				if n, err := ingest.MarkDispatched(cmd.Context(), deps, from, to); err != nil {
					log.Errorf("receive import %s: reclassify: %v", f, err)
				} else if n > 0 {
					log.Infof("receive import %s: %d inputs reclassified", f, n)
				}
			}
			log.Infof("receive import %s: %s: %d sessions, %d events, %d meta records, %d memory versions, %d blobs new",
				f, h, res.Sessions, res.Events, res.Meta, res.Memory, res.Blobs)
			out.Files = append(out.Files, ReceiveImportFile{File: f, Host: h, Received: res})
			out.Received.Add(res)
		}
		if o.format.IsJSON() {
			return o.object(out)
		}
		rows := make([][]string, 0, len(out.Files))
		for _, f := range out.Files {
			rows = append(rows, []string{filepath.Base(f.File), f.Host, strconv.Itoa(f.Received.Sessions), strconv.Itoa(f.Received.Events), strconv.Itoa(f.Received.Blobs)})
		}
		return o.table([]string{"FILE", "HOST", "NEW SESSIONS", "NEW EVENTS", "NEW BLOBS"}, rows)
	})
	of.register(c)
	c.Flags().StringVar(&host, "host", "", "only accept files of this host")
	cr.register(c)
	return c
}
