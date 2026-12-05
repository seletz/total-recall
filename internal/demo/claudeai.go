package demo

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/harness/claudeai/aiexport"
)

// The claude.ai export (#502): three chats the developer had in claude.ai
// in September and October, imported from the data export with a mapping
// file. One is mapped to the folder of fahrtenbuch, one belongs to the
// claude.ai project Reiseplanung without folder (it counts under
// /claude.ai/Reiseplanung) and carries an attachment and an uploaded
// photo, one has no project and uses web search. The generator writes the
// export to a temporary directory; the archive names ClaudeAIExport as its
// origin.

// ClaudeAIExport is the data export of claude.ai the archive names as the
// origin of the chats.
const ClaudeAIExport = Home + "/Downloads/data-2026-10-31.zip"

// ClaudeAIQuery is the search of the claude.ai screenshots: only the
// claude.ai chats mention it.
const ClaudeAIQuery = "Pendlerpauschale"

// ClaudeAIProject is the claude.ai project of one chat, without folder.
const ClaudeAIProject = "Reiseplanung"

// ClaudeAIChats are the UUIDs of the chats.
var ClaudeAIChats = []string{
	"a1c4e7f0-2b5d-4e8a-9c3f-6d0b1e4a7c25",
	"b7d2f5a8-3c6e-4f9b-8a1d-7e2c5f8b3d46",
	"c3e6a9d2-4f7b-4a0c-9d2e-8f3a6c9e4b67",
}

// ClaudeAIProjectUUID is the UUID of the claude.ai project Reiseplanung.
const ClaudeAIProjectUUID = "d9f2b5c8-5a8e-4b1d-8e3f-9a4b7d0f5c88"

func aiAt(month time.Month, day, h, m int) time.Time {
	return time.Date(2026, month, day, h, m, 0, 0, Location)
}

// claudeAIPlan returns the chats of the export.
func claudeAIPlan() []aiexport.Conversation {
	t1 := aiAt(time.September, 15, 19, 30)
	t2 := aiAt(time.September, 17, 21, 10)
	t3 := aiAt(time.October, 6, 12, 15)
	return []aiexport.Conversation{
		{UUID: ClaudeAIChats[0], Name: "Fahrtkosten in der Steuererklärung", Model: "claude-sonnet-4-5",
			Created: t1, Updated: t1.Add(12 * time.Minute), Messages: []aiexport.Message{
				{UUID: "a1c4e7f0-0001", Sender: "human", Created: t1, Text: "Wie setze ich die Fahrten aus dem Fahrtenbuch als Pendlerpauschale an?"},
				{UUID: "a1c4e7f0-0002", Sender: "assistant", Created: t1.Add(time.Minute), Blocks: []map[string]any{
					aiexport.TextBlock("Die Pendlerpauschale gilt je Arbeitstag für die einfache Strecke, nicht je Fahrt. Für Dienstfahrten zählt dagegen jede Fahrt.", t1.Add(time.Minute)),
				}},
				{UUID: "a1c4e7f0-0003", Sender: "human", Created: t1.Add(10 * time.Minute), Text: "Kann das Fahrtenbuch beide getrennt ausgeben?"},
				{UUID: "a1c4e7f0-0004", Sender: "assistant", Created: t1.Add(11 * time.Minute), Blocks: []map[string]any{
					aiexport.TextBlock("Ja: Markiere Arbeitswege und Dienstfahrten beim Import und summiere beide getrennt nach Jahr.", t1.Add(11*time.Minute)),
				}},
			}},
		{UUID: ClaudeAIChats[1], Name: "Herbstwanderung planen", Model: "claude-sonnet-4-5",
			ProjectUUID: ClaudeAIProjectUUID,
			Created:     t2, Updated: t2.Add(8 * time.Minute), Messages: []aiexport.Message{
				{UUID: "b7d2f5a8-0001", Sender: "human", Created: t2, Text: "Plane drei Tage im Schwarzwald mit dieser Karte.",
					Attachments: []aiexport.Attachment{{Name: "etappen.txt", Type: "text/plain", Content: "Tag 1: Hausach – Wolfach, 14 km\nTag 2: Wolfach – Schiltach, 17 km\nTag 3: Schiltach – Alpirsbach, 19 km\n"}},
					Files:       []string{"karte.jpg"}},
				{UUID: "b7d2f5a8-0002", Sender: "assistant", Created: t2.Add(time.Minute), Blocks: []map[string]any{
					aiexport.Thinking("Die Etappen stehen im Anhang.", t2.Add(time.Minute)),
					aiexport.TextBlock("Drei Etappen von 14, 17 und 19 km. Am dritten Tag lohnt der frühe Start, Alpirsbach hat abends wenig Busse.", t2.Add(time.Minute+5*time.Second)),
				}},
			}},
		{UUID: ClaudeAIChats[2], Name: "Rezept für sechs Personen", Model: "claude-sonnet-4-5",
			Created: t3, Updated: t3.Add(4 * time.Minute), Messages: []aiexport.Message{
				{UUID: "c3e6a9d2-0001", Sender: "human", Created: t3, Text: "Rechne den Zwiebelkuchen von vier auf sechs Personen um."},
				{UUID: "c3e6a9d2-0002", Sender: "assistant", Created: t3.Add(time.Minute), Blocks: []map[string]any{
					aiexport.ToolUse("web_search", map[string]any{"query": "Zwiebelkuchen Grundrezept Mengen"}, t3.Add(time.Minute)),
					aiexport.ToolResult("web_search", "Grundrezept für eine Form: 1 kg Zwiebeln, 200 g Speck, 4 Eier", t3.Add(time.Minute+5*time.Second)),
					aiexport.TextBlock("Für sechs Personen das Anderthalbfache: 1,5 kg Zwiebeln, 300 g Speck, 6 Eier.", t3.Add(time.Minute+10*time.Second)),
				}},
			}},
	}
}

// claudeAIFolders is the mapping file of the demo: the first chat goes to
// fahrtenbuch.
func claudeAIFolders() map[string]string {
	return map[string]string{ClaudeAIChats[0]: fahrtenbuch.cwd}
}

// writeClaudeAI writes the export below tmp and returns its path.
func writeClaudeAI(tmp string) (string, error) {
	p := filepath.Join(tmp, "claude-ai", "data-2026-10-31.zip")
	if err := aiexport.WriteZip(p, claudeAIPlan(), aiexport.Project{UUID: ClaudeAIProjectUUID, Name: ClaudeAIProject}); err != nil {
		return "", fmt.Errorf("demo: claude.ai: %w", err)
	}
	return p, nil
}
