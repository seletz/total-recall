package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/store"
	tf "github.com/seletz/total-recall/internal/testfixture"
)

// asGiven hides the optional interfaces of an adapter: like before #554,
// Run records a source under the path it was given.
type asGiven struct{ harness.Adapter }

const linkedRel = "-w-kompass/5e000000-0000-4000-8000-000000000001.jsonl"

func linkedTurn(n int) string {
	const s = "5e000000-0000-4000-8000-000000000001"
	ts := fmt.Sprintf("2026-10-01T08:%02d:00Z", n)
	return tf.Join(
		tf.User(s, fmt.Sprintf("a0000000-0000-4000-8000-%012d", n), ts, "/w/kompass", fmt.Sprintf("Frage %d", n)),
		tf.PermissionMode(s, fmt.Sprintf("mode-%d", n)),
		tf.Assistant(s, fmt.Sprintf("b0000000-0000-4000-8000-%012d", n), ts, "/w/kompass", fmt.Sprintf("Antwort %d", n)))
}

// linkedEnv is an archive from the time before #554: the projects dir of
// an account is a symbolic link to the standard one, and one transcript
// was read in turns through both. viaLink and viaStandard turns are read
// alternately, beginning with the link.
type linkedEnv struct {
	*env
	account           string // the projects dir of the account
	standard, through string // the transcript through both paths
}

func newLinkedEnv(t *testing.T) *linkedEnv {
	t.Helper()
	e := newEnv(t)
	l := &linkedEnv{env: e, account: filepath.Join(e.dir, "konten", "arbeit", "projects")}
	l.standard = filepath.Join(e.projects, filepath.FromSlash(linkedRel))
	l.through = filepath.Join(l.account, filepath.FromSlash(linkedRel))
	for _, d := range []string{e.projects, filepath.Dir(l.account)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(e.projects, l.account); err != nil {
		t.Fatal(err)
	}
	tf.WriteFile(t, e.projects, linkedRel, "")
	l.deps.Adapters = []harness.Adapter{claude.New(e.projects, claude.WithProjectsDirs(l.account))}
	return l
}

// read appends a turn and reads the transcript under path.
func (l *linkedEnv) read(t *testing.T, path string, turn int) {
	t.Helper()
	tf.AppendFile(t, l.standard, linkedTurn(turn))
	l.reread(t, path)
}

func (l *linkedEnv) reread(t *testing.T, path string) {
	t.Helper()
	d := l.deps
	d.Adapters = []harness.Adapter{asGiven{l.deps.Adapters[0]}}
	sum, err := Run(ctx, d, []string{path})
	if err != nil || len(sum.Errors) > 0 {
		t.Fatalf("Run = %+v, %v", sum, err)
	}
}

// own replaces the link by a directory of its own, as after moving an
// account to its own projects dir.
func (l *linkedEnv) own(t *testing.T) {
	t.Helper()
	if err := os.Remove(l.account); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.account, 0o755); err != nil {
		t.Fatal(err)
	}
}

// copyOver copies the transcript into the account's own dir.
func (l *linkedEnv) copyOver(t *testing.T) {
	t.Helper()
	b, err := os.ReadFile(l.standard)
	if err != nil {
		t.Fatal(err)
	}
	tf.WriteFile(t, l.account, linkedRel, string(b))
}

func (l *linkedEnv) rows(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		"SELECT seq, id, session_id, ts, kind, text, source_offset, hex(raw) FROM events ORDER BY seq",
		"SELECT seq, id, session_id, type, source_offset, hex(raw) FROM session_meta ORDER BY seq",
	} {
		_, rows, err := l.st.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			fmt.Fprintln(&b, r...)
		}
	}
	return b.String()
}

// TestLinkedSources covers #558: which rows of sources are the same file
// as the one the scan lists, and that merging them loses nothing.
func TestLinkedSources(t *testing.T) {
	for _, tt := range []struct {
		name         string
		setup        func(t *testing.T, l *linkedEnv)
		merges, kept int
	}{
		{"the dir is still a link", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.read(t, l.standard, 2)
		}, 1, 0},
		{"link, read further through it", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.read(t, l.through, 2)
		}, 1, 0},
		{"link, transcript deleted since", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.read(t, l.standard, 2)
			if err := os.Remove(l.standard); err != nil {
				t.Fatal(err)
			}
		}, 1, 0},
		{"link, no canonical row", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
		}, 0, 0},
		{"former link", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.read(t, l.standard, 2)
			l.own(t)
		}, 1, 0},
		{"former link, read further through it", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.read(t, l.through, 2)
			l.own(t)
		}, 1, 0},
		{"former link, no canonical row", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.own(t)
		}, 0, 0},
		{"former link, canonical transcript deleted", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.read(t, l.standard, 2)
			l.own(t)
			if err := os.Remove(l.standard); err != nil {
				t.Fatal(err)
			}
		}, 0, 0},
		{"former link, the path has a copy now", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.through, 1)
			l.read(t, l.standard, 2)
			l.own(t)
			l.copyOver(t)
		}, 0, 0},
		{"copy, identical", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.own(t)
			l.copyOver(t)
			l.reread(t, l.through)
		}, 0, 0},
		{"copy, continued", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.own(t)
			l.copyOver(t)
			tf.AppendFile(t, l.through, linkedTurn(2))
			l.reread(t, l.through)
		}, 0, 0},
		{"deleted copy without records of its own", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.own(t)
			l.copyOver(t)
			l.reread(t, l.through)
			if err := os.Remove(l.through); err != nil {
				t.Fatal(err)
			}
		}, 0, 1},
		{"deleted copy that was continued", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.own(t)
			l.copyOver(t)
			tf.AppendFile(t, l.through, linkedTurn(2))
			l.reread(t, l.through)
			if err := os.Remove(l.through); err != nil {
				t.Fatal(err)
			}
		}, 0, 1},
		{"deleted copy, both continued apart", func(t *testing.T, l *linkedEnv) {
			l.read(t, l.standard, 1)
			l.own(t)
			l.copyOver(t)
			tf.AppendFile(t, l.through, linkedTurn(2))
			l.reread(t, l.through)
			l.read(t, l.standard, 3) // same length as turn 2, other records
			if err := os.Remove(l.through); err != nil {
				t.Fatal(err)
			}
		}, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newLinkedEnv(t)
			tt.setup(t, l)
			plan, err := LinkedSources(ctx, l.st, l.deps.Adapters)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Merges) != tt.merges || plan.Kept != tt.kept {
				t.Fatalf("plan = %+v, want %d merges, %d kept", plan, tt.merges, tt.kept)
			}
			if tt.merges == 0 {
				return
			}
			if want := (store.SourceMerge{From: l.through, To: l.standard}); plan.Merges[0] != want {
				t.Fatalf("merge = %+v, want %+v", plan.Merges[0], want)
			}
			before, sources := l.rows(t), l.count(t, "SELECT count(*) FROM sources")
			if _, err := l.st.MergeSources(ctx, plan.Merges); err != nil {
				t.Fatal(err)
			}
			if after := l.rows(t); after != before {
				t.Errorf("events or meta records changed:\n%s\nbefore:\n%s", after, before)
			}
			if n := l.count(t, "SELECT count(*) FROM sources"); n != sources-1 {
				t.Errorf("sources %d -> %d", sources, n)
			}
			// Nothing is left to do, and the next scan has nothing to read
			// but reads on from the merged offset.
			if plan, err := LinkedSources(ctx, l.st, l.deps.Adapters); err != nil || len(plan.Merges)+plan.Kept != 0 {
				t.Errorf("second plan = %+v, %v", plan, err)
			}
			if sum, err := All(ctx, l.deps); err != nil || sum.Changed != 0 || len(sum.Errors) != 0 {
				t.Errorf("ingest after the merge = %+v, %v", sum, err)
			}
			if _, err := os.Stat(l.standard); err == nil {
				tf.AppendFile(t, l.standard, linkedTurn(9))
				if sum, err := All(ctx, l.deps); err != nil || sum.Events != 2 || sum.Meta != 1 {
					t.Errorf("ingest of a new turn = %+v, %v", sum, err)
				}
			}
		})
	}
}

// TestLinkedSourcesOtherAdapters: an adapter that does not name its
// sources differently has no linked ones.
func TestLinkedSourcesOtherAdapters(t *testing.T) {
	l := newLinkedEnv(t)
	l.read(t, l.through, 1)
	l.read(t, l.standard, 2)
	plan, err := LinkedSources(ctx, l.st, []harness.Adapter{asGiven{l.deps.Adapters[0]}})
	if err != nil || len(plan.Merges)+plan.Kept != 0 {
		t.Errorf("plan = %+v, %v", plan, err)
	}
}

// asked counts the paths an adapter is asked to resolve.
type asked struct {
	*claude.Adapter
	paths []string
}

func (a *asked) Source(path string) (string, bool) {
	a.paths = append(a.paths, path)
	return a.Adapter.Source(path)
}

// TestLinkedSourcesResolvesFew: resolving a path may block (a network
// drive, the automounter below /home on macOS), and doctor does it on
// every run: only a path that shares its file name with another source is
// resolved, the others cannot have a row to be merged into.
func TestLinkedSourcesResolvesFew(t *testing.T) {
	l := newLinkedEnv(t)
	l.read(t, l.through, 1)
	l.read(t, l.standard, 2)
	l.reread(t, tf.WriteFile(t, filepath.Join(l.dir, "woanders"), "-w-kompass/5e000000-0000-4000-8000-000000000002.jsonl", linkedTurn(3)))
	a := &asked{Adapter: l.deps.Adapters[0].(*claude.Adapter)}
	plan, err := LinkedSources(ctx, l.st, []harness.Adapter{a})
	if err != nil || len(plan.Merges) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if len(a.paths) != 2 {
		t.Errorf("resolved %q, want the two paths of one transcript", a.paths)
	}
}

// TestLinkedSourcesChain: an account dir that links to another account's,
// which was a link to the standard dir itself: the rows are merged one
// step per run.
func TestLinkedSourcesChain(t *testing.T) {
	l := newLinkedEnv(t)
	other := filepath.Join(l.dir, "konten", "zweit", "projects")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(l.account, other); err != nil {
		t.Fatal(err)
	}
	l.deps.Adapters = []harness.Adapter{claude.New(l.projects, claude.WithProjectsDirs(l.account, other))}
	l.read(t, filepath.Join(other, filepath.FromSlash(linkedRel)), 1)
	l.read(t, l.through, 2)
	l.read(t, l.standard, 3)
	l.own(t)
	before := l.rows(t)
	for left := 2; left > 0; left-- {
		plan, err := LinkedSources(ctx, l.st, l.deps.Adapters)
		if err != nil || len(plan.Merges) != 1 {
			t.Fatalf("plan with %d rows left = %+v, %v", left, plan, err)
		}
		if _, err := l.st.MergeSources(ctx, plan.Merges); err != nil {
			t.Fatal(err)
		}
	}
	if n := l.count(t, "SELECT count(*) FROM sources"); n != 1 || l.rows(t) != before {
		t.Errorf("%d sources left, or the rows changed", n)
	}
}
