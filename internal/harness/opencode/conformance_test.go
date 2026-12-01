package opencode

import (
	"path/filepath"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/harnesstest"
)

func dbIn(dir string) string { return filepath.Join(dir, "opencode.db") }

// conformanceFixture is a session that OpenCode goes on writing: Build has
// a finished turn, Grow adds a prompt, a turn still streaming and a shell
// command after it, Finish completes the turn (which bumps its row's
// change time, as OpenCode does on every update).
var conformanceFixture = harnesstest.CursorFixture{
	Build: func(t testing.TB, dir string) {
		f := createFixture(t, dbIn(dir))
		f.session(fxSession{ID: "ses_k", Title: "Kompass", Created: t0})
		f.message("ses_k", "msg_01", "user", 1, t0+10, 0, userData(t0+10, "Lies die Karte"))
		f.message("ses_k", "msg_02", "assistant", 2, t0+20, t0+40, assistantData(t0+20, t0+40, nil))
		f.part("ses_k", "msg_02", 0, "text", "", t0+21, 0, map[string]any{"type": "text", "text": "Gelesen."})
	},
	Grow: func(t testing.TB, dir string) {
		f := openFixture(t, dbIn(dir))
		f.message("ses_k", "msg_03", "user", 3, t0+100, 0, userData(t0+100, "Und das Wetter?"))
		f.message("ses_k", "msg_04", "assistant", 4, t0+110, t0+115, assistantData(t0+110, 0, nil))
		f.part("ses_k", "msg_04", 0, "text", "", t0+111, 0, map[string]any{"type": "text", "text": "Ich schau"})
		f.message("ses_k", "msg_05", "shell", 5, t0+120, 0, map[string]any{
			"time": map[string]any{"created": t0 + 120, "completed": t0 + 121}, "shellID": "sh_1",
			"command": "wetterwarte --heute", "status": "exited", "exit": 0,
			"output": map[string]any{"output": "sonnig", "cursor": 6, "size": 6},
		})
	},
	Finish: func(t testing.TB, dir string) {
		f := openFixture(t, dbIn(dir))
		f.exec(`UPDATE session_part SET data = ?, time_updated = ? WHERE message_id = 'msg_04'`,
			js(t, map[string]any{"type": "text", "text": "Sonnig."}), t0+200)
		f.updateMessage("msg_04", t0+201, assistantData(t0+110, t0+201, nil))
	},
}

func TestConformance(t *testing.T) {
	harnesstest.RunCursor(t, func(dir string) harness.Adapter { return New(dbIn(dir)) }, conformanceFixture)
}

func TestIsCursorSource(t *testing.T) {
	var a harness.Adapter = New("")
	if _, ok := a.(harness.CursorSource); !ok {
		t.Error("Adapter is not a harness.CursorSource")
	}
}

func TestCursorAfterReplacedDatabase(t *testing.T) {
	// A cursor newer than every change in the database cannot belong to
	// it (the database was replaced or reset): read from the start.
	f := newFixture(t)
	f.session(fxSession{ID: "ses_a", Created: t0})
	f.message("ses_a", "msg_u", "user", 1, t0+10, 0, userData(t0+10, "eins"))
	recs, end := collect(t, New(f.path), f.path, t0+1_000_000)
	if len(events(recs)) != 1 || end != t0+10 {
		t.Errorf("stale cursor: %d events, cursor %d; want 1 event, cursor %d", len(events(recs)), end, t0+10)
	}
}
