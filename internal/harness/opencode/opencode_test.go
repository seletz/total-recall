package opencode

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// collect parses path from cursor and returns the records and the new cursor.
func collect(t testing.TB, a *Adapter, path string, cursor int64) ([]model.Record, int64) {
	t.Helper()
	var recs []model.Record
	end, err := a.Parse(context.Background(), path, cursor, func(r model.Record) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return recs, end
}

func events(recs []model.Record) []model.Event {
	var out []model.Event
	for _, r := range recs {
		out = append(out, r.Events...)
	}
	return out
}

func metas(recs []model.Record) []model.Meta {
	var out []model.Meta
	for _, r := range recs {
		out = append(out, r.Meta...)
	}
	return out
}

// ev is the comparable part of an event.
type ev struct {
	ID, Session string
	Kind        model.Kind
	Role        string
	Actor       model.Actor
	Input       model.InputKind
	Text, Tool  string
}

func evs(es []model.Event) []ev {
	out := make([]ev, 0, len(es))
	for _, e := range es {
		out = append(out, ev{e.ID, e.SessionID, e.Kind, e.Role, e.Actor, e.InputKind, e.Text, e.ToolName})
	}
	return out
}

func diffEvs(t *testing.T, got, want []ev) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d events, want %d:\n got %+v\nwant %+v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestParseMessages(t *testing.T) {
	const s = "opencode:ses_a"
	tests := []struct {
		name  string
		setup func(f *fixture)
		want  []ev
		metas []string // meta types in order
	}{
		{
			name: "user message",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_u1", "user", 1, t0+10, 0, userData(t0+10, "Zeig mir die Wanderkarte"))
			},
			want: []ev{{"opencode:msg_u1", s, model.KindMessage, model.RoleUser, model.ActorHuman, model.InputTyped, "Zeig mir die Wanderkarte", ""}},
		},
		{
			name: "assistant with part rows",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_a1", "assistant", 2, t0+20, t0+90, assistantData(t0+20, t0+90, nil))
				f.part("ses_a", "msg_a1", 0, "reasoning", "", t0+21, 0, map[string]any{"type": "reasoning", "text": "erst lesen"})
				f.part("ses_a", "msg_a1", 1, "text", "", t0+22, 0, map[string]any{"type": "text", "text": "Ich lese die Karte."})
				f.part("ses_a", "msg_a1", 2, "tool", "call_1", t0+23, t0+60, map[string]any{
					"type": "tool", "id": "call_1", "name": "read",
					"state": map[string]any{"status": "completed", "input": map[string]any{"path": "karte.md"},
						"content": []any{map[string]any{"type": "text", "text": "# Karte"}}},
					"time": map[string]any{"created": t0 + 23, "completed": t0 + 60},
				})
			},
			want: []ev{
				{"opencode:msg_a1#1", s, model.KindMessage, model.RoleAssistant, model.ActorAgent, "", "Ich lese die Karte.", ""},
				{"opencode:msg_a1#2", s, model.KindToolUse, model.RoleAssistant, model.ActorAgent, "", "karte.md", "read"},
				{"opencode:msg_a1#2.result", s, model.KindToolResult, model.RoleTool, model.ActorTool, "", "# Karte", ""},
			},
			metas: []string{"assistant", "part/reasoning"},
		},
		{
			name: "assistant with inline content",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_a2", "assistant", 2, t0+20, t0+30, assistantData(t0+20, t0+30, []any{
					map[string]any{"type": "text", "text": "Fertig."},
				}))
			},
			want:  []ev{{"opencode:msg_a2#0", s, model.KindMessage, model.RoleAssistant, model.ActorAgent, "", "Fertig.", ""}},
			metas: []string{"assistant"},
		},
		{
			name: "unfinished assistant is held back",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_a3", "assistant", 2, t0+20, t0+25, assistantData(t0+20, 0, nil))
				f.part("ses_a", "msg_a3", 0, "text", "", t0+21, 0, map[string]any{"type": "text", "text": "Ich schreib noch"})
			},
		},
		{
			name: "tool error",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_a4", "assistant", 2, t0+20, t0+40, assistantData(t0+20, t0+40, []any{
					map[string]any{"type": "tool", "id": "c", "name": "bash",
						"state": map[string]any{"status": "error", "input": map[string]any{"command": "make wetter"},
							"error": map[string]any{"type": "tool", "message": "exit 2"}},
						"time": map[string]any{"created": t0 + 21}},
				}))
			},
			want: []ev{
				{"opencode:msg_a4#0", s, model.KindToolUse, model.RoleAssistant, model.ActorAgent, "", "make wetter", "bash"},
				{"opencode:msg_a4#0.result", s, model.KindToolResult, model.RoleTool, model.ActorTool, "", "[error] exit 2", ""},
			},
			metas: []string{"assistant"},
		},
		{
			name: "shell input and output",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_sh", "shell", 3, t0+50, 0, map[string]any{
					"time": map[string]any{"created": t0 + 50, "completed": t0 + 52}, "shellID": "sh_1",
					"command": "git status", "status": "exited", "exit": 0,
					"output": map[string]any{"output": "nothing to commit", "cursor": 17, "size": 17},
				})
			},
			want: []ev{
				{"opencode:msg_sh", s, model.KindMessage, model.RoleUser, model.ActorHuman, model.InputBash, "!git status", ""},
				{"opencode:msg_sh.result", s, model.KindToolResult, model.RoleTool, model.ActorTool, "", "nothing to commit", ""},
			},
		},
		{
			name: "synthetic, system and compaction are automation",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_sy", "synthetic", 3, t0+50, 0, map[string]any{"time": map[string]any{"created": t0 + 50}, "text": "Weiter."})
				f.message("ses_a", "msg_st", "system", 4, t0+51, 0, map[string]any{"time": map[string]any{"created": t0 + 51}, "text": "Datum: heute"})
				f.message("ses_a", "msg_co", "compaction", 5, t0+52, 0, map[string]any{"time": map[string]any{"created": t0 + 52},
					"status": "completed", "reason": "auto", "summary": "Bisher: Karte gelesen."})
			},
			want: []ev{
				{"opencode:msg_sy", s, model.KindMessage, model.RoleUser, model.ActorAutomation, "", "Weiter.", ""},
				{"opencode:msg_st", s, model.KindSystem, model.RoleSystem, model.ActorAutomation, "", "Datum: heute", ""},
				{"opencode:msg_co", s, model.KindMessage, model.RoleUser, model.ActorAutomation, "", "Bisher: Karte gelesen.", ""},
			},
		},
		{
			name: "state records are meta",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_ag", "agent-switched", 3, t0+50, 0, map[string]any{"time": map[string]any{"created": t0 + 50}, "agent": "plan"})
				f.message("ses_a", "msg_id", "idle", 4, t0+51, 0, map[string]any{"time": map[string]any{"created": t0 + 51}, "outcome": "succeeded"})
				f.message("ses_a", "msg_xx", "hologram", 5, t0+52, 0, map[string]any{"time": map[string]any{"created": t0 + 52}})
			},
			metas: []string{"agent-switched", "idle", "hologram"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.session(fxSession{ID: "ses_a", Title: "Wanderkarte", Created: t0, Updated: t0 + 5, Agent: "build", Model: "claude-sonnet-4-5"})
			tt.setup(f)
			recs, _ := collect(t, New(f.path), f.path, 0)
			diffEvs(t, evs(events(recs)), tt.want)
			var types []string
			for _, m := range metas(recs) {
				if m.Type == "session" {
					continue // TestSessionMeta
				}
				types = append(types, m.Type)
				if m.SessionID != s || !strings.HasPrefix(m.ID, "opencode:") || m.Raw == "" {
					t.Errorf("meta %+v: want session %s, prefixed ID and raw", m, s)
				}
			}
			if strings.Join(types, ",") != strings.Join(tt.metas, ",") {
				t.Errorf("meta types = %v, want %v", types, tt.metas)
			}
		})
	}
}

func TestParseSessionFacts(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_p", Title: "Fahrtenbuch", Created: t0, Agent: "build", Model: "claude-sonnet-4-5"})
	f.session(fxSession{ID: "ses_c", Parent: "ses_p", Title: "Suche (@general)", Created: t0 + 1, Agent: "general", Dir: "/home/mara/src/fahrtenbuch"})
	f.message("ses_c", "msg_1", "user", 1, t0+10, 0, userData(t0+10, "Finde alle Fahrten"))

	recs, _ := collect(t, New(f.path), f.path, 0)
	got := map[string]model.Session{}
	for _, r := range recs {
		if r.Session.ID != "" {
			got[r.Session.ID] = r.Session
		}
	}
	p, c := got["opencode:ses_p"], got["opencode:ses_c"]
	if p.Harness != "opencode" || p.NativeID != "ses_p" || p.AITitle != "Fahrtenbuch" || p.HarnessVersion != "2.4.3" ||
		p.Model != "claude-sonnet-4-5" || p.Cwd != "/home/mara/src/kompass" || p.AgentName != "build" {
		t.Errorf("parent session = %+v", p)
	}
	if c.ParentID != "opencode:ses_p" || c.Cwd != "/home/mara/src/fahrtenbuch" || c.AgentName != "general" {
		t.Errorf("child session = %+v", c)
	}
	es := events(recs)
	if len(es) != 1 || es[0].Actor != model.ActorPeer {
		t.Errorf("first prompt of a subagent session: want actor peer, got %+v", es)
	}
}

func TestSessionMeta(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Title: "Kompass", Created: t0})
	a := New(f.path)
	ids := func(recs []model.Record) []string {
		var out []string
		for _, m := range metas(recs) {
			if m.Type == "session" {
				out = append(out, m.ID)
			}
		}
		return out
	}
	recs, c := collect(t, a, f.path, 0)
	first := ids(recs)
	if len(first) != 1 || !strings.Contains(metas(recs)[0].Raw, `"slug":"slug-ses_a"`) {
		t.Fatalf("session meta = %+v", metas(recs))
	}
	// Only volatile columns change: same meta record.
	f.exec(`UPDATE session_v2 SET time_updated = ?, time_idle = ?, tokens_input = 99 WHERE id = 'ses_a'`, t0+50, t0+50)
	recs, c = collect(t, a, f.path, c)
	if got := ids(recs); len(got) != 1 || got[0] != first[0] {
		t.Errorf("volatile change: meta %v, want %v", got, first)
	}
	// The title changes: a new meta record, and the session's title follows.
	f.touchSession("ses_a", "Kompass 2", t0+60)
	recs, _ = collect(t, a, f.path, c)
	if got := ids(recs); len(got) != 1 || got[0] == first[0] || recs[0].Session.AITitle != "Kompass 2" {
		t.Errorf("title change: meta %v (first %v), session %+v", got, first, recs[0].Session)
	}
}

func TestParseTokensAndTimes(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_a", "assistant", 1, t0+20, t0+90, assistantData(t0+20, t0+90, nil))
	f.part("ses_a", "msg_a", 0, "text", "", t0+22, 0, map[string]any{"type": "text", "text": "eins"})
	f.part("ses_a", "msg_a", 1, "text", "", t0+23, 0, map[string]any{"type": "text", "text": "zwei"})
	es := events(func() []model.Record { r, _ := collect(t, New(f.path), f.path, 0); return r }())
	if len(es) != 2 {
		t.Fatalf("events = %d", len(es))
	}
	first, second := es[0], es[1]
	if first.TokensIn != 120+900+30 || first.TokensCacheRead != 900 || first.TokensCacheWrite != 30 || first.TokensOut != 40+10 {
		t.Errorf("tokens = in %d read %d write %d out %d", first.TokensIn, first.TokensCacheRead, first.TokensCacheWrite, first.TokensOut)
	}
	if second.TokensIn != 0 || second.TokensOut != 0 {
		t.Errorf("usage counted twice: %+v", second)
	}
	if first.Model != "claude-sonnet-4-5" {
		t.Errorf("model = %q", first.Model)
	}
	// A part row has its own creation time: text parts are ordered by it.
	if want := time.UnixMilli(t0 + 22).UTC(); !first.TS.Equal(want) {
		t.Errorf("ts = %v, want %v", first.TS, want)
	}
	if want := time.UnixMilli(t0 + 23).UTC(); !second.TS.Equal(want) {
		t.Errorf("second ts = %v, want %v", second.TS, want)
	}
	if !strings.Contains(first.Raw, `"session_part"`) || !strings.Contains(first.Raw, `"eins"`) {
		t.Errorf("raw = %s", first.Raw)
	}
}

func TestCursor(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_u1", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	f.message("ses_a", "msg_a1", "assistant", 2, t0+20, t0+25, assistantData(t0+20, 0, nil))
	f.part("ses_a", "msg_a1", 0, "text", "", t0+21, 0, map[string]any{"type": "text", "text": "zwei"})
	a := New(f.path)

	recs, c1 := collect(t, a, f.path, 0)
	if n := len(events(recs)); n != 1 {
		t.Fatalf("first pass: %d events, want 1 (assistant unfinished)", n)
	}
	if again, c := collect(t, a, f.path, c1); len(events(again))+len(metas(again)) != 0 || c != c1 {
		t.Fatalf("re-parse from cursor %d: %d events, cursor %d", c1, len(events(again)), c)
	}

	// The assistant finishes: its row is updated later than the cursor.
	f.updateMessage("msg_a1", t0+100, assistantData(t0+20, t0+100, nil))
	f.message("ses_a", "msg_u2", "user", 3, t0+110, 0, userData(t0+110, "drei"))
	recs, c2 := collect(t, a, f.path, c1)
	var texts []string
	for _, e := range events(recs) {
		texts = append(texts, e.Text)
	}
	if strings.Join(texts, ",") != "zwei,drei" || c2 <= c1 {
		t.Errorf("second pass: %v, cursor %d -> %d", texts, c1, c2)
	}

	// A part updated after its finished message is picked up again.
	f.exec(`UPDATE session_part SET data = ?, time_updated = ? WHERE message_id = 'msg_a1'`,
		js(t, map[string]any{"type": "text", "text": "zwei!"}), t0+200)
	recs, _ = collect(t, a, f.path, c2)
	if es := events(recs); len(es) != 1 || es[0].ID != "opencode:msg_a1#0" {
		t.Errorf("part update: %+v", evs(es))
	}
}

func TestRecordOffsetsResume(t *testing.T) {
	// Every record's offset is a cursor that re-reads that record and
	// nothing before it: ingest stores it before flushing the record.
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	for i := 1; i <= 4; i++ {
		f.message("ses_a", "msg_"+string(rune('a'+i)), "user", i, t0+int64(10*i), 0, userData(t0+int64(10*i), "n"))
	}
	a := New(f.path)
	recs, _ := collect(t, a, f.path, 0)
	for i, r := range recs {
		off, ok := r.Offset()
		if !ok {
			continue
		}
		rest, _ := collect(t, a, f.path, off)
		if got, want := len(events(rest)), len(events(recs[i:])); got != want {
			t.Errorf("resume at record %d (offset %d): %d events, want %d", i, off, got, want)
		}
	}
}

func TestAttachments(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nsynthetic")
	sum := sha256.Sum256(png)
	hash := hex.EncodeToString(sum[:])
	pdf := []byte("%PDF-1.4 synthetic")
	psum := sha256.Sum256(pdf)
	phash := hex.EncodeToString(psum[:])

	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	d := userData(t0+10, "Was zeigt das Bild?")
	d["files"] = []any{
		map[string]any{"data": base64.StdEncoding.EncodeToString(png), "mime": "image/png", "source": map[string]any{"type": "inline"}, "name": "karte.png"},
		map[string]any{"uri": "media:" + phash, "mime": "application/pdf", "source": map[string]any{"type": "inline"}, "name": "plan.pdf"},
	}
	f.message("ses_a", "msg_u", "user", 1, t0+10, 0, d)
	f.blob(phash, "application/pdf", pdf)
	f.message("ses_a", "msg_a", "assistant", 2, t0+20, t0+30, assistantData(t0+20, t0+30, nil))
	f.part("ses_a", "msg_a", 0, "tool", "c1", t0+21, t0+29, map[string]any{
		"type": "tool", "id": "c1", "name": "read",
		"state": map[string]any{"status": "completed", "input": map[string]any{"path": "karte.png"},
			"content": []any{map[string]any{"type": "file", "uri": "media:" + hash, "mime": "image/png"}}},
		"time": map[string]any{"created": t0 + 21, "completed": t0 + 29},
	})
	f.blob(hash, "image/png", png)

	recs, _ := collect(t, New(f.path), f.path, 0)
	byID := map[string]model.Event{}
	for _, e := range events(recs) {
		byID[e.ID] = e
	}
	u := byID["opencode:msg_u"]
	if len(u.Attachments) != 2 || u.Attachments[0].SHA256 != hash || u.Attachments[1].SHA256 != phash ||
		string(u.Attachments[1].Data) != string(pdf) {
		t.Fatalf("user attachments = %+v", u.Attachments)
	}
	if strings.Contains(u.Raw, base64.StdEncoding.EncodeToString(png)) || !strings.Contains(u.Raw, "blob:sha256:"+hash) ||
		!strings.Contains(u.Raw, "blob:sha256:"+phash) {
		t.Errorf("user raw keeps data or lacks refs: %s", u.Raw)
	}
	if !strings.Contains(u.Text, "Was zeigt das Bild?") || !strings.Contains(u.Text, "[image image/png") || !strings.Contains(u.Text, "[document application/pdf") {
		t.Errorf("user text = %q", u.Text)
	}
	r := byID["opencode:msg_a#0.result"]
	if len(r.Attachments) != 1 || r.Attachments[0].SHA256 != hash || r.Attachments[0].MediaType != "image/png" {
		t.Errorf("tool result attachments = %+v", r.Attachments)
	}
	if !strings.Contains(r.Text, "[image image/png") {
		t.Errorf("tool result text = %q", r.Text)
	}
}

func TestParseCancel(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_u", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	n := 0
	_, err := New(f.path).Parse(ctx, f.path, 0, func(model.Record) error { n++; return nil })
	if !errors.Is(err, context.Canceled) || n != 0 {
		t.Errorf("err = %v, emitted %d", err, n)
	}
}

func TestParseEmitError(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_1", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	f.message("ses_a", "msg_2", "user", 2, t0+20, 0, userData(t0+20, "zwei"))
	a := New(f.path)
	boom := errors.New("boom")
	var seen []string
	end, err := a.Parse(context.Background(), f.path, 0, func(r model.Record) error {
		for _, e := range r.Events {
			if e.Text == "zwei" {
				return boom
			}
			seen = append(seen, e.Text)
		}
		return nil
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	rest, _ := collect(t, a, f.path, end)
	for _, e := range events(rest) {
		seen = append(seen, e.Text)
	}
	if strings.Join(seen, ",") != "eins,zwei" {
		t.Errorf("after resume: %v", seen)
	}
}

func TestSources(t *testing.T) {
	f := newFixture(t)
	got, err := New(f.path).Sources()
	if err != nil || len(got) != 1 || got[0] != f.path {
		t.Errorf("Sources = %v, %v", got, err)
	}
	got, err = New(filepath.Join(t.TempDir(), "missing.db")).Sources()
	if err != nil || len(got) != 0 {
		t.Errorf("missing db: Sources = %v, %v", got, err)
	}
}

func TestParseReadOnly(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_u", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	_ = f.db.Close() // the harness is not running: no -wal/-shm left
	before, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.path, 0o444); err != nil {
		t.Fatal(err)
	}
	recs, _ := collect(t, New(f.path), f.path, 0)
	if len(events(recs)) != 1 {
		t.Errorf("events = %d", len(events(recs)))
	}
	after, _ := os.ReadFile(f.path)
	if string(before) != string(after) {
		t.Error("Parse changed the database file")
	}
}

func TestCursorSameMillisecondWrittenLater(t *testing.T) {
	// OpenCode stamps time_updated before it commits. A row with the same
	// millisecond as the newest one read, committed after the read, must
	// still be read from the returned cursor.
	f := newFixture(t)
	now := time.UnixMilli(t0 + 3_600_000)
	ts := now.UnixMilli() - 500 // half a second before the read
	f.session(fxSession{ID: "ses_a", Created: ts - 1000})
	f.message("ses_a", "msg_1", "user", 1, ts, 0, userData(ts, "eins"))
	a := New(f.path, WithClock(func() time.Time { return now }))
	recs, c := collect(t, a, f.path, 0)
	if len(events(recs)) != 1 {
		t.Fatalf("first pass: %d events", len(events(recs)))
	}
	if c >= ts {
		t.Errorf("cursor %d reaches the recent millisecond %d", c, ts)
	}
	f.message("ses_a", "msg_2", "user", 2, ts, 0, userData(ts, "zwei")) // same ms, committed later
	recs, c2 := collect(t, a, f.path, c)
	var texts []string
	for _, e := range events(recs) {
		texts = append(texts, e.Text)
	}
	if !slices.Contains(texts, "zwei") {
		t.Errorf("row of the same millisecond written later was lost: %v", texts)
	}
	if c2 < c {
		t.Errorf("cursor went back: %d -> %d", c, c2)
	}

	// Once the rows are older than the settle time, the cursor reaches them
	// and a re-parse emits nothing.
	later := New(f.path, WithClock(func() time.Time { return now.Add(SettleTime + time.Second) }))
	_, c3 := collect(t, later, f.path, c2)
	if c3 != ts {
		t.Errorf("settled cursor = %d, want %d", c3, ts)
	}
	if again, _ := collect(t, later, f.path, c3); len(events(again)) != 0 {
		t.Errorf("re-parse after settling emitted %d events", len(events(again)))
	}
}

func TestSourcePath(t *testing.T) {
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_u", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	f.message("ses_a", "msg_i", "idle", 2, t0+20, 0, map[string]any{"time": map[string]any{"created": t0 + 20}, "outcome": "succeeded"})
	recs, _ := collect(t, New(f.path), f.path, 0)
	for _, e := range events(recs) {
		if e.SourcePath != f.path {
			t.Errorf("event %s: source path %q, want %q", e.ID, e.SourcePath, f.path)
		}
	}
	for _, m := range metas(recs) {
		if m.SourcePath != f.path {
			t.Errorf("meta %s: source path %q, want %q", m.ID, m.SourcePath, f.path)
		}
	}
}

func TestCursorStandsInSettleWindow(t *testing.T) {
	// Runs within the settle window that find no new rows return the same
	// cursor (ingest counts the source as unchanged); they emit only rows
	// already emitted, which the store ignores by ID.
	f := newFixture(t)
	now := time.UnixMilli(t0 + 3_600_000)
	ts := now.UnixMilli() - 2000
	f.session(fxSession{ID: "ses_a", Created: ts - 1000})
	f.message("ses_a", "msg_1", "user", 1, ts, 0, userData(ts, "eins"))
	clock := now
	a := New(f.path, WithClock(func() time.Time { return clock }))
	recs, c1 := collect(t, a, f.path, 0)
	first := evs(events(recs))
	for i := 1; i <= 3; i++ {
		clock = now.Add(time.Duration(i) * 5 * time.Second)
		again, c := collect(t, a, f.path, c1)
		if c != c1 {
			t.Errorf("run %d without new rows: cursor %d -> %d", i, c1, c)
		}
		for _, e := range evs(events(again)) {
			if !slices.Contains(first, e) {
				t.Errorf("run %d emitted a new event %+v", i, e)
			}
		}
	}
	// A new row moves the cursor.
	f.message("ses_a", "msg_2", "user", 2, ts+3000, 0, userData(ts+3000, "zwei"))
	if _, c := collect(t, a, f.path, c1); c <= c1 {
		t.Errorf("new row: cursor %d -> %d", c1, c)
	}
}
