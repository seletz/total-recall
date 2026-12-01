package cli

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
)

// hookPushTimeout bounds a push after a hook; the rest follows with the
// next hook.
const hookPushTimeout = 20 * time.Second

// PushJSON is the output of `push --json`.
type PushJSON struct {
	Target  string              `json:"target"`
	Skipped string              `json:"skipped,omitempty"`
	Summary central.PushSummary `json:"summary"`
	// AckedEvents, AckedMeta and AckedMemory are the acknowledged
	// position after the push (highest seq per table).
	AckedEvents int64 `json:"acked_events"`
	AckedMeta   int64 `json:"acked_meta"`
	AckedMemory int64 `json:"acked_memory"`
}

// readToken reads the host token from path: the file must not be
// readable by group or others; surrounding white space is dropped. The
// token itself never appears in an error.
func readToken(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("no central.token_file")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("token file: %w", err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("token file %s has mode %04o; it must be readable by its owner only (chmod 600)", path, fi.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("token file: %w", err)
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" {
		return "", fmt.Errorf("token file %s is empty", path)
	}
	return tok, nil
}

// pushTarget builds the transport for target (cfg.Central.URL unless
// overridden): HTTPS with the token, or a directory of changeset files.
func pushTarget(cfg *config.Config, target, host, archiveID string) (central.Transport, error) {
	if dir, ok := strings.CutPrefix(target, "file://"); ok || filepath.IsAbs(target) {
		if !ok {
			dir = target
		}
		return &central.Dir{Path: dir, Host: host, ArchiveID: archiveID}, nil
	}
	if !strings.HasPrefix(target, "https://") && !strings.HasPrefix(target, "http://") {
		return nil, usagef("push target %q: use https://host:port or an absolute directory", target)
	}
	tok, err := readToken(cfg.Central.TokenFile)
	if err != nil {
		return nil, errKind(ErrKindConfig, err)
	}
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 10 * time.Second}
	if cfg.Central.CA != "" {
		pem, err := os.ReadFile(cfg.Central.CA)
		if err != nil {
			return nil, errKind(ErrKindConfig, fmt.Errorf("central.ca: %w", err))
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errKind(ErrKindConfig, fmt.Errorf("central.ca %s: no PEM certificate", cfg.Central.CA))
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	return &central.Client{URL: target, Token: tok, HTTP: &http.Client{Transport: tr, Timeout: 2 * time.Minute}}, nil
}

// pushRun is one push of the archive st to target with the state file
// and lock next to the archive. hook makes it the push of a hook: it
// skips while the backoff runs and sends no heartbeat.
type pushRun struct {
	cfg    *config.Config
	st     *store.Store
	target string
	batch  int
	hook   bool
	now    func() time.Time
}

// errPushBusy: another push of the archive runs.
var errPushBusy = errors.New("another push is running")

// errPushBackoff: a hook skipped the push while the backoff runs.
var errPushBackoff = errors.New("waiting after failed pushes")

func (p pushRun) run(ctx context.Context) (PushJSON, error) {
	out := PushJSON{Target: p.target}
	a, err := p.st.Archive(ctx)
	if err != nil {
		return out, err
	}
	if a.ID == "" {
		return out, errKind(ErrKindDB, fmt.Errorf("the archive has no ID (schema before v%d): run `total-recall migrate`", store.ArchiveVersion))
	}
	dir := filepath.Dir(p.cfg.DB)
	unlock, ok, err := central.Lock(ops.LockDir(p.cfg), a.ID)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, errPushBusy
	}
	defer unlock()
	// The state lives in the archive (push_state). A push before schema
	// v13 kept it in a file next to the archive: take it over, and remove
	// the file only once a push succeeded, so nothing is lost.
	legacy := central.StatePath(dir, a.ID, p.target)
	state, ok, err := p.st.PushState(ctx, p.target)
	if err != nil {
		return out, errKind(ErrKindDB, err)
	}
	if !ok {
		if st, found, err := central.LoadLegacyState(legacy); err != nil {
			return out, err
		} else if found {
			state = st
		}
	}
	if p.hook && !central.Due(state, p.now()) {
		out.Skipped = errPushBackoff.Error()
		return out, errPushBackoff
	}
	host := cmpOr(a.Host, p.cfg.Host)
	tr, err := pushTarget(p.cfg, p.target, host, a.ID)
	if err != nil {
		return out, err
	}
	state.Target, state.ArchiveID, state.LastAttempt = p.target, a.ID, p.now()
	save := func(s central.State) error { return p.st.SavePushState(ctx, s) }
	sum, perr := central.Push(ctx, p.st, tr, &state, central.PushOptions{Batch: p.batch, Heartbeat: !p.hook, Save: save})
	out.Summary = sum
	if perr != nil {
		state.Failures++
		state.LastError = perr.Error()
	} else {
		state.Failures, state.LastError, state.LastPush = 0, "", p.now()
	}
	out.AckedEvents, out.AckedMeta, out.AckedMemory = state.Sync.Events, state.Sync.Meta, state.Sync.Memory
	if err := save(state); err != nil && perr == nil {
		return out, err
	}
	// The state is in the archive now (taken over from the file on the
	// first attempt); the file goes once a push succeeded.
	if perr == nil {
		if err := os.Remove(legacy); err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
	}
	return out, perr
}

func (e *env) pushCmd() *cobra.Command {
	var of outputFlags
	var to string
	var batch int
	c := &cobra.Command{
		Use:    "push",
		Short:  "Deliver what is new in this archive to the central archive of the pool (experimental)",
		Hidden: true,
		Long: `Deliver what is new in this archive since the last acknowledged push
to the receiver of the pool ([central] url, or --to): over HTTPS with this
host's token ([central] token_file, mode 0600), or as changeset files into
a directory (file transport, for a host without a network path; carry the
files to the central host and read them with receive import).

The local archive is the buffer: a push that fails leaves the position at
the last acknowledged changeset, and the next push delivers the rest. The
first push delivers the whole archive in batches. With [central] push =
"hook" the hooks push in the background after every ingest.

Experimental: set TOTAL_RECALL_EXPERIMENTAL=sync.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		if err := e.requireSync(); err != nil {
			return err
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		if to == "" {
			if cfg.Central.Push == "off" {
				return usagef("the live sync is off: set [central] push = \"manual\" or \"hook\" and url, or pass --to")
			}
			to = cfg.Central.URL
		}
		if to == "" {
			return usagef("no target: set [central] url or pass --to")
		}
		log := logfile.New(cfg.LogPath(), e.app.Now)
		// Read-write: the acknowledged position is kept in the archive.
		st, err := ops.OpenWrite(cfg, log)
		if err != nil {
			return errKind(ErrKindDB, err)
		}
		defer func() { _ = st.Close() }()
		res, err := pushRun{cfg: cfg, st: st, target: to, batch: batch, now: e.app.Now}.run(cmd.Context())
		logPush(log, "push", res, err)
		if err != nil {
			if errors.Is(err, central.ErrUnauthorized) || errors.Is(err, central.ErrSchemaTooNew) {
				return errKind(ErrKindConflict, err)
			}
			return err
		}
		if o.format.IsJSON() {
			return o.object(res)
		}
		s := res.Summary
		return o.table([]string{"", "SENT"}, [][]string{
			{"target", res.Target},
			{"changesets", strconv.Itoa(s.Changesets)},
			{"sessions", strconv.Itoa(s.Sessions)},
			{"events", strconv.Itoa(s.Events)},
			{"meta records", strconv.Itoa(s.Meta)},
			{"memory versions", strconv.Itoa(s.Memory)},
			{"blobs", fmt.Sprintf("%d (%s)", s.BlobsSent, sizeLabel(s.BlobBytes))},
			{"new centrally", fmt.Sprintf("%d events, %d sessions", s.Received.Events, s.Received.Sessions)},
		})
	})
	of.register(c)
	c.Flags().StringVar(&to, "to", "", "target: https://host:port or a directory (default [central] url)")
	c.Flags().IntVar(&batch, "batch", central.DefaultBatch, "events per changeset")
	return c
}

// logPush writes one line about a push to the log; the token never
// appears in it.
func logPush(log *logfile.Logger, who string, res PushJSON, err error) {
	s := res.Summary
	switch {
	case errors.Is(err, errPushBusy), errors.Is(err, errPushBackoff):
		log.Infof("%s %s: skipped: %v", who, res.Target, err)
	case err != nil:
		log.Errorf("%s %s: %v (after %d changesets, %d events)", who, res.Target, err, s.Changesets, s.Events)
	case s.Changesets > 0:
		log.Infof("%s %s: %d changesets, %d events, %d meta records, %d memory versions, %d blobs", who, res.Target,
			s.Changesets, s.Events, s.Meta, s.Memory, s.BlobsSent)
	}
}

// hookPush pushes after a hook when the live sync is on and set to
// "hook": only in the detached child (the hook itself has returned to
// the harness long before), after the ingest, bounded by
// hookPushTimeout; every failure goes to the log only. Without the
// experimental feature or with another push mode nothing happens: no
// network, no lock.
func (e *env) hookPush(ctx context.Context, cfg *config.Config, st *store.Store, log *logfile.Logger, event string) {
	if !e.g.detachedChild || !e.experimental("sync") || cfg.Central.Push != "hook" || cfg.Central.URL == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, hookPushTimeout)
	defer cancel()
	res, err := pushRun{cfg: cfg, st: st, target: cfg.Central.URL, hook: true, now: e.app.Now}.run(ctx)
	logPush(log, "hook "+event+": push", res, err)
}
