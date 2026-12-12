package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

// memProjectsKompass are a repository and its worktree under one name, as
// in the demo archive, and another project.
func memProjectsKompass() []memProject {
	mk := func(name, key, cwd, root, path string) memProject {
		return memProject{MemoryProject: store.MemoryProject{Harness: "claude", Key: key, Cwd: cwd, GitRoot: root}, Name: name, Path: path}
	}
	return []memProject{
		mk("kompass", "-w-kompass", "/w/kompass", "/w/kompass", "/w/kompass"),
		mk("kompass", "-w-kompass--worktrees-gpx", "/w/kompass__worktrees/gpx", "/w/kompass", "/w/kompass__worktrees/gpx"),
		mk("wetterwarte", "-w-wetterwarte", "/w/wetterwarte", "", "/w/wetterwarte"),
		mk("-w-alt", "-w-alt", "", "", ""),
		// Two harnesses in one directory.
		mk("fahrtenbuch", "-w-fahrtenbuch", "/w/fahrtenbuch", "", "/w/fahrtenbuch"),
		mk("fahrtenbuch", "vm/-sessions-ufer", "/w/fahrtenbuch", "", "/w/fahrtenbuch"),
		mk("fahrtenbuch", "-w-fahrtenbuch-alt", "", "", ""),
	}
}

func TestSelectProjects(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		ref  string
		want []string // keys
	}{
		{"", []string{"-w-kompass", "-w-kompass--worktrees-gpx", "-w-wetterwarte", "-w-alt", "-w-fahrtenbuch", "vm/-sessions-ufer", "-w-fahrtenbuch-alt"}},
		{"kompass", []string{"-w-kompass", "-w-kompass--worktrees-gpx"}},
		// The path of one memory directory selects that one, though the
		// worktree shares its git root.
		{"/w/kompass", []string{"-w-kompass"}},
		{"/w/kompass__worktrees/gpx", []string{"-w-kompass--worktrees-gpx"}},
		{"-w-kompass--worktrees-gpx", []string{"-w-kompass--worktrees-gpx"}},
		{"gpx", []string{"-w-kompass--worktrees-gpx"}},
		{"wetter", []string{"-w-wetterwarte"}},
		{"-w-alt", []string{"-w-alt"}},
		{"/w/fahrtenbuch", []string{"-w-fahrtenbuch", "vm/-sessions-ufer"}},
		{"vm/-sessions-ufer", []string{"vm/-sessions-ufer"}},
		{"-w-fahrtenbuch", []string{"-w-fahrtenbuch"}},
		// A trailing slash, as shell completion appends it, or a doubled
		// one names the same directory.
		{"/w/kompass/", []string{"-w-kompass"}},
		{"/w/kompass__worktrees/gpx/", []string{"-w-kompass--worktrees-gpx"}},
		{"/w//fahrtenbuch/", []string{"-w-fahrtenbuch", "vm/-sessions-ufer"}},
		{"vm/-sessions-ufer/", []string{"vm/-sessions-ufer"}},
	} {
		got, err := selectProjects(memProjectsKompass(), c.ref)
		if err != nil {
			t.Errorf("%q: %v", c.ref, err)
			continue
		}
		var keys []string
		for _, p := range got {
			keys = append(keys, p.Key)
		}
		if !slices.Equal(keys, c.want) {
			t.Errorf("%q = %v, want %v", c.ref, keys, c.want)
		}
	}
}

// TestProjectLabels checks the names of the projects an ambiguous file is
// in: a name shared by several gets the path, a name and path shared by
// several the native key, so the labels tell them apart and each one
// selects its project alone with --project (TestSelectProjects).
func TestProjectLabels(t *testing.T) {
	t.Parallel()
	got := projectLabels(memProjectsKompass())
	want := []string{"kompass (/w/kompass)", "kompass (/w/kompass__worktrees/gpx)", "wetterwarte", "-w-alt",
		"fahrtenbuch (-w-fahrtenbuch)", "fahrtenbuch (vm/-sessions-ufer)", "fahrtenbuch (-w-fahrtenbuch-alt)"}
	if !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

// TestSelectProjectsTwoRoots: the same project with memory in the
// projects dirs of two accounts (#530). Name, path and key select both;
// the memory directory (<root>/<key>, with or without /memory) selects
// one, as does the label of the table with the account, which an
// ambiguous file's message uses.
func TestSelectProjectsTwoRoots(t *testing.T) {
	t.Parallel()
	mk := func(id int64, root string) memProject {
		return memProject{MemoryProject: store.MemoryProject{ID: id, Harness: "claude", Key: "-w-kompass", Root: root, Cwd: "/w/kompass"},
			Name: "kompass", Path: "/w/kompass", RootLabel: filepath.Base(filepath.Dir(root))}
	}
	ps := []memProject{mk(1, "/h/.claude/projects"), mk(2, "/h/.claude-accounts/zweit/projects")}
	for _, c := range []struct {
		ref  string
		want []int64
	}{
		{"kompass", []int64{1, 2}},
		{"/w/kompass", []int64{1, 2}},
		{"-w-kompass", []int64{1, 2}},
		{"/h/.claude-accounts/zweit/projects/-w-kompass", []int64{2}},
		{"/h/.claude-accounts/zweit/projects/-w-kompass/memory/", []int64{2}},
		{"/h/.claude/projects/-w-kompass", []int64{1}},
		{"kompass (zweit)", []int64{2}},
		{"kompass (.claude)", []int64{1}},
	} {
		got, err := selectProjects(ps, c.ref)
		if err != nil {
			t.Errorf("%q: %v", c.ref, err)
			continue
		}
		var ids []int64
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		if !slices.Equal(ids, c.want) {
			t.Errorf("%q = %v, want %v", c.ref, ids, c.want)
		}
	}
	want := []string{"kompass (.claude)", "kompass (zweit)"}
	if got := projectLabels(ps); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
	if got := ps[1].display(); got != "kompass (zweit)" {
		t.Errorf("display = %q", got)
	}
}

// TestProjectLabelsSameAccountLabel: two projects of one account label
// (a repository and its worktree, both with memory in two dirs) get the
// memory directory, which selects one.
func TestProjectLabelsSameAccountLabel(t *testing.T) {
	t.Parallel()
	mk := func(key, root string) memProject {
		return memProject{MemoryProject: store.MemoryProject{Harness: "claude", Key: key, Root: root}, Name: "kompass", RootLabel: filepath.Base(filepath.Dir(root))}
	}
	ps := []memProject{mk("-w-kompass", "/h/.claude/projects"), mk("-w-kompass-gpx", "/h/.claude/projects"), mk("-w-kompass", "/h/zweit/projects")}
	want := []string{"kompass (/h/.claude/projects/-w-kompass)", "kompass (/h/.claude/projects/-w-kompass-gpx)", "kompass (zweit)"}
	if got := projectLabels(ps); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
}
