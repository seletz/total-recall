package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

// contents lists every event and meta record with all its columns but the
// source and the revision, so that two states of an archive can be
// compared for what must not change.
func contents(t *testing.T, s *Store) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT seq, id, session_id, ts, ts_local, kind, role, actor, text, source_offset, hex(raw) FROM events ORDER BY seq`,
		`SELECT seq, id, session_id, ts, type, source_offset, hex(raw) FROM session_meta ORDER BY seq`,
		`SELECT id, name, started_at, ended_at, changed_rev FROM sessions ORDER BY id`,
		`SELECT count(*) FROM events_fts WHERE events_fts MATCH 'wort'`,
	} {
		_, rows, err := s.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			fmt.Fprintln(&b, r...)
		}
	}
	return b.String()
}

// linkedArchive has the session claude:a, read in turns through two paths
// of one file: two events and a meta record through each.
func linkedArchive(t *testing.T, s *Store, oldOffset, newOffset int64) (oldPath, newPath string) {
	t.Helper()
	oldPath, newPath = "/konto/projects/p/a.jsonl", "/standard/projects/p/a.jsonl"
	for i, src := range []SourceState{
		{Path: oldPath, Harness: "claude", Size: oldOffset, Offset: oldOffset, MTime: time.Unix(oldOffset, 0), IngestedAt: time.Unix(2000, 0)},
		{Path: newPath, Harness: "claude", Size: newOffset, Offset: newOffset, MTime: time.Unix(newOffset, 0), IngestedAt: time.Unix(1000, 0)},
	} {
		var evs []model.Event
		for j := range 2 {
			e := ev(fmt.Sprintf("claude:e%d%d", i, j), "claude:a", "2026-11-01T10:00:00Z", model.ActorHuman, model.KindMessage, "user", "ein wort")
			e.SourcePath, e.SourceOffset, e.Raw = src.Path, int64(100*i+j), `{"t":"wort"}`
			evs = append(evs, e)
		}
		m := model.Meta{ID: fmt.Sprintf("claude:m%d", i), SessionID: "claude:a", Type: "mode", SourcePath: src.Path, SourceOffset: int64(100*i + 50), Raw: `{"mode":"x"}`}
		if _, err := s.WriteBatchOpts(ctx, src, []model.Session{{ID: "claude:a", Harness: "claude"}}, evs, WriteOptions{Meta: []model.Meta{m}}); err != nil {
			t.Fatal(err)
		}
	}
	return oldPath, newPath
}

// TestMergeSources: the events and meta records of both rows hang on the
// canonical one afterwards, unchanged otherwise; it has the read state of
// the row that was read further, and all rows share one revision.
func TestMergeSources(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name               string
		oldOff, newOff, at int64
	}{
		{"canonical read further", 300, 500, 500},
		{"old read further", 700, 500, 700},
		{"same offset", 500, 500, 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := openTestStore(t)
			oldPath, newPath := linkedArchive(t, s, tt.oldOff, tt.newOff)
			before := contents(t, s)
			rev, _ := s.Revision(ctx)

			recs, err := s.SourceRecords(ctx, []string{oldPath, "/unbekannt"})
			if err != nil || len(recs) != 1 || len(recs[oldPath]) != 3 {
				t.Fatalf("SourceRecords = %+v, %v", recs, err)
			}
			res, err := s.MergeSources(ctx, []SourceMerge{{From: oldPath, To: newPath}})
			if err != nil {
				t.Fatal(err)
			}
			if res.Sources != 1 || res.Events != 2 || res.Meta != 1 {
				t.Errorf("result = %+v", res)
			}
			if after := contents(t, s); after != before {
				t.Errorf("contents changed:\n%s\nbefore:\n%s", after, before)
			}
			srcs, err := s.Sources(ctx, "claude")
			if err != nil || len(srcs) != 1 {
				t.Fatalf("sources = %+v, %v", srcs, err)
			}
			want := SourceState{Path: newPath, Harness: "claude", Size: tt.at, Offset: tt.at}
			got := srcs[0]
			if got.Path != want.Path || got.Size != want.Size || got.Offset != want.Offset || got.MTime.Unix() != tt.at || got.IngestedAt.Unix() != 2000 {
				t.Errorf("source = %+v", got)
			}
			recs, err = s.SourceRecords(ctx, []string{newPath})
			if err != nil || len(recs[newPath]) != 6 {
				t.Errorf("records of the canonical row = %+v, %v", recs, err)
			}
			now, _ := s.Revision(ctx)
			if now.Revision != rev.Revision+1 {
				t.Errorf("revision %d -> %d, want one step", rev.Revision, now.Revision)
			}
			_, rows, err := s.Query(ctx, fmt.Sprintf(`SELECT (SELECT count(*) FROM events WHERE changed_rev = %d), (SELECT count(*) FROM session_meta WHERE changed_rev = %[1]d)`, now.Revision))
			if err != nil || rows[0][0] != int64(2) || rows[0][1] != int64(1) {
				t.Errorf("rows with the new revision = %v, %v", rows, err)
			}
		})
	}
}

// TestMergeSourcesRejects: a merge that does not name two different rows
// of this machine changes nothing, the ones before it neither.
func TestMergeSourcesRejects(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	oldPath, newPath := linkedArchive(t, s, 300, 500)
	before := contents(t, s)
	for _, m := range []SourceMerge{
		{From: oldPath, To: "/fehlt"},
		{From: "/fehlt", To: newPath},
		{From: newPath, To: newPath},
		{From: newPath, To: oldPath}, // the target of the first is gone then
	} {
		if _, err := s.MergeSources(ctx, []SourceMerge{{From: oldPath, To: newPath}, m}); err == nil {
			t.Errorf("merge %+v: no error", m)
		}
	}
	if srcs, _ := s.Sources(ctx, "claude"); len(srcs) != 2 || contents(t, s) != before {
		t.Error("a rejected merge changed the archive")
	}
	if res, err := s.MergeSources(ctx, nil); err != nil || res.Sources != 0 {
		t.Errorf("empty merge = %+v, %v", res, err)
	}
}

// TestMergeSourcesForeignHost: the sources of the other hosts of a pool
// are none of this machine's, whatever their paths.
func TestMergeSourcesForeignHost(t *testing.T) {
	t.Parallel()
	s, _ := openTestStore(t)
	oldPath, newPath := linkedArchive(t, s, 300, 500)
	if _, err := s.db().ExecContext(ctx, `UPDATE sources SET host = 'host-b' WHERE path = ?`, oldPath); err != nil {
		t.Fatal(err)
	}
	if srcs, err := s.Sources(ctx, "claude"); err != nil || len(srcs) != 1 {
		t.Errorf("Sources = %+v, %v", srcs, err)
	}
	if _, err := s.MergeSources(ctx, []SourceMerge{{From: oldPath, To: newPath}}); err == nil {
		t.Error("a source of another host was merged")
	}
}

// TestLockedStep: backup first, then the step with the archive open under
// the maintenance lock.
func TestLockedStep(t *testing.T) {
	t.Parallel()
	s, path := openTestStore(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	locks := filepath.Join(dir, "locks")
	o := MaintainOptions{LockDir: locks, BackupDir: filepath.Join(dir, "backups"), Now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)}
	fail := errors.New("step failed")
	backup, err := LockedStep(ctx, path, o, func(st *Store) error {
		if _, err := Open(path, WithLockDir(locks)); !errors.Is(err, ErrMaintenance) {
			t.Errorf("a writer during the step = %v, want ErrMaintenance", err)
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Errorf("no backup: %v", err)
	}
	if _, err := LockedStep(ctx, path, MaintainOptions{}, func(*Store) error { return nil }); err == nil {
		t.Error("no lock dir: no error")
	}
}
