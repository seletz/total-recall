package vibestore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The reader below does what docs/explanation/vibe-format.md says a reader
// has to do, and nothing else: CURRENT names the generation, its manifest
// names the documents and chunks.

type stored struct {
	current, manifest, projection, runtime map[string]any
	entries                                []map[string]any
}

func document(t *testing.T, path, wantSHA string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := strings.CutSuffix(string(b), "\n")
	if !ok {
		t.Fatalf("%s does not end in a newline", path)
	}
	if sum := sha256.Sum256([]byte(body)); wantSHA != "" && hex.EncodeToString(sum[:]) != wantSHA {
		t.Fatalf("%s: sha256 of the body without the newline is not %s", path, wantSHA)
	}
	return []byte(body)
}

func object(t *testing.T, path, wantSHA string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(document(t, path, wantSHA), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func read(t *testing.T, dir string) stored {
	t.Helper()
	s := stored{current: object(t, filepath.Join(dir, "CURRENT"), "")}
	gen := filepath.Join(dir, "generations", s.current["generation"].(string))
	s.manifest = object(t, filepath.Join(gen, "manifest.json"), s.current["manifest_sha256"].(string))
	load := func(key string) map[string]any {
		f := s.manifest[key].(map[string]any)
		return object(t, filepath.Join(gen, f["path"].(string)), f["sha256"].(string))
	}
	s.projection, s.runtime = load("projection_state"), load("runtime_state")
	for _, c := range s.manifest["projection_state"].(map[string]any)["chunks"].([]any) {
		var part []map[string]any
		if err := json.Unmarshal(document(t, filepath.Join(dir, "chunks", c.(string)+".json"), c.(string)), &part); err != nil {
			t.Fatal(err)
		}
		s.entries = append(s.entries, part...)
	}
	return s
}

func (s stored) session() map[string]any {
	return s.projection["snapshot"].(map[string]any)["session"].(map[string]any)
}

func (s stored) inputTokens() float64 {
	return s.session()["tokenUsage"].(map[string]any)["inputTokens"].(float64)
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestDemoReadsAsDocumented(t *testing.T) {
	saveDir := t.TempDir()
	Demo(t, saveDir)
	for _, tc := range []struct {
		id, kind, parent string
		types            string
		hasMeta          bool
	}{
		{RootID, "root", "", "message reasoning message effect message checkpoint message effect agent_result message checkpoint", true},
		{ChildID, "subagent", RootID, "message effect message", false},
		{ForkID, "fork", RootID, "message message message message", true},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			dir := filepath.Join(saveDir, "unified", tc.id)
			s := read(t, dir)
			if got := s.current["store_format"]; got != Format {
				t.Errorf("store_format = %v", got)
			}
			var types []string
			seen := map[string]bool{}
			for _, e := range s.entries {
				types = append(types, e["type"].(string))
				id := e["id"].(string)
				if seen[id] {
					t.Errorf("entry id %s twice in one session", id)
				}
				seen[id] = true
				if e["sessionId"] != tc.id {
					t.Errorf("entry %s has sessionId %v", id, e["sessionId"])
				}
			}
			if got := strings.Join(types, " "); got != tc.types {
				t.Errorf("types = %s\nwant    %s", got, tc.types)
			}
			identity := s.runtime["identity"].(map[string]any)
			if identity["kind"] != tc.kind {
				t.Errorf("kind = %v", identity["kind"])
			}
			if parent, _ := identity["parent_session_id"].(string); parent != tc.parent {
				t.Errorf("parent = %q, want %q", parent, tc.parent)
			}
			if _, err := os.Stat(filepath.Join(dir, "meta.json")); (err == nil) != tc.hasMeta {
				t.Errorf("meta.json: %v, want present = %v", err, tc.hasMeta)
			}
		})
	}
}

// Entry IDs of effects repeat across sessions, so an event ID needs the
// session ID.
func TestEffectIDsRepeatAcrossSessions(t *testing.T) {
	saveDir := t.TempDir()
	Demo(t, saveDir)
	ids := map[string]int{}
	for _, id := range []string{RootID, ChildID} {
		for _, e := range read(t, filepath.Join(saveDir, "unified", id)).entries {
			ids[e["id"].(string)]++
		}
	}
	for id, n := range ids {
		if n > 1 {
			if !strings.HasPrefix(id, "effect-") {
				t.Errorf("%s repeats, want only effects", id)
			}
			return
		}
	}
	t.Error("no repeated effect id in the fixture")
}

// A fork copies the messages of its source as imported-N; its token usage
// starts at zero.
func TestForkMarksInheritedEntries(t *testing.T) {
	saveDir := t.TempDir()
	Demo(t, saveDir)
	s := read(t, filepath.Join(saveDir, "unified", ForkID))
	var own, inherited int
	for _, e := range s.entries {
		if strings.HasPrefix(e["id"].(string), "imported-") {
			inherited++
			if e["turnId"] != nil || e["source"] != "harness" {
				t.Errorf("inherited entry %v has a turn or the source of an input", e["id"])
			}
		} else {
			own++
		}
	}
	if own != 2 || inherited != 2 {
		t.Errorf("own = %d, inherited = %d, want 2 and 2", own, inherited)
	}
	if got := s.inputTokens(); got != 1200 {
		t.Errorf("input tokens = %v, want those of the fork's own call", got)
	}
}

// The usage of a call is only in the journal, keyed by the action that made
// the answer; the calls of the segments left never exceed the session total.
func TestJournalUsageMapsToAnswers(t *testing.T) {
	saveDir := t.TempDir()
	Demo(t, saveDir)
	dir := filepath.Join(saveDir, "unified", RootID)
	s := read(t, dir)
	answers := map[string]bool{}
	for _, e := range s.entries {
		answers[e["id"].(string)] = true
	}
	var calls int
	var sum float64
	for _, name := range names(t, filepath.Join(dir, "journal")) {
		b, err := os.ReadFile(filepath.Join(dir, "journal", name))
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(b)) {
			var r struct {
				Type    string `json:"type"`
				Payload struct {
					ActionID string `json:"action_id"`
					Result   struct {
						Type   string `json:"type"`
						Result struct {
							Usage map[string]float64 `json:"usage"`
						} `json:"result"`
					} `json:"result"`
				} `json:"payload"`
			}
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatal(err)
			}
			if r.Type != "action_result" || r.Payload.Result.Type != "completion_succeeded" {
				continue
			}
			calls++
			sum += r.Payload.Result.Result.Usage["input_tokens"]
			if !answers["assistant-"+r.Payload.ActionID] {
				t.Errorf("no answer for action %s", r.Payload.ActionID)
			}
		}
	}
	if calls == 0 {
		t.Fatal("no usage in the journal")
	}
	if total := s.inputTokens(); sum >= total {
		t.Errorf("journal has %v input tokens, want less than the total %v: older segments are gone", sum, total)
	}
}

// A rewind in place shortens the history while the sequence and the token
// total go on; the store keeps two generations and two journal segments.
func TestRewindInPlace(t *testing.T) {
	saveDir := t.TempDir()
	s := New(saveDir, Session{ID: RootID, Kind: "root", Cwd: "/home/mara/kompass"})
	s.Turn("Erste Peilung", "Norden.")
	s.Turn("Zweite Peilung", "Osten.")
	s.Publish(t)
	before := read(t, s.Dir())
	cut := before.entries[2]["id"].(string)
	s.Rewind(cut)
	s.Publish(t)
	after := read(t, s.Dir())
	if b, a := before.current["snapshot_sequence"].(float64), after.current["snapshot_sequence"].(float64); a <= b {
		t.Errorf("sequence went from %v to %v", b, a)
	}
	if len(after.entries) != 3 || after.entries[2]["kind"] != "rewind" {
		t.Errorf("entries after the rewind: %v", after.entries)
	}
	if before.inputTokens() != after.inputTokens() {
		t.Errorf("tokens went from %v to %v", before.inputTokens(), after.inputTokens())
	}
	s.Turn("Neue Peilung", "Westen.")
	s.Publish(t)
	for _, sub := range []string{"generations", "journal"} {
		if got := names(t, filepath.Join(s.Dir(), sub)); len(got) != 2 {
			t.Errorf("%s = %v, want the newest two", sub, got)
		}
	}
	if got := read(t, s.Dir()).entries; len(got) != 5 {
		t.Errorf("%d entries after the new turn, want 5", len(got))
	}
}

// TestStoreSettings: a store for a program says when it starts, how long its
// steps take, which model answers and what a call costs, and is written
// without a test.
func TestStoreSettings(t *testing.T) {
	start := time.Date(2026, 8, 7, 14, 5, 0, 0, time.UTC)
	s := New(t.TempDir(), Session{ID: RootID, Kind: "root", Cwd: "/home/mara/kompass", Start: start, Model: "kompass-gross",
		Call: Usage{Input: 5000, Cached: 4000, Output: 300}})
	if e := s.User("Hallo"); e["createdAt"] != start.Add(time.Second).UnixMilli() {
		t.Errorf("first entry at %v, want one second after %s", e["createdAt"], start)
	}
	s.Wait(40 * time.Second)
	s.Answer("Hallo.")
	if got, want := s.entries[1]["createdAt"], start.Add(42*time.Second).UnixMilli(); got != want {
		t.Errorf("entry after a pause of 40 s at %v, want %d", got, want)
	}
	if err := s.Write(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.Dir(), "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"start_time":"2026-08-07T14:05:00Z"`, `"model_name":"kompass-gross"`,
		`"token_usage":{"cached_input_tokens":4000,"input_tokens":5000,"output_tokens":300,"total_tokens":5300}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("meta.json lacks %s:\n%s", want, b)
		}
	}
}

// TestWriteError: Write returns what went wrong instead of ending a test.
func TestWriteError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(file, Session{ID: RootID, Kind: "root"})
	s.User("Hallo")
	if err := s.Write(); err == nil {
		t.Error("no error for a save_dir that is a file")
	}
}
