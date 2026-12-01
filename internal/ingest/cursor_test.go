package ingest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
)

// cursorRow is one entry of a cursorFake source: a position (the cursor of
// the row) and whether the harness has finished writing it.
type cursorRow struct {
	pos  int64
	done bool
	text string
}

// cursorFake is a harness.CursorSource whose rows live in memory, keyed by
// a small source file that only has to exist. Its cursors are far larger
// than the file, like the row positions of a database.
type cursorFake struct {
	rows    map[string][]cursorRow
	offsets []int64 // offsets Parse was called with
	// repeat, when set, is emitted at the end of every Parse: a session
	// row the harness may have changed without a new entry (Crush, #455).
	repeat *model.Meta
}

func (a *cursorFake) Name() string               { return "cur" }
func (a *cursorFake) Sources() ([]string, error) { return nil, nil }
func (a *cursorFake) OffsetIsCursor()            {}

func (a *cursorFake) Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error) {
	a.offsets = append(a.offsets, offset)
	for _, r := range a.rows[path] {
		if r.pos < offset {
			continue
		}
		if !r.done {
			return r.pos, nil // never pass an unfinished row
		}
		e := model.Event{ID: fmt.Sprintf("cur:%d", r.pos), SessionID: "cur:s1", Kind: model.KindMessage,
			Role: model.RoleUser, Actor: model.ActorHuman, Text: r.text, SourcePath: path, SourceOffset: r.pos,
			TS: time.Date(2026, 11, 1, 10, 0, int(r.pos%60), 0, time.UTC)}
		if err := emit(model.Record{Session: model.Session{ID: "cur:s1", Harness: "cur"}, Events: []model.Event{e}}); err != nil {
			return r.pos, err
		}
		offset = r.pos + 1
	}
	if a.repeat != nil {
		m := *a.repeat
		m.SourcePath, m.SourceOffset = path, offset
		if err := emit(model.Record{Session: model.Session{ID: m.SessionID, Harness: "cur", AITitle: m.Raw}, Meta: []model.Meta{m}}); err != nil {
			return offset, err
		}
	}
	return offset, nil
}

var _ harness.CursorSource = (*cursorFake)(nil)

func TestCursorSource(t *testing.T) {
	type step struct {
		rows      []cursorRow
		reread    bool
		wantEv    int   // events inserted by the run
		wantOff   int64 // offset Parse was called with
		changed   bool
		wantStore int64 // stored cursor afterwards
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"cursor beyond file size is kept", []step{
			{rows: []cursorRow{{1000, true, "a"}, {1001, true, "b"}}, wantEv: 2, wantOff: 0, changed: true, wantStore: 1002},
			{rows: []cursorRow{{1000, true, "a"}, {1001, true, "b"}}, wantEv: 0, wantOff: 1002, changed: false, wantStore: 1002},
		}},
		{"unfinished row blocks the cursor", []step{
			{rows: []cursorRow{{10, true, "a"}, {11, false, "par"}, {12, true, "c"}}, wantEv: 1, wantOff: 0, changed: true, wantStore: 11},
			{rows: []cursorRow{{10, true, "a"}, {11, true, "partial done"}, {12, true, "c"}}, wantEv: 2, wantOff: 11, changed: true, wantStore: 13},
		}},
		{"reread starts at 0 and is idempotent", []step{
			{rows: []cursorRow{{5, true, "a"}}, wantEv: 1, wantOff: 0, changed: true, wantStore: 6},
			{rows: []cursorRow{{5, true, "a"}, {6, true, "b"}}, reread: true, wantEv: 1, wantOff: 0, changed: true, wantStore: 7},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			p := filepath.Join(e.dir, "x.db")
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			fake := &cursorFake{rows: map[string][]cursorRow{}}
			e.deps.Adapters = []harness.Adapter{fake}
			for i, s := range tt.steps {
				fake.rows[p] = s.rows
				e.deps.Reread = s.reread
				sum := run(t, e, p)
				if sum.Events != s.wantEv {
					t.Errorf("step %d: events = %d, want %d", i, sum.Events, s.wantEv)
				}
				if got := fake.offsets[len(fake.offsets)-1]; got != s.wantOff {
					t.Errorf("step %d: Parse offset = %d, want %d", i, got, s.wantOff)
				}
				if (sum.Changed == 1) != s.changed || sum.Changed+sum.Unchanged != 1 {
					t.Errorf("step %d: changed/unchanged = %d/%d, want changed %v", i, sum.Changed, sum.Unchanged, s.changed)
				}
				src, ok, err := e.st.Source(ctx, p)
				if err != nil || !ok {
					t.Fatalf("step %d: source: %v %v", i, ok, err)
				}
				if src.Offset != s.wantStore {
					t.Errorf("step %d: stored cursor = %d, want %d", i, src.Offset, s.wantStore)
				}
				if src.Size != 1 {
					t.Errorf("step %d: stored size = %d, want the file size 1", i, src.Size)
				}
			}
		})
	}
}

// TestCursorSourceRepeatedRecords: a cursor source may emit the same state
// again from an unmoved cursor (Crush's session rows); that counts as
// unchanged, and a changed state is stored (#455).
func TestCursorSourceRepeatedRecords(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dir, "x.db")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := &cursorFake{rows: map[string][]cursorRow{p: {{1, true, "a"}}},
		repeat: &model.Meta{ID: "cur:m1", SessionID: "cur:s1", Type: "session", Raw: `{"title":"one"}`}}
	e.deps.Adapters = []harness.Adapter{fake}
	if sum := run(t, e, p); sum.Changed != 1 || sum.Meta != 1 {
		t.Fatalf("first run %+v", sum)
	}
	if sum := run(t, e, p); sum.Changed != 0 || sum.Unchanged != 1 || sum.Meta != 0 || sum.Sessions != 0 {
		t.Errorf("same state again: %+v, want unchanged", sum)
	}
	fake.repeat = &model.Meta{ID: "cur:m2", SessionID: "cur:s1", Type: "session", Raw: `{"title":"two"}`}
	if sum := run(t, e, p); sum.Changed != 1 || sum.Meta != 1 {
		t.Errorf("new state: %+v", sum)
	}
	if got := e.str(t, "SELECT ai_title FROM sessions WHERE id = 'cur:s1'"); got != `{"title":"two"}` {
		t.Errorf("ai_title = %q", got)
	}
}
