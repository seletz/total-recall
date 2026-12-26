package demo_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/holiday"
	"github.com/seletz/total-recall/internal/screenshot"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

var ctx = context.Background()

// TestMain builds the archive once for the package (unless
// TOTAL_RECALL_DEMO_DB names a prebuilt one): a build takes a second, but
// far longer under the race detector.
func TestMain(m *testing.M) {
	code := fixturedb.DemoMain(m)
	if poolDir != "" {
		_ = os.RemoveAll(poolDir)
	}
	os.Exit(code)
}

func rawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// dump returns every event of the archive in ingest order.
func dump(t *testing.T, path string) string {
	t.Helper()
	db := rawDB(t, path)
	rows, err := db.Query("SELECT id, session_id, ts, actor, kind, text FROM events ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var b strings.Builder
	for rows.Next() {
		var id, sid, ts, actor, kind string
		var text sql.NullString
		if err := rows.Scan(&id, &sid, &ts, &actor, &kind, &text); err != nil {
			t.Fatal(err)
		}
		b.WriteString(strings.Join([]string{id, sid, ts, actor, kind, text.String}, "\t") + "\n")
	}
	return b.String()
}

// TestBuild: a build replaces whatever is at the path, reports its counts
// and yields the same events as the shared archive of the package, so a
// prebuilt archive and one built by a test are interchangeable.
func TestBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.db")
	if err := os.WriteFile(path, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := demo.Build(ctx, path)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if n := count(t, rawDB(t, path), "SELECT count(*) FROM sessions"); n != sum.Sessions || n == 0 {
		t.Errorf("sessions = %d, summary %+v", n, sum)
	}
	if n := count(t, rawDB(t, path), "SELECT count(*) FROM events"); n != sum.Events || n == 0 {
		t.Errorf("events = %d, summary %+v", n, sum)
	}
	_, shared := fixturedb.Demo(t)
	if dump(t, path) != dump(t, shared) {
		t.Error("two builds differ")
	}
}

// TestSynthetic: nothing in the archive points at the machine that built
// it; the transcripts claim to live in the fictional home directory.
func TestSynthetic(t *testing.T) {
	_, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	needles := []string{"/Users", "seletz", "/tmp", "/var/", os.TempDir(), filepath.Dir(path)}
	if hit, err := screenshot.Scan(ctx, db, needles); err != nil {
		t.Fatal(err)
	} else if hit != "" {
		t.Errorf("archive holds a real path in %s", hit)
	}
	// Claude transcripts below the projects directory, Crush databases in
	// the project directories, OpenCode's one database in its data
	// directory, Vibe's session directories in its home.
	const outside = "(path NOT LIKE ? AND path NOT LIKE ? AND path <> ? AND path NOT LIKE ? AND path <> ? AND path NOT LIKE ?)"
	vibeSrc := demo.VibeHome + "/logs/session/unified/%"
	crushDB := demo.Home + "/src/%/.crush/crush.db"
	coworkSrc := demo.CoworkDir + "/%/.claude/projects/%"
	if n := count(t, db, "SELECT count(*) FROM sources WHERE "+outside, demo.Projects+"/%", crushDB, demo.OpenCodeDB, coworkSrc, demo.ClaudeAIExport, vibeSrc); n != 0 {
		t.Errorf("%d sources outside %s and the sources of the other harnesses", n, demo.Projects)
	}
	// The memory was scanned in the demo's projects dir (#495), the one
	// of the second login (#530) and Cowork's sessions directory (#498).
	if n := count(t, db, "SELECT count(*) FROM memory_projects WHERE root NOT IN (?, ?, ?)", demo.Projects, demo.AccountProjects, demo.CoworkDir); n != 0 {
		t.Errorf("%d memory projects with a root other than %s", n, demo.Projects)
	}
	// kompass has memory in both projects dirs: two projects, one per
	// root, each with its own files and the cwd of the archived sessions.
	if n := count(t, db, "SELECT count(*) FROM memory_projects WHERE harness = 'claude' AND key = '-home-mara-src-kompass' AND cwd = ? AND root IN (?, ?)",
		demo.Home+"/src/kompass", demo.Projects, demo.AccountProjects); n != 2 {
		t.Errorf("%d memory projects of kompass, want one per projects dir", n)
	}
	if n := count(t, db, "SELECT count(*) FROM memory_files f JOIN memory_projects p ON p.id = f.project_id WHERE p.root = ?", demo.AccountProjects); n != 2 {
		t.Errorf("%d memory files of the second login, want 2", n)
	}
	if n := count(t, db, "SELECT count(*) FROM events e LEFT JOIN sources s ON s.id = e.source_id WHERE s.path IS NULL OR (s.path NOT LIKE ? AND s.path NOT LIKE ? AND s.path <> ? AND s.path NOT LIKE ? AND s.path <> ? AND s.path NOT LIKE ?)", demo.Projects+"/%", crushDB, demo.OpenCodeDB, coworkSrc, demo.ClaudeAIExport, vibeSrc); n != 0 {
		t.Errorf("%d events without a source or with one outside %s and the sources of the other harnesses", n, demo.Projects)
	}
	if n := count(t, db, "SELECT count(*) FROM sources WHERE harness = 'crush'"); n != 1 {
		t.Errorf("%d Crush databases, want 1", n)
	}
	if n := count(t, db, "SELECT count(*) FROM sources WHERE harness = 'opencode' AND path = ?", demo.OpenCodeDB); n != 1 {
		t.Errorf("%d OpenCode databases at %s, want 1", n, demo.OpenCodeDB)
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE display_name IS NULL"); n != 0 {
		t.Errorf("%d sessions without a title", n)
	}
	// The claude.ai chats without folder count under /claude.ai and the
	// path of their claude.ai project, which are no directories (#501).
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE cwd NOT LIKE ? AND cwd <> '/claude.ai' AND cwd NOT LIKE '/claude.ai/%'", demo.Home+"/%"); n != 0 {
		t.Errorf("%d sessions outside %s", n, demo.Home)
	}
	if n := count(t, db, "SELECT count(*) FROM events WHERE kind = 'tool_use'"); n == 0 {
		t.Error("no tool_use events; the session view shows tools")
	}
	if n := count(t, db, "SELECT count(*) FROM events WHERE ts >= ?", demo.Now.UTC().Format(time.RFC3339)); n != 0 {
		t.Errorf("%d events after the demo clock %s", n, demo.Now)
	}
	// A scan sees a memory version only after it was written (#515).
	if n := count(t, db, "SELECT count(*) FROM memory_versions WHERE observed_at < ts"); n != 0 {
		t.Errorf("%d memory versions observed before they changed", n)
	}
	// Only kompass has earlier states; the rest of the memory is seen by
	// the scan at the demo clock.
	if n := count(t, db, `SELECT count(*) FROM memory_versions v JOIN memory_files f ON f.id = v.file_id JOIN memory_projects p ON p.id = f.project_id
		WHERE v.observed_at < ? AND p.key <> '-home-mara-src-kompass'`, demo.Now.UTC().Format("2006-01-02T15:04:05.000Z")); n != 0 {
		t.Errorf("%d memory versions of other projects observed before the demo clock", n)
	}
}

// TestSearch: the query of the search screenshot finds hits in several
// sessions, the first one titled and in the demo repository.
func TestSearch(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	hits, err := st.Search(ctx, demo.Query, store.SearchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) < 4 {
		t.Fatalf("%q finds %d hits, want at least 4", demo.Query, len(hits))
	}
	sessions := map[string]bool{}
	for _, h := range hits {
		sessions[h.Event.SessionID] = true
	}
	if len(sessions) < 2 {
		t.Errorf("hits in %d sessions, want at least 2", len(sessions))
	}
	if hits[0].SessionName == "" || strings.HasPrefix(hits[0].SessionName, "claude:") {
		t.Errorf("first hit has no title: %q", hits[0].SessionName)
	}
	if !strings.Contains(hits[0].Repo, "kompass") {
		t.Errorf("first hit repo = %q, want the demo repository", hits[0].Repo)
	}
}

func workdays(t *testing.T, st *store.Store, since, until time.Time) map[string]store.Workday {
	t.Helper()
	days, err := st.Workday(ctx, store.WorkdayFilter{
		Since: since, Until: until, Location: demo.Location, DayStart: 4 * time.Hour,
		HumanOnly: true, Holidays: holiday.New("Baden-Württemberg"),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Workday{}
	for _, d := range days {
		out[d.Label] = d
	}
	return out
}

// TestActivityShape: the invented activity spans the whole range and has
// the features the activity view shows: weekends, days past midnight,
// a worked public holiday, idle holidays and a vacation.
func TestActivityShape(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	days := workdays(t, st, demo.First, demo.Last.AddDate(0, 0, 1))
	var active, weekend, past int
	first, last := "", ""
	for label, d := range days {
		if !d.Active() {
			continue
		}
		active++
		if first == "" || label < first {
			first = label
		}
		if last == "" || label > last {
			last = label
		}
		if store.IsWeekend(d.Day) {
			weekend++
		}
		if strings.Contains(d.LastClock(demo.Location), "(+1)") {
			past++
		}
	}
	if active < 100 {
		t.Errorf("%d active days, want at least 100", active)
	}
	if first > "2026-05-08" || last < "2026-10-26" {
		t.Errorf("activity from %s to %s, want May to late October", first, last)
	}
	if weekend < 8 {
		t.Errorf("%d active weekend days, want at least 8", weekend)
	}
	if past < 5 {
		t.Errorf("%d days past midnight, want at least 5", past)
	}
	for _, label := range []string{"2026-05-14", "2026-05-25"} {
		if d := days[label]; d.Active() || !d.IsHoliday() {
			t.Errorf("%s: active %v, holiday %q; want an idle holiday", label, d.Active(), d.Holiday)
		}
	}
	for d := time.Date(2026, 8, 10, 0, 0, 0, 0, demo.Location); d.Day() <= 21; d = d.AddDate(0, 0, 1) {
		if days[d.Format("2006-01-02")].Active() {
			t.Errorf("%s: active during the vacation", d.Format("2006-01-02"))
		}
	}
	for d := time.Date(2026, 5, 4, 0, 0, 0, 0, demo.Location); d.Day() <= 8; d = d.AddDate(0, 0, 1) {
		if !days[d.Format("2006-01-02")].Active() {
			t.Errorf("%s: no activity in the first week", d.Format("2006-01-02"))
		}
	}
}

// TestShowcaseWeek: the week of the activity screenshots is hand-laid:
// an ordinary day, a day past midnight, a short day, a worked holiday
// (Fronleichnam), a short Friday, a Saturday and an idle Sunday.
func TestShowcaseWeek(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	since := time.Date(2026, 6, 1, 4, 0, 0, 0, demo.Location)
	days := workdays(t, st, since, since.AddDate(0, 0, 7))
	tests := []struct {
		day, first, last, holiday string
	}{
		{"2026-06-01", "08:52", "17:35", ""},
		{"2026-06-02", "09:10", "00:45 (+1)", ""},
		{"2026-06-03", "08:30", "16:05", ""},
		{"2026-06-04", "16:30", "17:40", "Fronleichnam"},
		{"2026-06-05", "09:30", "13:15", ""},
		{"2026-06-06", "10:15", "12:40", ""},
		{"2026-06-07", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.day, func(t *testing.T) {
			d, ok := days[tt.day]
			if !ok {
				t.Fatalf("day %s missing", tt.day)
			}
			if got := d.FirstClock(demo.Location); got != tt.first {
				t.Errorf("first = %q, want %q", got, tt.first)
			}
			if got := d.LastClock(demo.Location); got != tt.last {
				t.Errorf("last = %q, want %q", got, tt.last)
			}
			if d.Holiday != tt.holiday {
				t.Errorf("holiday = %q, want %q", d.Holiday, tt.holiday)
			}
		})
	}
}

// TestProjectsAndAgents: the archive has several projects, main sessions
// and named subagents, so the stats view has something to group by.
func TestProjectsAndAgents(t *testing.T) {
	st, path := fixturedb.Demo(t)
	series, err := st.ActivitySeries(ctx, store.ActivityFilter{
		Location: demo.Location, Period: store.PeriodMonth, Dimension: store.DimProject,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Keys) < 5 {
		t.Errorf("%d projects, want at least 5: %v", len(series.Keys), series.Keys)
	}
	if len(series.Buckets) < 6 {
		t.Errorf("%d months, want at least 6", len(series.Buckets))
	}
	agents, err := st.ActivitySeries(ctx, store.ActivityFilter{
		Location: demo.Location, Period: store.PeriodMonth, Dimension: store.DimAgent,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(agents.Keys, " "); !strings.Contains(got, "subagent") || !strings.Contains(got, "main") {
		t.Errorf("agent keys = %v, want main and subagent", agents.Keys)
	}
	db := rawDB(t, path)
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE parent_id IS NOT NULL"); n < 10 {
		t.Errorf("%d subagent sessions, want at least 10", n)
	}
	// Claude Code names its subagents; Crush does not.
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE harness = 'claude' AND parent_id IS NOT NULL AND (agent_name IS NULL OR agent_name = '')"); n != 0 {
		t.Errorf("%d subagents without a name", n)
	}
	if n := count(t, db, "SELECT count(DISTINCT agent_name) FROM sessions WHERE parent_id IS NOT NULL"); n < 3 {
		t.Errorf("%d agent names, want at least 3", n)
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE git_root IS NULL AND parent_id IS NULL"); n == 0 {
		t.Error("no session outside a repository; the project names show a path then")
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE cwd LIKE '%__worktrees%'"); n == 0 {
		t.Error("no worktree session")
	}
}

// TestAccountsAndContinuations: sessions from September on carry one of
// the two accounts, earlier ones none, and continuation chains exist,
// among them the one into the session of the screenshot.
func TestAccountsAndContinuations(t *testing.T) {
	st, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	since := demo.OwnerSince.UTC().Format(time.RFC3339)
	for _, acc := range []string{demo.AccountTeam, demo.AccountPersonal} {
		if n := count(t, db, "SELECT count(*) FROM sessions WHERE account_id = ? AND parent_id IS NULL", acc); n < 5 {
			t.Errorf("%d sessions on account %s, want at least 5", n, acc)
		}
	}
	// The team account has two organizations: the team and a single subscription.
	for _, org := range []string{demo.OrganizationTeam, demo.OrganizationSolo} {
		if n := count(t, db, "SELECT count(*) FROM sessions WHERE account_id = ? AND organization_id = ? AND parent_id IS NULL", demo.AccountTeam, org); n < 5 {
			t.Errorf("%d sessions on %s / %s, want at least 5", n, demo.AccountTeam, org)
		}
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE account_id IS NOT NULL AND started_at < ?", since); n != 0 {
		t.Errorf("%d sessions with an account before %s", n, since)
	}
	// Crush knows no accounts.
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE harness = 'claude' AND account_id IS NULL AND parent_id IS NULL AND started_at >= ?", since); n != 0 {
		t.Errorf("%d main sessions without an account since %s", n, since)
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE continued_in IS NOT NULL"); n < 5 {
		t.Errorf("%d continued sessions, want at least 5", n)
	}
	// Every link points at an archived session that started later.
	if n := count(t, db, `SELECT count(*) FROM sessions s LEFT JOIN sessions n ON n.id = s.continued_in
		WHERE s.continued_in IS NOT NULL AND (n.id IS NULL OR n.started_at <= s.ended_at)`); n != 0 {
		t.Errorf("%d continuation links into the past or into missing sessions", n)
	}
	shot, err := st.Session(ctx, "claude:7d1e4c20-0001-4000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if shot.ContinuedFrom != "claude:7d1e4c20-0006-4000-8000-000000000006" || shot.ContinuedIn != "" || shot.AccountID != demo.AccountTeam {
		t.Errorf("screenshot session = %+v", shot)
	}
	series, err := st.ActivitySeries(ctx, store.ActivityFilter{Location: demo.Location, Period: store.PeriodMonth, Dimension: store.DimAccount})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(series.Keys, " "); !strings.Contains(got, demo.AccountTeam+"/"+demo.OrganizationTeam) || !strings.Contains(got, demo.AccountTeam+"/"+demo.OrganizationSolo) || !strings.Contains(got, demo.AccountPersonal) || !strings.Contains(got, store.UnknownAccountKey) {
		t.Errorf("account keys = %v", series.Keys)
	}
}

// TestWrite: the transcripts form a Claude Code projects tree with
// subagents below their parent session.
func TestWrite(t *testing.T) {
	projects, err := demo.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var files, subagents int
	err = filepath.WalkDir(projects, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return err
		}
		files++
		if strings.Contains(p, "/subagents/agent-") {
			subagents++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 200 || subagents < 10 {
		t.Errorf("%d transcripts, %d subagents; want at least 200 and 10", files, subagents)
	}
}

// TestAttachments: the archive holds an invented image and an invented
// document, both attached to the events of one session, with data the
// viewer can show.
func TestAttachments(t *testing.T) {
	st, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	for media, want := range map[string]int{"image/png": 1, "application/pdf": 1} {
		if n := count(t, db, "SELECT count(*) FROM blobs b JOIN event_blobs eb ON eb.sha256 = b.sha256 WHERE b.media_type = ?", media); n != want {
			t.Errorf("%s blobs linked to events = %d, want %d", media, n, want)
		}
	}
	if n := count(t, db, "SELECT count(DISTINCT e.session_id) FROM event_blobs eb JOIN events e ON e.id = eb.event_id"); n != 1 {
		t.Errorf("attachments in %d sessions, want 1", n)
	}

	var ids []string
	rows, err := db.Query("SELECT DISTINCT event_id FROM event_blobs ORDER BY event_id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	atts, err := st.EventsAttachments(context.Background(), ids)
	if err != nil || len(atts) == 0 {
		t.Fatalf("EventsAttachments = %v, %v", atts, err)
	}
	for _, as := range atts {
		for _, a := range as {
			info, data, err := st.Blob(context.Background(), a.SHA256)
			if err != nil || int64(len(data)) != info.Bytes || len(data) == 0 {
				t.Errorf("Blob(%s) = %+v, %d bytes, %v", a.SHA256, info, len(data), err)
			}
		}
	}
}

// TestCrushFileHistory: every file version of the Crush sessions is one
// meta record file-history with its content as one blob, and the file
// search finds it (#455); records, blobs and versions add up.
func TestCrushFileHistory(t *testing.T) {
	st, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	versions := 0
	for _, s := range demo.CrushFileVersions() {
		versions += s
	}
	if n := count(t, db, "SELECT count(*) FROM session_meta WHERE type = 'file-history' AND session_id LIKE 'crush:%'"); n != versions || n == 0 {
		t.Errorf("%d file-history records, the Crush demo has %d versions", n, versions)
	}
	if n := count(t, db, `SELECT count(*) FROM session_meta m JOIN meta_blobs mb ON mb.meta_id = m.id
		WHERE m.type = 'file-history' AND m.session_id LIKE 'crush:%'`); n != versions {
		t.Errorf("%d blob references, want one per version (%d)", n, versions)
	}
	groups, err := st.SearchTyped(ctx, store.TypedQuery{Text: demo.CrushFileQuery, Types: []store.HitType{store.TypeFile}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range groups[0].Hits {
		found = found || strings.HasPrefix(h.File.SessionID, "crush:") && strings.HasSuffix(h.File.Path, "sensor/rain.go")
	}
	if !found {
		t.Errorf("search %q --type file finds no Crush version: %+v", demo.CrushFileQuery, groups[0].Hits)
	}
}

// TestCoworkInDemo: the demo holds the three local Cowork sessions and a
// subagent, in the connected project folders (never a VM path), with the
// titles Claude Desktop shows, and the memory of one of them under the
// harness cowork; the session that ran in the cloud left nothing (#499).
func TestCoworkInDemo(t *testing.T) {
	_, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	for _, tc := range []struct {
		q    string
		args []any
		want int
	}{
		{"SELECT count(*) FROM sessions WHERE harness = 'cowork' AND parent_id IS NULL", nil, 3},
		{"SELECT count(*) FROM sessions WHERE harness = 'cowork' AND parent_id IS NOT NULL", nil, 1},
		{"SELECT count(*) FROM sessions WHERE harness = 'cowork' AND cwd NOT IN (?, ?)", []any{demo.Home + "/src/fahrtenbuch", demo.Home + "/notizen"}, 0},
		{"SELECT count(*) FROM sessions WHERE harness = 'cowork' AND name LIKE 'Tankbelege%'", nil, 1},
		{"SELECT count(*) FROM sources WHERE harness = 'cowork'", nil, 4},
		{"SELECT count(*) FROM memory_projects WHERE harness = 'cowork' AND root = ? AND cwd = ?", []any{demo.CoworkDir, demo.Home + "/src/fahrtenbuch"}, 1},
		{"SELECT count(*) FROM sessions WHERE native_id = 'e8b2d4f7-1c9a-4e6b-a3d5-9f7c2e1b4a04'", nil, 0},
	} {
		if n := count(t, db, tc.q, tc.args...); n != tc.want {
			t.Errorf("%s = %d, want %d", tc.q, n, tc.want)
		}
	}
}

// TestClaudeAIInDemo: the demo holds the three chats of the claude.ai
// export: one in the folder of fahrtenbuch (mapping file), one under the
// path of the claude.ai project Reiseplanung, one without project; with
// the attachment as a meta record, no event of the thinking block (#502).
func TestClaudeAIInDemo(t *testing.T) {
	_, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	for _, tc := range []struct {
		q    string
		args []any
		want int
	}{
		{"SELECT count(*) FROM sessions WHERE harness = 'claude-ai'", nil, 3},
		{"SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND cwd = ?", []any{demo.Home + "/src/fahrtenbuch"}, 1},
		{"SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND cwd = ?", []any{"/claude.ai/" + demo.ClaudeAIProject}, 1},
		{"SELECT count(*) FROM sessions WHERE harness = 'claude-ai' AND cwd = '/claude.ai'", nil, 1},
		{"SELECT count(*) FROM sources WHERE harness = 'claude-ai' AND path = ?", []any{demo.ClaudeAIExport}, 1},
		{"SELECT count(*) FROM session_meta WHERE session_id LIKE 'claude-ai:%' AND type = 'attachment'", nil, 1},
		{"SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%'", nil, 10},
		{"SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%' AND kind = 'tool_use'", nil, 1},
	} {
		if n := count(t, db, tc.q, tc.args...); n != tc.want {
			t.Errorf("%s = %d, want %d", tc.q, n, tc.want)
		}
	}
}

// TestTenantsInDemo: the demo archive is assigned with demo.TenantsTOML:
// kompass to acme, wetterwarte to globex, the personal projects to
// privat; one claude.ai chat matches two tenants (ambiguous), one none
// (no_match); hooli is configured but has no sessions (#524).
func TestTenantsInDemo(t *testing.T) {
	_, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	for _, c := range []struct {
		q    string
		want int
	}{
		{"SELECT count(*) FROM sessions WHERE tenant IS NULL AND tenant_review IS NULL", 0},
		{"SELECT count(*) FROM sessions WHERE tenant = 'acme' AND (cwd NOT LIKE '/home/mara/src/kompass%')", 0},
		{"SELECT count(*) FROM sessions WHERE tenant = 'globex' AND cwd <> '/home/mara/src/wetterwarte'", 0},
		{"SELECT count(*) FROM sessions WHERE tenant = 'hooli'", 0},
		{"SELECT count(*) FROM sessions WHERE tenant_review = 'ambiguous' AND cwd = '/claude.ai/Reiseplanung' AND tenant_candidates = '[\"hooli\",\"privat\"]'", 1},
		{"SELECT count(*) FROM sessions WHERE tenant_review = 'no_match' AND cwd = '/claude.ai'", 1},
		{"SELECT count(*) FROM sessions WHERE tenant_review IS NOT NULL", 2},
		{"SELECT count(*) FROM tenant_exits", 0},
	} {
		if n := count(t, db, c.q); n != c.want {
			t.Errorf("%s = %d, want %d", c.q, n, c.want)
		}
	}
	for _, name := range []string{"acme", "globex", "privat"} {
		if n := count(t, db, "SELECT count(*) FROM sessions WHERE tenant = ? AND tenant_source = 'rule'", name); n == 0 {
			t.Errorf("no session of %s by rule", name)
		}
	}
}
