package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store/rawz"
)

// openAtVersion creates a database at path with only migrations 1..k applied.
func openAtVersion(t *testing.T, path string, k int) {
	t.Helper()
	if err := CreateAtVersion(path, k); err != nil {
		t.Fatalf("create at version %d: %v", k, err)
	}
}

// sampleRaw is the raw line of event e1 as an archive before v5 stored it:
// a user record with Claude Code's bookkeeping, as text. Migration 5
// compresses it; since #180 it no longer trims it (the trimmer is gone),
// so a line migrated today stays whole.
const sampleRaw = `{"type":"user","uuid":"e1","sessionId":"s1","cwd":"/w","junk":{"big":"bookkeeping"},"message":{"role":"user","content":"hello migration world"}}`

// sampleRawV5 is the extract an archive written by v5 (before #180) holds
// for e1: migration 6 leaves it as it is, ingest --reread --rewrite-raw
// replaces it from the transcript.
const sampleRawV5 = `{"message":{"role":"user","content":"hello migration world"},"type":"user","uuid":"e1"}`

// sampleBlob is an attachment an archive at v6 or later holds.
var sampleBlob = []byte("\x89PNG\r\n\x1a\nmigration picture")

// sampleRows inserts rows using only columns that exist since version 1, so
// they are valid at every historical version.
var sampleRows = []string{
	`INSERT INTO sources (path, harness, size, mtime, "offset", ingested_at)
		VALUES ('/p/a.jsonl', 'claude', 100, '2026-10-01T10:00:00.000Z', 90, '2026-10-01T10:00:01.000Z')`,
	`INSERT INTO sessions (id, harness, native_id, name, agent_name, cwd, git_remote_url, started_at, ended_at)
		VALUES ('claude:s1', 'claude', 's1', 'Title', 'agent', '/w', 'https://github.com/o/r',
			'2026-10-01T10:00:00.000Z', '2026-10-01T11:00:00.000Z')`,
	// s0 is the session s1 continues (migration 4 adds the link columns;
	// the test sets them after migrating).
	`INSERT INTO sessions (id, harness, native_id, name, cwd, started_at, ended_at)
		VALUES ('claude:s0', 'claude', 's0', 'Earlier', '/w', '2026-09-30T10:00:00.000Z', '2026-09-30T11:00:00.000Z')`,
	// s2 holds the human inputs migration 10 classifies.
	`INSERT INTO sessions (id, harness, native_id, cwd, started_at, ended_at)
		VALUES ('claude:s2', 'claude', 's2', '/w', '2026-10-03T10:00:00.000Z', '2026-10-03T11:00:00.000Z')`,
	// A session of another harness: no trimmer, its raw is only compressed.
	`INSERT INTO sessions (id, harness, native_id, cwd, started_at, ended_at)
		VALUES ('other:x1', 'other', 'x1', '/w', '2026-10-02T10:00:00.000Z', '2026-10-02T11:00:00.000Z')`,
	`INSERT INTO dirs (cwd, git_root, git_remote_url, resolved_at)
		VALUES ('/w', '/w', 'https://github.com/o/r', '2026-10-01T10:00:00.000Z')`,
}

// sampleEvents are the event rows of sampleRows, in the columns of a
// version before 5 (source_path, raw as text) and of version 5 or later
// (source_id, raw as a compressed blob). e1: the raw line above, source
// known. e2: a source that has no sources row (migration 5 creates one).
// e3: raw dropped for size. x1: another harness, raw kept as it is. From
// version 6 on, e3 has an attachment (blobs, event_blobs).
// inputKindRows are the human inputs of session s2 as (id, actor, text, raw
// line, kind migration 10 derives; "" stays NULL): the raw line decides typed
// against remote, the text alone decides bash and pasted.
var inputKindRows = []struct{ id, actor, text, raw, want string }{
	{"claude:i1", "human", "typed words", `{"type":"user","entrypoint":"cli","origin":{"kind":"human"}}`, "typed"},
	{"claude:i2", "human", "<pasted_content id=\"1\">x</pasted_content id=\"1\">", "", "pasted"},
	{"claude:i3", "human", "<bash-input>ls</bash-input>", "", "bash"},
	{"claude:i4", "human", "from the phone", `{"type":"user","entrypoint":"remote"}`, "remote"},
	{"claude:i5", "human", "no raw line", "", ""},
	{"claude:i6", "human", "garbled raw", "not json", ""},
	{"claude:i7", "agent", "<bash-input>ls</bash-input>", `{"type":"user"}`, ""},
	{"claude:i8", "peer", "Another Claude session sent a message: hi", `{"type":"user","origin":{"kind":"peer"}}`, ""},
}

func sampleEvents(version int) []struct {
	q    string
	args []any
} {
	type r = struct {
		q    string
		args []any
	}
	if version < 5 {
		q := `INSERT INTO events (id, session_id, ts, kind, role, actor, text, source_path, source_offset, raw) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		var in []r
		for i, k := range inputKindRows {
			var raw any
			if k.raw != "" {
				raw = k.raw
			}
			in = append(in, r{q, []any{k.id, "claude:s2", "2026-10-03T10:0" + fmt.Sprint(i) + ":00.000Z", "message", "user", k.actor, k.text, "/p/a.jsonl", 100 + i, raw}})
		}
		return append(in, []r{
			{q, []any{"claude:e1", "claude:s1", "2026-10-01T10:00:00.000Z", "message", "user", "human", "hello migration world", "/p/a.jsonl", 0, sampleRaw}},
			{q, []any{"claude:e2", "claude:s1", "2026-10-01T10:01:00.000Z", "message", "assistant", "agent", "reply", "/p/gone.jsonl", 10, `{"type":"assistant","noise":1}`}},
			{q, []any{"claude:e3", "claude:s1", "2026-10-01T10:02:00.000Z", "tool_result", "tool", "tool", "big result", "/p/a.jsonl", 20, nil}},
			{q, []any{"other:x1", "other:x1", "2026-10-02T10:00:00.000Z", "message", "user", "human", "foreign", "/q/x.log", 0, `{"foreign":"record","junk":1}`}},
		}...)
	}
	q := `INSERT INTO events (id, session_id, ts, kind, role, actor, text, source_id, source_offset, raw) VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT id FROM sources WHERE path = ?), ?, ?)`
	rows := []r{
		{`INSERT INTO sources (path, harness) VALUES ('/p/gone.jsonl', 'claude'), ('/q/x.log', 'other')`, nil},
		{q, []any{"claude:e1", "claude:s1", "2026-10-01T10:00:00.000Z", "message", "user", "human", "hello migration world", "/p/a.jsonl", 0, rawz.Encode(sampleRawV5)}},
		{q, []any{"claude:e2", "claude:s1", "2026-10-01T10:01:00.000Z", "message", "assistant", "agent", "reply", "/p/gone.jsonl", 10, rawz.Encode(`{"type":"assistant"}`)}},
		{q, []any{"claude:e3", "claude:s1", "2026-10-01T10:02:00.000Z", "tool_result", "tool", "tool", "big result", "/p/a.jsonl", 20, nil}},
		{q, []any{"other:x1", "other:x1", "2026-10-02T10:00:00.000Z", "message", "user", "human", "foreign", "/q/x.log", 0, rawz.Encode(`{"foreign":"record","junk":1}`)}},
	}
	for i, k := range inputKindRows {
		var raw any
		if k.raw != "" {
			raw = rawz.Encode(k.raw)
		}
		rows = append(rows, r{q, []any{k.id, "claude:s2", "2026-10-03T10:0" + fmt.Sprint(i) + ":00.000Z", "message", "user", k.actor, k.text, "/p/a.jsonl", 100 + i, raw}})
	}
	if version >= 6 {
		rows = append(rows,
			r{`INSERT INTO blobs (sha256, media_type, bytes, encoding, data) VALUES (?, 'image/png', ?, '', ?)`, []any{blobref.Hash(sampleBlob), len(sampleBlob), sampleBlob}},
			r{`INSERT INTO event_blobs (event_id, position, sha256) VALUES ('claude:e3', 0, ?)`, []any{blobref.Hash(sampleBlob)}})
	}
	return rows
}

// TestMigrateFromEveryVersion builds a database at every historical schema
// version, fills it, migrates to the latest version and checks that the data
// survived and a pre-migration backup was written. New migrations are
// covered automatically.
func TestMigrateFromEveryVersion(t *testing.T) {
	for k := 1; k <= LatestSchemaVersion(); k++ {
		t.Run(fmt.Sprintf("from v%d", k), func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "archive.db")
			openAtVersion(t, p, k)
			db, err := sql.Open("sqlite", dsn(p))
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range sampleRows {
				if _, err := db.ExecContext(ctx, q); err != nil {
					t.Fatalf("v%d: %s: %v", k, q, err)
				}
			}
			for _, e := range sampleEvents(k) {
				if _, err := db.ExecContext(ctx, e.q, e.args...); err != nil {
					t.Fatalf("v%d: %s: %v", k, e.q, err)
				}
			}
			// Project memory (v8 on): a project with a file and a version.
			// From v12 on the rows carry a revision; migration 13 rebuilds
			// memory_projects and must keep ids, rows and revisions.
			if k >= 8 {
				for _, q := range []string{
					`INSERT INTO memory_projects (id, harness, key, cwd) VALUES (7, 'claude', '-w', '/w')`,
					`INSERT INTO memory_files (id, project_id, path, sha256, size, mtime) VALUES (5, 7, 'MEMORY.md', NULL, 0, NULL)`,
					`INSERT INTO memory_versions (file_id, ts, observed_at, sha256, bytes) VALUES (5, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL, 0)`,
				} {
					if _, err := db.ExecContext(ctx, q); err != nil {
						t.Fatalf("v%d: %s: %v", k, q, err)
					}
				}
			}
			// From v14 on a project has a root; migration 15 keeps it.
			if k >= 14 {
				if _, err := db.ExecContext(ctx, `UPDATE memory_projects SET root = '/r' WHERE id = 7`); err != nil {
					t.Fatal(err)
				}
			}
			// A source of a database harness (cursor, not a byte offset) on
			// the same path name as nothing else: id and cursor survive.
			if k >= 5 {
				if _, err := db.ExecContext(ctx, `INSERT INTO sources (id, path, harness, "offset") VALUES (40, '/p/crush.db', 'crush', 123456789)`); err != nil {
					t.Fatal(err)
				}
			}
			// Token counts: e2 has usage in its raw line, e3 has counts but no
			// raw, x1 has counts and a raw line without usage. Migration 9
			// fills the cache columns of e2 only.
			e2raw := any(`{"type":"assistant","message":{"usage":{"input_tokens":10,"cache_creation_input_tokens":20,"cache_read_input_tokens":70,"output_tokens":5}}}`)
			if k >= 5 {
				e2raw = rawz.Encode(e2raw.(string))
			}
			for _, q := range []struct {
				q    string
				args []any
			}{
				{"UPDATE events SET tokens_in = 100, tokens_out = 5, raw = ? WHERE id = 'claude:e2'", []any{e2raw}},
				{"UPDATE events SET tokens_in = 5, tokens_out = 1 WHERE id = 'claude:e3'", nil},
				{"UPDATE events SET tokens_in = 7 WHERE id = 'other:x1'", nil},
			} {
				if _, err := db.ExecContext(ctx, q.q, q.args...); err != nil {
					t.Fatalf("v%d: %s: %v", k, q.q, err)
				}
			}
			// From v16 on a session with a tenant whose title changed
			// later: its changed_rev is above the revision of its
			// assignment. Migration 17 starts assign_rev at changed_rev.
			if k >= 16 {
				for _, q := range []string{
					`INSERT INTO sessions (id, harness, native_id, tenant, tenant_source) VALUES ('claude:t1', 'claude', 't1', 'acme', 'manual')`,
					`UPDATE sessions SET ai_title = 'later title' WHERE id = 'claude:t1'`,
				} {
					if _, err := db.ExecContext(ctx, q); err != nil {
						t.Fatalf("v%d: %s: %v", k, q, err)
					}
				}
			}
			// From v18 on memory projects have a tenant: one assigned by a
			// rule and one on the review list.
			if k >= 18 {
				for _, q := range []string{
					`UPDATE memory_projects SET tenant = 'acme', tenant_source = 'rule' WHERE id = 7`,
					`INSERT INTO memory_projects (id, host, harness, key, tenant_review, tenant_candidates) VALUES (8, 'host-a', 'claude', '-x', 'ambiguous', '["acme","globex"]')`,
				} {
					if _, err := db.ExecContext(ctx, q); err != nil {
						t.Fatalf("v%d: %s: %v", k, q, err)
					}
				}
			}
			if k >= 3 { // raw_truncated arrives with v3
				if _, err := db.ExecContext(ctx, "UPDATE events SET raw_truncated = 1 WHERE id = 'claude:e3'"); err != nil {
					t.Fatal(err)
				}
			}
			_ = db.Close()

			// Open never migrates an existing database: an older one is
			// refused and left as it is.
			if k < LatestSchemaVersion() {
				if _, err := Open(p); !errors.Is(err, ErrSchemaOutdated) {
					t.Fatalf("Open on v%d = %v, want ErrSchemaOutdated", k, err)
				}
				plan, err := PlanMigration(ctx, p)
				if err != nil || plan.From != k || plan.To != LatestSchemaVersion() || len(plan.Steps) != LatestSchemaVersion()-k ||
					plan.Steps[0].Version != k+1 || plan.Backup != fmt.Sprintf("%s.pre-v%d.bak", p, k) || plan.NeedBytes <= plan.SizeBytes || plan.SizeBytes == 0 {
					t.Errorf("PlanMigration = %+v (%v)", plan, err)
				}
			}
			var logged []string
			var progress []Progress
			logf := func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
			res, err := Migrate(ctx, p, MigrateOptions{LockDir: filepath.Join(filepath.Dir(p), "locks"), Logf: logf,
				Progress: func(pr Progress) { progress = append(progress, pr) }})
			if err != nil {
				t.Fatalf("Migrate: %v", err)
			}
			if res.Plan.From != k || res.Plan.To != LatestSchemaVersion() {
				t.Errorf("result plan = %+v", res.Plan)
			}
			s, err := Open(p)
			if err != nil {
				t.Fatalf("Open after Migrate: %v", err)
			}
			defer func() { _ = s.Close() }()
			if v, _ := s.SchemaVersion(ctx); v != LatestSchemaVersion() {
				t.Errorf("version = %d, want %d", v, LatestSchemaVersion())
			}
			if s.MigrationPending() {
				t.Error("MigrationPending after Migrate")
			}
			// Before v5 the archive held the whole line as text and
			// migration 5 only compresses it now; a v5 archive holds the
			// extract that version wrote.
			rawE1 := sampleRaw
			if k >= 5 {
				rawE1 = sampleRawV5
			}
			// A database already at v9 never ran the migration: its rows stay NULL.
			wantCache := func(v string) string {
				if k >= 9 {
					return "NULL"
				}
				return v
			}
			checks := map[string]int{
				"SELECT count(*) FROM sources WHERE \"offset\" = 90":                        1,
				"SELECT count(*) FROM sessions WHERE name = 'Title' AND cwd = '/w'":         1,
				"SELECT count(*) FROM events WHERE text = 'hello migration world'":          1,
				"SELECT count(*) FROM events_fts WHERE events_fts MATCH 'migration'":        1,
				"SELECT count(*) FROM events_fts WHERE events_fts MATCH 'foreign'":          1,
				"SELECT count(*) FROM dirs WHERE git_root = '/w'":                           1,
				"SELECT count(*) FROM exchanges WHERE request = 'hello migration world'":    1,
				"SELECT count(*) FROM daily_activity WHERE repo = 'https://github.com/o/r'": 1,
				// Migration 5: raw compressed, readable through raw_text.
				"SELECT count(*) FROM events WHERE id = 'claude:e1' AND typeof(raw) = 'blob' AND raw_text(raw) = '" + rawE1 + "'":                      1,
				"SELECT count(*) FROM events WHERE id = 'other:x1' AND typeof(raw) = 'blob' AND raw_text(raw) = '{\"foreign\":\"record\",\"junk\":1}'": 1,
				"SELECT count(*) FROM events WHERE id = 'claude:e3' AND raw IS NULL AND raw_truncated = " + fmt.Sprint(max(min(k, 3)-2, 0)):            1,
				"SELECT count(*) FROM events WHERE raw IS NOT NULL AND typeof(raw) <> 'blob'":                                                          0,
				// source_path became source_id; the unknown source got a bare row.
				"SELECT count(*) FROM sources": 3 + min(max(k-4, 0), 1),
				"SELECT count(*) FROM sources WHERE path = '/p/gone.jsonl' AND harness = 'claude' AND \"offset\" = 0":                      1,
				"SELECT count(*) FROM sources WHERE path = '/q/x.log' AND harness = 'other'":                                               1,
				"SELECT count(*) FROM events e JOIN sources s ON s.id = e.source_id WHERE e.id = 'claude:e2' AND s.path = '/p/gone.jsonl'": 1,
				"SELECT count(*) FROM events WHERE source_id IS NULL":                                                                      0,
				"SELECT count(*) FROM pragma_table_info('events') WHERE name = 'source_path'":                                              0,
				"SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = 'events'":                                        6,
				"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN ('events_session_ts', 'events_ts')":                   2,
				"SELECT count(*) FROM sqlite_master WHERE type = 'view'":                                                                   2,
				"SELECT count(*) FROM sqlite_master WHERE name IN ('events_v5', 'sources_v5')":                                             0,
				// Migration 6: the blob tables exist; rows of a v6 archive survive.
				"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('blobs', 'event_blobs')": 2,
				"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'event_blobs_sha256'":      1,
				"SELECT count(*) FROM blobs":                                    min(max(k-5, 0), 1),
				"SELECT count(*) FROM event_blobs WHERE event_id = 'claude:e3'": min(max(k-5, 0), 1),
				// Migration 7: the meta table exists, empty, with its index.
				"SELECT count(*) FROM session_meta": 0,
				"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'session_meta_session'": 1,
				"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'meta_blobs'":           1,
				// Migration 8: the memory tables exist, empty, with their indexes.
				"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('memory_projects', 'memory_files', 'memory_versions', 'memory_fts')": 4,
				"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN ('memory_versions_file', 'memory_versions_sha256')":                   2,
				"SELECT count(*) FROM memory_versions": min(max(k-7, 0), 1),
				// Migration 9: the cache columns are filled from raw where it
				// has a usage, tokens_in is untouched, the rest stays NULL.
				"SELECT count(*) FROM events WHERE id = 'claude:e2' AND tokens_in = 100 AND tokens_cache_read IS " + wantCache("70") + " AND tokens_cache_write IS " + wantCache("20"): 1,
				"SELECT count(*) FROM events WHERE id IN ('claude:e3', 'other:x1', 'claude:e1') AND tokens_cache_read IS NULL AND tokens_cache_write IS NULL":                          3,
				"SELECT count(*) FROM events WHERE id = 'claude:e3' AND tokens_in = 5":                                                                                                 1,
			}
			// Migration 10: input_kind of human messages of the claude harness,
			// from raw and text; a database created at v10 never ran it.
			for _, ik := range inputKindRows {
				want := "'" + ik.want + "'"
				if ik.want == "" || k >= 10 {
					want = "NULL"
				}
				checks["SELECT count(*) FROM events WHERE id = '"+ik.id+"' AND input_kind IS "+want] = 1
			}
			e1Kind := "'typed'"
			if k >= 10 {
				e1Kind = "NULL"
			}
			checks["SELECT count(*) FROM events WHERE id = 'claude:e1' AND input_kind IS "+e1Kind] = 1
			checks["SELECT count(*) FROM events WHERE id IN ('claude:e2', 'claude:e3', 'other:x1') AND input_kind IS NULL"] = 3
			// Migration 11: the archive gets a random ID and no host yet
			// (the migration knows no configuration); sessions and events
			// are untouched.
			checks["SELECT count(*) FROM archive_meta WHERE key = 'archive_id' AND length(value) = 32 AND value NOT GLOB '*[^0-9a-f]*'"] = 1
			// Migration 12: change tracking starts at revision 0 and stamps
			// nothing (it moves no data): rows from before stay NULL. An
			// archive created at v12 had its triggers from the start: every
			// sample row was stamped on insert, the token updates above
			// stamped e2, e3 and x1 again.
			stampedRows := "SELECT count(*) FROM sessions WHERE changed_rev IS NOT NULL) + (SELECT count(*) FROM events WHERE changed_rev IS NOT NULL"
			if k < 12 {
				checks["SELECT count(*) FROM archive_meta WHERE key = 'revision' AND value = '0'"] = 1
				checks["SELECT ("+stampedRows+")"] = 0
			} else {
				checks["SELECT count(*) FROM archive_meta WHERE key = 'revision' AND CAST(value AS INTEGER) = (SELECT max(changed_rev) FROM events)"] = 1
				checks["SELECT count(*) FROM events WHERE changed_rev IS NULL"] = 0
				checks["SELECT count(*) FROM sessions WHERE changed_rev IS NULL"] = 0
			}
			checks["SELECT count(*) FROM archive_meta"] = 4 // archive_id, revision, deleted_rev, tenant_exits_pruned_rev
			checks["SELECT count(*) FROM archive_meta WHERE key = 'deleted_rev' AND value = '0'"] = 1
			for _, tb := range []string{"sessions", "events", "session_meta", "memory_files", "memory_versions"} {
				checks["SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = '"+tb+"' AND name GLOB '*_revision_*'"] = 3
				checks["SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = '"+tb+"_changed_rev'"] = 1
			}
			// Migration 13: sources and memory_projects are unique per host
			// now, rebuilt with their ids, offsets, cursors and the
			// revisions of the rows that point at them; every session is
			// this machine's (host ''); push_state and pool_hosts exist.
			if k >= 5 {
				checks["SELECT count(*) FROM sources WHERE id = 40 AND host = '' AND harness = 'crush' AND \"offset\" = 123456789"] = 1
			}
			checks["SELECT count(*) FROM sources WHERE host <> ''"] = 0
			checks["SELECT count(*) FROM sessions WHERE host <> ''"] = 0
			checks["SELECT count(*) FROM pragma_index_list('sources') WHERE \"unique\" = 1"] = 1
			checks["SELECT count(*) FROM pragma_index_list('memory_projects') WHERE \"unique\" = 1"] = 1
			// Migration 15: unique per host, harness, root and key.
			checks["SELECT count(*) FROM pragma_index_list('memory_projects') l, pragma_index_info(l.name) i WHERE l.\"unique\" = 1"] = 4
			checks["SELECT count(*) FROM sqlite_master WHERE name = 'memory_projects_v15'"] = 0
			checks["SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('push_state', 'pool_hosts')"] = 2
			checks["SELECT count(*) FROM sqlite_master WHERE name IN ('sources_v13', 'memory_projects_v13')"] = 0
			if k >= 8 {
				checks["SELECT count(*) FROM memory_projects WHERE id = 7 AND host = '' AND key = '-w' AND cwd = '/w'"] = 1
				checks["SELECT count(*) FROM memory_files f JOIN memory_projects p ON p.id = f.project_id WHERE f.id = 5 AND p.id = 7"] = 1
				checks["SELECT count(*) FROM memory_versions WHERE file_id = 5"] = 1
				// Migration 15: the root survives the rebuild ('' before v14).
				root := ""
				if k >= 14 {
					root = "/r"
				}
				checks["SELECT count(*) FROM memory_projects WHERE id = 7 AND root = '"+root+"'"] = 1
				stamped := "IS NULL"
				if k >= 12 {
					stamped = "IS NOT NULL"
				}
				checks["SELECT count(*) FROM memory_files WHERE id = 5 AND changed_rev "+stamped] = 1
				checks["SELECT count(*) FROM memory_versions WHERE file_id = 5 AND changed_rev "+stamped] = 1
			}
			if k >= 12 {
				// Revisions from before the rebuild are kept.
				checks["SELECT count(*) FROM events WHERE changed_rev IS NULL"] = 0
			}
			// Migration 16: the tenant columns exist and stay NULL (the
			// migration knows no configuration; the next ingest or tenant
			// recompute assigns); no exits; the exit triggers exist.
			checks["SELECT count(*) FROM pragma_table_info('sessions') WHERE name IN ('tenant', 'tenant_source', 'tenant_review', 'tenant_candidates')"] = 4
			checks["SELECT count(*) FROM sessions WHERE id <> 'claude:t1' AND (tenant IS NOT NULL OR tenant_source IS NOT NULL OR tenant_review IS NOT NULL OR tenant_candidates IS NOT NULL)"] = 0
			checks["SELECT count(*) FROM tenant_exits"] = 0
			checks["SELECT count(*) FROM archive_meta WHERE key = 'tenant_exits_pruned_rev' AND value = '0'"] = 1
			checks["SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name IN ('sessions_tenant_exit_au', 'sessions_tenant_exit_ad')"] = 2
			checks["SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN ('sessions_tenant', 'sessions_tenant_review', 'sessions_tenant_unassigned', 'tenant_exits_tenant_rev')"] = 4
			// Migration 17: assign_rev starts at changed_rev (NULL for a
			// session never stamped, before v12); a session created at v17
			// keeps the revision of its assignment below a later title's.
			checks["SELECT count(*) FROM pragma_table_info('sessions') WHERE name = 'assign_rev'"] = 1
			if k < 17 {
				checks["SELECT count(*) FROM sessions WHERE assign_rev IS NOT changed_rev"] = 0
			} else {
				checks["SELECT count(*) FROM sessions WHERE assign_rev IS NULL"] = 0
				checks["SELECT count(*) FROM sessions WHERE id = 'claude:t1' AND assign_rev < changed_rev"] = 1
			}
			if k >= 16 {
				checks["SELECT count(*) FROM sessions WHERE id = 'claude:t1' AND tenant = 'acme' AND assign_rev IS NOT NULL"] = 1
			}
			// Migration 18: memory projects have a tenant, NULL until the next
			// ingest or tenant recompute (the migration knows no
			// configuration), and are tracked like the other tables.
			checks["SELECT count(*) FROM pragma_table_info('memory_projects') WHERE name IN ('tenant', 'tenant_source', 'tenant_review', 'tenant_candidates', 'changed_rev')"] = 5
			checks["SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = 'memory_projects' AND name GLOB '*_revision_*'"] = 3
			if k >= 18 {
				checks["SELECT count(*) FROM memory_projects WHERE id = 7 AND tenant = 'acme' AND tenant_source = 'rule' AND changed_rev IS NOT NULL"] = 1
				checks["SELECT count(*) FROM memory_projects WHERE id = 8 AND tenant IS NULL AND tenant_review = 'ambiguous'"] = 1
			} else {
				checks["SELECT count(*) FROM memory_projects WHERE tenant IS NOT NULL OR tenant_source IS NOT NULL OR tenant_review IS NOT NULL OR tenant_candidates IS NOT NULL OR changed_rev IS NOT NULL"] = 0
			}
			for q, want := range checks {
				if got := countRows(t, s, q); got != want {
					t.Errorf("%s = %d, want %d", q, got, want)
				}
			}
			if _, err := s.Session(ctx, "claude:s1"); err != nil {
				t.Errorf("Session after migration: %v", err)
			}
			// The migrated archive tracks changes: reindex --actors raises
			// the revision and marks the session.
			if n, err := s.SetEventActors(ctx, []ActorChange{{ID: "claude:e1", Actor: model.ActorPeer}}); err != nil || n != 1 {
				t.Fatalf("SetEventActors after migration = %d, %v", n, err)
			}
			r, err := s.Revision(ctx)
			if err != nil || r.Revision == 0 {
				t.Errorf("Revision after a change = %+v, %v", r, err)
			}
			if n := countRows(t, s, fmt.Sprintf("SELECT count(*) FROM events WHERE changed_rev = %d", r.Revision)); n != 1 {
				t.Errorf("claude:e1 not stamped with revision %d", r.Revision)
			}
			if n := countRows(t, s, fmt.Sprintf("SELECT count(*) FROM events WHERE id = 'claude:e1' AND changed_rev = %d", r.Revision)); n != 1 {
				t.Errorf("claude:e1 not stamped with revision %d", r.Revision)
			}
			// The triggers act on the rebuilt and extended tables: a
			// session's new host column stamps it; the memory file of the
			// rebuilt project stamps on change; the ingest finds its
			// source again and a central import adds a second row for the
			// same path of another host.
			for _, q := range []struct {
				q, check string
			}{
				{"UPDATE sessions SET host = 'host-b' WHERE id = 'claude:s0'", "SELECT count(*) FROM sessions WHERE id = 'claude:s0' AND changed_rev = (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision')"},
				{"UPDATE sessions SET host = '' WHERE id = 'claude:s0'", "SELECT count(*) FROM sessions WHERE id = 'claude:s0' AND host = ''"},
				{"INSERT INTO sources (host, path, harness) VALUES ('host-b', '/p/a.jsonl', 'claude')", "SELECT count(*) FROM sources WHERE path = '/p/a.jsonl'"},
			} {
				if _, err := s.db().ExecContext(ctx, q.q); err != nil {
					t.Fatalf("%s: %v", q.q, err)
				}
				want := 1
				if strings.HasPrefix(q.q, "INSERT INTO sources") {
					want = 2
				}
				if got := countRows(t, s, q.check); got != want {
					t.Errorf("after %s: %s = %d, want %d", q.q, q.check, got, want)
				}
			}
			// The tenant columns stamp the session, a change of tenant
			// leaves an exit.
			if err := s.SetTenant(ctx, "claude:s1", "acme"); err != nil {
				t.Fatal(err)
			}
			if got := countRows(t, s, "SELECT count(*) FROM sessions WHERE id = 'claude:s1' AND tenant = 'acme' AND changed_rev = (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision') AND assign_rev = changed_rev"); got != 1 {
				t.Error("claude:s1 not stamped (changed_rev and assign_rev) by its tenant")
			}
			// A new title stamps changed_rev, not assign_rev (#561).
			if _, err := s.db().ExecContext(ctx, "UPDATE sessions SET ai_title = 'renamed' WHERE id = 'claude:s1'"); err != nil {
				t.Fatal(err)
			}
			if got := countRows(t, s, "SELECT count(*) FROM sessions WHERE id = 'claude:s1' AND changed_rev = (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision') AND assign_rev < changed_rev"); got != 1 {
				t.Error("claude:s1: a new title stamped assign_rev, or not changed_rev")
			}
			if err := s.SetTenant(ctx, "claude:s1", "globex"); err != nil {
				t.Fatal(err)
			}
			if got := countRows(t, s, "SELECT count(*) FROM tenant_exits WHERE tenant = 'acme' AND session_id = 'claude:s1' AND reason = 'tenant_changed'"); got != 1 {
				t.Error("no exit for claude:s1 leaving acme")
			}
			if k >= 8 {
				if _, err := s.db().ExecContext(ctx, "UPDATE memory_files SET size = 9 WHERE id = 5"); err != nil {
					t.Fatal(err)
				}
				if got := countRows(t, s, "SELECT count(*) FROM memory_files WHERE id = 5 AND changed_rev = (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision')"); got != 1 {
					t.Error("memory_files of the rebuilt project not stamped")
				}
			}
			if src, ok, err := s.Source(ctx, "/p/a.jsonl"); err != nil || !ok || src.Offset != 90 {
				t.Errorf("Source after migration = %+v, %v, %v", src, ok, err)
			}
			// The read path resolves the source path through the join.
			evs, err := s.Events(ctx, "claude:s1", true)
			if err != nil || len(evs) != 3 || evs[0].SourcePath != "/p/a.jsonl" || evs[1].SourcePath != "/p/gone.jsonl" || evs[1].SourceOffset != 10 {
				t.Errorf("Events after migration = %+v (%v)", evs, err)
			}
			// UserMessages decompresses raw for reindex --actors.
			var raws []string
			_ = s.UserMessages(ctx, "claude", func(m UserMessage) error { raws = append(raws, m.Raw); return nil })
			if !slices.Contains(raws, rawE1) {
				t.Errorf("UserMessages raw = %q", raws)
			}
			// Attachments work on the migrated archive: write, read, restore.
			att := model.Event{ID: "claude:e5", SessionID: "claude:s1", TS: ts("2026-10-01T12:01:00Z"), Kind: model.KindMessage, Role: "user",
				Actor: model.ActorHuman, Text: "[image image/png 25 B]", SourcePath: "/p/a.jsonl", SourceOffset: 120,
				Raw:         `{"type":"user","message":{"content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + blobref.Ref{SHA256: blobref.Hash(sampleBlob)}.String() + `"}}]}}`,
				Attachments: []model.Attachment{{SHA256: blobref.Hash(sampleBlob), MediaType: "image/png", Data: sampleBlob}}}
			if err := s.WriteBatch(ctx, SourceState{}, nil, []model.Event{att}); err != nil {
				t.Fatalf("WriteBatch with attachment after migration: %v", err)
			}
			if _, data, err := s.Blob(ctx, blobref.Hash(sampleBlob)); err != nil || string(data) != string(sampleBlob) {
				t.Errorf("Blob after migration: %v", err)
			}
			if line, err := s.RawLine(ctx, "claude:e5"); err != nil || !strings.Contains(line, base64.StdEncoding.EncodeToString(sampleBlob)) {
				t.Errorf("RawLine after migration = %q, %v", line, err)
			}
			if n := countRows(t, s, "SELECT count(*) FROM blobs"); n != 1 {
				t.Errorf("blobs after migration = %d, want 1 (deduplicated)", n)
			}
			// New rows and rewrites keep working on the rebuilt table (triggers, FK).
			if err := s.WriteBatch(ctx, SourceState{Path: "/p/a.jsonl", Harness: "claude", Size: 200, Offset: 200}, nil,
				[]model.Event{{ID: "claude:e4", SessionID: "claude:s1", TS: ts("2026-10-01T12:00:00Z"), Kind: model.KindMessage, Role: "user",
					Actor: model.ActorHuman, Text: "after the migration", SourcePath: "/p/a.jsonl", SourceOffset: 100, Raw: `{"type":"user"}`}}); err != nil {
				t.Fatalf("WriteBatch after migration: %v", err)
			}
			if n := countRows(t, s, "SELECT count(*) FROM events_fts WHERE events_fts MATCH 'after'"); n != 1 {
				t.Errorf("FTS after migration = %d", n)
			}
			// Migration 6: meta records are written and read on the migrated archive.
			if _, err := s.WriteBatchOpts(ctx, SourceState{}, nil, nil, WriteOptions{Meta: []model.Meta{
				{ID: "claude:m1", SessionID: "claude:s1", Type: "pr-link", SourcePath: "/p/a.jsonl", Raw: `{"type":"pr-link","prNumber":1}`}}}); err != nil {
				t.Fatalf("meta after migration: %v", err)
			}
			if n := countRows(t, s, "SELECT count(*) FROM session_meta m JOIN sources src ON src.id = m.source_id WHERE m.type = 'pr-link' AND raw_text(m.raw) LIKE '%prNumber%' AND src.path = '/p/a.jsonl'"); n != 1 {
				t.Errorf("meta rows after migration = %d", n)
			}
			// Migration 8: memory is written, versioned and searchable on the
			// migrated archive; its content shares the blobs table. The
			// project of root /r is the sample's (a row from before v14
			// takes the root).
			if _, err := s.WriteMemory(ctx, MemoryUpdate{Harness: "claude", Key: "-w", Root: "/r", Cwd: "/w", Changes: []MemoryChange{
				{Path: "MEMORY.md", Content: []byte("migration memory"), MTime: ts("2026-10-01T12:00:00Z")}}}); err != nil {
				t.Fatalf("memory after migration: %v", err)
			}
			if hits, err := s.SearchMemory(ctx, "migration", MemorySearchOptions{}); err != nil || len(hits) != 1 {
				t.Errorf("memory search after migration = %+v, %v", hits, err)
			}
			wantProjects := 1
			if k >= 18 { // the sample of host-a on the review list
				wantProjects = 2
			}
			if ps, err := s.MemoryProjects(ctx); err != nil || len(ps) != wantProjects || ps[0].GitRoot != "/w" || ps[0].Root != "/r" {
				t.Errorf("memory projects after migration = %+v, %v", ps, err)
			}
			// Migration 5 reports its progress per batch and at the end
			// (later migrations only report their start).
			if k < 5 {
				var last Progress
				for _, pr := range progress {
					if pr.Version == 5 {
						last = pr
					}
				}
				if last != (Progress{Version: 5, Done: 12, Total: 12}) {
					t.Errorf("last progress of v5 = %+v, want done 12/12", last)
				}
			}
			// Migration 10 reports its work: the seven human messages of the claude harness.
			if k < 10 {
				var last10 Progress
				for _, pr := range progress {
					if pr.Version == 10 {
						last10 = pr
					}
				}
				if last10 != (Progress{Version: 10, Done: 7, Total: 7}) {
					t.Errorf("last progress of v10 = %+v, want done 7/7", last10)
				}
			}
			// Migration 9 reports its work: two events had raw and counts.
			if k < 9 {
				var last Progress
				for _, pr := range progress {
					if pr.Version == 9 {
						last = pr
					}
				}
				if last != (Progress{Version: 9, Done: 2, Total: 2}) {
					t.Errorf("last progress of v9 = %+v, want done 2/2", last)
				}
			}
			// Migration 4: the link and account columns are usable and indexed,
			// and the reverse link is derived from them.
			if _, err := s.db().ExecContext(ctx, `UPDATE sessions SET continued_in = 'claude:s1', account_id = 'acc-1',
				organization_id = 'org-1' WHERE id = 'claude:s0'`); err != nil {
				t.Fatalf("set v4 columns: %v", err)
			}
			v4 := map[string]int{
				"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN ('sessions_continued_in', 'sessions_account_id')":              2,
				"SELECT count(*) FROM sessions WHERE id <> 'claude:t1' AND continued_in IS NULL AND account_id IS NULL AND organization_id IS NULL": 3,
			}
			for q, want := range v4 {
				if got := countRows(t, s, q); got != want {
					t.Errorf("%s = %d, want %d", q, got, want)
				}
			}
			if si, err := s.Session(ctx, "claude:s1"); err != nil || si.ContinuedFrom != "claude:s0" {
				t.Errorf("s1 after migration: continued_from %q (%v), want claude:s0", si.ContinuedFrom, err)
			}
			if si, err := s.Session(ctx, "claude:s0"); err != nil || si.ContinuedIn != "claude:s1" || si.AccountID != "acc-1" || si.OrganizationID != "org-1" {
				t.Errorf("s0 after migration: %+v (%v)", si.Session, err)
			}
			if list, err := s.Sessions(ctx, SessionFilter{Account: "acc"}); err != nil || ids(list) != "claude:s0" {
				t.Errorf("Sessions by account after migration = %q (%v)", ids(list), err)
			}

			bak := PreMigrationBackup(p, k)
			_, statErr := os.Stat(bak)
			if k < LatestSchemaVersion() {
				if statErr != nil {
					t.Errorf("no pre-migration backup %s: %v", bak, statErr)
				}
				if len(logged) == 0 || !strings.Contains(strings.Join(logged, "\n"), bak) {
					t.Errorf("backup not logged: %q", logged)
				}
				if !strings.Contains(strings.Join(logged, "\n"), fmt.Sprintf("migration v%d applied", LatestSchemaVersion())) {
					t.Errorf("migrations not logged: %q", logged)
				}
			} else {
				if statErr == nil {
					t.Errorf("unexpected backup %s for up-to-date DB", bak)
				}
				if len(logged) != 0 || res.Duration != 0 {
					t.Errorf("up-to-date DB: logged %q, duration %s", logged, res.Duration)
				}
			}
		})
	}
}

func TestNoBackupForFreshDB(t *testing.T) {
	_, p := openTestStore(t)
	matches, _ := filepath.Glob(p + ".pre-v*.bak")
	if len(matches) != 0 {
		t.Errorf("fresh DB got backups: %v", matches)
	}
}

func TestOpenReadOnlySchemaVersion(t *testing.T) {
	t.Run("newer is an error", func(t *testing.T) {
		s, p := openTestStore(t)
		if _, err := s.db().ExecContext(ctx, "UPDATE schema_version SET version = 999"); err != nil {
			t.Fatal(err)
		}
		_ = s.Close()
		_, err := OpenReadOnly(p)
		if !errors.Is(err, ErrSchemaTooNew) {
			t.Fatalf("OpenReadOnly = %v, want ErrSchemaTooNew", err)
		}
		if _, err := Open(p); !errors.Is(err, ErrSchemaTooNew) {
			t.Fatalf("Open = %v, want ErrSchemaTooNew", err)
		}
	})
	t.Run("older works and says how to migrate", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "archive.db")
		openAtVersion(t, p, 1)
		s, err := OpenReadOnly(p)
		if err != nil {
			t.Fatalf("OpenReadOnly: %v", err)
		}
		defer func() { _ = s.Close() }()
		if LatestSchemaVersion() > 1 {
			w := s.SchemaWarning()
			if !strings.Contains(w, "older") || !strings.Contains(w, "total-recall migrate") {
				t.Errorf("SchemaWarning = %q", w)
			}
		}
		if _, _, err := s.Query(ctx, "SELECT count(*) FROM sessions"); err != nil {
			t.Errorf("query on older DB: %v", err)
		}
		if v, _ := s.SchemaVersion(ctx); v != 1 {
			t.Errorf("read-only open migrated the DB: version %d", v)
		}
	})
	t.Run("current has no warning", func(t *testing.T) {
		_, p := openTestStore(t)
		s, err := OpenReadOnly(p)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		if w := s.SchemaWarning(); w != "" {
			t.Errorf("SchemaWarning = %q", w)
		}
	})
}

// TestMigrationNotes checks that every migration has a description and that
// Go steps only exist for versions that exist.
func TestMigrationNotes(t *testing.T) {
	if len(migrationNotes) != len(migrations) {
		t.Fatalf("%d migration notes for %d migrations: describe every migration", len(migrationNotes), len(migrations))
	}
	for i, n := range migrationNotes {
		if strings.TrimSpace(n.Summary) == "" || n.Space < 0 {
			t.Errorf("note of migration %d: %+v", i+1, n)
		}
	}
	for v := range migrationSteps {
		if v < 1 || v > len(migrations) {
			t.Errorf("Go step for migration %d, which does not exist", v)
		}
	}
	// Migration 5 rewrites every event: its note says what that costs.
	for _, want := range []string{"raw", "zstd", "source_id", "minute", "disk space"} {
		if !strings.Contains(migrationNotes[4].Summary, want) {
			t.Errorf("note of migration 5 lacks %q: %s", want, migrationNotes[4].Summary)
		}
	}
	if migrationNotes[4].Space < 0.4 {
		t.Errorf("migration 5 declares a space factor of %v; its WAL grows to about 0.36 times the file", migrationNotes[4].Space)
	}
	all := PendingMigrations(0)
	if len(all) != len(migrations) || all[0].Version != 1 || all[len(all)-1].Version != len(migrations) {
		t.Errorf("PendingMigrations(0) = %+v", all)
	}
	if got := PendingMigrations(len(migrations)); len(got) != 0 || got == nil {
		t.Errorf("PendingMigrations(latest) = %#v, want an empty, non-nil list", got)
	}
}

// withTestMigration appends an artificial migration with a Go step for the
// duration of the test: it adds a column and rewrites every event through
// the step, reporting progress. It stands in for migrations like v5 that
// rewrite data.
func withTestMigration(t *testing.T, space float64, step migrationStep) int {
	t.Helper()
	savedM, savedN := migrations, migrationNotes
	migrations = append(migrations[:len(migrations):len(migrations)], "ALTER TABLE events ADD COLUMN test_col TEXT;")
	migrationNotes = append(migrationNotes[:len(migrationNotes):len(migrationNotes)], migrationNote{Summary: "events: test_col, rewrites every event; takes a while", Space: space})
	v := len(migrations)
	if step != nil {
		migrationSteps[v] = func(*Store) migrationStep { return step }
	}
	t.Cleanup(func() {
		migrations, migrationNotes = savedM, savedN
		delete(migrationSteps, v)
	})
	return v
}

// rewriteEvents is a Go step that touches every event and reports progress.
func rewriteEvents(ctx context.Context, tx *sql.Tx, report func(done, total int64)) error {
	var total int64
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM events").Scan(&total); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq FROM events ORDER BY seq")
	if err != nil {
		return err
	}
	var seqs []int64
	for rows.Next() {
		var seq int64
		if err := rows.Scan(&seq); err != nil {
			return err
		}
		seqs = append(seqs, seq)
	}
	_ = rows.Close()
	for i, seq := range seqs {
		if _, err := tx.ExecContext(ctx, "UPDATE events SET test_col = 'v' || seq WHERE seq = ?", seq); err != nil {
			return err
		}
		report(int64(i+1), total)
	}
	return nil
}

func TestMigrateWithGoStep(t *testing.T) {
	s, p := openTestStore(t)
	fillStore(t, s, "a", 20)
	_ = s.Close()
	before := LatestSchemaVersion()
	v := withTestMigration(t, 1, rewriteEvents)
	lockDir := filepath.Join(filepath.Dir(p), "locks")

	// Every writer is refused until the migration ran; the data is intact.
	if _, err := Open(p, WithLockDir(lockDir)); !errors.Is(err, ErrSchemaOutdated) {
		t.Fatalf("Open = %v, want ErrSchemaOutdated", err)
	}
	ro, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, ro, "SELECT count(*) FROM events"); n != 20 || !ro.MigrationPending() {
		t.Errorf("events = %d, pending = %v", n, ro.MigrationPending())
	}
	plan, err := PlanMigration(ctx, p)
	if err != nil || plan.From != before || plan.To != v || len(plan.Steps) != 1 || plan.Steps[0].Space != 1 ||
		plan.NeedBytes != plan.SizeBytes*2+plan.SizeBytes/4 {
		t.Errorf("plan = %+v (%v)", plan, err)
	}

	var progress []Progress
	var logged []string
	res, err := Migrate(ctx, p, MigrateOptions{LockDir: lockDir,
		Logf:     func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) },
		Progress: func(pr Progress) { progress = append(progress, pr) }})
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if res.Plan.From != before || res.Plan.To != v || res.Duration == 0 {
		t.Errorf("result = %+v", res)
	}
	if len(progress) != 21 || progress[0] != (Progress{Version: v}) || progress[20] != (Progress{Version: v, Done: 20, Total: 20}) {
		t.Errorf("progress = %+v", progress)
	}
	if j := strings.Join(logged, "\n"); !strings.Contains(j, PreMigrationBackup(p, before)) || !strings.Contains(j, fmt.Sprintf("migration v%d applied", v)) {
		t.Errorf("logged = %q", logged)
	}
	// The reader, still open, notices the migration on its next Poll.
	if c, err := ro.Poll(ctx); err != nil || c != Unchanged {
		t.Fatalf("first Poll = %v, %v", c, err)
	}
	// (The baseline was taken after the migration, so poll once more
	// after a further commit to see the version refresh path.)
	_ = ro.Close()
	s2, err := Open(p)
	if err != nil {
		t.Fatalf("Open after Migrate: %v", err)
	}
	defer func() { _ = s2.Close() }()
	if n := countRows(t, s2, "SELECT count(*) FROM events WHERE test_col = 'v' || seq"); n != 20 {
		t.Errorf("rewritten events = %d, want 20", n)
	}
	if v2, _ := s2.SchemaVersion(ctx); v2 != v {
		t.Errorf("version = %d, want %d", v2, v)
	}
	if fi, err := os.Stat(p + "-wal"); err == nil && fi.Size() > 0 {
		t.Errorf("WAL not truncated after the migration: %d bytes", fi.Size())
	}
}

func TestPollRefreshesVersion(t *testing.T) {
	s, p := openTestStore(t)
	fillStore(t, s, "a", 3)
	_ = s.Close()
	withTestMigration(t, 0, nil)
	ro, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.Poll(ctx); err != nil { // baseline
		t.Fatal(err)
	}
	if !ro.MigrationPending() {
		t.Fatal("not pending before Migrate")
	}
	if _, err := Migrate(ctx, p, MigrateOptions{LockDir: filepath.Join(filepath.Dir(p), "locks")}); err != nil {
		t.Fatal(err)
	}
	if c, err := ro.Poll(ctx); err != nil || c != Modified {
		t.Fatalf("Poll after Migrate = %v, %v", c, err)
	}
	if ro.MigrationPending() {
		t.Error("still pending after the Poll that saw the migration")
	}
}

func TestMigrateFailingStepLeavesVersion(t *testing.T) {
	s, p := openTestStore(t)
	fillStore(t, s, "a", 3)
	_ = s.Close()
	before := LatestSchemaVersion()
	withTestMigration(t, 0, func(context.Context, *sql.Tx, func(int64, int64)) error { return errors.New("boom") })
	_, err := Migrate(ctx, p, MigrateOptions{LockDir: filepath.Join(filepath.Dir(p), "locks")})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Migrate = %v, want the step's error", err)
	}
	ro, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	if v, _ := ro.SchemaVersion(ctx); v != before {
		t.Errorf("version after failed step = %d, want %d", v, before)
	}
	if countRows(t, ro, "SELECT count(*) FROM pragma_table_info('events') WHERE name = 'test_col'") != 0 {
		t.Error("failed migration left its column")
	}
	if _, err := os.Stat(PreMigrationBackup(p, before)); err != nil {
		t.Errorf("the copy should stay after a failure: %v", err)
	}
}

func TestMigrateRefusals(t *testing.T) {
	newOutdated := func(t *testing.T) (string, string) {
		t.Helper()
		s, p := openTestStore(t)
		fillStore(t, s, "a", 3)
		_ = s.Close()
		return p, filepath.Join(filepath.Dir(p), "locks")
	}
	unchanged := func(t *testing.T, p string, want int) {
		t.Helper()
		ro, err := OpenReadOnly(p)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ro.Close() }()
		if v, _ := ro.SchemaVersion(ctx); v != want {
			t.Errorf("version = %d, want %d (database was changed)", v, want)
		}
		if _, err := os.Stat(PreMigrationBackup(p, want)); err == nil {
			t.Error("a copy was written although the migration was refused")
		}
	}
	t.Run("no lock dir", func(t *testing.T) {
		p, _ := newOutdated(t)
		before := LatestSchemaVersion()
		withTestMigration(t, 0, nil)
		if _, err := Migrate(ctx, p, MigrateOptions{}); err == nil || !strings.Contains(err.Error(), "lock dir") {
			t.Errorf("Migrate = %v", err)
		}
		unchanged(t, p, before)
	})
	t.Run("writers active", func(t *testing.T) {
		p, lockDir := newOutdated(t)
		before := LatestSchemaVersion()
		w, err := Open(p, WithLockDir(lockDir)) // a hook still writing, opened before the new binary
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()
		withTestMigration(t, 0, nil)
		if _, err := Migrate(ctx, p, MigrateOptions{LockDir: lockDir}); !errors.Is(err, ErrWritersActive) {
			t.Errorf("Migrate = %v, want ErrWritersActive", err)
		}
		unchanged(t, p, before)
	})
	t.Run("another maintenance run", func(t *testing.T) {
		p, lockDir := newOutdated(t)
		before := LatestSchemaVersion()
		release, err := lockMaintenance(lockDir, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		withTestMigration(t, 0, nil)
		if _, err := Migrate(ctx, p, MigrateOptions{LockDir: lockDir}); !errors.Is(err, ErrMaintenance) {
			t.Errorf("Migrate = %v, want ErrMaintenance", err)
		}
		unchanged(t, p, before)
	})
	t.Run("disk full", func(t *testing.T) {
		p, lockDir := newOutdated(t)
		before := LatestSchemaVersion()
		withTestMigration(t, 1, nil)
		saved := freeSpace
		freeSpace = func(string) (int64, error) { return 100, nil }
		t.Cleanup(func() { freeSpace = saved })
		_, err := Migrate(ctx, p, MigrateOptions{LockDir: lockDir})
		if !errors.Is(err, ErrDiskSpace) || !strings.Contains(err.Error(), "MiB needed") {
			t.Errorf("Migrate = %v, want ErrDiskSpace", err)
		}
		unchanged(t, p, before)
	})
	t.Run("missing database", func(t *testing.T) {
		if _, err := Migrate(ctx, filepath.Join(t.TempDir(), "none.db"), MigrateOptions{LockDir: t.TempDir()}); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Migrate on a missing file = %v", err)
		}
	})
}

func TestAllowOutdated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "archive.db")
	openAtVersion(t, p, 1)
	s, err := Open(p, AllowOutdated())
	if err != nil {
		t.Fatalf("Open with AllowOutdated: %v", err)
	}
	defer func() { _ = s.Close() }()
	if v, _ := s.SchemaVersion(ctx); v != 1 || !s.MigrationPending() {
		t.Errorf("version %d, pending %v: AllowOutdated must not migrate", v, s.MigrationPending())
	}
	// backup, the step before a migration, works on the outdated archive.
	dir := filepath.Join(t.TempDir(), "backups")
	bp, err := s.Backup(ctx, dir, time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC), 7, 0)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if _, err := os.Stat(bp); err != nil {
		t.Error(err)
	}
	if matches, _ := filepath.Glob(p + ".pre-v*.bak"); len(matches) != 0 {
		t.Errorf("AllowOutdated wrote a pre-migration copy: %v", matches)
	}
}

func TestCreateAtVersion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "archive.db")
	if err := CreateAtVersion(p, 0); err == nil {
		t.Error("version 0 accepted")
	}
	if err := CreateAtVersion(p, LatestSchemaVersion()+1); err == nil {
		t.Error("future version accepted")
	}
	if err := CreateAtVersion(p, 2); err != nil {
		t.Fatal(err)
	}
	if err := CreateAtVersion(p, 2); err == nil {
		t.Error("existing file accepted")
	}
	ro, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	if v, _ := ro.SchemaVersion(ctx); v != 2 {
		t.Errorf("version = %d", v)
	}
}
