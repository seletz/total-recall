package project

import (
	"context"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

func tempResolver(t *testing.T, defs ...Definition) Resolver {
	t.Helper()
	r, err := NewResolver(defs, "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	return r.WithTempDirs([]string{"/tmp/", "/private/tmp", "/var/folders"})
}

func TestResolverTempDirs(t *testing.T) {
	d, err := NewDefinition("scratch", "", "", []string{"/tmp/keep/*"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, key, want string
		defs            []Definition
	}{
		{name: "below a temp dir", key: "/private/tmp/x/scratchpad", want: ""},
		{name: "the temp dir itself", key: "/tmp", want: ""},
		{name: "trailing slash", key: "/var/folders/ab/T/", want: ""},
		{name: "same prefix, other directory", key: "/tmpfiles/kompass", want: "/tmpfiles/kompass"},
		{name: "outside", key: "/w/kompass", want: "/w/kompass"},
		{name: "not a path", key: "other", want: "other"},
		{name: "a definition wins", key: "/tmp/keep/a", want: "scratch", defs: []Definition{d}},
		{name: "temp beside definitions", key: "/tmp/other", want: "", defs: []Definition{d}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tempResolver(t, tc.defs...).Key(tc.key, true, ""); got != tc.want {
				t.Errorf("Key(%q) = %q, want %q", tc.key, got, tc.want)
			}
		})
	}
	if tempResolver(t).Equal(Resolver{}) {
		t.Error("temp dirs are part of Equal")
	}
}

type tempSource struct{}

func (tempSource) ProjectKeys(context.Context) ([]store.ProjectKey, error) {
	return []store.ProjectKey{
		{Key: "/w/kompass", Sessions: 1},
		{Key: "/private/tmp/kompass-x/scratchpad", Dir: true, Sessions: 2},
	}, nil
}

func (tempSource) MemoryProjects(context.Context) ([]store.MemoryProject, error) {
	return []store.MemoryProject{{ID: 7, Key: "-private-tmp-kompass-y", Cwd: "/private/tmp/kompass-y"}}, nil
}

func TestCatalogTempDirs(t *testing.T) {
	c, err := LoadCatalog(context.Background(), tempSource{}, tempResolver(t), "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range c.Entries() {
		names = append(names, e.Name)
	}
	if !slices.Equal(names, []string{"kompass"}) {
		t.Errorf("entries = %q", names)
	}
	sc, err := c.Scope("komp")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sc.Keys, []string{"/w/kompass"}) || len(sc.MemoryProjectIDs) != 0 {
		t.Errorf("scope = %+v", sc)
	}
	ref := store.ProjectRef{Key: "/private/tmp/kompass-x/scratchpad", Dir: true}
	if n := c.Name(ref); n != "" {
		t.Errorf("Name = %q", n)
	}
	if n, sc := c.ScopeOf(ref, 0); n != "" || len(sc.Keys) != 0 {
		t.Errorf("ScopeOf = %q %+v", n, sc)
	}
}

func TestAssignTempDirs(t *testing.T) {
	keys, _ := tempSource{}.ProjectKeys(context.Background())
	a := NewArchive(keys, "/home/mara")
	as := a.Assign(tempResolver(t))
	if !slices.Equal(as.Unmatched, []int{0}) || !slices.Equal(as.Temp, []int{1}) || len(as.ByName) != 0 {
		t.Errorf("assignment = %+v", as)
	}
}

func TestNamesNoProject(t *testing.T) {
	got := Names([]string{"", "/w/kompass"}, nil, "")
	if got[""] != NoProject {
		t.Errorf("names = %q", got)
	}
}
