package demo_test

import (
	"testing"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// noPathTools are the tools of the demo archive whose argument is no path
// and no command; every other tool call must be found by --path (#582).
const noPathTools = `('agents.spawn', 'Agent', 'Task', 'agent', 'task', 'SendMessage', 'WebFetch', 'WebSearch', 'web_search', 'Skill')`

// TestToolPathsAllHarnesses: the default scope of stats --tools --path
// finds the file and command calls of every harness.
func TestToolPathsAllHarnesses(t *testing.T) {
	st, path := fixturedb.Demo(t)
	db := rawDB(t, path)
	all, err := st.ToolStats(ctx, store.ToolFilter{Path: "*"})
	if err != nil {
		t.Fatal(err)
	}
	want := count(t, db, "SELECT count(*) FROM events WHERE kind = 'tool_use' AND tool_name NOT IN "+noPathTools)
	if all.Total != want {
		t.Errorf("--path '*' counts %d calls, the archive has %d file and command calls", all.Total, want)
	}
	sum := 0
	for _, c := range all.ByTool {
		sum += c.Count
	}
	if sum != all.Total {
		t.Errorf("sum of the tools %d, total %d", sum, all.Total)
	}
	for _, h := range []string{"claude", "crush", "opencode", "cowork", "vibe"} {
		n := count(t, db, `SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id
			WHERE s.harness = ? AND e.kind = 'tool_use' AND e.tool_name NOT IN `+noPathTools+` AND e.text LIKE '{%'`, h)
		if n != 0 {
			t.Errorf("%s: %d file or command calls stored as JSON", h, n)
		}
	}
	for _, tc := range []struct{ harness, path string }{
		{"crush", "sensor/rain.go"},
		{"crush", "grafana/wetter.json"},
		{"vibe", "nav/bearing.go"},
		{"vibe", "trip/entry.go"},
		{"opencode", "export/pdf.go"},
		{"opencode", "import/tacho.go"},
		{"opencode", "fahrtenbuch check"},
	} {
		want := count(t, db, `SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id
			WHERE s.harness = ? AND e.kind = 'tool_use' AND instr(e.text, ?) > 0`, tc.harness, tc.path)
		p := tc.path
		if tc.path == "fahrtenbuch check" {
			p = tc.path + "*" // a command: matched anywhere
		}
		got, err := st.ToolStats(ctx, store.ToolFilter{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 || got.Total != want {
			t.Errorf("--path %q: %d calls, want %d", p, got.Total, want)
		}
	}
}
