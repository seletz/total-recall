package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

const root = "/home/mara/src/kompass"

var t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

// archive is a synthetic archive: kompass with two Claude sessions and one
// of Crush, kompass-api next to it, and the memory of kompass.
func archive(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	add := func(id, dir, title string, day int, evs ...model.Event) {
		t.Helper()
		h, _, _ := strings.Cut(id, ":")
		at := t0.AddDate(0, 0, day)
		for i := range evs {
			evs[i].ID = id + "-" + string(rune('a'+i))
			evs[i].SessionID, evs[i].TS = id, at.Add(time.Duration(i)*time.Minute)
		}
		s := model.Session{ID: id, Harness: h, NativeID: strings.TrimPrefix(id, h+":"), Name: title, Cwd: dir, GitRoot: dir,
			GitRemoteURL: "https://git.invalid/mara/" + filepath.Base(dir), GitBranch: "main", StartedAt: at, EndedAt: at.Add(time.Hour)}
		if err := st.WriteBatch(ctx, store.SourceState{Path: "/x/" + id, Harness: h}, []model.Session{s}, evs); err != nil {
			t.Fatal(err)
		}
	}
	add("claude:s1", root, "GPX export (#12)", 0,
		human("Write the export"), tool("Edit", root+"/gpx/export.go"), tool("Bash", "go test ./..."), agent("Export is done."))
	add("claude:s2", root, "Sorting", 1,
		human("Sort the waypoints, see PR #14"), tool("Edit", root+"/gpx/export.go"), tool("Bash", "go test ./..."), agent("Sorted."))
	add("crush:s3", root, "Offline tiles", 2,
		human("Cache the tiles"), tool("edit", `{"file_path":"tiles/cache.go","old_string":"a"}`), tool("bash", `{"command":"go test ./..."}`),
		agent("The cache works. Shall I add a size limit?"))
	add("claude:other", root+"-api", "Unrelated", 3, human("secret plan of the other project"), agent("ok"))
	file := func(name, typ, body string) store.MemoryChange {
		c := "---\nname: " + name + "\ndescription: About " + name + "\nmetadata:\n  type: " + typ + "\n---\n\n" + body + "\n"
		return store.MemoryChange{Path: name + ".md", Size: int64(len(c)), MTime: t0, Content: []byte(c)}
	}
	index := "# Memory\n\n- [Rules](rules.md) — how to test\n- Loose fact: tiles are 256 px.\n"
	if _, err := st.WriteMemory(ctx, store.MemoryUpdate{Harness: "claude", Key: "k", Cwd: root, Changes: []store.MemoryChange{
		{Path: "MEMORY.md", Size: 1, MTime: t0, Content: []byte(index)},
		file("rules", "feedback", "## Tests\n\nTests are table-driven."),
		file("mara", "user", "Mara prefers short answers."),
		file("key", "project", "The upload uses password=hunter2hunter2X9 today."),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutDir(ctx, store.DirInfo{Cwd: root, GitRoot: root, GitRemoteURL: "https://git.invalid/mara/kompass"}); err != nil {
		t.Fatal(err)
	}
	return st
}

func human(s string) model.Event {
	return model.Event{Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, InputKind: model.InputTyped, Text: s}
}

func agent(s string) model.Event {
	return model.Event{Kind: model.KindMessage, Role: "assistant", Actor: model.ActorAgent, Text: s}
}

func tool(name, arg string) model.Event {
	return model.Event{Kind: model.KindToolUse, Role: "assistant", Actor: model.ActorAgent, ToolName: name, Text: arg}
}

func build(t *testing.T, st *store.Store, o Options) string {
	t.Helper()
	if o.Project == "" {
		o.Project = "kompass"
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 16 << 10
	}
	if o.Sessions == 0 {
		o.Sessions = 10
	}
	o.Location = time.UTC
	out, err := Build(context.Background(), st, o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestContent(t *testing.T) {
	out := build(t, archive(t), Options{})
	for name, want := range map[string]string{
		"sessions of every harness": "3 sessions (claude 2, crush 1)",
		"goal":                      "Asked: Cache the tiles",
		"result":                    "Last answer: Sorted.",
		"open question":             "Shall I add a size limit?",
		"memory with its text":      "Tests are table-driven.",
		"headings are demoted":      "##### Tests",
		"loose line of the index":   "Loose fact: tiles are 256 px.",
		"file counts, relative":     "2× gpx/export.go",
		"file of a JSON argument":   "1× tiles/cache.go",
		"command over harnesses":    "3× `go test ./...`",
		"references":                "#12, PR #14",
		"user notes are only named": "1 file of type user",
		"where to read on":          "total-recall show crush:s3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%s: %q is missing in\n%s", name, want, out)
		}
	}
	for name, not := range map[string]string{
		"other project":         "secret plan",
		"user note":             "short answers",
		"secret":                "hunter2",
		"link line of an index": "[Rules](rules.md)",
	} {
		if strings.Contains(out, not) {
			t.Errorf("%s: %q must not be in the document", name, not)
		}
	}
}

func TestUserMemoryOnRequest(t *testing.T) {
	if out := build(t, archive(t), Options{IncludeUser: true}); !strings.Contains(out, "short answers") {
		t.Error("the user note is missing with IncludeUser")
	}
}

// The budget holds, and what does not fit is counted and named, never
// dropped in silence.
func TestBudget(t *testing.T) {
	st := archive(t)
	full := build(t, st, Options{})
	for limit := 1100; limit <= len(full); limit += 13 {
		out := build(t, st, Options{MaxBytes: limit})
		if len(out) > limit {
			t.Errorf("limit %d: %d bytes", limit, len(out))
		}
		if limit < len(full) && !strings.Contains(out, "left out") {
			t.Errorf("limit %d: nothing says that something is missing", limit)
		}
	}
	_, err := Build(context.Background(), st, Options{Project: "kompass", MaxBytes: 200, Sessions: 5, Location: time.UTC})
	if !errors.Is(err, errBudget) {
		t.Errorf("tiny budget: err = %v", err)
	}
}

func TestProjectMustBeOne(t *testing.T) {
	st := archive(t)
	for ref, want := range map[string]error{"komp": errAmbiguous, "nothing": errNoProject} {
		if _, err := Build(context.Background(), st, Options{Project: ref, MaxBytes: 9000, Sessions: 5, Location: time.UTC}); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", ref, err, want)
		}
	}
}

// A project whose sessions belong to several tenants needs a choice, and
// its memory (which has no tenant) stays out.
func TestTenants(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	for id, name := range map[string]string{"claude:s1": "acme", "claude:s2": "acme", "crush:s3": "globex"} {
		if err := st.SetTenant(ctx, id, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Build(ctx, st, Options{Project: "kompass", MaxBytes: 9000, Sessions: 5, Location: time.UTC}); !errors.Is(err, errTenants) {
		t.Fatalf("mixed tenants: err = %v", err)
	}
	out := build(t, st, Options{Tenant: "acme"})
	for _, not := range []string{"Offline tiles", "tiles/cache.go", "table-driven"} {
		if strings.Contains(out, not) {
			t.Errorf("%q of another or no tenant is in the document", not)
		}
	}
	if !strings.Contains(out, "2 sessions (claude 2)") || !strings.Contains(out, "memory has no tenant") {
		t.Errorf("header or note missing:\n%s", out)
	}
	if _, err := Build(ctx, st, Options{Project: "kompass", Tenant: "nobody", MaxBytes: 9000, Sessions: 5, Location: time.UTC}); !errors.Is(err, errNoProject) {
		t.Errorf("unknown tenant: err = %v", err)
	}
}
