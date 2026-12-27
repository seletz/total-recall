package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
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
	s.Spawn(vibestore.ChildID, "karte", "Prüfe die Karte", "Sie stimmt.")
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
	const root, child = 9, 2 // events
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
		{"hook after a turn reads the subagents too", func(string) []string { return []string{"ingest", "--hook"} }, hook("notification"), root + child},
		{"hook at the end", func(string) []string { return []string{"ingest", "--hook"} }, hook("session_end"), root + child},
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

// TestVibeHookSessionStart: session_start names a session Vibe has not
// written yet; the hook reads everything else and logs no error.
func TestVibeHookSessionStart(t *testing.T) {
	t.Parallel()
	for _, made := range []bool{false, true} {
		t.Run(fmt.Sprintf("directory exists %v", made), func(t *testing.T) {
			t.Parallel()
			e := newTestEnv(t)
			dir, project := withVibe(t, e)
			fresh := filepath.Join(filepath.Dir(dir), "e0000000-0000-4000-8000-00000000000e")
			if made {
				if err := os.Mkdir(fresh, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			payload := fmt.Sprintf(`{"hook_event_name":"session_start","source":"startup","session_id":"e0000000-0000-4000-8000-00000000000e","parent_session_id":null,"transcript_path":%q,"cwd":%q}`, fresh, project)
			r := e.run(t, payload, "ingest", "--hook")
			if r.code != 0 || r.stdout != "" {
				t.Errorf("exit %d, stdout %q: Vibe parses the output of session_start", r.code, r.stdout)
			}
			if got := e.count(t, "SELECT count(*) FROM sessions WHERE id LIKE 'vibe:%'"); got != 2 {
				t.Errorf("sessions = %d, want 2", got)
			}
			if log := e.logText(t); strings.Contains(log, " ERROR ") {
				t.Errorf("error in log:\n%s", log)
			}
		})
	}
}

// TestVibeHookNeverFails: whatever goes wrong, the hook exits 0, prints
// nothing and logs.
func TestVibeHookNeverFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload func(dir string) string
		prepare func(t *testing.T, e *testEnv, dir string)
		log     string
	}{
		{"invalid JSON", func(string) string { return `{"hook_event_name":` }, nil, " ERROR hook: invalid payload JSON"},
		{"saving is off, no transcript", func(string) string { return `{"hook_event_name":"notification","session_id":"x","transcript_path":""}` }, nil,
			" ERROR hook notification (session x): no transcript_path"},
		{"broken session", func(dir string) string {
			return fmt.Sprintf(`{"hook_event_name":"notification","transcript_path":%q}`, dir)
		}, func(t *testing.T, _ *testEnv, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "CURRENT"), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, " ERROR hook notification: "},
		{"archive on an old schema", func(dir string) string {
			return fmt.Sprintf(`{"hook_event_name":"notification","transcript_path":%q}`, dir)
		}, func(t *testing.T, e *testEnv, _ string) {
			if err := store.CreateAtVersion(e.db, store.LatestSchemaVersion()-1); err != nil {
				t.Fatal(err)
			}
		}, " WARN hook notification: nothing written, the archive needs a migration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestEnv(t)
			dir, _ := withVibe(t, e)
			if tt.prepare != nil {
				tt.prepare(t, e, dir)
			}
			if r := e.run(t, tt.payload(dir), "ingest", "--hook"); r.code != 0 || r.stdout != "" {
				t.Errorf("exit %d, stdout %q", r.code, r.stdout)
			}
			if log := e.logText(t); !strings.Contains(log, tt.log) {
				t.Errorf("log lacks %q:\n%s", tt.log, log)
			}
		})
	}
}

func TestVibeHooksPrint(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	if out := e.mustRun(t, "hooks", "print", "--harness", "vibe"); out != ops.VibeHooks("total-recall")+"\n" {
		t.Errorf("hooks print --harness vibe =\n%s", out)
	}
	if out := e.mustRun(t, "hooks", "print", "--harness", "vibe", "--binary", "/opt/bin/total-recall"); strings.Count(out, `command = "/opt/bin/total-recall `) != 4 {
		t.Errorf("--binary is not in all hooks:\n%s", out)
	}
	if r := e.run(t, "", "hooks", "print", "--harness", "nope"); r.code == 0 || !strings.Contains(r.stderr, "vibe") {
		t.Errorf("unknown harness = %+v", r)
	}
}

func TestDoctorSetupVibe(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withVibe(t, e)
	hooks := filepath.Join(e.dir, "vibe-home", "hooks.toml")
	if err := os.WriteFile(hooks, []byte(e.mustRun(t, "hooks", "print", "--harness", "vibe")), 0o644); err != nil {
		t.Fatal(err)
	}
	r := decode[DoctorSetupJSON](t, e.mustRun(t, "doctor", "--setup", "--json"))
	var names []string
	by := map[string]SetupCheckJSON{}
	for _, c := range r.Checks {
		names = append(names, c.Name)
		by[c.Name] = c
	}
	if got := strings.Join(names, ","); got != "config,hooks,hooks vibe,mcp,mcp vibe,skill,skill vibe,binary,backups,transcripts,data vibe,archive" {
		t.Fatalf("checks = %v", got)
	}
	if h := by["hooks vibe"]; !h.OK || h.Text != "~/vibe-home/hooks.toml: session_start, notification, session_end" {
		t.Errorf("hooks vibe = %+v", h)
	}
	if d := by["data vibe"]; !d.OK || d.Text != "~/vibe-home: 1 session, 1 subagent" {
		t.Errorf("data vibe = %+v", d)
	}
}
