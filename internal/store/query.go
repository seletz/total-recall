package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// SessionFilter selects sessions. Zero fields do not filter.
type SessionFilter struct {
	// Since/Until select sessions active in [Since, Until): ended_at >= Since
	// and started_at < Until. For Search they apply to the event time instead.
	Since, Until time.Time
	// Repo is a case-insensitive substring of git remote URL, git root or cwd.
	Repo string
	// Harness is an exact harness name.
	Harness string
	// Name is a case-insensitive substring of name, AI title or agent name.
	Name string
	// Account is the account ID of the session or a prefix of it. A
	// session without an owner of its own (a subagent session) counts
	// with its parent's.
	Account string
	// Owners restricts to the sessions of these owners (accounts and
	// organizations resolved to a name or a group by the caller); nil does
	// not filter. Combined with Account both must match.
	Owners *OwnerSet
	// TopLevel excludes subagent sessions (parent_id set).
	TopLevel bool
	// HideEmpty excludes sessions without events and without a start time
	// (e.g. only a title record was seen).
	HideEmpty bool
	// Limit caps the number of results; 0 = no limit.
	Limit int
	// Attachment keeps what has an attachment (#272): the sessions with
	// one, for the events of a search the events with one. nil does not
	// filter. Sessions and the session hits of a search then count the
	// matching attachments in SessionInfo.Attachments.
	Attachment *AttachmentFilter
	// Host keeps the sessions of this host of a pool (sessions.host, schema
	// v13); a session ingested here belongs to the archive's own host
	// (archive_meta key host). Empty does not filter.
	Host string
	// Tenant keeps the sessions of this tenant (sessions.tenant, schema
	// v16); empty does not filter.
	Tenant string
	// Review keeps the sessions on the review list: no tenant, a review
	// reason (ambiguous, no_match).
	Review bool
	// TenantSource keeps the sessions whose tenant comes from there
	// (account, rule, manual); empty does not filter.
	TenantSource string
	// Projects keeps the sessions of these raw project keys (see
	// ProjectRef) in session lists (Sessions, the session search); empty
	// does not filter. The event search has SearchFilter.ProjectKeys.
	Projects []string
}

// SessionInfo is a session with event counts and the reverse continuation
// link.
type SessionInfo struct {
	model.Session
	// ContinuedFrom is the session that was continued in this one (the
	// one whose ContinuedIn names this session); empty if none is known.
	// If several claim it, the one that started last.
	ContinuedFrom string
	// ParentAccountID and ParentOrganizationID are the parent session's
	// IDs ("" without a parent); Owner uses them for subagent sessions.
	ParentAccountID      string
	ParentOrganizationID string
	HumanEvents          int
	AgentEvents          int
	Events               int
	// Attachments is the number of attachments of the session: those of
	// the kind and actor of the filter of Sessions and of the session
	// search, all of them without a filter. 0 where it is not loaded.
	Attachments int
	// Host is the host of the session in a pool: sessions.host of a
	// central archive, else the archive's own host ("" without one).
	Host string
	// Tenant, TenantSource, TenantReview and TenantCandidates are the
	// tenant assignment (schema v16; empty before, and while unassigned).
	Tenant, TenantSource, TenantReview string
	TenantCandidates                   []string
}

// Repo returns the session's repository identity: remote URL, else git root, else cwd.
func (s SessionInfo) Repo() string { return repoOf(s.Session) }

// ListName is the name of the session in a list: DisplayName, else for a
// subagent "subagent of <parent>", else the project it ran in, else
// "(untitled)". DisplayName stays empty without a title; the JSON fields
// keep it.
func (s SessionInfo) ListName() string {
	if n := s.DisplayName(); n != "" {
		return n
	}
	if s.ParentID != "" {
		_, native, _ := strings.Cut(s.ParentID, ":")
		return "subagent of " + model.ShortNativeID(native)
	}
	if p := shortProject(s.Repo()); p != "" {
		return p
	}
	return "(untitled)"
}

// shortProject is "owner/repo" of a remote URL (https or scp style), else
// the base name of a path.
func shortProject(repo string) string {
	if repo == "" {
		return ""
	}
	if strings.Contains(repo, "://") || strings.Contains(repo, "@") {
		r := strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git")
		r = r[strings.LastIndexAny(r, ":")+1:]
		if i := strings.Index(r, "//"); i >= 0 {
			r = r[i+2:]
			if j := strings.Index(r, "/"); j >= 0 {
				r = r[j+1:]
			}
		}
		parts := strings.Split(strings.Trim(r, "/"), "/")
		if len(parts) > 2 {
			parts = parts[len(parts)-2:]
		}
		return strings.Join(parts, "/")
	}
	return filepath.Base(repo)
}

func repoOf(s model.Session) string {
	switch {
	case s.GitRemoteURL != "":
		return s.GitRemoteURL
	case s.GitRoot != "":
		return s.GitRoot
	}
	return s.Cwd
}

const repoExpr = `COALESCE(NULLIF(s.git_remote_url, ''), NULLIF(s.git_root, ''), s.cwd, '')`

func likeArg(sub string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(sub) + "%"
}

// sessionWhere builds conditions on alias "s" (and on "e.ts" for time if eventTime).
func (f SessionFilter) where(eventTime bool) ([]string, []any) {
	var cond []string
	var args []any
	if !f.Since.IsZero() {
		if eventTime {
			cond = append(cond, "e.ts >= ?")
		} else {
			cond = append(cond, "COALESCE(s.ended_at, s.started_at) >= ?")
		}
		args = append(args, formatTime(f.Since))
	}
	if !f.Until.IsZero() {
		if eventTime {
			cond = append(cond, "e.ts < ?")
		} else {
			cond = append(cond, "s.started_at < ?")
		}
		args = append(args, formatTime(f.Until))
	}
	if f.Repo != "" {
		cond = append(cond, `(s.git_remote_url LIKE ? ESCAPE '\' OR s.git_root LIKE ? ESCAPE '\' OR s.cwd LIKE ? ESCAPE '\')`)
		a := likeArg(f.Repo)
		args = append(args, a, a, a)
	}
	if f.Harness != "" {
		cond = append(cond, "s.harness = ?")
		args = append(args, f.Harness)
	}
	if f.TopLevel {
		cond = append(cond, "(s.parent_id IS NULL OR s.parent_id = '')")
	}
	if f.Host != "" {
		cond = append(cond, hostSQL("s")+" = ?")
		args = append(args, f.Host)
	}
	if f.Tenant != "" {
		cond = append(cond, "s.tenant = ?")
		args = append(args, f.Tenant)
	}
	if f.Review {
		cond = append(cond, reviewSQL("s"))
	}
	if f.TenantSource != "" {
		cond = append(cond, "s.tenant_source = ?")
		args = append(args, f.TenantSource)
	}
	if f.HideEmpty {
		cond = append(cond, "(COALESCE(s.started_at, '') <> '' OR EXISTS (SELECT 1 FROM events x WHERE x.session_id = s.id))")
	}
	if f.Name != "" {
		cond = append(cond, `(s.name LIKE ? ESCAPE '\' OR s.ai_title LIKE ? ESCAPE '\' OR s.agent_name LIKE ? ESCAPE '\')`)
		a := likeArg(f.Name)
		args = append(args, a, a, a)
	}
	if f.Account != "" {
		acc, _ := ownerExprs("")
		cond = append(cond, "("+acc+` LIKE ? ESCAPE '\')`)
		args = append(args, strings.TrimSuffix(strings.TrimPrefix(likeArg(f.Account), "%"), "%")+"%")
	}
	if f.Owners != nil {
		c, a := f.Owners.cond("")
		cond, args = append(cond, c), append(args, a...)
	}
	if len(f.Projects) > 0 && !eventTime {
		c, a := inCond(projectKeyExpr, f.Projects)
		cond = append(cond, "s.id IN (SELECT s.id FROM sessions s LEFT JOIN sessions p ON p.id = s.parent_id WHERE "+c+")")
		args = append(args, a...)
	}
	if f.Attachment != nil {
		var c string
		var a []any
		if eventTime {
			c, a = f.Attachment.eventCond()
		} else {
			c, a = f.Attachment.sessionCond()
		}
		cond, args = append(cond, c), append(args, a...)
	}
	return cond, args
}

func prefixed(cols, alias string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

const countCols = `(SELECT count(*) FROM events c WHERE c.session_id = s.id AND c.actor = 'human'),
	(SELECT count(*) FROM events c WHERE c.session_id = s.id AND c.actor = 'agent'),
	(SELECT count(*) FROM events c WHERE c.session_id = s.id),
	(SELECT f.id FROM sessions f WHERE f.continued_in = s.id ORDER BY f.started_at DESC, f.id LIMIT 1),
	(SELECT p.account_id FROM sessions p WHERE p.id = s.parent_id),
	(SELECT p.organization_id FROM sessions p WHERE p.id = s.parent_id)`

// archiveHostSQL is the archive's own host (archive_meta, schema v11).
const archiveHostSQL = `COALESCE((SELECT value FROM archive_meta WHERE key = 'host'), '')`

// hostSQL is the host of the session alias in a pool: its own host
// column (schema v13), else the archive's host. Filters use it; on an
// archive before v13 such a query fails with the migrate hint.
func hostSQL(alias string) string {
	return "COALESCE(NULLIF(" + alias + ".host, ''), " + archiveHostSQL + ")"
}

// hostExpr is hostSQL for the schema of the open archive: the archive's
// host before v13 (no host column), ” before v11 (no archive_meta).
func (s *Store) hostExpr(alias string) string {
	switch v := s.Version(); {
	case v >= PoolVersion:
		return hostSQL(alias)
	case v >= ArchiveVersion:
		return archiveHostSQL
	}
	return "''"
}

func (s *Store) querySessions(ctx context.Context, cond []string, args []any, limit int) ([]SessionInfo, error) {
	return s.querySessionsOn(ctx, s.db(), cond, args, limit)
}

// rowsQueryer is a *sql.DB or a *sql.Tx.
type rowsQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// querySessionsOn is querySessions on q, a transaction for a consistent
// read with other queries.
func (s *Store) querySessionsOn(ctx context.Context, q rowsQueryer, cond []string, args []any, limit int) ([]SessionInfo, error) {
	query := "SELECT " + prefixed(sessionCols, "s") + ", " + countCols + ", " + s.hostExpr("s") + ", " + s.tenantCols("s") + " FROM sessions s"
	if len(cond) > 0 {
		query += " WHERE " + strings.Join(cond, " AND ")
	}
	query += " ORDER BY s.started_at DESC, s.id"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SessionInfo
	for rows.Next() {
		var si SessionInfo
		var from, pAccount, pOrg sql.NullString
		var tn, tsrc, trev, tcand sql.NullString
		m, err := scanSession(rows, &si.HumanEvents, &si.AgentEvents, &si.Events, &from, &pAccount, &pOrg, &si.Host, &tn, &tsrc, &trev, &tcand)
		if err != nil {
			return nil, fmt.Errorf("store: sessions: %w", err)
		}
		si.Tenant, si.TenantSource, si.TenantReview = tn.String, tsrc.String, trev.String
		if tcand.String != "" {
			if err := json.Unmarshal([]byte(tcand.String), &si.TenantCandidates); err != nil {
				return nil, fmt.Errorf("store: session %s: tenant candidates: %w", m.ID, err)
			}
		}
		si.Session, si.ContinuedFrom = m, from.String
		si.ParentAccountID, si.ParentOrganizationID = pAccount.String, pOrg.String
		out = append(out, si)
	}
	return out, rows.Err()
}

// Sessions lists sessions matching f, newest start first.
func (s *Store) Sessions(ctx context.Context, f SessionFilter) ([]SessionInfo, error) {
	if f.Tenant != "" || f.Review || f.TenantSource != "" {
		if err := s.needTenants(); err != nil {
			return nil, err
		}
	}
	cond, args := f.where(false)
	list, err := s.querySessions(ctx, cond, args, f.Limit)
	if err != nil {
		return nil, err
	}
	return list, s.sessionsAttachments(ctx, list, f.Attachment)
}

// Session returns the session with exactly this ID, or ErrNotFound.
func (s *Store) Session(ctx context.Context, id string) (SessionInfo, error) {
	list, err := s.querySessions(ctx, []string{"s.id = ?"}, []any{id}, 1)
	if err != nil {
		return SessionInfo{}, err
	}
	if len(list) == 0 {
		return SessionInfo{}, ErrNotFound
	}
	return list[0], nil
}

// FindSession resolves a user reference: full ID, native ID, or a unique
// prefix of either. It returns ErrNotFound or ErrAmbiguous.
func (s *Store) FindSession(ctx context.Context, ref string) (SessionInfo, error) {
	if ref == "" {
		return SessionInfo{}, ErrNotFound
	}
	list, err := s.querySessions(ctx, []string{"(s.id = ? OR s.native_id = ?)"}, []any{ref, ref}, 2)
	if err != nil {
		return SessionInfo{}, err
	}
	if len(list) == 0 {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(ref) + "%"
		list, err = s.querySessions(ctx, []string{`(s.id LIKE ? ESCAPE '\' OR s.native_id LIKE ? ESCAPE '\')`}, []any{esc, esc}, 2)
		if err != nil {
			return SessionInfo{}, err
		}
	}
	switch len(list) {
	case 0:
		return SessionInfo{}, ErrNotFound
	case 1:
		return list[0], nil
	}
	return SessionInfo{}, ErrAmbiguous
}

// eventCols are the columns the read paths (Events, EventWindow, Search)
// load, from events aliased e joined with sources aliased src (eventFrom).
// raw is deliberately absent: no read command outputs it and it is by far
// the largest column, so loading it made show of a large session ten times
// slower (#131). Paths that need raw query it themselves (UserMessages for
// reindex --actors; backup copies the file).
const eventCols = `e.id, e.session_id, e.ts, e.kind, e.role, e.actor, e.text, e.tool_name, e.model, e.tokens_in, e.tokens_out, e.tokens_cache_read, e.tokens_cache_write, src.path, e.source_offset, e.input_kind`

// eventFrom is the FROM clause eventCols read from: the source path lives
// in sources since schema v5 (events.source_id).
const eventFrom = `events e LEFT JOIN sources src ON src.id = e.source_id`

func scanEvent(sc scanner, extra ...any) (model.Event, error) {
	var e model.Event
	var ts, kind, role, actor, text, tool, mdl, sp, ik sql.NullString
	var tin, tout, tcr, tcw, so sql.NullInt64
	dest := append([]any{&e.ID, &e.SessionID, &ts, &kind, &role, &actor, &text, &tool, &mdl, &tin, &tout, &tcr, &tcw, &sp, &so, &ik}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return e, err
	}
	e.TS = parseTime(ts)
	e.Kind, e.Role, e.Actor, e.Text = model.Kind(kind.String), role.String, model.Actor(actor.String), text.String
	e.ToolName, e.Model, e.TokensIn, e.TokensOut = tool.String, mdl.String, tin.Int64, tout.Int64
	e.TokensCacheRead, e.TokensCacheWrite = tcr.Int64, tcw.Int64
	e.SourcePath, e.SourceOffset = sp.String, so.Int64
	e.InputKind = model.InputKind(ik.String)
	return e, nil
}

// EventFilter narrows the events of a session (EventWindow). Zero fields do
// not filter.
type EventFilter struct {
	// All includes tool calls/results, automation, system and meta events.
	// Otherwise only the conversation is returned: messages (kind=message)
	// from human, agent and peer actors.
	All bool
	// Since/Until select events with Since <= ts < Until.
	Since, Until time.Time
	// FromEvent starts at this event (inclusive, exact ID) in session order.
	// The event must belong to the session, else ErrNotFound. It need not
	// be part of the conversation: without All, a tool event as FromEvent
	// starts at the next message.
	FromEvent string
	// Offset skips the first Offset events after the other filters.
	Offset int
	// Limit caps the number of events; 0 = no limit.
	Limit int
}

// Events returns the events of a session in order. Without all, only the
// conversation is returned: messages (kind=message) from human, agent and
// peer actors; no tool calls/results, automation, system or meta entries.
func (s *Store) Events(ctx context.Context, sessionID string, all bool) ([]model.Event, error) {
	return s.EventWindow(ctx, sessionID, EventFilter{All: all})
}

// EventWindow returns the events of a session in order (ts, then ingest
// order) that match f.
func (s *Store) EventWindow(ctx context.Context, sessionID string, f EventFilter) ([]model.Event, error) {
	q := "SELECT " + eventCols + " FROM " + eventFrom + " WHERE e.session_id = ?"
	args := []any{sessionID}
	if !f.All {
		q += " AND e.kind = 'message' AND e.actor IN ('human', 'agent', 'peer')"
	}
	if !f.Since.IsZero() {
		q += " AND e.ts >= ?"
		args = append(args, formatTime(f.Since))
	}
	if !f.Until.IsZero() {
		q += " AND e.ts < ?"
		args = append(args, formatTime(f.Until))
	}
	if f.FromEvent != "" {
		var n int
		if err := s.db().QueryRowContext(ctx, "SELECT count(*) FROM events WHERE id = ? AND session_id = ?", f.FromEvent, sessionID).Scan(&n); err != nil {
			return nil, fmt.Errorf("store: events: %w", err)
		}
		if n == 0 {
			return nil, ErrNotFound
		}
		q += " AND (e.ts, e.seq) >= (SELECT ts, seq FROM events WHERE id = ?)"
		args = append(args, f.FromEvent)
	}
	q += " ORDER BY e.ts, e.seq"
	if f.Limit > 0 || f.Offset > 0 {
		limit := f.Limit
		if limit <= 0 {
			limit = -1 // SQLite: no limit, but OFFSET needs a LIMIT clause
		}
		q += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, max(f.Offset, 0))
	}
	rows, err := s.db().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("store: events: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SearchFilter narrows a full-text search.
type SearchFilter struct {
	// SessionFilter filters by session; Since/Until apply to the event time.
	SessionFilter
	// SessionID restricts the search to one session (exact ID).
	SessionID string
	// Actor is an exact actor (human, agent, peer, automation, tool).
	Actor string
	// Kind is an exact event kind and Tool a tool name compared without case (#344: the
	// types input, answer, tool_call and tool_result).
	Kind, Tool string
	// Raw passes the query to FTS5 unchanged (AND/OR/NOT, "phrases", prefix*).
	// Otherwise every whitespace-separated term is quoted and all must match.
	Raw bool
	// ProjectKeys restricts to sessions whose raw project key (see
	// ProjectRef) is one of these; empty does not filter.
	ProjectKeys []string
	// HighlightStart/End wrap matches in snippets; default "[" and "]".
	HighlightStart, HighlightEnd string
}

// SearchHit is one matching event.
type SearchHit struct {
	Event       model.Event
	SessionName string // name, else AI title, else agent name, else native ID
	Repo        string
	Snippet     string
	Rank        float64 // bm25, lower is better
	// Project is the raw project key of the event's session.
	Project ProjectRef
	// Attachments are the attachments of the event, those of the kind of
	// the filter (every one without a filter); metadata only. Filled by
	// SearchTyped.
	Attachments []EventAttachment
}

// ftsQuery quotes every term so user input cannot produce FTS syntax errors.
func ftsQuery(q string) string {
	terms := strings.Fields(q)
	for i, t := range terms {
		terms[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}
	return strings.Join(terms, " ")
}

// Search runs a full-text query over event text, best matches first.
func (s *Store) Search(ctx context.Context, query string, f SearchFilter) ([]SearchHit, error) {
	if !f.Raw {
		query = ftsQuery(query)
	}
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	cond, args := f.where(query)
	q := "SELECT " + eventCols + `, COALESCE(NULLIF(s.name, ''), NULLIF(s.ai_title, ''), NULLIF(s.agent_name, ''), s.native_id, s.id), ` +
		repoExpr + `, snippet(events_fts, 0, ?, ?, '…', 16), bm25(events_fts), ` + projectCols + `
		FROM events_fts
		JOIN events e ON e.seq = events_fts.rowid
		LEFT JOIN sources src ON src.id = e.source_id
		JOIN sessions s ON s.id = e.session_id
		LEFT JOIN sessions p ON p.id = s.parent_id
		WHERE ` + strings.Join(cond, " AND ") + `
		ORDER BY bm25(events_fts), e.ts DESC`
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := s.db().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: search: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SearchHit
	for rows.Next() {
		var h SearchHit
		e, err := scanEvent(rows, &h.SessionName, &h.Repo, &h.Snippet, &h.Rank, &h.Project.Key, &h.Project.Dir, &h.Project.Remote)
		if err != nil {
			return nil, fmt.Errorf("store: search: %w", err)
		}
		h.Event, h.Project = e, h.Project.clean()
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: search: %w", err)
	}
	return out, nil
}

// SearchOrder sorts the rows of SearchBySession.
type SearchOrder string

const (
	// OrderFirstHit sorts by the first hit, oldest first: a timeline.
	OrderFirstHit SearchOrder = "first_hit"
	// OrderHits sorts by hit count, most hits first.
	OrderHits SearchOrder = "hits"
)

// SessionHits aggregates the hits of a full-text search in one session.
type SessionHits struct {
	SessionID   string
	SessionName string // name, else AI title, else agent name, else native ID
	Repo        string
	FirstHit    time.Time // time of the earliest hit
	LastHit     time.Time // time of the latest hit
	Hits        int
	Snippet     string // snippet of the earliest hit
}

// where builds the FTS match and the filters of f on aliases "e", "s"
// and "p" (the parent session, LEFT JOIN), with the snippet delimiters as
// the first two arguments.
func (f SearchFilter) where(query string) ([]string, []any) {
	hs, he := f.HighlightStart, f.HighlightEnd
	if hs == "" && he == "" {
		hs, he = "[", "]"
	}
	cond, args := f.eventCond()
	cond = append([]string{"events_fts MATCH ?"}, cond...)
	args = append([]any{hs, he, query}, args...)
	return cond, args
}

// eventCond builds the filters of f on the events, without the FTS match.
func (f SearchFilter) eventCond() ([]string, []any) {
	cond, args := f.SessionFilter.where(true)
	if f.Actor != "" {
		cond = append(cond, "e.actor = ?")
		args = append(args, f.Actor)
	}
	if f.Kind != "" {
		cond = append(cond, "e.kind = ?")
		args = append(args, f.Kind)
	}
	if f.Tool != "" {
		cond = append(cond, "e.tool_name = ? COLLATE NOCASE")
		args = append(args, f.Tool)
	}
	if f.SessionID != "" {
		cond = append(cond, "e.session_id = ?")
		args = append(args, f.SessionID)
	}
	if len(f.ProjectKeys) > 0 {
		c, a := inCond(projectKeyExpr, f.ProjectKeys)
		cond, args = append(cond, c), append(args, a...)
	}
	return cond, args
}

// SearchBySession runs a full-text query and groups the hits per session:
// one row per session (subagents included) with the time of the first and
// last hit, the hit count and the snippet of the first hit. With
// OrderFirstHit a Limit keeps the sessions with the latest hits and still
// lists them oldest first; with OrderHits it keeps the sessions with the
// most hits.
func (s *Store) SearchBySession(ctx context.Context, query string, f SearchFilter, order SearchOrder) ([]SessionHits, error) {
	switch order {
	case OrderFirstHit, "", OrderHits:
	default:
		return nil, fmt.Errorf("store: search: unknown order %q", order)
	}
	if !f.Raw {
		query = ftsQuery(query)
	}
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	cond, args := f.where(query)
	q := `WITH m AS (
			SELECT e.session_id, e.ts, e.seq, snippet(events_fts, 0, ?, ?, '…', 16) AS snip
			FROM events_fts
			JOIN events e ON e.seq = events_fts.rowid
			JOIN sessions s ON s.id = e.session_id
			LEFT JOIN sessions p ON p.id = s.parent_id
			WHERE ` + strings.Join(cond, " AND ") + `),
		g AS (SELECT session_id, min(ts) AS first_hit, max(ts) AS last_hit, count(*) AS hits FROM m GROUP BY session_id),
		r AS (SELECT g.session_id, COALESCE(NULLIF(s.name, ''), NULLIF(s.ai_title, ''), NULLIF(s.agent_name, ''), s.native_id, s.id) AS name, ` +
		repoExpr + ` AS repo, g.first_hit, g.last_hit, g.hits,
			(SELECT snip FROM m WHERE m.session_id = g.session_id ORDER BY m.ts, m.seq LIMIT 1) AS snip
		FROM g
		JOIN sessions s ON s.id = g.session_id)
		SELECT session_id, name, repo, first_hit, last_hit, hits, snip FROM `
	limit := ""
	if f.Limit > 0 {
		limit = fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	switch {
	case order == OrderHits:
		q += "r ORDER BY hits DESC, first_hit, session_id" + limit
	case limit != "":
		// Keep the sessions with the latest hits, then show them as a timeline.
		q += "(SELECT * FROM r ORDER BY last_hit DESC, session_id" + limit + ") ORDER BY first_hit, session_id"
	default:
		q += "r ORDER BY first_hit, session_id"
	}
	rows, err := s.db().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: search: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SessionHits
	for rows.Next() {
		var h SessionHits
		var first, last, snip sql.NullString
		if err := rows.Scan(&h.SessionID, &h.SessionName, &h.Repo, &first, &last, &h.Hits, &snip); err != nil {
			return nil, fmt.Errorf("store: search: %w", err)
		}
		h.FirstHit, h.LastHit, h.Snippet = parseTime(first), parseTime(last), snip.String
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: search: %w", err)
	}
	return out, nil
}

// StatsFilter selects the period for Stats.
type StatsFilter struct {
	Since, Until time.Time      // event time range [Since, Until); zero = open
	Location     *time.Location // time zone for days and hours; default UTC
	// Owners restricts to the sessions of these owners; nil does not filter.
	Owners *OwnerSet
	// Host keeps the sessions of this host (see SessionFilter.Host).
	Host string
	// Tenant keeps the sessions of this tenant (see SessionFilter.Tenant).
	Tenant string
	// Harness keeps the sessions of this harness (see SessionFilter.Harness).
	Harness string
}

// Activity counts sessions (distinct, with at least one human or agent
// event in the bucket) and human/agent events.
type Activity struct {
	Sessions int
	Human    int
	Agent    int
}

// DayActivity is the activity of one local day (YYYY-MM-DD).
type DayActivity struct {
	Day string
	Activity
}

// RepoActivity is the activity in one repository (see SessionInfo.Repo).
type RepoActivity struct {
	Repo string
	Activity
}

// Stats are aggregations over human and agent events.
type Stats struct {
	Total  Activity
	ByDay  []DayActivity  // sorted by day
	ByRepo []RepoActivity // sorted by events desc, then repo
	// ByWeekdayHour is indexed [weekday][hour], weekday 0 = Monday (ISO).
	ByWeekdayHour [7][24]Activity
}

type bucket struct {
	sessions     map[string]bool
	human, agent int
}

func (b *bucket) add(session, actor string) {
	if b.sessions == nil {
		b.sessions = map[string]bool{}
	}
	b.sessions[session] = true
	if actor == string(model.ActorHuman) {
		b.human++
	} else {
		b.agent++
	}
}

func (b *bucket) activity() Activity {
	return Activity{Sessions: len(b.sessions), Human: b.human, Agent: b.agent}
}

// Stats aggregates human and agent events per local day, weekday×hour and
// repo. Day and hour boundaries are computed in Go in f.Location, since
// SQLite has no time zone database.
func (s *Store) Stats(ctx context.Context, f StatsFilter) (Stats, error) {
	if f.Tenant != "" {
		if err := s.needTenants(); err != nil {
			return Stats{}, err
		}
	}
	loc := f.Location
	if loc == nil {
		loc = time.UTC
	}
	cond := []string{"e.actor IN ('human', 'agent')"}
	var args []any
	if !f.Since.IsZero() {
		cond = append(cond, "e.ts >= ?")
		args = append(args, formatTime(f.Since))
	}
	if !f.Until.IsZero() {
		cond = append(cond, "e.ts < ?")
		args = append(args, formatTime(f.Until))
	}
	if f.Owners != nil {
		c, a := f.Owners.cond("p")
		cond, args = append(cond, c), append(args, a...)
	}
	if f.Host != "" {
		cond, args = append(cond, hostSQL("s")+" = ?"), append(args, f.Host)
	}
	if f.Tenant != "" {
		cond, args = append(cond, "s.tenant = ?"), append(args, f.Tenant)
	}
	if f.Harness != "" {
		cond, args = append(cond, "s.harness = ?"), append(args, f.Harness)
	}
	rows, err := s.db().QueryContext(ctx, `SELECT e.ts, e.actor, e.session_id, `+repoExpr+`
		FROM events e JOIN sessions s ON s.id = e.session_id
		LEFT JOIN sessions p ON p.id = s.parent_id
		WHERE `+strings.Join(cond, " AND "), args...)
	if err != nil {
		return Stats{}, fmt.Errorf("store: stats: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var total bucket
	days := map[string]*bucket{}
	repos := map[string]*bucket{}
	var wh [7][24]bucket
	for rows.Next() {
		var tsv sql.NullString
		var actor, session, repo string
		if err := rows.Scan(&tsv, &actor, &session, &repo); err != nil {
			return Stats{}, fmt.Errorf("store: stats: %w", err)
		}
		t := parseTime(tsv)
		if t.IsZero() {
			continue
		}
		lt := t.In(loc)
		day := lt.Format("2006-01-02")
		if days[day] == nil {
			days[day] = &bucket{}
		}
		if repos[repo] == nil {
			repos[repo] = &bucket{}
		}
		total.add(session, actor)
		days[day].add(session, actor)
		repos[repo].add(session, actor)
		wd := (int(lt.Weekday()) + 6) % 7
		wh[wd][lt.Hour()].add(session, actor)
	}
	if err := rows.Err(); err != nil {
		return Stats{}, fmt.Errorf("store: stats: %w", err)
	}
	st := Stats{Total: total.activity()}
	for d, b := range days {
		st.ByDay = append(st.ByDay, DayActivity{Day: d, Activity: b.activity()})
	}
	sort.Slice(st.ByDay, func(i, j int) bool { return st.ByDay[i].Day < st.ByDay[j].Day })
	for r, b := range repos {
		st.ByRepo = append(st.ByRepo, RepoActivity{Repo: r, Activity: b.activity()})
	}
	sort.Slice(st.ByRepo, func(i, j int) bool {
		a, b := st.ByRepo[i], st.ByRepo[j]
		if na, nb := a.Human+a.Agent, b.Human+b.Agent; na != nb {
			return na > nb
		}
		return a.Repo < b.Repo
	})
	for d := range wh {
		for h := range wh[d] {
			st.ByWeekdayHour[d][h] = wh[d][h].activity()
		}
	}
	return st, nil
}

// Status holds counts for `total-recall status`.
type Status struct {
	Sessions   int
	Events     int
	Sources    int
	LastIngest map[string]time.Time // per harness, from sources.ingested_at
}

// Status returns row counts and the last ingest time per harness.
func (s *Store) Status(ctx context.Context) (Status, error) {
	st := Status{LastIngest: map[string]time.Time{}}
	if err := s.db().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM sessions), (SELECT count(*) FROM events), (SELECT count(*) FROM sources)`).
		Scan(&st.Sessions, &st.Events, &st.Sources); err != nil {
		return st, fmt.Errorf("store: status: %w", err)
	}
	rows, err := s.db().QueryContext(ctx, `SELECT harness, MAX(ingested_at) FROM sources GROUP BY harness`)
	if err != nil {
		return st, fmt.Errorf("store: status: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var h string
		var at sql.NullString
		if err := rows.Scan(&h, &at); err != nil {
			return st, fmt.Errorf("store: status: %w", err)
		}
		st.LastIngest[h] = parseTime(at)
	}
	return st, rows.Err()
}
