---
title: Einlesen über Hooks
icon: lucide/workflow
---
# Einlesen über Hooks

Claude Code ruft `total-recall` über Hooks auf; es läuft kein Hintergrunddienst. Diese Seite erklärt, was ein Hook-Lauf liest, warum er sich sofort löst und wie Lücken aufgefangen werden. Den Block zum Eintragen und die Schritte danach zeigt [Hooks einrichten](../how-to/20-hooks-einrichten.md).

## Das Hook-JSON

Mit `--hook` liest `total-recall` das Hook-JSON von stdin. Daraus nimmt es `transcript_path`, `agent_transcript_path` (nur bei `SubagentStop`), `session_id`, `cwd` und `hook_event_name`. Andere Felder werden ignoriert. Gelesen wird nur ab der Stelle, an der der letzte Lauf aufgehört hat. Ein Lauf dauert deshalb meist nur Millisekunden.

Ein Beispiel für das JSON, das Claude Code bei `Stop` schickt:

```json
{
  "session_id": "9a1b2c3d-0000-4000-8000-000000000000",
  "transcript_path": "/Users/me/.claude/projects/-Users-me-develop-repo/9a1b2c3d-0000-4000-8000-000000000000.jsonl",
  "cwd": "/Users/me/develop/repo",
  "hook_event_name": "Stop",
  "stop_hook_active": false
}
```

Andere Harnesses schicken dieselben Felder, soweit sie sie haben; was bei Vibe anders ist, steht [unten](#vibe).

Bei `SubagentStop` kommen unter anderem `agent_id`, `agent_type` und `agent_transcript_path` dazu. `transcript_path` ist dann das Transkript der Haupt-Session, `agent_transcript_path` das des Subagents (`<session>/subagents/agent-<id>.jsonl`); `total-recall` liest beide. Die Feldnamen folgen der [Hooks-Referenz von Claude Code](https://code.claude.com/docs/en/hooks) (geprüft am 2026-11-01).

Zum Ausprobieren ohne Claude Code: `total-recall ingest --hook < stop.json`.

## Warum `--detach`

Ein Hook darf Claude Code nie bremsen. `--detach` startet `total-recall` als losgelösten Hintergrundprozess. Der Hook kehrt sofort mit Exit-Code 0 zurück.

- Claude Code wartet nicht auf das Einlesen.
- Ein Fehler stoppt nie deine Session. Im Hook-Modus ist der Exit-Code immer 0.
- Im Hook-Modus schreibt `total-recall` nichts auf stdout. Claude Code würde die Ausgabe eines `SessionStart`-Hooks sonst in den Kontext der Session übernehmen.
- Fehler landen im Log `total-recall.log` neben der Datenbank, eine Zeile je Fehler: `2026-10-30T08:12:01Z ERROR hook Stop: …`. `total-recall status` zeigt die letzten.
- Meldet Claude Code eine Transkript-Datei, die (noch) nicht existiert, ist das kein Fehler. Das passiert beim SessionStart einer neuen Session und beim SubagentStop interner Agenten ohne Transkript. Der Hook schreibt dann eine INFO-Zeile und liest den Rest. Taucht die Datei später auf, liest der nächste Hook sie ein.
- Kaputtes oder unvollständiges Hook-JSON, eine fehlende Transkript-Datei oder eine Datenbank aus einer neueren `total-recall`-Version: alles landet als Fehler im Log, geschrieben wird dann nichts.
- Eine Datenbank mit älterem Schema als das Programm (nach einem Update) migriert der Hook nicht. Er schreibt nichts, lässt den Lesestand stehen und loggt einmal am Tag eine `WARN`-Zeile; nach `total-recall backup` und [`total-recall migrate`](../reference/10-befehle.md#migrate) liest der nächste Hook alles nach, siehe [Aktualisieren](../how-to/10-installieren.md#aktualisieren).

Mit `--detach` übergibt der Hook das JSON in einer temporären Datei an den Hintergrundprozess. Der liest sie und löscht sie gleich wieder.

**Push zur Zentrale** (experimentell). Mit [`[central] push = "hook"`](../reference/20-konfiguration.md#central) und `TOTAL_RECALL_EXPERIMENTAL=sync` liefert der Hintergrundprozess nach dem Einlesen, was neu ist, an die Zentrale des Pools ([Agenten-Pool live abgleichen](../how-to/71-pool-live.md)). Das geschieht nur dort, nie im Hook selbst, und höchstens 20 s lang; was dann noch fehlt, liefert der nächste Hook. Ein Fehlschlag (Netz, Zeitüberschreitung, ein zweiter Push, der gerade läuft) steht nur im Log und ändert nie den Exit-Code. Nach Fehlschlägen wartet der Hook 1 Minute, dann doppelt so lange, höchstens eine Stunde. Ohne die Umgebungsvariable oder mit einem anderen Wert von `push` greift er weder aufs Netz zu noch nimmt er ein Lock.

Laufen zwei Hooks gleichzeitig, ist das kein Problem. Je Quelldatei gibt es ein Lock (Lockdateien im Ordner `locks/` neben der Datenbank). Ist eine Datei gerade gesperrt, überspringt der zweite Lauf sie, statt zu warten; der nächste Hook holt den Rest. Events sind idempotent, doppelt eingelesen wird nichts.

## Das Nachlesen beim Start

Beim `SessionStart` liest `total-recall` zusätzlich alles nach (wie `ingest --all`). Das fängt Lücken auf:

- Sessions, die vor der Installation entstanden sind.
- Hooks, die ausgefallen sind, etwa nach einem Absturz.
- Sessions ohne `SessionEnd`, zum Beispiel weil das Terminal geschlossen wurde.

Weil nur Neues gelesen wird, ist das auch bei vielen Transkripten schnell.

## Vibe { #vibe }

Die [Mistral Vibe CLI](../how-to/29-vibe-anbinden.md) ruft `total-recall` mit demselben Befehl auf. Vier Dinge sind anders:

- `transcript_path` nennt ein **Verzeichnis**, das der Session. Vor dem ersten Turn gibt es darin noch nichts zu lesen; das ist kein Fehler.
- Je Turn kommt der Hook über `notification` mit `turn_completed`. `post_agent` klingt passender, läuft aber, bevor Vibe den Turn in die Session geschrieben hat.
- **Subagenten** haben eigene Verzeichnisse, lösen aber kein `session_start` und kein `session_end` aus. Ein Lauf für eine Session liest deshalb auch ihre Subagenten und deren Subagenten. Bei `session_start` ist das nicht nötig, dort wird alles nachgelesen.
- Beim Beenden bricht Vibe laufende Hooks **nach 2 s** ab, mit allem, was zu ihrer Prozessgruppe gehört. `--detach` startet in einer eigenen Sitzung und läuft weiter. Geprüft mit Vibe 3.2.8 und einem Archiv, das länger gesperrt war: Mit `--detach` kam der letzte Turn an, ohne nicht.

Speichert Vibe keine Sessions (`[session_logging] enabled = false`), ist `transcript_path` leer, und es gibt nichts einzulesen; im Log steht dann `no transcript_path in payload`.

Die Einzelheiten zu Offsets, Locks, Batches und dem Hook-Modus stehen in der Spezifikation unter [Ingest, Hooks, Nebenläufigkeit](design.md#ingest-hooks-nebenlaufigkeit).
