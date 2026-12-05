---
title: Cowork-Sessions einlesen
icon: lucide/monitor
---
# Cowork-Sessions einlesen

Cowork ist der Agentenmodus von Claude Desktop. `total-recall` archiviert seine Sessions als eigene Harness `cowork`: durchsuchbar, in `sessions`, `show`, `stats` und der TUI, jede mit dem Titel aus Claude Desktop und dem Ordner, den du mit ihr verbunden hast, als Projekt. Standardmäßig ist das aus.

## Was es lokal gibt

Claude Desktop hat die Sessions von Cowork eine Zeit lang lokal abgelegt: je Session eine Datei `local_<id>.json` mit Titel und verbundenem Ordner und daneben ein Verzeichnis mit einer eigenen Konfiguration von Claude Code, deren Transkripte das Format von Claude Code haben. Unter macOS liegt das in `~/Library/Application Support/Claude/local-agent-mode-sessions`, unter Windows in `%APPDATA%\Claude\local-agent-mode-sessions`.

Seit Cowork in der Cloud läuft (nach Berichten etwa ab Mitte September 2026), entsteht lokal kein Transkript mehr. Für diese Sessions bleibt nur der [Export von claude.ai](28-claude-ai-export.md). Den Unterschied zeigt die Prüfung unten: Sie zählt die Sessions und wie viele davon ein lokales Transkript haben.

## 1. Einschalten

```sh
total-recall config set harness.cowork.enabled true
```

```text
harness.cowork.enabled = true (file)
```

Liegt das Verzeichnis woanders, setze es mit `total-recall config set harness.cowork.dir PFAD` (Referenz: [`[harness.cowork]`](../reference/20-konfiguration.md#harness-cowork)). Prüfen:

```sh
total-recall config show | grep harness.cowork
```

```text
harness.cowork.enabled                     true                                                                                                 file
harness.cowork.dir                         /home/mara/Library/Application Support/Claude/local-agent-mode-sessions                              default
```

In der TUI geht dasselbe in der Ansicht **4 config**, Seite **settings**.

## 2. Einlesen

Cowork ruft keine Hooks auf. Die Sessions liest `ingest --all`; ebenso jeder `SessionStart`-Hook von Claude Code, der ohnehin alles liest. Neue lokale Sessions entstehen nicht mehr, ein Lauf reicht also meist.

```sh
total-recall ingest --all
```

Ausgabe in einem synthetischen Home mit drei Transkripten (zwei Sessions und ein Subagent):

```text
scanned 3 files: 3 changed, 0 unchanged, 0 locked; 12 new events, 0 meta records, 3 sessions touched (141ms)
```

Ein zweiter Lauf liest nichts mehr:

```text
scanned 3 files: 0 changed, 3 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched (1ms)
```

Danach erscheinen die Sessions wie die der anderen Harnesses, hier gegen das Demo-Archiv:

```sh
total-recall sessions --harness cowork
```

```text
START             DUR  ID        NAME                                  REPO              BRANCH  HUMAN  AGENT
2026-08-06 10:30  11m  c4a9e1f6  Lesenotizen nach Themen sortieren     notizen           main    2      2
2026-08-05 20:05  40s  2d8e5b47  Packliste für den Herbsturlaub        notizen           main    1      2
2026-08-04 09:10  14m  7f3c9a21  Tankbelege des Monats zusammenfassen  mara/fahrtenbuch  main    2      3
```

- **Titel:** der, den Claude Desktop zeigt, auch nach einer Umbenennung dort.
- **Projekt:** der Ordner, den du mit der Session verbunden hast, nicht der Pfad in der virtuellen Maschine von Cowork (`/sessions/<name>`). Repo und Branch löst `total-recall` daraus auf wie bei jeder Session; `[[project]]`-Muster für die VM-Pfade brauchst du nicht. Eine Session ohne verbundenen Ordner hat kein Projekt.
- **Subagenten** sind eigene Sessions mit Verweis auf die Eltern-Session (`sessions --subagents`); ihre erste Eingabe kommt vom Agenten der Eltern-Session und zählt nicht als deine (Actor `peer`).
- **Nicht übernommen** werden System-Prompt, Kontoname und E-Mail-Adresse, die Claude Desktop in `local_<id>.json` ablegt, und alles, was Cowork im Ordner `outputs` geschrieben hat.

`show` nimmt die kurze ID:

```sh
total-recall show 7f3c9a21
```

```text
Tankbelege des Monats zusammenfassen
cowork:7f3c9a21-4b6e-4d8a-9e2f-1a5c8b3d7e01
time    2026-08-04 09:10 – 2026-08-04 09:24  (14m)
repo    https://git.invalid/mara/fahrtenbuch
branch  main
cwd     /home/mara/src/fahrtenbuch

── 2026-08-04 09:10:00  human (typed)
Fasse die Tankbelege vom Juli aus belege.csv zusammen

── 2026-08-04 09:10:40  agent
Acht Tankbelege im Juli, zusammen 412 Liter und 731,40 Euro; der teuerste am 23. Juli.
…
```

**Gedächtnis.** Führt eine Session ein Gedächtnis (`memory/*.md` wie bei Claude Code), archiviert `total-recall` es mit, je Session als eigenes Projekt mit dem verbundenen Ordner; `memory` und der Reiter memory der TUI zeigen es mit Harness `cowork`. Das Gedächtnis von Claude Code bleibt davon unberührt.

## 3. Prüfen

```sh
total-recall doctor --setup
```

Mit eingeschaltetem Cowork gibt es die Zeile `data cowork`:

```text
CHECK        STATE  TEXT
data cowork  ok     ~/Library/Application Support/Claude/local-agent-mode-sessions: 3 sessions, 2 with a local transcript
```

Die übrigen Zeilen stehen in [`doctor --setup`](../reference/10-befehle.md#doctor). Hat keine Session ein lokales Transkript, meldet die Zeile das als Hinweis: Dann liefen alle in der Cloud. Ob die Transkripte Neues enthalten, das `total-recall` nicht kennt, prüft `total-recall doctor --harness cowork`.

## 4. In der TUI

Die Sessions von Cowork stehen überall, wo Sessions stehen. In der **Suche** (`total-recall tui`, Ansicht **1 search**) findest du sie wie andere; die Vorschau rechts zeigt die ID mit Präfix `cowork:` und das Projekt aus dem verbundenen Ordner. ++tab++ wechselt in die Trefferliste, ++down++ markiert einen Treffer:

![Suche: Treffer in Sessions von Cowork mit dem Titel aus Claude Desktop und dem verbundenen Ordner als Projekt, die ID mit Präfix cowork:](../assets/screenshots/search-cowork.png)

*Suche nach `Tankbelege`: Treffer in einer Session von Cowork und ihrem Subagenten, rechts die Vorschau mit ID und Projekt*

++enter++ (oder ein Doppelklick) öffnet die Session, `T` zeigt die Tool-Aufrufe mit:

![Eine Session von Cowork: Prompt, Antworten und Tool-Aufrufe wie bei Claude Code, das Projekt aus dem verbundenen Ordner fahrtenbuch](../assets/screenshots/session-cowork.png)

*Eine Session von Cowork: Prompt, Antworten und Tool-Aufrufe wie bei Claude Code*

Im Reiter **5 memory** steht das Gedächtnis von Cowork mit Harness `cowork` neben dem von Claude Code. Die Prüfung von oben ist in der Ansicht **4 config** die Seite **setup** (++shift+tab++ vom Status aus); ++down++ markiert die Zeile `data cowork`:

![Config, Seite setup mit Cowork: die Zeile data cowork nennt das Sitzungsverzeichnis von Claude Desktop und wie viele Sessions dort ein lokales Transkript haben](../assets/screenshots/config-setup-cowork.png)

*Seite setup mit eingeschaltetem Cowork: `data cowork` zählt die Sessions und die mit lokalem Transkript; eine Zeile für Hooks gibt es nicht*
