// Package handoff makes the overview of one project for the next agent,
// from the archive alone and without a model: Collect reads the parts,
// Handoff.Markdown renders them within a size limit. The command
// `total-recall handoff` is its first caller; it writes nothing itself.
// docs/explanation/uebergabe.md has the reasons.
package handoff

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/gitinfo"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/worktime"
)

// DefaultRecent is the number of latest sessions looked at by default.
const DefaultRecent = 10

// Options select the project and what is read.
type Options struct {
	// Project is a name, path or remote URL, or a part of one; it must
	// name exactly one project. Empty means the project of Dir.
	Project string
	// Dir is a directory in the project, used without Project. It must
	// belong to a project of the archive itself, a parent does not count.
	Dir string
	// Resolver applies the configured projects, Home shortens derived
	// names; both as in the other commands.
	Resolver project.Resolver
	Home     string
	// Tenant keeps the sessions of one tenant. Required when the sessions
	// of the project belong to several.
	Tenant string
	// Recent is the number of latest sessions looked at; 0 is
	// DefaultRecent.
	Recent int
	// IncludeUser adds the memory files of type user (notes about the
	// person), which are otherwise only counted.
	IncludeUser bool
	// Redact masks secrets in every text that comes from the archive; nil
	// leaves the texts as they are stored.
	Redact func(string) string
}

// The errors of Collect and Markdown; they come wrapped with the details.
var (
	// ErrNoProject: no project, or no session of it, matches.
	ErrNoProject = errors.New("no project matches")
	// ErrAmbiguous: several projects match; the message lists them.
	ErrAmbiguous = errors.New("more than one project matches")
	// ErrTenants: Options.Tenant is missing; the message lists the tenants.
	ErrTenants = errors.New("the sessions of the project belong to several tenants, choose one")
	// ErrBudget: the size limit has no room for the frame of the document.
	ErrBudget = errors.New("the size limit is too small")
)

// TenantsError is ErrTenants with what there is to choose from.
type TenantsError struct {
	// Project is the name of the project, Names its tenants, sorted.
	Project string
	Names   []string
	// Without counts the sessions without a tenant, which no choice keeps.
	Without int
}

func (e *TenantsError) Error() string {
	list := strings.Join(e.Names, ", ")
	if e.Without > 0 {
		list += fmt.Sprintf(" (and %d without a tenant)", e.Without)
	}
	return fmt.Sprintf("project %q: %v: %s", e.Project, ErrTenants, list)
}

// Is matches ErrTenants.
func (e *TenantsError) Is(target error) bool { return target == ErrTenants }

// Handoff is the overview of a project. Its texts are redacted and
// uncut; only Markdown shortens.
type Handoff struct {
	Project string
	// Tenant is the tenant of the sessions, "" when none is assigned.
	Tenant string
	// TenantChosen: Options.Tenant was given, so the hints for reading on
	// keep to it.
	TenantChosen bool
	// Directories and Remote are where the project is, the directory of
	// the latest session first.
	Directories []string
	Remote      string
	// Sessions counts the top-level sessions, Harnesses by harness.
	Sessions    int
	Harnesses   []Count
	First, Last time.Time
	// Window is what Latest, Open, Files, Commands, Branches and Refs are
	// made from.
	Window Window
	Open   []Open
	Memory Memory
	Latest []Session
	// Files and Commands are sorted by count, the highest first.
	Files, Commands []Count
	// FilesOutside counts the changes of files outside of the project,
	// which are not in Files.
	FilesOutside int
	Branches     []string
	Refs         []string
	// SameRemote is set when other projects have the same remote URL.
	SameRemote *SameRemote
}

// Count is a name and how often it occurs.
type Count struct {
	Name  string
	Count int
}

// Window is the number of latest sessions looked at and of their
// subagents.
type Window struct{ Sessions, Subagents int }

// The reasons of Open.By.
const (
	OpenQuestion   = "question"   // the agent asked and got no reply
	OpenUnanswered = "unanswered" // the person wrote and got no reply
)

// Open is a session that ends waiting for a reply.
type Open struct {
	SessionID string
	Started   time.Time
	By        string
	Text      string
}

// Session is one of the latest sessions: the first typed message of the
// person and the last one of the agent, "" without one.
type Session struct {
	ID, Harness, Name string
	Started           time.Time
	Asked, LastAnswer string
}

// LeftOutTenants is Memory.LeftOut for a project with sessions of several
// tenants: its memory may hold notes about any of them.
const LeftOutTenants = "tenants"

// Memory is the project memory, newest versions. Files is the sum of
// Notes, User, IndexOnly, Duplicates and Older unless LeftOut says why there is none.
type Memory struct {
	LeftOut string
	Files   int
	Notes   []Note
	// User counts the files of type user that are not included.
	User int
	// IndexOnly counts the index files that only list the other files.
	IndexOnly int
	// Duplicates counts the files that another place (account, worktree)
	// has with the same name and content; the others count them once.
	Duplicates int
	// Older counts the files of which another account of the same
	// directory has a newer version under the same name (Note.Older).
	Older int
	// OtherTenant counts the files left out with Options.Tenant because
	// their memory is not the tenant's: of another one, on the review list
	// or without a tenant. They are not in Files.
	OtherTenant int
}

// Note is a memory file; Origins are the places that have it when the
// project has memory in more than one, else empty. Changed is the latest.
type Note struct {
	Path, Type, Description string
	Origins                 []Origin
	Changed                 time.Time
	SHA256                  string
	Text                    string
	// Older are the other contents of this name in the same directory,
	// the newest first; only their origins are shown.
	Older []Version
}

// Version is an older content of a note.
type Version struct {
	Origins []Origin
	Changed time.Time
	SHA256  string
}

// Origin is a place of project memory: the directory, the account when the
// directory has memory in several projects dirs, else "", and the harness
// when several harnesses have memory in it, else "".
type Origin struct{ Path, Account, Harness string }

// Collect reads the overview of one project from the archive.
func Collect(ctx context.Context, st *store.Store, o Options) (*Handoff, error) {
	if o.Recent <= 0 {
		o.Recent = DefaultRecent
	}
	if o.Redact == nil {
		o.Redact = func(s string) string { return s }
	}
	if o.Tenant != "" && st.Version() < store.MemoryTenantVersion {
		return nil, fmt.Errorf("%w (a handoff for one tenant needs schema v%d)", store.ErrSchemaOutdated, store.MemoryTenantVersion)
	}
	name, scope, cat, err := findProject(ctx, st, o)
	if err != nil {
		return nil, err
	}
	all, err := st.Sessions(ctx, store.SessionFilter{Projects: scope.Keys, HideEmpty: true})
	if err != nil {
		return nil, err
	}
	owner, mixed, err := tenants(all, o.Tenant)
	if err != nil {
		var te *TenantsError
		if errors.As(err, &te) {
			te.Project = name
		}
		return nil, err
	}
	if o.Tenant != "" {
		all = slices.DeleteFunc(all, func(s store.SessionInfo) bool { return owner[s.ID] != o.Tenant })
	}
	top := slices.DeleteFunc(slices.Clone(all), func(s store.SessionInfo) bool { return s.ParentID != "" })
	if len(top) == 0 {
		if o.Tenant == "" {
			return nil, fmt.Errorf("%w: %q has no sessions", ErrNoProject, name)
		}
		// An archive too old for tenants says so instead.
		if _, err := st.Sessions(ctx, store.SessionFilter{Tenant: o.Tenant, Limit: 1}); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %q has no sessions of tenant %q", ErrNoProject, name, o.Tenant)
	}

	h := &Handoff{Project: o.Redact(name), Tenant: owner[top[0].ID], TenantChosen: o.Tenant != "", Sessions: len(top)}
	harnesses := map[string]int{}
	for _, s := range top {
		harnesses[s.Harness]++
		if d := o.Redact(cmp.Or(s.GitRoot, s.Cwd)); d != "" && !slices.Contains(h.Directories, d) {
			h.Directories = append(h.Directories, d)
		}
		h.Remote = cmp.Or(h.Remote, o.Redact(s.GitRemoteURL))
		if t := s.StartedAt; !t.IsZero() {
			if h.First.IsZero() || t.Before(h.First) {
				h.First = t
			}
			if t.After(h.Last) {
				h.Last = t
			}
		}
	}
	h.Harnesses = counts(harnesses)
	slices.SortFunc(h.Harnesses, func(a, b Count) int { return cmp.Compare(a.Name, b.Name) })
	if err := h.readSessions(ctx, st, all, top[:min(o.Recent, len(top))], o.Redact); err != nil {
		return nil, err
	}
	if h.SameRemote, err = sameRemote(ctx, st, cat, name, h.Tenant, o.Redact); err != nil {
		return nil, err
	}
	if mixed {
		h.Memory.LeftOut = LeftOutTenants
		return h, nil
	}
	ids := scope.MemoryProjectIDs
	if o.Tenant != "" {
		if ids, h.Memory.OtherTenant, err = tenantMemory(ctx, st, ids, o.Tenant); err != nil {
			return nil, err
		}
	}
	return h, h.readMemory(ctx, st, ids, o)
}

// findProject resolves the options to exactly one project and its whole
// scope. Catalog.Scope falls back to a substring match and takes a path
// for one directory of a project; the first would mix projects here, the
// second hide sessions (and tenants) of the same project.
func findProject(ctx context.Context, st *store.Store, o Options) (string, *store.ProjectScope, *project.Catalog, error) {
	cat, err := project.LoadCatalog(ctx, st, o.Resolver, o.Home)
	if err != nil {
		return "", nil, nil, err
	}
	keys, err := st.ProjectKeys(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	nameOf := map[string]string{}
	for _, k := range keys {
		nameOf[k.Key] = cat.Name(store.ProjectRef{Key: k.Key, Dir: k.Dir, Remote: k.Remote})
	}
	var name string
	if o.Project == "" {
		if name = projectOfDir(ctx, cat, nameOf, o.Dir); name == "" {
			if o.Resolver.Temp(o.Dir) {
				return "", nil, nil, fmt.Errorf("%w the directory %q, a temporary directory (temp_dirs); name one", ErrNoProject, o.Dir)
			}
			return "", nil, nil, fmt.Errorf("%w the directory %q; name one", ErrNoProject, o.Dir)
		}
	} else {
		scope, err := cat.Scope(o.Project)
		if errors.Is(err, project.ErrNoMatch) {
			n := 0
			for _, k := range keys {
				if nameOf[k.Key] == "" && strings.Contains(k.Key, o.Project) {
					n += k.Sessions
				}
			}
			if n > 0 {
				word := "sessions"
				if n == 1 {
					word = "session"
				}
				return "", nil, nil, fmt.Errorf("%w %q; %d %s in temporary directories (temp_dirs) with it in the path belong to no project", ErrNoProject, o.Project, n, word)
			}
			return "", nil, nil, fmt.Errorf("%w %q", ErrNoProject, o.Project)
		}
		if err != nil {
			return "", nil, nil, err
		}
		names := map[string]bool{}
		for _, k := range scope.Keys {
			names[nameOf[k]] = true
		}
		for _, id := range scope.MemoryProjectIDs {
			names[cat.MemoryProjectName(id)] = true
		}
		list := slices.Sorted(maps.Keys(names))
		if len(list) > 1 {
			// A name with memory but no sessions has no handoff, so it
			// does not compete.
			with := map[string]bool{}
			for _, k := range scope.Keys {
				with[nameOf[k]] = true
			}
			if len(with) > 0 {
				list = slices.Sorted(maps.Keys(with))
			}
		}
		if len(list) != 1 {
			return "", nil, nil, fmt.Errorf("%w %q: %s", ErrAmbiguous, o.Project, strings.Join(list, ", "))
		}
		name = list[0]
	}
	scope, err := cat.Scope(name)
	if err != nil {
		return "", nil, nil, err
	}
	if len(scope.Keys) == 0 {
		return "", nil, nil, fmt.Errorf("%w: %q has memory but no sessions", ErrNoProject, name)
	}
	return name, scope, cat, nil
}

// projectOfDir is the name of the project dir belongs to, "" for none:
// its git root (the main repository for a worktree), else dir itself,
// must be a directory of the archive or belong to a defined project.
func projectOfDir(ctx context.Context, cat *project.Catalog, nameOf map[string]string, dir string) string {
	if dir == "" {
		return ""
	}
	known := map[string]bool{}
	for _, n := range nameOf {
		known[n] = true
	}
	refs := []store.ProjectRef{}
	if info, err := gitinfo.Resolve(ctx, dir); err == nil {
		refs = append(refs, store.ProjectRef{Key: info.Root, Remote: info.RemoteURL})
	}
	refs = append(refs, store.ProjectRef{Key: filepath.Clean(dir), Dir: true})
	for _, r := range refs {
		if n, ok := nameOf[r.Key]; ok {
			return n
		}
		if n := cat.Name(r); n != r.Key && known[n] {
			return n
		}
	}
	return ""
}

// tenants returns the tenant of every session, "" for none, and whether
// there are several; that is an error without a choice. A subagent
// without a tenant has the one of its parent.
func tenants(all []store.SessionInfo, choice string) (map[string]string, bool, error) {
	byID := map[string]store.SessionInfo{}
	for _, s := range all {
		byID[s.ID] = s
	}
	owner, per := map[string]string{}, map[string]int{}
	for _, s := range all {
		at := s
		for range len(all) { // bounded, whatever the parents say
			p, ok := byID[at.ParentID]
			if at.Tenant != "" || !ok {
				break
			}
			at = p
		}
		owner[s.ID] = at.Tenant
		per[at.Tenant]++
	}
	if len(per) <= 1 || choice != "" {
		return owner, len(per) > 1, nil
	}
	none := per[""]
	delete(per, "")
	return nil, true, &TenantsError{Names: slices.Sorted(maps.Keys(per)), Without: none}
}

// readSessions fills what the latest sessions and their subagents say.
func (h *Handoff) readSessions(ctx context.Context, st *store.Store, all, recent []store.SessionInfo, redact func(string) string) error {
	h.Window.Sessions = len(recent)
	files, commands, branches := map[string]int{}, map[string]int{}, map[string]bool{}
	var refs []worktime.Ref
	var dirs []string // shortest first: a worktree before its subdirectories
	for _, s := range all {
		if s.ParentID == "" && s.GitRoot != "" {
			dirs = append(dirs, s.GitRoot, s.Cwd)
		}
	}
	slices.SortFunc(dirs, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	dirs = slices.Compact(dirs)
	calls := func(s store.SessionInfo, evs []model.Event) {
		for _, e := range evs {
			if e.Kind != model.KindToolUse {
				continue
			}
			switch fields := store.PathTools[e.ToolName]; {
			case slices.Equal(fields, []string{"command"}):
				if c := strings.TrimSpace(redact(argument(e.Text, fields...))); c != "" {
					commands[c]++
				}
			case changesFile(e.ToolName):
				arg := argument(e.Text, "file_path", "filePath", "path")
				if arg == "" {
					continue
				}
				if p := relative(arg, s, dirs); p != "" {
					files[redact(p)]++
				} else {
					h.FilesOutside++
				}
			}
		}
	}
	window := map[string]bool{}
	for _, s := range recent {
		window[s.ID] = true
		evs, err := st.Events(ctx, s.ID, true)
		if err != nil {
			return err
		}
		calls(s, evs)
		out := Session{ID: s.ID, Harness: s.Harness, Name: redact(s.ListName()), Started: s.StartedAt}
		refs = worktime.MergeRefs(refs, worktime.FindRefs(s.DisplayName()))
		if s.GitBranch != "" {
			branches[redact(s.GitBranch)] = true
		}
		open := Open{SessionID: s.ID, Started: s.StartedAt}
		for _, e := range evs {
			if e.Kind != model.KindMessage || strings.TrimSpace(e.Text) == "" {
				continue
			}
			switch e.Actor {
			case model.ActorHuman:
				if e.InputKind == model.InputBash {
					continue
				}
				refs = worktime.MergeRefs(refs, worktime.FindRefs(e.Text))
				// A pasted text may come from anyone, so it is no goal.
				if out.Asked == "" && e.InputKind != model.InputPasted {
					out.Asked = redact(e.Text)
				}
				open.By, open.Text = OpenUnanswered, e.Text
			case model.ActorAgent:
				out.LastAnswer = e.Text
				open.By, open.Text = "", e.Text
				if strings.HasSuffix(strings.TrimSpace(e.Text), "?") {
					open.By = OpenQuestion
				}
			}
		}
		out.LastAnswer = redact(out.LastAnswer)
		h.Latest = append(h.Latest, out)
		if open.By != "" {
			open.Text = redact(open.Text)
			h.Open = append(h.Open, open)
		}
	}
	for again := true; again; { // subagents of subagents, in any order
		again = false
		for _, s := range all {
			if window[s.ID] || !window[s.ParentID] {
				continue
			}
			window[s.ID], again = true, true
			h.Window.Subagents++
			evs, err := st.Events(ctx, s.ID, true)
			if err != nil {
				return err
			}
			calls(s, evs)
		}
	}
	h.Files, h.Commands = counts(files), counts(commands)
	h.Branches = slices.Sorted(maps.Keys(branches))
	for _, r := range refs {
		h.Refs = append(h.Refs, redact(r.String()))
	}
	return nil
}

// changesFile reports whether the tool, one of store.PathTools, writes
// the file it names.
func changesFile(tool string) bool {
	switch tool {
	case "Edit", "MultiEdit", "Write", "edit", "multiedit", "write", "file_system.edit", "file_system.write_file":
		return true
	}
	return false
}

// argument is the wanted field of a stored tool input. The adapters store
// the plain value; Crush sessions archived before v1.19.0 have the JSON
// object, which may be cut off.
func argument(text string, names ...string) string {
	if !strings.HasPrefix(text, `{"`) {
		return text
	}
	for _, n := range names {
		m := regexp.MustCompile(`"` + n + `"\s*:\s*("(?:[^"\\]|\\.)*")`).FindStringSubmatch(text)
		var v string
		if m != nil && json.Unmarshal([]byte(m[1]), &v) == nil {
			return v
		}
	}
	return ""
}

// relative is path as a file of the project, "" for one outside of it. A
// file in a worktree is the file of the repository, also when the session
// ran elsewhere (a coordinator in the main repository). dirs are the
// directories of the other sessions of the project, for worktrees in a
// place of their own.
func relative(path string, s store.SessionInfo, dirs []string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		if s.Cwd == "" {
			return path
		}
		path = filepath.Join(s.Cwd, path)
	}
	if s.GitRoot != "" {
		for _, trees := range []string{s.GitRoot + gitinfo.WorktreeDirSuffix, s.GitRoot + "/.worktrees", s.GitRoot + "/.claude/worktrees"} {
			if rel, ok := below(trees, path); ok {
				_, file, _ := strings.Cut(rel, "/") // without the name of the worktree
				return file
			}
		}
	}
	for _, base := range append([]string{s.GitRoot, s.Cwd}, dirs...) {
		if rel, ok := below(base, path); ok {
			return rel
		}
	}
	return ""
}

// below is path relative to base when it lies in it.
func below(base, path string) (string, bool) {
	if base == "" {
		return "", false
	}
	rel, err := filepath.Rel(base, path)
	return rel, err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// counts sorts by count, the highest first, then by name.
func counts(m map[string]int) []Count {
	out := make([]Count, 0, len(m))
	for k, n := range m {
		out = append(out, Count{k, n})
	}
	slices.SortFunc(out, func(a, b Count) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return out
}
