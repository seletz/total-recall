package ops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const crushAllHooks = `{"hooks":{
 "SessionStart":[{"command":"total-recall ingest --hook --detach"}],
 "TurnEnd":[{"command":"/opt/bin/total-recall ingest --hook --detach"}],
 "SessionEnd":[{"command":"total-recall ingest --hook --detach"},{"command":"total-recall backup --if-older 24h --detach"}]}}`

const crushRC = `# my crush config
hook add SessionStart --command 'total-recall ingest --hook --detach'
hook add TurnEnd \
  --name "archive" \
  --command 'total-recall ingest --hook --detach'
hook add SessionEnd --command 'total-recall ingest --hook --detach'
hook add SessionEnd --command 'total-recall backup --if-older 24h --detach'
`

// TestSetupChecksCrush: with harness.crush enabled, the checks show
// whether Crush runs the hooks (crush.json or crushrc in its global config
// directory) and whether its data directory lists projects; the hook line
// carries the block to copy.
func TestSetupChecksCrush(t *testing.T) {
	now := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		files    map[string]string // relative to home
		env      map[string]string
		wantOK   bool
		wantWarn bool
		wantText string
		data     string // substring of the data line
		dataOK   bool
	}{
		{"nothing", nil, nil, false, false, "~/.config/crush/crush.json not found; add the hook block (c copies it)", "~/.local/share/crush: no projects yet", true},
		{"all hooks in crush.json", map[string]string{".config/crush/crush.json": crushAllHooks}, nil, true, false, "~/.config/crush/crush.json: SessionStart, TurnEnd, SessionEnd", "", true},
		{"hooks in crushrc", map[string]string{".config/crush/crushrc": crushRC}, nil, true, false, "~/.config/crush/crushrc: SessionStart, TurnEnd, SessionEnd", "", true},
		{"missing TurnEnd and the backup", map[string]string{".config/crush/crush.json": `{"hooks":{"SessionStart":[{"command":"total-recall ingest --hook"}],"SessionEnd":[{"command":"total-recall ingest --hook"}]}}`}, nil,
			false, false, "~/.config/crush/crush.json lacks TurnEnd, SessionEnd; add the hook block (c copies it)", "", true},
		{"no hooks key", map[string]string{".config/crush/crush.json": `{"providers":{}}`}, nil, false, false, "~/.config/crush/crush.json lacks SessionStart, TurnEnd, SessionEnd", "", true},
		{"invalid JSON", map[string]string{".config/crush/crush.json": `{`}, nil, false, false, "~/.config/crush/crush.json: invalid JSON", "", true},
		{"CRUSH_GLOBAL_CONFIG", map[string]string{"cg/crush.json": crushAllHooks}, map[string]string{"CRUSH_GLOBAL_CONFIG": "cg"}, true, false, "~/cg/crush.json: SessionStart", "", true},
		{"XDG_CONFIG_HOME", map[string]string{"xdg/crush/crush.json": crushAllHooks}, map[string]string{"XDG_CONFIG_HOME": "xdg"}, true, false, "~/xdg/crush/crush.json: SessionStart", "", true},
		{"crushrc without our hooks", map[string]string{".config/crush/crushrc": "set_option tui.compact true\n"}, nil,
			false, false, "~/.config/crush/crushrc lacks SessionStart, TurnEnd, SessionEnd; add the hook lines (c copies them)", "", true},
		{"event names as Crush folds them", map[string]string{".config/crush/crushrc": strings.NewReplacer("SessionStart", "session_start", "TurnEnd", "TURNEND", "SessionEnd", "sessionend").Replace(crushRC)}, nil,
			true, false, "~/.config/crush/crushrc: SessionStart, TurnEnd, SessionEnd", "", true},
		{"lower case keys in crush.json", map[string]string{".config/crush/crush.json": strings.NewReplacer(`"SessionStart"`, `"session_start"`, `"TurnEnd"`, `"turnend"`).Replace(crushAllHooks)}, nil,
			true, false, "~/.config/crush/crush.json: SessionStart, TurnEnd, SessionEnd", "", true},
		{"hooks split over both files", map[string]string{
			".config/crush/crush.json": `{"hooks":{"SessionStart":[{"command":"total-recall ingest --hook --detach"}]}}`,
			".config/crush/crushrc":    "hook add TurnEnd --command 'total-recall ingest --hook --detach'\nhook add SessionEnd --command 'total-recall ingest --hook --detach'\nhook add SessionEnd --command 'total-recall backup --if-older 24h --detach'\n"}, nil,
			true, false, "~/.config/crush/crush.json + crushrc: SessionStart, TurnEnd, SessionEnd", "", true},
		{"projects with a database", map[string]string{
			".local/share/crush/projects.json": `{"projects":[{"path":"/p/a","data_dir":"HOME/a/.crush"},{"path":"/p/b","data_dir":"HOME/b/.crush"}]}`,
			"a/.crush/crush.db":                "x"}, nil, false, false, "", "~/.local/share/crush/projects.json: 2 projects, 1 database", true},
		{"broken projects.json", map[string]string{".local/share/crush/projects.json": `[`}, nil, false, false, "", "~/.local/share/crush/projects.json: invalid JSON", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, home := setupEnv(t)
			opts.Config.Harness.Crush.Enabled = true
			opts.Config.Harness.Crush.DataDir = filepath.Join(home, ".local", "share", "crush")
			env := map[string]string{}
			for k, v := range tt.env {
				env[k] = filepath.Join(home, v)
			}
			opts.Getenv = func(k string) string { return env[k] }
			for p, text := range tt.files {
				write(t, filepath.Join(home, p), strings.ReplaceAll(text, "HOME", home))
			}
			cs := byName(SetupChecks(opts, now))
			c, ok := cs["hooks crush"]
			if !ok {
				t.Fatalf("no line hooks crush: %v", cs)
			}
			if tt.wantText != "" && (c.OK != tt.wantOK || c.Warn != tt.wantWarn || !strings.Contains(c.Text, tt.wantText)) {
				t.Errorf("hooks crush = %+v, want ok %v warn %v text %q", c, tt.wantOK, tt.wantWarn, tt.wantText)
			}
			// A crushrc alone gets the lines in its syntax, else the JSON block.
			_, hasJSON := tt.files[".config/crush/crush.json"]
			_, hasRC := tt.files[".config/crush/crushrc"]
			switch {
			case hasRC && !hasJSON:
				if !strings.Contains(c.Block, "hook add TurnEnd --command 'total-recall ingest --hook --detach'") || !strings.Contains(c.BlockTitle, "crushrc") {
					t.Errorf("hooks crush block for a crushrc = %q / %q", c.BlockTitle, c.Block)
				}
			default:
				if !strings.Contains(c.Block, `"TurnEnd"`) || !strings.Contains(c.BlockTitle, "crush.json") {
					t.Errorf("hooks crush block = %q / %q", c.BlockTitle, c.Block)
				}
			}
			d := cs["data crush"]
			if tt.data != "" && (!strings.Contains(d.Text, tt.data) || d.OK != tt.dataOK) {
				t.Errorf("data crush = %+v, want %q ok %v", d, tt.data, tt.dataOK)
			}
		})
	}
}

// TestSetupChecksCrushDisabled: without harness.crush the lines are absent,
// and the Claude hook line carries its block.
func TestSetupChecksCrushDisabled(t *testing.T) {
	opts, _ := setupEnv(t)
	opts.Getenv = func(string) string { return "" }
	cs := byName(SetupChecks(opts, time.Now()))
	if _, ok := cs["hooks crush"]; ok {
		t.Error("hooks crush shown while crush is disabled")
	}
	if _, ok := cs["data crush"]; ok {
		t.Error("data crush shown while crush is disabled")
	}
	if h := cs["hooks"]; !strings.Contains(h.Block, `"SubagentStop"`) || !strings.Contains(h.BlockTitle, "settings.json") {
		t.Errorf("hooks block = %q / %q", h.BlockTitle, h.Block)
	}
	if m := cs["mcp"]; !strings.Contains(m.Block, "claude mcp add") {
		t.Errorf("mcp block = %q", m.Block)
	}
}
