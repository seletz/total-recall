package vibe

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/gitinfo"
	"github.com/seletz/total-recall/internal/model"
)

// Kinds of a session (identity.kind) and of a tool call (detail.kind), and
// the tool name of a command the user ran with "!".
const (
	kindSubagent = "subagent"
	kindFork     = "fork"
	kindShell    = "shell"
	manualShell  = "shell"
)

// Marks in userDisplayContent of messages that start a turn although no
// person typed them.
var untyped = map[string]model.Actor{
	"vibe.session_message":       model.ActorPeer, // written by another session
	"vibe.session_reply_dropped": model.ActorAutomation,
	"vibe.scheduled_loop":        model.ActorAutomation,
	"vibe.subscription_event":    model.ActorAutomation,
}

// block is a content block of a message or of a tool's output.
type block struct {
	Type       string `json:"type"`
	Text       string `json:"text"`
	MIMEType   string `json:"mimeType"` // image of a tool
	Data       string `json:"data"`
	Attachment struct {
		MIMEType string `json:"mimeType"`
		Source   struct {
			Data string `json:"data"`
		} `json:"source"`
	} `json:"attachment"`
	Resource struct {
		URI  string `json:"uri"`
		Name string `json:"name"`
	} `json:"resource"`
}

type messageEntry struct {
	Role    string  `json:"role"`
	Source  string  `json:"source"`
	Content []block `json:"content"`
	Display struct {
		Content []struct {
			Type string `json:"type"`
		} `json:"content"`
	} `json:"userDisplayContent"`
}

type effectEntry struct {
	Detail struct {
		Kind     string `json:"kind"`
		ToolName string `json:"toolName"`
		// AgentName and ChildSessionID are those of a subagent.
		AgentName      string          `json:"agentName"`
		ChildSessionID string          `json:"childSessionId"`
		Input          json.RawMessage `json:"input"`
	} `json:"detail"`
	State struct {
		Status     string          `json:"status"`
		OutputText string          `json:"outputText"`
		Output     json.RawMessage `json:"output"`
		Reason     string          `json:"reason"`
		Error      struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"state"`
}

// reader maps the entries of one session to records.
type reader struct {
	a     *Adapter
	path  string
	id    string // native session ID
	st    *state
	facts model.Session
	// task: the next message that starts a turn is the task another
	// session's agent started this one with.
	task bool
}

func (a *Adapter) newReader(path string, st *state, fromStart bool) *reader {
	r := &reader{a: a, path: path, id: baseName(path), st: st}
	meta, rt := st.meta, st.runtime
	r.facts = model.Session{ID: prefixed(r.id), Harness: HarnessName, NativeID: r.id, Model: meta.Config.ModelName,
		// The first directory: origin_cwd is there only after a /cd.
		Cwd: cmp.Or(rt.Metadata.OriginCwd, rt.Metadata.Cwd, meta.Environment.WorkingDirectory)}
	// The path of a worktree of Vibe does not say where its repository is,
	// and Vibe deletes it; ingest checks the path against what Vibe names.
	if gitinfo.IsVibeWorktree(r.facts.Cwd) {
		r.facts.GitRoot = cmp.Or(meta.RepositoryRoot, meta.OriginDirectory)
	}
	if r.subagent() {
		r.facts.ParentID = prefixed(rt.Identity.ParentSessionID)
	}
	if meta.TitleSource == "manual" {
		r.facts.Name = meta.Title
	} else {
		r.facts.AITitle = meta.Title
	}
	r.task = fromStart && cmp.Or(rt.Metadata.StartedBy, meta.StartedBy) != ""
	return r
}

func baseName(path string) string {
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

func (r *reader) subagent() bool { return r.st.runtime.Identity.Kind == kindSubagent }

// prefixed returns "vibe:<id>", "" for "".
func prefixed(id string) string {
	if id == "" {
		return ""
	}
	return HarnessName + ":" + id
}

func millis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// record maps one entry. at is the cursor at which reading it starts. What
// is no message, call or checkpoint, and what is empty, becomes a meta
// record.
func (r *reader) record(e entry, at int64) model.Record {
	raw, atts := string(e.raw), []blobref.Attachment(nil)
	if out, xs, err := blobref.Extract(e.raw, attachmentRule); err == nil {
		raw, atts = string(out), xs
	}
	// Vibe derives the ID of an effect from the ID the provider gave the
	// call: two sessions can have the same, and so can two calls of one
	// session when a rewind dropped the first. The archive keeps both; the
	// creation time, which Vibe never changes, tells them apart.
	id := r.facts.ID + "#" + e.ID
	if e.Type == typeEffect {
		id += "@" + strconv.FormatInt(e.CreatedAt, 10)
	}
	base := model.Event{ID: id, SessionID: r.facts.ID, TS: millis(e.CreatedAt), SourcePath: r.path, SourceOffset: at, Raw: raw}

	var events []model.Event
	switch e.Type {
	case typeMessage:
		events = r.message(e, base)
	case typeEffect:
		events = r.effect(e, base)
	case typeResult:
		var d struct {
			AgentPath string `json:"agentPath"`
			Outcome   string `json:"outcome"`
			Message   string `json:"message"`
			Output    string `json:"output"`
		}
		_ = json.Unmarshal(e.raw, &d)
		base.Kind, base.Role, base.Actor = model.KindMessage, model.RoleUser, model.ActorPeer
		base.Text = cut(cmp.Or(d.Output, d.Message, fmt.Sprintf("[subagent %s %s]", d.AgentPath, d.Outcome)), r.a.toolResultMax)
		events = []model.Event{base}
	case typeCheckpoint:
		var d struct {
			Kind    string `json:"kind"`
			Message string `json:"message"`
			Details struct {
				Summary string `json:"summary"`
			} `json:"details"`
		}
		_ = json.Unmarshal(e.raw, &d)
		base.Kind, base.Role, base.Actor = model.KindSystem, model.RoleSystem, model.ActorAutomation
		base.Text = cmp.Or(d.Message, d.Kind)
		if d.Details.Summary != "" {
			base.Text += "\n" + d.Details.Summary
		}
		events = []model.Event{base}
	}
	sess := r.facts
	if len(events) == 0 {
		return model.Record{Session: sess, Meta: []model.Meta{{ID: id, SessionID: r.facts.ID, TS: base.TS, Type: cmp.Or(e.Type, "unknown"),
			SourcePath: r.path, SourceOffset: at, Raw: raw}}}
	}
	last := &events[len(events)-1] // the message, or the result of a call
	for _, x := range atts {
		x.MediaType = declaredType(e, x)
		last.Attachments = append(last.Attachments, model.Attachment{SHA256: x.SHA256, MediaType: x.MediaType, Data: x.Data})
	}
	sess.StartedAt, sess.EndedAt = events[0].TS, last.TS
	return model.Record{Session: sess, Events: events}
}

// declaredType is the media type of attachment x of a message as Vibe names
// it, next to the object that holds the data; else what the rule found.
func declaredType(e entry, x blobref.Attachment) string {
	var i int
	var d messageEntry
	if _, err := fmt.Sscanf(x.Path, "content[%d]", &i); err != nil || json.Unmarshal(e.raw, &d) != nil || i >= len(d.Content) {
		return x.MediaType
	}
	return cmp.Or(d.Content[i].Attachment.MIMEType, x.MediaType)
}

func (r *reader) message(e entry, ev model.Event) []model.Event {
	var d messageEntry
	_ = json.Unmarshal(e.raw, &d)
	ev.Kind, ev.Text = model.KindMessage, blocksText(d.Content)
	switch d.Role {
	case "assistant":
		ev.Role, ev.Actor, ev.Model = model.RoleAssistant, model.ActorAgent, r.facts.Model
	case "user":
		ev.Role = model.RoleUser
		ev.Actor, ev.InputKind = r.userActor(d)
	default:
		ev.Role, ev.Actor = model.RoleSystem, model.ActorAutomation
	}
	if strings.TrimSpace(ev.Text) == "" {
		return nil
	}
	return []model.Event{ev}
}

// userActor says who wrote a message of role user. The source alone does
// not: the task of a subagent, a scheduled prompt and a message of another
// session start a turn as well.
func (r *reader) userActor(d messageEntry) (model.Actor, model.InputKind) {
	if d.Source != "turn_start" && d.Source != "turn_steer" {
		return model.ActorAutomation, ""
	}
	task := r.task
	r.task = false
	if r.subagent() || task {
		return model.ActorPeer, ""
	}
	for _, b := range d.Display.Content {
		if actor, ok := untyped[b.Type]; ok {
			return actor, ""
		}
	}
	return model.ActorHuman, model.InputTyped
}

// effect maps a tool call, which Vibe keeps in one entry with its result.
func (r *reader) effect(e entry, ev model.Event) []model.Event {
	var d effectEntry
	_ = json.Unmarshal(e.raw, &d)
	use, res := ev, ev
	input := toolInput(d.Detail.Input)
	if d.Detail.Kind == kindShell && d.Detail.ToolName == manualShell && !r.subagent() {
		use.Kind, use.Role, use.Actor, use.InputKind = model.KindMessage, model.RoleUser, model.ActorHuman, model.InputBash
		use.Text = "!" + input
	} else {
		use.Kind, use.Role, use.Actor = model.KindToolUse, model.RoleAssistant, model.ActorAgent
		use.ToolName, use.Model, use.Text = d.Detail.ToolName, r.facts.Model, cut(input, r.a.toolInputMax)
	}
	if e.unfinished() {
		return []model.Event{use} // read as it is, see StaleAfter
	}
	res.ID += ".result"
	res.Kind, res.Role, res.Actor = model.KindToolResult, model.RoleTool, model.ActorTool
	res.TS = millis(max(e.CreatedAt, e.UpdatedAt))
	res.Text = cut(resultText(d), r.a.toolResultMax)
	return []model.Event{use, res}
}

// subagentName returns what the entry that started a subagent says about it
// and the subagent's own files do not: its name. ok is false for any other
// entry, and when the session of the subagent is not there to be read.
func (r *reader) subagentName(e entry) (child model.Session, ok bool) {
	if e.Type != typeEffect {
		return child, false
	}
	var d effectEntry
	_ = json.Unmarshal(e.raw, &d)
	id := d.Detail.ChildSessionID
	if id == "" || id != filepath.Base(id) || d.Detail.AgentName == "" || !isSession(filepath.Join(filepath.Dir(r.path), id)) {
		return child, false
	}
	return model.Session{ID: prefixed(id), Harness: HarnessName, NativeID: id, ParentID: r.facts.ID, AgentName: d.Detail.AgentName}, true
}

// toolInputKeys are the input fields that say what a call is about, in
// this order; the archive keeps the first there is (as for Claude Code, so
// that stats --tools --path finds a file whatever the harness).
var toolInputKeys = []string{"command", "file_path", "path", "url", "query", "pattern", "description", "prompt", "message", "skill", "task"}

// toolInput is the text of a call: the first well-known field of its
// input, else the input as compact JSON.
func toolInput(in json.RawMessage) string {
	var m map[string]any
	if json.Unmarshal(in, &m) == nil {
		for _, k := range toolInputKeys {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
	}
	return compact(in)
}

// compact is v without white space; "" for null and nothing.
func compact(v json.RawMessage) string {
	var b bytes.Buffer
	if err := json.Compact(&b, v); err != nil || b.String() == "null" {
		return ""
	}
	return b.String()
}

// resultText is what a tool returned, and why it failed or was stopped.
func resultText(d effectEntry) string {
	text := d.State.OutputText
	if text == "" {
		var out struct {
			Content *[]block `json:"content"`
		}
		if json.Unmarshal(d.State.Output, &out) == nil && out.Content != nil {
			text = blocksText(*out.Content)
		} else {
			text = compact(d.State.Output)
		}
	}
	for _, why := range []string{d.State.Error.Message, d.State.Reason} {
		if why != "" && !strings.Contains(text, why) {
			text = strings.TrimSpace(text + "\n" + why)
		}
	}
	return text
}

// blocksText joins the text of content blocks; other blocks get a
// placeholder.
func blocksText(bs []block) string {
	var parts []string
	for _, b := range bs {
		switch b.Type {
		case "text":
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		case "image":
			label := "[image " + cmp.Or(b.Attachment.MIMEType, b.MIMEType)
			if data := cmp.Or(b.Attachment.Source.Data, b.Data); data != "" {
				label += " " + sizeLabel(base64.StdEncoding.DecodedLen(len(data))-strings.Count(data[max(0, len(data)-2):], "="))
			}
			parts = append(parts, label+"]")
		case "resource":
			parts = append(parts, strings.TrimSpace("[resource "+cmp.Or(b.Resource.URI, b.Resource.Name))+"]")
		default:
			parts = append(parts, "["+b.Type+"]")
		}
	}
	return strings.Join(parts, "\n")
}

// attachmentRule is the blobref.Rule for the images of a message
// ({"kind":"inline","data"}, whose type stands one object further out) and
// of a tool's output ({"type":"image","data","mimeType"}).
func attachmentRule(f blobref.Fields) (dataKey, mediaType string, ok bool) {
	switch {
	case f["data"] == "":
		return "", "", false
	case f["kind"] == "inline":
		return "data", sniff(f["data"]), true
	case f["mimeType"] != "":
		return "data", f["mimeType"], true
	}
	return "", "", false
}

// sniff is the media type of base64 data, by its first bytes.
func sniff(data string) string {
	head, _ := base64.StdEncoding.DecodeString(data[:min(len(data), 512)&^3])
	return http.DetectContentType(head)
}

// sizeLabel formats a byte count for a placeholder.
func sizeLabel(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// cut caps s at n bytes (on a rune boundary) with model.TruncMark.
func cut(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + model.TruncMark
}

// MetaSession is the type of the meta record that keeps the state of a
// Vibe session: where it comes from, its directories, model and token sums.
const MetaSession = "session"

// sessionState is the line of the meta record. It holds what the archive
// has no column for, picked by name: Vibe's own files also carry the user
// name, settings and the system prompt.
type sessionState struct {
	ID                string          `json:"id"`
	Kind              string          `json:"kind,omitempty"`
	Parent            string          `json:"parent_session_id,omitempty"`
	Root              string          `json:"root_session_id,omitempty"`
	Depth             int             `json:"depth,omitempty"`
	StartedBy         string          `json:"started_by_session_id,omitempty"`
	ExternalImport    json.RawMessage `json:"external_import,omitempty"`
	Title             string          `json:"title,omitempty"`
	TitleSource       string          `json:"title_source,omitempty"`
	OriginDirectory   string          `json:"origin_directory,omitempty"`
	WorkingDirectory  string          `json:"working_directory,omitempty"`
	RepositoryRoot    string          `json:"repository_root,omitempty"`
	CheckoutRoot      string          `json:"checkout_root,omitempty"`
	ActiveModel       string          `json:"active_model,omitempty"`
	ModelName         string          `json:"model_name,omitempty"`
	ArchivedAt        string          `json:"archived_at,omitempty"`
	PinnedAt          string          `json:"pinned_at,omitempty"`
	EarlierSessionIDs []string        `json:"earlier_session_ids,omitempty"`
	ClearedInto       string          `json:"cleared_into,omitempty"`
	TokenUsage        *tokenUsage     `json:"token_usage,omitempty"`
}

// sessionRecord is the state of the session as facts and as a meta record,
// whose ID hashes the line, so the same state is stored once.
func (r *reader) sessionRecord(at int64) model.Record {
	meta, rt, live := r.st.meta, r.st.runtime, r.st.projection.Snapshot.Session
	line := sessionState{ID: r.id, Kind: rt.Identity.Kind, Parent: rt.Identity.ParentSessionID, Root: rt.Identity.RootSessionID,
		Depth: rt.Identity.Depth, StartedBy: cmp.Or(rt.Metadata.StartedBy, meta.StartedBy), ExternalImport: rt.Metadata.ExternalImport,
		Title: meta.Title, TitleSource: meta.TitleSource, OriginDirectory: cmp.Or(meta.OriginDirectory, r.facts.Cwd),
		WorkingDirectory: cmp.Or(meta.Environment.WorkingDirectory, rt.Metadata.Cwd), RepositoryRoot: meta.RepositoryRoot,
		CheckoutRoot: meta.CheckoutRoot, ActiveModel: meta.Config.ActiveModel, ModelName: meta.Config.ModelName,
		ArchivedAt: meta.ArchivedAt, PinnedAt: meta.PinnedAt, EarlierSessionIDs: meta.EarlierSessionIDs,
		ClearedInto: meta.ClearedInto, TokenUsage: live.TokenUsage}
	if string(line.ExternalImport) == "null" {
		line.ExternalImport = nil
	}
	raw, err := json.Marshal(line)
	if err != nil { // only an invalid RawMessage could, and it was parsed
		raw = []byte("{}")
	}
	h := sha256.Sum256([]byte(r.id + "\x00" + MetaSession + "\x00" + string(raw)))
	return model.Record{Session: r.facts, Meta: []model.Meta{{ID: HarnessName + ":" + hex.EncodeToString(h[:16]), SessionID: r.facts.ID,
		TS: millis(r.st.updated()), Type: MetaSession, SourcePath: r.path, SourceOffset: at, Raw: string(raw)}}}
}

// SessionUsage is what Vibe keeps about the model use of a session: sums
// over all calls, compactions included. It stores no tokens per message
// and no cost.
type SessionUsage struct {
	// InputTokens is the whole input, cached tokens included.
	InputTokens int64
	// CachedInputTokens is the part of it read from the cache.
	CachedInputTokens int64
	OutputTokens      int64
}

// ParseSessionUsage reads the usage from the line of a session meta
// record. ok is false for a line without one.
func ParseSessionUsage(raw string) (u SessionUsage, ok bool) {
	var line sessionState
	if err := json.Unmarshal([]byte(raw), &line); err != nil || line.TokenUsage == nil {
		return u, false
	}
	t := line.TokenUsage
	return SessionUsage{InputTokens: t.Input, CachedInputTokens: t.Cached, OutputTokens: t.Output}, true
}

// ParseForkedFrom reads from the line of a session meta record the ID of
// the session this one is a fork of; "" when it is none. A rewind into a
// new session makes a fork as well.
func ParseForkedFrom(raw string) string {
	var line sessionState
	if json.Unmarshal([]byte(raw), &line) != nil || line.Kind != kindFork {
		return ""
	}
	return prefixed(line.Parent)
}
