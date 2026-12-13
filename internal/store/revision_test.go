package store

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

// TestRevision checks the change tracking of schema v12: every insert, and
// every update that changes a value, of a tracked table raises the revision
// and stamps the row; a deletion records its revision in deleted_rev.
func TestRevision(t *testing.T) {
	for _, c := range []struct {
		name    string
		q       string
		stamped []string // table:key of the rows stamped with the new revision; nil: revision unchanged
		deleted bool     // deleted_rev is set
	}{
		{name: "actor (reindex --actors)", q: "UPDATE events SET actor = 'peer' WHERE id = 'claude:m1-2'", stamped: []string{"events:claude:m1-2"}},
		{name: "input_kind", q: "UPDATE events SET input_kind = 'pasted' WHERE id = 'claude:m1-1'", stamped: []string{"events:claude:m1-1"}},
		{name: "raw (ingest --rewrite-raw)", q: "UPDATE events SET raw = NULL, raw_truncated = 1 WHERE id = 'claude:m1-1'", stamped: []string{"events:claude:m1-1"}},
		{name: "text and tokens of two events", q: "UPDATE events SET text = 'x', tokens_in = 7 WHERE id IN ('claude:m1-a', 'claude:m1-t')", stamped: []string{"events:claude:m1-a", "events:claude:m1-t"}},
		{name: "same values", q: "UPDATE events SET actor = actor, raw = raw, text = text", stamped: nil},
		{name: "session git root (ingest --regit)", q: "UPDATE sessions SET git_root = '/w' WHERE id = 'claude:m1'", stamped: []string{"sessions:claude:m1"}},
		{name: "session end and title", q: "UPDATE sessions SET ended_at = '2026-01-06T00:00:00.000Z', ai_title = 't' WHERE id = 'other:o1'", stamped: []string{"sessions:other:o1"}},
		{name: "session unchanged (upsert)", q: "UPDATE sessions SET harness = harness, ended_at = ended_at", stamped: nil},
		{name: "new session", q: "INSERT INTO sessions (id, harness) VALUES ('claude:n1', 'claude')", stamped: []string{"sessions:claude:n1"}},
		{name: "new event", q: "INSERT INTO events (id, session_id, ts, kind, role, actor) VALUES ('claude:m1-9', 'claude:m1', '2026-01-05T09:30:00.000Z', 'message', 'user', 'human')",
			stamped: []string{"events:claude:m1-9"}},
		{name: "new meta record", q: "INSERT INTO session_meta (id, session_id, type, raw) VALUES ('claude:mt1', 'claude:m1', 'mode', x'00')", stamped: []string{"session_meta:claude:mt1"}},
		{name: "meta raw replaced", q: "UPDATE session_meta SET raw = x'01' WHERE id = 'claude:mt0'", stamped: []string{"session_meta:claude:mt0"}},
		{name: "memory file changed", q: "UPDATE memory_files SET size = 9 WHERE path = 'a.md'", stamped: []string{"memory_files:a.md"}},
		{name: "new memory version", q: "INSERT INTO memory_versions (file_id, ts, observed_at, bytes) SELECT id, '2026-01-06T00:00:00.000Z', '2026-01-06T00:00:00.000Z', 9 FROM memory_files",
			stamped: []string{"memory_versions:2"}},
		{name: "event deleted", q: "DELETE FROM events WHERE id = 'other:o1-1'", stamped: []string{}, deleted: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _ := openTestStore(t)
			seedUserMessages(t, s)
			for _, q := range []string{
				"INSERT INTO session_meta (id, session_id, type, raw) VALUES ('claude:mt0', 'claude:m1', 'mode', x'00')",
				"INSERT INTO memory_projects (harness, key) VALUES ('claude', 'p')",
				"INSERT INTO memory_files (project_id, path, size) SELECT id, 'a.md', 1 FROM memory_projects",
				"INSERT INTO memory_versions (file_id, ts, observed_at, bytes) SELECT id, '2026-01-05T00:00:00.000Z', '2026-01-05T00:00:00.000Z', 1 FROM memory_files",
			} {
				if _, err := s.db().ExecContext(ctx, q); err != nil {
					t.Fatal(err)
				}
			}
			before, err := s.Revision(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if before.Revision == 0 || before.DeletedAt != 0 {
				t.Fatalf("seeded archive: %+v, want inserts counted", before)
			}
			if _, err := s.db().ExecContext(ctx, c.q); err != nil {
				t.Fatal(err)
			}
			after, err := s.Revision(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got := after.Revision > before.Revision; got != (c.stamped != nil) {
				t.Errorf("revision %d -> %d, want a change: %v", before.Revision, after.Revision, c.stamped != nil)
			}
			if want := int64(len(c.stamped)); c.stamped != nil && !c.deleted && after.Revision-before.Revision != want {
				t.Errorf("revision %d -> %d, want +%d (one per row)", before.Revision, after.Revision, want)
			}
			stamped := stampedAbove(t, s, before.Revision)
			if c.stamped == nil {
				c.stamped = []string{}
			}
			if !slices.Equal(stamped, c.stamped) {
				t.Errorf("stamped above %d = %v, want %v", before.Revision, stamped, c.stamped)
			}
			if got := after.DeletedAt == after.Revision && after.DeletedAt > 0; got != c.deleted {
				t.Errorf("deleted_rev = %d (revision %d), want set: %v", after.DeletedAt, after.Revision, c.deleted)
			}
		})
	}
}

// stampedAbove lists the rows of the tracked tables with changed_rev above
// rev as table:key, sorted.
func stampedAbove(t *testing.T, s *Store, rev int64) []string {
	t.Helper()
	r := strconv.FormatInt(rev, 10)
	_, rows, err := s.Query(ctx, `
		SELECT 'sessions:' || id FROM sessions WHERE changed_rev > `+r+`
		UNION ALL SELECT 'events:' || id FROM events WHERE changed_rev > `+r+`
		UNION ALL SELECT 'session_meta:' || id FROM session_meta WHERE changed_rev > `+r+`
		UNION ALL SELECT 'memory_files:' || path FROM memory_files WHERE changed_rev > `+r+`
		UNION ALL SELECT 'memory_versions:' || seq FROM memory_versions WHERE changed_rev > `+r+`
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, row := range rows {
		out = append(out, fmt.Sprint(row[0]))
	}
	return out
}

// TestRevisionColumns checks that the triggers compare every column of
// the tracked tables: a migration that adds a column must add it to
// revisionTables and recreate the triggers.
func TestRevisionColumns(t *testing.T) {
	s, _ := openTestStore(t)
	for _, tb := range revisionTables {
		_, rows, err := s.Query(ctx, "SELECT name FROM pragma_table_xinfo('"+tb.name+"') WHERE hidden = 0 AND name NOT IN ('changed_rev', 'assign_rev') ORDER BY cid")
		if err != nil {
			t.Fatal(err)
		}
		var cols []string
		for _, r := range rows {
			cols = append(cols, fmt.Sprint(r[0]))
		}
		if !slices.Equal(cols, tb.cols) {
			t.Errorf("%s: columns %v, triggers compare %v", tb.name, cols, tb.cols)
		}
	}
}

// TestRevisionPerBatch checks that WriteBatchOpts stamps the events and
// meta records of a batch with one new revision, above every earlier
// stamp, and that a batch that inserts nothing new stamps nothing.
func TestRevisionPerBatch(t *testing.T) {
	s, _ := openTestStore(t)
	seedUserMessages(t, s)
	before, _ := s.Revision(ctx)
	evs := []model.Event{
		ev("claude:b1", "claude:m1", "2026-01-05T10:00:00Z", model.ActorHuman, model.KindMessage, "user", "one"),
		ev("claude:b2", "claude:m1", "2026-01-05T10:01:00Z", model.ActorAgent, model.KindMessage, "assistant", "two"),
	}
	meta := []model.Meta{{ID: "claude:bm", SessionID: "claude:m1", Type: "mode", Raw: `{"type":"mode"}`}}
	if _, err := s.WriteBatchOpts(ctx, SourceState{}, nil, evs, WriteOptions{Meta: meta}); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Revision(ctx)
	// The session's end moves with the new events: its trigger raises
	// once, the batch once for its events and meta records.
	if after.Revision != before.Revision+2 {
		t.Errorf("revision %d -> %d, want +2 (session, batch)", before.Revision, after.Revision)
	}
	want := []string{"events:claude:b1", "events:claude:b2", "session_meta:claude:bm", "sessions:claude:m1"}
	if got := stampedAbove(t, s, before.Revision); !slices.Equal(got, want) {
		t.Errorf("stamped = %v, want %v", got, want)
	}
	if n := countRows(t, s, fmt.Sprintf("SELECT count(*) FROM events WHERE changed_rev = %d", after.Revision)); n != 2 {
		t.Errorf("events with revision %d = %d, want 2", after.Revision, n)
	}
	// The same batch again: nothing new, nothing stamped.
	if _, err := s.WriteBatchOpts(ctx, SourceState{}, nil, evs, WriteOptions{Meta: meta}); err != nil {
		t.Fatal(err)
	}
	if got := stampedAbove(t, s, after.Revision); len(got) != 0 {
		t.Errorf("stamped by a repeated batch = %v", got)
	}
	// ... and the revision stays: a revision no row carries would make a
	// reader (analytics build, push) look for changes that are not there.
	if again, _ := s.Revision(ctx); again.Revision != after.Revision {
		t.Errorf("repeated batch moved the revision %d -> %d", after.Revision, again.Revision)
	}
}
