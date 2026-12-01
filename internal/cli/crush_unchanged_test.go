package cli

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

// TestCrushIngestUnchanged: a second ingest --all over unchanged Crush
// databases touches no session, changes no row and leaves the revision of
// the archive (change tracking) as it was, so the analytics tool has
// nothing to reload.
func TestCrushIngestUnchanged(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	project := withCrush(t, e)
	// Crush writes title and cost into the session row after the last
	// message (the case of #455): that state comes from the cursor again.
	db, err := crushdb.Open(filepath.Join(project, ".crush", "crush.db"))
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC).Unix()
	if err := db.SetSessionUsage("s1", "Kacheln offline", 1200, 300, 0.02, t0+60); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	e.mustRun(t, "ingest", "--all")
	rev := func() int {
		return e.count(t, "SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'")
	}
	before := rev()
	out := e.mustRun(t, "ingest", "--all")
	if !strings.Contains(out, "0 new events, 0 meta records, 0 sessions touched") {
		t.Errorf("second run: %s", out)
	}
	if after := rev(); after != before {
		t.Errorf("revision %d → %d on a run without changes", before, after)
	}
}
