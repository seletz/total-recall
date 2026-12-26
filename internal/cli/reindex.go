package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
)

func (e *env) reindexCmd() *cobra.Command {
	var actors, toolInput, tenants, dryRun bool
	c := &cobra.Command{
		Use:   "reindex",
		Short: "Recompute derived fields of stored events and sessions",
		Long: `Recompute derived fields of events and sessions already in the
archive, without reading the transcripts again.

  reindex --actors         apply the current actor rules (built-in and
                           [harness.<name>.actors] in the configuration) to
                           every stored user message and update the actors
                           that differ; idempotent
  reindex --tool-input     store the path or command of every Crush tool
                           call instead of the JSON of its arguments, as
                           stats --tools --path expects; idempotent
  reindex --tenants        give every subagent the tenant of its parent
                           session (archives written before v1.20.0);
                           manual assignments stay; idempotent
  --dry-run                only report how many events or sessions would
                           change`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !actors && !toolInput && !tenants {
				return fmt.Errorf("reindex: give --actors, --tool-input or --tenants")
			}
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			log := logfile.New(cfg.LogPath(), e.app.Now)
			st, err := ops.OpenWrite(cfg, log)
			if err != nil {
				return err
			}
			defer func() { _ = st.Close() }()
			d, err := ops.Deps(cfg, st, log)
			if err != nil {
				return err
			}
			if actors {
				sum, err := ingest.Reclassify(cmd.Context(), d, dryRun)
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintln(e.out(cfg), ops.FormatReclassify(sum))
			}
			if toolInput {
				sum, err := ingest.ReindexToolInput(cmd.Context(), d, dryRun)
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintln(e.out(cfg), ops.FormatToolInput(sum))
			}
			if tenants {
				start := time.Now()
				sum, err := st.InheritTenants(cmd.Context(), dryRun)
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintln(e.out(cfg), ops.FormatInheritTenants(sum, dryRun, time.Since(start)))
			}
			return nil
		},
	}
	f := c.Flags()
	f.BoolVar(&actors, "actors", false, "reclassify the actor of every stored user message with the current rules")
	f.BoolVar(&toolInput, "tool-input", false, "recompute the stored argument text of tool calls (Crush)")
	f.BoolVar(&tenants, "tenants", false, "give every subagent the tenant of its parent session")
	f.BoolVar(&dryRun, "dry-run", false, "only count what would change, write nothing")
	return c
}
