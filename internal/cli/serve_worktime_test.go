package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/serve"
	"github.com/seletz/total-recall/internal/store"
)

// serveAPI is the API of serve on the archive db under the config of e,
// built as the command builds it.
func serveAPI(t *testing.T, e *testEnv, db string) http.Handler {
	t.Helper()
	cfg, err := config.Load(config.Options{ConfigFile: e.configPath, Home: e.home, Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	opts, err := serveOptions(cfg, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	return serve.New(opts).Handler()
}

func apiGet(t *testing.T, h http.Handler, target string) (int, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec.Code, rec.Body.Bytes()
}

// TestServeWorktimeEqualsStats (#527): /v1/worktime of a tenant has the
// days of stats --worktime --tenant --json on the demo archive (sum =
// parts: the same raw and rounded seconds per day and in total); the raw
// seconds of a day's projects add up to the day's; a day with time has a
// revision. health names the feature.
func TestServeWorktimeEqualsStats(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	h := serveAPI(t, e, db)
	code, body := apiGet(t, h, serve.HealthPath)
	var health serve.Health
	if err := json.Unmarshal(body, &health); err != nil || code != 200 || !slices.Equal(health.Features, []string{"changes", "tenants", "worktime"}) {
		t.Fatalf("health = %d %s", code, body)
	}
	for _, tenant := range []string{"acme", "globex", "privat"} {
		code, body := apiGet(t, h, serve.WorktimePath+"?tenant="+tenant+"&from=2026-09-01&to=2026-10-31")
		if code != 200 {
			t.Fatalf("%s: %d %s", tenant, code, body)
		}
		var api serve.Worktime
		if err := json.Unmarshal(body, &api); err != nil {
			t.Fatal(err)
		}
		cli := decode[WorktimeJSON](t, e.mustRun(t, "--db", db, "stats", "--json", "--worktime", "--tenant", tenant, "--since", "2026-09-01", "--until", "2026-10-31"))
		if api.Tenant != tenant || len(api.Days) != 61 || len(api.Days) != len(cli.Days) {
			t.Fatalf("%s: %d days, stats %d", tenant, len(api.Days), len(cli.Days))
		}
		if api.RawSeconds != cli.Total.RawSeconds || api.RoundedSeconds != cli.Total.RoundedSeconds || api.RawSeconds == 0 {
			t.Errorf("%s: total %d/%d, stats %d/%d", tenant, api.RawSeconds, api.RoundedSeconds, cli.Total.RawSeconds, cli.Total.RoundedSeconds)
		}
		if api.GridSeconds != cli.GridSeconds || api.Rounding != cli.Rounding || api.RoundingScope != cli.RoundingScope || api.Timezone != cli.Timezone || api.DayStart != cli.DayStart {
			t.Errorf("%s: settings %+v", tenant, api)
		}
		for i, d := range api.Days {
			c := cli.Days[i]
			if d.Day != c.Day || d.RawSeconds != c.RawSeconds || d.RoundedSeconds != c.RoundedSeconds {
				t.Errorf("%s %s: %d/%d, stats %s %d/%d", tenant, d.Day, d.RawSeconds, d.RoundedSeconds, c.Day, c.RawSeconds, c.RoundedSeconds)
			}
			sum := 0
			for _, p := range d.Projects {
				sum += p.RawSeconds
				if p.Sessions == 0 || len(p.RepoPaths) == 0 || (p.ProjectSource != "rule" && (p.RepoPath == nil || *p.RepoPath != p.RepoPaths[0])) {
					t.Errorf("%s %s: project %+v", tenant, d.Day, p)
				}
			}
			if sum != d.RawSeconds {
				t.Errorf("%s %s: projects %d, day %d", tenant, d.Day, sum, d.RawSeconds)
			}
			if d.RawSeconds > 0 && (d.Revision == 0 || d.Revision > api.Revision) {
				t.Errorf("%s %s: revision %d (archive %d)", tenant, d.Day, d.Revision, api.Revision)
			}
		}
	}
}

// TestServeWorktimeRefused: the parameters and names /v1/worktime
// refuses; any valid name is answered, a configured tenant without
// sessions and one the config does not know with days of zeros.
func TestServeWorktimeRefused(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	h := serveAPI(t, e, db)
	for target, want := range map[string]int{
		"?from=2026-10-01&to=2026-10-31":                     400,
		"?tenant=acme&to=2026-10-31":                         400,
		"?tenant=acme&from=2026-10-01":                       400,
		"?tenant=acme&from=2026-10-31&to=2026-10-01":         400,
		"?tenant=acme&from=2026-07-31&to=2026-10-31":         400, // 93 days
		"?tenant=acme&from=2026-08-01&to=2026-10-31":         200, // 92 days, the most
		"?tenant=acme&from=10/01/2026&to=2026-10-31":         400,
		"?tenant=acme%20corp&from=2026-10-01&to=2026-10-31":  400,
		"?tenant=nobody&from=2026-10-01&to=2026-10-31":       200,
		"?tenant=hooli&from=2026-10-01&to=2026-10-31":        200,
		"?tenant=acme&from=2026-10-01&to=2026-10-31&limit=5": 400,
	} {
		code, body := apiGet(t, h, serve.WorktimePath+target)
		if code != want {
			t.Errorf("%s = %d, want %d: %s", target, code, want, body)
		}
	}
}

// TestServeWorktimeTenantChange (#527): moving a session from acme to
// privat (tenant set) raises the revision of its days for both tenants,
// its time leaves acme and joins privat; days of acme the session has no
// part in keep their revision.
func TestServeWorktimeTenantChange(t *testing.T) {
	t.Parallel()
	e, db := tenantCopy(t)
	// The acme session with the most own messages in October.
	r := e.mustRun(t, "--db", db, "sql", "--format", "jsonl", `SELECT s.id FROM sessions s JOIN events e ON e.session_id = s.id
		WHERE s.tenant = 'acme' AND e.actor = 'human' AND e.ts >= '2026-10-01' AND e.ts < '2026-11-01'
		GROUP BY s.id ORDER BY count(*) DESC, s.id LIMIT 1`)
	var row struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(r), &row); err != nil || row.ID == "" {
		t.Fatalf("no acme session in October: %q %v", r, err)
	}
	get := func(tenant string) serve.Worktime {
		t.Helper()
		code, body := apiGet(t, serveAPI(t, e, db), serve.WorktimePath+"?tenant="+tenant+"&from=2026-10-01&to=2026-10-31")
		var w serve.Worktime
		if err := json.Unmarshal(body, &w); err != nil || code != 200 || len(w.Days) != 31 {
			t.Fatalf("%s: %d %s", tenant, code, body)
		}
		return w
	}
	acme, privat := get("acme"), get("privat")
	e.mustRun(t, "--db", db, "tenant", "set", row.ID, "privat")
	acme2, privat2 := get("acme"), get("privat")
	if acme2.RawSeconds >= acme.RawSeconds || privat2.RawSeconds <= privat.RawSeconds {
		t.Errorf("raw seconds: acme %d -> %d, privat %d -> %d", acme.RawSeconds, acme2.RawSeconds, privat.RawSeconds, privat2.RawSeconds)
	}
	if acme2.Revision <= acme.Revision {
		t.Errorf("archive revision %d -> %d", acme.Revision, acme2.Revision)
	}
	both, kept := 0, 0
	for i := range acme.Days {
		a, a2, p, p2 := acme.Days[i], acme2.Days[i], privat.Days[i], privat2.Days[i]
		switch {
		case a2.Revision > a.Revision && p2.Revision > p.Revision:
			both++
		case a2.Revision == a.Revision:
			kept++
			if a2.RawSeconds != a.RawSeconds {
				t.Errorf("%s: acme time changed (%d -> %d) without a new revision %d", a.Day, a.RawSeconds, a2.RawSeconds, a.Revision)
			}
		default:
			t.Errorf("%s: acme revision %d -> %d, privat %d -> %d", a.Day, a.Revision, a2.Revision, p.Revision, p2.Revision)
		}
		if p2.RawSeconds != p.RawSeconds && p2.Revision <= p.Revision {
			t.Errorf("%s: privat time changed without a new revision", a.Day)
		}
	}
	if both == 0 || kept == 0 {
		t.Errorf("days with both revisions raised %d, acme days kept %d", both, kept)
	}
}

// TestServeWorktimeNoTenants: without any tenant in the config the
// endpoint is there all the same (features: worktime only); a valid name
// gets the days of the sessions that carry it, here none: zeros.
func TestServeWorktimeNoTenants(t *testing.T) {
	t.Parallel()
	e, db := accountsEnv(t)
	h := serveAPI(t, e, db)
	code, body := apiGet(t, h, serve.HealthPath)
	var health serve.Health
	if err := json.Unmarshal(body, &health); err != nil || code != 200 || !slices.Equal(health.Features, []string{"changes", "worktime"}) {
		t.Fatalf("health = %d %s", code, body)
	}
	// The hash of the configuration the server was built with.
	cfg, err := config.Load(config.Options{ConfigFile: e.configPath, Home: e.home, Getenv: func(string) string { return "" }})
	if err != nil || len(health.ConfigHash) != 64 || health.ConfigHash != cfg.APIHash() {
		t.Errorf("config_hash = %q, want %q (%v)", health.ConfigHash, cfg.APIHash(), err)
	}
	if code, _ := apiGet(t, h, serve.TenantsPath); code != 404 {
		t.Errorf("tenants without tenants = %d, want 404", code)
	}
	code, body = apiGet(t, h, serve.WorktimePath+"?tenant=gestrichen&from=2026-10-01&to=2026-10-07")
	var w serve.Worktime
	if err := json.Unmarshal(body, &w); err != nil || code != 200 || len(w.Days) != 7 || w.RawSeconds != 0 {
		t.Fatalf("gestrichen: %d %s", code, body)
	}
	for _, d := range w.Days {
		if d.RawSeconds != 0 || d.Revision != 0 || len(d.Projects) != 0 {
			t.Errorf("%s: %+v", d.Day, d)
		}
	}
}

// TestServeWorktimeProjectKey: project_key and project_source of the
// projects of /v1/worktime. A [[project]] definition over two roots
// (~/dotfiles, a git root, and ~/notizen, a working directory without
// repository) is one project with the definition's name as key, source
// rule and both roots in repo_paths, as stats --by project counts it;
// a project no definition matches has its path as key (git_root or cwd).
func TestServeWorktimeProjectKey(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	appendConfig(t, e, `
[[project]]
name = "privatkram"
match = ["~/dotfiles", "~/notizen"]
`)
	h := serveAPI(t, e, db)
	code, body := apiGet(t, h, serve.WorktimePath+"?tenant=privat&from=2026-09-01&to=2026-10-31")
	var w serve.Worktime
	if err := json.Unmarshal(body, &w); err != nil || code != 200 {
		t.Fatalf("worktime = %d %s", code, body)
	}
	roots := map[string]bool{}
	sources := map[string]string{}
	bothOnOneDay := false
	for _, d := range w.Days {
		for _, p := range d.Projects {
			if prev, ok := sources[p.ProjectKey]; ok && prev != p.ProjectSource {
				t.Errorf("%s: source %s and %s", p.ProjectKey, prev, p.ProjectSource)
			}
			sources[p.ProjectKey] = p.ProjectSource
			if !slices.IsSorted(p.RepoPaths) || len(p.RepoPaths) == 0 {
				t.Errorf("%s %s: repo_paths %q", d.Day, p.ProjectKey, p.RepoPaths)
			}
			switch p.ProjectSource {
			case "rule":
				for _, r := range p.RepoPaths {
					roots[r] = true
				}
				if len(p.RepoPaths) == 2 {
					bothOnOneDay = true
				}
				if p.ProjectKey != "privatkram" || p.Project != "privatkram" || p.RepoPath != nil {
					t.Errorf("%s: rule project %+v", d.Day, p)
				}
			case "git_root", "cwd":
				if p.RepoPath == nil || p.ProjectKey != *p.RepoPath || len(p.RepoPaths) != 1 || p.RepoPaths[0] != *p.RepoPath {
					t.Errorf("%s: path project %+v", d.Day, p)
				}
			default:
				t.Errorf("%s: source %q", d.Day, p.ProjectSource)
			}
		}
	}
	want := map[string]string{"privatkram": "rule", "/home/mara/src/fahrtenbuch": "git_root"}
	for k, src := range want {
		if sources[k] != src {
			t.Errorf("project %s: source %q, want %q (all: %v)", k, sources[k], src, sources)
		}
	}
	for _, k := range []string{"/home/mara/dotfiles", "/home/mara/notizen"} {
		if _, ok := sources[k]; ok {
			t.Errorf("%s counted apart from its definition", k)
		}
	}
	if !roots["/home/mara/dotfiles"] || !roots["/home/mara/notizen"] || !bothOnOneDay {
		t.Errorf("roots of privatkram = %v (both on one day: %v), want both, on one day together", roots, bothOnOneDay)
	}
	// repo_path is null in the JSON of a rule project, not missing.
	if !strings.Contains(string(body), `"project_source": "rule",
          "repo_path": null,`) {
		t.Error(`no "repo_path": null next to a rule project in the JSON`)
	}
	// stats --by project counts the definition as one project too.
	by := decode[accSeries](t, e.mustRun(t, "--db", db, "stats", "--json", "--period", "month", "--by", "project", "--tenant", "privat", "--since", "2026-09-01", "--until", "2026-10-31"))
	if !slices.Contains(by.Keys, "privatkram") || slices.Contains(by.Keys, "dotfiles") || slices.Contains(by.Keys, "notizen") {
		t.Errorf("stats --by project keys = %v", by.Keys)
	}
}
