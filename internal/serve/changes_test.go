package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// changesServer serves a writable copy of the demo archive (assigned with
// demo.TenantsTOML) and returns the store to change it.
func changesServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	ro, path := demoCopy(t)
	w, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	srv := New(Options{Store: ro, Version: "1.17.0", Tenants: func() bool { return true },
		Account: func(acc, org string) string {
			if acc == "bbbbbbbb-0000-4000-8000-00000000000b" {
				return "privat"
			}
			return ""
		},
		Projects: func(context.Context) (func(store.ProjectRef) (string, string), error) {
			return func(r store.ProjectRef) (string, string) { return "p:" + r.Key, "" }, nil
		}})
	return srv.Handler(), w
}

func changesGet(t *testing.T, h http.Handler, params url.Values) (int, Changes, Error) {
	t.Helper()
	code, _, body := get(t, h, http.MethodGet, ChangesPath+"?"+params.Encode())
	var c Changes
	var e Error
	if code == http.StatusOK {
		if err := json.Unmarshal(body, &c); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
	} else {
		e = decodeError(t, body)
	}
	return code, c, e
}

// pass reads the changes of params from cursor (empty: the beginning) to
// the end, limit per page, and returns the entries and the last cursor.
func pass(t *testing.T, h http.Handler, params url.Values, cur string, limit string) ([]ChangeEntry, string) {
	t.Helper()
	var all []ChangeEntry
	for range 1000 {
		p := url.Values{}
		for k, v := range params {
			p[k] = v
		}
		p.Set("limit", limit)
		if cur != "" {
			p.Set("cursor", cur)
		}
		code, c, e := changesGet(t, h, p)
		if code != http.StatusOK {
			t.Fatalf("page = %d %+v", code, e)
		}
		all = append(all, c.Changes...)
		cur = c.NextCursor
		if !c.HasMore {
			return all, cur
		}
	}
	t.Fatal("no end")
	return nil, ""
}

func TestChangesPass(t *testing.T) {
	h, _ := changesServer(t)
	acme := url.Values{"tenant": {"acme"}}
	whole, _ := pass(t, h, acme, "", "5000")
	paged, _ := pass(t, h, acme, "", "37")
	if len(whole) != 417 || len(paged) != len(whole) {
		t.Fatalf("acme: %d entries in one page, %d in pages of 37; the demo has 417", len(whole), len(paged))
	}
	for i := range whole {
		if whole[i].SessionID != paged[i].SessionID || whole[i].Revision != paged[i].Revision {
			t.Fatalf("entry %d differs: %+v / %+v", i, whole[i], paged[i])
		}
		if i > 0 && (whole[i].Revision < whole[i-1].Revision || whole[i].Revision == whole[i-1].Revision && whole[i].SessionID <= whole[i-1].SessionID) {
			t.Fatalf("not sorted at %d", i)
		}
		if whole[i].Op != "upsert" || whole[i].Reason != nil || whole[i].Session == nil || *whole[i].Session.Tenant != "acme" {
			t.Fatalf("entry %d = %+v", i, whole[i])
		}
	}
	review, _ := pass(t, h, url.Values{"review": {"true"}}, "", "500")
	if len(review) != 2 {
		t.Errorf("review list = %d entries, want 2", len(review))
	}
}

// TestChangesSession: the session object has every field, nothing of the
// messages, the account by name or as account/organization.
func TestChangesSession(t *testing.T) {
	h, _ := changesServer(t)
	_, c, _ := changesGet(t, h, url.Values{"tenant": {"privat"}, "limit": {"5000"}})
	named := 0
	for _, e := range c.Changes {
		s := e.Session
		if s.RepoPath == nil || s.Project == nil || *s.Project != "p:"+*s.RepoPath || s.ReviewCandidates == nil {
			t.Fatalf("session = %+v", s)
		}
		if s.Account != nil && *s.Account == "privat" {
			named++
		}
	}
	if named == 0 {
		t.Error("no session of the named login")
	}
	_, _, body := get(t, h, http.MethodGet, ChangesPath+"?review=true")
	var raw struct {
		Changes []struct {
			Session map[string]json.RawMessage `json:"session"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(body, &raw); err != nil || len(raw.Changes) == 0 {
		t.Fatalf("%s: %v", body, err)
	}
	var keys []string
	for k := range raw.Changes[0].Session {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"account", "ended_at", "git_remote_url", "harness", "id", "parent_id", "project", "project_key", "project_source", "repo_path",
		"review_candidates", "review_reason", "started_at", "tenant", "tenant_source", "title"}
	if !slices.Equal(keys, want) {
		t.Errorf("session keys = %v, want %v", keys, want)
	}
}

// TestChangesCursor: the cursor goes on where it was, never back; an empty
// page keeps the position; a change of tenant is a remove for the old
// tenant and an upsert for the new one.
func TestChangesCursor(t *testing.T) {
	h, w := changesServer(t)
	acme, globex := url.Values{"tenant": {"acme"}}, url.Values{"tenant": {"globex"}}
	_, curA := pass(t, h, acme, "", "500")
	_, curG := pass(t, h, globex, "", "500")
	// Nothing new: an empty page.
	_, c, _ := changesGet(t, h, url.Values{"tenant": {"acme"}, "cursor": {curA}})
	if len(c.Changes) != 0 || c.HasMore {
		t.Fatalf("after the end = %+v", c)
	}
	posA, _ := decodeCursor(curA)
	again, _ := decodeCursor(c.NextCursor)
	if again.Rev != posA.Rev || again.ID != posA.ID || again.Base != c.Revision {
		t.Errorf("empty page: cursor %+v, was %+v, revision %d", again, posA, c.Revision)
	}
	// A session of acme moves to globex.
	_, first, _ := changesGet(t, h, url.Values{"tenant": {"acme"}, "limit": {"1"}})
	moved := first.Changes[0].SessionID
	if err := w.SetTenant(context.Background(), moved, "globex"); err != nil {
		t.Fatal(err)
	}
	gotA, _ := pass(t, h, acme, curA, "500")
	gotG, _ := pass(t, h, globex, curG, "500")
	if len(gotA) != 1 || gotA[0].Op != "remove" || *gotA[0].Reason != "tenant_changed" || gotA[0].SessionID != moved || gotA[0].Session != nil {
		t.Errorf("acme after the move = %+v", gotA)
	}
	if len(gotG) != 1 || gotG[0].Op != "upsert" || gotG[0].SessionID != moved || *gotG[0].Session.TenantSource != "manual" {
		t.Errorf("globex after the move = %+v", gotG)
	}
	if gotA[0].Revision <= posA.Rev {
		t.Errorf("the remove is not after the cursor: %d <= %d", gotA[0].Revision, posA.Rev)
	}
}

// TestChangesExpired: 410 for a cursor of another archive, one ahead of
// the archive, and one whose pass began before a prune; a pass from the
// beginning after the prune goes through.
func TestChangesExpired(t *testing.T) {
	h, w := changesServer(t)
	ctx := context.Background()
	acme := url.Values{"tenant": {"acme"}}
	_, cur := pass(t, h, acme, "", "500")
	c, _ := decodeCursor(cur)
	for name, bad := range map[string]cursor{
		"other archive": {V: 1, Arch: "ffffffffffffffffffffffffffffffff", Rev: c.Rev, ID: c.ID, Base: c.Base},
		"ahead":         {V: 1, Arch: c.Arch, Rev: c.Rev + 1000, ID: c.ID, Base: c.Base},
	} {
		code, _, e := changesGet(t, h, url.Values{"tenant": {"acme"}, "cursor": {bad.encode()}})
		if code != http.StatusGone || e.Kind != KindCursorExpired {
			t.Errorf("%s = %d %+v", name, code, e)
		}
	}
	// A move leaves an exit; a prune up to it expires the cursor of a pass
	// that began before.
	_, first, _ := changesGet(t, h, url.Values{"tenant": {"acme"}, "limit": {"1"}})
	if err := w.SetTenant(ctx, first.Changes[0].SessionID, "globex"); err != nil {
		t.Fatal(err)
	}
	rev, _ := w.Revision(ctx)
	if _, err := w.PruneTenantExits(ctx, rev.Revision); err != nil {
		t.Fatal(err)
	}
	code, _, e := changesGet(t, h, url.Values{"tenant": {"acme"}, "cursor": {cur}})
	if code != http.StatusGone || e.Kind != KindCursorExpired {
		t.Errorf("cursor from before the prune = %d %+v", code, e)
	}
	// From the beginning, over several pages: goes through.
	all, _ := pass(t, h, acme, "", "50")
	if len(all) != 416 {
		t.Errorf("after the prune %d entries, want 416", len(all))
	}
}

// TestChangesQuietTenant: hooli has no session and no change. A pass that
// finished before a prune expires; one that finished after stays valid.
func TestChangesQuietTenant(t *testing.T) {
	h, w := changesServer(t)
	ctx := context.Background()
	hooli := url.Values{"tenant": {"hooli"}}
	_, before := pass(t, h, hooli, "", "500")
	// Something changes elsewhere, then a prune up to now.
	if err := w.SetTenant(ctx, "claude-ai:c3e6a9d2-4f7b-4a0c-9d2e-8f3a6c9e4b67", "privat"); err != nil {
		t.Fatal(err)
	}
	rev, _ := w.Revision(ctx)
	if _, err := w.PruneTenantExits(ctx, rev.Revision); err != nil {
		t.Fatal(err)
	}
	if code, _, e := changesGet(t, h, url.Values{"tenant": {"hooli"}, "cursor": {before}}); code != http.StatusGone || e.Kind != KindCursorExpired {
		t.Errorf("quiet pass before the prune = %d %+v", code, e)
	}
	_, after := pass(t, h, hooli, "", "500")
	if code, c, e := changesGet(t, h, url.Values{"tenant": {"hooli"}, "cursor": {after}}); code != http.StatusOK || len(c.Changes) != 0 {
		t.Errorf("quiet pass after the prune = %d %+v %+v", code, c, e)
	}
}

func TestChangesParams(t *testing.T) {
	h, _ := changesServer(t)
	for _, q := range []string{"", "tenant=acme&review=true", "review=false", "review=yes", "tenant=ac%20me", "tenant=acme&limit=0",
		"tenant=acme&limit=5001", "tenant=acme&limit=x", "tenant=acme&cursor=nonsense", "tenant=acme&since=1"} {
		code, _, body := get(t, h, http.MethodGet, ChangesPath+"?"+q)
		if e := decodeError(t, body); code != http.StatusBadRequest || e.Kind != KindUsage {
			t.Errorf("%q = %d %+v", q, code, e)
		}
	}
	// A valid name the config does not know: 200, no entries.
	code, c, _ := changesGet(t, h, url.Values{"tenant": {"initech"}})
	if code != http.StatusOK || len(c.Changes) != 0 || c.Changes == nil || *c.Tenant != "initech" || c.NextCursor == "" {
		t.Errorf("unknown tenant = %d %+v", code, c)
	}
	_, c, _ = changesGet(t, h, url.Values{"review": {"true"}})
	if c.Tenant != nil || !c.Review {
		t.Errorf("review = %+v", c)
	}
}

// TestChangesWithoutTenants: /v1/changes does not depend on the feature
// tenants: after the last tenant left the configuration (and tenant
// recompute) a reader still collects its removes. Only /v1/tenants is 404.
func TestChangesWithoutTenants(t *testing.T) {
	st, _ := demoCopy(t)
	h := newServer(st, false).Handler()
	code, _, body := get(t, h, http.MethodGet, ChangesPath+"?tenant=acme&limit=1")
	if code != http.StatusOK {
		t.Errorf("changes without tenants = %d %s", code, body)
	}
	if code, _, _ := get(t, h, http.MethodGet, TenantsPath); code != http.StatusNotFound {
		t.Errorf("tenants without tenants = %d, want 404", code)
	}
}

// TestChangesProjectKey: project_key is the name of the [[project]] rule
// that matches, else the repo path; a rule over two roots is one project,
// as in stats --by project.
func TestChangesProjectKey(t *testing.T) {
	st, _ := demoCopy(t)
	def, err := project.NewDefinition("outdoor", "", "", []string{"~/src/wetterwarte", "~/src/fahrtenbuch"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := project.NewResolver([]project.Definition{def}, "/home/mara")
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Store: st, Version: "1.17.0", Projects: CatalogProjects(st, res)}).Handler()
	type proj struct{ name, key, source string }
	seen := map[string]proj{}
	for _, tn := range []string{"globex", "privat"} {
		_, c, _ := changesGet(t, h, url.Values{"tenant": {tn}, "limit": {"5000"}})
		for _, e := range c.Changes {
			s := e.Session
			if s.ProjectKey == nil || s.ProjectSource == nil || s.Project == nil {
				t.Fatalf("session without project key: %+v", s)
			}
			seen[*s.RepoPath] = proj{*s.Project, *s.ProjectKey, *s.ProjectSource}
		}
	}
	for root, want := range map[string]proj{
		"/home/mara/src/wetterwarte": {"outdoor", "outdoor", "rule"},
		"/home/mara/src/fahrtenbuch": {"outdoor", "outdoor", "rule"},
		"/home/mara/dotfiles":        {"dotfiles", "/home/mara/dotfiles", "git_root"},
		// Without a repository: the full path, as in stats --json.
		"/home/mara/notizen": {"/home/mara/notizen", "/home/mara/notizen", "cwd"},
	} {
		if got := seen[root]; got != want {
			t.Errorf("%s = %+v, want %+v", root, got, want)
		}
	}
}

// A session of a temp directory has no project: the names are null, the
// path stays.
func TestSessionNoProject(t *testing.T) {
	s := &Server{}
	out := s.session(store.SessionInfo{Session: model.Session{ID: "claude:t", Cwd: "/tmp/x"}},
		func(store.ProjectRef) (string, string) { return "", "" })
	if out.Project != nil || out.ProjectKey != nil || out.ProjectSource != nil || out.RepoPath == nil {
		t.Errorf("session = %+v", out)
	}
}
