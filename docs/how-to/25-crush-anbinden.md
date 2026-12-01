---
title: Crush anbinden
icon: lucide/sparkles
---
# Crush anbinden

[Crush](https://github.com/charmbracelet/crush) ist eine zweite Harness neben Claude Code. `total-recall` archiviert ihre Sessions genauso: durchsuchbar, in `sessions`, `show`, `stats` und der TUI, mit Harness `crush`. Standardmäßig ist das aus.

## Wo Crush seine Sessions ablegt

Crush schreibt kein Transkript, sondern je Projekt eine SQLite-Datenbank `<projekt>/.crush/crush.db`. Welche Projekte es gibt, steht in `projects.json` im globalen Datenverzeichnis von Crush (`~/.local/share/crush`, mit `$XDG_DATA_HOME` bzw. `$CRUSH_GLOBAL_DATA` woanders). `total-recall` liest `projects.json` und von jedem Projekt die `crush.db`.

Gelesen wird nur: Jede Datenbank wird schreibgeschützt geöffnet (`mode=ro`), auch während Crush läuft. In die Daten von Crush schreibt `total-recall` nie. Eine Nachricht, die Crush gerade noch streamt, wartet bis zum nächsten Lauf; nur fertige Nachrichten kommen ins Archiv (siehe [Datenbanken als Quelle](../explanation/design.md#cursor-quellen)).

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
harness.crush.data_dir                     /home/mara/.local/share/crush  file
```

In der TUI geht dasselbe in der Ansicht **4 config**, Seite **settings** (siehe [5. In der TUI](#5-in-der-tui)).

## 2. Einmal alles einlesen

```sh
total-recall ingest --all
```

```text
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 5 new events, 1 meta records, 1 sessions touched (4ms)
```

Eine „Datei“ ist hier die `crush.db` eines Projekts. Ein zweiter Lauf liest nur, was neu ist:

```text
scanned 1 files: 0 changed, 1 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched (1ms)
```

Danach erscheinen die Sessions wie die von Claude Code:

```sh
total-recall sessions --harness crush
```

```text
START             DUR  ID        NAME                        REPO     BRANCH  HUMAN  AGENT
2026-11-30 10:00  1m   3f2a9c1e  Kartenkacheln lokal cachen  kompass          1      3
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
harness crush: 1 sources, 4 lines
versions (newest first): 20261130000000 (4)
no unknown record types, content blocks or missing fields
```

Bei Crush ist eine „line“ eine Nachricht und die „version“ der Stand des Datenbankschemas (die letzte Migration von Crush). Nach einem Update von Crush meldet `doctor` neue Tabellen, Spalten oder Nachrichtenteile, die `total-recall` noch nicht kennt, und endet mit Exit-Code 2 ([`doctor`](../reference/10-befehle.md#doctor)).

## 5. In der TUI

Sessions von Crush stehen in der TUI (`total-recall tui`) neben denen von Claude Code; es gibt nichts umzuschalten. Die Bilder stammen aus dem synthetischen Demo-Archiv, in dem die erfundene Entwicklerin im Projekt `wetterwarte` auch mit Crush arbeitet.

**Suchen.** In der Ansicht **1 search** (++1++) den Suchbegriff tippen; die Treffer aus Crush-Sessions erscheinen in derselben Liste, rechts die Vorschau mit der Session-ID `crush:…`. ++up++/++down++ oder ein Klick wählen einen Treffer.

![Suche über beide Harnesses: Treffer in Sessions von Crush neben denen von Claude Code](../assets/screenshots/search-crush.png)

*Suche nach `Regensensor`: zwei Crush-Sessions; die Vorschau zeigt die ID mit Präfix `crush:` und das Repo*

**Session lesen.** ++enter++ (oder ein Doppelklick) öffnet die Session; `T` blendet die Tool-Aufrufe ein und aus. Ein `!`-Befehl in Crush steht als Eingabe des Menschen mit Befehl und Ausgabe da. ++esc++ geht zurück zur Suche.

![Eine Session von Crush: Prompt, Antworten und Tool-Aufrufe wie bei Claude Code, die ID mit Präfix crush:](../assets/screenshots/session-crush.png)

*Die Crush-Session „Regensensor kalibrieren“ mit Tool-Aufrufen (`view`, `edit`) und dem `!go test` des Menschen*

**Zählen je Harness.** In der Ansicht **2 stats** (++2++) wählt ++a++ (oder ein Klick auf `agent`) die Dimension Agent: je Harness eine Reihe für Hauptsessions und eine für Subagenten. Dieselben Zahlen auf der Kommandozeile: `total-recall stats --period day --by agent`.

![Statistik je Agent: Hauptsessions und Subagenten je Harness, claude und crush getrennt](../assets/screenshots/stats-agent.png)

*Statistik je Agent: `crush main` und `crush subagent` neben `claude main` und `claude subagent`; die Zeilen der Tabelle ergeben zusammen die Kacheln*

Einschalten lässt sich Crush auch in der TUI: Ansicht **4 config**, Seite **settings**, Zeile `harness.crush.enabled`, ++enter++, `true` ([Einstellungen in der TUI ändern](65-einstellungen-tui.md)).

## Was anders ist als bei Claude Code

- **Tokens:** Crush speichert Tokens und Kosten nur je Session (Summen), nicht je Nachricht. Die Events einer Crush-Session haben deshalb keine Token-Zahlen; die Summen stehen im Meta-Record `session` der Session (`total-recall sql`, Tabelle `session_meta`).
- **Kein Projekt-Gedächtnis, keine Datei-Historie:** Crush führt beides nicht außerhalb der Sessions.
- **Denkblöcke** (`reasoning`) werden wie bei Claude Code nicht als Events gezeigt; sie stehen in `raw`.
- **Titeländerung ohne neue Nachricht:** Den Titel übernimmt `total-recall` mit der nächsten Nachricht der Session. `ingest --all --reread` liest alles neu.
