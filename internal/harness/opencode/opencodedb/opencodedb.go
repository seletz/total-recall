// Package opencodedb writes synthetic OpenCode databases: the part of the
// schema of OpenCode 2.4.3 that the adapter reads (session_v2,
// session_message, session_part, blob, blob_ref, project, migration), with
// rows shaped as OpenCode writes them. Tests and the demo archive use it;
// nothing in it comes from a real session.
//
// Times are Unix milliseconds, as OpenCode stores them.
package opencodedb

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// LatestMigration is the newest schema migration of OpenCode 2.4.3; Create
// records it in the migration table.
const LatestMigration = "20261123115523_space"

// Version is the OpenCode version Create writes into sessions by default.
const Version = "2.4.3"

const ddl = `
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

// DB is a synthetic OpenCode database being written.
type DB struct {
	db   *sql.DB
	path string
}

// Create writes a new database at path (its directory is created) in WAL
// mode, as OpenCode keeps it, with the schema and the latest migration.
func Create(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	d, err := Open(path)
	if err != nil {
		return nil, err
	}
	for _, q := range []string{"PRAGMA journal_mode=WAL", ddl} {
		if err := d.Exec(q); err != nil {
			_ = d.Close()
			return nil, err
		}
	}
	if err := d.Exec(`INSERT INTO "migration" VALUES (?, 0)`, LatestMigration); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

// Open opens a database written by Create, to change it the way OpenCode
// goes on writing (tests of incremental reads).
func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &DB{db: db, path: path}, nil
}

// Path is the database file.
func (d *DB) Path() string { return d.path }

// Close closes the database.
func (d *DB) Close() error { return d.db.Close() }

// Exec runs a statement, for fixtures that need something the helpers do
// not cover.
func (d *DB) Exec(query string, args ...any) error {
	if _, err := d.db.Exec(query, args...); err != nil {
		return fmt.Errorf("%s: %w", query, err)
	}
	return nil
}

// Project is a row of project.
type Project struct {
	ID, Worktree, Name string
	Created            int64
}

// AddProject inserts a project.
func (d *DB) AddProject(p Project) error {
	return d.Exec(`INSERT INTO project VALUES (?, ?, 'git', ?, ?, ?, '[]')`, p.ID, p.Worktree, null(p.Name), p.Created, p.Created)
}

// Session is a row of session_v2. A zero Updated is Created; an empty
// Version is the package's Version; Project defaults to "global".
type Session struct {
	ID, Project, Parent, Dir, Title, Version, Agent string
	// Model is the model ID; the provider is Provider (default "anthropic").
	Model, Provider  string
	Created, Updated int64
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddSession inserts a session.
func (d *DB) AddSession(s Session) error {
	if s.Version == "" {
		s.Version = Version
	}
	if s.Updated == 0 {
		s.Updated = s.Created
	}
	if s.Project == "" {
		s.Project = "global"
	}
	var model any
	if s.Model != "" {
		model = ModelRef(s.Model, s.Provider)
	}
	return d.Exec(`INSERT INTO session_v2 (id, project_id, parent_id, slug, directory, title, version, agent, model, time_created, time_updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Project, null(s.Parent), "slug-"+s.ID, s.Dir, null(s.Title), s.Version, null(s.Agent), model, s.Created, s.Updated)
}

// ModelRef is the JSON of a model reference ({"id","providerID"}).
func ModelRef(id, provider string) string {
	if provider == "" {
		provider = "anthropic"
	}
	b, _ := json.Marshal(map[string]string{"id": id, "providerID": provider})
	return string(b)
}

// TouchSession sets a session's time_updated and, when non-empty, its title.
func (d *DB) TouchSession(id, title string, updated int64) error {
	return d.Exec(`UPDATE session_v2 SET title = COALESCE(?, title), time_updated = ? WHERE id = ?`, null(title), updated, id)
}

// Message is a row of session_message. Data is the message JSON without id
// and type (OpenCode keeps those in columns). A zero Updated is Created.
type Message struct {
	ID, Session, Type string
	Seq               int
	Created, Updated  int64
	Data              any
}

// AddMessage inserts a message.
func (d *DB) AddMessage(m Message) error {
	if m.Updated == 0 {
		m.Updated = m.Created
	}
	data, err := json.Marshal(m.Data)
	if err != nil {
		return err
	}
	return d.Exec(`INSERT INTO session_message VALUES (?, ?, ?, ?, ?, ?, ?)`, m.ID, m.Session, m.Type, m.Seq, m.Created, m.Updated, string(data))
}

// UpdateMessage replaces a message's data and sets time_updated.
func (d *DB) UpdateMessage(id string, updated int64, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return d.Exec(`UPDATE session_message SET data = ?, time_updated = ? WHERE id = ?`, string(b), updated, id)
}

// Part is a row of session_part: one content part of an assistant turn.
// A zero Updated is Created.
type Part struct {
	Message, Session string
	Ordinal          int
	Type, CallID     string
	Created, Updated int64
	Data             any
}

// AddPart inserts a part.
func (d *DB) AddPart(p Part) error {
	if p.Updated == 0 {
		p.Updated = p.Created
	}
	data, err := json.Marshal(p.Data)
	if err != nil {
		return err
	}
	return d.Exec(`INSERT INTO session_part VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Message, p.Session, p.Ordinal, p.Type, null(p.CallID), p.Created, p.Updated, string(data))
}

// UpdatePart replaces a part's data and sets time_updated.
func (d *DB) UpdatePart(message string, ordinal int, updated int64, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return d.Exec(`UPDATE session_part SET data = ?, time_updated = ? WHERE message_id = ? AND ordinal = ?`, string(b), updated, message, ordinal)
}

// AddBlob inserts a blob; hash is the hex SHA-256 of data.
func (d *DB) AddBlob(hash, mime string, data []byte) error {
	return d.Exec(`INSERT INTO blob (hash, mime, bytes, data, time_created) VALUES (?, ?, ?, ?, 0)`, hash, mime, len(data), data)
}

// The message and part payloads, as maps with OpenCode's JSON field names.

func at(ms int64) map[string]any { return map[string]any{"created": ms} }

// User is the data of a user message.
func User(created int64, text string) map[string]any {
	return map[string]any{"time": at(created), "text": text}
}

// Tokens is the usage of an assistant turn.
type Tokens struct{ Input, Output, Reasoning, CacheRead, CacheWrite int64 }

// Assistant is the data of an assistant turn. completed 0 leaves it
// unfinished (still streaming); content nil means the parts are rows of
// session_part.
func Assistant(created, completed int64, model string, tok Tokens, content []any) map[string]any {
	tm := at(created)
	d := map[string]any{
		"agent":  "build",
		"model":  map[string]any{"id": model, "providerID": "anthropic"},
		"tokens": map[string]any{"input": tok.Input, "output": tok.Output, "reasoning": tok.Reasoning, "cache": map[string]any{"read": tok.CacheRead, "write": tok.CacheWrite}},
		"time":   tm,
	}
	if completed != 0 {
		tm["completed"] = completed
		d["finish"] = "stop"
	}
	if content != nil {
		d["content"] = content
	}
	return d
}

// Text is an assistant text part.
func Text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// Reasoning is an assistant reasoning part.
func Reasoning(s string) map[string]any { return map[string]any{"type": "reasoning", "text": s} }

// Tool is a completed tool call with a text result.
func Tool(callID, name string, input map[string]any, result string, created, completed int64) map[string]any {
	return map[string]any{
		"type": "tool", "id": callID, "name": name,
		"state": map[string]any{"status": "completed", "input": input,
			"content": []any{map[string]any{"type": "text", "text": result}}},
		"time": map[string]any{"created": created, "completed": completed},
	}
}

// ToolError is a tool call that failed.
func ToolError(callID, name string, input map[string]any, message string, created, completed int64) map[string]any {
	return map[string]any{
		"type": "tool", "id": callID, "name": name,
		"state": map[string]any{"status": "error", "input": input, "error": map[string]any{"type": "tool", "message": message}},
		"time":  map[string]any{"created": created, "completed": completed},
	}
}

// Shell is the data of a !command typed in the prompt and its output.
func Shell(created, completed int64, command, output string) map[string]any {
	return map[string]any{
		"time": map[string]any{"created": created, "completed": completed}, "shellID": "sh_" + fmt.Sprint(created),
		"command": command, "status": "exited", "exit": 0,
		"output": map[string]any{"output": output, "cursor": len(output), "size": len(output)},
	}
}
