package serve

import (
	"net/http"
	"regexp"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/worktime"
)

// MaxWorktimeDays is the longest range of one /v1/worktime request.
const MaxWorktimeDays = 92

// tenantName is the syntax of a tenant name (config [[tenant]] name).
var tenantName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Worktime is the answer of GET /v1/worktime: the working time of one
// tenant's sessions, computed as stats --worktime --tenant does (the
// own messages of the tenant's sessions alone, credited and rounded under
// the configured [worktime] settings).
type Worktime struct {
	Tenant string `json:"tenant"`
	// From and To are the first and last day (YYYY-MM-DD, local).
	From string `json:"from"`
	To   string `json:"to"`
	// Timezone and DayStart count the days.
	Timezone string `json:"timezone"`
	DayStart string `json:"day_start"`
	// GridSeconds and Rounding (up, down, nearest) round the time,
	// RoundingScope says what is rounded (category or project).
	GridSeconds   int    `json:"grid_seconds"`
	Rounding      string `json:"rounding"`
	RoundingScope string `json:"rounding_scope"`
	// Revision is the archive's change counter, read before everything
	// else.
	Revision int64 `json:"revision"`
	// Days are all days of the range in order, days without time with
	// zeros and no projects.
	Days []WorktimeDay `json:"days"`
	// RawSeconds and RoundedSeconds sum the days.
	RawSeconds     int `json:"raw_seconds"`
	RoundedSeconds int `json:"rounded_seconds"`
}

// WorktimeDay is one day of /v1/worktime.
type WorktimeDay struct {
	Day string `json:"day"`
	// RawSeconds is the credited time, RoundedSeconds the time to book:
	// the same as the day of stats --worktime --tenant.
	RawSeconds     int `json:"raw_seconds"`
	RoundedSeconds int `json:"rounded_seconds"`
	// Revision is the highest revision of what the day of the tenant is
	// computed from (store.TenantDayRevisions); 0 for a day without any.
	// A reader that saw a lower one reads the day again.
	Revision int64             `json:"revision"`
	Projects []WorktimeProject `json:"projects"`
}

// WorktimeProject is one project of a day. Its raw_seconds add up to the
// day's; its rounded_seconds round the project alone and add up to the
// day's only with rounding_scope project.
type WorktimeProject struct {
	// Project is the name, as stats --by project shows it.
	Project string `json:"project"`
	// ProjectKey identifies the project: the name of the [[project]]
	// definition that matches, else RepoPath. ProjectSource says which:
	// rule, git_root or cwd. A definition over several roots is one
	// project, as in stats --by project.
	ProjectKey    string `json:"project_key"`
	ProjectSource string `json:"project_source"`
	// RepoPath is the git root, else the working directory of the
	// project; null for a definition (project_source rule), which may
	// span several. RepoPaths lists the git roots or working directories
	// that contributed time on the day, sorted: exactly one (RepoPath)
	// for git_root and cwd.
	RepoPath       *string  `json:"repo_path"`
	RepoPaths      []string `json:"repo_paths"`
	Sessions       int      `json:"sessions"`
	RawSeconds     int      `json:"raw_seconds"`
	RoundedSeconds int      `json:"rounded_seconds"`
}

// worktimeRange parses tenant, from and to of a request: from and to are
// days (YYYY-MM-DD), from not after to, at most MaxWorktimeDays.
func (s *Server) worktimeRange(r *http.Request) (tenant string, from, to time.Time, err error) {
	q := r.URL.Query()
	tenant = q.Get("tenant")
	if tenant == "" || !tenantName.MatchString(tenant) {
		return "", from, to, errorf(KindUsage, "tenant: want a tenant name (letters, digits, '.', '_', '-')")
	}
	loc := s.o.Location
	if loc == nil {
		loc = time.UTC
	}
	day := func(name string) (time.Time, error) {
		v := q.Get(name)
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return t, errorf(KindUsage, "%s: want a day YYYY-MM-DD, got %q", name, v)
		}
		return t, nil
	}
	if from, err = day("from"); err != nil {
		return
	}
	if to, err = day("to"); err != nil {
		return
	}
	switch n := int(to.Sub(from).Hours()/24+0.5) + 1; {
	case to.Before(from):
		err = errorf(KindUsage, "to (%s) is before from (%s)", q.Get("to"), q.Get("from"))
	case n > MaxWorktimeDays:
		err = errorf(KindUsage, "%d days from %s to %s; at most %d per request", n, q.Get("from"), q.Get("to"), MaxWorktimeDays)
	}
	return
}

func (s *Server) worktime(r *http.Request) (any, error) {
	if s.o.Worktime == nil {
		return nil, errorf(KindNotFound, "no working time in this server")
	}
	// Any valid name, configured or not: a tenant dropped from the config,
	// or one without sessions, has days with zeros (like /v1/changes).
	tenant, from, to, err := s.worktimeRange(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	rev, err := s.o.Store.Revision(ctx)
	if err != nil {
		return nil, err
	}
	loc := from.Location()
	since := store.DayBoundary(from, s.o.DayStartOffset)
	until := store.DayBoundary(to.AddDate(0, 0, 1), s.o.DayStartOffset)
	revs, err := s.o.Store.TenantDayRevisions(ctx, tenant, since, until, loc, s.o.DayStartOffset)
	if err != nil {
		return nil, err
	}
	// By date: time.Time keys would also compare the location.
	byDay := make(map[string]int64, len(revs))
	for d, v := range revs {
		byDay[d.Format("2006-01-02")] = v
	}
	rep, settings, err := s.o.Worktime(ctx, tenant, since, until)
	if err != nil {
		return nil, err
	}
	out := Worktime{Tenant: tenant, From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Timezone: s.o.Timezone, DayStart: s.o.DayStart,
		GridSeconds: int(settings.Grid.Seconds()), Rounding: settings.Rounding.String(), RoundingScope: settings.Scope.String(),
		Revision: rev.Revision, Days: make([]WorktimeDay, 0, len(rep.Days))}
	for _, d := range rep.Days {
		wd := WorktimeDay{Day: d.Day.Format("2006-01-02"), RawSeconds: int(d.Raw.Seconds()), RoundedSeconds: int(d.Rounded.Seconds()),
			Revision: byDay[d.Day.Format("2006-01-02")], Projects: []WorktimeProject{}}
		for _, c := range d.Categories {
			for _, p := range c.Projects {
				n := 0
				for _, ss := range c.Sessions {
					if ss.Project == p.Key {
						n++
					}
				}
				roots := append([]string{}, p.Roots...)
				var repo *string
				if p.Source == worktime.SourceGitRoot || p.Source == worktime.SourceCwd {
					roots = []string{p.Key}
					repo = &roots[0]
				}
				wd.Projects = append(wd.Projects, WorktimeProject{Project: p.Name, ProjectKey: p.Key, ProjectSource: p.Source,
					RepoPath: repo, RepoPaths: roots, Sessions: n,
					RawSeconds: int(p.Raw.Seconds()), RoundedSeconds: int(p.Rounded.Seconds())})
			}
		}
		out.Days = append(out.Days, wd)
		out.RawSeconds += wd.RawSeconds
		out.RoundedSeconds += wd.RoundedSeconds
	}
	return out, nil
}
