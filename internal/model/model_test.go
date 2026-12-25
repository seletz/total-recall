package model

import "testing"

func TestValid(t *testing.T) {
	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{"kind message", KindMessage.Valid(), true},
		{"kind meta", KindMeta.Valid(), true},
		{"kind unknown", Kind("note").Valid(), false},
		{"kind empty", Kind("").Valid(), false},
		{"actor human", ActorHuman.Valid(), true},
		{"actor tool", ActorTool.Valid(), true},
		{"actor unknown", Actor("robot").Valid(), false},
		{"role user", ValidRole("user"), true},
		{"role tool", ValidRole("tool"), true},
		{"role unknown", ValidRole("bot"), false},
		{"role empty", ValidRole(""), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestShortNativeID(t *testing.T) {
	tests := []struct{ id, want string }{
		{"4f8e1c2a-9b7d-4e21-8a55-0c1d2e3f4a5b", "4f8e1c2a"},
		{"agent-a0123456789abcdef", "agent-a0123456"},
		{"agent-a01", "agent-a01"},
		{"child-0c0a5500000000000000b001", "child-0c0a5500"},
		{"ses_0123456789abcdefgh", "ses_0123456789ab"},
		{"short", "short"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := ShortNativeID(tt.id); got != tt.want {
			t.Errorf("ShortNativeID(%q) = %q, want %q", tt.id, got, tt.want)
		}
	}
}
