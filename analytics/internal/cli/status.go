package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/analytics/internal/duck"
	"github.com/seletz/total-recall/analytics/internal/star"
	"github.com/seletz/total-recall/analytics/internal/tui"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/pool"
)

// StatusJSON is the output of `status --json`.
type StatusJSON struct {
	AnalyticsDB string       `json:"analytics_db"`
	SizeBytes   int64        `json:"size_bytes"`
	TZ          string       `json:"tz"`
	Zones       []string     `json:"zones"`
	Views       int          `json:"views"`
	Sources     []SourceJSON `json:"sources"`
}

// SourceJSON is one loaded archive.
type SourceJSON struct {
	Source       string  `json:"source"`
	Host         string  `json:"host"`
	Archive      string  `json:"archive"`
	ArchiveID    *string `json:"archive_id"`
	ArchiveFound bool    `json:"archive_found"`
	LastSeq      int64   `json:"last_seq"`
	Backlog      int64   `json:"backlog"`
	// ArchiveRev is the archive revision the last build loaded (change
	// tracking, total-recall schema v12), null when unknown; Changed the
	// sessions the next build reloads for changed rows (reindex
	// --actors), null when the archive has no change tracking or is not
	// found.
	ArchiveRev *int64 `json:"archive_rev"`
	Changed    *int   `json:"changed_sessions"`
	// NewerCopy is the copy in the pool folder of the source's host that
	// is newer than the one the last build --pool unpacked (null
	// otherwise, and for a source that is no pool copy): the next build
	// --pool unpacks and loads it. Backlog and Changed are those of the
	// unpacked copy, so they do not count what is new in it.
	NewerCopy *string   `json:"newer_copy"`
	Events    int64     `json:"events"`
	Sessions  int64     `json:"sessions"`
	LastBatch BatchJSON `json:"last_batch"`
}

// BatchJSON is one run.
type BatchJSON struct {
	BatchID    int64     `json:"batch_id"`
	Mode       string    `json:"mode"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	SeqFrom    int64     `json:"seq_from"`
	SeqTo      int64     `json:"seq_to"`
	Events     int64     `json:"events"`
	Sessions   int64     `json:"sessions"`
}

func newStatusCmd(a *App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the loaded sources, their watermarks and backlog",
		Long: `Lists every source (archive) of the analytics database: host, watermark,
loaded events and sessions, the last batch, and the backlog: events of the
archive above the watermark that the next build would load, and the sessions
it would reload for rows changed since (CHANGED; "?" for an archive without
change tracking or a source whose next build loads in full). For a source
from the pool, BACKLOG says "new copy" when the pool folder of its host has
a newer backup than the one the last build --pool unpacked ([backup]
pool_dir of the config); a line below the table names it.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg, err := a.config()
			if err != nil {
				return err
			}
			db, path, err := a.openAnalytics(ctx, cfg, true)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			srcs, err := star.Sources(ctx, db)
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			out := StatusJSON{AnalyticsDB: path, Views: len(star.Views()), Zones: []string{}, Sources: []SourceJSON{}}
			if fi, err := os.Stat(path); err == nil {
				out.SizeBytes = fi.Size()
			}
			if out.TZ, err = star.Setting(ctx, db, "tz"); err != nil {
				return errKind(ErrKindDB, err)
			}
			if z, err := star.Setting(ctx, db, "zones"); err != nil {
				return errKind(ErrKindDB, err)
			} else if z != "" {
				out.Zones = strings.Split(z, ",")
			}
			pc, err := poolCheckOf(cfg)
			if err != nil {
				return err
			}
			if out.Sources, err = sourceStates(ctx, db, srcs, pc); err != nil {
				return errKind(ErrKindDB, err)
			}
			if asJSON {
				return writeJSON(a.Stdout, out)
			}
			_, _ = fmt.Fprintf(a.Stdout, "%s: %s, %d views, zone %s\n\n", out.AnalyticsDB, humanBytes(out.SizeBytes), out.Views, strings.Join(out.Zones, ", "))
			tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "SOURCE\tHOST\tEVENTS\tSESSIONS\tLAST SEQ\tBACKLOG\tCHANGED\tLAST BATCH\tARCHIVE")
			for _, s := range out.Sources {
				bl := fmt.Sprint(s.Backlog)
				switch {
				case !s.ArchiveFound:
					bl = "?"
				case s.NewerCopy != nil:
					bl = "new copy"
				}
				ch := "?"
				if s.Changed != nil {
					ch = fmt.Sprint(*s.Changed)
				}
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%s\t%s\t%d %s %s\t%s\n", s.Source, s.Host, s.Events, s.Sessions, s.LastSeq, bl, ch,
					s.LastBatch.BatchID, s.LastBatch.Mode, s.LastBatch.FinishedAt.Format(time.RFC3339), s.Archive)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			for _, s := range out.Sources {
				if s.NewerCopy != nil {
					_, _ = fmt.Fprintf(a.Stdout, "\n%s: new copy in the pool, %s: run total-recall-analytics build --pool\n", s.Source, filepath.Base(*s.NewerCopy))
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output as JSON")
	return cmd
}

// backlog counts the archive's events above the watermark.
func backlog(ctx context.Context, _ *duck.DB, archive string, last int64) (int64, error) {
	// SQLite itself counts over the rowid; the scanner of an attached
	// archive would read the events table whole.
	return star.Backlog(ctx, archive, last)
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// poolCheck is where sourceStates looks for newer pool copies: the pool
// directory of the config (none: no check) and the time zone of build,
// which orders the copies.
type poolCheck struct {
	Dir string
	Loc *time.Location
}

func poolCheckOf(cfg *config.Config) (poolCheck, error) {
	loc, err := location(cfg)
	return poolCheck{Dir: cfg.Backup.PoolDir, Loc: loc}, err
}

// sourceStates are the loaded sources with their backlog, changed
// sessions and newer pool copy: status, and the header of the TUI
// (pendingOf).
func sourceStates(ctx context.Context, db *duck.DB, srcs []star.Source, pc poolCheck) ([]SourceJSON, error) {
	out := []SourceJSON{}
	for _, s := range srcs {
		j := SourceJSON{Source: s.Name, Host: s.Host, Archive: s.Archive, LastSeq: s.LastSeq, Events: s.Events, Sessions: s.Sessions,
			LastBatch: BatchJSON{BatchID: s.Batch.ID, Mode: s.Batch.Mode, StartedAt: s.Batch.StartedAt, FinishedAt: s.Batch.FinishedAt,
				SeqFrom: s.Batch.SeqFrom, SeqTo: s.Batch.SeqTo, Events: s.Batch.Events, Sessions: s.Batch.Sessions}}
		if s.ArchiveID != "" {
			id := s.ArchiveID
			j.ArchiveID = &id
		}
		if s.ArchiveRev >= 0 {
			rev := s.ArchiveRev
			j.ArchiveRev = &rev
		}
		if _, err := os.Stat(s.Archive); err == nil {
			j.ArchiveFound = true
			if j.Backlog, err = backlog(ctx, db, s.Archive, s.LastSeq); err != nil {
				return nil, err
			}
			n, tracked, err := star.Changes(ctx, s.Archive, s.ArchiveRev, s.LastSeq)
			if err != nil {
				return nil, err
			}
			if tracked {
				j.Changed = &n
			}
			e, newer, err := pool.Newer(s.Archive, pc.Dir, pc.Loc)
			if err != nil {
				return nil, err
			}
			if newer {
				j.NewerCopy = &e.Path
			}
		}
		out = append(out, j)
	}
	return out, nil
}

// pendingOf sums what the next build would load over the sources whose
// archive is there.
func pendingOf(states []SourceJSON) tui.Pending {
	var p tui.Pending
	for _, s := range states {
		p.Events += s.Backlog
		if s.Changed != nil {
			p.Changed += *s.Changed
		}
		if s.NewerCopy != nil {
			p.NewCopies++
		}
	}
	return p
}
