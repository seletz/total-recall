package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// TestTenantDayRevisionsTenantChange (#527): a session that changes its
// tenant raises the revision of its days for the old tenant (its exit)
// and for the new one (the session's own revision), and its own messages
// move from the old tenant's working time to the new one's. Days of the
// other tenants stay as they were.
func TestTenantDayRevisionsTenantChange(t *testing.T) {
	ctx := context.Background()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	const dayStart = 4 * time.Hour
	_, src := fixturedb.Demo(t)
	path := filepath.Join(t.TempDir(), "archive.db")
	db, err := sql.Open("sqlite", "file:"+src+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("VACUUM INTO ?", path); err != nil {
		t.Fatal(err)
	}
	// An acme session with own messages, and the time of the first one.
	var id, first string
	if err := db.QueryRow(`SELECT s.id, min(e.ts) FROM sessions s JOIN events e ON e.session_id = s.id
		WHERE s.tenant = 'acme' AND e.actor = 'human' GROUP BY s.id ORDER BY count(*) DESC LIMIT 1`).Scan(&id, &first); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	st, err := store.Open(path, store.WithLocation(loc))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ts, err := time.Parse(store.TimeFormat, first)
	if err != nil {
		t.Fatal(err)
	}
	day := store.DayOf(ts, loc, dayStart)
	since, until := store.DayBoundary(day, dayStart), store.DayBoundary(day.AddDate(0, 0, 1), dayStart)
	revs := func(tenant string) int64 {
		t.Helper()
		m, err := st.TenantDayRevisions(ctx, tenant, since, until, loc, dayStart)
		if err != nil {
			t.Fatal(err)
		}
		if len(m) > 1 {
			t.Fatalf("%s: revisions of %d days for one day: %v", tenant, len(m), m)
		}
		return m[day]
	}
	has := func(tenant string) bool {
		t.Helper()
		evs, err := st.HumanEvents(ctx, store.HumanEventsFilter{Since: since, Until: until, Tenant: tenant})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			if e.SessionID == id {
				return true
			}
		}
		return false
	}
	acme, privat, globex := revs("acme"), revs("privat"), revs("globex")
	if acme == 0 || !has("acme") || has("privat") {
		t.Fatalf("before: acme revision %d, session in acme %v, in privat %v", acme, has("acme"), has("privat"))
	}
	if err := st.SetTenant(ctx, id, "privat"); err != nil {
		t.Fatal(err)
	}
	if got := revs("acme"); got <= acme {
		t.Errorf("acme (old tenant): revision %d, want more than %d", got, acme)
	}
	if got := revs("privat"); got <= privat || got <= acme {
		t.Errorf("privat (new tenant): revision %d, want more than %d and %d", got, privat, acme)
	}
	if got := revs("globex"); got != globex {
		t.Errorf("globex (untouched): revision %d, want %d", got, globex)
	}
	if has("acme") || !has("privat") {
		t.Errorf("after: session in acme %v, in privat %v", has("acme"), has("privat"))
	}
	// A day before the demo: no revision.
	m, err := st.TenantDayRevisions(ctx, "acme", since.AddDate(-1, 0, 0), until.AddDate(-1, 0, 0), loc, dayStart)
	if err != nil || len(m) != 0 {
		t.Errorf("a day without events: %v, %v", m, err)
	}
}
