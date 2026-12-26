package project

import (
	"context"
	"reflect"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

type keySource []store.ProjectKey

func (s keySource) ProjectKeys(context.Context) ([]store.ProjectKey, error) { return s, nil }
func (s keySource) MemoryProjects(context.Context) ([]store.MemoryProject, error) {
	return nil, nil
}

func TestSplits(t *testing.T) {
	const remote = "https://git.invalid/mara/wetterwarte"
	clones := keySource{
		{Key: "/home/mara/src/wetterwarte", Remote: remote},
		{Key: "/home/mara/work/wetterwarte", Remote: remote},
		{Key: "/home/mara/src/kompass", Remote: "https://git.invalid/mara/kompass"},
		{Key: "/home/mara/notizen", Dir: true},
	}
	def := func(name, color string, match ...string) Definition {
		d, err := NewDefinition(name, "", color, match)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	two := []SplitProject{
		{Name: "src/wetterwarte", Keys: []string{"/home/mara/src/wetterwarte"}},
		{Name: "work/wetterwarte", Keys: []string{"/home/mara/work/wetterwarte"}},
	}
	for _, tc := range []struct {
		name string
		keys keySource
		defs []Definition
		want []Split
	}{
		{name: "two clones", keys: clones, want: []Split{{Remote: remote, Projects: two,
			Rule: "[[project]]\nname = \"wetterwarte\"\nmatch = [\"" + remote + "\"]\n"}}},
		{name: "joined by a rule", keys: clones, defs: []Definition{def("wetter", "", remote)}},
		{name: "kept apart on purpose", keys: clones, defs: []Definition{def("a", "", "~/src/wetterwarte"), def("b", "", "~/work/*")}},
		{name: "one is a definition", keys: clones, defs: []Definition{def("Wetter", "blue", "~/src/wetterwarte")}, want: []Split{{
			Remote: remote, Extends: "Wetter",
			Projects: []SplitProject{
				{Name: "Wetter", Keys: []string{"/home/mara/src/wetterwarte"}},
				{Name: "wetterwarte", Keys: []string{"/home/mara/work/wetterwarte"}},
			},
			Rule: "[[project]]\nname = \"Wetter\"\ncolor = \"#4e79a7\"\nmatch = [\"~/src/wetterwarte\", \"" + remote + "\"]\n"}}},
		{name: "name taken by another definition", keys: clones, defs: []Definition{def("wetterwarte", "", "/nowhere")}, want: []Split{{
			Remote: remote, Projects: two,
			Rule: "[[project]]\nname = \"mara/wetterwarte\"\nmatch = [\"" + remote + "\"]\n"}}},
		{name: "local remote", keys: keySource{{Key: "/a/x", Remote: "../x.git"}, {Key: "/b/x", Remote: "../x.git"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := NewResolver(tc.defs, "/home/mara")
			if err != nil {
				t.Fatal(err)
			}
			cat, err := LoadCatalog(context.Background(), tc.keys, res, "/home/mara")
			if err != nil {
				t.Fatal(err)
			}
			if got := cat.Splits(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Splits =\n %#v\nwant\n %#v", got, tc.want)
			}
		})
	}
}
