package demo_test

import (
	"testing"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/harness/vibe"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// TestVibeSessions: the demo archive has Vibe sessions with a subagent and a
// fork, read from the invented home; the fork has only its own events.
func TestVibeSessions(t *testing.T) {
	st, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	for _, tc := range []struct {
		name, query string
		args        []any
		want        int
	}{
		{"main sessions", "SELECT count(*) FROM sessions WHERE harness = 'vibe' AND parent_id IS NULL AND model = ?", []any{demo.VibeModel}, len(demo.VibeSessions)},
		{"subagent with name and parent", "SELECT count(*) FROM sessions WHERE harness = 'vibe' AND parent_id = ? AND agent_name = 'kursproben'", []any{"vibe:" + demo.VibeSessions[0]}, 1},
		{"sessions", "SELECT count(*) FROM sessions WHERE harness = 'vibe'", nil, len(demo.VibeSessions) + 1},
		{"sources in the home", "SELECT count(*) FROM sources WHERE harness = 'vibe' AND path LIKE ?", []any{demo.VibeHome + "/logs/session/unified/%"}, len(demo.VibeSessions) + 1},
		{"copied entries of the fork", "SELECT count(*) FROM events WHERE id LIKE 'vibe:%#imported-%'", nil, 0},
		{"events with tokens", "SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%' AND (tokens_in IS NOT NULL OR tokens_out IS NOT NULL)", nil, 0},
		{"user name of meta.json", "SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%' AND text LIKE '%username%'", nil, 0},
	} {
		if n := count(t, db, tc.query, tc.args...); n != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, n, tc.want)
		}
	}
	raw, _, err := st.LatestMeta(ctx, "vibe:"+demo.VibeSessions[1], vibe.MetaSession)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := vibe.ParseForkedFrom(raw), "vibe:"+demo.VibeSessions[0]; got != want {
		t.Errorf("forked from %q, want %q", got, want)
	}
}
