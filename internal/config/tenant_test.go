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
	for _, c := range []struct {
		name, content, wantErr string
	}{
		{"without name", "[[tenant]]\nmatch = [\"*\"]\n", "tenant[0]"},
		{"without patterns", "[[tenant]]\nname = \"acme\"\n", "tenant[0]"},
		{"empty pattern", "[[tenant]]\nname = \"acme\"\nmatch = [\"\"]\n", "tenant[0]"},
		{"bad name", "[[tenant]]\nname = \"acme corp\"\nmatch = \"*\"\n", "tenant[0]"},
		{"second entry", "[[tenant]]\nname = \"acme\"\nmatch = \"a\"\n[[tenant]]\nname = \"globex\"\n", "tenant[1]"},
		{"bad account tenant", "[[account]]\nid = \"a\"\ntenant = \"a/b\"\n", "account[0]"},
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
	// An account with only a tenant is complete.
	p := writeFile(t, t.TempDir(), "c.toml", "[[account]]\nid = \"a\"\ntenant = \"acme\"\n")
	if _, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p}); err != nil {
		t.Errorf("account with a tenant only: %v", err)
	}
}
