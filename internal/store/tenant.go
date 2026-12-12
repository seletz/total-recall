package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// TenantAssignment is the tenant of a session as package tenant resolves
// it (tenant.Result; store cannot import that package): the tenant and its
// source (account, rule), or, without a tenant, the review reason
// (ambiguous, no_match) and the candidates.
type TenantAssignment struct {
	Tenant, Source, Reason string
	Candidates             []string
}

// TenantVersion is the schema version that has the tenant columns.
const TenantVersion = 16

// TenantReviewKey and TenantNoneKey are the keys of DimTenant for the
// sessions on the review list and those not assigned at all; a tenant
// name never contains parentheses.
const (
	TenantReviewKey = "(review)"
	TenantNoneKey   = "(none)"
)

// needTenants refuses a tenant query on an archive before TenantVersion (a
// copy or backup opened read-only): it has no tenant columns.
func (s *Store) needTenants() error {
	if v := s.Version(); v < TenantVersion {
		return fmt.Errorf("%w (tenants need schema v%d, the archive has v%d)", ErrSchemaOutdated, TenantVersion, v)
	}
	return nil
}

// reviewSQL is the condition of a session on the review list.
func reviewSQL(alias string) string {
	return alias + ".tenant IS NULL AND " + alias + ".tenant_review IS NOT NULL"
}

// tenantCols are the tenant columns of the session aliased alias (tenant,
// tenant_source, tenant_review, tenant_candidates), NULL for an archive
// before TenantVersion (a read-only copy or backup).
func (s *Store) tenantCols(alias string) string {
	if s.Version() < TenantVersion {
		return "NULL, NULL, NULL, NULL"
	}
	return alias + ".tenant, " + alias + ".tenant_source, " + alias + ".tenant_review, " + alias + ".tenant_candidates"
}

// tenantKeyExpr is the key of DimTenant for the session aliased alias.
func (s *Store) tenantKeyExpr(alias string) string {
	if s.Version() < TenantVersion {
		return "'" + TenantNoneKey + "'"
	}
	return "COALESCE(" + alias + ".tenant, CASE WHEN " + alias + ".tenant_review IS NOT NULL THEN '" + TenantReviewKey + "' ELSE '" + TenantNoneKey + "' END)"
}

// TenantInput are the facts of a session its tenant is resolved by.
type TenantInput struct {
	ID string
	// GitRoot, Cwd and GitRemoteURL are the session's.
	GitRoot, Cwd, GitRemoteURL string
	// AccountID and OrganizationID are the session's, else its parent's
	// (a subagent's transcript carries no owner).
	AccountID, OrganizationID string
}

// TenantScope selects the sessions AssignTenants resolves; it never
// touches a manual assignment or a session a central archive received
// from another host (the host assigns those).
type TenantScope struct {
	// All resolves every session again (tenant recompute).
	All bool
	// Since: without All, the sessions not assigned yet and those changed
	// after this revision (an ingest passes the revision before it).
	Since int64
}

// TenantStats counts what AssignTenants did.
type TenantStats struct {
	// Checked sessions were resolved; Changed of them got another tenant,
	// review reason or candidates (or their first); Manual were skipped
	// for a manual assignment (only with All).
	Checked, Changed, Manual int
}

// AssignTenants resolves the tenant of the sessions in scope with assign
// and writes it where it differs from what the session has, in one
// transaction: the same assignment again writes nothing and moves no
// revision. A changed tenant stamps the session (revision triggers); a
// session that leaves a tenant or the review list gets an exit
// (tenant_exits, by trigger).
func (s *Store) AssignTenants(ctx context.Context, scope TenantScope, assign func(TenantInput) TenantAssignment) (TenantStats, error) {
	var st TenantStats
	err := s.inWriteTx(ctx, func(tx *sql.Tx) error {
		// Two indexed lookups (changed_rev, and the partial index of the
		// unassigned sessions) instead of one OR, which would scan the
		// table on every hook.
		where := `s.tenant_source IS NOT 'manual' AND s.id IN (
			SELECT id FROM sessions WHERE changed_rev > ?
			UNION SELECT id FROM sessions WHERE tenant IS NULL AND tenant_review IS NULL AND host = '')`
		args := []any{scope.Since}
		if scope.All {
			where, args = "s.tenant_source IS NOT 'manual'", nil
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE host = '' AND tenant_source = 'manual'").Scan(&st.Manual); err != nil {
				return fmt.Errorf("store: tenants: %w", err)
			}
		}
		acc, org := ownerExprs("p")
		rows, err := tx.QueryContext(ctx, `SELECT s.id, COALESCE(s.git_root, ''), COALESCE(s.cwd, ''), COALESCE(s.git_remote_url, ''),
				`+acc+`, `+org+`,
				COALESCE(s.tenant, ''), COALESCE(s.tenant_source, ''), COALESCE(s.tenant_review, ''), COALESCE(s.tenant_candidates, '')
			FROM sessions s LEFT JOIN sessions p ON p.id = s.parent_id
			WHERE s.host = '' AND `+where+` ORDER BY s.id`, args...)
		if err != nil {
			return fmt.Errorf("store: tenants: %w", err)
		}
		type change struct {
			id                  string
			name, src, rev, cnd any
		}
		var changes []change
		for rows.Next() {
			var in TenantInput
			var cur [4]string
			if err := rows.Scan(&in.ID, &in.GitRoot, &in.Cwd, &in.GitRemoteURL, &in.AccountID, &in.OrganizationID, &cur[0], &cur[1], &cur[2], &cur[3]); err != nil {
				_ = rows.Close()
				return fmt.Errorf("store: tenants: %w", err)
			}
			st.Checked++
			r := assign(in)
			cand := ""
			if len(r.Candidates) > 0 {
				b, _ := json.Marshal(r.Candidates)
				cand = string(b)
			}
			if cur == [4]string{r.Tenant, r.Source, r.Reason, cand} {
				continue
			}
			changes = append(changes, change{in.ID, nullStr(r.Tenant), nullStr(r.Source), nullStr(r.Reason), nullStr(cand)})
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: tenants: %w", err)
		}
		for _, c := range changes {
			if _, err := tx.ExecContext(ctx, `UPDATE sessions SET tenant = ?, tenant_source = ?, tenant_review = ?, tenant_candidates = ? WHERE id = ?`,
				c.name, c.src, c.rev, c.cnd, c.id); err != nil {
				return fmt.Errorf("store: tenant of %s: %w", c.id, err)
			}
		}
		st.Changed = len(changes)
		return nil
	})
	return st, err
}

// SetTenant assigns the session to the tenant by hand (tenant_source
// manual): no ingest or recompute changes it until UnsetTenant. An unknown
// session is ErrNotFound. The caller checks the name (tenant.ValidName);
// the column refuses an invalid one as well.
func (s *Store) SetTenant(ctx context.Context, id, name string) error {
	return s.setTenant(ctx, id, `UPDATE sessions SET tenant = ?, tenant_source = 'manual', tenant_review = NULL, tenant_candidates = NULL WHERE id = ?`, name, id)
}

// UnsetTenant drops the manual assignment of the session: it is unassigned
// until the next AssignTenants resolves it (the caller runs it right
// away). A session without a manual assignment is left as it is.
func (s *Store) UnsetTenant(ctx context.Context, id string) error {
	return s.setTenant(ctx, id, `UPDATE sessions SET tenant = NULL, tenant_source = NULL, tenant_review = NULL, tenant_candidates = NULL
		WHERE id = ? AND tenant_source = 'manual'`, id)
}

func (s *Store) setTenant(ctx context.Context, id, q string, args ...any) error {
	return s.inWriteTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE id = ?", id).Scan(&n); err != nil {
			return fmt.Errorf("store: tenant of %s: %w", id, err)
		}
		if n == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: tenant of %s: %w", id, err)
		}
		return nil
	})
}

// inWriteTx runs fn in a write transaction and commits when it returns
// nil; a read-only store refuses.
func (s *Store) inWriteTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if s.readOnly {
		return fmt.Errorf("store: read-only")
	}
	tx, err := s.db().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// TenantCount is the number of sessions of one tenant.
type TenantCount struct {
	Name     string
	Sessions int64
}

// TenantCounts are the sessions per tenant and of the review list.
type TenantCounts struct {
	// Tenants are the tenants with sessions, by name; never nil.
	Tenants []TenantCount
	// Review counts the sessions on the review list (tenant_review set:
	// ambiguous or no_match).
	Review int64
	// Unassigned counts the sessions neither assigned nor on the review
	// list: from before the first assignment, or received from a host
	// that assigns none. Not part of the review list.
	Unassigned int64
}

// TenantCounts counts the sessions per tenant, of the review list and not
// assigned; it only reads (OpenReadOnly is enough). Received sessions of
// a central archive count with the tenant their host gave them.
func (s *Store) TenantCounts(ctx context.Context) (TenantCounts, error) {
	out := TenantCounts{Tenants: []TenantCount{}}
	if err := s.needTenants(); err != nil {
		return out, err
	}
	rows, err := s.db().QueryContext(ctx, `SELECT tenant, count(*) FROM sessions WHERE tenant IS NOT NULL GROUP BY tenant ORDER BY tenant`)
	if err != nil {
		return out, fmt.Errorf("store: tenant counts: %w", err)
	}
	for rows.Next() {
		var c TenantCount
		if err := rows.Scan(&c.Name, &c.Sessions); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("store: tenant counts: %w", err)
		}
		out.Tenants = append(out.Tenants, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("store: tenant counts: %w", err)
	}
	err = s.db().QueryRowContext(ctx, `SELECT
			count(*) FILTER (WHERE tenant IS NULL AND tenant_review IS NOT NULL),
			count(*) FILTER (WHERE tenant IS NULL AND tenant_review IS NULL)
		FROM sessions`).Scan(&out.Review, &out.Unassigned)
	if err != nil {
		return out, fmt.Errorf("store: tenant counts: %w", err)
	}
	return out, nil
}
