package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// The locked MCP server (mcp --project, --tenant, #588) has one choke
// point: runCLI checks the filters of the call (checkLock), and every
// command reads through openRead, which opens the archive restricted to
// the lock (openLocked). runCLI refuses the result of a command that did
// not, so a new tool is restricted or fails.

// mcpLock is what the server is locked to; at least one of the two is set.
type mcpLock struct{ project, tenant string }

// newMCPLock reads the lock flags of cmd; nil when neither is given. A
// flag given empty is an error, not an unlocked server.
func newMCPLock(cmd *cobra.Command, projectRef, tenantName string) (*mcpLock, error) {
	for name, v := range map[string]string{"project": projectRef, "tenant": tenantName} {
		if cmd.Flags().Changed(name) && strings.TrimSpace(v) == "" {
			return nil, usagef("--%s: empty", name)
		}
	}
	if projectRef == "" && tenantName == "" {
		return nil, nil
	}
	return &mcpLock{project: projectRef, tenant: tenantName}, nil
}

func (l *mcpLock) String() string {
	var out []string
	if l.project != "" {
		out = append(out, fmt.Sprintf("project %q", l.project))
	}
	if l.tenant != "" {
		out = append(out, fmt.Sprintf("tenant %q", l.tenant))
	}
	return strings.Join(out, " and ")
}

// args are the flags of `mcp` that lock it like l; none for nil.
func (l *mcpLock) args() []string {
	var out []string
	if l == nil {
		return out
	}
	if l.project != "" {
		out = append(out, "--project", l.project)
	}
	if l.tenant != "" {
		out = append(out, "--tenant", l.tenant)
	}
	return out
}

// refuse is the error of a call the lock does not allow.
func (l *mcpLock) refuse(format string, args ...any) error {
	return usagef("this server is locked to %s: %s", l, fmt.Sprintf(format, args...))
}

// readScope resolves the lock against the whole archive st, anew for every
// call: new sessions belong to it, and a name that has become ambiguous
// fails instead of mixing two projects.
func (l *mcpLock) readScope(ctx context.Context, st *store.Store, cfg *config.Config) (store.ReadScope, error) {
	var none store.ReadScope
	cat, err := loadProjectCatalog(ctx, st, cfg)
	if err != nil {
		return none, err
	}
	var keys []string // nil: every project
	mem := cat.MemoryIDs()
	if l.project != "" {
		sc, err := cat.ScopeOne(l.project)
		switch {
		case errors.Is(err, project.ErrAmbiguous):
			return none, errKind(ErrKindAmbiguous, err)
		case err != nil:
			return none, errKind(ErrKindNotFound, err)
		}
		keys, mem = sc.Keys, sc.MemoryProjectIDs
	}
	if l.tenant != "" {
		// Before the memory has tenants, which memory is the tenant's is
		// unknown. A read-only open accepts such an archive, so refuse it.
		if st.Version() < store.MemoryTenantVersion {
			return none, errKind(ErrKindDB, fmt.Errorf("%w (a server locked to a tenant needs schema v%d)", store.ErrSchemaOutdated, store.MemoryTenantVersion))
		}
		if err := l.knownTenant(ctx, st, cfg); err != nil {
			return none, err
		}
	}
	sessions, err := st.ScopeSessions(ctx, keys, l.tenant)
	if err != nil {
		return none, errKind(ErrKindDB, err)
	}
	if l.tenant != "" {
		// Memory is shown when it belongs to the tenant itself and all
		// sessions of its project do: either alone can name another tenant.
		// Memory without a tenant or on the review list stays hidden.
		mps, err := st.MemoryProjects(ctx)
		if err != nil {
			return none, errKind(ErrKindDB, err)
		}
		own := map[int64]bool{}
		for _, p := range mps {
			own[p.ID] = p.Tenant == l.tenant
		}
		only, err := st.TenantOnlyKeys(ctx, l.tenant)
		if err != nil {
			return none, errKind(ErrKindDB, err)
		}
		mem = slices.DeleteFunc(mem, func(id int64) bool { return !own[id] || !slices.Contains(only, cat.MemoryKey(id)) })
		if l.project != "" && len(sessions) == 0 && len(mem) == 0 {
			return none, errKind(ErrKindNotFound, fmt.Errorf("project %q has no session of tenant %q", l.project, l.tenant))
		}
	}
	return store.ReadScope{Sessions: sessions, MemoryProjects: mem}, nil
}

// knownTenant checks that the locked tenant is configured or has sessions.
func (l *mcpLock) knownTenant(ctx context.Context, st *store.Store, cfg *config.Config) error {
	if slices.Contains(configuredTenants(cfg), l.tenant) {
		return nil
	}
	counts, err := st.TenantCounts(ctx)
	if err != nil {
		return errKind(ErrKindDB, err)
	}
	if slices.ContainsFunc(counts.Tenants, func(c store.TenantCount) bool { return c.Name == l.tenant }) {
		return nil
	}
	return errKind(ErrKindNotFound, fmt.Errorf("unknown tenant %q (total-recall tenant list)", l.tenant))
}

// openLocked opens the archive restricted to the lock.
func (e *env) openLocked(cfg *config.Config) (*store.Store, error) {
	ctx := context.Background()
	all, err := store.OpenReadOnly(cfg.DB, store.WithLocation(cfg.Location()))
	if err != nil {
		return nil, err
	}
	defer func() { _ = all.Close() }()
	scope, err := e.lock.readScope(ctx, all, cfg)
	if err != nil {
		return nil, err
	}
	st, err := store.OpenScoped(cfg.DB, scope, store.WithLocation(cfg.Location()))
	if err != nil {
		return nil, err
	}
	e.scopeApplied = true
	return st, nil
}

// checkLockStart fails the start of a server whose lock names nothing in
// the archive. A missing archive is left to the calls.
func (e *env) checkLockStart(ctx context.Context) error {
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	st, err := store.OpenReadOnly(cfg.DB, store.WithLocation(cfg.Location()))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errKind(ErrKindDB, err)
	}
	defer func() { _ = st.Close() }()
	_, err = e.lock.readScope(ctx, st, cfg)
	return err
}

// checkLock refuses a call whose filters name something outside the lock:
// the restricted archive alone would answer it with an empty list. A
// session outside is not found by the command itself.
func (e *env) checkLock(ctx context.Context, argv []string) error {
	flags := map[string]string{}
	projectArg := "--project"
	for i, a := range argv {
		if a == "--" {
			// The project of handoff is an argument, not a flag.
			if argv[0] == "handoff" && i+1 < len(argv) {
				flags["project"], projectArg = argv[i+1], `argument "project"`
			}
			break
		}
		if name, v, ok := strings.Cut(strings.TrimPrefix(a, "--"), "="); ok && strings.HasPrefix(a, "--") {
			flags[name] = v
		}
	}
	projectRef, tenantName, repo := flags["project"], flags["tenant"], flags["repo"]
	if projectRef == "" && tenantName == "" && repo == "" {
		return nil
	}
	if tenantName != "" && e.lock.tenant != "" && tenantName != e.lock.tenant {
		return e.lock.refuse("--tenant %q is outside it", tenantName)
	}
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	probe := &env{app: e.app, g: e.g, lock: e.lock}
	st, err := probe.openRead(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	has := func(f store.SessionFilter) (bool, error) {
		f.Limit = 1
		ss, err := st.Sessions(ctx, f)
		if err != nil {
			return false, errKind(ErrKindDB, err)
		}
		return len(ss) > 0, nil
	}
	if tenantName != "" && e.lock.tenant == "" {
		if ok, err := has(store.SessionFilter{Tenant: tenantName}); err != nil || !ok {
			return cmpErr(err, e.lock.refuse("--tenant %q is outside it", tenantName))
		}
	}
	if repo != "" {
		if ok, err := has(store.SessionFilter{Repo: repo}); err != nil || !ok {
			return cmpErr(err, e.lock.refuse("--repo %q is outside it", repo))
		}
	}
	if projectRef != "" {
		cat, err := loadProjectCatalog(ctx, st, cfg)
		if err != nil {
			return err
		}
		if _, err := cat.Scope(projectRef); err == nil {
			return nil
		}
		// memory also takes the labels of its table.
		mps, err := memoryProjects(ctx, st, cfg)
		if err != nil {
			return err
		}
		if _, err := selectProjects(mps, projectRef); err != nil {
			return e.lock.refuse("%s %q is outside it", projectArg, projectRef)
		}
	}
	return nil
}

// cmpErr is err, else other.
func cmpErr(err, other error) error {
	if err != nil {
		return err
	}
	return other
}
