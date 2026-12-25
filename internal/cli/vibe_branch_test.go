package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// TestVibeBranches follows a session through what Vibe can do with it,
// with an ingest after every step: a rewind in place, a /cd into the
// project of another tenant, a subagent there, a compaction, a summary, and
// a fork. Nothing already archived is lost, nothing is counted twice, and
// the parts add up to the totals (#576).
func TestVibeBranches(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	home := filepath.Join(e.dir, "vibe-home")
	kompass, wetter := filepath.Join(e.dir, "src", "kompass"), filepath.Join(e.dir, "src", "wetterwarte")
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := fmt.Fprintf(f, `
[harness.vibe]
enabled = true
homes = [%q]

[[tenant]]
name = "acme"
match = [%q]

[[tenant]]
name = "globex"
match = [%q]
`, home, kompass, wetter); err != nil {
		t.Fatal(err)
	}
	ingest := func() {
		t.Helper()
		e.mustRun(t, "ingest", "--all")
	}
	const rootID, childID, forkID = "vibe:" + vibestore.RootID, "vibe:" + vibestore.ChildID, "vibe:" + vibestore.ForkID
	saveDir := filepath.Join(home, "logs", "session")

	root := vibestore.New(saveDir, vibestore.Session{ID: vibestore.RootID, Kind: "root", Cwd: kompass, Title: "Kompass kalibrieren"})
	root.Turn("eins", "Antwort eins")
	dropped := root.User("zwei, verworfen")
	call := root.Bash("peile norden", "Norden")
	root.Publish(t)
	ingest()

	root.Rewind(dropped["id"].(string))
	root.User("zwei, neu")
	root.Bash("peile osten", "Osten")["id"] = call["id"] // see TestRewoundCallIDReused
	root.Publish(t)
	ingest()

	root.Relocate(wetter)
	root.User("drei")
	root.Add(vibestore.Entry{"type": "effect", "id": "effect-spawn", "title": "agents.spawn",
		"detail": map[string]any{"kind": "subagent", "toolName": "agents.spawn", "agentName": "karte",
			"childSessionId": vibestore.ChildID, "input": map[string]any{"task": "Prüfe die Karte"}},
		"state": map[string]any{"status": "completed"}})
	root.Add(vibestore.Entry{"type": "checkpoint", "id": "checkpoint-compaction-1", "kind": "compaction", "message": "Context compacted"})
	last := root.User("vier")
	root.Answer("Antwort vier")
	child := vibestore.New(saveDir, vibestore.Session{ID: vibestore.ChildID, Kind: "subagent", Parent: vibestore.RootID, Cwd: wetter})
	child.Turn("Prüfe die Karte", "Sie stimmt.")
	child.Publish(t)
	root.Publish(t)
	ingest()

	root.Summarize(last["id"].(string), true, "Es ging um den Kompass.")
	root.Publish(t)
	ingest()

	fork := vibestore.New(saveDir, vibestore.Session{ID: vibestore.ForkID, Kind: "fork", Parent: vibestore.RootID, Cwd: kompass, Title: "Kompass, zweiter Weg"})
	fork.Inherit("eins", "Antwort eins")
	fork.Publish(t)
	ingest()
	if n := e.count(t, "SELECT count(*) FROM sessions WHERE id = '"+forkID+"'"); n != 0 {
		t.Errorf("a fork nobody wrote in is a session of its own")
	}
	fork.Turn("fünf", "Antwort fünf")
	fork.Publish(t)
	ingest()

	// What a person typed, each once, the dropped message included.
	for q, want := range map[string]int{
		"SELECT count(*) FROM events WHERE actor = 'human' AND session_id = '" + rootID + "'": 5,
		"SELECT count(*) FROM events WHERE actor = 'human' AND session_id = '" + forkID + "'": 1,
		"SELECT count(*) FROM events WHERE actor = 'human' AND session_id LIKE 'vibe:%'":      6,
		"SELECT count(*) FROM events WHERE text = 'eins'":                                     1,
		"SELECT count(*) FROM events WHERE text = 'zwei, verworfen'":                          1,
		"SELECT count(*) FROM events WHERE text IN ('peile norden', 'peile osten')":           2,
		"SELECT count(*) FROM events WHERE kind = 'system' AND actor = 'automation'":          4, // rewind, /cd, compaction, summary
		"SELECT count(*) FROM events WHERE text LIKE '%Es ging um den Kompass.'":              1,
		// /cd moves neither project nor tenant; only the subagent has a parent.
		"SELECT count(*) FROM sessions WHERE id = '" + rootID + "' AND cwd = '" + kompass + "' AND tenant = 'acme' AND parent_id IS NULL": 1,
		"SELECT count(*) FROM sessions WHERE id = '" + forkID + "' AND cwd = '" + kompass + "' AND tenant = 'acme' AND parent_id IS NULL": 1,
		"SELECT count(*) FROM sessions WHERE id = '" + childID + "' AND parent_id = '" + rootID + "' AND agent_name = 'karte'":            1,
		"SELECT count(*) FROM events WHERE session_id = '" + childID + "' AND actor = 'peer'":                                             1,
	} {
		if got := e.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}

	span := []string{"--since", "2026-12-01", "--until", "2026-12-02", "--json"}
	type counts struct {
		Key          string `json:"key"`
		Human, Agent int
	}
	s := decode[struct {
		Total counts
		ByKey []counts `json:"by_key"`
	}](t, e.mustRun(t, append([]string{"stats", "--period", "day", "--by", "project"}, span...)...))
	var sum counts
	for _, k := range s.ByKey {
		sum.Human, sum.Agent = sum.Human+k.Human, sum.Agent+k.Agent
	}
	if sum != s.Total || s.Total.Human != 6 || len(s.ByKey) != 1 {
		t.Errorf("by project %+v, total %+v: want 6 human, all in kompass, the subagent with its parent", s.ByKey, s.Total)
	}

	w := decode[struct {
		Total struct {
			Raw int `json:"raw_seconds"`
		}
		Days []struct {
			Categories []struct {
				Raw      int `json:"raw_seconds"`
				Sessions []struct {
					ID  string
					Raw int `json:"raw_seconds"`
				}
			}
		}
	}](t, e.mustRun(t, append([]string{"stats", "--worktime", "--sessions"}, span...)...))
	raw, bySession := 0, 0
	for _, d := range w.Days {
		for _, c := range d.Categories {
			raw += c.Raw
			for _, s := range c.Sessions {
				bySession += s.Raw
				if s.ID == childID {
					t.Errorf("the subagent has working time of its own")
				}
			}
		}
	}
	if w.Total.Raw == 0 || raw != w.Total.Raw || bySession != w.Total.Raw {
		t.Errorf("working time: total %d s, categories %d s, sessions %d s", w.Total.Raw, raw, bySession)
	}

	if out := e.mustRun(t, "show", forkID); !strings.Contains(out, "forked from  "+rootID) {
		t.Errorf("show does not name the source of the fork:\n%s", out)
	}
	for id, want := range map[string]string{forkID: rootID, rootID: "", childID: ""} {
		got := decode[struct {
			From *string `json:"forked_from"`
		}](t, e.mustRun(t, "show", id, "--json"))
		if (got.From == nil) != (want == "") || got.From != nil && *got.From != want {
			t.Errorf("%s: forked_from = %v, want %q", id, got.From, want)
		}
	}
	if out := e.mustRun(t, "ingest", "--all"); !strings.Contains(out, "0 new events") || !strings.Contains(out, " 0 changed") {
		t.Errorf("a run without news finds changes:\n%s", out)
	}
}
