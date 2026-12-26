---
title: Erklärungen
icon: lucide/lightbulb
weight: 4
---
# Erklärungen

Hintergrund, Entwurfsentscheidungen, Begründungen: warum `total-recall` so gebaut ist, wie es ist. Hier wird nichts angeleitet und nichts nachgeschlagen; das *Wie* steht in den [How-To-Guides](../how-to/index.md), das *Was* in der [Referenz](../reference/index.md).

In diesem Abschnitt:

- [Analyse-Schema](analyse-schema.md): wie das Analyse-Tool die Archive eines Agenten-Pools als Star-Schema aufbereitet: Korn, Schlüssel, Zeitzonen, inkrementelles Laden, Summe gleich Teile, kein Text.
- [Datenschutz](datenschutz.md): was gespeichert und maskiert wird, wo die Dateien liegen, warum die Datenbank nicht in iCloud liegt.
- [Design (Spezifikation)](design.md): die verbindliche Spezifikation: Ziele, Architektur, Datenmodell, Actor-Klassifikation, Redaction, Hooks, Schema-Versionierung, CLI.
- [Einlesen über Hooks](hooks.md): was ein Hook-Lauf liest, warum `--detach`, wie das Nachlesen Lücken auffängt.
- [Mandanten und lokale Leser](mandanten-leser.md): warum der Mandant gespeichert wird, Prüfliste statt Standard, Revisionen und Austrittsvermerke, der Cursor der Änderungsabfrage, die Arbeitszeit je Mandant und ihre Revision je Tag.
- [Spike: TUI (Historie)](spike-tui.md): Entwurf, Messwerte und die Entscheidung, die TUI zu übernehmen; Protokoll mit Stand vom November 2026.
- [Spike: Übergabe an eine andere Harness](uebergabe.md): Recherche und Vorschlag, wie ein neuer Agent Gedächtnis und Historie eines Projekts bekommt; umgesetzt sind der Befehl `handoff`, das MCP-Tool und die Ansicht in der TUI.
- [Spike: Session-Format der Vibe CLI](vibe-format.md): wie die Mistral Vibe CLI ihre Sessions speichert, die Abbildung auf das Archiv, die Lücken und welche Hooks passen; Grundlage des Adapters.
