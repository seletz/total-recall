package ops

import (
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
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

// TestSetupChecksSkill: every enabled harness has its own skill line, which
// says whether it finds the skill in one of the places its documentation
// names; only the file's presence counts, and a missing skill is a warning.
func TestSetupChecksSkill(t *testing.T) {
	install := func(dir string) string {
		return "mkdir -p " + dir + "\ntotal-recall llm --skill > " + dir + "/SKILL.md"
	}
	const missing = "not found (optional); c copies the commands to install it"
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
		want                  map[string]string // line to text, missing is a warning
	}{
		{name: "only Claude, missing", files: []string{agents}, want: map[string]string{"skill": missing}},
		{name: "only Claude", files: []string{claude}, want: map[string]string{"skill": "~/" + claude}},
		{name: "CLAUDE_CONFIG_DIR", env: map[string]string{"CLAUDE_CONFIG_DIR": "acme"}, files: []string{"acme/skills/total-recall/SKILL.md"},
			want: map[string]string{"skill": "~/acme/skills/total-recall/SKILL.md"}},
		{name: "all missing", crush: true, opencode: true, vibe: true,
			want: map[string]string{"skill": missing, "skill crush": missing, "skill opencode": missing, "skill vibe": missing}},
		{name: "agents serves all but Claude", crush: true, opencode: true, vibe: true, files: []string{agents},
			want: map[string]string{"skill": missing, "skill crush": "~/" + agents, "skill opencode": "~/" + agents, "skill vibe": "~/" + agents}},
		{name: "claude does not serve Vibe", crush: true, opencode: true, vibe: true, files: []string{claude},
			want: map[string]string{"skill": "~/" + claude, "skill crush": "~/" + claude, "skill opencode": "~/" + claude, "skill vibe": missing}},
		{name: "own places", crush: true, opencode: true, vibe: true, files: []string{crushOwn, ocOwn, vibeOwn},
			want: map[string]string{"skill": missing, "skill crush": "~/" + crushOwn, "skill opencode": "~/" + ocOwn, "skill vibe": "~/" + vibeOwn}},
		{name: "crush xdg agents", crush: true, files: []string{xdgAg}, want: map[string]string{"skill": missing, "skill crush": "~/" + xdgAg}},
		{name: "opencode does not read crush's", opencode: true, files: []string{crushOwn}, want: map[string]string{"skill": missing, "skill opencode": missing}},
		{name: "XDG_CONFIG_HOME", opencode: true, env: map[string]string{"XDG_CONFIG_HOME": "xdg"}, files: []string{"xdg/opencode/skills/total-recall/SKILL.md"},
			want: map[string]string{"skill": missing, "skill opencode": "~/xdg/opencode/skills/total-recall/SKILL.md"}},
		{name: "CRUSH_SKILLS_DIR replaces the others", crush: true, env: map[string]string{"CRUSH_SKILLS_DIR": "mine"}, files: []string{agents},
			want: map[string]string{"skill": missing, "skill crush": missing}},
		{name: "CRUSH_SKILLS_DIR", crush: true, env: map[string]string{"CRUSH_SKILLS_DIR": "mine"}, files: []string{"mine/total-recall/SKILL.md"},
			want: map[string]string{"skill": missing, "skill crush": "~/mine/total-recall/SKILL.md"}},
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
			got := map[string]string{}
			for _, c := range SetupChecks(env, time.Now()) {
				if c.Name != "skill" && !strings.HasPrefix(c.Name, "skill ") {
					continue
				}
				got[c.Name] = c.Text
				dir := "~/.agents/skills/total-recall"
				if c.Name == "skill" {
					dir = "~/.claude/skills/total-recall"
					if d := tt.env["CLAUDE_CONFIG_DIR"]; d != "" {
						dir = "~/" + d + "/skills/total-recall"
					}
				}
				// Crush reads nothing else with CRUSH_SKILLS_DIR, so install there.
				if d := tt.env["CRUSH_SKILLS_DIR"]; d != "" && c.Name == "skill crush" {
					dir = "~/" + d + "/total-recall"
				}
				if !c.OK || c.Warn != (c.Text == missing) {
					t.Errorf("%s: ok %v warn %v %q", c.Name, c.OK, c.Warn, c.Text)
				}
				if c.Block != install(dir) || c.Command != install(dir) || c.CommandName != "skill install commands" || c.MCP || c.Fix != "" {
					t.Errorf("%s: block = %+v", c.Name, c)
				}
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("lines = %q, want %q", got, tt.want)
			}
		})
	}
}

// A harness whose binary is on PATH but that is not enabled has one line
// saying how to enable it; a missing one has none.
func TestSetupChecksNotEnabled(t *testing.T) {
	for _, h := range []string{"crush", "opencode", "vibe"} {
		t.Run(h, func(t *testing.T) {
			env, home := setupEnv(t)
			env.LookPath = func(file string) (string, error) {
				if file == h || file == "total-recall" {
					return filepath.Join(home, "bin", file), nil
				}
				return "", exec.ErrNotFound
			}
			m := byName(SetupChecks(env, time.Now()))
			cmd := "total-recall config set harness." + h + ".enabled true"
			c := m[h]
			want := h + " is installed, but harness." + h + ".enabled is false (optional); c copies the config set command"
			if !c.OK || !c.Warn || c.Text != want || c.Command != cmd || c.Block != cmd || c.CommandName != "config set command" || c.Fix != "" {
				t.Errorf("line = %+v", c)
			}
			for _, other := range []string{"crush", "opencode", "vibe"} {
				if _, ok := m[other]; ok && other != h {
					t.Errorf("line for %s, which is not installed", other)
				}
			}
		})
	}
}

// The MCP entry of Claude Code is optional like the others: without it the
// line is a warning, not a failure.
func TestSetupChecksClaudeMCPOptional(t *testing.T) {
	env, _ := setupEnv(t)
	c := byName(SetupChecks(env, time.Now()))["mcp"]
	if !c.OK || !c.Warn || c.Text != "not registered with Claude Code (optional); c copies the claude mcp add command" {
		t.Errorf("mcp = %+v", c)
	}
}

// The OpenCode entry has the shape of the config schema of OpenCode 2
// (https://opencode.ai/config.json): servers below mcp.servers, a local one
// with type and command and no other keys. The direct mcp.<name> form is
// the deprecated one of OpenCode 1.
func TestMCPBlockOpenCodeSchema(t *testing.T) {
	block, _ := MCPBlock("opencode", "total-recall")
	var doc map[string]map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(block), &doc); err != nil {
		t.Fatal(err)
	}
	s := doc["mcp"]["servers"][MCPServerName]
	if len(doc) != 1 || len(doc["mcp"]) != 1 || len(s) != 2 || s["type"] != "local" {
		t.Fatalf("block = %s", block)
	}
	if got := fmt.Sprint(s["command"]); got != "[total-recall mcp]" {
		t.Errorf("command = %s", got)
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
