package handoff

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

func TestSameRemote(t *testing.T) {
	const remote = "https://git.invalid/mara/kompass"
	clone := func(st *store.Store, id, dir string) {
		t.Helper()
		s := model.Session{ID: "crush:" + id, Harness: "crush", NativeID: id, Cwd: dir, GitRoot: dir, GitRemoteURL: remote, StartedAt: t0}
		if err := st.WriteBatch(context.Background(), store.SourceState{Path: "/x/" + id, Harness: "crush"}, []model.Session{s}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// The fixture's repository is at root with the remote above.
	st := archive(t)
	if h := collect(t, st, Options{}); h.SameRemote != nil {
		t.Errorf("one clone: %+v", h.SameRemote)
	}
	clone(st, "c1", "/home/mara/work/kompass")
	h := collect(t, st, Options{Project: root})
	want := &SameRemote{Remote: remote, Others: []Count{{"work/kompass", 1}},
		Rule: "[[project]]\nname = \"kompass\"\nmatch = [\"" + remote + "\"]\n"}
	if !reflect.DeepEqual(h.SameRemote, want) {
		t.Fatalf("SameRemote = %#v, want %#v", h.SameRemote, want)
	}
	out, err := h.Markdown(DefaultMaxBytes, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"not part of this overview: work/kompass (1 session)", "```toml\n" + want.Rule + "```\n"} {
		if !strings.Contains(out, w) {
			t.Errorf("%q is missing in\n%s", w, out)
		}
	}

	// A definition that joins them leaves nothing to say.
	d, err := project.NewDefinition("kompass", "", "", []string{remote})
	if err != nil {
		t.Fatal(err)
	}
	res, err := project.NewResolver([]project.Definition{d}, "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	if h := collect(t, st, Options{Resolver: res}); h.SameRemote != nil || h.Sessions != 4 {
		t.Errorf("joined: %d sessions, %+v", h.Sessions, h.SameRemote)
	}
}

// The overview of one tenant never names the clone of another one.
func TestSameRemoteKeepsToTheTenant(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	s := model.Session{ID: "crush:t", Harness: "crush", NativeID: "t", Cwd: "/w/globex/kompass", GitRoot: "/w/globex/kompass",
		GitRemoteURL: "https://git.invalid/mara/kompass", StartedAt: t0}
	if err := st.WriteBatch(ctx, store.SourceState{Path: "/x/t", Harness: "crush"}, []model.Session{s}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTenant(ctx, s.ID, "globex"); err != nil {
		t.Fatal(err)
	}
	if h := collect(t, st, Options{Project: root}); h.SameRemote != nil {
		t.Errorf("SameRemote = %+v", h.SameRemote)
	}
}

// The rule takes over nothing from the definition of another tenant's
// project: neither its name nor its paths.
func TestSameRemoteRuleKeepsToTheTenant(t *testing.T) {
	const remote = "https://git.invalid/mara/kompass"
	st := archive(t)
	ctx := context.Background()
	for _, s := range []model.Session{
		{ID: "crush:c1", NativeID: "c1", Cwd: "/home/mara/work/kompass"},
		{ID: "crush:t", NativeID: "t", Cwd: "/w/globex/kompass"},
	} {
		s.Harness, s.GitRoot, s.GitRemoteURL, s.StartedAt = "crush", s.Cwd, remote, t0
		if err := st.WriteBatch(ctx, store.SourceState{Path: "/x/" + s.NativeID, Harness: "crush"}, []model.Session{s}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetTenant(ctx, "crush:t", "globex"); err != nil {
		t.Fatal(err)
	}
	d, err := project.NewDefinition("globex-intern", "", "", []string{"/w/globex/kompass"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := project.NewResolver([]project.Definition{d}, "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	h := collect(t, st, Options{Project: root, Resolver: res})
	if h.SameRemote == nil {
		t.Fatal("no hint")
	}
	if want := "[[project]]\nname = \"kompass\"\nmatch = [\"" + remote + "\"]\n"; h.SameRemote.Rule != want || h.SameRemote.Extends != "" {
		t.Errorf("rule = %q, extends %q, want %q", h.SameRemote.Rule, h.SameRemote.Extends, want)
	}
}
