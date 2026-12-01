package star

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // the archive, read directly for its change tracking
)

// Change tracking (total-recall schema v12, #419): the archive counts its
// changes in archive_meta.revision and stamps every inserted or changed
// row of sessions and events with the revision in changed_rev. The
// watermark keeps the revision a run loaded (archive_rev); the next
// incremental run reloads, besides the sessions with new events, every
// session with a row stamped above it, so a change without a new seq
// (reindex --actors, a git root resolved later) reaches the analytics
// database without --full. The archive is read here with SQLite itself,
// which uses the changed_rev indexes.

// revision is the change state of an archive.
type revision struct {
	// Tracked: the archive has change tracking (schema v12 or later).
	Tracked bool
	// Revision is archive_meta.revision; Deleted the revision of the
	// archive's last deletion (deleted_rev).
	Revision int64
	Deleted  int64
	// Hosted: the sessions carry the host they came from (total-recall
	// schema v13, sessions.host): a central archive of a pool.
	Hosted bool
}

// fullReason says why an incremental run must load in full: the database
// has no revision for the source (built before change tracking, or from
// the archive before its migration), the archive deleted rows since, or
// its revision went back (another copy of the archive). "" when the
// changed sessions suffice.
func (v revision) fullReason(last sql.NullInt64) string {
	switch {
	case !last.Valid:
		return "first build with change tracking"
	case v.Deleted > last.Int64:
		return "rows deleted from the archive"
	case v.Revision < last.Int64:
		return fmt.Sprintf("archive revision went back (%d, loaded %d)", v.Revision, last.Int64)
	}
	return ""
}

// openArchive opens the archive read-only, without the immutable flag: a
// live archive changes, and its WAL must be read.
func openArchive(path string) (*sql.DB, error) {
	esc := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
	return sql.Open("sqlite", "file:"+esc+"?mode=ro")
}

// readRevision reads the change state of the archive at path.
func readRevision(ctx context.Context, path string) (revision, error) {
	var v revision
	db, err := openArchive(path)
	if err != nil {
		return v, fmt.Errorf("archive revision: %w", err)
	}
	defer func() { _ = db.Close() }()
	var n, h int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info('sessions') WHERE name = 'changed_rev'").Scan(&n); err != nil {
		return v, fmt.Errorf("archive revision: %w", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info('sessions') WHERE name = 'host'").Scan(&h); err != nil {
		return v, fmt.Errorf("archive revision: %w", err)
	}
	v.Hosted = h > 0
	if n == 0 {
		return v, nil
	}
	v.Tracked = true
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'),
		(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'deleted_rev')`).Scan(&v.Revision, &v.Deleted); err != nil {
		return v, fmt.Errorf("archive revision: %w", err)
	}
	return v, nil
}

// changedSessions lists the sessions an incremental run reloads for
// changes alone (the others it reloads for their new events, seq above
// seq): those with an event stamped above rev, those whose row is stamped
// above rev, and the sessions that take values from such a row: its
// subagents (parent_id: project, login) and the sessions that point to it
// (parent_id, continued_in: archived or not). A new session is stamped
// too, so a parent archived after its subagents reaches them.
func changedSessions(ctx context.Context, db querier, rev, seq int64) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		WITH rows AS (SELECT id FROM sessions WHERE changed_rev > ?1)
		SELECT session_id FROM events WHERE changed_rev > ?1
		UNION SELECT id FROM rows
		UNION SELECT s.id FROM sessions s JOIN rows r ON r.id = s.parent_id
		UNION SELECT s.id FROM sessions s JOIN rows r ON r.id = s.continued_in
		EXCEPT SELECT session_id FROM events WHERE seq > ?2
		ORDER BY 1`, rev, seq)
	if err != nil {
		return nil, fmt.Errorf("changed sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("changed sessions: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// seedTouched writes the sessions an incremental run restages (new
// events, changed rows; readArchive) into seed_touched_session.
func seedTouched(ctx context.Context, tx *sql.Tx, ids []string) error {
	if _, err := tx.ExecContext(ctx, "CREATE OR REPLACE TABLE seed_touched_session (session_id VARCHAR PRIMARY KEY)"); err != nil {
		return fmt.Errorf("touched sessions: %w", err)
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "INSERT INTO seed_touched_session VALUES (?)", id); err != nil {
			return fmt.Errorf("touched sessions: %w", err)
		}
	}
	return nil
}

// Changes counts the sessions of the archive at path that the next build
// reloads for changed rows alone, given the revision and watermark of the
// last one; tracked is false for an archive without change tracking or a
// source without a revision (rev < 0), whose next build loads in full.
func Changes(ctx context.Context, path string, rev, seq int64) (n int, tracked bool, err error) {
	v, err := readRevision(ctx, path)
	if err != nil || !v.Tracked || rev < 0 {
		return 0, false, err
	}
	db, err := openArchive(path)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = db.Close() }()
	ids, err := changedSessions(ctx, db, rev, seq)
	return len(ids), true, err
}
