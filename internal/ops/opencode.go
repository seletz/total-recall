package ops

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OpenCodePluginMarker is in the first line of the plugin OpenCodePlugin
// writes: it tells our plugin from others (setup checks).
const OpenCodePluginMarker = "total-recall plugin for OpenCode"

// OpenCodePluginPath is where OpenCode loads the plugin from for every
// project: plugins/total-recall.js in its configuration directory,
// $XDG_CONFIG_HOME/opencode, else ~/.config/opencode (also on macOS).
func OpenCodePluginPath() string {
	home, _ := os.UserHomeDir()
	return openCodePluginPath(os.Getenv, home)
}

func openCodePluginPath(getenv func(string) string, home string) string {
	dir := getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "opencode", "plugins", "total-recall.js")
}

// openCodePlugin is the OpenCode plugin that archives sessions; BIN and DB
// are filled in by OpenCodePlugin.
const openCodePlugin = `// ` + OpenCodePluginMarker + `, written by
//   total-recall hooks print --harness opencode
// Put it into ~/.config/opencode/plugins/total-recall.js.
//
// It archives OpenCode's sessions with total-recall: at start everything
// (and a backup when the last one is older than a day), after every turn
// OpenCode's database. It never blocks OpenCode: it starts total-recall in
// the background and does not wait; errors only go to OpenCode's log, and
// total-recall logs its own next to its archive.
import { spawn } from "node:child_process"
import { homedir } from "node:os"
import { join } from "node:path"

const BIN = %BIN%
const DB = home(%DB%)
const EVENTS = ["session.execution.succeeded", "session.execution.failed", "session.execution.interrupted"]

// home expands a leading ~/ with the home directory of OpenCode.
function home(p) {
  return p.startsWith("~/") ? join(homedir(), p.slice(2)) : p
}

function run(args, payload) {
  try {
    const child = spawn(BIN, args, { detached: true, stdio: [payload === undefined ? "ignore" : "pipe", "ignore", "ignore"] })
    child.on("error", (err) => console.error("total-recall: " + err.message))
    if (payload !== undefined) {
      child.stdin.on("error", () => {})
      child.stdin.end(JSON.stringify(payload))
    }
    child.unref()
  } catch (err) {
    console.error("total-recall: " + (err && err.message ? err.message : err))
  }
}

function ingest(event, sessionID) {
  run(["ingest", "--hook", "--detach"], { hook_event_name: event, session_id: sessionID || "", transcript_path: DB })
}

export default {
  id: "total-recall",
  setup: (ctx) => {
    ingest("SessionStart")
    run(["backup", "--if-older", "24h", "--detach"])
    const abort = new AbortController()
    let timer
    let last = ""
    // At most one run per two seconds: turns that end close together
    // (subagents) are read by the same run.
    const schedule = (sessionID) => {
      last = sessionID || last
      if (timer) return
      timer = setTimeout(() => {
        timer = undefined
        ingest("Stop", last)
      }, 2000)
    }
    ;(async () => {
      try {
        for await (const event of ctx.event.subscribe({ types: EVENTS, signal: abort.signal })) {
          if (EVENTS.includes(event.type)) schedule(event.data && event.data.sessionID)
        }
      } catch (err) {
        if (!abort.signal.aborted) console.error("total-recall: " + (err && err.message ? err.message : err))
      }
    })()
    return () => {
      abort.abort()
      if (timer) {
        clearTimeout(timer)
        ingest("Stop", last)
      }
    }
  },
}
`

// OpenCodePlugin returns the OpenCode plugin (JavaScript) that runs
// binary to archive the sessions in db: OpenCode has no shell hooks, a
// plugin replaces them. A db starting with "~/" is expanded by the plugin
// with OpenCode's home directory, so the same plugin serves every machine
// (callers pass the path through tildeHome). It sends ingest --hook the hook JSON with db as
// transcript_path ("SessionStart" when OpenCode starts, "Stop" after
// turns), so the OpenCode adapter reads its database.
func OpenCodePlugin(binary, db string) string {
	return strings.NewReplacer("%BIN%", jsString(binary), "%DB%", jsString(db)).Replace(openCodePlugin)
}

// jsString is s as a JavaScript string literal.
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// openCodePluginCheck reports whether OpenCode loads our plugin
// (OpenCodePluginPath) and whether it names the configured database; the
// line carries the plugin to copy.
func openCodePluginCheck(opts SetupEnv) Check {
	tilde := func(p string) string { return tildeHome(p, opts.Home) }
	path := openCodePluginPath(opts.Getenv, opts.Home)
	db := opts.Config.Harness.OpenCode.DB
	c := Check{Name: "plugin opencode", Block: OpenCodePlugin("total-recall", tildeHome(db, opts.Home)),
		BlockTitle: "plugin for " + tilde(path) + " (opencode)"}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.Text = tilde(path) + " not found; save the plugin there (c copies it)"
	case err != nil:
		c.Text = tilde(path) + ": " + err.Error()
	case !strings.Contains(string(b), OpenCodePluginMarker):
		c.Text = tilde(path) + " is not the total-recall plugin; replace it (c copies it)"
	case !strings.Contains(string(b), "const DB = home("+jsString(tildeHome(db, opts.Home))+")\n") &&
		!strings.Contains(string(b), "const DB = home("+jsString(db)+")\n"):
		c.Text = tilde(path) + " names another database; write it again (c copies it)"
	default:
		c.OK, c.Text = true, tilde(path)+": after every turn"
	}
	return c
}

// openCodeDataCheck reports whether OpenCode's database exists; OpenCode
// creates it with its first session.
func openCodeDataCheck(opts SetupEnv) Check {
	tilde := func(p string) string { return tildeHome(p, opts.Home) }
	db := opts.Config.Harness.OpenCode.DB
	c := Check{Name: "data opencode"}
	fi, err := os.Stat(db)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.OK, c.Warn, c.Text = true, true, tilde(db)+" not found yet (OpenCode creates it with its first session); is OpenCode installed and db right?"
	case err != nil:
		c.Text = tilde(db) + ": " + err.Error()
	case !fi.Mode().IsRegular():
		c.Text = tilde(db) + " is not a file"
	default:
		c.OK, c.Text = true, tilde(db)
	}
	return c
}
