package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestBackupJSON: backup --json reports the copy, whether it was written,
// its size and age, and the pool copy; every key is always present.
func TestBackupJSON(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")

	raw := e.mustRun(t, "backup", "--json")
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	got := []string{}
	for k := range keys {
		got = append(got, k)
	}
	slices.Sort(got)
	want := []string{"age_seconds", "backup", "db", "duration_ms", "pool", "size_bytes", "written"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("keys %v, want %v", got, want)
	}
	b := decode[BackupJSON](t, raw)
	path := filepath.Join(e.backups, "archive-2026-10-20.db.zst")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Backup != NullString(path) || !b.Written || b.SizeBytes != fi.Size() || b.AgeSeconds != 0 || b.Pool != nil || b.DB == "" {
		t.Errorf("new backup %+v", b)
	}

	// skipped: the newest copy, not written, with its age
	e.now = e.now.Add(2 * time.Hour)
	b = decode[BackupJSON](t, e.mustRun(t, "backup", "--if-older", "24h", "--json"))
	if b.Backup != NullString(path) || b.Written || b.AgeSeconds <= 0 || b.SizeBytes != fi.Size() {
		t.Errorf("skipped backup %+v", b)
	}

	// with a pool directory: the pool copy
	pool := filepath.Join(e.dir, "pool")
	setPoolDir(t, e, pool)
	b = decode[BackupJSON](t, e.mustRun(t, "backup", "--if-older", "24h", "--json"))
	if b.Pool == nil || b.Pool.Path != filepath.Join(pool, "host-a", filepath.Base(path)) || !b.Pool.Copied || b.Pool.Removed == nil {
		t.Errorf("pool %+v", b.Pool)
	}
	b = decode[BackupJSON](t, e.mustRun(t, "backup", "--if-older", "24h", "--json"))
	if b.Pool == nil || b.Pool.Copied {
		t.Errorf("unchanged pool %+v", b.Pool)
	}

	// errors as JSON; --detach cannot report
	// Before a local copy exists, the error object has no backup fields.
	if r := e.run(t, "", "backup", "--if-older", "soon", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage ||
		strings.Contains(r.stdout, `"backup"`) || strings.Contains(r.stdout, `"written"`) {
		t.Errorf("invalid duration: %+v", r)
	}
	if r := e.run(t, "", "backup", "--detach", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage {
		t.Errorf("--detach --json: %+v", r)
	}
}

// TestBackupPoolForeignArchive: a second archive under the same host name
// (another config whose db is another archive, same pool_dir) does not
// replace the pool copy of the first: the local backup is written, the
// pool copy is refused as a conflict naming both archives, and
// --replace-pool replaces it on purpose.
func TestBackupPoolForeignArchive(t *testing.T) {
	t.Parallel()
	pool := filepath.Join(t.TempDir(), "pool")
	a, b := newTestEnv(t), newTestEnv(t)
	for _, e := range []*testEnv{a, b} {
		e.mustRun(t, "ingest", "--all")
		setPoolDir(t, e, pool)
	}
	first := decode[BackupJSON](t, a.mustRun(t, "backup", "--json"))
	if first.Pool == nil || !first.Pool.Copied {
		t.Fatalf("first archive: %+v", first.Pool)
	}

	r := b.run(t, "", "backup", "--json")
	ej := decode[ErrorJSON](t, r.stdout)
	if r.code == 0 || ej.Error.Kind != ErrKindConflict {
		t.Fatalf("second archive: exit %d, %s", r.code, r.stdout)
	}
	for _, w := range []string{first.Pool.Path, "--replace-pool", "config set host"} {
		if !strings.Contains(ej.Error.Message, w) {
			t.Errorf("message %q lacks %q", ej.Error.Message, w)
		}
	}
	local := filepath.Join(b.backups, "archive-2026-10-20.db.zst")
	if _, err := os.Stat(local); err != nil {
		t.Errorf("local backup of the second archive: %v", err)
	}
	// The error object names the local copy that was written (#422).
	if ej.Error.Backup != local || ej.Error.Written == nil || !*ej.Error.Written {
		t.Errorf("error object: backup %q, written %v; want %q, true", ej.Error.Backup, ej.Error.Written, local)
	}
	// With --if-older the local copy is the existing one, not written now.
	r = b.run(t, "", "backup", "--if-older", "24h", "--json")
	if ej := decode[ErrorJSON](t, r.stdout); ej.Error.Kind != ErrKindConflict || ej.Error.Backup != local || ej.Error.Written == nil || *ej.Error.Written {
		t.Errorf("--if-older: exit %d, %s", r.code, r.stdout)
	}
	if fi, err := os.Stat(first.Pool.Path); err != nil || fi.Size() != first.SizeBytes {
		t.Errorf("pool copy of the first archive changed: %v", err)
	}

	// text: the local backup line, then the error
	r = b.run(t, "", "backup")
	if r.code == 0 || !strings.Contains(r.stdout, "backup written: ") || !strings.Contains(r.stderr, "another machine or config uses the host name host-a") {
		t.Errorf("text: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}

	got := decode[BackupJSON](t, b.mustRun(t, "backup", "--replace-pool", "--json"))
	if got.Pool == nil || !got.Pool.Copied || !slices.Contains(got.Pool.Removed, first.Pool.Path) {
		t.Errorf("--replace-pool: %+v", got.Pool)
	}
	if r := a.run(t, "", "backup", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindConflict {
		t.Errorf("first archive after the replace: exit %d, %s", r.code, r.stdout)
	}
}

// TestBackupMissingArchive: backup on a missing archive fails with kind db
// and the same message as status, with and without --if-older (#468).
func TestBackupMissingArchive(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"status", []string{"status", "--json"}},
		{"backup", []string{"backup", "--json"}},
		{"backup --if-older", []string{"backup", "--if-older", "24h", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newTestEnv(t)
			r := e.run(t, "", tc.args...)
			if r.code == 0 {
				t.Fatalf("exit 0 on a missing archive:\n%s", r.stdout)
			}
			got := decode[ErrorJSON](t, r.stdout).Error
			if got.Kind != ErrKindDB {
				t.Errorf("kind = %q, want %q (%s)", got.Kind, ErrKindDB, got.Message)
			}
			want := "no archive at " + e.db + " (run `total-recall ingest --all` to create it)"
			if got.Message != want {
				t.Errorf("message = %q, want %q", got.Message, want)
			}
			if _, err := os.Stat(e.db); err == nil {
				t.Errorf("%s created an archive", tc.name)
			}
		})
	}
}
