package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/analytics/internal/duck"
	"github.com/seletz/total-recall/analytics/internal/report"
	"github.com/seletz/total-recall/analytics/internal/star"
	"github.com/seletz/total-recall/analytics/internal/tui"
	"github.com/seletz/total-recall/internal/config"
)

// tuiMetrics are the choices of --show, as the show row names them.
var tuiMetrics = []string{"events", "human", "agent", "sessions", "tool calls", "tokens", "hours"}

func newTUICmd(a *App) *cobra.Command {
	var show, by, period, span, host string
	var noMouse bool
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Browse the usage of the pool over time in the terminal",
		Long: `The usage of the analytics database as a chart over time with its totals:
what is counted (--show), how it is split (--by), the period and the host
are toggle rows, chosen with keys or a click; ←/→ and the mouse wheel move
the range. --span chooses the range: fit (as many periods as fit, moved by
half a window) or exactly one calendar week, month or year (moved by one). The numbers are those of usage and worktime. The
database is opened only while a view loads, so build can run meanwhile;
r reloads. The header names what the next build would load (new events,
changed sessions, newer pool copies, as status); B or a click on the hint runs it: the build
of the archive, or build --pool when the sources came from the pool.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains(tuiMetrics, show) {
				return usagef("--show %s: want %s", show, orList(tuiMetrics))
			}
			if !slices.Contains(tui.Spans, span) {
				return usagef("--span %s: want %s", span, orList(tui.Spans))
			}
			cfg, err := a.config()
			if err != nil {
				return err
			}
			db, path, err := a.openAnalytics(cmd.Context(), cfg, true)
			if err != nil {
				return err
			}
			tz, err := star.Setting(cmd.Context(), db, "tz")
			_ = db.Close()
			if err != nil {
				return errKind(ErrKindDB, err)
			}
			m := tui.New(tui.Options{
				Path: path, Home: cfg.Home, TZ: tz, Metric: show, By: by, Period: period, Span: span, Host: host, NoMouse: noMouse,
				Load: func(ctx context.Context, run func(report.Querier) error) error {
					db, err := a.open(ctx, duck.Options{Path: path, ReadOnly: true})
					if err != nil {
						return err
					}
					defer func() { _ = db.Close() }()
					return run(db)
				},
				Pending: func(ctx context.Context) (tui.Pending, error) { return a.pending(ctx, cfg, path) },
				Build:   func(ctx context.Context) (string, error) { return a.buildFromTUI(ctx, cfg, path) },
			})
			_, err = tea.NewProgram(m, tea.WithContext(cmd.Context()), tea.WithInput(a.Stdin), tea.WithOutput(a.Stdout)).Run()
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&show, "show", "events", "what to count: "+orList(tuiMetrics))
	f.StringVar(&by, "by", "", "split by project, host, model, tool, account (hours: category, project, host); default the first")
	f.StringVar(&period, "period", "week", "day, week or month")
	f.StringVar(&span, "span", "fit", "range: fit, week, month or year (one calendar unit)")
	f.StringVar(&host, "host", "", "only this host (default every host)")
	f.BoolVar(&noMouse, "no-mouse", false, "leave the terminal's mouse reports off")
	return cmd
}

// pending is what the next build would load, for the header of the TUI:
// what status counts, summed over the sources.
func (a *App) pending(ctx context.Context, cfg *config.Config, path string) (tui.Pending, error) {
	pc, err := poolCheckOf(cfg)
	if err != nil {
		return tui.Pending{}, err
	}
	db, err := a.open(ctx, duck.Options{Path: path, ReadOnly: true})
	if err != nil {
		return tui.Pending{}, err
	}
	defer func() { _ = db.Close() }()
	srcs, err := star.Sources(ctx, db)
	if err != nil {
		return tui.Pending{}, err
	}
	states, err := sourceStates(ctx, db, srcs, pc)
	return pendingOf(states), err
}

// buildFromTUI runs the build the TUI offers: build --pool when a loaded
// source is not the archive of the config and the config has a pool
// directory, else the build of that archive. It returns the summary for
// the header.
func (a *App) buildFromTUI(ctx context.Context, cfg *config.Config, path string) (string, error) {
	db, err := a.open(ctx, duck.Options{Path: path, ReadOnly: true})
	if err != nil {
		return "", err
	}
	srcs, err := star.Sources(ctx, db)
	_ = db.Close()
	if err != nil {
		return "", err
	}
	archive, _ := filepath.Abs(cfg.DB)
	pool := false
	for _, s := range srcs {
		pool = pool || (s.Archive != archive && cfg.Backup.PoolDir != "")
	}
	args := a.globalArgs(path)
	args = append(args, "build", "--json")
	if pool {
		args = append(args, "--pool")
	}
	var out, errOut bytes.Buffer
	sub := App{Args: args, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: a.Getenv, Home: a.Home, Now: a.Now, Hostname: a.Hostname}
	if code := Main(&sub); code != 0 {
		return "", fmt.Errorf("build: %s", strings.TrimSpace(strings.TrimPrefix(errOut.String(), "total-recall-analytics: ")))
	}
	var builds []BuildJSON
	if pool {
		var p BuildPoolJSON
		if err := json.Unmarshal(out.Bytes(), &p); err != nil {
			return "", err
		}
		builds = p.Builds
	} else {
		var b BuildJSON
		if err := json.Unmarshal(out.Bytes(), &b); err != nil {
			return "", err
		}
		builds = []BuildJSON{b}
	}
	return buildSummary(builds), nil
}

// buildSummary is the header line after a build from the TUI.
func buildSummary(builds []BuildJSON) string {
	var parts []string
	for _, b := range builds {
		s := fmt.Sprintf("%s batch %d (%s)", b.Source, b.BatchID, b.Mode)
		if b.Mode != "full" {
			s += ", " + tui.Pending{Events: int64(b.NewEvents)}.String()
			if b.ChangedSessions > 0 {
				s += ", " + tui.Pending{Changed: b.ChangedSessions}.String()
			}
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// globalArgs repeats the global flags of this run for a sub-run, with the
// analytics database at path.
func (a *App) globalArgs(path string) []string {
	args := []string{"--db", path}
	if a.configFile != "" {
		args = append(args, "--config", a.configFile)
	}
	if a.archive != "" {
		args = append(args, "--archive", a.archive)
	}
	if a.tz != "" {
		args = append(args, "--tz", a.tz)
	}
	return args
}
