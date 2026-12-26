package project

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/seletz/total-recall/internal/store"
)

// dirReader reads directories from an in-memory tree ("/home/mara/…").
func dirReader(paths ...string) DirReader {
	m := fstest.MapFS{}
	for _, p := range paths {
		m[p[1:]+"/.keep"] = &fstest.MapFile{}
	}
	return func(name string) ([]fs.DirEntry, error) {
		return fs.ReadDir(m, map[bool]string{true: ".", false: name[1:]}[name == "/"])
	}
}

// TestMemoryPath: a known working directory or git root is certain; a key
// is decoded against the file system (a "-" may be a "/", a "-", a "_" or a
// ".") and is certain only when exactly one path fits; otherwise the path
// is unknown and never a guess (#382).
func TestMemoryPath(t *testing.T) {
	tree := dirReader("/home/mara/src/mein-projekt/web-app", "/home/mara/src/kompass__worktrees/gpx", "/home/mara/src/a.b", "/home/mara/src/a-b", "/home/mara/src/Übung")
	for _, tt := range []struct {
		name     string
		p        store.MemoryProject
		home     string
		read     DirReader
		wantPath string
		wantSrc  string
	}{
		{"cwd", store.MemoryProject{Cwd: "/home/mara/src/x", Key: "-k"}, "/home/mara", tree, "~/src/x", PathCwd},
		{"git root", store.MemoryProject{GitRoot: "/home/mara/src/x", Key: "-k"}, "/home/mara", tree, "~/src/x", PathGitRoot},
		{"hyphens in the directory names", store.MemoryProject{Key: "-home-mara-src-mein-projekt-web-app"}, "/home/mara", tree, "~/src/mein-projekt/web-app", PathKey},
		{"underscores", store.MemoryProject{Key: "-home-mara-src-kompass--worktrees-gpx"}, "/home/mara", tree, "~/src/kompass__worktrees/gpx", PathKey},
		{"one dash for a letter beyond ASCII", store.MemoryProject{Key: "-home-mara-src--bung"}, "/home/mara", tree, "~/src/Übung", PathKey},
		{"two paths fit", store.MemoryProject{Key: "-home-mara-src-a-b"}, "/home/mara", tree, "", PathUnknown},
		{"no such directory", store.MemoryProject{Key: "-home-mara-src-gone-away"}, "/home/mara", tree, "", PathUnknown},
		{"other machine", store.MemoryProject{Key: "-Users-x-src-y"}, "/home/mara", tree, "", PathUnknown},
		{"no reader", store.MemoryProject{Key: "-home-mara-src-kompass"}, "/home/mara", nil, "", PathUnknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path, src := MemoryPathIn(tt.p, tt.home, tt.read)
			if path != tt.wantPath || src != tt.wantSrc {
				t.Errorf("MemoryPathIn = %q, %q; want %q, %q", path, src, tt.wantPath, tt.wantSrc)
			}
		})
	}
}

// TestMemoryLabel: the name comes from a certain path; with an unknown one
// the key stays.
func TestMemoryLabel(t *testing.T) {
	p := store.MemoryProject{Key: "-home-mara-src-gone-away"}
	if got := MemoryLabel(p.Key, p, "", PathUnknown); got != p.Key {
		t.Errorf("unknown path: label = %q, want the key", got)
	}
	if got := MemoryLabel(p.Key, p, "~/src/mein-projekt", PathKey); got != "mein-projekt" {
		t.Errorf("label = %q", got)
	}
	if got := MemoryLabel("kompass", p, "~/src/kompass", PathCwd); got != "kompass" {
		t.Errorf("label = %q", got)
	}
}

// TestRootLabels: only projects whose harness and key have memory in more
// than one root get a label, the name of the configuration directory.
func TestRootLabels(t *testing.T) {
	ps := []store.MemoryProject{
		{ID: 1, Harness: "claude", Key: "-w-kompass", Root: "/h/.claude/projects"},
		{ID: 2, Harness: "claude", Key: "-w-kompass", Root: "/h/.claude-accounts/zweit/projects"},
		{ID: 3, Harness: "claude", Key: "-w-wetterwarte", Root: "/h/.claude/projects"},
		{ID: 4, Harness: "cowork", Key: "-w-kompass", Root: "/h/cowork"},
		{ID: 5, Harness: "claude", Key: "-w-alt", Root: "/h/.claude/projects"},
		{ID: 6, Harness: "claude", Key: "-w-alt"},
	}
	got := RootLabels(ps)
	want := map[int64]string{1: ".claude", 2: "zweit", 5: ".claude", 6: "unknown"}
	if len(got) != len(want) {
		t.Errorf("RootLabels = %v, want %v", got, want)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("RootLabels[%d] = %q, want %q", id, got[id], w)
		}
	}
}

// TestMemoryOfSource: of the memory projects of one project the one whose
// root holds the session's transcript, also through a link to the root;
// else the first.
func TestMemoryOfSource(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, ".claude", "projects")
	second := filepath.Join(dir, "accounts", "arbeit", "projects")
	for _, d := range []string{filepath.Join(first, "-w-kompass"), filepath.Join(second, "-w-kompass")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "accounts", "geteilt")
	if err := os.MkdirAll(link, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(first, filepath.Join(link, "projects")); err != nil {
		t.Fatal(err)
	}
	realFirst, _ := filepath.EvalSymlinks(first)
	realSecond, _ := filepath.EvalSymlinks(second)
	ps := []store.MemoryProject{{ID: 1, Root: realFirst}, {ID: 2, Root: realSecond}, {ID: 3}}
	ids := []int64{1, 2, 3}
	for _, tc := range []struct {
		source string
		want   int64
	}{
		{"", 1},
		{filepath.Join(second, "-w-kompass", "s.jsonl"), 2},
		{filepath.Join(first, "-w-kompass", "s.jsonl"), 1},
		{filepath.Join(link, "projects", "-w-kompass", "s.jsonl"), 1},
		{"/elsewhere/-w-kompass/s.jsonl", 1},
	} {
		if got := MemoryOfSource(ids, ps, tc.source); got != tc.want {
			t.Errorf("MemoryOfSource(%q) = %d, want %d", tc.source, got, tc.want)
		}
	}
	if got := MemoryOfSource([]int64{2, 1}, ps, filepath.Join(link, "projects", "-w-kompass", "s.jsonl")); got != 1 {
		t.Errorf("through the link = %d, want 1", got)
	}
	if got := MemoryOfSource(nil, ps, ""); got != 0 {
		t.Errorf("no ids = %d", got)
	}
}
