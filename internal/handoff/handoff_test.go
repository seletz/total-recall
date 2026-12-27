package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/redact"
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
	index := "# Memory\n\n- [Rules](rules.md) — how to test\n- [Mara](mara.md) — Mara's habits\n- Loose fact: tiles are 256 px.\n"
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

func collect(t *testing.T, st *store.Store, o Options) *Handoff {
	t.Helper()
	if o.Project == "" && o.Dir == "" {
		o.Project = "kompass"
	}
	if o.Redact == nil {
		r, err := redact.New(redact.Options{})
		if err != nil {
			t.Fatal(err)
		}
		o.Redact = r.Text
	}
	h, err := Collect(context.Background(), st, o)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func build(t *testing.T, st *store.Store, o Options) string {
	t.Helper()
	out, err := collect(t, st, o).Markdown(DefaultMaxBytes, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestContent(t *testing.T) {
	out := build(t, archive(t), Options{})
	for name, want := range map[string]string{
		"warning":                   "do not commit",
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
		"other project":             "secret plan",
		"user note":                 "short answers",
		"index line of a user note": "Mara's habits",
		"secret":                    "hunter2",
		"link line of an index":     "[Rules](rules.md)",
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

// The caller's rules run over every text on the way out, whatever the
// archive holds, in the data as in the document.
func TestRedactsWithTheCallersRules(t *testing.T) {
	st := archive(t)
	hide := func(s string) string {
		for _, w := range []string{"tiles", "Offline", "table-driven", "export.go", "go test", "About"} {
			s = strings.ReplaceAll(s, w, "«x»")
		}
		return s
	}
	h := collect(t, st, Options{Redact: hide})
	out, err := h.Markdown(DefaultMaxBytes, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, not := range []string{"tiles", "Offline", "table-driven", "export.go", "go test", "About"} {
		if strings.Contains(out, not) {
			t.Errorf("document has %q", not)
		}
		if strings.Contains(string(b), not) {
			t.Errorf("data has %q", not)
		}
	}
}

func TestFrontmatter(t *testing.T) {
	for _, tt := range []struct{ name, text, typ, about, body string }{
		{"none", "Just text.\n", "", "", "Just text.\n"},
		{"nested type", "---\ndescription: How to\nmetadata:\n  type: feedback\n---\nBody\n", "feedback", "How to", "Body\n"},
		{"quoted, upper case", "---\ntype: \"User\"\n---\nBody\n", "user", "", "Body\n"},
		{"comment", "---\ntype: user # person\n---\nBody\n", "user", "", "Body\n"},
		{"CRLF", "---\r\ntype: user\r\n---\r\nBody\r\n", "user", "", "Body\n"},
		{"byte order mark", "\ufeff---\ntype: user\n---\nBody\n", "user", "", "Body\n"},
		{"end of file after the block", "---\ntype: user\n---", "user", "", ""},
		{"block scalar", "---\ndescription: >\n  folded\ntype: project\n---\nBody", "project", "", "Body"},
	} {
		typ, about, body := splitNote(tt.text)
		if typ != tt.typ || about != tt.about || body != tt.body {
			t.Errorf("%s: %q, %q, %q", tt.name, typ, about, body)
		}
	}
}

func TestDemote(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"heading", "# A\n#### B", "#### A\n###### B"},
		{"no heading", "#12 is open", "#12 is open"},
		{"code stays", "```\n# x\n```\n# A", "```\n# x\n```\n#### A"},
		{"tilde fence", "~~~\n# x\n```\n# y\n~~~\n# A", "~~~\n# x\n```\n# y\n~~~\n#### A"},
		{"open fence is closed", "```sh\nls", "```sh\nls\n```"},
	} {
		if got := demote(tt.in); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestRelative(t *testing.T) {
	s := func(cwd, root string) store.SessionInfo {
		return store.SessionInfo{Session: model.Session{Cwd: cwd, GitRoot: root}}
	}
	for _, tt := range []struct {
		name, path string
		s          store.SessionInfo
		want       string
	}{
		{"below the root", "/r/a/b.go", s("/r", "/r"), "a/b.go"},
		{"session in a subdirectory", "/r/a/b.go", s("/r/a", "/r"), "a/b.go"},
		{"relative to a subdirectory", "b.go", s("/r/a", "/r"), "a/b.go"},
		{"worktree next to the root", "/r__worktrees/x/a.go", s("/r__worktrees/x", "/r"), "a.go"},
		{"worktree, session in the main repository", "/r__worktrees/x/a/b.go", s("/r", "/r"), "a/b.go"},
		{"worktree, session in a subdirectory of it", "/r__worktrees/x/a/b.go", s("/r__worktrees/x/a", "/r"), "a/b.go"},
		{"worktree, session in another one", "/r__worktrees/x/a.go", s("/r__worktrees/y", "/r"), "a.go"},
		{"worktree inside the repository", "/r/.claude/worktrees/x/a.go", s("/r", "/r"), "a.go"},
		{"other inner worktree", "/r/.worktrees/x/a.go", s("/r", "/r"), "a.go"},
		{"directory of another session", "/else/wt/a.go", s("/r", "/r"), "a.go"},
		{"worktrees of another repository", "/q__worktrees/x/a.go", s("/r", "/r"), ""},
		{"file next to the worktrees", "/r__worktrees/a.go", s("/r", "/r"), ""},
		{"no repository", "/n/a.md", s("/n", ""), "a.md"},
		{"outside", "/etc/hosts", s("/r", "/r"), ""},
		{"name with dots", "/r/..a", s("/r", "/r"), "..a"},
	} {
		if got := relative(tt.path, tt.s, []string{"/r", "/else/wt"}); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// The budget holds, and what does not fit is counted and named, never
// dropped in silence.
func TestBudget(t *testing.T) {
	h := collect(t, archive(t), Options{})
	full, err := h.Markdown(1<<20, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	built := 0
	for limit := 100; limit <= len(full); limit += 13 {
		out, err := h.Markdown(limit, time.UTC)
		if errors.Is(err, ErrBudget) && built == 0 {
			continue
		}
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		built++
		if len(out) > limit {
			t.Errorf("limit %d: %d bytes", limit, len(out))
		}
		if limit < len(full) && !strings.Contains(out, "left out") {
			t.Errorf("limit %d: nothing says that something is missing", limit)
		}
	}
	if built == 0 {
		t.Error("no limit below the full size worked")
	}
}

func TestProjectMustBeOne(t *testing.T) {
	st := archive(t)
	for ref, want := range map[string]error{"komp": ErrAmbiguous, "nothing": ErrNoProject, "": ErrNoProject} {
		_, err := Collect(context.Background(), st, Options{Project: ref})
		if !errors.Is(err, want) {
			t.Errorf("%q: err = %v, want %v", ref, err, want)
		}
		if ref == "komp" && !strings.Contains(err.Error(), "kompass, kompass-api") {
			t.Errorf("candidates are missing: %v", err)
		}
	}
}

// Dir names the project of a directory exactly: the parent of all
// projects is none of them.
func TestProjectOfDir(t *testing.T) {
	st := archive(t)
	if h := collect(t, st, Options{Dir: root}); h.Project != "kompass" {
		t.Errorf("project = %q", h.Project)
	}
	for _, dir := range []string{filepath.Dir(root), root + "/gpx", "/"} {
		if _, err := Collect(context.Background(), st, Options{Dir: dir}); !errors.Is(err, ErrNoProject) {
			t.Errorf("%s: err = %v", dir, err)
		}
	}
}

// A path of one of two directories of a defined project means the whole
// project, so its tenants and numbers are those of the other commands.
func TestDefinedProjectIsWhole(t *testing.T) {
	d, err := project.NewDefinition("Karten", "", "", []string{root, root + "-api"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := project.NewResolver([]project.Definition{d}, "")
	if err != nil {
		t.Fatal(err)
	}
	h := collect(t, archive(t), Options{Project: root, Resolver: res})
	if h.Project != "Karten" || h.Sessions != 4 || len(h.Directories) != 2 {
		t.Errorf("project %q, %d sessions, directories %v", h.Project, h.Sessions, h.Directories)
	}
}

// A project whose sessions belong to several tenants needs a choice, and
// its memory stays out.
func TestTenants(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	set := func(id, name string) {
		t.Helper()
		if err := st.SetTenant(ctx, id, name); err != nil {
			t.Fatal(err)
		}
	}
	set("claude:s1", "acme")
	// One assigned, two not: that is mixed too.
	if _, err := Collect(ctx, st, Options{Project: "kompass"}); !errors.Is(err, ErrTenants) || !strings.Contains(err.Error(), "2 without a tenant") {
		t.Fatalf("partly assigned: err = %v", err)
	}
	set("claude:s2", "acme")
	set("crush:s3", "globex")
	if _, err := Collect(ctx, st, Options{Project: "kompass"}); !errors.Is(err, ErrTenants) || !strings.Contains(err.Error(), "acme, globex") {
		t.Fatalf("mixed tenants: err = %v", err)
	}
	var te *TenantsError
	_, err := Collect(ctx, st, Options{Project: "kompass"})
	if !errors.As(err, &te) || te.Project != "kompass" || !slices.Equal(te.Names, []string{"acme", "globex"}) || te.Without != 0 {
		t.Fatalf("tenants of the error = %+v", te)
	}
	h := collect(t, st, Options{Tenant: "acme"})
	if h.Memory.LeftOut != LeftOutTenants || len(h.Memory.Notes) != 0 {
		t.Errorf("memory = %+v", h.Memory)
	}
	out := build(t, st, Options{Tenant: "acme"})
	for _, not := range []string{"Offline tiles", "tiles/cache.go", "table-driven", "globex", "--type memory"} {
		if strings.Contains(out, not) {
			t.Errorf("%q of another or no tenant is in the document", not)
		}
	}
	for _, want := range []string{"2 sessions (claude 2)", "sessions of several tenants", "--project kompass --tenant acme"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
	if _, err := Collect(ctx, st, Options{Project: "kompass", Tenant: "nobody"}); !errors.Is(err, ErrNoProject) {
		t.Errorf("unknown tenant: err = %v", err)
	}
	// All of one tenant: no choice needed, memory included.
	set("crush:s3", "acme")
	if h := collect(t, st, Options{}); h.Tenant != "acme" || h.Memory.LeftOut != "" || len(h.Memory.Notes) == 0 {
		t.Errorf("one tenant: tenant %q, memory %+v", h.Tenant, h.Memory)
	}
}

// A subagent counts with its session; one set to another tenant by hand
// stays out of the document of the session's tenant.
func TestSubagentTenant(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	at := t0.AddDate(0, 0, 2)
	sub := func(id, cmd string) {
		t.Helper()
		e := tool("Bash", cmd)
		e.ID, e.SessionID, e.TS = id+"-a", id, at
		s := model.Session{ID: id, Harness: "claude", NativeID: id, ParentID: "claude:s2", Cwd: root, GitRoot: root, StartedAt: at}
		if err := st.WriteBatch(ctx, store.SourceState{Path: "/x/" + id, Harness: "claude"}, []model.Session{s}, []model.Event{e}); err != nil {
			t.Fatal(err)
		}
	}
	sub("claude:sub1", "make own")
	sub("claude:sub2", "make foreign")
	for id, name := range map[string]string{"claude:s1": "acme", "claude:s2": "acme", "crush:s3": "acme", "claude:sub2": "globex"} {
		if err := st.SetTenant(ctx, id, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Collect(ctx, st, Options{Project: "kompass"}); !errors.Is(err, ErrTenants) {
		t.Fatalf("err = %v", err)
	}
	h := collect(t, st, Options{Tenant: "acme"})
	var cmds []string
	for _, c := range h.Commands {
		cmds = append(cmds, c.Name)
	}
	if !slices.Contains(cmds, "make own") || slices.Contains(cmds, "make foreign") || h.Window.Subagents != 1 {
		t.Errorf("commands %q, %d subagents", cmds, h.Window.Subagents)
	}
}

// Memory of two places in one project says where each note is from.
func TestMemoryOrigin(t *testing.T) {
	st := archive(t)
	if strings.Contains(build(t, st, Options{}), "from "+root) {
		t.Error("origin named although there is only one")
	}
	wt := root + "__worktrees/gpx"
	if _, err := st.WriteMemory(context.Background(), store.MemoryUpdate{Harness: "claude", Key: "wt", Cwd: wt, Changes: []store.MemoryChange{
		{Path: "gpx.md", Size: 1, MTime: t0, Content: []byte("Tracks have gaps.")}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutDir(context.Background(), store.DirInfo{Cwd: wt, GitRoot: root, GitRemoteURL: "https://git.invalid/mara/kompass"}); err != nil {
		t.Fatal(err)
	}
	out := build(t, st, Options{})
	if !strings.Contains(out, "gpx.md (no type, 2026-10-01, from "+wt+")") || !strings.Contains(out, "from "+root+")") {
		t.Errorf("origin is missing:\n%s", out)
	}
}

// With --tenant only memory of the tenant itself is in the document: the
// sessions of a project say nothing about whose its memory is. What stays
// out is counted.
func TestMemoryOfAnotherTenant(t *testing.T) {
	wt := root + "__worktrees/gpx"
	for _, tc := range []struct {
		name           string
		main, worktree store.TenantAssignment
		notes, other   int
	}{
		{"of the tenant", store.TenantAssignment{Tenant: "acme"}, store.TenantAssignment{Tenant: "acme"}, 4, 0},
		{"of another tenant", store.TenantAssignment{Tenant: "globex"}, store.TenantAssignment{Tenant: "globex"}, 0, 5},
		{"on the review list", store.TenantAssignment{Reason: "ambiguous", Candidates: []string{"acme", "globex"}}, store.TenantAssignment{Reason: "no_match"}, 0, 5},
		{"without a tenant", store.TenantAssignment{}, store.TenantAssignment{}, 0, 5},
		{"one place of two", store.TenantAssignment{Tenant: "globex"}, store.TenantAssignment{Tenant: "acme"}, 1, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := archive(t)
			ctx := context.Background()
			if _, err := st.WriteMemory(ctx, store.MemoryUpdate{Harness: "claude", Key: "wt", Cwd: wt, Changes: []store.MemoryChange{
				{Path: "gpx.md", Size: 1, MTime: t0, Content: []byte("Tracks have gaps.")}}}); err != nil {
				t.Fatal(err)
			}
			if err := st.PutDir(ctx, store.DirInfo{Cwd: wt, GitRoot: root, GitRemoteURL: "https://git.invalid/mara/kompass"}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"claude:s1", "claude:s2", "crush:s3"} {
				if err := st.SetTenant(ctx, id, "acme"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := st.AssignMemoryTenants(ctx, func(in store.TenantInput) store.TenantAssignment {
				if in.Cwd == wt {
					return tc.worktree
				}
				return tc.main
			}); err != nil {
				t.Fatal(err)
			}
			h := collect(t, st, Options{Tenant: "acme"})
			m := h.Memory
			if len(m.Notes) != tc.notes || m.OtherTenant != tc.other || m.LeftOut != "" ||
				m.Files != len(m.Notes)+m.User+m.IndexOnly+m.Duplicates || m.Files+m.OtherTenant != 5 {
				t.Errorf("memory = %+v", m)
			}
			out := build(t, st, Options{Tenant: "acme"})
			said := strings.Contains(out, "of memory that does not belong to tenant acme")
			if said != (tc.other > 0) {
				t.Errorf("left out said = %v:\n%s", said, out)
			}
			if tc.main.Tenant != "acme" && strings.Contains(out, "table-driven") {
				t.Errorf("memory of another tenant:\n%s", out)
			}
			// Without --tenant nothing changes.
			if m := collect(t, st, Options{}).Memory; m.Files != 5 || m.OtherTenant != 0 {
				t.Errorf("without --tenant: %+v", m)
			}
		})
	}
}

// The numbers of the data add up.
func TestSums(t *testing.T) {
	h := collect(t, archive(t), Options{Recent: 2})
	n := 0
	for _, c := range h.Harnesses {
		n += c.Count
	}
	if n != h.Sessions || h.Sessions != 3 {
		t.Errorf("harnesses add up to %d of %d", n, h.Sessions)
	}
	if h.Window.Sessions != 2 || len(h.Latest) != 2 {
		t.Errorf("window %+v, %d listed", h.Window, len(h.Latest))
	}
	if m := h.Memory; m.Files != 4 || m.Files != len(m.Notes)+m.User+m.IndexOnly+m.Duplicates {
		t.Errorf("memory %+v", m)
	}
}

// A coordinator in the main repository and agents in worktrees change the
// same file; it counts once under one path. What lies outside of the
// project is counted, so an empty list is no mystery.
func TestFilesOfWorktrees(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	wt := root + "__worktrees/"
	add := func(id, parent, cwd string, paths ...string) {
		t.Helper()
		at := t0.AddDate(0, 0, 9)
		var evs []model.Event
		for i, p := range paths {
			e := tool("Edit", p)
			e.ID, e.SessionID, e.TS = id+"-"+string(rune('a'+i)), id, at
			evs = append(evs, e)
		}
		s := model.Session{ID: id, Harness: "claude", NativeID: id, ParentID: parent, Cwd: cwd, GitRoot: root, StartedAt: at}
		if err := st.WriteBatch(ctx, store.SourceState{Path: "/x/" + id, Harness: "claude"}, []model.Session{s}, evs); err != nil {
			t.Fatal(err)
		}
	}
	add("claude:w1", "", root, wt+"a/route/sort.go", "/home/mara/notes.md")
	add("claude:w2", "", wt+"b", wt+"b/route/sort.go")
	add("claude:w3", "claude:w1", root, wt+"c/route/sort.go")
	h := collect(t, st, Options{Recent: 2})
	if want := []Count{{"route/sort.go", 3}}; !slices.Equal(h.Files, want) || h.FilesOutside != 1 {
		t.Errorf("files %v, %d outside; want %v, 1", h.Files, h.FilesOutside, want)
	}
	out, err := h.Markdown(DefaultMaxBytes, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "3× route/sort.go") || !strings.Contains(out, "1 change of files outside of the project not listed") {
		t.Errorf("document:\n%s", out)
	}
	h.Files = nil
	if out, _ = h.Markdown(DefaultMaxBytes, time.UTC); !strings.Contains(out, "## Files changed most (0 of 0)") {
		t.Error("only changes outside: the section is missing")
	}
}

// Accounts with a projects dir each often hold the same notes: one with
// the same name and content appears once and names every account, of one
// with another content only the newest is shown. The counts still add up to
// the files.
func TestSameNotesInTwoAccounts(t *testing.T) {
	st := archive(t)
	ctx := context.Background()
	note := func(path, body string, day int) store.MemoryChange {
		return store.MemoryChange{Path: path, Size: 1, MTime: t0.AddDate(0, 0, day), Content: []byte(body)}
	}
	user := "---\ntype: user\n---\nMara likes tea."
	for i, account := range []string{"arbeit", "zweit"} {
		if _, err := st.WriteMemory(ctx, store.MemoryUpdate{Harness: "claude", Key: "acc", Root: "/home/mara/" + account + "/projects", Cwd: root, Changes: []store.MemoryChange{
			note("MEMORY.md", "# Memory\n\n- [Same](same.md)\n", 0),
			note("same.md", "The same text.", i),
			note("own.md", "Text of "+account+".", 0),
			note("person.md", user, 0),
		}}); err != nil {
			t.Fatal(err)
		}
	}
	h := collect(t, st, Options{})
	per := map[string]int{}
	for _, n := range h.Memory.Notes {
		per[n.Path]++
		if n.Path == "same.md" {
			if want := []Origin{{root, "arbeit", ""}, {root, "zweit", ""}}; !slices.Equal(n.Origins, want) || !n.Changed.Equal(t0.AddDate(0, 0, 1)) {
				t.Errorf("origins %v, changed %s", n.Origins, n.Changed)
			}
		}
	}
	if per["same.md"] != 1 || per["own.md"] != 1 {
		t.Errorf("notes %v", per)
	}
	// 4 of archive and 2×4 here: same, index and person are there twice.
	if m := h.Memory; m.Files != 12 || m.User != 2 || m.IndexOnly != 1 || m.Duplicates != 3 || m.Older != 1 || m.Files != len(m.Notes)+m.User+m.IndexOnly+m.Duplicates+m.Older {
		t.Errorf("files %d, notes %d, user %d, index %d, duplicates %d, older %d", m.Files, len(m.Notes), m.User, m.IndexOnly, m.Duplicates, m.Older)
	}
	out, err := h.Markdown(DefaultMaxBytes, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "The same text.") != 1 || !strings.Contains(out, "same.md (no type, 2026-10-02, from "+root+" in arbeit, zweit)") {
		t.Errorf("document:\n%s", out)
	}
}

func TestOriginText(t *testing.T) {
	for _, tt := range []struct {
		in   []Origin
		want string
	}{
		{nil, ""},
		{[]Origin{{"/r", "", ""}}, "/r"},
		{[]Origin{{"/r", "", "claude"}, {"/r", "", "cowork"}}, "/r [claude]; /r [cowork]"},
		{[]Origin{{"/r", ".claude", ""}, {"/r", "zweit", ""}}, "/r in .claude, zweit"},
		{[]Origin{{"/r", "zweit", ""}, {"/w", "", ""}, {"/r", "arbeit", ""}}, "/r in zweit, arbeit; /w"},
	} {
		if got := originText(tt.in); got != tt.want {
			t.Errorf("%v: %q, want %q", tt.in, got, tt.want)
		}
	}
}
