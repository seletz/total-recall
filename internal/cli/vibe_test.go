package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// withVibe adds a synthetic Vibe home to e: a session in project kompass
// with its subagent, and [harness.vibe] enabled in the config. It returns
// the directory of the session and the project directory.
func withVibe(t *testing.T, e *testEnv) (session, project string) {
	t.Helper()
	home := filepath.Join(e.dir, "vibe-home")
	project = filepath.Join(e.dir, "src", "kompass")
	saveDir := filepath.Join(home, "logs", "session")
	s := vibestore.New(saveDir, vibestore.Session{ID: vibestore.RootID, Kind: "root", Cwd: project, Title: "Kompass kalibrieren"})
	s.User("Kalibriere den Kompass")
	s.Tool("file_system.edit", map[string]any{"file_path": "/k/nadel.go", "old_string": "a", "new_string": "b"}, "ok")
	s.Bash("cat /k/nadel.go", "Norden\n")
	s.Answer("Die Nadel zeigt nach Norden.")
	s.Publish(t)
	child := vibestore.New(saveDir, vibestore.Session{ID: vibestore.ChildID, Kind: "subagent", Parent: vibestore.RootID, Cwd: project})
	child.Turn("Prüfe die Karte", "Sie stimmt.")
	child.Publish(t)
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := fmt.Fprintf(f, "\n[harness.vibe]\nenabled = true\nhomes = [%q]\n", home); err != nil {
		t.Fatal(err)
	}
	return s.Dir(), project
}

func TestVibeIngest(t *testing.T) {
	t.Parallel()
	const root, child = 6, 2 // events
	hook := func(event string) func(string) string {
		return func(dir string) string {
			return fmt.Sprintf(`{"hook_event_name":%q,"session_id":%q,"transcript_path":%q}`, event, vibestore.RootID, dir)
		}
	}
	tests := []struct {
		name   string
		args   func(dir string) []string
		stdin  func(dir string) string
		events int
	}{
		{"ingest --all", func(string) []string { return []string{"ingest", "--all"} }, nil, root + child},
		{"ingest PATH", func(dir string) []string { return []string{"ingest", dir} }, nil, root},
		{"hook with the session directory", func(string) []string { return []string{"ingest", "--hook"} }, hook("notification"), root},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			dir, project := withVibe(t, e)
			stdin := ""
			if tt.stdin != nil {
				stdin = tt.stdin(dir)
			}
			for run := range 2 { // the second finds nothing new
				if r := e.run(t, stdin, tt.args(dir)...); r.code != 0 {
					t.Fatalf("run %d: exit %d: %s %s", run, r.code, r.stdout, r.stderr)
				}
				if log := e.logText(t); strings.Contains(log, " ERROR ") {
					t.Errorf("error in log:\n%s", log)
				}
				if got := e.count(t, "SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%'"); got != tt.events {
					t.Errorf("run %d: events = %d, want %d", run, got, tt.events)
				}
			}
			if got := e.count(t, "SELECT count(*) FROM sessions WHERE id = 'vibe:"+vibestore.RootID+"' AND cwd = '"+project+"' AND model = 'kompass-modell-1' AND ai_title = 'Kompass kalibrieren'"); got != 1 {
				t.Errorf("session with cwd, model and title = %d, want 1", got)
			}
			if got := e.count(t, "SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%' AND actor = 'human'"); got != 1 {
				t.Errorf("human events = %d, want 1: the task of a subagent is not typed", got)
			}
		})
	}
}

func TestVibeUnchangedSource(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withVibe(t, e)
	e.mustRun(t, "ingest", "--all")
	if out := e.mustRun(t, "ingest", "--all"); !strings.Contains(out, "0 new events") || !strings.Contains(out, " 0 changed") {
		t.Errorf("a second run finds changes:\n%s", out)
	}
}

func TestVibeToolsByPath(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withVibe(t, e)
	e.mustRun(t, "ingest", "--all")
	for path, want := range map[string]int{"/k/nadel.go": 2, "/k/other.go": 0} {
		out := e.mustRun(t, "stats", "--tools", "--path", path, "--since", "2026-12-01", "--until", "2026-12-02", "--json")
		if !strings.Contains(out, fmt.Sprintf(`"total": %d`, want)) {
			t.Errorf("--path %s: want total %d (the edit and the command):\n%s", path, want, out)
		}
	}
}

func TestVibeShowUsage(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withVibe(t, e)
	e.mustRun(t, "ingest", "--all")
	out := e.mustRun(t, "show", "vibe:"+vibestore.RootID)
	if want := "tokens  1200 input (1000 cached), 80 output  (sum of the session, Vibe)"; !strings.Contains(out, want) || strings.Contains(out, "cost") {
		t.Errorf("show lacks %q or names a cost:\n%s", want, out)
	}
	j := decode[struct {
		U *SessionUsageJSON `json:"session_usage"`
	}](t, e.mustRun(t, "show", "vibe:"+vibestore.RootID, "--json"))
	u := j.U
	if u == nil || u.Harness != "vibe" || u.TokensScope != "session" || u.Cost != nil || u.ContextTokens != nil ||
		u.InputTokens == nil || *u.InputTokens != 1200 || *u.CachedInputTokens != 1000 || *u.OutputTokens != 80 {
		t.Errorf("session_usage = %+v", u)
	}
	note := e.mustRun(t, "stats", "--tokens", "--since", "2026-12-01", "--until", "2026-12-02")
	if want := "vibe: 2 sessions (Vibe keeps no tokens per event; show names the sums of the session)"; !strings.Contains(note, want) {
		t.Errorf("stats --tokens lacks %q:\n%s", want, note)
	}
}
