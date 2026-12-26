package stats

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/testfixture"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// TestHarnessKeepsWindow (#603): at the width of the screenshots a kept
// harness must not cut the window; the tenant filter set to all gives way.
func TestHarnessKeepsWindow(t *testing.T) {
	st, _ := fixturedb.Activity(t)
	m := New(Options{Loader: st, Now: clock, Location: testfixture.ActivityLocation, Home: home,
		Tenants: []string{"acme"}, Harnesses: []string{"claude", "opencode"}})
	m = tuitest.Drive(t, m, tea.WindowSizeMsg{Width: 120, Height: bodySize.Height}).(Model)
	m = tuitest.Send(t, m, tuitest.Key("C")).(Model)
	m = tuitest.Send(t, m, tuitest.Key("C")).(Model)
	line, _, _ := m.switches()
	if f := ansi.Strip(line); !strings.Contains(f, "harness: [opencode]") || !strings.Contains(f, m.window.String()) || strings.Contains(f, "tenant: *") {
		t.Errorf("switches: %q", f)
	}
}
