package cli

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/account"
	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// ---- status ----

// StatusJSON is the JSON output of status. Every key is always present;
// LastBackup and LastBackupAt are null without a backup; LastBackupState
// says why (ok, none, unknown).
//
// Errors come from the log file. RecentErrors lists the ERROR lines of the
// window ErrorsWindow (default "24h"; ErrorsSince is its start), oldest
// first, capped by --errors; RecentErrorsTotal is the count in the window,
// OlderErrors the count before it. With --all-errors the window is null and
// OlderErrors 0. Lines that only report a missing transcript never count.
type StatusJSON struct {
	DB string `json:"db"`
	// Host is the configured host (config key host); ArchiveHost the host
	// the archive recorded at its last write (null: none yet), ArchiveID
	// the archive's own ID (null before schema v11). See store.Archive.
	Host        string     `json:"host"`
	ArchiveHost NullString `json:"archive_host"`
	ArchiveID   NullString `json:"archive_id"`
	// PoolDir is [backup] pool_dir (null: no pool), PoolCopy and
	// PoolCopyAt this host's newest copy there (null: none yet).
	PoolDir             NullString `json:"pool_dir"`
	PoolCopy            NullString `json:"pool_copy"`
	PoolCopyAt          NullString `json:"pool_copy_at"`
	DBSizeBytes         int64      `json:"db_size_bytes"`
	PageSize            int        `json:"page_size"`
	SchemaVersion       int        `json:"schema_version"`
	BinarySchemaVersion int        `json:"binary_schema_version"`
	MigrationPending    bool       `json:"migration_pending"`
	Sessions            int        `json:"sessions"`
	Events              int        `json:"events"`
	Sources             int        `json:"sources"`
	// RawRows is the number of events with a stored raw line, RawBytes
	// their compressed size, RawTruncated the number of events whose raw
	// line was dropped for its size, RawRatio the uncompressed over the
	// compressed size estimated from a sample of rows (0 if unknown).
	RawRows      int64   `json:"raw_rows"`
	RawBytes     int64   `json:"raw_bytes"`
	RawTruncated int64   `json:"raw_truncated"`
	RawRatio     float64 `json:"raw_ratio"`
	// Blobs is the number of stored attachments, BlobBytes their size as
	// delivered, BlobStoredBytes their size in the archive.
	Blobs           int64 `json:"blobs"`
	BlobBytes       int64 `json:"blob_bytes"`
	BlobStoredBytes int64 `json:"blob_stored_bytes"`
	// BlobKinds splits the blobs: "attachments" (images and documents of
	// events), "json" (system prompts and tool definitions of meta
	// records), "files" (other data of meta records: backup copies of
	// edited files).
	BlobKinds map[string]BlobKindJSON `json:"blob_kinds"`
	// MetaRows is the number of stored meta records (table session_meta),
	// MetaBytes their compressed size.
	MetaRows  int64 `json:"meta_rows"`
	MetaBytes int64 `json:"meta_bytes"`
	// MemoryProjects counts the projects with archived memory,
	// MemoryFiles their existing files, MemoryDeleted the deleted ones,
	// MemoryVersions all versions; MemoryBytes is the size of the distinct
	// contents, MemoryStoredBytes their compressed size (part of the blobs).
	MemoryProjects    int64             `json:"memory_projects"`
	MemoryFiles       int64             `json:"memory_files"`
	MemoryDeleted     int64             `json:"memory_deleted"`
	MemoryVersions    int64             `json:"memory_versions"`
	MemoryBytes       int64             `json:"memory_bytes"`
	MemoryStoredBytes int64             `json:"memory_stored_bytes"`
	LastIngest        map[string]string `json:"last_ingest"`
	BackupDir         string            `json:"backup_dir"`
	LastBackup        NullString        `json:"last_backup"`
	LastBackupAt      NullString        `json:"last_backup_at"`
	// LastBackupState is "ok" (a backup was found), "none" (the directory
	// was read and holds none) or "unknown" (it cannot be read: the reason
	// and the hint say why and what to do; last_backup and last_backup_at
	// then come from the status file next to the database, or are null).
	LastBackupState   string        `json:"last_backup_state"`
	LastBackupReason  NullString    `json:"last_backup_reason"`
	LastBackupHint    NullString    `json:"last_backup_hint"`
	Log               string        `json:"log"`
	ErrorsWindow      NullString    `json:"errors_window"`
	ErrorsSince       NullString    `json:"errors_since"`
	RecentErrors      []StatusError `json:"recent_errors"`
	RecentErrorsTotal int           `json:"recent_errors_total"`
	OlderErrors       int           `json:"older_errors"`
	// Pushes are the targets this host pushes to (live sync), PoolHosts
	// the hosts that deliver to this archive as a central archive, and
	// SyncFindings the problems doctor reports about both; empty arrays
	// without the live sync (since v1.15.0).
	Pushes       []StatusPushJSON `json:"pushes"`
	PoolHosts    []store.PoolHost `json:"pool_hosts"`
	SyncFindings []string         `json:"sync_findings"`
}

// StatusPushJSON is one push target of status --json.
type StatusPushJSON struct {
	Target      string          `json:"target"`
	LastPush    NullString      `json:"last_push"`
	LastAttempt NullString      `json:"last_attempt"`
	Failures    int             `json:"failures"`
	LastError   NullString      `json:"last_error"`
	Acked       store.SyncState `json:"acked"`
	Backlog     store.Backlog   `json:"backlog"`
}

// pageSizeCell renders the page size with a hint when a rebuild with the
// recommended size would make the archive smaller.
func pageSizeCell(n int) string {
	if n >= RecommendedPageSize {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%d  (total-recall maintenance rebuilds with %d and saves space)", n, RecommendedPageSize)
}

// schemaCell renders the schema versions with a loud hint while a
// migration is pending.
func schemaCell(db, binary int) string {
	s := fmt.Sprintf("v%d (binary supports v%d)", db, binary)
	if db < binary {
		s += "  MIGRATION PENDING: " + migrateHint
	}
	return s
}

// StatusError is one error line in StatusJSON.RecentErrors. At is null
// when the line has no timestamp.
type StatusError struct {
	At      NullString `json:"at"`
	Message string     `json:"message"`
}

// metaCell renders the meta records line of status: rows and compressed
// size; "unknown" while the archive still waits for its migration.
func metaCell(ms store.MetaStats, pending bool) string {
	if pending {
		return "unknown until the migration ran"
	}
	if ms.Rows == 0 {
		return "none"
	}
	return fmt.Sprintf("%.1f MiB in %d records", float64(ms.Bytes)/(1<<20), ms.Rows)
}

// memoryCell renders the memory line of status: files, projects,
// versions and size; "unknown" while the archive still waits for its
// migration.
func memoryCell(ms store.MemoryStats, pending bool) string {
	if pending {
		return "unknown until the migration ran"
	}
	if ms.Projects == 0 {
		return "none"
	}
	return fmt.Sprintf("%d files in %d projects (%d deleted), %d versions, %s (%s stored)",
		ms.Files, ms.Projects, ms.Deleted, ms.Versions, sizeLabel(ms.Bytes), sizeLabel(ms.StoredBytes))
}

// rawCell renders the raw line of status: compressed size, rows and ratio;
// "unknown" while the archive still waits for its migration.
func rawCell(rs store.RawStats, pending bool) string {
	if pending {
		return "unknown until the migration ran"
	}
	if rs.Rows == 0 {
		cell := "none"
		if rs.Truncated > 0 {
			cell += fmt.Sprintf(" (%d events without raw: line too long)", rs.Truncated)
		}
		return cell
	}
	cell := fmt.Sprintf("%.1f MiB in %d events", float64(rs.Bytes)/(1<<20), rs.Rows)
	if rs.Ratio > 0 {
		cell += fmt.Sprintf(", compressed %.1fx (estimated from %d rows)", rs.Ratio, rs.SampleRows)
	}
	if rs.Truncated > 0 {
		cell += fmt.Sprintf("; %d events without raw: line too long", rs.Truncated)
	}
	return cell
}

// BlobKindJSON is one kind of blob in status --json.
type BlobKindJSON struct {
	Count       int64 `json:"count"`
	Bytes       int64 `json:"bytes"`
	StoredBytes int64 `json:"stored_bytes"`
}

func blobKinds(bs store.BlobStats) map[string]BlobKindJSON {
	k := func(b store.BlobKind) BlobKindJSON { return BlobKindJSON{b.Count, b.Bytes, b.StoredBytes} }
	return map[string]BlobKindJSON{"attachments": k(bs.Attachments), "json": k(bs.JSON), "files": k(bs.Files)}
}

// blobCell renders the blobs line of status: count and size of the
// blobs, split by kind when there is more than the attachments of
// events; "unknown" while the archive still waits for its migration.
func blobCell(bs store.BlobStats, pending bool) string {
	if pending {
		return "unknown until the migration ran"
	}
	if bs.Count == 0 {
		return "none"
	}
	if bs.JSON.Count == 0 && bs.Files.Count == 0 {
		return fmt.Sprintf("%d attachments, %s (%s stored)", bs.Count, sizeLabel(bs.Bytes), sizeLabel(bs.StoredBytes))
	}
	var parts []string
	for _, k := range []struct {
		name string
		b    store.BlobKind
	}{{"attachments", bs.Attachments}, {"JSON values", bs.JSON}, {"files", bs.Files}} {
		if k.b.Count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s %s", k.b.Count, k.name, sizeLabel(k.b.StoredBytes)))
		}
	}
	return fmt.Sprintf("%d blobs, %s (%s stored): %s", bs.Count, sizeLabel(bs.Bytes), sizeLabel(bs.StoredBytes), strings.Join(parts, ", "))
}

// statusErrorWindow is the age up to which status lists log errors. A
// fixed window is predictable and independent of whether hooks ran since;
// "since the last ingest" would hide an error minutes before a successful
// run and would differ per harness.
const statusErrorWindow = 24 * time.Hour

// statusErrorWindowLabel names statusErrorWindow in the output.
const statusErrorWindowLabel = "24h"

func (e *env) statusCmd() *cobra.Command {
	var of outputFlags
	var nErrors int
	var allErrors bool
	c := &cobra.Command{
		Use:   "status",
		Short: "Show archive location, size, counts, last ingest, last backup and recent errors",
		Long: `Show the state of the archive. Errors are the ERROR lines of the log from
the last 24h; older ones appear only as a count. --all-errors lists every
error of the log regardless of age (without a cap unless --errors is set).
Lines about transcripts that did not exist yet never count as errors.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		ctx := cmd.Context()
		s, err := st.Status(ctx)
		if err != nil {
			return err
		}
		v, err := st.SchemaVersion(ctx)
		if err != nil {
			return err
		}
		ps, err := st.PageStats(ctx)
		if err != nil {
			return err
		}
		arch, err := st.Archive(ctx)
		if err != nil {
			return err
		}
		pc, err := ops.ReadPoolCopy(cfg)
		if err != nil {
			return err
		}
		// The raw statistics need the columns of v5; on an older archive
		// the line says so instead of failing the whole status.
		var rs store.RawStats
		var ms store.MetaStats
		var bs store.BlobStats
		var mem store.MemoryStats
		if !st.MigrationPending() {
			if mem, err = st.MemoryStats(ctx); err != nil {
				return err
			}
			if rs, err = st.RawStats(ctx); err != nil {
				return err
			}
			if ms, err = st.MetaStats(ctx); err != nil {
				return err
			}
			if bs, err = st.BlobStats(ctx); err != nil {
				return err
			}
		}
		si, err := ops.ReadSyncInfo(ctx, st)
		if err != nil {
			return err
		}
		now, loc := e.app.Now(), cfg.Location()
		out := StatusJSON{DB: cfg.DB, Host: cfg.Host, ArchiveHost: NullString(arch.Host), ArchiveID: NullString(arch.ID),
			PoolDir: NullString(cfg.Backup.PoolDir), PoolCopy: NullString(pc.Path), PoolCopyAt: NullString(isoTime(pc.At)), PageSize: ps.PageSize, SchemaVersion: v, BinarySchemaVersion: store.LatestSchemaVersion(), MigrationPending: st.MigrationPending(),
			Sessions: s.Sessions, Events: s.Events, Sources: s.Sources, LastIngest: map[string]string{},
			RawRows: rs.Rows, RawBytes: rs.Bytes, RawTruncated: rs.Truncated, RawRatio: rs.Ratio,
			Blobs: bs.Count, BlobBytes: bs.Bytes, BlobStoredBytes: bs.StoredBytes, BlobKinds: blobKinds(bs), MetaRows: ms.Rows, MetaBytes: ms.Bytes,
			MemoryProjects: mem.Projects, MemoryFiles: mem.Files, MemoryDeleted: mem.Deleted, MemoryVersions: mem.Versions,
			MemoryBytes: mem.Bytes, MemoryStoredBytes: mem.StoredBytes,
			BackupDir: cfg.Backup.Dir, Log: cfg.LogPath(), RecentErrors: []StatusError{}}
		for _, suffix := range []string{"", "-wal"} {
			if fi, err := os.Stat(cfg.DB + suffix); err == nil {
				out.DBSizeBytes += fi.Size()
			}
		}
		for h, t := range s.LastIngest {
			out.LastIngest[h] = isoTime(t)
		}
		bk := store.ReadBackupStatus(store.BackupProbe{DB: cfg.DB, Dir: cfg.Backup.Dir, Loc: cfg.Location(), Now: now, Home: cfg.Home})
		bp, bt := bk.Path, bk.At
		out.LastBackup, out.LastBackupAt, out.LastBackupState = NullString(bp), NullString(isoTime(bt)), string(bk.State)
		if bk.State == store.BackupUnknown {
			out.LastBackupReason, out.LastBackupHint = NullString(bk.Reason), NullString(bk.Hint)
		}

		var since time.Time
		cap := nErrors
		if allErrors {
			if !cmd.Flags().Changed("errors") {
				cap = 0
			}
		} else {
			since = now.Add(-statusErrorWindow)
			out.ErrorsWindow = statusErrorWindowLabel
			out.ErrorsSince = NullString(isoTime(since))
		}
		// The log names files of every project: a locked server shows none.
		var all []logfile.Error
		if e.lock == nil {
			if all, err = logfile.ReadErrors(cfg.LogPath()); err != nil {
				return err
			}
		}
		recent, older := logfile.SplitErrors(all, since)
		out.RecentErrorsTotal, out.OlderErrors = len(recent), older
		if cap > 0 && len(recent) > cap {
			recent = recent[len(recent)-cap:]
		}
		for _, le := range recent {
			out.RecentErrors = append(out.RecentErrors, StatusError{At: NullString(isoTime(le.At)), Message: le.Message})
		}
		out.Pushes, out.PoolHosts, out.SyncFindings = []StatusPushJSON{}, nonNilHosts(si.Hosts), nonNil(si.Findings(now))
		for _, p := range si.Pushes {
			out.Pushes = append(out.Pushes, StatusPushJSON{Target: p.Target, LastPush: NullString(isoTime(p.LastPush)), LastAttempt: NullString(isoTime(p.LastAttempt)),
				Failures: p.Failures, LastError: NullString(p.LastError), Acked: p.Sync, Backlog: p.Backlog})
		}
		if o.format.IsJSON() {
			return o.object(out)
		}
		w := o.w
		rows := [][]string{
			{"database", cfg.DB},
			{"host", hostCell(cfg.Host, arch)},
			{"size", fmt.Sprintf("%.1f MiB", float64(out.DBSizeBytes)/(1<<20))},
			{"page size", pageSizeCell(ps.PageSize)},
			{"schema", schemaCell(v, out.BinarySchemaVersion)},
			{"sessions", strconv.Itoa(s.Sessions)},
			{"events", strconv.Itoa(s.Events)},
			{"sources", strconv.Itoa(s.Sources)},
			{"raw", rawCell(rs, st.MigrationPending())},
			{"blobs", blobCell(bs, st.MigrationPending())},
			{"meta records", metaCell(ms, st.MigrationPending())},
			{"memory", memoryCell(mem, st.MigrationPending())},
		}
		harnesses := make([]string, 0, len(s.LastIngest))
		for h := range s.LastIngest {
			harnesses = append(harnesses, h)
		}
		sort.Strings(harnesses)
		for _, h := range harnesses {
			t := s.LastIngest[h]
			rows = append(rows, []string{"last ingest (" + h + ")", localTime(t, loc) + "  (" + age(now, t) + ")"})
		}
		switch {
		case bk.State == store.BackupUnknown && bp == "":
			rows = append(rows, []string{"last backup", "unknown in " + cfg.Backup.Dir + "  (" + bk.Reason + ")"})
		case bk.State == store.BackupUnknown:
			rows = append(rows, []string{"last backup", bp + "  (" + age(now, bt) + ", from the status file; unknown in " + cfg.Backup.Dir + ": " + bk.Reason + ")"})
		case bp == "":
			rows = append(rows, []string{"last backup", "none in " + cfg.Backup.Dir})
		default:
			rows = append(rows, []string{"last backup", bp + "  (" + age(now, bt) + ")"})
		}
		if bk.State == store.BackupUnknown {
			rows = append(rows, []string{"", "hint: " + bk.Hint})
		}
		if pc.Configured {
			v, _ := ops.PoolCell(cfg, pc, func(t time.Time) string { return "(" + age(now, t) + ")" })
			rows = append(rows, []string{"pool", v})
		}
		rows = append(rows, syncRows(si, now, loc)...)
		rows = append(rows, []string{"log", cfg.LogPath()})
		if err := o.table(nil, rows); err != nil {
			return err
		}
		head := "errors (all)"
		if !allErrors {
			head = fmt.Sprintf("recent errors (last %s, since %s)", out.ErrorsWindow, localTime(since, loc))
		}
		count := "none"
		if out.RecentErrorsTotal > 0 {
			count = strconv.Itoa(out.RecentErrorsTotal)
			if len(recent) < out.RecentErrorsTotal {
				count += fmt.Sprintf(", newest %d shown", len(recent))
			}
		}
		_, _ = fmt.Fprintf(w, "\n%s: %s\n", head, count)
		for _, le := range recent {
			stamp := "(no timestamp)"
			if !le.At.IsZero() {
				stamp = localTime(le.At, loc) + "  (" + age(now, le.At) + ")"
			}
			_, _ = fmt.Fprintf(w, "  %s  %s\n", stamp, le.Message)
		}
		if older > 0 {
			_, _ = fmt.Fprintf(w, "older errors: %d (not shown; status --all-errors lists them, log: %s)\n", older, cfg.LogPath())
		}
		return nil
	})
	of.register(c)
	c.Flags().IntVar(&nErrors, "errors", 5, "number of error lines to list (newest; 0 = all)")
	c.Flags().BoolVar(&allErrors, "all-errors", false, "list errors of any age, not only the last 24h")
	return c
}

// ---- sessions ----

// filterFlags are the session filters shared by sessions and search.
type filterFlags struct {
	since, until, repo, harness, name, account, accountGroup, host, tenant string
	limit                                                                  int
}

func (f *filterFlags) register(c *cobra.Command, defaultLimit int) {
	fl := c.Flags()
	fl.StringVar(&f.since, "since", "", "from this time (YYYY-MM-DD or YYYY-MM-DDTHH:MM, local time)")
	fl.StringVar(&f.until, "until", "", "until this time; a date includes the whole day")
	fl.StringVar(&f.repo, "repo", "", "repo substring (remote URL, git root or cwd)")
	fl.StringVar(&f.harness, "harness", "", "harness name, e.g. claude")
	fl.StringVar(&f.host, "host", "", "host of a pool (central archive): its sessions only; sessions ingested here belong to the archive's own host")
	fl.StringVar(&f.name, "name", "", "session name substring")
	fl.StringVar(&f.account, "account", "", "login: a name from [accounts], [[account]] or the registry, \"account/organization\", an account ID or a prefix of it")
	fl.StringVar(&f.accountGroup, "account-group", "", "logins of this group ([[account]] group or the registry)")
	fl.StringVar(&f.tenant, "tenant", "", "sessions of this tenant ([[tenant]], tenant of [[account]] or set by hand)")
	fl.IntVar(&f.limit, "limit", defaultLimit, "maximum number of results (0 = no limit)")
}

// filter builds the store filter; applyOwners adds the account filters once
// the archive is open.
func (f *filterFlags) filter(cfg *config.Config) (store.SessionFilter, error) {
	loc := cfg.Location()
	since, err := parseTimeArg("since", f.since, loc, false)
	if err != nil {
		return store.SessionFilter{}, err
	}
	until, err := parseTimeArg("until", f.until, loc, true)
	if err != nil {
		return store.SessionFilter{}, err
	}
	return store.SessionFilter{Since: since, Until: until, Repo: f.repo, Harness: f.harness, Name: f.name,
		Host: f.host, Tenant: f.tenant, Limit: f.limit}, nil
}

// SessionJSON is a session in JSON output. Every key is always present;
// a NullString without a value is null.
type SessionJSON struct {
	ID       string `json:"id"`
	Harness  string `json:"harness"`
	NativeID string `json:"native_id"`
	// Host is the host of the session in a pool: the one it came from in
	// a central archive, else the archive's own host; null without one
	// (since v1.15.0).
	Host            NullString `json:"host"`
	ParentID        NullString `json:"parent_id"`
	DisplayName     NullString `json:"display_name"`
	Name            NullString `json:"name"`
	AITitle         NullString `json:"ai_title"`
	AgentName       NullString `json:"agent_name"`
	Cwd             NullString `json:"cwd"`
	GitRoot         NullString `json:"git_root"`
	GitRemoteURL    NullString `json:"git_remote_url"`
	Repo            NullString `json:"repo"`
	GitBranch       NullString `json:"git_branch"`
	Model           NullString `json:"model"`
	HarnessVersion  NullString `json:"harness_version"`
	StartedAt       NullString `json:"started_at"`
	EndedAt         NullString `json:"ended_at"`
	DurationSeconds int64      `json:"duration_seconds"`
	HumanEvents     int        `json:"human_events"`
	AgentEvents     int        `json:"agent_events"`
	Events          int        `json:"events"`
	// AttachmentCount is the number of attachments of the session: those
	// of the kind and actor of --has-attachment/--actor, else all of
	// them (since v1.7.0).
	AttachmentCount int `json:"attachment_count"`
	// ContinuedIn is the session this one was continued in, ContinuedFrom
	// the session that was continued in this one (both full IDs; the
	// target of ContinuedIn may not be archived).
	ContinuedIn   NullString `json:"continued_in"`
	ContinuedFrom NullString `json:"continued_from"`
	// AccountID and OrganizationID are the IDs the harness reported (null
	// for a subagent session, which has no session-owner record).
	// Account is the name the config or the registry gives the login of
	// the session (the pair, else the account, else the organization),
	// Organization the name of the organization alone and AccountGroup
	// the group of the login; all three are null without one. A subagent
	// session takes them from its parent session (since v1.8.0).
	AccountID      NullString `json:"account_id"`
	OrganizationID NullString `json:"organization_id"`
	Account        NullString `json:"account"`
	Organization   NullString `json:"organization"`
	AccountGroup   NullString `json:"account_group"`
	// Tenant is the tenant of the session, TenantSource where it comes
	// from (account, rule, manual); ReviewReason why a session without a
	// tenant is on the review list (ambiguous, no_match) and
	// ReviewCandidates the tenants of the matching rules (ambiguous;
	// [] otherwise). All null and [] while unassigned (since v1.17.0).
	Tenant           NullString `json:"tenant"`
	TenantSource     NullString `json:"tenant_source"`
	ReviewReason     NullString `json:"review_reason"`
	ReviewCandidates []string   `json:"review_candidates"`
}

// sessionJSON converts a session; accounts names and groups its login.
func sessionJSON(s store.SessionInfo, accounts *account.Resolver) SessionJSON {
	own := s.Owner()
	id := accounts.Resolve(own.Account, own.Organization)
	return SessionJSON{ID: s.ID, Harness: s.Harness, NativeID: s.NativeID, Host: NullString(s.Host), ParentID: NullString(s.ParentID),
		DisplayName: NullString(s.DisplayName()), Name: NullString(s.Name), AITitle: NullString(s.AITitle), AgentName: NullString(s.AgentName),
		Cwd: NullString(s.Cwd), GitRoot: NullString(s.GitRoot), GitRemoteURL: NullString(s.GitRemoteURL), Repo: NullString(s.Repo()),
		GitBranch: NullString(s.GitBranch), Model: NullString(s.Model), HarnessVersion: NullString(s.HarnessVersion),
		StartedAt: NullString(isoTime(s.StartedAt)), EndedAt: NullString(isoTime(s.EndedAt)),
		DurationSeconds: int64(s.EndedAt.Sub(s.StartedAt).Seconds()),
		HumanEvents:     s.HumanEvents, AgentEvents: s.AgentEvents, Events: s.Events, AttachmentCount: s.Attachments,
		ContinuedIn: NullString(s.ContinuedIn), ContinuedFrom: NullString(s.ContinuedFrom),
		AccountID: NullString(s.AccountID), OrganizationID: NullString(s.OrganizationID), Account: NullString(id.Name),
		Organization: NullString(id.OrganizationName), AccountGroup: NullString(id.Group),
		Tenant: NullString(s.Tenant), TenantSource: NullString(s.TenantSource), ReviewReason: NullString(s.TenantReview),
		ReviewCandidates: append([]string{}, s.TenantCandidates...)}
}

// tenantCell is the tenant of a session in a table: the name, the review
// list or nothing while unassigned.
func tenantCell(s store.SessionInfo) string {
	switch {
	case s.Tenant != "":
		return s.Tenant
	case s.TenantReview != "":
		return store.TenantReviewKey
	}
	return ""
}

// shortID is a reference accepted by show (unique prefix of the native ID).
func shortID(s model.Session) string { return shortNative(s.NativeID) }

// shortNative is model.ShortNativeID.
func shortNative(id string) string { return model.ShortNativeID(id) }

func (e *env) sessionsCmd() *cobra.Command {
	var f filterFlags
	var of outputFlags
	var subagents, allSessions bool
	var hasAttachment, actor, projectRef string
	c := &cobra.Command{
		Use:   "sessions",
		Short: "List sessions (newest first)",
		Long: `Lists sessions, newest first. --has-attachment[=image|document] keeps the
sessions with an image or a document (give the kind with "="; --actor
then says whose event carries it, e.g. human for what the user pasted)
and attachment_count in the JSON counts those attachments. --project
keeps one project (name as in stats --by project, else a part of name,
path or remote URL).`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		sf, err := f.filter(cfg)
		if err != nil {
			return err
		}
		sf.TopLevel = !subagents
		sf.HideEmpty = !allSessions
		if sf.Attachment, err = attachmentFilter(cmd, hasAttachment, actor); err != nil {
			return err
		}
		if err := checkAttachmentActor(actor, sf.Attachment != nil); err != nil {
			return err
		}
		accounts, err := e.accountResolver(cfg)
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		if err := applyOwners(cmd.Context(), st, accounts, f.account, f.accountGroup, &sf); err != nil {
			return err
		}
		noMatch := false
		if projectRef != "" {
			cat, err := loadProjectCatalog(cmd.Context(), st, cfg)
			if err != nil {
				return err
			}
			scope, err := cat.Scope(projectRef)
			if err != nil {
				return errKind(ErrKindNotFound, err)
			}
			sf.Projects, noMatch = scope.Keys, len(scope.Keys) == 0
		}
		var list []store.SessionInfo
		if !noMatch {
			if list, err = st.Sessions(cmd.Context(), sf); err != nil {
				return err
			}
		}
		if o.format.IsJSON() {
			out := make([]SessionJSON, 0, len(list))
			for _, s := range list {
				out = append(out, sessionJSON(s, accounts))
			}
			return writeList(o, out)
		}
		loc := cfg.Location()
		head := []string{"START", "DUR", "ID", "NAME", "REPO", "BRANCH", "HUMAN", "AGENT"}
		// The ACCOUNT column appears when a login of the list has a name.
		named := false
		for _, s := range list {
			own := s.Owner()
			named = named || accounts.Resolve(own.Account, own.Organization).Name != ""
		}
		if named {
			head = append(head, "ACCOUNT")
		}
		// The TENANT column appears when a session of the list is
		// assigned (a tenant or the review list).
		tenants := false
		for _, s := range list {
			tenants = tenants || tenantCell(s) != ""
		}
		if tenants {
			head = append(head, "TENANT")
		}
		if sf.Attachment != nil {
			head = append(head, "ATTACHMENTS")
		}
		rows := make([][]string, 0, len(list))
		for _, s := range list {
			row := []string{startCell(s.StartedAt, loc), duration(s.EndedAt.Sub(s.StartedAt)),
				shortID(s.Session), s.ListName(), shortRepo(s.Repo()), s.GitBranch,
				strconv.Itoa(s.HumanEvents), strconv.Itoa(s.AgentEvents)}
			if named {
				own := s.Owner()
				row = append(row, accounts.Resolve(own.Account, own.Organization).Name)
			}
			if tenants {
				row = append(row, tenantCell(s))
			}
			if sf.Attachment != nil {
				row = append(row, strconv.Itoa(s.Attachments))
			}
			rows = append(rows, row)
		}
		return o.table(head, rows)
	})
	f.register(c, 0)
	of.register(c)
	registerHasAttachment(c, &hasAttachment, "sessions")
	c.Flags().StringVar(&actor, "actor", "", "with --has-attachment: whose event carries the attachment: "+strings.Join(attachmentActors, ", "))
	c.Flags().StringVar(&projectRef, "project", "", "only this project: name as in stats --by project, else a part of name, path or remote URL")
	c.Flags().BoolVar(&subagents, "subagents", false, "include subagent sessions")
	c.Flags().BoolVar(&allSessions, "all-sessions", false, "include sessions without events and start time (e.g. only a title was seen)")
	return c
}

// ---- show ----

// EventJSON is an event in JSON output (without the raw line). Every key
// is always present; a NullString without a value is null, token counts
// without a value are 0, Attachments is [] without any.
type EventJSON struct {
	ID    string     `json:"id"`
	TS    string     `json:"ts"`
	Kind  string     `json:"kind"`
	Role  NullString `json:"role"`
	Actor string     `json:"actor"`
	// InputKind is how a human input reached the harness (typed, pasted,
	// bash, remote since v1.6.0); null for other actors and when unknown.
	InputKind NullString `json:"input_kind"`
	Text      NullString `json:"text"`
	ToolName  NullString `json:"tool_name"`
	Model     NullString `json:"model"`
	// TokensIn and TokensOut are null when unknown: the archive stores no
	// count as NULL (an event without usage, a harness without tokens per
	// event such as Crush).
	TokensIn    *int64           `json:"tokens_in"`
	TokensOut   *int64           `json:"tokens_out"`
	Attachments []AttachmentJSON `json:"attachments"`
}

// AttachmentJSON is one attachment of an event in the output of show:
// the hash `blob` takes, its type and size as delivered, and its position
// among the event's attachments.
type AttachmentJSON struct {
	// EventID is the event the attachment is linked to. Only in the hits
	// of search (since v1.7.0): the text of a message with images shows
	// the attachments of the image events of its line, and this says
	// whose they are. Missing in show, where it is the event itself.
	EventID   string `json:"event_id,omitempty"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"media_type"`
	Bytes     int64  `json:"bytes"`
	Position  int    `json:"position"`
}

func eventJSON(ev model.Event, atts []store.EventAttachment) EventJSON {
	out := EventJSON{ID: ev.ID, TS: isoTime(ev.TS), Kind: string(ev.Kind),
		Role: NullString(ev.Role), Actor: string(ev.Actor), InputKind: NullString(ev.InputKind), Text: NullString(ev.Text), ToolName: NullString(ev.ToolName),
		Model: NullString(ev.Model), TokensIn: knownTokens(ev.TokensIn), TokensOut: knownTokens(ev.TokensOut), Attachments: []AttachmentJSON{}}
	for _, a := range atts {
		out.Attachments = append(out.Attachments, AttachmentJSON{SHA256: a.SHA256, MediaType: a.MediaType, Bytes: a.Bytes, Position: a.Position})
	}
	return out
}

// knownTokens is n, or nil for 0: the store writes a missing count as NULL
// and reads it back as 0, so 0 means unknown.
func knownTokens(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

// ShowJSON is the JSON output of show: the session and its events. With
// jsonl only the events are written, one per line.
type ShowJSON struct {
	Session SessionJSON `json:"session"`
	// SessionUsage is what the harness itself keeps about the session's
	// model use when its events carry no tokens (Crush, Vibe); null otherwise.
	SessionUsage *SessionUsageJSON `json:"session_usage"`
	// ForkedFrom is the session this one was forked from (Vibe: /branch,
	// or a rewind into a new session); null otherwise (since v1.19.0).
	ForkedFrom NullString  `json:"forked_from"`
	Events     []EventJSON `json:"events"`
}

// SessionUsageJSON is a harness's own account of a session's model use.
// tokens_scope says what the token numbers are; those the harness does not
// keep are null. Crush (#446): cost is the sum over the session (cost_scope
// "session"), context_tokens (the input of the last step, cached tokens
// included) and last_output_tokens are the values of the last step
// (tokens_scope "last_step"), not sums. Vibe (#574): input_tokens (cached
// tokens included), cached_input_tokens and output_tokens are the sums over
// the session (tokens_scope "session"); it keeps no cost.
type SessionUsageJSON struct {
	Harness           string   `json:"harness"`
	Cost              *float64 `json:"cost"`
	CostScope         *string  `json:"cost_scope"`
	ContextTokens     *int64   `json:"context_tokens"`
	LastOutputTokens  *int64   `json:"last_output_tokens"`
	InputTokens       *int64   `json:"input_tokens"`
	CachedInputTokens *int64   `json:"cached_input_tokens"`
	OutputTokens      *int64   `json:"output_tokens"`
	TokensScope       string   `json:"tokens_scope"`
}

func sessionUsageJSON(u *ops.SessionUsage) *SessionUsageJSON {
	switch {
	case u == nil:
		return nil
	case u.Sums:
		return &SessionUsageJSON{Harness: u.Harness, InputTokens: &u.InputTokens, CachedInputTokens: &u.CachedInputTokens,
			OutputTokens: &u.OutputTokens, TokensScope: "session"}
	}
	scope := "session"
	return &SessionUsageJSON{Harness: u.Harness, Cost: &u.Cost, CostScope: &scope, ContextTokens: &u.ContextTokens,
		LastOutputTokens: &u.LastOutputTokens, TokensScope: "last_step"}
}

// sessionUsageRows are the header rows of show for a session usage.
func sessionUsageRows(u *ops.SessionUsage) [][]string {
	if u == nil {
		return nil
	}
	h := ops.HarnessLabel(u.Harness)
	if u.Sums {
		return [][]string{{"tokens", fmt.Sprintf("%d input (%d cached), %d output  (sum of the session, %s)", u.InputTokens, u.CachedInputTokens, u.OutputTokens, h)}}
	}
	return [][]string{
		{"cost", fmt.Sprintf("$%.2f  (sum of the session, %s)", u.Cost, h)},
		{"context", fmt.Sprintf("%d tokens  (last step, %s)", u.ContextTokens, h)},
		{"last output", fmt.Sprintf("%d tokens  (last step, %s)", u.LastOutputTokens, h)},
	}
}

// showHintEvents is the number of events above which an unbounded show
// prints a hint on stderr on how to bound the output.
const showHintEvents = 2000

// findSession resolves a session reference (full ID, native ID or unique
// prefix) with user-facing errors.
func findSession(ctx context.Context, st *store.Store, ref string) (store.SessionInfo, error) {
	s, err := st.FindSession(ctx, ref)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return s, errKind(ErrKindNotFound, fmt.Errorf("no session matches %q", ref))
	case errors.Is(err, store.ErrAmbiguous):
		return s, errKind(ErrKindAmbiguous, fmt.Errorf("%q matches more than one session; use a longer prefix", ref))
	}
	return s, err
}

func (e *env) showCmd() *cobra.Command {
	var of outputFlags
	var all bool
	var since, until, fromEvent string
	var limit, offset int
	c := &cobra.Command{
		Use:   "show SESSION",
		Short: "Show the conversation of one session (full ID, native ID or unique prefix)",
		Long: `Show the conversation of one session. Without bounds the whole session is
printed; --since/--until (local time, same formats as search), --limit with
--offset, or --from-event EVENT_ID (e.g. from a search hit) select a window.
Events are in session order; --offset and --limit apply after the time
window.`,
		Args: usageArgs(cobra.ExactArgs(1)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		loc := cfg.Location()
		f := store.EventFilter{All: all, FromEvent: fromEvent, Limit: limit, Offset: offset}
		if f.Since, err = parseTimeArg("since", since, loc, false); err != nil {
			return err
		}
		if f.Until, err = parseTimeArg("until", until, loc, true); err != nil {
			return err
		}
		if limit < 0 {
			return usagef("--limit must not be negative")
		}
		if offset < 0 {
			return usagef("--offset must not be negative")
		}
		accounts, err := e.accountResolver(cfg)
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		s, err := findSession(cmd.Context(), st, args[0])
		if err != nil {
			return err
		}
		evs, err := st.EventWindow(cmd.Context(), s.ID, f)
		if errors.Is(err, store.ErrNotFound) {
			return errKind(ErrKindNotFound, fmt.Errorf("no event %q in session %s", fromEvent, s.ID))
		}
		if err != nil {
			return err
		}
		bounded := since != "" || until != "" || limit > 0 || fromEvent != ""
		if !bounded && len(evs) > showHintEvents {
			_, _ = fmt.Fprintf(e.app.Stderr, "show: %d events; bound the output with --since/--until, --limit (and --offset) or --from-event EVENT_ID\n", len(evs))
		}
		// The attachments of the session: metadata only, one query; an
		// archive that waits for migration 6 has no blob tables yet.
		atts := map[string][]store.EventAttachment{}
		if !st.MigrationPending() {
			if atts, err = st.SessionAttachments(cmd.Context(), s.ID); err != nil {
				return err
			}
			for _, l := range atts {
				s.Attachments += len(l)
			}
		}
		usage, err := ops.LoadSessionUsage(cmd.Context(), st, s.ID)
		if err != nil {
			return err
		}
		forkedFrom, err := ops.LoadForkedFrom(cmd.Context(), st, s.ID)
		if err != nil {
			return err
		}
		if o.format.IsJSON() {
			out := ShowJSON{Session: sessionJSON(s, accounts), SessionUsage: sessionUsageJSON(usage), ForkedFrom: NullString(forkedFrom), Events: make([]EventJSON, 0, len(evs))}
			for _, ev := range evs {
				out.Events = append(out.Events, eventJSON(ev, atts[ev.ID]))
			}
			if o.format == FormatJSONL {
				return writeList(o, out.Events)
			}
			return o.object(out)
		}
		w := o.w
		name := s.DisplayName()
		if name == "" {
			name = "(untitled)"
		}
		_, _ = fmt.Fprintf(w, "%s\n%s\n", name, s.ID)
		hdr := [][]string{
			{"time", localTime(s.StartedAt, loc) + " – " + localTime(s.EndedAt, loc) + "  (" + duration(s.EndedAt.Sub(s.StartedAt)) + ")"},
			{"repo", s.Repo()},
			{"branch", s.GitBranch},
			{"cwd", s.Cwd},
		}
		if s.ParentID != "" {
			hdr = append(hdr, []string{"parent", s.ParentID})
		}
		if forkedFrom != "" {
			hdr = append(hdr, []string{"forked from", forkedFrom})
		}
		// A session another host delivered (central archive of a pool).
		if a, err := st.Archive(cmd.Context()); err == nil && s.Host != "" && s.Host != a.Host {
			hdr = append(hdr, []string{"host", s.Host})
		}
		if s.ContinuedFrom != "" {
			hdr = append(hdr, []string{"continued from", s.ContinuedFrom})
		}
		if s.ContinuedIn != "" {
			hdr = append(hdr, []string{"continued in", s.ContinuedIn})
		}
		own := s.Owner()
		ident := accounts.Resolve(own.Account, own.Organization)
		note := ""
		if own != (store.Owner{}) && s.AccountID == "" && s.OrganizationID == "" {
			note = " (from the parent session)"
		}
		if own.Account != "" {
			hdr = append(hdr, []string{"account", ownerLabel(own.Account, ident.Name) + note})
		}
		if own.Organization != "" {
			hdr = append(hdr, []string{"organization", ownerLabel(own.Organization, ident.OrganizationName)})
		}
		if ident.Group != "" {
			hdr = append(hdr, []string{"account group", ident.Group})
		}
		switch {
		case s.Tenant != "":
			hdr = append(hdr, []string{"tenant", s.Tenant + " (" + s.TenantSource + ")"})
		case s.TenantReview != "":
			v := "review: " + s.TenantReview
			if len(s.TenantCandidates) > 0 {
				v += " (" + strings.Join(s.TenantCandidates, ", ") + ")"
			}
			hdr = append(hdr, []string{"tenant", v})
		}
		hdr = append(hdr, sessionUsageRows(usage)...)
		if err := table(w, nil, hdr); err != nil {
			return err
		}
		for _, ev := range evs {
			label := string(ev.Actor)
			if ev.InputKind != "" {
				label += " (" + string(ev.InputKind) + ")"
			}
			if ev.Kind == model.KindToolUse {
				label = "tool_use " + ev.ToolName
			} else if ev.Kind != model.KindMessage {
				label += " (" + string(ev.Kind) + ")"
			}
			_, _ = fmt.Fprintf(w, "\n── %s  %s\n%s\n", ev.TS.In(loc).Format("2006-01-02 15:04:05"), label, strings.TrimRight(ev.Text, "\n"))
			for _, a := range atts[ev.ID] {
				_, _ = fmt.Fprintf(w, "   attachment %s  %s  %s\n", a.SHA256, a.MediaType, sizeLabel(a.Bytes))
			}
		}
		return nil
	})
	of.register(c)
	c.Flags().BoolVar(&all, "all", false, "include tool calls/results, automation, system and meta events")
	c.Flags().StringVar(&since, "since", "", "from this time (YYYY-MM-DD or YYYY-MM-DDTHH:MM, local time)")
	c.Flags().StringVar(&until, "until", "", "until this time; a date includes the whole day")
	c.Flags().IntVar(&limit, "limit", 0, "maximum number of events (0 = all)")
	c.Flags().IntVar(&offset, "offset", 0, "skip the first N events of the window (paging with --limit)")
	c.Flags().StringVar(&fromEvent, "from-event", "", "start at this event ID (inclusive), e.g. event_id of a search hit")
	return c
}

// ---- search ----

// ActorsJSON is the number of matching events per actor (HitJSON.Actors):
// human, agent, peer, automation and tool are all the actors there are.
type ActorsJSON struct {
	Human      int `json:"human"`
	Agent      int `json:"agent"`
	Peer       int `json:"peer"`
	Automation int `json:"automation"`
	Tool       int `json:"tool"`
}

// HitJSON is a search hit in JSON output. Every key is always present; a
// NullString without a value is null.
type HitJSON struct {
	SessionID   string     `json:"session_id"`
	SessionName NullString `json:"session_name"`
	Repo        NullString `json:"repo"`
	EventID     string     `json:"event_id"`
	TS          string     `json:"ts"`
	Actor       string     `json:"actor"`
	// InputKind as in EventJSON (since v1.6.0).
	InputKind NullString `json:"input_kind"`
	Kind      string     `json:"kind"`
	// ToolName is the tool of a tool call (and of its result, where the
	// harness names it), null for every other event (since v1.10.0).
	ToolName NullString `json:"tool_name"`
	Snippet  NullString `json:"snippet"`
	Rank     float64    `json:"rank"`
	// Type is the hit type (always "event"), Project the name of the
	// session's project like stats --by project (since v1.4.0).
	Type    string     `json:"type"`
	Project NullString `json:"project"`
	// Actors counts the matches of the type event per actor, all of them,
	// also those --limit cut off: the same object in every hit of type
	// event, so the figures add up to the number of hits (--limit 0).
	// null for the finer types (input, answer, …); every key of the
	// object is always present (since v1.11.0).
	Actors *ActorsJSON `json:"actors"`
	// Attachments are the attachments of the event (those of the kind
	// asked for with --has-attachment=KIND), like the attachments of the
	// event in show; AttachmentCount their number (since v1.7.0).
	Attachments     []AttachmentJSON `json:"attachments"`
	AttachmentCount int              `json:"attachment_count"`
}

// SessionHitsJSON is one session of search --by-session in JSON output.
// Every key is always present; a NullString without a value is null.
// The rows are aggregates of event hits, not hits: they have no type.
type SessionHitsJSON struct {
	SessionID   string     `json:"session_id"`
	DisplayName NullString `json:"display_name"`
	Repo        NullString `json:"repo"`
	FirstHit    string     `json:"first_hit"`
	LastHit     string     `json:"last_hit"`
	Hits        int        `json:"hits"`
	Snippet     NullString `json:"snippet"`
}

func (e *env) searchCmd() *cobra.Command {
	var f filterFlags
	var of outputFlags
	var raw, bySession bool
	var actor, session, order, typeList, projectRef, hasAttachment, tool string
	c := &cobra.Command{
		Use:   "search [QUERY]",
		Short: "Full-text search over events, sessions and project memory, with snippets",
		Long: `Full-text search. By default every word must occur (words are quoted, so
special characters are safe). With --raw the query is passed to SQLite FTS5
unchanged: AND, OR, NOT, "exact phrase", prefix*.

--type selects what is searched, comma-separated, default event:
  event        everything said or done in a session: messages, tool calls
               and tool results (field kind)
  input        what the human typed or pasted (actor human, kind message)
  answer       messages of the agent, no tool calls
  tool_call    tool calls; --tool NAME keeps one tool (alone, --tool means this type)
  tool_result  results of tool calls
  image        events with an image; without a query the newest ones
  document     events with a document (PDF…); without a query the newest
  file         backup copies of edited files (file history), by content
  session      sessions by name, title or agent name
  memory       the current content of the project memory files
input, answer, tool_call and tool_result narrow event; every hit has its
type. The hits come grouped by type in the order given; --limit counts
per type. attachment and meta are reserved type names, not searchable. A
filter that does not apply to a selected type is an error. --project
narrows every type to a project (name as in stats --by project, else a
part of name, path or remote URL).

With --by-session the event hits are grouped: one row per session
(subagents included) with the first and last hit, the hit count and the
snippet of the first hit, oldest session first (--order hits for most hits
first).

--has-attachment[=image|document] keeps the events (types event and
session) that carry an image or a document, with attachments and
attachment_count in each hit; with it the query may be left out: the
newest events with attachments come first (the snippet is the start of
the text). The kind is given with "=": --has-attachment=image.`,
		Args: usageArgs(cobra.ArbitraryArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		attach, err := attachmentFilter(cmd, hasAttachment, "")
		if err != nil {
			return err
		}
		if order != "" && !bySession {
			return usage(errors.New("--order needs --by-session"))
		}
		searchOrder := store.SearchOrder(order)
		switch searchOrder {
		case "", store.OrderFirstHit, store.OrderHits:
		default:
			return usage(fmt.Errorf("--order must be first_hit or hits, not %q", order))
		}
		types, err := store.ParseHitTypes(typeList)
		if err != nil {
			return usage(err)
		}
		if typeList == "" && tool != "" {
			// --tool only means tool calls: no need to say so twice.
			types = []store.HitType{store.TypeToolCall}
		}
		if len(args) == 0 {
			// image and document list the newest events with such an
			// attachment, like --has-attachment.
			listing := attach != nil || slices.ContainsFunc(types, func(t store.HitType) bool { return t == store.TypeImage || t == store.TypeDocument })
			switch {
			case !listing:
				return usagef("search needs a query or --%s", hasAttachmentFlag)
			case bySession:
				return usage(errors.New("--by-session needs a query"))
			}
		}
		if bySession && (len(types) != 1 || types[0] != store.TypeEvent) {
			return usage(errors.New("--by-session applies to type event only"))
		}
		if err := checkSearchFlags(types, searchFlagValues(f, projectRef, session, actor, tool, raw, attach != nil)); err != nil {
			return err
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		sf, err := f.filter(cfg)
		if err != nil {
			return err
		}
		sf.Attachment = attach
		accounts, err := e.accountResolver(cfg)
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		ctx := cmd.Context()
		if err := applyOwners(ctx, st, accounts, f.account, f.accountGroup, &sf); err != nil {
			return err
		}
		var sessionID string
		if session != "" {
			s, err := findSession(ctx, st, session)
			if err != nil {
				return err
			}
			sessionID = s.ID
		}
		cat, err := loadProjectCatalog(ctx, st, cfg)
		if err != nil {
			return err
		}
		var scope *store.ProjectScope
		if projectRef != "" {
			if scope, err = cat.Scope(projectRef); err != nil {
				return errKind(ErrKindNotFound, err)
			}
		}
		query := strings.Join(args, " ")
		loc := cfg.Location()
		if bySession {
			sfilter := store.SearchFilter{SessionFilter: sf, SessionID: sessionID, Actor: actor, Raw: raw}
			if scope != nil {
				if len(scope.Keys) == 0 {
					return e.writeSessionHits(o, nil, loc)
				}
				sfilter.ProjectKeys = scope.Keys
			}
			rows, err := st.SearchBySession(ctx, query, sfilter, searchOrder)
			if err != nil {
				return errKind(ErrKindSQL, err)
			}
			return e.writeSessionHits(o, rows, loc)
		}
		groups, err := st.SearchTyped(ctx, store.TypedQuery{Text: query, Raw: raw, Types: types, SessionFilter: sf,
			SessionID: sessionID, Actor: actor, Tool: tool, Project: scope})
		if err != nil {
			return searchError(err)
		}
		return e.writeTypedHits(o, groups, cat, loc)
	})
	f.register(c, 20)
	of.register(c)
	c.Flags().BoolVar(&raw, "raw", false, "pass QUERY to FTS5 unchanged (AND/OR/NOT, phrases, prefix*); types event and memory")
	c.Flags().StringVar(&typeList, "type", "", "types to search, comma-separated: event (default), input, answer, tool_call, tool_result, image, document, file, session, memory")
	c.Flags().StringVar(&tool, "tool", "", "only tool calls of this tool, e.g. Bash, compared without case; without --type it means --type tool_call")
	c.Flags().StringVar(&projectRef, "project", "", "only this project: name as in stats --by project, else a part of name, path or remote URL")
	c.Flags().StringVar(&actor, "actor", "", "only events of this actor: human, agent, peer, automation, tool")
	c.Flags().StringVar(&session, "session", "", "only this session (full ID, native ID or unique prefix); types event and session")
	c.Flags().BoolVar(&bySession, "by-session", false, "one row per session: first and last hit, hit count, snippet of the first hit (type event)")
	c.Flags().StringVar(&order, "order", "", "sort order with --by-session: first_hit (default, oldest first) or hits (most first)")
	registerHasAttachment(c, &hasAttachment, "events and sessions")
	return c
}

// writeSessionHits writes the rows of search --by-session: JSON with UTC
// times, or a table with local times and the snippet as the last column.
func (e *env) writeSessionHits(o *output, rows []store.SessionHits, loc *time.Location) error {
	if o.format.IsJSON() {
		out := make([]SessionHitsJSON, 0, len(rows))
		for _, r := range rows {
			out = append(out, SessionHitsJSON{SessionID: r.SessionID, DisplayName: NullString(r.SessionName), Repo: NullString(r.Repo),
				FirstHit: isoTime(r.FirstHit), LastHit: isoTime(r.LastHit), Hits: r.Hits, Snippet: NullString(r.Snippet)})
		}
		return writeList(o, out)
	}
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(e.app.Stderr, "no matches")
		return nil
	}
	cells := make([][]string, 0, len(rows))
	for _, r := range rows {
		cells = append(cells, []string{localTime(r.FirstHit, loc), localTime(r.LastHit, loc), strconv.Itoa(r.Hits),
			r.SessionID, r.SessionName, shortRepo(r.Repo), r.Snippet})
	}
	return o.table([]string{"FIRST", "LAST", "HITS", "ID", "NAME", "REPO", "SNIPPET"}, cells)
}

// ---- stats ----

// ActivityJSON is a stats bucket.
type ActivityJSON struct {
	Sessions int `json:"sessions"`
	Human    int `json:"human"`
	Agent    int `json:"agent"`
}

// StatsJSON is the JSON output of stats. Every key is always present; a
// NullString without a value is null.
type StatsJSON struct {
	Since    NullString   `json:"since"`
	Until    NullString   `json:"until"`
	Timezone string       `json:"timezone"`
	Total    ActivityJSON `json:"total"`
	ByDay    []struct {
		Day string `json:"day"`
		ActivityJSON
	} `json:"by_day"`
	ByRepo []struct {
		Repo NullString `json:"repo"`
		ActivityJSON
	} `json:"by_repo"`
	// ByWeekdayHour has all 7×24 cells; weekday 0 = Monday.
	ByWeekdayHour []struct {
		Weekday int    `json:"weekday"`
		Day     string `json:"day"`
		Hour    int    `json:"hour"`
		ActivityJSON
	} `json:"by_weekday_hour"`
	// Tokens are the token counts of the events in the range; see TokensJSON.
	Tokens TokensJSON `json:"tokens"`
}

// TokensJSON are summed token counts. Input is the whole input and equals
// Fresh + CacheRead + CacheWrite + Unsplit; Unsplit is the input of events
// whose split into cache and fresh input is unknown (archived without raw).
// Output includes thinking tokens.
type TokensJSON struct {
	Events     int   `json:"events"`
	Input      int64 `json:"input"`
	Fresh      int64 `json:"fresh"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Unsplit    int64 `json:"unsplit"`
	Output     int64 `json:"output"`
	ByDay      []struct {
		Day string `json:"day"`
		TokensCountsJSON
	} `json:"by_day"`
	ByModel []struct {
		Model NullString `json:"model"`
		TokensCountsJSON
	} `json:"by_model"`
	// WithoutEventTokens counts per harness the sessions with agent events
	// in the range none of which carries tokens: their use is missing from
	// the sums (Crush keeps no tokens per event; #446). [] without such.
	WithoutEventTokens []HarnessSessionsJSON `json:"without_event_tokens"`
}

// HarnessSessionsJSON is a number of sessions of one harness.
type HarnessSessionsJSON struct {
	Harness  string `json:"harness"`
	Sessions int    `json:"sessions"`
}

// TokensCountsJSON are the counts of TokensJSON without the breakdowns.
type TokensCountsJSON struct {
	Events     int   `json:"events"`
	Input      int64 `json:"input"`
	Fresh      int64 `json:"fresh"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Unsplit    int64 `json:"unsplit"`
	Output     int64 `json:"output"`
}

func tokenCounts(t store.Tokens) TokensCountsJSON {
	return TokensCountsJSON{Events: t.Events, Input: t.Input, Fresh: t.Fresh, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite, Unsplit: t.Unsplit, Output: t.Output}
}

func tokensJSON(ts store.TokenStats) TokensJSON {
	c := tokenCounts(ts.Total)
	out := TokensJSON{Events: c.Events, Input: c.Input, Fresh: c.Fresh, CacheRead: c.CacheRead, CacheWrite: c.CacheWrite, Unsplit: c.Unsplit, Output: c.Output}
	out.ByDay = make([]struct {
		Day string `json:"day"`
		TokensCountsJSON
	}, 0, len(ts.ByDay))
	for _, d := range ts.ByDay {
		out.ByDay = append(out.ByDay, struct {
			Day string `json:"day"`
			TokensCountsJSON
		}{d.Day, tokenCounts(d.Tokens)})
	}
	out.ByModel = make([]struct {
		Model NullString `json:"model"`
		TokensCountsJSON
	}, 0, len(ts.ByModel))
	for _, m := range ts.ByModel {
		out.ByModel = append(out.ByModel, struct {
			Model NullString `json:"model"`
			TokensCountsJSON
		}{NullString(m.Model), tokenCounts(m.Tokens)})
	}
	out.WithoutEventTokens = make([]HarnessSessionsJSON, 0, len(ts.WithoutEventTokens))
	for _, h := range ts.WithoutEventTokens {
		out.WithoutEventTokens = append(out.WithoutEventTokens, HarnessSessionsJSON{h.Harness, h.Sessions})
	}
	return out
}

var weekdays = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

func act(a store.Activity) ActivityJSON {
	return ActivityJSON{Sessions: a.Sessions, Human: a.Human, Agent: a.Agent}
}

func statsJSON(s store.Stats, tk store.TokenStats, since, until time.Time, tz string) StatsJSON {
	out := StatsJSON{Since: NullString(isoTime(since)), Until: NullString(isoTime(until)), Timezone: tz, Total: act(s.Total), Tokens: tokensJSON(tk)}
	out.ByDay = make([]struct {
		Day string `json:"day"`
		ActivityJSON
	}, 0, len(s.ByDay))
	for _, d := range s.ByDay {
		out.ByDay = append(out.ByDay, struct {
			Day string `json:"day"`
			ActivityJSON
		}{d.Day, act(d.Activity)})
	}
	out.ByRepo = make([]struct {
		Repo NullString `json:"repo"`
		ActivityJSON
	}, 0, len(s.ByRepo))
	for _, r := range s.ByRepo {
		out.ByRepo = append(out.ByRepo, struct {
			Repo NullString `json:"repo"`
			ActivityJSON
		}{NullString(r.Repo), act(r.Activity)})
	}
	for d := range 7 {
		for h := range 24 {
			out.ByWeekdayHour = append(out.ByWeekdayHour, struct {
				Weekday int    `json:"weekday"`
				Day     string `json:"day"`
				Hour    int    `json:"hour"`
				ActivityJSON
			}{d, weekdays[d], h, act(s.ByWeekdayHour[d][h])})
		}
	}
	return out
}

func (e *env) statsCmd() *cobra.Command {
	var month, sinceArg, untilArg, period, by, rng string
	var top int
	var of outputFlags
	var workday, humanOnly, allEvents, worktime, sessions, summary, tokens, tools, blocks, projects bool
	var toolPath, toolPathIn, dayArg, accountGroup, host, tenantName, harnessName string
	c := &cobra.Command{
		Use:   "stats",
		Short: "Activity per day, per repo and per weekday×hour, per period × project/agent/directory, first/last activity per day, or working time per project",
		Long: `Counts sessions, human and agent events in a time range, per local day, per
repository and per weekday × hour. Default range: the current month.

With --period or --by the output is a time series instead: one row per
period (day, week or month, local time) and, with --by, per project, agent
type (main or subagent), working directory, login or account group. A
login is an account in one organization, named by [[account]], [accounts] or
the registry (account_registry); --by account-group sums the logins of a
group. --account-group GROUP keeps the logins of one group, in every table.
Subagent sessions count with the login of their parent. --top N keeps the N largest keys over the whole range and folds the rest
into "other".

With --tokens the day/repo/hour tables are followed by the token counts of
the range per day and per model: input split into fresh input, cache writes
and cache reads (the prices differ by a factor of 10 to 20), and output. The
JSON of the plain form always has them under "tokens". Events archived
without their raw line have no split; their input shows as "unsplit".
Sessions with agent events but no tokens per event (Crush and Vibe keep none) are
missing from the sums: a note names them per harness ("without_event_tokens"
in the JSON); show prints what they keep instead.

With --tools the output is the number of tool_use events per tool (Bash,
Read, Edit, MCP tools, ...) in the range instead. --by day, session, repo or
project breaks it down (--top N folds the smallest groups into "other"); the
groups always sum to the total. --path GLOB keeps the calls whose arguments
match: the stored input of the call, i.e. the file path of the file tools
(matched as a whole, so use */dir/*) and the command of Bash (matched
anywhere in it). Arguments are cut at 1 KiB at ingest, a path
behind the cut is not found; other tools are matched on their first
well-known field (command, file_path, path, url, query, pattern, ...).
By default --path only looks at the tools whose argument is a path, a path
pattern or a command (Bash, Read, Edit, MultiEdit, Write, Glob, Grep, LS and
Vibe's file_system.* and process.start), so
a message or a prompt that merely names a path does not count; --path-in all
checks every call as before.

With --workday the output is the first and the last activity per day (for
filling in forgotten clock-ins): one row per day with the local clock times
and the elapsed span, plus a total. A day begins at the configured day_start
(default 04:00): activity before it counts for the previous day and is shown
as e.g. "01:30 (+1)". The range comes from --range today|this-week|last-week|
this-month|last-month (relative to now, weeks start on Monday), from
--since/--until or --month; default this-week. Only your own messages are
counted (agent events run on at night and stretch the span); --all-events
counts human and agent events like the activity statistics; [work] count
sets the default. Each weekday that is no public holiday is a workday with the
daily target of the [work] config (default 8h): DIFF is the span minus the
target, the total line balances all spans against target × workdays of the
range (up to today). Holidays come from the configured Bundesland and are
named in the HOLIDAY column. --blocks adds the blocks of activity of each day
(for booking attendance): a gap between two counted events above [work]
block_gap (default 30m) ends a block. Per day the blocks, their sum (WORK) and
the pauses between them (BREAKS) are listed; WORK plus BREAKS is the span. The
JSON has blocks, block_seconds and break_seconds per day and in the total.

With --day DATE (YYYY-MM-DD, today or yesterday) the output is that one day
chronologically, with the same numbers as --workday --blocks and --worktime for
the day: first and last activity, span, WORK (the blocks) and BREAKS, target and
diff, the events by human and agent, then the blocks in order with start, end,
seconds, events and the projects of the block with their seconds (the interval
before a message counts for the project of that message, so the projects of a
block add up to its seconds), the sessions in it and the pauses between, and
finally the projects of the day with their time as --worktime estimates it
(raw and rounded) and their events. A single message is marked "single".
--all-events counts human and agent events as with --workday. The JSON has
all of it; it cannot be combined with the range flags.

With --worktime the output is the estimated working time per day and
category (for timesheets): the gap between two of your own messages, across
all sessions, counts for the project of the later one, in full up to the
configured max_gap (default 20m), otherwise min_credit (default 3m); the sum
per category and day is rounded to the grid (default up to 15m). Projects
are mapped to categories by the [worktime] rules; a project without a rule
is its own category. Ranges as with --workday. --sessions lists the sessions
and projects of every cell with their titles as a template for booking
texts; --summary adds the issue and pull-request references (#31, PR #32,
owner/repo#123) from the titles and your own messages, per project, and a
booking text "<project>: <title> (<refs>), …" cut to summary_max_chars
(JSON always has all of it). Meetings and work without an agent leave no
messages: the values are a lower bound.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		loc := cfg.Location()
		if accountGroup != "" && (tools || workday || worktime || dayArg != "") {
			return usagef("--account-group cannot be combined with --tools, --workday, --worktime or --day")
		}
		if host != "" && (tools || workday || worktime || dayArg != "") {
			return usagef("--host cannot be combined with --tools, --workday, --worktime or --day")
		}
		if tenantName != "" && (tools || dayArg != "") {
			return usagef("--tenant cannot be combined with --tools or --day")
		}
		if harnessName != "" && (tools || dayArg != "") {
			return usagef("--harness cannot be combined with --tools or --day")
		}
		series := !tools && (period != "" || by != "" || cmd.Flags().Changed("top"))
		if tools && (workday || worktime || tokens || period != "") {
			return usagef("--tools cannot be combined with --workday, --worktime, --tokens or --period")
		}
		if !tools && toolPath != "" {
			return usagef("--path requires --tools")
		}
		if toolPathIn != "" && !tools {
			return usagef("--path-in requires --tools")
		}
		if toolPathIn != "" && toolPath == "" {
			return usagef("--path-in requires --path")
		}
		if dayArg != "" {
			if workday || worktime || tokens || tools || series || blocks || sessions || summary || rng != "" || month != "" || sinceArg != "" || untilArg != "" {
				return usagef("--day cannot be combined with --workday, --worktime, --tokens, --tools, --period, --by, --top, --blocks, --sessions, --summary, --range, --month, --since or --until")
			}
			humanOnly = (cfg.Work.HumanOnly() || humanOnly) && !allEvents
			return e.runDay(cmd, cfg, o, dayArg, humanOnly)
		}
		if err := checkWorkdayFlags(workday, worktime, sessions || summary, series, rng, humanOnly || allEvents, period, by); err != nil {
			return err
		}
		if blocks && !workday {
			return usagef("--blocks requires --workday")
		}
		if projects && !workday {
			return usagef("--projects requires --workday")
		}
		if tokens && (workday || worktime || series) {
			return usagef("--tokens belongs to the plain stats tables: it cannot be combined with --workday, --worktime, --period, --by or --top")
		}
		if worktime {
			return e.runWorktime(cmd, cfg, o, rng, month, sinceArg, untilArg, tenantName, harnessName, sessions, summary)
		}
		if workday {
			if cmd.Flags().Changed("human-only") {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "stats: --human-only is deprecated: human messages are counted by default, --all-events counts everything")
			}
			humanOnly = (cfg.Work.HumanOnly() || humanOnly) && !allEvents
			work, err := ops.WorkHours(cfg)
			if err != nil {
				return err
			}
			since, until, err := workdayRange(rng, month, sinceArg, untilArg, e.app.Now(), loc, cfg.DayStartOffset())
			if err != nil {
				return err
			}
			st, err := e.openRead(cfg)
			if err != nil {
				return err
			}
			defer func() { _ = st.Close() }()
			cal := ops.Holidays(cfg)
			var blockGap time.Duration
			if blocks {
				blockGap = cfg.Work.BlockGap.Duration
			}
			days, err := st.Workday(cmd.Context(), store.WorkdayFilter{
				Since: since, Until: until, Location: loc, DayStart: cfg.DayStartOffset(), HumanOnly: humanOnly, Holidays: cal, BlockGap: blockGap, Tenant: tenantName, Harness: harnessName,
			})
			if err != nil {
				return err
			}
			var res project.Resolver
			var projectDays []store.ProjectDay
			if projects {
				if res, err = cfg.ProjectResolver(); err != nil {
					return errKind(ErrKindConfig, err)
				}
				projectDays, err = st.ProjectDays(cmd.Context(), store.WorkdayFilter{
					Since: since, Until: until, Location: loc, DayStart: cfg.DayStartOffset(), HumanOnly: humanOnly, Holidays: cal, Project: res.Key, Tenant: tenantName, Harness: harnessName,
				})
				if err != nil {
					return err
				}
			}
			r := workdayReport{
				projects: projectDays, withProj: projects, res: res, home: cfg.Home,
				days: days, since: since, until: until, loc: loc, tz: cfg.Timezone, dayStart: cfg.DayStart, humanOnly: humanOnly,
				work: work, hours: cfg.Work.Hours, region: cal.Region(), asOf: store.DayOf(e.app.Now(), loc, cfg.DayStartOffset()), blockGap: blockGap,
				tenant: tenantName, harness: harnessName,
			}
			if o.format.IsJSON() {
				return o.object(r.json())
			}
			return r.table(o.w)
		}
		since, until, err := statsPeriod(month, sinceArg, untilArg, e.app.Now().In(loc), loc)
		if err != nil {
			return err
		}
		if tools {
			return e.runToolStats(cmd, cfg, o, since, until, by, toolPath, toolPathIn, top)
		}
		var opts seriesOptions
		if series {
			if opts, err = parseSeriesOptions(period, by, top); err != nil {
				return err
			}
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		accounts, err := e.accountResolver(cfg)
		if err != nil {
			return err
		}
		var owners *store.OwnerSet
		if accountGroup != "" {
			var sf store.SessionFilter
			if err := applyOwners(cmd.Context(), st, accounts, "", accountGroup, &sf); err != nil {
				return err
			}
			owners = sf.Owners
		}
		if series {
			var projects project.Resolver
			if opts.byName != "" && opts.by == store.DimProject {
				if projects, err = cfg.ProjectResolver(); err != nil {
					return errKind(ErrKindConfig, err)
				}
			}
			as, err := st.ActivitySeries(cmd.Context(), store.ActivityFilter{
				Since: since, Until: until, Location: loc,
				Period: opts.period, Dimension: opts.by, TopN: opts.top, Project: projects.Key,
				Group: ownerGroupFunc(accounts), Owners: owners, Host: host, Tenant: tenantName, Harness: harnessName,
			})
			if err != nil {
				return err
			}
			if o.format.IsJSON() {
				return o.object(seriesJSON(as, opts, keyNames(as, opts, "", accounts, projects), since, until, cfg.Timezone))
			}
			return writeSeriesTable(o.w, seriesJSON(as, opts, keyNames(as, opts, cfg.Home, accounts, projects), since, until, cfg.Timezone))
		}
		s, err := st.Stats(cmd.Context(), store.StatsFilter{Since: since, Until: until, Location: loc, Owners: owners, Host: host, Tenant: tenantName, Harness: harnessName})
		if err != nil {
			return err
		}
		tk, err := st.TokenStats(cmd.Context(), store.StatsFilter{Since: since, Until: until, Location: loc, Owners: owners, Host: host, Tenant: tenantName, Harness: harnessName})
		if err != nil {
			return err
		}
		if o.format.IsJSON() {
			return o.object(statsJSON(s, tk, since, until, cfg.Timezone))
		}
		if err := writeStatsTable(o.w, s, since, until, loc); err != nil {
			return err
		}
		if tokens {
			return writeTokensTable(o.w, tk)
		}
		return nil
	})
	c.Flags().StringVar(&month, "month", "", "month YYYY-MM (default: current month)")
	c.Flags().StringVar(&sinceArg, "since", "", "from this time (instead of --month)")
	c.Flags().StringVar(&untilArg, "until", "", "until this time; a date includes the whole day")
	c.Flags().StringVar(&period, "period", "", "time series per day, week or month (instead of the day/repo/hour tables)")
	c.Flags().StringVar(&by, "by", "", "break the series down by project, agent, directory, account, account-group, host or tenant (implies --period day)")
	c.Flags().StringVar(&host, "host", "", "only the sessions of this host of a pool (central archive); not with --tools, --workday, --worktime or --day")
	c.Flags().StringVar(&tenantName, "tenant", "", "only the sessions of this tenant (with --worktime: its working time alone, with --workday: its days alone); not with --tools or --day")
	c.Flags().StringVar(&harnessName, "harness", "", "only the sessions of this harness, e.g. claude (with --worktime: its working time alone, with --workday: its days alone); not with --tools or --day")
	c.Flags().StringVar(&accountGroup, "account-group", "", "only the logins of this group ([[account]] group or the registry); not with --tools, --workday, --worktime or --day")
	c.Flags().IntVar(&top, "top", 0, "with --by: keep the N largest keys, fold the rest into \"other\"; with --tools and no --by: the N most used tools (0 = all)")
	c.Flags().BoolVar(&tools, "tools", false, "count tool_use events per tool; --by day, session, repo or project groups them, --path GLOB filters on the arguments")
	c.Flags().StringVar(&toolPathIn, "path-in", "", "with --path: paths (default: only calls of tools whose argument is a path, a path pattern or a command) or all (every call, also messages, prompts and URLs)")
	c.Flags().StringVar(&toolPath, "path", "", "with --tools: only calls whose arguments match this glob (file tools: the whole path; shell tools such as Bash: anywhere in the command); see --path-in for the tools checked")
	c.Flags().StringVar(&dayArg, "day", "", "one day chronologically: the blocks with their projects and sessions, the target and balance, the time per project (YYYY-MM-DD, today or yesterday)")
	c.Flags().BoolVar(&workday, "workday", false, "first and last activity per day (default range: this-week)")
	c.Flags().BoolVar(&worktime, "worktime", false, "working time per day and category from the gaps between your messages (default range: this-week)")
	c.Flags().BoolVar(&sessions, "sessions", false, "with --worktime: list the sessions and projects of every day and category")
	c.Flags().BoolVar(&summary, "summary", false, "with --worktime: issue/PR references and a booking text per day and category (JSON always has them)")
	c.Flags().BoolVar(&tokens, "tokens", false, "append the token counts (fresh input, cache writes, cache reads, output) per day and model to the day/repo/hour tables (JSON always has them)")
	c.Flags().StringVar(&rng, "range", "", "with --workday or --worktime: "+strings.Join(rangeNames, ", ")+" (instead of --since/--until)")
	c.Flags().BoolVar(&blocks, "blocks", false, "with --workday: the blocks of activity per day, split at gaps above [work] block_gap (default 30m), with sums and pauses")
	c.Flags().BoolVar(&projects, "projects", false, "with --workday: the counted events per project and day (the data of the project colours of the activity view); they add up to the events of the day")
	c.Flags().BoolVar(&allEvents, "all-events", false, "with --workday or --day: count human and agent events (default: human messages only)")
	c.Flags().BoolVar(&humanOnly, "human-only", false, "with --workday: count human messages only (the default; deprecated)")
	_ = c.Flags().MarkHidden("human-only")
	of.register(c)
	return c
}

// checkWorkdayFlags rejects flag combinations across the four modes of
// stats: --range belongs to --workday and --worktime, the counting flags to
// --workday and --sessions/--summary (details) to --worktime; both exclude
// the series flags and each other.
func checkWorkdayFlags(workday, worktime, details, series bool, rng string, humanOnly bool, period, by string) error {
	mode := "--workday"
	if worktime {
		mode = "--worktime"
	}
	switch {
	case workday && worktime:
		return usagef("--worktime cannot be combined with --workday")
	case !workday && !worktime && rng != "":
		return usagef("--range requires --workday or --worktime")
	case !workday && humanOnly:
		return usagef("--all-events requires --workday")
	case !worktime && details:
		return usagef("--sessions and --summary require --worktime")
	case (workday || worktime) && period != "":
		return usagef("%s cannot be combined with --period", mode)
	case (workday || worktime) && by != "":
		return usagef("%s cannot be combined with --by", mode)
	case (workday || worktime) && series:
		return usagef("%s cannot be combined with --top", mode)
	}
	return nil
}

// workdayRange resolves the range of --workday: --range, else --month or
// --since/--until, else this week. Bounds are day boundaries (see
// rangeBounds and workdayBounds).
func workdayRange(rng, month, sinceArg, untilArg string, now time.Time, loc *time.Location, dayStart time.Duration) (time.Time, time.Time, error) {
	explicit := month != "" || sinceArg != "" || untilArg != ""
	switch {
	case rng != "" && explicit:
		return time.Time{}, time.Time{}, usagef("use either --range or --month/--since/--until")
	case rng != "":
		return rangeBounds(rng, now, loc, dayStart)
	case explicit:
		return workdayBounds(month, sinceArg, untilArg, loc, dayStart)
	}
	return rangeBounds("this-week", now, loc, dayStart)
}

// statsPeriod resolves --month or --since/--until; default the month of now.
func statsPeriod(month, sinceArg, untilArg string, now time.Time, loc *time.Location) (time.Time, time.Time, error) {
	if month != "" && (sinceArg != "" || untilArg != "") {
		return time.Time{}, time.Time{}, usagef("use either --month or --since/--until")
	}
	if sinceArg != "" || untilArg != "" {
		since, err := parseTimeArg("since", sinceArg, loc, false)
		if err != nil {
			return since, since, err
		}
		until, err := parseTimeArg("until", untilArg, loc, true)
		return since, until, err
	}
	var start time.Time
	if month == "" {
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	} else {
		t, err := time.ParseInLocation("2006-01", month, loc)
		if err != nil {
			return t, t, usagef("invalid --month %q (use YYYY-MM)", month)
		}
		start = t
	}
	return start, start.AddDate(0, 1, 0), nil
}

func writeStatsTable(w io.Writer, s store.Stats, since, until time.Time, loc *time.Location) error {
	period := "all time"
	if !since.IsZero() || !until.IsZero() {
		end := ""
		if !until.IsZero() {
			end = localTime(until.Add(-time.Minute), loc)
		}
		period = localTime(since, loc) + " – " + end
	}
	_, _ = fmt.Fprintf(w, "%s (%s)\ntotal: %d sessions, %d human, %d agent events\n\n", period, loc, s.Total.Sessions, s.Total.Human, s.Total.Agent)
	rows := make([][]string, 0, len(s.ByDay))
	for _, d := range s.ByDay {
		rows = append(rows, []string{d.Day, strconv.Itoa(d.Sessions), strconv.Itoa(d.Human), strconv.Itoa(d.Agent)})
	}
	if err := table(w, []string{"DAY", "SESSIONS", "HUMAN", "AGENT"}, rows); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w)
	rows = rows[:0]
	for _, r := range s.ByRepo {
		rows = append(rows, []string{shortRepo(r.Repo), strconv.Itoa(r.Sessions), strconv.Itoa(r.Human), strconv.Itoa(r.Agent)})
	}
	if err := table(w, []string{"REPO", "SESSIONS", "HUMAN", "AGENT"}, rows); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w, "\nhuman events per weekday × hour")
	header := []string{""}
	for h := range 24 {
		header = append(header, fmt.Sprintf("%02d", h))
	}
	rows = rows[:0]
	for d := range 7 {
		r := []string{weekdays[d]}
		for h := range 24 {
			n := s.ByWeekdayHour[d][h].Human
			if n == 0 {
				r = append(r, ".")
			} else {
				r = append(r, strconv.Itoa(n))
			}
		}
		rows = append(rows, r)
	}
	return table(w, header, rows)
}

// ---- sql ----

func (e *env) sqlCmd() *cobra.Command {
	var of outputFlags
	c := &cobra.Command{
		Use:   "sql QUERY",
		Short: "Run a read-only SQL query (table, JSON, JSONL or CSV output)",
		Long: `Run SQL against the archive. The database is opened with mode=ro and
PRAGMA query_only, so writes are impossible. Schema: total-recall llm --skill.`,
		Args: usageArgs(cobra.ExactArgs(1)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		cols, rows, err := st.Query(cmd.Context(), args[0])
		if err != nil {
			return errKind(ErrKindSQL, err)
		}
		return writeRows(o, cols, rows)
	})
	of.register(c, FormatCSV)
	return c
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// writeRows prints query results; JSON objects keep the column order and
// SQL NULL is null.
func writeRows(o *output, cols []string, rows [][]any) error {
	switch o.format {
	case FormatCSV:
		cw := csv.NewWriter(o.w)
		_ = cw.Write(cols)
		for _, r := range rows {
			rec := make([]string, len(r))
			for i, v := range r {
				rec[i] = cell(v)
			}
			_ = cw.Write(rec)
		}
		cw.Flush()
		return cw.Error()
	case FormatJSON, FormatJSONL:
		out := make([]orderedRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, orderedRow{cols: cols, vals: r})
		}
		return writeList(o, out)
	}
	srows := make([][]string, 0, len(rows))
	for _, r := range rows {
		rec := make([]string, len(r))
		for i, v := range r {
			rec[i] = cell(v)
		}
		srows = append(srows, rec)
	}
	return o.table(cols, srows)
}

// orderedRow marshals as a JSON object with keys in column order.
type orderedRow struct {
	cols []string
	vals []any
}

func (r orderedRow) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, c := range r.cols {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := jsonMarshal(c)
		if err != nil {
			return nil, err
		}
		v, err := jsonMarshal(r.vals[i])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// writeTokensTable prints the token counts per day and per model, with a
// total line first. Counts are compact (1.2K, 3.4M, 5.6G).
func writeTokensTable(w io.Writer, ts store.TokenStats) error {
	_, _ = fmt.Fprintf(w, "\ntokens (events with counts: %d)\n", ts.Total.Events)
	header := []string{"", "INPUT", "FRESH", "CACHE WRITE", "CACHE READ", "UNSPLIT", "OUTPUT"}
	row := func(label string, t store.Tokens) []string {
		return []string{label, tokenCount(t.Input), tokenCount(t.Fresh), tokenCount(t.CacheWrite), tokenCount(t.CacheRead), tokenCount(t.Unsplit), tokenCount(t.Output)}
	}
	rows := [][]string{row("total", ts.Total)}
	for _, d := range ts.ByDay {
		rows = append(rows, row(d.Day, d.Tokens))
	}
	if err := table(w, header, rows); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w)
	rows = rows[:0]
	for _, m := range ts.ByModel {
		name := m.Model
		if name == "" {
			name = "unknown"
		}
		rows = append(rows, row(name, m.Tokens))
	}
	header[0] = "MODEL"
	if err := table(w, header, rows); err != nil {
		return err
	}
	writeTokensNote(w, ts.WithoutEventTokens)
	return nil
}

// writeTokensNote names the sessions whose use is missing from the token
// sums because their events carry no tokens (#446), one line per harness.
func writeTokensNote(w io.Writer, hs []store.HarnessSessions) {
	if len(hs) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nnot in these sums, sessions with agent events but no tokens per event:")
	for _, h := range hs {
		why := ""
		switch h.Harness {
		case "crush":
			why = " (Crush keeps no tokens per event; show names its cost and the last step's tokens)"
		case "vibe":
			why = " (Vibe keeps no tokens per event; show names the sums of the session)"
		}
		_, _ = fmt.Fprintf(w, "  %s: %d sessions%s\n", h.Harness, h.Sessions, why)
	}
}

// tokenCount formats a token count compactly: exact below 1000, else one
// decimal with K, M or G.
func tokenCount(n int64) string {
	switch {
	case n < 1000:
		return strconv.FormatInt(n, 10)
	case n < 1_000_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	case n < 1_000_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	default:
		return fmt.Sprintf("%.1fG", float64(n)/1e9)
	}
}

// hostCell is the host line of status: the configured host and what the
// archive recorded (ops.HostCell).
func hostCell(host string, a store.Archive) string {
	v, note, _ := ops.HostCell(host, a)
	return v + "  " + note
}

// nonNilHosts is hs, an empty list for nil (JSON arrays are always there).
func nonNilHosts(hs []store.PoolHost) []store.PoolHost {
	if hs == nil {
		return []store.PoolHost{}
	}
	return hs
}

// syncRows are the status rows of the live sync: one per push target and
// one per host that delivers to this archive; none without the live sync.
func syncRows(si ops.SyncInfo, now time.Time, loc *time.Location) [][]string {
	var rows [][]string
	for _, p := range si.Pushes {
		last := "never"
		if !p.LastPush.IsZero() {
			last = localTime(p.LastPush, loc) + "  (" + age(now, p.LastPush) + ")"
		}
		cell := p.Target + "  last " + last
		if n := p.Backlog.Total(); n > 0 {
			cell += fmt.Sprintf(", backlog %d rows", n)
		} else {
			cell += ", no backlog"
		}
		if p.Failures > 0 {
			cell += fmt.Sprintf(", %d failed attempts: %s", p.Failures, p.LastError)
		}
		rows = append(rows, []string{"push", cell})
	}
	for _, h := range si.Hosts {
		cell := fmt.Sprintf("%s  seen %s, %d deliveries, %d events", h.Host, age(now, h.LastSeen), h.Deliveries, h.Events)
		if h.Conflicts > 0 {
			cell += fmt.Sprintf(", %d conflicts", h.Conflicts)
		}
		if h.ClockSkew != nil {
			cell += ", clock " + h.ClockSkew.Round(time.Second).String()
		}
		rows = append(rows, []string{"pool host", cell})
	}
	return rows
}
