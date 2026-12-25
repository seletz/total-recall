package vibe

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// nativeID is the ID Vibe gives the entry of an event.
func nativeID(e model.Event) string { return strings.TrimPrefix(e.ID, soloSID+"#") }

// The name of a subagent stands only in the session that started it.
func TestSubagentName(t *testing.T) {
	for _, archived := range []bool{true, false} {
		t.Run(fmt.Sprintf("directory %v", archived), func(t *testing.T) {
			home := t.TempDir()
			vibestore.Demo(t, saveDir(t, home))
			unified := filepath.Join(saveDir(t, home), "unified")
			if !archived {
				if err := os.RemoveAll(filepath.Join(unified, vibestore.ChildID)); err != nil {
					t.Fatal(err)
				}
			}
			recs, _ := parse(t, adapter(home), filepath.Join(unified, vibestore.RootID), 0)
			var got []model.Session
			for _, r := range recs {
				if r.Session.NativeID == vibestore.ChildID {
					got = append(got, r.Session)
				}
			}
			var want []model.Session // none: it would be a session without a single event
			if archived {
				want = []model.Session{{ID: "vibe:" + vibestore.ChildID, Harness: "vibe", NativeID: vibestore.ChildID,
					ParentID: "vibe:" + vibestore.RootID, AgentName: "karte"}}
			}
			if !slices.Equal(got, want) {
				t.Errorf("subagent = %+v, want %+v", got, want)
			}
		})
	}
}

func TestForkedFrom(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, saveDir(t, home))
	for id, want := range map[string]string{vibestore.RootID: "", vibestore.ChildID: "", vibestore.ForkID: "vibe:" + vibestore.RootID} {
		recs, _ := parse(t, adapter(home), filepath.Join(saveDir(t, home), "unified", id), 0)
		ms := metas(recs)
		if got := ParseForkedFrom(ms[len(ms)-1].Raw); got != want {
			t.Errorf("%s: forked from %q, want %q", id, got, want)
		}
	}
	if got := ParseForkedFrom("no JSON"); got != "" {
		t.Errorf("forked from %q", got)
	}
}

// Vibe names the entry of a tool call after the ID the provider gave the
// call, and keeps the IDs apart only within the history it has: after a
// rewind a new call can take the ID of one that was dropped.
func TestRewoundCallIDReused(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	s.User("eins")
	first := s.Bash("peile norden", "Norden")
	s.Publish(t)
	a := adapter(home)
	before, cur := parse(t, a, s.Dir(), 0)
	s.Rewind(nativeID(events(before)[0]))
	s.User("zwei")
	again := s.Bash("peile osten", "Osten")
	again["id"] = first["id"]
	s.Publish(t)
	after, _ := parse(t, a, s.Dir(), cur)
	seen := map[string]string{}
	for _, e := range append(events(before), events(after)...) {
		if old, ok := seen[e.ID]; ok {
			t.Errorf("%s is both %q and %q; the archive would drop the second", e.ID, old, e.Text)
		}
		seen[e.ID] = e.Text
	}
}

func TestSummarize(t *testing.T) {
	const summary = "system automation: Conversation summarized\nEs ging um Norden."
	tests := []struct {
		name string
		upTo bool
		// want is what a run after the cut and one more turn reads, whole
		// what a run from the start finds.
		want, whole []string
	}{
		{"from here", false,
			[]string{summary, "message human/typed: neu", "message agent: neu!"},
			[]string{"message human/typed: q0", "message agent: a0", "message human/typed: q1", "message agent: a1",
				summary, "message human/typed: neu", "message agent: neu!"}},
		// The checkpoint is dated before entries read long ago and stands
		// in a chunk a run from the cursor has no other reason to read.
		{"up to here", true,
			[]string{summary, "message human/typed: neu", "message agent: neu!"},
			nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			s := solo(t, home, nil)
			for i := range 8 {
				s.Turn(fmt.Sprintf("q%d", i), fmt.Sprintf("a%d", i))
			}
			s.Publish(t)
			a := adapter(home)
			recs, cur := parse(t, a, s.Dir(), 0)
			s.Summarize(nativeID(events(recs)[4]), tt.upTo, "Es ging um Norden.")
			s.Publish(t)
			cut, same := parse(t, a, s.Dir(), cur)
			equalLines(t, lines(cut), tt.want[:1])
			s.Turn("neu", "neu!")
			s.Publish(t)
			recs, end := parse(t, a, s.Dir(), cur)
			equalLines(t, lines(recs), tt.want)
			if tt.upTo && same != cur {
				t.Errorf("cursor %d -> %d without a newer entry", cur, same)
			}
			if again, _ := parse(t, a, s.Dir(), end); len(events(again)) != 0 {
				t.Errorf("read again: %v", lines(again))
			}
			whole, _ := parse(t, a, s.Dir(), 0)
			if tt.whole != nil {
				equalLines(t, lines(whole), tt.whole)
			} else if got := lines(whole); len(got) != 15 || got[0] != summary || got[1] != "message human/typed: q2" {
				t.Errorf("from the start: %v", got)
			}
		})
	}
}

// Only Vibe's own marks are copies. A checkpoint a person made at a copied
// message names that message, and is no copy.
func TestImportedMark(t *testing.T) {
	for id, want := range map[string]bool{
		"imported-3": true, "checkpoint-summary-imported-3": true,
		"checkpoint-summary-imported-3-1796115660000": false, "checkpoint-rewind-imported-3": false,
		"imported-": false, "effect-imported-3": false,
	} {
		if got := (entry{ID: id}).imported(); got != want {
			t.Errorf("imported(%s) = %v, want %v", id, got, want)
		}
	}
}

// What a rewind, a summary, a /cd and a fork leave behind is known to doctor.
func TestBranchesAreNoDrift(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, saveDir(t, home))
	s := solo(t, home, nil)
	s.Turn("eins", "eins!")
	dropped := s.User("zwei")
	call := s.Bash("peile norden", "Norden")
	s.Publish(t)
	s.Rewind(dropped["id"].(string))
	s.Relocate("/home/mara/hafen")
	kept := s.User("drei")
	s.Bash("peile osten", "Osten")["id"] = call["id"]
	s.Summarize(kept["id"].(string), true, "Es ging um Norden.")
	s.Publish(t)
	r, err := adapter(home).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Sources != 4 || len(r.UnknownRecordTypes)+len(r.UnknownBlockTypes)+len(r.MissingFields) != 0 || r.Malformed.Count != 0 {
		t.Errorf("report = %+v", r)
	}
}
