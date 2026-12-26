package ops

import (
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/ingest"
)

func TestFormatReclassifyInputKinds(t *testing.T) {
	tests := []struct {
		name string
		s    ingest.ReclassifySummary
		want string
	}{
		{"no input kinds", ingest.ReclassifySummary{Examined: 5, Transitions: map[string]int{}}, "reindex --actors: 5 user messages, 0 changed (0s)"},
		{"input kinds", ingest.ReclassifySummary{Examined: 5, InputKinds: 4, Duration: time.Second, Transitions: map[string]int{}}, "reindex --actors: 5 user messages, 0 changed, 4 input kinds set (1s)"},
		{"cleared only", ingest.ReclassifySummary{Examined: 5, InputKinds: 3, InputKindsCleared: 3, Transitions: map[string]int{}}, "reindex --actors: 5 user messages, 0 changed, 3 input kinds cleared (0s)"},
		{"set and cleared", ingest.ReclassifySummary{Examined: 5, InputKinds: 4, InputKindsCleared: 1, Transitions: map[string]int{}}, "reindex --actors: 5 user messages, 0 changed, 3 input kinds set, 1 input kinds cleared (0s)"},
		{"dry run cleared", ingest.ReclassifySummary{Examined: 5, InputKinds: 2, InputKindsCleared: 2, DryRun: true, Transitions: map[string]int{}}, "reindex --actors (dry run): 5 user messages, 0 would change, 2 input kinds would be cleared (0s)"},
		{"dry run", ingest.ReclassifySummary{Examined: 5, InputKinds: 4, DryRun: true, Transitions: map[string]int{}}, "reindex --actors (dry run): 5 user messages, 0 would change, 4 input kinds would be set (0s)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatReclassify(tt.s); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
