package store

import (
	"slices"
	"testing"
	"time"
)

// TestHarnesses: the harnesses of the archive's sessions, sorted.
func TestHarnesses(t *testing.T) {
	s, _ := openTestStore(t)
	got, err := s.Harnesses(ctx)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty archive: %v, %v", got, err)
	}
	seedActivity(t, s)
	got, err = s.Harnesses(ctx)
	if err != nil || !slices.Equal(got, []string{"claude", "other"}) {
		t.Errorf("harnesses = %v, %v", got, err)
	}
}

// TestHarnessFilter: every aggregation keeps the sessions of one harness
// alone. seedActivity has one session of harness "other" with one human
// and four agent events on 2026-10-15; claude has three human events.
func TestHarnessFilter(t *testing.T) {
	s, _ := openTestStore(t)
	seedActivity(t, s)
	loc := berlin(t)
	tests := []struct {
		harness      string
		human, agent int
	}{
		{"", 4, 7},
		{"claude", 3, 3},
		{"other", 1, 4},
		{"none", 0, 0},
	}
	for _, tt := range tests {
		t.Run("harness="+tt.harness, func(t *testing.T) {
			check := func(what string, human, agent int) {
				t.Helper()
				if human != tt.human || agent != tt.agent {
					t.Errorf("%s: human %d agent %d, want %d and %d", what, human, agent, tt.human, tt.agent)
				}
			}
			st, err := s.Stats(ctx, StatsFilter{Location: loc, Harness: tt.harness})
			if err != nil {
				t.Fatal(err)
			}
			check("stats", st.Total.Human, st.Total.Agent)
			as, err := s.ActivitySeries(ctx, ActivityFilter{Location: loc, Period: PeriodMonth, Dimension: DimProject, Harness: tt.harness})
			if err != nil {
				t.Fatal(err)
			}
			human, agent := 0, 0
			for _, b := range as.Buckets {
				for _, c := range b.Cells {
					human, agent = human+c.Human, agent+c.Agent
				}
			}
			check("series", human, agent)
			days, err := s.ProjectDays(ctx, WorkdayFilter{Location: loc, Harness: tt.harness})
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, d := range days {
				for _, c := range d.Projects {
					n += c.Events
				}
			}
			if n != tt.human+tt.agent {
				t.Errorf("project days: %d events, want %d", n, tt.human+tt.agent)
			}
			wd, err := s.Workday(ctx, WorkdayFilter{Location: loc, Harness: tt.harness, BlockGap: time.Hour})
			if err != nil {
				t.Fatal(err)
			}
			human, agent = 0, 0
			for _, d := range wd {
				human, agent = human+d.Human, agent+d.Agent
			}
			check("workday", human, agent)
			hs, err := s.HumanEvents(ctx, HumanEventsFilter{Harness: tt.harness})
			if err != nil {
				t.Fatal(err)
			}
			if len(hs) != tt.human {
				t.Errorf("human events: %d, want %d", len(hs), tt.human)
			}
		})
	}
}
