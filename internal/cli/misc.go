package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/pool"
	"github.com/seletz/total-recall/internal/skill"
	"github.com/seletz/total-recall/internal/store"
)

// ---- backup ----

// BackupJSON is the JSON output of backup. Every key is always present.
type BackupJSON struct {
	DB string `json:"db"`
	// Backup is the new copy, or with --if-older the newest one when the
	// backup was skipped (Written false).
	Backup     NullString `json:"backup"`
	Written    bool       `json:"written"`
	SizeBytes  int64      `json:"size_bytes"`
	AgeSeconds int64      `json:"age_seconds"`
	// Pool is the copy in [backup] pool_dir, null without one.
	Pool       *BackupPoolJSON `json:"pool"`
	DurationMS int64           `json:"duration_ms"`
}

// BackupPoolJSON is the pool copy of a backup.
type BackupPoolJSON struct {
	Path string `json:"path"`
	// Copied is false when the pool had this copy already; Removed are the
	// older copies of the host the new one replaced.
	Copied  bool     `json:"copied"`
	Removed []string `json:"removed"`
}

func (e *env) backupCmd() *cobra.Command {
	var of outputFlags
	var ifOlder string
	var detach, replacePool bool
	c := &cobra.Command{
		Use:   "backup",
		Short: "Write a compressed, consistent copy of the archive and prune old copies",
		Long: `Write dir/archive-YYYY-MM-DD.db.zst (date in the configured time zone): a
VACUUM INTO copy, zstd-compressed. A new copy never replaces an existing one:
if the day already has a copy in any format, the name gets the time of day
(archive-YYYY-MM-DD-HHMM.db.zst), within the same minute also a number
(archive-YYYY-MM-DD-HHMM-2.db.zst).

Then keep all copies of the newest backup.keep_daily days plus the newest copy
of each month (backup.keep_monthly months, 0 = all); each deleted copy is logged.
Copies from older versions (archive-YYYY-MM-DD.db.gz, archive-YYYY-MM-DD.db)
count alike. Restore a copy with "total-recall restore".

With [backup] pool_dir set, the newest copy is also put into the pool
directory, into the folder of the configured host. If that folder holds the
copy of another archive (another machine or config with the same host name),
it is left alone and backup fails with a conflict after writing the local
copy; --replace-pool replaces it on purpose. --json reports the copy (written or, with --if-older, skipped),
its size and age, and the pool copy.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		log := logfile.New(cfg.LogPath(), e.app.Now)
		if detach {
			if o.format.IsJSON() {
				return usagef("--detach returns before the backup is written; it has no --json output")
			}
			if err := e.app.StartDetached(childArgs(e.app.Args), cfg.LogPath()); err != nil {
				log.Errorf("backup: detach: %v", err)
			}
			return nil
		}
		var text io.Writer
		if !o.format.IsJSON() {
			text = e.out(cfg)
		}
		res, err := e.runBackup(cmd, cfg, ifOlder, replacePool, log, text)
		if err != nil && e.g.detachedChild {
			log.Errorf("backup: %v", err)
			return errSilent
		}
		if err != nil {
			return err
		}
		if o.format.IsJSON() {
			return o.object(res)
		}
		return nil
	})
	of.register(c)
	c.Flags().StringVar(&ifOlder, "if-older", "", "only back up if the newest copy is older than this duration, e.g. 24h")
	c.Flags().BoolVar(&detach, "detach", false, "run in a detached background process and return immediately")
	c.Flags().BoolVar(&replacePool, "replace-pool", false, "replace the pool copy of the host even if it is of another archive")
	return c
}

// runBackup writes a backup (or skips it with ifOlder) and publishes the
// pool copy; the lines of the text output go to text unless it is nil.
func (e *env) runBackup(cmd *cobra.Command, cfg *config.Config, ifOlder string, replacePool bool, log *logfile.Logger, text io.Writer) (BackupJSON, error) {
	if text == nil {
		text = io.Discard
	}
	now, start := e.app.Now(), time.Now()
	res := BackupJSON{DB: cfg.DB}
	finish := func(p string, t time.Time) (BackupJSON, error) {
		res.Backup = NullString(p)
		res.AgeSeconds = int64(max(now.Sub(t), 0) / time.Second)
		if fi, err := os.Stat(p); err == nil {
			res.SizeBytes = fi.Size()
		}
		pub, err := publishPool(cmd.Context(), text, cfg, log, replacePool)
		res.Pool = pub
		res.DurationMS = time.Since(start).Milliseconds()
		if err != nil {
			// the local copy is there: the error object names it
			err = localBackupError{err: err, backup: p, written: res.Written}
		}
		return res, err
	}
	if ifOlder != "" {
		d, err := time.ParseDuration(ifOlder)
		if err != nil {
			return res, usagef("invalid --if-older %q: %v", ifOlder, err)
		}
		p, t, err := store.LastBackup(cfg.Backup.Dir, cfg.Location())
		if err != nil {
			return res, err
		}
		if p != "" && now.Sub(t) < d {
			if err := store.EnsureBackupNote(cfg.DB, p, t); err != nil {
				if log != nil {
					log.Warnf("backup: status file next to the database not written: %v", err)
				}
			}
			_, _ = fmt.Fprintf(text, "backup skipped: %s is %s old (< %s)\n", p, duration(now.Sub(t)), d)
			return finish(p, t)
		}
	}
	if _, err := os.Stat(cfg.DB); errors.Is(err, fs.ErrNotExist) {
		return res, errNoArchive(cfg.DB)
	}
	// backup is the step before a migration, so it accepts an older schema.
	st, err := ops.OpenWrite(cfg, log, store.AllowOutdated())
	if err != nil {
		return res, errKind(ErrKindDB, err)
	}
	defer func() { _ = st.Close() }()
	p, err := st.Backup(cmd.Context(), cfg.Backup.Dir, now.In(cfg.Location()), cfg.Backup.KeepDaily, cfg.Backup.KeepMonthly)
	if err != nil {
		return res, err
	}
	res.Written = true
	_, _ = fmt.Fprintf(text, "backup written: %s\n", p)
	return finish(p, now)
}

// publishPool puts the newest backup into the pool directory when
// [backup] pool_dir is set (internal/pool): after a new backup, and after
// a skipped one, so a copy the pool lacks arrives with the next hook. It
// returns nil without a pool directory.
func publishPool(ctx context.Context, out io.Writer, cfg *config.Config, log *logfile.Logger, replace bool) (*BackupPoolJSON, error) {
	r, ok, err := ops.PublishPool(ctx, cfg, replace)
	if fe := (*pool.ForeignCopyError)(nil); errors.As(err, &fe) {
		return nil, errKind(ErrKindConflict, err)
	}
	if !ok || err != nil {
		return nil, err
	}
	for _, p := range r.Removed {
		if log != nil {
			log.Infof("backup: replaced the older pool copy %s", p)
		}
	}
	pub := &BackupPoolJSON{Path: r.Path, Copied: r.Copied, Removed: append([]string{}, r.Removed...)}
	if !r.Copied {
		_, _ = fmt.Fprintf(out, "pool copy: %s (unchanged)\n", r.Path)
		return pub, nil
	}
	_, _ = fmt.Fprintf(out, "pool copy: %s\n", r.Path)
	return pub, nil
}

// ---- restore ----

func (e *env) restoreCmd() *cobra.Command {
	var to string
	var force bool
	c := &cobra.Command{
		Use:   "restore BACKUP_FILE",
		Short: "Restore a backup copy (.db.zst, .db.gz or .db) into a database file",
		Long: `Decompress BACKUP_FILE into a database file: --to PATH, default the
configured database. An existing target is never replaced unless --force is
given; then its -wal/-shm files are removed too, so stop running ingests first.
The restored data is checked before the target is touched.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			dst := to
			if dst == "" {
				dst = cfg.DB
			}
			if err := store.Restore(cmd.Context(), args[0], dst, force); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "restored %s to %s\n", args[0], dst)
			return nil
		},
	}
	c.Flags().StringVar(&to, "to", "", "target database path (default: the configured database)")
	c.Flags().BoolVar(&force, "force", false, "replace an existing target database")
	return c
}

// ---- hooks ----

func (e *env) hooksCmd() *cobra.Command {
	c := &cobra.Command{Use: "hooks", Short: "Hook configuration for harnesses"}
	var h, binary string
	var crushrc bool
	p := &cobra.Command{
		Use:   "print",
		Short: "Print the hook configuration for a harness",
		Long: `Print the hooks block for the harness settings. For Claude Code, merge it
into ~/.claude/settings.json; for Crush, into ~/.config/crush/crush.json
(do not replace existing hooks), or with --crushrc as lines for Crush's
shell config ~/.config/crush/crushrc. OpenCode has no shell hooks: for it, the
command prints a plugin (JavaScript) to save as
~/.config/opencode/plugins/total-recall.js; it names the database of
[harness.opencode]. For Vibe it prints the entries (TOML) to append to
~/.vibe/hooks.toml, or hooks.toml in $VIBE_HOME.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if crushrc && h != "crush" {
				return usagef("hooks print: --crushrc is for --harness crush")
			}
			switch h {
			case "claude":
				return writeJSON(cmd.OutOrStdout(), ops.ClaudeHooks(binary))
			case "crush":
				if crushrc {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), ops.CrushRCHooks(binary))
					return err
				}
				return writeJSON(cmd.OutOrStdout(), ops.CrushHooks(binary))
			case "opencode":
				cfg, err := e.loadConfig()
				if err != nil {
					return err
				}
				_, err = io.WriteString(cmd.OutOrStdout(), ops.OpenCodePlugin(binary, ops.TildeHome(cfg.Harness.OpenCode.DB, cmp.Or(e.app.Home, cfg.Home))))
				return err
			case "vibe":
				_, err := fmt.Fprintln(cmd.OutOrStdout(), ops.VibeHooks(binary))
				return err
			}
			return fmt.Errorf("unknown harness %q (supported: claude, crush, opencode, vibe)", h)
		},
	}
	p.Flags().StringVar(&h, "harness", "claude", "harness: claude, crush, opencode or vibe")
	p.Flags().StringVar(&binary, "binary", "total-recall", "command used in the hooks, e.g. an absolute path")
	p.Flags().BoolVar(&crushrc, "crushrc", false, "with --harness crush: hook lines for Crush's shell config crushrc instead of the crush.json block")
	c.AddCommand(p)
	return c
}

// ---- config ----

// ConfigJSON is the JSON output of config show. Every key is always
// present; Problems is [] without problems.
type ConfigJSON struct {
	File       string        `json:"file"`
	FileOrigin string        `json:"file_origin"`
	Loaded     bool          `json:"loaded"`
	Values     []ConfigValue `json:"values"`
	// Catalog describes every settable key (kind, allowed values, default,
	// help), the key bindings "keys.<action>" included.
	Catalog []ConfigKeyJSON `json:"catalog"`
	// Projects are the [[project]] definitions in file order.
	Projects []ProjectJSON `json:"projects"`
	// Problems are the errors of the tables that are checked when used
	// ([work], [tui], [keys]); the command exits non-zero when there are any.
	Problems []string `json:"problems"`
}

// ConfigKeyJSON describes one key of the configuration for a settings
// editor: Kind is string, path, clock, bool, int, float, duration, enum,
// list or table (a table is edited as a whole, see config project); Enum
// lists the allowed values of an enum and is [] otherwise; Default is the
// built-in value as config show prints it, null for a table or when empty.
type ConfigKeyJSON struct {
	Key     string     `json:"key"`
	Kind    string     `json:"kind"`
	Enum    []string   `json:"enum"`
	Default NullString `json:"default"`
	Help    string     `json:"help"`
}

// ConfigValue is one effective value; Value is null when empty.
type ConfigValue struct {
	Key    string     `json:"key"`
	Value  NullString `json:"value"`
	Origin string     `json:"origin"`
}

func (e *env) configCmd() *cobra.Command {
	c := &cobra.Command{Use: "config", Short: "Show, initialize or edit the configuration"}
	c.AddCommand(e.configProjectCmd(), e.configProjectsCmd())
	var of outputFlags
	show := &cobra.Command{
		Use:   "show",
		Short: "Show the effective configuration with the origin of each value",
		Args:  usageArgs(cobra.NoArgs),
	}
	show.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		out := ConfigJSON{File: cfg.Path, FileOrigin: string(cfg.PathOrigin), Loaded: cfg.Loaded, Values: []ConfigValue{}, Catalog: configCatalog(cfg), Projects: projectsJSON(cfg), Problems: []string{}}
		for _, en := range cfg.Entries() {
			out.Values = append(out.Values, ConfigValue{Key: en.Key, Value: NullString(en.Value), Origin: string(en.Origin)})
		}
		out.Values = append(out.Values, ConfigValue{Key: "log (effective)", Value: NullString(cfg.LogPath()), Origin: string(cfg.Origin("log"))})
		problems := cfg.Problems()
		for _, p := range problems {
			out.Problems = append(out.Problems, p.Error())
		}
		if o.format.IsJSON() {
			if err := o.object(out); err != nil {
				return err
			}
			if len(problems) > 0 {
				return errSilent
			}
			return nil
		}
		state := "not found, defaults apply"
		if cfg.Loaded {
			state = "loaded"
		}
		w := o.w
		_, _ = fmt.Fprintf(w, "config file: %s (%s, %s)\n\n", cfg.Path, cfg.PathOrigin, state)
		rows := make([][]string, 0, len(out.Values))
		for _, v := range out.Values {
			rows = append(rows, []string{v.Key, string(v.Value), v.Origin})
		}
		if err := o.table([]string{"KEY", "VALUE", "ORIGIN"}, rows); err != nil {
			return err
		}
		if len(problems) == 0 {
			return nil
		}
		_, _ = fmt.Fprintln(w, "\nproblems (checked when a command uses the table; hooks and ingest are not affected):")
		for _, p := range problems {
			_, _ = fmt.Fprintf(w, "  %s\n", p)
		}
		return errSilent
	})
	of.register(show)
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Write a commented config template (never overwrites)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			path := e.g.config
			if cfg != nil {
				path = cfg.Path
			}
			if err := config.WriteTemplate(path); err != nil {
				if errors.Is(err, fs.ErrExist) {
					return fmt.Errorf("%s exists, not overwriting", path)
				}
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
			return nil
		},
	}
	c.AddCommand(show, initCmd, e.configSetCmd(), e.configUnsetCmd())
	return c
}

// ---- llm ----

func (e *env) llmCmd() *cobra.Command {
	var skillFlag bool
	c := &cobra.Command{
		Use:   "llm",
		Short: "Output for coding agents (--skill: the embedded SKILL.md)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !skillFlag {
				return fmt.Errorf("llm: use --skill")
			}
			_, err := fmt.Fprint(cmd.OutOrStdout(), skill.Text())
			return err
		},
	}
	c.Flags().BoolVar(&skillFlag, "skill", false, "print the agent skill (SKILL.md)")
	return c
}
