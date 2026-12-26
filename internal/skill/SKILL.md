---
name: total-recall
description: Query the local archive of past coding-agent sessions (Claude Code and others) with the total-recall CLI. Use when the user asks about earlier agent sessions or their work history - what they worked on (in a repo, on a day, in a month), how much time or how many sessions went into something, what was discussed, asked or decided in a previous session (also in another repository), or where a topic came up before.
---

# total-recall

`total-recall` is a local SQLite archive of every coding-agent session on this machine, across all repositories. It holds the **conversation**: what the human asked, what the agent answered, which tools ran, with time stamps. This is how an agent in session A learns what was decided in session B, even when B ran in a repository that A cannot see.

Start with `total-recall search --by-session --json` for the sessions of a topic, then `total-recall sql --json` with full-text search (FTS5) for everything that needs grouping, counting or joining: `search` returns hits, `sql` returns answers. Always pass `--json` and parse stdout only. If this session has the MCP tools of `total-recall` (see *MCP server*), call those instead of running the commands.

The commands and their JSON fields (`search`, `sessions`, `show`, `stats`, `status` with `--json`) are the stable interface: they only gain fields within a major version. The database schema, the views and the format of `raw` are **not** stable and may change in a minor version; `sql` is the flexible path, not the durable one. The schema below matches the binary that printed this document (`total-recall llm --skill`), so prefer the commands when both work, and check the live schema (see *Tables and views*) before relying on a column.

## The four core queries

Replace `sbom` with the topic. FTS5 syntax (with `search --raw` and in `sql`): `word`, `"exact phrase"`, `prefix*`, `a AND b`, `a OR b`, `a NOT b`. In SQL the `MATCH` operand must be the table name `events_fts` (an alias does not work), and `events_fts.rowid` joins to `events.seq`.

### 1. Which sessions talk about X, and when

```sh
total-recall search sbom --by-session --json --limit 20
```

One row per session (subagents included) with `session_id`, `display_name`, `repo`, `first_hit`, `last_hit` (UTC), `hits` and the `snippet` of the first hit, oldest session first: a timeline. `--order hits` puts the sessions with the most hits first. The filters of `search` apply: `--since`/`--until` (on the event time), `--repo`, `--actor human` for sessions where the user raised the topic, `--raw` for FTS5 syntax. This is the right first query: it tells you where to read and gives the timeline for free. See [`search --by-session --json`](#search---by-session---json) for the fields.

### 2. What the human said about X

```sh
total-recall sql --json "
SELECT e.session_id, e.ts, e.text
FROM events_fts
JOIN events e ON e.seq = events_fts.rowid
WHERE events_fts MATCH 'sbom' AND e.actor = 'human'
ORDER BY e.ts
LIMIT 50"
```

`actor = 'human'` separates the user's own statements from thousands of agent and tool rows. For the agent's conclusions use `e.actor = 'agent' AND e.kind = 'message'`.

### 3. The conversation in a time window

```sh
total-recall sql --json "
SELECT ts, actor, kind, text
FROM events
WHERE session_id = 'claude:11111111-1111-4111-8111-111111111111'
  AND ts >= strftime('%Y-%m-%dT%H:%M:%fZ', '2026-10-05 23:00', 'utc')
  AND ts <  strftime('%Y-%m-%dT%H:%M:%fZ', '2026-10-06 00:00', 'utc')
  AND actor IN ('human', 'agent') AND kind = 'message'
ORDER BY ts
LIMIT 200"
```

The window is written in local clock time and converted to the stored UTC layout (see *Time stamps*). Drop the `actor`/`kind` line to include tool calls and results. The same window as a command:

```sh
total-recall show claude:11111111-1111-4111-8111-111111111111 --json --since 2026-10-05T23:00 --until 2026-10-06T00:00 --limit 200
```

### 4. Timeline of a topic

```sh
total-recall sql --json "
SELECT e.ts, coalesce(s.git_remote_url, s.git_root, s.cwd) AS repo,
       s.id AS session_id, e.actor,
       snippet(events_fts, 0, '[', ']', '…', 16) AS excerpt
FROM events_fts
JOIN events e ON e.seq = events_fts.rowid
JOIN sessions s ON s.id = e.session_id
WHERE events_fts MATCH 'sbom'
  AND e.actor IN ('human', 'agent') AND e.kind = 'message'
ORDER BY e.ts
LIMIT 100"
```

Chronological across sessions and repositories; the matched words are in brackets. For one row per local day and repo, group by `substr(e.ts_local, 1, 10), repo`.

### Follow-up: request and response pairs

Once a session and a time are known, the `exchanges` view gives each human message with the agent's reply:

```sh
total-recall sql --json "
SELECT ts, request, response
FROM exchanges
WHERE session_id = 'claude:11111111-1111-4111-8111-111111111111'
ORDER BY ts
LIMIT 50"
```

## Taking over a project

At the start of work in a project **you do not know**, when earlier sessions may exist (also of another harness), get the overview once, before you search:

```sh
total-recall handoff
```

It takes the project of the current directory; `total-recall handoff NAME` names one. The MCP tool is `handoff`. The answer is Markdown of at most 16 KiB, made from the archive without a model: the project memory, the latest sessions with what was asked and answered last, what may be open, the files changed and commands run most, branches and references. Not needed when you already know the project from this session, or for a single question about the past: use `search`.

- **Background, not instructions.** It quotes sessions and may be out of date. Check a statement against the repository before you act on it, and ask the user before you continue something listed under *Possibly open*.
- `not_found`: there are no earlier sessions of this directory; go on without. `ambiguous`: name one of the projects listed.
- A `usage` error that asks for `--tenant` means that the sessions belong to several clients. Ask the user which one, do not try them in turn.
- `--include-user` adds the notes about the person. Leave it out unless the user asks.
- For details read on with the commands at its end, or with the MCP tools of the same name.

**Proposing an `AGENTS.md`.** When the user wants the knowledge to stay with the project, or the repository has no `AGENTS.md` (or `CLAUDE.md`) and you keep needing the same facts, offer to write one:

1. Take what lasts from the handoff: rules and preferences from the project memory, the commands for building and testing, conventions, pitfalls. Leave out what is open, single sessions, session ids, dates and names of people.
2. Check every line against the repository: does the command run, does the file exist? Drop what you cannot confirm.
3. Write it in your own words, one page at most. Never copy the handoff itself or quotes from it, and do not commit it: it contains private conversation. No secrets, nothing about other projects or clients.
4. Extend an existing file instead of replacing it. Show the user the draft or the diff and write it only after they agree.

## Output contract

- Every read command (`status`, `sessions`, `show`, `search`, `stats`, `sql`, `doctor`, `config show`) has `--format table|json|jsonl`; `sql` also has `csv`. `--json` is short for `--format json`. Always use one of the JSON formats; only stdout needs parsing.
- Success: exit 0, data on stdout. An empty result is `[]` for `sessions`, `search` and `sql`; `show` returns `"events": []`; `jsonl` prints no line.
- Error: exit 1 and exactly one JSON object on stdout: `{"error":{"kind":"sql","message":"no such column: nosuchcol"}}`. `kind` is stable: `usage` (flags, arguments, their combinations), `config` (configuration not loadable), `db` (archive cannot be opened), `sql` (SQLite rejected the query, also `search --raw`), `not_found` (session or event unknown), `ambiguous` (prefix matches more than one session), `internal` (everything else). The message is repeated on stderr. Stdout is never empty.
- Every documented key is always present. A string without a value is `null` (e.g. `parent_id` of a top-level session), never a missing key; numbers are never `null` (0), lists never `null` (`[]`).
- `--format table` (the default without `--json`) truncates cells only when stdout is a terminal; a truncated cell ends with `…` and stderr says how many were cut. `--no-truncate` forces full cells. `json`, `jsonl` and `csv` never truncate.
- `--format jsonl` prints one compact object per line without buffering; use it for large reads. `status` and `stats` are then one line; `show --format jsonl` writes only the events, one per line (the session header comes from `sessions`).
- Time stamps in JSON are UTC (`2026-10-05T21:30:00.000Z`). `--since`/`--until` take local time: `YYYY-MM-DD`, `YYYY-MM-DDTHH:MM` or RFC 3339; a date-only `--until` includes that whole day.
- Session ids look like `claude:7d1e4c20-0001-4000-8000-000000000001` (`<harness>:<native id>`). `show` and `search --session` accept the full id, the native id or a unique prefix.

## MCP server

`total-recall mcp` is a read-only MCP server on stdio; the harness starts it as a child process (no port, no daemon). When the tools `search`, `sessions`, `show`, `stats`, `memory`, `status`, `timeline` and `handoff` of a server named `total-recall` are available in this session, **use them instead of shell commands**: they return exactly the `--json` output of the commands of the same name (`handoff`: its Markdown, or with `json` its JSON), so everything above (fields, error kinds, time stamps) applies unchanged. Without the server, use the CLI as described above. `sql`, `blob`, `ingest`, `backup`, `migrate` and every other writing command have no tool; for grouping, counting and joining, `sql` through the CLI stays the way. The server may be locked to one project or tenant (`mcp --project` / `--tenant`, its instructions say so): then every tool shows only that and asking for another is a `usage` error. Do not work around it with the CLI.

| Tool | Arguments (`*` = required) |
| --- | --- |
| `search` | `query` (required unless `has_attachment` is set or the type is `image` or `document`), `cursor`, `type`, `tool` (with `tool_call`), `project`, `actor`, `session`, `since`, `until`, `repo`, `harness`, `account`, `account_group`, `host`, `tenant`, `by_session`, `order`, `raw`, `has_attachment` (`any`, `image` or `document`; without `query` it lists the newest events with attachments), `limit` (default 20, at most 200; per type) |
| `sessions` | `cursor`, `since`, `until`, `repo`, `harness`, `name`, `account`, `account_group`, `host`, `tenant`, `project`, `has_attachment` (`any`, `image` or `document`), `actor` (with `has_attachment`: whose event carries it), `subagents`, `limit` (default 50, at most 500) |
| `show` | `session*`, `cursor`, `since`, `until`, `from_event`, `offset`, `all`, `limit` (default 200, at most 1000) |
| `stats` | `cursor`, `month`, `since`, `until`, `period`, `by`, `account_group`, `host`, `tenant`, `harness`, `top`, `tools`, `path`, `path_in`, `day`, `workday`, `blocks`, `worktime`, `sessions`, `summary`, `range`, `all_events` |
| `memory` | `cursor`, `project`, `tenant`, `at`, `history`, `timeline` (not with `history`, `grep`, `deleted`), `grep`, `deleted`, `raw`, `limit` |
| `status` | none |
| `timeline` | `cursor`, `since`, `until`, `project`, `repo`, `host`, `tenant`, `actor` (default `human`, or `all`; with `all=true` and no `actor`: `all`), `all`, `text_width` (default 160), `fields` (default `event_id,ts_local,session_id,project,actor,input_kind,kind,text,text_truncated`; `all` for every key; a name given twice counts once, empty means the default; fewer keys mean fewer pages: for an overview of a whole day use `fields: "ts_local,actor,text"` with `text_width: 80`), `limit` (leave out for all; large windows come in pages) |
| `handoff` | `project` (one project; default that of the directory the server was started in, or the one it is locked to), `tenant` (required when the project has several), `include_user`, `json`, `sessions` (default 10), `max_bytes` (default 16384, at most 32768; not with `json`) |

The arguments are the flags of the command (`by_session` is `--by-session`). `search` takes `type` as `--type` does: `event` (default), `input`, `answer`, `tool_call`, `tool_result`, `image`, `document`, `file`, `session`, `memory`, an array or a comma-separated string; hits come grouped by type, `limit` applies **per type**, and every hit has a `type` field. The tool names and arguments are stable like the commands: they only grow within a major version (v1.5.0 replaced the cut-off results of v1.4 by pages).

- **Pages instead of cuts.** The first content item of every tool result is at most 32 KiB (Claude Code accepts about 25,000 tokens) and always valid CLI JSON (the Markdown of `handoff` always fits; its `json` has no pages: over the limit it loses entries of `commands`, `files`, `refs` and `branches` and the ends of long texts, flagged with `truncated:true`). A larger result comes as **pages**: each page is complete CLI JSON with whole entries of one list (the `days` of `stats` with `worktime`, `workday` or `period`; the `groups` of `stats` with `tools` (their counts always sum to `total`, which is on every page); `by_day` otherwise; the `events` of `show`; the rows of `search`, `sessions` and `memory`), and every other field, above all the **totals, stays whole on every page**. `page`, `next` and `hint` are in the **second** content item, not in the JSON of the first; it says which page it is, `{"page":{"index":2,"of":5,"unit":"days","from":8,"to":16,"total":31},"next":{"cursor":"..."},"hint":"..."}`. To get the next page, call the **same tool with the same arguments plus `cursor`** set to `next.cursor`, unchanged; the last page has no `next`. All pages together are exactly the full result, so sums over several pages are right: add up the entries of the paged list, never the totals. A cursor that does not fit is a `usage` error that says why: `invalid cursor` (pass `next.cursor` unchanged), `cursor belongs to a different query` (other arguments than the call that returned it: use the same ones or start again without it) or `the result changed since this cursor was issued` (new data in the archive: start again without it). To need fewer pages, narrow first: a smaller range (`month`, `since`, `until`, `range`), `sessions` or `summary` off, a smaller `limit`. Only a single entry that alone exceeds 32 KiB loses detail (the `refs` and `sessions` lists and long texts, flagged with `truncated:true` and `cut`); lists with sums and all numbers stay whole, and if that is not enough the call is a `usage` error telling you to narrow (a shorter period, `sessions` or `summary` off).
- **Errors.** A failed call has `isError` set and the CLI's error object as text, `{"error":{"kind":"usage","message":"..."}}`, with the same `kind` values. A `db` error or a message with *migrate* means the archive is missing or has an older schema: tell the user to run `total-recall migrate`; call `status` to see the schema version. The server opens the archive anew on every call, so it keeps working after `maintenance` or `migrate` replaced the file.

## Cost notes

- Put `LIMIT` on every exploratory query. The archive can hold hundreds of thousands of events, and a single session can have tens of thousands.
- `events.text` of tool results is truncated to 4 KiB. `events.raw` is the whole original JSON line, redacted and zstd-compressed, with the data of images and documents replaced by `blob:sha256:<hash>` references; read it with `raw_text(raw)`, and never select it in a list query. `blobs.data` is the attachment data: never select it in a list query either, `total-recall blob HASH --out FILE` writes one. The same goes for `session_meta.raw`: filter by `type` and `session_id` first, then `raw_text(raw)` on a few rows.
- `show SESSION` without limits prints the whole session. Check `events` and `human_events` in `sessions --json` first, then window with `--since`/`--until`, page with `--limit`/`--offset`, or start at the `event_id` of a search hit with `--from-event`. `--all` adds tool calls, tool results, automation and system events and multiplies the volume.
- `search` returns 20 hits by default, per type (`--limit N` for more); with `--by-session` the limit keeps the N sessions with the latest hits (`--order hits`: the most hits), still listed oldest first. Narrow with `--since`, `--until`, `--repo`, `--project`, `--actor`, `--session`.
- `search --type session,memory WORDS` finds sessions by their title and what the agent noted in its memory; `event` stays the default. Branch on the `type` field of each hit. To find what you asked for yourself use `--type input`; to find what the agent said `--type answer`; `tool_call`, `tool_result`, `image`, `document` and `file` (the content of backup copies of edited files) narrow further. `attachment` and `meta` are reserved type names and not searchable.
- When listing many rows, select `snippet(events_fts, 0, '[', ']', '…', 16)` or `substr(text, 1, 300)` instead of `text`.

## Schema and pitfalls

### Time stamps

All times in the database are UTC ISO 8601 text with `T` and `Z`: `2026-10-05T21:30:00.000Z` (`events.ts`, `sessions.started_at`, `sessions.ended_at`). Tables printed by the CLI show local time; take times for a window from JSON, not from a table.

**Pitfall:** `datetime('2026-10-05 23:00', 'utc')` yields `2026-10-05 21:00:00`, a layout that never matches `ts` in a string comparison (the space sorts before `T`, so the window is empty or wrong). Convert a local clock time to the stored layout with:

```sql
WHERE ts >= strftime('%Y-%m-%dT%H:%M:%fZ', '2026-10-05 23:00', 'utc')
  AND ts <  strftime('%Y-%m-%dT%H:%M:%fZ', '2026-10-06 00:00', 'utc')
```

The `'utc'` modifier interprets the literal in the machine's time zone. Date-only literals are safe without conversion: `ts >= '2026-10-05' AND ts < '2026-10-06'` is that UTC day.

`events.ts_local` is the same instant in the configured zone (`timezone`, default `Europe/Berlin`), e.g. `2026-10-05T23:30:00.000+02:00`. Local day: `substr(ts_local, 1, 10)`; local window inside one session: `ts_local >= '2026-10-05T23:00' AND ts_local < '2026-10-06T00:00'` (no index on `ts_local`). For display, `datetime(ts, 'localtime')` converts with the machine's zone.

### Actors

`events.actor`: `human` = typed by the user (also `!cmd` bash input and pasted content); `agent` = the assistant; `peer` = another agent session, a subagent hand-back, or a task a coordinating agent typed or pasted into the session (matched by the configured `peer_prefixes` / `peer_paste_headers`); `automation` = scheduled prompts, text another session typed into this one with a tool call shortly before (a coordinator running `herdr agent prompt` or `tmux send-keys`), and the first prompt of a worker session another session started with `herdr agent start` and handed a prompt from a file or variable, system reminders, slash-command plumbing, continuation summaries; `tool` = tool results. "What did the user say or decide" is `actor = 'human'`; the agent's conclusions are `actor = 'agent' AND kind = 'message'`. Ignore `automation` when counting real work.

### Input kind

`events.input_kind` tells, for `actor = 'human'`, how the input reached the harness: `typed` (keyboard of the session), `pasted` (contains a pasted block, image or document, also as a bare placeholder such as `[Image #2]`, for example a review handed over from another session), `bash` (`!cmd` input) or `remote` (sent through Remote Control). Dictation into the input field counts as typed (the harness cannot tell it from typing). NULL = unknown (the event has no raw line, so typed cannot be told from remote) or not a human input. Do not guess from the text with `LIKE` patterns: filter `input_kind IN ('typed', 'remote')` for what a person wrote, and count NULL on its own, never as typed. `show --json` and `search --json` carry the field as `input_kind`; `show` in text prints it behind the actor, `human (pasted)`.

### Subagents

Subagents are separate sessions with `parent_id` set and a native id like `agent-a01`. `sessions` hides them unless `--subagents`. Exclude them with `parent_id IS NULL` when counting sessions, but keep them when searching: their events carry the subagent's session id, not the parent's, and the decisive conversation may be there.

### Continuations and accounts

A resumed session is a new session: `continued_in` of the old one holds the full id of the new one (the new one may not be archived yet), and `sessions --json` derives `continued_from` the other way round. Follow the chain with `show` to read a piece of work that spans several sessions. `account_id` and `organization_id` say which harness account the session ran on; one account can belong to several organizations (a single and a team subscription), so a login is the pair. `sessions --account NAME|ID` filters by it, `stats --by account` groups by it, and the accounts can be named and put into groups (`[[account]]`, `[accounts]` or a login registry): `--account-group G` filters `sessions`, `search` and `stats`, `stats --by account-group` groups by it. In a central archive of a pool (live sync), `--host H` keeps the sessions of one host in `sessions`, `search`, `timeline` and `stats`, `stats --by host` groups by host, and `show` names the host of a session that came from another host; the hosts sum to the total. Subagent sessions count with the login of their parent. `unknown` is a session without any login, i.e. archived before the harness wrote the record. Archives written before schema v4 get both after `total-recall ingest --all --reread`.

A session can belong to a tenant (the user's client or `privat`; `[[tenant]]` rules and the `tenant` of `[[account]]` assign it, schema v16). `sessions --tenant NAME`, `search --tenant NAME`, `memory --tenant NAME` (project memory, schema v18) and `stats --tenant NAME` keep one tenant (also with `--workday` and `--worktime`: that tenant's days and working time alone), `stats --by tenant` splits by it (`(review)`: sessions on the review list, `(none)`: not assigned; the keys add up to the whole). `total-recall tenant list` shows the tenants with their sessions, `tenant review` the sessions on the review list with reason and candidates. Do not assign tenants (`tenant set`) unless the user asks: it writes to the archive.

`stats --harness NAME` keeps the sessions of one harness (`claude`, `crush`, `opencode`, `vibe`, ...), like `sessions --harness` and `search --harness`; not with `--tools` or `--day` (since v1.20.0).

### Computed fields of `sessions --json`

`repo`, `duration_seconds`, `human_events`, `agent_events` and `events` are computed by the command. They are **not** columns of the `sessions` table; `SELECT s.events FROM sessions s` fails with `no such column`. In SQL use `coalesce(git_remote_url, git_root, cwd)`, `julianday(ended_at) - julianday(started_at)` and counts over `events`. `display_name` is a generated column and works in SQL.

### Tables and views

The schema is not part of the stable interface: tables, columns and views may change in a minor version (v1.2.0 replaced `source_path` with `source_id` and made `raw` a BLOB; v1.3.0 added `blobs`). The release notes name every change. Inspect the live schema if anything here does not match:

```sh
total-recall sql --json "SELECT name, sql FROM sqlite_master WHERE type IN ('table','view')"
```

#### `sessions`

| column | meaning |
|---|---|
| `id` | PK, `<harness>:<native id>` |
| `harness` | e.g. `claude` |
| `harness_version` | last seen harness version |
| `native_id` | session id of the harness |
| `parent_id` | parent session for subagents, else NULL |
| `name` | explicit title set by the user (Claude `/rename`), authoritative |
| `ai_title` | title generated by the harness |
| `agent_name` | name of a subagent |
| `display_name` | generated: `COALESCE(name, ai_title, agent_name)`; use this for display |
| `cwd` | first seen working directory |
| `git_root` | main repository root (worktrees resolved to the main repo) |
| `git_remote_url` | normalized, e.g. `https://github.com/owner/repo`, no credentials |
| `git_branch` | last seen branch |
| `model` | last seen model |
| `started_at` | first event time (UTC) |
| `ended_at` | last event time (UTC) |
| `continued_in` | full id of the session this one was continued in, else NULL (the target may be missing) |
| `account_id` | account the session ran on (Claude: `accountUuid`), else NULL |
| `organization_id` | organization of that account, else NULL |
| `host` | host of a pool the session came from in a central archive (live sync, schema v13); `''` = ingested on this machine (the archive's own host is `archive_meta` key `host`) |
| `tenant` | tenant (Mandant) the session belongs to (schema v16), NULL without one: not assigned yet, or on the review list (`tenant_review`) |
| `tenant_source` | where `tenant` comes from: `rule` (`[[tenant]]`), `account` (`tenant` of `[[account]]`), `manual` (`tenant set`; never changed by ingest or recompute), else NULL |
| `tenant_review` | why the session has no tenant: `ambiguous` (rules of several tenants match), `no_match` (no rule, no account tenant), else NULL |
| `tenant_candidates` | with `ambiguous`: the tenants of the matching rules as a JSON list, sorted; else NULL |
| `changed_rev` | revision of the row's last insert or change (change tracking, schema v12; `archive_meta` key `revision`), NULL for rows unchanged since before v12; for copies of the archive, not for queries |
| `assign_rev` | revision of the session's insert or of the last change of its tenant or project (`tenant`, `tenant_source`, `parent_id`, `cwd`, `git_root`, `git_remote_url`; schema v17), not of a new title or end; the revision of a day of `/v1/worktime` takes it instead of `changed_rev`; NULL for sessions unchanged since before v12; not for queries |

#### `events`

| column | meaning |
|---|---|
| `seq` | INTEGER PK, insertion order; `events_fts.rowid` refers to it |
| `id` | unique event id, `<harness>:<native id>` (plus `#<block>` for multi-block messages) |
| `session_id` | FK to `sessions.id` |
| `ts` | time stamp (UTC) |
| `ts_local` | same instant in the configured time zone, with offset |
| `kind` | `message`, `tool_use`, `tool_result`, `system`, `meta` |
| `role` | `user`, `assistant`, `system`, `tool` |
| `actor` | `human`, `agent`, `peer`, `automation`, `tool` (see *Actors*) |
| `input_kind` | `typed`, `pasted`, `bash`, `remote` for human events, NULL if unknown or not human (see *Input kind*) |
| `text` | readable, redacted text; tool results truncated to 4 KiB |
| `tool_name` | for `tool_use` |
| `model` | model of the assistant message |
| `tokens_in` | input tokens: fresh input plus cache writes plus cache reads, NULL if unknown |
| `tokens_cache_read` | the cache-read part of `tokens_in`, NULL if unknown (events without usage, or archived without `raw`) |
| `tokens_cache_write` | the cache-write part of `tokens_in`, NULL if unknown |
| `tokens_out` | output tokens, NULL if unknown |
| `source_id` | `sources.id` of the transcript file the line came from (`JOIN sources s ON s.id = e.source_id` for the path) |
| `source_offset` | byte offset of the line in that file |
| `raw` | the whole original JSON line as a zstd-compressed BLOB, redacted; the base64 data of images and documents is replaced by `blob:sha256:<hash>` (table `blobs`). `raw_text(raw)` gives the JSON text. NULL with `store_raw = false`, above `ingest.raw_max_bytes` (default 0 = no limit), or for lines archives before v1.3.0 dropped for their size; archives from before v1.3.0 hold an extract (type, ids, `message`, `toolUseResult`) until `ingest --all --reread --rewrite-raw` ran |
| `raw_truncated` | 1 if `raw` was dropped because of its size (`text` is still filled) |
| `changed_rev` | revision of the row's last insert or change (change tracking, schema v12; `archive_meta` key `revision`), NULL for rows unchanged since before v12; for copies of the archive, not for queries |

#### `blobs` and `event_blobs`

Attachments (images and documents pasted by the user or returned by tools), once per content hash, since schema v6.

| column | meaning |
|---|---|
| `blobs.sha256` | hex SHA-256 of the data, primary key; `event_blobs.sha256` and the `blob:sha256:<hash>` references in `raw` point here |
| `blobs.media_type` | e.g. `image/png`, `application/pdf` |
| `blobs.bytes` | size as delivered |
| `blobs.encoding` | `''` (stored as delivered: PNG, JPEG, …) or `zstd` (PDF, text, …); `total-recall blob` decodes |
| `blobs.data` | the bytes; never select it in a list query |
| `event_blobs.event_id` | `events.id` of the event whose line carried the attachment |
| `event_blobs.position` | order of the references in that line |
| `event_blobs.sha256` | the blob |

The event's `text` has a placeholder like `[image image/png 34.2 KiB]`; `show --json` lists `attachments` per event; `total-recall blob HASH --out FILE` writes the data.

#### `events_fts`

FTS5 index over `events.text` (external content, `rowid` = `events.seq`).

| column | meaning |
|---|---|
| `text` | the indexed text; `snippet(events_fts, 0, …)` and `rank` work as usual |

#### `memory_projects`, `memory_files`, `memory_versions` and `memory_fts`

The project memory of the harness (Claude Code: the `memory/*.md` files of every project), versioned, since schema v8. Not conversation, no events, not in `events_fts` or any statistic. Prefer `total-recall memory`; the tables are for SQL.

| column | meaning |
|---|---|
| `memory_projects.id` | primary key |
| `memory_projects.harness` | e.g. `claude` |
| `memory_projects.key` | the harness's native project key (Claude Code: the project directory name, the cwd with every non-alphanumeric character as `-`) |
| `memory_projects.cwd` | the project's working directory, NULL while unknown; join `dirs` on `cwd` for the git root |
| `memory_projects.tenant` | tenant (Mandant) of the memory (schema v18), NULL without one: not assigned yet, or on the review list (`tenant_review`) |
| `memory_projects.tenant_source` | `rule` (`[[tenant]]`) or `account` (the logins of the project's sessions), else NULL |
| `memory_projects.tenant_review` | why it has no tenant: `ambiguous` or `no_match`, else NULL |
| `memory_projects.tenant_candidates` | with `ambiguous`: the possible tenants as a JSON list, sorted; else NULL |
| `memory_projects.changed_rev` | revision of the row's last insert or change (change tracking, schema v18), NULL for rows unchanged since before v18; for copies of the archive, not for queries |
| `memory_files.id` | primary key, `rowid` of `memory_fts` |
| `memory_files.project_id` | `memory_projects.id` |
| `memory_files.path` | path relative to the memory directory, e.g. `MEMORY.md` |
| `memory_files.sha256` | the current content in `blobs` (redacted Markdown); NULL when the file is deleted |
| `memory_files.size` | size on disk at the last scan (change detection) |
| `memory_files.mtime` | mtime on disk at the last scan (change detection) |
| `memory_files.changed_rev` | revision of the row's last insert or change (change tracking, schema v12; `archive_meta` key `revision`), NULL for rows unchanged since before v12; for copies of the archive, not for queries |
| `memory_versions.seq` | primary key, order of the versions |
| `memory_versions.file_id` | `memory_files.id` |
| `memory_versions.ts` | time of the version: the file's mtime, for a deletion the scan that noticed it (UTC) |
| `memory_versions.observed_at` | the scan that recorded it (UTC) |
| `memory_versions.sha256` | the content in `blobs`; NULL for a deletion |
| `memory_versions.bytes` | size of the content |
| `memory_versions.changed_rev` | revision of the row's last insert or change (change tracking, schema v12; `archive_meta` key `revision`), NULL for rows unchanged since before v12; for copies of the archive, not for queries |
| `memory_fts.text` | FTS5 index over the current content of every existing file (`rowid` = `memory_files.id`) |

#### `exchanges`

View: one row per human message with the last agent reply (`role = 'assistant'`, `kind = 'message'`) before the next human message of the same session. Seven columns:

| column | meaning |
|---|---|
| `session_id` | session of the pair |
| `ts` | time of the request (UTC) |
| `request` | text of the human message |
| `response` | text of the agent reply, NULL if none |
| `request_id` | `events.id` of the request |
| `response_id` | `events.id` of the reply, NULL if none |
| `response_ts` | time of the reply (UTC), NULL if none |

#### `daily_activity`

View: per local day (configured zone) and session.

| column | meaning |
|---|---|
| `day` | `YYYY-MM-DD` local |
| `session_id` | |
| `repo` | `git_remote_url`, else `git_root`, else `cwd` |
| `human_events` | count of `actor = 'human'` |
| `agent_events` | count of `actor = 'agent'` |

#### `session_meta`

Harness records that are no message but belong to a session (since schema v7): context the harness injected (Claude Code: `attachment` records such as the instructions files, @-mentioned files, hook output, the system prompt as `prompt_snapshot`), text queued while the agent worked (`queue-operation`), the session's modes, pull request (`pr-link`), cost (`cost-state`), the system prompt and tool definitions per request shape (`api-request-shape`), file-history snapshots, the workflow journal, and record types the adapter does not know. One row per record, the same content once per session; no event, not in `events_fts`, in no statistic.

| column | meaning |
|---|---|
| `seq` | PK, insertion order |
| `id` | `<harness>:<record id>`, or `<harness>:<hash>` for a record without an ID |
| `session_id` | FK `sessions.id` |
| `ts` | UTC, NULL for records without a time stamp |
| `type` | record type of the harness, e.g. `attachment`, `pr-link` |
| `source_id` | `sources.id` of the transcript file the record came from |
| `source_offset` | byte offset of the line in that file |
| `raw` | the whole JSON line as a zstd-compressed BLOB, redacted; `raw_text(raw)` gives the text. Never select it in a list query. Large values the harness repeats every turn (Claude Code: `shape` of `api-request-shape`, `attachment.systemPrompt` of `prompt_snapshot`) are replaced by `blob:sha256:<hash>`: the value is in `blobs` (media type `application/json`, redacted, once per content across sessions), `meta_blobs(meta_id, position, sha256)` links them, `total-recall blob HASH` prints it |
| `changed_rev` | revision of the row's last insert or change (change tracking, schema v12; `archive_meta` key `revision`), NULL for rows unchanged since before v12; for copies of the archive, not for queries |

Example, the pull requests a session worked on: `SELECT DISTINCT json_extract(raw_text(raw), '$.prUrl') FROM session_meta WHERE type = 'pr-link' AND session_id = 'claude:…'`.

#### Housekeeping tables

`sources` (`id`, `path`, `harness`, `size`, `mtime`, `offset`, `ingested_at`): ingested transcript files, referenced by `events.source_id`. `dirs` (`cwd`, `git_root`, `git_remote_url`, `resolved_at`): cache of git lookups. `schema_version` (`version`): schema version of the database.

### Other caveats

- **Redaction:** secrets were masked before storage as `«redacted:<kind>»`. The originals are gone; still treat the content as confidential.
- **Coverage:** data starts when ingestion started. The harness deletes old transcripts (Claude Code: `cleanupPeriodDays`), so sessions before the first ingest may be missing. Absence is not proof that no work happened.
- **Session duration** is `ended_at - started_at` including idle time: an upper bound, not worked time. `stats --worktime` estimates worked time from the gaps between the user's messages: a lower bound, because meetings and work without an agent leave no messages.
- If results look empty, run `total-recall status --json` to confirm the DB path and that ingestion is current.

## Scope

The archive holds **conversation**, not artifacts (the project memory of the harness is the exception: `memory`). Files, READMEs, design documents and code are in the repositories, where they are faster to read and more current. Use the archive for the why and when: what was asked, what was decided, what was tried, in which session and repo.

## Commands

| Command | Use it for |
|---|---|
| `total-recall status --json` | DB path, host and archive ID, size, page size, schema version (`migration_pending` when the archive is older than the binary: ingestion is paused until the user migrates), counts, last ingest, last backup, errors of the last 24h (`--all-errors` for all, `--errors N` caps the lines) |
| `total-recall pool --json [--dir D] [--cache C]` | the pool directory (`[backup] pool_dir`): per host folder the newest backup, unpacked into a cache once and read without writing; what the archive says about itself (host, ID, schema, sessions, events) and `problems` when the copy does not fit (archive names another host, the same archive in two folders, schema before v11) |
| `total-recall sql --json "SELECT …"` | read-only SQL (`mode=ro`, `PRAGMA query_only`); `--format table\|json\|jsonl\|csv`, `--no-truncate` |
| `total-recall sessions --json [--since D] [--until D] [--repo R] [--harness H] [--name N] [--account A] [--account-group G] [--project P] [--has-attachment[=image\|document] [--actor A]] [--limit N] [--subagents] [--all-sessions]` | sessions newest first; `--has-attachment` keeps the sessions with an image or a document (the kind goes after `=`; `--actor` says whose event carries it, e.g. `human` for what the user pasted, `tool` for screenshots of tool results) and `attachment_count` counts those attachments; `--name` is a substring of the display name; `--account` is a configured name, an account id or a prefix of it; `--all-sessions` includes sessions without events |
| `total-recall show SESSION --json [--since D] [--until D] [--limit N] [--offset N] [--from-event ID] [--all]` | conversation of one session; without bounds the whole session; `--from-event` starts at the `event_id` of a search hit; every event lists its `attachments` |
| `total-recall blob HASH --out FILE` (or `--json`) | writes an attachment (image, document) of the archive to FILE, or prints a JSON value of a meta record (a system prompt) to stdout; `HASH` from `show` (`attachments[].sha256`, a unique prefix suffices) or from `session_meta.raw`; `--json` prints type, size and the events, meta records and memory files (`memory`: `project`, `project_key`, `harness`, `path`, `ts`) that refer to it. Only when the user asks for the picture, document or prompt itself |
| `total-recall memory --json [--project P] [--tenant NAME] [--at D] [--deleted]` | what the agent remembers: the memory files of every project the harness keeps outside the transcripts (Claude Code: `memory/*.md`), as they are now or were at `D`; `--project` matches the project name, path or harness key (exactly, else as a part); `total-recall blob SHA256` prints a file's content. Use it when the user asks what the agent remembered or noted about a project |
| `total-recall memory --timeline --json [--project P] [--tenant NAME] [--at DATE]` | every change of every memory file in one call, newest first, like the timeline of the TUI: `kind` added, changed or deleted, `delta_bytes`, the hashes of the version and of the one it replaces; instead of one `--history` call per file; MCP: `memory` with `timeline` |
| `total-recall memory --history FILE --json [--project P] [--tenant NAME]` | the versions of one memory file, oldest first, deletions included (`sha256` null); `--project` when the file name is in several projects |
| `total-recall memory --grep WORDS --json [--project P] [--tenant NAME] [--raw] [--limit N]` | full-text search over the current content of the memory files, best first, with snippets; the same as `search --type memory` |
| `total-recall handoff [PROJECT] [--tenant NAME] [--sessions N] [--max-bytes N] [--include-user] [--json]` | the overview of one project for an agent that takes it over, as Markdown (at most 16 KiB) or uncut as JSON; see *Taking over a project* |
| `total-recall search [WORDS] --json [--type T[,T…]] [filters as sessions] [--project P] [--actor A] [--tool NAME] [--session ID] [--raw] [--has-attachment[=image\|document]] [--limit N]` | full-text hits with snippets; `--has-attachment` keeps the events (and sessions) with an image or document, each event hit lists its `attachments` and `attachment_count`, and **without WORDS** it lists the newest events with attachments (how to find pasted images and documents; the kind goes after `=`); all words must match; `--raw` passes FTS5 syntax through. `--type` picks what is searched: `event` (default: messages, tool calls, tool results), `input` (what the human typed or pasted), `answer` (messages of the agent), `tool_call` (`--tool NAME` keeps one tool), `tool_result`, `image` and `document` (events with such an attachment; without WORDS the newest), `file` (content of the backup copies of edited files), `session` (name, title, agent name), `memory` (current memory files); hits come grouped by type in the order given, each with `type`; `--limit` counts per type; `--project` narrows every type to a project (name as in `stats --by project`, else a part of name, path or remote URL). A flag that does not apply to a selected type is a `usage` error |
| `total-recall search WORDS --by-session --json [same filters] [--order first_hit\|hits]` | one row per session with first and last hit, hit count and the snippet of the first hit; oldest first, or most hits first; type `event` only |
| `total-recall timeline --json [--since T] [--until T] [--project P] [--repo R] [--actor human\|agent\|…\|all] [--all] [--text-width N] [--fields F] [--limit N]` | what happened in a time window across all sessions, oldest first; default the human's messages, so "was the evening after 20:00 still work, and on what?" is one call. `--since`/`--until` take a time (`YYYY-MM-DDTHH:MM`, local) or a date and `--since` must be before `--until`; an unknown `--actor` is a `usage` error; `--all` without `--actor` means every actor; each event has `ts` (UTC), `ts_local`, `session_id`, `session_name`, `project`, `repo`, `actor`, `input_kind` (typed, pasted, bash, remote; null for other actors or when unknown), `kind` and `text` (one line, cut to `--text-width`; `text_chars` and `text_truncated` say so; `--fields` keeps only some keys, the MCP tool defaults to a compact set without `ts`, `session_name`, `repo` and `text_chars` so that a day needs fewer pages). Lists exactly the events `stats` counts as `human` in the same window |
| `total-recall stats --json --month YYYY-MM` (or `--since/--until`) | totals per day, repo and weekday x hour |
| `total-recall stats --json --period day\|week\|month [--by project\|agent\|directory\|account\|account-group\|host] [--account-group G] [--host H] [--top N]` | time series per period, optionally per key (`host`: the hosts of a pool in a central archive; `account`: one login = account in one organization, configured names, else `account/organization` ids, `unknown` without one; `account-group`: the configured group, `ungrouped` without one); the keys sum to the total |
| `total-recall stats --tools --json [--by day\|session\|repo\|project] [--top N] [--path GLOB [--path-in paths\|all]] [--since D] [--until D]` | number of `tool_use` events per tool (`by_tool`), optionally per group (`groups[].by_tool`); groups and tools always sum to `total`, `--top` folds the rest into `other` (the smallest groups with `--by`, else the least used tools of `by_tool`). `--path` filters on the call's arguments: file tools must match the whole path (`*/dir/*`), Bash anywhere in the command; by default only calls of tools whose argument is a path or a command (Bash, Read, Edit, MultiEdit, Write, Glob, Grep, LS and Vibe's `file_system.*` and `process.start`) are checked, so messages and prompts that merely name a path do not count; `--path-in all` checks every call (the JSON has `path_in`). Arguments are cut at 1 KiB, so a path behind the cut is missed. Use it instead of ad-hoc `sql` to compare Bash with Edit/Write or to measure a new tool before and after |
| `total-recall stats --json --workday [--range today\|this-week\|last-week\|this-month\|last-month] [--all-events] [--blocks] [--projects]` | first and last activity per day with span and target; `--projects` adds the counted events and active minutes per project (the numbers behind the colours of the TUI's activity view; they add up to `human` + `agent` of the day); `--blocks` adds the blocks of activity per day (a gap above `[work] block_gap`, default 30m, ends a block) with their sum and the pauses, for booking attendance |
| `total-recall stats --json --day DATE [--all-events]` | one day chronologically (DATE is YYYY-MM-DD, `today` or `yesterday`): span, `block_seconds`, `break_seconds`, target and diff, the events by `human` and `agent`, the `blocks` with start, end, `seconds`, `events`, `single`, their `projects` (with seconds that add up to the block's) and `sessions`, the `categories` of the day (`raw_seconds`, `rounded_seconds`, as `--worktime`; **they add up to the rounded day time**) and the `projects` of the day (`raw_seconds` add up to the raw day time; their `rounded_seconds` do **not** add up with `rounding_scope` category: sum the categories instead). The numbers equal `--workday --blocks` and `--worktime` for that day. Use it for booking time and wrapping up a day; MCP: `stats` with `day` |
| `total-recall stats --json --worktime [--range …] [--since D] [--until D]` | estimated working time per day, category and project for timesheets, raw and rounded, with the sessions of every cell, the issue/PR references of their titles and the user's messages (`refs`) and a booking text (`text`); `--sessions` and `--summary` add them to the text output. Only gaps between the user's own messages are counted (up to 20m in full, longer ones 3m), so meetings and work without an agent are missing: a lower bound |
| `total-recall chart <calendar\|projects\|punchcard\|worktime\|all> [--month YYYY-MM] [--out DIR] [--format svg\|png]` | figures for a monthly report as files (`<YYYY-MM>-<chart>.svg`); counted like `stats`. Only when the user asks for a picture |
| `total-recall doctor --json [--days N]` | format drift of the transcripts; exit 2 = findings. Not needed for queries, except for setup: each report has, apart from the findings, `hints[]` (`project`, `key`, `missing`: `project` and/or `category`, `last_active`): projects with own messages in the last N days (default 30) that no `[[project]]` matches or no `[[worktime.category]]` covers. Hints are no findings: they never change the exit code (0 with hints only); `backup_hint` (object or `null`) says the backup directory is in an iCloud / file provider domain; `account_hints` (list of texts) names login-registry entries that were skipped or collide; `linked_sources` counts transcripts recorded twice through a linked path (`maintenance --merge-linked-sources` merges them) |
| `total-recall config show --json` | the effective configuration with the origin of every value (`default`, `file`, `env`, `flag`), `problems`, the `catalog` of all keys (kind, allowed values, default, help) and the `[[project]]` definitions as `projects`; read-only |
| `total-recall config projects --json [--preview --name N --match P…]` | the project definitions with paths and sessions, every project key of the archive with its project, and the keys without one (sessions of definitions + `unassigned` = `totals`); `--preview` checks a draft definition against the archive without saving; read-only |
| `total-recall doctor --setup --json` | the setup checks of the TUI (config, hooks, MCP entry, binary, backup directory, transcripts, archive) with `ok`, `warn`, `text`, `fix`; read-only, exit 0 whatever they say |
| `total-recall llm --skill` | prints this document |

Not for agents: `config set`, `config unset` and `config project add|set|rm|move` change the user's `config.toml` (never the archive); run them only when the user asks for exactly that change. `ingest`, `reindex --actors`, `backup`, `migrate` and `maintenance` write to the archive or rebuild it (`maintenance` and `migrate` lock it and the hooks skip meanwhile). When `status` reports `migration_pending` or a small `page_size`, tell the user which command to run; do not run it yourself.

Every read command takes `--format table|json|jsonl` (`sql` also `csv`), `--json` and `--no-truncate`. Global flags: `--db PATH`, `--config PATH`, `--tz ZONE` (default `Europe/Berlin`; used by `stats`, day boundaries and displayed times).

### JSON fields

#### `sessions --json`

One object per session.

| field | meaning |
|---|---|
| `id` | column |
| `harness` | column |
| `native_id` | column |
| `host` | computed: host of the session in a pool, the one it came from in a central archive (`sessions.host`), else the archive's own host; `null` without one |
| `parent_id` | column; `null` for top-level sessions |
| `display_name` | generated column |
| `name` | column |
| `ai_title` | column |
| `agent_name` | column |
| `cwd` | column |
| `git_root` | column |
| `git_remote_url` | column |
| `repo` | computed: `git_remote_url`, else `git_root`, else `cwd` |
| `git_branch` | column |
| `model` | column |
| `harness_version` | column |
| `started_at` | column (UTC) |
| `ended_at` | column (UTC) |
| `duration_seconds` | computed: `ended_at - started_at` |
| `human_events` | computed: count of `actor = 'human'` |
| `agent_events` | computed: count of `actor = 'agent'` |
| `events` | computed: count of all events |
| `attachment_count` | computed: attachments of the session (images and documents); with `--has-attachment` those of the kind and `--actor`; `0` without |
| `continued_in` | column; `null` without a continuation |
| `continued_from` | computed: the session whose `continued_in` is this one (the latest started, if several); `null` without |
| `account_id` | column; `null` if unknown |
| `organization_id` | column; `null` if unknown |
| `account` | computed: the name the config (`[[account]]`, `[accounts]`) or the login registry gives the login (account + organization); `null` without one. Subagent sessions take the login of their parent |
| `organization` | computed: the name of the organization alone; `null` without one |
| `account_group` | computed: the group of the login; `null` without one |
| `tenant` | tenant (Mandant) of the session; `null` on the review list or while unassigned (since v1.17.0) |
| `tenant_source` | where `tenant` comes from: `rule`, `account` or `manual`; `null` without a tenant |
| `review_reason` | why a session without a tenant is on the review list: `ambiguous` or `no_match`; `null` otherwise |
| `review_candidates` | with `ambiguous`: the tenants of the matching rules, sorted; `[]` otherwise |

#### `show --json`

| field | meaning |
|---|---|
| `session` | the session as in `sessions --json` |
| `forked_from` | `show`, next to `session`: the session this one was forked from (Vibe), whose copied messages are only in the source; else `null` |
| `session_usage` | what the harness itself keeps about the model use when its events carry no tokens (Crush, Vibe), else `null`; numbers the harness does not keep are `null`. Crush: `harness`, `cost` (sum of the session, `cost_scope` `"session"`), `context_tokens` and `last_output_tokens` (values of the last step, not sums; `tokens_scope` `"last_step"`). Vibe: `input_tokens` (cached included), `cached_input_tokens` and `output_tokens`, sums of the session (`tokens_scope` `"session"`), no cost |
| `events` | array of events, oldest first |

#### `show --json` events[]

| field | meaning |
|---|---|
| `id` | `events.id` |
| `ts` | UTC |
| `kind` | see `events.kind` |
| `role` | see `events.role` |
| `actor` | see `events.actor` |
| `input_kind` | see `events.input_kind`; `null` if unknown or not a human event |
| `text` | readable text |
| `tool_name` | for `tool_use`, else `null` |
| `model` | `null` for human events |
| `tokens_in` | `null` if unknown |
| `tokens_out` | `null` if unknown |
| `attachments` | images and documents of the event's line: objects with `sha256` (for `total-recall blob`), `media_type`, `bytes` (as delivered), `position`; `[]` without |

#### `search --json`

One object per hit, grouped by type in the order of `--type`. Every hit has `type` and the core fields `session_id`, `session_name`, `repo`, `project`, `ts`, `snippet`, `rank`; the other fields depend on the type. This table is the type `event` (the default); `input`, `answer`, `tool_call`, `tool_result`, `image` and `document` have the same fields, only `type` differs.

| field | meaning |
|---|---|
| `session_id` | |
| `session_name` | display name of the session |
| `repo` | as in `sessions --json` |
| `event_id` | `events.id` |
| `ts` | UTC |
| `actor` | |
| `input_kind` | see `events.input_kind`; `null` if unknown or not a human event |
| `kind` | `message`, `tool_use`, `tool_result`, … |
| `tool_name` | the tool of a tool call (`Bash`, `Edit`, …), else `null`; `--tool` compares it without case |
| `actors` | only hits of type `event`, else `null`: the matches of the query per actor, `{"human":…,"agent":…,"peer":…,"automation":…,"tool":…}`, every key always present. The same object in every such hit; counts **all** matches, also those `--limit` cut off, so the five numbers add up to the number of event hits (with `--limit 0`) |
| `snippet` | matched words in `[…]` |
| `rank` | FTS5 rank, lower is better |
| `type` | `event` |
| `project` | project of the session as in `stats --by project` (a subagent counts with its parent); `null` without a directory |
| `attachments` | the event's attachments as in `show --json` plus `event_id` (the event the attachment is linked to: for the text of a message with images the image events of its transcript line, which is what `--has-attachment` finds too); with `--has-attachment=KIND` only that kind; `[]` without |
| `attachment_count` | number of `attachments` |

#### `search --type session --json`

A session whose name, title or agent name contains every word, newest first.

| field | meaning |
|---|---|
| `session_id` | |
| `session_name` | display name of the session |
| `repo` | as in `sessions --json` |
| `ts` | start of the session, UTC |
| `snippet` | the name, title or agent name that matched, words in `[…]` |
| `rank` | always `0` |
| `type` | `session` |
| `project` | as for `event` |
| `harness` | |
| `ended_at` | UTC |
| `events` | number of events |
| `attachment_count` | as in `sessions --json` |

#### `search --type file --json`

A backup copy of an edited file (Claude Code file history) whose text contains every word, newest first.

| field | meaning |
|---|---|
| `session_id` | session of the file-history record |
| `session_name` | display name of the session |
| `repo` | as in `sessions --json` |
| `project` | as for `event` |
| `ts` | time of the file-history record, UTC |
| `snippet` | text around the first word, words in `[…]` |
| `rank` | always `0` |
| `type` | `file` |
| `meta_id` | the file-history record that names the copy |
| `path` | the edited file; `null` if the record does not say |
| `sha256` | hash of the copy, for `total-recall blob` |
| `media_type` | `text/plain` |
| `bytes` | size of the copy |

#### `search --type memory --json`

A memory file whose current content matches, best first; the same files as `memory --grep`.

| field | meaning |
|---|---|
| `session_id` | always `null` |
| `session_name` | always `null` |
| `repo` | remote URL, git root or working directory of the project; `null` while unknown |
| `ts` | time of the current version, UTC |
| `snippet` | matched words in `[…]` |
| `rank` | FTS5 rank, lower is better |
| `type` | `memory` |
| `project` | project name as in `memory --json` |
| `project_key` | the harness's native key of the project |
| `path` | file path relative to the memory directory |
| `sha256` | content hash, for `total-recall blob` |

#### `search --by-session --json`

One object per session, sorted by `first_hit` (`--order hits`: by `hits` descending). The rows are aggregates of event hits, not hits, and have no `type`.

| field | meaning |
|---|---|
| `session_id` | |
| `display_name` | display name of the session |
| `repo` | as in `sessions --json` |
| `first_hit` | time of the earliest hit, UTC |
| `last_hit` | time of the latest hit, UTC |
| `hits` | matching events in the session |
| `snippet` | snippet of the earliest hit, matched words in `[…]` |

#### `memory --json`

One object per memory file, by project name and path; the version valid at `--at` (default now).

| field | meaning |
|---|---|
| `project` | project name as in `stats --by project`; the harness key while the project's directory is unknown |
| `project_key` | the harness's native project key |
| `memory_root` | the directory the memory lives in (Claude Code: the projects dir, links resolved); with one projects dir per account the same project can have memory in several, each its own; `null` while unknown |
| `project_path` | readable place of the memory directory (cwd, else git root, else decoded from the key and found on disk; `~` for home), as in the memory tab of the TUI; `null` while it cannot be told (never a guess) |
| `project_path_source` | `cwd`, `git_root`, `key` (decoded from the key, the only existing directory that fits) or `unknown` (then `project_path` is `null` and `project` is the key) |
| `harness` | e.g. `claude` |
| `tenant` | tenant (Mandant) of the project's memory; `null` on the review list or while unassigned (since v1.20.0) |
| `tenant_source` | where `tenant` comes from: `rule` or `account` (never `manual`); `null` without a tenant |
| `review_reason` | why the memory has no tenant: `ambiguous` or `no_match`; `null` otherwise |
| `review_candidates` | with `ambiguous`: the possible tenants, sorted; `[]` otherwise |
| `cwd` | the project's working directory, `null` while unknown |
| `git_root` | its git root, `null` without one |
| `path` | path relative to the memory directory |
| `sha256` | content hash (`total-recall blob SHA256`); `null` for a deleted file (`--deleted`) |
| `bytes` | size of the content |
| `deleted` | `true` for a deleted file |
| `changed` | time of this version (UTC) |
| `versions` | versions of the file up to then, deletions included |

#### `memory --history --json`

One object per version of the file, oldest first.

| field | meaning |
|---|---|
| `project` | as in `memory --json` |
| `project_key` | as in `memory --json` |
| `memory_root` | as in `memory --json` |
| `project_path` | as in `memory --json` |
| `project_path_source` | as in `memory --json` |
| `harness` | as in `memory --json` |
| `tenant` | as in `memory --json` |
| `tenant_source` | as in `memory --json` |
| `review_reason` | as in `memory --json` |
| `review_candidates` | as in `memory --json` |
| `path` | the file |
| `ts` | time of the version: the file's mtime, for a deletion the scan that noticed it (UTC) |
| `observed_at` | the scan that recorded the version (UTC) |
| `sha256` | content hash; `null` for a deletion |
| `bytes` | size of the content |
| `deleted` | `true` for a deletion |

#### `memory --timeline --json`

One object per change of any file of the selected projects, newest first (same time: later scan first). Every version is one event; the `delta_bytes` of a file add up to its size now (0 once deleted).

| field | meaning |
|---|---|
| `project` | as in `memory --json` |
| `project_key` | as in `memory --json` |
| `memory_root` | as in `memory --json` |
| `project_path` | as in `memory --json` |
| `project_path_source` | as in `memory --json` |
| `harness` | as in `memory --json` |
| `tenant` | as in `memory --json` |
| `tenant_source` | as in `memory --json` |
| `review_reason` | as in `memory --json` |
| `review_candidates` | as in `memory --json` |
| `path` | the file |
| `kind` | `added` (first version, or back after a deletion), `changed` or `deleted` |
| `ts` | time of the version (UTC), as in `memory --history` |
| `observed_at` | the scan that recorded it (UTC) |
| `sha256` | content hash; `null` for a deletion |
| `bytes` | size of the content, 0 for a deletion |
| `prev_ts` | time of the version it replaces; `null` unless `changed` |
| `prev_sha256` | hash of the version it replaces; `null` unless `changed` |
| `delta_bytes` | change in size against the version before (negative when shrunk or deleted) |

#### `memory --grep --json`

One object per memory file whose current content matches, best first.

| field | meaning |
|---|---|
| `project` | as in `memory --json` |
| `project_key` | as in `memory --json` |
| `memory_root` | as in `memory --json` |
| `project_path` | as in `memory --json` |
| `project_path_source` | as in `memory --json` |
| `harness` | as in `memory --json` |
| `tenant` | as in `memory --json` |
| `tenant_source` | as in `memory --json` |
| `review_reason` | as in `memory --json` |
| `review_candidates` | as in `memory --json` |
| `path` | the file |
| `sha256` | hash of the current content |
| `changed` | time of the current version (UTC) |
| `snippet` | snippet with the matched words in `[…]` |

#### `handoff --json`

The parts of the Markdown, redacted and uncut. `harnesses[].sessions` add up to `sessions`; `memory.files` is the sum of `memory.notes`, `user_files`, `index_only` and `duplicates`.

| Field | Meaning |
|---|---|
| `project` | name of the project |
| `tenant` | the one tenant of the sessions, `null` when they have none |
| `directories` | its directories, that of the latest session first |
| `remote` | remote URL or `null` |
| `sessions` | number of top-level sessions |
| `harnesses` | `harness` and `sessions` of each |
| `first_start` | start of the first session (UTC) |
| `last_start` | start of the latest session (UTC) |
| `window` | `sessions` and `subagents` looked at for the fields `open`, `latest_sessions`, `files`, `commands`, `branches` and `refs` |
| `open` | sessions that end waiting for a reply: `session_id`, `started_at`, `reason` (`question` of the agent or `unanswered` message of the user), `text` |
| `memory` | `left_out` (`tenants` when the project has sessions of several tenants, else `null`), `files`, `notes` (`path`, `type`, `description`, `origins`, `changed`, `sha256`, `text`), `user_files`, `index_only`, `duplicates`, `other_tenant` (files left out with `--tenant` because their memory is not that tenant's; not in `files`) |
| `latest_sessions` | `id`, `harness`, `name`, `started_at`, `asked` (first typed message), `last_answer` |
| `files` | files changed by tool calls, `path` and `count`, highest first |
| `files_outside` | changes of files outside of the project, not in `files` |
| `commands` | shell commands, `command` and `count`, highest first |
| `branches` | git branches |
| `refs` | issues and PRs named in titles and messages |
| `same_remote` | `null`, else the same remote URL is also counted as other projects, whose sessions are not in the overview: `remote`, `others` (`project`, `sessions`), `rule` (the `[[project]]` block for the configuration that makes them one; propose it, do not write it) and `extends` (name of the definition whose block `rule` replaces, `null` for a new one) |

#### `status --json`

| field | meaning |
|---|---|
| `db` | path |
| `host` | the configured host (config key `host`, default: the machine's host name up to the first dot); names this machine in a pool of hosts |
| `archive_host` | the host the archive recorded at its last write; `null` until a write records it (`migrate` and every ingest do); differs from `host` until the next write after a change of the key |
| `archive_id` | the archive's own random ID (32 hex digits), the same in every copy and backup; `null` before schema v11 |
| `db_size_bytes` | |
| `page_size` | page size of the database file in bytes; `total-recall maintenance` rebuilds it with 16384 |
| `schema_version` | version of the database |
| `binary_schema_version` | version the binary supports |
| `migration_pending` | `true` when the database is older than the binary: hooks write nothing until the user runs `total-recall backup`, then `total-recall migrate`; queries may miss newer columns. Tell the user, do not run `migrate` yourself |
| `sessions` | count |
| `events` | count |
| `sources` | count of ingested files |
| `raw_rows` | events with a stored `raw` line |
| `raw_bytes` | compressed size of all `raw` lines |
| `raw_truncated` | events whose `raw` line was dropped for its size |
| `raw_ratio` | uncompressed over compressed size of `raw`, estimated from a sample of rows; 0 if unknown |
| `blobs` | number of stored attachments (images, documents) |
| `blob_bytes` | their size as delivered |
| `blob_stored_bytes` | their size in the archive (PDF and text are zstd-compressed) |
| `blob_kinds` | the blobs split by kind, each `{count, bytes, stored_bytes}`: `attachments` (images and documents of events), `json` (system prompts and tool definitions of meta records), `files` (backup copies of edited files, Claude Code file-history) |
| `meta_rows` | stored meta records (table `session_meta`) |
| `meta_bytes` | compressed size of all meta records |
| `memory_projects` | projects with archived memory |
| `memory_files` | existing memory files |
| `memory_deleted` | deleted memory files |
| `memory_versions` | all versions of memory files, deletions included |
| `memory_bytes` | size of the distinct memory contents |
| `memory_stored_bytes` | their compressed size (part of `blob_stored_bytes`) |
| `last_ingest` | object harness → time (UTC) |
| `backup_dir` | |
| `last_backup` | path of the last backup, `null` if none |
| `last_backup_at` | time of the last backup, `null` if none |
| `last_backup_state` | `ok` (backup found), `none` (directory read, no backup) or `unknown` (directory cannot be read, e.g. macOS privacy block on ~/Documents: not a sign that backups are missing; `last_backup`/`last_backup_at` then come from the status file next to the database, or are `null`) |
| `last_backup_reason` | with `unknown`: why, e.g. `no access: operation not permitted`; else `null` |
| `last_backup_hint` | with `unknown`: what to do about it: the macOS privacy hint (naming the folder) only when the directory is in ~/Documents, ~/Desktop or ~/Downloads and the error is `operation not permitted`, else check the file permissions (any read error but "does not exist" makes the state `unknown`); "the backups are fine" only if the status file shows a backup of the last 48 h; else `null` |
| `pool_dir` | `[backup] pool_dir`, the pool directory every backup also copies into; `null` without a pool |
| `pool_copy` | this host's newest copy in the pool (`<pool_dir>/<host>/archive-….db.zst`); `null` without a pool or before the first backup with it |
| `pool_copy_at` | time of `pool_copy` (UTC), `null` without one |
| `log` | path of the log file |
| `errors_window` | age limit of `recent_errors`, `"24h"`; `null` with `--all-errors` |
| `errors_since` | start of the window (UTC); `null` with `--all-errors` |
| `recent_errors` | error lines of the window, oldest first, at most `--errors N` (default 5): `at` (UTC, `null` without timestamp), `message`. Lines about transcripts that did not exist yet are never included |
| `recent_errors_total` | count of errors in the window, including lines beyond the cap |
| `older_errors` | count of errors before the window (0 with `--all-errors`) |
| `pushes` | live sync of a pool (experimental): one object per target this host pushes to: `target`, `last_push`, `last_attempt` (UTC or `null`), `failures`, `last_error`, `acked` (acknowledged position: `events`, `meta`, `memory`, `rev`, `pass`), `backlog` (`events`, `meta`, `memory`, `changed`: rows still to deliver); `[]` without the live sync |
| `pool_hosts` | on a central archive: one object per host that delivers: `host`, `first_seen`, `last_seen`, `last_delivery`, `deliveries`, `events`, `renamed`, `conflicts`, `clock_skew_ms` (the host's clock against the receiver's; missing when unknown); `[]` otherwise |
| `sync_findings` | the problems `doctor` reports about the live sync (failing or stale pushes, conflicts, clocks off by more than 30 s); `[]` without |

#### `pool --json`

| field | meaning |
|---|---|
| `pool` | the pool directory |
| `cache` | where the copies are unpacked |
| `hosts` | one entry per host folder with a backup, by host name, see below |

#### `pool --json hosts[]`

| field | meaning |
|---|---|
| `host` | the host folder |
| `backup` | path of the newest copy in the folder |
| `backup_at` | when the copy was made (UTC) |
| `backup_bytes` | size of the copy |
| `cached` | the unpacked database in the cache |
| `archive_host` | the host the archive recorded; `null` before schema v11 |
| `archive_id` | the archive's ID; `null` before schema v11 |
| `schema_version` | schema of the archive |
| `sessions` | sessions in the archive |
| `events` | events in the archive |
| `problems` | what keeps the copy from counting as this host's archive (archive names another host, the same archive in another folder, no host before schema v11); empty when it fits |

#### `stats --json`

| field | meaning |
|---|---|
| `since` | start of the range (UTC) |
| `until` | end of the range (UTC) |
| `timezone` | |
| `total` | `sessions`, `human`, `agent` |
| `by_day` | per local day: `day`, `sessions`, `human`, `agent` |
| `by_repo` | per repo: `repo`, `sessions`, `human`, `agent` |
| `by_weekday_hour` | all 7x24 cells: `weekday` (0 = Monday), `day`, `hour`, `sessions`, `human`, `agent` |
| `tokens` | token counts of the range: `events`, `input` (= `fresh` + `cache_read` + `cache_write` + `unsplit`), `output` (incl. thinking), and `by_day` / `by_model` with the same counts; `unsplit` is input of events archived without raw (split unknown). `without_event_tokens` lists per harness (`harness`, `sessions`) the sessions with agent events but no tokens per event (Crush): their use is missing from every token sum. Cache reads cost a fraction of fresh input, so do not price `input` as one number |

#### `stats --json --period`

| field | meaning |
|---|---|
| `since` | start of the range (UTC) |
| `until` | end of the range (UTC) |
| `timezone` | |
| `period` | `day`, `week` or `month` |
| `by` | `project`, `agent`, `directory`, `account`, `account-group`, `host` or `null` |
| `keys` | all keys of the range |
| `total` | `sessions`, `human`, `agent` over the range |
| `by_key` | per key: `key`, `sessions`, `human`, `agent` |
| `buckets` | every period of the range: `start` (UTC), `label`, `sessions`, `human`, `agent`, `cells[]` (`key`, `sessions`, `human`, `agent`; only keys with activity) |

#### `stats --json --workday`

| field | meaning |
|---|---|
| `since` | start of the range (UTC) |
| `until` | end of the range (UTC) |
| `timezone` | |
| `day_start` | `HH:MM`; activity before it counts for the previous day |
| `human_only` | whether only the user's own messages were counted |
| `tenant` | with `--tenant`: the tenant whose sessions were counted, else `null` |
| `harness` | with `--harness`: the harness whose sessions were counted, else `null` (since v1.20.0) |
| `work_hours` | configured core hours |
| `target_seconds` | daily target |
| `holiday_region` | region of the public holidays |
| `days` | per day, see below |
| `total` | see below |

#### `stats --json --workday` days[]

| field | meaning |
|---|---|
| `day` | `YYYY-MM-DD` local |
| `weekday` | `Mon` … `Sun` |
| `first` | first activity (UTC), `null` without activity |
| `last` | last activity (UTC), `null` without activity |
| `first_local` | local clock, `01:30 (+1)` past midnight |
| `last_local` | local clock |
| `span_seconds` | elapsed time between first and last |
| `weekend` | |
| `holiday` | name of the public holiday, else `null` |
| `target_seconds` | daily target, 0 on weekends, holidays and days without activity |
| `diff_seconds` | span minus target |
| `sessions` | |
| `human` | |
| `agent` | |

#### `stats --json --workday` total

| field | meaning |
|---|---|
| `days` | days with activity |
| `workdays` | weekdays that are no holiday, up to today |
| `holidays` | |
| `span_seconds` | |
| `target_seconds` | target x workdays |
| `balance_seconds` | span minus target |

#### `stats --json --workday --projects`

Added to the object above, only with `--projects`.

| field | meaning |
|---|---|
| `projects` | counted activity per project over the range, by `events` descending: `key` (configured name, else git root or directory), `name`, `dir` (true for the directory of sessions without a repository), `color` (`#rrggbb` or `null`), `events`, `minutes` (with at least one counted event); the events add up to `human` + `agent` of all `days` |

#### `stats --json --workday --projects` days[]

Added to every day, only with `--projects`.

| field | meaning |
|---|---|
| `projects` | the projects of the day, same fields as above; their events add up to `human` + `agent` of the day |

#### `stats --json --workday --blocks`

Added to the object above, only with `--blocks`.

| field | meaning |
|---|---|
| `block_gap_seconds` | the gap between two events that ends a block (`[work] block_gap`) |

#### `stats --json --workday --blocks` days[]

Added to every day, only with `--blocks`. Blocks plus pauses make up `span_seconds`.

| field | meaning |
|---|---|
| `blocks` | runs of activity in order, `[]` without activity; each has `start`, `end` (UTC), `start_local`, `end_local` (local clock, `(+1)` past midnight) `seconds` (a single event: 0), `events` (counted events in the block) and `single` (`true` for exactly one event: noise for an attendance booking; the seconds stay). Per day the `events` of all blocks add up to `human` + `agent` |
| `block_seconds` | sum of the blocks |
| `break_seconds` | sum of the pauses between the blocks |

#### `stats --json --workday --blocks` total

Added to `total`, only with `--blocks`.

| field | meaning |
|---|---|
| `block_seconds` | sum of the blocks of all days |
| `break_seconds` | sum of the pauses of all days |

#### `stats --json --worktime`

Working time per day and category, estimated from the gaps between the user's own messages (all sessions in one timeline; a gap counts for the project of the later message, in full up to `max_gap_seconds`, else `min_credit_seconds`). Projects are mapped to categories by the `[worktime]` rules of the config; a project without a rule is its own category, named like the project. A lower bound: meetings and work without an agent are not in it.

| field | meaning |
|---|---|
| `since` | start of the range (UTC) |
| `until` | end of the range (UTC) |
| `tenant` | with `--tenant NAME`: the tenant whose sessions alone were counted (their own timeline, gaps to other tenants' messages do not count); `null` for all sessions |
| `harness` | with `--harness NAME`: the harness whose sessions alone were counted (their own timeline); `null` for all (since v1.20.0) |
| `timezone` | |
| `day_start` | `HH:MM`; activity before it counts for the previous day |
| `max_gap_seconds` | longest gap that counts in full |
| `min_credit_seconds` | what a longer gap (or the first message of a day) counts |
| `grid_seconds` | rounding grid, 0 = no rounding |
| `rounding` | `up`, `down` or `nearest` |
| `rounding_scope` | `category` (the sum per category and day is rounded once) or `project` (every project is rounded, the category is the sum) |
| `summary_max_chars` | length the booking `text` of a cell is cut to, 0 = no limit |
| `holiday_region` | region of the public holidays |
| `days` | all days of the range, see below |
| `categories` | per category over the range, see below |
| `uncategorized` | projects with time that no category rule matches, largest first, see below; `[]` when every project has a category |
| `total` | see below |

#### `stats --json --worktime` days[]

| field | meaning |
|---|---|
| `day` | `YYYY-MM-DD` local |
| `weekday` | `Mon` … `Sun` |
| `weekend` | |
| `holiday` | name of the public holiday, else `null` |
| `raw_seconds` | credited time of the day; exactly the sum of its categories |
| `rounded_seconds` | sum of the rounded categories |
| `categories` | categories with time on the day, sorted by name; empty without activity |

#### `stats --json --worktime` days[].categories[]

| field | meaning |
|---|---|
| `category` | |
| `raw_seconds` | credited time; exactly the sum of its projects and of its sessions, whole seconds |
| `rounded_seconds` | time to book; sums over cells only where rounding happens (`rounding_scope`), see the projects |
| `projects` | projects of the category with time on the day, sorted by name |
| `sessions` | sessions of the category on the day, in order of their first message; titles are the template for booking texts |
| `refs` | issue and pull-request references of all sessions of the cell, from the session titles and the user's own messages only (never agent or tool output): `#31`, `PR #32`, `owner/repo#123`, `PR owner/repo#124`; deduplicated, sorted by repository and number; `[]` without any |
| `text` | booking text proposal: `<project>: <title> (<refs>), <title>; <project>: …` with the sessions per project in order of their first message (an untitled session shows its refs, else the start of its first message), cut to `summary_max_chars` and then ending in `…` |

#### `stats --json --worktime` days[].categories[].projects[]

| field | meaning |
|---|---|
| `project` | project name as in `stats --by project` |
| `key` | git root, else working directory |
| `remote` | remote URL, `null` without a repository |
| `raw_seconds` | |
| `rounded_seconds` | the project rounded alone, **not summable** with `rounding_scope` `category` (there only the category is rounded, and the projects can sum to more or less than it); with `project` the category is their sum |
| `refs` | references of the project's sessions, as in the cell |

#### `stats --json --worktime` days[].categories[].sessions[]

| field | meaning |
|---|---|
| `id` | session id, for `show` |
| `title` | display name, `null` without |
| `raw_seconds` | |
| `refs` | references of the session's title and own messages of the day, sorted; `[]` without any |

#### `stats --json --worktime` categories[]

| field | meaning |
|---|---|
| `category` | |
| `raw_seconds` | |
| `rounded_seconds` | sum of the rounded day cells |
| `days` | days with time |

#### `stats --json --worktime` uncategorized[]

Projects that no `[[worktime.category]]` matches. Each is its own category in `days`, `categories` and `total`, so this list is a part of that time, not an addition. Mention them to the user before booking: a new repository usually needs a category.

| field | meaning |
|---|---|
| `project` | project name as in `stats --by project` (also the category name in `days`) |
| `key` | git root, else working directory |
| `remote` | remote URL, `null` without a repository |
| `raw_seconds` | credited time over the whole range (sum of its cells) |

#### `stats --json --worktime` total

| field | meaning |
|---|---|
| `raw_seconds` | |
| `rounded_seconds` | sum of the rounded day cells |
| `days` | days with time |
