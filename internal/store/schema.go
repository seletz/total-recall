package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// migrations are applied in order, each in its own transaction; the index+1
// is the schema version recorded in schema_version. Forward-only: never edit
// a released migration, append a new one.
//
// Notes on deviations from docs/explanation/design.md:
//   - events has an explicit INTEGER PRIMARY KEY "seq" and "id" is UNIQUE
//     (not the PK). events_fts uses external content keyed by rowid, and
//     VACUUM (including VACUUM INTO for backups) may renumber implicit rowids
//     of tables without an INTEGER PRIMARY KEY, which would silently break
//     the full-text index. seq also gives a stable insertion order.
//   - events.ts_local holds the event time in the store's time zone
//     (default Europe/Berlin), computed in Go at insert time, because SQLite
//     has no time zone database. daily_activity uses it; stats for other
//     time zones are computed in Go (Store.Stats).
//   - FTS triggers cover insert, delete and update so the index stays
//     consistent if rows are ever removed or corrected.
var migrations = []string{
	`
CREATE TABLE sources (
	path        TEXT PRIMARY KEY,
	harness     TEXT NOT NULL,
	size        INTEGER NOT NULL DEFAULT 0,
	mtime       TEXT,
	"offset"    INTEGER NOT NULL DEFAULT 0,
	ingested_at TEXT
);

CREATE TABLE sessions (
	id              TEXT PRIMARY KEY,
	harness         TEXT NOT NULL,
	harness_version TEXT,
	native_id       TEXT,
	parent_id       TEXT,
	name            TEXT,
	agent_name      TEXT,
	cwd             TEXT,
	git_root        TEXT,
	git_remote_url  TEXT,
	git_branch      TEXT,
	model           TEXT,
	started_at      TEXT,
	ended_at        TEXT
);
CREATE INDEX sessions_started_at ON sessions(started_at);
CREATE INDEX sessions_native_id ON sessions(native_id);
CREATE INDEX sessions_parent_id ON sessions(parent_id);

CREATE TABLE events (
	seq           INTEGER PRIMARY KEY,
	id            TEXT NOT NULL UNIQUE,
	session_id    TEXT NOT NULL REFERENCES sessions(id),
	ts            TEXT NOT NULL,
	ts_local      TEXT,
	kind          TEXT NOT NULL,
	role          TEXT,
	actor         TEXT,
	text          TEXT,
	tool_name     TEXT,
	model         TEXT,
	tokens_in     INTEGER,
	tokens_out    INTEGER,
	source_path   TEXT,
	source_offset INTEGER,
	raw           TEXT
);
CREATE INDEX events_session_ts ON events(session_id, ts);
CREATE INDEX events_ts ON events(ts);

CREATE TABLE dirs (
	cwd            TEXT PRIMARY KEY,
	git_root       TEXT,
	git_remote_url TEXT,
	resolved_at    TEXT
);

CREATE VIRTUAL TABLE events_fts USING fts5(
	text,
	content = 'events',
	content_rowid = 'seq',
	tokenize = 'unicode61 remove_diacritics 2'
);
CREATE TRIGGER events_fts_ai AFTER INSERT ON events BEGIN
	INSERT INTO events_fts(rowid, text) VALUES (new.seq, new.text);
END;
CREATE TRIGGER events_fts_ad AFTER DELETE ON events BEGIN
	INSERT INTO events_fts(events_fts, rowid, text) VALUES ('delete', old.seq, old.text);
END;
CREATE TRIGGER events_fts_au AFTER UPDATE OF text ON events BEGIN
	INSERT INTO events_fts(events_fts, rowid, text) VALUES ('delete', old.seq, old.text);
	INSERT INTO events_fts(rowid, text) VALUES (new.seq, new.text);
END;

-- One row per human message: the request and the last agent reply
-- (role=assistant, kind=message) before the next human message of the session.
CREATE VIEW exchanges AS
WITH h AS (
	SELECT seq, id, session_id, ts, text,
	       LEAD(ts) OVER (PARTITION BY session_id ORDER BY ts, seq) AS next_ts
	FROM events
	WHERE actor = 'human'
)
SELECT h.session_id AS session_id,
       h.ts         AS ts,
       h.text       AS request,
       a.text       AS response,
       h.id         AS request_id,
       a.id         AS response_id,
       a.ts         AS response_ts
FROM h
LEFT JOIN events a ON a.seq = (
	SELECT r.seq FROM events r
	WHERE r.session_id = h.session_id
	  AND r.role = 'assistant' AND r.kind = 'message'
	  AND r.ts >= h.ts
	  AND (h.next_ts IS NULL OR r.ts < h.next_ts)
	ORDER BY r.ts DESC, r.seq DESC
	LIMIT 1
);

-- Per local day (events.ts_local) and session: repo and human/agent event counts.
-- repo = git remote URL, else git root, else cwd.
CREATE VIEW daily_activity AS
SELECT substr(e.ts_local, 1, 10) AS day,
       e.session_id               AS session_id,
       COALESCE(NULLIF(s.git_remote_url, ''), NULLIF(s.git_root, ''), s.cwd) AS repo,
       SUM(e.actor = 'human')     AS human_events,
       SUM(e.actor = 'agent')     AS agent_events
FROM events e
JOIN sessions s ON s.id = e.session_id
GROUP BY day, e.session_id;
`,
	// 2: harness-generated titles (Claude ai-title) and a display name that
	// prefers the explicit title, then the generated one, then the agent name.
	`
ALTER TABLE sessions ADD COLUMN ai_title TEXT;
ALTER TABLE sessions ADD COLUMN display_name TEXT GENERATED ALWAYS AS
	(COALESCE(NULLIF(name, ''), NULLIF(ai_title, ''), NULLIF(agent_name, ''))) VIRTUAL;
`,
	// 3: raw lines above ingest.raw_max_bytes are not stored (raw = NULL);
	// raw_truncated marks those events so "no raw" is distinguishable from
	// "raw dropped because of its size".
	`
ALTER TABLE events ADD COLUMN raw_truncated INTEGER NOT NULL DEFAULT 0;
`,
	// 4: continuation chain and account per session. continued_in holds the
	// full ID of the session this one was continued in (Claude: continued-in
	// record); no foreign key, the target may be ingested later or never.
	// account_id and organization_id come from the Claude session-owner
	// record. Sessions ingested before this version get the values on a
	// re-read of their transcripts (ingest --reread).
	`
ALTER TABLE sessions ADD COLUMN continued_in TEXT;
ALTER TABLE sessions ADD COLUMN account_id TEXT;
ALTER TABLE sessions ADD COLUMN organization_id TEXT;
CREATE INDEX sessions_continued_in ON sessions(continued_in);
CREATE INDEX sessions_account_id ON sessions(account_id);
`,
	// 5: raw as a trimmed, zstd-compressed BLOB and the source as a foreign
	// key (#132). sources gets an integer primary key (path stays unique);
	// events is rebuilt as events_v5 with source_id instead of source_path
	// and raw as BLOB. The SQL here only prepares the tables; the rows are
	// copied by migrationSteps[5] (migrateRawV5), which trims and compresses
	// raw, keeps seq (the rowid of the external-content FTS index, so the
	// index stays valid), swaps the tables and recreates indexes and
	// triggers (eventsIndexSQL). Events whose source_path has no sources row
	// get one with offset 0: the path is not read by anyone, the row only
	// keeps the reference.
	`
CREATE TABLE sources_v5 (
	id          INTEGER PRIMARY KEY,
	path        TEXT NOT NULL UNIQUE,
	harness     TEXT NOT NULL,
	size        INTEGER NOT NULL DEFAULT 0,
	mtime       TEXT,
	"offset"    INTEGER NOT NULL DEFAULT 0,
	ingested_at TEXT
);
INSERT INTO sources_v5 (path, harness, size, mtime, "offset", ingested_at)
	SELECT path, harness, size, mtime, "offset", ingested_at FROM sources ORDER BY rowid;
INSERT OR IGNORE INTO sources_v5 (path, harness)
	SELECT e.source_path,
	       COALESCE(MIN(s.harness), substr(e.session_id, 1, instr(e.session_id, ':') - 1))
	FROM events e LEFT JOIN sessions s ON s.id = e.session_id
	WHERE e.source_path IS NOT NULL AND e.source_path <> ''
	  AND e.source_path NOT IN (SELECT path FROM sources_v5)
	GROUP BY e.source_path;
DROP TABLE sources;
ALTER TABLE sources_v5 RENAME TO sources;

CREATE TABLE events_v5 (
	seq           INTEGER PRIMARY KEY,
	id            TEXT NOT NULL UNIQUE,
	session_id    TEXT NOT NULL REFERENCES sessions(id),
	ts            TEXT NOT NULL,
	ts_local      TEXT,
	kind          TEXT NOT NULL,
	role          TEXT,
	actor         TEXT,
	text          TEXT,
	tool_name     TEXT,
	model         TEXT,
	tokens_in     INTEGER,
	tokens_out    INTEGER,
	source_id     INTEGER REFERENCES sources(id),
	source_offset INTEGER,
	raw           BLOB,
	raw_truncated INTEGER NOT NULL DEFAULT 0
);
`,
	// 6: attachments (#181). blobs holds every image or document that was
	// delivered as base64 in a transcript line once per SHA-256, as
	// delivered (encoding '') or zstd-compressed ('zstd', see blob.go);
	// event_blobs links an event to its attachments in the order of the
	// references in its raw line (blobref). No foreign key to events: a
	// later rebuild of the events table (like migration 5) must stay
	// possible, and nothing deletes events. The migration moves no data:
	// `ingest --all --reread --rewrite-raw` fills raw and the blobs from the
	// transcripts afterwards (#180).
	`
CREATE TABLE blobs (
	sha256     TEXT PRIMARY KEY,
	media_type TEXT NOT NULL,
	bytes      INTEGER NOT NULL,
	encoding   TEXT NOT NULL DEFAULT '',
	data       BLOB NOT NULL
);
CREATE TABLE event_blobs (
	event_id TEXT NOT NULL,
	position INTEGER NOT NULL,
	sha256   TEXT NOT NULL REFERENCES blobs(sha256),
	PRIMARY KEY (event_id, position)
) WITHOUT ROWID;
CREATE INDEX event_blobs_sha256 ON event_blobs(sha256);
	`,
	// 7: meta records (#182): harness records that are no message but
	// belong to a session (Claude: attachments, queued commands, modes,
	// system prompts, file-history snapshots, workflow journal, types the
	// adapter does not know). One row per record with the whole line as
	// a redacted zstd BLOB like events.raw; no event, no full-text index,
	// no view reads it. id is the harness's record ID or a hash of
	// session, type and content, so the same content is stored once per
	// session and a reread is idempotent. ts may be NULL (records
	// without a time stamp). meta_blobs links a record to the large
	// values the adapter took out of its line (blobref references, like
	// event_blobs): a system prompt or the tool definitions are stored
	// once per hash across all sessions. The archive gets the records of
	// existing transcripts with ingest --all --reread.
	`
CREATE TABLE session_meta (
	seq           INTEGER PRIMARY KEY,
	id            TEXT NOT NULL UNIQUE,
	session_id    TEXT NOT NULL REFERENCES sessions(id),
	ts            TEXT,
	type          TEXT NOT NULL,
	source_id     INTEGER REFERENCES sources(id),
	source_offset INTEGER,
	raw           BLOB NOT NULL
);
CREATE INDEX session_meta_session ON session_meta(session_id, type);
CREATE TABLE meta_blobs (
	meta_id  TEXT NOT NULL,
	position INTEGER NOT NULL,
	sha256   TEXT NOT NULL REFERENCES blobs(sha256),
	PRIMARY KEY (meta_id, position)
) WITHOUT ROWID;
CREATE INDEX meta_blobs_sha256 ON meta_blobs(sha256);
`,
	// 8: project memory (#192): the memory files a harness keeps per
	// project (Claude Code: <projects_dir>/<project>/memory/*.md),
	// versioned. memory_projects holds one row per harness and native
	// project key (the adapter's, e.g. the directory name) with the
	// project's working directory once it is known (join dirs for the git
	// root). memory_files is the current state of every file ever seen,
	// relative to the memory directory: the hash of the current content
	// (NULL = deleted) and size and mtime on disk, so a scan reads only
	// files that changed. memory_versions has a row per content change
	// and per deletion (sha256 NULL); ts is the file's mtime for content,
	// the time of the scan for a deletion. The content is redacted text
	// in blobs (text/markdown, zstd), once per hash across the archive.
	// memory_fts indexes the current content of every existing file
	// (rowid = memory_files.id), apart from events_fts: the event search
	// and every statistic stay as they are. The migration moves no data;
	// the next ingest --all takes up the memory as it is on disk.
	`
CREATE TABLE memory_projects (
	id      INTEGER PRIMARY KEY,
	harness TEXT NOT NULL,
	key     TEXT NOT NULL,
	cwd     TEXT,
	UNIQUE (harness, key)
);
CREATE TABLE memory_files (
	id         INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES memory_projects(id),
	path       TEXT NOT NULL,
	sha256     TEXT REFERENCES blobs(sha256),
	size       INTEGER NOT NULL DEFAULT 0,
	mtime      TEXT,
	UNIQUE (project_id, path)
);
CREATE TABLE memory_versions (
	seq         INTEGER PRIMARY KEY,
	file_id     INTEGER NOT NULL REFERENCES memory_files(id),
	ts          TEXT NOT NULL,
	observed_at TEXT NOT NULL,
	sha256      TEXT REFERENCES blobs(sha256),
	bytes       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX memory_versions_file ON memory_versions(file_id, seq);
CREATE INDEX memory_versions_sha256 ON memory_versions(sha256);
CREATE VIRTUAL TABLE memory_fts USING fts5(
	text,
	tokenize = 'unicode61 remove_diacritics 2'
);
`,
	// 9: tokens_in stays the sum; the cached parts of it get their own
	// columns. migrateTokensV9 fills them from raw.
	`
ALTER TABLE events ADD COLUMN tokens_cache_read INTEGER;
ALTER TABLE events ADD COLUMN tokens_cache_write INTEGER;
`,
	// 10: how a human input reached the harness (typed, pasted, bash,
	// remote). NULL = unknown or not a human input. migrateInputKindV10
	// fills it from text and raw.
	`
ALTER TABLE events ADD COLUMN input_kind TEXT;
`,
	// 11: identity of the archive for a pool of hosts: archive_id, random
	// once per archive (a copy or backup keeps it), and host, the name of
	// the host that writes it (config key host, recorded by Open with
	// WithHost).
	`
CREATE TABLE archive_meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
INSERT INTO archive_meta (key, value) VALUES ('archive_id', lower(hex(randomblob(16))));
`,
	// 12: change tracking (#419), shared by every reader that keeps a copy
	// of the archive: the analytics build and push (#369). archive_meta
	// holds a monotonic counter, revision; every INSERT, and every UPDATE
	// that changes a value, of sessions, events, session_meta,
	// memory_files and memory_versions raises it and stamps the row with
	// the new value in changed_rev. A reader remembers the revision it has
	// seen and takes the rows with changed_rev above it. Rows from before
	// v12 keep changed_rev NULL: unchanged since tracking began. A
	// deletion records its revision in deleted_rev: a reader whose
	// revision is below it reloads everything. Blobs need no counter
	// (content-addressed). revisionTriggersSQL holds the triggers; a
	// migration that adds a column to a tracked table must recreate them
	// (TestRevisionColumns fails until it does).
	`
INSERT INTO archive_meta (key, value) VALUES ('revision', '0'), ('deleted_rev', '0');
ALTER TABLE sessions ADD COLUMN changed_rev INTEGER;
ALTER TABLE events ADD COLUMN changed_rev INTEGER;
ALTER TABLE session_meta ADD COLUMN changed_rev INTEGER;
ALTER TABLE memory_files ADD COLUMN changed_rev INTEGER;
ALTER TABLE memory_versions ADD COLUMN changed_rev INTEGER;
CREATE INDEX sessions_changed_rev ON sessions(changed_rev) WHERE changed_rev IS NOT NULL;
CREATE INDEX events_changed_rev ON events(changed_rev) WHERE changed_rev IS NOT NULL;
CREATE INDEX session_meta_changed_rev ON session_meta(changed_rev) WHERE changed_rev IS NOT NULL;
CREATE INDEX memory_files_changed_rev ON memory_files(changed_rev) WHERE changed_rev IS NOT NULL;
CREATE INDEX memory_versions_changed_rev ON memory_versions(changed_rev) WHERE changed_rev IS NOT NULL;
` + revisionTriggersFor(revisionTablesV12),
	// 13: the live sync of a pool (#432, #369). sessions.host is the host
	// a central archive received a session from ('' = ingested on this
	// machine); sources and memory_projects are rebuilt to be unique per
	// host (the same transcript path and project key exist on every host
	// of a pool), keeping their ids, offsets and cursors. push_state holds
	// the acknowledged position of push per target (it replaces the
	// push-*.json file next to the database, read once by the next push),
	// pool_hosts what a receiver knows about each host. The tables are
	// rebuilt with the foreign keys off (migrationNoFK), checked before
	// the commit. sessions gets a column: its revision triggers are
	// recreated with it.
	`
ALTER TABLE sessions ADD COLUMN host TEXT NOT NULL DEFAULT '';
CREATE INDEX sessions_host ON sessions(host) WHERE host <> '';

CREATE TABLE sources_v13 (
	id          INTEGER PRIMARY KEY,
	host        TEXT NOT NULL DEFAULT '',
	path        TEXT NOT NULL,
	harness     TEXT NOT NULL,
	size        INTEGER NOT NULL DEFAULT 0,
	mtime       TEXT,
	"offset"    INTEGER NOT NULL DEFAULT 0,
	ingested_at TEXT,
	UNIQUE (host, path)
);
INSERT INTO sources_v13 (id, path, harness, size, mtime, "offset", ingested_at)
	SELECT id, path, harness, size, mtime, "offset", ingested_at FROM sources ORDER BY id;
DROP TABLE sources;
ALTER TABLE sources_v13 RENAME TO sources;

CREATE TABLE memory_projects_v13 (
	id      INTEGER PRIMARY KEY,
	host    TEXT NOT NULL DEFAULT '',
	harness TEXT NOT NULL,
	key     TEXT NOT NULL,
	cwd     TEXT,
	UNIQUE (host, harness, key)
);
INSERT INTO memory_projects_v13 (id, harness, key, cwd)
	SELECT id, harness, key, cwd FROM memory_projects ORDER BY id;
DROP TABLE memory_projects;
ALTER TABLE memory_projects_v13 RENAME TO memory_projects;

CREATE TABLE push_state (
	target       TEXT PRIMARY KEY,
	archive_id   TEXT NOT NULL,
	state        TEXT NOT NULL,
	last_push    TEXT,
	last_attempt TEXT,
	last_error   TEXT,
	failures     INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE pool_hosts (
	host          TEXT PRIMARY KEY,
	first_seen    TEXT NOT NULL,
	last_seen     TEXT NOT NULL,
	last_delivery TEXT,
	deliveries    INTEGER NOT NULL DEFAULT 0,
	events        INTEGER NOT NULL DEFAULT 0,
	renamed       INTEGER NOT NULL DEFAULT 0,
	conflicts     INTEGER NOT NULL DEFAULT 0,
	clock_skew_ms INTEGER
);

DROP TRIGGER sessions_revision_ai;
DROP TRIGGER sessions_revision_au;
DROP TRIGGER sessions_revision_ad;
` + revisionTriggersFor([]revisionTable{revisionSessionsV13}),
	// 14 (#495): the projects dir (root) a memory project was last seen
	// in, symbolic links resolved. Ingest records deletions only for the
	// projects of the root it scans; '' is a row from before, which takes
	// the root of the first scan that sees it.
	`
ALTER TABLE memory_projects ADD COLUMN root TEXT NOT NULL DEFAULT '';
`,
	// 15 (#530): memory_projects unique per root. Claude Code with
	// several projects dirs (one per account) has the same project key in
	// more than one root; each root's memory is a project of its own.
	// The table is rebuilt with its ids, cwds and roots (a row from
	// before v14 keeps '' until the first scan that sees its key), with
	// the foreign keys off (memory_files refers to it).
	`
CREATE TABLE memory_projects_v15 (
	id      INTEGER PRIMARY KEY,
	host    TEXT NOT NULL DEFAULT '',
	harness TEXT NOT NULL,
	root    TEXT NOT NULL DEFAULT '',
	key     TEXT NOT NULL,
	cwd     TEXT,
	UNIQUE (host, harness, root, key)
);
INSERT INTO memory_projects_v15 (id, host, harness, root, key, cwd)
	SELECT id, host, harness, root, key, cwd FROM memory_projects ORDER BY id;
DROP TABLE memory_projects;
ALTER TABLE memory_projects_v15 RENAME TO memory_projects;
`,
	// 16 (#523): the tenant of a session. tenant and tenant_source
	// (account, rule, manual) say who the session belongs to;
	// tenant_review (ambiguous, no_match) and tenant_candidates (a JSON
	// list) say why it has none and is on the review list. All NULL: not
	// assigned yet (a session from before; the next ingest or tenant
	// recompute assigns it). tenant_exits records every time a session
	// leaves a tenant or the review list (tenant NULL), with its own
	// revision, so a reader of one tenant learns of the session that is no
	// longer his; archive_meta tenant_exits_pruned_rev is the highest
	// revision a maintenance prune of the exits removed (0: none), below
	// which a reader's cursor has expired; written by triggers, whoever changes the session. The
	// new columns stamp the session like the others: its revision
	// triggers are recreated with them.
	`
ALTER TABLE sessions ADD COLUMN tenant TEXT CHECK (tenant <> '' AND tenant NOT GLOB '*[^A-Za-z0-9._-]*');
ALTER TABLE sessions ADD COLUMN tenant_source TEXT CHECK (tenant_source IN ('account', 'rule', 'manual'));
ALTER TABLE sessions ADD COLUMN tenant_review TEXT CHECK (tenant_review IN ('ambiguous', 'no_match'));
ALTER TABLE sessions ADD COLUMN tenant_candidates TEXT;
CREATE INDEX sessions_tenant ON sessions(tenant) WHERE tenant IS NOT NULL;
CREATE INDEX sessions_tenant_review ON sessions(tenant_review) WHERE tenant_review IS NOT NULL;
CREATE INDEX sessions_tenant_unassigned ON sessions(id) WHERE tenant IS NULL AND tenant_review IS NULL AND host = '';

CREATE TABLE tenant_exits (
	id         INTEGER PRIMARY KEY,
	tenant     TEXT,
	session_id TEXT NOT NULL,
	rev        INTEGER NOT NULL,
	reason     TEXT NOT NULL CHECK (reason IN ('deleted', 'tenant_changed'))
);
CREATE INDEX tenant_exits_tenant_rev ON tenant_exits(tenant, rev);
INSERT INTO archive_meta (key, value) VALUES ('tenant_exits_pruned_rev', '0');

CREATE TRIGGER sessions_tenant_exit_au AFTER UPDATE OF tenant, tenant_review ON sessions
WHEN (old.tenant IS NOT NULL OR old.tenant_review IS NOT NULL)
	AND (old.tenant IS NOT new.tenant OR (new.tenant IS NULL AND new.tenant_review IS NULL))
BEGIN
	UPDATE archive_meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'revision';
	INSERT INTO tenant_exits (tenant, session_id, rev, reason)
		VALUES (old.tenant, old.id, (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'), 'tenant_changed');
END;
CREATE TRIGGER sessions_tenant_exit_ad AFTER DELETE ON sessions
WHEN old.tenant IS NOT NULL OR old.tenant_review IS NOT NULL
BEGIN
	UPDATE archive_meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'revision';
	INSERT INTO tenant_exits (tenant, session_id, rev, reason)
		VALUES (old.tenant, old.id, (SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'), 'deleted');
END;

DROP TRIGGER sessions_revision_ai;
DROP TRIGGER sessions_revision_au;
DROP TRIGGER sessions_revision_ad;
` + revisionTriggersFor([]revisionTable{revisionSessionsV16}),
	// 17 (#561): the revision of a session's assignment. assign_rev is
	// the revision of the session's insert or of the last change of what a
	// day's working time takes from the session row (assignColsV17: the
	// tenant, and the fields its project is derived from, also for its
	// subagents); a new title or end leaves it alone, unlike changed_rev.
	// The working time per day (TenantDayRevisions) reads it instead of
	// changed_rev, so a long session no longer raises every one of its
	// days with each new message. Existing sessions start at their
	// changed_rev: no reader misses a change it would have seen before.
	// The session triggers stamp it together with changed_rev (one
	// revision per change, as before); they are recreated with it.
	`
ALTER TABLE sessions ADD COLUMN assign_rev INTEGER;
UPDATE sessions SET assign_rev = changed_rev;
DROP TRIGGER sessions_revision_ai;
DROP TRIGGER sessions_revision_au;
DROP TRIGGER sessions_revision_ad;
` + revisionTriggersFor([]revisionTable{revisionSessionsV17}),
	// 18 (#589): the tenant of a memory project, with the columns of
	// sessions (v16) and the same meaning; never manual, there is no
	// command that sets it by hand. All NULL: not assigned yet (a project
	// from before; the next memory scan or tenant recompute assigns it, the
	// migration knows no configuration). memory_projects joins the change
	// tracking of v12, so a push delivers a tenant that was assigned after
	// the memory itself.
	`
ALTER TABLE memory_projects ADD COLUMN tenant TEXT CHECK (tenant <> '' AND tenant NOT GLOB '*[^A-Za-z0-9._-]*');
ALTER TABLE memory_projects ADD COLUMN tenant_source TEXT CHECK (tenant_source IN ('account', 'rule'));
ALTER TABLE memory_projects ADD COLUMN tenant_review TEXT CHECK (tenant_review IN ('ambiguous', 'no_match'));
ALTER TABLE memory_projects ADD COLUMN tenant_candidates TEXT;
ALTER TABLE memory_projects ADD COLUMN changed_rev INTEGER;
CREATE INDEX memory_projects_changed_rev ON memory_projects(changed_rev) WHERE changed_rev IS NOT NULL;
` + revisionTriggersFor([]revisionTable{revisionMemoryProjectsV18}),
}

// migrationNoFK are the migrations that rebuild a table other tables
// refer to (events.source_id → sources, memory_files.project_id →
// memory_projects): they run with the foreign keys off on their own
// connection, and PRAGMA foreign_key_check must find nothing before the
// commit.
var migrationNoFK = map[int]bool{13: true, 15: true}

// migrationNotes describe the migrations for `total-recall migrate`, one
// entry per entry of migrations (index+1 = version; a test checks that both
// lists have the same length). Like migrations, the list is append-only.
var migrationNotes = []migrationNote{
	{Summary: "initial schema: sources, sessions, events with full-text index, views exchanges and daily_activity"},
	{Summary: "sessions: harness-generated title (ai_title) and the derived display_name"},
	{Summary: "events: raw_truncated marks events whose raw line was dropped for its size"},
	{Summary: "sessions: continuation chain (continued_in), account_id and organization_id with indexes"},
	{Summary: "events: raw zstd-compressed (BLOB), source_id instead of source_path; " +
		"rewrites every event, about a minute per 100,000 events, and needs free disk space of about twice the archive size next to it (copy and WAL)",
		// Measured on a 1.1 GiB archive: the WAL grows to 0.36 times the
		// file (the new events table; dropped pages only join the freelist).
		Space: 0.5},
	{Summary: "blobs and event_blobs for attachments (images, documents) referenced from raw; moves no data, " +
		"run `ingest --all --reread --rewrite-raw` afterwards to fill raw and the blobs from the transcripts"},
	{Summary: "session_meta and meta_blobs: harness records that are no message (attachments, queued commands, modes, system prompts, file-history snapshots, unknown types) as redacted, compressed lines; " +
		"moves no data, the same `ingest --all --reread --rewrite-raw` fills them from the transcripts"},
	{Summary: "memory_projects, memory_files, memory_versions and memory_fts: the project memory of the harness (Claude Code: memory/*.md per project), versioned and redacted; " +
		"moves no data, the next `ingest --all` takes up the memory files as they are on disk"},
	{Summary: "events: tokens_cache_read and tokens_cache_write, the cached parts of tokens_in; " +
		"fills them from raw (usage) for the events that have it, a few seconds per 100,000 events with usage; the rest stays NULL"},
	{Summary: "events: input_kind (typed, pasted, bash, remote) of human messages; " +
		"fills it from text and raw for the human messages of the claude harness, seconds even on a large archive; events without raw stay NULL (bash and pasted are told from the text)"},
	{Summary: "archive_meta: a random archive_id and the host name (config key host) that identify the archive in a pool of hosts; moves no data, migrate records the host right away"},
	{Summary: "change tracking: a revision counter in archive_meta and changed_rev in sessions, events, session_meta, memory_files and memory_versions, kept by triggers, so an incremental analytics build (and push) sees changed rows (reindex --actors); moves no data"},
	{Summary: "live sync of a pool: sessions.host, sources and memory_projects unique per host (rebuilt, ids and offsets kept), push_state and pool_hosts; " +
		"copies the sources and memory_projects rows only, seconds even on a large archive"},
	{Summary: "memory per projects dir: memory_projects.root, so a scan of another projects dir (a second account) marks no memory deleted; " +
		"moves no data, the next memory scan fills it"},
	{Summary: "memory per projects dir, part 2: memory_projects unique per root, so the same project in two projects dirs (one per account) keeps two memories; " +
		"rebuilds memory_projects with its ids and roots, moves no other data, seconds even on a large archive"},
	{Summary: "tenants: sessions.tenant, tenant_source, tenant_review and tenant_candidates, and tenant_exits for the sessions that leave a tenant; " +
		"moves no data, the next ingest or `tenant recompute` assigns the tenants"},
	{Summary: "sessions.assign_rev: the revision of a session's tenant and project, so the revision of a day in /v1/worktime no longer rises with every new message of a long session; " +
		"writes the sessions rows only (start value: their changed_rev), seconds even on a large archive"},
	{Summary: "tenants of the project memory: memory_projects.tenant, tenant_source, tenant_review and tenant_candidates, and change tracking for memory_projects; " +
		"moves no data, the next `ingest --all` or `tenant recompute` assigns the tenants"},
}

// migrationNote is the description of one migration.
type migrationNote struct {
	// Summary says in one line what changes and, when it matters, how long
	// it takes.
	Summary string
	// Space is the extra free space the migration needs next to the
	// database while it runs, as a factor of the database size: the WAL
	// grows by the pages the migration changes until the checkpoint after
	// it. 0 for a migration that touches few pages (ALTER TABLE, indexes
	// on small tables); 1 for one that rewrites every row.
	Space float64
}

// migrationStep is the Go part of a migration that cannot be expressed in
// SQL alone, for example rewriting every row. It runs in the migration's
// transaction after its SQL block and before schema_version is updated, so
// a failure leaves the database at the previous version. report publishes
// the progress (done of total work units, e.g. rows) to the caller of
// Migrate; call it every few thousand units.
type migrationStep func(ctx context.Context, tx *sql.Tx, report func(done, total int64)) error

// migrationSteps holds the Go part of the migrations that have one, keyed
// by version; each entry builds the step for the store that migrates, so a
// step can use the store's options. Most migrations are SQL only and have
// no entry.
var migrationSteps = map[int]func(s *Store) migrationStep{
	5:  func(s *Store) migrationStep { return s.migrateRawV5 },
	9:  func(s *Store) migrationStep { return s.migrateTokensV9 },
	10: func(s *Store) migrationStep { return s.migrateInputKindV10 },
}

// eventsIndexSQL creates the indexes and the full-text triggers of events.
// Migration 1 created the same objects; a rebuild of the table (migration
// 5) recreates them with this.
const eventsIndexSQL = `
CREATE INDEX events_session_ts ON events(session_id, ts);
CREATE INDEX events_ts ON events(ts);
CREATE TRIGGER events_fts_ai AFTER INSERT ON events BEGIN
	INSERT INTO events_fts(rowid, text) VALUES (new.seq, new.text);
END;
CREATE TRIGGER events_fts_ad AFTER DELETE ON events BEGIN
	INSERT INTO events_fts(events_fts, rowid, text) VALUES ('delete', old.seq, old.text);
END;
CREATE TRIGGER events_fts_au AFTER UPDATE OF text ON events BEGIN
	INSERT INTO events_fts(events_fts, rowid, text) VALUES ('delete', old.seq, old.text);
	INSERT INTO events_fts(rowid, text) VALUES (new.seq, new.text);
END;
`

// revisionTable is a table with change tracking (schema v12) and its
// columns: a change of any of them stamps the row.
type revisionTable struct {
	name string
	cols []string
	// assign are the columns whose change also stamps assign_rev (schema
	// v17, sessions only); an insert stamps it too. Empty: no assign_rev.
	assign []string
}

// revisionTablesV12 are the tracked tables as migration 12 created their
// triggers. Frozen: migration 12 must keep creating exactly these.
var revisionTablesV12 = []revisionTable{
	{"sessions", []string{"id", "harness", "harness_version", "native_id", "parent_id", "name", "agent_name", "cwd", "git_root",
		"git_remote_url", "git_branch", "model", "started_at", "ended_at", "ai_title", "continued_in", "account_id", "organization_id"}, nil},
	{"events", []string{"seq", "id", "session_id", "ts", "ts_local", "kind", "role", "actor", "text", "tool_name", "model",
		"tokens_in", "tokens_out", "source_id", "source_offset", "raw", "raw_truncated", "tokens_cache_read", "tokens_cache_write", "input_kind"}, nil},
	{"session_meta", []string{"seq", "id", "session_id", "ts", "type", "source_id", "source_offset", "raw"}, nil},
	{"memory_files", []string{"id", "project_id", "path", "sha256", "size", "mtime"}, nil},
	{"memory_versions", []string{"seq", "file_id", "ts", "observed_at", "sha256", "bytes"}, nil},
}

// revisionSessionsV13 is sessions with host, as migration 13 recreated
// its triggers. Frozen like revisionTablesV12.
var revisionSessionsV13 = revisionTable{"sessions", []string{"id", "harness", "harness_version", "native_id", "parent_id", "name", "agent_name", "cwd", "git_root",
	"git_remote_url", "git_branch", "model", "started_at", "ended_at", "ai_title", "continued_in", "account_id", "organization_id", "host"}, nil}

// revisionSessionsV16 is sessions with the tenant columns, as migration
// 16 recreated its triggers. Frozen like revisionTablesV12.
var revisionSessionsV16 = revisionTable{"sessions", append(slices.Clone(revisionSessionsV13.cols),
	"tenant", "tenant_source", "tenant_review", "tenant_candidates"), nil}

// assignColsV17 are the columns of sessions whose change stamps
// assign_rev (schema v17, #561). Frozen like revisionTablesV12. The
// project of a session is derived from cwd, git_root and git_remote_url
// (project rules match the remote), a subagent's from its parent
// (parent_id). The actors are columns of the events, whose changed_rev
// covers their days.
var assignColsV17 = []string{"tenant", "tenant_source", "parent_id", "cwd", "git_root", "git_remote_url"}

// revisionSessionsV17 is sessions with assign_rev stamped with
// changed_rev, as migration 17 recreated its triggers. Frozen like
// revisionTablesV12.
var revisionSessionsV17 = revisionTable{"sessions", revisionSessionsV16.cols, assignColsV17}

// revisionMemoryProjectsV18 is memory_projects with the tenant columns, as
// migration 18 created its triggers. Frozen like revisionTablesV12.
var revisionMemoryProjectsV18 = revisionTable{"memory_projects", []string{"id", "host", "harness", "root", "key", "cwd",
	"tenant", "tenant_source", "tenant_review", "tenant_candidates"}, nil}

// revisionTables are the tracked tables of the latest schema with their
// columns (TestRevisionColumns keeps the lists complete). The generated
// display_name of sessions follows its inputs and is left out, like the
// stamps changed_rev and assign_rev. Migration 13 added sessions.host,
// migration 16 the tenant columns, migration 17 assign_rev, each
// recreated the session triggers; migration 18 added memory_projects;
// sessions stays first.
var revisionTables = []revisionTable{
	revisionSessionsV17,
	{"events", []string{"seq", "id", "session_id", "ts", "ts_local", "kind", "role", "actor", "text", "tool_name", "model",
		"tokens_in", "tokens_out", "source_id", "source_offset", "raw", "raw_truncated", "tokens_cache_read", "tokens_cache_write", "input_kind"}, nil},
	{"session_meta", []string{"seq", "id", "session_id", "ts", "type", "source_id", "source_offset", "raw"}, nil},
	{"memory_files", []string{"id", "project_id", "path", "sha256", "size", "mtime"}, nil},
	{"memory_versions", []string{"seq", "file_id", "ts", "observed_at", "sha256", "bytes"}, nil},
	revisionMemoryProjectsV18,
}

// revisionTriggersFor creates the change tracking of schema v12 for tables: per table
// an AFTER INSERT trigger and an AFTER UPDATE trigger that raise the
// revision and stamp the row. An INSERT that brings its own changed_rev
// (WriteBatchOpts: one revision per batch, batchRevision) skips the
// trigger: stamping a row again costs a second write of the row. The UPDATE trigger fires only when a value
// changed (ingest upserts every session it touches, --rewrite-raw writes
// raw back as it often was) and never for its own stamp (changed_rev
// differs then); a deletion records the revision in deleted_rev.
func revisionTriggersFor(tables []revisionTable) string {
	const bump = `UPDATE archive_meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'revision';`
	const rev = `(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision')`
	var b strings.Builder
	for _, t := range tables {
		changed := isNot(t.cols)
		// Without assign the triggers are exactly those of v12 to v16.
		var insAssign, updAssign string
		if len(t.assign) > 0 {
			insAssign = ", assign_rev = " + rev
			updAssign = ", assign_rev = CASE WHEN " + isNot(t.assign) + " THEN " + rev + " ELSE assign_rev END"
		}
		fmt.Fprintf(&b, `
CREATE TRIGGER %[1]s_revision_ai AFTER INSERT ON %[1]s WHEN new.changed_rev IS NULL BEGIN
	%[2]s
	UPDATE %[1]s SET changed_rev = %[3]s%[5]s WHERE rowid = new.rowid;
END;
CREATE TRIGGER %[1]s_revision_au AFTER UPDATE ON %[1]s
WHEN old.changed_rev IS new.changed_rev AND (%[4]s)
BEGIN
	%[2]s
	UPDATE %[1]s SET changed_rev = %[3]s%[6]s WHERE rowid = new.rowid;
END;
CREATE TRIGGER %[1]s_revision_ad AFTER DELETE ON %[1]s BEGIN
	%[2]s
	UPDATE archive_meta SET value = %[3]s WHERE key = 'deleted_rev';
END;
`, t.name, bump, rev, changed, insAssign, updAssign)
	}
	return b.String()
}

// isNot is the condition that one of cols changed in an UPDATE trigger.
func isNot(cols []string) string {
	changed := make([]string, len(cols))
	for i, c := range cols {
		changed[i] = "old." + c + " IS NOT new." + c
	}
	return strings.Join(changed, " OR ")
}
