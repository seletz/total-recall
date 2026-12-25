package crush

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
	"github.com/seletz/total-recall/internal/model"
)

var (
	_ harness.ToolInputer = (*Adapter)(nil)
	_ harness.ToolTexter  = (*Adapter)(nil)
)

// TestToolUseText: a tool call is stored with its path or command, as for
// Claude Code, not with the JSON of its arguments (#582).
func TestToolUseText(t *testing.T) {
	long := "echo " + strings.Repeat("x", 2000)
	for _, tc := range []struct{ name, tool, input, want string }{
		{"file", "edit", `{"file_path":"a/b.go","old_string":"x","new_string":"y"}`, "a/b.go"},
		{"command", "bash", `{"command":"go test ./...","description":"Test"}`, "go test ./..."},
		{"path before pattern", "grep", `{"pattern":"const","path":"sensor"}`, "sensor"},
		{"pattern only", "glob", `{"pattern":"**/*.go"}`, "**/*.go"},
		{"prompt", "agent", `{"prompt":"Prüfe alles."}`, "Prüfe alles."},
		{"no known field", "job_output", "{\"shell_id\": \"1\"}", `{"shell_id":"1"}`},
		{"not JSON", "bash", `{"command":"ls`, `{"command":"ls`},
		{"cut", "bash", `{"command":"` + long + `"}`, long[:DefaultToolInputMaxBytes] + model.TruncMark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := layout{t.TempDir()}
			writeProjects(t, l, "kompass")
			db := mustDB(t, l.db("kompass"))
			must(t, db.AddSession(crushdb.Session{ID: "s1", CreatedAt: t0}))
			add(t, db, crushdb.Message{ID: "m1", SessionID: "s1", Role: "assistant", CreatedAt: t0, FinishedAt: t0 + 1,
				Parts: []crushdb.Part{crushdb.ToolCall("c", tc.tool, tc.input), crushdb.Finish("tool_use", t0+1)}})
			a := l.adapter()
			recs, _ := parseAll(t, a, l.db("kompass"), 0)
			e := events(recs)["crush:m1#0"]
			if e.Text != tc.want {
				t.Fatalf("text = %q, want %q", e.Text, tc.want)
			}
			// reindex: the same text from the raw record, whatever is stored.
			old := model.Event{ID: e.ID, Raw: e.Raw, Text: cut(tc.input, DefaultToolInputMaxBytes)}
			if got, ok := a.ToolText(old); !ok || got != tc.want {
				t.Errorf("ToolText(raw) = %q, %v, want %q", got, ok, tc.want)
			}
		})
	}
}

// Without the raw record the stored JSON is enough, unless it was cut.
func TestToolTextWithoutRaw(t *testing.T) {
	a := New(t.TempDir())
	for _, tc := range []struct {
		name, text, want string
		ok               bool
	}{
		{"old JSON", `{"file_path":"a.go"}`, "a.go", true},
		{"already a path", "a.go", "a.go", true},
		{"already a command", "{ echo a; }", "{ echo a; }", true},
		{"cut JSON", `{"file_path":"a.go","old_string":"x` + model.TruncMark, "", false},
		{"cut command", "echo x" + model.TruncMark, "echo x" + model.TruncMark, true},
	} {
		got, ok := a.ToolText(model.Event{ID: "crush:m1#0", Text: tc.text})
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("%s: ToolText = %q, %v, want %q, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// ToolInput gives the whole input of a call, for the dispatch index.
func TestToolInput(t *testing.T) {
	long := "echo " + strings.Repeat("x", 2000)
	raw := `{"id":"m1","parts":[{"type":"text","data":{"text":"a"}},{"type":"tool_call","data":{"name":"bash","input":"{\\"command\\":\\"` + long + `\\"}"}}]}`
	raw = strings.ReplaceAll(raw, `\\"`, `\"`)
	a := New(t.TempDir())
	if got, ok := a.ToolInput(model.Event{ID: "crush:m1#1", Raw: raw}); !ok || got != long {
		t.Errorf("ToolInput = %d bytes, %v", len(got), ok)
	}
	for _, id := range []string{"crush:m1#0", "crush:m1#9", "crush:m1"} {
		if _, ok := a.ToolInput(model.Event{ID: id, Raw: raw}); ok {
			t.Errorf("ToolInput(%s) is no tool call", id)
		}
	}
}
