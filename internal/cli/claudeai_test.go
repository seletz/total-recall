package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness/claudeai/aiexport"
)

var aiT0 = time.Date(2026, 10, 7, 18, 0, 0, 0, time.UTC)

// aiChats is a small synthetic claude.ai export: two chats, the first with
// an attachment and a tool call.
func aiChats() []aiexport.Conversation {
	return []aiexport.Conversation{
		{UUID: "ca000000-0000-4000-8000-000000000001", Name: "Wetterdaten glätten", Created: aiT0, Updated: aiT0.Add(5 * time.Minute),
			Messages: []aiexport.Message{
				{UUID: "ca-m1", Sender: "human", Created: aiT0, Text: "Wie glätte ich die Messreihe?",
					Attachments: []aiexport.Attachment{{Name: "messreihe.csv", Type: "text/csv", Content: "zeit,grad\n1,12.5\n"}}},
				{UUID: "ca-m2", Sender: "assistant", Created: aiT0.Add(time.Minute), Blocks: []map[string]any{
					aiexport.TextBlock("Mit einem gleitenden Mittel.", aiT0.Add(time.Minute)),
					aiexport.ToolUse("repl", map[string]any{"code": "mean(x)"}, aiT0.Add(time.Minute+time.Second)),
					aiexport.ToolResult("repl", "12.5", aiT0.Add(time.Minute+2*time.Second)),
				}},
			}},
		{UUID: "ca000000-0000-4000-8000-000000000002", Name: "Packliste", Created: aiT0.Add(time.Hour), Updated: aiT0.Add(time.Hour),
			Messages: []aiexport.Message{
				{UUID: "ca-m3", Sender: "human", Created: aiT0.Add(time.Hour), Text: "Packliste für drei Tage?"},
				{UUID: "ca-m4", Sender: "assistant", Created: aiT0.Add(time.Hour + time.Minute), Text: "Regenjacke und Karte."},
			}},
	}
}

// TestImportClaudeAI: import claude-ai reads an export into sessions of
// harness claude-ai; the same export again is unchanged, a newer export of
// the account (a ZIP or the unpacked directory) adds only what is new.
func TestImportClaudeAI(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	first := filepath.Join(e.dir, "Downloads", "data-2026-10-08.zip")
	if err := aiexport.WriteZip(first, aiChats()); err != nil {
		t.Fatal(err)
	}
	out := e.mustRun(t, "import", "claude-ai", first)
	if !strings.Contains(out, "6 new events") || !strings.Contains(out, "1 meta records") || !strings.Contains(out, "2 sessions touched") {
		t.Errorf("first import = %q", out)
	}
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'claude-ai'"); n != 2 {
		t.Errorf("sessions = %d", n)
	}
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND name = 'Wetterdaten glätten'"); n != 1 {
		t.Error("no session with the chat's name")
	}
	if out := e.mustRun(t, "import", "claude-ai", first); !strings.Contains(out, "0 changed, 1 unchanged") {
		t.Errorf("same export again = %q", out)
	}
	// A month later: the first chat went on, a third one is new.
	chats := aiChats()
	chats[0].Updated = aiT0.Add(30 * 24 * time.Hour)
	chats[0].Messages = append(chats[0].Messages,
		aiexport.Message{UUID: "ca-m5", Sender: "human", Created: aiT0.Add(30 * 24 * time.Hour), Text: "Und mit Ausreißern?"})
	chats = append(chats, aiexport.Conversation{UUID: "ca000000-0000-4000-8000-000000000003", Name: "Neu", Created: aiT0.Add(31 * 24 * time.Hour),
		Updated: aiT0.Add(31 * 24 * time.Hour), Messages: []aiexport.Message{{UUID: "ca-m6", Sender: "human", Created: aiT0.Add(31 * 24 * time.Hour), Text: "Hallo"}}})
	second := filepath.Join(e.dir, "Downloads", "data-2026-11-08")
	if err := aiexport.WriteDir(second, chats); err != nil {
		t.Fatal(err)
	}
	if out := e.mustRun(t, "import", "claude-ai", second); !strings.Contains(out, "2 new events") {
		t.Errorf("newer export = %q", out)
	}
	if n := e.count(t, "SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%'"); n != 8 {
		t.Errorf("events = %d, want 8", n)
	}
	// ingest --all does not scan the exports.
	if out := e.mustRun(t, "ingest", "--all"); strings.Contains(out, "error") {
		t.Errorf("ingest --all = %q", out)
	}
	// doctor checks the imported exports.
	if out := e.mustRun(t, "doctor", "--harness", "claude-ai", "--days", "0"); !strings.Contains(out, "harness claude-ai: 2 sources, 15 lines") ||
		!strings.Contains(out, "no unknown record types") {
		t.Errorf("doctor = %q", out)
	}
}

func TestImportClaudeAIUsage(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"import"}, "import: give a kind (claude-ai)"},
		{[]string{"import", "chatgpt", "x.zip"}, `unknown kind "chatgpt"`},
		{[]string{"import", "claude-ai"}, "give the export"},
		{[]string{"import", "claude-ai", filepath.Join(e.dir, "missing.zip")}, "missing.zip"},
		{[]string{"doctor", "--harness", "claude-ai", "--days", "0"}, "no claude.ai export imported yet"},
	} {
		r := e.run(t, "", tc.args...)
		if r.code == 0 || !strings.Contains(r.stderr+r.stdout, tc.want) {
			t.Errorf("%v: exit %d, %q %q; want %q", tc.args, r.code, r.stdout, r.stderr, tc.want)
		}
	}
}

// TestImportClaudeAIProjects: a chat without project counts under
// /claude.ai; --projects gives chats their folders, also chats imported
// before (the export is read again, the folder overwrites), and the chats
// then count under the folder's project (#501, #502).
func TestImportClaudeAIProjects(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	export := filepath.Join(e.dir, "Downloads", "data.zip")
	if err := aiexport.WriteZip(export, aiChats()); err != nil {
		t.Fatal(err)
	}
	e.mustRun(t, "import", "claude-ai", export)
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND cwd = '/claude.ai'"); n != 2 {
		t.Errorf("%d chats under /claude.ai before the mapping, want 2", n)
	}
	mapping := filepath.Join(e.dir, "projekte.json")
	tfWrite(t, mapping, `{"ca000000-0000-4000-8000-000000000001": "~/src/wetterwarte"}`)
	out := e.mustRun(t, "import", "claude-ai", "--projects", mapping, export)
	if !strings.Contains(out, "0 new events") || !strings.Contains(out, "projects: 1 chats assigned") {
		t.Errorf("import --projects = %q", out)
	}
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND cwd = '"+filepath.Join(e.dir, "src", "wetterwarte")+"'"); n != 1 {
		t.Errorf("chats in wetterwarte = %d, want 1", n)
	}
	if n := e.count(t, "SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%'"); n != 6 {
		t.Errorf("--projects duplicated events: %d", n)
	}
	// Again: nothing left to assign.
	if out := e.mustRun(t, "import", "claude-ai", "--projects", mapping, export); !strings.Contains(out, "projects: 0 chats assigned") {
		t.Errorf("second import --projects = %q", out)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"import", "claude-ai", "--projects", filepath.Join(e.dir, "missing.json"), export}, "missing.json"},
		{[]string{"import", "claude-ai", "--projects", export, export}, "JSON object"},
	} {
		if r := e.run(t, "", tc.args...); r.code == 0 || !strings.Contains(r.stderr, tc.want) {
			t.Errorf("%v: exit %d %q, want %q", tc.args, r.code, r.stderr, tc.want)
		}
	}
}

func tfWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
