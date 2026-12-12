package store

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// tenantSessions writes sessions in four directories: acme, globex, a
// shared one where two tenants match, and one nothing matches; a subagent
// of the acme session without its own account, and a session a central
// archive received from host-b.
func tenantSessions(t *testing.T, s *Store) {
	t.Helper()
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	ss := []model.Session{
		{ID: "claude:a", Harness: "claude", Cwd: "/w/acme/portal", AccountID: "acc-1", StartedAt: at},
		{ID: "claude:a-sub", Harness: "claude", ParentID: "claude:a", Cwd: "/w/acme/portal", StartedAt: at},
		{ID: "claude:g", Harness: "claude", Cwd: "/w/globex/lager", GitRoot: "/w/globex/lager", StartedAt: at},
		{ID: "claude:s", Harness: "claude", Cwd: "/w/shared/x", StartedAt: at},
		{ID: "claude:n", Harness: "claude", Cwd: "/w/kompass", StartedAt: at},
	}
	if err := s.WriteBatch(ctx, SourceState{}, ss, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db().ExecContext(ctx, `INSERT INTO sessions (id, harness, host, cwd) VALUES ('claude:h', 'claude', 'host-b', '/w/acme/x')`); err != nil {
		t.Fatal(err)
	}
}

// assignTest resolves like a config with [[tenant]] acme = /w/acme/*,
// globex = /w/globex/*, both on /w/shared/*, and [[account]] acc-1 →
// privat (package tenant, which store cannot import, does this for real).
func assignTest(t *testing.T) func(TenantInput) TenantAssignment {
	t.Helper()
	return func(in TenantInput) TenantAssignment {
		key := in.GitRoot
		if key == "" {
			key = in.Cwd
		}
		switch {
		case strings.HasPrefix(key, "/w/acme/"):
			return TenantAssignment{Tenant: "acme", Source: "rule"}
		case strings.HasPrefix(key, "/w/globex/"):
			return TenantAssignment{Tenant: "globex", Source: "rule"}
		case strings.HasPrefix(key, "/w/shared/"):
			return TenantAssignment{Reason: "ambiguous", Candidates: []string{"acme", "globex"}}
		case in.AccountID == "acc-1":
			return TenantAssignment{Tenant: "privat", Source: "account"}
		}
		return TenantAssignment{Reason: "no_match"}
	}
}

type tenantRow struct {
	id, tenant, source, review, candidates string
}

func tenantRows(t *testing.T, s *Store) []tenantRow {
	t.Helper()
	_, rows, err := s.Query(ctx, `SELECT id, COALESCE(tenant, ''), COALESCE(tenant_source, ''), COALESCE(tenant_review, ''), COALESCE(tenant_candidates, '')
		FROM sessions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var out []tenantRow
	for _, r := range rows {
		out = append(out, tenantRow{r[0].(string), r[1].(string), r[2].(string), r[3].(string), r[4].(string)})
	}
	return out
}

func exits(t *testing.T, s *Store) []string {
	t.Helper()
	_, rows, err := s.Query(ctx, `SELECT COALESCE(tenant, '(review)') || ' ' || session_id || ' ' || reason FROM tenant_exits ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, r[0].(string))
	}
	return out
}

func TestAssignTenants(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	tenantSessions(t, s)
	st, err := s.AssignTenants(ctx, TenantScope{}, assignTest(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []tenantRow{
		{"claude:a", "acme", "rule", "", ""},
		// The subagent has no account of its own: the parent's counts.
		{"claude:a-sub", "acme", "rule", "", ""},
		{"claude:g", "globex", "rule", "", ""},
		// A central archive takes the tenant from the host; it never
		// assigns one to a received session.
		{"claude:h", "", "", "", ""},
		{"claude:n", "", "", "no_match", ""},
		{"claude:s", "", "", "ambiguous", `["acme","globex"]`},
	}
	if got := tenantRows(t, s); !slices.Equal(got, want) {
		t.Errorf("rows =\n%v\nwant\n%v", got, want)
	}
	if st.Checked != 5 || st.Changed != 5 {
		t.Errorf("stats = %+v, want 5 checked, 5 changed", st)
	}
	// Repeatable: the same config changes nothing and moves no revision.
	before, _ := s.Revision(ctx)
	if st, err := s.AssignTenants(ctx, TenantScope{All: true}, assignTest(t)); err != nil || st.Changed != 0 || st.Checked != 5 {
		t.Errorf("again = %+v, %v", st, err)
	}
	if after, _ := s.Revision(ctx); after.Revision != before.Revision {
		t.Errorf("revision %d -> %d on a repeated assignment", before.Revision, after.Revision)
	}
	// The first assignment leaves no exit: the sessions belonged nowhere.
	if got := exits(t, s); len(got) != 0 {
		t.Errorf("exits = %v", got)
	}
}

// TestAssignTenantsAccount: without a matching rule the account's tenant
// counts; the subagent takes the parent's account.
func TestAssignTenantsAccount(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	if err := s.WriteBatch(ctx, SourceState{}, []model.Session{
		{ID: "claude:p", Harness: "claude", Cwd: "/w/kompass", AccountID: "acc-1", StartedAt: at},
		{ID: "claude:p-sub", Harness: "claude", ParentID: "claude:p", Cwd: "/w/kompass", StartedAt: at},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignTenants(ctx, TenantScope{}, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	want := []tenantRow{{"claude:p", "privat", "account", "", ""}, {"claude:p-sub", "privat", "account", "", ""}}
	if got := tenantRows(t, s); !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func TestTenantManualAndExits(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	tenantSessions(t, s)
	assign := assignTest(t)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assign); err != nil {
		t.Fatal(err)
	}
	// Manual: from the review list to hooli, and acme's session to privat.
	for _, a := range [][2]string{{"claude:s", "hooli"}, {"claude:a", "privat"}} {
		id, name := a[0], a[1]
		before, _ := s.Revision(ctx)
		if err := s.SetTenant(ctx, id, name); err != nil {
			t.Fatal(err)
		}
		after, _ := s.Revision(ctx)
		if after.Revision <= before.Revision {
			t.Errorf("SetTenant %s: revision %d -> %d", id, before.Revision, after.Revision)
		}
		if n := countRows(t, s, "SELECT count(*) FROM sessions WHERE id = '"+id+"' AND changed_rev > "+strconv.FormatInt(before.Revision, 10)); n != 1 {
			t.Errorf("%s not stamped above %d", id, before.Revision)
		}
	}
	if err := s.SetTenant(ctx, "claude:none", "acme"); err != ErrNotFound {
		t.Errorf("SetTenant of an unknown session = %v", err)
	}
	// The column refuses an invalid name, whoever writes it.
	for _, bad := range []string{"ac me", "", "a/b"} {
		if err := s.SetTenant(ctx, "claude:n", bad); err == nil {
			t.Errorf("SetTenant(%q) = nil", bad)
		}
	}
	// A recomputation never overrides manual.
	if st, err := s.AssignTenants(ctx, TenantScope{All: true}, assign); err != nil || st.Changed != 0 || st.Manual != 2 {
		t.Errorf("recompute = %+v, %v", st, err)
	}
	rows := tenantRows(t, s)
	if rows[0] != (tenantRow{"claude:a", "privat", "manual", "", ""}) || rows[5] != (tenantRow{"claude:s", "hooli", "manual", "", ""}) {
		t.Errorf("rows after manual = %v", rows)
	}
	// Unset: back to what the rules say.
	if err := s.UnsetTenant(ctx, "claude:a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignTenants(ctx, TenantScope{}, assign); err != nil {
		t.Fatal(err)
	}
	if got := tenantRows(t, s)[0]; got != (tenantRow{"claude:a", "acme", "rule", "", ""}) {
		t.Errorf("after unset = %v", got)
	}
	// Every exit, in order: s left the review list, a left acme for
	// privat, then privat when unset (it belonged nowhere until the
	// assignment put it back into acme).
	want := []string{"(review) claude:s tenant_changed", "acme claude:a tenant_changed", "privat claude:a tenant_changed"}
	if got := exits(t, s); !slices.Equal(got, want) {
		t.Errorf("exits = %v, want %v", got, want)
	}
	// A change of the review reason is no exit; a deletion is.
	if _, err := s.db().ExecContext(ctx, "UPDATE sessions SET tenant_review = 'ambiguous' WHERE id = 'claude:n'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db().ExecContext(ctx, "DELETE FROM sessions WHERE id = 'claude:g'"); err != nil {
		t.Fatal(err)
	}
	want = append(want, "globex claude:g deleted")
	if got := exits(t, s); !slices.Equal(got, want) {
		t.Errorf("exits = %v, want %v", got, want)
	}
	// Each exit has its own revision, above the session's earlier stamps.
	if n := countRows(t, s, "SELECT count(DISTINCT rev) FROM tenant_exits"); n != 4 {
		t.Errorf("distinct exit revisions = %d", n)
	}
}

// TestAssignTenantsSince: the scope of an ingest is the sessions not yet
// assigned and those changed since the revision before it.
func TestAssignTenantsSince(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	tenantSessions(t, s)
	assign := assignTest(t)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assign); err != nil {
		t.Fatal(err)
	}
	rev, _ := s.Revision(ctx)
	// The globex session moves to the acme directory (a new git root).
	if _, err := s.db().ExecContext(ctx, "UPDATE sessions SET git_root = '/w/acme/lager' WHERE id = 'claude:g'"); err != nil {
		t.Fatal(err)
	}
	st, err := s.AssignTenants(ctx, TenantScope{Since: rev.Revision}, assign)
	if err != nil || st.Checked != 1 || st.Changed != 1 {
		t.Errorf("since %d = %+v, %v", rev.Revision, st, err)
	}
	if got := tenantRows(t, s)[2]; got.tenant != "acme" {
		t.Errorf("moved session = %+v", got)
	}
}

// TestTenantPool: a central archive takes the tenant of a session from
// the host that assigned it (its own assignment leaves received sessions
// alone); a change of tenant on the host reaches it with an exit.
func TestTenantPool(t *testing.T) {
	t.Parallel()
	host, _ := openTestStore(t)
	tenantSessions(t, host)
	if _, err := host.AssignTenants(ctx, TenantScope{}, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	central, _ := openTestStore(t)
	st, _ := deliver(t, host, central, "host-a", SyncState{}, 0)
	q := `SELECT id || ' ' || COALESCE(tenant, '-') || ' ' || COALESCE(tenant_source, '-') || ' ' || COALESCE(tenant_review, '-') || ' ' || COALESCE(tenant_candidates, '-')
		FROM sessions WHERE host = '%s' ORDER BY id`
	rowsOf := func(s *Store, host string) []string {
		_, rows, err := s.Query(ctx, fmt.Sprintf(q, host))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r[0].(string))
		}
		return out
	}
	// claude:h, which host-b delivered to the host's archive, has no
	// tenant anywhere.
	hostRows := rowsOf(host, "")
	got := slices.DeleteFunc(rowsOf(central, "host-a"), func(r string) bool { return strings.HasPrefix(r, "claude:h ") })
	if !slices.Equal(got, hostRows) {
		t.Errorf("central =\n%v\nhost =\n%v", got, hostRows)
	}
	// The central archive's own assignment does not touch them.
	if st, err := central.AssignTenants(ctx, TenantScope{All: true}, func(TenantInput) TenantAssignment {
		return TenantAssignment{Tenant: "hooli", Source: "rule"}
	}); err != nil || st.Checked != 0 {
		t.Errorf("central assignment = %+v, %v", st, err)
	}
	if err := host.SetTenant(ctx, "claude:a", "privat"); err != nil {
		t.Fatal(err)
	}
	deliver(t, host, central, "host-a", st, 0)
	if got := exits(t, central); !slices.Equal(got, []string{"acme claude:a tenant_changed"}) {
		t.Errorf("central exits = %v", got)
	}
	if n := countRows(t, central, "SELECT count(*) FROM sessions WHERE id = 'claude:a' AND tenant = 'privat' AND tenant_source = 'manual'"); n != 1 {
		t.Error("central lacks the manual tenant of claude:a")
	}
}

// TestTenantCounts: sessions per tenant by name, the review list, and the
// sessions not assigned yet (neither), on a read-only store as serve
// opens it.
func TestTenantCounts(t *testing.T) {
	t.Parallel()
	s, path := openTestStore(t)
	tenantSessions(t, s)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ro.Close() }()
	got, err := ro.TenantCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// acme: a and its subagent; globex: g; review: s (ambiguous), n
	// (no_match); unassigned: h, received from host-b.
	want := TenantCounts{Tenants: []TenantCount{{"acme", 2}, {"globex", 1}}, Review: 2, Unassigned: 1}
	if !slices.Equal(got.Tenants, want.Tenants) || got.Review != want.Review || got.Unassigned != want.Unassigned {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
	empty, _ := openTestStore(t)
	if got, err := empty.TenantCounts(ctx); err != nil || got.Tenants == nil || len(got.Tenants) != 0 || got.Review != 0 {
		t.Errorf("empty archive = %+v, %v (Tenants must be an empty list, not nil)", got, err)
	}
}
