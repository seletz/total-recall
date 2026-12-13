package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// TestTenantDayRevisionsAssignment (#561): over its session, the revision
// of a day rises only for a change that can change the day's working
// time: the tenant or the project of the session (or of its parent, for
// a subagent). A new title or a new end of a session that runs over many
// days raises no other day; a new event raises its own day; a change of
// tenant or project raises every day with events of the session, for the
// old and the new tenant.
func TestTenantDayRevisionsAssignment(t *testing.T) {
	const days = 12
	day := func(i int) time.Time { return time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC) }
	all := func(from, to int) []int {
		var out []int
		for i := from; i <= to; i++ {
			out = append(out, i)
		}
		return out
	}
	longDays := all(0, days-1)
	// The subagent of long has events on days 2, 3 and 4.
	subDays := []int{2, 3, 4}
	both := all(0, days-1)
	exec := func(q string, args ...any) func(t *testing.T, s *Store) {
		return func(t *testing.T, s *Store) {
			t.Helper()
			if _, err := s.db().ExecContext(context.Background(), q, args...); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}
	cases := []struct {
		name   string
		change func(t *testing.T, s *Store)
		// raised are the days whose revision must rise for acme, the old
		// tenant; every other day must keep its revision. moved are the
		// days that must appear for privat, above their acme revision.
		raised []int
		moved  []int
	}{
		{name: "new ai title", change: exec(`UPDATE sessions SET ai_title = 'A new title' WHERE id = 'claude:long'`)},
		{name: "new name", change: exec(`UPDATE sessions SET name = 'Renamed' WHERE id = 'claude:long'`)},
		{name: "new branch and model", change: exec(`UPDATE sessions SET git_branch = 'feat/x', model = 'm2' WHERE id = 'claude:long'`)},
		{name: "tenant review and candidates", change: exec(`UPDATE sessions SET tenant_candidates = '["acme","globex"]' WHERE id = 'claude:long'`)},
		{name: "new event: its day only, the end moves", raised: []int{days - 1}, change: func(t *testing.T, s *Store) {
			at := day(days - 1).Add(15 * time.Hour).Format(time.RFC3339)
			if err := s.WriteBatch(context.Background(), SourceState{}, nil, []model.Event{
				ev("claude:long-new", "claude:long", at, model.ActorHuman, model.KindMessage, "user", "one more"),
			}); err != nil {
				t.Fatal(err)
			}
			if n := countRows(t, s, `SELECT count(*) FROM sessions WHERE id = 'claude:long' AND ended_at = '`+fmt.Sprint(formatTime(ts(at)))+`'`); n != 1 {
				t.Fatal("the session's end did not move")
			}
		}},
		{name: "actor correction: its day only", raised: []int{5}, change: func(t *testing.T, s *Store) {
			if n, err := s.SetEventActors(context.Background(), []ActorChange{{ID: "claude:long-5", Actor: model.ActorPeer}}); err != nil || n != 1 {
				t.Fatalf("SetEventActors = %d, %v", n, err)
			}
		}},
		{name: "tenant changes", raised: longDays, moved: longDays, change: func(t *testing.T, s *Store) {
			if err := s.SetTenant(context.Background(), "claude:long", "privat"); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "tenant source changes", raised: longDays, change: exec(`UPDATE sessions SET tenant_source = 'rule' WHERE id = 'claude:long'`)},
		{name: "cwd changes", raised: both, change: exec(`UPDATE sessions SET cwd = '/w/b' WHERE id = 'claude:long'`)},
		{name: "git root changes", raised: both, change: exec(`UPDATE sessions SET git_root = '/w/b' WHERE id = 'claude:long'`)},
		{name: "remote changes", raised: both, change: exec(`UPDATE sessions SET git_remote_url = 'https://example.com/o/b' WHERE id = 'claude:long'`)},
		{name: "subagent's project of its own", raised: subDays, change: exec(`UPDATE sessions SET cwd = '/w/c' WHERE id = 'claude:sub'`)},
		{name: "subagent's parent changes", raised: subDays, change: exec(`UPDATE sessions SET parent_id = NULL WHERE id = 'claude:sub'`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _ := openTestStore(t)
			seedLongSession(t, s, days)
			revs := func(tenant string) map[time.Time]int64 {
				t.Helper()
				m, err := s.TenantDayRevisions(context.Background(), tenant, day(0), day(days), time.UTC, 0)
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			before, privatBefore := revs("acme"), revs("privat")
			if len(before) != days || len(privatBefore) != 0 {
				t.Fatalf("before: acme %d days, privat %d, want %d and 0", len(before), len(privatBefore), days)
			}
			c.change(t, s)
			after, privat := revs("acme"), revs("privat")
			raised := map[int]bool{}
			for _, i := range c.raised {
				raised[i] = true
			}
			for i := range days {
				d := day(i)
				switch got, was := after[d], before[d]; {
				case raised[i] && got <= was:
					t.Errorf("acme %s: revision %d, want more than %d", d.Format("2006-01-02"), got, was)
				case !raised[i] && got != was:
					t.Errorf("acme %s: revision %d -> %d, want it unchanged", d.Format("2006-01-02"), was, got)
				}
			}
			moved := map[int]bool{}
			for _, i := range c.moved {
				moved[i] = true
			}
			for i := range days {
				d := day(i)
				if got := privat[d]; moved[i] && got <= before[d] {
					t.Errorf("privat %s: revision %d, want more than %d", d.Format("2006-01-02"), got, before[d])
				} else if !moved[i] && got != 0 {
					t.Errorf("privat %s: revision %d, want none", d.Format("2006-01-02"), got)
				}
			}
		})
	}
}

// seedLongSession writes a session of tenant acme with an own message at
// 10:00 UTC on each of days days from 2026-01-01 (claude:long-0, ...), a
// subagent of it (claude:sub, the parent's project) with messages on days
// 2 to 4, and a session of tenant globex on the first day.
func seedLongSession(t *testing.T, s *Store, days int) {
	t.Helper()
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, days-1)
	sessions := []model.Session{
		{ID: "claude:long", Harness: "claude", NativeID: "long", Cwd: "/w/a", GitRoot: "/w/a", GitRemoteURL: "https://example.com/o/a",
			GitBranch: "main", Model: "m1", AITitle: "Long work", StartedAt: start, EndedAt: end},
		{ID: "claude:sub", Harness: "claude", NativeID: "sub", ParentID: "claude:long", StartedAt: start.AddDate(0, 0, 2), EndedAt: start.AddDate(0, 0, 4)},
		{ID: "claude:other", Harness: "claude", NativeID: "other", Cwd: "/w/o", StartedAt: start, EndedAt: start},
	}
	var evs []model.Event
	for i := range days {
		at := start.AddDate(0, 0, i).Format(time.RFC3339)
		evs = append(evs, ev(fmt.Sprintf("claude:long-%d", i), "claude:long", at, model.ActorHuman, model.KindMessage, "user", "work"))
	}
	for i := 2; i <= 4; i++ {
		at := start.AddDate(0, 0, i).Add(time.Minute).Format(time.RFC3339)
		evs = append(evs, ev(fmt.Sprintf("claude:sub-%d", i), "claude:sub", at, model.ActorHuman, model.KindMessage, "user", "sub"))
	}
	evs = append(evs, ev("claude:other-0", "claude:other", start.Add(time.Hour).Format(time.RFC3339), model.ActorHuman, model.KindMessage, "user", "other"))
	if err := s.WriteBatch(context.Background(), SourceState{}, sessions, evs); err != nil {
		t.Fatal(err)
	}
	for id, tenant := range map[string]string{"claude:long": "acme", "claude:sub": "acme", "claude:other": "globex"} {
		if err := s.SetTenant(context.Background(), id, tenant); err != nil {
			t.Fatal(err)
		}
	}
}
