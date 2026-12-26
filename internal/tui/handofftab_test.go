package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/configview"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// TestHandoffView: h opens the handoff of the project of the session in the
// detail and of the project marked in the memory tab; esc returns there.
func TestHandoffView(t *testing.T) {
	st, path := fixturedb.Demo(t)
	cfg := &config.Config{DB: path}
	cfg.Redact.Enabled = true
	start := func(t *testing.T, o Options, keys ...string) App {
		t.Helper()
		o.Store, o.Config, o.Now, o.Location = st, cfg, tuitest.Clock, demo.Location
		app, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		return tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}}, tuitest.Keys(keys...)...)...).(App)
	}
	screen := func(a App) string { return ansi.Strip(a.View().Content) }
	t.Run("from the session", func(t *testing.T) {
		m := start(t, Options{Query: demo.CrushQuery}, "tab", "enter", "h")
		if !m.showHandoff || !strings.Contains(screen(m), "Handoff: wetterwarte") {
			t.Fatalf("handoff = %v:\n%s", m.showHandoff, screen(m))
		}
		m = tuitest.Send(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}).(App)
		if m.showHandoff || !m.showDetail {
			t.Errorf("esc: handoff = %v, detail = %v", m.showHandoff, m.showDetail)
		}
	})
	t.Run("from the memory tab", func(t *testing.T) {
		m := start(t, Options{Start: ViewMemory}, "j", "h")
		if !m.showHandoff || !strings.Contains(screen(m), "Handoff: ") || !strings.Contains(screen(m), "History:") {
			t.Fatalf("handoff = %v:\n%s", m.showHandoff, screen(m))
		}
		if !strings.Contains(screen(m), "› "+m.handoff.Crumb()) {
			t.Errorf("header lacks the project:\n%s", screen(m))
		}
		m = tuitest.Send(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}).(App)
		if m.showHandoff || m.showDetail || m.active != 4 {
			t.Errorf("esc: handoff = %v, detail = %v, tab %d", m.showHandoff, m.showDetail, m.active)
		}
	})
	t.Run("a tab closes it", func(t *testing.T) {
		m := start(t, Options{Start: ViewMemory}, "j", "h", "1")
		if m.showHandoff || m.active != 0 {
			t.Errorf("handoff = %v, tab %d", m.showHandoff, m.active)
		}
	})
}

// TestHandoffSaveNextToArchive: s writes next to the configured archive.
func TestHandoffSaveNextToArchive(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	dir := t.TempDir()
	cfg := &config.Config{DB: filepath.Join(dir, "archive.db")}
	app, err := New(Options{Store: st, Config: cfg, Start: ViewMemory, Now: tuitest.Clock, Location: demo.Location})
	if err != nil {
		t.Fatal(err)
	}
	m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}}, tuitest.Keys("j", "h", "s")...)...).(App)
	files, _ := filepath.Glob(filepath.Join(dir, "handoff", "*", "AGENTS.md"))
	if len(files) != 1 {
		t.Fatalf("files %v:\n%s", files, ansi.Strip(m.View().Content))
	}
	if b, err := os.ReadFile(files[0]); err != nil || !strings.HasPrefix(string(b), "# Handoff: ") {
		t.Errorf("content: %v", err)
	}
}

// A changed configuration does not move the file away from the archive the
// app was started on (--db).
func TestHandoffKeepsArchivePath(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	dir, other := t.TempDir(), t.TempDir()
	cfg := &config.Config{DB: filepath.Join(dir, "archive.db")}
	app, err := New(Options{Store: st, Config: cfg, Start: ViewMemory, Now: tuitest.Clock, Location: demo.Location})
	if err != nil {
		t.Fatal(err)
	}
	changed := *cfg
	changed.DB = filepath.Join(other, "archive.db")
	m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}, configview.Changed{Config: &changed}}, tuitest.Keys("j", "h", "s")...)...).(App)
	if files, _ := filepath.Glob(filepath.Join(dir, "handoff", "*", "AGENTS.md")); len(files) != 1 {
		t.Fatalf("files %v:\n%s", files, ansi.Strip(m.View().Content))
	}
}

// A user who has h on something else keeps it; the handoff is then reached
// by a click on its footer hint.
func TestHandoffWithoutKey(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	km, err := keys.Resolve(map[string][]string{keys.SessionMemory: {"h"}})
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(Options{Store: st, Keys: km, Query: demo.CrushQuery, Now: tuitest.Clock, Location: demo.Location})
	if err != nil {
		t.Fatal(err)
	}
	m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height}}, tuitest.Keys("tab", "enter")...)...).(App)
	line, _ := m.footer()
	f := ansi.Strip(line)
	i := strings.Index(f, "click handoff")
	if i < 0 {
		t.Fatalf("footer %q", f)
	}
	m = tuitest.Send(t, m, tea.MouseClickMsg{X: ansi.StringWidth(f[:i]), Y: tuitest.Height - 1, Button: tea.MouseLeft}).(App)
	if !m.showHandoff {
		t.Error("click does not open the handoff")
	}
}

// At 100 columns the footers of the session and the handoff still name the
// quit and help keys.
func TestFooterKeepsQuit(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	cfg := &config.Config{DB: filepath.Join(t.TempDir(), "archive.db")}
	tests := []struct {
		name string
		opts Options
		keys []string
	}{
		{"session", Options{Query: demo.CrushQuery}, []string{"tab", "enter"}},
		{"session with attachments", Options{Query: "image"}, []string{"tab", "enter"}},
		{"handoff with lines", Options{Start: ViewMemory}, []string{"j", "h", "C", "s"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := tt.opts
			o.Store, o.Config, o.Now, o.Location = st, cfg, tuitest.Clock, demo.Location
			app, err := New(o)
			if err != nil {
				t.Fatal(err)
			}
			m := tuitest.Drive(t, app, append([]tea.Msg{tea.WindowSizeMsg{Width: 100, Height: 30}}, tuitest.Keys(tt.keys...)...)...).(App)
			line, _ := m.footer()
			for _, want := range []string{"q quit", "? help", "esc back"} {
				if f := ansi.Strip(line); !strings.Contains(f, want) || ansi.StringWidth(f) > 100 {
					t.Errorf("footer %q lacks %q", f, want)
				}
			}
		})
	}
}
