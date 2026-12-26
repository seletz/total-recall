package handoff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

func memory(t *testing.T, st *store.Store, key, rootDir, cwd string, day int, files map[string]string) {
	t.Helper()
	u := store.MemoryUpdate{Harness: "claude", Key: key, Root: rootDir, Cwd: cwd}
	for path, body := range files {
		u.Changes = append(u.Changes, store.MemoryChange{Path: path, Size: int64(len(body)), MTime: t0.AddDate(0, 0, day), Content: []byte(body)})
	}
	if _, err := st.WriteMemory(context.Background(), u); err != nil {
		t.Fatal(err)
	}
}

// A project with memory but no sessions does not compete with one that has
// sessions (#632).
func TestMemoryOnlyProjectIsNoCandidate(t *testing.T) {
	for _, tt := range []struct{ name, key, cwd, gitRoot, ref, want string }{
		{"unknown directory", "-home-mara-alt-api", "", "", "api", "kompass-api"},
		{"same base name", "old", "/home/mara/alt/kompass-api", "/home/mara/alt/kompass-api", "kompass-api", "src/kompass-api"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := archive(t)
			memory(t, st, tt.key, "", tt.cwd, 0, map[string]string{"old.md": "Old."})
			if tt.gitRoot != "" {
				if err := st.PutDir(context.Background(), store.DirInfo{Cwd: tt.cwd, GitRoot: tt.gitRoot}); err != nil {
					t.Fatal(err)
				}
			}
			if h := collect(t, st, Options{Project: tt.ref}); h.Project != tt.want {
				t.Errorf("project = %q, want %q", h.Project, tt.want)
			}
			// Among several with sessions it is not listed either.
			_, err := Collect(context.Background(), st, Options{Project: "ompass"})
			if !errors.Is(err, ErrAmbiguous) || strings.Contains(err.Error(), "alt") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// Claude Code keys the memory by the repository root, where perhaps no
// session started: it belongs to the project of that root.
func TestMemoryOfTheRepositoryRoot(t *testing.T) {
	st := archive(t)
	const repo = "/home/mara/src/wetterwarte"
	e := human("Read the sensor")
	e.ID, e.SessionID, e.TS = "w-a", "claude:w", t0
	s := model.Session{ID: "claude:w", Harness: "claude", NativeID: "w", Cwd: repo + "/sensor", GitRoot: repo, StartedAt: t0}
	if err := st.WriteBatch(context.Background(), store.SourceState{Path: "/x/w", Harness: "claude"}, []model.Session{s}, []model.Event{e}); err != nil {
		t.Fatal(err)
	}
	memory(t, st, "-home-mara-src-wetterwarte", "", "", 0, map[string]string{"sensor.md": "The gauge counts tips."})
	for _, ref := range []string{"wetterwarte", "-home-mara-src-wetterwarte"} {
		h := collect(t, st, Options{Project: ref})
		if h.Project != "wetterwarte" || len(h.Memory.Notes) != 1 {
			t.Errorf("%s: project %q, memory %+v", ref, h.Project, h.Memory)
		}
	}
}

// Notes of one name in one directory with different content: the newest
// one is shown, the others are named with their origin.
func TestOlderVersionsOfANote(t *testing.T) {
	st := archive(t)
	const dir = "/home/mara/src/kompass-api"
	memory(t, st, "a", "/home/mara/arbeit/projects", dir, 0, map[string]string{"deploy.md": "Deploy by hand."})
	memory(t, st, "a", "/home/mara/zweit/projects", dir, 1, map[string]string{"deploy.md": "Deploy by pipeline."})
	h := collect(t, st, Options{Project: "kompass-api"})
	m := h.Memory
	if m.Files != 2 || len(m.Notes) != 1 || m.Files != len(m.Notes)+m.User+m.IndexOnly+m.Duplicates+m.Older {
		t.Fatalf("memory = %+v", m)
	}
	n := m.Notes[0]
	if n.Text != "Deploy by pipeline." || len(n.Older) != 1 || originText(n.Older[0].Origins) != dir+" in arbeit" {
		t.Errorf("note = %+v", n)
	}
	out := build(t, st, Options{Project: "kompass-api"})
	want := fmt.Sprintf("Older version from %s in arbeit (2026-10-01): `total-recall blob %s`", dir, n.Older[0].SHA256)
	if strings.Count(out, "### deploy.md") != 1 || !strings.Contains(out, want) || strings.Contains(out, "by hand") {
		t.Errorf("%q in:\n%s", want, out)
	}
}

// With more memory than fits, the text of the first notes arrives before
// older sessions; the latest sessions stay and the limit holds (#632).
func TestMemoryTextBeforeOlderSessions(t *testing.T) {
	st := archive(t)
	for i := range 10 {
		id := fmt.Sprintf("claude:n%d", i)
		at := t0.AddDate(0, 0, 10+i)
		var evs []model.Event
		for j, e := range []model.Event{human(strings.Repeat("please check the map ", 12)), agent(strings.Repeat("the map is checked ", 13))} {
			e.ID, e.SessionID, e.TS = fmt.Sprintf("%s-%d", id, j), id, at.Add(time.Duration(j)*time.Minute)
			evs = append(evs, e)
		}
		s := model.Session{ID: id, Harness: "claude", NativeID: id, Name: fmt.Sprintf("Round %d", i), Cwd: root, GitRoot: root, StartedAt: at, EndedAt: at}
		if err := st.WriteBatch(context.Background(), store.SourceState{Path: "/x/" + id, Harness: "claude"}, []model.Session{s}, evs); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{}
	for i := range 30 {
		files[fmt.Sprintf("note%02d.md", i)] = fmt.Sprintf("---\ndescription: About note %02d\ntype: project\n---\nText of note %02d. %s", i, i, strings.Repeat("Details. ", 150))
	}
	memory(t, st, "k", "", root, 0, files)
	out := build(t, st, Options{})
	if len(out) > DefaultMaxBytes {
		t.Fatalf("%d bytes", len(out))
	}
	if n := strings.Count(out, "### note"); n < 4 {
		t.Errorf("%d notes with text", n)
	}
	if !strings.Contains(out, "##### Tests") {
		t.Error("the text of the feedback note, the first, is missing")
	}
	for _, want := range []string{"**Round 9**", "**Round 8**", "**Round 7**", "text left out for size", "left out for size: `total-recall sessions"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
}

// Another harness in the same directory has a memory of its own: its note
// of the same name stays, and both name the harness.
func TestNotesOfTwoHarnesses(t *testing.T) {
	st := archive(t)
	const dir = "/home/mara/src/kompass-api"
	memory(t, st, "a", "", dir, 0, map[string]string{"deploy.md": "Deploy by hand."})
	if _, err := st.WriteMemory(context.Background(), store.MemoryUpdate{Harness: "cowork", Key: "c", Cwd: dir, Changes: []store.MemoryChange{
		{Path: "deploy.md", Size: 1, MTime: t0, Content: []byte("Deploy by pipeline.")}}}); err != nil {
		t.Fatal(err)
	}
	m := collect(t, st, Options{Project: "kompass-api"}).Memory
	if len(m.Notes) != 2 || m.Older != 0 {
		t.Fatalf("memory = %+v", m)
	}
	out := build(t, st, Options{Project: "kompass-api"})
	for _, want := range []string{"from " + dir + " [claude])", "from " + dir + " [cowork])", "by hand", "by pipeline"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
}
