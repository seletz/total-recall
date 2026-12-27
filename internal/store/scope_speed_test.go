package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// lockArchive writes a synthetic archive with the given number of sessions
// and of events per session, straight in SQL so that hundreds of thousands
// of events take seconds. Six of ten sessions belong to tenant acme (the
// projects kompass and fahrtenbuch), three to globex (wetterwarte), one to
// hooli (mara); every tenth is a subagent of the session before. Every
// event has a raw line of rawBytes, every 50th an attachment.
func lockArchive(tb testing.TB, path string, sessions, perSession, rawBytes int) {
	tb.Helper()
	st, err := Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	const n = `WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM n WHERE i + 1 < ?) `
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{n + `INSERT INTO sources (path, harness, ingested_at) SELECT printf('/p/%05d.jsonl', i), 'claude', '2026-10-01T08:00:00.000Z' FROM n`, []any{sessions}},
		{n + `, s AS (SELECT i, CASE WHEN i % 10 < 3 THEN 'kompass' WHEN i % 10 < 6 THEN 'fahrtenbuch' WHEN i % 10 < 9 THEN 'wetterwarte' ELSE 'mara' END AS project FROM n)
			INSERT INTO sessions (id, harness, native_id, name, cwd, git_root, started_at, ended_at, parent_id, tenant, tenant_source)
			SELECT printf('claude:%05d', i), 'claude', printf('%05d', i), printf('session %d', i), '/w/' || project, '/w/' || project,
				strftime('%Y-%m-%dT%H:%M:%fZ', '2026-01-01', '+' || i || ' hours'), strftime('%Y-%m-%dT%H:%M:%fZ', '2026-01-01', '+' || i || ' hours', '+30 minutes'),
				CASE WHEN i % 10 = 1 THEN printf('claude:%05d', i - 1) END,
				CASE project WHEN 'wetterwarte' THEN 'globex' WHEN 'mara' THEN 'hooli' ELSE 'acme' END, 'rule' FROM s`, []any{sessions}},
		{`INSERT INTO dirs (cwd, git_root) SELECT DISTINCT cwd, git_root FROM sessions`, nil},
		{n + `INSERT INTO events (id, session_id, ts, ts_local, kind, role, actor, text, tool_name, source_id, raw)
			SELECT printf('e%08d', i), printf('claude:%05d', i / ?2), strftime('%Y-%m-%dT%H:%M:%fZ', '2026-01-01', '+' || (i / ?2) || ' hours', '+' || (i % ?2) || ' seconds'), '2026-01-01',
				CASE i % 4 WHEN 2 THEN 'tool_use' WHEN 3 THEN 'tool_result' ELSE 'message' END,
				CASE i % 4 WHEN 0 THEN 'user' ELSE 'assistant' END,
				CASE i % 4 WHEN 0 THEN 'human' WHEN 3 THEN 'tool' ELSE 'agent' END,
				'nadel' || (i % 5000) || ' haeufig' || (i % 50) || ' text of the event',
				CASE WHEN i % 4 >= 2 THEN 'Bash' END, i / ?2 + 1, randomblob(?3) FROM n`, []any{sessions * perSession, perSession, rawBytes}},
		{`INSERT INTO blobs (sha256, media_type, bytes, data) SELECT printf('b%08d', seq), 'image/png', 3, x'010203' FROM events WHERE seq % 50 = 0`, nil},
		{`INSERT INTO event_blobs (event_id, position, sha256) SELECT id, 0, printf('b%08d', seq) FROM events WHERE seq % 50 = 0`, nil},
		// One backup copy of an edited file per session.
		{n + `INSERT INTO session_meta (id, session_id, ts, type, source_id, raw) SELECT printf('m%05d', i), printf('claude:%05d', i), '2026-01-01T00:00:00.000Z', 'file-history', i + 1, '{}' FROM n`, []any{sessions}},
		{n + `INSERT INTO blobs (sha256, media_type, bytes, data) SELECT printf('f%05d', i), 'text/plain', 11, CAST('nadel copy ' || i AS BLOB) FROM n`, []any{sessions}},
		{n + `INSERT INTO meta_blobs (meta_id, position, sha256) SELECT printf('m%05d', i), 0, printf('f%05d', i) FROM n`, []any{sessions}},
	} {
		if _, err := st.db().Exec(q.sql, q.args...); err != nil {
			tb.Fatalf("%v\n%s", err, q.sql)
		}
	}
}

// lockScopes are the stores a benchmark compares: the whole archive and
// the ones locked to a tenant and to a project.
func lockScopes(tb testing.TB, path string) map[string]*Store {
	tb.Helper()
	all, err := OpenReadOnly(path)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = all.Close() })
	out := map[string]*Store{"unlocked": all}
	for name, l := range map[string]struct {
		keys   []string
		tenant string
	}{"tenant": {nil, "acme"}, "project": {[]string{"/w/kompass"}, ""}} {
		ids, err := all.ScopeSessions(ctx, l.keys, l.tenant)
		if err != nil || len(ids) == 0 {
			tb.Fatalf("%s: %d sessions, %v", name, len(ids), err)
		}
		sc, err := OpenScoped(path, ReadScope{Sessions: ids})
		if err != nil {
			tb.Fatal(err)
		}
		tb.Cleanup(func() { _ = sc.Close() })
		out[name] = sc
	}
	return out
}

// lockReads are the reads behind the tools search and handoff.
var lockReads = []struct {
	name string
	run  func(*Store) error
}{
	{"search", func(s *Store) error {
		_, err := s.SearchTyped(ctx, TypedQuery{Text: "nadel7", SessionFilter: SessionFilter{Limit: 20}})
		return err
	}},
	{"search common word", func(s *Store) error {
		_, err := s.SearchTyped(ctx, TypedQuery{Text: "haeufig7", SessionFilter: SessionFilter{Limit: 20}})
		return err
	}},
	{"search by session", func(s *Store) error {
		_, err := s.SearchBySession(ctx, "nadel7", SearchFilter{SessionFilter: SessionFilter{Limit: 20}}, OrderFirstHit)
		return err
	}},
	{"search images", func(s *Store) error {
		_, err := s.SearchTyped(ctx, TypedQuery{Types: []HitType{TypeImage}, SessionFilter: SessionFilter{Limit: 20}})
		return err
	}},
	{"search files", func(s *Store) error {
		_, err := s.SearchTyped(ctx, TypedQuery{Text: "nadel", Types: []HitType{TypeFile}, SessionFilter: SessionFilter{Limit: 20}, SessionID: "claude:00010"})
		return err
	}},
	{"events of a session", func(s *Store) error { _, err := s.Events(ctx, "claude:00010", true); return err }},
	{"sessions of a project", func(s *Store) error {
		_, err := s.Sessions(ctx, SessionFilter{Projects: []string{"/w/kompass"}, HideEmpty: true})
		return err
	}},
	{"blob", func(s *Store) error { _, _, err := s.Blob(ctx, "b00000050"); return err }},
}

// BenchmarkLocked compares the reads of search and handoff on a locked and
// an unlocked store (#629). TOTAL_RECALL_BENCH_SESSIONS scales the archive
// (200 events per session), TOTAL_RECALL_BENCH_DB keeps it in that file.
func BenchmarkLocked(b *testing.B) {
	sessions := 200
	if v := os.Getenv("TOTAL_RECALL_BENCH_SESSIONS"); v != "" {
		var err error
		if sessions, err = strconv.Atoi(v); err != nil {
			b.Fatal(err)
		}
	}
	path := os.Getenv("TOTAL_RECALL_BENCH_DB")
	if path == "" {
		path = filepath.Join(b.TempDir(), "bench.db")
	}
	if _, err := os.Stat(path); err != nil {
		lockArchive(b, path, sessions, 200, 3000)
	}
	stores := lockScopes(b, path)
	for _, r := range lockReads {
		for _, name := range []string{"unlocked", "tenant", "project"} {
			b.Run(r.name+"/"+name, func(b *testing.B) {
				for b.Loop() {
					if err := r.run(stores[name]); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// recorder is a connector whose connections note every query.
type recorder struct {
	driver  driver.Driver
	dsn     string
	queries *[]recorded
}

type recorded struct {
	sql  string
	args []any
}

func (r recorder) Driver() driver.Driver { return r.driver }

func (r recorder) Connect(context.Context) (driver.Conn, error) {
	c, err := r.driver.Open(r.dsn)
	return recordingConn{c, r.queries}, err
}

type recordingConn struct {
	driver.Conn
	queries *[]recorded
}

func (c recordingConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	r := recorded{sql: q}
	for _, a := range args {
		r.args = append(r.args, a.Value)
	}
	*c.queries = append(*c.queries, r)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

// scopeList matches the lookup of the sessions of the scope that feeds an
// index search: every row of the scope is read.
var scopeList = regexp.MustCompile(`^SEARCH main\.(events|session_meta) USING .*\(session_id=\?\)`)

// TestLockedPlans: no query behind search and handoff collects the events
// or the meta records of the whole scope to check a row against them. Such
// a subquery costs a scan of the scope, in a LEFT JOIN one per row (#629).
// The SQL is recorded on an unlocked store and explained on a locked one.
func TestLockedPlans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	lockArchive(t, path, 20, 100, 10)
	stores := lockScopes(t, path)
	var queries []recorded
	rec := newStore(nil)
	db := sql.OpenDB(recorder{stores["unlocked"].db().Driver(), dsn(path, "mode=ro"), &queries})
	defer func() { _ = db.Close() }()
	rec.dbp.Store(db)
	rec.path, rec.readOnly, rec.version = path, true, len(migrations)

	for _, r := range lockReads {
		queries = nil
		if err := r.run(rec); err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		if len(queries) == 0 {
			t.Errorf("%s: no query recorded", r.name)
		}
		for _, q := range queries {
			if plan := queryPlan(t, stores["tenant"], q); plan.collectsScope {
				t.Errorf("%s: a subquery reads the whole scope\n%s\n%s", r.name, q.sql, plan.text)
			}
		}
	}
}

type plan struct {
	text          string
	collectsScope bool
}

func queryPlan(t *testing.T, s *Store, q recorded) plan {
	t.Helper()
	rows, err := s.db().Query("EXPLAIN QUERY PLAN "+q.sql, q.args...)
	if err != nil {
		t.Fatalf("%v\n%s", err, q.sql)
	}
	defer func() { _ = rows.Close() }()
	var out plan
	inList := map[int]bool{} // node: is below an uncorrelated subquery
	for rows.Next() {
		var id, parent, x int
		var detail string
		if err := rows.Scan(&id, &parent, &x, &detail); err != nil {
			t.Fatal(err)
		}
		inList[id] = inList[parent] || strings.HasPrefix(detail, "LIST SUBQUERY")
		out.collectsScope = out.collectsScope || inList[id] && scopeList.MatchString(detail)
		out.text += fmt.Sprintf("%5d %5d %s\n", id, parent, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestLockedBlobRows: the rules on the blobs, written for speed, let
// through exactly the rows of the events and records of the scope, also of
// a blob that sessions inside and outside share.
func TestLockedBlobRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	lockArchive(t, path, 20, 100, 10)
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Session 0 is kompass (acme), session 6 wetterwarte (globex).
	for _, q := range []string{
		`INSERT INTO blobs (sha256, media_type, bytes, data) VALUES ('shared', 'image/png', 1, x'01'), ('orphan', 'image/png', 1, x'01')`,
		`INSERT INTO event_blobs (event_id, position, sha256) VALUES ('e00000000', 7, 'shared'), ('e00000600', 7, 'shared')`,
	} {
		if _, err := st.db().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.Close()
	const (
		events = "SELECT id FROM main.events WHERE session_id IN (SELECT id FROM temp.scope_sessions)"
		metas  = "SELECT id FROM main.session_meta WHERE session_id IN (SELECT id FROM temp.scope_sessions)"
	)
	for name, s := range lockScopes(t, path) {
		if name == "unlocked" {
			continue
		}
		for table, want := range map[string]string{
			"event_blobs": "SELECT * FROM main.event_blobs WHERE event_id IN (" + events + ")",
			"meta_blobs":  "SELECT * FROM main.meta_blobs WHERE meta_id IN (" + metas + ")",
			"blobs": "SELECT * FROM main.blobs WHERE sha256 IN (SELECT sha256 FROM main.event_blobs WHERE event_id IN (" + events +
				") UNION SELECT sha256 FROM main.meta_blobs WHERE meta_id IN (" + metas + "))",
		} {
			got := "SELECT * FROM " + table
			n, all := countRows(t, s, "SELECT count(*) FROM ("+got+")"), countRows(t, s, "SELECT count(*) FROM main."+table)
			if n == 0 || n >= all {
				t.Errorf("%s: %s has %d of %d rows", name, table, n, all)
			}
			for _, diff := range []string{got + " EXCEPT " + want, want + " EXCEPT " + got} {
				if n := countRows(t, s, "SELECT count(*) FROM ("+diff+")"); n != 0 {
					t.Errorf("%s: %s: %d rows differ\n%s", name, table, n, diff)
				}
			}
		}
	}
}
