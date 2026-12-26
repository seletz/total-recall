package demo_test

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/screenshot"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

var (
	poolOnce sync.Once
	poolVal  demo.Pool
	poolErr  error
	// poolDir is the directory of a pool sharedPool built; TestMain removes
	// it.
	poolDir string
)

// sharedPool is the demo pool of the package: the prebuilt one
// fixturedb.PoolEnv names (its host summaries are zero), else one built
// once for the package.
func sharedPool(t *testing.T) demo.Pool {
	t.Helper()
	poolOnce.Do(func() {
		if prebuilt := os.Getenv(fixturedb.PoolEnv); prebuilt != "" {
			poolVal, poolErr = demo.PoolAt(prebuilt)
			return
		}
		dir, err := os.MkdirTemp("", "total-recall-pool-")
		if err != nil {
			poolErr = err
			return
		}
		poolDir = dir
		poolVal, poolErr = buildPool(ctx, dir)
	})
	if poolErr != nil {
		t.Fatalf("BuildPool: %v", poolErr)
	}
	return poolVal
}

// buildPool builds the shared pool; TestSharedPoolLeavesNothing replaces
// it.
var buildPool = demo.BuildPool

// TestSharedPoolLeavesNothing: the pool a test run builds is gone after the
// run. The test starts itself as that run, with an empty temp directory and
// a pool that is only a file.
func TestSharedPoolLeavesNothing(t *testing.T) {
	if os.Getenv("SHARED_POOL_CHILD") != "" {
		buildPool = func(_ context.Context, dir string) (demo.Pool, error) {
			return demo.Pool{}, os.WriteFile(filepath.Join(dir, "all.db"), nil, 0o644)
		}
		sharedPool(t)
		return
	}
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSharedPoolLeavesNothing$")
	cmd.Env = append(os.Environ(), "SHARED_POOL_CHILD=1", "TMPDIR="+tmp, fixturedb.PoolEnv+"=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// TestPoolSplitsTheDemo: the hosts of the pool hold disjoint parts of the
// demo transcripts that add up to the reference archive All, which holds
// the same sessions and events as the demo archive.
func TestPoolSplitsTheDemo(t *testing.T) {
	p := sharedPool(t)
	if len(p.Hosts) != len(demo.PoolHosts) {
		t.Fatalf("hosts = %d, want %d", len(p.Hosts), len(demo.PoolHosts))
	}
	_, shared := fixturedb.Demo(t)
	ref := rawDB(t, shared)
	all := rawDB(t, p.All)
	for _, q := range []string{
		"SELECT count(*) FROM sessions",
		"SELECT count(*) FROM events",
		"SELECT count(*) FROM events WHERE actor = 'human'",
		"SELECT count(*) FROM events WHERE kind = 'tool_use'",
	} {
		want := count(t, ref, q)
		if got := count(t, all, q); got != want {
			t.Errorf("All: %s = %d, demo archive %d", q, got, want)
		}
		sum := 0
		for _, h := range p.Hosts {
			n := count(t, rawDB(t, h.Path), q)
			if n == 0 {
				t.Errorf("%s: %s = 0", h.Host, q)
			}
			sum += n
		}
		if sum != want {
			t.Errorf("hosts: %s sums to %d, want %d", q, sum, want)
		}
	}
	for i, h := range p.Hosts {
		if h.Host != demo.PoolHosts[i] {
			t.Errorf("host %d = %q, want %q", i, h.Host, demo.PoolHosts[i])
		}
	}
	// No session is on two hosts.
	seen := map[string]string{}
	for _, h := range p.Hosts {
		for _, id := range column(t, rawDB(t, h.Path), "SELECT id FROM sessions") {
			if o, ok := seen[id]; ok {
				t.Errorf("session %s on %s and %s", id, o, h.Host)
			}
			seen[id] = h.Host
		}
	}
}

// TestPoolHosts: host-b is the agent box with sessions of the kompass
// worktree and wetterwarte only, host-a the notebook with every other
// directory; kompass is worked on from both, so its repository appears on
// both hosts. The claude.ai chats on host-a without a folder (/claude.ai and
// the path of their claude.ai project) are no directory and left out.
func TestPoolHosts(t *testing.T) {
	p := sharedPool(t)
	cwds := map[string][]string{}
	for _, h := range p.Hosts {
		cwds[h.Host] = column(t, rawDB(t, h.Path), "SELECT DISTINCT cwd FROM sessions WHERE parent_id IS NULL AND cwd IS NOT NULL AND cwd <> '' AND cwd <> '/claude.ai' AND cwd NOT LIKE '/claude.ai/%' ORDER BY cwd")
	}
	onB := map[string]bool{demo.Home + "/src/kompass__worktrees/gpx": true, demo.Home + "/src/wetterwarte": true}
	for _, c := range cwds["host-b"] {
		if !onB[c] {
			t.Errorf("host-b has a session in %s", c)
		}
	}
	if n := count(t, rawDB(t, p.Hosts[0].Path), "SELECT count(*) FROM sessions WHERE cwd = ?", demo.Home+"/src/wetterwarte"); n != 0 {
		t.Errorf("host-a has %d sessions of wetterwarte", n)
	}
	if got, want := len(cwds["host-a"]), 5; got != want {
		t.Errorf("host-a cwds = %v, want %d", cwds["host-a"], want)
	}
	if len(cwds["host-b"]) != len(onB) {
		t.Errorf("host-b cwds = %v", cwds["host-b"])
	}
	for _, h := range p.Hosts {
		if n := count(t, rawDB(t, h.Path), "SELECT count(*) FROM sessions WHERE git_root = ?", demo.Home+"/src/kompass"); n == 0 {
			t.Errorf("%s: no session of kompass", h.Host)
		}
	}
}

// TestPoolTokensAndModels: every agent event of the pool carries a model
// and the first event of each API message its tokens, split into fresh
// input, cache write and cache read; the main sessions switch models on
// demo.ModelSwitch, the subagents run on the small model. Tokens per
// model add up over the hosts to the reference archive.
func TestPoolTokensAndModels(t *testing.T) {
	p := sharedPool(t)
	all := rawDB(t, p.All)
	// Vibe names no model for a subagent.
	if n := count(t, all, "SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE e.actor = 'agent' AND (e.model IS NULL OR e.model = '') AND NOT (s.harness = 'vibe' AND s.parent_id IS NOT NULL)"); n != 0 {
		t.Errorf("%d agent events without a model", n)
	}
	if n := count(t, all, "SELECT count(*) FROM events WHERE actor = 'agent' AND model = 'test-model'"); n != 0 {
		t.Errorf("%d agent events with the fixture model", n)
	}
	// Crush keeps tokens per session only: its events carry none.
	if n := count(t, all, "SELECT count(*) FROM events WHERE actor = 'agent' AND session_id LIKE 'claude:%' AND (tokens_in IS NULL OR tokens_out IS NULL OR tokens_out = 0)"); n != 0 {
		t.Errorf("%d agent events without tokens", n)
	}
	if n := count(t, all, "SELECT count(*) FROM events WHERE tokens_in IS NOT NULL AND (tokens_cache_read IS NULL OR tokens_cache_write IS NULL OR tokens_in < tokens_cache_read + tokens_cache_write)"); n != 0 {
		t.Errorf("%d events whose input does not split", n)
	}
	if n := count(t, all, "SELECT count(*) FROM events WHERE tokens_cache_read > 0"); n == 0 {
		t.Error("no cache reads")
	}
	if n := count(t, all, "SELECT count(*) FROM events WHERE session_id LIKE 'crush:%' AND tokens_in IS NOT NULL"); n != 0 {
		t.Errorf("%d Crush events with tokens", n)
	}
	if got := column(t, all, "SELECT DISTINCT model FROM events WHERE session_id LIKE 'crush:%' AND model IS NOT NULL ORDER BY model"); len(got) != 2 {
		t.Errorf("Crush models = %v, want 2", got)
	}
	models := column(t, all, "SELECT DISTINCT model FROM events WHERE model IS NOT NULL AND session_id LIKE 'claude:%' ORDER BY model")
	want := []string{demo.ModelLarge, demo.ModelNext, demo.ModelSmall}
	if len(models) != len(want) {
		t.Fatalf("models = %v, want %v", models, want)
	}
	switchAt := demo.ModelSwitch.UTC().Format("2006-01-02T15:04:05")
	for _, tc := range []struct {
		name, q string
	}{
		{"large model after the switch", "SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE s.parent_id IS NULL AND e.model = '" + demo.ModelLarge + "' AND e.ts >= '" + switchAt + "'"},
		{"next model before the switch", "SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE s.parent_id IS NULL AND e.model = '" + demo.ModelNext + "' AND e.ts < '" + switchAt + "'"},
		{"subagent not on the small model", "SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE s.harness = 'claude' AND s.parent_id IS NOT NULL AND e.actor = 'agent' AND e.model <> '" + demo.ModelSmall + "'"},
		{"main session on the small model", "SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE s.parent_id IS NULL AND e.model = '" + demo.ModelSmall + "'"},
	} {
		if n := count(t, all, tc.q); n != 0 {
			t.Errorf("%s: %d events", tc.name, n)
		}
	}
	const byModel = "SELECT model, coalesce(sum(tokens_in), 0), coalesce(sum(tokens_out), 0), coalesce(sum(tokens_cache_read), 0), coalesce(sum(tokens_cache_write), 0) FROM events WHERE model IS NOT NULL GROUP BY model"
	want4 := tokenSums(t, all, byModel)
	got4 := map[string][4]int64{}
	for _, h := range p.Hosts {
		for m, v := range tokenSums(t, rawDB(t, h.Path), byModel) {
			g := got4[m]
			for i := range g {
				g[i] += v[i]
			}
			got4[m] = g
		}
	}
	for m, w := range want4 {
		if got4[m] != w {
			t.Errorf("%s: hosts %v, All %v", m, got4[m], w)
		}
	}
}

// TestPoolSynthetic: like the demo archive, nothing in the pool points at
// the machine that built it, and a second build yields the same events.
func TestPoolSynthetic(t *testing.T) {
	p := sharedPool(t)
	paths := []string{p.All}
	for _, h := range p.Hosts {
		paths = append(paths, h.Path)
	}
	for _, path := range paths {
		needles := []string{"/Users", "seletz", "/tmp", "/var/", os.TempDir(), filepath.Dir(path)}
		if hit, err := screenshot.Scan(ctx, rawDB(t, path), needles); err != nil {
			t.Fatal(err)
		} else if hit != "" {
			t.Errorf("%s holds a real path in %s", filepath.Base(path), hit)
		}
	}
	// The one build of the package's own (the shared pool may be
	// prebuilt): it yields the same archives, and its summaries count
	// what the hosts' archives hold. It costs minutes under the race
	// detector and checks nothing the detector adds to; there CI checks
	// the same by building the pool twice and comparing the files.
	if raceDetector {
		t.Log("second build skipped under the race detector")
		return
	}
	again, err := demo.BuildPool(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range again.Hosts {
		if dump(t, h.Path) != dump(t, p.Hosts[i].Path) {
			t.Errorf("%s: two builds differ", h.Host)
		}
		db := rawDB(t, h.Path)
		if n := count(t, db, "SELECT count(*) FROM sessions"); n != h.Sessions {
			t.Errorf("%s: sessions = %d, summary %d", h.Host, n, h.Sessions)
		}
		if n := count(t, db, "SELECT count(*) FROM events"); n != h.Events {
			t.Errorf("%s: events = %d, summary %d", h.Host, n, h.Events)
		}
	}
}

func column(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func tokenSums(t *testing.T, db *sql.DB, q string) map[string][4]int64 {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string][4]int64{}
	for rows.Next() {
		var m string
		var v [4]int64
		if err := rows.Scan(&m, &v[0], &v[1], &v[2], &v[3]); err != nil {
			t.Fatal(err)
		}
		out[m] = v
	}
	return out
}

// TestArchiveIdentity: the demo archive and the archives of the pool carry
// fixed IDs (a random one would change every build) and the host they
// belong to; all.db is no host's archive and names none.
func TestArchiveIdentity(t *testing.T) {
	p := sharedPool(t)
	_, shared := fixturedb.Demo(t)
	want := map[string][2]string{
		shared: {demo.ArchiveID, demo.Host},
		p.All:  {demo.PoolArchiveID("all"), ""},
	}
	for _, h := range p.Hosts {
		want[h.Path] = [2]string{demo.PoolArchiveID(h.Host), h.Host}
	}
	ids := map[string]bool{}
	for path, w := range want {
		db := rawDB(t, path)
		got := [2]string{}
		for i, k := range []string{"archive_id", "host"} {
			if err := db.QueryRow("SELECT coalesce((SELECT value FROM archive_meta WHERE key = ?), '')", k).Scan(&got[i]); err != nil {
				t.Fatal(err)
			}
		}
		if got != w {
			t.Errorf("%s: id, host = %v, want %v", filepath.Base(path), got, w)
		}
		if ids[got[0]] {
			t.Errorf("%s: ID %s used twice", filepath.Base(path), got[0])
		}
		ids[got[0]] = true
	}
}

// TestPoolCentral: the central archive of the pool holds every session of
// every host under that host, nothing else, with exactly the human, agent,
// peer and automation events and the tokens of the reference archive (the
// reclassification across hosts on the receiver matches the detection on
// one machine), and the receiver's record of both hosts.
func TestPoolCentral(t *testing.T) {
	p := sharedPool(t)
	c, all := rawDB(t, p.Central), rawDB(t, p.All)
	for _, q := range []string{
		"SELECT count(*) FROM sessions",
		"SELECT count(*) FROM events",
		"SELECT count(*) FROM session_meta",
		"SELECT count(*) FROM events WHERE actor = 'human'",
		"SELECT count(*) FROM events WHERE actor = 'agent'",
		"SELECT count(*) FROM events WHERE actor = 'peer'",
		"SELECT count(*) FROM events WHERE actor = 'automation'",
		"SELECT COALESCE(sum(tokens_in), 0) + COALESCE(sum(tokens_out), 0) FROM events",
	} {
		if got, want := count(t, c, q), count(t, all, q); got != want {
			t.Errorf("%s: central %d, reference %d", q, got, want)
		}
	}
	for _, h := range p.Hosts {
		db := rawDB(t, h.Path)
		if got, want := count(t, c, "SELECT count(*) FROM sessions WHERE host = ?", h.Host), count(t, db, "SELECT count(*) FROM sessions"); got != want {
			t.Errorf("%s: central has %d sessions, the host %d", h.Host, got, want)
		}
		if got := count(t, c, "SELECT count(*) FROM pool_hosts WHERE host = ? AND deliveries > 0 AND events = ?", h.Host, count(t, db, "SELECT count(*) FROM events")); got != 1 {
			t.Errorf("%s: pool_hosts row missing or wrong", h.Host)
		}
	}
	if n := count(t, c, "SELECT count(*) FROM sessions WHERE host = ''"); n != 0 {
		t.Errorf("%d sessions of the central host itself", n)
	}
	if n := count(t, c, "SELECT count(*) FROM archive_meta WHERE (key = 'host' AND value = ?) OR (key = 'archive_id' AND value = ?)",
		demo.CentralHost, demo.PoolArchiveID(demo.CentralHost)); n != 2 {
		t.Errorf("archive identity of the central archive: %d of 2", n)
	}
}

// TestPoolAt: a pool built before is found by its directory, with the
// paths BuildPool gave; a directory without one is an error.
func TestPoolAt(t *testing.T) {
	p := sharedPool(t)
	got, err := demo.PoolAt(filepath.Dir(p.All))
	if err != nil {
		t.Fatal(err)
	}
	if got.All != p.All || got.Central != p.Central || len(got.Hosts) != len(p.Hosts) {
		t.Fatalf("PoolAt = %+v, built %+v", got, p)
	}
	for i, h := range got.Hosts {
		if h.Host != p.Hosts[i].Host || h.Path != p.Hosts[i].Path {
			t.Errorf("host %d = %s %s, built %s %s", i, h.Host, h.Path, p.Hosts[i].Host, p.Hosts[i].Path)
		}
	}
	if _, err := demo.PoolAt(t.TempDir()); err == nil {
		t.Error("PoolAt of an empty directory: no error")
	}
}
