---
title: Agenten anbinden
icon: lucide/bot
---
# Agenten anbinden

Agenten sollen das Archiv selbst auswerten können. Etwa: „Woran habe ich letzte Woche gearbeitet?“ oder „Was haben wir damals zu X entschieden?“

Dafür bringt `total-recall` eine Anleitung mit, einen Skill im üblichen `SKILL.md`-Format.

```sh
total-recall llm --skill
```

## Was drinsteht

Der Skill ist auf Englisch, weil er für Agenten gedacht ist. Er ist für maschinelle Nutzung aufgebaut: zuerst das, was ein Agent kopieren kann, danach die Erklärung.

1. **Die vier Kernabfragen** als Copy-Paste-Blöcke: Welche Sessions sprechen über ein Thema und wann (`total-recall search THEMA --by-session --json`: eine Zeile je Session mit Repo, erstem und letztem Treffer und Trefferzahl), und als `total-recall sql --json` was der Mensch dazu gesagt hat (`actor = 'human'`), die Konversation eines Zeitfensters und die Zeitleiste eines Themas über Sessions und Repos hinweg.
2. **Der Ausgabevertrag:** immer `--json`, Fehler als `{"error":{"kind":…,"message":…}}` auf stdout mit Exit-Code 1, jeder Schlüssel immer vorhanden (`null` statt fehlend), `[]` bei leerem Ergebnis, Kürzung nur bei `--format table` im Terminal, `--format jsonl` für große Lesungen.
3. **Ein Projekt übernehmen:** Beginnt der Agent in einem Projekt, das er nicht kennt, holt er zuerst die [Übergabe](57-projekt-uebergeben.md) (`handoff`); dazu, wie er daraus eine `AGENTS.md` vorschlägt.
4. **Kostenhinweise:** `LIMIT` in Erkundungsabfragen, Tool-Ergebnisse sind auf 4 KiB gekürzt, `show` mit `--since/--until`, `--limit/--offset` oder `--from-event` begrenzen.
5. **Schema und Fallstricke:** das Zeitstempelformat in der Datenbank und das Idiom, um ein lokales Zeitfenster darauf abzubilden, die Werte von `actor`, Subagenten, welche Felder von `sessions --json` berechnet werden und keine Spalten sind, alle Tabellen und Views mit ihren Spalten, die JSON-Felder jedes Lesebefehls.
6. **Abgrenzung:** Das Archiv hält Konversation, keine Artefakte. Dateien und Design-Dokumente liest ein Agent im Repo.

Die Positionierung steht am Anfang: So erfährt ein Agent in Session A, was in Session B entschieden wurde, auch wenn B in einem anderen Repo lief. Der Einstieg ist `search --by-session`, danach `sql` mit FTS5 für alles, was gruppiert, gezählt oder verknüpft werden muss: `search` liefert Treffer, `sql` liefert Antworten.

Ein Test prüft die im Skill genannten Spalten gegen das echte Schema (`PRAGMA table_xinfo`) und die genannten JSON-Felder gegen die echte Ausgabe der Befehle auf einer synthetischen Datenbank. Der Skill beschreibt also kein Feld, das es nicht gibt.

## Per MCP statt per Shell

Zusätzlich zur CLI gibt es einen lokalen MCP-Server, `total-recall mcp`: Der Agent ruft dann Tools (`search`, `sessions`, `show`, `stats`, `memory`, `status`, `timeline`, `handoff`) auf, mit derselben Ausgabe wie die Befehle. Der Skill beschreibt ihn: wann Tools, wann die CLI, die Namen der Tools, die Begrenzung der Ausgabe. Einrichten: [Archiv per MCP anbinden](55-mcp-anbinden.md).

## Als Skill installieren

Der Text ist ins Binary eingebettet. Er passt also immer zur installierten Version. So legst du ihn für Claude Code als persönlichen Skill ab:

```sh
mkdir -p ~/.claude/skills/total-recall
total-recall llm --skill > ~/.claude/skills/total-recall/SKILL.md
```

Crush, OpenCode und Mistral Vibe lesen Skills aus `~/.agents/skills`, eine Datei genügt also für alle drei:

```sh
mkdir -p ~/.agents/skills/total-recall
total-recall llm --skill > ~/.agents/skills/total-recall/SKILL.md
```

Crush und OpenCode lesen auch `~/.claude/skills`; wer den Skill schon für Claude Code abgelegt hat, braucht den zweiten Ort nur für Vibe. Claude Code liest `~/.agents/skills` nicht. Die Orte stammen aus den Dokumentationen von [Crush](https://github.com/charmbracelet/crush/blob/main/docs/integrations/03-skills.md), [OpenCode](https://opencode.ai/docs/skills/) und [Vibe](https://docs.mistral.ai/vibe/code/cli/skills).

[`doctor --setup`](../reference/10-befehle.md#doctor-setup) prüft je Harness, ob sie die Datei an einem ihrer Orte findet (nur, ob sie da ist, nicht ihren Inhalt): in der Zeile `skill` Claude Code, in `skill crush`, `skill opencode` und `skill vibe` die anderen, wenn sie eingeschaltet sind.

| Harness | Orte, die zählen |
|---|---|
| Claude Code | `~/.claude/skills`; ist `CLAUDE_CONFIG_DIR` gesetzt, `skills` darin |
| Crush | `~/.agents/skills`, `~/.claude/skills`, `~/.config/agents/skills`, `~/.config/crush/skills`; ist `CRUSH_SKILLS_DIR` gesetzt, nur dieses |
| OpenCode | `~/.agents/skills`, `~/.claude/skills`, `~/.config/opencode/skills` |
| Vibe | `~/.agents/skills`, `skills` je Vibe-Home (`~/.vibe/skills`) |

Statt `~/.config` gilt `$XDG_CONFIG_HOME`, wenn gesetzt. Skills im Projekt und zusätzliche Pfade aus der Konfiguration einer Harness zählen nicht. Die Zeile nennt den gefundenen Pfad. Findet eine Harness den Skill nicht, ist das ein Hinweis, kein Fehler:

```sh
total-recall doctor --setup | grep skill
```

```text
skill            ok     ~/.claude/skills/total-recall/SKILL.md
skill crush      ok     ~/.claude/skills/total-recall/SKILL.md
skill opencode   ok     ~/.claude/skills/total-recall/SKILL.md
skill vibe       warn   not found (optional); c copies the commands to install it
```

**In der TUI:** Ansicht **4 config**, Seite **setup** (++4++, dann ++shift+tab++ oder ein Klick auf `setup`). ++down++ oder ein Klick markiert eine Zeile `skill …`; darunter stehen die zwei Befehle, ++c++ kopiert sie. Ablegen musst du die Datei selbst.

![Config, Seite setup mit Vibe: die Zeile skill vibe meldet, dass der Skill in ~/.agents/skills fehlt, darunter die Befehle zum Installieren (c kopiert sie)](../assets/screenshots/config-setup-skill.png)

*Seite setup: `skill vibe` markiert, darunter die Befehle zum Installieren*

Nach einem Update von `total-recall` die Befehle wiederholen.

Alternativ reicht ein Hinweis in der `CLAUDE.md`: „Für Fragen zu früheren Sessions: `total-recall llm --skill` lesen.“

## Sicherheit

- Agenten brauchen nur `sql` und die lesenden Befehle. `sql` kann nichts ändern.
- Geheimnisse sind schon beim Einlesen maskiert. Siehe [Datenschutz](../explanation/datenschutz.md).
