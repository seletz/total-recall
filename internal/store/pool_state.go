package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// PoolVersion is the schema version from which an archive keeps the state
// of the live sync in the database (push_state, pool_hosts, sessions.host).
const PoolVersion = 13

// ErrPoolNeedsMigration means the archive is older than PoolVersion.
var ErrPoolNeedsMigration = fmt.Errorf("store: the live sync needs schema v%d; run `total-recall migrate`", PoolVersion)

// PushRecord is what a host knows about its deliveries to one target: the
// acknowledged position and the outcome of the last attempts (backoff of
// the hooks, status).
type PushRecord struct {
	Target    string    `json:"target"`
	ArchiveID string    `json:"archive_id"`
	Sync      SyncState `json:"sync"`
	// LastPush is the end of the last successful push, LastAttempt the
	// start of the last one; LastError and Failures describe the
	// unsuccessful ones since.
	LastPush    time.Time `json:"last_push,omitzero"`
	LastAttempt time.Time `json:"last_attempt,omitzero"`
	LastError   string    `json:"last_error,omitempty"`
	Failures    int       `json:"failures,omitempty"`
}

// PushState returns the record of target; ok is false when there is none.
func (s *Store) PushState(ctx context.Context, target string) (PushRecord, bool, error) {
	r := PushRecord{Target: target}
	if s.Version() < PoolVersion {
		return r, false, ErrPoolNeedsMigration
	}
	var state string
	var lastPush, lastAttempt, lastErr sql.NullString
	err := s.db().QueryRowContext(ctx, `SELECT archive_id, state, last_push, last_attempt, last_error, failures FROM push_state WHERE target = ?`, target).
		Scan(&r.ArchiveID, &state, &lastPush, &lastAttempt, &lastErr, &r.Failures)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, fmt.Errorf("store: push state: %w", err)
	}
	if err := json.Unmarshal([]byte(state), &r.Sync); err != nil {
		return r, false, fmt.Errorf("store: push state %s: %w", target, err)
	}
	r.LastPush, r.LastAttempt, r.LastError = parseTime(lastPush), parseTime(lastAttempt), lastErr.String
	return r, true, nil
}

// PushStates returns every record, by target.
func (s *Store) PushStates(ctx context.Context) ([]PushRecord, error) {
	if s.Version() < PoolVersion {
		return nil, nil
	}
	rows, err := s.db().QueryContext(ctx, `SELECT target FROM push_state ORDER BY target`)
	if err != nil {
		return nil, fmt.Errorf("store: push states: %w", err)
	}
	var targets []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			_ = rows.Close()
			return nil, err
		}
		targets = append(targets, t)
	}
	_ = rows.Close()
	out := make([]PushRecord, 0, len(targets))
	for _, t := range targets {
		r, _, err := s.PushState(ctx, t)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// SavePushState writes the record of r.Target.
func (s *Store) SavePushState(ctx context.Context, r PushRecord) error {
	if s.readOnly {
		return fmt.Errorf("store: read-only")
	}
	if s.Version() < PoolVersion {
		return ErrPoolNeedsMigration
	}
	b, err := json.Marshal(r.Sync)
	if err != nil {
		return err
	}
	_, err = s.db().ExecContext(ctx, `INSERT INTO push_state (target, archive_id, state, last_push, last_attempt, last_error, failures)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(target) DO UPDATE SET archive_id = excluded.archive_id, state = excluded.state, last_push = excluded.last_push,
			last_attempt = excluded.last_attempt, last_error = excluded.last_error, failures = excluded.failures`,
		r.Target, r.ArchiveID, string(b), formatTime(r.LastPush), formatTime(r.LastAttempt), nullStr(r.LastError), r.Failures)
	if err != nil {
		return fmt.Errorf("store: save push state: %w", err)
	}
	return nil
}

// PoolHost is what a receiver knows about one host of its pool.
type PoolHost struct {
	Host      string    `json:"host"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	// LastDelivery is the last request that wrote rows; LastSeen also
	// counts empty ones (heartbeats).
	LastDelivery time.Time `json:"last_delivery,omitzero"`
	Deliveries   int64     `json:"deliveries"`
	Events       int64     `json:"events"`
	Renamed      int64     `json:"renamed"`
	Conflicts    int64     `json:"conflicts"`
	// ClockSkew is how far the host's clock was ahead of the receiver's
	// at the last delivery that told (nil = unknown).
	ClockSkew *time.Duration `json:"-"`
}

// MarshalJSON writes ClockSkew in milliseconds.
func (h PoolHost) MarshalJSON() ([]byte, error) {
	type plain PoolHost
	var ms *int64
	if h.ClockSkew != nil {
		v := h.ClockSkew.Milliseconds()
		ms = &v
	}
	return json.Marshal(struct {
		plain
		ClockSkew *int64 `json:"clock_skew_ms,omitempty"`
	}{plain(h), ms})
}

// NoteDelivery records a request of host at at: seen now, and with rows a
// delivery with its counts; skew, when known, is the host's clock against
// the receiver's.
func (s *Store) NoteDelivery(ctx context.Context, host string, at time.Time, skew *time.Duration, res ImportResult) error {
	if s.readOnly {
		return fmt.Errorf("store: read-only")
	}
	if s.Version() < PoolVersion {
		return ErrPoolNeedsMigration
	}
	var skewMS any
	if skew != nil {
		skewMS = skew.Milliseconds()
	}
	wrote := res.Events+res.Meta+res.Memory+res.Updated+res.Sessions > 0
	var last any
	if wrote {
		last = formatTime(at)
	}
	n := 0
	if wrote {
		n = 1
	}
	_, err := s.db().ExecContext(ctx, `INSERT INTO pool_hosts (host, first_seen, last_seen, last_delivery, deliveries, events, renamed, conflicts, clock_skew_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host) DO UPDATE SET last_seen = excluded.last_seen,
			last_delivery = COALESCE(excluded.last_delivery, pool_hosts.last_delivery),
			deliveries = pool_hosts.deliveries + excluded.deliveries, events = pool_hosts.events + excluded.events,
			renamed = pool_hosts.renamed + excluded.renamed, conflicts = pool_hosts.conflicts + excluded.conflicts,
			clock_skew_ms = COALESCE(excluded.clock_skew_ms, pool_hosts.clock_skew_ms)`,
		host, formatTime(at), formatTime(at), last, n, res.Events, res.Renamed, res.Conflicts, skewMS)
	if err != nil {
		return fmt.Errorf("store: note delivery of %s: %w", host, err)
	}
	return nil
}

// PoolHosts returns what the receiver knows about each host, by name.
func (s *Store) PoolHosts(ctx context.Context) ([]PoolHost, error) {
	if s.Version() < PoolVersion {
		return nil, nil
	}
	rows, err := s.db().QueryContext(ctx, `SELECT host, first_seen, last_seen, last_delivery, deliveries, events, renamed, conflicts, clock_skew_ms
		FROM pool_hosts ORDER BY host`)
	if err != nil {
		return nil, fmt.Errorf("store: pool hosts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []PoolHost
	for rows.Next() {
		var h PoolHost
		var first, last, delivery sql.NullString
		var skew sql.NullInt64
		if err := rows.Scan(&h.Host, &first, &last, &delivery, &h.Deliveries, &h.Events, &h.Renamed, &h.Conflicts, &skew); err != nil {
			return nil, fmt.Errorf("store: pool hosts: %w", err)
		}
		h.FirstSeen, h.LastSeen, h.LastDelivery = parseTime(first), parseTime(last), parseTime(delivery)
		if skew.Valid {
			d := time.Duration(skew.Int64) * time.Millisecond
			h.ClockSkew = &d
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Backlog is what an archive holds beyond an acknowledged push position:
// new rows by seq and rows changed since (by changed_rev).
type Backlog struct {
	Events  int64 `json:"events"`
	Meta    int64 `json:"meta"`
	Memory  int64 `json:"memory"`
	Changed int64 `json:"changed"`
}

// Total is the number of rows still to deliver.
func (b Backlog) Total() int64 { return b.Events + b.Meta + b.Memory + b.Changed }

// PushBacklog counts what a push from st would still deliver: events, meta
// records and memory versions above its seq, and events and meta records
// changed after its revision (sessions are not counted).
func (s *Store) PushBacklog(ctx context.Context, st SyncState) (Backlog, error) {
	var b Backlog
	if s.Version() < RevisionVersion {
		return b, ErrSyncNeedsRevision
	}
	err := s.db().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM events WHERE seq > ?),
		(SELECT count(*) FROM session_meta WHERE seq > ?),
		(SELECT count(*) FROM memory_versions WHERE seq > ?),
		(SELECT count(*) FROM events WHERE seq <= ? AND changed_rev > ?) + (SELECT count(*) FROM session_meta WHERE seq <= ? AND changed_rev > ?)`,
		st.Events, st.Meta, st.Memory, st.Events, st.Rev, st.Meta, st.Rev).Scan(&b.Events, &b.Meta, &b.Memory, &b.Changed)
	if err != nil {
		return b, fmt.Errorf("store: push backlog: %w", err)
	}
	return b, nil
}

// Hosts returns the hosts the sessions of the archive belong to, sorted
// (see SessionFilter.Host): one for a host's own archive, several for a
// central archive of a pool.
func (s *Store) Hosts(ctx context.Context) ([]string, error) {
	rows, err := s.db().QueryContext(ctx, "SELECT DISTINCT "+s.hostExpr("s")+" AS h FROM sessions s ORDER BY h")
	if err != nil {
		return nil, fmt.Errorf("store: hosts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, fmt.Errorf("store: hosts: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
