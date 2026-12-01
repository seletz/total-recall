package opencode

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

// fixtureDDL is the part of the OpenCode 2.4.3 schema the adapter reads,
// as the harness creates it. Everything a test inserts is synthetic.
const fixtureDDL = `
CREATE TABLE "migration" (id TEXT PRIMARY KEY, time_completed INTEGER NOT NULL);
CREATE TABLE project (
  id text PRIMARY KEY, worktree text NOT NULL, vcs text, name text,
  time_created integer NOT NULL, time_updated integer NOT NULL, sandboxes text NOT NULL);
CREATE TABLE session_v2 (
  id text PRIMARY KEY, project_id text NOT NULL, workspace_id text, parent_id text,
  fork_session_id text, fork_boundary text, slug text NOT NULL, directory text NOT NULL,
  path text, title text, version text NOT NULL, share_url text,
  summary_additions integer, summary_deletions integer, summary_files integer, summary_diffs text,
  metadata text, cost real DEFAULT 0 NOT NULL,
  tokens_input integer DEFAULT 0 NOT NULL, tokens_output integer DEFAULT 0 NOT NULL,
  tokens_reasoning integer DEFAULT 0 NOT NULL, tokens_cache_read integer DEFAULT 0 NOT NULL,
  tokens_cache_write integer DEFAULT 0 NOT NULL,
  revert text, permission text, agent text, model text,
  time_created integer NOT NULL, time_updated integer NOT NULL,
  time_busy integer, time_idle integer, time_viewed integer, idle_outcome text,
  time_compacting integer, time_archived integer, time_suspended integer,
  resume_attempts integer DEFAULT 0 NOT NULL);
CREATE TABLE session_message (
  id text PRIMARY KEY, session_id text NOT NULL, type text NOT NULL, seq integer NOT NULL,
  time_created integer NOT NULL, time_updated integer NOT NULL, data text NOT NULL);
CREATE UNIQUE INDEX session_message_session_seq_idx ON session_message (session_id, seq);
CREATE TABLE session_part (
  message_id text NOT NULL, session_id text NOT NULL, ordinal integer NOT NULL, type text NOT NULL,
  call_id text, time_created integer NOT NULL, time_updated integer NOT NULL, data text NOT NULL,
  PRIMARY KEY (message_id, ordinal));
CREATE TABLE blob (
  hash text PRIMARY KEY, mime text NOT NULL, bytes integer NOT NULL, width integer, height integer,
  data blob NOT NULL, time_created integer NOT NULL);
CREATE TABLE blob_ref (
  session_id text NOT NULL, message_id text NOT NULL, hash text NOT NULL, seq integer NOT NULL,
  PRIMARY KEY (session_id, message_id, hash));
`

// t0 is the base time of the fixtures, in Unix milliseconds.
var t0 = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC).UnixMilli()

// fixture is a synthetic OpenCode database.
type fixture struct {
	t    testing.TB
	path string
	db   *sql.DB
}

// newFixture creates an empty OpenCode database in WAL mode, as the
// harness keeps it, below a temporary directory.
func newFixture(t testing.TB) *fixture {
	t.Helper()
	return createFixture(t, filepath.Join(t.TempDir(), "opencode.db"))
}

// createFixture creates the database at path.
func createFixture(t testing.TB, path string) *fixture {
	t.Helper()
	f := openFixture(t, path)
	f.exec("PRAGMA journal_mode=WAL")
	f.exec(fixtureDDL)
	f.exec(`INSERT INTO "migration" VALUES (?, ?)`, LatestMigration, t0)
	f.exec(`INSERT INTO project VALUES ('prj_kompass', '/home/mara/src/kompass', 'git', 'kompass', ?, ?, '[]')`, t0, t0)
	return f
}

// openFixture opens an existing fixture database at path, as a second
// writer would (the harness going on).
func openFixture(t testing.TB, path string) *fixture {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return &fixture{t: t, path: path, db: db}
}

func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

// js encodes v as JSON.
func js(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fxSession is one synthetic session_v2 row.
type fxSession struct {
	ID, Parent, Dir, Title, Version, Agent, Model string
	Created, Updated                              int64
}

func (f *fixture) session(s fxSession) {
	f.t.Helper()
	if s.Dir == "" {
		s.Dir = "/home/mara/src/kompass"
	}
	if s.Version == "" {
		s.Version = "2.4.3"
	}
	if s.Updated == 0 {
		s.Updated = s.Created
	}
	var parent, model, agent any
	if s.Parent != "" {
		parent = s.Parent
	}
	if s.Model != "" {
		model = js(f.t, map[string]string{"id": s.Model, "providerID": "anthropic"})
	}
	if s.Agent != "" {
		agent = s.Agent
	}
	f.exec(`INSERT INTO session_v2 (id, project_id, parent_id, slug, directory, title, version, agent, model, time_created, time_updated)
		VALUES (?, 'prj_kompass', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, parent, "slug-"+s.ID, s.Dir, s.Title, s.Version, agent, model, s.Created, s.Updated)
}

// touchSession sets a session's time_updated (and title when given).
func (f *fixture) touchSession(id, title string, updated int64) {
	f.exec(`UPDATE session_v2 SET title = COALESCE(NULLIF(?, ''), title), time_updated = ? WHERE id = ?`, title, updated, id)
}

// message inserts a session_message row; data is the JSON without id and type.
func (f *fixture) message(session, id, typ string, seq int, created, updated int64, data any) {
	f.t.Helper()
	if updated == 0 {
		updated = created
	}
	f.exec(`INSERT INTO session_message VALUES (?, ?, ?, ?, ?, ?, ?)`, id, session, typ, seq, created, updated, js(f.t, data))
}

// updateMessage replaces a message's data and time_updated.
func (f *fixture) updateMessage(id string, updated int64, data any) {
	f.exec(`UPDATE session_message SET data = ?, time_updated = ? WHERE id = ?`, js(f.t, data), updated, id)
}

// part inserts a session_part row.
func (f *fixture) part(session, msg string, ordinal int, typ, callID string, created, updated int64, data any) {
	f.t.Helper()
	if updated == 0 {
		updated = created
	}
	var call any
	if callID != "" {
		call = callID
	}
	f.exec(`INSERT INTO session_part VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, msg, session, ordinal, typ, call, created, updated, js(f.t, data))
}

// blob inserts a blob row.
func (f *fixture) blob(hash, mime string, data []byte) {
	f.exec(`INSERT INTO blob (hash, mime, bytes, data, time_created) VALUES (?, ?, ?, ?, ?)`, hash, mime, len(data), data, t0)
}

// userData is the data of a user message.
func userData(created int64, text string) map[string]any {
	return map[string]any{"time": map[string]any{"created": created}, "text": text}
}

// assistantData is the data of an assistant message; completed 0 leaves it unfinished.
func assistantData(created, completed int64, content []any) map[string]any {
	tm := map[string]any{"created": created}
	if completed != 0 {
		tm["completed"] = completed
	}
	d := map[string]any{
		"time":   tm,
		"agent":  "build",
		"model":  map[string]any{"id": "claude-sonnet-4-5", "providerID": "anthropic"},
		"tokens": map[string]any{"input": 120, "output": 40, "reasoning": 10, "cache": map[string]any{"read": 900, "write": 30}},
		"cost":   0.01,
	}
	if content != nil {
		d["content"] = content
	}
	if completed != 0 {
		d["finish"] = "stop"
	}
	return d
}
