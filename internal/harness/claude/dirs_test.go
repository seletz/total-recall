package claude

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// accountTree lays out two configuration directories like
// ~/.claude and a second account's own one, each with a projects dir and
// a transcript, and a third account whose projects dir is a symbolic link
// to the first (the shared setup before #530).
func accountTree(t *testing.T) (first, second, linked string) {
	t.Helper()
	root := t.TempDir()
	first = filepath.Join(root, ".claude", "projects")
	second = filepath.Join(root, "accounts", "zweit", "projects")
	for _, f := range []string{
		filepath.Join(first, "-w-kompass", "s1.jsonl"),
		filepath.Join(second, "-w-kompass", "s2.jsonl"),
		filepath.Join(second, "-w-kompass", "s2", "subagents", "agent-a.jsonl"),
	} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(`{"type":"user","cwd":"/w/kompass"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linked = filepath.Join(root, "accounts", "geteilt", "projects")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(first, linked); err != nil {
		t.Fatal(err)
	}
	return first, second, linked
}

// TestProjectsDirs: the adapter reads every projects dir once, the one of
// New first; a link to a dir already listed is that dir, a missing one
// is listed and yields nothing, a dir that is itself a link is walked at
// its target (#530).
func TestProjectsDirs(t *testing.T) {
	first, second, linked := accountTree(t)
	missing := filepath.Join(filepath.Dir(second), "..", "fehlt", "projects")
	a := New(first, WithProjectsDirs(linked, second, "", missing, second))
	dirs, err := a.ProjectsDirs()
	if err != nil {
		t.Fatal(err)
	}
	realFirst, _ := filepath.EvalSymlinks(first)
	realSecond, _ := filepath.EvalSymlinks(second)
	if len(dirs) != 3 || dirs[0].Path != first || dirs[0].Real != realFirst || !dirs[0].Exists ||
		len(dirs[0].Same) != 1 || dirs[0].Same[0] != linked ||
		dirs[1].Path != second || dirs[1].Real != realSecond || dirs[2].Exists || dirs[2].Path != filepath.Clean(missing) {
		t.Fatalf("ProjectsDirs = %+v", dirs)
	}
	srcs, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(first, "-w-kompass", "s1.jsonl"),
		filepath.Join(second, "-w-kompass", "s2.jsonl"),
		filepath.Join(second, "-w-kompass", "s2", "subagents", "agent-a.jsonl"),
	}
	if len(srcs) != len(want) {
		t.Fatalf("Sources = %q, want %q", srcs, want)
	}
	for i := range want {
		if srcs[i] != want[i] {
			t.Errorf("Sources[%d] = %q, want %q", i, srcs[i], want[i])
		}
	}
	// A projects dir that is a link and nothing else: its target's files.
	only, err := New(linked).Sources()
	if err != nil || len(only) != 1 || filepath.Base(only[0]) != "s1.jsonl" {
		t.Errorf("Sources of a linked dir = %q, %v", only, err)
	}
	// The same project in two dirs: two memory projects, one per root.
	for _, d := range []string{first, second} {
		if err := os.MkdirAll(filepath.Join(d, "-w-kompass", memoryDir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "-w-kompass", memoryDir, "MEMORY.md"), []byte("# Memory\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ps, ok, err := a.Memory()
	if err != nil || !ok || len(ps) != 2 || ps[0].Root != realFirst || ps[1].Root != realSecond || ps[0].Key != "-w-kompass" || ps[1].Key != "-w-kompass" {
		t.Errorf("Memory = %+v, %v, %v", ps, ok, err)
	}
	roots, err := a.MemoryRoots()
	if err != nil || len(roots) != 2 || roots[0] != realFirst || roots[1] != realSecond {
		t.Errorf("MemoryRoots = %q, %v", roots, err)
	}
	if _, ok, err := New(missing).Memory(); ok || err != nil {
		t.Errorf("Memory of a missing dir: ok %v, %v", ok, err)
	}
}

// TestFileHistoryPerProjectsDir: the backup copies of a transcript are
// read from the file-history dir next to its own projects dir.
func TestFileHistoryPerProjectsDir(t *testing.T) {
	first, second, linked := accountTree(t)
	hist := filepath.Join(filepath.Dir(first), "file-history")
	a := New(first, WithProjectsDirs(second), WithFileHistoryDir(hist))
	for path, want := range map[string]string{
		filepath.Join(first, "-w-kompass", "s1.jsonl"):                           hist,
		filepath.Join(second, "-w-kompass", "s2.jsonl"):                          filepath.Join(filepath.Dir(second), "file-history"),
		filepath.Join(second, "-w-kompass", "s2", "subagents", "agent-a.jsonl"):  filepath.Join(filepath.Dir(second), "file-history"),
		filepath.Join(linked, "-w-kompass", "s1.jsonl"):                          hist,
		filepath.Join(filepath.Dir(first), "elsewhere", "-w-kompass", "s.jsonl"): hist,
	} {
		if got := a.fileHistoryFor(path); got != want {
			t.Errorf("fileHistoryFor(%s) = %q, want %q", path, got, want)
		}
	}
	if got := New(first, WithProjectsDirs(second)).fileHistoryFor(filepath.Join(second, "x.jsonl")); got != "" {
		t.Errorf("file history off: %q", got)
	}
}

// TestSource covers #551: the adapter claims a transcript in one of its
// projects dirs, also when a hook names it through an account dir that
// links to one, and returns the name Sources lists; it claims nothing
// else.
func TestSource(t *testing.T) {
	first, second, linked := accountTree(t)
	other := filepath.Join(filepath.Dir(filepath.Dir(second)), "fremd", "projects")
	tests := []struct {
		name  string
		extra []string
		path  string
		want  string // "" = not claimed
	}{
		{"in projects_dir", nil, filepath.Join(first, "-w-kompass", "s1.jsonl"), filepath.Join(first, "-w-kompass", "s1.jsonl")},
		{"through a linked account dir, not configured", nil, filepath.Join(linked, "-w-kompass", "s1.jsonl"), filepath.Join(first, "-w-kompass", "s1.jsonl")},
		{"through a linked account dir, configured", []string{linked}, filepath.Join(linked, "-w-kompass", "s1.jsonl"), filepath.Join(first, "-w-kompass", "s1.jsonl")},
		{"not written yet, through the link", nil, filepath.Join(linked, "-w-neu", "s9.jsonl"), filepath.Join(first, "-w-neu", "s9.jsonl")},
		{"subagent", nil, filepath.Join(linked, "-w-kompass", "s1", "subagents", "agent-a.jsonl"), filepath.Join(first, "-w-kompass", "s1", "subagents", "agent-a.jsonl")},
		{"further projects dir", []string{second}, filepath.Join(second, "-w-kompass", "s2.jsonl"), filepath.Join(second, "-w-kompass", "s2.jsonl")},
		{"further projects dir not configured", nil, filepath.Join(second, "-w-kompass", "s2.jsonl"), ""},
		{"elsewhere", nil, filepath.Join(other, "-w-x", "s.jsonl"), ""},
		{"not a transcript", nil, filepath.Join(first, "-w-kompass", "notes.txt"), ""},
		{"the dir itself", nil, first + ".jsonl", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := New(first, WithProjectsDirs(tt.extra...))
			got, ok := a.Source(tt.path)
			if ok != (tt.want != "") || got != tt.want {
				t.Errorf("Source(%s) = %q, %v, want %q", tt.path, got, ok, tt.want)
			}
		})
	}
}

// TestFormerSources covers #558: a path below a further projects dir that
// was a symbolic link once has the same file in the dirs before it.
func TestFormerSources(t *testing.T) {
	first, second, linked := accountTree(t)
	missing := filepath.Join(filepath.Dir(second), "fehlt")
	a := New(first, WithProjectsDirs(linked, second, missing))
	rel := filepath.Join("-w-kompass", "s1.jsonl")
	for _, tt := range []struct {
		name, path string
		want       []string
	}{
		{"further dir", filepath.Join(second, rel), []string{filepath.Join(first, rel)}},
		{"first dir", filepath.Join(first, rel), nil},
		{"still a link", filepath.Join(linked, rel), nil},
		{"dir that does not exist", filepath.Join(missing, rel), nil},
		{"no projects dir", filepath.Join(filepath.Dir(first), "x", rel), nil},
		{"no transcript", filepath.Join(second, "-w-kompass", "x.txt"), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := a.FormerSources(tt.path); !slices.Equal(got, tt.want) {
				t.Errorf("FormerSources = %q, want %q", got, tt.want)
			}
		})
	}
}
