package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// centralArchive writes a central archive at e.db: one session ingested
// here (host "central") and the archives of host-a and host-b delivered.
func centralArchive(t *testing.T, e *testEnv) {
	t.Helper()
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Dir(e.db), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := store.Open(e.db, store.WithHost("central"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	msg := func(id, sess, at string, actor model.Actor, text string) model.Event {
		ts, _ := time.Parse(time.RFC3339, at)
		role := "user"
		if actor == model.ActorAgent {
			role = "assistant"
		}
		return model.Event{ID: id, SessionID: sess, TS: ts, Kind: model.KindMessage, Role: role, Actor: actor, Text: text}
	}
	if err := c.WriteBatch(ctx, store.SourceState{}, nil, []model.Event{msg("claude:o1", "claude:own", "2026-10-05T08:00:00Z", model.ActorHuman, "own words")}); err != nil {
		t.Fatal(err)
	}
	for i, h := range []string{"host-a", "host-b"} {
		src, err := store.Open(filepath.Join(t.TempDir(), h+".db"))
		if err != nil {
			t.Fatal(err)
		}
		var evs []model.Event
		for j := range 3 + i {
			sess := fmt.Sprintf("claude:%s-s%d", h, j%2)
			evs = append(evs, msg(fmt.Sprintf("claude:%s-h%d", h, j), sess, fmt.Sprintf("2026-10-%02dT09:%02d:00Z", 6+j, j), model.ActorHuman, "words from "+h),
				msg(fmt.Sprintf("claude:%s-a%d", h, j), sess, fmt.Sprintf("2026-10-%02dT09:%02d:30Z", 6+j, j), model.ActorAgent, "answer"))
		}
		if err := src.WriteBatch(ctx, store.SourceState{}, nil, evs); err != nil {
			t.Fatal(err)
		}
		cs, err := src.Export(ctx, store.SyncState{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Import(ctx, h, cs); err != nil {
			t.Fatal(err)
		}
		_ = src.Close()
	}
}

// TestReadByHostCLI: stats --host per host add up to stats of the whole
// archive, the cells of stats --by host add up to its total, sessions
// --host keeps one host and sessions --json names it.
func TestReadByHostCLI(t *testing.T) {
	e := newTestEnv(t)
	centralArchive(t, e)
	rng := []string{"--since", "2026-10-01", "--until", "2026-10-31"}
	total := decode[StatsJSON](t, e.mustRun(t, append([]string{"stats", "--json"}, rng...)...)).Total
	var sum ActivityJSON
	for _, h := range []string{"central", "host-a", "host-b"} {
		got := decode[StatsJSON](t, e.mustRun(t, append([]string{"stats", "--json", "--host", h}, rng...)...)).Total
		sum.Sessions += got.Sessions
		sum.Human += got.Human
		sum.Agent += got.Agent
		ss := decode[[]SessionJSON](t, e.mustRun(t, "sessions", "--json", "--host", h))
		if len(ss) == 0 {
			t.Errorf("%s: no sessions", h)
		}
		for _, s := range ss {
			if string(s.Host) != h {
				t.Errorf("%s: session %s has host %q", h, s.ID, s.Host)
			}
		}
	}
	if sum != total || total.Human != 1+3+4 {
		t.Errorf("hosts add up to %+v, archive %+v", sum, total)
	}
	series := decode[ActivitySeriesJSON](t, e.mustRun(t, append([]string{"stats", "--json", "--period", "month", "--by", "host"}, rng...)...))
	if len(series.Keys) != 3 {
		t.Errorf("keys = %v", series.Keys)
	}
	var cells ActivityJSON
	for _, a := range series.ByKey {
		cells.Human += a.Human
		cells.Agent += a.Agent
	}
	if cells.Human != total.Human || cells.Agent != total.Agent {
		t.Errorf("by host %+v, total %+v", cells, total)
	}
	if r := e.run(t, "", "stats", "--host", "host-a", "--workday"); r.code == 0 {
		t.Error("--host with --workday accepted")
	}
	show := e.mustRun(t, "show", "host-a-s0")
	if !strings.Contains(show, "host") || !strings.Contains(show, "host-a") {
		t.Errorf("show does not name the host:\n%s", show)
	}
	own := e.mustRun(t, "show", "own")
	if strings.Contains(own, "\nhost ") {
		t.Errorf("show names the host of a session ingested here:\n%s", own)
	}
}
