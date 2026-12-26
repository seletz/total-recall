package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/mcp"
	"github.com/seletz/total-recall/internal/skill"
)

// TestMCPHandoffMatchesCLI: the tool returns the document of the command,
// or its JSON.
func TestMCPHandoffMatchesCLI(t *testing.T) {
	t.Parallel()
	s, e := demoMCP(t)
	for _, tc := range []struct {
		name string
		args map[string]any
		cli  []string
	}{
		{"markdown", map[string]any{"project": "wetterwarte"}, []string{"wetterwarte"}},
		{"tenant and user notes", map[string]any{"project": "kompass", "tenant": "acme", "include_user": true}, []string{"kompass", "--tenant=acme", "--include-user"}},
		{"smaller", map[string]any{"project": "kompass", "sessions": 3, "max_bytes": 3000}, []string{"kompass", "--sessions=3", "--max-bytes=3000"}},
		{"json", map[string]any{"project": "fahrtenbuch", "sessions": 2, "json": true}, []string{"fahrtenbuch", "--sessions=2", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, isErr := s.call("handoff", tc.args)
			if isErr || len(got) != 1 {
				t.Fatalf("isError=%v: %v", isErr, got)
			}
			if want := strings.TrimSpace(e.mustRun(t, append(append(s.args, "handoff"), tc.cli...)...)); got[0] != want {
				t.Errorf("tool output differs from CLI\n tool: %.300s\n  cli: %.300s", got[0], want)
			}
		})
	}
}

func TestMCPHandoffErrors(t *testing.T) {
	t.Parallel()
	s, _ := demoMCP(t)
	for _, tc := range []struct {
		name string
		args map[string]any
		kind string
		want string
	}{
		{"unknown project", map[string]any{"project": "gibtsnicht"}, ErrKindNotFound, "gibtsnicht"},
		{"several projects", map[string]any{"project": "te"}, ErrKindAmbiguous, "wetterwarte"},
		{"no project here", map[string]any{}, ErrKindNotFound, "name one"},
		{"limit with json", map[string]any{"project": "kompass", "json": true, "max_bytes": 9000}, ErrKindUsage, `argument "max_bytes"`},
		{"larger than a result", map[string]any{"project": "kompass", "max_bytes": 1 << 20}, ErrKindUsage, `"max_bytes"`},
		{"flag-like project is data", map[string]any{"project": "--help"}, ErrKindNotFound, "--help"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, isErr := s.call("handoff", tc.args)
			if !isErr {
				t.Fatalf("no error: %.200v", got)
			}
			if e := decode[ErrorJSON](t, got[0]).Error; e.Kind != tc.kind || !strings.Contains(e.Message, tc.want) {
				t.Errorf("error = %+v, want kind %s naming %q", e, tc.kind, tc.want)
			}
		})
	}
}

// TestMCPHandoffDefaultProject: without project it is the one of the
// directory the harness started the server in, on a server locked to a
// project always that one.
func TestMCPHandoffDefaultProject(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, tc := range []struct {
		name, cwd string
		flags     []string
		want      string
	}{
		{"directory", "/w/wetterwarte", nil, "wetterwarte"},
		{"locked", "/w/nirgends", []string{"--project", "kompass"}, "kompass"},
		{"locked, other directory", "/w/wetterwarte", []string{"--project", "kompass"}, "kompass"},
	} {
		e.cwd = tc.cwd
		got, isErr := (&mcpSession{t: t, e: e, args: tc.flags}).call("handoff", map[string]any{})
		if head, _, _ := strings.Cut(got[0], "\n"); isErr || !strings.HasPrefix(head, "# Handoff: ") || !strings.HasSuffix(head, tc.want) {
			t.Errorf("%s: isError=%v %.200q, want %s", tc.name, isErr, got[0], tc.want)
		}
	}
}

// TestMCPHandoffTenantLockHidesForeignMemory: fahrtenbuch has sessions of
// acme and globex and a memory that belongs to acme by its path. A server
// locked to globex hands over its own session and nothing of that memory.
func TestMCPHandoffTenantLockHidesForeignMemory(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	e.memFile(t, "-w-fahrtenbuch", "notiz.md", "Fahrtwind-Notiz nur fuer acme\n", time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC))
	e.mustRun(t, "ingest", "--all")
	for _, flags := range [][]string{{"--tenant", "globex"}, {"--tenant", "globex", "--project", "fahrtenbuch"}} {
		s := &mcpSession{t: t, e: e, args: flags}
		for _, asJSON := range []bool{false, true} {
			got, isErr := s.call("handoff", map[string]any{"project": "fahrtenbuch", "json": asJSON})
			out := strings.Join(got, "\n")
			if isErr || !strings.Contains(out, "fahrtziel") {
				t.Fatalf("%v json=%v: isError=%v %s", flags, asJSON, isErr, out)
			}
			for _, hidden := range []string{"ahrtwind", "notiz.md", "acme", sidFahrtA} {
				if strings.Contains(out, hidden) {
					t.Errorf("%v json=%v leaks %q:\n%s", flags, asJSON, hidden, out)
				}
			}
		}
	}
}

// TestMCPLockedHandoffRefusesForeignProject: the project is an argument of
// the command, not a flag; the lock names it all the same.
func TestMCPLockedHandoffRefusesForeignProject(t *testing.T) {
	t.Parallel()
	e := scopeEnv(t)
	for _, flags := range [][]string{{"--project", "wetterwarte"}, {"--tenant", "globex"}} {
		got, isErr := (&mcpSession{t: t, e: e, args: flags}).call("handoff", map[string]any{"project": "kompass"})
		if !isErr {
			t.Fatalf("%v: no error: %v", flags, got)
		}
		er := decode[ErrorJSON](t, got[0]).Error
		if er.Kind != ErrKindUsage || !strings.Contains(er.Message, "locked to") || !strings.Contains(er.Message, `argument "project" "kompass"`) {
			t.Errorf("%v: %+v", flags, er)
		}
	}
}

// TestMCPHandoffLargeJSON: the uncut JSON may exceed a result. It then
// loses entries of lists without a sum and the ends of texts, and says so.
func TestMCPHandoffLargeJSON(t *testing.T) {
	t.Parallel()
	h := HandoffJSON{Project: "kompass", Sessions: 1, Harnesses: []HandoffHarnessJSON{{"claude", 1}}, Window: HandoffWindowJSON{Sessions: 1},
		LatestSessions: []HandoffSessionJSON{{ID: "claude:1", LastAnswer: NullString(strings.Repeat("Antwort ", 6000))}}}
	for i := range 2000 {
		h.Commands = append(h.Commands, HandoffCommandJSON{fmt.Sprintf("go test ./internal/paket%d", i), 1})
	}
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	srv := &mcp.Server{Tools: mcpTools(), Run: func(_ context.Context, _ []string) (string, bool) { return string(b), false }}
	var res struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal(srv.Handle(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"handoff","arguments":{"project":"kompass","json":true}}}`)), &res); err != nil {
		t.Fatal(err)
	}
	c := res.Result.Content
	if res.Result.IsError || len(c) != 2 || len(c[0].Text) > mcp.DefaultMaxBytes {
		t.Fatalf("isError=%v, %d items: %.300v", res.Result.IsError, len(c), c)
	}
	if got := decode[HandoffJSON](t, c[0].Text); got.Sessions != 1 || len(got.Harnesses) != 1 || len(got.LatestSessions) != 1 {
		t.Errorf("sums or sessions lost: %.300s", c[0].Text)
	}
	if hint := decode[mcp.Hint](t, c[1].Text); !hint.Truncated || !strings.Contains(hint.Hint, "commands") || !strings.Contains(hint.Hint, "without json") {
		t.Errorf("hint = %+v", hint)
	}
}

// TestSkillHandoff: the skill says when to ask for a handoff and how to
// propose an AGENTS.md from it.
func TestSkillHandoff(t *testing.T) {
	t.Parallel()
	text := skill.Text()
	i := strings.Index(text, "## Taking over a project")
	j := strings.Index(text, "## Output contract")
	if i < 0 || j < i {
		t.Fatal("SKILL.md has no section on taking over a project before the output contract")
	}
	for _, want := range []string{"total-recall handoff", "`handoff`", "AGENTS.md", "--include-user", "--tenant", "do not commit"} {
		if !strings.Contains(strings.ToLower(text[i:j]), strings.ToLower(want)) {
			t.Errorf("the section lacks %q", want)
		}
	}
}
