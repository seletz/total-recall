package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/seletz/total-recall/internal/harness/vibe"
)

// vibeHookEvents are the Vibe events that must run total-recall (see
// VibeHooks), each with the value its match is held against: a hook that
// does not select it misses the event.
var vibeHookEvents = []struct{ name, value string }{
	{"session_start", "startup"},
	{"notification", "turn_completed"},
	{vibeEndEvent, "exit"},
}

// vibeEndEvent is the event that also runs the backup.
const vibeEndEvent = "session_end"

// VibeHooks returns the entries for Vibe's hooks.toml (global
// $VIBE_HOME/hooks.toml) that run binary: session_start reads everything,
// notification the session after every turn, session_end that and a backup.
// post_agent would be too early, the turn is not in the session's files yet.
func VibeHooks(binary string) string {
	ingest, backup := binary+" ingest --hook --detach", binary+" backup --if-older 24h --detach"
	var b strings.Builder
	b.WriteString("# total-recall: archive the sessions (total-recall hooks print --harness vibe)")
	for _, h := range []struct{ name, event, match, command string }{
		{"total-recall-start", "session_start", "", ingest},
		{"total-recall-turn", "notification", "turn_completed", ingest},
		{"total-recall-end", vibeEndEvent, "", ingest},
		{"total-recall-backup", vibeEndEvent, "", backup},
	} {
		// A JSON string is a TOML basic string.
		fmt.Fprintf(&b, "\n[[hooks]]\nname = %s\ntype = %s\n", jsString(h.name), jsString(h.event))
		if h.match != "" {
			fmt.Fprintf(&b, "match = %s\n", jsString(h.match))
		}
		fmt.Fprintf(&b, "command = %s\n", jsString(h.command))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// vibeHooksChecks are the lines "hooks vibe", one per home: whether its
// hooks.toml runs total-recall. As with the accounts of Claude Code, a
// further home without the hooks is a warning.
func vibeHooksChecks(opts SetupEnv) []Check {
	var out []Check
	for i, home := range opts.Config.Harness.Vibe.Homes {
		file := filepath.Join(home, "hooks.toml")
		shown := tildeHome(file, opts.Home)
		c := Check{Name: "hooks vibe", Block: VibeHooks("total-recall"), BlockTitle: "hook block for " + shown + " (vibe)"}
		advice := "; add the hook block (c copies it)"
		if i > 0 {
			c.Name = fmt.Sprintf("hooks vibe %d", i+1)
			c.OK, c.Warn = true, true
			advice = "; its sessions arrive with ingest --all (c copies the hook block)"
		}
		present, err := vibeHooksIn(file)
		var events, missing []string
		for _, ev := range vibeHookEvents {
			events = append(events, ev.name)
			if !present[ev.name] {
				missing = append(missing, ev.name)
			}
		}
		switch {
		case errors.Is(err, fs.ErrNotExist):
			c.Text = shown + " not found" + advice
		case err != nil:
			c.OK, c.Warn, c.Text = false, false, shown+": "+err.Error()
		case len(missing) > 0:
			c.Text = shown + " lacks " + strings.Join(missing, ", ") + advice
		default:
			c.OK, c.Warn, c.Text = true, false, shown+": "+strings.Join(events, ", ")
		}
		out = append(out, c)
	}
	return out
}

// vibeHooksIn reads a hooks.toml and reports which events run total-recall.
// Like Vibe it skips an entry without a name and a second one of the same
// name.
func vibeHooksIn(file string) (map[string]bool, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Hooks []map[string]any `toml:"hooks"`
	}
	if err := toml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("invalid TOML: %w", err)
	}
	seen := map[string]bool{}
	cmds := map[string][]string{}
	for _, h := range doc.Hooks {
		name, _ := h["name"].(string)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		for _, ev := range vibeHookEvents {
			if command, _ := h["command"].(string); h["type"] == ev.name && vibeMatch(h["match"], ev.value) {
				cmds[ev.name] = append(cmds[ev.name], command)
			}
		}
	}
	return hookCommands(cmds, vibeEndEvent), nil
}

// vibeMatch reports whether the match of a hook selects value, in Vibe's
// dialect: none selects everything, else a glob or "re:" and a regular
// expression, both for the whole value and in any case.
func vibeMatch(match any, value string) bool {
	if match == nil {
		return true
	}
	m, _ := match.(string)
	if expr, ok := strings.CutPrefix(m, "re:"); ok {
		re, err := regexp.Compile("(?i)^(?:" + expr + ")$")
		return err == nil && re.MatchString(value)
	}
	ok, err := path.Match(strings.ToLower(m), value)
	return err == nil && ok
}

// vibeDataCheck is the line "data vibe": the homes and how many sessions
// and subagents Vibe has saved there (or in its save_dir).
func vibeDataCheck(opts SetupEnv) Check {
	c := Check{Name: "data vibe", OK: true}
	homes := opts.Config.Harness.Vibe.Homes
	shown := make([]string, len(homes))
	missing := 0
	for i, home := range homes {
		shown[i] = tildeHome(home, opts.Home)
		if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
			missing++
			if len(homes) > 1 {
				shown[i] += " (missing)"
			}
		}
	}
	where := strings.Join(shown, ", ")
	srcs, err := vibe.New(homes).Sources()
	subagents := 0
	for _, s := range srcs {
		if vibe.IsSubagent(s) {
			subagents++
		}
	}
	switch {
	case err != nil:
		c.OK, c.Text = false, where+": "+err.Error()
	case len(srcs) == 0 && missing == len(homes):
		c.Warn, c.Text = true, where+" not found; is Vibe installed and homes right?"
	case len(srcs) == 0:
		c.Warn, c.Text = true, where+": no sessions yet"
	default:
		c.Warn = missing > 0
		c.Text = fmt.Sprintf("%s: %s, %s", where, plural(len(srcs)-subagents, "session"), plural(subagents, "subagent"))
	}
	return c
}
