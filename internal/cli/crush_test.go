package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

// withCrush adds a synthetic Crush installation to e: one project kompass
// with one exchange, and [harness.crush] enabled in the config.
func withCrush(t *testing.T, e *testEnv) (project string) {
	t.Helper()
	data := filepath.Join(e.dir, "crush-data")
	project = filepath.Join(e.dir, "src", "kompass")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(crushdb.WriteProjects(data, []crushdb.Project{{Path: project, DataDir: filepath.Join(project, ".crush"), LastAccessed: e.now}}))
	db, err := crushdb.Create(filepath.Join(project, ".crush", "crush.db"))
	must(err)
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC).Unix()
	must(db.AddSession(crushdb.Session{ID: "s1", Title: "Kacheln", CreatedAt: t0}))
	_, err = db.AddMessage(crushdb.Message{ID: "m1", SessionID: "s1", Role: "user", CreatedAt: t0,
		Parts: []crushdb.Part{crushdb.Text("Cache die Kacheln"), crushdb.Finish("stop", t0)}})
	must(err)
	_, err = db.AddMessage(crushdb.Message{ID: "m2", SessionID: "s1", Role: "assistant", Model: "glm-5", CreatedAt: t0 + 3, FinishedAt: t0 + 4,
		Parts: []crushdb.Part{crushdb.Text("Erledigt."), crushdb.Finish("end_turn", t0+4)}})
	must(err)
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	must(err)
	_, err = fmt.Fprintf(f, "\n[harness.crush]\nenabled = true\ndata_dir = %q\n", data)
	must(err)
	must(f.Close())
	return project
}

func TestCrushIngest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   func(project string) []string
		stdin  func(project string) string
		events int
	}{
		{"ingest --all", func(string) []string { return []string{"ingest", "--all"} }, nil, 9 + 2},
		{"ingest PATH", func(p string) []string { return []string{"ingest", filepath.Join(p, ".crush", "crush.db")} }, nil, 2},
		{"TurnEnd hook with cwd", func(string) []string { return []string{"ingest", "--hook"} },
			func(p string) string {
				return fmt.Sprintf(`{"event":"TurnEnd","hook_event_name":"TurnEnd","session_id":"s1","cwd":%q}`, p)
			}, 2},
		{"TurnEnd hook in a subdirectory", func(string) []string { return []string{"ingest", "--hook"} },
			func(p string) string {
				return fmt.Sprintf(`{"hook_event_name":"TurnEnd","session_id":"s1","cwd":%q}`, filepath.Join(p, "tiles"))
			}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			p := withCrush(t, e)
			if err := os.MkdirAll(filepath.Join(p, "tiles"), 0o755); err != nil {
				t.Fatal(err)
			}
			stdin := ""
			if tt.stdin != nil {
				stdin = tt.stdin(p)
			}
			r := e.run(t, stdin, tt.args(p)...)
			if r.code != 0 {
				t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
			}
			if log := e.logText(t); strings.Contains(log, " ERROR ") {
				t.Errorf("error in log:\n%s", log)
			}
			if got := e.count(t, "SELECT count(*) FROM events"); got != tt.events {
				t.Errorf("events = %d, want %d", got, tt.events)
			}
			if got := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'crush' AND cwd = '"+p+"'"); got != 1 {
				t.Errorf("crush sessions with cwd = %d, want 1", got)
			}
			// Ingesting again reads nothing new.
			r = e.run(t, stdin, tt.args(p)...)
			if got := e.count(t, "SELECT count(*) FROM events"); r.code != 0 || got != tt.events {
				t.Errorf("second run: exit %d, events %d", r.code, got)
			}
		})
	}
}

func TestCrushHooksPrint(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	out := e.mustRun(t, "hooks", "print", "--harness", "crush", "--binary", "/opt/bin/total-recall")
	var got struct {
		Hooks map[string][]struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	want := map[string][]string{
		"SessionStart": {"/opt/bin/total-recall ingest --hook --detach"},
		"TurnEnd":      {"/opt/bin/total-recall ingest --hook --detach"},
		"SessionEnd":   {"/opt/bin/total-recall ingest --hook --detach", "/opt/bin/total-recall backup --if-older 24h --detach"},
	}
	if len(got.Hooks) != len(want) {
		t.Errorf("events = %v", got.Hooks)
	}
	for ev, cmds := range want {
		var have []string
		for _, h := range got.Hooks[ev] {
			have = append(have, h.Command)
		}
		if strings.Join(have, ";") != strings.Join(cmds, ";") {
			t.Errorf("%s = %v, want %v", ev, have, cmds)
		}
	}
	if r := e.run(t, "", "hooks", "print", "--harness", "nope"); r.code == 0 || !strings.Contains(r.stderr, "claude, crush") {
		t.Errorf("unknown harness: exit %d, stderr %q", r.code, r.stderr)
	}
}

// TestCrushHooksPrintCrushrc: --crushrc prints the hook lines for Crush's
// shell config instead of the crush.json block; only with --harness crush.
func TestCrushHooksPrintCrushrc(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	out := e.mustRun(t, "hooks", "print", "--harness", "crush", "--crushrc", "--binary", "/opt/bin/total-recall")
	for _, want := range []string{
		"hook add SessionStart --command '/opt/bin/total-recall ingest --hook --detach'",
		"hook add TurnEnd --command '/opt/bin/total-recall ingest --hook --detach'",
		"hook add SessionEnd --command '/opt/bin/total-recall ingest --hook --detach'",
		"hook add SessionEnd --command '/opt/bin/total-recall backup --if-older 24h --detach'",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if r := e.run(t, "", "hooks", "print", "--harness", "claude", "--crushrc"); r.code == 0 {
		t.Errorf("--crushrc with claude: exit 0")
	}
}
