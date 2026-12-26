// Package handoffview is the handoff view of the TUI: the overview of one
// project for the next agent, as `total-recall handoff` writes it, readable,
// with copy to the clipboard and save next to the archive. It is a layer
// above the views like the memory view, opened from a session or from the
// memory tab (Open) and closed by Back.
//
// The overview, its file and the lines that make a harness read it all come
// from package handoff; the view decides nothing about them. It is collected
// in a command with a sequence number, so a late answer to an older request
// is dropped.
package handoffview

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/handoff"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/tui/theme"
	"github.com/seletz/total-recall/internal/tui/viewer"
	"github.com/seletz/total-recall/internal/tui/zone"
)

// wheelLines is how many lines one wheel turn scrolls.
const wheelLines = 3

// headRows are the two head lines and the rule above the text.
const headRows = 3

// Options configure the view.
type Options struct {
	// Source reads the archive; nil means there is no database.
	Source *store.Store
	// DB is the path of the archive, next to which the file is saved.
	DB string
	// Redact masks secrets as `handoff` does (see handoff.Redactor); RedactErr
	// is set when the rules of the configuration cannot be used, and then no
	// overview is shown.
	Redact    func(string) string
	RedactErr error
	// Resolver applies the configured projects, Home shortens names and paths.
	Resolver project.Resolver
	Home     string
	// Location is the time zone; nil means UTC.
	Location *time.Location
	// Keys are the effective key bindings; nil means the defaults.
	Keys keys.Map
}

// Open asks the view to show the overview of a project, named as the other
// views name it; Tenant keeps the sessions of one tenant, "" for all.
type Open struct{ Project, Tenant string }

// Back is sent when the user leaves the view.
type Back struct{}

type (
	loadedMsg struct {
		seq int
		h   *handoff.Handoff
		doc string
		err error
	}
	savedMsg struct {
		seq  int
		file string
		err  error
	}
)

// Model is the handoff view.
type Model struct {
	opts Options
	keys KeyMap
	th   theme.Theme

	width, height int

	project, tenant string
	// choices are the tenants of a project that has several.
	choices []string
	// user includes the notes about the user; like harness it stays as
	// chosen while the app runs.
	user bool
	// harness is the target whose lines are shown, "" for none.
	harness string

	seq int
	// loading is set while an overview is being read; what is on screen then
	// is neither copied nor saved.
	loading bool
	h       *handoff.Handoff
	doc     string
	err     error
	// lines is the rendered document, scroll its first line shown.
	lines  []string
	scroll int
	// file is where this document was saved, "" when it was not.
	file string
	// note is the answer to the last action, bad that it failed.
	note string
	bad  bool
}

// New returns the view.
func New(o Options) Model {
	if o.Location == nil {
		o.Location = time.UTC
	}
	return Model{opts: o, keys: newKeyMap(o.Keys), th: theme.New(true)}
}

// Title implements tui.View.
func (Model) Title() string { return "handoff" }

// Crumb names the project in the header.
func (m Model) Crumb() string { return m.project }

// Document is the Markdown shown, "" without one.
func (m Model) Document() string { return m.doc }

// Lines are the lines the copy lines key copies, "" before the overview is
// saved or without a harness.
func (m Model) Lines() string {
	if m.file == "" || m.harness == "" {
		return ""
	}
	return handoff.WiringLines(m.harness, m.file)
}

// Init implements tea.Model; the view loads when it is opened.
func (Model) Init() tea.Cmd { return nil }

// ShortHelp implements help.KeyMap.
func (m Model) ShortHelp() []key.Binding {
	return m.keys.ShortHelp(len(m.choices) > 0, m.Lines() != "")
}

// Droppable names the footer hints that give way in a narrow window:
// scrolling, and the notes, which a click on the second head line switches.
func (m Model) Droppable() []key.Binding { return []key.Binding{m.keys.Scroll, m.keys.User} }

// FullHelp implements help.KeyMap.
func (m Model) FullHelp() [][]key.Binding { return m.keys.FullHelp() }

// SetKeys replaces the key bindings.
func (m Model) SetKeys(km keys.Map) tea.Model {
	m.opts.Keys, m.keys = km, newKeyMap(km)
	return m
}

// SetOptions applies a changed configuration and reads the overview again.
func (m Model) SetOptions(o Options) (tea.Model, tea.Cmd) {
	if o.Location == nil {
		o.Location = time.UTC
	}
	m.opts, m.keys = o, newKeyMap(o.Keys)
	return m.Reload()
}

// Reload reads the overview of the project shown again, keeping the scroll
// position; before the view was opened there is nothing to read.
func (m Model) Reload() (tea.Model, tea.Cmd) {
	if m.project == "" {
		return m, nil
	}
	return m.load()
}

func (m Model) load() (tea.Model, tea.Cmd) {
	m.seq++
	o := m.opts
	switch {
	case o.Source == nil:
		m.fail(errors.New("no database"))
		return m, nil
	case o.RedactErr != nil:
		m.fail(fmt.Errorf("the redaction rules of the configuration cannot be used: %w", o.RedactErr))
		return m, nil
	}
	seq := m.seq
	m.loading = true
	ho := handoff.Options{Project: m.project, Resolver: o.Resolver, Home: o.Home, Tenant: m.tenant, IncludeUser: m.user, Redact: o.Redact}
	return m, func() tea.Msg {
		h, err := handoff.Collect(context.Background(), o.Source, ho)
		if err != nil {
			return loadedMsg{seq: seq, err: err}
		}
		doc, err := h.Markdown(handoff.DefaultMaxBytes, o.Location)
		return loadedMsg{seq: seq, h: h, doc: doc, err: err}
	}
}

// fail shows err in place of the document.
func (m *Model) fail(err error) {
	m.h, m.doc, m.lines, m.file, m.err = nil, "", nil, "", err
	m.loading = false
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.render()
	case Open:
		m.project, m.tenant = msg.Project, msg.Tenant
		m.choices, m.note, m.bad, m.scroll = nil, "", false, 0
		m.fail(nil)
		return m.load()
	case loadedMsg:
		if msg.seq != m.seq {
			return m, nil
		}
		m.loaded(msg)
	case savedMsg:
		if msg.seq != m.seq {
			return m, nil
		}
		if msg.err != nil {
			m.note, m.bad = "not saved: "+m.short(msg.err.Error()), true
		} else {
			m.file = msg.file
			m.note, m.bad = "saved "+m.short(msg.file), false
		}
		m.clamp()
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.move(-wheelLines)
		case tea.MouseWheelDown:
			m.move(wheelLines)
		}
	case tea.MouseClickMsg:
		return m.click(msg)
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
		m.render()
	}
	return m, nil
}

func (m *Model) loaded(msg loadedMsg) {
	m.loading = false
	if msg.err != nil {
		var te *handoff.TenantsError
		if errors.As(msg.err, &te) {
			m.choices = te.Names
		}
		m.fail(msg.err)
		return
	}
	// A file saved before holds another text now.
	if msg.doc != m.doc && m.file != "" {
		m.file, m.note = "", ""
	}
	m.h, m.doc, m.err = msg.h, msg.doc, nil
	m.render()
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Back):
		return m, func() tea.Msg { return Back{} }
	case key.Matches(msg, m.keys.Up):
		m.move(-1)
	case key.Matches(msg, m.keys.Down):
		m.move(1)
	case key.Matches(msg, m.keys.PageUp):
		m.move(-max(m.bodyRows()-1, 1))
	case key.Matches(msg, m.keys.PageDown):
		m.move(max(m.bodyRows()-1, 1))
	case key.Matches(msg, m.keys.Top):
		m.move(-len(m.lines))
	case key.Matches(msg, m.keys.Bottom):
		m.move(len(m.lines))
	case key.Matches(msg, m.keys.Tenant):
		return m.nextTenant()
	case key.Matches(msg, m.keys.User):
		return m.toggleUser()
	case key.Matches(msg, m.keys.Harness):
		m.nextHarness()
	case key.Matches(msg, m.keys.Copy) && m.ready():
		m.note, m.bad = fmt.Sprintf("overview copied to the clipboard (%d bytes)", len(m.doc)), false
		m.clamp()
		return m, tea.SetClipboard(m.doc)
	case key.Matches(msg, m.keys.Save) && m.ready():
		return m, m.save()
	case key.Matches(msg, m.keys.Lines) && m.Lines() != "":
		m.note, m.bad = "lines for "+harnessName(m.harness)+" copied to the clipboard", false
		return m, tea.SetClipboard(m.Lines())
	}
	return m, nil
}

// ready reports whether the document shown is that of the settings.
func (m Model) ready() bool { return m.doc != "" && !m.loading }

// save writes the document shown under the rules of `handoff --save`.
func (m Model) save() tea.Cmd {
	seq, db, h, doc := m.seq, m.opts.DB, m.h, m.doc
	return func() tea.Msg {
		if db == "" {
			return savedMsg{seq: seq, err: errors.New("no path of the archive")}
		}
		abs, err := filepath.Abs(db)
		if err != nil {
			return savedMsg{seq: seq, err: err}
		}
		file, err := handoff.Save(context.Background(), abs, h, doc)
		return savedMsg{seq: seq, file: file, err: err}
	}
}

// nextTenant steps through the tenants of a project with several; a tenant
// taken over from another view is dropped first.
func (m Model) nextTenant() (tea.Model, tea.Cmd) {
	switch {
	case len(m.choices) > 0:
		m.tenant = m.choices[(slices.Index(m.choices, m.tenant)+1)%len(m.choices)]
	case m.tenant != "":
		m.tenant = ""
	default:
		return m, nil
	}
	m.note, m.scroll = "", 0
	return m.load()
}

func (m Model) toggleUser() (tea.Model, tea.Cmd) {
	m.user, m.note = !m.user, ""
	return m.load()
}

func (m *Model) nextHarness() {
	i := slices.Index(handoff.Harnesses, m.harness) + 1
	if i < len(handoff.Harnesses) {
		m.harness = handoff.Harnesses[i]
	} else {
		m.harness = ""
	}
	m.clamp()
}

func harnessName(h string) string {
	switch h {
	case "crush":
		return "Crush"
	case "opencode":
		return "OpenCode"
	case "vibe":
		return "Vibe"
	}
	return "Claude Code"
}

// short shortens the home directory in s to "~".
func (m Model) short(s string) string {
	if m.opts.Home == "" {
		return s
	}
	return strings.ReplaceAll(s, m.opts.Home+string(filepath.Separator), "~/")
}

// footer are the lines below the text: the answer to the last action and
// what there is to say about the chosen harness.
func (m Model) footer() []string {
	var out []string
	add := func(style lipgloss.Style, text string) {
		for _, l := range strings.Split(ansi.Wrap(text, max(m.width-2, 1), ""), "\n") {
			out = append(out, " "+style.Render(l))
		}
	}
	plain := lipgloss.NewStyle()
	if m.note != "" {
		style := m.th.AccentText
		if m.bad {
			style = m.th.Error
		}
		add(style, m.note)
	}
	switch {
	case m.doc == "" || m.harness == "":
	case m.file == "":
		add(m.th.Muted, "s saves the overview; then the lines for "+harnessName(m.harness)+" follow here")
	default:
		for _, l := range strings.Split(strings.TrimRight(m.short(handoff.Wiring(m.harness, m.file)), "\n"), "\n") {
			add(plain, l)
		}
		add(m.th.Muted, "~ is your home directory; w copies the lines with the full path")
	}
	if len(out) > 0 {
		out = append([]string{m.th.Rule.Render(strings.Repeat("─", max(m.width, 0)))}, out...)
	}
	return out
}

func (m Model) bodyRows() int { return max(m.height-headRows-len(m.footer()), 0) }

func (m *Model) render() {
	m.lines = nil
	if m.doc != "" {
		m.lines = viewer.Markdown(viewer.Env{Theme: m.th, Location: m.opts.Location}, m.doc, m.width)
	}
	m.clamp()
}

func (m *Model) move(delta int) {
	m.scroll += delta
	m.clamp()
}

func (m *Model) clamp() {
	// Before the first size there is nothing to keep in sight.
	if m.height == 0 {
		return
	}
	m.scroll = max(min(m.scroll, len(m.lines)-m.bodyRows()), 0)
}

// chip is one setting of the second head line and what a click on it does.
type chip struct {
	text string
	span zone.Span
	step func(Model) (tea.Model, tea.Cmd)
}

// chips are the settings of the overview with their columns.
func (m Model) chips() []chip {
	tenant := "tenant: -"
	switch {
	case m.tenant != "":
		tenant = "tenant: [" + m.tenant + "]"
	case m.h != nil && m.h.Tenant != "":
		tenant = "tenant: " + m.h.Tenant
	}
	user := "notes about you: off"
	if m.user {
		user = "notes about you: on"
	}
	harness := "harness: -"
	if m.harness != "" {
		harness = "harness: [" + m.harness + "]"
	}
	out := []chip{
		{text: tenant, step: Model.nextTenant},
		{text: user, step: Model.toggleUser},
		{text: harness, step: func(m Model) (tea.Model, tea.Cmd) { m.nextHarness(); return m, nil }},
	}
	x := 1
	for i := range out {
		w := ansi.StringWidth(out[i].text)
		out[i].span = zone.Span{Start: x, End: x + w}
		x += w + 3
	}
	return out
}

func (m Model) click(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || msg.Y != 1 {
		return m, nil
	}
	for _, c := range m.chips() {
		if c.span.Contains(msg.X) {
			return c.step(m)
		}
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() tea.View {
	w := max(m.width, 0)
	title := " " + m.th.Title.Render("Handoff: "+m.project)
	if m.doc != "" {
		size := fmt.Sprintf("%d of %d bytes ", len(m.doc), handoff.DefaultMaxBytes)
		if gap := w - ansi.StringWidth(title) - len(size); gap > 0 {
			title += strings.Repeat(" ", gap) + m.th.Muted.Render(size)
		}
	}
	var settings []string
	for _, c := range m.chips() {
		settings = append(settings, c.text)
	}
	out := []string{title, " " + strings.Join(settings, "   "), m.th.Rule.Render(strings.Repeat("─", w))}
	footer := m.footer()
	rows := m.bodyRows()
	body := m.body()
	body = body[min(m.scroll, len(body)):]
	for i := range rows {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		out = append(out, l)
	}
	out = append(out, footer...)
	for i := range out {
		out[i] = ansi.Truncate(out[i], w, "…")
	}
	return tea.NewView(strings.Join(out, "\n"))
}

// body is the document, else what stands in its place.
func (m Model) body() []string {
	wrap := func(style lipgloss.Style, text string) []string {
		var out []string
		for _, l := range strings.Split(ansi.Wrap(text, max(m.width-2, 1), ""), "\n") {
			out = append(out, " "+style.Render(l))
		}
		return out
	}
	switch {
	case m.doc != "":
		return m.lines
	case errors.Is(m.err, handoff.ErrTenants):
		return append(wrap(lipgloss.NewStyle(), "The sessions of this project belong to several tenants: "+strings.Join(m.choices, ", ")+"."),
			wrap(m.th.Muted, "T chooses one (or a click on tenant:). The overview then has only its sessions.")...)
	case m.err != nil:
		return wrap(m.th.Error, m.short(m.err.Error()))
	}
	return wrap(m.th.Muted, "reading the archive …")
}
