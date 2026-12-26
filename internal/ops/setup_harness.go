package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/seletz/total-recall/internal/harness/crush"
)

// harnessPart selects which setup lines of the other harnesses
// setupHarnessChecks returns: the hook-up (after the Claude hooks) or the
// data the harness writes (after the Claude transcripts).
type harnessPart int

const (
	harnessHooks harnessPart = iota
	harnessData
)

// notEnabledChecks are the lines of the harnesses that are installed (their
// program is on PATH) but not enabled, so that their sessions are not
// archived: a warning, as using them with total-recall is optional.
func notEnabledChecks(opts SetupEnv) []Check {
	h := opts.Config.Harness
	var out []Check
	for _, x := range []struct {
		name    string
		enabled bool
	}{{"crush", h.Crush.Enabled}, {"opencode", h.OpenCode.Enabled}, {"vibe", h.Vibe.Enabled}} {
		if x.enabled {
			continue
		}
		if _, err := opts.LookPath(x.name); err != nil {
			continue
		}
		cmd := "total-recall config set harness." + x.name + ".enabled true"
		out = append(out, Check{Name: x.name, OK: true, Warn: true,
			Text:    x.name + " is installed, but harness." + x.name + ".enabled is false (optional); c copies the config set command",
			Command: cmd, CommandName: "config set command", Block: cmd, BlockTitle: "enable " + x.name})
	}
	return out
}

// setupHarnessChecks returns the setup lines of every enabled harness
// besides Claude Code (#454): whether it calls total-recall, and whether its
// data is where the configuration says. Each harness adds its lines here;
// the order is that of the harnesses in internal/ops (Adapters).
func setupHarnessChecks(opts SetupEnv, part harnessPart) []Check {
	cfg := opts.Config
	var out []Check
	if cfg.Harness.Crush.Enabled {
		switch part {
		case harnessHooks:
			out = append(out, crushHooksCheck(opts))
		case harnessData:
			out = append(out, crushDataCheck(opts))
		}
	}
	if cfg.Harness.OpenCode.Enabled {
		switch part {
		case harnessHooks:
			out = append(out, openCodePluginCheck(opts))
		case harnessData:
			out = append(out, openCodeDataCheck(opts))
		}
	}
	// Cowork runs no hooks: only its data has a line.
	if cfg.Harness.Cowork.Enabled && part == harnessData {
		out = append(out, coworkDataCheck(opts))
	}
	if cfg.Harness.Vibe.Enabled {
		switch part {
		case harnessHooks:
			out = append(out, vibeHooksChecks(opts)...)
		case harnessData:
			out = append(out, vibeDataCheck(opts))
		}
	}
	return out
}

// jsonBlock is v as indented JSON, the form the blocks are copied in.
func jsonBlock(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// CrushHookEvents are the Crush events that must run total-recall (see
// CrushHooks); SessionEnd also runs the backup.
var CrushHookEvents = []string{"SessionStart", "TurnEnd", "SessionEnd"}

// CrushConfigDir is Crush's global configuration directory, as Crush
// resolves it: $CRUSH_GLOBAL_CONFIG, else $XDG_CONFIG_HOME/crush, else
// ~/.config/crush.
func CrushConfigDir(home string, getenv func(string) string) string {
	if d := getenv("CRUSH_GLOBAL_CONFIG"); d != "" {
		return d
	}
	if d := getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "crush")
	}
	return filepath.Join(home, ".config", "crush")
}

// crushHooksCheck looks for the total-recall hooks in Crush's global
// configuration. Crush merges crush.json and the shell config crushrc of
// that directory, so the hooks may be in either or split over both. A
// crushrc alone gets the hook lines in its own syntax as the block, else
// the crush.json block.
func crushHooksCheck(opts SetupEnv) Check {
	tilde := func(p string) string { return tildeHome(p, opts.Home) }
	dir := CrushConfigDir(opts.Home, opts.Getenv)
	jsonPath, rcPath := filepath.Join(dir, "crush.json"), filepath.Join(dir, "crushrc")
	fromJSON, jerr := crushJSONHooks(jsonPath)
	fromRC, rerr := crushRCHooks(rcPath)
	hasJSON, hasRC := !errors.Is(jerr, fs.ErrNotExist), !errors.Is(rerr, fs.ErrNotExist)

	c := Check{Name: "hooks crush", Block: jsonBlock(CrushHooks("total-recall")),
		BlockTitle: "hook block for " + tilde(jsonPath) + " (crush)"}
	what, add := "the hook block (c copies it)", "add"
	if hasRC && !hasJSON {
		c.Block, c.BlockTitle = CrushRCHooks("total-recall"), "hook lines for "+tilde(rcPath)+" (crush)"
		what = "the hook lines (c copies them)"
	}
	var where string
	switch {
	case hasJSON && hasRC:
		where = tilde(jsonPath) + " + crushrc"
	case hasRC:
		where = tilde(rcPath)
	default:
		where = tilde(jsonPath)
	}
	switch {
	case !hasJSON && !hasRC:
		c.Text = tilde(jsonPath) + " not found; " + add + " " + what
		return c
	case hasJSON && jerr != nil:
		c.Text = tilde(jsonPath) + ": " + jerr.Error()
		return c
	case hasRC && rerr != nil:
		c.Text = tilde(rcPath) + ": " + rerr.Error()
		return c
	}
	present := map[string]bool{}
	for _, m := range []map[string]bool{fromJSON, fromRC} {
		for ev, ok := range m {
			present[ev] = present[ev] || ok
		}
	}
	var missing []string
	for _, ev := range CrushHookEvents {
		if !present[ev] {
			missing = append(missing, ev)
		}
	}
	if len(missing) == 0 {
		c.OK, c.Text = true, where+": "+strings.Join(CrushHookEvents, ", ")
	} else {
		c.Text = where + " lacks " + strings.Join(missing, ", ") + "; " + add + " " + what
	}
	return c
}

// crushEvent folds an event name the way Crush does (case-insensitive,
// underscores ignored: session_start, SESSIONSTART) to its canonical form
// among CrushHookEvents; other events stay as they are.
func crushEvent(name string) string {
	fold := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
	for _, ev := range CrushHookEvents {
		if fold(ev) == fold(name) {
			return ev
		}
	}
	return name
}

// CrushRCHooks are the hook lines of CrushHooks in the syntax of Crush's
// shell config crushrc (hook add <event> --command '…').
func CrushRCHooks(binary string) string {
	ingest := "total-recall ingest --hook --detach"
	backup := "total-recall backup --if-older 24h --detach"
	if binary != "total-recall" {
		ingest = binary + " ingest --hook --detach"
		backup = binary + " backup --if-older 24h --detach"
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	lines := []string{
		"# total-recall: archive the sessions (total-recall hooks print --harness crush --crushrc)",
		"hook add SessionStart --command " + q(ingest),
		"hook add TurnEnd --command " + q(ingest),
		"hook add SessionEnd --command " + q(ingest),
		"hook add SessionEnd --command " + q(backup),
	}
	return strings.Join(lines, "\n")
}

// hookCommands reduces the commands per event to the events that run
// total-recall: ingest on every event, the backup too on the event end.
func hookCommands(cmds map[string][]string, end string) map[string]bool {
	out := map[string]bool{}
	for ev, list := range cmds {
		ingest, backup := false, false
		for _, cmd := range list {
			if strings.Contains(cmd, "total-recall") && strings.Contains(cmd, "ingest --hook") {
				ingest = true
			}
			if strings.Contains(cmd, "total-recall") && strings.Contains(cmd, "backup") {
				backup = true
			}
		}
		out[ev] = ingest && (ev != end || backup)
	}
	return out
}

// crushJSONHooks reads the "hooks" key of a crush.json: per event a list
// of {"command": …}.
func crushJSONHooks(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s struct {
		Hooks map[string][]struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	cmds := map[string][]string{}
	for ev, hs := range s.Hooks {
		for _, h := range hs {
			cmds[crushEvent(ev)] = append(cmds[crushEvent(ev)], h.Command)
		}
	}
	return hookCommands(cmds, "SessionEnd"), nil
}

// crushRCHooks reads the hook lines of a crushrc: "hook add EVENT …
// --command '…'", continued over lines ending in a backslash.
func crushRCHooks(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(b), "\\\n", " ")
	cmds := map[string][]string{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] != "hook" || f[1] != "add" {
			continue
		}
		cmds[crushEvent(f[2])] = append(cmds[crushEvent(f[2])], strings.Join(f[3:], " "))
	}
	return hookCommands(cmds, "SessionEnd"), nil
}

// crushDataCheck reports Crush's projects: projects.json in the data
// directory and how many of its projects have a database.
func crushDataCheck(opts SetupEnv) Check {
	tilde := func(p string) string { return tildeHome(p, opts.Home) }
	dir := opts.Config.Harness.Crush.DataDir
	path := filepath.Join(dir, "projects.json")
	c := Check{Name: "data crush"}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if fi, serr := os.Stat(dir); serr == nil && fi.IsDir() {
			c.OK, c.Warn, c.Text = true, true, tilde(dir)+": no projects yet (Crush lists a project after its first session)"
		} else {
			c.OK, c.Warn, c.Text = true, true, tilde(dir)+": no projects yet; is Crush installed and data_dir right?"
		}
		return c
	case err != nil:
		c.Text = tilde(path) + ": " + err.Error()
		return c
	}
	var list struct {
		Projects []struct {
			DataDir string `json:"data_dir"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		c.Text = tilde(path) + ": invalid JSON"
		return c
	}
	dbs := 0
	for _, p := range list.Projects {
		if fi, err := os.Stat(filepath.Join(p.DataDir, crush.DBName)); err == nil && fi.Mode().IsRegular() {
			dbs++
		}
	}
	c.OK, c.Text = true, fmt.Sprintf("%s: %s, %s", tilde(path), plural(len(list.Projects), "project"), plural(dbs, "database"))
	if dbs == 0 {
		c.Warn = true
	}
	return c
}
