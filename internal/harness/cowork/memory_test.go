package cowork

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/store"
)

var (
	_ harness.MemorySource = (*Adapter)(nil)
	_ harness.MemoryRooter = (*Adapter)(nil)
)

// memTree is a sessions directory with the memory Cowork keeps: per
// session the Claude Code memory of its projects (kind-wind with the
// connected folder fahrtenbuch, quiet-hill without folder) and the
// memory of the agent of an organization (agent/memory).
type memTree struct{ dir, org string }

const (
	sessKind  = "local_c0000000-0000-4000-8000-000000000001"
	sessQuiet = "local_c0000000-0000-4000-8000-000000000002"
)

func newMemTree(t *testing.T) memTree {
	t.Helper()
	m := memTree{dir: filepath.Join(t.TempDir(), "local-agent-mode-sessions")}
	m.org = filepath.Join(m.dir, "0a0a0000-0000-4000-8000-00000000000a", "0b0b0000-0000-4000-8000-00000000000b")
	m.write(t, sessKind+".json", `{"cliSessionId":"s1","title":"Fahrtenbuch","userSelectedFolders":["/home/mara/src/fahrtenbuch"]}`)
	m.write(t, sessKind+"/.claude/projects/-sessions-kind-wind/memory/MEMORY.md", "# Memory\n- [Fahrten](fahrten.md)\n")
	m.write(t, sessKind+"/.claude/projects/-sessions-kind-wind/memory/fahrten.md", "Fahrten stehen in fahrten.csv.\n")
	m.write(t, sessQuiet+".json", `{"cliSessionId":"s2","userSelectedFolders":[]}`)
	m.write(t, sessQuiet+"/.claude/projects/-sessions-quiet-hill/memory/MEMORY.md", "# Memory of quiet-hill\n")
	// A project without memory directory and a session without metadata
	// have no memory.
	m.write(t, sessKind+"/.claude/projects/-sessions-other/s1.jsonl", "{}\n")
	m.write(t, "local_e0000000-0000-4000-8000-000000000009/.claude/projects/-x/memory/MEMORY.md", "stray\n")
	m.write(t, "agent/memory/preferences.md", "Antworten auf Deutsch.\n")
	return m
}

func (m memTree) write(t *testing.T, rel, content string) {
	t.Helper()
	p := filepath.Join(m.org, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// key is the memory key of a directory below the organization.
func (m memTree) key(rel string) string {
	r, _ := filepath.Rel(m.dir, filepath.Join(m.org, filepath.FromSlash(rel)))
	return filepath.ToSlash(r)
}

// TestMemory: every memory directory of a session's projects and the
// agent's memory of an organization are a project each, keyed by their
// path below the sessions directory; a missing directory is unknown.
func TestMemory(t *testing.T) {
	m := newMemTree(t)
	a := New(m.dir)
	ps, ok, err := a.Memory()
	if err != nil || !ok {
		t.Fatalf("Memory = %v, %v", ok, err)
	}
	got := map[string][]string{}
	for _, p := range ps {
		for _, f := range p.Files {
			got[p.Key] = append(got[p.Key], f.Path)
		}
	}
	want := map[string][]string{
		m.key(sessKind + "/.claude/projects/-sessions-kind-wind"):   {"MEMORY.md", "fahrten.md"},
		m.key(sessQuiet + "/.claude/projects/-sessions-quiet-hill"): {"MEMORY.md"},
		m.key("agent"): {"preferences.md"},
	}
	if len(got) != len(want) {
		t.Errorf("projects %v, want %v", got, want)
	}
	for k, w := range want {
		if g := got[k]; len(g) != len(w) || (len(g) > 0 && g[0] != w[0]) {
			t.Errorf("%s = %v, want %v", k, g, w)
		}
	}
	if _, ok, err := New(filepath.Join(t.TempDir(), "none")).Memory(); ok || err != nil {
		t.Errorf("missing dir: ok %v, err %v", ok, err)
	}
	if _, ok, _ := New("").Memory(); ok {
		t.Error("no dir: ok")
	}
}

func TestMemoryCwdAndRoot(t *testing.T) {
	m := newMemTree(t)
	a := New(m.dir)
	for _, tc := range []struct{ key, want string }{
		{m.key(sessKind + "/.claude/projects/-sessions-kind-wind"), "/home/mara/src/fahrtenbuch"},
		{m.key(sessQuiet + "/.claude/projects/-sessions-quiet-hill"), ""},
		{m.key("agent"), ""},
		{"../../etc", ""},
	} {
		if got := a.MemoryCwd(tc.key, []string{"/home/mara/src/kompass"}); got != tc.want {
			t.Errorf("MemoryCwd(%s) = %q, want %q", tc.key, got, tc.want)
		}
	}
	roots, err := a.MemoryRoots()
	want, _ := filepath.EvalSymlinks(m.dir)
	if err != nil || len(roots) != 1 || roots[0] != want {
		t.Errorf("MemoryRoots = %q, %v; want [%q]", roots, err, want)
	}
}

// TestMemoryIngest: Cowork's memory is archived under the harness cowork
// next to Claude Code's; a session Claude Desktop removed loses its
// memory, Claude Code's memory stays untouched by the scan of Cowork's
// directory and the other way round.
func TestMemoryIngest(t *testing.T) {
	m := newMemTree(t)
	projects := filepath.Join(t.TempDir(), "projects")
	p := filepath.Join(projects, "-w-kompass", "memory", "MEMORY.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("# kompass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	d := ingest.Deps{Store: st, Adapters: []harness.Adapter{claude.New(projects), New(m.dir)}, LockDir: t.TempDir()}
	run := func() ingest.Summary {
		t.Helper()
		sum, err := ingest.Memory(context.Background(), d)
		if err != nil || len(sum.Errors) != 0 {
			t.Fatalf("Memory = %+v, %v", sum, err)
		}
		return sum
	}
	if sum := run(); sum.MemoryVersions != 5 || sum.MemoryDeleted != 0 {
		t.Errorf("first scan = %+v", sum)
	}
	ps, err := st.MemoryProjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byHarness := map[string]int{}
	for _, p := range ps {
		byHarness[p.Harness]++
		if p.Key == m.key(sessKind+"/.claude/projects/-sessions-kind-wind") && p.Cwd != "/home/mara/src/fahrtenbuch" {
			t.Errorf("kind-wind cwd = %q", p.Cwd)
		}
	}
	if byHarness["cowork"] != 3 || byHarness["claude"] != 1 {
		t.Errorf("projects by harness = %v", byHarness)
	}
	if err := os.RemoveAll(filepath.Join(m.org, sessQuiet)); err != nil {
		t.Fatal(err)
	}
	if sum := run(); sum.MemoryVersions != 0 || sum.MemoryDeleted != 1 {
		t.Errorf("session removed = %+v", sum)
	}
}
