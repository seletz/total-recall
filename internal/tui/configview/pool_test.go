package configview

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// poolArchive copies the small fixture and records a push to a central
// archive (behind by the fixture's last two events, one failure) and
// what a receiver got from two hosts, one with a clock 2 minutes ahead.
func poolArchive(t *testing.T) string {
	t.Helper()
	_, src := fixturedb.Small(t)
	db := filepath.Join(t.TempDir(), "archive.db")
	raw, err := sql.Open("sqlite", "file:"+src+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("VACUUM INTO ?", db); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()
	var events int64
	if _, rows, err := st.Query(ctx, "SELECT max(seq) - 2 FROM events"); err == nil {
		events = rows[0][0].(int64)
	}
	at := tuitest.Clock().Add(-3 * time.Hour)
	if err := st.SavePushState(ctx, store.PushRecord{Target: "https://central.example:8787", ArchiveID: "x",
		Sync: store.SyncState{Events: events, Meta: 1 << 40, Memory: 1 << 40, Rev: 1 << 40}, LastPush: at, LastAttempt: at,
		LastError: "central: connection refused", Failures: 1}); err != nil {
		t.Fatal(err)
	}
	skew := 2 * time.Minute
	for _, h := range []struct {
		host string
		skew *time.Duration
		res  store.ImportResult
	}{
		{"host-a", nil, store.ImportResult{Events: 120, Sessions: 3}},
		{"host-b", &skew, store.ImportResult{Events: 40, Sessions: 1, Conflicts: 1}},
	} {
		if err := st.NoteDelivery(ctx, h.host, at, h.skew, h.res); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// TestPoolPage: the pool page shows up only where the live sync is in use
// and lists the push of this host with its backlog and failure, and the
// hosts that delivered here with their deliveries, conflicts and clocks.
func TestPoolPage(t *testing.T) {
	plain := newTestEnv(t, "")
	m := drive(t, New(plain.options(t)), "shift+tab")
	requireContains(t, frame(m), "[setup]")
	requireLacks(t, frame(m), "pool")

	h := newTestEnvWith(t, "", poolArchive(t))
	m = drive(t, New(h.options(t)), "shift+tab")
	f := frame(m)
	requireContains(t, f, "[pool]")
	requireRow(t, f, "push", "off")
	requireRow(t, f, "target", "https://central.example:8787")
	requireRow(t, f, "last push", "")
	requireRow(t, f, "backlog", "2 events, 0 meta records, 0 memory versions, 0 changed rows")
	requireRow(t, f, "failures", "1 since the last push  central: connection refused")
	requireContains(t, f, "2 hosts deliver to this archive", "HOST", "LAST SEEN", "CLOCK",
		"host-a", "unknown", "host-b", "+2m0s")
}
