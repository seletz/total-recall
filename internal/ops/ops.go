// Package ops is the wiring the write-side commands of total-recall share:
// the lock directory, opening the archive for writing under the
// maintenance lock, the ingest dependencies and the harness adapters built
// from the configuration, the hook block of Claude Code. The CLI commands
// (ingest, reindex, backup, maintenance, doctor, hooks) and the config tab
// of the TUI call the same functions, so an action started from the TUI
// behaves exactly like its command.
package ops

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/dispatch"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/harness/cowork"
	"github.com/seletz/total-recall/internal/harness/crush"
	"github.com/seletz/total-recall/internal/harness/opencode"
	"github.com/seletz/total-recall/internal/harness/vibe"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/redact"
	"github.com/seletz/total-recall/internal/store"
)

// RecommendedPageSize is the page size maintenance uses by default and
// status recommends: rows of 1 to 4 KiB waste far less overflow space in
// 16 KiB pages than in SQLite's default 4 KiB pages.
const RecommendedPageSize = 16384

// LockDir is the directory of the ingest and maintenance lock files,
// "locks" next to the database.
func LockDir(cfg *config.Config) string { return filepath.Join(filepath.Dir(cfg.DB), "locks") }

// OpenWrite opens the archive read-write and holds the shared maintenance
// lock until Close: while `maintenance` or `migrate` holds the archive, it
// fails with store.ErrMaintenance. It never migrates: an archive with an
// older schema is store.ErrSchemaOutdated unless extra has
// store.AllowOutdated (backup). It records cfg.Host as the archive's host
// (store.WithHost).
func OpenWrite(cfg *config.Config, log *logfile.Logger, extra ...store.Option) (*store.Store, error) {
	opts := append([]store.Option{store.WithLocation(cfg.Location()), store.WithHost(cfg.Host),
		store.WithLockDir(LockDir(cfg)),
		store.WithLogf(func(f string, a ...any) { log.Infof(f, a...) })}, extra...)
	return store.Open(cfg.DB, opts...)
}

// Deps builds the ingest dependencies from the configuration.
func Deps(cfg *config.Config, st *store.Store, log *logfile.Logger) (ingest.Deps, error) {
	d := ingest.Deps{
		Store:       st,
		StoreRaw:    cfg.Ingest.StoreRaw,
		RawMaxBytes: cfg.Ingest.RawMaxBytes,
		StoreBlobs:  cfg.Ingest.StoreBlobs,
		StoreMemory: cfg.Ingest.StoreMemory,
		ResolveGit:  cfg.Git.Resolve,
		LockDir:     LockDir(cfg),
		Logf:        func(f string, a ...any) { log.Infof(f, a...) },
	}
	if cfg.Redact.Enabled {
		r, err := redact.New(redact.Options{ExtraPatterns: cfg.Redact.ExtraPatterns, Allow: cfg.Redact.Allow})
		if err != nil {
			return d, err
		}
		d.Redactor = r
	}
	d.Adapters = adapters(cfg, d.Logf)
	// The tenants of the sessions (#523); a bad rule leaves the sessions
	// unassigned until it is fixed (doctor and config show it), the
	// ingest itself goes on.
	if assign, err := TenantAssigner(cfg); err != nil {
		d.Logf("tenants not assigned: %v", err)
	} else if assign != nil {
		d.Tenants = assign
	}
	d.Dispatch = dispatch.Config{Window: cfg.Harness.Claude.Actors.PromptWindow.Duration, Commands: cfg.Harness.Claude.Actors.PromptCommands, SpawnCommands: cfg.Harness.Claude.Actors.SpawnCommands}
	if d.Dispatch.Window == 0 {
		d.Dispatch.Window = -1 // 0 in the configuration turns the detection off
	}
	return d, nil
}

// Adapters returns the enabled harness adapters configured from cfg.
func Adapters(cfg *config.Config) []harness.Adapter { return adapters(cfg, nil) }

// adapters builds the adapters; logf receives their diagnostics (nil:
// discarded).
func adapters(cfg *config.Config, logf func(string, ...any)) []harness.Adapter {
	var out []harness.Adapter
	if c := cfg.Harness.Claude; c.Enabled {
		opts := []claude.Option{
			claude.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes),
			claude.WithPeerPrefixes(c.Actors.PeerPrefixes...),
			claude.WithPeerPasteHeaders(c.Actors.PeerPasteHeaders...),
			claude.WithAutomationPrefixes(c.Actors.AutomationPrefixes...),
			claude.WithSkipRecordTypes(c.SkipRecordTypes...),
			claude.WithLogf(logf),
		}
		if cfg.Ingest.StoreFileHistory && cfg.Ingest.StoreRaw {
			// The backups live next to the transcripts: projects_dir is
			// $CLAUDE_CONFIG_DIR/projects, the copies are in
			// $CLAUDE_CONFIG_DIR/file-history (for a further projects dir
			// next to it, see claude.WithProjectsDirs).
			opts = append(opts, claude.WithFileHistoryDir(filepath.Join(filepath.Dir(c.ProjectsDir), "file-history")))
		}
		// Further projects dirs (one per account, #530); a registry that
		// cannot be read leaves its dirs out, doctor reports it.
		dirs, err := cfg.ClaudeProjectsDirs()
		if err != nil && logf != nil {
			logf("claude: %v", err)
		}
		opts = append(opts, claude.WithProjectsDirs(dirs[1:]...))
		out = append(out, claude.New(c.ProjectsDir, opts...))
	}
	if c := cfg.Harness.Crush; c.Enabled {
		// Crush keeps the versions of edited files in its database (table
		// files); like Claude Code's file history they follow
		// store_file_history (and need store_raw, the line is all a meta
		// record has).
		out = append(out, crush.New(c.DataDir, crush.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes), crush.WithLogf(logf),
			crush.WithFileHistory(cfg.Ingest.StoreFileHistory && cfg.Ingest.StoreRaw)))
	}
	if c := cfg.Harness.OpenCode; c.Enabled {
		out = append(out, opencode.New(c.DB, opencode.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes)))
	}
	if c := cfg.Harness.Cowork; c.Enabled {
		// Cowork writes Claude Code transcripts: the parser takes the
		// options of Claude Code that concern the transcript, not its
		// projects dir or file history.
		cc := cfg.Harness.Claude
		out = append(out, cowork.New(c.Dir,
			claude.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes),
			claude.WithPeerPrefixes(cc.Actors.PeerPrefixes...),
			claude.WithPeerPasteHeaders(cc.Actors.PeerPasteHeaders...),
			claude.WithAutomationPrefixes(cc.Actors.AutomationPrefixes...),
			claude.WithSkipRecordTypes(cc.SkipRecordTypes...),
			claude.WithLogf(logf)))
	}
	if c := cfg.Harness.Vibe; c.Enabled {
		out = append(out, vibe.New(c.Homes, vibe.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes), vibe.WithLogf(logf)))
	}
	return out
}

// PlanLines renders a migration plan as the lines `migrate` prints after
// the database line: the schema versions and every pending step, the
// pre-migration copy and the free space needed.
func PlanLines(plan store.MigratePlan) []string {
	if !plan.Pending() {
		return []string{fmt.Sprintf("schema    v%d is current, nothing to migrate", plan.From)}
	}
	noun := "migrations"
	if len(plan.Steps) == 1 {
		noun = "migration"
	}
	out := []string{fmt.Sprintf("schema    v%d -> v%d, %d pending %s:", plan.From, plan.To, len(plan.Steps), noun)}
	for _, s := range plan.Steps {
		out = append(out, fmt.Sprintf("  v%-4d %s", s.Version, s.Summary))
	}
	out = append(out, "backup    "+plan.Backup,
		fmt.Sprintf("space     about %.1f MiB free needed next to the database (copy and migration)", float64(plan.NeedBytes)/(1<<20)))
	return out
}

// Migrate brings the archive of cfg to the schema of this binary as the
// `migrate` command does: with the maintenance lock, waiting up to wait
// for running hooks, one line per step to logf and the progress of a long
// step to progress (both optional). It records cfg.Host as the archive's
// host.
func Migrate(ctx context.Context, cfg *config.Config, wait time.Duration, logf func(string, ...any), progress func(store.Progress)) (store.MigrateResult, error) {
	return store.Migrate(ctx, cfg.DB, store.MigrateOptions{LockDir: LockDir(cfg), Wait: wait, Logf: logf, Progress: progress, Host: cfg.Host})
}

// MaintainOptions are the options of store.Maintain for cfg: the
// recommended page size unless pageSize is given, the lock directory, the
// backup settings and now in the configured time zone.
func MaintainOptions(cfg *config.Config, now time.Time, pageSize int, dryRun bool, wait time.Duration) store.MaintainOptions {
	if pageSize == 0 {
		pageSize = RecommendedPageSize
	}
	return store.MaintainOptions{
		PageSize:    pageSize,
		DryRun:      dryRun,
		LockDir:     LockDir(cfg),
		Wait:        wait,
		BackupDir:   cfg.Backup.Dir,
		Now:         now.In(cfg.Location()),
		KeepDaily:   cfg.Backup.KeepDaily,
		KeepMonthly: cfg.Backup.KeepMonthly,
	}
}

// HookCommand is one hook handler in Claude Code's settings.json.
type HookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// HookMatcher is one entry of an event's hook list.
type HookMatcher struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []HookCommand `json:"hooks"`
}

// HookEvents are the Claude Code events total-recall hooks into, in the
// order of the docs.
var HookEvents = []string{"SessionStart", "Stop", "SubagentStop", "SessionEnd"}

// ClaudeHooks returns the settings.json "hooks" block for binary: ingest on
// every event, a daily backup on SessionEnd.
func ClaudeHooks(binary string) map[string]any {
	ingest := HookCommand{Type: "command", Command: binary + " ingest --hook --detach"}
	backup := HookCommand{Type: "command", Command: binary + " backup --if-older 24h --detach"}
	one := func(h ...HookCommand) []HookMatcher { return []HookMatcher{{Hooks: h}} }
	return map[string]any{"hooks": map[string][]HookMatcher{
		"SessionStart": one(ingest),
		"Stop":         one(ingest),
		"SubagentStop": one(ingest),
		"SessionEnd":   one(ingest, backup),
	}}
}

// CrushHooks returns the "hooks" block for Crush's crush.json (global
// ~/.config/crush/crush.json or a project's): SessionStart reads
// everything, TurnEnd the project's database, SessionEnd that and a
// backup. Crush's hooks are a list of {"command": …} per event.
func CrushHooks(binary string) map[string]any {
	ingest := map[string]string{"command": binary + " ingest --hook --detach"}
	backup := map[string]string{"command": binary + " backup --if-older 24h --detach"}
	return map[string]any{"hooks": map[string][]map[string]string{
		"SessionStart": {ingest},
		"TurnEnd":      {ingest},
		"SessionEnd":   {ingest, backup},
	}}
}

// MCPServerName is the name of the total-recall entry in the MCP
// configuration of a harness.
const MCPServerName = "total-recall"

// MCPServer is the entry of the "mcpServers" object of Claude Code.
type MCPServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// ClaudeMCPServer returns the entry for the "mcpServers" object of Claude
// Code (stdio, started by the harness as a child process).
// args follow "mcp", e.g. --project NAME.
func ClaudeMCPServer(binary string, args ...string) MCPServer {
	return MCPServer{Type: "stdio", Command: binary, Args: append([]string{"mcp"}, args...)}
}

// ClaudeMCPConfig returns the {"mcpServers": ...} block for binary, as it
// goes into a project's .mcp.json or the mcpServers key of ~/.claude.json.
func ClaudeMCPConfig(binary string, args ...string) map[string]any {
	return map[string]any{"mcpServers": map[string]any{MCPServerName: ClaudeMCPServer(binary, args...)}}
}

// ClaudeMCPAddCommand returns the `claude mcp add` command line that
// registers the server for the user. With args (a locked server) it
// registers it for the project the command is run in (--scope local).
func ClaudeMCPAddCommand(binary string, args ...string) string {
	scope, tail := "user", ""
	if len(args) > 0 {
		scope = "local"
	}
	for _, a := range args {
		tail += " " + shellWord(a)
	}
	return "claude mcp add --scope " + scope + " " + MCPServerName + " -- " + shellWord(binary) + " mcp" + tail
}

// shellWord quotes s for a POSIX shell unless it needs none.
func shellWord(s string) string {
	plain := func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == '/' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
