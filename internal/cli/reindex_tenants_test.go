package cli

import (
	"database/sql"
	"strings"
	"testing"
)

// TestReindexTenants: reindex --tenants gives the subagents of an archive
// written before #599 their parent's tenant; afterwards every subagent
// has it and the sessions per tenant still add up.
func TestReindexTenants(t *testing.T) {
	t.Parallel()
	e, path := tenantCopy(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	res, err := db.Exec(`UPDATE sessions SET tenant = 'hooli', tenant_source = 'rule', tenant_review = NULL, tenant_candidates = NULL WHERE parent_id IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		t.Fatal("no subagent in the demo archive")
	}
	differing := func() (c int) {
		if err := db.QueryRow(`SELECT count(*) FROM sessions c JOIN sessions p ON p.id = c.parent_id
			WHERE c.tenant IS NOT p.tenant OR c.tenant_review IS NOT p.tenant_review`).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	out := e.mustRun(t, "--db", path, "reindex", "--tenants", "--dry-run")
	if !strings.Contains(out, "reindex --tenants (dry run):") || !strings.Contains(out, "would change") {
		t.Errorf("dry run = %q", out)
	}
	if differing() == 0 {
		t.Error("the dry run wrote")
	}
	out = e.mustRun(t, "--db", path, "reindex", "--tenants")
	if !strings.Contains(out, " changed") {
		t.Errorf("run = %q", out)
	}
	if c := differing(); c != 0 {
		t.Errorf("%d subagents differ from their parent", c)
	}
	l := decode[TenantListJSON](t, e.mustRun(t, "--db", path, "tenant", "list", "--json"))
	sum := l.Review + l.Unassigned
	for _, tn := range l.Tenants {
		sum += tn.Sessions
	}
	if sum != l.Sessions {
		t.Errorf("sum %d, %d sessions", sum, l.Sessions)
	}
	if out := e.mustRun(t, "--db", path, "reindex", "--tenants"); !strings.Contains(out, ", 0 changed") {
		t.Errorf("second run = %q", out)
	}
}
