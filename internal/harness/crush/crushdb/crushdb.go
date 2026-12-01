// Package crushdb writes synthetic Crush databases: the schema Crush keeps
// in <project>/.crush/crush.db and the projects.json that lists the
// projects. It is the fixture builder of the crush adapter's tests and of
// the demo archive; nothing in it is ever read from a real Crush
// installation.
//
// The schema is the state after all goose migrations of
// github.com/charmbracelet/crush at commit 9bf5585 (2026-11-30, last
// migration 20261130000000). Crush v0.104.0 (commit cb76d94) ends one
// migration earlier (20261109000000, without the prism_model_effort_*
// columns); the adapter's tests cover both. The triggers that set updated_at to the
// current time are left out, so a fixture is the same on every run; the
// triggers that count messages per session are kept.
package crushdb

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // database/sql driver "sqlite"
)

// Migrations are the goose versions of Crush's schema this package writes,
// oldest first; goose_db_version gets one row per version.
var Migrations = []int64{
	20250424200609, 20250515105448, 20250624000000, 20250627000000, 20250810000000,
	20250812000000, 20260127000000, 20260902000000, 20260912000000, 20260921000000,
	20260928000000, 20260928000001, 20261106000000, 20261109000000, 20261130000000,
}

// schema is the final state of the migrations above.
const schema = `
CREATE TABLE goose_db_version (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	version_id INTEGER NOT NULL,
	is_applied INTEGER NOT NULL,
	tstamp TIMESTAMP DEFAULT (datetime('now'))
);
CREATE TABLE sessions (
	id TEXT PRIMARY KEY,
	parent_session_id TEXT,
	title TEXT NOT NULL,
	message_count INTEGER NOT NULL DEFAULT 0 CHECK (message_count >= 0),
	prompt_tokens INTEGER NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
	completion_tokens INTEGER NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
	cost REAL NOT NULL DEFAULT 0.0 CHECK (cost >= 0.0),
	updated_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	summary_message_id TEXT,
	todos TEXT,
	channel TEXT
);
CREATE TABLE files (
	id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL,
	path TEXT NOT NULL,
	content TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE,
	UNIQUE(path, session_id, version)
);
CREATE INDEX idx_files_session_id ON files (session_id);
CREATE INDEX idx_files_path ON files (path);
CREATE TABLE messages (
	id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL,
	role TEXT NOT NULL,
	parts TEXT NOT NULL DEFAULT '[]',
	model TEXT,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	finished_at INTEGER,
	provider TEXT,
	is_summary_message INTEGER DEFAULT 0 NOT NULL,
	prism_model_id TEXT,
	prism_model_name TEXT,
	prism_hypercredit_savings REAL,
	prism_dollar_savings REAL,
	model_name TEXT,
	prism_model_effort_id TEXT,
	prism_model_effort_name TEXT,
	FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE
);
CREATE INDEX idx_messages_session_id ON messages (session_id);
CREATE INDEX idx_sessions_created_at ON sessions (created_at);
CREATE INDEX idx_messages_created_at ON messages (created_at);
CREATE INDEX idx_files_created_at ON files (created_at);
CREATE INDEX idx_messages_role_created_at ON messages (role, created_at);
CREATE TRIGGER update_session_message_count_on_insert
AFTER INSERT ON messages
BEGIN
UPDATE sessions SET message_count = message_count + 1 WHERE id = new.session_id;
END;
CREATE TRIGGER update_session_message_count_on_delete
AFTER DELETE ON messages
BEGIN
UPDATE sessions SET message_count = message_count - 1 WHERE id = old.session_id;
END;
CREATE TABLE read_files (
	session_id TEXT NOT NULL CHECK (session_id != ''),
	path TEXT NOT NULL CHECK (path != ''),
	read_at INTEGER NOT NULL,
	FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE,
	PRIMARY KEY (path, session_id)
);
CREATE INDEX idx_read_files_session_id ON read_files (session_id);
CREATE INDEX idx_read_files_path ON read_files (path);
CREATE TABLE mcp_disabled_servers (name TEXT PRIMARY KEY);
CREATE TABLE mcp_enabled_servers (name TEXT PRIMARY KEY);
CREATE TABLE disabled_skills (name TEXT PRIMARY KEY);
CREATE TABLE enabled_skills (name TEXT PRIMARY KEY);
`

// DB is a synthetic Crush database being written.
type DB struct {
	db *sql.DB
}

// Create writes a new database at path (its directory is created) with
// the schema and the goose versions. An existing file is an error.
func Create(path string) (*DB, error) {
	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("crushdb: %s exists", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := Open(path)
	if err != nil {
		return nil, err
	}
	if _, err := db.db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("crushdb: schema: %w", err)
	}
	for _, v := range append([]int64{0}, Migrations...) {
		if _, err := db.db.Exec(`INSERT INTO goose_db_version (version_id, is_applied, tstamp) VALUES (?, 1, '2026-01-01 00:00:00')`, v); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return db, nil
}

// Open opens an existing database written by Create, to change it the way
// Crush goes on writing (tests of incremental reads). Crush keeps the
// database in WAL mode; so does this.
func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &DB{db: db}, nil
}

// Close closes the database.
func (d *DB) Close() error { return d.db.Close() }

// Exec runs a statement, for fixtures that need something the helpers do
// not cover (a column of an older schema, a broken row).
func (d *DB) Exec(query string, args ...any) error {
	_, err := d.db.Exec(query, args...)
	return err
}

// Session is a row of sessions. Times are Unix seconds; zero UpdatedAt
// means CreatedAt.
type Session struct {
	ID, ParentID, Title              string
	PromptTokens, CompletionTokens   int64
	Cost                             float64
	CreatedAt, UpdatedAt             int64
	SummaryMessageID, Todos, Channel string
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddSession inserts a session.
func (d *DB) AddSession(s Session) error {
	if s.UpdatedAt == 0 {
		s.UpdatedAt = s.CreatedAt
	}
	_, err := d.db.Exec(`INSERT INTO sessions (id, parent_session_id, title, prompt_tokens, completion_tokens, cost,
		updated_at, created_at, summary_message_id, todos, channel) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		s.ID, null(s.ParentID), s.Title, s.PromptTokens, s.CompletionTokens, s.Cost, s.UpdatedAt, s.CreatedAt,
		null(s.SummaryMessageID), null(s.Todos), null(s.Channel))
	return err
}

// SetSessionUsage sets title and usage of a session, as Crush does after a
// turn.
func (d *DB) SetSessionUsage(id, title string, prompt, completion int64, cost float64, updatedAt int64) error {
	_, err := d.db.Exec(`UPDATE sessions SET title = ?, prompt_tokens = ?, completion_tokens = ?, cost = ?, updated_at = ? WHERE id = ?`,
		title, prompt, completion, cost, updatedAt, id)
	return err
}

// Message is a row of messages. Times are Unix seconds; zero UpdatedAt
// means CreatedAt, zero FinishedAt leaves finished_at NULL.
type Message struct {
	ID, SessionID, Role string
	Parts               []Part
	Model, Provider     string
	ModelName           string
	CreatedAt           int64
	UpdatedAt           int64
	FinishedAt          int64
	IsSummary           bool
}

// AddMessage inserts a message and returns its rowid.
func (d *DB) AddMessage(m Message) (int64, error) {
	parts, err := MarshalParts(m.Parts)
	if err != nil {
		return 0, err
	}
	if m.UpdatedAt == 0 {
		m.UpdatedAt = m.CreatedAt
	}
	var finished any
	if m.FinishedAt != 0 {
		finished = m.FinishedAt
	}
	summary := 0
	if m.IsSummary {
		summary = 1
	}
	res, err := d.db.Exec(`INSERT INTO messages (id, session_id, role, parts, model, provider, model_name,
		created_at, updated_at, finished_at, is_summary_message) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.SessionID, m.Role, string(parts), null(m.Model), null(m.Provider), null(m.ModelName),
		m.CreatedAt, m.UpdatedAt, finished, summary)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateMessage replaces the parts of a message and sets updated_at and
// finished_at (0 leaves it NULL), as Crush does while it streams.
func (d *DB) UpdateMessage(id string, parts []Part, updatedAt, finishedAt int64) error {
	b, err := MarshalParts(parts)
	if err != nil {
		return err
	}
	var finished any
	if finishedAt != 0 {
		finished = finishedAt
	}
	_, err = d.db.Exec(`UPDATE messages SET parts = ?, updated_at = ?, finished_at = ? WHERE id = ?`, string(b), updatedAt, finished, id)
	return err
}

// Part is one content part of a message: Crush stores
// [{"type": <Type>, "data": <Data>}, …] in messages.parts.
type Part struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// MarshalParts encodes parts the way Crush does.
func MarshalParts(parts []Part) ([]byte, error) {
	if parts == nil {
		parts = []Part{}
	}
	return json.Marshal(parts)
}

// The part payloads, with Crush's JSON field names.

// TextData is a text part.
type TextData struct {
	Text    string `json:"text"`
	Hidden  bool   `json:"hidden,omitempty"`
	Context string `json:"context,omitempty"`
}

// ReasoningData is a reasoning (thinking) part.
type ReasoningData struct {
	Thinking         string `json:"thinking"`
	Signature        string `json:"signature"`
	ThoughtSignature string `json:"thought_signature"`
	ToolID           string `json:"tool_id"`
	ResponsesData    any    `json:"responses_data"`
	StartedAt        int64  `json:"started_at,omitempty"`
	FinishedAt       int64  `json:"finished_at,omitempty"`
}

// ToolCallData is a tool call of the model.
type ToolCallData struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Input            string `json:"input"`
	ProviderExecuted bool   `json:"provider_executed"`
	Finished         bool   `json:"finished"`
	StartedAtMs      int64  `json:"started_at_ms,omitempty"`
}

// ToolResultData is the result of a tool call (in a message of role tool).
type ToolResultData struct {
	ToolCallID   string `json:"tool_call_id"`
	Name         string `json:"name"`
	Content      string `json:"content"`
	Data         string `json:"data"`
	MIMEType     string `json:"mime_type"`
	Metadata     string `json:"metadata"`
	IsError      bool   `json:"is_error"`
	FinishedAtMs int64  `json:"finished_at_ms,omitempty"`
}

// FinishData ends a message; Time is Unix seconds.
type FinishData struct {
	Reason  string `json:"reason"`
	Time    int64  `json:"time"`
	Message string `json:"message,omitempty"`
	Details string `json:"details,omitempty"`
}

// BinaryData is an attached file (Crush encodes the struct without JSON
// tags, Data as base64).
type BinaryData struct {
	Path     string
	MIMEType string
	Data     []byte
}

// ShellCommandData is a !command typed in the prompt and its output.
type ShellCommandData struct {
	Command  string `json:"command"`
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}

// SubAgentReportData is the report of a detached subagent or job.
type SubAgentReportData struct {
	Label   string `json:"label"`
	Output  string `json:"output"`
	Failed  bool   `json:"failed,omitempty"`
	Model   string `json:"model,omitempty"`
	MidTurn bool   `json:"mid_turn,omitempty"`
	Job     string `json:"job,omitempty"`
}

// Text returns a text part.
func Text(s string) Part { return Part{"text", TextData{Text: s}} }

// Reasoning returns a reasoning part.
func Reasoning(s string) Part { return Part{"reasoning", ReasoningData{Thinking: s}} }

// ToolCall returns a finished tool call.
func ToolCall(id, name, input string) Part {
	return Part{"tool_call", ToolCallData{ID: id, Name: name, Input: input, Finished: true}}
}

// ToolResult returns a tool result.
func ToolResult(callID, name, content string) Part {
	return Part{"tool_result", ToolResultData{ToolCallID: callID, Name: name, Content: content}}
}

// Finish returns a finish part.
func Finish(reason string, t int64) Part { return Part{"finish", FinishData{Reason: reason, Time: t}} }

// Binary returns an attached file.
func Binary(path, mime string, data []byte) Part {
	return Part{"binary", BinaryData{Path: path, MIMEType: mime, Data: data}}
}

// Shell returns a shell command part.
func Shell(cmd, out string, code int) Part {
	return Part{"shell_command", ShellCommandData{Command: cmd, Output: out, ExitCode: code}}
}

// Report returns a subagent report part.
func Report(label, out string) Part {
	return Part{"sub_agent_report", SubAgentReportData{Label: label, Output: out}}
}

// Project is an entry of projects.json.
type Project struct {
	Path         string    `json:"path"`
	DataDir      string    `json:"data_dir"`
	LastAccessed time.Time `json:"last_accessed"`
}

// WriteProjects writes projects.json into the global data directory dir
// (Crush: ~/.local/share/crush).
func WriteProjects(dir string, projects []Project) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(struct {
		Projects []Project `json:"projects"`
	}{projects}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "projects.json"), b, 0o600)
}

// File is a row of files: a version of a file the agent touched in a
// session (Crush keeps the content of every version). Times are Unix
// seconds; zero UpdatedAt means CreatedAt.
type File struct {
	ID, SessionID, Path, Content string
	Version                      int64
	CreatedAt, UpdatedAt         int64
}

// AddFile inserts a file version.
func (d *DB) AddFile(f File) error {
	if f.UpdatedAt == 0 {
		f.UpdatedAt = f.CreatedAt
	}
	_, err := d.db.Exec(`INSERT INTO files (id, session_id, path, content, version, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		f.ID, f.SessionID, f.Path, f.Content, f.Version, f.CreatedAt, f.UpdatedAt)
	return err
}
