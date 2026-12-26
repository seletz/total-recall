package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// MCPHarnesses are the harnesses `mcp print` knows.
var MCPHarnesses = []string{"claude", "crush", "opencode", "vibe"}

// MCPBlock returns the entry that registers `binary mcp` in the
// configuration file of harness: JSON for Claude Code (.mcp.json), Crush
// (crush.json) and OpenCode (opencode.json), TOML for Vibe (config.toml).
// args are further arguments of `mcp`, those that lock the server.
// ok is false for an unknown harness.
func MCPBlock(harness, binary string, args ...string) (block string, ok bool) {
	argv := append([]string{"mcp"}, args...)
	switch harness {
	case "claude":
		return jsonBlock(ClaudeMCPConfig(binary, args...)), true
	case "crush":
		return jsonBlock(map[string]any{"mcp": map[string]any{MCPServerName: ClaudeMCPServer(binary, args...)}}), true
	case "opencode":
		entry := struct {
			Type    string   `json:"type"`
			Command []string `json:"command"`
		}{"local", append([]string{binary}, argv...)}
		return jsonBlock(map[string]any{"mcp": map[string]any{"servers": map[string]any{MCPServerName: entry}}}), true
	case "vibe":
		// A JSON string is a TOML basic string.
		quoted := make([]string, len(argv))
		for i, a := range argv {
			quoted[i] = jsString(a)
		}
		return fmt.Sprintf("[[mcp_servers]]\nname = %s\ntransport = \"stdio\"\ncommand = %s\nargs = [%s]",
			jsString(MCPServerName), jsString(binary), strings.Join(quoted, ", ")), true
	}
	return "", false
}

// MCPAddCommand returns the line that registers the server with harness: a
// shell command, for Crush a line of its shell config crushrc. With args (a
// locked server) it registers it for the current project only. ok is false
// for an unknown harness, and for Vibe with args: `vibe mcp add` writes the
// user config only, which would lock every project.
func MCPAddCommand(harness, binary string, args ...string) (line string, ok bool) {
	b := shellWord(binary)
	words := []string{"mcp"}
	for _, a := range args {
		words = append(words, shellWord(a))
	}
	switch harness {
	case "claude":
		return ClaudeMCPAddCommand(binary, args...), true
	case "crush":
		return "mcp add " + MCPServerName + " --command " + b + " --args " + strings.Join(words, " --args "), true
	case "opencode":
		scope := " --global"
		if len(args) > 0 {
			scope = "" // the project's opencode.json
		}
		return "opencode mcp add " + MCPServerName + scope + " -- " + b + " " + strings.Join(words, " "), true
	case "vibe":
		if len(args) > 0 {
			return "", false
		}
		return "vibe mcp add " + MCPServerName + " --transport stdio --command " + b + " --arg mcp", true
	}
	return "", false
}

// mcpEntry is one MCP server as a harness configures it.
type mcpEntry struct {
	command  string
	args     []string
	disabled bool
}

// ours reports whether the entry runs `total-recall … mcp`.
func (e mcpEntry) ours() bool {
	return filepath.Base(e.command) == "total-recall" && slices.Contains(e.args, "mcp")
}

// mcpFile is a configuration file and how to read its MCP servers.
type mcpFile struct {
	path string
	read func([]byte) []mcpEntry
}

// findMCP returns the first file with a total-recall entry. Of several
// entries of a file an enabled one wins. It reads nothing else from the
// files; a missing or invalid file has no entry.
func findMCP(files []mcpFile, opts SetupEnv) (where, hint string) {
	for _, f := range files {
		b, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		var found *mcpEntry
		for _, e := range f.read(b) {
			if e.ours() && (found == nil || found.disabled && !e.disabled) {
				found = &e
			}
		}
		if found == nil {
			continue
		}
		if found.disabled {
			return f.path, "but disabled"
		}
		// A bare command resolves through PATH.
		cmd := found.command
		if !strings.ContainsRune(cmd, filepath.Separator) {
			if cmd, err = opts.LookPath(cmd); err != nil {
				return f.path, "command not found on PATH"
			}
		}
		if _, err := os.Stat(cmd); err != nil {
			return f.path, "command " + tildeHome(cmd, opts.Home) + " does not exist"
		}
		return f.path, ""
	}
	return "", ""
}

// claudeMCPEntries reads the "mcpServers" object of Claude Code.
func claudeMCPEntries(b []byte) []mcpEntry {
	var doc struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	var out []mcpEntry
	for _, s := range doc.MCPServers {
		out = append(out, mcpEntry{command: s.Command, args: s.Args})
	}
	return out
}

// crushJSONMCPEntries reads the "mcp" object of a crush.json.
func crushJSONMCPEntries(b []byte) []mcpEntry {
	var doc struct {
		MCP map[string]struct {
			Command  string   `json:"command"`
			Args     []string `json:"args"`
			Disabled bool     `json:"disabled"`
		} `json:"mcp"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	var out []mcpEntry
	for _, s := range doc.MCP {
		out = append(out, mcpEntry{s.Command, s.Args, s.Disabled})
	}
	return out
}

// crushRCMCPEntries reads the "mcp add NAME --command C --args A" lines of a
// crushrc, continued over lines ending in a backslash.
func crushRCMCPEntries(b []byte) []mcpEntry {
	var out []mcpEntry
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\\\n", " "), "\n") {
		w := shellFields(line)
		if len(w) < 3 || w[0] != "mcp" || w[1] != "add" {
			continue
		}
		var e mcpEntry
		for i := 3; i+1 < len(w); i++ {
			switch w[i] {
			case "--command":
				e.command = w[i+1]
			case "--args":
				e.args = append(e.args, w[i+1])
			case "--disabled":
				e.disabled = w[i+1] == "true"
			}
		}
		out = append(out, e)
	}
	return out
}

// shellFields splits a line into words as a shell does, as far as the
// lines of a crushrc need it: quotes, backslashes and comments.
func shellFields(line string) []string {
	var out []string
	var word strings.Builder
	var quote rune
	in, escaped := false, false
	end := func() {
		if in {
			out = append(out, word.String())
			word.Reset()
			in = false
		}
	}
	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, in = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\t':
			end()
		case r == '#' && !in:
			return out
		default:
			word.WriteRune(r)
			in = true
		}
	}
	end()
	return out
}

// openCodeMCPEntries reads the MCP servers of an opencode.json(c): under
// "mcp.servers" (OpenCode 2), or directly under "mcp" (OpenCode 1).
func openCodeMCPEntries(b []byte) []mcpEntry {
	var doc struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if json.Unmarshal(stripJSONC(b), &doc) != nil {
		return nil
	}
	servers := doc.MCP
	if raw, ok := doc.MCP["servers"]; ok {
		servers = nil
		if json.Unmarshal(raw, &servers) != nil {
			return nil
		}
	}
	var out []mcpEntry
	for _, raw := range servers {
		var s struct {
			Command  []string `json:"command"`
			Disabled bool     `json:"disabled"`
			Enabled  *bool    `json:"enabled"`
		}
		if json.Unmarshal(raw, &s) != nil || len(s.Command) == 0 {
			continue
		}
		out = append(out, mcpEntry{s.Command[0], s.Command[1:], s.Disabled || s.Enabled != nil && !*s.Enabled})
	}
	return out
}

// stripJSONC makes JSON of JSONC: comments and commas before a closing
// bracket are dropped, strings stay as they are.
func stripJSONC(b []byte) []byte {
	out := make([]byte, 0, len(b))
	comma := -1 // position of a comma nothing but space has followed
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			j := i + 1
			for j < len(b) && b[j] != '"' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			out = append(out, b[i:min(j+1, len(b))]...)
			i, comma = j, -1
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			out = append(out, '\n')
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += 2 + end + 1
			out = append(out, ' ')
		default:
			switch c {
			case ',':
				comma = len(out)
			case '}', ']':
				if comma >= 0 {
					out[comma] = ' '
				}
				comma = -1
			case ' ', '\t', '\r', '\n':
			default:
				comma = -1
			}
			out = append(out, c)
		}
	}
	return out
}

// vibeMCPEntries reads the [[mcp_servers]] tables of a Vibe config.toml.
func vibeMCPEntries(b []byte) []mcpEntry {
	var doc struct {
		Servers []map[string]any `toml:"mcp_servers"`
	}
	if toml.Unmarshal(b, &doc) != nil {
		return nil
	}
	var out []mcpEntry
	for _, s := range doc.Servers {
		e := mcpEntry{}
		// command is a string or a list with the first arguments.
		switch c := s["command"].(type) {
		case string:
			e.command = c
		case []any:
			for i, v := range c {
				if str, _ := v.(string); i == 0 {
					e.command = str
				} else {
					e.args = append(e.args, str)
				}
			}
		}
		args, _ := s["args"].([]any)
		for _, v := range args {
			str, _ := v.(string)
			e.args = append(e.args, str)
		}
		e.disabled, _ = s["disabled"].(bool)
		out = append(out, e)
	}
	return out
}

// claudeMCPCheck is the line "mcp": the entry of Claude Code.
func claudeMCPCheck(opts SetupEnv) Check {
	files := []mcpFile{{opts.ClaudeJSON, claudeMCPEntries}}
	if opts.ProjectDir != "" {
		files = append(files, mcpFile{filepath.Join(opts.ProjectDir, ".mcp.json"), claudeMCPEntries})
	}
	c := mcpCheck("mcp", "claude", "claude mcp add command", "Claude Code", ".mcp.json", files, opts)
	return optionalMCP(c, "Claude Code")
}

// optionalMCP makes a line without an entry a warning: MCP is optional.
func optionalMCP(c Check, product string) Check {
	if !c.OK {
		c.OK, c.Warn, c.Text = true, true, "not registered with "+product+" (optional); c copies the "+c.CommandName
	}
	return c
}

// mcpCheck builds the line of one harness: whether one of files registers
// total-recall, and the command and entry to do it by hand.
func mcpCheck(name, harness, commandName, product, blockFile string, files []mcpFile, opts SetupEnv) Check {
	command, _ := MCPAddCommand(harness, "total-recall")
	block, _ := MCPBlock(harness, "total-recall")
	c := Check{Name: name, MCP: true, Command: command, CommandName: commandName,
		Block:      command + "\n\nor in " + blockFile + ":\n" + block,
		BlockTitle: "MCP server entry for " + product + ", nothing is written"}
	if where, hint := findMCP(files, opts); where != "" {
		c.OK, c.Text = true, tildeHome(where, opts.Home)+": total-recall mcp"
		if hint != "" {
			c.Warn, c.Text = true, c.Text+", "+hint
		}
	}
	return c
}

// harnessMCPChecks are the lines "mcp <harness>" of the enabled harnesses
// besides Claude Code.
func harnessMCPChecks(opts SetupEnv) []Check {
	cfg := opts.Config
	var out []Check
	add := func(harness, commandName, product, blockFile string, files []mcpFile) {
		c := mcpCheck("mcp "+harness, harness, commandName, product, tildeHome(blockFile, opts.Home), files, opts)
		out = append(out, optionalMCP(c, product))
	}
	project := func(read func([]byte) []mcpEntry, names ...string) []mcpFile {
		var files []mcpFile
		for _, n := range names {
			if opts.ProjectDir != "" {
				files = append(files, mcpFile{filepath.Join(opts.ProjectDir, filepath.FromSlash(n)), read})
			}
		}
		return files
	}
	if cfg.Harness.Crush.Enabled {
		dir := CrushConfigDir(opts.Home, opts.Getenv)
		files := []mcpFile{
			{filepath.Join(dir, "crush.json"), crushJSONMCPEntries},
			{filepath.Join(dir, "crushrc"), crushRCMCPEntries},
		}
		files = append(files, project(crushJSONMCPEntries, "crush.json", ".crush.json")...)
		files = append(files, project(crushRCMCPEntries, "crushrc", ".crushrc")...)
		add("crush", "mcp add line for crushrc", "Crush", filepath.Join(dir, "crush.json"), files)
	}
	if cfg.Harness.OpenCode.Enabled {
		dir := filepath.Dir(filepath.Dir(openCodePluginPath(opts.Getenv, opts.Home)))
		files := []mcpFile{
			{filepath.Join(dir, "opencode.json"), openCodeMCPEntries},
			{filepath.Join(dir, "opencode.jsonc"), openCodeMCPEntries},
		}
		files = append(files, project(openCodeMCPEntries, "opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc")...)
		add("opencode", "opencode mcp add command", "OpenCode", filepath.Join(dir, "opencode.json"), files)
	}
	if cfg.Harness.Vibe.Enabled && len(cfg.Harness.Vibe.Homes) > 0 {
		var files []mcpFile
		for _, home := range cfg.Harness.Vibe.Homes {
			files = append(files, mcpFile{filepath.Join(home, "config.toml"), vibeMCPEntries})
			fragments, _ := filepath.Glob(filepath.Join(home, "config.d", "*.toml"))
			for _, f := range fragments {
				files = append(files, mcpFile{f, vibeMCPEntries})
			}
		}
		files = append(files, project(vibeMCPEntries, ".vibe/config.toml")...)
		add("vibe", "vibe mcp add command", "Vibe", filepath.Join(cfg.Harness.Vibe.Homes[0], "config.toml"), files)
	}
	return out
}

// skillChecks are the lines "skill" (Claude Code) and "skill <harness>" of
// the enabled harnesses: whether each finds the total-recall skill in one of
// the user directories its documentation names. Only the presence of the
// file counts, and the skill is optional: without it the line is a warning.
func skillChecks(opts SetupEnv) []Check {
	h := opts.Config.Harness
	config := opts.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(opts.Home, ".config")
	}
	agents := filepath.Join(opts.Home, ".agents", "skills")
	claudeSkills := filepath.Join(opts.Home, ".claude", "skills")

	var out []Check
	// add appends the line name; dirs are where the harness looks, install
	// the one of them the commands write to.
	add := func(name, product, install string, dirs ...string) {
		dir := shellDir(filepath.Join(install, "total-recall"), opts.Home)
		cmd := "mkdir -p " + dir + "\ntotal-recall llm --skill > " + dir + "/SKILL.md"
		c := Check{Name: name, OK: true, Command: cmd, CommandName: "skill install commands",
			Block: cmd, BlockTitle: "install the skill for " + product}
		i := slices.IndexFunc(dirs, func(d string) bool {
			fi, err := os.Stat(filepath.Join(d, "total-recall", "SKILL.md"))
			return err == nil && fi.Mode().IsRegular()
		})
		if i < 0 {
			c.Warn, c.Text = true, "not found (optional); c copies the commands to install it"
		} else {
			c.Text = tildeHome(filepath.Join(dirs[i], "total-recall", "SKILL.md"), opts.Home)
		}
		out = append(out, c)
	}
	if h.Claude.Enabled {
		dir := claudeSkills
		if d := opts.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
			dir = filepath.Join(d, "skills")
		}
		add("skill", "Claude Code", dir, dir)
	}
	if h.Crush.Enabled {
		dirs := []string{agents, claudeSkills, filepath.Join(config, "agents", "skills"), filepath.Join(config, "crush", "skills")}
		install := agents
		// CRUSH_SKILLS_DIR replaces all of Crush's global directories.
		if d := opts.Getenv("CRUSH_SKILLS_DIR"); d != "" {
			dirs, install = []string{d}, d
		}
		add("skill crush", "Crush", install, dirs...)
	}
	if h.OpenCode.Enabled {
		add("skill opencode", "OpenCode", agents, agents, claudeSkills, filepath.Join(config, "opencode", "skills"))
	}
	if h.Vibe.Enabled {
		dirs := []string{agents}
		for _, home := range h.Vibe.Homes {
			dirs = append(dirs, filepath.Join(home, "skills"))
		}
		add("skill vibe", "Vibe", agents, dirs...)
	}
	return out
}

// shellDir is dir as a shell word, below home starting with "~/".
func shellDir(dir, home string) string {
	if rest, ok := strings.CutPrefix(tildeHome(dir, home), "~/"); ok {
		return "~/" + shellWord(rest)
	}
	return shellWord(dir)
}
