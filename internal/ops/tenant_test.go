package ops

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/store"
)

func tenantConfig(t *testing.T, body string) *config.Config {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.Options{ConfigFile: p, Home: "/home/mara", Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestTenantAssigner(t *testing.T) {
	cfg := tenantConfig(t, `
[[account]]
id = "acc-1"
tenant = "privat"
[[project]]
name = "lager"
match = ["~/src/lagerhaus*"]
[[tenant]]
name = "acme"
match = ["~/src/acme/*"]
[[tenant]]
name = "globex"
match = ["lager", "~/src/shared/*"]
[[tenant]]
name = "hooli"
match = ["~/src/shared/*"]
`)
	assign, err := TenantAssigner(cfg)
	if err != nil || assign == nil {
		t.Fatalf("TenantAssigner = %v", err)
	}
	for _, c := range []struct {
		name string
		in   store.TenantInput
		want store.TenantAssignment
	}{
		{"rule on the git root", store.TenantInput{GitRoot: "/home/mara/src/acme/portal", Cwd: "/home/mara/src/acme/portal/web"},
			store.TenantAssignment{Tenant: "acme", Source: "rule"}},
		{"rule on the cwd without git", store.TenantInput{Cwd: "/home/mara/src/acme/notes"}, store.TenantAssignment{Tenant: "acme", Source: "rule"}},
		{"rule on the configured project name", store.TenantInput{GitRoot: "/home/mara/src/lagerhaus-2"},
			store.TenantAssignment{Tenant: "globex", Source: "rule"}},
		{"account", store.TenantInput{Cwd: "/home/mara/src/kompass", AccountID: "acc-1"}, store.TenantAssignment{Tenant: "privat", Source: "account"}},
		{"ambiguous", store.TenantInput{Cwd: "/home/mara/src/shared/x", AccountID: "acc-1"},
			store.TenantAssignment{Reason: "ambiguous", Candidates: []string{"globex", "hooli"}}},
		{"no match", store.TenantInput{Cwd: "/home/mara/src/kompass"}, store.TenantAssignment{Reason: "no_match"}},
	} {
		got := assign(c.in)
		if got.Tenant != c.want.Tenant || got.Source != c.want.Source || got.Reason != c.want.Reason || !slices.Equal(got.Candidates, c.want.Candidates) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestTenantAssignerOff: without [[tenant]] and without a tenant in
// [[account]] nobody uses tenants; nothing is assigned. A bad rule is the
// config's error.
func TestTenantAssignerOff(t *testing.T) {
	if assign, err := TenantAssigner(tenantConfig(t, "[[account]]\nid = \"a\"\nname = \"mara\"\n")); assign != nil || err != nil {
		t.Errorf("without tenants = %v, %v", assign != nil, err)
	}
	if _, err := TenantAssigner(tenantConfig(t, "[[tenant]]\nname = \"ac me\"\nmatch = \"*\"\n")); err == nil {
		t.Error("bad rule: no error")
	}
}

// temp_dirs never changes an assignment: rules match paths and remote
// URLs as before, and a temp directory never had a configured project
// that temp_dirs could take away.
func TestTenantAssignerTempDirs(t *testing.T) {
	const rules = `
[[project]]
name = "lager"
match = ["/tmp/lager*"]
[[tenant]]
name = "acme"
match = ["/tmp/acme/*", "lager", "https://git.invalid/globex/*"]
`
	inputs := []store.TenantInput{
		{Cwd: "/tmp/acme/x"},
		{Cwd: "/tmp/lagerhaus"},
		{GitRoot: "/tmp/clone", GitRemoteURL: "https://git.invalid/globex/kompass"},
		{Cwd: "/tmp/other"},
		{},
	}
	assign := func(body string) []string {
		f, err := TenantAssigner(tenantConfig(t, body))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, in := range inputs {
			a := f(in)
			out = append(out, a.Tenant+"|"+a.Source+"|"+a.Reason)
		}
		return out
	}
	on, off := assign(rules), assign("temp_dirs = []\n"+rules)
	if !slices.Equal(on, off) {
		t.Errorf("with temp_dirs %q, without %q", on, off)
	}
	if on[0] == "||" || on[1] == "||" || on[2] == "||" {
		t.Errorf("rules do not match: %q", on)
	}
}

// Memory without a session has no working directory; its place comes from
// the harness key, found on the file system, and only when exactly one
// directory fits (#632).
func TestTenantAssignerMemoryKey(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"acme/kompass/wetterwarte", "acme/a-b", "acme/a/b", "acme-lab/fahrtenbuch"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	assign, err := TenantAssigner(tenantConfig(t, "[[tenant]]\nname = \"acme\"\nmatch = [\""+base+"/acme/*\"]\n"))
	if err != nil || assign == nil {
		t.Fatalf("TenantAssigner = %v", err)
	}
	key := func(rel string) string { return claude.ProjectKey(filepath.Join(base, rel)) }
	for _, c := range []struct {
		name, key, tenant string
	}{
		{"two levels below the pattern", key("acme/kompass/wetterwarte"), "acme"},
		{"two directories fit the key", key("acme/a-b"), ""},
		{"a sibling is not below the pattern", key("acme-lab/fahrtenbuch"), ""},
		{"no such directory", key("acme/gone"), ""},
		{"not a path", "3f2a/agent", ""},
	} {
		if got := assign(store.TenantInput{MemoryKey: c.key}); got.Tenant != c.tenant {
			t.Errorf("%s: %+v, want tenant %q", c.name, got, c.tenant)
		}
	}
}
