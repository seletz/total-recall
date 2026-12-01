package demo

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

// The Crush part of the demo: a few sessions of the fictional developer
// in Crush (#429), the second harness, in wetterwarte at the end of
// October, on the agent box (host-b of the pool). They are written as Crush databases (crushdb) and read by the
// crush adapter like a real installation: projects.json names the
// fictional project directories, the databases live below the generator's
// temporary directory and are relocated to <project>/.crush/crush.db in the
// archive (relocate).

// CrushData is Crush's global data directory the archive names.
const CrushData = Home + "/.local/share/crush"

// CrushSessions are the native IDs of the Crush sessions of the demo
// archive (main sessions; the subagent of the first is not listed).
var CrushSessions = []string{
	"c4a1a001-0001-4000-8000-000000000001",
	"c4a1b002-0002-4000-8000-000000000002",
	"c4a1c003-0003-4000-8000-000000000003",
}

// CrushQuery finds the Crush sessions in a search: the rain sensor.
const CrushQuery = "Regensensor"

// crushMessage is one message of a Crush session, at an offset in seconds
// from the start of the session; done is the offset at which it finished.
type crushMessage struct {
	role     string
	at, done int
	parts    []crushdb.Part
}

// crushSession is one invented Crush session.
type crushSession struct {
	id, parent, title string
	project           *project
	start             time.Time
	model             string
	promptTokens      int64
	completionTokens  int64
	cost              float64
	messages          []crushMessage
	// files are the file versions Crush kept in the session (table files),
	// at an offset in seconds from the start.
	files []crushFile
}

// crushFile is one version of a file in a Crush session.
type crushFile struct {
	at      int
	path    string
	version int64
	content string
}

// CrushFileQuery finds a file version of the Crush demo sessions by its
// content (search --type file): the rain sensor's configured offset.
const CrushFileQuery = "RainOffset"

func crushAt(month time.Month, day, h, m int) time.Time {
	return time.Date(2026, month, day, h, m, 0, 0, Location)
}

// crushPlan returns the Crush sessions, ordered as Crush writes them.
func crushPlan() []crushSession {
	t1 := crushAt(time.October, 27, 20, 10)
	t2 := crushAt(time.October, 29, 21, 20)
	t3 := crushAt(time.October, 30, 21, 0)
	return []crushSession{
		{id: CrushSessions[0], title: "Regensensor kalibrieren", project: wetterwarte, start: t1, model: "glm-5",
			promptTokens: 48200, completionTokens: 5310, cost: 0.21,
			messages: []crushMessage{
				{"user", 0, 0, []crushdb.Part{crushdb.Text("Der Regensensor auf dem Dach meldet bei Sonne 0,2 mm. Kalibriere den Nullpunkt."), crushdb.Finish("stop", 0)}},
				{"assistant", 4, 12, []crushdb.Part{crushdb.Reasoning("Erst die Kalibrierung im Treiber lesen."), crushdb.Text("Ich lese zuerst den Treiber des Sensors."),
					crushdb.ToolCall("call-rain-1", "view", `{"file_path":"sensor/rain.go"}`), crushdb.Finish("tool_use", 12)}},
				{"tool", 13, 13, []crushdb.Part{crushdb.ToolResult("call-rain-1", "view", "package sensor\n\n// offsetMM is subtracted from every reading.\nconst offsetMM = 0.0\n"), crushdb.Finish("stop", 13)}},
				{"assistant", 15, 70, []crushdb.Part{crushdb.Text("Der Nullpunkt ist fest auf 0. Ich lese ihn jetzt aus der Konfiguration und ziehe ihn ab; bei Sonne meldet der Sensor 0,0 mm."),
					crushdb.ToolCall("call-rain-2", "edit", `{"file_path":"sensor/rain.go","old_string":"const offsetMM = 0.0","new_string":"var offsetMM = config.RainOffset()"}`), crushdb.Finish("tool_use", 70)}},
				{"tool", 72, 72, []crushdb.Part{crushdb.ToolResult("call-rain-2", "edit", "Edited sensor/rain.go"), crushdb.Finish("stop", 72)}},
				{"user", 300, 300, []crushdb.Part{crushdb.Shell("go test ./sensor/...", "ok  \twetterwarte/sensor\t0.412s", 0), crushdb.Finish("stop", 300)}},
				{"user", 330, 330, []crushdb.Part{crushdb.Text("Lass einen Subagenten die anderen Sensoren auf denselben Fehler prüfen."), crushdb.Finish("stop", 330)}},
				{"assistant", 334, 340, []crushdb.Part{crushdb.ToolCall("call-rain-3", "agent", `{"prompt":"Prüfe alle Sensoren in sensor/ auf feste Nullpunkte."}`), crushdb.Finish("tool_use", 340)}},
				{"tool", 520, 520, []crushdb.Part{crushdb.ToolResult("call-rain-3", "agent", "Nur der Windmesser hat ebenfalls einen festen Nullpunkt (sensor/wind.go)."), crushdb.Finish("stop", 520)}},
				{"assistant", 522, 560, []crushdb.Part{crushdb.Text("Der Windmesser hat denselben Fehler. Soll ich ihn genauso umstellen?"), crushdb.Finish("end_turn", 560)}},
			},
			files: []crushFile{
				{13, Home + "/src/wetterwarte/sensor/rain.go", 0, "package sensor\n\n// offsetMM is subtracted from every reading.\nconst offsetMM = 0.0\n"},
				{72, Home + "/src/wetterwarte/sensor/rain.go", 1, "package sensor\n\nimport \"wetterwarte/config\"\n\n// offsetMM is subtracted from every reading.\nvar offsetMM = config.RainOffset()\n"},
			}},
		{id: "call-rain-3", parent: CrushSessions[0], title: "Sensoren prüfen", project: wetterwarte, start: t1.Add(341 * time.Second), model: "glm-5",
			messages: []crushMessage{
				{"user", 0, 0, []crushdb.Part{crushdb.Text("Prüfe alle Sensoren in sensor/ auf feste Nullpunkte."), crushdb.Finish("stop", 0)}},
				{"assistant", 2, 9, []crushdb.Part{crushdb.ToolCall("call-sub-1", "grep", `{"pattern":"const offset","path":"sensor"}`), crushdb.Finish("tool_use", 9)}},
				{"tool", 10, 10, []crushdb.Part{crushdb.ToolResult("call-sub-1", "grep", "sensor/rain.go:4: const offsetMM = 0.0\nsensor/wind.go:7: const offsetKMH = 0.0"), crushdb.Finish("stop", 10)}},
				{"assistant", 12, 170, []crushdb.Part{crushdb.Text("Nur der Windmesser hat ebenfalls einen festen Nullpunkt (sensor/wind.go)."), crushdb.Finish("end_turn", 170)}},
			}},
		{id: CrushSessions[1], title: "CSV-Export der Messwerte", project: wetterwarte, start: t2, model: "glm-5",
			promptTokens: 31800, completionTokens: 4020, cost: 0.14,
			messages: []crushMessage{
				{"user", 0, 0, []crushdb.Part{crushdb.Text("Der Wetterdienst will die Messwerte als CSV mit Zeit, Sensor und Wert. Bau einen Export."), crushdb.Finish("stop", 0)}},
				{"assistant", 5, 40, []crushdb.Part{crushdb.Text("Ich lege einen Befehl export an, der die Messwerte eines Tages als CSV schreibt."),
					crushdb.ToolCall("call-csv-1", "write", `{"file_path":"cmd/export.go"}`), crushdb.Finish("tool_use", 40)}},
				{"tool", 41, 41, []crushdb.Part{crushdb.ToolResult("call-csv-1", "write", "Wrote cmd/export.go"), crushdb.Finish("stop", 41)}},
				{"assistant", 43, 95, []crushdb.Part{crushdb.Text("Fertig: wetterwarte export --day 2026-10-29 > messwerte.csv schreibt eine Zeile je Messung, Werte mit Komma."), crushdb.Finish("end_turn", 95)}},
				{"user", 600, 600, []crushdb.Part{crushdb.Text("Die Tagessumme des Regensensors fehlt noch in der letzten Zeile."), crushdb.Finish("stop", 600)}},
				{"assistant", 604, 650, []crushdb.Part{crushdb.Text("Die letzte Zeile trägt jetzt die Tagessumme des Regensensors in mm."), crushdb.Finish("end_turn", 650)}},
			}},
		{id: CrushSessions[2], title: "Grafana-Panel für Niederschlag", project: wetterwarte, start: t3, model: "qwen3-coder",
			promptTokens: 22400, completionTokens: 2600, cost: 0.06,
			messages: []crushMessage{
				{"user", 0, 0, []crushdb.Part{crushdb.Text("Ein Panel mit dem Niederschlag der letzten 24 Stunden je Sensor, bitte."), crushdb.Finish("stop", 0)}},
				{"assistant", 6, 80, []crushdb.Part{crushdb.Text("Ich ergänze das Dashboard um ein Balkendiagramm rain_mm je Stunde, gruppiert nach Sensor."),
					crushdb.ToolCall("call-graf-1", "edit", `{"file_path":"grafana/wetter.json"}`), crushdb.Finish("tool_use", 80)}},
				{"tool", 81, 81, []crushdb.Part{crushdb.ToolResult("call-graf-1", "edit", "Edited grafana/wetter.json"), crushdb.Finish("stop", 81)}},
				{"assistant", 83, 120, []crushdb.Part{crushdb.Text("Das Panel ist drin; der Regensensor vom Dach steht jetzt bei 0,0 mm, wenn es trocken ist."), crushdb.Finish("end_turn", 120)}},
			},
			files: []crushFile{
				{81, Home + "/src/wetterwarte/grafana/wetter.json", 0, "{\n  \"title\": \"Wetter\",\n  \"panels\": [{\"title\": \"Niederschlag 24h\", \"type\": \"barchart\", \"targets\": [{\"expr\": \"sum by (sensor) (rain_mm)\"}]}]\n}\n"},
			}},
	}
}

// crushDir is where the databases of a project live below the generator's
// temporary directory: <tmp>/crush/<project key>/.crush/crush.db. relocate
// maps <tmp>/crush to Home/src, so a source becomes
// <project>/.crush/crush.db in the archive.
func crushDir(tmp string, p *project) string {
	return filepath.Join(tmp, "crush", p.key, ".crush")
}

// writeCrush writes the Crush databases and projects.json below tmp and
// returns Crush's data directory.
func writeCrush(tmp string) (string, error) {
	data := filepath.Join(tmp, "crush-data")
	if err := os.RemoveAll(filepath.Join(tmp, "crush")); err != nil {
		return "", fmt.Errorf("demo: crush: %w", err)
	}
	dbs := map[*project]*crushdb.DB{}
	var list []crushdb.Project
	var order []*project
	for _, s := range crushPlan() {
		if dbs[s.project] == nil {
			db, err := crushdb.Create(filepath.Join(crushDir(tmp, s.project), "crush.db"))
			if err != nil {
				return "", fmt.Errorf("demo: crush: %w", err)
			}
			dbs[s.project] = db
			order = append(order, s.project)
			list = append(list, crushdb.Project{Path: s.project.cwd, DataDir: crushDir(tmp, s.project), LastAccessed: Last})
		}
		if err := writeCrushSession(dbs[s.project], s); err != nil {
			return "", err
		}
	}
	for _, p := range order {
		if err := dbs[p].Close(); err != nil {
			return "", fmt.Errorf("demo: crush: %w", err)
		}
	}
	if err := crushdb.WriteProjects(data, list); err != nil {
		return "", fmt.Errorf("demo: crush: %w", err)
	}
	return data, nil
}

func writeCrushSession(db *crushdb.DB, s crushSession) error {
	start := s.start.Unix()
	last := start
	for _, m := range s.messages {
		last = max(last, start+int64(m.done))
	}
	if err := db.AddSession(crushdb.Session{ID: s.id, ParentID: s.parent, Title: s.title, CreatedAt: start, UpdatedAt: last,
		PromptTokens: s.promptTokens, CompletionTokens: s.completionTokens, Cost: s.cost}); err != nil {
		return fmt.Errorf("demo: crush session %s: %w", s.id, err)
	}
	for i, m := range s.messages {
		parts := make([]crushdb.Part, len(m.parts))
		for j, p := range m.parts {
			if f, ok := p.Data.(crushdb.FinishData); ok {
				f.Time = start + f.Time // finish times are offsets in the plan
				p.Data = f
			}
			parts[j] = p
		}
		msg := crushdb.Message{ID: fmt.Sprintf("%s-m%02d", s.id, i+1), SessionID: s.id, Role: m.role, Parts: parts,
			CreatedAt: start + int64(m.at), UpdatedAt: start + int64(m.done)}
		if m.role == "assistant" {
			msg.Model, msg.Provider, msg.FinishedAt = s.model, "openrouter", start+int64(m.done)
		}
		if _, err := db.AddMessage(msg); err != nil {
			return fmt.Errorf("demo: crush message %s: %w", msg.ID, err)
		}
	}
	for i, f := range s.files {
		if err := db.AddFile(crushdb.File{ID: fmt.Sprintf("%s-f%02d", s.id, i+1), SessionID: s.id, Path: f.path, Content: f.content,
			Version: f.version, CreatedAt: start + int64(f.at)}); err != nil {
			return fmt.Errorf("demo: crush file %s: %w", f.path, err)
		}
	}
	return nil
}

// CrushFileVersions returns the number of file versions per Crush session
// of the demo, by session ID.
func CrushFileVersions() map[string]int {
	out := map[string]int{}
	for _, s := range crushPlan() {
		if len(s.files) > 0 {
			out[s.id] = len(s.files)
		}
	}
	return out
}
