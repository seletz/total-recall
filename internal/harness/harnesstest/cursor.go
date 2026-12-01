package harnesstest

import (
	"slices"
	"testing"
)

// CursorFixture builds the synthetic sources of a cursor adapter
// (harness.CursorSource) in a directory: databases cannot be checked in
// as text the way JSONL transcripts are, so the test writes them.
type CursorFixture struct {
	// Build writes the initial sources below dir. They must contain a
	// source with at least two finished entries that produce events.
	Build func(t testing.TB, dir string)
	// Grow changes the sources the way the harness goes on writing: it adds
	// at least one finished entry that produces events and leaves at least
	// one entry unfinished (a message still streaming), with a finished
	// one after it.
	Grow func(t testing.TB, dir string)
	// Finish completes the entries Grow left unfinished.
	Finish func(t testing.TB, dir string)
}

// cursorCheck is one part of the contract of a cursor adapter.
type cursorCheck struct {
	name string
	fn   func(t testing.TB, f Factory, fx CursorFixture, dir string)
}

// common wraps a check of Run that holds for cursor adapters as well.
func common(fn func(t testing.TB, f Factory, dir string)) func(testing.TB, Factory, CursorFixture, string) {
	return func(t testing.TB, f Factory, _ CursorFixture, dir string) { fn(t, f, dir) }
}

var cursorChecks = []cursorCheck{
	{"sources deterministic", common(checkSources)},
	{"event fields", common(checkEventFields)},
	{"event IDs unique and stable", common(checkIDs)},
	{"re-parse from cursor", checkCursorReparse},
	{"growth from cursor", checkCursorGrowth},
	{"unfinished entries wait", checkCursorUnfinished},
	{"context cancellation", common(checkCancel)},
	{"emit error", common(checkEmitError)},
}

// RunCursor checks the contract of a cursor adapter (harness.CursorSource):
// the checks of Run that do not depend on byte offsets (sources, event
// fields, stable IDs, cancellation, emit errors) and, instead of the line
// checks, that the cursor resumes without loss or repetition while the
// harness goes on writing, and never passes an unfinished entry. Every
// check gets a fresh directory written by fx.Build.
func RunCursor(t *testing.T, factory Factory, fx CursorFixture) {
	t.Helper()
	for _, c := range cursorChecks {
		t.Run(c.name, func(t *testing.T) {
			c.fn(t, factory, fx, buildFixture(t, fx))
		})
	}
}

func buildFixture(t testing.TB, fx CursorFixture) string {
	t.Helper()
	dir := t.TempDir()
	fx.Build(t, dir)
	return dir
}

// checkCursorReparse: parsing again from the returned cursor emits nothing
// and returns the same cursor.
func checkCursorReparse(t testing.TB, f Factory, _ CursorFixture, dir string) {
	a := f(dir)
	for _, p := range sources(t, a) {
		_, end := mustParse(t, a, p, 0)
		recs, end2 := mustParse(t, a, p, end)
		if n := len(keys(recs)); n != 0 {
			t.Errorf("%s: re-parse from cursor %d emitted %d events", p, end, n)
		}
		if end2 != end {
			t.Errorf("%s: re-parse from cursor %d returned %d", p, end, end2)
		}
	}
}

// cursors parses every source from 0 and returns the events and cursor
// per source.
func cursors(t testing.TB, f Factory, dir string) (map[string][]eventKey, map[string]int64) {
	a := f(dir)
	evs, ends := map[string][]eventKey{}, map[string]int64{}
	for _, p := range sources(t, a) {
		recs, end := mustParse(t, a, p, 0)
		evs[p], ends[p] = keys(recs), end
	}
	return evs, ends
}

// resumeAfter changes the sources with step, parses every source from its
// old cursor and checks that the old events plus the new ones equal a
// parse from 0 of the changed sources. It returns how many events the
// resumed parses emitted.
func resumeAfter(t testing.TB, f Factory, dir string, step func(testing.TB, string), what string) int {
	t.Helper()
	before, ends := cursors(t, f, dir)
	step(t, dir)
	after, _ := cursors(t, f, dir)
	a := f(dir)
	added := 0
	for _, p := range sources(t, a) {
		rest, end := mustParse(t, a, p, ends[p])
		added += len(keys(rest))
		if end < ends[p] {
			t.Errorf("%s after %s: cursor went back from %d to %d", p, what, ends[p], end)
		}
		got := append(slices.Clone(before[p]), keys(rest)...)
		if !slices.Equal(got, after[p]) {
			t.Errorf("%s after %s: resuming from cursor %d gives %d+%d events, a parse from 0 %d, or they differ",
				p, what, ends[p], len(before[p]), len(keys(rest)), len(after[p]))
		}
	}
	return added
}

// checkCursorGrowth: entries the harness adds after a parse are read from
// the cursor, nothing is lost or repeated.
func checkCursorGrowth(t testing.TB, f Factory, fx CursorFixture, dir string) {
	if added := resumeAfter(t, f, dir, fx.Grow, "growing"); added == 0 {
		t.Errorf("Grow added no events that a parse from the cursor reads")
	}
}

// checkCursorUnfinished: an entry still being written is not emitted, and
// the cursor waits before it, so the finished entry is read in full.
func checkCursorUnfinished(t testing.TB, f Factory, fx CursorFixture, dir string) {
	fx.Grow(t, dir)
	if added := resumeAfter(t, f, dir, fx.Finish, "finishing"); added == 0 {
		t.Errorf("finishing the open entries emitted nothing from the cursor: the cursor passed them")
	}
}
