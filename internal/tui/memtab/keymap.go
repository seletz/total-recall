package memtab

import (
	"charm.land/bubbles/v2/key"

	"github.com/seletz/total-recall/internal/tui/keys"
)

// KeyMap holds the bindings of the memory tab: the keys of the memory
// viewer for moving, the open key under its own description.
type KeyMap struct {
	Up, Down, PageUp, PageDown, Open key.Binding
	Move                             key.Binding
	// Tenant steps the tenant filter; only with tenants (Model.tenants).
	Tenant key.Binding
	// Handoff opens the handoff view of the marked project.
	Handoff key.Binding
}

func newKeyMap(m keys.Map) KeyMap {
	open := m.Binding(keys.MemoryOpen)
	handoff := m.Binding(keys.MemoryHandoff)
	tenant := m.Binding(keys.MemoryTenant)
	return KeyMap{
		Up:       m.Binding(keys.MemoryUp),
		Down:     m.Binding(keys.MemoryDown),
		PageUp:   m.Binding(keys.MemoryPageUp),
		PageDown: m.Binding(keys.MemoryPageDown),
		Open:     key.NewBinding(key.WithKeys(open.Keys()...), key.WithHelp(open.Help().Key, "open memory")),
		Tenant:   key.NewBinding(key.WithKeys(tenant.Keys()...), key.WithHelp(tenant.Help().Key, "tenant")),
		Handoff:  key.NewBinding(key.WithKeys(handoff.Keys()...), key.WithHelp(handoff.Help().Key, "handoff")),
		Move:     m.Group("move", keys.MemoryUp, keys.MemoryDown),
	}
}

// ShortHelp returns the bindings of the footer.
func (k KeyMap) ShortHelp() []key.Binding { return []key.Binding{k.Move, k.Open, k.Handoff} }

// FullHelp returns the bindings of the help overlay.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{{k.Up, k.Down, k.PageUp, k.PageDown, k.Open, k.Handoff}}
}
