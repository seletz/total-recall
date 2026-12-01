package ops

import (
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

func TestSyncFindings(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	skew, small := 2*time.Minute, 5*time.Second
	for _, tc := range []struct {
		name string
		si   SyncInfo
		want []string
	}{
		{"nothing", SyncInfo{}, nil},
		{"all well", SyncInfo{
			Pushes: []PushInfo{{PushRecord: store.PushRecord{Target: "https://c", LastPush: now.Add(-time.Hour)}, Backlog: store.Backlog{Events: 5}}},
			Hosts:  []store.PoolHost{{Host: "host-a", ClockSkew: &small}},
		}, nil},
		{"failing", SyncInfo{Pushes: []PushInfo{{PushRecord: store.PushRecord{Target: "https://c", LastPush: now.Add(-time.Hour), Failures: 3, LastError: "refused"}}}},
			[]string{"3 failed attempts", "refused"}},
		{"stale", SyncInfo{Pushes: []PushInfo{{PushRecord: store.PushRecord{Target: "https://c", LastPush: now.Add(-48 * time.Hour)}, Backlog: store.Backlog{Changed: 2}}}},
			[]string{"2 rows not delivered", "2d00h ago"}},
		{"never", SyncInfo{Pushes: []PushInfo{{PushRecord: store.PushRecord{Target: "https://c"}, Backlog: store.Backlog{Events: 1}}}},
			[]string{"last successful push never"}},
		{"host problems", SyncInfo{Hosts: []store.PoolHost{{Host: "host-b", Conflicts: 1, ClockSkew: &skew}}},
			[]string{"host host-b: 1 sessions in conflict", "host host-b: clock off by 2m0s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(tc.si.Findings(now), "\n")
			if len(tc.want) == 0 && got != "" {
				t.Errorf("findings = %q, want none", got)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("findings = %q, want %q", got, w)
				}
			}
		})
	}
}
