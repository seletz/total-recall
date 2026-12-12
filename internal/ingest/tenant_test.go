package ingest

import (
	"testing"

	"github.com/seletz/total-recall/internal/store"
	tf "github.com/seletz/total-recall/internal/testfixture"
)

// TestIngestAssignsTenants: with Deps.Tenants an ingest assigns the
// sessions it wrote; a second ingest without news changes nothing, not
// even the revision.
func TestIngestAssignsTenants(t *testing.T) {
	e := newEnv(t)
	tf.Small(t, e.dir)
	var calls int
	e.deps.Tenants = func(in store.TenantInput) store.TenantAssignment {
		calls++
		if in.GitRoot == "/w/alpha" {
			return store.TenantAssignment{Tenant: "acme", Source: "rule"}
		}
		return store.TenantAssignment{Reason: "no_match"}
	}
	sum, err := All(ctx, e.deps)
	if err != nil || len(sum.Errors) != 0 {
		t.Fatalf("All = %+v, %v", sum, err)
	}
	sessions := e.count(t, "SELECT count(*) FROM sessions")
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE tenant IS NULL AND tenant_review IS NULL"); n != 0 {
		t.Errorf("%d of %d sessions unassigned", n, sessions)
	}
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE tenant = 'acme' AND tenant_source = 'rule'"); n == 0 {
		t.Error("no session of acme")
	}
	if sum.Tenants != sessions {
		t.Errorf("summary tenants = %d, want %d", sum.Tenants, sessions)
	}
	before, _ := e.st.Revision(ctx)
	calls = 0
	again, err := All(ctx, e.deps)
	if err != nil {
		t.Fatal(err)
	}
	if again.Tenants != 0 || calls != 0 {
		t.Errorf("second run: %d tenants changed, %d resolved", again.Tenants, calls)
	}
	if after, _ := e.st.Revision(ctx); after.Revision != before.Revision {
		t.Errorf("second run moved the revision %d -> %d", before.Revision, after.Revision)
	}
}
