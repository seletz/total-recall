package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	if r := e.run(t, "", "backup", "--if-older", "soon", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage {
		t.Errorf("invalid duration: %+v", r)
	}
	if r := e.run(t, "", "backup", "--detach", "--json"); r.code == 0 || decode[ErrorJSON](t, r.stdout).Error.Kind != ErrKindUsage {
		t.Errorf("--detach --json: %+v", r)
	}
}
