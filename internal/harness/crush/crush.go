// Package crush implements the harness adapter for Crush
// (github.com/charmbracelet/crush). Crush keeps the sessions of a project
// in a SQLite database, <project>/.crush/crush.db, and lists its projects
// in projects.json in its global data directory (~/.local/share/crush).
// Messages are rows whose JSON parts Crush updates in place while it
// streams, so the adapter is a harness.CursorSource: its cursor is the
// rowid of the next message to read, and it only emits finished messages.
// It opens every database read-only and never writes to Crush's data.
package crush

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // database/sql driver "sqlite"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
)

// HarnessName is the short name used in session and event IDs.
const HarnessName = "crush"

// DBName is the file name of a project's database in its data directory.
const DBName = "crush.db"

// DefaultToolResultMaxBytes is the default cap for tool_result event text.
const DefaultToolResultMaxBytes = 4096

// DefaultToolInputMaxBytes is the default cap for tool_use event text.
const DefaultToolInputMaxBytes = 1024

// DefaultStaleAfter is how long an unfinished assistant message may go
// without an update before it is read as it is: Crush crashed or was
// killed mid-stream, and the message will never finish. Until then the
// cursor waits before it.
const DefaultStaleAfter = time.Hour

// Adapter reads Crush databases. It is safe for concurrent use.
type Adapter struct {
	dataDir       string
	toolResultMax int
	toolInputMax  int
	staleAfter    time.Duration
	fileHistory   bool
	fileMax       int
	now           func() time.Time
	logf          func(format string, args ...any)
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithToolResultMaxBytes caps the text of tool_result events (default
// 4096). n <= 0 keeps the default.
func WithToolResultMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.toolResultMax = n
		}
	}
}

// WithFileHistory makes the adapter keep the content of the file versions
// Crush stores (table files) as blobs, the meta records keep the index
// (path, version, time) either way; ingest.store_file_history.
func WithFileHistory(on bool) Option {
	return func(a *Adapter) { a.fileHistory = on }
}

// WithFileHistoryMaxBytes caps the size of a file version kept as a blob
// (default DefaultFileHistoryMaxBytes); n <= 0 keeps the default.
func WithFileHistoryMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.fileMax = n
		}
	}
}

// DefaultFileHistoryMaxBytes is the size above which a file version is not
// kept, as for Claude Code's file history.
const DefaultFileHistoryMaxBytes = 16 << 20

// WithStaleAfter sets how long an unfinished message blocks the cursor
// (DefaultStaleAfter). d <= 0 keeps the default.
func WithStaleAfter(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.staleAfter = d
		}
	}
}

// WithClock sets the clock the staleness of unfinished messages is
// measured against (tests).
func WithClock(now func() time.Time) Option {
	return func(a *Adapter) {
		if now != nil {
			a.now = now
		}
	}
}

// WithLogf sets the logger for diagnostics (nil: discarded).
func WithLogf(logf func(string, ...any)) Option {
	return func(a *Adapter) {
		if logf != nil {
			a.logf = logf
		}
	}
}

// New returns an adapter for the Crush installation whose global data
// directory (the one with projects.json) is dataDir. An empty dataDir
// means DefaultDataDir().
func New(dataDir string, opts ...Option) *Adapter {
	a := &Adapter{dataDir: dataDir, toolResultMax: DefaultToolResultMaxBytes, toolInputMax: DefaultToolInputMaxBytes,
		staleAfter: DefaultStaleAfter, fileMax: DefaultFileHistoryMaxBytes, now: time.Now, logf: func(string, ...any) {}}
	for _, o := range opts {
		o(a)
	}
	if a.dataDir == "" {
		a.dataDir, _ = DefaultDataDir()
	}
	return a
}

// DefaultDataDir is Crush's global data directory: $CRUSH_GLOBAL_DATA,
// else $XDG_DATA_HOME/crush, else ~/.local/share/crush (on Windows
// %LOCALAPPDATA%\crush), as Crush itself resolves it.
func DefaultDataDir() (string, error) {
	if d := os.Getenv("CRUSH_GLOBAL_DATA"); d != "" {
		return d, nil
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "crush"), nil
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "crush"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "crush"), nil
}

// Name implements harness.Adapter.
func (a *Adapter) Name() string { return HarnessName }

// OffsetIsCursor implements harness.CursorSource.
func (a *Adapter) OffsetIsCursor() {}

// DataDir returns the global data directory the adapter reads.
func (a *Adapter) DataDir() string { return a.dataDir }

// project is an entry of projects.json.
type project struct {
	Path    string `json:"path"`
	DataDir string `json:"data_dir"`
}

// projects reads projects.json; a missing file is no project.
func (a *Adapter) projects() ([]project, error) {
	if a.dataDir == "" {
		return nil, errors.New("crush: no data directory")
	}
	b, err := os.ReadFile(filepath.Join(a.dataDir, "projects.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list struct {
		Projects []project `json:"projects"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("crush: %s: %w", filepath.Join(a.dataDir, "projects.json"), err)
	}
	return list.Projects, nil
}

// Sources implements harness.Adapter: the crush.db of every project in
// projects.json that has one, sorted. Projects whose database is gone are
// left out.
func (a *Adapter) Sources() ([]string, error) {
	ps, err := a.projects()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range ps {
		if p.DataDir == "" {
			continue
		}
		db := filepath.Clean(filepath.Join(p.DataDir, DBName))
		if seen[db] {
			continue
		}
		if fi, err := os.Stat(db); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		seen[db] = true
		out = append(out, db)
	}
	sort.Strings(out)
	return out, nil
}

// Owns implements ingest.PathOwner: Crush's databases are called crush.db.
func (a *Adapter) Owns(path string) bool { return filepath.Base(path) == DBName }

// HookSources returns the database of the project a Crush hook ran in:
// the project of projects.json whose path is cwd, else the closest
// .crush/crush.db at or above cwd. Crush's hook payload names the session
// and the working directory, not a transcript.
func (a *Adapter) HookSources(cwd string) []string {
	if cwd == "" {
		return nil
	}
	cwd = filepath.Clean(cwd)
	if ps, err := a.projects(); err == nil {
		for _, p := range ps {
			if filepath.Clean(p.Path) == cwd && p.DataDir != "" {
				if db := filepath.Join(p.DataDir, DBName); isFile(db) {
					return []string{db}
				}
			}
		}
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if db := filepath.Join(dir, ".crush", DBName); isFile(db) {
			return []string{db}
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// projectDir returns the working directory of the project whose database
// is db: its path in projects.json, else the directory above a .crush
// data directory, else "".
func (a *Adapter) projectDir(db string) string {
	dataDir := filepath.Dir(filepath.Clean(db))
	if ps, err := a.projects(); err == nil {
		for _, p := range ps {
			if p.DataDir != "" && filepath.Clean(p.DataDir) == dataDir {
				return filepath.Clean(p.Path)
			}
		}
	}
	if filepath.Base(dataDir) == ".crush" {
		return filepath.Dir(dataDir)
	}
	return ""
}

// openRO opens a database read-only without leaving anything in Crush's
// data directory. Crush keeps its database in WAL mode; SQLite creates
// crush.db-wal and crush.db-shm for such a database even when it opens it
// read-only, and a reader without write access cannot remove them again
// (live test of #429). So:
//   - no crush.db-wal next to it (no Crush has it open, everything is in
//     the main file): open it immutable, which reads the file alone and
//     creates nothing;
//   - a crush.db-wal (Crush is running): open it mode=ro and join the WAL,
//     so rows not checkpointed yet are read; the side files are Crush's.
//
// A Crush that starts during an immutable read can checkpoint under it; the
// read may then fail or miss rows, and the next run reads them (events are
// idempotent).
func openRO(path string) (*sql.DB, error) {
	query := "mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)"
	if _, err := os.Stat(path + "-wal"); errors.Is(err, os.ErrNotExist) {
		query = "immutable=1&_pragma=query_only(1)"
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: query}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// row is one database row: column names in table order and their values.
type row struct {
	cols []string
	vals map[string]any
}

func (r row) str(c string) string {
	switch v := r.vals[c].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	}
	return ""
}

func (r row) int(c string) int64 {
	switch v := r.vals[c].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return 0
}

func (r row) has(c string) bool { _, ok := r.vals[c]; return ok && r.vals[c] != nil }

// scanRows reads every row of rs.
func scanRows(rs *sql.Rows) ([]row, error) {
	defer func() { _ = rs.Close() }()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	var out []row
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := row{cols: cols, vals: make(map[string]any, len(cols))}
		for i, c := range cols {
			r.vals[c] = vals[i]
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// rawJSON renders a row as a JSON object in column order, leaving out the
// column skip and the columns in more; a column in embed whose text is valid JSON is embedded
// as JSON (messages.parts), so redaction and attachment extraction see its
// strings.
func rawJSON(r row, skip, embed string, more ...string) string {
	var b strings.Builder
	b.WriteByte('{')
	first := true
	for _, c := range r.cols {
		if c == skip || slices.Contains(more, c) {
			continue
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		k, _ := json.Marshal(c)
		b.Write(k)
		b.WriteByte(':')
		v := r.vals[c]
		if bs, ok := v.([]byte); ok {
			v = string(bs)
		}
		if s, ok := v.(string); ok && c == embed && json.Valid([]byte(s)) {
			b.WriteString(s)
			continue
		}
		j, err := json.Marshal(v)
		if err != nil {
			j = []byte("null")
		}
		b.Write(j)
	}
	b.WriteByte('}')
	return b.String()
}

// Parse implements harness.Adapter for a cursor source. The cursor holds
// the rowid of the next message and of the next file version (cursor.go;
// 0: from the start). Parse emits, in this order: the finished messages
// from there in rowid order, stopping before the first unfinished one;
// every file version from there (MetaFileHistory); and the session facts
// and session row of every session Crush changed at or after the last
// message read (a title or the cost that came after it, #455). It returns
// the cursor after what it read. A position beyond the last rowid + 1
// cannot belong to this database (replaced): Parse then starts at 0.
func (a *Adapter) Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return offset, err
	}
	db, err := openRO(path)
	if err != nil {
		return offset, err
	}
	defer func() { _ = db.Close() }()

	msgPos, filePos := unpackCursor(offset)
	var maxMsg, maxFile int64
	if err := db.QueryRowContext(ctx, `SELECT coalesce(max(rowid), 0) FROM messages`).Scan(&maxMsg); err != nil {
		return offset, fmt.Errorf("crush: %s: %w", path, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT coalesce(max(rowid), 0) FROM files`).Scan(&maxFile); err != nil {
		return offset, fmt.Errorf("crush: %s: %w", path, err)
	}
	if msgPos > maxMsg+1 || filePos > maxFile+1 {
		a.logf("crush %s: cursor %d/%d beyond the last message %d or file %d, re-reading from 0", path, msgPos, filePos, maxMsg, maxFile)
		msgPos, filePos = 0, 0
	}
	sessions, err := a.sessions(ctx, db)
	if err != nil {
		return offset, fmt.Errorf("crush: %s: %w", path, err)
	}
	cwd := a.projectDir(path)
	metaDone := map[string]bool{}

	// Messages: the cursor stops before the first unfinished one.
	rs, err := db.QueryContext(ctx, `SELECT rowid AS "_rowid_", * FROM messages WHERE rowid >= ? ORDER BY rowid`, msgPos)
	if err != nil {
		return offset, fmt.Errorf("crush: %s: %w", path, err)
	}
	msgs, err := scanRows(rs)
	if err != nil {
		return offset, fmt.Errorf("crush: %s: %w", path, err)
	}
	now := a.now()
	for _, m := range msgs {
		if err := ctx.Err(); err != nil {
			return packCursor(msgPos, filePos), err
		}
		pos := m.int("_rowid_")
		if !a.finished(m, now) {
			break
		}
		rec := a.record(path, packCursor(pos, filePos), m, sessions, cwd, metaDone)
		if err := emit(rec); err != nil {
			return packCursor(pos, filePos), err
		}
		msgPos = pos + 1
	}

	// File versions: Crush writes them whole, never changes them.
	rs, err = db.QueryContext(ctx, `SELECT rowid AS "_rowid_", * FROM files WHERE rowid >= ? ORDER BY rowid`, filePos)
	if err != nil {
		return packCursor(msgPos, filePos), fmt.Errorf("crush: %s: %w", path, err)
	}
	files, err := scanRows(rs)
	if err != nil {
		return packCursor(msgPos, filePos), fmt.Errorf("crush: %s: %w", path, err)
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return packCursor(msgPos, filePos), err
		}
		pos := f.int("_rowid_")
		if err := emit(a.fileRecord(path, packCursor(msgPos, pos), f, sessions, cwd)); err != nil {
			return packCursor(msgPos, pos), err
		}
		filePos = pos + 1
	}

	// Sessions changed at or after the last message read: what Crush
	// wrote into the session row afterwards (the title, the cost) has no
	// message of its own to come with.
	end := packCursor(msgPos, filePos)
	if msgPos > 0 {
		var last int64
		if err := db.QueryRowContext(ctx, `SELECT coalesce(max(created_at), 0) FROM messages WHERE rowid < ?`, msgPos).Scan(&last); err != nil {
			return end, fmt.Errorf("crush: %s: %w", path, err)
		}
		ids := make([]string, 0, len(sessions))
		for id, r := range sessions {
			if !metaDone[id] && max(r.int("updated_at"), r.int("created_at")) >= last {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return end, err
			}
			if err := emit(a.sessionRecord(path, end, sessions[id], cwd)); err != nil {
				return end, err
			}
		}
	}
	return end, nil
}

// sessions reads every session row by ID.
func (a *Adapter) sessions(ctx context.Context, db *sql.DB) (map[string]row, error) {
	rs, err := db.QueryContext(ctx, `SELECT * FROM sessions`)
	if err != nil {
		return nil, err
	}
	rows, err := scanRows(rs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]row, len(rows))
	for _, r := range rows {
		out[r.str("id")] = r
	}
	return out, nil
}

// finished reports whether a message is complete. Crush adds a finish
// part to every message of another role when it creates it; an assistant
// message gets one (and finished_at) when its step ends. An assistant
// message without one is still streaming, unless it has not changed for
// staleAfter (Crush died mid-stream).
func (a *Adapter) finished(m row, now time.Time) bool {
	if m.str("role") != "assistant" || m.has("finished_at") {
		return true
	}
	for _, p := range decodeParts(m.str("parts")) {
		if p.Type == "finish" {
			return true
		}
	}
	updated := time.Unix(max(m.int("updated_at"), m.int("created_at")), 0)
	return now.Sub(updated) >= a.staleAfter
}

var _ harness.CursorSource = (*Adapter)(nil)
