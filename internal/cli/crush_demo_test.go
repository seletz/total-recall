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

// TestShowCrushSessionUsage: show prints what Crush keeps about a
// session's model use, labelled: the cost as the session's sum, context
// and output as the last step's values (#446); a Claude session has none.
func TestShowCrushSessionUsage(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	out := e.mustRun(t, "--db", db, "show", "crush:c4a1a001")
	for _, want := range []string{
		"cost         $0.21  (sum of the session, Crush)",
		"context      48200 tokens  (last step, Crush)",
		"last output  5310 tokens  (last step, Crush)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	type usage struct {
		Harness          string  `json:"harness"`
		Cost             float64 `json:"cost"`
		CostScope        string  `json:"cost_scope"`
		ContextTokens    int64   `json:"context_tokens"`
		LastOutputTokens int64   `json:"last_output_tokens"`
		TokensScope      string  `json:"tokens_scope"`
	}
	j := decode[struct {
		SessionUsage *usage `json:"session_usage"`
	}](t, e.mustRun(t, "--db", db, "show", "crush:c4a1a001", "--json"))
	want := usage{"crush", 0.21, "session", 48200, 5310, "last_step"}
	if j.SessionUsage == nil || *j.SessionUsage != want {
		t.Errorf("session_usage = %+v, want %+v", j.SessionUsage, want)
	}
	raw := e.mustRun(t, "--db", db, "show", "7d1e4c20-0001", "--json")
	if !strings.Contains(raw, `"session_usage": null`) {
		t.Errorf("a Claude session has session_usage null")
	}
	if out := e.mustRun(t, "--db", db, "show", "7d1e4c20-0001"); strings.Contains(out, "last step") {
		t.Errorf("a Claude session shows session usage")
	}
}

// TestStatsTokensNoteCrush: stats with tokens names the sessions whose
// events carry no tokens, per harness (#446).
func TestStatsTokensNoteCrush(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	args := []string{"--db", db, "stats", "--since", "2026-10-26", "--until", "2026-10-31"}
	j := decode[struct {
		Tokens struct {
			WithoutEventTokens []struct {
				Harness  string `json:"harness"`
				Sessions int    `json:"sessions"`
			} `json:"without_event_tokens"`
		} `json:"tokens"`
	}](t, e.mustRun(t, append(args, "--json")...))
	crush := 0
	for _, h := range j.Tokens.WithoutEventTokens {
		if h.Harness == "crush" {
			crush = h.Sessions
		}
	}
	if crush != 4 {
		t.Errorf("without_event_tokens = %+v, want crush 4", j.Tokens.WithoutEventTokens)
	}
	out := e.mustRun(t, append(args, "--tokens")...)
	if !strings.Contains(out, "crush: 4 sessions") || !strings.Contains(out, "Crush keeps no tokens per event") {
		t.Errorf("stats --tokens lacks the note:\n%s", out)
	}
}

// TestShowTokensNullWhenUnknown: show --json has tokens_in and tokens_out
// null for events without token counts (the contract: null if unknown);
// Crush keeps none per event (PA test before v1.15.0).
func TestShowTokensNullWhenUnknown(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	j := decode[struct {
		Events []map[string]any `json:"events"`
	}](t, e.mustRun(t, "--db", db, "show", "crush:c4a1a001", "--json", "--all"))
	if len(j.Events) == 0 {
		t.Fatal("no events")
	}
	for _, ev := range j.Events {
		for _, k := range []string{"tokens_in", "tokens_out"} {
			if v, ok := ev[k]; !ok || v != nil {
				t.Errorf("event %v: %s = %v (present %v), want null", ev["id"], k, v, ok)
			}
		}
	}
}
