package ops

import (
	"context"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/worktime"
)

// WorktimeResult is the working time of a range with the settings and
// the holiday region it was computed under.
type WorktimeResult struct {
	Report   worktime.Report
	Settings worktime.Settings
	Region   string
}

// Worktime computes the working time of [since, until) (zero: open) the
// way stats --worktime does: the own messages, with tenant and harness ""
// all of them, else only those in the sessions of that tenant and
// harness, credited and rounded
// under the configuration's [worktime] settings, days by its time zone
// and day start, projects by its [[project]] definitions. stats
// --worktime and the web API (/v1/worktime) both call it, so their
// numbers are the same.
func Worktime(ctx context.Context, st *store.Store, cfg *config.Config, since, until time.Time, tenant, harness string) (WorktimeResult, error) {
	var res WorktimeResult
	settings, err := cfg.WorktimeSettings()
	if err != nil {
		return res, err
	}
	projects, err := cfg.ProjectResolver()
	if err != nil {
		return res, err
	}
	events, err := st.HumanEvents(ctx, store.HumanEventsFilter{Since: since, Until: until, Tenant: tenant, Harness: harness})
	if err != nil {
		return res, err
	}
	in := make([]worktime.Event, len(events))
	for i, ev := range events {
		in[i] = worktime.Event{Time: ev.Time, Session: ev.SessionID, Title: ev.Title, Project: ev.Project, Dir: ev.Dir, Remote: ev.RemoteURL, Text: ev.Text}
	}
	loc := cfg.Location()
	cal := Holidays(cfg)
	opts := worktime.Options{Location: loc, DayStart: cfg.DayStartOffset(), Home: cfg.Home, Holidays: cal, Projects: projects}
	if !since.IsZero() {
		opts.From = store.DayOf(since, loc, cfg.DayStartOffset())
	}
	if !until.IsZero() {
		opts.To = store.DayOf(until.Add(-time.Nanosecond), loc, cfg.DayStartOffset())
	}
	return WorktimeResult{Report: worktime.Compute(in, settings, opts), Settings: settings, Region: cal.Region()}, nil
}
