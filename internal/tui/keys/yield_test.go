package keys

import (
	"slices"
	"testing"

	"charm.land/bubbles/v2/key"
)

// A default added later never turns a [keys] table that worked before into
// an error: the key of the user wins and the new action loses it.
func TestNewDefaultsYield(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string][]string
		action    string
		keys      []string
		yields    []Yield
	}{
		{"nothing set", nil, SessionHandoff, []string{"h"}, nil},
		{"session action on h", map[string][]string{SessionMemory: {"h"}}, SessionHandoff, []string{}, []Yield{{SessionHandoff, "h", SessionMemory}}},
		{"memory action on h", map[string][]string{MemoryDiff: {"h"}}, MemoryHandoff, []string{}, []Yield{{MemoryHandoff, "h", MemoryDiff}}},
		{"global action on a key of the view", map[string][]string{GlobalReload: {"c"}, SearchTypeToolCall: {"x"}, ActivityCurrent: {"x"}, MemoryBase: {"x"}, ConfigCopy: {"X"}}, HandoffCopy, []string{"y"}, []Yield{{HandoffCopy, "c", GlobalReload}}},
		{"own binding of the new action", map[string][]string{SessionHandoff: {"H"}, SessionMemory: {"h"}}, SessionHandoff, []string{"H"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := Resolve(tt.overrides)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Keys(tt.action); !slices.Equal(got, tt.keys) {
				t.Errorf("keys of %s = %q, want %q", tt.action, got, tt.keys)
			}
			if got := Yielded(tt.overrides); !slices.Equal(got, tt.yields) {
				t.Errorf("Yielded = %+v, want %+v", got, tt.yields)
			}
		})
	}
}

// Two keys the user set on the same key are still an error.
func TestOwnBindingsStillConflict(t *testing.T) {
	if _, err := Resolve(map[string][]string{SessionHandoff: {"h"}, SessionMemory: {"h"}}); err == nil {
		t.Error("no conflict")
	}
}

// An action without a key keeps a footer hint a click presses.
func TestUnboundIsClickable(t *testing.T) {
	m, err := Resolve(map[string][]string{SessionMemory: {"h"}})
	if err != nil {
		t.Fatal(err)
	}
	b := m.Binding(SessionHandoff)
	if !b.Enabled() || b.Help().Key != "click" || b.Help().Desc != "handoff" {
		t.Fatalf("binding %v %+v", b.Enabled(), b.Help())
	}
	shown := Shown(b)
	if len(shown) != 1 || !key.Matches(Press(shown[0]), b) {
		t.Errorf("a click presses %q, which does not match", shown)
	}
	if key.Matches(Press("h"), b) {
		t.Error("h still matches")
	}
}
