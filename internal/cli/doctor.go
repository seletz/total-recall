package cli

import (
	"context"
	"errors"
	"fmt"
	"github.com/seletz/total-recall/internal/harness/claudeai"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui/keys"
	"github.com/seletz/total-recall/internal/worktime"
)

// doctorFindings is the exit code of doctor when something unknown was found.
const doctorFindings = exitCode(2)

func (e *env) doctorCmd() *cobra.Command {
	var name string
	var days int
	var setup bool
	var of outputFlags
	c := &cobra.Command{
		Use:   "doctor",
		Short: "Check the harness transcripts for format drift (read-only)",
		Long: `Read all transcripts of a harness (read-only, the archive is not opened)
and report what the adapter does not know: record types that are neither
ingested nor known to be skipped, content block types it does not handle,
missing expected fields, malformed lines; plus the harness versions seen.
Problems in the config tables that are only checked when used ([work],
[tui], [keys]) are reported first. Then a hint (no finding, the exit code
stays) names the projects with your own messages in the last --days days
(default 30) that no [[project]] matches or that no [[worktime.category]]
covers, so a new repository does not go unnoticed until booking time. Each
check applies only if the table has entries; --days 0 skips the hint.

A key hint names the default keys your [keys] table takes from newer
actions, which then have no key (field "key_hints" with --json).
A second hint names a backup directory that lies in an iCloud / file provider
domain (macOS: the marker on the directory or a parent), where every backup is
synced; it is the field "backup_hint" with --json (null otherwise).
A third hint counts the sources recorded under a linked path of a transcript
(maintenance --merge-linked-sources merges them); field "linked_sources" with
--json.
A further hint names every remote URL whose sessions are counted as several
projects (two clones in different places) with the [[project]] block that
joins them; nothing is merged by itself (field "split_remotes" with --json).
A further hint counts the sessions in temporary directories (temp_dirs),
which belong to no project (field "temporary" with --json).
With --json the hint is the field "hints" of every report, apart from the
findings: project, key, missing ("project" and/or "category") and
last_active.

Findings of the live sync of a pool (experimental) come before the harness
report: pushes that fail, rows not delivered for a day, and on a central
archive hosts with sessions in conflict or a clock off by more than 30 s
(field "sync_findings" with --json).

With --harness vibe the sessions are checked too for store formats the
adapter cannot read, and the report names the sessions it leaves out (fields
"skipped" with --json) and whether Vibe's [session_logging] saves no sessions
or saves them elsewhere ("notes"). Both are no findings.

Exit code 0: nothing unknown. 2: findings (run it after a harness update).
Hints are no findings and never change the exit code.

--setup runs instead the checks of the setup page of the TUI (config file,
hooks in the Claude Code settings, MCP entry, binary on PATH, backup
directory, transcripts, archive; for every other enabled harness its hook-up
and its data, e.g. "hooks crush" and "data crush"), with the same texts, and
only reads. With
--json: {"ok", "checks":[{"name","ok","warn","text","fix"}]}; fix names what
the TUI would offer. The exit code is 0, whatever the checks say.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		if setup && (cmd.Flags().Changed("harness") || cmd.Flags().Changed("days")) {
			return usagef("doctor: --setup does not take --harness or --days")
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		if setup {
			return e.doctorSetup(cfg, o)
		}
		var checkers []harness.FormatChecker
		if name == claudeai.HarnessName {
			// The exports are no configured source: check those imported.
			fc, err := e.importedClaudeAI(cmd.Context(), cfg.DB)
			if err != nil {
				return err
			}
			checkers = append(checkers, fc)
		}
		for _, a := range ops.Adapters(cfg) {
			if name != "" && a.Name() != name {
				continue
			}
			if fc, ok := a.(harness.FormatChecker); ok {
				checkers = append(checkers, fc)
			}
		}
		if len(checkers) == 0 {
			return usagef("doctor: no enabled harness %q with a format check (supported: claude, crush, opencode, vibe, cowork, claude-ai)", name)
		}
		reports := make([]harness.FormatReport, 0, len(checkers))
		problems := cfg.Problems()
		clean := len(problems) == 0
		if len(problems) > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintln(w, "config problems (hooks and ingest are not affected, tui and stats --workday fail):")
			for _, p := range problems {
				_, _ = fmt.Fprintf(w, "  %s\n", p)
			}
			_, _ = fmt.Fprintln(w)
		}
		hints := []setupHint{}
		if days > 0 {
			var err error
			hints, err = setupHints(cmd.Context(), cfg, e.app.Now(), days)
			if err != nil {
				return err
			}
			if len(hints) > 0 {
				w := o.w
				if o.format.IsJSON() {
					w = o.errw
				}
				writeSetupHints(w, hints, days)
			}
		}
		temp, err := tempHint(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		if temp.sessions > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			writeTempHint(w, temp)
		}
		splits, err := splitRemotes(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		if len(splits) > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			writeSplitRemotes(w, splits)
		}
		yielded := keyHints(cfg)
		if len(yielded) > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintln(w, "keys (hint, no finding):")
			for _, h := range yielded {
				_, _ = fmt.Fprintf(w, "  %s\n", h)
			}
			_, _ = fmt.Fprintln(w)
		}
		accountHints := cfg.AccountWarnings()
		if len(accountHints) > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintln(w, "account registry (hint, no finding):")
			for _, h := range accountHints {
				_, _ = fmt.Fprintf(w, "  %s\n", strings.TrimPrefix(h, "account registry: "))
			}
			_, _ = fmt.Fprintln(w)
		}
		syncHint := backupSyncHint(cfg.Backup.Dir, e.app.FileProvider)
		if syncHint != nil {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			writeBackupSyncHint(w, syncHint)
		}
		// Like the other hints: an archive that cannot be read has none.
		linked, _ := ops.LinkedSources(cmd.Context(), cfg)
		if linked > 0 {
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintf(w, "%s\n\n", ops.FormatLinkedHint(linked))
		}
		if note := schemaNote(cfg); note != "" {
			clean = false
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintf(w, "%s\n\n", note)
		}
		sync := syncFindings(cmd.Context(), cfg, e.app.Now())
		if len(sync) > 0 {
			clean = false
			w := o.w
			if o.format.IsJSON() {
				w = o.errw
			}
			_, _ = fmt.Fprintln(w, "live sync:")
			for _, f := range sync {
				_, _ = fmt.Fprintf(w, "  %s\n", f)
			}
			_, _ = fmt.Fprintln(w)
		}
		for _, fc := range checkers {
			r, err := fc.CheckFormat(cmd.Context())
			if err != nil {
				return err
			}
			reports = append(reports, r)
			clean = clean && r.Clean()
		}
		if o.format.IsJSON() {
			out := make([]DoctorReportJSON, len(reports))
			for i, r := range reports {
				out[i] = DoctorReportJSON{FormatReport: r, Hints: doctorHintsJSON(hints), BackupHint: syncHint, AccountHints: nonNil(accountHints), SyncFindings: nonNil(sync), LinkedSources: linked, TempDirs: CountJSON{Paths: temp.paths, Sessions: temp.sessions}, SplitRemotes: doctorSplitsJSON(splits), KeyHints: yielded}
			}
			if err := writeList(o, out); err != nil {
				return err
			}
		} else {
			for _, r := range reports {
				ops.FormatReport(o.w, r)
			}
		}
		if !clean {
			return doctorFindings
		}
		return nil
	})
	c.Flags().BoolVar(&setup, "setup", false, "run the setup checks of the TUI (hooks, MCP entry, binary, directories) instead of the format check")
	c.Flags().StringVar(&name, "harness", "claude", "harness to check: claude, crush, opencode, vibe, cowork or claude-ai (the imported exports)")
	c.Flags().IntVar(&days, "days", 30, "hint at projects with activity in the last N days that have no [[project]] or no category (0 = off)")
	of.register(c)
	return c
}

// schemaNote returns a loud note when the archive exists and needs a
// migration (or was written by a newer binary), else "". doctor does not
// open the archive otherwise; the note is read-only.
// syncFindings are the findings of the live sync of the archive at now
// (ops.SyncInfo.Findings); none without an archive or the live sync.
func syncFindings(ctx context.Context, cfg *config.Config, now time.Time) []string {
	if _, err := os.Stat(cfg.DB); err != nil {
		return nil
	}
	st, err := store.OpenReadOnly(cfg.DB)
	if err != nil {
		return nil
	}
	defer func() { _ = st.Close() }()
	si, err := ops.ReadSyncInfo(ctx, st)
	if err != nil {
		return nil
	}
	return si.Findings(now)
}

func schemaNote(cfg *config.Config) string {
	if _, err := os.Stat(cfg.DB); err != nil {
		return ""
	}
	st, err := store.OpenReadOnly(cfg.DB)
	if err != nil {
		if errors.Is(err, store.ErrSchemaTooNew) {
			return "SCHEMA: " + err.Error()
		}
		return ""
	}
	defer func() { _ = st.Close() }()
	if !st.MigrationPending() {
		return ""
	}
	return fmt.Sprintf("MIGRATION PENDING: the archive has schema v%d, this binary v%d; hooks write nothing until you %s",
		st.Version(), store.LatestSchemaVersion(), migrateHint)
}

// setupHint is a project with recent activity that the config does not
// fully cover.
type setupHint struct {
	name, key             string
	noProject, noCategory bool
	last                  time.Time
}

// DoctorReportJSON is one element of doctor --json: the findings of a
// harness (FormatReport, unchanged) and, apart from them, the hints about
// projects the config does not fully cover. The hints are no findings: they
// never change the exit code. They are the same in every element.
type DoctorReportJSON struct {
	harness.FormatReport
	Hints []DoctorHintJSON `json:"hints"`
	// BackupHint is set when the backup directory lies in an iCloud / file
	// provider domain, null otherwise. Like Hints it is no finding.
	BackupHint *DoctorBackupHintJSON `json:"backup_hint"`
	// AccountHints are the entries of the login registry that were skipped
	// or collide without the pick rule deciding (see account_registry); []
	// without any. No finding either.
	AccountHints []string `json:"account_hints"`
	// SyncFindings are the problems of the live sync (failing or stale
	// pushes, conflicts and clocks of the hosts of a central archive);
	// they are findings (since v1.15.0).
	SyncFindings []string `json:"sync_findings"`
	// LinkedSources counts the sources recorded under a linked path that
	// maintenance --merge-linked-sources would merge (since v1.18.0). No
	// finding either.
	LinkedSources int `json:"linked_sources"`
	// TempDirs counts the paths below temp_dirs that are no project, and
	// their sessions.
	TempDirs CountJSON `json:"temporary"`
	// SplitRemotes are the remote URLs counted as several projects ([]
	// without any). No finding either.
	SplitRemotes []DoctorSplitJSON `json:"split_remotes"`
	// KeyHints name the default keys that a key of the user's [keys] table
	// took from a newer action ([] without any). No finding either.
	KeyHints []string `json:"key_hints"`
}

// keyHints are the lines of the keys hint.
func keyHints(cfg *config.Config) []string {
	out := []string{}
	for _, y := range keys.Yielded(cfg.KeyOverrides()) {
		out = append(out, fmt.Sprintf("keys.%s has no key %s: it is your keys.%s; set keys.%s, or click it in the TUI", y.Action, y.Key, y.TakenBy, y.Action))
	}
	return out
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// DoctorHintJSON is a project with recent own messages that the config does
// not fully cover.
type DoctorHintJSON struct {
	Project string `json:"project"`
	Key     string `json:"key"`
	// Missing names what is missing: "project" (no [[project]] matches),
	// "category" (no [[worktime.category]] covers it), or both.
	Missing []string `json:"missing"`
	// LastActive is the time of the latest own message of the project (UTC).
	LastActive string `json:"last_active"`
}

func doctorHintsJSON(hints []setupHint) []DoctorHintJSON {
	out := make([]DoctorHintJSON, len(hints))
	for i, h := range hints {
		out[i] = DoctorHintJSON{Project: h.name, Key: h.key, Missing: []string{}, LastActive: h.last.UTC().Format(time.RFC3339)}
		if h.noProject {
			out[i].Missing = append(out[i].Missing, "project")
		}
		if h.noCategory {
			out[i].Missing = append(out[i].Missing, "category")
		}
	}
	return out
}

// setupHints lists the projects with own messages in the last days days
// that no [[project]] matches (only if [[project]] entries exist) or that
// no [[worktime.category]] covers (only if categories exist), by name. The
// categories are those of stats --worktime: the report of the same events
// names the projects without one. Nothing is returned when the archive is
// missing, unreadable or needs a migration: doctor does not depend on it.
func setupHints(ctx context.Context, cfg *config.Config, now time.Time, days int) ([]setupHint, error) {
	if _, err := os.Stat(cfg.DB); err != nil {
		return nil, nil
	}
	settings, err := cfg.WorktimeSettings()
	if err != nil {
		return nil, nil // reported as a config problem already
	}
	res, err := cfg.ProjectResolver()
	if err != nil {
		return nil, nil
	}
	checkProjects, checkCategories := !res.Empty(), len(settings.Rules) > 0
	if !checkProjects && !checkCategories {
		return nil, nil
	}
	st, err := store.OpenReadOnly(cfg.DB, store.WithLocation(cfg.Location()))
	if err != nil {
		return nil, nil
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		return nil, nil
	}
	events, err := st.HumanEvents(ctx, store.HumanEventsFilter{Since: now.AddDate(0, 0, -days)})
	if err != nil {
		return nil, err
	}
	in := make([]worktime.Event, len(events))
	keys, dirs := []string{}, []string{}
	seen := map[string]bool{}
	noProject := map[string]bool{}
	last := map[string]time.Time{}
	for i, ev := range events {
		in[i] = worktime.Event{Time: ev.Time, Session: ev.SessionID, Project: ev.Project, Dir: ev.Dir, Remote: ev.RemoteURL}
		if seen[ev.Project] {
			if t := last[res.Key(ev.Project, ev.Dir, ev.RemoteURL)]; ev.Time.After(t) {
				last[res.Key(ev.Project, ev.Dir, ev.RemoteURL)] = ev.Time
			}
			continue
		}
		seen[ev.Project] = true
		resolved := res.Key(ev.Project, ev.Dir, ev.RemoteURL)
		if resolved == "" {
			continue // no project: nothing to set up
		}
		if _, ok := res.Definition(resolved); !ok {
			noProject[resolved] = true
		}
		keys = append(keys, resolved)
		last[resolved] = ev.Time
		if ev.Dir && resolved == ev.Project {
			dirs = append(dirs, resolved)
		}
	}
	names := res.Names(keys, dirs, cfg.Home)
	hints := map[string]*setupHint{}
	get := func(key string) *setupHint {
		h := hints[key]
		if h == nil {
			h = &setupHint{name: names[key], key: key, last: last[key]}
			hints[key] = h
		}
		return h
	}
	if checkProjects {
		for key := range noProject {
			get(key).noProject = true
		}
	}
	if checkCategories {
		rep := worktime.Compute(in, settings, worktime.Options{Location: cfg.Location(), DayStart: cfg.DayStartOffset(), Home: cfg.Home, Projects: res})
		for _, u := range rep.Uncategorized {
			if u.Key == "" {
				continue
			}
			get(u.Key).noCategory = true
		}
	}
	out := make([]setupHint, 0, len(hints))
	for _, h := range hints {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// writeSetupHints prints the hints, one line per project.
func writeSetupHints(w io.Writer, hints []setupHint, days int) {
	_, _ = fmt.Fprintf(w, "hint: %s with activity in the last %d days not fully set up in the config:\n", plural(len(hints), "project"), days)
	for _, h := range hints {
		var what []string
		if h.noProject {
			what = append(what, "no [[project]]")
		}
		if h.noCategory {
			what = append(what, "no category")
		}
		_, _ = fmt.Fprintf(w, "  %s: %s\n", h.name, strings.Join(what, ", "))
	}
	_, _ = fmt.Fprintln(w)
}
