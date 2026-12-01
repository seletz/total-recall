# Spike: Swift-UI (macOS-App)

> **Status: Spike, nicht ausgeliefert.** Der Code ist nicht Teil eines
> Releases, läuft in keinem CI-Job und hat keine Nutzer. Er liegt hier als
> Ausgangspunkt für die künftige Swift-Oberfläche.

Herkunft: Issue #317, Bericht im Draft-PR #319. Der Spike wurde gegen v1.8.1
gebaut und für die Ablage auf v1.13.1 nachgezogen (Fixtures neu aufgezeichnet,
Tests grün, Screenshots neu erzeugt).

## Ziel

Die TUI als native macOS-App in SwiftUI nachbauen, um zu prüfen:

- ob jede Ansicht und jeder Zustand der TUI mit der stabilen Schnittstelle
  der CLI darstellbar ist,
- welcher Datenzugang trägt,
- was fehlt und was ein echtes Produkt kostet (Aufwand, Signieren,
  Notarisieren, Auslieferung über den Homebrew-Cask).

## Stand

- 39 der 40 Shots, die `internal/screenshot/frames.go` zur Zeit des Spikes
  kannte, haben ein Gegenstück in der App. Es fehlt `config-migrate`: Der Shot
  braucht ein Archiv mit veraltetem Schema, das der Spike nicht erzeugt. Die
  Zahlen stimmen mit den TUI-Goldens überein, etwa Woche, Tag und die
  Sessions je Projekt (326/218/88).
- Swift-Paket mit drei Zielen, rund 5 200 Zeilen Swift und 400 Zeilen Tests:

  | Ziel | Inhalt |
  |---|---|
  | `TotalRecallCore` | CLI-Client, dekodierte Ausgaben, View-Models, Zeilen-Diff, Projekt-Globs. Ohne SwiftUI, headless getestet (25 Tests). |
  | `TotalRecallUI` | Fenster, Ansichten, Screenshot-Renderer |
  | `TotalRecall` | Das Programm |

- macOS 15, swift-tools 6.0, Swift-6-Sprachmodus. Swift ist in den mise-Tasks
  auf 6.4.2 gepinnt.
- Screenshots aller Ansichten gegen das synthetische Demo-Archiv:
  [screenshots/](screenshots/README.md).

## Entscheidungen

**Datenzugang über die CLI, `total-recall … --json`, ein Unterprozess je
Aufruf.** Die App öffnet die SQLite-Datei nie.

- Es gibt keinen zweiten Leser des Schemas, Migrationen brechen die App also
  nicht. Projekt-Resolver, Arbeitszeit, Feiertage, Blöcke und Redaction
  bleiben in Go, und die Zahlen stimmen mit TUI und CLI überein.
- Fehler kommen als `{"error":{"kind","message"}}` und werden typisiert
  angezeigt.
- Kosten: ein Prozessstart je Aufruf. Gegen das Demo-Archiv braucht eine
  Ansicht 20–40 ms (zwei bis drei Aufrufe). Das reicht für interaktive
  Bedienung.
- **SQLite nur lesend: verworfen.** Das wäre ein zweiter Schema-Leser, und die
  Auswertungslogik müsste in Swift doppelt existieren.
- **MCP: verworfen.** Die Tools sind für Agenten geschnitten und decken
  Statistik, Aktivität und Config nicht ab. MCP wäre höchstens eine spätere
  Optimierung gegen die Startkosten.

Weitere Entscheidungen:

- **View-Models in Core**, als `@MainActor @Observable` ohne SwiftUI. Die
  Tests laufen gegen aufgezeichnete CLI-Ausgaben. Die Fixtures halten auch die
  Argumentlisten fest, so prüfen die Tests den Aufbau der Aufrufe mit.
- **Screenshots offscreen**: `NSHostingView.cacheDisplay`, ohne
  Bildschirmaufnahme-Berechtigung. Die Shots haben dieselben Namen, Uhren und
  Daten wie die TUI.
- **Ablage unter `spikes/swift-ui/`** statt `macos/`. Ein Top-Level-`macos/`
  sähe aus wie ein ausgelieferter Teil des Produkts. `spikes/` macht den
  Status sichtbar und hat Platz für weitere Spikes. Zieht die App in ein
  echtes Produkt um, ist das der Zeitpunkt für einen festen Ort.

## Lücken aus #319 und ihr Stand heute

| # | Lücke im Spike (v1.8.1) | Stand v1.13.1 |
|---|---|---|
| 1 | Config schreiben: kein `config set` und keine Projektbefehle, die Formulare der App speichern nicht | **gelöst in der CLI**: `config set`/`config unset` (#328), `config project add\|set\|rm\|move` (#329). Die App ruft sie noch nicht auf (`ConfigModel.save`). |
| 2 | `config show --json` zu dünn: kein Katalog, `project` nur als Text | **gelöst**: Katalog und strukturierte Projekte (#330). Die App liest die `[[project]]`-Tabellen noch selbst aus der Datei (`Projects.swift`). |
| 3 | Projekt-Schlüssel und Resolver-Vorschau fehlen als JSON | **gelöst**: `config projects --json` mit Zuordnung und Vorschau (#331). Die App rechnet noch mit einer Kopie der Glob-Logik. |
| 4 | Setup-Prüfungen fehlen in der CLI | **gelöst**: `doctor --setup --json` (#332). Die App liest noch `~/.claude/settings.json` und `~/.claude.json` selbst. |
| 5 | Projekttage der Aktivität fehlen, die Legende weicht ab (92 gegen 70) | **gelöst**: `stats --workday --projects` (#339). Die App zählt noch Viertelstunden aus `timeline`. |
| 6 | Gedächtnis-Zeitleiste: ein `--history`-Aufruf je Datei | **gelöst**: `memory --timeline --json` (#340). Den Diff rechnet die App weiter selbst. |
| 7 | Vorschau der Suche lädt die ganze Session | offen, App-Seite: `show --from-event`/`--limit` nutzen |
| 8 | Aktivität „+17 before“ statt „+16“ | offen, App-Seite |
| 9 | Live-Reload fehlt; Tastatur nur stichprobenartig geprüft | offen, App-Seite |
| 10 | Renovate liest den Swift-Pin in den Tasks nicht | offen: Der `# renovate:`-Kommentar braucht einen `customManager` in `renovate.json5`. Bis dahin wird Swift von Hand gehoben. |

Damit sind alle CLI-Lücken geschlossen. Was bleibt, ist Arbeit an der App: die
Stopgaps (Zeilen 1–6) durch die neuen Befehle ersetzen und die Punkte 7–9.

Beim Nachziehen auf v1.13.1 ist eine Stelle gebrochen: `memory --history`
verlangt jetzt `--project`, sobald der Dateiname in mehreren Projekten
vorkommt (im Demo-Archiv hat `kompass` einen Worktree mit eigenem
Gedächtnis). Die App übergibt deshalb den eindeutigen Projektschlüssel statt
des Namens.

### Seit dem Spike neu in der TUI, in der App nicht nachgebaut

`frames.go` hat inzwischen 67 Shots, 27 mehr als zur Zeit des Spikes:

- Gedächtnis als eigener Tab und Sprung aus einer Session (#368).
- Feinere Suchtypen, Klick auf Typen, Antworten, Tool-Aufrufe, Bilder,
  Dateien (#350, #380).
- Akteur-Zählung und Automation im Akteur-Filter (#386).
- Bedienung jeder Funktion mit der Maus (#370).
- Config: Host und Pool, Liste und Validierung der Settings, Projekte zuordnen
  und löschen, Reindex der Akteure.

## Bauen und testen

Das geht nur auf macOS mit Xcode, also mit dem macOS-SDK für SwiftUI, AppKit
und PDFKit. mise installiert Swift nur auf macOS (`os = "macos"` am Tool), und
die Skripte brechen auf anderen Systemen mit einer Meldung ab.

```sh
mise run demo:db build                 # Demo-Archiv und CLI
mise run macos:test                    # swift test gegen die Fixtures
mise run macos:build                   # Debug + Release, ad-hoc signiertes .build/bundle/TotalRecall.app
mise run macos:run:demo                # die App gegen das Demo-Archiv
mise run macos:run:demo -- --view activity --now 2026-06-07T12:00
mise run macos:shots                   # alle Screenshots nach screenshots/
mise run macos:fixtures                # Fixtures neu aufzeichnen
```

`scripts/demo-home.sh` baut ein synthetisches Home unter
`build/swift-ui-demo/home`: Config mit den Screenshot-Projekten, Hook-Block,
MCP-Eintrag und ein Backup, die Datenbank als Link auf `build/demo.db`.
`scripts/fixtures.sh` ersetzt dieses Home in den Fixtures durch `/Users/mara`
und den Repo-Pfad durch `/repo`. In Fixtures und Bildern stehen also nur
synthetische Demo-Daten.

## Linux-CI und Release

Der Spike berührt beide nicht:

- Es gibt keinen Workflow-Job und keinen Pflicht-Check für den Spike.
- `go test ./...`, `go vet` und golangci-lint sehen keine Go-Dateien unter
  `spikes/`.
- goreleaser baut nur die Go-Programme.
- Die Doku (Zensical) liest nur `docs/`.

## Für ein echtes Produkt

Die Schätzung aus #319 war 4–5 Wochen, davon 4–6 Tage Go für die CLI-Lücken.
Diese Tage sind inzwischen erledigt. Es bleiben:

- **App, 2–3 Wochen**:
  - die Stopgaps durch die neuen Befehle ersetzen,
  - die 27 neuen Shots nachbauen,
  - Live-Reload,
  - Menüs und Fokus,
  - Einstellungsfenster,
  - Barrierefreiheit,
  - große Archive (Paging).
- **Release-Pipeline, 3–4 Tage**:
  - ein macOS-Runner, Universal-Build,
  - `codesign --options runtime` mit den Secrets der CLI,
  - `notarytool` und `stapler`,
  - ein Cask, der die App installiert und die CLI aus dem Bundle verlinkt
    (`app` plus `binary`), damit beide dieselbe Version haben.

Die Details zu Signieren, Notarisieren und Cask stehen in #319.
