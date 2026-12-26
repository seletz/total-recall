package vibe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/harnesstest"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

const (
	cwd     = "/home/mara/kompass"
	soloID  = "0c0a5500-0000-4000-8000-00000000c001"
	soloSID = "vibe:" + soloID
)

// saveDir is where Vibe keeps the sessions of the home by default. The
// path is resolved, as the adapter lists it.
func saveDir(t testing.TB, home string) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(home, "logs", "session")
}

// soon is a clock shortly after the last entry of every fixture.
func soon() time.Time { return vibestore.Start.Add(2 * time.Minute) }

func adapter(home string, opts ...Option) *Adapter {
	return New([]string{home}, append([]Option{WithClock(soon)}, opts...)...)
}

func solo(t testing.TB, home string, mod func(*vibestore.Session)) *vibestore.Store {
	t.Helper()
	s := vibestore.Session{ID: soloID, Kind: "root", Cwd: cwd, Title: "Kompass"}
	if mod != nil {
		mod(&s)
	}
	return vibestore.New(saveDir(t, home), s)
}

func parse(t testing.TB, a *Adapter, path string, cursor int64) ([]model.Record, int64) {
	t.Helper()
	var recs []model.Record
	end, err := a.Parse(context.Background(), path, cursor, func(r model.Record) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Parse(%s, %d): %v", path, cursor, err)
	}
	return recs, end
}

func events(recs []model.Record) (out []model.Event) {
	for _, r := range recs {
		out = append(out, r.Events...)
	}
	return out
}

func metas(recs []model.Record) (out []model.Meta) {
	for _, r := range recs {
		out = append(out, r.Meta...)
	}
	return out
}

// lines renders events as "kind actor/input tool: text".
func lines(recs []model.Record) (out []string) {
	for _, e := range events(recs) {
		l := string(e.Kind) + " " + string(e.Actor)
		if e.InputKind != "" {
			l += "/" + string(e.InputKind)
		}
		if e.ToolName != "" {
			l += " " + e.ToolName
		}
		out = append(out, strings.TrimSpace(l+": "+strings.TrimSpace(e.Text)))
	}
	return out
}

func equalLines(t testing.TB, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("events:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// merged is the session as the store would merge the records' facts.
func merged(recs []model.Record) (s model.Session) {
	for _, r := range recs {
		x := r.Session
		if s.ID != "" && x.ID != s.ID {
			continue // what a session knows about its subagent
		}
		s.ID, s.Harness, s.NativeID = x.ID, x.Harness, x.NativeID
		for _, f := range []struct {
			to   *string
			from string
		}{{&s.ParentID, x.ParentID}, {&s.Name, x.Name}, {&s.AITitle, x.AITitle}, {&s.Model, x.Model}, {&s.Cwd, x.Cwd}, {&s.ContinuedIn, x.ContinuedIn}} {
			if f.from != "" {
				*f.to = f.from
			}
		}
	}
	return s
}

func TestDemo(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, saveDir(t, home))
	tests := []struct {
		name, id string
		session  model.Session
		events   []string
		meta     []string
	}{
		{"root", vibestore.RootID,
			model.Session{AITitle: "Kompass kalibrieren", Cwd: cwd, Model: "kompass-modell-1"},
			[]string{
				"message human/typed: Kalibriere den Kompass",
				"message agent: Ich lese die Nadel ab.",
				"tool_use agent file_system.bash: cat nadel.txt",
				"tool_result tool: Norden",
				"message agent: Die Nadel zeigt nach Norden.",
				"system automation: Moved to /home/mara/hafen",
				"message human/typed: Lass die Karte prüfen",
				"tool_use agent agents.spawn: Prüfe die Karte",
				"tool_result tool:",
				"message peer: Die Karte stimmt.",
				"message agent: Die Karte stimmt.",
				"system automation: Context compacted",
			}, []string{"reasoning", "session"}},
		{"subagent", vibestore.ChildID,
			model.Session{ParentID: "vibe:" + vibestore.RootID, Cwd: "/home/mara/hafen"},
			[]string{
				"message peer: Prüfe die Karte",
				"tool_use agent file_system.bash: ls karten",
				"tool_result tool: nord.txt",
				"message agent: Die Karte stimmt.",
			}, []string{"session"}},
		// The messages a fork copies are read from their own session; a
		// fork is no subagent.
		{"fork", vibestore.ForkID,
			model.Session{AITitle: "Kompass kalibrieren", Cwd: cwd, Model: "kompass-modell-1"},
			[]string{
				"message human/typed: Und nach Süden?",
				"message agent: Süden liegt gegenüber.",
			}, []string{"session"}},
	}
	a := adapter(home)
	srcs, err := a.Sources()
	if err != nil || len(srcs) != len(tests) {
		t.Fatalf("Sources = %v, %v", srcs, err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(saveDir(t, home), "unified", tt.id)
			if !slices.Contains(srcs, path) {
				t.Errorf("Sources lacks %s", path)
			}
			recs, _ := parse(t, a, path, 0)
			equalLines(t, lines(recs), tt.events)
			want := tt.session
			want.ID, want.Harness, want.NativeID = "vibe:"+tt.id, "vibe", tt.id
			if got := merged(recs); got != want {
				t.Errorf("session = %+v\nwant      %+v", got, want)
			}
			var types []string
			for _, m := range metas(recs) {
				types = append(types, m.Type)
			}
			if !slices.Equal(types, tt.meta) {
				t.Errorf("meta = %v, want %v", types, tt.meta)
			}
			for _, e := range events(recs) {
				if e.TokensIn != 0 || e.TokensOut != 0 {
					t.Errorf("event %s has tokens; Vibe keeps them per session only", e.ID)
				}
			}
		})
	}
}

func TestEventFacts(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.User("Lies die Nadel")
	e := s.Tool("file_system.read_file", map[string]any{"path": "/k/nadel.txt"}, "Norden")
	e["updatedAt"] = e["createdAt"].(int64) + 400
	s.Publish(t)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	evs := events(recs)
	if len(evs) != 3 {
		t.Fatalf("events = %v", lines(recs))
	}
	use, res := evs[1], evs[2]
	id := fmt.Sprintf("%s#%s@%d", soloSID, e["id"], e["createdAt"])
	if use.ID != id || res.ID != id+".result" || use.SessionID != soloSID {
		t.Errorf("IDs = %s, %s (session %s), want %s and .result", use.ID, res.ID, use.SessionID, id)
	}
	if res.TS.Sub(use.TS) != 400*time.Millisecond {
		t.Errorf("result at %v, call at %v", res.TS, use.TS)
	}
	if !json.Valid([]byte(use.Raw)) || !strings.Contains(use.Raw, "/k/nadel.txt") || use.SourcePath != s.Dir() {
		t.Errorf("raw %q, source %s", use.Raw, use.SourcePath)
	}
}

func TestToolInput(t *testing.T) {
	tests := []struct {
		name, tool string
		input      map[string]any
		want       string
	}{
		{"read", "file_system.read_file", map[string]any{"path": "/k/a.go", "limit": 5}, "/k/a.go"},
		{"write", "file_system.write_file", map[string]any{"path": "/k/a.go", "content": "x"}, "/k/a.go"},
		{"edit", "file_system.edit", map[string]any{"file_path": "/k/a.go", "old_string": "a", "new_string": "b"}, "/k/a.go"},
		{"command", "process.start", map[string]any{"command": "go test"}, "go test"},
		{"other", "mcp.karte", map[string]any{"zoom": 3}, `{"zoom":3}`},
		{"cut", "file_system.bash", map[string]any{"command": strings.Repeat("ä", 2000)}, strings.Repeat("ä", 512) + model.TruncMark},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			s := solo(t, home, nil)
			s.Tool(tt.tool, tt.input, "ok")
			s.Publish(t)
			recs, _ := parse(t, adapter(home), s.Dir(), 0)
			if e := events(recs)[0]; e.Text != tt.want || e.ToolName != tt.tool {
				t.Errorf("%s: %q, want %q", e.ToolName, e.Text, tt.want)
			}
		})
	}
}

func TestToolResult(t *testing.T) {
	tests := []struct {
		name  string
		state map[string]any
		want  string
	}{
		{"text", map[string]any{"status": "completed", "outputText": "Norden"}, "Norden"},
		{"content", map[string]any{"status": "completed", "output": map[string]any{"content": []any{map[string]any{"type": "text", "text": "Osten"}}}}, "Osten"},
		{"structured", map[string]any{"status": "completed", "output": map[string]any{"grad": 90}}, `{"grad":90}`},
		{"failed", map[string]any{"status": "failed", "outputText": "halb", "error": map[string]any{"message": "Nadel klemmt"}}, "halb\nNadel klemmt"},
		{"cancelled", map[string]any{"status": "cancelled", "reason": "Interrupted"}, "Interrupted"},
		{"cut", map[string]any{"status": "completed", "outputText": strings.Repeat("x", 50)}, strings.Repeat("x", 20) + model.TruncMark},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			s := solo(t, home, nil)
			s.Tool("mcp.karte", nil, "")["state"] = tt.state
			s.Publish(t)
			recs, _ := parse(t, adapter(home, WithToolResultMaxBytes(20)), s.Dir(), 0)
			evs := events(recs)
			if len(evs) != 2 || evs[1].Kind != model.KindToolResult || evs[1].Text != tt.want {
				t.Errorf("events = %v, want result %q", lines(recs), tt.want)
			}
		})
	}
}

// Only what a person typed counts as human: Vibe also starts turns with
// messages of its own, of other sessions and of agents.
func TestActorOfUserMessages(t *testing.T) {
	display := func(typ string) map[string]any {
		return map[string]any{"version": "1", "host": "cli", "content": []any{map[string]any{"type": typ}}}
	}
	tests := []struct {
		name    string
		session func(*vibestore.Session)
		entry   vibestore.Entry
		want    string
	}{
		{"turn", nil, vibestore.Entry{"source": "turn_start"}, "message human/typed: Peile"},
		{"steer", nil, vibestore.Entry{"source": "turn_steer"}, "message human/typed: Peile"},
		{"with a skill", nil, vibestore.Entry{"source": "turn_start", "userDisplayContent": display("vibe.skill_invocation")}, "message human/typed: Peile"},
		{"harness", nil, vibestore.Entry{"source": "harness"}, "message automation: Peile"},
		{"no source", nil, vibestore.Entry{}, "message automation: Peile"},
		{"scheduled loop", nil, vibestore.Entry{"source": "turn_start", "userDisplayContent": display("vibe.scheduled_loop")}, "message automation: Peile"},
		{"subscription", nil, vibestore.Entry{"source": "turn_start", "userDisplayContent": display("vibe.subscription_event")}, "message automation: Peile"},
		{"reply dropped", nil, vibestore.Entry{"source": "turn_start", "userDisplayContent": display("vibe.session_reply_dropped")}, "message automation: Peile"},
		{"other session", nil, vibestore.Entry{"source": "turn_start", "userDisplayContent": display("vibe.session_message")}, "message peer: Peile"},
		{"subagent", func(s *vibestore.Session) { s.Kind, s.Parent = "subagent", vibestore.RootID }, vibestore.Entry{"source": "turn_start"}, "message peer: Peile"},
		{"subagent steered", func(s *vibestore.Session) { s.Kind, s.Parent = "subagent", vibestore.RootID }, vibestore.Entry{"source": "turn_steer"}, "message peer: Peile"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			s := solo(t, home, tt.session)
			e := vibestore.Entry{"type": "message", "id": "m1", "role": "user", "content": []any{map[string]any{"type": "text", "text": "Peile"}}}
			for k, v := range tt.entry {
				e[k] = v
			}
			s.Add(e)
			s.Publish(t)
			recs, _ := parse(t, adapter(home), s.Dir(), 0)
			equalLines(t, lines(recs), []string{tt.want})
		})
	}
}

// The task another session's agent started a session with is not typed;
// what follows is.
func TestSessionStartedByAnother(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, func(s *vibestore.Session) { s.StartedBy = vibestore.RootID })
	s.Turn("Miss den Wind", "Westwind.")
	s.Publish(t)
	a := adapter(home)
	recs, cur := parse(t, a, s.Dir(), 0)
	equalLines(t, lines(recs), []string{"message peer: Miss den Wind", "message agent: Westwind."})
	if p := merged(recs).ParentID; p != "" {
		t.Errorf("parent = %q: a started session is no subagent", p)
	}
	s.User("Danke")
	s.Publish(t)
	recs, _ = parse(t, a, s.Dir(), cur)
	equalLines(t, lines(recs), []string{"message human/typed: Danke"})
}

func TestShell(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Shell("wetter --heute", "sonnig")
	s.Publish(t)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	equalLines(t, lines(recs), []string{"message human/bash: !wetter --heute", "tool_result tool: sonnig"})
}

func TestTitle(t *testing.T) {
	for _, renamed := range []bool{false, true} {
		home := t.TempDir()
		s := solo(t, home, func(s *vibestore.Session) { s.Renamed = renamed })
		s.User("Peile")
		s.Publish(t)
		recs, _ := parse(t, adapter(home), s.Dir(), 0)
		got := merged(recs)
		if (got.Name == "Kompass") != renamed || (got.AITitle == "Kompass") == renamed {
			t.Errorf("renamed %v: name %q, ai title %q", renamed, got.Name, got.AITitle)
		}
	}
}

func TestImage(t *testing.T) {
	const png = "iVBORw0KGgoAAAANSUhEUg==" // the start of a PNG
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Add(vibestore.Entry{"type": "message", "id": "m1", "role": "user", "source": "turn_start", "content": []any{
		map[string]any{"type": "text", "text": "Was ist das?"},
		map[string]any{"type": "image", "attachment": map[string]any{"alias": "karte.png", "mimeType": "image/avif",
			"source": map[string]any{"kind": "inline", "data": png}}},
	}})
	s.Tool("mcp.karte", nil, "")["state"] = map[string]any{"status": "completed", "output": map[string]any{"content": []any{
		map[string]any{"type": "image", "data": png, "mimeType": "image/png"}}}}
	s.Publish(t)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	equalLines(t, lines(recs), []string{
		"message human/typed: Was ist das?\n[image image/avif 16 B]",
		"tool_use agent mcp.karte:",
		"tool_result tool: [image image/png 16 B]",
	})
	for i, want := range []string{"image/avif", "", "image/png"} {
		e := events(recs)[i]
		if (len(e.Attachments) == 1) != (want != "") || strings.Contains(e.Raw, png) {
			t.Errorf("event %d: %d attachments, want %q; raw %s", i, len(e.Attachments), want, e.Raw)
		}
		for _, x := range e.Attachments {
			if x.MediaType != want || len(x.Data) != 16 {
				t.Errorf("attachment %s, %d bytes", x.MediaType, len(x.Data))
			}
		}
	}
}

// TestPrivateStaysOut: what Vibe keeps next to the conversation is not
// archived: the credentials and settings of its home, the system prompt, the
// model context and the user name (docs/explanation/datenschutz.md).
func TestPrivateStaysOut(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("Peile", "Norden.")
	s.Publish(t)
	const secret = "geheim-42"
	add := func(key string, paths ...string) {
		t.Helper()
		if len(paths) == 0 {
			t.Fatalf("no file for %s", key)
		}
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Fatal(err)
			}
			doc[key] = secret
			if b, err = json.Marshal(doc); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, append(b, '\n'), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	glob := func(name string) []string {
		ps, _ := filepath.Glob(filepath.Join(s.Dir(), "generations", "*", name))
		return ps
	}
	add("system_prompt", glob("runtime-state.json")...)
	add("messages", glob("checkpoint.json")...)
	add("username", filepath.Join(s.Dir(), "meta.json"))
	for name, text := range map[string]string{".env": "MISTRAL_API_KEY=" + secret, "config.toml": "[providers]\napi_key = \"" + secret + "\"\n"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := adapter(home)
	read, opened := a.readFile, map[string]bool{}
	a.readFile = func(p string) ([]byte, error) {
		opened[filepath.Base(p)] = true
		return read(p)
	}
	if _, err := a.Sources(); err != nil {
		t.Fatal(err)
	}
	recs, _ := parse(t, a, s.Dir(), 0)
	b, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) < 3 || strings.Contains(string(b), secret) {
		t.Errorf("%d records, or a private value among them:\n%s", len(recs), b)
	}
	if !opened["config.toml"] || opened[".env"] || opened["checkpoint.json"] {
		t.Errorf("opened %v, want config.toml but neither .env nor checkpoint.json", opened)
	}
}

func TestSessionMeta(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("Peile", "Norden.")
	s.Turn("Nochmal", "Osten.")
	s.Publish(t)
	a := adapter(home)
	recs, cur := parse(t, a, s.Dir(), 0)
	ms := metas(recs)
	if len(ms) != 1 || ms[0].Type != MetaSession || ms[0].SessionID != soloSID {
		t.Fatalf("meta = %+v", ms)
	}
	if strings.Contains(ms[0].Raw, "username") {
		t.Errorf("the user name is kept: %s", ms[0].Raw)
	}
	u, ok := ParseSessionUsage(ms[0].Raw)
	if want := (SessionUsage{InputTokens: 2400, CachedInputTokens: 2000, OutputTokens: 160}); !ok || u != want {
		t.Errorf("usage = %+v, %v, want %+v", u, ok, want)
	}
	// The same state has the same ID, a new sum another one.
	recs, _ = parse(t, a, s.Dir(), cur)
	if again := metas(recs); len(again) != 1 || again[0].ID != ms[0].ID {
		t.Errorf("unchanged state: %+v, want ID %s", again, ms[0].ID)
	}
	s.Turn("Und jetzt?", "Süden.")
	s.Publish(t)
	recs, _ = parse(t, a, s.Dir(), cur)
	if next := metas(recs); len(next) != 1 || next[0].ID == ms[0].ID {
		t.Errorf("changed state: %+v", next)
	}
	if _, ok := ParseSessionUsage(`{"id":"x"}`); ok {
		t.Error("usage read from a line without one")
	}
}

// Notices of hooks carry the start of the hook and stand behind later
// entries; they never move the cursor, and none is lost.
func TestLateNotice(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("Peile", "Norden.")
	s.Publish(t)
	a := adapter(home)
	_, cur := parse(t, a, s.Dir(), 0)
	s.Add(vibestore.Entry{"type": "notice", "id": "n1", "level": "info", "message": "Hook ran", "createdAt": vibestore.Start.UnixMilli()})
	s.Publish(t)
	recs, end := parse(t, a, s.Dir(), cur)
	ms := metas(recs)
	if len(ms) != 2 || ms[0].Type != "notice" || ms[0].ID != soloSID+"#n1" || end != cur {
		t.Errorf("meta = %+v, cursor %d -> %d", ms, cur, end)
	}
}

func TestUnknownEntryIsKept(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.User("Peile")
	s.Add(vibestore.Entry{"type": "hologram", "id": "h1"})
	s.Publish(t)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	if ms := metas(recs); len(ms) != 2 || ms[0].Type != "hologram" || !strings.Contains(ms[0].Raw, "h1") {
		t.Errorf("meta = %+v", ms)
	}
}

// A session of nothing but inherited messages is not archived; what a
// person goes on to write in it is.
func TestImportedSession(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, func(s *vibestore.Session) { s.ImportedFrom = "claude" })
	s.Inherit("Alte Frage", "Alte Antwort")
	s.Publish(t)
	a := adapter(home)
	recs, cur := parse(t, a, s.Dir(), 0)
	if len(recs) != 0 || cur != 0 {
		t.Fatalf("records = %+v, cursor %d", recs, cur)
	}
	if n, err := a.Skipped(); err != nil || n != (Skipped{Imported: 1}) {
		t.Errorf("Skipped = %+v, %v", n, err)
	}
	s.Turn("Neue Frage", "Neue Antwort")
	s.Publish(t)
	recs, _ = parse(t, a, s.Dir(), cur)
	equalLines(t, lines(recs), []string{"message human/typed: Neue Frage", "message agent: Neue Antwort"})
}

func TestGzipChunks(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, func(s *vibestore.Session) { s.Gzip = true })
	s.Turn("Peile", "Norden.")
	s.Publish(t)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	equalLines(t, lines(recs), []string{"message human/typed: Peile", "message agent: Norden."})
}

func TestRewindInPlace(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	for _, q := range []string{"eins", "zwei", "drei"} {
		s.Turn(q, q+"!")
	}
	s.Publish(t)
	a := adapter(home)
	recs, cur := parse(t, a, s.Dir(), 0)
	cut := strings.TrimPrefix(events(recs)[2].ID, soloSID+"#")
	s.Rewind(cut)
	s.Publish(t)
	recs, cur = parse(t, a, s.Dir(), cur)
	equalLines(t, lines(recs), []string{"system automation: Conversation rewound"})
	s.Turn("neu", "neu!")
	s.Publish(t)
	recs, _ = parse(t, a, s.Dir(), cur)
	equalLines(t, lines(recs), []string{"message human/typed: neu", "message agent: neu!"})
}

// An entry a dead Vibe never finished is read as it is once the session
// has been quiet for a while.
func TestStaleUnfinishedEntry(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.User("Peile")
	e := s.Tool("file_system.bash", map[string]any{"command": "peile"}, "")
	e["generationStatus"], e["state"] = "in_progress", map[string]any{"status": "running"}
	s.Publish(t)
	recs, cur := parse(t, adapter(home), s.Dir(), 0)
	equalLines(t, lines(recs), []string{"message human/typed: Peile"})
	late := adapter(home, WithClock(func() time.Time { return vibestore.Start.Add(3 * time.Hour) }))
	recs, _ = parse(t, late, s.Dir(), cur)
	equalLines(t, lines(recs), []string{"tool_use agent file_system.bash: peile"})
}

func TestCursorOfReplacedSession(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("Peile", "Norden.")
	s.Publish(t)
	a := adapter(home)
	_, end := parse(t, a, s.Dir(), 0)
	recs, again := parse(t, a, s.Dir(), end+1_000_000)
	if len(events(recs)) != 2 || again != end {
		t.Errorf("%d events, cursor %d; want 2, %d", len(events(recs)), again, end)
	}
}

// Vibe publishes twice while the session is read, so the generation being
// read and its chunks disappear.
func TestRewrittenWhileRead(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("eins", "eins!")
	s.Publish(t)
	a := adapter(home)
	published := false
	read := a.readFile
	a.readFile = func(p string) ([]byte, error) {
		if filepath.Base(filepath.Dir(p)) == "chunks" && !published {
			published = true
			for _, q := range []string{"zwei", "drei"} {
				s.Turn(q, q+"!")
				s.Publish(t)
			}
		}
		return read(p)
	}
	recs, _ := parse(t, a, s.Dir(), 0)
	if !published || len(events(recs)) != 6 {
		t.Errorf("published %v, events = %v", published, lines(recs))
	}
}

func TestBrokenStore(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.Turn("eins", "eins!")
	s.Publish(t)
	if err := os.RemoveAll(filepath.Join(s.Dir(), "chunks")); err != nil {
		t.Fatal(err)
	}
	a := adapter(home)
	_, err := a.Parse(context.Background(), s.Dir(), 7, func(model.Record) error { return nil })
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing chunks: %v; want an error that is not \"no transcript yet\"", err)
	}
	// A session Vibe has only just announced has no store yet.
	_, err = a.Parse(context.Background(), filepath.Join(filepath.Dir(s.Dir()), "neu"), 0, func(model.Record) error { return nil })
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no session: %v", err)
	}
}

// A store format the adapter cannot read is left for a later version.
func TestNewerStoreFormat(t *testing.T) {
	for _, change := range []map[string]any{
		{"store_format_minor": 13, "layout": "log"},
		{"store_format_minor": 13},
		{"store_format_minor": 12, "layout": "tree"},
		{"store_format": "mistral.vibe.unified-session-store/v2"},
	} {
		home := t.TempDir()
		s := solo(t, home, nil)
		s.Turn("eins", "eins!")
		s.Publish(t)
		p := filepath.Join(s.Dir(), "CURRENT")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var cur map[string]any
		if err := json.Unmarshal(b, &cur); err != nil {
			t.Fatal(err)
		}
		for k, v := range change {
			cur[k] = v
		}
		if b, err = json.Marshal(cur); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		a := adapter(home)
		if recs, end := parse(t, a, s.Dir(), 5); len(recs) != 0 || end != 5 {
			t.Errorf("%v: %d records, cursor %d", change, len(recs), end)
		}
		if n, err := a.Skipped(); err != nil || n != (Skipped{NewerFormat: 1}) {
			t.Errorf("%v: Skipped = %+v, %v", change, n, err)
		}
	}
}

func TestSources(t *testing.T) {
	write := func(t *testing.T, path, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session := func(t *testing.T, dir, id string) {
		t.Helper()
		s := vibestore.New(dir, vibestore.Session{ID: id, Kind: "root", Cwd: cwd})
		s.User("Peile")
		s.Publish(t)
	}
	tests := []struct {
		name    string
		setup   func(t *testing.T, root string) (homes []string)
		want    []string // session IDs
		skipped Skipped
	}{
		{"no home", func(_ *testing.T, root string) []string { return []string{filepath.Join(root, "nope")} }, nil, Skipped{}},
		{"several homes", func(t *testing.T, root string) []string {
			session(t, filepath.Join(root, "a", "logs", "session"), "sess-a")
			session(t, filepath.Join(root, "b", "logs", "session"), "sess-b")
			return []string{filepath.Join(root, "b"), filepath.Join(root, "a")}
		}, []string{"sess-a", "sess-b"}, Skipped{}},
		{"save_dir, and what was there before", func(t *testing.T, root string) []string {
			write(t, filepath.Join(root, "a", "config.toml"), "active_model = \"x\"\n[session_logging]\nsave_dir = \""+filepath.ToSlash(filepath.Join(root, "else"))+"\"\n")
			session(t, filepath.Join(root, "else"), "sess-new")
			session(t, filepath.Join(root, "a", "logs", "session"), "sess-old")
			return []string{filepath.Join(root, "a")}
		}, []string{"sess-new", "sess-old"}, Skipped{}},
		{"save_dir in config.d", func(t *testing.T, root string) []string {
			write(t, filepath.Join(root, "a", "config.d", "10-log.toml"), "[session_logging]\nsave_dir = \""+filepath.ToSlash(filepath.Join(root, "else"))+"\"\n")
			session(t, filepath.Join(root, "else"), "sess-new")
			return []string{filepath.Join(root, "a")}
		}, []string{"sess-new"}, Skipped{}},
		{"broken config", func(t *testing.T, root string) []string {
			write(t, filepath.Join(root, "a", "config.toml"), "[[[")
			session(t, filepath.Join(root, "a", "logs", "session"), "sess-a")
			return []string{filepath.Join(root, "a")}
		}, []string{"sess-a"}, Skipped{}},
		{"home twice through a link", func(t *testing.T, root string) []string {
			session(t, filepath.Join(root, "a", "logs", "session"), "sess-a")
			if err := os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "link")); err != nil {
				t.Skip(err)
			}
			return []string{filepath.Join(root, "a"), filepath.Join(root, "link")}
		}, []string{"sess-a"}, Skipped{}},
		{"old format and leftovers", func(t *testing.T, root string) []string {
			dir := filepath.Join(root, "a", "logs", "session")
			write(t, filepath.Join(dir, "session_20260101_090000_abcd1234", "messages.jsonl"), "{}\n")
			write(t, filepath.Join(dir, "plugins", "p", "x.json"), "{}")
			write(t, filepath.Join(dir, "unified", "s-empty", "meta.json"), "{}")
			session(t, dir, "sess-a")
			return []string{filepath.Join(root, "a")}
		}, []string{"sess-a"}, Skipped{OldFormat: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := New(tt.setup(t, t.TempDir()))
			srcs, err := a.Sources()
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, s := range srcs {
				ids = append(ids, filepath.Base(s))
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tt.want) {
				t.Errorf("sources = %v, want %v", ids, tt.want)
			}
			if n, err := a.Skipped(); err != nil || n != tt.skipped {
				t.Errorf("Skipped = %+v, %v, want %+v", n, err, tt.skipped)
			}
		})
	}
}

// ingest finds the adapter of a session directory a hook or a user names,
// also through a link and before Vibe has written it.
func TestSource(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "a")
	s := vibestore.New(filepath.Join(home, "logs", "session"), vibestore.Session{ID: soloID, Kind: "root", Cwd: cwd})
	s.User("Peile")
	s.Publish(t)
	link := filepath.Join(root, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skip(err)
	}
	a := New([]string{link})
	real := filepath.Join(saveDir(t, home), "unified")
	tests := []struct {
		name, path, want string
		ok               bool
	}{
		{"listed", filepath.Join(real, soloID), filepath.Join(real, soloID), true},
		{"through the link", filepath.Join(link, "logs", "session", "unified", soloID), filepath.Join(real, soloID), true},
		{"not written yet", filepath.Join(link, "logs", "session", "unified", "neu"), filepath.Join(real, "neu"), true},
		{"other file", filepath.Join(root, "unified", "x.jsonl"), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := a.Source(tt.path); got != tt.want || ok != tt.ok {
				t.Errorf("Source = %q, %v, want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
	if got, ok := New(nil).Source(filepath.Join(real, soloID)); !ok || got != filepath.Join(real, soloID) {
		t.Errorf("a session outside the homes: %q, %v", got, ok)
	}
}

// The source is only read: no file is added, removed or changed.
func TestReadOnly(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, saveDir(t, home))
	snapshot := func() map[string]string {
		m := map[string]string{}
		err := filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				m[p] = ""
				return err
			}
			b, err := os.ReadFile(p)
			m[p] = string(b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	before := snapshot()
	a := adapter(home)
	srcs, _ := a.Sources()
	for _, s := range srcs {
		parse(t, a, s, 0)
	}
	after := snapshot()
	if len(before) != len(after) {
		t.Errorf("%d files before, %d after", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed", p)
		}
	}
}

func TestConformance(t *testing.T) {
	for name, log := range map[string]bool{"generations": false, "log": true} {
		t.Run(name, func(t *testing.T) { conformance(t, log) })
	}
}

// conformance runs the contract of a cursor source over sessions of one
// layout. In a log a turn goes on as journal records without a checkpoint.
func conformance(t *testing.T, log bool) {
	stores := map[string]*vibestore.Store{}
	open := map[string]vibestore.Entry{}
	write := func(t testing.TB, s *vibestore.Store) {
		if log {
			s.Append(t)
		} else {
			s.Publish(t)
		}
	}
	harnesstest.RunCursor(t, func(dir string) harness.Adapter { return adapter(dir) }, harnesstest.CursorFixture{
		Build: func(t testing.TB, dir string) {
			vibestore.Demo(t, saveDir(t, dir))
			s := solo(t, dir, func(x *vibestore.Session) { x.Log = log })
			s.Turn("Lies die Karte", "Gelesen.")
			s.Publish(t)
			stores[dir] = s
		},
		Grow: func(t testing.TB, dir string) {
			s := stores[dir]
			s.User("Und das Wetter?")
			e := s.Tool("file_system.bash", map[string]any{"command": "wetterwarte"}, "")
			e["generationStatus"], e["state"] = "in_progress", map[string]any{"status": "running"}
			open[dir] = e
			s.Shell("date", "heute")
			write(t, s)
		},
		Finish: func(t testing.TB, dir string) {
			e := open[dir]
			e["generationStatus"], e["state"] = "completed", map[string]any{"status": "completed", "outputText": "sonnig"}
			e["updatedAt"] = e["updatedAt"].(int64) + 5000
			write(t, stores[dir])
		},
	})
}

// Entries created in the same millisecond do not push the cursor past the
// time of the last one, and a run stopped between them loses none.
func TestSameMillisecond(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	ms := vibestore.Start.Add(time.Minute).UnixMilli()
	for _, id := range []string{"m1", "m2", "m3"} {
		s.Add(vibestore.Entry{"type": "message", "id": id, "role": "user", "source": "turn_start", "createdAt": ms, "updatedAt": ms,
			"content": []any{map[string]any{"type": "text", "text": id}}})
	}
	s.Publish(t)
	a := adapter(home)
	recs, cur := parse(t, a, s.Dir(), 0)
	if len(events(recs)) != 3 || cur != ms+1 {
		t.Fatalf("%d events, cursor %d, want 3, %d", len(events(recs)), cur, ms+1)
	}
	for _, e := range events(recs) {
		again, _ := parse(t, a, s.Dir(), e.SourceOffset)
		if !slices.ContainsFunc(events(again), func(x model.Event) bool { return x.ID == e.ID }) {
			t.Errorf("reading from the offset of %s lacks it", e.ID)
		}
	}
	if recs, end := parse(t, a, s.Dir(), cur); len(events(recs)) != 0 || end != cur {
		t.Errorf("second run: %d events, cursor %d -> %d", len(events(recs)), cur, end)
	}
}

// TestSubagentSources: a hook names the main session only; its subagents,
// also those of a subagent, are found through the history.
func TestSubagentSources(t *testing.T) {
	const (
		child      = "child-aaaaaaaaaaaaaaaaaaaaaaaa"
		grandchild = "child-bbbbbbbbbbbbbbbbbbbbbbbb"
		unwritten  = "child-cccccccccccccccccccccccc"
		foreign    = "child-dddddddddddddddddddddddd"
	)
	home := t.TempDir()
	dir := saveDir(t, home)
	root := vibestore.New(dir, vibestore.Session{ID: vibestore.RootID, Kind: "root", Cwd: cwd})
	root.User("Los")
	root.Spawn(child, "karte", "Prüfe die Karte", "ok")
	root.Spawn(unwritten, "neu", "Fang an", "ok")
	root.Spawn("../"+foreign, "weg", "Nicht folgen", "ok")
	root.Publish(t)
	mid := vibestore.New(dir, vibestore.Session{ID: child, Kind: "subagent", Parent: vibestore.RootID, Cwd: cwd})
	mid.User("Prüfe die Karte")
	mid.Spawn(grandchild, "detail", "Prüfe ein Detail", "ok")
	mid.Spawn(child, "selbst", "Kreis", "ok") // a cycle ends
	mid.Publish(t)
	for _, id := range []string{grandchild, foreign} {
		s := vibestore.New(dir, vibestore.Session{ID: id, Kind: "subagent", Parent: child, Cwd: cwd})
		s.Turn("Prüfe", "ok")
		s.Publish(t)
	}
	at := func(id string) string { return filepath.Join(filepath.Dir(root.Dir()), id) }
	tests := []struct {
		name, path string
		want       []string
	}{
		{"root", at(vibestore.RootID), []string{at(child), at(grandchild)}},
		{"subagent", at(child), []string{at(grandchild)}},
		{"without subagents", at(grandchild), nil},
		{"not written yet", at("e0000000-0000-4000-8000-00000000000e"), nil},
		{"of another harness", filepath.Join(home, "x.jsonl"), nil},
	}
	a := adapter(home)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := a.SubagentSources(context.Background(), tt.path)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("SubagentSources = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}
