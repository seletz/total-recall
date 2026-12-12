package activity

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/dayview"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// scopeLoader records the host and tenant of every workday query.
type scopeLoader struct {
	st     *store.Store
	mu     sync.Mutex
	scopes []string
}

func (l *scopeLoader) Workday(ctx context.Context, f store.WorkdayFilter) ([]store.Workday, error) {
	l.mu.Lock()
	l.scopes = append(l.scopes, f.Host+"/"+f.Tenant)
	l.mu.Unlock()
	return l.st.Workday(ctx, f)
}

func (l *scopeLoader) ProjectDays(ctx context.Context, f store.WorkdayFilter) ([]store.ProjectDay, error) {
	return l.st.ProjectDays(ctx, f)
}

// TestTenantFilter (#540): with tenants the switches line has a tenant
// filter; T steps it (all, then every tenant), each step queries the days
// of that tenant (never the cached days of another), back at all the
// days come from the cache. The day view opens on the tenant. The host
// filter keeps its days apart the same way.
func TestTenantFilter(t *testing.T) {
	st, _ := fixturedb.Activity(t)
	l := &scopeLoader{st: st}
	m := New(Options{Loader: l, Now: clock, Location: testfixture.ActivityLocation, DayStart: 4 * time.Hour, Work: work, HumanOnly: true,
		Tenants: []string{"acme", "globex"}, Hosts: []string{"host-a", "host-b"}})
	m = drive(t, m)
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "tenant: *") || !strings.Contains(f, "host: *") {
		t.Fatalf("no tenant or host filter:\n%s", f)
	}
	m = drive(t, m, "T")
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "tenant: [acme]") {
		t.Errorf("T: no tenant acme:\n%s", frame)
	}
	var open tea.Msg
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		open = cmd()
	}
	if o, ok := open.(dayview.Open); !ok || o.Tenant != "acme" {
		t.Errorf("enter = %#v, want an Open of tenant acme", open)
	}
	m = drive(t, m, "T", "T", "H")
	// Back at all; at 100 columns tenant: * gives way to the window.
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "host: [host-a]") || strings.Contains(f, "tenant: [") {
		t.Errorf("after T T H:\n%s", f)
	}
	want := []string{"/", "/acme", "/globex", "host-a/"}
	if !slices.Equal(l.scopes, want) {
		t.Errorf("queries = %v, want %v (back at all from the cache)", l.scopes, want)
	}
}

// TestNoTenantFilter: without tenants there is no tenant filter, and T
// does nothing.
func TestNoTenantFilter(t *testing.T) {
	st, _ := fixturedb.Activity(t)
	l := &scopeLoader{st: st}
	m := drive(t, newModel(t, l), "T")
	if strings.Contains(ansi.Strip(m.View().Content), "tenant") || len(l.scopes) != 1 {
		t.Errorf("tenant without tenants: queries %v\n%s", l.scopes, ansi.Strip(m.View().Content))
	}
}

// TestTenantFilterNarrow: at 80 columns the filter at all gives way to the
// window label; a kept tenant always shows, in the status line in full.
func TestTenantFilterNarrow(t *testing.T) {
	st, _ := fixturedb.Activity(t)
	m := New(Options{Loader: &scopeLoader{st: st}, Now: clock, Location: testfixture.ActivityLocation, DayStart: 4 * time.Hour, Work: work, HumanOnly: true,
		Tenants: []string{"acme"}})
	m = tuitest.Drive(t, m, tea.WindowSizeMsg{Width: 80, Height: 20}).(Model)
	if f := ansi.Strip(m.View().Content); strings.Contains(f, "tenant") || !strings.Contains(f, m.windowID()) {
		t.Errorf("at all:\n%s", f)
	}
	// The switches line cuts the kept tenant at 80 columns; the status
	// line names it.
	m = tuitest.Send(t, m, tuitest.Key("T")).(Model)
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "tenant: ") || !strings.Contains(f, "human only · tenant acme") {
		t.Errorf("kept tenant hidden:\n%s", f)
	}
}
