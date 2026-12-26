package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

// memTenant is the assignment of a memory project in one line: tenant and
// source, or review reason and candidates; "-" for none.
func memTenant(p MemoryProject) string {
	switch {
	case p.Tenant != "":
		return p.Tenant + " " + p.TenantSource
	case p.TenantReview != "":
		return fmt.Sprint(p.TenantReview, " ", p.TenantCandidates)
	}
	return "-"
}

func memTenants(t *testing.T, s *Store) map[string]string {
	t.Helper()
	ps, err := s.MemoryProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range ps {
		out[p.Root+"|"+p.Key] = memTenant(p)
	}
	return out
}

// loginSession writes a top-level session in cwd with an account, read from
// the source path.
func loginSession(t *testing.T, s *Store, id, cwd, account, source string) {
	t.Helper()
	e := ev(id+"-1", id, "2026-11-02T09:00:00Z", model.ActorHuman, model.KindMessage, "user", "hello")
	e.SourcePath = source
	if err := s.WriteBatch(ctx, SourceState{Path: source, Harness: "claude"}, []model.Session{
		{ID: id, Harness: "claude", Cwd: cwd, AccountID: account, StartedAt: ts("2026-11-02T09:00:00Z")}}, []model.Event{e}); err != nil {
		t.Fatal(err)
	}
}

// accountTenant names the tenant of the accounts acc-acme and acc-globex.
func accountTenant(in TenantInput) TenantAssignment {
	switch in.AccountID {
	case "acc-acme":
		return TenantAssignment{Tenant: "acme", Source: "account"}
	case "acc-globex":
		return TenantAssignment{Tenant: "globex", Source: "account"}
	}
	return TenantAssignment{Reason: "no_match"}
}

func TestAssignMemoryTenants(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	mem := func(key, cwd string) {
		writeMemory(t, s, MemoryUpdate{Harness: "claude", Key: key, Cwd: cwd, Changes: []MemoryChange{change("MEMORY.md", "note of "+key, "2026-11-01T08:00:00Z")}})
	}
	mem("path", "/w/acme/portal")
	mem("root", "/w/elsewhere/lager") // by the git root of its directory
	if err := s.PutDir(ctx, DirInfo{Cwd: "/w/elsewhere/lager", GitRoot: "/w/globex/lager", GitRemoteURL: "https://git.invalid/globex/lager"}); err != nil {
		t.Fatal(err)
	}
	mem("shared", "/w/shared/x")
	mem("none", "/w/kompass")
	mem("unknown", "")
	// A project a central archive received: its host assigns the tenant.
	if _, err := s.db().ExecContext(ctx, `INSERT INTO memory_projects (host, harness, key, cwd) VALUES ('host-b', 'claude', 'received', '/w/acme/x')`); err != nil {
		t.Fatal(err)
	}
	var remotes []string
	assign := func(in TenantInput) TenantAssignment {
		if in.GitRemoteURL != "" {
			remotes = append(remotes, in.GitRemoteURL)
		}
		return assignTest(t)(in)
	}
	st, err := s.AssignMemoryTenants(ctx, assign)
	if err != nil || st.Checked != 5 || st.Changed != 5 {
		t.Fatalf("AssignMemoryTenants = %+v, %v, want 5 checked, 5 changed", st, err)
	}
	want := map[string]string{"|path": "acme rule", "|root": "globex rule", "|shared": "ambiguous [acme globex]",
		"|none": "no_match []", "|unknown": "no_match []", "|received": "-"}
	if got := memTenants(t, s); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("tenants = %v\nwant %v", got, want)
	}
	if !slices.Equal(remotes, []string{"https://git.invalid/globex/lager"}) {
		t.Errorf("remotes seen by the rules = %v", remotes)
	}
	// Repeatable without a write.
	before, _ := s.Revision(ctx)
	if st, err := s.AssignMemoryTenants(ctx, assign); err != nil || st.Changed != 0 || st.Checked != 5 {
		t.Errorf("again = %+v, %v", st, err)
	}
	if after, _ := s.Revision(ctx); after.Revision != before.Revision {
		t.Errorf("revision %d -> %d on a repeated assignment", before.Revision, after.Revision)
	}
	// Without tenants in the config everything is taken back.
	if _, err := s.AssignMemoryTenants(ctx, func(TenantInput) TenantAssignment { return TenantAssignment{} }); err != nil {
		t.Fatal(err)
	}
	if got := memTenants(t, s)["|path"]; got != "-" {
		t.Errorf("after taking back = %q", got)
	}
}

// TestAssignMemoryTenantsAccount: memory carries no login; the logins of
// the sessions of the same project directory stand for it. Logins of
// several tenants, or one without a tenant next to one with, are
// ambiguous: the notes may come from either.
func TestAssignMemoryTenantsAccount(t *testing.T) {
	t.Parallel()
	type sess struct{ account, source string }
	for _, tc := range []struct {
		name     string
		root     string
		sessions []sess
		want     string
	}{
		{"one login", "/r", []sess{{"acc-acme", "/r/-w-x/1.jsonl"}, {"acc-acme", "/r/-w-x/2.jsonl"}}, "acme account"},
		{"two tenants", "/r", []sess{{"acc-globex", "/r/-w-x/1.jsonl"}, {"acc-acme", "/r/-w-x/2.jsonl"}}, "ambiguous [acme globex]"},
		{"a login without a tenant", "/r", []sess{{"acc-acme", "/r/-w-x/1.jsonl"}, {"acc-other", "/r/-w-x/2.jsonl"}}, "ambiguous [acme]"},
		{"a session without a login does not count", "/r", []sess{{"acc-acme", "/r/-w-x/1.jsonl"}, {"", "/r/-w-x/2.jsonl"}}, "acme account"},
		{"the other projects dir does not count", "/r", []sess{{"acc-acme", "/r/-w-x/1.jsonl"}, {"acc-globex", "/r2/-w-x/2.jsonl"}}, "acme account"},
		{"only sessions of the other projects dir", "/r", []sess{{"acc-globex", "/r2/-w-x/2.jsonl"}}, "no_match []"},
		{"no root known: by directory", "", []sess{{"acc-globex", "/r2/-w-x/2.jsonl"}}, "globex account"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, _ := openTestStore(t)
			writeMemory(t, s, MemoryUpdate{Harness: "claude", Key: "-w-x", Root: tc.root, Cwd: "/w/x"})
			for i, x := range tc.sessions {
				loginSession(t, s, fmt.Sprintf("claude:s%d", i), "/w/x", x.account, x.source)
			}
			if _, err := s.AssignMemoryTenants(ctx, accountTenant); err != nil {
				t.Fatal(err)
			}
			if got := memTenants(t, s)[tc.root+"|-w-x"]; got != tc.want {
				t.Errorf("tenant = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestAssignMemoryTenantsLinkedRoot: the root is stored with symbolic links
// resolved, the source of a session as configured.
func TestAssignMemoryTenantsLinkedRoot(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real", "projects", "-w-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	s, _ := openTestStore(t)
	root := filepath.Join(dir, "real", "projects")
	writeMemory(t, s, MemoryUpdate{Harness: "claude", Key: "-w-x", Root: root, Cwd: "/w/x"})
	loginSession(t, s, "claude:s", "/w/x", "acc-acme", filepath.Join(dir, "link", "projects", "-w-x", "s.jsonl"))
	if _, err := s.AssignMemoryTenants(ctx, accountTenant); err != nil {
		t.Fatal(err)
	}
	if got := memTenants(t, s)[root+"|-w-x"]; got != "acme account" {
		t.Errorf("tenant = %q", got)
	}
}

// TestMemoryTenantFilter: files, search and the typed search restricted to
// a tenant never return the memory of another one or of the review list;
// together the parts are the whole.
func TestMemoryTenantFilter(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	for key, cwd := range map[string]string{"a": "/w/acme/portal", "g": "/w/globex/lager", "s": "/w/shared/x"} {
		writeMemory(t, s, MemoryUpdate{Harness: "claude", Key: key, Cwd: cwd, Changes: []MemoryChange{change(key+".md", "beacon notes", "2026-11-01T08:00:00Z")}})
	}
	if _, err := s.AssignMemoryTenants(ctx, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tenant string
		want   []string
	}{
		{"", []string{"a.md", "g.md", "s.md"}}, {"acme", []string{"a.md"}}, {"globex", []string{"g.md"}}, {"hooli", nil},
	} {
		var files, hits, typed []string
		fs, err := s.MemoryFiles(ctx, MemoryFilter{Tenant: tc.tenant})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fs {
			files = append(files, f.Path)
		}
		hs, err := s.SearchMemory(ctx, "beacon", MemorySearchOptions{Tenant: tc.tenant})
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range hs {
			hits = append(hits, h.Path)
		}
		gs, err := s.SearchTyped(ctx, TypedQuery{Text: "beacon", Types: []HitType{TypeMemory}, SessionFilter: SessionFilter{Tenant: tc.tenant, Limit: 1}})
		if err != nil {
			t.Fatal(err)
		}
		if gs[0].Total != len(tc.want) {
			t.Errorf("%q: typed total = %d, want %d", tc.tenant, gs[0].Total, len(tc.want))
		}
		for _, h := range gs[0].Hits {
			typed = append(typed, h.Memory.Path)
		}
		slices.Sort(files)
		slices.Sort(hits)
		if !slices.Equal(files, tc.want) || !slices.Equal(hits, tc.want) || len(typed) != min(1, len(tc.want)) {
			t.Errorf("%q: files %v, hits %v, typed %v, want %v", tc.tenant, files, hits, typed, tc.want)
		}
	}
	// The scope of handoff and of a locked MCP server: a project ID of
	// another tenant does not get past the tenant.
	fs, err := s.MemoryFiles(ctx, MemoryFilter{ProjectIDs: []int64{projectID(t, s, "g")}, Tenant: "acme"})
	if err != nil || len(fs) != 0 {
		t.Errorf("globex project with tenant acme = %v, %v", fs, err)
	}
}

// TestExportMemoryTenant: the tenant travels with the project, also when
// it is assigned or changed after its memory was delivered.
func TestExportMemoryTenant(t *testing.T) {
	t.Parallel()
	src, _ := openTestStore(t)
	dst, _ := openTestStore(t)
	writeMemory(t, src, MemoryUpdate{Harness: "claude", Key: "a", Root: "/r", Cwd: "/w/acme/portal", Changes: []MemoryChange{change("MEMORY.md", "x", "2026-11-01T08:00:00Z")}})
	writeMemory(t, src, MemoryUpdate{Harness: "claude", Key: "s", Root: "/r", Cwd: "/w/shared/x", Changes: []MemoryChange{change("MEMORY.md", "y", "2026-11-01T08:00:00Z")}})
	st, _ := deliver(t, src, dst, "host-a", SyncState{}, 1)
	if got := memTenants(t, dst); got["/r|a"] != "-" {
		t.Errorf("before = %v", got)
	}
	if _, err := src.AssignMemoryTenants(ctx, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	st, _ = deliver(t, src, dst, "host-a", st, 1)
	if got := memTenants(t, dst); got["/r|a"] != "acme rule" || got["/r|s"] != "ambiguous [acme globex]" {
		t.Errorf("assigned = %v", got)
	}
	// The central archive never assigns received memory itself.
	if r, err := dst.AssignMemoryTenants(ctx, func(TenantInput) TenantAssignment { return TenantAssignment{} }); err != nil || r.Checked != 0 {
		t.Errorf("central = %+v, %v", r, err)
	}
	if _, err := src.AssignMemoryTenants(ctx, func(TenantInput) TenantAssignment { return TenantAssignment{Tenant: "globex", Source: "rule"} }); err != nil {
		t.Fatal(err)
	}
	st, _ = deliver(t, src, dst, "host-a", st, 0)
	if got := memTenants(t, dst); got["/r|a"] != "globex rule" || got["/r|s"] != "globex rule" {
		t.Errorf("changed = %v", got)
	}
	if n := countRows(t, dst, "SELECT count(*) FROM memory_projects"); n != 2 {
		t.Errorf("projects = %d", n)
	}
	cs, err := src.Export(ctx, st, 0)
	if err != nil || !cs.Done(st) {
		t.Errorf("not done: %+v, %v", cs, err)
	}
}

// TestMemoryTenantOldSchema: a copy from before v18, opened read-only, has
// no tenants: the list works, a tenant filter is refused, not ignored.
func TestMemoryTenantOldSchema(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "old.db")
	openAtVersion(t, p, 17)
	s, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.MemoryProjects(ctx); err != nil {
		t.Errorf("MemoryProjects = %v", err)
	}
	if _, err := s.MemoryFiles(ctx, MemoryFilter{Tenant: "acme"}); err == nil {
		t.Error("MemoryFiles with a tenant: no error")
	}
	if _, err := s.SearchMemory(ctx, "x", MemorySearchOptions{Tenant: "acme"}); err == nil {
		t.Error("SearchMemory with a tenant: no error")
	}
}
