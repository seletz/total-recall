package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/analytics/internal/report"
)

// TestHeaderCountsHosts: the header says "1 host", "2 hosts".
func TestHeaderCountsHosts(t *testing.T) {
	for _, tc := range []struct {
		hosts []string
		want  string
	}{
		{nil, " · 0 hosts · "},
		{[]string{"host-a"}, " · 1 host · "},
		{[]string{"host-a", "host-b"}, " · 2 hosts · "},
	} {
		m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC"})
		m.width, m.hosts, m.loading = 120, tc.hosts, false
		if got := m.header(); !strings.Contains(got, tc.want) {
			t.Errorf("%d hosts: header %q lacks %q", len(tc.hosts), got, tc.want)
		}
	}
}

// TestShowRowNamesRawHours: the show row names the work time as the chart
// and the table do (raw hours); Options.Metric keeps the name hours.
func TestShowRowNamesRawHours(t *testing.T) {
	m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC", Metric: "hours"})
	m.width = 120
	show := m.controls()[0].text
	if !strings.Contains(show, "raw hours") {
		t.Errorf("show row %q lacks raw hours", show)
	}
	if got := metrics[m.metric].name; got != "hours" {
		t.Errorf("Metric hours chose %q", got)
	}
}

// TestHeaderNamesPending: the header says what the next build would load
// (new events, changed sessions) with the build hint; nothing when the
// database is current or the counts are unknown.
func TestHeaderNamesPending(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pending *Pending
		want    []string
		not     []string
	}{
		{name: "unknown", pending: nil, not: []string{"build", "new events", "changed"}},
		{name: "current", pending: &Pending{}, not: []string{"build", "new events", "changed"}},
		{name: "new events", pending: &Pending{Events: 12}, want: []string{"12 new events", "B build"}, not: []string{"changed"}},
		{name: "changed", pending: &Pending{Changed: 102}, want: []string{"102 sessions changed", "B build"}, not: []string{"new events"}},
		{name: "both", pending: &Pending{Events: 1, Changed: 1}, want: []string{"1 new event, 1 session changed", "B build"}},
		{name: "new pool copy", pending: &Pending{NewCopies: 1}, want: []string{"1 new pool copy", "B build"}, not: []string{"new event", "changed"}},
		{name: "all", pending: &Pending{Events: 2, Changed: 3, NewCopies: 2}, want: []string{"2 new events, 3 sessions changed, 2 new pool copies", "B build"}},
	} {
		m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC", Build: func(context.Context) (string, error) { return "", nil }})
		m.width, m.hosts = 160, []string{"host-a"}
		if tc.pending != nil {
			m, _ = updated(t, m, pendingMsg{pending: *tc.pending})
		}
		h := m.header()
		for _, w := range tc.want {
			if !strings.Contains(h, w) {
				t.Errorf("%s: header %q lacks %q", tc.name, h, w)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(h, w) {
				t.Errorf("%s: header %q has %q", tc.name, h, w)
			}
		}
	}
}

// TestBuildFromTheHeader: B and a click on the hint run the build, then
// the view reloads and asks again what is pending.
func TestBuildFromTheHeader(t *testing.T) {
	for _, how := range []string{"key", "click"} {
		builds, pendingCalls := 0, 0
		left := Pending{Changed: 102}
		m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC",
			Load: func(context.Context, func(report.Querier) error) error { return nil },
			Pending: func(context.Context) (Pending, error) {
				pendingCalls++
				return left, nil
			},
			Build: func(context.Context) (string, error) {
				builds++
				left = Pending{}
				return "batch 3 (incremental), 102 sessions changed", nil
			},
		})
		m.width, m.height, m.hosts = 160, 36, []string{"host-a"}
		m, _ = updated(t, m, pendingMsg{pending: left})
		var msg tea.Msg = tea.KeyPressMsg{Code: 'B', Text: "B"}
		if how == "click" {
			x := strings.Index(ansi.Strip(m.header()), "B build")
			if x < 0 {
				t.Fatalf("no hint in %q", m.header())
			}
			msg = tea.MouseClickMsg{X: ansi.StringWidth(ansi.Strip(m.header())[:x]), Y: rowHeader, Button: tea.MouseLeft}
		}
		m, cmd := updated(t, m, msg)
		if !strings.Contains(m.header(), "building") {
			t.Errorf("%s: header while building %q", how, m.header())
		}
		m = drain(t, m, cmd)
		if builds != 1 || pendingCalls == 0 {
			t.Errorf("%s: %d builds, %d pending reads", how, builds, pendingCalls)
		}
		if h := m.header(); strings.Contains(h, "B build") || !strings.Contains(h, "batch 3 (incremental)") {
			t.Errorf("%s: header after the build %q", how, h)
		}
	}
}

// TestNoBuildWithoutBuilder: without Options.Build the hint names the
// command instead, and B does nothing.
func TestNoBuildWithoutBuilder(t *testing.T) {
	m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC"})
	m.width, m.hosts = 160, []string{"host-a"}
	m, _ = updated(t, m, pendingMsg{pending: Pending{Events: 3}})
	if h := m.header(); !strings.Contains(h, "(run total-recall-analytics build)") || strings.Contains(h, "B build") {
		t.Errorf("header %q", h)
	}
	if _, cmd := updated(t, m, tea.KeyPressMsg{Code: 'B', Text: "B"}); cmd != nil {
		t.Error("B without a builder returned a command")
	}
}

func updated(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	n, cmd := m.Update(msg)
	return n.(Model), cmd
}

// drain runs cmd and every command after it.
func drain(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for range 50 {
		if cmd == nil {
			return m
		}
		switch msg := cmd().(type) {
		case nil:
			return m
		case tea.BatchMsg:
			for _, c := range msg {
				m = drain(t, m, c)
			}
			return m
		default:
			m, cmd = updated(t, m, msg)
		}
	}
	t.Fatal("commands do not end")
	return m
}

// TestStartsLoading: before the first load the view says it is loading,
// not that the database has no data or no hosts.
func TestStartsLoading(t *testing.T) {
	m := New(Options{Path: "/x/analytics.duckdb", TZ: "UTC"})
	m.width, m.height = 160, 36
	v := ansi.Strip(m.View().Content)
	for _, w := range []string{"loading…"} {
		if !strings.Contains(v, w) {
			t.Errorf("view lacks %q:\n%s", w, v)
		}
	}
	for _, w := range []string{"no data", "0 hosts"} {
		if strings.Contains(v, w) {
			t.Errorf("view has %q before loading:\n%s", w, v)
		}
	}
	m, _ = updated(t, m, loadedMsg{})
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "no data") || !strings.Contains(v, "0 hosts") {
		t.Errorf("after an empty load the view lacks no data / 0 hosts:\n%s", v)
	}
}
