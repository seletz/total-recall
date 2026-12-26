package cli

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

func TestHandoffDemoMarkdown(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	_, db := fixturedb.Demo(t)
	for _, p := range []string{"wetterwarte", "kompass", "fahrtenbuch"} {
		out := e.mustRun(t, "handoff", p, "--db", db)
		if len(out) > 16384 {
			t.Errorf("%s: %d bytes", p, len(out))
		}
		for _, want := range []string{"# Handoff: " + p + "\n", "do not commit", "## Latest sessions (10 of ", "## Files changed most", "## Commands run most", "## Read on"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: %q is missing", p, want)
			}
		}
	}
	out := e.mustRun(t, "handoff", "wetterwarte", "--db", db, "--sessions", "5", "--max-bytes", "2500")
	if len(out) > 2500 || !strings.Contains(out, "left out") || !strings.Contains(out, "(5 of ") {
		t.Errorf("%d bytes:\n%s", len(out), out)
	}
	if !strings.Contains(e.mustRun(t, "handoff", "wetterwarte", "--db", db), "Soll ich ihn genauso umstellen?") {
		t.Error("the open question of the demo is missing")
	}
}

// The numbers of --json add up, and agree with the other commands.
func TestHandoffDemoJSONSums(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	_, db := fixturedb.Demo(t)
	for _, p := range []string{"wetterwarte", "kompass", "fahrtenbuch"} {
		h := decode[HandoffJSON](t, e.mustRun(t, "handoff", p, "--db", db, "--json", "--sessions", "25"))
		n := 0
		for _, x := range h.Harnesses {
			n += x.Sessions
		}
		if n != h.Sessions || h.Window.Sessions != 25 || len(h.LatestSessions) != 25 {
			t.Errorf("%s: harnesses %d, sessions %d, window %+v, listed %d", p, n, h.Sessions, h.Window, len(h.LatestSessions))
		}
		if list := decode[[]SessionJSON](t, e.mustRun(t, "sessions", "--db", db, "--json", "--limit", "0", "--project", p)); len(list) != h.Sessions {
			t.Errorf("%s: %d sessions, `sessions` has %d", p, h.Sessions, len(list))
		}
		files := decode[[]MemoryFileJSON](t, e.mustRun(t, "memory", "--db", db, "--json", "--project", p))
		if m := h.Memory; m.Files != len(files) || m.Files != len(m.Notes)+m.UserFiles+m.IndexOnly+m.Duplicates+m.Older || m.LeftOut != "" {
			t.Errorf("%s: memory %d = %d + %d + %d + %d + %d (%q), `memory` has %d", p, m.Files, len(m.Notes), m.UserFiles, m.IndexOnly, m.Duplicates, m.Older, m.LeftOut, len(files))
		}
	}
	// Every documented key is there, lists are never null.
	out := e.mustRun(t, "handoff", "fahrtenbuch", "--db", db, "--format", "jsonl")
	if strings.Count(out, "\n") != 1 {
		t.Errorf("jsonl has %d lines", strings.Count(out, "\n"))
	}
	for _, bad := range []string{`"open":null`, `"refs":null`, `"branches":null`, `"notes":null`} {
		if strings.Contains(out, bad) {
			t.Errorf("%s in the output", bad)
		}
	}
}

func TestHandoffErrors(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	_, db := fixturedb.Demo(t)
	for _, tt := range []struct {
		name string
		args []string
		kind string
		want string
	}{
		{"part of several names", []string{"te"}, ErrKindAmbiguous, "wetterwarte"},
		{"unknown", []string{"nichts"}, ErrKindNotFound, "nichts"},
		{"no project here", nil, ErrKindNotFound, "name one"},
		{"unknown tenant", []string{"kompass", "--tenant", "nobody"}, ErrKindNotFound, "nobody"},
		{"too small", []string{"kompass", "--max-bytes", "100", "--format", "table"}, ErrKindUsage, "at least"},
		{"no sessions", []string{"kompass", "--sessions", "0"}, ErrKindUsage, "--sessions"},
		{"limit with JSON", []string{"kompass", "--max-bytes", "9000"}, ErrKindUsage, "--max-bytes"},
		{"two projects", []string{"kompass", "wetterwarte"}, ErrKindUsage, ""},
	} {
		args := append([]string{"handoff", "--db", db}, tt.args...)
		if tt.name != "too small" {
			args = append(args, "--json")
		}
		r := e.run(t, "", args...)
		if r.code != 1 || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("%s: %+v", tt.name, r)
			continue
		}
		if tt.name != "too small" {
			if k := decode[ErrorJSON](t, r.stdout).Error.Kind; k != tt.kind {
				t.Errorf("%s: kind = %s, want %s", tt.name, k, tt.kind)
			}
		} else if r.stdout != "" {
			t.Errorf("%s: stdout = %q", tt.name, r.stdout)
		}
	}
}

// Two tenants in one project: --tenant is required, memory stays out.
func TestHandoffTenants(t *testing.T) {
	t.Parallel()
	e := memoryEnv(t)
	st, err := store.Open(e.db)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)
	second := model.Session{ID: "crush:second", Harness: "crush", NativeID: "second", Name: "Foreign", Cwd: "/w/alpha", StartedAt: at, EndedAt: at}
	if err := st.WriteBatch(t.Context(), store.SourceState{Path: "/x/second", Harness: "crush"}, []model.Session{second}, nil); err != nil {
		t.Fatal(err)
	}
	list, err := st.Sessions(t.Context(), store.SessionFilter{Projects: []string{"/w/alpha"}, HideEmpty: true})
	if err != nil {
		t.Fatal(err)
	}
	own := 0
	for _, s := range list {
		name := "globex"
		if s.ID != second.ID {
			name = "acme"
			if s.ParentID == "" {
				own++
			}
		}
		if err := st.SetTenant(t.Context(), s.ID, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	r := e.run(t, "", "handoff", "/w/alpha", "--json")
	if r.code != 1 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage || !strings.Contains(r.stderr, "acme, globex") || !strings.Contains(r.stderr, "--tenant") {
		t.Errorf("without --tenant: %+v", r)
	}
	h := decode[HandoffJSON](t, e.mustRun(t, "handoff", "/w/alpha", "--json", "--tenant", "acme"))
	if h.Tenant != "acme" || h.Sessions != own || own == 0 || h.Memory.LeftOut != "tenants" || len(h.Memory.Notes) != 0 {
		t.Errorf("acme: %+v", h)
	}
	if out := e.mustRun(t, "handoff", "/w/alpha", "--tenant", "acme"); strings.Contains(out, "lighthouse") || strings.Contains(out, "Foreign") || !strings.Contains(out, "sessions of several tenants") {
		t.Errorf("acme:\n%s", out)
	}
}

// Before schema v18 the memory has no tenant: --tenant cannot tell which
// is the tenant's.
func TestHandoffTenantOldSchema(t *testing.T) {
	t.Parallel()
	e := memoryEnv(t)
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE schema_version SET version = ?", store.MemoryTenantVersion-1)
	if cerr := db.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	r := e.run(t, "", "handoff", "/w/alpha", "--json", "--tenant", "acme")
	if r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindDB || !strings.Contains(r.stderr, "migrate") {
		t.Errorf("--tenant: %+v", r)
	}
	e.mustRun(t, "handoff", "/w/alpha", "--json")
}

// The rules of the configuration mask what was archived before they
// existed.
func TestHandoffRedactsAgain(t *testing.T) {
	t.Parallel()
	e := memoryEnv(t)
	if out := e.mustRun(t, "handoff", "/w/alpha"); !strings.Contains(out, "lighthouse rotates") {
		t.Fatalf("the note is missing:\n%s", out)
	}
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[redact]\nextra_patterns = [\"lighthouse rotates\"]\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"handoff", "/w/alpha"}, {"handoff", "/w/alpha", "--json"}} {
		if out := e.mustRun(t, args...); strings.Contains(out, "lighthouse rotates") || !strings.Contains(out, "«redacted:") {
			t.Errorf("%v is not redacted:\n%s", args, out)
		}
	}
}

// Without PROJECT it is the one of the working directory; inside a
// repository from every subdirectory.
func TestHandoffWorkingDirectory(t *testing.T) {
	t.Parallel()
	e := memoryEnv(t)
	e.cwd = "/w/alpha"
	if out := e.mustRun(t, "handoff"); !strings.HasPrefix(out, "# Handoff: /w/alpha\n") {
		t.Errorf("out = %.80q", out)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	// The repository of the test is in a temp directory.
	cfg, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.configPath, append([]byte("temp_dirs = []\n"), cfg...), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(e.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSessionGit(t.Context(), "/w/alpha", repo, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	e.cwd = sub
	if out := e.mustRun(t, "handoff"); !strings.Contains(out, "- Directory: "+repo+"\n") {
		t.Errorf("out = %.80q", out)
	}
}
