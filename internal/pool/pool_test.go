package pool

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

var ctx = context.Background()

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// backup writes a real backup of a small archive of host into dir at now
// and returns its path.
func backup(t *testing.T, dir, host string, now time.Time) string {
	t.Helper()
	p, _ := backupOf(t, dir, host, now)
	return p
}

// archiveOf opens a new archive of host; backups of it share its ID.
func archiveOf(t *testing.T, host string) (*store.Store, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "archive.db"), store.WithHost(host))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a, err := st.Archive(ctx)
	if err != nil || a.ID == "" {
		t.Fatalf("archive id %q: %v", a.ID, err)
	}
	return st, a.ID
}

// backupAt writes a backup of st into dir at now.
func backupAt(t *testing.T, st *store.Store, dir string, now time.Time) string {
	t.Helper()
	p, err := st.Backup(ctx, dir, now, 7, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// backupOf writes a backup of a new archive of host into dir at now and
// returns its path and the archive ID.
func backupOf(t *testing.T, dir, host string, now time.Time) (string, string) {
	t.Helper()
	st, id := archiveOf(t, host)
	return backupAt(t, st, dir, now), id
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// TestPublish: the newest backup goes into <pool>/<host>/ under its own
// name with its time kept; a second run with nothing new copies nothing;
// a newer backup replaces the older copy, so the pool holds one per host;
// files that are no backup stay.
func TestPublish(t *testing.T) {
	local, pool := t.TempDir(), t.TempDir()
	day1 := time.Date(2026, 11, 2, 18, 0, 0, 0, berlin)
	st, id := archiveOf(t, "host-a")
	g := Guard{ArchiveID: id}
	b1 := backupAt(t, st, local, day1)
	if err := os.MkdirAll(filepath.Join(pool, "host-a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pool, "host-a", "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := Publish(ctx, local, pool, "host-a", berlin, g)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(pool, "host-a", filepath.Base(b1))
	if r.Path != want || !r.Copied || len(r.Removed) != 0 {
		t.Fatalf("first publish = %+v, want a copy at %s", r, want)
	}
	if p, at, _ := store.LastBackup(filepath.Join(pool, "host-a"), berlin); p != want || !at.Equal(lastAt(t, local)) {
		t.Errorf("pool newest = %s at %s, want %s at the time of the local copy", p, at, want)
	}
	if r, err := Publish(ctx, local, pool, "host-a", berlin, g); err != nil || r.Copied || r.Path != want {
		t.Errorf("second publish = %+v (%v), want no copy", r, err)
	}

	b2 := backupAt(t, st, local, day1.Add(24*time.Hour))
	r, err = Publish(ctx, local, pool, "host-a", berlin, g)
	if err != nil {
		t.Fatal(err)
	}
	if r.Path != filepath.Join(pool, "host-a", filepath.Base(b2)) || !r.Copied || !slices.Equal(r.Removed, []string{want}) {
		t.Errorf("newer publish = %+v", r)
	}
	if got := names(t, filepath.Join(pool, "host-a")); !slices.Equal(got, []string{MarkerName, "README", filepath.Base(b2)}) {
		t.Errorf("pool/host-a = %v", got)
	}
}

func lastAt(t *testing.T, dir string) time.Time {
	t.Helper()
	_, at, err := store.LastBackup(dir, berlin)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// TestPublishErrors: nothing to publish without a local backup or a host,
// and a host that is no valid folder name is refused.
func TestPublishErrors(t *testing.T) {
	local, pool := t.TempDir(), t.TempDir()
	for _, tc := range []struct {
		name, host, want string
		backup           bool
	}{
		{"no backup", "host-a", "no backup", false},
		{"no host", "", "host", true},
		{"bad host", "../x", "host", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(local, tc.name)
			if tc.backup {
				backup(t, dir, "host-a", time.Date(2026, 11, 2, 18, 0, 0, 0, berlin))
			}
			if _, err := Publish(ctx, dir, pool, tc.host, berlin, Guard{}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one about %q", err, tc.want)
			}
		})
	}
	if got := names(t, pool); len(got) != 0 {
		t.Errorf("pool written: %v", got)
	}
}

// TestScan: every host folder with a backup is an entry with its newest
// copy; folders without one, files, temporary copies and names that are
// no host are left out.
func TestScan(t *testing.T) {
	pool := t.TempDir()
	day := time.Date(2026, 11, 2, 18, 0, 0, 0, berlin)
	backup(t, filepath.Join(pool, "host-a"), "host-a", day)
	newest := backup(t, filepath.Join(pool, "host-a"), "host-a", day.Add(time.Hour))
	b := backup(t, filepath.Join(pool, "host-b"), "host-b", day)
	for _, d := range []string{"empty", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(pool, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	backup(t, filepath.Join(pool, ".hidden"), "x", day)
	if err := os.WriteFile(filepath.Join(pool, "host-b", "archive-x.tmp"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pool, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Scan(pool, berlin)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Host != "host-a" || got[0].Path != newest || got[1].Host != "host-b" || got[1].Path != b {
		t.Fatalf("Scan = %+v", got)
	}
	if got[0].Size <= 0 || got[0].At.IsZero() {
		t.Errorf("entry without size or time: %+v", got[0])
	}
	if got, err := Scan(filepath.Join(pool, "missing"), berlin); err == nil || got != nil {
		t.Errorf("Scan of a missing pool = %v, %v; want an error", got, err)
	}
}

// TestOpen: a pool copy is unpacked once into the cache and read with
// immutable=1, without writing next to it; an unchanged copy reuses the
// cache, a newer one replaces it. The pool directory is never written.
func TestOpen(t *testing.T) {
	pool, cache := t.TempDir(), t.TempDir()
	day := time.Date(2026, 11, 2, 18, 0, 0, 0, berlin)
	backup(t, filepath.Join(pool, "host-a"), "host-a", day)
	if err := os.Chmod(filepath.Join(pool, "host-a"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(pool, "host-a"), 0o755) })
	entries, err := Scan(pool, berlin)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Open(ctx, entries[0], cache)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.Path, filepath.Join(cache, "host-a")+string(filepath.Separator)) || !a.Unpacked {
		t.Fatalf("Open = %+v", a)
	}
	if a.Archive.Host != "host-a" || len(a.Archive.ID) != 32 || a.SchemaVersion != store.LatestSchemaVersion() {
		t.Errorf("identity = %+v, schema %d", a.Archive, a.SchemaVersion)
	}
	for _, sfx := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(a.Path + sfx); err == nil {
			t.Errorf("%s written next to the cached copy", sfx)
		}
	}
	if !strings.HasPrefix(a.URI(), "file:") || !strings.Contains(a.URI(), "immutable=1") || !strings.Contains(a.URI(), "mode=ro") {
		t.Errorf("URI = %s", a.URI())
	}
	again, err := Open(ctx, entries[0], cache)
	if err != nil || again.Unpacked || again.Path != a.Path {
		t.Errorf("second Open = %+v (%v), want the cached copy", again, err)
	}
	if err := os.Chmod(filepath.Join(pool, "host-a"), 0o755); err != nil {
		t.Fatal(err)
	}
	backup(t, filepath.Join(pool, "host-a"), "host-a", day.Add(24*time.Hour))
	entries, err = Scan(pool, berlin)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := Open(ctx, entries[0], cache)
	if err != nil || !newer.Unpacked || newer.Path == a.Path {
		t.Fatalf("Open of a newer copy = %+v (%v)", newer, err)
	}
	if _, err := os.Stat(a.Path); err == nil {
		t.Errorf("old cached copy %s left behind", a.Path)
	}
}

// TestPublishForeignArchive: a host folder whose copy is of another archive
// (another archive_id: a second machine or config with the same host name)
// is not replaced; Guard.Replace replaces it on purpose. The owner of a
// copy comes from the marker Publish writes, and without one (a copy of an
// older version) from the copy itself.
func TestPublishForeignArchive(t *testing.T) {
	pool := t.TempDir()
	day := time.Date(2026, 11, 2, 18, 0, 0, 0, berlin)
	dirA, dirB := t.TempDir(), t.TempDir()
	a1, idA := backupOf(t, dirA, "host-a", day)
	_, idB := backupOf(t, dirB, "host-a", day.Add(24*time.Hour))
	folder := filepath.Join(pool, "host-a")
	copyA := filepath.Join(folder, filepath.Base(a1))

	if _, err := Publish(ctx, dirA, pool, "host-a", berlin, Guard{ArchiveID: idA}); err != nil {
		t.Fatal(err)
	}
	foreign := func(t *testing.T, err error, copyPath, copyID, own string) {
		t.Helper()
		var fe *ForeignCopyError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, want a ForeignCopyError", err)
		}
		if fe.Copy != copyPath || fe.CopyID != copyID || fe.ArchiveID != own || fe.Host != "host-a" {
			t.Errorf("ForeignCopyError %+v, want copy %s of %s, own %s", fe, copyPath, copyID, own)
		}
		for _, w := range []string{copyID, own, "host-a"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("message %q lacks %q", err, w)
			}
		}
	}

	// another archive under the same host name: refused, the pool stays
	_, err := Publish(ctx, dirB, pool, "host-a", berlin, Guard{ArchiveID: idB})
	foreign(t, err, copyA, idA, idB)
	if got := backups(t, folder); !slices.Equal(got, []string{filepath.Base(a1)}) {
		t.Errorf("pool/host-a after the refusal = %v", got)
	}

	// the same without the marker (a copy published by an older version)
	if err := os.Remove(filepath.Join(folder, MarkerName)); err != nil {
		t.Fatal(err)
	}
	_, err = Publish(ctx, dirB, pool, "host-a", berlin, Guard{ArchiveID: idB})
	foreign(t, err, copyA, idA, idB)
	// its own archive is still welcome, and gets the marker back
	if _, err := Publish(ctx, dirA, pool, "host-a", berlin, Guard{ArchiveID: idA}); err != nil {
		t.Fatalf("own archive without marker: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, MarkerName)); err != nil || !strings.Contains(string(b), idA) {
		t.Errorf("marker %q (%v), want archive %s", b, err, idA)
	}

	// an archive without ID (schema before v11) cannot claim the folder
	_, err = Publish(ctx, dirB, pool, "host-a", berlin, Guard{})
	foreign(t, err, copyA, idA, "")

	// on purpose: replaced, and the folder belongs to B now
	r, err := Publish(ctx, dirB, pool, "host-a", berlin, Guard{ArchiveID: idB, Replace: true})
	if err != nil || !r.Copied || !slices.Equal(r.Removed, []string{copyA}) {
		t.Fatalf("replace = %+v (%v)", r, err)
	}
	_, err = Publish(ctx, dirA, pool, "host-a", berlin, Guard{ArchiveID: idA})
	foreign(t, err, r.Path, idB, idA)
}

// backups lists the backup copies in dir.
func backups(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, n := range names(t, dir) {
		if store.IsBackupName(n) {
			out = append(out, n)
		}
	}
	return out
}

// TestNewer: a cached copy knows when its host's pool folder has a newer
// copy, without unpacking it; two copies one after the other.
func TestNewer(t *testing.T) {
	pool, cache := t.TempDir(), t.TempDir()
	day := time.Date(2026, 11, 2, 14, 47, 0, 0, berlin)
	st, _ := archiveOf(t, "host-a")
	backupAt(t, st, filepath.Join(pool, "host-a"), day)
	entries, err := Scan(pool, berlin)
	if err != nil {
		t.Fatal(err)
	}
	first, err := Open(ctx, entries[0], cache)
	if err != nil {
		t.Fatal(err)
	}
	second := backupAt(t, st, filepath.Join(pool, "host-a"), day.Add(time.Minute))
	plain := filepath.Join(t.TempDir(), "archive.db")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		path     string
		pool     string
		want     bool
		wantPath string
	}{
		{"newer copy in the pool", first.Path, pool, true, second},
		{"no pool directory", first.Path, "", false, ""},
		{"pool without the host", first.Path, t.TempDir(), false, ""},
		{"archive not from the pool", plain, pool, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok, err := Newer(tt.path, tt.pool, berlin)
			if err != nil {
				t.Fatal(err)
			}
			if ok != tt.want || e.Path != tt.wantPath {
				t.Errorf("Newer = %+v, %v; want %v, %q", e, ok, tt.want, tt.wantPath)
			}
		})
	}

	// Once the newer copy is unpacked, the cache is current again.
	entries, err = Scan(pool, berlin)
	if err != nil {
		t.Fatal(err)
	}
	now, err := Open(ctx, entries[0], cache)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok, err := Newer(now.Path, pool, berlin); err != nil || ok {
		t.Errorf("Newer after unpacking = %+v, %v, %v; want current", e, ok, err)
	}
}
