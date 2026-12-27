package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness/opencode/opencodedb"
)

// withOpenCode adds a synthetic OpenCode installation to e: one session in
// project kompass with one exchange, and [harness.opencode] enabled in the
// config. It returns the database path and the project directory.
func withOpenCode(t *testing.T, e *testEnv) (db, project string) {
	t.Helper()
	db = filepath.Join(e.dir, "opencode-data", "opencode", "opencode.db")
	project = filepath.Join(e.dir, "src", "kompass")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d, err := opencodedb.Create(db)
	must(err)
	defer func() { _ = d.Close() }()
	t0 := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC).UnixMilli()
	must(d.AddSession(opencodedb.Session{ID: "ses_k1", Dir: project, Title: "Kacheln cachen", Agent: "build", Model: "claude-sonnet-4-5", Created: t0}))
	must(d.AddMessage(opencodedb.Message{ID: "msg_k1", Session: "ses_k1", Type: "user", Seq: 1, Created: t0 + 1000,
		Data: opencodedb.User(t0+1000, "Cache die Kacheln")}))
	must(d.AddMessage(opencodedb.Message{ID: "msg_k2", Session: "ses_k1", Type: "assistant", Seq: 2, Created: t0 + 2000, Updated: t0 + 5000,
		Data: opencodedb.Assistant(t0+2000, t0+5000, "claude-sonnet-4-5", opencodedb.Tokens{Input: 10, Output: 20, CacheRead: 300}, nil)}))
	must(d.AddPart(opencodedb.Part{Message: "msg_k2", Session: "ses_k1", Ordinal: 0, Type: "text", Created: t0 + 2100,
		Data: opencodedb.Text("Erledigt.")}))
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	must(err)
	_, err = fmt.Fprintf(f, "\n[harness.opencode]\nenabled = true\ndb = %q\n", db)
	must(err)
	must(f.Close())
	return db, project
}

func TestOpenCodeIngest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   func(db string) []string
		stdin  func(db string) string
		events int
	}{
		{"ingest --all", func(string) []string { return []string{"ingest", "--all"} }, nil, 9 + 2},
		{"ingest PATH", func(db string) []string { return []string{"ingest", db} }, nil, 2},
		{"Stop from the plugin", func(string) []string { return []string{"ingest", "--hook"} },
			func(db string) string {
				return fmt.Sprintf(`{"hook_event_name":"Stop","session_id":"ses_k1","transcript_path":%q}`, db)
			}, 2},
		{"SessionStart from the plugin", func(string) []string { return []string{"ingest", "--hook"} },
			func(db string) string {
				return fmt.Sprintf(`{"hook_event_name":"SessionStart","session_id":"","transcript_path":%q}`, db)
			}, 9 + 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			db, project := withOpenCode(t, e)
			stdin := ""
			if tt.stdin != nil {
				stdin = tt.stdin(db)
			}
			before, err := os.ReadFile(db)
			if err != nil {
				t.Fatal(err)
			}
			r := e.run(t, stdin, tt.args(db)...)
			if r.code != 0 {
				t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
			}
			if log := e.logText(t); strings.Contains(log, " ERROR ") {
				t.Errorf("error in log:\n%s", log)
			}
			if got := e.count(t, "SELECT count(*) FROM events"); got != tt.events {
				t.Errorf("events = %d, want %d", got, tt.events)
			}
			if got := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'opencode' AND cwd = '"+project+"'"); got != 1 {
				t.Errorf("opencode sessions with cwd = %d, want 1", got)
			}
			if got := e.count(t, "SELECT count(*) FROM events WHERE session_id = 'opencode:ses_k1' AND tokens_cache_read = 300"); got != 1 {
				t.Errorf("events with the turn's usage = %d, want 1", got)
			}
			// Ingesting again reads nothing new; the database stays as it was.
			r = e.run(t, stdin, tt.args(db)...)
			if got := e.count(t, "SELECT count(*) FROM events"); r.code != 0 || got != tt.events {
				t.Errorf("second run: exit %d, events %d", r.code, got)
			}
			if after, _ := os.ReadFile(db); string(after) != string(before) {
				t.Error("ingest changed OpenCode's database")
			}
		})
	}
}

func TestOpenCodeHooksPrint(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db, _ := withOpenCode(t, e)
	out := e.mustRun(t, "hooks", "print", "--harness", "opencode", "--binary", "/opt/bin/total-recall")
	for _, want := range []string{`const BIN = "/opt/bin/total-recall"`, fmt.Sprintf("const DB = home(%q)", "~/"+strings.TrimPrefix(db, e.dir+"/")), `export default`} {
		if !strings.Contains(out, want) {
			t.Errorf("plugin lacks %s:\n%s", want, out)
		}
	}
	if r := e.run(t, "", "hooks", "print", "--harness", "nope"); r.code == 0 || !strings.Contains(r.stderr, "claude, crush, opencode") {
		t.Errorf("unknown harness: exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestOpenCodeDoctor(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withOpenCode(t, e)
	out := e.mustRun(t, "doctor", "--harness", "opencode", "--days", "0")
	if !strings.Contains(out, "harness opencode: 1 sources, 3 lines") {
		t.Errorf("doctor output:\n%s", out)
	}
}

// TestDoctorSetupOpenCode: with harness.opencode enabled, doctor --setup has
// the lines "plugin opencode" (after hooks) and "data opencode" (after
// transcripts); the plugin hooks print writes passes the check.
func TestDoctorSetupOpenCode(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db, _ := withOpenCode(t, e)
	checks := func() map[string]SetupCheckJSON {
		r := decode[DoctorSetupJSON](t, e.mustRun(t, "doctor", "--setup", "--json"))
		var names []string
		by := map[string]SetupCheckJSON{}
		for _, c := range r.Checks {
			names = append(names, c.Name)
			by[c.Name] = c
		}
		if strings.Join(names, ",") != "config,hooks,plugin opencode,mcp,mcp opencode,skill,skill opencode,binary,backups,transcripts,data opencode,archive" {
			t.Fatalf("checks = %v", names)
		}
		return by
	}
	by := checks()
	if p := by["plugin opencode"]; p.OK || p.Text != "~/.config/opencode/plugins/total-recall.js not found; save the plugin there (c copies it)" {
		t.Errorf("plugin opencode without plugin = %+v", p)
	}
	if d := by["data opencode"]; !d.OK || d.Text != "~/"+strings.TrimPrefix(db, e.dir+"/") {
		t.Errorf("data opencode = %+v", d)
	}
	plugin := filepath.Join(e.dir, ".config", "opencode", "plugins", "total-recall.js")
	if err := os.MkdirAll(filepath.Dir(plugin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin, []byte(e.mustRun(t, "hooks", "print", "--harness", "opencode")), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := checks()["plugin opencode"]; !p.OK || p.Text != "~/.config/opencode/plugins/total-recall.js: after every turn" {
		t.Errorf("plugin opencode with the printed plugin = %+v", p)
	}
	out := e.mustRun(t, "doctor", "--setup")
	if !strings.Contains(out, "plugin opencode") || !strings.Contains(out, "data opencode") {
		t.Errorf("text lacks the OpenCode lines:\n%s", out)
	}
}

// TestOpenCodeIngestUnchangedInSettleWindow: a second ingest right after the
// first, while OpenCode's newest rows are only seconds old (inside the
// adapter's settle window), finds nothing new: OpenCode's database counts
// as unchanged and no event is added twice.
func TestOpenCodeIngestUnchangedInSettleWindow(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db, project := withOpenCode(t, e)
	d, err := opencodedb.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli() - 2000
	if err := d.AddSession(opencodedb.Session{ID: "ses_k2", Dir: project, Title: "Gerade eben", Created: now}); err != nil {
		t.Fatal(err)
	}
	if err := d.AddMessage(opencodedb.Message{ID: "msg_n1", Session: "ses_k2", Type: "user", Seq: 1, Created: now, Data: opencodedb.User(now, "Eben getippt")}); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	first := e.mustRun(t, "ingest", "--all")
	events := e.count(t, "SELECT count(*) FROM events")
	second := e.mustRun(t, "ingest", "--all")
	if !strings.Contains(first, "12 new events") {
		t.Errorf("first ingest: %s", first)
	}
	if !strings.Contains(second, "0 changed") || !strings.Contains(second, "0 new events") {
		t.Errorf("second ingest inside the settle window: %s", second)
	}
	if got := e.count(t, "SELECT count(*) FROM events"); got != events || events != 9+3 {
		t.Errorf("events %d after the second run, %d after the first, want 12", got, events)
	}
}
