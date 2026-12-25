package session

import (
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/ops"
)

func TestForkedFromHeader(t *testing.T) {
	want := []string{"forked from vibe:s1"}
	if got := (Model{forkedFrom: "vibe:s1"}).extraHeader(); !slices.Equal(got, want) {
		t.Errorf("header = %q, want %q", got, want)
	}
}

// TestUsageHeader: the header says for each harness what its numbers are.
func TestUsageHeader(t *testing.T) {
	tests := []struct {
		name  string
		usage *ops.SessionUsage
		want  []string
	}{
		{"none", nil, nil},
		{"crush", &ops.SessionUsage{Harness: "crush", Cost: 0.21, ContextTokens: 48200, LastOutputTokens: 5310},
			[]string{"cost $0.21 (sum of the session, Crush)  ·  context 48200 tokens, last output 5310 tokens (last step, Crush)"}},
		{"vibe", &ops.SessionUsage{Harness: "vibe", Sums: true, InputTokens: 1200, CachedInputTokens: 1000, OutputTokens: 80},
			[]string{"tokens 1200 input (1000 cached), 80 output (sum of the session, Vibe)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Model{usage: tt.usage}).extraHeader(); !slices.Equal(got, tt.want) {
				t.Errorf("header = %q, want %q", got, tt.want)
			}
		})
	}
}
