package cli

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/store"
)

// TestStatsClaudeAISumsEqualParts: on the real --json output of the demo
// archive, the "claude-ai main" key of --by agent is there, all keys add
// up to the total, and the claude.ai keys add up to what the archive holds
// for the imported chats (#502).
func TestStatsClaudeAISumsEqualParts(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	whole := series(t, e, db, "--period", "month")
	s := series(t, e, db, "--period", "month", "--by", "agent")
	var sum, cw struct{ Sessions, Human, Agent int }
	for _, k := range s.ByKey {
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
		if strings.HasPrefix(k.Key, "claude-ai ") {
			cw.Sessions += k.Sessions
			cw.Human += k.Human
			cw.Agent += k.Agent
		}
	}
	if sum != whole.Total {
		t.Errorf("--by agent: keys add up to %+v, total is %+v", sum, whole.Total)
	}
	for _, want := range []string{"claude-ai main"} {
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
		Sessions: q(`SELECT count(DISTINCT session_id) FROM events WHERE session_id LIKE 'claude-ai:%' AND actor IN ('human', 'agent')`),
		Human:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%' AND actor = 'human'`),
		Agent:    q(`SELECT count(*) FROM events WHERE session_id LIKE 'claude-ai:%' AND actor = 'agent'`),
	}
	// 3 chats; 4 prompts; 4 answers and 1 tool call (the tool result is
	// no agent event, the thinking block none at all).
	if want != (struct{ Sessions, Human, Agent int }{3, 4, 5}) {
		t.Errorf("the archive holds %+v for claude.ai, the demo plan has 3, 4, 5", want)
	}
	if cw != want {
		t.Errorf("claude.ai keys add up to %+v, the archive holds %+v", cw, want)
	}
}
