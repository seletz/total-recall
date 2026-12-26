package store

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// familySessions writes an acme session with a subagent in a globex
// directory and a sub-subagent in a shared one, a review-list session
// (nothing matches) with a subagent in an acme directory, and an orphan
// whose parent the archive does not hold.
func familySessions(t *testing.T, s *Store) {
	t.Helper()
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	ss := []model.Session{
		{ID: "vibe:a", Harness: "vibe", Cwd: "/w/acme/portal", StartedAt: at},
		{ID: "vibe:a-sub", Harness: "vibe", ParentID: "vibe:a", Cwd: "/w/globex/lager", StartedAt: at},
		{ID: "vibe:a-subsub", Harness: "vibe", ParentID: "vibe:a-sub", Cwd: "/w/shared/x", StartedAt: at},
		{ID: "vibe:n", Harness: "vibe", Cwd: "/w/kompass", StartedAt: at},
		{ID: "vibe:n-sub", Harness: "vibe", ParentID: "vibe:n", Cwd: "/w/acme/portal", StartedAt: at},
		{ID: "vibe:o", Harness: "vibe", ParentID: "vibe:gone", Cwd: "/w/globex/lager", StartedAt: at},
	}
	if err := s.WriteBatch(ctx, SourceState{}, ss, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAssignTenantsInherit(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	familySessions(t, s)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	want := []tenantRow{
		{"vibe:a", "acme", "rule", "", ""},
		{"vibe:a-sub", "acme", "rule", "", ""},
		{"vibe:a-subsub", "acme", "rule", "", ""},
		{"vibe:n", "", "", "no_match", ""},
		// The parent is on the review list: so is the subagent.
		{"vibe:n-sub", "", "", "no_match", ""},
		// Without its parent a subagent is resolved on its own.
		{"vibe:o", "globex", "rule", "", ""},
	}
	if got := tenantRows(t, s); !slices.Equal(got, want) {
		t.Errorf("rows =\n%v\nwant\n%v", got, want)
	}
	before, _ := s.Revision(ctx)
	if st, err := s.AssignTenants(ctx, TenantScope{All: true}, assignTest(t)); err != nil || st.Changed != 0 {
		t.Errorf("again = %+v, %v", st, err)
	}
	if after, _ := s.Revision(ctx); after.Revision != before.Revision {
		t.Errorf("revision %d -> %d on a repeated assignment", before.Revision, after.Revision)
	}
}

// TestAssignTenantsInheritSince: an ingest that changes only the parent
// reaches its subagents, and one that brings the parent later does too.
func TestAssignTenantsInheritSince(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	familySessions(t, s)
	assign := assignTest(t)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assign); err != nil {
		t.Fatal(err)
	}
	rev, _ := s.Revision(ctx)
	if _, err := s.db().ExecContext(ctx, "UPDATE sessions SET git_root = '/w/globex/x' WHERE id = 'vibe:a'"); err != nil {
		t.Fatal(err)
	}
	if st, err := s.AssignTenants(ctx, TenantScope{Since: rev.Revision}, assign); err != nil || st.Changed != 3 {
		t.Errorf("parent changed: %+v, %v", st, err)
	}
	for _, r := range tenantRows(t, s)[:3] {
		if r.tenant != "globex" {
			t.Errorf("%s = %s", r.id, r.tenant)
		}
	}
	rev, _ = s.Revision(ctx)
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	if err := s.WriteBatch(ctx, SourceState{}, []model.Session{{ID: "vibe:gone", Harness: "vibe", Cwd: "/w/acme/late", StartedAt: at}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignTenants(ctx, TenantScope{Since: rev.Revision}, assign); err != nil {
		t.Fatal(err)
	}
	if got := tenantRows(t, s)[6]; got.id != "vibe:o" || got.tenant != "acme" {
		t.Errorf("orphan after its parent came: %+v", got)
	}
}

// TestSetTenantInherit: a manual assignment of the parent reaches its
// subagents at once, a manual one of a subagent stays, and unset gives
// both back.
func TestSetTenantInherit(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	familySessions(t, s)
	assign := assignTest(t)
	if _, err := s.AssignTenants(ctx, TenantScope{}, assign); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Revision(ctx)
	if err := s.SetTenant(ctx, "vibe:a", "hooli"); err != nil {
		t.Fatal(err)
	}
	// Each follows with a new assign_rev: its days are read again (#561).
	if n := countRows(t, s, "SELECT count(*) FROM sessions WHERE id LIKE 'vibe:a%' AND assign_rev > "+strconv.FormatInt(before.Revision, 10)); n != 3 {
		t.Errorf("%d sessions with a new assign_rev, want 3", n)
	}
	want := []tenantRow{{"vibe:a", "hooli", "manual", "", ""}, {"vibe:a-sub", "hooli", "rule", "", ""}, {"vibe:a-subsub", "hooli", "rule", "", ""}}
	if got := tenantRows(t, s)[:3]; !slices.Equal(got, want) {
		t.Errorf("after set = %v", got)
	}
	if got := exits(t, s); !slices.Equal(got, []string{"acme vibe:a tenant_changed", "acme vibe:a-sub tenant_changed", "acme vibe:a-subsub tenant_changed"}) {
		t.Errorf("exits = %v", got)
	}
	// A manual subagent keeps its own and passes it on.
	if err := s.SetTenant(ctx, "vibe:a-sub", "privat"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTenant(ctx, "vibe:a", "globex"); err != nil {
		t.Fatal(err)
	}
	if st, err := s.AssignTenants(ctx, TenantScope{All: true}, assign); err != nil || st.Changed != 0 || st.Manual != 2 {
		t.Errorf("recompute = %+v, %v", st, err)
	}
	want = []tenantRow{{"vibe:a", "globex", "manual", "", ""}, {"vibe:a-sub", "privat", "manual", "", ""}, {"vibe:a-subsub", "privat", "rule", "", ""}}
	if got := tenantRows(t, s)[:3]; !slices.Equal(got, want) {
		t.Errorf("with manual subagent = %v", got)
	}
	// Unset of the subagent: the parent's again, without any rules.
	if err := s.UnsetTenant(ctx, "vibe:a-sub"); err != nil {
		t.Fatal(err)
	}
	want = []tenantRow{{"vibe:a", "globex", "manual", "", ""}, {"vibe:a-sub", "globex", "rule", "", ""}, {"vibe:a-subsub", "globex", "rule", "", ""}}
	if got := tenantRows(t, s)[:3]; !slices.Equal(got, want) {
		t.Errorf("after unset of the subagent = %v", got)
	}
}

// TestInheritTenants: the repair of an archive written before
// subagents inherited: subagents take what their parent has, manual ones
// stay, roots and orphans are left alone; a dry run only counts.
func TestInheritTenants(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	familySessions(t, s)
	for _, q := range []string{
		"UPDATE sessions SET tenant = 'acme', tenant_source = 'rule' WHERE id = 'vibe:a'",
		"UPDATE sessions SET tenant = 'globex', tenant_source = 'rule' WHERE id IN ('vibe:a-sub', 'vibe:o')",
		"UPDATE sessions SET tenant = 'privat', tenant_source = 'manual' WHERE id = 'vibe:a-subsub'",
		"UPDATE sessions SET tenant_review = 'no_match' WHERE id = 'vibe:n'",
		"UPDATE sessions SET tenant = 'acme', tenant_source = 'rule' WHERE id = 'vibe:n-sub'",
	} {
		if _, err := s.db().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	old := tenantRows(t, s)
	before, _ := s.Revision(ctx)
	want := InheritStats{Checked: 3, Changed: 2, Manual: 1}
	if st, err := s.InheritTenants(ctx, true); err != nil || st != want {
		t.Errorf("dry run = %+v, %v, want %+v", st, err, want)
	}
	if after, _ := s.Revision(ctx); after.Revision != before.Revision || !slices.Equal(tenantRows(t, s), old) {
		t.Error("the dry run wrote")
	}
	if st, err := s.InheritTenants(ctx, false); err != nil || st != want {
		t.Errorf("run = %+v, %v", st, err)
	}
	rows := tenantRows(t, s)
	if rows[1] != (tenantRow{"vibe:a-sub", "acme", "rule", "", ""}) || rows[4] != (tenantRow{"vibe:n-sub", "", "", "no_match", ""}) || rows[2] != old[2] || rows[5] != old[5] {
		t.Errorf("rows = %v", rows)
	}
	if st, err := s.InheritTenants(ctx, false); err != nil || st.Changed != 0 {
		t.Errorf("second run = %+v, %v", st, err)
	}
}
