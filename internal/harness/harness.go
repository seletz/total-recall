// Package harness defines the adapter interface every agent harness implements.
package harness

import (
	"context"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// Adapter reads one harness's transcript format.
type Adapter interface {
	// Name is the short harness name used in IDs, e.g. "claude".
	Name() string
	// Sources lists all transcript files the harness currently has on disk.
	Sources() ([]string, error)
	// Parse reads path starting at byte offset and calls emit for every complete line.
	// It returns the offset after the last complete line it consumed. A trailing
	// incomplete line is left for the next call.
	Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error)
}

// CursorSource is implemented by adapters whose sources are databases the
// harness updates in place while it streams (Crush, OpenCode), not
// append-only transcript files. For them the offset of Parse is an opaque,
// monotonic cursor chosen by the adapter (a row position, say), not a byte
// offset, and ingest never compares it with the file size: it stores the
// cursor Parse returns and passes it to the next Parse; only a reread
// (ingest --reread) starts again at 0, which means "from the beginning".
//
// Parse of a cursor source must
//   - open the source read-only and tolerate a harness writing it at the
//     same time (SQLite: mode=ro, WAL);
//   - emit only finished entries (complete messages, tool results), and
//     return a cursor that does not pass the first unfinished one, so it is
//     read once finished;
//   - give every record the cursor at which reading it starts as the
//     SourceOffset of its first event or meta record (model.Record.Offset),
//     so ingest can store that cursor before the record and resume there;
//   - start over at 0 by itself when the cursor cannot belong to the source
//     (the database was replaced); events are idempotent.
//
// The conformance suite for such adapters is harnesstest.RunCursor.
type CursorSource interface {
	Adapter
	// OffsetIsCursor marks the adapter as a cursor source; it does nothing.
	OffsetIsCursor()
}

// HookSourcer is implemented by adapters whose harness hooks name the
// working directory but no transcript (Crush: session_id and cwd). For a
// hook payload without transcript_path, ingest --hook reads the sources
// the adapters return for the payload's cwd; none is no error.
type HookSourcer interface {
	HookSources(cwd string) []string
}

// SubagentSourcer is implemented by adapters whose harness keeps every
// subagent in a source of its own but names only the one of the main
// session to a hook (Vibe: subagents run no session hooks). ingest --hook
// also reads the sources the adapter returns for the path of the payload;
// a path that is not the adapter's has none.
type SubagentSourcer interface {
	SubagentSources(ctx context.Context, path string) ([]string, error)
}

// Reclassifier is implemented by adapters that can derive the actor of a
// stored user message again, after the classification rules changed
// (ingest --reclassify). ev carries the stored text and raw record;
// subagent says whether the event's session is a subagent transcript. ok is
// false when the adapter cannot decide from what is stored; the stored actor
// then stays.
type Reclassifier interface {
	Reclassify(ev model.Event, subagent bool) (actor model.Actor, ok bool)
}

// Brancher is implemented by adapters whose raw records carry the branch the
// harness was on when the record was written. The branch of a session is the
// last seen one and moves with every switch; the spawn rule of the dispatch
// recognition needs the one the input arrived on. ok is false when the raw
// record is missing or unreadable; the session's branch then counts.
type Brancher interface {
	Branch(ev model.Event) (branch string, ok bool)
}

// ToolInputer is implemented by adapters that can recover the whole input of
// a stored tool call from its raw record, where the event text is cut to a
// size limit (model.TruncMark). ev carries the event ID and raw record; ok is
// false when it cannot be recovered.
type ToolInputer interface {
	ToolInput(ev model.Event) (text string, ok bool)
}

// ToolTexter is implemented by adapters whose text of a tool call may be
// recomputed for events already stored (reindex --tool-input). ev carries the
// event ID, the stored text and the raw record; text is what the adapter
// would store for the call now. ok is false when it cannot be recovered; the
// stored text then stays.
type ToolTexter interface {
	ToolText(ev model.Event) (text string, ok bool)
}

// InputKinder is implemented by adapters that can derive how a stored human
// message reached the harness (model.InputKind) from its text and raw
// record (ingest --reclassify). ok is false when it cannot be decided from
// what is stored; the stored kind then stays.
type InputKinder interface {
	InputKind(ev model.Event) (kind model.InputKind, ok bool)
}

var registry = map[string]Adapter{}

// Register adds an adapter; called from adapter packages' init or from main.
func Register(a Adapter) { registry[a.Name()] = a }

// Get returns the adapter for name.
func Get(name string) (Adapter, bool) { a, ok := registry[name]; return a, ok }

// All returns all registered adapters.
func All() []Adapter {
	out := make([]Adapter, 0, len(registry))
	for _, a := range registry {
		out = append(out, a)
	}
	return out
}

// MemorySource is implemented by adapters whose harness keeps a memory
// per project outside the transcripts (Claude Code: memory/*.md in each
// project directory). Ingest archives it versioned (store.WriteMemory);
// the store knows only the project key and paths relative to the memory
// directory, the adapter knows where the files are.
type MemorySource interface {
	// Memory lists the memory files of every project that has a memory
	// directory. ok is false when the harness's data directory does not
	// exist at all: then nothing is known, and ingest records no deletions.
	Memory() (projects []MemoryProject, ok bool, err error)
	// MemoryCwd returns the working directory of the project with key:
	// from the harness's own data (a transcript of the project), else the
	// first of candidates (working directories of archived sessions) that
	// maps to key; "" when neither tells.
	MemoryCwd(key string, candidates []string) string
}

// MemoryRooter is a MemorySource whose memory lives below one or more
// directories that may change between runs (Claude Code: its projects
// dirs, one per account, and the default follows CLAUDE_CONFIG_DIR). The
// store keeps the root per project, so the same key in two roots is two
// projects (#530), and ingest records deletions only for the projects of
// the roots it scanned, so a scan of a second root (another account) does
// not mark the memory of the first as deleted (#495). A source without it
// has one root, "".
type MemoryRooter interface {
	// MemoryRoots returns the roots Memory scanned, absolute with
	// symbolic links resolved, so two paths to the same directory are one
	// root; a root that does not exist is not among them. Memory sets the
	// Root of every project to one of them. It is called only when Memory
	// found the data directory.
	MemoryRoots() ([]string, error)
}

// MemoryProject is the memory directory of one project.
type MemoryProject struct {
	// Key is the harness's native project key, stable across runs.
	Key string
	// Root is the root the project was found in (MemoryRooter), "" for a
	// source with one root.
	Root string
	// Files are the memory files, by path.
	Files []MemoryFile
}

// MemoryFile is one file of a project's memory.
type MemoryFile struct {
	// Path is relative to the memory directory, slash-separated.
	Path string
	// Abs is the absolute path to read the file from.
	Abs   string
	Size  int64
	MTime time.Time
}
