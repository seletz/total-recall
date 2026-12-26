package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// demoCopy puts a copy of the demo archive into the data directory of e, so
// that --save writes below the test's own temp dir.
func demoCopy(t *testing.T, e *testEnv) string {
	t.Helper()
	_, src := fixturedb.Demo(t)
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(e.dir, "data", "archive.db")
	mustWrite(t, dst, string(b))
	return dst
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s: mode %o, want %o", path, got, want)
	}
}

func TestHandoffSave(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db := demoCopy(t, e)
	want := filepath.Join(e.dir, "data", "handoff", "wetterwarte", "AGENTS.md")
	// A second run replaces the file and repairs loose permissions.
	mustWrite(t, want, "# Handoff: wetterwarte\nold\n")
	out := e.mustRun(t, "handoff", "wetterwarte", "--db", db, "--save")
	if out != want+"\n" {
		t.Errorf("stdout %q, want the path %s", out, want)
	}
	b, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if doc := e.mustRun(t, "handoff", "wetterwarte", "--db", db); string(b) != doc {
		t.Errorf("the file differs from stdout:\n%s", b)
	}
	checkMode(t, want, 0o600)
	checkMode(t, filepath.Dir(want), 0o700)
	checkMode(t, filepath.Dir(filepath.Dir(want)), 0o700)
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(want), "*")); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}

	// A chosen tenant has its own file.
	out = e.mustRun(t, "handoff", "wetterwarte", "--db", db, "--save", "--tenant", "globex")
	if out != filepath.Join(e.dir, "data", "handoff", "wetterwarte@globex", "AGENTS.md")+"\n" {
		t.Errorf("tenant path %q", out)
	}
}

func TestHandoffDirName(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ project, tenant, want string }{
		{"kompass", "", "kompass"},
		{"kompass", "acme", "kompass@acme"},
		{"mein projekt", "", "mein projekt"},
	} {
		if got := handoffDirName(tt.project, tt.tenant); got != tt.want {
			t.Errorf("%q %q: %q, want %q", tt.project, tt.tenant, got, tt.want)
		}
	}
	// Names that are no single, visible file name stay below handoff/ and apart.
	seen := map[string]string{}
	for _, p := range []string{"a/b", `a\b`, "a_b", "..", ".", ".hidden", "../../etc"} {
		got := handoffDirName(p, "")
		if got == "" || strings.ContainsAny(got, `/\`) || strings.HasPrefix(got, ".") {
			t.Errorf("%q: unsafe name %q", p, got)
		}
		if o, ok := seen[got]; ok {
			t.Errorf("%q and %q share %q", p, o, got)
		}
		seen[got] = p
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=mara", "-c", "user.email=mara@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestHandoffOut(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db := demoCopy(t, e)
	repo := filepath.Join(e.dir, "repo")
	mustWrite(t, filepath.Join(repo, ".gitignore"), "ignored/\n*.local.md\n!keep.local.md\n")
	mustWrite(t, filepath.Join(repo, "tracked.local.md"), "# Handoff: x\n")
	gitRun(t, repo, "init", "-q")
	gitRun(t, repo, "add", ".gitignore")
	gitRun(t, repo, "add", "-f", "tracked.local.md")
	gitRun(t, repo, "commit", "-qm", "init")
	wt := filepath.Join(e.dir, "wt")
	gitRun(t, repo, "worktree", "add", "-q", wt)
	outside := filepath.Join(e.dir, "outside")
	mustWrite(t, filepath.Join(outside, "notes.md"), "mine\n")
	mustWrite(t, filepath.Join(outside, "old.md"), "# Handoff: kompass\n")
	mustWrite(t, filepath.Join(outside, "empty.md"), "")
	if err := os.Symlink(repo, filepath.Join(outside, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "old.md"), filepath.Join(outside, "alias.md")); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name, path string
		refused    string // part of the error, "" when written
	}{
		{"outside of a repository", filepath.Join(outside, "new", "a.md"), ""},
		{"an earlier handoff", filepath.Join(outside, "old.md"), ""},
		{"an empty file", filepath.Join(outside, "empty.md"), ""},
		{"ignored by directory", filepath.Join(repo, "ignored", "deep", "a.md"), ""},
		{"ignored by pattern", filepath.Join(repo, "a.local.md"), ""},
		{"not ignored", filepath.Join(repo, "a.md"), "does not ignore"},
		{"not ignored, new directory", filepath.Join(repo, "docs", "a.md"), "does not ignore"},
		{"negated pattern", filepath.Join(repo, "keep.local.md"), "does not ignore"},
		{"tracked despite pattern", filepath.Join(repo, "tracked.local.md"), "does not ignore"},
		{"linked worktree", filepath.Join(wt, "a.md"), "does not ignore"},
		{"into a repository through a link", filepath.Join(outside, "link", "a.md"), "does not ignore"},
		{"inside .git", filepath.Join(repo, ".git", "a.md"), "git"},
		{"somebody's file", filepath.Join(outside, "notes.md"), "not a handoff"},
		{"a directory", outside, "not a regular file"},
		{"a symlink", filepath.Join(outside, "alias.md"), "not a regular file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before, beforeErr := os.ReadFile(tt.path)
			r := e.run(t, "", "handoff", "wetterwarte", "--db", db, "--out", tt.path)
			if tt.refused != "" {
				if r.code == 0 || !strings.Contains(r.stderr, tt.refused) || r.stdout != "" {
					t.Fatalf("code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
				}
				after, afterErr := os.ReadFile(tt.path)
				if string(after) != string(before) || (beforeErr == nil) != (afterErr == nil) {
					t.Error("a refused file was changed")
				}
				return
			}
			if r.code != 0 || r.stdout != tt.path+"\n" {
				t.Fatalf("code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
			b, err := os.ReadFile(tt.path)
			if err != nil || !strings.HasPrefix(string(b), "# Handoff: wetterwarte\n") {
				t.Fatalf("%v: %.40q", err, b)
			}
			checkMode(t, tt.path, 0o600)
		})
	}

	// A relative path counts from the working directory.
	e.cwd = repo
	if r := e.run(t, "", "handoff", "wetterwarte", "--db", db, "--out", "rel.md"); r.code == 0 {
		t.Error("a relative path in a repository was written")
	}
	e.cwd = outside
	if out := e.mustRun(t, "handoff", "wetterwarte", "--db", db, "--out", "rel.md"); out != filepath.Join(outside, "rel.md")+"\n" {
		t.Errorf("relative: %q", out)
	}
}

// --save keeps the rule of --out: with the archive inside a repository that
// does not ignore it, nothing is written.
func TestHandoffSaveInRepository(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db := demoCopy(t, e)
	gitRun(t, e.dir, "init", "-q")
	r := e.run(t, "", "handoff", "wetterwarte", "--db", db, "--save")
	if r.code == 0 || !strings.Contains(r.stderr, "does not ignore") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "data", "handoff")); !os.IsNotExist(err) {
		t.Error("something was created")
	}
}

func TestHandoffHarness(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db := demoCopy(t, e)
	dir := filepath.Join(e.dir, "data", "handoff", "wetterwarte")
	file := filepath.Join(dir, "AGENTS.md")
	for _, tt := range []struct {
		harness string
		want    []string
	}{
		{"crush", []string{".crushrc", "option context-path '" + file + "'"}},
		{"opencode", []string{"opencode.json", `"instructions": ["` + file + `"]`}},
		{"vibe", []string{"vibe --add-dir '" + dir + "'"}},
		{"claude", []string{"CLAUDE.local.md", "@" + strings.ReplaceAll(file, " ", `\ `)}},
	} {
		out := e.mustRun(t, "handoff", "wetterwarte", "--db", db, "--save", "--harness", tt.harness)
		if !strings.HasPrefix(out, file+"\n\n") {
			t.Errorf("%s: the path is not first:\n%s", tt.harness, out)
		}
		for _, w := range tt.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: %q is missing:\n%s", tt.harness, w, out)
			}
		}
	}
	// Only the handoff is written.
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("%v: %v", err, entries)
	}
}

func TestHandoffSaveUsage(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	db := demoCopy(t, e)
	for _, args := range [][]string{
		{"--save", "--out", "x.md"},
		{"--save", "--json"},
		{"--out", "x.md", "--format", "jsonl"},
		{"--harness", "crush"},
		{"--save", "--harness", "emacs"},
		{"--out", ""},
	} {
		r := e.run(t, "", append([]string{"handoff", "wetterwarte", "--db", db}, args...)...)
		if r.code == 0 {
			t.Errorf("%v: no error", args)
		}
	}
	if _, err := os.Stat(filepath.Join(e.dir, "data", "handoff")); !os.IsNotExist(err) {
		t.Error("something was written")
	}
}
