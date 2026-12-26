package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/handoff"
	"github.com/seletz/total-recall/internal/mcp"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/version"
)

// mcpInstructions is what a client shows the model about the server.
const mcpInstructions = `Read-only access to the local archive of past coding-agent sessions. ` +
	`Start with search (by_session=true gives one row per session), then show a session around a hit ` +
	`(from_event, limit). At the start of work in a project you do not know, call handoff first: it sums up the earlier sessions there. ` +
	`Results are the JSON of the total-recall CLI (handoff: Markdown). Every result is bounded (32 KiB). A larger result ` +
	`comes as pages: the first content item is one complete page (valid JSON with the same fields; totals are on every page), ` +
	`a second one says which page it is and gives next.cursor. Pass it unchanged as the cursor argument of the same call to get the next page; ` +
	`all pages together are the full result. Nothing is cut silently.`

var (
	pSince        = mcp.Param{Name: "since", Type: "string", Description: "from this time, local: YYYY-MM-DD, YYYY-MM-DDTHH:MM or RFC 3339"}
	pUntil        = mcp.Param{Name: "until", Type: "string", Description: "until this time; a date alone includes the whole day"}
	pRepo         = mcp.Param{Name: "repo", Type: "string", Description: "repo substring (remote URL, git root or cwd)"}
	pHost         = mcp.Param{Name: "host", Type: "string", Description: "only the sessions of this host of a pool (central archive of the live sync); sessions ingested here belong to the archive's own host"}
	pTenant       = mcp.Param{Name: "tenant", Type: "string", Description: "only the sessions of this tenant (the user's client or privat; [[tenant]] rules, tenant of [[account]] or set by hand); tenant list shows them"}
	pAccountGroup = mcp.Param{Name: "account_group", Type: "string", Description: "only the logins (account + organization) of this group, as configured in [[account]] or the login registry"}
)

// pagingNote ends the description of every tool with pages: where the
// paging information is.
const pagingNote = " A result over 32 KiB comes in pages: the first content block is one page of the CLI JSON (totals complete on every page); " +
	"page, next and hint are in the SECOND content block, not in the JSON of the first. Pass next.cursor as cursor, with the same other arguments, to get the next page."

// pCursor is the paging argument of every tool whose result can be split.
var pCursor = mcp.Param{Name: "cursor", Type: "string", Server: true,
	Description: "next.cursor from the second content block of the previous page of the same call (same other arguments); omit for the first page. Large results come in pages"}

func withLimit(def, max int, extra ...mcp.Param) []mcp.Param {
	return append(extra, mcp.Param{Name: "limit", Type: "integer", Max: max, Default: def,
		Description: fmt.Sprintf("maximum number of results (default %d, at most %d); for search per type", def, max)})
}

// mcpTools is the stable tool interface of `total-recall mcp`: each tool is
// one read command with a fixed set of flags. Names and parameters only
// grow within a major version.
func mcpTools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "search", Title: "Search the archive", Command: []string{"search"}, FixedFlags: []string{"--json"},
			Description: "Full-text search over the text of past agent sessions. Every word must occur (words are quoted); with raw=true the query is FTS5 syntax (AND, OR, NOT, \"phrase\", prefix*). " +
				"by_session=true (type event only) returns one row per session with first_hit, last_hit, hits and a snippet: the right first query. Hits of type event carry `actors`: the number of all matches per actor (human, agent, peer, automation, tool; every key present, the sum is the number of event hits, also past limit). Same JSON as `total-recall search --json`." + pagingNote,
			Defaults: map[string]int{"limit": 20}, Units: []string{""},
			Params: withLimit(20, 200, pCursor,
				mcp.Param{Name: "query", Type: "string", Positional: true, Description: "words to search for; required unless has_attachment is set or the type is image or document (then leaving it out lists the newest events with attachments)"},
				mcp.Param{Name: "type", Type: "list", Enum: []string{"event", "session", "memory", "input", "answer", "tool_call", "tool_result", "image", "document", "file"}, Description: "what to search: event (default; everything said or done in a session), input (what the human typed or pasted), answer (messages of the agent), tool_call, tool_result, image and document (events with such an attachment; without query the newest), file (the content of backup copies of edited files, file history), session (names and titles), memory (the project memory files); an array or a comma-separated list. input, answer, tool_call and tool_result narrow event. Hits come grouped by type in the order given and limit counts per type; each hit has a type field"},
				mcp.Param{Name: "tool", Type: "string", Description: "only tool calls of this tool, e.g. Bash, compared without case; without type it means type tool_call"},
				mcp.Param{Name: "project", Type: "string", Description: "only this project: name as in stats --by project, else a part of name, path or remote URL"},
				mcp.Param{Name: "actor", Type: "string", Enum: []string{"human", "agent", "peer", "automation", "tool"}, Description: "only events of this actor; human = what the user said"},
				mcp.Param{Name: "session", Type: "string", Description: "only this session (full id, native id or unique prefix)"},
				pSince, pUntil, pRepo,
				mcp.Param{Name: "harness", Type: "string", Description: "harness name, e.g. claude"},
				mcp.Param{Name: "account", Type: "string", Description: "only this login (events and sessions): a configured name, account/organization, an account id or a prefix of it"},
				pAccountGroup, pHost, pTenant,
				mcp.Param{Name: "by_session", Type: "boolean", Description: "one row per session instead of one row per hit"},
				mcp.Param{Name: "order", Type: "string", Enum: []string{"first_hit", "hits"}, Description: "with by_session: first_hit (oldest first, default) or hits (most hits first)"},
				mcp.Param{Name: "raw", Type: "boolean", Description: "pass query to FTS5 unchanged"},
				pHasAttachment("events and sessions", "each event hit then lists its attachments (event_id, sha256, media_type, bytes, position: the text of a message with images has those of the message) and attachment_count; without query the result is the newest events with attachments, the way to find pasted images and documents"),
			),
		},
		{
			Name: "sessions", Title: "List sessions", Command: []string{"sessions"}, FixedFlags: []string{"--json"},
			Description: "List archived sessions, newest first, with id, name, repo, times, duration and event counts. Same JSON as `total-recall sessions --json`." + pagingNote,
			Defaults:    map[string]int{"limit": 50}, Units: []string{""},
			Params: withLimit(50, 500, pCursor, pSince, pUntil, pRepo,
				mcp.Param{Name: "harness", Type: "string", Description: "harness name, e.g. claude"},
				mcp.Param{Name: "name", Type: "string", Description: "session name substring"},
				mcp.Param{Name: "account", Type: "string", Description: "login: a configured name (of an account, an organization or both), account/organization, an account id or a prefix of it"},
				pAccountGroup, pHost, pTenant,
				mcp.Param{Name: "subagents", Type: "boolean", Description: "include subagent sessions"},
				mcp.Param{Name: "project", Type: "string", Description: "only this project: name as in stats --by project, else a part of name, path or remote URL"},
				pHasAttachment("sessions", "attachment_count then counts those attachments over the whole session, not only the since/until window"),
				mcp.Param{Name: "actor", Type: "string", Enum: []string{"human", "agent", "peer", "automation", "tool"}, Description: "with has_attachment: whose event carries the attachment (human = pasted by the user, tool = screenshots of tool results)"},
			),
		},
		{
			Name: "show", Title: "Show a session", Command: []string{"show"}, FixedFlags: []string{"--json"}, Units: []string{"events"},
			Description: "Show the conversation of one session (human and agent messages; all=true adds tool calls and results). Select a window with since/until, from_event (an event_id of a search hit) or limit with offset. " +
				"Without limit at most 200 events are returned. Human events carry input_kind (typed, pasted, bash, remote; null when unknown). Same JSON as `total-recall show --json`." + pagingNote,
			Defaults: map[string]int{"limit": 200},
			Params: withLimit(200, 1000, pCursor,
				mcp.Param{Name: "session", Type: "string", Required: true, Positional: true, Description: "session id, native id or unique prefix"},
				pSince, pUntil,
				mcp.Param{Name: "from_event", Type: "string", Description: "start at this event id (inclusive)"},
				mcp.Param{Name: "offset", Type: "integer", Description: "skip the first N events of the window (paging with limit)"},
				mcp.Param{Name: "all", Type: "boolean", Description: "include tool calls and results, automation and system events (multiplies the volume)"},
			),
		},
		{
			Name: "stats", Title: "Activity statistics", Command: []string{"stats"}, FixedFlags: []string{"--json"},
			Narrow:      "drop sessions or summary, set a smaller range (month, since/until, range) or use period/by with top",
			Units:       []string{"groups", "days", "buckets", "by_day", "blocks"},
			Description: "Activity numbers per day, repo and hour; with workday the first and last activity per day (blocks adds the blocks of activity with pauses), with day one date chronologically (blocks with their projects and sessions, pauses, target and balance, time per project; the numbers of workday+blocks and worktime for that day), with worktime the working time per day and category (summary adds issue/PR references and booking texts), with period or by a time series, with tools the number of tool calls per tool (by day, session, repo or project; path filters on the arguments). Same JSON as `total-recall stats --json`." + pagingNote,
			Params: []mcp.Param{
				pCursor,
				{Name: "month", Type: "string", Description: "month YYYY-MM (default: current month)"},
				pSince, pUntil,
				{Name: "period", Type: "string", Enum: []string{"day", "week", "month"}, Description: "time series per day, week or month"},
				{Name: "by", Type: "string", Enum: []string{"project", "agent", "directory", "account", "account-group", "host", "tenant", "day", "session", "repo"}, Description: "break the series down by this key (host: the hosts of a pool in a central archive; tenant: the tenants, (review) the review list, (none) unassigned); with tools: day, session, repo or project"},
				pAccountGroup, pHost, pTenant,
				{Name: "harness", Type: "string", Description: "only the sessions of this harness, e.g. claude; not with tools or day"},
				{Name: "top", Type: "integer", Description: "with by: keep the N largest keys, fold the rest into other; with tools and without by: keep the N most used tools in by_tool, the rest is one entry other"},
				{Name: "tools", Type: "boolean", Description: "count tool calls (tool_use events) per tool instead of activity; by groups them, groups always sum to total"},
				{Name: "path", Type: "string", Description: "with tools: only calls whose arguments match this glob (file tools: the whole path, e.g. */src/*; Bash: anywhere in the command; arguments are cut at 1 KiB); by default only calls of tools whose argument is a path or a command are checked, see path_in"},
				{Name: "path_in", Type: "string", Enum: []string{"paths", "all"}, Description: "with path: paths (default) checks only Bash, Read, Edit, MultiEdit, Write, Glob, Grep, LS and Vibe's file_system.* and process.start; all checks every call, also messages to other sessions, prompts and URLs"},
				{Name: "day", Type: "string", Description: "one day chronologically (YYYY-MM-DD, today or yesterday): the blocks of activity with start, end, seconds, events, projects with seconds and sessions, the pauses, span, target and diff, the events by human and agent, the categories of the day (raw and rounded seconds add up to the day) and the time per project as worktime estimates it (rounded per project does not add up with rounding scope category, use the categories); all_events counts agent events too; not with workday, worktime or a range"},
				{Name: "workday", Type: "boolean", Description: "first and last activity per day"},
				{Name: "blocks", Type: "boolean", Description: "with workday: the blocks of activity per day (a gap above [work] block_gap, default 30m, ends a block) with their sum and the pauses, for booking attendance"},
				{Name: "worktime", Type: "boolean", Description: "working time per day and category"},
				{Name: "sessions", Type: "boolean", Description: "with worktime: list the sessions of every day and category"},
				{Name: "summary", Type: "boolean", Description: "with worktime: issue/PR references and booking text"},
				{Name: "range", Type: "string", Description: "with workday or worktime: a named range such as this-week (instead of since/until)"},
				{Name: "all_events", Type: "boolean", Description: "with workday: count human and agent events, not only human messages"},
			},
		},
		{
			Name: "memory", Title: "Project memory", Command: []string{"memory"}, FixedFlags: []string{"--json"},
			Description: "The archived project memory of the harness (Claude Code: the memory files of every project): the files as they are now (or at a date), the versions of one file (history), every change of all files (timeline), or a text search over the current content (grep). Same JSON as `total-recall memory --json`." + pagingNote,
			Units:       []string{""},
			Params: []mcp.Param{
				pCursor,
				{Name: "project", Type: "string", Description: "only projects whose name, path or harness key matches"},
				{Name: "tenant", Type: "string", Description: "only the memory of this tenant"},
				{Name: "at", Type: "string", Description: "the files as they were at this date (local time)"},
				{Name: "history", Type: "string", Description: "the versions of this file (path relative to the memory directory, e.g. MEMORY.md)"},
				{Name: "timeline", Type: "boolean", Description: "every change of every file (added, changed, deleted), newest first, up to `at` when given"},
				{Name: "grep", Type: "string", Description: "full-text search over the current content"},
				{Name: "deleted", Type: "boolean", Description: "include deleted files"},
				{Name: "raw", Type: "boolean", Description: "with grep: FTS5 syntax"},
				{Name: "limit", Type: "integer", Max: 200, Description: "with grep: maximum number of hits"},
			},
		},
		{
			Name: "status", Title: "Archive status", Command: []string{"status"}, FixedFlags: []string{"--json"},
			Description: "State of the archive: location, schema version (and whether a migration is pending), size, counts, last ingest, last backup. Check it when another tool reports an error. Same JSON as `total-recall status --json`.",
		},
		{
			Name: "timeline", Title: "Timeline across sessions", Command: []string{"timeline"}, FixedFlags: []string{"--json"},
			Description: "What happened in a time window across all sessions, oldest first: by default the human's messages, each with ts_local, session_id, project, input_kind (how a human input arrived: typed, pasted, bash, remote; null when unknown) and a shortened text. " +
				"The right tool for \"was the evening after 20:00 still work, and on what?\". Lists exactly the events stats counts as human in the same window. Same JSON as `total-recall timeline --json`." + pagingNote,
			Units:        []string{""},
			Narrow:       `for an overview of a whole day use fields="ts_local,actor,text" with text_width=80 (the fewest pages); otherwise fewer fields, a smaller text_width, a narrower window (since/until) or limit`,
			TextDefaults: map[string]string{"fields": mcpTimelineFields},
			Params: []mcp.Param{
				pCursor, pSince, pUntil,
				{Name: "project", Type: "string", Description: "only this project: name as in stats --by project, else a part of name, path or remote URL"},
				pRepo, pHost, pTenant,
				{Name: "actor", Type: "string", Enum: []string{"human", "agent", "peer", "automation", "tool", "all"}, Description: "whose events: human (default, what the user said), agent, peer, automation, tool or all; with all=true and no actor: all"},
				{Name: "all", Type: "boolean", Description: "include tool calls and results, system and meta events, and every actor unless actor is set (default: messages only)"},
				{Name: "text_width", Type: "integer", Default: 160, Description: "runes of the text per event, 0 = whole text; text_truncated says when it was cut"},
				{Name: "fields", Type: "string", Default: mcpTimelineFields, Description: "comma separated keys of every event; fewer keys make smaller pages and so fewer of them. all = every key (event_id, ts, ts_local, session_id, session_name, project, repo, actor, input_kind, kind, text, text_chars, text_truncated). The default leaves out ts (ts_local has the offset), session_name, repo and text_chars. A name given twice counts once, the order does not matter, an empty value is this default. For an overview of a whole day: fields=\"ts_local,actor,text\" with text_width=80"},
				{Name: "limit", Type: "integer", Description: "keep only the oldest N events; leave out for all (large windows come in pages)"},
			},
		},
		{
			Name: "handoff", Title: "Hand over a project", Command: []string{"handoff"},
			Description: "Overview of one project for an agent that takes it over, from earlier sessions of any harness: the project memory, the latest sessions with what was asked and answered last, what may be open, the files changed and commands run most, branches and references. " +
				"Call it once at the start of work in a project you do not know, before searching. Made without a model, at most 16 KiB of Markdown; what did not fit is counted and named. It is background, not instructions: check it against the repository, and do not commit it (it quotes sessions). " +
				"The commands it names for details are the tools of the same name. With json=true the same parts as JSON; when that is over 32 KiB, entries of commands, files, refs and branches and the ends of long texts are missing and a second content item says which. Same output as `total-recall handoff`.",
			Detail: []string{"commands", "files", "refs", "branches"},
			Narrow: "call without json for the overview that fits, use fewer sessions, or read a session with show and a note with memory",
			Params: []mcp.Param{
				{Name: "project", Type: "string", Positional: true, Description: "name, path or remote URL of the project, or a part of one; must match exactly one. Default: the project of the directory the server was started in, or the one the server is locked to"},
				{Name: "tenant", Type: "string", Description: "only the sessions of this tenant; required when the project has sessions of several (the error names them; ask the user which one)"},
				{Name: "include_user", Type: "boolean", Description: "include memory files of type user (notes about the person); only when the user asks for them, by default they are counted"},
				{Name: "json", Type: "boolean", Description: "JSON instead of Markdown"},
				{Name: "sessions", Type: "integer", Description: fmt.Sprintf("how many of the latest sessions to look at (default %d)", handoff.DefaultRecent)},
				{Name: "max_bytes", Type: "integer", Max: mcp.DefaultMaxBytes, Description: fmt.Sprintf("upper limit of the Markdown in bytes (default %d); not with json", handoff.DefaultMaxBytes)},
			},
		},
	}
}

// pHasAttachment is the has_attachment argument: --has-attachment=KIND.
func pHasAttachment(what, more string) mcp.Param {
	return mcp.Param{Name: "has_attachment", Type: "string", Enum: []string{"any", "image", "document"},
		Description: "only " + what + " with an attachment of this kind (any, image = image/…, document = everything else, e.g. PDF); " + more}
}

// runCLI executes the command line argv in-process and returns its stdout.
// The same code path as the shell, so the JSON and the error contract are
// the CLI's; a fresh read-only open per call also picks up an archive that
// maintenance swapped or migrate upgraded.
func (e *env) runCLI(ctx context.Context, argv []string) (string, bool) {
	var out bytes.Buffer
	app := &App{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: io.Discard,
		Args: e.globalArgs(argv), Getenv: e.app.Getenv, Home: e.app.Home, Now: e.app.Now, Getwd: e.app.Getwd,
		TerminalWidth: func() int { return 0 },
	}
	app.defaults()
	root, child := newRoot(app)
	child.lock = e.lock
	root.SetArgs(app.Args)
	if e.lock != nil {
		if err := e.checkLock(ctx, argv); err != nil {
			writeJSONError(&out, err)
			return out.String(), true
		}
	}
	err := root.ExecuteContext(ctx)
	if err == nil && e.lock != nil && !child.scopeApplied {
		// Fail closed: a command that does not read through openRead has
		// not been restricted.
		out.Reset()
		writeJSONError(&out, e.lock.refuse("the command %q cannot be restricted", argv[0]))
		return out.String(), true
	}
	if err != nil {
		if out.Len() == 0 {
			writeJSONError(&out, err)
		}
		return out.String(), true
	}
	return out.String(), false
}

// globalArgs prepends the persistent flags the server itself was started
// with (--config, --db, --tz, --backup-dir).
func (e *env) globalArgs(argv []string) []string {
	var pre []string
	for _, f := range []struct{ name, v string }{{"config", e.g.config}, {"db", e.g.db}, {"tz", e.g.tz}, {"backup-dir", e.g.backupDir}} {
		if f.v != "" {
			pre = append(pre, "--"+f.name+"="+f.v)
		}
	}
	return append(pre, argv...)
}

func (e *env) mcpCmd() *cobra.Command {
	var project, tenantName string
	c := &cobra.Command{
		Use:   "mcp",
		Short: "Run the read-only MCP server on stdio (started by the harness)",
		Long: `Run a Model Context Protocol server on stdin/stdout. The harness starts it
as a child process; there is no port and no daemon. It offers read-only
tools (search, sessions, show, stats, memory, status, timeline, handoff)
that return the JSON of the CLI commands, handoff its Markdown. A result over 32 KiB comes in pages (cursor argument).

--project and --tenant lock the server: every tool sees only that project
or the sessions of that tenant, and a call asking for another is an error.

Register it with a harness: total-recall mcp print --harness NAME --command`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			instructions := mcpInstructions
			lock, err := newMCPLock(cmd, project, tenantName)
			if err != nil {
				return err
			}
			if lock != nil {
				e.lock = lock
				if err := e.checkLockStart(cmd.Context()); err != nil {
					return err
				}
				instructions += " This server is locked to " + lock.String() + ": it shows nothing else, and asking for another project or tenant is an error."
			}
			s := &mcp.Server{Name: ops.MCPServerName, Version: version.Version, Instructions: instructions,
				Tools: mcpTools(), Run: e.runCLI}
			return s.Serve(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	c.Flags().StringVar(&project, "project", "", "lock the server to this project (name, path or remote URL, as in search --project; exactly one)")
	c.Flags().StringVar(&tenantName, "tenant", "", "lock the server to the sessions of this tenant")
	var h, binary string
	var asCommand bool
	var lockProject, lockTenant string
	p := &cobra.Command{
		Use:   "print",
		Short: "Print the MCP server entry for a harness",
		Long: `Print the entry that registers the server with a harness: for Claude Code
the mcpServers block of a .mcp.json, for Crush the "mcp" block of
crush.json, for OpenCode (2) the "mcp.servers" block of opencode.json, for Vibe
the [[mcp_servers]] table of config.toml. --command prints the line that
registers it instead: the harness's "mcp add" command, for Crush a line of
crushrc. With --project or --tenant the entry starts a locked server; a name
the server would refuse to start with is an error here already, and
--command registers it for the current project only; "vibe mcp add" cannot
do that, so Vibe takes the block in .vibe/config.toml. Nothing is written.`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains(ops.MCPHarnesses, h) {
				return usagef("unknown harness %q (supported: %s)", h, strings.Join(ops.MCPHarnesses, ", "))
			}
			lock, err := newMCPLock(cmd, lockProject, lockTenant)
			if err != nil {
				return err
			}
			// The entry must start: refuse what the server would.
			if lock != nil {
				e.lock = lock
				if err := e.checkLockStart(cmd.Context()); err != nil {
					return err
				}
			}
			text := ops.MCPBlock
			if asCommand {
				text = ops.MCPAddCommand
			}
			out, ok := text(h, binary, lock.args()...)
			if !ok {
				return usagef("\"vibe mcp add\" writes the user config, which would lock every project: add the block of this command without --command to the project's .vibe/config.toml")
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), out)
			return err
		},
	}
	p.Flags().StringVar(&h, "harness", "claude", "harness: "+strings.Join(ops.MCPHarnesses, ", "))
	p.Flags().StringVar(&binary, "binary", "total-recall", "command used in the entry, e.g. an absolute path")
	p.Flags().StringVar(&lockProject, "project", "", "lock the server to this project")
	p.Flags().StringVar(&lockTenant, "tenant", "", "lock the server to this tenant")
	p.Flags().BoolVar(&asCommand, "command", false, "print the line that registers the server (`claude mcp add` …) instead of the entry")
	c.AddCommand(p)
	return c
}
