package screenshot

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/holiday"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tui"
)

// Sizes of the screenshots in terminal cells.
const (
	Width, Height               = 120, 36
	CompactWidth, CompactHeight = 80, 24
)

// Shot describes one screenshot: the view it starts in, the clock the view
// sees and the keys pressed before the frame is captured. The clock pins
// the windows of the stats and activity views to fixed dates, so a rerun
// yields the same frame as long as the archive does not change.
type Shot struct {
	Name          string
	Width, Height int
	Start         string
	Query         string
	Now           time.Time
	// Keys are pressed in order: single characters, "enter", "tab", "esc",
	// "right"; "click:TEXT" and "ctrl+click:TEXT" click on TEXT in the frame.
	Keys []string
	// Outdated renders against the home with the outdated archive
	// (Env.Outdated) instead of the demo archive.
	Outdated bool
	// Crush renders against the home with [harness.crush] enabled
	// (Env.Crush).
	Crush bool
	// OpenCode renders against the home with [harness.opencode] enabled
	// (Env.OpenCode).
	OpenCode bool
	// Vibe renders against the home with [harness.vibe] enabled (Env.Vibe).
	Vibe bool
	// Installed names a harness whose program is on PATH although it is
	// not enabled; the setup checks say so.
	Installed string
	// Cowork renders against the home with [harness.cowork] enabled
	// (Env.Cowork).
	Cowork bool
	// Accounts renders against the home that reads the projects dir of a
	// second login (Env.Accounts).
	Accounts bool
	// Pool renders against the home whose pool folder holds the copy of
	// another archive (Env.Pool).
	Pool bool
	// Central renders against the central archive of the demo pool
	// (Env.Central), PoolHost against host-a's archive of the pool with
	// [central] push = hook (Env.PoolHost).
	Central, PoolHost bool
	// Linked renders against the home with sources read through a linked
	// projects dir (Env.Linked).
	Linked bool
	// Review renders against the home with a subagent and a session
	// without a start time on the review list (Env.Review).
	Review bool
	// Mixed renders against the home whose project wetterwarte also takes
	// the sessions of another tenant (Env.Mixed).
	Mixed bool
	// Temp renders against the home whose temp_dirs name the notes
	// directory of the demo (Env.Temp).
	Temp bool
	// Caption describes the shot for the docs.
	Caption string
}

// Frame is the rendered final frame of a Shot, with colours.
type Frame struct {
	Shot    Shot
	Content string
}

// Plain returns the frame without escape sequences and trailing blanks.
func (f Frame) Plain() string {
	lines := strings.Split(ansi.Strip(f.Content), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// berlin is the time zone of every shot.
var berlin = must(time.LoadLocation("Europe/Berlin"))

func must(loc *time.Location, err error) *time.Location {
	if err != nil {
		panic(err)
	}
	return loc
}

// Clocks of the shots, all in the demo archive's past. The search shots use
// the archive's own clock, the morning after its last conversation. The
// stats window is the 28 days up to 2026-11-01, all of October. The
// activity shots show the hand-laid week of 2026-06-01 with Fronleichnam on
// the Thursday, that week moved three days back by ↑, and June 2026 as the
// month. The stats of Vibe end in the week of its sessions, in August.
var (
	searchNow = demo.Now
	statsNow  = time.Date(2026, 11, 1, 12, 0, 0, 0, berlin)
	weekNow   = time.Date(2026, 6, 7, 12, 0, 0, 0, berlin)
	monthNow  = time.Date(2026, 6, 30, 12, 0, 0, 0, berlin)
	vibeNow   = time.Date(2026, 8, 9, 12, 0, 0, 0, berlin)
)

// Shots are the screenshots of the docs, in the order of docs/reference/30-tui.md.
var Shots = []Shot{
	{Name: "search", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Caption: "Suche mit Vorschau"},
	{Name: "search-types", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "s", "m"}, Caption: "Suche über Events, Sessions und Gedächtnis: der Typ-Umschalter in der Linie, die Treffer in einer Gruppe je Typ"},
	{Name: "search-types-all", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "route", Now: searchNow,
		Keys: []string{"tab", "u", "g", "c", "o", "f"}, Caption: "Alle Typen der Typ-Zeile: jeder Umschalter zeigt seine Taste, ausgewählte stehen in Klammern; die Treffer kommen in einer Gruppe je Typ"},
	{Name: "search-actors", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "Doku", Now: searchNow,
		Caption: "Die Statuszeile der Suche nennt die Treffer des Typs event je Actor, auch peer und automation: human + agent + peer + automation (+ tool) ergeben die Zahl der Treffer"},
	{Name: "search-actor-automation", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "Worker", Now: searchNow,
		Keys: []string{"tab", "a", "a", "a", "a"}, Caption: "Actor-Filter automation (viermal a): nur die Events der Automatik, hier die Meldungen und Aufträge der Worker"},
	{Name: "search-type-click", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"click:input"}, Caption: "Klick auf einen Typ in der Typ-Zeile: nur dieser Typ ist gewählt (hier input), die Statuszeile nennt ctrl+Klick zum Hinzufügen"},
	{Name: "search-type-click-add", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"click:input", "ctrl+click:answer"}, Caption: "ctrl+Klick auf einen weiteren Typ fügt ihn hinzu (hier input und answer), die Treffer kommen in einer Gruppe je Typ"},
	{Name: "search-input", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "u", "e"}, Caption: "Nur Eingaben des Menschen (Taste u, Event aus): Treffer in dem, was getippt oder eingefügt wurde, nicht in den Antworten des Agenten"},
	{Name: "search-answers", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "g", "e"}, Caption: "Nur Antworten des Agenten (Taste g, Event aus)"},
	{Name: "search-tool-calls", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "cask", Now: searchNow,
		Keys: []string{"tab", "c", "o", "e"}, Caption: "Tool-Aufrufe (c) und Tool-Ergebnisse (o) getrennt: je Typ eine Gruppe, rechts Aufruf und Ausgabe"},
	{Name: "search-images", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "", Now: searchNow,
		Keys: []string{"tab", "I", "D", "e"}, Caption: "Typen Bild (I) und Dokument (D) ohne Suchwort: die neuesten Events mit einem Bild oder einem Dokument, Markierung ▣ mit der Zahl der Anhänge"},
	{Name: "search-file", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "smoothed", Now: searchNow,
		Keys: []string{"tab", "f", "e"}, Caption: "Typ Datei (f): die Sicherungskopien bearbeiteter Dateien, gesucht nach Inhalt; rechts die Kopie, Enter öffnet die Session"},
	{Name: "search-file-crush", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CrushFileQuery, Now: searchNow,
		Keys: []string{"tab", "f", "e"}, Caption: "Typ Datei (f) mit einer Version aus Crush: die Dateien, die Crush je Session festhält, gesucht nach Inhalt wie die Sicherungskopien von Claude Code"},
	{Name: "search-help", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "?"}, Caption: "Hilfe der Suche (?): die Tasten der Typen stehen in einer eigenen Spalte, jede mit ihrem Typ"},
	{Name: "search-memory", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e"}, Caption: "Suche nur im Gedächtnis: Treffer mit Projekt und Datei, rechts die Datei als lesbares Markdown"},
	{Name: "memory", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e", "enter"}, Caption: "Memory-Viewer eines Projekts: links die Dateien mit MEMORY.md als Index, die gelöschte Datei zuletzt, rechts der Inhalt als lesbares Markdown"},
	{Name: "memory-history", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e", "enter", "enter", "j"}, Caption: "Verlauf einer Memory-Datei: links die Versionen, neueste zuerst, rechts ein früherer Stand"},
	{Name: "memory-deleted", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e", "enter", "j", "j", "j", "enter"}, Caption: "Verlauf einer gelöschten Memory-Datei: die Löschung steht als eigene Version oben"},
	{Name: "memory-diff", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e", "enter", "enter", "j", "d"}, Caption: "Diff zweier Versionen einer Memory-Datei: hinzugefügte Zeilen grün mit +, entfernte rot mit -, je Änderung ein Block mit Kontext"},
	{Name: "memory-timeline", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "m", "e", "enter", "t", "j"}, Caption: "Zeitleiste eines Projekts: was wann hinzukam, sich änderte oder gelöscht wurde, rechts der Diff der markierten Änderung"},
	{Name: "memory-tab", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Caption: "Reiter 5 memory: die Projekte mit Gedächtnis, je Projekt Harness, Zahl der Dateien und letzte Änderung; Enter oder ein zweiter Klick öffnet das Gedächtnis"},
	{Name: "memory-tab-tenant", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys: []string{"T", "T"}, Caption: "Reiter memory mit Mandanten-Filter (T oder Klick auf tenant): nur die Projekte des Mandanten, die Spalte vor der Zahl der Dateien nennt ihn"},
	{Name: "memory-tab-viewer", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys: []string{"j", "j", "enter"}, Caption: "Der Memory-Viewer aus dem Reiter: der Kopf nennt das Projekt, esc führt zurück in die Projektliste"},
	{Name: "memory-tab-account", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys: []string{"j", "j", "j", "enter"}, Caption: "Das Gedächtnis von kompass im projects-Ordner des zweiten Kontos arbeit: eigene Dateien, der Kopf nennt das Konto in Klammern"},
	{Name: "handoff", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h"},
		Caption: "Übergabe eines Projekts (h im Reiter memory oder in einer Session): die Übersicht wie von total-recall handoff, darüber Mandant, Notizen über die Person, Ziel-Harness und Größe"},
	{Name: "handoff-session", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CrushQuery, Now: searchNow,
		Keys:    []string{"enter", "h"},
		Caption: "Dieselbe Ansicht aus einer Session heraus (h): der Kopf zeigt den Weg, esc führt zurück in die Session"},
	{Name: "handoff-end", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "G"},
		Caption: "Ende der Übersicht (G): Dateien, Befehle, Branches und wie der Agent weiterliest"},
	{Name: "handoff-user", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "u", "j", "j", "j", "j", "j", "j", "j", "j"},
		Caption: "Mit u (oder Klick auf notes about you) kommen Gedächtnis-Dateien vom Typ user mit"},
	{Name: "handoff-copied", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "c"},
		Caption: "c kopiert die Übersicht in die Zwischenablage"},
	{Name: "handoff-saved", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "s"},
		Caption: "s sichert die Übersicht neben dem Archiv, wie handoff --save; darunter steht der Pfad"},
	{Name: "handoff-crush", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "s"},
		Caption: "Ziel Crush (C oder Klick auf harness) nach dem Sichern: die Zeilen zum Einbinden, w kopiert sie mit vollem Pfad"},
	{Name: "handoff-opencode", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "C", "s"},
		Caption: "Ziel OpenCode (C oder Klick auf harness) nach dem Sichern: die Zeilen zum Einbinden, w kopiert sie mit vollem Pfad"},
	{Name: "handoff-vibe", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "C", "C", "s"},
		Caption: "Ziel Vibe (C oder Klick auf harness) nach dem Sichern: die Zeilen zum Einbinden, w kopiert sie mit vollem Pfad"},
	{Name: "handoff-claude", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "C", "C", "C", "s"},
		Caption: "Ziel Claude Code (C oder Klick auf harness) nach dem Sichern: die Zeilen zum Einbinden, w kopiert sie mit vollem Pfad"},
	{Name: "handoff-harness-unsaved", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C"},
		Caption: "Ziel gewählt, noch nicht gesichert: die Zeilen folgen erst nach s"},
	{Name: "handoff-lines-copied", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "s", "w"},
		Caption: "w kopiert die Zeilen der gewählten Harness"},
	{Name: "handoff-tenants", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow, Mixed: true,
		Keys:    []string{"click:wetterwarte", "h"},
		Caption: "Ein Projekt mit mehreren Mandanten: ohne Wahl gibt es keine Übersicht"},
	{Name: "handoff-tenant", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow, Mixed: true,
		Keys:    []string{"click:wetterwarte", "h", "T"},
		Caption: "T (oder Klick auf tenant) wählt einen Mandanten: nur seine Sessions, das Gedächtnis bleibt weg"},
	{Name: "handoff-help", Width: Width, Height: Height, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "?"},
		Caption: "Hilfe der Übergabe (?)"},
	{Name: "handoff-narrow", Width: CompactWidth, Height: CompactHeight, Start: tui.ViewMemory, Now: searchNow,
		Keys:    []string{"click:wetterwarte", "h", "C", "s"},
		Caption: "Die Übergabe bei 80×24, gesichert und mit Ziel Crush"},
	{Name: "session-memory", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"enter", "M"}, Caption: "Taste M im Session-Detail: das Gedächtnis des Projekts der Session, esc führt zurück in die Session"},
	{Name: "search-attachment", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "image", Now: searchNow,
		Keys: []string{"tab"}, Caption: "Treffer mit Anhang: in der Liste die Markierung ▣ mit der Zahl der Anhänge, in der Vorschau eine Zeile je Anhang, in der Fußzeile die Taste v"},
	{Name: "search-attachment-filter", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "", Now: searchNow,
		Keys: []string{"tab", "s", "i"}, Caption: "Filter „nur mit Anhang“ (i) bei leerer Suche: die neuesten Events und Sessions mit Anhang, ohne Suchwort; der Filter steht rechts in der Eingabezeile"},
	{Name: "attachment-image", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "image", Now: searchNow,
		Keys: []string{"tab", "v"}, Caption: "Anhang-Viewer: ein Bild als Text (Schattierung und Farbe je Zelle), oben die Reiter der Anhänge der Session, unten der Befehl total-recall blob"},
	{Name: "attachment-document", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "image", Now: searchNow,
		Keys: []string{"tab", "v", "right"}, Caption: "Anhang-Viewer: ein Dokument mit seinen Metadaten (PDF: Seiten, Titel, Autor)"},
	{Name: "attachment-narrow", Width: CompactWidth, Height: CompactHeight, Start: tui.ViewSearch, Query: "image", Now: searchNow,
		Keys: []string{"tab", "v"}, Caption: "Anhang-Viewer in einem schmalen Terminal: das Bild wird an Breite und Höhe angepasst"},
	{Name: "session-attachment", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "image", Now: searchNow,
		Keys: []string{"enter"}, Caption: "Session mit Anhängen: hinter dem Kopf eines Events mit Bild oder Dokument steht ▣ mit der Zahl, v öffnet den Viewer"},
	{Name: "search-tool", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "cask generated", Now: searchNow,
		Caption: "Treffer in einer Tool-Ausgabe: rechts Aufruf und Ausgabe getrennt, das JSON eingerückt"},
	{Name: "search-filter", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "a", "t"}, Caption: "Filter in der Eingabezeile: actor, since und repo sind klickbar und zeigen ihren Wert; ein Klick schaltet weiter wie a und t, auf repo öffnet er die Eingabe wie r"},
	{Name: "search-tenant", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "Streaming", Now: searchNow,
		Keys: []string{"tab", "s", "e", "T"}, Caption: "Suche mit Mandanten-Filter (T oder Klick auf tenant): nur Treffer in Sessions des Mandanten; die Session-Treffer nennen ihren Mandanten"},
	{Name: "search-harness", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CrushQuery, Now: searchNow,
		Keys: []string{"tab", "C", "C", "C", "C"}, Caption: "Suche mit Harness-Filter (C oder Klick auf harness): nur Treffer in Sessions von Crush"},
	{Name: "search-actor-ignored", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"tab", "a", "a", "u"}, Caption: "Actor-Filter agent bei gewähltem Typ input: die Eingabezeile sagt (not input), der Typ legt den Actor selbst fest"},
	{Name: "search-pin", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "tests", Now: searchNow,
		Keys: []string{"tab", "s", "m", "j", "j", "j", "p"}, Caption: "Projekt-Pin: das Projekt des markierten Treffers schränkt alle Typen ein, der Pin steht rechts in der Linie"},
	{Name: "session", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.Query, Now: searchNow,
		Keys: []string{"enter", "T"}, Caption: "Session-Detail mit Treffer, Tool-Aufrufe eingeblendet"},
	{Name: "search-crush", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CrushQuery, Now: searchNow,
		Caption: "Suche über beide Harnesses: Treffer in Sessions von Crush neben denen von Claude Code"},
	{Name: "session-crush", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CrushQuery, Now: searchNow,
		Keys: []string{"enter", "T"}, Caption: "Eine Session von Crush: im Kopf die Kosten als Summe der Session, Kontext und letzte Ausgabe als Werte des letzten Schritts; Prompt, Antworten und Tool-Aufrufe wie bei Claude Code"},
	{Name: "search-opencode", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.OpenCodeQuery, Now: searchNow,
		Caption: "Suche über alle Harnesses: Treffer in Sessions von OpenCode, die Vorschau mit der ID opencode:"},
	{Name: "session-opencode", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.OpenCodeQuery, Now: searchNow,
		Keys: []string{"enter", "T"}, Caption: "Eine Session von OpenCode: Prompt, Antworten, Tool-Aufrufe und ein !-Befehl, die ID mit Präfix opencode:"},
	{Name: "search-cowork", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CoworkQuery, Now: searchNow,
		Keys: []string{"tab", "j"}, Caption: "Suche über alle Harnesses: Treffer in Sessions von Cowork (Claude Desktop) mit dem Titel aus Claude Desktop und dem verbundenen Ordner als Projekt, die ID mit Präfix cowork:"},
	{Name: "session-cowork", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.CoworkQuery, Now: searchNow,
		Keys: []string{"tab", "j", "enter", "T"}, Caption: "Eine Session von Cowork: Prompt, Antworten und Tool-Aufrufe wie bei Claude Code, das Projekt aus dem verbundenen Ordner fahrtenbuch"},
	{Name: "search-claude-ai", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.ClaudeAIQuery, Now: searchNow,
		Caption: "Suche über alle Harnesses: Treffer in einem importierten Chat von claude.ai, die ID mit Präfix claude-ai:, das Projekt aus der Zuordnungsdatei"},
	{Name: "session-claude-ai", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "Schwarzwald", Now: searchNow,
		Keys: []string{"enter", "T"}, Caption: "Ein Chat aus dem Export von claude.ai: die Nachricht nennt Anhang und hochgeladene Datei, das Projekt ist das Projekt Reiseplanung in claude.ai (/claude.ai/Reiseplanung)"},
	{Name: "search-vibe", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.VibeQuery, Now: searchNow,
		Caption: "Suche über alle Harnesses: Treffer in Sessions von Vibe, die Vorschau mit der ID vibe:"},
	{Name: "session-vibe", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "nachrechnen", Now: searchNow,
		Keys: []string{"enter", "T", "g"}, Caption: "Eine Session von Vibe: im Kopf die Tokens als Summe der Session; Prompt, Antworten und Tool-Aufrufe wie bei Claude Code"},
	{Name: "session-vibe-fork", Width: Width, Height: Height, Start: tui.ViewSearch, Query: demo.VibeForkQuery, Now: searchNow,
		Keys: []string{"enter", "T", "g"}, Caption: "Ein Fork in Vibe: der Kopf nennt mit forked from die Session, aus der er entstand; kopierte Nachrichten stehen nur dort"},
	{Name: "stats-agent-vibe", Width: Width, Height: Height, Start: tui.ViewStats, Now: vibeNow, Keys: []string{"a"},
		Caption: "Statistik je Agent in den vier Wochen bis 9. August: vibe main und vibe subagent neben den anderen Harnesses"},
	{Name: "stats-agent", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow, Keys: []string{"a"},
		Caption: "Statistik je Agent: Hauptsessions und Subagenten je Harness, claude, crush und opencode getrennt"},
	{Name: "pool-search", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "gpx", Now: searchNow, Central: true,
		Keys: []string{"tab", "H"}, Caption: "Zentrales Archiv eines Pools: Die Suche hat den Filter host (H oder Klick), hier auf host-a"},
	{Name: "pool-session", Width: Width, Height: Height, Start: tui.ViewSearch, Query: "gpx", Now: searchNow, Central: true,
		Keys: []string{"tab", "H", "enter"}, Caption: "Eine Session im zentralen Archiv: der Kopf nennt den Host, von dem sie kam"},
	{Name: "pool-stats", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow, Central: true,
		Keys: []string{"o"}, Caption: "Statistik im zentralen Archiv nach Host (o oder Klick auf host): die Hosts ergeben zusammen die Summe"},
	{Name: "pool-activity", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Central: true,
		Keys: []string{"H"}, Caption: "Aktivität im zentralen Archiv, gefiltert auf einen Host (H oder Klick auf host)"},
	{Name: "stats-tenant", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow,
		Keys: []string{"t"}, Caption: "Statistik nach Mandant (t oder Klick auf tenant): je Mandant, dazu (review) und (none); zusammen die Summe wie stats --by tenant"},
	{Name: "stats-tenant-filter", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow,
		Keys: []string{"T", "h"}, Caption: "Statistik gefiltert auf einen Mandanten (T oder Klick auf den Wert von tenant:): Chart, Tabelle und Heatmap zählen nur seine Sessions wie stats --tenant"},
	{Name: "stats-harness", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow,
		Keys: []string{"C", "C", "C", "C"}, Caption: "Statistik gefiltert auf eine Harness (C oder Klick auf den Wert von harness:): Chart, Kacheln und Tabelle zählen nur die Sessions von Crush wie stats --harness crush"},
	{Name: "config-pool-receiver", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Central: true,
		Keys: []string{"shift+tab"}, Caption: "Config, Seite pool der Zentrale: je Host zuletzt gesehen, letzte Lieferung, Lieferungen, Events, Konflikte und Uhrenabweichung"},
	{Name: "config-pool-push", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, PoolHost: true,
		Keys: []string{"shift+tab"}, Caption: "Config, Seite pool eines Hosts mit [central] push = hook: Ziel, letzter Push, bestätigter Stand und Rückstand"},
	{Name: "stats", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow,
		Caption: "Statistik: gestapeltes Chart je Tag und Projekt mit Tabelle; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) in den Farben aus [[project]]"},
	{Name: "stats-metric", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow, Keys: []string{"e"},
		Caption: "Kennzahl des Charts: das Label der Kachel in Akzentfarbe ist die gewählte Kennzahl (hier human); ein Klick auf events, human oder sessions wählt sie wie e"},
	{Name: "heatmap", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow, Keys: []string{"h"},
		Caption: "Heatmap Wochentag × Stunde unter dem Chart"},
	{Name: "activity-week", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow,
		Caption: "Aktivität je Tag, eine Woche mit Kernzeit, Feiertag und Kennzahlen"},
	{Name: "activity-month", Width: Width, Height: Height, Start: tui.ViewActivity, Now: monthNow, Keys: []string{"m"},
		Caption: "Aktivität je Tag, ein Monat mit Monatsarbeitszeit"},
	{Name: "activity-tenant", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"T"},
		Caption: "Aktivität gefiltert auf einen Mandanten (T oder Klick auf tenant): nur die Events seiner Sessions"},
	{Name: "activity-harness", Width: Width, Height: Height, Start: tui.ViewActivity, Now: statsNow, Keys: []string{"C", "C", "C", "C"},
		Caption: "Aktivität gefiltert auf eine Harness (C oder Klick auf harness): nur die Events der Sessions von Crush"},
	{Name: "activity-days", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"k", "k", "k"},
		Caption: "Aktivität je Tag, mit ↑ drei Tage zurück: ein gleitendes Fenster von sieben Tagen, die Tage davor gedämpft"},
	{Name: "activity-top", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"o"},
		Caption: "Aktivität je Tag, mit o der neueste Tag oben"},
	{Name: "activity-projects", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"p"},
		Caption: "Aktivität je Tag, die Balken in Projektfarben mit Legende; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) mit Farben aus [[project]]"},
	{Name: "day", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"K", "K", "K", "K", "K", "enter"},
		Caption: "Tagesansicht: eine ruhige Kopfzeile, der Tag als Zeitstrahl (der gewählte Block in Projektfarben), die Blöcke als Liste mit Projekten, darunter Projekte und Kategorien mit Zeit"},
	{Name: "day-sessions", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"K", "K", "K", "K", "K", "enter", "space"},
		Caption: "Tagesansicht mit aufgeklappten Sessions des gewählten Blocks (Leertaste oder Enter)"},
	{Name: "day-all", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"K", "K", "K", "K", "K", "enter", "h"},
		Caption: "Tagesansicht mit h über alle Events: die Agent-Events kommen zu den eigenen Nachrichten hinzu, Blöcke und Zeiten ändern sich"},
	{Name: "day-tenant", Width: Width, Height: Height, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"T", "K", "K", "K", "K", "K", "enter"},
		Caption: "Tagesansicht eines Mandanten: übernimmt den Filter der Aktivität; Blöcke, Projekte und gebuchte Zeit zählen nur seine Sessions, dieselbe Zeit wie stats --worktime --tenant"},
	{Name: "day-harness", Width: Width, Height: Height, Start: tui.ViewActivity, Now: statsNow, Keys: []string{"C", "C", "C", "C", "K", "K", "K", "K", "K", "enter"},
		Caption: "Tagesansicht mit Harness-Filter: übernimmt den Filter der Aktivität; Blöcke, Projekte und Zeit zählen nur die Sessions von Crush"},
	{Name: "day-compact", Width: CompactWidth, Height: CompactHeight, Start: tui.ViewActivity, Now: weekNow, Keys: []string{"K", "K", "K", "K", "K", "enter"},
		Caption: "Tagesansicht bei 80×24: ohne Zeitstrahl, Zeilen werden gekürzt"},
	{Name: "compact", Width: CompactWidth, Height: CompactHeight, Start: tui.ViewActivity, Now: weekNow,
		Caption: "Kompakte Ansicht bei 80×24"},
	{Name: "help", Width: Width, Height: Height, Start: tui.ViewStats, Now: statsNow, Keys: []string{"?"},
		Caption: "Hilfe-Overlay mit den Tasten der Statistik und den globalen Tasten"},
	{Name: "heatmap-compact", Width: CompactWidth, Height: CompactHeight, Start: tui.ViewStats, Now: statsNow, Keys: []string{"h"},
		Caption: "Statistik mit Heatmap bei 80×24: kompaktes Layout, Tabelle ausgeblendet"},
	{Name: "config-status", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow,
		Caption: "Config, Seite Status: Archiv, Host, Schema, Zähler, letztes Backup, Fehler des Logs"},
	{Name: "config-host-edit", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "enter", "backspace", "b"},
		Caption: "Config, Seite Settings: der Schlüssel host wird in der Eingabezeile auf host-b geändert"},
	{Name: "config-pool-edit", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "j", "j", "j", "j", "j", "j", "enter", "~", "/", "p", "o", "o", "l"},
		Caption: "Config, Seite Settings: backup.pool_dir wird in der Eingabezeile auf ~/pool gesetzt"},
	{Name: "config-pool-status", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "j", "j", "j", "j", "j", "j", "enter", "~", "/", "p", "o", "o", "l", "enter", "shift+tab"},
		Caption: "Config, Seite Status: die Zeile pool zeigt die Kopie dieses Hosts im Pool-Verzeichnis"},
	{Name: "config-host-status", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "enter", "backspace", "b", "enter", "shift+tab"},
		Caption: "Config, Seite Status nach der Änderung: das Archiv nennt bis zum nächsten Schreiben noch host-a"},
	{Name: "config-settings", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "j", "j", "enter"},
		Caption: "Config, Seite Settings: das Backup-Verzeichnis wird in der Eingabezeile bearbeitet"},
	{Name: "config-settings-list", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "j"},
		Caption: "Config, Seite Settings: alle Schlüssel mit Wert und Herkunft; unter der Linie Hilfetext, erlaubte Werte und Default des markierten Schlüssels"},
	{Name: "config-settings-invalid", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "j", "j", "j", "j", "j", "j", "j", "j", "enter", "x", "enter"},
		Caption: "Config, Seite Settings: ein abgelehnter Wert (24hx statt einer Dauer); die Datei bleibt unverändert, die Eingabezeile bleibt zum Korrigieren offen"},
	{Name: "config-projects-delete", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "x"},
		Caption: "Config, Seite Projects: x auf einer Definition fragt vor dem Löschen nach"},
	{Name: "config-projects-assign", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "j", "j", "j", "j", "m"},
		Caption: "Config, Seite Projects: m auf einem Pfad ohne Definition wählt, welche Definition das Muster bekommt"},
	{Name: "config-tenants", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "tab"},
		Caption: "Config, Seite Tenants: die Mandanten mit ihren Sessions, darunter die Prüfliste mit Grund und Kandidaten; die Marke steht auf der ersten Session zum Prüfen"},
	{Name: "config-tenants-review", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "tab", "G"}, Review: true,
		Caption: "Config, Seite Tenants: die Prüfliste mit einem Subagent (agent- und 8 Zeichen), einer Session ohne Titel (der Projektname steht da) und einer ohne Startzeit ((no start)); G springt auf die letzte Zeile"},
	{Name: "config-tenants-pick", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "tab", "j", "enter"},
		Caption: "Config, Seite Tenants: enter auf dem mehrdeutigen Chat wählt den Mandanten, die Kandidaten zuerst, other… für einen anderen Namen"},
	{Name: "config-tenants-confirm", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "tab", "j", "enter", "tab", "enter"},
		Caption: "Config, Seite Tenants: vor dem Schreiben ins Archiv fragt die Seite nach; y ordnet von Hand zu, esc bricht ab"},
	{Name: "config-actions", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "enter"},
		Caption: "Config, Seite Actions: Backup wartet auf die Bestätigung"},
	{Name: "config-projects", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab"},
		Caption: "Config, Seite Projects: die Projektdefinitionen der Datei mit Farbe, Beschreibung, Sessions und Mustern, darunter die Pfade des Archivs ohne Definition"},
	{Name: "config-projects-temp", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab"}, Temp: true,
		Caption: "Config, Seite Projects mit temp_dirs: das Notizverzeichnis steht nicht unter UNMATCHED, sondern zählt unten als TEMPORARY"},
	{Name: "config-projects-edit", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "enter", "j", "j", "enter"},
		Caption: "Config, Seite Projects: das Formular von kompass mit offener Farbwahl und der Vorschau, was die Definition im Archiv trifft"},
	{Name: "config-projects-pattern", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"tab", "tab", "j", "j", "j", "j", "enter", "j", "j", "j", "enter"},
		Caption: "Config, Seite Projects: ein neues Projekt aus dem Repository dotfiles der Liste; das Muster (die Remote-URL) wird bearbeitet, die Vorschau zeigt, was es trifft"},
	{Name: "config-migrate", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "j", "j", "j", "enter"}, Outdated: true,
		Caption: "Config, Seite Actions bei anstehender Migration: der Plan wartet auf die Bestätigung"},
	{Name: "config-pool-conflict", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "enter", "y"}, Pool: true,
		Caption: "Config, Seite Actions: das Backup ist geschrieben, die Kopie im Pool aber nicht, weil der Ordner des Hosts die Kopie eines anderen Archivs hält"},
	{Name: "config-reindex-actors", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "j", "j", "j", "j", "enter"},
		Caption: "Config, Seite Actions: reindex actors (dry run) prüft die gespeicherten Nachrichten gegen die aktuellen Actor-Regeln und ändert nichts"},
	{Name: "config-merge-sources-dry", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "j", "j", "j", "j", "j", "j", "j", "enter"}, Linked: true,
		Caption: "Config, Seite Actions: merge sources (dry run) zählt die Quellen, die unter einem verlinkten Pfad stehen, und was an ihnen hängt; geschrieben wird nichts"},
	{Name: "config-merge-sources", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "j", "j", "j", "j", "j", "j", "j", "j", "enter"}, Linked: true,
		Caption: "Config, Seite Actions: merge sources wartet auf die Bestätigung"},
	{Name: "config-merge-sources-done", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "shift+tab", "j", "j", "j", "j", "j", "j", "j", "j", "enter", "y"}, Linked: true,
		Caption: "Config, Seite Actions: merge sources ist durchgelaufen; die Schritte und das Ergebnis stehen unter der Liste"},
	{Name: "config-setup", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab"},
		Caption: "Config, Seite Setup: Prüfungen der Installation und der Hook-Block"},
	{Name: "config-setup-crush", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j"}, Crush: true,
		Caption: "Config, Seite setup mit Crush: die Zeile hooks crush meldet fehlende Hooks in ~/.config/crush/crushrc, darunter die Zeilen zum Kopieren (c); data crush nennt die Projekte von Crush"},
	{Name: "config-setup-opencode", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j"}, OpenCode: true,
		Caption: "Config, Seite setup mit OpenCode: die Zeile plugin opencode meldet, dass das Plugin in ~/.config/opencode/plugins fehlt, darunter das Plugin zum Kopieren (c); data opencode nennt die Datenbank"},
	{Name: "config-setup-vibe", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j"}, Vibe: true,
		Caption: "Config, Seite setup mit Vibe: die Zeile hooks vibe meldet, dass in ~/.vibe/hooks.toml die Hooks nach jedem Turn und am Ende fehlen, darunter der Block zum Kopieren (c); data vibe zählt die Sessions und Subagenten"},
	{Name: "config-setup-not-enabled", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j"}, Installed: "vibe",
		Caption: "Config, Seite setup: Vibe ist installiert, aber nicht eingeschaltet; die Zeile vibe ist markiert, darunter der Befehl zum Einschalten (c kopiert ihn)"},
	{Name: "config-setup-mcp-crush", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j"}, Crush: true,
		Caption: "Config, Seite setup mit Crush: die Zeile mcp crush ist markiert; darunter die Zeile für die crushrc und der Eintrag für die Konfigurationsdatei (c kopiert den Befehl)"},
	{Name: "config-setup-mcp-opencode", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j"}, OpenCode: true,
		Caption: "Config, Seite setup mit OpenCode: die Zeile mcp opencode ist markiert; darunter der Befehl opencode mcp add und der Eintrag für die Konfigurationsdatei (c kopiert den Befehl)"},
	{Name: "config-setup-mcp-vibe", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j"}, Vibe: true,
		Caption: "Config, Seite setup mit Vibe: die Zeile mcp vibe ist markiert; darunter der Befehl vibe mcp add und der Eintrag für die Konfigurationsdatei (c kopiert den Befehl)"},
	{Name: "config-setup-skill", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j", "j", "j"}, Vibe: true,
		Caption: "Config, Seite setup mit Vibe: die Zeile skill vibe meldet, dass der Skill in ~/.agents/skills fehlt, darunter die Befehle zum Installieren (c kopiert sie)"},
	{Name: "config-setup-cowork", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j", "j", "j", "j"}, Cowork: true,
		Caption: "Config, Seite setup mit Cowork: die Zeile data cowork nennt das Sitzungsverzeichnis von Claude Desktop und wie viele Sessions dort ein lokales Transkript haben; eine Zeile für Hooks gibt es nicht, Cowork kennt keine"},
	{Name: "config-setup-accounts", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j", "j", "j", "j", "j", "j"}, Accounts: true,
		Caption: "Config, Seite setup mit dem projects-Ordner eines zweiten Kontos: transcripts nennt beide Ordner, die Zeile hooks arbeit meldet, dass in dessen settings.json die Hooks fehlen, darunter der Hook-Block zum Kopieren (c)"},
	{Name: "config-setup-mcp", Width: Width, Height: Height, Start: tui.ViewConfig, Now: searchNow, Keys: []string{"shift+tab", "j", "j"},
		Caption: "Config, Seite Setup: die Zeile mcp markiert; darunter der Eintrag für den MCP-Server von Claude Code"},
}

// workHours mirrors the defaults of the [work] config table.
var workHours = store.WorkHours{
	Start: 9 * time.Hour, End: 17 * time.Hour, Target: 8 * time.Hour,
	Low: 6 * time.Hour, High: 9 * time.Hour, WeeklyLow: 32 * time.Hour, WeeklyHigh: 48 * time.Hour,
}

// options builds the app options of a shot: the config defaults (time zone
// Europe/Berlin, day start 04:00, working time, holidays of
// Baden-Württemberg, own messages only), the project definitions of the
// synthetic config, the synthetic home directory, text charts and the
// shot's clock.
func options(s Shot, env *Env) (tui.Options, error) {
	switch {
	case s.Outdated && env != nil:
		env = env.Outdated
	case s.Crush && env != nil:
		env = env.Crush
	case s.OpenCode && env != nil:
		env = env.OpenCode
	case s.Vibe && env != nil:
		env = env.Vibe
	case s.Cowork && env != nil:
		env = env.Cowork
	case s.Accounts && env != nil:
		env = env.Accounts
	case s.Pool && env != nil:
		env = env.Pool
	case s.Central && env != nil:
		env = env.Central
	case s.PoolHost && env != nil:
		env = env.PoolHost
	case s.Linked && env != nil:
		env = env.Linked
	case s.Temp && env != nil:
		env = env.Temp
	case s.Review && env != nil:
		env = env.Review
	case s.Mixed && env != nil:
		env = env.Mixed
	}
	if env == nil || env.Store == nil {
		return tui.Options{}, fmt.Errorf("shot %s: no archive", s.Name)
	}
	now := s.Now
	cv := env.View
	if s.Installed != "" {
		look := cv.LookPath
		cv.LookPath = func(file string) (string, error) {
			if file == s.Installed {
				return "/usr/local/bin/" + file, nil
			}
			return look(file)
		}
	}
	cv.Now = func() time.Time { return now }
	projects, err := env.Config.ProjectResolver()
	if err != nil {
		return tui.Options{}, fmt.Errorf("shot %s: %w", s.Name, err)
	}
	wt, err := env.Config.WorktimeSettings()
	if err != nil {
		return tui.Options{}, fmt.Errorf("shot %s: %w", s.Name, err)
	}
	opts := tui.Options{
		Store: env.Store, Location: berlin, Now: func() time.Time { return now },
		Start: s.Start, Query: s.Query, Graphics: tui.GraphicsText, Images: tui.GraphicsText, NoMouse: true,
		DayStart: 4 * time.Hour, Work: workHours, Holidays: holiday.New("Baden-Württemberg"), HumanOnly: true, Home: env.Home,
		Config: env.Config, ConfigView: cv, Projects: projects, Worktime: wt, BlockGap: env.Config.Work.BlockGap.Duration,
		// A shot never waits for a reload tick: the renderer runs commands
		// synchronously, and a tick would block it.
		Tick: func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil },
	}
	return opts, nil
}

// Render drives the app of a shot headlessly against the archive st (the
// demo archive, see package demo) and returns its final frame. Commands
// run synchronously as they are returned, so every load has landed when
// the frame is taken.
func Render(s Shot, env *Env) (Frame, error) {
	if env != nil {
		if err := env.Reset(); err != nil {
			return Frame{}, err
		}
	}
	opts, err := options(s, env)
	if err != nil {
		return Frame{}, err
	}
	app, err := tui.New(opts)
	if err != nil {
		return Frame{}, fmt.Errorf("shot %s: %w", s.Name, err)
	}
	var m tea.Model = app
	m = send(m, tea.WindowSizeMsg{Width: s.Width, Height: s.Height})
	m = run(m, m.Init())
	for _, k := range s.Keys {
		if text, mod, ok := clickKey(k); ok {
			click, err := clickOn(m.View().Content, text, mod)
			if err != nil {
				return Frame{}, fmt.Errorf("shot %s: %w", s.Name, err)
			}
			m = send(m, click)
			continue
		}
		m = send(m, keyPress(k))
	}
	return Frame{Shot: s, Content: m.View().Content}, nil
}

// RenderAll renders every one of Shots.
func RenderAll(env *Env) ([]Frame, error) {
	out := make([]Frame, 0, len(Shots))
	for _, s := range Shots {
		f, err := Render(s, env)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// clickKey parses a key name "click:TEXT" or "ctrl+click:TEXT": a left
// click on the first place where TEXT shows in the frame.
func clickKey(name string) (text string, mod tea.KeyMod, ok bool) {
	if t, found := strings.CutPrefix(name, "ctrl+click:"); found {
		return t, tea.ModCtrl, true
	}
	if t, found := strings.CutPrefix(name, "click:"); found {
		return t, 0, true
	}
	return "", 0, false
}

// clickOn builds the left click on the first occurrence of text in the
// frame, so a shot names what it clicks and not a column.
func clickOn(frame, text string, mod tea.KeyMod) (tea.MouseClickMsg, error) {
	for y, line := range strings.Split(ansi.Strip(frame), "\n") {
		if x := strings.Index(line, text); x >= 0 {
			return tea.MouseClickMsg{X: ansi.StringWidth(line[:x]), Y: y, Button: tea.MouseLeft, Mod: mod}, nil
		}
	}
	return tea.MouseClickMsg{}, fmt.Errorf("click: %q is not in the frame", text)
}

// keyPress builds the key press for a name: a single character or one of
// enter, space, tab, shift+tab, esc, right, backspace.
func keyPress(name string) tea.KeyPressMsg {
	switch name {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	r := []rune(name)
	if len(r) != 1 {
		panic("screenshot: unknown key " + name)
	}
	return tea.KeyPressMsg{Code: r[0], Text: name}
}

// send hands msg to m and runs the returned command to completion.
func send(m tea.Model, msg tea.Msg) tea.Model {
	m, cmd := m.Update(msg)
	return run(m, cmd)
}

// run executes cmd synchronously against m: batches and sequences are
// unpacked in order, raw terminal writes are dropped, every other message
// goes to m.Update and the command it returns runs in turn. It returns the
// model after the last message.
func run(m tea.Model, cmd tea.Cmd) tea.Model {
	exec(func(msg tea.Msg) tea.Cmd {
		var next tea.Cmd
		m, next = m.Update(msg)
		return next
	}, cmd)
	return m
}

func exec(update func(tea.Msg) tea.Cmd, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	switch v := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, c := range v {
			exec(update, c)
		}
		return
	case tea.RawMsg, tea.QuitMsg:
		return
	}
	// tea.Sequence yields an unexported slice of commands.
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
		for i := range v.Len() {
			if c, ok := v.Index(i).Interface().(tea.Cmd); ok {
				exec(update, c)
			}
		}
		return
	}
	exec(update, update(msg))
}
