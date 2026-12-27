// Package activity is the first/last-activity view of the TUI: per day of
// the window (one day, one ISO week or one month) a bar from the first to
// the last activity on a time axis that starts at the configured day
// boundary, the clock times and the span as text, and for a week or a
// month a headline with the working time of the period and a block of
// summary figures.
//
// Each day is measured against the configured working time
// (store.WorkHours): the core hours are a band with lines at its start and
// end on the day's axis, the bar is split into activity within the core
// hours, before or after them, and after midnight, the span is rated
// against the daily target and its difference shown per day. The headline
// of a week or a month sums the spans against the target of its workdays
// (weekdays that are no public holiday, up to today) and rates them with
// the weekly bounds. Weekends and public holidays have no target and their
// own colours; a holiday is named in its row and in the headline. Colours
// come from the theme and follow the terminal background (the app asks
// for it; the answer arrives as tea.BackgroundColorMsg); every coloured
// element also differs in glyph, so NO_COLOR stays legible.
//
// The window is a span: one period moved by a number of days. It is what
// the headline, the figures and the legend sum; the rows always fill the
// height: a window shorter than the screen is led by the days before it,
// drawn dimmed and without the window's marker, so the screen shows as
// many days as fit on every terminal. ↑/↓ scroll the rows while not all
// of them fit and otherwise move the window by a day, so the view scrolls
// through time without a gap; ←/→ jump by a whole period. The window
// never ends after the current period, so the view does not run into the
// future beyond what the current week or month shows anyway. The newest
// day is the bottom row by default; o puts it at the top, and ↑/↓ keep
// showing the row above the top one and below the bottom one.
//
// The days are cached one by one per counting mode. A window whose days
// are all in the cache is shown at once; otherwise one store.Workday
// query runs as a command for the window plus a period's worth of days
// (at least seven) in front and behind, so the next day steps and the
// neighbouring periods come from the cache too. While an answer is
// pending the body keeps showing the days it has (the shown snapshot): no
// loading or empty state appears between two windows, and steps that stay
// within the pending range wait for that one answer instead of starting
// their own. Answers carry the generation of the cache they were asked
// for; a reload starts a new generation, so an answer from before it is
// dropped. The chart is text only: a row per day is a table as much as a
// chart, so there is no image path and nothing is transmitted again.
//
// The key p colours the bars by project instead (see projects.go): every
// cell takes the project with the most counted events in its time range,
// in the colour the stats view gives the project, with a legend below the
// rows. While the colouring is on, the query fetches the project days
// (store.ProjectDays) along with the days, they are cached alike, and the
// window is shown once both are at hand.
package activity

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui/chart"
	"github.com/seletz/total-recall/internal/tui/dayview"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/tui/theme"
	"github.com/seletz/total-recall/internal/tui/zone"
)

// MinBarWidth is the narrowest time axis drawn; below it the rows show the
// times only.
const MinBarWidth = 12

// Loader loads the days and their activity by project; *store.Store
// implements it.
type Loader interface {
	Workday(ctx context.Context, f store.WorkdayFilter) ([]store.Workday, error)
	ProjectDays(ctx context.Context, f store.WorkdayFilter) ([]store.ProjectDay, error)
}

// Options configure the view.
type Options struct {
	// Loader answers the queries; nil means no database, the view shows a hint.
	Loader Loader
	// Hosts are the hosts of the archive's sessions (store.Hosts); with
	// more than one (a pool archive) the view has a host filter.
	Hosts []string
	// Tenants are the tenants of the archive's sessions (schema v16);
	// with any the view has a tenant filter, which the day view takes
	// over.
	Tenants []string
	// Harnesses are the harnesses of the archive's sessions; with more
	// than one the view has a harness filter, which the day view takes
	// over.
	Harnesses []string
	// Location is the time zone of the days; nil means UTC.
	Location *time.Location
	// Now is the clock the initial window contains; nil means time.Now.
	Now func() time.Time
	// DayStart is the wall-clock time at which a day begins, as an offset
	// from midnight (4h = 04:00); zero means midnight.
	DayStart time.Duration
	// Work is the working time the days are measured against; the zero
	// value shows neither core hours nor a target.
	Work store.WorkHours
	// Window is the initial window: "day", "week" or "month", the one
	// containing now; empty means a week. The app validates the name, an
	// unknown one falls back to a week here.
	Window string
	// Keys are the effective key bindings; nil means the defaults.
	Keys keys.Map
	// Holidays names the public holidays; nil means there are none.
	Holidays store.Holidays
	// HumanOnly starts the view counting own messages only; the key h
	// switches to all events and back.
	HumanOnly bool
	// ByProject starts the view with the bars coloured by project; the key
	// p switches to the working hours and back.
	ByProject bool
	// Newest is where the newest day goes: NewestBottom (the default,
	// empty or unknown) or NewestTop; the key o switches.
	Newest string
	// Home is the home directory, abbreviated to "~" in the project names
	// of the legend; empty means no abbreviation.
	Home string
	// Projects assigns the project keys to the configured projects
	// ([[project]]), as the stats view does, and supplies their colours;
	// the zero value leaves the keys and uses the palette.
	Projects project.Resolver
	// Colors maps the projects to their colours; share the app's with the
	// stats view, so a project looks alike in both. nil means own colours.
	Colors *chart.Colors
}

// Where the newest day goes: Options.Newest and [tui] activity_newest.
const (
	NewestBottom = "bottom"
	NewestTop    = "top"
)

func (o *Options) defaults() {
	if o.Location == nil {
		o.Location = time.UTC
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Colors == nil {
		o.Colors = &chart.Colors{}
	}
}

// dayKey identifies a cached day: its local midnight, the counting mode
// and the filter (host, tenant, harness) it was counted under.
type dayKey struct {
	day       int64 // unix seconds of the local midnight
	humanOnly bool
	scope     scope
}

// scope is the filter of the counted sessions: the host of a pool, the
// tenant and the harness, "" for all.
type scope struct {
	host, tenant, harness string
}

// margin is the least number of days a query fetches in front of and
// behind the window; a period longer than that fetches a period's worth.
const margin = 7

// query is one running load: the days it covers, whether it fetches the
// project days too, and how to cancel it.
type query struct {
	id           uint64
	since, until time.Time // local midnights, the days [since, until)
	humanOnly    bool
	scope        scope
	projects     bool
	cancel       context.CancelFunc
}

// covers reports whether the query's answer will hold every day of
// [since, until) counted as humanOnly says under the filter sc, with the
// project days when projects is set.
func (q *query) covers(since, until time.Time, humanOnly bool, sc scope, projects bool) bool {
	return q != nil && q.humanOnly == humanOnly && q.scope == sc && (q.projects || !projects) && !since.Before(q.since) && !until.After(q.until)
}

// resultMsg is the answer of one query. gen is the cache generation it
// was asked for and id the query; an answer of an older generation is
// dropped, a successful one of the current generation is cached whether
// or not its query is still the pending one. projects holds the project
// days of the same range when the query fetched them.
type resultMsg struct {
	gen, id      uint64
	since, until time.Time
	humanOnly    bool
	scope        scope
	days         []store.Workday
	projects     []store.ProjectDay
	took         time.Duration
	err          error
}

// data is what the rows draw: the days of the window and the lead, the
// days before the window that fill the rows (see Model.lead), each oldest
// first, with their project days while the bars are by project.
type data struct {
	before, days             []store.Workday
	beforeProjects, projects []store.ProjectDay
}

// shown is what the body renders: the days of one window and its lead
// under one counting mode, by project or by working hours. It changes
// only when every day wanted now is at hand (with the colouring on, its
// project days too), so the rows, the headline, the figures and the
// legend stay on screen while an answer is pending.
type shown struct {
	span      span
	humanOnly bool
	scope     scope // the filter the days were counted under
	data
	byProject bool // the bars are by project
	loaded    bool // data holds the window (false until the first answer)
}

// Select selects a day of the rows, if it is in them; the app sends it
// when the day view is left, so the view comes back on the day it showed.
type Select struct{ Day time.Time }

// Model is the activity view.
type Model struct {
	opts      Options
	keys      KeyMap
	host      int  // host filter on a pool archive: 0 all, i opts.Hosts[i-1]
	tenant    int  // tenant filter: 0 all, i opts.Tenants[i-1]
	harness   int  // harness filter: 0 all, i opts.Harnesses[i-1]
	span      span // the days wanted; shown.span once they are at hand
	humanOnly bool
	figures   bool     // the summary figures are shown (week and month)
	proj      projects // the bars by project, see projects.go

	// gen is the cache generation: Reload starts a new one and drops the
	// cache, answers of an older generation are ignored. pending is the
	// running query, nil while idle.
	gen     uint64
	seq     uint64 // numbers the queries
	pending *query
	cache   map[dayKey]store.Workday
	shown   shown
	took    time.Duration // the query that completed the shown window; 0 from the cache
	err     error

	// sel is the label of the selected day, "" until one is selected (the
	// newest day of the window then); see selected.
	sel           string
	offset        int  // first visible day row, in the drawn order
	newestTop     bool // the newest day is the top row, see rows
	width, height int
	// th is the theme; dark until the terminal answers the app's
	// background colour query. styles are the view's styles derived from it.
	th     theme.Theme
	styles styles
}

// New returns the view for opts: the configured window containing now,
// counting as opts.HumanOnly says.
func New(opts Options) Model {
	opts.defaults()
	if len(opts.Hosts) < 2 {
		opts.Hosts = nil
	}
	m := Model{
		opts:      opts,
		keys:      newKeyMap(opts.Keys),
		span:      single(initialPeriod(opts.Window), opts.Now(), opts.Location),
		humanOnly: opts.HumanOnly,
		proj:      projects{on: opts.ByProject, cache: map[dayKey]store.ProjectDay{}},
		cache:     map[dayKey]store.Workday{},
		figures:   true,
		newestTop: opts.Newest == NewestTop,
		th:        theme.New(true),
		styles:    newStyles(theme.New(true)),
	}
	m.shown = shown{span: m.span, humanOnly: m.humanOnly}
	return m
}

// initialPeriod parses Options.Window; empty or unknown means a week.
func initialPeriod(name string) store.Period {
	if p, err := store.ParsePeriod(name); err == nil {
		return p
	}
	return store.PeriodWeek
}

// Title implements tui.View.
func (Model) Title() string { return "activity" }

// Init implements tea.Model: nothing to do; the first window size starts
// the first load, as the rows that fit decide the days wanted.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The rows that fit decide the lead, so a new height wants other
		// days; the rows on screen stay until they are at hand.
		m.width, m.height = msg.Width, msg.Height
		m.clampOffset()
		return m.load()
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseClickMsg:
		return m.click(msg)
	case tea.MouseWheelMsg:
		if m.opts.Loader == nil {
			return m, nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			return m.up()
		case tea.MouseWheelDown:
			return m.down()
		}
		return m, nil
	case Select:
		m.sel = msg.Day.Format("2006-01-02")
		return m, nil
	case resultMsg:
		return m.result(msg), nil
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
		m.styles = newStyles(m.th)
		return m, nil
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.opts.Loader == nil {
		return m, nil
	}
	k := m.keys
	switch {
	case key.Matches(msg, k.Day):
		return m.setSpan(m.span.withPeriod(store.PeriodDay))
	case key.Matches(msg, k.Week):
		return m.setSpan(m.span.withPeriod(store.PeriodWeek))
	case key.Matches(msg, k.Month):
		return m.setSpan(m.span.withPeriod(store.PeriodMonth))
	case key.Matches(msg, k.Earlier):
		return m.setSpan(m.span.periods(-1))
	case key.Matches(msg, k.Later):
		return m.setSpan(m.span.periods(1).clampUntil(m.limit()))
	case key.Matches(msg, k.Current):
		return m.setSpan(m.current())
	case key.Matches(msg, k.Last):
		return m.setSpan(m.current().periods(-1))
	case key.Matches(msg, k.Human):
		m.humanOnly = !m.humanOnly
		return m.load()
	case key.Matches(msg, k.Projects):
		return m.toggleProjects()
	case key.Matches(msg, k.Figures):
		return m.toggleFigures()
	case key.Matches(msg, k.Order):
		return m.toggleOrder(), nil
	case key.Matches(msg, k.Host) && len(m.opts.Hosts) > 1:
		return m.nextHost()
	case key.Matches(msg, k.Tenant) && len(m.opts.Tenants) > 0:
		return m.nextTenant()
	case key.Matches(msg, k.Harness) && len(m.opts.Harnesses) > 1:
		return m.nextHarness()
	case key.Matches(msg, k.Up):
		return m.up()
	case key.Matches(msg, k.Down):
		return m.down()
	case key.Matches(msg, k.SelUp):
		return m.selectBy(-1), nil
	case key.Matches(msg, k.SelDown):
		return m.selectBy(1), nil
	case key.Matches(msg, k.Open):
		return m.openDay()
	}
	return m, nil
}

// visible is the range [from, to) of the drawn rows that are on screen.
func (m Model) visible() (from, to int) {
	from = m.offset
	return from, min(from+m.rowsAvail(), len(m.shown.before)+len(m.shown.days))
}

// selected is the index in the drawn rows of the selected day, -1 without
// rows. A selection that is not on screen (the rows scrolled on) stands at
// the edge it left by; without a selection it is the newest day of the
// window.
func (m Model) selected() int {
	rows := m.rows()
	from, to := m.visible()
	if len(rows) == 0 || to <= from {
		return -1
	}
	idx := -1
	for i, r := range rows {
		if r.day.Label == m.sel {
			idx = i
		}
	}
	if idx < 0 {
		for i, r := range rows {
			if r.in && (idx < 0 || r.day.Day.After(rows[idx].day.Day)) {
				idx = i
			}
		}
	}
	if idx < 0 {
		idx = from
	}
	return max(from, min(idx, to-1))
}

// selectBy moves the selection by n rows, scrolling the rows when it
// leaves the screen.
func (m Model) selectBy(n int) Model {
	rows := m.rows()
	i := m.selected()
	if i < 0 {
		return m
	}
	i = max(0, min(i+n, len(rows)-1))
	m.sel = rows[i].day.Label
	switch from, to := m.visible(); {
	case i < from:
		m.offset = i
	case i >= to:
		m.offset += i - to + 1
	}
	m.clampOffset()
	return m
}

// openDay opens the day view on the selected day.
func (m Model) openDay() (tea.Model, tea.Cmd) {
	i := m.selected()
	if i < 0 {
		return m, nil
	}
	day, human, tenant, harness := m.rows()[i].day.Day, m.humanOnly, m.tenantName(), m.harnessName()
	return m, func() tea.Msg { return dayview.Open{Day: day, HumanOnly: human, Tenant: tenant, Harness: harness} }
}

// click handles a left click: on the switches line a period name sets the
// window like its key, a counting mode switches to it (like h, when it is
// not the active one) and a bar mode likewise (like p); on the day column
// of the header it flips where the newest day goes like o; on the summary
// figures it hides them like s. Clicks elsewhere do nothing, so do clicks
// without a database.
func (m Model) click(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || m.opts.Loader == nil {
		return m, nil
	}
	if msg.Y == 0 {
		_, periods, counts, bars, host, tenant, harness := m.switches()
		if msg.X >= host.Start && msg.X < host.End {
			return m.nextHost()
		}
		if msg.X >= tenant.Start && msg.X < tenant.End {
			return m.nextTenant()
		}
		if msg.X >= harness.Start && msg.X < harness.End {
			return m.nextHarness()
		}
		if i := zone.At(periods, msg.X); i >= 0 {
			return m.setSpan(m.span.withPeriod(periodValues[i]))
		}
		if i := zone.At(counts, msg.X); i >= 0 && (i == 1) != m.humanOnly {
			m.humanOnly = !m.humanOnly
			return m.load()
		}
		if i := zone.At(bars, msg.X); i >= 0 && (i == 1) != m.proj.on {
			return m.toggleProjects()
		}
		return m, nil
	}
	if msg.Y == m.headerY() && msg.X >= 1 && msg.X < 1+dateWidth && m.hint() == "" {
		return m.toggleOrder(), nil
	}
	if from, to := m.visible(); m.hint() == "" && msg.Y > m.headerY() && msg.Y <= m.headerY()+to-from {
		if i := from + msg.Y - m.headerY() - 1; i < len(m.rows()) {
			m.sel = m.rows()[i].day.Label
			return m.openDay()
		}
	}
	if first := m.height - 1 - figureRows; m.showFigures() && msg.Y >= first && msg.Y < first+figureRows {
		m.figures = false
		return m.load()
	}
	return m, nil
}

// headerY is the row of the column header: below the switches and, for a
// week or a month, the headline.
func (m Model) headerY() int {
	if m.showHeadline() {
		return 2
	}
	return 1
}

// toggleFigures shows or hides the summary figures; the rows that fit
// change with them, so the lead is loaded anew.
func (m Model) toggleFigures() (tea.Model, tea.Cmd) {
	m.figures = !m.figures
	return m.load()
}

// toggleOrder flips where the newest day goes and mirrors the scroll
// position, so the rows on screen stay the same ones.
func (m Model) toggleOrder() Model {
	m.newestTop = !m.newestTop
	m.offset = m.maxOffset() - m.offset
	return m
}

// up shows the row above the top one: while the rows scroll, the scroll
// position moves up by one; otherwise the window moves a day towards the
// top row's neighbour in time, back with the newest day at the bottom, on
// with it at the top, so the next day appears at the top.
func (m Model) up() (tea.Model, tea.Cmd) {
	if m.offset > 0 {
		m.offset--
		return m, nil
	}
	if m.newestTop {
		return m.later()
	}
	return m.earlier()
}

// down shows the row below the bottom one: while the rows scroll, the
// scroll position moves down by one; otherwise the window moves a day
// towards the bottom row's neighbour in time, keeping the scroll
// position, so the next day appears at the bottom.
func (m Model) down() (tea.Model, tea.Cmd) {
	if m.offset < m.maxOffset() {
		m.offset++
		return m, nil
	}
	if m.newestTop {
		return m.earlier()
	}
	return m.later()
}

// earlier moves the window a day back.
func (m Model) earlier() (tea.Model, tea.Cmd) {
	m.span = m.span.days(-1)
	return m.load()
}

// later moves the window a day on; it stops where the window would end
// after the current period.
func (m Model) later() (tea.Model, tea.Cmd) {
	if !m.span.until().Before(m.limit()) {
		return m, nil
	}
	m.span = m.span.days(1)
	return m.load()
}

// current is the whole current period containing now.
func (m Model) current() span {
	return single(m.span.period(), m.opts.Now(), m.opts.Location)
}

// limit is the latest end of the window: the end of the current period.
// The current week or month shows its future days anyway, and a day step
// may not run past them.
func (m Model) limit() time.Time { return m.current().until() }

// setSpan shows s from its first row; the same days again are a no-op.
// The scroll position resets at once, so a key pressed while the answer
// is pending acts as it does when s is shown already.
func (m Model) setSpan(s span) (tea.Model, tea.Cmd) {
	if s.equal(m.span) {
		return m, nil
	}
	m.span, m.offset = s, 0
	return m.load()
}

// bounds are the query bounds of the days [since, until) under the day
// rule: the day boundary of the first day and of the day after the last.
func (m Model) bounds(since, until time.Time) (time.Time, time.Time) {
	return store.DayBoundary(since, m.opts.DayStart), store.DayBoundary(until, m.opts.DayStart)
}

// lead is the number of days before the wanted window that fill the rows:
// the rows that fit the wanted window less its days, none when the window
// is longer than the screen. It follows the height and whatever else
// takes rows (the legend, the figures), so the rows are always full.
func (m Model) lead() int {
	rows, _ := m.fit(m.span.period(), m.proj.on)
	return max(rows-m.span.len(), 0)
}

// wanted is the range of days [since, until) the rows want: the lead and
// the wanted window.
func (m Model) wanted() (since, until time.Time) {
	return m.span.since().AddDate(0, 0, -m.lead()), m.span.until()
}

// cached returns the wanted days when every one of them is in the cache,
// and, with the colouring by project on, their project days when they are
// all cached too.
func (m Model) cached() (data, bool) {
	var d data
	since, until := m.wanted()
	for day := since; day.Before(until); day = day.AddDate(0, 0, 1) {
		k := dayKey{day: day.Unix(), humanOnly: m.humanOnly, scope: m.scope()}
		wd, ok := m.cache[k]
		if !ok {
			return data{}, false
		}
		in := !day.Before(m.span.since())
		if in {
			d.days = append(d.days, wd)
		} else {
			d.before = append(d.before, wd)
		}
		if m.proj.on {
			p, ok := m.proj.cache[k]
			if !ok {
				return data{}, false
			}
			if in {
				d.projects = append(d.projects, p)
			} else {
				d.beforeProjects = append(d.beforeProjects, p)
			}
		}
	}
	return d, true
}

// prefetch is the range a query asks for: the wanted days with a period's
// worth of days, at least margin, in front and behind, cut at the limit,
// so the next day steps and the neighbouring periods are answered from
// the cache.
func (m Model) prefetch() (since, until time.Time) {
	n := max(m.span.len(), margin)
	since, until = m.wanted()
	since, until = since.AddDate(0, 0, -n), until.AddDate(0, 0, n)
	if limit := m.limit(); until.After(limit) {
		until = limit
	}
	if until.Before(m.span.until()) {
		until = m.span.until()
	}
	return since, until
}

// load shows the wanted window from the cache, waits for the pending
// query when its answer will cover it, or starts a query for it; the
// days on screen stay until then.
func (m Model) load() (Model, tea.Cmd) {
	m.err = nil
	if m.opts.Loader == nil {
		return m, nil
	}
	if d, ok := m.cached(); ok {
		m = m.show(d, 0)
		return m, nil
	}
	if since, until := m.wanted(); m.pending.covers(since, until, m.humanOnly, m.scope(), m.proj.on) {
		return m, nil
	}
	since, until := m.prefetch()
	return m.fetch(since, until)
}

// Reload starts a new cache generation and loads the wanted window again,
// keeping the rows and the scroll position on screen until the answer
// arrives; an answer from before is dropped. Without a database there is
// nothing to do.
// SetProjects replaces the project definitions, forgets the colours of
// the shared Colors and loads the window again, so a changed definition
// shows without a restart.
func (m Model) SetProjects(r project.Resolver) (tea.Model, tea.Cmd) {
	m.opts.Projects = r
	m.opts.Colors.Reset()
	return m.Reload()
}

func (m Model) Reload() (tea.Model, tea.Cmd) {
	if m.opts.Loader == nil {
		return m, nil
	}
	m.gen++
	m.cache = map[dayKey]store.Workday{}
	m.proj.cache = map[dayKey]store.ProjectDay{}
	m.err = nil
	since, until := m.prefetch()
	return m.fetch(since, until)
}

// fetch starts the query for the days [since, until) under the current
// counting mode and generation, with their project days while the bars
// are by project; the pending query, if any, is cancelled. Both go in one
// command, so the window appears in one step.
func (m Model) fetch(since, until time.Time) (Model, tea.Cmd) {
	m.stop()
	m.seq++
	ctx, cancel := context.WithCancel(context.Background())
	q := &query{id: m.seq, since: since, until: until, humanOnly: m.humanOnly, scope: m.scope(), projects: m.proj.on, cancel: cancel}
	m.pending = q
	gen, now, l := m.gen, m.opts.Now, m.opts.Loader
	qs, qu := m.bounds(since, until)
	wf := store.WorkdayFilter{
		Since: qs, Until: qu, Location: m.opts.Location,
		DayStart: m.opts.DayStart, HumanOnly: m.humanOnly, Holidays: m.opts.Holidays, Project: m.opts.Projects.Key,
		Host: m.hostName(), Tenant: m.tenantName(), Harness: m.harnessName(),
	}
	return m, func() tea.Msg {
		start := now()
		msg := resultMsg{gen: gen, id: q.id, since: since, until: until, humanOnly: q.humanOnly, scope: q.scope}
		msg.days, msg.err = l.Workday(ctx, wf)
		if msg.err == nil && q.projects {
			msg.projects, msg.err = l.ProjectDays(ctx, wf)
		}
		msg.took = now().Sub(start)
		return msg
	}
}

// stop cancels the pending query, if any.
func (m *Model) stop() {
	if m.pending != nil {
		m.pending.cancel()
		m.pending = nil
	}
}

// show puts d on screen as the wanted window and its lead; a configured
// project gets its configured colour pinned in the shared Colors first.
func (m Model) show(d data, took time.Duration) Model {
	for _, pd := range slices.Concat(d.beforeProjects, d.projects) {
		for _, p := range pd.Projects {
			if hex := m.opts.Projects.Color(p.Key); hex != "" {
				m.opts.Colors.Fix(p.Key, lipgloss.Color(hex))
			}
		}
	}
	m.shown = shown{span: m.span, humanOnly: m.humanOnly, scope: m.scope(), data: d, byProject: m.proj.on, loaded: true}
	m.took = took
	m.clampOffset()
	return m
}

// result takes an answer: one of an older generation is dropped; an
// error is shown when it is the pending query's (a cancelled query ends
// in one too); the days of a successful answer go to the cache, and the
// wanted window is shown once the cache holds all of it.
func (m Model) result(msg resultMsg) Model {
	if msg.gen != m.gen {
		return m
	}
	current := m.pending != nil && m.pending.id == msg.id
	if current {
		m.pending = nil
	}
	if msg.err != nil {
		if current {
			m.err = msg.err
		}
		return m
	}
	for _, d := range msg.days {
		m.cache[dayKey{day: d.Day.Unix(), humanOnly: msg.humanOnly, scope: msg.scope}] = d
	}
	for _, d := range msg.projects {
		m.proj.cache[dayKey{day: d.Day.Unix(), humanOnly: msg.humanOnly, scope: msg.scope}] = d
	}
	if d, ok := m.cached(); ok {
		m = m.show(d, msg.took)
	}
	return m
}

// Chrome rows of the body: the switches line, the column header, the rule
// and the status line; a week or a month adds the headline and, when
// there is room, the summary figures; the bars by project add the legend.
const chromeRows = 4

// figureRows is the height of the summary figures: first, last and span.
const figureRows = 3

// minDayRows is how many day rows the figures leave at least; below that
// they are hidden.
const minDayRows = 3

// showHeadline reports whether the headline with the working time of the
// period is shown: for a week or a month, not for a single day.
func (m Model) showHeadline() bool { return m.shown.span.period() != store.PeriodDay }

// fit is the number of day rows that fit beside the chrome of a window of
// period p, with the legend while byProject, and whether the summary
// figures take their rows then: when they are on, for a week or a month,
// and when minDayRows day rows stay.
func (m Model) fit(p store.Period, byProject bool) (rows int, figures bool) {
	rows = m.height - chromeRows
	if byProject {
		rows--
	}
	if p != store.PeriodDay {
		rows--
		if m.figures && rows-figureRows >= minDayRows {
			rows -= figureRows
			figures = true
		}
	}
	return max(rows, 0), figures
}

// showFigures reports whether the summary figures are shown: when they
// are on, for a loaded week or month, and when minDayRows day rows stay.
func (m Model) showFigures() bool {
	_, figures := m.fit(m.shown.span.period(), m.shown.byProject)
	return figures && m.shown.loaded
}

// rowsAvail is the number of day rows that fit beside the shown chrome.
func (m Model) rowsAvail() int {
	rows, figures := m.fit(m.shown.span.period(), m.shown.byProject)
	if figures && !m.shown.loaded {
		rows += figureRows
	}
	return rows
}

// row is one day row: its day and whether it is in the window; a day of
// the lead is drawn dimmed and without the marker.
type row struct {
	day store.Workday
	in  bool
}

// rows are the day rows in the order they are drawn: the lead then the
// window, oldest first, or the reverse with the newest day at the top.
func (m Model) rows() []row {
	rows := make([]row, 0, len(m.shown.before)+len(m.shown.days))
	for _, d := range m.shown.before {
		rows = append(rows, row{day: d})
	}
	for _, d := range m.shown.days {
		rows = append(rows, row{day: d, in: true})
	}
	if m.newestTop {
		slices.Reverse(rows)
	}
	return rows
}

// maxOffset is the largest scroll offset: the rows that do not fit.
func (m Model) maxOffset() int { return max(0, len(m.shown.before)+len(m.shown.days)-m.rowsAvail()) }

// clampOffset keeps the scroll offset within the rows.
func (m *Model) clampOffset() {
	m.offset = max(0, min(m.offset, m.maxOffset()))
}

// ShortHelp implements help.KeyMap.
func (m Model) ShortHelp() []key.Binding { return m.keys.ShortHelp() }

// Droppable names the footer hints that give way in a narrow window:
// choosing a day and opening it stay.
func (m Model) Droppable() []key.Binding {
	return []key.Binding{m.keys.Order, m.keys.Projects, m.keys.Figures, m.keys.Human, m.keys.Quick}
}

// FullHelp implements help.KeyMap; the host key only on a pool archive,
// the tenant key only with tenants.
func (m Model) FullHelp() [][]key.Binding {
	h := m.keys.FullHelp()
	if len(m.opts.Hosts) > 1 {
		h[len(h)-1] = append(h[len(h)-1], m.keys.Host)
	}
	if len(m.opts.Tenants) > 0 {
		h[len(h)-1] = append(h[len(h)-1], m.keys.Tenant)
	}
	if len(m.opts.Harnesses) > 1 {
		h[len(h)-1] = append(h[len(h)-1], m.keys.Harness)
	}
	return h
}

// marker stands in front of the rows of the window, so they tell from the
// lead without colours too.
const marker = "▎"

// selMarker stands in front of the selected day.
const selMarker = "▸"

// View implements tea.Model: the switches, for a week or a month the
// headline, the header with the time axis, one row per day (the window's
// with the marker, the lead's dimmed), a rule, the legend of the projects
// while the bars are by project, the summary figures and the status line.
func (m Model) View() tea.View {
	if m.width == 0 || m.height == 0 {
		return tea.NewView("")
	}
	line := func(s string) string { return ansi.Truncate(s, m.width, "…") }
	switches, _, _, _, _, _, _ := m.switches()
	parts := []string{switches}
	if m.showHeadline() {
		parts = append(parts, line(" "+m.headline()))
	}
	// The header line (or the hint in its place) is part of the chrome; the
	// day rows fill rowsAvail, the rest is padded.
	pad := m.rowsAvail()
	if hint := m.hint(); hint != "" {
		parts = append(parts, " "+m.styles.faint.Render(hint))
	} else {
		l := m.layout()
		dim := l
		dim.styles = l.styles.dim()
		parts = append(parts, line(" "+l.header()))
		rows := m.rows()
		end := min(m.offset+pad, len(rows))
		sel := m.selected()
		for i, r := range rows[m.offset:end] {
			switch {
			case m.offset+i == sel:
				// The selected day carries ▸ whatever the row is.
				body := l.row(r.day)
				if !r.in {
					body = dim.row(r.day)
				}
				parts = append(parts, line(m.th.Mark.Render(selMarker)+body))
			case r.in:
				parts = append(parts, line(m.styles.mark.Render(marker)+l.row(r.day)))
			default:
				parts = append(parts, line(" "+dim.row(r.day)))
			}
		}
		pad -= end - m.offset
	}
	for ; pad > 0; pad-- {
		parts = append(parts, "")
	}
	parts = append(parts, m.th.Rule.Render(strings.Repeat("─", m.width)))
	if m.shown.byProject {
		parts = append(parts, line(" "+m.legend()))
	}
	if m.showFigures() {
		for _, f := range m.figureLines() {
			parts = append(parts, line(" "+f))
		}
	}
	parts = append(parts, line(" "+m.status()))
	return tea.NewView(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

// Names and values of the switches, in the order shown; the counting
// modes are all events (index 0) and own messages only (index 1), the bar
// modes by working hours (index 0) and by project (index 1).
var (
	periodNames  = []string{"day", "week", "month"}
	periodValues = []store.Period{store.PeriodDay, store.PeriodWeek, store.PeriodMonth}
	countNames   = []string{"all", "human"}
	barNames     = []string{"hours", "projects"}
)

// switches is the top line: the period, the counting mode and the bar
// mode of the shown days with the active value in brackets, and the
// window on the right. It returns the columns of every period, counting
// mode and bar mode name, clipped like the line, so a click lands on what
// is shown.
func (m Model) switches() (string, []zone.Span, []zone.Span, []zone.Span, zone.Span, zone.Span, zone.Span) {
	active, bar := 0, 0
	if m.shown.humanOnly {
		active = 1
	}
	if m.shown.byProject {
		bar = 1
	}
	left := " period: "
	periods, pSpans := zone.Toggles(m.styles.active, periodNames, slices.Index(periodValues, m.shown.span.period()), lipgloss.Width(left))
	left += periods + "  count: "
	counts, cSpans := zone.Toggles(m.styles.active, countNames, active, lipgloss.Width(left))
	left += counts + "  bars: "
	bars, bSpans := zone.Toggles(m.styles.active, barNames, bar, lipgloss.Width(left))
	left += bars
	var hSpan zone.Span
	if len(m.opts.Hosts) > 1 {
		left += "  host: "
		label := "*"
		if h := m.hostName(); h != "" {
			label = m.styles.active.Render("[" + h + "]")
		}
		hSpan = zone.Span{Start: lipgloss.Width(left), End: lipgloss.Width(left) + lipgloss.Width(label)}
		left += label
	}
	// The label on the right drops its leading parts (the relation to
	// now, then the ISO week or month) while the line is too wide, falls
	// back to the ISO week or month alone when even the dates do not fit,
	// and is truncated only after that.
	parts := m.windowParts()
	var cands []string
	for i := range parts {
		cands = append(cands, strings.Join(parts[i:], " · "))
	}
	if id := m.windowID(); id != "" {
		cands = append(cands, id)
	}
	// The tenant filter always shows while a tenant is kept; set to all
	// (*) it gives way to the shortest window label on a narrow line.
	var tSpan zone.Span
	if len(m.opts.Tenants) > 0 {
		seg, label := "  tenant: ", "*"
		if t := m.tenantName(); t != "" {
			label = m.styles.active.Render("[" + t + "]")
		}
		short := ""
		if len(cands) > 0 {
			short = cands[len(cands)-1] + " "
		}
		if m.tenantName() != "" || lipgloss.Width(left+seg+label)+1+lipgloss.Width(short) <= m.width {
			left += seg
			tSpan = zone.Span{Start: lipgloss.Width(left), End: lipgloss.Width(left) + lipgloss.Width(label)}
			left += label
		}
	}
	// The harness filter follows the tenant filter and gives way alike.
	var aSpan zone.Span
	if len(m.opts.Harnesses) > 1 {
		seg, label := "  harness: ", "*"
		if h := m.harnessName(); h != "" {
			label = m.styles.active.Render("[" + h + "]")
		}
		short := ""
		if len(cands) > 0 {
			short = cands[len(cands)-1] + " "
		}
		if m.harnessName() != "" || lipgloss.Width(left+seg+label)+1+lipgloss.Width(short) <= m.width {
			left += seg
			aSpan = zone.Span{Start: lipgloss.Width(left), End: lipgloss.Width(left) + lipgloss.Width(label)}
			left += label
		}
	}
	right := ""
	for _, c := range cands {
		right = c + " "
		if lipgloss.Width(left)+1+lipgloss.Width(right) <= m.width {
			break
		}
	}
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	line := left + strings.Repeat(" ", gap) + right
	if lipgloss.Width(line) > m.width {
		line = ansi.Truncate(line, m.width, "…")
		w := max(m.width-1, 0)
		pSpans, cSpans, bSpans = zone.Clip(pSpans, w), zone.Clip(cSpans, w), zone.Clip(bSpans, w)
		hSpan, tSpan, aSpan = hSpan.Clip(w), tSpan.Clip(w), aSpan.Clip(w)
	}
	return line, pSpans, cSpans, bSpans, hSpan, tSpan, aSpan
}

// hostName is the host the view keeps on a pool archive, "" for all.
func (m Model) hostName() string {
	if m.host == 0 || m.host > len(m.opts.Hosts) {
		return ""
	}
	return m.opts.Hosts[m.host-1]
}

// nextHost steps the host filter (all, then every host) and loads again.
func (m Model) nextHost() (tea.Model, tea.Cmd) {
	m.host = (m.host + 1) % (len(m.opts.Hosts) + 1)
	return m.load()
}

// tenantName is the tenant the view keeps, "" for all.
func (m Model) tenantName() string {
	if m.tenant == 0 || m.tenant > len(m.opts.Tenants) {
		return ""
	}
	return m.opts.Tenants[m.tenant-1]
}

// nextTenant steps the tenant filter (all, then every tenant) and loads
// again.
func (m Model) nextTenant() (tea.Model, tea.Cmd) {
	m.tenant = (m.tenant + 1) % (len(m.opts.Tenants) + 1)
	return m.load()
}

// SetTenants replaces the tenants the filter offers (the app reads them
// again on a reload); the tenant kept stays when it is still one of them,
// otherwise the filter goes back to all and the days load again.
func (m Model) SetTenants(names []string) (tea.Model, tea.Cmd) {
	cur := m.tenantName()
	m.opts.Tenants = names
	m.tenant = slices.Index(names, cur) + 1
	if cur == "" || m.tenant > 0 {
		return m, nil
	}
	return m.load()
}

// scope is the filter the days are counted under now.
func (m Model) scope() scope {
	return scope{host: m.hostName(), tenant: m.tenantName(), harness: m.harnessName()}
}

// windowParts names the shown window, as the parts the switches line
// joins with " · ": its relation to now when it is the current or the
// previous period, the ISO week or the month when the window is a whole
// one, and the first and last day, e.g. "this week", "2026-W02",
// "2026-01-05 – 2026-01-11". A window moved by days shows the days only.
func (m Model) windowParts() []string {
	var parts []string
	s, days := m.shown.span, m.shown.days
	cur, p := single(s.period(), m.opts.Now(), m.opts.Location), s.period()
	switch {
	case s.equal(cur):
		parts = append(parts, [...]string{"today", "this week", "this month"}[p])
	case s.equal(cur.periods(-1)):
		parts = append(parts, [...]string{"yesterday", "last week", "last month"}[p])
	}
	first, last := s.since(), s.until().AddDate(0, 0, -1)
	switch p {
	case store.PeriodDay:
		parts = append(parts, first.Format("Mon 2006-01-02"))
		if m.shown.loaded && len(days) == 1 && days[0].IsHoliday() {
			parts = append(parts, m.styles.holidayText.Render(days[0].Holiday))
		}
	default:
		if id := m.windowID(); id != "" {
			parts = append(parts, id)
		}
		parts = append(parts, first.Format("2006-01-02")+" – "+last.Format("2006-01-02"))
	}
	return parts
}

// windowID is the ISO week ("2026-W02") or the month ("2026-01") of the
// shown window when it is a whole one; empty for a single day or a window
// moved by days.
func (m Model) windowID() string {
	s := m.shown.span
	if !s.aligned() {
		return ""
	}
	first := s.since()
	switch s.period() {
	case store.PeriodWeek:
		y, w := first.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case store.PeriodMonth:
		return first.Format("2006-01")
	}
	return ""
}

// hint is shown instead of the rows.
func (m Model) hint() string {
	switch {
	case m.opts.Loader == nil:
		return "No database open."
	case m.err != nil:
		return "The query failed; see the status line."
	case !m.shown.loaded:
		return "Loading…"
	}
	return ""
}

// asOf is today as a local midnight under the day rule: later days of the
// window are no workdays yet.
func (m Model) asOf() time.Time { return store.DayOf(m.opts.Now(), m.opts.Location, m.opts.DayStart) }

// headline is the first line of a week or a month: the working time of
// the period, coloured by its rating against the weekly bounds, the
// target (daily target × workdays of the period) and the balance against
// it, and the public holidays of the period by name. Without working
// time it is the days with activity and the sum of their spans. Empty
// until the days are loaded.
func (m Model) headline() string {
	if !m.shown.loaded {
		return ""
	}
	st, w := m.styles, m.opts.Work
	b := w.Balance(m.shown.days, m.asOf())
	label := st.label.Render([...]string{"day:", "week:", "month:"}[m.shown.span.period()])
	parts := []string{st.rating(w.RateBalance(b)).Bold(true).Render(store.FormatSpan(b.Span)) + st.faint.Render(" in "+plural(b.Active, "day"))}
	if !w.IsZero() {
		target := fmt.Sprintf("target %s (%s × %s)", store.FormatSpan(b.Target), plural(b.Workdays, "workday"), store.FormatSpan(w.Target))
		parts = append(parts, st.faint.Render(target), "balance "+st.rating(w.RateBalance(b)).Bold(true).Render(store.FormatDiff(b.Balance)))
	}
	if names := m.holidayNames(); names != "" {
		parts = append(parts, st.holidayText.Render(names))
	}
	return label + " " + strings.Join(parts, st.faint.Render(" · "))
}

// holidayNames lists the public holidays of the loaded days, e.g. "Thu 25
// Weihnachten, Fri 26 Zweiter Weihnachtsfeiertag"; empty without any.
func (m Model) holidayNames() string {
	var names []string
	for _, d := range m.shown.days {
		if d.IsHoliday() {
			names = append(names, d.Day.Format("Mon 02")+" "+d.Holiday)
		}
	}
	return strings.Join(names, ", ")
}

// figureLines are the summary figures of the active days: one line each
// for the first activity, the last activity and the span with their
// median, mean, minimum and maximum. The span figures are coloured by
// their rating against the daily bounds. Without active days the values
// are "-".
func (m Model) figureLines() []string {
	st := m.styles
	sum := store.Summarize(m.shown.days, m.opts.DayStart)
	clock := func(d time.Duration) (string, lipgloss.Style) {
		return store.FormatClock(d, m.opts.DayStart), lipgloss.NewStyle()
	}
	span := func(d time.Duration) (string, lipgloss.Style) {
		return store.FormatSpan(d), st.rating(m.opts.Work.RateSpan(d))
	}
	rows := []struct {
		label  string
		f      store.Figure
		format func(time.Duration) (string, lipgloss.Style)
	}{{"first", sum.First, clock}, {"last", sum.Last, clock}, {"span", sum.Span, span}}
	cols := [][]string{}
	for _, r := range rows {
		vals := []string{st.label.Render(pad(r.label, 5))}
		for i, v := range []time.Duration{r.f.Median, r.f.Mean, r.f.Min, r.f.Max} {
			text, style := "-", lipgloss.NewStyle()
			if sum.Active > 0 {
				text, style = r.format(v)
			}
			vals = append(vals, st.faint.Render([...]string{"median", "mean", "min", "max"}[i])+" "+style.Render(text))
		}
		cols = append(cols, vals)
	}
	// Align the columns across the three lines.
	widths := make([]int, len(cols[0]))
	for _, vals := range cols {
		for i, v := range vals {
			widths[i] = max(widths[i], lipgloss.Width(v))
		}
	}
	out := make([]string, len(cols))
	for j, vals := range cols {
		for i, v := range vals {
			vals[i] = pad(v, widths[i])
		}
		out[j] = strings.TrimRight(strings.Join(vals, "  "), " ")
	}
	return out
}

// plural formats n with the singular or plural noun: "1 day", "3 days".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// countMode names what the shown days count: "human only" or "all events".
func (m Model) countMode() string {
	if m.shown.humanOnly {
		return "human only"
	}
	return "all events"
}

// status is the bottom line: the shown days (the window's, and the lead
// before them) with the duration of their query, the counting mode, the
// public holidays of the window, and the visible rows while they do not
// all fit; "loading…" only while nothing is shown yet.
func (m Model) status() string {
	days := m.shown.days
	switch {
	case m.opts.Loader == nil:
		return "no database"
	case m.err != nil:
		return "error: " + m.err.Error()
	case !m.shown.loaded && m.pending != nil:
		return "loading…"
	case !m.shown.loaded:
		return ""
	}
	s := plural(len(days), "day")
	if n := len(m.shown.before); n > 0 {
		s += fmt.Sprintf(" + %d before", n)
	}
	s += fmt.Sprintf(" · %d ms · %s", m.took.Milliseconds(), m.countMode())
	// The tenant kept is named here too: the switches line may cut it.
	if t := m.shown.scope.tenant; t != "" {
		s += " · tenant " + t
	}
	if h := m.shown.scope.harness; h != "" {
		s += " · harness " + h
	}
	if n := m.opts.Work.Balance(days, time.Time{}).Holidays; n > 0 {
		s += " · " + plural(n, "holiday")
	}
	if n, total := m.rowsAvail(), len(m.shown.before)+len(days); n < total {
		s += fmt.Sprintf(" · rows %d–%d of %d, ↑↓ scroll", m.offset+1, min(m.offset+n, total), total)
	}
	return s
}

// layout is the column widths of the rows for the current data and width,
// with the working time and the styles the rows are drawn with, and the
// project data while the bars are by project.
type layout struct {
	loc         *time.Location
	dayStart    time.Duration
	work        store.WorkHours
	styles      styles
	projects    *projectLayout // nil while the bars are by working hours
	newestTop   bool           // the newest day is the top row (the header says so)
	first, last int            // widths of the clock columns
	diff        bool           // the difference column is shown (there is a target)
	bar         int            // width of the time axis, 0 when there is no room
}

// Fixed columns: "Mon 2006-01-02", the span ("12h34m" at most, right
// aligned), the difference ("+12h34m") and two spaces between every column.
const (
	dateWidth = 14
	spanWidth = 6
	diffWidth = 7
	gap       = 2
)

func (m Model) layout() layout {
	l := layout{loc: m.opts.Location, dayStart: m.opts.DayStart, work: m.opts.Work, styles: m.styles, projects: m.projectLayout(), newestTop: m.newestTop, first: 5, last: 5, diff: !m.opts.Work.IsZero()}
	for _, d := range slices.Concat(m.shown.before, m.shown.days) {
		l.first = max(l.first, len([]rune(d.FirstClock(l.loc))))
		l.last = max(l.last, len([]rune(d.LastClock(l.loc))))
	}
	fixed := 1 + dateWidth + gap + l.first + gap + l.last + gap + spanWidth + gap
	if l.diff {
		fixed += diffWidth + gap
	}
	if bar := m.width - fixed - 1; bar >= MinBarWidth {
		l.bar = bar
	}
	return l
}

// header is the column header with the hour labels of the time axis; the
// day column says which way time runs down the rows: ↓ the newest day at
// the bottom, ↑ at the top.
func (l layout) header() string {
	order := "↓"
	if l.newestTop {
		order = "↑"
	}
	s := pad("day "+order, dateWidth) + "  " + pad("first", l.first) + "  " + pad("last", l.last) + "  " + lpad("span", spanWidth)
	if l.diff {
		s += "  " + lpad("diff", diffWidth)
	}
	if l.bar > 0 {
		s += "  " + l.axis()
	}
	return l.styles.faint.Render(s)
}

// axis labels the time axis every four hours from the day boundary.
func (l layout) axis() string {
	cells := []rune(strings.Repeat(" ", l.bar))
	for i := range 6 {
		t := time.Date(2000, 1, 1, 0, int(l.dayStart.Minutes())+i*4*60, 0, 0, time.UTC)
		label := t.Format("15")
		if t.Minute() != 0 {
			label = t.Format("15:04")
		}
		pos := i * l.bar / 6
		for j, r := range label {
			if pos+j < l.bar {
				cells[pos+j] = r
			}
		}
	}
	return string(cells)
}

// row renders one day: weekday and date, first, last, span, the
// difference to the target and the bar. A day without activity is faint,
// a weekend in the weekend colour, a public holiday in the holiday colour
// with its name on the axis where the bar leaves room, the span and the
// difference of a workday in the colour of their rating. The bar is by
// project while the layout has the project data.
func (l layout) row(d store.Workday) string {
	st := l.styles
	first, last, span, diff := "-", "-", "-", "-"
	if d.Active() {
		first, last, span = d.FirstClock(l.loc), d.LastClock(l.loc), store.FormatSpan(d.Span())
	}
	if v, ok := l.work.Diff(d); ok {
		diff = store.FormatDiff(v)
	}
	date := d.Day.Format("Mon 2006-01-02")
	var text lipgloss.Style
	switch {
	case d.IsHoliday():
		text = st.holidayText
	case !d.Active():
		text = st.faint
	case store.IsWeekend(d.Day):
		text = st.weekendText
	default:
		text = st.rating(l.work.Rate(d))
	}
	switch {
	case d.IsHoliday():
		date = st.holidayText.Render(date)
	case !d.Active():
		date = st.faint.Render(date)
	case store.IsWeekend(d.Day):
		date = st.weekendText.Render(date)
	}
	s := date + "  " + pad(first, l.first) + "  " + pad(last, l.last) + "  " + text.Render(lpad(span, spanWidth))
	if l.diff {
		s += "  " + text.Render(lpad(diff, diffWidth))
	}
	if l.bar > 0 {
		cells := l.cells(d)
		if l.projects != nil {
			s += "  " + l.projects.bar(l, cells, d)
		} else {
			s += "  " + l.renderBar(cells, l.caption(cells, d))
		}
	}
	return s
}

// pad right-pads s with spaces to n cells; lpad left-pads.
func pad(s string, n int) string  { return s + strings.Repeat(" ", max(n-lipgloss.Width(s), 0)) }
func lpad(s string, n int) string { return strings.Repeat(" ", max(n-lipgloss.Width(s), 0)) + s }

// harnessName is the harness the view keeps, "" for all.
func (m Model) harnessName() string {
	if m.harness == 0 || m.harness > len(m.opts.Harnesses) {
		return ""
	}
	return m.opts.Harnesses[m.harness-1]
}

// nextHarness steps the harness filter (all, then every harness) and
// loads again.
func (m Model) nextHarness() (tea.Model, tea.Cmd) {
	m.harness = (m.harness + 1) % (len(m.opts.Harnesses) + 1)
	return m.load()
}

// SetHarnesses replaces the harnesses the filter offers, like SetTenants;
// with fewer than two there is nothing to filter.
func (m Model) SetHarnesses(names []string) (tea.Model, tea.Cmd) {
	cur := m.harnessName()
	m.opts.Harnesses = names
	m.harness = 0
	if len(names) > 1 {
		m.harness = slices.Index(names, cur) + 1
	}
	if cur == "" || m.harness > 0 {
		return m, nil
	}
	return m.load()
}
