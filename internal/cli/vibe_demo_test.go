package cli

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/store"
)

// TestStatsVibeSumsEqualParts: on the real --json output of the demo
// archive, the keys "vibe main" and "vibe subagent" of --by agent are there,
// all keys add up to the total, and the Vibe keys add up to what the archive
// holds for Vibe (#578).
func TestStatsVibeSumsEqualParts(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	whole := series(t, e, db, "--period", "month")
	s := series(t, e, db, "--period", "month", "--by", "agent")
	type sums struct{ Sessions, Human, Agent int }
	var sum, vibe sums
	for _, k := range s.ByKey {
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
		if strings.HasPrefix(k.Key, "vibe ") {
			vibe.Sessions += k.Sessions
			vibe.Human += k.Human
			vibe.Agent += k.Agent
		}
	}
	if sum != sums(whole.Total) {
		t.Errorf("--by agent: keys add up to %+v, total is %+v", sum, whole.Total)
	}
	for _, want := range []string{"vibe main", "vibe subagent"} {
		if !contains(s.Keys, want) {
			t.Errorf("--by agent keys %v lack %q", s.Keys, want)
		}
	}
	st, err := store.OpenReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	q := func(sql string) int {
		_, rows, err := st.Query(t.Context(), sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return int(rows[0][0].(int64))
	}
	archive := sums{
		Sessions: q(`SELECT count(DISTINCT session_id) FROM events WHERE session_id LIKE 'vibe:%' AND actor IN ('human', 'agent')`),
		Human:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%' AND actor = 'human'`),
		Agent:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'vibe:%' AND actor = 'agent'`),
	}
	// 4 sessions (3 main, 1 subagent); 4 prompts and one "!" command; 5
	// answers and 6 calls in the main sessions, one of each in the subagent.
	if want := (sums{4, 5, 13}); archive != want {
		t.Errorf("the archive holds %+v for Vibe, the demo plan has %+v", archive, want)
	}
	if vibe != archive {
		t.Errorf("Vibe keys add up to %+v, the archive holds %+v", vibe, archive)
	}
}

// TestShowVibeDemo: show names the sums of a Vibe session and where a fork
// comes from (#578).
func TestShowVibeDemo(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	for id, want := range map[string]string{
		demo.VibeSessions[0]: "42600 input (35400 cached), 1380 output  (sum of the session, Vibe)",
		demo.VibeSessions[1]: "vibe:" + demo.VibeSessions[0],
	} {
		if out := e.mustRun(t, "--db", db, "show", "vibe:"+id); !strings.Contains(out, want) {
			t.Errorf("show %s lacks %q:\n%s", id, want, out)
		}
	}
}
