package configview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tenant"
	"github.com/seletz/total-recall/internal/tui/session"
	"github.com/seletz/total-recall/internal/tui/zone"
)

// The tenants page (#524): the tenants with their sessions, the sessions
// on the review list and those assigned by hand. Enter on a session picks
// a tenant for it (the candidates first), x drops a manual assignment;
// both ask before they write to the archive.

type trowKind int

const (
	trowHeader trowKind = iota // a section title, not selectable
	trowNote                   // a line of text, not selectable
	trowTenant
	trowReview
	trowManual
)

// trow is one row of the tenants page.
type trow struct {
	kind trowKind
	// text is the title of a header or note, the name of a tenant.
	text       string
	sessions   int64
	configured bool
	s          store.SessionInfo
}

func (r trow) selectable() bool { return r.kind >= trowTenant }

type tmode int

const (
	tmodeList    tmode = iota
	tmodePick          // choosing the tenant of a session
	tmodeInput         // typing a tenant name (other…)
	tmodeConfirm       // waiting for y
	tmodeRunning       // writing
)

// tenantOp is what the confirmation writes.
type tenantOp int

const (
	opAssign tenantOp = iota
	opUnset
)

// Messages: the loaded data, the outcome of a write.
type (
	tenantsMsg struct {
		counts         store.TenantCounts
		review, manual []store.SessionInfo
		err            error
	}
	tenantWrittenMsg struct {
		result string
		err    error
	}
)

// otherChoice is the last choice of the picker: type a name.
const otherChoice = "other…"

type tenantsPage struct {
	rows        []trow
	row, offset int
	loaded      bool
	err         error
	mode        tmode
	choices     []string
	pick        int
	input       textinput.Model
	// target is the session of the pick or the confirmation, op and name
	// what the confirmation writes.
	target store.SessionInfo
	op     tenantOp
	name   string
	notice string
	bad    bool
}

func newTenantsPage() tenantsPage {
	in := textinput.New()
	in.Prompt = "> "
	in.SetVirtualCursor(false)
	in.CharLimit = 64
	return tenantsPage{input: in}
}

func (tenantsPage) title() string { return "tenants" }

func (p tenantsPage) focused() bool { return p.mode != tmodeList }

func (p tenantsPage) shortHelp(m *Model) []key.Binding {
	switch p.mode {
	case tmodePick, tmodeInput:
		return []key.Binding{m.keys.Select, m.keys.Back}
	case tmodeConfirm:
		return []key.Binding{m.keys.Confirm, m.keys.Back}
	case tmodeRunning:
		return nil
	}
	return []key.Binding{m.keys.Move, m.keys.Ends, m.keys.Select, m.keys.Remove}
}

func (p tenantsPage) fullHelp(m *Model) [][]key.Binding {
	return [][]key.Binding{{m.keys.Up, m.keys.Down, m.keys.Top, m.keys.Bottom, m.keys.Select, m.keys.Remove}, {m.keys.Next, m.keys.Prev, m.keys.Confirm, m.keys.Back}}
}

// reload loads the tenants, the review list and the manual assignments.
func (p tenantsPage) reload(m *Model) (page, tea.Cmd) {
	st := m.opts.Store
	if st == nil {
		p.loaded, p.err = true, nil
		return p.build(m, tenantsMsg{}), nil
	}
	return p, func() tea.Msg {
		ctx := context.Background()
		var msg tenantsMsg
		if msg.counts, msg.err = st.TenantCounts(ctx); msg.err != nil {
			return msg
		}
		if msg.review, msg.err = st.Sessions(ctx, store.SessionFilter{Review: true}); msg.err != nil {
			return msg
		}
		msg.manual, msg.err = st.Sessions(ctx, store.SessionFilter{TenantSource: string(tenant.SourceManual)})
		return msg
	}
}

// configured are the tenant names of the configuration, sorted.
func (m *Model) configuredTenants() []string {
	cfg := m.opts.Config
	if cfg == nil {
		return nil
	}
	var out []string
	for _, t := range cfg.Tenants {
		out = append(out, t.Name)
	}
	for _, a := range cfg.AccountEntries {
		if a.Tenant != "" {
			out = append(out, a.Tenant)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// build lays out the rows, keeping the mark on the same session or
// tenant where it is still there.
func (p tenantsPage) build(m *Model, msg tenantsMsg) tenantsPage {
	var keep trow
	if p.row < len(p.rows) {
		keep = p.rows[p.row]
	}
	p.rows = nil
	if m.opts.Store == nil {
		p.rows = append(p.rows, trow{kind: trowNote, text: "no archive yet"})
		return p
	}
	if cfg := m.opts.Config; cfg == nil || !cfg.HasTenants() {
		p.rows = append(p.rows, trow{kind: trowNote, text: "no tenants configured: add [[tenant]] rules or tenant to [[account]] in the config file;"},
			trow{kind: trowNote, text: "the next ingest assigns every session (tenant recompute right away)"})
	}
	have := map[string]int64{}
	for _, t := range msg.counts.Tenants {
		have[t.Name] = t.Sessions
	}
	names := m.configuredTenants()
	configured := map[string]bool{}
	for _, n := range names {
		configured[n] = true
	}
	for n := range have {
		if !configured[n] {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	p.rows = append(p.rows, trow{kind: trowHeader, text: "TENANT"})
	for _, n := range names {
		p.rows = append(p.rows, trow{kind: trowTenant, text: n, sessions: have[n], configured: configured[n]})
	}
	if msg.counts.Unassigned > 0 {
		p.rows = append(p.rows, trow{kind: trowNote, text: fmt.Sprintf("%s  %d not assigned", store.TenantNoneKey, msg.counts.Unassigned)})
	}
	p.rows = append(p.rows, trow{kind: trowHeader, text: fmt.Sprintf("REVIEW LIST (%d)", len(msg.review))})
	for _, s := range msg.review {
		p.rows = append(p.rows, trow{kind: trowReview, s: s})
	}
	if len(msg.review) == 0 {
		p.rows = append(p.rows, trow{kind: trowNote, text: "nothing to review"})
	}
	if len(msg.manual) > 0 {
		p.rows = append(p.rows, trow{kind: trowHeader, text: fmt.Sprintf("SET BY HAND (%d)", len(msg.manual))})
		for _, s := range msg.manual {
			p.rows = append(p.rows, trow{kind: trowManual, s: s})
		}
	}
	// The mark stays on the same row; else on the first session to
	// review, else the first selectable row.
	p.row = -1
	for i, r := range p.rows {
		if r.kind == keep.kind && r.selectable() && (r.kind == trowTenant && r.text == keep.text || r.kind != trowTenant && r.s.ID == keep.s.ID) {
			p.row = i
		}
	}
	if p.row < 0 {
		for i, r := range p.rows {
			if r.kind == trowReview {
				p.row = i
				break
			}
		}
	}
	if p.row < 0 {
		p.row = p.next(-1, 1)
	}
	return p
}

// next is the next selectable row from from in direction dir, from when
// there is none.
func (p tenantsPage) next(from, dir int) int {
	for i := from + dir; i >= 0 && i < len(p.rows); i += dir {
		if p.rows[i].selectable() {
			return i
		}
	}
	if from < 0 {
		return 0
	}
	return from
}

// edge is the first (dir 1) or last (dir -1) selectable row; the mark
// stays where it is on a page without one.
func (p tenantsPage) edge(dir int) int {
	i := 0
	if dir < 0 {
		i = len(p.rows) - 1
	}
	for ; i >= 0 && i < len(p.rows); i += dir {
		if p.rows[i].selectable() {
			return i
		}
	}
	return p.row
}

func (p tenantsPage) current() trow {
	if p.row < 0 || p.row >= len(p.rows) {
		return trow{kind: trowNote}
	}
	return p.rows[p.row]
}

func (p tenantsPage) update(m *Model, msg tea.Msg) (page, tea.Cmd) {
	switch msg := msg.(type) {
	case tenantsMsg:
		p.loaded, p.err = true, msg.err
		return p.build(m, msg), nil
	case Changed:
		// The config changed (rules, accounts): the names on the page.
		return p.reload(m)
	case tenantWrittenMsg:
		p.mode = tmodeList
		if msg.err != nil {
			p.notice, p.bad = writeError(msg.err), true
		} else {
			p.notice, p.bad = msg.result, false
		}
		q, cmd := p.reload(m)
		return q, tea.Batch(func() tea.Msg { return Busy{On: false} }, cmd)
	case tea.KeyPressMsg:
		switch p.mode {
		case tmodePick:
			return p.pickKey(m, msg)
		case tmodeInput:
			return p.inputKey(m, msg)
		case tmodeConfirm:
			return p.confirmKey(m, msg)
		case tmodeRunning:
			return p, nil
		}
		return p.listKey(m, msg)
	case tea.MouseClickMsg:
		return p.click(m, msg)
	case tea.MouseWheelMsg:
		if p.mode != tmodeList {
			return p, nil
		}
		if msg.Button == tea.MouseWheelUp {
			p.row = p.next(p.row, -1)
		} else {
			p.row = p.next(p.row, 1)
		}
		return p, nil
	}
	return p, nil
}

// writeError says what to do about a failed write: the archive in
// maintenance or on an older schema are no errors of the page.
func writeError(err error) string {
	switch {
	case errors.Is(err, store.ErrMaintenance):
		return "the archive is in maintenance; nothing written, try again when it is done"
	case errors.Is(err, store.ErrSchemaOutdated):
		return "the archive needs a migration first (actions page, migrate); nothing written"
	}
	return err.Error()
}

// blocked says why the page cannot write right now; "" when it can.
func (p tenantsPage) blocked(m *Model) string {
	switch {
	case m.opts.Config == nil:
		return "no configuration"
	case m.opts.Store == nil:
		return "no archive yet"
	case m.state.pending():
		return "the archive needs a migration first (actions page, migrate)"
	case p.err != nil:
		return writeError(p.err)
	}
	return ""
}

func (p tenantsPage) listKey(m *Model, msg tea.KeyPressMsg) (page, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Up):
		p.row = p.next(p.row, -1)
	case key.Matches(msg, m.keys.Down):
		p.row = p.next(p.row, 1)
	case key.Matches(msg, m.keys.Top):
		p.row = p.edge(1)
	case key.Matches(msg, m.keys.Bottom):
		p.row = p.edge(-1)
	case key.Matches(msg, m.keys.Select):
		return p.startPick(m), nil
	case key.Matches(msg, m.keys.Remove):
		return p.startUnset(m), nil
	case key.Matches(msg, m.keys.Back):
		p.notice, p.bad = "", false
	}
	return p, nil
}

// startPick opens the picker for the marked session: the candidates of an
// ambiguous session first, then the other configured tenants, then
// other… to type a name.
func (p tenantsPage) startPick(m *Model) tenantsPage {
	r := p.current()
	if r.kind != trowReview && r.kind != trowManual {
		p.notice, p.bad = "enter on a session of the review list assigns it to a tenant", false
		return p
	}
	if why := p.blocked(m); why != "" {
		p.notice, p.bad = why, true
		return p
	}
	choices := slices.Clone(r.s.TenantCandidates)
	for _, n := range m.configuredTenants() {
		if !slices.Contains(choices, n) && n != r.s.Tenant {
			choices = append(choices, n)
		}
	}
	p.choices, p.pick, p.target = append(choices, otherChoice), 0, r.s
	p.mode, p.notice, p.bad = tmodePick, "", false
	return p
}

// startUnset asks before dropping the manual assignment of the marked
// session.
func (p tenantsPage) startUnset(m *Model) tenantsPage {
	r := p.current()
	if r.kind != trowManual {
		p.notice, p.bad = "x drops an assignment made by hand (the sessions under SET BY HAND)", false
		return p
	}
	if why := p.blocked(m); why != "" {
		p.notice, p.bad = why, true
		return p
	}
	p.target, p.op, p.mode, p.notice = r.s, opUnset, tmodeConfirm, ""
	return p
}

func (p tenantsPage) pickKey(m *Model, msg tea.KeyPressMsg) (page, tea.Cmd) {
	n := len(p.choices)
	switch {
	case key.Matches(msg, m.keys.Prev), key.Matches(msg, m.keys.Up):
		p.pick = (p.pick + n - 1) % n
	case key.Matches(msg, m.keys.Next), key.Matches(msg, m.keys.Down):
		p.pick = (p.pick + 1) % n
	case key.Matches(msg, m.keys.Select):
		return p.choose(p.pick)
	case key.Matches(msg, m.keys.Back):
		p.mode = tmodeList
	}
	return p, nil
}

// choose takes choice i of the picker: a tenant asks for the
// confirmation, other… opens the input.
func (p tenantsPage) choose(i int) (page, tea.Cmd) {
	if p.choices[i] == otherChoice {
		p.mode = tmodeInput
		p.input.SetValue("")
		return p, p.input.Focus()
	}
	p.name, p.op, p.mode = p.choices[i], opAssign, tmodeConfirm
	return p, nil
}

func (p tenantsPage) inputKey(m *Model, msg tea.KeyPressMsg) (page, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Select):
		name := strings.TrimSpace(p.input.Value())
		if err := tenant.ValidName(name); err != nil {
			p.notice, p.bad = err.Error(), true
			return p, nil
		}
		p.input.Blur()
		p.name, p.op, p.mode, p.notice, p.bad = name, opAssign, tmodeConfirm, "", false
		return p, nil
	case key.Matches(msg, m.keys.Back):
		p.input.Blur()
		p.mode, p.notice, p.bad = tmodePick, "", false
		return p, nil
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return p, cmd
}

func (p tenantsPage) confirmKey(m *Model, msg tea.KeyPressMsg) (page, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Confirm):
		p.mode = tmodeRunning
		return p, tea.Sequence(func() tea.Msg { return Busy{On: true} }, p.write(m))
	case key.Matches(msg, m.keys.Back):
		p.mode = tmodeList
	}
	return p, nil
}

// write assigns or unsets in the archive, opened for writing like the
// CLI does it; unset assigns the session by the rules right away.
func (p tenantsPage) write(m *Model) tea.Cmd {
	cfg, now, target, op, name := m.opts.Config, m.opts.Now, p.target, p.op, p.name
	return func() tea.Msg {
		ctx := context.Background()
		st, err := ops.OpenWrite(cfg, logfile.New(cfg.LogPath(), now))
		if err != nil {
			return tenantWrittenMsg{err: err}
		}
		defer func() { _ = st.Close() }()
		short := shortSession(target)
		if op == opAssign {
			if err := st.SetTenant(ctx, target.ID, name); err != nil {
				return tenantWrittenMsg{err: err}
			}
			return tenantWrittenMsg{result: fmt.Sprintf("%s assigned to %s by hand", short, name)}
		}
		if err := st.UnsetTenant(ctx, target.ID); err != nil {
			return tenantWrittenMsg{err: err}
		}
		assign, err := ops.TenantAssigner(cfg)
		if err != nil || assign == nil {
			return tenantWrittenMsg{result: short + ": manual assignment dropped; not assigned (" + cmpErr(err, "no tenants configured") + ")"}
		}
		rev, err := st.Revision(ctx)
		if err != nil {
			return tenantWrittenMsg{err: err}
		}
		if _, err := st.AssignTenants(ctx, store.TenantScope{Since: rev.Revision}, assign); err != nil {
			return tenantWrittenMsg{err: err}
		}
		after, err := st.FindSession(ctx, target.ID)
		if err != nil {
			return tenantWrittenMsg{err: err}
		}
		return tenantWrittenMsg{result: short + ": manual assignment dropped, now " + assignment(after)}
	}
}

func cmpErr(err error, otherwise string) string {
	if err != nil {
		return err.Error()
	}
	return otherwise
}

// shortSession is the session in a message: the start of its native ID
// and its title.
func shortSession(s store.SessionInfo) string {
	id := model.ShortNativeID(s.NativeID)
	if t := s.DisplayName(); t != "" {
		return id + " " + strconv.Quote(t)
	}
	return id
}

// assignment describes the tenant of a session in a line.
func assignment(s store.SessionInfo) string {
	switch {
	case s.Tenant != "":
		return s.Tenant + " (" + s.TenantSource + ")"
	case s.TenantReview != "":
		l := "review: " + s.TenantReview
		if len(s.TenantCandidates) > 0 {
			l += " (" + strings.Join(s.TenantCandidates, ", ") + ")"
		}
		return l
	}
	return "not assigned"
}

// ---- mouse ----

func (p tenantsPage) click(m *Model, msg tea.MouseClickMsg) (page, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return p, nil
	}
	switch p.mode {
	case tmodePick:
		if msg.Y == p.bottomRow(m) {
			_, spans := p.picker(m)
			if i := zone.At(spans, msg.X); i >= 0 {
				return p.choose(i)
			}
		}
		return p, nil
	case tmodeList:
	default:
		return p, nil
	}
	i := p.offset + msg.Y
	if i < 0 || i >= len(p.rows) || !p.rows[i].selectable() {
		return p, nil
	}
	if i != p.row {
		p.row = i
		return p, nil
	}
	return p.startPick(m), nil
}

// bottomRow is the last row of the page in the last rendered height: the
// picker, the input or the confirmation.
func (p tenantsPage) bottomRow(m *Model) int { return m.height - chromeRows - 1 }

// ---- view ----

func (p tenantsPage) cursor(height int) *tea.Cursor {
	if p.mode != tmodeInput {
		return nil
	}
	c := p.input.Cursor()
	if c == nil {
		return nil
	}
	c.X++ // the leading space
	c.Y = height - 1
	return c
}

// tenantsBottom are the rows below the list: rule, detail, status.
const tenantsBottom = 3

func (p tenantsPage) view(m *Model, width, height int) string {
	if m.opts.Config == nil {
		return " " + m.th.Muted.Render("no configuration")
	}
	if !p.loaded {
		return " " + m.th.Muted.Render("loading…")
	}
	avail := max(height-tenantsBottom, 1)
	if p.row < p.offset {
		p.offset = p.row
	}
	if p.row >= p.offset+avail {
		p.offset = p.row - avail + 1
	}
	p.offset = max(0, min(p.offset, max(len(p.rows)-avail, 0)))
	nameW := 8
	idW := 8 // the ID column: a subagent's ID is longer
	for _, r := range p.rows {
		if r.kind == trowTenant {
			nameW = max(nameW, lipgloss.Width(r.text))
		}
		if r.selectable() && r.kind != trowTenant {
			idW = max(idW, len(model.ShortNativeID(r.s.NativeID)))
		}
	}
	lines := make([]string, 0, height)
	for i := p.offset; i < len(p.rows) && len(lines) < avail; i++ {
		lines = append(lines, p.rowLine(m, p.rows[i], i == p.row, nameW, idW, width))
	}
	for len(lines) < avail {
		lines = append(lines, "")
	}
	lines = append(lines, m.th.Rule.Render(strings.Repeat("─", width)))
	lines = append(lines, m.line(" "+p.detail(m), width))
	lines = append(lines, m.line(" "+p.status(m), width))
	return strings.Join(lines, "\n")
}

func (p tenantsPage) rowLine(m *Model, r trow, marked bool, nameW, idW, width int) string {
	switch r.kind {
	case trowHeader:
		title := r.text
		if title == "TENANT" {
			title = pad("TENANT", nameW) + "  SESSIONS"
		}
		return m.line("   "+m.th.Muted.Render(title), width)
	case trowNote:
		return m.line("   "+m.th.Muted.Render(r.text), width)
	}
	mark := " "
	if marked {
		mark = m.th.Mark.Render("▸")
	}
	st := newRowStyle(m.th, marked)
	var line string
	switch r.kind {
	case trowTenant:
		line = st.text.Render(pad(r.text, nameW) + "  " + fmt.Sprintf("%8d", r.sessions))
		if !r.configured {
			line += st.muted.Render("  set by hand, not in the config")
		}
	default:
		s := r.s
		start := "(no start)"
		if !s.StartedAt.IsZero() {
			start = s.StartedAt.In(m.opts.Location).Format("2006-01-02 15:04")
		}
		id := model.ShortNativeID(s.NativeID)
		what := s.TenantReview
		if r.kind == trowManual {
			what = s.Tenant
		}
		line = st.muted.Render(pad(start, 16)+"  "+pad(id, idW)+"  ") + st.text.Render(pad(cut(s.ListName(), 24), 24)) +
			st.muted.Render("  "+pad(cut(session.ShortRepo(s.Repo()), 14), 14)+"  ") + st.strong.Render(pad(what, 9))
		if len(s.TenantCandidates) > 0 {
			line += st.text.Render("  " + strings.Join(s.TenantCandidates, ", "))
		}
	}
	return m.line(mark+" "+st.fill(m.line(line, width-2), width-2), width)
}

// cut shortens s to n cells with an ellipsis.
func cut(s string, n int) string {
	if lipgloss.Width(s) <= n {
		return s
	}
	return ansi.Truncate(s, n, "…")
}

// detail is the line under the rule: what the marked row is and what the
// keys do with it.
func (p tenantsPage) detail(m *Model) string {
	if p.mode == tmodeInput && p.notice != "" && p.bad {
		return m.th.Error.Render(p.notice)
	}
	if p.err != nil {
		return m.th.Error.Render(writeError(p.err))
	}
	r := p.current()
	switch r.kind {
	case trowTenant:
		src := "configured"
		if !r.configured {
			src = "only set by hand, not in the config"
		}
		return m.th.Muted.Render(fmt.Sprintf("%s: %s, %s", r.text, plural(int(r.sessions), "session"), src))
	case trowReview:
		why := "no rule matches and the login names no tenant"
		if r.s.TenantReview == string(tenant.ReasonAmbiguous) {
			why = "rules of " + strings.Join(r.s.TenantCandidates, " and ") + " match"
		}
		return m.th.Muted.Render(r.s.TenantReview + ": " + why + " · enter assigns it by hand")
	case trowManual:
		return m.th.Muted.Render("set by hand to " + r.s.Tenant + " · enter assigns another, x gives it back to the rules")
	}
	return ""
}

// status is the last line: the picker, the input, the confirmation, the
// progress or the notice of the last write.
func (p tenantsPage) status(m *Model) string {
	switch p.mode {
	case tmodePick:
		line, _ := p.picker(m)
		return strings.TrimPrefix(line, " ")
	case tmodeInput:
		return p.input.View()
	case tmodeConfirm:
		what := "assign " + shortSession(p.target) + " to " + m.th.Strong.Render(p.name) + " by hand"
		if p.op == opUnset {
			what = "drop the manual assignment of " + shortSession(p.target) + " (" + p.target.Tenant + "); the rules assign it again"
		}
		return what + "  " + m.th.AccentText.Render("y confirms, esc cancels")
	case tmodeRunning:
		return m.th.Spinner.Render("⠿") + " writing…"
	}
	switch {
	case p.notice != "" && p.bad:
		return m.th.Error.Render(p.notice)
	case p.notice != "":
		return m.th.Strong.Render(p.notice)
	}
	return m.th.Muted.Render("enter assigns the marked session by hand, x drops a manual assignment; both ask first")
}

// picker renders the choices of the pick with the spans for the mouse.
func (p tenantsPage) picker(m *Model) (string, []zone.Span) {
	var b strings.Builder
	b.WriteString(" " + shortSession(p.target) + " to: ")
	spans := make([]zone.Span, 0, len(p.choices))
	for i, name := range p.choices {
		start := lipgloss.Width(b.String())
		text := " " + name + " "
		if i == p.pick {
			text = m.th.Active.Render("[" + name + "]")
		}
		b.WriteString(text + " ")
		spans = append(spans, zone.Span{Start: start, End: lipgloss.Width(b.String())})
	}
	return b.String(), spans
}
