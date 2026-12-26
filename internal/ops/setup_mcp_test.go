package ops

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
)

func TestMCPBlock(t *testing.T) {
	tests := []struct {
		harness, binary, block, command string
	}{
		{"claude", "total-recall",
			"{\n  \"mcpServers\": {\n    \"total-recall\": {\n      \"type\": \"stdio\",\n      \"command\": \"total-recall\",\n      \"args\": [\n        \"mcp\"\n      ]\n    }\n  }\n}",
			"claude mcp add --scope user total-recall -- total-recall mcp"},
		{"crush", "total-recall",
			"{\n  \"mcp\": {\n    \"total-recall\": {\n      \"type\": \"stdio\",\n      \"command\": \"total-recall\",\n      \"args\": [\n        \"mcp\"\n      ]\n    }\n  }\n}",
			"mcp add total-recall --command total-recall --args mcp"},
		{"opencode", "total-recall",
			"{\n  \"mcp\": {\n    \"servers\": {\n      \"total-recall\": {\n        \"type\": \"local\",\n        \"command\": [\n          \"total-recall\",\n          \"mcp\"\n        ]\n      }\n    }\n  }\n}",
			"opencode mcp add total-recall --global -- total-recall mcp"},
		{"vibe", "total-recall",
			"[[mcp_servers]]\nname = \"total-recall\"\ntransport = \"stdio\"\ncommand = \"total-recall\"\nargs = [\"mcp\"]",
			"vibe mcp add total-recall --transport stdio --command total-recall --arg mcp"},
	}
	for _, tt := range tests {
		t.Run(tt.harness, func(t *testing.T) {
			block, ok := MCPBlock(tt.harness, tt.binary)
			if !ok || block != tt.block {
				t.Errorf("block = %v\n%s", ok, block)
			}
			command, ok := MCPAddCommand(tt.harness, tt.binary)
			if !ok || command != tt.command {
				t.Errorf("command = %v %q", ok, command)
			}
		})
	}
	if _, ok := MCPBlock("x", "total-recall"); ok {
		t.Error("unknown harness has a block")
	}
	if _, ok := MCPAddCommand("x", "total-recall"); ok {
		t.Error("unknown harness has a command")
	}
}

// A path with blanks or quotes stays one word in the shell and one string
// in the files.
func TestMCPBlockQuoting(t *testing.T) {
	const bin = `/opt/my "bin"/total-recall`
	for _, h := range MCPHarnesses {
		command, _ := MCPAddCommand(h, bin)
		if !strings.Contains(command, `'/opt/my "bin"/total-recall'`) {
			t.Errorf("%s: command = %q", h, command)
		}
		block, _ := MCPBlock(h, bin)
		var doc map[string]any
		var err error
		if h == "vibe" {
			_, err = toml.Decode(block, &doc)
		} else {
			err = json.Unmarshal([]byte(block), &doc)
		}
		if err != nil {
			t.Errorf("%s: %v\n%s", h, err, block)
		}
	}
}

// TestSetupChecksMCP: every enabled harness has a line "mcp <harness>" that
// reads the harness's own configuration files.
func TestSetupChecksMCP(t *testing.T) {
	block := func(h string) string { b, _ := MCPBlock(h, "total-recall"); return b }
	command := func(h string) string { c, _ := MCPAddCommand(h, "total-recall"); return c }
	tests := []struct {
		name, harness string
		files         map[string]string // relative to home
		ok, warn      bool
		text          string
	}{
		{"crush none", "crush", nil, true, true, "not registered with Crush (optional)"},
		{"crush json", "crush", map[string]string{".config/crush/crush.json": block("crush")}, true, false, "~/.config/crush/crush.json: total-recall mcp"},
		{"crushrc", "crush", map[string]string{".config/crush/crushrc": "# x\n" + command("crush") + "\n"}, true, false, "~/.config/crush/crushrc: total-recall mcp"},
		{"crushrc continued and quoted", "crush", map[string]string{".config/crush/crushrc": "mcp add tr \\\n  --command \"total-recall\" \\\n  --args 'mcp'\n"}, true, false, "crushrc: total-recall mcp"},
		{"crushrc commented out", "crush", map[string]string{".config/crush/crushrc": "# " + command("crush")}, true, true, "not registered"},
		{"crush project", "crush", map[string]string{"proj/.crush.json": block("crush")}, true, false, "~/proj/.crush.json: total-recall mcp"},
		{"crush disabled", "crush", map[string]string{".config/crush/crush.json": `{"mcp":{"total-recall":{"command":"total-recall","args":["mcp"],"disabled":true}}}`}, true, true, "disabled"},
		{"crush other server", "crush", map[string]string{".config/crush/crush.json": `{"mcp":{"other":{"command":"npx","args":["mcp"]}}}`}, true, true, "not registered"},

		{"opencode none", "opencode", nil, true, true, "not registered with OpenCode (optional)"},
		{"opencode v2", "opencode", map[string]string{".config/opencode/opencode.json": block("opencode")}, true, false, "~/.config/opencode/opencode.json: total-recall mcp"},
		{"opencode jsonc", "opencode", map[string]string{".config/opencode/opencode.jsonc": "// mine\n{\"mcp\":{\"servers\":{\"tr\":{\"type\":\"local\",/* c */\"command\":[\"total-recall\",\"mcp\",],},},},\"url\":\"https://x.invalid/a\"}\n"}, true, false, "opencode.jsonc: total-recall mcp"},
		{"opencode v1", "opencode", map[string]string{".config/opencode/opencode.json": `{"mcp":{"total-recall":{"type":"local","command":["total-recall","mcp"],"enabled":true}}}`}, true, false, "total-recall mcp"},
		{"opencode v1 off", "opencode", map[string]string{".config/opencode/opencode.json": `{"mcp":{"total-recall":{"type":"local","command":["total-recall","mcp"],"enabled":false}}}`}, true, true, "disabled"},
		{"opencode project", "opencode", map[string]string{"proj/.opencode/opencode.json": block("opencode")}, true, false, "~/proj/.opencode/opencode.json: total-recall mcp"},

		{"vibe none", "vibe", nil, true, true, "not registered with Vibe (optional)"},
		{"vibe config", "vibe", map[string]string{".vibe/config.toml": "active_model = \"x\"\n\n" + block("vibe")}, true, false, "~/.vibe/config.toml: total-recall mcp"},
		{"vibe fragment", "vibe", map[string]string{".vibe/config.d/tr.toml": block("vibe")}, true, false, "~/.vibe/config.d/tr.toml: total-recall mcp"},
		{"vibe project", "vibe", map[string]string{"proj/.vibe/config.toml": block("vibe")}, true, false, "~/proj/.vibe/config.toml: total-recall mcp"},
		{"vibe invalid", "vibe", map[string]string{".vibe/config.toml": "[[mcp_servers]\n"}, true, true, "not registered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, home := setupEnv(t)
			env.Config.Harness.Crush.Enabled = tt.harness == "crush"
			env.Config.Harness.OpenCode.Enabled = tt.harness == "opencode"
			env.Config.Harness.Vibe.Enabled = tt.harness == "vibe"
			env.Config.Harness.Vibe.Homes = []string{filepath.Join(home, ".vibe")}
			write(t, filepath.Join(home, "bin", "total-recall"), "x")
			for p, text := range tt.files {
				write(t, filepath.Join(home, filepath.FromSlash(p)), text)
			}
			c, found := byName(SetupChecks(env, time.Now()))["mcp "+tt.harness]
			if !found || c.OK != tt.ok || c.Warn != tt.warn || !strings.Contains(c.Text, tt.text) {
				t.Errorf("check = %v ok %v warn %v %q", found, c.OK, c.Warn, c.Text)
			}
			if !c.MCP || c.Command != command(tt.harness) || !strings.Contains(c.Block, block(tt.harness)) || !strings.HasPrefix(c.Block, c.Command) || c.CommandName == "" {
				t.Errorf("block = %+v", c)
			}
		})
	}
}

// A harness that is not enabled has no line, and the line of Claude Code
// carries its command like the others.
func TestSetupChecksMCPOnlyEnabled(t *testing.T) {
	env, _ := setupEnv(t)
	m := byName(SetupChecks(env, time.Now()))
	for _, n := range []string{"mcp crush", "mcp opencode", "mcp vibe"} {
		if _, ok := m[n]; ok {
			t.Errorf("%s shown for a disabled harness", n)
		}
	}
	if c := m["mcp"]; c.Command != ClaudeMCPAddCommand("total-recall") || c.CommandName != "claude mcp add command" {
		t.Errorf("claude = %+v", c)
	}
}

// TestSetupChecksSkill: with Crush, OpenCode or Vibe enabled, one line says
// for each of them whether it finds the skill in one of the places its
// documentation names; only the file's presence counts.
func TestSetupChecksSkill(t *testing.T) {
	const install = "mkdir -p ~/.agents/skills/total-recall\ntotal-recall llm --skill > ~/.agents/skills/total-recall/SKILL.md"
	const hint = " (optional); c copies the commands to install it"
	const (
		agents   = ".agents/skills/total-recall/SKILL.md"
		claude   = ".claude/skills/total-recall/SKILL.md"
		xdgAg    = ".config/agents/skills/total-recall/SKILL.md"
		crushOwn = ".config/crush/skills/total-recall/SKILL.md"
		ocOwn    = ".config/opencode/skills/total-recall/SKILL.md"
		vibeOwn  = ".vibe/skills/total-recall/SKILL.md"
	)
	tests := []struct {
		name                  string
		crush, opencode, vibe bool
		env                   map[string]string
		files                 []string
		warn                  bool
		text                  string // "" is no line
	}{
		{name: "none enabled", files: []string{agents}},
		{name: "all missing", crush: true, opencode: true, vibe: true, warn: true, text: "not found for Crush, OpenCode, Vibe" + hint},
		{name: "agents serves all", crush: true, opencode: true, vibe: true, files: []string{agents}, text: "~/" + agents},
		{name: "claude serves Crush and OpenCode", crush: true, opencode: true, files: []string{claude}, text: "~/" + claude},
		{name: "claude does not serve Vibe", crush: true, opencode: true, vibe: true, files: []string{claude}, warn: true,
			text: "~/" + claude + " (Crush, OpenCode); not found for Vibe" + hint},
		{name: "different places", crush: true, vibe: true, files: []string{claude, vibeOwn},
			text: "~/" + claude + " (Crush), ~/" + vibeOwn + " (Vibe)"},
		{name: "crush own", crush: true, files: []string{crushOwn}, text: "~/" + crushOwn},
		{name: "crush xdg agents", crush: true, files: []string{xdgAg}, text: "~/" + xdgAg},
		{name: "opencode own", opencode: true, files: []string{ocOwn}, text: "~/" + ocOwn},
		{name: "opencode does not read crush's", opencode: true, files: []string{crushOwn}, warn: true, text: "not found for OpenCode" + hint},
		{name: "vibe own", vibe: true, files: []string{vibeOwn}, text: "~/" + vibeOwn},
		{name: "XDG_CONFIG_HOME", opencode: true, env: map[string]string{"XDG_CONFIG_HOME": "xdg"},
			files: []string{"xdg/opencode/skills/total-recall/SKILL.md"}, text: "~/xdg/opencode/skills/total-recall/SKILL.md"},
		{name: "CRUSH_SKILLS_DIR replaces the others", crush: true, env: map[string]string{"CRUSH_SKILLS_DIR": "mine"},
			files: []string{agents}, warn: true, text: "not found for Crush" + hint},
		{name: "CRUSH_SKILLS_DIR", crush: true, env: map[string]string{"CRUSH_SKILLS_DIR": "mine"},
			files: []string{"mine/total-recall/SKILL.md"}, text: "~/mine/total-recall/SKILL.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, home := setupEnv(t)
			env.Getenv = func(k string) string {
				if v := tt.env[k]; v != "" {
					return filepath.Join(home, v)
				}
				return ""
			}
			env.Config.Harness.Crush.Enabled = tt.crush
			env.Config.Harness.OpenCode.Enabled = tt.opencode
			env.Config.Harness.Vibe.Enabled = tt.vibe
			env.Config.Harness.Vibe.Homes = []string{filepath.Join(home, ".vibe")}
			for _, f := range tt.files {
				write(t, filepath.Join(home, filepath.FromSlash(f)), "any text")
			}
			n := 0
			var c Check
			for _, x := range SetupChecks(env, time.Now()) {
				if x.Name == "skill" {
					n, c = n+1, x
				}
			}
			if tt.text == "" {
				if n != 0 {
					t.Errorf("line shown: %+v", c)
				}
				return
			}
			if n != 1 || !c.OK || c.Warn != tt.warn || c.Text != tt.text {
				t.Errorf("%d lines, ok %v warn %v %q, want %q", n, c.OK, c.Warn, c.Text, tt.text)
			}
			if c.Block != install || c.Command != install || c.CommandName != "skill install commands" || c.MCP || c.Fix != "" {
				t.Errorf("block = %+v", c)
			}
		})
	}
}

func TestMCPLocked(t *testing.T) {
	t.Parallel()
	args := []string{"--project", "kompass", "--tenant", "acme"}
	tests := []struct {
		harness, block, command string
	}{
		{"claude", `"--project",`, "claude mcp add --scope local total-recall -- total-recall mcp --project kompass --tenant acme"},
		{"crush", `"--project",`, "mcp add total-recall --command total-recall --args mcp --args --project --args kompass --args --tenant --args acme"},
		{"opencode", `"--project",`, "opencode mcp add total-recall -- total-recall mcp --project kompass --tenant acme"},
		{"vibe", `args = ["mcp", "--project", "kompass", "--tenant", "acme"]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.harness, func(t *testing.T) {
			t.Parallel()
			block, _ := MCPBlock(tt.harness, "total-recall", args...)
			if !strings.Contains(block, tt.block) || !strings.Contains(block, `"acme"`) {
				t.Errorf("block = %s", block)
			}
			command, ok := MCPAddCommand(tt.harness, "total-recall", args...)
			if command != tt.command || ok != (tt.command != "") {
				t.Errorf("command = %q, %v", command, ok)
			}
		})
	}
}
