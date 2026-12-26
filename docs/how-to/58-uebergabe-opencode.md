---
title: Übergabe an OpenCode
icon: lucide/arrow-right-left
---
# Projekt an OpenCode übergeben

Ein Projekt geht in OpenCode weiter. Die Übersicht kommt aus dem Archiv, ohne Modell: Projekt-Gedächtnis, letzte Sessions, Offenes, Dateien und Befehle. Allgemein: [Projekt übergeben](57-projekt-uebergeben.md), alle Optionen: [`handoff`](../reference/10-befehle.md#handoff).

Lies die Übersicht, bevor du sie weitergibst: Sie zitiert Sessions und Notizen und geht damit an den Modellanbieter von OpenCode.

## Mit dem Befehl

Sichern und die Zeilen für OpenCode ausgeben (im Projektverzeichnis geht es ohne Namen). Im Demo-Archiv:

```console
$ total-recall --db ~/demo/archive.db handoff wetterwarte --save --harness opencode
/home/mara/demo/handoff/wetterwarte/AGENTS.md

OpenCode: add to opencode.json in the project (not the global one, the file would reach every project):

    "instructions": ["/home/mara/demo/handoff/wetterwarte/AGENTS.md"]
```

Ergänze die ausgegebene Zeile in `opencode.json` **im Projekt** (gibt es schon `instructions`, hänge den Pfad an die Liste an). In der globalen Datei stünde die Übersicht in jedem Projekt, auch in dem eines anderen Kunden.

```json
{
  "$schema": "https://opencode.ai/config.json",
  "instructions": ["/home/mara/demo/handoff/wetterwarte/AGENTS.md"]
}
```

total-recall schreibt die Zeile nicht selbst. Geprüft ist, dass die Datei damit in der ersten Anfrage steht (OpenCode 2.5.1).

Ohne Einrichtung geht es auch: in der ersten Nachricht „Lies `<pfad>` und sag mir, was offen ist.“

## In der TUI

`total-recall tui`, dann die Übersicht des Projekts öffnen: ++5++, Projekt markieren, `h`; oder in einer Session des Projekts `h`. Mit der Maus: Klick auf `5 memory`, Klick auf die Zeile, Klick auf `h handoff` in der Fußzeile. Alle Tasten: [Übergabe in der TUI](../reference/30-tui.md#handoff).

![Die Übersicht von wetterwarte, geöffnet aus dem Reiter memory](../assets/screenshots/handoff.png)

*Die Übersicht von wetterwarte, geöffnet aus dem Reiter memory*

Wähle mit `C` (oder Klick auf `harness:`) die Ziel-Harness, hier `opencode` (zweimal `C`), dann sichere mit `s` (Klick auf `s save`). Die Datei ist dieselbe wie mit `--save`; darunter stehen die Zeilen für OpenCode.

![Ziel OpenCode, gesichert: die Zeilen zum Einbinden](../assets/screenshots/handoff-opencode.png)

*Ziel OpenCode, gesichert: die Zeilen zum Einbinden*

`w` (Klick auf `w copy lines`) kopiert die Zeile mit dem vollen Pfad, `c` die ganze Übersicht.

## Nachlesen lassen

Am Ende der Übersicht stehen die Befehle für Einzelheiten (`show`, `search`). Damit der Agent selbst nachfragen kann, trage den [MCP-Server](55-mcp-anbinden.md#andere-harnesses) ein und lege den [Skill](50-agenten-anbinden.md) ab. Der Weg ohne Datei ist das Tool [`handoff`](55-mcp-anbinden.md#handoff).

## Aufräumen

Die Datei ist eine Momentaufnahme. Für einen neuen Stand rufst du `--save` wieder auf (oder `s`); wenn die Übergabe erledigt ist, entfernst du die Zeile. Was dauerhaft gilt, lässt du dir als [`AGENTS.md` vorschlagen](57-projekt-uebergeben.md#agents-md).
