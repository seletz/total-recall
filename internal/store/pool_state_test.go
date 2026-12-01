package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

func TestPushStateRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	if _, ok, err := s.PushState(ctx, "https://c"); ok || err != nil {
		t.Fatalf("unknown target = %v, %v", ok, err)
	}
	want := PushRecord{Target: "https://c", ArchiveID: "abc", Sync: SyncState{Events: 7, Rev: 3, Pass: &SyncPass{Rev: 5, EventRev: 3, EventSeq: 2}},
		LastPush: ts("2026-10-01T10:00:00Z"), LastAttempt: ts("2026-10-01T10:05:00Z"), LastError: "down", Failures: 2}
	for range 2 { // insert, then update
		if err := s.SavePushState(ctx, want); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := s.PushState(ctx, "https://c")
	if err != nil || !ok || !got.Sync.Equal(want.Sync) || got.LastError != "down" || got.Failures != 2 || !got.LastPush.Equal(want.LastPush) || got.ArchiveID != "abc" {
		t.Errorf("got %+v, %v, %v", got, ok, err)
	}
	all, err := s.PushStates(ctx)
	if err != nil || len(all) != 1 {
		t.Errorf("all = %v, %v", all, err)
	}
	// Writing the push state is no change of the archive's rows.
	before, _ := s.Revision(ctx)
	_ = s.SavePushState(ctx, want)
	if after, _ := s.Revision(ctx); after != before {
		t.Errorf("revision moved: %+v -> %+v", before, after)
	}
}

func TestNoteDelivery(t *testing.T) {
	s, _ := openTestStore(t)
	skew := 2 * time.Minute
	steps := []struct {
		at   string
		skew *time.Duration
		res  ImportResult
	}{
		{"2026-10-01T10:00:00Z", nil, ImportResult{Events: 5, Sessions: 1, Renamed: 1}},
		{"2026-10-01T10:05:00Z", &skew, ImportResult{}}, // heartbeat
		{"2026-10-01T10:10:00Z", nil, ImportResult{Events: 2, Conflicts: 1}},
	}
	for _, st := range steps {
		if err := s.NoteDelivery(ctx, "host-a", ts(st.at), st.skew, st.res); err != nil {
			t.Fatal(err)
		}
	}
	hs, err := s.PoolHosts(ctx)
	if err != nil || len(hs) != 1 {
		t.Fatalf("hosts = %v, %v", hs, err)
	}
	h := hs[0]
	if h.Deliveries != 2 || h.Events != 7 || h.Renamed != 1 || h.Conflicts != 1 || !h.FirstSeen.Equal(ts("2026-10-01T10:00:00Z")) ||
		!h.LastSeen.Equal(ts("2026-10-01T10:10:00Z")) || !h.LastDelivery.Equal(ts("2026-10-01T10:10:00Z")) || h.ClockSkew == nil || *h.ClockSkew != skew {
		t.Errorf("host = %+v", h)
	}
	b, _ := json.Marshal(h)
	if !strings.Contains(string(b), `"clock_skew_ms":120000`) {
		t.Errorf("json = %s", b)
	}
}

// TestImportProvenance: a central archive records the host of each
// session; a session another host (or this machine) holds already is a
// conflict and none of its rows are written; the same source path and
// memory project key of two hosts are two rows.
func TestImportProvenance(t *testing.T) {
	central, _ := openTestStore(t)
	// The central machine ingested a session itself.
	if err := central.WriteBatch(ctx, SourceState{Path: "/src/a.jsonl", Harness: "claude", Offset: 9}, nil,
		[]model.Event{ev("claude:own-e1", "claude:own", "2026-10-01T07:00:00Z", model.ActorHuman, model.KindMessage, "user", "mine")}); err != nil {
		t.Fatal(err)
	}
	var res ImportResult
	for _, h := range []string{"a", "b"} {
		host, _ := openTestStore(t)
		fillHost(t, host, h)
		// Both hosts also carry a copy of the same session (cloned home),
		// and host-b one of the central machine's own.
		clone := []model.Event{ev("claude:clone-e1-"+h, "claude:clone", "2026-10-01T09:00:00Z", model.ActorHuman, model.KindMessage, "user", "clone "+h)}
		if h == "b" {
			clone = append(clone, ev("claude:own-e2", "claude:own", "2026-10-01T07:30:00Z", model.ActorHuman, model.KindMessage, "user", "theirs"))
		}
		if err := host.WriteBatch(ctx, SourceState{}, nil, clone); err != nil {
			t.Fatal(err)
		}
		_, r := deliver(t, host, central, "host-"+h, SyncState{}, 0)
		res.Add(r)
	}
	if res.Conflicts != 2 {
		t.Errorf("conflicts = %d, want 2 (clone on host-b, own on host-b)", res.Conflicts)
	}
	for q, want := range map[string]int{
		"SELECT count(*) FROM sessions WHERE id = 'claude:clone' AND host = 'host-a'":                     1,
		"SELECT count(*) FROM events WHERE session_id = 'claude:clone'":                                    1,
		"SELECT count(*) FROM sessions WHERE id = 'claude:own' AND host = ''":                              1,
		"SELECT count(*) FROM events WHERE session_id = 'claude:own'":                                      1,
		"SELECT count(*) FROM sessions WHERE host = 'host-a'":                                             3,
		"SELECT count(*) FROM sessions WHERE host = 'host-b'":                                             2,
		"SELECT count(*) FROM sources WHERE path = '/src/a.jsonl'":                                        3,
		"SELECT count(*) FROM sources WHERE path = '/src/a.jsonl' AND host = '' AND \"offset\" = 9":        1,
		"SELECT count(*) FROM memory_projects WHERE key = '-work-a' AND host = 'host-a'":                   1,
		"SELECT count(*) FROM events e JOIN sources s ON s.id = e.source_id WHERE s.host = 'host-b'":        3,
		"SELECT count(*) FROM events e JOIN sessions s ON s.id = e.session_id WHERE s.host = 'host-a'":     4,
	} {
		if got := countRows(t, central, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	// The ingest of the central machine still finds its own source.
	if src, ok, err := central.Source(ctx, "/src/a.jsonl"); err != nil || !ok || src.Offset != 9 {
		t.Errorf("own source = %+v, %v, %v", src, ok, err)
	}
}

func TestPushBacklogAndHosts(t *testing.T) {
	c := centralWithHosts(t)
	hs, err := c.Hosts(ctx)
	if err != nil || strings.Join(hs, ",") != "central,host-a,host-b" {
		t.Errorf("hosts = %v, %v", hs, err)
	}
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	b, err := host.PushBacklog(ctx, SyncState{})
	if err != nil || b.Events != 3 || b.Meta != 2 || b.Memory != 4 || b.Changed != 0 || b.Total() != 9 {
		t.Errorf("backlog of nothing pushed = %+v, %v", b, err)
	}
	central, _ := openTestStore(t)
	st, _ := deliver(t, host, central, "host-a", SyncState{}, 0)
	if b, _ := host.PushBacklog(ctx, st); b.Total() != 0 {
		t.Errorf("backlog after a push = %+v", b)
	}
	if _, err := host.SetEventActors(ctx, []ActorChange{{ID: "claude:a-e1", Actor: model.ActorAutomation}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := host.PushBacklog(ctx, st); b.Changed != 1 || b.Total() != 1 {
		t.Errorf("backlog after a change = %+v", b)
	}
}
