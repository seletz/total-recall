package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Period is the bucket width of an ActivitySeries.
type Period int

// Periods of ActivitySeries.
const (
	PeriodDay   Period = iota // local calendar day, label 2006-01-02
	PeriodWeek                // ISO week starting Monday, label 2006-W02
	PeriodMonth               // calendar month, label 2006-01
)

// String returns day, week or month.
func (p Period) String() string {
	switch p {
	case PeriodDay:
		return "day"
	case PeriodWeek:
		return "week"
	case PeriodMonth:
		return "month"
	}
	return fmt.Sprintf("Period(%d)", int(p))
}

// ParsePeriod returns the Period named by s: day, week or month.
func ParsePeriod(s string) (Period, error) {
	for _, p := range []Period{PeriodDay, PeriodWeek, PeriodMonth} {
		if p.String() == s {
			return p, nil
		}
	}
	return 0, fmt.Errorf("invalid period %q (day, week, month)", s)
}

// Dimension is the grouping of an ActivitySeries within each period.
type Dimension int

// Dimensions of ActivitySeries.
const (
	// DimProject groups by the raw project key: the session's git root, else
	// its cwd. Subagent sessions take the key of their parent session. The
	// mapping to a display name is left to the caller.
	DimProject Dimension = iota
	// DimAgent groups by "<harness> main" (no parent) or "<harness> subagent".
	DimAgent
	// DimDirectory groups by cwd. Subagent sessions take the cwd of their
	// parent session.
	DimDirectory
	// DimAccount groups by the login of the session: the key is
	// "<account_id>/<organization_id>" (the account ID alone for a session
	// without an organization), see account.Key. Subagent sessions without
	// an owner take their parent's; sessions without any owner fall under
	// UnknownAccountKey. The mapping to a name is left to the caller.
	DimAccount
	// DimAccountGroup groups by the group of the login (ActivityFilter.Group
	// maps the account and organization ID to it). Logins without a group
	// fall under UngroupedKey, sessions without any owner under
	// UnknownAccountKey.
	DimAccountGroup
	// DimHost groups by the host of the session in a central archive of a
	// pool (sessions.host, schema v13); sessions ingested here take the
	// archive's own host (archive_meta), "" without one.
	DimHost
	// DimTenant groups by the tenant of the session (schema v16); the
	// sessions on the review list fall under TenantReviewKey, those not
	// assigned under TenantNoneKey, so the keys add up to the whole.
	DimTenant
)

// String returns project, agent, directory, account, account-group, host or
// tenant.
func (d Dimension) String() string {
	switch d {
	case DimProject:
		return "project"
	case DimAgent:
		return "agent"
	case DimDirectory:
		return "directory"
	case DimAccount:
		return "account"
	case DimAccountGroup:
		return "account-group"
	case DimHost:
		return "host"
	case DimTenant:
		return "tenant"
	}
	return fmt.Sprintf("Dimension(%d)", int(d))
}

// ParseDimension returns the Dimension named by s: project, agent,
// directory, account, account-group, host or tenant.
func ParseDimension(s string) (Dimension, error) {
	for _, d := range []Dimension{DimProject, DimAgent, DimDirectory, DimAccount, DimAccountGroup, DimHost, DimTenant} {
		if d.String() == s {
			return d, nil
		}
	}
	return 0, fmt.Errorf("invalid dimension %q (project, agent, directory, account, account-group, host, tenant)", s)
}

// OtherKey is the key under which ActivitySeries folds the dimension values
// beyond TopN.
const OtherKey = "other"

// UnknownAccountKey is the key of DimAccount for sessions without an
// account (transcripts older than the session-owner record, other
// harnesses).
const UnknownAccountKey = "unknown"

// UngroupedKey is the key of DimAccountGroup for logins without a group.
const UngroupedKey = "ungrouped"

// ActivityFilter selects the range, resolution and grouping of ActivitySeries.
type ActivityFilter struct {
	// Since/Until select events by time in [Since, Until). A zero Since starts
	// at the first matching event, a zero Until ends after the last one.
	Since, Until time.Time
	// Location is the time zone for period boundaries; default UTC.
	Location  *time.Location
	Period    Period
	Dimension Dimension
	// TopN keeps the TopN largest keys (by total human+agent events over the
	// whole range) and folds the rest of every period into OtherKey, which is
	// always the last key. 0 keeps all keys.
	TopN int
	// Project renames the keys of DimProject before they are counted and
	// folded: it gets the raw key (the git root, else the working
	// directory), whether it is a working directory and the remote URL ("",
	// without a repository) and returns the key to count under. Keys with
	// the same result are merged, so one configured project can span several
	// repositories (project.Resolver.Key); a key it renames is no longer a
	// directory. nil keeps the raw keys. Ignored for the other dimensions.
	Project func(key string, dir bool, remote string) string
	// Group maps the account and organization ID of a session to the key
	// of DimAccountGroup ("" = ungrouped). nil puts every login under
	// UngroupedKey. Ignored for the other dimensions.
	Group func(account, organization string) string
	// Owners restricts to the sessions of these owners; nil does not filter.
	Owners *OwnerSet
	// Host keeps the sessions of this host (see SessionFilter.Host).
	Host string
	// Tenant keeps the sessions of this tenant (see SessionFilter.Tenant).
	Tenant string
	// Harness keeps the sessions of this harness (see SessionFilter.Harness).
	Harness string
}

// ActivityCell is the activity of one dimension value in one period.
type ActivityCell struct {
	Key string // project key, "<harness> main"/"<harness> subagent", directory or OtherKey
	Activity
}

// ActivityBucket is one period of an ActivitySeries.
type ActivityBucket struct {
	Start time.Time // start of the period in the filter's Location
	Label string    // 2006-01-02, 2006-W02 or 2006-01
	// Cells has one entry per ActivitySeries.Keys in the same order, so
	// Cells[i].Key == Keys[i]; cells without activity are zero.
	Cells []ActivityCell
}

// ActivitySeries is activity per period and dimension value.
type ActivitySeries struct {
	Buckets []ActivityBucket // every period between Since and Until, including empty ones
	Keys    []string         // dimension values by total volume descending, then by key; OtherKey last
	// Dirs are the Keys of DimProject that are working directories of
	// sessions without a repository, sorted; a key that is the git root of
	// any session is not listed. Empty for the other dimensions. Display
	// code uses it to show such keys as paths (see internal/project).
	Dirs []string
	// Sessions counts the distinct sessions with activity anywhere in the
	// window, each once; KeySessions does the same per entry of Keys, in
	// the same order (OtherKey included). Unlike Activity.Sessions of the
	// cells, a session active in several periods counts once here.
	Sessions    int
	KeySessions []int
	// Peer and Automation count the events of those actors in the window.
	// They are no cells (the series is human and agent), but a figure of
	// their own, so that the numbers of the window add up to the events of
	// the archive.
	Peer, Automation int
}

// periodStart returns the start of the period containing t, in t's location.
func periodStart(t time.Time, p Period) time.Time {
	y, m, d := t.Date()
	switch p {
	case PeriodWeek:
		d -= (int(t.Weekday()) + 6) % 7 // back to Monday
	case PeriodMonth:
		d = 1
	}
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// periodNext returns the start of the period after the one starting at start.
func periodNext(start time.Time, p Period) time.Time {
	y, m, d := start.Date()
	switch p {
	case PeriodWeek:
		d += 7
	case PeriodMonth:
		m++
	default:
		d++
	}
	return time.Date(y, m, d, 0, 0, 0, 0, start.Location())
}

// periodLabel formats the start of a period.
func periodLabel(start time.Time, p Period) string {
	switch p {
	case PeriodWeek:
		y, w := start.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case PeriodMonth:
		return start.Format("2006-01")
	}
	return start.Format("2006-01-02")
}

// activityKey derives the dimension value of a session. Parent columns are
// empty when the session has no parent or the parent is unknown. dir is
// true when the key of DimProject is a working directory, not a git root.
func activityKey(d Dimension, harness, parentID, cwd, gitRoot, parentCwd, parentGitRoot string, owner Owner, group func(account, organization string) string) (key string, dir bool) {
	switch d {
	case DimAgent:
		if parentID != "" {
			return harness + " subagent", false
		}
		return harness + " main", false
	case DimAccount, DimAccountGroup:
		if owner == (Owner{}) {
			return UnknownAccountKey, false
		}
		if d == DimAccountGroup {
			if group != nil {
				if g := group(owner.Account, owner.Organization); g != "" {
					return g, false
				}
			}
			return UngroupedKey, false
		}
		return ownerKey(owner), false
	case DimDirectory:
		if parentCwd != "" {
			return parentCwd, false
		}
		return cwd, false
	}
	if parentGitRoot != "" || parentCwd != "" {
		gitRoot, cwd = parentGitRoot, parentCwd
	}
	if gitRoot != "" {
		return gitRoot, false
	}
	return cwd, true
}

// ownerKey is the key of DimAccount: "account/organization", the account
// alone without an organization (see account.Key).
func ownerKey(o Owner) string {
	if o.Organization == "" {
		return o.Account
	}
	return o.Account + "/" + o.Organization
}

// mapProject applies the project mapper of a filter to a key of DimProject.
// The remote URL is the parent's when the key came from the parent session
// (like the key itself) and "" for a working directory without repository;
// a renamed key is no directory any more.
func mapProject(m func(key string, dir bool, remote string) string, key string, dir bool, remote, premote, pcwd, pgitRoot string) (string, bool) {
	if pgitRoot != "" || pcwd != "" {
		remote = premote
	}
	if dir {
		remote = ""
	}
	mapped := m(key, dir, remote)
	if mapped != key {
		return mapped, false
	}
	return key, dir
}

func (b *bucket) merge(o *bucket) {
	for id := range o.sessions {
		if b.sessions == nil {
			b.sessions = map[string]bool{}
		}
		b.sessions[id] = true
	}
	b.human += o.human
	b.agent += o.agent
}

// ActivitySeries aggregates human and agent events per period and
// dimension value. Like Stats it runs a single query over events ⨝ sessions
// and buckets in Go in f.Location. Subagent sessions resolve one level up to
// their parent for DimProject and DimDirectory.
func (s *Store) ActivitySeries(ctx context.Context, f ActivityFilter) (ActivitySeries, error) {
	if f.Tenant != "" {
		if err := s.needTenants(); err != nil {
			return ActivitySeries{}, err
		}
	}
	switch f.Period {
	case PeriodDay, PeriodWeek, PeriodMonth:
	default:
		return ActivitySeries{}, fmt.Errorf("store: activity: invalid period %s", f.Period)
	}
	switch f.Dimension {
	case DimProject, DimAgent, DimDirectory, DimAccount, DimAccountGroup, DimHost, DimTenant:
	default:
		return ActivitySeries{}, fmt.Errorf("store: activity: invalid dimension %s", f.Dimension)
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
	rows, err := s.db().QueryContext(ctx, `SELECT e.ts, e.actor, e.session_id, `+s.hostExpr("s")+`, `+s.tenantKeyExpr("s")+`,
			s.harness, COALESCE(s.parent_id, ''), COALESCE(s.cwd, ''), COALESCE(s.git_root, ''),
			COALESCE(p.cwd, ''), COALESCE(p.git_root, ''), COALESCE(s.account_id, ''), COALESCE(s.organization_id, ''), COALESCE(p.account_id, ''), COALESCE(p.organization_id, ''),
			COALESCE(s.git_remote_url, ''), COALESCE(p.git_remote_url, '')
		FROM events e
		JOIN sessions s ON s.id = e.session_id
		LEFT JOIN sessions p ON p.id = s.parent_id
		WHERE `+strings.Join(cond, " AND "), args...)
	if err != nil {
		return ActivitySeries{}, fmt.Errorf("store: activity: %w", err)
	}
	defer func() { _ = rows.Close() }()
	periods := map[time.Time]map[string]*bucket{} // period start -> key -> bucket
	totals := map[string]int{}
	window := map[string]map[string]bool{} // key -> sessions with activity in the window
	isDir := map[string]bool{}             // DimProject key -> seen only as cwd (no git root)
	var first, last time.Time
	for rows.Next() {
		var tsv sql.NullString
		var actor, session, host, tenantKey, harness, parentID, cwd, gitRoot, pcwd, pgitRoot, account, org, paccount, porg, remote, premote string
		if err := rows.Scan(&tsv, &actor, &session, &host, &tenantKey, &harness, &parentID, &cwd, &gitRoot, &pcwd, &pgitRoot, &account, &org, &paccount, &porg, &remote, &premote); err != nil {
			return ActivitySeries{}, fmt.Errorf("store: activity: %w", err)
		}
		t := parseTime(tsv)
		if t.IsZero() {
			continue
		}
		start := periodStart(t.In(loc), f.Period)
		owner := Owner{account, org}
		if owner == (Owner{}) {
			owner = Owner{paccount, porg}
		}
		key, dir := activityKey(f.Dimension, harness, parentID, cwd, gitRoot, pcwd, pgitRoot, owner, f.Group)
		if f.Dimension == DimHost {
			key, dir = host, false
		}
		if f.Dimension == DimTenant {
			key, dir = tenantKey, false
		}
		if f.Dimension == DimProject && f.Project != nil {
			key, dir = mapProject(f.Project, key, dir, remote, premote, pcwd, pgitRoot)
		}
		if seen, ok := isDir[key]; !ok || seen {
			isDir[key] = dir
		}
		keys := periods[start]
		if keys == nil {
			keys = map[string]*bucket{}
			periods[start] = keys
		}
		if keys[key] == nil {
			keys[key] = &bucket{}
		}
		keys[key].add(session, actor)
		if window[key] == nil {
			window[key] = map[string]bool{}
		}
		window[key][session] = true
		totals[key]++
		if first.IsZero() || start.Before(first) {
			first = start
		}
		if start.After(last) {
			last = start
		}
	}
	if err := rows.Err(); err != nil {
		return ActivitySeries{}, fmt.Errorf("store: activity: %w", err)
	}

	keys := make([]string, 0, len(totals))
	for k := range totals {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if totals[keys[i]] != totals[keys[j]] {
			return totals[keys[i]] > totals[keys[j]]
		}
		return keys[i] < keys[j]
	})
	fold := f.TopN > 0 && len(keys) > f.TopN
	if fold {
		keys = append(keys[:f.TopN:f.TopN], OtherKey)
	}
	top := map[string]bool{}
	for _, k := range keys {
		top[k] = true
	}

	var since, until time.Time
	if f.Since.IsZero() {
		since = first
	} else {
		since = periodStart(f.Since.In(loc), f.Period)
	}
	if f.Until.IsZero() {
		if !last.IsZero() {
			until = periodNext(last, f.Period)
		}
	} else {
		until = f.Until.In(loc)
	}
	out := ActivitySeries{Keys: keys}
	var err2 error
	if out.Peer, out.Automation, err2 = s.otherActors(ctx, f); err2 != nil {
		return ActivitySeries{}, err2
	}
	for _, k := range keys {
		if isDir[k] {
			out.Dirs = append(out.Dirs, k)
		}
	}
	sort.Strings(out.Dirs)
	if len(keys) > 0 {
		// A session has one key per dimension, so the distinct sessions of
		// the window are the sum over the keys and OtherKey is the sum over
		// the folded keys.
		out.KeySessions = make([]int, len(keys))
		var other int
		for k, sessions := range window {
			n := len(sessions)
			out.Sessions += n
			if fold && !top[k] {
				other += n
				continue
			}
			for i, kk := range keys {
				if kk == k {
					out.KeySessions[i] = n
					break
				}
			}
		}
		if fold {
			out.KeySessions[len(keys)-1] = other
		}
	}
	if since.IsZero() || until.IsZero() {
		return out, nil
	}
	for start := since; start.Before(until); start = periodNext(start, f.Period) {
		b := ActivityBucket{Start: start, Label: periodLabel(start, f.Period), Cells: make([]ActivityCell, len(keys))}
		for i, k := range keys {
			b.Cells[i].Key = k
		}
		var other bucket
		for k, kb := range periods[start] {
			if fold && !top[k] {
				other.merge(kb)
				continue
			}
			for i, kk := range keys {
				if kk == k {
					b.Cells[i].Activity = kb.activity()
					break
				}
			}
		}
		if fold {
			b.Cells[len(keys)-1].Activity = other.activity()
		}
		out.Buckets = append(out.Buckets, b)
	}
	return out, nil
}

// otherActors counts the peer and automation events of the window of f,
// with the same time range and owners as the series itself.
func (s *Store) otherActors(ctx context.Context, f ActivityFilter) (peer, automation int, err error) {
	cond := []string{"e.actor IN ('peer', 'automation')"}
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
	rows, err := s.db().QueryContext(ctx, `SELECT e.actor, COUNT(*)
		FROM events e JOIN sessions s ON s.id = e.session_id
		LEFT JOIN sessions p ON p.id = s.parent_id
		WHERE `+strings.Join(cond, " AND ")+` GROUP BY e.actor`, args...)
	if err != nil {
		return 0, 0, fmt.Errorf("store: activity: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var actor string
		var n int
		if err := rows.Scan(&actor, &n); err != nil {
			return 0, 0, fmt.Errorf("store: activity: %w", err)
		}
		if actor == "peer" {
			peer = n
		} else {
			automation = n
		}
	}
	return peer, automation, rows.Err()
}
