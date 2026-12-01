package store

import (
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// centralWithHosts builds a central archive whose own host is "central"
// (one session ingested here) with the archives of host-a and host-b
// delivered into it.
func centralWithHosts(t *testing.T) *Store {
	t.Helper()
	central, _ := openTestStore(t, WithHost("central"))
	if err := central.WriteBatch(ctx, SourceState{}, nil,
		[]model.Event{ev("claude:own-e1", "claude:own", "2026-10-01T07:00:00Z", model.ActorHuman, model.KindMessage, "user", "hello own")}); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"a", "b"} {
		host, _ := openTestStore(t)
		fillHost(t, host, h)
		deliver(t, host, central, "host-"+h, SyncState{}, 0)
	}
	return central
}

// TestReadByHost: --host keeps the sessions, search hits, timeline
// events and statistics of one host; a session ingested here belongs to
// the archive's own host; the hosts add up to the whole archive.
func TestReadByHost(t *testing.T) {
	c := centralWithHosts(t)
	all, err := c.Sessions(ctx, SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	hosts := map[string]int{}
	for _, s := range all {
		hosts[s.Host]++
	}
	if len(hosts) != 3 || hosts["central"] != 1 || hosts["host-a"] != 2 || hosts["host-b"] != 2 {
		t.Errorf("hosts of the sessions = %v", hosts)
	}
	total, err := c.Stats(ctx, StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var sum Activity
	searchSum, timelineSum := 0, 0
	for _, h := range []string{"central", "host-a", "host-b"} {
		ss, err := c.Sessions(ctx, SessionFilter{Host: h})
		if err != nil || len(ss) != hosts[h] {
			t.Errorf("%s: %d sessions, %v", h, len(ss), err)
		}
		for _, s := range ss {
			if s.Host != h {
				t.Errorf("%s: session %s of host %s", h, s.ID, s.Host)
			}
		}
		st, err := c.Stats(ctx, StatsFilter{Host: h})
		if err != nil {
			t.Fatal(err)
		}
		sum.Sessions += st.Total.Sessions
		sum.Human += st.Total.Human
		sum.Agent += st.Total.Agent
		hits, err := c.Search(ctx, "hello", SearchFilter{SessionFilter: SessionFilter{Host: h}})
		if err != nil {
			t.Fatal(err)
		}
		searchSum += len(hits)
		tl, err := c.Timeline(ctx, TimelineFilter{SessionFilter: SessionFilter{Host: h}, AllKinds: true})
		if err != nil {
			t.Fatal(err)
		}
		timelineSum += len(tl)
	}
	if sum != total.Total {
		t.Errorf("hosts add up to %+v, archive %+v", sum, total.Total)
	}
	if hits, _ := c.Search(ctx, "hello", SearchFilter{}); len(hits) != searchSum || searchSum != 3 {
		t.Errorf("search: hosts %d, archive %d", searchSum, len(hits))
	}
	if tl, _ := c.Timeline(ctx, TimelineFilter{AllKinds: true}); len(tl) != timelineSum || timelineSum != 7 {
		t.Errorf("timeline: hosts %d, archive %d", timelineSum, len(tl))
	}
}

// TestActivityByHost: stats --by host splits the activity by host, and
// the cells add up to the totals.
func TestActivityByHost(t *testing.T) {
	c := centralWithHosts(t)
	f := ActivityFilter{Period: PeriodMonth, Dimension: DimHost, Location: time.UTC}
	series, err := c.ActivitySeries(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Keys) != 3 {
		t.Fatalf("keys = %v", series.Keys)
	}
	var cells Activity
	for _, b := range series.Buckets {
		for _, cl := range b.Cells {
			cells.Human += cl.Human
			cells.Agent += cl.Agent
		}
	}
	total, _ := c.Stats(ctx, StatsFilter{})
	if cells.Human != total.Total.Human || cells.Agent != total.Total.Agent {
		t.Errorf("cells %+v, total %+v", cells, total.Total)
	}
	one, err := c.ActivitySeries(ctx, ActivityFilter{Period: PeriodMonth, Dimension: DimHost, Location: time.UTC, Host: "host-a"})
	if err != nil || len(one.Keys) != 1 || one.Keys[0] != "host-a" {
		t.Errorf("host-a only = %v, %v", one.Keys, err)
	}
	if d, err := ParseDimension("host"); err != nil || d != DimHost || d.String() != "host" {
		t.Errorf("ParseDimension(host) = %v, %v", d, err)
	}
}

// TestWorkdayByHost: the activity per day of the hosts adds up to the
// archive's, event by event.
func TestWorkdayByHost(t *testing.T) {
	c := centralWithHosts(t)
	count := func(f WorkdayFilter) (events, projectEvents int) {
		days, err := c.Workday(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range days {
			events += d.Human + d.Agent
		}
		pd, err := c.ProjectDays(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range pd {
			for _, p := range d.Projects {
				projectEvents += p.Events
			}
		}
		return events, projectEvents
	}
	all, allP := count(WorkdayFilter{})
	sum, sumP := 0, 0
	for _, h := range []string{"central", "host-a", "host-b"} {
		e, p := count(WorkdayFilter{Host: h})
		sum, sumP = sum+e, sumP+p
	}
	if all == 0 || sum != all || sumP != allP {
		t.Errorf("workday events: hosts %d/%d, archive %d/%d", sum, sumP, all, allP)
	}
}
