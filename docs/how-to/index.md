---
title: How-To-Guides
icon: lucide/wrench
weight: 2
---
# How-To-Guides

Rezepte für konkrete Aufgaben: kurz, zielgerichtet, ohne Hintergrund. Das *Warum* steht in den [Erklärungen](../explanation/index.md), das *Was* in der [Referenz](../reference/index.md). Wer ganz neu ist, fängt mit dem Tutorial [Erste Schritte](../tutorials/erste-schritte.md) an.

Die Rezepte sind in der Reihenfolge nummeriert, in der man sie braucht:

- [Installieren](10-installieren.md): Homebrew oder Quellcode; Aktualisieren mit Backup und `migrate`.
- [Hooks einrichten](20-hooks-einrichten.md): der Block für Claude Code, erstes Einlesen, Prüfen, nach einem Claude-Code-Update.
- [Mehrere Konten mit eigenen Ordnern](21-mehrere-konten.md): Konten mit eigenem `CLAUDE_CONFIG_DIR` und eigenem projects-Ordner statt eines geteilten: Ordner eintragen, umstellen ohne Verlust, Hooks je Konto, Gedächtnis je Konto, in CLI und TUI.
- [Crush anbinden](25-crush-anbinden.md): die Sessions von Crush mitarchivieren: einschalten, einlesen, Hooks in `crush.json`, prüfen.
- [OpenCode anbinden](26-opencode-anbinden.md): die Sessions von OpenCode mitarchivieren: einschalten, einlesen, Plugin statt Hooks, prüfen, in der TUI.
- [Cowork-Sessions einlesen](27-cowork-einlesen.md): die lokal abgelegten Sessions von Cowork (Claude Desktop) mitarchivieren: einschalten, einlesen, Projekt aus dem verbundenen Ordner, prüfen, in der TUI.
- [claude.ai-Export importieren](28-claude-ai-export.md): Chats aus claude.ai und Cloud-Sessions von Cowork über den Datenexport ins Archiv holen: anfordern, importieren, Projekte zuordnen, prüfen, in der TUI.
- [Vibe anbinden](29-vibe-anbinden.md): die Sessions der Mistral Vibe CLI mitarchivieren: einschalten, Hooks in `hooks.toml`, prüfen, suchen, lesen und auswerten, in CLI und TUI.
- [Archiv auswerten](30-auswerten.md): Kennzahlen mit `stats`, Volltextsuche mit `search`, eigene Abfragen mit `sql`.
- [Arbeitszeit nachvollziehen](40-arbeitszeit.md): erste und letzte Aktivität je Tag mit Soll und Saldo, in CLI und TUI.
- [Stundenzettel füllen](45-stundenzettel.md): Arbeitszeit je Tag und Kategorie aus den Lücken zwischen den eigenen Nachrichten, Buchungstexte aus den Session-Titeln.
- [Grafiken für einen Monatsbericht](47-monatsbericht.md): Kalender, Anteil je Projekt, Uhrzeiten und Arbeitszeit je Woche als SVG oder PNG mit `chart`.
- [Agenten anbinden](50-agenten-anbinden.md): den eingebetteten Skill für Claude Code, Crush, OpenCode und Vibe ablegen.
- [Archiv per MCP anbinden](55-mcp-anbinden.md): den lokalen MCP-Server eintragen, damit der Agent das Archiv über Tools statt über Shell-Befehle abfragt.
- [Einen lokalen Leser anbinden](56-lokaler-leser.md): ein Werkzeug auf demselben Rechner liest je Mandant Sessions und Arbeitszeit über die Web-API: Mandanten einrichten und prüfen, `serve` starten, `health`, `tenants`, Sessions mit Cursor abholen (`changes`), Arbeitszeit nach Revision nachladen (`worktime`), Fehler behandeln, die Prüfliste in der TUI.
- [Projekt übergeben](57-projekt-uebergeben.md): mit `handoff` eine Übersicht aus Gedächtnis und Sessions für den nächsten Agenten erzeugen, auch in einer anderen Harness.
- [Übergabe an Claude Code](58-uebergabe-claude-code.md): die Übersicht sichern und in Claude Code einbinden, mit Befehl und TUI.
- [Übergabe an Crush](58-uebergabe-crush.md): die Übersicht sichern und in Crush einbinden, mit Befehl und TUI.
- [Übergabe an OpenCode](58-uebergabe-opencode.md): die Übersicht sichern und in OpenCode einbinden, mit Befehl und TUI.
- [Übergabe an Mistral Vibe](58-uebergabe-vibe.md): die Übersicht sichern und in Mistral Vibe einbinden, mit Befehl und TUI.
- [Archiv warten](60-wartung.md): die Datenbankdatei mit größeren Seiten kompakter neu aufbauen, wann und wie.
- [Einstellungen in der TUI ändern](65-einstellungen-tui.md): Werte der Konfiguration, Wartungsaktionen und die Prüfung der Installation in der Ansicht Config.
- [Rechner im Pool benennen](68-host-benennen.md): der Host-Name, unter dem das Analyse-Tool die Archive eines Rechners führt, in CLI und TUI.
- [Pool-Verzeichnis einrichten](69-pool-verzeichnis.md): die Backups mehrerer Rechner für das Analyse-Tool in einem gemeinsamen Ordner, mit `[backup] pool_dir`; prüfen mit `pool`, in CLI und TUI.
- [Agenten-Pool auswerten](70-pool-auswerten.md): vom ersten Rechner bis zur ersten Auswertung über alle Rechner: Host-Kennung, Pool-Verzeichnis, Analyse-Tool installieren, laden, in CLI und TUI auswerten.
- [Agenten-Pool live abgleichen](71-pool-live.md) (experimentell): eine Zentrale mit `receive`, die Hosts liefern mit `push` und aus ihren Hooks; prüfen mit `status`, `doctor` und der Config-Seite pool, auswerten mit `--host` in CLI und TUI.
- [Projekte definieren](67-projekte-definieren.md): Sessions mit `[[project]]` zu benannten Projekten mit Farbe zusammenfassen, in der Datei oder auf der Seite Projects der TUI; Worktrees, Überschneidungen.
