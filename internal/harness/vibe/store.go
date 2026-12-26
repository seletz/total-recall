package vibe

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
)

const (
	// StoreFormat is the store_format the adapter reads.
	StoreFormat = "mistral.vibe.unified-session-store/v1"
	// MaxStoreFormatMinor is the newest store_format_minor it reads. 11
	// adds gzip chunks; 12 may keep the session in append-only logs.
	MaxStoreFormatMinor = 12

	layoutLog = "log"

	currentFile = "CURRENT"
	// maxChunkBytes bounds what a compressed chunk may inflate to.
	maxChunkBytes = 512 << 20
	// maxAttempts bounds how often a session that Vibe keeps rewriting is
	// started over.
	maxAttempts = 20
)

// errFormat is the error of a session in a format the adapter cannot read.
var errFormat = errors.New("unknown store format")

// formatError is errFormat with the CURRENT that says so, or with the type
// of a log record the adapter does not know.
type formatError struct {
	cur    currentDoc
	record string
}

func (e formatError) Error() string {
	if e.record != "" {
		return fmt.Sprintf("%v: log record %s", errFormat, e.record)
	}
	return fmt.Sprintf("%v %s, minor %d, layout %q", errFormat, e.cur.Format, e.cur.Minor, e.cur.Layout)
}

func (e formatError) Unwrap() error { return errFormat }

// Types and marks of the entries of the history.
const (
	typeMessage    = "message"
	typeEffect     = "effect"
	typeResult     = "agent_result"
	typeCheckpoint = "checkpoint"
	typeNotice     = "notice"

	// kindSummary is the kind of the checkpoint that stands for a part of
	// the conversation the user had summarized.
	kindSummary = "summary"
)

// importedID matches the IDs of copied entries. The checkpoint of a cut at
// a copied message has a longer one.
var importedID = regexp.MustCompile(`^(checkpoint-summary-)?imported-[0-9]+$`)

// entry is one entry of the history: the fields all have, and its JSON.
type entry struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Kind             string `json:"kind"` // of a checkpoint
	CreatedAt        int64  `json:"createdAt"`
	UpdatedAt        int64  `json:"updatedAt"`
	GenerationStatus string `json:"generationStatus"`
	raw              json.RawMessage
}

func (e *entry) UnmarshalJSON(b []byte) error {
	type plain entry
	if err := json.Unmarshal(b, (*plain)(e)); err != nil {
		return err
	}
	e.raw = bytes.Clone(b)
	return nil
}

// imported reports whether the entry is a copy from another session.
func (e entry) imported() bool { return importedID.MatchString(e.ID) }

// summary reports whether the entry stands for a summarized part.
func (e entry) summary() bool { return e.Type == typeCheckpoint && e.Kind == kindSummary }

// unfinished reports whether Vibe is still writing the entry.
func (e entry) unfinished() bool { return e.GenerationStatus == "in_progress" }

// childID is the session ID of the subagent the entry starts or has the
// result of, "" for other entries.
func (e entry) childID() string {
	if e.Type != typeEffect && e.Type != typeResult {
		return ""
	}
	var c struct {
		ID     string `json:"childSessionId"`
		Detail struct {
			ID string `json:"childSessionId"`
		} `json:"detail"`
	}
	if json.Unmarshal(e.raw, &c) != nil {
		return ""
	}
	return cmp.Or(c.ID, c.Detail.ID)
}

// tokenUsage is the sum of the model use of a session. Input includes the
// cached tokens.
type tokenUsage struct {
	Input  int64 `json:"inputTokens"`
	Cached int64 `json:"cachedInputTokens"`
	Output int64 `json:"outputTokens"`
}

type projectionDoc struct {
	Snapshot publicState `json:"snapshot"`
}

// publicState is the public session state: the history and what is known of
// the session.
type publicState struct {
	History struct {
		Entries []entry `json:"entries"`
	} `json:"history"`
	Session struct {
		UpdatedAt  int64       `json:"updatedAt"`
		TokenUsage *tokenUsage `json:"tokenUsage"`
	} `json:"session"`
}

// sessionMetadata is session_metadata of the runtime state.
type sessionMetadata struct {
	Cwd            string          `json:"cwd"`
	OriginCwd      string          `json:"origin_cwd"`
	StartedBy      string          `json:"started_by_session_id"`
	ExternalImport json.RawMessage `json:"external_import"`
}

type runtimeDoc struct {
	Identity struct {
		Kind            string `json:"kind"`
		ParentSessionID string `json:"parent_session_id"`
		RootSessionID   string `json:"root_session_id"`
		Depth           int    `json:"depth"`
	} `json:"identity"`
	Metadata sessionMetadata `json:"session_metadata"`
}

type metaDoc struct {
	Runtime         string `json:"runtime"`
	Title           string `json:"title"`
	TitleSource     string `json:"title_source"`
	StartedBy       string `json:"started_by_session_id"`
	OriginDirectory string `json:"origin_directory"`
	Environment     struct {
		WorkingDirectory string `json:"working_directory"`
	} `json:"environment"`
	Config struct {
		ActiveModel string `json:"active_model"`
		ModelName   string `json:"model_name"`
	} `json:"config"`
	ArchivedAt        string   `json:"archived_at"`
	PinnedAt          string   `json:"pinned_at"`
	RepositoryRoot    string   `json:"repository_root"`
	CheckoutRoot      string   `json:"checkout_root"`
	EarlierSessionIDs []string `json:"earlier_session_ids"`
	ClearedInto       string   `json:"cleared_into"`
}

// state is one consistent state of a session. entries may lack entries
// that are older than the cursor it was loaded for, but not a summary at
// the start.
type state struct {
	projection projectionDoc
	runtime    runtimeDoc
	meta       metaDoc
	entries    []entry
}

// hasOwn reports whether the session has an entry that is neither copied
// from another session nor a mere notice.
func (s *state) hasOwn() bool {
	return slices.ContainsFunc(s.entries, func(e entry) bool { return !e.imported() && e.Type != typeNotice })
}

// newest is the creation time of the newest own entry, notices aside.
func (s *state) newest() (ms int64) {
	for _, e := range s.entries {
		if !e.imported() && e.Type != typeNotice {
			ms = max(ms, e.CreatedAt)
		}
	}
	return ms
}

// updated is when Vibe last changed something in the session.
func (s *state) updated() int64 {
	ms := s.projection.Snapshot.Session.UpdatedAt
	for _, e := range s.entries {
		ms = max(ms, e.UpdatedAt)
	}
	return ms
}

type currentDoc struct {
	Format     string `json:"store_format"`
	Minor      int    `json:"store_format_minor"`
	Layout     string `json:"layout"`
	Generation string `json:"generation"`
}

// load reads the current state of the session in dir: a generation or, with
// layout "log", the newest checkpoint of the newest log and the records after
// it. Vibe removes what it no longer needs while it goes on, so a file may
// vanish under the reader; load then starts over with what is current by
// then. A session without CURRENT is fs.ErrNotExist; a state that stays
// incomplete is another error.
func (a *Adapter) load(ctx context.Context, dir string, cursor int64) (*state, error) {
	tried := ""
	for range maxAttempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var cur currentDoc
		if err := a.readJSON(filepath.Join(dir, currentFile), &cur); err != nil {
			return nil, err
		}
		if cur.Format != StoreFormat || cur.Minor > MaxStoreFormatMinor ||
			cur.Layout != layoutLog && (cur.Layout != "" || cur.Generation == "") {
			return nil, formatError{cur: cur}
		}
		var st *state
		var err error
		what := "generation " + cur.Generation
		if cur.Layout == layoutLog {
			var log string
			log, err = newestLog(dir)
			what = "log " + filepath.Base(log)
			if err == nil {
				st, err = a.loadLog(ctx, dir, log, cursor)
			}
		} else {
			st, err = a.loadGeneration(ctx, dir, cur.Generation, cursor)
		}
		switch {
		case err == nil:
			return st, nil
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		case what == tried:
			// Not wrapped: ingest takes ErrNotExist for "no session yet".
			return nil, fmt.Errorf("vibe: %s: %s is incomplete: %v", dir, tried, err)
		}
		tried = what
	}
	return nil, fmt.Errorf("vibe: %s: rewritten %d times while it was read", dir, maxAttempts)
}

// document is a file of a generation or of a checkpoint, as they name it.
type document struct {
	Path   string   `json:"path"`
	Chunks []string `json:"chunks"`
}

func (a *Adapter) loadGeneration(ctx context.Context, dir, generation string, cursor int64) (*state, error) {
	gen := filepath.Join(dir, "generations", filepath.Base(generation))
	var manifest struct {
		Projection document `json:"projection_state"`
		Runtime    document `json:"runtime_state"`
	}
	if err := a.readJSON(filepath.Join(gen, "manifest.json"), &manifest); err != nil {
		return nil, err
	}
	st, err := a.readDocuments(gen, manifest.Projection, manifest.Runtime)
	if err != nil {
		return nil, err
	}
	return st, a.finish(ctx, dir, st, manifest.Projection.Chunks, cursor)
}

// readDocuments reads the two documents of a state that lie in docs.
func (a *Adapter) readDocuments(docs string, projection, runtime document) (*state, error) {
	st := &state{}
	if err := a.readJSON(filepath.Join(docs, filepath.Base(projection.Path)), &st.projection); err != nil {
		return nil, err
	}
	if err := a.readJSON(filepath.Join(docs, filepath.Base(runtime.Path)), &st.runtime); err != nil {
		return nil, err
	}
	return st, nil
}

// finish completes st, whose projection holds the entries that follow those in
// chunks, with the chunks the cursor asks for and meta.json.
func (a *Adapter) finish(ctx context.Context, dir string, st *state, chunks []string, cursor int64) error {
	// From the end: the creation time rises along the history, so nothing
	// before a chunk with an entry read long ago is new.
	parts := [][]entry{st.projection.Snapshot.History.Entries}
	for _, digest := range slices.Backward(chunks) {
		if slices.ContainsFunc(parts[len(parts)-1], func(e entry) bool {
			return e.Type != typeNotice && e.CreatedAt < cursor-1
		}) {
			// Except for the summary of all before a message: it takes the
			// first place, dated just before that message.
			first, err := a.readChunk(dir, filepath.Base(chunks[0]))
			if err != nil {
				return err
			}
			if len(first) > 0 && first[0].summary() {
				parts = append(parts, first[:1])
			}
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk, err := a.readChunk(dir, filepath.Base(digest))
		if err != nil {
			return err
		}
		parts = append(parts, chunk)
	}
	slices.Reverse(parts)
	st.entries = slices.Concat(parts...)
	// A subagent has no meta.json.
	if err := a.readJSON(filepath.Join(dir, "meta.json"), &st.meta); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (a *Adapter) readJSON(path string, v any) error {
	b, err := a.readFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("vibe: %s: %w", path, err)
	}
	return nil
}

// readChunk reads a chunk of the history, plain or compressed.
func (a *Adapter) readChunk(dir, digest string) ([]entry, error) {
	path := filepath.Join(dir, "chunks", digest+".json")
	b, err := a.readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		path += ".gz"
		if b, err = a.readFile(path); err == nil {
			b, err = inflate(b)
		}
	}
	if err != nil {
		return nil, err
	}
	var es []entry
	if err := json.Unmarshal(b, &es); err != nil {
		return nil, fmt.Errorf("vibe: %s: %w", path, err)
	}
	return es, nil
}

func inflate(b []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("vibe: compressed chunk: %w", err)
	}
	out, err := io.ReadAll(io.LimitReader(z, maxChunkBytes+1))
	if err != nil {
		return nil, fmt.Errorf("vibe: compressed chunk: %w", err)
	}
	if len(out) > maxChunkBytes {
		return nil, fmt.Errorf("vibe: compressed chunk is larger than %d bytes", maxChunkBytes)
	}
	return out, nil
}
