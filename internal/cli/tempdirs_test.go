package cli

import (
	"encoding/json"
	"strings"
	"testing"

	tf "github.com/seletz/total-recall/internal/testfixture"
)

const (
	tempSession = "aaaaaaaa-0000-0000-0000-0000000000t1"
	tempCwd     = "/private/tmp/alpha-x1/scratchpad"
)

// tempEnv is the small archive with a session in a temp directory whose
// path contains the name of a project, and a subagent of an ordinary
// session working in another one.
func tempEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newTestEnv(t)
	tf.WriteFile(t, e.projects, "-private-tmp-alpha-x1-scratchpad/"+tempSession+".jsonl", tf.Join(
		tf.User(tempSession, "t1", "2026-10-07T08:00:00.000Z", tempCwd, "try something"),
		tf.ToolUse(tempSession, "t2", "2026-10-07T08:00:01.000Z", tempCwd, "Bash", "ls"),
		tf.Assistant(tempSession, "t3", "2026-10-07T08:00:02.000Z", tempCwd, "Done."),
		tf.User(tempSession, "t4", "2026-10-07T08:10:00.000Z", tempCwd, "and once more"),
	))
	tf.WriteFile(t, e.projects, "-w-alpha/"+tf.SmallSession1+"/subagents/agent-a09.jsonl", tf.Join(
		tf.Line{"type": "user", "uuid": "s1", "timestamp": "2026-10-05T08:00:30.000Z", "sessionId": tf.SmallSession1, "agentId": "a09",
			"cwd": "/tmp/work", "message": map[string]any{"role": "user", "content": "Task in temp."}},
	))
	e.mustRun(t, "ingest", "--all")
	return e
}

// seriesTotals sums the values of the JSON of stats --by project.
func seriesTotals(t *testing.T, out string) (keys map[string]int, total int) {
	t.Helper()
	var s ActivitySeriesJSON
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	keys = map[string]int{}
	for _, c := range s.ByKey {
		keys[c.Key] += c.Human + c.Agent
		total += c.Human + c.Agent
	}
	return keys, total
}

func TestTempDirsNoProject(t *testing.T) {
	t.Parallel()
	e := tempEnv(t)
	on := e.mustRun(t, "stats", "--by", "project", "--period", "day", "--json")
	worktimeOn := e.mustRun(t, "stats", "--worktime", "--since", "2026-10-01", "--json")
	toolsOn := e.mustRun(t, "stats", "--tools", "--by", "project", "--json")
	prependConfig(t, e, "temp_dirs = []\n")
	off := e.mustRun(t, "stats", "--by", "project", "--period", "day", "--json")
	worktimeOff := e.mustRun(t, "stats", "--worktime", "--since", "2026-10-01", "--json")

	keysOn, totalOn := seriesTotals(t, on)
	_, totalOff := seriesTotals(t, off)
	if totalOn != totalOff || totalOn == 0 {
		t.Errorf("sum over projects: %d with temp_dirs, %d without", totalOn, totalOff)
	}
	for name := range keysOn {
		if strings.Contains(name, "tmp") {
			t.Errorf("a temp project: %q", name)
		}
	}
	if keysOn["(no project)"] == 0 {
		t.Errorf("no (no project) in %v", keysOn)
	}
	for _, out := range []string{worktimeOn, toolsOn} {
		if strings.Contains(out, "alpha-x1") {
			t.Errorf("temp project in %s", out)
		}
	}
	var a, b WorktimeJSON
	if err := json.Unmarshal([]byte(worktimeOn), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(worktimeOff), &b); err != nil {
		t.Fatal(err)
	}
	if a.Total.RawSeconds != b.Total.RawSeconds || a.Total.RawSeconds == 0 {
		t.Errorf("worktime: %v with temp_dirs, %v without", a.Total.RawSeconds, b.Total.RawSeconds)
	}
}

func TestTempDirsHints(t *testing.T) {
	t.Parallel()
	e := tempEnv(t)

	var cp ConfigProjectsJSON
	if err := json.Unmarshal([]byte(e.mustRun(t, "config", "projects", "--json")), &cp); err != nil {
		t.Fatal(err)
	}
	if cp.Temporary.Sessions != 1 || cp.Temporary.Paths != 1 ||
		cp.Unassigned.Sessions+cp.Temporary.Sessions != cp.Totals.Sessions || cp.Unassigned.Paths+cp.Temporary.Paths != cp.Totals.Paths {
		t.Errorf("unassigned %+v, temporary %+v, totals %+v", cp.Unassigned, cp.Temporary, cp.Totals)
	}
	if out := e.mustRun(t, "config", "projects"); !strings.Contains(out, "(temporary)") || !strings.Contains(out, "1 sessions in 1 temporary paths") {
		t.Errorf("config projects:\n%s", out)
	}

	if out := e.mustRun(t, "doctor"); !strings.Contains(out, "1 session in 1 temporary directory belongs to no project") {
		t.Errorf("doctor:\n%s", out)
	}

	var rep []DoctorReportJSON
	r := e.run(t, "", "doctor", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil || len(rep) == 0 || rep[0].TempDirs != (CountJSON{Paths: 1, Sessions: 1}) {
		t.Errorf("doctor --json: %v %+v", err, r)
	}

	// The name in a temp path does not make the reference ambiguous.
	if out := e.mustRun(t, "handoff", "lph"); !strings.HasPrefix(out, "# Handoff: alpha\n") && !strings.HasPrefix(out, "# Handoff: /w/alpha\n") {
		t.Errorf("handoff: %.80q", out)
	}
	if r := e.run(t, "", "handoff", "scratchpad"); r.code != 1 || !strings.Contains(r.stderr, "1 session in temporary directories") {
		t.Errorf("handoff scratchpad: %+v", r)
	}
	e.cwd = tempCwd
	if r := e.run(t, "", "handoff"); r.code != 1 || !strings.Contains(r.stderr, "a temporary directory (temp_dirs)") {
		t.Errorf("handoff in temp dir: %+v", r)
	}
}

// A definition that names a temp path wins over temp_dirs.
func TestTempDirsDefinitionWins(t *testing.T) {
	t.Parallel()
	e := tempEnv(t)
	appendConfig(t, e, "\n[[project]]\nname = \"probe\"\nmatch = [\"/private/tmp/alpha-x1/*\"]\n")
	keys, _ := seriesTotals(t, e.mustRun(t, "stats", "--by", "project", "--period", "day", "--json"))
	if keys["probe"] == 0 {
		t.Errorf("keys = %v", keys)
	}
}
