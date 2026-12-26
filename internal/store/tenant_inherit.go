package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
)

// A subagent (a session with parent_id) belongs to the tenant of its
// parent (#599), whatever its own directory says: it has the parent's
// tenant, or is on the review list with it. Only a manual assignment of
// its own wins, and that one it passes on to its subagents. A session
// whose parent the archive does not hold, or whose parent is not
// assigned at all, is resolved on its own.

// tenantState are the four tenant columns of a session; "" is NULL.
type tenantState struct{ tenant, source, review, candidates string }

// assigned reports whether the session has a tenant or is on the review
// list; only then a subagent inherits it.
func (t tenantState) assigned() bool { return t.tenant != "" || t.review != "" }

// inherited is what a subagent of a session with t gets. A manual
// assignment arrives as source rule: manual marks the session it was
// made for, and only that one stays when the rules are applied again.
func (t tenantState) inherited() tenantState {
	if t.source == "manual" {
		t.source = "rule"
	}
	return t
}

// tenantMember is a session whose tenant may come from its parent.
type tenantMember struct {
	id, parentID string
	cur          tenantState
	// parent is the parent's state as stored; the zero value without one.
	parent tenantState
}

// inheritTenants gives the new state of every member, parents before
// their subagents: the parent's, else own's.
func inheritTenants(members map[string]*tenantMember, own func(id string) tenantState) map[string]tenantState {
	out := make(map[string]tenantState, len(members))
	visiting := map[string]bool{}
	var visit func(id string) tenantState
	visit = func(id string) tenantState {
		if st, ok := out[id]; ok {
			return st
		}
		m := members[id]
		parent := m.parent
		if _, ok := members[m.parentID]; ok && !visiting[m.parentID] {
			visiting[id] = true
			parent = visit(m.parentID)
			visiting[id] = false
		}
		var st tenantState
		if parent.assigned() {
			st = parent.inherited()
		} else {
			st = own(id)
		}
		out[id] = st
		return st
	}
	for _, id := range slices.Sorted(maps.Keys(members)) {
		visit(id)
	}
	return out
}

// stateCols are the tenant columns of the session aliased alias as
// strings.
func stateCols(alias string) string {
	return fmt.Sprintf("COALESCE(%[1]s.tenant, ''), COALESCE(%[1]s.tenant_source, ''), COALESCE(%[1]s.tenant_review, ''), COALESCE(%[1]s.tenant_candidates, '')", alias)
}

func writeTenant(ctx context.Context, tx *sql.Tx, id string, t tenantState) error {
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET tenant = ?, tenant_source = ?, tenant_review = ?, tenant_candidates = ? WHERE id = ?`,
		nullStr(t.tenant), nullStr(t.source), nullStr(t.review), nullStr(t.candidates), id); err != nil {
		return fmt.Errorf("store: tenant of %s: %w", id, err)
	}
	return nil
}

// propagateTenant gives the subagents of the session, and theirs, its
// state t. A manually assigned one keeps its own, as does everything
// under it.
func propagateTenant(ctx context.Context, tx *sql.Tx, id string, t tenantState, seen map[string]bool) error {
	seen[id] = true
	rows, err := tx.QueryContext(ctx, `SELECT c.id, `+stateCols("c")+` FROM sessions c JOIN sessions p ON p.id = c.parent_id
		WHERE c.parent_id = ? AND c.host = p.host AND c.tenant_source IS NOT 'manual' ORDER BY c.id`, id)
	if err != nil {
		return fmt.Errorf("store: tenant of the subagents of %s: %w", id, err)
	}
	children := map[string]tenantState{}
	for rows.Next() {
		var child string
		var cur tenantState
		if err := rows.Scan(&child, &cur.tenant, &cur.source, &cur.review, &cur.candidates); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: tenant of the subagents of %s: %w", id, err)
		}
		children[child] = cur
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: tenant of the subagents of %s: %w", id, err)
	}
	next := t.inherited()
	for _, child := range slices.Sorted(maps.Keys(children)) {
		if seen[child] {
			continue
		}
		if children[child] != next {
			if err := writeTenant(ctx, tx, child, next); err != nil {
				return err
			}
		}
		if err := propagateTenant(ctx, tx, child, next, seen); err != nil {
			return err
		}
	}
	return nil
}

// InheritStats counts what InheritTenants did.
type InheritStats struct {
	// Checked subagents have their parent in the archive; Changed of them
	// got (or with a dry run would get) its tenant; Manual keep their own
	// assignment.
	Checked, Changed, Manual int
}

// InheritTenants gives every subagent the tenant of its parent, for an
// archive written before subagents inherited it (reindex --tenants). It
// reads no config and resolves no rules: sessions without a parent stay
// as they are, as do subagents of a parent not assigned at all, manual
// assignments and sessions received from another host. A dry run only
// counts.
func (s *Store) InheritTenants(ctx context.Context, dryRun bool) (InheritStats, error) {
	var st InheritStats
	if err := s.needTenants(); err != nil {
		return st, err
	}
	err := s.inWriteTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT c.id, c.parent_id, c.tenant_source IS 'manual', `+stateCols("c")+`, `+stateCols("p")+`
			FROM sessions c JOIN sessions p ON p.id = c.parent_id WHERE c.host = '' AND p.host = ''`)
		if err != nil {
			return fmt.Errorf("store: inherit tenants: %w", err)
		}
		members := map[string]*tenantMember{}
		for rows.Next() {
			m := &tenantMember{}
			var manual bool
			if err := rows.Scan(&m.id, &m.parentID, &manual, &m.cur.tenant, &m.cur.source, &m.cur.review, &m.cur.candidates,
				&m.parent.tenant, &m.parent.source, &m.parent.review, &m.parent.candidates); err != nil {
				_ = rows.Close()
				return fmt.Errorf("store: inherit tenants: %w", err)
			}
			st.Checked++
			if manual {
				st.Manual++
				continue
			}
			members[m.id] = m
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: inherit tenants: %w", err)
		}
		next := inheritTenants(members, func(id string) tenantState { return members[id].cur })
		for _, id := range slices.Sorted(maps.Keys(members)) {
			if next[id] == members[id].cur {
				continue
			}
			st.Changed++
			if dryRun {
				continue
			}
			if err := writeTenant(ctx, tx, id, next[id]); err != nil {
				return err
			}
		}
		return nil
	})
	return st, err
}
