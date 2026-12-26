package stats

import (
	"charm.land/bubbles/v2/key"

	"github.com/seletz/total-recall/internal/tui/keys"
)

// KeyMap holds the bindings of the stats view, built from the effective
// keys (see package keys). The footer shows the grouped bindings (Period,
// Dimension, Range), the help overlay every single one.
type KeyMap struct {
	Day, Week, Month          key.Binding
	Project, Agent, Directory key.Binding
	Earlier, Later            key.Binding
	ZoomOut, ZoomIn           key.Binding
	Metric                    key.Binding
	Heatmap                   key.Binding
	Graphics                  key.Binding
	// Host is the host dimension, only on a pool archive (see Model.pool).
	Host key.Binding
	// Tenant is the tenant dimension, TenantFilter steps the tenant
	// filter; both only with tenants (see Model.tenants).
	Tenant, TenantFilter key.Binding
	// Harness steps the harness filter, only with several harnesses.
	Harness key.Binding
	// Footer groups.
	Period, Dimension, Range key.Binding
}

func newKeyMap(m keys.Map) KeyMap {
	return KeyMap{
		Day:          m.Binding(keys.StatsDays),
		Week:         m.Binding(keys.StatsWeeks),
		Month:        m.Binding(keys.StatsMonths),
		Project:      m.Binding(keys.StatsProject),
		Agent:        m.Binding(keys.StatsAgent),
		Directory:    m.Binding(keys.StatsDirectory),
		Earlier:      m.Binding(keys.StatsEarlier),
		Later:        m.Binding(keys.StatsLater),
		ZoomOut:      m.Binding(keys.StatsZoomOut),
		ZoomIn:       m.Binding(keys.StatsZoomIn),
		Metric:       m.Binding(keys.StatsMetric),
		Heatmap:      m.Binding(keys.StatsHeatmap),
		Graphics:     m.Binding(keys.StatsGraphics),
		Host:         m.Binding(keys.StatsHost),
		Tenant:       m.Binding(keys.StatsTenant),
		TenantFilter: m.Binding(keys.StatsTenantSel),
		Harness:      m.Binding(keys.StatsHarness),
		Period:       m.Group("period", keys.StatsDays, keys.StatsWeeks, keys.StatsMonths),
		Dimension:    m.Group("by", keys.StatsProject, keys.StatsAgent, keys.StatsDirectory),
		Range:        m.Group("range", keys.StatsEarlier, keys.StatsLater, keys.StatsZoomOut, keys.StatsZoomIn),
	}
}

// ShortHelp returns the bindings for the footer: the grouped period,
// dimension and range keys, then the metric and the heatmap, so that they
// can be found (#376). The footer shows the view's hints first, so a
// narrow terminal cuts the global keys, not these.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Period, k.Dimension, k.Range, k.Metric, k.Heatmap}
}

// FullHelp returns every binding for the help overlay, in three columns.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Day, k.Week, k.Month, k.Metric},
		{k.Project, k.Agent, k.Directory, k.Heatmap},
		{k.Earlier, k.Later, k.ZoomOut, k.ZoomIn, k.Graphics},
	}
}
