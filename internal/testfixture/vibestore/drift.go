package vibestore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Session IDs of Drift.
const (
	// DriftID holds entries no reader knows.
	DriftID = "0c0a5500-0000-4000-8000-00000000d001"
	// LogID is in a store format newer than any known one.
	LogID = "0c0a5500-0000-4000-8000-00000000d002"
	// TargetID ran on the experimental "target" runtime.
	TargetID = "0c0a5500-0000-4000-8000-00000000d003"
	// ImportID holds nothing but messages imported from another tool.
	ImportID = "0c0a5500-0000-4000-8000-00000000d004"
)

// Drift writes what a later Vibe might, and what a reader leaves out, below
// saveDir: DriftID with an unknown entry type, content block and tool state;
// LogID as store_format_minor 12 with layout "log"; TargetID of the other
// runtime; ImportID; and a session of the old format.
func Drift(t testing.TB, saveDir string) {
	t.Helper()
	const cwd = "/home/mara/kompass"
	drift := New(saveDir, Session{ID: DriftID, Kind: "root", Cwd: cwd, Title: "Peilung"})
	drift.User("Peile den Hafen an")
	drift.Add(Entry{"type": "hologram", "id": "hologram-1"})
	drift.Add(Entry{"type": "message", "id": "assistant-video", "role": "assistant", "source": "harness",
		"content": []any{map[string]any{"type": "video"}}})
	drift.Tool("file_system.bash", map[string]any{"command": "peile"}, "")["state"] = map[string]any{"status": "paused"}
	drift.Publish(t)

	log := New(saveDir, Session{ID: LogID, Kind: "root", Cwd: cwd})
	log.Turn("Und weiter?", "Weiter.")
	log.Publish(t)
	SetCurrent(t, log.Dir(), map[string]any{"store_format_minor": 12, "layout": "log", "generation": nil})

	target := filepath.Join(saveDir, "unified", TargetID)
	write(t, filepath.Join(target, "meta.json"), encode(t, map[string]any{"session_id": TargetID, "runtime": "target"}))
	write(t, filepath.Join(target, "target", "session.json"), encode(t, map[string]any{}))

	imported := New(saveDir, Session{ID: ImportID, Kind: "root", Cwd: cwd, ImportedFrom: "claude"})
	imported.Inherit("Alte Frage", "Alte Antwort")
	imported.Publish(t)

	write(t, filepath.Join(saveDir, "session_20260101_090000_abcd1234", "messages.jsonl"), []byte("{}\n"))
}

// SetCurrent changes keys of CURRENT of the session in dir; a nil value
// removes the key.
func SetCurrent(t testing.TB, dir string, change map[string]any) {
	t.Helper()
	p := filepath.Join(dir, "CURRENT")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var cur map[string]any
	if err := json.Unmarshal(b, &cur); err != nil {
		t.Fatal(err)
	}
	for k, v := range change {
		if v == nil {
			delete(cur, k)
		} else {
			cur[k] = v
		}
	}
	write(t, p, encode(t, cur))
}
