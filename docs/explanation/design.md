---
title: "Design (Spezifikation)"
icon: lucide/drafting-compass
---
# Design

`total-recall` archiviert die Sessions von Coding-Agenten (Claude Code zuerst, später weitere Harnesses) in eine lokale SQLite-Datenbank, damit sie nicht verloren gehen und sich auswerten lassen. Es ist harness-neutral: Jede Harness bekommt einen dünnen Adapter, alles andere ist gemeinsam.

## Ziele

- Nichts geht verloren, auch wenn die Harness ihre Transkripte löscht (Claude Code: `cleanupPeriodDays`).
- Je Session: Name, Anfragen und Antworten, Zeiten, Verzeichnis, Git-Repo-URL und Branch.
- Auswertbar von Menschen (CLI, Doku) und von Agenten (`total-recall llm --skill` gibt einen Skill aus, `total-recall sql` erlaubt Read-only-SQL).
- Kein Kopierjob, kein Daemon. Eingelesen wird über Hooks der Harness, inkrementell, plus Nachlesen beim Session-Start.

## Nicht-Ziele (v0.1)

- Keine Kontext-Injektion in laufende Sessions (anders als claude-recall).
- Keine semantische Suche, keine Embeddings. Volltextsuche über SQLite FTS5 reicht.
- Keine weiteren Harnesses außer Claude Code; die Adapter-Schnittstelle ist aber fertig.

## Technik

- Go, statisch gebaut (`CGO_ENABLED=0`). SQLite über `modernc.org/sqlite` (pure Go, FTS5 enthalten).
- CLI mit `github.com/spf13/cobra`. Jeder lesende Befehl hat `--json`.
- Releases über goreleaser, Homebrew-Cask im Tap `seletz/homebrew-tap`. Die Release Notes je Version stehen in `docs/reference/90-aenderungen.md`; der Release-Workflow stellt den Abschnitt des Tags (`scripts/release-notes.sh`, `--release-header`) vor den generierten Commit-Changelog. `scripts/release.sh` taggt nur, wenn der Abschnitt existiert. Jedes Archiv hat eine SBOM (CycloneDX 1.6, JSON) aus `cyclonedx-gomod bin` gegen das fertige Binary, erzeugt im `sboms:`-Block von goreleaser über `tools/sbom` (`internal/sbom`): Hauptkomponente `total-recall` ohne `v`, purls mit `GOOS`/`GOARCH` der Zielplattform, `GOPROXY=off`; alle SBOMs stehen in `checksums-<tag>.txt`. `tools/sbom check` prüft Dateinamen, Kopf, Hauptkomponente, Plattform, Modulhashes gegen `go.sum` und die Checksummen; der Release-Lauf prüft jede SBOM vor Prüfsummen und Upload, die CI jeden Pull Request am Snapshot (`mise run sbom:check`). Die darwin-Binaries signiert und notarisiert der Block `notarize.macos` (quill, auf dem Linux-Runner) in der Build-Phase von goreleaser, also vor Archiv, SBOM und Prüfsummen; aktiv nur, wenn `release.yml` die Secrets `MACOS_SIGN_P12`, `MACOS_SIGN_PASSWORD`, `MACOS_NOTARY_KEY`, `MACOS_NOTARY_KEY_ID` und `MACOS_NOTARY_ISSUER_ID` liefert, sonst bleiben die Binaries unsigniert (Snapshot, CI, Forks). Der Cask verlässt sich seit v1.3.0 auf die Notarisierung und entfernt das Quarantäne-Attribut nicht mehr (#161). Beschreibung für Benutzer: `docs/reference/50-release.md`.
- Doku mit Zensical unter `docs/`, auf Deutsch, veröffentlicht auf GitHub Pages bei jedem Push nach `develop` (`.github/workflows/docs.yml`).
- Tasks über `mise` (`mise run build|test|lint|demo:db|demo:pool|analytics:screenshots|docs:serve|docs:build|docs:screenshots|docs:screenshots:check|docs:charts|docs:charts:check|release|release:snapshot|sbom:check`).
- **Demo-Archiv.** `mise run demo:db` erzeugt mit `tools/demo` das synthetische Demo-Archiv `build/demo.db` (`internal/demo`): eine erfundene Entwicklerin, fünf erfundene Projekte und ein Worktree, Sessions mit Subagenten von Mai bis Oktober 2026, dazu vier Sessions von Crush im Projekt wetterwarte Ende Oktober (`internal/demo/crush.go`, geschrieben mit `crushdb` und gelesen vom Crush-Adapter; im Demo-Pool auf host-b) mit Kernzeit, Abenden, Nächten über Mitternacht, Wochenenden, Feiertagen in Baden-Württemberg (Fronleichnam gearbeitet) und einem Urlaub; die Woche ab 2026-06-01 ist für die Screenshots von Hand gelegt, die Sessions im Oktober zum Release von kompass ausformuliert. Die Erzeugung ist deterministisch (eigener Zufallsgenerator mit festem Seed, feste Uhr `demo.Now`). Das Archiv ist die gemeinsame große Fixture: `fixturedb.Demo` öffnet die mit `TOTAL_RECALL_DEMO_DB` benannte Datei (die mise-Tasks `test` und `test:race` sowie die CI setzen sie) und baut sonst eine eigene Kopie im Temp-Verzeichnis; kleine gezielte Fixtures (`testfixture.Small`, `testfixture.Activity`) bleiben.
- **Demo-Pool.** `mise run demo:pool` (`tools/demo -pool`, `demo.BuildPool`) verteilt dieselben Sessions auf zwei erfundene Hosts. Das Ergebnis liegt unter `build/demo-pool/`: `host-a.db` ist das Notebook, `host-b.db` ein Agenten-Rechner mit den erzeugten Sessions des kompass-Worktrees und von wetterwarte, `all.db` hält alle Sessions als Vergleich. Die ausformulierten Gespräche bleiben auf host-a. Dort gibt ein Koordinator den Workern im Worktree Aufträge, und ein solcher Prompt gilt nur dann als Peer-Nachricht, wenn beide Sessions im selben Archiv liegen. Nur die Pool-Archive tragen Modelle und Tokens. Die Tokens spielen einen Prompt-Cache nach (Systemprompt, Prompt und Tool-Ergebnisse werden geschrieben, der Kontext gelesen) und richten sich nach der Länge der erfundenen Texte: deterministisch und in den Verhältnissen plausibel, aber nicht echt. Das Demo-Archiv selbst bleibt ohne Tokens, damit sich die Screenshots nicht ändern. Die Pool-Archive sind die Grundlage für die Tests und die Doku des Analyse-Tools.
- **Screenshots.** `mise run docs:screenshots` erzeugt mit `tools/screenshots` die Bilder der TUI unter `docs/assets/screenshots/` aus dem Demo-Archiv (`internal/screenshot`): das Werkzeug steuert die TUI kopflos mit fester Größe und fester Uhr, zeichnet die Frames selbst als PNG (Zelle für Zelle, eingebettete Schrift Go Mono) und schreibt die Text-Frames als Goldens nach `internal/screenshot/testdata/frames/`. `TestFramesGolden` vergleicht die Frames mit den Goldens, `mise run docs:screenshots:check` (`scripts/screenshots-check.sh`) rendert in ein temporäres Verzeichnis und vergleicht Bilder und Goldens byteweise mit den eingecheckten; die CI ruft es auf. **Wer die TUI ändert, führt `mise run docs:screenshots` aus und checkt Bilder und Goldens ein**, sonst schlagen Test und Prüfung fehl. Das Rendering ist deterministisch (eingebettete Schrift, feste Uhren, reines Go), auf derselben Plattform bis auf das Byte; zwischen arm64 und amd64 rundet der Schrift-Rasterizer einzelne Pixel anders, deshalb vergleicht die CI nur die Goldens (`--goldens-only`), und wer nicht auf einem arm64-Mac arbeitet, nutzt die Option ebenfalls. Zeigt die Doku eine Ansicht oder einen Zustand der TUI, gibt es dafür einen `Shot` in `internal/screenshot/frames.go`; Skizzen von Hand gibt es nur noch im [Spike](spike-tui.md#bildschirme) als Entwurf. `tools/anonymize` kopiert optional ein echtes Archiv ohne Namen und Inhalte, um die eigene Statistik anzusehen; die Doku nutzt es nicht.
- **Grafiken.** `total-recall chart` zeichnet die Grafiken eines Monatsberichts (`internal/figure`: Kalender, Anteil je Projekt, Punchcard, Arbeitszeit je Woche) über eine kleine renderer-neutrale Szene (`internal/canvas`: Rechtecke, Linien, Kreise, Text in CSS-Pixeln), die als SVG geschrieben (eigener Writer, Zahlen auf zwei Stellen gerundet, Text damit stabil für Golden-Tests) oder in reinem Go gerastert wird (`golang.org/x/image/vector` für die Formen, eingebettete Go Sans für den Text, keine neue Abhängigkeit). Die Figuren sind reine Funktionen über einfache Eingabetypen, die CLI holt die Daten aus `store.Stats`, `store.ActivitySeries` und `worktime.Compute`. Beschriftungen kommen aus einer kleinen Tabelle je Sprache (`figure.Lang`, `en` und `de`: Titel, Legenden, Wochentage, Monatsnamen, Datums- und Zahlenformat, keine i18n-Bibliothek); `[chart] lang` bzw. `--lang` wählt sie, `--title` ersetzt die Überschrift, Dateinamen sind sprachunabhängig. `mise run docs:charts` erzeugt mit `tools/charts` die Beispielbilder der Doku unter `docs/assets/charts/` (Englisch) und `docs/assets/charts/de/` (Deutsch) aus dem Demo-Archiv (Oktober 2026, feste Uhr, Kategorien mit Farben); `mise run docs:charts:check` (`scripts/charts-check.sh`) rendert in ein temporäres Verzeichnis und vergleicht byteweise, die CI ruft es auf. Die SVG-Dateien sind plattformunabhängig stabil; PNGs prüfen die Tests nur über Maße und Stichproben, weil der Schrift-Rasterizer je Plattform einzelne Pixel anders rundet (siehe Screenshots). **Wer eine Grafik ändert, führt `mise run docs:charts` aus und checkt `docs/assets/charts/` ein.**
- TDD, tabellengetriebene Tests. Testdaten sind synthetisch. **Nie echte Transkripte ins Repo.**

## Pfade

| Was | Default | Override |
|---|---|---|
| Datenbank | `~/Library/Application Support/total-recall/archive.db` (macOS), `$XDG_DATA_HOME/total-recall/archive.db` (Linux) | `--db`, `TOTAL_RECALL_DB` |
| Backups | `~/Documents/total-recall/` (iCloud) | `--backup-dir`, `TOTAL_RECALL_BACKUP_DIR` |
| Logs (Hook-Fehler) | neben der DB, `total-recall.log`; über 5 MiB wird es nach `total-recall.log.1` rotiert (eine alte Generation) | `log` |
| Claude-Code-Transkripte | `~/.claude/projects/**/*.jsonl` (inkl. `<session>/subagents/**`) | `CLAUDE_CONFIG_DIR` |
| Claude-Code-Datei-Historie | `~/.claude/file-history/<session>/<hash>@v<N>` (nur gelesen) | neben `projects_dir`, also `CLAUDE_CONFIG_DIR` |
| Crush-Sessions | je Projekt `<projekt>/.crush/crush.db` (SQLite, nur lesend geöffnet), die Projekte aus `~/.local/share/crush/projects.json` | `harness.crush.data_dir`, `CRUSH_GLOBAL_DATA`, `XDG_DATA_HOME` |

Die laufende DB liegt bewusst **nicht** in iCloud: SQLite-WAL-Dateien und iCloud-Sync vertragen sich nicht. `backup` schreibt per `VACUUM INTO` eine konsistente Kopie in eine Temporärdatei neben der DB, komprimiert sie mit zstd (`klauspost/compress`, Stufe `SpeedBetterCompression`, höchstens 4 Threads) nach `~/Documents/total-recall/archive-YYYY-MM-DD.db.zst` (erst `.tmp`, dann atomar unter den endgültigen Namen, ohne eine vorhandene Datei zu ersetzen: harter Link, ohne harte Links eine reservierte leere Datei und `rename`). Ein neues Backup ersetzt nie ein vorhandenes. Hat der Tag schon eine Kopie in irgendeinem Format, heißt die neue `archive-YYYY-MM-DD-HHMM.db.zst`, in derselben Minute `archive-YYYY-MM-DD-HHMM-2.db.zst`; ein Backup, das parallel denselben Namen nimmt, weicht auf den nächsten aus. Der Zeitpunkt einer Kopie steht an genau einer Stelle (`store.backupTime`, [#209](https://github.com/seletz/total-recall/issues/209)): Datum und Uhrzeit aus dem Namen in der konfigurierten Zeitzone, bei einem reinen Tagesnamen die Änderungszeit der Datei. Liegt die Änderungszeit nicht auf dem Tag des Namens, wurde die Datei später kopiert oder wiederhergestellt; dann zählt der Beginn dieses Tages, eine Kopie verlässt ihren Tag also nie. `status`, Config-Seite, Setup, `--if-older` und die Aufbewahrung ordnen danach (`backupFiles`), auf die Minute genau, der Genauigkeit der Namen; innerhalb einer Minute gilt der Tagesname als erste Kopie, dann die Nummer. Der Tagesname hat Vorrang nur bei der Vergabe (`store.NextBackupName`): Neue Kopien bekommen ihn nur als erste des Tages, in älteren Ordnern kann er aber auch die späteste sein. Namen, die kein gültiges Datum tragen, gelten nicht als Kopie. Gelöscht wird nur über die Aufbewahrung, die ältesten zuerst, jede Kopie mit einer Zeile im Log: alle Kopien der letzten 7 Tage mit einer Kopie plus die jeweils letzte Kopie jedes Monats. `keep_daily` zählt Tage, nicht Dateien, sonst würden mehrere Backups an einem Tag die Vortage verdrängen. Die gzip-Kopien `archive-YYYY-MM-DD.db.gz` von bis v1.2 und unkomprimierte `archive-YYYY-MM-DD.db` noch älterer Versionen zählen mit. zstd statt gzip seit v1.3.0: Auf einer Kopie eines echten Archivs (444 MiB nach `VACUUM INTO`) schrieb gzip 245 MiB in 6,3 s, zstd in dieser Stufe 220 MiB in 1,7 bis 2,5 s; das Entpacken ging von 2,0 s auf 0,4 s. `restore BACKUP_FILE [--to PATH] [--force]` entpackt eine Kopie in eine Datenbankdatei (Default: die konfigurierte DB), prüft sie (Schema-Version, `PRAGMA quick_check`) und überschreibt ein bestehendes Ziel nur mit `--force`.

## Konfiguration

Eine TOML-Datei für alles: `~/.config/total-recall/config.toml` (`$XDG_CONFIG_HOME` wird beachtet), Override per `--config` oder `TOTAL_RECALL_CONFIG`. Fehlt sie, gelten die Defaults. Rangfolge: Flag > Umgebungsvariable > Config-Datei > Default. `total-recall config show` zeigt die wirksame Konfiguration mit Herkunft je Wert, `total-recall config init` schreibt eine kommentierte Vorlage (überschreibt nie eine bestehende Datei). Die Datei wird über die dotfiles verwaltet.

Die TUI (Ansicht Config, Seiten Settings und Projects) schreibt einzelne Schlüssel und die Projektdefinitionen in die Datei. Dafür gibt es `internal/config/tomledit`, einen zeilenbasierten Editor, der die Datei nicht neu serialisiert, sondern nur die betroffene Zeile ändert: `Set` ersetzt den Wert eines Schlüssels, aktiviert einen auskommentierten (`# key = …`, auch einen auskommentierten Tabellenkopf der Vorlage), hängt einen fehlenden Schlüssel an seine Tabelle oder legt die Tabelle an; `Unset` kommentiert aus; `AppendTable`, `SetAt`, `UnsetAt`, `RemoveTable`, `MoveTable` und `Count` bedienen Tabellen-Arrays (`[[project]]`, `[[worktime.category]]`); `Diff` vergleicht zwei Dateien als flache Schlüsselmengen, `Save` schreibt `<datei>.bak` und dann atomar. `config.SetValue`/`Reset` parsen den Text nach dem Typ des Schlüssels (`config.Catalog`: Art, erlaubte Werte, Hilfetext je Schlüssel), lassen den Editor schreiben, prüfen mit `Diff`, dass sich genau dieser Schlüssel geändert hat, laden den Text wie `Load` und lehnen ab, was einen neuen Fehler erzeugt (`Problems`, nur neue). `config.AddProject`/`SetProject`/`RemoveProject`/`MoveProject` schreiben eine Definition `[[project]]` als Ganzes auf demselben Weg (der `Diff` darf nur `project` nennen; eine geleerte Beschreibung oder Farbe wird auskommentiert, ein Muster als Text, mehrere als Liste). `[accounts]` und `[[worktime.category]]` ändert die TUI nicht, sie öffnet `$EDITOR`.

```toml
# ~/.config/total-recall/config.toml

db = "~/Library/Application Support/total-recall/archive.db"
timezone = "Europe/Berlin"      # für Auswertungen (stats, Tagesgrenzen)
day_start = "04:00"              # Tagesgrenze für die Aktivität je Tag (stats --workday, TUI)
# host = "host-a"                # Name des Rechners im Pool (archive_meta); Default: Hostname bis zum ersten Punkt
log = ""                         # leer = neben der DB

[backup]
dir = "~/Documents/total-recall"
keep_daily = 7
keep_monthly = 0                 # 0 = alle Monatskopien behalten
min_interval = "24h"             # für `backup --if-older`

[redact]
enabled = true
extra_patterns = []              # zusätzliche Go-Regexe
allow = []                       # Regexe, die nie maskiert werden

[work]
hours = "09:00-17:00"            # Kernzeit (stats --workday, TUI activity)
target = "8h"                    # Tagessoll an Arbeitstagen, Wochenende und Feiertage ohne Soll
daily_low = "6h"                 # Spanne darunter: unter Soll
daily_high = "9h"                # Spanne darüber: deutlich über Soll
weekly_low = "32h"               # Wochenarbeitszeit (5 Arbeitstage) darunter: unter Soll
weekly_high = "48h"              # darüber: deutlich über Soll
bundesland = "Baden-Württemberg" # gesetzliche Feiertage (internal/holiday); unbekannt/leer = bundesweit
count = "human"                  # was die Aktivität je Tag zählt: "human" oder "all"
block_gap = "30m"                # Lücke, die einen Aktivitätsblock beendet (--workday --blocks)

[worktime]
max_gap = "20m"                  # Lücke zwischen eigenen Nachrichten, die voll zählt (stats --worktime)
min_credit = "3m"                # was eine längere Lücke zählt
grid = "15m"                     # Rundungsraster, 0 = keine Rundung
rounding = "up"                  # up | down | nearest
scope = "category"               # category | project
summary_max_chars = 200          # Länge des Buchungstexts je Tag und Kategorie (stats --worktime --summary), 0 = ohne Grenze
# [[worktime.category]]          # Regeln in Reihenfolge: name, match (Glob oder Liste) auf Projektname, Git-Root (auch mit ~), Remote-URL
# name = "kunde-a"
# match = ["https://github.com/kunde-a/*"]
# color = "blue"                 # optional, Farbe in `chart worktime` (project.ParseColor)

[ingest]
tool_result_max_bytes = 4096
raw_max_bytes = 0                # 0 = unbegrenzt (Default); größere Zeilen: raw = NULL, raw_truncated = 1
store_blobs = true               # Bilder und Dokumente aus den Zeilen als Blobs speichern (false: nur der Verweis bleibt)
store_memory = true              # Projekt-Gedächtnis der Harness versioniert archivieren (Claude Code: memory/*.md je Projekt)
store_file_history = true        # Sicherungskopien bearbeiteter Dateien (Claude Code: file-history) als Blobs, Text maskiert
store_raw = true

[harness.claude]
enabled = true
projects_dir = "~/.claude/projects"   # Default: $CLAUDE_CONFIG_DIR/projects bzw. ~/.claude/projects
skip_record_types = []                # zusätzlich zu den Standard-Ausschlüssen; "attachment/<subtyp>" für einen Attachment-Subtyp

[harness.crush]
enabled = false                       # Crush (#429), standardmäßig aus
data_dir = "~/.local/share/crush"     # Default: $CRUSH_GLOBAL_DATA, $XDG_DATA_HOME/crush, ~/.local/share/crush

[harness.claude.actors]
# zusätzliche Präfixe für die Actor-Klassifikation
peer_prefixes = []
peer_paste_headers = []          # erste Zeile eines allein eingefügten Blocks, z. B. ["# Task:", "Auftrag:"]
automation_prefixes = ["Hourly ", "Weekend watch"]

[git]
resolve = true

# [[project]]                    # Projekte in Reihenfolge, die erste passende Definition gewinnt (internal/project)
# name = "kompass"               # Pflicht, eindeutig; so heißt das Projekt in stats --by project, --worktime, TUI
# description = "Wanderkarten"   # optional
# color = "blue"                 # optional: Palettenname oder "#rrggbb", sonst automatische Farbe
# match = ["https://github.com/mara/kompass*", "~/src/kompass-*"]   # Glob oder Liste auf Git-Root (auch mit ~), Remote-URL, abgeleiteten Namen

[accounts]                       # Namen für Account-/Organisations-IDs oder "account/organization"-Paare
# "aaaaaaaa-0000-4000-8000-000000000001" = "work"

# [[account]]                    # Name und Gruppe eines Logins: id (Account), organization, name, group
# account_registry = ""          # (Schlüssel der obersten Ebene) JSON-Registry der Logins, nur lesen; ergänzt [[account]] und [accounts]

[tui]
view = "search"                  # Ansicht beim Start; Argument geht vor
graphics = "auto"                # auto | text | kitty; --graphics geht vor
mouse = true                     # false = --no-mouse; --no-mouse=false geht vor
stats_period = "day"             # day | week | month
stats_dimension = "project"      # project | agent | directory
activity_window = "week"         # day | week | month
activity_projects = false        # Balken der Aktivität in Projektfarben (p)
activity_newest = "bottom"       # bottom | top: neuester Tag der Aktivität unten oder oben (o)
reload = "5s"                    # Archiv auf Änderungen prüfen, sichtbare Ansicht neu laden; "0" = aus; --reload geht vor

[chart]
format = "svg"                   # svg | png
scale = 1.0                      # Größenfaktor; --width/--height setzen die Größe
title = true
legend = true
transparent = false
top = 12                         # Projekte in `chart projects`, Rest als other; 0 = alle
heatmap = []   # eigene Stufen des Kalenders; leer = scale_orange (scale_blue, palette, background, text: siehe Konfigurationsreferenz)
lang = "en"                      # Sprache der Beschriftungen: en | de

[keys]
# Aktion = Taste oder Liste von Tasten; nur genannte Aktionen ändern sich.
# Aktionsnamen mit Kontext-Präfix (global_, search_, session_, stats_,
# activity_, config_), Katalog in internal/tui/keys. Tastennamen wie Bubble Tea sie
# meldet (a, G, ?, up, enter, ctrl+r, shift+tab); ctrl+c ist reserviert.
# Je Kontext gehört eine Taste zu einer Aktion; globale Tasten sind in
# keinem Kontext erneut erlaubt. Verstöße sind ein Fehler beim Laden.
# global_quit = ["q", "ctrl+q"]
```

`~` und Umgebungsvariablen werden in Pfaden expandiert. Unbekannte Schlüssel sind ein Fehler (Tippfehler sollen auffallen).

Zwei Stufen der Prüfung: Die Kerneinstellungen (Pfade, Zeitzone, `day_start`, `[backup]`, `[ingest]`, `[redact]`, `[accounts]`, Schlüssel und Typen) prüft `config.Load` für jeden Befehl. Die Tabellen `[work]`, `[worktime]`, `[tui]`, `[chart]` (samt `color` der Kategorien), `[keys]` und die Liste `[[project]]` werden nur geparst und erst beim Gebrauch geprüft (`WorkHours`, `WorktimeSettings`, `ValidateTUI`, `ChartSettings`, `KeyMap`, `ProjectResolver` liefern den Fehler; `Problems` alle sechs für `config show` und `doctor`). Grund: Hooks laden die Config bei jedem Lauf; ein Fehler in einer Tabelle, die nur die TUI, `stats --by project`, `stats --workday` oder `stats --worktime` braucht, darf die Archivierung nicht stoppen.

**Projekte** (`[[project]]`, `internal/project`): Der rohe Schlüssel eines Projekts ist der Git-Root der Session, sonst ihr Arbeitsverzeichnis (Subagenten über die Eltern-Session). Eine Definition hat `name` (Pflicht, eindeutig), `description`, `color` (Palettenname oder `#rrggbb`) und `match` (Glob-Muster wie `[[worktime.category]]`, als Ganzes gegen den Schlüssel als Pfad und mit `~`, die Remote-URL und den abgeleiteten Namen). `project.Resolver` wendet sie an: `Key` liefert je Schlüssel den Namen der ersten passenden Definition, sonst den Schlüssel; mehrere Schlüssel mit demselben Namen sind damit ein Projekt. Die Zuordnung ist berechnet, nicht gespeichert (keine Schemaänderung) und wirkt überall, wo ein Projektname entsteht: `store.ActivitySeries` bekommt sie als Funktion `ActivityFilter.Project` und wendet sie vor dem Zählen und vor `--top` an, `worktime.Compute` über `Options.Projects` vor den Kategorie-Regeln (die den neuen Namen sehen), die TUI-Statistik über `stats.Options.Projects`. Schlüssel ohne Treffer behalten den abgeleiteten Namen (`project.Names`): Basisname des Git-Roots, bei Kollisionen mit übergeordneten Verzeichnissen, Verzeichnisse ohne Repository als Pfad mit `~`; fällt ein abgeleiteter Name mit einem konfigurierten zusammen, erscheint er als Pfad. Farben: `project.Palette` ist die gemeinsame Palette von Charts und Konfiguration; `chart.Colors.Fix` pinnt die konfigurierte Farbe eines Projekts, die automatischen Farben lassen gepinnte aus. Die Aktivitätsansicht übernimmt dieselbe Zuordnung mit #148, die Pflege in der TUI kommt mit dem Konfigurationsreiter (#146).

## Architektur

```
cmd/total-recall          CLI (cobra), dünn
internal/model            gemeinsame Typen: Session, Event, Record
internal/harness          Adapter-Interface + Registry
internal/harness/claude   Adapter Claude Code (JSONL)
internal/harness/crush    Adapter Crush (SQLite je Projekt, Cursor-Quelle); crushdb schreibt synthetische Crush-Datenbanken für Tests und Demo
internal/harness/opencode Adapter OpenCode 2.x (eine SQLite-Datenbank, Cursor-Quelle)
internal/gitinfo          cwd -> git root, remote URL, branch (mit Cache)
internal/redact           Maskieren von Geheimnissen
internal/store            SQLite: Schema, Migrationen, Upserts, Abfragen, Backup
internal/pool             Pool-Verzeichnis: Publish (neueste Kopie nach <pool>/<host>/), Scan (neueste Kopie je Host), Open (in einen Cache entpacken, mit immutable=1 lesen)
internal/store/rawz       zstd-Kompression von events.raw mit eingebetteten Wörterbüchern (tools/rawdict trainiert sie aus synthetischen Zeilen)
internal/blobref          Verweise `blob:sha256:<hex>` in einer JSON-Zeile: Base64-Anhänge herausnehmen (byte-erhaltend) und wieder einsetzen, JSON-Werte herausheben (`Lift`), Verweise auf Daten außerhalb der Zeile ergänzen (`Annotate`), harness-neutral
internal/project          Projekte: Definitionen aus `[[project]]` (Glob-Muster, Farben, Palette) und ihr Resolver, sonst Projektname aus Git-Root bzw. Verzeichnis, Home als `~` (reine Funktionen; `stats --by project`, `--worktime`, TUI)
internal/holiday          gesetzliche Feiertage je Bundesland (github.com/wlbr/feiertage), TUI-unabhängig; erfüllt `store.Holidays`
internal/canvas           renderer-neutrale Szene (Rechtecke, Linien, Kreise, Text) mit SVG-Writer und PNG-Rasterizer in reinem Go (`chart`)
internal/figure           die Grafiken von `chart` als reine Funktionen über Szenen: Kalender, Anteil je Projekt, Punchcard, Arbeitszeit je Woche
internal/worktime         Arbeitszeit je Tag, Kategorie und Projekt aus den Lücken zwischen eigenen Nachrichten (reine Funktionen; `stats --worktime`): Gutschrift, Kategorie-Regeln (Glob), Rundung
internal/ingest           Orchestrierung: Quellen finden, Offsets, Locking, Store schreiben
internal/skill            eingebetteter SKILL.md für `llm --skill`
internal/config           TOML laden, Defaults, Env/Flag-Overrides, Pfad-Expansion; Catalog (Art und Hilfetext je Schlüssel), SetValue/Reset schreiben einzelne Schlüssel, AddProject/SetProject/RemoveProject/MoveProject die Definitionen
internal/config/tomledit  TOML-Datei zeilenweise ändern, Kommentare bleiben: Set/Unset, Tabellen-Arrays (anhängen, setzen, auskommentieren, entfernen, verschieben), Diff, Save mit .bak und atomar
internal/logfile          Log-Datei der Hooks und Befehle: Logger mit Rotation, ERROR-Zeilen lesen (status, TUI)
internal/ops              Verdrahtung der schreibenden Abläufe für CLI und TUI: Store mit Wartungs-Lock öffnen, ingest.Deps, Adapter, Wartungsoptionen, Hook-Block, Formatierung der Zusammenfassungen
internal/tui              TUI: App-Shell, Keymap, Maus; Views search, session, memtab, memview, stats, activity, configview (Status, Settings, Projects, Actions, Setup) sowie chart, theme, window, zone, tuitest in Unterpaketen
internal/tui/keys         Katalog der Tasten-Aktionen (Name, Kontext, Default, Hilfetext), Validierung von [keys]
internal/version          Version via ldflags
```

Daneben, als eigenes Go-Modul mit eigenen Build-Regeln: das [Analyse-Tool](../reference/15-analyse.md) `total-recall-analytics` (Epic [#357](https://github.com/seletz/total-recall/issues/357)). Es braucht cgo, weil es DuckDB über `github.com/duckdb/duckdb-go/v2` einbindet; als verschachteltes Modul (`analytics/go.mod`, `replace github.com/seletz/total-recall => ../`) liegt es außerhalb von `./...` des Hauptmoduls, sodass `total-recall` statisch und cgo-frei bleibt, und darf trotzdem die `internal/`-Pakete des Hauptmoduls importieren (etwa `internal/worktime`). Release, Signatur und CI: [Release-Assets](../reference/50-release.md#analyse-tool).

```
analytics/cmd/total-recall-analytics   CLI (cobra), dünn
analytics/internal/cli                 Befehle und Ausgabevertrag (--json, Fehlerobjekt) wie bei total-recall
analytics/internal/report              Abfragen über die Views (usage, tokens, worktime mit Zeitraum und Host-Filter), gemeinsam für Befehle und TUI
analytics/internal/tui                 TUI `tui`: Zeilen zum Umschalten (Metrik, Aufteilung, Periode, Host, Fenster), Balkendiagramm (internal/tui/chart), Summen; alles mit Maus und Tasten
analytics/internal/shots               Screenshots der TUI gegen den Demo-Pool (Renderer internal/screenshot), Goldens und Glyphenprüfung; `mise run analytics:screenshots`
analytics/internal/duck                DuckDB öffnen (statisch gelinkt, Erweiterungen eingebaut, cgo_<os>_<arch>.go), Archive read-only anhängen; kein Nachladen, kein Netz
analytics/internal/star                Star-Schema: Modelle als SQL-Dateien in dbt-Schreibweise (project/), Runner (config/ref/source/var), ETL je Quelle, Vertrag der Views, Datentests (Erklärung: analyse-schema.md)
analytics/duckdb                       duckdb.lock (Version, Commit) und extensions.cmake für scripts/analytics-duckdb.sh, das DuckDB aus dem Quellcode baut
```

Datenfluss: `ingest` fragt den Adapter nach Quelldateien, liest je Datei ab dem gespeicherten Byte-Offset, der Adapter liefert `model.Record`s (Session-Fakten, Events und [Meta-Records](#session_meta); `raw` ist die ganze Zeile, Bild- und Dokumentdaten schon als Anhänge herausgelöst, `internal/blobref`), `redact` maskiert Text und `raw` (nicht die Anhänge), `store` komprimiert `raw` und schreibt in einer Transaktion Events + Meta-Records + Blobs + Session-Upsert + neuen Offset. Daneben, ohne Offsets: das [Projekt-Gedächtnis](#memory), je Projekt die geänderten Dateien, maskiert, als Fassungen.

## Datenmodell

Alle Zeiten UTC, ISO 8601 (`2026-10-31T22:21:58.123Z`) als TEXT.

### `sources`

Eine Zeile je eingelesener Datei.

| Spalte | Typ | |
|---|---|---|
| `id` | INTEGER PK | Ziel von `events.source_id` (Migration 5) |
| `path` | TEXT UNIQUE | absoluter Pfad |
| `harness` | TEXT | `claude` |
| `size` | INTEGER | Größe beim letzten Lesen |
| `mtime` | TEXT | |
| `offset` | INTEGER | bis hierhin gelesen (Ende der letzten vollständigen Zeile); bei einer [Datenbank als Quelle](#cursor-quellen) der Cursor des Adapters |
| `ingested_at` | TEXT | |

Ist eine Datei kleiner als `offset` (ersetzt/gekürzt), wird ab 0 neu gelesen; Events sind idempotent. Für eine [Cursor-Quelle](#cursor-quellen) gilt der Vergleich mit der Größe nicht. Ein Event, dessen Datei noch keine Zeile hat (Tests, Altbestand aus der Zeit vor Migration 5), legt eine Zeile nur mit `path` und `harness` an (`offset` 0); der nächste Ingest dieser Datei füllt sie.

### `sessions`

| Spalte | Typ | |
|---|---|---|
| `id` | TEXT PK | `<harness>:<native id>`, z.B. `claude:7d1e4c20-…` |
| `harness` | TEXT | |
| `harness_version` | TEXT | zuletzt gesehene Version |
| `native_id` | TEXT | |
| `parent_id` | TEXT NULL | Subagent → Eltern-Session |
| `name` | TEXT NULL | eigener Titel (Claude: `custom-title`), maßgeblich |
| `ai_title` | TEXT NULL | von der Harness erzeugter Titel (Claude: `ai-title`, Legacy `summary`) |
| `agent_name` | TEXT NULL | |
| `display_name` | TEXT, generiert | `COALESCE(name, ai_title, agent_name)`; das zeigen `sessions`, `show`, `search` |
| `cwd` | TEXT | erstes gesehenes Arbeitsverzeichnis |
| `git_root` | TEXT NULL | |
| `git_remote_url` | TEXT NULL | normalisiert, ohne Credentials |
| `git_branch` | TEXT NULL | zuletzt gesehen |
| `model` | TEXT NULL | zuletzt gesehenes Modell |
| `started_at` | TEXT | min(ts) |
| `ended_at` | TEXT | max(ts) |
| `continued_in` | TEXT NULL | Session, in der diese fortgesetzt wurde (Claude: `continued-in`), volle ID mit Präfix; Index, kein Fremdschlüssel, weil die Zielsession später oder nie eingelesen wird (Migration 4) |
| `account_id` | TEXT NULL | Account, auf dem die Session lief (Claude: `session-owner.accountUuid`); Index (Migration 4). Mehrere `session-owner`-Records je Transkript: der zuletzt gelesene gewinnt (Reihenfolge der Datei, auch über Ingest-Läufe) |
| `organization_id` | TEXT NULL | Organisation dieses Accounts (Claude: `session-owner.organizationUuid`) (Migration 4) |

Upsert-Regel: `started_at` = Minimum, `ended_at` = Maximum, leere Werte überschreiben nie gesetzte, „zuletzt gesehen“-Felder nehmen den Wert des jüngsten Events; `continued_in`, `account_id`, `organization_id`: der letzte nicht-leere Wert gewinnt. Die Gegenrichtung der Fortsetzung (`continued_from`) ist keine Spalte, sondern eine Abfrage über `continued_in` (`store.SessionInfo.ContinuedFrom`, `sessions --json`); bei mehreren Kandidaten die zuletzt gestartete Session. Beide Records erzeugen kein Event, deshalb lassen sich die Felder nicht aus `events.raw` nachfüllen: ein Archiv aus der Zeit vor Migration 4 bekommt sie durch `ingest --all --reread`, das jede Quelle ab Offset 0 liest (Events idempotent, Sessions gemerged).

### `events`

| Spalte | Typ | |
|---|---|---|
| `seq` | INTEGER PK | Einfügereihenfolge; zugleich `rowid` des Volltextindex (`content_rowid`), deshalb muss der nach einer Migration nicht neu gebaut werden |
| `id` | TEXT UNIQUE | `<harness>:<native event id>`; ohne native ID: `<harness>:<sha1(path)>:<offset>` |
| `session_id` | TEXT FK | |
| `ts` | TEXT | UTC, ISO 8601 mit `T` und `Z` |
| `ts_local` | TEXT | derselbe Zeitpunkt in der Zone `timezone` mit Offset; Tagesgrenzen (`daily_activity`, `stats`) rechnen damit, weil SQLite keine Zeitzonen-Datenbank hat |
| `kind` | TEXT | `message`, `tool_use`, `tool_result`, `system`, `meta` |
| `role` | TEXT | `user`, `assistant`, `system`, `tool` |
| `actor` | TEXT | `human`, `agent`, `peer`, `automation`, `tool` |
| `input_kind` | TEXT NULL | nur bei `actor = human`: `typed`, `pasted`, `bash`, `remote`, seit v10; NULL = unbekannt oder nicht menschlich |
| `text` | TEXT | lesbarer Text (redigiert); bei Tool-Ergebnissen gekürzt auf 4 KiB |
| `tool_name` | TEXT NULL | |
| `model` | TEXT NULL | |
| `tokens_in` / `tokens_out` | INTEGER NULL | `tokens_in` ist die Summe aus Eingabe, Cache-Schreiben und -Lesen |
| `tokens_cache_read` / `tokens_cache_write` | INTEGER NULL | Teile von `tokens_in`, seit v9; NULL = unbekannt |
| `source_id` / `source_offset` | INTEGER FK / INTEGER | Rückverweis: `sources.id` (Migration 5, vorher `source_path` TEXT) und Byte-Offset der Zeile |
| `raw` | BLOB NULL | die vollständige Original-Zeile als zstd-Frame (siehe [`raw`](#raw)), redigiert, Bild- und Dokumentdaten durch `blob:sha256:<hex>` ersetzt (siehe [`blobs`](#blobs)); NULL mit `store_raw = false` oder über `ingest.raw_max_bytes` (Default 0 = unbegrenzt) |
| `raw_truncated` | INTEGER | 1, wenn `raw` wegen der Größe weggelassen wurde (Migration 3); `text` bleibt wie sonst. Seit v1.3.0 nur noch Altlast: `ingest --all --reread --rewrite-raw` trägt die Zeile nach, solange das Transkript existiert |

`events_fts`: FTS5 über `text` (external content auf `events` mit `seq` als `rowid`, Trigger für insert, delete und update von `text`).

Die Lesepfade (`store.Events`, `EventWindow`, `Search`, also `show`, `search`, `sessions`, `stats` und die TUI) laden `raw` und `blobs.data` nicht: kein Lesebefehl gibt die Spalten aus, und sie sind mit Abstand die größten. `model.Event.Raw` ist aus dem Store deshalb immer leer. Nur `store.UserMessages` (`reindex --actors`) und `store.RawLine` lesen `raw`, nur `store.Blob` (`total-recall blob`) liest `blobs.data`; `backup` kopiert die Datei. Den Pfad der Quelle holen die Lesepfade über `LEFT JOIN sources` (`store.eventCols`, `eventFrom`).

### `raw` { #raw }

`raw` ist die **vollständige Transkriptzeile**, redigiert und **komprimiert**; nur die Daten von Bildern und Dokumenten stehen nicht in der Zeile, sondern in [`blobs`](#blobs), und die Zeile trägt an ihrer Stelle einen Verweis. Das Archiv steht für sich: wer `raw` und die Blobs hat, kann die Zeile bis aufs Byte wiederherstellen (`store.RawLine`), ohne Transkript. Von Migration 5 bis v1.2 war `raw` ein **Auszug** (Allowlist im Adapter: Record-Felder, `message.content`, `toolUseResult` ohne Diffs, ohne `usage`, `sessionId`, `requestId`, …), und größere Zeilen fielen ganz weg (`raw_max_bytes = 16384`). Beides ist seit v1.3.0 (#180) abgeschafft: das Transkript ist kein Sicherheitsnetz, Claude Code löscht es nach `cleanupPeriodDays`, und was der Auszug wegließ, wäre für immer weg gewesen. `raw_max_bytes` ist 0 (unbegrenzt) und bleibt nur als Notbremse; `raw_truncated` behält die Zeilen, die ein altes Limit verworfen hat, bis `ingest --all --reread --rewrite-raw` sie aus den Transkripten nachträgt (solange die noch da sind). Das Interface `harness.RawTrimmer` und `internal/harness/claude/trim.go` sind entfernt; Migration 5 komprimiert nur noch, sie beschneidet nicht mehr.

**Anhänge (Adapter, `internal/blobref`).** Bilder und Dokumente stehen in der Zeile als Base64 in einem `source`-Objekt der Form `{"type":"base64","media_type":"image/png","data":"…"}`: in `message.content[i].source` (vom Nutzer eingefügt) und in `message.content[i].content[j].source` (Tool-Ergebnis), und Claude Code wiederholt das Bild des Read-Werkzeugs in `toolUseResult.file` (`{"base64":…,"type":"image/png"}`) auf derselben Zeile. `blobref.Extract` läuft mit `json.Decoder` über die Token der Zeile und ersetzt in jedem Objekt, das die Regel des Adapters erkennt (`claude.attachmentRule`: ein `base64`- bzw. `data`-Feld neben einem Medientyp), nur den Datenstring durch `"blob:sha256:<hex>"`; alles andere bleibt Byte für Byte, Whitespace, Escapes und Schlüsselreihenfolge eingeschlossen, deshalb ist `blobref.Restore` (Verweis → Daten, wieder Base64) exakt invers, und `Extract` auf einer schon ersetzten Zeile ist idempotent. Der Hash ist der SHA-256 der dekodierten Daten (zweimal dasselbe Bild auf einer Zeile → ein Blob, zwei Verweise). Dokumente mit Textquelle (`{"type":"text"}`) bleiben in der Zeile und werden wie Text redigiert. Der Adapter hängt die Anhänge als `model.Attachment` (Hash, Medientyp, Daten) an das Event, zu dem der Block gehört (Blockindex → Event `#i`, `toolUseResult.*` → das Tool-Ergebnis), und das Event bekommt als Text einen Platzhalter `[image image/png 34,2 KiB]`; vor v1.3.0 ignorierte der Adapter `image`- und `document`-Blöcke, ein `--reread` legt diese Events deshalb neu an. Der Adapter extrahiert vor dem Parse und vor der Redaction: die Anhänge werden **nicht redigiert** (siehe [Redaction](#redaction)), die Verweise überleben die Redaction (Hex ist nie „hohe Entropie“, der Doppelpunkt macht den Verweis zum Mehrfach-Token).

**Kompression (Store).** `internal/store/rawz` ist die eine Stelle, die `raw` schreibt und liest: ein zstd-Frame (`klauspost/compress`, pure Go) mit **Dictionary-ID im Frame-Header**, ohne Prüfsumme, mit Frame-Content-Size (die unkomprimierte Größe steht im Header, `status` schätzt daraus das Verhältnis ohne zu entpacken), Fenster 1 MiB (eine größere Zeile wird trotzdem komprimiert, nur ohne weiter zurückliegende Treffer). Die Wörterbücher sind in das Binary eingebettet (`internal/store/rawz/dict/`): `raw-v1.zdict` (`0x54520001`), trainiert auf den Auszügen von Migration 5, und `raw-v2.zdict` (`0x54520002`), trainiert auf vollständigen Zeilen mit der Buchhaltung der Harness (`sessionId`, `cwd`, `version`, `usage`, `requestId`, Thinking-Blöcke). Der Decoder kennt **alle** je eingebetteten Wörterbücher (`rawz.Dicts`) und Frames ohne Wörterbuch, der Encoder nimmt das letzte. Ein neues Wörterbuch wird angehängt, nie ersetzt: alte Zeilen bleiben lesbar. Trainiert wird **nur aus synthetischen Zeilen** (`mise run dict:train`, `tools/rawdict`: die Zeilen des Demo-Archivs plus generierte Records in den Formen echter Transkripte, deterministisch); nichts aus `~/.claude/projects` kommt ins Repo. `tools/rawdict measure` misst die Kompression für ein Archiv, nur Zahlen. Die Trainingszeilen sind bei jedem Lauf dieselben (`tools/rawdict samples`); der Wörterbuch-Builder von `klauspost/compress` bricht Gleichstände aber in Map-Reihenfolge, zwei Läufe liefern deshalb byteweise verschiedene, gleichwertige Wörterbücher. Maßgeblich ist das eingecheckte; ein neu trainiertes wird mit neuer ID angehängt, nie an die Stelle des alten gesetzt.

In SQL (`sql`, Tests) entpackt die Funktion `raw_text(raw)` (registriert im Treiber beim Laden von `internal/store`); ein Wert, der kein Frame ist (Textspalte eines älteren Archivs), kommt unverändert zurück. Die Verweise bleiben darin stehen; die vollständige Zeile mit Daten liefert nur `store.RawLine` (Go), das die Blobs einsetzt.

### `blobs` und `event_blobs` { #blobs }

Anhänge liegen seit Migration 6 (#181) einmal je Inhalt in `blobs`, die Zuordnung zu Events in `event_blobs`.

| Tabelle | Spalte | Typ | |
|---|---|---|---|
| `blobs` | `sha256` | TEXT PK | Hex-SHA-256 der Daten, wie sie geliefert wurden; derselbe Wert wie im Verweis `blob:sha256:<hex>` in `raw` |
| | `media_type` | TEXT | `image/png`, `image/jpeg`, `application/pdf`, … aus dem `source`-Objekt |
| | `bytes` | INTEGER | Größe der Daten, wie geliefert |
| | `encoding` | TEXT | `''`: `data` ist wie geliefert (PNG, JPEG, GIF, WebP sind schon komprimiert); `zstd`: `data` ist ein zstd-Frame ohne Wörterbuch (PDF, Text, alles andere) |
| | `data` | BLOB | die Daten |
| `event_blobs` | `event_id` | TEXT | `events.id`, ohne Fremdschlüssel: künftige Umbauten von `events` sollen die Tabelle nicht mitziehen; `--rewrite-raw` räumt die Zeilen eines Events auf |
| | `position` | INTEGER | Reihenfolge der Verweise in der Zeile; `(event_id, position)` ist der Primärschlüssel, WITHOUT ROWID |
| | `sha256` | TEXT FK | → `blobs.sha256`, Index `event_blobs_sha256` |

Der Store (`internal/store/blob.go`) schreibt Blobs in derselben Transaktion wie die Events: `INSERT … ON CONFLICT DO NOTHING` auf `blobs` (Dedup über den Hash, `WriteResult.Blobs`/`BlobBytes` zählen nur neue), die Verweise des Events in `event_blobs`; beim Einfügen eines Events und bei `--rewrite-raw` (das die alten Verweise des Events löscht und neu schreibt; Blobs ohne Verweis bleiben stehen). Vor dem Schreiben rechnet der Store den SHA-256 nach und lehnt einen Anhang ab, dessen Hash nicht zu den Daten passt. `[ingest] store_blobs = false` lässt den Ingest die Daten fallen; `raw` behält den Verweis, der Platzhalter im Text bleibt, `blob` meldet dann „not found“. Lesen: `store.Blob` (voller Hash oder eindeutiges Präfix; `ErrNotFound`, `ErrAmbiguous`), `BlobEvents`, `SessionAttachments` (nur Metadaten, eine Abfrage je Session für `show`), `BlobStats` (`status`, TUI), `RawLine`. Kein Lesebefehl außer `blob` lädt `blobs.data`, und `blob` schreibt Binärdaten nur in `--out DATEI` oder eine Pipe, nie auf ein Terminal; `TestReadPathsDoNotLoadRaw` (#135) prüft auch die Spalte `data`. `backup` kopiert die Datei samt Blobs; `maintenance` baut sie mit um und vergleicht die Zahl der Blobs vor und nach dem Umbau. Die TUI zeigt den Platzhalter im Text und, wo ein Event Anhänge hat, den **Anhang-Viewer** ([TUI](../reference/30-tui.md#anhaenge), `internal/tui/attview`, #184): Er liest über `store.SessionAttachmentList` (Metadaten aller Anhänge einer Session in Verlaufsreihenfolge), `store.EventsAttachments` (dieselben für eine Liste von Events, für die Markierungen in der Trefferliste) und `store.Blob` (die Daten, erst wenn ein Anhang markiert ist). Bilder zeichnet `internal/imgtext` als Text, PDF-Metadaten liest `internal/docmeta` aus den Bytes; kein Lesebefehl lädt die Daten sonst.

### `session_meta` { #session_meta }

Harness-Records, die keine Nachricht sind, aber zu einer Session gehören (Migration 7, [#182](https://github.com/seletz/total-recall/issues/182)): Kontext, den die Harness in eine Runde eingefügt hat, Text, der während der Arbeit des Agenten getippt wurde, Zustand der Session, Index der Datei-Historie, Workflow-Journal, und jeder Record-Typ, den der Adapter nicht kennt. Das Archiv soll für sich stehen: Ist ein Transkript weg, fehlt nichts, was man nachlesen wollte. Diese Records erzeugen **kein Event**, stehen nicht im Volltextindex und zählen in keiner Statistik (`stats`, `daily_activity`, `exchanges`, Arbeitszeit); die Lesebefehle laden sie nicht, nur `sql` und `status` sehen sie.

| Spalte | Typ | |
|---|---|---|
| `seq` | INTEGER PK | Einfügereihenfolge |
| `id` | TEXT UNIQUE | `<harness>:<native id>`; ohne native ID `<harness>:<sha1(session, typ, inhalt)>` |
| `session_id` | TEXT FK | `sessions.id`; ein Meta-Record einer noch unbekannten Session legt eine leere Session-Zeile an und verändert nie `started_at`/`ended_at` |
| `ts` | TEXT NULL | eigener Zeitstempel des Records, sonst der des zuletzt im selben `Parse`-Lauf gesehenen Records mit Zeitstempel, sonst NULL |
| `type` | TEXT | Record-Typ der Harness (`attachment`, `pr-link`, …); die Tabelle kennt keine Typnamen, nur der Adapter |
| `source_id` / `source_offset` | INTEGER FK / INTEGER | wie bei `events` |
| `raw` | BLOB | die **ganze** Zeile, redigiert mit `Redactor.JSON`, komprimiert wie `events.raw` (`rawz`); `raw_text(raw)` entpackt. Große Werte, die der Adapter herausgenommen hat, stehen als `blob:sha256:<hex>` darin (siehe unten) |

Index `session_meta_session(session_id, type)`. Der Adapter liefert sie als `model.Meta` in `model.Record.Meta`; der Store schreibt sie in derselben Transaktion wie die Events (`store.WriteOptions.Meta`, `INSERT … ON CONFLICT(id) DO NOTHING`), `ingest --reread --rewrite-raw` ersetzt auch ihr `raw`. Sie folgen `ingest.store_raw` (aus: keine Meta-Records) und `ingest.raw_max_bytes` (eine größere Zeile wird mit einer Logzeile verworfen, denn die Zeile ist alles, was ein Meta-Record hat).

**Große Werte als Blobs, einmal über alle Sessions.** Ein Meta-Record kann `model.Attachment`s tragen: JSON-Werte, die der Adapter mit `blobref.Lift` aus der Zeile nimmt (ein Objekt oder Array an einem benannten Pfad, als kompaktes JSON, Medientyp `application/json`), und an deren Stelle in der Zeile der Verweis `blob:sha256:<hex>` steht. Der Store legt sie wie die Anhänge der Events in `blobs` ab, einmal je Hash, und verknüpft sie in `meta_blobs(meta_id, position, sha256)` (wie `event_blobs`). Bei Claude Code sind das `shape` des `api-request-shape`-Records (System-Prompt und Tool-Definitionen einer Request-Form) und `attachment.systemPrompt` des `prompt_snapshot`-Attachments: Beide schreibt die Harness jede Runde neu, lokal je rund 100 MB roh bei ein paar hundert verschiedenen Werten. Die JSON-Blobs laufen durch `Redactor.JSON` (System-Prompts enthalten die geladenen Instruktionsdateien, Umgebung, Pfade); da die Maskierung den Hash ändert, ersetzt `ingest` danach den Verweis in der Zeile. **`ingest.store_blobs = false` lässt sie nicht aus:** Der Schalter verwirft die unmaskierbaren Bilder und Dokumente der Events; die Blobs der Meta-Records sind maskierter Text und der einzige Ort, an dem dieser Inhalt steht. Wer System-Prompts nicht will, nimmt `skip_record_types = ["api-request-shape", "attachment/prompt_snapshot"]`. `blob HASH` gibt den Wert als JSON aus, `blob --json` nennt unter `meta_records` die Records, die ihn tragen. Eine Wiederherstellung der Zeile mit dem Wert an Ort und Stelle gibt es (anders als `RawLine` für Events) nicht; die Zeile mit Verweis und der Blob sind zusammen vollständig.

**Einmal je Inhalt und Session.** Claude Code schreibt Zustands-Records (`mode`, `permission-mode`, `atis-latch`, `pr-link`, `bridge-session`) in jeder Runde neu, auf einem lokalen Archiv 170 000 Zeilen mit ein paar hundert verschiedenen Inhalten. Ein Record ohne `uuid` bekommt deshalb als ID den SHA-1 über Session, Typ und die Zeile als kompaktes JSON mit sortierten Schlüsseln ohne `uuid`, `timestamp`, `parentUuid` (`metaHash`): gleicher Inhalt in derselben Session ist dieselbe Zeile, `ts` ist der des ersten Auftretens. Records mit `uuid` (Attachments) heißen `claude:<uuid>` wie Events. Ein Reread ist damit idempotent.

**Welche Claude-Records** (gemessen auf einem lokalen Archiv, 530 Dateien, 859 000 Zeilen, 3,1 GB; „komprimiert“ nach der Dedup je Session mit dem Archiv-Wörterbuch):

| Typ | Zeilen | roh | komprimiert | Entscheidung |
|---|---|---|---|---|
| `api-request` | 66 160 | 971 MB | 104 MB | übersprungen: Request-Cache der Harness (Hashes der Prompt-Blöcke, API-Parameter), ohne die Blobs wertlos |
| `api-request-blob` | 69 263 | 286 MB | 161 MB | übersprungen: Nachrichteninhalte je Hash, wiederholen die `user`/`assistant`-Events |
| `api-request-shape` | 1 073 | 98 MB | 30 MB | aufgenommen: System-Prompt und Tool-Definitionen je Request-Form; `shape` wird Blob, einmal je Inhalt über alle Sessions (Stefans Entscheidung, Zahlen nach Dedup unten) |
| `attachment` | 123 440 | 307 MB | 89 MB | aufgenommen bis auf sieben Subtypen (40 MB): `total_tokens_reminder`, `bash_output_audience_note`, `deferred_tools_record`, `deferred_tools_delta`, `agent_listing_delta`, `skill_listing`, `mcp_instructions_delta` (Kataloge und Erinnerungen der Harness). `prompt_snapshot` (1 479 Zeilen, 102 MB roh, 23 MB komprimiert) kommt mit, `attachment.systemPrompt` wird Blob wie `shape`. Bleiben daneben ~26 MB in ~50 000 Zeilen: `instructions` (die `CLAUDE.md`-Dateien, wie geladen), `file` (@-erwähnte Dateien), `queued_command` (Text, der während der Arbeit des Agenten eingegeben wurde), `hook_success` (Ausgaben der Hooks), `edited_text_file`, `environment`, `invoked_skills`, `task_status`, `remote_session_change`, `date`, `model`, … Ein unbekannter Subtyp wird aufgenommen |
| `queue-operation` | 26 761 | 17 MB | 8,7 MB | aufgenommen: `enqueue`/`dequeue`/`remove` mit Text; ein entferntes Kommando steht sonst nirgends |
| `last-prompt` | 41 523 | 10 MB | 7,8 MB | übersprungen: wiederholt die letzte eigene Nachricht (Resume-Picker) |
| `file-history-snapshot`, `file-history-delta` | 5 074 + 1 396 | 32 MB | 6,2 MB | aufgenommen: Index der Datei-Historie; die Sicherungskopien, auf die er verweist, kommen als Blobs dazu ([#183](https://github.com/seletz/total-recall/issues/183), siehe unten) |
| `pr-link` | 28 293 | 6,3 MB | 146 KB (865 Zeilen) | aufgenommen: Session ↔ Pull Request |
| `bridge-session`, `permission-mode`, `atis-latch`, `mode` | je ~40 000 | 17 MB | 130 KB (~1 300 Zeilen) | aufgenommen, nach Dedup eine Handvoll je Session |
| `cost-state`, `tools-used`, `history-suppression`, `started`, `result` | 2 000 | 0,9 MB | 0,5 MB | aufgenommen: Kosten und Dauer je Modell, benutzte Tools, Workflow-Journal (`subagents/workflows/*/journal.jsonl`, hängt an der Session des Workflow-Agenten `agent-<agentId>`) |
| unbekannt | | | | aufgenommen; `doctor` meldet den Typ weiter, damit die Listen gepflegt werden |

Summe, gemessen nach dem Reread auf einer Kopie des Archivs: 49 MiB komprimiert in 76 766 Zeilen plus 13 MiB JSON-Blobs (517 Werte: 356 verschiedene Request-Formen aus 951 `api-request-shape`-Records, 161 verschiedene System-Prompts und Tool-Listen aus 1 491 `prompt_snapshot`-Attachments; 38 MiB roh, 200 MB in den Transkripten) kommen ins Archiv, 1,27 GB roh bleiben draußen. Der Reread aller 535 Transkripte (240 000 Events) dauerte 4 min 36 s, siehe [Änderungen](../reference/90-aenderungen.md). Die drei Listen (`ingestedTypes`, `metaTypes`, `skippedTypes` samt `skippedAttachmentTypes`) und die Blob-Pfade (`metaLifts`) stehen an einer Stelle im Adapter (`internal/harness/claude/record.go`); `skip_record_types` ergänzt die Ausschlüsse, auch als `attachment/<subtyp>`.

**Datei-Historie** ([#183](https://github.com/seletz/total-recall/issues/183)). Bevor Claude Code eine Datei bearbeitet, kopiert es sie nach `$CLAUDE_CONFIG_DIR/file-history/<session>/<backupFileName>` (`backupFileName` ist `<16 Hex-Zeichen>@v<N>`, ein Hash des Pfads und die Version) und vermerkt die Kopie im Transkript: `file-history-snapshot` trägt den Index aller Kopien bis dahin (`snapshot.trackedFileBackups`, Schlüssel ist der Pfad der Datei, jede Runde wiederholt und erweitert), `file-history-delta` eine neue Kopie (`backup`). Die Kopien liegen außerhalb der Transkripte, und Claude Code löscht sie mit ihnen; deshalb liest sie der normale Ingest, nicht erst ein Reread. Der Adapter (`internal/harness/claude/filehistory.go`) liest beim Parsen eines dieser Records jede genannte Kopie aus dem Verzeichnis der Session (Name ohne Pfadbestandteile, sonst wird er nicht verfolgt), ergänzt im Objekt der Kopie das Feld `"blob":"blob:sha256:<hex>"` (`blobref.Annotate`: fügt vor der schließenden Klammer ein, alles andere bleibt Byte für Byte) und hängt den Inhalt als `model.Attachment` an den Meta-Record, Medientyp `text/plain` (gültiges UTF-8 ohne NUL) oder `application/octet-stream`. Der Store legt ihn wie die JSON-Blobs ab: einmal je Hash in `blobs`, zstd-komprimiert, verknüpft über `meta_blobs`. Nur der erste Record eines `Parse`-Laufs, der eine Kopie nennt, trägt sie; die Wiederholungen in späteren Snapshots bleiben, wie sie sind (sonst läse jede Runde dieselben Dateien neu). Die ID des Records wird vor dem Ergänzen berechnet: ob die Kopie noch da ist, ändert nicht, welche Zeile er ist. **Text geht durch `Redactor.Text`**, vor dem Hash, damit gleicher maskierter Inhalt gleich gehasht wird; `ingest` ersetzt dann den Verweis in der Zeile wie bei den JSON-Blobs. **Binärdateien** lassen sich nicht maskieren und folgen `ingest.store_blobs` wie Bilder (aus: der Verweis bleibt in der Zeile, die Daten nicht). Kopien über 16 MiB (`claude.DefaultFileHistoryMaxBytes`) bleiben draußen, mit einer Logzeile. Fehlt eine Kopie schon, bleibt der Record ohne Verweis, ohne Fehler; der Adapter zählt sie (`Stats.BackupsMissing`) und schreibt je Transkript eine Logzeile. Damit ein späteres `ingest --reread --rewrite-raw` nicht wegwirft, was das Archiv schon hat, ersetzt der Store die Zeile eines Meta-Records nur, wenn die neue mindestens so viele Blob-Verweise trägt wie die gespeicherte (`keepsMoreRefs`; sonst bleibt der Record, wie er ist, `WriteResult.MetaKept`, in der Ingest-Zusammenfassung „N meta records kept“). Der Pfad der Kopien folgt aus der Konfiguration der Harness: das Verzeichnis neben `harness.claude.projects_dir`, also `$CLAUDE_CONFIG_DIR/file-history`; nur der Adapter kennt ihn und das Format, der Store bleibt harness-neutral (keine Schemaänderung). `[ingest] store_file_history = false` schaltet es ab, ebenso `store_raw = false` (ohne Zeile kein Meta-Record). `status` zählt die Blobs getrennt nach Anhängen der Events, JSON-Werten und übrigen Daten der Meta-Records (`files`, JSON `blob_kinds`); `blob HASH` gibt eine Kopie aus, Text auch auf ein Terminal.

Gemessen lokal (nur lesend, 152 Session-Verzeichnisse): 3 431 Kopien mit 210 MiB, davon 10 binär (0,5 MiB); 3 184 verschiedene Inhalte mit 199 MiB, mit zstd (Stufe 3, ohne Wörterbuch) 71 MiB. Die größte Kopie hat 0,9 MiB, die Grenze von 16 MiB greift lokal nie. Die Records nennen 4 069 Kopien je Transkript, 638 davon sind schon gelöscht; jede Kopie auf der Platte wird von einem Record genannt. Auf einer Kopie des Archivs (549 Transkripte) brachte `ingest --all --reread --rewrite-raw` 3 207 Kopien als Blobs, 199 MiB wie geliefert, 71 MiB gespeichert; die Datei wuchs nach `maintenance` von 762 auf 914 MiB, das Backup von 476 auf 596 MiB, der Reread dauerte 6 min ([Änderungen](../reference/90-aenderungen.md)).

**`usage`**, gemessen an 84 752 Assistant-Antworten: `input_tokens` 1,3 M, `cache_creation_input_tokens` 449 M (davon `ephemeral_1h` 395 M, `ephemeral_5m` 54 M), `cache_read_input_tokens` 23,8 G, `output_tokens` 68 M, davon `thinking_tokens` 15,3 M. `tokens_in` ist die Summe der drei Eingabezahlen und damit zu 99,9 % Cache-Reads; Cache-Lesen und -Schreiben haben seit Schema v9 ([#185](https://github.com/seletz/total-recall/issues/185)) eigene Spalten (`tokens_cache_read`, `tokens_cache_write`), nachgefüllt aus `raw`; `tokens_in` bleibt die Summe, damit bestehende Zahlen stabil sind. Thinking-Tokens sind in `output_tokens` enthalten und nicht einzeln gespeichert (nur in `raw`).

### Projekt-Gedächtnis { #memory }

Claude Code führt je Projekt ein Gedächtnis aus Markdown-Dateien (`<projects_dir>/<projekt>/memory/*.md` mit dem Index `MEMORY.md`), außerhalb der Transkripte; der Agent ändert und löscht sie laufend. Seit Migration 8 ([#192](https://github.com/seletz/total-recall/issues/192)) archiviert total-recall sie **versioniert**: Ohne Archiv wären frühere Stände und gelöschte Einträge weg. Gemessen lokal: 424 Projektverzeichnisse, 35 davon mit Gedächtnis, 905 Dateien, alle `.md`, keine Unterordner, 1,9 MiB, die größte 31 KiB, Median 1,7 KiB; nach Änderungszeit 31 Dateien jünger als ein Tag, 135 jünger als eine Woche, 282 älter als 90 Tage. 11 der 35 Projekte haben keine Transkripte mehr.

| Tabelle | Spalte | |
|---|---|---|
| `memory_projects` | `id` | INTEGER PK |
| | `harness`, `key` | UNIQUE; `key` ist der native Projektschlüssel des Adapters (Claude Code: der Verzeichnisname) |
| | `cwd` | Arbeitsverzeichnis des Projekts, NULL solange unbekannt; der Git-Root kommt über `dirs` |
| `memory_files` | `id` | INTEGER PK, zugleich `rowid` von `memory_fts` |
| | `project_id`, `path` | UNIQUE; `path` relativ zum Gedächtnis-Verzeichnis, mit `/`, ohne `.`/`..` |
| | `sha256` | aktueller Inhalt (→ `blobs`), NULL = gelöscht |
| | `size`, `mtime` | Stand auf der Platte beim letzten Lauf (mtime auf Millisekunden wie alle Zeiten) |
| `memory_versions` | `seq` | INTEGER PK, Reihenfolge |
| | `file_id` | → `memory_files.id`; Index `(file_id, seq)` |
| | `ts` | Änderungszeit der Datei; bei einer Löschung die Zeit des Laufs |
| | `observed_at` | Zeit des Laufs, der die Fassung aufnahm |
| | `sha256`, `bytes` | Inhalt (→ `blobs`, Index) und Größe; NULL/0 bei einer Löschung |
| `memory_fts` | `text` | FTS5 (`unicode61 remove_diacritics 2` wie `events_fts`) über den aktuellen Inhalt jeder vorhandenen Datei; eigene Inhaltstabelle, kein External Content, weil der Inhalt nur komprimiert in `blobs` liegt |

**Harness-neutral im Store, Pfadwissen im Adapter** (#186). Der Store kennt nur Harness, Projektschlüssel und Pfade relativ zum Gedächtnis-Verzeichnis. Ein Adapter mit Gedächtnis erfüllt `harness.MemorySource`: `Memory()` listet je Projekt die Dateien (Pfad, absoluter Pfad, Größe, mtime) und sagt mit `ok = false`, dass sein Datenverzeichnis ganz fehlt; `MemoryCwd(key, candidates)` liefert das Arbeitsverzeichnis. Claude Code: jedes Verzeichnis unter `projects_dir` mit einem Unterordner `memory`, darin jede reguläre `*.md`-Datei, auch in Unterordnern, ohne versteckte Dateien und symbolische Links; das Verzeichnis kommt aus dem Feld `cwd` eines Transkripts im Projektverzeichnis (die ersten 1 MiB von bis zu drei Dateien), sonst aus den Arbeitsverzeichnissen der Sessions im Archiv, deren Schlüssel passt (`claude.ProjectKey`: jedes Zeichen außer ASCII-Buchstaben und Ziffern wird `-`). Ein gefundenes Verzeichnis wird wie das einer Session über `dirs` zu Git-Root und Remote aufgelöst; die Projektnamen von `memory` entstehen daraus wie bei `stats --by project`.

**Einlesen** (`ingest.Memory`, aus `ingest.All` bei `ingest.store_memory` und aus jedem Hook nach dem Transkript): je Harness ein Lock (`memory:<harness>`, wie die Quellen; gesperrt zählt als `locked`), der gespeicherte Stand (`store.MemoryState`) gegen die Liste des Adapters. Gelesen wird nur eine Datei, deren Größe oder mtime sich geändert hat; ihr Inhalt läuft durch `Redactor.Text` und geht dann an `store.WriteMemory`, das den Hash bildet: gleicher Hash ändert nur `size`/`mtime`, ein neuer schreibt Blob (`text/markdown`, zstd, `ON CONFLICT DO NOTHING`), Version und Index. Eine gespeicherte Datei, die nicht mehr auf der Platte liegt, bekommt eine Löschung, ebenso alle Dateien eines Projekts, dessen Gedächtnis-Verzeichnis fehlt; fehlt das ganze Datenverzeichnis des Adapters, wird nichts gelöscht. Eine Transaktion je Projekt. Gemessen auf einer Kopie des Archivs: der erste Lauf über 905 Dateien 0,63 s, ein Lauf ohne Änderung 10 ms. Frühere Stände vor dem ersten Lauf gibt es nicht.

**Lesen** (für `memory` und die geplante TUI-Ansicht): `MemoryProjects` (mit Git-Root aus `dirs`, Zahl der Dateien, Löschungen, Fassungen, letzte Änderung), `MemoryFiles` (Stand jetzt oder zu `At`: je Datei die Fassung mit der höchsten `seq` und `ts <= At`; optional mit gelöschten), `MemoryVersions` (je Datei, älteste zuerst), `MemoryContent` (Inhalt einer Datei zu einem Zeitpunkt), `SearchMemory` (FTS über die aktuellen Fassungen, je Projekt, Zeit der aktuellen Fassung, Repo und Harness einschränkbar; die Suche des Typs `memory` von `search --type`), `MemoryStats` (`status`), `BlobMemory` (`blob --json`). Keine Zeile des Gedächtnisses zählt in `stats`, `daily_activity`, `exchanges` oder der Arbeitszeit; `search` sieht es nur mit `--type memory`.

### Pool-Verzeichnis { #pool }

Die Rechner eines Pools legen ihre Backups in ein gemeinsames Verzeichnis, aus dem das Analyse-Tool liest ([#359](https://github.com/seletz/total-recall/issues/359)); kein Dienst, nur Dateien. Aufbau: `<pool>/<host>/archive-….db.zst`, je Host genau eine Kopie, die neueste. `[backup] pool_dir` schaltet es ein: `backup` (CLI und Aktion der TUI, `ops.PublishPool`) ruft nach jedem Backup `pool.Publish`, auch nach einem übersprungenen, damit eine fehlende Kopie mit dem nächsten Hook nachkommt. Die Kopie behält Namen und Änderungszeit (`store.LastBackup` liest die Uhrzeit einer Kopie ohne Uhrzeit im Namen aus der mtime), entsteht als `archive-*.tmp` und wird umbenannt; danach löscht Publish die älteren Kopien des Hosts, nie andere Dateien. Ein Leser (`pool.Scan`, `pool.Open`) schreibt den Pool nie: Er entpackt die Kopie mit `store.Restore` (prüft Schema und `quick_check`) nach `<cache>/<host>/`, merkt sich Name, Größe und Zeit der Pool-Kopie in einer `.src`-Datei und liest mit `mode=ro&immutable=1`, also ohne Sperren und ohne `-wal`/`-shm` (Befund aus #356). `total-recall pool` zeigt das Ergebnis und die Probleme (Ordner ≠ Host im Archiv, gleiche `archive_id` in zwei Ordnern, Archiv vor v11); dieselben Funktionen nutzt das Analyse-Tool in #362.

Warum `backup` und kein rsync-Rezept: Der vorhandene Hook füllt den Pool ohne zweiten Zeitplan (launchd, systemd, cron) und auf allen Plattformen gleich; die Auswahl der neuesten Kopie und das Aufräumen alter Kopien macht derselbe Code wie die Rotation.

### `archive_meta` { #archive_meta }

Kennung des Archivs für einen Pool aus mehreren Hosts (Migration 11, [#358](https://github.com/seletz/total-recall/issues/358)). Schlüssel-Wert-Tabelle (`key` TEXT PK, `value` TEXT):

| Schlüssel | Inhalt |
|---|---|
| `archive_id` | 32 Hex-Ziffern, zufällig, von der Migration einmal erzeugt; Kopien und Backups tragen dieselbe |
| `host` | Config-Schlüssel `host`; `store.WithHost` schreibt ihn beim Öffnen zum Schreiben (`ops.OpenWrite`: Ingest, Hooks, `reindex`, Aktionen der TUI) nur bei einer Änderung, `migrate` gleich nach der Migration (`MigrateOptions.Host`). Lesende und veraltete Stores schreiben nie. |

`store.Archive` liest beides; `status` zeigt es (`ops.HostCell`, gemeinsam mit der TUI). Die Backups behalten ihren Dateinamen; die Kennung steckt im Archiv. Pro Archiv statt pro Session (wie `sessions.host` im Spike #347), weil ein Archiv genau einem Host gehört; die Herkunft je Session braucht erst der zentrale Abgleich (v1.12.0).

### Änderungszähler { #changed_rev }

Ein gemeinsamer Zähler für alle, die eine Kopie des Archivs nachführen: das Analyse-Tool (`build`) und der Abgleich mit einer zentralen Datenbank (`push`, Epic #369) (Migration 12, [#419](https://github.com/seletz/total-recall/issues/419)). `seq` reicht dafür nicht: Es zählt nur neue Events, nicht ein `reindex --actors`, ein nachgetragenes Git-Root, eine ersetzte Rohzeile oder eine neue Fassung einer Memory-Datei.

- `archive_meta.revision` (Text, als Zahl gelesen): archivweit, monoton. `archive_meta.deleted_rev`: Revision der letzten Löschung, `0` ohne.
- `changed_rev INTEGER` mit Teilindex (`WHERE changed_rev IS NOT NULL`) in `sessions`, `events`, `session_meta`, `memory_files`, `memory_versions`: Revision des letzten Einfügens oder der letzten Änderung der Zeile. `NULL` = unverändert seit vor v12; die Migration schreibt keine Zeile um (Millisekunden auch bei 1,3 GiB).
- Trigger je Tabelle (`<tabelle>_revision_ai|au|ad`, aus `revisionTables` erzeugt): AFTER INSERT ohne `changed_rev` und AFTER UPDATE, wenn sich eine Spalte wirklich ändert (alle Spalten außer `changed_rev` und der generierten `display_name`; `TestRevisionColumns` hält die Liste vollständig), erhöhen `revision` und stempeln die Zeile; AFTER DELETE setzt `deleted_rev`. Eine Migration, die einer dieser Tabellen eine Spalte gibt, muss die Trigger neu anlegen.
- `WriteBatchOpts` stempelt die Events und Meta-Records eines Stapels selbst mit einer einzigen neuen Revision (`batchRevision`, im INSERT); der INSERT-Trigger springt dann nicht an. Eine Revision je Stapel statt je Zeile ist genauso sicher, weil ein Leser die Transaktion ganz oder gar nicht sieht, und spart den zweiten Schreibvorgang jeder Zeile: Mit dem Trigger je Zeile kostete `WriteBatch` 30 % mehr, so 13 % (5000 Events mit Rohzeile, 50 Stapel).
- Leser: sich die Revision merken, bis zu der man geladen hat, und je Tabelle `WHERE changed_rev > gemerkt` lesen. Liegt `deleted_rev` darüber oder ist `revision` kleiner als gemerkt (ältere Kopie), alles neu laden. `blobs` sind inhaltsadressiert und brauchen keinen Zähler (Abgleich über have/need); `sources` und `dirs` zählen nicht.

Das Analyse-Tool merkt sich die Revision in `etl_watermark.archive_rev` und lädt neben den Sessions mit neuen Events die mit einer gestempelten Zeile darüber neu, dazu die Sessions, die Werte von einer geänderten Session übernehmen (Subagenten, `continued_in`) ([Analyse-Schema, Laden](analyse-schema.md#laden)).

### Changesets (Live-Abgleich) { #changesets }

Grundlage des Live-Abgleichs eines Agenten-Pools (Epic [#369](https://github.com/seletz/total-recall/issues/369), [#433](https://github.com/seletz/total-recall/issues/433)): Ein Host liefert seine Zeilen als **Changeset** an ein zentrales Archiv (`internal/store/sync.go`). Das lokale Archiv bleibt der Puffer; was die Zentrale nicht bestätigt hat, wird beim nächsten Mal wieder geliefert.

- **Export** (`store.Export(state, limit)`, ab Schema v12, sonst `store.ErrSyncNeedsRevision`): liest in einem Snapshot (eine lesende Transaktion). **Neue Zeilen** nach `seq`: Events, Meta-Records und Fassungen des Gedächtnisses über dem bestätigten Stand (`store.SyncState`: höchste `seq` je Tabelle), je Tabelle höchstens `limit`. **Geänderte Zeilen** nach dem [Änderungszähler](#changed_rev): Events und Meta-Records, die schon geliefert waren und sich danach geändert haben (`reindex --actors`, `--rewrite-raw`, nachgefüllte Spalten), reisen erneut mit `changed` und werden zentral an Ort und Stelle aktualisiert. Das geschieht in einem **Durchgang** (`SyncState.Pass`): Er umfasst die Änderungen bis zur Revision bei seinem Beginn an den Zeilen, die vor ihm geliefert waren, in der Reihenfolge `changed_rev`, `seq` ab einem Cursor, höchstens `limit` je Changeset. Was sich während des Durchgangs ändert, kommt im nächsten. Ist alles des Durchgangs drin, rückt `SyncState.Rev` auf seine Revision vor. **Sessions**: die, zu denen eine Zeile gehört, und am Ende eines Durchgangs die mit `changed_rev` darin (beim ersten Push alle, auch die unverändert seit vor v12). Dazu die `dirs` ihrer Verzeichnisse und die Liste der Blobs, auf die die Zeilen verweisen, **ohne Daten**. `Changeset.Next` ist der Stand nach der Bestätigung; ein leeres Changeset, das nur den Stand bewegt (Ende eines Durchgangs), bestätigt der Sender selbst und exportiert weiter (`Changeset.Done`). Die Zeilen reisen, wie sie gespeichert sind: `text` und `raw` sind auf dem Host schon redigiert, `raw` bleibt ein zstd-Frame, Blobs behalten ihre Kodierung. `ts_local` reist nicht. Löschungen (`deleted_rev`) reisen nicht: die Zentrale behält, was sie bekommen hat.
- **Blobs, have/need**: Die Zentrale nennt mit `store.MissingBlobs` die Hashes, die ihr fehlen; `store.FillBlobs` lädt nur deren Daten. Datei-Historie und JSON-Werte der Meta-Records kommen so mit, die Inhalte des Gedächtnisses ebenso.
- **Import** (`store.Import(host, changeset)`): eine Transaktion je Changeset. Die Zeile einer Session ersetzt die gespeicherte (der Host ist für seine Sessions maßgeblich); Events und Meta-Records mit bekannter ID werden übersprungen, mit `changed` aktualisiert (nur wenn sich eine Spalte wirklich unterscheidet, damit eine doppelte Zustellung zentral keine Revision stempelt; Blob-Verknüpfungen neu, `ImportResult.Updated`), eine Fassung des Gedächtnisses mit gleicher Datei, Zeit, Beobachtung und Inhalt ebenso. Eine doppelte Zustellung nach verlorener Bestätigung ändert deshalb nichts. `ts_local` rechnet die Zentrale in **ihrer** Zeitzone. Ein Blob mit Daten wird gegen Hash und Größe geprüft; ein Verweis auf einen Blob, den die Zentrale weder hat noch bekommt, lässt das ganze Changeset scheitern, ebenso ein Changeset mit neuerem Schema (`store.ErrChangesetTooNew`: die Zentrale wird zuerst aktualisiert) und ein ungültiger Host-Name (`store.ValidHost`: wie der Config-Schlüssel `host` 1 bis 63 Buchstaben, Ziffern, `.`, `_`, `-`, am Anfang ein Buchstabe oder eine Ziffer).
- **IDs über Hosts**: Session-IDs und Event-IDs mit nativer ID sind UUIDs der Harness. Eine ID ohne native ID (`<harness>:<sha1(pfad)>:<offset>`) kann auf zwei Hosts für verschiedene Sessions entstehen, weil die Pfade im Pool gleich heißen; hält die Zentrale die ID schon für eine andere Session, speichert sie die Zeile als `<id>@<host>` (`ImportResult.Renamed`), bei jeder weiteren Zustellung gleich.
- Noch offen bis zur Schema-Migration [#432](https://github.com/seletz/total-recall/issues/432): die Herkunft je Session (eine Session, die zwei Hosts liefern), `sources` und `memory_projects` je Host (gleiche Pfade und Projektschlüssel auf zwei Hosts teilen sich bis dahin eine Zeile).

**Empfänger** (`total-recall receive`, `internal/central`, [#434](https://github.com/seletz/total-recall/issues/434)): ein optionaler Dienst nur auf der Zentrale; die Hosts bleiben dienstfrei. Protokoll v1, alles JSON: `GET /v1/health` ohne Token (`status`, `protocol`, `schema`), `POST /v1/blobs/missing` (`{"hashes":[…]}` → `{"missing":[…]}`, höchstens 100 000 Hashes) und `POST /v1/push` (zstd-komprimiertes Changeset → `store.ImportResult`). Das Token reist als `Authorization: Bearer`; die Zentrale kennt nur seinen SHA-256 aus der Hosts-Datei (`<host> <sha256>` je Zeile, `#` Kommentar, Host oder Token doppelt ist ein Fehler; Default `hosts` neben der Config-Datei) und nimmt den Host-Namen daraus, nie aus der Anfrage; verglichen wird in konstanter Zeit. Die Datei wird bei jeder Anfrage nach Größe und Änderungszeit geprüft und neu gelesen, eine kaputte Fassung lässt die letzte gültige stehen (Log). Antworten: 401 unbekanntes Token, 400 kaputter Body, 413 über `--max-body` (Default 64 MiB komprimiert; der zstd-Decoder darf das Achtfache belegen), 409 neueres Schema, 422 abgelehntes Changeset (Blob passt nicht, fehlt). Lieferungen laufen nacheinander (ein SQLite-Writer), Leser parallel. TLS mit `--tls-cert`/`--tls-key` (ab TLS 1.2) oder ausdrücklich `--no-tls` hinter einem TLS-Proxy; Zeitgrenzen gegen langsame Clients (Header 10 s, Body 5 min). SIGINT/SIGTERM beendet nach den laufenden Lieferungen. Bis zur Freigabe versteckt und nur mit `TOTAL_RECALL_EXPERIMENTAL=sync`.

### Views

- `exchanges`: je menschlicher Nachricht (`actor='human'`) die Anfrage plus die letzte Agenten-Antwort (`role='assistant'`, `kind='message'`) vor der nächsten menschlichen Nachricht derselben Session.
- `daily_activity`: Tag (lokale Zeit Europe/Berlin), Session, Repo, Anzahl human/agent-Events.

### Actor-Klassifikation (Claude Code)

| Fall | actor |
|---|---|
| `type=user`, Text vom Menschen getippt | `human` |
| Text beginnt mit „Another Claude session“, `<agent-message`, `[Cross-session`, `<hc from=` (Nachricht einer anderen Session über das Terminal-Werkzeug `hc`) oder einem Präfix aus `peer_prefixes`; `origin.kind = "peer"` (Nachrichten anderer Sessions über den Socket, `<cross-session-message …>`); Subagent-Hand-back | `peer` |
| Nachricht besteht nur aus einem `<pasted_content …>`-Block, dessen erste nicht leere Zeile mit `<hc from=` oder einem Eintrag aus `peer_paste_headers` beginnt (ein in das Terminal eingefügter Auftrag eines Koordinators) | `peer` |
| Text beginnt mit `<hc>` (Hinweis des Werkzeugs `hc` ohne Absender), auch als einziger eingefügter Block | `automation` |
| Eine menschliche Eingabe, die ein Tool-Aufruf einer **anderen** Session kurz vorher (Fenster `prompt_window`, Standard 120 s) als Argument verschickt hat, etwa `herdr agent prompt w1 "…"`, `tmux send-keys` oder `hc send w1 "…"` | `automation` |
| Die erste Eingabe einer Session, die eine **andere** Session kurz vorher gestartet und mit einem Prompt-Befehl bedient hat (Start-Befehl wie `herdr agent start` oder `hc run --cwd …` nennt Arbeitsverzeichnis oder Branch der Session), auch wenn der Text aus einer Datei, Variable oder Schleife kam | `automation` |
| `<task-notification>`, geplante Prompts („Hourly …“, Scheduled), `isMeta`, `<command-…>`/`<local-command-…>`, `This session is being continued`, `Base directory for this skill`, `<system-reminder>` | `automation` |
| `<bash-input>` | `human` (der Benutzer hat `!cmd` getippt) |
| `<pasted_content …>` sonst | `human` |
| `type=user` mit `tool_result`-Blöcken | `tool` (kind `tool_result`) |
| `type=assistant` | `agent` (Text → kind `message`, `tool_use`-Block → kind `tool_use`) |

Ein Assistant-Eintrag mit mehreren Content-Blöcken ergibt mehrere Events (`<uuid>#<block index>`).

Reihenfolge: zuerst die Textregeln (Peer-Präfixe, Peer-Paste-Kopfzeilen, Automation-Paste-Kopfzeilen, Human-Präfixe, Automation-Präfixe), dann `origin.kind`, dann `isMeta`/`isCompactSummary`/`scheduledTaskId`, dann Subagent-Transkript, sonst `human`. Eine Nachricht, die ein Koordinator per Terminal-Multiplexer in die Session tippt oder einfügt, hat keine harness-seitige Markierung (`origin.kind = "human"`, `promptSource = "typed"`); nur die konfigurierten Präfixe und Kopfzeilen unterscheiden sie von eigener Eingabe. `reindex --actors` wendet die aktuellen Regeln auf gespeicherte User-Nachrichten an: Textregeln auf `text`, die Flags aus `raw`; ohne `raw` (nicht gespeichert oder wegen der Größe weggelassen) entscheiden nur die Textregeln, sonst bleibt der Actor stehen.

**Koordinator-Prompts per Abgleich** (#265). Was ein Koordinator mit einem Terminal-Befehl in die Session eines Workers tippt oder einfügt, trägt im Transkript des Workers dieselben Felder wie eine Eingabe des Menschen (`origin.kind = human`, `promptSource = typed`, `entrypoint = cli`); ein unmittelbareres Signal gibt es nicht. Deshalb vergleicht die Erkennung den Text: Eine Eingabe in Session B ist `automation`, wenn das Argument eines Tool-Aufrufs von Session A ≠ B, höchstens `prompt_window` vor der Eingabe, denselben Text enthält. Verglichen wird ohne Leerraum, Anführungszeichen und Backslashes, ohne die Hülle `<pasted_content …>`, bei langen Texten nur der Anfang (200 Zeichen). Die Tool-Aufrufe liest die Erkennung vollständig: Das gespeicherte Argument ist auf 1 KiB gekürzt (`ingest.tool_input_max`), wo es gekürzt wurde, holt sie es aus der Rohzeile des Aufrufs (`raw`); fehlt die Rohzeile, bleibt der gekürzte Text. Ein Text unter 12 Zeichen („ok“) passt nur zu Aufrufen, die einen Befehl aus `prompt_commands` enthalten; sonst träfe er zu viel. Die Erkennung braucht den Aufruf der anderen Session im Archiv: Beim Einlesen läuft sie nach jedem Lauf über die Zeit der neuen Events, in beiden Richtungen (der Aufruf kann nach der Eingabe eingelesen werden), und `reindex --actors` wendet sie auf den Bestand an. Die Art der Eingabe (`input_kind`) entfällt, wie bei jedem Actor außer `human`.

**Spawn-Aufträge** (#269). Beim Starten eines Workers kommt der erste Auftrag oft aus einer Datei, einer Variablen oder einer Schleife; dann steht der Text in keinem Argument, und der Abgleich findet nichts. Auf dem lokalen Archiv waren das 57 von 318 ersten Eingaben, 99 % der vom Textabgleich gefundenen hatten dagegen einen Start- oder Prompt-Befehl derselben Art vor sich. Deshalb gilt zusätzlich: Die **erste Eingabe** einer Session ist `automation`, wenn eine andere Session höchstens `prompt_window` vorher einen Befehl aus `spawn_commands` oder `prompt_commands` ausgeführt hat, der das Arbeitsverzeichnis oder den Branch dieser Session nennt, und dieselbe Session danach (oder im selben Aufruf, etwa in einer Schleife) einen Prompt-Befehl ausgeführt hat, der den Auftrag liefert. Branches wie `main` und `develop` und Namen unter 4 Zeichen sind kein Bezug. Eine Session, die der Mensch selbst öffnet, hat keinen solchen Befehl vor sich und bleibt `human`; ebenso jede spätere Eingabe in einem gestarteten Worker. **Shell-Funktionen und mehrere Ziele** (Nachtrag zu #269). Koordinatoren definieren den Start in einer Funktion (`spawn(){ …; herdr agent start …; herdr agent prompt …; }`) und rufen sie später mit den Zielen als Argumenten auf. Ein Aufruf derselben Session, der höchstens 10 Minuten nach einer solchen Definition die Funktion als Befehl aufruft (am Anfang oder nach `;`, `&`, `|`, `(`, Zeilenumbruch; ein längeres Wort wie `respawn` zählt nicht), gilt als Start- und Prompt-Befehl, auch wenn nur die Definition `herdr agent start` und `prompt` enthält. Er muss weiter das Arbeitsverzeichnis oder den Branch der Session nennen. Ein Aufruf kann beliebig viele Ziele nennen: Jede Session, die im Fenster danach beginnt, wird einzeln geprüft. Der häufigere Grund, warum solche Aufrufe unerkannt blieben, war die Kürzung: Ziele hinter dem ersten KiB des Aufrufs standen nicht im gespeicherten Text. Auf dem lokalen Archiv kamen bei vollem Text 38 Eingaben mehr durch den Textabgleich und 63 mehr durch den Spawn-Bezug zusammen (von 318 ersten Eingaben).

**Nachrichten über `hc`** (#416). Das Terminal-Werkzeug `hc` stellt eine Nachricht einer anderen Session als `<hc from=SENDER>…</hc>` zu, seine eigenen Hinweise (etwa dass ein Worker beendet ist) als `<hc>…</hc>`; manchmal steht beides allein in einem eingefügten Block. Im Transkript trägt das dieselben Felder wie eine Eingabe des Menschen. Weil die Markierung im Text steht, braucht es keinen Abgleich: Eine eingebaute Textregel macht `<hc from=` zu `peer` und `<hc>` zu `automation`, auch als einziger eingefügter Block (wie `peer_paste_headers`; ein Block mit eigenem Text davor oder danach bleibt `human`). Für Aufträge, die ein Koordinator mit `hc send` tippt oder mit `hc run … claude "…"` als ersten Auftrag mitgibt, stehen `hc send` in `prompt_commands` und `hc run` in `spawn_commands`. Ein Worker, den `hc run` startet und dessen Auftrag im selben Aufruf aus einer Datei kommt (`"$(cat auftrag.md)"`), bleibt ohne folgenden Prompt-Befehl unerkannt, wie bei `herdr agent start`. Auf einer Kopie eines Archivs mit 22140 Nachrichten des Typs `user` änderte `reindex --actors` 901: 880 von `human` zu `peer`, 21 zu `automation`.

Nicht gebaut wurden zwei Signale, die auf dem Archiv nichts beitrugen: der Abgleich mit dem Inhalt von Write-Aufrufen (0 Treffer, der Inhalt steht auch nicht im gespeicherten Tool-Argument) und die Schleifen-Heuristik (gleicher Anfang mehrerer neuer Sessions innerhalb von 2 s: von 23 Sessions 15 schon vom Textabgleich und 4 vom Spawn-Bezug gefunden, 4 allein).

### Welche Claude-Records

Eingelesen: `user`, `assistant`, `system`, `custom-title`, `ai-title`, `agent-name`, `summary`, `session-owner`, `continued-in`. Von den Content-Blöcken einer User-Nachricht werden `text`, `tool_result`, `image` und `document` verarbeitet; `image` und `document` werden zu einem `message`-Event mit Platzhalter (`[image image/png 34,2 KiB]`), ihre Daten zu Anhängen (siehe [`raw`](#raw), [`blobs`](#blobs)), auch innerhalb eines `tool_result`. Bewusst übersprungen (`claude.SkippedRecordTypes`): `api-request`, `api-request-blob`, `last-prompt`, dazu sieben Attachment-Subtypen (`claude.SkippedAttachmentTypes`); der Offset läuft trotzdem weiter. Alle anderen Typen, bekannte (`claude.MetaRecordTypes`: `attachment`, `api-request-shape`, `queue-operation`, `file-history-*`, `pr-link`, `mode`, `permission-mode`, `cost-state`, …) wie unbekannte, werden als [Meta-Records](#session_meta) aufbewahrt; `doctor` meldet Typen, die in keiner der drei Listen stehen. `custom-title`/`ai-title`/`agent-name`/`summary`/`session-owner`/`continued-in` erzeugen kein Event, sondern setzen Felder der Session (`summary` und `ai-title` → `ai_title`, damit ein eigener Titel nie überschrieben wird; `session-owner` → `account_id`, `organization_id`; `continued-in` → `continued_in` als `claude:<continuedInSessionId>`, ohne den Zeitstempel des Records zu übernehmen, denn er stammt vom Zeitpunkt der Fortsetzung und würde `ended_at` verfälschen).


### Crush { #crush }

Der Adapter `internal/harness/crush` liest Crush ab v0.104.0 (geprüft gegen den Quellcode von `charmbracelet/crush` bei v0.104.0, Commit `cb76d94`, und `9bf5585` vom 2026-11-30; Migrationen bis `20261109000000` bzw. `20261130000000`). Quellen sind die `crush.db` der Projekte aus `projects.json` im globalen Datenverzeichnis; er ist eine [Cursor-Quelle](#cursor-quellen): Der Cursor ist die `rowid` der nächsten Nachricht. Eine Assistant-Nachricht ohne `finish`-Teil und ohne `finished_at` streamt noch, der Cursor wartet davor; hat sie sich eine Stunde nicht geändert (`crush.DefaultStaleAfter`, Crush abgestürzt), wird sie gelesen, wie sie ist. Nachrichten anderer Rollen legt Crush fertig an.

| Crush | Archiv |
|---|---|
| `sessions.id` | Session `crush:<id>`; `parent_session_id` → `parent_id` (Subagenten: ID des Tool-Aufrufs oder `<nachricht>$$<aufruf>`, Titel-Sessions `title-<id>`) |
| `sessions.title` | `ai_title` (Crush erzeugt ihn) |
| Projekt aus `projects.json` | `cwd`, daraus Git-Root und Branch |
| `messages.parts[i]` | Event `crush:<nachricht>#<i>`; `source_offset` ist die `rowid` |
| `text` (user) | `message`, Actor `human` (`typed`); in einer Kind-Session `peer`, in einer Titel-Session oder mit `hidden` `automation` |
| `text` (assistant) | `message`, `agent`; Zusammenfassung (`is_summary_message`) `automation` |
| `tool_call` / `tool_result` | `tool_use` (`agent`) / `tool_result` (`tool`), gekürzt wie bei Claude Code |
| `shell_command` | `message`, `human`, `input_kind = bash`: `!befehl` und Ausgabe |
| `sub_agent_report` | `message`, `automation` |
| `binary`, Daten eines `tool_result` | Anhang (Blob) mit Platzhalter `[image image/png 1.2 KiB]` |
| `finish` mit Grund `error` | `system`, `automation` |
| `reasoning`, übrige `finish` | kein Event, nur in `raw` |
| Session-Zeile | [Meta-Record](#session_meta) `session` (ganze Zeile mit Tokens, Kosten, Todos), je Inhalt einmal |

Zeitstempel: Nachricht des Nutzers und Tool-Ergebnis zu `created_at` bzw. `finished_at_ms`, Assistant-Text zu `finished_at`, Tool-Aufruf zu `started_at_ms`. `raw` ist die ganze Zeile der Nachricht als JSON-Objekt, `parts` darin als JSON eingebettet, damit Redaction und Anhänge die Strings sehen.

**Lücken (Prüfung aus [#186](https://github.com/seletz/total-recall/issues/186)).** Das Schema bleibt ohne Änderung; was nicht passt:

- **Tokens** (Entscheidung [#446](https://github.com/seletz/total-recall/issues/446)): Crush speichert keine Tokens je Nachricht. Die Session-Zeile hat `cost` (Summe über alle Schritte) und `prompt_tokens`/`completion_tokens`, die jeder Schritt mit seiner Kontextgröße (Eingabe einschließlich Cache) und seiner Ausgabe **überschreibt** (Crush v0.104.0, `updateSessionTokenCounters`); die Nutzung je Schritt geht nur an Crushs Telemetrie. `events.tokens_*` bleiben bei Crush leer, nichts wird Events zugeordnet, keine Migration. `show` und der Session-Kopf der TUI zeigen die drei Zahlen aus dem neuesten Meta-Record `session` (`ops.LoadSessionUsage`, `crush.ParseSessionUsage`), beschriftet als Summe der Session bzw. Wert des letzten Schritts; `stats` (`TokenStats.WithoutEventTokens`) und das Analyse-Tool (`report.WithoutEventTokens`) nennen bei Token-Auswertungen je Harness die Sessions mit Agenten-Events ohne Tokens je Event.
- **Harness-Version:** Die Datenbank nennt keine Version von Crush, nur den Stand ihres Schemas; `harness_version` bleibt leer, `doctor` zeigt die Migration.
- **Titel ohne neue Nachricht:** Session-Fakten kommen mit den Nachrichten; ändert Crush nur den Titel, sieht ihn das Archiv mit der nächsten Nachricht oder `ingest --all --reread`.
- `account_id`, `organization_id`, `continued_in`: kennt Crush nicht, bleiben leer. Projekt-Gedächtnis und Datei-Historie (`files`: Kopien bearbeiteter Dateien) werden nicht gelesen.
- Hooks: Crush übergibt `session_id` und `cwd`, kein Transkript; der Adapter erfüllt `harness.HookSourcer` und findet zur `cwd` die Datenbank.

## Analyse über einen Pool { #analyse }

Ab v1.11.0 ([#357](https://github.com/seletz/total-recall/issues/357)) wertet ein eigenes Programm, `total-recall-analytics`, die Archive mehrerer Rechner zusammen aus. Erklärung des Schemas: [Analyse-Schema](analyse-schema.md); Bedienung: [Analyse-Tool](../reference/15-analyse.md), Rezept: [Agenten-Pool auswerten](../how-to/70-pool-auswerten.md).

### Pool { #pool-analyse }

Kein Dienst und kein Netzprotokoll: Jeder Rechner legt mit `backup` und `[backup] pool_dir` seine neueste Kopie unter `<pool>/<host>/` ab ([Pool-Verzeichnis](#pool)), das Analyse-Tool liest sie mit `build --pool` (`internal/pool`: Scan, Open in den Cache mit `immutable=1`, Select). Ein Rechner muss beim Auswerten nicht erreichbar sein; es zählt sein letzter Stand. Ein zentraler Abgleich, bei dem Rechner Sessions laufend an ein zentrales Archiv schicken, ist nicht Teil davon.

### Herkunft { #herkunft }

Die Herkunft hängt am Archiv, nicht an der Session: Ein Archiv gehört genau einem Rechner und trägt seine Kennung selbst ([`archive_meta`](#archive_meta): zufällige `archive_id`, `host` aus der Konfiguration). Das Analyse-Tool lädt jedes Archiv als eigene Quelle mit dem Namen seines Hosts und gibt jedem Event diesen Host (`dim_host`, Spalte `host` der Views). Der Wasserstand je Quelle (`etl_watermark`) merkt sich die `archive_id`: dasselbe Archiv unter neuem Namen ersetzt die alte Quelle, ein neues Archiv unter bekanntem Namen lädt ganz. `pool.Select` zählt jedes Archiv einmal (Kopien derselben ID: die neueste; zwei IDs mit demselben Host: beide übersprungen; ohne Kennung: übersprungen). Der Ordnername im Pool entscheidet nichts. Erst ein zentrales Archiv mit Sessions vieler Rechner bräuchte die Herkunft je Session (`sessions.host` wie im Spike #347).

### Analyse-Views { #analyse-views }

Die einzige Schnittstelle der Analyse-Datenbank sind die Views `analytics_*_v1`; Dimensionen, Fakten und Marts dahinter dürfen sich ändern. Spalten und Typen stehen in `analytics/internal/star/project/contract.txt` und werden nach jedem Lauf geprüft (Abweichung: der Lauf wird verworfen). Spalten kommen nur dazu; ein Bruch ergibt `_v2` neben `_v1`. Kein Text in den Views (keine Nachrichten, Titel, Argumente, Rohzeilen), Zeiten in UTC, lokale Tage in der primären Zone des Laufs.

| View | Korn |
|---|---|
| `analytics_sessions_v1` | eine Session |
| `analytics_events_v1` | ein Event |
| `analytics_daily_v1` | lokaler Tag × Host × Projekt |
| `analytics_project_week_v1` | ISO-Woche × Projekt |
| `analytics_session_month_v1` | lokaler Monat des Session-Beginns × Projekt |
| `analytics_tool_month_v1` | lokaler Monat × Projekt × Tool |
| `analytics_tokens_day_v1` | lokaler Tag × Modell |
| `analytics_weekhour_v1` | Wochentag × Stunde (lokal) |
| `analytics_time_slot_v1` | Zone × UTC-Viertelstunde |
| `analytics_worktime_v1` | Arbeitstag × Kategorie × Session (mit Projekt und Host) |
| `analytics_worktime_day_v1` | Arbeitstag × Kategorie, gerundet |

Die Spalten je View: [Referenz](../reference/15-analyse.md#views-vertrag-v1). Die Befehle `usage`, `tokens`, `worktime` und die TUI (`analytics/internal/report`, `analytics/internal/tui`) lesen nur diese Views; ein Test vergleicht ihre Zahlen mit `total-recall stats --json`.

## Neue Harness anbinden

Eine Harness bekommt ein Paket `internal/harness/<name>` mit einem Typ, der `harness.Adapter` erfüllt (`Name`, `Sources`, `Parse`), und wird in `internal/ops` (`Adapters`) samt eigenem Config-Abschnitt `[harness.<name>]` eingehängt. Was keine Nachricht ist, aber zur Session gehört, liefert der Adapter als `model.Meta` ([`session_meta`](#session_meta)): ganze Zeile, Typname der Harness, ID oder Inhalts-Hash, große Inhalte als Anhänge; der Store kennt keine Typnamen. Optional erfüllt er `harness.Reclassifier` (`reindex --actors`) und `harness.MemorySource`, wenn die Harness ein Gedächtnis je Projekt außerhalb der Transkripte führt ([Projekt-Gedächtnis](#memory)). `model.Event.Raw` ist die ganze Zeile; trägt die Harness Bilder oder Dokumente als Base64 in ihren Zeilen, nimmt der Adapter sie mit `blobref.Extract` und einer eigenen Regel (welche Felder Daten und Medientyp tragen) heraus und hängt sie als `model.Attachment` an die Events (siehe [`raw`](#raw)). Alles andere (Redaction, Git-Info, Store, Locking, Offsets, Kompression, Blobs) ist gemeinsam. Für die Setup-Prüfung (`doctor --setup`, Seite setup der TUI) ergänzt die Harness in `ops.setupHarnessChecks` ihre Zeilen: ihre Anbindung (Hooks oder Plugin, mit dem Block zum Kopieren in `Check.Block`) nach `hooks` und ihre Daten nach `transcripts`, nur wenn sie eingeschaltet ist ([#454](https://github.com/seletz/total-recall/issues/454)).

Den Vertrag prüft die Konformitäts-Suite `internal/harness/harnesstest`. Jeder Adapter ruft sie mit synthetischen Fixtures auf:

```go
func TestConformance(t *testing.T) {
	harnesstest.Run(t, func(dir string) harness.Adapter { return New(dir) }, "testdata/projects")
}
```

Die Suite kopiert die Fixtures je Prüfung in ein Temp-Verzeichnis und prüft:

| Prüfung | Vertrag |
|---|---|
| Quellen | `Sources` ist deterministisch (gleiche Liste bei jedem Aufruf und jeder neuen Instanz), absolute Pfade, existierende Dateien, keine Duplikate |
| Felder | jedes Event hat `ID` und `SessionID` mit Präfix `<Name()>:`, einen Zeitstempel, `Kind`, `Role` und `Actor` aus den Mengen in `internal/model`; Session- und Parent-IDs der Records tragen dasselbe Präfix |
| IDs | Event-IDs sind über alle Quellen eindeutig und stabil über Läufe und Instanzen |
| Offsets | `Parse` ab 0 liefert die Dateigröße; erneutes `Parse` ab diesem Offset liefert nichts und denselben Offset |
| Halbe Zeile | eine unvollständige letzte Zeile wird nicht verbraucht (Offset = Anfang der Zeile) |
| Zwei Hälften | Datei an einer Zeilengrenze oder mitten in einer Zeile kürzen, parsen, wieder vervollständigen, ab dem gelieferten Offset weiterparsen: zusammen dieselben Events wie in einem Durchgang |
| Abbruch | mit abgebrochenem Kontext gibt `Parse` `context.Canceled` zurück und emittiert nichts; wird mitten im Lauf abgebrochen oder liefert `emit` einen Fehler, kommt der Fehler zurück, und ab dem gelieferten Offset geht nichts verloren und nichts doppelt |

Token-Zahlen werden beim Hälften-Vergleich nicht verglichen: Claude Code wiederholt die Usage einer API-Antwort in jeder Block-Zeile, der Adapter zählt sie je `Parse`-Aufruf nur einmal. Wird zwischen zwei Blöcken derselben Antwort geteilt, kann die Usage doppelt erscheinen.

Die Fixtures brauchen mindestens eine Quelle mit zwei Records, die Events erzeugen, und jede Quelle endet mit einem Zeilenumbruch. Die Suite testet sich selbst an einem Spielzeug-Adapter mit absichtlich eingebauten Fehlern.

Für die Format-Drift-Prüfung (`total-recall doctor`) implementiert ein Adapter zusätzlich `harness.FormatChecker`; die bekannten Record- und Block-Typen exportiert er, damit Parser und Prüfung dieselben Listen benutzen.

### Datenbanken als Quelle (Cursor) { #cursor-quellen }

Manche Harnesses schreiben kein Transkript, an das nur angehängt wird, sondern eine SQLite-Datenbank, deren Zeilen sie beim Streamen an Ort und Stelle aktualisieren (Crush: eine `crush.db` je Projekt, OpenCode: eine zentrale Datenbank). Ein Byte-Offset ergibt dort keinen Sinn. Ein solcher Adapter erfüllt zusätzlich `harness.CursorSource` (Markierungsmethode `OffsetIsCursor`). Dann ist der Offset von `Parse` ein undurchsichtiger, monotoner Cursor des Adapters (etwa die Position einer Zeile), und `ingest` vergleicht ihn nie mit der Dateigröße: Es speichert den Cursor, den `Parse` liefert, in `sources.offset` und gibt ihn beim nächsten Lauf zurück; ab 0 („von vorn“) liest nur `--reread`. Bewegt sich der Cursor nicht und kommt nichts Neues, zählt die Quelle als unverändert, und ihre Zeile in `sources` bleibt, wie sie ist. `sources.size` ist dann die Größe der Datei, nur zur Anzeige.

Für `Parse` einer Cursor-Quelle gilt:

- Die Datenbank wird nur lesend geöffnet (`mode=ro`), die Harness darf gleichzeitig schreiben (WAL). In die Daten der Harness wird nie geschrieben.
- Es kommen nur fertige Einträge (vollständige Nachrichten, Tool-Ergebnisse). Der Cursor überholt keinen unfertigen Eintrag, damit der fertig geschrieben gelesen wird.
- Jeder Record trägt als `SourceOffset` seines ersten Events den Cursor, an dem sein Lesen beginnt (`model.Record.Offset`); `ingest` speichert vor einem Record diesen Cursor und setzt dort wieder auf. `events.source_offset` ist damit die Position des Eintrags in der Quelle.
- Passt der Cursor nicht mehr zur Quelle (Datenbank ersetzt), beginnt der Adapter selbst wieder bei 0; Events sind idempotent.

Die Konformitäts-Suite hat dafür `harnesstest.RunCursor`. Weil sich eine Datenbank nicht als Text einchecken lässt, baut der Test die Quellen selbst (`harnesstest.CursorFixture`: `Build` legt sie an, `Grow` schreibt weiter wie die Harness, mit einem fertigen und einem noch unfertigen Eintrag, `Finish` schließt den unfertigen ab). Geprüft werden Quellen, Felder, stabile IDs, Abbruch und Fehler von `emit` wie bei `Run`; statt der Zeilen-Prüfungen: Ein erneutes `Parse` ab dem Cursor liefert nichts und denselben Cursor; nach `Grow` liefert `Parse` ab dem alten Cursor genau das Neue (alt plus neu gleich ein Lauf ab 0); nach `Finish` kommt der zuvor unfertige Eintrag vollständig, der Cursor hat ihn nicht übersprungen.

Wo die Datenbanken liegen, weiß der Adapter (`Sources`); einzelne Pfade für `ingest PATH…` beansprucht er über `ingest.PathOwner`.

### OpenCode { #opencode }

OpenCode ([#428](https://github.com/seletz/total-recall/issues/428), gebaut gegen 2.4.3) schreibt keine Transkriptdateien, sondern hält alles in **einer SQLite-Datenbank**: `$XDG_DATA_HOME/opencode/opencode.db`, sonst `~/.local/share/opencode/opencode.db` (auch auf macOS). Die Datei entsteht mit der ersten Session. Tabellen, die der Adapter (`internal/harness/opencode`) liest:

| Tabelle | Inhalt | Abbildung |
|---|---|---|
| `session_v2` | eine Zeile je Session: `directory`, `title`, `version`, `agent`, `model` (JSON), `parent_id` (Subagent), Zeiten, Summen von Kosten und Tokens | Session `opencode:<id>`: `cwd` = `directory`, `ai_title` = `title` (OpenCode unterscheidet erzeugte und eigene Titel nicht), `agent_name` = `agent`, `model` = `model.id`, `harness_version` = `version`, `parent_id`. Dazu die ganze Zeile als Meta-Record `session`; seine ID ist ein Hash ohne die Spalten, die sich jede Runde ändern (Zeiten, Summen) |
| `session_message` | eine Zeile je Nachricht, `type` und `seq` als Spalten, alles andere als JSON in `data` | nach `type`, siehe unten |
| `session_part` | der Inhalt einer Assistant-Runde, ein Teil je Zeile (`text`, `reasoning`, `tool` mit Eingabe, Zustand und Ergebnis); ältere oder importierte Runden tragen ihn stattdessen in `data.content` der Nachricht | Events `<msg>#<ordinal>`, siehe unten |
| `blob` | Bytes von Anhängen, Schlüssel ist der SHA-256 (`media:<hex>` in den Zeilen) | Anhänge der Events; derselbe Hash wie in [`blobs`](#blobs) |

| `session_message.type` | Event |
|---|---|
| `user` | `message`, `human` (`input_kind` `typed`); in einer Subagent-Session `peer`; Text `<hc from=…` → `peer`, `<hc>` → `automation`. Dateien: Base64 in `files[].data` wird wie bei Claude herausgelöst (`blobref.Extract`), `files[].uri = media:<hash>` liest die Bytes aus `blob` und ergänzt `"blob":"blob:sha256:<hex>"` (`blobref.Annotate`); Text plus Platzhalter je Datei |
| `assistant` | erst mit `time.completed` (oder `error`): je Teil `text` → `message`/`agent`, `tool` → `tool_use` (`#<n>`) und, wenn `completed` oder `error`, `tool_result` (`#<n>.result`, Text des Ergebnisses, Dateien als Anhänge). Usage am ersten Event der Runde: `tokens_in` = `input` + `cache.read` + `cache.write`, `tokens_out` = `output` + `reasoning`. `reasoning` und unbekannte Teile werden Meta-Records `part/<typ>`, die Nachricht selbst (Modell, Usage, Kosten, Ende) Meta-Record `assistant` |
| `shell` (`!befehl`) | `message`, `human`, `input_kind` `bash`, Text = Befehl; die Ausgabe als `tool_result` mit `tool_name` `shell`; erst wenn der Befehl beendet ist |
| `synthetic`, `skill` | `message`, Rolle `user`, `automation` |
| `system` | `system`, `automation` |
| `compaction` | abgeschlossen: Zusammenfassung als `message`, `automation`; gescheitert: Meta-Record; laufend: noch nichts |
| `agent-switched`, `model-switched`, `location-switched`, `idle`, unbekannte | Meta-Records mit dem Typ als Namen |

`raw` ist die Zeile als ein JSON-Objekt: `{"table":"session_message","id":…,"session_id":…,"type":…,"seq":…,"time_created":…,"time_updated":…,"data":<data>}`, bei Teilen entsprechend mit `session_part`. Die Event-IDs stehen fest (`opencode:<msg_id>`, `opencode:<msg_id>#<ordinal>`), ein erneutes Lesen ist idempotent.

**Lesestand statt Byte-Offset.** Die Quelle ist die eine Datenbank. Der Wert, den `Parse` nimmt und zurückgibt, ist kein Byte-Offset, sondern ein Cursor: die jüngste Änderungszeit (`time_updated`, Unix-Millisekunden) der schon gelesenen Zeilen. Für eine Nachricht zählt die jüngste Änderung der Zeile und ihrer Teile. OpenCode schreibt eine laufende Runde laufend in dieselben Zeilen; der Adapter gibt deshalb nur Fertiges aus (siehe Tabelle), und eine unfertige Zeile kommt wieder, sobald ihre Änderungszeit den Cursor überholt. **Gleiche Millisekunde:** OpenCode setzt `time_updated`, bevor es committet; eine Zeile, die erst nach dem Lesen committet wird, kann dieselbe Millisekunde tragen wie die jüngste gelesene und wäre mit `time_updated > cursor` verloren. Der Cursor bleibt deshalb höchstens bis `opencode.SettleTime` (30 s) vor dem Beginn des Lesens: Was in diesem Fenster geändert wurde, wird sofort ausgegeben und beim nächsten Lauf noch einmal gelesen (idempotent über die festen IDs), eine spät committete Zeile liegt immer hinter dem Cursor (`TestCursorSameMillisecondWrittenLater`). Jeder Record trägt als Offset den Cursor, ab dem er wieder gelesen wird (`time_updated − 1`), damit ingest an einer Chargengrenze ohne Verlust weitermacht; `events.source_offset` hält diesen Wert. Der Adapter ist eine [Cursor-Quelle](#cursor-quellen) (`harness.CursorSource`). Anders als ein Zeilen-Cursor bleibt dieser nicht vor einem unfertigen Eintrag stehen: Jede Änderung setzt `time_updated` neu, die fertige Fassung liegt also immer hinter dem Cursor und wird gelesen, während die übrigen fertigen Einträge der Runde nicht jedes Mal neu kommen. Ist der Cursor jünger als jede Änderung in der Datenbank (Datenbank ersetzt oder zurückgesetzt), liest der Adapter ab 0.

**Nur lesen.** Der Adapter öffnet die Datenbank mit `mode=ro` und `query_only`, liest in einer Lese-Transaktion (ein konsistenter Stand, auch während OpenCode schreibt) und schreibt nie; eine Datenbank im WAL-Modus liest SQLite dabei über ihre `-shm`-Datei mit.

**`doctor`.** `CheckFormat` meldet Nachrichtentypen außerhalb von `EventTypes`/`MetaTypes`, Inhaltstypen außerhalb von `PartTypes` und Zustände von Tool-Aufrufen außerhalb von `ToolStates` (`assistant/<typ>`, `tool/<zustand>`), fehlende Felder je Typ, Zeilen ohne JSON-Objekt in `data`, fehlende Tabellen (`schema/<tabelle>`) und Schema-Migrationen von OpenCode, die jünger sind als `opencode.LatestMigration` (`migration/<id>`): Dann hat OpenCode seine Tabellen geändert, und der Adapter sollte nachgezogen werden. Die Versionen kommen aus `session_v2.version`.

**Lücken zum gemeinsamen Schema** ([#186](https://github.com/seletz/total-recall/issues/186)): `account_id`, `organization_id` und `continued_in` bleiben leer (OpenCode kennt Forks, `fork_session_id`, aber keine Fortsetzung; der Fork steht im Meta-Record `session`). Kosten je Runde stehen nur in `raw` des Meta-Records `assistant`. Ein eigener Titel lässt sich von einem erzeugten nicht trennen. Hooks wie bei Claude Code hat OpenCode nicht; eingelesen wird über `ingest --all`.

## Redaction

Vor dem Schreiben werden `text` und `raw` maskiert (`«redacted:<art>»`), dazu die JSON-Blobs der Meta-Records (`Redactor.JSON`) und die Text-Kopien der Datei-Historie (`Redactor.Text`); die Anhänge (Bilder, Dokumente in [`blobs`](#blobs)) **nicht**: Ein Bild lässt sich nicht redigieren, ohne es zu zerstören, und sein Hash muss zu den Daten passen. Wer in Screenshots Geheimnisse zeigt, archiviert sie; `[ingest] store_blobs = false` lässt die Daten weg. Maskiert werden: Private-Key-Blöcke, AWS-/GitHub-/Slack-/OpenAI-/Anthropic-Token-Formate, JWTs, `op://`-Referenzen bleiben (sind keine Geheimnisse), `password=…`/`passwort: …`/`token: …`-Zuweisungen, Basic-Auth in URLs, hochentropische Strings ≥ 32 Zeichen in Zuweisungen. Redaction ist nicht umkehrbar. Tests mit Positiv- und Negativfällen (z.B. Git-SHAs und UUIDs dürfen nicht maskiert werden).

`text` läuft durch `Redactor.Text`: Die Regeln greifen tokenweise, ein Treffer ersetzt nur den Treffer, die Umgebung bleibt lesbar. `raw` (auch das der Meta-Records) läuft durch `Redactor.JSON`, das die Zeile als JSON liest und nur String-Werte anfasst (Schlüssel, Zahlen, Reihenfolge und Leerraum bleiben byteweise erhalten). Je String-Wert gilt die Reihenfolge wie in `Text`: Steht der Wert unter einem sensiblen Schlüssel (`password`, `secret`, `token`, `api_key`, `authorization`, … wie in den Zuweisungsregeln) und sieht nach einem Geheimnis aus (kein Platzhalter, keine Referenz, kein Typ), wird der ganze Wert `«redacted:secret»`. Sonst gelten die Textregeln auf den Wert, tokenweise. Nur wenn die keinen Treffer liefern und der Wert selbst **ein einziges Token** ist (≥ 32 Zeichen, ohne Leerraum, aus `[A-Za-z0-9+/=_.-]`) mit hoher Entropie, wird er als Ganzes `«redacted:high_entropy»`. Prosa, Shell-Befehle, Diffs, Tool-Ausgaben und Pfade enthalten Leerraum oder andere Zeichen und werden darum nie als Ganzes maskiert; das war bis v1.0.2 anders ([#130](https://github.com/seletz/total-recall/issues/130): `JSON` prüfte jeden Wert als Ganzes auf Entropie, lange Werte ab 32 Zeichen verschwanden komplett). Das Regressionsmuster steht in `internal/redact/redact_test.go` (`TestJSONTranscriptLineRegression`). Weil `raw` jetzt jeden Wert durch alle Textregeln schickt, hat jede Regel eine billige Vorprüfung (Literal wie `ghp_`, `AKIA`, `eyJ`, `://`, ein Schlüsselwort wie `token` in der Kleinschreibung, oder eine Folge von 32 Token-Zeichen für `high_entropy`); der reguläre Ausdruck läuft nur, wenn sie zutrifft. Auf echten Transkripten ist `JSON` damit etwa doppelt so schnell wie vor dem Fix.

String-Elemente in **Arrays** haben keinen eigenen Schlüssel. Sie bekommen seit v1.3.0 dieselbe Prüfung wie Objektwerte, mit dem Schlüssel des Arrays als ihrem Schlüssel (durch geschachtelte Arrays hindurch vererbt; `JSON` führt dafür einen Stapel der offenen Container): Unter einem sensiblen Schlüssel (`"passwords": [...]`) wird jedes Element, das nach einem Geheimnis aussieht, `«redacted:secret»`; sonst gelten die Textregeln tokenweise; findet die nichts und ist das Element ein einziges Token ≥ 32 Zeichen mit hoher Entropie, wird es als Ganzes `«redacted:high_entropy»`, außer der Schlüssel des Arrays benennt Bezeichner (`messageIds`, `ids`, `signatures`, `paths`, …, `identifierValue`, jetzt auch mit Endung `ids`). Zusätzlich zählt in einem Array das vorangehende Element als Schlüssel, wenn es eine Option mit sensiblem Namen ist (`--token`, `--api-key`, `--password`, `-passwd`, …, `flagKey`: beginnt mit `-`, danach nur ein Optionsname aus `[A-Za-z0-9_-]`, Name wie bei den Zuweisungsregeln): dann wird das folgende Element als Ganzes `«redacted:secret»`, auch wenn es kurz ist, sofern es nach einem Geheimnis aussieht (`plausibleSecret`: kein Platzhalter wie `${TOKEN}` oder `<pw>`, keine `op://`-Referenz). Ein bloßes Wort `token` ohne Bindestrich zählt nicht (Prosa in einer Wortliste), ebenso wenig ein Wortfetzen mit Bindestrich, der `secret` nur enthält. Der Vorgänger wird nur innerhalb desselben Arrays gemerkt: eine Zahl oder ein Objekt dazwischen löscht ihn, ein `--token` am Ende eines Arrays wirkt nicht auf den nächsten Objektwert. Vor v1.3.0 liefen Array-Elemente nur durch die Textregeln; ein Geheimnis ohne bekanntes Format in `["--api-key", "<token>"]` blieb in `raw` stehen ([#162](https://github.com/seletz/total-recall/issues/162)). Prosa, Befehle, Pfade, Diffs, SHAs, UUIDs und lange Bezeichner in Arrays enthalten Leerraum, beginnen mit `/`, sind Hex oder haben keine Ziffern und bleiben darum erhalten; Werkzeugnamen der Form `mcp__server__tool` schließt `highEntropy` jetzt über den doppelten Unterstrich aus, auch in `text` (`TestJSONArrayElements`). Gemessen an den Rohzeilen echter Transkripte ändert die Regel nur eine Handvoll von Millionen Array-Elementen, im gespeicherten Auszug praktisch keines. Ein Archiv zieht den Bestand mit `ingest --all --reread --rewrite-raw` nach.

Reparatur eines Archivs, dessen `raw` so beschnitten wurde, oder das vor v1.3.0 nur Auszüge und keine Blobs hat: `ingest --all --reread --rewrite-raw` liest jede Quelle ab Offset 0, redigiert jede Zeile neu (die ganze Zeile, siehe [`raw`](#raw)) und schreibt bei bestehenden Events nur `raw` und `raw_truncated` neu (`store.WriteOptions.RewriteRaw`: ein `UPDATE` dieser zwei Spalten vor dem `INSERT … ON CONFLICT DO NOTHING`), dazu die Anhänge der Zeile in `blobs` und die Verweise des Events in `event_blobs` (alte Verweise des Events werden ersetzt). Auch ein Event ohne `raw` (altes Limit, `raw_truncated = 1`) bekommt die Zeile. `text`, `actor` und die FTS-Tabelle bleiben unberührt; der Trigger `events_fts_au` reagiert nur auf `UPDATE OF text`, und `reindex --actors` kollidiert nicht. Session-Zahlen bleiben gleich; Events kommen nur hinzu, wo der Adapter Zeilen jetzt anders liest (Bild-Blöcke, die vor v1.3.0 übersprungen wurden). `Summary.RawRewritten` zählt die neu geschriebenen Zeilen, `Blobs`/`BlobBytes` die neuen Blobs. Der Lauf ist abbrechbar und wiederholbar: Jede Charge (500 Events oder 64 MiB Anhänge, `ingest.DefaultBatchBytes`) ist eine Transaktion, der Offset der Quelle wird mit ihr gespeichert, ein zweiter Lauf schreibt dieselben Zeilen noch einmal und ändert nichts. Für gelöschte Quellen bleibt alles, wie es ist: das Nachtragen geht nur, solange die Transkripte existieren.

## Git-Info

`gitinfo.Resolve(cwd)`: existiert `cwd`, dann `git -C cwd rev-parse --show-toplevel`, `git remote get-url origin`, `git branch --show-current`. Für Worktrees wird der Hauptrepo-Root über `git rev-parse --git-common-dir` bestimmt. Existiert `cwd` nicht mehr (gelöschter Worktree), wird zum nächsten existierenden Elternverzeichnis gegangen, das ein Git-Repo ist. Ist auch das kein Repo und liegt `cwd` unter `<pfad>/<repo>__worktrees/` (Worktree-Layout von worktrunk), wird `<pfad>/<repo>` aufgelöst. Ergebnis wird in Tabelle `dirs(cwd PK, git_root, git_remote_url, resolved_at)` gecacht, damit es nach dem Löschen eines Worktrees erhalten bleibt. Ein Treffer gilt für immer, „kein Repo“ wird nach 7 Tagen neu geprüft. Je Lauf wird jedes `cwd` höchstens einmal aufgelöst. Remote-URLs werden normalisiert (`git@github.com:o/r.git` → `https://github.com/o/r`), Credentials entfernt.

## Ingest, Hooks, Nebenläufigkeit

- `ingest [PATH…]`: einzelne Dateien. `ingest --all`: alle Quellen aller Adapter (= Nachlesen). `ingest --regit`: Git-Info für das `cwd` jeder Session neu auflösen (am `dirs`-Cache vorbei), `dirs` und `sessions.git_root`/`git_remote_url` aktualisieren; löst sich ein `cwd` nicht mehr auf, bleibt der gecachte Treffer. `ingest --reread` (mit `PATH…` oder `--all`): die Quellen ab Offset 0 lesen statt ab dem gespeicherten Lesestand (`ingest.Deps.Reread`); Events sind idempotent, Sessions werden gemerged, der neue Offset ist wieder das Dateiende. Für Altbestand nach einer Migration, die Session-Felder oder [Meta-Records](#session_meta) aus bisher übersprungenen Records ergänzt. `ingest --reread --rewrite-raw`: zusätzlich `raw` und `raw_truncated` bestehender Events (und `raw` bestehender Meta-Records) aus der neu redigierten Zeile ersetzen und ihre Anhänge als Blobs nachtragen (`ingest.Deps.RewriteRaw`, siehe [Redaction](#redaction)); nur mit `--reread` und nur bei `ingest.store_raw = true`, sonst würde `raw` geleert. `ingest --hook`: liest Hook-JSON von stdin (`transcript_path`, `session_id`, `cwd`, `hook_event_name`), liest diese Datei ein, und bei `SessionStart` zusätzlich `--all`.
- `--detach`: startet sich selbst als losgelösten Hintergrundprozess (neue Session-ID, stdin-Daten als Argument/Tempdatei) und kehrt sofort mit Exit 0 zurück. Hooks dürfen die Harness nie bremsen oder blockieren; Fehler gehen ins Log, Exit-Code im Hook-Modus ist immer 0.
- SQLite im WAL-Modus, `busy_timeout` 10 s. Je Quelldatei ein Lock (Lockfile in `locks/` neben der DB, `flock` ohne Warten: eine gesperrte Datei wird übersprungen), damit zwei parallele Läufe dieselbe Datei nicht doppelt lesen. Events sind ohnehin idempotent (`INSERT … ON CONFLICT DO NOTHING`).
- Geschrieben wird in Batches (500 Events) je Transaktion, zusammen mit dem Offset der ersten noch nicht geschriebenen Zeile. Ein Absturz verliert und verdoppelt daher nichts.
- `--detach` übergibt das Hook-JSON in einer Tempdatei (`--hook-payload`, intern), der Kindprozess löscht sie nach dem Lesen. Stdout/stderr des Kindprozesses gehen ins Log.
- Jeder Hook liest nach den Transkripten das [Projekt-Gedächtnis](#memory) (bei `ingest.store_memory`), `SessionStart` über `--all`. Ohne Änderung kostet das ein `stat` je Datei und eine Abfrage.
- Im Hook-Modus schreibt `ingest` nichts auf stdout (bei `SessionStart` landete das im Kontext der Session).
- Nur vollständige Zeilen lesen; eine halb geschriebene letzte Zeile bleibt für den nächsten Lauf.
- **Wartung und Dateitausch.** `maintenance` baut die Datei mit neuer Seitengröße auf einer Kopie neu auf (`PRAGMA page_size` + `VACUUM INTO`, geht auch aus dem WAL-Modus) und tauscht sie per `rename` aus. Ein Prozess, der die alte Datei schon offen hat, würde nach dem Tausch in deren Inode weiterschreiben; deshalb hält jedes schreibende Öffnen über die CLI (`store.WithLockDir`: `ingest`, `backup`, `reindex`) ein geteiltes `flock` auf `locks/maintenance.lock` bis zum Schließen, und `maintenance` nimmt dasselbe Lock exklusiv (Polling bis `--wait`, sonst `ErrWritersActive`); `migrate` nimmt es auf demselben Weg. Weil `flock` Schreiber nicht nachrangig behandelt und laufend neu öffnende Hooks die Wartung aushungern könnten, kündigt sie sich vorher mit einem exklusiven `flock` auf `locks/maintenance.pending` an, das sie bis zum Ende hält; ein Schreiber nimmt sein geteiltes Lock nur, wenn er die Ankündigung frei vorfindet. Sobald die Wartung wartet, startet also kein neuer Schreiber mehr, sie muss nur die schon offenen überdauern. Ein Schreiber, der auf die Ankündigung oder das exklusive Lock trifft, wartet nicht, sondern scheitert sofort mit `ErrMaintenance`; im Hook-Modus ist das eine `INFO`-Zeile und Exit 0, der nächste Hook liest ab dem gespeicherten Offset weiter. Lesende Befehle brauchen kein Lock. Unter dem Lock: `PRAGMA wal_checkpoint(TRUNCATE)` (Abbruch mit `ErrReadersActive`, wenn Leser es verhindern, sonst würde die alte `-wal` zur neuen Datei gepaart), Kopie bauen, `PRAGMA integrity_check` und Zeilenzahlen vergleichen, `-wal`/`-shm` entfernen, `rename`. Vorher: Platzprüfung (etwa 2× Dateigröße neben der DB, halbe im Backup-Ordner, `syscall.Statfs`), Backup wie `backup`, Reste `archive.db.maint-*` früherer Läufe entfernen. Jeder Fehler vor dem `rename` lässt das Original unverändert und löscht die Kopie (auch bei `SIGINT`, der Befehl bricht über den Kontext ab). `--dry-run` baut und misst die Kopie ohne Lock und Backup. `status` zeigt `page_size` und einen Hinweis unter 16384.

Nennt ein Hook keine Datei (`transcript_path`), sondern nur `cwd` (Crush), fragt `ingest --hook` die Adapter, die `harness.HookSourcer` erfüllen, nach den Quellen zu diesem Verzeichnis.

Hooks für Claude Code (`total-recall hooks print --harness claude` gibt diesen Block aus, eingetragen wird er manuell bzw. über die dotfiles):

| Event | Befehl |
|---|---|
| `Stop`, `SubagentStop` | `total-recall ingest --hook --detach` |
| `SessionStart` | `total-recall ingest --hook --detach` (liest zusätzlich alles nach) |
| `SessionEnd` | `total-recall ingest --hook --detach` und `total-recall backup --if-older 24h --detach` |

## Schema-Versionierung

- Die Tabelle `schema_version` hält die Version der Datenbank. Jede Migration ist ein SQL-Block in `internal/store/schema.go`, Version = Position in der Liste. Daneben, parallel und ebenfalls nur anhängend: `migrationNotes` (je Migration eine Zeile Beschreibung und der zusätzliche Platzbedarf während der Migration als Faktor der Dateigröße; ein Test prüft, dass beide Listen gleich lang sind) und `migrationSteps` (der Go-Teil einer Migration, die nicht mit SQL allein auskommt, etwa weil sie alle Events umschreibt; er läuft in derselben Transaktion nach dem SQL-Block, vor dem Setzen von `schema_version`, und meldet seinen Fortschritt über `report(done, total)`).
- **Migrationen sind vorwärts-only. Eine bestehende Migration wird nie geändert, neue werden nur angehängt.** Ein neues Schema ist eine Minor-Version, weil der Nutzer die Migration selbst auslöst; was sonst zur stabilen Schnittstelle zählt, steht in der Referenz unter [Versionierung](../reference/60-versionierung.md).
- **Kein Befehl migriert von selbst.** `store.Open` legt eine neue, leere DB direkt in der neuesten Version an; eine bestehende DB mit älterem Schema lehnt es mit `ErrSchemaOutdated` ab, eine mit neuerem wie bisher mit `ErrSchemaTooNew`. Grund: Eine Migration kann alle Events umschreiben und Minuten dauern; so etwas darf nicht unbemerkt in einem Hook passieren. Der Nutzer sichert vorher und entscheidet, wann.
- `migrate [--dry-run] [--yes] [--wait DAUER] [--json]` (`store.PlanMigration`, `store.Migrate`): zeigt Version der DB und des Programms, je ausstehender Migration ihre Beschreibung, den Pfad der Kopie und den nötigen freien Platz (Kopie + größter Platzfaktor × Dateigröße + ein Viertel Reserve); fragt nach Bestätigung (`--yes` für Skripte, `--dry-run` zeigt nur den Plan). Dann: Platzprüfung (`ErrDiskSpace`), exklusives Lock wie `maintenance` (`locks/maintenance.pending`, dann `maintenance.lock`; wartet bis `--wait` auf schon offene Schreiber, sonst `ErrWritersActive`; Hooks, die währenddessen starten, überspringen ihren Lauf), Öffnen mit `store.AllowOutdated()`, Kopie `<db>.pre-v<N>.bak` per `VACUUM INTO` neben die DB (N = alte Version), dann jede Migration in eigener Transaktion mit `wal_checkpoint(TRUNCATE)` danach, damit die WAL einer großen Migration nicht stehen bleibt. Ein Fehler lässt die DB auf der letzten vollständigen Version, die Kopie bleibt liegen. Fortschritt kommt über `MigrateOptions.Progress` (`store.Progress{Version, Done, Total}`); die CLI gibt ihn höchstens alle zwei Sekunden und am Ende aus.
- **Veraltete DB (älter als das Programm):**
  - Schreibende Befehle (`ingest`, `reindex`, `maintenance`) scheitern mit `ErrSchemaOutdated`; die Meldung nennt den Weg: `total-recall backup`, dann `total-recall migrate`. Geschrieben wird nichts.
  - Im Hook-Modus ist das kein Fehler: eine `WARN`-Zeile im Log, höchstens einmal je Meldung und Tag (Marker `locks/schema-warned`), Exit 0, Lesestand (`sources.offset`) unverändert. Der erste Hook nach der Migration liest nach (`SessionStart` liest alles), es geht nichts verloren.
  - `backup` öffnet mit `store.AllowOutdated()` und funktioniert ohne Migration: Es ist der empfohlene Schritt davor.
  - Lesende Befehle öffnen read-only, warnen auf stderr (`store.SchemaWarning`) und laufen, soweit sie keine neuen Spalten brauchen; scheitert eine Abfrage an einer fehlenden Spalte oder Tabelle, trägt der Fehler dieselbe Anleitung. `status` zeigt `MIGRATION PENDING` in der Zeile `schema` und `migration_pending` im JSON, `doctor` meldet die ausstehende Migration als Befund (Exit 2), die TUI zeigt in der Kopfzeile `migration pending: total-recall migrate` statt der Ladezeit und bemerkt die Migration beim nächsten `Poll` (`store.MigrationPending`).
- Ist die DB neuer als das Programm: `ErrSchemaTooNew`, auch lesend; im Hook-Modus geloggt (`ERROR`), Exit 0, nichts geschrieben.
- `TestMigrateFromEveryVersion` baut die DB in jeder historischen Version (`store.CreateAtVersion`, auch für Tests anderer Pakete), füllt sie, prüft, dass `Open` sie ablehnt, und migriert mit `Migrate` auf den neuesten Stand. Neue Migrationen sind damit automatisch gegen alle älteren Stände getestet; wer Daten anfasst, ergänzt dort Beispielzeilen. Weitere Tests: kein Automigrieren durch `ingest`, Hook, `backup`, `maintenance` und `reindex`; ein Hook auf einer veralteten DB verliert nichts; `--dry-run` und ein Abbruch ändern nichts.
- Eine Migration ist ein SQL-Block (`migrations`), dazu je Version ein Eintrag `migrationNotes` (`Summary`: was sie tut, bei langen Migrationen die Dauer; `Space`: zusätzlicher Platz als Faktor der Dateigröße, 0 für ALTER TABLE, 1 oder mehr, wenn jede Zeile neu geschrieben wird) und optional ein Go-Schritt `migrationSteps[v]` (`func(ctx, tx, report)`, gebaut aus dem migrierenden Store, damit er dessen Optionen kennt), der in derselben Transaktion nach dem SQL und vor dem Setzen von `schema_version` läuft und seinen Fortschritt über `report(done, total)` meldet. Bricht er ab, bleibt die DB auf der alten Version.
- **Migration 5** (`raw` als zstd-BLOB, `source_id`): Das SQL legt `sources` mit `id` neu an (Pfad → ID, fehlende Pfade aus `events.source_path` bekommen eine Zeile) und die Tabelle `events_v5`; der Go-Schritt (`migrateRawV5`) kopiert die Events in Chargen von 1000 unter Beibehaltung von `seq`, komprimiert `raw` (bis v1.2 entschlackte er es dabei zum Auszug; seit #180 nicht mehr, ein v4-Archiv behält beim Migrieren seine ganzen Zeilen), bildet `source_path` auf `source_id` ab, tauscht die Tabellen (die Views werden dafür aus `sqlite_master` gesichert, gelöscht und wieder angelegt, weil SQLite eine Tabelle nicht umbenennt, solange eine View eine fehlende nennt), legt Indizes und FTS-Trigger neu an (`eventsIndexSQL`) und lässt FTS5 den Index gegen die neue Tabelle prüfen (`integrity-check`); weil `seq` die `rowid` des externen Volltextindex ist, muss der nicht neu gebaut werden. `Space` ist 0,5: Die WAL wächst während der Migration auf gut ein Drittel der Datei (gemessen 0,36; nur die neue Tabelle wird geschrieben, die alten Seiten wandern auf die Freiliste), mit Kopie und Reserve verlangt `migrate` damit knapp das Doppelte. Auf einer Kopie eines echten Archivs (233 198 Events, 1,1 GiB): 25 s; die Datei ist danach bis zu `maintenance` größer als vorher (Freiliste), danach mit 16-KiB-Seiten 438 MiB.
- **Migration 6** (`blobs`, `event_blobs`, #181): nur SQL, legt die beiden Tabellen und den Index an, bewegt keine Daten (`Space` 0, Sekunden). Was sie nicht tut: Zeilen vervollständigen und Anhänge aus bestehenden `raw`-Auszügen holen; die Auszüge von Migration 5 enthalten die Bilder gar nicht mehr. Dafür liest `ingest --all --reread --rewrite-raw` die Transkripte neu (siehe [Redaction](#redaction)), als eigener Schritt nach `migrate`, abbrechbar und wiederholbar; die Migration selbst bleibt kurz und braucht keinen Platz.
- **Migration 8** ([Projekt-Gedächtnis](#memory), #192): legt `memory_projects`, `memory_files`, `memory_versions`, `memory_fts` und zwei Indizes an (`Space` 0). Auf einer Kopie des Archivs (803 MB) 0,9 s, die Datei wächst um 0,2 MB. Daten bewegt sie keine: Der nächste `ingest --all` (oder Hook) nimmt das Gedächtnis auf, wie es auf der Platte liegt; der erste Lauf über 905 Dateien dauerte 0,63 s, die Datei wuchs um 4,8 MiB (Inhalte 1,9 MiB, als Blobs 1,1 MiB, der Volltextindex mit seiner Kopie des Texts und Seitenverschnitt den Rest).
- **Migration 7** ([`session_meta`](#session_meta), #182): legt nur die Tabelle und ihren Index an (`Space` 0, Sekundenbruchteile). Die Meta-Records der vorhandenen Transkripte holt derselbe Lauf `ingest --all --reread --rewrite-raw`; was die Harness schon gelöscht hat, ist weg.

## CLI

| Befehl | Zweck |
|---|---|
| `ingest` | siehe oben |
| `reindex --actors` | Actor jeder gespeicherten User-Nachricht mit den aktuellen Regeln neu bestimmen (`harness.Reclassifier`, `ingest.Reclassify`), ohne die Transkripte zu lesen; idempotent, `--dry-run` zählt nur |
| `status` | DB-Pfad, Größe, Seitengröße (mit Hinweis auf `maintenance` unter 16384), Anzahl Sessions/Events, Größe von `raw` (komprimiert, Anzahl Events mit und ohne `raw`, Kompressionsverhältnis aus den Frame-Headern einer Stichprobe von 2000 Zeilen; `store.RawStats`), Anzahl und Größe der Blobs (geliefert und gespeichert; `store.BlobStats`), Projekt-Gedächtnis (Dateien, Projekte, Löschungen, Fassungen, Größe; `store.MemoryStats`), letzter Ingest je Harness, Fehler aus dem Log der letzten 24 h (ältere nur als Anzahl, `--all-errors`; fehlende Transkripte zählen nie), letztes Backup |
| `sessions` | Liste; Filter `--since`, `--until`, `--repo`, `--harness`, `--name`, `--account` (Name aus `[[account]]`/`[accounts]`/Registry, Account-ID oder Präfix), `--account-group`, `--limit`, `--subagents` (sonst nur Haupt-Sessions), `--all-sessions` (sonst ohne Sessions ohne Events und Startzeit); Spalten Start, Dauer, ID-Präfix, Name, Repo, Branch, #human, #agent; JSON zusätzlich `continued_in`, `continued_from`, `account_id`, `organization_id`, `account` (Name), jeweils `null` ohne Wert |
| `show SESSION` | Verlauf einer Session (Anfragen/Antworten, `--all` inkl. Tools); Kopf mit `parent`, `continued from`/`continued in`, `account`/`organization` (Name aus `[accounts]`), soweit bekannt; Fenster über `--since`/`--until` (Semantik und Zeitformate wie `search`, lokale Zeit), `--limit`/`--offset` zum Blättern, `--from-event ID` ab einem Event (z. B. Treffer aus `search`); ohne Grenzen vollständig, ab 2000 Events mit Hinweis auf stderr; je Event seine Anhänge (Hash, Medientyp, Größe; JSON `attachments`, immer vorhanden) aus `store.SessionAttachments`, nur Metadaten |
| `memory [--project P] [--at ZEIT] [--deleted] [--history DATEI] [--grep WÖRTER [--raw] [--limit N]]` | das archivierte [Projekt-Gedächtnis](#memory): je Datei die Fassung jetzt oder zu `--at` (Projektname wie `stats --by project`, `--project` genau, sonst als Teil von Name, Pfad, Schlüssel), `--history` die Fassungen einer Datei (`ambiguous`, wenn sie in mehreren Projekten liegt), `--grep` die Volltextsuche über den aktuellen Inhalt (`store.SearchMemory`, dieselbe wie `search --type memory`) |
| `blob HASH [--out DATEI]` | einen Anhang ausgeben (`store.Blob`: voller SHA-256 oder eindeutiges Präfix, `not_found`/`ambiguous`): in `--out DATEI` oder auf stdout, Binärdaten aber nie auf ein Terminal (`usage`-Fehler mit Hinweis auf `--out`); `--json` nur Metadaten (`sha256`, `media_type`, `bytes`, `stored_bytes`, `events` über `store.BlobEvents`, `meta_records`, `memory` über `store.BlobMemory`, `out`) |
| `search QUERY` | FTS5-Suche mit Snippets; Filter wie `sessions`, `--actor`, `--session ID` (eindeutiges Präfix erlaubt, mehrdeutig = Fehler), `--raw` (FTS5-Syntax, sonst werden die Wörter quotiert). Mit `--by-session` eine Zeile je Session (Subagenten eingeschlossen) aus `store.SearchBySession`: `first_hit`, `last_hit`, `hits`, `snippet` des ersten Treffers; sortiert nach `first_hit` (Zeitleiste, älteste zuerst) oder mit `--order hits` nach Trefferzahl; dieselben Filter, `--limit` zählt Sessions. Das ist die Kernabfrage 1 des Skills, vorher eine SQL-Abfrage. Siehe [Suche über Objekttypen](#suche-typen) für `--type` und `--project` |
| `stats` | Kennzahlen für einen Zeitraum (`--month YYYY-MM` oder `--since/--until`): je Tag, je Wochentag×Stunde (lokale Zeit), je Repo: Sessions, human-, agent-Events. Mit `--period day\|week\|month`, `--by project\|agent\|directory\|account\|account-group` (`account`: das Login = `account_id` und `organization_id`, Schlüssel `account/organization`, Subagenten über die Eltern-Session, ohne Login `unknown`, Namen aus `[[account]]`/`[accounts]`/Registry über `internal/account`; `account-group`: die Gruppe des Logins, ohne Gruppe `ungrouped`), `--account-group G` (filtert die Tabellen wie die Zeitreihe über `store.OwnerSet`), `--top N` stattdessen eine Zeitreihe Periode × Schlüssel aus `store.ActivitySeries` (Text im Langformat, JSON) samt Summen über den Zeitraum, in denen jede Session einmal zählt (in den Perioden zählt sie je Periode mit Aktivität), Ersatz für `monthly_stats.py` im Vault; Projektnamen aus `internal/project`: zuerst die Definitionen `[[project]]` (erste passende gewinnt, mehrere Repositories werden ein Schlüssel, vor `--top`), sonst der abgeleitete Name. Mit `--workday` je Tag die erste und letzte Aktivität und die Spanne (`store.Workday`), Zeitraum `--range today\|this-week\|last-week\|this-month\|last-month` oder `--since/--until`/`--month`; gezählt werden eigene Nachrichten (`[work] count`, `--all-events` für alle; `--human-only` veraltet, erzwingt eigene Nachrichten auch bei `count = "all"`); ein Tag beginnt um `day_start` (Default 04:00 Ortszeit), Aktivität davor zählt zum Vortag (`01:30 (+1)`). Je Tag die Differenz der Spanne zum Tagessoll aus `[work]` (`store.WorkHours`: Soll an Arbeitstagen mit Aktivität, Wochenende und Feiertage aus `internal/holiday` ohne Soll, Spalte `HOLIDAY`), in der Summe Soll × Arbeitstage des Zeitraums (Mo–Fr ohne Feiertage, bis heute, mit oder ohne Aktivität) und Saldo; JSON in Sekunden. Dieselben Daten zeigt die TUI im Reiter `activity`, dort mit der Kernzeit als Band auf der Zeitachse, Balkensegmenten innerhalb/außerhalb/nach Mitternacht, Farben nach Bewertung gegen `daily_low`/`daily_high`, einer Kopfzeile je Woche/Monat (Arbeitszeit gegen `weekly_low`/`weekly_high` anteilig nach Arbeitstagen, Soll, Saldo, Feiertage) und Kennzahlen (`store.Summarize`: Median, Mittel, Min/Max von Beginn, Ende, Spanne). Mit `--worktime` je Tag und Kategorie die geschätzte Arbeitszeit, roh und gerundet (`store.HumanEvents` liefert die eigenen Nachrichten mit Session-Titel und Projekt, `internal/worktime` rechnet): die Lücke zwischen zwei aufeinanderfolgenden eigenen Nachrichten über alle Sessions zählt für das Projekt der späteren, voll bis `max_gap`, sonst `min_credit`; Projekte heißen wie in `--by project` (Definitionen `[[project]]` zuerst) und werden über die Glob-Regeln `[[worktime.category]]` Kategorien zugeordnet (erste passende Regel, die Regeln sehen den konfigurierten Namen; ohne Regel heißt die Kategorie wie das Projekt); die Summe je Kategorie und Tag (oder je Projekt, `scope`) wird auf `grid` gerundet (`rounding`). Zeitraum wie `--workday`, `--sessions` listet je Zelle Projekte und Sessions mit Titel. `--summary` ergänzt je Zelle die Issue-/PR-Referenzen (`#31`, `PR #32`, `owner/repo#123`, auch aus Issue-/Pull-URLs; `worktime.FindRefs`) aus den Session-Titeln und den eigenen Nachrichten (`store.HumanEvents` liefert den Text; nie aus Agent- oder Tool-Ausgaben), je Session, Projekt und Zelle dedupliziert und sortiert, und einen Buchungstext `<projekt>: <titel> (<refs>), …; <projekt>: …` (`worktime.Summary`), gekürzt auf `summary_max_chars`; JSON enthält `refs` und `text` immer. Meetings und Arbeit ohne Agent fehlen: eine Untergrenze. |
| `chart <calendar\|projects\|punchcard\|worktime\|workday\|all>` | Grafiken für Monatsberichte als SVG (eigener Writer) oder PNG (reines Go) aus `internal/figure`: Kalender der eigenen Nachrichten je Tag (`store.Stats.ByDay`, Monatsraster, Stufen aus `[chart] heatmap`), Anteil je Projekt (`store.ActivitySeries` je Monat, `--top`, Farben aus `[[project]]` bzw. Palette in Volumenreihenfolge, `other` grau), Punchcard Wochentag × Stunde (`store.Stats.ByWeekdayHour`, eigene Nachrichten über Agenten-Events), Arbeitszeit je ISO-Woche und Kategorie (`worktime.Compute` wie `stats --worktime`, gerundete Zeit, Soll je Woche = `[work] target` × Arbeitstage der Woche im Zeitraum bis heute, Farben aus `color` der Kategorie bzw. freie Palettenfarben in Regelreihenfolge). Zeitraum `--month`, `--since/--until`, `--range` wie `stats`; `calendar`/`projects`/`punchcard` ab Mitternacht, `worktime` ab `day_start`. `--format svg\|png`, `--scale`, `--width`/`--height` (beide: zentriert im Rahmen), `--out DIR` mit `<YYYY-MM>-<grafik>.<format>` bzw. `<von>_<bis>-<grafik>`, ohne `--out` eine Grafik nach stdout; `--no-title`, `--no-legend`, `--transparent`, `--top`, `--lang en\|de` (Beschriftungen, Datums- und Zahlenformat), `--title TEXT`; Defaults aus `[chart]`. Gezählt wie `stats` (`actor = human` ohne `peer`). `workday` zeichnet die Arbeitstage der TUI (`store.Workday`, Zeitachse ab `day_start`, Kernzeit als Band, Soll als Linie, Feiertage und Überlauf nach Mitternacht) wie `stats --workday`. Optik: transparenter Hintergrund, Textfarbe `#8b8b8b`, Titel 14 px, Beschriftung 11 px, Werte als `<title>`-Tooltip; Farben aus `[chart]` (`background`, `text`, `scale_orange`, `scale_blue`, `palette`), Projektfarben aus `[[project]]` gehen vor. |
| `tui [search\|stats\|activity\|config]` | Terminal-Oberfläche, lesend (`store.OpenReadOnly`): Suche mit Vorschau und Session-Detail (Kopf mit `continued from`/`continued in`), Statistik aus `store.ActivitySeries` und `store.Stats` (Textchart, Kitty Graphics mit Rückfall, Tabelle, Heatmap), Aktivität je Tag aus `store.Workday`. Die Ansicht Config (`internal/tui/configview`) ist die Ausnahme: Settings schreibt Schlüssel der Config-Datei (`config.SetValue`, siehe Konfiguration), Projects pflegt `[[project]]` (`config.AddProject`/`SetProject`/`RemoveProject`/`MoveProject`): Liste der Definitionen mit dem, was jede im Archiv trifft (`store.ProjectKeys`: Git-Root bzw. Arbeitsverzeichnis je Session der obersten Ebene mit Remote-URL, Sessionzahl und letzter Aktivität, durch `project.Resolver.Key` zugeordnet), darunter die Pfade ohne Definition; ein Formular je Definition mit Entwurf, der erst mit `y` geschrieben wird, Farbwahl aus `project.Palette` und einer Vorschau, die den Entwurf mit `project.Targets` und einem Resolver aus den übrigen Definitionen gegen die Pfade rechnet (erste passende gewinnt); `E` öffnet die Datei, `Changed` nach dem Editor. Actions führt `backup`, `maintenance`, `migrate`, `reindex --actors`, `ingest --all` und `doctor` im Prozess aus, über dieselben Funktionen wie die Befehle (`internal/ops`: `OpenWrite` mit dem Wartungs-Lock, `Deps`, `MaintainOptions`, `Migrate` um `store.Migrate` mit Lock und Raw-Trimmern, `PlanLines` für den Plan aus `store.PlanMigration`, den die View bei anstehender Migration mit dem Status lädt und vor der Bestätigung zeigt; solange sie ansteht, ist außer `backup`, das mit `store.AllowOutdated` öffnet, keine schreibende Aktion anwählbar), schreibende nur nach Bestätigung, in einer Goroutine mit Fortschrittszeilen als Nachrichten und `context`-Abbruch; währenddessen meldet die View `Busy`, die App setzt das Neuladen aus und fragt danach `store.Poll` sofort (ausgetauschte Datei → `Reopen`). Setup prüft Config, Hooks in `settings.json` (nur lesen), Binary im PATH, Backup-Verzeichnis, Transkripte, Archiv und bietet nur das Schreiben der eigenen Vorlage und des Backup-Verzeichnisses an; den Hook-Block kopiert `tea.SetClipboard` (OSC 52). Eine geänderte Konfiguration erreicht die App als `Changed`; sie übernimmt `reload` und `mouse` sofort und gibt geänderte Projektdefinitionen (`config.ProjectResolver`, verglichen mit `Resolver.Equal`) an Statistik und Aktivität weiter (`SetProjects`: Resolver tauschen, `chart.Colors.Reset`, `Reload`), alles andere gilt beim nächsten Start. `--query`, `--graphics auto\|text\|kitty`, `--no-mouse`, `--reload <dauer>`; Defaults aus `[tui]`, Tastenbelegung aus `[keys]`. Neuladen: alle `reload` (Default 5 s, `0` = aus, mindestens 1 s) fragt die App `store.Poll` (ein `PRAGMA data_version` auf einer dafür festgehaltenen Verbindung plus `stat` der Datei; keine Lesetransaktion zwischen den Prüfungen, keine weitere Abfrage ohne Änderung) und lädt bei einer Änderung nur die sichtbare Ansicht neu (`View.Reload`: gleiche Abfrage, gleiches Fenster, gleiche Session; Markierung, Scrollposition, Fokus und Eingabe bleiben, eine Session am Ende läuft mit), die anderen gelten als veraltet und laden beim nächsten Anzeigen; eine ausgetauschte Datei (`maintenance`) meldet `Poll` als `Replaced`, `store.Reopen` öffnet sie neu und nimmt sofort die neue Basis. Die Kopfzeile zeigt `updated HH:MM:SS`, `R` (`global_reload`) lädt sofort. Bedienung in [TUI](../reference/30-tui.md), Entwurf und Messwerte in [Spike: TUI](spike-tui.md). |
| `sql QUERY` | Read-only-SQL (DB mit `mode=ro` und `PRAGMA query_only`), Ausgabe Tabelle/JSON/JSONL/CSV; `raw_text(raw)` entpackt die Rohzeile (mit den Blob-Verweisen) |
| `backup` | `VACUUM INTO` + zstd + Aufbewahrung; `--if-older DURATION` |
| `restore BACKUP_FILE` | Backup (`.db.zst`, ältere `.db.gz` oder `.db`) in eine DB-Datei entpacken; `--to PATH`, `--force` |
| `maintenance` | Datei mit neuer Seitengröße (`--page-size`, Default 16384) auf einer Kopie neu aufbauen, prüfen und atomar austauschen; Backup vorher, Lock gegen Hooks, `--dry-run` misst nur, `--wait`, `--json`; siehe „Wartung und Dateitausch“ oben |
| `migrate` | Schema der DB auf den Stand des Programms bringen, der einzige Weg dahin: Plan (Versionen, ausstehende Migrationen, Kopie, Platz), Bestätigung oder `--yes`, `--dry-run` zeigt nur, `--wait`, `--json`; Platzprüfung, exklusives Lock wie `maintenance`, Kopie `<db>.pre-v<N>.bak`, Fortschritt; siehe „Schema-Versionierung“ oben |
| `hooks print --harness claude` | Hook-Konfiguration als JSON |
| `doctor [--harness claude] [--json]` | Format-Drift prüfen, nur lesend, ohne DB: unbekannte Record-Typen (weder eingelesen noch bekannt übersprungen), unbekannte Content-Block-Typen, fehlende erwartete Felder (`timestamp`, `sessionId`, `uuid`, `cwd` je Typ), kaputte Zeilen, gesehene Harness-Versionen (neueste zuerst). Exit 0 = sauber, 2 = Befunde. Die bekannten Listen exportiert der Adapter; Parser und Prüfung teilen sie. |
| `llm --skill` | gibt den eingebetteten `SKILL.md` aus (Schema, Befehle, Beispiel-SQL), damit Agenten die Daten auswerten können |
| `config show` / `config init` | wirksame Konfiguration / Vorlage schreiben |
| `version` | Version ausgeben; `--version`/`-v` auf dem Hauptbefehl gibt dieselbe Zeile aus |

Globale Flags: `--config`, `--db`, `--tz` (Default `Europe/Berlin` für Auswertungen), `--backup-dir`. `backup.min_interval` ist derzeit ungenutzt; `--if-older` braucht eine ausdrückliche Dauer.


### Suche über Objekttypen { #suche-typen }

`search --type T[,T…]` (#196, Epic #195) sucht über die Objekttypen des Archivs. Die Typnamen kennen keine Harness: `event` (Nachricht, Tool-Aufruf, Tool-Ergebnis; die Art ist das Feld `kind`), `session` (Name, KI-Titel, Agentenname), `memory` (aktueller Inhalt der Gedächtnis-Dateien); `attachment`, `meta` und `file` sind reserviert, bis sie einen Textindex haben. Was ein Harness liefert, ordnet sein Adapter einem dieser Typen zu. Default ist `event`, die Ausgabe ohne `--type` bleibt die frühere, nur mit den Feldern `type` und `project` mehr.

**Index je Typ, keine Migration.** `event` sucht in `events_fts`, `memory` in `memory_fts`, `session` mit `LIKE` je Wort über `name || ai_title || agent_name` (wenige tausend Zeilen, unter 1 ms). Ein gemeinsamer Index mit Typspalte wurde auf einer Kopie eines echten Archivs gemessen (248 552 Events, 911 Gedächtnis-Dateien, contentless FTS5): Top 20 über beide Typen gleich schnell wie getrennt (4–40 ms), mit Typfilter langsamer (nur Gedächtnis 3–30 ms statt 0,1–0,5 ms), Aufbau 19 s und + 72 MB als Migration, und contentless liefert kein `snippet()`. Sein einziger Vorteil, ein vergleichbarer bm25-Rang über Typen, entfällt, weil die Treffer nach Typ gruppiert kommen.

**Store.** `store.SearchTyped(ctx, TypedQuery) ([]TypeHits, error)`: je Typ der Liste eine Gruppe in dieser Reihenfolge mit `Hits` und `Total` (alle Treffer ohne Limit; nur gezählt, wenn das Limit greift). `Hit` hat `Type`, `TS`, `Snippet`, `Rank`, `Project` (`ProjectRef`: roher Projektschlüssel wie die Dimension `project`, Git-Root, sonst Arbeitsverzeichnis, ein Subagent mit dem seiner Eltern-Session; bei `memory` das Verzeichnis des Gedächtnis-Projekts) und genau einen der Zeiger `Event` (`SearchHit`), `Session` (`SessionInfo`), `Memory` (`MemoryHit`). Eine feste Tabelle `typeDefs` ordnet jedem Typ seine Suchfunktion und die Filter zu, die er anwendet; `HitTypes`, `ParseHitTypes` und `Supports` geben sie für CLI, TUI (#197) und Web-UI heraus. Ein Filter, den ein gewählter Typ nicht anwendet, ist ein `*FilterError`, in der CLI ein `usage`-Fehler. `ProjectScope` (rohe Schlüssel, Gedächtnis-Projekt-IDs) schränkt jeden Typ auf Projekte ein; leere Listen treffen nichts. `Search` und `SearchBySession` bleiben, mit `SearchFilter.ProjectKeys`. Ein neuer Typ ist ein Eintrag in `typeDefs`, ein Zeiger in `Hit` und seine JSON-Felder.

**Feinere Typen (#344, v1.10.0).** `input`, `answer`, `tool_call`, `tool_result`, `image`, `document` sind Verfeinerungen von `event` auf demselben Index (`events_fts`), keine neuen Daten und keine Migration: `input` ist `actor = human` und `kind = message`, `answer` `actor = agent` und `kind = message`, `tool_call` `kind = tool_use` (mit `--tool` auch `tool_name`), `tool_result` `kind = tool_result`; `image` und `document` sind die Events mit einem Anhang der Art, über dieselbe Zuordnung wie `--has-attachment` (`AttachmentFilter`), ohne Suchwort die neuesten. Ein Treffer trägt den Typ der Gruppe (`Hit.Type`), `Hit.Event` ist gesetzt. `event` bleibt der Default und liefert wie vorher. Die Typen mit festem Actor lehnen `--actor` ab (`FilterError`); die Summe `input + answer + tool_call + tool_result` plus die Nachrichten von Peers und Automatisierung ist `event`, ein Test prüft das gegen die `--json`-Ausgabe des Demo-Archivs. `file` ist die Suche im Inhalt der Sicherungskopien (Datei-Historie, `meta_blobs` der Records `file-history-*` mit Medientyp `text/plain`): Es gibt keinen Index dafür, die Kopien der Sessions, auf die die Filter passen, werden gelesen und Wort für Wort verglichen (Groß-/Kleinschreibung egal, kein FTS5); den Pfad der Datei liest der Store für die Treffer innerhalb des Limits aus der Zeile des Records (`trackingPath` oder der Schlüssel der Kopie im Snapshot). Ein FTS-Index über die Kopien wäre eine Migration; er lohnt, wenn die Suche auf einem großen Archiv zu langsam wird. Die TUI zeigt die Typen in einer eigenen Typ-Zeile mit Tasten und klickbaren Umschaltern.

**CLI.** Die CLI benennt die Projekte (`projectCatalog`: `project.Resolver.Key` und `Names` über die Schlüssel aus `store.ProjectKeys` und den Gedächtnis-Projekten) und löst `--project` auf (genau Name, Schlüssel, Pfad, Remote oder Harness-Schlüssel, sonst als Teil). `--limit` gilt je Typ; die Textausgabe meldet auf stderr `T: N of M hits`, wenn es abschneidet. JSON: ein flaches Objekt je Treffer mit den Kernfeldern `type`, `session_id`, `session_name`, `repo`, `project`, `ts`, `snippet`, `rank` und den Feldern des Typs; die Zeilen von `--by-session` sind Aggregate und bleiben ohne `type`. Feldlisten in der [Befehlsreferenz](../reference/10-befehle.md#search-types).

### Ausgabevertrag der Lesebefehle

Gilt für `status`, `sessions`, `show`, `blob`, `search`, `stats`, `sql`, `doctor` und `config show`; umgesetzt in `internal/cli/output.go` (`outputFlags`, `output`, `NullString`, `ErrorJSON`), das jeder Lesebefehl über `env.readRun` benutzt.

- **Formate.** Jeder Lesebefehl hat `--format table|json|jsonl` (`sql` zusätzlich `csv`), `--json` ist die Kurzform für `--format json` und gewinnt. `table` ist der Standard und meint die lesbare Form (Tabelle oder Text). `json` ist ein eingerücktes Dokument, `jsonl` ein kompaktes Objekt je Zeile, ungepuffert geschrieben; ein Einzelobjekt (`status`, `stats`) ist dann eine Zeile, `show` schreibt nur die Events (den Session-Kopf liefert `sessions`). Ein leeres Ergebnis ist bei `json` `[]`, bei `jsonl` keine Zeile.
- **Fehler.** Bei `json` oder `jsonl` geht ein Fehler als ein Objekt auf stdout: `{"error":{"kind":"<art>","message":"<meldung>"}}`. Der Exit-Code bleibt 1, die Meldung steht zusätzlich auf stderr. `kind` ist eine stabile Menge: `usage` (Flags, Argumente, ihre Kombinationen), `config`, `db` (Archiv nicht zu öffnen), `sql` (SQLite lehnt die Abfrage ab, auch `search --raw`), `not_found`, `ambiguous` (Session-Referenz), `conflict` (`backup`: Pool-Kopie eines anderen Archivs), `internal` (alles andere). Das gilt auch für Fehler vor dem Befehl selbst (unbekanntes Flag), erkannt an `--json` bzw. `--format json|jsonl` in den Argumenten.
- **Schlüssel.** Jeder dokumentierte Schlüssel ist immer vorhanden. Ein String ohne Wert ist `null` (Typ `NullString`), Zahlen sind nie `null` (0), Listen und Maps nie `null` (`[]`, `{}`). Die Ausgabetypen haben kein `omitempty`; Typen in `store` und `harness` dürfen eigene Tags behalten, `doctor --json` gibt `harness.FormatReport` unverändert aus.
- **Kürzung.** `--format table` kürzt Zellen nur, wenn stdout ein Terminal ist: die Spalten werden auf die Terminalbreite eingepasst (die breitesten geben zuerst ab, keine unter 4 Zeichen), eine gekürzte Zelle endet mit `…`, und unter der Ausgabe steht auf stderr `N cells truncated, --no-truncate for full values`. In eine Pipe oder Datei wird nie gekürzt, `--no-truncate` erzwingt volle Zellen auch im Terminal. Zellen mit Zeilenumbrüchen oder Tabs werden in jedem Fall auf eine Zeile gezogen (Leerraum zu einem Leerzeichen), damit eine Zeile eine Tabellenzeile bleibt; `csv` und JSON behalten den Text unverändert. Betroffen sind die Tabellen von `sessions`, `sql`, `status`, `config show` sowie Name und Textausschnitt von `search`; die Zahlentabellen von `stats` werden nicht gekürzt.
