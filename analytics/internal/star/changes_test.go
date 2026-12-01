package star

import (
	"path/filepath"
	"testing"
)

// TestIncrementalSeesChanges changes an archive between two runs without a
// new seq: the incremental run must end where a full load of the changed
// archive ends, by reloading the changed sessions or, where it cannot
// know what changed, by loading in full with the reason.
func TestIncrementalSeesChanges(t *testing.T) {
	// a human session of the demo archive with more than one event
	const pick = `(SELECT session_id FROM events WHERE actor = 'human' GROUP BY session_id HAVING count(*) > 1 ORDER BY session_id LIMIT 1)`
	for _, c := range []struct {
		name    string
		change  []string
		mode    string
		reason  string
		changed int
	}{
		{name: "nothing changed", mode: "incremental"},
		{name: "actors (reindex --actors)", change: []string{
			"UPDATE events SET actor = 'peer' WHERE actor = 'human' AND session_id = " + pick,
		}, mode: "incremental", changed: 1},
		{name: "git root and remote of a session (ingest --regit)", change: []string{
			"UPDATE sessions SET git_root = '/elsewhere', git_remote_url = 'https://example.org/other.git' WHERE id = " + pick,
		}, mode: "incremental", changed: 3}, // the session and its two subagents, which take its project
		{name: "tokens of two sessions", change: []string{
			"UPDATE events SET tokens_in = coalesce(tokens_in, 0) + 1000 WHERE seq IN (SELECT min(seq) FROM events WHERE actor = 'agent' GROUP BY session_id ORDER BY 1 LIMIT 2)",
		}, mode: "incremental", changed: 2},
		{name: "rows deleted", change: []string{
			"DELETE FROM events WHERE seq = (SELECT min(seq) FROM events WHERE actor = 'agent')",
		}, mode: "full", reason: "rows deleted from the archive"},
	} {
		t.Run(c.name, func(t *testing.T) {
			archive := demoCopy(t)
			db := openDuck(t, filepath.Join(t.TempDir(), "inc.duckdb"))
			first := mustRun(t, db, opts(t, archive))
			if first.RevTo == 0 {
				t.Fatalf("first run %+v: no archive revision", first)
			}
			execSQLite(t, archive, c.change...)
			r := mustRun(t, db, opts(t, archive))
			if r.Mode != c.mode || r.Reason != c.reason || r.Changed != c.changed || (r.Mode == "incremental" && r.NewEvents != 0) {
				t.Errorf("run after the change: mode %s (%q), %d changed, %d new events; want %s (%q), %d changed, 0 new",
					r.Mode, r.Reason, r.Changed, r.NewEvents, c.mode, c.reason, c.changed)
			}
			if c.mode == "incremental" && (r.RevFrom != first.RevTo || r.RevTo < r.RevFrom) {
				t.Errorf("revisions %d..%d, want from %d", r.RevFrom, r.RevTo, first.RevTo)
			}
			full := openDuck(t, filepath.Join(t.TempDir(), "full.duckdb"))
			mustRun(t, full, opts(t, archive))
			compareSnapshots(t, "incremental after the change vs full", snapshot(t, full), snapshot(t, db))
			// The next run has nothing to do.
			if again := mustRun(t, db, opts(t, archive)); again.Mode != "incremental" || again.Changed != 0 || again.Events != 0 {
				t.Errorf("run after that = %+v, want incremental with nothing staged", again)
			}
		})
	}
}

// TestChangeTrackingStarts: a database whose watermark has no revision
// (built before change tracking, or from the archive before its
// migration) loads the tracked archive in full once, then incrementally.
func TestChangeTrackingStarts(t *testing.T) {
	archive := demoCopy(t)
	db := openDuck(t, filepath.Join(t.TempDir(), "a.duckdb"))
	mustRun(t, db, opts(t, archive))
	if _, err := db.Exec("UPDATE etl_watermark SET archive_rev = NULL"); err != nil {
		t.Fatal(err)
	}
	if r := mustRun(t, db, opts(t, archive)); r.Mode != "full" || r.Reason != "first build with change tracking" {
		t.Errorf("run without a revision = mode %s (%q)", r.Mode, r.Reason)
	}
	if r := mustRun(t, db, opts(t, archive)); r.Mode != "incremental" || r.Reason != "" {
		t.Errorf("next run = mode %s (%q)", r.Mode, r.Reason)
	}
	// An archive whose revision went back (an older copy restored): full.
	if _, err := db.Exec("UPDATE etl_watermark SET archive_rev = archive_rev + 5"); err != nil {
		t.Fatal(err)
	}
	if r := mustRun(t, db, opts(t, archive)); r.Mode != "full" || r.Reason == "" {
		t.Errorf("run with a revision ahead of the archive = mode %s (%q)", r.Mode, r.Reason)
	}
}

// TestUntrackedArchive: an archive without change tracking (before schema
// v12) loads incrementally as before, by seq alone, with no revision.
func TestUntrackedArchive(t *testing.T) {
	archive := demoCopy(t)
	var drop []string
	for _, tb := range []string{"sessions", "events", "session_meta", "memory_files", "memory_versions"} {
		drop = append(drop, "DROP TRIGGER "+tb+"_revision_ai", "DROP TRIGGER "+tb+"_revision_au", "DROP TRIGGER "+tb+"_revision_ad",
			"DROP INDEX "+tb+"_changed_rev", "ALTER TABLE "+tb+" DROP COLUMN changed_rev")
	}
	execSQLite(t, archive, append(drop, "DELETE FROM archive_meta WHERE key IN ('revision', 'deleted_rev')")...)
	db := openDuck(t, filepath.Join(t.TempDir(), "a.duckdb"))
	if r := mustRun(t, db, opts(t, archive)); r.Mode != "full" || r.RevTo != 0 {
		t.Errorf("first run = %+v", r)
	}
	if r := mustRun(t, db, opts(t, archive)); r.Mode != "incremental" || r.Reason != "" || r.Changed != 0 || r.Events != 0 {
		t.Errorf("second run = %+v", r)
	}
	if got := row(t, db, "SELECT count(*) FROM etl_watermark WHERE archive_rev IS NULL"); got != "1" {
		t.Errorf("watermarks without revision = %s, want 1", got)
	}
}
