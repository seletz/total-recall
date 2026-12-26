package ingest

import (
	"os"
	"path/filepath"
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

// TestIngestFirstRuleAssignsAll: an archive ingested without tenants keeps
// them NULL; the first ingest after a rule was added assigns every
// session, also the old ones it reads nothing new of.
func TestIngestFirstRuleAssignsAll(t *testing.T) {
	e := newEnv(t)
	tf.Small(t, e.dir)
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE tenant IS NOT NULL OR tenant_review IS NOT NULL"); n != 0 {
		t.Fatalf("%d sessions assigned without tenants", n)
	}
	e.deps.Tenants = func(store.TenantInput) store.TenantAssignment {
		return store.TenantAssignment{Tenant: "acme", Source: "rule"}
	}
	sum, err := All(ctx, e.deps)
	if err != nil {
		t.Fatal(err)
	}
	sessions := e.count(t, "SELECT count(*) FROM sessions")
	if sum.Events != 0 || sum.Tenants != sessions || e.count(t, "SELECT count(*) FROM sessions WHERE tenant = 'acme'") != sessions {
		t.Errorf("first run with a rule: %d events, %d tenants assigned of %d sessions", sum.Events, sum.Tenants, sessions)
	}
}

// TestIngestAssignsMemoryTenants: All assigns the memory projects after
// the memory scan, Memory (the hook) those it finds alone; without news
// neither moves the revision. Memory archived before the first rule gets
// its tenant with the next run.
func TestIngestAssignsMemoryTenants(t *testing.T) {
	e := newEnv(t)
	tf.Small(t, e.dir)
	e.deps.StoreMemory = true
	writeMem(t, e, "-w-alpha", "MEMORY.md", "notes of alpha")
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	const assigned = "SELECT count(*) FROM memory_projects WHERE tenant = 'acme' AND tenant_source = 'rule'"
	if n := e.count(t, assigned); n != 0 {
		t.Fatalf("%d memory projects assigned without tenants", n)
	}
	e.deps.Tenants = func(store.TenantInput) store.TenantAssignment {
		return store.TenantAssignment{Tenant: "acme", Source: "rule"}
	}
	sum, err := All(ctx, e.deps)
	if err != nil || sum.MemoryTenants != 1 || e.count(t, assigned) != 1 {
		t.Errorf("All = %+v, %v; %d assigned", sum, err, e.count(t, assigned))
	}
	before, _ := e.st.Revision(ctx)
	if sum, err := All(ctx, e.deps); err != nil || sum.MemoryTenants != 0 {
		t.Errorf("again = %+v, %v", sum, err)
	}
	if after, _ := e.st.Revision(ctx); after.Revision != before.Revision {
		t.Errorf("revision %d -> %d without news", before.Revision, after.Revision)
	}
	writeMem(t, e, "-w-beta", "MEMORY.md", "notes of beta")
	if sum, err := Memory(ctx, e.deps); err != nil || sum.MemoryTenants != 1 || e.count(t, assigned) != 2 {
		t.Errorf("Memory = %+v, %v; %d assigned", sum, err, e.count(t, assigned))
	}
}

func writeMem(t *testing.T, e *env, key, name, content string) {
	t.Helper()
	p := filepath.Join(e.projects, key, "memory", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
