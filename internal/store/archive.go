package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// archiveVersion is the schema version that gives an archive its identity
// (archive_meta).
const archiveVersion = ArchiveVersion

// ArchiveVersion is the schema version from which an archive carries its
// identity (archive_meta, see Archive).
const ArchiveVersion = 11

// Archive is the identity of an archive in a pool of hosts: ID is random
// once per archive and stays the same in its copies and backups; Host is
// the name of the host that writes it (config key host). Both are empty
// before schema v11, Host also until a write opened with WithHost.
type Archive struct {
	ID   string `json:"id"`
	Host string `json:"host"`
}

// Archive returns the identity of the archive; the zero value on an
// archive before schema v11.
func (s *Store) Archive(ctx context.Context) (Archive, error) {
	var a Archive
	if s.Version() < archiveVersion {
		return a, nil
	}
	rows, err := s.db().QueryContext(ctx, "SELECT key, value FROM archive_meta WHERE key IN ('archive_id', 'host')")
	if err != nil {
		return a, fmt.Errorf("store: archive: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return a, fmt.Errorf("store: archive: %w", err)
		}
		switch k {
		case "archive_id":
			a.ID = v
		case "host":
			a.Host = v
		}
	}
	if err := rows.Err(); err != nil {
		return a, fmt.Errorf("store: archive: %w", err)
	}
	return a, nil
}

// recordHost stores name as the host of the archive unless it is already
// recorded; it only writes on a change, so the hooks that open the archive
// every few seconds do not take the write lock for it.
func (s *Store) recordHost(ctx context.Context, name string) error {
	var cur string
	err := s.db().QueryRowContext(ctx, "SELECT value FROM archive_meta WHERE key = 'host'").Scan(&cur)
	switch {
	case err == nil && cur == name:
		return nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("store: host: %w", err)
	}
	if _, err := s.db().ExecContext(ctx, "INSERT INTO archive_meta (key, value) VALUES ('host', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", name); err != nil {
		return fmt.Errorf("store: host: %w", err)
	}
	return nil
}

// RevisionVersion is the schema version from which an archive tracks
// changes (Revision).
const RevisionVersion = 12

// Revision is the change state of an archive (schema v12): Revision counts
// the inserted and changed rows of the tracked tables (sessions, events,
// session_meta, memory_files, memory_versions), each stamped with the
// revision of its last change in changed_rev; DeletedAt is the revision of
// the last deletion (0: none).
type Revision struct {
	Revision  int64 `json:"revision"`
	DeletedAt int64 `json:"deleted_rev"`
}

// Revision returns the change state of the archive; the zero value before
// schema v12.
func (s *Store) Revision(ctx context.Context) (Revision, error) {
	var r Revision
	if s.Version() < RevisionVersion {
		return r, nil
	}
	err := s.db().QueryRowContext(ctx, `SELECT
		(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'),
		(SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'deleted_rev')`).Scan(&r.Revision, &r.DeletedAt)
	if err != nil {
		return r, fmt.Errorf("store: revision: %w", err)
	}
	return r, nil
}

// batchRevision is the revision a write batch stamps its new events and
// meta records with: one per batch, taken on first use. One raise per
// batch instead of one per row (the INSERT trigger) saves the second write
// of every row; it is as safe, since a reader sees the batch whole or not
// at all and the revision is new.
type batchRevision struct {
	tx  *sql.Tx
	rev int64
	// used is set once a row stamped with rev was written.
	used bool
}

// stamped notes that a row with the batch's revision was written.
func (b *batchRevision) stamped() { b.used = true }

// release gives the revision back when no row of the batch was stamped
// with it: an INSERT … ON CONFLICT DO NOTHING of rows that exist takes a
// revision first and then writes nothing (a reread, a Crush session row
// emitted again). The batch holds the write lock, so nothing else took a
// revision in between.
func (b *batchRevision) release(ctx context.Context) error {
	if b.rev == 0 || b.used {
		return nil
	}
	if _, err := b.tx.ExecContext(ctx, `UPDATE archive_meta SET value = CAST(value AS INTEGER) - 1
		WHERE key = 'revision' AND CAST(value AS INTEGER) = ?`, b.rev); err != nil {
		return fmt.Errorf("store: revision: %w", err)
	}
	b.rev = 0
	return nil
}

func (b *batchRevision) get(ctx context.Context) (int64, error) {
	if b.rev == 0 {
		err := b.tx.QueryRowContext(ctx, `UPDATE archive_meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'revision'
			RETURNING CAST(value AS INTEGER)`).Scan(&b.rev)
		if err != nil {
			return 0, fmt.Errorf("store: revision: %w", err)
		}
	}
	return b.rev, nil
}
