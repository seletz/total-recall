package ingest

import (
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/dispatch"
	tf "github.com/seletz/total-recall/internal/testfixture"
)

const (
	coord  = "c0000000-0000-4000-8000-000000000001"
	worker = "c0000000-0000-4000-8000-000000000002"
	task   = "Bitte develop in den Branch mergen und die Tests laufen lassen"
)

// writeDispatchTree writes a coordinator session that sends task to a worker
// with herdr, a worker that gets it 3 s later, and the cases that must stay
// human: another text, the same text outside the window, the person's own
// input in the coordinator.
func writeDispatchTree(t *testing.T, e *env) {
	t.Helper()
	tf.WriteFile(t, e.projects, "-w-alpha/"+coord+".jsonl", tf.Join(
		tf.User(coord, "c1", "2026-10-05T20:00:00.000Z", "/w/alpha", "dispatch the work"),
		tf.ToolUse(coord, "c2", "2026-10-05T20:01:00.000Z", "/w/alpha", "Bash", `herdr agent prompt w1 "`+task+`"`),
		tf.User(coord, "c3", "2026-10-05T20:01:03.000Z", "/w/alpha", task), // same session: the person's own input
	))
	tf.WriteFile(t, e.projects, "-w-beta/"+worker+".jsonl", tf.Join(
		tf.User(worker, "w1", "2026-10-05T20:01:03.000Z", "/w/beta", task),
		tf.Assistant(worker, "w2", "2026-10-05T20:01:20.000Z", "/w/beta", "On it."),
		tf.User(worker, "w3", "2026-10-05T20:02:00.000Z", "/w/beta", "Und jetzt etwas ganz anderes bitte"),
		tf.User(worker, "w4", "2026-10-05T20:05:00.000Z", "/w/beta", task), // outside the window
	))
}

func TestIngestMarksDispatchedPrompts(t *testing.T) {
	for _, order := range []string{"coordinator first", "worker first"} {
		t.Run(order, func(t *testing.T) {
			e := newEnv(t)
			writeDispatchTree(t, e)
			first, second := "-w-alpha/"+coord+".jsonl", "-w-beta/"+worker+".jsonl"
			if order == "worker first" {
				first, second = second, first
			}
			run(t, e, e.projects+"/"+first)
			run(t, e, e.projects+"/"+second)
			actor := func(id string) string { return e.str(t, "SELECT actor FROM events WHERE id = 'claude:"+id+"'") }
			for id, want := range map[string]string{"w1": "automation", "w3": "human", "w4": "human", "c1": "human", "c3": "human"} {
				if got := actor(id); got != want {
					t.Errorf("%s: actor %q, want %q", id, got, want)
				}
			}
			if k := e.str(t, "SELECT COALESCE(input_kind, 'NULL') FROM events WHERE id = 'claude:w1'"); k != "NULL" {
				t.Errorf("a dispatched prompt keeps input_kind %q", k)
			}
		})
	}
}

func TestIngestDispatchOff(t *testing.T) {
	e := newEnv(t)
	e.deps.Dispatch = dispatch.Config{Window: -1}
	writeDispatchTree(t, e)
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "SELECT count(*) FROM events WHERE actor = 'automation'"); n != 0 {
		t.Errorf("%d automation events with the detection off", n)
	}
}

// TestReclassifyDispatch: reindex --actors finds what an older ingest left
// human, is idempotent, and keeps what ingest marked.
func TestReclassifyDispatch(t *testing.T) {
	e := newEnv(t)
	e.deps.Dispatch = dispatch.Config{Window: -1} // as an archive from before
	writeDispatchTree(t, e)
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	e.deps.Dispatch = dispatch.Config{}
	dry, err := Reclassify(ctx, e.deps, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry.Dispatched != 1 || dry.Changed != 1 || dry.Transitions["human -> automation"] != 1 {
		t.Errorf("dry run: %+v", dry)
	}
	if n := e.count(t, "SELECT count(*) FROM events WHERE actor = 'automation'"); n != 0 {
		t.Errorf("dry run wrote %d events", n)
	}
	sum, err := Reclassify(ctx, e.deps, false)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Dispatched != 1 || sum.Changed != 1 {
		t.Errorf("run: %+v", sum)
	}
	if a := e.str(t, "SELECT actor FROM events WHERE id = 'claude:w1'"); a != "automation" {
		t.Errorf("w1 actor %q", a)
	}
	// A second run changes nothing: the marked event stays automation.
	again, err := Reclassify(ctx, e.deps, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed != 0 || again.InputKinds != 0 {
		t.Errorf("second run: %+v", again)
	}
	// The window is as configured: 2 s is too short for the 3 s gap.
	e.deps.Dispatch = dispatch.Config{Window: 2 * time.Second}
	back, err := Reclassify(ctx, e.deps, false)
	if err != nil {
		t.Fatal(err)
	}
	if back.Transitions["automation -> human"] != 1 {
		t.Errorf("shorter window: %+v", back)
	}
}

const (
	spawner = "c0000000-0000-4000-8000-000000000003"
	spawned = "c0000000-0000-4000-8000-000000000004"
	opened  = "c0000000-0000-4000-8000-000000000005"
	looped  = "c0000000-0000-4000-8000-000000000006"
)

// writeSpawnTree: a coordinator starts a worker in /w/spawned-worker with
// herdr and hands it a prompt from a file (the text is in no argument); a
// loop does the same for two directories; the person opens a session in
// /w/opened-by-hand without any command.
func writeSpawnTree(t *testing.T, e *env) {
	t.Helper()
	tf.WriteFile(t, e.projects, "-w-alpha/"+spawner+".jsonl", tf.Join(
		tf.User(spawner, "s1", "2026-10-06T20:00:00.000Z", "/w/alpha", "start the worker"),
		tf.ToolUse(spawner, "s2", "2026-10-06T20:01:00.000Z", "/w/alpha", "Bash", `herdr agent start w2 --cwd /w/spawned-worker && herdr agent prompt w2 "$(cat /tmp/prompt.md)"`),
		tf.ToolUse(spawner, "s3", "2026-10-06T20:03:00.000Z", "/w/alpha", "Bash",
			`for d in /w/looped-one /w/looped-two; do herdr agent start w --cwd $d; herdr agent prompt w "$(cat $d/PROMPT.md)"; done`),
	))
	tf.WriteFile(t, e.projects, "-w-spawned-worker/"+spawned+".jsonl", tf.Join(
		tf.User(spawned, "p1", "2026-10-06T20:01:05.000Z", "/w/spawned-worker", "Implementiere das Feature aus dem Ticket und teste es"),
		tf.Assistant(spawned, "p2", "2026-10-06T20:01:30.000Z", "/w/spawned-worker", "On it."),
		tf.User(spawned, "p3", "2026-10-06T20:02:00.000Z", "/w/spawned-worker", "Danke, bitte noch die Doku"),
	))
	tf.WriteFile(t, e.projects, "-w-opened-by-hand/"+opened+".jsonl", tf.Join(
		tf.User(opened, "o1", "2026-10-06T20:01:05.000Z", "/w/opened-by-hand", "Ich oeffne das hier selbst und tippe sofort"),
	))
	tf.WriteFile(t, e.projects, "-w-looped-two/"+looped+".jsonl", tf.Join(
		tf.User(looped, "l1", "2026-10-06T20:03:02.000Z", "/w/looped-two", "Dritter Worker, Auftrag aus der Datei"),
	))
}

func TestIngestMarksSpawnedSessions(t *testing.T) {
	for _, order := range []string{"coordinator first", "workers first"} {
		t.Run(order, func(t *testing.T) {
			e := newEnv(t)
			writeSpawnTree(t, e)
			files := []string{"-w-alpha/" + spawner, "-w-spawned-worker/" + spawned, "-w-opened-by-hand/" + opened, "-w-looped-two/" + looped}
			if order == "workers first" {
				files = []string{files[1], files[2], files[3], files[0]}
			}
			for _, f := range files {
				run(t, e, e.projects+"/"+f+".jsonl")
			}
			actor := func(id string) string { return e.str(t, "SELECT actor FROM events WHERE id = 'claude:"+id+"'") }
			for id, want := range map[string]string{
				"p1": "automation", // spawned, prompt from a file
				"p3": "human",      // the person's own later input
				"o1": "human",      // opened by hand: no spawn command names it
				"l1": "automation", // loop over directories
				"s1": "human",
			} {
				if got := actor(id); got != want {
					t.Errorf("%s: actor %q, want %q", id, got, want)
				}
			}
		})
	}
}

func TestReclassifySpawned(t *testing.T) {
	e := newEnv(t)
	e.deps.Dispatch = dispatch.Config{Window: -1}
	writeSpawnTree(t, e)
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	e.deps.Dispatch = dispatch.Config{}
	sum, err := Reclassify(ctx, e.deps, false)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Dispatched != 2 || sum.Changed != 2 || sum.Transitions["human -> automation"] != 2 {
		t.Errorf("run: %+v", sum)
	}
	// The input kind exists for human messages only: both lose theirs.
	if sum.InputKinds != 2 || sum.InputKindsCleared != 2 {
		t.Errorf("input kinds: %d, %d cleared, want 2, 2", sum.InputKinds, sum.InputKindsCleared)
	}
	if n := e.count(t, "SELECT count(*) FROM events WHERE actor = 'automation' AND input_kind IS NOT NULL"); n != 0 {
		t.Errorf("%d automation messages keep an input kind", n)
	}
	again, err := Reclassify(ctx, e.deps, false)
	if err != nil || again.Changed != 0 {
		t.Errorf("second run: %+v, %v", again, err)
	}
	if a := e.str(t, "SELECT actor FROM events WHERE id = 'claude:p3'"); a != "human" {
		t.Errorf("the later input is %q, want human", a)
	}
}

const (
	fnCoord = "c0000000-0000-4000-8000-000000000011"
	fnOne   = "c0000000-0000-4000-8000-000000000012"
	fnTwo   = "c0000000-0000-4000-8000-000000000013"
	fnHuman = "c0000000-0000-4000-8000-000000000014"
)

// writeFunctionTree: a coordinator defines a shell function that starts a
// worker and hands it a prompt, then calls it twice in one long call (the
// targets stand behind more than the 1 KiB a tool call keeps in the archive,
// so only the raw line has them). Two workers start 17 s and 26 s after the
// call; the person opens a third session without any command.
func writeFunctionTree(t *testing.T, e *env) {
	t.Helper()
	long := strings.Repeat("x", 1300)
	tf.WriteFile(t, e.projects, "-w-fn/"+fnCoord+".jsonl", tf.Join(
		tf.User(fnCoord, "f1", "2026-10-07T20:00:00.000Z", "/w/fn", "spawn the workers"),
		tf.ToolUse(fnCoord, "f2", "2026-10-07T20:00:05.000Z", "/w/fn", "Bash", `spawn(){ herdr agent start w --cwd "$1"; herdr agent prompt w "$(cat $2)"; }`),
		tf.ToolUse(fnCoord, "f3", "2026-10-07T20:00:50.000Z", "/w/fn", "Bash", `COMMON='`+long+`'; spawn /w/fn-one /tmp/a.md; spawn /w/fn-two /tmp/b.md`),
	))
	tf.WriteFile(t, e.projects, "-w-fn-one/"+fnOne+".jsonl", tf.Join(
		tf.User(fnOne, "g1", "2026-10-07T20:01:07.000Z", "/w/fn-one", "Erster Worker, Auftrag aus der Datei a"),
	))
	tf.WriteFile(t, e.projects, "-w-fn-two/"+fnTwo+".jsonl", tf.Join(
		tf.User(fnTwo, "h1", "2026-10-07T20:01:16.000Z", "/w/fn-two", "Zweiter Worker, Auftrag aus der Datei b"),
	))
	tf.WriteFile(t, e.projects, "-w-fn-human/"+fnHuman+".jsonl", tf.Join(
		tf.User(fnHuman, "i1", "2026-10-07T20:01:10.000Z", "/w/fn-human", "Ich oeffne diese Session selbst"),
	))
}

func TestIngestMarksSpawnsThroughFunctions(t *testing.T) {
	for _, order := range []string{"coordinator first", "workers first"} {
		t.Run(order, func(t *testing.T) {
			e := newEnv(t)
			writeFunctionTree(t, e)
			files := []string{"-w-fn/" + fnCoord, "-w-fn-one/" + fnOne, "-w-fn-two/" + fnTwo, "-w-fn-human/" + fnHuman}
			if order == "workers first" {
				files = []string{files[1], files[2], files[3], files[0]}
			}
			for _, f := range files {
				run(t, e, e.projects+"/"+f+".jsonl")
			}
			// The archive keeps 1 KiB of the call: the second target is not in it.
			if n := e.count(t, "SELECT count(*) FROM events WHERE kind = 'tool_use' AND text LIKE '%/w/fn-two%'"); n != 0 {
				t.Fatalf("the stored call text holds the second target (%d), the test proves nothing", n)
			}
			for id, want := range map[string]string{"g1": "automation", "h1": "automation", "i1": "human", "f1": "human"} {
				if got := e.str(t, "SELECT actor FROM events WHERE id = 'claude:"+id+"'"); got != want {
					t.Errorf("%s: actor %q, want %q", id, got, want)
				}
			}
		})
	}
}

func TestReclassifyFunctionSpawns(t *testing.T) {
	e := newEnv(t)
	e.deps.Dispatch = dispatch.Config{Window: -1}
	writeFunctionTree(t, e)
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	e.deps.Dispatch = dispatch.Config{}
	sum, err := Reclassify(ctx, e.deps, false)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Dispatched != 2 || sum.Changed != 2 {
		t.Errorf("run: %+v", sum)
	}
	if again, err := Reclassify(ctx, e.deps, false); err != nil || again.Changed != 0 {
		t.Errorf("second run: %+v, %v", again, err)
	}
}

// TestIngestFullTextBeyondTheCut: the prompt a coordinator sends stands
// behind the first 1 KiB of a long call, which is all the archive keeps of
// the call text; the raw line has it all.
func TestIngestFullTextBeyondTheCut(t *testing.T) {
	prompt := "Bitte den Release vorbereiten und die Notizen schreiben, danach pushen"
	for _, order := range []string{"coordinator first", "worker first"} {
		t.Run(order, func(t *testing.T) {
			e := newEnv(t)
			tf.WriteFile(t, e.projects, "-w-alpha/"+coord+".jsonl", tf.Join(
				tf.ToolUse(coord, "z1", "2026-10-08T20:00:00.000Z", "/w/alpha", "Bash", `herdr agent prompt w1 "`+strings.Repeat("y", 1200)+` `+prompt+`"`),
			))
			tf.WriteFile(t, e.projects, "-w-beta/"+worker+".jsonl", tf.Join(
				tf.User(worker, "z2", "2026-10-08T20:00:04.000Z", "/w/beta", strings.Repeat("y", 1200)+" "+prompt),
			))
			files := []string{"-w-alpha/" + coord, "-w-beta/" + worker}
			if order == "worker first" {
				files = []string{files[1], files[0]}
			}
			for _, f := range files {
				run(t, e, e.projects+"/"+f+".jsonl")
			}
			if got := e.str(t, "SELECT actor FROM events WHERE id = 'claude:z2'"); got != "automation" {
				t.Errorf("actor %q, want automation", got)
			}
		})
	}
}

// TestMarkDispatchedRange: MarkDispatched changes only the inputs of its
// time range (plus the window after it), is idempotent, and does nothing
// with the detection off; the receiver of a pool calls it after an
// import.
func TestMarkDispatchedRange(t *testing.T) {
	e := newEnv(t)
	writeDispatchTree(t, e)
	on := e.deps.Dispatch
	e.deps.Dispatch = dispatch.Config{Window: -1}
	if _, err := All(ctx, e.deps); err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { return time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC).Add(mustDur(t, s)) }
	for _, tc := range []struct {
		name     string
		off      bool
		from, to string
		want     int
	}{
		{"detection off", true, "19h", "21h", 0},
		{"before", false, "18h", "19h", 0},
		{"after", false, "20h10m", "21h", 0},
		{"covering", false, "20h", "20h1m", 1},
		{"again", false, "19h", "21h", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.deps.Dispatch = on
			if tc.off {
				e.deps.Dispatch = dispatch.Config{Window: -1}
			}
			n, err := MarkDispatched(ctx, e.deps, at(tc.from), at(tc.to))
			if err != nil || n != tc.want {
				t.Errorf("MarkDispatched = %d, %v; want %d", n, err, tc.want)
			}
		})
	}
	if got := e.str(t, "SELECT actor FROM events WHERE id = 'claude:w1'"); got != "automation" {
		t.Errorf("w1 = %s", got)
	}
}

func mustDur(t *testing.T, s string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
