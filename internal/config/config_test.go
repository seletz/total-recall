package config

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/canvas"
	"github.com/seletz/total-recall/internal/dispatch"
	"github.com/seletz/total-recall/internal/figure"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/worktime"
)

// env returns a lookup func over a fixed map.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func baseOpts(t *testing.T, goos string, e map[string]string) Options {
	t.Helper()
	return Options{GOOS: goos, Home: "/home/u", Getenv: env(e)}
}

func TestOpenCodeDefaults(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		file string
		want string
		on   bool
	}{
		{"default", nil, "", "/home/u/.local/share/opencode/opencode.db", false},
		{"xdg data home", map[string]string{"XDG_DATA_HOME": "/x/data"}, "", "/x/data/opencode/opencode.db", false},
		{"file", nil, "[harness.opencode]\nenabled = true\ndb = \"~/oc/opencode.db\"\n", "/home/u/oc/opencode.db", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := baseOpts(t, "darwin", tt.env)
			if tt.file != "" {
				o.ConfigFile = filepath.Join(t.TempDir(), "config.toml")
				if err := os.WriteFile(o.ConfigFile, []byte(tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c, err := Load(o)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if c.Harness.OpenCode.DB != tt.want || c.Harness.OpenCode.Enabled != tt.on {
				t.Errorf("opencode = %+v, want db %q enabled %v", c.Harness.OpenCode, tt.want, tt.on)
			}
			shown := map[string]bool{}
			for _, e := range c.Entries() {
				shown[e.Key] = true
			}
			for _, k := range []string{"harness.opencode.enabled", "harness.opencode.db"} {
				if !shown[k] {
					t.Errorf("config show lacks %s", k)
				}
				if _, ok := Lookup(k); !ok {
					t.Errorf("catalog lacks %s", k)
				}
			}
		})
	}
}

// TestVibeDefaults: the homes follow VIBE_HOME as in Vibe itself, the
// adapter is off by default (#574).
func TestVibeDefaults(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		file string
		want []string
		on   bool
	}{
		{"default", nil, "", []string{"/home/u/.vibe"}, false},
		{"VIBE_HOME", map[string]string{"VIBE_HOME": "/x/vibe"}, "", []string{"/x/vibe"}, false},
		{"VIBE_HOME with ~", map[string]string{"VIBE_HOME": "~/v"}, "", []string{"/home/u/v"}, false},
		{"file", map[string]string{"VIBE_HOME": "/x/vibe"}, "[harness.vibe]\nenabled = true\nhomes = [\"~/.vibe\", \"/y\"]\n", []string{"/home/u/.vibe", "/y"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := baseOpts(t, "darwin", tt.env)
			if tt.file != "" {
				o.ConfigFile = filepath.Join(t.TempDir(), "config.toml")
				if err := os.WriteFile(o.ConfigFile, []byte(tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c, err := Load(o)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if !slices.Equal(c.Harness.Vibe.Homes, tt.want) || c.Harness.Vibe.Enabled != tt.on {
				t.Errorf("vibe = %+v, want homes %q enabled %v", c.Harness.Vibe, tt.want, tt.on)
			}
			shown := map[string]bool{}
			for _, e := range c.Entries() {
				shown[e.Key] = true
			}
			for _, k := range []string{"harness.vibe.enabled", "harness.vibe.homes"} {
				if !shown[k] {
					t.Errorf("config show lacks %s", k)
				}
				if _, ok := Lookup(k); !ok {
					t.Errorf("catalog lacks %s", k)
				}
			}
		})
	}
}

// TestCoworkDefaults: Cowork (Claude Desktop) keeps its local sessions
// below Application Support on macOS and %APPDATA% on Windows; elsewhere
// there is no default. Off by default (#499).
func TestCoworkDefaults(t *testing.T) {
	tests := []struct {
		name, goos string
		env        map[string]string
		file, want string
		on         bool
	}{
		{"macOS", "darwin", nil, "", "/home/u/Library/Application Support/Claude/local-agent-mode-sessions", false},
		{"windows", "windows", map[string]string{"APPDATA": "/appdata"}, "", "/appdata/Claude/local-agent-mode-sessions", false},
		{"windows without APPDATA", "windows", nil, "", "/home/u/AppData/Roaming/Claude/local-agent-mode-sessions", false},
		{"linux", "linux", nil, "", "", false},
		{"file", "linux", nil, "[harness.cowork]\nenabled = true\ndir = \"~/cowork\"\n", "/home/u/cowork", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := baseOpts(t, tt.goos, tt.env)
			if tt.file != "" {
				o.ConfigFile = filepath.Join(t.TempDir(), "config.toml")
				if err := os.WriteFile(o.ConfigFile, []byte(tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c, err := Load(o)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if filepath.ToSlash(c.Harness.Cowork.Dir) != tt.want || c.Harness.Cowork.Enabled != tt.on {
				t.Errorf("cowork = %+v, want dir %q enabled %v", c.Harness.Cowork, tt.want, tt.on)
			}
			shown := map[string]bool{}
			for _, e := range c.Entries() {
				shown[e.Key] = true
			}
			for _, k := range []string{"harness.cowork.enabled", "harness.cowork.dir"} {
				if !shown[k] {
					t.Errorf("config show lacks %s", k)
				}
				if _, ok := Lookup(k); !ok {
					t.Errorf("catalog lacks %s", k)
				}
			}
		})
	}
}

func TestCrushDefaults(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		file string
		want string
		on   bool
	}{
		{"default", nil, "", "/home/u/.local/share/crush", false},
		{"xdg data home", map[string]string{"XDG_DATA_HOME": "/x/data"}, "", "/x/data/crush", false},
		{"crush global data", map[string]string{"CRUSH_GLOBAL_DATA": "/g", "XDG_DATA_HOME": "/x/data"}, "", "/g", false},
		{"file", nil, "[harness.crush]\nenabled = true\ndata_dir = \"~/crush-data\"\n", "/home/u/crush-data", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := baseOpts(t, "darwin", tt.env)
			if tt.file != "" {
				o.ConfigFile = filepath.Join(t.TempDir(), "config.toml")
				if err := os.WriteFile(o.ConfigFile, []byte(tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c, err := Load(o)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if c.Harness.Crush.DataDir != tt.want || c.Harness.Crush.Enabled != tt.on {
				t.Errorf("crush = %+v, want data_dir %q enabled %v", c.Harness.Crush, tt.want, tt.on)
			}
			shown := map[string]bool{}
			for _, e := range c.Entries() {
				shown[e.Key] = true
			}
			for _, k := range []string{"harness.crush.enabled", "harness.crush.data_dir"} {
				if !shown[k] {
					t.Errorf("config show lacks %s", k)
				}
				if _, ok := Lookup(k); !ok {
					t.Errorf("catalog lacks %s", k)
				}
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	tests := []struct {
		name       string
		goos       string
		env        map[string]string
		wantDB     string
		wantConfig string
		wantProj   string
	}{
		{"darwin", "darwin", nil, "/home/u/Library/Application Support/total-recall/archive.db", "/home/u/.config/total-recall/config.toml", "/home/u/.claude/projects"},
		{"linux no xdg", "linux", nil, "/home/u/.local/share/total-recall/archive.db", "/home/u/.config/total-recall/config.toml", "/home/u/.claude/projects"},
		{"linux xdg", "linux", map[string]string{"XDG_DATA_HOME": "/x/data", "XDG_CONFIG_HOME": "/x/cfg"}, "/x/data/total-recall/archive.db", "/x/cfg/total-recall/config.toml", "/home/u/.claude/projects"},
		{"darwin xdg config only", "darwin", map[string]string{"XDG_CONFIG_HOME": "/x/cfg", "XDG_DATA_HOME": "/x/data"}, "/home/u/Library/Application Support/total-recall/archive.db", "/x/cfg/total-recall/config.toml", "/home/u/.claude/projects"},
		{"claude config dir", "linux", map[string]string{"CLAUDE_CONFIG_DIR": "/c"}, "/home/u/.local/share/total-recall/archive.db", "/home/u/.config/total-recall/config.toml", "/c/projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// config file path points to a non-existent default location: defaults apply.
			c, err := Load(baseOpts(t, tt.goos, tt.env))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if c.DB != tt.wantDB {
				t.Errorf("DB = %q, want %q", c.DB, tt.wantDB)
			}
			if c.Path != tt.wantConfig {
				t.Errorf("Path = %q, want %q", c.Path, tt.wantConfig)
			}
			if c.Harness.Claude.ProjectsDir != tt.wantProj {
				t.Errorf("ProjectsDir = %q, want %q", c.Harness.Claude.ProjectsDir, tt.wantProj)
			}
			if c.Timezone != "Europe/Berlin" || c.Backup.KeepDaily != 7 || c.Backup.KeepMonthly != 0 ||
				c.Backup.MinInterval.Duration != 24*time.Hour || !c.Redact.Enabled ||
				c.Ingest.ToolResultMaxBytes != 4096 || c.Ingest.RawMaxBytes != 0 || !c.Ingest.StoreRaw || !c.Ingest.StoreBlobs || !c.Ingest.StoreFileHistory || !c.Ingest.StoreMemory || !c.Harness.Claude.Enabled || !c.Git.Resolve {
				t.Errorf("unexpected defaults: %+v", c)
			}
			if c.Backup.Dir != "/home/u/Documents/total-recall" {
				t.Errorf("Backup.Dir = %q", c.Backup.Dir)
			}
			if got := strings.Join(c.Harness.Claude.Actors.AutomationPrefixes, "|"); got != "Hourly |Weekend watch" {
				t.Errorf("automation prefixes = %q", got)
			}
			if c.Origin("db") != OriginDefault {
				t.Errorf("origin db = %v", c.Origin("db"))
			}
		})
	}
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadFileAndOrigins(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "c.toml", `
db = "~/x/$PROJ/archive.db"
timezone = "UTC"
[backup]
dir = "${BK}/backups"
keep_daily = 3
min_interval = "12h"
[redact]
extra_patterns = ["foo[0-9]+"]
[harness.claude.actors]
peer_prefixes = ["Peer:"]
peer_paste_headers = ["# Task:", "Auftrag:"]
[accounts]
"acc-2" = "private"
"acc-1" = "work"
"org-1" = "work"
`)
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(map[string]string{"PROJ": "p1", "BK": "/b"}), ConfigFile: p})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	checks := []struct {
		key    string
		got    any
		want   any
		origin Origin
	}{
		{"db", c.DB, "/home/u/x/p1/archive.db", OriginFile},
		{"timezone", c.Timezone, "UTC", OriginFile},
		{"backup.dir", c.Backup.Dir, "/b/backups", OriginFile},
		{"backup.keep_daily", c.Backup.KeepDaily, 3, OriginFile},
		{"backup.keep_monthly", c.Backup.KeepMonthly, 0, OriginDefault},
		{"backup.min_interval", c.Backup.MinInterval.Duration, 12 * time.Hour, OriginFile},
		{"redact.enabled", c.Redact.Enabled, true, OriginDefault},
		{"harness.claude.actors.peer_prefixes", strings.Join(c.Harness.Claude.Actors.PeerPrefixes, ","), "Peer:", OriginFile},
		{"harness.claude.actors.peer_paste_headers", strings.Join(c.Harness.Claude.Actors.PeerPasteHeaders, ","), "# Task:,Auftrag:", OriginFile},
		{"accounts", formatAccounts(c.Accounts), `["acc-1" = "work", "acc-2" = "private", "org-1" = "work"]`, OriginFile},
	}
	for _, ck := range checks {
		if ck.got != ck.want {
			t.Errorf("%s = %v, want %v", ck.key, ck.got, ck.want)
		}
		if o := c.Origin(ck.key); o != ck.origin {
			t.Errorf("origin %s = %v, want %v", ck.key, o, ck.origin)
		}
	}
	if c.PathOrigin != OriginFlag {
		t.Errorf("PathOrigin = %v", c.PathOrigin)
	}
	if got := c.AccountName("acc-2"); got != "private" {
		t.Errorf("AccountName(acc-2) = %q", got)
	}
	if got := c.AccountName("other"); got != "" {
		t.Errorf("AccountName(other) = %q", got)
	}
}

func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "c.toml", "db = \"/file/db\"\ntimezone = \"UTC\"\n[backup]\ndir = \"/file/bk\"\n")
	tests := []struct {
		name       string
		env        map[string]string
		flags      Flags
		wantDB     string
		wantDBOrig Origin
		wantBK     string
		wantBKOrig Origin
		wantTZ     string
		wantTZOrig Origin
	}{
		{"file only", map[string]string{"TOTAL_RECALL_CONFIG": p}, Flags{}, "/file/db", OriginFile, "/file/bk", OriginFile, "UTC", OriginFile},
		{"env over file", map[string]string{"TOTAL_RECALL_CONFIG": p, "TOTAL_RECALL_DB": "/env/db", "TOTAL_RECALL_BACKUP_DIR": "~/envbk"}, Flags{}, "/env/db", OriginEnv, "/home/u/envbk", OriginEnv, "UTC", OriginFile},
		{"flag over env", map[string]string{"TOTAL_RECALL_CONFIG": p, "TOTAL_RECALL_DB": "/env/db"}, Flags{DB: "/flag/db", BackupDir: "/flag/bk", Timezone: "America/New_York"}, "/flag/db", OriginFlag, "/flag/bk", OriginFlag, "America/New_York", OriginFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(tt.env), Flags: tt.flags})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if c.DB != tt.wantDB || c.Origin("db") != tt.wantDBOrig {
				t.Errorf("db = %q (%v), want %q (%v)", c.DB, c.Origin("db"), tt.wantDB, tt.wantDBOrig)
			}
			if c.Backup.Dir != tt.wantBK || c.Origin("backup.dir") != tt.wantBKOrig {
				t.Errorf("backup.dir = %q (%v), want %q (%v)", c.Backup.Dir, c.Origin("backup.dir"), tt.wantBK, tt.wantBKOrig)
			}
			if c.Timezone != tt.wantTZ || c.Origin("timezone") != tt.wantTZOrig {
				t.Errorf("timezone = %q (%v), want %q (%v)", c.Timezone, c.Origin("timezone"), tt.wantTZ, tt.wantTZOrig)
			}
			if c.PathOrigin != OriginEnv {
				t.Errorf("PathOrigin = %v", c.PathOrigin)
			}
		})
	}
}

func TestConfigFlagOverEnv(t *testing.T) {
	dir := t.TempDir()
	pf := writeFile(t, dir, "flag.toml", "timezone = \"UTC\"\n")
	pe := writeFile(t, dir, "env.toml", "timezone = \"Asia/Tokyo\"\n")
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(map[string]string{"TOTAL_RECALL_CONFIG": pe}), ConfigFile: pf})
	if err != nil {
		t.Fatal(err)
	}
	if c.Timezone != "UTC" || c.Path != pf || c.PathOrigin != OriginFlag {
		t.Errorf("got tz %q path %q origin %v", c.Timezone, c.Path, c.PathOrigin)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown top key", "dbb = \"x\"\n", "dbb"},
		{"unknown nested key", "[backup]\nkeep_dayly = 3\n", "backup.keep_dayly"},
		{"unknown table", "[nope]\nx = 1\n", "nope"},
		{"bad toml", "db = \n", "toml"},
		{"bad timezone", "timezone = \"Mars/Base\"\n", "timezone"},
		{"bad day start", "day_start = \"4am\"\n", "day_start"},
		{"day start out of range", "day_start = \"24:00\"\n", "day_start"},
		{"day start seconds", "day_start = \"04:00:00\"\n", "day_start"},
		{"bad duration", "[backup]\nmin_interval = \"soon\"\n", "min_interval"},
		{"negative keep", "[backup]\nkeep_daily = -1\n", "keep_daily"},
		{"negative raw max", "[ingest]\nraw_max_bytes = -1\n", "raw_max_bytes"},
		{"bad regex", "[redact]\nextra_patterns = [\"(\"]\n", "extra_patterns"},
		{"bad allow regex", "[redact]\nallow = [\"[\"]\n", "allow"},
		{"wrong type", "[git]\nresolve = \"yes\"\n", "resolve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			_, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestExplicitConfigMissingIsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.toml")
	if _, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: missing}); err == nil {
		t.Error("expected error for missing --config file")
	}
	if _, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(map[string]string{"TOTAL_RECALL_CONFIG": missing})}); err == nil {
		t.Error("expected error for missing TOTAL_RECALL_CONFIG file")
	}
}

func TestExpandPath(t *testing.T) {
	e := env(map[string]string{"A": "/a", "B": "b"})
	tests := []struct{ in, want string }{
		{"", ""},
		{"~", "/home/u"},
		{"~/x", "/home/u/x"},
		{"$A/x", "/a/x"},
		{"${A}/$B", "/a/b"},
		{"/abs/~/x", "/abs/~/x"},
		{"~other/x", "~other/x"},
		{"$UNSET/x", "/x"},
	}
	for _, tt := range tests {
		if got := ExpandPath(tt.in, "/home/u", e); got != tt.want {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLogPath(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(map[string]string{"TOTAL_RECALL_DB": "/d/archive.db"})})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.LogPath(); got != "/d/total-recall.log" {
		t.Errorf("LogPath = %q", got)
	}
	c.Log = "/var/log/tr.log"
	if got := c.LogPath(); got != "/var/log/tr.log" {
		t.Errorf("LogPath = %q", got)
	}
}

func TestLocation(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if loc := c.Location(); loc.String() != "Europe/Berlin" {
		t.Errorf("Location = %v", loc)
	}
}

// TestDayStart checks the parsed day boundary: the default 04:00, a value
// from the file and midnight.
func TestDayStart(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    time.Duration
		wantStr string
	}{
		{"default", "", 4 * time.Hour, "04:00"},
		{"file", "day_start = \"05:30\"\n", 5*time.Hour + 30*time.Minute, "05:30"},
		{"midnight", "day_start = \"00:00\"\n", 0, "00:00"},
		{"one digit hour", "day_start = \"3:15\"\n", 3*time.Hour + 15*time.Minute, "3:15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)}
			if tt.content != "" {
				opts.ConfigFile = writeFile(t, t.TempDir(), "c.toml", tt.content)
			}
			c, err := Load(opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.DayStartOffset(); got != tt.want {
				t.Errorf("DayStartOffset = %s, want %s", got, tt.want)
			}
			if c.DayStart != tt.wantStr {
				t.Errorf("DayStart = %q, want %q", c.DayStart, tt.wantStr)
			}
		})
	}
}

// TestWork checks the [work] table: the core hours as offsets from
// midnight, the daily target and the thresholds, with their defaults.
func TestWork(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		start, end time.Duration
		target     time.Duration
		low, high  time.Duration
		// Weekly bounds and Bundesland; zero values mean the defaults.
		wlow, whigh time.Duration
		bundesland  string
	}{
		{"default", "", 9 * time.Hour, 17 * time.Hour, 8 * time.Hour, 6 * time.Hour, 9 * time.Hour, 0, 0, ""},
		{"file", "[work]\nhours = \"08:30-16:30\"\ntarget = \"7h30m\"\ndaily_low = \"7h\"\ndaily_high = \"8h\"\nweekly_low = \"30h\"\nweekly_high = \"45h\"\nbundesland = \"Bayern\"\n",
			8*time.Hour + 30*time.Minute, 16*time.Hour + 30*time.Minute, 7*time.Hour + 30*time.Minute, 7 * time.Hour, 8 * time.Hour, 30 * time.Hour, 45 * time.Hour, "Bayern"},
		{"hours at day start", "day_start = \"09:00\"\n[work]\nhours = \"09:00-17:00\"\n", 9 * time.Hour, 17 * time.Hour, 8 * time.Hour, 6 * time.Hour, 9 * time.Hour, 0, 0, ""},
		{"equal thresholds", "[work]\ndaily_low = \"8h\"\ndaily_high = \"8h\"\nweekly_low = \"40h\"\nweekly_high = \"40h\"\n", 9 * time.Hour, 17 * time.Hour, 8 * time.Hour, 8 * time.Hour, 8 * time.Hour, 40 * time.Hour, 40 * time.Hour, ""},
		// An unknown Bundesland is kept as written; the holiday package falls back to the nationwide holidays.
		{"unknown bundesland", "[work]\nbundesland = \"Atlantis\"\n", 9 * time.Hour, 17 * time.Hour, 8 * time.Hour, 6 * time.Hour, 9 * time.Hour, 0, 0, "Atlantis"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)}
			if tt.content != "" {
				opts.ConfigFile = writeFile(t, t.TempDir(), "c.toml", tt.content)
			}
			c, err := Load(opts)
			if err != nil {
				t.Fatal(err)
			}
			start, end, err := c.WorkHours()
			if err != nil || start != tt.start || end != tt.end {
				t.Errorf("WorkHours = %s, %s; want %s, %s", start, end, tt.start, tt.end)
			}
			if got := c.Work.Target.Duration; got != tt.target {
				t.Errorf("Target = %s, want %s", got, tt.target)
			}
			if c.Work.DailyLow.Duration != tt.low || c.Work.DailyHigh.Duration != tt.high {
				t.Errorf("thresholds = %s, %s; want %s, %s", c.Work.DailyLow, c.Work.DailyHigh, tt.low, tt.high)
			}
			wlow, whigh, bl := tt.wlow, tt.whigh, tt.bundesland
			if wlow == 0 && whigh == 0 {
				wlow, whigh = DefaultWorkWeeklyLow, DefaultWorkWeeklyHigh
			}
			if bl == "" {
				bl = DefaultWorkBundesland
			}
			if c.Work.WeeklyLow.Duration != wlow || c.Work.WeeklyHigh.Duration != whigh {
				t.Errorf("weekly = %s, %s; want %s, %s", c.Work.WeeklyLow, c.Work.WeeklyHigh, wlow, whigh)
			}
			if c.Work.Bundesland != bl {
				t.Errorf("Bundesland = %q, want %q", c.Work.Bundesland, bl)
			}
		})
	}
}

// TestWorkCount checks the default counting mode of the activity per day.
func TestWorkCount(t *testing.T) {
	for content, humanOnly := range map[string]bool{"": true, "[work]\ncount = \"human\"\n": true, "[work]\ncount = \"all\"\n": false} {
		opts := Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)}
		if content != "" {
			opts.ConfigFile = writeFile(t, t.TempDir(), "c.toml", content)
		}
		c, err := Load(opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Work.HumanOnly(); got != humanOnly {
			t.Errorf("%q: HumanOnly = %v, want %v", content, got, humanOnly)
		}
	}
}

func TestEntries(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(map[string]string{"TOTAL_RECALL_DB": "/env/db"})})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Entry{}
	for _, e := range c.Entries() {
		got[e.Key] = e
	}
	for _, k := range []string{"db", "timezone", "day_start", "log", "backup.dir", "backup.keep_daily", "backup.keep_monthly", "backup.min_interval",
		"redact.enabled", "redact.extra_patterns", "redact.allow", "ingest.tool_result_max_bytes", "ingest.raw_max_bytes", "ingest.store_raw", "ingest.store_blobs", "ingest.store_file_history", "ingest.store_memory",
		"harness.claude.enabled", "harness.claude.projects_dir", "harness.claude.skip_record_types",
		"harness.claude.actors.peer_prefixes", "harness.claude.actors.peer_paste_headers", "harness.claude.actors.automation_prefixes", "git.resolve",
		"work.hours", "work.target", "work.daily_low", "work.daily_high", "work.weekly_low", "work.weekly_high", "work.bundesland", "work.count", "work.block_gap", "accounts"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing entry %q", k)
		}
	}
	if e := got["db"]; e.Value != "/env/db" || e.Origin != OriginEnv {
		t.Errorf("db entry = %+v", e)
	}
	if e := got["backup.min_interval"]; e.Value != "24h0m0s" {
		t.Errorf("min_interval entry = %+v", e)
	}
	if e := got["harness.claude.actors.automation_prefixes"]; e.Value != `["Hourly ", "Weekend watch"]` {
		t.Errorf("automation entry = %+v", e)
	}
}

func TestTemplateParsesToDefaults(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "c.toml", Template)
	for _, goos := range []string{"darwin", "linux"} {
		def, err := Load(Options{GOOS: goos, Home: "/home/u", Getenv: env(nil)})
		if err != nil {
			t.Fatal(err)
		}
		fromTpl, err := Load(Options{GOOS: goos, Home: "/home/u", Getenv: env(nil), ConfigFile: p})
		if err != nil {
			t.Fatalf("template does not load: %v", err)
		}
		de, te := def.Entries(), fromTpl.Entries()
		for i := range de {
			if de[i].Key != te[i].Key || de[i].Value != te[i].Value {
				t.Errorf("%s: template %s = %q, default %q", goos, te[i].Key, te[i].Value, de[i].Value)
			}
		}
	}
}

func TestWriteTemplate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "config.toml")
	if err := WriteTemplate(p); err != nil {
		t.Fatalf("WriteTemplate: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != Template {
		t.Fatalf("content mismatch: %v", err)
	}
	if err := os.WriteFile(p, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = WriteTemplate(p)
	if err == nil || !os.IsExist(err) {
		t.Fatalf("expected exist error, got %v", err)
	}
	b, _ = os.ReadFile(p)
	if string(b) != "mine" {
		t.Error("existing file was overwritten")
	}
}

func TestKeysSection(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "c.toml", `
[keys]
global_quit = "ctrl+q"
stats_days = ["x", "Y"]
`)
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	km, err := c.KeyMap()
	if err != nil {
		t.Fatal(err)
	}
	if got := km.Keys(keys.GlobalQuit); !slices.Equal(got, []string{"ctrl+q"}) {
		t.Errorf("global_quit = %v", got)
	}
	if got := km.Keys(keys.StatsDays); !slices.Equal(got, []string{"x", "Y"}) {
		t.Errorf("stats_days = %v", got)
	}
	if got := km.Keys(keys.StatsWeeks); !slices.Equal(got, []string{"w"}) {
		t.Errorf("stats_weeks = %v (must keep its default)", got)
	}
	entries := map[string]Entry{}
	for _, e := range c.Entries() {
		entries[e.Key] = e
	}
	checks := []struct {
		key, value string
		origin     Origin
	}{
		{"keys.global_quit", `["ctrl+q"]`, OriginFile},
		{"keys.stats_days", `["x", "Y"]`, OriginFile},
		{"keys.stats_weeks", `["w"]`, OriginDefault},
		{"keys.stats_earlier", `["left", ",", "["]`, OriginDefault},
	}
	for _, ck := range checks {
		e, ok := entries[ck.key]
		if !ok {
			t.Errorf("missing entry %q", ck.key)
			continue
		}
		if e.Value != ck.value || e.Origin != ck.origin {
			t.Errorf("%s = %+v, want %q %s", ck.key, e, ck.value, ck.origin)
		}
	}
	// Without a file the map is the defaults.
	d, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if km, err := d.KeyMap(); err != nil || !slices.Equal(km.Keys(keys.GlobalQuit), []string{"q"}) {
		got := km.Keys(keys.GlobalQuit)
		t.Errorf("default global_quit = %v", got)
	}
}

func TestKeysErrors(t *testing.T) {
	tests := []struct {
		name, toml, want string
	}{
		{"unknown action", "[keys]\nstats_zoom = \"z\"\n", `[keys] "stats_zoom": unknown action`},
		{"bad key name", "[keys]\nstats_days = \"ctrl+\"\n", `[keys] stats_days: "ctrl+": empty`},
		{"conflict", "[keys]\nstats_days = \"e\"\n", `"e" is bound to both stats_days and stats_metric`},
		{"global conflict", "[keys]\nsearch_actor = \"q\"\n", `"q" is bound to both global_quit and search_actor`},
		{"reserved", "[keys]\nglobal_quit = [\"q\", \"ctrl+c\"]\n", "reserved"},
		{"wrong type", "[keys]\nglobal_quit = 1\n", "global_quit"},
		{"empty list", "[keys]\nglobal_quit = []\n", "global_quit: no keys"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.toml)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if strings.HasPrefix(tt.name, "wrong type") {
				// A type error is a decode error and fails Load itself.
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("Load error = %v, want containing %q", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load must not fail on [keys]: %v", err)
			}
			if _, err := c.KeyMap(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("KeyMap error = %v, want containing %q", err, tt.want)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.want) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.want)
			}
			if len(c.Entries()) == 0 {
				t.Error("Entries must still render with a bad [keys] table")
			}
		})
	}
}

func TestTUISection(t *testing.T) {
	d, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if want := (TUI{View: "search", Graphics: "auto", Images: "auto", Mouse: true, StatsPeriod: "day", StatsDimension: "project", ActivityWindow: "week", ActivityNewest: "bottom", Reload: Duration{5 * time.Second}}); d.TUI != want {
		t.Errorf("default TUI = %+v, want %+v", d.TUI, want)
	}
	p := writeFile(t, t.TempDir(), "c.toml", `
[tui]
view = "stats"
graphics = "text"
images = "text"
mouse = false
stats_period = "week"
stats_dimension = "agent"
activity_window = "month"
activity_projects = true
activity_newest = "top"
reload = "10s"
`)
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := (TUI{View: "stats", Graphics: "text", Images: "text", Mouse: false, StatsPeriod: "week", StatsDimension: "agent", ActivityWindow: "month", ActivityProjects: true, ActivityNewest: "top", Reload: Duration{10 * time.Second}}); c.TUI != want {
		t.Errorf("TUI = %+v, want %+v", c.TUI, want)
	}
	entries := map[string]Entry{}
	for _, e := range c.Entries() {
		entries[e.Key] = e
	}
	for k, want := range map[string]string{"tui.view": "stats", "tui.graphics": "text", "tui.images": "text", "tui.mouse": "false",
		"tui.stats_period": "week", "tui.stats_dimension": "agent", "tui.activity_window": "month", "tui.activity_projects": "true", "tui.activity_newest": "top", "tui.reload": "10s"} {
		if e := entries[k]; e.Value != want || e.Origin != OriginFile {
			t.Errorf("%s = %+v, want %q from file", k, e, want)
		}
	}
	if e := entries["tui.mouse"]; e.Origin != OriginFile {
		t.Errorf("tui.mouse origin = %s", e.Origin)
	}
	d2, _ := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	for _, e := range d2.Entries() {
		if strings.HasPrefix(e.Key, "tui.") && e.Origin != OriginDefault {
			t.Errorf("%s origin = %s without a file", e.Key, e.Origin)
		}
	}
}

func TestTUIErrors(t *testing.T) {
	tests := []struct {
		name, toml, want string
	}{
		{"view", "[tui]\nview = \"help\"\n", `tui.view "help": use search, stats, activity, config or memory`},
		{"graphics", "[tui]\ngraphics = \"sixel\"\n", `tui.graphics "sixel": use auto, text or kitty`},
		{"images", "[tui]\nimages = \"sixel\"\n", `tui.images "sixel": use auto, text or kitty`},
		{"period", "[tui]\nstats_period = \"year\"\n", `tui.stats_period "year": use day, week or month`},
		{"dimension", "[tui]\nstats_dimension = \"repo\"\n", `tui.stats_dimension "repo": use project, agent or directory`},
		{"window", "[tui]\nactivity_window = \"days\"\n", `tui.activity_window "days": use day, week or month`},
		{"case", "[tui]\nview = \"Stats\"\n", `tui.view "Stats"`},
		{"reload too short", "[tui]\nreload = \"500ms\"\n", `tui.reload 500ms: use 0 to switch the reload off or at least 1s`},
		{"reload negative", "[tui]\nreload = \"-5s\"\n", `tui.reload -5s`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.toml)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on [tui]: %v", err)
			}
			if err := c.ValidateTUI(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("ValidateTUI error = %v, want containing %q", err, tt.want)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.want) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.want)
			}
		})
	}
}

// TestWorkErrors: a bad [work] table loads, but WorkHours and Problems
// report it, so hooks keep running and stats --workday fails clearly.
func TestWorkErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"bad work hours", "[work]\nhours = \"9-17\"\n", "work.hours"},
		{"work hours reversed", "[work]\nhours = \"17:00-09:00\"\n", "work.hours"},
		{"work hours before day start", "day_start = \"10:00\"\n[work]\nhours = \"09:00-17:00\"\n", "work.hours"},
		{"work target zero", "[work]\ntarget = \"0h\"\n", "work.target"},
		{"work target too long", "[work]\ntarget = \"25h\"\n", "work.target"},
		{"work thresholds reversed", "[work]\ndaily_low = \"9h\"\ndaily_high = \"6h\"\n", "work.daily"},
		{"work threshold negative", "[work]\ndaily_low = \"-1h\"\n", "work.daily_low"},
		{"work weekly reversed", "[work]\nweekly_low = \"48h\"\nweekly_high = \"32h\"\n", "work.weekly"},
		{"work weekly negative", "[work]\nweekly_low = \"-1h\"\n", "work.weekly_low"},
		{"work count unknown", "[work]\ncount = \"agents\"\n", "work.count"},
		{"work block gap zero", "[work]\nblock_gap = \"0s\"\n", "work.block_gap"},
		{"work block gap negative", "[work]\nblock_gap = \"-5m\"\n", "work.block_gap"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on [work]: %v", err)
			}
			if _, _, err := c.WorkHours(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("WorkHours error = %v, want containing %q", err, tt.wantErr)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.wantErr) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.wantErr)
			}
		})
	}
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if ps := c.Problems(); ps != nil {
		t.Errorf("Problems of the defaults = %v", ps)
	}
}

// TestWorktime checks the defaults and the parsing of [worktime], including
// the ordered category rules.
func TestWorktime(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.WorktimeSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.MaxGap != 20*time.Minute || s.MinCredit != 3*time.Minute || s.Grid != 15*time.Minute || s.Rounding != worktime.Up || s.Scope != worktime.ScopeCategory || len(s.Rules) != 0 || s.SummaryMaxChars != 200 {
		t.Errorf("defaults = %+v", s)
	}
	content := `[worktime]
max_gap = "30m"
min_credit = "5m"
grid = "6m"
rounding = "nearest"
scope = "project"
summary_max_chars = 80

[[worktime.category]]
name = "kunde"
match = ["https://example.test/kunde/*", "~/src/kunde-*"]

[[worktime.category]]
name = "sonstiges"
match = "*"
`
	c, err = Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: writeFile(t, t.TempDir(), "c.toml", content)})
	if err != nil {
		t.Fatal(err)
	}
	s, err = c.WorktimeSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.MaxGap != 30*time.Minute || s.MinCredit != 5*time.Minute || s.Grid != 6*time.Minute || s.Rounding != worktime.Nearest || s.Scope != worktime.ScopeProject || s.SummaryMaxChars != 80 {
		t.Errorf("file = %+v", s)
	}
	if len(s.Rules) != 2 || s.Rules[0].Name != "kunde" || len(s.Rules[0].Patterns) != 2 || s.Rules[1].Name != "sonstiges" || !s.Rules[1].Matches("anything") {
		t.Errorf("rules = %+v", s.Rules)
	}
	if got := c.Origin("worktime.category"); got != OriginFile {
		t.Errorf("origin of worktime.category = %s", got)
	}
	entries := map[string]Entry{}
	for _, e := range c.Entries() {
		entries[e.Key] = e
	}
	if e := entries["worktime.category"]; e.Value != `[kunde = ["https://example.test/kunde/*", "~/src/kunde-*"], sonstiges = ["*"]]` {
		t.Errorf("category entry = %+v", e)
	}
	if e := entries["worktime.max_gap"]; e.Value != "30m0s" || e.Origin != OriginFile {
		t.Errorf("max_gap entry = %+v", e)
	}
	if e := entries["worktime.summary_max_chars"]; e.Value != "80" || e.Origin != OriginFile {
		t.Errorf("summary_max_chars entry = %+v", e)
	}
}

// TestWorktimeErrors: a bad [worktime] table loads, but Worktime and
// Problems report it.
func TestWorktimeErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"max gap zero", "[worktime]\nmax_gap = \"0m\"\n", "worktime.max_gap"},
		{"min credit negative", "[worktime]\nmin_credit = \"-1m\"\n", "worktime.min_credit"},
		{"min credit above max gap", "[worktime]\nmax_gap = \"5m\"\nmin_credit = \"6m\"\n", "worktime.min_credit"},
		{"grid negative", "[worktime]\ngrid = \"-15m\"\n", "worktime.grid"},
		{"grid too coarse", "[worktime]\ngrid = \"25h\"\n", "worktime.grid"},
		{"rounding unknown", "[worktime]\nrounding = \"ceil\"\n", "worktime.rounding"},
		{"scope unknown", "[worktime]\nscope = \"cell\"\n", "worktime.scope"},
		{"summary length negative", "[worktime]\nsummary_max_chars = -1\n", "worktime.summary_max_chars"},
		{"category without name", "[[worktime.category]]\nmatch = [\"*\"]\n", "worktime.category"},
		{"category without patterns", "[[worktime.category]]\nname = \"a\"\n", "worktime.category"},
		{"category empty pattern", "[[worktime.category]]\nname = \"a\"\nmatch = [\"\"]\n", "worktime.category"},
		{"category twice", "[[worktime.category]]\nname = \"a\"\nmatch = [\"x\"]\n[[worktime.category]]\nname = \"a\"\nmatch = [\"y\"]\n", "worktime.category"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on [worktime]: %v", err)
			}
			if _, err := c.WorktimeSettings(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("WorktimeSettings error = %v, want containing %q", err, tt.wantErr)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.wantErr) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.wantErr)
			}
		})
	}
	// A grid of zero disables rounding, a summary length of zero the
	// limit; both are fine.
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: writeFile(t, t.TempDir(), "c.toml", "[worktime]\ngrid = \"0m\"\nsummary_max_chars = 0\n")})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := c.WorktimeSettings(); err != nil || s.Grid != 0 || s.SummaryMaxChars != 0 {
		t.Errorf("grid 0 = %+v, %v", s, err)
	}
}

// TestChart checks the defaults, the parsing and the validation of [chart]
// and of the category colours.
func TestChart(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.ChartSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != "svg" || s.Scale != 1 || !s.Title || !s.Legend || s.Theme.Background.A != 0 || s.Top != 12 || len(s.Heatmap) != 0 || len(s.Theme.Orange) != 4 || len(s.Theme.Blue) != 4 || len(s.Theme.Palette) != 9 || s.Theme.Text != canvas.Hex(figure.DefaultText) || len(s.CategoryColors) != 0 || s.Lang != figure.EN {
		t.Errorf("defaults = %+v", s)
	}
	content := `[chart]
format = "png"
scale = 2.5
title = false
legend = false
transparent = true
top = 0
heatmap = ["blue", "#ABCDEF"]
lang = "de"

[[worktime.category]]
name = "kunde"
match = "*kunde*"
color = "Orange"

[[worktime.category]]
name = "sonstiges"
match = "*"
`
	c, err = Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: writeFile(t, t.TempDir(), "c.toml", content)})
	if err != nil {
		t.Fatal(err)
	}
	s, err = c.ChartSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != "png" || s.Scale != 2.5 || s.Title || s.Legend || s.Theme.Background.A != 0 || s.Top != 0 || s.Lang != figure.DE {
		t.Errorf("file = %+v", s)
	}
	if want := []color.NRGBA{canvas.Hex("#4e79a7"), canvas.Hex("#abcdef")}; !slices.Equal(s.Heatmap, want) {
		t.Errorf("heatmap = %v, want %v", s.Heatmap, want)
	}
	if len(s.CategoryColors) != 1 || s.CategoryColors["kunde"] != "#f28e2b" {
		t.Errorf("category colours = %v", s.CategoryColors)
	}
	if _, err := c.WorktimeSettings(); err != nil {
		t.Errorf("WorktimeSettings: %v", err)
	}
	entries := map[string]Entry{}
	for _, e := range c.Entries() {
		entries[e.Key] = e
	}
	if e := entries["chart.heatmap"]; e.Value != `["blue", "#ABCDEF"]` || e.Origin != OriginFile {
		t.Errorf("heatmap entry = %+v", e)
	}
	if e := entries["chart.scale"]; e.Value != "2.5" || e.Origin != OriginFile {
		t.Errorf("scale entry = %+v", e)
	}
	if e := entries["chart.lang"]; e.Value != "de" || e.Origin != OriginFile {
		t.Errorf("lang entry = %+v", e)
	}
	if e := entries["worktime.category"]; e.Value != `[kunde = ["*kunde*"] (Orange), sonstiges = ["*"]]` {
		t.Errorf("category entry = %+v", e)
	}
}

// TestChartTheme: background, text, the scales and the palette of [chart]
// reach the settings; "transparent" and the old switch leave the
// background out.
func TestChartTheme(t *testing.T) {
	load := func(content string) ChartSettings {
		t.Helper()
		c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: writeFile(t, t.TempDir(), "c.toml", content)})
		if err != nil {
			t.Fatal(err)
		}
		s, err := c.ChartSettings()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := load("[chart]\nbackground = \"#101010\"\ntext = \"#a0a0a0\"\nscale_orange = [\"#111111\", \"#222222\"]\nscale_blue = [\"blue\", \"#333333\", \"#444444\"]\npalette = [\"red\"]\n")
	if s.Theme.Background != canvas.Hex("#101010") || s.Theme.Text != canvas.Hex("#a0a0a0") {
		t.Errorf("background/text = %v / %v", s.Theme.Background, s.Theme.Text)
	}
	if len(s.Theme.Orange) != 2 || len(s.Theme.Blue) != 3 || s.Theme.Blue[0] != canvas.Hex("#4e79a7") || len(s.Theme.Palette) != 1 || s.Theme.Palette[0] != canvas.Hex("#e15759") {
		t.Errorf("scales = %v %v %v", s.Theme.Orange, s.Theme.Blue, s.Theme.Palette)
	}
	for _, content := range []string{"[chart]\nbackground = \"transparent\"\n", "[chart]\nbackground = \"#101010\"\ntransparent = true\n", "[chart]\nbackground = \"Transparent\"\n"} {
		if s := load(content); s.Theme.Background.A != 0 {
			t.Errorf("%q: background = %v, want transparent", content, s.Theme.Background)
		}
	}
}

// TestChartErrors: a bad [chart] table or category colour loads, but
// ChartSettings and Problems report it.
func TestChartErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"format unknown", "[chart]\nformat = \"jpg\"\n", "chart.format"},
		{"scale zero", "[chart]\nscale = 0\n", "chart.scale"},
		{"scale huge", "[chart]\nscale = 17\n", "chart.scale"},
		{"top negative", "[chart]\ntop = -1\n", "chart.top"},
		{"background bad", "[chart]\nbackground = \"pink\"\n", "chart.background"},
		{"text bad", "[chart]\ntext = \"#12345\"\n", "chart.text"},
		{"scale_orange short", "[chart]\nscale_orange = [\"#aaaaaa\"]\n", "chart.scale_orange"},
		{"scale_blue bad colour", "[chart]\nscale_blue = [\"blue\", \"pink\"]\n", "chart.scale_blue[1]"},
		{"palette empty", "[chart]\npalette = []\n", "chart.palette"},
		{"heatmap bad colour", "[chart]\nheatmap = [\"blue\", \"pink\"]\n", "chart.heatmap[1]"},
		{"heatmap empty colour", "[chart]\nheatmap = [\"\"]\n", "chart.heatmap[0]"},
		{"lang unknown", "[chart]\nlang = \"fr\"\n", "chart.lang"},
		{"category colour", "[[worktime.category]]\nname = \"a\"\nmatch = [\"x\"]\ncolor = \"#12345\"\n", "worktime.category[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on [chart]: %v", err)
			}
			if _, err := c.ChartSettings(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("ChartSettings error = %v, want containing %q", err, tt.wantErr)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.wantErr) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.wantErr)
			}
		})
	}
}

func TestProjects(t *testing.T) {
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.ProjectResolver()
	if err != nil {
		t.Fatal(err)
	}
	if !r.Empty() {
		t.Errorf("default resolver has definitions: %+v", r.Definitions())
	}
	content := `[[project]]
name = "kompass"
description = "Wanderkarten"
color = "blue"
match = ["https://git.invalid/mara/kompass*", "~/src/kompass-*"]

[[project]]
name = "notizbox"
color = "#A1B2C3"
match = "~/notes"

[[project]]
name = "sonstiges"
match = "*"
`
	c, err = Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: writeFile(t, t.TempDir(), "c.toml", content)})
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.ProjectResolver()
	if err != nil {
		t.Fatal(err)
	}
	defs := r.Definitions()
	if len(defs) != 3 || defs[0].Name != "kompass" || defs[0].Description != "Wanderkarten" || defs[0].Color != "#4e79a7" || len(defs[0].Match) != 2 ||
		defs[1].Name != "notizbox" || defs[1].Color != "#a1b2c3" || defs[1].Match[0] != "~/notes" || defs[2].Name != "sonstiges" || defs[2].Color != "" {
		t.Errorf("definitions = %+v", defs)
	}
	// "~" in the patterns is the configured home.
	if got := r.Key("/home/u/notes", true, ""); got != "notizbox" {
		t.Errorf("Key(~/notes) = %q", got)
	}
	if got := r.Key("/home/u/src/kompass-web", false, ""); got != "kompass" {
		t.Errorf("Key(~/src/kompass-web) = %q", got)
	}
	if got := c.Origin("project"); got != OriginFile {
		t.Errorf("origin of project = %s", got)
	}
	entries := map[string]Entry{}
	for _, e := range c.Entries() {
		entries[e.Key] = e
	}
	if e := entries["project"]; e.Value != `[kompass (#4e79a7) = ["https://git.invalid/mara/kompass*", "~/src/kompass-*"], notizbox (#a1b2c3) = ["~/notes"], sonstiges = ["*"]]` || e.Origin != OriginFile {
		t.Errorf("project entry = %+v", e)
	}
	if ps := c.Problems(); len(ps) != 0 {
		t.Errorf("Problems = %v", ps)
	}
}

// TestProjectErrors: a bad [[project]] list loads, but ProjectResolver and
// Problems report it.
func TestProjectErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"without name", "[[project]]\nmatch = [\"*\"]\n", "project[0]"},
		{"without patterns", "[[project]]\nname = \"a\"\n", "project[0]"},
		{"empty pattern", "[[project]]\nname = \"a\"\nmatch = [\"\"]\n", "project[0]"},
		{"bad colour", "[[project]]\nname = \"a\"\ncolor = \"pink\"\nmatch = \"a\"\n", `color "pink"`},
		{"short hex colour", "[[project]]\nname = \"a\"\ncolor = \"#abc\"\nmatch = \"a\"\n", "project[0]"},
		{"second entry", "[[project]]\nname = \"a\"\nmatch = \"a\"\n[[project]]\nname = \"b\"\n", "project[1]"},
		{"twice", "[[project]]\nname = \"a\"\nmatch = [\"x\"]\n[[project]]\nname = \"a\"\nmatch = [\"y\"]\n", `project "a" is listed twice`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on [[project]]: %v", err)
			}
			if _, err := c.ProjectResolver(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("ProjectResolver error = %v, want containing %q", err, tt.wantErr)
			}
			if ps := c.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), tt.wantErr) {
				t.Errorf("Problems = %v, want one containing %q", ps, tt.wantErr)
			}
		})
	}
}

// TestWorkBlockGap checks the default of [work] block_gap and that a file
// value replaces it.
func TestWorkBlockGap(t *testing.T) {
	tests := []struct {
		name, content string
		want          time.Duration
	}{
		{"default", "", 30 * time.Minute},
		{"file", "[work]\nblock_gap = \"45m\"\n", 45 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tt.content)
			c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatal(err)
			}
			if c.Work.BlockGap.Duration != tt.want {
				t.Errorf("block_gap = %s, want %s", c.Work.BlockGap, tt.want)
			}
		})
	}
}

func TestAccountEntriesAndRegistry(t *testing.T) {
	dir := t.TempDir()
	login := filepath.Join(dir, "logins", "kompass-team")
	if err := os.MkdirAll(login, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, login, ".claude.json", `{"oauthAccount":{"accountUuid":"acc-1","organizationUuid":"org-2"}}`)
	reg := writeFile(t, dir, "registry.json", `{"accounts":{"kompass-team":{"group":"firma","dir":"~/logins/kompass-team"}}}`)
	// the registry dir is below the home directory
	p := writeFile(t, dir, "c.toml", `
account_registry = "`+reg+`"
[accounts]
"acc-1" = "kompass-solo"
[[account]]
id = "acc-1"
organization = "org-1"
name = "kompass-alt"
group = "firma"
[[account]]
id = "acc-9"
group = "privat"
`)
	c, err := Load(Options{GOOS: "linux", Home: dir, Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	r, warns, err := c.AccountResolver()
	if err != nil || len(warns) != 0 {
		t.Fatalf("AccountResolver: %v %v", err, warns)
	}
	tests := []struct {
		acc, org, name, group string
	}{
		{"acc-1", "org-1", "kompass-alt", "firma"},
		{"acc-1", "org-7", "kompass-solo", ""},
		{"acc-1", "org-2", "kompass-solo", "firma"}, // the config name wins, the group comes from the registry
		{"acc-9", "", "", "privat"},
	}
	for _, tt := range tests {
		if id := r.Resolve(tt.acc, tt.org); id.Name != tt.name || id.Group != tt.group {
			t.Errorf("Resolve(%s, %s) = %+v, want %s/%s", tt.acc, tt.org, id, tt.name, tt.group)
		}
	}
	if got := c.Origin("account_registry"); got != OriginFile {
		t.Errorf("origin account_registry = %v", got)
	}
}

// TestClaudeProjectsDirs: projects_dir first, then projects_dirs ("~"
// expanded), then with projects_from_registry <dir>/projects of every
// registry entry by name, whether or not it holds a login (#530).
func TestClaudeProjectsDirs(t *testing.T) {
	dir := t.TempDir()
	reg := writeFile(t, dir, "registry.json", `{"accounts":{"zweit":{"dir":"~/.claude-accounts/zweit"},"default":{"dir":"~/.claude"},"ohne":{"group":"x"}}}`)
	for _, tc := range []struct {
		name, body string
		want       []string
		err        bool
	}{
		{"default", "", []string{dir + "/.claude/projects"}, false},
		{"list", `[harness.claude]
projects_dir = "~/a/projects"
projects_dirs = ["~/b/projects", "/c/projects"]
`, []string{dir + "/a/projects", dir + "/b/projects", "/c/projects"}, false},
		{"registry off", `account_registry = "` + reg + `"
`, []string{dir + "/.claude/projects"}, false},
		{"registry", `account_registry = "` + reg + `"
[harness.claude]
projects_dirs = ["/c/projects"]
projects_from_registry = true
`, []string{dir + "/.claude/projects", "/c/projects", dir + "/.claude/projects", dir + "/.claude-accounts/zweit/projects"}, false},
		{"registry missing", `account_registry = "/nonexistent/registry.json"
[harness.claude]
projects_from_registry = true
`, []string{dir + "/.claude/projects"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", tc.body)
			c, err := Load(Options{GOOS: "linux", Home: dir, Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.ClaudeProjectsDirs()
			if (err != nil) != tc.err || strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("ClaudeProjectsDirs = %q, %v; want %q (error %v)", got, err, tc.want, tc.err)
			}
		})
	}
}

func TestAccountEntryValidation(t *testing.T) {
	for name, body := range map[string]string{
		"no selector": "[[account]]\nname = \"x\"\n",
		"no name":     "[[account]]\nid = \"a\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", body)
			if _, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p}); err == nil {
				t.Error("no error")
			}
		})
	}
	p := writeFile(t, t.TempDir(), "c.toml", "account_registry = \"/nonexistent/registry.json\"\n")
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.AccountResolver(); err == nil {
		t.Error("a missing registry is no error")
	}
	if p := c.Problems(); len(p) != 1 || !strings.Contains(p[0].Error(), "account_registry") {
		t.Errorf("Problems = %v, want the registry", p)
	}
}

// TestActorCommandDefaults keeps the configured defaults equal to those the
// detection falls back to (#416: hc send, hc run).
func TestActorCommandDefaults(t *testing.T) {
	c := defaults("linux", "/home/u", func(string) string { return "" })
	a := c.Harness.Claude.Actors
	if !slices.Equal(a.PromptCommands, dispatch.DefaultCommands) {
		t.Errorf("prompt_commands = %v, dispatch default %v", a.PromptCommands, dispatch.DefaultCommands)
	}
	if !slices.Equal(a.SpawnCommands, dispatch.DefaultSpawnCommands) {
		t.Errorf("spawn_commands = %v, dispatch default %v", a.SpawnCommands, dispatch.DefaultSpawnCommands)
	}
	if !slices.Contains(a.PromptCommands, "hc send") || !slices.Contains(a.SpawnCommands, "hc run") {
		t.Errorf("hc missing from the defaults: %v / %v", a.PromptCommands, a.SpawnCommands)
	}
}
