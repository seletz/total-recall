package config

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/tenant"
)

// TestTenants: [[tenant]] rules and the tenant of an [[account]] come out
// of the config as the resolvers of package tenant and account.
func TestTenants(t *testing.T) {
	p := writeFile(t, t.TempDir(), "c.toml", `
[[account]]
id = "acc-1"
name = "mara"
tenant = "privat"
[[account]]
organization = "org-acme"
tenant = "acme"
[[tenant]]
name = "acme"
match = ["~/src/acme/*", "*github.com/acme/*"]
[[tenant]]
name = "globex"
match = "~/src/globex/*"
`)
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tenants) != 2 || c.Tenants[1].Name != "globex" || len(c.Tenants[1].Match) != 1 {
		t.Fatalf("Tenants = %+v", c.Tenants)
	}
	accounts, _, err := c.AccountResolver()
	if err != nil {
		t.Fatal(err)
	}
	if got := accounts.Resolve("acc-1", "").Tenant; got != "privat" {
		t.Errorf("tenant of acc-1 = %q", got)
	}
	if got := accounts.Resolve("acc-7", "org-acme").Tenant; got != "acme" {
		t.Errorf("tenant of org-acme = %q", got)
	}
	r, err := c.TenantResolver()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Resolve(tenant.Facts{Key: "/home/u/src/globex/lager"}); got.Tenant != "globex" || got.Source != tenant.SourceRule {
		t.Errorf("globex = %+v", got)
	}
	entries := map[string]string{}
	for _, e := range c.Entries() {
		entries[e.Key] = e.Value
	}
	if got := entries["tenant"]; got != `[acme = ["~/src/acme/*", "*github.com/acme/*"], globex = ["~/src/globex/*"]]` {
		t.Errorf("tenant = %s", got)
	}
	if got := entries["account"]; !strings.Contains(got, `mara -> privat = "acc-1"`) || !strings.Contains(got, `- -> acme = "/org-acme"`) {
		t.Errorf("account = %s", got)
	}
	if ps := c.Problems(); len(ps) != 0 {
		t.Errorf("Problems = %v", ps)
	}
}

func TestTenantErrors(t *testing.T) {
	// wantErr: the file's line ("c.toml:N:") and the entry.
	for _, c := range []struct {
		name, content, wantErr string
	}{
		{"without name", "[[tenant]]\nmatch = [\"*\"]\n", "c.toml:1: tenant[0]"},
		{"without patterns", "[[tenant]]\nname = \"acme\"\n", "c.toml:1: tenant[0]"},
		{"empty pattern", "[[tenant]]\nname = \"acme\"\nmatch = [\"\"]\n", "c.toml:3: tenant[0]"},
		{"bad name", "[[tenant]]\nname = \"acme corp\"\nmatch = \"*\"\n", "c.toml:2: tenant[0]"},
		{"umlaut", "[[tenant]]\nname = \"bäcker\"\nmatch = \"*\"\n", "c.toml:2: tenant[0]"},
		{"second entry", "[[tenant]]\nname = \"acme\"\nmatch = \"a\"\n[[tenant]]\nname = \"globex\"\n", "c.toml:4: tenant[1]"},
		{"bad account tenant", "[[account]]\nid = \"a\"\ntenant = \"a/b\"\n", "c.toml:3: account[0]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := writeFile(t, t.TempDir(), "c.toml", c.content)
			cfg, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
			if err != nil {
				t.Fatalf("Load must not fail on a bad tenant: %v", err)
			}
			if _, err := cfg.TenantResolver(); err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("TenantResolver error = %v, want containing %q", err, c.wantErr)
			}
			if ps := cfg.Problems(); len(ps) != 1 || !strings.Contains(ps[0].Error(), c.wantErr) {
				t.Errorf("Problems = %v, want one containing %q", ps, c.wantErr)
			}
		})
	}
	// Names are compared exactly: Acme and acme are two tenants.
	p := writeFile(t, t.TempDir(), "c.toml", "[[tenant]]\nname = \"Acme\"\nmatch = \"/w/*\"\n[[tenant]]\nname = \"acme\"\nmatch = \"/w/x\"\n")
	cfg, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatal(err)
	}
	r, err := cfg.TenantResolver()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Resolve(tenant.Facts{Key: "/w/x"}); got.Reason != tenant.ReasonAmbiguous || len(got.Candidates) != 2 {
		t.Errorf("Acme and acme = %+v, want ambiguous", got)
	}
	// An account with only a tenant is complete.
	p = writeFile(t, t.TempDir(), "c.toml", "[[account]]\nid = \"a\"\ntenant = \"acme\"\n")
	if _, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p}); err != nil {
		t.Errorf("account with a tenant only: %v", err)
	}
}

func TestHasTenants(t *testing.T) {
	for _, c := range []struct {
		body string
		want bool
	}{
		{"", false},
		{"[[account]]\nid = \"a\"\nname = \"mara\"\n", false},
		{"[[account]]\nid = \"a\"\ntenant = \"privat\"\n", true},
		{"[[tenant]]\nname = \"acme\"\nmatch = \"/w/*\"\n", true},
		// A bad rule is still a configured tenant: the reader must not
		// think there are none (doctor reports the rule).
		{"[[tenant]]\nname = \"ac me\"\nmatch = \"/w/*\"\n", true},
	} {
		p := writeFile(t, t.TempDir(), "c.toml", c.body)
		cfg, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.HasTenants(); got != c.want {
			t.Errorf("HasTenants(%q) = %v, want %v", c.body, got, c.want)
		}
	}
}
