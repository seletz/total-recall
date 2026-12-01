package star

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// The ETL attaches the archive to DuckDB (sqlite_scanner) for the
// staging; that scanner reads a table whole, even for "WHERE seq > X"
// (measured: as long as a scan without a filter). What a run needs to know
// before it stages, the new seq, the sessions to restage, the sessions
// without events and the unknown values of the new events, readArchive
// reads with SQLite itself, over the rowid and the indexes of the archive.

// archiveState is what a run reads from the archive before it stages.
type archiveState struct {
	// SeqTo is the highest seq of the archive: the new watermark.
	SeqTo int64
	// Touched are the sessions an incremental run restages: those with an
	// event above the watermark, and the changed ones (changedSessions).
	// Changed counts the latter alone. Both empty for a full run.
	Touched []string
	Changed int
	// WithoutEvents are the sessions of the archive without an event with
	// a time stamp: they are not loaded.
	WithoutEvents int
	// Unknown are the values of the new events outside the value sets.
	Unknown []UnknownValue
}

// readArchive reads the state of the archive at path for a run that loads
// above seqFrom; incremental runs also get the sessions to restage, with
// the changed ones when the archive tracks changes (rev; revFrom is the
// revision of the last run). One read transaction: the numbers are of one
// state of the archive.
func readArchive(ctx context.Context, path string, full bool, seqFrom int64, rev revision, revFrom int64) (archiveState, error) {
	var st archiveState
	db, err := openArchive(path)
	if err != nil {
		return st, fmt.Errorf("archive: %w", err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return st, fmt.Errorf("archive: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(max(seq), 0) FROM events").Scan(&st.SeqTo); err != nil {
		return st, fmt.Errorf("archive: %w", err)
	}
	if !full {
		if st.Touched, err = stringRows(ctx, tx, "SELECT DISTINCT session_id FROM events WHERE seq > ? AND seq <= ?", seqFrom, st.SeqTo); err != nil {
			return st, fmt.Errorf("new events: %w", err)
		}
		if rev.Tracked {
			changed, err := changedSessions(ctx, tx, revFrom, seqFrom)
			if err != nil {
				return st, err
			}
			st.Changed = len(changed)
			st.Touched = append(st.Touched, changed...)
		}
		slices.Sort(st.Touched)
		st.Touched = slices.Compact(st.Touched)
	}
	// julianday is NULL where DuckDB's TRY_CAST(ts AS TIMESTAMPTZ) is: the
	// archive writes ts as RFC 3339 in UTC.
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sessions s
		WHERE NOT EXISTS (SELECT 1 FROM events e WHERE e.session_id = s.id AND julianday(e.ts) IS NOT NULL)`).Scan(&st.WithoutEvents); err != nil {
		return st, fmt.Errorf("sessions without events: %w", err)
	}
	if st.Unknown, err = unknownValues(ctx, tx, seqFrom); err != nil {
		return st, err
	}
	return st, nil
}

// stringRows runs a query of one text column.
func stringRows(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Backlog counts the events of the archive at path above seq (status).
func Backlog(ctx context.Context, path string, seq int64) (int64, error) {
	db, err := openArchive(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	var n int64
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM events WHERE seq > ?", seq).Scan(&n)
	return n, err
}
