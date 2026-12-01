package ops

import (
	"context"
	"fmt"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

// SyncMaxSkew is the clock difference between a host and the receiver
// that status and doctor report (as receive warns, central.DefaultMaxSkew).
const SyncMaxSkew = 30 * time.Second

// SyncStale is how long a push target may go without a successful push
// while its archive holds rows to deliver before doctor reports it.
const SyncStale = 24 * time.Hour

// PushInfo is one push target of this host with what it still holds.
type PushInfo struct {
	store.PushRecord
	Backlog store.Backlog
}

// SyncInfo is the state of the live sync an archive knows: the push
// targets of this host and, as a central archive, the hosts that deliver
// to it. Both are empty before schema v13 or without the live sync.
type SyncInfo struct {
	Pushes []PushInfo
	Hosts  []store.PoolHost
}

// ReadSyncInfo reads the live sync state of the archive.
func ReadSyncInfo(ctx context.Context, st *store.Store) (SyncInfo, error) {
	var si SyncInfo
	if st.Version() < store.PoolVersion {
		return si, nil
	}
	recs, err := st.PushStates(ctx)
	if err != nil {
		return si, err
	}
	for _, r := range recs {
		b, err := st.PushBacklog(ctx, r.Sync)
		if err != nil {
			return si, err
		}
		si.Pushes = append(si.Pushes, PushInfo{PushRecord: r, Backlog: b})
	}
	if si.Hosts, err = st.PoolHosts(ctx); err != nil {
		return si, err
	}
	return si, nil
}

// Findings are the problems of the live sync at now, one line each: a
// target whose pushes fail, a target with rows to deliver and no
// successful push for SyncStale, a host with sessions in conflict, a host
// whose clock is off by more than SyncMaxSkew.
func (si SyncInfo) Findings(now time.Time) []string {
	var out []string
	for _, p := range si.Pushes {
		if p.Failures > 0 {
			out = append(out, fmt.Sprintf("push to %s: %d failed attempts since the last push: %s", p.Target, p.Failures, p.LastError))
		}
		if p.Backlog.Total() > 0 && (p.LastPush.IsZero() || now.Sub(p.LastPush) > SyncStale) {
			last := "never"
			if !p.LastPush.IsZero() {
				last = Age(now, p.LastPush)
			}
			out = append(out, fmt.Sprintf("push to %s: %d rows not delivered, last successful push %s", p.Target, p.Backlog.Total(), last))
		}
	}
	for _, h := range si.Hosts {
		if h.Conflicts > 0 {
			out = append(out, fmt.Sprintf("host %s: %d sessions in conflict (the archive holds them from another host); their rows were not written", h.Host, h.Conflicts))
		}
		if h.ClockSkew != nil && (*h.ClockSkew > SyncMaxSkew || *h.ClockSkew < -SyncMaxSkew) {
			out = append(out, fmt.Sprintf("host %s: clock off by %s against this receiver; run NTP on both hosts", h.Host, h.ClockSkew.Round(time.Second)))
		}
	}
	return out
}
