---
title: Crush anbinden
icon: lucide/sparkles
---
# Crush anbinden

[Crush](https://github.com/charmbracelet/crush) ist eine zweite Harness neben Claude Code. `total-recall` archiviert ihre Sessions genauso: durchsuchbar, in `sessions`, `show`, `stats` und der TUI, mit Harness `crush`. Standardmäßig ist das aus.

## Wo Crush seine Sessions ablegt

Crush schreibt kein Transkript, sondern je Projekt eine SQLite-Datenbank `<projekt>/.crush/crush.db`. Welche Projekte es gibt, steht in `projects.json` im globalen Datenverzeichnis von Crush (`~/.local/share/crush`, mit `$XDG_DATA_HOME` bzw. `$CRUSH_GLOBAL_DATA` woanders). `total-recall` liest `projects.json` und von jedem Projekt die `crush.db`.

Gelesen wird nur, und im Verzeichnis von Crush entsteht keine Datei: Läuft Crush nicht (keine `crush.db-wal`), öffnet `total-recall` die Datenbank als unveränderlich (`immutable=1`); läuft Crush, liest es schreibgeschützt (`mode=ro`) mit, auch was Crush noch nicht in die Hauptdatei übernommen hat. In die Daten von Crush schreibt `total-recall` nie. Eine Nachricht, die Crush gerade noch streamt, wartet bis zum nächsten Lauf; nur fertige Nachrichten kommen ins Archiv (siehe [Datenbanken als Quelle](../explanation/design.md#cursor-quellen)).

## 1. Einschalten

```sh
total-recall config set harness.crush.enabled true
```

Liegt das Datenverzeichnis nicht am Standardort, setze es mit `total-recall config set harness.crush.data_dir PFAD` (Referenz: [`[harness.crush]`](../reference/20-konfiguration.md#harness-crush)). Prüfen:

```sh
total-recall config show | grep crush
```

```text
harness.crush.enabled                      true                           file
harness.crush.data_dir                     /home/mara/.local/share/crush  default
```

In der TUI geht dasselbe in der Ansicht **4 config**, Seite **settings** (siehe [5. In der TUI](#5-in-der-tui)).

## 2. Einmal alles einlesen

```sh
total-recall ingest --all
```

```text
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 28 new events, 7 meta records, 3 attachments (0.0 MiB), 4 sessions touched (11ms)
```

Eine „Datei“ ist hier die `crush.db` eines Projekts. Ein zweiter Lauf liest nur, was neu ist:

```text
scanned 1 files: 0 changed, 1 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched (6ms)
```

Danach erscheinen die Sessions wie die von Claude Code:

```sh
total-recall sessions --harness crush
```

```text
START             DUR  ID        NAME                            REPO         BRANCH  HUMAN  AGENT
2026-10-30 21:00  2m   c4a1c003  Grafana-Panel für Niederschlag  wetterwarte          1      3
2026-10-29 21:20  10m  c4a1b002  CSV-Export der Messwerte        wetterwarte          2      4
2026-10-27 20:10  9m   c4a1a001  Regensensor kalibrieren         wetterwarte          3      6
```

Der Titel ist der, den Crush für die Session erzeugt hat. Das Arbeitsverzeichnis einer Session ist das Projekt aus `projects.json`; daraus löst `total-recall` wie gewohnt Repo und Branch auf.

## 3. Hooks eintragen

Damit neue Sessions laufend ins Archiv kommen, ruft Crush `total-recall` über Hooks auf. Den Block gibt `hooks print` aus:

```sh
total-recall hooks print --harness crush
```

```json
{
  "hooks": {
    "SessionEnd": [
      {
        "command": "total-recall ingest --hook --detach"
      },
      {
        "command": "total-recall backup --if-older 24h --detach"
      }
    ],
    "SessionStart": [
      {
        "command": "total-recall ingest --hook --detach"
      }
    ],
    "TurnEnd": [
      {
        "command": "total-recall ingest --hook --detach"
      }
    ]
  }
}
```

Er gehört in die globale Konfiguration von Crush, `~/.config/crush/crush.json` (bei bestehenden Hooks die Einträge ergänzen, nicht die ganze `hooks`-Sektion ersetzen). Findet Crush `total-recall` nicht im `PATH`, setze einen absoluten Pfad: `total-recall hooks print --harness crush --binary "$(command -v total-recall)"`.

Führst du Crushs Konfiguration als Shell-Datei `~/.config/crush/crushrc`, gibt `--crushrc` dieselben Hooks als Zeilen in deren Syntax aus. Crush führt `crush.json` und `crushrc` zusammen; leg die Hooks in eine der beiden (beide Dateien im selben Verzeichnis gehen auch, Crush warnt dann aber beim Start):

```sh
total-recall hooks print --harness crush --crushrc
```

```text
# total-recall: archive the sessions (total-recall hooks print --harness crush --crushrc)
hook add SessionStart --command 'total-recall ingest --hook --detach'
hook add TurnEnd --command 'total-recall ingest --hook --detach'
hook add SessionEnd --command 'total-recall ingest --hook --detach'
hook add SessionEnd --command 'total-recall backup --if-older 24h --detach'
```

Crush schreibt Event-Namen auch klein oder mit Unterstrich (`session_start`); `total-recall` erkennt sie so wie Crush.

Was die Hooks tun:

| Ereignis | Wirkung |
|---|---|
| `SessionStart` | liest die Datenbank des Projekts und dazu alle Quellen nach (`--all`) |
| `TurnEnd` | liest die Datenbank des Projekts, sobald Crush eine Antwort beendet hat |
| `SessionEnd` | liest ein letztes Mal und legt höchstens einmal am Tag ein Backup an |

Crush übergibt dem Hook keine Transkriptdatei, sondern das Arbeitsverzeichnis (`cwd`). `total-recall` sucht dazu das Projekt in `projects.json`, sonst die nächste `.crush/crush.db` darüber. Hooks bremsen Crush nicht: `--detach` kehrt sofort zurück, Fehler landen im Log ([Einlesen über Hooks](../explanation/hooks.md)).

## 4. Prüfen

```sh
total-recall doctor --harness crush --days 0
```

```text
harness crush: 1 sources, 24 lines
versions (newest first): 20261130000000 (24)
no unknown record types, content blocks or missing fields
```

Bei Crush ist eine „line“ eine Nachricht und die „version“ der Stand des Datenbankschemas (die letzte Migration von Crush). Nach einem Update von Crush meldet `doctor` neue Tabellen, Spalten oder Nachrichtenteile, die `total-recall` noch nicht kennt, und endet mit Exit-Code 2 ([`doctor`](../reference/10-befehle.md#doctor)).

Ob die Hooks eingetragen sind, sagt `doctor --setup` in den Zeilen `hooks crush` und `data crush` ([`doctor --setup`](../reference/10-befehle.md#doctor-setup)):

```sh
total-recall doctor --setup | grep crush
```

```text
hooks crush  fail   ~/.config/crush/crush.json lacks TurnEnd, SessionEnd; add the hook block (c copies it)
data crush   ok     ~/.local/share/crush/projects.json: 1 project, 1 database
```

Die Prüfung liest `crush.json` und `crushrc` zusammen wie Crush; ist nur eine `crushrc` da, nennt sie diese (`~/.config/crush/crushrc lacks …; add the hook lines (c copies them)`) und bietet die Zeilen in deren Syntax an.

In der TUI ist das die Seite **setup** der Ansicht **4 config** (++4++, dann ++shift+tab++ oder ein Klick auf `setup`): ++down++ markiert `hooks crush`, darunter erscheint der Block für `crush.json`, und ++c++ kopiert ihn in die Zwischenablage. Eintragen musst du ihn selbst; danach zeigt die Zeile einen Haken.

![Config, Seite setup mit Crush: die Zeile hooks crush meldet fehlende Hooks in ~/.config/crush/crushrc, darunter die Zeilen zum Kopieren (c); data crush nennt die Projekte von Crush](../assets/screenshots/config-setup-crush.png)

*Seite setup mit eingeschaltetem Crush, dessen Konfiguration eine `crushrc` ist: `hooks crush` ist markiert und meldet, dass dort `TurnEnd` und `SessionEnd` fehlen; darunter die Zeilen in `crushrc`-Syntax, die ++c++ kopiert (mit einer `crush.json` der JSON-Block). `data crush` zählt die Projekte und Datenbanken von Crush*

## 5. In der TUI

Sessions von Crush stehen in der TUI (`total-recall tui`) neben denen von Claude Code; es gibt nichts umzuschalten. Die Bilder stammen aus dem synthetischen Demo-Archiv, in dem die erfundene Entwicklerin im Projekt `wetterwarte` auch mit Crush arbeitet.

**Suchen.** In der Ansicht **1 search** (++1++) den Suchbegriff tippen; die Treffer aus Crush-Sessions erscheinen in derselben Liste, rechts die Vorschau mit der Session-ID `crush:…`. ++up++/++down++ oder ein Klick wählen einen Treffer.

![Suche über beide Harnesses: Treffer in Sessions von Crush neben denen von Claude Code](../assets/screenshots/search-crush.png)

*Suche nach `Regensensor`: zwei Crush-Sessions; die Vorschau zeigt die ID mit Präfix `crush:` und das Repo*

**Session lesen.** ++enter++ (oder ein Doppelklick) öffnet die Session; `T` blendet die Tool-Aufrufe ein und aus. Ein `!`-Befehl in Crush steht als Eingabe des Menschen mit Befehl und Ausgabe da. ++esc++ geht zurück zur Suche.

![Eine Session von Crush: im Kopf die Kosten als Summe der Session, Kontext und letzte Ausgabe als Werte des letzten Schritts; Prompt, Antworten und Tool-Aufrufe wie bei Claude Code](../assets/screenshots/session-crush.png)

*Die Crush-Session „Regensensor kalibrieren“: im Kopf die Kosten der Session und die Tokens des letzten Schritts (siehe [Kosten und Tokens](#kosten-und-tokens)), darunter die Tool-Aufrufe (`view`, `edit`) und das `!go test` des Menschen*

**Zählen je Harness.** In der Ansicht **2 stats** (++2++) wählt ++a++ (oder ein Klick auf `agent`) die Dimension Agent: je Harness eine Reihe für Hauptsessions und eine für Subagenten. Dieselben Zahlen auf der Kommandozeile: `total-recall stats --period day --by agent`.

![Statistik je Agent: Hauptsessions und Subagenten je Harness, claude und crush getrennt](../assets/screenshots/stats-agent.png)

*Statistik je Agent: `crush main` und `crush subagent` neben `claude main` und `claude subagent`; die Zeilen der Tabelle ergeben zusammen die Kacheln*

Einschalten lässt sich Crush auch in der TUI: Ansicht **4 config**, Seite **settings**, Zeile `harness.crush.enabled`, ++enter++, `true` ([Einstellungen in der TUI ändern](65-einstellungen-tui.md)).

## Bearbeitete Dateien { #dateien }

Crush hält je Session die Fassungen der Dateien fest, die der Agent bearbeitet hat (Tabelle `files`), jede Fassung ganz. `total-recall` archiviert sie wie die Sicherungskopien von Claude Code: je Fassung ein Meta-Record mit Pfad, Version und Zeit, der Inhalt einmal je Inhalt als Blob, Text maskiert. Das folgt [`ingest.store_file_history`](../reference/20-konfiguration.md#ingest) (Default `true`); mit `false` bleiben Pfad, Version und Zeit ohne Inhalt.

Gefunden werden die Fassungen über den Typ `file` der Suche, nach ihrem Inhalt:

```sh
total-recall search RainOffset --type file
```

```text
file  2026-10-27 20:11  /home/mara/src/wetterwarte/sensor/rain.go  Regensensor kalibrieren  crush:c4a1a001-0001-4000-8000-000000000001
    …tMM is subtracted from every reading. var offsetMM = config.[RainOffset]()
```

In der TUI: Ansicht **1 search**, Suchbegriff tippen, ++tab++ in die Typ-Zeile, `f` wählt `file` (und `e` nimmt `event` heraus); rechts steht die Fassung, ++enter++ öffnet die Session.

![Typ Datei (f) mit einer Version aus Crush: die Dateien, die Crush je Session festhält, gesucht nach Inhalt wie die Sicherungskopien von Claude Code](../assets/screenshots/search-file-crush.png)

*Typ Datei mit einer Version aus Crush: `sensor/rain.go` nach dem Edit der Session „Regensensor kalibrieren“, gefunden über `RainOffset`*

## Kosten und Tokens { #kosten-und-tokens }

Crush speichert keine Tokens je Nachricht. Je Session hält es drei Zahlen fest: die **Kosten** als Summe über alle Schritte der Session, dazu den **Kontext** (die Eingabe des letzten Schritts, mit Cache) und die **Ausgabe** des letzten Schritts; diese beiden überschreibt Crush bei jedem Schritt, sie sind keine Summen. Wie viele Tokens eine Crush-Session insgesamt verbraucht hat, weiß deshalb niemand, auch Crush nicht.

`total-recall` ordnet keiner Nachricht Tokens zu, die Events einer Crush-Session haben keine. Die drei Zahlen zeigt `show` im Kopf, jeweils beschriftet:

```sh
total-recall show crush:c4a1a001
```

```text
cost         $0.21  (sum of the session, Crush)
context      48200 tokens  (last step, Crush)
last output  5310 tokens  (last step, Crush)
```

Im JSON (`show --json`) steht dasselbe unter `session_usage` ([`show`](../reference/10-befehle.md#show)); die Events selbst haben `tokens_in` und `tokens_out` `null` (unbekannt, nicht 0), zum Beispiel eine Antwort des Agenten:

```json
"session_usage": {"harness": "crush", "cost": 0.21, "cost_scope": "session", "context_tokens": 48200, "last_output_tokens": 5310, "input_tokens": null, "cached_input_tokens": null, "output_tokens": null, "tokens_scope": "last_step"},
"events": [ … {"kind": "message", "actor": "agent", "model": "glm-5", "tokens_in": null, "tokens_out": null, …} … ]
```

In der TUI stehen sie im Kopf der Session, unter Repo und Zeit (Bild oben unter [5. In der TUI](#5-in-der-tui): ++enter++ auf einen Treffer einer Crush-Session).

Token-Auswertungen sagen dazu, was fehlt: `stats --tokens` und `stats --json` (`tokens.without_event_tokens`) nennen je Harness die Sessions mit Agenten-Events, aber ohne Tokens je Event, hier die Crush-Sessions:

```text
not in these sums, sessions with agent events but no tokens per event:
  crush: 4 sessions (Crush keeps no tokens per event; show names its cost and the last step's tokens)
```

Dasselbe tun `usage` und `tokens` des [Analyse-Tools](../reference/15-analyse.md#ohne-tokens) und dort die Kennzahl `tokens` der TUI im Kopf der Tabelle.

## Was anders ist als bei Claude Code

- **Tokens:** Crush speichert keine Tokens je Nachricht, nur die Kosten der Session und die Tokens des letzten Schritts; siehe [Kosten und Tokens](#kosten-und-tokens).
- **Kein Projekt-Gedächtnis:** Crush führt keins außerhalb der Sessions.
- **Denkblöcke** (`reasoning`) werden wie bei Claude Code nicht als Events gezeigt; sie stehen in `raw`.
- **Titel und Kosten nach der letzten Nachricht:** Was Crush danach noch in die Session schreibt (den erzeugten Titel, die Kosten des letzten Schritts), übernimmt der nächste Lauf auch ohne neue Nachricht.
