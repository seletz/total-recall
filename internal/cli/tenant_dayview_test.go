package cli

import (
	"context"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/dayreport"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui"
)

// TestDayViewTenantEqualsStats (#540): the working time the day view shows
// with the activity view's tenant filter is that of stats --worktime
// --tenant on the demo archive: filtered first, then computed, day by day
// and in sum, raw and rounded. The day view counts under the options the
// TUI is started with.
func TestDayViewTenantEqualsStats(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	cfg, err := config.Load(config.Options{ConfigFile: e.configPath, Home: e.home, Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	opts, err := tuiOptions(cfg, tuiFlags{})
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	for _, tenant := range []string{"acme", "globex", "privat"} {
		cli := decode[WorktimeJSON](t, e.mustRun(t, "--db", db, "stats", "--json", "--worktime", "--tenant", tenant, "--since", "2026-09-01", "--until", "2026-10-31"))
		ro := tui.DayReportOptions(opts)
		ro.Tenant = tenant
		var raw, rounded, unfiltered time.Duration
		for _, d := range cli.Days {
			day, err := time.ParseInLocation("2006-01-02", d.Day, opts.Location)
			if err != nil {
				t.Fatal(err)
			}
			r, err := dayreport.Load(ctx, st, day, ro)
			if err != nil {
				t.Fatalf("%s %s: %v", tenant, d.Day, err)
			}
			if int(r.Worktime.Raw.Seconds()) != d.RawSeconds || int(r.Worktime.Rounded.Seconds()) != d.RoundedSeconds {
				t.Errorf("%s %s: day view %s/%s, stats %d/%d s", tenant, d.Day, r.Worktime.Raw, r.Worktime.Rounded, d.RawSeconds, d.RoundedSeconds)
			}
			raw += r.Worktime.Raw
			rounded += r.Worktime.Rounded
			all := ro
			all.Tenant = ""
			if a, err := dayreport.Load(ctx, st, day, all); err == nil {
				unfiltered += a.Worktime.Raw
			}
		}
		if int(raw.Seconds()) != cli.Total.RawSeconds || int(rounded.Seconds()) != cli.Total.RoundedSeconds || raw == 0 {
			t.Errorf("%s: day view sum %s/%s, stats total %d/%d s", tenant, raw, rounded, cli.Total.RawSeconds, cli.Total.RoundedSeconds)
		}
		// Filtering first counts less than the whole archive: the filter
		// is no post-hoc share of the unfiltered time.
		if raw >= unfiltered {
			t.Errorf("%s: %s with the filter, %s without", tenant, raw, unfiltered)
		}
	}
}
