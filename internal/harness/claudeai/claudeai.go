// Package claudeai imports the data export of claude.ai: the chats (and,
// since Cowork moved there, the Cowork sessions) that run in the cloud and
// leave no local transcript. The export is a ZIP with conversations.json;
// each conversation becomes a session of harness "claude-ai", each message
// one or more events. Its format is not documented: the adapter decodes
// leniently and CheckFormat reports what it does not know.
//
// An import is explicit (`total-recall import claude-ai EXPORT`): the
// adapter is not among the harnesses ingest scans, its sources are the
// exports named. A source is read whole; offsets are not resumable inside
// it, so a read that stopped early starts over, and events are idempotent
// by the message UUIDs: a newer export of the same account adds only what
// is new, the same export again is unchanged.
package claudeai

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/seletz/total-recall/internal/model"
)

// HarnessName is the short name used in session and event IDs.
const HarnessName = "claude-ai"

// DefaultToolResultMaxBytes caps the text of tool results and tool inputs.
const DefaultToolResultMaxBytes = 4096

// conversationsFile is the file of the export with the chats.
const conversationsFile = "conversations.json"

// Adapter reads claude.ai exports. It is safe for concurrent use.
type Adapter struct {
	paths         []string
	toolResultMax int
	// folders maps chat UUIDs, project UUIDs and names to folders.
	folders map[string]string

	mu       sync.Mutex
	assigned map[string]string // session ID -> folder from the mapping
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithToolResultMaxBytes caps the text of tool results (default 4096);
// n <= 0 keeps the default.
func WithToolResultMaxBytes(n int) Option {
	return func(a *Adapter) {
		if n > 0 {
			a.toolResultMax = n
		}
	}
}

// New returns an adapter whose sources are the exports at paths: a ZIP as
// claude.ai sends it, the directory it unpacks to, or conversations.json
// itself.
func New(paths []string, opts ...Option) *Adapter {
	a := &Adapter{toolResultMax: DefaultToolResultMaxBytes}
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		a.paths = append(a.paths, p)
	}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Name implements harness.Adapter.
func (a *Adapter) Name() string { return HarnessName }

// Sources implements harness.Adapter: the exports given to New that
// exist; a directory stands for the conversations.json in it.
func (a *Adapter) Sources() ([]string, error) {
	var out []string
	for _, p := range a.paths {
		src, err := sourcePath(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		out = append(out, src)
	}
	return out, nil
}

// sourcePath is the file an export at p is read from: a ZIP or a
// conversations.json, or the conversations.json in a directory.
func sourcePath(p string) (string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		p = filepath.Join(p, conversationsFile)
		if _, err := os.Stat(p); err != nil {
			return "", err
		}
	}
	return p, nil
}

// Owns reports whether path is one of the exports given to New.
func (a *Adapter) Owns(path string) bool {
	for _, p := range a.paths {
		if src, err := sourcePath(p); err == nil && (src == path || p == path) {
			return true
		}
	}
	return false
}

// open returns a reader of the conversations.json of the export at path.
func open(path string) (io.ReadCloser, error) { return openFile(path, conversationsFile) }

// openFile returns a reader of the file name of the export at path: a
// ZIP, or the conversations.json whose directory holds name too.
func openFile(path, name string) (io.ReadCloser, error) {
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		if name != conversationsFile {
			path = filepath.Join(filepath.Dir(path), name)
		}
		return os.Open(path)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) == name && !strings.HasPrefix(f.Name, "__MACOSX/") {
			rc, err := f.Open()
			if err != nil {
				_ = zr.Close()
				return nil, err
			}
			return struct {
				io.Reader
				io.Closer
			}{rc, closers{rc, zr}}, nil
		}
	}
	_ = zr.Close()
	return nil, fmt.Errorf("claude-ai: %s has no %s", path, name)
}

type closers []io.Closer

func (c closers) Close() error {
	var err error
	for _, x := range c {
		err = errors.Join(err, x.Close())
	}
	return err
}

// conversations decodes the conversations of the export at path one by
// one and calls fn for each.
func conversations(ctx context.Context, path string, fn func(conversation) error) error {
	rc, err := open(path)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	dec := json.NewDecoder(rc)
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("claude-ai: %s: %w", path, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return fmt.Errorf("claude-ai: %s: %s is no JSON array", path, conversationsFile)
	}
	for dec.More() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var c conversation
		if err := dec.Decode(&c); err != nil {
			return fmt.Errorf("claude-ai: %s: %w", path, err)
		}
		if err := fn(c); err != nil {
			return err
		}
	}
	return nil
}

// Parse implements harness.Adapter. An export is read whole: offset is 0
// or where a previous read stopped, which starts over (events are
// idempotent); Parse returns the size of the export, so the same export
// again is unchanged. Every record has source offset 0.
func (a *Adapter) Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return offset, err
	}
	if offset >= fi.Size() && offset > 0 {
		return offset, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	names := projectNames(path)
	err = conversations(ctx, path, func(c conversation) error {
		for _, r := range a.records(c, abs, names) {
			if err := emit(r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// session returns the session of a conversation.
func (a *Adapter) session(c conversation) model.Session {
	s := model.Session{
		ID: HarnessName + ":" + c.UUID, Harness: HarnessName, NativeID: c.UUID,
		Name: c.Name, Model: c.Model, StartedAt: c.CreatedAt, EndedAt: c.UpdatedAt,
	}
	if c.Account != nil {
		s.AccountID = c.Account.UUID
	}
	return s
}

// records maps one conversation: one record per message with its events,
// and per attachment a meta record. A conversation without UUID is
// skipped; one without messages still yields its session.
func (a *Adapter) records(c conversation, path string, names map[string]string) []model.Record {
	if c.UUID == "" {
		return nil
	}
	sess := a.session(c)
	sess.Cwd = a.cwd(c, names)
	out := []model.Record{{Session: sess}}
	for _, m := range c.Messages {
		if m.UUID == "" {
			continue
		}
		rec := model.Record{Session: sess}
		rec.Events = a.events(c, m, sess.ID, path)
		for i, at := range m.Attachments {
			rec.Meta = append(rec.Meta, attachmentMeta(m, i, at, sess.ID, path))
		}
		if len(rec.Events) > 0 || len(rec.Meta) > 0 {
			out = append(out, rec)
		}
	}
	return out
}

// events maps a message: a human message is one event with its text and
// a line per attachment and file; an assistant message one event per text,
// tool use and tool result block (thinking is left in raw).
func (a *Adapter) events(c conversation, m message, sid, path string) []model.Event {
	ts := m.CreatedAt
	base := model.Event{SessionID: sid, TS: ts, SourcePath: path, Raw: string(m.raw)}
	id := HarnessName + ":" + m.UUID
	if m.Sender == "human" {
		e := base
		e.ID, e.Kind, e.Role, e.Actor = id, model.KindMessage, "user", model.ActorHuman
		e.InputKind = model.InputTyped
		e.Text = humanText(m)
		return []model.Event{e}
	}
	blocks := m.Content
	if len(blocks) == 0 && m.Text != "" {
		blocks = []block{{Type: "text", Text: m.Text}}
	}
	var out []model.Event
	for i, b := range blocks {
		e := base
		e.ID = fmt.Sprintf("%s#%d", id, i)
		e.Role, e.Model = "assistant", c.Model
		if b.StartTimestamp != nil && !b.StartTimestamp.IsZero() {
			e.TS = *b.StartTimestamp
		}
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) == "" {
				continue
			}
			e.Kind, e.Actor, e.Text = model.KindMessage, model.ActorAgent, b.Text
		case "tool_use":
			e.Kind, e.Actor, e.ToolName = model.KindToolUse, model.ActorAgent, b.Name
			e.Text = cut(string(b.Input), a.toolResultMax)
		case "tool_result":
			e.Kind, e.Actor, e.Role, e.ToolName = model.KindToolResult, model.ActorTool, "tool", b.Name
			e.Text = cut(resultText(b.Content), a.toolResultMax)
		default:
			continue
		}
		out = append(out, e)
	}
	return out
}

// humanText is the text of a human message, followed by a line per
// attachment and uploaded file (their names; the extracted text is kept
// in a meta record).
func humanText(m message) string {
	text := m.Text
	if text == "" {
		var parts []string
		for _, b := range m.Content {
			if b.Type == "text" && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		text = strings.Join(parts, "\n\n")
	}
	var lines []string
	for _, at := range m.Attachments {
		lines = append(lines, "[attachment: "+at.FileName+"]")
	}
	for _, f := range m.Files {
		if f.FileName != "" {
			lines = append(lines, "[file: "+f.FileName+"]")
		}
	}
	if len(lines) == 0 {
		return text
	}
	if text != "" {
		text += "\n\n"
	}
	return text + strings.Join(lines, "\n")
}

// resultText is the text of a tool result's content: a string or a list
// of blocks with text.
func resultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type, Text string
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return string(raw)
}

// attachmentMeta keeps an attachment with its extracted text as a meta
// record of type "attachment": redacted and compressed by the store like
// raw, no event.
func attachmentMeta(m message, i int, at attachment, sid, path string) model.Meta {
	b, _ := json.Marshal(at)
	return model.Meta{
		ID: fmt.Sprintf("%s:%s@%d", HarnessName, m.UUID, i), SessionID: sid, TS: m.CreatedAt,
		Type: "attachment", SourcePath: path, Raw: string(b),
	}
}

// cut caps s at n bytes on a rune boundary.
func cut(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	for n > 0 && !utf8RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }
