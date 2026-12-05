package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/testfixture"
)

// Cowork, the agent mode of Claude Desktop (#499): three sessions Claude
// Desktop kept locally in early August (before the vacation), before Cowork moved to the cloud, and
// one that ran in the cloud and left only its metadata. The developer
// connected the folder of a project to each; one session has a subagent,
// one a memory file. The generator writes the sessions directory to a
// temporary directory; the archive names CoworkDir as their origin.

// CoworkDir is the local-agent-mode-sessions directory of Claude Desktop
// the archive names as the origin of the Cowork transcripts.
const CoworkDir = Home + "/Library/Application Support/Claude/local-agent-mode-sessions"

// coworkOrg is the account and organization directory below CoworkDir.
const coworkOrg = "a0a0a0a0-0000-4000-8000-00000000c0de/b0b0b0b0-0000-4000-8000-00000000c0de"

// CoworkQuery is the search of the Cowork screenshots: only the Cowork
// sessions mention it.
const CoworkQuery = "Tankbelege"

// cwTurn is one exchange: the prompt and the answer, optionally with a
// tool call and its result in between.
type cwTurn struct {
	at             time.Time
	prompt, answer string
	tool, command  string
	output         string
}

// cwSession is one Cowork session as Claude Desktop keeps it.
type cwSession struct {
	local, cli, title string
	// folder is the connected folder ("" for none); vm the cwd inside the
	// VM that the transcript records.
	folder, vm string
	turns      []cwTurn
	// subagent are the turns of a subagent of the first turn, with its
	// agent name.
	subagent     []cwTurn
	subagentName string
	// memory is a memory file of the session's project (path, content).
	memory [2]string
	// cloud: the session ran in the cloud and has no local transcript.
	cloud bool
}

func cwAt(day, h, m int) time.Time { return time.Date(2026, time.August, day, h, m, 0, 0, Location) }

// CoworkSessions are the native IDs of the local Cowork sessions.
var CoworkSessions = []string{
	"7f3c9a21-4b6e-4d8a-9e2f-1a5c8b3d7e01",
	"2d8e5b47-9c1a-4f3e-8b6d-4e9a2c7f1b02",
	"c4a9e1f6-3b7d-4a2c-9f8e-6d1b5a3c8e03",
}

func coworkPlan() []cwSession {
	return []cwSession{
		{local: "local_c0de1000-0000-4000-8000-000000000001", cli: CoworkSessions[0], title: "Tankbelege des Monats zusammenfassen",
			folder: fahrtenbuch.cwd, vm: "/sessions/stilles-ufer",
			turns: []cwTurn{
				{at: cwAt(4, 9, 10), prompt: "Fasse die Tankbelege vom Juli aus belege.csv zusammen",
					tool: "Bash", command: "wc -l belege.csv", output: "9 belege.csv",
					answer: "Acht Tankbelege im Juli, zusammen 412 Liter und 731,40 Euro; der teuerste am 23. Juli."},
				{at: cwAt(4, 9, 24), prompt: "Schreib daraus eine Notiz fürs Fahrtenbuch",
					answer: "Die Notiz liegt in outputs/tankbelege-juli.md, mit Litern, Kosten und Verbrauch je 100 km."},
			},
			subagent: []cwTurn{{at: cwAt(4, 9, 12), prompt: "Prüfe die Tankbelege auf Lücken im Datum",
				answer: "Keine Lücke länger als neun Tage."}},
			subagentName: "belege-pruefen",
			memory:       [2]string{"MEMORY.md", "# Memory\n- Tankbelege stehen in belege.csv, eine Zeile je Beleg.\n"},
		},
		{local: "local_c0de1000-0000-4000-8000-000000000002", cli: CoworkSessions[1], title: "Packliste für den Herbsturlaub",
			folder: notizen.cwd, vm: "/sessions/heller-weg",
			turns: []cwTurn{
				{at: cwAt(5, 20, 5), prompt: "Mach aus meinen Notizen eine Packliste für zehn Tage Herbsturlaub",
					tool: "Read", command: "urlaub.md", output: "Wandern, zwei Regentage, Zug",
					answer: "Die Packliste steht in outputs/packliste.md, sortiert nach Rucksack und Koffer."},
			},
		},
		{local: "local_c0de1000-0000-4000-8000-000000000003", cli: CoworkSessions[2], title: "Lesenotizen nach Themen sortieren",
			folder: notizen.cwd, vm: "/sessions/ruhiger-hain",
			turns: []cwTurn{
				{at: cwAt(6, 10, 30), prompt: "Sortiere die Lesenotizen nach Themen",
					answer: "Vier Themen: Wetter, Karten, Werkzeuge, Sonstiges. Die sortierte Fassung liegt in outputs/lesenotizen.md."},
				{at: cwAt(6, 10, 41), prompt: "Gut, danke",
					answer: "Gern."},
			},
		},
		{local: "local_c0de1000-0000-4000-8000-000000000004", cli: "e8b2d4f7-1c9a-4e6b-a3d5-9f7c2e1b4a04", title: "Tankbelege vom August",
			folder: fahrtenbuch.cwd, cloud: true},
	}
}

// writeCowork writes Claude Desktop's sessions directory below tmp and
// returns its path.
func writeCowork(tmp string) (string, error) {
	dir := filepath.Join(tmp, "cowork", "local-agent-mode-sessions")
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("demo: cowork: %w", err)
	}
	org := filepath.Join(dir, filepath.FromSlash(coworkOrg))
	for _, s := range coworkPlan() {
		if err := writeCoworkSession(org, s); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func writeCoworkSession(org string, s cwSession) error {
	created := time.Date(2026, time.September, 22, 9, 0, 0, 0, Location)
	if len(s.turns) > 0 {
		created = s.turns[0].at
	}
	folders := []string{}
	if s.folder != "" {
		folders = append(folders, s.folder)
	}
	meta, err := json.MarshalIndent(map[string]any{
		"sessionId": s.local, "cliSessionId": s.cli, "title": s.title, "cwd": s.vm,
		"userSelectedFolders": folders, "createdAt": created.UnixMilli(), "lastActivityAt": created.UnixMilli(),
		"model": "claude-sonnet", "isArchived": false,
		// What a real metadata file carries besides; the adapter never reads it.
		"accountName": "Mara", "emailAddress": "mara@example.invalid", "systemPrompt": "Du bist Cowork.",
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := cwWrite(filepath.Join(org, s.local+".json"), string(meta)+"\n"); err != nil {
		return err
	}
	if s.cloud {
		return nil
	}
	projects := filepath.Join(org, s.local, ".claude", "projects", projectDir(s.vm))
	if err := cwWrite(filepath.Join(projects, s.cli+".jsonl"), cwLines(s.cli, s.vm, s.turns, "")); err != nil {
		return err
	}
	if len(s.subagent) > 0 {
		agent := "a" + s.cli[len(s.cli)-12:] + "00001"
		p := filepath.Join(projects, s.cli, "subagents", "agent-"+agent+".jsonl")
		lines := cwLines(s.cli, s.vm, s.subagent, agent) +
			testfixture.Join(testfixture.Line{"type": "agent-name", "agentName": s.subagentName, "sessionId": s.cli, "agentId": agent})
		if err := cwWrite(p, lines); err != nil {
			return err
		}
	}
	if s.memory[0] != "" {
		files := []memoryFile{{path: s.memory[0], content: s.memory[1], mtime: s.turns[len(s.turns)-1].at.Add(time.Minute)}}
		if err := writeMemoryFiles(filepath.Join(projects, "memory"), files); err != nil {
			return err
		}
	}
	// What Cowork wrote for the user; not read.
	return cwWrite(filepath.Join(org, s.local, "outputs", ".keep"), "")
}

// cwLines renders turns as Claude Code transcript lines of session sid;
// agent marks the lines of a subagent.
func cwLines(sid, cwd string, turns []cwTurn, agent string) string {
	var lines []testfixture.Line
	u := newUsage(agent != "")
	for i, t := range turns {
		id := func(n int) string { return fmt.Sprintf("%s-%s%02d%d", sid[len(sid)-4:], agent, i, n) }
		ts := func(sec int) string {
			return t.at.Add(time.Duration(sec) * time.Second).UTC().Format("2006-01-02T15:04:05.000Z")
		}
		lines = append(lines, testfixture.User(sid, id(0), ts(0), cwd, t.prompt))
		u.add(t.prompt)
		next := 20
		if t.tool != "" {
			use := testfixture.ToolUse(sid, id(1), ts(15), cwd, t.tool, t.command)
			u.apply(use, t.at.Add(15*time.Second), t.command)
			lines = append(lines, use, testfixture.ToolResult(sid, id(2), ts(18), cwd, id(1), t.output))
			u.add(t.output)
			next = 40
		}
		answer := testfixture.Assistant(sid, id(3), ts(next), cwd, t.answer)
		u.apply(answer, t.at.Add(time.Duration(next)*time.Second), t.answer)
		lines = append(lines, answer)
	}
	if agent != "" {
		for _, l := range lines {
			l["agentId"] = agent
			l["isSidechain"] = true
		}
	}
	return testfixture.Join(lines...)
}

// cwWrite writes content to p, creating its directory.
func cwWrite(p, content string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("demo: cowork: %w", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return fmt.Errorf("demo: cowork: %w", err)
	}
	return nil
}
