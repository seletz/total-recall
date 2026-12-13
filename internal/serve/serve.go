// Package serve is the read-only web API of the archive (#521, #525):
// `total-recall serve` answers HTTP requests under /v1 on a Unix socket
// (default, mode 0600) or, only by configuration, on 127.0.0.1 with a
// token (#528). It opens the archive read-only and never writes; the
// hooks, ingest and maintenance keep running beside it.
//
// Every answer is JSON. An error is {"error":{"kind":…,"message":…}}
// with the status of its kind (Kind). Within /v1 fields are only added; a
// breaking change gets /v2 beside /v1.
//
// The server outlives maintenance and migrations: before each request it
// polls the archive (store.Poll), reopens it when maintenance replaced the
// file, and answers 503 with kind schema while the archive's schema is
// not the one of this binary (a migration is due, or the binary is older),
// with kind busy while a writer holds the archive longer than the busy
// timeout.
package serve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/worktime"
)

// Protocol is the version of the API, the prefix /v1 of its paths.
const Protocol = 1

// Paths of protocol v1.
const (
	HealthPath   = "/v1/health"
	TenantsPath  = "/v1/tenants"
	ChangesPath  = "/v1/changes"
	WorktimePath = "/v1/worktime"
)

// Feature names in the health answer: the endpoints beside health a
// client may use.
const (
	// FeatureTenants: /v1/tenants; only with tenants configured.
	FeatureTenants = "tenants"
	// FeatureChanges: /v1/changes; always, so a reader can still collect
	// the removes of a tenant the configuration no longer has.
	FeatureChanges = "changes"
	// FeatureWorktime: /v1/worktime; with a working-time function, whether
	// tenants are configured or not (any valid tenant name).
	FeatureWorktime = "worktime"
)

// Kind is the kind of an error, with its HTTP status (Status).
type Kind string

// The kinds of errors of protocol v1.
const (
	KindUsage         Kind = "usage"          // 400: bad query parameters
	KindUnauthorized  Kind = "unauthorized"   // 401: token missing or wrong (TCP)
	KindForbidden     Kind = "forbidden"      // 403: Host header not allowed (TCP)
	KindNotFound      Kind = "not_found"      // 404: unknown path or object
	KindMethod        Kind = "method"         // 405: only GET (and HEAD)
	KindCursorExpired Kind = "cursor_expired" // 410: the cursor cannot be continued
	KindBusy          Kind = "busy"           // 503: the archive is locked by a writer
	KindSchema        Kind = "schema"         // 503: the archive's schema is not this binary's
	KindInternal      Kind = "internal"       // 500: anything else
)

// Status returns the HTTP status of the kind.
func (k Kind) Status() int {
	switch k {
	case KindUsage:
		return http.StatusBadRequest
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindMethod:
		return http.StatusMethodNotAllowed
	case KindCursorExpired:
		return http.StatusGone
	case KindBusy, KindSchema:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// Error is an error of the API.
type Error struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

// errorf builds an *Error.
func errorf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Options configure a Server.
type Options struct {
	// Store is the archive, opened read-only (store.OpenReadOnly).
	Store *store.Store
	// Version is the version of the binary.
	Version string
	// Timezone and DayStart are the configured time zone (IANA name) and
	// day boundary ("HH:MM") the answers that count days use.
	Timezone, DayStart string
	// Tenants reports whether tenants are configured; only then does
	// health name the feature tenants (nil: never).
	Tenants func() bool
	// TenantNames returns the configured tenant names ([[tenant]] and
	// tenant in [[account]]); /v1/tenants lists them with sessions 0
	// when none carries them (nil: only the tenants with sessions).
	TenantNames func() []string
	// Account names a login (account and organization ID) as the
	// configuration does; "" without a name. nil names none: the session
	// objects show "account/organization".
	Account func(account, organization string) string
	// Projects returns the namer of projects for one request: the name
	// stats --by project uses and the name of the [[project]] rule that
	// matches ("" for none); CatalogProjects builds it. nil leaves project
	// null and project_key the repo path.
	Projects func(ctx context.Context) (func(store.ProjectRef) (name, rule string), error)
	// Location and DayStartOffset are the time zone and the day boundary
	// as offset after midnight (04:00 = 4h) /v1/worktime counts days by.
	Location       *time.Location
	DayStartOffset time.Duration
	// Worktime computes the working time of a tenant's sessions in
	// [since, until) as stats --worktime --tenant does (ops.Worktime);
	// nil: no /v1/worktime.
	Worktime func(ctx context.Context, tenant string, since, until time.Time) (worktime.Report, worktime.Settings, error)
	// ConfigHash is the hash of the configuration that shapes the
	// answers (config.APIHash), as read at the start.
	ConfigHash string
	// Logf receives one line per refused request and per internal error.
	Logf func(format string, args ...any)
}

// Server answers the API.
type Server struct {
	o Options
	// reopen serializes reopening the archive after maintenance.
	reopen sync.Mutex
}

// New returns a server for o.
func New(o Options) *Server { return &Server{o: o} }

func (s *Server) logf(format string, args ...any) {
	if s.o.Logf != nil {
		s.o.Logf(format, args...)
	}
}

// route is one endpoint: its handler returns the answer or an error.
type route struct {
	handle func(r *http.Request) (any, error)
	// archive: the handler reads the archive, so the schema must fit.
	archive bool
	// params are the query parameters the endpoint takes; any other is a
	// usage error.
	params []string
}

// Handler serves protocol v1.
func (s *Server) Handler() http.Handler {
	routes := map[string]route{
		HealthPath:   {handle: s.health, archive: true},
		TenantsPath:  {handle: s.tenants, archive: true},
		ChangesPath:  {handle: s.changes, archive: true, params: []string{"tenant", "review", "cursor", "limit"}},
		WorktimePath: {handle: s.worktime, archive: true, params: []string{"tenant", "from", "to"}},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, ok := routes[r.URL.Path]
		if !ok {
			s.fail(w, r, errorf(KindNotFound, "no endpoint %s", r.URL.Path))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			s.fail(w, r, errorf(KindMethod, "%s is not allowed, only GET", r.Method))
			return
		}
		for k := range r.URL.Query() {
			if !slices.Contains(rt.params, k) {
				s.fail(w, r, errorf(KindUsage, "unknown parameter %q for %s", k, r.URL.Path))
				return
			}
		}
		if rt.archive {
			if err := s.ready(r.Context()); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		v, err := rt.handle(r)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, r, http.StatusOK, v)
	})
}

// ready brings the archive up to date for a request: it reopens it when
// maintenance replaced the file and refuses while the schema does not fit.
func (s *Server) ready(ctx context.Context) error {
	ch, err := s.o.Store.Poll(ctx)
	if err != nil {
		return classify(err)
	}
	if ch == store.Replaced {
		s.reopen.Lock()
		// Another request may have reopened it meanwhile.
		if ch, err = s.o.Store.Poll(ctx); err == nil && ch == store.Replaced {
			err = s.o.Store.Reopen()
		}
		s.reopen.Unlock()
		if err != nil {
			return classify(err)
		}
	}
	switch v, want := s.o.Store.Version(), store.LatestSchemaVersion(); {
	case v < want:
		return errorf(KindSchema, "the archive has schema v%d, this binary v%d; run `total-recall backup`, then `total-recall migrate`", v, want)
	case v > want:
		return errorf(KindSchema, "the archive has schema v%d, newer than this binary (v%d); update total-recall and restart serve", v, want)
	}
	return nil
}

// classify turns an error of the archive into an API error: a lock held
// by a writer is busy, a newer schema is schema, the rest internal.
func classify(err error) error {
	var e *Error
	switch {
	case errors.As(err, &e):
		return e
	case busy(err):
		return errorf(KindBusy, "the archive is locked by a writer (maintenance or migration); retry later")
	case errors.Is(err, store.ErrSchemaTooNew):
		return errorf(KindSchema, "%v; update total-recall and restart serve", err)
	}
	return err
}

// busy reports whether err is SQLite's SQLITE_BUSY or SQLITE_LOCKED (the
// primary code in the low byte of an extended one).
func busy(err error) bool {
	var c interface{ Code() int }
	if errors.As(err, &c) {
		switch c.Code() & 0xff {
		case 5, 6:
			return true
		}
	}
	msg := err.Error()
	return strings.Contains(msg, "database is locked") || strings.Contains(msg, "SQLITE_BUSY")
}

// fail writes err as the error object; an error that is no *Error is
// internal and logged, its text not shown.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := classify(err).(*Error)
	if !ok {
		s.logf("serve: %s %s: %v", r.Method, r.URL.Path, err)
		e = errorf(KindInternal, "internal error; see the log of serve")
	} else if e.Kind != KindNotFound {
		s.logf("serve: refused %s %s: %s (%s)", r.Method, r.URL.Path, e.Message, e.Kind)
	}
	writeJSON(w, r, e.Kind.Status(), struct {
		Error *Error `json:"error"`
	}{e})
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// Health is the answer of GET /v1/health.
type Health struct {
	Status   string `json:"status"`
	Protocol int    `json:"protocol"`
	// Version of the binary.
	Version string `json:"version"`
	// Schema of the archive.
	Schema int `json:"schema"`
	// ArchiveID identifies the archive; a cursor carries it.
	ArchiveID string `json:"archive_id"`
	// Revision is the archive's change counter (archive_meta).
	Revision int64 `json:"revision"`
	// Timezone and DayStart are the configured time zone and day boundary.
	Timezone string `json:"timezone"`
	DayStart string `json:"day_start"`
	// Features are the endpoints beside health this server answers, by
	// name.
	Features []string `json:"features"`
	// ConfigHash is the SHA-256 of the configuration that changes answers
	// without a new revision (config.APIHash): projects, tenants, logins,
	// time zone, day start, working-time settings. A reader that sees it
	// change reads from the start.
	ConfigHash string `json:"config_hash"`
}

func (s *Server) health(r *http.Request) (any, error) {
	ctx := r.Context()
	a, err := s.o.Store.Archive(ctx)
	if err != nil {
		return nil, err
	}
	rev, err := s.o.Store.Revision(ctx)
	if err != nil {
		return nil, err
	}
	features := []string{FeatureChanges}
	if s.o.Tenants != nil && s.o.Tenants() {
		features = append(features, FeatureTenants)
	}
	if s.o.Worktime != nil {
		features = append(features, FeatureWorktime)
	}
	sort.Strings(features)
	return Health{Status: "ok", Protocol: Protocol, Version: s.o.Version, Schema: s.o.Store.Version(), ArchiveID: a.ID,
		Revision: rev.Revision, Timezone: s.o.Timezone, DayStart: s.o.DayStart, Features: features, ConfigHash: s.o.ConfigHash}, nil
}

// Tenants is the answer of GET /v1/tenants.
type Tenants struct {
	// Tenants are the configured tenants and those with sessions, by
	// name; a configured tenant without a session has sessions 0.
	Tenants []Tenant `json:"tenants"`
	// Review counts the sessions on the review list: no tenant, because
	// rules of different tenants match (ambiguous) or nothing does
	// (no_match).
	Review int64 `json:"review"`
	// Unassigned counts the sessions neither assigned nor on the review
	// list (not assigned yet, or received from a host without tenants).
	Unassigned int64 `json:"unassigned"`
	// Revision is the archive's change counter, read before the counts:
	// they are at least that new.
	Revision int64 `json:"revision"`
}

// Tenant is one tenant of /v1/tenants.
type Tenant struct {
	Name     string `json:"name"`
	Sessions int64  `json:"sessions"`
}

func (s *Server) tenants(r *http.Request) (any, error) {
	if s.o.Tenants == nil || !s.o.Tenants() {
		return nil, errorf(KindNotFound, "no tenants configured ([[tenant]] or tenant in [[account]]); health lists the features")
	}
	ctx := r.Context()
	// The revision first: the counts are at least as new.
	rev, err := s.o.Store.Revision(ctx)
	if err != nil {
		return nil, err
	}
	c, err := s.o.Store.TenantCounts(ctx)
	if err != nil {
		return nil, err
	}
	sessions := map[string]int64{}
	for _, t := range c.Tenants {
		sessions[t.Name] = t.Sessions
	}
	if s.o.TenantNames != nil {
		for _, n := range s.o.TenantNames() {
			if _, ok := sessions[n]; !ok {
				sessions[n] = 0
			}
		}
	}
	out := Tenants{Tenants: make([]Tenant, 0, len(sessions)), Review: c.Review, Unassigned: c.Unassigned, Revision: rev.Revision}
	for _, n := range slices.Sorted(maps.Keys(sessions)) {
		out.Tenants = append(out.Tenants, Tenant{Name: n, Sessions: sessions[n]})
	}
	return out, nil
}

// isoTime is t as the archive stores it (UTC, milliseconds), "" for zero.
func isoTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(store.TimeFormat)
}
