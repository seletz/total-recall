package harnesstest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
)

// rowsToy is a minimal cursor adapter for *.rows files, one row per line:
// "<pos> <done|open> <session> <RFC3339 time> <text>". Rows are rewritten in
// place (open -> done) like a database the harness streams into; the cursor
// is the position of the next row to read. Its flags break one part of the
// contract each.
type rowsToy struct {
	dir, bug string
}

func (a *rowsToy) Name() string    { return "rows" }
func (a *rowsToy) OffsetIsCursor() {}

func (a *rowsToy) Sources() ([]string, error) {
	abs, err := filepath.Abs(a.dir)
	if err != nil {
		return nil, err
	}
	out, err := filepath.Glob(filepath.Join(abs, "*.rows"))
	sort.Strings(out)
	return out, err
}

func (a *rowsToy) Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return offset, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return offset, err
	}
	if a.bug == "ignores cursor" {
		offset = 0
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.SplitN(line, " ", 5)
		if len(f) != 5 {
			continue
		}
		pos, _ := strconv.ParseInt(f[0], 10, 64)
		if pos < offset {
			continue
		}
		if f[1] != "done" && a.bug != "passes unfinished" {
			return pos, nil
		}
		if err := ctx.Err(); err != nil {
			return pos, err
		}
		ts, _ := time.Parse(time.RFC3339, f[3])
		sid := "rows:" + f[2]
		e := model.Event{ID: fmt.Sprintf("rows:%s:%d", filepath.Base(path), pos), SessionID: sid, TS: ts,
			Kind: model.KindMessage, Role: model.RoleUser, Actor: model.ActorHuman, Text: f[4], SourcePath: path, SourceOffset: pos}
		if err := emit(model.Record{Session: model.Session{ID: sid, Harness: "rows"}, Events: []model.Event{e}}); err != nil {
			return pos, err
		}
		offset = pos + 1
	}
	return offset, nil
}

var _ harness.CursorSource = (*rowsToy)(nil)

func writeRows(t testing.TB, p string, rows ...string) {
	t.Helper()
	writeFile(t, p, []byte(strings.Join(rows, "\n")+"\n"))
}

// rowsFixture writes two sources; Grow adds a finished row and an open one
// to a.rows, Finish completes the open row.
var rowsFixture = CursorFixture{
	Build: func(t testing.TB, dir string) {
		writeRows(t, filepath.Join(dir, "a.rows"),
			"100 done s1 2026-11-01T10:00:00Z hello",
			"101 done s1 2026-11-01T10:00:05Z answer",
			"102 done s1 2026-11-01T10:00:09Z thanks")
		writeRows(t, filepath.Join(dir, "b.rows"), "7 done s2 2026-11-02T09:00:00Z other")
	},
	Grow: func(t testing.TB, dir string) {
		writeRows(t, filepath.Join(dir, "a.rows"),
			"100 done s1 2026-11-01T10:00:00Z hello",
			"101 done s1 2026-11-01T10:00:05Z answer",
			"102 done s1 2026-11-01T10:00:09Z thanks",
			"103 done s1 2026-11-01T10:01:00Z more",
			"104 open s1 2026-11-01T10:01:05Z stream",
			"105 done s1 2026-11-01T10:01:09Z after")
	},
	Finish: func(t testing.TB, dir string) {
		writeRows(t, filepath.Join(dir, "a.rows"),
			"100 done s1 2026-11-01T10:00:00Z hello",
			"101 done s1 2026-11-01T10:00:05Z answer",
			"102 done s1 2026-11-01T10:00:09Z thanks",
			"103 done s1 2026-11-01T10:01:00Z more",
			"104 done s1 2026-11-01T10:01:05Z streamed in full",
			"105 done s1 2026-11-01T10:01:09Z after")
	},
}

func rowsFactory(bug string) Factory {
	return func(dir string) harness.Adapter { return &rowsToy{dir: dir, bug: bug} }
}

func TestRowsToyConforms(t *testing.T) {
	RunCursor(t, rowsFactory(""), rowsFixture)
}

func TestBrokenCursorAdaptersFail(t *testing.T) {
	tests := []struct {
		bug  string
		want string
	}{
		{"ignores cursor", "re-parse from cursor"},
		{"passes unfinished", "unfinished entries wait"},
	}
	for _, tt := range tests {
		t.Run(tt.bug, func(t *testing.T) {
			var failed []string
			for _, c := range cursorChecks {
				r := &recorder{TB: t}
				done := make(chan struct{})
				go func() {
					defer close(done)
					c.fn(r, rowsFactory(tt.bug), rowsFixture, buildFixture(t, rowsFixture))
				}()
				<-done
				if len(r.failed) > 0 {
					failed = append(failed, c.name)
				}
			}
			found := false
			for _, n := range failed {
				found = found || n == tt.want
			}
			if !found {
				t.Errorf("check %q did not fail; failing checks: %v", tt.want, failed)
			}
		})
	}
}
