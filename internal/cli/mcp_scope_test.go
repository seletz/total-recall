package cli

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/version"
)

// Sessions of the scope archive: kompass (tenant acme), wetterwarte
// (globex) and fahrtenbuch, whose two sessions belong to one each.
const (
	sidKompass = "11111111-0000-4000-8000-000000000001"
	sidWetter  = "22222222-0000-4000-8000-000000000002"
	sidFahrtA  = "33333333-0000-4000-8000-000000000003"
	sidFahrtG  = "44444444-0000-4000-8000-000000000004"
)

// scopeEnv is a small synthetic archive for the locked MCP server. Every
// text of a project carries its name, so a leak is a substring.
func scopeEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newTestEnv(t)
	if err := os.RemoveAll(e.projects); err != nil {
		t.Fatal(err)
	}
	for i, s := range []struct{ id, project, word string }{
		{sidKompass, "kompass", "kompassnadel"},
		{sidWetter, "wetterwarte", "wetterfahne"},
		{sidFahrtA, "fahrtenbuch", "fahrtwind"},
		{sidFahrtG, "fahrtenbuch", "fahrtziel"},
	} {
		day := time.Date(2026, 10, 1+i, 8, 0, 0, 0, time.UTC)
		var b strings.Builder
		line := func(n int, typ, actor string, content any) {
			v := map[string]any{
				"type": typ, "uuid": fmt.Sprintf("%s-%d", s.id, n), "sessionId": s.id,
				"timestamp": day.Add(time.Duration(n) * time.Minute).Format(time.RFC3339Nano),
				"cwd":       "/w/" + s.project, "gitBranch": "br-" + s.project,
				"message": map[string]any{"role": actor, "content": content},
			}
			j, _ := json.Marshal(v)
			b.Write(j)
			b.WriteByte('\n')
		}
		line(1, "user", "user", []any{
			map[string]any{"type": "text", "text": "gemeinsam " + s.word + " see #" + fmt.Sprint(100+i)},
			map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png",
				"data": base64.StdEncoding.EncodeToString([]byte("png " + s.project + s.word))}},
		})
		line(2, "assistant", "assistant", []any{
			map[string]any{"type": "text", "text": "gemeinsam answer " + s.word},
			map[string]any{"type": "tool_use", "id": "toolu_" + s.word, "name": "Bash",
				"input": map[string]any{"command": "ls /w/" + s.project + " " + s.word}},
		})
		p := filepath.Join(e.projects, "-w-"+s.project, s.id+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	for _, m := range [][2]string{{"kompass", "kompassnadel"}, {"wetterwarte", "wetterfahne"}, {"fahrtenbuch", "fahrtwind"}} {
		e.memFile(t, "-w-"+m[0], "MEMORY.md", "gemeinsam memory "+m[1]+" merkblatt"+m[0]+"\n", d)
	}
	appendConfig(t, e, `
[[tenant]]
name = "acme"
match = ["/w/kompass", "/w/fahrtenbuch"]

[[tenant]]
name = "globex"
match = ["/w/wetterwarte"]

[[tenant]]
name = "hooli"
match = ["/w/nirgends"]
`)
	e.mustRun(t, "ingest", "--all")
	e.mustRun(t, "tenant", "set", sidFahrtG, "globex")
	if err := os.WriteFile(e.log, []byte("2026-10-20T11:00:00Z ERROR ingest /w/wetterwarte wetterfahne failed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

// scopeCalls are the calls of the leak test per tool: broad ones that
// return everything the tool can. A tool without an entry fails the test.
func scopeCalls(own, project string) map[string][]map[string]any {
	window := func(m map[string]any) map[string]any {
		m["since"], m["until"] = "2026-10-01", "2026-10-10"
		return m
	}
	return map[string][]map[string]any{
		"search": {
			{"query": "gemeinsam", "type": []string{"event", "session", "memory", "input", "answer"}},
			{"query": "gemeinsam", "by_session": true},
			{"query": "ls", "type": "tool_call"},
			{"has_attachment": "any"},
		},
		"sessions": {{}, {"subagents": true}, {"has_attachment": "any"}},
		"show":     {{"session": own, "all": true}},
		"stats": {
			window(map[string]any{}),
			window(map[string]any{"harness": "claude"}),
			window(map[string]any{"by": "project", "period": "month"}),
			window(map[string]any{"tools": true, "by": "project"}),
			window(map[string]any{"tools": true, "by": "repo"}),
			window(map[string]any{"by": "tenant", "period": "month"}),
			window(map[string]any{"by": "directory", "period": "month"}),
			window(map[string]any{"worktime": true, "sessions": true, "summary": true}),
			window(map[string]any{"workday": true, "blocks": true, "all_events": true}),
			window(map[string]any{"tools": true, "by": "session"}),
			{"day": "2026-10-01", "all_events": true},
			{"day": "2026-10-02", "all_events": true},
		},
		"memory": {
			{}, {"timeline": true}, {"grep": "gemeinsam"}, {"history": "MEMORY.md"}, {"deleted": true},
		},
		"status":   {{}},
		"timeline": {window(map[string]any{"all": true, "fields": "all"})},
		"handoff":  {{"project": project}, {"project": project, "json": true, "include_user": true}},
	}
}

func TestMCPLockedServerShowsOnlyItsScope(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, tc := range []struct {
		name   string
		flags  []string
		own    string   // a session inside the scope
		inside string   // its project
		see    []string // some of these appear
		hidden []string // none of these appears anywhere
	}{
		{"project", []string{"--project", "kompass"}, sidKompass, "kompass", []string{"kompassnadel"},
			[]string{"wetter", "fahrt", sidWetter, sidFahrtA, sidFahrtG, "globex"}},
		{"tenant", []string{"--tenant", "globex"}, sidWetter, "wetterwarte", []string{"wetterfahne", "fahrtziel"},
			// fahrtenbuch has sessions of two tenants: its memory
			// (fahrtwind, also the text of the acme session) stays hidden.
			[]string{"kompass", "fahrtwind", sidKompass, sidFahrtA, "acme"}},
		{"project and tenant", []string{"--project", "fahrtenbuch", "--tenant", "acme"}, sidFahrtA, "fahrtenbuch", []string{"fahrtwind"},
			[]string{"kompass", "wetter", "fahrtziel", sidFahrtG, "globex"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &mcpSession{t: t, e: e, args: tc.flags}
			calls := scopeCalls(tc.own, tc.inside)
			var all strings.Builder
			for _, tool := range mcpTools() {
				args, ok := calls[tool.Name]
				if !ok {
					t.Errorf("tool %s has no scope test: add calls to scopeCalls", tool.Name)
					continue
				}
				for _, a := range args {
					content, isErr := s.call(tool.Name, a)
					out := strings.Join(content, "\n")
					// A memory history of a scope without memory is
					// not found, which is fine; nothing else fails.
					if isErr && a["history"] == nil {
						t.Errorf("%s %v: %s", tool.Name, a, out)
					}
					for _, h := range tc.hidden {
						if strings.Contains(out, h) {
							t.Errorf("%s %v leaks %q: %s", tool.Name, a, h, out)
						}
					}
					all.WriteString(out)
				}
			}
			for _, w := range tc.see {
				if !strings.Contains(all.String(), w) {
					t.Errorf("nothing shows %q", w)
				}
			}
		})
	}
}

// TestMCPLockedServerRefusesOtherScope: every tool with a project, tenant,
// repo or session argument answers a value outside the lock with an error,
// never with an empty result.
func TestMCPLockedServerRefusesOtherScope(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, lock := range []struct {
		flags   []string
		foreign map[string][]string
		inside  map[string]string
	}{
		{[]string{"--project", "kompass"},
			map[string][]string{"project": {"wetterwarte", "/w/wetterwarte", "gibtsnicht"}, "repo": {"wetter"}, "tenant": {"globex", "hooli"}, "session": {sidWetter}},
			map[string]string{"project": "kompass", "repo": "/w/kompass", "tenant": "acme", "session": sidKompass}},
		{[]string{"--tenant", "globex"},
			map[string][]string{"project": {"kompass"}, "repo": {"kompass"}, "tenant": {"acme", "hooli"}, "session": {sidKompass}},
			map[string]string{"project": "wetterwarte", "repo": "wetter", "tenant": "globex", "session": sidWetter}},
	} {
		s := &mcpSession{t: t, e: e, args: lock.flags}
		for _, tool := range mcpTools() {
			base := map[string]any{}
			if tool.Name == "search" {
				base["query"] = "gemeinsam"
			}
			if tool.Name == "show" {
				base["session"] = lock.inside["session"]
			}
			if tool.Name == "handoff" {
				base["project"] = lock.inside["project"]
			}
			for _, p := range tool.Params {
				if _, ok := lock.foreign[p.Name]; !ok {
					continue
				}
				for _, v := range lock.foreign[p.Name] {
					args := map[string]any{}
					for k, x := range base {
						args[k] = x
					}
					args[p.Name] = v
					content, isErr := s.call(tool.Name, args)
					if !isErr {
						t.Errorf("%v %s %s=%q: no error: %v", lock.flags, tool.Name, p.Name, v, content)
					}
				}
				args := map[string]any{}
				for k, x := range base {
					args[k] = x
				}
				args[p.Name] = lock.inside[p.Name]
				if content, isErr := s.call(tool.Name, args); isErr {
					t.Errorf("%v %s %s=%q: %v", lock.flags, tool.Name, p.Name, lock.inside[p.Name], content)
				}
			}
		}
	}
}

func TestMCPLockStartup(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, tc := range []struct {
		name  string
		flags []string
		want  string // in stderr; "" starts
	}{
		{"known project", []string{"--project", "kompass"}, ""},
		{"configured tenant without sessions", []string{"--tenant", "hooli"}, ""},
		{"unknown project", []string{"--project", "gibtsnicht"}, "gibtsnicht"},
		{"ambiguous project", []string{"--project", "r"}, "ambiguous"},
		{"unknown tenant", []string{"--tenant", "initech"}, "initech"},
		{"project not of the tenant", []string{"--project", "kompass", "--tenant", "globex"}, "kompass"},
		{"empty project", []string{"--project", ""}, "--project"},
		{"empty tenant", []string{"--tenant="}, "--tenant"},
	} {
		r := e.run(t, "", append([]string{"mcp"}, tc.flags...)...)
		if tc.want == "" && r.code != 0 {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if tc.want != "" && (r.code == 0 || !strings.Contains(r.stderr, tc.want)) {
			t.Errorf("%s: %+v, want an error naming %q", tc.name, r, tc.want)
		}
	}
}

// configEnv is App.Getenv with only the config file of e set.
func configEnv(e *testEnv) func(string) string {
	return func(k string) string {
		if k == "TOTAL_RECALL_CONFIG" {
			return e.configPath
		}
		return ""
	}
}

// TestMCPLockFailsClosed: a tool whose command does not read through the
// locked archive gets no result.
func TestMCPLockFailsClosed(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	ev := &env{app: &App{Home: e.dir, Getenv: configEnv(e), Now: func() time.Time { return e.now }},
		g: &globals{}, lock: &mcpLock{project: "kompass"}}
	ev.app.defaults()
	out, failed := ev.runCLI(t.Context(), []string{"version"})
	if !failed || strings.Contains(out, version.Version+"\n") || !strings.Contains(out, "locked") {
		t.Errorf("version under lock = %v %q", failed, out)
	}
}

// TestMCPPrintLocked: mcp print puts the lock into the entry of a harness.
func TestMCPPrintLocked(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	for _, tc := range []struct {
		flags []string
		want  []string
	}{
		{[]string{"--project", "kompass"}, []string{`"args": [`, `"--project"`, `"kompass"`}},
		{[]string{"--tenant", "acme", "--project", "kompass"}, []string{`"--tenant"`, `"acme"`, `"--project"`}},
		{[]string{"--command", "--tenant", "acme"}, []string{"claude mcp add --scope local total-recall -- total-recall mcp --tenant acme"}},
		{[]string{"--command", "--project", "/w/mein kompass"}, []string{`mcp --project '/w/mein kompass'`}},
	} {
		out := e.mustRun(t, append([]string{"mcp", "print"}, tc.flags...)...)
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v lacks %q:\n%s", tc.flags, w, out)
			}
		}
	}
	if r := e.run(t, "", "mcp", "print", "--tenant="); r.code == 0 {
		t.Errorf("empty tenant = %+v", r)
	}
}

// TestMCPLockErrorKindOnCall: a lock that stops resolving while the server
// runs keeps its kind; it is not an archive error.
func TestMCPLockErrorKindOnCall(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, tc := range []struct{ project, kind string }{{"r", ErrKindAmbiguous}, {"gibtsnicht", ErrKindNotFound}} {
		ev := &env{app: &App{Home: e.dir, Getenv: configEnv(e), Now: func() time.Time { return e.now }},
			g: &globals{}, lock: &mcpLock{project: tc.project}}
		ev.app.defaults()
		out, failed := ev.runCLI(t.Context(), []string{"sessions", "--json"})
		if !failed || decode[ErrorJSON](t, out).Error.Kind != tc.kind {
			t.Errorf("%s: %v %s, want kind %s", tc.project, failed, out, tc.kind)
		}
	}
}

// setMemoryTenant assigns want to the memory of the project in /w/name and
// leaves the other memory as the rules have it.
func setMemoryTenant(t *testing.T, e *testEnv, name string, want store.TenantAssignment) {
	t.Helper()
	st, err := store.Open(e.db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.AssignMemoryTenants(t.Context(), func(in store.TenantInput) store.TenantAssignment {
		switch in.Cwd {
		case "/w/" + name:
			return want
		case "/w/wetterwarte":
			return store.TenantAssignment{Tenant: "globex", Source: "rule"}
		}
		return store.TenantAssignment{Tenant: "acme", Source: "rule"}
	})
	if cerr := st.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
}

// TestMCPTenantLockMemory: a server locked to a tenant shows the memory of
// a project only when the memory itself belongs to the tenant, besides all
// sessions of the project. Every tool is checked for the text that only the
// memory has.
func TestMCPTenantLockMemory(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		project string // whose memory gets the assignment
		memory  store.TenantAssignment
		shown   bool
	}{
		{"of the tenant", "kompass", store.TenantAssignment{Tenant: "acme", Source: "rule"}, true},
		{"of another tenant", "kompass", store.TenantAssignment{Tenant: "globex", Source: "rule"}, false},
		{"on the review list", "kompass", store.TenantAssignment{Reason: "ambiguous", Candidates: []string{"acme", "globex"}}, false},
		{"without a tenant", "kompass", store.TenantAssignment{}, false},
		{"of the tenant, sessions of two", "fahrtenbuch", store.TenantAssignment{Tenant: "acme", Source: "rule"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := scopeEnv(t)
			setMemoryTenant(t, e, tc.project, tc.memory)
			marker := "merkblatt" + tc.project
			calls := scopeCalls(sidKompass, "kompass")
			calls["search"] = append(calls["search"],
				map[string]any{"query": marker, "type": "memory"},
				map[string]any{"query": "gemeinsam", "type": "memory", "tenant": "acme"})
			calls["memory"] = append(calls["memory"],
				map[string]any{"tenant": "acme"},
				map[string]any{"project": tc.project})
			calls["handoff"] = append(calls["handoff"],
				map[string]any{"project": tc.project},
				map[string]any{"project": tc.project, "tenant": "acme", "json": true})
			s := &mcpSession{t: t, e: e, args: []string{"--tenant", "acme"}}
			seen := map[string]bool{}
			for _, tool := range mcpTools() {
				for _, a := range calls[tool.Name] {
					content, _ := s.call(tool.Name, a)
					out := strings.Join(content, "\n")
					// Content has the marker; versions and changes of the
					// memory have no content but its key.
					if strings.Contains(out, marker) || strings.Contains(out, `"project_key": "-w-`+tc.project+`"`) {
						seen[tool.Name] = true
						if !tc.shown {
							t.Errorf("%s %v shows the memory: %s", tool.Name, a, out)
						}
					}
				}
			}
			if tc.shown && (!seen["search"] || !seen["memory"] || !seen["handoff"]) {
				t.Errorf("memory of the tenant is missing: %v", seen)
			}
		})
	}
}

// TestMCPTenantLockOldSchema: before schema v18 the memory has no tenant;
// a server locked to a tenant does not open such an archive. A project lock
// does not need it.
func TestMCPTenantLockOldSchema(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE schema_version SET version = ?", store.MemoryTenantVersion-1)
	if cerr := db.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	for _, flags := range [][]string{{"--tenant", "acme"}, {"--tenant", "acme", "--project", "kompass"}} {
		r := e.run(t, "", append([]string{"mcp"}, flags...)...)
		if r.code == 0 || !strings.Contains(r.stderr, "migrate") {
			t.Errorf("%v: start = %+v", flags, r)
		}
		// The same for a call, when the archive was swapped under a
		// running server.
		ev := &env{app: &App{Home: e.dir, Getenv: configEnv(e), Now: func() time.Time { return e.now }, Stderr: io.Discard},
			g: &globals{}, lock: &mcpLock{tenant: "acme"}}
		ev.app.defaults()
		out, failed := ev.runCLI(t.Context(), []string{"memory", "--json"})
		if !failed || decode[ErrorJSON](t, out).Error.Kind != ErrKindDB || !strings.Contains(out, "migrate") {
			t.Errorf("%v: call = %v %s", flags, failed, out)
		}
	}
	if r := e.run(t, "", "mcp", "--project", "kompass"); r.code != 0 {
		t.Errorf("project lock: %+v", r)
	}
}

// mcp print refuses a lock the server would refuse to start with (#630).
func TestMCPPrintChecksLock(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	tests := []struct {
		name string
		args []string
		err  string // "" prints the entry
	}{
		{name: "project", args: []string{"--project", "kompass"}},
		{name: "configured tenant without sessions", args: []string{"--tenant", "hooli"}},
		{name: "unknown project", args: []string{"--project", "nirgendwo"}, err: `"nirgendwo"`},
		{name: "unknown tenant", args: []string{"--tenant", "privat"}, err: `unknown tenant "privat"`},
		{name: "project without the tenant", args: []string{"--project", "wetterwarte", "--tenant", "acme"}, err: `has no session of tenant "acme"`},
		{name: "command line too", args: []string{"--command", "--tenant", "privat"}, err: `unknown tenant "privat"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := e.run(t, "", append([]string{"mcp", "print"}, tt.args...)...)
			if tt.err == "" {
				if r.code != 0 || !strings.Contains(r.stdout, tt.args[len(tt.args)-1]) {
					t.Errorf("result = %+v", r)
				}
				return
			}
			if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, tt.err) {
				t.Errorf("result = %+v", r)
			}
		})
	}
}
