---
title: Konfiguration
icon: lucide/settings
---
# Konfiguration

Alles steht in einer TOML-Datei. Du brauchst sie nicht: Fehlt sie, gelten die Defaults.

## Wo liegt die Datei

| Reihenfolge | Ort |
|---|---|
| 1 | `--config PFAD` |
| 2 | Umgebungsvariable `TOTAL_RECALL_CONFIG` |
| 3 | `$XDG_CONFIG_HOME/total-recall/config.toml` |
| 4 | `~/.config/total-recall/config.toml` |

Die Datei wird über die dotfiles verwaltet.

## Rangfolge der Werte

Für jeden Wert gilt:

**Flag > Umgebungsvariable > Config-Datei > Default**

Beispiel: `--db /tmp/test.db` schlägt `TOTAL_RECALL_DB`, und das schlägt `db = …` in der Datei.

`total-recall config show` zeigt die wirksame Konfiguration. Zu jedem Wert steht, woher er kommt.

`total-recall config init` schreibt eine kommentierte Vorlage. Eine bestehende Datei wird nie überschrieben.

Die Seite **Settings** der [TUI](30-tui.md#settings) zeigt dieselbe Tabelle und ändert einzelne Schlüssel in der Datei: Kommentare und alle anderen Zeilen bleiben erhalten, ein auskommentierter Schlüssel der Vorlage wird an seiner Stelle aktiviert, vorher entsteht `config.toml.bak`, geschrieben wird atomar (eine hart verlinkte Datei wird an Ort und Stelle überschrieben, damit alle Namen denselben Stand sehen) und nur, was die Prüfung besteht. Die Tabellen `[accounts]` und `[[worktime.category]]` ändert man weiter im Editor (`E` in der TUI); die Liste `[[project]]` pflegt die Seite [**Projects**](30-tui.md#projects) mit Formular, Farbwahl und einer Vorschau, was ein Muster im Archiv trifft. Rezepte: [Einstellungen in der TUI ändern](../how-to/65-einstellungen-tui.md), [Projekte definieren](../how-to/67-projekte-definieren.md).

## Regeln

- `~` und Umgebungsvariablen (`$HOME`, `${VAR}`) werden in Pfaden aufgelöst.
- Unbekannte Schlüssel sind ein Fehler. So fallen Tippfehler sofort auf.

## Prüfung { #pruefung }

Beim Laden prüft jeder Befehl die Kerneinstellungen streng: Pfade, `timezone`, `day_start`, `[backup]`, `[ingest]`, `[redact]`, unbekannte Schlüssel und falsche Typen. Ein Fehler dort bricht jeden Befehl ab.

Die Abschnitte `[work]`, `[worktime]`, `[tui]`, `[chart]` (samt den Farben der Kategorien), `[keys]` und die Liste `[[project]]` werden erst geprüft, wenn ein Befehl sie braucht: `stats --by project`, `stats --workday`, `stats --worktime`, `chart` und `tui` brechen mit der Fehlermeldung ab, `config show` listet die Probleme unter der Tabelle und endet mit Exit-Code 1, `doctor` meldet sie als Befund (Exit-Code 2). Hooks, `ingest`, `search` und alle anderen Befehle laufen trotzdem. Ein Tippfehler in der Tastenbelegung oder der Arbeitszeit stoppt also nie die Archivierung.

## Vollständige Vorlage

```toml
# ~/.config/total-recall/config.toml

db = "~/Library/Application Support/total-recall/archive.db"
timezone = "Europe/Berlin"      # für Auswertungen (stats, Tagesgrenzen)
day_start = "04:00"              # Tagesgrenze für die Aktivität je Tag
# host = "host-a"                # Name dieses Hosts im Pool; Default: Hostname
log = ""                         # leer = neben der DB

[backup]
dir = "~/Documents/total-recall"
keep_daily = 7
keep_monthly = 0                 # 0 = alle Monatskopien behalten
min_interval = "24h"             # für `backup --if-older`
# pool_dir = "/srv/pool/total-recall"  # Pool-Verzeichnis: jedes Backup auch nach <pool_dir>/<host>/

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
bundesland = "Baden-Württemberg" # gesetzliche Feiertage; unbekannt/leer = bundesweit
count = "human"                  # was zählt: "human" (eigene Nachrichten) oder "all"
block_gap = "30m"                # Lücke, die einen Block beendet (stats --workday --blocks)

[worktime]
max_gap = "20m"                  # Lücke zwischen eigenen Nachrichten, die voll zählt
min_credit = "3m"                # was eine längere Lücke zählt
grid = "15m"                     # Rundungsraster, 0 = keine Rundung
rounding = "up"                  # up | down | nearest
scope = "category"               # category | project: was gerundet wird
summary_max_chars = 200          # Länge der Zusammenfassung je Zelle in --worktime --summary
# [[worktime.category]]          # Regeln in Reihenfolge, die erste passende gewinnt
# name = "kunde-a"
# match = ["https://github.com/kunde-a/*", "~/src/kunde-a-*"]
# color = "blue"                 # optional, Farbe in `chart worktime`: Palettenname oder "#rrggbb"

[ingest]
tool_result_max_bytes = 4096
raw_max_bytes = 0
store_raw = true
store_blobs = true
store_memory = true
store_file_history = true

[harness.claude]
enabled = true
projects_dir = "~/.claude/projects"   # Default: $CLAUDE_CONFIG_DIR/projects bzw. ~/.claude/projects
projects_dirs = []                    # weitere projects-Ordner, etwa eines Kontos mit eigenem CLAUDE_CONFIG_DIR
projects_from_registry = false        # dazu <dir>/projects jedes Logins aus account_registry
skip_record_types = []                # zusätzlich zu den Standard-Ausschlüssen; "attachment/<subtyp>" für einen Attachment-Subtyp

[harness.claude.actors]
# zusätzliche Präfixe für die Actor-Klassifikation
peer_prefixes = []
peer_paste_headers = []          # erste Zeile eines allein eingefügten Blocks, z. B. ["# Task:", "Auftrag:"]
automation_prefixes = ["Hourly ", "Weekend watch"]
prompt_commands = ["herdr agent prompt", "tmux send-keys", "hc send"]
spawn_commands = ["herdr agent start", "hc run"]
prompt_window = "120s"

[git]
resolve = true

# [[project]]                    # Projekte in Reihenfolge, die erste passende Definition gewinnt
# name = "kompass"               # Pflicht, eindeutig
# description = "Wanderkarten"   # optional
# color = "blue"                 # optional: blue, orange, green, red, purple, teal oder "#rrggbb"
# match = ["https://github.com/mara/kompass*", "~/src/kompass-*"]   # Glob oder Liste auf Git-Root (auch mit ~), Remote-URL, abgeleiteten Namen

# temp_dirs = ["/tmp", "/private/tmp", "/var/folders", "/private/var/folders"]   # temporäre Verzeichnisse: keine Projekte, [] = aus; unter macOS dazu die scratch-workspaces von Claude Desktop

# account_registry = "~/.logins/registry.json"   # optional: Namen und Gruppen aus einer JSON-Registry der Logins (nur lesen)

# [accounts]                     # Namen für Account- oder Organisations-IDs, oder "<account_id>/<organization_id>" für ein Login
# "aaaaaaaa-0000-4000-8000-000000000001" = "work"

# [[account]]                    # Name und Gruppe eines Logins (sessions, show, stats --by account/account-group, --account-group)
# id = "aaaaaaaa-0000-4000-8000-000000000001"             # Account-ID (alle Organisationen), mit organization nur dieses Paar
# organization = "cccccccc-0000-4000-8000-00000000000c"   # Organisations-ID (alle Accounts), allein oder mit id
# name = "kompass-team"
# group = "firma"
# tenant = "acme"                # Standard-Mandant der Sessions dieses Logins; eine [[tenant]]-Regel geht vor

# [[tenant]]                     # Mandanten: Regeln wie [[project]]; passen Regeln verschiedener Mandanten, kommt die Session auf die Prüfliste
# name = "acme"
# match = ["~/src/acme/*", "https://github.com/acme/*"]

[tui]
view = "search"                  # Ansicht beim Start: search, stats, activity, config, memory
graphics = "auto"                # Chart: auto, text, kitty (--graphics)
images = "auto"                  # Bilder im Anhang-Viewer: auto, text, kitty
mouse = true                     # false = --no-mouse
stats_period = "day"             # Statistik beim Start: day, week, month
stats_dimension = "project"      # project, agent, directory
activity_window = "week"         # Aktivität beim Start: day, week, month
activity_projects = false        # Balken der Aktivität beim Start in Projektfarben (p)
activity_newest = "bottom"       # neuester Tag der Aktivität unten oder oben (o)
reload = "5s"                    # Archiv auf Änderungen prüfen und neu laden; "0" = aus (--reload)

[chart]
format = "svg"                   # svg | png (--format)
scale = 1.0                      # Größenfaktor (--scale); --width/--height setzen die Größe
title = true                     # Überschrift (--no-title)
legend = true                    # Legende (--no-legend)
background = "transparent"       # transparent | "#rrggbb" (--background)
transparent = false              # Kurzform für background = "transparent" (--transparent)
text = "#8b8b8b"                 # Textfarbe: ein mittleres Grau, lesbar auf hell und dunkel
top = 12                         # Projekte in `chart projects`, Rest als other; 0 = alle (--top)
heatmap = []                     # eigene Stufen des Kalenders; leer = scale_orange
scale_orange = ["#f6c9a8", "#ee9a5f", "#d9733a", "#a84f1c"]   # Folge hell nach dunkel
scale_blue = ["#b3cde3", "#6a9fcf", "#3b73b0", "#1f4e85"]
palette = ["#4e79a7", "#f28e2b", "#59a14f", "#e15759", "#b07aa1", "#76b7b2", "#edc948", "#9c755f", "#bab0ac"]
lang = "en"                      # Sprache der Beschriftungen: en | de (--lang)

[central]                        # Live-Abgleich eines Pools (experimentell)
# url = "https://central.example:8787"   # Empfänger, oder ein absolutes Verzeichnis (Datei-Transport)
# token_file = "~/.config/total-recall/central.token"   # Token dieses Hosts, Modus 0600
# ca = ""                        # PEM der CA des Empfängers; leer = System-CAs
push = "off"                     # off | manual | hook

[serve]                          # lesende Web-API (total-recall serve)
# socket = ""                    # Unix-Socket, Modus 0600; leer = serve.sock neben der Datenbank
# listen = "127.0.0.1:8788"      # zusätzlich über TCP, nur Loopback, mit Token
# token_file = "~/.config/total-recall/serve.token"   # Token für listen, Modus 0600 (serve token)

[keys]
# Tastenbelegung der TUI, Aktion = Taste oder Liste; siehe TUI, „Tastenbelegung anpassen“
# global_quit = ["q", "ctrl+q"]
# stats_earlier = "<"
```

## Die Schlüssel im Einzelnen

### Oberste Ebene

`db`
:   Pfad zur SQLite-Datenbank. Default auf macOS: `~/Library/Application Support/total-recall/archive.db`. Auf Linux: `$XDG_DATA_HOME/total-recall/archive.db`. Override: `--db`, `TOTAL_RECALL_DB`. Die Datei gehört **nicht** in iCloud, siehe [Datenschutz](../explanation/datenschutz.md).

`timezone`
:   Zeitzone für Auswertungen. Bestimmt, wo ein Tag anfängt und aufhört, etwa in `stats` und in der View `daily_activity`. In der Datenbank selbst stehen alle Zeiten in UTC. Default: `Europe/Berlin`. Override: `--tz`.

`day_start` { #day_start }
:   Uhrzeit (`HH:MM`, Ortszeit), zu der ein Tag für die erste und letzte Aktivität je Tag beginnt ([`stats --workday`](10-befehle.md#stats-workday), TUI-Ansicht „activity“). Aktivität davor zählt zum Vortag und wird als `01:30 (+1)` angezeigt. `00:00` ist die Kalendermitternacht. Default: `04:00`. Wirkt nicht auf `stats` ohne `--workday` und nicht auf `daily_activity`.

`host` { #host }
:   Name dieses Rechners in einem Pool aus mehreren Hosts, deren Archive das [Analyse-Tool](15-analyse.md) gemeinsam auswertet. Erlaubt sind 1 bis 63 Buchstaben, Ziffern, `.`, `_` und `-`, am Anfang ein Buchstabe oder eine Ziffer; der Name taugt so auch als Datei- oder Ordnername im Pool-Verzeichnis. Default: der Hostname bis zum ersten Punkt, kleingeschrieben (`MacBook-Pro.fritz.box` wird `macbook-pro`). Lässt sich daraus kein gültiger Name bilden, bleibt der Default leer, und `status` bittet darum, `host` zu setzen.

    Das Archiv speichert den Namen (Tabelle `archive_meta`, siehe [Schema](40-schema.md#archive_meta)) beim nächsten Schreiben: bei `migrate`, bei jedem `ingest` und damit bei jedem Hook-Lauf, bei `reindex` und bei den Aktionen der TUI. Jedes Backup ist eine Kopie des Archivs und trägt den Namen damit in sich. Ändert sich `host`, zeigt [`status`](10-befehle.md#status) bis zum nächsten Schreiben beide Namen.

`log`
:   Logdatei für Fehler aus Hook-Läufen und Hintergrundprozessen (`--detach`) sowie Hinweise wie die `WARN`-Zeile, wenn eine Schema-Migration aussteht und die Hooks deshalb nichts schreiben. Leer heißt: `total-recall.log` neben der Datenbank. Wird die Datei größer als 5 MiB, wird sie in `<log>.1` umbenannt (eine ältere Generation bleibt, eine noch ältere wird ersetzt).

### `[backup]`

`dir`
:   Zielordner für Backups (`archive-YYYY-MM-DD.db.zst`, weitere Kopien eines Tages mit Uhrzeit: `archive-YYYY-MM-DD-HHMM.db.zst`). Default: `~/Documents/total-recall`, also iCloud. **Liegt `~/Documents` in iCloud Drive, wird jedes Backup mitsynchronisiert** (bei einem großen Archiv mehrere hundert MiB pro Tag), das kostet iCloud-Speicher und Bandbreite; ein Verzeichnis außerhalb, etwa `~/Library/Application Support/total-recall/backups`, vermeidet das. [`doctor`](10-befehle.md#doctor) weist darauf hin, wenn das Backup-Verzeichnis in einer iCloud-Domain liegt. Der Default ändert sich nicht. Override: `--backup-dir`, `TOTAL_RECALL_BACKUP_DIR`.

`keep_daily`
:   Von so vielen Tagen, den neuesten mit einer Kopie, bleiben alle Kopien erhalten. Default: 7. Gezählt werden Tage, nicht Dateien: Mehrere Backups an einem Tag verdrängen keine älteren Tage. Kopien älterer Versionen (`.db.gz`, `.db`) zählen mit.

`keep_monthly`
:   So viele Monatskopien bleiben erhalten. Eine Monatskopie ist die letzte Kopie eines Monats. `0` heißt: alle behalten.

`min_interval`
:   Reserviert. Derzeit ungenutzt: `backup --if-older` braucht eine ausdrückliche Dauer, etwa `--if-older 24h` wie im Hook.

`pool_dir` { #pool_dir }
:   Pool-Verzeichnis, in dem die Rechner eines Pools ihre Backups für das [Analyse-Tool](15-analyse.md) ablegen, etwa eine Netzfreigabe oder ein synchronisierter Ordner. Ist es gesetzt, legt jedes [`backup`](10-befehle.md#backup) die neueste Kopie zusätzlich unter `<pool_dir>/<host>/` ab ([`host`](#host)) und entfernt dort die ältere Kopie dieses Hosts. Das gilt auch für ein übersprungenes Backup (`--if-older`), wenn die Kopie im Pool fehlt. Leer (Default): aus. `~` und Umgebungsvariablen werden aufgelöst. Rezept: [Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md).

### `[redact]`

`enabled`
:   Geheimnisse vor dem Speichern maskieren. Default: `true`. Abschalten ist nur für Tests sinnvoll.

`extra_patterns`
:   Zusätzliche reguläre Ausdrücke (Go-Syntax). Treffer werden maskiert.

`allow`
:   Reguläre Ausdrücke für Text, der nie maskiert werden darf. Hilft bei Fehlalarmen.

### `[ingest]`

`tool_result_max_bytes`
:   Tool-Ergebnisse (etwa die Ausgabe eines Shell-Befehls) werden im Feld `text` auf diese Länge gekürzt. Default: 4096 Bytes.

`raw_max_bytes`
:   Obergrenze für die Original-JSON-Zeile ([`raw`](40-schema.md#raw), gemessen vor der Kompression, ohne die Daten von Bildern und Dokumenten). Ist sie größer, bleibt `raw` leer (NULL) und `raw_truncated` wird 1; der lesbare Text (`text`) wird trotzdem gespeichert. Gilt auch für [Meta-Records](40-schema.md#session_meta): eine größere Zeile wird nicht gespeichert (eine Zeile im Log). Default: `0`, keine Grenze: Das Archiv soll die Zeile vollständig halten, denn die Transkripte verschwinden nach einigen Wochen. Bis v1.2 war der Default 16384; Archive aus der Zeit holen die fehlenden Zeilen mit [`ingest --all --reread --rewrite-raw`](10-befehle.md#ingest) nach.

`store_raw`
:   Die Original-JSON-Zeile jedes Events (maskiert, komprimiert) in der Spalte `raw` speichern. Kostet Platz, erlaubt aber spätere Neuauswertung (`reindex --actors`) und macht das Archiv vom Transkript unabhängig. Mit `false` werden auch keine [Meta-Records](40-schema.md#session_meta) gespeichert, denn die bestehen nur aus ihrer Zeile. Default: `true`.

`store_blobs`
:   Bilder und Dokumente aus den Zeilen (eingefügte Screenshots, von Werkzeugen gelesene Bilder) als [Blobs](40-schema.md#blobs) speichern, einmal je Inhalt. Mit `false` werden die Daten verworfen; in `raw` bleibt der Verweis mit dem Hash, im Text der Platzhalter. Bilder werden nicht maskiert, siehe [Datenschutz](../explanation/datenschutz.md). Die JSON-Blobs der [Meta-Records](40-schema.md#session_meta) (System-Prompts, Tool-Definitionen) sind davon **nicht** betroffen: Sie sind maskierter Text und bleiben auch mit `false` erhalten, sonst wäre der Inhalt weg; wer sie nicht will, schließt die Typen mit `skip_record_types` aus. Default: `true`.

`store_memory`
:   Das [Projekt-Gedächtnis](10-befehle.md#memory) der Harness archivieren (bei Claude Code die Dateien `memory/*.md` jedes Projekts), versioniert und maskiert, bei `ingest --all` und in jedem Hook. Gelesen werden nur Dateien, deren Größe oder Änderungszeit sich geändert hat. Das Gedächtnis enthält oft persönliche Notizen, siehe [Datenschutz](../explanation/datenschutz.md#gedaechtnis). Mit `false` liest total-recall die Dateien nicht; was schon im Archiv liegt, bleibt. Default: `true`.

    Das Gedächtnis gehört zu seinem projects-Ordner: Dasselbe Projekt in zwei Ordnern (zwei Konten mit eigenem `CLAUDE_CONFIG_DIR`, siehe `projects_dirs`) sind zwei Gedächtnisse mit eigenen Dateien und Fassungen, `memory` und der Reiter `5 memory` nennen dann das Konto in Klammern (seit Schema v15, [#530](https://github.com/seletz/total-recall/issues/530)). Fehlt eine Datei in einem gelesenen Ordner, gilt sie als gelöscht, aber nur dort. Ein Lauf, der nur einen Ordner liest (ein Hook unter einem anderen Konto, eine andere Konfiguration), lässt das Gedächtnis der übrigen deshalb in Ruhe; ein symbolischer Link auf denselben Ordner zählt als derselbe Ordner (seit Schema v14, [#495](https://github.com/seletz/total-recall/issues/495)).

`store_file_history`
:   Die Sicherungskopien bearbeiteter Dateien, die die Harness neben ihren Transkripten ablegt (Claude Code: `file-history` neben `projects_dir`, also `$CLAUDE_CONFIG_DIR/file-history`; Crush: die Fassungen in der Tabelle `files` seiner Datenbank), als [Blobs](40-schema.md#session_meta) speichern, einmal je Inhalt. Claude Code löscht sie zusammen mit den Transkripten; das Einlesen gehört deshalb zum normalen Ingest. Textdateien werden **maskiert** wie `text` und `raw`, Binärdateien nicht: Sie folgen `store_blobs` wie Bilder. Kopien über 16 MiB bleiben draußen (eine Zeile im Log). Mit `false` bleibt nur der Index in den Meta-Records (Pfad, Version, Zeit), ohne Inhalt; ebenso mit `store_raw = false`. Default: `true`.

### `[harness.claude]`

`enabled`
:   Claude Code einlesen. Default: `true`.

`projects_dir`
:   Wo die Transkripte liegen. Default: `$CLAUDE_CONFIG_DIR/projects`, sonst `~/.claude/projects`. Ohne diesen Schlüssel liest ein Hook unter einem Konto mit eigenem `CLAUDE_CONFIG_DIR` nur dessen Verzeichnis; für mehrere Konten besser alle Ordner nennen (`projects_dirs`), siehe [Mehrere Konten mit eigenen Ordnern](../how-to/21-mehrere-konten.md).

`projects_dirs` { #projects_dirs }
:   Weitere projects-Ordner, die neben `projects_dir` gelesen werden, etwa `["~/.claude-accounts/arbeit/projects"]` für ein Konto mit eigenem Konfigurationsordner (`CLAUDE_CONFIG_DIR`). `ingest --all`, jeder Hook, die Prüfung `transcripts` von [`doctor --setup`](10-befehle.md#doctor) und `doctor --harness claude` gehen über alle; die Sicherungskopien bearbeiteter Dateien (`store_file_history`) kommen aus dem Ordner `file-history` neben dem jeweiligen projects-Ordner. Ein Ordner, der derselbe ist wie einer davor (ein symbolischer Link darauf), wird einmal gelesen; ein fehlender ist kein Fehler. Dasselbe Projekt kann in zwei Ordnern ein [Gedächtnis](10-befehle.md#memory) haben; es bleiben zwei Gedächtnisse (siehe `store_memory`). Default: `[]`. Seit v1.17.0 ([#530](https://github.com/seletz/total-recall/issues/530)).

`projects_from_registry` { #projects_from_registry }
:   Mit `true` kommt zu `projects_dir` und `projects_dirs` der Ordner `<dir>/projects` jedes Logins aus der [Registry](#account-registry) (`account_registry`), nach Name; ein Login ohne lesbare `.claude.json` zählt hier mit. So muss ein neues Konto nur in der Registry stehen. Ist die Registry nicht lesbar, liest total-recall die übrigen Ordner und meldet das Problem in `doctor`. Default: `false`.

`skip_record_types`
:   Weitere Record-Typen, die übersprungen werden. Die Standard-Ausschlüsse gelten immer: `api-request`, `api-request-blob`, `last-prompt` und sieben Attachment-Subtypen (Kataloge und Erinnerungen der Harness; Liste im [Design](../explanation/design.md#session_meta)). Alle anderen Typen, auch unbekannte, landen als [Meta-Records](40-schema.md#session_meta) im Archiv. Ein Eintrag `attachment/<subtyp>` schließt einen einzelnen Attachment-Subtyp aus, `attachment` alle; `["api-request-shape", "attachment/prompt_snapshot"]` lässt die System-Prompts und Tool-Definitionen draußen.

### `[harness.claude.actors]`

Jedes Event bekommt einen `actor`: Wer hat das geschrieben? Mensch, Agent, ein anderer Agent oder eine Automatik. Die Regeln stehen im [Design](../explanation/design.md#actor-klassifikation-claude-code). Hier ergänzt du eigene Präfixe.

`peer_prefixes`
:   Nachrichten, die mit einem dieser Texte beginnen, gelten als `peer` (ein anderer Agent). Beispiel: `["From coordinator:", "Vom Koordinator:"]`.

`peer_paste_headers`
:   Eine Nachricht, die nur aus einem eingefügten Block (`<pasted_content …>`) besteht und deren erste nicht leere Zeile mit einem dieser Texte beginnt, gilt als `peer`. So fallen Aufträge auf, die ein Koordinator als Block in das Terminal einfügt. Ein Block mit anderer erster Zeile, ein Block mit eigenem Text davor oder danach und mehrere Blöcke bleiben `human`. Beispiel: `["# Task:", "Auftrag:"]`.

`automation_prefixes`
:   Nachrichten, die mit einem dieser Texte beginnen, gelten als `automation`. Beispiel: geplante Prompts wie „Hourly …“.

`prompt_commands`
:   Teile von Tool-Argumenten, die Text in das Terminal einer anderen Session schicken. Standard: `["herdr agent prompt", "tmux send-keys", "hc send"]`. Ein kurzer Text (unter 12 Zeichen, etwa „ok“) wird nur mit einem Aufruf verglichen, der einen dieser Einträge enthält; längere Texte brauchen ihn nicht.

`spawn_commands`
:   Teile von Tool-Argumenten, die einen Worker starten. Standard: `["herdr agent start", "hc run"]`. Nennt ein solcher (oder ein `prompt_commands`-)Befehl einer anderen Session das Arbeitsverzeichnis oder den Branch einer Session und liefert dieselbe Session danach einen Prompt, ist die **erste** Eingabe der gestarteten Session `automation`, auch wenn der Text aus einer Datei, einer Variablen oder einer Schleife kam. Eine Session, die du selbst öffnest, und spätere Eingaben bleiben `human`.

`prompt_window`
:   Wie lange vor einer Eingabe der Tool-Aufruf einer anderen Session liegen darf, der denselben Text verschickt hat. Standard `"120s"`. Passt ein Aufruf, ist die Eingabe `automation` statt `human` ([Design](../explanation/design.md#actor-klassifikation-claude-code)); `"0s"` schaltet die Erkennung aus. Sie braucht keine Muster: Verglichen wird der Text, der Aufruf kann jeder Tool-Aufruf sein.

Nachrichten, die eine andere Session über den Socket schickt (`<cross-session-message …>`), erkennt der Adapter ohne Konfiguration als `peer`, ebenso Nachrichten, die das Terminal-Werkzeug `hc` zustellt (`<hc from=…>`, auch als einziger eingefügter Block); Hinweise von `hc` selbst (`<hc>` ohne Absender) sind `automation`. Setzt du `prompt_commands` oder `spawn_commands` selbst, ersetzt deine Liste den Standard: Nimm `hc send` bzw. `hc run` mit auf, wenn du sie nutzt. Was ein Koordinator dagegen in das Terminal tippt oder einfügt, sieht im Transkript aus wie eigene Eingabe; dafür sind die beiden Listen da. Ein Setup mit mehreren Agenten, in dem ein Koordinator Aufträge mit einem festen Präfix oder als Block mit Kopfzeile verteilt:

```toml
[harness.claude.actors]
peer_prefixes = ["From coordinator:", "Vom Koordinator:"]
peer_paste_headers = ["# Task:", "Auftrag:"]
```

Geänderte Regeln gelten für alles, was danach eingelesen wird; [`reindex --actors`](10-befehle.md#reindex) wendet sie auf den Bestand an. Die Arbeitszeit ([`stats --workday`](10-befehle.md#stats-workday), [`stats --worktime`](10-befehle.md#stats-worktime)) zählt nur `human`, Aufträge eines Koordinators dehnen sie damit nicht mehr; siehe [Stundenzettel füllen](../how-to/45-stundenzettel.md#mehrere-agenten).

### `[harness.crush]` { #harness-crush }

[Crush](../how-to/25-crush-anbinden.md) als zweite Harness. Gelesen wird nur, die Datenbanken von Crush werden schreibgeschützt geöffnet.

`enabled`
:   Crush einlesen: die `crush.db` jedes Projekts, das in `projects.json` steht. Default: `false`.

`data_dir`
:   Das globale Datenverzeichnis von Crush, in dem `projects.json` liegt. Default wie bei Crush selbst: `$CRUSH_GLOBAL_DATA`, sonst `$XDG_DATA_HOME/crush`, sonst `~/.local/share/crush`.

```toml
[harness.crush]
enabled = true
# data_dir = "~/.local/share/crush"
```

### `[harness.opencode]` { #harness-opencode }

[OpenCode](../how-to/26-opencode-anbinden.md) als weitere Harness. Gelesen wird nur, die Datenbank von OpenCode wird schreibgeschützt geöffnet.

`enabled`
:   OpenCode einlesen: alle Sessions aus seiner Datenbank. Default: `false`.

`db`
:   Die SQLite-Datenbank von OpenCode mit allen Sessions. Default wie bei OpenCode selbst: `$XDG_DATA_HOME/opencode/opencode.db`, sonst `~/.local/share/opencode/opencode.db` (auch auf macOS). `opencode debug paths` zeigt sie in der Zeile `db`. Das Plugin aus `hooks print --harness opencode` nennt diesen Pfad; nach einer Änderung das Plugin neu schreiben.

```toml
[harness.opencode]
enabled = true
# db = "~/.local/share/opencode/opencode.db"
```

### `[harness.vibe]` { #harness-vibe }

Die Mistral Vibe CLI als weitere Harness, seit v1.19.0 ([#574](https://github.com/seletz/total-recall/issues/574)). Gelesen wird nur; in das Verzeichnis von Vibe wird nie geschrieben. `ingest --all` liest alle Sessions, ebenso jeder `SessionStart`-Hook von Claude Code; laufend liest sie Vibe selbst über [Hooks](../how-to/29-vibe-anbinden.md#2-hooks-eintragen) ein. Anleitung: [Vibe anbinden](../how-to/29-vibe-anbinden.md). Was gelesen wird und was nicht: [Design](../explanation/design.md#vibe), [Datenschutz](../explanation/datenschutz.md#vibe).

`enabled`
:   Vibe einlesen: jede Session unter `logs/session/unified` in einem der `homes`, Subagenten eingeschlossen. Default: `false`.

`homes`
:   Die Home-Verzeichnisse von Vibe, eines je Konto. Default wie bei Vibe selbst: `$VIBE_HOME`, sonst `~/.vibe`. Nennt die `config.toml` von Vibe (oder eine Datei in `config.d`) unter `[session_logging]` ein `save_dir`, wird es zusätzlich gelesen; ein relativer Pfad dort wird mit einer Zeile im Log übergangen. Ein fehlendes Verzeichnis ist kein Fehler.

```toml
[harness.vibe]
enabled = true
# homes = ["~/.vibe", "~/.vibe-arbeit"]
```

### `[harness.cowork]` { #harness-cowork }

Cowork, der Agentenmodus von Claude Desktop, als weitere Harness. Claude Desktop hat die Sessions von Cowork eine Zeit lang lokal abgelegt, je Session ein Verzeichnis mit Transkripten im Format von Claude Code; neuere Sessions laufen in der Cloud und haben kein lokales Transkript. `total-recall` liest die lokalen, nur lesend ([Design](../explanation/design.md#cowork)). Das Projekt einer Session ist der Ordner, den man in Claude Desktop mit ihr verbunden hat; Titel und Gedächtnis kommen mit. Hooks gibt es nicht: `ingest --all` liest die Sessions, ebenso jeder `SessionStart`-Hook von Claude Code.

`enabled`
:   Die lokalen Sessions von Cowork einlesen. Default: `false`.

`dir`
:   Das Sitzungsverzeichnis von Claude Desktop. Default unter macOS `~/Library/Application Support/Claude/local-agent-mode-sessions`, unter Windows `%APPDATA%\Claude\local-agent-mode-sessions`; unter Linux gibt es Claude Desktop nicht und damit keinen Default.

```toml
[harness.cowork]
enabled = true
# dir = "~/Library/Application Support/Claude/local-agent-mode-sessions"
```
### `[accounts]` { #accounts }

Namen für die Account- und Organisations-IDs, die Claude Code seit 2.1.317 in jede Session schreibt (`session-owner`-Record; Spalten `account_id` und `organization_id`). Schlüssel ist die ID, Wert der Name. Wer zwischen zwei Accounts wechselt, sieht mit den Namen auf einen Blick, welche Session wo lief.

```toml
[accounts]
"aaaaaaaa-0000-4000-8000-000000000001" = "work"
"bbbbbbbb-0000-4000-8000-000000000002" = "privat"
"aaaaaaaa-0000-4000-8000-000000000001/cccccccc-0000-4000-8000-00000000000c" = "kompass-team"
```

Ein Account kann zu mehreren Organisationen gehören: Ein Einzel-Abo und ein Team-Abo derselben Person haben **dieselbe Account-ID** und unterscheiden sich nur in der Organisations-ID. Ein **Login** ist deshalb das Paar aus beiden. Ein Schlüssel `"<account_id>/<organization_id>"` benennt genau ein Paar; eine einzelne ID gilt für den Account (alle seine Organisationen) oder, wenn sie eine Organisations-ID ist, für die Organisation (alle ihre Accounts). Mehrere Einträge für dasselbe Login: das Paar gewinnt vor dem Account, der Account vor der Organisation.

Die Namen nutzen [`sessions --account`](10-befehle.md#sessions) und [`search --account`](10-befehle.md#search) als Filter, [`stats --by account`](10-befehle.md#stats-period) als Schlüssel, `show` im Kopf und `sessions --json` im Feld `account` (die Organisation allein im Feld `organization`). IDs ohne Eintrag erscheinen unverändert. Der Abschnitt ist optional und wird wie die Kerneinstellungen beim Laden geprüft (nur Strings).

### `[[account]]` { #account }

Name **und Gruppe** eines Logins; der Weg, wenn Logins zu Gruppen zusammengefasst werden sollen (Firma, Privat). Jede Tabelle wählt mit `id` (Account-ID) und/oder `organization` (Organisations-ID) die Logins aus, die sie meint, und gibt ihnen `name` und/oder `group`.

```toml
[[account]]
id = "aaaaaaaa-0000-4000-8000-000000000001"
organization = "cccccccc-0000-4000-8000-00000000000c"
name = "kompass-team"
group = "firma"

[[account]]
id = "aaaaaaaa-0000-4000-8000-000000000001"
organization = "eeeeeeee-0000-4000-8000-00000000000e"
name = "kompass-solo"
group = "firma"

[[account]]
id = "bbbbbbbb-0000-4000-8000-000000000002"
name = "privat"
group = "privat"
```

Ein Eintrag braucht `id` oder `organization` und `name`, `group` oder `tenant`, sonst bricht das Laden ab. Zwei Sessions mit derselben Account-ID und verschiedenen Organisationen erscheinen mit den Namen `kompass-team` und `kompass-solo`; `--account-group firma` ([`sessions`](10-befehle.md#sessions), [`search`](10-befehle.md#search), [`stats`](10-befehle.md#stats-period)) findet beide, `stats --by account-group` fasst sie zusammen. Name und Gruppe werden unabhängig aufgelöst: Das genauere Paar gewinnt vor dem Account vor der Organisation, `[[account]]` vor `[accounts]` vor der Registry; ein Eintrag mit nur `group` ergänzt den Namen aus einem anderen.

**Entscheidung: Subagent-Sessions** haben kein `session-owner`-Record. Sie übernehmen für Anzeige (`account`, `organization`, `account_group`), Filter (`--account`, `--account-group`) und Statistik das Login ihrer Eltern-Session, damit die Summen stimmen und eine Gruppe die Subagenten ihrer Sessions nicht verliert. Die Spalten `account_id` und `organization_id` bleiben unverändert (bei Subagenten leer).

`tenant`
:   Optional: der Standard-Mandant der Sessions dieses Logins (siehe [`[[tenant]]`](#tenant)). Er wird aufgelöst wie Name und Gruppe (Paar vor Account vor Organisation); ein Eintrag mit nur `tenant` ist vollständig. Eine passende `[[tenant]]`-Regel geht vor.

### `account_registry` { #account-registry }

Statt Namen und Gruppen doppelt zu pflegen, kann `account_registry` den Pfad einer JSON-Registry der Logins nennen (leer: keine, `~` und Umgebungsvariablen werden aufgelöst). Das Format:

```json
{"accounts": {"kompass-team": {"group": "firma", "label": "Kompass Team", "short": "kt", "dir": "~/.logins/kompass-team"}}}
```

Der Schlüssel ist der Name des Logins, `group` seine Gruppe, `dir` sein Konfigurationsordner; mit [`projects_from_registry`](#projects_from_registry) liest total-recall auch `<dir>/projects`. Die IDs stehen in der Registry nicht; total-recall liest sie aus `<dir>/.claude.json` unter `oauthAccount.accountUuid` und `oauthAccount.organizationUuid`. `label` und `short` sind für total-recall ohne Bedeutung.

!!! warning "Maßgeblich ist der `session-owner`-Record der Session"
    Welches Login eine Session hat, steht im `session-owner`-Record ihres Transkripts (Spalten `account_id` und `organization_id`). Die Registry liefert dazu **nur Namen und Gruppen**: Sie ordnet einem Paar aus Account- und Organisations-ID einen Namen zu, entscheidet aber nie, auf welchem Login eine Session lief. Die IDs, die total-recall dafür aus der `.claude.json` eines Eintrags liest, beschreiben das **aktuell angemeldete** Login dieses Ordners und können vom tatsächlichen Owner einer Session abweichen: Eine laufende Session im Standard-Login schreibt durchgehend `session-owner` mit Organisation A, während `~/.claude.json` gleichzeitig Organisation B nennt (etwa nach einem Wechsel der Organisation in einer anderen Sitzung). Dann benennt der Eintrag Paar B; Sessions mit Paar A bleiben ohne Registry-Namen, bis ein Eintrag oder ein `[[account]]` es benennt. Stimmt ein Name nicht, vergleichen `sessions --json` (`account_id`, `organization_id`) und die Registry-Datei; ein `[[account]]` mit den IDs aus dem Archiv gewinnt immer. Die Login-Daten liegen dort, wo Claude Code sie hält: `<dir>/.claude.json`, nur für den Standardordner (`~/.claude`, ohne `CLAUDE_CONFIG_DIR`) in `~/.claude.json` im Home-Verzeichnis; eine Datei `~/.claude/.claude.json` wird dafür nie gelesen. Liefert `oauthAccount.organizationName` einen Namen, benennt er die Organisation (`organization` in JSON, `show`); konfigurierte Namen gehen vor. Die Registry und diese Dateien werden **nur gelesen**, nie geschrieben. Einträge aus `config.toml` (`[[account]]`, `[accounts]`) gehen vor; die Registry ergänzt, was dort fehlt. Zeigen zwei Einträge auf dasselbe Login (gleiche Account- **und** Organisations-ID), gewinnt der Eintrag ohne `"pick": false` (ein Alias, im Auswahlwerkzeug nicht wählbar; Beispiel: `default` mit `pick: false` und `teams` auf dasselbe Login ergibt den Namen `teams`), und das ist keine Warnung. Erst bei Gleichstand (beide wählbar oder beide Alias) gewinnt der erste nach Name (alphabetisch), mit einer Warnung. Dieselbe Account-ID mit verschiedenen Organisationen ist der Normalfall bei mehreren Abos und keine Kollision. Ein Eintrag ohne lesbares `dir` oder ohne IDs wird übersprungen. Diese Warnungen (sie nennen den Eintrag, nicht den Pfad) erscheinen nur in [`doctor`](10-befehle.md#doctor) (Text und Feld `account_hints` im JSON), nicht bei jedem Befehl und ohne Einfluss auf den Exit-Code; eine fehlende oder ungültige Registry ist ein Konfigurationsproblem (`config show`, `doctor`, TUI) und lässt die Befehle, die Namen auflösen, mit einem Konfigurationsfehler enden.

### `[work]` { #work }

Normalarbeitszeit und Feiertage für die Aktivität je Tag ([`stats --workday`](10-befehle.md#stats-workday), TUI-Ansicht „activity“; die Feiertage auch in der Statistik-Ansicht).

`hours`
:   Kernzeit als `HH:MM-HH:MM` (Ortszeit des Kalendertags, Beginn vor Ende, nicht vor `day_start`). Die TUI zeigt sie als Band auf der Zeitachse und färbt Aktivität davor und danach als früh bzw. spät. Default: `09:00-17:00`.

`target`
:   Tagessoll an Arbeitstagen (Montag bis Freitag ohne Feiertage); Wochenende und Feiertage haben keines. Die Spanne eines Tags mit Aktivität wird daran gemessen, die Woche oder der Monat gegen Soll × Arbeitstage der Periode (bis heute, mit oder ohne Aktivität). Default: `8h`.

`daily_low`, `daily_high`
:   Eine Spanne unter `daily_low` gilt als unter Soll, über `daily_high` als deutlich darüber, dazwischen als im Rahmen; danach färbt die TUI Spanne, Differenz und die Kennzahlen der Spanne. Default: `6h` und `9h`.

`weekly_low`, `weekly_high`
:   Rahmen für die Arbeitszeit einer Woche mit fünf Arbeitstagen: darunter unter Soll, darüber deutlich darüber; danach färbt die TUI die Kopfzeile von Woche und Monat. Eine Periode mit anderer Zahl von Arbeitstagen (Feiertag, laufender Monat) skaliert den Rahmen anteilig: vier Arbeitstage 25h36m–38h24m, ein Monat mit 21 Arbeitstagen 134h24m–201h36m. Default: `32h` und `48h`.

`bundesland`
:   Bundesland für die gesetzlichen Feiertage: `Baden-Württemberg`, `Bayern`, `Berlin`, `Brandenburg`, `Bremen`, `Hamburg`, `Hessen`, `Mecklenburg-Vorpommern`, `Niedersachsen`, `Nordrhein-Westfalen`, `Rheinland-Pfalz`, `Saarland`, `Sachsen`, `Sachsen-Anhalt`, `Schleswig-Holstein`, `Thüringen` (Schreibweise ohne Bindestrich und Groß-/Kleinschreibung egal) oder `Deutschland` für nur die bundesweiten. Ein unbekannter oder leerer Name ist kein Fehler und bedeutet `Deutschland`. Default: `Baden-Württemberg`.

`count`
:   Was die Aktivität je Tag zählt: `human` (nur eigene Nachrichten; Agent-Events laufen nachts weiter und dehnen die Spanne) oder `all` (eigene Nachrichten und Agent-Events wie die Aktivitätsstatistik). `stats --workday --all-events` und die Taste `h` in der TUI schalten für einen Lauf um. Default: `human`.

`block_gap`
:   Die Lücke zwischen zwei gezählten Events, **über** der ein Aktivitätsblock endet ([`stats --workday --blocks`](10-befehle.md#stats-workday)); eine Lücke von genau diesem Wert hält den Block zusammen. Muss größer als 0 sein. Default: `30m`.

### `[worktime]` { #worktime }

Arbeitszeit je Projekt und Tag aus deinen eigenen Nachrichten ([`stats --worktime`](10-befehle.md#stats-worktime)), als Grundlage für Stundenzettel. Die Lücke zwischen zwei aufeinanderfolgenden eigenen Nachrichten, über alle Sessions hinweg, zählt für das Projekt der späteren. Meetings und Arbeit ohne Agent hinterlassen keine Nachricht: die Werte sind eine Untergrenze.

`max_gap`
:   Längste Lücke, die voll zählt. Default: `20m`.

`min_credit`
:   Was eine längere Lücke zählt (Pause, Meeting, erste Nachricht des Tages). Zwischen 0 und `max_gap`. Default: `3m`.

`grid`
:   Rundungsraster für die Summe; `0m` rundet nicht. Default: `15m`.

`rounding`
:   Richtung: `up` (aufrunden), `down` (abrunden) oder `nearest` (kaufmännisch, halbe Raster aufwärts). Default: `up`.

`scope`
:   Was gerundet wird: `category` rundet die Summe einer Kategorie je Tag einmal; `project` rundet jedes Projekt je Tag, die Kategorie ist die Summe der gerundeten Projekte (rundet bei mehreren Projekten je Kategorie stärker auf). Default: `category`.

`summary_max_chars`
:   Länge des Buchungstexts je Kategorie und Tag, den [`stats --worktime --summary`](10-befehle.md#stats-worktime) aus den Session-Titeln und den Issue-/PR-Referenzen deiner Nachrichten baut, in Zeichen; ein längerer Text endet mit `…`. `0` schaltet die Grenze ab, negativ ist ein Fehler. Default: `200`.

`[[worktime.category]]`
:   Regeln, die Projekte Kategorien zuordnen, in der Reihenfolge der Datei; die erste passende gewinnt. Je Regel `name` (die Kategorie) und `match` (ein Muster oder eine Liste). Ein Muster wird als Ganzes gegen den Projektnamen (wie bei `stats --by project`, also den Namen aus [`[[project]]`](#project), wenn eine Definition passt), den Git-Root bzw. das Arbeitsverzeichnis (als Pfad und mit `~` für das Home-Verzeichnis) und die Remote-URL geprüft; `*` steht für beliebigen Text, auch über `/` hinweg, `?` für ein Zeichen, alles andere ist wörtlich. Ein Projekt ohne passende Regel ist seine eigene Kategorie und heißt wie das Projekt. Eine letzte Regel mit `match = "*"` sammelt den Rest. Gleiche Namen zweimal, eine Regel ohne Namen oder ohne Muster sind Fehler. Optional `color`: die Farbe der Kategorie in [`chart worktime`](10-befehle.md#chart), ein Name der Palette (`blue`, `orange`, `green`, `red`, `purple`, `teal`, wie bei `[[project]]`) oder `#rrggbb`; ohne Farbe nimmt die Grafik die nächste freie Reihenfarbe. Eine falsche Farbe ist ein Fehler für `chart`, nicht für `stats --worktime`. Default: keine Regeln.

```toml
[[worktime.category]]
name = "kunde-a"
match = ["https://github.com/kunde-a/*", "~/src/kunde-a-*"]
color = "blue"

[[worktime.category]]
name = "intern"
match = ["total-recall", "dotfiles"]

[[worktime.category]]
name = "sonstiges"
match = "*"
```

### `[git]`

`resolve`
:   Zu jedem Arbeitsverzeichnis Git-Root und Remote-URL ermitteln. Default: `true`. Der Branch kommt aus dem Transkript. Das Ergebnis wird in der Tabelle `dirs` gespeichert, damit es nach dem Löschen eines Worktrees erhalten bleibt. Ein gelöschter Worktree unter `<repo>__worktrees/<name>` wird dem Repo `<repo>` daneben zugeordnet. „Kein Git-Repo“ wird nach 7 Tagen neu geprüft.

### `temp_dirs` { #temp-dirs }

Pfadpräfixe der temporären Verzeichnisse. Eine Session, deren Git-Root bzw. Arbeitsverzeichnis darunter liegt (oder genau dort), gehört zu **keinem Projekt**: Sie legt kein eigenes an. In `stats`, `chart`, der TUI und in der Arbeitszeit steht ihre Zeit unter `(no project)`, die Summen ändern sich dadurch nicht.

- Ein **Subagent** zählt wie immer zum Projekt seiner Eltern-Session, auch wenn er in einem temporären Verzeichnis arbeitet.
- Eine `[[project]]`-Definition, die den Pfad (oder die Remote-URL) trifft, **geht vor**: Die Session gehört dann zu diesem Projekt.
- Eine Session, die ein Agent in einer eigenen Harness gestartet hat (kein Subagent), hat im Archiv keine Eltern-Session und bleibt ohne Projekt.
- Die Regel wirkt beim **Lesen**, nichts wird gespeichert: Sie gilt sofort auch für alle alten Sessions, ein `reindex` ist nicht nötig, und `temp_dirs = []` stellt den alten Zustand wieder her. Mandanten ändern sich dadurch nicht: Die [`[[tenant]]`](#tenant)-Regeln prüfen Pfad, Remote-URL und den Namen aus `[[project]]` wie bisher.

Default: `/tmp`, `/private/tmp`, `/var/folders`, `/private/var/folders`, unter macOS die Arbeitsbereiche von Claude Desktop/Cowork (`~/Library/Application Support/Claude/scratch-workspaces`) und `$TMPDIR`, wenn es keines davon ist. Ein eigener Wert ersetzt die Liste; `~` und `$VAR` werden aufgelöst. Wie viele Sessions betroffen sind, sagen [`doctor`](10-befehle.md#doctor) und [`config projects`](10-befehle.md#config-projects).

```toml
temp_dirs = ["/tmp", "/private/tmp", "/var/folders", "~/scratch"]
```

### `[[project]]` { #project }

Projekte mit Namen, Beschreibung und Farbe, als geordnete Liste von Definitionen. Ohne Definitionen heißt ein Projekt wie der Basisname seines Git-Roots (bei gleichen Namen mit so vielen übergeordneten Verzeichnissen wie nötig), ein Verzeichnis ohne Repository wie sein Pfad mit `~`; das bleibt der Fallback für jede Session, die keine Definition trifft. Eine Definition fasst zusammen, was zusammengehört, etwa mehrere Repositories eines Kunden oder Checkouts desselben Repos unter verschiedenen Pfaden, und gibt dem Projekt eine feste Farbe.

```toml
[[project]]
name = "kompass"
description = "Wanderkarten, alle Repositories"
color = "blue"
match = ["https://github.com/mara/kompass*", "~/src/kompass-*"]

[[project]]
name = "notizbox"
match = "~/notes"
```

`name`
:   Pflicht und eindeutig; der Name, den `stats --by project`, `stats --worktime` und die TUI zeigen und den die Kategorie-Regeln in [`[[worktime.category]]`](#worktime) sehen. In JSON-Ausgaben ist er zugleich der Schlüssel (`key`) des Projekts.

`description`
:   Optionaler Freitext; die Seite [Projects](30-tui.md#projects) der TUI zeigt ihn neben dem Namen.

Chats aus dem [Export von claude.ai](10-befehle.md#import) ohne Ordner zählen unter `/claude.ai/<Projektname>` (Projekt in claude.ai) oder `/claude.ai` (ohne Projekt). Ein Muster wie `"/claude.ai/Reiseplanung"` ordnet sie einem eigenen Projekt zu, jederzeit und ohne neuen Import.

Auf der Kommandozeile tun das [`config project add|set|rm|move`](10-befehle.md#config-project) (Anlegen, Ändern einzelner Felder, Löschen, Verschieben; je Name, mit `--json`), mit denselben Funktionen und derselben Prüfung. Die Seite [Projects](30-tui.md#projects) der TUI legt Definitionen an, ändert, löscht und sortiert sie in dieser Datei, bietet die Pfade des Archivs ohne Definition an und zeigt, was ein Muster trifft; Rezept mit Beispielen zu Worktrees und Überschneidungen: [Projekte definieren](../how-to/67-projekte-definieren.md).

`color`
:   Optional: ein Name aus der Palette der Charts (`blue`, `orange`, `green`, `red`, `purple`, `teal`) oder ein Wert `#rrggbb`. Statistik und Legende zeigen das Projekt in dieser Farbe; die automatisch vergebenen Farben der übrigen Projekte lassen sie aus, solange eine andere frei ist. Ohne Angabe bekommt das Projekt wie bisher die nächste freie Farbe der Palette.

`match`
:   Ein Muster oder eine Liste, dieselbe Syntax wie in `[[worktime.category]]`: `*` steht für beliebigen Text, auch über `/` hinweg, `?` für ein Zeichen, alles andere ist wörtlich. Ein Muster wird als Ganzes gegen den Git-Root bzw. das Arbeitsverzeichnis der Session (als Pfad und mit `~` für das Home-Verzeichnis), die Remote-URL und den Namen geprüft, den die Session ohne Definitionen bekäme (Basisname des Git-Roots). Subagenten zählen zur Eltern-Session.

**Zuordnung.** Die erste passende Definition in Dateireihenfolge gewinnt. Die Zuordnung wird bei jeder Abfrage berechnet und nicht gespeichert: Eine geänderte Definition wirkt sofort und rückwirkend auf das ganze Archiv, in [`stats --by project`](10-befehle.md#stats-period) (auch bei `--top`: zusammengefasst wird vor dem Falten in `other`), in [`stats --worktime`](10-befehle.md#stats-worktime) und in der Statistik der [TUI](30-tui.md#statistik). Ein abgeleiteter Name, der mit dem Namen einer Definition zusammenfällt, erscheint als Pfad, damit zwei Projekte nie gleich heißen.

**Prüfung.** Eine Definition ohne Namen oder ohne Muster, ein leeres Muster, eine unbekannte Farbe oder zwei Definitionen mit gleichem Namen sind Fehler; sie stoppen nur die Befehle, die Projekte benennen, nie die Hooks. `total-recall config show` zeigt die wirksamen Definitionen unter `project`, die Seite [Projects](30-tui.md#projects) der TUI als Tabelle mit Farbfeld und dem Fehler darunter, `doctor` die Fehler. Default: keine Definitionen.

### `[[tenant]]` { #tenant }

Mandanten: wem eine Session gehört, etwa einem Kunden oder privat. Jede Session bekommt höchstens einen Mandanten; wer einen Leser des Archivs anbindet (`serve`), liest je Mandant.

```toml
[[account]]
id = "bbbbbbbb-0000-4000-8000-000000000002"
tenant = "privat"

[[tenant]]
name = "acme"
match = ["~/src/acme/*", "https://github.com/acme/*"]

[[tenant]]
name = "globex"
match = ["~/src/globex/*", "lager"]
```

`name`
:   Pflicht: Buchstaben, Ziffern, `.`, `_` und `-` (ASCII), damit der Name ohne Anführungszeichen in einer URL, einer Datei und der Konfiguration stehen kann. Groß- und Kleinschreibung zählt (`Acme` und `acme` sind zwei Mandanten); Kleinbuchstaben empfohlen. Mehrere Regeln mit demselben Namen sind erlaubt.

`match`
:   Ein Muster oder eine Liste, Syntax wie bei [`[[project]]`](#project), geprüft gegen den Git-Root bzw. das Arbeitsverzeichnis der Session (als Pfad und mit `~`), die Remote-URL, den abgeleiteten Namen und den Projektnamen aus `[[project]]` (im Beispiel `lager`).

**Zuordnung.** Vorrang hat eine Zuordnung von Hand (`manual`), dann eine passende Regel (`rule`), dann der `tenant` des Logins aus [`[[account]]`](#account) (`account`); [Subagenten](10-befehle.md#tenant-subagents) haben den Mandanten ihrer Eltern-Session, nur eine Zuordnung von Hand am Subagenten geht vor. Passen Regeln **verschiedener** Mandanten, bekommt die Session keinen Mandanten und kommt auf die Prüfliste mit dem Grund `ambiguous` und den Mandanten der Regeln als Kandidaten, auch wenn das Login einen Mandanten nennt; zwei Regeln desselben Mandanten sind kein Konflikt. Passt nichts und nennt das Login keinen, kommt sie mit `no_match` auf die Prüfliste. Einen Standard-Mandanten gibt es nicht.

<span id="tenant-memory"></span>**Projekt-Gedächtnis.** Seit v1.20.0 (Schema v18) gelten dieselben Regeln für das [Gedächtnis](10-befehle.md#memory) eines Projekts: erst die Regel für Verzeichnis, Repository oder Remote-URL, dann der `tenant` des Logins. Ein Gedächtnis hat kein eigenes Login; dafür stehen die Logins der Sessions desselben Verzeichnisses, deren Transkript im selben projects-Ordner liegt. Nennen diese Logins verschiedene Mandanten, oder nur manche einen, ist das Gedächtnis `ambiguous`; Sessions ohne bekanntes Login zählen nicht. Zuordnungen von Hand an Sessions wirken nicht auf das Gedächtnis. Ein Gedächtnis ohne jede Session hat kein bekanntes Verzeichnis; die Regeln sehen dann das Verzeichnis, das der Schlüssel der Harness nennt. Weil der Schlüssel verlustbehaftet ist (jedes Zeichen außer Buchstaben und Ziffern wird `-`), zählt es nur, wenn auf diesem Rechner **genau ein** Verzeichnis dazu passt; sonst bleibt das Gedächtnis auf der Prüfliste (`no_match`). Regeln auf Remote-URLs greifen für solche Projekte nicht. Jeder `ingest --all`, jeder Hook mit Gedächtnis-Lauf und `tenant recompute` ordnen alle Projekte neu zu.

Anders als bei `[[project]]` wird der Mandant **gespeichert** (Spalten `tenant`, `tenant_source`, `tenant_review`, `tenant_candidates` in `sessions`, ab Schema v16): Jedes Einlesen ordnet die Sessions zu, die es geschrieben hat, und die noch nicht zugeordneten. Eine geänderte Regel wirkt auf ältere Sessions erst nach einer Neuberechnung; eine Zuordnung von Hand ändert weder Einlesen noch Neuberechnung. **Ohne Mandanten.** Ohne jede `[[tenant]]`-Regel und ohne `tenant` in `[[account]]` ordnet total-recall nichts zu: Die Spalten bleiben NULL, die Prüfliste bleibt leer, und ein Leser über `serve` sieht an `/v1/health` (ohne `tenants` in `features`), dass es keine Mandanten gibt. Sobald die erste Regel oder der erste `tenant` eingetragen ist, ordnet das nächste Einlesen **alle** Sessions zu, auch die alten, die es sonst nicht anfasst; jede bekommt dabei eine neue Revision.

**Prüfung.** Eine Regel ohne gültigen Namen oder ohne Muster und ein ungültiger `tenant` in `[[account]]` sind Fehler mit Datei und Zeile, etwa `config.toml:4: tenant[0]: tenant "acme corp": only letters, digits, '.', '_' and '-'`. `config show` und `doctor` melden sie; das Einlesen läuft weiter, ordnet aber keine Mandanten zu, bis der Fehler behoben ist. `config show` zeigt die Regeln unter `tenant` und bei `account` den Mandanten als `name (group) -> tenant`. Default: keine Regeln.

### `[tui]` { #tui }

Defaults für [`total-recall tui`](30-tui.md). Flags und das Argument der Ansicht gehen vor: **Flag > Config > Default**.

`view`
:   Ansicht beim Start: `search`, `stats`, `activity` oder `config`. Das Argument `total-recall tui stats` geht vor. Default: `search`.

`images`
:   Darstellung von Bildern im Anhang-Viewer: `auto` (Kitty Graphics, wo das Terminal es kann, sonst Text), `text` oder `kitty`, siehe [Anhänge](30-tui.md#anhaenge). `NO_COLOR` schaltet immer auf Text. Default: `auto`.

`graphics`
:   Darstellung des Charts in der Statistik: `auto`, `text` oder `kitty`, siehe [Grafikmodi](30-tui.md#grafikmodi). Override: `--graphics`. Default: `auto`.

`mouse`
:   `true`: Mausrad und Klicks gehen an die TUI. `false`: die Maus bleibt beim Terminal, Text lässt sich durch einfaches Ziehen auswählen, siehe [Maus](30-tui.md#maus). Override: `--no-mouse` bzw. `--no-mouse=false`. Default: `true`.

`stats_period`, `stats_dimension`
:   Periode (`day`, `week`, `month`) und Dimension (`project`, `agent`, `directory`), mit denen die Statistik startet. Default: `day` und `project`.

`activity_window`
:   Fenster, mit dem die Aktivität je Tag startet: `day`, `week` oder `month`, jeweils die Periode, die heute enthält. Default: `week`.

`activity_projects`
:   `true`: die Aktivität je Tag startet mit den Balken in [Projektfarben](30-tui.md#aktivitat) statt nach Kernzeit; `p` schaltet in beide Richtungen. Die Farben sind die der Statistik: `color` aus [`[[project]]`](#project), sonst die Reihenfarben in der Reihenfolge des ersten Auftretens. Default: `false`.

`activity_newest`
:   Wo die Aktivität je Tag den neuesten Tag zeigt: `bottom` (die Tage laufen von oben nach unten, wie ein Protokoll) oder `top`; `o` schaltet in beide Richtungen, siehe [Reihenfolge](30-tui.md#aktivitat). Default: `bottom`.

`reload`
:   Intervall, in dem die TUI das Archiv auf Änderungen prüft und die sichtbare Ansicht neu lädt, siehe [Neuladen](30-tui.md#neuladen). Eine Dauer wie `"5s"` oder `"1m"`, mindestens `"1s"`; `"0"` schaltet das Neuladen ab (`R` lädt dann noch von Hand). Override: `--reload`. Default: `"5s"`.

### `[chart]` { #chart }

Defaults für [`total-recall chart`](10-befehle.md#chart), die Grafiken für Monatsberichte; Flags gehen vor. Rezept: [Grafiken für einen Monatsbericht](../how-to/47-monatsbericht.md).

`format`
:   `svg` oder `png`. Override: `--format`. Default: `svg`.

`scale`
:   Faktor auf die natürliche Größe, größer als 0 und höchstens 16; `--width` oder `--height` setzen stattdessen die Größe in Pixeln. Override: `--scale`. Default: `1.0`.

`title`, `legend`
:   Überschrift und Legende zeichnen. Override für einen Lauf: `--no-title`, `--no-legend`. Default: `true`.

`background`
:   Hintergrund der Grafik: `"transparent"` (die Seite scheint durch, die Grafik passt in helle und dunkle Notizen) oder eine Farbe `#rrggbb`. Override: `--background`. Default: `"transparent"`.

`transparent`
:   Kurzform für `background = "transparent"` und stärker als `background`; für alte Dateien, in denen der Hintergrund bis v1.3 weiß war. Override: `--transparent`. Default: `false`.

`text`
:   Farbe von Titeln, Beschriftungen und Werten, ein Palettenname oder `#rrggbb`. Ein mittleres Grau liest sich auf hellem wie auf dunklem Grund. Default: `"#8b8b8b"`.

`top`
:   Projekte in `chart projects`; der Rest wird zu `other`, `0` zeigt alle. Override: `--top`. Default: `12`.

`heatmap`
:   Eigene Farbstufen des Kalenders von hell nach dunkel, je Stufe ein Palettenname oder `#rrggbb`; die Zahl der Einträge ist die Zahl der Stufen. Leer nimmt `scale_orange`. Default: `[]`.

`scale_orange`, `scale_blue`
:   Die abgestuften Folgen von hell nach dunkel, mindestens zwei Farben je Folge: Orange für den Kalender und für die Arbeitstage außerhalb der Kernzeit, Blau für die Arbeitstage in der Kernzeit. Default Orange: `["#f6c9a8", "#ee9a5f", "#d9733a", "#a84f1c"]`, Blau: `["#b3cde3", "#6a9fcf", "#3b73b0", "#1f4e85"]`.

`palette`
:   Die kategoriale Palette für Projekte und Kategorien ohne eigene Farbe, in der Reihenfolge der Vergabe, mindestens eine Farbe. Die Farbe aus [`[[project]]`](#project) bzw. `[[worktime.category]]` geht immer vor; die anderen bekommen die nächste freie Farbe der Palette. Die ersten sechs Defaults sind die Reihenfarben der TUI: `["#4e79a7", "#f28e2b", "#59a14f", "#e15759", "#b07aa1", "#76b7b2", "#edc948", "#9c755f", "#bab0ac"]`.

`lang`
:   Sprache der Beschriftungen: `en` oder `de` (Titel, Legende, Achsen, Wochentage, Monatsnamen, Datums- und Zahlenformat). Die Dateinamen bleiben gleich. Override: `--lang`. Default: `en`.

### `[central]` { #central }

Der Live-Abgleich eines Agenten-Pools: wohin dieser Host sein Archiv liefert ([`push`](10-befehle.md#push)). **Experimentell:** wirkt nur mit `TOTAL_RECALL_EXPERIMENTAL=sync`. Anleitung: [Agenten-Pool live abgleichen](../how-to/71-pool-live.md).

`url`
:   Der Empfänger ([`receive`](10-befehle.md#receive)) als `https://host:port`, oder ein absolutes Verzeichnis (auch `file:///…`), in das `push` Changeset-Dateien schreibt (Datei-Transport). Leer: kein Ziel.

`token_file`
:   Datei mit dem Token dieses Hosts (`receive host add` erzeugt es). Sie darf nur für den Besitzer lesbar sein (Modus 0600), sonst lehnt `push` ab; das Token erscheint nie in Ausgabe oder Log. Für `https://` Pflicht. `~` und Umgebungsvariablen werden aufgelöst.

`ca`
:   PEM-Datei der CA, gegen die das Zertifikat des Empfängers geprüft wird, etwa bei einem selbst signierten Zertifikat. Leer (Default): die CAs des Systems.

`push`
:   Wann geliefert wird: `off` (Default, kein Push), `manual` (nur `total-recall push`) oder `hook` (zusätzlich nach jedem Hook im losgelösten Hook-Prozess, höchstens 20 s, mit wachsendem Abstand nach Fehlschlägen). `manual` und `hook` brauchen `url`, eine `https://`-URL auch `token_file`; sonst meldet [`config show`/`doctor`](#pruefung) den Fehler.

Den Empfänger konfiguriert keine Datei: `receive` nimmt Adresse, Zertifikat, Hosts-Datei und Regeln als Optionen (siehe [`receive`](10-befehle.md#receive)).

### `[serve]` { #serve }

Die lesende [Web-API](17-web-api.md) für Werkzeuge auf demselben Rechner ([`serve`](10-befehle.md#serve)).

`socket`
:   Der Unix-Socket, auf dem `serve` lauscht; er bekommt die Rechte `0600`, nur der eigene Benutzer kann sich verbinden. Höchstens 103 Bytes lang (Grenze von Unix-Sockets). `~` und Umgebungsvariablen werden aufgelöst. Leer (Default): `serve.sock` im Verzeichnis der Datenbank. `--socket` geht vor.

`listen`
:   Eine Loopback-Adresse mit Port (`127.0.0.1:8788`, `[::1]:8788`, `localhost:8788`), auf der `serve` zusätzlich zum Socket lauscht, für Werkzeuge ohne Unix-Socket. Jede Anfrage dort braucht das Token aus `token_file` und einen passenden `Host`-Header ([Über TCP mit Token](17-web-api.md#tcp)). Eine andere Adresse lehnt `serve` ab. Leer (Default): nur der Socket. `--listen` geht vor.

`token_file`
:   Datei mit dem Token für `listen`; nur für den Besitzer lesbar (Modus 0600), sonst startet `serve` nicht. [`total-recall serve token`](10-befehle.md#serve) schreibt eine. `~` und Umgebungsvariablen werden aufgelöst. Mit `listen` Pflicht.

### `[keys]` { #keys }

Tastenbelegung der TUI: je Aktion eine Taste (`global_quit = "x"`) oder eine Liste (`global_quit = ["q", "ctrl+q"]`). Nur genannte Aktionen ändern sich. Die Aktionen, ihre Standardbelegung, die erlaubten Tastennamen und die Regeln für Konflikte stehen unter [Tastenbelegung anpassen](30-tui.md#tastenbelegung-anpassen). Ein unbekannter Aktionsname, eine unbekannte Taste oder ein Konflikt ist ein Fehler für `tui`; `config show` und `doctor` melden ihn, alle anderen Befehle laufen weiter (siehe [Prüfung](#pruefung)). `config show` zeigt jede Aktion als `keys.<aktion>` mit Belegung und Herkunft.

## Umgebungsvariablen

| Variable | Wirkt auf |
|---|---|
| `TOTAL_RECALL_CONFIG` | Pfad der Config-Datei |
| `TOTAL_RECALL_DB` | `db` |
| `TOTAL_RECALL_BACKUP_DIR` | `backup.dir` |
| `CLAUDE_CONFIG_DIR` | Default von `harness.claude.projects_dir` |
| `CRUSH_GLOBAL_DATA` | Default von `harness.crush.data_dir` |
| `APPDATA` | unter Windows Default von `harness.cowork.dir` |
| `TOTAL_RECALL_EXPERIMENTAL` | schaltet experimentelle Funktionen ein, kommagetrennt; `sync`: der Live-Abgleich (`push`, `receive`, `[central]`) |
| `VIBE_HOME` | Default von `harness.vibe.homes` |
| `XDG_CONFIG_HOME`, `XDG_DATA_HOME` | Default-Pfade (auch `harness.crush.data_dir`, `harness.opencode.db` und der Ort des OpenCode-Plugins) |
