package demo

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// The Vibe part of the demo: an evening of the fictional developer with the
// Mistral Vibe CLI (#578) on her notebook (host-a of the pool), the last day
// before the vacation in August: a session in kompass with a subagent, a
// fork of it and a session in fahrtenbuch. They are written in Vibe's own
// format (vibestore) and read by the vibe adapter like a real installation;
// the archive names VibeHome as their origin.

// VibeHome is the home of Vibe the archive names.
const VibeHome = Home + "/.vibe"

// VibeModel is the model of the demo's Vibe sessions.
const VibeModel = "mistral-large-4-0"

// VibeQuery finds the first Vibe session, its subagent and its fork in a
// search.
const VibeQuery = "Missweisung"

// VibeForkQuery finds the fork alone.
const VibeForkQuery = "Weltmodell"

// VibeSessions are the native IDs of the Vibe main sessions of the demo
// archive; the second is a fork of the first.
var VibeSessions = []string{
	"5e1f0a01-0001-4000-8000-000000000001",
	"5e1f0a02-0002-4000-8000-000000000002",
	"5e1f0a03-0003-4000-8000-000000000003",
}

// vibeSubagent is the subagent of the first session.
const vibeSubagent = "child-5e1f0a0100000000000000a1"

func vibeAt(h, m int) time.Time { return time.Date(2026, time.August, 7, h, m, 0, 0, Location) }

// vibePlan returns the Vibe sessions with saveDir as [session_logging]
// save_dir.
func vibePlan(saveDir string) []*vibestore.Store {
	const (
		ask    = "Der angezeigte Kurs weicht um drei Grad ab. Rechne die Missweisung am Standort ein."
		answer = "Der Kurs rechnet jetzt die Missweisung ein, die Tabelle hat einen Wert je Breitengrad. Alles läuft durch."
		check  = "Vergleiche den Kurs an zehn Standorten mit und ohne Missweisung"
		result = "An allen zehn Standorten liegt der Kurs jetzt höchstens 0,2 Grad neben dem Sollwert, vorher waren es bis zu 3,4 Grad."
	)
	first := vibestore.New(saveDir, vibestore.Session{ID: VibeSessions[0], Kind: "root", Cwd: kompass.cwd, Title: "Missweisung am Standort einrechnen",
		Start: vibeAt(17, 5), Model: VibeModel, Call: vibestore.Usage{Input: 14200, Cached: 11800, Output: 460}})
	first.User(ask)
	first.Wait(6 * time.Second)
	first.Think("Erst nachsehen, wo der Kurs berechnet wird.")
	first.Answer("Ich sehe nach, wo der Kurs berechnet wird.")
	first.Tool("file_system.read_file", map[string]any{"path": "nav/bearing.go"}, "func Bearing(a, b Point) float64 {\n\treturn deg(math.Atan2(dy, dx))\n}")
	first.Wait(35 * time.Second)
	first.Tool("file_system.edit", map[string]any{"file_path": "nav/bearing.go", "old_string": "deg(math.Atan2(dy, dx))", "new_string": "deg(math.Atan2(dy, dx)) - Declination(a)"}, "Edited nav/bearing.go")
	first.Wait(4 * time.Second)
	first.Bash("go test ./nav/...", "ok  \tkompass/nav\t0.214s")
	first.Wait(9 * time.Second)
	first.Answer(answer)
	first.Wait(3 * time.Minute)
	first.User("Lass einen Subagenten das an ein paar Standorten nachrechnen")
	first.Wait(5 * time.Second)
	first.StartAgent(vibeSubagent, "kursproben", check)
	first.Wait(100 * time.Second)
	first.AgentResult(vibeSubagent, "kursproben", result)
	first.Wait(6 * time.Second)
	first.Answer("Der Subagent bestätigt es: höchstens 0,2 Grad Abweichung an zehn Standorten.")
	first.Wait(50 * time.Second)
	first.Shell("git diff --stat", " nav/bearing.go | 2 +-\n nav/declination.go | 41 +++++")

	child := vibestore.New(saveDir, vibestore.Session{ID: vibeSubagent, Kind: "subagent", Parent: VibeSessions[0], Cwd: kompass.cwd,
		Start: vibeAt(17, 9).Add(12 * time.Second), Model: VibeModel, Call: vibestore.Usage{Input: 6100, Cached: 4900, Output: 210}})
	child.User(check)
	child.Wait(20 * time.Second)
	child.Bash("go run ./cmd/kompass bearing --samples 10", "10 Standorte, Abweichung max 0.2")
	child.Wait(30 * time.Second)
	child.Answer(result)

	fork := vibestore.New(saveDir, vibestore.Session{ID: VibeSessions[1], Kind: "fork", Parent: VibeSessions[0], Cwd: kompass.cwd, Title: "Missweisung am Standort einrechnen",
		Start: vibeAt(17, 31), Model: VibeModel, Call: vibestore.Usage{Input: 15900, Cached: 13100, Output: 520}})
	fork.Inherit(ask, answer)
	fork.User("Nimm statt der Tabelle für die Missweisung das magnetische Weltmodell")
	fork.Wait(12 * time.Second)
	fork.Tool("file_system.edit", map[string]any{"file_path": "nav/declination.go", "old_string": "table[lat]", "new_string": "wmm.At(p, year)"}, "Edited nav/declination.go")
	fork.Wait(25 * time.Second)
	fork.Answer("Die Missweisung kommt jetzt aus dem Weltmodell und berücksichtigt auch das Jahr. Der Unterschied zur Tabelle ist kleiner als 0,1 Grad.")

	third := vibestore.New(saveDir, vibestore.Session{ID: VibeSessions[2], Kind: "root", Cwd: fahrtenbuch.cwd, Title: "Reifendruck im Fahrtenbuch",
		Start: vibeAt(18, 10), Model: VibeModel, Call: vibestore.Usage{Input: 8300, Cached: 6400, Output: 290}})
	third.User("Ergänze im Fahrtenbuch ein Feld für den Reifendruck vor der Urlaubsfahrt")
	third.Wait(15 * time.Second)
	third.Tool("file_system.edit", map[string]any{"file_path": "trip/entry.go", "old_string": "Odometer int", "new_string": "Odometer int\n\tTirePressure float64"}, "Edited trip/entry.go")
	third.Wait(10 * time.Second)
	third.Answer("Das Feld Reifendruck ist da, optional und in bar.")
	return []*vibestore.Store{first, child, fork, third}
}

// writeVibe writes the Vibe sessions as a Vibe home below dir and returns
// the home, with symbolic links resolved as the adapter names its sources.
func writeVibe(dir string) (string, error) {
	home := filepath.Join(dir, "vibe")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	for _, s := range vibePlan(filepath.Join(home, "logs", "session")) {
		if err := s.Write(); err != nil {
			return "", fmt.Errorf("demo: %w", err)
		}
	}
	return home, nil
}
