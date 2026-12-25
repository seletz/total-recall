// Package model holds the harness-neutral types shared by adapters, ingest and store.
package model

import (
	"strings"
	"time"
)

// Actor classifies who produced an event.
type Actor string

const (
	ActorHuman      Actor = "human"      // typed by the person
	ActorAgent      Actor = "agent"      // produced by the model
	ActorPeer       Actor = "peer"       // message from another agent session
	ActorAutomation Actor = "automation" // harness/system injected, scheduled prompts, notifications
	ActorTool       Actor = "tool"       // tool results
)

// Valid reports whether a is one of the defined actors.
func (a Actor) Valid() bool {
	switch a {
	case ActorHuman, ActorAgent, ActorPeer, ActorAutomation, ActorTool:
		return true
	}
	return false
}

// InputKind says how a human input (actor human) reached the harness. It is
// empty for every other actor and for human events whose kind is unknown
// (no raw line to tell typed from remote).
type InputKind string

const (
	InputTyped  InputKind = "typed"  // typed at the keyboard of the session
	InputPasted InputKind = "pasted" // contains a pasted block (<pasted_content>)
	InputBash   InputKind = "bash"   // !cmd shell input
	InputRemote InputKind = "remote" // sent through Remote Control
)

// Valid reports whether k is one of the defined input kinds.
func (k InputKind) Valid() bool {
	switch k {
	case InputTyped, InputPasted, InputBash, InputRemote:
		return true
	}
	return false
}

// TruncMark ends a text an adapter cut to a size limit (a tool input, a tool
// result): the full text is then only in the raw line, if that is kept.
const TruncMark = " …[truncated]"

// Kind classifies what an event is.
type Kind string

const (
	KindMessage    Kind = "message"
	KindToolUse    Kind = "tool_use"
	KindToolResult Kind = "tool_result"
	KindSystem     Kind = "system"
	KindMeta       Kind = "meta"
)

// Valid reports whether k is one of the defined kinds.
func (k Kind) Valid() bool {
	switch k {
	case KindMessage, KindToolUse, KindToolResult, KindSystem, KindMeta:
		return true
	}
	return false
}

// Event roles.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleSystem    = "system"
	RoleTool      = "tool"
)

// ValidRole reports whether r is one of the defined event roles.
func ValidRole(r string) bool {
	switch r {
	case RoleUser, RoleAssistant, RoleSystem, RoleTool:
		return true
	}
	return false
}

// Session is a (partial) session description. Zero values mean "unknown" and never
// overwrite known values in the store (see docs/explanation/design.md, upsert rule).
type Session struct {
	ID             string // "<harness>:<native id>"
	Harness        string
	HarnessVersion string
	NativeID       string
	ParentID       string
	Name           string // explicit title (Claude: custom-title); authoritative
	AITitle        string // harness-generated title (Claude: ai-title, legacy summary)
	AgentName      string
	Cwd            string
	GitRoot        string
	GitRemoteURL   string
	GitBranch      string
	Model          string
	// ContinuedIn is the session this one was continued in (Claude:
	// continued-in record), as a full session ID; empty if none is known.
	// The target session may be ingested later or never.
	ContinuedIn string
	// AccountID and OrganizationID identify the account the session ran on
	// (Claude: session-owner record); empty if unknown.
	AccountID      string
	OrganizationID string
	StartedAt      time.Time
	EndedAt        time.Time
}

// DisplayName returns the best human-readable title: Name, else AITitle,
// else AgentName (empty if none is known).
func (s Session) DisplayName() string {
	switch {
	case s.Name != "":
		return s.Name
	case s.AITitle != "":
		return s.AITitle
	}
	return s.AgentName
}

// ShortNativeID is a prefix of a native session ID long enough to tell
// sessions apart: 8 characters of a UUID, 14 of a Claude subagent
// ("agent-" + 8) or a Vibe subagent ("child-" + 8), 16 of an OpenCode session ("ses_" + the 12 hex digits of
// its creation time, unique per millisecond; the first 4 of them change
// only every 17 minutes). It is a reference the CLI accepts for the session.
func ShortNativeID(id string) string {
	n := 8
	switch {
	case strings.HasPrefix(id, "agent-"), strings.HasPrefix(id, "child-"):
		n = 14
	case strings.HasPrefix(id, "ses_"):
		n = 16
	}
	if len(id) <= n {
		return id
	}
	return id[:n]
}

// Event is one normalized entry of a session transcript.
type Event struct {
	ID        string // "<harness>:<native event id>[#<block>]"
	SessionID string
	TS        time.Time
	Kind      Kind
	Role      string // user, assistant, system, tool
	Actor     Actor
	// InputKind is set for human messages when known (see InputKind).
	InputKind InputKind
	Text      string
	ToolName  string
	Model     string
	// TokensIn is the whole input of the model call: fresh input plus
	// cache writes plus cache reads. TokensCacheRead and TokensCacheWrite
	// are the two cached parts of it (0 for none or unknown); fresh input
	// is TokensIn minus both.
	TokensIn         int64
	TokensCacheRead  int64
	TokensCacheWrite int64
	TokensOut        int64
	SourcePath       string
	SourceOffset     int64
	// Raw is the original JSON line (redacted before storing), with the
	// data of every attachment replaced by a blobref reference. It is set
	// by the adapters on ingest; the store's read queries leave it empty.
	Raw string
	// RawTruncated is set when Raw was dropped because the line exceeded the
	// configured size cap (ingest.raw_max_bytes).
	RawTruncated bool
	// Attachments are the binary parts (images, documents) the adapter
	// took out of Raw, in the order of their references; the store keeps
	// them as blobs. Read queries leave the list empty.
	Attachments []Attachment
}

// Attachment is one binary part of a transcript line (an image or a
// document delivered as base64) that lives outside Raw: the line refers to
// it by SHA256 (see internal/blobref), the store keeps the bytes once per
// hash.
type Attachment struct {
	// SHA256 is the hex digest of Data, the key of the stored blob.
	SHA256 string
	// MediaType is the type the harness delivered, e.g. "image/png".
	MediaType string
	// Data is the attachment as delivered, decoded.
	Data []byte
}

// Meta is a harness record that carries no message but belongs to a
// session: an attachment the harness injected, a queued command, a mode
// change, a file-history snapshot, a record type the adapter does not know.
// It is kept as its raw line (redacted and compressed by the store) so
// nothing of the transcript is lost; it is no event, has no text and
// counts in no statistic.
type Meta struct {
	// ID is "<harness>:<native id>", or "<harness>:<hash>" for a record
	// without an ID: the adapter hashes session, type and content, so the
	// same content is stored once per session.
	ID        string
	SessionID string
	// TS is the record's own time stamp, else the time of the record seen
	// before it in the same file, else zero (NULL).
	TS time.Time
	// Type is the harness's record type, e.g. "attachment".
	Type         string
	SourcePath   string
	SourceOffset int64
	// Raw is the complete JSON line (redacted before storing), with the
	// values of Attachments replaced by blobref references.
	Raw string
	// Attachments are large structured parts of the line the adapter took
	// out (a system prompt, tool definitions), stored once per hash like
	// the attachments of an event. Data is JSON for media type
	// application/json and is redacted like Raw.
	Attachments []Attachment
}

// Record is what an adapter emits per transcript line: session facts, zero
// or more events, zero or more meta records.
type Record struct {
	Session Session
	Events  []Event
	Meta    []Meta
}

// Offset returns the source offset of the record's first event or meta
// record; ok is false when it has neither.
func (r Record) Offset() (off int64, ok bool) {
	switch {
	case len(r.Events) > 0:
		return r.Events[0].SourceOffset, true
	case len(r.Meta) > 0:
		return r.Meta[0].SourceOffset, true
	}
	return 0, false
}
