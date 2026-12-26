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
// whether the skill is in ~/.agents/skills; only the file's presence counts.
func TestSetupChecksSkill(t *testing.T) {
	const install = "mkdir -p ~/.agents/skills/total-recall\ntotal-recall llm --skill > ~/.agents/skills/total-recall/SKILL.md"
	tests := []struct {
		name                        string
		crush, opencode, vibe, file bool
		wantLine, warn              bool
		text                        string
	}{
		{name: "none enabled", file: true},
		{name: "crush missing", crush: true, wantLine: true, warn: true, text: "~/.agents/skills/total-recall/SKILL.md not found (optional); c copies the commands to install it"},
		{name: "opencode present", opencode: true, file: true, wantLine: true, text: "~/.agents/skills/total-recall/SKILL.md"},
		{name: "vibe present", vibe: true, file: true, wantLine: true, text: "~/.agents/skills/total-recall/SKILL.md"},
		{name: "all, one line", crush: true, opencode: true, vibe: true, wantLine: true, warn: true, text: "not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, home := setupEnv(t)
			env.Config.Harness.Crush.Enabled = tt.crush
			env.Config.Harness.OpenCode.Enabled = tt.opencode
			env.Config.Harness.Vibe.Enabled = tt.vibe
			env.Config.Harness.Vibe.Homes = []string{filepath.Join(home, ".vibe")}
			if tt.file {
				write(t, filepath.Join(home, ".agents", "skills", "total-recall", "SKILL.md"), "any text")
			}
			n := 0
			var c Check
			for _, x := range SetupChecks(env, time.Now()) {
				if x.Name == "skill" {
					n, c = n+1, x
				}
			}
			if !tt.wantLine {
				if n != 0 {
					t.Errorf("line shown: %+v", c)
				}
				return
			}
			if n != 1 || !c.OK || c.Warn != tt.warn || !strings.Contains(c.Text, tt.text) {
				t.Errorf("%d lines, %+v", n, c)
			}
			if c.Block != install || c.Command != install || c.CommandName != "skill install commands" || c.MCP || c.Fix != "" {
				t.Errorf("block = %+v", c)
			}
		})
	}
}
