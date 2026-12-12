package stats

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// tenantLoader records the dimension and tenant of every series and the
// tenant of every heatmap query.
type tenantLoader struct {
	st     *store.Store
	mu     sync.Mutex
	series []string
	heat   []string
}

func (l *tenantLoader) ActivitySeries(ctx context.Context, f store.ActivityFilter) (store.ActivitySeries, error) {
	l.mu.Lock()
	l.series = append(l.series, f.Dimension.String()+"/"+f.Tenant)
	l.mu.Unlock()
	return l.st.ActivitySeries(ctx, f)
}

func (l *tenantLoader) Stats(ctx context.Context, f store.StatsFilter) (store.Stats, error) {
	l.mu.Lock()
	l.heat = append(l.heat, f.Tenant)
	l.mu.Unlock()
	return l.st.Stats(ctx, f)
}

// TestTenants (#540): with tenants the switches line offers the tenant
// dimension (t, like stats --by tenant) and the tenant filter (T or a
// click on its value, like stats --tenant), which the series and the
// heatmap both apply; switching back comes from the cache. Without
// tenants neither shows and the keys do nothing.
func TestTenants(t *testing.T) {
	st, _ := fixturedb.Activity(t)
	press := func(m Model, keys ...string) Model {
		for _, k := range keys {
			m = tuitest.Send(t, m, tuitest.Key(k)).(Model)
		}
		return m
	}
	l := &tenantLoader{st: st}
	m := New(Options{Loader: l, Now: clock, Location: testfixture.ActivityLocation, Home: home, Tenants: []string{"acme", "globex"}})
	m = tuitest.Drive(t, m, tea.WindowSizeMsg{Width: 140, Height: bodySize.Height}).(Model)
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "tenant: *") || !strings.Contains(f, " tenant ") {
		t.Fatalf("no tenant switch or filter:\n%s", f)
	}
	m = press(m, "t")
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "[tenant]") {
		t.Errorf("t: no tenant dimension:\n%s", f)
	}
	m = press(m, "h", "T")
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "tenant: [acme]") {
		t.Errorf("T: no filter acme:\n%s", f)
	}
	m = tuitest.Send(t, m, tea.MouseClickMsg{X: switchX(t, m, "[acme]"), Y: 0, Button: tea.MouseLeft}).(Model)
	if f := ansi.Strip(m.View().Content); !strings.Contains(f, "tenant: [globex]") {
		t.Errorf("click: no filter globex:\n%s", f)
	}
	_ = press(m, "T")
	if want := []string{"project/", "tenant/", "tenant/acme", "tenant/globex"}; !slices.Equal(l.series, want) {
		t.Errorf("series = %v, want %v (back at all from the cache)", l.series, want)
	}
	if want := []string{"", "acme", "globex"}; !slices.Equal(l.heat, want) {
		t.Errorf("heatmap = %v, want %v", l.heat, want)
	}

	// A narrow line keeps the window: the filter at all gives way, a kept
	// tenant shows.
	narrow := tuitest.Send(t, m, bodySize).(Model)
	narrow = press(narrow, "T") // globex → all
	if f := ansi.Strip(narrow.View().Content); strings.Contains(f, "tenant: *") || !strings.Contains(f, narrow.window.String()) {
		t.Errorf("narrow line at all:\n%s", f)
	}
	if f := ansi.Strip(press(narrow, "T").View().Content); !strings.Contains(f, "tenant: [acme]") {
		t.Errorf("narrow line hides the kept tenant:\n%s", f)
	}

	l = &tenantLoader{st: st}
	m = drive(t, newModel(t, l), "t", "T")
	if f := ansi.Strip(m.View().Content); strings.Contains(f, "tenant") || len(l.series) != 1 {
		t.Errorf("tenant without tenants: series %v\n%s", l.series, f)
	}
}
