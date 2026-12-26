---
title: "Spike: Session-Format der Vibe CLI"
icon: lucide/flask-conical
---
# Session-Format der Mistral Vibe CLI

Wie die [Mistral Vibe CLI](https://github.com/mistralai/mistral-vibe) (`vibe`) ihre Sessions speichert und wie das auf das Archiv passt. Ergebnis des Spikes [#573](https://github.com/seletz/total-recall/issues/573), Grundlage für den Adapter (Epic [#572](https://github.com/seletz/total-recall/issues/572)). Der Adapter ist seit v1.19.0 da ([#574](https://github.com/seletz/total-recall/issues/574)); was er daraus macht, steht im [Design](design.md#vibe).

**Stand:** Vibe 3.2.7 (Homebrew), 23. Dezember 2026; das [Log-Layout](#log-layout) nach dem Quelltext von 3.2.8, 26. Dezember 2026. Vibe steht unter der Apache License 2.0; hier ist nur das Format beschrieben, kein Code übernommen.

**Woher die Angaben kommen.** Aus dem Quelltext des installierten Pakets und aus 15 Sessions, die Vibe 3.2.7 selbst geschrieben hat: mit eigenem `VIBE_HOME`, ohne Login und ohne Modell; ein kleiner lokaler Server gab feste Antworten zurück. Was nur im Quelltext steht und nicht erzeugt wurde, ist mit **(Quelltext)** markiert.

## Das Wichtigste

- Eine Session ist ein **Verzeichnis**, keine Datei. `transcript_path` in den Hooks nennt dieses Verzeichnis.
- Es gibt **kein fortlaufendes Transkript**. Nach jedem Turn schreibt Vibe einen vollständigen neuen Stand (Generation) und behält nur die letzten zwei. Ein Byte-Offset ergibt keinen Sinn, der Adapter ist eine [Cursor-Quelle](design.md#cursor-quellen).
- **Tokens stehen dauerhaft nur als Summe je Session**, das Modell auch. Je Aufruf stehen sie nur kurz im Journal.
- `/rewind` an Ort und Stelle **löscht** Nachrichten aus der Session. Was vorher nicht eingelesen wurde, ist weg.
- Bei `post_agent` ist der laufende Turn **noch nicht** im neuen Stand. Der passende Hook je Turn ist `notification` mit `turn_completed`.

## Ablage

`$VIBE_HOME` (Standard `~/.vibe`), darunter `logs/session`. `[session_logging]` in `config.toml` kann `save_dir` verlegen und mit `enabled = false` das Speichern abschalten.

```text
logs/session/
  unified/<session-id>/            eine Session; Subagenten: unified/child-<24 Hex>/
    CURRENT                        Zeiger auf die gültige Generation (JSON)
    generations/<16 Ziffern>/      manifest.json, projection-state.json,
                                   runtime-state.json, checkpoint.json
    chunks/<sha256>.json           Stücke des Verlaufs, nach Inhalt benannt
    journal/<16 Ziffern>.jsonl     Wiederherstellungs-Journal, nur kurz gültig
    logs/<16 Ziffern>-<32 Hex>.jsonl   statt generations/ und journal/ im Log-Layout
    documents/                     Dokumente der Checkpoints im Log-Layout
    meta.json                      Titel, Verzeichnisse, Zeiten (fehlt bei Subagenten)
    listing-summary.json, context-breakdown.json, scheduled-loops.json, tool-calls.jsonl, …
  plugins/, active/                nicht lesen (Pakete, Sperren)
  session_<zeit>_<kurz-id>/        Altformat früherer Versionen
```

Die Session-ID ist eine UUID, bei Subagenten `child-` und 24 Hex-Ziffern. Subagenten liegen **neben** ihrer Eltern-Session, nicht darin.

### So liest man eine Session

1. `CURRENT` lesen: `generation`, `manifest_sha256`, `snapshot_sequence`, `store_format`, `store_format_minor`.
2. `generations/<generation>/manifest.json` lesen. Es nennt die drei Dokumente mit `path`, `sha256` und der Liste ihrer `chunks`.
3. Die Chunks aus `projection_state.chunks` in dieser Reihenfolge lesen; jeder ist ein JSON-Array von Einträgen. Danach kommen Einträge, die noch in `projection-state.json` unter `snapshot.history.entries` stehen (in allen erzeugten Sessions leer).
4. Fehlt dabei eine Datei, hat Vibe inzwischen weitergeschrieben: bei 1 neu beginnen.

Der SHA-256 gilt für den Inhalt **ohne** den abschließenden Zeilenumbruch. Gelesen werden nur Chunks, die im Manifest stehen; im Ordner liegen auch Stücke der vorigen Generation.

### Wie Vibe schreibt

| Teil | Verfahren |
|---|---|
| Generation, Chunks | in eine Temp-Datei bzw. einen Temp-Ordner, `fsync`, umbenennen; danach unverändert |
| `CURRENT`, `meta.json` | atomar ersetzt |
| Journal, `tool-calls.jsonl` | angehängt |
| Aufräumen | nach jeder Generation: Generationen und Journal-Segmente bis auf die neuesten zwei, dazu Chunks, die keine der beiden nennt |

Eine neue Generation entsteht am Ende jedes Turns, dazu bei Eingriffen wie `/cd` oder Rewind und bei sehr großem Journal (32 MiB) auch mitten im Turn **(Quelltext)**. Ein Chunk ist ab 64 KiB voll und bleibt dann; nur das letzte Stück wird neu geschrieben. Wer die gelesenen Chunks kennt, muss volle nicht erneut lesen. Ein Leser braucht keine Sperre und legt nichts an.

### Versionen

`store_format` ist `mistral.vibe.unified-session-store/v1`, `store_format_minor` steht bei 3.2.7 auf **10**. Zusätzliche Felder erhöhen die Zahl nicht. Vibe 3.2.7 kann zwei Stufen schon lesen, schreibt sie aber noch nicht **(Quelltext)**:

| Minor | Änderung | Folge für den Adapter |
|---|---|---|
| 11 | Chunks mit gzip, `chunks/<sha256>.json.gz` | der Hash gilt weiter für den unkomprimierten Inhalt; gleich mit einbauen |
| 12 | `CURRENT` kann `layout: "log"` haben und zeigt dann auf keine Generation: die Session ist ein [Log](#log-layout). Ohne `layout` bleibt es eine Generation | beide lesen (seit v1.20.0, [#594](https://github.com/seletz/total-recall/issues/594)) |

Die Version von Vibe selbst steht in **keiner** Datei der Session.

## Log-Layout

Ab Minor 12 kann eine Session ein Log sein, an das nur angehängt wird. **Alles in diesem Abschnitt ist aus dem Quelltext von 3.2.8:** Diese Version liest das Layout, schreibt es aber nicht, es gibt also keine selbst erzeugte Session dazu. Schreibt eine spätere Version es, ist zu prüfen, ob sie sich daran hält.

`CURRENT` wird einmal geschrieben: `store_format`, `store_format_minor` (mindestens 12), `session_id` und `layout: "log"`.

**Logs.** `logs/<erste Sequenz, 16 Ziffern>-<Log-ID, 32 Hex>.jsonl`. Gültig ist das neueste (nach Sequenz, dann ID). Jedes Log beginnt mit einem `log_header` und einem Checkpoint, ältere braucht man also nicht; abgeschlossene dürfen gepackt sein (`.jsonl.gz`) und werden nicht gelesen.

**Sätze.** Eine Zeile ist ein Satz: `type`, `sequence`, `payload`, `recovery_journal_record_version`, `previous_record_sha256` und `record_sha256`.

- Eine Zeile zählt erst mit ihrem Zeilenumbruch.
- `record_sha256` ist der Hash der Zeile ohne das Feld `,"record_sha256":"…"`. Eine Zeile ohne gültigen Hash ist ein beim Absturz abgebrochener Satz und wird übergangen.
- Die Sequenz ist lückenlos; eine Lücke ist ein verlorener Satz und damit ein Fehler.

**Lesen.** Vom Ende rückwärts bis zum ersten `checkpoint`. Sein `payload` nennt `projection_state` und `runtime_state` wie das Manifest einer Generation; die Dateien liegen in `documents/`, die Chunks in `chunks/`. Dann die Sätze nach dem Checkpoint in ihrer Reihenfolge anwenden:

| `type` | Wirkung |
|---|---|
| `projection_delta` | `payload.delta` ändert den Stand: `append_entry` (`entry`), `replace_entry` (`id`, `entry`; der erste Eintrag mit der ID), `remove_entry` (`id`), `set_history_entries` (`entries`, ersetzt den ganzen Verlauf), `set_envelope` (`state` ohne Verlauf: Zeiten, Summe der Tokens) |
| `session_relocated` | wie `projection_delta`, dazu `payload.metadata` als neue `session_metadata` |
| `projection_advanced` | `payload.snapshot` ist der ganze Stand samt Verlauf |
| `turn`, `action_intent`, `action_result`, `callback_…`, `receipt_…`, `command_reserved`, `core_input`, `process_…` | ändern den Verlauf nicht |

Ein anderer Typ (oder eine andere Operation) kann den Verlauf ändern: Der Adapter liest so eine Session nicht, `doctor` nennt den Typ. Ein Rewind an Ort und Stelle ist ein Checkpoint des zurückgesetzten Stands (`cutoff_sequence`); die Sätze davor bleiben im Log, zählen aber nicht, weil ab dem Checkpoint gelesen wird.

Angenommen ist, dass `meta.json` wie bisher daneben steht.

## Der Verlauf

Die Einträge haben gemeinsame Felder: `id`, `type`, `sessionId`, `turnId`, `createdAt` und `updatedAt` (Unix-Millisekunden), `generationStatus`.

| `type` | Inhalt |
|---|---|
| `message` | `role` (`user`, `assistant`, `system`), `content` als Blöcke `text`, `image` (Base64 in `attachment.source.data`), `resource`; `source` ist `turn_start`, `turn_steer` (Nachricht in einen laufenden Turn) oder `harness` |
| `reasoning` | Denktext in `text` |
| `effect` | Tool-Aufruf **und** Ergebnis in einem Eintrag: `detail.toolName`, `detail.input`, `detail.kind` (`tool`, `subagent`, `shell`); `state.status` (`completed`, `failed`, `cancelled`), `state.output`, `state.outputText`, `state.error` und die Freigabe (`approvalType`, `approvalSource`, `decision`) |
| `callback` | offene Rückfrage oder Freigabe **(Quelltext)** |
| `checkpoint` | `kind` ist `compaction`, `relocation` (`/cd`) oder `rewind` |
| `agent_result` | Ergebnis eines Subagenten, `childSessionId`, `outcome`, `output` |
| `notice` | Hinweise der Oberfläche: Hook gelaufen, Agent gewechselt, Titel geändert, Ziel (`goal`) |

Drei Fallen:

- **IDs von Einträgen sind nicht global eindeutig.** Vibe leitet `effect-<uuid>` aus dem Aufruf ab; dieselbe ID kam in drei Sessions vor. Innerhalb einer Session waren alle IDs eindeutig.
- **Auch in einer Session kann eine ID zweimal vorkommen (Quelltext).** `effect-…` heißt nach der ID, die der Anbieter dem Aufruf gab. Vibe hängt `-<n>` nur an, solange der frühere Eintrag noch im Verlauf steht, also nicht nach einem Rewind.
- **`createdAt` steigt entlang des Verlaufs**, außer bei `notice` aus Hooks: Die tragen die Startzeit des Hooks und stehen hinter späteren Einträgen.

Ruft das Modell Tools über `run_typescript` auf, zeigt der Verlauf die inneren Aufrufe (etwa `agents.spawn`), nicht das Skript. Das steht nur im Modellkontext (`checkpoint.json`), ebenso die Zusammenfassung einer Kompaktierung.

## Was wo steht

| Frage | Antwort |
|---|---|
| Titel | `meta.json`: `title`, `title_source` (`auto`, nach Umbenennen `manual`). Mit `-p` gestartete Sessions haben keinen |
| Archivieren, Anheften | `archived_at`, `pinned_at` in `meta.json`; die Dateien bleiben am Ort |
| Verzeichnis | `meta.json`: `environment.working_directory` ist das aktuelle, `origin_directory` das beim Start. Bei `--worktree` ist `origin_directory` das Haupt-Repository |
| `/cd` | dieselbe Session; `checkpoint` `relocation` mit `cwd` und `previousCwd` |
| Git | nur `repository_root` und `checkout_root` in `meta.json`. `git_branch` und `git_commit` sind immer leer, eine Remote-URL gibt es nicht |
| Modell | nur je Session: `meta.json` `config.active_model` (Alias) und `config.model_name`; bei Subagenten steht es in keinem Feld ihrer Dateien |
| Tokens, Summe | `projection-state.json`: `snapshot.session.tokenUsage` (Eingabe einschließlich Cache, Cache, Ausgabe). Kompaktierungen zählen mit, ein Rewind verringert sie nicht |
| Tokens je Aufruf | nur im Journal: `action_result` mit `completion_succeeded`, `usage` und `action_id`; die Antwort dazu heißt `assistant-<action_id>` |
| Kosten | nicht in der Session. `export.json` von `--output-dir` hat `cost_usd`, berechnet aus den Preisen der Konfiguration |

`token_usage` und `end_time` in `meta.json` können einen Turn hinterherhinken. Für beides gilt `projection-state.json`.

### Subagenten

Ein eigenes Verzeichnis `child-…` ohne `meta.json`. Die Herkunft steht im Kind, in `runtime-state.json`: `identity` mit `kind: "subagent"`, `parent_session_id`, `root_session_id` und `depth`; das Verzeichnis unter `session_metadata.cwd`. In der Eltern-Session gibt es einen `effect` mit `detail.kind: "subagent"` und `childSessionId` und später das `agent_result`. Die Tokens des Kindes sind in der Summe der Eltern **nicht** enthalten. Sein Auftrag ist eine Nachricht mit `role: "user"`, `source: "turn_start"`: Sie sieht aus wie getippt, stammt aber vom Agenten.

### Fork, Rewind, Kompaktierung, `/clear`

| Vorgang | Was entsteht |
|---|---|
| Fork (`/branch`) | neue Session, `parent_session_id` ist die Quelle, `identity.kind` ist `fork`. Übernommene Nachrichten sind Kopien `imported-<n>` mit `turnId: null`, `source: "harness"` und der **Zeit des Forks**; Tool-Aufrufe und Reasoning fehlen. Die Tokens beginnen bei 0 |
| Rewind in eine neue Session | im Format wie ein Fork |
| Rewind an Ort und Stelle | dieselbe Session; die Einträge ab der gewählten Nachricht verschwinden, auch `relocation` und `compaction`, und ein `checkpoint` `rewind` kommt dazu |
| „Ab hier“ oder „bis hier zusammenfassen“ **(Quelltext)** | dieselbe Session; ein Teil des Verlaufs verschwindet, dafür steht dort ein `checkpoint` `summary` mit dem Text in `details.summary`. Bei „bis hier“ ist er der erste Eintrag, `createdAt` liegt 1 ms vor der gewählten Nachricht, `updatedAt` ist die Zeit des Schnitts |
| Kompaktierung | dieselbe Session, der Verlauf bleibt vollständig, dazu ein `checkpoint` `compaction` ohne den Text der Zusammenfassung |
| `/clear` | neue Session ohne Eltern-Session; `earlier_session_ids` in der neuen, `cleared_into` in der alten `meta.json` |

Der App-Server von Vibe bietet beide Arten von Rewind an. Die Anbindung an Editoren (ACP) nimmt immer die an Ort und Stelle **(Quelltext)**. Welche `/rewind` im Terminal nimmt, ist nicht geprüft; der Adapter muss beide vertragen.

## Abbildung auf das Archiv

| Archiv (`internal/model`) | Vibe |
|---|---|
| `Session.ID`, `NativeID` | `vibe:<session-id>` |
| `ParentID` | nur bei `identity.kind` `subagent`: `parent_session_id`. Ein Fork ist kein Subagent; seine Herkunft kommt in den Meta-Record |
| `Name`, `AITitle` | `title`, je nach `title_source` `manual` oder `auto` |
| `AgentName` | bei Subagenten `detail.agentName` aus der Eltern-Session, beim Lesen der Eltern-Session nachgetragen |
| `Cwd` (erstes Verzeichnis) | `session_metadata.origin_cwd` (steht dort erst nach einem `/cd`), sonst `session_metadata.cwd` |
| `GitRoot`, `GitRemoteURL` | wie bei den anderen Harnesses aus `Cwd` |
| `GitBranch` | leer (siehe [Lücken](#lucken)) |
| `Model` | `config.model_name`; bei Subagenten leer (das der Eltern-Session wäre geraten) |
| `ContinuedIn` | leer: `/clear` beginnt eine neue Session, `cleared_into` steht im Meta-Record |
| `HarnessVersion`, `AccountID`, `OrganizationID` | leer |
| `StartedAt`, `EndedAt` | Zeiten der Events |
| `Event.ID` | `vibe:<session-id>#<eintrag-id>`, bei `effect` mit `@<createdAt>` dahinter; das Tool-Ergebnis mit `.result` |
| `Event.TS` | `createdAt`; das Tool-Ergebnis `updatedAt` |

| Eintrag | Event |
|---|---|
| `message`, `user`, `turn_start` oder `turn_steer` | `message`, `human`, `typed`; in einem Subagenten `peer`. Mit `-p` gestartete Sessions sind nicht zu unterscheiden |
| dieselben mit einer Marke in `userDisplayContent` **(Quelltext)** | `vibe.session_message` (andere Session): `peer`; `vibe.scheduled_loop`, `vibe.subscription_event`, `vibe.session_reply_dropped`: `automation` |
| die erste Nachricht einer Session mit `started_by_session_id` **(Quelltext)** | `message`, `peer` |
| `message`, `user`, `harness` | `message`, `automation` |
| `message`, `assistant` | `message`, `agent`; Modell der Session |
| `imported-…` | nichts, die Quelle hat das Original |
| `effect`, `tool` und `subagent` | `tool_use` und, wenn abgeschlossen, `tool_result` |
| `effect`, `shell` (`!befehl`) | `message`, `human`, `bash`, dazu `tool_result` |
| `agent_result` | `message`, `peer` |
| `checkpoint` | `system`, `automation` |
| `reasoning`, `notice`, Unbekanntes | Meta-Record |
| Session-Stand (`meta.json` ohne `username`, `identity`, Token-Summe) | Meta-Record `session`, je Inhalt einmal |

### Lesestand

Der Cursor ist das größte `createdAt` der gelesenen Einträge ohne `notice`, plus eins. Eine Position in der Liste taugt nicht, denn nach einem Rewind an Ort und Stelle ist die Liste kürzer und wächst dann mit anderen Einträgen über die alte Länge. Neue Einträge haben auch dann eine spätere Zeit. Vor einem unfertigen Eintrag bleibt der Cursor stehen. Session-Fakten und Summen liest der Adapter bei jedem Lauf, denn sie ändern sich ohne neuen Eintrag. Springt die Uhr zurück, hilft `ingest --reread`.

### Tokens

Wie bei Crush ([#446](https://github.com/seletz/total-recall/issues/446)): `events.tokens_*` bleiben leer, die Summe der Session steht im Meta-Record und erscheint in `show` und im Session-Kopf der TUI. Anders als bei Crush ist sie eine echte Summe. Aus dem Journal ließen sich Tokens je Antwort lesen, aber nur, solange es sie noch gibt: Nachgelesene Sessions hätten sie nicht, und die Teile ergäben nicht die Summe.

## Hooks

`hooks.toml` liegt global in `$VIBE_HOME`, je Projekt in `.vibe/` (nur in vertrauten Ordnern) und zentral verwaltet. Die Nutzlast kommt als JSON auf stdin: `hook_event_name`, `session_id`, `parent_session_id`, `transcript_path`, `cwd` und Felder je Ereignis.

Was ein Hook in den Dateien vorfindet, gemessen:

| Ereignis | Stand der Session | Vibe wartet |
|---|---|---|
| `session_start` | leer oder Stand vom letzten Mal | ja, die erste Nachricht wartet auf ihn |
| `post_agent` | Generation **ohne** den laufenden Turn, er steht nur im Journal | ja |
| `notification`, `turn_completed` | Generation mit dem Turn (7 von 7 Turns) | nein |
| `session_end` | vollständig (3 von 3 Sessions) | höchstens 2 s zusammen mit `notification`, dann bricht Vibe ab |

Empfehlung (`total-recall hooks print --harness vibe` gibt sie aus, dazu ein Backup bei `session_end`; [Vibe anbinden](../how-to/29-vibe-anbinden.md)):

```toml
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
```

- **`notification` statt `post_agent`.** `post_agent` käme immer einen Turn zu früh und hielte Vibe auf. Warten mehrere Nachrichten in der Schlange, meldet Vibe `turn_completed` nur nach der letzten; das schadet nicht.
- **`--detach` ist nötig.** Vibe bricht den Hook nach den 2 s ab. Ein Prozess in einer eigenen Sitzung (`setsid`, so startet `--detach`) lief im Versuch weiter, der Hook selbst nicht. Mit dem echten `total-recall` und Vibe 3.2.8 geprüft ([#575](https://github.com/seletz/total-recall/issues/575)): Hält ein anderer Prozess das Archiv länger gesperrt, liest der Hook mit `--detach` den letzten Turn nach dem Ende von Vibe ein; ohne bricht Vibe ihn ab, und der Turn fehlt bis zum nächsten Nachlesen.
- **Nichts auf stdout, Exit 0.** Bei `session_start` wertet Vibe stdout als JSON aus; anderer Text gilt als Fehler.
- **Subagenten** lösen weder `session_start` noch `session_end` aus. Ein Lauf für die Eltern-Session liest deshalb auch deren Kinder; ihre IDs stehen als `childSessionId` im Verlauf.
- **Nach einem Absturz** kommt kein `session_end`. Das Nachlesen bei `session_start` schließt die Lücke, wie bei [Claude Code](hooks.md#das-nachlesen-beim-start).

## Lücken

- **Kein Modell und keine Tokens je Nachricht**, keine Kosten, keine Version von Vibe, kein Konto.
- **Kein Branch.** Vibe speichert keinen, und der des Verzeichnisses beim Einlesen wäre bei alten Sessions womöglich falsch. Das Feld bleibt leer.
- **Verworfene Nachrichten** nach einem Rewind an Ort und Stelle fehlen, wenn vorher kein Hook lief.
- **`/cd` wechselt Projekt und Mandant nicht:** Das Archiv kennt ein Verzeichnis je Session, das erste.
- **Importierte Sessions:** Vibe kann Sessions anderer Werkzeuge übernehmen (`import_provenance`, `external_import`) **(Quelltext)**. Sie stünden doppelt im Archiv, wenn auch die andere Harness eingelesen wird.
- **Altformat** `session_*/messages.jsonl` **(Quelltext)**: Nachrichten im Stil der OpenAI-API. Nur nötig, wenn jemand alte Sessions hat.
- **Zweites Laufzeitsystem** (`meta.json` `runtime: "target"`) **(Quelltext)**: experimentell und standardmäßig aus, mit anderen Dateien unter `target/`. `doctor` zählt solche Sessions unter `skipped`.

**Datenschutz:** `runtime-state.json` enthält den Systemprompt und Einstellungen, `checkpoint.json` den ganzen Modellkontext, `meta.json` den Benutzernamen. Davon wird nur übernommen, was oben in der Abbildung steht. `checkpoint.json` und `.env` öffnet der Adapter nicht, aus `config.toml` und `config.d` nimmt er nur `[session_logging]` ([Datenschutz](datenschutz.md#vibe)).

## Fixtures

`internal/testfixture/vibestore` schreibt synthetische Sessions in diesem Format: eine mit Tool-Aufruf, `/cd`, Subagent und Kompaktierung, dazu den Subagenten und einen Fork; `Publish` und `Rewind` schreiben weiter wie Vibe. Mit `Session.Log` entsteht das [Log-Layout](#log-layout): `Publish` hängt einen Checkpoint an, `Append` und `Advance` die Sätze eines laufenden Turns. Das Demo-Archiv baut damit seine Vibe-Sessions (`internal/demo`). Die Dateien werden erzeugt statt eingecheckt, weil ihre Namen Hashes des Inhalts sind. Der Test daneben liest sie genau nach dieser Beschreibung.
