// Package opencode is the harness adapter for OpenCode (2.x). OpenCode keeps
// all sessions in one SQLite database (opencode.db in its data directory),
// not in transcript files: sessions in session_v2, messages in
// session_message (JSON in data, one row per user prompt, assistant turn,
// shell command, compaction, state change), the content of assistant turns
// in session_part (text, reasoning, tool calls with their results) and
// attachments in blob.
//
// The database has one source path. The offset Parse takes and returns is
// not a byte offset but a cursor: the newest change time (Unix
// milliseconds) of the rows already read. OpenCode updates rows in place
// while a turn streams, so the adapter emits only what is finished (an
// assistant turn with time.completed, a shell command that exited, a
// completed compaction); an unfinished row is read again once its change
// time passes the cursor. While the newest change is recent, the cursor
// stays SettleTime behind it, so a row committed late with the same
// millisecond is not skipped (settle). Every
// record's offset is the cursor that reads it again, so ingest can resume
// at a batch boundary without losing rows.
//
// The adapter opens the database read-only (mode=ro), never writes and
// never creates files next to it beyond what SQLite needs to read a WAL
// database.
package opencode

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
)

// HarnessName is the short name used in session and event IDs.
const HarnessName = "opencode"

// DefaultToolResultMaxBytes is the default cap for tool_result event text.
const DefaultToolResultMaxBytes = 4096

// DefaultToolInputMaxBytes is the default cap for tool_use event text.
const DefaultToolInputMaxBytes = 1024

// SettleTime is how far behind the start of a read the cursor stays.
// OpenCode stamps time_updated before it commits, so a row committed just
// after a read can carry the same millisecond as the newest row the read
// saw. The cursor therefore never passes the last SettleTime before the
// read: rows changed in that window are emitted at once but read again by
// the next Parse (events are idempotent), and a row committed late lands
// behind the cursor instead of being skipped.
const SettleTime = 30 * time.Second

// Adapter reads the OpenCode database. It is safe for concurrent use.
type Adapter struct {
	db            string
	toolResultMax int
	toolInputMax  int
	now           func() time.Time
}

var _ harness.CursorSource = (*Adapter)(nil)

// OffsetIsCursor marks the adapter as a cursor source (harness.CursorSource):
// the offset of Parse is the newest change time read, not a byte offset.
func (a *Adapter) OffsetIsCursor() {}

// Option configures an Adapter.
type Option func(*Adapter)

// WithToolResultMaxBytes caps the text of tool_result events (default 4096). n <= 0 keeps the default.
func WithToolResultMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.toolResultMax = n
		}
	}
}

// WithToolInputMaxBytes caps the text of tool_use events (default 1024). n <= 0 keeps the default.
func WithToolInputMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.toolInputMax = n
		}
	}
}

// WithClock sets the clock the settle window of the cursor is measured
// from (SettleTime); tests and the demo archive use a fixed one.
func WithClock(now func() time.Time) Option { return func(a *Adapter) { a.now = now } }

// New returns an adapter reading the database at db. An empty db means
// DefaultDB(); if that cannot be determined, Sources returns an error.
func New(db string, opts ...Option) *Adapter {
	a := &Adapter{db: db, toolResultMax: DefaultToolResultMaxBytes, toolInputMax: DefaultToolInputMaxBytes, now: time.Now}
	for _, o := range opts {
		o(a)
	}
	return a
}

// DefaultDataDir returns OpenCode's data directory: $XDG_DATA_HOME/opencode,
// else ~/.local/share/opencode (also on macOS).
func DefaultDataDir() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "opencode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "opencode"), nil
}

// DefaultDB returns the path of OpenCode's database, opencode.db in DefaultDataDir.
func DefaultDB() (string, error) {
	d, err := DefaultDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "opencode.db"), nil
}

// Name returns "opencode".
func (a *Adapter) Name() string { return HarnessName }

func (a *Adapter) path() (string, error) {
	p := a.db
	if p == "" {
		var err error
		if p, err = DefaultDB(); err != nil {
			return "", err
		}
	}
	return filepath.Abs(p)
}

// Sources returns the database path, or nothing when it does not exist
// (OpenCode creates it with its first session).
func (a *Adapter) Sources() ([]string, error) {
	p, err := a.path()
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case fi.IsDir():
		return nil, fmt.Errorf("%s is a directory", p)
	}
	return []string{p}, nil
}

// Owns reports whether path is this adapter's database (ingest PATH).
func (a *Adapter) Owns(path string) bool {
	p, err := a.path()
	return err == nil && p == path
}

// open opens path read-only. SQLite reads a WAL database that the harness
// has open through its -shm file; when the harness is not running and the
// directory is not writable, immutable=1 would be needed, but then
// concurrent changes are not seen, so it is not used.
func open(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "query_only(1)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Parse reads the rows of the database at path that changed after cursor
// and emits one record per finished message (and one per changed
// session). It returns the new cursor: the newest change time read, or
// SettleTime before it while that change is recent (settle). On a
// cancelled context or an emit error it returns the cursor of the record
// that was not emitted, so resuming there neither loses nor repeats rows.
func (a *Adapter) Parse(ctx context.Context, path string, cursor int64, emit func(model.Record) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return cursor, err
	}
	db, err := open(path)
	if err != nil {
		return cursor, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return cursor, err
	}
	defer tx.Rollback() //nolint:errcheck // read-only

	r := &reader{a: a, path: path, tx: tx, ctx: ctx, sessions: map[string]*sessionRow{}}
	// Taken before the first read, which starts the snapshot.
	settled := a.now().Add(-SettleTime).UnixMilli()
	latest, err := r.newest()
	if err != nil {
		return cursor, err
	}
	if cursor > latest {
		// Newer than every change: the cursor belongs to a database that
		// was replaced or reset. Read it from the start.
		cursor = 0
	}
	items, err := r.changed(cursor)
	if err != nil {
		return cursor, err
	}
	var newest int64 // newest change read in this run
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return it.eff - 1, err
		}
		rec, ok, err := r.record(it)
		if err != nil {
			return it.eff - 1, err
		}
		if ok {
			if err := emit(rec); err != nil {
				return it.eff - 1, err
			}
		}
		newest = max(newest, it.eff)
	}
	return settle(cursor, newest, settled), nil
}

// settle is the cursor after a run that read changes up to newest (0:
// none) from cursor. Changes older than settled are final: the cursor
// reaches them. Within the settle window it stays SettleTime behind the
// newest change, not behind the clock, so a run without new rows returns
// the same cursor (ingest counts the source as unchanged) while a row
// committed late with an older time is still read. It never goes back.
func settle(cursor, newest, settled int64) int64 {
	switch {
	case newest == 0:
		return cursor
	case newest <= settled:
		return max(cursor, newest)
	}
	return max(cursor, newest-SettleTime.Milliseconds())
}

// truncate cuts s to at most max bytes on a rune boundary and appends model.TruncMark.
func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !isRuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + model.TruncMark
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// prefixed returns "opencode:<id>", or "" for an empty id.
func prefixed(id string) string {
	if id == "" {
		return ""
	}
	return HarnessName + ":" + id
}

// joinNonEmpty joins the non-empty parts with sep.
func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
