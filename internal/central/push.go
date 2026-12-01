package central

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/seletz/total-recall/internal/store"
)

// Transport delivers changesets: over HTTPS (Client) or as files into a
// directory (Dir) for a host without a network path to the central.
type Transport interface {
	// Missing returns the hashes of the blobs the central archive lacks
	// and wants.
	Missing(ctx context.Context, blobs []store.SyncBlob) ([]string, error)
	// Send delivers one changeset; it returns when the central archive
	// has it (HTTPS) or the file is complete (Dir).
	Send(ctx context.Context, cs store.Changeset) (store.ImportResult, error)
}

// DefaultBatch is the number of events (and meta records, and memory
// versions) per changeset.
const DefaultBatch = 2000

// State is what a host knows about its deliveries to one target: the
// acknowledged position (store.SyncState) and the outcome of the last
// attempts, for the backoff of the hooks and for status.
type State struct {
	Target    string          `json:"target"`
	ArchiveID string          `json:"archive_id"`
	Sync      store.SyncState `json:"sync"`
	// LastPush is the end of the last successful push, LastAttempt the
	// start of the last one; LastError and Failures describe the
	// unsuccessful ones since.
	LastPush    time.Time `json:"last_push,omitzero"`
	LastAttempt time.Time `json:"last_attempt,omitzero"`
	LastError   string    `json:"last_error,omitempty"`
	Failures    int       `json:"failures,omitempty"`
}

// StatePath is where a host keeps its state for target: in dir (next to
// the archive), one file per archive and target, so two archives in one
// directory never share it.
func StatePath(dir, archiveID, target string) string {
	h := sha256.Sum256([]byte(archiveID + "\x00" + target))
	return filepath.Join(dir, "push-"+hex.EncodeToString(h[:6])+".json")
}

// LoadState reads a state file; a missing file is the empty state.
func LoadState(path string) (State, error) {
	var st State
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, fmt.Errorf("central: state %s: %w", path, err)
	}
	return st, nil
}

// SaveState writes a state file atomically.
func SaveState(path string, st State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Backoff is how long the hooks wait after failures before they try
// again: 1 minute after the first, doubling, at most an hour. A manual
// push never waits.
func Backoff(failures int) time.Duration {
	if failures <= 0 {
		return 0
	}
	d := time.Minute
	for i := 1; i < failures && d < time.Hour; i++ {
		d *= 2
	}
	return min(d, time.Hour)
}

// Due reports whether a hook may push at now after the failures in st.
func (st State) Due(now time.Time) bool {
	return st.Failures == 0 || !now.Before(st.LastAttempt.Add(Backoff(st.Failures)))
}

// Lock takes the push lock of the archive (a non-blocking flock in dir):
// one push at a time; ok is false when another one runs.
func Lock(dir, archiveID string) (unlock func(), ok bool, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "push-"+archiveID+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true, nil
}

// PushOptions tune Push.
type PushOptions struct {
	// Batch is the number of rows per table and changeset (default
	// DefaultBatch).
	Batch int
	// MaxBlobBytes bounds the stored blob data of one changeset (default
	// a quarter of DefaultMaxBody); more go ahead in changesets of their
	// own.
	MaxBlobBytes int64
	// Heartbeat sends one empty changeset when nothing is new: it checks
	// the token and tells the central archive the host is alive.
	Heartbeat bool
	// Save is called with the state after every acknowledged changeset.
	Save func(State) error
}

// PushSummary is what Push delivered.
type PushSummary struct {
	Changesets int                `json:"changesets"`
	Events     int                `json:"events"`
	Meta       int                `json:"meta"`
	Memory     int                `json:"memory"`
	Sessions   int                `json:"sessions"`
	BlobsSent  int                `json:"blobs_sent"`
	BlobBytes  int64              `json:"blob_bytes"`
	Received   store.ImportResult `json:"received"`
}

// Push delivers everything new in the archive since st.Sync, in batches,
// and advances st.Sync after every acknowledged changeset (saving it with
// opts.Save). A failure leaves st at the last acknowledged changeset; the
// next push resumes there, and a changeset delivered twice changes
// nothing on the central archive.
func Push(ctx context.Context, a *store.Store, tr Transport, st *State, opts PushOptions) (PushSummary, error) {
	var sum PushSummary
	if opts.Batch <= 0 {
		opts.Batch = DefaultBatch
	}
	if opts.MaxBlobBytes <= 0 {
		opts.MaxBlobBytes = DefaultMaxBody / 4
	}
	save := func() error {
		if opts.Save == nil {
			return nil
		}
		return opts.Save(*st)
	}
	for {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		cs, err := a.Export(ctx, st.Sync, opts.Batch)
		if err != nil {
			return sum, err
		}
		if cs.Done(st.Sync) {
			if sum.Changesets == 0 && opts.Heartbeat {
				if _, err := tr.Send(ctx, cs); err != nil {
					return sum, err
				}
				sum.Changesets++
			}
			return sum, nil
		}
		if cs.Empty() {
			// A pass of changes ended without rows: only the state moves.
			st.Sync.Commit(cs)
			if err := save(); err != nil {
				return sum, fmt.Errorf("central: save state: %w", err)
			}
			continue
		}
		need, err := tr.Missing(ctx, cs.Blobs)
		if err != nil {
			return sum, err
		}
		// Blobs the central archive lacks go ahead in changesets of their
		// own, at most MaxBlobBytes each; the rows follow with the links.
		if err := sendBlobs(ctx, a, tr, cs, need, opts.MaxBlobBytes, &sum); err != nil {
			return sum, err
		}
		res, err := tr.Send(ctx, cs)
		if err != nil {
			return sum, err
		}
		sum.Changesets++
		sum.Events += len(cs.Events)
		sum.Meta += len(cs.Meta)
		sum.Memory += len(cs.Memory)
		sum.Sessions += len(cs.Sessions)
		sum.Received.Add(res)
		st.Sync.Commit(cs)
		if err := save(); err != nil {
			return sum, fmt.Errorf("central: save state: %w", err)
		}
	}
}

func sendBlobs(ctx context.Context, a *store.Store, tr Transport, cs store.Changeset, need []string, limit int64, sum *PushSummary) error {
	if len(need) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, h := range need {
		want[h] = true
	}
	var group []store.SyncBlob
	var size int64
	flush := func() error {
		if len(group) == 0 {
			return nil
		}
		res, err := tr.Send(ctx, store.Changeset{Schema: cs.Schema, Blobs: group})
		if err != nil {
			return err
		}
		sum.Changesets++
		sum.Received.Add(res)
		group, size = nil, 0
		return nil
	}
	for _, b := range cs.Blobs {
		if !want[b.SHA256] {
			continue
		}
		one := store.Changeset{Blobs: []store.SyncBlob{b}}
		if err := a.FillBlobs(ctx, &one, nil); err != nil {
			return err
		}
		fb := one.Blobs[0]
		if size > 0 && size+int64(len(fb.Data)) > limit {
			if err := flush(); err != nil {
				return err
			}
		}
		group = append(group, fb)
		size += int64(len(fb.Data))
		sum.BlobsSent++
		sum.BlobBytes += int64(len(fb.Data))
	}
	return flush()
}

// Dir is the file transport: every changeset becomes a file in the
// directory, to be carried to the central archive and read there with
// ImportFile. Missing asks for every blob (the directory cannot know
// what the central archive holds; the import skips what it has).
type Dir struct {
	Path      string
	Host      string
	ArchiveID string
	// Now names the files; default time.Now.
	Now func() time.Time
	n   int
}

// FileExt is the extension of a changeset file.
const FileExt = ".changeset.zst"

// fileEnvelope is the content of a changeset file.
type fileEnvelope struct {
	Protocol  int             `json:"protocol"`
	Host      string          `json:"host"`
	ArchiveID string          `json:"archive_id"`
	Changeset store.Changeset `json:"changeset"`
}

// Missing returns all hashes.
func (d *Dir) Missing(_ context.Context, blobs []store.SyncBlob) ([]string, error) {
	out := make([]string, len(blobs))
	for i, b := range blobs {
		out[i] = b.SHA256
	}
	return out, nil
}

// Send writes cs as a new file, complete or not at all; an empty
// changeset is not written.
func (d *Dir) Send(_ context.Context, cs store.Changeset) (store.ImportResult, error) {
	if cs.Empty() && len(cs.Blobs) == 0 {
		return store.ImportResult{}, nil
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	d.n++
	var body bytes.Buffer
	enc, err := zstd.NewWriter(&body, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return store.ImportResult{}, err
	}
	if err := json.NewEncoder(enc).Encode(fileEnvelope{Protocol: Protocol, Host: d.Host, ArchiveID: d.ArchiveID, Changeset: cs}); err != nil {
		return store.ImportResult{}, err
	}
	if err := enc.Close(); err != nil {
		return store.ImportResult{}, err
	}
	if err := os.MkdirAll(d.Path, 0o755); err != nil {
		return store.ImportResult{}, err
	}
	name := fmt.Sprintf("%s-%s-%06d%s", now().UTC().Format("20060102T150405.000000000Z"), d.Host, d.n, FileExt)
	final := filepath.Join(d.Path, name)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, body.Bytes(), 0o600); err != nil {
		return store.ImportResult{}, err
	}
	if err := os.Rename(tmp, final); err != nil {
		return store.ImportResult{}, err
	}
	return store.ImportResult{}, nil
}

// ChangesetFiles returns the changeset files of dir in delivery order.
func ChangesetFiles(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), FileExt) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

// ImportFile reads a changeset file and imports it into the central
// archive under the host it names, with the central rules opts; host,
// when not empty, must match.
func ImportFile(ctx context.Context, central *store.Store, path, host string, maxBytes int64, opts store.ImportOptions) (string, store.ImportResult, error) {
	var res store.ImportResult
	f, err := os.Open(path)
	if err != nil {
		return "", res, err
	}
	defer func() { _ = f.Close() }()
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBody
	}
	dec, err := zstd.NewReader(io.LimitReader(f, maxBytes), zstd.WithDecoderMaxMemory(uint64(8*maxBytes)), zstd.WithDecoderConcurrency(1))
	if err != nil {
		return "", res, err
	}
	defer dec.Close()
	var env fileEnvelope
	if err := json.NewDecoder(dec).Decode(&env); err != nil {
		return "", res, fmt.Errorf("central: %s: %w", path, err)
	}
	if env.Protocol != Protocol {
		return env.Host, res, fmt.Errorf("central: %s: protocol %d, want %d", path, env.Protocol, Protocol)
	}
	if host != "" && env.Host != host {
		return env.Host, res, fmt.Errorf("central: %s comes from host %q, not %q", path, env.Host, host)
	}
	res, err = central.ImportWith(ctx, env.Host, env.Changeset, opts)
	return env.Host, res, err
}
