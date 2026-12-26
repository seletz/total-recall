package serve

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/seletz/total-recall/internal/account"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tenant"
)

// The page sizes of /v1/changes.
const (
	DefaultChangesLimit = 500
	MaxChangesLimit     = 5000
)

// Changes is the answer of GET /v1/changes.
type Changes struct {
	// Tenant is the tenant read, null for the review list.
	Tenant *string `json:"tenant"`
	// Review says the review list was read (review=true).
	Review  bool          `json:"review"`
	Changes []ChangeEntry `json:"changes"`
	// NextCursor continues after the last entry; it never goes back. An
	// empty page keeps the position.
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
	// Revision is the archive's revision of the read.
	Revision int64 `json:"revision"`
}

// ChangeEntry is one entry of /v1/changes.
type ChangeEntry struct {
	// Op is upsert (the session as it is now) or remove (it left).
	Op string `json:"op"`
	// Reason of a remove: tenant_changed or deleted; null for an upsert.
	Reason    *string `json:"reason"`
	Revision  int64   `json:"revision"`
	SessionID string  `json:"session_id"`
	// Session is the session of an upsert, null for a remove. It has no
	// messages and no raw lines.
	Session *Session `json:"session"`
}

// Session is the session object of /v1/changes. A null field is unknown.
type Session struct {
	ID       string  `json:"id"`
	Harness  string  `json:"harness"`
	ParentID *string `json:"parent_id"`
	// Title is the display name.
	Title *string `json:"title"`
	// Account names the login (the configured name, else
	// "account/organization"); a subagent has its parent's.
	Account          *string  `json:"account"`
	Tenant           *string  `json:"tenant"`
	TenantSource     *string  `json:"tenant_source"`
	ReviewReason     *string  `json:"review_reason"`
	ReviewCandidates []string `json:"review_candidates"`
	// Project is the name stats --by project uses.
	Project *string `json:"project"`
	// ProjectKey identifies the project: the name of the [[project]] rule
	// that matches, else RepoPath; a rule over several roots is one
	// project. ProjectSource says which: rule, git_root or cwd.
	ProjectKey    *string `json:"project_key"`
	ProjectSource *string `json:"project_source"`
	// RepoPath is the git root, else the working directory.
	RepoPath     *string `json:"repo_path"`
	GitRemoteURL *string `json:"git_remote_url"`
	StartedAt    *string `json:"started_at"`
	EndedAt      *string `json:"ended_at"`
}

// cursor is the content of a cursor: the archive, the position (revision,
// session ID) and the base revision, where the pass of the reader began
// (the revision of the answer that finished the previous pass).
type cursor struct {
	V    int    `json:"v"`
	Arch string `json:"a"`
	Rev  int64  `json:"r"`
	ID   string `json:"s"`
	Base int64  `json:"b"`
}

func (c cursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursor, error) {
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || json.Unmarshal(b, &c) != nil || c.V != 1 || c.Arch == "" || c.Rev < 0 || c.Base < 0 {
		return c, errorf(KindUsage, "cursor is not one of this API; start without cursor")
	}
	return c, nil
}

func (s *Server) changes(r *http.Request) (any, error) {
	q := r.URL.Query()
	name, review := q.Get("tenant"), q.Get("review")
	switch {
	case q.Has("tenant") == q.Has("review"):
		return nil, errorf(KindUsage, "give exactly one of tenant=NAME and review=true")
	case q.Has("review") && review != "true":
		return nil, errorf(KindUsage, "review must be true, got %q", review)
	case q.Has("tenant"):
		if err := tenant.ValidName(name); err != nil {
			return nil, errorf(KindUsage, "%v", err)
		}
	}
	limit := DefaultChangesLimit
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > MaxChangesLimit {
			return nil, errorf(KindUsage, "limit must be 1 to %d, got %q", MaxChangesLimit, q.Get("limit"))
		}
		limit = n
	}
	var c cursor
	start := !q.Has("cursor") || q.Get("cursor") == ""
	if !start {
		var err error
		if c, err = decodeCursor(q.Get("cursor")); err != nil {
			return nil, err
		}
	}
	ctx := r.Context()
	page, err := s.o.Store.Changes(ctx, store.ChangesQuery{Tenant: name, Review: q.Has("review"), AfterRev: c.Rev, AfterID: c.ID, Limit: limit})
	if err != nil {
		return nil, err
	}
	if start {
		c = cursor{V: 1, Arch: page.ArchiveID, Base: page.Revision}
	}
	switch {
	case c.Arch != page.ArchiveID:
		return nil, errorf(KindCursorExpired, "the cursor is of another archive; read from the beginning")
	case c.Rev > page.Revision:
		return nil, errorf(KindCursorExpired, "the cursor is ahead of the archive (revision %d > %d), it was restored from a backup; read from the beginning", c.Rev, page.Revision)
	case c.Base < page.PrunedRev:
		return nil, errorf(KindCursorExpired, "the exits up to revision %d were pruned after this pass began (%d); read from the beginning", page.PrunedRev, c.Base)
	}
	out := Changes{Review: q.Has("review"), Changes: make([]ChangeEntry, 0, len(page.Entries)), HasMore: page.HasMore, Revision: page.Revision}
	if !out.Review {
		out.Tenant = &name
	}
	project, err := s.projectNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range page.Entries {
		ce := ChangeEntry{Op: e.Op, Revision: e.Revision, SessionID: e.SessionID, Reason: nullable(e.Reason)}
		if e.Session != nil {
			ce.Session = s.session(*e.Session, project)
		}
		out.Changes = append(out.Changes, ce)
		c.Rev, c.ID = e.Revision, e.SessionID
	}
	// A finished pass (also an empty page) starts the next one at the
	// revision of this answer; within a pass the base stays.
	if !page.HasMore {
		c.Base = page.Revision
	}
	out.NextCursor = c.encode()
	return out, nil
}

// projectNames returns the namer of projects for one request.
func (s *Server) projectNames(ctx context.Context) (func(store.ProjectRef) (string, string), error) {
	if s.o.Projects == nil {
		return func(store.ProjectRef) (string, string) { return "", "" }, nil
	}
	return s.o.Projects(ctx)
}

// CatalogProjects is Options.Projects for an archive and the [[project]]
// rules: the catalog of the project keys of the archive (loaded per
// request, the archive grows) names them like stats --by project --json,
// a directory without a repository by its full path.
func CatalogProjects(st *store.Store, res project.Resolver) func(ctx context.Context) (func(store.ProjectRef) (string, string), error) {
	return func(ctx context.Context) (func(store.ProjectRef) (string, string), error) {
		cat, err := project.LoadCatalog(ctx, st, res, "")
		if err != nil {
			return nil, err
		}
		return func(r store.ProjectRef) (string, string) {
			rule := ""
			if r.Key != "" {
				if d, ok := res.Definition(res.Key(r.Key, r.Dir, r.Remote)); ok {
					rule = d.Name
				}
			}
			return cat.Name(r), rule
		}, nil
	}
}

// session is the session object of an upsert.
func (s *Server) session(si store.SessionInfo, project func(store.ProjectRef) (string, string)) *Session {
	out := &Session{ID: si.ID, Harness: si.Harness, ParentID: nullable(si.ParentID), Title: nullable(si.DisplayName()),
		Tenant: nullable(si.Tenant), TenantSource: nullable(si.TenantSource), ReviewReason: nullable(si.TenantReview),
		ReviewCandidates: append([]string{}, si.TenantCandidates...), GitRemoteURL: nullable(si.GitRemoteURL),
		StartedAt: nullable(isoTime(si.StartedAt)), EndedAt: nullable(isoTime(si.EndedAt))}
	ref := store.ProjectRef{Key: si.GitRoot, Remote: si.GitRemoteURL}
	if ref.Key == "" {
		ref = store.ProjectRef{Key: si.Cwd, Dir: true}
	}
	out.RepoPath = nullable(ref.Key)
	name, rule := project(ref)
	out.Project = nullable(name)
	switch {
	case rule != "":
		out.ProjectKey, out.ProjectSource = nullable(rule), nullable("rule")
	case name == "": // no working directory, or a temporary one
	case ref.Dir:
		out.ProjectKey, out.ProjectSource = nullable(ref.Key), nullable("cwd")
	default:
		out.ProjectKey, out.ProjectSource = nullable(ref.Key), nullable("git_root")
	}
	if own := si.Owner(); own != (store.Owner{}) {
		name := ""
		if s.o.Account != nil {
			name = s.o.Account(own.Account, own.Organization)
		}
		if name == "" {
			name = account.Key(own.Account, own.Organization)
		}
		out.Account = &name
	}
	return out
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
