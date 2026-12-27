package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// MemoryTenantVersion is the schema version that has the tenant columns of
// memory_projects.
const MemoryTenantVersion = 18

// needMemoryTenants refuses a tenant filter on memory in an archive before
// MemoryTenantVersion (a copy or backup opened read-only): ignoring it
// would show the memory of every tenant.
func (s *Store) needMemoryTenants() error {
	if v := s.Version(); v < MemoryTenantVersion {
		return fmt.Errorf("%w (tenants of the memory need schema v%d, the archive has v%d)", ErrSchemaOutdated, MemoryTenantVersion, v)
	}
	return nil
}

// memoryTenantCols are the tenant columns of the memory project aliased
// alias, NULL for an archive before MemoryTenantVersion.
func (s *Store) memoryTenantCols(alias string) string {
	if s.Version() < MemoryTenantVersion {
		return "NULL, NULL, NULL, NULL"
	}
	return alias + ".tenant, " + alias + ".tenant_source, " + alias + ".tenant_review, " + alias + ".tenant_candidates"
}

// candidatesJSON is the stored form of tenant candidates, "" for none.
func candidatesJSON(names []string) string {
	if len(names) == 0 {
		return ""
	}
	b, _ := json.Marshal(names)
	return string(b)
}

// login is the account and organization a session ran on.
type login struct{ account, org string }

// AssignMemoryTenants resolves the tenant of every memory project of this
// machine with assign, the function AssignTenants takes, and writes it
// where it differs: the same assignment again writes nothing and moves no
// revision. Projects a central archive received are left alone, their host
// assigns them.
//
// The rules see the working directory, git root and remote of the project,
// for one without a working directory its key (TenantInput.MemoryKey).
// Memory carries no login; the logins of the sessions in its project
// directory stand for it. When they lead to different tenants, or only
// some to one, the project is ambiguous with the tenants as candidates:
// its notes may come from any of them.
func (s *Store) AssignMemoryTenants(ctx context.Context, assign func(TenantInput) TenantAssignment) (TenantStats, error) {
	var st TenantStats
	if err := s.needMemoryTenants(); err != nil {
		return st, err
	}
	// Reads first: a hook without a change takes no write lock.
	logins, err := s.memoryLogins(ctx)
	if err != nil {
		return st, err
	}
	rows, err := s.db().QueryContext(ctx, `SELECT p.id, COALESCE(d.git_root, ''), COALESCE(p.cwd, ''), COALESCE(d.git_remote_url, ''),
			CASE WHEN p.cwd IS NULL THEN p.key ELSE '' END,
			COALESCE(p.tenant, ''), COALESCE(p.tenant_source, ''), COALESCE(p.tenant_review, ''), COALESCE(p.tenant_candidates, '')
		FROM memory_projects p LEFT JOIN dirs d ON d.cwd = p.cwd WHERE p.host = '' ORDER BY p.id`)
	if err != nil {
		return st, fmt.Errorf("store: memory tenants: %w", err)
	}
	defer func() { _ = rows.Close() }()
	type change struct {
		id  int64
		val [4]string
	}
	var changes []change
	for rows.Next() {
		var id int64
		var in TenantInput
		var cur [4]string
		if err := rows.Scan(&id, &in.GitRoot, &in.Cwd, &in.GitRemoteURL, &in.MemoryKey, &cur[0], &cur[1], &cur[2], &cur[3]); err != nil {
			return st, fmt.Errorf("store: memory tenants: %w", err)
		}
		st.Checked++
		r := assignLogins(in, logins[id], assign)
		if val := [4]string{r.Tenant, r.Source, r.Reason, candidatesJSON(r.Candidates)}; val != cur {
			changes = append(changes, change{id, val})
		}
	}
	if err := rows.Err(); err != nil {
		return st, fmt.Errorf("store: memory tenants: %w", err)
	}
	_ = rows.Close()
	if len(changes) == 0 {
		return st, nil
	}
	err = s.inWriteTx(ctx, func(tx *sql.Tx) error {
		for _, c := range changes {
			if _, err := tx.ExecContext(ctx, `UPDATE memory_projects SET tenant = ?, tenant_source = ?, tenant_review = ?, tenant_candidates = ? WHERE id = ?`,
				nullStr(c.val[0]), nullStr(c.val[1]), nullStr(c.val[2]), nullStr(c.val[3]), c.id); err != nil {
				return fmt.Errorf("store: tenant of memory project %d: %w", c.id, err)
			}
		}
		return nil
	})
	if err != nil {
		return st, err
	}
	st.Changed = len(changes)
	return st, nil
}

// assignLogins resolves in once per login (once without any) and joins the
// results: the same one is the result, different ones are ambiguous.
func assignLogins(in TenantInput, logins []login, assign func(TenantInput) TenantAssignment) TenantAssignment {
	if len(logins) == 0 {
		return assign(in)
	}
	var first TenantAssignment
	var names []string
	same := true
	for i, l := range logins {
		in.AccountID, in.OrganizationID = l.account, l.org
		r := assign(in)
		if i == 0 {
			first = r
		}
		same = same && r.Tenant == first.Tenant && r.Reason == first.Reason
		if r.Tenant != "" {
			names = append(names, r.Tenant)
		}
		names = append(names, r.Candidates...)
	}
	if same {
		return first
	}
	slices.Sort(names)
	return TenantAssignment{Reason: "ambiguous", Candidates: slices.Compact(names)}
}

// memoryLogins returns the distinct logins of the sessions of every memory
// project of this machine: the top-level sessions of the harness in its
// working directory whose transcript lies in the project's directory
// (<root>/<key>), so the same project in the projects dir of another
// account does not count (#530). A project without a root takes every
// session of its working directory. Sessions without a login say nothing.
func (s *Store) memoryLogins(ctx context.Context) (map[int64][]login, error) {
	rows, err := s.db().QueryContext(ctx, `SELECT DISTINCT p.id, p.root, p.key, COALESCE(s.account_id, ''), COALESCE(s.organization_id, ''),
			CASE WHEN p.root = '' THEN '' ELSE COALESCE((SELECT src.path FROM events e JOIN sources src ON src.id = e.source_id
				WHERE e.session_id = s.id ORDER BY e.ts LIMIT 1), '') END
		FROM memory_projects p JOIN sessions s ON s.cwd = p.cwd AND s.harness = p.harness
		WHERE p.host = '' AND s.host = '' AND s.parent_id IS NULL
			AND (COALESCE(s.account_id, '') <> '' OR COALESCE(s.organization_id, '') <> '')
		ORDER BY p.id, 4, 5`)
	if err != nil {
		return nil, fmt.Errorf("store: memory logins: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]login{}
	resolved := map[string]string{}
	for rows.Next() {
		var id int64
		var root, key, source string
		var l login
		if err := rows.Scan(&id, &root, &key, &l.account, &l.org, &source); err != nil {
			return nil, fmt.Errorf("store: memory logins: %w", err)
		}
		if slices.Contains(out[id], l) {
			continue
		}
		if root != "" && !inProjectDir(source, filepath.Join(root, filepath.FromSlash(key)), resolved) {
			continue
		}
		out[id] = append(out[id], l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: memory logins: %w", err)
	}
	return out, nil
}

// inProjectDir reports whether the transcript source lies below dir, whose
// symbolic links are resolved: as recorded, or with the links of its own
// directory resolved (cached in resolved).
func inProjectDir(source, dir string, resolved map[string]string) bool {
	if source == "" {
		return false
	}
	prefix := dir + string(filepath.Separator)
	if strings.HasPrefix(source, prefix) {
		return true
	}
	d := filepath.Dir(source)
	r, ok := resolved[d]
	if !ok {
		r, _ = filepath.EvalSymlinks(d) // "" when it is gone
		resolved[d] = r
	}
	return r != "" && strings.HasPrefix(r+string(filepath.Separator), prefix)
}
