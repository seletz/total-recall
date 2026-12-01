// Package pool is the pool directory of total-recall: the place where the
// hosts of a pool put their backups, so a reader (the analytics tool) finds
// every host's archive in one place without a service.
//
// Layout: one folder per host, named like the config key host, holding
// that host's newest backup under its usual name:
//
//	<pool>/<host>/archive-YYYY-MM-DD[-HHMM[-N]].db.zst
//
// Publish puts a host's newest local backup there (`backup` does it when
// [backup] pool_dir is set); Scan lists the newest copy per host; Open
// unpacks a copy into a cache and reads it with immutable=1, so the pool
// is never written by a reader and a copy needs no -wal or -shm file.
package pool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/store"
)

// Published is what Publish did.
type Published struct {
	// Path is the host's copy in the pool.
	Path string
	// Copied is false when the pool already had this copy.
	Copied bool
	// Removed are the older copies of the host that the new one replaced.
	Removed []string
}

// Guard protects a host folder of the pool from the copy of another
// archive. ArchiveID is the identity of the archive whose backups are
// published ("" before schema v11). A folder whose copy is of another
// archive (a second machine or config with the same host name) is not
// touched unless Replace is set.
type Guard struct {
	ArchiveID string
	Replace   bool
}

// ForeignCopyError means the host folder holds the copy of another
// archive; Publish left it alone.
type ForeignCopyError struct {
	// Host is the folder, Copy the copy there, CopyID its archive;
	// ArchiveID is the archive that was to be published.
	Host, Copy, CopyID, ArchiveID string
}

func (e *ForeignCopyError) Error() string {
	own := "archive " + e.ArchiveID
	if e.ArchiveID == "" {
		own = "an archive without ID (schema before v11)"
	}
	return fmt.Sprintf("%s is a copy of archive %s, not of this archive (%s): another machine or config uses the host name %s",
		e.Copy, e.CopyID, strings.TrimPrefix(own, "archive "), e.Host)
}

// MarkerName is the file in a host folder that names the archive of the
// copy there ("<copy> <size> <archive_id>"), so Publish need not unpack the
// copy to know whose it is. Readers ignore it: it is no backup name.
const MarkerName = ".archive-id"

// Publish copies the newest backup in backupDir into <pool>/<host>/ unless
// it is there already, keeping its name and modification time, and then
// removes the host's older copies there, so the pool holds one copy per
// host. The copy is written to a temporary file in the host's folder and
// renamed, so a reader never sees a partial copy under a backup name.
// loc is the time zone of the backup names. A folder holding the copy of
// another archive is left alone (ForeignCopyError) unless g.Replace.
func Publish(ctx context.Context, backupDir, pool, host string, loc *time.Location, g Guard) (Published, error) {
	var r Published
	if !config.ValidHost(host) {
		return r, fmt.Errorf("pool: host %q is no valid folder name: set host in the config", host)
	}
	src, _, err := store.LastBackup(backupDir, loc)
	if err != nil {
		return r, fmt.Errorf("pool: %w", err)
	}
	if src == "" {
		return r, fmt.Errorf("pool: no backup in %s to publish", backupDir)
	}
	fi, err := os.Stat(src)
	if err != nil {
		return r, fmt.Errorf("pool: %w", err)
	}
	dir := filepath.Join(pool, host)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return r, fmt.Errorf("pool: %w", err)
	}
	if !g.Replace {
		if err := checkOwner(ctx, dir, host, g.ArchiveID); err != nil {
			return r, err
		}
	}
	r.Path = filepath.Join(dir, filepath.Base(src))
	if have, err := os.Stat(r.Path); err != nil || have.Size() != fi.Size() {
		if err := copyFile(src, r.Path, fi.ModTime()); err != nil {
			return r, fmt.Errorf("pool: %w", err)
		}
		r.Copied = true
	}
	if err := removeOthers(dir, filepath.Base(src), &r); err != nil {
		return r, err
	}
	return r, writeMarker(dir, filepath.Base(src), fi.Size(), g.ArchiveID)
}

// checkOwner returns a ForeignCopyError when a copy in the host folder dir
// is of an archive other than id. A copy without ID (schema before v11)
// belongs to nobody: readers skip it anyway.
func checkOwner(ctx context.Context, dir, host, id string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	for _, e := range ents {
		if e.IsDir() || !store.IsBackupName(e.Name()) {
			continue
		}
		owner, err := copyOwner(ctx, dir, e.Name())
		if err != nil {
			return err
		}
		if owner != "" && owner != id {
			return &ForeignCopyError{Host: host, Copy: filepath.Join(dir, e.Name()), CopyID: owner, ArchiveID: id}
		}
	}
	return nil
}

// copyOwner is the archive ID of the copy name in dir: from the marker
// when it describes this copy, else from the copy itself, unpacked into a
// temporary directory (a copy of an older version, or one put there by
// hand).
func copyOwner(ctx context.Context, dir, name string) (string, error) {
	fi, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		return "", fmt.Errorf("pool: %w", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, MarkerName)); err == nil {
		var n, id string
		var size int64
		if k, _ := fmt.Sscanf(string(b), "%s %d %s", &n, &size, &id); k == 3 && n == name && size == fi.Size() {
			return id, nil
		}
	}
	tmp, err := os.MkdirTemp("", "total-recall-pool-*")
	if err != nil {
		return "", fmt.Errorf("pool: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	db := filepath.Join(tmp, "archive.db")
	if err := store.Restore(ctx, filepath.Join(dir, name), db, true); err != nil {
		return "", fmt.Errorf("pool: %s: %w", filepath.Join(dir, name), err)
	}
	a, _, err := Identity(ctx, db)
	if err != nil {
		return "", fmt.Errorf("pool: %s: %w", filepath.Join(dir, name), err)
	}
	return a.ID, nil
}

// writeMarker records that the copy name (size bytes) in dir is of archive
// id; without an ID it removes a marker that would name another archive.
func writeMarker(dir, name string, size int64, id string) error {
	p := filepath.Join(dir, MarkerName)
	if id == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("pool: %w", err)
		}
		return nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, fmt.Appendf(nil, "%s %d %s\n", name, size, id), 0o644); err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	return nil
}

// copyFile copies src to dst through a temporary file next to dst and
// gives it the modification time mtime (a backup named with a date only
// takes its time of day from it).
func copyFile(src, dst string, mtime time.Time) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tf, err := os.CreateTemp(filepath.Dir(dst), "archive-*.tmp")
	if err != nil {
		return err
	}
	tmp := tf.Name()
	defer func() { _ = os.Remove(tmp) }()
	_, err = io.Copy(tf, in)
	if err == nil {
		err = tf.Sync()
	}
	if cerr := tf.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	if err := os.Chtimes(tmp, mtime, mtime); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// removeOthers deletes the backup copies in dir other than keep.
func removeOthers(dir, keep string, r *Published) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	for _, e := range ents {
		if e.IsDir() || e.Name() == keep || !store.IsBackupName(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("pool: %w", err)
		}
		r.Removed = append(r.Removed, p)
	}
	return nil
}

// Entry is a host's newest copy in the pool.
type Entry struct {
	Host string
	Path string
	// At is when the copy was made (see store.LastBackup), Size its size
	// in bytes.
	At   time.Time
	Size int64
}

// Scan returns the newest copy of every host folder in pool, by host
// name. Folders whose name is no valid host (hidden ones, for example)
// and folders without a copy are left out; a missing pool is an error.
func Scan(pool string, loc *time.Location) ([]Entry, error) {
	ents, err := os.ReadDir(pool)
	if err != nil {
		return nil, fmt.Errorf("pool: %w", err)
	}
	var out []Entry
	for _, e := range ents {
		if !e.IsDir() || !config.ValidHost(e.Name()) {
			continue
		}
		p, at, err := store.LastBackup(filepath.Join(pool, e.Name()), loc)
		if err != nil {
			return nil, fmt.Errorf("pool: %w", err)
		}
		if p == "" {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("pool: %w", err)
		}
		out = append(out, Entry{Host: e.Name(), Path: p, At: at, Size: fi.Size()})
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Host, b.Host) })
	return out, nil
}

// Archive is a pool copy unpacked into the cache.
type Archive struct {
	Entry
	// Path is the unpacked database in the cache (Entry.Path is the copy
	// in the pool).
	Path string
	// Unpacked is false when the cache already held this copy.
	Unpacked bool
	// Archive is the identity the archive recorded; SchemaVersion its
	// schema.
	Archive       store.Archive
	SchemaVersion int
}

// URI is the SQLite URI to read the cached database: read-only and
// immutable, so SQLite takes no locks and writes no -wal or -shm file.
func (a Archive) URI() string { return ReadURI(a.Path) }

// ReadURI is the SQLite URI that reads the database at path read-only and
// immutable.
func ReadURI(path string) string {
	esc := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
	return "file:" + esc + "?mode=ro&immutable=1"
}

// Open unpacks e into <cache>/<host>/ (store.Restore checks the database
// on the way) unless the cache holds it already, removes the host's older
// unpacked copies and reads the identity of the archive. A cached copy is
// known by a stamp file with the name, size and time of the pool copy.
func Open(ctx context.Context, e Entry, cache string) (Archive, error) {
	a := Archive{Entry: e}
	dir := filepath.Join(cache, e.Host)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return a, fmt.Errorf("pool: %w", err)
	}
	base := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(e.Path), ".zst"), ".gz")
	a.Path = filepath.Join(dir, base)
	stamp := stampOf(e)
	if b, err := os.ReadFile(a.Path + ".src"); err != nil || string(b) != stamp {
		if err := store.Restore(ctx, e.Path, a.Path, true); err != nil {
			return a, fmt.Errorf("pool: %s: %w", e.Host, err)
		}
		if err := os.WriteFile(a.Path+".src", []byte(stamp), 0o644); err != nil {
			return a, fmt.Errorf("pool: %w", err)
		}
		a.Unpacked = true
	}
	if err := cleanCache(dir, base); err != nil {
		return a, err
	}
	var err error
	a.Archive, a.SchemaVersion, err = Identity(ctx, a.Path)
	if err != nil {
		return a, fmt.Errorf("pool: %s: %w", e.Host, err)
	}
	return a, nil
}

// stampOf is the stamp file of a cached copy of e: the name, size and
// time of the pool copy.
func stampOf(e Entry) string {
	return fmt.Sprintf("%s %d %d\n", filepath.Base(e.Path), e.Size, e.At.UnixNano())
}

// Newer reports whether the pool folder of the host whose cached copy is
// at path (Open: <cache>/<host>/) has a copy other than the cached one,
// and returns that copy, without unpacking it: status and the TUI see a
// new backup in the pool before build --pool loads it. A path without a
// stamp is no cached pool copy; an empty pool, a pool without the host's
// folder or a folder without a copy has nothing newer. loc is the time
// zone of the build (as in Scan): it orders the copies.
func Newer(path, pool string, loc *time.Location) (Entry, bool, error) {
	b, err := os.ReadFile(path + ".src")
	if errors.Is(err, fs.ErrNotExist) || pool == "" {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("pool: %w", err)
	}
	host := filepath.Base(filepath.Dir(path))
	p, at, err := store.LastBackup(filepath.Join(pool, host), loc)
	if errors.Is(err, fs.ErrNotExist) || p == "" {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("pool: %w", err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		return Entry{}, false, fmt.Errorf("pool: %w", err)
	}
	e := Entry{Host: host, Path: p, At: at, Size: fi.Size()}
	if string(b) == stampOf(e) {
		return Entry{}, false, nil
	}
	return e, true, nil
}

// cleanCache removes everything in a host's cache folder but the database
// keep and its stamp.
func cleanCache(dir, keep string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	for _, e := range ents {
		if n := e.Name(); n == keep || n == keep+".src" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("pool: %w", err)
		}
	}
	return nil
}

// Identity reads the schema version and archive_meta of the database at
// path, read-only and immutable (ReadURI); an archive before schema v11
// has none.
func Identity(ctx context.Context, path string) (store.Archive, int, error) {
	var a store.Archive
	db, err := sql.Open("sqlite", ReadURI(path))
	if err != nil {
		return a, 0, err
	}
	defer func() { _ = db.Close() }()
	var v int
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_version").Scan(&v); err != nil {
		return a, 0, fmt.Errorf("schema version: %w", err)
	}
	if v < store.ArchiveVersion {
		return a, v, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT key, value FROM archive_meta WHERE key IN ('archive_id', 'host')")
	if err != nil {
		return a, v, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k, val string
		if err := rows.Scan(&k, &val); err != nil {
			return a, v, err
		}
		if k == "archive_id" {
			a.ID = val
		} else {
			a.Host = val
		}
	}
	return a, v, rows.Err()
}

// Counts returns the number of sessions and events of the cached archive.
func Counts(ctx context.Context, a Archive) (sessions, events int, err error) {
	db, err := sql.Open("sqlite", a.URI())
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = db.Close() }()
	err = db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM sessions), (SELECT count(*) FROM events)").Scan(&sessions, &events)
	if err != nil {
		return 0, 0, fmt.Errorf("pool: %s: %w", a.Host, err)
	}
	return sessions, events, nil
}
