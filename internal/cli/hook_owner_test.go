package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHookSeveralHarnesses covers #551: with a second harness enabled,
// a hook of Claude Code must still find the Claude adapter for its
// transcript, also when the payload names it through the projects dir
// of an account that is a symbolic link to projects_dir (a login with its
// own CLAUDE_CONFIG_DIR whose projects dir is shared). The source is
// recorded under projects_dir, the path ingest --all lists, so the
// file is not read a second time under the other name.
func TestHookSeveralHarnesses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// projects returns the projects dir the payload names.
		projects func(e *testEnv, t *testing.T) string
	}{
		{"transcript in projects_dir", func(e *testEnv, t *testing.T) string { return e.projects }},
		{"transcript through an account dir linked to projects_dir", func(e *testEnv, t *testing.T) string {
			link := filepath.Join(e.dir, "accounts", "ultra", "projects")
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(e.projects, link); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		{"transcript through a linked parent of the account dir", func(e *testEnv, t *testing.T) string {
			// The account dir itself is a real path below a linked
			// directory: resolving only the last element is not enough.
			real := filepath.Join(e.dir, "real-accounts")
			if err := os.MkdirAll(real, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(e.projects, filepath.Join(real, "projects")); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(e.dir, "accounts-link")
			if err := os.Symlink(real, link); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(link, "projects")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestEnv(t)
			cfg, err := os.ReadFile(e.configPath)
			if err != nil {
				t.Fatal(err)
			}
			cfg = append(cfg, []byte("\n[harness.opencode]\nenabled = true\ndb = \""+filepath.Join(e.dir, "no-opencode.db")+"\"\n")...)
			if err := os.WriteFile(e.configPath, cfg, 0o644); err != nil {
				t.Fatal(err)
			}
			payload := strings.ReplaceAll(e.hookPayload(t, "Stop"), e.projects, tt.projects(e, t))
			if r := e.run(t, payload, "ingest", "--hook"); r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if log := e.logText(t); strings.Contains(log, " ERROR ") {
				t.Fatalf("hook logged an error:\n%s", log)
			}
			if got := e.count(t, "SELECT count(*) FROM events"); got != 5 {
				t.Errorf("events = %d, want the 5 of the session", got)
			}
			want := filepath.Join(e.projects, "-w-alpha", "11111111-1111-4111-8111-111111111111.jsonl")
			if got := e.count(t, "SELECT count(*) FROM sources WHERE path = '"+want+"'"); got != 1 {
				t.Errorf("no source row for %s", want)
			}
			if got := e.count(t, "SELECT count(*) FROM sources"); got != 1 {
				t.Errorf("sources = %d, want 1", got)
			}
		})
	}
}
