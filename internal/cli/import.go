package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claudeai"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
)

// importCmd is `import KIND EXPORT...`: data a harness only gives out as
// an export, read explicitly (#500). The only kind is claude-ai, the data
// export of claude.ai.
func (e *env) importCmd() *cobra.Command {
	var projects string
	var reread bool
	c := &cobra.Command{
		Use:   "import KIND [--projects FILE] [--reread] EXPORT...",
		Short: "Import an export of a harness that keeps its sessions in the cloud (claude-ai)",
		Long: `Import the data export of a harness whose sessions leave no local
transcript.

  import claude-ai EXPORT...   the data export of claude.ai (Settings,
                               Privacy, Export data): the ZIP it sends, the
                               directory it unpacks to, or conversations.json.
                               Every chat becomes a session of harness
                               claude-ai. Importing the same export again
                               changes nothing; a newer export adds what is
                               new (messages are matched by their UUID).
                               Attachments keep their extracted text as meta
                               records; uploaded files only their names.
  --projects FILE              the folders of chats: a JSON object from chat
                               UUID, claude.ai project UUID or project name to
                               a folder (absolute or ~/). Applies to the chats
                               of the exports given, also those imported
                               before (the exports are read again; events are
                               not doubled). A chat of a claude.ai project
                               without folder counts under /claude.ai/<name>,
                               a chat without project under /claude.ai; both
                               can be assigned by [[project]].
  --reread                     read the exports again (an export imported
                               before is unchanged otherwise)

The format of the export is not documented: doctor --harness claude-ai
checks the exports imported so far for fields the importer does not know.`,
		Args: usageArgs(cobra.ArbitraryArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usagef("import: give a kind (claude-ai) and the export")
			}
			if args[0] != claudeai.HarnessName {
				return usagef("import: unknown kind %q (supported: claude-ai)", args[0])
			}
			if len(args) == 1 {
				return usagef("import claude-ai: give the export (ZIP, directory or conversations.json)")
			}
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			opts := []claudeai.Option{claudeai.WithToolResultMaxBytes(cfg.Ingest.ToolResultMaxBytes)}
			if projects != "" {
				folders, err := claudeai.LoadProjectFolders(projects, cmp.Or(e.app.Home, homeDir()))
				if err != nil {
					return fmt.Errorf("import claude-ai --projects: %w", err)
				}
				opts = append(opts, claudeai.WithProjectFolders(folders))
			}
			a := claudeai.New(args[1:], opts...)
			srcs, err := a.Sources()
			if err != nil {
				return err
			}
			if len(srcs) < len(args)-1 {
				for _, p := range args[1:] {
					if _, err := os.Stat(p); err != nil {
						return fmt.Errorf("import claude-ai: %w", err)
					}
				}
				return fmt.Errorf("import claude-ai: no conversations.json in %v", args[1:])
			}
			return e.runImport(cmd.Context(), a, srcs, reread || projects != "")
		},
	}
	c.Flags().StringVar(&projects, "projects", "", "JSON file mapping chat UUIDs, claude.ai project UUIDs or names to folders")
	c.Flags().BoolVar(&reread, "reread", false, "read the exports again (to apply --projects to an export imported before)")
	return c
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// runImport ingests the sources of a with the configured ingest settings
// (redaction, raw, blobs; no memory, no git).
func (e *env) runImport(ctx context.Context, a harness.Adapter, srcs []string, reread bool) error {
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
	d.Adapters = []harness.Adapter{a}
	d.StoreMemory = false
	d.Reread = reread
	sum, err := ingest.Run(ctx, d, srcs)
	if err != nil {
		return err
	}
	out := e.out(cfg)
	_, _ = fmt.Fprintln(out, ops.FormatIngest(sum, false))
	// Ingest keeps the folder a chat has; the mapping sets it explicitly.
	if ca, ok := a.(*claudeai.Adapter); ok && ca.Mapped() {
		n, err := ingest.Reassign(ctx, d, ca.Assigned())
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "projects: %d chats assigned\n", n)
	}
	if len(sum.Errors) > 0 {
		for _, fe := range sum.Errors {
			_, _ = fmt.Fprintf(e.app.Stderr, "error: %s: %v\n", fe.Path, fe.Err)
		}
		return fmt.Errorf("%d of %d exports failed", len(sum.Errors), sum.Scanned)
	}
	return nil
}

// importedClaudeAI returns the format checker over the claude.ai exports
// imported into the archive at db that are still on disk (doctor --harness
// claude-ai).
func (e *env) importedClaudeAI(ctx context.Context, db string) (harness.FormatChecker, error) {
	var paths []string
	if _, err := os.Stat(db); err == nil {
		st, err := store.OpenReadOnly(db)
		if err != nil {
			return nil, err
		}
		defer func() { _ = st.Close() }()
		if paths, err = st.SourcePaths(ctx, claudeai.HarnessName); err != nil {
			return nil, err
		}
	}
	if len(paths) == 0 {
		return nil, usagef("doctor: no claude.ai export imported yet; run import claude-ai EXPORT")
	}
	return claudeai.New(paths), nil
}
