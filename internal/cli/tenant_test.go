package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/store"
)

// tenantEnv is a test environment on the demo archive with the logins and
// tenants of the demo user (demo.AccountsTOML, demo.TenantsTOML).
func tenantEnv(t *testing.T) (*testEnv, string) {
	t.Helper()
	e, db := accountsEnv(t)
	appendConfig(t, e, demo.TenantsTOML)
	return e, db
}

// tenantCopy is tenantEnv on a copy of the demo archive, for the commands
// that write.
func tenantCopy(t *testing.T) (*testEnv, string) {
	t.Helper()
	e, shared := tenantEnv(t)
	db := filepath.Join(t.TempDir(), "archive.db")
	src, err := os.Open(shared)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.Create(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	return e, db
}

// TestTenantListSumsEqualTotal: on the real --json output of the demo
// archive the sessions of the tenants, the review list and the unassigned
// ones add up to every session; hooli is configured without sessions.
func TestTenantListSumsEqualTotal(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	l := decode[TenantListJSON](t, e.mustRun(t, "--db", db, "tenant", "list", "--json"))
	var names []string
	sum := l.Review + l.Unassigned
	for _, tn := range l.Tenants {
		names = append(names, tn.Name)
		sum += tn.Sessions
		if !tn.Configured {
			t.Errorf("%s not configured", tn.Name)
		}
	}
	if !slices.Equal(names, []string{"acme", "globex", "hooli", "privat"}) {
		t.Errorf("tenants = %v", names)
	}
	all := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "sessions", "--json", "--subagents", "--all-sessions"))
	if sum != l.Sessions || l.Sessions != int64(len(all)) || l.Review != 2 || l.Unassigned != 0 {
		t.Errorf("list = %+v (sum %d), %d sessions in the archive", l, sum, len(all))
	}
	for _, tn := range l.Tenants {
		if tn.Name == "hooli" && tn.Sessions != 0 {
			t.Errorf("hooli = %+v", tn)
		}
	}
	out := e.mustRun(t, "--db", db, "tenant", "list")
	for _, want := range []string{"TENANT", "SESSIONS", "acme", "hooli", "(review)", "total"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
}

// TestStatsByTenantSumsEqualTotal: --by tenant adds up to the total of
// the plain stats, and --tenant keeps one tenant's part.
func TestStatsByTenantSumsEqualTotal(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	plain := decode[struct {
		Total struct{ Sessions, Human, Agent int }
	}](t, e.mustRun(t, append([]string{"--db", db, "stats", "--json"}, accRange...)...))
	by := series(t, e, db, "--by", "tenant", "--period", "month")
	var sum struct{ Sessions, Human, Agent int }
	keys := map[string]bool{}
	for _, k := range by.ByKey {
		keys[k.Key] = true
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
	}
	if sum != plain.Total || by.Total != plain.Total {
		t.Errorf("by tenant sum %+v, series total %+v, stats total %+v", sum, by.Total, plain.Total)
	}
	for _, k := range []string{"acme", "globex", "privat", "(review)"} {
		if !keys[k] {
			t.Errorf("--by tenant lacks %s: %v", k, by.Keys)
		}
	}
	acme := decode[struct {
		Total struct{ Sessions, Human, Agent int }
	}](t, e.mustRun(t, append([]string{"--db", db, "stats", "--json", "--tenant", "acme"}, accRange...)...))
	for _, k := range by.ByKey {
		if k.Key == "acme" && (k.Human != acme.Total.Human || k.Agent != acme.Total.Agent) {
			t.Errorf("--tenant acme = %+v, --by tenant acme = %+v", acme.Total, k)
		}
	}
	// With --worktime the tenant's working time alone (#527).
	wt := decode[struct {
		Tenant string `json:"tenant"`
	}](t, e.mustRun(t, append([]string{"--db", db, "stats", "--json", "--tenant", "acme", "--worktime"}, accRange...)...))
	if wt.Tenant != "acme" {
		t.Errorf("--tenant with --worktime: tenant %q", wt.Tenant)
	}
	if r := e.run(t, "", "--db", db, "stats", "--tenant", "acme", "--tools"); r.code == 0 {
		t.Error("--tenant with --tools: no usage error")
	}
}

func TestSessionsTenant(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	list := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "sessions", "--json", "--tenant", "globex", "--subagents"))
	if len(list) == 0 {
		t.Fatal("no globex session")
	}
	for _, s := range list {
		if s.Tenant != "globex" || s.TenantSource != "rule" || s.ReviewReason != "" || s.ReviewCandidates == nil || len(s.ReviewCandidates) != 0 {
			t.Errorf("globex session = %+v", s)
		}
	}
	out := e.mustRun(t, "--db", db, "sessions", "--tenant", "globex", "--limit", "3")
	if !strings.Contains(out, "TENANT") || !strings.Contains(out, "globex") {
		t.Errorf("table without the tenant:\n%s", out)
	}
}

func TestTenantReview(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	list := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json"))
	reasons := map[string][]string{}
	for _, s := range list {
		reasons[string(s.ReviewReason)] = s.ReviewCandidates
		if s.Tenant != "" {
			t.Errorf("review session with a tenant: %+v", s)
		}
	}
	if len(list) != 2 || !slices.Equal(reasons["ambiguous"], []string{"hooli", "privat"}) || reasons["no_match"] == nil {
		t.Errorf("review = %+v", list)
	}
	out := e.mustRun(t, "--db", db, "tenant", "review")
	for _, want := range []string{"REASON", "CANDIDATES", "ambiguous", "hooli, privat", "no_match"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	if r := e.run(t, "", "--db", db, "tenant", "review", "--reason", "nope"); r.code == 0 {
		t.Error("--reason nope: no error")
	}
	if l := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json", "--reason", "no_match")); len(l) != 1 {
		t.Errorf("--reason no_match = %d sessions", len(l))
	}
}

// TestTenantSetUnsetRecompute: a manual assignment takes a session off
// the review list and survives a recompute; unset gives it back to the
// rules.
func TestTenantSetUnsetRecompute(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	review := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json", "--reason", "ambiguous"))
	if len(review) != 1 {
		t.Fatalf("review = %+v", review)
	}
	id := review[0].ID
	set := decode[TenantChangeJSON](t, e.mustRun(t, "--db", db, "tenant", "set", id, "privat", "--json"))
	if set.SessionID != id || set.Tenant != "privat" || set.TenantSource != "manual" || set.Before.ReviewReason != "ambiguous" {
		t.Errorf("set = %+v", set)
	}
	rc := decode[TenantRecomputeJSON](t, e.mustRun(t, "--db", db, "tenant", "recompute", "--json"))
	if rc.Changed != 0 || rc.Manual != 1 || rc.Checked == 0 {
		t.Errorf("recompute = %+v", rc)
	}
	if l := decode[TenantListJSON](t, e.mustRun(t, "--db", db, "tenant", "list", "--json")); l.Review != 1 {
		t.Errorf("review after set = %d", l.Review)
	}
	un := decode[TenantChangeJSON](t, e.mustRun(t, "--db", db, "tenant", "unset", id, "--json"))
	if un.Tenant != "" || un.ReviewReason != "ambiguous" || un.Before.TenantSource != "manual" {
		t.Errorf("unset = %+v", un)
	}
	// A name the config does not know is allowed, with a warning; an
	// invalid one and an unknown session are errors.
	if r := e.run(t, "", "--db", db, "tenant", "set", id, "initech"); r.code != 0 || !strings.Contains(r.stderr, "not configured") {
		t.Errorf("unknown tenant = %+v", r)
	}
	if r := e.run(t, "", "--db", db, "tenant", "set", id, "ac me", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage {
		t.Errorf("invalid name = %+v", r)
	}
	if r := e.run(t, "", "--db", db, "tenant", "set", "nope-nope", "acme", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindNotFound {
		t.Errorf("unknown session = %+v", r)
	}
	if r := e.run(t, "", "--db", db, "tenant", "unset", id); r.code != 0 {
		t.Errorf("unset initech = %+v", r)
	}
}

// TestTenantRecomputeWithoutTenants: with the rules gone, a recompute
// takes back what they assigned (nothing is assigned without tenants);
// a manual assignment stays.
func TestTenantRecomputeWithoutTenants(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	review := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json", "--reason", "no_match"))
	e.mustRun(t, "--db", db, "tenant", "set", review[0].ID, "privat")
	plain, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	cut := strings.Replace(string(plain), demo.TenantsTOML, "", 1)
	if err := os.WriteFile(e.configPath, []byte(cut), 0o644); err != nil {
		t.Fatal(err)
	}
	rc := decode[TenantRecomputeJSON](t, e.mustRun(t, "--db", db, "tenant", "recompute", "--json"))
	l := decode[TenantListJSON](t, e.mustRun(t, "--db", db, "tenant", "list", "--json"))
	if rc.Configured || rc.Changed == 0 || l.Review != 0 || len(l.Tenants) != 1 || l.Tenants[0].Sessions != 1 || l.Unassigned != l.Sessions-1 {
		t.Errorf("recompute = %+v, list = %+v", rc, l)
	}
}

// TestShowTenant: show names the tenant of a session in its header and
// JSON.
func TestShowTenant(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	review := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json", "--reason", "ambiguous"))
	out := e.mustRun(t, "--db", db, "show", review[0].ID)
	if !strings.Contains(out, "tenant") || !strings.Contains(out, "review: ambiguous (hooli, privat)") {
		t.Errorf("show header lacks the review:\n%s", out)
	}
}

// TestSearchTimelineTenant: search and timeline take --tenant like
// --host, the memory search included (#589).
func TestSearchTimelineTenant(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	hits := decode[[]map[string]any](t, e.mustRun(t, "--db", db, "search", "--json", "--tenant", "globex", "--type", "session", "--limit", "200", "--since", "2026-01-01", "sensor"))
	if len(hits) == 0 {
		t.Fatal("no globex session hit")
	}
	for _, h := range hits {
		if p, _ := h["project"].(string); p != "wetterwarte" {
			t.Errorf("globex hit of project %q", p)
		}
	}
	mem := decode[[]map[string]any](t, e.mustRun(t, "--db", db, "search", "--json", "--tenant", "globex", "--type", "memory", "--raw", "sensor* OR kompass"))
	if len(mem) == 0 {
		t.Error("no globex memory hit")
	}
	for _, h := range mem {
		if p, _ := h["project"].(string); p != "wetterwarte" {
			t.Errorf("globex memory hit of project %q", p)
		}
	}
	tl := decode[[]map[string]any](t, e.mustRun(t, "--db", db, "timeline", "--json", "--tenant", "acme", "--since", "2026-10-01", "--until", "2026-10-02", "--fields", "project"))
	if len(tl) == 0 {
		t.Fatal("no acme event in the timeline")
	}
	for _, ev := range tl {
		if p, _ := ev["project"].(string); p != "kompass" {
			t.Errorf("acme timeline event of %q", p)
		}
	}
}

// TestMaintenancePruneTenantExits: maintenance --prune-tenant-exits REV
// backs up, deletes the exits up to REV and names the count and the new
// pruned revision; below an earlier prune it is an error.
func TestMaintenancePruneTenantExits(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	review := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json"))
	for _, s := range review {
		e.mustRun(t, "--db", db, "tenant", "set", s.ID, "privat")
	}
	ro, err := store.OpenReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ro.Revision(context.Background())
	_ = ro.Close()
	if err != nil {
		t.Fatal(err)
	}
	rev := strconv.FormatInt(r.Revision, 10)
	out := decode[PruneJSON](t, e.mustRun(t, "--db", db, "maintenance", "--prune-tenant-exits", rev, "--json"))
	if out.Deleted != int64(len(review)) || strconv.FormatInt(out.PrunedRev, 10) != rev || out.Backup == "" {
		t.Errorf("prune = %+v", out)
	}
	text := e.mustRun(t, "--db", db, "maintenance", "--prune-tenant-exits", rev)
	if !strings.Contains(text, "0 tenant exits deleted, pruned up to revision "+rev) {
		t.Errorf("text = %q", text)
	}
	if r := e.run(t, "", "--db", db, "maintenance", "--prune-tenant-exits", "1"); r.code == 0 {
		t.Error("prune below the last prune: no error")
	}
	if r := e.run(t, "", "--db", db, "maintenance", "--prune-tenant-exits", rev, "--dry-run"); r.code == 0 {
		t.Error("--prune-tenant-exits with --dry-run: no usage error")
	}
}

// TestTenantUnsetWithoutManual: unset on a session nobody assigned by hand
// says so in one line and changes nothing; the JSON keeps its shape.
func TestTenantUnsetWithoutManual(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	review := decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "tenant", "review", "--json"))
	if len(review) == 0 {
		t.Fatal("nothing on the review list")
	}
	id := review[0].ID
	r := e.run(t, "", "--db", db, "tenant", "unset", id)
	if r.code != 0 {
		t.Fatalf("unset = %+v", r)
	}
	want := id + ": no manual assignment, nothing to unset (review: "
	if !strings.HasPrefix(r.stdout, want) || strings.Contains(r.stdout+r.stderr, "was ") || strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("stdout = %q, stderr = %q; want one line starting %q", r.stdout, r.stderr, want)
	}
	un := decode[TenantChangeJSON](t, e.mustRun(t, "--db", db, "tenant", "unset", id, "--json"))
	if un.SessionID != id || un.Before.ReviewReason == "" || un.ReviewReason != un.Before.ReviewReason {
		t.Errorf("json = %+v", un)
	}
}

func TestStartCell(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	tests := []struct {
		name string
		t    time.Time
		want string
	}{
		{"set", time.Date(2026, 3, 4, 9, 5, 0, 0, time.UTC), "2026-03-04 09:05"},
		{"unknown", time.Time{}, "(no start)"},
	}
	for _, tt := range tests {
		if got := startCell(tt.t, loc); got != tt.want {
			t.Errorf("%s: startCell = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestMemoryTenant: every form of memory takes --tenant and names the
// tenant; on the real --json output of the demo archive the parts of the
// tenants and the files without one add up to all files.
func TestMemoryTenant(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	all := decode[[]MemoryFileJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--deleted"))
	parts, review := 0, 0
	for _, f := range all {
		if f.Tenant == "" {
			if f.ReviewReason == "" {
				t.Errorf("%s %s: neither tenant nor reason", f.Project, f.Path)
			}
			review++
		}
	}
	for tenant, project := range map[string]string{"acme": "kompass", "globex": "wetterwarte", "privat": "fahrtenbuch", "hooli": ""} {
		files := decode[[]MemoryFileJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--deleted", "--tenant", tenant))
		parts += len(files)
		if (len(files) == 0) != (project == "") {
			t.Errorf("%s: %d files", tenant, len(files))
		}
		for _, f := range files {
			if string(f.Tenant) != tenant || f.TenantSource == "" || f.Project != project {
				t.Errorf("--tenant %s: %+v", tenant, f)
			}
		}
	}
	if parts+review != len(all) || review == 0 {
		t.Errorf("tenants %d + review %d != %d files", parts, review, len(all))
	}
	for _, ev := range decode[[]MemoryEventJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--timeline", "--tenant", "globex")) {
		if ev.Tenant != "globex" {
			t.Errorf("timeline: %+v", ev)
		}
	}
	for _, h := range decode[[]MemoryHitJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--raw", "--grep", "sensor* OR kompass", "--tenant", "globex")) {
		if h.Tenant != "globex" {
			t.Errorf("grep: %+v", h)
		}
	}
	// The history needs no --project when the tenant leaves one project.
	hist := decode[[]MemoryVersionJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--history", "MEMORY.md", "--tenant", "globex"))
	if len(hist) == 0 || hist[0].Tenant != "globex" {
		t.Errorf("history = %+v", hist)
	}
	// Another tenant's project is not found out through --project.
	if files := decode[[]MemoryFileJSON](t, e.mustRun(t, "--db", db, "memory", "--json", "--project", "wetterwarte", "--tenant", "acme")); len(files) != 0 {
		t.Errorf("wetterwarte as acme = %+v", files)
	}
	out := e.mustRun(t, "--db", db, "memory")
	for _, want := range []string{"TENANT", "globex", "(review)"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	if r := e.run(t, "", "--db", db, "memory", "--json", "--tenant", "ac me"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage {
		t.Errorf("invalid name = %+v", r)
	}
}

// TestTenantRecomputeMemory: recompute assigns the memory projects too,
// the way an archive from before v18 gets its tenants without an ingest.
func TestTenantRecomputeMemory(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AssignMemoryTenants(context.Background(), func(store.TenantInput) store.TenantAssignment { return store.TenantAssignment{} })
	if cerr := st.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	if strings.Contains(e.mustRun(t, "--db", db, "memory"), "TENANT") {
		t.Error("TENANT column without an assigned project")
	}
	rc := decode[TenantRecomputeJSON](t, e.mustRun(t, "--db", db, "tenant", "recompute", "--json"))
	if rc.Changed != 0 || rc.MemoryChecked == 0 || rc.MemoryChanged != rc.MemoryChecked {
		t.Errorf("recompute = %+v", rc)
	}
	if out := e.mustRun(t, "--db", db, "tenant", "recompute"); !strings.Contains(out, "memory projects checked, 0 changed") {
		t.Errorf("recompute again = %q", out)
	}
}
