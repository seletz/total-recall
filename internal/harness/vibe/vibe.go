// Package vibe implements the harness adapter for the Mistral Vibe CLI
// (github.com/mistralai/mistral-vibe). Vibe keeps every session, also that
// of a subagent, in a directory of its own, <save_dir>/unified/<session-id>,
// and writes a complete new state (a generation) into it after every turn;
// there is no transcript that grows. The source is therefore the directory
// and the adapter a harness.CursorSource: its cursor is the creation time
// of the last entry read, in Unix milliseconds, plus one. The format is
// described in docs/explanation/vibe-format.md. The adapter only reads.
package vibe

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
)

// HarnessName is the short name used in session and event IDs.
const HarnessName = "vibe"

// DefaultToolResultMaxBytes is the default cap for tool_result event text.
const DefaultToolResultMaxBytes = 4096

// DefaultToolInputMaxBytes is the default cap for tool_use event text.
const DefaultToolInputMaxBytes = 1024

// StaleAfter is how long a session must be quiet before an entry Vibe has
// not finished is read as it is: Vibe crashed or was killed. Until then the
// cursor waits before it.
const StaleAfter = time.Hour

// unifiedDir is the directory of the sessions below the save directory.
const unifiedDir = "unified"

// Adapter reads the session directories of one or more Vibe homes. It is
// safe for concurrent use.
type Adapter struct {
	homes         []string
	toolResultMax int
	toolInputMax  int
	now           func() time.Time
	logf          func(format string, args ...any)
	readFile      func(path string) ([]byte, error)
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithToolResultMaxBytes caps the text of tool_result events; n <= 0 keeps
// the default.
func WithToolResultMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.toolResultMax = n
		}
	}
}

// WithClock sets the clock StaleAfter is measured against (tests, demo).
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

// New returns an adapter for the Vibe homes (the directories $VIBE_HOME
// names, ~/.vibe by default).
func New(homes []string, opts ...Option) *Adapter {
	a := &Adapter{homes: slices.Clone(homes), toolResultMax: DefaultToolResultMaxBytes, toolInputMax: DefaultToolInputMaxBytes,
		now: time.Now, logf: func(string, ...any) {}, readFile: os.ReadFile}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Name implements harness.Adapter.
func (a *Adapter) Name() string { return HarnessName }

// OffsetIsCursor implements harness.CursorSource.
func (a *Adapter) OffsetIsCursor() {}

// saveDirs returns the session directories of all homes, resolved and
// without duplicates: <home>/logs/session and, when [session_logging]
// save_dir in Vibe's configuration names another, that one as well; the
// sessions from before the move stay where they were.
func (a *Adapter) saveDirs() ([]string, error) {
	var out []string
	add := func(dir string) error {
		dir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		if dir = resolve(dir); !slices.Contains(out, dir) {
			out = append(out, dir)
		}
		return nil
	}
	for _, home := range a.homes {
		if home == "" {
			continue
		}
		if err := add(filepath.Join(home, "logs", "session")); err != nil {
			return nil, err
		}
		if dir := a.readSessionLogging(home).SaveDir; dir != "" {
			if err := add(dir); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// sessionLogging is what Vibe's configuration of one home says in
// [session_logging], as far as it matters here.
type sessionLogging struct {
	// SaveDir is the absolute directory of the sessions, "" when none is set
	// or it cannot be used; SaveDirFile names the file that sets one.
	SaveDir, SaveDirFile string
	// Relative is a save_dir that is not read because it is relative.
	Relative string
	// DisabledIn names the file that turns the saving of sessions off.
	DisabledIn string
	// Unreadable are the configuration files that cannot be read.
	Unreadable []string
}

// readSessionLogging reads [session_logging] the way Vibe does for a user:
// config.toml before the fragments in config.d, of which a later one wins.
func (a *Adapter) readSessionLogging(home string) sessionLogging {
	var out sessionLogging
	files, _ := filepath.Glob(filepath.Join(escapeGlob(home), "config.d", "*.toml")) // sorted; only a bad pattern fails
	files = append(files, filepath.Join(home, "config.toml"))
	var haveDir, haveEnabled bool
	for _, f := range slices.Backward(files) {
		b, err := a.readFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var c struct {
			SessionLogging struct {
				SaveDir string `toml:"save_dir"`
				Enabled *bool  `toml:"enabled"`
			} `toml:"session_logging"`
		}
		if err == nil {
			err = toml.Unmarshal(b, &c)
		}
		if err != nil {
			a.logf("vibe: [session_logging] not read from %s: %v", f, err)
			out.Unreadable = append(out.Unreadable, f)
			continue
		}
		if on := c.SessionLogging.Enabled; on != nil && !haveEnabled {
			haveEnabled = true
			if !*on {
				out.DisabledIn = f
			}
		}
		dir := c.SessionLogging.SaveDir
		if dir == "" || haveDir {
			continue
		}
		haveDir = true
		if rest, ok := strings.CutPrefix(dir, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
			user, err := os.UserHomeDir()
			if err != nil {
				a.logf("vibe: save_dir %s: %v", dir, err)
				continue
			}
			dir = filepath.Join(user, rest)
		}
		if !filepath.IsAbs(dir) {
			// Vibe resolves it against the directory it was started in.
			a.logf("vibe: relative save_dir %q in %s ignored", dir, f)
			out.Relative, out.SaveDirFile = dir, f
			continue
		}
		out.SaveDir, out.SaveDirFile = dir, f
	}
	return out
}

// resolve resolves the symbolic links in path as far as it exists.
func resolve(path string) string {
	path = filepath.Clean(path)
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	if dir := filepath.Dir(path); dir != path {
		return filepath.Join(resolve(dir), filepath.Base(path))
	}
	return path
}

// Sources implements harness.Adapter: the directory of every session Vibe
// has written a generation of, subagents included, sorted.
func (a *Adapter) Sources() ([]string, error) {
	dirs, err := a.saveDirs()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, dir := range dirs {
		root := filepath.Join(dir, unifiedDir)
		es, err := os.ReadDir(root)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			if p := filepath.Join(root, e.Name()); isSession(p) {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// isSession reports whether dir holds a session of the unified store.
func isSession(dir string) bool { return isFile(filepath.Join(dir, currentFile)) }

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// Source implements ingest.SourceOwner: a session directory is recorded
// under its resolved path, whatever link leads to it (Vibe itself resolves
// its home before it names a session to a hook). A directory Vibe has not
// written yet is claimed when it is in the place of the sessions.
func (a *Adapter) Source(path string) (string, bool) {
	p := resolve(path)
	if filepath.Base(filepath.Dir(p)) != unifiedDir {
		return "", false
	}
	if isSession(p) {
		return p, true
	}
	dirs, err := a.saveDirs()
	if err != nil || !slices.Contains(dirs, filepath.Dir(filepath.Dir(p))) {
		return "", false
	}
	return p, true
}

// subagentPrefix starts the session ID of a subagent.
const subagentPrefix = "child-"

// IsSubagent reports whether the session directory is that of a subagent.
func IsSubagent(dir string) bool { return strings.HasPrefix(filepath.Base(dir), subagentPrefix) }

// SubagentSources implements harness.SubagentSourcer: the directories of
// the subagents the session in path started, and of theirs, as its history
// names them. They lie next to it. It reads only these sessions, not all
// there are; a subagent an in-place rewind dropped from the history is left
// to Sources.
func (a *Adapter) SubagentSources(ctx context.Context, path string) ([]string, error) {
	root, ok := a.Source(path)
	if !ok {
		return nil, nil
	}
	seen := map[string]bool{root: true}
	var out []string
	for queue := []string{root}; len(queue) > 0; queue = queue[1:] {
		st, err := a.load(ctx, queue[0], 0)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errFormat) {
			continue
		}
		if err != nil {
			return out, err
		}
		for _, e := range st.entries {
			id := e.childID()
			dir := filepath.Join(filepath.Dir(root), id)
			if !strings.HasPrefix(id, subagentPrefix) || id != filepath.Base(id) || seen[dir] || !isSession(dir) {
				continue
			}
			seen[dir] = true
			out = append(out, dir)
			queue = append(queue, dir)
		}
	}
	return out, nil
}

// Skipped counts the sessions on disk the adapter does not read.
type Skipped struct {
	// OldFormat are sessions of Vibe versions before the unified store
	// (session_*/messages.jsonl).
	OldFormat int
	// Imported are sessions of nothing but messages copied from another
	// session or another tool, whose original is elsewhere.
	Imported int
	// Target are sessions of the experimental "target" runtime, which keeps
	// them in other files.
	Target int
	// NewerFormat are sessions in a store format this version cannot read.
	NewerFormat int
}

// Skipped counts what Sources and Parse leave out. It reads every session.
func (a *Adapter) Skipped() (Skipped, error) {
	return a.survey(context.Background(), func(_ string, _ *state, err error) error {
		if errors.Is(err, errFormat) {
			return nil
		}
		return err
	})
}

// survey loads every session, hands each state or the error of loading it to
// visit, whose error ends the survey, and counts what is left out.
func (a *Adapter) survey(ctx context.Context, visit func(src string, st *state, err error) error) (Skipped, error) {
	var n Skipped
	dirs, err := a.saveDirs()
	if err != nil {
		return n, err
	}
	for _, dir := range dirs {
		old, err := filepath.Glob(filepath.Join(escapeGlob(dir), "*", "messages.jsonl"))
		if err != nil {
			return n, err
		}
		n.OldFormat += len(old)
		all, err := filepath.Glob(filepath.Join(escapeGlob(dir), unifiedDir, "*"))
		if err != nil {
			return n, err
		}
		for _, s := range all {
			if !isSession(s) && a.targetRuntime(s) {
				n.Target++
			}
		}
	}
	srcs, err := a.Sources()
	if err != nil {
		return n, err
	}
	for _, src := range srcs {
		st, err := a.load(ctx, src, 0)
		if cerr := ctx.Err(); cerr != nil {
			return n, cerr
		}
		switch {
		case errors.Is(err, errFormat):
			n.NewerFormat++
		case err == nil && !st.hasOwn() && slices.ContainsFunc(st.entries, entry.imported):
			n.Imported++
		}
		if err := visit(src, st, err); err != nil {
			return n, err
		}
	}
	return n, nil
}

// targetRuntime reports whether the session in dir ran on the "target"
// runtime: meta.json says so or, when it cannot be read, its journal is there.
func (a *Adapter) targetRuntime(dir string) bool {
	var meta metaDoc
	if err := a.readJSON(filepath.Join(dir, "meta.json"), &meta); err != nil {
		return isFile(filepath.Join(dir, "target", "session.json"))
	}
	return meta.Runtime == "target"
}

// escapeGlob makes the special characters of a path literal.
func escapeGlob(p string) string {
	return strings.NewReplacer(`*`, `[*]`, `?`, `[?]`, `[`, `[[]`).Replace(p)
}

// Parse implements harness.Adapter for a cursor source: path is a session
// directory, cursor 0 or what an earlier Parse returned. It emits the
// entries created since, one record each, stopping before the first one
// Vibe has not finished, then the state of the session (title, token sums),
// which changes without an entry of its own. Messages copied from another
// session are left out, and so is a session that has nothing else.
func (a *Adapter) Parse(ctx context.Context, path string, cursor int64, emit func(model.Record) error) (int64, error) {
	st, err := a.load(ctx, path, cursor)
	if errors.Is(err, errFormat) {
		a.logf("vibe: %s skipped: %v", path, err)
		return cursor, nil
	}
	if err != nil {
		return cursor, err
	}
	if cursor > 0 && cursor > st.newest()+1 {
		a.logf("vibe %s: cursor %d beyond the last entry, re-reading from 0", path, cursor)
		cursor = 0
		if st, err = a.load(ctx, path, cursor); err != nil {
			return cursor, err
		}
	}
	if cursor == 0 && !st.hasOwn() {
		return cursor, nil
	}
	r := a.newReader(path, st, cursor == 0)
	stale := a.now().UnixMilli()-st.updated() >= StaleAfter.Milliseconds()
	pos := cursor
	var last, newest int64 // creation time of the entry before, notices aside, and of the newest read
	for _, e := range st.entries {
		if err := ctx.Err(); err != nil {
			return pos, err
		}
		if e.imported() {
			continue
		}
		if e.Type == typeNotice {
			// The notice of a hook carries the time the hook started: its
			// place in the list says what is new, not its time. Those
			// after the last entry read come again; their IDs are fixed.
			if e.unfinished() || last+1 < cursor {
				continue
			}
			if err := emit(r.record(e, pos)); err != nil {
				return pos, err
			}
			continue
		}
		last = e.CreatedAt
		if e.CreatedAt < cursor {
			// A summary is dated where it stands; it was made at updatedAt.
			if e.summary() && e.UpdatedAt >= cursor-1 {
				if err := emit(r.record(e, pos)); err != nil {
					return pos, err
				}
			}
			continue
		}
		if e.unfinished() && !stale {
			pos = e.CreatedAt
			break
		}
		// Entries of the same millisecond share their offset, so a run
		// that stops between them reads them again.
		at := max(cursor, newest, e.CreatedAt)
		if err := emit(r.record(e, at)); err != nil {
			return at, err
		}
		if child, ok := r.subagentName(e); ok {
			if err := emit(model.Record{Session: child}); err != nil {
				return at, err
			}
		}
		newest, pos = at, at+1
	}
	if pos == 0 {
		return pos, nil
	}
	if err := ctx.Err(); err != nil {
		return pos, err
	}
	return pos, emit(r.sessionRecord(pos))
}

var (
	_ harness.CursorSource    = (*Adapter)(nil)
	_ harness.SubagentSourcer = (*Adapter)(nil)
)
