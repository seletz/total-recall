package cli

import (
	"strings"
	"testing"
)

// TestStatsWorkdayTenant (#546): stats --workday --tenant counts the
// events of the tenant's sessions only: with --projects the projects add
// up to the events of stats --tenant over the same range (human events by
// default, human and agent with --all-events), the header and JSON name
// the tenant, and a tenant without sessions has no active day.
func TestStatsWorkdayTenant(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	rng := []string{"--since", "2026-10-05", "--until", "2026-10-31"}
	events := func(j WorkdayJSON) int {
		n := 0
		if j.Projects == nil {
			t.Fatal("no projects")
		}
		for _, p := range *j.Projects {
			n += p.Events
		}
		return n
	}
	for _, tenant := range []string{"acme", "globex", "privat"} {
		st := decode[StatsJSON](t, e.mustRun(t, append([]string{"--db", db, "stats", "--json", "--tenant", tenant}, rng...)...))
		human := decode[WorkdayJSON](t, e.mustRun(t, append([]string{"--db", db, "stats", "--workday", "--projects", "--json", "--tenant", tenant}, rng...)...))
		all := decode[WorkdayJSON](t, e.mustRun(t, append([]string{"--db", db, "stats", "--workday", "--projects", "--all-events", "--json", "--tenant", tenant}, rng...)...))
		if human.Tenant != NullString(tenant) || events(human) != st.Total.Human || st.Total.Human == 0 {
			t.Errorf("%s: tenant %q, workday %d human events, stats %d", tenant, human.Tenant, events(human), st.Total.Human)
		}
		if events(all) != st.Total.Human+st.Total.Agent {
			t.Errorf("%s: workday %d events, stats %d+%d", tenant, events(all), st.Total.Human, st.Total.Agent)
		}
		if human.Total.Days == 0 || human.Total.SpanSeconds == 0 {
			t.Errorf("%s: no active day: %+v", tenant, human.Total)
		}
	}
	out := e.mustRun(t, append([]string{"--db", db, "stats", "--workday", "--blocks", "--tenant", "acme"}, rng...)...)
	if !strings.Contains(out, "human events of tenant acme only") {
		t.Errorf("header lacks the tenant:\n%s", out)
	}
	none := decode[WorkdayJSON](t, e.mustRun(t, append([]string{"--db", db, "stats", "--workday", "--json", "--tenant", "hooli"}, rng...)...))
	if none.Total.Days != 0 {
		t.Errorf("hooli: %d active days", none.Total.Days)
	}
	plain := decode[WorkdayJSON](t, e.mustRun(t, append([]string{"--db", db, "stats", "--workday", "--json"}, rng...)...))
	if plain.Tenant != "" {
		t.Errorf("tenant without --tenant: %q", plain.Tenant)
	}
}
