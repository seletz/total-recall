package cli

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/demo"
)

// TestStatsOpenCodeSumsEqualParts: on the real --json output of the demo
// archive, the "opencode main" and "opencode subagent" keys of --by agent
// are there and all keys add up to the total; the token counts, which only
// the OpenCode sessions of the demo carry, equal the usage the demo plan
// wrote, and their days and models add up to the total.
func TestStatsOpenCodeSumsEqualParts(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	whole := series(t, e, db, "--period", "month")
	s := series(t, e, db, "--period", "month", "--by", "agent")
	var sum, oc struct{ Sessions, Human, Agent int }
	for _, k := range s.ByKey {
		sum.Sessions += k.Sessions
		sum.Human += k.Human
		sum.Agent += k.Agent
		if strings.HasPrefix(k.Key, "opencode ") {
			oc.Sessions += k.Sessions
			oc.Human += k.Human
			oc.Agent += k.Agent
		}
	}
	if sum != whole.Total {
		t.Errorf("--by agent: keys add up to %+v, total is %+v", sum, whole.Total)
	}
	for _, want := range []string{"opencode main", "opencode subagent"} {
		if !contains(s.Keys, want) {
			t.Errorf("--by agent keys %v lack %q", s.Keys, want)
		}
	}
	// 4 sessions (3 main, 1 subagent). Human: 2 prompts and a !command in
	// the first session, one prompt in each of the others; the subagent's
	// prompt is a peer's. Agent: text and tool-call parts, 6 + 2 + 5 + 2.
	if want := (struct{ Sessions, Human, Agent int }{4, 5, 15}); oc != want {
		t.Errorf("OpenCode keys add up to %+v, want %+v", oc, want)
	}

	st := decode[StatsJSON](t, e.mustRun(t, "--db", db, "stats", "--month", "2026-10", "--json"))
	tk, plan := st.Tokens, demo.OpenCodeTokens()
	if tk.Input != plan.Input+plan.CacheRead+plan.CacheWrite || tk.CacheRead != plan.CacheRead || tk.CacheWrite != plan.CacheWrite ||
		tk.Fresh != plan.Input || tk.Output != plan.Output+plan.Reasoning || tk.Unsplit != 0 {
		t.Errorf("tokens = %+v, the plan wrote %+v", tk, plan)
	}
	if tk.Fresh+tk.CacheRead+tk.CacheWrite+tk.Unsplit != tk.Input {
		t.Errorf("fresh %d + read %d + write %d + unsplit %d != input %d", tk.Fresh, tk.CacheRead, tk.CacheWrite, tk.Unsplit, tk.Input)
	}
	var dayIn, dayOut, dayEv, modelIn, modelOut, modelEv int64
	for _, d := range tk.ByDay {
		dayIn, dayOut, dayEv = dayIn+d.Input, dayOut+d.Output, dayEv+int64(d.Events)
	}
	for _, m := range tk.ByModel {
		modelIn, modelOut, modelEv = modelIn+m.Input, modelOut+m.Output, modelEv+int64(m.Events)
		if m.Model != demo.OpenCodeModel {
			t.Errorf("model %q, the demo's OpenCode turns use %q", m.Model, demo.OpenCodeModel)
		}
	}
	if dayIn != tk.Input || dayOut != tk.Output || dayEv != int64(tk.Events) {
		t.Errorf("days add up to in %d out %d events %d, total %+v", dayIn, dayOut, dayEv, tk)
	}
	if modelIn != tk.Input || modelOut != tk.Output || modelEv != int64(tk.Events) {
		t.Errorf("models add up to in %d out %d events %d, total %+v", modelIn, modelOut, modelEv, tk)
	}
	if tk.Events != 5 {
		t.Errorf("events with usage = %d, want 5 (one per assistant turn)", tk.Events)
	}
}
