---
title: Schema
icon: lucide/database
---
# Schema

Das Wichtigste zum Schema der Datenbank für eigene Abfragen mit [`sql`](10-befehle.md#sql). Beispiele stehen im How-To [Archiv auswerten](../how-to/30-auswerten.md), die vollständige Definition aller Tabellen und Views in der Spezifikation unter [Datenmodell](../explanation/design.md#datenmodell). Dieselbe Kurzfassung bekommen Agenten mit `total-recall llm --skill`.

## Tabellen und Views

| Tabelle / View | Inhalt |
|---|---|
| `sessions` | eine Zeile je Session: Name, Repo, Branch, Start, Ende. `display_name` ist der beste Titel: eigener Titel (`name`), sonst KI-Titel (`ai_title`), sonst `agent_name`. `parent_id` zeigt bei Subagenten auf die Eltern-Session, `continued_in` auf die Session, in der diese fortgesetzt wurde (volle ID, Ziel muss nicht archiviert sein), `account_id` und `organization_id` nennen den Account, auf dem sie lief (seit Schema v4). Ein Transkript kann mehrere `session-owner`-Records enthalten (Claude Code schreibt einen je Start oder Fortsetzung unter einem Login); der **zuletzt gelesene** gewinnt, auch wenn er in einem späteren Ingest dazukommt. Eine Session, die unter Login A begann und im selben Transkript unter Login B weiterlief, steht also als B im Archiv; das erste Login wird nirgends aufbewahrt. Eine Fortsetzung in einer neuen Session (`continued_in`) hat ihr eigenes Login. Subagent-Sessions haben keinen Record und übernehmen für Anzeige, Filter und Statistik das Login der Eltern-Session (eine Ebene; tiefere Ketten gibt es nicht), ohne die Spalten zu füllen. Sessions ohne jeden Record (Claude Code vor 2.1.317) sind `unknown`. Maßgeblich ist immer der Record der Session: Namen und Gruppen aus der Konfiguration oder der [Login-Registry](20-konfiguration.md#account-registry) hängen nur an diesen IDs. Die `.claude.json` der Registry zeigt das aktuell angemeldete Login eines Ordners, nicht das einer vergangenen oder laufenden Session, und kann davon abweichen Seit Schema v16 der Mandant: `tenant` (Name oder NULL), `tenant_source` (`account`, `rule`, `manual` oder NULL), `tenant_review` (`ambiguous` oder `no_match`: warum die Session ohne Mandant auf der Prüfliste steht) und `tenant_candidates` (bei `ambiguous` die Mandanten der passenden Regeln als JSON-Liste); alle NULL heißt noch nicht zugeordnet ([`[[tenant]]`](20-konfiguration.md#tenant)) |
| `events` | eine Zeile je Nachricht, Tool-Aufruf oder Tool-Ergebnis |
| `events_fts` | Volltextindex über `events.text` |
| `exchanges` | je menschlicher Nachricht: die Anfrage und die letzte Antwort des Agenten |
| `daily_activity` | je Tag (lokale Zeit) und Session: Repo, Anzahl human-/agent-Events |
| `session_meta` | Harness-Records, die keine Nachricht sind, aber zur Session gehören (seit Schema v7): von der Harness eingefügter Kontext (Claude Code: `attachment` mit den `CLAUDE.md`-Dateien, @-erwähnten Dateien, Hook-Ausgaben, System-Prompt, …), während der Arbeit des Agenten getippter Text (`queue-operation`), Modus, Pull Request (`pr-link`), Kosten (`cost-state`), System-Prompt und Tool-Definitionen je Request-Form (`api-request-shape`), Datei-Historie, Workflow-Journal und unbekannte Typen; siehe [unten](#session_meta) |
| `meta_blobs` | welche Meta-Records welche Blobs tragen (`meta_id`, `position`, `sha256`), wie `event_blobs`; seit Schema v7 |
| `sources` | eingelesene Dateien und Lesestand; `events.source_id` verweist auf `id` (seit Schema v5); eindeutig je `host` und `path` (seit Schema v13, siehe [Herkunft im Pool](#herkunft)) |
| `dirs` | Cache: Verzeichnis → Git-Root und Remote |
| `blobs` | Bilder und Dokumente aus den Transkripten und die großen JSON-Werte der Meta-Records (System-Prompts, Tool-Definitionen), einmal je Inhalt (SHA-256), seit Schema v6; siehe [unten](#blobs) |
| `event_blobs` | welche Events welche Blobs tragen, in welcher Reihenfolge |
| `memory_projects`, `memory_files`, `memory_versions`, `memory_fts` | das Projekt-Gedächtnis der Harness, versioniert, seit Schema v8; siehe [unten](#memory) |
| `push_state`, `pool_hosts` | Stand des Live-Abgleichs (experimentell, seit Schema v13): je Ziel, was ein Host bestätigt bekam; auf der Zentrale je Host, was sie von ihm bekam; siehe [Herkunft im Pool](#herkunft) |
| `tenant_exits` | Austrittsvermerke, seit Schema v16: je Mal, dass eine Session einen Mandanten oder die Prüfliste verlässt, eine Zeile mit `tenant` (der alte Mandant, NULL = Prüfliste), `session_id`, `rev` (eigene Revision im Änderungszähler) und `reason` (`tenant_changed`, `deleted`). Trigger auf `sessions` schreiben sie, wer auch immer die Session ändert; `deleted` entsteht erst, wenn das Archiv Sessions löscht, was es heute nie tut. Unbefristet |
| `archive_meta` | Kennung des Archivs: `archive_id` und `host`, seit Schema v11; Änderungszähler `revision` und `deleted_rev` seit Schema v12; siehe [unten](#archive_meta) und [Änderungszähler](#changed_rev) |

Wichtige Spalten in `events`: `seq` (Einfügereihenfolge, Primärschlüssel), `id`, `session_id`, `ts` (UTC) und `ts_local` (Ortszeit mit Offset, für Tagesgrenzen), `kind` (`message`, `tool_use`, `tool_result`, `system`, `meta`), `role`, `actor`, `input_kind`, `text`, `tool_name`, `model`, `tokens_in`, `tokens_cache_read`, `tokens_cache_write`, `tokens_out`. `tokens_in` ist die Summe aus frischer Eingabe, Cache-Schreiben und Cache-Lesen; die beiden Cache-Spalten (seit Schema v9, [#185](https://github.com/seletz/total-recall/issues/185)) sind deren Teile, die frische Eingabe ist `tokens_in - tokens_cache_read - tokens_cache_write`. `NULL` heißt unbekannt (Event ohne Token-Zahlen, oder ohne `raw`, aus dem sich die Zahlen nachfüllen ließen), `0` heißt gemessen null.

`input_kind` (seit Schema v10, [#236](https://github.com/seletz/total-recall/issues/236)) sagt bei `actor = 'human'`, wie die Eingabe ankam: `typed` (getippt), `pasted` (enthält einen eingefügten Block `<pasted_content>` oder ein eingefügtes Bild oder Dokument: Events mit dem Platzhalter `[Image #2]` oder `[image image/png 84.5 KiB]`, auch mit eigenem Text dazu), `bash` (`!cmd`-Eingabe) oder `remote` (Remote Control). `NULL` heißt unbekannt (keine Rohzeile, also lässt sich `typed` nicht von `remote` trennen) oder keine menschliche Eingabe; `NULL` ist nie `typed`. Diktat ins Eingabefeld zählt als `typed`: Der Harness unterscheidet es nicht vom Tippen.
{ #input_kind }

Den Pfad der Quelldatei liefert `JOIN sources s ON s.id = e.source_id`; `source_offset` ist der Byte-Offset der Zeile darin. `raw` und `raw_truncated` beschreibt der nächste Abschnitt.

## `raw` { #raw }

`events.raw` ist die **vollständige Transkriptzeile**, maskiert und als zstd-BLOB mit eingebettetem Wörterbuch komprimiert. Nur eines fehlt: die Daten von Bildern und Dokumenten. Sie liegen in [`blobs`](#blobs), und in der Zeile steht an ihrer Stelle `blob:sha256:<hex>`; aus `raw` und den Blobs lässt sich die Zeile Byte für Byte wiederherstellen. Von v1.2.0 bis v1.2.1 (Schema v5) war `raw` nur ein Auszug (ohne Buchhaltung der Harness, Token-Zahlen, Diffs), und Zeilen über 16 KiB fehlten; seit v1.3.0 ist die Zeile vollständig und unbegrenzt, denn das Archiv soll ohne die Transkripte auskommen, die Claude Code nach einigen Wochen löscht. Ältere Archive holen das mit [`ingest --all --reread --rewrite-raw`](10-befehle.md#ingest) nach, solange die Transkripte noch da sind.

In SQL entpackt `raw_text(raw)`:

```sh
total-recall sql "SELECT id, raw_text(raw) FROM events WHERE id = 'claude:…' LIMIT 1"
```

`raw` ist `NULL` mit `ingest.store_raw = false`, über `ingest.raw_max_bytes` (Default 0 = keine Grenze) oder bei Zeilen, die ein älteres Limit verworfen hat (`raw_truncated = 1`). In Listenabfragen `raw` nie mitselektieren; [`status`](10-befehle.md#status) zeigt die Größe aller Rohzeilen und das Kompressionsverhältnis. Details: [Design](../explanation/design.md#raw).

## `blobs` und `event_blobs` { #blobs }

Bilder, die du in eine Session einfügst, und Bilder oder Dokumente, die ein Werkzeug liefert, stehen im Transkript als Base64 in der Zeile. Seit Schema v6 (v1.3.0) nimmt total-recall sie heraus und speichert sie einmal je Inhalt in `blobs`:

| Spalte | Inhalt |
|---|---|
| `sha256` | SHA-256 der Daten als Hex, Primärschlüssel; derselbe Wert wie im Verweis in `raw` und bei [`show`](10-befehle.md#show) |
| `media_type` | `image/png`, `image/jpeg`, `application/pdf`, … |
| `bytes` | Größe der Daten, wie geliefert |
| `encoding` | leer: `data` ist wie geliefert (PNG, JPEG sind schon komprimiert); `zstd`: `data` ist zstd-komprimiert (PDF, Text) |
| `data` | die Daten; in Listenabfragen nie mitselektieren |

`event_blobs(event_id, position, sha256)` sagt, welche Events den Anhang tragen und in welcher Reihenfolge er in der Zeile stand. Dasselbe Bild zweimal (Claude Code wiederholt ein gelesenes Bild in der Zeile des Tool-Ergebnisses) ist ein Blob mit zwei Verweisen. Der Text des Events (`events.text`) trägt einen Platzhalter wie `[image image/png 84.3 KiB]`; die Daten selbst gibt [`blob`](10-befehle.md#blob) aus. Mit `ingest.store_blobs = false` bleiben die Verweise und Platzhalter, die Daten werden nicht gespeichert. Bilder werden **nicht maskiert** ([Datenschutz](../explanation/datenschutz.md)).

```sh
total-recall sql "SELECT e.id, b.media_type, b.bytes FROM event_blobs eb JOIN blobs b ON b.sha256 = eb.sha256 JOIN events e ON e.id = eb.event_id ORDER BY e.ts DESC LIMIT 20"
```

## `session_meta` und `meta_blobs` { #session_meta }

Harness-Records, die keine Nachricht sind, aber zur Session gehören (seit Schema v7, [#182](https://github.com/seletz/total-recall/issues/182)): bei Claude Code der Kontext, den die Harness in eine Runde eingefügt hat (`attachment`: die geladenen `CLAUDE.md`-Dateien, @-erwähnte Dateien, Ausgaben der Hooks, der System-Prompt), während der Arbeit getippter Text (`queue-operation`), Modus, Pull Request, Kosten je Modell, Request-Formen (`api-request-shape`), der Index der Datei-Historie, das Workflow-Journal, und jeder Typ, den der Adapter nicht kennt. Sie erzeugen kein Event, stehen nicht im Volltextindex und zählen in keiner Statistik; gleicher Inhalt je Session steht einmal. Spalten: `seq`, `id` (ID der Harness oder Hash aus Session, Typ und Inhalt), `session_id`, `ts` (NULL ohne Zeitstempel), `type` (Typname der Harness), `source_id`, `source_offset`, `raw`.

`session_meta.raw` ist die **ganze** Zeile des Records, maskiert und komprimiert wie `events.raw`. Große Werte, die die Harness jede Runde wiederholt (bei Claude Code `shape` des `api-request-shape`-Records und `attachment.systemPrompt` des `prompt_snapshot`-Attachments), stehen nicht in der Zeile, sondern einmal je Inhalt über alle Sessions in `blobs` (Medientyp `application/json`, maskiert wie die Zeile); in der Zeile steht `blob:sha256:<hex>`, `meta_blobs` verknüpft beides, [`blob HASH`](10-befehle.md#blob) gibt den Wert aus. Ebenso die **Sicherungskopien bearbeiteter Dateien** (Datei-Historie von Claude Code, seit v1.3.0, `ingest.store_file_history`): Die Records `file-history-snapshot` und `file-history-delta` nennen je Kopie ein Objekt mit `backupFileName`; ist die Kopie beim Einlesen noch da, steht in diesem Objekt zusätzlich `"blob":"blob:sha256:<hex>"`, und der Inhalt liegt in `blobs` (`text/plain`, maskiert, oder `application/octet-stream`). Die Kopien einer Datei in einer Session:

```sh
total-recall sql "SELECT ts, json_extract(raw_text(raw), '$.backup.blob') FROM session_meta WHERE type = 'file-history-delta' AND session_id = 'claude:…'"
```

Die Snapshots tragen den Verweis bei der ersten Nennung einer Kopie; spätere Snapshots wiederholen nur `backupFileName`. Erst nach `type` und `session_id` filtern, dann wenige Zeilen entpacken, zum Beispiel die Pull Requests einer Session:

```sh
total-recall sql "SELECT DISTINCT json_extract(raw_text(raw), '$.prUrl') FROM session_meta WHERE type = 'pr-link' AND session_id = 'claude:…'"
```

Welche Record-Typen von Claude Code als Meta-Record landen und welche bewusst draußen bleiben, steht im [Design](../explanation/design.md#session_meta).

## Kennung des Archivs { #archive_meta }

Seit Schema v11 ([#358](https://github.com/seletz/total-recall/issues/358)) weiß ein Archiv, wer es ist. Das braucht das [Analyse-Tool](15-analyse.md), wenn es die Archive mehrerer Hosts zusammen auswertet. `archive_meta` hat die Spalten `key` und `value` und zwei Schlüssel:

| Schlüssel | Inhalt |
|---|---|
| `archive_id` | 32 Hex-Ziffern, zufällig. Die Migration nach v11 (oder das Anlegen eines neuen Archivs) erzeugt sie einmal. Jede Kopie und jedes Backup trägt dieselbe ID; zwei verschiedene Archive haben nie dieselbe. |
| `host` | der Name aus dem Konfigurationsschlüssel [`host`](20-konfiguration.md#host). Geschrieben von `migrate` und bei jedem Öffnen zum Schreiben (Ingest, Hooks, `reindex`, Aktionen der TUI), wenn er sich geändert hat. Fehlt, solange nichts geschrieben hat. |

Im Demo-Archiv:

```sh
total-recall sql "SELECT key, value FROM archive_meta ORDER BY key"
```

```text
key                      value
archive_id               de00000000000000000000000000a001
deleted_rev              0
host                     host-a
revision                 2898
tenant_exits_pruned_rev  0
```

`revision`, `deleted_rev` und `tenant_exits_pruned_rev` gehören zum [Änderungszähler](#changed_rev).

[`status`](10-befehle.md#status) zeigt beides in der Zeile `host`, `status --json` in den Feldern `host`, `archive_host` und `archive_id`.

## Änderungszähler { #changed_rev }

Seit Schema v12 ([#419](https://github.com/seletz/total-recall/issues/419)) zählt das Archiv mit, was sich ändert. Wer eine Kopie davon hält, holt damit nur nach, was seit seinem letzten Stand dazukam oder sich geändert hat, auch ohne neues Event: das [Analyse-Tool](15-analyse.md#geanderte-sessions) nach einem `reindex --actors`, später der Abgleich mit einer zentralen Datenbank ([#369](https://github.com/seletz/total-recall/issues/369)).

- `archive_meta` hat zwei weitere Schlüssel: `revision`, ein Zähler, der nur wächst, und `deleted_rev`, die Revision der letzten Löschung (`0`: keine).
- `sessions`, `events`, `session_meta`, `memory_files` und `memory_versions` haben die Spalte `changed_rev`: die Revision, mit der die Zeile zuletzt eingefügt oder geändert wurde.
- Trigger halten beides aktuell. Jedes Einfügen und jede Änderung, die einen Wert wirklich ändert, erhöht `revision` und stempelt die Zeile. Ein Ingest stempelt alle Events und Meta-Records eines Stapels mit einer einzigen Revision; das spart einen zweiten Schreibvorgang je Zeile. Ein Ingest, der eine Session unverändert wieder schreibt, stempelt nichts.
- Seit Schema v18 hat auch `memory_projects` die Spalte `changed_rev`: Ein neuer Mandant des Gedächtnisses erreicht so auch eine Kopie des Archivs.
- Wer löscht, setzt `deleted_rev`. Eine Kopie, deren Stand darunter liegt, muss alles neu laden; total-recall selbst löscht heute keine Events und Sessions.
- Zeilen von vor der Migration haben `changed_rev` `NULL`: unverändert, seit es den Zähler gibt. Die Migration schreibt keine Zeile um.
- Seit Schema v17 ([#561](https://github.com/seletz/total-recall/issues/561)) hat `sessions` zusätzlich `assign_rev`: die Revision, mit der die Session eingefügt wurde oder zuletzt ihre Zuordnung geändert hat, also Mandant oder Projekt (`tenant`, `tenant_source`, `parent_id`, `cwd`, `git_root`, `git_remote_url`). Ein neuer Titel oder ein neues Ende hebt `changed_rev`, nicht `assign_rev`. Dieselben Trigger stempeln beide mit derselben Revision. Die [Revision eines Tages](17-web-api.md#worktime) in `/v1/worktime` liest `assign_rev` statt `changed_rev`. Die Migration setzt `assign_rev` bestehender Sessions auf ihr `changed_rev`.
- Seit Schema v16 zählen auch die Austrittsvermerke `tenant_exits` mit (Spalte `rev`, je Vermerk eine eigene Revision). `archive_meta` hält dazu `tenant_exits_pruned_rev`: die höchste Revision, bis zu der eine Wartung alte Vermerke aufgeräumt hat (`0`: nie). Ein Leser, dessen Durchlauf vor dieser Revision begann, muss von vorn lesen.

`blobs` braucht keinen Zähler: Ein Blob ist über seinen SHA-256 adressiert und ändert sich nie. `sources` und `dirs` zählen nicht mit.

Eine Kopie merkt sich die Revision, bis zu der sie geladen hat, und fragt dann nach allem darüber, zum Beispiel:

```sh
total-recall sql "SELECT key, value FROM archive_meta WHERE key IN ('revision', 'deleted_rev') ORDER BY key"
total-recall sql "SELECT count(DISTINCT session_id) FROM events WHERE changed_rev > 0"
```

In einer Kopie des Demo-Archivs, die gerade von v11 migriert wurde (`revision` 0, alle Zeilen `NULL`), nachdem `reindex --actors` 108 Nachrichten neu eingeordnet hat (siehe [Geänderte Sessions](15-analyse.md#geanderte-sessions)). Ein Archiv, das schon mit v12 angelegt wurde, hat jedes Einfügen gezählt und steht entsprechend höher:

```text
key          value
deleted_rev  0
revision     108

count(DISTINCT session_id)
102
```

## Herkunft im Pool { #herkunft }

Seit Schema v13 ([#432](https://github.com/seletz/total-recall/issues/432)) kann ein Archiv Sessions mehrerer Hosts halten: das zentrale Archiv eines Pools, in das die Hosts mit dem Live-Abgleich liefern (experimentell, [#369](https://github.com/seletz/total-recall/issues/369)).

- `sessions.host`: der Host, von dem die Session kam. Leer (`''`) heißt: auf diesem Rechner eingelesen; dessen Name steht in `archive_meta` unter `host`. Events, Meta-Records und Anhänge gehören über ihre Session zum Host.
- `sources` und `memory_projects` haben die Spalte `host` und sind je Host eindeutig: Auf jedem Host eines Pools heißen die Transkripte und Projektschlüssel gleich. Die Migration baut beide Tabellen um und behält IDs, Lesestände und Cursor.
- `push_state` (auf einem Host): je Ziel der bestätigte Stand des Pushs mit letztem Erfolg, letztem Versuch, letztem Fehler und Zahl der Fehlschläge.
- `pool_hosts` (auf der Zentrale): je Host erstes und letztes Auftauchen, letzte Lieferung, Zahl der Lieferungen und Events, umbenannte IDs, Konflikte und die zuletzt gemessene Uhrenabweichung (`clock_skew_ms`).

Ein lokales Archiv hat nur leere Hosts:

```sh
total-recall sql "SELECT host, count(*) AS sessions FROM sessions GROUP BY host"
```

Im Demo-Archiv:

```text
host  sessions
      955
```

## Projekt-Gedächtnis { #memory }

Die Gedächtnis-Dateien, die eine Harness je Projekt außerhalb der Transkripte führt (Claude Code: `memory/*.md` in jedem Projektverzeichnis), seit Schema v8 ([#192](https://github.com/seletz/total-recall/issues/192)). Sie sind kein Event, stehen nicht in `events_fts` und zählen in keiner Statistik. Lesen über [`memory`](10-befehle.md#memory); die Tabellen sind für SQL da.

| Tabelle | Spalten |
|---|---|
| `memory_projects` | `id`, `host` (seit Schema v13, siehe [Herkunft im Pool](#herkunft)), `harness`, `key` (Projektschlüssel der Harness, bei Claude Code der Verzeichnisname: das Arbeitsverzeichnis mit `-` für jedes Zeichen außer Buchstaben und Ziffern), `cwd` (Arbeitsverzeichnis des Projekts, NULL solange unbekannt; Git-Root über `dirs`), `root` (seit Schema v14: das Verzeichnis, in dem das Gedächtnis liegt, bei Claude Code der projects-Ordner mit aufgelösten symbolischen Links; `''` bis zum ersten Lauf nach der Migration, der den Schlüssel sieht). Eindeutig ist ein Projekt seit Schema v15 je `host`, `harness`, `root` und `key` ([#530](https://github.com/seletz/total-recall/issues/530)): Dasselbe Projekt in den projects-Ordnern zweier Konten sind zwei Zeilen mit eigenen Dateien. Seit Schema v18 ([#589](https://github.com/seletz/total-recall/issues/589)) dazu der [Mandant](20-konfiguration.md#tenant): `tenant`, `tenant_source` (`rule` oder `account`, nie `manual`), `tenant_review` (`ambiguous` oder `no_match`), `tenant_candidates` (JSON-Liste), Bedeutung wie in `sessions`, und `changed_rev` |
| `memory_files` | `id`, `project_id`, `path` (relativ zum Gedächtnis-Verzeichnis), `sha256` (aktueller Inhalt in `blobs`, NULL wenn gelöscht), `size` und `mtime` (Stand auf der Platte beim letzten Lauf, damit nur geänderte Dateien gelesen werden) |
| `memory_versions` | `seq`, `file_id`, `ts` (Änderungszeit der Datei, bei einer Löschung die Zeit des Laufs), `observed_at` (der Lauf, der die Fassung aufnahm), `sha256` (Inhalt in `blobs`, NULL bei einer Löschung), `bytes` |
| `memory_fts` | Volltextindex (FTS5) über den aktuellen Inhalt jeder vorhandenen Datei, `rowid` = `memory_files.id`; getrennt von `events_fts` |

Eine Zeile in `memory_versions` gibt es nur, wenn sich der Inhalt geändert hat oder die Datei verschwunden ist. Der Inhalt ist maskierter Markdown-Text, als Blob (`text/markdown`, zstd) einmal je Inhalt; [`blob HASH`](10-befehle.md#blob) gibt ihn aus. Der Stand zu einem Zeitpunkt ist je Datei die Fassung mit der höchsten `seq` bis dahin:

```sh
total-recall sql "SELECT p.key, f.path, v.ts, v.sha256 FROM memory_versions v JOIN memory_files f ON f.id = v.file_id JOIN memory_projects p ON p.id = f.project_id ORDER BY v.seq DESC LIMIT 20"
```

Die Schema-Version steht in `schema_version` und bei [`status`](10-befehle.md#status). Ein Programm-Update migriert nie von selbst; das macht [`migrate`](10-befehle.md#migrate) nach einem Backup, siehe [Aktualisieren](../how-to/10-installieren.md#aktualisieren).

Eine Fortsetzungskette liest sich über `continued_in`; die Gegenrichtung ist eine Abfrage: `SELECT id FROM sessions WHERE continued_in = 'claude:…'`. Sessions aus der Zeit vor Schema v4 haben die drei neuen Spalten erst nach [`ingest --all --reread`](10-befehle.md#ingest).

## Actor

Der `actor` sagt, wer etwas geschrieben hat:

| actor | Bedeutung |
|---|---|
| `human` | du hast es getippt |
| `agent` | der Agent hat es geschrieben |
| `peer` | ein anderer Agent (andere Session, Subagent) |
| `automation` | Automatik: geplante Prompts, Systemhinweise, Slash-Commands |
| `tool` | Ergebnis eines Tool-Aufrufs |

## Zeiten

Alle Zeiten stehen in **UTC** im Format `2026-10-31T22:21:58.123Z`. Für lokale Zeit nutze `datetime(ts, 'localtime')`. Das rechnet mit der Zeitzone deines Rechners.

Das vollständige Schema steht im [Design](../explanation/design.md#datenmodell).

!!! note "Spalten der Views"
    Die Spaltennamen der Views `exchanges` (`session_id`, `ts`, `request`, `response`, `request_id`, `response_id`, `response_ts`) und `daily_activity` (`day`, `session_id`, `repo`, `human_events`, `agent_events`) sind vorläufig. Maßgeblich ist das Schema in der Datenbank: `total-recall sql "SELECT sql FROM sqlite_master WHERE type = 'view'"`.

