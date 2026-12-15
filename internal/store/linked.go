package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// This file merges rows of sources that are the same file under two paths
// (#558, `maintenance --merge-linked-sources`). Which rows those are is
// decided by ingest.LinkedSources; the store only moves what hangs on them.

// SourceMerge moves everything read from the source From to the source To,
// both paths of this machine's sources, and removes the row of From.
type SourceMerge struct{ From, To string }

// MergeResult counts what MergeSources moved.
type MergeResult struct {
	Sources int   // rows of sources removed
	Events  int64 // events moved to the canonical row
	Meta    int64 // meta records moved to the canonical row
}

// SourceRecord is the place of an event or a meta record in its source.
type SourceRecord struct {
	ID     string
	Offset int64
	Meta   bool // a meta record, else an event
}

// Sources returns this machine's sources of a harness with their read
// state, in the order they were first read.
func (s *Store) Sources(ctx context.Context, harness string) ([]SourceState, error) {
	rows, err := s.db().QueryContext(ctx, `SELECT path, harness, size, mtime, "offset", ingested_at
		FROM sources WHERE host = '' AND harness = ? ORDER BY id`, harness)
	if err != nil {
		return nil, fmt.Errorf("store: sources of %s: %w", harness, err)
	}
	defer func() { _ = rows.Close() }()
	var out []SourceState
	for rows.Next() {
		var src SourceState
		var mtime, at sql.NullString
		if err := rows.Scan(&src.Path, &src.Harness, &src.Size, &mtime, &src.Offset, &at); err != nil {
			return nil, fmt.Errorf("store: sources of %s: %w", harness, err)
		}
		src.MTime, src.IngestedAt = parseTime(mtime), parseTime(at)
		out = append(out, src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: sources of %s: %w", harness, err)
	}
	return out, nil
}

// SourceRecords returns the events and meta records read from this
// machine's sources at paths, by path; a path without any is missing. It
// scans the tables once for all paths (source_id has no index).
func (s *Store) SourceRecords(ctx context.Context, paths []string) (map[string][]SourceRecord, error) {
	out := map[string][]SourceRecord{}
	byID := map[int64]string{}
	var ids []string
	for _, p := range paths {
		var id int64
		err := s.db().QueryRowContext(ctx, `SELECT id FROM sources WHERE host = '' AND path = ?`, p).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("store: source records: %w", err)
		}
		byID[id] = p
		ids = append(ids, fmt.Sprint(id))
	}
	if len(ids) == 0 {
		return out, nil
	}
	in := strings.Join(ids, ",")
	rows, err := s.db().QueryContext(ctx, `SELECT source_id, id, source_offset, 0 FROM events WHERE source_id IN (`+in+`)
		UNION ALL SELECT source_id, id, source_offset, 1 FROM session_meta WHERE source_id IN (`+in+`)`)
	if err != nil {
		return nil, fmt.Errorf("store: source records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var src int64
		var r SourceRecord
		var off sql.NullInt64
		if err := rows.Scan(&src, &r.ID, &off, &r.Meta); err != nil {
			return nil, fmt.Errorf("store: source records: %w", err)
		}
		r.Offset = off.Int64
		out[byID[src]] = append(out[byID[src]], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: source records: %w", err)
	}
	return out, nil
}

// MergeSources applies merges in one transaction: the events and meta
// records of From hang on To afterwards, nothing else of them changes; To
// keeps the read state (offset, size, mtime) of the row that was read
// further and the later ingest time; the row of From is deleted. The moved
// rows share one new revision. It fails, changing nothing, when a path is
// not a source of this machine or a row still refers to a removed one.
func (s *Store) MergeSources(ctx context.Context, merges []SourceMerge) (MergeResult, error) {
	var res MergeResult
	if s.readOnly {
		return res, errors.New("store: read-only")
	}
	if len(merges) == 0 {
		return res, nil
	}
	tx, err := s.db().BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	target := map[int64]int64{}
	removed := make([]string, 0, len(merges))
	var cases strings.Builder
	for _, m := range merges {
		var from, to int64
		for _, p := range []struct {
			path string
			id   *int64
		}{{m.From, &from}, {m.To, &to}} {
			if err := tx.QueryRowContext(ctx, `SELECT id FROM sources WHERE host = '' AND path = ?`, p.path).Scan(p.id); err != nil {
				return MergeResult{}, fmt.Errorf("store: merge source %s: %w", p.path, err)
			}
		}
		if _, ok := target[from]; ok || from == to {
			return MergeResult{}, fmt.Errorf("store: merge source %s: merged twice or with itself", m.From)
		}
		target[from] = to
		removed = append(removed, fmt.Sprint(from))
		fmt.Fprintf(&cases, " WHEN %d THEN %d", from, to)
		if _, err := tx.ExecContext(ctx, `UPDATE sources SET
				size = CASE WHEN o."offset" > sources."offset" THEN o.size ELSE sources.size END,
				mtime = CASE WHEN o."offset" > sources."offset" THEN o.mtime ELSE sources.mtime END,
				"offset" = max(sources."offset", o."offset"),
				ingested_at = max(COALESCE(sources.ingested_at, o.ingested_at), COALESCE(o.ingested_at, sources.ingested_at))
			FROM (SELECT size, mtime, "offset", ingested_at FROM sources WHERE id = ?) AS o WHERE sources.id = ?`, from, to); err != nil {
			return MergeResult{}, fmt.Errorf("store: merge source %s: %w", m.From, err)
		}
	}
	for _, to := range target {
		if _, ok := target[to]; ok {
			return MergeResult{}, errors.New("store: merge sources: the target of a merge is merged itself")
		}
	}

	// One scan per table for all merges: source_id has no index. The rows
	// bring their revision, so the triggers do not take one for each.
	in := strings.Join(removed, ",")
	rev := &batchRevision{tx: tx}
	stamp, err := rev.get(ctx)
	if err != nil {
		return MergeResult{}, err
	}
	for _, t := range []struct {
		table string
		n     *int64
	}{{"events", &res.Events}, {"session_meta", &res.Meta}} {
		r, err := tx.ExecContext(ctx, `UPDATE `+t.table+` SET source_id = CASE source_id`+cases.String()+` END, changed_rev = ?
			WHERE source_id IN (`+in+`)`, stamp)
		if err != nil {
			return MergeResult{}, fmt.Errorf("store: merge sources: %s: %w", t.table, err)
		}
		if *t.n, err = r.RowsAffected(); err != nil {
			return MergeResult{}, fmt.Errorf("store: merge sources: %s: %w", t.table, err)
		}
		if *t.n > 0 {
			rev.stamped()
		}
	}
	if err := rev.release(ctx); err != nil {
		return MergeResult{}, err
	}
	// The foreign keys refuse to delete a row something still refers to.
	if _, err := tx.ExecContext(ctx, `DELETE FROM sources WHERE id IN (`+in+`)`); err != nil {
		return MergeResult{}, fmt.Errorf("store: merge sources: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return MergeResult{}, fmt.Errorf("store: commit: %w", err)
	}
	res.Sources = len(merges)
	return res, nil
}

// LockedStep runs step on the archive at path as a maintenance step: after
// a backup (o.BackupDir, as Maintain) and under the exclusive maintenance
// lock, so no hook writes meanwhile. backup is the copy written, also when
// step fails.
func LockedStep(ctx context.Context, path string, o MaintainOptions, step func(*Store) error) (backup string, err error) {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.LockDir == "" {
		return "", errors.New("store: maintenance: no lock dir")
	}
	if o.BackupDir != "" {
		st, err := Open(path, WithLogf(o.Logf))
		if err != nil {
			return "", err
		}
		backup, err = st.Backup(ctx, o.BackupDir, o.Now, o.KeepDaily, o.KeepMonthly)
		_ = st.Close()
		if err != nil {
			return "", err
		}
		o.Logf("backup written: %s", backup)
	}
	release, err := lockMaintenance(o.LockDir, o.Wait)
	if err != nil {
		return backup, err
	}
	defer release()
	st, err := Open(path, WithLogf(o.Logf))
	if err != nil {
		return backup, err
	}
	defer func() { _ = st.Close() }()
	return backup, step(st)
}
