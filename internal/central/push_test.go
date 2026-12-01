package central

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// flaky passes n sends through, then fails every one.
type flaky struct {
	Transport
	n int
}

func (f *flaky) Send(ctx context.Context, cs store.Changeset) (store.ImportResult, error) {
	if f.n <= 0 {
		return store.ImportResult{}, errors.New("connection reset")
	}
	f.n--
	return f.Transport.Send(ctx, cs)
}

// count tells how many sends went through.
type count struct {
	Transport
	sends, blobOnly int
}

func (c *count) Send(ctx context.Context, cs store.Changeset) (store.ImportResult, error) {
	c.sends++
	if cs.Empty() && len(cs.Blobs) > 0 {
		c.blobOnly++
	}
	return c.Transport.Send(ctx, cs)
}

func humanTotal(t *testing.T, s *store.Store) int {
	t.Helper()
	st, err := s.Stats(ctx, store.StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	return st.Total.Human
}

// TestPushOfflineResumes: the receiver is down, then fails in the
// middle of a push; nothing is lost and nothing counted twice, the state
// stays at the last acknowledged changeset.
func TestPushOfflineResumes(t *testing.T) {
	central := openStore(t)
	ts, _ := newServer(t, central, map[string]string{"host-a": "token-a"}, 0)
	host := hostArchive(t, "a", 25)
	saved := 0
	var st State
	opts := PushOptions{Batch: 4, Save: func(State) error { saved++; return nil }}

	down := &Client{URL: "https://127.0.0.1:1", Token: "token-a", HTTP: ts.Client()}
	if _, err := Push(ctx, host, down, &st, opts); err == nil {
		t.Fatal("push to a receiver that is down: no error")
	}
	if st.Sync.Events != 0 || saved != 0 {
		t.Errorf("state moved without acknowledgement: %+v", st.Sync)
	}

	if _, err := Push(ctx, host, &flaky{Transport: client(ts, "token-a"), n: 3}, &st, opts); err == nil {
		t.Fatal("push through a broken connection: no error")
	}
	if st.Sync.Events == 0 || st.Sync.Events >= 25 {
		t.Errorf("state after the break = %+v, want in between", st.Sync)
	}
	sum, err := Push(ctx, host, client(ts, "token-a"), &st, opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := humanTotal(t, central); got != 25 {
		t.Errorf("central human events = %d, want 25", got)
	}
	if sum.Received.Events+0 > 25 || sum.Events == 0 {
		t.Errorf("resume summary = %+v", sum)
	}
	// Nothing new: no changeset, or one heartbeat.
	c := &count{Transport: client(ts, "token-a")}
	if _, err := Push(ctx, host, c, &st, opts); err != nil || c.sends != 0 {
		t.Errorf("nothing new: %d sends, %v", c.sends, err)
	}
	if _, err := Push(ctx, host, c, &st, PushOptions{Heartbeat: true}); err != nil || c.sends != 1 {
		t.Errorf("heartbeat: %d sends, %v", c.sends, err)
	}
}

// TestPushBlobsAhead: blobs the central archive lacks travel ahead in
// changesets of at most MaxBlobBytes, blobs it holds not at all.
func TestPushBlobsAhead(t *testing.T) {
	central := openStore(t)
	ts, _ := newServer(t, central, map[string]string{"host-a": "token-a"}, 0)
	host := openStore(t)
	var evs []model.Event
	for i := range 6 {
		evs = append(evs, model.Event{ID: fmt.Sprintf("claude:e%d", i), SessionID: "claude:s1", TS: time.Date(2026, 10, 1, 8, 0, i, 0, time.UTC),
			Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "img",
			Attachments: []model.Attachment{{MediaType: "image/png", Data: fmt.Appendf(nil, "%0100d", i)}}})
	}
	if err := host.WriteBatch(ctx, store.SourceState{}, nil, evs); err != nil {
		t.Fatal(err)
	}
	c := &count{Transport: client(ts, "token-a")}
	var st State
	sum, err := Push(ctx, host, c, &st, PushOptions{MaxBlobBytes: 250})
	if err != nil {
		t.Fatal(err)
	}
	if sum.BlobsSent != 6 || c.blobOnly != 3 || sum.Received.Blobs != 6 {
		t.Errorf("summary = %+v, %d blob-only changesets, want 6 blobs in 3", sum, c.blobOnly)
	}
	if n, _ := central.Stats(ctx, store.StatsFilter{}); n.Total.Human != 6 {
		t.Errorf("central = %+v", n.Total)
	}
}

// TestDirTransport: a host without a network path writes changeset
// files; the central archive imports them in order, twice without harm,
// and refuses a file of another host when one is named.
func TestDirTransport(t *testing.T) {
	dir := t.TempDir()
	host := hostArchive(t, "a", 9)
	var st State
	tick := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	d := &Dir{Path: dir, Host: "host-a", ArchiveID: "abc", Now: func() time.Time { tick = tick.Add(time.Second); return tick }}
	if _, err := Push(ctx, host, d, &st, PushOptions{Batch: 4, Heartbeat: true}); err != nil {
		t.Fatal(err)
	}
	files, err := ChangesetFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 { // the blob ahead, then 3 batches
		t.Fatalf("files = %v", files)
	}
	central := openStore(t)
	if _, _, err := ImportFile(ctx, central, files[0], "host-b", 0, store.ImportOptions{}); err == nil {
		t.Error("a file of host-a imported as host-b")
	}
	for range 2 {
		for _, f := range files {
			h, _, err := ImportFile(ctx, central, f, "", 0, store.ImportOptions{})
			if err != nil || h != "host-a" {
				t.Fatalf("%s: %s, %v", f, h, err)
			}
		}
	}
	if got := humanTotal(t, central); got != 9 {
		t.Errorf("central human events = %d, want 9", got)
	}
}

func TestBackoff(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 0, 1: time.Minute, 2: 2 * time.Minute, 4: 8 * time.Minute, 7: time.Hour, 50: time.Hour} {
		if got := Backoff(n); got != want {
			t.Errorf("Backoff(%d) = %s, want %s", n, got, want)
		}
	}
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		st   State
		want bool
	}{
		{State{}, true},
		{State{Failures: 2, LastAttempt: now.Add(-time.Minute)}, false},
		{State{Failures: 2, LastAttempt: now.Add(-2 * time.Minute)}, true},
	} {
		if got := Due(tc.st, now); got != tc.want {
			t.Errorf("%+v.Due = %v", tc.st, got)
		}
	}
}

func TestLegacyStateFile(t *testing.T) {
	dir := t.TempDir()
	a, b := StatePath(dir, "id1", "https://x"), StatePath(dir, "id2", "https://x")
	if a == b || a == StatePath(dir, "id1", "https://y") {
		t.Error("state paths shared between archives or targets")
	}
	if _, ok, err := LoadLegacyState(a); ok || err != nil {
		t.Fatalf("missing state = %v, %v", ok, err)
	}
	// A file as push wrote it before schema v13.
	legacy := `{"target":"https://x","archive_id":"id1","sync":{"events":7,"meta":1,"memory":0,"rev":3},"last_error":"down","failures":2}`
	if err := os.WriteFile(a, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok, err := LoadLegacyState(a)
	if err != nil || !ok || got.Sync.Events != 7 || got.Sync.Rev != 3 || got.Failures != 2 || got.LastError != "down" {
		t.Errorf("loaded = %+v, %v, %v", got, ok, err)
	}
}

func TestLock(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locks")
	unlock, ok, err := Lock(dir, "id1")
	if err != nil || !ok {
		t.Fatalf("first lock: %v %v", ok, err)
	}
	if _, ok, err := Lock(dir, "id1"); err != nil || ok {
		t.Errorf("second lock: %v %v, want held", ok, err)
	}
	if u, ok, _ := Lock(dir, "id2"); !ok {
		t.Error("another archive is locked out")
	} else {
		u()
	}
	unlock()
	if u, ok, _ := Lock(dir, "id1"); !ok {
		t.Error("lock not released")
	} else {
		u()
	}
}

// TestPushCountsSessionsOnce: a session whose events travel in several
// changesets counts once in the summary.
func TestPushCountsSessionsOnce(t *testing.T) {
	central := openStore(t)
	ts, _ := newServer(t, central, map[string]string{"host-a": "token-a"}, 0)
	host := hostArchive(t, "a", 10) // one session
	var st State
	sum, err := Push(ctx, host, client(ts, "token-a"), &st, PushOptions{Batch: 3})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Sessions != 1 || sum.Events != 10 || sum.Changesets < 4 {
		t.Errorf("summary = %+v, want 1 session in several changesets", sum)
	}
}
