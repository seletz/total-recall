package ops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSetupChecksCowork: with harness.cowork enabled, the line data cowork
// shows whether the sessions directory of Claude Desktop is there and how
// many of its sessions have a local transcript; Cowork has no hooks, so
// there is no hook line (#499).
func TestSetupChecksCowork(t *testing.T) {
	const dir = "Library/Application Support/Claude/local-agent-mode-sessions"
	const org = dir + "/acct/org/"
	tests := []struct {
		name     string
		files    map[string]string // relative to home
		ok, warn bool
		want     string
	}{
		{"nothing", nil, true, true, "~/" + dir + " not found; is Claude Desktop installed and dir right?"},
		{"only cloud sessions", map[string]string{org + "local_a.json": "{}"}, true, true,
			"~/" + dir + ": 1 session, none with a local transcript (newer Cowork sessions run in the cloud)"},
		{"local sessions", map[string]string{
			org + "local_a.json": "{}", org + "local_b.json": "{}",
			org + "local_b/.claude/projects/-sessions-x/s.jsonl": "{}\n",
		}, true, false, "~/" + dir + ": 2 sessions, 1 with a local transcript"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, home := setupEnv(t)
			opts.Config.Harness.Cowork.Enabled = true
			opts.Config.Harness.Cowork.Dir = filepath.Join(home, dir)
			opts.Getenv = func(string) string { return "" }
			for p, text := range tt.files {
				write(t, filepath.Join(home, p), text)
			}
			cs := byName(SetupChecks(opts, time.Now()))
			c, ok := cs["data cowork"]
			if !ok {
				t.Fatalf("no line data cowork: %v", cs)
			}
			if c.OK != tt.ok || c.Warn != tt.warn || c.Text != tt.want {
				t.Errorf("data cowork = %+v, want ok %v warn %v text %q", c, tt.ok, tt.warn, tt.want)
			}
			for name := range cs {
				if strings.HasSuffix(name, " cowork") && name != "data cowork" {
					t.Errorf("unexpected line %q", name)
				}
			}
		})
	}
}

// TestSetupChecksCoworkDisabled: without harness.cowork the line is absent.
func TestSetupChecksCoworkDisabled(t *testing.T) {
	opts, _ := setupEnv(t)
	opts.Getenv = func(string) string { return "" }
	if _, ok := byName(SetupChecks(opts, time.Now()))["data cowork"]; ok {
		t.Error("data cowork without harness.cowork")
	}
}

// TestAdaptersCowork: an enabled cowork harness is read with the others,
// and its label in notes is Cowork.
func TestAdaptersCowork(t *testing.T) {
	opts, home := setupEnv(t)
	cfg := opts.Config
	cfg.Harness.Cowork.Enabled = true
	cfg.Harness.Cowork.Dir = filepath.Join(home, "cowork")
	var names []string
	for _, a := range Adapters(cfg) {
		names = append(names, a.Name())
	}
	if !strings.Contains(strings.Join(names, ","), "cowork") {
		t.Errorf("adapters = %v", names)
	}
	for h, want := range map[string]string{"cowork": "Cowork", "claude-ai": "claude.ai"} {
		if got := HarnessLabel(h); got != want {
			t.Errorf("label %s = %q, want %q", h, got, want)
		}
	}
}
