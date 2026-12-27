package screenshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/pool"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui/configview"
)

// Env is what the shots render against: the demo archive and a synthetic
// home directory with the files the config view looks at. Every path the
// frames show lies below Home, so it appears as "~/…".
type Env struct {
	// Store is the demo archive, read-only.
	Store *store.Store
	// Home is the synthetic home directory.
	Home string
	// Config is the configuration read from Home/.config/total-recall.
	Config *config.Config
	// View are the options of the config view: the installation the setup
	// page finds.
	View configview.Options
	// Outdated is the same home with an empty archive of the previous
	// schema version in place of the demo archive; the shot of a pending
	// migration renders against it. nil in Outdated itself.
	Outdated *Env
	// Pool is a home with a copy of the demo archive whose config sets
	// [backup] pool_dir = "~/pool", and whose pool folder of the host
	// holds the copy of another archive (ForeignArchive): the shot of the
	// conflict runs a real backup against it. nil in Pool itself.
	Pool *Env
	// Crush is a home whose config enables [harness.crush]: Crush's
	// shell config ~/.config/crush/crushrc runs total-recall on
	// SessionStart only, its data directory lists one project with a
	// database. The setup shot of Crush renders against it. nil in Crush
	// itself.
	Crush *Env
	// OpenCode is a home whose config enables [harness.opencode]: no
	// plugin in ~/.config/opencode/plugins yet, OpenCode's database at its
	// default place. The setup shot of OpenCode renders against it. nil in
	// OpenCode itself.
	OpenCode *Env
	// Vibe is a home whose config enables [harness.vibe]: hooks.toml in
	// ~/.vibe runs total-recall at the start of a session only, and there
	// are two sessions and a subagent. The setup shot of Vibe renders
	// against it. nil in Vibe itself.
	Vibe *Env
	// Cowork is a home whose config enables [harness.cowork] with Claude
	// Desktop's sessions directory at its macOS place: three sessions, two
	// of them with a local transcript. The setup shot of Cowork renders
	// against it. nil in Cowork itself.
	Cowork *Env
	// Accounts is a home whose config reads a second projects dir, the
	// one of the login arbeit (projects_dirs, #530), which has no hooks
	// in its settings.json yet. The setup shot of several accounts
	// renders against it. nil in Accounts itself.
	Accounts *Env
	// Central is a home on the central archive of the demo pool (host
	// central, both demo hosts delivered to it): the shots of the host
	// filter and dimension and of the pool page of a receiver render
	// against it. PoolHost is a home on host-a's archive of the pool with
	// [central] push = hook, for the pool page of a host. nil in
	// themselves.
	Central, PoolHost *Env
	// Linked is a home with a small archive of its own in which three
	// transcripts of the standard projects dir were also read through the
	// projects dir of the login arbeit, a symbolic link to it: the shots
	// of the actions merge sources render against it. The merge changes
	// the archive, so every reset lays it out anew. nil in Linked itself.
	Linked *Env
	// Review is a home with a small archive of its own whose review list
	// holds a subagent, an untitled session and a session without a start
	// time: the shot of the tenant review list renders against it. nil in
	// Review itself.
	Review *Env
	// Mixed is a home on the demo archive whose project wetterwarte also
	// matches the repository fahrtenbuch, so it has two tenants: the shots
	// of the handoff view that asks for one render against it. nil in Mixed
	// itself.
	Mixed *Env
	// Temp is a home on the demo archive whose temp_dirs name the notes
	// directory: the shot of the projects page renders against it. nil in
	// Temp itself.
	Temp *Env
	// linked is set in Linked: Reset rebuilds the archive.
	linked bool
	// configText is the config file as laid out; Reset writes it back.
	configText []byte
}

// Reset restores the config file a shot may have changed (the settings
// page writes it), so every shot starts from the same home.
func (e *Env) Reset() error {
	if e.Config == nil || e.configText == nil {
		return nil
	}
	if err := os.WriteFile(e.Config.Path, e.configText, 0o644); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	// a shot may have saved a handoff next to the archive
	if err := os.RemoveAll(filepath.Join(filepath.Dir(e.Config.DB), "handoff")); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	// a shot may have written a backup: keep only the one of the night
	// before
	ents, err := os.ReadDir(e.Config.Backup.Dir)
	if err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	for _, d := range ents {
		if d.Name() != store.BackupFileName(backupAt) {
			if err := os.RemoveAll(filepath.Join(e.Config.Backup.Dir, d.Name())); err != nil {
				return fmt.Errorf("screenshot: %w", err)
			}
		}
	}
	if e.Outdated != nil {
		if err := e.Outdated.Reset(); err != nil {
			return err
		}
	}
	if e.Pool != nil {
		if err := e.Pool.Reset(); err != nil {
			return err
		}
	}
	if e.Crush != nil {
		if err := e.Crush.Reset(); err != nil {
			return err
		}
	}
	if e.OpenCode != nil {
		if err := e.OpenCode.Reset(); err != nil {
			return err
		}
	}
	if e.Vibe != nil {
		if err := e.Vibe.Reset(); err != nil {
			return err
		}
	}
	if e.Cowork != nil {
		if err := e.Cowork.Reset(); err != nil {
			return err
		}
	}
	if e.Accounts != nil {
		if err := e.Accounts.Reset(); err != nil {
			return err
		}
	}
	for _, h := range []*Env{e.Central, e.PoolHost, e.Linked, e.Review, e.Mixed, e.Temp} {
		if h != nil {
			if err := h.Reset(); err != nil {
				return err
			}
		}
	}
	if e.linked {
		return e.layLinked()
	}
	return nil
}

// ForeignArchive is the archive the pool copy of the Pool home claims to
// be of: another archive than the demo's under the same host name.
const ForeignArchive = "de00000000000000000000000000f0f0"

// Version is what the setup page shows as the version of the binary.
const Version = "1.2.0"

// backupAt is the time of the backup copy in the synthetic home: the night
// before the demo's clock.
var backupAt = time.Date(2026, 11, 2, 3, 0, 0, 0, demo.Location)

// NewEnv opens the demo archive at dbPath read-only and lays out a home
// directory below dir: a config file written from the template with the
// archive linked in at the default place and the project definitions of
// the demo, a settings file of Claude Code with the hooks, a backup copy
// of the night before, a projects directory and the binary on PATH. A
// second home with an outdated archive is Outdated. The homes of the pool
// shots use a demo pool built below dir. The caller removes dir.
func NewEnv(dbPath, dir string) (*Env, error) {
	pool, err := demo.BuildPool(context.Background(), filepath.Join(dir, "demo-pool"))
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	return NewEnvPool(dbPath, dir, pool)
}

// NewEnvPool is NewEnv on a demo pool built before (demo.BuildPool), which
// it only reads: building one costs minutes under the race detector, so
// the tests build it once for every environment.
func NewEnvPool(dbPath, dir string, pool demo.Pool) (*Env, error) {
	e, err := newHome(filepath.Join(dir, "home"), dbPath, 0)
	if err != nil {
		return nil, err
	}
	if e.Outdated, err = newHome(filepath.Join(dir, "home-outdated"), "", store.LatestSchemaVersion()-1); err != nil {
		_ = e.Store.Close()
		return nil, err
	}
	if e.Pool, err = newPoolHome(filepath.Join(dir, "home-pool"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Crush, err = newCrushHome(filepath.Join(dir, "home-crush"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.OpenCode, err = newOpenCodeHome(filepath.Join(dir, "home-opencode"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Vibe, err = newVibeHome(filepath.Join(dir, "home-vibe"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Cowork, err = newCoworkHome(filepath.Join(dir, "home-cowork"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Accounts, err = newAccountsHome(filepath.Join(dir, "home-accounts"), dbPath); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Central, err = newConfiguredHome(filepath.Join(dir, "home-central"), pool.Central,
		"# host = \"host-a\"", "host = \""+demo.CentralHost+"\""); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.PoolHost, err = newConfiguredHome(filepath.Join(dir, "home-pool-host"), pool.Hosts[0].Path,
		"# host = \"host-a\"", "host = \""+pool.Hosts[0].Host+"\"",
		"# url = \"https://archive.example:8787\"", "url = \""+demo.CentralURL+"\"",
		"push = \"off\"", "push = \"hook\""); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Linked, err = newLinkedHome(filepath.Join(dir, "home-linked")); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Temp, err = newConfiguredHome(filepath.Join(dir, "home-temp"), dbPath,
		`# temp_dirs = ["/tmp", "/private/tmp", "/var/folders", "/private/var/folders"]`, `temp_dirs = ["/home/mara/notizen"]`); err != nil {
		_ = e.Close()
		return nil, err
	}
	if e.Review, err = newReviewHome(filepath.Join(dir, "home-review")); err != nil {
		_ = e.Close()
		return nil, err
	}
	const station = `match = "https://git.invalid/mara/wetterwarte"

[[project]]
name = "fahrtenbuch"
color = "teal"
match = "https://git.invalid/mara/fahrtenbuch"`
	if e.Mixed, err = newConfiguredHome(filepath.Join(dir, "home-mixed"), dbPath,
		station, `match = ["https://git.invalid/mara/wetterwarte", "https://git.invalid/mara/fahrtenbuch"]`); err != nil {
		_ = e.Close()
		return nil, err
	}
	return e, nil
}

// newLinkedHome lays out the home of the merge sources shots: the
// projects dir of the login arbeit is a symbolic link to the standard one,
// the archive is the one of layLinked.
func newLinkedHome(home string) (*Env, error) {
	e, err := newHome(home, "", store.LatestSchemaVersion())
	if err != nil {
		return nil, err
	}
	e.linked = true
	link := filepath.Join(home, filepath.FromSlash(linkedProjects))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.Symlink(e.Config.Harness.Claude.ProjectsDir, link); err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := e.layLinked(); err != nil {
		_ = e.Store.Close()
		return nil, err
	}
	return e, nil
}

// newReviewHome lays out the home of the review list shot: an archive of
// four invented sessions that no tenant rule matches. The tenant page only
// reads it, so it is laid out once.
func newReviewHome(home string) (*Env, error) {
	e, err := newHome(home, "", store.LatestSchemaVersion())
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: review home: %w", err)
	}
	if err := e.Store.Close(); err != nil {
		return fail(err)
	}
	st, err := store.Open(e.Config.DB)
	if err != nil {
		return fail(err)
	}
	const cwd = "/home/mara/src/sandkasten"
	at := time.Date(2026, 10, 30, 9, 12, 0, 0, demo.Location)
	path := filepath.Join(e.Config.Harness.Claude.ProjectsDir, "-home-mara-src-sandkasten", "review.jsonl")
	parent := "claude:7c1d4e90-2b3a-4f58-9a6e-0d8b5c3f1a24"
	write := func(sessions []model.Session, events []model.Event, meta []model.Meta) error {
		src := store.SourceState{Path: path, Harness: "claude", Size: 1000, Offset: 1000, MTime: at, IngestedAt: at}
		_, err := st.WriteBatchOpts(context.Background(), src, sessions, events, store.WriteOptions{Meta: meta})
		return err
	}
	msg := func(id, sid string, ts time.Time, off int64) model.Event {
		return model.Event{ID: id, SessionID: sid, TS: ts, Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman,
			Text: "Wie ist der Stand?", SourcePath: path, SourceOffset: off}
	}
	sessions := []model.Session{
		{ID: parent, Harness: "claude", Cwd: cwd, StartedAt: at, EndedAt: at.Add(time.Hour)},
		{ID: "claude:agent-a3f9c2d17b04e865", Harness: "claude", ParentID: parent, Cwd: cwd, StartedAt: at.Add(8 * time.Minute), EndedAt: at.Add(20 * time.Minute)},
		{ID: "claude:3e8a5f21-6d4b-4c97-b0a2-9f1c7e5d3b68", Harness: "claude", Name: "Wetterdaten prüfen", Cwd: cwd, StartedAt: at.Add(-26 * time.Hour), EndedAt: at.Add(-25 * time.Hour)},
	}
	events := []model.Event{
		msg("rv-1", parent, at, 0),
		msg("rv-2", "claude:agent-a3f9c2d17b04e865", at.Add(8*time.Minute), 100),
		msg("rv-3", "claude:3e8a5f21-6d4b-4c97-b0a2-9f1c7e5d3b68", at.Add(-26*time.Hour), 200),
	}
	// A session the archive knows only from a record without a time: no
	// event, no start.
	meta := []model.Meta{{ID: "rv-m", SessionID: "claude:b5d09c47-1e6a-4a3f-8c72-4e9a0f6b2d13", Type: "permission-mode", SourcePath: path, SourceOffset: 300, Raw: "{}"}}
	if err := write(sessions, events, meta); err != nil {
		_ = st.Close()
		return fail(err)
	}
	assign, err := ops.TenantAssigner(e.Config)
	if err != nil {
		_ = st.Close()
		return fail(err)
	}
	if _, err := st.AssignTenants(context.Background(), store.TenantScope{All: true}, assign); err != nil {
		_ = st.Close()
		return fail(err)
	}
	if err := st.Close(); err != nil {
		return fail(err)
	}
	if e.Store, err = store.OpenReadOnly(e.Config.DB); err != nil {
		return fail(err)
	}
	return e, nil
}

// linkedProjects is the linked projects dir of the Linked home.
const linkedProjects = ".claude-accounts/arbeit/projects"

// layLinked writes the archive of the Linked home anew: three sessions,
// each read in turns through the linked and the standard projects dir.
func (e *Env) layLinked() error {
	if err := e.Store.Close(); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	db := e.Config.DB
	for _, sfx := range []string{"", "-wal", "-shm", ".backup.json"} {
		if err := os.Remove(db + sfx); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("screenshot: %w", err)
		}
	}
	st, err := store.Open(db)
	if err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	for i, name := range []string{"kompass", "wetterwarte", "fahrtenbuch"} {
		id := fmt.Sprintf("claude:5e000000-0000-4000-8000-%012d", i+1)
		for turn, dir := range []string{filepath.Join(e.Home, filepath.FromSlash(linkedProjects)), e.Config.Harness.Claude.ProjectsDir} {
			path := filepath.Join(dir, "-home-mara-src-"+name, strings.TrimPrefix(id, "claude:")+".jsonl")
			at := backupAt.Add(time.Duration(turn-24) * time.Hour)
			var events []model.Event
			for n, text := range []string{"Wie ist der Stand?", "Alle Tests sind grün."} {
				ev := model.Event{ID: fmt.Sprintf("%s-%d-%d", id, turn, n), SessionID: id, TS: at.Add(time.Duration(n) * time.Minute), Kind: model.KindMessage,
					Role: "user", Actor: model.ActorHuman, Text: text, SourcePath: path, SourceOffset: int64(1000*turn + 400*n)}
				if n == 1 {
					ev.Role, ev.Actor = "assistant", model.ActorAgent
				}
				events = append(events, ev)
			}
			meta := model.Meta{ID: fmt.Sprintf("%s-%d-m", id, turn), SessionID: id, Type: "permission-mode", SourcePath: path, SourceOffset: int64(1000*turn + 800), Raw: "{}"}
			src := store.SourceState{Path: path, Harness: "claude", Size: int64(1000 * (turn + 1)), Offset: int64(1000 * (turn + 1)), MTime: at, IngestedAt: at}
			if _, err := st.WriteBatchOpts(context.Background(), src, []model.Session{{ID: id, Harness: "claude", Cwd: "/home/mara/src/" + name, StartedAt: at, EndedAt: at}},
				events, store.WriteOptions{Meta: []model.Meta{meta}}); err != nil {
				_ = st.Close()
				return fmt.Errorf("screenshot: %w", err)
			}
		}
	}
	if err := st.Close(); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	if e.Store, err = store.OpenReadOnly(db); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	return nil
}

// newConfiguredHome lays out a home on the archive at dbPath whose config
// file is the template with the pairs (old, new) replaced, each of which
// must occur.
func newConfiguredHome(home, dbPath string, pairs ...string) (*Env, error) {
	e, err := newHome(home, dbPath, 0)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	text := string(e.configText)
	for i := 0; i+1 < len(pairs); i += 2 {
		if !strings.Contains(text, pairs[i]) {
			return fail(fmt.Errorf("no %q in the config template", pairs[i]))
		}
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	e.configText = []byte(text)
	if err := e.Reset(); err != nil {
		return fail(err)
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		return fail(err)
	}
	return e, nil
}

// newAccountsHome lays out the home of the setup shot of several
// accounts: the demo archive, projects_dirs naming the projects dir of the
// login arbeit (demo.AccountProjects below the home), which exists, and
// no settings.json of that login.
func newAccountsHome(home, dbPath string) (*Env, error) {
	const rel = ".claude-accounts/arbeit/projects"
	e, err := newConfiguredHome(home, dbPath, "projects_dirs = []", `projects_dirs = ["~/`+rel+`"]`)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(rel)), 0o755); err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	return e, nil
}

// newOpenCodeHome lays out the home of the OpenCode setup shot: the demo
// archive, [harness.opencode] enabled, no plugin yet, and OpenCode's
// database at its default place (an empty file: the check only looks
// whether it is there).
func newOpenCodeHome(home, dbPath string) (*Env, error) {
	e, err := newHome(home, dbPath, 0)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	const off = "enabled = false\n# Default: $XDG_DATA_HOME/opencode"
	text := strings.Replace(string(e.configText), off, "enabled = true\n# Default: $XDG_DATA_HOME/opencode", 1)
	if text == string(e.configText) {
		return fail(fmt.Errorf("no %q in the [harness.opencode] section of the config template", off))
	}
	e.configText = []byte(text)
	if err := e.Reset(); err != nil {
		return fail(err)
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		return fail(err)
	}
	if !e.Config.Harness.OpenCode.Enabled {
		return fail(errors.New("harness.opencode not enabled in the OpenCode home"))
	}
	db := e.Config.Harness.OpenCode.DB
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		return fail(err)
	}
	if err := os.WriteFile(db, nil, 0o644); err != nil {
		return fail(err)
	}
	return e, nil
}

// newVibeHome lays out the home of the Vibe setup shot: the demo archive,
// [harness.vibe] enabled, a hooks.toml that runs total-recall on
// session_start only, and the directories of two sessions and a subagent
// (the check only counts them).
func newVibeHome(home, dbPath string) (*Env, error) {
	e, err := newHome(home, dbPath, 0)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	const off = "enabled = false\n# One home per account. Default: $VIBE_HOME"
	text := strings.Replace(string(e.configText), off, "enabled = true\n# One home per account. Default: $VIBE_HOME", 1)
	if text == string(e.configText) {
		return fail(fmt.Errorf("no %q in the [harness.vibe] section of the config template", off))
	}
	e.configText = []byte(text)
	if err := e.Reset(); err != nil {
		return fail(err)
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		return fail(err)
	}
	if !e.Config.Harness.Vibe.Enabled {
		return fail(errors.New("harness.vibe not enabled in the Vibe home"))
	}
	first, _, _ := strings.Cut(ops.VibeHooks("total-recall"), "\n\n")
	vibeHome := filepath.Join(home, ".vibe")
	files := map[string]string{filepath.Join(vibeHome, "hooks.toml"): first + "\n"}
	for _, id := range []string{"c4a1d001-0001-4000-8000-000000000001", "c4a1d002-0002-4000-8000-000000000002", "child-c4a1d003000340008000d003"} {
		files[filepath.Join(vibeHome, "logs", "session", "unified", id, "CURRENT")] = "{}\n"
	}
	for p, content := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return fail(err)
		}
	}
	return e, nil
}

// newCoworkHome lays out the home of the Cowork setup shot: the demo
// archive, [harness.cowork] enabled with the sessions directory at its
// macOS place (the shots load the config as on Linux, where it has no
// default), and in it three sessions, two with a local transcript (the
// check counts them; the files are minimal).
func newCoworkHome(home, dbPath string) (*Env, error) {
	e, err := newHome(home, dbPath, 0)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	const off = "enabled = false\n# Default: ~/Library/Application Support/Claude/local-agent-mode-sessions"
	on := "enabled = true\ndir = \"~/Library/Application Support/Claude/local-agent-mode-sessions\"\n# Default: ~/Library/Application Support/Claude/local-agent-mode-sessions"
	text := strings.Replace(string(e.configText), off, on, 1)
	if text == string(e.configText) {
		return fail(fmt.Errorf("no %q in the [harness.cowork] section of the config template", off))
	}
	e.configText = []byte(text)
	if err := e.Reset(); err != nil {
		return fail(err)
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		return fail(err)
	}
	if !e.Config.Harness.Cowork.Enabled {
		return fail(errors.New("harness.cowork not enabled in the Cowork home"))
	}
	org := filepath.Join(e.Config.Harness.Cowork.Dir, "acct", "org")
	files := map[string]string{"local_1.json": "{}\n", "local_2.json": "{}\n", "local_3.json": "{}\n",
		"local_1/.claude/projects/-sessions-a/s1.jsonl": "{}\n", "local_2/.claude/projects/-sessions-b/s2.jsonl": "{}\n"}
	for rel, content := range files {
		p := filepath.Join(org, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return fail(err)
		}
	}
	return e, nil
}

// newCrushHome lays out the home of the Crush setup shot: the demo
// archive, [harness.crush] enabled, a crushrc whose hooks run
// total-recall on SessionStart only, and projects.json with the project
// wetterwarte and its database (an empty file: the check only looks
// whether it is there).
func newCrushHome(home, dbPath string) (*Env, error) {
	e, err := newHome(home, dbPath, 0)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Env, error) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	const off = "enabled = false\n# Default: $CRUSH_GLOBAL_DATA"
	text := strings.Replace(string(e.configText), off, "enabled = true\n# Default: $CRUSH_GLOBAL_DATA", 1)
	if text == string(e.configText) {
		return fail(fmt.Errorf("no %q in the [harness.crush] section of the config template", off))
	}
	e.configText = []byte(text)
	if err := e.Reset(); err != nil {
		return fail(err)
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		return fail(err)
	}
	if !e.Config.Harness.Crush.Enabled {
		return fail(errors.New("harness.crush not enabled in the Crush home"))
	}
	// Crush's shell config, as most installations have it: an option and
	// the total-recall hook of SessionStart only.
	b := []byte("# Crush\nset_option tui.compact true\nhook add SessionStart --command 'total-recall ingest --hook --detach'\n")
	cfgFile := filepath.Join(ops.CrushConfigDir(home, func(string) string { return "" }), "crushrc")
	project := filepath.Join(home, "src", "wetterwarte")
	files := map[string][]byte{
		cfgFile: b,
		filepath.Join(project, ".crush", "crush.db"): nil,
		filepath.Join(e.Config.Harness.Crush.DataDir, "projects.json"): []byte(`{"projects":[{"path":` + strconvQuote(project) +
			`,"data_dir":` + strconvQuote(filepath.Join(project, ".crush")) + `,"last_accessed":"2026-10-30T21:00:00Z"}]}`),
	}
	for p, data := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return fail(err)
		}
	}
	return e, nil
}

// strconvQuote is s as a JSON string.
func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// newPoolHome lays out the home of the pool conflict: a copy of the demo
// archive (a backup action writes through it, never into the shared
// demo archive), pool_dir set to ~/pool, and the marker of the pool copy
// naming ForeignArchive.
func newPoolHome(home, dbPath string) (*Env, error) {
	b, err := os.ReadFile(dbPath)
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	cp := filepath.Join(filepath.Dir(home), "pool-archive.db")
	if err := os.WriteFile(cp, b, 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	e, err := newHome(home, cp, 0)
	if err != nil {
		return nil, err
	}
	const commented = `# pool_dir = "/Volumes/pool/total-recall"`
	text := []byte(strings.Replace(string(e.configText), commented, `pool_dir = "~/pool"`, 1))
	if string(text) == string(e.configText) {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: no %s in the config template", commented)
	}
	e.configText = text
	if err := e.Reset(); err != nil {
		_ = e.Store.Close()
		return nil, err
	}
	if e.Config, err = config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }}); err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	folder := filepath.Join(e.Config.Backup.PoolDir, demo.Host)
	name := store.BackupFileName(backupAt)
	fi, err := os.Stat(filepath.Join(folder, name))
	if err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	marker := fmt.Sprintf("%s %d %s\n", name, fi.Size(), ForeignArchive)
	if err := os.WriteFile(filepath.Join(folder, pool.MarkerName), []byte(marker), 0o644); err != nil {
		_ = e.Store.Close()
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	return e, nil
}

// projects are the [[project]] definitions of the synthetic config: three
// of the demo's repositories with names, colours and patterns; two of the
// colours differ from the automatic ones, so the shots show them taking
// effect. The dotfiles repository and the notes directory stay without a
// definition, so the projects page has paths to offer.
const projects = `
[[project]]
name = "kompass"
description = "Wanderkarten, alle Repositories"
color = "blue"
match = ["https://git.invalid/mara/kompass*", "~/src/kompass*"]

[[project]]
name = "wetterwarte"
description = "Messstation und Auswertung"
color = "purple"
match = "https://git.invalid/mara/wetterwarte"

[[project]]
name = "fahrtenbuch"
color = "teal"
match = "https://git.invalid/mara/fahrtenbuch"
`

// newHome lays out one home directory. With dbPath the demo archive is
// linked in as the archive; without, an empty archive is created with the
// schema version v.
func newHome(home, dbPath string, v int) (*Env, error) {
	paths := map[string]string{
		"config":     filepath.Join(home, ".config", "total-recall", "config.toml"),
		"db":         filepath.Join(home, ".local", "share", "total-recall", "archive.db"),
		"settings":   filepath.Join(home, ".claude", "settings.json"),
		"claudejson": filepath.Join(home, ".claude.json"),
		"backup":     filepath.Join(home, "Documents", "total-recall", store.BackupFileName(backupAt)),
		"binary":     filepath.Join(home, ".local", "bin", "total-recall"),
	}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, fmt.Errorf("screenshot: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".claude", "projects"), 0o755); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if dbPath != "" {
		abs, err := filepath.Abs(dbPath)
		if err != nil {
			return nil, fmt.Errorf("screenshot: %w", err)
		}
		if err := os.Symlink(abs, paths["db"]); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("screenshot: %w", err)
		}
	} else if err := store.CreateAtVersion(paths["db"], v); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(paths["config"], []byte(config.Template+projects+demo.TenantsTOML), 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(paths["settings"], settingsJSON(), 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(paths["claudejson"], claudeJSON(paths["binary"]), 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(paths["backup"], []byte("not a real backup"), 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.Chtimes(paths["backup"], backupAt, backupAt); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	// The same copy in a pool directory (~/pool/<host>/), for the shots
	// that set [backup] pool_dir; the config leaves it unset.
	poolCopy := filepath.Join(home, "pool", demo.Host, filepath.Base(paths["backup"]))
	if err := os.MkdirAll(filepath.Dir(poolCopy), 0o755); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(poolCopy, []byte("not a real backup"), 0o644); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.Chtimes(poolCopy, backupAt, backupAt); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	if err := os.WriteFile(paths["binary"], []byte("#!/bin/sh\n"), 0o755); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	cfg, err := config.Load(config.Options{GOOS: "linux", Home: home, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return demo.Host, nil }})
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	st, err := store.OpenReadOnly(paths["db"])
	if err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	return &Env{
		Store: st, Home: home, Config: cfg, configText: []byte(config.Template + projects + demo.TenantsTOML),
		View: configview.Options{
			Version:      Version,
			SettingsFile: paths["settings"],
			ClaudeJSON:   paths["claudejson"],
			ProjectDir:   home,
			Getenv:       func(string) string { return "" },
			LookPath: func(file string) (string, error) {
				// Only total-recall: whether a harness is installed must
				// not depend on the machine that renders.
				if file != "total-recall" {
					return "", fs.ErrNotExist
				}
				return paths["binary"], nil
			},
			Executable: func() (string, error) { return paths["binary"], nil },
			VersionOf:  func(string) (string, error) { return Version, nil },
		},
	}, nil
}

// Close closes the archives.
func (e *Env) Close() error {
	err := e.Store.Close()
	if e.Outdated != nil {
		err = errors.Join(err, e.Outdated.Store.Close())
	}
	if e.Pool != nil {
		err = errors.Join(err, e.Pool.Store.Close())
	}
	if e.Crush != nil {
		err = errors.Join(err, e.Crush.Store.Close())
	}
	if e.OpenCode != nil {
		err = errors.Join(err, e.OpenCode.Store.Close())
	}
	if e.Vibe != nil {
		err = errors.Join(err, e.Vibe.Store.Close())
	}
	if e.Cowork != nil {
		err = errors.Join(err, e.Cowork.Store.Close())
	}
	if e.Accounts != nil {
		err = errors.Join(err, e.Accounts.Store.Close())
	}
	for _, h := range []*Env{e.Central, e.PoolHost, e.Linked, e.Review, e.Mixed, e.Temp} {
		if h != nil {
			err = errors.Join(err, h.Store.Close())
		}
	}
	return err
}

// settingsJSON is a Claude Code settings file with the hook block.
func settingsJSON() []byte {
	b, err := json.MarshalIndent(map[string]any{"theme": "dark", "hooks": ops.ClaudeHooks("total-recall")["hooks"]}, "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}

// claudeJSON is a ~/.claude.json with the MCP server entry of total-recall.
func claudeJSON(binary string) []byte {
	b, err := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ops.MCPServerName: ops.ClaudeMCPServer(binary)}}, "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}
