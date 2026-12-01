package central_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// TestPoolCentralMatchesReference pushes both hosts of the demo pool over
// TLS into a receiver that reclassifies after every import: the central
// archive has exactly the numbers of the reference archive (all
// transcripts on one machine), in total and per day.
func TestPoolCentralMatchesReference(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the demo pool")
	}
	ctx := context.Background()
	pool := fixturedb.DemoPool(t)
	loc, _ := time.LoadLocation("Europe/Berlin")
	f := store.StatsFilter{Location: loc}
	stats := func(path string) store.Stats {
		s, err := store.OpenReadOnly(path, store.WithLocation(loc))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		st, err := s.Stats(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}

	// A central archive of its own: the pool's central.db is already filled.
	cs, err := store.Open(filepath.Join(t.TempDir(), "central.db"), store.WithLocation(loc))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	deps := ingest.Deps{Store: cs, Adapters: []harness.Adapter{claude.New("")}}
	hosts := central.Hosts{}
	for _, h := range demo.PoolHosts {
		hosts[central.HashToken("token-"+h)] = h
	}
	srv := &central.Server{Store: cs, Hosts: func() central.Hosts { return hosts },
		AfterImport: func(ctx context.Context, _ string, res store.ImportResult) (int, error) {
			from, _ := time.Parse(time.RFC3339Nano, res.From)
			to, _ := time.Parse(time.RFC3339Nano, res.To)
			return ingest.MarkDispatched(ctx, deps, from, to)
		}}
	ts := httptest.NewTLSServer(srv.Handler())

	defer ts.Close()

	for _, h := range pool.Hosts {
		hs, err := store.OpenReadOnly(h.Path, store.WithLocation(loc))
		if err != nil {
			t.Fatal(err)
		}
		var st central.State
		if _, err := central.Push(ctx, hs, &central.Client{URL: ts.URL, Token: "token-" + h.Host, HTTP: ts.Client()}, &st, central.PushOptions{}); err != nil {
			t.Fatal(err)
		}
		_ = hs.Close()
	}
	got, err := cs.Stats(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	want := stats(pool.All)
	if got.Total != want.Total {
		t.Errorf("central = %+v, reference = %+v", got.Total, want.Total)
	}
	for i := range got.ByDay {
		if i < len(want.ByDay) && got.ByDay[i] != want.ByDay[i] {
			t.Errorf("day %s = %+v, reference %+v", got.ByDay[i].Day, got.ByDay[i], want.ByDay[i])
		}
	}
}
