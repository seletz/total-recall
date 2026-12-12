// Package tenant assigns sessions to tenants (Mandanten). A session gets
// its tenant from a rule ([[tenant]]: name and glob patterns, matched like
// [[project]]) or, without a matching rule, from the account it ran on
// ([[account]] tenant). A manual assignment wins over both; the store keeps
// it, this package never sees it. When rules of different tenants match,
// or neither a rule nor the account names one, the session has no tenant
// and goes on the review list with a reason. There is no default tenant.
//
// The package is pure: the caller collects the facts of a session.
package tenant

import (
	"fmt"
	"slices"

	"github.com/seletz/total-recall/internal/project"
)

// Source says where the tenant of a session comes from.
type Source string

// The sources, in rising precedence.
const (
	SourceAccount Source = "account"
	SourceRule    Source = "rule"
	SourceManual  Source = "manual"
)

// Reason says why a session without a tenant is on the review list.
type Reason string

// The reasons.
const (
	// ReasonAmbiguous: rules of different tenants match.
	ReasonAmbiguous Reason = "ambiguous"
	// ReasonNoMatch: no rule matches and the account names no tenant.
	ReasonNoMatch Reason = "no_match"
)

// ValidName checks a tenant name: letters, digits, '.', '_' and '-' (ASCII),
// so that it can stand in a URL query, a file name and a config key
// unquoted.
func ValidName(name string) error {
	if name == "" {
		return fmt.Errorf("tenant without a name")
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return fmt.Errorf("tenant %q: only letters, digits, '.', '_' and '-'", name)
		}
	}
	return nil
}

// Rule is one compiled [[tenant]] rule.
type Rule struct {
	Name     string
	Match    []string
	patterns project.Patterns
}

// NewRule validates and compiles a rule: a valid name (ValidName) and at
// least one non-empty pattern.
func NewRule(name string, match []string) (Rule, error) {
	if err := ValidName(name); err != nil {
		return Rule{}, err
	}
	p, err := project.CompilePatterns(match)
	if err != nil {
		return Rule{}, fmt.Errorf("tenant %q: %w", name, err)
	}
	return Rule{Name: name, Match: match, patterns: p}, nil
}

// Resolver assigns tenants by the rules, with home as "~" in the patterns.
// The zero value has no rules.
type Resolver struct {
	rules []Rule
	home  string
}

// NewResolver builds a resolver from the rules in config order.
func NewResolver(rules []Rule, home string) Resolver {
	return Resolver{rules: rules, home: home}
}

// Rules returns the rules in config order.
func (r Resolver) Rules() []Rule { return r.rules }

// Facts are what a session is resolved by.
type Facts struct {
	// Key is the git root, else the working directory; "" while unknown.
	Key string
	// Dir says Key is a working directory, not a git root.
	Dir bool
	// Remote is the git remote URL; "" without one.
	Remote string
	// Project is the project name the session counts under (after the
	// [[project]] definitions); "" while unknown.
	Project string
	// Account is the tenant the account names ([[account]] tenant); ""
	// without one.
	Account string
}

// Result is the tenant of a session, or why it has none.
type Result struct {
	// Tenant is the tenant; "" when the session is on the review list.
	Tenant string
	// Source is where Tenant comes from; "" without a tenant.
	Source Source
	// Reason is why there is no tenant; "" with one.
	Reason Reason
	// Candidates are the tenants of the matching rules when they are
	// ambiguous, sorted; nil otherwise.
	Candidates []string
}

// Resolve assigns the tenant: the one of the matching rules (patterns
// against the key as a path and with "~", the derived name, the remote
// URL and the project name), else the account's. Rules of different
// tenants make it ambiguous, also when the account names one.
func (r Resolver) Resolve(f Facts) Result {
	targets := project.Targets(f.Key, f.Dir, f.Remote, r.home)
	if f.Project != "" {
		targets = append(targets, f.Project)
	}
	var names []string
	if len(targets) > 0 {
		for _, rule := range r.rules {
			if rule.patterns.Matches(targets...) && !slices.Contains(names, rule.Name) {
				names = append(names, rule.Name)
			}
		}
	}
	switch {
	case len(names) == 1:
		return Result{Tenant: names[0], Source: SourceRule}
	case len(names) > 1:
		slices.Sort(names)
		return Result{Reason: ReasonAmbiguous, Candidates: names}
	case f.Account != "":
		return Result{Tenant: f.Account, Source: SourceAccount}
	}
	return Result{Reason: ReasonNoMatch}
}
