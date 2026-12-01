package ops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSetupChecksOpenCode: with harness.opencode enabled, the checks show
// whether OpenCode loads our plugin naming the configured database, and
// whether that database exists; the plugin line carries the plugin to copy.
func TestSetupChecksOpenCode(t *testing.T) {
	now := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	const db = ".local/share/opencode/opencode.db"
	plugin := func(home, dbPath string) string { return OpenCodePlugin("total-recall", "~/"+dbPath) }
	tests := []struct {
		name     string
		files    func(home string) map[string]string // relative to home
		env      map[string]string
		wantOK   bool
		wantText string
		data     string
		dataOK   bool
		dataWarn bool
	}{
		{"nothing", nil, nil, false, "~/.config/opencode/plugins/total-recall.js not found; save the plugin there (c copies it)",
			"~/.local/share/opencode/opencode.db not found yet", true, true},
		{"plugin and database", func(h string) map[string]string {
			return map[string]string{".config/opencode/plugins/total-recall.js": plugin(h, db), db: "x"}
		}, nil, true, "~/.config/opencode/plugins/total-recall.js: after every turn", "~/.local/share/opencode/opencode.db", true, false},
		{"another plugin under our name", func(h string) map[string]string {
			return map[string]string{".config/opencode/plugins/total-recall.js": "export default {}"}
		}, nil, false, "~/.config/opencode/plugins/total-recall.js is not the total-recall plugin; replace it (c copies it)", "", true, true},
		{"plugin names another database", func(h string) map[string]string {
			return map[string]string{".config/opencode/plugins/total-recall.js": plugin(h, "old/opencode.db")}
		}, nil, false, "~/.config/opencode/plugins/total-recall.js names another database; write it again (c copies it)", "", true, true},
		{"plugin with the absolute path", func(h string) map[string]string {
			return map[string]string{".config/opencode/plugins/total-recall.js": OpenCodePlugin("total-recall", filepath.Join(h, db))}
		}, nil, true, "~/.config/opencode/plugins/total-recall.js: after every turn", "", true, true},
		{"XDG_CONFIG_HOME", func(h string) map[string]string {
			return map[string]string{"xdg/opencode/plugins/total-recall.js": plugin(h, db)}
		}, map[string]string{"XDG_CONFIG_HOME": "xdg"}, true, "~/xdg/opencode/plugins/total-recall.js: after every turn", "", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, home := setupEnv(t)
			opts.Config.Harness.OpenCode.Enabled = true
			opts.Config.Harness.OpenCode.DB = filepath.Join(home, db)
			env := map[string]string{}
			for k, v := range tt.env {
				env[k] = filepath.Join(home, v)
			}
			opts.Getenv = func(k string) string { return env[k] }
			if tt.files != nil {
				for p, text := range tt.files(home) {
					write(t, filepath.Join(home, p), text)
				}
			}
			cs := byName(SetupChecks(opts, now))
			c, ok := cs["plugin opencode"]
			if !ok {
				t.Fatalf("no line plugin opencode: %v", cs)
			}
			if c.OK != tt.wantOK || c.Text != tt.wantText {
				t.Errorf("plugin opencode = %+v, want ok %v text %q", c, tt.wantOK, tt.wantText)
			}
			if !strings.Contains(c.Block, OpenCodePluginMarker) || !strings.Contains(c.Block, `const DB = home("~/.local/share/opencode/opencode.db")`) ||
				!strings.HasPrefix(c.BlockTitle, "plugin for ~/") || !strings.HasSuffix(c.BlockTitle, "total-recall.js (opencode)") {
				t.Errorf("plugin opencode block = %q / %.80q", c.BlockTitle, c.Block)
			}
			d := cs["data opencode"]
			if tt.data != "" && (!strings.Contains(d.Text, tt.data) || d.OK != tt.dataOK || d.Warn != tt.dataWarn) {
				t.Errorf("data opencode = %+v, want %q ok %v warn %v", d, tt.data, tt.dataOK, tt.dataWarn)
			}
		})
	}
}

// TestSetupChecksOpenCodeDisabled: without harness.opencode the lines are absent.
func TestSetupChecksOpenCodeDisabled(t *testing.T) {
	opts, _ := setupEnv(t)
	opts.Getenv = func(string) string { return "" }
	cs := byName(SetupChecks(opts, time.Now()))
	if _, ok := cs["plugin opencode"]; ok {
		t.Error("plugin opencode without harness.opencode")
	}
	if _, ok := cs["data opencode"]; ok {
		t.Error("data opencode without harness.opencode")
	}
}
