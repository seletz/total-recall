package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
)

func TestVibeHooks(t *testing.T) {
	var doc struct {
		Hooks []struct{ Name, Type, Match, Command string }
	}
	if _, err := toml.Decode(VibeHooks(`/opt/my "bin"/total-recall`), &doc); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	var got []string
	for _, h := range doc.Hooks {
		names[h.Name] = true
		got = append(got, h.Type+" "+h.Match+" "+h.Command)
	}
	want := []string{
		`session_start  /opt/my "bin"/total-recall ingest --hook --detach`,
		`notification turn_completed /opt/my "bin"/total-recall ingest --hook --detach`,
		`session_end  /opt/my "bin"/total-recall ingest --hook --detach`,
		`session_end  /opt/my "bin"/total-recall backup --if-older 24h --detach`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("hooks =\n%s", strings.Join(got, "\n"))
	}
	if len(names) != len(want) {
		t.Errorf("names = %v: Vibe drops a second hook of the same name", names)
	}
}

// TestSetupChecksVibe: with harness.vibe enabled, the checks show whether
// hooks.toml in the Vibe home runs total-recall, as Vibe itself reads it.
func TestSetupChecksVibe(t *testing.T) {
	all := VibeHooks("total-recall")
	const lacksAll = "~/.vibe/hooks.toml lacks session_start, notification, session_end; add the hook block (c copies it)"
	const ok = "~/.vibe/hooks.toml: session_start, notification, session_end"
	matched := func(m string) string { return strings.Replace(all, `match = "turn_completed"`, m, 1) }
	tests := []struct {
		name, file string // "" is no file
		ok         bool
		text       string
	}{
		{"no file", "", false, "~/.vibe/hooks.toml not found; add the hook block (c copies it)"},
		{"the printed block", all, true, ok},
		{"next to other hooks", "[[hooks]]\nname = \"lint\"\ntype = \"post_tool\"\nmatch = 3\ncommand = \"lint\"\n\n" + all, true, ok},
		{"absolute path", VibeHooks("/opt/bin/total-recall"), true, ok},
		{"no hooks", "# empty\n", false, lacksAll},
		{"commented out", "# " + strings.ReplaceAll(all, "\n", "\n# "), false, lacksAll},
		{"invalid TOML", "[[hooks]\n", false, "~/.vibe/hooks.toml: invalid TOML"},
		{"hooks is no list", "hooks = 3\n", false, "~/.vibe/hooks.toml: invalid TOML"},
		{"post_agent instead of notification", strings.Replace(matched(""), `"notification"`, `"post_agent"`, 1), false, "lacks notification;"},
		{"without the backup", all[:strings.LastIndex(all, "[[hooks]]")], false, "lacks session_end;"},
		{"notification without match", matched(""), true, ok},
		{"glob", matched(`match = "Turn_*"`), true, ok},
		{"regex", matched(`match = "re:turn_(completed|failed)"`), true, ok},
		{"regex is anchored", matched(`match = "re:turn"`), false, "lacks notification;"},
		{"bad regex", matched(`match = "re:("`), false, "lacks notification;"},
		{"other notification", matched(`match = "approval_requested"`), false, "lacks notification;"},
		{"Vibe skips a hook without a name", strings.Replace(all, `name = "total-recall-turn"`, "", 1), false, "lacks notification;"},
		{"Vibe skips a second hook of a name", strings.Replace(all, "total-recall-turn", "total-recall-start", 1), false, "lacks notification;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, home := setupEnv(t)
			opts.Config.Harness.Vibe.Enabled = true
			opts.Config.Harness.Vibe.Homes = []string{filepath.Join(home, ".vibe")}
			if tt.file != "" {
				write(t, filepath.Join(home, ".vibe", "hooks.toml"), tt.file)
			}
			c, found := byName(SetupChecks(opts, time.Now()))["hooks vibe"]
			if !found || c.OK != tt.ok || c.Warn || !strings.Contains(c.Text, tt.text) {
				t.Errorf("hooks vibe = %+v, want ok %v text %q", c, tt.ok, tt.text)
			}
			if c.Block != strings.TrimSuffix(all, "\n") || c.BlockTitle != "hook block for ~/.vibe/hooks.toml (vibe)" || c.Fix != "" {
				t.Errorf("block %q / %q, fix %q", c.BlockTitle, c.Block, c.Fix)
			}
		})
	}
}

// TestSetupChecksVibeHomes: every home has its own hooks.toml; one of a
// further account without hooks is a warning, as with Claude Code.
func TestSetupChecksVibeHomes(t *testing.T) {
	opts, home := setupEnv(t)
	opts.Config.Harness.Vibe.Enabled = true
	opts.Config.Harness.Vibe.Homes = []string{filepath.Join(home, ".vibe"), filepath.Join(home, ".vibe-arbeit")}
	write(t, filepath.Join(home, ".vibe", "hooks.toml"), VibeHooks("total-recall"))
	cs := byName(SetupChecks(opts, time.Now()))
	if c := cs["hooks vibe"]; !c.OK || c.Warn {
		t.Errorf("hooks vibe = %+v", c)
	}
	c := cs["hooks vibe 2"]
	if !c.OK || !c.Warn || c.Text != "~/.vibe-arbeit/hooks.toml not found; its sessions arrive with ingest --all (c copies the hook block)" ||
		c.BlockTitle != "hook block for ~/.vibe-arbeit/hooks.toml (vibe)" {
		t.Errorf("hooks vibe 2 = %+v", c)
	}
}

func TestSetupChecksVibeData(t *testing.T) {
	session := func(id string) string { return ".vibe/logs/session/unified/" + id + "/CURRENT" }
	tests := []struct {
		name  string
		files []string
		homes []string
		warn  bool
		text  string
	}{
		{"not installed", nil, []string{".vibe"}, true, "~/.vibe not found; is Vibe installed and homes right?"},
		{"no session yet", []string{".vibe/config.toml"}, []string{".vibe"}, true, "~/.vibe: no sessions yet"},
		{"sessions", []string{session("a"), session("b"), session("child-1")}, []string{".vibe"}, false, "~/.vibe: 2 sessions, 1 subagent"},
		{"further home missing", []string{session("a")}, []string{".vibe", ".v2"}, true, "~/.vibe, ~/.v2 (missing): 1 session, 0 subagents"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, home := setupEnv(t)
			opts.Config.Harness.Vibe.Enabled = true
			opts.Config.Harness.Vibe.Homes = nil // not the defaults
			for _, h := range tt.homes {
				opts.Config.Harness.Vibe.Homes = append(opts.Config.Harness.Vibe.Homes, filepath.Join(home, h))
			}
			for _, f := range tt.files {
				write(t, filepath.Join(home, f), "")
			}
			if c := byName(SetupChecks(opts, time.Now()))["data vibe"]; !c.OK || c.Warn != tt.warn || c.Text != tt.text {
				t.Errorf("data vibe = %+v, want %q warn %v", c, tt.text, tt.warn)
			}
		})
	}
}

func TestSetupChecksVibeDisabled(t *testing.T) {
	opts, home := setupEnv(t)
	if err := os.MkdirAll(filepath.Join(home, ".vibe"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name := range byName(SetupChecks(opts, time.Now())) {
		if strings.Contains(name, "vibe") {
			t.Errorf("line %q while vibe is disabled", name)
		}
	}
}
