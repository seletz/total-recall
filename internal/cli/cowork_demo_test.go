package cli

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

// TestStatsCoworkSumsEqualParts: on the real --json output of the demo
// archive, the "cowork main" and "cowork subagent" keys of --by agent are
// there, all keys add up to the total, and the Cowork keys add up to what
// the archive holds for Cowork (#499).
func TestStatsCoworkSumsEqualParts(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	whole := series(t, e, db, "--period", "month")
	s := series(t, e, db, "--period", "month", "--by", "agent")
	var sum, cw struct{ Sessions, Human, Agent int }
	for _, k := range s.ByKey {
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
		if strings.HasPrefix(k.Key, "cowork ") {
			cw.Sessions += k.Sessions
			cw.Human += k.Human
			cw.Agent += k.Agent
		}
	}
	if sum != whole.Total {
		t.Errorf("--by agent: keys add up to %+v, total is %+v", sum, whole.Total)
	}
	for _, want := range []string{"cowork main", "cowork subagent"} {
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
		Sessions: q(`SELECT count(DISTINCT session_id) FROM events WHERE session_id LIKE 'cowork:%' AND actor IN ('human', 'agent')`),
		Human:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'cowork:%' AND actor = 'human'`),
		Agent:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'cowork:%' AND actor = 'agent'`),
	}
	// 4 sessions (3 main, 1 subagent); 5 prompts in the main sessions;
	// 5 answers and 2 tool calls there, 1 answer of the subagent.
	if want != (struct{ Sessions, Human, Agent int }{4, 5, 8}) {
		t.Errorf("the archive holds %+v for Cowork, the demo plan has 4, 5, 8", want)
	}
	if cw != want {
		t.Errorf("Cowork keys add up to %+v, the archive holds %+v", cw, want)
	}
}
