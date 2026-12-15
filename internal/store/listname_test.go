package store

import (
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

// TestListName: a title wins; a session without one is named by what it
// is (a subagent of its parent) or where it ran, never left empty.
func TestListName(t *testing.T) {
	tests := []struct {
		name string
		s    model.Session
		want string
	}{
		{"name", model.Session{Name: "Fix the build", AITitle: "x"}, "Fix the build"},
		{"ai title", model.Session{AITitle: "Plan the trip"}, "Plan the trip"},
		{"subagent", model.Session{NativeID: "agent-a0123456789", ParentID: "claude:4f8e1c2a-9b7d-4e21-8a55-0c1d2e3f4a5b"}, "subagent of 4f8e1c2a"},
		{"project", model.Session{Cwd: "/w/alpha"}, "alpha"},
		{"remote", model.Session{GitRemoteURL: "git@example.com:acme/widgets.git", Cwd: "/w/x"}, "acme/widgets"},
		{"nothing", model.Session{}, "(untitled)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (SessionInfo{Session: tt.s}).ListName(); got != tt.want {
				t.Errorf("ListName() = %q, want %q", got, tt.want)
			}
		})
	}
}
