package ops

import (
	"os"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tenant"
)

// TenantAssigner builds the tenant resolution of the configuration for
// store.AssignTenants: the [[tenant]] rules, matched also against the
// project name of the [[project]] definitions, and the tenant of the
// login ([[account]]). nil without any tenant in the configuration:
// nobody uses tenants, the sessions stay unassigned. A bad rule or
// project definition, or an unreadable login registry, is an error.
func TenantAssigner(cfg *config.Config) (func(store.TenantInput) store.TenantAssignment, error) {
	if !cfg.HasTenants() {
		return nil, nil
	}
	rules, err := cfg.TenantResolver()
	if err != nil {
		return nil, err
	}
	projects, err := cfg.ProjectResolver()
	if err != nil {
		return nil, err
	}
	accounts, _, err := cfg.AccountResolver()
	if err != nil {
		return nil, err
	}
	return func(in store.TenantInput) store.TenantAssignment {
		f := tenant.Facts{Key: in.GitRoot, Remote: in.GitRemoteURL}
		if f.Key == "" {
			f.Key, f.Dir = in.Cwd, true
		}
		if f.Key == "" && in.MemoryKey != "" {
			// Memory without sessions: the directory its key names, only
			// when exactly one exists, as `memory` shows it.
			if path, source := project.MemoryPathIn(store.MemoryProject{Key: in.MemoryKey}, "", os.ReadDir); source == project.PathKey {
				f.Key = path
			}
		}
		if f.Key != "" {
			if name := projects.Key(f.Key, f.Dir, f.Remote); name != f.Key {
				f.Project = name
			}
		}
		f.Account = accounts.Resolve(in.AccountID, in.OrganizationID).Tenant
		r := rules.Resolve(f)
		return store.TenantAssignment{Tenant: r.Tenant, Source: string(r.Source), Reason: string(r.Reason), Candidates: r.Candidates}
	}, nil
}
