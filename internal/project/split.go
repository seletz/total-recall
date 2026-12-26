package project

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Split is one repository, told by its remote URL, whose sessions are
// counted as several projects, for example two clones in different places.
// Nothing is merged by itself; Rule is what the person can configure.
type Split struct {
	Remote   string
	Projects []SplitProject // by name
	// Rule is the [[project]] block of the configuration that makes them
	// one. It replaces the block of the project Extends, else ("") it is
	// added.
	Rule, Extends string
}

// SplitProject is one of them with its raw keys.
type SplitProject struct {
	Name string
	Keys []string
}

// Splits lists the repositories counted as several projects, by remote
// URL. Only URLs count, a relative path as remote says nothing. Projects
// that are all configured are kept apart on purpose and are left out.
func (c *Catalog) Splits() []Split {
	return c.SplitsOf(func(string) bool { return true })
}

// SplitsOf is Splits of the projects keep accepts: the others are not in
// the result, and the rule takes nothing from their definitions.
func (c *Catalog) SplitsOf(keep func(name string) bool) []Split {
	byRemote := map[string]map[string][]string{}
	for _, k := range c.keys {
		if !strings.Contains(k.ref.Remote, "://") || !keep(k.name) {
			continue
		}
		if byRemote[k.ref.Remote] == nil {
			byRemote[k.ref.Remote] = map[string][]string{}
		}
		byRemote[k.ref.Remote][k.name] = append(byRemote[k.ref.Remote][k.name], k.ref.Key)
	}
	var out []Split
	for _, remote := range slices.Sorted(maps.Keys(byRemote)) {
		names := byRemote[remote]
		if len(names) < 2 {
			continue
		}
		s := Split{Remote: remote}
		var configured []Definition
		for _, name := range slices.Sorted(maps.Keys(names)) {
			slices.Sort(names[name])
			s.Projects = append(s.Projects, SplitProject{Name: name, Keys: names[name]})
			if d, ok := c.res.Definition(name); ok {
				configured = append(configured, d)
			}
		}
		if len(configured) == len(names) {
			continue
		}
		d := Definition{Name: c.newName(remote), Match: []string{remote}}
		if len(configured) > 0 {
			d = configured[0]
			d.Match = append(slices.Clone(d.Match), remote)
			s.Extends = d.Name
		}
		s.Rule = block(d)
		out = append(out, s)
	}
	return out
}

// newName is a name for a new definition of remote that no definition has:
// the repository, else owner and repository.
func (c *Catalog) newName(remote string) string {
	_, path, _ := strings.Cut(remote, "://")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := len(parts) - 1; i > 0; i-- {
		if name := strings.Join(parts[i:], "/"); !c.defined(name) {
			return name
		}
	}
	return cmp.Or(path, remote)
}

func (c *Catalog) defined(name string) bool {
	_, ok := c.res.Definition(name)
	return ok
}

// block writes d as TOML.
func block(d Definition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[[project]]\nname = %s\n", strconv.Quote(d.Name))
	if d.Description != "" {
		fmt.Fprintf(&b, "description = %s\n", strconv.Quote(d.Description))
	}
	if d.Color != "" {
		fmt.Fprintf(&b, "color = %s\n", strconv.Quote(d.Color))
	}
	match := make([]string, len(d.Match))
	for i, m := range d.Match {
		match[i] = strconv.Quote(m)
	}
	fmt.Fprintf(&b, "match = [%s]\n", strings.Join(match, ", "))
	return b.String()
}
