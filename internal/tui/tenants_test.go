package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
	"github.com/seletz/total-recall/internal/worktime"
)

// tenantApp starts the app on the demo archive (with tenants since #537)
// in view start, sized like the test terminal.
func tenantApp(t *testing.T, start, query string) App {
	t.Helper()
	st, _ := fixturedb.Demo(t)
	app, err := New(Options{Store: st, Start: start, Query: query, Location: demo.Location, Now: func() time.Time { return demo.Now },
		DayStart: 4 * time.Hour, BlockGap: 30 * time.Minute, Worktime: worktime.Settings{MaxGap: 20 * time.Minute, MinCredit: 2 * time.Minute, Grid: 15 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	return tuitest.Drive(t, app, tea.WindowSizeMsg{Width: 140, Height: 40}).(App)
}

func press(t *testing.T, a App, keys ...string) App {
	t.Helper()
	return tuitest.Drive(t, a, tuitest.Keys(keys...)...).(App)
}

func wantFrame(t *testing.T, a App, wants ...string) {
	t.Helper()
	frame := tuitest.Frame(a)
	for _, w := range wants {
		if !strings.Contains(frame, w) {
			t.Errorf("frame lacks %q:\n%s", w, frame)
		}
	}
}

// TestTenantViews (#540): on an archive with tenants the stats offer the
// tenant dimension (t) and the tenant filter (T), the search its tenant
// filter (T) with the tenant in the session hits and the session header,
// the activity view its tenant filter (T), which the day view takes over.
func TestTenantViews(t *testing.T) {
	t.Run("stats", func(t *testing.T) {
		a := tenantApp(t, ViewStats, "")
		wantFrame(t, a, "tenant: *")
		a = press(t, a, "t")
		wantFrame(t, a, "[tenant]", "acme", "globex", "(review)")
		a = press(t, a, "p", "T")
		wantFrame(t, a, "tenant: [acme]")
	})
	t.Run("search", func(t *testing.T) {
		a := tenantApp(t, ViewSearch, "Streaming")
		wantFrame(t, a, "tenant: *")
		a = press(t, a, "tab", "s", "e", "T")
		wantFrame(t, a, "tenant: acme", "tenant acme")
		frame := tuitest.Frame(a)
		if strings.Contains(frame, "tenant globex") || strings.Contains(frame, "tenant privat") {
			t.Errorf("a hit of another tenant with the filter on acme:\n%s", frame)
		}
		a = press(t, a, "enter")
		if !a.showDetail {
			t.Fatal("enter opened no session")
		}
		wantFrame(t, a, "tenant acme")
	})
	t.Run("activity and day", func(t *testing.T) {
		a := tenantApp(t, ViewActivity, "")
		wantFrame(t, a, "tenant: *")
		a = press(t, a, "T")
		wantFrame(t, a, "tenant: [acme]")
		a = press(t, a, "enter")
		if !a.showDay {
			t.Fatal("enter opened no day")
		}
		wantFrame(t, a, "tenant acme")
	})
}

// TestTenantsAfterReload: the tenants are read again on a reload, so the
// first assignment shows without a restart; an archive without tenants
// shows none.
func TestTenantsAfterReload(t *testing.T) {
	st, _ := fixturedb.Small(t)
	app, err := New(Options{Store: st, Start: ViewStats, Location: time.UTC, Now: tuitest.Clock})
	if err != nil {
		t.Fatal(err)
	}
	a := tuitest.Drive(t, app, tea.WindowSizeMsg{Width: 140, Height: 40}).(App)
	if strings.Contains(tuitest.Frame(a), "tenant") {
		t.Fatalf("tenant shown without tenants:\n%s", tuitest.Frame(a))
	}
	a = tuitest.Send(t, a, tenantsMsg{names: []string{"acme"}}).(App)
	wantFrame(t, a, "tenant: *")
	a = press(t, a, "T")
	wantFrame(t, a, "tenant: [acme]")
	a = tuitest.Send(t, a, tenantsMsg{}).(App)
	if strings.Contains(tuitest.Frame(a), "tenant") {
		t.Errorf("tenant shown after the tenants went:\n%s", tuitest.Frame(a))
	}
}
