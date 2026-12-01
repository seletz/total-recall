package cli

import (
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

// TestShortID: the short reference is a prefix of the native ID long
// enough to tell sessions apart. OpenCode's session IDs are "ses_", 12 hex
// digits of the creation time (unique per millisecond) and random
// characters; the first 8 characters only change every 17 minutes.
func TestShortID(t *testing.T) {
	tests := []struct{ native, want string }{
		{"7d1e4c20-0010-4000-8000-000000000010", "7d1e4c20"},
		{"agent-a1b2c3d4e5f6a7b8", "agent-a1b2c3d4"},
		{"ses_dcea90fe8ffeKpX3sV9qLm2Rwa", "ses_dcea90fe8ffe"},
		{"short", "short"},
	}
	for _, tt := range tests {
		t.Run(tt.native, func(t *testing.T) {
			if got := shortID(model.Session{NativeID: tt.native}); got != tt.want {
				t.Errorf("shortID = %q, want %q", got, tt.want)
			}
			if got := shortSessionID("opencode:" + tt.native); got != tt.want {
				t.Errorf("shortSessionID = %q, want %q", got, tt.want)
			}
		})
	}
}
