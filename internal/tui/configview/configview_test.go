package configview

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/pool"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// bodySize is the window size the app shell hands the view at 100×30.
var bodySize = tea.WindowSizeMsg{Width: tuitest.Width, Height: tuitest.Height - 4}

// testEnv is a config view on the Small fixture with a config file, a log
// and a Claude Code settings file below a temporary home.
type testEnv struct {
	home     string
	cfg      *config.Config
	db       string
	settings string
	env      map[string]string
	// found is what LookPath returns for total-recall; empty is "not on
	// PATH". exe is the running binary, version what the found one says.
	found, exe, version string
}

func newTestEnv(t *testing.T, extra string) *testEnv {
	t.Helper()
	_, db := fixturedb.Small(t)
	return newTestEnvWith(t, extra, db)
}

// newActivityEnv is newTestEnv on the Activity fixture, whose directories
// resolve to repositories (alpha with a worktree and beta) or not (gamma).
func newActivityEnv(t *testing.T, extra string) *testEnv {
	t.Helper()
	_, db := fixturedb.Activity(t)
	return newTestEnvWith(t, extra, db)
}

func newTestEnvWith(t *testing.T, extra, db string) *testEnv {
	t.Helper()
	home := t.TempDir()
	h := &testEnv{home: home, db: db, settings: filepath.Join(home, ".claude", "settings.json"), env: map[string]string{}}
	h.env["XDG_CONFIG_HOME"] = filepath.Join(home, ".config")
	dir := filepath.Join(home, ".config", "total-recall")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The template keeps its own [backup] table; the overrides go in
	// front of the first table, so they stay top-level keys.
	content := strings.Replace(config.Template, "\n[backup]", "\ndb = "+quote(db)+"\n"+extra+"\n[backup]", 1)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	return h
}

func quote(s string) string { return `"` + s + `"` }

func (h *testEnv) reload(t *testing.T) {
	t.Helper()
	cfg, err := config.Load(config.Options{GOOS: "linux", Home: h.home, Getenv: func(k string) string { return h.env[k] },
		Hostname: func() (string, error) { return "host-b", nil }})
	if err != nil {
		t.Fatal(err)
	}
	h.cfg = cfg
}

// writeSettings writes a Claude Code settings file with hooks for the
// events given (ingest everywhere, the backup on SessionEnd).
func (h *testEnv) writeSettings(t *testing.T, events ...string) {
	t.Helper()
	var parts []string
	for _, ev := range events {
		hooks := `{ "type": "command", "command": "total-recall ingest --hook --detach" }`
		if ev == "SessionEnd" {
			hooks += `, { "type": "command", "command": "total-recall backup --if-older 24h --detach" }`
		}
		parts = append(parts, `"`+ev+`": [ { "hooks": [ `+hooks+` ] } ]`)
	}
	content := `{ "theme": "dark", "hooks": { ` + strings.Join(parts, ", ") + ` } }`
	if err := os.MkdirAll(filepath.Dir(h.settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.settings, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h *testEnv) options(t *testing.T) Options {
	t.Helper()
	st, err := store.OpenReadOnly(h.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return Options{
		Config: h.cfg, Store: st, Location: time.UTC, Now: tuitest.Clock, Home: h.home, Version: "1.2.0",
		Getenv:       func(k string) string { return h.env[k] },
		SettingsFile: h.settings,
		ClaudeJSON:   filepath.Join(h.home, ".claude.json"),
		ProjectDir:   h.home,
		LookPath: func(file string) (string, error) {
			if file != "total-recall" {
				return "", exec.ErrNotFound
			}
			if h.found == "" {
				return "", os.ErrNotExist
			}
			return h.found, nil
		},
		Executable: func() (string, error) { return h.exe, nil },
		VersionOf:  func(string) (string, error) { return h.version, nil },
	}
}

// drive starts the view with the body size and presses the keys, running
// every command to completion.
func drive(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	msgs := append([]tea.Msg{bodySize}, tuitest.Keys(keys...)...)
	return tuitest.Drive(t, m, msgs...).(Model)
}

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range tuitest.Keys(keys...) {
		m = tuitest.Send(t, m, k).(Model)
	}
	return m
}

func frame(m Model) string { return tuitest.Frame(m) }

func requireContains(t *testing.T, frame string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(frame, w) {
			t.Errorf("frame lacks %q:\n%s", w, frame)
		}
	}
}

func requireLacks(t *testing.T, frame string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(frame, b) {
			t.Errorf("frame has %q:\n%s", b, frame)
		}
	}
}

// requireRow checks for a status row: label, spaces, then value.
func requireRow(t *testing.T, frame string, label, value string) {
	t.Helper()
	re := regexp.MustCompile(`(?m)^ ` + regexp.QuoteMeta(label) + ` +` + regexp.QuoteMeta(value))
	if !re.MatchString(frame) {
		t.Errorf("frame lacks row %q = %q:\n%s", label, value, frame)
	}
}

func (h *testEnv) file(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(h.cfg.Path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestStatus shows the archive of the fixture, the schema, the missing
// backup and the errors of the log.
func TestStatus(t *testing.T) {
	h := newTestEnv(t, "")
	log := h.cfg.LogPath()
	if err := os.WriteFile(log, []byte("2026-10-20T09:00:00Z ERROR hook Stop: boom\n2026-10-01T09:00:00Z ERROR old one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)))
	f := frame(m)
	v := itoa(store.LatestSchemaVersion())
	requireContains(t, f, "[status] settings projects tenants actions setup", "~/.config/total-recall/config.toml",
		"maintenance rebuilds with 16384 and saves space",
		"2026-10-20 09:00  hook Stop: boom", "1 error older")
	requireRow(t, f, "problems", "none")
	requireRow(t, f, "errors", "1 error in the last 24h")
	requireRow(t, f, "archive", "/")
	requireRow(t, f, "size", "0.")
	requireRow(t, f, "page size", "4096")
	requireRow(t, f, "schema", "v"+v+", binary v"+v)
	// The fixture was ingested without a host: the configured one is
	// recorded at the next write.
	requireRow(t, f, "host", "host-b  archive ")
	requireContains(t, f, ", recorded at the next write")
	requireRow(t, f, "sessions", "4")
	requireRow(t, f, "meta records", "0.0 MiB in 1 records")
	requireRow(t, f, "events", "9")
	requireRow(t, f, "sources", "4")
	requireRow(t, f, "last ingest (claude)", "20")
	requireRow(t, f, "last backup", "none  in ~/Documents/total-recall")
	requireRow(t, f, "config", "~/.config/total-recall/config.toml  loaded")
	requireLacks(t, f, "migration pending", h.home, "old one")
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestPages switches with tab, shift+tab and clicks.
func TestPages(t *testing.T) {
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab")
	requireContains(t, frame(m), "status [settings]", "KEY", "VALUE", "ORIGIN")
	m = press(t, m, "tab")
	requireContains(t, frame(m), "[projects]", "no project definitions")
	m = press(t, m, "tab")
	requireContains(t, frame(m), "[tenants]", "no tenants configured")
	m = press(t, m, "tab")
	requireContains(t, frame(m), "[actions]", "ACTION", "backup", "doctor")
	m = press(t, m, "tab")
	requireContains(t, frame(m), "[setup]", "CHECK")
	m = press(t, m, "tab")
	requireContains(t, frame(m), "[status]")
	m = press(t, m, "shift+tab")
	requireContains(t, frame(m), "[setup]")
	// A click on a page name.
	line, spans := m.switches()
	x := strings.Index(tuitest.Frame(m), "actions")
	if x < 0 || spans[pageActions].Start > x || spans[pageActions].End <= x {
		t.Fatalf("actions at %d, spans %v, line %q", x, spans, line)
	}
	m = tuitest.Send(t, m, tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft}).(Model)
	requireContains(t, frame(m), "[actions]")
}

// TestSettingsEdit changes values of every kind through the view and
// checks the file.
func TestSettingsEdit(t *testing.T) {
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab")
	// Move to tui.view: down until the key column shows it.
	m = goTo(t, m, "tui.view")
	before := strings.Count(h.file(t), "\n#")
	// An enum: enter takes the next value and writes.
	m = press(t, m, "enter")
	f := frame(m)
	requireContains(t, f, "tui.view written to ~/.config/total-recall/config.toml · takes effect at the next start")
	if got := h.file(t); !strings.Contains(got, "\nview = \"stats\"\n") || strings.Count(got, "\n#") != before {
		t.Errorf("file after enum edit:\n%s", got)
	}
	requireContains(t, f, "view", "stats", "file")
	// A bool toggles and applies at once.
	m = goTo(t, m, "tui.mouse")
	m = press(t, m, "enter")
	requireContains(t, frame(m), "tui.mouse written", "· applied")
	if got := h.file(t); !strings.Contains(got, "\nmouse = false\n") {
		t.Errorf("file after bool edit:\n%s", got)
	}
	// A duration through the input: a bad value is rejected and the file
	// stays, a good one is written.
	m = goTo(t, m, "tui.reload")
	m = press(t, m, "enter")
	if !m.Focused() {
		t.Fatal("input not focused")
	}
	requireContains(t, frame(m), "> 5s", "enter saves, esc cancels")
	m = press(t, m, "backspace", "backspace", "s", "o", "o", "n", "enter")
	requireContains(t, frame(m), "want a duration")
	if !m.Focused() || !strings.Contains(h.file(t), "\nreload = \"5s\"\n") {
		t.Errorf("rejected value changed the file or closed the input:\n%s", h.file(t))
	}
	m = press(t, m, "backspace", "backspace", "backspace", "backspace", "1", "0", "s", "enter")
	requireContains(t, frame(m), "tui.reload written", "· applied")
	if m.Focused() || !strings.Contains(h.file(t), "\nreload = \"10s\"\n") {
		t.Errorf("file after duration edit:\n%s", h.file(t))
	}
	// esc cancels an edit.
	m = press(t, m, "enter", "x", "esc")
	if m.Focused() || !strings.Contains(h.file(t), "\nreload = \"10s\"\n") {
		t.Error("esc did not cancel")
	}
	// d resets to the default: the line is commented out.
	m = press(t, m, "d")
	requireContains(t, frame(m), "tui.reload reset to the default")
	if got := h.file(t); !strings.Contains(got, "\n# reload = \"10s\"\n") {
		t.Errorf("file after reset:\n%s", got)
	}
	m = press(t, m, "d")
	requireContains(t, frame(m), "tui.reload is not set in the file")
	// A table cannot be edited here.
	m = goTo(t, m, "accounts")
	m = press(t, m, "enter")
	requireContains(t, frame(m), "accounts is a table: edit it in the file")
	// The backup of the file exists.
	if _, err := os.Stat(h.cfg.Path + ".bak"); err != nil {
		t.Error("no .bak")
	}
}

// goTo moves the mark of the settings page to key.
func goTo(t *testing.T, m Model, key string) Model {
	t.Helper()
	p := m.pages[pageSettings].(settingsPage)
	for i, r := range p.rows {
		if r.key == key {
			p.row = i
			m.pages = m.replace(pageSettings, p)
			return m
		}
	}
	t.Fatalf("no row %q", key)
	return m
}

// TestSettingsOverride refuses to edit a value the environment sets.
func TestSettingsOverride(t *testing.T) {
	h := newTestEnv(t, "")
	h.env[config.EnvBackupDir] = filepath.Join(h.home, "elsewhere")
	h.reload(t)
	m := drive(t, New(h.options(t)), "tab")
	m = goTo(t, m, "backup.dir")
	requireContains(t, frame(m), "~/elsewhere", "env")
	m = press(t, m, "enter")
	requireContains(t, frame(m), "backup.dir is set by env; a value in the file would not apply")
	if m.Focused() {
		t.Error("input opened")
	}
}

// TestActionsBackupSameDay: with a copy of the day the action asks for and
// writes a further one, and leaves the first alone.
func TestActionsBackupSameDay(t *testing.T) {
	h := newTestEnv(t, "")
	if err := os.MkdirAll(h.cfg.Backup.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(h.cfg.Backup.Dir, "archive-2026-10-20.db.gz")
	if err := os.WriteFile(first, []byte("the copy of the morning"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	next, err := store.NextBackupName(h.cfg.Backup.Dir, m.opts.Now().In(h.cfg.Location()))
	if err != nil || !strings.HasPrefix(next, "archive-2026-10-20-") {
		t.Fatalf("NextBackupName = %q %v", next, err)
	}
	m = press(t, m, "enter")
	requireContains(t, frame(m), "backup: write "+next+" to ~/Documents/total-recall")
	m = press(t, m, "y")
	requireContains(t, frame(m), "backup: backup written: "+next)
	if b, err := os.ReadFile(first); err != nil || string(b) != "the copy of the morning" {
		t.Errorf("first copy: %q %v", b, err)
	}
	m = press(t, m, "shift+tab", "shift+tab", "shift+tab", "shift+tab")
	requireRow(t, frame(m), "last backup", "~/Documents/total-recall/"+next)
}

func TestRetentionText(t *testing.T) {
	tests := []struct {
		daily, monthly int
		want           string
	}{
		{7, 0, "keep 7 daily and all monthly backups"},
		{7, 3, "keep 7 daily and 3 monthly backups"},
		{0, 1, "keep 0 daily and 1 monthly backups"},
	}
	for _, tt := range tests {
		if got := retentionText(tt.daily, tt.monthly); got != tt.want {
			t.Errorf("retentionText(%d, %d) = %q, want %q", tt.daily, tt.monthly, got, tt.want)
		}
	}
}

// TestActionsConfirm: a writing action asks first, esc cancels and
// nothing is written, y runs it; a reading one runs right away.
func TestActionsConfirm(t *testing.T) {
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	requireContains(t, frame(m), "▸ backup", "write a compressed copy to ~/Documents/total-recall, keep 7 daily and a")
	m = press(t, m, "enter")
	requireContains(t, frame(m), "backup: write archive-2026-10-20.db.zst to ~/Documents/total-recall and prune older backups", "y confirms, esc cancels")
	m = press(t, m, "esc")
	requireContains(t, frame(m), "backup: cancelled")
	if _, err := os.Stat(h.cfg.Backup.Dir); err == nil {
		t.Error("backup directory created although cancelled")
	}
	m = press(t, m, "enter", "y")
	f := frame(m)
	requireContains(t, f, "backup: backup written: archive-2026-10-20.db.zst")
	// the progress line went with the run
	if strings.Contains(f, "writing archive-2026-10-20.db.zst") {
		t.Errorf("progress line after the end of the action:\n%s", f)
	}
	if _, err := os.Stat(filepath.Join(h.cfg.Backup.Dir, "archive-2026-10-20.db.zst")); err != nil {
		t.Errorf("no backup: %v", err)
	}
	if m.busy {
		t.Error("still busy")
	}
	// The status knows the backup now.
	m = press(t, m, "shift+tab", "shift+tab", "shift+tab", "shift+tab")
	requireRow(t, frame(m), "last backup", "~/Documents/total-recall/archive-2026-10-20.db.zst")
	// A dry run needs no confirmation.
	m = press(t, m, "tab", "tab", "tab", "tab", "down", "enter")
	requireContains(t, frame(m), "maintenance (dry run): would be rebuilt:", "page size 4096 → 16384")
	// migrate is disabled: nothing pending.
	m = press(t, m, "down", "down", "enter")
	requireContains(t, frame(m), "migrate: nothing pending", "schema v"+itoa(store.LatestSchemaVersion())+" is current")
	// doctor reads the transcripts of the fixture.
	m = press(t, m, "down", "down", "down", "down", "down", "down", "enter")
	requireContains(t, frame(m), "doctor: clean", "harness claude: 0 sources")
	// reindex dry run.
	m = press(t, m, "up", "up", "up", "up", "up", "enter")
	requireContains(t, frame(m), "reindex actors (dry run): reindex --actors (dry run): 4 user messages")
}

// TestActionsMergeLinked covers #558: the dry run counts the sources read
// through a linked projects dir, the action merges them after a
// confirmation, doctor names them until then.
func TestActionsMergeLinked(t *testing.T) {
	h := newTestEnv(t, "")
	projects := h.cfg.Harness.Claude.ProjectsDir
	account := filepath.Join(h.home, "konten", "arbeit", "projects")
	for _, d := range []string{projects, filepath.Dir(account)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(projects, account); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(h.db)
	if err != nil {
		t.Fatal(err)
	}
	for i, dir := range []string{account, projects} {
		path := filepath.Join(dir, "-w-kompass", "s1.jsonl")
		if err := st.WriteBatch(t.Context(), store.SourceState{Path: path, Harness: "claude", Offset: int64(i + 1)},
			[]model.Session{{ID: "claude:s1", Harness: "claude"}},
			[]model.Event{{ID: "claude:s1-" + itoa(i), SessionID: "claude:s1", TS: tuitest.Clock(), Kind: model.KindMessage, Role: "user",
				Actor: model.ActorHuman, Text: "hallo", SourcePath: path}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	for range 7 {
		m = press(t, m, "down")
	}
	m = press(t, m, "enter")
	requireContains(t, frame(m), "▸ merge sources (dry run)", "1 linked sources would be merged: 1 events and 0 meta records")
	m = press(t, m, "down", "down", "enter")
	requireContains(t, frame(m), "▸ doctor", "1 sources are recorded under a linked path")
	m = press(t, m, "up", "enter")
	requireContains(t, frame(m), "merge sources: back up to ~/Documents/total-recall", "y confirms, esc cancels")
	m = press(t, m, "y")
	requireContains(t, frame(m), "backup written: ~/Documents/total-recall/archive-2026-10-20.db.zst", "merging 1 linked sources", "1 linked sources merged: 1 events")
	m = press(t, m, "down", "enter")
	requireLacks(t, frame(m), "hint: 1 sources")
}

// TestSetup checks the installation with synthetic files.
func TestSetup(t *testing.T) {
	h := newTestEnv(t, "")
	h.writeSettings(t, "SessionStart", "Stop", "SubagentStop")
	h.found, h.exe, h.version = filepath.Join(h.home, "bin", "total-recall"), filepath.Join(h.home, "bin", "total-recall"), "1.2.0"
	m := drive(t, New(h.options(t)), "shift+tab")
	f := frame(m)
	requireContains(t, f,
		"config      √ ~/.config/total-recall/config.toml loaded",
		"hooks       × ~/.claude/settings.json lacks SessionEnd; add the hook block (c copies it)",
		"mcp         ! not registered with Claude Code (optional); c copies the claude mcp add command",
		"binary      √ ~/bin/total-recall on PATH, this version (1.2.0)", // the fake paths do not exist, so VersionOf decides
		"backups     × ~/Documents/total-recall does not exist  enter: create the directory",
		"transcripts × ~/.claude/projects not found",
		"archive     √ /",
		"hook block for ~/.claude/settings.json; c copies it",
		`"SessionEnd": [`, `"command": "total-recall backup --if-older 24h --detach"`)
	requireLacks(t, f, h.home)
	// The fix of the backup directory after a confirmation.
	m = press(t, m, "down", "down", "down", "down", "down", "enter")
	requireContains(t, frame(m), "backups: create the directory? y confirms, esc cancels")
	m = press(t, m, "esc")
	if _, err := os.Stat(h.cfg.Backup.Dir); err == nil {
		t.Error("created although cancelled")
	}
	m = press(t, m, "enter", "y")
	requireContains(t, frame(m), "backups: done", "backups     ! ~/Documents/total-recall exists, no backup yet (actions: backup)")
	if fi, err := os.Stat(h.cfg.Backup.Dir); err != nil || !fi.IsDir() {
		t.Errorf("backup dir: %v", err)
	}
	// c copies the block (a raw terminal write).
	m = press(t, m, "c")
	requireContains(t, frame(m), "hook block copied to the clipboard")
	// All hooks present, a different version on PATH.
	h.writeSettings(t, "SessionStart", "Stop", "SubagentStop", "SessionEnd")
	h.version = "1.1.0"
	m2, _ := m.pages[pageSetup].reload(&m)
	m.pages = m.replace(pageSetup, m2)
	m = tuitest.Run(t, m, func() tea.Msg { return nil }).(Model)
	p, cmd := m.pages[pageSetup].reload(&m)
	m.pages = m.replace(pageSetup, p)
	m = tuitest.Run(t, m, cmd).(Model)
	requireContains(t, frame(m),
		"hooks       √ ~/.claude/settings.json: SessionStart, Stop, SubagentStop, SessionEnd",
		"binary      ! ~/bin/total-recall on PATH is 1.1.0, this is 1.2.0")
}

// TestSetupCrush: with harness.crush enabled the page has the lines hooks
// crush and data crush; marking hooks crush shows the block for crush.json,
// and c copies it (#454).
func TestSetupCrush(t *testing.T) {
	h := newTestEnv(t, "")
	h.writeSettings(t, "SessionStart", "Stop", "SubagentStop", "SessionEnd")
	h.cfg.Harness.Crush.Enabled = true
	h.cfg.Harness.Crush.DataDir = filepath.Join(h.home, ".local", "share", "crush")
	if err := os.MkdirAll(filepath.Join(h.home, ".config", "crush"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.home, ".config", "crush", "crush.json"), []byte(`{"hooks":{"SessionStart":[{"command":"total-recall ingest --hook"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "shift+tab")
	requireContains(t, frame(m),
		"hooks crush × ~/.config/crush/crush.json lacks TurnEnd, SessionEnd",
		"data crush  ! ~/.local/share/crush: no projects yet",
		"hook block for ~/.claude/settings.json; c copies it")
	m = press(t, m, "down", "down")
	f := frame(m)
	requireContains(t, f, "hook block for ~/.config/crush/crush.json (crush); c copies it", `"command": "total-recall ingest --hook --detach"`)
	requireLacks(t, f, `"type": "command"`) // the shape of Claude Code's block
	m = press(t, m, "c")
	requireContains(t, frame(m), "hook block copied to the clipboard (hooks crush)")
}

// TestSetupWritesTemplate: without a config file the setup offers the
// template and the view reloads the configuration.
func TestSetupWritesTemplate(t *testing.T) {
	h := newTestEnv(t, "")
	if err := os.Remove(h.cfg.Path); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	if h.cfg.Loaded {
		t.Fatal("loaded")
	}
	m := drive(t, New(h.options(t)), "shift+tab")
	requireContains(t, frame(m), "config      × ~/.config/total-recall/config.toml missing (defaults apply)  enter: write template")
	m = press(t, m, "enter", "y")
	requireContains(t, frame(m), "config      √ ~/.config/total-recall/config.toml loaded")
	if !m.opts.Config.Loaded {
		t.Error("configuration not reloaded")
	}
	if b, err := os.ReadFile(h.cfg.Path); err != nil || !strings.HasPrefix(string(b), "# total-recall configuration") {
		t.Errorf("template not written: %v", err)
	}
}

// TestMigrate: an outdated archive shows the pending migration on the
// status page, disables the writing actions except backup, and migrate
// runs after a confirmation with the plan shown first.
func TestMigrate(t *testing.T) {
	h := newTestEnv(t, "")
	old := filepath.Join(h.home, "old", "archive.db")
	if err := store.CreateAtVersion(old, 1); err != nil {
		t.Fatal(err)
	}
	h.db = old
	if err := os.WriteFile(h.cfg.Path, []byte(strings.Replace(config.Template, "\n[backup]", "\ndb = "+quote(old)+"\n[backup]", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	m := drive(t, New(h.options(t)))
	f := frame(m)
	latest := store.LatestSchemaVersion()
	requireRow(t, f, "schema", "v1, binary v"+itoa(latest)+"  migration pending: back up, then run migrate (actions)")
	requireRow(t, f, "raw", "unknown until the migration ran")
	m = press(t, m, "shift+tab", "shift+tab")
	f = frame(m)
	requireContains(t, f, "maintenance (dry run)", "· migrate first", "ingest all", "no backup yet, run backup first")
	requireLacks(t, f, "· nothing pending")
	// The plan comes with the confirmation.
	m = press(t, m, "down", "down", "down", "enter")
	f = frame(m)
	requireContains(t, f, "migrate: migrate from schema v1 to v"+itoa(latest)+" after a copy (archive.db.pre-v1.bak)",
		"y confirms, esc cancels", "schema    v1 -> v"+itoa(latest)+", "+itoa(latest-1)+" pending migrations:", "more", "v"+itoa(latest)+"   ", "backup    ", "space     about")
	m = press(t, m, "esc")
	requireContains(t, frame(m), "migrate: cancelled")
	if _, err := os.Stat(old + ".pre-v1.bak"); err == nil {
		t.Error("copy written although cancelled")
	}
	m = press(t, m, "enter", "y")
	f = frame(m)
	requireContains(t, f, "migrate: migrated v1 -> v"+itoa(latest)+"; the copy archive.db.pre-v1.bak can be removed once everything works")
	if _, err := os.Stat(old + ".pre-v1.bak"); err != nil {
		t.Errorf("no pre-migration copy: %v", err)
	}
	st, err := store.OpenReadOnly(old)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		t.Error("still pending")
	}
	// The status is loaded again after a writing action: nothing pending.
	requireContains(t, frame(m), "schema v"+itoa(latest)+" is current · nothing pending")
	m = press(t, m, "tab", "tab")
	requireRow(t, frame(m), "schema", "v"+itoa(latest)+", binary v"+itoa(latest))
}

// TestNoConfig: the view without a configuration shows hints and takes
// no keys badly.
func TestNoConfig(t *testing.T) {
	m := drive(t, New(Options{Now: tuitest.Clock}), "tab", "enter", "tab", "tab", "enter", "y", "tab", "enter", "c")
	requireContains(t, frame(m), "no configuration")
}

// TestSetKeys: new bindings act at once; the page stays.
func TestSetKeys(t *testing.T) {
	h := newTestEnv(t, "")
	km, err := keys.Resolve(map[string][]string{keys.ConfigNext: {"n"}})
	if err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "tab")
	m = m.SetKeys(km).(Model)
	if m.active != pageSettings {
		t.Fatalf("page = %d after SetKeys", m.active)
	}
	if m = press(t, m, "tab"); m.active != pageSettings {
		t.Error("tab still switches the page")
	}
	if m = press(t, m, "n"); m.active != pageProjects {
		t.Errorf("n does not switch the page: %d", m.active)
	}
	if h := m.keys.Pages.Help(); h.Key != "n" {
		t.Errorf("pages help = %q", h.Key)
	}
}

// TestSettingsEffect: the default line of the marked key says what a
// change does, and the notice after a write says the same.
func TestSettingsEffect(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"tui.reload", "applied at once"},
		{"tui.mouse", "applied at once"},
		{"tui.activity_projects", "applied at once"},
		{"tui.activity_newest", "applied at once"},
		{"day_start", "applied at once"},
		{"work.target", "applied at once"},
		{"work.bundesland", "applied at once"},
		{"keys.global_quit", "applied at once"},
		{"project", "applied at once"},
		{"db", "takes effect at the next start"},
		{"timezone", "takes effect at the next start"},
		{"tui.view", "takes effect at the next start"},
		{"tui.stats_period", "takes effect at the next start"},
		{"tui.activity_window", "takes effect at the next start"},
		{"backup.dir", "used by the next command or action"},
		{"redact.enabled", "used by the next command or action"},
		{"chart.scale", "used by the next command or action"},
		{"chart.lang", "used by the next command or action"},
		{"worktime.max_gap", "used by the next command or action"},
		{"accounts", "used by the next command or action"},
	}
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab")
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			m := goTo(t, m, tt.key)
			requireContains(t, frame(m), "· change: "+tt.want)
		})
	}
	// The notice after a write and after a reset.
	m = goTo(t, m, "work.target")
	m = press(t, m, "enter", "backspace", "backspace", "4", "h", "enter")
	requireContains(t, frame(m), "work.target written to ~/.config/total-recall/config.toml · applied at once")
	m = press(t, m, "d")
	requireContains(t, frame(m), "work.target reset to the default · applied at once")
}

// TestSetupMCP: the mcp line reads only the mcpServers key of ~/.claude.json
// and .mcp.json, shows and copies the entry, and writes nothing.
func TestSetupMCP(t *testing.T) {
	h := newTestEnv(t, "")
	h.found, h.exe, h.version = filepath.Join(h.home, "bin", "total-recall"), filepath.Join(h.home, "bin", "total-recall"), "1.2.0"
	if err := os.MkdirAll(filepath.Dir(h.found), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.found, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	claudeJSON := filepath.Join(h.home, ".claude.json")
	other := `{"oauthAccount": {"emailAddress": "secret@example.invalid"}, "mcpServers": {"other": {"command": "x", "args": ["serve"]}}}`
	if err := os.WriteFile(claudeJSON, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "shift+tab", "down", "down")
	f := frame(m)
	requireContains(t, f, "mcp         ! not registered with Claude Code (optional)",
		"MCP server entry for Claude Code, nothing is written; c copies the command",
		"claude mcp add --scope user total-recall -- total-recall mcp", `"mcpServers": {`, `"args": [`)
	requireLacks(t, f, "secret@example.invalid", "oauthAccount")
	m = press(t, m, "c")
	requireContains(t, frame(m), "claude mcp add command copied to the clipboard")

	// Registered with an absolute path in ~/.claude.json.
	entry := fmt.Sprintf(`{"oauthAccount": {"emailAddress": "secret@example.invalid"}, "mcpServers": {"tr": {"type": "stdio", "command": %q, "args": ["mcp"]}}}`, h.found)
	if err := os.WriteFile(claudeJSON, []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	m = reloadSetup(t, m)
	f = frame(m)
	requireContains(t, f, "mcp         √ ~/.claude.json: total-recall mcp")
	requireLacks(t, f, "secret@example.invalid")

	// Registered in the project's .mcp.json, command missing.
	if err := os.Remove(claudeJSON); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(h.home, "gone", "total-recall")
	if err := os.WriteFile(filepath.Join(h.home, ".mcp.json"), []byte(fmt.Sprintf(`{"mcpServers": {"total-recall": {"command": %q, "args": ["mcp"]}}}`, gone)), 0o600); err != nil {
		t.Fatal(err)
	}
	m = reloadSetup(t, m)
	requireContains(t, frame(m), "mcp         ! ~/.mcp.json: total-recall mcp, command ~/gone/total-recall does not exist")
	// Nothing was written to the Claude files.
	if _, err := os.Stat(claudeJSON); err == nil {
		t.Error("~/.claude.json was written")
	}
}

func reloadSetup(t *testing.T, m Model) Model {
	t.Helper()
	p, cmd := m.pages[pageSetup].reload(&m)
	m.pages = m.replace(pageSetup, p)
	return tuitest.Run(t, m, cmd).(Model)
}

// TestStatusBackupUnknown: a backup directory the process cannot read is
// shown as unknown with the reason and the hint, not as "none"; with the
// status file next to the database the last backup is still shown.
func TestStatusBackupUnknown(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	for _, withNote := range []bool{false, true} {
		t.Run(map[bool]string{false: "no status file", true: "status file"}[withNote], func(t *testing.T) {
			h := newTestEnv(t, "")
			dir := h.cfg.Backup.Dir
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if withNote {
				note := `{"time":"2026-10-20T08:00:00Z","file":"` + filepath.Join(dir, "archive-2026-10-20.db.zst") + `","size":1234}`
				if err := os.WriteFile(store.BackupStatusPath(h.cfg.DB), []byte(note), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(dir, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			f := frame(drive(t, New(h.options(t))))
			requireLacks(t, f, "none  in")
			requireRow(t, f, "backup hint", "")
			if withNote {
				requireRow(t, f, "last backup", "~/Documents/total-recall/archive-2026-10-20.db.zst")
				requireContains(t, f, "status file", "permission denied")
			} else {
				requireRow(t, f, "last backup", "unknown")
				requireContains(t, f, "permission denied")
			}
		})
	}
}

// TestStatusPool: with [backup] pool_dir the status page has a row pool
// with this host's copy there, or says that the next backup writes one.
func TestStatusPool(t *testing.T) {
	h := newTestEnv(t, "")
	pool := filepath.Join(h.home, "pool")
	if err := os.WriteFile(h.cfg.Path, []byte(strings.Replace(h.file(t), "\n[backup]\n", "\n[backup]\npool_dir = "+quote(pool)+"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	f := frame(drive(t, New(h.options(t))))
	requireRow(t, f, "pool", "~/pool/host-b  no copy yet: the next backup writes one")
}

// TestBackupActionPool: the backup action of the TUI publishes to the pool
// like the command, and the status page then shows the copy.
func TestBackupActionPool(t *testing.T) {
	h := newTestEnv(t, "")
	pool := filepath.Join(h.home, "pool")
	if err := os.WriteFile(h.cfg.Path, []byte(strings.Replace(h.file(t), "\n[backup]\n", "\n[backup]\npool_dir = "+quote(pool)+"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	m = press(t, m, "enter", "y")
	requireContains(t, frame(m), "backup: backup written: archive-2026-10-20.db.zst · pool copy: host-b/archive-2026-10-20.db.zst",
		"pool copy: ~/pool/host-b/archive-2026-10-20.db.zst")
	if _, err := os.Stat(filepath.Join(pool, "host-b", "archive-2026-10-20.db.zst")); err != nil {
		t.Errorf("no pool copy: %v", err)
	}
	m = press(t, m, "shift+tab", "shift+tab", "shift+tab", "shift+tab")
	requireRow(t, frame(m), "pool", "~/pool/host-b/archive-2026-10-20.db.zst")
}

// TestTrimLog: a running log keeps its newest lines, the details of a
// confirmation keep their header and their end.
func TestTrimLog(t *testing.T) {
	log := []string{"head", "a", "b", "c", "d", "end"}
	for _, tc := range []struct {
		avail   int
		confirm bool
		want    string
	}{
		{6, true, "head|a|b|c|d|end"},
		{4, false, "b|c|d|end"},
		{4, true, "head|  … 3 more|d|end"},
		{2, true, "d|end"},
		{0, true, ""},
	} {
		if got := strings.Join(trimLog(log, tc.avail, tc.confirm), "|"); got != tc.want {
			t.Errorf("trimLog(%d, %v) = %q, want %q", tc.avail, tc.confirm, got, tc.want)
		}
	}
}

// TestActionsBackupPoolConflict: when the pool folder of the host holds the
// copy of another archive, the backup action writes the local copy and
// shows the whole conflict, wrapped over as many lines as it needs, with
// the paths below the home as ~/….
func TestActionsBackupPoolConflict(t *testing.T) {
	h := newTestEnv(t, "")
	path := filepath.Join(h.home, ".config", "total-recall", "config.toml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const commented = `# pool_dir = "/Volumes/pool/total-recall"`
	poolDir := filepath.Join(h.home, "pool")
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), commented, "pool_dir = "+quote(poolDir), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h.reload(t)
	folder := filepath.Join(poolDir, "host-b")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	const name, foreign = "archive-2026-10-19.db.zst", "de00000000000000000000000000f0f0"
	if err := os.WriteFile(filepath.Join(folder, name), []byte("a copy of another archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, pool.MarkerName), []byte(name+" 25 "+foreign+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	m = press(t, m, "enter", "y")
	f := frame(m)
	flat := strings.Join(strings.Fields(f), " ")
	for _, want := range []string{
		"backup: backup written: archive-2026-10-20.db.zst, but pool copy: ~/pool/host-b/" + name,
		"is a copy of archive " + foreign + ", not of this archive",
		"another machine or config uses the host name host-b",
		"total-recall config set host NAME", "total-recall backup --replace-pool",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("frame lacks %q:\n%s", want, f)
		}
	}
	if strings.Contains(f, h.home) {
		t.Errorf("frame shows the home path:\n%s", f)
	}
	if _, err := os.Stat(filepath.Join(h.cfg.Backup.Dir, "archive-2026-10-20.db.zst")); err != nil {
		t.Errorf("local backup: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(b) != "a copy of another archive" {
		t.Errorf("pool copy changed: %q %v", b, err)
	}
}

func TestWrapWords(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		want  []string
	}{
		{"", 10, []string{""}},
		{"short", 10, []string{"short"}},
		{"a copy of archive-2026-10-19.db.zst is", 20, []string{"a copy of", "archive-2026-10-19.db.zst", "is"}},
		{"one  two\nthree", 7, []string{"one two", "three"}},
	} {
		if got := wrapWords(tc.text, tc.width); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("wrapWords(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

// TestActionsProgress: a progress line shows while the action runs, the
// next one replaces it, and it goes when the action ends; log lines (the
// results) stay.
func TestActionsProgress(t *testing.T) {
	h := newTestEnv(t, "")
	m := drive(t, New(h.options(t)), "tab", "tab", "tab", "tab")
	p := actionsPage{running: true, current: "backup", seq: 7}
	view := func(p actionsPage) string { return ansi.Strip(p.view(&m, 100, 30)) }
	for _, msg := range []tea.Msg{
		lineMsg{seq: 7, line: "pool copy: ~/pool/host-b/archive-2026-10-20.db.zst"},
		lineMsg{seq: 7, line: "writing archive-2026-10-20.db.zst …", progress: true},
	} {
		pg, _ := p.update(&m, msg)
		p = pg.(actionsPage)
	}
	requireContains(t, view(p), "pool copy: ~/pool/host-b/archive-2026-10-20.db.zst", "writing archive-2026-10-20.db.zst …")
	pg, _ := p.update(&m, lineMsg{seq: 7, line: "migration v11: 5/10 (50 %)", progress: true})
	p = pg.(actionsPage)
	if v := view(p); strings.Contains(v, "writing archive") || !strings.Contains(v, "migration v11: 5/10 (50 %)") {
		t.Errorf("the next progress line does not replace the first:\n%s", v)
	}
	pg, _ = p.update(&m, doneMsg{seq: 7, result: "backup written: archive-2026-10-20.db.zst"})
	p = pg.(actionsPage)
	v := view(p)
	if strings.Contains(v, "migration v11") {
		t.Errorf("progress line after the end:\n%s", v)
	}
	requireContains(t, v, "backup: backup written: archive-2026-10-20.db.zst", "pool copy: ~/pool/host-b/archive-2026-10-20.db.zst")
}

// TestUntimed drops the run time of a CLI summary line, which the actions
// page shows once for the whole action.
func TestUntimed(t *testing.T) {
	tests := []struct {
		name string
		line string
		d    time.Duration
		want string
	}{
		{"reindex line", "reindex --actors (dry run): 9 user messages, 0 would change (41ms)", 41 * time.Millisecond, "reindex --actors (dry run): 9 user messages, 0 would change"},
		{"rounded", "scanned 1 files: 1 changed (1.2s)", 1200*time.Millisecond + 300*time.Microsecond, "scanned 1 files: 1 changed"},
		{"other time stays", "x (5ms)", 7 * time.Millisecond, "x (5ms)"},
		{"no time", "x", 0, "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := untimed(tt.line, tt.d); got != tt.want {
				t.Errorf("untimed = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSetupCopiesMCPCommandOfHarness: c on the line of another harness
// copies that harness's command.
func TestSetupCopiesMCPCommandOfHarness(t *testing.T) {
	p := newSetupPage()
	command, _ := ops.MCPAddCommand("vibe", "total-recall")
	p.checks = []ops.Check{{Name: "mcp vibe", MCP: true, Command: command, CommandName: "vibe mcp add command", Block: command}}
	m := &Model{keys: newKeyMap(nil)}
	np, cmd := p.key(m, tea.KeyPressMsg{Code: 'c', Text: "c"})
	if got := np.(setupPage).notice; got != "vibe mcp add command copied to the clipboard" {
		t.Errorf("notice = %q", got)
	}
	if cmd == nil || fmt.Sprint(cmd()) != command+"\n" {
		t.Errorf("clipboard = %v", cmd)
	}
}
