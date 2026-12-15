package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// FormerSourcer is optionally implemented by a SourceOwner whose listed
// directories may have been symbolic links to each other (#558):
// FormerSources returns the listed names the file at path may have had
// then.
type FormerSourcer interface {
	FormerSources(path string) []string
}

// LinkedPlan says which rows of sources are a file the archive also has
// under the name the scan lists (#558).
type LinkedPlan struct {
	// Merges are the rows that are certainly the same file.
	Merges []store.SourceMerge
	// Kept counts the rows that look like one but stay as they are,
	// because the content does not prove it.
	Kept int
}

// LinkedSources finds the sources recorded under a path that led through
// a symbolic link to the file the scan lists under another name, from the
// time before hooks recorded the listed name (#551). It only reads.
//
// A path that still resolves to a listed one is the same file. Where the
// link has become a directory of its own since, the path says nothing
// anymore: such a row counts only when its file is gone and every event
// and meta record read from it is in the listed file, with the same ID at
// the same offset. A path with a file is that file's own row, also when
// the file began as a copy of the listed one: the scan reads both, and
// they may go separate ways.
func LinkedSources(ctx context.Context, st *store.Store, adapters []harness.Adapter) (LinkedPlan, error) {
	var plan LinkedPlan
	for _, a := range adapters {
		owner, ok := a.(SourceOwner)
		if !ok {
			continue
		}
		srcs, err := st.Sources(ctx, a.Name())
		if err != nil {
			return plan, err
		}
		known := make(map[string]bool, len(srcs))
		names := map[string]int{}
		for _, s := range srcs {
			known[s.Path] = true
			names[filepath.Base(s.Path)]++
		}
		former := map[string]string{} // path → the listed name it may have had
		offset := map[string]int64{}
		target := map[string]bool{} // listed names a row is merged into
		var paths []string
		for _, s := range srcs {
			// Without another source of the same file name there is no row
			// to merge into. Resolving a path can block (a network drive,
			// the automounter), so it is left alone.
			if names[filepath.Base(s.Path)] < 2 {
				continue
			}
			listed, ok := owner.Source(s.Path)
			switch {
			case !ok:
			case listed != s.Path:
				if known[listed] {
					plan.Merges = append(plan.Merges, store.SourceMerge{From: s.Path, To: listed})
					target[listed] = true
				}
			default:
				if to := formerName(a, s.Path, known); to != "" {
					former[s.Path], offset[s.Path] = to, s.Offset
					paths = append(paths, s.Path)
				}
			}
		}
		// A row others are merged into waits for the next run: what it
		// gets now is not proven to be in its own former target.
		paths = slices.DeleteFunc(paths, func(p string) bool { return target[p] })
		if len(paths) == 0 {
			continue
		}
		recs, err := st.SourceRecords(ctx, paths)
		if err != nil {
			return plan, err
		}
		for _, p := range paths {
			same, err := contains(ctx, a, former[p], offset[p], recs[p])
			if err != nil {
				return plan, err
			}
			if !same {
				plan.Kept++
				continue
			}
			plan.Merges = append(plan.Merges, store.SourceMerge{From: p, To: former[p]})
		}
	}
	return plan, nil
}

// formerName returns the known source with a file that path, which has
// none, may have been a link to; "" without one.
func formerName(a harness.Adapter, path string, known map[string]bool) string {
	f, ok := a.(FormerSourcer)
	if !ok {
		return ""
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	for _, c := range f.FormerSources(path) {
		if !known[c] {
			continue
		}
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c
		}
	}
	return ""
}

// contains reports whether the file at path reaches to offset and has
// every one of recs at its offset. Without records nothing is proven.
func contains(ctx context.Context, a harness.Adapter, path string, offset int64, recs []store.SourceRecord) (bool, error) {
	if len(recs) == 0 {
		return false, nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("ingest: linked sources: %w", err)
	}
	if fi.Size() < offset {
		return false, nil
	}
	missing := make(map[store.SourceRecord]bool, len(recs))
	for _, r := range recs {
		missing[r] = true
	}
	_, err = a.Parse(ctx, path, 0, func(rec model.Record) error {
		for _, e := range rec.Events {
			delete(missing, store.SourceRecord{ID: e.ID, Offset: e.SourceOffset})
		}
		for _, m := range rec.Meta {
			delete(missing, store.SourceRecord{ID: m.ID, Offset: m.SourceOffset, Meta: true})
		}
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("ingest: linked sources: %w", err)
	}
	return len(missing) == 0, nil
}
