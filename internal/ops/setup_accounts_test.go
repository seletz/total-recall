package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSetupChecksAccounts: with further projects dirs (#530) the line
// transcripts names each directory once (a link to one already named is
// that one), a missing further one is a warning; an account with its own
// configuration directory gets a line "hooks <dir>" for its settings.json.
func TestSetupChecksAccounts(t *testing.T) {
	opts, home := setupEnv(t)
	opts.Getenv = func(string) string { return "" }
	first := filepath.Join(home, ".claude", "projects")
	zweit := filepath.Join(home, ".claude-accounts", "zweit")
	dritt := filepath.Join(home, ".claude-accounts", "dritt")
	geteilt := filepath.Join(home, ".claude-accounts", "geteilt")
	write(t, filepath.Join(first, "-w-kompass", "s1.jsonl"), "{}\n")
	write(t, filepath.Join(zweit, "projects", "-w-kompass", "s2.jsonl"), "{}\n")
	write(t, filepath.Join(zweit, "settings.json"), jsonBlock(ClaudeHooks("total-recall")))
	write(t, filepath.Join(dritt, "projects", "-w-wetterwarte", "s3.jsonl"), "{}\n")
	if err := os.MkdirAll(geteilt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(first, filepath.Join(geteilt, "projects")); err != nil {
		t.Fatal(err)
	}
	cc := &opts.Config.Harness.Claude
	cc.ProjectsDirs = []string{filepath.Join(geteilt, "projects"), filepath.Join(zweit, "projects"), filepath.Join(dritt, "projects"), filepath.Join(home, "fehlt", "projects")}
	cs := byName(SetupChecks(opts, time.Now()))
	c := cs["transcripts"]
	want := "4 projects dirs: ~/.claude/projects, ~/.claude-accounts/zweit/projects, ~/.claude-accounts/dritt/projects, ~/fehlt/projects (missing)"
	if !c.OK || !c.Warn || c.Text != want {
		t.Errorf("transcripts = %+v, want ok, warn, %q", c, want)
	}
	if c := cs["hooks zweit"]; !c.OK || c.Warn || !strings.HasSuffix(c.Text, "settings.json: "+strings.Join(HookEvents, ", ")) {
		t.Errorf("hooks zweit = %+v", c)
	}
	if c := cs["hooks dritt"]; !c.OK || !c.Warn || !strings.Contains(c.Text, "~/.claude-accounts/dritt/settings.json not found") || c.Block == "" {
		t.Errorf("hooks dritt = %+v", c)
	}
	for _, n := range []string{"hooks geteilt", "hooks fehlt", "hooks .claude"} {
		if _, ok := cs[n]; ok {
			t.Errorf("unexpected line %q", n)
		}
	}
	// All of them there: no warning.
	cc.ProjectsDirs = cc.ProjectsDirs[:3]
	if c := byName(SetupChecks(opts, time.Now()))["transcripts"]; !c.OK || c.Warn {
		t.Errorf("transcripts = %+v, want ok without warning", c)
	}
}
