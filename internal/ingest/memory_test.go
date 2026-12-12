package ingest

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/redact"
	"github.com/seletz/total-recall/internal/store"
)

// A synthetic GitHub token: the redactor masks the ghp_ format.
const memToken = "ghp_" + "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"

// memEnv is an ingest environment with memory switched on and two
// projects: alpha (memory only; its cwd is known from an archived
// session) and beta (memory and a transcript naming its cwd).
func memEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	rd, err := redact.New(redact.Options{})
	if err != nil {
		t.Fatal(err)
	}
	e.deps.Redactor = rd
	e.deps.StoreMemory = true
	if err := e.st.WriteBatch(ctx, store.SourceState{}, []model.Session{{ID: "claude:a1", Harness: "claude", NativeID: "a1", Cwd: "/w/alpha"}}, nil); err != nil {
		t.Fatal(err)
	}
	// Real file systems keep nanoseconds, the store milliseconds.
	e.memFile(t, "-w-alpha", "MEMORY.md", "# Memory\n- [Deploy](deploy.md)\n", "2026-10-01T08:00:00.123456789Z")
	e.memFile(t, "-w-alpha", "deploy.md", "Deploy with token "+memToken+" from the vault.\n", "2026-10-01T09:00:00Z")
	e.memFile(t, "-w-beta", "notes.md", "beta lighthouse notes\n", "2026-10-02T08:00:00Z")
	if err := os.WriteFile(filepath.Join(e.projects, "-w-beta", "b1.jsonl"), []byte(`{"type":"user","cwd":"/w/beta"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) memFile(t *testing.T, key, name, content, mtime string) {
	t.Helper()
	e.memFileIn(t, e.projects, key, name, content, mtime)
}

// memFileIn writes a memory file below the projects dir root.
func (e *env) memFileIn(t *testing.T, root, key, name, content, mtime string) {
	t.Helper()
	p := filepath.Join(root, key, "memory", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := time.Parse(time.RFC3339, mtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, m, m); err != nil {
		t.Fatal(err)
	}
}

func memory(t *testing.T, e *env) Summary {
	t.Helper()
	sum, err := Memory(ctx, e.deps)
	if err != nil || len(sum.Errors) != 0 {
		t.Fatalf("Memory = %+v, %v", sum, err)
	}
	return sum
}

func TestMemoryFirstScanAndRedaction(t *testing.T) {
	e := memEnv(t)
	sum := memory(t, e)
	if sum.MemoryVersions != 3 || sum.MemoryDeleted != 0 {
		t.Errorf("first scan = %+v", sum)
	}
	ps, err := e.st.MemoryProjects(ctx)
	if err != nil || len(ps) != 2 {
		t.Fatalf("projects = %+v, %v", ps, err)
	}
	// alpha's cwd comes from the archived session and is resolved through
	// git like a session's; beta's from its transcript.
	if ps[0].Key != "-w-alpha" || ps[0].Cwd != "/w/alpha" || ps[0].GitRoot != "/w/alpha" || ps[0].GitRemoteURL != "https://github.com/o/alpha" || ps[0].Files != 2 {
		t.Errorf("alpha = %+v", ps[0])
	}
	if ps[1].Key != "-w-beta" || ps[1].Cwd != "/w/beta" || ps[1].GitRoot != "" {
		t.Errorf("beta = %+v", ps[1])
	}
	// The content is redacted before it is hashed and indexed.
	_, text, err := e.st.MemoryContent(ctx, ps[0].ID, "deploy.md", time.Time{})
	if err != nil || strings.Contains(text, memToken) || !strings.Contains(text, "«redacted:") || !strings.Contains(text, "from the vault") {
		t.Errorf("deploy.md = %q, %v", text, err)
	}
	if hits, _ := e.st.SearchMemory(ctx, memToken, store.MemorySearchOptions{}); len(hits) != 0 {
		t.Errorf("token in the index: %+v", hits)
	}
	if hits, _ := e.st.SearchMemory(ctx, "vault", store.MemorySearchOptions{}); len(hits) != 1 {
		t.Errorf("vault = %+v", hits)
	}
	// Memory is no event, no session, no source.
	if n := e.count(t, "SELECT count(*) FROM events"); n != 0 {
		t.Errorf("events = %d", n)
	}
	if n := e.count(t, "SELECT count(*) FROM sources"); n != 0 {
		t.Errorf("sources = %d", n)
	}
}

func TestMemoryOnlyReadsChangedFiles(t *testing.T) {
	e := memEnv(t)
	memory(t, e)
	// An unchanged file (same size and mtime) is not read: make it
	// unreadable, the scan must not notice.
	p := filepath.Join(e.projects, "-w-alpha", "memory", "MEMORY.md")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
	sum := memory(t, e)
	if sum.MemoryVersions != 0 || sum.MemoryDeleted != 0 || sum.MemoryRead != 0 {
		t.Errorf("unchanged scan = %+v", sum)
	}
	// A touched file is read but makes no version; a changed one does.
	e.memFile(t, "-w-beta", "notes.md", "beta lighthouse notes\n", "2026-10-03T08:00:00Z")
	e.memFile(t, "-w-alpha", "deploy.md", "Deploy from the vault only.\n", "2026-10-03T09:00:00Z")
	sum = memory(t, e)
	if sum.MemoryVersions != 1 || sum.MemoryRead != 2 {
		t.Errorf("change scan = %+v", sum)
	}
	id := projectByKey(t, e, "-w-alpha")
	vs, err := e.st.MemoryVersions(ctx, id, "deploy.md")
	if err != nil || len(vs) != 2 || !vs[1].TS.Equal(time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("versions = %+v, %v", vs, err)
	}
}

func projectByKey(t *testing.T, e *env, key string) int64 {
	t.Helper()
	ps, err := e.st.MemoryProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Key == key {
			return p.ID
		}
	}
	t.Fatalf("no project %s", key)
	return 0
}

func TestMemoryDeletions(t *testing.T) {
	e := memEnv(t)
	memory(t, e)
	// A deleted file is a version of its own, once.
	if err := os.Remove(filepath.Join(e.projects, "-w-alpha", "memory", "deploy.md")); err != nil {
		t.Fatal(err)
	}
	if sum := memory(t, e); sum.MemoryDeleted != 1 {
		t.Errorf("delete = %+v", sum)
	}
	if sum := memory(t, e); sum.MemoryDeleted != 0 {
		t.Errorf("second scan after delete = %+v", sum)
	}
	// A project whose memory directory is gone loses all its files.
	if err := os.RemoveAll(filepath.Join(e.projects, "-w-beta", "memory")); err != nil {
		t.Fatal(err)
	}
	if sum := memory(t, e); sum.MemoryDeleted != 1 {
		t.Errorf("project gone = %+v", sum)
	}
	// Without the projects dir nothing is known: no deletions.
	if err := os.Rename(e.projects, e.projects+".away"); err != nil {
		t.Fatal(err)
	}
	if sum := memory(t, e); sum.MemoryDeleted != 0 {
		t.Errorf("projects dir missing = %+v", sum)
	}
	if st, _ := e.st.MemoryStats(ctx); st.Files != 1 || st.Deleted != 2 {
		t.Errorf("stats = %+v", st)
	}
}

func TestAllIncludesMemory(t *testing.T) {
	e := memEnv(t)
	e.deps.StoreMemory = false
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "SELECT count(*) FROM memory_versions"); n != 0 {
		t.Errorf("store_memory = false: %d versions", n)
	}
	e.deps.StoreMemory = true
	sum, err := All(ctx, e.deps)
	if err != nil {
		t.Fatal(err)
	}
	if sum.MemoryVersions != 3 {
		t.Errorf("All = %+v", sum)
	}
}

func TestMemoryLocked(t *testing.T) {
	e := memEnv(t)
	unlock, ok, err := lockFile(e.deps.LockDir, "memory:claude")
	if err != nil || !ok {
		t.Fatal(err)
	}
	defer unlock()
	sum := memory(t, e)
	if sum.Locked != 1 || sum.MemoryVersions != 0 {
		t.Errorf("locked = %+v", sum)
	}
}

// withProjects returns e's deps scanning the projects dir dir instead,
// as a hook or `ingest` under another CLAUDE_CONFIG_DIR does (#495).
func (e *env) withProjects(dir string) Deps {
	d := e.deps
	d.Adapters = []harness.Adapter{claude.New(dir)}
	return d
}

func memoryWith(t *testing.T, d Deps) Summary {
	t.Helper()
	sum, err := Memory(ctx, d)
	if err != nil || len(sum.Errors) != 0 {
		t.Fatalf("Memory = %+v, %v", sum, err)
	}
	return sum
}

// TestMemoryPerRoot: deletions are found per projects dir (root), not per
// harness (#495). A scan of a second root (another account, a Cowork
// session) leaves the projects of the first alone; a symbolic link to the
// same dir is the same root; rows from before the root was kept take it
// over on their first scan and are never deleted by a scan of another
// root.
func TestMemoryPerRoot(t *testing.T) {
	type step struct {
		name string
		// dir is "a" (e.projects), "b" (a second root), "link" (a
		// symbolic link to a); run makes changes on disk first.
		dir                 string
		run                 func(t *testing.T, e *env, b string)
		versions, deletions int
	}
	rmFile := func(key, name string) func(t *testing.T, e *env, b string) {
		return func(t *testing.T, e *env, _ string) {
			if err := os.Remove(filepath.Join(e.projects, key, "memory", name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rmMemory := func(key string) func(t *testing.T, e *env, b string) {
		return func(t *testing.T, e *env, _ string) {
			if err := os.RemoveAll(filepath.Join(e.projects, key, "memory")); err != nil {
				t.Fatal(err)
			}
		}
	}
	forgetRoots := func(t *testing.T, e *env, _ string) {
		// Simulate rows written before the root was kept (schema < 14).
		db, err := sql.Open("sqlite", "file:"+e.dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := db.ExecContext(ctx, `UPDATE memory_projects SET root = ''`); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name string
		// projects is how many projects the archive holds at the end:
		// none twice, whatever root saw them.
		projects int
		steps    []step
	}{
		{"second root leaves the first alone", 3, []step{
			{name: "a", dir: "a", versions: 3},
			{name: "b", dir: "b", versions: 1},
			{name: "a again", dir: "a"},
			{name: "b again", dir: "b"},
			{name: "file gone in a", dir: "a", run: rmFile("-w-alpha", "deploy.md"), deletions: 1},
			{name: "b after the deletion in a", dir: "b"},
			{name: "memory dir gone in a", dir: "a", run: rmMemory("-w-beta"), deletions: 1},
		}},
		{"a link to the root is the same root", 2, []step{
			{name: "a", dir: "a", versions: 3},
			{name: "link", dir: "link"},
			{name: "file gone, seen through the link", dir: "link", run: rmFile("-w-alpha", "deploy.md"), deletions: 1},
			{name: "a", dir: "a"},
		}},
		{"rows without a root take the scanned one", 3, []step{
			{name: "a", dir: "a", versions: 3},
			{name: "b scans rows without root", dir: "b", run: forgetRoots, versions: 1},
			{name: "a takes them over", dir: "a"},
			{name: "then deletions in a count", dir: "a", run: rmMemory("-w-beta"), deletions: 1},
			{name: "b", dir: "b"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := memEnv(t)
			b := filepath.Join(e.dir, "account-b", "projects")
			e.memFileIn(t, b, "-w-gamma", "notes.md", "gamma notes\n", "2026-10-03T08:00:00Z")
			link := filepath.Join(e.dir, "account-c", "projects")
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(e.projects, link); err != nil {
				t.Fatal(err)
			}
			dirs := map[string]string{"a": e.projects, "b": b, "link": link}
			for _, s := range tc.steps {
				if s.run != nil {
					s.run(t, e, b)
				}
				sum := memoryWith(t, e.withProjects(dirs[s.dir]))
				if sum.MemoryVersions != s.versions || sum.MemoryDeleted != s.deletions {
					t.Errorf("%s: versions %d, deleted %d; want %d, %d", s.name, sum.MemoryVersions, sum.MemoryDeleted, s.versions, s.deletions)
				}
			}
			if n := e.count(t, "SELECT count(*) FROM memory_projects"); n != tc.projects {
				t.Errorf("projects = %d, want %d", n, tc.projects)
			}
		})
	}
}

// TestMemorySameProjectTwoRoots: the same project in the projects dirs
// of two accounts is two memory projects (#530). Scans of both, or of one
// at a time as hooks under each account do, never move a project between
// the roots, write no versions for unchanged files and delete a file only
// in the root it is gone from.
func TestMemorySameProjectTwoRoots(t *testing.T) {
	e := memEnv(t)
	b := filepath.Join(e.dir, "account-b", "projects")
	e.memFileIn(t, b, "-w-alpha", "MEMORY.md", "# Memory of account b\n", "2026-10-03T08:00:00Z")
	e.memFileIn(t, b, "-w-alpha", "b-only.md", "only in b\n", "2026-10-03T09:00:00Z")
	both := e.deps
	both.Adapters = []harness.Adapter{claude.New(e.projects, claude.WithProjectsDirs(b))}
	for _, s := range []struct {
		name                string
		deps                Deps
		run                 func(t *testing.T)
		versions, deletions int
	}{
		{name: "both", deps: both, versions: 5},
		{name: "both again", deps: both},
		{name: "a alone", deps: e.withProjects(e.projects)},
		{name: "b alone", deps: e.withProjects(b)},
		{name: "both after single scans", deps: both},
		{name: "file gone in a", deps: both, run: func(t *testing.T) {
			if err := os.Remove(filepath.Join(e.projects, "-w-alpha", "memory", "deploy.md")); err != nil {
				t.Fatal(err)
			}
		}, deletions: 1},
		{name: "memory gone in b, a scanned", deps: e.withProjects(e.projects), run: func(t *testing.T) {
			if err := os.RemoveAll(filepath.Join(b, "-w-alpha", "memory")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "memory gone in b, both scanned", deps: both, deletions: 2},
	} {
		if s.run != nil {
			s.run(t)
		}
		sum := memoryWith(t, s.deps)
		if sum.MemoryVersions != s.versions || sum.MemoryDeleted != s.deletions {
			t.Errorf("%s: versions %d, deleted %d; want %d, %d", s.name, sum.MemoryVersions, sum.MemoryDeleted, s.versions, s.deletions)
		}
	}
	ps, err := e.st.MemoryProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	realA, _ := filepath.EvalSymlinks(e.projects)
	realB, _ := filepath.EvalSymlinks(b)
	got := map[string]store.MemoryProject{}
	for _, p := range ps {
		got[p.Root+" "+p.Key] = p
	}
	if len(ps) != 3 {
		t.Errorf("projects = %+v, want alpha in two roots and beta", ps)
	}
	// alpha in a: MEMORY.md left, deploy.md deleted; in b: both deleted;
	// both know the cwd of the archived session.
	if p := got[realA+" -w-alpha"]; p.Files != 1 || p.Deleted != 1 || p.Versions != 3 || p.Cwd != "/w/alpha" {
		t.Errorf("alpha in a = %+v", p)
	}
	if p := got[realB+" -w-alpha"]; p.Files != 0 || p.Deleted != 2 || p.Versions != 4 || p.Cwd != "/w/alpha" {
		t.Errorf("alpha in b = %+v", p)
	}
}
