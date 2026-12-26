package cli

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// workdayReport is the output of stats --workday: the days of a range with
// the settings they were computed under.
type workdayReport struct {
	days         []store.Workday
	since, until time.Time
	loc          *time.Location
	tz, dayStart string
	humanOnly    bool
	work         store.WorkHours
	hours        string        // core hours as configured, "09:00-17:00"
	region       string        // holiday region in use
	asOf         time.Time     // today as a local midnight; later days are no workdays yet
	blockGap     time.Duration // > 0: the days carry blocks (--blocks)
	// projects is set with --projects: the counted events per project and
	// day (store.ProjectDays, the data of the project colours of the
	// activity view), named and coloured by res and home.
	projects []store.ProjectDay
	withProj bool
	res      project.Resolver
	home     string
	// tenant is the tenant whose sessions were counted (--tenant), "" for
	// all sessions.
	tenant string
	// harness is the harness of --harness, "" for every session.
	harness string
}

// Range names of stats --workday --range.
var rangeNames = []string{"today", "this-week", "last-week", "this-month", "last-month"}

// WorkdayJSON is the --json output of stats --workday: the first and the
// last activity per day of the range.
type WorkdayJSON struct {
	Since     NullString `json:"since"`
	Until     NullString `json:"until"`
	Timezone  string     `json:"timezone"`
	DayStart  string     `json:"day_start"`  // HH:MM, activity before it counts for the previous day
	HumanOnly bool       `json:"human_only"` // only human events were counted
	// Tenant is the tenant whose sessions were counted (--tenant), null
	// for all sessions.
	Tenant NullString `json:"tenant"`
	// Harness is the harness whose sessions were counted (--harness), null
	// for all (since v1.20.0).
	Harness NullString `json:"harness"`
	// WorkHours are the core hours ("09:00-17:00") and TargetSeconds the
	// daily target on workdays the days are measured against.
	WorkHours     string `json:"work_hours"`
	TargetSeconds int    `json:"target_seconds"`
	// HolidayRegion is the Bundesland whose public holidays apply
	// ("Deutschland" for the nationwide set).
	HolidayRegion string `json:"holiday_region"`
	// BlockGapSeconds is the gap that ends a block; only with --blocks.
	BlockGapSeconds *int `json:"block_gap_seconds,omitempty"`
	// Days are all days of the range, in order; a day without activity has
	// empty times and zero counts.
	Days  []WorkdayDayJSON `json:"days"`
	Total WorkdayTotalJSON `json:"total"`
	// Projects are, with --projects, the projects of the whole range by
	// counted events, descending, then by key; their events add up to the
	// events of all days.
	Projects *[]WorkdayProjectJSON `json:"projects,omitempty"`
}

// WorkdayProjectJSON is the counted activity of one project, on one day or
// in the range (--projects). Events is the unit of the legend of the
// activity view: the counted events (human, or human and agent with
// --all-events), Minutes the minutes with at least one of them. Key is the
// project key (a configured name, else the git root or directory), Name
// what the views call it, Color the configured colour as #rrggbb, null for
// the automatic one; Dir is true for the working directory of sessions
// without a repository.
type WorkdayProjectJSON struct {
	Key     string     `json:"key"`
	Name    string     `json:"name"`
	Dir     bool       `json:"dir"`
	Color   NullString `json:"color"`
	Events  int        `json:"events"`
	Minutes int        `json:"minutes"`
}

// WorkdayDayJSON is one day.
type WorkdayDayJSON struct {
	Day     string     `json:"day"`     // 2006-01-02 in local time
	Weekday string     `json:"weekday"` // Mon … Sun
	First   NullString `json:"first"`   // first activity, UTC; null without activity
	Last    NullString `json:"last"`    // last activity, UTC
	// FirstLocal and LastLocal are local clock times ("08:12"); past
	// midnight the days after Day follow in brackets ("01:30 (+1)").
	FirstLocal  NullString `json:"first_local"`
	LastLocal   NullString `json:"last_local"`
	SpanSeconds int        `json:"span_seconds"` // elapsed time between first and last
	Weekend     bool       `json:"weekend"`
	Holiday     NullString `json:"holiday"` // name of the public holiday, null on an ordinary day
	// TargetSeconds is the day's target (zero on a weekend, a holiday or
	// without activity), DiffSeconds the span minus the target (zero
	// without activity).
	TargetSeconds int `json:"target_seconds"`
	DiffSeconds   int `json:"diff_seconds"`
	// With --blocks: the runs of activity of the day (empty without
	// activity), their sum and the sum of the pauses between them; blocks
	// plus pauses make up span_seconds.
	Blocks       *[]WorkdayBlockJSON `json:"blocks,omitempty"`
	BlockSeconds *int                `json:"block_seconds,omitempty"`
	BreakSeconds *int                `json:"break_seconds,omitempty"`
	// With --projects: the projects of the day by counted events; their
	// events add up to human + agent of the day.
	Projects *[]WorkdayProjectJSON `json:"projects,omitempty"`
	ActivityJSON
}

// WorkdayBlockJSON is a run of activity: no gap above block_gap_seconds
// inside it. A single event is a block of zero seconds.
type WorkdayBlockJSON struct {
	Start      string `json:"start"` // UTC
	End        string `json:"end"`
	StartLocal string `json:"start_local"` // "08:12"; "01:30 (+1)" past midnight
	EndLocal   string `json:"end_local"`
	Seconds    int    `json:"seconds"`
	// Events is the number of counted events in the block; the events of
	// all blocks of a day add up to human + agent of the day.
	Events int `json:"events"`
	// Single is true for a block of exactly one event (zero seconds).
	Single bool `json:"single"`
}

// WorkdayTotalJSON sums the range.
type WorkdayTotalJSON struct {
	Days int `json:"days"` // days with activity
	// Workdays are the weekdays of the range that are no holiday, up to
	// today, with or without activity; Holidays the public holidays of the
	// range, weekends included.
	Workdays    int `json:"workdays"`
	Holidays    int `json:"holidays"`
	SpanSeconds int `json:"span_seconds"`
	// TargetSeconds is the daily target × workdays, BalanceSeconds the sum
	// of the spans minus it.
	TargetSeconds  int `json:"target_seconds"`
	BalanceSeconds int `json:"balance_seconds"`
	// With --blocks: the sums of the blocks and of the pauses over all days;
	// together they are span_seconds.
	BlockSeconds *int `json:"block_seconds,omitempty"`
	BreakSeconds *int `json:"break_seconds,omitempty"`
}

// rangeBounds resolves a --range name relative to now under the day rule:
// the bounds are day boundaries (dayStart o'clock), so "today" shortly
// after midnight is still the previous calendar day. Weeks start on Monday.
func rangeBounds(name string, now time.Time, loc *time.Location, dayStart time.Duration) (time.Time, time.Time, error) {
	day := store.DayOf(now, loc, dayStart)
	y, m, _ := day.Date()
	var from, to time.Time
	switch name {
	case "today":
		from, to = day, day.AddDate(0, 0, 1)
	case "this-week", "last-week":
		monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		if name == "last-week" {
			monday = monday.AddDate(0, 0, -7)
		}
		from, to = monday, monday.AddDate(0, 0, 7)
	case "this-month", "last-month":
		first := time.Date(y, m, 1, 0, 0, 0, 0, loc)
		if name == "last-month" {
			first = first.AddDate(0, -1, 0)
		}
		from, to = first, first.AddDate(0, 1, 0)
	default:
		return time.Time{}, time.Time{}, usagef("invalid --range %q (%s)", name, strings.Join(rangeNames, ", "))
	}
	return store.DayBoundary(from, dayStart), store.DayBoundary(to, dayStart), nil
}

// workdayBounds resolves --month or --since/--until under the day rule: a
// month and date-only arguments mean whole days from the boundary (an
// --until date includes that day), arguments with a time are taken as they
// are. Empty arguments stay open.
func workdayBounds(month, sinceArg, untilArg string, loc *time.Location, dayStart time.Duration) (time.Time, time.Time, error) {
	since, until, err := statsPeriod(month, sinceArg, untilArg, time.Time{}, loc)
	if err != nil {
		return since, until, err
	}
	if month != "" || isDate(sinceArg) {
		since = store.DayBoundary(since, dayStart)
	}
	if month != "" || isDate(untilArg) {
		until = store.DayBoundary(until, dayStart)
	}
	return since, until, nil
}

// isDate reports whether s is a date-only time argument.
func isDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// json converts the report to its JSON form.
func (r workdayReport) json() WorkdayJSON {
	out := WorkdayJSON{
		Since: NullString(isoTime(r.since)), Until: NullString(isoTime(r.until)), Timezone: r.tz, DayStart: r.dayStart, HumanOnly: r.humanOnly, Tenant: NullString(r.tenant), Harness: NullString(r.harness),
		WorkHours: r.hours, TargetSeconds: int(r.work.Target.Seconds()), HolidayRegion: r.region,
		Days: make([]WorkdayDayJSON, 0, len(r.days)),
	}
	var blockSum, breakSum, spanSum int // whole seconds, sums of the days
	if r.blockGap > 0 {
		g := int(r.blockGap.Seconds())
		out.BlockGapSeconds = &g
	}
	for _, d := range r.days {
		diff, _ := r.work.Diff(d)
		day := WorkdayDayJSON{
			Day: d.Label, Weekday: d.Day.Format("Mon"),
			First: NullString(isoTime(d.First)), Last: NullString(isoTime(d.Last)),
			FirstLocal: NullString(d.FirstClock(r.loc)), LastLocal: NullString(d.LastClock(r.loc)),
			SpanSeconds: int(d.Span().Seconds()), Weekend: store.IsWeekend(d.Day), Holiday: NullString(d.Holiday),
			TargetSeconds: int(r.work.TargetFor(d).Seconds()), DiffSeconds: int(diff.Seconds()),
			ActivityJSON: act(d.Activity),
		}
		if r.blockGap > 0 {
			bl := make([]WorkdayBlockJSON, 0, len(d.Blocks))
			for _, b := range d.Blocks {
				bl = append(bl, WorkdayBlockJSON{
					Start: isoTime(b.Start), End: isoTime(b.End),
					StartLocal: d.Clock(b.Start, r.loc), EndLocal: d.Clock(b.End, r.loc), Seconds: b.Secs,
					Events: b.Events, Single: b.Single(),
				})
			}
			bs, ps := d.BlockSeconds(), d.BreakSeconds()
			day.Blocks, day.BlockSeconds, day.BreakSeconds = &bl, &bs, &ps
			blockSum += bs
			breakSum += ps
		}
		spanSum += day.SpanSeconds
		out.Days = append(out.Days, day)
	}
	if r.withProj {
		r.addProjects(&out)
	}
	b := r.work.Balance(r.days, r.asOf)
	out.Total = WorkdayTotalJSON{
		Days: b.Active, Workdays: b.Workdays, Holidays: b.Holidays, SpanSeconds: spanSum,
		TargetSeconds: int(b.Target.Seconds()), BalanceSeconds: spanSum - int(b.Target.Seconds()),
	}
	if r.blockGap > 0 {
		out.Total.BlockSeconds, out.Total.BreakSeconds = &blockSum, &breakSum
	}
	return out
}

// projectNames names the keys of the project days like the activity view:
// a configured project by its name, the rest by its derived name.
func (r workdayReport) projectNames() map[string]string {
	seen := map[string]bool{}
	var keys, dirs []string
	for _, d := range r.projects {
		for _, p := range d.Projects {
			if !seen[p.Key] {
				seen[p.Key] = true
				keys = append(keys, p.Key)
			}
			if p.Dir {
				dirs = append(dirs, p.Key)
			}
		}
	}
	return r.res.Names(keys, dirs, r.home)
}

// addProjects fills the projects of the days and of the range.
func (r workdayReport) addProjects(out *WorkdayJSON) {
	names := r.projectNames()
	conv := func(p store.DayProject) WorkdayProjectJSON {
		return WorkdayProjectJSON{Key: p.Key, Name: names[p.Key], Dir: p.Dir, Color: NullString(r.res.Color(p.Key)), Events: p.Events, Minutes: len(p.Slots)}
	}
	byDay := map[string]store.ProjectDay{}
	for _, d := range r.projects {
		byDay[d.Label] = d
	}
	total := map[string]*WorkdayProjectJSON{}
	for i := range out.Days {
		list := []WorkdayProjectJSON{}
		for _, p := range byDay[out.Days[i].Day].Projects {
			j := conv(p)
			list = append(list, j)
			if t := total[p.Key]; t != nil {
				t.Events += j.Events
				t.Minutes += j.Minutes
			} else {
				total[p.Key] = &j
			}
		}
		out.Days[i].Projects = &list
	}
	all := make([]WorkdayProjectJSON, 0, len(total))
	for _, t := range total {
		all = append(all, *t)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Events != all[j].Events {
			return all[i].Events > all[j].Events
		}
		return all[i].Key < all[j].Key
	})
	out.Projects = &all
}

// table writes the range, one row per day (DATE DAY FIRST LAST SPAN DIFF
// HOLIDAY, "-" where there is nothing, the holiday name on a public holiday) and
// the total line with the balance against the target of the workdays.
func (r workdayReport) table(w io.Writer) error {
	rng := "all time"
	if !r.since.IsZero() || !r.until.IsZero() {
		end := ""
		if !r.until.IsZero() {
			end = localTime(r.until.Add(-time.Minute), r.loc)
		}
		rng = localTime(r.since, r.loc) + " – " + end
	}
	counted := "human and agent events"
	if r.humanOnly {
		counted = "human events only"
	}
	if of := scopeOf(r.tenant, r.harness); of != "" {
		counted = strings.Replace(counted, " events", " events of "+of, 1)
		if !r.humanOnly {
			counted += " only"
		}
	}
	_, _ = fmt.Fprintf(w, "%s (%s, day starts %s, %s)\n", rng, r.loc, r.dayStart, counted)
	_, _ = fmt.Fprintf(w, "core hours %s, target %s per workday, holidays %s\n", r.hours, store.FormatSpan(r.work.Target), r.region)
	if r.blockGap > 0 {
		_, _ = fmt.Fprintf(w, "blocks end at a gap above %s\n", store.FormatSpan(r.blockGap))
	}
	_, _ = fmt.Fprintln(w)
	singles := false
	dayProjects := map[string][]WorkdayProjectJSON{}
	if r.withProj {
		j := r.json()
		for _, d := range j.Days {
			dayProjects[d.Day] = *d.Projects
		}
	}
	rows := make([][]string, 0, len(r.days))
	for _, d := range r.days {
		row := []string{d.Label, d.Day.Format("Mon"), "-", "-", "-", "-", "-"}
		if d.IsHoliday() {
			row[6] = d.Holiday
		}
		if d.Active() {
			row[2], row[3], row[4] = d.FirstClock(r.loc), d.LastClock(r.loc), duration(d.Span())
		}
		if diff, ok := r.work.Diff(d); ok {
			row[5] = store.FormatDiff(diff)
		}
		if r.blockGap > 0 {
			row = append(row, "-", "-", "-")
			if d.Active() {
				parts := make([]string, 0, len(d.Blocks))
				for _, b := range d.Blocks {
					part := d.Clock(b.Start, r.loc) + "-" + d.Clock(b.End, r.loc)
					if b.Single() {
						part = d.Clock(b.Start, r.loc) + "*"
						singles = true
					}
					parts = append(parts, part)
				}
				row[7], row[8], row[9] = strings.Join(parts, " "), duration(d.BlockSum()), duration(d.BreakSum())
			}
		}
		if r.withProj {
			row = append(row, "-")
			var parts []string
			for _, p := range dayProjects[d.Label] {
				parts = append(parts, fmt.Sprintf("%s %d", p.Name, p.Events))
			}
			if len(parts) > 0 {
				row[len(row)-1] = strings.Join(parts, " · ")
			}
		}
		rows = append(rows, row)
	}
	header := []string{"DATE", "DAY", "FIRST", "LAST", "SPAN", "DIFF", "HOLIDAY"}
	if r.blockGap > 0 {
		header = append(header, "BLOCKS", "WORK", "BREAKS")
	}
	if r.withProj {
		header = append(header, "PROJECTS")
	}
	if err := table(w, header, rows); err != nil {
		return err
	}
	if singles {
		_, _ = fmt.Fprintln(w, "\n* a block of a single message (zero seconds)")
	}
	b := r.work.Balance(r.days, r.asOf)
	_, _ = fmt.Fprintf(w, "\ntotal: %s with activity, %s · target %s (%s × %s) · balance %s",
		plural(b.Active, "day"), store.FormatSpan(b.Span), store.FormatSpan(b.Target), plural(b.Workdays, "workday"), store.FormatSpan(r.work.Target), store.FormatDiff(b.Balance))
	if b.Holidays > 0 {
		_, _ = fmt.Fprintf(w, " · %s", plural(b.Holidays, "holiday"))
	}
	_, _ = fmt.Fprintln(w)
	return nil
}

// plural formats n with the singular or plural noun: "1 day", "3 days".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// scopeOf names the tenant and harness a report was restricted to, for its
// header; "" without either.
func scopeOf(tenant, harness string) string {
	var out []string
	if tenant != "" {
		out = append(out, "tenant "+tenant)
	}
	if harness != "" {
		out = append(out, "harness "+harness)
	}
	return strings.Join(out, " and ")
}
