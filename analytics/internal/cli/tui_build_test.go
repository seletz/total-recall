package cli

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/analytics/internal/duck"
	"github.com/seletz/total-recall/analytics/internal/star"
	"github.com/seletz/total-recall/analytics/internal/tui"
	"github.com/seletz/total-recall/internal/demo"
)

// TestTUIPendingAndBuild: the header of the TUI counts what status counts
// (backlog and changed sessions over the sources), and its build loads
// them like build does.
func TestTUIPendingAndBuild(t *testing.T) {
	e := newEnv(t)
	e.mustRun("build", "--db", e.analytics)
	a := &App{Getenv: e.getenv, Home: demo.Home, dbPath: e.analytics,
		Now:      func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) },
		Hostname: func() (string, error) { return "host-a.example", nil }}
	cfg, err := a.config()
	if err != nil {
		t.Fatal(err)
	}
	pending := func() tui.Pending {
		t.Helper()
		ctx := context.Background()
		db, err := a.open(ctx, duck.Options{Path: e.analytics, ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		srcs, err := star.Sources(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		states, err := sourceStates(ctx, db, srcs)
		if err != nil {
			t.Fatal(err)
		}
		return pendingOf(states)
	}
	if p := pending(); p != (tui.Pending{}) {
		t.Errorf("pending after a build = %+v", p)
	}
	db, _ := sql.Open("sqlite", e.archive)
	for _, q := range []string{
		`UPDATE events SET actor = 'peer' WHERE actor = 'human' AND session_id = (SELECT session_id FROM events WHERE actor = 'human' ORDER BY seq LIMIT 1)`,
		`INSERT INTO events (id, session_id, ts, kind, role, actor) SELECT 'new-' || seq, session_id, ts, kind, role, actor FROM events ORDER BY seq DESC LIMIT 3`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	if p := pending(); p != (tui.Pending{Events: 3, Changed: 1}) {
		t.Errorf("pending after the changes = %+v, want 3 new events, 1 changed session", p)
	}
	summary, err := a.buildFromTUI(context.Background(), cfg, e.analytics)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "(incremental), 3 new events, 1 session changed") {
		t.Errorf("summary %q", summary)
	}
	if p := pending(); p != (tui.Pending{}) {
		t.Errorf("pending after the build from the TUI = %+v", p)
	}
}
