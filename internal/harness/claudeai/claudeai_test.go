package claudeai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claudeai/aiexport"
	"github.com/seletz/total-recall/internal/model"
)

var _ harness.Adapter = (*Adapter)(nil)

var t0 = time.Date(2026, 10, 7, 18, 0, 0, 0, time.UTC)

const (
	conv1 = "1c000000-0000-4000-8000-000000000001"
	conv2 = "1c000000-0000-4000-8000-000000000002"
)

// fixture is a small synthetic export: a chat about the kompass app with
// an attachment, an uploaded file, a tool call and its result, a thinking
// block; and a short second chat.
func fixture() []aiexport.Conversation {
	return []aiexport.Conversation{
		{UUID: conv1, Name: "Kompass kalibrieren", Account: "ac000000-0000-4000-8000-000000000001", Model: "claude-test",
			Created: t0, Updated: t0.Add(10 * time.Minute), Messages: []aiexport.Message{
				{UUID: "m1", Sender: "human", Created: t0, Text: "Wie kalibriere ich den Kompass?",
					Attachments: []aiexport.Attachment{{Name: "anleitung.txt", Type: "text/plain", Content: "Drehe das Gerät in einer Acht."}},
					Files:       []string{"foto.png"}},
				{UUID: "m2", Sender: "assistant", Created: t0.Add(time.Minute), Blocks: []map[string]any{
					aiexport.Thinking("Ich lese die Anleitung.", t0.Add(time.Minute)),
					aiexport.TextBlock("Ich sehe in der Anleitung nach.", t0.Add(time.Minute+time.Second)),
					aiexport.ToolUse("web_search", map[string]any{"query": "kompass kalibrieren acht"}, t0.Add(time.Minute+2*time.Second)),
					aiexport.ToolResult("web_search", strings.Repeat("Treffer ", 1000), t0.Add(time.Minute+3*time.Second)),
					aiexport.TextBlock("Drehe das Gerät langsam in einer Acht.", t0.Add(time.Minute+4*time.Second)),
				}},
			}},
		{UUID: conv2, Name: "Packliste", Created: t0.Add(time.Hour), Updated: t0.Add(time.Hour), Messages: []aiexport.Message{
			{UUID: "m3", Sender: "human", Created: t0.Add(time.Hour), Text: "Was gehört auf eine Packliste?"},
			{UUID: "m4", Sender: "assistant", Created: t0.Add(time.Hour + time.Minute), Text: "Regenjacke, Karte, Kompass."},
		}},
	}
}

func parse(t *testing.T, a *Adapter, path string, offset int64) ([]model.Record, int64) {
	t.Helper()
	var recs []model.Record
	end, err := a.Parse(context.Background(), path, offset, func(r model.Record) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return recs, end
}

// TestSources: a ZIP, an unpacked directory and conversations.json itself
// are exports; a missing path is none.
func TestSources(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "data-2026-10-08.zip")
	unpacked := filepath.Join(dir, "unpacked")
	if err := aiexport.WriteZip(zipPath, fixture()); err != nil {
		t.Fatal(err)
	}
	if err := aiexport.WriteDir(unpacked, fixture()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"zip", zipPath, zipPath},
		{"directory", unpacked, filepath.Join(unpacked, "conversations.json")},
		{"file", filepath.Join(unpacked, "conversations.json"), filepath.Join(unpacked, "conversations.json")},
		{"missing", filepath.Join(dir, "nothing.zip"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := New([]string{tc.in})
			got, err := a.Sources()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, ",") != tc.want {
				t.Errorf("Sources = %v, want %q", got, tc.want)
			}
			if tc.want != "" {
				if !a.Owns(tc.want) {
					t.Errorf("Owns(%s) = false", tc.want)
				}
				if recs, _ := parse(t, a, tc.want, 0); len(recs) == 0 {
					t.Error("no records")
				}
			}
		})
	}
	if New([]string{zipPath}).Owns(filepath.Join(dir, "other.zip")) {
		t.Error("owns another export")
	}
}

// TestParse: a conversation is a session with its name, model, account
// and times; a human message one event with the names of attachments and
// files; an assistant message one event per text, tool use and tool result
// block, the tool result capped; thinking stays in raw; an attachment's
// extracted text is a meta record.
func TestParse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.zip")
	if err := aiexport.WriteZip(path, fixture()); err != nil {
		t.Fatal(err)
	}
	a := New([]string{path}, WithToolResultMaxBytes(100))
	recs, end := parse(t, a, path, 0)
	fi, _ := os.Stat(path)
	if end != fi.Size() {
		t.Errorf("end = %d, size %d", end, fi.Size())
	}
	sessions := map[string]model.Session{}
	var events []model.Event
	var metas []model.Meta
	for _, r := range recs {
		sessions[r.Session.ID] = r.Session
		events = append(events, r.Events...)
		metas = append(metas, r.Meta...)
	}
	s := sessions["claude-ai:"+conv1]
	if s.Harness != HarnessName || s.Name != "Kompass kalibrieren" || s.Model != "claude-test" || s.AccountID != "ac000000-0000-4000-8000-000000000001" ||
		!s.StartedAt.Equal(t0) || !s.EndedAt.Equal(t0.Add(10*time.Minute)) || s.Cwd != ProjectRoot {
		t.Errorf("session 1 = %+v", s)
	}
	if len(sessions) != 2 {
		t.Errorf("%d sessions", len(sessions))
	}
	type ev struct {
		id   string
		kind model.Kind
		act  model.Actor
		tool string
	}
	want := []ev{
		{"claude-ai:m1", model.KindMessage, model.ActorHuman, ""},
		{"claude-ai:m2#1", model.KindMessage, model.ActorAgent, ""},
		{"claude-ai:m2#2", model.KindToolUse, model.ActorAgent, "web_search"},
		{"claude-ai:m2#3", model.KindToolResult, model.ActorTool, "web_search"},
		{"claude-ai:m2#4", model.KindMessage, model.ActorAgent, ""},
		{"claude-ai:m3", model.KindMessage, model.ActorHuman, ""},
		{"claude-ai:m4#0", model.KindMessage, model.ActorAgent, ""},
	}
	if len(events) != len(want) {
		t.Fatalf("%d events, want %d: %+v", len(events), len(want), events)
	}
	for i, w := range want {
		e := events[i]
		if e.ID != w.id || e.Kind != w.kind || e.Actor != w.act || e.ToolName != w.tool || e.Raw == "" || e.TS.IsZero() {
			t.Errorf("event %d = %s %s %s %q, want %+v", i, e.ID, e.Kind, e.Actor, e.ToolName, w)
		}
	}
	if h := events[0].Text; h != "Wie kalibriere ich den Kompass?\n\n[attachment: anleitung.txt]\n[file: foto.png]" || events[0].InputKind != model.InputTyped {
		t.Errorf("human text = %q (%s)", h, events[0].InputKind)
	}
	if n := len(events[3].Text); n > 100 {
		t.Errorf("tool result %d bytes, cap 100", n)
	}
	if !events[1].TS.Equal(t0.Add(time.Minute+time.Second)) || events[1].Model != "claude-test" {
		t.Errorf("block time and model = %v %q", events[1].TS, events[1].Model)
	}
	for _, e := range events {
		if strings.Contains(e.Text, "Ich lese die Anleitung") {
			t.Errorf("thinking became event %s", e.ID)
		}
	}
	if len(metas) != 1 || metas[0].Type != "attachment" || !strings.Contains(metas[0].Raw, "Drehe das Gerät in einer Acht.") || metas[0].SessionID != "claude-ai:"+conv1 {
		t.Errorf("meta = %+v", metas)
	}
	// The same export again from the end: nothing.
	if again, _ := parse(t, a, path, end); len(again) != 0 {
		t.Errorf("parse from the end: %d records", len(again))
	}
	// A read that stopped early starts over: the same records.
	if over, _ := parse(t, a, path, 5); len(over) != len(recs) {
		t.Errorf("parse from 5: %d records, want %d", len(over), len(recs))
	}
}

// TestParseOlderFormat: messages without content blocks (older exports)
// use their text.
func TestParseOlderFormat(t *testing.T) {
	p := filepath.Join(t.TempDir(), "conversations.json")
	const js = `[{"uuid":"c-old","name":"Alt","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:05:00Z",
	  "chat_messages":[
	    {"uuid":"o1","text":"Hallo","sender":"human","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:00Z","attachments":[],"files":[]},
	    {"uuid":"o2","text":"Hallo zurück","sender":"assistant","created_at":"2025-03-01T10:00:05Z","updated_at":"2025-03-01T10:00:05Z","attachments":[],"files":[]}]}]`
	if err := os.WriteFile(p, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	recs, _ := parse(t, New([]string{p}), p, 0)
	var texts []string
	for _, r := range recs {
		for _, e := range r.Events {
			texts = append(texts, e.ID+"="+e.Text)
		}
	}
	if strings.Join(texts, ",") != "claude-ai:o1=Hallo,claude-ai:o2#0=Hallo zurück" {
		t.Errorf("events = %v", texts)
	}
}

func TestParseErrors(t *testing.T) {
	dir := t.TempDir()
	notArray := filepath.Join(dir, "conversations.json")
	if err := os.WriteFile(notArray, []byte(`{"uuid":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil).Parse(context.Background(), notArray, 0, func(model.Record) error { return nil }); err == nil || !strings.Contains(err.Error(), "no JSON array") {
		t.Errorf("not an array: %v", err)
	}
	emptyZip := filepath.Join(dir, "empty.zip")
	if err := aiexport.WriteZip(emptyZip, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil).Parse(context.Background(), emptyZip, 0, func(model.Record) error { return nil }); err != nil {
		t.Errorf("empty export: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	zipPath := filepath.Join(dir, "x.zip")
	if err := aiexport.WriteZip(zipPath, fixture()); err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil).Parse(ctx, zipPath, 0, func(model.Record) error { return nil }); err == nil {
		t.Error("cancelled parse did not fail")
	}
}

// TestCheckFormat: the export of the fixture is clean; fields, content
// block types and missing fields the adapter does not know are reported
// with the place (export, conversation, message), never the content.
func TestCheckFormat(t *testing.T) {
	var _ harness.FormatChecker = (*Adapter)(nil)
	dir := t.TempDir()
	clean := filepath.Join(dir, "clean.zip")
	if err := aiexport.WriteZip(clean, fixture()); err != nil {
		t.Fatal(err)
	}
	r, err := New([]string{clean}).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Harness != HarnessName || r.Sources != 1 || r.Lines != 6 || !r.Clean() {
		t.Errorf("clean report = %+v", r)
	}
	drift := filepath.Join(dir, "conversations.json")
	const js = `[{"uuid":"c1","name":"x","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","is_starred":true,
	  "chat_messages":[
	    {"uuid":"m1","text":"geheim","sender":"human","created_at":"2026-01-01T00:00:00Z","attachments":[{"file_name":"a","extracted_content":"geheim","page_count":3}],"files_v2":[]},
	    {"text":"x","sender":"assistant","created_at":"2026-01-01T00:00:01Z","content":[{"type":"hologram","text":"geheim"},{"type":"text","text":"y","flags":null}]}]}]`
	if err := os.WriteFile(drift, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err = New([]string{drift}).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"conversation.is_starred", "message.files_v2", "attachment.page_count", "block.flags"} {
		if r.UnknownFields[k] == nil {
			t.Errorf("unknown field %s not reported: %v", k, r.UnknownFields)
		}
	}
	if f := r.UnknownBlockTypes["content/hologram"]; f == nil || f.Example != drift+":conversation 1 message 2" {
		t.Errorf("unknown block types = %+v", r.UnknownBlockTypes)
	}
	if r.MissingFields["message"]["uuid"] == nil {
		t.Errorf("missing fields = %+v", r.MissingFields)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "geheim") {
		t.Error("the report carries content")
	}
}

// TestProjects: the project of a chat (#501) is the folder the mapping
// names for the chat, its claude.ai project's UUID or name; without a
// folder a chat of a claude.ai project gets the path /claude.ai/<name>
// (no directory; [[project]] can assign it); a chat without project and
// mapping has none. The names come from projects.json of the export or
// the project reference of the chat.
func TestProjects(t *testing.T) {
	chat := func(uuid string, extra map[string]any) map[string]any {
		c := map[string]any{"uuid": uuid, "name": uuid, "created_at": "2026-10-01T10:00:00Z", "updated_at": "2026-10-01T10:00:00Z",
			"chat_messages": []any{map[string]any{"uuid": uuid + "-m", "text": "x", "sender": "human", "created_at": "2026-10-01T10:00:00Z"}}}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	conv := []map[string]any{
		chat("c-mapped", nil),
		chat("c-proj-mapped", map[string]any{"project_uuid": "p-wetter"}),
		chat("c-proj-name", map[string]any{"project_uuid": "p-karten"}),
		chat("c-proj-inline", map[string]any{"project": map[string]any{"uuid": "p-reise", "name": "Reise/2026"}}),
		chat("c-none", nil),
	}
	projects := []map[string]any{{"uuid": "p-wetter", "name": "Wetterwarte"}, {"uuid": "p-karten", "name": "Karten"}}
	dir := t.TempDir()
	write := func(name string, v any) {
		b, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("conversations.json", conv)
	write("projects.json", projects)
	mapping := map[string]string{"c-mapped": "/home/mara/notizen", "Wetterwarte": "/home/mara/src/wetterwarte"}
	a := New([]string{dir}, WithProjectFolders(mapping))
	recs, _ := parse(t, a, filepath.Join(dir, "conversations.json"), 0)
	got := map[string]string{}
	for _, r := range recs {
		got[r.Session.NativeID] = r.Session.Cwd
	}
	want := map[string]string{
		"c-mapped":      "/home/mara/notizen",
		"c-proj-mapped": "/home/mara/src/wetterwarte",
		"c-proj-name":   "/claude.ai/Karten",
		"c-proj-inline": "/claude.ai/Reise-2026",
		"c-none":        "/claude.ai",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: cwd %q, want %q", k, got[k], w)
		}
	}
	if as := a.Assigned(); len(as) != 2 || as["claude-ai:c-mapped"] != "/home/mara/notizen" || as["claude-ai:c-proj-mapped"] != "/home/mara/src/wetterwarte" {
		t.Errorf("assigned = %v", as)
	}
	// The project fields are known to the format check.
	r, err := a.CheckFormat(context.Background())
	if err != nil || !r.Clean() {
		t.Errorf("format = %+v, %v", r.UnknownFields, err)
	}
}

func TestLoadProjectFolders(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "projekte.json")
	if err := os.WriteFile(p, []byte(`{"c-1": "~/src/kompass", "Wetterwarte": "/w/wetterwarte", "c-2": "relativ"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjectFolders(p, "/home/mara"); err == nil || !strings.Contains(err.Error(), `"relativ"`) {
		t.Errorf("relative folder: %v", err)
	}
	if err := os.WriteFile(p, []byte(`{"c-1": "~/src/kompass", "Wetterwarte": "/w/wetterwarte/"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadProjectFolders(p, "/home/mara")
	if err != nil || m["c-1"] != "/home/mara/src/kompass" || m["Wetterwarte"] != "/w/wetterwarte" {
		t.Errorf("mapping = %v, %v", m, err)
	}
	if err := os.WriteFile(p, []byte(`["no object"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjectFolders(p, "/home/mara"); err == nil {
		t.Error("an array is no mapping")
	}
}
