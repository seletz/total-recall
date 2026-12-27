package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// TestFooterAlwaysShowsHelpAndQuit: at 100 columns no view cuts its
// footer before "? help" and "q quit"; while a view takes text input both
// are typed, and ctrl+c is what quits.
func TestFooterAlwaysShowsHelpAndQuit(t *testing.T) {
	st, path := fixturedb.Demo(t)
	cfg := &config.Config{DB: path}
	cfg.Redact.Enabled = true
	for _, c := range []struct {
		name  string
		start string
		query string
		keys  []string
	}{
		{"search input", "", "", nil},
		{"search input with query", "", demo.CrushQuery, nil},
		{"search list", "", demo.CrushQuery, []string{"tab"}},
		{"search repo filter", "", demo.CrushQuery, []string{"tab", "r"}},
		{"session", "", demo.CrushQuery, []string{"tab", "enter"}},
		{"session from the list, handoff", "", demo.CrushQuery, []string{"tab", "enter", "h"}},
		{"stats", ViewStats, "", nil},
		{"activity", ViewActivity, "", nil},
		{"day", ViewActivity, "", []string{"enter"}},
		{"config", ViewConfig, "", nil},
		{"memory tab", ViewMemory, "", nil},
		{"memory view", ViewMemory, "", []string{"enter"}},
		{"handoff", ViewMemory, "", []string{"j", "h"}},
		{"handoff saved with lines", ViewMemory, "", []string{"j", "h", "C"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := Options{Store: st, Config: cfg, Start: c.start, Query: c.query, Now: tuitest.Clock, Location: demo.Location}
			app, err := New(o)
			if err != nil {
				t.Fatal(err)
			}
			m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}}, tuitest.Keys(c.keys...)...)...).(App)
			lines := strings.Split(ansi.Strip(m.View().Content), "\n")
			footer := lines[len(lines)-1]
			want := []string{"? help", "q quit"}
			if f, ok := m.current().(Focused); ok && f.Focused() {
				want = []string{"^c quit"}
			}
			for _, w := range want {
				if !strings.Contains(footer, w) {
					t.Errorf("footer lacks %q: %q", w, footer)
				}
			}
			// What a view is for stays beside them.
			for _, w := range map[string][]string{
				"search list": {"input", "enter open"},
				"activity":    {"select day", "enter open day"},
				"day":         {"enter open session", "esc back"},
			}[c.name] {
				if !strings.Contains(footer, w) {
					t.Errorf("footer lacks %q: %q", w, footer)
				}
			}
			if strings.Contains(footer, "…") {
				t.Errorf("footer is cut: %q", footer)
			}
		})
	}
}

// TestHandoffSettingsStay: the harness and the notes about you stay as
// chosen after leaving the handoff view and opening it again.
func TestHandoffSettingsStay(t *testing.T) {
	st, path := fixturedb.Demo(t)
	cfg := &config.Config{DB: path}
	cfg.Redact.Enabled = true
	app, err := New(Options{Store: st, Config: cfg, Start: ViewMemory, Now: tuitest.Clock, Location: demo.Location})
	if err != nil {
		t.Fatal(err)
	}
	m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}}, tuitest.Keys("j", "h", "C", "u")...)...).(App)
	for name, keys := range map[string][]string{
		"esc and open again":    {"esc", "h"},
		"tab and open again":    {"4", "5", "h"},
		"another project's one": {"esc", "j", "h"},
	} {
		t.Run(name, func(t *testing.T) {
			screen := ansi.Strip(tuitest.Drive(t, m, tuitest.Keys(keys...)...).View().Content)
			for _, w := range []string{"harness: [crush]", "notes about you: on"} {
				if !strings.Contains(screen, w) {
					t.Errorf("lacks %q:\n%s", w, screen)
				}
			}
		})
	}
}
