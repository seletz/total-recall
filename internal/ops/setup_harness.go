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

// setupHarnessChecks returns the setup lines of every enabled harness
// besides Claude Code (#454): whether it calls total-recall, and whether its
// data is where the configuration says. Each harness adds its lines here;
// the order is that of the harnesses in internal/ops (Adapters).
//
// OpenCode (#431) hooks in here too: its line checks the plugin
// (OpenCodePluginPath, OpenCodePluginMarker, OpenCodePlugin) and is added
// by the change that wires the OpenCode adapter in.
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
// configuration: crush.json, else the shell config crushrc next to it.
func crushHooksCheck(opts SetupEnv) Check {
	tilde := func(p string) string { return tildeHome(p, opts.Home) }
	dir := CrushConfigDir(opts.Home, opts.Getenv)
	jsonPath, rcPath := filepath.Join(dir, "crush.json"), filepath.Join(dir, "crushrc")
	c := Check{Name: "hooks crush", Block: jsonBlock(CrushHooks("total-recall")),
		BlockTitle: "hook block for " + tilde(jsonPath) + " (crush)"}
	path := jsonPath
	present, err := crushJSONHooks(jsonPath)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !allPresent(present, CrushHookEvents) {
		if rc, rerr := crushRCHooks(rcPath); rerr == nil && allPresent(rc, CrushHookEvents) {
			present, err, path = rc, nil, rcPath
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.Text = tilde(jsonPath) + " not found; add the hook block (c copies it)"
	case err != nil:
		c.Text = tilde(jsonPath) + ": " + err.Error()
	default:
		var missing []string
		for _, ev := range CrushHookEvents {
			if !present[ev] {
				missing = append(missing, ev)
			}
		}
		if len(missing) == 0 {
			c.OK, c.Text = true, tilde(path)+": "+strings.Join(CrushHookEvents, ", ")
		} else {
			c.Text = tilde(path) + " lacks " + strings.Join(missing, ", ") + "; add the hook block (c copies it)"
		}
	}
	return c
}

func allPresent(m map[string]bool, events []string) bool {
	for _, ev := range events {
		if !m[ev] {
			return false
		}
	}
	return true
}

// hookCommands reduces the commands per event to the events that run
// total-recall: ingest on every event, the backup too on SessionEnd.
func hookCommands(cmds map[string][]string) map[string]bool {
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
		out[ev] = ingest && (ev != "SessionEnd" || backup)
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
			cmds[ev] = append(cmds[ev], h.Command)
		}
	}
	return hookCommands(cmds), nil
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
		cmds[f[2]] = append(cmds[f[2]], strings.Join(f[3:], " "))
	}
	return hookCommands(cmds), nil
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
