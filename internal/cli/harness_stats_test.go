package cli

import (
	"strings"
	"testing"
)

// TestStatsHarnessSumsToTotal (#603): stats --harness keeps the sessions
// of one harness, and over all harnesses of the demo archive the parts add
// up to the unfiltered numbers: the plain tables, the tokens, the series
// and the workdays.
func TestStatsHarnessSumsToTotal(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	window := []string{"--since", "2026-09-01", "--until", "2026-10-31"}
	run := func(args ...string) string {
		return e.mustRun(t, append(append([]string{"--db", db, "stats", "--json"}, window...), args...)...)
	}
	type series struct {
		Buckets []struct {
			Cells []struct {
				Human int `json:"human"`
				Agent int `json:"agent"`
			} `json:"cells"`
		} `json:"buckets"`
	}
	numbers := func(harness ...string) (n [6]int) {
		s := decode[StatsJSON](t, run(harness...))
		n[0], n[1] = s.Total.Human, s.Total.Agent
		n[2] = int(s.Tokens.Input + s.Tokens.Output)
		for _, b := range decode[series](t, run(append([]string{"--period", "month", "--by", "project"}, harness...)...)).Buckets {
			for _, c := range b.Cells {
				n[3] += c.Human + c.Agent
			}
		}
		for _, d := range decode[WorkdayJSON](t, run(append([]string{"--workday", "--all-events"}, harness...)...)).Days {
			n[4] += d.Human
			n[5] += d.Agent
		}
		return n
	}
	harnesses := map[string]bool{}
	for _, s := range decode[[]SessionJSON](t, e.mustRun(t, "--db", db, "sessions", "--json", "--limit", "0")) {
		harnesses[s.Harness] = true
	}
	if len(harnesses) < 2 {
		t.Fatalf("demo archive has harnesses %v, want several", harnesses)
	}
	total := numbers()
	var sum [6]int
	for h := range harnesses {
		for i, v := range numbers("--harness", h) {
			sum[i] += v
		}
	}
	if sum != total || total[0] == 0 {
		t.Errorf("parts = %v, total = %v (human, agent, tokens, series events, workday human, workday agent)", sum, total)
	}
	if n := numbers("--harness", "nope"); n != ([6]int{}) {
		t.Errorf("unknown harness counts %v", n)
	}
	for _, args := range [][]string{{"--tools"}, {"--day", "2026-10-01"}} {
		if r := e.run(t, "", append([]string{"--db", db, "stats", "--harness", "claude"}, args...)...); r.code == 0 {
			t.Errorf("stats --harness %v: no error (%s)", args, r.stderr)
		}
	}
	all := decode[WorktimeJSON](t, run("--worktime"))
	one := decode[WorktimeJSON](t, run("--worktime", "--harness", "claude"))
	if one.Total.RawSeconds == 0 || one.Total.RawSeconds >= all.Total.RawSeconds {
		t.Errorf("worktime claude = %d s, all = %d s", one.Total.RawSeconds, all.Total.RawSeconds)
	}
}

// TestStatsHarnessIsNamed (#603): a filtered workday or working time says
// so, in the header and in JSON, like with --tenant.
func TestStatsHarnessIsNamed(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	for _, mode := range []string{"--workday", "--worktime"} {
		args := []string{"--db", db, "stats", mode, "--harness", "crush", "--since", "2026-10-26", "--until", "2026-11-01"}
		if out := e.mustRun(t, args...); !strings.Contains(out, "of harness crush") {
			t.Errorf("%s: header without harness:\n%s", mode, out)
		}
		if out := e.mustRun(t, append(args, "--json")...); !strings.Contains(out, `"harness": "crush"`) {
			t.Errorf("%s: JSON without harness:\n%.400s", mode, out)
		}
		if out := e.mustRun(t, "--db", db, "stats", mode, "--json", "--month", "2026-10"); mode == "--workday" && !strings.Contains(out, `"harness": null`) {
			t.Errorf("%s: JSON without filter:\n%.400s", mode, out)
		}
	}
}
