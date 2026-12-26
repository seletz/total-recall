package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// TestHarnessViews (#603): on an archive with several harnesses the
// search, the stats and the activity view have a harness filter (C or a
// click on its value), which the day view takes over.
func TestHarnessViews(t *testing.T) {
	t.Run("stats", func(t *testing.T) {
		a := tenantApp(t, ViewStats, "")
		a = tuitest.Drive(t, a, tea.WindowSizeMsg{Width: 180, Height: 40}).(App)
		wantFrame(t, a, "harness: *")
		a = press(t, a, "C")
		wantFrame(t, a, "harness: [claude]", "harness claude")
		a = click(t, a, "[claude]")
		wantFrame(t, a, "harness: [claude-ai]")
	})
	t.Run("search", func(t *testing.T) {
		a := tenantApp(t, ViewSearch, "Streaming")
		a = tuitest.Drive(t, a, tea.WindowSizeMsg{Width: 180, Height: 40}).(App)
		wantFrame(t, a, "harness: *")
		a = press(t, a, "tab", "C")
		wantFrame(t, a, "harness: claude")
		a = click(t, a, "harness: claude")
		wantFrame(t, a, "harness: claude-ai")
	})
	t.Run("activity and day", func(t *testing.T) {
		a := tenantApp(t, ViewActivity, "")
		a = tuitest.Drive(t, a, tea.WindowSizeMsg{Width: 180, Height: 40}).(App)
		wantFrame(t, a, "harness: *")
		a = press(t, a, "C")
		wantFrame(t, a, "harness: [claude]")
		a = click(t, a, "[claude]")
		wantFrame(t, a, "harness: [claude-ai]")
		a = press(t, a, "C", "C", "C", "C", "C", "C", "enter")
		if !a.showDay {
			t.Fatal("enter opened no day")
		}
		wantFrame(t, a, "harness claude")
	})
}

// click left-clicks on the first occurrence of text in the frame.
func click(t *testing.T, a App, text string) App {
	t.Helper()
	for y, l := range strings.Split(tuitest.Frame(a), "\n") {
		if i := strings.Index(l, text); i >= 0 {
			return tuitest.Drive(t, a, tea.MouseClickMsg{X: len([]rune(l[:i])), Y: y, Button: tea.MouseLeft}).(App)
		}
	}
	t.Fatalf("no %q in the frame:\n%s", text, tuitest.Frame(a))
	return a
}

// TestOneHarnessNoFilter: with the sessions of one harness there is
// nothing to filter; the filter shows once a reload finds a second one.
func TestOneHarnessNoFilter(t *testing.T) {
	st, _ := fixturedb.Small(t)
	app, err := New(Options{Store: st, Start: ViewStats, Location: time.UTC, Now: tuitest.Clock})
	if err != nil {
		t.Fatal(err)
	}
	a := tuitest.Drive(t, app, tea.WindowSizeMsg{Width: 180, Height: 40}).(App)
	a = press(t, a, "C")
	if strings.Contains(tuitest.Frame(a), "harness") {
		t.Fatalf("harness filter with one harness:\n%s", tuitest.Frame(a))
	}
	a = tuitest.Send(t, a, harnessesMsg{names: []string{"claude", "vibe"}}).(App)
	wantFrame(t, a, "harness: *")
	a = press(t, a, "C")
	wantFrame(t, a, "harness: [claude]")
	a = tuitest.Send(t, a, harnessesMsg{names: []string{"claude"}}).(App)
	if strings.Contains(tuitest.Frame(a), "harness") {
		t.Errorf("harness filter after the second harness went:\n%s", tuitest.Frame(a))
	}
}
