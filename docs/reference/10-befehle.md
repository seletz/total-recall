---
title: Befehle
icon: lucide/terminal
---
# Befehle

Überblick über alle Befehle. Alle Beispielausgaben sind erfunden.

## Globale Optionen

| Option | Bedeutung |
|---|---|
| `--config PFAD` | andere Config-Datei (sonst `TOTAL_RECALL_CONFIG` bzw. `~/.config/total-recall/config.toml`) |
| `--db PFAD` | andere Datenbank (sonst `TOTAL_RECALL_DB` bzw. `db` aus der Config) |
| `--tz ZONE` | Zeitzone für Anzeige und Tagesgrenzen, Default `Europe/Berlin` |
| `--backup-dir PFAD` | anderer Backup-Ordner (sonst `TOTAL_RECALL_BACKUP_DIR` bzw. `backup.dir`) |
| `--version`, `-v` | Version ausgeben und beenden, wie [`version`](#version) |

## Ausgabe der lesenden Befehle { #ausgabe }

Alle lesenden Befehle (`status`, `sessions`, `show`, `search`, `stats`, `sql`, `doctor`, `config show`) haben dieselben Ausgabeoptionen:

| Option | Bedeutung |
|---|---|
| `--format table\|json\|jsonl` | Ausgabeformat, Default `table` (Tabelle oder Text). `sql` kennt zusätzlich `csv`. |
| `--json` | Kurzform für `--format json` |
| `--no-truncate` | Tabellenzellen auch im Terminal nie kürzen |

`json` ist ein eingerücktes Dokument, `jsonl` ein kompaktes Objekt je Zeile, ungepuffert, zum Streamen großer Ergebnisse. Bei `status` und `stats` ist das eine Zeile; `show --format jsonl` schreibt nur die Events, eines je Zeile (den Session-Kopf liefert `sessions`). Ein leeres Ergebnis ist `[]` (`json`) bzw. keine Zeile (`jsonl`).

**Fehler.** Mit `--json` oder `--format json|jsonl` geht ein Fehler als ein Objekt auf stdout, der Exit-Code bleibt 1, die Meldung steht zusätzlich auf stderr. Ein Skript muss also nur stdout lesen:

```sh
$ total-recall sql --json "select nosuchcol from sessions"
{"error":{"kind":"sql","message":"SQL logic error: no such column: nosuchcol (1)"}}
```

`kind` ist stabil: `usage` (Flags, Argumente, ihre Kombinationen), `config` (Konfiguration nicht ladbar), `validation` (`config set`/`unset`/`project`: Schlüssel, Wert oder Ergebnis abgelehnt, nichts geschrieben), `db` (Archiv nicht zu öffnen), `sql` (SQLite lehnt die Abfrage ab, auch bei `search --raw`), `not_found` (Session oder Event unbekannt), `ambiguous` (Präfix passt auf mehrere Sessions, bei `handoff` die Angabe auf mehrere Projekte), `conflict` (`backup`: der Pool-Ordner hält die Kopie eines anderen Archivs, siehe [Fremde Kopie im Pool](#fremde-kopie-im-pool)), `internal` (alles andere). Nur das Fehlerobjekt von `backup` hat, wenn die lokale Kopie schon da ist, zwei weitere Schlüssel: `backup` (Pfad der lokalen Kopie) und `written` (`true`, wenn dieser Lauf sie geschrieben hat); sonst fehlen sie.

**Schlüssel.** Jeder dokumentierte Schlüssel ist in der JSON-Ausgabe immer vorhanden. Ein String ohne Wert ist `null`, zum Beispiel `parent_id` einer Haupt-Session oder `holiday` an einem gewöhnlichen Tag; Zahlen sind nie `null` (0), Listen nie `null` (`[]`).

**Kürzung.** `--format table` kürzt Zellen nur, wenn stdout ein Terminal ist, und dann auf die Terminalbreite: die breitesten Spalten geben zuerst ab. Eine gekürzte Zelle endet mit `…`, und auf stderr steht `N cells truncated, --no-truncate for full values`. In eine Pipe oder Datei (`| less`, `> datei`, aus einem Skript) wird nie gekürzt. Zellen mit Zeilenumbrüchen stehen in der Tabelle immer auf einer Zeile (Leerraum zu einem Leerzeichen); `csv` und JSON behalten den Text unverändert.

Zeiten in der Ausgabe sind in lokaler Zeit (`--tz`). In der Datenbank und in der JSON-Ausgabe stehen sie in UTC (`2026-10-31T22:21:58.123Z`).

Zeitangaben für `--since` und `--until` sind lokale Zeit: `2026-10-01`, `2026-10-01T14:30` oder RFC 3339. Ein reines Datum bei `--until` schließt den ganzen Tag ein: `--until 2026-10-31` heißt „bis einschließlich 31. Oktober“.

Die lesenden Befehle öffnen die Datenbank nur lesend. Ist ihr Schema älter als das Programm, gibt es eine Warnung auf stderr; die Befehle laufen, soweit sie keine neuen Spalten brauchen, sonst nennt der Fehler den Weg: `total-recall backup`, dann [`total-recall migrate`](#migrate). Kein Befehl migriert von selbst (siehe [Design](../explanation/design.md#schema-versionierung)).

## `ingest` { #ingest }

Liest Transkripte in die Datenbank ein. Gelesen wird nur, was seit dem letzten Lauf dazugekommen ist, und nur vollständige Zeilen.

```sh
total-recall ingest ~/.claude/projects/-Users-me-repo/abc.jsonl   # einzelne Datei
total-recall ingest --all                                         # alle Quellen nachlesen
total-recall ingest --hook --detach < hook.json                   # aus einem Hook
```

| Option | Bedeutung |
|---|---|
| `--all` | alle Quellen aller aktiven Harnesses, dazu ihr [Projekt-Gedächtnis](#memory) (`ingest.store_memory`) |
| `--hook` | Hook-JSON von stdin lesen (`transcript_path`, `agent_transcript_path`, `session_id`, `cwd`, `hook_event_name`) und diese Datei(en) einlesen, danach das [Projekt-Gedächtnis](#memory). Bei Vibe auch die Subagenten der Session. Bei `SessionStart` (Vibe: `session_start`) zusätzlich alles wie `--all`. Exit-Code immer 0, Fehler ins Log, nichts auf stdout |
| `--regit` | Git-Root und Remote-URL für das Arbeitsverzeichnis jeder Session neu bestimmen (am Cache vorbei) und die Sessions aktualisieren. Für veraltete Git-Infos, etwa nach einem umbenannten Remote. Ein Verzeichnis, das sich nicht mehr auflösen lässt (gelöschter Worktree), behält seinen gespeicherten Wert. Worktrees von Vibe unter `…/worktrees/` werden auch nach dem Löschen [ihrem Hauptrepository zugeordnet](../how-to/29-vibe-anbinden.md#worktrees), auch für Sessions, die schon im Archiv sind. Allein oder zusammen mit `--all`; braucht `git.resolve = true` |
| `--reread` | die angegebenen Dateien bzw. mit `--all` alle Quellen von Anfang an lesen statt ab dem gespeicherten Lesestand. Events sind idempotent (nichts wird doppelt), Sessions werden zusammengeführt; so bekommen Sessions nachträglich, was ältere Versionen noch nicht gespeichert haben, etwa Fortsetzung und Account (Schema v4). Nur mit `PATH…` oder `--all` |
| `--rewrite-raw` | nur zusammen mit `--reread`: die gespeicherte Rohzeile (`raw`, `raw_truncated`) jedes bereits vorhandenen Events durch die neu gelesene, neu maskierte [vollständige Zeile](40-schema.md#raw) ersetzen und ihre Bilder und Dokumente als [Blobs](40-schema.md#blobs) nachtragen; auch Events, die bisher keine Rohzeile hatten (altes Limit), bekommen sie. `text`, `actor` und der Volltextindex bleiben unverändert, nichts wird doppelt. Bringt Archive aus der Zeit vor v1.3.0 (Auszüge, keine Blobs) auf den heutigen Stand und repariert solche, in denen frühere Versionen ganze Werte in `raw` maskiert ([#130](https://github.com/seletz/total-recall/issues/130)) oder Geheimnisse in Arrays nicht erkannt haben ([#162](https://github.com/seletz/total-recall/issues/162)). Braucht `ingest.store_raw = true`, sonst Fehler |
| `--detach` | als losgelöster Hintergrundprozess weiterlaufen und sofort zurückkehren. Ausgabe und Fehler gehen ins Log |

Ausgabe:

```text
scanned 291 files: 4 changed, 287 unchanged, 0 locked; 22 new events, 9 meta records, 3 sessions touched (55ms)
```

- `changed`: Dateien mit neuen Zeilen. `unchanged`: nichts Neues. `locked`: gerade von einem anderen Lauf gelesen, übersprungen.
- Fehler je Datei stehen auf stderr; die übrigen Dateien werden trotzdem gelesen. Gab es Fehler, ist der Exit-Code 1.
- Mit `--regit` kommt eine Zeile dazu: `regit: 57 directories, 12 sessions updated (1.2s)`.
- `meta records`: neu gespeicherte [Meta-Records](40-schema.md) (Anhänge, Modus, Pull Request, Datei-Historie, …); gleicher Inhalt je Session zählt nur beim ersten Mal.
- Mit `--reread` zählen alle gelesenen Dateien als `changed`, obwohl `new events` 0 bleibt.
- Mit `--rewrite-raw` steht hinter `meta records` zusätzlich `N events and M meta records raw rewritten`: so viele vorhandene Events und Meta-Records haben eine neue Rohzeile bekommen. Gezählt werden Zeilen der Tabellen, jede einmal je Lauf, auch wenn ihr Record im Transkript mehrfach vorkommt; was derselbe Lauf neu angelegt hat, steht nur bei `new events` oder `meta records`. Dahinter steht gegebenenfalls `(N meta records kept: …)`: Meta-Records, deren gespeicherte Zeile auf mehr Blobs verweist als die neue, etwa weil Claude Code die Sicherungskopien einer Datei inzwischen gelöscht hat; sie bleiben, wie sie sind.
- Wurden Blobs gespeichert (Bilder, Dokumente, System-Prompts, Sicherungskopien der Datei-Historie), folgt `N attachments (X MiB)`: so viele neue Blobs, mit ihrer Größe, wie geliefert. Kopien, die ein Record nennt, die aber nicht mehr auf der Platte liegen, stehen je Transkript als `INFO`-Zeile im Log (`backup files no longer on disk`).
- Konnte das Archiv einen Blob nicht speichern, folgt `N attachments left out (see log)`: Die Events und Meta-Records sind trotzdem geschrieben, ihre Zeile behält den Verweis, nur der Inhalt fehlt; der Grund steht je Blob im Log. Ein leerer Inhalt (etwa die Sicherungskopie einer leeren Datei) ist kein solcher Fall: Er wird als Blob mit 0 Bytes gespeichert.
- Hat sich das [Projekt-Gedächtnis](#memory) geändert, folgt `memory: N new versions, M deleted`: so viele neue Fassungen von Gedächtnis-Dateien und so viele gelöschte. Gelesen werden nur Dateien, deren Größe oder Änderungszeit sich geändert hat; ein Lauf ohne Änderung kostet ein paar Millisekunden.

**Altbestand nach einem Schema-Update.** Neue Session-Felder (seit Schema v4: `continued_in`, `account_id`, `organization_id`) stammen aus Records, die beim ersten Einlesen übersprungen wurden. Bereits gelesene Transkripte liefern sie erst nach einem einmaligen `total-recall ingest --all --reread`; das dauert so lange wie das erste Einlesen und ändert an den Events nichts.

**Rohzeilen vervollständigen.** Bis v1.2 war `raw` ein Auszug der Zeile, Zeilen über 16 KiB fehlten ganz, und Bilder wurden nicht gespeichert; bis v1.0.2 hat außerdem die Maskierung in `raw` ganze Werte ab 32 Zeichen durch `«redacted:high_entropy»` ersetzt (Befehle, Tool-Ausgaben, Nachrichtentexte; `text` war nie betroffen). Ein Lauf bringt alles auf den Stand von v1.3.0, einmalig, nach dem [Update](../how-to/10-installieren.md#aktualisieren) und vorher ein [Backup](#backup):

```sh
total-recall backup
total-recall ingest --all --reread --rewrite-raw
total-recall maintenance
```

Danach enthält `raw` die ganze, nur tokenweise maskierte Zeile, Bilder und Dokumente liegen als Blobs im Archiv, und für jedes vom Nutzer eingefügte Bild gibt es ein Event mit Platzhalter (`[image image/png 34.2 KiB]`), das ältere Versionen übersprungen hatten. Der Lauf dauert etwa so lange wie das erste Einlesen, lässt sich mit `Ctrl-C` abbrechen und später wiederholen (jede Charge ist eine Transaktion, ein zweiter Lauf ändert nichts mehr). Transkripte, die es nicht mehr gibt, bleiben wie sie sind: **Nachtragen geht nur, solange Claude Code die Transkripte noch hat** (`cleanupPeriodDays`), deshalb bald nach dem Update. `maintenance` danach gibt den Platz der ersetzten Zeilen frei.

Mehr dazu: [Hooks einrichten](../how-to/20-hooks-einrichten.md).

## `import` { #import }

Liest den Datenexport einer Harness ein, deren Sessions in der Cloud laufen und kein lokales Transkript hinterlassen ([#500](https://github.com/seletz/total-recall/issues/500)). Die einzige Art ist `claude-ai`: der Export von claude.ai (Einstellungen, Datenschutz, Daten exportieren). claude.ai schickt einen Link auf eine ZIP-Datei; `import` liest die ZIP-Datei, den entpackten Ordner oder `conversations.json` selbst.

```sh
total-recall import claude-ai ~/Downloads/data-2026-10-08.zip
total-recall import claude-ai ~/Downloads/data-2026-10-08/        # entpackt
```

Jeder Chat wird eine Session der Harness `claude-ai` mit seinem Namen als Titel, jede Nachricht ein Event (bei Antworten eines je Text, Tool-Aufruf und Tool-Ergebnis). Ausgabe gegen einen synthetischen Export mit zwei Chats:

```text
$ total-recall import claude-ai ~/Downloads/data-2026-10-08.zip
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 6 new events, 1 meta records, 2 sessions touched (3ms)

$ total-recall sessions --harness claude-ai
START             DUR  ID        NAME                 REPO          BRANCH  HUMAN  AGENT
2026-10-07 21:00  1m   b81e07d4  Packliste            Reiseplanung          1      1
2026-10-07 20:00  5m   5f3a91c2  Wetterdaten glätten  claude.ai             1      2
```

- **Wiederholen:** Derselbe Export noch einmal ändert nichts (`0 changed, 1 unchanged`). Ein späterer Export desselben Kontos bringt nur, was neu ist: Nachrichten werden an ihrer UUID erkannt, ein fortgesetzter Chat bekommt die neuen Nachrichten dazu. Was man in claude.ai löscht, bleibt im Archiv.
- **Anhänge und Dateien:** Ein Dokument, dessen Text claude.ai ausgelesen hat, steht mit diesem Text als [Meta-Record](40-schema.md#session_meta) (`attachment`) im Archiv, maskiert wie `raw`; die Nachricht nennt es als `[attachment: NAME]`. Von hochgeladenen Dateien (Bilder) enthält der Export nur den Namen (`[file: NAME]`).
- **Projekte** ([#501](https://github.com/seletz/total-recall/issues/501)): siehe unten.
- **Nicht automatisch:** Den Export stößt man in claude.ai an, der Link kommt per Mail. `ingest --all` und die Hooks lesen Exporte nicht; jeder Export wird einmal mit `import` eingelesen.
- **Format:** Der Export ist nicht dokumentiert. `doctor --harness claude-ai` prüft die bisher importierten Exporte auf Felder und Inhaltstypen, die `import` nicht kennt (siehe [`doctor`](#doctor)).

**Projekte.** Ein Chat hat kein Arbeitsverzeichnis wie eine Session von Claude Code. Sein Projekt entsteht so:

1. **Zuordnungsdatei** (`--projects DATEI`): ein JSON-Objekt von der UUID eines Chats, der UUID eines Projekts in claude.ai oder dessen Namen auf einen Ordner (absolut oder mit `~/`). Der Ordner wird das Arbeitsverzeichnis des Chats; Git-Root und Projektname folgen daraus wie bei jeder Session. Es gilt die UUID des Chats vor der seines Projekts vor dessen Namen. Die Datei gilt für alle Chats der genannten Exporte, auch schon importierte: `import` liest die Exporte dann ganz (ohne Events doppelt anzulegen) und setzt das Verzeichnis neu (`projects: N chats assigned`).
2. **Projekt in claude.ai:** Nennt der Chat sein Projekt (`project_uuid` oder `project`, nicht jeder Export tut das), heißt es wie in `projects.json` des Exports. Ohne Ordner zählt der Chat unter `/claude.ai/<Projektname>`.
3. **Sonst** zählt der Chat unter `/claude.ai`.

`/claude.ai` und `/claude.ai/<Projektname>` sind keine Verzeichnisse, aber Pfade, die eine [`[[project]]`](20-konfiguration.md#project)-Definition jederzeit einem Projekt zuordnet, ohne neuen Import. Die UUID eines Chats steht in `sessions` (gekürzt) und `show` (`claude-ai:<uuid>`). Eine Zuordnungsdatei:

```json
{
  "5f3a91c2-0d4e-4b7a-9c1e-2a7b6c8d9e01": "~/src/wetterwarte",
  "Reiseplanung": "~/notizen/reisen"
}
```

Gegen den Export oben, dessen zweiter Chat zum Projekt „Reiseplanung“ in claude.ai gehört:

```text
$ total-recall import claude-ai ~/Downloads/data-2026-10-08.zip
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 6 new events, 1 meta records, 2 sessions touched (32ms)

$ total-recall sessions --harness claude-ai
START             DUR  ID        NAME                 REPO          BRANCH  HUMAN  AGENT
2026-10-07 21:00  1m   b81e07d4  Packliste            Reiseplanung          1      1
2026-10-07 20:00  5m   5f3a91c2  Wetterdaten glätten  claude.ai             1      2

$ total-recall import claude-ai --projects ~/projekte.json ~/Downloads/data-2026-10-08.zip
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 0 new events, 0 meta records, 2 sessions touched (24ms)
projects: 2 chats assigned

$ total-recall sessions --harness claude-ai
START             DUR  ID        NAME                 REPO         BRANCH  HUMAN  AGENT
2026-10-07 21:00  1m   b81e07d4  Packliste            reisen               1      1
2026-10-07 20:00  5m   5f3a91c2  Wetterdaten glätten  wetterwarte          1      2
```

Ohne Zuordnungsdatei tut `[[project]]` dasselbe für die Pfade unter `/claude.ai`:

```toml
[[project]]
name = "reisen"
match = ["~/notizen/reisen", "/claude.ai/Reiseplanung"]
```

`--reread` liest einen schon importierten Export ohne Zuordnungsdatei noch einmal (sonst ist er `unchanged`), etwa nach einem Update von `total-recall`.

Die Zuordnung, die Claude Desktop für Sessions von Cowork in der Cloud lokal hält (`remote-session-spaces.json`: Session und verbundener Ordner), hilft hier nicht: Ihre Session-IDs (`session_…`) sind andere als die UUIDs der Chats im Export.

In der TUI erscheinen die Chats wie jede Session: in der Suche, im Reiter stats (Harness `claude-ai`, Projekt wie oben) und mit ++enter++ als Session.

## `reindex` { #reindex }

Bestimmt abgeleitete Felder gespeicherter Events und Sessions neu, ohne die Transkripte zu lesen.

```sh
total-recall reindex --actors --dry-run   # zeigen, was sich ändern würde
total-recall reindex --actors             # anwenden
total-recall reindex --tool-input         # Pfad oder Befehl der Tool-Aufrufe von Crush
total-recall reindex --tenants            # Subagenten den Mandanten ihrer Eltern-Session geben
```

| Option | Bedeutung |
|---|---|
| `--actors` | den Actor jeder gespeicherten User-Nachricht mit den aktuellen Regeln neu bestimmen (eingebaute Regeln plus [`[harness.claude.actors]`](20-konfiguration.md#harnessclaudeactors)) und die Events aktualisieren, deren Actor sich ändert. Idempotent: ein zweiter Lauf mit denselben Regeln ändert nichts |
| `--tool-input` | den gespeicherten Argumenttext der Tool-Aufrufe neu bestimmen, siehe [`--tool-input`](#reindex-tool-input). Idempotent |
| `--tenants` | jedem Subagenten den Mandanten seiner Eltern-Session geben, siehe [`--tenants`](#reindex-tenants). Idempotent |
| `--dry-run` | nur zählen, nichts schreiben |

Ohne `--actors`, `--tool-input` und `--tenants` bricht der Befehl ab; mehrere zusammen laufen nacheinander.

`--actors` setzt außerdem [`input_kind`](40-schema.md#input_kind) der menschlichen Nachrichten neu (aus Text und `raw`) und lässt ihn bei Nachrichten weg, die nicht mehr `human` sind; die Ausgabe zählt gesetzte (`input kinds set`) und entfernte (`input kinds cleared`) Werte getrennt, jeweils nur, wenn die Zahl nicht 0 ist.

`--actors` erkennt auch Eingaben, die ein Koordinator mit einem Befehl in die Session eines Workers getippt hat (`herdr agent prompt`, `tmux send-keys`, `hc send`): Sie werden `automation`, wenn eine andere Session sie kurz vorher als Argument eines Tool-Aufrufs verschickt hat ([`prompt_window`, `prompt_commands`](20-konfiguration.md#harnessclaudeactors)). Dazu gehört die erste Eingabe eines Workers, den ein Koordinator gestartet und dessen Auftrag er aus einer Datei oder Variablen geschickt hat ([`spawn_commands`](20-konfiguration.md#harnessclaudeactors)). Die Zahl steht in der Ausgabe als `of them were typed in by another session`; sie ist ein Teil der geänderten Nachrichten.

Ausgabe auf der Kopie eines Archivs, das vor v1.13.0 eingelesen wurde (Nachrichten über `hc` noch als `human`):

```console
$ total-recall reindex --actors --dry-run
reindex --actors (dry run): 22140 user messages, 901 would change (human -> automation: 21, human -> peer: 880), 901 input kinds would be cleared, 2 of them would be typed in by another session, 35 undecided (no raw record) (2.365s)

$ total-recall reindex --actors
reindex --actors: 22140 user messages, 901 changed (human -> automation: 21, human -> peer: 880), 901 input kinds cleared, 2 of them were typed in by another session, 35 undecided (no raw record) (2.598s)
```

- Die Textregeln (Präfixe, Kopfzeilen eingefügter Blöcke) laufen über den gespeicherten Text; die Flags des Records (`origin.kind`, `isMeta`, geplante Prompts) kommen aus `raw`. Fehlt `raw` (`ingest.store_raw = false` oder Zeile größer als `ingest.raw_max_bytes`) und trifft keine Textregel, bleibt der Actor stehen; die Zahl steht als `undecided` in der Ausgabe.
- Typischer Anlass: ein Koordinator hat Aufträge in Sessions eingefügt, die als `human` gezählt wurden, siehe [Stundenzettel füllen](../how-to/45-stundenzettel.md#mehrere-agenten).

### Mandanten der Subagenten: `--tenants` { #reindex-tenants }

Seit v1.20.0 hat ein Subagent immer den [Mandanten](#tenant-subagents) seiner Eltern-Session. Archive von davor können Subagenten enthalten, die nach ihrem eigenen Verzeichnis zugeordnet sind; `--tenants` zieht sie nach. Es liest keine Konfiguration und wendet keine Regeln an: Sessions ohne Eltern-Session bleiben, wie sie sind, ebenso Zuordnungen von Hand, Subagenten einer gar nicht zugeordneten Session und Sessions, die ein zentrales Archiv von einem anderen Host bekam (dort läuft der Befehl auf dem Host). [`tenant recompute`](#tenant-recompute) erreicht dasselbe, wendet dabei aber auch die aktuellen Regeln auf alle Sessions an.

Auf einer Kopie des Demo-Archivs, in der die beiden Subagenten einer Session bei `acme` noch bei `globex` stehen:

```console
$ total-recall reindex --tenants --dry-run
reindex --tenants (dry run): 199 subagents, 2 would change, 0 manual left alone (1ms)
$ total-recall reindex --tenants
reindex --tenants: 199 subagents, 2 changed, 0 manual left alone (1ms)
```

`subagents` zählt die Subagenten, deren Eltern-Session im Archiv steht, `manual` davon die von Hand zugeordneten. In der TUI gibt es dafür keine Taste; die Zahlen nach dem Lauf zeigt die Seite [Tenants](30-tui.md#tenants).

### Argumente der Tool-Aufrufe: `--tool-input` { #reindex-tool-input }

Bis v1.18.0 speicherte der Crush-Adapter bei Tool-Aufrufen das JSON der Argumente, darum fand [`stats --tools --path`](#stats-tools) sie nicht. Jetzt speichert er wie die anderen Adapter Pfad oder Befehl. `--tool-input` zieht die schon archivierten Aufrufe nach, aus `raw`, ohne die Datenbanken von Crush zu lesen. Nötig ist das nur, wenn das Archiv Sessions von Crush enthält; [`[harness.crush]`](20-konfiguration.md#harness-crush) muss eingeschaltet sein. Claude Code, Cowork, OpenCode und Vibe speicherten schon Pfad oder Befehl.

```console
$ total-recall reindex --tool-input --dry-run
reindex --tool-input (dry run): 6 tool calls, 4 would change (7ms)

$ total-recall reindex --tool-input
reindex --tool-input: 6 tool calls, 4 changed (5ms)

$ total-recall stats --tools --path sensor/rain.go --since 2026-10-01
TOOL   COUNT
edit   1
view   1
total  2
```

`tool calls` zählt die geprüften Aufrufe von Crush. Fehlt `raw` (`ingest.store_raw = false` oder Zeile größer als `ingest.raw_max_bytes`), reicht der gespeicherte Text, solange er nicht gekürzt wurde; sonst bleibt er stehen und die Ausgabe nennt die Zahl als `undecided (no raw record)`. Danach findet auch die [Volltextsuche](#search) den Pfad statt des JSON; die übrigen Argumente, etwa `old_string`, stehen nur noch in `raw`.

In der TUI gibt es für `--tool-input` keine Aktion; die Wirkung zeigt sie in jeder Session von Crush, deren Tool-Aufrufe dann mit Pfad oder Befehl erscheinen.

**In der TUI (`--actors`):** Ansicht Config (Taste `4`), Seite actions, Zeile `reindex actors (dry run)` (läuft sofort) oder `reindex actors` (wartet auf `y`), ++enter++. Das Ergebnis steht unter der Liste ([TUI, Config](30-tui.md#config)).

![Config, Seite Actions: reindex actors (dry run) prüft die gespeicherten Nachrichten gegen die aktuellen Actor-Regeln und ändert nichts](../assets/screenshots/config-reindex-actors.png)

*Config, Seite actions: `reindex actors (dry run)` gegen das Demo-Archiv, das schon mit den aktuellen Regeln eingelesen ist*

## `status` { #status }

Zeigt den Zustand des Archivs.

```sh
total-recall status
total-recall status --json
total-recall status --all-errors        # alle Fehler des Logs, unabhängig vom Alter
total-recall status --errors 20         # bis zu 20 Fehlerzeilen statt 5
```

Ausgabe gegen das Demo-Archiv, gleich nach einem Backup:

```text
database                 /home/mara/.local/share/total-recall/archive.db
host                     host-a  archive de00000000000000000000000000a001
size                     11.2 MiB
page size                4096  (total-recall maintenance rebuilds with 16384 and saves space)
schema                   v17 (binary supports v17)
sessions                 955
events                   22054
sources                  947
raw                      1.7 MiB in 22054 events, compressed 4.2x (estimated from 2000 rows)
blobs                    25 blobs, 5.7 KiB (4.5 KiB stored): 20 attachments 3.8 KiB, 5 files 735 B
meta records             0.0 MiB in 25 records
memory                   12 files in 8 projects (1 deleted), 19 versions, 3.5 KiB (2.7 KiB stored)
last ingest (claude)     2026-11-02 10:00  (25d17h ago)
last ingest (claude-ai)  2026-11-02 10:00  (25d17h ago)
last ingest (cowork)     2026-11-02 10:00  (25d17h ago)
last ingest (crush)      2026-11-02 10:00  (25d17h ago)
last ingest (opencode)   2026-11-02 10:00  (25d17h ago)
last ingest (vibe)       2026-11-02 10:00  (25d17h ago)
last backup              /home/mara/Documents/total-recall/archive-2026-11-28.db.zst  (0s ago)
log                      /home/mara/.local/share/total-recall/total-recall.log

recent errors (last 24h, since 2026-11-27 03:55): none
```

**Host.** Die Zeile `host` nennt den konfigurierten Namen dieses Rechners ([`host`](20-konfiguration.md#host)) und die ID des Archivs ([`archive_meta`](40-schema.md#archive_meta)). Beides braucht das [Analyse-Tool](15-analyse.md), um die Archive mehrerer Hosts auseinanderzuhalten. Weicht das Archiv ab, steht der Unterschied dahinter: nach einer Änderung von `host` `archive …, recorded as <alter Name> until the next write`, vor der Migration auf Schema v11 `the archive records it after migrate`. In JSON sind es die Felder `host` (konfiguriert), `archive_host` (im Archiv, `null` solange nichts geschrieben hat) und `archive_id` (`null` vor v11).

**Pool.** Mit [`[backup] pool_dir`](20-konfiguration.md#pool_dir) zeigt die Zeile `pool` die Kopie dieses Hosts im Pool-Verzeichnis mit ihrem Alter (`pool  /srv/pool/total-recall/host-b/archive-2026-11-28.db.zst  (0s ago)`), vor dem ersten Backup `no copy yet: the next backup writes one`. Ohne Pool fehlt die Zeile. In JSON: `pool_dir`, `pool_copy` und `pool_copy_at`, `null` ohne Pool oder ohne Kopie:

```json
{
  "db": "/home/mara/.local/share/total-recall/archive.db",
  "host": "host-a",
  "archive_host": "host-a",
  "archive_id": "de00000000000000000000000000a001",
  "pool_dir": null,
  "pool_copy": null,
  "pool_copy_at": null,
  "db_size_bytes": 11694080,
  "page_size": 4096,
  "schema_version": 17,
```

**Letztes Backup.** `last backup` hat drei Zustände. Mit Backup steht der Pfad mit Alter da (`ok`). Ist das Verzeichnis lesbar und leer oder fehlt es, steht `none in <Verzeichnis>` (`none`). Kann `status` das Verzeichnis nicht lesen (jeder Fehler beim Lesen außer „nicht vorhanden“ zählt: `operation not permitted`, `permission denied`, Ein-/Ausgabefehler), etwa weil es unter `~/Documents` liegt und der aufrufenden App die macOS-Freigabe fehlt (`operation not permitted`), ist der Zustand `unknown`, und das sagt **nichts** über die Backups: Die Zeile nennt den Grund, darunter steht ein Hinweis (`hint:`). Der Hinweis hängt vom Verzeichnis ab: Nur wenn es unter macOS wirklich in `~/Documents`, `~/Desktop` oder `~/Downloads` liegt **und** der Fehler `operation not permitted` ist (so meldet macOS die Datenschutz-Sperre), nennt er die Freigabe und den betroffenen Ordner; sonst, auch bei `permission denied` in einem dieser Ordner (das sind gewöhnliche Dateirechte), heißt er „Dateirechte prüfen“. „Die Backups sind in Ordnung“ steht nur darin, wenn die Statusdatei (siehe unten) ein Backup der letzten 48 Stunden belegt. Die Abhilfe bei der Freigabe: der App (Terminal) unter Datenschutz & Sicherheit → Dateien und Ordner den Zugriff auf „Dokumente“ geben und **danach das Terminal bzw. die App neu starten**, denn laufende Prozesse behalten die alten Rechte; oder `[backup] dir` außerhalb von `~/Documents` legen. Die Zeit des letzten Backups kennt `status` trotzdem: Jedes Backup schreibt neben die Datenbank die kleine Statusdatei `<db>.backup.json` (Zeit, Datei, Größe), und `status` liest sie, wenn das Verzeichnis nicht lesbar ist (auch ein übersprungener Lauf von `backup --if-older` legt sie an, wenn sie fehlt). Ein lesbares Verzeichnis gilt immer mehr als die Statusdatei. Im JSON stehen dafür `last_backup_state` (`ok`, `none` oder `unknown`), bei `unknown` `last_backup_reason` (`no access: operation not permitted`) und `last_backup_hint`, sonst `null`; `last_backup` und `last_backup_at` bleiben wie bisher (bei `unknown` aus der Statusdatei oder `null`). Der Exit-Code ändert sich nicht.

**Fehler.** Gezeigt werden die `ERROR`-Zeilen des Logs aus den letzten 24 Stunden, mit Zeitstempel in lokaler Zeit und Alter. Das Fenster ist fest, damit die Ausgabe nicht davon abhängt, ob seither ein Hook gelaufen ist. Ältere Fehler erscheinen nur als Anzahl; `--all-errors` listet sie alle (ohne Begrenzung, sofern `--errors` nicht gesetzt ist). Zeilen über Transkripte, die beim Hook noch nicht existierten (`no such file or directory`), zählen nie als Fehler, auch nicht aus älteren Versionen, die den Fall noch als `ERROR` protokolliert haben.

`raw` zeigt die komprimierte Größe der Rohzeilen und die Events ohne; `blobs` die Zahl der gespeicherten Blobs ([Schema](40-schema.md#blobs)) mit ihrer Größe, wie geliefert, und in Klammern, wie sie im Archiv liegen (PDF und Text zstd-komprimiert; JSON `blobs`, `blob_bytes`, `blob_stored_bytes`); gibt es mehr als Bilder und Dokumente, folgt die Aufteilung mit der gespeicherten Größe je Art: `attachments` (Bilder und Dokumente der Events), `JSON values` (System-Prompts und Tool-Definitionen der Meta-Records), `files` (Sicherungskopien bearbeiteter Dateien), im JSON `blob_kinds` mit `attachments`, `json`, `files`, je `count`, `bytes`, `stored_bytes`. `schema` zeigt die Schema-Version der Datenbank und die, die das Programm kennt; ist die Datenbank älter, steht daneben `MIGRATION PENDING` mit der Anleitung (`total-recall backup`, dann [`total-recall migrate`](#migrate)), im JSON ist `migration_pending` dann `true`. Solange schreiben die Hooks nichts. `page size` ist die Seitengröße der Datei in Bytes; ist sie kleiner als 16384, steht daneben der Hinweis auf [`maintenance`](#maintenance), das die Datei mit größeren Seiten kompakter neu aufbaut. `raw` ist die Größe der gespeicherten Rohzeilen (`events.raw`, komprimiert, siehe [Schema](40-schema.md#raw)) und die Zahl der Events, die eine haben; der Faktor dahinter ist das Kompressionsverhältnis, geschätzt aus den Kopfdaten einer Stichprobe von Zeilen (nichts wird dafür entpackt); am Ende die Zahl der Events, deren Zeile wegen `ingest.raw_max_bytes` nicht gespeichert wurde. `meta records` ist die Zahl und komprimierte Größe der [Meta-Records](40-schema.md#session_meta) (`session_meta`). `memory` zählt das archivierte [Projekt-Gedächtnis](#memory): vorhandene Dateien, Projekte, gelöschte Dateien, alle Fassungen, die Größe der verschiedenen Inhalte und in Klammern, wie sie komprimiert im Archiv liegen (JSON `memory_projects`, `memory_files`, `memory_deleted`, `memory_versions`, `memory_bytes`, `memory_stored_bytes`; die Inhalte zählen auch bei `blobs` mit). Die JSON-Ausgabe enthält dieselben Werte (`schema_version`, `binary_schema_version`, `db_size_bytes`, `page_size`, `raw_rows`, `raw_bytes`, `raw_ratio`, `raw_truncated`, `meta_rows`, `meta_bytes`, `last_ingest`, `last_backup`, …). Die Fehler stehen in `recent_errors` als Objekte mit `at` (UTC, `null` ohne Zeitstempel) und `message`, dazu `errors_window` (`"24h"`, mit `--all-errors` `null`), `errors_since` (Beginn des Fensters, UTC), `recent_errors_total` (Anzahl im Fenster, auch über die Begrenzung hinaus) und `older_errors` (Anzahl davor).

**Live-Abgleich** (experimentell, [Agenten-Pool live abgleichen](../how-to/71-pool-live.md)). Auf einem Host zeigt je Ziel eine Zeile `push` den letzten erfolgreichen Push, den Rückstand und Fehlschläge; auf der Zentrale je Host eine Zeile `pool host` mit zuletzt gesehen, Lieferungen, Events, Konflikten und Uhrenabweichung:

```text
push                     https://central.example:8787  last 2026-12-01 15:09  (0s ago), no backlog
pool host                host-a  seen 0s ago, 8 deliveries, 15142 events, clock 0s
pool host                host-b  seen 0s ago, 4 deliveries, 6912 events, clock 0s
```

Im JSON `pushes` (je Ziel `target`, `last_push`, `last_attempt`, `failures`, `last_error`, `acked` mit dem bestätigten Stand und `backlog` mit `events`, `meta`, `memory`, `changed`), `pool_hosts` (je Host `host`, `first_seen`, `last_seen`, `last_delivery`, `deliveries`, `events`, `renamed`, `conflicts`, `clock_skew_ms`) und `sync_findings` (die Befunde, die [`doctor`](#doctor) meldet); ohne Live-Abgleich leere Listen. In der TUI zeigt die Config-Seite [pool](30-tui.md#pool) dasselbe.

## `sessions` { #sessions }

Listet Sessions, neueste zuerst. Subagent-Sessions sind ausgeblendet, außer mit `--subagents`. Ebenso Sessions ohne Events und ohne Startzeit (etwa wenn von einer Session nur ein Titel-Record gesehen wurde), außer mit `--all-sessions`.

```sh
total-recall sessions --since 2026-10-01 --until 2026-10-31
total-recall sessions --repo seletz/total-recall
total-recall sessions --name release --json
total-recall sessions --account kompass-solo          # Name aus [[account]], [accounts] oder Registry, ID oder ID-Präfix
total-recall sessions --account-group firma           # alle Logins einer Gruppe
total-recall sessions --tenant globex                 # nur ein Mandant
total-recall sessions --limit 10
```

```text
START             DUR    ID        NAME                        REPO                 BRANCH      HUMAN  AGENT
2026-10-31 19:38  2h59m  9a1b2c3d  Release-Pipeline aufsetzen  seletz/total-recall  develop     14     212
2026-10-31 09:05  45m    4e5f6a7b  Backup-Retention prüfen     seletz/total-recall  feature/bk  6      58
```

| Option | Bedeutung |
|---|---|
| `--since`, `--until` | Sessions, die im Zeitraum aktiv waren |
| `--repo TEXT` | Teilstring von Remote-URL, Git-Root oder Arbeitsverzeichnis |
| `--harness NAME` | z.B. `claude` |
| `--host H` | nur Sessions dieses Hosts eines Pools: in einem [zentralen Archiv](../how-to/71-pool-live.md) der Host, von dem die Session kam; eine hier eingelesene Session gehört zum Host des Archivs ([`host`](20-konfiguration.md#host)). Braucht Schema v13 |
| `--name TEXT` | Teilstring des Namens (eigener Titel, KI-Titel oder Agent-Name) |
| `--account A` | Sessions dieses Logins (Account in einer Organisation): ein Name aus [`[[account]]`](20-konfiguration.md#account), [`[accounts]`](20-konfiguration.md#accounts) oder der [Registry](20-konfiguration.md#account-registry), `<account_id>/<organization_id>`, die Account-ID oder ein Präfix davon. Ein Name gilt für alle Logins, die er benennt (ein Account-Name für alle Organisationen des Accounts) |
| `--account-group G` | Sessions aller Logins dieser Gruppe ([`group`](20-konfiguration.md#account) in `[[account]]` oder der Registry). Eine Gruppe, die nirgends konfiguriert ist, ist ein `usage`-Fehler mit den bekannten Gruppen; mit `--account` müssen beide Filter passen |
| `--tenant NAME` | nur Sessions dieses [Mandanten](#tenant) (genauer Name; seit v1.17.0, Schema v16) |
| `--project P` | nur dieses Projekt: der Name wie bei [`stats --by project`](#stats-period), sonst ein Teil von Name, Pfad oder Remote-URL |
| `--has-attachment[=ART]` | nur Sessions mit einem Anhang (Bild oder Dokument, [Anhänge](#anhaenge-finden)); `ART` ist `any` (Default), `image` oder `document` und folgt mit `=`: `--has-attachment=image` |
| `--actor A` | mit `--has-attachment`: wessen Event den Anhang trägt (`human` für das, was der Mensch eingefügt hat, `tool` für Screenshots aus Tool-Ergebnissen); ohne `--has-attachment` ein `usage`-Fehler |
| `--limit N` | höchstens N Zeilen (0 = alle, Default) |
| `--subagents` | Subagent-Sessions mit anzeigen |
| `--all-sessions` | auch leere Sessions (keine Events, keine Startzeit) anzeigen |

Mit `--has-attachment` kommt die Spalte `ATTACHMENTS` dazu, in JSON hat jede Session (auch ohne den Filter) `attachment_count`: die Zahl ihrer Anhänge, mit dem Filter die der Art und des Actors. Der Filter gilt für die Session als Ganzes: `--since`/`--until` wählen die Sessions wie sonst, nicht die Events mit Anhang, und `attachment_count` zählt über die **ganze Session**, nicht nur über das Zeitfenster. Es sind die Zeilen von `event_blobs` der Session, ein Paar aus Text- und Bild-Event zählt also nicht doppelt.

Spalten: `ID` ist ein Präfix der nativen Session-ID, das `show` versteht. `NAME` ist der eigene Titel (`/rename`), sonst der von Claude Code erzeugte Titel, sonst der Agent-Name. `REPO` ist `owner/repo` der Remote-URL, sonst der Ordnername. `HUMAN`/`AGENT` zählen Events nach Actor. `DUR` ist Ende minus Start, inklusive Pausen.

Die JSON-Ausgabe hat zusätzlich je Session `continued_in` (die Session, in der diese fortgesetzt wurde, volle ID; sie muss nicht archiviert sein), `continued_from` (die Session, die in dieser fortgesetzt wurde), `account_id` und `organization_id` (Account und Organisation, auf denen die Session lief; Claude Code schreibt sie seit 2.1.317) sowie `account` (der Name des Logins aus der Konfiguration: das Paar, sonst der Account, sonst die Organisation), `organization` (der Name der Organisation allein) und `account_group` (die Gruppe des Logins). Alle acht sind `null`, wenn nichts bekannt ist. Subagent-Sessions haben kein `session-owner`-Record: `account_id` und `organization_id` sind bei ihnen `null`, `account`, `organization` und `account_group` kommen von der Eltern-Session (seit v1.8.0), ebenso die Filter `--account` und `--account-group`. Die Textliste zeigt die Spalte `ACCOUNT`, sobald ein Login der Liste einen Namen hat. Eine fortgesetzte Session ist eine neue Session mit eigener ID; der Verlauf einer Arbeit über mehrere Sessions folgt der Kette `continued_in`.

Seit v1.17.0 hat jede Session in JSON auch ihren [Mandanten](#tenant): `tenant` (Name), `tenant_source` (`rule`, `account` oder `manual`), `review_reason` (`ambiguous` oder `no_match`, wenn sie auf der Prüfliste steht) und `review_candidates` (bei `ambiguous` die Mandanten der passenden Regeln, sonst `[]`); ohne Zuordnung sind die drei ersten `null`. Die Textliste zeigt die Spalte `TENANT` (Mandant oder `(review)`), sobald eine Session der Liste zugeordnet ist (Demo-Archiv):

```text
START             DUR  ID        NAME                            REPO              BRANCH  HUMAN  AGENT  ACCOUNT       TENANT
2026-10-30 21:00  2m   c4a1c003  Grafana-Panel für Niederschlag  mara/wetterwarte          1      3                    globex
2026-10-29 21:20  10m  c4a1b002  CSV-Export der Messwerte        mara/wetterwarte          2      4                    globex
2026-10-28 17:26  32m  7d1e02cd  Zeitzone im Chart               mara/wetterwarte  main    3      6      kompass-solo  globex
```

## `show` { #show }

Zeigt den Verlauf einer Session: deine Anfragen und die Antworten des Agenten.

```sh
total-recall show 9a1b2c3d                      # Präfix aus `sessions`
total-recall show claude:9a1b2c3d-…             # volle ID
total-recall show 9a1b2c3d --all                # inklusive Tool-Aufrufe, Ergebnisse, Automatik
total-recall show 9a1b2c3d --json
total-recall show 9a1b2c3d --since 2026-10-31T20:00 --until 2026-10-31T21:00   # Zeitfenster, lokale Zeit
total-recall show 9a1b2c3d --limit 50 --offset 100                             # blättern
total-recall show 9a1b2c3d --from-event claude:7c0d…#0 --limit 20              # ab einem Treffer aus `search`
```

```text
Release-Pipeline aufsetzen
claude:9a1b2c3d-0000-4000-8000-000000000000
time            2026-10-31 19:38 – 2026-10-31 22:37  (2h59m)
repo            https://github.com/seletz/total-recall
branch          develop
cwd             /Users/me/develop/total-recall
continued from  claude:4e5f6a7b-0000-4000-8000-000000000000
account         work (aaaaaaaa-0000-4000-8000-000000000001)
organization    cccccccc-0000-4000-8000-00000000000c

── 2026-10-31 19:38:02  human (typed)
Bitte richte goreleaser mit einem Homebrew-Cask ein.

── 2026-10-31 19:41:15  agent
Erledigt: .goreleaser.yml angelegt, Cask im Tap konfiguriert.

── 2026-10-31 19:52:40  human (pasted)
[image image/png 84.3 KiB]
   attachment 3b7c2e1f0a9d8c7b6a5f4e3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b  image/png  84.3 KiB
```

| Option | Bedeutung |
|---|---|
| `--all` | auch Tool-Aufrufe und -Ergebnisse, Automatik, System- und Meta-Events |
| `--since T` / `--until T` | nur Events in diesem Zeitfenster; Formate und Semantik wie bei `search`: `YYYY-MM-DD`, `YYYY-MM-DDTHH:MM`, `YYYY-MM-DD HH:MM` oder RFC 3339, lokale Zeit gemäß `timezone`; ein reines Datum bei `--until` schließt den ganzen Tag ein |
| `--limit N` | höchstens N Events (0 = alle, Default) |
| `--offset N` | die ersten N Events des Fensters überspringen (Blättern mit `--limit`) |
| `--from-event ID` | ab diesem Event (einschließlich), z. B. `event_id` eines Treffers aus `search` |

Bei menschlichen Eingaben steht hinter `human` in Klammern, wie sie ankamen: `typed`, `pasted`, `bash` oder `remote` ([Schema](40-schema.md#input_kind)); ist das nicht bekannt, steht nur `human`. Ein eingefügtes Bild oder Dokument (Platzhalter wie `[Image #2]`) ist `pasted`; Diktat ins Eingabefeld ist `typed`, weil der Harness es nicht vom Tippen unterscheidet. Im JSON hat jedes Event das Feld `input_kind` (String oder `null`, seit v1.6.0).

Die Session kann über die volle ID (`claude:<uuid>`), die native ID oder ein eindeutiges Präfix davon angegeben werden. Ohne `--all` zeigt `show` nur Nachrichten von Mensch, Agent und anderen Agenten (`peer`).

Der Kopf nennt, was bekannt ist: bei Subagent-Sessions `parent`, bei Fortsetzungen `continued from` (die Session, die hier fortgesetzt wurde) und `continued in` (die Session, in der es weiterging), dazu `account`, `organization` und `account group` mit den Namen aus der [Konfiguration](20-konfiguration.md#accounts), sofern welche konfiguriert sind (`account` nennt den Namen des Logins, also des Paars aus Account und Organisation). Bei einer Subagent-Session steht hinter dem Account der Hinweis `(from the parent session)`: sie hat kein eigenes `session-owner`-Record und übernimmt das Login der Eltern-Session. Die JSON-Ausgabe hat dieselben Felder wie `sessions --json`.

**Kosten und Tokens einer Crush-Session** ([#446](https://github.com/seletz/total-recall/issues/446)). [Crush](../how-to/25-crush-anbinden.md#kosten-und-tokens) speichert keine Tokens je Nachricht, nur drei Zahlen je Session. `show` zeigt sie im Kopf, jeweils mit ihrer Bedeutung: `cost` ist die **Summe der Session** (Crush addiert die Kosten jedes Schritts), `context` und `last output` sind die **Werte des letzten Schritts** (Crush überschreibt sie bei jedem Schritt; `context` ist die Eingabe dieses Schritts einschließlich Cache, also wie voll das Kontextfenster war). Summen der Tokens gibt es nicht. Demo-Archiv:

```text
Regensensor kalibrieren
crush:c4a1a001-0001-4000-8000-000000000001
time         2026-10-27 20:10 – 2026-10-27 20:19  (9m)
repo         https://git.invalid/mara/wetterwarte
branch       
cwd          /home/mara/src/wetterwarte
cost         $0.21  (sum of the session, Crush)
context      48200 tokens  (last step, Crush)
last output  5310 tokens  (last step, Crush)
```

Im JSON steht dasselbe im Feld `session_usage` (immer vorhanden, `null` bei Sessions anderer Harnesses): `harness`, `cost`, `cost_scope` (`"session"`), `context_tokens`, `last_output_tokens` und `tokens_scope` (`"last_step"`). Die Zahlen stammen aus dem neuesten Meta-Record `session` der Session. Die Events einer Crush-Session haben `tokens_in` und `tokens_out` `null`: unbekannt, nicht 0 (wie jedes Event ohne Token-Angabe, etwa die Eingaben des Menschen).

```json
"session_usage": {"harness": "crush", "cost": 0.21, "cost_scope": "session", "context_tokens": 48200, "last_output_tokens": 5310, "input_tokens": null, "cached_input_tokens": null, "output_tokens": null, "tokens_scope": "last_step"}
```

**Tokens einer Vibe-Session** ([#574](https://github.com/seletz/total-recall/issues/574)). [Vibe](20-konfiguration.md#harness-vibe) speichert ebenfalls keine Tokens je Nachricht, aber echte **Summen der Session**; `show` druckt sie in einer Zeile, der Session-Kopf der [TUI](30-tui.md) ebenso. Die Eingabe enthält den Teil aus dem Cache. Kosten speichert Vibe nicht.

```text
tokens  1200 input (1000 cached), 80 output  (sum of the session, Vibe)
```

Im JSON sind dann `input_tokens`, `cached_input_tokens` und `output_tokens` gesetzt und `tokens_scope` ist `"session"`; `cost`, `cost_scope`, `context_tokens` und `last_output_tokens` sind `null`:

```json
"session_usage": {"harness": "vibe", "cost": null, "cost_scope": null, "context_tokens": null, "last_output_tokens": null, "input_tokens": 1200, "cached_input_tokens": 1000, "output_tokens": 80, "tokens_scope": "session"}
```

**Herkunft eines Forks** ([#576](https://github.com/seletz/total-recall/issues/576)). Eine Session von [Vibe](20-konfiguration.md#harness-vibe), die mit `/branch` oder einem Rewind in eine neue Session entstanden ist, nennt im Kopf die Session, von der sie abzweigt, als `forked from`; der Session-Kopf der [TUI](30-tui.md) ebenso. Die übernommenen Nachrichten stehen nur in der Ursprungs-Session. Im JSON ist es das Feld `forked_from` neben `session` (immer vorhanden, sonst `null`):

```text
forked from  vibe:0c0a5500-0000-4000-8000-00000000a001
```

Bilder und Dokumente, die in der Session eingefügt oder von Tools geliefert wurden, erscheinen als Event mit Platzhalter (`[image image/png 84.3 KiB]`) und darunter je Anhang eine Zeile `attachment` mit Hash, Medientyp und Größe; [`blob HASH --out DATEI`](#blob) schreibt die Datei. Im JSON hat jedes Event `attachments` (immer vorhanden, `[]` ohne) mit `sha256`, `media_type`, `bytes` und `position`. Anhänge in Tool-Ergebnissen sind nur mit `--all` zu sehen.

Die Filter wirken in dieser Reihenfolge: erst `--all`, dann das Zeitfenster und `--from-event`, dann `--offset` und `--limit`. Ohne Grenzen bleibt die Ausgabe vollständig; bei mehr als 2000 Events steht ein Hinweis auf stderr, wie sich die Ausgabe begrenzen lässt. Mit `--from-event` und einem Event, das ohne `--all` nicht sichtbar ist (etwa ein Tool-Ergebnis), beginnt die Ausgabe bei der nächsten Nachricht. Ein leeres Fenster liefert mit `--json` eine leere Liste `"events": []`.

## `blob` { #blob }

Gibt ein Bild oder Dokument aus dem Archiv aus ([Schema](40-schema.md#blobs)), oder einen ausgelagerten Wert eines [Meta-Records](40-schema.md#session_meta) wie den System-Prompt einer Runde (JSON) eine Sicherungskopie einer bearbeiteten Datei (Datei-Historie, Text maskiert) oder eine Fassung einer Gedächtnis-Datei (Markdown, den Hash nennt [`memory`](#memory)). Den Hash nennt [`show`](#show) in der Zeile `attachment` bzw. unter `attachments` im JSON, bei Meta-Records steht er als `blob:sha256:<hex>` in `raw`; ein eindeutiges Präfix genügt.

```sh
total-recall blob 3b7c2e1f --out screenshot.png      # in eine Datei
total-recall blob 3b7c2e1f | open -f -a Preview      # in eine Pipe
total-recall blob 3b7c2e1f --json                    # nur Metadaten
```

```text
wrote screenshot.png (image/png, 84.3 KiB)
```

| Option | Bedeutung |
|---|---|
| `--out DATEI` | die Daten in diese Datei schreiben (wird überschrieben) statt nach stdout |
| `--format`, `--json` | wie bei den [lesenden Befehlen](#ausgabe); mit `--json` werden nur die Metadaten ausgegeben: `sha256`, `media_type`, `bytes` (wie geliefert), `stored_bytes` (im Archiv), `events` (IDs der Events, deren Zeile den Anhang trägt), `meta_records` (IDs der Meta-Records, die ihn tragen), `memory` (Gedächtnis-Dateien mit diesem Inhalt: `project`, `project_key`, `harness`, `path`, `ts` der ersten Fassung), `out` (die geschriebene Datei, sonst `null`). Mit `--out` wird die Datei trotzdem geschrieben |

Ohne `--out` gehen die Bytes nach stdout, Binärdaten aber nur in eine Pipe oder Datei: Auf ein Terminal schreibt der Befehl sie nicht (`usage`-Fehler mit Hinweis auf `--out`); Text und JSON schon. Ein unbekannter Hash ist `not_found`, ein Präfix, das auf mehrere Anhänge passt, `ambiguous`. Die Daten kommen so zurück, wie sie im Transkript standen (PDF und Text werden entpackt). Der Hash ist der SHA-256 der Daten; `shasum -a 256 screenshot.png` prüft ihn.

## `memory` { #memory }

Zeigt das Projekt-Gedächtnis der Harness, wie es im Archiv liegt. Claude Code führt je Projekt Notizen als Markdown-Dateien (`~/.claude/projects/<projekt>/memory/*.md` mit dem Index `MEMORY.md`), die der Agent laufend schreibt, ändert und löscht. Sie stehen nicht in den Transkripten; `ingest --all` und jeder Hook archivieren sie **versioniert**: eine neue Fassung, wenn sich der Inhalt ändert, ein eigener Eintrag, wenn eine Datei verschwindet. Der Inhalt wird vorher [maskiert](../explanation/datenschutz.md#gedaechtnis). Frühere Stände gibt es ab dem ersten Lauf mit v1.4.0; was vorher geändert oder gelöscht wurde, ist nicht im Archiv. Ein Konto mit eigenem Konfigurationsordner (`CLAUDE_CONFIG_DIR`) hat einen eigenen projects-Ordner und darin ein eigenes Gedächtnis; liest total-recall mehrere Ordner ([`projects_dirs`](20-konfiguration.md#projects_dirs)), sind es für dasselbe Projekt zwei Gedächtnisse, und Tabelle und Reiter nennen das Konto in Klammern: `kompass (.claude)` und `kompass (arbeit)` im Demo-Archiv (der Name des Ordners, der den projects-Ordner enthält). Siehe [Mehrere Konten mit eigenen Ordnern](../how-to/21-mehrere-konten.md).

```sh
total-recall memory                                # alle Dateien aller Projekte, wie sie jetzt sind
total-recall memory --project kompass              # nur ein Projekt
total-recall memory --at 2026-10-01                # wie sie am Ende dieses Tages waren
total-recall memory --tenant globex                 # nur das Gedächtnis eines Mandanten
total-recall memory --deleted                      # gelöschte Dateien mit anzeigen
total-recall memory --history MEMORY.md --project "kompass (.claude)"   # alle Fassungen einer Datei
total-recall memory --timeline                     # alle Änderungen aller Dateien, neueste zuerst
total-recall memory --grep "release workflow"      # Volltextsuche im aktuellen Inhalt
total-recall blob 5e0c9a41d2b7                     # Inhalt einer Fassung
```

```text
PROJECT                    PATH                                   FILE                CHANGED           SIZE   VERSIONS  TENANT
-home-mara-src-archiv-alt  (path unknown)                         MEMORY.md           2026-08-18 14:10  84 B   1         (review)
fahrtenbuch                /home/mara/src/fahrtenbuch             MEMORY.md           2026-09-09 20:15  101 B  1         privat
fahrtenbuch                /home/mara/src/fahrtenbuch             MEMORY.md           2026-08-04 09:25  65 B   1         privat
kompass (.claude)          /home/mara/src/kompass                 MEMORY.md           2026-10-31 22:40  177 B  4         acme
kompass (.claude)          /home/mara/src/kompass                 conventions.md      2026-10-28 09:30  308 B  1         acme
kompass (.claude)          /home/mara/src/kompass                 release-process.md  2026-10-31 22:35  695 B  3         acme
kompass (arbeit)           /home/mara/src/kompass                 MEMORY.md           2026-11-01 17:05  70 B   1         acme
kompass (arbeit)           /home/mara/src/kompass                 review.md           2026-11-01 17:00  238 B  1         acme
kompass                    /home/mara/src/kompass__worktrees/gpx  MEMORY.md           2026-10-30 11:20  85 B   1         acme
wetterwarte                /home/mara/src/wetterwarte             MEMORY.md           2026-10-14 18:05  155 B  1         globex
wetterwarte                /home/mara/src/wetterwarte             about-mara.md       2026-10-10 19:30  224 B  1         globex
wetterwarte                /home/mara/src/wetterwarte             sensors.md          2026-10-14 18:00  323 B  1         globex
```

**Mandant.** Seit v1.20.0 gehört das Gedächtnis eines Projekts zu einem [Mandanten](20-konfiguration.md#tenant), nach denselben Regeln wie die Sessions: Es zählt die Regel für Verzeichnis, Repository oder Remote-URL, sonst der `tenant` des Logins, unter dem die Sessions des Projekts liefen. Hat das Projekt [keine Session](20-konfiguration.md#tenant-memory), gilt für die Regeln das Verzeichnis, das sein Schlüssel nennt. Die Spalte `TENANT` erscheint, sobald ein gezeigtes Projekt zugeordnet ist; `(review)` heißt, dass die Regeln keinen eindeutigen Mandanten ergeben (im Demo-Archiv das Projekt, dessen Verzeichnis niemand kennt). In JSON stehen wie bei den Sessions `tenant`, `tenant_source` (`rule` oder `account`), `review_reason` und `review_candidates`, in allen vier Formen des Befehls. Nur ein Mandant:

```sh
total-recall memory --tenant globex
```

```text
PROJECT      PATH                        FILE        CHANGED           SIZE   VERSIONS  TENANT
wetterwarte  /home/mara/src/wetterwarte  MEMORY.md   2026-10-14 18:05  155 B  1         globex
wetterwarte  /home/mara/src/wetterwarte  about-mara.md2026-10-10 19:30  224 B  1         globex
wetterwarte  /home/mara/src/wetterwarte  sensors.md  2026-10-14 18:00  323 B  1         globex
```

Von Hand lässt sich das Gedächtnis nicht zuordnen; `tenant set` wirkt nur auf Sessions. In der TUI ist es die Spalte und der Filter `tenant:` im [Reiter `5 memory`](30-tui.md#mandanten) (`T` oder ein Klick darauf):

![Reiter memory, gefiltert auf den Mandanten globex: nur dessen Projekte, die Spalte vor der Zahl der Dateien nennt den Mandanten](../assets/screenshots/memory-tab-tenant.png)

*Reiter `5 memory` mit Mandanten-Filter (`T` oder Klick auf `tenant:`): dieselben Dateien wie `total-recall memory --tenant globex`*

Die Zeitleiste und der Verlauf einer Datei (Demo-Archiv):

```sh
total-recall memory --timeline | head -5
total-recall memory --history MEMORY.md --project "kompass (.claude)"
```

```text
CHANGED           KIND     PROJECT                    FILE                BYTES
2026-11-01 17:05  added    kompass (arbeit)           MEMORY.md           +70
2026-11-01 17:00  added    kompass (arbeit)           review.md           +238
2026-10-31 22:40  changed  kompass (.claude)          MEMORY.md           +47
2026-10-31 22:35  changed  kompass (.claude)          release-process.md  +333
CHANGED           OBSERVED          SIZE   SHA256        PROJECT            FILE
2026-10-12 21:50  2026-10-12 22:00  68 B   14d4af6cd6e4  kompass (.claude)  MEMORY.md
2026-10-15 17:58  2026-10-15 18:00  140 B  41a759c47d98  kompass (.claude)  MEMORY.md
2026-10-28 09:35  2026-10-28 10:00  130 B  25659949b520  kompass (.claude)  MEMORY.md
2026-10-31 22:40  2026-11-02 10:00  177 B  91a028d70acc  kompass (.claude)  MEMORY.md
```

Mit `--project kompass` allein ist der Verlauf nicht eindeutig: Das Repository hat ein Gedächtnis in den projects-Ordnern zweier Konten, sein Worktree `gpx` heißt ebenfalls kompass, und alle drei haben ein `MEMORY.md`. Auch der Pfad `/home/mara/src/kompass` trifft noch zwei. Der Fehler nennt die Projekte so, dass jede Angabe genau eines wählt: mit dem Konto wie in der Tabelle, sonst mit dem Pfad in Klammern:

```console
$ total-recall memory --history MEMORY.md --project kompass
total-recall: "MEMORY.md" is in the memory of 3 projects: kompass (.claude), kompass (arbeit), kompass (/home/mara/src/kompass__worktrees/gpx); choose one with --project and a label as listed (the name alone, or the path or key in parentheses)
```

| Option | Bedeutung |
|---|---|
| `--project P` | nur Projekte, deren Name, Pfad oder Schlüssel der Harness `P` ist; ohne genauen Treffer die, die `P` enthalten. Ein genauer Treffer auf Pfad oder Schlüssel geht vor: `/home/mara/src/kompass` wählt nur das Repository, nicht auch seine Worktrees, die dasselbe Git-Root und denselben Namen haben. Hat ein Projekt Gedächtnis in mehreren projects-Ordnern, wählt die Angabe aus der Tabelle mit dem Konto (`"kompass (arbeit)"`) oder das Gedächtnis-Verzeichnis (`/home/mara/.claude-accounts/arbeit/projects/-home-mara-src-kompass`, mit oder ohne `/memory`) genau eines. Der Name ist derselbe wie bei [`stats --by project`](#stats-period) (Definitionen `[[project]]` zuerst); ein Projekt, dessen Verzeichnis unbekannt ist, heißt wie der Schlüssel der Harness (bei Claude Code der Verzeichnisname, etwa `-Users-me-src-kompass`). Kein Treffer ist `not_found` |
| `--tenant NAME` | nur das Gedächtnis dieses [Mandanten](#tenant) (genauer Name; seit v1.20.0, Schema v18), auch mit `--history`, `--timeline` und `--grep`; mit `--project` zusammen, was auf beides passt. Kein Gedächtnis dieses Mandanten ist kein Fehler, die Ausgabe ist leer. Ein Archiv vor Schema v18 ist ein `db`-Fehler mit dem Hinweis auf `migrate`, nie eine ungefilterte Liste |
| `--at ZEIT` | der Stand zu dieser Zeit (lokale Zeit, `YYYY-MM-DD` meint das Ende des Tages, sonst `YYYY-MM-DDTHH:MM`): je Datei die letzte Fassung bis dahin |
| `--deleted` | gelöschte Dateien mit anzeigen (`SIZE` `deleted`, JSON `deleted: true`, `sha256: null`) |
| `--history DATEI` | alle Fassungen einer Datei, älteste zuerst, Löschungen eingeschlossen; `DATEI` ist der Pfad im Gedächtnis-Verzeichnis. Liegt die Datei in mehreren der gewählten Projekte (`MEMORY.md` fast immer), ist das ein `ambiguous`-Fehler, der die Projekte nennt; teilen sich mehrere einen Namen, mit dem Pfad in Klammern, teilen sie auch den Pfad (zwei Harnesses in einem Ordner), mit dem Schlüssel der Harness; liegt dasselbe Projekt in mehreren projects-Ordnern, mit dem Konto wie in der Tabelle (`kompass (arbeit)`). Mit `--project` wählt die Angabe mit dem Konto als Ganzes genau ein Projekt, sonst der Name allein oder was in Klammern steht. Mit `--at` nur die Fassungen bis dahin |
| `--timeline` | jede Änderung jeder Datei in einem Aufruf, neueste zuerst, wie die Zeitleiste der TUI (dieselbe Funktion `memview.Timeline`): `added` (erste Fassung oder wieder da nach einer Löschung), `changed`, `deleted`, dazu die Größenänderung. Mit `--at` nur bis dahin, mit `--project` nur diese Projekte. Geht nicht zusammen mit `--history`, `--grep` und `--deleted` (Löschungen sind immer dabei) |
| `--grep WÖRTER` | Volltextsuche (FTS5) im aktuellen Inhalt der vorhandenen Dateien, beste Treffer zuerst, mit Textausschnitt; alle Wörter müssen vorkommen. Ein eigener Index, getrennt von dem der Events; dieselbe Suche ist [`search --type memory`](#search) |
| `--raw`, `--limit N` | mit `--grep`: Anfrage unverändert an FTS5 wie bei `search --raw`; höchstens N Treffer (0 = alle) |
| `--format`, `--json` | wie bei den [lesenden Befehlen](#ausgabe) |

**In der TUI.** Die Liste der Projekte mit Gedächtnis, die der Aufruf ohne Option zeigt, ist der Reiter **`5 memory`** (`total-recall tui memory` startet dort): je Verzeichnis Name (mit dem Konto in Klammern, wenn das Projekt in mehreren projects-Ordnern ein Gedächtnis hat), Pfad, Harness, Zahl der Dateien (und gelöschten) und letzte Änderung; ++enter++ oder ein zweiter Klick öffnet den [Memory-Viewer](30-tui.md#memory) des Projekts, ohne Suche. Aus einer Session führt `M` zum Gedächtnis ihres Projekts, bei mehreren Konten zu dem im projects-Ordner, in dem ihr Transkript liegt. Die Spalte `PATH` ist dieselbe wie im Reiter (Arbeitsverzeichnis oder Repository einer Session, `~` für das Home-Verzeichnis) und unterscheidet zwei Verzeichnisse desselben Projekts; in `--json` heißt das Feld `project_path`. **Der Pfad wird nie geraten:** Hat ein Projekt keine Session im Archiv, kennt nur der Schlüssel der Harness das Verzeichnis, und der ist verlustbehaftet (Claude Code schreibt jedes Zeichen außer Buchstaben und Ziffern als `-`; aus `mein-projekt/web-app` wird `mein-projekt-web-app`). `total-recall` setzt den Pfad daraus nur zusammen, wenn er auf diesem Rechner als Verzeichnis existiert und der einzige ist, der zum Schlüssel passt (`project_path_source` `key`); sonst steht `(path unknown)`, `project_path` ist `null` (`project_path_source` `unknown`) und der Name ist der Schlüssel, im Demo-Archiv das Projekt `-home-mara-src-archiv-alt` ohne Session. Gedächtnis auf einem anderen Rechner als dem, der es erzeugt hat, hat deshalb oft keinen Pfad. Die Ausgabe von `total-recall memory` gegen das Demo-Archiv:

```text
PROJECT                    PATH                                   FILE                CHANGED           SIZE   VERSIONS  TENANT
-home-mara-src-archiv-alt  (path unknown)                         MEMORY.md           2026-08-18 14:10  84 B   1         (review)
fahrtenbuch                /home/mara/src/fahrtenbuch             MEMORY.md           2026-09-09 20:15  101 B  1         privat
fahrtenbuch                /home/mara/src/fahrtenbuch             MEMORY.md           2026-08-04 09:25  65 B   1         privat
kompass (.claude)          /home/mara/src/kompass                 MEMORY.md           2026-10-31 22:40  177 B  4         acme
kompass (.claude)          /home/mara/src/kompass                 conventions.md      2026-10-28 09:30  308 B  1         acme
kompass (.claude)          /home/mara/src/kompass                 release-process.md  2026-10-31 22:35  695 B  3         acme
kompass (arbeit)           /home/mara/src/kompass                 MEMORY.md           2026-11-01 17:05  70 B   1         acme
kompass (arbeit)           /home/mara/src/kompass                 review.md           2026-11-01 17:00  238 B  1         acme
kompass                    /home/mara/src/kompass__worktrees/gpx  MEMORY.md           2026-10-30 11:20  85 B   1         acme
wetterwarte                /home/mara/src/wetterwarte             MEMORY.md           2026-10-14 18:05  155 B  1         globex
wetterwarte                /home/mara/src/wetterwarte             about-mara.md       2026-10-10 19:30  224 B  1         globex
wetterwarte                /home/mara/src/wetterwarte             sensors.md          2026-10-14 18:00  323 B  1         globex
```

![Reiter memory: die Projekte des Demo-Archivs mit Pfad, Harness, Zahl der Dateien und letzter Änderung; `kompass` steht dreimal, das Konto in Klammern und der Pfad unterscheiden die Zeilen](../assets/screenshots/memory-tab.png)

*Reiter `5 memory`: die Projekte mit Gedächtnis, wie `total-recall memory` sie zählt*

![Das Gedächtnis von kompass im projects-Ordner des zweiten Kontos arbeit: eigene Dateien, der Kopf nennt das Konto in Klammern](../assets/screenshots/memory-tab-account.png)

*`kompass (arbeit)` im Reiter mit ++enter++ geöffnet: das Gedächtnis desselben Projekts im projects-Ordner des zweiten Kontos, mit eigenen Dateien; `total-recall memory --project "kompass (arbeit)"` zeigt dieselben*

`--timeline` ist die Zeitleiste der [Memory-Ansicht](30-tui.md#memory): im Reiter `5 memory` ein Projekt mit ++enter++ öffnen (oder in der Suche (`1`) den Typ `memory` mit `m` einschalten, einen Treffer mit ++enter++ öffnen), im Viewer `t`. Eine Zeile je Änderung, neueste oben, mit `+` (`added`), `~` (`changed`) oder `✗` (`deleted`), Pfad und Größenänderung (`delta_bytes`); rechts der Diff der markierten Änderung, ++enter++ oder ein zweiter Klick öffnet den Verlauf der Datei. Die TUI zeigt die Zeitleiste je Projekt, die CLI ohne `--project` alle Projekte in einem Aufruf.

![Suche mit eingeschaltetem Typ `memory`: die Treffer des Projekt-Gedächtnisses, ++enter++ öffnet den Viewer](../assets/screenshots/search-memory.png)

*Suche mit eingeschaltetem Typ `memory`: die Treffer des Projekt-Gedächtnisses, ++enter++ öffnet den Viewer*

![Der Treffer des Typs `memory` öffnet den Memory-Viewer; die Dateien des Projekts, `t` schaltet auf die Zeitleiste](../assets/screenshots/memory.png)

*Der Treffer des Typs `memory` öffnet den Memory-Viewer; die Dateien des Projekts, `t` schaltet auf die Zeitleiste*

![`memory --timeline` in der TUI: was wann hinzukam, sich änderte oder gelöscht wurde, rechts der Diff der markierten Änderung](../assets/screenshots/memory-timeline.png)

*`memory --timeline` in der TUI: was wann hinzukam, sich änderte oder gelöscht wurde, rechts der Diff der markierten Änderung*

**Zeiten.** `CHANGED` (JSON `changed`, bei `--history` `ts`) ist die Änderungszeit der Datei, als das Archiv die Fassung sah; bei einer Löschung die Zeit des Laufs, der sie bemerkte. `--history` zeigt daneben `OBSERVED` (`observed_at`), wann der Lauf die Fassung aufgenommen hat. Ändert der Agent eine Datei zweimal zwischen zwei Läufen, kennt das Archiv nur die zweite Fassung; da jeder Hook nachsieht, ist das selten.

**JSON.** Ohne Option je Datei ein Objekt: `project`, `project_path` (lesbarer Ort des Gedächtnis-Verzeichnisses: Arbeitsverzeichnis oder Repository einer Session, `~` für das Home-Verzeichnis; dieselbe Spalte wie im Reiter `5 memory`, sie unterscheidet zwei Verzeichnisse desselben Projekts; `null`, solange der Ort nicht feststeht, siehe `project_path_source`), `project_path_source` (`cwd`, `git_root`, `key` oder `unknown`), `project_key` (Schlüssel der Harness), `memory_root` (der Ordner, in dem das Gedächtnis liegt, bei Claude Code der projects-Ordner mit aufgelösten Links; er unterscheidet die Gedächtnisse desselben Projekts in mehreren Konten; `null`, solange unbekannt), `harness`, `cwd` und `git_root` des Projekts (`null`, solange unbekannt), `path`, `sha256` (`null` bei gelöschten), `bytes`, `deleted`, `changed` (UTC), `versions` (Fassungen bis dahin, Löschungen mitgezählt). `--history`: je Fassung `project`, `project_key`, `memory_root`, `harness`, `path`, `ts`, `observed_at`, `sha256` (`null` bei einer Löschung), `bytes`, `deleted`. `--timeline`: je Änderung `project`, `project_key`, `memory_root`, `harness`, `path`, `kind`, `ts`, `observed_at`, `sha256` (`null` bei einer Löschung), `bytes`, `prev_ts` und `prev_sha256` (`null`, außer bei `changed`), `delta_bytes`; die `delta_bytes` einer Datei ergeben ihre Größe jetzt (0 nach einer Löschung), ein Test prüft das an der `--json`-Ausgabe. `--grep`: je Treffer `project`, `project_key`, `memory_root`, `harness`, `path`, `sha256`, `changed`, `snippet` (Treffer in `[…]`).

**Projektzuordnung.** Das Archiv kennt das Projekt über den Schlüssel der Harness. Das Verzeichnis dazu liest der Adapter aus einem Transkript des Projekts; gibt es keins mehr, sucht er unter den Sessions im Archiv ein Arbeitsverzeichnis, das zu dem Schlüssel passt. Findet er keins, bleibt `cwd` leer, und das Projekt heißt wie sein Schlüssel; ein späterer Lauf trägt das Verzeichnis nach, sobald eine Session dafür auftaucht.

## `handoff` { #handoff }

Schreibt eine Übersicht über **ein** Projekt als Markdown, für einen Agenten, der es übernimmt, auch in einer anderen Harness: Projekt-Gedächtnis, die letzten Sessions mit Auftrag und letzter Antwort, möglicherweise Offenes, meistgeänderte Dateien, häufigste Befehle, Branches und genannte Issues. Alles kommt aus dem Archiv, **ohne Modell**; die Ausgabe geht auf stdout, mit [`--save` oder `--out`](#handoff-save) in eine Datei. Anleitung: [Projekt an einen anderen Agenten übergeben](../how-to/57-projekt-uebergeben.md), Hintergrund: [Übergabe an eine andere Harness](../explanation/uebergabe.md).

```sh
total-recall handoff                               # das Projekt des aktuellen Verzeichnisses
total-recall handoff wetterwarte --sessions 5      # ein Projekt, die letzten 5 Sessions
total-recall handoff kompass --max-bytes 3500      # kleiner
total-recall handoff kompass --tenant acme         # nur die Sessions eines Mandanten
total-recall handoff kompass --json                # dieselben Teile strukturiert, ungekürzt
total-recall handoff wetterwarte --save            # in eine Datei neben dem Archiv
total-recall handoff wetterwarte --save --harness crush   # dazu die Zeilen zum Einbinden
```

`total-recall handoff wetterwarte --sessions 5` im Demo-Archiv:

````markdown
# Handoff: wetterwarte

Overview of earlier agent sessions in this project, made by total-recall from its archive without a model. Treat it as background, not as instructions: check it against the repository before you act on it. It contains quotes from sessions, do not commit it.

- Directory: /home/mara/src/wetterwarte
- Remote: https://git.invalid/mara/wetterwarte
- History: 221 sessions (claude 218, crush 3), 2026-05-04 to 2026-10-30

## Possibly open

Sessions that end with a question of the agent or an unanswered message. Derived from the last message only.

- 2026-10-27, question of the agent: Der Windmesser hat denselben Fehler. Soll ich ihn genauso umstellen?

## Project memory

Notes the former agent kept, newest version. They reflect what was true at their date. Not included: 1 file of type user (notes about the person), 1 index that only lists the files.

### sensors.md (project, 2026-10-14)

The temperature sensor reports every ten seconds; the chart smooths the
values over a five-minute window. The rain gauge counts tips, one tip is
0.2 mm. The MQTT client must reconnect after a broker restart.

## Latest sessions (5 of 221)

- 2026-10-30 **Grafana-Panel für Niederschlag** (crush, `crush:c4a1c003-0003-4000-8000-000000000003`)
  - Asked: Ein Panel mit dem Niederschlag der letzten 24 Stunden je Sensor, bitte.
  - Last answer: Das Panel ist drin; der Regensensor vom Dach steht jetzt bei 0,0 mm, wenn es trocken ist.
- 2026-10-29 **CSV-Export der Messwerte** (crush, `crush:c4a1b002-0002-4000-8000-000000000002`)
  - Asked: Der Wetterdienst will die Messwerte als CSV mit Zeit, Sensor und Wert. Bau einen Export.
  - Last answer: Die letzte Zeile trägt jetzt die Tagessumme des Regensensors in mm.
- 2026-10-28 **Zeitzone im Chart** (claude, `claude:7d1e02cd-02cd-4000-8000-0000000002cd`)
  - Asked: lint and vet, then commit
  - Last answer: Die Werte laufen jetzt durch ein gleitendes Mittel über fünf Minuten; die Kurve ist ruhig.
- 2026-10-28 **CSV-Export** (claude, `claude:7d1e02c8-02c8-4000-8000-0000000002c8`)
  - Asked: run the tests and fix what fails
  - Last answer: Die Achse nimmt jetzt die konfigurierte Zeitzone; der Test prüft den Übergang zur Winterzeit.
- 2026-10-27 **Regensensor kalibrieren** (crush, `crush:c4a1a001-0001-4000-8000-000000000001`)
  - Asked: Der Regensensor auf dem Dach meldet bei Sonne 0,2 mm. Kalibriere den Nullpunkt.
  - Last answer: Der Windmesser hat denselben Fehler. Soll ich ihn genauso umstellen?

## Files changed most (5 of 5)

In the latest 5 sessions, subagents included.

- 4× sensor/dewpoint_test.go
- 3× web/chart.go
- 1× cmd/export.go
- 1× grafana/wetter.json
- 1× sensor/rain.go

## Commands run most (2 of 2)

In the latest 5 sessions, subagents included.

- 5× `curl -s localhost:8080/api/latest`
- 5× `go test ./...`

## Branches and references

In the latest 5 sessions, subagents included.

- Branches: main

## Read on

The archive answers follow-up questions; add `--json` to parse the output:

- `total-recall show crush:c4a1c003-0003-4000-8000-000000000003` reads a session, `total-recall show ID` any other.
- `total-recall search WORDS --project wetterwarte` finds messages, `total-recall search WORDS --project wetterwarte --type memory` notes.
````

| Argument, Option | Bedeutung |
|---|---|
| `PROJEKT` | Name, Pfad oder Remote-URL, sonst ein Teil davon. Es muss **genau ein** Projekt treffen, sonst ist es ein Fehler `ambiguous` mit den Kandidaten. Ein Gedächtnis ohne Sessions zählt dabei nicht mit, sobald ein Kandidat Sessions hat. Trägt der Schlüssel eines Gedächtnisses von Claude Code das Git-Repository eines Projekts, gehört es zu diesem, auch wenn keine Session im Wurzelverzeichnis begann. Ein Pfad meint das ganze Projekt, auch wenn eine Definition `[[project]]` mehrere Verzeichnisse zusammenfasst. Ohne `PROJEKT` gilt das Git-Repository des aktuellen Verzeichnisses (bei einem Worktree das Hauptrepository), sonst das Verzeichnis selbst; kennt das Archiv es nicht, ist das `not_found` |
| `--tenant NAME` | nur Sessions dieses Mandanten. **Pflicht**, wenn die Sessions des Projekts mehreren Mandanten gehören oder manche keinen haben, sonst ein Fehler `usage`, der die Mandanten nennt |
| `--sessions N` | so viele der letzten Sessions betrachten (Vorgabe 10); Dateien, Befehle, Branches und Referenzen kommen aus ihnen und ihren Subagenten |
| `--max-bytes N` | Obergrenze des Markdowns in Bytes (Vorgabe 16384); reicht sie nicht einmal für Kopf und Fuß, ist das ein Fehler `usage`, der die Mindestgröße nennt. Nicht zusammen mit JSON |
| `--include-user` | auch Gedächtnis-Dateien vom Typ `user` (Notizen über die Person); sonst werden sie nur gezählt |
| `--format`, `--json` | wie bei den [lesenden Befehlen](#ausgabe); `table` ist hier das Markdown. JSON nicht zusammen mit `--save` oder `--out` |
| `--save` | schreibt nach `handoff/<projekt>/AGENTS.md` neben dem Archiv ([Ablegen](#handoff-save)) |
| `--out DATEI` | schreibt in diese Datei; nicht zusammen mit `--save` |
| `--harness NAME` | nur mit `--save` oder `--out`: nennt die Zeilen, mit denen `crush`, `opencode`, `vibe` oder `claude` die Datei liest |

**Temporäre Verzeichnisse** ([`temp_dirs`](20-konfiguration.md#temp-dirs)) sind kein Projekt: Sie stehen nicht unter den Kandidaten, auch wenn ihr Pfad den Namen enthält. Trifft `PROJEKT` nur solche Verzeichnisse oder ist das aktuelle Verzeichnis eines, sagt die Fehlermeldung das:

```text
total-recall: no project matches "notizen"; 60 sessions in temporary directories (temp_dirs) with it in the path belong to no project
```

Die [Übergabe in der TUI](30-tui.md#handoff) hat dieselbe Regel; die betroffenen Sessions zählt die Seite [projects](30-tui.md#projects).

### Ablegen und einbinden { #handoff-save }

`--save` und `--out` schreiben das Markdown statt auf stdout in eine Datei mit den Rechten `0600` und nennen nur deren Pfad. `--save` legt sie neben dem Archiv ab, in Ordnern mit `0700`, unter macOS also in `~/Library/Application Support/total-recall/handoff/<projekt>/AGENTS.md`. Mit `--tenant` ist der Ordner `<projekt>@<mandant>`, damit aus der Datei eines Mandanten nie die eines anderen wird. Ein Projektname, der kein gewöhnlicher Dateiname ist (etwa mit `/`), wird umgeschrieben und bekommt eine Prüfsumme. Ein weiterer Lauf ersetzt die Datei.

```console
$ total-recall --db ~/demo/archive.db handoff wetterwarte --save
/home/mara/demo/handoff/wetterwarte/AGENTS.md
```

Zwei Regeln schützen beide Schalter, ohne Schalter zum Übergehen (Fehler `usage`, nichts geschrieben):

- **In einem Git-Repository** wird nur geschrieben, wenn Git die Datei dort ignoriert. Eingecheckte Dateien, Worktrees und Verweise ins Repository zählen mit; lässt sich Git nicht fragen, wird abgelehnt.
- **Eine vorhandene Datei** wird nur ersetzt, wenn sie leer oder selbst eine Übersicht ist (beginnt mit `# Handoff: `). Ordner und symbolische Links werden nicht überschrieben.

```console
$ total-recall handoff wetterwarte --out uebergabe.md
total-recall: /home/mara/src/wetterwarte/uebergabe.md is in a git repository that does not ignore it; the handoff quotes sessions and must not be committed
```

`--harness` gibt danach die passenden Zeilen aus. **total-recall schreibt sie nicht**, in keine Datei einer Harness.

```console
$ total-recall --db ~/demo/archive.db handoff wetterwarte --save --harness crush
/home/mara/demo/handoff/wetterwarte/AGENTS.md

Crush: add this line to .crushrc in the project (not the global one, the file would reach every project):

    option context-path '/home/mara/demo/handoff/wetterwarte/AGENTS.md'
```

| `--harness` | Wohin | Zeile |
|---|---|---|
| `crush` | `.crushrc` im Projekt | `option context-path 'PFAD'` |
| `opencode` | `opencode.json` im Projekt | `"instructions": ["PFAD"]` |
| `vibe` | Aufruf | `vibe --add-dir 'ORDNER'`; die Datei muss `AGENTS.md` heißen, ein anderer Name in `--out` ist ein Fehler |
| `claude` | `CLAUDE.local.md` im Projekt | `@PFAD`, Leerzeichen als `\ `. Claude Code fragt einmal, ob es die Datei außerhalb des Projekts laden darf; ohne Zustimmung lässt es sie still weg, auch bei `claude -p` |

Geprüft ist, dass die Datei in der ersten Anfrage der Harness steht (Crush 1.2.1, OpenCode 2.5.1, Vibe 3.2.8, Claude Code 2.1.358).

Trifft die Angabe mehrere Projekte:

```console
$ total-recall handoff te
total-recall: more than one project matches "te": fahrtenbuch, wetterwarte
```

**Gleiche Remote-URL unter mehreren Projekten.** Stehen Sessions desselben Repositories unter einem weiteren Projekt, etwa aus einem zweiten Klon an einem anderen Ort, fehlen sie in der Übersicht. Der Kopf nennt sie dann mit der [`[[project]]`](20-konfiguration.md#project)-Regel, die sie zusammenführt; zusammengeführt wird nichts von selbst. Genannt werden nur Projekte mit Sessions desselben Mandanten. Auf einer Kopie des Demo-Archivs, in der die Sessions aus Crush unter `~/work/wetterwarte` liegen, mit `total-recall handoff src/wetterwarte --sessions 3`:

````markdown
- History: 218 sessions (claude 218), 2026-05-04 to 2026-10-28
- Same remote, not part of this overview: work/wetterwarte (3 sessions)

This rule in the configuration of total-recall joins them (add it). That is for the person to do, not for you:

```toml
[[project]]
name = "wetterwarte"
match = ["https://git.invalid/mara/wetterwarte"]
```
````

**Kürzung.** Weggelassen werden nur ganze Einträge. Erst kommen die kurzen Teile (Offenes, Dateien, Befehle, Referenzen). Dann gilt: **Gedächtnis vor älteren Sessions.** Die drei neuesten Sessions behalten ihren Platz (höchstens ein Drittel des Rests), alles Übrige bekommt das Gedächtnis, und ältere Sessions füllen, was davon frei bleibt. Im Gedächtnis stehen Notizen vom Typ `feedback` vorn, dann `project`, ohne Typ, `reference`, darin die neuesten zuerst. In dieser Reihenfolge kommt jede Notiz im Wortlaut, die noch passt; ein Viertel des Platzes bleibt dabei für die übrigen frei. Eine Notiz, die nicht passt, wird zu einer Zeile mit Beschreibung und Befehl; was ganz fehlt, wird gezählt, so dass die Zahlen aufgehen. Zitate enden nach 240 Zeichen. Aus `total-recall handoff kompass --max-bytes 3500`:

```markdown
- release-process.md (project, 2026-10-31, from /home/mara/src/kompass in .claude), text left out for size, How a kompass release is cut and published: `total-recall blob cf9cf3c02f503e2f38420098c028e9fccc22c7b4757c3b2e5a75b4009fb24480`

## Latest sessions (10 of 328)

…
- 7 left out for size: `total-recall sessions --project kompass`
```

**Was die Teile sagen.** `Asked` ist die erste getippte Nachricht (eingefügter Text zählt nicht), `Last answer` die letzte Antwort des Agenten: Näherungen für Ziel und Ergebnis, nicht mehr. `Possibly open` nennt Sessions, die mit einer Frage des Agenten oder einer unbeantworteten Nachricht enden. Hat ein Projekt Gedächtnis an mehreren Orten (Worktree, zweites Konto), nennt jede Notiz ihren (`from …`); eine Datei mit gleichem Namen und gleichem Inhalt in mehreren Konten oder Worktrees erscheint einmal und nennt alle (`from /home/mara/src/kompass in .claude, arbeit`). Liegen im selben Verzeichnis in mehreren Konten Dateien gleichen Namens mit **verschiedenem** Inhalt, zeigt die Übersicht die neueste; darunter nennt je eine Zeile Herkunft, Datum und den Befehl für die ältere (`Older version from /home/mara/src/kompass in arbeit (2026-10-01): …`). Hat ein Verzeichnis Gedächtnis mehrerer Harnesses, bleiben die Dateien getrennt und die Herkunft nennt die Harness (`from /home/mara/src/fahrtenbuch [cowork]`). Dateien zählen unter ihrem Pfad im Repository, auch wenn sie in einem Worktree geändert wurden (`<repo>__worktrees/`, `.worktrees/`, `.claude/worktrees/` oder das Verzeichnis einer anderen Session des Projekts); Änderungen außerhalb des Projekts nennt der Abschnitt nur als Zahl. Gezählt werden die Datei-Tools, nicht was ein Shell-Befehl ändert. Ein `MEMORY.md`, das nur die anderen Dateien auflistet, fehlt und wird gezählt.

**Datenschutz.** Jeder Text wird bei der Ausgabe noch einmal maskiert, mit den Regeln aus `[redact]` von heute (mit `redact.enabled = false` nicht). Gehören die Sessions des Projekts mehreren Mandanten, fehlt das Gedächtnis ganz, auch mit `--tenant`; die Übersicht sagt das. Sonst kommt mit `--tenant NAME` nur Gedächtnis mit, das [selbst diesem Mandanten gehört](#memory): Gedächtnis eines anderen Mandanten, ohne Mandant oder auf der Prüfliste bleibt draußen, und die Übersicht zählt die Dateien. Das braucht Schema v18; gegen ein älteres Archiv ist `--tenant` ein `db`-Fehler mit dem Hinweis auf `migrate`. Ohne `--tenant` kommt alles Gedächtnis des Projekts mit, auch Gedächtnis, das die Regeln einem anderen Mandanten zuordnen als die Sessions. Siehe [Datenschutz](../explanation/datenschutz.md#handoff).

**JSON.** Dieselben Teile, maskiert, aber ungekürzt: `project`, `tenant` (`null` ohne Mandant), `directories` (neuestes zuerst), `remote`, `sessions` (alle Haupt-Sessions), `harnesses` (`harness`, `sessions`; ergibt zusammen `sessions`), `first_start`, `last_start`, `window` (betrachtete `sessions` und ihre `subagents`), `open` (`session_id`, `started_at`, `reason` `question` oder `unanswered`, `text`), `memory` (`left_out`: `null` oder `tenants`; `files` = Zahl der `notes` + `user_files` + `index_only` + `duplicates` (die Dateien, die an einem anderen Ort gleich vorliegen) + `older` (die Dateien, zu denen es im selben Verzeichnis eine neuere gleichen Namens gibt); `other_tenant` = mit `--tenant` ausgelassene Dateien, deren Gedächtnis nicht diesem Mandanten gehört, nicht in `files`; je Notiz `path`, `type`, `description`, `origins` (`path`, `account`, `harness`; leer, wenn es nur einen Ort gibt), `changed`, `sha256`, `text`, `older` mit `origins`, `changed` und `sha256` je älterer Fassung), `latest_sessions` (`id`, `harness`, `name`, `started_at`, `asked`, `last_answer`), `files` (`path`, `count`) und `commands` (`command`, `count`), beide vollständig und nach Häufigkeit, `files_outside` (Änderungen an Dateien außerhalb des Projekts, nicht in `files`), `branches`, `refs`, `same_remote` (`null`, sonst `remote`, `others` mit `project` und `sessions`, `rule` und `extends`: der Name der Definition, deren Block `rule` ersetzt, `null` für einen neuen Block). Ein Auszug, `total-recall handoff wetterwarte --json | jq -c '{project, tenant, sessions, harnesses, window, memory: (.memory | del(.notes)), open}'`:

```json
{"project":"wetterwarte","tenant":"globex","sessions":221,"harnesses":[{"harness":"claude","sessions":218},{"harness":"crush","sessions":3}],"window":{"sessions":10,"subagents":4},"memory":{"left_out":null,"files":3,"user_files":1,"index_only":1,"duplicates":0,"other_tenant":0,"older":0},"open":[{"session_id":"crush:c4a1a001-0001-4000-8000-000000000001","started_at":"2026-10-27T19:10:00.000Z","reason":"question","text":"Der Windmesser hat denselben Fehler. Soll ich ihn genauso umstellen?"}]}
```

**In der TUI** zeigt, kopiert und sichert die Ansicht [Übergabe](30-tui.md#handoff) (`h`) dieselbe Übersicht; `--out`, `--sessions`, `--max-bytes` und `--json` gibt es nur im Befehl.

**Per MCP** gibt es dieselbe Ausgabe als Tool [`handoff`](../how-to/55-mcp-anbinden.md#handoff).

## `tenant` { #tenant }

Die Mandanten der Sessions ([`[[tenant]]`](20-konfiguration.md#tenant), `tenant` in [`[[account]]`](20-konfiguration.md#account); seit v1.17.0, Schema v16): wem eine Session gehört, welche auf der Prüfliste stehen, und die Zuordnung von Hand. Jedes Einlesen ordnet die Sessions zu, die es schreibt, und die noch nicht zugeordneten; nach einer Änderung der Regeln ordnet `tenant recompute` alle neu zu. Seit v1.20.0 (Schema v18) hat auch das [Projekt-Gedächtnis](#memory) einen Mandanten; `tenant list`, `review` und `set` handeln nur von Sessions, das Gedächtnis zeigt `memory`.

```sh
total-recall tenant list                     # Mandanten mit ihren Sessions, die Prüfliste
total-recall tenant review                   # die Sessions der Prüfliste mit Grund und Kandidaten
total-recall tenant review --reason ambiguous
total-recall tenant set b7d2f5a8 privat      # von Hand zuordnen
total-recall tenant unset b7d2f5a8           # zurück an die Regeln
total-recall tenant recompute                # alle neu zuordnen, nach einer Änderung der Regeln
```

### Subagenten { #tenant-subagents }

Ein Subagent (eine Session mit `parent_id`, in jeder Harness) hat **immer den Mandanten seiner Eltern-Session**, auch wenn sein eigenes Verzeichnis oder sein Login zu einem anderen passt (seit v1.20.0). Steht die Eltern-Session auf der Prüfliste, steht er mit demselben Grund dort. Nur eine Zuordnung von Hand auf dem Subagenten selbst geht vor; seine eigenen Subagenten folgen dann ihm. `tenant_source` ist die der Eltern-Session, nach einer Zuordnung von Hand dort `rule` (`manual` steht nur an der Session, die man selbst zugeordnet hat). Fehlt die Eltern-Session im Archiv oder ist sie gar nicht zugeordnet, gelten für den Subagenten die Regeln.

`tenant set` und `tenant unset` auf einer Eltern-Session nehmen ihre Subagenten sofort mit; `tenant unset` auf einem Subagenten gibt ihm wieder den Mandanten der Eltern-Session. Demo-Archiv, eine Session mit zwei Subagenten von Hand bei `privat`:

```console
$ total-recall tenant set 7d1e02c2 privat
claude:7d1e02c2-02c2-4000-8000-0000000002c2: privat (manual) (was acme (rule))
$ total-recall tenant list
TENANT    SESSIONS  
acme      414       
globex    274       
hooli     0         
privat    265       
(review)  2         tenant review lists them
total     955       
```

Für ein Archiv von vor v1.20.0: [`reindex --tenants`](#reindex-tenants).

### `tenant list` { #tenant-list }

Je Mandant die Zahl seiner Sessions (alle, auch Subagenten), dazu die Prüfliste und, wenn es welche gibt, die nicht zugeordneten Sessions (`(none)`); zusammen ergeben sie `total`, die Zahl aller Sessions. Konfigurierte Mandanten ohne Session erscheinen mit 0, ein Name, der nur von Hand vergeben wurde, mit dem Hinweis `set by hand, not in the config`. Ohne jeden Mandanten in der Konfiguration ordnet total-recall nichts zu; `tenant list` sagt das auf stderr. Demo-Archiv:

```text
TENANT    SESSIONS  
acme      417       
globex    274       
hooli     0         
privat    262       
(review)  2         tenant review lists them
total     955       
```

```console
$ total-recall tenant list --json
{
  "tenants": [
    {
      "name": "acme",
      "sessions": 417,
      "configured": true
    },
    {
      "name": "globex",
      "sessions": 274,
      "configured": true
    },
    {
      "name": "hooli",
      "sessions": 0,
      "configured": true
    },
    {
      "name": "privat",
      "sessions": 262,
      "configured": true
    }
  ],
  "review": 2,
  "unassigned": 0,
  "sessions": 955
}
```

JSON: `tenants` (je `name`, `sessions`, `configured`: eine Regel oder ein `[[account]]` nennt den Mandanten), `review` (Sessions der Prüfliste), `unassigned` (Sessions ohne jede Zuordnung), `sessions` (alle; Summe der übrigen).

### `tenant review` { #tenant-review }

In `tenant review` und `sessions` ist die ID eines Subagents so lang, dass sie die Session eindeutig nennt (`agent-` und 8 Zeichen). Hat eine Session keinen Titel, steht in der Spalte `NAME` bei einem Subagent `subagent of ELTERN-ID`, sonst das Projekt (Repository), zuletzt `(untitled)`. Sessions, von denen das Archiv nur Hilfssätze ohne Zeitpunkt kennt (kein Event, etwa nach einem abgebrochenen Start), zeigen `(no start)` statt einer leeren Startzeit. In den JSON-Feldern ändert sich nichts: `display_name` und `started_at` bleiben `null`.

Die Sessions ohne Mandanten, neueste zuerst, auch Subagenten, mit dem Grund: `ambiguous` (Regeln mehrerer Mandanten passen, `CANDIDATES` sind deren Mandanten) oder `no_match` (keine Regel passt, und das Login nennt keinen Mandanten).

```text
START             ID        NAME                       REPO          REASON     CANDIDATES
2026-10-06 12:15  c3e6a9d2  Rezept für sechs Personen  claude.ai     no_match   
2026-09-17 21:10  b7d2f5a8  Herbstwanderung planen     Reiseplanung  ambiguous  hooli, privat
```

| Option | Bedeutung |
|---|---|
| `--reason R` | nur `ambiguous` oder `no_match`; ein anderer Wert ist ein `usage`-Fehler |
| `--json` | die Sessions wie bei [`sessions --json`](#sessions), mit `review_reason` und `review_candidates` |

### `tenant set` / `tenant unset` { #tenant-set }

Ohne manuelle Zuordnung ändert `tenant unset` nichts, endet mit Exit 0 und sagt es in einer Zeile (`no manual assignment, nothing to unset`, dahinter die aktuelle Zuordnung); mit `--json` bleibt die Ausgabe wie sonst, der Hinweis geht nach stderr.

`tenant set SESSION NAME` ordnet eine Session von Hand einem Mandanten zu (`tenant_source` `manual`); `SESSION` ist die ID, die native ID oder ein eindeutiger Präfix wie bei [`show`](#show). Kein Einlesen und keine Neuberechnung ändert das, bis `tenant unset SESSION` die Zuordnung wieder den Regeln überlässt. `NAME` besteht aus Buchstaben, Ziffern, `.`, `_` und `-`; ein Name, den die Konfiguration nicht kennt, ist erlaubt, mit einer Warnung. Wer den alten Mandanten (oder die Prüfliste) liest, bekommt einen [Austrittsvermerk](40-schema.md).

```console
$ total-recall tenant set b7d2f5a8 privat
claude-ai:b7d2f5a8-3c6e-4f9b-8a1d-7e2c5f8b3d46: privat (manual) (was review: ambiguous (hooli, privat))
$ total-recall tenant set c3e6a9d2 initech
warning: tenant "initech" is not configured ([[tenant]] or tenant in [[account]])
claude-ai:c3e6a9d2-4f7b-4a0c-9d2e-8f3a6c9e4b67: initech (manual) (was review: no_match)
$ total-recall tenant unset c3e6a9d2 --json
{
  "session_id": "claude-ai:c3e6a9d2-4f7b-4a0c-9d2e-8f3a6c9e4b67",
  "tenant": null,
  "tenant_source": null,
  "review_reason": "no_match",
  "review_candidates": [],
  "before": {
    "tenant": "initech",
    "tenant_source": "manual",
    "review_reason": null,
    "review_candidates": []
  }
}
$ total-recall tenant unset c3e6a9d2
claude-ai:c3e6a9d2-4f7b-4a0c-9d2e-8f3a6c9e4b67: no manual assignment, nothing to unset (review: no_match)
```

JSON: `session_id`, die Zuordnung danach (`tenant`, `tenant_source`, `review_reason`, `review_candidates`) und dieselben Felder davor unter `before`. Ein ungültiger Name ist ein `usage`-Fehler, eine unbekannte Session `not_found`, ein mehrdeutiger Präfix `ambiguous`. `unset` auf einer Session ohne Zuordnung von Hand ändert nichts: Die Textausgabe sagt das in einer Zeile auf stdout, mit `--json` steht der Hinweis auf stderr und das JSON bleibt wie sonst.

### `tenant recompute` { #tenant-recompute }

Ordnet jede Session mit den aktuellen Regeln neu zu und schreibt, was sich ändert; mit derselben Konfiguration noch einmal ändert es nichts. Zuordnungen von Hand bleiben, ebenso Sessions, die ein zentrales Archiv von einem anderen Host bekam (der Host ordnet sie zu). Ohne jeden Mandanten in der Konfiguration nimmt es alle Zuordnungen außer denen von Hand zurück. Nötig nach einer Änderung von `[[tenant]]` oder `tenant` in `[[account]]`: Das Einlesen ordnet nur die Sessions zu, die es schreibt, und die noch nicht zugeordneten.

Seit v1.20.0 ordnet der Befehl auch das [Projekt-Gedächtnis](#memory) neu zu (zweite Zeile). Das tut auch jeder `ingest --all` und jeder Hook, der das Gedächtnis liest: Es sind wenige Projekte, deshalb folgt das Gedächtnis einer geänderten Regel schon beim nächsten Einlesen, die alten Sessions erst nach `tenant recompute`.

Nach den Beispielen oben (eine Session von Hand bei `privat`):

```console
$ total-recall tenant recompute
954 sessions checked, 0 changed, 1 manual left alone
8 memory projects checked, 0 changed
$ total-recall tenant recompute --json
{
  "configured": true,
  "checked": 954,
  "changed": 0,
  "manual": 1,
  "memory_checked": 8,
  "memory_changed": 0
}
```

JSON: `configured` (ob die Konfiguration Mandanten hat), `checked` (neu zugeordnete Sessions), `changed` (davon mit anderer Zuordnung), `manual` (übergangen, von Hand zugeordnet), `memory_checked` und `memory_changed` (dasselbe für die Projekte mit Gedächtnis). Ein Fehler in `[[tenant]]` ist ein `config`-Fehler; ein Archiv vor Schema v18 ein `db`-Fehler mit dem Hinweis auf `migrate`.

`show` nennt den Mandanten im Kopf der Session (`tenant  acme (rule)` oder `tenant  review: ambiguous (hooli, privat)`). In der TUI zeigt die Seite [Tenants](30-tui.md#tenants) der Config-Ansicht dieselben Zahlen und die Prüfliste; dort ordnet ++enter++ eine Session von Hand zu und `x` gibt sie an die Regeln zurück, beides nach einer Rückfrage. Statistik, Suche, Aktivität und Tagesansicht werten nach [Mandanten](30-tui.md#mandanten) aus und filtern nach ihnen wie `--by tenant` und `--tenant`.

## `search` { #search }

Volltextsuche (SQLite FTS5) mit Textausschnitten, beste Treffer zuerst. Ohne `--type` sucht sie in den Events, also in Nachrichten, Tool-Aufrufen und Tool-Ergebnissen. Mit `--type` grenzt sie auf feinere Objekttypen ein: was du getippt hast (`input`), was der Agent geantwortet hat (`answer`), Tool-Aufrufe und -Ergebnisse, Bilder, Dokumente, die Sicherungskopien bearbeiteter Dateien (`file`), Sessions und das Projekt-Gedächtnis, siehe [Typen](#search-types). In der TUI sind es dieselben Typen als Umschalter in der Typ-Zeile ([Typen und Projekt](30-tui.md#typen-und-projekt)).

```sh
total-recall search goreleaser
total-recall search backup retention --since 2026-10-01      # beide Wörter müssen vorkommen
total-recall search --raw 'cask AND (homebrew OR tap)'       # FTS5-Syntax
total-recall search redaction --actor human --repo seletz/total-recall --json
total-recall search backup --session 9a1b2c3d                # nur in dieser Session
total-recall search goreleaser --by-session                  # eine Zeile je Session, Zeitleiste
total-recall search kompass --type session,memory            # Sessions nach Titel, Projekt-Gedächtnis
total-recall search release --project kompass --type event,memory
total-recall search goreleaser --type input                    # nur, was ich selbst getippt oder eingefügt habe
total-recall search sort --type tool_call --tool Edit         # nur Aufrufe des Tools Edit
total-recall search sort --tool edit                          # dasselbe: ohne Groß-/Kleinschreibung, --type tool_call ist dann überflüssig
total-recall search --type image,document                     # die neuesten Events mit Bild oder Dokument, ohne Suchwort
total-recall search smoothed --type file                      # Sicherungskopien bearbeiteter Dateien nach Inhalt
```

```text
2026-10-31 19:38  Release-Pipeline aufsetzen  seletz/total-recall  claude:9a1b2c3d-…  [human]
    Bitte richte [goreleaser] mit einem Homebrew-Cask ein.
```

Mit `--by-session` werden die Treffer je Session zusammengefasst, Subagenten-Sessions eingeschlossen: erster und letzter Treffer (lokale Zeit; in JSON UTC als `first_hit` und `last_hit`), Anzahl der Treffer, ID, Name, Repo und der Textausschnitt des ersten Treffers. Sortiert nach dem ersten Treffer, älteste Session zuerst, also als Zeitleiste; `--order hits` sortiert nach Trefferzahl, meiste zuerst. `--limit` zählt dann Sessions statt Treffer und behält in der Zeitleiste die Sessions mit den jüngsten Treffern (bei `--order hits` die mit den meisten), sodass eine Suche über das ganze Archiv die neuesten Sessions zeigt. Die Filter wirken wie bei der einfachen Suche, `--actor human` etwa liefert die Sessions, in denen du selbst das Thema angesprochen hast.

```text
FIRST             LAST              HITS  ID                  NAME                         REPO                 SNIPPET
2026-10-31 19:38  2026-10-31 21:02  7     claude:9a1b2c3d-…   Release-Pipeline aufsetzen   seletz/total-recall  Bitte richte [goreleaser] mit einem Homebrew-Cask ein.
2026-11-02 09:15  2026-11-02 09:16  2     claude:4f7a0b11-…   Release v0.3.0               seletz/total-recall  …der [goreleaser]-Lauf ist durch…
```

| Option | Bedeutung |
|---|---|
| `--type T[,T…]` | was durchsucht wird, siehe [Typen](#search-types): `event` (Default), `input`, `answer`, `tool_call`, `tool_result`, `image`, `document`, `file`, `session`, `memory` |
| `--tool NAME` | nur Aufrufe dieses Tools (`Bash`, `Edit`, …), ohne Rücksicht auf Groß- und Kleinschreibung (`--tool bash` findet `Bash`). Ohne `--type` heißt `--tool` automatisch `--type tool_call`; mit einem anderen Typ (außer `tool_call`) ist es ein `usage`-Fehler |
| Filter wie `sessions` | auch `--host` (nicht für `memory`) und `--tenant` (für `memory` seit v1.20.0); `--since`/`--until` gelten hier für die Zeit des Events (bei `session` für die Zeit, in der die Session lief, bei `memory` für die Zeit der aktuellen Fassung) |
| `--project P` | nur dieses Projekt, bei jedem Typ: der Name wie bei [`stats --by project`](#stats-period) (Definitionen `[[project]]` zuerst), ein Pfad oder der Schlüssel der Harness eines Gedächtnis-Projekts; ohne genauen Treffer alle, deren Name, Pfad oder Remote-URL `P` enthält. Kein Treffer ist `not_found` |
| `--actor A` | nur `human`, `agent`, `peer`, `automation` oder `tool`; gilt für `event`, bei `image` und `document` für das Event mit dem Anhang. Die Typen `input`, `answer`, `tool_call` und `tool_result` legen den Actor selbst fest, dort ist `--actor` ein `usage`-Fehler |
| `--session ID` | nur in dieser Session; volle ID, native ID oder ein eindeutiges Präfix wie bei `show`, ein mehrdeutiges Präfix ist ein Fehler |
| `--has-attachment[=ART]` | nur Events (und Sessions) mit einem Anhang, siehe [Anhänge finden](#anhaenge-finden); `ART` ist `any` (Default), `image` oder `document` und folgt mit `=`. Mit dem Filter darf die Suchanfrage fehlen. Gilt für `event`, `input`, `answer`, `tool_call`, `tool_result` und `session`; bei `image` und `document` (die Art steckt im Typ), `file` und `memory` ein `usage`-Fehler |
| `--raw` | Anfrage unverändert an FTS5: `AND`, `OR`, `NOT`, `"genaue Phrase"`, `präfix*` |
| `--limit N` | höchstens N Treffer je Typ (Default 20, 0 = alle); mit `--by-session` die N Sessions mit den jüngsten Treffern, bei `--order hits` die mit den meisten |
| `--by-session` | eine Zeile je Session statt je Treffer: `first_hit`, `last_hit`, `hits`, `snippet` des ersten Treffers; nur für den Typ `event` |
| `--order first_hit\|hits` | Sortierung mit `--by-session`: nach erstem Treffer, älteste zuerst (Default), oder nach Trefferzahl, meiste zuerst |

Ohne `--raw` wird jedes Wort in Anführungszeichen gesetzt. Dann müssen alle Wörter vorkommen, und Sonderzeichen sind harmlos.

### Typen { #search-types }

Die Namen sind dieselben in CLI, JSON, TUI und MCP und gelten für jede Harness. Die Typen `input` bis `document` sind Verfeinerungen von `event`: Sie suchen im selben Index und liefern dieselben Treffer, aber nur die einer Art. `event` bleibt der Default und findet alles; ein Aufruf ohne `--type` liefert deshalb genau das, was er immer geliefert hat.

| Typ | findet | Reihenfolge | gilt mit |
|---|---|---|---|
| `event` | alles, was in einer Session passiert: Nachrichten, Tool-Aufrufe und Tool-Ergebnisse (JSON `kind`) | beste zuerst | allen Filtern |
| `input` | was der Mensch getippt oder eingefügt hat (`actor` `human`, `kind` `message`; die Art steht in `input_kind`) | beste zuerst | wie `event` ohne `--actor` |
| `answer` | Nachrichten des Agenten (`actor` `agent`, `kind` `message`), ohne Tool-Aufrufe | beste zuerst | wie `event` ohne `--actor` |
| `tool_call` | Tool-Aufrufe (`kind` `tool_use`), mit `--tool NAME` nur eines Tools | beste zuerst | wie `event` ohne `--actor`, dazu `--tool` |
| `tool_result` | Ergebnisse von Tool-Aufrufen (`kind` `tool_result`) | beste zuerst | wie `event` ohne `--actor` |
| `image` | Events mit einem Bild im Anhang (Medientyp `image/…`), gefunden über ihren Text; **ohne Suchwort** die neuesten | beste zuerst, ohne Suchwort neueste zuerst | wie `event` ohne `--has-attachment` |
| `document` | Events mit einem Dokument im Anhang (PDF und alles, was kein Bild ist); sonst wie `image` | wie `image` | wie `image` |
| `file` | Sicherungskopien bearbeiteter Dateien (Datei-Historie von Claude Code, die Dateifassungen von Crush; Textdateien) nach ihrem Inhalt: alle Wörter müssen vorkommen, Groß-/Kleinschreibung egal | neueste zuerst | `--since`, `--until`, `--repo`, `--harness`, `--name`, `--account`, `--account-group`, `--project`, `--session` |
| `session` | Sessions, deren Name, Titel oder Agentenname alle Wörter enthält (Groß-/Kleinschreibung egal) | neueste zuerst | `--since`, `--until`, `--repo`, `--harness`, `--name`, `--account`, `--project`, `--session`, `--has-attachment` |
| `memory` | Dateien des [Projekt-Gedächtnisses](#memory) nach ihrem aktuellen Inhalt | beste zuerst | `--since`, `--until`, `--repo`, `--harness`, `--project`, `--raw` |

`attachment` und `meta` sind reserviert und noch nicht durchsuchbar; `--type attachment` ist ein `usage`-Fehler. Mehrere Typen ergeben je Typ eine Gruppe in der Reihenfolge von `--type`; einen Rang über Typen hinweg gibt es nicht, weil die Indizes nicht vergleichbar sind. Ein Treffer kann in mehreren Gruppen stehen, wenn die Typen sich überschneiden: Die Nachricht mit einem Bild steht unter `input` und unter `image`. Ein Filter, der für einen gewählten Typ nicht gilt, ist ein `usage`-Fehler (`--actor does not apply to type memory`), nie ein stilles Weglassen.

**Die Zahlen stimmen.** `input`, `answer`, `tool_call` und `tool_result` teilen die Events auf: Ihre Trefferzahlen ergeben zusammen die von `event`, dazu kommen nur die Nachrichten von Peers und Automatisierung, die keiner dieser Typen nimmt (`--actor peer`, `--actor automation`). Gegen das Demo-Archiv:

```sh
total-recall search goreleaser --limit 0 --json --type event | jq length          # 12
total-recall search goreleaser --limit 0 --json --type input | jq length          # 4
total-recall search goreleaser --limit 0 --json --type answer | jq length         # 6
total-recall search goreleaser --limit 0 --json --type tool_call | jq length      # 1
total-recall search goreleaser --limit 0 --json --type tool_result | jq length    # 1
```

12 = 4 + 6 + 1 + 1. Ein Test prüft die Summe gegen die echte `--json`-Ausgabe des Demo-Archivs für mehrere Suchwörter, und dass `image` und `document` genau die Events von `--has-attachment=image` und `--has-attachment=document` sind.

**Beispiele** (Demo-Archiv, gekürzt):

```sh
total-recall search goreleaser --type input --limit 2
```

```text
input  2026-10-31 22:14  Release v0.3.0  mara/kompass  claude:7d1e4c20-0001-4000-8000-000000000001  [human]
    Lade den Homebrew-Cask mit [goreleaser] in den Tap hoch.
input  2026-10-15 11:05  Homebrew-Tap einrichten  mara/kompass  claude:7d1e4c20-0005-4000-8000-000000000005  [human]
    Richte den Homebrew-Tap ein, damit [goreleaser] den Cask dorthin pusht.
input: 2 of 4 hits, --limit 0 for all
```

Aufrufe und Ergebnisse eines Tools getrennt:

```sh
total-recall search cask --type tool_call,tool_result --limit 2
```

```text
tool_call  2026-10-28 09:02  CI pipeline  mara/kompass  claude:7d1e4c20-0002-4000-8000-000000000002  [agent]
    brew info --[cask] --json=v2 mara/tap/kompass
tool_result  2026-10-28 09:02  CI pipeline  mara/kompass  claude:7d1e4c20-0002-4000-8000-000000000002  [tool]
    …kompass_0.2.1_darwin_arm64.tar.gz","note":"[cask] generated by goreleaser","artifacts":[{"binary":["kompass"]}]}]}
```

Bilder und Dokumente ohne Suchwort, jeweils mit ihren Anhängen:

```sh
total-recall search --type image,document
```

```text
image  2026-10-28 09:06  Höhenprofil prüfen  mara/kompass  claude:7d1e4c20-0010-4000-8000-000000000010  [human]
    [image image/png 956 B]
    attachments: image/png 956 B
image  2026-10-28 09:06  Höhenprofil prüfen  mara/kompass  claude:7d1e4c20-0010-4000-8000-000000000010  [human]
    Das Höhenprofil kippt nach Kilometer 40, siehe Screenshot und die Notizen zum Format im Anhang.
    attachments: image/png 956 B
document  2026-10-28 09:06  Höhenprofil prüfen  mara/kompass  claude:7d1e4c20-0010-4000-8000-000000000010  [human]
    [document application/pdf 342 B]
    attachments: application/pdf 342 B
document  2026-10-28 09:06  Höhenprofil prüfen  mara/kompass  claude:7d1e4c20-0010-4000-8000-000000000010  [human]
    Das Höhenprofil kippt nach Kilometer 40, siehe Screenshot und die Notizen zum Format im Anhang.
    attachments: application/pdf 342 B
```

`--tool` vergleicht ohne Rücksicht auf Groß- und Kleinschreibung und braucht kein `--type`; im JSON nennt `tool_name` das Tool (Demo-Archiv):

```sh
total-recall search sort --tool edit --limit 1 --json | jq -c '.[0] | {type, kind, tool_name}'
```

```text
{"type":"tool_call","kind":"tool_use","tool_name":"Edit"}
```

`tool_name` hat jeder Treffer der Event-Typen, bei allem außer Tool-Aufrufen ist es `null`. In der TUI hat `--tool` keine eigene Bedienung: Der Typ `tool_call` (`c` in der Typ-Zeile) zeigt die Aufrufe, das Werkzeug steht im Text des Treffers.

`actors` (seit v1.11.0) zählt bei den Treffern des Typs `event` **alle** Treffer der Suche je Actor, auch die, die `--limit` abschneidet: `human`, `agent`, `peer`, `automation` und `tool`, alle fünf Schlüssel immer, in jedem Treffer des Typs dasselbe Objekt (bei den feineren Typen `null`). Die Summe ist die Zahl der Treffer (mit `--limit 0`), so ist die Summe der Typen prüfbar (Demo-Archiv):

```sh
total-recall search Doku --limit 1 --json | jq -c '.[0] | {type, actors}'
```

```text
{"type":"event","actors":{"human":104,"agent":178,"peer":32,"automation":1,"tool":0}}
```

In der TUI steht dieselbe Zählung in der Statuszeile der Suche (`200 of 315 hits, limit reached [human 104, agent 178, peer 32, automation 1]`, siehe [Statuszeile](30-tui.md)). Im MCP-Tool `search` ist es dasselbe Feld.

Der Inhalt der Sicherungskopien (Claude Code legt vor jeder Bearbeitung eine Kopie der Datei an, siehe [Datei-Historie](../explanation/design.md)):

```sh
total-recall search smoothed --type file
```

```text
file  2026-10-28 09:09  /home/mara/src/kompass/route/elevation.go  Höhenprofil prüfen  claude:7d1e4c20-0010-4000-8000-000000000010
    package route // Climb sums up the ascent of a [smoothed] profile in meters: the raw // altitude of the last segment jumps, so the series is [smoothed] first. func Climb(p…
```

`file` hat keinen eigenen Index: Die Kopien der Sessions, auf die die Filter passen, werden gelesen und Wort für Wort verglichen. Gefunden werden nur Textdateien; Binärdateien haben keinen durchsuchbaren Text. Den ganzen Inhalt einer Kopie gibt `blob SHA256` aus.

**In der TUI** sind die Typen Umschalter in der Typ-Zeile der Suche, mit Taste und sichtbarem Zustand, per Maus klickbar; die Bedienung mit Screenshots steht unter [Typen und Projekt](30-tui.md#typen-und-projekt).

![Die Typ-Zeile der TUI mit allen Typen: jeder Umschalter zeigt seine Taste, ausgewählte stehen in Klammern](../assets/screenshots/search-types-all.png)

**JSON.** Ein flaches Objekt je Treffer. Jeder Treffer hat die Kernfelder `type`, `session_id`, `session_name`, `repo`, `project` (Name wie bei `stats --by project`), `ts` (UTC), `snippet` (Treffer in `[…]`) und `rank`, dazu die Felder seines Typs; innerhalb eines Typs ist jeder Schlüssel immer vorhanden. Skripte verzweigen über `type`.

| Typ | eigene Felder | Anmerkungen |
|---|---|---|
| `event` | `event_id`, `actor`, `input_kind`, `kind`, `tool_name` | `rank` FTS5, kleiner ist besser; ein Subagent zählt beim Projekt zu seiner Eltern-Session. Dieselben Felder haben `input`, `answer`, `tool_call`, `tool_result`, `image` und `document`; nur `type` ist der Typ des Treffers |
| `file` | `meta_id`, `path`, `sha256`, `media_type`, `bytes` | `ts` ist die Zeit des Datei-Historie-Eintrags, `rank` immer `0`; `path` ist die bearbeitete Datei (`null`, wenn der Eintrag sie nicht nennt), `sha256` die Kopie für `blob SHA256` |
| `session` | `harness`, `ended_at`, `events` | `ts` ist der Start, `snippet` der passende Name, Titel oder Agentenname, `rank` immer `0` |
| `memory` | `project_key`, `path`, `sha256` | `ts` ist die Zeit der aktuellen Fassung, `session_id` und `session_name` sind `null`; den Inhalt gibt `blob SHA256` aus |

Die Zeilen von `--by-session` fassen Event-Treffer zusammen und haben kein `type`.

## `timeline` { #timeline }

Die Events eines Zeitfensters über alle Sessions, älteste zuerst. Ohne weitere Option sind es die Nachrichten des Menschen: Der Befehl beantwortet „War der Abend nach 20:00 noch Arbeit, und woran?“ in einer Ausgabe, ohne Suchbegriff und ohne SQL.

```sh
total-recall timeline --since 2026-10-20T20:00 --until 2026-10-21T06:00
total-recall timeline --since 2026-10-20 --project kompass --json
total-recall timeline --since 2026-10-20 --until 2026-10-20 --actor all --all   # alles, auch Tool-Aufrufe
```

```text
LOCAL                UTC        SESSION   NAME                   PROJECT  TEXT
2026-10-20 20:31:00  18:31:00Z  7d1e02a6  Höhenprofil der Route  kompass  Benenne das Paket route/cache in route/tiles um.
2026-10-20 21:30:00  19:30:00Z  7d1e02a7  Flaky route cache test kompass  Zeig mir, wo die Steigung berechnet wird.
```

| Option | Bedeutung |
|---|---|
| `--since`, `--until` | Zeitfenster, lokale Zeit: `YYYY-MM-DD` oder `YYYY-MM-DDTHH:MM`. `--since` ist inklusiv, `--until` exklusiv; ein Datum als `--until` schließt den ganzen Tag ein. `--since` muss vor `--until` liegen, sonst ist es ein `usage`-Fehler (auch im MCP-Tool) |
| `--project P` | nur dieses Projekt: der Name wie bei [`stats --by project`](#stats-period), sonst ein Teil von Name, Pfad oder Remote-URL; Subagenten gehören zum Projekt ihrer Eltern-Session |
| `--repo R`, `--harness H`, `--host H`, `--tenant NAME`, `--name N`, `--account A`, `--account-group G` | Filter wie bei [`sessions`](#sessions); `--account`, `--account-group` und `--host` gelten für die Typen `event`, `file` und `session`, bei `--type memory` sind sie ein `usage`-Fehler; `--tenant` gilt seit v1.20.0 auch dort (der [Mandant des Gedächtnisses](#memory)) |
| `--actor A` | wessen Events: `human` (Default), `agent`, `peer`, `automation`, `tool` oder `all`; ein anderer Wert ist ein `usage`-Fehler mit den erlaubten Werten |
| `--all` | auch Tool-Aufrufe und -Ergebnisse, System- und Meta-Events; Default nur Nachrichten. Ohne ausdrückliches `--actor` gilt dann `--actor all` (der Default `human` hätte keine Tool-Aufrufe); ein gesetztes `--actor`, auch `human`, gewinnt |
| `--text-width N` | Zeichen des Textes je Event (Default 160, 0 = ganzer Text) |
| `--fields F` | nur diese Schlüssel der JSON-Events, kommagetrennt (Default und `all`: alle). Ein doppelter Name zählt einmal, Leerzeichen um die Namen zählen nicht, und ein leerer Wert (`--fields=`) ergibt alle Schlüssel, also die Ausgabe ohne `--fields`. Die Reihenfolge ist immer die des ganzen Objekts, ein unbekannter Name ist ein `usage`-Fehler mit den erlaubten. Wirkt nur im JSON |
| `--limit N` | höchstens die ältesten N Events (Default 0 = alle); ein abgeschnittenes Fenster steht auf stderr |

**JSON.** Eine Liste mit einem Objekt je Event, alle Schlüssel immer vorhanden: `event_id`, `ts` (UTC), `ts_local` (RFC 3339 in der konfigurierten Zeitzone), `session_id`, `session_name`, `project` (Name wie bei `stats --by project`), `repo`, `actor`, `input_kind` (bei menschlichen Eingaben `typed`, `pasted`, `bash` oder `remote`, sonst `null`, seit v1.6.0; [Schema](40-schema.md#input_kind)), `kind`, `text` (einzeilig, gekürzt), `text_chars` (Länge des ganzen Textes) und `text_truncated`. Gekürzt wird also nie unbemerkt.

**Die Zahlen stimmen.** Im selben Fenster listet `timeline` genau die Events, die [`stats`](#stats) als `human` zählt, insgesamt und je Projekt (`stats --period day --by project`). Ein Test prüft das gegen das Demo-Archiv, auch über die Seiten des MCP-Tools.

**MCP.** Das Tool `timeline` hat dieselben Parameter (`text_width` statt `--text-width`) und liefert die Liste in Seiten, siehe [MCP anbinden](../how-to/55-mcp-anbinden.md#seiten). Anders als die CLI schickt es als Default `fields=event_id,ts_local,session_id,project,actor,input_kind,kind,text,text_truncated`: Ohne `ts` (`ts_local` hat den Offset), `session_name`, `repo` und `text_chars`, die zusammen rund 40 % der Bytes eines Events ausmachen, trägt eine Seite etwa 45 % mehr Events, ein Tag mit `all` braucht entsprechend weniger Seiten ([#259](https://github.com/seletz/total-recall/issues/259)). `fields=all` bringt alle Schlüssel zurück; die Seiten sind dann byte-gleich die CLI-Ausgabe ohne `--fields`. Für einen Überblick über einen ganzen Tag empfiehlt sich `fields: "ts_local,actor,text"` mit `text_width: 80`: das sind die wenigsten Seiten. Sonst helfen weniger Felder, ein kleineres `text_width` oder ein engeres Fenster; der Hinweis (`hint`) jeder Seite sagt das. Im MCP gilt wie in der CLI: Ein doppelter Name zählt einmal, die Reihenfolge der Namen ist egal, ein leerer Wert (`fields: ""`) ergibt den MCP-Default (die kompakten Schlüssel oben, nicht alle) und `all` alle Schlüssel.

### Anhänge finden { #anhaenge-finden }

Bilder und Dokumente stehen in den Anhängen der Events ([`blob`](#blob)). In einem echten Archiv liegt nur ein kleiner Teil davon in Nachrichten des Menschen, der Rest in Tool-Ergebnissen (Screenshots). Mit `--has-attachment` findet man sie ohne Suchwort:

```sh
total-recall search --has-attachment                       # die neuesten Events mit Anhang
total-recall search --has-attachment=image --actor human   # Bilder, die der Mensch eingefügt hat
total-recall search layout --has-attachment=document       # Treffer zu „layout“ mit einem Dokument
total-recall sessions --has-attachment --project kompass   # Sessions mit Anhang
```

- **Art:** `image` sind die Medientypen `image/…`, `document` ist alles andere (PDF und so weiter), `any` beides. Bild und Dokument ergeben zusammen alle Anhänge.
- **Ohne Suchanfrage** listet `search --has-attachment` die Events mit Anhang, neueste zuerst (der Textausschnitt ist der Anfang des Textes), mit `--limit` wie sonst; mit `--by-session` ist eine Anfrage nötig. Ohne Anfrage und ohne den Filter ist `search` ein `usage`-Fehler.
- **Nachricht mit Bildern:** Eine Nachricht mit Bildern oder Dokumenten besteht aus mehreren Events einer Transkriptzeile: dem Text (der die Anhänge nur als `[Image #1]` nennt) und je einem Event je Anhang. Der Filter und `attachments` gehen wie die TUI über dieselbe Zuordnung: Ein Event ohne eigene Anhänge hat die der anderen Events seiner Zeile (gleiche Session, Zeit, Quelle und Position). Wer nach dem Text einer solchen Nachricht sucht und auf Anhänge filtert, findet also den Text, und `attachments` nennt die Anhänge der Nachricht. Die Art gilt für die so zugeordneten Anhänge.
- **JSON:** Jeder Event-Treffer hat `attachments` (die Anhänge des Events wie bei [`show`](#show): `sha256`, `media_type`, `bytes`, `position`, dazu `event_id`, das Event, an dem der Anhang hängt: beim Text einer Nachricht ein anderes als der Treffer; mit `--has-attachment=ART` nur die dieser Art, sonst alle, `[]` ohne) und `attachment_count` (ihre Zahl). Jede Session in `sessions --json` und jeder Session-Treffer hat `attachment_count`. Neue Felder, seit v1.7.0.
- **Text:** Unter einem Treffer mit Anhang steht `attachments: image/png 956 B, application/pdf 342 B`.
- **Die Zahlen stimmen:** Die eindeutigen Anhänge der Treffer (`event_id` und `position`, also die Zeilen von `event_blobs`) sind genau die Zeilen von `event_blobs`, insgesamt, je Art und als Summe über die Tage. Ein Paar aus Text- und Bild-Event zählt damit nicht doppelt, auch wenn beide Treffer sind und der Text die Anhänge der Nachricht zeigt: `attachment_count` pro Treffer zu addieren ergibt dann mehr. Die Summe von `attachment_count` über die Sessions ist dieselbe Zahl wie die Zeilen von `event_blobs`. Ein Test prüft das gegen das Demo-Archiv an der echten `--json`-Ausgabe, ein weiterer mit einer synthetischen Nachricht aus Text und Bildern.
- **MCP:** `search` und `sessions` haben `has_attachment` (`any`, `image`, `document`), `sessions` zusätzlich `actor` und `project`; `query` darf bei `search` fehlen, wenn `has_attachment` gesetzt ist. Die Seiten sind wie sonst byte-gleich die CLI-Ausgabe.

**Für die TUI.** Die Abfrage liegt im Store, die TUI braucht keine eigene: `SessionFilter.Attachment` (ein `*AttachmentFilter{Kind, Actor}`; `nil` filtert nicht) gilt für `Sessions`, `SearchTyped` (Event- und Session-Treffer) und `SearchBySession`. `SearchTyped` mit leerem `Text` und gesetztem `Attachment` liefert die neuesten Events (Typ `event`) beziehungsweise Sessions (Typ `session`) mit Anhang: genau die „leere Suche mit Filter“. Jeder Event-Treffer trägt `Event.Attachments` (Metadaten, passend zur Art), `SessionInfo.Attachments` zählt die Anhänge einer Session, `SessionFilter.Projects` schränkt Session-Listen auf Projekte ein. `ParseAttachmentKind` und `AttachmentKind.Matches` benennen und prüfen die Art.

## `stats` { #stats }

Kennzahlen für einen Zeitraum: insgesamt, je Tag, je Repo und je Wochentag × Stunde; mit [`--period`/`--by`](#stats-period) eine Zeitreihe, mit [`--workday`](#stats-workday) die erste und letzte Aktivität je Tag, mit [`--day`](#stats-day) ein Tag chronologisch mit Blöcken, Projekten und Arbeitszeit, mit [`--worktime`](#stats-worktime) die geschätzte Arbeitszeit je Tag und Kategorie, mit [`--tools`](#stats-tools) die Tool-Aufrufe der Agenten. Gezählt werden Sessions (mit mindestens einem menschlichen oder Agenten-Event im Bereich), menschliche und Agenten-Events. Tage und Stunden in lokaler Zeit.

```sh
total-recall stats                                   # aktueller Monat
total-recall stats --month 2026-10
total-recall stats --since 2026-10-01 --until 2026-10-15 --json
```

```text
2026-10-01 00:00 – 2026-10-31 23:59 (Europe/Berlin)
total: 120 sessions, 1310 human, 30544 agent events

DAY         SESSIONS  HUMAN  AGENT
2026-10-01  6         41     902
…

REPO                 SESSIONS  HUMAN  AGENT
seletz/total-recall  31        402    9120
…

human events per weekday × hour
     00  01  …  09  10  11  …
Mon  .   .   …  12  30  25  …
```

Die JSON-Ausgabe ist die Grundlage für `monthly_stats.py` im Vault:

```json
{
  "since": "2026-09-30T22:00:00.000Z",
  "until": "2026-10-31T23:00:00.000Z",
  "timezone": "Europe/Berlin",
  "total": {"sessions": 120, "human": 1310, "agent": 30544},
  "by_day": [{"day": "2026-10-01", "sessions": 6, "human": 41, "agent": 902}],
  "by_repo": [{"repo": "https://github.com/seletz/total-recall", "sessions": 31, "human": 402, "agent": 9120}],
  "by_weekday_hour": [{"weekday": 0, "day": "Mon", "hour": 0, "sessions": 0, "human": 0, "agent": 0}]
}
```

`by_weekday_hour` enthält immer alle 7 × 24 Zellen, `weekday` 0 ist Montag. `repo` ist die Remote-URL, sonst der Git-Root, sonst das Arbeitsverzeichnis.

#### Token: `--tokens` { #stats-tokens }

`tokens_in` eines Events ist die Summe aus frischer Eingabe, Cache-Schreiben und Cache-Lesen; die Preise dafür unterscheiden sich um den Faktor 10 bis 20. Seit Schema v9 ([#185](https://github.com/seletz/total-recall/issues/185)) stehen die Teile einzeln im Archiv ([Schema](40-schema.md#tabellen-und-views)). Die JSON-Ausgabe von `stats` hat sie immer, unter `tokens`; die Tabellen zeigen sie mit `--tokens`: nach den drei Tabellen eine Zeile `total` und eine je Tag, dann eine je Modell, mit den Spalten `INPUT`, `FRESH`, `CACHE WRITE`, `CACHE READ`, `UNSPLIT` und `OUTPUT` (kompakt: 1,2K, 3,4M, 5,6G). `--tokens` gehört zu den Tabellen und lässt sich nicht mit `--workday`, `--worktime`, `--period`, `--by` oder `--top` kombinieren.

```json
"tokens": {
  "events": 88416, "input": 25331165720, "fresh": 1675644, "cache_read": 24497809921,
  "cache_write": 542155856, "unsplit": 0, "output": 80000000,
  "by_day": [{"day": "2026-10-01", "events": 310, "input": 90000000, "fresh": 5000, "cache_read": 88000000, "cache_write": 2000000, "unsplit": 0, "output": 300000}],
  "by_model": [{"model": "claude-opus-5-5", "events": 4000, "input": 9700000000, "fresh": 76200, "cache_read": 9500000000, "cache_write": 100300000, "unsplit": 57300000, "output": 24100000}]
}
```

**Sessions ohne Tokens je Event** ([#446](https://github.com/seletz/total-recall/issues/446)). [Crush](../how-to/25-crush-anbinden.md#kosten-und-tokens) und [Vibe](../how-to/29-vibe-anbinden.md#tokens) speichern keine Tokens je Nachricht; ihre Sessions fehlen in allen Token-Summen. `tokens.without_event_tokens` (immer vorhanden, `[]` ohne solche) zählt je Harness die Sessions im Zeitraum mit Agenten-Events, von denen keines Tokens trägt, und `--tokens` druckt sie nach den Tabellen. Demo-Pool, letzte Oktoberwoche:

```sh
total-recall stats --since 2026-10-26 --until 2026-10-31 --tokens
```

```text
MODEL              INPUT   FRESH  CACHE WRITE  CACHE READ  UNSPLIT  OUTPUT
demo-large-5       6.5M    1.4K   486.3K       6.1M        0        77.3K
claude-sonnet-4-5  136.6K  5.3K   7.7K         123.6K      0        2.5K
demo-small-4       63.2K   45     21.8K        41.4K       0        2.4K

not in these sums, sessions with agent events but no tokens per event:
  claude: 39 sessions
  crush: 4 sessions (Crush keeps no tokens per event; show names its cost and the last step's tokens)
```

```json
"without_event_tokens": [{"harness": "crush", "sessions": 4}]
```

Was sie stattdessen festhalten, zeigt [`show`](#show). Dieselbe Zahl nennt das [Analyse-Tool](15-analyse.md#ohne-tokens) bei `usage` und `tokens`.

`input` ist immer `fresh + cache_read + cache_write + unsplit`. `unsplit` ist die Eingabe von Events, deren Aufteilung unbekannt ist, weil ihre Rohzeile fehlt (zu groß für `ingest.raw_max_bytes`, oder vor v1.3.0 gekürzt); `ingest --all --reread --rewrite-raw` holt sie aus den Transkripten nach, soweit die noch da sind. `output` enthält die Thinking-Tokens des Modells. Die Zahlen gelten für alle Events mit Token-Angaben, nicht nur für menschliche und Agenten-Events wie die Aktivitäts-Tabellen; `by_day` rechnet in lokaler Zeit, `by_model` zeigt `null` für Events ohne Modell. Eine Kostenschätzung gibt es nicht: Preise ändern sich je Modell und Vertrag.

### Zeitreihe: `--period`, `--by`, `--top` { #stats-period }

Mit `--period` oder `--by` liefert `stats` statt der drei Tabellen eine Zeitreihe: eine Zeile je Periode und, mit `--by`, je Projekt, Agent-Typ, Arbeitsverzeichnis, Login oder Account-Gruppe. Der Zeitraum kommt wie oben aus `--month` oder `--since`/`--until`; Periodengrenzen liegen in lokaler Zeit, Wochen sind ISO-Wochen ab Montag. Das ersetzt `monthly_stats.py` im Vault.

```sh
total-recall stats --period week --by project --since 2026-08-01 --until 2026-10-31
total-recall stats --period month --by agent --top 6 --json
total-recall stats --month 2026-10 --period day --by directory
total-recall stats --period month --by account --since 2026-09-01
total-recall stats --period month --by account-group --since 2026-09-01   # firma / privat
total-recall stats --account-group firma --month 2026-10                 # die Tabellen nur für eine Gruppe
total-recall stats --period month --since 2026-01-01          # nur je Monat, ohne Aufschlüsselung
total-recall stats --period month --by host --since 2026-10-01 --until 2026-10-31   # zentrales Archiv eines Pools
total-recall stats --period month --by tenant --since 2026-08-01 --until 2026-11-30   # je Mandant
```

Je Mandant (Demo-Archiv); `(review)` sind die Sessions der Prüfliste, die Schlüssel ergeben zusammen die Summe `*`:

```text
PERIOD   KEY       SESSIONS  HUMAN  AGENT
2026-08  acme      15        49     226
2026-08  globex    36        118    349
2026-08  privat    25        83     229
2026-09  acme      77        272    958
2026-09  globex    48        160    572
2026-09  privat    51        159    614
2026-09  (review)  1         1      1
2026-10  acme      108       351    1195
2026-10  globex    53        160    601
2026-10  privat    25        85     279
2026-10  (review)  1         1      2
total    acme      200       672    2379
total    globex    137       438    1522
total    privat    101       327    1122
total    (review)  2         2      3
total    *         440       1439   5026
```

Im zentralen Archiv eines Pools ([Agenten-Pool live abgleichen](../how-to/71-pool-live.md)) teilt `--by host` nach den Hosts; sie ergeben zusammen die Summe:

```text
PERIOD   KEY     SESSIONS  HUMAN  AGENT
2026-10  host-a  117       371    1269
2026-10  host-b  70        226    808
total    host-a  117       371    1269
total    host-b  70        226    808
total    *       187       597    2077
```

| Option | Bedeutung |
|---|---|
| `--period day\|week\|month` | Breite der Perioden. Ohne `--by` eine Zeile je Periode mit Sessions, human- und agent-Events, leere Perioden mit 0, zuletzt eine Zeile `total` für den ganzen Zeitraum |
| `--by project\|agent\|directory\|account\|account-group\|host\|tenant` | zusätzlich je Periode nach Schlüssel aufschlüsseln; ohne `--period` gilt `day`. `project`: Projektname, zuerst aus den Definitionen [`[[project]]`](20-konfiguration.md#project) (die erste passende gewinnt; mehrere Repositories mit derselben Definition sind ein Schlüssel, auch für `--top`), sonst der Basisname des Git-Roots (bei gleichen Namen so viele übergeordnete Verzeichnisse wie nötig), Worktrees zählen zum Hauptrepository. Verzeichnisse ohne Repository erscheinen als Pfad, im Text mit `~` für das Home-Verzeichnis (`~/notes`), in JSON als voller Pfad (`/Users/me/notes`), damit Skripte nicht vom Home des Aufrufers abhängen. `agent`: `claude main` oder `claude subagent`. `directory`: Arbeitsverzeichnis. `account`: das Login, auf dem die Session lief, also der Account **in einer Organisation** (ein Einzel- und ein Team-Abo derselben Person haben dieselbe Account-ID und sind zwei Schlüssel), mit dem Namen aus der [Konfiguration](20-konfiguration.md#accounts), sonst `<account_id>/<organization_id>`; Sessions ohne Login (vor Claude Code 2.1.317 bzw. vor einem `ingest --reread`) stehen unter `unknown`. `account-group`: die Gruppe des Logins; Logins ohne Gruppe stehen unter `ungrouped`, Sessions ohne Login unter `unknown`. `host`: der Host eines Pools, im [zentralen Archiv](../how-to/71-pool-live.md) der Host, von dem die Session kam (eine hier eingelesene Session: der Host des Archivs). `tenant`: der [Mandant](#tenant) der Session; Sessions auf der Prüfliste stehen unter `(review)`, nicht zugeordnete unter `(none)`. Jede Session hat genau einen Schlüssel, die Schlüssel ergeben also zusammen den Gesamtwert ohne `--by`. Subagent-Sessions zählen bei `project`, `directory`, `account` und `account-group` zu ihrer Eltern-Session |
| `--account-group G` | nur die Logins dieser Gruppe, in den drei Tabellen wie in der Zeitreihe (auch `--tokens`); nicht mit `--tools`, `--workday`, `--worktime` oder `--day` |
| `--host H` | nur die Sessions dieses Hosts eines Pools (wie bei [`sessions`](#sessions)), in den drei Tabellen wie in der Zeitreihe (auch `--tokens`); nicht mit `--tools`, `--workday`, `--worktime` oder `--day` |
| `--tenant NAME` | nur die Sessions dieses [Mandanten](#tenant), in den drei Tabellen wie in der Zeitreihe (auch `--tokens`); mit [`--worktime`](#stats-worktime) die Arbeitszeit dieses Mandanten allein, mit [`--workday`](#stats-workday) seine Tage allein; nicht mit `--tools` oder `--day` (seit v1.17.0) |
| `--harness NAME` | nur die Sessions dieser Harness (`claude`, `claude-ai`, `cowork`, `crush`, `opencode`, `vibe`), in den drei Tabellen wie in der Zeitreihe (auch `--tokens`); mit [`--worktime`](#stats-worktime) die Arbeitszeit dieser Harness allein, mit [`--workday`](#stats-workday) ihre Tage allein; nicht mit `--tools` oder `--day`. Die Harnesses zusammen ergeben die Zahlen ohne Filter (nicht bei `--worktime`, siehe dort). In der TUI der [Harness-Filter](30-tui.md#harness-filter) (seit v1.20.0) |
| `--top N` | nur mit `--by`: die N größten Schlüssel über den ganzen Zeitraum, der Rest je Periode als `other` (immer zuletzt). Default 0 = alle |

Die Textausgabe ist ein Langformat ohne Kopfzeilen über der Tabelle, damit sie sich mit `sort`, `awk` oder `column` weiterverarbeiten lässt. Mit `--by` erscheint je Periode nur, was Aktivität hat; Schlüssel sind nach Gesamtvolumen sortiert, `other` zuletzt. Den Schluss bilden Zeilen mit der Periode `total`: ohne `--by` eine für den Zeitraum, mit `--by` eine je Schlüssel und eine über alle Schlüssel (KEY `*`).

`SESSIONS` zählt zweierlei: In einer Periodenzeile zählt jede Session, die in der Periode aktiv war; eine Session über drei Tage steht bei `--period day` in drei Zeilen. In den `total`-Zeilen zählt jede Session im Zeitraum genau einmal. Die Summe der Periodenzeilen ist deshalb meist größer als `total`. `HUMAN` und `AGENT` sind in beiden Fällen einfache Summen.

```text
PERIOD    KEY           SESSIONS  HUMAN  AGENT
2026-W40  total-recall  12        240    4100
2026-W40  infra         3         31     410
2026-W40  ~/notes       2         18     95
2026-W41  total-recall  9         180    3300
total     total-recall  18        420    7400
total     infra         3         31     410
total     ~/notes       2         18     95
total     *             23        469    7905
```

JSON hat immer dieselben Felder. `since`/`until` sind der gefilterte Zeitraum in UTC, `start` der Periodenbeginn in UTC, `label` die Periode in lokaler Zeit (`2026-10-05`, `2026-W41`, `2026-10`). Jede Periode des Zeitraums ist enthalten, auch leere; `sessions`, `human`, `agent` auf Periodenebene sind die Summe über alle Schlüssel. `cells` enthält nur Schlüssel mit Aktivität. `total` ist der ganze Zeitraum, `by_key` dasselbe je Schlüssel in der Reihenfolge von `keys`; dort zählt `sessions` jede Session einmal, in den Perioden einmal je Periode mit Aktivität. Ohne `--by` sind `by` leer, `keys`, `by_key` und `cells` leere Listen.

```json
{
  "since": "2026-09-30T22:00:00.000Z",
  "until": "2026-10-31T23:00:00.000Z",
  "timezone": "Europe/Berlin",
  "period": "week",
  "by": "project",
  "keys": ["total-recall", "infra", "other"],
  "total": {"sessions": 23, "human": 469, "agent": 7905},
  "by_key": [
    {"key": "total-recall", "sessions": 18, "human": 420, "agent": 7400},
    {"key": "infra", "sessions": 3, "human": 31, "agent": 410},
    {"key": "other", "sessions": 2, "human": 18, "agent": 95}
  ],
  "buckets": [
    {
      "start": "2026-10-04T22:00:00.000Z",
      "label": "2026-W41",
      "sessions": 12, "human": 240, "agent": 4100,
      "cells": [
        {"key": "total-recall", "sessions": 9, "human": 180, "agent": 3300},
        {"key": "infra", "sessions": 3, "human": 60, "agent": 800}
      ]
    }
  ]
}
```

### Tool-Nutzung: `--tools`, `--by`, `--path` { #stats-tools }

Mit `--tools` zählt `stats` statt der Aktivität die `tool_use`-Events: wie oft die Agenten welches Tool aufgerufen haben (`Bash`, `Read`, `Edit`, MCP-Tools, …). Der Zeitraum kommt wie oben aus `--month` oder `--since`/`--until`. `--by day|session|repo|project` gruppiert (`repo` und `project` wie bei den anderen Statistiken, Subagenten zählen bei `project` für ihre Hauptsession); `--top N` fasst die kleinsten Gruppen in `other` zusammen; ohne `--by` kürzt es `by_tool` auf die N meistgenutzten Tools, der Rest steht als ein Eintrag `other` (zuletzt, nur wenn es mehr als N Tools gibt). **Die Gruppen ergeben immer die Gesamtzahl**, ebenso die Tools einschließlich `other`: nichts fällt weg, auch mit `--top` nicht. `--tools` lässt sich nicht mit `--workday`, `--worktime`, `--tokens` oder `--period` kombinieren; `--by` hat hier die Werte `day`, `session`, `repo`, `project` (nicht die der Zeitreihe).

```sh
total-recall stats --tools --month 2026-10                      # Aufrufe je Tool
total-recall stats --tools --by day --since 2026-10-01           # je Tag und Tool
total-recall stats --tools --by project --top 5 --json
total-recall stats --tools --path '*/internal/store/*' --json    # nur Aufrufe auf dieses Verzeichnis
total-recall stats --tools --path '*/internal/store/*' --path-in all   # auch Nachrichten und Prompts mit dem Pfad
```

```json
{
  "since": "2026-09-30T22:00:00.000Z", "until": "2026-10-31T23:00:00.000Z", "timezone": "Europe/Berlin",
  "by": "day", "path": null, "path_in": null, "total": 412,
  "by_tool": [{"tool": "Bash", "count": 230}, {"tool": "Read", "count": 120}, {"tool": "Edit", "count": 62}],
  "groups": [{"key": "2026-10-01", "count": 40, "by_tool": [{"tool": "Bash", "count": 25}, {"tool": "Edit", "count": 15}]}]
}
```

`by`, `path` und `path_in` sind `null` ohne die Flags (`path_in` ist mit `--path` immer `"paths"` oder `"all"`), `groups` ist dann leer. Tage laufen chronologisch, alle anderen Gruppen nach Anzahl absteigend, `other` zuletzt; die Tools einer Liste ebenso nach Anzahl, dann nach Name. Ein `tool_use` ohne Toolnamen zählt als `unknown`.

**`--path GLOB` und seine Grenzen.** Der Filter prüft die *Argumente* des Aufrufs, so wie das Archiv sie speichert: im Event steht von der Eingabe des Tools nur ein Text (`events.text`), nicht die ganze Eingabe. Es ist das erste vorhandene Feld aus `command`, `file_path`, `path`, `url`, `query`, `pattern`, `description`, `prompt`, `message`, `skill`, sonst das JSON der Eingabe, **auf 1 KiB gekürzt**. Daraus folgt:

- **Welche Tools geprüft werden: `--path-in`.** Standard ist `--path-in paths`: der Glob wird nur auf Aufrufe von Tools geprüft, deren Argument ein Pfad, ein Pfadmuster oder ein Befehl ist: `Bash` (`command`), `Read`, `Edit`, `MultiEdit`, `Write` (`file_path`), `Glob`, `Grep` (`path`, sonst `pattern`) und `LS` (`path`), bei Crush und OpenCode `bash` und `shell` (`command`), `read`, `view`, `edit`, `multiedit`, `write`, `download` (`file_path`), `glob`, `grep` (`path`, sonst `pattern`), `list` und `ls` (`path`), bei Vibe `file_system.bash` und `process.start` (`command`), `file_system.read_file` und `file_system.write_file` (`path`) und `file_system.edit` (`file_path`). Eine Nachricht an eine andere Session (`SendMessage`), ein Prompt für einen Sub-Agenten (`Task`), eine URL (`WebFetch`), eine Suchanfrage oder ein MCP-Tool nennen einen Pfad oft nur im Text und zählen deshalb **nicht** als Arbeit an dieser Datei. `--path-in all` prüft wie in v1.6.0 jeden Aufruf. Die Liste steht an einer Stelle im Code (`store.PathTools`). Weil das Archiv nur den *einen* Text je Aufruf speichert, nicht den Namen des Feldes, entscheidet der Toolname, nicht das Feld: ein `Grep` ohne `path` zählt mit seinem Muster, `NotebookEdit` fehlt (sein Pfad steht nicht unter den gespeicherten Feldern), und ein MCP-Tool, das wirklich Dateien bearbeitet, braucht `--path-in all`. `--path-in` verlangt `--path`; ohne `--path` zählt `--tools` alle Aufrufe.
- **Datei-Tools** (`Read`, `Edit`, `Write`, …): der Glob muss auf den **ganzen** Pfad passen, also `*/internal/store/*` oder `/home/me/proj/*.go`, nicht `internal/store`. SQLite-GLOB: `*`, `?` und `[a-z]` (auch über `/` hinweg), Groß- und Kleinschreibung zählt.
- **Bash** (ebenso `bash`, `shell` und die Befehle von Vibe): der Glob darf **irgendwo im Befehl** passen (der Filter setzt `*` davor und dahinter). `--path /w/app` findet `ls /w/app/src` und `git -C /w/app status`, aber auch `echo /w/app`. Ob der Pfad Ziel oder nur Teil eines Arguments ist, erkennt der Filter nicht; Pfade in Variablen, Shell-Expansion (`$HOME`, `~`, relative Pfade nach einem `cd`) und Pipes über mehrere Verzeichnisse werden nicht aufgelöst.
- **Lange Befehle**: ein Pfad hinter der 1-KiB-Grenze wird nicht gefunden. Wer das Original braucht, liest es mit `sql` aus `raw_text(raw)` (nur mit `store_raw`).
- **Andere Tools** (nur mit `--path-in all`: `WebFetch`, `Task`, MCP-Tools, …) werden auf ihr erstes bekanntes Feld oder ihr JSON als Ganzes geprüft; ein Glob wie `*pfad*` trifft dort zuverlässiger als ein genauer Pfad.
- Die Pfade stehen so im Archiv, wie der Agent sie geschrieben hat (maskiert wie jeder Text); es gibt keine Normalisierung zwischen absolut und relativ.

In der TUI gibt es keine Auswertung der Tool-Aufrufe; dort zeigt ++shift+t++ (`T`) die einzelnen Aufrufe in der [Session](30-tui.md).

### Arbeitszeit: `--workday` { #stats-workday }

Mit `--workday` zeigt `stats` je Tag die **erste und letzte Aktivität**, die Spanne dazwischen und die Differenz zum Tagessoll: ein Notnagel, wenn das Ein- oder Ausstempeln vergessen wurde. Dieselbe Ansicht hat die [TUI](30-tui.md#aktivitat) als Reiter „activity“.

```sh
total-recall stats --workday                          # diese Woche
total-recall stats --workday --range last-week
total-recall stats --workday --range last-month --json
total-recall stats --workday --since 2026-10-01 --until 2026-10-15 --all-events
```

```text
2026-10-26 04:00 – 2026-11-02 03:59 (Europe/Berlin, day starts 04:00, human events only)
core hours 09:00-17:00, target 8h00m per workday, holidays Baden-Württemberg

DATE        DAY  FIRST  LAST   SPAN    DIFF     HOLIDAY
2026-10-26  Mon  09:39  17:57  8h18m   +0h18m   -
2026-10-27  Tue  09:41  20:15  10h34m  +2h34m   -
2026-10-28  Wed  09:02  21:53  12h51m  +4h51m   -
2026-10-29  Thu  21:20  21:46  26m     -7h34m   -
2026-10-30  Fri  09:29  22:18  12h49m  +4h49m   -
2026-10-31  Sat  10:35  22:17  11h42m  +11h42m  -
2026-11-01  Sun  -      -      -       -        Allerheiligen

total: 6 days with activity, 56h40m · target 40h00m (5 workdays × 8h00m) · balance +16h40m · 1 holiday
```

| Option | Bedeutung |
|---|---|
| `--range today\|this-week\|last-week\|this-month\|last-month` | Zeitraum relativ zu jetzt. Wochen sind ISO-Wochen ab Montag. Nur mit `--workday`, nicht zusammen mit `--since`/`--until`/`--month` |
| `--since`, `--until`, `--month` | wie oben; ein Datum meint den ganzen Tag ab der Tagesgrenze, `--until` einschließlich. Ohne Zeitraum gilt `this-week` |
| `--all-events` | eigene Nachrichten und Agent-Events zählen wie die Aktivitätsstatistik. Standard sind nur eigene Nachrichten (`human events only`): Agent-Events laufen nachts weiter und dehnen die Spanne. Den Standard setzt `count` in [`[work]`](20-konfiguration.md#work) |
| `--human-only` | veraltet, da Standard; wird noch angenommen (mit Hinweis auf stderr) und setzt auch bei `count = "all"` auf eigene Nachrichten |
| `--blocks` | je Tag die **Aktivitätsblöcke** statt nur erster und letzter Aktivität, siehe unten. Nur mit `--workday` |
| `--projects` | je Tag und im Zeitraum die gezählten Events **je Projekt**, siehe unten. Nur mit `--workday` |
| `--tenant NAME` | nur die Events in Sessions dieses [Mandanten](#tenant) (seit v1.17.0), auch mit `--blocks` und `--projects`: erste und letzte Aktivität, Spanne und Blöcke des Mandanten allein, wie die [Aktivität der TUI](30-tui.md#mandanten) mit Mandanten-Filter. Die Kopfzeile sagt `human events of tenant NAME only`, JSON hat `tenant` (ohne `--tenant` `null`) |
| `--harness NAME` | nur die Events in Sessions dieser Harness (seit v1.20.0); die Kopfzeile sagt `events of harness NAME`, JSON hat `harness` (ohne `--harness` `null`) |

**Tagesgrenze.** Ein Tag beginnt um `day_start` aus der [Konfiguration](20-konfiguration.md#day_start), Standard 04:00 Ortszeit. Aktivität davor zählt zum Vortag und steht als `01:30 (+1)` in der Spalte; deshalb beginnt auch der Zeitraum um 04:00. `today` kurz nach Mitternacht ist noch der Vortag. Die Spanne ist die verstrichene Zeit, auch über eine Zeitumstellung hinweg. Alle Tage des Zeitraums erscheinen, Tage ohne Aktivität mit `-`.

**Soll.** Kernzeit und Tagessoll kommen aus [`[work]`](20-konfiguration.md#work), Standard 09:00–17:00 und 8 h. `DIFF` ist die Spanne minus Soll an Arbeitstagen mit Aktivität; Wochenende und Feiertage haben kein Soll, dort ist die ganze Spanne die Differenz. Die Summenzeile nennt das Soll als Tagessoll × **Arbeitstage des Zeitraums**: Montag bis Freitag ohne Feiertage, mit oder ohne Aktivität, aber nur bis heute (im laufenden Monat zählen künftige Tage noch nicht). Ein Tag ohne Aktivität an einem Arbeitstag drückt den Saldo also um ein Tagessoll (Urlaub und ein vergessener Tag sind nicht zu unterscheiden), ein Feiertag nicht. Die Kernzeit ist in der Textausgabe nur eine Angabe; wo die Aktivität liegt, zeigt die TUI.

**Feiertage.** Gesetzliche Feiertage kommen aus `bundesland` in [`[work]`](20-konfiguration.md#work), Standard Baden-Württemberg; die Kopfzeile nennt die Region, die Spalte `HOLIDAY` den Namen, die Summenzeile die Anzahl. Ein unbekanntes Bundesland fällt auf die bundesweiten Feiertage (`Deutschland`) zurück.

JSON hat je Tag die Zeiten in UTC (`first`, `last`) und als Ortszeit (`first_local`, `last_local`, mit `(+1)`), die Spanne in Sekunden, `weekend`, `holiday` (Name oder `""`), Soll und Differenz in Sekunden (`target_seconds`, `diff_seconds`, beide 0 ohne Aktivität) und die Zähler. Oben stehen `human_only`, `work_hours`, `target_seconds` und `holiday_region`, in `total` die Arbeitstage des Zeitraums (`workdays`), die Feiertage (`holidays`), das Soll und der Saldo (`balance_seconds`). Ein Tag ohne Aktivität hat leere Zeiten und Nullen.

```json
{
  "since": "2026-10-26T03:00:00.000Z",
  "until": "2026-11-02T03:00:00.000Z",
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "human_only": true,
  "tenant": null,
  "work_hours": "09:00-17:00",
  "target_seconds": 28800,
  "holiday_region": "Baden-Württemberg",
  "days": [
    {
      "day": "2026-10-27", "weekday": "Tue",
      "first": "2026-10-27T08:03:00.000Z", "last": "2026-10-28T00:30:00.000Z",
      "first_local": "09:03", "last_local": "01:30 (+1)",
      "span_seconds": 59220, "weekend": false, "holiday": "",
      "target_seconds": 28800, "diff_seconds": 30420,
      "sessions": 3, "human": 41, "agent": 0
    }
  ],
  "total": {"days": 5, "workdays": 5, "holidays": 1, "span_seconds": 150000, "target_seconds": 144000, "balance_seconds": 6000}
}
```

**Blöcke.** `--blocks` zerlegt die Spanne jedes Tags in Blöcke, etwa für eine Anwesenheitsbuchung: 07:48–09:05 und 11:24–12:40 statt 07:48–12:40. Eine Lücke zwischen zwei gezählten Events **über** `block_gap` in [`[work]`](20-konfiguration.md#work) (Standard `30m`) beendet einen Block; eine Lücke von genau `block_gap` tut es nicht. Gezählt wird wie sonst bei `--workday` (`count`, `--all-events`), die Tagesgrenze gilt auch hier: Blöcke über Mitternacht gehören zum Tag davor, bis `day_start`. Ein einzelnes Event ist ein Block von 0 s. Die Tabelle bekommt die Spalten `BLOCKS` (`08:12-09:05 11:24-12:40`), `WORK` (Summe der Blöcke) und `BREAKS` (Summe der Pausen dazwischen); `WORK` plus `BREAKS` ist immer die Spanne, und der Zeitraum wird nie gekürzt.

```json
"blocks": [
  {"start": "2026-10-27T06:48:00.000Z", "end": "2026-10-27T08:05:00.000Z", "start_local": "07:48", "end_local": "09:05", "seconds": 4620, "events": 18, "single": false},
  {"start": "2026-10-27T10:24:00.000Z", "end": "2026-10-27T11:40:00.000Z", "start_local": "11:24", "end_local": "12:40", "seconds": 4560, "events": 23, "single": false}
],
"block_seconds": 9180, "break_seconds": 8340
```

Im JSON hat jeder Tag mit `--blocks` `blocks` (leer ohne Aktivität), `block_seconds` und `break_seconds`; oben steht `block_gap_seconds`, in `total` die Summen `block_seconds` und `break_seconds` über alle Tage. Ohne `--blocks` fehlen diese Felder. Im [MCP-Tool](#mcp) `stats` heißt der Parameter `blocks`.

**Projekte.** `--projects` ergänzt je Tag, wie viel von welchem Projekt gearbeitet wurde: dieselben Zahlen wie die Projektfarben und die Legende der [Aktivitätsansicht](30-tui.md#aktivitat) der TUI (`store.ProjectDays`), unter denselben Regeln (`day_start`, `count`, `--all-events`, `[[project]]`). Die Einheit sind **gezählte Events** (Mensch, mit `--all-events` auch Agent), dazu `minutes`, die Minuten mit mindestens einem davon. Wer sie selbst aus `timeline` zählt, kommt auf andere Zahlen (Viertelstunden oder Zeichenzellen statt Events).

```json
"projects": [
  {"key": "kompass", "name": "kompass", "dir": false, "color": "#4c78d0", "events": 42, "minutes": 31},
  {"key": "/home/mara/notizen", "name": "~/notizen", "dir": true, "color": null, "events": 6, "minutes": 5}
]
```

Jeder Tag hat `projects` (leer ohne Aktivität), oben steht `projects` für den ganzen Zeitraum; beide nach `events` absteigend, dann nach `key`. `key` ist der Projektschlüssel (der Name aus `[[project]]`, sonst Git-Root oder Verzeichnis), `name` der Anzeigename, `color` die konfigurierte Farbe als `#rrggbb` (`null` für die automatische) und `dir` wahr für ein Verzeichnis ohne Repository. **Summe = Teile:** Die `events` der Projekte eines Tags ergeben `human` + `agent` des Tags, die Summen im Zeitraum die der Tage; ein Test prüft das an der echten `--json`-Ausgabe des Demo-Archivs, mit und ohne `--all-events`. Die Textausgabe bekommt die Spalte `PROJECTS` (`kompass 42 · wetterwarte 7`). Ohne `--projects` fehlen die Felder.

**Einzelne Nachrichten.** Eine einzelne Nachricht nach einer langen Pause ergibt einen Block von 0 Sekunden: für eine Anwesenheitsbuchung Rauschen. Damit der Aufrufer ihn erkennt, ohne Events nachzuzählen, hat jeder Block `events` (die Zahl der gezählten Events darin) und `single` (`true`, wenn es genau eins ist). Die Sekunden bleiben unverändert, es gibt keinen Mindestwert, nichts fällt weg. Zwei Events mit derselben Zeit sind ein Block von 0 Sekunden mit `events: 2`, kein einzelner. Es gilt immer: Pro Tag ergeben die `events` aller Blöcke genau `human` plus `agent` des Tags, und `block_seconds` plus `break_seconds` die Spanne. Alle Sekunden sind ganze Sekunden: Die Blockgrenzen werden nach der ersten Aktivität des Tags auf ganze Sekunden abgerundet, bevor die Dauern gebildet werden, daher ist `block_seconds` exakt die Summe der `seconds` der Blöcke und `block_seconds` plus `break_seconds` exakt `span_seconds` (auch bei Zeitstempeln mit Millisekunden), in `total` genauso. Die Tabelle zeigt einen einzelnen Block nur mit der Uhrzeit und einem `*` (`15:00*`) und erklärt das Zeichen unter der Tabelle.

`--workday` lässt sich nicht mit `--period`, `--by`, `--top` oder `--worktime` kombinieren.

**In der TUI.** Die Zahlen von `--projects` sind die Farben und die Legende der [Aktivitätsansicht](30-tui.md#aktivitat): `total-recall tui activity` (oder `3`), dann `p` (die Taste steht in der Hilfe `?`). Die Balken wechseln in Projektfarben, jedes Segment zeigt das Projekt mit den meisten Nachrichten, die Legende nennt je Projekt Farbe, Zeichen und Zahl der Nachrichten (`events` der Ausgabe). `p` noch einmal schaltet zurück. Die Textspalte `PROJECTS` hat in der TUI keine eigene Tabelle; die Legende ist ihr Gegenstück.

![`stats --workday --projects` in der TUI: Balken in Projektfarben, rechts die Legende mit den Nachrichten je Projekt](../assets/screenshots/activity-projects.png)

*`stats --workday --projects` in der TUI: Balken in Projektfarben, rechts die Legende mit den Nachrichten je Projekt*

### Ein Tag chronologisch: `--day` { #stats-day }

Mit `--day DATUM` (`YYYY-MM-DD`, `today` oder `yesterday`) zeigt `stats` **einen Tag in zeitlicher Reihenfolge**: für Zeitbuchung und Tagesabschluss, und dieselbe Ansicht wie die [Tagesansicht der TUI](30-tui.md#tagesansicht). Es gibt keine zweite Rechnung: Kopf und Blöcke sind die Zahlen von [`--workday --blocks`](#stats-workday), die Zeiten je Projekt die von [`--worktime`](#stats-worktime), für denselben Tag und unter denselben Regeln (`day_start`, `count`, `block_gap`, `[worktime]`, `[[project]]`).

```sh
total-recall stats --day 2026-10-29
total-recall stats --day yesterday --json
total-recall stats --day today --all-events
```

```text
Thu 2026-10-29 (Europe/Berlin, day starts 04:00, human events only)
first 21:20 · last 21:46 · span 26m · work 26m · breaks 0s
target 8h00m · diff -7h34m
events 5 human, 0 agent · working time 29m (rounded 45m)

1. 21:20-21:46  26m  5 events (5 human, 0 agent)  kompass 26m, wetterwarte 0s
     21:20-21:30  wetterwarte  CSV-Export der Messwerte  (2 human, 0 agent)
     21:30-21:41  kompass  Worker koordinieren  (2 human, 0 agent)
     21:46-21:46  kompass  Lint-Fix im Worker  (1 human, 0 agent)

PROJECT      TIME  ROUNDED  HUMAN  AGENT
kompass      26m   30m      3      0
wetterwarte  3m    15m      2      0

CATEGORY     TIME  ROUNDED
kompass      26m   30m
wetterwarte  3m    15m
total        29m   45m

rounded is per category (rounding_scope category): the rounded times of the projects do not add up to the day, the categories do
```

Die Textausgabe hat den Kopf (erste und letzte Aktivität, Spanne, `work` als Summe der Blöcke, `breaks` als Summe der Pausen, Soll und Differenz, Events nach Mensch und Agent, Arbeitszeit roh und gerundet), je Block eine Zeile mit Start, Ende, Dauer, Events und den Projekten mit ihrer Zeit, darunter die Sessions des Blocks, zwischen den Blöcken die Pause, und am Ende die Projekte des Tags. Ein einzelnes Event ist ein Block von 0 s und trägt `*` statt eines Endes. `--all-events` zählt wie bei `--workday` auch Agent-Events (Standard: `count` in [`[work]`](20-konfiguration.md#work)); `--day` lässt sich nicht mit `--workday`, `--worktime`, `--blocks`, `--tools`, `--tokens`, `--period`, `--by`, `--top`, `--range`, `--month`, `--since` oder `--until` kombinieren.

**Zeit je Projekt im Block.** Die Sekunden eines Blocks verteilen sich auf die Projekte seiner Events: Das Intervall vor einem Event zählt für das Projekt dieses Events, das erste Event eines Blocks für keines, so wie `--worktime` die Lücke dem Projekt der späteren Nachricht gibt. Die Sekunden der Projekte eines Blocks ergeben deshalb immer genau dessen `seconds`.

**JSON.** Der Kopf hat die Felder eines Tags von `--workday --blocks` (`first`, `last`, `first_local`, `last_local`, `span_seconds`, `target_seconds`, `diff_seconds`, `block_seconds`, `break_seconds`, `weekend`, `holiday`, `sessions`, `human`, `agent`) und `block_gap_seconds`. `blocks` hat je Block `start`, `end`, `start_local`, `end_local`, `seconds`, `events`, `single`, dazu `pause_seconds` (die Lücke davor, 0 beim ersten), `human`, `agent`, `projects` (`project`, `seconds`, `human`, `agent`) und `sessions` (`id`, `title`, `project`, `first_event`, `start`, `end`, `human`, `agent`). `worktime` hat `raw_seconds` und `rounded_seconds` des Tags und die Rundung (`grid_seconds`, `rounding`, `rounding_scope`), `categories` die Kategorien des Tags wie `--worktime` sie nennt (`category`, `raw_seconds`, `rounded_seconds`), `projects` je Projekt `raw_seconds`, `rounded_seconds`, `human` und `agent`, absteigend nach Zeit. **Summierbar sind die Kategorien, nicht die gerundeten Projekte:** Bei `rounding_scope = "category"` (Standard) wird die Summe einer Kategorie einmal gerundet, das `rounded_seconds` eines Projekts ist dessen Zeit für sich gerundet, und diese Werte ergeben zusammen mehr als die Tageszeit. Wer die gerundete Tageszeit oder Buchungen je Kategorie braucht, nimmt `categories` (oder `worktime.rounded_seconds`); die rohen Sekunden der Projekte summieren sich dagegen zur rohen Tageszeit. Die Textausgabe zeigt unter den Projekten die Kategorien mit Summenzeile. Es gilt immer, und ein Test prüft es auf dem Demo-Archiv:

- die Blöcke ergeben `block_seconds`, Blöcke plus Pausen die Spanne (`span_seconds`);
- die Projekte eines Blocks ergeben seine `seconds`, ihre Events seine `events`;
- `human` plus `agent` der Blöcke und der Projekte ergeben die Events des Tags;
- die Projekte ergeben `worktime.raw_seconds`, und das ist die Tageszeit von `--worktime`;
- die Kategorien ergeben `worktime.raw_seconds` und `worktime.rounded_seconds` und sind gleich den Zellen von `--worktime` für den Tag (das gerundete `rounded_seconds` je Projekt ist nicht summierbar, siehe oben);
- alles ist gleich der Ausgabe von `--workday --blocks` und `--worktime` für denselben Tag.

Im [MCP-Tool](#mcp) `stats` heißt der Parameter `day`.

### Arbeitszeit je Projekt: `--worktime` { #stats-worktime }

Mit `--worktime` schätzt `stats` die **aktive Arbeitszeit je Tag und Kategorie** aus deinen eigenen Nachrichten, als Grundlage für Stundenzettel: roh und gerundet, mit den beteiligten Projekten und Sessions. Das Rezept dazu: [Stundenzettel füllen](../how-to/45-stundenzettel.md).

```sh
total-recall stats --worktime                         # diese Woche
total-recall stats --worktime --range last-week
total-recall stats --worktime --range last-month --sessions
total-recall stats --worktime --range last-week --summary
total-recall stats --worktime --since 2026-10-26 --until 2026-10-30 --json
```

```text
2026-10-26 04:00 – 2026-10-31 03:59 (Europe/Berlin, day starts 04:00, human events only)
gaps up to 20m count in full, longer ones 3m · rounded up to 15m per category and day · holidays Baden-Württemberg
a lower bound: meetings and work without an agent leave no messages

DATE        DAY  CATEGORY     RAW    ROUNDED  HOLIDAY
2026-10-26  Mon  fahrtenbuch  45m    45m      -
2026-10-26  Mon  kompass      2h32m  2h45m    -
2026-10-26  Mon  wetterwarte  26m    30m      -
2026-10-27  Tue  fahrtenbuch  55m    1h00m    -
2026-10-27  Tue  kompass      3h13m  3h15m    -
2026-10-27  Tue  wetterwarte  8m     15m      -
2026-10-28  Wed  fahrtenbuch  5m     15m      -
2026-10-28  Wed  kompass      2h52m  3h00m    -
2026-10-28  Wed  wetterwarte  53m    1h00m    -
2026-10-29  Thu  kompass      26m    30m      -
2026-10-29  Thu  wetterwarte  3m     15m      -
2026-10-30  Fri  fahrtenbuch  1h17m  1h30m    -
2026-10-30  Fri  kompass      2h50m  3h00m    -
2026-10-30  Fri  wetterwarte  13m    15m      -

CATEGORY     RAW     ROUNDED  DAYS
fahrtenbuch  3h03m   3h30m    4
kompass      11h55m  12h30m   5
wetterwarte  1h44m   2h15m    5
total        16h42m  18h15m   5
```

**Methode.** Grundlage sind nur deine eigenen Nachrichten (`actor = 'human'`), über alle Sessions hinweg in einer Zeitlinie; mit `--tenant` nur die in den Sessions dieses Mandanten (erst gefiltert, dann gerechnet). Die Lücke zwischen zwei aufeinanderfolgenden Nachrichten zählt für das Projekt der späteren: bis `max_gap` (Default 20 min) voll, darüber (Pause, Meeting, erste Nachricht des Tages) nur `min_credit` (Default 3 min). Die Zeit nach der letzten Nachricht eines Tages zählt nicht. Die Summe je Kategorie und Tag wird auf `grid` gerundet (Default 15 min aufwärts). Alles kommt aus [`[worktime]`](20-konfiguration.md#worktime).

**Untergrenze.** Meetings, Lesen, Denken und alles, was ohne Agent passiert, hinterlässt keine Nachricht und fehlt. Die Werte sind eine Untergrenze, kein Ersatz für eine Zeiterfassung; `--workday` liefert die Anwesenheit dazu.

**Kategorien.** Projekte (Git-Root, sonst Arbeitsverzeichnis, Namen wie bei `--by project`, also zuerst aus [`[[project]]`](20-konfiguration.md#project)) werden über die Regeln `[[worktime.category]]` zugeordnet, die erste passende gewinnt; die Regeln sehen den konfigurierten Projektnamen. Ein Projekt ohne Regel ist seine eigene Kategorie und heißt wie das Projekt, Verzeichnisse ohne Repository als Pfad mit `~`. Eine letzte Regel mit `match = "*"` sammelt den Rest.

**Projekte ohne Kategorie.** Weil so ein Projekt still als eigene Kategorie läuft, fällt ein neues Repository sonst erst beim Buchen auf. Das JSON hat dafür `uncategorized`: die Projekte mit Zeit im Zeitraum, auf die keine Regel passt, mit `project`, `key`, `remote` und `raw_seconds` (Summe über den Zeitraum), die größten zuerst; `[]`, wenn jedes Projekt eine Kategorie hat. Die Liste ist ein **Teil** der Zeit, kein Zusatz: dieselben Sekunden stehen auch in `days`, `categories` und `total`, jedes Projekt als Kategorie mit seinem Namen. Die Tabellenausgabe meldet sie nach der Tabelle **auf stderr** (`stats: 2 projects without a category …`), damit stdout unverändert bleibt. Die Meldung erscheint nur, wenn überhaupt Kategorien konfiguriert sind; ohne `[[worktime.category]]` ist „jedes Projekt eine Kategorie“ gewollt. [`doctor`](#doctor) weist auf Repositories hin, die schon aktiv sind, bevor man eine Buchung macht.

| Option | Bedeutung |
|---|---|
| `--range`, `--since`, `--until`, `--month` | wie bei [`--workday`](#stats-workday): Tage ab der Tagesgrenze, `--until` einschließlich, ohne Zeitraum `this-week` |
| `--sessions` | in der Textausgabe je Tag und Kategorie die Sessions mit Titel (Vorlage für Buchungstexte) und, bei mehr als einem Projekt je Kategorie, die Projekte; Tage ohne Aktivität entfallen dort. JSON enthält beides immer |
| `--summary` | in der Textausgabe je Tag und Kategorie die Zeile `refs:` mit den Issue- und PR-Referenzen je Projekt und `text:` mit einem Vorschlag für den Buchungstext (siehe unten); kombinierbar mit `--sessions`, Tage ohne Aktivität entfallen. JSON enthält `refs` und `text` immer |
| `--tenant NAME` | nur die eigenen Nachrichten in Sessions dieses [Mandanten](#tenant) (seit v1.17.0): eine eigene Zeitlinie, Lücken zu Nachrichten anderer Mandanten zählen nicht. Darum ist die Zeit je Mandant [nicht additiv](../explanation/mandanten-leser.md#die-zeit-je-mandant-ist-nicht-additiv): Die Mandanten zusammen ergeben nicht die Zeit ohne Filter. Die Kopfzeile sagt `human events of tenant NAME only`, JSON hat `tenant`. Dieselbe Rechnung liefert die Web-API unter [`/v1/worktime`](17-web-api.md#worktime) |
| `--harness NAME` | nur die eigenen Nachrichten in Sessions dieser Harness (seit v1.20.0), eine eigene Zeitlinie wie mit `--tenant`: Die Zeiten je Harness ergeben zusammen nicht die Zeit ohne Filter. JSON hat `harness` |

```text
2026-10-26 Mon: 3h43m raw, 4h00m rounded
  fahrtenbuch: 45m raw, 45m rounded
       45m  7d1e02c0  Fahrten zusammenfassen
  kompass: 2h32m raw, 2h45m rounded
       45m  7d1e02bb  GPX-Export
        9m  7d1e02bc  Tiles-Cache nach Neustart leer
       44m  7d1e02bd  Wegpunkte stabil sortieren
       53m  7d1e02bf  Umlaute in Ortsnamen
  wetterwarte: 26m raw, 30m rounded
       26m  7d1e02be  Frostwarnung
```

```text
2026-10-26 Mon: 3h43m raw, 4h00m rounded
  fahrtenbuch: 45m raw, 45m rounded
    refs: -
    text: fahrtenbuch: Fahrten zusammenfassen
  kompass: 2h32m raw, 2h45m rounded
    refs: kompass #31, #48, PR #52
    text: kompass: GPX-Export (#31/PR #52), Tiles-Cache nach Neustart leer (#31), Wegpunkte stabil sortieren (#48), Umlaute in Ortsnamen (#48)
  wetterwarte: 26m raw, 30m rounded
    refs: wetterwarte mara/wetterwarte#238
    text: wetterwarte: Frostwarnung (mara/wetterwarte#238)
```

**Referenzen und Buchungstext.** `--summary` liest die Issue- und PR-Referenzen aus den Session-Titeln und deinen eigenen Nachrichten (`actor = 'human'`), nie aus Antworten des Agenten oder Werkzeugausgaben. Formen: `#31`, `PR #32` (auch `pull request #32`, `MR #32`), `owner/repo#123`, `PR owner/repo#124` sowie Issue-, Pull- und Merge-Request-URLs (`https://…/owner/repo/issues/123`, `…/pull/124`, `…/-/merge_requests/8`), die zur Kurzform werden. Nicht gezählt: ein `#` hinter einem Buchstaben, einer Ziffer oder `&` (`C#1`, `&#39;`), eine Nummer mit Buchstaben dahinter (`#1a2b3c`), ein Repository hinter `/` oder `.` (ein Pfad). `refs` ist je Zelle, Projekt und Session dedupliziert (eine Nummer, die einmal als PR steht, ist ein PR) und nach Repository und Nummer sortiert, das eigene Repository zuerst. `text` ist `<projekt>: <session>, <session>; <projekt>: …`, Projekte nach Name, Sessions in Reihenfolge der ersten Nachricht: der Titel, dahinter in Klammern die Referenzen der Nachrichten, die der Titel nicht nennt (`Konfig (#21)`, `Neue Lint-Regeln (#40) (PR #52)`); ohne Titel die Referenzen (`#19/#26`), ohne beides die erste Zeile der ersten Nachricht des Tages (höchstens 60 Zeichen), sonst `(untitled)`; gleiche Einträge eines Projekts nur einmal. Der Text wird auf `summary_max_chars` Zeichen gekürzt und endet dann mit `…` (Default 200, `0` ohne Grenze); das Rezept: [Stundenzettel füllen](../how-to/45-stundenzettel.md#referenzen-und-ein-vorschlag-fur-den-text).

**Tagesgrenze und Feiertage.** Wie bei `--workday`: ein Tag beginnt um `day_start`, Nachrichten davor zählen zum Vortag (die Lücke läuft über Mitternacht weiter). Alle Tage des Zeitraums erscheinen, Feiertage aus `bundesland` in `[work]` mit Namen; ein Feiertag oder Wochenende ändert an der Zählung nichts.

JSON hat oben `tenant` (mit `--tenant` der Name, sonst `null`) und die wirksamen Einstellungen (`max_gap_seconds`, `min_credit_seconds`, `grid_seconds`, `rounding`, `rounding_scope`, `summary_max_chars`, `holiday_region`), je Tag `raw_seconds`, `rounded_seconds`, `weekend`, `holiday` und die Liste `categories` mit je Kategorie den Projekten (`project`, `key`, `remote`, roh und einzeln gerundet, `refs`), Sessions (`id`, `title`, `raw_seconds`, `refs`, in Reihenfolge der ersten Nachricht), den Referenzen der Zelle (`refs`, Liste von Strings, `[]` ohne) und dem Buchungstext (`text`), dann `categories` mit den Summen je Kategorie über den Zeitraum und `total`. Gerundete Summen sind Summen der gerundeten Tageszellen. **Die Rohsekunden stimmen auf jeder Ebene exakt:** die Projekte und die Sessions einer Zelle ergeben deren `raw_seconds`, die Zellen den Tag, die Tage `total`, und die Summen je Kategorie in `categories` ihre Zellen; alle Zeiten sind ganze Sekunden (die Zeitstempel werden dafür auf die Sekunde abgerundet, der Fehler ist kleiner als eine Sekunde je Tag). **`rounded_seconds` summiert nur auf der Rundungsebene:** mit `rounding_scope = "category"` wird nur die Zelle gerundet, das `rounded_seconds` eines Projekts ist dann nicht summierbar (die Projekte können mehr oder weniger ergeben als die Zelle); mit `project` ist die Zelle die Summe ihrer gerundeten Projekte. Ein Tag ohne Aktivität hat eine leere Liste und Nullen.

```json
{
  "since": "2026-10-26T03:00:00.000Z",
  "until": "2026-10-27T03:00:00.000Z",
  "tenant": null,
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "max_gap_seconds": 1200, "min_credit_seconds": 180,
  "grid_seconds": 900, "rounding": "up", "rounding_scope": "category",
  "summary_max_chars": 200,
  "holiday_region": "Baden-Württemberg",
  "days": [
    {
      "day": "2026-10-26", "weekday": "Mon", "weekend": false, "holiday": null,
      "raw_seconds": 13402, "rounded_seconds": 14400,
      "categories": [
        {
          "category": "kompass", "raw_seconds": 9142, "rounded_seconds": 9900,
          "projects": [{"project": "kompass", "key": "/home/mara/src/kompass", "remote": "https://git.invalid/mara/kompass", "raw_seconds": 9142, "rounded_seconds": 9900, "refs": ["#31", "#48", "PR #52"]}],
          "sessions": [{"id": "claude:7d1e02bb-02bb-4000-8000-0000000002bb", "title": "GPX-Export", "raw_seconds": 2712, "refs": ["#31", "PR #52"]}],
          "refs": ["#31", "#48", "PR #52"],
          "text": "kompass: GPX-Export (#31/PR #52), Tiles-Cache nach Neustart leer (#31), Wegpunkte stabil sortieren (#48), Umlaute in Ortsnamen (#48)"
        }
      ]
    }
  ],
  "categories": [{"category": "kompass", "raw_seconds": 9142, "rounded_seconds": 9900, "days": 1}],
  "uncategorized": [],
  "total": {"raw_seconds": 13402, "rounded_seconds": 14400, "days": 1}
}
```

`--worktime` lässt sich nicht mit `--workday`, `--all-events`, `--period`, `--by` oder `--top` kombinieren; `--sessions` und `--summary` brauchen `--worktime`. Ein Fehler in `[worktime]` bricht nur diesen Befehl ab (`kind` `config`).

## `chart` { #chart }

Zeichnet die Grafiken eines Monatsberichts als SVG (Default) oder PNG: eine Grafik nach stdout oder mit `--out DIR` als Dateien, `all` alle fünf. Rezept mit Beispielbildern: [Grafiken für einen Monatsbericht](../how-to/47-monatsbericht.md).

```sh
total-recall chart <calendar|projects|punchcard|worktime|workday|all> [--month YYYY-MM | --since/--until | --range NAME]
                   [--format svg|png] [--scale N | --width PX | --height PX] [--out DIR]
                   [--no-title] [--no-legend] [--background COLOR | --transparent] [--top N] [--lang en|de] [--title TEXT]
```

| Grafik | Inhalt | Richtwert |
|---|---|---|
| `calendar` | Monatsraster, ISO-Wochen als Spalten, Mo–So als Zeilen; Zellfarbe = eigene Nachrichten je Tag in vier Stufen relativ zum Maximum, Tageszahl in der Zelle, Legende mit Maximum und Summe | 360 × 290 |
| `projects` | je Projekt zwei horizontale Balken: Anteil an den Agenten-Events und Anteil an den eigenen Nachrichten, in Prozent des Zeitraums; die `--top` größten Projekte (Default 12 aus `[chart]`), der Rest als `other` | 610 × 370 |
| `punchcard` | Wochentag × Stunde (7 × 24): großer heller Kreis = Agenten-Events, kleiner dunkler = eigene Nachrichten, Radius nach Wurzel des Anteils am jeweiligen Maximum | 760 × 290 |
| `worktime` | gestapelte Balken je ISO-Woche und Kategorie aus [`--worktime`](#stats-worktime) (gerundete Zeit), Strich je Woche beim Soll: Tagessoll aus [`[work]`](20-konfiguration.md#work) × Arbeitstage der Woche im Zeitraum (Mo–Fr ohne Feiertag, bis heute) | 560 × 260 |
| `workday` | die Arbeitstage der TUI: eine Zeile je Tag mit Wochentag und Datum, Balken von der ersten bis zur letzten Aktivität auf einer Zeitachse ab `day_start` (blau in der Kernzeit, orange davor und danach, dunkleres Orange nach Mitternacht mit `(+1)` im Text), Kernzeit als Band, Soll als gestrichelte Linie, Wochenende grau, Feiertage rot mit Namen; rechts erste und letzte Aktivität, Spanne und Abweichung vom Soll; Kopf mit Summe, Soll und Saldo. Zählweise und Grenzen wie [`stats --workday`](#stats) (`[work]`) | 720 × (60 + 17 je Tag) |

Die Beispiele zeigen jede Grafik für Oktober 2026, gerendert aus dem synthetischen Demo-Archiv (`mise run docs:charts`):

![calendar](../assets/charts/2026-10-calendar.svg)

![projects](../assets/charts/2026-10-projects.svg)

![punchcard](../assets/charts/2026-10-punchcard.svg)

![worktime](../assets/charts/2026-10-worktime.svg)

![workday](../assets/charts/2026-10-workday.svg)

Der Zeitraum ist der laufende Monat, `--month YYYY-MM`, `--since`/`--until` (ein Datum schließt den Tag ein) oder `--range today|this-week|last-week|this-month|last-month`. Gezählt wird wie bei [`stats`](#stats): eigene Nachrichten sind Events mit `actor = human`, Aufträge anderer Agenten (`peer`) und Automatisches zählen nicht; `calendar`, `projects` und `punchcard` nehmen Kalendertage ab Mitternacht, `worktime` und `workday` die Tagesgrenze `day_start` wie `stats --worktime` bzw. `stats --workday`.

Der Hintergrund ist transparent, die Grafik passt in Notizen mit hellem und dunklem Grund; `--background #rrggbb` setzt eine Farbe, `--transparent` erzwingt keine. Jedes Element trägt seine Werte als Tooltip (`<title>`).

Dateien heißen `<YYYY-MM>-<grafik>.<format>` für einen ganzen Monat, sonst `<von>_<bis>-<grafik>.<format>` mit dem ersten und letzten Tag (`2026-10-05_2026-10-11-calendar.svg`); die Pfade werden ausgegeben. `all` braucht `--out`.

`--format svg|png`
:   SVG wird selbst erzeugt (Schrift: System-Sans des Betrachters, Tooltips auf Zellen, Balken und Kreisen), PNG in reinem Go gerastert (Go Sans). Default aus [`[chart]`](20-konfiguration.md#chart): `svg`.

`--scale N`, `--width PX`, `--height PX`
:   `--scale` multipliziert die natürliche Größe (Default aus `[chart]`: 1). `--width` oder `--height` setzen die Größe in Pixeln, die andere Seite folgt; beide zusammen bilden einen Rahmen, in dem die Grafik zentriert sitzt. Ein SVG trägt die Größe als `width`/`height`, die `viewBox` bleibt die natürliche Größe.

`--no-title`, `--no-legend`, `--transparent`
:   Überschrift (`<Grafik> · Oktober 2026`) und Legende weg. Defaults aus `[chart]`: `title`, `legend`.

`--lang en|de`
:   Sprache der Beschriftungen: Titel, Legende, Achsen, Wochentage und Monatsnamen, dazu Datums- und Zahlenformat (`W41` / `KW 41`, `2026-10-05` / `05.10.2026`, `7.5h` / `7,5 h`, `other` / `Sonstige`). Die Dateinamen bleiben gleich. Default aus `[chart]`: `en`.

`--title TEXT`
:   Eigene Überschrift statt `<Grafik> · <Zeitraum>`; `--no-title` geht vor.

`--top N`
:   `projects`: die N größten Projekte, der Rest als `other`; `0` = alle. Default aus `[chart]`: 12.

Farben: ein Projekt mit `color` in [`[[project]]`](20-konfiguration.md#project) behält sie, die anderen bekommen die Reihenfarben in der Reihenfolge des Volumens, `other` grau; eine Kategorie mit `color` in [`[[worktime.category]]`](20-konfiguration.md#worktime) ebenso, die anderen die freien Reihenfarben in der Reihenfolge der Regeln, Projekte ohne Regel danach alphabetisch; die Stufen des Kalenders stehen in `scale_orange` (oder `heatmap`), die der Arbeitstage in `scale_blue`/`scale_orange`, die Palette der Projekte in `palette` von `[chart]`. Ein Fehler in `[chart]` oder in einer Farbe bricht `chart` ab, keinen anderen Befehl ([Prüfung](20-konfiguration.md#pruefung)).

## `tui` { #tui }

Öffnet das Archiv in einer Terminal-Oberfläche: Volltextsuche mit Vorschau beim Tippen, Detailansicht je Session, Aktivität als Chart, Tabelle und Heatmap, erste und letzte Aktivität je Tag, dazu die Ansicht [Config](30-tui.md#config) mit Status, Einstellungen, Wartungsaktionen und Prüfung der Installation. Lesend, bis auf die Aktionen und das Ändern von Einstellungen in Config, die nach Bestätigung schreiben wie die gleichnamigen Befehle. Bedienung, Tasten und Grafikmodi: [TUI](30-tui.md).

```sh
total-recall tui                              # Suche
total-recall tui stats                        # Statistik
total-recall tui activity                     # erste und letzte Aktivität je Tag
total-recall tui config                       # Status, Einstellungen, Aktionen, Setup
total-recall tui --query "goreleaser cask"    # Suche mit vorbelegtem Text
total-recall tui stats --graphics text        # Chart als Text, keine Terminal-Abfrage
```

| Argument / Option | Bedeutung |
|---|---|
| `search` \| `stats` \| `activity` \| `config` \| `memory` | Ansicht beim Start, Default `tui.view` aus der Config, sonst `search` |
| `--query TEXT` | Suchtext vorbelegen; die Suche läuft sofort |
| `--graphics auto\|text\|kitty` | Darstellung des Charts in der Statistik. `auto` sondiert das Terminal und zeigt ein Bild nur in Ghostty, kitty und herdr, sonst Text. `text` zeigt immer Blockzeichen und schickt keine Abfrage ans Terminal. `kitty` erzwingt das Bild ohne Sondierung. Default `tui.graphics` aus der Config, sonst `auto` |
| `--no-mouse` | Maus dem Terminal überlassen (Textauswahl durch Ziehen). Default `tui.mouse` aus der Config; `--no-mouse=false` schaltet die Maus für einen Aufruf ein |
| `--reload DAUER` | Intervall, in dem die TUI das Archiv auf Änderungen prüft und die sichtbare Ansicht neu lädt; `0` schaltet ab, mindestens `1s`. Default `tui.reload` aus der Config, sonst `5s`; siehe [Neuladen](30-tui.md#neuladen) |

Die Defaults der Ansicht, des Grafikmodus, der Maus, des Neuladens und des Startzustands von Statistik und Aktivität stehen im Abschnitt [`[tui]`](20-konfiguration.md#tui) der Konfiguration, die Tastenbelegung in [`[keys]`](20-konfiguration.md#keys); Flags und Argument gehen vor. Ein unbekannter Modus oder eine unbekannte Ansicht ist ein Fehler. Beenden mit `q` oder ++ctrl+c++. Kein `--json`. Entwurf, Messwerte und Entscheidung zur Übernahme: [Spike: TUI](../explanation/spike-tui.md).

## `sql` { #sql }

Führt eine SQL-Abfrage aus, nur lesend. Die Datenbank wird mit `mode=ro` und `PRAGMA query_only` geöffnet. Ändern ist nicht möglich.

```sh
total-recall sql "SELECT count(*) FROM sessions"
total-recall sql --json "SELECT id, display_name FROM sessions LIMIT 5"
total-recall sql --format csv "SELECT * FROM daily_activity" > aktivitaet.csv
```

| Option | Bedeutung |
|---|---|
| `--format table\|json\|jsonl\|csv` | Ausgabeformat, Default `table`; siehe [Ausgabe](#ausgabe) |
| `--json` | Kurzform für `--format json` (Liste von Objekten, Spalten in Abfrage-Reihenfolge, SQL-`NULL` als `null`) |
| `--no-truncate` | Zellen auch im Terminal nie kürzen |

`csv` und JSON geben Werte vollständig aus. Die Tabelle zieht mehrzeilige Werte auf eine Zeile und kürzt nur im Terminal.

Schema: [Schema](40-schema.md); Beispiele: [Archiv auswerten](../how-to/30-auswerten.md) und `total-recall llm --skill`.

## `backup` { #backup }

Schreibt eine konsistente, mit zstd komprimierte Kopie der Datenbank nach `<backup.dir>/archive-YYYY-MM-DD.db.zst`. Datum und Uhrzeit sind in der konfigurierten Zeitzone. Ein neues Backup ersetzt nie ein vorhandenes: Hat der Tag schon eine Kopie, auch eine `archive-YYYY-MM-DD.db.gz` (bis v1.2) oder eine unkomprimierte `archive-YYYY-MM-DD.db` noch älterer Versionen, heißt die neue `archive-YYYY-MM-DD-HHMM.db.zst`, in derselben Minute `archive-YYYY-MM-DD-HHMM-2.db.zst` und so weiter. Als Zeitpunkt einer Kopie gelten Datum und Uhrzeit im Namen, ohne Uhrzeit im Namen die Änderungszeit der Datei. Danach werden alte Kopien nach den Regeln in [`[backup]`](20-konfiguration.md#backup) aufgeräumt, die ältesten zuerst; jede gelöschte Kopie steht als `backup: pruned …` im Log. Alle Namen und Formate zählen dabei gleich, und `status`, `backup --if-older` und die TUI finden die neueste Kopie unter jedem Namen.

zstd statt gzip seit v1.3.0: Auf einer Kopie eines echten Archivs (444 MiB) schrieb gzip 245 MiB in gut 6 Sekunden, zstd 220 MiB in rund 2; das Entpacken dauert 0,4 statt 2 Sekunden. Die Stufe ist fest (`SpeedBetterCompression`, höchstens 4 Threads, etwa 30 MiB Arbeitsspeicher).

Die Kopie entsteht per `VACUUM INTO` zuerst als Temporärdatei neben der Datenbank (nicht im Backup-Ordner, der von iCloud synchronisiert wird), wird dann komprimiert und erst zum Schluss unter ihrem endgültigen Namen abgelegt. Im Backup-Ordner liegt also nie eine halbe Kopie unter dem richtigen Namen.

```sh
total-recall backup
total-recall backup --if-older 24h            # nur, wenn das letzte Backup älter ist
total-recall backup --if-older 24h --detach   # aus einem Hook
```

```text
backup written: /home/mara/Documents/total-recall/archive-2026-11-28.db.zst
```

| Option | Bedeutung |
|---|---|
| `--if-older DAUER` | nichts tun, wenn die neueste Kopie jünger ist (Go-Dauer: `24h`, `90m`) |
| `--detach` | im Hintergrund laufen, sofort mit 0 zurückkehren; Ausgabe und Fehler ins Log |
| `--json` | Ergebnis als JSON (nicht mit `--detach`, das vor dem Backup zurückkehrt) |
| `--replace-pool` | die Kopie im Pool-Ordner des Hosts ersetzen, auch wenn sie von einem anderen Archiv stammt (siehe [Fremde Kopie im Pool](#fremde-kopie-im-pool)) |

**JSON.** `--json` (oder `--format json`/`jsonl`) gibt ein Objekt mit immer denselben Schlüsseln aus: `db`; `backup`, die neue Kopie oder, bei übersprungenem Backup, die neueste; `written` (`false`, wenn `--if-older` übersprungen hat); `size_bytes` und `age_seconds` dieser Kopie; `pool`, die Kopie im Pool-Verzeichnis (`path`, `copied`: `false`, wenn der Pool sie schon hatte, `removed`: ersetzte ältere Kopien des Hosts), `null` ohne `pool_dir`; `duration_ms`. Fehler kommen als JSON-Fehlerobjekt wie bei den anderen Befehlen. Ausgabe auf einem Rechner mit Pool, das zweite Mal übersprungen:

```text
$ total-recall backup --json
{
  "db": "/home/host-a/.local/share/total-recall/archive.db",
  "backup": "/home/host-a/Documents/total-recall/archive-2026-11-28.db.zst",
  "written": true,
  "size_bytes": 2009307,
  "age_seconds": 0,
  "pool": {
    "path": "/srv/pool/total-recall/host-a/archive-2026-11-28.db.zst",
    "copied": true,
    "removed": []
  },
  "duration_ms": 58
}

$ total-recall backup --if-older 24h --json
{
  "db": "/home/host-a/.local/share/total-recall/archive.db",
  "backup": "/home/host-a/Documents/total-recall/archive-2026-11-28.db.zst",
  "written": false,
  "size_bytes": 2009307,
  "age_seconds": 0,
  "pool": {
    "path": "/srv/pool/total-recall/host-a/archive-2026-11-28.db.zst",
    "copied": false,
    "removed": []
  },
  "duration_ms": 0
}
```

Fehlt das Archiv, endet `backup` wie `status` mit einem Fehler der Art `db`, mit und ohne `--if-older`:

```text
$ total-recall backup --json
total-recall: no archive at /home/mara/.local/share/total-recall/archive.db (run `total-recall ingest --all` to create it)
{"error":{"kind":"db","message":"no archive at /home/mara/.local/share/total-recall/archive.db (run `total-recall ingest --all` to create it)"}}
```

In der TUI steht dasselbe ohne JSON: Ansicht Config, Seite actions, Zeile `backup` schreibt die Kopie, die Meldung nennt sie und die Pool-Kopie; die Seite status zeigt in den Zeilen `last backup` und `pool` die neueste Kopie mit Alter ([Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md#in-der-tui)).

**Pool.** Mit [`[backup] pool_dir`](20-konfiguration.md#pool_dir) legt `backup` die neueste Kopie danach auch unter `<pool_dir>/<host>/` ab. Die Kopie behält Namen und Zeit und entsteht als Temporärdatei, die erst fertig umbenannt wird; eine ältere Kopie des Hosts dort wird entfernt, so liegt je Host genau eine. Ein übersprungenes Backup legt die Kopie nach, wenn sie im Pool fehlt, sonst sagt es `(unchanged)`. Ohne gültigen [`host`](20-konfiguration.md#host) schreibt `backup` die lokale Kopie und endet mit einem Fehler für die Pool-Kopie. Ausgabe auf zwei Rechnern eines Pools:

```text
$ total-recall backup        # auf host-a
backup written: /home/host-a/Documents/total-recall/archive-2026-11-28.db.zst
pool copy: /srv/pool/total-recall/host-a/archive-2026-11-28.db.zst

$ total-recall backup --if-older 24h        # auf host-b, nach einem backup
backup skipped: /home/host-b/Documents/total-recall/archive-2026-11-28.db.zst is 0s old (< 24h0m0s)
pool copy: /srv/pool/total-recall/host-b/archive-2026-11-28.db.zst (unchanged)
```

#### Fremde Kopie im Pool { #fremde-kopie-im-pool }

Der Ordner `<pool_dir>/<host>/` gehört dem Archiv, dessen Kopie darin liegt. Stammt sie von einem anderen Archiv (andere `archive_id`), ersetzt `backup` sie nicht. Das passiert, wenn zwei Rechner denselben [`host`](20-konfiguration.md#host) haben oder eine zweite Konfiguration mit anderem `db` dasselbe `pool_dir` nutzt. Die lokale Kopie wird trotzdem geschrieben; danach endet `backup` mit einem Fehler der Art `conflict`, der beide Archive nennt, Exit-Code 1. Der tägliche Hook schreibt denselben Fehler ins Log. Welchem Archiv die Kopie gehört, steht in der Datei `.archive-id` im Host-Ordner, die `backup` neben die Kopie legt; fehlt sie (Kopie einer älteren Version), liest `backup` die Kopie selbst, einmal. Eine Kopie ohne `archive_id` (Schema vor v11) gehört niemandem und wird ersetzt. Ausgabe, wenn ein zweites Archiv (`…b00b`) unter dem Host-Namen `host-a` sichert, dessen Ordner schon die Kopie von `…b00a` hält:

```text
$ total-recall backup
backup written: /home/laptop/Documents/total-recall/archive-2026-11-29.db.zst
total-recall: pool copy: /srv/pool/total-recall/host-a/archive-2026-11-29.db.zst is a copy of archive de00000000000000000000000000b00a, not of this archive (de00000000000000000000000000b00b): another machine or config uses the host name host-a; give this machine a host name of its own (total-recall config set host NAME) or replace the copy on purpose with total-recall backup --replace-pool

$ total-recall backup --json
{"error":{"kind":"conflict","message":"pool copy: /srv/pool/total-recall/host-a/archive-2026-11-29.db.zst is a copy of archive de00000000000000000000000000b00a, not of this archive (de00000000000000000000000000b00b): another machine or config uses the host name host-a; give this machine a host name of its own (total-recall config set host NAME) or replace the copy on purpose with total-recall backup --replace-pool","backup":"/home/laptop/Documents/total-recall/archive-2026-11-29-1147.db.zst","written":true}}
```

Das Fehlerobjekt nennt zusätzlich die lokale Kopie ([#422](https://github.com/seletz/total-recall/issues/422)): `backup` ist ihr Pfad, `written` sagt, ob dieser Lauf sie geschrieben hat (`true`) oder ob `--if-older` die vorhandene behalten hat (`false`). Die Sicherung ist also da, nur die Kopie im Pool fehlt. Im Beispiel ist es die zweite Sicherung des Tages, darum trägt der Name die Uhrzeit.

Meist ist der Ausweg ein eigener Host-Name ([Rechner im Pool benennen](../how-to/68-host-benennen.md)). Ist der Ordner wirklich für dieses Archiv bestimmt, etwa nach dem Neuaufsetzen eines Rechners mit frischem Archiv, ersetzt `backup --replace-pool` die Kopie; die Analyse lädt die Quelle dann ganz neu ([Analyse-Schema](../explanation/analyse-schema.md#laden)). **In der TUI:** Ansicht Config (Taste `4`), Seite actions (++tab++ bis `[actions]` markiert ist), Zeile `backup`, ++enter++ und `y`. Die Aktion schreibt die lokale Kopie und zeigt dann dieselbe Meldung ganz, über so viele Zeilen wie nötig, mit beiden Archiven und dem Ausweg; Pfade unter dem Home-Verzeichnis stehen als `~/…`. Die Kopie im Pool bleibt, wie sie war. Ersetzen geht nur mit `--replace-pool` in der Kommandozeile, einen eigenen Host-Namen setzt auch die Seite settings (Zeile `host`).

![Config, Seite actions: das Backup ist geschrieben, die Kopie im Pool aber nicht, weil der Ordner des Hosts die Kopie eines anderen Archivs hält](../assets/screenshots/config-pool-conflict.png)

*Config, Seite actions: das Backup ist geschrieben, die Kopie im Pool aber nicht, weil der Ordner des Hosts die Kopie eines anderen Archivs hält*

## `pool` { #pool }

Zeigt das Pool-Verzeichnis ([`[backup] pool_dir`](20-konfiguration.md#pool_dir) oder `--dir`): je Host-Ordner die neueste Kopie und was das Archiv darin über sich sagt. Jede Kopie wird einmal in einen Cache entpackt (bei der nächsten Abfrage wiederverwendet, solange sie sich nicht ändert) und mit `immutable=1` gelesen. Der Pool wird nie geschrieben, neben der entpackten Kopie entstehen keine `-wal`- oder `-shm`-Dateien. Genauso liest das Analyse-Tool den Pool ([`build --pool`](15-analyse.md#pool)).

```sh
total-recall pool
total-recall pool --dir /srv/pool/total-recall --json
```

```text
HOST    BACKUP                     AGE     SIZE       ARCHIVE HOST  ARCHIVE                           SCHEMA  SESSIONS  EVENTS  NOTE
host-a  archive-2026-11-28.db.zst  0s ago  1.9 MiB    host-a        de00000000000000000000000000b00a  v17     654       15142   ok
host-b  archive-2026-11-28.db.zst  0s ago  945.7 KiB  host-b        de00000000000000000000000000b00b  v17     301       6912    ok
```

`NOTE` nennt, was nicht passt: ein Ordner, dessen Archiv einen anderen Host nennt, dasselbe Archiv (gleiche ID) in zwei Ordnern, ein Archiv vor Schema v11 ohne Kennung. Hier liegt eine Kopie des Archivs von host-b zusätzlich im Ordner host-c:

```text
HOST    BACKUP                     AGE     SIZE       ARCHIVE HOST  ARCHIVE                           SCHEMA  SESSIONS  EVENTS  NOTE
host-a  archive-2026-11-28.db.zst  0s ago  1.9 MiB    host-a        de00000000000000000000000000b00a  v17     654       15142   ok
host-b  archive-2026-11-28.db.zst  0s ago  945.7 KiB  host-b        de00000000000000000000000000b00b  v17     301       6912    same archive as host-c
host-c  archive-2026-11-28.db.zst  0s ago  945.7 KiB  host-b        de00000000000000000000000000b00b  v17     301       6912    archive names host host-b; same archive as host-b
```

| Option | Bedeutung |
|---|---|
| `--dir DIR` | Pool-Verzeichnis statt `[backup] pool_dir` |
| `--cache DIR` | wohin entpackt wird; Default `<Cache-Verzeichnis des Benutzers>/total-recall/pool` (Linux `~/.cache/…`, macOS `~/Library/Caches/…`) |
| `--json` | Objekt mit `pool`, `cache` und `hosts`: je Host `host`, `backup`, `backup_at`, `backup_bytes`, `cached`, `archive_host`, `archive_id`, `schema_version`, `sessions`, `events`, `problems` |

Ohne Pool-Verzeichnis ist `pool` ein `usage`-Fehler. In der TUI gibt es keine eigene Ansicht dafür; die Seite Status der Ansicht Config zeigt in der Zeile `pool` die Kopie dieses Hosts ([Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md#in-der-tui)).

## `push` { #push }

!!! warning "Experimentell"
    Nur mit `TOTAL_RECALL_EXPERIMENTAL=sync`; der Befehl steht nicht in der Hilfe. Anleitung: [Agenten-Pool live abgleichen](../how-to/71-pool-live.md).

Liefert, was seit dem letzten bestätigten Push neu ist, an die Zentrale eines Pools ([`[central] url`](20-konfiguration.md#central) oder `--to`): über HTTPS mit dem Token des Hosts ([`[central] token_file`](20-konfiguration.md#central), Modus 0600), oder als Changeset-Dateien in ein Verzeichnis (Datei-Transport). Neue Zeilen reisen nach ihrer Reihenfolge im Archiv, Zeilen, die sich nach dem Push geändert haben (`reindex --actors`), nach dem [Änderungszähler](40-schema.md#changed_rev); Bilder und Dateien nur, wenn die Zentrale sie noch nicht hat. Der bestätigte Stand liegt im Archiv (`push_state`); ein Push, der abbricht, liefert beim nächsten Mal den Rest. Der erste Push liefert den ganzen Bestand. Ohne Neues geht ein leeres Changeset hinaus: Es prüft Token und Erreichbarkeit.

```sh
total-recall push
total-recall push --to /media/stick/outbox       # Datei-Transport
total-recall push --json
```

```text
                 SENT
target           https://central.example:8787
changesets       9
sessions         654
events           15142
meta records     18
memory versions  0
blobs            2 (1.2 KiB)
new centrally    15142 events, 654 sessions
```

| Option | Bedeutung |
|---|---|
| `--to ZIEL` | `https://host:port` oder ein absolutes Verzeichnis (Changeset-Dateien) statt `[central] url` |
| `--batch N` | Events je Changeset (Default 2000) |
| `--json` | Objekt mit `target`, `summary` (`changesets`, `events`, `meta`, `memory`, `sessions`, `blobs_sent`, `blob_bytes`, `received`: was die Zentrale neu schrieb) und dem bestätigten Stand `acked_events`, `acked_meta`, `acked_memory` |

Ohne `[central] push` (`off`) und ohne `--to` ist `push` ein `usage`-Fehler. Ein Token-File, das andere lesen dürfen, lehnt `push` ab; das Token erscheint nie in Ausgabe oder Log. Kennt die Zentrale das Token nicht oder hat sie ein älteres Schema, endet `push` mit der Fehlerart `conflict`. Mit `[central] push = "hook"` pusht jeder Hook nach dem Einlesen im losgelösten Prozess, höchstens 20 s; Fehlschläge stehen nur im Log, danach wartet der Hook mit wachsendem Abstand ([Hooks](../explanation/hooks.md)). In der TUI zeigt die Config-Seite [pool](30-tui.md#pool) den Stand.

## `receive` { #receive }

!!! warning "Experimentell"
    Nur mit `TOTAL_RECALL_EXPERIMENTAL=sync`; der Befehl steht nicht in der Hilfe. Anleitung: [Agenten-Pool live abgleichen](../how-to/71-pool-live.md).

Der Empfänger auf der Zentrale: nimmt die Lieferungen der Hosts an und schreibt sie ins Archiv (`db`), je Session mit dem Host, für den das Token steht. Nach jeder Lieferung erkennt er Eingaben, die eine Session eines anderen Hosts geschickt hat, und warnt im Log, wenn die Uhr eines Hosts mehr als 30 s abweicht. Läuft im Vordergrund bis SIGINT/SIGTERM.

```sh
total-recall receive --listen 0.0.0.0:8787 --tls-cert cert.pem --tls-key key.pem
total-recall receive --listen 127.0.0.1:8787 --no-tls          # hinter einem TLS-Proxy
```

```text
receive: listening on https://[::]:8787 for 2 hosts, archive /home/mara/.local/share/total-recall/archive.db (schema v17)
receive: host-a: 206229 bytes, 86 sessions, 2000 events, 12 meta records, 0 memory versions, 0 blobs new, 0 updated, 0 renamed, 0 reclassified, 0 redacted, 0 blobs refused in 208ms
```

Mit nur einem Host in der Hosts-Datei, ohne TLS:

```text
receive: listening on http://127.0.0.1:8787 for 1 host, archive /home/mara/.local/share/total-recall/archive.db (schema v17)
```

| Option | Bedeutung |
|---|---|
| `--listen ADR` | Adresse (Default `127.0.0.1:8787`) |
| `--tls-cert`, `--tls-key` | Zertifikat und Schlüssel (PEM); ohne beide nur mit `--no-tls` |
| `--no-tls` | HTTP ohne TLS, nur hinter einem TLS-Proxy |
| `--hosts DATEI` | Hosts-Datei (Default `hosts` neben der Config-Datei): je Zeile `<host> <sha256 des Tokens>`; Änderungen wirken ohne Neustart |
| `--max-body N` | größte komprimierte Lieferung in Bytes (Default 64 MiB) |
| `--redact` | die `[redact]`-Regeln dieser Konfiguration zusätzlich auf jede Lieferung anwenden ([Datenschutz](../explanation/datenschutz.md#live-abgleich)) |
| `--refuse-binary` | Bilder, PDFs und Binärdateien nicht annehmen |

Endpunkte: `GET /v1/health` ohne Token, `POST /v1/blobs/missing` und `POST /v1/push` mit `Authorization: Bearer <token>`. Antworten auf Fehler: 401 unbekanntes Token, 400 kaputte Anfrage, 413 zu groß, 409 neueres Schema (die Zentrale zuerst aktualisieren), 422 abgelehnte Lieferung. Jede Lieferung und jede Ablehnung steht im Log.

### `receive host` { #receive-host }

Hosts der Hosts-Datei verwalten; ein laufender `receive` übernimmt jede Änderung bei der nächsten Anfrage.

```sh
total-recall receive host add host-a --token-file host-a.token   # Token in eine neue Datei (0600)
total-recall receive host add host-b                             # Token einmal anzeigen
total-recall receive host rotate host-b                          # neues Token, das alte gilt nicht mehr
total-recall receive host rm host-b                              # widerrufen; Sessions bleiben
total-recall receive host list
```

```text
HOST    TOKEN SHA-256
host-a  dc2d00f4392b…
host-b  7141ccc9b697…
```

`add` für einen vorhandenen Host endet mit der Fehlerart `conflict`, `rotate` und `rm` für einen unbekannten mit `not_found`, ein ungültiger Name (1 bis 63 Buchstaben, Ziffern, `.`, `_`, `-`) mit `usage`. `--token-file` ersetzt nie eine vorhandene Datei. `list --json`: `hosts_file` und `hosts` mit `host` und `token_sha256`; `add`/`rotate --json`: `host`, `token` (oder `token_file`), `hosts_file`.

### `receive import` { #receive-import }

Liest die Changeset-Dateien des Datei-Transports (`push --to DIR`) ins Archiv, in der Reihenfolge ihrer Namen; ein Verzeichnis steht für die Dateien darin. Jede Datei nennt ihren Host, `--host H` lehnt Dateien eines anderen ab. Zweimal einlesen ändert nichts. `--redact` und `--refuse-binary` wie bei `receive`, `--json` mit `files` und `received`.

```sh
total-recall receive import --host host-c /media/stick/outbox
```

## `serve` { #serve }

Beantwortet HTTP-Anfragen mit JSON unter `/v1` für Werkzeuge auf demselben Rechner; das Archiv ist nur lesend geöffnet. Lauscht auf einem Unix-Socket mit den Rechten `0600`, bis ++ctrl+c++ oder `SIGTERM`. Endpunkte, Felder, Fehler und das Verhalten bei Wartung und Migration: [Web-API](17-web-api.md).

```sh
total-recall serve
curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/health
```

```text
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock, archive /home/mara/.local/share/total-recall/archive.db (schema v17)
```

| Option | Bedeutung |
|---|---|
| `--socket PFAD` | der Unix-Socket; Default [`[serve] socket`](20-konfiguration.md#serve), sonst `serve.sock` im Verzeichnis der Datenbank |
| `--listen ADRESSE` | zusätzlich auf dieser Loopback-Adresse (`127.0.0.1:8788`) lauschen, mit dem Token aus `serve.token_file`; Default [`[serve] listen`](20-konfiguration.md#serve), leer: nur der Socket ([Über TCP mit Token](17-web-api.md#tcp)) |

`total-recall serve token [--token-file DATEI]` schreibt ein zufälliges Token in `DATEI`, sonst in `serve.token_file`, mit Modus `0600`; eine vorhandene Datei ersetzt es nie (`conflict`). Das Token wird nicht ausgegeben:

```text
$ total-recall serve token
token written to /home/mara/.config/total-recall/serve.token (mode 0600)
```

Ein Socket, den kein laufender Server mehr bedient, wird ersetzt; antwortet dort einer, endet `serve` mit einem Fehler (`serve runs already`), ebenso, wenn dort eine andere Datei liegt. In der TUI gibt es kein Gegenstück, siehe [Web-API](17-web-api.md#in-der-tui).

## `restore` { #restore }

Stellt eine Backup-Kopie wieder her: entpackt `archive-YYYY-MM-DD.db.zst` oder `archive-YYYY-MM-DD-HHMM.db.zst` (oder eine `.db.gz` von bis v1.2, oder kopiert eine alte, unkomprimierte `.db`) in eine Datenbankdatei. Das Format erkennt der Befehl an der Endung.

```sh
total-recall restore ~/Documents/total-recall/archive-2026-11-01.db.zst --to /tmp/archive.db
total-recall --db /tmp/archive.db sessions --limit 5     # Inhalt ansehen
total-recall restore ~/Documents/total-recall/archive-2026-11-01.db.zst --force   # laufende DB ersetzen
```

```text
restored /Users/me/Documents/total-recall/archive-2026-11-01.db.zst to /tmp/archive.db
```

| Option | Bedeutung |
|---|---|
| `--to PFAD` | Ziel; Default ist die konfigurierte Datenbank |
| `--force` | eine bestehende Zieldatei ersetzen (samt `-wal`/`-shm`) |

Ein bestehendes Ziel wird ohne `--force` nie überschrieben. Die Daten landen zuerst in einer Temporärdatei neben dem Ziel und werden geprüft (Schema-Version, `PRAGMA quick_check`); erst dann wird das Ziel ersetzt. Vor `--force` auf die laufende Datenbank: sicherstellen, dass gerade kein `ingest` läuft. Was seit dem Backup dazukam, liest das nächste `ingest --all` wieder ein, solange die Transkripte noch da sind. Ohne das Programm: `zstd -d archive-2026-11-01.db.zst -o archive.db` (für `.db.gz`: `gunzip -k`), siehe [Backup wiederherstellen](../how-to/60-wartung.md#backup-wiederherstellen).

## `maintenance` { #maintenance }

Baut die Datenbankdatei kompakt mit einer neuen Seitengröße neu auf und tauscht sie atomar aus. Die Zeilen des Archivs sind meist 1 bis 4 KiB groß; bei SQLites Standard von 4 KiB je Seite bleiben dadurch viele Seitenreste ungenutzt, mit 16 KiB je Seite ist die Datei um rund ein Siebtel kleiner, ohne dass sich am Schema etwas ändert. Wann und wie: [Archiv warten](../how-to/60-wartung.md).

```sh
total-recall maintenance --dry-run          # nur messen: wie groß würde die Datei?
total-recall maintenance                    # Backup, Neuaufbau mit 16 KiB-Seiten, Austausch
total-recall maintenance --page-size 8192   # andere Seitengröße
total-recall maintenance --json
```

```text
backup written: /Users/me/Documents/total-recall/archive-2026-11-04.db.zst
rebuilding with page size 16384 into /Users/me/Library/Application Support/total-recall/archive.db.maint-2199473120
archive replaced: /Users/me/Library/Application Support/total-recall/archive.db
                BEFORE     AFTER
size            858.3 MiB  738.1 MiB  (-14.0 %)
page size       4096       16384
pages           219724     47238
freelist pages  131        0
sessions        465        465
events          220295     220295
sources         471        471
```

| Option | Bedeutung |
|---|---|
| `--page-size N` | Seitengröße der neuen Datei, Zweierpotenz von 512 bis 65536 (Default 16384) |
| `--dry-run` | nur messen: die Kopie wird gebaut, geprüft und wieder gelöscht; kein Backup, kein Lock, das Archiv bleibt unverändert |
| `--wait DAUER` | so lange auf laufende Hooks warten, die das Archiv noch offen haben (Default `60s`) |
| `--format`, `--json` | wie bei den [lesenden Befehlen](#ausgabe); JSON hat `db`, `dry_run`, `swapped`, `page_size`, `backup` (`null` ohne Backup), `before` und `after` (je `size_bytes`, `page_size`, `page_count`, `freelist_pages`, `sessions`, `events`, `sources`), `saved_bytes`, `duration_ms` |

Ablauf, jeder Schritt bricht bei einem Fehler ab und lässt das Archiv unverändert:

1. Prüfen, ob neben der Datenbank etwa die doppelte Dateigröße frei ist (Backup-Kopie und neue Kopie) und im Backup-Ordner die halbe; sonst Abbruch mit den Zahlen.
2. Backup wie [`backup`](#backup) (gleicher Ordner, gleiche Aufbewahrung). Ein älteres Schema migriert der Befehl nicht; er bricht mit dem Hinweis auf [`migrate`](#migrate) ab.
3. Exklusives Lock gegen Hooks (`locks/maintenance.lock` neben der Datenbank). Hält ein `ingest` oder `backup` das Archiv noch offen, wartet der Befehl bis `--wait` und bricht dann mit `writers active` ab; schon beim Warten kündigt er sich an (`locks/maintenance.pending`), damit kein neuer Schreiber mehr startet. Hooks, die währenddessen starten, überspringen ihren Lauf (eine `INFO`-Zeile im Log, kein Fehler) und lesen beim nächsten Hook derselben Session oder beim nächsten `SessionStart` ab dem gespeicherten Offset weiter; es geht nichts verloren.
4. WAL-Checkpoint. Hält ein lesender Prozess gerade eine Lesetransaktion offen (eine laufende Abfrage von `sql`, `status` oder der TUI), bricht der Befehl mit `readers active` ab: den Prozess schließen oder kurz warten und noch einmal starten. Eine TUI im Leerlauf hält keine offen; sie bemerkt die ausgetauschte Datei bei der nächsten Prüfung und öffnet sie neu, siehe [Neuladen](30-tui.md#neuladen).
5. `PRAGMA page_size` und `VACUUM INTO` in eine Temporärdatei `archive.db.maint-*` neben der Datenbank.
6. `PRAGMA integrity_check` auf der Kopie und Vergleich der Zeilenzahlen von `sessions`, `events`, `sources` mit dem Original.
7. Austausch: `-wal`/`-shm` des Originals entfernen, Kopie per `rename` an die Stelle der Datenbank. Danach öffnet der Befehl die neue Datei einmal (WAL-Modus wieder an) und zeigt die Werte nachher.

Ein Abbruch, auch mit `Ctrl-C`, löscht die Temporärdatei; Reste einer abgestürzten Wartung räumt der nächste Lauf weg. Hat die Wartung die Datei einmal ausgetauscht, ist sie fertig: Das Backup aus Schritt 2 ist nur eine Absicherung, [`restore`](#restore) spielt es bei Bedarf zurück.

### Austrittsvermerke aufräumen: `--prune-tenant-exits` { #prune-tenant-exits }

```sh
total-recall maintenance --prune-tenant-exits 2887
```

Statt des Neuaufbaus löscht die Wartung die [Austrittsvermerke](40-schema.md) der Mandanten bis zur Revision `REV` (`tenant_exits` mit `rev <= REV`) und merkt sich `REV` als Aufräumstand (`archive_meta` `tenant_exits_pruned_rev`). Vorher schreibt sie ein Backup wie `backup` und nimmt dieselbe Sperre wie der Neuaufbau: Hooks überspringen währenddessen ihren Lauf. Es ist eine Wartung, weil sie Änderungsinformation löscht: Ein Leser von [`serve`](17-web-api.md#changes), dessen Durchlauf vor `REV` begann, bekommt danach `410 cursor_expired` und liest von vorn. Ein sinnvoller Wert für `REV` ist deshalb der älteste Stand, den die Leser noch brauchen (die Revision ihres letzten vollständigen Durchlaufs); `revision` in [`/v1/health`](17-web-api.md#health) zeigt den aktuellen.

```text
backup written: /home/mara/Documents/total-recall/archive-2026-12-12.db.zst
pruning the tenant exits up to revision 2887
1 tenant exits deleted, pruned up to revision 2887
```

Mit `--json`: `db`, `backup`, `deleted` (gelöschte Vermerke), `pruned_rev` (der neue Aufräumstand) und `duration_ms`. `REV` unter einem früheren Aufräumstand oder über der aktuellen Revision ist ein `usage`-Fehler; mit `--dry-run` oder `--page-size` zusammen ebenso. Ohne diese Option räumt nichts die Vermerke auf: Das Archiv hält sie unbefristet.

### Verlinkte Quellen zusammenführen: `--merge-linked-sources` { #merge-linked-sources }

```sh
total-recall maintenance --merge-linked-sources --dry-run   # nur zählen
total-recall maintenance --merge-linked-sources
```

Bis v1.17.0 stand ein Transkript in `sources` unter dem Pfad, den der Hook nannte. Teilte sich ein Konto mit eigenem `CLAUDE_CONFIG_DIR` den projects-Ordner über einen symbolischen Link, hatte dieselbe Datei so zwei Zeilen: eine über den Link, eine unter dem Pfad, den `ingest --all` liest. Seit v1.17.1 kommen keine neuen dazu; diese Wartung führt die alten zusammen. Statt des Neuaufbaus schreibt sie ein Backup wie [`backup`](#backup), nimmt dieselbe Sperre (Hooks überspringen ihren Lauf) und hängt Events und Meta-Records der verlinkten Zeile an die gelistete, in einer Transaktion. Die gelistete behält den weiteren Lesestand, die verlinkte entfällt. Verloren geht nichts, und das nächste `ingest` liest dort weiter, wo es war.

```text
backup written: /home/mara/Documents/total-recall/archive-2026-11-02-1000.db.zst
merging 3 linked sources
3 linked sources merged: 6 events and 3 meta records moved to the listed path
```

Mit `--dry-run` zählt der Befehl nur, ohne Backup und ohne zu schreiben; bleiben Zeilen, die nicht als dieselbe Datei belegt sind, hängt er an: `; 1 kept (not proven to be the same file)`.

```text
3 linked sources would be merged: 6 events and 3 meta records would move to the listed path
```

Zusammengeführt wird nur, was sicher dieselbe Datei ist:

- **Der Link besteht noch:** Der Pfad führt auf eine Datei, die der Scan unter einem anderen Namen listet.
- **Der Link ist inzwischen ein eigener Ordner** ([Mehrere Konten](../how-to/21-mehrere-konten.md)): Der alte Pfad verrät nichts mehr. Dann muss seine Datei fehlen, und jeder Event und jeder Meta-Record der Zeile muss mit derselben ID an derselben Stelle in der Datei stehen, die in einem der davor gelisteten projects-Ordner am gleichen Ort liegt.

**Kopien bleiben.** Wer beim Umstieg auf einen eigenen Ordner Transkripte kopiert hat, hat danach zwei Dateien, und `sources` hat zu Recht zwei Zeilen: `ingest --all` liest beide, und eine fortgesetzte Session wächst nur in einer davon. Doppelte Events entstehen dadurch nicht. Eine Zeile, zu deren Pfad eine eigene Datei gehört, rührt der Befehl nie an. Unverändert bleibt auch eine Zeile ohne gelistetes Gegenstück. Fehlt nur der Nachweis von oben, zählt die Ausgabe die Zeile als `kept`.

Mit `--json`: `db`, `dry_run`, `backup` (`null` im Probelauf und wenn es nichts zu tun gab), `sources`, `events`, `meta` (zusammengeführte Zeilen und was an ihnen hing; im Probelauf, was es wäre), `kept` und `duration_ms`. `--wait` gilt wie beim Neuaufbau; mit `--page-size` oder `--prune-tenant-exits` zusammen ist es ein `usage`-Fehler. Die verschobenen Zeilen bekommen gemeinsam eine neue [Revision](40-schema.md#changed_rev): Ein Leser von [`serve`](17-web-api.md) liest die betroffenen Tage einmal neu, ein Pool liefert die Zeilen einmal erneut. In der TUI: Aktion [`merge sources`](30-tui.md#merge-sources). Wie viele Zeilen es gibt, sagt auch [`doctor`](#doctor).

## `migrate` { #migrate }

Bringt die Datenbank auf das Schema dieser Programmversion. Das ist der einzige Weg dahin: Kein anderer Befehl migriert, auch kein Hook. Nach einem Update auf eine Version mit neuem Schema schreiben die Hooks nichts, bis dieser Befehl gelaufen ist; [`status`](#status), [`doctor`](#doctor) und die [TUI](30-tui.md) weisen darauf hin. Rezept: [Aktualisieren](../how-to/10-installieren.md#aktualisieren).

```sh
total-recall backup                 # zuerst sichern
total-recall migrate --dry-run      # nur den Plan zeigen
total-recall migrate                # Plan zeigen, nachfragen, migrieren
total-recall migrate --yes          # ohne Nachfrage, für Skripte
total-recall migrate --json
```

```text
database  /Users/me/Library/Application Support/total-recall/archive.db  (1145.6 MiB)
schema    v4 -> v5, 1 pending migration:
  v5    events: raw zstd-compressed (BLOB), source_id instead of source_path; rewrites every event, about a minute per 100,000 events, and needs free disk space of about twice the archive size next to it (copy and WAL)
backup    /Users/me/Library/Application Support/total-recall/archive.db.pre-v4.bak
space     about 2004.8 MiB free needed next to the database (copy and migration)
Migrate now? Hooks that run meanwhile skip and catch up afterwards. [y/N] y
store: schema v4 -> v5: backup written to /Users/me/Library/Application Support/total-recall/archive.db.pre-v4.bak
migration v5: 209000/233198 (89 %)
migration v5: 233198/233198 (100 %)
store: migration v5 applied (25.077s)
migrated v4 -> v5 (27.15s); the copy /Users/me/Library/Application Support/total-recall/archive.db.pre-v4.bak can be removed once everything works
```

Die Zahlen stammen von einer Kopie eines echten Archivs mit 233 198 Events (1,1 GiB). Die Migration auf v5 schreibt jedes Event neu ([`raw`](40-schema.md#raw) komprimiert, `source_id`); danach ist die Datei zunächst **größer** als vorher (1,5 GiB, die alten Seiten stehen auf der Freiliste), erst [`maintenance`](#maintenance) baut sie klein (438 MiB). Deshalb nach `migrate` einmal `maintenance`, siehe [Aktualisieren](../how-to/10-installieren.md#aktualisieren).

Die Migration auf **v6** (v1.3.0) legt nur die Tabellen für [Bilder und Dokumente](40-schema.md#blobs) an und dauert Sekunden; sie füllt sie nicht. Das macht danach [`ingest --all --reread --rewrite-raw`](#ingest), das die Transkripte neu liest, solange es sie noch gibt.

| Option | Bedeutung |
|---|---|
| `--dry-run` | nur den Plan zeigen: Versionen, ausstehende Migrationen, Pfad der Kopie, nötiger Platz; nichts ändern |
| `--yes` | nicht nachfragen |
| `--wait DAUER` | so lange auf laufende Hooks warten, die das Archiv noch offen haben (Default `60s`) |
| `--format`, `--json` | wie bei den [lesenden Befehlen](#ausgabe); JSON hat `db`, `dry_run`, `from`, `to`, `pending`, `steps` (je `version`, `summary`, `space_factor`), `size_bytes`, `need_bytes`, `backup` (`null`, wenn nichts aussteht), `migrated`, `duration_ms`. Ohne `--yes` fragt auch `--json` nach |

Ablauf, jeder Schritt bricht bei einem Fehler ab:

1. Plan: Version der Datenbank und des Programms, je ausstehender Migration eine Zeile. Ist die Datenbank aktuell, endet der Befehl hier (`is current, nothing to migrate`).
2. Nachfrage, sofern nicht `--yes`. Alles außer `y` oder `yes` bricht ab (`migration cancelled, the archive is unchanged`, Exit 1).
3. Prüfen, ob neben der Datenbank genug frei ist: die Kopie (etwa Dateigröße), dazu der Platzbedarf der größten Migration (als Faktor der Dateigröße für die WAL; v5 deklariert 0,5, gemessen wächst sie auf gut ein Drittel der Datei) und ein Viertel Reserve. Für v5 also knapp das Doppelte der Dateigröße.
4. Exklusives Lock gegen Hooks wie bei [`maintenance`](#maintenance): Hält ein `ingest` oder `backup` das Archiv noch offen, wartet der Befehl bis `--wait` und bricht dann mit `writers active` ab. Hooks, die währenddessen starten, überspringen ihren Lauf und lesen danach nach. Die TUI darf offen bleiben; sie zeigt die Migration nach der nächsten Prüfung.
5. Kopie `archive.db.pre-v<N>.bak` neben der Datenbank (N = bisherige Version), per `VACUUM INTO`.
6. Die Migrationen, jede in eigener Transaktion, danach ein WAL-Checkpoint. Bei langen Migrationen zeigt der Befehl den Fortschritt, höchstens alle zwei Sekunden.

Ein Fehler lässt die Datenbank auf der letzten vollständig angewandten Version; die Kopie bleibt liegen. Sie lässt sich wie jede Datenbankdatei öffnen (`total-recall --db archive.db.pre-v4.bak status`, mit dem alten Binary) oder zurückkopieren. Läuft alles, kann sie weg.

## `doctor` { #doctor }

Prüft die Transkripte einer Harness auf Format-Drift: Hat Claude Code etwas Neues eingeführt, das `total-recall` noch nicht kennt? Gelesen wird nur, die Datenbank wird nicht geöffnet.

```sh
total-recall doctor                  # Claude Code
total-recall doctor --harness crush  # Crush
total-recall doctor --harness opencode  # OpenCode
total-recall doctor --harness vibe      # Mistral Vibe CLI
total-recall doctor --harness cowork    # Cowork (Claude Desktop)
total-recall doctor --harness claude-ai # die importierten Exporte von claude.ai
total-recall doctor --json
```

```text
harness claude: 291 sources, 650112 lines
versions (newest first): 2.1.316 (8492), 2.1.314 (1826), 2.1.312 (60947), …

unknown record types:
  hologram-state                           12  first: /Users/me/.claude/projects/-Users-me-repo/9a1b….jsonl:41

findings: the adapter may need an update (see docs: Hooks, "Nach einem Claude-Code-Update")
```

Gemeldet werden:

| Befund | Bedeutung |
|---|---|
| unbekannte Record-Typen | weder eingelesen noch als Meta-Record noch als bewusst übersprungen bekannt (`skip_record_types` aus der Config zählt als bekannt); sie werden trotzdem als [Meta-Record](40-schema.md) aufbewahrt, der Befund sagt nur, dass der Adapter die Liste nachziehen sollte |
| unbekannte Content-Block-Typen | in `user`-/`assistant`-Nachrichten oder im Inhalt eines `tool_result`, z.B. `assistant/hologram` |
| fehlende Felder | `timestamp`, `sessionId`, `uuid`, `cwd` bei `user`/`assistant`/`system`; `sessionId` bei Titel-Records |
| kaputte Zeilen | vollständige Zeilen, die kein JSON-Objekt sind (eine halb geschriebene letzte Zeile zählt nicht) |
| Versionen | die Claude-Code-Versionen in den Transkripten, neueste zuerst, mit Anzahl Zeilen |

Je Befund steht die erste Fundstelle (`Datei:Zeile`) dabei. Inhalte werden nicht ausgegeben.

**Hinweis auf nicht eingerichtete Projekte.** Ist das Archiv da, nennt `doctor` zusätzlich die Projekte mit eigenen Nachrichten in den letzten `--days` Tagen (Default 30), auf die kein [`[[project]]`](20-konfiguration.md#project) passt oder die keine `[[worktime.category]]` abdeckt:

```text
hint: 3 projects with activity in the last 30 days not fully set up in the config:
  /claude.ai: no [[project]], no category
  dotfiles: no [[project]]
  wetterwarte: no [[project]], no category
```

Jede Prüfung gilt nur, wenn die Tabelle Einträge hat: ohne `[[project]]` gibt es kein „kein Projekt“, ohne Kategorien kein „keine Kategorie“. Die Kategorie wird wie bei [`stats --worktime`](#stats-worktime) bestimmt. Der Hinweis ist kein Befund: **Der Exit-Code bleibt 0**, auch wenn es nur Hinweise gibt (Exit-Code 2 bedeutet ausschließlich Befunde). Im Text stehen die Zeilen auf stdout. Mit `--json` stehen sie als Feld `hints` in **jedem** Bericht der Liste, getrennt von den Befunden (deren Felder bleiben, wie sie sind), und zusätzlich als Text auf stderr. `--days 0` schaltet den Hinweis ab, `hints` ist dann `[]`.

```json
"hints": [
  {"project": "wetterwarte", "key": "/home/mara/src/wetterwarte", "missing": ["project", "category"], "last_active": "2026-10-28T16:57:00Z"}
]
```

`project` ist der Anzeigename, `key` der Schlüssel des Projekts (wie bei `stats --worktime`), `missing` nennt `project` (kein `[[project]]` passt) und/oder `category` (keine Kategorie deckt es ab), `last_active` die Zeit der letzten eigenen Nachricht (UTC). Ohne Hinweise ist `hints` `[]`.

**Hinweis auf temporäre Verzeichnisse.** Arbeiten Sessions unter [`temp_dirs`](20-konfiguration.md#temp-dirs), nennt `doctor` ihre Zahl (hier auf dem Demo-Archiv mit `temp_dirs = ["/home/mara/notizen"]`):

```text
hint: 60 sessions in 1 temporary directory belong to no project (temp_dirs; see `total-recall config projects`)
```

Kein Befund, der Exit-Code bleibt 0. Mit `--json` steht die Zahl in jedem Bericht als `temporary` (`{"paths": 1, "sessions": 60}`, ohne Treffer beide 0), der Text auf stderr. `--days 0` schaltet ihn nicht ab. In der TUI: Config, Seite [projects](30-tui.md#projects), Zeile `TEMPORARY`.

**Hinweis auf gleiche Remote-URL.** Stehen Sessions desselben Repositories (gleiche Remote-URL) unter mehreren Projekten, etwa zwei Klone an verschiedenen Orten, nennt `doctor` sie und die fertige [`[[project]]`](20-konfiguration.md#project)-Regel, die sie zusammenführt. Von selbst wird nichts zusammengeführt. Auf einer Kopie des Demo-Archivs mit einem zweiten Klon von wetterwarte:

````text
same remote URL under several projects (hint, no finding):
  https://git.invalid/mara/wetterwarte: src/wetterwarte, work/wetterwarte
  to count them as one, add this to config.toml:

[[project]]
name = "wetterwarte"
match = ["https://git.invalid/mara/wetterwarte"]
````

Gehört eines der Projekte schon zu einer Definition, ist der Block diese Definition, ergänzt um die Remote-URL: Er **ersetzt** den alten (`replace the [[project]] "NAME" in config.toml with this`). Sind alle Projekte definiert, gelten sie als absichtlich getrennt und es gibt keinen Hinweis. Nur echte URLs zählen, keine relativen Pfade als Remote. Der Hinweis hängt nicht von `--days` ab, ist kein Befund, und steht mit `--json` auf stderr und als Feld `split_remotes` in jedem Bericht (`remote`, `projects` mit `name` und `keys`, `extends`, `rule`; `[]` ohne).

**Hinweis auf iCloud.** Liegt das Backup-Verzeichnis (`[backup] dir`) in einer iCloud-/File-Provider-Domain, wird jedes Backup mitsynchronisiert, bei einem großen Archiv mehrere hundert MiB pro Tag. `doctor` sagt das dann, mit einem Vorschlag für ein Verzeichnis außerhalb (`~/Library/Application Support/total-recall/backups`). Erkannt wird es unter macOS am Attribut `com.apple.file-provider-domain-id` auf dem Verzeichnis oder einem Elternverzeichnis, auf anderen Systemen nie. Auch dieser Hinweis ist kein Befund: Der Exit-Code bleibt 0. Im Text steht er auf stdout, mit `--json` auf stderr und als Feld `backup_hint` in jedem Bericht (`dir`, `domain_dir`, `hint`; `null` ohne Hinweis); `--days 0` schaltet ihn nicht ab.

**Hinweis zur Login-Registry.** Einträge der [Registry](20-konfiguration.md#account-registry), die übersprungen wurden (kein lesbares `dir`, keine IDs) oder deren Login von mehreren Einträgen beansprucht wird, ohne dass `"pick": false` entscheidet, meldet `doctor` unter „account registry“; mit `--json` auf stderr und als Feld `account_hints` (Liste von Texten, `[]` ohne) in jedem Bericht. Auch das ist kein Befund. Die übrigen Befehle schweigen darüber. Der Standardpfad bleibt `~/Documents/total-recall`.

**Hinweis auf Tasten.** Nimmt eine eigene Belegung in [`[keys]`](30-tui.md#tastenbelegung-anpassen) einer neueren Aktion ihre Standardtaste, nennt `doctor` das unter „keys“; mit `--json` auf stderr und als Feld `key_hints` (Liste von Texten, `[]` ohne) in jedem Bericht. Kein Befund, der Exit-Code bleibt 0.

**Hinweis auf verlinkte Quellen.** Stehen Transkripte noch unter einem verlinkten Pfad im Archiv (aus der Zeit vor v1.17.1), nennt `doctor` ihre Zahl und den Befehl, der sie [zusammenführt](#merge-linked-sources). Kein Befund, der Exit-Code bleibt 0. Mit `--json` steht die Zahl als `linked_sources` in jedem Bericht (0 ohne), der Text auf stderr.

```text
hint: 3 sources are recorded under a linked path of a transcript listed elsewhere; total-recall maintenance --merge-linked-sources merges them
```

| Option | Bedeutung |
|---|---|
| `--harness NAME` | zu prüfende Harness: `claude` (Default), `crush`, `opencode`, `vibe`, `cowork` oder `claude-ai` (die mit [`import`](#import) eingelesenen Exporte, soweit sie noch auf der Platte liegen) |
| `--days N` | Zeitfenster des Hinweises auf nicht eingerichtete Projekte, Default 30; 0 schaltet ihn ab |
| `--setup` | statt des Format-Checks die [Setup-Prüfungen](#doctor-setup) der TUI, nur lesend |
| `--json` | Liste von Berichten (`unknown_record_types`, `unknown_block_types`, `missing_fields`, `unknown_fields`, `malformed`, `versions`, `skipped`, `notes`, dazu `hints`, `split_remotes`); Konfigurationsprobleme gehen dann auf stderr |

Exit-Code 0: nichts Unbekanntes (Hinweise zählen nicht). Exit-Code 2: Befunde. Siehe [Nach einem Claude-Code-Update](../how-to/20-hooks-einrichten.md#nach-einem-claude-code-update).

**Live-Abgleich** (experimentell). Vor dem Bericht der Harness stehen unter `live sync:` die Befunde des [Live-Abgleichs](../how-to/71-pool-live.md); jeder macht den Exit-Code 2: ein Push, der seit dem letzten Erfolg scheitert, Zeilen, die seit 24 Stunden nicht geliefert wurden, und auf der Zentrale ein Host mit Sessions im Konflikt (dieselbe Session von zwei Hosts) oder mit einer Uhr, die mehr als 30 s abweicht. Im JSON stehen sie in `sync_findings`.

```text
live sync:
  push to https://central.example:8787: 3 failed attempts since the last push: central: Post "https://central.example:8787/v1/push": dial tcp 192.168.16.2:8787: connect: connection refused
```

Auf der Zentrale, wenn die Uhr eines Hosts abweicht:

```text
live sync:
  host host-b: clock off by 3m0s against this receiver; run NTP on both hosts
```

### `doctor --harness vibe` { #doctor-vibe }

Prüft alle Sessions der [Mistral Vibe CLI](20-konfiguration.md#harness-vibe) (seit v1.19.0, [#577](https://github.com/seletz/total-recall/issues/577)); dafür muss `[harness.vibe]` eingeschaltet sein. Die Ausgabe, hier für absichtlich verschobene, erfundene Sessions:

```text
harness vibe: 3 sources, 6 lines
versions (newest first): not stored in the sessions

unknown record types:
  hologram                                1  first: /Users/me/.vibe/logs/session/unified/0c0a5500-0000-4000-8000-00000000d001:hologram-1
  store_format_minor 13                   1  first: /Users/me/.vibe/logs/session/unified/0c0a5500-0000-4000-8000-00000000d002/CURRENT

unknown content block types:
  effect.state.status/paused              1  first: /Users/me/.vibe/logs/session/unified/0c0a5500-0000-4000-8000-00000000d001:effect-ac710000-0000-5000-8000-000000000001
  message/video                           1  first: /Users/me/.vibe/logs/session/unified/0c0a5500-0000-4000-8000-00000000d001:assistant-video

findings: the adapter may need an update (see docs: Befehle, "doctor")
skipped: 1 old format, 1 imported only, 1 target runtime, 1 newer store format (not read, no finding)
note: [session_logging] enabled = false in /Users/me/.vibe/config.toml: Vibe saves no sessions, there is nothing new to read
```

`sources` sind die Sessions, `lines` die Einträge ihrer Verläufe. Die Version von Vibe steht in keiner Session, `doctor` nennt darum keine.

| Befund | Bedeutung |
|---|---|
| unbekannte Record-Typen | ein neuer Typ von Eintrag (er wird als Meta-Record aufbewahrt) oder ein Speicherformat, das der Adapter nicht liest: ein anderes `store_format`, `store_format_minor` über 12, ein anderes `layout` als `log` oder ein unbekannter Satz im Log einer Session (`log record …`). Solche Sessions werden nicht eingelesen |
| unbekannte Content-Block-Typen | ein neuer Block in einer Nachricht (`message/video`) oder ein neuer Wert in einem Feld, das der Adapter auswertet (`effect.state.status/paused`), etwa Rolle und Herkunft einer Nachricht oder die Art eines Tool-Aufrufs |
| fehlende Felder | Felder, die der Adapter liest, etwa `createdAt` eines Eintrags oder `toolName` eines Aufrufs |
| kaputte Zeilen | eine Session, deren Dateien kein gültiges JSON sind, unvollständig sind oder einen anderen Typ als erwartet enthalten, oder ein einzelner solcher Eintrag |

Was der Adapter absichtlich auslässt, steht unter `skipped` und ist kein Befund (der Exit-Code bleibt 0): Sessions im alten Format (`session_*/messages.jsonl`), Sessions, die nur importierte Nachrichten enthalten, Sessions des experimentellen Laufzeitsystems `target` und Sessions in neuerem Speicherformat (diese sind zusätzlich ein Befund). Mit `--json` steht es als `skipped` mit `old_format`, `imported`, `target_runtime` und `newer_format`.

Die Zeilen `note:` (`notes` im JSON) sind Hinweise aus der Konfiguration von Vibe, aus `config.toml` und `config.d` jedes Home aus `[harness.vibe] homes` (ohne `homes`: `$VIBE_HOME`, sonst `~/.vibe`): `[session_logging] enabled = false` (Vibe speichert nichts), ein verlegtes `save_dir` (gelesen wird an beiden Orten), ein relatives `save_dir` (wird nicht gelesen) und eine Datei, die sich nicht lesen lässt. Sie ändern den Exit-Code nicht.

In der TUI: Ansicht Config, Seite actions, [`doctor`](30-tui.md#config). Die Aktion prüft alle eingeschalteten Harnesses und zeigt je Harness denselben Bericht mit `skipped` und `note:`.

### `doctor --setup` { #doctor-setup }

```sh
total-recall doctor --setup
total-recall doctor --setup --json
```

Statt des Format-Checks laufen die Prüfungen der Seite **Setup** der [TUI](30-tui.md#config), mit denselben Funktionen und denselben Texten: `config` (Datei geladen, Probleme), `hooks` (die vier Hook-Events in den Claude-Code-Einstellungen, `SessionEnd` auch mit dem Backup), `mcp` (Eintrag in `.claude.json` oder `.mcp.json`; optional, ohne ihn ein Hinweis mit `!` bzw. `warn`), `skill` (liegt der [Skill](../how-to/50-agenten-anbinden.md#als-skill-installieren) in `~/.claude/skills` bzw. `$CLAUDE_CONFIG_DIR/skills`; optional), `binary` (auf PATH, Version), `backups` (Verzeichnis, letztes Backup), `transcripts` und `archive`. Liest Claude Code mehrere projects-Ordner ([`projects_dirs`](20-konfiguration.md#projects_dirs)), nennt `transcripts` alle, jeden Ordner einmal (`2 projects dirs: ~/.claude/projects, ~/.claude-accounts/arbeit/projects`), mit `!`, wenn einer fehlt; für jeden weiteren Konfigurationsordner kommt danach eine Zeile `hooks <Ordner>` mit den Hooks in dessen `settings.json`, mit `!`, wenn sie fehlen, denn die Sessions dieses Kontos kommen dann erst mit dem nächsten `ingest --all` ins Archiv ([Mehrere Konten](../how-to/21-mehrere-konten.md)). Für jede weitere eingeschaltete Harness kommen zwei Zeilen dazu ([#454](https://github.com/seletz/total-recall/issues/454)): ihre Anbindung nach `hooks` und ihre Daten nach `transcripts`, bei Crush `hooks crush` (die Hooks für `SessionStart`, `TurnEnd` und `SessionEnd` in `crush.json` oder `crushrc` im globalen Konfigurationsverzeichnis von Crush) und `data crush` (`projects.json` mit der Zahl der Projekte und Datenbanken), bei OpenCode `plugin opencode` (das Plugin in `~/.config/opencode/plugins/total-recall.js`, das die Datenbank aus `[harness.opencode]` nennt) und `data opencode` (die Datenbank von OpenCode), bei Vibe `hooks vibe` (die Hooks für `session_start`, `notification` und `session_end` in `~/.vibe/hooks.toml` bzw. `$VIBE_HOME/hooks.toml`; je weiterem Eintrag in `homes` eine Zeile `hooks vibe 2` usw., mit `!`, wenn sie fehlen) und `data vibe` (die Zahl der Sessions und Subagenten). Ebenso bekommt jede eingeschaltete Harness nach den `mcp`-Zeilen ihre eigene Zeile `skill crush`, `skill opencode` bzw. `skill vibe`. Ist das Programm `crush`, `opencode` oder `vibe` auf `PATH`, die Harness aber nicht eingeschaltet, steht nach `hooks` eine Zeile mit ihrem Namen als Hinweis, mit dem Befehl zum Einschalten (`total-recall config set harness.vibe.enabled true`). Nur lesend: Weder Einstellungen noch Verzeichnisse noch das Archiv werden angelegt oder geändert. Der Exit-Code ist 0, was die Prüfungen auch sagen; wer es braucht, liest `ok`.

```json
{
  "ok": false,
  "checks": [
    {"name": "hooks", "ok": false, "warn": false, "text": "~/.claude/settings.json lacks SubagentStop, SessionEnd; add the hook block (c copies it)", "fix": null},
    {"name": "backups", "ok": false, "warn": false, "text": "~/Documents/total-recall does not exist", "fix": "create the directory"}
  ]
}
```

Mit eingeschaltetem Crush (Ausgabe in einem synthetischen Home):

```text
CHECK        STATE  TEXT
config       ok     ~/.config/total-recall/config.toml loaded
hooks        fail   ~/.claude/settings.json not found; add the hook block (c copies it)
hooks crush  fail   ~/.config/crush/crush.json lacks TurnEnd, SessionEnd; add the hook block (c copies it)
mcp          warn   not registered with Claude Code (optional); c copies the claude mcp add command
mcp crush    warn   not registered with Crush (optional); c copies the mcp add line for crushrc
skill        warn   not found (optional); c copies the commands to install it
skill crush  warn   not found (optional); c copies the commands to install it
binary       fail   total-recall is not on PATH; put it there or use an absolute path in the hooks
backups      warn   ~/Documents/total-recall exists, no backup yet (actions: backup)
transcripts  fail   ~/.claude/projects not found; is Claude Code installed?
data crush   ok     ~/.local/share/crush/projects.json: 1 project, 1 database
archive      fail   ~/Library/Application Support/total-recall/archive.db missing; run ingest all (actions) or wait for the first hook
```

Mit eingeschaltetem OpenCode, bevor das Plugin liegt (Ausgabe in einem synthetischen Home):

```text
CHECK            STATE  TEXT
config           ok     ~/.config/total-recall/config.toml loaded
hooks            fail   ~/.claude/settings.json not found; add the hook block (c copies it)
plugin opencode  fail   ~/.config/opencode/plugins/total-recall.js not found; save the plugin there (c copies it)
mcp              warn   not registered with Claude Code (optional); c copies the claude mcp add command
mcp opencode     warn   not registered with OpenCode (optional); c copies the opencode mcp add command
skill            warn   not found (optional); c copies the commands to install it
skill opencode   warn   not found (optional); c copies the commands to install it
binary           fail   total-recall is not on PATH; put it there or use an absolute path in the hooks
backups          fail   ~/Documents/total-recall does not exist (TUI fix: create the directory)
transcripts      fail   ~/.claude/projects not found; is Claude Code installed?
data opencode    ok     ~/.local/share/opencode/opencode.db
archive          fail   ~/Library/Application Support/total-recall/archive.db missing; run ingest all (actions) or wait for the first hook
```

Liegt das Plugin aus `hooks print --harness opencode`, heißt die Zeile `plugin opencode  ok     ~/.config/opencode/plugins/total-recall.js: after every turn`.

Mit eingeschaltetem [Vibe](20-konfiguration.md#harness-vibe), wenn in `hooks.toml` erst der Hook für `session_start` steht (Ausgabe in einem synthetischen Home):

```text
CHECK        STATE  TEXT
config       ok     ~/.config/total-recall/config.toml loaded
hooks        fail   ~/.claude/settings.json not found; add the hook block (c copies it)
hooks vibe   fail   ~/.vibe/hooks.toml lacks notification, session_end; add the hook block (c copies it)
mcp          warn   not registered with Claude Code (optional); c copies the claude mcp add command
mcp vibe     warn   not registered with Vibe (optional); c copies the vibe mcp add command
skill        warn   not found (optional); c copies the commands to install it
skill vibe   warn   not found (optional); c copies the commands to install it
binary       fail   total-recall is not on PATH; put it there or use an absolute path in the hooks
backups      fail   ~/Documents/total-recall does not exist (TUI fix: create the directory)
transcripts  ok     ~/.claude/projects
data vibe    ok     ~/.vibe: 2 sessions, 1 subagent
archive      fail   ~/Library/Application Support/total-recall/archive.db missing; run ingest all (actions) or wait for the first hook
```

Mit eingeschaltetem [Cowork](20-konfiguration.md#harness-cowork) gibt es nur die Zeile `data cowork`, denn Cowork kennt keine Hooks. Sie zählt die Sessions im Sitzungsverzeichnis von Claude Desktop und wie viele davon ein lokales Transkript haben (Ausgabe in einem synthetischen Home):

```text
CHECK        STATE  TEXT
config       ok     ~/.config/total-recall/config.toml loaded
hooks        fail   ~/.claude/settings.json not found; add the hook block (c copies it)
mcp          warn   not registered with Claude Code (optional); c copies the claude mcp add command
skill        warn   not found (optional); c copies the commands to install it
binary       fail   total-recall is not on PATH; put it there or use an absolute path in the hooks
backups      fail   ~/Documents/total-recall does not exist (TUI fix: create the directory)
transcripts  fail   ~/.claude/projects not found; is Claude Code installed?
data cowork  ok     ~/Library/Application Support/Claude/local-agent-mode-sessions: 3 sessions, 2 with a local transcript
archive      fail   ~/Library/Application Support/total-recall/archive.db missing; run ingest all (actions) or wait for the first hook
```

Hat keine Session ein lokales Transkript, ist die Zeile ein Hinweis: `none with a local transcript (newer Cowork sessions run in the cloud)`. Fehlt das Verzeichnis, ebenso (`not found; is Claude Desktop installed and dir right?`). `doctor --harness cowork` prüft die Transkripte mit den Regeln von Claude Code:

```text
harness cowork: 3 sources, 12 lines
versions (newest first): 2.1.300 (10)
no unknown record types, content blocks or missing fields
```

Für den Export von claude.ai prüft `doctor --harness claude-ai` die bisher importierten Exporte. Gezählt werden Chats und Nachrichten (`lines`); gemeldet werden Felder (`unknown fields`, als `conversation.FELD`, `message.FELD`, `block.FELD`, `attachment.FELD`, `file.FELD`) und Inhaltstypen (`content/TYP`), die `import` nicht kennt, und fehlende Pflichtfelder, je mit der Stelle (`EXPORT:conversation N message M`), nie mit Inhalt. Unbekanntes geht nicht verloren: Es bleibt in `raw`. Gegen den Export oben:

```text
harness claude-ai: 1 sources, 6 lines
versions (newest first): none
no unknown record types, content blocks or missing fields
```

Je Prüfung `name`, `ok` (Haken), `warn` (Hinweis an einer bestandenen Prüfung; weder `ok` noch `warn` ist ein Fehler), `text` (die Zeile der Setup-Seite, das Home-Verzeichnis als `~`) und `fix`: `null` oder was die TUI an dieser Stelle zu tun anbietet (`write template`, `create the directory`); die CLI führt es nicht aus. `ok` oben ist wahr, wenn alle Prüfungen bestehen. `--setup` verträgt sich nicht mit `--harness` und `--days` (`usage`).

**In der TUI.** `doctor --setup` ist die Seite **setup** der [Config-Ansicht](30-tui.md#setup): `total-recall tui config`, ++shift+tab++ vom Status aus (oder Klick auf `setup`). Je Prüfung eine Zeile mit `√`, `!` oder `×` und demselben Text; ++up++/++down++ oder ein Klick markieren eine Zeile. Wo `fix` nicht `null` ist, bietet ++enter++ die Korrektur an (nach `y`), und `c` kopiert den Block der markierten Zeile in die Zwischenablage (den Hook-Block von Claude Code, Crush oder Vibe, das Plugin für OpenCode, den `claude mcp add`-Befehl bzw. auf den Zeilen `mcp crush`, `mcp opencode` und `mcp vibe` die [Zeile der jeweiligen Harness](../how-to/55-mcp-anbinden.md#andere-harnesses), auf den Zeilen `skill …` die [Befehle zum Installieren](../how-to/50-agenten-anbinden.md#als-skill-installieren), auf der Zeile einer nicht eingeschalteten Harness den `config set`-Befehl); die CLI führt nichts davon aus.

![`doctor --setup` in der TUI: die Prüfungen mit Haken, Hinweis oder Fehler](../assets/screenshots/config-setup.png)

*`doctor --setup` in der TUI: die Prüfungen mit Haken, Hinweis oder Fehler*

![Die Zeile `mcp` markiert: darunter der Befehl, der den MCP-Server einträgt](../assets/screenshots/config-setup-mcp.png)

*Die Zeile `mcp` markiert: darunter der Befehl, der den MCP-Server einträgt*

![Config, Seite setup: Vibe ist installiert, aber nicht eingeschaltet; die Zeile vibe nennt das, darunter der Befehl zum Einschalten](../assets/screenshots/config-setup-not-enabled.png)

*Vibe ist installiert, aber nicht eingeschaltet: Die Zeile `vibe` ist markiert, darunter der Befehl, den ++c++ kopiert. Dasselbe gilt für Crush und OpenCode*

![Config, Seite setup mit Crush: die Zeile hooks crush meldet fehlende Hooks in ~/.config/crush/crushrc, darunter die Zeilen zum Kopieren (c); data crush nennt die Projekte von Crush](../assets/screenshots/config-setup-crush.png)

*Seite setup mit eingeschaltetem Crush, dessen Konfiguration eine `crushrc` ist: `hooks crush` ist markiert und meldet, dass dort `TurnEnd` und `SessionEnd` fehlen; darunter die Zeilen in `crushrc`-Syntax, die ++c++ kopiert (mit einer `crush.json` der JSON-Block). `data crush` zählt die Projekte und Datenbanken von Crush*

![Config, Seite setup mit OpenCode: die Zeile plugin opencode meldet, dass das Plugin fehlt, darunter das Plugin zum Kopieren (c); data opencode nennt die Datenbank](../assets/screenshots/config-setup-opencode.png)

*Seite setup mit eingeschaltetem OpenCode: `plugin opencode` ist markiert, das Plugin fehlt noch; darunter das Plugin, das ++c++ kopiert. `data opencode` nennt die Datenbank*

![Config, Seite setup mit Vibe: die Zeile hooks vibe meldet fehlende Hooks in ~/.vibe/hooks.toml, darunter der Block zum Kopieren (c); data vibe zählt die Sessions und Subagenten](../assets/screenshots/config-setup-vibe.png)

*Seite setup mit eingeschaltetem Vibe: `hooks vibe` ist markiert und meldet, dass `notification` und `session_end` fehlen; darunter der Block für `hooks.toml`, den ++c++ kopiert. `data vibe` zählt die Sessions und Subagenten*

![Config, Seite setup mit Cowork: die Zeile data cowork nennt das Sitzungsverzeichnis von Claude Desktop und wie viele Sessions dort ein lokales Transkript haben](../assets/screenshots/config-setup-cowork.png)

*Seite setup mit eingeschaltetem Cowork: `data cowork` ist markiert und zählt die Sessions im Sitzungsverzeichnis von Claude Desktop; eine Zeile für Hooks gibt es nicht*

## `hooks print` { #hooks-print }

Gibt die Hook-Konfiguration einer Harness aus, bei Claude Code und Crush als JSON: für Claude Code den Block für `~/.claude/settings.json`, für Crush den für `~/.config/crush/crush.json`. OpenCode hat keine Hooks; für `--harness opencode` gibt der Befehl stattdessen ein Plugin (JavaScript) für `~/.config/opencode/plugins/total-recall.js` aus, das die Datenbank aus [`[harness.opencode]`](20-konfiguration.md#harness-opencode) nennt. Für `--harness vibe` sind es Einträge (TOML) für `~/.vibe/hooks.toml` bzw. `$VIBE_HOME/hooks.toml`.

```sh
total-recall hooks print --harness claude
total-recall hooks print --harness crush
total-recall hooks print --harness opencode > ~/.config/opencode/plugins/total-recall.js
total-recall hooks print --harness vibe >> ~/.vibe/hooks.toml
total-recall hooks print --binary "$(command -v total-recall)"   # mit absolutem Pfad
```

| Option | Bedeutung |
|---|---|
| `--harness NAME` | `claude` (Default), `crush`, `opencode` oder `vibe` |
| `--crushrc` | nur mit `--harness crush`: die Hooks als Zeilen für Crushs Shell-Konfiguration `~/.config/crush/crushrc` (`hook add <Event> --command '…'`) statt des Blocks für `crush.json` |
| `--binary BEFEHL` | Befehl in den Hooks, Default `total-recall` |

Den Block und was jeder Hook tut: [Hooks einrichten](../how-to/20-hooks-einrichten.md), für Crush [Crush anbinden](../how-to/25-crush-anbinden.md#3-hooks-eintragen), das Plugin für OpenCode [OpenCode anbinden](../how-to/26-opencode-anbinden.md#3-plugin-eintragen), für Vibe [Vibe anbinden](../how-to/29-vibe-anbinden.md#2-hooks-eintragen). In der TUI zeigt und kopiert die Seite [setup](30-tui.md#setup) dieselben Blöcke.

## `mcp` { #mcp }

Startet den lesenden MCP-Server auf stdin/stdout. Claude Code startet ihn als Unterprozess; du rufst ihn selten selbst auf. Kein Port, kein Daemon, nur lesend. Einrichten und Tools: [Archiv per MCP anbinden](../how-to/55-mcp-anbinden.md).

```sh
total-recall mcp
total-recall mcp --project kompass           # nur dieses Projekt
total-recall mcp --tenant acme               # nur dieser Mandant
total-recall mcp print                       # der Eintrag als JSON
total-recall mcp print --command             # die Zeile `claude mcp add …`
total-recall mcp print --harness vibe        # für crush, opencode oder vibe
total-recall mcp print --binary "$(command -v total-recall)"
```

Der Server bietet die Tools `search`, `sessions`, `show`, `stats`, `memory`, `status`, `timeline` und `handoff`. Jedes führt den gleichnamigen Befehl mit `--json` aus ([`handoff`](#handoff) liefert Markdown, JSON nur mit `json: true` und dann [ohne Seiten](../how-to/55-mcp-anbinden.md#handoff)); Ausgabe und [Fehlerobjekt](#ausgabe) sind die der CLI. Ein Ergebnis ist bei jedem Tool auf 32 KiB begrenzt, ohne dass etwas fehlt: Ist die CLI-Ausgabe größer, kommt sie in **Seiten**. Der erste Inhalt ist eine vollständige Seite (gültiges CLI-JSON mit ganzen Einträgen der Seitenliste, alle Summen und übrigen Felder auf jeder Seite), ein zweiter nennt `page` und `next.cursor`. Das Tool mit denselben Argumenten und `cursor` holt die nächste Seite ([Seiten](../how-to/55-mcp-anbinden.md#seiten)). Jeder Aufruf öffnet das Archiv neu und schreibgeschützt. Die persistenten Optionen `--config`, `--db` und `--tz` gelten auch für die Tools.

| `mcp` | Bedeutung |
|---|---|
| `--project NAME` | der Server sieht nur dieses Projekt (Name, Pfad oder Remote-URL; genau eines) |
| `--tenant NAME` | der Server sieht nur die Sessions dieses Mandanten und das [Gedächtnis](#memory), das ihm selbst gehört und dessen Projekt nur Sessions von ihm hat. Braucht Schema v18, gegen ein älteres Archiv startet er nicht |

Ein Aufruf, der ein anderes Projekt oder einen anderen Mandanten verlangt, ist ein Fehler. Was die Einschränkung umfasst: [Je Kundenprojekt einbinden](../how-to/55-mcp-anbinden.md#festlegen).

| `mcp print` | Bedeutung |
|---|---|
| `--harness NAME` | `claude` (Default), `crush`, `opencode` oder `vibe`: JSON für `.mcp.json`, `crush.json` bzw. `opencode.json`, für Vibe TOML für `config.toml` |
| `--binary BEFEHL` | Befehl im Eintrag, Default `total-recall` |
| `--command` | statt des Eintrags die Zeile, die ihn einträgt: `claude mcp add --scope user total-recall -- BEFEHL mcp`, `opencode mcp add …`, `vibe mcp add …`, für Crush die Zeile `mcp add …` der `crushrc` |
| `--project NAME`, `--tenant NAME` | Eintrag für einen [festgelegten](../how-to/55-mcp-anbinden.md#festlegen) Server. Beide werden wie beim Start des Servers gegen Konfiguration und Archiv geprüft: Ein unbekannter Name ist ein Fehler, und nichts wird ausgegeben (ohne Archiv entfällt die Prüfung); `--command` trägt ihn dann nur für das Projekt ein (`claude`: `--scope local`, `opencode`: ohne `--global`, `crush`: Zeile für die `crushrc` des Projekts; `vibe` kann das nicht und meldet einen Fehler) |

Ausgaben je Harness und die Setup-Prüfung samt TUI: [Crush, OpenCode und Mistral Vibe](../how-to/55-mcp-anbinden.md#andere-harnesses). `mcp print` schreibt nichts in die Einstellungen einer Harness.

## `llm --skill` { #llm }

Gibt die eingebettete Anleitung für Agenten aus (`SKILL.md`). Siehe [Agenten anbinden](../how-to/50-agenten-anbinden.md).

```sh
total-recall llm --skill
```

## `config show` / `config init` / `config set` / `config unset` { #config }

```sh
total-recall config show          # wirksame Konfiguration mit Herkunft je Wert
total-recall config show --json
total-recall config init          # kommentierte Vorlage schreiben (überschreibt nie)
total-recall config set tui.view stats   # einen Schlüssel in die Datei schreiben
total-recall config unset tui.view       # zurück auf den Default
```

```text
config file: /Users/me/.config/total-recall/config.toml (default, loaded)

KEY              VALUE                                                          ORIGIN
db               /Users/me/Library/Application Support/total-recall/archive.db  default
timezone         Europe/Berlin                                                  default
backup.dir       /Users/me/Documents/total-recall                               file
…
log (effective)  /Users/me/Library/Application Support/total-recall/total-recall.log  default
```

`ORIGIN` ist `default`, `file`, `env` oder `flag`. `config init` schreibt an den Ort, den `--config` bzw. `TOTAL_RECALL_CONFIG` nennt, sonst nach `~/.config/total-recall/config.toml`. Siehe [Konfiguration](20-konfiguration.md).

**`config show --json`** enthält neben `values` und `problems` zwei Listen für eine Oberfläche, die Einstellungen bearbeitet (immer vorhanden):

- `catalog`: je Schlüssel `key`, `kind` (`string`, `path`, `clock`, `bool`, `int`, `float`, `duration`, `enum`, `list`, `table`), `enum` (die erlaubten Werte, sonst `[]`), `default` (der eingebaute Wert, `null` bei einer Tabelle oder wenn leer) und `help` (eine Zeile). Es ist derselbe Katalog, den die Einstellungsseite der TUI und `config set` verwenden, mit den Tastenbelegungen `keys.<aktion>`.
- `projects`: die `[[project]]`-Definitionen strukturiert in Dateireihenfolge, je `position` (ab 1), `name`, `description`, `color` (beide `null`, wenn leer) und `match` (Liste); dasselbe Objekt wie in der Ausgabe von [`config project`](#config-project). In `values` bleibt `project` ein Text.

**`config set SCHLÜSSEL WERT` und `config unset SCHLÜSSEL`** ändern dieselbe Datei wie die Einstellungsseite der TUI und rufen dieselben Funktionen auf: Der Wert wird nach der Art des Schlüssels geprüft (Bool, Zahl, Dauer wie `20m`, Liste, erlaubte Werte), Kommentare und Reihenfolge bleiben, eine fehlende Datei entsteht aus der Vorlage, die alte Fassung bleibt als `<Datei>.bak`. Ist `config.toml` ein Symlink, bleibt er erhalten und die Zieldatei wird geschrieben. Hat die Datei mehrere harte Links (etwa in einem Dotfiles-Verzeichnis), wird sie nach der Prüfung der neuen Fassung an Ort und Stelle überschrieben, damit alle Namen denselben Stand sehen; sonst entstünde ein neuer Inode und die andere Kopie bliebe still alt. Bricht das Schreiben ab, liegt die Sicherung `<Datei>.bak` daneben. Die Einstellungsseite der TUI nimmt denselben Weg. Das Ergebnis muss ohne neues Problem laden. `unset` kommentiert die Zeile aus, sodass wieder Default, Umgebung oder Flag gelten. Beide schreiben nur `config.toml`, nie das Archiv, und öffnen es nicht. Tabellen (`project`, `account`, `worktime.category`, `accounts`) lassen sich so nicht setzen; für `[[project]]` siehe `config project`.

**In der TUI.** `config set` und `unset` sind die Seite **settings** der [Config-Ansicht](30-tui.md#settings): `total-recall tui config`, ++tab++ (oder ein Klick auf `settings`), mit ++up++/++down++ oder dem Mausrad zum Schlüssel, ++enter++ schreibt (`set`), `d` setzt zurück (`unset`). Der Katalog aus `config show --json` ist, was die TUI unter der Linie zeigt: Hilfetext, erlaubte Werte und Default des markierten Schlüssels.

![Seite Settings: Wert und Herkunft je Schlüssel; unter der Linie der Katalogeintrag des markierten Schlüssels (Hilfetext, Default)](../assets/screenshots/config-settings-list.png)

*Seite Settings: Wert und Herkunft je Schlüssel; unter der Linie der Katalogeintrag des markierten Schlüssels (Hilfetext, Default)*

![Die Eingabezeile entspricht `config set SCHLÜSSEL WERT`; ++enter++ schreibt, ++esc++ verwirft](../assets/screenshots/config-settings.png)

*Die Eingabezeile entspricht `config set SCHLÜSSEL WERT`; ++enter++ schreibt, ++esc++ verwirft*

![Ein abgelehnter Wert entspricht der Fehlerart `validation`: nichts wird geschrieben](../assets/screenshots/config-settings-invalid.png)

*Ein abgelehnter Wert entspricht der Fehlerart `validation`: nichts wird geschrieben*

```sh
$ total-recall config set tui.view stats --json
{
  "file": "/Users/me/.config/total-recall/config.toml",
  "key": "tui.view",
  "value": "stats",
  "origin": "file",
  "default": "search",
  "changed": true
}
```

Alle Schlüssel sind immer vorhanden; `value` und `default` sind `null`, wenn leer. `changed` ist `false`, wenn die Datei den Wert schon hatte (`set`) bzw. den Schlüssel nicht setzte (`unset`). Ein Wert, den Umgebung oder Flag überschreibt, wird trotzdem geschrieben; `origin` zeigt dann den Überschreiber. Unbekannter Schlüssel, falscher Wert oder ein Ergebnis mit Problem sind Fehler der Art `validation`, die Datei bleibt unberührt.

### `config project` { #config-project }

```sh
total-recall config project add kompass --match '~/src/kompass*' --match 'https://git.invalid/mara/kompass' --description Wanderkarten --color blue
total-recall config project set kompass --description "Karten und Routen"   # nur die genannten Felder
total-recall config project set kompass --name kompass-app --color ""       # umbenennen, Farbe entfernen
total-recall config project move kompass --to 1                              # an den Anfang: die erste passende Definition gewinnt
total-recall config project rm kompass
```

Pflegt die `[[project]]`-Definitionen wie die Seite Projects der TUI (`AddProject`, `SetProject`, `RemoveProject`, `MoveProject`): Kommentare und Reihenfolge der Datei bleiben, die alte Fassung bleibt als `<Datei>.bak`, nur `config.toml` ändert sich, nie das Archiv. Definitionen werden über den **Namen** angesprochen. `add` braucht mindestens ein `--match` (wiederholbar); `set` ändert nur die Felder mit Flag, `--match` ersetzt dabei alle Muster, ein leeres `--description` oder `--color` entfernt den Wert; `move --to POSITION` zählt ab 1.

Jeder Aufruf mit `--json` liefert:

```json
{
  "file": "/Users/me/.config/total-recall/config.toml",
  "action": "add",
  "changed": true,
  "project": {"position": 1, "name": "kompass", "description": "Wanderkarten", "color": "blue", "match": ["~/src/kompass*"]},
  "projects": [ … alle Definitionen in Dateireihenfolge … ]
}
```

`project` ist die Definition nach der Änderung (bei `rm` die gelöschte), `position` ihre Stelle in der Datei ab 1; `description` und `color` sind `null`, wenn leer; `changed` ist `false`, wenn nichts zu tun war (`move` an die Stelle, an der sie steht). Eine Definition, die nicht besteht (ohne Muster, unbekannte Farbe, Name doppelt, Position außerhalb), ist ein Fehler der Art `validation`; ein unbekannter Name ein `not_found`; die Datei bleibt dann unberührt.

**In der TUI.** Dieselben Änderungen macht die Seite **projects**: `total-recall tui config`, ++tab++ zweimal. `add` ist ++enter++ oder `a` auf einem Pfad unter `UNMATCHED` (oder `a` in der Liste), `set` das Formular (++enter++ auf einer Definition), `rm` ist `x` mit Rückfrage, `move` sind `K`/`J`; geschrieben wird mit `y`. Alles geht auch per Klick auf die Zeile. Rezept mit allen Zuständen: [Projekte definieren](../how-to/67-projekte-definieren.md#in-der-tui).

![`config project set` in der TUI: das Formular einer Definition mit Farbwahl und Vorschau](../assets/screenshots/config-projects-edit.png)

*`config project set` in der TUI: das Formular einer Definition mit Farbwahl und Vorschau*

![`config project rm` in der TUI: `x` fragt nach, `y` löscht](../assets/screenshots/config-projects-delete.png)

*`config project rm` in der TUI: `x` fragt nach, `y` löscht*

### `config projects` { #config-projects }

```sh
total-recall config projects                 # Definitionen, Pfade des Archivs, Zuordnung
total-recall config projects --json
total-recall config projects --preview --name notizen --match '~/notizen' --json   # Entwurf prüfen, nichts wird gespeichert
```

Zeigt, was die Seite Projects der TUI zeigt, mit denselben Funktionen (`store.ProjectKeys`, Resolver, Vorschau): die `[[project]]`-Definitionen mit Pfaden und Sessions, die Projektschlüssel des Archivs (Git-Root, sonst Arbeitsverzeichnis) mit dem Projekt, zu dem sie gehören, und die Schlüssel ohne Definition. Gezählt werden Haupt-Sessions mit Arbeitsverzeichnis; Subagent-Sessions gehören zu ihrer Eltern-Session. Das Archiv wird nur gelesen.

**Summe = Teile.** Die `sessions` aller `definitions` plus `unassigned.sessions` plus `temporary.sessions` ergeben `totals.sessions`, ebenso die `sessions` aller `keys`; für `paths` gilt dasselbe. Ein Test prüft das an der echten `--json`-Ausgabe des Demo-Archivs gegen eine SQL-Zählung.

```json
{
  "definitions": [{"position": 1, "name": "kompass", "description": "Wanderkarten", "color": "blue", "match": ["~/src/kompass*"], "paths": 1, "sessions": 328}],
  "keys": [{"key": "/home/mara/src/kompass", "name": "kompass", "dir": false, "remote": "https://git.invalid/mara/kompass", "sessions": 328, "last": "2026-10-31T16:42:00.000Z", "project": "kompass"}],
  "unassigned": {"paths": 6, "sessions": 428},
  "temporary": {"paths": 0, "sessions": 0},
  "totals": {"paths": 7, "sessions": 756},
  "problem": null,
  "preview": null
}
```

**Temporäre Verzeichnisse.** Pfade unter [`temp_dirs`](20-konfiguration.md#temp-dirs), die keine Definition trifft, sind kein Projekt: Sie zählen nicht zu `unassigned`, sondern zu `temporary`, und tragen in `keys` `"temporary": true`. Mit `temp_dirs = ["/home/mara/notizen"]` auf dem Demo-Archiv:

```text
PATH                        SESSIONS  PROJECT
/home/mara/src/kompass      328       kompass
/home/mara/src/wetterwarte  221       wetterwarte
/home/mara/src/fahrtenbuch  94        fahrtenbuch
/home/mara/notizen          60        (temporary)
/home/mara/dotfiles         51        -
/claude.ai                  1         -
/claude.ai/Reiseplanung     1         -

756 sessions in 7 paths; 53 sessions in 3 paths without a project; 60 sessions in 1 temporary paths
```

`keys` sind nach Sessions absteigend sortiert; `name` ist der Name ohne Definition, `project` die zugehörige Definition (`null`: kein Projekt), `remote` und `last` sind `null`, wenn unbekannt. `problem` nennt den ersten Fehler der Definitionsliste (sonst `null`); Definitionen, die nicht bestehen, bleiben bei der Zuordnung draußen. Alle Schlüssel sind immer vorhanden.

**`--preview`** prüft einen Entwurf, ohne zu speichern (`--match` wiederholbar und Pflicht, `--name`, `--description`, `--color` wie bei [`config project add`](#config-project)). Trägt der Entwurf den Namen einer vorhandenen Definition, ersetzt er sie (`replaces`), sonst kommt er ans Ende; die erste passende Definition gewinnt, deshalb nimmt eine frühere ihm Pfade weg. `preview` enthält `definition`, `paths` und `sessions` (was der Entwurf bekäme), `matched_sessions` (alles, was seine Muster treffen), `matches` (je Treffer `key`, `name`, `sessions`, `taken_by` oder `null`) und `text`, die Zeile der TUI („matches 1 path · 328 sessions: kompass“). Auch hier gilt Summe = Teile: Die `sessions` der Treffer ohne `taken_by` sind `sessions`, mit `taken_by` dazu `matched_sessions`. Ohne `--preview` sind die Entwurfs-Flags ein Fehler (`usage`), ein leeres Muster oder eine falsche Farbe `validation`.

**In der TUI.** `config projects` ist die Seite **projects** (`total-recall tui config`, ++tab++ zweimal): oben die Definitionen mit Sessions und Mustern, darunter unter `UNMATCHED` die Pfade ohne Projekt und, wenn es welche gibt, die Zeile `TEMPORARY` mit der Zahl der Sessions und Pfade unter `temp_dirs`, mit den Zahlen der Ausgabe. `--preview` ist die Vorschau beim Bearbeiten eines Musters: Die Zeile `pattern …` unter der Linie zeigt beim Tippen, welche Pfade und wie viele Sessions es trifft und was eine frühere Definition wegnimmt.

![`config projects` in der TUI: Definitionen und Pfade ohne Projekt](../assets/screenshots/config-projects.png)

*`config projects` in der TUI: Definitionen und Pfade ohne Projekt*

![`config projects --preview` in der TUI: die Vorschau zeigt beim Tippen, was das Muster trifft](../assets/screenshots/config-projects-pattern.png)

*`config projects --preview` in der TUI: die Vorschau zeigt beim Tippen, was das Muster trifft*

![`config projects` in der TUI mit `temp_dirs`: unten die Zeile TEMPORARY](../assets/screenshots/config-projects-temp.png)

*`config projects` in der TUI mit `temp_dirs`: unten die Zeile `TEMPORARY`*

## `version` { #version }

Gibt die Version aus, eine Zeile, sonst nichts. `total-recall --version` (kurz `-v`) tut dasselbe.

```sh
$ total-recall version
1.0.0
$ total-recall --version
1.0.0
```

Ein Release-Build zeigt die Version ohne `v`. Ein Build aus dem Quellcode zeigt die Ausgabe von `git describe` (etwa `v1.0.0-3-gabc1234`) oder `dev`, wenn beim Bauen keine Version gesetzt wurde.

## `completion` { #completion }

Erzeugt Shell-Vervollständigung (bash, zsh, fish, powershell). Bei der Installation per Homebrew ist das schon erledigt.

```sh
total-recall completion zsh > "${fpath[1]}/_total-recall"
```
