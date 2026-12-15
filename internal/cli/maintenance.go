package cli

import (
	"context"
	"errors"
	"fmt"
	"github.com/seletz/total-recall/internal/config"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
)

// RecommendedPageSize is the page size maintenance uses by default and
// status recommends; see ops.RecommendedPageSize.
const RecommendedPageSize = ops.RecommendedPageSize

// MaintenanceJSON is the JSON output of maintenance. Every key is always
// present; Backup is null without a backup (dry run).
type MaintenanceJSON struct {
	DB         string          `json:"db"`
	DryRun     bool            `json:"dry_run"`
	Swapped    bool            `json:"swapped"`
	PageSize   int             `json:"page_size"`
	Backup     NullString      `json:"backup"`
	Before     store.PageStats `json:"before"`
	After      store.PageStats `json:"after"`
	SavedBytes int64           `json:"saved_bytes"`
	DurationMS int64           `json:"duration_ms"`
}

func (e *env) maintenanceCmd() *cobra.Command {
	var of outputFlags
	var pageSize int
	var dryRun bool
	var wait time.Duration
	var pruneRev int64
	var mergeLinked bool
	c := &cobra.Command{
		Use:   "maintenance",
		Short: "Rebuild the archive with a new page size (VACUUM) after a backup",
		Long: `Rebuild the archive file compactly with the given page size and replace it
atomically: backup as with "backup", exclusive lock against hooks, WAL
checkpoint, PRAGMA page_size + VACUUM INTO a copy next to the database,
integrity check and row counts of the copy, then the swap. Any failure
before the swap leaves the archive untouched.

Hooks that start while the lock is held skip their run and catch up from
the stored offset at the next hook. Readers (TUI, status) block the
checkpoint; close them first. Needs free space of about twice the archive
size next to the database.

  --dry-run                build and measure the copy only, then delete it:
                           no backup, no lock, the archive is not changed
  --prune-tenant-exits REV instead of the rebuild: after a backup and under
                           the same lock, delete the tenant exits up to
                           revision REV (serve readers whose pass began
                           below it must read from the beginning)
  --merge-linked-sources   instead of the rebuild: after a backup and under
                           the same lock, merge the sources recorded under a
                           path that is or was a symbolic link to a
                           transcript (an account sharing the projects dir)
                           into the one the scan lists. Events and meta
                           records move, none is lost; copies of a
                           transcript are files of their own and stay. With
                           --dry-run it only counts`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		if pageSize < 512 || pageSize > 65536 || pageSize&(pageSize-1) != 0 {
			return usagef("--page-size %d is not a power of two between 512 and 65536", pageSize)
		}
		if _, err := os.Stat(cfg.DB); err != nil {
			return errKind(ErrKindDB, fmt.Errorf("no archive at %s", cfg.DB))
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if mergeLinked {
			if cmd.Flags().Changed("prune-tenant-exits") || cmd.Flags().Changed("page-size") {
				return usagef("--merge-linked-sources cannot be combined with --prune-tenant-exits or --page-size")
			}
			return e.mergeLinkedSources(ctx, cfg, o, dryRun, wait)
		}
		if cmd.Flags().Changed("prune-tenant-exits") {
			if dryRun || cmd.Flags().Changed("page-size") {
				return usagef("--prune-tenant-exits cannot be combined with --dry-run or --page-size")
			}
			return e.pruneTenantExits(ctx, cfg, o, pruneRev, wait)
		}
		opts := ops.MaintainOptions(cfg, e.app.Now(), pageSize, dryRun, wait)
		log := logfile.New(cfg.LogPath(), e.app.Now)
		opts.Logf = func(f string, a ...any) {
			log.Infof(f, a...)
			if !o.format.IsJSON() {
				_, _ = fmt.Fprintf(o.w, f+"\n", a...)
			}
		}
		res, err := store.Maintain(ctx, cfg.DB, opts)
		if err != nil {
			return maintenanceError(err)
		}
		out := MaintenanceJSON{DB: cfg.DB, DryRun: res.DryRun, Swapped: res.Swapped, PageSize: pageSize,
			Backup: NullString(res.Backup), Before: res.Before, After: res.After,
			SavedBytes: res.Before.SizeBytes - res.After.SizeBytes, DurationMS: res.Duration.Milliseconds()}
		if o.format.IsJSON() {
			return o.object(out)
		}
		if res.DryRun {
			_, _ = fmt.Fprintln(o.w, "dry run: the archive was not changed; the rebuilt copy was measured and deleted")
		}
		return o.table([]string{"", "BEFORE", "AFTER"}, maintenanceRows(res.Before, res.After))
	})
	of.register(c)
	c.Flags().IntVar(&pageSize, "page-size", RecommendedPageSize, "page size of the rebuilt archive (power of two, 512 to 65536)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "measure only: build and delete the copy, change nothing")
	c.Flags().DurationVar(&wait, "wait", 60*time.Second, "how long to wait for running hooks to release the archive")
	c.Flags().Int64Var(&pruneRev, "prune-tenant-exits", 0, "instead of the rebuild: delete the tenant exits up to this revision after a backup (readers of serve whose pass began below it read from the beginning)")
	c.Flags().BoolVar(&mergeLinked, "merge-linked-sources", false, "instead of the rebuild: merge the sources recorded under a linked path into the one the scan lists, after a backup")
	return c
}

// mergeLinkedSources runs maintenance --merge-linked-sources.
func (e *env) mergeLinkedSources(ctx context.Context, cfg *config.Config, o *output, dryRun bool, wait time.Duration) error {
	start := time.Now()
	log := logfile.New(cfg.LogPath(), e.app.Now)
	res, err := ops.MergeLinkedSources(ctx, cfg, e.app.Now(), dryRun, wait, func(f string, a ...any) {
		log.Infof(f, a...)
		if !o.format.IsJSON() {
			_, _ = fmt.Fprintf(o.w, f+"\n", a...)
		}
	})
	if err != nil {
		return maintenanceError(err)
	}
	if o.format.IsJSON() {
		return o.object(MergeLinkedJSON{DB: cfg.DB, DryRun: res.DryRun, Backup: NullString(res.Backup), Sources: res.Sources,
			Events: res.Events, Meta: res.Meta, Kept: res.Kept, DurationMS: time.Since(start).Milliseconds()})
	}
	_, err = fmt.Fprintln(o.w, ops.FormatLinked(res))
	return err
}

// MergeLinkedJSON is the JSON output of maintenance
// --merge-linked-sources.
type MergeLinkedJSON struct {
	DB     string `json:"db"`
	DryRun bool   `json:"dry_run"`
	// Backup is the backup written first; null in a dry run and when
	// there was nothing to merge.
	Backup NullString `json:"backup"`
	// Sources counts the rows merged, Events and Meta what moved with
	// them; in a dry run what would.
	Sources int   `json:"sources"`
	Events  int64 `json:"events"`
	Meta    int64 `json:"meta"`
	// Kept counts the rows that look like a linked path but stay, because
	// they are not proven to be the same file.
	Kept       int   `json:"kept"`
	DurationMS int64 `json:"duration_ms"`
}

// pruneTenantExits runs maintenance --prune-tenant-exits.
func (e *env) pruneTenantExits(ctx context.Context, cfg *config.Config, o *output, rev int64, wait time.Duration) error {
	start := time.Now()
	opts := ops.MaintainOptions(cfg, e.app.Now(), RecommendedPageSize, false, wait)
	log := logfile.New(cfg.LogPath(), e.app.Now)
	opts.Logf = func(f string, a ...any) {
		log.Infof(f, a...)
		if !o.format.IsJSON() {
			_, _ = fmt.Fprintf(o.w, f+"\n", a...)
		}
	}
	res, err := store.PruneExits(ctx, cfg.DB, rev, opts)
	if err != nil {
		if errors.Is(err, store.ErrPruneRevision) {
			return usagef("%v", err)
		}
		return maintenanceError(err)
	}
	out := PruneJSON{DB: cfg.DB, Backup: NullString(res.Backup), Deleted: res.Deleted, PrunedRev: res.PrunedRev, DurationMS: time.Since(start).Milliseconds()}
	if o.format.IsJSON() {
		return o.object(out)
	}
	_, err = fmt.Fprintf(o.w, "%d tenant exits deleted, pruned up to revision %d\n", out.Deleted, out.PrunedRev)
	return err
}

// PruneJSON is the JSON output of maintenance --prune-tenant-exits.
type PruneJSON struct {
	DB string `json:"db"`
	// Backup is the backup written first.
	Backup NullString `json:"backup"`
	// Deleted counts the exits deleted, PrunedRev is the new pruned
	// revision: a reader whose pass began below it reads from the
	// beginning (410 cursor_expired from serve).
	Deleted    int64 `json:"deleted"`
	PrunedRev  int64 `json:"pruned_rev"`
	DurationMS int64 `json:"duration_ms"`
}

// maintenanceError tags a Maintain error with its kind.
func maintenanceError(err error) error {
	switch {
	case errors.Is(err, store.ErrWritersActive), errors.Is(err, store.ErrReadersActive), errors.Is(err, store.ErrDiskSpace),
		errors.Is(err, store.ErrMaintenance):
		return errKind(ErrKindDB, err)
	}
	return err
}

// maintenanceRows renders the before/after comparison.
func maintenanceRows(b, a store.PageStats) [][]string {
	size := func(ps store.PageStats) string { return fmt.Sprintf("%.1f MiB", float64(ps.SizeBytes)/(1<<20)) }
	after := size(a)
	if b.SizeBytes > 0 {
		after += fmt.Sprintf("  (%+.1f %%)", float64(a.SizeBytes-b.SizeBytes)*100/float64(b.SizeBytes))
	}
	n := func(v int64) string { return fmt.Sprint(v) }
	return [][]string{
		{"size", size(b), after},
		{"page size", n(int64(b.PageSize)), n(int64(a.PageSize))},
		{"pages", n(b.PageCount), n(a.PageCount)},
		{"freelist pages", n(b.FreelistPages), n(a.FreelistPages)},
		{"sessions", n(int64(b.Sessions)), n(int64(a.Sessions))},
		{"events", n(int64(b.Events)), n(int64(a.Events))},
		{"sources", n(int64(b.Sources)), n(int64(a.Sources))},
	}
}
