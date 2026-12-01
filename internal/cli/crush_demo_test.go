package cli

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

// TestStatsHarnessSumsEqualTotal: on the real --json output of the demo
// archive with its Claude Code and Crush sessions, the keys of --by agent
// ("<harness> main", "<harness> subagent") add up to the total, and the
// Crush keys add up to what the archive holds for Crush.
func TestStatsHarnessSumsEqualTotal(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	whole := series(t, e, db, "--period", "month")
	s := series(t, e, db, "--period", "month", "--by", "agent")
	var sum, crush struct{ Sessions, Human, Agent int }
	for _, k := range s.ByKey {
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
		if strings.HasPrefix(k.Key, "crush ") {
			crush.Sessions += k.Sessions
			crush.Human += k.Human
			crush.Agent += k.Agent
		}
	}
	if sum != whole.Total {
		t.Errorf("--by agent: keys add up to %+v, total is %+v (keys %v)", sum, whole.Total, s.Keys)
	}
	for _, want := range []string{"claude main", "claude subagent", "crush main", "crush subagent"} {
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
	want := struct{ Sessions, Human, Agent int }{
		Sessions: q(`SELECT count(DISTINCT session_id) FROM events WHERE session_id LIKE 'crush:%' AND actor IN ('human', 'agent')`),
		Human:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'crush:%' AND actor = 'human'`),
		Agent:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'crush:%' AND actor = 'agent'`),
	}
	if want.Sessions == 0 {
		t.Fatal("the demo archive has no Crush sessions")
	}
	if crush != want {
		t.Errorf("Crush keys add up to %+v, the archive holds %+v", crush, want)
	}
}
