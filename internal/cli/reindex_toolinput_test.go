package cli

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

// TestReindexToolInput: the tool calls of an archive written before #582
// hold the JSON of the arguments; reindex --tool-input turns it into the
// path or command, after which stats --tools --path finds them.
func TestReindexToolInput(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	project := withCrush(t, e)
	cdb, err := crushdb.Open(filepath.Join(project, ".crush", "crush.db"))
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 10, 19, 9, 1, 0, 0, time.UTC).Unix()
	_, err = cdb.AddMessage(crushdb.Message{ID: "m3", SessionID: "s1", Role: "assistant", Model: "glm-5", CreatedAt: t0, FinishedAt: t0 + 1,
		Parts: []crushdb.Part{crushdb.ToolCall("c1", "view", `{"file_path":"tiles/loader.go"}`), crushdb.Finish("tool_use", t0+1)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := cdb.Close(); err != nil {
		t.Fatal(err)
	}
	e.mustRun(t, "ingest", "--all")
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	res, err := db.Exec(`UPDATE events SET text = '{"file_path":"tiles/loader.go"}' WHERE kind = 'tool_use' AND session_id LIKE 'crush:%'`)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("%d old tool calls, want 1", n)
	}
	found := func() int {
		r := decode[struct {
			Total int `json:"total"`
		}](t, e.mustRun(t, "stats", "--tools", "--path", "tiles/loader.go", "--json"))
		return r.Total
	}
	if n := found(); n != 0 {
		t.Fatalf("before: %d calls found", n)
	}
	out := e.mustRun(t, "reindex", "--tool-input", "--dry-run")
	if !strings.Contains(out, "1 tool calls, 1 would change") {
		t.Errorf("dry run = %q", out)
	}
	if n := found(); n != 0 {
		t.Errorf("dry run wrote: %d calls found", n)
	}
	out = e.mustRun(t, "reindex", "--tool-input")
	if !strings.Contains(out, "1 tool calls, 1 changed") {
		t.Errorf("reindex = %q", out)
	}
	if n := found(); n != 1 {
		t.Errorf("after: %d calls found, want 1", n)
	}
	if n := e.count(t, "SELECT count(*) FROM events_fts WHERE events_fts MATCH 'file_path'"); n != 0 {
		t.Errorf("full-text index still has %d entries with the JSON", n)
	}
	if out := e.mustRun(t, "reindex", "--tool-input"); !strings.Contains(out, ", 0 changed") {
		t.Errorf("second run = %q", out)
	}
	if out := e.mustRun(t, "reindex", "--tool-input", "--actors"); !strings.Contains(out, "reindex --actors") || !strings.Contains(out, "reindex --tool-input") {
		t.Errorf("both = %q", out)
	}
}
