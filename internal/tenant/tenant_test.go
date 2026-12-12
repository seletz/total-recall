package tenant

import (
	"slices"
	"testing"
)

func rules(t *testing.T) Resolver {
	t.Helper()
	var rs []Rule
	for _, r := range []struct {
		name  string
		match []string
	}{
		{"acme", []string{"~/src/acme/*", "*github.com/acme/*"}},
		{"globex", []string{"~/src/globex/*", "fahrtenbuch"}},
		// A second rule of the same tenant: not ambiguous with the first.
		{"acme", []string{"~/src/shared/*"}},
		{"hooli", []string{"~/src/shared/hooli-*"}},
	} {
		rule, err := NewRule(r.name, r.match)
		if err != nil {
			t.Fatal(err)
		}
		rs = append(rs, rule)
	}
	return NewResolver(rs, "/home/mara")
}

func TestResolve(t *testing.T) {
	t.Parallel()
	r := rules(t)
	for _, c := range []struct {
		name string
		f    Facts
		want Result
	}{
		{"rule by path", Facts{Key: "/home/mara/src/acme/portal"}, Result{Tenant: "acme", Source: SourceRule}},
		{"rule by remote", Facts{Key: "/home/mara/work/x", Remote: "git@github.com/acme/x.git"}, Result{Tenant: "acme", Source: SourceRule}},
		{"rule by project name", Facts{Key: "/home/mara/src/fb", Project: "fahrtenbuch"}, Result{Tenant: "globex", Source: SourceRule}},
		{"rule wins over account", Facts{Key: "/home/mara/src/globex/a", Account: "privat"}, Result{Tenant: "globex", Source: SourceRule}},
		{"two rules, one tenant", Facts{Key: "/home/mara/src/shared/lib"}, Result{Tenant: "acme", Source: SourceRule}},
		{"account alone", Facts{Key: "/home/mara/src/kompass", Account: "privat"}, Result{Tenant: "privat", Source: SourceAccount}},
		{"ambiguous rules", Facts{Key: "/home/mara/src/shared/hooli-api", Account: "privat"},
			Result{Reason: ReasonAmbiguous, Candidates: []string{"acme", "hooli"}}},
		{"nothing matches", Facts{Key: "/home/mara/src/kompass"}, Result{Reason: ReasonNoMatch}},
		{"no key, account", Facts{Account: "privat"}, Result{Tenant: "privat", Source: SourceAccount}},
		{"no key, nothing", Facts{}, Result{Reason: ReasonNoMatch}},
	} {
		got := r.Resolve(c.f)
		if got.Tenant != c.want.Tenant || got.Source != c.want.Source || got.Reason != c.want.Reason || !slices.Equal(got.Candidates, c.want.Candidates) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestResolveDeterministic: the same facts give the same result, whatever
// the order of the rules (candidates sorted).
func TestResolveDeterministic(t *testing.T) {
	t.Parallel()
	a, _ := NewRule("hooli", []string{"/w/*"})
	b, _ := NewRule("acme", []string{"/w/*"})
	for _, rs := range [][]Rule{{a, b}, {b, a}} {
		got := NewResolver(rs, "/h").Resolve(Facts{Key: "/w/x"})
		if !slices.Equal(got.Candidates, []string{"acme", "hooli"}) {
			t.Errorf("candidates = %v", got.Candidates)
		}
	}
}

func TestNewRule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		match []string
		ok    bool
	}{
		{"acme", []string{"/w/*"}, true},
		{"", []string{"/w/*"}, false},
		{" ", []string{"/w/*"}, false},
		{"acme", nil, false},
		{"acme", []string{""}, false},
		{"ac me", []string{"/w/*"}, false},
	} {
		if _, err := NewRule(c.name, c.match); (err == nil) != c.ok {
			t.Errorf("NewRule(%q, %q) = %v, want ok %v", c.name, c.match, err, c.ok)
		}
	}
	for _, n := range []string{"acme", "globex", "hooli", "privat", "kunde-1", "a.b_c"} {
		if err := ValidName(n); err != nil {
			t.Errorf("ValidName(%q) = %v", n, err)
		}
	}
	for _, n := range []string{"", "a b", "a/b", "a?b", "ä"} {
		if err := ValidName(n); err == nil {
			t.Errorf("ValidName(%q) = nil", n)
		}
	}
}
