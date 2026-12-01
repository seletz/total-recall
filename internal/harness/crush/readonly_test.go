package crush

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// TestReadOnlyLeavesNoSideFiles: reading a Crush database that no Crush
// process has open (no -wal next to it) creates no file in Crush's data
// directory: SQLite would create crush.db-wal and -shm for a WAL database
// even when opened read-only, and could not remove them (live test of
// #429). With Crush running (-wal present) the reader joins its WAL.
func TestReadOnlyLeavesNoSideFiles(t *testing.T) {
	l := layout{t.TempDir()}
	writeProjects(t, l, "kompass")
	db := l.db("kompass")
	// The state Crush leaves when it exits: WAL mode, the last connection
	// closed, which checkpoints and removes the side files.
	c, err := crushdb.Create(db)
	must(t, err)
	must(t, c.AddSession(crushdb.Session{ID: "s1", Title: "x", CreatedAt: t0}))
	for i, text := range []string{"eins", "zwei", "drei", "vier", "fünf", "sechs"} {
		add(t, c, crushdb.Message{ID: fmt.Sprintf("m%d", i), SessionID: "s1", Role: "user", CreatedAt: t0 + int64(i), Parts: []crushdb.Part{crushdb.Text(text)}})
	}
	must(t, c.Close())
	for _, n := range []string{db + "-wal", db + "-shm"} {
		if _, err := os.Stat(n); err == nil {
			t.Fatalf("%s left after closing", filepath.Base(n))
		}
	}
	before := listDir(t, filepath.Dir(db))
	a := l.adapter()
	recs, _ := parseAll(t, a, db, 0)
	if len(events(recs)) != 6 {
		t.Fatalf("%d events", len(events(recs)))
	}
	if _, err := a.CheckFormat(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after := listDir(t, filepath.Dir(db)); !slices.Equal(before, after) {
		t.Errorf("data directory changed: %v → %v", before, after)
	}

	// A running Crush: a writer with the WAL open; its newest row is read.
	w := reopen(t, db)
	add(t, w, crushdb.Message{ID: "m9", SessionID: "s1", Role: "user", CreatedAt: t0 + 50, Parts: []crushdb.Part{crushdb.Text("noch was")}})
	if _, err := os.Stat(db + "-wal"); err != nil {
		t.Fatalf("writer without WAL: %v", err)
	}
	recs, _ = parseAll(t, a, db, 0)
	if _, ok := events(recs)["crush:m9#0"]; !ok {
		t.Error("a message in the WAL of a running Crush is not read")
	}
}
