package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tf "github.com/seletz/total-recall/internal/testfixture"
)

// withCowork adds a synthetic Claude Desktop sessions directory to e: one
// Cowork session with a local transcript, connected to the folder of
// project wetterwarte, one that ran in the cloud (metadata only), and
// [harness.cowork] enabled in the config. It returns the directory and
// the project folder.
func withCowork(t *testing.T, e *testEnv) (dir, project string) {
	t.Helper()
	dir = filepath.Join(e.dir, "Claude", "local-agent-mode-sessions")
	project = filepath.Join(e.dir, "src", "wetterwarte")
	org := filepath.Join(dir, "acct", "org")
	const sid = "c0c0c0c0-0000-4000-8000-000000000001"
	meta := fmt.Sprintf(`{"cliSessionId":%q,"title":"Messreihe prüfen","userSelectedFolders":[%q],"systemPrompt":"SYSTEM-PROMPT-SENTINEL","emailAddress":"mara@example.invalid"}`, sid, project)
	tf.WriteFile(t, org, "local_a.json", meta)
	tf.WriteFile(t, org, "local_a/.claude/projects/-sessions-kind-wind/"+sid+".jsonl", tf.Join(
		tf.User(sid, "cw-u1", "2026-03-03T10:00:00Z", "/sessions/kind-wind", "Prüfe die Messreihe"),
		tf.Assistant(sid, "cw-a1", "2026-03-03T10:01:00Z", "/sessions/kind-wind", "Die Messreihe ist vollständig."),
	))
	tf.WriteFile(t, org, "local_b.json", `{"cliSessionId":"c0c0c0c0-0000-4000-8000-000000000002","title":"In der Cloud"}`)
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(f, "\n[harness.cowork]\nenabled = true\ndir = %q\n", dir); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return dir, project
}

// TestCoworkIngest: ingest --all reads the local Cowork session next to
// Claude Code's; it is a session of harness cowork with the title Claude
// Desktop shows and the connected folder as its working directory, and
// nothing private from the metadata reaches the archive (#499).
func TestCoworkIngest(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	_, project := withCowork(t, e)
	e.mustRun(t, "ingest", "--all")
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE harness = 'cowork'"); n != 1 {
		t.Fatalf("cowork sessions = %d", n)
	}
	type sess struct {
		ID      string `json:"id"`
		Harness string `json:"harness"`
		Name    string `json:"name"`
		Cwd     string `json:"cwd"`
	}
	var got *sess
	for _, s := range decode[[]sess](t, e.mustRun(t, "sessions", "--json", "--limit", "100")) {
		if s.Harness == "cowork" {
			got = &s
		}
	}
	if got == nil || got.ID != "cowork:c0c0c0c0-0000-4000-8000-000000000001" || got.Name != "Messreihe prüfen" || got.Cwd != project {
		t.Errorf("cowork session = %+v", got)
	}
	for _, q := range []string{
		"SELECT count(*) FROM events WHERE text LIKE '%SYSTEM-PROMPT-SENTINEL%' OR text LIKE '%example.invalid%'",
		"SELECT count(*) FROM sessions WHERE cwd LIKE '/sessions%'",
	} {
		if n := e.count(t, q); n != 0 {
			t.Errorf("%s = %d", q, n)
		}
	}
	// A second run changes nothing.
	if out := e.mustRun(t, "ingest", "--all"); !strings.Contains(out, "0 new events") {
		t.Errorf("second ingest = %q", out)
	}
}

func TestCoworkDoctor(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	withCowork(t, e)
	out := e.mustRun(t, "doctor", "--harness", "cowork", "--days", "0")
	if !strings.Contains(out, "harness cowork: 1 sources, 2 lines") {
		t.Errorf("doctor output:\n%s", out)
	}
}

// TestDoctorSetupCowork: with harness.cowork enabled, doctor --setup has
// the line "data cowork" after the transcripts, and no hook line.
func TestDoctorSetupCowork(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	dir, _ := withCowork(t, e)
	r := decode[DoctorSetupJSON](t, e.mustRun(t, "doctor", "--setup", "--json"))
	var names []string
	var data SetupCheckJSON
	for _, c := range r.Checks {
		names = append(names, c.Name)
		if c.Name == "data cowork" {
			data = c
		}
	}
	if strings.Join(names, ",") != "config,hooks,mcp,skill,binary,backups,transcripts,data cowork,archive" {
		t.Fatalf("checks = %v", names)
	}
	if !data.OK || data.Warn || !strings.HasSuffix(data.Text, "2 sessions, 1 with a local transcript") || !strings.Contains(data.Text, filepath.Base(dir)) {
		t.Errorf("data cowork = %+v", data)
	}
}
