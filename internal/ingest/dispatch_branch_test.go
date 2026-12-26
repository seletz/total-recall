package ingest

import (
	"testing"

	"github.com/seletz/total-recall/internal/dispatch"
	tf "github.com/seletz/total-recall/internal/testfixture"
)

// TestSpawnedByBranchSameAtIngestAndReclassify (#605): the start command names
// a branch, not a directory. The spawn rule looks at the branch the prompt
// arrived on, so a worker that switches branches later is classified the
// same by the ingest, whenever it reads the transcript, and by reindex
// --actors.
func TestSpawnedByBranchSameAtIngestAndReclassify(t *testing.T) {
	const (
		coordinator = "c0000000-0000-4000-8000-000000000021"
		starter     = "c0000000-0000-4000-8000-000000000022"
		named       = "feat/kompass-karte"
	)
	user := func(id, at, branch, text string) tf.Line {
		l := tf.User(starter, id, at, "/w/kompass", text)
		l["gitBranch"] = branch
		return l
	}
	tests := []struct {
		name           string
		first, later   string // branch of the first prompt and of the later input
		wholeFileAtEnd bool   // the transcript is read only after the switch
		want           string // actor of the first prompt
	}{
		{"switches away, read before", named, "feat/wetterwarte", false, "automation"},
		{"switches away, read after", named, "feat/wetterwarte", true, "automation"},
		{"stays on the branch", named, named, true, "automation"},
		{"switches to the named branch, read before", "develop", named, false, "human"},
		{"switches to the named branch, read after", "develop", named, true, "human"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			call := tf.ToolUse(coordinator, "b1", "2026-10-09T20:00:00.000Z", "/w/alpha", "Bash",
				`herdr agent start w --branch `+named+` && herdr agent prompt w "$(cat /tmp/auftrag.md)"`)
			coordPath := tf.WriteFile(t, e.projects, "-w-alpha/"+coordinator+".jsonl", tf.Join(call))
			first := tf.Join(user("b2", "2026-10-09T20:00:05.000Z", tt.first, "# Task: Karte zeichnen"))
			later := tf.Join(user("b3", "2026-10-09T21:00:00.000Z", tt.later, "weiter"))
			if tt.wholeFileAtEnd {
				first, later = first+later, ""
			}
			path := tf.WriteFile(t, e.projects, "-w-kompass/"+starter+".jsonl", first)
			run(t, e, coordPath)
			run(t, e, path)
			if later != "" {
				tf.AppendFile(t, path, later)
				run(t, e, path)
			}
			actor := func() string { return e.str(t, "SELECT actor FROM events WHERE id = 'claude:b2'") }
			if got := actor(); got != tt.want {
				t.Errorf("ingest: actor %q, want %q", got, tt.want)
			}
			before := actor()
			e.deps.Dispatch = dispatch.Config{}
			sum, err := Reclassify(ctx, e.deps, false)
			if err != nil {
				t.Fatal(err)
			}
			if got := actor(); got != before || sum.Changed != 0 {
				t.Errorf("reindex: actor %q after %q, %d changed", got, before, sum.Changed)
			}
		})
	}
}
