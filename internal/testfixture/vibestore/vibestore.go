// Package vibestore writes small synthetic session stores in the format of
// the Mistral Vibe CLI (mistral.vibe.unified-session-store/v1), for tests and
// the demo archive: generations (minor 10 and 11, as written by 3.2.7) and the
// append-only log of minor 12. The format is described in
// docs/explanation/vibe-format.md. The content is invented; it never contains
// real session data.
//
// The stores are built instead of checked in because documents and chunks are
// addressed by their SHA-256. Fields a reader does not need are left out, so
// Vibe itself could not resume such a session.
package vibestore

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const (
	// Format is the store_format of CURRENT.
	Format = "mistral.vibe.unified-session-store/v1"
	// Minor is the store_format_minor of CURRENT.
	Minor = 10

	// RootID is the session of Demo a person started.
	RootID = "0c0a5500-0000-4000-8000-00000000a001"
	// ChildID is the subagent RootID spawned.
	ChildID = "child-0c0a5500000000000000b001"
	// ForkID is the fork of RootID.
	ForkID = "0c0a5500-0000-4000-8000-00000000a002"

	// chunkEntries is how many entries a chunk of the fixture holds; Vibe
	// seals a chunk at 64 KiB.
	chunkEntries = 4
	// sequencesPerPublish is how far a published generation moves the
	// sequence; any positive step mimics the journal records between two.
	sequencesPerPublish = 26
	retained            = 2
)

// Start is when the first entry of a store was made.
var Start = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// Entry is one entry of the public history.
type Entry map[string]any

// Session says whose store it is. Kind is "root", "subagent" or "fork";
// Parent is empty for a root.
type Session struct {
	ID, Kind, Parent, Cwd, Title string
	// Renamed marks Title as given by the user (title_source manual).
	Renamed bool
	// StartedBy is the session whose agent started this one with a task.
	StartedBy string
	// RepositoryRoot is repository_root of meta.json, the main checkout of
	// the repository; "" leaves it out.
	RepositoryRoot string
	// ImportedFrom names the other harness an imported session is from.
	ImportedFrom string
	// Start is when the session began, the first entry comes one second
	// later; zero means the package's Start.
	Start time.Time
	// Model is the name of the model; "" means kompass-modell-1.
	Model string
	// Call is what every answer used; zero means 1200 tokens of input, 1000
	// of them cached, and 80 of output.
	Call Usage
	// Gzip writes the chunks compressed, as store_format_minor 11 may.
	Gzip bool
	// Log keeps the session as an append-only log (store_format_minor 12):
	// Publish appends a checkpoint, Append and Advance the records of a
	// running turn.
	Log bool
}

// Usage is what a call of the model used. Input includes Cached.
type Usage struct{ Input, Cached, Output int }

// Store is a session store that a test goes on writing like Vibe does:
// entries are added in memory, Publish writes them as the next generation.
type Store struct {
	saveDir  string
	session  Session
	entries  []Entry
	actions  int
	journal  []string // answers since the last Publish
	calls    int
	sequence int
	clock    time.Time
	cwd      string
	log      logState
}

// New returns an empty store below saveDir ([session_logging] save_dir).
func New(saveDir string, s Session) *Store {
	if s.Start.IsZero() {
		s.Start = Start
	}
	if s.Model == "" {
		s.Model = "kompass-modell-1"
	}
	if s.Call == (Usage{}) {
		s.Call = Usage{Input: 1200, Cached: 1000, Output: 80}
	}
	return &Store{saveDir: saveDir, session: s, clock: s.Start, cwd: s.Cwd}
}

// Entry returns the i-th entry of the history, to be changed in place.
func (s *Store) Entry(i int) Entry { return s.entries[i] }

// Wait lets d pass before the next entry.
func (s *Store) Wait(d time.Duration) { s.clock = s.clock.Add(d) }

// Dir is the session directory, the transcript_path of a hook.
func (s *Store) Dir() string { return filepath.Join(s.saveDir, "unified", s.session.ID) }

// Add appends an entry, one second after the one before. The fields every
// entry has are set unless e has them.
func (s *Store) Add(e Entry) Entry {
	s.clock = s.clock.Add(time.Second)
	for k, v := range (Entry{
		"sessionId": s.session.ID, "turnId": nil, "inputEntryId": nil, "relatedEntryId": nil,
		"createdAt": s.clock.UnixMilli(), "updatedAt": s.clock.UnixMilli(), "generationStatus": "completed",
	}) {
		if _, ok := e[k]; !ok {
			e[k] = v
		}
	}
	s.entries = append(s.entries, e)
	return e
}

func text(t string) []any { return []any{map[string]any{"type": "text", "text": t}} }

// action returns the next action ID. Vibe derives it from what the action
// does, so that two sessions can share one; here it is a plain counter.
func (s *Store) action() string {
	s.actions++
	return fmt.Sprintf("ac710000-0000-5000-8000-%012d", s.actions)
}

// User adds the message that starts a turn.
func (s *Store) User(t string) Entry {
	n := len(s.entries)
	return s.Add(Entry{"type": "message", "id": fmt.Sprintf("message-%s-%03d", s.session.ID[len(s.session.ID)-4:], n),
		"role": "user", "source": "turn_start", "turnId": fmt.Sprintf("turn-%03d", n), "content": text(t)})
}

// Answer adds an answer of the model, one call.
func (s *Store) Answer(t string) {
	id := fmt.Sprintf("%s-%s", s.session.ID[len(s.session.ID)-4:], s.action())
	s.calls++
	s.journal = append(s.journal, id)
	s.Add(Entry{"type": "message", "id": "assistant-" + id, "role": "assistant", "source": "harness",
		"turnId": s.turn(), "content": text(t), "outcome": map[string]any{"type": "committed"}})
}

// Think adds a thinking block of the model.
func (s *Store) Think(t string) {
	s.Add(Entry{"type": "reasoning", "id": "reasoning-" + s.action(), "turnId": s.turn(), "text": t, "summary": []any{}})
}

// Turn adds a message of the user and its answer.
func (s *Store) Turn(user, answer string) {
	s.User(user)
	s.Answer(answer)
}

func (s *Store) turn() any {
	for _, e := range slices.Backward(s.entries) {
		if e["turnId"] != nil {
			return e["turnId"]
		}
	}
	return nil
}

// Bash adds a finished shell call of the model: one entry holds the call and
// its result.
func (s *Store) Bash(command, output string) Entry {
	return s.Add(Entry{"type": "effect", "id": "effect-" + s.action(), "turnId": s.turn(), "title": "file_system.bash",
		"toolCallId": fmt.Sprintf("call%05d", s.actions),
		"detail": map[string]any{"kind": "tool", "toolName": "file_system.bash",
			"input": map[string]any{"command": command, "timeout_seconds": 120}},
		"state": map[string]any{"status": "completed", "outputText": output, "approvalType": "always",
			"approvalSource": "bypass", "decision": "execute", "output": map[string]any{"content": text(output)}}})
}

// Tool adds a finished call of a tool with this input.
func (s *Store) Tool(name string, input map[string]any, output string) Entry {
	return s.Add(Entry{"type": "effect", "id": "effect-" + s.action(), "turnId": s.turn(), "title": name,
		"toolCallId": fmt.Sprintf("call%05d", s.actions),
		"detail":     map[string]any{"kind": "tool", "toolName": name, "input": input},
		"state":      map[string]any{"status": "completed", "outputText": output}})
}

// Spawn adds the start of the subagent with this session ID and its result.
// The session of the subagent is a store of its own.
func (s *Store) Spawn(childID, name, task, output string) {
	s.StartAgent(childID, name, task)
	s.AgentResult(childID, name, output)
}

// StartAgent adds the call that starts a subagent; Vibe goes on while the
// subagent works.
func (s *Store) StartAgent(childID, name, task string) {
	s.Add(Entry{"type": "effect", "id": "effect-" + s.action(), "turnId": s.turn(), "title": "agents.spawn",
		"toolCallId": fmt.Sprintf("typescript:1:call%05d:0:tool:0", s.actions),
		"detail": map[string]any{"kind": "subagent", "toolName": "agents.spawn", "agentName": name,
			"childSessionId": childID, "input": map[string]any{"agent": "explore", "task": task}},
		"state": map[string]any{"status": "completed", "output": map[string]any{"type": "success", "content": []any{}}}})
}

// AgentResult adds what the subagent answered.
func (s *Store) AgentResult(childID, name, output string) {
	s.Add(Entry{"type": "agent_result", "id": "agent-result-subagent:" + childID + ":" + name + ":1:completed",
		"agentPath": "/root/" + name, "childSessionId": childID, "outcome": "completed", "output": output})
}

// Shell adds a command the user ran with "!".
func (s *Store) Shell(command, output string) {
	s.Add(Entry{"type": "effect", "id": "effect-" + s.action(), "title": "shell: " + command,
		"detail": map[string]any{"kind": "shell", "toolName": "shell", "input": map[string]any{"command": command}},
		"state": map[string]any{"status": "completed", "outputText": output,
			"output": map[string]any{"stdout": output, "stderr": "", "output": output}}})
}

// Inherit adds messages copied from another session, as a fork and an
// import have them. They all carry the same time.
func (s *Store) Inherit(texts ...string) {
	s.clock = s.clock.Add(time.Second)
	for i, t := range texts {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		s.Add(Entry{"type": "message", "id": fmt.Sprintf("imported-%d", i+1), "role": role, "source": "harness",
			"content": text(t), "createdAt": s.clock.UnixMilli(), "updatedAt": s.clock.UnixMilli()})
	}
}

// Relocate adds the entry of a /cd.
func (s *Store) Relocate(cwd string) {
	s.Add(Entry{"type": "checkpoint", "id": "checkpoint:relocation:" + s.action(), "kind": "relocation",
		"message": "Moved to " + cwd, "details": map[string]any{"cwd": cwd, "previousCwd": s.cwd}})
	s.cwd = cwd
}

// Rewind drops the entry with the ID and all after it, in place.
func (s *Store) Rewind(entryID string) {
	i := slices.IndexFunc(s.entries, func(e Entry) bool { return e["id"] == entryID })
	if i < 0 {
		panic("vibestore: no entry " + entryID)
	}
	s.entries = s.entries[:i:i]
	s.Add(Entry{"type": "checkpoint", "id": "checkpoint-rewind-" + entryID, "kind": "rewind",
		"message": "Conversation rewound", "details": map[string]any{"entryId": entryID, "inplace": true, "restoreFiles": false}})
}

// Summarize replaces a side of the user message with the ID by a summary, as
// "summarize from here" and "summarize up to here" of /rewind do. The
// checkpoint of the latter stands first and is dated just before the
// message; its updatedAt is the time of the cut.
func (s *Store) Summarize(entryID string, upTo bool, summary string) {
	i := slices.IndexFunc(s.entries, func(e Entry) bool { return e["id"] == entryID })
	if i < 0 {
		panic("vibestore: no entry " + entryID)
	}
	anchor, kept, scope := s.entries[i], slices.Clone(s.entries[i:]), "from_here"
	s.entries = s.entries[:i:i]
	s.clock = s.clock.Add(time.Second)
	cut := s.clock.UnixMilli()
	e := Entry{"type": "checkpoint", "id": fmt.Sprintf("checkpoint-summary-%s-%d", entryID, cut), "kind": "summary",
		"message": "Conversation summarized", "createdAt": cut, "updatedAt": cut}
	if upTo {
		scope, s.entries = "up_to_here", nil
		e["createdAt"] = anchor["createdAt"].(int64) - 1
	}
	e["details"] = map[string]any{"entryId": entryID, "summary": summary, "scope": scope}
	s.Add(e)
	if upTo {
		s.entries = append(s.entries, kept...)
	}
}

// usage is what n calls used; every call of a session costs the same.
func (s *Store) usage(n int, in, cached, out, total string) map[string]any {
	c := s.session.Call
	return map[string]any{in: c.Input * n, cached: c.Cached * n, out: c.Output * n, total: (c.Input + c.Output) * n}
}

// failer is the part of testing.TB the functions that write use, so that
// Write works without a test.
type failer interface {
	Helper()
	Fatal(args ...any)
}

// thrower is the failer of Write: Fatal panics with a writeError.
type thrower struct{}

type writeError struct{ error }

func (thrower) Helper()           {}
func (thrower) Fatal(args ...any) { panic(writeError{errors.New(fmt.Sprint(args...))}) }

// Write is Publish for a program: it returns the error.
func (s *Store) Write() (err error) {
	defer func() {
		if r := recover(); r != nil {
			we, ok := r.(writeError)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("vibestore: %w", we.error)
		}
	}()
	s.publish(thrower{})
	return nil
}

func encode(t failer, v any) []byte {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil { // sorted keys, trailing newline
		t.Fatal(err)
	}
	return b.Bytes()
}

// write stores a document and returns the SHA-256 of it without the newline.
func write(t failer, path string, b []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return sum(b)
}

func compress(t failer, b []byte) []byte {
	t.Helper()
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return z.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(bytes.TrimSuffix(b, []byte("\n")))
	return hex.EncodeToString(h[:])
}

// Publish writes the next generation with its chunks, the journal of the
// turns since the last one, CURRENT and, except for a subagent, meta.json.
// Like Vibe it keeps the newest two generations and journal segments and
// removes the chunks no kept manifest names.
func (s *Store) Publish(t testing.TB) {
	t.Helper()
	s.publish(t)
}

func (s *Store) publish(t failer) {
	t.Helper()
	if s.session.Log {
		s.publishLog(t)
		return
	}
	dir := s.Dir()
	var lines []byte
	for i, id := range s.journal {
		lines = append(lines, encode(t, map[string]any{"type": "action_result", "sequence": s.sequence + 1 + i,
			"recovery_journal_record_version": 1, "payload": map[string]any{"action_id": id, "state": "succeeded",
				"result": map[string]any{"action_id": id, "type": "completion_succeeded", "result": map[string]any{
					"finish_reason": "stop", "usage": s.usage(1, "input_tokens", "cached_input_tokens", "output_tokens", "total_tokens")}}}})...)
	}
	s.journal = nil
	write(t, filepath.Join(dir, "journal", fmt.Sprintf("%016d.jsonl", s.sequence+1)), lines)
	s.sequence += sequencesPerPublish
	next := fmt.Sprintf("%016d.jsonl", s.sequence+1)
	write(t, filepath.Join(dir, "journal", next), nil)

	chunks := s.writeChunks(t)
	generation := fmt.Sprintf("%016d", s.sequence)
	gen := filepath.Join(dir, "generations", generation)
	parent, _ := s.parent()
	projection := write(t, filepath.Join(gen, "projection-state.json"), encode(t, s.projection([]any{})))
	runtime := write(t, filepath.Join(gen, "runtime-state.json"), encode(t, s.runtime()))
	checkpoint := write(t, filepath.Join(gen, "checkpoint.json"), encode(t, map[string]any{"checkpoint_version": 1}))
	manifest := write(t, filepath.Join(gen, "manifest.json"), encode(t, map[string]any{
		"manifest_version": 1, "session_id": s.session.ID, "generation": generation, "snapshot_sequence": s.sequence,
		"created_at": s.clock.UTC().Format(time.RFC3339), "execution_state": "quiescent",
		"projection_state":         map[string]any{"path": "projection-state.json", "sha256": projection, "chunks": chunks},
		"runtime_state":            map[string]any{"path": "runtime-state.json", "sha256": runtime, "chunks": nil},
		"checkpoint":               map[string]any{"path": "checkpoint.json", "sha256": checkpoint, "chunks": []any{}, "checkpoint_version": 1},
		"recovery_journal_segment": map[string]any{"path": "journal/" + next, "first_sequence": s.sequence + 1}}))
	minor := Minor
	if s.session.Gzip {
		minor = 11
	}
	write(t, filepath.Join(dir, "CURRENT"), encode(t, map[string]any{"store_format": Format, "store_format_minor": minor,
		"session_id": s.session.ID, "generation": generation, "snapshot_sequence": s.sequence, "manifest_sha256": manifest}))
	if s.session.Kind != "subagent" {
		s.writeMeta(t, parent)
	}
	s.collect(t)
}

// writeChunks writes the history into the chunk pool and returns the digests.
func (s *Store) writeChunks(t failer) []string {
	t.Helper()
	chunks := []string{}
	for part := range slices.Chunk(s.entries, chunkEntries) {
		b := encode(t, part)
		digest := sum(b)
		if s.session.Gzip {
			write(t, filepath.Join(s.Dir(), "chunks", digest+".json.gz"), compress(t, b))
		} else {
			write(t, filepath.Join(s.Dir(), "chunks", digest+".json"), b)
		}
		chunks = append(chunks, digest)
	}
	return chunks
}

// parent returns the parent session ID, nil without one, and the root's.
func (s *Store) parent() (parent any, root string) {
	if s.session.Parent != "" {
		return s.session.Parent, s.session.Parent
	}
	return nil, s.session.ID
}

// publicState is the public session state with these history entries.
func (s *Store) publicState(entries any) map[string]any {
	parent, root := s.parent()
	return map[string]any{"format": "harness.public-session-state/v1", "history": map[string]any{"entries": entries},
		"session": map[string]any{"id": s.session.ID, "parentSessionId": parent, "rootSessionId": root,
			"createdAt": s.session.Start.UnixMilli(), "updatedAt": s.clock.UnixMilli(),
			"tokenUsage": s.usage(s.calls, "inputTokens", "cachedInputTokens", "outputTokens", "totalTokens")}}
}

// projection is projection-state.json.
func (s *Store) projection(entries any) map[string]any {
	return map[string]any{"session_id": s.session.ID, "snapshot_sequence": s.sequence, "snapshot": s.publicState(entries)}
}

// runtime is runtime-state.json.
func (s *Store) runtime() map[string]any {
	parent, root := s.parent()
	depth := 0
	if s.session.Kind == "subagent" {
		depth = 1
	}
	return map[string]any{"session_id": s.session.ID, "snapshot_sequence": s.sequence,
		"identity": map[string]any{"kind": s.session.Kind, "session_id": s.session.ID, "parent_session_id": parent,
			"root_session_id": root, "depth": depth},
		"session_metadata": s.metadata()}
}

// metadata is session_metadata of runtime-state.json.
func (s *Store) metadata() map[string]any {
	m := map[string]any{"cwd": s.cwd, "active_model": "kompass-modell"}
	if s.cwd != s.session.Cwd {
		m["origin_cwd"] = s.session.Cwd // Vibe adds it with the first move
	}
	if s.session.StartedBy != "" {
		m["started_by_session_id"] = s.session.StartedBy
	}
	if s.session.ImportedFrom != "" {
		m["external_import"] = map[string]any{"harness": s.session.ImportedFrom, "session_id": "fremd-1"}
	}
	return m
}

func (s *Store) writeMeta(t failer, parent any) {
	t.Helper()
	source := "auto"
	if s.session.Renamed {
		source = "manual"
	}
	meta := map[string]any{
		"session_id": s.session.ID, "parent_session_id": parent, "runtime": "local",
		"start_time": s.session.Start.UTC().Format(time.RFC3339), "end_time": s.clock.UTC().Format(time.RFC3339),
		"title": s.session.Title, "title_source": source, "username": "mara", "archived_at": nil, "git_branch": nil, "git_commit": nil,
		"origin_directory": s.session.Cwd, "environment": map[string]any{"working_directory": s.cwd},
		"config":      map[string]any{"active_model": "kompass-modell", "model_name": s.session.Model},
		"token_usage": s.usage(s.calls, "input_tokens", "cached_input_tokens", "output_tokens", "total_tokens")}
	if s.session.RepositoryRoot != "" {
		meta["repository_root"] = s.session.RepositoryRoot
	}
	write(t, filepath.Join(s.Dir(), "meta.json"), encode(t, meta))
}

// collect removes what the newest two generations do not need.
func (s *Store) collect(t failer) {
	t.Helper()
	for _, sub := range []string{"generations", "journal"} {
		es, err := os.ReadDir(filepath.Join(s.Dir(), sub))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es[:max(0, len(es)-retained)] {
			if err := os.RemoveAll(filepath.Join(s.Dir(), sub, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	named := map[string]bool{}
	manifests, err := filepath.Glob(filepath.Join(s.Dir(), "generations", "*", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range manifests {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Projection struct {
				Chunks []string `json:"chunks"`
			} `json:"projection_state"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for _, c := range m.Projection.Chunks {
			named[c+".json"], named[c+".json.gz"] = true, true
		}
	}
	chunks, err := os.ReadDir(filepath.Join(s.Dir(), "chunks"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chunks {
		if !named[c.Name()] {
			if err := os.Remove(filepath.Join(s.Dir(), "chunks", c.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Demo writes three sessions below saveDir: RootID with reasoning, a tool
// call, a /cd, a subagent and a compaction; ChildID, that subagent; and
// ForkID, a fork of RootID after its first turn.
func Demo(t testing.TB, saveDir string) {
	t.Helper()
	const cwd = "/home/mara/kompass"
	root := New(saveDir, Session{ID: RootID, Kind: "root", Cwd: cwd, Title: "Kompass kalibrieren"})
	root.User("Kalibriere den Kompass")
	root.Add(Entry{"type": "reasoning", "id": "reasoning-ac710000-0", "turnId": root.turn(), "text": "Erst die Nadel ansehen.", "summary": []any{}})
	root.Answer("Ich lese die Nadel ab.")
	root.Bash("cat nadel.txt", "Norden\n")
	root.Answer("Die Nadel zeigt nach Norden.")
	root.Publish(t)
	root.Relocate("/home/mara/hafen")
	root.User("Lass die Karte prüfen")
	root.Spawn(ChildID, "karte", "Prüfe die Karte", "Die Karte stimmt.")
	root.Answer("Die Karte stimmt.")
	root.Add(Entry{"type": "checkpoint", "id": "checkpoint-compaction-" + root.action(), "kind": "compaction",
		"message": "Context compacted", "details": map[string]any{"attempt": 1, "summaryLength": 40, "trigger": "manual"}})
	root.Publish(t)

	child := New(saveDir, Session{ID: ChildID, Kind: "subagent", Parent: RootID, Cwd: "/home/mara/hafen"})
	child.User("Prüfe die Karte")
	child.actions = 1 // the next action ID is one of the parent's
	child.Bash("ls karten", "nord.txt\n")
	child.Answer("Die Karte stimmt.")
	child.Publish(t)

	fork := New(saveDir, Session{ID: ForkID, Kind: "fork", Parent: RootID, Cwd: cwd, Title: "Kompass kalibrieren"})
	fork.clock = Start.Add(time.Hour)
	for i, m := range []struct{ role, text string }{
		{"user", "Kalibriere den Kompass"}, {"assistant", "Die Nadel zeigt nach Norden."},
	} {
		// The gap in the numbers is where the source has a tool call.
		fork.Add(Entry{"type": "message", "id": fmt.Sprintf("imported-%d", i*3+1), "role": m.role, "source": "harness", "content": text(m.text)})
	}
	fork.Turn("Und nach Süden?", "Süden liegt gegenüber.")
	fork.Publish(t)
}
