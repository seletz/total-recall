---
title: Vibe anbinden
icon: lucide/wind
---
# Vibe anbinden

Die [Mistral Vibe CLI](https://github.com/mistralai/mistral-vibe) (`vibe`) ist eine weitere Harness neben Claude Code, Crush und OpenCode. `total-recall` archiviert ihre Sessions genauso, mit Harness `vibe`. Standardmäßig ist das aus. Geprüft mit Vibe 3.2.8.

## Wo Vibe seine Sessions ablegt

Jede Session ist ein Verzeichnis unter `~/.vibe/logs/session/unified` (mit `$VIBE_HOME` unter dessen `logs/session/unified`), auch die eines Subagenten. `total-recall` liest dort nur und schreibt nie in das Verzeichnis von Vibe, auch nicht in seine Konfiguration. Was gelesen wird, steht im [Design](../explanation/design.md#vibe).

## 1. Einschalten

```sh
total-recall config set harness.vibe.enabled true
```

Hast du mehrere Konten mit eigenem `VIBE_HOME`, nenne alle in `homes` (Referenz: [`[harness.vibe]`](../reference/20-konfiguration.md#harness-vibe)). Dann einmal alles einlesen:

```sh
total-recall ingest --all
```

```text
scanned 4 files: 4 changed, 0 unchanged, 0 locked; 28 new events, 5 meta records, 4 sessions touched (327ms)
```

Eine „Datei“ ist hier das Verzeichnis einer Session. Danach stehen die Sessions neben denen der anderen Harnesses. Alle Ausgaben und Bilder ab hier zeigen das synthetische Demo-Archiv, in dem die erfundene Entwicklerin mara einen Abend mit Vibe arbeitet:

```sh
total-recall sessions --harness vibe
```

```text
START             DUR  ID        NAME                                REPO              BRANCH  HUMAN  AGENT  TENANT
2026-08-07 18:10  27s  5e1f0a03  Reifendruck im Fahrtenbuch          mara/fahrtenbuch          1      2      privat
2026-08-07 17:31  39s  5e1f0a02  Missweisung am Standort einrechnen  mara/kompass              1      2      acme
2026-08-07 17:05  6m   5e1f0a01  Missweisung am Standort einrechnen  mara/kompass              3      7      acme
```

Den Titel vergibt Vibe. Die Spalte `BRANCH` bleibt leer, denn Vibe speichert keinen.

## 2. Hooks eintragen

Damit neue Sessions laufend ins Archiv kommen, ruft Vibe `total-recall` über Hooks auf. Die Einträge gibt `hooks print` aus:

```sh
total-recall hooks print --harness vibe
```

```toml
# total-recall: archive the sessions (total-recall hooks print --harness vibe)
[[hooks]]
name = "total-recall-start"
type = "session_start"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-turn"
type = "notification"
match = "turn_completed"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-end"
type = "session_end"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-backup"
type = "session_end"
command = "total-recall backup --if-older 24h --detach"
```

Sie gehören ans Ende von `~/.vibe/hooks.toml` (bzw. `$VIBE_HOME/hooks.toml`). Gibt es die Datei noch nicht, lege sie damit an; vorhandene Hooks bleiben stehen:

```sh
total-recall hooks print --harness vibe >> ~/.vibe/hooks.toml
```

Führe das nur einmal aus: Jeder Name darf nur einmal vorkommen, einen zweiten Hook gleichen Namens übergeht Vibe mit einer Warnung. Findet Vibe `total-recall` nicht im `PATH`, setze einen absoluten Pfad: `total-recall hooks print --harness vibe --binary "$(command -v total-recall)"`. Bei mehreren Konten braucht jedes `VIBE_HOME` seine eigene `hooks.toml`.

Was die Hooks tun:

| Ereignis | Wirkung |
|---|---|
| `session_start` | liest alle Quellen nach (`--all`), auch was nach einem Absturz fehlte |
| `notification` mit `turn_completed` | liest die Session und ihre Subagenten, sobald ein Turn fertig ist |
| `session_end` | liest ein letztes Mal und legt höchstens einmal am Tag ein Backup an |

Die Hooks bremsen Vibe nicht: `--detach` kehrt sofort zurück, und Fehler landen im Log. Lass `--detach` stehen: Vibe bricht Hooks beim Beenden nach 2 s ab, ohne `--detach` kann der letzte Turn dann bis zum nächsten Nachlesen fehlen ([Einlesen über Hooks](../explanation/hooks.md#vibe)).

## 3. Prüfen

[`doctor --setup`](../reference/10-befehle.md#doctor-setup) sagt in den Zeilen `hooks vibe` und `data vibe`, ob die Hooks eingetragen sind und was Vibe gespeichert hat:

```sh
total-recall doctor --setup | grep vibe
```

```text
hooks vibe   fail   ~/.vibe/hooks.toml lacks notification, session_end; add the hook block (c copies it)
data vibe    ok     ~/.vibe: 2 sessions, 1 subagent
```

Mit allen Hooks:

```text
hooks vibe   ok     ~/.vibe/hooks.toml: session_start, notification, session_end
data vibe    ok     ~/.vibe: 2 sessions, 1 subagent
```

Geprüft wird die globale `hooks.toml`, nicht die eines Projekts (`.vibe/hooks.toml`) und nicht zentral verwaltete Hooks. Jedes weitere Konto aus `homes` hat eine eigene Zeile (`hooks vibe 2`), mit `!` statt `×`, wenn die Hooks dort fehlen.

Ob `total-recall` das Format deiner Vibe-Version kennt, prüft `doctor`:

```sh
total-recall doctor --harness vibe --days 0
```

```text
harness vibe: 4 sources, 23 lines
versions (newest first): not stored in the sessions
no unknown record types, content blocks or missing fields
```

Eine „line“ ist hier ein Eintrag im Verlauf einer Session. Meldet `doctor` nach einem Update von Vibe etwas Unbekanntes, endet es mit Exit-Code 2 ([was die Befunde bedeuten](../reference/10-befehle.md#doctor-vibe)).

**In der TUI** steht die Prüfung der Hooks auf der Seite **setup** der Ansicht **4 config** (`total-recall tui`, dann ++4++ und ++shift+tab++ oder ein Klick auf `setup`). ++down++ oder ein Klick markiert die Zeile `hooks vibe`; darunter erscheinen die Einträge für `hooks.toml`, und ++c++ kopiert sie in die Zwischenablage. Eintragen musst du sie selbst.

![Config, Seite setup mit Vibe: die Zeile hooks vibe meldet, dass in ~/.vibe/hooks.toml die Hooks nach jedem Turn und am Ende fehlen, darunter der Block zum Kopieren (c); data vibe zählt die Sessions und Subagenten](../assets/screenshots/config-setup-vibe.png)

*Seite setup mit eingeschaltetem Vibe: `hooks vibe` ist markiert und meldet, dass `notification` und `session_end` fehlen; darunter der Block, den ++c++ kopiert. `data vibe` zählt die Sessions und Subagenten*

Den Format-Check startet dort die Seite **actions** (Zeile `doctor`, ++enter++), für alle eingeschalteten Harnesses. Einschalten lässt sich Vibe auf der Seite **settings**: Zeile `harness.vibe.enabled`, ++enter++, `true` ([Einstellungen in der TUI ändern](65-einstellungen-tui.md)).

## 4. Suchen und lesen

`search` durchsucht alle Harnesses; `--harness vibe` beschränkt auf Vibe:

```sh
total-recall search Weltmodell --harness vibe
```

```text
2026-08-07 17:31  Missweisung am Standort einrechnen  mara/kompass  vibe:5e1f0a02-0002-4000-8000-000000000002  [human]
    Nimm statt der Tabelle für die Missweisung das magnetische [Weltmodell]
2026-08-07 17:31  Missweisung am Standort einrechnen  mara/kompass  vibe:5e1f0a02-0002-4000-8000-000000000002  [agent]
    Die Missweisung kommt jetzt aus dem [Weltmodell] und berücksichtigt auch das Jahr. Der Unterschied zur Tabelle…
```

`show` zeigt eine Session. Die ID hat das Präfix `vibe:`, die ersten Zeichen genügen:

```sh
total-recall show vibe:5e1f0a01
```

```text
Missweisung am Standort einrechnen
vibe:5e1f0a01-0001-4000-8000-000000000001
time    2026-08-07 17:05 – 2026-08-07 17:11  (6m)
repo    https://git.invalid/mara/kompass
branch
cwd     /home/mara/src/kompass
tenant  acme (rule)
tokens  42600 input (35400 cached), 1380 output  (sum of the session, Vibe)

── 2026-08-07 17:05:01  human (typed)
Der angezeigte Kurs weicht um drei Grad ab. Rechne die Missweisung am Standort ein.

── 2026-08-07 17:05:09  agent
Ich sehe nach, wo der Kurs berechnet wird.

── 2026-08-07 17:06:01  agent
Der Kurs rechnet jetzt die Missweisung ein, die Tabelle hat einen Wert je Breitengrad. Alles läuft durch.

── 2026-08-07 17:09:02  human (typed)
Lass einen Subagenten das an ein paar Standorten nachrechnen

── 2026-08-07 17:10:49  peer
An allen zehn Standorten liegt der Kurs jetzt höchstens 0,2 Grad neben dem Sollwert, vorher waren es bis zu 3,4 Grad.

── 2026-08-07 17:10:56  agent
Der Subagent bestätigt es: höchstens 0,2 Grad Abweichung an zehn Standorten.

── 2026-08-07 17:11:47  human (bash)
!git diff --stat
```

`peer` ist hier die Antwort des Subagenten, `human (bash)` ein Befehl, den mara in Vibe mit `!` ausgeführt hat. Tool-Aufrufe und ihre Ergebnisse kommen mit `--all` dazu.

**In der TUI.** In der Ansicht **1 search** (++1++) den Suchbegriff tippen; die Treffer aus Vibe stehen in derselben Liste, rechts die Vorschau mit der ID `vibe:…`. ++up++/++down++ oder ein Klick wählen einen Treffer. Nur die Treffer aus Vibe zeigt der [Harness-Filter](../reference/30-tui.md#harness-filter) wie `--harness vibe`: in der Trefferliste `C` drücken oder auf `harness:` klicken, bis `harness: vibe` dasteht.

![Suche über alle Harnesses: Treffer in Sessions von Vibe, die Vorschau mit der ID vibe:](../assets/screenshots/search-vibe.png)

*Suche nach `Missweisung`: Treffer in einer Session, ihrem Subagenten (`kursproben`) und ihrem Fork*

++enter++ (oder ein Doppelklick) öffnet die Session, `T` blendet die Tool-Aufrufe ein und aus, ++esc++ geht zurück zur Suche.

![Eine Session von Vibe: im Kopf die Tokens als Summe der Session; Prompt, Antworten und Tool-Aufrufe wie bei Claude Code](../assets/screenshots/session-vibe.png)

*Eine Session von Vibe mit eingeblendeten Tool-Aufrufen; im Kopf die Tokens der ganzen Session*

## 5. Subagenten und Forks { #forks }

Ein **Subagent** ist eine eigene Session, die an ihrer Eltern-Session hängt und den Namen trägt, den Vibe ihm gab. Sein Auftrag zählt nicht als deine Eingabe.

Ein **Fork** (`/branch`, oder ein Rewind in eine neue Session) ist ebenfalls eine eigene Session. `show` nennt ihre Herkunft in der Zeile `forked from` (JSON: `forked_from`):

```sh
total-recall show vibe:5e1f0a02
```

```text
Missweisung am Standort einrechnen
vibe:5e1f0a02-0002-4000-8000-000000000002
time         2026-08-07 17:31 – 2026-08-07 17:31  (39s)
repo         https://git.invalid/mara/kompass
branch
cwd          /home/mara/src/kompass
forked from  vibe:5e1f0a01-0001-4000-8000-000000000001
tenant       acme (rule)
tokens       15900 input (13100 cached), 520 output  (sum of the session, Vibe)

── 2026-08-07 17:31:04  human (typed)
Nimm statt der Tabelle für die Missweisung das magnetische Weltmodell

── 2026-08-07 17:31:43  agent
Die Missweisung kommt jetzt aus dem Weltmodell und berücksichtigt auch das Jahr. Der Unterschied zur Tabelle ist kleiner als 0,1 Grad.
```

Die Nachrichten, die Vibe beim Abzweigen mitkopiert, stehen nur in der Ursprungs-Session und zählen nur einmal.

**In der TUI** steht `forked from` im Kopf der Session:

![Ein Fork in Vibe: der Kopf nennt mit forked from die Session, aus der er entstand; kopierte Nachrichten stehen nur dort](../assets/screenshots/session-vibe-fork.png)

*Der Fork, gefunden über `Weltmodell`: Er beginnt mit der ersten eigenen Nachricht, `forked from` nennt die Ursprungs-Session. `y` kopiert die ID der geöffneten Session*

## 6. Auswerten

Vibe zählt in allen Auswertungen mit: `stats`, Arbeitszeit, Projekte. Nach Harness und getrennt nach Haupt-Sessions und Subagenten:

```sh
total-recall stats --period day --by agent --since 2026-08-07 --until 2026-08-07
```

```text
PERIOD      KEY            SESSIONS  HUMAN  AGENT
2026-08-07  vibe main      3         5      11
2026-08-07  vibe subagent  1         0      2
total       vibe main      3         5      11
total       vibe subagent  1         0      2
total       *              4         5      13
```

**In der TUI** wählt in der Ansicht **2 stats** (++2++) ++a++ (oder ein Klick auf `agent`) dieselbe Aufteilung; ++left++ und ++right++ blättern im Zeitraum.

![Statistik je Agent in den vier Wochen bis 9. August: vibe main und vibe subagent neben den anderen Harnesses](../assets/screenshots/stats-agent-vibe.png)

*Statistik je Agent: `vibe main` und `vibe subagent` neben Claude Code und Cowork; die Zeilen der Tabelle ergeben zusammen die Kacheln. Bei vielen Reihen wiederholen sich die Farben, genau sind die Zahlen der Tabelle*

### Tokens { #tokens }

Vibe speichert Tokens nur als Summe je Session, nicht je Nachricht, und keine Kosten. `total-recall` zeigt diese Summe im Kopf der Session (`show` und TUI, siehe oben; JSON: `session_usage`), ordnet sie aber keiner Nachricht zu. In Token-Auswertungen fehlen Vibe-Sessions deshalb, und `stats --tokens` sagt es dazu:

```text
not in these sums, sessions with agent events but no tokens per event:
  claude: 72 sessions
  vibe: 4 sessions (Vibe keeps no tokens per event; show names the sums of the session)
```

Dasselbe tun `usage` und `tokens` des [Analyse-Tools](../reference/15-analyse.md#ohne-tokens).

## Worktrees von Vibe { #worktrees }

Mit `--worktree` arbeitet Vibe in `~/.vibe/worktrees/<repo>-<hash>/<name>` und löscht den Worktree am Ende, wenn er keine Änderungen enthält. Git weiß dann nichts mehr über den Pfad. `total-recall` ordnet solche Sessions trotzdem dem Hauptrepository zu: `<hash>` sind die ersten zwölf Zeichen der SHA-256-Summe über den Pfad von `<repo>/.git`. Verglichen wird mit den Repositories, die das Archiv kennt (aus Sessions jeder Harness), und mit dem, das Vibe in der Session selbst nennt. Ohne passende Summe wird nicht geraten.

Neue Sessions werden beim Einlesen zugeordnet. Sessions, die schon ohne Zuordnung im Archiv stehen, zieht man einmal nach:

```sh
total-recall backup
total-recall ingest --regit
```

War das Hauptrepository beim Einlesen noch nicht bekannt, hilft derselbe Befehl später. Zu sehen ist das Ergebnis in `total-recall sessions --project <name>` und in der TUI überall unter dem Projekt des Hauptrepositories; eine eigene Ansicht gibt es dafür nicht. Mit `[git] resolve = false` entfällt die Zuordnung.

## Was anders ist als bei Claude Code

- **Tokens** gibt es nur [je Session](#tokens).
- **Modell:** Vibe nennt es je Session, bei Subagenten gar nicht.
- **Kein Branch, kein Konto, keine Version** von Vibe: Das steht nicht in den Sessions.
- **`/rewind` löscht Nachrichten in Vibe.** Was das Archiv schon hatte, behält es. Deshalb lohnt sich der Hook nach jedem Turn.
- **Kein Projekt-Gedächtnis:** `total-recall` archiviert von Vibe nur Sessions.
- **Denkblöcke** (`reasoning`) erscheinen nicht als Nachricht, sind aber in den Meta-Records archiviert.
- **Ausgelassen** werden Sessions im alten Format von Vibe und Nachrichten, die aus einem anderen Werkzeug importiert wurden; `doctor --harness vibe` zählt solche Sessions unter `skipped`.

Was aus Vibe ins Archiv kommt und was nicht: [Datenschutz](../explanation/datenschutz.md#vibe).
