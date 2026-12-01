package demo

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/harness/opencode/opencodedb"
)

// The OpenCode part of the demo: a few sessions of the fictional developer
// in OpenCode (#428), the third harness, in fahrtenbuch at the end of
// October, on her notebook (host-a of the pool). They are written as an
// OpenCode database (opencodedb) and read by the opencode adapter like a
// real installation; the database lives below the generator's temporary
// directory and is relocated to OpenCodeDB in the archive (relocate).

// OpenCodeDB is the path of OpenCode's database the archive names.
const OpenCodeDB = Home + "/.local/share/opencode/opencode.db"

// OpenCodeSessions are the native IDs of the OpenCode main sessions of the
// demo archive (the subagent of the first is not listed), built the way
// OpenCode builds them (ocID).
var OpenCodeSessions = []string{
	ocID("ses_", ocAt(28, 19, 5), true, "KmSprungDemo01"),
	ocID("ses_", ocAt(30, 18, 40), true, "PdfExportDemo2"),
	ocID("ses_", ocAt(30, 19, 30), true, "PauschaleDemo3"),
}

// ocID builds an OpenCode ID (OpenCode's Identifier.create): prefix, 12
// hex digits of the creation time in milliseconds times 4096 plus a
// counter of 1 (bitwise inverted for descending IDs, which session IDs
// are), and 14 characters that OpenCode draws at random; here a fixed tail.
func ocID(prefix string, t time.Time, descending bool, tail string) string {
	v := uint64(t.UnixMilli())*0x1000 + 1
	if descending {
		v = ^v
	}
	return fmt.Sprintf("%s%012x%s", prefix, v&0xffffffffffff, tail)
}

// OpenCodeQuery finds the OpenCode sessions in a search: the odometer jump.
const OpenCodeQuery = "Kilometersprung"

// OpenCodeModel is the model of the demo's OpenCode sessions.
const OpenCodeModel = "claude-sonnet-4-5"

// ocMessage is one message of an OpenCode session at an offset in seconds
// from the start of the session; done is when an assistant turn finished.
// typ is the message type, data its payload (built by opencodedb); for an
// assistant turn, parts are its rows of session_part and tok its usage.
type ocMessage struct {
	typ      string
	at, done int
	text     string
	parts    []ocPart
	tok      opencodedb.Tokens
	shell    [2]string // command, output
}

// ocPart is one content part of an assistant turn: text, reasoning or a
// tool call (name, input, result; err makes it a failed call).
type ocPart struct {
	kind, text string
	tool       string
	input      map[string]any
	result     string
	err        bool
}

// ocSession is one invented OpenCode session.
type ocSession struct {
	id, parent, title, agent string
	project                  *project
	start                    time.Time
	messages                 []ocMessage
}

func ocAt(day, h, m int) time.Time { return time.Date(2026, time.October, day, h, m, 0, 0, Location) }

// openCodePlan returns the OpenCode sessions.
func openCodePlan() []ocSession {
	t1 := ocAt(28, 19, 5)
	t2 := ocAt(30, 18, 40)
	t3 := ocAt(30, 19, 30)
	return []ocSession{
		{id: OpenCodeSessions[0], title: "Kilometersprung beim Import", agent: "build", project: fahrtenbuch, start: t1,
			messages: []ocMessage{
				{typ: "user", at: 0, text: "Beim Import aus der Tacho-App gibt es einen Kilometersprung nach hinten. Finde die betroffenen Fahrten."},
				{typ: "assistant", at: 3, done: 41, tok: opencodedb.Tokens{Input: 1200, Output: 640, Reasoning: 180, CacheRead: 38400, CacheWrite: 2100},
					parts: []ocPart{
						{kind: "reasoning", text: "Erst die Sortierung im Import ansehen."},
						{kind: "text", text: "Ich suche die Fahrten, bei denen der Kilometerstand kleiner wird."},
						{kind: "tool", tool: "grep", input: map[string]any{"pattern": "odometer", "path": "import"},
							result: "import/tacho.go:42: sort.Slice(trips, byArrival)\nimport/tacho.go:57: t.Odometer = row.Odometer"},
						{kind: "tool", tool: "read", input: map[string]any{"filePath": "import/tacho.go"},
							result: "41\t// trips in the order the app lists them\n42\tsort.Slice(trips, byArrival)"},
						{kind: "text", text: "Der Import sortiert nach Ankunft statt nach Abfahrt. Zwei Fahrten am selben Abend tauschen dadurch die Reihenfolge, daher der Kilometersprung. Ich sortiere nach Abfahrt."},
					}},
				{typ: "shell", at: 120, shell: [2]string{"go test ./import/...", "ok  \tfahrtenbuch/import\t0.318s"}},
				{typ: "user", at: 150, text: "Lass einen Subagenten die alten Monate auf denselben Fehler prüfen."},
				{typ: "assistant", at: 153, done: 410, tok: opencodedb.Tokens{Input: 300, Output: 210, CacheRead: 41800, CacheWrite: 600},
					parts: []ocPart{
						{kind: "tool", tool: "task", input: map[string]any{"description": "Alte Monate prüfen", "prompt": "Prüfe die Fahrten von Januar bis September auf fallende Kilometerstände.", "subagent_type": "general"},
							result: "Im März und im Juni je eine Fahrt mit fallendem Kilometerstand, beide am selben Abend wie die Fahrt davor."},
						{kind: "text", text: "Im März und im Juni gibt es je einen Kilometersprung derselben Art. Mit der neuen Sortierung sind beide weg, wenn du die Monate neu importierst."},
					}},
			}},
		{id: ocID("ses_", t1.Add(155*time.Second), true, "AlteMonateSub1"), parent: OpenCodeSessions[0], title: "Alte Monate prüfen (@general subagent)", agent: "general", project: fahrtenbuch, start: t1.Add(155 * time.Second),
			messages: []ocMessage{
				{typ: "user", at: 0, text: "Prüfe die Fahrten von Januar bis September auf fallende Kilometerstände."},
				{typ: "assistant", at: 2, done: 240, tok: opencodedb.Tokens{Input: 900, Output: 320, CacheRead: 12000, CacheWrite: 1500},
					parts: []ocPart{
						{kind: "tool", tool: "bash", input: map[string]any{"command": "fahrtenbuch check --odometer --from 2026-01 --to 2026-09", "description": "Kilometerstände prüfen"},
							result: "2026-03-12 19:40  km 48211 < 48230\n2026-06-03 21:15  km 51007 < 51019"},
						{kind: "text", text: "Im März und im Juni je eine Fahrt mit fallendem Kilometerstand, beide am selben Abend wie die Fahrt davor."},
					}},
			}},
		{id: OpenCodeSessions[1], title: "Fahrtenbuch als PDF für das Finanzamt", agent: "build", project: fahrtenbuch, start: t2,
			messages: []ocMessage{
				{typ: "user", at: 0, text: "Das Finanzamt will das Fahrtenbuch 2026 als PDF mit Datum, Ziel, Zweck und Kilometern je Fahrt."},
				{typ: "assistant", at: 4, done: 95, tok: opencodedb.Tokens{Input: 2100, Output: 880, Reasoning: 120, CacheRead: 22300, CacheWrite: 3100},
					parts: []ocPart{
						{kind: "text", text: "Ich lege einen Export an, der eine Tabelle je Monat schreibt."},
						{kind: "tool", tool: "write", input: map[string]any{"filePath": "export/pdf.go"}, result: "Wrote file successfully."},
						{kind: "tool", tool: "bash", input: map[string]any{"command": "go build ./...", "description": "Bauen"}, result: "export/pdf.go:31: undefined: pdf.Table", err: true},
						{kind: "tool", tool: "edit", input: map[string]any{"filePath": "export/pdf.go"}, result: "Edit applied successfully."},
						{kind: "text", text: "Fertig: fahrtenbuch export --year 2026 --pdf fahrtenbuch-2026.pdf schreibt je Monat eine Seite mit Summe."},
					}},
			}},
		{id: OpenCodeSessions[2], title: "Kilometerpauschale 2026", agent: "plan", project: fahrtenbuch, start: t3,
			messages: []ocMessage{
				{typ: "user", at: 0, text: "Wie hoch ist die Pauschale je Kilometer, die das Fahrtenbuch für 2026 rechnet, und wo steht sie?"},
				{typ: "assistant", at: 3, done: 30, tok: opencodedb.Tokens{Input: 800, Output: 190, CacheRead: 9100, CacheWrite: 400},
					parts: []ocPart{
						{kind: "tool", tool: "grep", input: map[string]any{"pattern": "PerKM", "path": "."}, result: "tax/rate.go:8: const PerKM = 0.30"},
						{kind: "text", text: "0,30 Euro je Kilometer, als Konstante PerKM in tax/rate.go. Für 2026 gilt sie unverändert."},
					}},
			}},
	}
}

// writeOpenCode writes OpenCode's database below tmp and returns its path.
func writeOpenCode(tmp string) (string, error) {
	path := filepath.Join(tmp, "opencode-data", "opencode", "opencode.db")
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		return "", fmt.Errorf("demo: opencode: %w", err)
	}
	db, err := opencodedb.Create(path)
	if err != nil {
		return "", fmt.Errorf("demo: opencode: %w", err)
	}
	for _, s := range openCodePlan() {
		if err := writeOpenCodeSession(db, s); err != nil {
			_ = db.Close()
			return "", err
		}
	}
	if err := db.Close(); err != nil {
		return "", fmt.Errorf("demo: opencode: %w", err)
	}
	return path, nil
}

func writeOpenCodeSession(db *opencodedb.DB, s ocSession) error {
	start := s.start.UnixMilli()
	ms := func(sec int) int64 { return start + int64(sec)*1000 }
	last := start
	for _, m := range s.messages {
		last = max(last, ms(max(m.at, m.done)))
	}
	if err := db.AddSession(opencodedb.Session{ID: s.id, Parent: s.parent, Dir: s.project.cwd, Title: s.title, Agent: s.agent,
		Model: OpenCodeModel, Created: start, Updated: last}); err != nil {
		return fmt.Errorf("demo: opencode session %s: %w", s.id, err)
	}
	for i, m := range s.messages {
		id := ocID("msg_", time.UnixMilli(ms(m.at)), false, fmt.Sprintf("%s%02d", s.id[len(s.id)-12:], i+1))
		msg := opencodedb.Message{ID: id, Session: s.id, Type: m.typ, Seq: i + 1, Created: ms(m.at)}
		switch m.typ {
		case "user":
			msg.Data = opencodedb.User(ms(m.at), m.text)
		case "shell":
			msg.Data = opencodedb.Shell(ms(m.at), ms(m.at+1), m.shell[0], m.shell[1])
		case "assistant":
			msg.Updated = ms(m.done)
			msg.Data = opencodedb.Assistant(ms(m.at), ms(m.done), OpenCodeModel, m.tok, nil)
		}
		if err := db.AddMessage(msg); err != nil {
			return fmt.Errorf("demo: opencode message %s: %w", id, err)
		}
		// The parts of a turn are spread over its duration, in whole
		// seconds like the other harnesses of the demo.
		for j, p := range m.parts {
			at := ms(m.at + (j+1)*(m.done-m.at)/(len(m.parts)+1))
			part := opencodedb.Part{Message: id, Session: s.id, Ordinal: j, Type: p.kind, Created: at}
			switch p.kind {
			case "text":
				part.Data = opencodedb.Text(p.text)
			case "reasoning":
				part.Data = opencodedb.Reasoning(p.text)
			case "tool":
				call := fmt.Sprintf("call_%s%02d%d", s.id[len(s.id)-8:], i+1, j)
				part.CallID = call
				if p.err {
					part.Data = opencodedb.ToolError(call, p.tool, p.input, p.result, at, at+1000)
				} else {
					part.Data = opencodedb.Tool(call, p.tool, p.input, p.result, at, at+1000)
				}
				part.Updated = at + 1000
			}
			if err := db.AddPart(part); err != nil {
				return fmt.Errorf("demo: opencode part %s/%d: %w", id, j, err)
			}
		}
	}
	return nil
}

// openCodeMove relocates the database written by writeOpenCode to OpenCodeDB.
func openCodeMove(db string) [2]string {
	return [2]string{db, OpenCodeDB}
}

// OpenCodeTokens is the usage of all assistant turns of the OpenCode
// sessions as the plan writes it: the reference for sums over the archive.
func OpenCodeTokens() opencodedb.Tokens {
	var t opencodedb.Tokens
	for _, s := range openCodePlan() {
		for _, m := range s.messages {
			t.Input += m.tok.Input
			t.Output += m.tok.Output
			t.Reasoning += m.tok.Reasoning
			t.CacheRead += m.tok.CacheRead
			t.CacheWrite += m.tok.CacheWrite
		}
	}
	return t
}
