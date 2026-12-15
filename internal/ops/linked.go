package ops

import (
	"context"
	"fmt"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/store"
)

// LinkedResult is what MergeLinkedSources merged, or with DryRun would
// merge (#558).
type LinkedResult struct {
	DryRun bool
	// Backup is the copy written before the merge; "" in a dry run and
	// when there was nothing to merge.
	Backup string
	store.MergeResult
	// Kept counts the rows that look like a linked path but stay
	// (ingest.LinkedPlan).
	Kept int
}

// MergeLinkedSources merges the rows of sources whose path is, or was, a
// symbolic link to a file the scan lists under another name into the row
// of that name, after a backup and under the maintenance lock
// (`maintenance --merge-linked-sources`). With nothing to merge it writes
// nothing, no backup either. logf receives one line per step.
func MergeLinkedSources(ctx context.Context, cfg *config.Config, now time.Time, dryRun bool, wait time.Duration, logf func(string, ...any)) (LinkedResult, error) {
	res := LinkedResult{DryRun: dryRun}
	plan, err := previewLinked(ctx, cfg, &res)
	if err != nil || dryRun || len(plan.Merges) == 0 {
		return res, err
	}
	o := MaintainOptions(cfg, now, 0, false, wait)
	o.Logf = logf
	res.Backup, err = store.LockedStep(ctx, cfg.DB, o, func(st *store.Store) error {
		// Again under the lock: a hook may have written meanwhile.
		plan, err := ingest.LinkedSources(ctx, st, Adapters(cfg))
		if err != nil {
			return err
		}
		res.Kept = plan.Kept
		if logf != nil {
			logf("merging %d linked sources", len(plan.Merges))
		}
		res.MergeResult, err = st.MergeSources(ctx, plan.Merges)
		return err
	})
	return res, err
}

// previewLinked plans the merge on the archive opened read-only and
// counts in res what it would move.
func previewLinked(ctx context.Context, cfg *config.Config, res *LinkedResult) (ingest.LinkedPlan, error) {
	st, err := store.OpenReadOnly(cfg.DB)
	if err != nil {
		return ingest.LinkedPlan{}, err
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		return ingest.LinkedPlan{}, store.ErrSchemaOutdated
	}
	plan, err := ingest.LinkedSources(ctx, st, Adapters(cfg))
	if err != nil {
		return plan, err
	}
	res.Sources, res.Kept = len(plan.Merges), plan.Kept
	paths := make([]string, len(plan.Merges))
	for i, m := range plan.Merges {
		paths[i] = m.From
	}
	recs, err := st.SourceRecords(ctx, paths)
	if err != nil {
		return plan, err
	}
	for _, l := range recs {
		for _, r := range l {
			if r.Meta {
				res.Meta++
			} else {
				res.Events++
			}
		}
	}
	return plan, nil
}

// LinkedSources counts the rows of sources MergeLinkedSources would
// merge, for doctor.
func LinkedSources(ctx context.Context, cfg *config.Config) (int, error) {
	st, err := store.OpenReadOnly(cfg.DB)
	if err != nil {
		return 0, err
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		return 0, store.ErrSchemaOutdated
	}
	plan, err := ingest.LinkedSources(ctx, st, Adapters(cfg))
	return len(plan.Merges), err
}

// FormatLinked renders the summary line of MergeLinkedSources, e.g. "89
// linked sources merged: 19025 events and 10708 meta records moved
// to the listed path".
func FormatLinked(r LinkedResult) string {
	line := "no linked sources to merge"
	if r.Sources > 0 {
		verb, move := "merged", "moved"
		if r.DryRun {
			verb, move = "would be merged", "would move"
		}
		line = fmt.Sprintf("%d linked sources %s: %d events and %d meta records %s to the listed path", r.Sources, verb, r.Events, r.Meta, move)
	}
	if r.Kept > 0 {
		line += fmt.Sprintf("; %d kept (not proven to be the same file)", r.Kept)
	}
	return line
}

// FormatLinkedHint is the hint of doctor on n linked sources.
func FormatLinkedHint(n int) string {
	return fmt.Sprintf("hint: %d sources are recorded under a linked path of a transcript listed elsewhere; total-recall maintenance --merge-linked-sources merges them", n)
}
