package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// HumanEventsFilter selects the range of HumanEvents.
type HumanEventsFilter struct {
	// Since/Until select events by time in [Since, Until); a zero bound is
	// open.
	Since, Until time.Time
	// Tenant keeps the events of the sessions of this tenant (schema v16);
	// "" keeps all. The working time of a tenant is computed from its
	// sessions alone: the gaps to messages of other tenants' sessions do
	// not count for it.
	Tenant string
	// Harness keeps the events of the sessions of this harness, computed
	// like Tenant from its sessions alone; "" keeps all.
	Harness string
}

// HumanEvent is one own message (actor human) with its session and
// project, as the working-time estimate needs it (internal/worktime).
type HumanEvent struct {
	Time      time.Time
	SessionID string
	Title     string // display name of the session, "" without
	// Project is the key of the activity dimension project: the session's
	// git root, else its working directory (Dir is then true); a subagent
	// resolves to its parent like ActivitySeries.
	Project   string
	Dir       bool
	RemoteURL string // normalized remote URL, "" without a repository
	Text      string // the message, "" without text
}

// HumanEvents returns the human events of the range in time order with
// their text, session title and project. Agent, peer, automation and tool
// events are left out.
func (s *Store) HumanEvents(ctx context.Context, f HumanEventsFilter) ([]HumanEvent, error) {
	cond := []string{"e.actor = 'human'"}
	var args []any
	if f.Tenant != "" {
		if err := s.needTenants(); err != nil {
			return nil, err
		}
		cond = append(cond, "e.session_id IN (SELECT id FROM sessions WHERE tenant = ?)")
		args = append(args, f.Tenant)
	}
	if f.Harness != "" {
		cond = append(cond, "e.session_id IN (SELECT id FROM sessions WHERE harness = ?)")
		args = append(args, f.Harness)
	}
	if !f.Since.IsZero() {
		cond = append(cond, "e.ts >= ?")
		args = append(args, formatTime(f.Since))
	}
	if !f.Until.IsZero() {
		cond = append(cond, "e.ts < ?")
		args = append(args, formatTime(f.Until))
	}
	rows, err := s.db().QueryContext(ctx, `SELECT e.ts, e.session_id, COALESCE(e.text, ''), COALESCE(s.display_name, ''),
			COALESCE(s.parent_id, ''), COALESCE(s.cwd, ''), COALESCE(s.git_root, ''), COALESCE(s.git_remote_url, ''),
			COALESCE(p.cwd, ''), COALESCE(p.git_root, ''), COALESCE(p.git_remote_url, '')
		FROM events e
		JOIN sessions s ON s.id = e.session_id
		LEFT JOIN sessions p ON p.id = s.parent_id
		WHERE `+strings.Join(cond, " AND ")+`
		ORDER BY e.ts, e.seq`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: human events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []HumanEvent
	for rows.Next() {
		var tsv sql.NullString
		var session, text, title, parentID, cwd, gitRoot, remote, pcwd, pgitRoot, premote string
		if err := rows.Scan(&tsv, &session, &text, &title, &parentID, &cwd, &gitRoot, &remote, &pcwd, &pgitRoot, &premote); err != nil {
			return nil, fmt.Errorf("store: human events: %w", err)
		}
		t := parseTime(tsv)
		if t.IsZero() {
			continue
		}
		if pgitRoot != "" || pcwd != "" {
			remote = premote
		}
		key, dir := activityKey(DimProject, "", parentID, cwd, gitRoot, pcwd, pgitRoot, Owner{}, nil)
		if dir {
			remote = ""
		}
		out = append(out, HumanEvent{Time: t, SessionID: session, Title: title, Project: key, Dir: dir, RemoteURL: remote, Text: text})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: human events: %w", err)
	}
	return out, nil
}

// TenantDayRevisions returns, per day of [since, until) with events in
// sessions of the tenant (local midnight in loc, days beginning at
// dayStart), the revision of that day for a reader of the tenant's
// working time: the highest of (a) the changed_rev of the day's events in
// sessions that are the tenant's now, (b) the assign_rev of those
// sessions and of their parents, and (c) the revision of the tenant's
// exits (tenant_exits) of sessions with events on the day, whatever
// tenant they have now. A reader that saw a lower revision for a day
// reads the day again. assign_rev (schema v17, #561) rises only with the
// session's tenant or project, not with a new title or end like
// changed_rev: a new message of a long session raises its own day (its
// event), not every day of the session. The config's project rules act
// on read; config_hash in /v1/health covers their change. Days without
// any of them are absent.
func (s *Store) TenantDayRevisions(ctx context.Context, tenant string, since, until time.Time, loc *time.Location, dayStart time.Duration) (map[time.Time]int64, error) {
	if err := s.needTenants(); err != nil {
		return nil, err
	}
	out := map[time.Time]int64{}
	note := func(ts sql.NullString, rev int64) {
		t := parseTime(ts)
		if t.IsZero() {
			return
		}
		d := DayOf(t, loc, dayStart)
		if rev > out[d] {
			out[d] = rev
		}
	}
	rng := func(col string) (string, []any) {
		var cond string
		var args []any
		if !since.IsZero() {
			cond += " AND " + col + " >= ?"
			args = append(args, formatTime(since))
		}
		if !until.IsZero() {
			cond += " AND " + col + " < ?"
			args = append(args, formatTime(until))
		}
		return cond, args
	}
	cond, rargs := rng("e.ts")
	for _, q := range []string{
		// (a) and (b): the events of the tenant's sessions.
		`SELECT e.ts, max(COALESCE(e.changed_rev, 0), COALESCE(s.assign_rev, 0), COALESCE(p.assign_rev, 0))
			FROM events e JOIN sessions s ON s.id = e.session_id
			LEFT JOIN sessions p ON p.id = s.parent_id
			WHERE s.tenant = ?` + cond,
		// (c): the events of the sessions that left the tenant.
		`SELECT e.ts, x.rev
			FROM (SELECT session_id, max(rev) AS rev FROM tenant_exits WHERE tenant = ? GROUP BY session_id) x
			JOIN events e ON e.session_id = x.session_id
			WHERE 1` + cond,
	} {
		rows, err := s.db().QueryContext(ctx, q, append([]any{tenant}, rargs...)...)
		if err != nil {
			return nil, fmt.Errorf("store: tenant day revisions: %w", err)
		}
		for rows.Next() {
			var ts sql.NullString
			var rev int64
			if err := rows.Scan(&ts, &rev); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("store: tenant day revisions: %w", err)
			}
			note(ts, rev)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("store: tenant day revisions: %w", err)
		}
	}
	return out, nil
}
