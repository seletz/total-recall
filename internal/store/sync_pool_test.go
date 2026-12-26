package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

// TestSyncPoolSumEqualsParts delivers both hosts of the demo pool into
// one central archive in batches and checks that the statistics of the
// central archive are the sum of the hosts' (total, per repo, per day):
// nothing lost, nothing counted twice. A second round sends nothing.
func TestSyncPoolSumEqualsParts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the demo pool")
	}
	// The longest test of the package: it must not hold up the others.
	t.Parallel()
	ctx := context.Background()
	pool := fixturedb.DemoPool(t)
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// A central archive of its own: the pool's central.db is already filled.
	central, err := store.Open(filepath.Join(t.TempDir(), "central.db"), store.WithLocation(loc))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = central.Close() }()
	f := store.StatsFilter{Location: loc}

	var want store.Stats
	repos := map[string]store.Activity{}
	days := map[string]store.Activity{}
	add := func(dst *store.Activity, a store.Activity) {
		dst.Sessions += a.Sessions
		dst.Human += a.Human
		dst.Agent += a.Agent
	}
	for _, h := range pool.Hosts {
		host, err := store.OpenReadOnly(h.Path, store.WithLocation(loc))
		if err != nil {
			t.Fatal(err)
		}
		st, err := host.Stats(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		add(&want.Total, st.Total)
		for _, r := range st.ByRepo {
			a := repos[r.Repo]
			add(&a, r.Activity)
			repos[r.Repo] = a
		}
		for _, d := range st.ByDay {
			a := days[d.Day]
			add(&a, d.Activity)
			days[d.Day] = a
		}
		var sync store.SyncState
		for round := range 2 {
			batches := 0
			for {
				cs, err := host.Export(ctx, sync, 2000)
				if err != nil {
					t.Fatal(err)
				}
				if cs.Done(sync) {
					break
				}
				if cs.Empty() {
					sync.Commit(cs)
					continue
				}
				need, err := central.MissingBlobs(ctx, cs.BlobHashes())
				if err != nil {
					t.Fatal(err)
				}
				if err := host.FillBlobs(ctx, &cs, need); err != nil {
					t.Fatal(err)
				}
				if _, err := central.Import(ctx, h.Host, cs); err != nil {
					t.Fatal(err)
				}
				sync.Commit(cs)
				batches++
			}
			if round == 0 && batches < 2 {
				t.Errorf("%s: %d batches, want several", h.Host, batches)
			}
			if round == 1 && batches != 0 {
				t.Errorf("%s: second round sent %d batches", h.Host, batches)
			}
		}
		_ = host.Close()
	}

	got, err := central.Stats(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != want.Total || want.Total.Human == 0 {
		t.Errorf("total = %+v, hosts = %+v", got.Total, want.Total)
	}
	if len(got.ByRepo) != len(repos) {
		t.Errorf("%d repos, hosts have %d", len(got.ByRepo), len(repos))
	}
	for _, r := range got.ByRepo {
		if r.Activity != repos[r.Repo] {
			t.Errorf("repo %s = %+v, hosts = %+v", r.Repo, r.Activity, repos[r.Repo])
		}
	}
	if len(got.ByDay) != len(days) {
		t.Errorf("%d days, hosts have %d", len(got.ByDay), len(days))
	}
	for _, d := range got.ByDay {
		if d.Activity != days[d.Day] {
			t.Errorf("day %s = %+v, hosts = %+v", d.Day, d.Activity, days[d.Day])
		}
	}
}
