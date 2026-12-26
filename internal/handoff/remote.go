package handoff

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// SameRemote says that the repository of the project is also counted as
// other projects, so their history is not in the overview.
type SameRemote struct {
	Remote string
	// Others are these projects with their top-level sessions of the
	// tenant of the overview.
	Others []Count
	// Rule and Extends are those of project.Split.
	Rule, Extends string
}

// sameRemote is what Collect knows about other projects with the remote URL
// of the project name, nil without any. A project of another tenant only is
// neither named nor part of the rule.
func sameRemote(ctx context.Context, st *store.Store, cat *project.Catalog, name, tenant string, redact func(string) string) (*SameRemote, error) {
	for _, split := range cat.Splits() {
		if !slices.ContainsFunc(split.Projects, func(p project.SplitProject) bool { return p.Name == name }) {
			continue
		}
		sessions := map[string]int{} // of the tenant, by other project
		for _, p := range split.Projects {
			if p.Name == name {
				continue
			}
			all, err := st.Sessions(ctx, store.SessionFilter{Projects: p.Keys, HideEmpty: true})
			if err != nil {
				return nil, err
			}
			// With a choice tenants never fails; it only marks who owns what.
			owner, _, err := tenants(all, cmp.Or(tenant, "-"))
			if err != nil {
				return nil, err
			}
			for _, s := range all {
				if s.ParentID == "" && owner[s.ID] == tenant {
					sessions[p.Name]++
				}
			}
		}
		// The split again, of the projects the overview may name.
		for _, own := range cat.SplitsOf(func(n string) bool { return n == name || sessions[n] > 0 }) {
			if own.Remote != split.Remote {
				continue
			}
			out := &SameRemote{Remote: redact(own.Remote), Rule: redact(own.Rule), Extends: redact(own.Extends)}
			for _, p := range own.Projects {
				if p.Name != name {
					out.Others = append(out.Others, Count{redact(p.Name), sessions[p.Name]})
				}
			}
			return out, nil
		}
	}
	return nil, nil
}

// text is the part of the head of the document about the other projects.
func (s *SameRemote) text() string {
	others := make([]string, len(s.Others))
	for i, c := range s.Others {
		noun := "sessions"
		if c.Count == 1 {
			noun = "session"
		}
		others[i] = c.Name + " (" + strconv.Itoa(c.Count) + " " + noun + ")"
	}
	how := "add it"
	if s.Extends != "" {
		how = "it replaces the block of \"" + s.Extends + "\""
	}
	return "- Same remote, not part of this overview: " + strings.Join(others, ", ") + "\n\n" +
		"This rule in the configuration of total-recall joins them (" + how + "). That is for the person to do, not for you:\n\n" +
		"```toml\n" + s.Rule + "```\n"
}
