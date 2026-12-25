package crush

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/model"
)

// Part types of messages.parts the adapter knows. Parser and format check
// (doctor) share the list.
var KnownPartTypes = []string{
	"text", "reasoning", "image_url", "binary", "tool_call", "tool_result", "finish", "shell_command", "sub_agent_report",
}

// Columns the adapter reads; doctor reports a database without them.
var (
	ExpectedMessageColumns = []string{"id", "session_id", "role", "parts", "model", "created_at", "updated_at", "finished_at", "provider", "is_summary_message"}
	ExpectedSessionColumns = []string{"id", "parent_session_id", "title", "prompt_tokens", "completion_tokens", "cost", "created_at", "updated_at"}
)

// part is one entry of messages.parts.
type part struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// decodeParts decodes messages.parts; text that is not a JSON array is no
// part (doctor counts it as malformed).
func decodeParts(s string) []part {
	var ps []part
	if err := json.Unmarshal([]byte(s), &ps); err != nil {
		return nil
	}
	return ps
}

type textData struct {
	Text   string `json:"text"`
	Hidden bool   `json:"hidden"`
}

type toolCallData struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Input       string `json:"input"`
	StartedAtMs int64  `json:"started_at_ms"`
}

type toolResultData struct {
	ToolCallID   string `json:"tool_call_id"`
	Name         string `json:"name"`
	Content      string `json:"content"`
	Data         string `json:"data"`
	MIMEType     string `json:"mime_type"`
	IsError      bool   `json:"is_error"`
	FinishedAtMs int64  `json:"finished_at_ms"`
}

type finishData struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Details string `json:"details"`
}

type binaryData struct {
	Path     string `json:"Path"`
	MIMEType string `json:"MIMEType"`
	Data     string `json:"Data"`
}

type imageURLData struct {
	URL string `json:"url"`
}

type shellData struct {
	Command  string `json:"command"`
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}

type reportData struct {
	Label  string `json:"label"`
	Output string `json:"output"`
	Failed bool   `json:"failed"`
	Job    string `json:"job"`
}

// prefixed returns "crush:<id>", "" for "".
func prefixed(id string) string {
	if id == "" {
		return ""
	}
	return HarnessName + ":" + id
}

// cut caps s at n bytes (on a rune boundary) with model.TruncMark.
func cut(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8Start(s[i]) {
		i--
	}
	return s[:i] + model.TruncMark
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// attachmentRule is the blobref.Rule for Crush's two shapes of file data:
// a binary part ({"Path","MIMEType","Data"}) and a tool result with data
// ({"data","mime_type"}).
func attachmentRule(f blobref.Fields) (dataKey, mediaType string, ok bool) {
	if f["MIMEType"] != "" && f["Data"] != "" {
		return "Data", f["MIMEType"], true
	}
	if f["mime_type"] != "" && f["data"] != "" {
		return "data", f["mime_type"], true
	}
	return "", "", false
}

// partIndex returns the part index of an attachment path "parts[i]…".
func partIndex(path string) (int, bool) {
	const prefix = "parts["
	if !strings.HasPrefix(path, prefix) {
		return 0, false
	}
	rest := path[len(prefix):]
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(rest[:end])
	return n, err == nil
}

// sizeLabel formats a byte count for a placeholder.
func sizeLabel(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return strconv.Itoa(n) + " B"
}

// userActor classifies the text of a user message. Crush's child sessions
// (subagent tasks, title generation) get their prompts from the agent;
// hidden text is a continuation Crush generated itself.
func userActor(sessionID string, parent bool, hidden bool) (model.Actor, model.InputKind) {
	switch {
	case strings.HasPrefix(sessionID, "title-"):
		return model.ActorAutomation, ""
	case parent:
		return model.ActorPeer, ""
	case hidden:
		return model.ActorAutomation, ""
	}
	return model.ActorHuman, model.InputTyped
}

// record maps one finished message (and, the first time a session comes up
// in this Parse, its session row as a meta record) to a model.Record.
// at is the cursor at which reading the message starts: the source offset
// of its events and meta records.
func (a *Adapter) record(path string, at int64, m row, sessions map[string]row, cwd string, metaDone map[string]bool) model.Record {
	native := m.str("session_id")
	sid := prefixed(native)
	srow, known := sessions[native]
	parent := known && srow.str("parent_session_id") != ""
	role := m.str("role")
	// A message is complete when it finishes: an assistant's text is
	// timestamped then (Crush creates the row when the stream starts).
	ts := time.Unix(m.int("created_at"), 0).UTC()
	if f := m.int("finished_at"); role == "assistant" && f > 0 {
		ts = time.Unix(f, 0).UTC()
	}
	msgModel := m.str("model")

	sess := sessionFacts(native, srow, known, cwd)
	sess.StartedAt, sess.EndedAt = ts, ts
	if role == "assistant" {
		sess.Model = msgModel
	}

	raw := rawJSON(m, "_rowid_", "parts")
	var atts []blobref.Attachment
	if out, xs, err := blobref.Extract([]byte(raw), attachmentRule); err == nil {
		raw, atts = string(out), xs
	}
	sizes := map[string]int{}
	for _, x := range atts {
		sizes[x.SHA256] = len(x.Data)
	}
	parts := decodeParts(m.str("parts"))
	// Placeholders need the hash of the data of part i.
	attOf := map[int][]blobref.Attachment{}
	for _, x := range atts {
		if i, ok := partIndex(x.Path); ok {
			attOf[i] = append(attOf[i], x)
		}
	}
	placeholder := func(kind, mime string, i int) string {
		if xs := attOf[i]; len(xs) > 0 {
			return "[" + kind + " " + mime + " " + sizeLabel(sizes[xs[0].SHA256]) + "]"
		}
		if mime != "" {
			return "[" + kind + " " + mime + "]"
		}
		return "[" + kind + "]"
	}

	summary := m.int("is_summary_message") != 0
	msgID := m.str("id")
	var events []model.Event
	add := func(i int, e model.Event) {
		e.ID = fmt.Sprintf("%s:%s#%d", HarnessName, msgID, i)
		e.SessionID = sid
		if e.TS.IsZero() {
			e.TS = ts
		}
		e.SourcePath, e.SourceOffset, e.Raw = path, at, raw
		for _, x := range attOf[i] {
			e.Attachments = append(e.Attachments, model.Attachment{SHA256: x.SHA256, MediaType: x.MediaType, Data: x.Data})
		}
		events = append(events, e)
	}
	for i, p := range parts {
		switch p.Type {
		case "text":
			var d textData
			_ = json.Unmarshal(p.Data, &d)
			if strings.TrimSpace(d.Text) == "" {
				continue
			}
			e := model.Event{Kind: model.KindMessage, Text: d.Text}
			switch role {
			case "user":
				e.Role = model.RoleUser
				e.Actor, e.InputKind = userActor(native, parent, d.Hidden)
			case "system":
				e.Role, e.Actor = model.RoleSystem, model.ActorAutomation
			default:
				e.Role, e.Actor, e.Model = model.RoleAssistant, model.ActorAgent, msgModel
				if summary {
					e.Actor = model.ActorAutomation
				}
			}
			add(i, e)
		case "tool_call":
			var d toolCallData
			_ = json.Unmarshal(p.Data, &d)
			e := model.Event{Kind: model.KindToolUse, Role: model.RoleAssistant, Actor: model.ActorAgent,
				ToolName: d.Name, Model: msgModel, Text: cut(toolInputText(d.Input), a.toolInputMax)}
			if d.StartedAtMs > 0 {
				e.TS = time.UnixMilli(d.StartedAtMs).UTC()
			}
			add(i, e)
		case "tool_result":
			var d toolResultData
			_ = json.Unmarshal(p.Data, &d)
			text := d.Content
			if d.MIMEType != "" && d.Data != "" {
				text = strings.TrimSpace(text + "\n" + placeholder("file", d.MIMEType, i))
			}
			// tool_name is for tool calls only (search --json contract);
			// the result's tool stays in raw.
			e := model.Event{Kind: model.KindToolResult, Role: model.RoleTool, Actor: model.ActorTool,
				Text: cut(text, a.toolResultMax)}
			if d.FinishedAtMs > 0 {
				e.TS = time.UnixMilli(d.FinishedAtMs).UTC()
			}
			add(i, e)
		case "binary":
			var d binaryData
			_ = json.Unmarshal(p.Data, &d)
			kind := "file"
			if strings.HasPrefix(d.MIMEType, "image/") {
				kind = "image"
			}
			actor, input := userActor(native, parent, false)
			add(i, model.Event{Kind: model.KindMessage, Role: model.RoleUser, Actor: actor, InputKind: input,
				Text: placeholder(kind, d.MIMEType, i)})
		case "image_url":
			var d imageURLData
			_ = json.Unmarshal(p.Data, &d)
			actor, input := userActor(native, parent, false)
			text := "[image]"
			if !strings.HasPrefix(d.URL, "data:") && d.URL != "" {
				text = "[image " + d.URL + "]"
			}
			add(i, model.Event{Kind: model.KindMessage, Role: model.RoleUser, Actor: actor, InputKind: input, Text: text})
		case "shell_command":
			var d shellData
			_ = json.Unmarshal(p.Data, &d)
			text := "!" + d.Command
			if d.Output != "" {
				text += "\n" + d.Output
			}
			add(i, model.Event{Kind: model.KindMessage, Role: model.RoleUser, Actor: model.ActorHuman,
				InputKind: model.InputBash, Text: cut(text, a.toolResultMax)})
		case "sub_agent_report":
			var d reportData
			_ = json.Unmarshal(p.Data, &d)
			from := "subagent"
			if d.Job != "" {
				from = "job " + d.Job
			}
			text := fmt.Sprintf("[%s report %q]\n%s", from, d.Label, d.Output)
			add(i, model.Event{Kind: model.KindMessage, Role: model.RoleUser, Actor: model.ActorAutomation, Text: cut(text, a.toolResultMax)})
		case "finish":
			var d finishData
			_ = json.Unmarshal(p.Data, &d)
			if d.Reason == "error" && (d.Message != "" || d.Details != "") {
				add(i, model.Event{Kind: model.KindSystem, Role: model.RoleSystem, Actor: model.ActorAutomation,
					Text: strings.TrimSpace("error: " + d.Message + "\n" + d.Details)})
			}
		}
		// reasoning stays in raw only, like thinking blocks of Claude Code.
	}

	rec := model.Record{Session: sess, Events: events}
	if known && !metaDone[native] {
		metaDone[native] = true
		rec.Meta = append(rec.Meta, sessionMeta(path, at, srow))
	}
	return rec
}

// sessionFacts are the session facts of the session native: ID, parent,
// title (Crush generates it), working directory.
func sessionFacts(native string, srow row, known bool, cwd string) model.Session {
	sess := model.Session{ID: prefixed(native), Harness: HarnessName, NativeID: native, Cwd: cwd}
	if known {
		sess.ParentID = prefixed(srow.str("parent_session_id"))
		if t := srow.str("title"); t != "" && !strings.HasPrefix(native, "title-") {
			sess.AITitle = t
		}
	}
	return sess
}

// sessionMeta is the session row as a meta record; its ID hashes the row,
// so the same state is stored once.
func sessionMeta(path string, at int64, srow row) model.Meta {
	native := srow.str("id")
	sraw := rawJSON(srow, "", "")
	h := sha256.Sum256([]byte(native + "\x00session\x00" + sraw))
	return model.Meta{ID: HarnessName + ":" + hex.EncodeToString(h[:16]), SessionID: prefixed(native),
		TS: time.Unix(srow.int("updated_at"), 0).UTC(), Type: MetaSession, SourcePath: path, SourceOffset: at, Raw: sraw}
}

// sessionRecord carries what Crush changed in a session row without a new
// message (#455): the session facts (title) and the row as a meta record.
func (a *Adapter) sessionRecord(path string, at int64, srow row, cwd string) model.Record {
	return model.Record{Session: sessionFacts(srow.str("id"), srow, true, cwd), Meta: []model.Meta{sessionMeta(path, at, srow)}}
}

// MetaFileHistory is the meta record type of a file version (Crush's
// table files): the row without its content, plus the member "blob" with
// the reference to the content when it is kept. The name is the neutral
// one the store's file search knows (store.FileHistoryTypes).
const MetaFileHistory = "file-history"

// fileRecord is one file version as a meta record of its session. The
// content is an attachment (text/plain, redacted by ingest, or
// application/octet-stream for binary data) when the adapter keeps file
// history and it is within the size cap.
func (a *Adapter) fileRecord(path string, at int64, f row, sessions map[string]row, cwd string) model.Record {
	native := f.str("session_id")
	srow, known := sessions[native]
	raw := rawJSON(f, "_rowid_", "", "content")
	var atts []model.Attachment
	content := f.str("content")
	switch {
	case !a.fileHistory:
	case len(content) > a.fileMax:
		a.logf("crush %s: file %s (%s) left out: %d bytes over %d", path, f.str("path"), f.str("id"), len(content), a.fileMax)
	default:
		media := "text/plain"
		if !utf8.ValidString(content) {
			media = "application/octet-stream"
		}
		data := []byte(content)
		sha := blobref.Hash(data)
		atts = append(atts, model.Attachment{SHA256: sha, MediaType: media, Data: data})
		raw = strings.TrimSuffix(raw, "}") + `,"blob":` + strconv.Quote(blobref.Ref{SHA256: sha}.String()) + "}"
	}
	m := model.Meta{ID: HarnessName + ":file-" + f.str("id"), SessionID: prefixed(native),
		TS: time.Unix(f.int("created_at"), 0).UTC(), Type: MetaFileHistory, SourcePath: path, SourceOffset: at,
		Raw: raw, Attachments: atts}
	return model.Record{Session: sessionFacts(native, srow, known, cwd), Meta: []model.Meta{m}}
}
