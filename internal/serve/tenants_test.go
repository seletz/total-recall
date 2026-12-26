package serve

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

// assignDemoTenants gives the sessions of a demo copy tenants: kompass
// acme, wetterwarte globex, fahrtenbuch on the review list (ambiguous),
// the cwd /claude.ai on the review list (no_match), the rest unassigned.
// It returns the expected counts.
func assignDemoTenants(t *testing.T, path string) store.TenantCounts {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	assign := func(in store.TenantInput) store.TenantAssignment {
		dir := in.GitRoot
		if dir == "" {
			dir = in.Cwd
		}
		switch {
		case strings.HasSuffix(dir, "/kompass"):
			return store.TenantAssignment{Tenant: "acme", Source: "rule"}
		case strings.HasSuffix(dir, "/wetterwarte"):
			return store.TenantAssignment{Tenant: "globex", Source: "rule"}
		case strings.HasSuffix(dir, "/fahrtenbuch"):
			return store.TenantAssignment{Reason: "ambiguous", Candidates: []string{"acme", "hooli"}}
		case strings.HasPrefix(dir, "/claude.ai"):
			return store.TenantAssignment{Reason: "no_match"}
		}
		return store.TenantAssignment{}
	}
	if _, err = st.AssignTenants(context.Background(), store.TenantScope{All: true}, assign); err != nil {
		t.Fatal(err)
	}
	// What the rules say for each session, a subagent by the directory of
	// the session at the top of its chain.
	_, rows, err := st.Query(context.Background(), `WITH RECURSIVE top(id, git_root, cwd) AS (
			SELECT id, git_root, cwd FROM sessions s WHERE NOT EXISTS (SELECT 1 FROM sessions p WHERE p.id = s.parent_id)
			UNION ALL SELECT c.id, top.git_root, top.cwd FROM top JOIN sessions c ON c.parent_id = top.id
		) SELECT COALESCE(git_root, ''), COALESCE(cwd, '') FROM top`)
	if err != nil {
		t.Fatal(err)
	}
	want := store.TenantCounts{Tenants: []store.TenantCount{{Name: "acme"}, {Name: "globex"}}}
	for _, r := range rows {
		switch a := assign(store.TenantInput{GitRoot: r[0].(string), Cwd: r[1].(string)}); {
		case a.Tenant == "acme":
			want.Tenants[0].Sessions++
		case a.Tenant == "globex":
			want.Tenants[1].Sessions++
		case a.Reason != "":
			want.Review++
		default:
			want.Unassigned++
		}
	}
	if want.Tenants[0].Sessions == 0 || want.Tenants[1].Sessions == 0 || want.Review == 0 || want.Unassigned == 0 {
		t.Fatalf("the demo archive does not cover every case: %+v", want)
	}
	return want
}

// TestTenants: /v1/tenants counts the sessions per tenant, of the review
// list and not assigned, with the revision they are at least as new as;
// without tenants configured it is not found, as health says.
func TestTenants(t *testing.T) {
	_, path := demoCopy(t)
	want := assignDemoTenants(t, path)
	st, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rev, err := st.Revision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	code, _, body := get(t, newServer(st, true).Handler(), http.MethodGet, TenantsPath)
	if code != http.StatusOK {
		t.Fatalf("tenants = %d %s", code, body)
	}
	var got Tenants
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Tenants) != 2 || got.Tenants[0] != (Tenant{"acme", want.Tenants[0].Sessions}) || got.Tenants[1] != (Tenant{"globex", want.Tenants[1].Sessions}) ||
		got.Review != want.Review || got.Unassigned != want.Unassigned || got.Revision != rev.Revision {
		t.Errorf("tenants = %+v, want %+v at revision %d", got, want, rev.Revision)
	}
	// The parts add up to the sessions of the archive.
	sum := got.Review + got.Unassigned
	for _, tn := range got.Tenants {
		sum += tn.Sessions
	}
	if sum != 955 {
		t.Errorf("sessions add up to %d, want the 955 of the demo archive", sum)
	}

	// Without tenants configured: not found, like the missing feature.
	code, _, body = get(t, newServer(st, false).Handler(), http.MethodGet, TenantsPath)
	if e := decodeError(t, body); code != 404 || e.Kind != KindNotFound || !strings.Contains(e.Message, "no tenants configured") {
		t.Errorf("without tenants = %d %+v", code, e)
	}
}

// TestTenantsEmpty: tenants configured, none assigned yet: an empty list,
// never null. The demo archive has tenants; the copy forgets them.
func TestTenantsEmpty(t *testing.T) {
	st, path := demoCopy(t)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE sessions SET tenant = NULL, tenant_source = NULL, tenant_review = NULL, tenant_candidates = NULL"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	code, _, body := get(t, newServer(st, true).Handler(), http.MethodGet, TenantsPath)
	if code != 200 || !strings.Contains(string(body), `"tenants": []`) || !strings.Contains(string(body), `"unassigned": 955`) {
		t.Errorf("tenants = %d %s", code, body)
	}
}

// TestUnknownParameter: a query parameter an endpoint does not take is a
// usage error.
func TestUnknownParameter(t *testing.T) {
	st, _ := demoCopy(t)
	for _, p := range []string{HealthPath + "?verbose=1", TenantsPath + "?tenant=acme"} {
		code, _, body := get(t, newServer(st, true).Handler(), http.MethodGet, p)
		if e := decodeError(t, body); code != 400 || e.Kind != KindUsage {
			t.Errorf("%s = %d %+v", p, code, e)
		}
	}
}

// TestTenantsConfigured (#556): the configured tenants are listed with
// their sessions, also those without any (sessions 0), merged with the
// tenants that carry sessions, by name; a reader tells a fresh tenant
// from a typo.
func TestTenantsConfigured(t *testing.T) {
	_, path := demoCopy(t)
	want := assignDemoTenants(t, path)
	st, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := New(Options{Store: st, Version: "1.17.0", Timezone: "Europe/Berlin", DayStart: "04:00",
		Tenants: func() bool { return true }, ConfigHash: testConfigHash,
		TenantNames: func() []string { return []string{"acme", "hooli", "zeta"} }})
	code, _, body := get(t, s.Handler(), http.MethodGet, TenantsPath)
	if code != http.StatusOK {
		t.Fatalf("tenants = %d %s", code, body)
	}
	var got Tenants
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	wantList := []Tenant{{"acme", want.Tenants[0].Sessions}, {"globex", want.Tenants[1].Sessions}, {"hooli", 0}, {"zeta", 0}}
	if !slices.Equal(got.Tenants, wantList) {
		t.Errorf("tenants = %+v, want %+v", got.Tenants, wantList)
	}
	if !strings.Contains(string(body), `"name": "hooli",`+"\n"+`      "sessions": 0`) {
		t.Errorf("sessions 0 not in the body: %s", body)
	}
}
