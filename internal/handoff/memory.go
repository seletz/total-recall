package handoff

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// indexFile is the memory file that lists the others.
const indexFile = "MEMORY.md"

// typeUser is the type of the notes about the person.
const typeUser = "user"

var (
	frontmatter = regexp.MustCompile(`(?s)\A---\n(.*?)\n---(?:\n|\z)`)
	metaLine    = regexp.MustCompile(`(?m)^\s*(type|description):[ \t]*(.*)$`)
	listLink    = regexp.MustCompile(`^\s*[-*+]\s+\[[^\]]*\]\(([^)]+)\)`)
)

// typeOrder ranks the memory types: corrections and preferences of the
// person first, they cost the most when the next agent does not know them.
var typeOrder = map[string]int{"feedback": 0, "project": 1, "": 2, "reference": 3, typeUser: 4}

// tenantMemory splits the memory projects ids: those whose memory belongs to
// tenant, and the number of files of the others. The sessions of a project
// alone say nothing about whose its memory is.
func tenantMemory(ctx context.Context, st *store.Store, ids []int64, tenant string) (own []int64, others int, err error) {
	ps, err := st.MemoryProjects(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, p := range ps {
		switch {
		case !slices.Contains(ids, p.ID):
		case p.Tenant == tenant:
			own = append(own, p.ID)
		default:
			others += p.Files
		}
	}
	return own, others, nil
}

// readMemory fills h.Memory with the current files of the memory projects.
func (h *Handoff) readMemory(ctx context.Context, st *store.Store, ids []int64, o Options) error {
	if len(ids) == 0 {
		return nil // no IDs would select the memory of every project
	}
	files, err := st.MemoryFiles(ctx, store.MemoryFilter{ProjectIDs: ids})
	if err != nil {
		return err
	}
	origins, err := memoryOrigins(ctx, st, files, o.Home, o.Redact)
	if err != nil {
		return err
	}
	type key struct {
		project int64
		path    string
	}
	types := map[key]string{} // of every file, for the lines of an index
	notes := make([]Note, len(files))
	for i, f := range files {
		_, text, err := st.MemoryContent(ctx, f.ProjectID, f.Path, time.Time{})
		if err != nil {
			return err
		}
		n := Note{Path: f.Path, Changed: f.Changed, SHA256: f.SHA256}
		n.Type, n.Description, n.Text = splitNote(text)
		if o, ok := origins[f.ProjectID]; ok {
			n.Origins = []Origin{o}
		}
		types[key{f.ProjectID, f.Path}] = n.Type
		notes[i] = n
	}
	h.Memory.Files = len(files)
	// The text is part of the key for an index: which of its lines are
	// left depends on the files next to it.
	type content struct{ path, sha, text string }
	seen := map[content]int{} // index in h.Memory.Notes, -1 for a file only counted
	for i, n := range notes {
		if n.Path == indexFile {
			n.Text = looseLines(n.Text, func(path string) (listed, hidden bool) {
				typ, ok := types[key{files[i].ProjectID, path}]
				return ok, ok && typ == typeUser && !o.IncludeUser
			})
		}
		c := content{n.Path, n.SHA256, n.Text}
		if at, ok := seen[c]; ok {
			h.Memory.Duplicates++
			if at >= 0 {
				first := &h.Memory.Notes[at]
				first.Origins = append(first.Origins, n.Origins...)
				if n.Changed.After(first.Changed) {
					first.Changed = n.Changed
				}
			}
			continue
		}
		seen[c] = -1
		if n.Type == typeUser && !o.IncludeUser {
			h.Memory.User++
			continue
		}
		if n.Path == indexFile && n.Text == "" {
			h.Memory.IndexOnly++
			continue
		}
		n.Path, n.Type, n.Description = o.Redact(n.Path), o.Redact(n.Type), o.Redact(n.Description)
		n.Text = strings.TrimSpace(o.Redact(n.Text))
		seen[c] = len(h.Memory.Notes)
		h.Memory.Notes = append(h.Memory.Notes, n)
	}
	h.Memory.newestPerName()
	rank := func(typ string) int {
		if r, ok := typeOrder[typ]; ok {
			return r
		}
		return typeOrder[""] // a type this version does not know
	}
	slices.SortStableFunc(h.Memory.Notes, func(a, b Note) int {
		return cmp.Or(cmp.Compare(rank(a.Type), rank(b.Type)), b.Changed.Compare(a.Changed))
	})
	return nil
}

// newestPerName keeps, of the notes of one name that share a directory and
// harness (the same project with a projects dir per account), the newest one; the
// others become its Older versions.
func (m *Memory) newestPerName() {
	slices.SortStableFunc(m.Notes, func(a, b Note) int { return b.Changed.Compare(a.Changed) })
	kept := m.Notes[:0]
	for _, n := range m.Notes {
		at := slices.IndexFunc(kept, func(k Note) bool { return k.Path == n.Path && sharedDir(k.Origins, n.Origins) })
		if at < 0 {
			kept = append(kept, n)
			continue
		}
		kept[at].Older = append(kept[at].Older, Version{Origins: n.Origins, Changed: n.Changed, SHA256: n.SHA256})
		m.Older++
	}
	m.Notes = kept
}

func sharedDir(a, b []Origin) bool {
	return slices.ContainsFunc(a, func(x Origin) bool {
		return slices.ContainsFunc(b, func(y Origin) bool { return x.Path == y.Path && x.Harness == y.Harness })
	})
}

// memoryOrigins names the memory projects of files by ID when there is
// more than one: the directory, and the account when a project has memory
// in several projects dirs. Nil for a single one.
func memoryOrigins(ctx context.Context, st *store.Store, files []store.MemoryFile, home string, redact func(string) string) (map[int64]Origin, error) {
	used := map[int64]bool{}
	for _, f := range files {
		used[f.ProjectID] = true
	}
	if len(used) < 2 {
		return nil, nil
	}
	ps, err := st.MemoryProjects(ctx)
	if err != nil {
		return nil, err
	}
	labels := project.RootLabels(ps)
	out := map[int64]Origin{}
	harness, harnesses := map[int64]string{}, map[string]map[string]bool{}
	for _, p := range ps {
		if !used[p.ID] {
			continue
		}
		path, _ := project.MemoryPath(p, home)
		o := Origin{Path: redact(cmp.Or(path, p.Key)), Account: redact(labels[p.ID])}
		out[p.ID], harness[p.ID] = o, p.Harness
		if harnesses[o.Path] == nil {
			harnesses[o.Path] = map[string]bool{}
		}
		harnesses[o.Path][p.Harness] = true
	}
	for id, o := range out {
		if len(harnesses[o.Path]) > 1 {
			o.Harness = harness[id]
			out[id] = o
		}
	}
	return out, nil
}

// splitNote takes the frontmatter off a memory file. The type comes in
// lower case without quotes: it decides whether a note about the person
// stays out, so a different spelling must not let it through.
func splitNote(text string) (typ, about, body string) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	m := frontmatter.FindStringSubmatch(text)
	if m == nil {
		return "", "", text
	}
	for _, kv := range metaLine.FindAllStringSubmatch(m[1], -1) {
		v := strings.TrimSpace(kv[2])
		if kv[1] == "type" {
			v, _, _ = strings.Cut(v, " #")
			v = strings.ToLower(strings.Trim(strings.TrimSpace(v), `"'`))
			if typ == "" || v == typeUser {
				typ = v
			}
			continue
		}
		if len(v) > 1 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if about == "" && !strings.HasPrefix(v, ">") && !strings.HasPrefix(v, "|") {
			about = v
		}
	}
	return typ, about, text[len(m[0]):]
}

// looseLines is what an index says besides listing the files, "" for
// nothing. lookup tells of a link target whether it is a file of the same
// memory and whether that file is hidden; a line that mentions a hidden
// one goes as a whole, it may describe the content.
func looseLines(text string, lookup func(path string) (listed, hidden bool)) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if m := listLink.FindStringSubmatch(l); m != nil {
			if listed, _ := lookup(strings.TrimPrefix(m[1], "./")); listed {
				continue
			}
		}
		drop := false
		for _, t := range linkTarget.FindAllStringSubmatch(l, -1) {
			_, hidden := lookup(strings.TrimPrefix(t[1], "./"))
			drop = drop || hidden
		}
		if !drop {
			out = append(out, l)
		}
	}
	rest := strings.TrimSpace(strings.Join(out, "\n"))
	if first, more, _ := strings.Cut(rest, "\n"); strings.HasPrefix(first, "# Memory") {
		rest = strings.TrimSpace(more) // the title of every index
	}
	return rest
}

var linkTarget = regexp.MustCompile(`\]\(([^)]+)\)`)
