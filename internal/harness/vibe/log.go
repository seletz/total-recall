package vibe

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// The layout "log" (store_format_minor 12) appends to a log instead of writing
// generations: logs/<first sequence>-<log id>.jsonl, one record per line. A
// "checkpoint" record names the documents of a state, in documents/, and the
// records after it say what happened since. Older logs and sealed, compressed
// ones are not needed: every log starts with a checkpoint.

const logsDir, documentsDir = "logs", "documents"

var logName = regexp.MustCompile(`^[0-9]{16}-[0-9a-f]{32}\.jsonl$`)

// Types of log records that carry the history; the other known ones are of
// no interest here.
const (
	recordCheckpoint = "checkpoint"
	recordHeader     = "log_header"
	recordAdvanced   = "projection_advanced"
	recordDelta      = "projection_delta"
	recordRelocated  = "session_relocated"
)

// knownRecordTypes are those Vibe 3.2.8 reads. Another one may change the
// history, so a session with one is not read.
var knownRecordTypes = []string{recordCheckpoint, recordHeader, "turn", recordAdvanced, recordDelta, recordRelocated,
	"command_reserved", "core_input", "action_intent", "action_result", "process_operation_dispatched",
	"process_state_changed", "process_notification_submitted", "callback_registered", "callback_resolved",
	"receipt_succeeded", "receipt_failed"}

type logRecord struct {
	Sequence int64           `json:"sequence"`
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload"`
}

// deltaOp is one operation of a projection delta on the history.
type deltaOp struct {
	Op      string       `json:"op"`
	ID      string       `json:"id"`      // replace_entry, remove_entry
	Entry   *entry       `json:"entry"`   // append_entry, replace_entry
	Entries []entry      `json:"entries"` // set_history_entries
	State   *publicState `json:"state"`   // set_envelope
}

// change is what a record after the checkpoint does to the state.
type change struct {
	Delta    []deltaOp        `json:"delta"`
	Snapshot *publicState     `json:"snapshot"`
	Metadata *sessionMetadata `json:"metadata"`
}

// newestLog returns the path of the log Vibe writes; none is fs.ErrNotExist.
func newestLog(dir string) (string, error) {
	es, err := os.ReadDir(filepath.Join(dir, logsDir))
	if err != nil {
		return "", err
	}
	// The names sort by the first sequence, then the log ID.
	for _, e := range slices.Backward(es) {
		if logName.MatchString(e.Name()) {
			return filepath.Join(dir, logsDir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("vibe: %s: no log: %w", dir, fs.ErrNotExist)
}

// loadLog reads the newest checkpoint of the log and applies the records after
// it.
func (a *Adapter) loadLog(ctx context.Context, dir, log string, cursor int64) (*state, error) {
	checkpoint, changes, err := a.readLog(log)
	if err != nil {
		return nil, err
	}
	var c struct {
		Projection document `json:"projection_state"`
		Runtime    document `json:"runtime_state"`
	}
	if err := json.Unmarshal(checkpoint, &c); err != nil {
		return nil, fmt.Errorf("vibe: %s: checkpoint: %w", log, err)
	}
	st, err := a.readDocuments(filepath.Join(dir, documentsDir), c.Projection, c.Runtime)
	if err != nil {
		return nil, err
	}
	// Anything but appending may touch an entry in any chunk.
	if slices.ContainsFunc(changes, change.rewrites) {
		cursor = 0
	}
	if err := a.finish(ctx, dir, st, c.Projection.Chunks, cursor); err != nil {
		return nil, err
	}
	for _, ch := range changes {
		if st.entries, err = st.apply(ch); err != nil {
			return nil, fmt.Errorf("vibe: %s: %w", log, err)
		}
	}
	return st, nil
}

// rewrites reports whether the change does more to the history than append.
func (c change) rewrites() bool {
	return c.Snapshot != nil || slices.ContainsFunc(c.Delta, func(o deltaOp) bool {
		return o.Op != "append_entry" && o.Op != "set_envelope"
	})
}

// apply returns the entries after the change and updates the facts it has.
func (s *state) apply(ch change) ([]entry, error) {
	es := s.entries
	if ch.Metadata != nil {
		s.runtime.Metadata = *ch.Metadata
	}
	if ch.Snapshot != nil {
		es = slices.Clone(ch.Snapshot.History.Entries)
		s.projection.Snapshot.Session = ch.Snapshot.Session
	}
	for _, o := range ch.Delta {
		byID := func(e entry) bool { return e.ID == o.ID }
		switch {
		case o.Op == "append_entry" && o.Entry != nil:
			es = append(es, *o.Entry)
		case o.Op == "replace_entry" && o.Entry != nil:
			i := slices.IndexFunc(es, byID)
			if i < 0 {
				return nil, fmt.Errorf("delta replaces the absent entry %s", o.ID)
			}
			es[i] = *o.Entry
		case o.Op == "remove_entry":
			n := len(es)
			if es = slices.DeleteFunc(es, byID); len(es) == n {
				return nil, fmt.Errorf("delta removes the absent entry %s", o.ID)
			}
		case o.Op == "set_history_entries":
			es = slices.Clone(o.Entries)
		case o.Op == "set_envelope" && o.State != nil:
			s.projection.Snapshot.Session = o.State.Session
		default:
			return nil, formatError{record: "delta " + cmp.Or(o.Op, "without op")}
		}
	}
	return es, nil
}

// readLog reads a log from its end: it returns the payload of the newest
// checkpoint and what the records after it change, oldest first. A line without
// its newline is still being written, and one without a digest of its own is a
// write a crash cut short; neither is a record. A lost record shows as a gap in
// the sequence.
func (a *Adapter) readLog(path string) (checkpoint json.RawMessage, changes []change, err error) {
	b, err := a.readFile(path)
	if err != nil {
		return nil, nil, err
	}
	b = b[:bytes.LastIndexByte(b, '\n')+1]
	var newer int64
	for len(b) > 0 {
		b = b[:len(b)-1]
		start := bytes.LastIndexByte(b, '\n') + 1
		line := b[start:]
		b = b[:start]
		if !sealed(line) {
			a.logf("vibe: %s: unreadable line at byte %d skipped", path, start)
			continue
		}
		var r logRecord
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, nil, fmt.Errorf("vibe: %s: record at byte %d: %w", path, start, err)
		}
		if newer != 0 && r.Sequence != newer-1 {
			return nil, nil, fmt.Errorf("vibe: %s: sequence gap before %d", path, newer)
		}
		newer = r.Sequence
		switch {
		case r.Type == recordCheckpoint:
			slices.Reverse(changes)
			return r.Payload, changes, nil
		case r.Type == recordAdvanced || r.Type == recordDelta || r.Type == recordRelocated:
			var ch change
			if err := json.Unmarshal(r.Payload, &ch); err != nil {
				return nil, nil, fmt.Errorf("vibe: %s: record %d: %w", path, r.Sequence, err)
			}
			changes = append(changes, ch)
		case !slices.Contains(knownRecordTypes, r.Type):
			return nil, nil, formatError{record: r.Type}
		}
		if r.Type == recordHeader {
			break
		}
	}
	return nil, nil, fmt.Errorf("vibe: %s: no checkpoint", path)
}

// sealed reports whether the line carries the SHA-256 of itself without it.
func sealed(line []byte) bool {
	const field = `,"record_sha256":"`
	i := bytes.LastIndex(line, []byte(field))
	end := i + len(field) + 2*sha256.Size
	if i < 0 || end >= len(line) || line[end] != '"' {
		return false
	}
	h := sha256.New()
	h.Write(line[:i])
	h.Write(line[end+1:])
	return hex.EncodeToString(h.Sum(nil)) == string(line[i+len(field):end])
}
