package store

// Changesets for the live sync of an agent pool (#369, #433).
//
// A pool host keeps its local archive; the hooks write there as always, so
// the local archive is the buffer while the central archive is out of
// reach. Export reads what is new since the last acknowledged delivery
// (SyncState) as a Changeset of rows, Import writes a changeset into the
// central archive in one transaction. Rows travel as stored: text and raw
// are redacted by the host already, raw stays a compressed frame, blobs
// keep their stored encoding and are checked against their hash on
// import. Import is idempotent (IDs, ON CONFLICT DO NOTHING, memory
// versions by content), so a changeset delivered twice after a lost
// acknowledgement changes nothing; the sender advances its SyncState only
// after the central archive acknowledged (SyncState.Commit).
//
// Blobs are matched before they travel (have/need): Export lists every
// blob a changeset references without its data, the receiver answers with
// the hashes it lacks (MissingBlobs), and FillBlobs loads only those.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/model"
)

// ErrChangesetTooNew means a changeset comes from a newer schema than the
// receiving archive has: the central archive is updated first.
var ErrChangesetTooNew = errors.New("store: changeset has a newer schema than this archive; update the central archive first")

// ErrSyncNeedsRevision means the archive is older than the change
// counter (schema v12) the sync follows.
var ErrSyncNeedsRevision = fmt.Errorf("store: the live sync needs schema v%d or later; run `total-recall migrate`", RevisionVersion)

// SyncState is what a sender has delivered to one central archive and
// the central archive acknowledged. New rows travel by seq (Events, Meta,
// Memory: the highest delivered); rows that changed after they were
// delivered (reindex --actors, --rewrite-raw, a renamed session) travel by
// the change counter: Rev is the revision up to which every change is
// delivered. Pass is the delivery of changes in progress.
type SyncState struct {
	Events int64     `json:"events"`
	Meta   int64     `json:"meta"`
	Memory int64     `json:"memory"`
	Rev    int64     `json:"rev"`
	Pass   *SyncPass `json:"pass,omitempty"`
}

// SyncPass is a delivery of changes in progress: it covers the changes up
// to the revision Rev it started at, of the rows delivered before it
// started (seq up to Events and Meta), in the order of changed_rev and seq
// from the cursors on. Changes after Rev wait for the next pass.
type SyncPass struct {
	Rev      int64 `json:"rev"`
	Events   int64 `json:"events"`
	Meta     int64 `json:"meta"`
	EventRev int64 `json:"event_rev"`
	EventSeq int64 `json:"event_seq"`
	MetaRev  int64 `json:"meta_rev"`
	MetaSeq  int64 `json:"meta_seq"`
}

// Equal reports whether two states are the same position.
func (st SyncState) Equal(o SyncState) bool {
	if (st.Pass == nil) != (o.Pass == nil) || st.Pass != nil && *st.Pass != *o.Pass {
		return false
	}
	return st.Events == o.Events && st.Meta == o.Meta && st.Memory == o.Memory && st.Rev == o.Rev
}

// Done reports whether an export from st found nothing to deliver and
// nothing to advance: the sender is up to date. An empty changeset that
// is not Done only moves the state (a pass ended): the sender commits it
// without sending and exports again.
func (cs Changeset) Done(st SyncState) bool { return cs.Empty() && cs.Next.Equal(st) }

// Commit advances the state past an acknowledged changeset.
func (st *SyncState) Commit(cs Changeset) { *st = cs.Next }

// Changeset is one delivery: rows of the sender's archive, as stored.
type Changeset struct {
	// Schema is the sender's schema version; an archive refuses a newer
	// one (it might not read the rows, e.g. a raw frame with a dictionary
	// it does not know).
	Schema   int           `json:"schema"`
	Sessions []SyncSession `json:"sessions,omitempty"`
	Events   []SyncEvent   `json:"events,omitempty"`
	Meta     []SyncMeta    `json:"meta,omitempty"`
	Memory   []SyncMemory  `json:"memory,omitempty"`
	// MemoryProjects are the memory projects whose tenant changed (schema
	// v18); their files and versions travel in Memory.
	MemoryProjects []SyncMemoryProject `json:"memory_projects,omitempty"`
	Dirs           []SyncDir           `json:"dirs,omitempty"`
	// Blobs are the blobs the rows reference; Data is empty until
	// FillBlobs loaded it for the ones the receiver lacks.
	Blobs []SyncBlob `json:"blobs,omitempty"`
	// Next is the sender's state once the changeset is acknowledged; it
	// stays with the sender.
	Next SyncState `json:"-"`
}

// Empty reports whether the changeset carries no rows. An empty
// changeset may still advance the state (Next): the sender commits it
// without sending.
func (cs Changeset) Empty() bool {
	return len(cs.Sessions) == 0 && len(cs.Events) == 0 && len(cs.Meta) == 0 && len(cs.Memory) == 0 && len(cs.MemoryProjects) == 0
}

// BlobHashes returns the hashes of the blobs the changeset references.
func (cs Changeset) BlobHashes() []string {
	out := make([]string, len(cs.Blobs))
	for i, b := range cs.Blobs {
		out[i] = b.SHA256
	}
	return out
}

// SyncSession is a sessions row. Times are stored text (UTC).
type SyncSession struct {
	ID             string `json:"id"`
	Harness        string `json:"harness"`
	HarnessVersion string `json:"harness_version,omitempty"`
	NativeID       string `json:"native_id,omitempty"`
	ParentID       string `json:"parent_id,omitempty"`
	Name           string `json:"name,omitempty"`
	AITitle        string `json:"ai_title,omitempty"`
	AgentName      string `json:"agent_name,omitempty"`
	Cwd            string `json:"cwd,omitempty"`
	GitRoot        string `json:"git_root,omitempty"`
	GitRemoteURL   string `json:"git_remote_url,omitempty"`
	GitBranch      string `json:"git_branch,omitempty"`
	Model          string `json:"model,omitempty"`
	StartedAt      string `json:"started_at,omitempty"`
	EndedAt        string `json:"ended_at,omitempty"`
	ContinuedIn    string `json:"continued_in,omitempty"`
	AccountID      string `json:"account_id,omitempty"`
	OrganizationID string `json:"organization_id,omitempty"`
	// The tenant as the host assigned it; the receiver takes it as it is
	// (it never assigns a received session itself). All empty: none yet,
	// or a host from before tenants.
	Tenant           string   `json:"tenant,omitempty"`
	TenantSource     string   `json:"tenant_source,omitempty"`
	TenantReview     string   `json:"tenant_review,omitempty"`
	TenantCandidates []string `json:"tenant_candidates,omitempty"`
}

func syncSession(m model.Session) SyncSession {
	t := func(v time.Time) string {
		if v.IsZero() {
			return ""
		}
		return v.UTC().Format(TimeFormat)
	}
	return SyncSession{ID: m.ID, Harness: m.Harness, HarnessVersion: m.HarnessVersion, NativeID: m.NativeID,
		ParentID: m.ParentID, Name: m.Name, AITitle: m.AITitle, AgentName: m.AgentName, Cwd: m.Cwd,
		GitRoot: m.GitRoot, GitRemoteURL: m.GitRemoteURL, GitBranch: m.GitBranch, Model: m.Model,
		StartedAt: t(m.StartedAt), EndedAt: t(m.EndedAt), ContinuedIn: m.ContinuedIn,
		AccountID: m.AccountID, OrganizationID: m.OrganizationID}
}

func (s SyncSession) model() model.Session {
	t := func(v string) time.Time {
		return parseTime(sql.NullString{String: v, Valid: v != ""})
	}
	return model.Session{ID: s.ID, Harness: s.Harness, HarnessVersion: s.HarnessVersion, NativeID: s.NativeID,
		ParentID: s.ParentID, Name: s.Name, AITitle: s.AITitle, AgentName: s.AgentName, Cwd: s.Cwd,
		GitRoot: s.GitRoot, GitRemoteURL: s.GitRemoteURL, GitBranch: s.GitBranch, Model: s.Model,
		StartedAt: t(s.StartedAt), EndedAt: t(s.EndedAt), ContinuedIn: s.ContinuedIn,
		AccountID: s.AccountID, OrganizationID: s.OrganizationID}
}

// SyncEvent is an events row with its blob links. ts_local is not sent:
// the receiver computes it in its own time zone.
type SyncEvent struct {
	ID               string   `json:"id"`
	SessionID        string   `json:"session_id"`
	TS               string   `json:"ts"`
	Kind             string   `json:"kind"`
	Role             *string  `json:"role,omitempty"`
	Actor            *string  `json:"actor,omitempty"`
	InputKind        *string  `json:"input_kind,omitempty"`
	Text             *string  `json:"text,omitempty"`
	ToolName         *string  `json:"tool_name,omitempty"`
	Model            *string  `json:"model,omitempty"`
	TokensIn         *int64   `json:"tokens_in,omitempty"`
	TokensOut        *int64   `json:"tokens_out,omitempty"`
	TokensCacheRead  *int64   `json:"tokens_cache_read,omitempty"`
	TokensCacheWrite *int64   `json:"tokens_cache_write,omitempty"`
	SourcePath       string   `json:"source_path,omitempty"`
	SourceOffset     *int64   `json:"source_offset,omitempty"`
	Raw              []byte   `json:"raw,omitempty"`
	RawTruncated     int64    `json:"raw_truncated,omitempty"`
	Blobs            []string `json:"blobs,omitempty"` // sha256 by position
	// Changed marks a row delivered before that changed since: the
	// receiver updates it in place.
	Changed bool `json:"changed,omitempty"`
}

// SyncMeta is a session_meta row with its blob links.
type SyncMeta struct {
	ID           string   `json:"id"`
	SessionID    string   `json:"session_id"`
	TS           *string  `json:"ts,omitempty"`
	Type         string   `json:"type"`
	SourcePath   string   `json:"source_path,omitempty"`
	SourceOffset *int64   `json:"source_offset,omitempty"`
	Raw          []byte   `json:"raw"`
	Blobs        []string `json:"blobs,omitempty"`
	// Changed: see SyncEvent.Changed.
	Changed bool `json:"changed,omitempty"`
}

// SyncMemory is a memory_versions row with its project and file: the
// version (content or deletion) and the file's state on disk on the
// sender (Size, MTime) when the version is the file's current one.
type SyncMemory struct {
	Harness string `json:"harness"`
	Key     string `json:"key"`
	// Root is the projects dir of the memory on the sending host (schema
	// v15: the same key in two roots is two projects); absent from a
	// sender before v1.17.0.
	Root       string  `json:"root,omitempty"`
	Cwd        string  `json:"cwd,omitempty"`
	Path       string  `json:"path"`
	TS         string  `json:"ts"`
	ObservedAt string  `json:"observed_at"`
	SHA256     *string `json:"sha256,omitempty"` // nil = deletion
	Bytes      int64   `json:"bytes"`
	Size       int64   `json:"size"`
	MTime      string  `json:"mtime,omitempty"`
}

// SyncMemoryProject is the tenant of a memory_projects row as the host
// assigned it, the project named like in SyncMemory. The receiver takes it
// as it is, all empty included (the host took the tenant back).
type SyncMemoryProject struct {
	Harness          string   `json:"harness"`
	Key              string   `json:"key"`
	Root             string   `json:"root,omitempty"`
	Tenant           string   `json:"tenant,omitempty"`
	TenantSource     string   `json:"tenant_source,omitempty"`
	TenantReview     string   `json:"tenant_review,omitempty"`
	TenantCandidates []string `json:"tenant_candidates,omitempty"`
}

// SyncDir is a dirs row: the git info of a working directory.
type SyncDir struct {
	Cwd          string `json:"cwd"`
	GitRoot      string `json:"git_root,omitempty"`
	GitRemoteURL string `json:"git_remote_url,omitempty"`
	ResolvedAt   string `json:"resolved_at,omitempty"`
}

// SyncBlob is a blobs row in its stored form; Data is nil while the
// receiver has not asked for it (see FillBlobs).
type SyncBlob struct {
	SHA256    string `json:"sha256"`
	MediaType string `json:"media_type"`
	Bytes     int64  `json:"bytes"`
	Encoding  string `json:"encoding,omitempty"`
	Data      []byte `json:"data,omitempty"`
	// Filled marks a blob whose Data was loaded (empty data is a valid
	// blob).
	Filled bool `json:"filled,omitempty"`
}

// ImportResult counts what Import changed.
type ImportResult struct {
	Sessions int `json:"sessions"` // sessions new to the archive
	Events   int `json:"events"`   // events inserted
	Meta     int `json:"meta"`     // meta records inserted
	Memory   int `json:"memory"`   // memory versions inserted
	Blobs    int `json:"blobs"`    // blobs new to the archive
	// Renamed are events and meta records whose ID the archive already
	// holds for another session (an ID without a native ID of the
	// harness, made from path and offset, on two hosts); they are stored
	// as "<id>@<host>".
	Renamed int `json:"renamed"`
	// Conflicts are sessions the archive already holds from another host
	// (or ingested itself): the same session ID on two hosts, a cloned
	// machine or a shared home. Their rows are not written.
	Conflicts int `json:"conflicts,omitempty"`
	// Updated are events and meta records delivered before that changed
	// on the host and were updated in place.
	Updated int `json:"updated,omitempty"`
	// From and To are the earliest and the latest time of the events
	// inserted or updated (UTC, stored format); empty when none was.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Redacted counts events and meta records the central rules changed
	// (ImportOptions.Redact), BlobsRefused the binary blobs left out
	// (ImportOptions.RefuseBinary).
	Redacted     int `json:"redacted,omitempty"`
	BlobsRefused int `json:"blobs_refused,omitempty"`
}

// Add sums o into r.
func (r *ImportResult) Add(o ImportResult) {
	r.Sessions += o.Sessions
	r.Events += o.Events
	r.Meta += o.Meta
	r.Memory += o.Memory
	r.Blobs += o.Blobs
	r.Renamed += o.Renamed
	r.Updated += o.Updated
	r.Conflicts += o.Conflicts
	r.Redacted += o.Redacted
	r.BlobsRefused += o.BlobsRefused
	if o.From != "" && (r.From == "" || o.From < r.From) {
		r.From = o.From
	}
	if o.To > r.To {
		r.To = o.To
	}
}

// syncQuerier is what Export reads through: the read transaction.
type syncQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

const syncEventCols = `e.seq, e.changed_rev, e.id, e.session_id, e.ts, e.kind, e.role, e.actor, e.input_kind, e.text, e.tool_name, e.model,
	e.tokens_in, e.tokens_out, e.tokens_cache_read, e.tokens_cache_write, src.path, e.source_offset, e.raw, e.raw_truncated
	FROM events e LEFT JOIN sources src ON src.id = e.source_id`

const syncMetaCols = `m.seq, m.changed_rev, m.id, m.session_id, m.ts, m.type, src.path, m.source_offset, m.raw
	FROM session_meta m LEFT JOIN sources src ON src.id = m.source_id`

// Export returns what is new and what changed since st, read in one
// snapshot of the archive: at most limit new events, meta records and
// memory versions (seq order) and limit changed events and meta records
// (order of changed_rev and seq; 0 = all); the sessions the rows belong
// to, and, once every change of the pass is in, the sessions that changed;
// the dirs of the working directories they name; and the blobs the rows
// reference, without data (see FillBlobs). cs.Next is the state after the
// receiver acknowledged; st is not changed. Needs schema v12 (the change
// counter). Deletions are not delivered: the central archive keeps what it
// received.
func (s *Store) Export(ctx context.Context, st SyncState, limit int) (Changeset, error) {
	cs := Changeset{Schema: s.Version()}
	if s.Version() < RevisionVersion {
		return cs, ErrSyncNeedsRevision
	}
	tx, err := s.db().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return cs, fmt.Errorf("store: export: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var rev int64
	if err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM archive_meta WHERE key = 'revision'`).Scan(&rev); err != nil {
		return cs, fmt.Errorf("store: export: revision: %w", err)
	}
	next := st
	// The cursors start after every row of revision st.Rev.
	pass := SyncPass{Rev: rev, Events: st.Events, Meta: st.Meta, EventRev: st.Rev, EventSeq: math.MaxInt64, MetaRev: st.Rev, MetaSeq: math.MaxInt64}
	if st.Pass != nil {
		pass = *st.Pass
	}
	lim, full := "", func(n int) bool { return false }
	if limit > 0 {
		lim = fmt.Sprintf(" LIMIT %d", limit)
		full = func(n int) bool { return n >= limit }
	}
	need := map[string]bool{}   // sessions the rows belong to
	hashes := map[string]bool{} // blobs the rows reference
	cwds := map[string]bool{}
	complete := true

	events := func(q string, changed bool, args ...any) (n int, lastRev, lastSeq int64, err error) {
		rows, err := tx.QueryContext(ctx, "SELECT "+syncEventCols+" "+q+lim, args...)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("store: export events: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var e SyncEvent
			var path sql.NullString
			var crev sql.NullInt64
			if err := rows.Scan(&lastSeq, &crev, &e.ID, &e.SessionID, &e.TS, &e.Kind, &e.Role, &e.Actor, &e.InputKind, &e.Text, &e.ToolName, &e.Model,
				&e.TokensIn, &e.TokensOut, &e.TokensCacheRead, &e.TokensCacheWrite, &path, &e.SourceOffset, &e.Raw, &e.RawTruncated); err != nil {
				return 0, 0, 0, fmt.Errorf("store: export events: %w", err)
			}
			e.SourcePath, e.Changed, lastRev = path.String, changed, crev.Int64
			cs.Events = append(cs.Events, e)
			need[e.SessionID] = true
			n++
		}
		return n, lastRev, lastSeq, rows.Err()
	}
	meta := func(q string, changed bool, args ...any) (n int, lastRev, lastSeq int64, err error) {
		rows, err := tx.QueryContext(ctx, "SELECT "+syncMetaCols+" "+q+lim, args...)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("store: export meta: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var m SyncMeta
			var path sql.NullString
			var crev sql.NullInt64
			if err := rows.Scan(&lastSeq, &crev, &m.ID, &m.SessionID, &m.TS, &m.Type, &path, &m.SourceOffset, &m.Raw); err != nil {
				return 0, 0, 0, fmt.Errorf("store: export meta: %w", err)
			}
			m.SourcePath, m.Changed, lastRev = path.String, changed, crev.Int64
			cs.Meta = append(cs.Meta, m)
			need[m.SessionID] = true
			n++
		}
		return n, lastRev, lastSeq, rows.Err()
	}

	// New rows.
	n, _, last, err := events("WHERE e.seq > ? ORDER BY e.seq", false, st.Events)
	if err != nil {
		return cs, err
	}
	if n > 0 {
		next.Events = last
	}
	complete = complete && !full(n)
	n, _, last, err = meta("WHERE m.seq > ? ORDER BY m.seq", false, st.Meta)
	if err != nil {
		return cs, err
	}
	if n > 0 {
		next.Meta = last
	}
	complete = complete && !full(n)

	// Changed rows: delivered before the pass, changed up to its revision.
	const changedAfter = ` <= ? AND %[1]s.changed_rev <= ? AND (%[1]s.changed_rev > ? OR (%[1]s.changed_rev = ? AND %[1]s.seq > ?)) ORDER BY %[1]s.changed_rev, %[1]s.seq`
	n, lr, ls, err := events(fmt.Sprintf("WHERE e.seq"+changedAfter, "e"), true, pass.Events, pass.Rev, pass.EventRev, pass.EventRev, pass.EventSeq)
	if err != nil {
		return cs, err
	}
	if n > 0 {
		pass.EventRev, pass.EventSeq = lr, ls
	}
	complete = complete && !full(n)
	n, lr, ls, err = meta(fmt.Sprintf("WHERE m.seq"+changedAfter, "m"), true, pass.Meta, pass.Rev, pass.MetaRev, pass.MetaRev, pass.MetaSeq)
	if err != nil {
		return cs, err
	}
	if n > 0 {
		pass.MetaRev, pass.MetaSeq = lr, ls
	}
	complete = complete && !full(n)

	if err := exportLinks(ctx, tx, cs, hashes); err != nil {
		return cs, err
	}

	rows, err := tx.QueryContext(ctx, `SELECT v.seq, p.harness, p.key, p.root, COALESCE(p.cwd, ''), f.path, v.ts, v.observed_at, v.sha256, v.bytes,
		f.size, COALESCE(f.mtime, ''), f.sha256 IS v.sha256
		FROM memory_versions v JOIN memory_files f ON f.id = v.file_id JOIN memory_projects p ON p.id = f.project_id
		WHERE v.seq > ? ORDER BY v.seq`+lim, st.Memory)
	if err != nil {
		return cs, fmt.Errorf("store: export memory: %w", err)
	}
	n = 0
	for rows.Next() {
		var m SyncMemory
		var current bool
		if err := rows.Scan(&next.Memory, &m.Harness, &m.Key, &m.Root, &m.Cwd, &m.Path, &m.TS, &m.ObservedAt, &m.SHA256, &m.Bytes,
			&m.Size, &m.MTime, &current); err != nil {
			_ = rows.Close()
			return cs, fmt.Errorf("store: export memory: %w", err)
		}
		if !current {
			m.Size, m.MTime = 0, ""
		}
		if m.SHA256 != nil {
			hashes[*m.SHA256] = true
		}
		if m.Cwd != "" {
			cwds[m.Cwd] = true
		}
		cs.Memory = append(cs.Memory, m)
		n++
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return cs, fmt.Errorf("store: export memory: %w", err)
	}
	complete = complete && !full(n)

	// Memory projects that changed in the pass, once their memory is in:
	// the receiver has the rows then.
	if complete && s.Version() >= MemoryTenantVersion {
		if cs.MemoryProjects, err = exportMemoryProjects(ctx, tx, st.Rev, pass.Rev); err != nil {
			return cs, err
		}
	}

	// Sessions: the ones the rows belong to; at the end of the pass also
	// the ones that changed in it (on the first delivery every session,
	// also those unchanged since before the counter).
	cond, args := "", []any{}
	if complete {
		cond = " OR (changed_rev > ? AND changed_rev <= ?)"
		args = append(args, st.Rev, pass.Rev)
		if st.Rev == 0 {
			cond += " OR changed_rev IS NULL"
		}
	}
	ids := sortedKeys(need)
	if len(ids) > 0 {
		cond += " OR id IN (SELECT value FROM json_each(?))"
		b, _ := jsonStrings(ids)
		args = append(args, b)
	}
	if cond != "" {
		rows, err = tx.QueryContext(ctx, "SELECT "+sessionCols+", tenant, tenant_source, tenant_review, tenant_candidates FROM sessions WHERE "+strings.TrimPrefix(cond, " OR ")+" ORDER BY id", args...)
		if err != nil {
			return cs, fmt.Errorf("store: export sessions: %w", err)
		}
		for rows.Next() {
			var tn, tsrc, trev, tcand sql.NullString
			m, err := scanSession(rows, &tn, &tsrc, &trev, &tcand)
			if err != nil {
				_ = rows.Close()
				return cs, fmt.Errorf("store: export sessions: %w", err)
			}
			ss := syncSession(m)
			ss.Tenant, ss.TenantSource, ss.TenantReview = tn.String, tsrc.String, trev.String
			if tcand.String != "" {
				if err := json.Unmarshal([]byte(tcand.String), &ss.TenantCandidates); err != nil {
					_ = rows.Close()
					return cs, fmt.Errorf("store: export session %s: tenant candidates: %w", m.ID, err)
				}
			}
			cs.Sessions = append(cs.Sessions, ss)
			if ss.Cwd != "" {
				cwds[ss.Cwd] = true
			}
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return cs, fmt.Errorf("store: export sessions: %w", err)
		}
	}

	for _, c := range sortedKeys(cwds) {
		var d SyncDir
		var root, url, at sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT cwd, git_root, git_remote_url, resolved_at FROM dirs WHERE cwd = ?`, c).Scan(&d.Cwd, &root, &url, &at)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return cs, fmt.Errorf("store: export dir %s: %w", c, err)
		}
		d.GitRoot, d.GitRemoteURL, d.ResolvedAt = root.String, url.String, at.String
		cs.Dirs = append(cs.Dirs, d)
	}

	for _, h := range sortedKeys(hashes) {
		var b SyncBlob
		err := tx.QueryRowContext(ctx, `SELECT sha256, media_type, bytes, encoding FROM blobs WHERE sha256 = ?`, h).
			Scan(&b.SHA256, &b.MediaType, &b.Bytes, &b.Encoding)
		if errors.Is(err, sql.ErrNoRows) {
			continue // a link without data cannot happen; a memory version of a lost blob is sent without it
		}
		if err != nil {
			return cs, fmt.Errorf("store: export blob %s: %w", h, err)
		}
		cs.Blobs = append(cs.Blobs, b)
	}

	if complete {
		next.Rev, next.Pass = pass.Rev, nil
	} else {
		next.Pass = &pass
	}
	cs.Next = next
	return cs, nil
}

func jsonStrings(v []string) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// exportLinks fills the blob links of the events and meta records of cs
// and adds their hashes to hashes.
func exportLinks(ctx context.Context, q syncQuerier, cs Changeset, hashes map[string]bool) error {
	for _, l := range []struct {
		table, col string
		ids        []string
		set        func(i int, h []string)
	}{
		{"event_blobs", "event_id", rowIDs(cs.Events, func(e SyncEvent) string { return e.ID }), func(i int, h []string) { cs.Events[i].Blobs = h }},
		{"meta_blobs", "meta_id", rowIDs(cs.Meta, func(m SyncMeta) string { return m.ID }), func(i int, h []string) { cs.Meta[i].Blobs = h }},
	} {
		if len(l.ids) == 0 {
			continue
		}
		stmt, err := q.PrepareContext(ctx, "SELECT sha256 FROM "+l.table+" WHERE "+l.col+" = ? ORDER BY position")
		if err != nil {
			return fmt.Errorf("store: export %s: %w", l.table, err)
		}
		for i, id := range l.ids {
			rows, err := stmt.QueryContext(ctx, id)
			if err != nil {
				_ = stmt.Close()
				return fmt.Errorf("store: export %s: %w", l.table, err)
			}
			var hs []string
			for rows.Next() {
				var h string
				if err := rows.Scan(&h); err != nil {
					_ = rows.Close()
					_ = stmt.Close()
					return fmt.Errorf("store: export %s: %w", l.table, err)
				}
				hs = append(hs, h)
				hashes[h] = true
			}
			_ = rows.Close()
			if err := rows.Err(); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("store: export %s: %w", l.table, err)
			}
			l.set(i, hs)
		}
		_ = stmt.Close()
	}
	return nil
}

func rowIDs[T any](rows []T, id func(T) string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = id(r)
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FillBlobs loads the stored data of the blobs of cs whose hash is in
// need (nil = all).
func (s *Store) FillBlobs(ctx context.Context, cs *Changeset, need []string) error {
	want := map[string]bool{}
	for _, h := range need {
		want[h] = true
	}
	for i := range cs.Blobs {
		b := &cs.Blobs[i]
		if need != nil && !want[b.SHA256] {
			continue
		}
		if err := s.db().QueryRowContext(ctx, `SELECT data FROM blobs WHERE sha256 = ?`, b.SHA256).Scan(&b.Data); err != nil {
			return fmt.Errorf("store: blob %s: %w", b.SHA256, err)
		}
		b.Filled = true
	}
	return nil
}

// MissingBlobs returns the hashes of hashes the archive does not hold, in
// the given order.
func (s *Store) MissingBlobs(ctx context.Context, hashes []string) ([]string, error) {
	stmt, err := s.db().PrepareContext(ctx, `SELECT 1 FROM blobs WHERE sha256 = ?`)
	if err != nil {
		return nil, fmt.Errorf("store: missing blobs: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	out := []string{}
	for _, h := range hashes {
		var one int
		err := stmt.QueryRowContext(ctx, h).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			out = append(out, h)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("store: missing blobs: %w", err)
		}
	}
	return out, nil
}

// ValidHost reports whether name can be the host of a delivery: the
// rule of the config key host, 1 to 63 letters, digits, '.', '_' or '-',
// starting with a letter or digit.
func ValidHost(name string) bool { return hostPattern.MatchString(name) }

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// Import writes a changeset delivered by host into this archive in one
// transaction. Session rows replace the stored ones (the host's row is
// authoritative for its sessions); events, meta records and memory
// versions that exist already are skipped; an event or meta record whose
// ID the archive holds for another session is stored as "<id>@<host>".
// ts_local is computed in this archive's time zone. A blob with data is
// checked against its hash and size; a link to a blob the archive neither
// holds nor received is an error (the sender has to send it, see
// MissingBlobs).
func (s *Store) Import(ctx context.Context, host string, cs Changeset) (ImportResult, error) {
	return s.ImportWith(ctx, host, cs, ImportOptions{})
}

// Redactor masks secrets in text and in a JSON line (redact.Redactor).
type Redactor interface {
	Text(s string) string
	JSON(line string) (string, error)
}

// ImportOptions are the central archive's own rules for a delivery.
type ImportOptions struct {
	// Redact applies the central archive's redaction rules on top of the
	// host's: to the text and the raw line of every event and to the raw
	// line of every meta record (not to blobs).
	Redact Redactor
	// RefuseBinary leaves out blobs that cannot be redacted (BinaryBlob):
	// their data is not stored and not linked; the reference in the raw
	// line stays, as with ingest.store_blobs = false on a host.
	RefuseBinary bool
}

// BinaryBlob reports whether blobs of mediaType are binary data that no
// redaction can mask: everything but text/* and application/json.
func BinaryBlob(mediaType string) bool {
	return !strings.HasPrefix(mediaType, "text/") && mediaType != "application/json"
}

// redactRaw applies r to a stored raw line; changed is false when the
// rules left it as it was.
func redactRaw(r Redactor, raw []byte) (out []byte, changed bool, err error) {
	if len(raw) == 0 {
		return raw, false, nil
	}
	line, err := rawText(raw)
	if err != nil {
		return nil, false, err
	}
	red, err := r.JSON(line)
	if err != nil {
		red = r.Text(line) // not JSON: mask it as text
	}
	if red == line {
		return raw, false, nil
	}
	return rawBlob(red), true, nil
}

// ImportWith is Import with the central archive's own rules.
func (s *Store) ImportWith(ctx context.Context, host string, cs Changeset, opts ImportOptions) (ImportResult, error) {
	var res ImportResult
	if s.readOnly {
		return res, fmt.Errorf("store: read-only")
	}
	if !ValidHost(host) {
		return res, fmt.Errorf("store: import: invalid host name %q", host)
	}
	if cs.Schema > s.Version() {
		return res, fmt.Errorf("%w (changeset v%d, archive v%d)", ErrChangesetTooNew, cs.Schema, s.Version())
	}
	tx, err := s.db().BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	refused := map[string]bool{}
	for _, b := range cs.Blobs {
		if opts.RefuseBinary && BinaryBlob(b.MediaType) {
			refused[b.SHA256] = true
			if b.Filled {
				res.BlobsRefused++
			}
			continue
		}
		if !b.Filled {
			continue
		}
		data, err := decodeBlob(b.Encoding, b.Data)
		if err != nil {
			return res, fmt.Errorf("store: import blob %s: %w", b.SHA256, err)
		}
		if h := blobref.Hash(data); h != b.SHA256 || int64(len(data)) != b.Bytes {
			return res, fmt.Errorf("store: import blob %s: data does not match its hash or size", b.SHA256)
		}
		stored := b.Data
		if stored == nil {
			stored = []byte{}
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO blobs (sha256, media_type, bytes, encoding, data) VALUES (?, ?, ?, ?, ?) ON CONFLICT(sha256) DO NOTHING`,
			b.SHA256, b.MediaType, b.Bytes, b.Encoding, stored)
		if err != nil {
			return res, fmt.Errorf("store: import blob %s: %w", b.SHA256, err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Blobs++
		}
	}
	has, err := tx.PrepareContext(ctx, `SELECT 1 FROM blobs WHERE sha256 = ?`)
	if err != nil {
		return res, fmt.Errorf("store: prepare: %w", err)
	}
	defer func() { _ = has.Close() }()
	checkBlob := func(h string) error {
		var one int
		if err := has.QueryRowContext(ctx, h).Scan(&one); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("store: import: blob %s is referenced but neither held nor sent", h)
			}
			return fmt.Errorf("store: import: blob %s: %w", h, err)
		}
		return nil
	}

	// A session belongs to the host that delivered it first (sessions.host;
	// '' = ingested on this machine). A delivery of another host's session
	// is a conflict: none of its rows are written.
	conflict := map[string]bool{}
	owner := func(id string) (string, bool, error) {
		var h string
		err := tx.QueryRowContext(ctx, "SELECT host FROM sessions WHERE id = ?", id).Scan(&h)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("store: import session %s: %w", id, err)
		}
		return h, true, nil
	}
	for _, ss := range cs.Sessions {
		if ss.ID == "" {
			return res, fmt.Errorf("store: import: session without ID")
		}
		h, exists, err := owner(ss.ID)
		if err != nil {
			return res, err
		}
		if exists && h != host {
			if !conflict[ss.ID] {
				conflict[ss.ID] = true
				res.Conflicts++
			}
			continue
		}
		if !exists {
			res.Sessions++
		}
		if err := putSession(ctx, tx, ss.model()); err != nil {
			return res, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET host = ? WHERE id = ? AND host <> ?", host, ss.ID, host); err != nil {
			return res, fmt.Errorf("store: import session %s: %w", ss.ID, err)
		}
		var cand any
		if len(ss.TenantCandidates) > 0 {
			b, _ := json.Marshal(ss.TenantCandidates)
			cand = string(b)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET tenant = ?, tenant_source = ?, tenant_review = ?, tenant_candidates = ? WHERE id = ?",
			nullStr(ss.Tenant), nullStr(ss.TenantSource), nullStr(ss.TenantReview), cand, ss.ID); err != nil {
			return res, fmt.Errorf("store: import session %s: tenant: %w", ss.ID, err)
		}
	}
	// writable reports whether the rows of a session can be written: it
	// creates a bare row for a session the changeset does not carry (a
	// sender always sends it; this keeps the foreign key intact for a
	// hand-made changeset) and refuses another host's session.
	writable := func(id string) (bool, error) {
		if conflict[id] {
			return false, nil
		}
		hn, n := splitID(id)
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (id, harness, native_id, host) VALUES (?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`, id, hn, nullStr(n), host); err != nil {
			return false, fmt.Errorf("store: import session %s: %w", id, err)
		}
		h, _, err := owner(id)
		if err != nil {
			return false, err
		}
		if h != host {
			conflict[id] = true
			res.Conflicts++
			return false, nil
		}
		return true, nil
	}
	for _, d := range cs.Dirs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO dirs (cwd, git_root, git_remote_url, resolved_at) VALUES (?, ?, ?, ?) ON CONFLICT(cwd) DO NOTHING`,
			d.Cwd, nullStr(d.GitRoot), nullStr(d.GitRemoteURL), nullStr(d.ResolvedAt)); err != nil {
			return res, fmt.Errorf("store: import dir %s: %w", d.Cwd, err)
		}
	}

	sources := map[string]int64{}
	srcOf := func(path, sessionID string) (any, error) {
		if path == "" {
			return nil, nil
		}
		if id, ok := sources[path]; ok {
			return id, nil
		}
		h, _ := splitID(sessionID)
		id, err := sourceID(ctx, tx, host, path, h)
		if err != nil {
			return nil, err
		}
		sources[path] = id
		return id, nil
	}
	// rowID returns the ID a row is stored under and whether the archive
	// has it: its own ID, or "<id>@<host>" when the archive holds the ID
	// for another session.
	rowID := func(table, id, sessionID string) (string, bool, error) {
		owner := func(id string) (string, bool, error) {
			var o string
			err := tx.QueryRowContext(ctx, "SELECT session_id FROM "+table+" WHERE id = ?", id).Scan(&o)
			if errors.Is(err, sql.ErrNoRows) {
				return "", false, nil
			}
			if err != nil {
				return "", false, fmt.Errorf("store: import %s %s: %w", table, id, err)
			}
			return o, true, nil
		}
		o, ok, err := owner(id)
		if err != nil || !ok || o == sessionID {
			return id, ok, err
		}
		alt := id + "@" + host
		_, ok, err = owner(alt)
		if err == nil && !ok {
			res.Renamed++
		}
		return alt, ok, err
	}
	link := func(table, col, id string, hashes []string) error {
		for i, h := range hashes {
			if refused[h] {
				continue
			}
			if err := checkBlob(h); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s (%s, position, sha256) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, table, col), id, i, h); err != nil {
				return fmt.Errorf("store: import %s of %s: %w", table, id, err)
			}
		}
		return nil
	}

	// relink replaces the blob links of a changed row.
	relink := func(table, col, id string, hashes []string) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+col+" = ?", id); err != nil {
			return fmt.Errorf("store: import %s of %s: %w", table, id, err)
		}
		return link(table, col, id, hashes)
	}
	// A changed event: the columns a host changes after the insert
	// (reindex, --rewrite-raw, backfills); only when one really differs,
	// so a repeated delivery stamps no new revision.
	upd, err := tx.PrepareContext(ctx, `UPDATE events SET actor = ?, input_kind = ?, text = ?, tool_name = ?, model = ?,
		tokens_in = ?, tokens_out = ?, tokens_cache_read = ?, tokens_cache_write = ?, raw = ?, raw_truncated = ?
		WHERE id = ? AND (actor IS NOT ? OR input_kind IS NOT ? OR text IS NOT ? OR tool_name IS NOT ? OR model IS NOT ?
			OR tokens_in IS NOT ? OR tokens_out IS NOT ? OR tokens_cache_read IS NOT ? OR tokens_cache_write IS NOT ?
			OR raw IS NOT ? OR raw_truncated IS NOT ?)`)
	if err != nil {
		return res, fmt.Errorf("store: prepare: %w", err)
	}
	defer func() { _ = upd.Close() }()
	ins, err := tx.PrepareContext(ctx, `INSERT INTO events
		(id, session_id, ts, ts_local, kind, role, actor, text, tool_name, model, tokens_in, tokens_out, tokens_cache_read, tokens_cache_write, source_id, source_offset, raw, raw_truncated, input_kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`)
	if err != nil {
		return res, fmt.Errorf("store: prepare: %w", err)
	}
	defer func() { _ = ins.Close() }()
	for _, e := range cs.Events {
		if e.ID == "" || e.SessionID == "" {
			return res, fmt.Errorf("store: import: event %q without ID or session", e.ID)
		}
		if ok, err := writable(e.SessionID); err != nil {
			return res, err
		} else if !ok {
			continue
		}
		id, exists, err := rowID("events", e.ID, e.SessionID)
		if err != nil {
			return res, err
		}
		if exists {
			if !e.Changed {
				continue
			}
			vals := []any{e.Actor, e.InputKind, e.Text, e.ToolName, e.Model, e.TokensIn, e.TokensOut, e.TokensCacheRead, e.TokensCacheWrite, e.Raw, e.RawTruncated}
			r, err := upd.ExecContext(ctx, append(append(append([]any{}, vals...), id), vals...)...)
			if err != nil {
				return res, fmt.Errorf("store: import changed event %s: %w", e.ID, err)
			}
			if n, _ := r.RowsAffected(); n > 0 {
				res.Updated++
				if res.From == "" || e.TS < res.From {
					res.From = e.TS
				}
				if e.TS > res.To {
					res.To = e.TS
				}
				if err := relink("event_blobs", "event_id", id, e.Blobs); err != nil {
					return res, err
				}
			}
			continue
		}
		var local any
		if t, err := time.Parse(time.RFC3339Nano, e.TS); err == nil {
			local = t.In(s.loc).Format(localTimeFormat)
		}
		src, err := srcOf(e.SourcePath, e.SessionID)
		if err != nil {
			return res, err
		}
		text, raw := e.Text, e.Raw
		redacted := false
		if opts.Redact != nil {
			if text != nil {
				if t := opts.Redact.Text(*text); t != *text {
					text, redacted = &t, true
				}
			}
			r, changed, err := redactRaw(opts.Redact, raw)
			if err != nil {
				return res, fmt.Errorf("store: import event %s: raw: %w", e.ID, err)
			}
			raw, redacted = r, redacted || changed
		}
		r, err := ins.ExecContext(ctx, id, e.SessionID, e.TS, local, e.Kind, e.Role, e.Actor, text, e.ToolName, e.Model,
			e.TokensIn, e.TokensOut, e.TokensCacheRead, e.TokensCacheWrite, src, e.SourceOffset, raw, e.RawTruncated, e.InputKind)
		if err != nil {
			return res, fmt.Errorf("store: import event %s: %w", e.ID, err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Events++
			if redacted {
				res.Redacted++
			}
			if res.From == "" || e.TS < res.From {
				res.From = e.TS
			}
			if e.TS > res.To {
				res.To = e.TS
			}
			if err := link("event_blobs", "event_id", id, e.Blobs); err != nil {
				return res, err
			}
		}
	}
	for _, m := range cs.Meta {
		if m.ID == "" || m.SessionID == "" {
			return res, fmt.Errorf("store: import: meta record %q without ID or session", m.ID)
		}
		if ok, err := writable(m.SessionID); err != nil {
			return res, err
		} else if !ok {
			continue
		}
		id, exists, err := rowID("session_meta", m.ID, m.SessionID)
		if err != nil {
			return res, err
		}
		if exists {
			if !m.Changed {
				continue
			}
			r, err := tx.ExecContext(ctx, `UPDATE session_meta SET raw = ? WHERE id = ? AND raw IS NOT ?`, m.Raw, id, m.Raw)
			if err != nil {
				return res, fmt.Errorf("store: import changed meta record %s: %w", m.ID, err)
			}
			if n, _ := r.RowsAffected(); n > 0 {
				res.Updated++
				if err := relink("meta_blobs", "meta_id", id, m.Blobs); err != nil {
					return res, err
				}
			}
			continue
		}
		src, err := srcOf(m.SourcePath, m.SessionID)
		if err != nil {
			return res, err
		}
		raw, redacted := m.Raw, false
		if opts.Redact != nil {
			if raw, redacted, err = redactRaw(opts.Redact, m.Raw); err != nil {
				return res, fmt.Errorf("store: import meta record %s: raw: %w", m.ID, err)
			}
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO session_meta (id, session_id, ts, type, source_id, source_offset, raw)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`, id, m.SessionID, m.TS, m.Type, src, m.SourceOffset, raw)
		if err != nil {
			return res, fmt.Errorf("store: import meta record %s: %w", m.ID, err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Meta++
			if redacted {
				res.Redacted++
			}
			if err := link("meta_blobs", "meta_id", id, m.Blobs); err != nil {
				return res, err
			}
		}
	}
	for _, m := range cs.Memory {
		if err := importMemory(ctx, tx, host, m, checkBlob, &res); err != nil {
			return res, err
		}
	}
	for _, p := range cs.MemoryProjects {
		if err := importMemoryProject(ctx, tx, host, p); err != nil {
			return res, err
		}
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("store: commit: %w", err)
	}
	return res, nil
}

// exportMemoryProjects reads the memory projects changed after revision from up to to, with their tenant.
func exportMemoryProjects(ctx context.Context, tx *sql.Tx, from, to int64) ([]SyncMemoryProject, error) {
	rows, err := tx.QueryContext(ctx, `SELECT harness, key, root, COALESCE(tenant, ''), COALESCE(tenant_source, ''), COALESCE(tenant_review, ''), COALESCE(tenant_candidates, '')
		FROM memory_projects WHERE changed_rev > ? AND changed_rev <= ? ORDER BY id`, from, to)
	if err != nil {
		return nil, fmt.Errorf("store: export memory projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SyncMemoryProject
	for rows.Next() {
		var p SyncMemoryProject
		var cand string
		if err := rows.Scan(&p.Harness, &p.Key, &p.Root, &p.Tenant, &p.TenantSource, &p.TenantReview, &cand); err != nil {
			return nil, fmt.Errorf("store: export memory projects: %w", err)
		}
		if cand != "" {
			if err := json.Unmarshal([]byte(cand), &p.TenantCandidates); err != nil {
				return nil, fmt.Errorf("store: export memory project %s:%s: tenant candidates: %w", p.Harness, p.Key, err)
			}
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: export memory projects: %w", err)
	}
	return out, nil
}

// importMemoryProject writes the tenant of a memory project of host; a
// project without delivered memory is unknown here and left out.
func importMemoryProject(ctx context.Context, tx *sql.Tx, host string, p SyncMemoryProject) error {
	if _, err := tx.ExecContext(ctx, `UPDATE memory_projects SET tenant = ?, tenant_source = ?, tenant_review = ?, tenant_candidates = ?
		WHERE host = ? AND harness = ? AND root = ? AND key = ?`,
		nullStr(p.Tenant), nullStr(p.TenantSource), nullStr(p.TenantReview), nullStr(candidatesJSON(p.TenantCandidates)), host, p.Harness, p.Root, p.Key); err != nil {
		return fmt.Errorf("store: import memory project %s:%s: tenant: %w", p.Harness, p.Key, err)
	}
	return nil
}

// importMemory applies one memory version: project and file are created
// as needed, the version is inserted unless the file has one with the
// same time, observation and content, and the file's current state and
// full-text row follow the version when it is the file's newest.
func importMemory(ctx context.Context, tx *sql.Tx, host string, m SyncMemory, checkBlob func(string) error, res *ImportResult) error {
	if m.Harness == "" || m.Key == "" {
		return fmt.Errorf("store: import: memory version without harness or key")
	}
	if err := checkMemoryPath(m.Path); err != nil {
		return err
	}
	if m.SHA256 != nil {
		if err := checkBlob(*m.SHA256); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO memory_projects (host, harness, root, key, cwd) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(host, harness, root, key) DO UPDATE SET cwd = COALESCE(excluded.cwd, memory_projects.cwd)`, host, m.Harness, m.Root, m.Key, nullStr(m.Cwd)); err != nil {
		return fmt.Errorf("store: import memory project %s:%s: %w", m.Harness, m.Key, err)
	}
	var pid int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM memory_projects WHERE host = ? AND harness = ? AND root = ? AND key = ?`, host, m.Harness, m.Root, m.Key).Scan(&pid); err != nil {
		return fmt.Errorf("store: import memory project %s:%s: %w", m.Harness, m.Key, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO memory_files (project_id, path) VALUES (?, ?) ON CONFLICT(project_id, path) DO NOTHING`, pid, m.Path); err != nil {
		return fmt.Errorf("store: import memory file %s: %w", m.Path, err)
	}
	var fid int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM memory_files WHERE project_id = ? AND path = ?`, pid, m.Path).Scan(&fid); err != nil {
		return fmt.Errorf("store: import memory file %s: %w", m.Path, err)
	}
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM memory_versions WHERE file_id = ? AND ts = ? AND observed_at = ? AND sha256 IS ?`,
		fid, m.TS, m.ObservedAt, m.SHA256).Scan(&one)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: import memory version %s: %w", m.Path, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO memory_versions (file_id, ts, observed_at, sha256, bytes) VALUES (?, ?, ?, ?, ?)`,
		fid, m.TS, m.ObservedAt, m.SHA256, m.Bytes); err != nil {
		return fmt.Errorf("store: import memory version %s: %w", m.Path, err)
	}
	res.Memory++
	// The newest version (by time, then insertion) is the file's current
	// state; an older one delivered late changes only the history.
	var newest int64
	if err := tx.QueryRowContext(ctx, `SELECT seq FROM memory_versions WHERE file_id = ? ORDER BY ts DESC, observed_at DESC, seq DESC LIMIT 1`, fid).Scan(&newest); err != nil {
		return fmt.Errorf("store: import memory version %s: %w", m.Path, err)
	}
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT max(seq) FROM memory_versions WHERE file_id = ?`, fid).Scan(&last); err != nil {
		return fmt.Errorf("store: import memory version %s: %w", m.Path, err)
	}
	if newest != last {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE memory_files SET sha256 = ?, size = ?, mtime = ? WHERE id = ?`, m.SHA256, m.Size, nullStr(m.MTime), fid); err != nil {
		return fmt.Errorf("store: import memory file %s: %w", m.Path, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_fts WHERE rowid = ?`, fid); err != nil {
		return fmt.Errorf("store: import memory index %s: %w", m.Path, err)
	}
	if m.SHA256 == nil {
		return nil
	}
	var enc string
	var data []byte
	if err := tx.QueryRowContext(ctx, `SELECT encoding, data FROM blobs WHERE sha256 = ?`, *m.SHA256).Scan(&enc, &data); err != nil {
		return fmt.Errorf("store: import memory content %s: %w", m.Path, err)
	}
	text, err := decodeBlob(enc, data)
	if err != nil {
		return fmt.Errorf("store: import memory content %s: %w", m.Path, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO memory_fts (rowid, text) VALUES (?, ?)`, fid, string(text)); err != nil {
		return fmt.Errorf("store: import memory index %s: %w", m.Path, err)
	}
	return nil
}
