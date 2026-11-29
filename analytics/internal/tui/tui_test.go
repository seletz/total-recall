package tui

import (
	"strings"
	"testing"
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
		m.width, m.hosts = 120, tc.hosts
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
