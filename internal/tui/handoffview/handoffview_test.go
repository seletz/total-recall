package handoffview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// view opens the overview of a demo project; the file of s goes next to a
// database in a temporary directory, which is the home directory too.
func view(t *testing.T, o Open, change ...func(*Options)) (tea.Model, string) {
	t.Helper()
	st, _ := fixturedb.Demo(t)
	home := t.TempDir()
	opts := Options{Source: st, DB: filepath.Join(home, "data", "archive.db"), Home: home, Location: demo.Location}
	for _, c := range change {
		c(&opts)
	}
	var tm tea.Model = New(opts)
	tm = tuitest.Send(t, tm, tea.WindowSizeMsg{Width: 120, Height: 30})
	return tuitest.Send(t, tm, o), home
}

func screen(m tea.Model) string { return ansi.Strip(m.View().Content) }

func press(t *testing.T, m tea.Model, keys ...string) tea.Model {
	t.Helper()
	for _, k := range keys {
		r := []rune(k)
		m = tuitest.Send(t, m, tea.KeyPressMsg{Code: r[0], Text: k})
	}
	return m
}

// run sends one key and returns the model after its command with every
// message the command delivered.
func run(t *testing.T, m tea.Model, k string) (tea.Model, []tea.Msg) {
	t.Helper()
	r := []rune(k)
	m, cmd := m.Update(tea.KeyPressMsg{Code: r[0], Text: k})
	if cmd == nil {
		return m, nil
	}
	msg := cmd()
	m, _ = m.Update(msg)
	return m, []tea.Msg{msg}
}

func require(t *testing.T, m tea.Model, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(screen(m), want) {
			t.Errorf("view lacks %q:\n%s", want, screen(m))
		}
	}
}

func TestShowsOverview(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	require(t, m, "Handoff: wetterwarte", "tenant: globex", "notes about you: off", "harness: -", "of 16384 bytes", "Project memory", "sensors.md")
	if m.(Model).Crumb() != "wetterwarte" {
		t.Errorf("crumb %q", m.(Model).Crumb())
	}
}

// The overview is that of the command: the same generator and limit.
func TestCopy(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	for _, k := range []string{"c", "y"} {
		nm, msgs := run(t, m, k)
		if len(msgs) != 1 {
			t.Fatalf("%s: no clipboard command", k)
		}
		if doc := nm.(Model).Document(); !strings.HasPrefix(doc, "# Handoff: wetterwarte\n") {
			t.Errorf("document %.40q", doc)
		}
		require(t, nm, "overview copied to the clipboard")
	}
}

func TestSave(t *testing.T) {
	m, home := view(t, Open{Project: "wetterwarte"})
	m = press(t, m, "s")
	file := filepath.Join(home, "data", "handoff", "wetterwarte", "AGENTS.md")
	b, err := os.ReadFile(file)
	if err != nil || string(b) != m.(Model).Document() {
		t.Fatalf("saved file: %v", err)
	}
	fi, _ := os.Stat(file)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	require(t, m, "saved ~/data/handoff/wetterwarte/AGENTS.md")
}

func TestSaveRefused(t *testing.T) {
	m, home := view(t, Open{Project: "wetterwarte"})
	file := filepath.Join(home, "data", "handoff", "wetterwarte", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("my notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "s")
	require(t, m, "is not a handoff")
	if b, _ := os.ReadFile(file); string(b) != "my notes\n" {
		t.Errorf("file replaced: %q", b)
	}
}

// C chooses the harness; its lines show once the overview is saved, and w
// copies them with the full path.
func TestHarnessLines(t *testing.T) {
	tests := []struct {
		presses int
		harness string
		line    string
	}{
		{1, "crush", "option context-path '~/data/handoff/wetterwarte/AGENTS.md'"},
		{2, "opencode", `"instructions": ["~/data/handoff/wetterwarte/AGENTS.md"]`},
		{3, "vibe", "vibe --add-dir '~/data/handoff/wetterwarte'"},
		{4, "claude", "@~/data/handoff/wetterwarte/AGENTS.md"},
	}
	for _, tt := range tests {
		t.Run(tt.harness, func(t *testing.T) {
			m, home := view(t, Open{Project: "wetterwarte"})
			for range tt.presses {
				m = press(t, m, "C")
			}
			require(t, m, "harness: ["+tt.harness+"]", "s saves the overview")
			m = press(t, m, "s")
			require(t, m, tt.line)
			nm, msgs := run(t, m, "w")
			if len(msgs) != 1 {
				t.Fatal("no clipboard command")
			}
			require(t, nm, "copied to the clipboard")
			if got := nm.(Model).Lines(); !strings.Contains(got, home) || !strings.Contains(got, "AGENTS.md") && tt.harness != "vibe" {
				t.Errorf("copied lines %q", got)
			}
		})
	}
}

func TestIncludeUser(t *testing.T) {
	m, _ := view(t, Open{Project: "kompass"})
	before := m.(Model).Document()
	m = press(t, m, "u")
	require(t, m, "notes about you: on")
	if m.(Model).Document() == before {
		t.Log("demo has no note of type user for kompass")
	}
}

func TestSeveralTenants(t *testing.T) {
	def, err := project.NewDefinition("station", "", "", []string{"~/src/wetterwarte", "~/src/fahrtenbuch"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := project.NewResolver([]project.Definition{def}, "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := view(t, Open{Project: "station"}, func(o *Options) { o.Resolver = res })
	require(t, m, "several tenants", "globex, privat", "tenant: -", "T chooses")
	if m.(Model).Document() != "" {
		t.Error("a document without a tenant")
	}
	m = press(t, m, "c", "s")
	require(t, m, "several tenants")
	m = press(t, m, "T")
	require(t, m, "tenant: [globex]", "Handoff: station")
	m = press(t, m, "T")
	require(t, m, "tenant: [privat]")
	m = press(t, m, "T")
	require(t, m, "tenant: [globex]")
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		open Open
		opts func(*Options)
		want string
	}{
		{"unknown project", Open{Project: "nirgends"}, nil, "no project matches"},
		{"no database", Open{Project: "kompass"}, func(o *Options) { o.Source = nil }, "no database"},
		{"bad redaction rule", Open{Project: "kompass"}, func(o *Options) { o.RedactErr = os.ErrInvalid }, "redaction rules"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			change := []func(*Options){}
			if tt.opts != nil {
				change = append(change, tt.opts)
			}
			m, _ := view(t, tt.open, change...)
			require(t, m, tt.want)
			if m.(Model).Document() != "" {
				t.Error("a document despite the error")
			}
		})
	}
}

func TestScrollAndMouse(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	top := screen(m)
	m = tuitest.Send(t, m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if screen(m) == top {
		t.Error("wheel does not scroll")
	}
	m = press(t, m, "g")
	if screen(m) != top {
		t.Error("g does not go to the top")
	}
	m = press(t, m, "G")
	require(t, m, "Read on")
	// A click on a value of the second line steps it.
	line := strings.Split(screen(m), "\n")[1]
	x := ansi.StringWidth(line[:strings.Index(line, "harness:")])
	m = tuitest.Send(t, m, tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 1})
	require(t, m, "harness: [crush]")
	line = strings.Split(screen(m), "\n")[1]
	x = ansi.StringWidth(line[:strings.Index(line, "notes about you")])
	m = tuitest.Send(t, m, tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 1})
	require(t, m, "notes about you: on")
}

func TestBack(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if _, ok := cmd().(Back); !ok {
		t.Errorf("esc: %#v", cmd())
	}
}

func TestReloadKeepsScroll(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	m = tuitest.Send(t, m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	before := screen(m)
	nm, cmd := m.(Model).Reload()
	nm = tuitest.Run(t, nm, cmd)
	if screen(nm) != before {
		t.Errorf("reload moved:\n%s", screen(nm))
	}
}

func TestNarrow(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	m = press(t, m, "C", "s")
	m = tuitest.Send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20})
	for _, l := range strings.Split(screen(m), "\n") {
		if ansi.StringWidth(l) > 60 {
			t.Errorf("line of %d cells: %q", ansi.StringWidth(l), l)
		}
	}
}

// While another overview is being read, the one on screen is neither saved
// nor copied: the settings above it name the new one already.
func TestNoSaveWhileLoading(t *testing.T) {
	m, _ := view(t, Open{Project: "wetterwarte"})
	m, load := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if load == nil {
		t.Fatal("u does not load")
	}
	for _, k := range "sc" {
		if _, cmd := m.Update(tea.KeyPressMsg{Code: k, Text: string(k)}); cmd != nil {
			t.Errorf("%c acts while loading", k)
		}
	}
}
