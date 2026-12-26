package handoffview

import (
	"charm.land/bubbles/v2/key"

	"github.com/seletz/total-recall/internal/tui/keys"
)

// KeyMap holds the bindings of the view. Scroll exists for the footer only.
type KeyMap struct {
	Up, Down, PageUp, PageDown, Top, Bottom        key.Binding
	Copy, Save, Harness, Lines, Tenant, User, Back key.Binding
	Scroll                                         key.Binding
}

func newKeyMap(m keys.Map) KeyMap {
	return KeyMap{
		Up:       m.Binding(keys.HandoffUp),
		Down:     m.Binding(keys.HandoffDown),
		PageUp:   m.Binding(keys.HandoffPageUp),
		PageDown: m.Binding(keys.HandoffPageDown),
		Top:      m.Binding(keys.HandoffTop),
		Bottom:   m.Binding(keys.HandoffBottom),
		Copy:     m.Binding(keys.HandoffCopy),
		Save:     m.Binding(keys.HandoffSave),
		Harness:  m.Binding(keys.HandoffHarness),
		Lines:    m.Binding(keys.HandoffLines),
		Tenant:   m.Binding(keys.HandoffTenant),
		User:     m.Binding(keys.HandoffUser),
		Back:     m.Binding(keys.GlobalBack),
		Scroll:   m.Group("scroll", keys.HandoffUp, keys.HandoffDown),
	}
}

// ShortHelp returns the bindings of the footer; tenants and lines say
// whether there is a tenant to choose and there are lines to copy.
func (k KeyMap) ShortHelp(tenants, lines bool) []key.Binding {
	h := []key.Binding{k.Copy, k.Save, k.Harness}
	if lines {
		h = append(h, k.Lines)
	}
	if tenants {
		h = append(h, k.Tenant)
	}
	return append(h, k.User, k.Scroll, k.Back)
}

// FullHelp returns the bindings of the help overlay.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Top, k.Bottom},
		{k.Copy, k.Save, k.Harness, k.Lines, k.Tenant, k.User, k.Back},
	}
}
