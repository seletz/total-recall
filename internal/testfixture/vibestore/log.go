package vibestore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// LogMinor is the store_format_minor of CURRENT of a log session.
const LogMinor = 12

// logState is what the log of a session holds so far.
type logState struct {
	files    int    // logs started
	path     string // the newest one
	previous any    // record_sha256 of the last record, nil before the first
	entries  []Entry
	cwd      string
}

// LogPath is the newest log of a session with Session.Log.
func (s *Store) LogPath() string { return s.log.path }

// publishLog appends a checkpoint to the log, starting one if there is none.
func (s *Store) publishLog(t failer) {
	t.Helper()
	if s.log.path == "" {
		s.startLog(t)
		return
	}
	s.checkpoint(t)
}

// StartLog begins a new log that continues the newest one, with a checkpoint
// of the current state; the older log stays.
func (s *Store) StartLog(t testing.TB) {
	t.Helper()
	s.startLog(t)
}

func (s *Store) startLog(t failer) {
	t.Helper()
	first := s.log.path == ""
	s.log.files++
	id := fmt.Sprintf("%032x", s.log.files)
	s.log.path = filepath.Join(s.Dir(), "logs", fmt.Sprintf("%016d-%s.jsonl", s.sequence+1, id))
	s.log.previous = nil
	write(t, s.log.path, nil)
	s.record(t, "log_header", map[string]any{"log_id": id, "session_id": s.session.ID, "created_at": s.stamp()})
	s.checkpoint(t)
	if first {
		parent, _ := s.parent()
		write(t, filepath.Join(s.Dir(), "CURRENT"), encode(t, map[string]any{"store_format": Format,
			"store_format_minor": LogMinor, "session_id": s.session.ID, "layout": "log"}))
		if s.session.Kind != "subagent" {
			s.writeMeta(t, parent)
		}
	}
}

func (s *Store) stamp() string { return s.clock.UTC().Format(time.RFC3339) }

// document stores v under its digest and returns its descriptor.
func (s *Store) document(t failer, v any) map[string]any {
	t.Helper()
	b := encode(t, v)
	name := sum(b) + ".json"
	return map[string]any{"path": name, "sha256": write(t, filepath.Join(s.Dir(), "documents", name), b)}
}

// checkpoint writes the documents of the current state, then their record.
func (s *Store) checkpoint(t failer) {
	t.Helper()
	projection := s.document(t, s.projection([]any{}))
	projection["chunks"] = s.writeChunks(t)
	core := s.document(t, map[string]any{"checkpoint_version": 1})
	core["checkpoint_version"] = 1
	s.record(t, "checkpoint", map[string]any{"kind": "turn", "created_at": s.stamp(), "execution_state": "quiescent",
		"checkpoint": core, "runtime_state": s.document(t, s.runtime()), "projection_state": projection})
	s.journal = nil
	s.remember(t)
	if s.session.Kind != "subagent" {
		parent, _ := s.parent()
		s.writeMeta(t, parent)
	}
}

// remember keeps a copy of what the log now says, so that changes made to an
// entry afterwards are seen.
func (s *Store) remember(t failer) {
	t.Helper()
	s.log.entries = nil
	d := json.NewDecoder(bytes.NewReader(encode(t, s.entries)))
	d.UseNumber()
	if err := d.Decode(&s.log.entries); err != nil {
		t.Fatal(err)
	}
	s.log.cwd = s.cwd
}

// record appends one line to the newest log. Its digest is that of the line
// without the digest.
func (s *Store) record(t failer, typ string, payload any) {
	t.Helper()
	s.sequence++
	line := encode(t, map[string]any{"type": typ, "sequence": s.sequence, "payload": payload,
		"recovery_journal_record_version": 1, "previous_record_sha256": s.log.previous})
	digest := sum(line)
	i := bytes.LastIndex(line, []byte(`,"recovery_journal_record_version":`))
	line = slices.Concat(line[:i], []byte(`,"record_sha256":"`+digest+`"`), line[i:])
	s.log.previous = digest
	appendFile(t, s.log.path, line)
}

func appendFile(t failer, path string, b []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, werr := f.Write(b)
	if cerr := f.Close(); werr != nil || cerr != nil {
		t.Fatal(werr, cerr)
	}
}

// Append writes what changed since the last write as the records of a running
// turn: the calls of the model, a /cd and the delta of the history. There is
// no checkpoint, so the documents stay behind.
func (s *Store) Append(t testing.TB) {
	t.Helper()
	for _, id := range s.journal {
		s.record(t, "action_result", map[string]any{"action_id": id, "state": "succeeded"})
	}
	s.journal = nil
	payload := map[string]any{"watermark": s.sequence, "delta": s.delta(t)}
	typ := "projection_delta"
	if s.cwd != s.log.cwd {
		typ = "session_relocated"
		payload["metadata"], payload["plugin_lock"] = s.metadata(), map[string]any{}
	}
	s.record(t, typ, payload)
	s.remember(t)
}

// Advance is Append with the whole public state instead of a delta.
func (s *Store) Advance(t testing.TB) {
	t.Helper()
	s.journal = nil
	s.record(t, "projection_advanced", map[string]any{"watermark": s.sequence, "snapshot": s.publicState(s.entries)})
	s.remember(t)
}

// delta is the operations that make the logged history into the current one:
// removals, appends and replacements by ID and, when those would not keep the
// order, the whole list. The envelope carries the rest of the state.
func (s *Store) delta(t testing.TB) []any {
	t.Helper()
	old := map[any]string{}
	for _, e := range s.log.entries {
		old[e["id"]] = string(encode(t, e))
	}
	now := map[any]bool{}
	for _, e := range s.entries {
		now[e["id"]] = true
	}
	var ops []any
	var order []any // the IDs after the ops
	for _, e := range s.log.entries {
		if now[e["id"]] {
			order = append(order, e["id"])
		} else {
			ops = append(ops, map[string]any{"op": "remove_entry", "id": e["id"]})
		}
	}
	for _, e := range s.entries {
		switch before, ok := old[e["id"]]; {
		case !ok:
			ops, order = append(ops, map[string]any{"op": "append_entry", "entry": e}), append(order, e["id"])
		case before != string(encode(t, e)):
			ops = append(ops, map[string]any{"op": "replace_entry", "id": e["id"], "entry": e})
		}
	}
	if !slices.EqualFunc(order, s.entries, func(id any, e Entry) bool { return id == e["id"] }) {
		ops = []any{map[string]any{"op": "set_history_entries", "entries": s.entries}}
	}
	return append(ops, map[string]any{"op": "set_envelope", "state": s.publicState([]any{})})
}

// Record appends a record of any type to the newest log, as a later Vibe
// might.
func (s *Store) Record(t testing.TB, typ string, payload any) {
	t.Helper()
	s.record(t, typ, payload)
}
