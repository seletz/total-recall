package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

// The ops of a change entry (/v1/changes, #526).
const (
	// OpUpsert: the session belongs to the tenant (or the review list) as
	// it is now; ChangeEntry.Session has it.
	OpUpsert = "upsert"
	// OpRemove: the session left the tenant (or the review list) at this
	// revision; ChangeEntry.Reason says why.
	OpRemove = "remove"
)

// ChangesQuery selects the changes of one tenant, or of the review list,
// after a position.
type ChangesQuery struct {
	// Tenant is the tenant; with Review the review list instead.
	Tenant string
	Review bool
	// AfterRev and AfterID are the position: the entries after
	// (AfterRev, AfterID) in the order revision, then session ID. Zero
	// reads from the beginning.
	AfterRev int64
	AfterID  string
	// Limit is the number of entries of a page; it must be positive.
	Limit int
}

// ChangeEntry is one change of a tenant.
type ChangeEntry struct {
	Op string
	// Reason is the reason of a remove (tenant_changed, deleted); empty
	// for an upsert.
	Reason string
	// Revision is the position of the entry: for an upsert the latest
	// change of the session or of one of its events, for a remove the
	// revision of the exit.
	Revision  int64
	SessionID string
	// Session is the session of an upsert, nil for a remove.
	Session *SessionInfo
}

// ChangesPage is one page of changes, read in one transaction.
type ChangesPage struct {
	Entries []ChangeEntry
	// HasMore says there are entries after the last one.
	HasMore bool
	// Revision is the archive's revision of the read, ArchiveID its ID and
	// PrunedRev the revision up to which the exits were pruned (0: never).
	Revision  int64
	ArchiveID string
	PrunedRev int64
}

// sessionRevSQL is the revision of a change of the session aliased s: its
// own stamp or the latest stamp of one of its events (new events, a
// corrected actor); session_meta does not count.
const sessionRevSQL = `MAX(COALESCE(s.changed_rev, 0), COALESCE((SELECT MAX(e.changed_rev) FROM events e WHERE e.session_id = s.id), 0))`

// Changes reads one page of the changes of a tenant or of the review list
// after the position of q, in one read transaction: the sessions that
// belong to it now (upsert, at their latest change) and the exits from it
// (remove), merged in the order revision, then session ID.
func (s *Store) Changes(ctx context.Context, q ChangesQuery) (ChangesPage, error) {
	var p ChangesPage
	if err := s.needTenants(); err != nil {
		return p, err
	}
	if q.Limit <= 0 {
		return p, fmt.Errorf("store: changes: limit %d", q.Limit)
	}
	tx, err := s.db().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'),
			(SELECT value FROM archive_meta WHERE key = 'archive_id'),
			(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'tenant_exits_pruned_rev')`).Scan(&p.Revision, &p.ArchiveID, &p.PrunedRev); err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	scope, exitScope, args := "s.tenant = ?", "x.tenant = ?", []any{q.Tenant}
	if q.Review {
		scope, exitScope, args = reviewSQL("s"), "x.tenant IS NULL", nil
	}
	after := func(rev, id string) string { return "(" + rev + " > ? OR (" + rev + " = ? AND " + id + " > ?))" }
	pos := []any{q.AfterRev, q.AfterRev, q.AfterID}
	n := q.Limit + 1
	var all []ChangeEntry
	// Upserts: the sessions of the scope at their latest change.
	rows, err := tx.QueryContext(ctx, `SELECT id, rev FROM (SELECT s.id AS id, `+sessionRevSQL+` AS rev FROM sessions s WHERE `+scope+`)
		WHERE `+after("rev", "id")+` ORDER BY rev, id LIMIT ?`, append(append(append([]any{}, args...), pos...), n)...)
	if err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	for rows.Next() {
		var e ChangeEntry
		if err := rows.Scan(&e.SessionID, &e.Revision); err != nil {
			_ = rows.Close()
			return p, fmt.Errorf("store: changes: %w", err)
		}
		e.Op = OpUpsert
		all = append(all, e)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	// Removes: the exits from the scope.
	rows, err = tx.QueryContext(ctx, `SELECT x.session_id, x.rev, x.reason FROM tenant_exits x
		WHERE `+exitScope+` AND `+after("x.rev", "x.session_id")+` ORDER BY x.rev, x.session_id LIMIT ?`,
		append(append(append([]any{}, args...), pos...), n)...)
	if err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	for rows.Next() {
		e := ChangeEntry{Op: OpRemove}
		if err := rows.Scan(&e.SessionID, &e.Revision, &e.Reason); err != nil {
			_ = rows.Close()
			return p, fmt.Errorf("store: changes: %w", err)
		}
		all = append(all, e)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return p, fmt.Errorf("store: changes: %w", err)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Revision != all[j].Revision {
			return all[i].Revision < all[j].Revision
		}
		return all[i].SessionID < all[j].SessionID
	})
	if len(all) > q.Limit {
		all, p.HasMore = all[:q.Limit], true
	}
	// The sessions of the upserts, in the same transaction.
	var ids []string
	for _, e := range all {
		if e.Op == OpUpsert {
			ids = append(ids, e.SessionID)
		}
	}
	if len(ids) > 0 {
		b, _ := jsonStrings(ids)
		list, err := s.querySessionsOn(ctx, tx, []string{"s.id IN (SELECT value FROM json_each(?))"}, []any{b}, 0)
		if err != nil {
			return p, err
		}
		byID := make(map[string]*SessionInfo, len(list))
		for i := range list {
			byID[list[i].ID] = &list[i]
		}
		for i := range all {
			if all[i].Op == OpUpsert {
				all[i].Session = byID[all[i].SessionID]
			}
		}
	}
	p.Entries = all
	return p, nil
}

// ErrPruneRevision means a prune revision below an earlier prune or above
// the archive's revision.
var ErrPruneRevision = errors.New("store: prune revision out of range")

// PruneTenantExits deletes the exits up to revision rev and records rev as
// the pruned revision: a reader whose pass began below it must read from
// the beginning (maintenance --prune-tenant-exits). rev must not be below
// an earlier prune nor above the current revision. It returns the number
// of exits deleted.
func (s *Store) PruneTenantExits(ctx context.Context, rev int64) (int64, error) {
	if err := s.needTenants(); err != nil {
		return 0, err
	}
	var n int64
	err := s.inWriteTx(ctx, func(tx *sql.Tx) error {
		var cur, pruned int64
		if err := tx.QueryRowContext(ctx, `SELECT
				(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'),
				(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'tenant_exits_pruned_rev')`).Scan(&cur, &pruned); err != nil {
			return fmt.Errorf("store: prune tenant exits: %w", err)
		}
		switch {
		case rev < pruned:
			return fmt.Errorf("%w: revision %d is below the last prune (%d)", ErrPruneRevision, rev, pruned)
		case rev > cur:
			return fmt.Errorf("%w: revision %d is above the archive's revision (%d)", ErrPruneRevision, rev, cur)
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM tenant_exits WHERE rev <= ?", rev)
		if err != nil {
			return fmt.Errorf("store: prune tenant exits: %w", err)
		}
		n, _ = res.RowsAffected()
		if _, err := tx.ExecContext(ctx, "UPDATE archive_meta SET value = ? WHERE key = 'tenant_exits_pruned_rev'", fmt.Sprint(rev)); err != nil {
			return fmt.Errorf("store: prune tenant exits: %w", err)
		}
		return nil
	})
	return n, err
}

// PruneResult reports what PruneExits did.
type PruneResult struct {
	Backup    string
	Deleted   int64
	PrunedRev int64
}

// PruneExits prunes the tenant exits of the archive at path up to rev
// (PruneTenantExits) as a maintenance run: a backup first (o.BackupDir,
// skipped when empty), then under the maintenance lock, so no hook writes
// meanwhile. It deletes change information: a reader whose pass began
// below rev must read from the beginning. o.PageSize and o.DryRun are
// ignored.
func PruneExits(ctx context.Context, path string, rev int64, o MaintainOptions) (PruneResult, error) {
	var res PruneResult
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.LockDir == "" {
		return res, fmt.Errorf("store: prune tenant exits: no lock dir")
	}
	if o.BackupDir != "" {
		st, err := Open(path, WithLogf(o.Logf))
		if err != nil {
			return res, err
		}
		p, err := st.Backup(ctx, o.BackupDir, o.Now, o.KeepDaily, o.KeepMonthly)
		_ = st.Close()
		if err != nil {
			return res, err
		}
		res.Backup = p
		o.Logf("backup written: %s", p)
	}
	release, err := lockMaintenance(o.LockDir, o.Wait)
	if err != nil {
		return res, err
	}
	defer release()
	st, err := Open(path, WithLogf(o.Logf))
	if err != nil {
		return res, err
	}
	defer func() { _ = st.Close() }()
	o.Logf("pruning the tenant exits up to revision %d", rev)
	if res.Deleted, err = st.PruneTenantExits(ctx, rev); err != nil {
		return res, err
	}
	res.PrunedRev = rev
	return res, nil
}
