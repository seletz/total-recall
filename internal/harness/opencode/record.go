package opencode

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// Message types of session_message (OpenCode 2.4: SessionMessage.Info).
// EventTypes become events; MetaTypes are kept as meta records. A type in
// neither list is kept as a meta record too, and doctor reports it.
var (
	EventTypes = []string{"user", "assistant", "synthetic", "system", "skill", "shell", "compaction"}
	MetaTypes  = []string{"agent-switched", "model-switched", "location-switched", "idle"}
	// PartTypes are the assistant content types (SessionMessage.AssistantContent).
	PartTypes = []string{"text", "reasoning", "tool"}
	// ToolStates are the states of a tool part.
	ToolStates = []string{"streaming", "running", "completed", "error"}
)

// item is one changed row: a session or a message, with the change time
// that orders it (eff; for a message the newest of its row and its parts).
type item struct {
	eff     int64
	session *sessionRow // a changed session row
	msg     *messageRow
}

// sessionRow is a session_v2 row.
type sessionRow struct {
	ID, ProjectID, Parent, Dir, Title, Version, Agent, Model string
	Created, Updated                                         int64
}

// messageRow is a session_message row.
type messageRow struct {
	ID, Session, Type string
	Seq               int64
	Created, Updated  int64
	Data              json.RawMessage
}

// partRow is a session_part row.
type partRow struct {
	Message, Session, Type, CallID string
	Ordinal                        int
	Created, Updated               int64
	Data                           json.RawMessage
	inline                         bool // from data.content of the message, no row of its own
}

// reader reads one snapshot of the database.
type reader struct {
	a        *Adapter
	path     string // the database, SourcePath of every event and meta record
	tx       *sql.Tx
	ctx      context.Context
	sessions map[string]*sessionRow
}

const sessionCols = `id, project_id, COALESCE(parent_id, ''), directory, COALESCE(title, ''), version,
	COALESCE(agent, ''), COALESCE(json_extract(model, '$.id'), ''), time_created, time_updated`

// newest returns the newest change time of any row the adapter reads.
func (r *reader) newest() (int64, error) {
	var n int64
	err := r.tx.QueryRowContext(r.ctx, `SELECT MAX(
		COALESCE((SELECT MAX(time_updated) FROM session_v2), 0),
		COALESCE((SELECT MAX(time_updated) FROM session_message), 0),
		COALESCE((SELECT MAX(time_updated) FROM session_part), 0))`).Scan(&n)
	return n, err
}

// changed returns the sessions and messages that changed after cursor,
// oldest change first.
func (r *reader) changed(cursor int64) ([]item, error) {
	var items []item
	rows, err := r.tx.QueryContext(r.ctx, `SELECT `+sessionCols+` FROM session_v2 WHERE time_updated > ? ORDER BY time_updated, id`, cursor)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.sessions[s.ID] = s
		items = append(items, item{eff: s.Updated, session: s})
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = r.tx.QueryContext(r.ctx, `SELECT id, session_id, type, seq, time_created, time_updated, data, eff FROM (
		SELECT m.*, MAX(m.time_updated, COALESCE((SELECT MAX(p.time_updated) FROM session_part p WHERE p.message_id = m.id), 0)) AS eff
		FROM session_message m) WHERE eff > ? ORDER BY eff, session_id, seq`, cursor)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m messageRow
		var data string
		var eff int64
		if err := rows.Scan(&m.ID, &m.Session, &m.Type, &m.Seq, &m.Created, &m.Updated, &data, &eff); err != nil {
			return nil, err
		}
		m.Data = json.RawMessage(data)
		items = append(items, item{eff: eff, msg: &m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Sessions before messages of the same time; a stable merge.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].eff != items[j].eff {
			return items[i].eff < items[j].eff
		}
		return items[i].session != nil && items[j].session == nil
	})
	return items, nil
}

func scanSession(rows interface{ Scan(...any) error }) (*sessionRow, error) {
	var s sessionRow
	err := rows.Scan(&s.ID, &s.ProjectID, &s.Parent, &s.Dir, &s.Title, &s.Version, &s.Agent, &s.Model, &s.Created, &s.Updated)
	return &s, err
}

// session returns the row of session id, read once per snapshot.
func (r *reader) session(id string) (*sessionRow, error) {
	if s, ok := r.sessions[id]; ok {
		return s, nil
	}
	s, err := scanSession(r.tx.QueryRowContext(r.ctx, `SELECT `+sessionCols+` FROM session_v2 WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		s = &sessionRow{ID: id}
	} else if err != nil {
		return nil, err
	}
	r.sessions[id] = s
	return s, nil
}

// facts are the session fields of s.
func facts(s *sessionRow) model.Session {
	return model.Session{
		ID: prefixed(s.ID), Harness: HarnessName, HarnessVersion: s.Version, NativeID: s.ID,
		ParentID: prefixed(s.Parent), AITitle: s.Title, AgentName: s.Agent, Cwd: s.Dir, Model: s.Model,
	}
}

// record builds the record of one changed item. ok is false when there is
// nothing to emit yet (an unfinished message).
func (r *reader) record(it item) (model.Record, bool, error) {
	if it.session != nil {
		return r.sessionRecord(it)
	}
	s, err := r.session(it.msg.Session)
	if err != nil {
		return model.Record{}, false, err
	}
	b := &builder{r: r, s: s, m: it.msg, off: it.eff - 1}
	if err := json.Unmarshal(it.msg.Data, &b.d); err != nil {
		// Not a JSON object: keep the row, it is all there is.
		b.d = msgData{}
		b.meta(it.msg.Type, b.messageRaw(), nil)
		return b.out(), true, nil
	}
	done, err := b.build()
	if err != nil || !done {
		return model.Record{}, false, err
	}
	return b.out(), true, nil
}

// volatileSessionCols change with every turn; the meta record of a session
// row leaves them out of its identity, so it changes only with the rest.
var volatileSessionCols = map[string]bool{
	"time_updated": true, "time_busy": true, "time_idle": true, "time_viewed": true, "idle_outcome": true,
	"time_suspended": true, "time_compacting": true, "resume_attempts": true, "cost": true,
	"tokens_input": true, "tokens_output": true, "tokens_reasoning": true, "tokens_cache_read": true, "tokens_cache_write": true,
}

// sessionRecord emits the facts of a changed session and the whole row as
// a meta record ("session").
func (r *reader) sessionRecord(it item) (model.Record, bool, error) {
	s := it.session
	row, err := r.rowJSON(`SELECT * FROM session_v2 WHERE id = ?`, s.ID)
	if err != nil {
		return model.Record{}, false, err
	}
	rec := model.Record{Session: facts(s)}
	if row != nil {
		ident := map[string]any{}
		for k, v := range row {
			if !volatileSessionCols[k] {
				ident[k] = v
			}
		}
		raw, _ := json.Marshal(row)
		rec.Meta = append(rec.Meta, model.Meta{
			ID: contentID(s.ID, "session", ident), SessionID: prefixed(s.ID), TS: millis(s.Created), Type: "session",
			SourcePath: r.path, SourceOffset: it.eff - 1, Raw: string(raw),
		})
	}
	return rec, true, nil
}

// rowJSON reads one row as a map from column to value; JSON text columns
// stay JSON.
func (r *reader) rowJSON(q string, args ...any) (map[string]any, error) {
	rows, err := r.tx.QueryContext(r.ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !rows.Next() {
		return nil, rows.Err()
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	out := map[string]any{}
	for i, c := range cols {
		v := vals[i]
		if b, ok := v.([]byte); ok {
			v = string(b)
		}
		if s, ok := v.(string); ok && (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) && json.Valid([]byte(s)) {
			v = json.RawMessage(s)
		}
		out[c] = v
	}
	return out, nil
}

// contentID is "opencode:<sha1>" over session, type and the value as JSON
// with sorted keys: equal content in a session is the same meta record.
func contentID(session, typ string, v any) string {
	b, _ := json.Marshal(v)
	h := sha1.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00", session, typ)
	h.Write(b)
	return prefixed(hex.EncodeToString(h.Sum(nil)))
}

func millis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// msgData is the union of the fields of all message types that the adapter reads.
type msgData struct {
	Time struct {
		Created   int64 `json:"created"`
		Completed int64 `json:"completed"`
	} `json:"time"`
	Text  string            `json:"text"`
	Files []json.RawMessage `json:"files"`
	Model *struct {
		ID string `json:"id"`
	} `json:"model"`
	Content []json.RawMessage `json:"content"`
	Tokens  *struct {
		Input     int64 `json:"input"`
		Output    int64 `json:"output"`
		Reasoning int64 `json:"reasoning"`
		Cache     struct {
			Read  int64 `json:"read"`
			Write int64 `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
	Error   *errorData `json:"error"`
	Command string     `json:"command"`
	Status  string     `json:"status"`
	Output  *struct {
		Output string `json:"output"`
	} `json:"output"`
	Summary string `json:"summary"`
}

type errorData struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// partData is the union of the fields of the assistant content types.
type partData struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	State struct {
		Status  string            `json:"status"`
		Input   json.RawMessage   `json:"input"`
		Content []json.RawMessage `json:"content"`
		Error   *errorData        `json:"error"`
	} `json:"state"`
	Time struct {
		Created   int64 `json:"created"`
		Completed int64 `json:"completed"`
	} `json:"time"`
}

// builder turns one message (and its parts) into a record.
type builder struct {
	r   *reader
	s   *sessionRow
	m   *messageRow
	d   msgData
	off int64
	rec model.Record
}

func (b *builder) out() model.Record {
	rec := b.rec
	rec.Session = facts(b.s)
	for _, e := range rec.Events {
		if rec.Session.StartedAt.IsZero() || e.TS.Before(rec.Session.StartedAt) {
			rec.Session.StartedAt = e.TS
		}
		if e.TS.After(rec.Session.EndedAt) {
			rec.Session.EndedAt = e.TS
		}
	}
	return rec
}

// ts is the message's creation time.
func (b *builder) ts() time.Time {
	if b.d.Time.Created != 0 {
		return millis(b.d.Time.Created)
	}
	return millis(b.m.Created)
}

// messageRaw is the message row as one JSON object.
func (b *builder) messageRaw() string {
	return rowRaw("session_message", []kv{
		{"id", b.m.ID}, {"session_id", b.m.Session}, {"type", b.m.Type}, {"seq", b.m.Seq},
		{"time_created", b.m.Created}, {"time_updated", b.m.Updated},
	}, b.m.Data)
}

func partRaw(p partRow) string {
	cols := []kv{{"message_id", p.Message}, {"session_id", p.Session}, {"ordinal", p.Ordinal}, {"type", p.Type}}
	if p.CallID != "" {
		cols = append(cols, kv{"call_id", p.CallID})
	}
	cols = append(cols, kv{"time_created", p.Created}, kv{"time_updated", p.Updated})
	return rowRaw("session_part", cols, p.Data)
}

type kv struct {
	k string
	v any
}

// rowRaw writes a row as {"table":…, <columns>…, "data":<data>}, data
// verbatim when it is JSON, else as a string.
func rowRaw(table string, cols []kv, data json.RawMessage) string {
	var buf bytes.Buffer
	buf.WriteString(`{"table":`)
	buf.WriteString(strconv.Quote(table))
	for _, c := range cols {
		v, _ := json.Marshal(c.v)
		buf.WriteString(",")
		buf.WriteString(strconv.Quote(c.k))
		buf.WriteString(":")
		buf.Write(v)
	}
	buf.WriteString(`,"data":`)
	if json.Valid(data) {
		buf.Write(bytes.TrimSpace(data))
	} else {
		s, _ := json.Marshal(string(data))
		buf.Write(s)
	}
	buf.WriteString("}")
	return buf.String()
}

// event returns an event of this message with the common fields set.
func (b *builder) event(id string, ts time.Time) model.Event {
	return model.Event{ID: prefixed(id), SessionID: prefixed(b.m.Session), TS: ts, SourcePath: b.r.path, SourceOffset: b.off}
}

// meta adds a meta record of type typ with raw and attachments.
func (b *builder) meta(typ, raw string, atts []model.Attachment) {
	b.rec.Meta = append(b.rec.Meta, model.Meta{
		ID: prefixed(b.m.ID), SessionID: prefixed(b.m.Session), TS: b.ts(), Type: typ,
		SourcePath: b.r.path, SourceOffset: b.off, Raw: raw, Attachments: atts,
	})
}

// humanActor is the actor of a prompt in this session: from the parent
// agent in a subagent session, else the person, unless a text rule says
// otherwise.
func (b *builder) humanActor(text string) (model.Actor, model.InputKind) {
	switch {
	case strings.HasPrefix(text, "<hc from="):
		return model.ActorPeer, ""
	case strings.HasPrefix(text, "<hc>"):
		return model.ActorAutomation, ""
	case b.s.Parent != "":
		return model.ActorPeer, ""
	}
	return model.ActorHuman, model.InputTyped
}

// build fills b.rec. done is false when the message is not finished yet.
func (b *builder) build() (done bool, err error) {
	ts := b.ts()
	switch b.m.Type {
	case "user":
		raw, atts, err := b.r.attachments(b.messageRaw())
		if err != nil {
			return false, err
		}
		e := b.event(b.m.ID, ts)
		e.Kind, e.Role, e.Raw, e.Attachments = model.KindMessage, model.RoleUser, raw, atts
		e.Actor, e.InputKind = b.humanActor(b.d.Text)
		e.Text = joinNonEmpty("\n", b.d.Text, placeholders(b.d.Files, atts))
		b.rec.Events = append(b.rec.Events, e)
	case "synthetic", "skill":
		e := b.event(b.m.ID, ts)
		e.Kind, e.Role, e.Actor, e.Text, e.Raw = model.KindMessage, model.RoleUser, model.ActorAutomation, b.d.Text, b.messageRaw()
		b.rec.Events = append(b.rec.Events, e)
	case "system":
		e := b.event(b.m.ID, ts)
		e.Kind, e.Role, e.Actor, e.Text, e.Raw = model.KindSystem, model.RoleSystem, model.ActorAutomation, b.d.Text, b.messageRaw()
		b.rec.Events = append(b.rec.Events, e)
	case "shell":
		if b.d.Status == "running" {
			return false, nil
		}
		raw := b.messageRaw()
		e := b.event(b.m.ID, ts)
		e.Kind, e.Role, e.Actor, e.InputKind, e.Text, e.Raw = model.KindMessage, model.RoleUser, model.ActorHuman, model.InputBash, "!"+b.d.Command, raw
		b.rec.Events = append(b.rec.Events, e)
		if b.d.Output != nil {
			res := b.event(b.m.ID+".result", tsOr(millis(b.d.Time.Completed), ts))
			res.Kind, res.Role, res.Actor, res.Raw = model.KindToolResult, model.RoleTool, model.ActorTool, raw
			res.Text = truncate(b.d.Output.Output, b.r.a.toolResultMax)
			b.rec.Events = append(b.rec.Events, res)
		}
	case "compaction":
		switch b.d.Status {
		case "running":
			return false, nil
		case "completed":
			e := b.event(b.m.ID, ts)
			e.Kind, e.Role, e.Actor, e.Text, e.Raw = model.KindMessage, model.RoleUser, model.ActorAutomation, b.d.Summary, b.messageRaw()
			b.rec.Events = append(b.rec.Events, e)
		default:
			b.meta("compaction", b.messageRaw(), nil)
		}
	case "assistant":
		return b.assistant()
	default: // state changes and unknown types
		b.meta(b.m.Type, b.messageRaw(), nil)
	}
	return true, nil
}

func tsOr(t, def time.Time) time.Time {
	if t.IsZero() {
		return def
	}
	return t
}

// assistant builds the events of an assistant turn from its part rows, or
// from data.content when it has none. The message row itself (model,
// usage, cost, finish) is kept as meta record "assistant".
func (b *builder) assistant() (bool, error) {
	if b.d.Time.Completed == 0 && b.d.Error == nil {
		return false, nil
	}
	parts, err := b.r.parts(b.m.ID)
	if err != nil {
		return false, err
	}
	if len(parts) == 0 {
		for i, c := range b.d.Content {
			parts = append(parts, partRow{Message: b.m.ID, Session: b.m.Session, Ordinal: i, Data: c, inline: true})
		}
	}
	msgRaw := b.messageRaw()
	b.meta("assistant", msgRaw, nil)
	ts := b.ts()
	model_ := ""
	if b.d.Model != nil {
		model_ = b.d.Model.ID
	}
	first := len(b.rec.Events)
	for _, p := range parts {
		var d partData
		if err := json.Unmarshal(p.Data, &d); err != nil {
			continue
		}
		raw := msgRaw
		if !p.inline {
			raw = partRaw(p)
		}
		id := fmt.Sprintf("%s#%d", b.m.ID, p.Ordinal)
		// A part row was written when the part started: text parts,
		// which carry no time of their own, are ordered by it.
		pts := ts
		if !p.inline && p.Created != 0 {
			pts = millis(p.Created)
		}
		base := b.event(id, pts)
		base.Role, base.Actor, base.Model, base.Raw = model.RoleAssistant, model.ActorAgent, model_, raw
		switch d.Type {
		case "text":
			e := base
			e.Kind, e.Text = model.KindMessage, d.Text
			b.rec.Events = append(b.rec.Events, e)
		case "tool":
			raw, atts, err := b.r.attachments(raw)
			if err != nil {
				return false, err
			}
			use := base
			use.Raw = raw
			if d.Time.Created != 0 {
				use.TS = millis(d.Time.Created)
			}
			use.Kind, use.ToolName, use.Text = model.KindToolUse, d.Name, truncate(toolInputText(d.State.Input), b.r.a.toolInputMax)
			b.rec.Events = append(b.rec.Events, use)
			if d.State.Status != "completed" && d.State.Status != "error" {
				continue
			}
			res := b.event(id+".result", tsOr(millis(d.Time.Completed), use.TS))
			res.Kind, res.Role, res.Actor, res.Raw, res.Attachments = model.KindToolResult, model.RoleTool, model.ActorTool, raw, atts
			t := contentText(d.State.Content, atts)
			if d.State.Status == "error" && d.State.Error != nil {
				t = joinNonEmpty("\n", "[error] "+d.State.Error.Message, t)
			}
			res.Text = truncate(t, b.r.a.toolResultMax)
			b.rec.Events = append(b.rec.Events, res)
		default: // reasoning and unknown content: kept, not an event
			if p.inline {
				continue // already in the "assistant" meta record
			}
			b.rec.Meta = append(b.rec.Meta, model.Meta{
				ID: prefixed(id), SessionID: prefixed(b.m.Session), TS: ts, Type: "part/" + d.Type,
				SourcePath: b.r.path, SourceOffset: b.off, Raw: raw,
			})
		}
	}
	if t := b.d.Tokens; t != nil {
		for i := first; i < len(b.rec.Events); i++ {
			if b.rec.Events[i].Role != model.RoleAssistant {
				continue
			}
			e := &b.rec.Events[i]
			e.TokensIn = t.Input + t.Cache.Read + t.Cache.Write
			e.TokensCacheRead, e.TokensCacheWrite = t.Cache.Read, t.Cache.Write
			e.TokensOut = t.Output + t.Reasoning
			break
		}
	}
	return true, nil
}

// parts reads the part rows of message id, by ordinal.
func (r *reader) parts(id string) ([]partRow, error) {
	rows, err := r.tx.QueryContext(r.ctx, `SELECT message_id, session_id, ordinal, type, COALESCE(call_id, ''), time_created, time_updated, data
		FROM session_part WHERE message_id = ? ORDER BY ordinal`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []partRow
	for rows.Next() {
		var p partRow
		var data string
		if err := rows.Scan(&p.Message, &p.Session, &p.Ordinal, &p.Type, &p.CallID, &p.Created, &p.Updated, &data); err != nil {
			return nil, err
		}
		p.Data = json.RawMessage(data)
		out = append(out, p)
	}
	return out, rows.Err()
}

// toolInputKeys are input fields that summarize a tool call well, in priority order.
var toolInputKeys = []string{"command", "filePath", "file_path", "path", "url", "query", "pattern", "description", "prompt"}

// toolInputText summarizes a tool input: the first well-known string
// field, else the compact JSON of the input.
func toolInputText(in json.RawMessage) string {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(in, &m); err == nil {
		for _, k := range toolInputKeys {
			var s string
			if json.Unmarshal(m[k], &s) == nil && s != "" {
				return s
			}
		}
	}
	var s string
	if json.Unmarshal(in, &s) == nil { // a streaming input is a string
		return s
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, in); err != nil {
		return string(in)
	}
	return buf.String()
}
