package configview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// tenantRules: every session of the small fixture is acme's, those in
// /w/alpha are globex's as well: ambiguous.
const tenantRules = `
[[tenant]]
name = "acme"
match = "/w/*"

[[tenant]]
name = "globex"
match = "/w/alpha*"

[[tenant]]
name = "hooli"
match = "/nowhere/*"
`

// newTenantEnv is the small fixture with tenantRules, assigned.
func newTenantEnv(t *testing.T) (*testEnv, *store.Store) {
	t.Helper()
	st, db := fixturedb.Small(t)
	h := newTestEnvWith(t, tenantRules, db)
	assign, err := ops.TenantAssigner(h.cfg)
	if err != nil || assign == nil {
		t.Fatalf("TenantAssigner = %v", err)
	}
	if _, err := st.AssignTenants(context.Background(), store.TenantScope{All: true}, assign); err != nil {
		t.Fatal(err)
	}
	return h, st
}

func reviewCount(t *testing.T, st *store.Store) int64 {
	t.Helper()
	c, err := st.TenantCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c.Review
}

func TestTenantsPage(t *testing.T) {
	h, st := newTenantEnv(t)
	review := reviewCount(t, st)
	if review == 0 {
		t.Fatal("the fixture has nothing to review")
	}
	m := drive(t, New(h.options(t)), "tab", "tab", "tab")
	f := frame(m)
	requireContains(t, f, "[tenants]", "TENANT", "SESSIONS", "acme", "globex", "hooli", "REVIEW LIST", "ambiguous", "acme, globex",
		"ambiguous: rules of acme and globex match · enter assigns it by hand")
	// The mark starts on the first session to review; enter picks, the
	// candidates come first.
	m = press(t, m, "enter")
	requireContains(t, frame(m), "to: [acme]", "globex", "hooli", "other…")
	if !m.Focused() {
		t.Error("the picker does not take the keys")
	}
	// tab moves in the picker (not to the next page); enter asks first.
	m = press(t, m, "tab", "enter")
	requireContains(t, frame(m), "to globex by hand", "y confirms, esc cancels")
	// esc leaves it unwritten.
	m = press(t, m, "esc")
	if got := reviewCount(t, st); got != review {
		t.Fatalf("esc wrote: review %d -> %d", review, got)
	}
	m = press(t, m, "enter", "tab", "enter", "y")
	if m.busy {
		t.Error("still busy after the write")
	}
	if got := reviewCount(t, st); got != review-1 {
		t.Errorf("review %d -> %d after the assignment", review, got)
	}
	requireContains(t, frame(m), "assigned to globex by hand", "SET BY HAND (1)", "REVIEW LIST ("+itoa(int(review-1))+")")
}

// TestTenantsPageOther: other… takes a typed name, checks it, asks first.
func TestTenantsPageOther(t *testing.T) {
	h, st := newTenantEnv(t)
	review := reviewCount(t, st)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "enter", "shift+tab", "enter")
	m = press(t, m, "a", " ", "b", "enter")
	requireContains(t, frame(m), `tenant "a b": only letters`)
	m = press(t, m, "backspace", "backspace", "backspace", "i", "n", "i", "t", "e", "c", "h", "enter")
	requireContains(t, frame(m), "to initech by hand", "y confirms")
	m = press(t, m, "y")
	if got := reviewCount(t, st); got != review-1 {
		t.Errorf("review %d -> %d", review, got)
	}
	requireContains(t, frame(m), "initech", "set by hand, not in the config")
}

// TestTenantsPageUnset: x on a manual assignment asks, then the rules
// assign the session again.
func TestTenantsPageUnset(t *testing.T) {
	h, st := newTenantEnv(t)
	review := reviewCount(t, st)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "enter", "enter", "y")
	if got := reviewCount(t, st); got != review-1 {
		t.Fatalf("assign: review %d -> %d", review, got)
	}
	// x on a review row says what it is for and writes nothing.
	m = press(t, m, "x")
	requireContains(t, frame(m), "x drops an assignment made by hand")
	// To the manual row (the last one), x, y.
	for range 20 {
		m = press(t, m, "j")
	}
	m = press(t, m, "x")
	requireContains(t, frame(m), "drop the manual assignment of", "the rules assign it again", "y confirms")
	m = press(t, m, "y")
	if got := reviewCount(t, st); got != review {
		t.Errorf("unset: review %d, want %d", got, review)
	}
	requireContains(t, frame(m), "manual assignment dropped, now review: ambiguous (acme, globex)")
}

// TestTenantsPageBlocked: an archive waiting for its migration is not
// written; maintenance and an old schema are messages, not errors.
func TestTenantsPageBlocked(t *testing.T) {
	h, _ := newTenantEnv(t)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab")
	m.state = state{loaded: true, schema: store.LatestSchemaVersion() - 1, latest: store.LatestSchemaVersion()}
	m = press(t, m, "enter")
	requireContains(t, frame(m), "the archive needs a migration first (actions page, migrate)")
	if m.Focused() {
		t.Error("a blocked page opened the picker")
	}
	for err, want := range map[error]string{
		store.ErrMaintenance:    "the archive is in maintenance; nothing written",
		store.ErrSchemaOutdated: "needs a migration first",
		errors.New("disk full"): "disk full",
	} {
		if got := writeError(err); !strings.Contains(got, want) {
			t.Errorf("writeError(%v) = %q", err, got)
		}
	}
}

// TestTenantsPageNone: without tenants the page says how to get them.
func TestTenantsPageNone(t *testing.T) {
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab", "tab", "tab")
	requireContains(t, frame(m), "no tenants configured", "REVIEW LIST (0)", "nothing to review")
}

// TestTenantsPageMouse: a click marks a session, a second click opens the
// picker, a click on a tenant of the picker asks for the confirmation.
func TestTenantsPageMouse(t *testing.T) {
	h, _ := newTenantEnv(t)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab")
	click := func(x, y int) {
		m = tuitest.Send(t, m, tea.MouseClickMsg{X: x, Y: y + chromeRows, Button: tea.MouseLeft}).(Model)
	}
	// Rows: TENANT, acme, globex, hooli, REVIEW LIST, three sessions.
	click(5, 6)
	if p := m.pages[pageTenants].(tenantsPage); p.row != 6 {
		t.Fatalf("mark on row %d, want 6", p.row)
	}
	click(5, 4) // the header: nothing
	click(5, 6)
	requireContains(t, frame(m), "to: [acme]")
	page := m.pages[pageTenants].(tenantsPage)
	_, spans := page.picker(&m)
	click(spans[1].Start+1, page.bottomRow(&m))
	requireContains(t, frame(m), "to globex by hand", "y confirms")
}

// TestTenantsPageTopBottom: g and home mark the first row, G and end the
// last one of the list.
func TestTenantsPageTopBottom(t *testing.T) {
	h, _ := newTenantEnv(t)
	base := drive(t, New(h.options(t)), "tab", "tab", "tab")
	start := base.pages[pageTenants].(tenantsPage)
	last := 0
	for i, r := range start.rows {
		if r.selectable() {
			last = i
		}
	}
	if start.row == last {
		t.Fatalf("the mark starts on the last row %d already", last)
	}
	for _, k := range []string{"G", "end"} {
		m := press(t, base, k)
		if got := m.pages[pageTenants].(tenantsPage).row; got != last {
			t.Errorf("%s: row %d, want %d", k, got, last)
		}
		for _, up := range []string{"g", "home"} {
			if got := press(t, m, up).pages[pageTenants].(tenantsPage).row; got != 1 {
				t.Errorf("%s after %s: row %d, want 1", up, k, got)
			}
		}
	}
}

// TestShortSession: a subagent is named by enough of its ID to tell it
// from its siblings,
func TestShortSession(t *testing.T) {
	var s store.SessionInfo
	s.NativeID = "agent-a0123456789abcdef"
	s.ParentID = "claude:4f8e1c2a-9b7d-4e21-8a55-0c1d2e3f4a5b"
	if got, want := shortSession(s), "agent-a0123456"; got != want {
		t.Errorf("shortSession = %q, want %q", got, want)
	}
	s.NativeID, s.ParentID, s.Name = "4f8e1c2a-9b7d", "", "Fix"
	if got, want := shortSession(s), `4f8e1c2a "Fix"`; got != want {
		t.Errorf("shortSession = %q, want %q", got, want)
	}
}

// TestTenantsHelpNamesTopBottom: the footer and the help of the tenants
// page name the keys that jump to the ends of the list (#569).
func TestTenantsHelpNamesTopBottom(t *testing.T) {
	h, _ := newTenantEnv(t)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab")
	named := func(bs []key.Binding) bool {
		return slices.ContainsFunc(bs, func(b key.Binding) bool {
			return b.Help().Key == "g/G" && b.Help().Desc == "top/bottom"
		})
	}
	if !named(m.ShortHelp()) {
		t.Errorf("footer lacks g/G: %v", m.ShortHelp())
	}
	var help []string
	for _, b := range slices.Concat(m.FullHelp()...) {
		help = append(help, b.Help().Desc)
	}
	for _, want := range []string{"top of the list", "bottom of the list"} {
		if !slices.Contains(help, want) {
			t.Errorf("help lacks %q: %v", want, help)
		}
	}
}
