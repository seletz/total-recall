package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// poolApp starts the app on the small central archive of a pool.
func poolApp(t *testing.T, start, query string) *teatest.TestModel {
	t.Helper()
	st, _ := fixturedb.Pool(t)
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	app, err := New(Options{Store: st, Start: start, Query: query, Location: time.UTC, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	return tuitest.New(t, app)
}

// waitAll waits until the output since the last wait holds every string
// of wants.
func waitAll(t *testing.T, tm *teatest.TestModel, wants ...string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
		for _, w := range wants {
			if !bytes.Contains(out, []byte(w)) {
				return false
			}
		}
		return true
	}, teatest.WithDuration(tuitest.Timeout), teatest.WithCheckInterval(10*time.Millisecond))
}

// TestPoolViews: on a central archive of a pool the views offer the host:
// stats by host (key and switch), the host filter of the search (its
// segment and key) with the session header naming the host, and the host
// filter of the activity view.
func TestPoolViews(t *testing.T) {
	t.Run("stats by host", func(t *testing.T) {
		tm := poolApp(t, ViewStats, "")
		tuitest.WaitFor(t, tm, "host")
		tuitest.Press(tm, "o")
		// The switch shows before the reload by host is in.
		waitAll(t, tm, "[host]", "host-a", "host-b")
		frame := tuitest.Frame(tuitest.Final(t, tm).(App))
		for _, want := range []string{"[host]", "host-a", "host-b"} {
			if !strings.Contains(frame, want) {
				t.Errorf("frame lacks %q:\n%s", want, frame)
			}
		}
	})
	t.Run("search by host", func(t *testing.T) {
		tm := poolApp(t, ViewSearch, "pool words")
		tuitest.WaitFor(t, tm, "host: *")
		tuitest.Press(tm, "tab")
		tuitest.Press(tm, "H")
		// Wait for the reloaded hits, not just the segment: an enter
		// during the reload opens nothing.
		waitAll(t, tm, "host: host-a", "2 hits")
		tuitest.Press(tm, "enter")
		tuitest.WaitFor(t, tm, "host host-a")
		frame := tuitest.Frame(tuitest.Final(t, tm).(App))
		if strings.Contains(frame, "from host-b") {
			t.Errorf("a hit of host-b with the filter on host-a:\n%s", frame)
		}
	})
	t.Run("activity by host", func(t *testing.T) {
		tm := poolApp(t, ViewActivity, "")
		tuitest.WaitFor(t, tm, "host: *")
		tuitest.Press(tm, "H")
		tuitest.WaitFor(t, tm, "[host-a]")
		_ = tuitest.Final(t, tm)
	})
}

// TestNoHostWithoutPool: an archive of one host shows no host anywhere.
func TestNoHostWithoutPool(t *testing.T) {
	st, _ := fixturedb.Small(t)
	for _, start := range []string{ViewStats, ViewSearch, ViewActivity} {
		app, err := New(Options{Store: st, Start: start, Query: "list", Location: time.UTC, Now: tuitest.Clock})
		if err != nil {
			t.Fatal(err)
		}
		tm := tuitest.New(t, app)
		frame := tuitest.Frame(tuitest.Final(t, tm).(App))
		if strings.Contains(frame, "host") {
			t.Errorf("%s: host shown on a one-host archive:\n%s", start, frame)
		}
	}
}
