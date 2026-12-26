package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// afterAll is a session ID after every real one: a position (rev,
// afterAll) skips every entry at rev.
const afterAll = "\U0010FFFF"

// entries formats the entries of a page as "op session@rev reason".
func entries(p ChangesPage) []string {
	var out []string
	for _, e := range p.Entries {
		s := fmt.Sprintf("%s %s@%d", e.Op, e.SessionID, e.Revision)
		if e.Reason != "" {
			s += " " + e.Reason
		}
		if (e.Op == OpUpsert) != (e.Session != nil) {
			s += " (session object wrong)"
		}
		out = append(out, s)
	}
	return out
}

// readAll pages through the changes of q from the beginning, limit per
// page, and returns every entry and the last page.
func readAll(t *testing.T, s *Store, q ChangesQuery) ([]ChangeEntry, ChangesPage) {
	t.Helper()
	var all []ChangeEntry
	for range 100 {
		p, err := s.Changes(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, p.Entries...)
		if !p.HasMore {
			return all, p
		}
		last := p.Entries[len(p.Entries)-1]
		q.AfterRev, q.AfterID = last.Revision, last.SessionID
	}
	t.Fatal("no end after 100 pages")
	return nil, ChangesPage{}
}

func TestChanges(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	tenantActivity(t, s)
	p, err := s.Changes(ctx, ChangesQuery{Tenant: "acme", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := entries(p)
	if len(got) != 2 || p.HasMore || p.Entries[0].Op != OpUpsert || p.Entries[0].Revision > p.Entries[1].Revision {
		t.Fatalf("acme = %v (more %v)", got, p.HasMore)
	}
	rev, _ := s.Revision(ctx)
	if p.Revision != rev.Revision || p.ArchiveID == "" || p.PrunedRev != 0 {
		t.Errorf("page = rev %d (archive %d), id %q, pruned %d", p.Revision, rev.Revision, p.ArchiveID, p.PrunedRev)
	}
	for _, e := range p.Entries {
		if e.Session.Tenant != "acme" || e.Session.ID != e.SessionID {
			t.Errorf("session of %s = %+v", e.SessionID, e.Session)
		}
	}
	// The review list.
	p, _ = s.Changes(ctx, ChangesQuery{Review: true, Limit: 10})
	if ids := entries(p); len(ids) != 2 {
		t.Errorf("review = %v", ids)
	}

	// After the last entry: nothing, until something changes. A new
	// event of an acme session gives it a new revision (above the
	// session's own stamp).
	acme, _ := s.Changes(ctx, ChangesQuery{Tenant: "acme", Limit: 10})
	end := acme.Entries[len(acme.Entries)-1]
	if p, _ := s.Changes(ctx, ChangesQuery{Tenant: "acme", AfterRev: end.Revision, AfterID: end.SessionID, Limit: 10}); len(p.Entries) != 0 {
		t.Errorf("after the end = %v", entries(p))
	}
	if _, err := s.db().ExecContext(ctx, "UPDATE events SET actor = 'peer' WHERE id = 'claude:a-sub-1'"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Changes(ctx, ChangesQuery{Tenant: "acme", AfterRev: end.Revision, AfterID: end.SessionID, Limit: 10})
	if got := entries(p); len(got) != 1 || p.Entries[0].SessionID != "claude:a-sub" || p.Entries[0].Revision <= end.Revision {
		t.Errorf("after a corrected event = %v", got)
	}

	// A change of tenant: a remove for acme, an upsert for globex, each
	// with a revision above the reader's position.
	before, _ := s.Revision(ctx)
	if err := s.SetTenant(ctx, "claude:a", "globex"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Changes(ctx, ChangesQuery{Tenant: "acme", AfterRev: before.Revision, AfterID: afterAll, Limit: 10})
	// The subagent goes with its parent.
	if len(p.Entries) != 2 || p.Entries[0].Op != OpRemove || p.Entries[0].Reason != "tenant_changed" || p.Entries[0].SessionID != "claude:a" || p.Entries[0].Session != nil ||
		p.Entries[1].Op != OpRemove || p.Entries[1].SessionID != "claude:a-sub" {
		t.Errorf("acme after the change = %v", entries(p))
	}
	p, _ = s.Changes(ctx, ChangesQuery{Tenant: "globex", AfterRev: before.Revision, AfterID: afterAll, Limit: 10})
	if len(p.Entries) != 2 || p.Entries[0].Op != OpUpsert || p.Entries[0].SessionID != "claude:a" || p.Entries[0].Session.TenantSource != "manual" ||
		p.Entries[1].SessionID != "claude:a-sub" || p.Entries[1].Session.TenantSource != "rule" {
		t.Errorf("globex after the change = %v", entries(p))
	}
	// A session leaving the review list leaves a remove there.
	before, _ = s.Revision(ctx)
	if err := s.SetTenant(ctx, "claude:n", "hooli"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Changes(ctx, ChangesQuery{Review: true, AfterRev: before.Revision, AfterID: afterAll, Limit: 10})
	if got := entries(p); len(got) != 1 || p.Entries[0].Op != OpRemove || p.Entries[0].SessionID != "claude:n" {
		t.Errorf("review after the change = %v", got)
	}
	// An unknown tenant has no entries; its removes stay readable.
	if p, err := s.Changes(ctx, ChangesQuery{Tenant: "initech", Limit: 10}); err != nil || len(p.Entries) != 0 {
		t.Errorf("unknown tenant = %v, %v", entries(p), err)
	}
}

// TestChangesPaging: pages of one entry add up to the whole list, in
// order of revision, then session ID, without a gap or a repeat, also
// across ties of the revision.
func TestChangesPaging(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	var ss []model.Session
	for i := range 7 {
		ss = append(ss, model.Session{ID: fmt.Sprintf("claude:p%d", i), Harness: "claude", Cwd: "/w/acme/x", StartedAt: at})
	}
	if err := s.WriteBatch(ctx, SourceState{}, ss, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignTenants(ctx, TenantScope{}, assignTest(t)); err != nil {
		t.Fatal(err)
	}
	// One revision for all seven (same stamp), so the session ID orders.
	if _, err := s.db().ExecContext(ctx, "UPDATE sessions SET changed_rev = 5 WHERE id LIKE 'claude:p%'"); err != nil {
		t.Fatal(err)
	}
	whole, _ := s.Changes(ctx, ChangesQuery{Tenant: "acme", Limit: 100})
	paged, last := readAll(t, s, ChangesQuery{Tenant: "acme", Limit: 1})
	if len(paged) != len(whole.Entries) || len(paged) != 7 || last.HasMore {
		t.Fatalf("paged %d, whole %d", len(paged), len(whole.Entries))
	}
	for i := range paged {
		if paged[i].SessionID != whole.Entries[i].SessionID || paged[i].Revision != whole.Entries[i].Revision {
			t.Errorf("entry %d: paged %s@%d, whole %s@%d", i, paged[i].SessionID, paged[i].Revision, whole.Entries[i].SessionID, whole.Entries[i].Revision)
		}
	}
	ids := make([]string, len(paged))
	for i, e := range paged {
		ids[i] = e.SessionID
	}
	if !slices.IsSorted(ids) {
		t.Errorf("ties not by session ID: %v", ids)
	}
	if p, _ := s.Changes(ctx, ChangesQuery{Tenant: "acme", Limit: 3}); !p.HasMore || len(p.Entries) != 3 {
		t.Errorf("first page of 3 = %d entries, more %v", len(p.Entries), p.HasMore)
	}
}

// TestPruneTenantExits: pruning drops the exits up to a revision and
// records it; the exits above stay.
func TestPruneTenantExits(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	tenantActivity(t, s)
	if err := s.SetTenant(ctx, "claude:a", "globex"); err != nil {
		t.Fatal(err)
	}
	mid, _ := s.Revision(ctx)
	if err := s.SetTenant(ctx, "claude:g", "acme"); err != nil {
		t.Fatal(err)
	}
	n, err := s.PruneTenantExits(ctx, mid.Revision)
	if err != nil || n != 2 {
		t.Fatalf("prune = %d, %v", n, err)
	}
	if got := exits(t, s); !slices.Equal(got, []string{"globex claude:g tenant_changed"}) {
		t.Errorf("exits = %v", got)
	}
	p, _ := s.Changes(ctx, ChangesQuery{Tenant: "acme", Limit: 10})
	if p.PrunedRev != mid.Revision {
		t.Errorf("pruned rev = %d, want %d", p.PrunedRev, mid.Revision)
	}
	// Pruning never goes back, and never beyond the current revision.
	if _, err := s.PruneTenantExits(ctx, mid.Revision-1); err == nil {
		t.Error("prune below the last prune: no error")
	}
	now, _ := s.Revision(ctx)
	if _, err := s.PruneTenantExits(ctx, now.Revision+1); err == nil {
		t.Error("prune above the revision: no error")
	}
}

// TestPruneExitsMaintenance: the maintenance run backs up first, holds the
// maintenance lock (a writer meanwhile gets ErrMaintenance) and reports
// the exits deleted and the new pruned revision.
func TestPruneExitsMaintenance(t *testing.T) {
	t.Parallel()
	s, path := openTestStore(t)
	tenantActivity(t, s)
	if err := s.SetTenant(ctx, "claude:a", "globex"); err != nil {
		t.Fatal(err)
	}
	rev, _ := s.Revision(ctx)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	locks := filepath.Join(dir, "locks")
	var during error
	res, err := PruneExits(ctx, path, rev.Revision, MaintainOptions{LockDir: locks, BackupDir: filepath.Join(dir, "backups"),
		Now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC), Logf: func(f string, a ...any) {
			if strings.HasPrefix(f, "pruning") {
				_, during = Open(path, WithLockDir(locks))
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 2 || res.PrunedRev != rev.Revision || res.Backup == "" {
		t.Errorf("result = %+v", res)
	}
	if !errors.Is(during, ErrMaintenance) {
		t.Errorf("a writer during the prune = %v, want ErrMaintenance", during)
	}
	if _, err := os.Stat(res.Backup); err != nil {
		t.Errorf("no backup: %v", err)
	}
}
