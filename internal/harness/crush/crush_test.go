package crush

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
	"github.com/seletz/total-recall/internal/harness/harnesstest"
	"github.com/seletz/total-recall/internal/model"
)

// t0 is the start of the synthetic sessions (2026-11-02 09:00 UTC).
const t0 = int64(1793610000)

// clock is far after the fixtures: nothing is "still streaming" by age
// unless a test sets its own clock.
func clock() time.Time { return time.Unix(t0+1000, 0) }

// layout is a fixture tree: dir/data/projects.json and one project
// dir/<name>/.crush/crush.db per project.
type layout struct {
	dir string
}

func (l layout) data() string            { return filepath.Join(l.dir, "data") }
func (l layout) project(n string) string { return filepath.Join(l.dir, n) }
func (l layout) db(n string) string      { return filepath.Join(l.dir, n, ".crush", DBName) }
func (l layout) adapter(opts ...Option) *Adapter {
	return New(l.data(), append([]Option{WithClock(clock)}, opts...)...)
}

func mustDB(t testing.TB, path string) *crushdb.DB {
	t.Helper()
	db, err := crushdb.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func reopen(t testing.TB, path string) *crushdb.DB {
	t.Helper()
	db, err := crushdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func add(t testing.TB, db *crushdb.DB, m crushdb.Message) {
	t.Helper()
	if _, err := db.AddMessage(m); err != nil {
		t.Fatal(err)
	}
}

func writeProjects(t testing.TB, l layout, names ...string) {
	t.Helper()
	var ps []crushdb.Project
	for _, n := range names {
		ps = append(ps, crushdb.Project{Path: l.project(n), DataDir: filepath.Join(l.project(n), ".crush"),
			LastAccessed: time.Unix(t0, 0).UTC()})
	}
	must(t, crushdb.WriteProjects(l.data(), ps))
}

// buildFixture writes two projects: kompass with a session of a user
// prompt, a tool call, its result and an answer, plus a subagent task;
// wetterwarte with one exchange.
func buildFixture(t testing.TB, dir string) {
	l := layout{dir}
	writeProjects(t, l, "kompass", "wetterwarte")
	db := mustDB(t, l.db("kompass"))
	must(t, db.AddSession(crushdb.Session{ID: "s1", Title: "Kartenkacheln cachen", CreatedAt: t0, PromptTokens: 1200, CompletionTokens: 300}))
	add(t, db, crushdb.Message{ID: "m1", SessionID: "s1", Role: "user", CreatedAt: t0,
		Parts: []crushdb.Part{crushdb.Text("Cache die Kartenkacheln lokal"), crushdb.Finish("stop", t0)}})
	add(t, db, crushdb.Message{ID: "m2", SessionID: "s1", Role: "assistant", Model: "glm-5", Provider: "zai", CreatedAt: t0 + 2, FinishedAt: t0 + 5,
		Parts: []crushdb.Part{crushdb.Reasoning("erst lesen"), crushdb.Text("Ich sehe mir den Loader an."),
			crushdb.ToolCall("c1", "view", `{"file_path":"tiles/loader.go"}`), crushdb.Finish("tool_use", t0+5)}})
	add(t, db, crushdb.Message{ID: "m3", SessionID: "s1", Role: "tool", CreatedAt: t0 + 6,
		Parts: []crushdb.Part{crushdb.ToolResult("c1", "view", "package tiles"), crushdb.Finish("stop", t0+6)}})
	add(t, db, crushdb.Message{ID: "m4", SessionID: "s1", Role: "assistant", Model: "glm-5", Provider: "zai", CreatedAt: t0 + 8, FinishedAt: t0 + 9,
		Parts: []crushdb.Part{crushdb.Text("Erledigt: Kacheln liegen jetzt unter ~/.cache."), crushdb.Finish("end_turn", t0+9)}})
	must(t, db.AddSession(crushdb.Session{ID: "c9", ParentID: "s1", Title: "Tests suchen", CreatedAt: t0 + 10}))
	add(t, db, crushdb.Message{ID: "m5", SessionID: "c9", Role: "user", CreatedAt: t0 + 10,
		Parts: []crushdb.Part{crushdb.Text("Finde die Tests des Loaders"), crushdb.Finish("stop", t0+10)}})

	db2 := mustDB(t, l.db("wetterwarte"))
	must(t, db2.AddSession(crushdb.Session{ID: "w1", Title: "Sensoren", CreatedAt: t0 + 100}))
	add(t, db2, crushdb.Message{ID: "w1a", SessionID: "w1", Role: "user", CreatedAt: t0 + 100,
		Parts: []crushdb.Part{crushdb.Text("Welche Sensoren melden Regen?"), crushdb.Finish("stop", t0+100)}})
	add(t, db2, crushdb.Message{ID: "w1b", SessionID: "w1", Role: "assistant", Model: "glm-5", CreatedAt: t0 + 101, FinishedAt: t0 + 102,
		Parts: []crushdb.Part{crushdb.Text("Drei: Dach, Garten, Mast."), crushdb.Finish("end_turn", t0+102)}})
}

var fixture = harnesstest.CursorFixture{
	Build: buildFixture,
	Grow: func(t testing.TB, dir string) {
		db := reopen(t, layout{dir}.db("kompass"))
		add(t, db, crushdb.Message{ID: "m6", SessionID: "s1", Role: "user", CreatedAt: t0 + 20,
			Parts: []crushdb.Part{crushdb.Text("Und die Tests?"), crushdb.Finish("stop", t0+20)}})
		// Streaming: no finish part yet, recently updated.
		add(t, db, crushdb.Message{ID: "m7", SessionID: "s1", Role: "assistant", Model: "glm-5", CreatedAt: t0 + 21, UpdatedAt: t0 + 990,
			Parts: []crushdb.Part{crushdb.Text("Ich schreibe ger")}})
		add(t, db, crushdb.Message{ID: "m8", SessionID: "s1", Role: "tool", CreatedAt: t0 + 22,
			Parts: []crushdb.Part{crushdb.ToolResult("c2", "bash", "ok"), crushdb.Finish("stop", t0+22)}})
	},
	Finish: func(t testing.TB, dir string) {
		db := reopen(t, layout{dir}.db("kompass"))
		must(t, db.UpdateMessage("m7", []crushdb.Part{crushdb.Text("Ich schreibe gerade die Tests."), crushdb.Finish("end_turn", t0+23)}, t0+23, t0+23))
	},
}

func TestConformance(t *testing.T) {
	harnesstest.RunCursor(t, func(dir string) harness.Adapter { return layout{dir}.adapter() }, fixture)
}

func parseAll(t testing.TB, a *Adapter, p string, off int64) ([]model.Record, int64) {
	t.Helper()
	var recs []model.Record
	end, err := a.Parse(context.Background(), p, off, func(r model.Record) error { recs = append(recs, r); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return recs, end
}

func events(recs []model.Record) map[string]model.Event {
	out := map[string]model.Event{}
	for _, r := range recs {
		for _, e := range r.Events {
			out[e.ID] = e
		}
	}
	return out
}

func TestMapping(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	recs, end := parseAll(t, l.adapter(), l.db("kompass"), 0)
	if m, _ := unpackCursor(end); m != 6 {
		t.Errorf("cursor = %d, want message 6 (after rowid 5)", m)
	}
	evs := events(recs)
	tests := []struct {
		id                 string
		kind               model.Kind
		role               string
		actor              model.Actor
		input              model.InputKind
		tool, text, model_ string
	}{
		{"crush:m1#0", model.KindMessage, "user", model.ActorHuman, model.InputTyped, "", "Cache die Kartenkacheln lokal", ""},
		{"crush:m2#1", model.KindMessage, "assistant", model.ActorAgent, "", "", "Ich sehe mir den Loader an.", "glm-5"},
		{"crush:m2#2", model.KindToolUse, "assistant", model.ActorAgent, "", "view", `{"file_path":"tiles/loader.go"}`, "glm-5"},
		{"crush:m3#0", model.KindToolResult, "tool", model.ActorTool, "", "", "package tiles", ""}, // tool_name only on tool calls
		{"crush:m4#0", model.KindMessage, "assistant", model.ActorAgent, "", "", "Erledigt: Kacheln liegen jetzt unter ~/.cache.", "glm-5"},
		{"crush:m5#0", model.KindMessage, "user", model.ActorPeer, "", "", "Finde die Tests des Loaders", ""},
	}
	if len(evs) != len(tests) {
		t.Errorf("%d events, want %d: %v", len(evs), len(tests), evs)
	}
	for _, tt := range tests {
		e, ok := evs[tt.id]
		if !ok {
			t.Errorf("no event %s", tt.id)
			continue
		}
		if e.Kind != tt.kind || e.Role != tt.role || e.Actor != tt.actor || e.InputKind != tt.input ||
			e.ToolName != tt.tool || e.Text != tt.text || e.Model != tt.model_ {
			t.Errorf("%s = %+v", tt.id, e)
		}
		if e.Raw == "" || !strings.Contains(e.Raw, `"parts":[`) {
			t.Errorf("%s: raw lacks the embedded parts: %s", tt.id, e.Raw)
		}
	}
	if e := evs["crush:m1#0"]; e.SessionID != "crush:s1" || !e.TS.Equal(time.Unix(t0, 0)) || e.SourceOffset != packCursor(1, 0) {
		t.Errorf("m1: session %s ts %v offset %d", e.SessionID, e.TS, e.SourceOffset)
	}
	// An assistant message counts when it finished, not when it started.
	if e := evs["crush:m4#0"]; !e.TS.Equal(time.Unix(t0+9, 0)) {
		t.Errorf("m4 ts = %v, want finished_at", e.TS)
	}
	var s1, c9 model.Session
	metas := 0
	for _, r := range recs {
		switch r.Session.ID {
		case "crush:s1":
			s1 = r.Session
		case "crush:c9":
			c9 = r.Session
		}
		for _, m := range r.Meta {
			metas++
			if m.Type != "session" || !strings.Contains(m.Raw, `"prompt_tokens"`) {
				t.Errorf("meta %+v", m)
			}
		}
	}
	if s1.AITitle != "Kartenkacheln cachen" || s1.Cwd != l.project("kompass") || s1.Harness != "crush" || s1.NativeID != "s1" {
		t.Errorf("session s1 = %+v", s1)
	}
	if c9.ParentID != "crush:s1" {
		t.Errorf("child session parent = %q", c9.ParentID)
	}
	if metas != 2 {
		t.Errorf("%d session meta records, want 2 (one per session)", metas)
	}
}

func TestParts(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nsynthetic")
	tests := []struct {
		name  string
		role  string
		sid   string
		parts []crushdb.Part
		want  model.Event // compared: Kind, Role, Actor, InputKind, Text
		atts  int
	}{
		{"shell command", "user", "s1", []crushdb.Part{crushdb.Shell("go test ./...", "ok", 0)},
			model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, InputKind: model.InputBash, Text: "!go test ./...\nok"}, 0},
		{"subagent report", "user", "s1", []crushdb.Part{crushdb.Report("tests", "alle grün")},
			model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorAutomation, Text: "[subagent report \"tests\"]\nalle grün"}, 0},
		{"hidden continuation", "user", "s1", []crushdb.Part{{Type: "text", Data: crushdb.TextData{Text: "Mach weiter", Hidden: true}}},
			model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorAutomation, Text: "Mach weiter"}, 0},
		{"title session", "user", "title-s1", []crushdb.Part{crushdb.Text("Erzeuge einen Titel")},
			model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorAutomation, Text: "Erzeuge einen Titel"}, 0},
		{"image", "user", "s1", []crushdb.Part{crushdb.Binary("/tmp/karte.png", "image/png", png)},
			model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, InputKind: model.InputTyped, Text: "[image image/png 17 B]"}, 1},
		{"tool result with image", "tool", "s1", []crushdb.Part{{Type: "tool_result", Data: crushdb.ToolResultData{ToolCallID: "c", Name: "view", Content: "Bild", Data: "iVBORw0KGgo=", MIMEType: "image/png"}}},
			model.Event{Kind: model.KindToolResult, Role: "tool", Actor: model.ActorTool, Text: "Bild\n[file image/png 8 B]"}, 1},
		{"error finish", "assistant", "s1", []crushdb.Part{{Type: "finish", Data: crushdb.FinishData{Reason: "error", Time: t0, Message: "rate limited"}}},
			model.Event{Kind: model.KindSystem, Role: "system", Actor: model.ActorAutomation, Text: "error: rate limited"}, 0},
		{"summary", "assistant", "s1", []crushdb.Part{crushdb.Text("Bisher: Loader gebaut."), crushdb.Finish("end_turn", t0)},
			model.Event{Kind: model.KindMessage, Role: "assistant", Actor: model.ActorAutomation, Text: "Bisher: Loader gebaut."}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := layout{t.TempDir()}
			writeProjects(t, l, "kompass")
			db := mustDB(t, l.db("kompass"))
			must(t, db.AddSession(crushdb.Session{ID: "s1", Title: "x", CreatedAt: t0}))
			if tt.sid != "s1" {
				must(t, db.AddSession(crushdb.Session{ID: tt.sid, ParentID: "s1", Title: "Generate a title", CreatedAt: t0}))
			}
			add(t, db, crushdb.Message{ID: "m", SessionID: tt.sid, Role: tt.role, Parts: tt.parts, CreatedAt: t0, FinishedAt: t0,
				IsSummary: tt.name == "summary"})
			recs, _ := parseAll(t, l.adapter(), l.db("kompass"), 0)
			var got []model.Event
			for _, r := range recs {
				got = append(got, r.Events...)
			}
			if len(got) != 1 {
				t.Fatalf("%d events: %+v", len(got), got)
			}
			e := got[0]
			if e.Kind != tt.want.Kind || e.Role != tt.want.Role || e.Actor != tt.want.Actor || e.InputKind != tt.want.InputKind || e.Text != tt.want.Text {
				t.Errorf("event = %+v, want %+v", e, tt.want)
			}
			if len(e.Attachments) != tt.atts {
				t.Errorf("%d attachments, want %d", len(e.Attachments), tt.atts)
			}
			if tt.atts > 0 && !strings.Contains(e.Raw, blobref.Prefix) {
				t.Errorf("raw keeps the data instead of a reference: %s", e.Raw)
			}
		})
	}
}

func TestToolResultIsCut(t *testing.T) {
	l := layout{t.TempDir()}
	writeProjects(t, l, "kompass")
	db := mustDB(t, l.db("kompass"))
	must(t, db.AddSession(crushdb.Session{ID: "s1", Title: "x", CreatedAt: t0}))
	add(t, db, crushdb.Message{ID: "m", SessionID: "s1", Role: "tool", CreatedAt: t0,
		Parts: []crushdb.Part{crushdb.ToolResult("c", "bash", strings.Repeat("ä", 100))}})
	recs, _ := parseAll(t, l.adapter(WithToolResultMaxBytes(51)), l.db("kompass"), 0)
	e := recs[0].Events[0]
	if want := strings.Repeat("ä", 25) + model.TruncMark; e.Text != want {
		t.Errorf("text = %q, want %q", e.Text, want)
	}
}

func TestUnfinished(t *testing.T) {
	tests := []struct {
		name    string
		updated int64 // updated_at of the streaming message
		want    int64 // cursor
		events  int
	}{
		{"recent update waits", t0 + 990, 2, 1},
		{"stale message is read", t0 - 7200, 4, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := layout{t.TempDir()}
			writeProjects(t, l, "kompass")
			db := mustDB(t, l.db("kompass"))
			must(t, db.AddSession(crushdb.Session{ID: "s1", Title: "x", CreatedAt: t0}))
			add(t, db, crushdb.Message{ID: "m1", SessionID: "s1", Role: "user", CreatedAt: t0, Parts: []crushdb.Part{crushdb.Text("los")}})
			add(t, db, crushdb.Message{ID: "m2", SessionID: "s1", Role: "assistant", CreatedAt: t0 - 7300, UpdatedAt: tt.updated,
				Parts: []crushdb.Part{crushdb.Text("halb")}})
			add(t, db, crushdb.Message{ID: "m3", SessionID: "s1", Role: "tool", CreatedAt: t0, Parts: []crushdb.Part{crushdb.ToolResult("c", "bash", "ok")}})
			recs, end := parseAll(t, l.adapter(), l.db("kompass"), 0)
			if m, _ := unpackCursor(end); m != tt.want || len(events(recs)) != tt.events {
				t.Errorf("cursor %d, %d events; want %d, %d", m, len(events(recs)), tt.want, tt.events)
			}
		})
	}
}

func TestCursorBeyondDatabaseRestarts(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	recs, end := parseAll(t, l.adapter(), l.db("kompass"), 999)
	if m, _ := unpackCursor(end); len(events(recs)) != 6 || m != 6 {
		t.Errorf("from a cursor beyond the database: %d events, cursor %d; want 6, 6", len(events(recs)), m)
	}
}

func TestSourcesAndOwnership(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	a := l.adapter()
	src, err := a.Sources()
	must(t, err)
	if len(src) != 2 || src[0] != l.db("kompass") || src[1] != l.db("wetterwarte") {
		t.Errorf("Sources = %v", src)
	}
	// A project without a database and a missing projects.json are no error.
	writeProjects(t, l, "kompass", "fahrtenbuch")
	if src, _ := a.Sources(); len(src) != 1 {
		t.Errorf("Sources with a project without database = %v", src)
	}
	if src, err := New(filepath.Join(l.dir, "nowhere")).Sources(); err != nil || len(src) != 0 {
		t.Errorf("Sources without projects.json = %v, %v", src, err)
	}
	if !a.Owns(l.db("kompass")) || a.Owns("/x/s.jsonl") {
		t.Error("Owns")
	}
}

func TestHookSources(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	must(t, os.MkdirAll(filepath.Join(l.project("wetterwarte"), "sensor", "regen"), 0o755))
	tests := []struct{ cwd, want string }{
		{l.project("kompass"), l.db("kompass")},
		{filepath.Join(l.project("wetterwarte"), "sensor", "regen"), l.db("wetterwarte")},
		{l.dir, ""},
		{"", ""},
	}
	for _, tt := range tests {
		got := l.adapter().HookSources(tt.cwd)
		if (tt.want == "" && len(got) != 0) || (tt.want != "" && (len(got) != 1 || got[0] != tt.want)) {
			t.Errorf("HookSources(%q) = %v, want %q", tt.cwd, got, tt.want)
		}
	}
}

func TestDefaultDataDir(t *testing.T) {
	tests := []struct{ global, xdg, want string }{
		{"/g", "/x", "/g"},
		{"", "/x", "/x/crush"},
	}
	for _, tt := range tests {
		t.Setenv("CRUSH_GLOBAL_DATA", tt.global)
		t.Setenv("XDG_DATA_HOME", tt.xdg)
		if got, _ := DefaultDataDir(); got != tt.want {
			t.Errorf("DefaultDataDir = %q, want %q", got, tt.want)
		}
	}
}

// TestCrushV0104Schema reads a database in the schema of Crush v0.104.0
// (cb76d94, last migration 20261109000000), the oldest version checked.
func TestCrushV0104Schema(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	db := reopen(t, l.db("kompass"))
	must(t, db.Exec(`ALTER TABLE messages DROP COLUMN prism_model_effort_id`))
	must(t, db.Exec(`ALTER TABLE messages DROP COLUMN prism_model_effort_name`))
	recs, end := parseAll(t, l.adapter(), l.db("kompass"), 0)
	if m, _ := unpackCursor(end); len(events(recs)) != 6 || m != 6 {
		t.Errorf("%d events, cursor %d; want 6, 6", len(events(recs)), m)
	}
}
