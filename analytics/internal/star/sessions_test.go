package star

import (
	"path/filepath"
	"strconv"
	"testing"
)

// leafSessions picks sessions without subagents, fewest events first, so
// changing their events moves no other session.
const leafSessions = `SELECT s.id FROM sessions s
	WHERE NOT EXISTS (SELECT 1 FROM sessions c WHERE c.parent_id = s.id)
	ORDER BY (SELECT count(*) FROM events e WHERE e.session_id = s.id), s.id`

// TestSessionCounts: build counts every staged session and, apart, those
// with a human or agent event (the sessions of usage and stats); sessions
// of the archive without any event are reported, not loaded.
func TestSessionCounts(t *testing.T) {
	archive := demoCopy(t)
	db := openDuck(t, filepath.Join(t.TempDir(), "a.duckdb"))
	clean := mustRun(t, db, opts(t, archive))
	if clean.SessionsActed != clean.Sessions || clean.ArchiveSessionsWithoutEvents != 0 {
		t.Fatalf("demo archive: %d sessions, %d acted, %d without events; want all acted, none empty",
			clean.Sessions, clean.SessionsActed, clean.ArchiveSessionsWithoutEvents)
	}

	// one session with automation events only, two without any event
	execSQLite(t, archive,
		"UPDATE events SET actor = 'automation', kind = 'message', input_kind = NULL WHERE session_id = ("+leafSessions+" LIMIT 1)",
		"DELETE FROM events WHERE session_id IN ("+leafSessions+" LIMIT 2 OFFSET 1)",
	)
	db = openDuck(t, filepath.Join(t.TempDir(), "b.duckdb"))
	r := mustRun(t, db, opts(t, archive))
	if r.Sessions != clean.Sessions-2 || r.SessionsActed != clean.Sessions-3 || r.ArchiveSessionsWithoutEvents != 2 {
		t.Errorf("%d sessions, %d acted, %d without events; want %d, %d, 2",
			r.Sessions, r.SessionsActed, r.ArchiveSessionsWithoutEvents, clean.Sessions-2, clean.Sessions-3)
	}
	// SessionsActed is what usage counts
	if got, want := row(t, db, "SELECT count(DISTINCT session_id) FILTER (WHERE actor IN ('human', 'agent')) FROM analytics_events_v1"), strconv.Itoa(r.SessionsActed); got != want {
		t.Errorf("acted sessions in the view %s, build says %s", got, want)
	}
	if got, want := row(t, db, "SELECT count(*) FROM analytics_sessions_v1"), strconv.Itoa(r.Sessions); got != want {
		t.Errorf("analytics_sessions_v1 has %s rows, build says %s sessions", got, want)
	}
	// an incremental run with nothing new still reports the empty sessions
	again := mustRun(t, db, opts(t, archive))
	if again.Sessions != 0 || again.SessionsActed != 0 || again.ArchiveSessionsWithoutEvents != 2 {
		t.Errorf("second run: %d sessions, %d acted, %d without events; want 0, 0, 2",
			again.Sessions, again.SessionsActed, again.ArchiveSessionsWithoutEvents)
	}
}

// TestNewEvents: an incremental run reloads every touched session whole;
// it reports the events above the watermark apart from all events of
// those sessions.
func TestNewEvents(t *testing.T) {
	archive := demoCopy(t)
	// hold back the last ten events
	execSQLite(t, archive, "CREATE TABLE held AS SELECT * FROM events WHERE seq > (SELECT max(seq) - 10 FROM events)",
		"DELETE FROM events WHERE seq IN (SELECT seq FROM held)")
	db := openDuck(t, filepath.Join(t.TempDir(), "a.duckdb"))
	first := mustRun(t, db, opts(t, archive))
	if first.NewEvents != first.Events {
		t.Errorf("full run: %d new events, %d events; want equal", first.NewEvents, first.Events)
	}
	execSQLite(t, archive, "INSERT INTO events SELECT * FROM held", "DROP TABLE held")
	r := mustRun(t, db, opts(t, archive))
	wantNew := sqliteScalar(t, archive, "SELECT count(*) FROM events WHERE seq > "+strconv.FormatInt(r.SeqFrom, 10)+" AND ts IS NOT NULL")
	wantAll := sqliteScalar(t, archive, "SELECT count(*) FROM events WHERE ts IS NOT NULL AND session_id IN (SELECT session_id FROM events WHERE seq > "+strconv.FormatInt(r.SeqFrom, 10)+")")
	if strconv.Itoa(r.NewEvents) != wantNew || strconv.Itoa(r.Events) != wantAll {
		t.Errorf("incremental run: %d new events, %d events; want %s, %s", r.NewEvents, r.Events, wantNew, wantAll)
	}
	if r.NewEvents == 0 || r.NewEvents >= r.Events {
		t.Errorf("incremental run: %d new of %d events; want some, fewer than the reloaded", r.NewEvents, r.Events)
	}
	again := mustRun(t, db, opts(t, archive))
	if again.NewEvents != 0 || again.Events != 0 {
		t.Errorf("run without new events: %d new, %d events; want 0, 0", again.NewEvents, again.Events)
	}
}
