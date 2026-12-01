---
title: OpenCode anbinden
icon: lucide/code
---
# OpenCode anbinden

[OpenCode](https://opencode.ai) ist eine weitere Harness neben Claude Code und Crush. `total-recall` archiviert ihre Sessions genauso: durchsuchbar, in `sessions`, `show`, `stats` und der TUI, mit Harness `opencode`. Standardmäßig ist das aus. Gebaut und geprüft gegen OpenCode 2.4.3.

## Wo OpenCode seine Sessions ablegt

OpenCode schreibt kein Transkript, sondern hält alle Sessions aller Projekte in **einer** SQLite-Datenbank: `~/.local/share/opencode/opencode.db` (mit `$XDG_DATA_HOME` unter `$XDG_DATA_HOME/opencode/opencode.db`, auch auf macOS). Die Datei entsteht mit der ersten Session; `opencode debug paths` zeigt den Ort (Zeile `db`).

Gelesen wird nur: `total-recall` öffnet die Datenbank schreibgeschützt (`mode=ro`), auch während OpenCode läuft, und schreibt nie in die Daten von OpenCode. Eine Antwort, die OpenCode gerade noch streamt, wartet bis zum nächsten Lauf; nur fertige Nachrichten kommen ins Archiv (siehe [Datenbanken als Quelle](../explanation/design.md#cursor-quellen) und [OpenCode](../explanation/design.md#opencode)).

## 1. Einschalten

```sh
total-recall config set harness.opencode.enabled true
```

```text
harness.opencode.enabled = true (file)
```

Liegt die Datenbank nicht am Standardort, setze sie mit `total-recall config set harness.opencode.db PFAD` (Referenz: [`[harness.opencode]`](../reference/20-konfiguration.md#harness-opencode)). Prüfen:

```sh
total-recall config show | grep harness.opencode
```

```text
harness.opencode.enabled                   true                                          file
harness.opencode.db                        /home/mara/.local/share/opencode/opencode.db  default
```

In der TUI geht dasselbe in der Ansicht **4 config**, Seite **settings** (siehe [5. In der TUI](#5-in-der-tui)).

## 2. Einmal alles einlesen

```sh
total-recall ingest --all
```

```text
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 30 new events, 10 meta records, 4 sessions touched (93ms)
```

Die eine „Datei“ ist `opencode.db`. Ein zweiter Lauf liest nur, was sich seitdem geändert hat:

```text
scanned 1 files: 0 changed, 1 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched (1ms)
```

Danach erscheinen die Sessions wie die der anderen Harnesses:

```sh
total-recall sessions --harness opencode
```

```text
START             DUR  ID                NAME                                   REPO         BRANCH  HUMAN  AGENT
2026-10-30 19:30  21s  ses_e71ec93bfffe  Kilometerpauschale 2026                fahrtenbuch          1      2
2026-10-30 18:40  1m   ses_e721a5a7fffe  Fahrtenbuch als PDF für das Finanzamt  fahrtenbuch          1      5
2026-10-28 19:05  5m   ses_e7c502f1fffe  Kilometersprung beim Import            fahrtenbuch          3      6
```

Der Titel ist der, den OpenCode für die Session erzeugt hat; das Arbeitsverzeichnis ist das der Session in OpenCode, daraus löst `total-recall` wie gewohnt Repo und Branch auf. Die kurze ID hat bei OpenCode 16 Zeichen: `ses_` und die Zeitmarke der Session, die erst dort eindeutig wird. `show` nimmt sie:

```sh
total-recall show ses_e7c502f1fffe
```

```text
Kilometersprung beim Import
opencode:ses_e7c502f1fffeKmSprungDemo01
time    2026-10-28 19:05 – 2026-10-28 19:10  (5m)
repo    /home/mara/src/fahrtenbuch
branch  
cwd     /home/mara/src/fahrtenbuch

── 2026-10-28 19:05:00  human (typed)
Beim Import aus der Tacho-App gibt es einen Kilometersprung nach hinten. Finde die betroffenen Fahrten.

── 2026-10-28 19:05:15  agent
Ich suche die Fahrten, bei denen der Kilometerstand kleiner wird.

── 2026-10-28 19:05:34  agent
Der Import sortiert nach Ankunft statt nach Abfahrt. Zwei Fahrten am selben Abend tauschen dadurch die Reihenfolge, daher der Kilometersprung. Ich sortiere nach Abfahrt.

── 2026-10-28 19:07:00  human (bash)
!go test ./import/...
…
```

Ein Subagent (in OpenCode ein Aufruf des Werkzeugs `task`) ist eine eigene Session mit Verweis auf die Eltern-Session; `sessions --subagents` zeigt ihn mit, hier „Alte Monate prüfen (@general subagent)“. Seine erste Eingabe kommt vom Agenten der Eltern-Session und zählt deshalb nicht als deine (Actor `peer`).

## 3. Plugin eintragen

OpenCode kennt keine Hooks, die Shell-Befehle starten, aber Plugins. `hooks print` gibt für OpenCode deshalb ein Plugin aus (JavaScript), das `total-recall` aufruft:

```sh
mkdir -p ~/.config/opencode/plugins
total-recall hooks print --harness opencode > ~/.config/opencode/plugins/total-recall.js
```

Mit `$XDG_CONFIG_HOME` gehört die Datei nach `$XDG_CONFIG_HOME/opencode/plugins/total-recall.js`. Findet OpenCode `total-recall` nicht im `PATH` (der Hintergrunddienst von OpenCode hat oft einen kürzeren), setze einen absoluten Pfad: `total-recall hooks print --harness opencode --binary "$(command -v total-recall)"`. Das Plugin nennt die Datenbank aus `[harness.opencode]`, unterhalb des Home-Verzeichnisses mit `~`, das es beim Laden ergänzt; so passt dieselbe Datei auf jeden Rechner (etwa aus den dotfiles). Nach einer Änderung von `db` das Plugin neu schreiben. Danach OpenCode neu starten (`opencode service restart`, falls der Hintergrunddienst läuft). Der Anfang der Datei:

```js
// total-recall plugin for OpenCode, written by
//   total-recall hooks print --harness opencode
// Put it into ~/.config/opencode/plugins/total-recall.js.
//
// It archives OpenCode's sessions with total-recall: at start everything
// (and a backup when the last one is older than a day), after every turn
// OpenCode's database. It never blocks OpenCode: it starts total-recall in
// the background and does not wait; errors only go to OpenCode's log, and
// total-recall logs its own next to its archive.
import { spawn } from "node:child_process"
import { homedir } from "node:os"
import { join } from "node:path"

const BIN = "total-recall"
const DB = home("~/.local/share/opencode/opencode.db")
```

Was das Plugin tut:

| Wann | Wirkung |
|---|---|
| OpenCode startet (das Plugin wird geladen) | liest die Datenbank und dazu alle Quellen nach (wie `SessionStart` bei Claude Code) und legt höchstens einmal am Tag ein Backup an |
| eine Runde endet (`session.execution.succeeded`, `…failed`, `…interrupted`) | liest die Datenbank; mehrere Runden, die binnen zwei Sekunden enden (Subagenten), liest ein Lauf |

Das Plugin bremst OpenCode nicht: Es startet `total-recall ingest --hook --detach` im Hintergrund und wartet nicht; Fehler landen im Log von OpenCode bzw. im Log von `total-recall` ([Einlesen über Hooks](../explanation/hooks.md)). Weil die Ereignisse von OpenCode nur die Session nennen, übergibt das Plugin die Datenbank selbst als `transcript_path`.

Ohne Plugin kommen die Sessions trotzdem ins Archiv, nur später: mit jedem `total-recall ingest --all`, also auch mit jedem Session-Start in Claude Code, wenn dessen Hooks eingerichtet sind.

## 4. Prüfen

Ob das Plugin liegt und die Datenbank da ist, zeigt die Prüfung der Installation; vor dem Ablegen des Plugins:

```sh
total-recall doctor --setup
```

```text
CHECK            STATE  TEXT
…
plugin opencode  fail   ~/.config/opencode/plugins/total-recall.js not found; save the plugin there (c copies it)
…
data opencode    ok     ~/.local/share/opencode/opencode.db
…
```

Danach steht dort `plugin opencode  ok     ~/.config/opencode/plugins/total-recall.js: after every turn`. Ist die Datei ein anderes Plugin, oder nennt sie eine andere Datenbank als `[harness.opencode] db`, sagt die Zeile es; dann das Plugin neu schreiben. `data opencode` warnt, solange OpenCode die Datenbank noch nicht angelegt hat.

Ob `total-recall` das Format der Datenbank kennt:

```sh
total-recall doctor --harness opencode --days 0
```

```text
harness opencode: 1 sources, 27 lines
versions (newest first): 2.4.3 (4)
no unknown record types, content blocks or missing fields
```

Bei OpenCode ist eine „line“ eine Zeile der Tabellen `session_message` oder `session_part` (eine Nachricht oder ein Teil einer Antwort), die „version“ die OpenCode-Version, mit der eine Session angelegt wurde. Nach einem Update von OpenCode meldet `doctor` neue Nachrichtentypen, Inhaltstypen, Tool-Zustände, fehlende Tabellen und Schema-Migrationen, die jünger sind als die, gegen die `total-recall` gebaut ist (`migration/<id>`), und endet dann mit Exit-Code 2 ([`doctor`](../reference/10-befehle.md#doctor)).

## 5. In der TUI

Sessions von OpenCode stehen in der TUI (`total-recall tui`) neben denen von Claude Code und Crush; es gibt nichts umzuschalten. Die Bilder stammen aus dem synthetischen Demo-Archiv, in dem die erfundene Entwicklerin im Projekt `fahrtenbuch` auch mit OpenCode arbeitet.

**Suchen.** In der Ansicht **1 search** (++1++) den Suchbegriff tippen; die Treffer aus OpenCode-Sessions erscheinen in derselben Liste, rechts die Vorschau mit der Session-ID `opencode:…`. ++up++/++down++ oder ein Klick wählen einen Treffer.

![Suche: Treffer in Sessions von OpenCode, die Vorschau mit der ID opencode:](../assets/screenshots/search-opencode.png)

*Suche nach `Kilometersprung`: Eingabe und Antworten der OpenCode-Session „Kilometersprung beim Import“, rechts die Vorschau mit ID und Repo*

**Session lesen.** ++enter++ (oder ein Doppelklick) öffnet die Session; `T` blendet die Tool-Aufrufe ein und aus. Ein `!`-Befehl in OpenCode steht als Eingabe des Menschen mit Befehl und Ausgabe da. ++esc++ geht zurück zur Suche.

![Eine Session von OpenCode: Prompt, Antworten, Tool-Aufrufe und ein !-Befehl, die ID mit Präfix opencode:](../assets/screenshots/session-opencode.png)

*Die OpenCode-Session „Kilometersprung beim Import“ mit Tool-Aufrufen (`grep`, `read`) und dem `!go test` des Menschen*

**Zählen je Harness.** In der Ansicht **2 stats** (++2++) wählt ++a++ (oder ein Klick auf `agent`) die Dimension Agent: je Harness eine Reihe für Hauptsessions und eine für Subagenten. Dieselben Zahlen auf der Kommandozeile: `total-recall stats --period day --by agent`.

![Statistik je Agent: Hauptsessions und Subagenten je Harness, claude, crush und opencode getrennt](../assets/screenshots/stats-agent.png)

*Statistik je Agent: `opencode main` und `opencode subagent` neben Claude Code und Crush; die Zeilen der Tabelle ergeben zusammen die Kacheln*

Einschalten lässt sich OpenCode auch in der TUI: Ansicht **4 config**, Seite **settings**, Zeile `harness.opencode.enabled`, ++enter++, `true` ([Einstellungen in der TUI ändern](65-einstellungen-tui.md)).

**Plugin prüfen und kopieren.** Ansicht **4 config**, Seite **setup** (++shift+tab++ oder ein Klick auf `setup`): Mit eingeschaltetem OpenCode stehen dort die Zeilen `plugin opencode` (nach `hooks`) und `data opencode` (nach `transcripts`), dieselben wie bei `doctor --setup`. ++up++/++down++ oder ein Klick markiert `plugin opencode`; darunter steht das Plugin, ++c++ kopiert es in die Zwischenablage, zum Ablegen unter dem genannten Pfad. Schreiben tut die TUI die Datei nicht.

![Config, Seite setup mit OpenCode: die Zeile plugin opencode meldet, dass das Plugin fehlt, darunter das Plugin zum Kopieren (c); data opencode nennt die Datenbank](../assets/screenshots/config-setup-opencode.png)

*Seite setup mit OpenCode: `plugin opencode` markiert, das Plugin fehlt noch; darunter der Text, den ++c++ kopiert*

## Was anders ist als bei Claude Code

- **Tokens je Runde:** OpenCode speichert die Usage je Antwort des Modells (Eingabe, Ausgabe, Denken, Cache lesen und schreiben getrennt). `total-recall` hängt sie an das erste Event der Antwort; `tokens_out` enthält die Denk-Tokens wie bei Claude Code. Kosten stehen nur im Meta-Record `assistant` (`total-recall sql`, Tabelle `session_meta`).
- **Kein Projekt-Gedächtnis, keine Datei-Historie** im Sinne von Claude Code; Wechsel von Agent oder Modell und das Ende einer Runde (`idle`) stehen als Meta-Records im Archiv.
- **Denkblöcke** (`reasoning`) werden wie bei Claude Code nicht als Events gezeigt; sie stehen als Meta-Records `part/reasoning` im Archiv.
- **Titel:** OpenCode unterscheidet einen selbst gesetzten von einem erzeugten Titel nicht; `total-recall` führt ihn als erzeugten (`ai_title`).
- **Kein Account, keine Fortsetzung:** OpenCode kennt Forks einer Session, aber kein „fortgesetzt in“; die Felder bleiben leer.
