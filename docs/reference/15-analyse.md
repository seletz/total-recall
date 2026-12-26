---
title: Analyse-Tool
icon: lucide/chart-network
---
# Analyse-Tool

`total-recall-analytics` ist ein eigenes Programm neben `total-recall`. Es wertet die Archive eines oder mehrerer Hosts mit [DuckDB](https://duckdb.org/) aus: Es liest die Archive schreibgeschützt, baut daraus eine Analyse-Datenbank (Star-Schema) und beantwortet Fragen über alle Hosts eines Agenten-Pools. Die Archive selbst ändert es nie.

Typischer Ablauf: [`build`](#build) lädt das Archiv in die Analyse-Datenbank (beim ersten Mal ganz, danach nur Neues), [`usage`](#usage) und [`tokens`](#tokens) beantworten die häufigsten Fragen, [`query`](#query) und [`export`](#export) öffnen die [Views](#views-vertrag-v1) für eigene Auswertungen, [`status`](#status) und [`check`](#check) zeigen den Zustand. Installieren: [Installieren, Analyse-Tool](../how-to/10-installieren.md#analyse-tool).

## Aufbau

- **Eigenes Binary.** DuckDB kommt über den Go-Treiber [`github.com/duckdb/duckdb-go/v2`](https://github.com/duckdb/duckdb-go) (DuckDB v2.0.1), der eine C++-Bibliothek einbindet und deshalb cgo braucht. `total-recall` bleibt statisch und cgo-frei; das Analyse-Tool ist ein eigenes Go-Modul im Verzeichnis `analytics/` des Repos und hat eigene Build- und Release-Regeln (siehe [Release-Assets](50-release.md#analyse-tool)).
- **Archive über die SQLite-Erweiterung.** DuckDB liest SQLite-Dateien über seine Erweiterung `sqlite_scanner` und hängt jedes Archiv mit `ATTACH … (TYPE sqlite, READ_ONLY)` an. Schreiben in ein angehängtes Archiv lehnt DuckDB ab.
- **Erweiterungen eingebaut, nichts wird nachgeladen.** `sqlite_scanner` gehört nicht zur fertigen DuckDB-Bibliothek; DuckDB würde sie sonst beim ersten Gebrauch von `extensions.duckdb.org` laden. Das Analyse-Tool linkt stattdessen ein DuckDB, das beim Bauen aus dem Quellcode entsteht (`scripts/analytics-duckdb.sh`), mit `sqlite_scanner`, `parquet`, `json`, `icu` (Zeitzonen) und `core_functions` fest eingebaut. Version und Commit stehen in `analytics/duckdb/duckdb.lock`, die Erweiterungen samt Commit von `sqlite_scanner` in `analytics/duckdb/extensions.cmake`. Dieses DuckDB kann zur Laufzeit keine Erweiterung laden oder installieren: `LOAD` und `INSTALL` enden mit `Permission Error: … this build does not link the loadable_extensions library`. Es gibt also keinen Download, keine Erweiterungsdatei auf der Platte und kein `dlopen`; ein `~/.duckdb` einer DuckDB-CLI spielt keine Rolle. Zusätzlich ist automatisches Installieren und Laden abgeschaltet.
- **Plattformen:** macOS arm64 und amd64 (signiert und notarisiert, Hardened Runtime ohne Ausnahmen), Linux amd64 (gegen glibc und libstdc++ von Debian 12 gelinkt; Alpine/musl geht nicht).
- **Ausgabe** wie bei `total-recall`: `--json` gibt ein eingerücktes Dokument mit allen dokumentierten Schlüsseln aus, ein Fehler im JSON-Modus ist ein Objekt `{"error":{"kind":"…","message":"…"}}` auf stdout, die Meldung steht zusätzlich auf stderr, Exit-Code 1. `kind` ist `usage` (Flags, Argumente), `db` (Datenbank oder Archiv nicht zu öffnen), `sql` (DuckDB lehnt eine Abfrage ab) oder `internal`. Siehe [Ausgabevertrag](../explanation/design.md#ausgabevertrag-der-lesebefehle).
- **Pool:** Die Archive mehrerer Hosts kommen über ein gemeinsames Pool-Verzeichnis, in das `total-recall backup` mit [`[backup] pool_dir`](20-konfiguration.md#pool_dir) die neueste Kopie je Host legt ([Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md)). `total-recall pool` prüft es, [`build --pool`](#pool) lädt es.

## Befehle

Alle Befehle außer `version` und `views` lesen die Konfiguration von `total-recall` (`~/.config/total-recall/config.toml` oder `TOTAL_RECALL_CONFIG`): das Archiv (`db`), die Zeitzone (`timezone`), die [Projekt-Definitionen](../how-to/67-projekte-definieren.md) und die Namen der Logins. So heißen Projekte und Konten hier wie in `total-recall stats`. Globale Optionen:

| Option | Bedeutung |
|---|---|
| `--config PATH` | Konfigurationsdatei von total-recall |
| `--archive PATH` | Archiv statt `db` der Konfiguration |
| `--db PATH` | Analyse-Datenbank; Standard: `analytics.duckdb` neben dem Archiv |
| `--tz ZONE` | primäre Zeitzone statt `timezone` der Konfiguration |
| `--version`, `-v` | Version ausgeben und beenden, wie [`version`](#version) |

Die Beispiele laufen auf dem Demo-Archiv (Benutzer `mara`, Zone Europe/Berlin). Im Demo-Archiv haben nur die vier Sessions von OpenCode und die vier von Cowork Token-Angaben; die Token-Spalten sind sonst 0. Die Beispiele zum [Pool](#pool) laufen auf dem Demo-Pool, dessen zwei Hosts Tokens und Modelle haben.

### build

```
total-recall-analytics build [--host NAME] [--source NAME] [--full] [--extra-tz ZONE]... [--json]
total-recall-analytics build --pool [--pool-dir DIR] [--cache DIR] [--full] [--extra-tz ZONE]... [--json]
```

Lädt das Archiv in die Analyse-Datenbank (legt sie beim ersten Mal an). Geladen werden alle Sessions mit Events über dem Wasserstand der Quelle und alle Sessions, die sich im Archiv seit dem letzten Lauf geändert haben (ab Schema v12, siehe [Geänderte Sessions](#geanderte-sessions)), mit `--full` alle Events der Quelle neu. Danach rechnet der Lauf die Arbeitszeit über alle Quellen neu ([worktime](#worktime)). Ein Lauf ist eine Transaktion: Der Vertrag der Views und alle Datentests müssen bestehen, sonst bleibt die Datenbank, wie sie war. Was dabei passiert: [Analyse-Schema](../explanation/analyse-schema.md#laden).

| Option | Bedeutung |
|---|---|
| `--host NAME` | Host, zu dem das Archiv gehört; Standard: der Host, den das Archiv gespeichert hat ([`host`](20-konfiguration.md#host), ab Schema v11), sonst der kurze Name dieses Rechners. Ein zentrales Archiv des Live-Abgleichs (experimentell) behält je Session den Host, von dem sie kam; dieser gilt dann nur für Sessions, die es selbst eingelesen hat |
| `--source NAME` | Name der Quelle für den Wasserstand; Standard: der Host |
| `--full` | alle Events der Quelle neu laden statt nur der neuen |
| `--extra-tz ZONE` | weitere Zone für `analytics_time_slot_v1` (mehrfach) |
| `--pool` | alle Hosts des Pool-Verzeichnisses laden statt eines Archivs (siehe [Pool](#pool)) |
| `--pool-dir DIR` | Pool-Verzeichnis statt [`[backup] pool_dir`](20-konfiguration.md#pool_dir); schließt `--pool` ein |
| `--cache DIR` | wohin `--pool` die Backups entpackt; Standard `<Cache-Verzeichnis des Benutzers>/total-recall/pool` |
| `--json` | Ausgabe als JSON |

```console
$ total-recall-analytics build --host host-a
/home/mara/.local/share/total-recall/analytics.duckdb: batch 1 (full) from host-a (host host-a), seq 0..22054: 22054 events in 955 sessions (0 without human or agent events), 40 models, 9 tests passed, 1.557s
```

Ein vollständiger Lauf (der erste, oder mit `--full`) nennt alle geladenen Events und Sessions. Ein inkrementeller Lauf nennt die neuen Events und die Sessions, die er dafür neu lädt (siehe [Neu geladene Sessions](#neu-geladene-sessions)). Der zweite Lauf findet nichts Neues:

```console
$ total-recall-analytics build --host host-a --json
{
  "analytics_db": "/home/mara/.local/share/total-recall/analytics.duckdb",
  "source": "host-a",
  "host": "host-a",
  "archive": "/home/mara/.local/share/total-recall/archive.db",
  "archive_id": "de00000000000000000000000000a001",
  "replaced": [],
  "unknown_values": [],
  "tz": "Europe/Berlin",
  "batch_id": 2,
  "mode": "incremental",
  "seq_from": 22054,
  "seq_to": 22054,
  "events": 0,
  "sessions": 0,
  "new_events": 0,
  "sessions_acted": 0,
  "archive_sessions_without_events": 0,
  "full_reason": "",
  "rev_from": 2898,
  "rev_to": 2898,
  "changed_sessions": 0,
  "models": 40,
  "tests": 9,
  "elapsed_ms": 194
}
```

JSON-Schlüssel: `analytics_db`, `source`, `host`, `archive`, `archive_id` (die ID des Archivs, `null` vor Schema v11), `replaced` (Quellen, die dasselbe Archiv unter einem früheren Host-Namen geladen hatten und ersetzt wurden), `unknown_values` (siehe [unten](#unbekannte-werte)), `tz`, `batch_id`, `mode` (`full` oder `incremental`), `seq_from` und `seq_to` (geladen wurden Sessions mit Events in `seq_from` < seq ≤ `seq_to`), `events` und `sessions` (alle Events der berührten Sessions), `new_events` (die Events darunter mit `seq` > `seq_from`, bei einem vollständigen Lauf gleich `events`), `sessions_acted` (die Sessions darunter mit einem human- oder agent-Event, siehe [Sessions zählen](#sessions-zahlen)), `archive_sessions_without_events` (Sessions des Archivs ganz ohne Event, nicht geladen), `full_reason` (warum ein Lauf ohne `--full` trotzdem alles geladen hat, sonst leer), `rev_from` und `rev_to` (die Revisionen des Archivs, zwischen denen der Lauf Änderungen übernommen hat; beide 0 für ein Archiv vor Schema v12), `changed_sessions` (Sessions, die er nur wegen geänderter Zeilen neu geladen hat), `models`, `tests`, `elapsed_ms`.
#### Neu geladene Sessions { #neu-geladene-sessions }

Ein inkrementeller Lauf lädt jede *berührte* Session ganz neu, also jede Session mit einem Event über dem Wasserstand, nicht nur ihre neuen Events. Das ist gewollt:

- Session-Attribute (aufgelöster Git-Root und damit das Projekt, ein nachgetragener Login, eine später archivierte Eltern-Session) stehen an jedem Event. Ändern sie sich, müssen sie alle Events der Session erreichen.
- Jedes Event ersetzt seine Zeile über seinen Schlüssel, auch dasselbe Event von einem zweiten Host. Ein Lauf lässt sich so wiederholen, und nichts zählt doppelt.
- Kennzahlen je Session (Events je Akteur, Beginn, Ende) entstehen aus allen ihren Events.

Die Arbeit eines Laufs richtet sich deshalb nach der Größe der berührten Sessions, nicht nach der Zahl der neuen Events: Zwölf neue Events in drei langen Sessions laden diese drei Sessions ganz. Ausgabe gegen eine Kopie des Demo-Archivs, deren drei größte Sessions um je vier Events gewachsen sind:

```console
$ total-recall-analytics build --host host-a
/home/mara/.local/share/total-recall/analytics.duckdb: batch 1 (full) from host-a (host host-a), seq 0..22054: 22042 events in 955 sessions (0 without human or agent events), 40 models, 9 tests passed, 356ms

$ total-recall-analytics build --host host-a
/home/mara/.local/share/total-recall/analytics.duckdb: batch 2 (incremental) from host-a (host host-a), seq 22054..22066: 12 new events, 3 sessions reloaded (300 events, 0 without human or agent events), 40 models, 9 tests passed, 187ms
```

In `--json` steht das als `"new_events": 12`, `"sessions": 3` und `"events": 300`. Danach stehen 22 054 Events in `analytics_events_v1`, so viele wie im Archiv. Mehr dazu unter [Analyse-Schema, Laden](../explanation/analyse-schema.md#laden).

#### Geänderte Sessions { #geanderte-sessions }

Manches ändert Events oder Sessions, die schon im Archiv stehen, ohne ein neues Event: [`total-recall reindex --actors`](10-befehle.md#reindex) ordnet Nachrichten anderen Akteuren zu, `ingest --regit` trägt Git-Root und Remote nach. Ab Schema v12 zählt das Archiv solche Änderungen mit ([Änderungszähler](40-schema.md#changed_rev)), und `build` lädt die betroffenen Sessions beim nächsten Lauf neu, ohne `--full`. Dazu gehören auch die Subagenten einer geänderten Session, weil sie Projekt und Login von ihr übernehmen. Eine eigene Zeile nennt die Zahl und die Revisionen des Archivs.

Ausgabe gegen eine Kopie des Demo-Archivs, nachdem eine Regel in [`automation_prefixes`](20-konfiguration.md#harnessclaudeactors) 108 Nachrichten `Mach weiter.` als Automation erkannt hat:

```console
$ total-recall reindex --actors
reindex --actors: 3303 user messages, 108 changed (human -> automation: 108), 108 input kinds cleared (47ms)

$ total-recall-analytics status
/home/mara/.local/share/total-recall/analytics.duckdb: 15.3 MiB, 11 views, zone Europe/Berlin

SOURCE  HOST    EVENTS  SESSIONS  LAST SEQ  BACKLOG  CHANGED  LAST BATCH                          ARCHIVE
host-a  host-a  22054   955       22054     0        102      2 incremental 2026-12-01T10:59:16Z  /home/mara/.local/share/total-recall/archive.db

$ total-recall-analytics build
/home/mara/.local/share/total-recall/analytics.duckdb: batch 3 (incremental) from host-a (host host-a), seq 22054..22054: 0 new events, 102 sessions reloaded (3254 events, 0 without human or agent events), 40 models, 9 tests passed, 287ms
  archive changes: 102 sessions reloaded for changed rows (revision 2898..3006)
```

Wann `build` trotzdem alles lädt, steht in einer Zeile `full load:` und in `full_reason`:

| Grund | Wann |
|---|---|
| `first build with change tracking` | der erste Lauf, nachdem das Archiv auf Schema v12 migriert wurde, oder der erste Lauf eines älteren `total-recall-analytics` auf dieser Datenbank: Was sich vorher geändert hat, weiß niemand. Einmalig. |
| `rows deleted from the archive` | im Archiv wurden Events oder Sessions gelöscht |
| `archive revision went back (…)` | das Archiv hat eine kleinere Revision als beim letzten Lauf, etwa eine ältere Kopie aus einem Backup |

Ein Archiv vor Schema v12 lädt weiter nur nach dem Wasserstand; Änderungen daran sieht erst `build --full`.

#### Sessions zählen { #sessions-zahlen }

`build` und `usage` zählen Sessions verschieden, beide mit Absicht:

- **`build`** nennt alle Sessions, die er lädt: jede mit mindestens einem Event mit Zeitstempel. In Klammern steht, wie viele davon kein human- und kein agent-Event haben, etwa eine Session, in der nur ein geplanter Prompt oder ein Hinweis der Harness steht und niemand geantwortet hat. Diese Sessions stehen mit ihren Events in den Fakten und in `analytics_sessions_v1`.
- **`usage`** und die TUI zählen wie [`total-recall stats`](10-befehle.md#stats) nur Sessions mit einem human- oder agent-Event. Das sind `sessions` minus die Zahl in der Klammer.
- Sessions des Archivs **ganz ohne Event** lädt `build` nicht; er nennt sie in einer eigenen Zeile, bei jedem Lauf für das ganze Archiv.

Ausgabe gegen eine Kopie des Demo-Archivs, in der eine Session nur Automation-Events hat und zwei Sessions keine Events:

```console
$ total-recall-analytics build --host host-a
/home/mara/.local/share/total-recall/analytics.duckdb: batch 1 (full) from host-a (host host-a), seq 0..22054: 22048 events in 953 sessions (1 without human or agent events), 40 models, 9 tests passed, 354ms
  archive: 2 sessions without events, not loaded

$ total-recall-analytics usage --by host
TOTAL  HOST    SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  host-a       952   3123  11022        7692     225635        3887

not in these sums, sessions with agent events but no tokens per event:
  claude: 933 sessions
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)

$ total-recall-analytics query "SELECT count(*) AS sessions, count(*) FILTER (WHERE human_events + agent_events = 0) AS without_human_or_agent FROM analytics_sessions_v1"
sessions  without_human_or_agent
953       1
```

`total-recall stats --json` auf derselben Kopie meldet `"sessions": 952`, wie `usage`. In `--json` stehen die Zahlen in `sessions`, `sessions_acted` und `archive_sessions_without_events`.

In der [TUI](#tui) zählt `show` → `sessions` wie `usage` (Zeile `all` der Tabelle, für den gezeigten Zeitraum). Die Sessions ohne human- oder agent-Event erscheinen dort nicht; `build` hat in der TUI kein Gegenstück, seine Zahlen stehen nur in seiner Ausgabe und, für die geladenen Sessions, in `analytics_sessions_v1` (Abfrage oben).

#### Unbekannte Werte { #unbekannte-werte }

Die Spalten `kind`, `actor` und `input_kind` der Events haben einen festen Wertebereich ([Schema](40-schema.md)). Ein Wert außerhalb davon, etwa aus einer neueren Version von `total-recall`, bricht den Lauf nicht ab: Die Events werden mit dem Wert `unknown` geladen und zählen in allen Summen mit, und `build` warnt je Spalte und Wert, einmal für die neuen Events eines Laufs. Ausgabe gegen eine Kopie des Demo-Archivs, in der drei Events den erfundenen `kind` `checkpoint` tragen:

```console
$ total-recall-analytics build --host host-a
/home/mara/.local/share/total-recall/analytics.duckdb: batch 1 (full) from host-a (host host-a), seq 0..22054: 22054 events in 955 sessions (0 without human or agent events), 40 models, 9 tests passed, 358ms
  warning: 3 events with kind "checkpoint", loaded as unknown
```

In `--json` steht dasselbe in `unknown_values`: `[{"column": "kind", "value": "checkpoint", "events": 3}]`. In den Views erscheinen diese Events mit `kind = 'unknown'`. Schlägt dagegen ein Datentest fehl, nennt die Meldung die ersten verletzenden Zeilen, etwa `data tests failed: accepted_values: 1 rows (col=kind value=…)`; die Datenbank bleibt dann, wie sie war, und die übrigen Befehle sagen `run build first`, solange noch kein Lauf gelungen ist.

#### Pool { #pool }

Mit `--pool` kommen die Archive aus dem Pool-Verzeichnis ([Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md)): je Host die neueste Kopie, einmal in den Cache entpackt und schreibgeschützt eingehängt. Jedes Archiv wird eine eigene Quelle unter dem Host, den es selbst gespeichert hat. Jedes Archiv zählt genau einmal:

- Ein Archiv ohne Kennung (Schema vor v11) wird übersprungen, mit dem Hinweis, auf diesem Host zu migrieren.
- Von mehreren Kopien desselben Archivs (gleiche ID, etwa der alte Ordner eines umbenannten Hosts) zählt nur die neueste.
- Zwei verschiedene Archive, die denselben Host nennen, werden beide übersprungen: Ihre Sessions ließen sich nach Host nicht trennen. Abhilfe: [`host`](20-konfiguration.md#host) auf einem der Rechner setzen.
- Lädt ein Archiv, das schon unter einem anderen Namen geladen war (umbenannter Host), ersetzt es diese Quelle (`replaced`), statt doppelt zu zählen. Ein neues Archiv unter einem bekannten Host-Namen (neu aufgesetzter Rechner) wird ganz geladen.

Der Pool ist die Summe der Hosts: Je Host sind Sessions, Events und Tokens dieselben wie in `total-recall stats --json` auf dem Archiv des Hosts, über den Pool dieselben wie auf einem Archiv mit allen Sessions. Die Arbeitszeit rechnet über alle Hosts zusammen, weil eine Lücke der Person gehört und nicht dem Rechner; ein Test prüft beides gegen den Demo-Pool.

Gegen den Demo-Pool (zwei Hosts, siehe [Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md)):

```console
$ total-recall-analytics build --pool
/home/mara/.local/share/total-recall/analytics.duckdb: pool /srv/pool/total-recall, 2 archives
  batch 1 (full) from host-a (host host-a), seq 0..15142: 15142 events in 654 sessions (0 without human or agent events), 40 models, 9 tests passed, 1.399s
  batch 2 (full) from host-b (host host-b), seq 0..6912: 6912 events in 301 sessions (0 without human or agent events), 40 models, 9 tests passed, 468ms
```

Der zweite Lauf mit `--json` (gekürzt auf den ersten Host):

```console
$ total-recall-analytics build --pool --json
{
  "analytics_db": "/home/mara/.local/share/total-recall/analytics.duckdb",
  "pool": "/srv/pool/total-recall",
  "cache": "/home/mara/.cache/total-recall/pool",
  "builds": [
    {
      "analytics_db": "/home/mara/.local/share/total-recall/analytics.duckdb",
      "source": "host-a",
      "host": "host-a",
      "archive": "/home/mara/.cache/total-recall/pool/host-a/archive-2026-11-28.db",
      "archive_id": "de00000000000000000000000000b00a",
      "replaced": [],
      …
    },
    …
  ],
  "skipped": []
}
```

JSON: `analytics_db`, `pool`, `cache`, `builds` (je Archiv ein Objekt wie bei `build --json`) und `skipped` (je übersprungener Kopie `host` = Ordner, `backup` und `reason`).

Die Auswertungen trennen nach Host mit `--by host`:

```console
$ total-recall-analytics usage --by host
TOTAL  HOST    SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  host-a       654   2087   7569        5333   99391648     1236020
total  host-b       301   1039   3457        2360   45018319      563130

not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)

$ total-recall-analytics tokens --by host
TOTAL  HOST    EVENTS     INPUT  FRESH  CACHE READ  CACHE WRITE  UNSPLIT   OUTPUT
total  host-a    7541  99391648  27908    91542289      7821451        0  1236020
total  host-b    3442  45018319  10326    41321787      3686206        0   563130

not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)

$ total-recall-analytics worktime --by host
TOTAL  HOST    DAYS   HOURS
total  host-a   122  301:05
total  host-b    94  141:16
```

Liegt dasselbe Backup ein zweites Mal im Pool, hier im Ordner `host-c`, zählt es nicht doppelt:

```console
$ total-recall-analytics build --pool
/home/mara/.local/share/total-recall/analytics.duckdb: pool /srv/pool/total-recall, 2 archives
  batch 5 (incremental) from host-a (host host-a), seq 15142..15142: 0 new events, 0 sessions reloaded (0 events, 0 without human or agent events), 40 models, 9 tests passed, 955ms
  batch 6 (incremental) from host-b (host host-b), seq 6912..6912: 0 new events, 0 sessions reloaded (0 events, 0 without human or agent events), 40 models, 9 tests passed, 345ms
skipped host-c: another copy of the archive of host-b, an older or equally new one
```

**Leistung.** Gemessen mit `mise run analytics:pool-bench` ([`scripts/analytics-pool-bench.sh`](https://github.com/seletz/total-recall/blob/develop/scripts/analytics-pool-bench.sh)) auf einem Apple M3 Max: der Demo-Pool (zwei Hosts) und derselbe Pool mit 10- und 100-mal so vielen Sessions und Events (kopiert, ohne Rohzeilen). Die Kopien im Pool schreibt das echte `total-recall backup`; das Skript prüft, dass die Analyse-Datenbank so viele Events hat wie die Archive.

| Pool | Events | Pool-Verzeichnis | Analyse-Datenbank | `build --pool` (alles) | `build --pool` (nichts Neues) | `usage --by host --period month` | `tokens --by model` | `worktime` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Demo | 22 000 | 2,7 MiB | 15 MiB | 1,2 s | 0,4 s | 51 ms | 48 ms | 43 ms |
| × 10 | 220 000 | 8,3 MiB | 27 MiB | 2,4 s | 1,1 s | 79 ms | 59 ms | 47 ms |
| × 100 | 2 200 000 | 62 MiB | 227 MiB | 13,1 s | 5,5 s | 113 ms | 72 ms | 45 ms |

Ein Lauf ohne neue Events kostet vor allem die Marts und die Arbeitszeit, die jeder Lauf je Host neu berechnet; die Abfragen bleiben auch bei 2,2 Millionen Events unter einer Fünftelsekunde.

### status

```
total-recall-analytics status [--json]
```

Zeigt die Analyse-Datenbank (Größe, Views, Zonen) und je Quelle Host, geladene Events und Sessions, Wasserstand, Rückstand (Events des Archivs über dem Wasserstand, die der nächste `build` lädt; `?`, wenn das Archiv nicht da ist), die Sessions, die der nächste `build` wegen Änderungen im Archiv neu lädt (CHANGED, siehe [Geänderte Sessions](#geanderte-sessions); `?` für ein Archiv vor Schema v12 oder wenn der nächste Lauf ohnehin alles lädt), den letzten Lauf und das Archiv. Bei einer Quelle aus dem [Pool](#pool) steht in `BACKLOG` `new copy`, wenn im Pool-Verzeichnis (`pool_dir` der Konfiguration) für ihren Host ein neueres Backup liegt als das, das der letzte `build --pool` entpackt hat; eine Zeile unter der Tabelle nennt es. `status` vergleicht dafür nur Name, Größe und Zeit der Kopien und entpackt nichts.

```console
$ total-recall-analytics status
/home/mara/.local/share/total-recall/analytics.duckdb: 15.3 MiB, 11 views, zone Europe/Berlin

SOURCE  HOST    EVENTS  SESSIONS  LAST SEQ  BACKLOG  CHANGED  LAST BATCH                          ARCHIVE
host-a  host-a  22054   955       22054     0        0        2 incremental 2026-11-27T23:58:39Z  /home/mara/.local/share/total-recall/archive.db
```

JSON: `analytics_db`, `size_bytes`, `tz`, `zones`, `views`, `sources` mit je `source`, `host`, `archive`, `archive_id` (`null` ohne Kennung), `archive_found`, `last_seq`, `backlog`, `archive_rev` (die Revision des Archivs beim letzten Lauf, `null` ohne), `changed_sessions` (`null` wie `?` oben), `newer_copy` (das neuere Backup im Pool, sonst `null`; `backlog` und `changed_sessions` gelten dann für die entpackte ältere Kopie), `events`, `sessions` und `last_batch` (`batch_id`, `mode`, `started_at`, `finished_at` in UTC, `seq_from`, `seq_to`, `events`, `sessions`).

In der [TUI](#tui) steht dasselbe, über alle Quellen summiert, in der Kopfzeile, mit `B build` zum Starten.

### check

```
total-recall-analytics check [--json]
```

Prüft den Vertrag der Views und führt die Datentests aus, ohne etwas zu laden. Exit-Code 1, wenn etwas fehlschlägt, für CI und Cron. Bei einer Abweichung vom Vertrag listet die Ausgabe die betroffenen Zeilen (`-` erwartet, `+` gefunden).

```console
$ total-recall-analytics check
contract                    ok
accepted_values             ok
bridge_coverage             ok
marts_sum_equals_facts      ok
not_null_keys               ok
relationships_fact_event    ok
relationships_fact_session  ok
tokens_split                ok
unique_keys                 ok
worktime_slices_sum         ok
```

JSON: `analytics_db`, `ok`, `contract_ok`, `contract_diff` (Liste), `tests` mit je `name` und `failures` (Zahl der verletzenden Zeilen).

### views

```
total-recall-analytics views [VIEW...] [--json]
```

Listet die veröffentlichten Views mit Spalten und Typen aus dem Vertrag, ohne Datenbank. Die vollständige Liste steht unter [Views](#views-vertrag-v1).

```console
$ total-recall-analytics views analytics_daily_v1
analytics_daily_v1
  day_local            DATE
  host                 VARCHAR
  project              VARCHAR
  sessions             BIGINT
  human_prompts        BIGINT
  agent_events         BIGINT
  tool_calls           BIGINT
  tokens_in            BIGINT
  tokens_out           BIGINT
```

JSON: eine Liste mit je `view` und `columns` (`name`, `type`).

### query

```
total-recall-analytics query SQL [--format table|json|jsonl|csv] [--json]
```

Führt eine SQL-Abfrage auf der Analyse-Datenbank aus. Die Datenbank ist dabei nur lesbar geöffnet, ohne Zugriff auf Dateien (kein `ATTACH`, kein `read_csv`) und mit gesperrter Konfiguration; Schnittstelle sind die Views `analytics_*_v1`. `-` liest die Abfrage von stdin. Formate wie bei `total-recall sql`: JSON behält Zahlen als Zahlen, ein Datum als `YYYY-MM-DD`, Zeitpunkte als RFC 3339 in UTC, NULL als `null`.

```console
$ total-recall-analytics query "SELECT project, sum(calls) AS calls FROM analytics_tool_month_v1 WHERE month = '2026-10' GROUP BY project ORDER BY calls DESC"
project      calls
kompass      825
wetterwarte  425
fahrtenbuch  138
~/notizen    38
dotfiles     13
/claude.ai   1
```

```console
$ total-recall-analytics query --format csv "SELECT iso_weekday, sum(human_events) AS human, sum(agent_events) AS agent FROM analytics_weekhour_v1 GROUP BY iso_weekday ORDER BY iso_weekday"
iso_weekday,human,agent
1,613,2265
2,673,2450
3,631,2194
4,581,1917
5,537,1853
6,76,271
7,15,76
```

Eine schreibende Abfrage ist ein Fehler der Art `sql`:

```console
$ total-recall-analytics query --json "CREATE TABLE x AS SELECT 1"
total-recall-analytics: Invalid Input Error: Cannot execute statement of type "EXECUTE" on database "analytics" which is attached in read-only mode!
{"error":{"kind":"sql","message":"Invalid Input Error: Cannot execute statement of type \"EXECUTE\" on database \"analytics\" which is attached in read-only mode!"}}
```

### export

```
total-recall-analytics export --out DIR [--format parquet|csv] [VIEW...] [--json]
```

Schreibt Views als Dateien `DIR/<view>.parquet` (Standard) oder `.csv`, für Notebooks und BI-Werkzeuge; ohne `VIEW` alle. Vorhandene Dateien werden ersetzt.

```console
$ total-recall-analytics export --out /home/mara/analyse
VIEW                        ROWS   FILE
analytics_daily_v1          314    /home/mara/analyse/analytics_daily_v1.parquet
analytics_events_v1         22054  /home/mara/analyse/analytics_events_v1.parquet
analytics_project_week_v1   104    /home/mara/analyse/analytics_project_week_v1.parquet
analytics_session_month_v1  32     /home/mara/analyse/analytics_session_month_v1.parquet
analytics_sessions_v1       955    /home/mara/analyse/analytics_sessions_v1.parquet
analytics_time_slot_v1      17338  /home/mara/analyse/analytics_time_slot_v1.parquet
analytics_tokens_day_v1     6      /home/mara/analyse/analytics_tokens_day_v1.parquet
analytics_tool_month_v1     121    /home/mara/analyse/analytics_tool_month_v1.parquet
analytics_weekhour_v1       98     /home/mara/analyse/analytics_weekhour_v1.parquet
analytics_worktime_day_v1   307    /home/mara/analyse/analytics_worktime_day_v1.parquet
analytics_worktime_v1       754    /home/mara/analyse/analytics_worktime_v1.parquet
```

JSON: eine Liste mit je `view`, `path` und `rows`.

### usage

```
total-recall-analytics usage [--by GRUPPE] [--period day|week|month|total] [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--host HOST]... [--json]
```

Nutzung über die Zeit: Sessions, eigene Prompts (`human`), Agent-Events, Tool-Aufrufe und Tokens, gruppiert nach `--by` (`project` als Standard, `host`, `model`, `family`, `tool`, `account`, `repo`, `harness` oder `none`) und `--period` (lokale Tage, ISO-Wochen `2026-W42`, Monate oder `total`, Standard) in der primären Zone. `sessions` zählt die Sessions mit einem human- oder agent-Event in der Gruppe, wie `stats`. `--since` und `--until` begrenzen auf lokale Tage. Summe gleich Teile: Gesamt und je Tag stimmen mit `total-recall stats --json` überein, und jede Gruppierung summiert sich zum Gesamt (Test).

**Nach Modell, Familie oder Tool** (`--by model`, `family`, `tool`) teilt `usage` nach dem, was benutzt wurde. Eine Session, die zwei Modelle nutzt, zählt in beiden Zeilen: Die Sessions der Zeilen ergeben zusammen mehr als das Gesamt (`--by none`). Events ohne Wert in dieser Spalte stehen in der Zeile `-`, vor allem die Eingaben des Menschen (sie haben weder Modell noch Tool). Die übrigen Spalten summieren sich zum Gesamt. Gegen den Demo-Pool:

```console
$ total-recall-analytics usage --by model
TOTAL  MODEL              SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  -                       755   3126      2           1          0           0
total  claude-sonnet-4-5         7      0     20           9     136600        2540
total  demo-large-4            425      0   5940        4138   80831113      972957
total  demo-large-5            319      0   4445        3136   60944216      727910
total  demo-small-4            196      0    593         397    2498038       95743
total  glm-5                     3      0     12           5          0           0
total  mistral-large-4-0         3      0     11           6          0           0
total  qwen3-coder               1      0      3           1          0           0

not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)

$ total-recall-analytics usage --by none
TOTAL  SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total       955   3126  11026        7693  144409967     1799150

not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)
```

Die Sessions der Zeilen ergeben 1709, insgesamt sind es 955; `HUMAN`, `AGENT`, `TOOL CALLS` und die Tokens ergeben das Gesamt. In der TUI gilt dasselbe für `sessions` nach `model` oder `tool`: Die Zeile `all` der Tabelle ist das Gesamt, nicht die Summe der Zeilen.

`--host HOST` (mehrfach) beschränkt `usage`, `tokens` und `worktime` auf diese Hosts; im Pool zum Beispiel host-b allein:

```console
$ total-recall-analytics usage --by project --host host-b
TOTAL  PROJECT      SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  kompass            27    106    358         249    4850364       58899
total  wetterwarte       274    933   3099        2111   40167955      504231

not in these sums, sessions with agent events but no tokens per event:
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
```

```console
$ total-recall-analytics usage --by project
TOTAL  PROJECT                  SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  /claude.ai                      1      1      2           1          0           0
total  /claude.ai/Reiseplanung         1      1      1           0          0           0
total  dotfiles                       61    209    773         554          0           0
total  fahrtenbuch                   124    399   1398         968     177197        3218
total  kompass                       417   1339   4883        3450          0           0
total  wetterwarte                   274    933   3099        2111          0           0
total  ~/notizen                      77    244    870         609      48438         669

not in these sums, sessions with agent events but no tokens per event:
  claude: 936 sessions
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)
```

```console
$ total-recall-analytics usage --by none --period month --since 2026-09-01
MONTH    SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
2026-09       177    592   2145        1517          0           0
2026-10       187    597   2077        1440     136600        2540

not in these sums, sessions with agent events but no tokens per event:
  claude: 353 sessions
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
```

```console
$ total-recall-analytics usage --by project --period week --since 2026-10-12 --until 2026-10-18 --json
[
  {
    "period": "2026-W42",
    "key": "dotfiles",
    "sessions": 1,
    "human": 3,
    "agent": 4,
    "tool_calls": 1,
    "tokens_in": 0,
    "tokens_out": 0
  },
  {
    "period": "2026-W42",
    "key": "fahrtenbuch",
    "sessions": 2,
    "human": 8,
    "agent": 32,
    "tool_calls": 24,
    "tokens_in": 0,
    "tokens_out": 0
  },
  {
    "period": "2026-W42",
    "key": "kompass",
    "sessions": 11,
    "human": 38,
    "agent": 114,
    "tool_calls": 74,
    "tokens_in": 0,
    "tokens_out": 0
  },
  {
    "period": "2026-W42",
    "key": "wetterwarte",
    "sessions": 26,
    "human": 75,
    "agent": 338,
    "tool_calls": 254,
    "tokens_in": 0,
    "tokens_out": 0
  },
  {
    "period": "2026-W42",
    "key": "~/notizen",
    "sessions": 1,
    "human": 4,
    "agent": 13,
    "tool_calls": 9,
    "tokens_in": 0,
    "tokens_out": 0
  }
]
```

JSON: eine Liste mit je `period`, `key` (`null` ohne Wert, etwa ein Event ohne Modell, und bei `--by none`), `sessions`, `human`, `agent`, `tool_calls`, `tokens_in`, `tokens_out`.

### tokens

```
total-recall-analytics tokens [--by GRUPPE] [--period …] [--since …] [--until …] [--json]
```

Events mit Token-Angaben und ihre Tokens, gruppiert wie bei `usage` (Standard `--by model`): Input mit seiner Aufteilung (frisch, Cache-Lesen, Cache-Schreiben, ohne Aufteilung; die vier ergeben zusammen den Input) und Output, mit denselben Schlüsseln wie `tokens` in `total-recall stats --json` und denselben Zahlen je Modell (Test). Auf dem Demo-Archiv haben nur die vier Sessions von OpenCode Token-Angaben, die Liste hat deshalb eine Zeile, und der Hinweis darunter nennt die übrigen Sessions (siehe [Sessions ohne Tokens je Event](#ohne-tokens)):

```console
$ total-recall-analytics tokens --by model
TOTAL  MODEL              EVENTS   INPUT  FRESH  CACHE READ  CACHE WRITE  UNSPLIT  OUTPUT
total  claude-sonnet-4-5       5  136600   5300      123600         7700        0    2540
total  demo-large-4            7   85017     21       48233        36763        0    1185
total  demo-small-4            1    4018      3           0         4015        0     162

not in these sums, sessions with agent events but no tokens per event:
  claude: 936 sessions
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)
```

JSON: eine Liste mit je `period`, `key`, `events`, `input`, `fresh`, `cache_read`, `cache_write`, `unsplit`, `output`.

#### Sessions ohne Tokens je Event { #ohne-tokens }

[Crush](../how-to/25-crush-anbinden.md#kosten-und-tokens) und [Vibe](../how-to/29-vibe-anbinden.md#tokens) speichern keine Tokens je Nachricht. Ihre Sessions zählen in `usage` bei Sessions, Events und Tool-Aufrufen mit, fehlen aber in jeder Token-Summe. Deshalb nennen `usage` und `tokens` nach der Tabelle je Harness die Sessions im Zeitraum (und auf den Hosts von `--host`), die Agenten-Events, aber kein einziges Event mit Tokens haben; im Demo-Pool:

```console
not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)
```

Mit `--json` steht der Hinweis auf stderr, die Liste auf stdout bleibt, wie sie ist. Die Zahlen sind die von `tokens.without_event_tokens` in [`total-recall stats --json`](10-befehle.md#stats-tokens) auf demselben Archiv (Test). Was Crush selbst je Session festhält (Kosten der Session, Kontext und Ausgabe des letzten Schritts), zeigt [`total-recall show`](10-befehle.md#show). In der TUI steht der Hinweis bei der Kennzahl `tokens` im Kopf der Tabelle.

### worktime

```
total-recall-analytics worktime [--by category|project|host|none] [--period …] [--since …] [--until …] [--host HOST]... [--json]
```

Arbeitszeit, geschätzt wie bei [`total-recall stats --worktime`](../how-to/40-arbeitszeit.md): aus den Lücken zwischen eigenen Prompts, mit `[worktime]` der Konfiguration (Höchstlücke, Gutschrift, Raster, Rundung, Kategorien) und dem Tagesbeginn `day_start`. Gerechnet wird über alle Hosts der Analyse-Datenbank zusammen: Eine Lücke gehört zur Person, nicht zum Host, und wer auf zwei Rechnern gleichzeitig arbeitet, bekommt die Zeit nur einmal gutgeschrieben. Gruppiert nach Kategorie (Standard), Projekt, Host (der Host der Session) oder gar nicht, je Arbeitstag, ISO-Woche, Monat oder gesamt. `HOURS` ist die gutgeschriebene Zeit in ganzen Minuten, abgeschnitten wie bei `stats --worktime` (4540 Sekunden sind `1:15` hier und `1h15m` dort), `BOOKED` die zu buchende, gerundet je Arbeitstag und Kategorie wie in `stats`; deshalb gibt es sie nur bei `--by category` und `none` und ohne `--host`. Summe gleich Teile: Gesamt, je Tag und je Tag und Kategorie gleich `stats --worktime --json` auf demselben Archiv (Test).

```console
$ total-recall-analytics worktime
TOTAL  CATEGORY                 DAYS   HOURS  BOOKED
total  /claude.ai                  1    0:02    0:15
total  /claude.ai/Reiseplanung     1    0:03    0:15
total  dotfiles                   24   28:58   31:45
total  fahrtenbuch                55   58:31   64:00
total  kompass                   107  192:56  207:15
total  wetterwarte                91  125:46  135:45
total  ~/notizen                  28   36:03   39:30
```

```console
$ total-recall-analytics worktime --by project --period month --since 2026-10-01
MONTH    PROJECT      DAYS  HOURS
2026-10  /claude.ai      1   0:02
2026-10  dotfiles        3   1:01
2026-10  fahrtenbuch    10   7:28
2026-10  kompass        26  45:30
2026-10  wetterwarte    19  20:54
2026-10  ~/notizen       4   3:39
```

```console
$ total-recall-analytics worktime --by none --period week --since 2026-10-12 --until 2026-10-25 --json
[
  {
    "period": "2026-W42",
    "key": null,
    "raw_seconds": 60248,
    "rounded_seconds": 63900,
    "days": 6
  },
  {
    "period": "2026-W43",
    "key": null,
    "raw_seconds": 64935,
    "rounded_seconds": 72900,
    "days": 7
  }
]
```

JSON: eine Liste mit je `period`, `key`, `raw_seconds` (gutgeschrieben), `rounded_seconds` (zu buchen; 0 bei `--by project` und `host`), `days` (Arbeitstage mit Zeit).

### version

```
total-recall-analytics version [--json]
```

Zeigt die Version des Programms, die gelinkte DuckDB-Version mit Commit und Plattform und die eingebauten Erweiterungen. Weil der Befehl DuckDB öffnet, ist er zugleich die Probe, ob das Programm auf dem Rechner läuft.

`total-recall-analytics --version` (kurz `-v`) gibt dasselbe aus wie `version`, wie bei `total-recall --version`; JSON gibt es nur mit `version --json`.

| Option | Bedeutung |
|---|---|
| `--json` | Ausgabe als JSON |

Beispiel (Linux, Snapshot-Build, in einem Container ohne Netz):

```console
$ total-recall-analytics version
total-recall-analytics  1.11.0
DuckDB                  v2.0.1 (8d78114e90, linux_amd64)
extensions              core_functions, icu, json, parquet, sqlite_scanner (compiled in)
```

Dasselbe mit `--version` (macOS, Build aus dem Quellcode, daher `dev`):

```console
$ total-recall-analytics --version
total-recall-analytics  dev
DuckDB                  v2.0.1 (8d78114e90, osx_arm64)
extensions              core_functions, icu, json, parquet, sqlite_scanner (compiled in)
```

```console
$ total-recall-analytics version --json
{
  "version": "1.11.0",
  "duckdb": "v2.0.1",
  "duckdb_source": "8d78114e90",
  "platform": "linux_amd64",
  "extensions": [
    {
      "name": "core_functions",
      "version": "v2.0.1",
      "static": true
    },
    {
      "name": "icu",
      "version": "v2.0.1",
      "static": true
    },
    {
      "name": "json",
      "version": "v2.0.1",
      "static": true
    },
    {
      "name": "parquet",
      "version": "v2.0.1",
      "static": true
    },
    {
      "name": "sqlite_scanner",
      "version": "ce0987fda4",
      "static": true
    }
  ]
}
```

| Schlüssel | Inhalt |
|---|---|
| `version` | Version des Programms (`dev` bei einem Build ohne Release) |
| `duckdb` | Version der gelinkten DuckDB |
| `duckdb_source` | Commit von DuckDB, aus dem sie gebaut ist (gekürzt) |
| `platform` | DuckDB-Plattform (`osx_arm64`, `osx_amd64`, `linux_amd64`) |
| `extensions` | geladene Erweiterungen; nie `null` |
| `extensions[].name` | Name der Erweiterung |
| `extensions[].version` | Version der Erweiterung: die DuckDB-Version bei denen aus dem DuckDB-Repository, sonst der Commit (`sqlite_scanner`) |
| `extensions[].static` | `true`: fest eingebaut; dieses Programm lädt keine anderen |

Ein Fehler im JSON-Modus:

```console
$ total-recall-analytics version --json --bogus
total-recall-analytics: unknown flag: --bogus
{"error":{"kind":"usage","message":"unknown flag: --bogus"}}
```

## Views (Vertrag v1)

Die Views `analytics_*_v1` sind die einzige Schnittstelle der Analyse-Datenbank für Abfragen, Notebooks und BI-Werkzeuge; die Tabellen dahinter (Dimensionen, Fakten, Marts) können sich ändern. Spalten und Typen stehen in `analytics/internal/star/project/contract.txt` und werden nach jedem Lauf geprüft: Weicht eine View ab, bricht der Lauf ab und die Datenbank bleibt, wie sie war. Spalten kommen nur dazu; ein Bruch ergibt eine View `_v2` neben `_v1`. Zeiten sind UTC (`TIMESTAMP`), lokale Tage und Stunden in der primären Zone des Laufs; andere Zonen über `analytics_time_slot_v1` und `slot_key` (Unix-Sekunden / 900). Warum das Schema so aussieht: [Analyse-Schema](../explanation/analyse-schema.md).

### `analytics_daily_v1`

lokaler Tag × Host × Projekt.

| Spalte | Typ |
|---|---|
| `day_local` | `DATE` |
| `host` | `VARCHAR` |
| `project` | `VARCHAR` |
| `sessions` | `BIGINT` |
| `human_prompts` | `BIGINT` |
| `agent_events` | `BIGINT` |
| `tool_calls` | `BIGINT` |
| `tokens_in` | `BIGINT` |
| `tokens_out` | `BIGINT` |

### `analytics_events_v1`

eine Zeile je Event (Fakt `fact_event`), lokale Zeit in der primären Zone.

| Spalte | Typ |
|---|---|
| `event_id` | `VARCHAR` |
| `session_id` | `VARCHAR` |
| `host` | `VARCHAR` |
| `project` | `VARCHAR` |
| `repo` | `VARCHAR` |
| `is_subagent` | `BOOLEAN` |
| `ts` | `TIMESTAMP` |
| `day_local` | `DATE` |
| `hour_local` | `INTEGER` |
| `weekday_local` | `INTEGER` |
| `slot_key` | `BIGINT` |
| `kind` | `VARCHAR` |
| `role` | `VARCHAR` |
| `actor` | `VARCHAR` |
| `input_kind` | `VARCHAR` |
| `tool_name` | `VARCHAR` |
| `tool_kind` | `VARCHAR` |
| `mcp_server` | `VARCHAR` |
| `model` | `VARCHAR` |
| `model_family` | `VARCHAR` |
| `harness` | `VARCHAR` |
| `account_name` | `VARCHAR` |
| `account_group` | `VARCHAR` |
| `tokens_in` | `BIGINT` |
| `tokens_out` | `BIGINT` |
| `tokens_cache_read` | `BIGINT` |
| `tokens_cache_write` | `BIGINT` |
| `tokens_fresh` | `BIGINT` |
| `tokens_unsplit` | `BIGINT` |

### `analytics_project_week_v1`

ISO-Woche × Projekt.

| Spalte | Typ |
|---|---|
| `iso_year` | `INTEGER` |
| `iso_week` | `INTEGER` |
| `project` | `VARCHAR` |
| `sessions` | `BIGINT` |
| `active_days` | `BIGINT` |
| `human_events` | `BIGINT` |
| `agent_events` | `BIGINT` |
| `tool_calls` | `BIGINT` |
| `tokens_in` | `BIGINT` |
| `tokens_out` | `BIGINT` |

### `analytics_session_month_v1`

lokaler Monat des Session-Beginns × Projekt.

| Spalte | Typ |
|---|---|
| `month` | `VARCHAR` |
| `project` | `VARCHAR` |
| `sessions` | `BIGINT` |
| `subagent_sessions` | `BIGINT` |
| `avg_duration_min` | `DOUBLE` |
| `total_duration_h` | `DOUBLE` |
| `human_events` | `BIGINT` |
| `agent_events` | `BIGINT` |
| `agent_per_human` | `DOUBLE` |
| `model_switch_sessions` | `BIGINT` |

### `analytics_sessions_v1`

eine Zeile je Session (Fakt `fact_session`).

| Spalte | Typ |
|---|---|
| `session_id` | `VARCHAR` |
| `host` | `VARCHAR` |
| `harness` | `VARCHAR` |
| `harness_version` | `VARCHAR` |
| `project` | `VARCHAR` |
| `repo` | `VARCHAR` |
| `git_branch` | `VARCHAR` |
| `model` | `VARCHAR` |
| `account_id` | `VARCHAR` |
| `account_name` | `VARCHAR` |
| `account_group` | `VARCHAR` |
| `parent_id` | `VARCHAR` |
| `is_subagent` | `BOOLEAN` |
| `started_at` | `TIMESTAMP` |
| `ended_at` | `TIMESTAMP` |
| `duration_s` | `BIGINT` |
| `events` | `BIGINT` |
| `human_events` | `BIGINT` |
| `agent_events` | `BIGINT` |
| `tool_calls` | `BIGINT` |
| `distinct_models` | `BIGINT` |
| `model_switches` | `BIGINT` |
| `tokens_in` | `BIGINT` |
| `tokens_out` | `BIGINT` |

### `analytics_time_slot_v1`

die Zeitzonen-Brücke: Zone × UTC-Viertelstunde → lokaler Tag, Stunde, Wochentag.

| Spalte | Typ |
|---|---|
| `tz` | `VARCHAR` |
| `slot_key` | `BIGINT` |
| `local_date` | `DATE` |
| `local_hour` | `INTEGER` |
| `iso_weekday` | `INTEGER` |

### `analytics_tokens_day_v1`

lokaler Tag × Modell, nur Events mit Token-Angaben.

| Spalte | Typ |
|---|---|
| `day_local` | `DATE` |
| `model` | `VARCHAR` |
| `model_family` | `VARCHAR` |
| `events` | `BIGINT` |
| `tokens_in` | `BIGINT` |
| `tokens_fresh` | `BIGINT` |
| `tokens_cache_read` | `BIGINT` |
| `tokens_cache_write` | `BIGINT` |
| `tokens_unsplit` | `BIGINT` |
| `tokens_out` | `BIGINT` |

### `analytics_tool_month_v1`

lokaler Monat × Projekt × Tool.

| Spalte | Typ |
|---|---|
| `month` | `VARCHAR` |
| `project` | `VARCHAR` |
| `tool_name` | `VARCHAR` |
| `tool_kind` | `VARCHAR` |
| `mcp_server` | `VARCHAR` |
| `calls` | `BIGINT` |

### `analytics_weekhour_v1`

Wochentag × Stunde (lokal), human- und agent-Events.

| Spalte | Typ |
|---|---|
| `iso_weekday` | `INTEGER` |
| `local_hour` | `INTEGER` |
| `human_events` | `BIGINT` |
| `agent_events` | `BIGINT` |

### `analytics_worktime_day_v1`

Arbeitszeit je Arbeitstag × Kategorie: gutgeschrieben und zu buchen (gerundet), wie `stats --worktime`.

| Spalte | Typ |
|---|---|
| `day_local` | `DATE` |
| `category` | `VARCHAR` |
| `raw_seconds` | `BIGINT` |
| `rounded_seconds` | `BIGINT` |

### `analytics_worktime_v1`

Arbeitszeit je Arbeitstag × Kategorie × Session (gutgeschriebene Sekunden), mit Projekt und Host der Session; über alle Hosts gerechnet.

| Spalte | Typ |
|---|---|
| `day_local` | `DATE` |
| `category` | `VARCHAR` |
| `project` | `VARCHAR` |
| `host` | `VARCHAR` |
| `session_id` | `VARCHAR` |
| `raw_seconds` | `BIGINT` |

## TUI { #tui }

```
total-recall-analytics tui [--show WAS] [--by GRUPPE] [--period day|week|month] [--span fit|week|month|year] [--host HOST] [--no-mouse]
```

Die Nutzung des Pools als Diagramm über die Zeit, mit den Summen darunter. Die Zahlen sind die von [`usage`](#usage) und [`worktime`](#worktime), aus denselben Abfragen; ein Test vergleicht die Tabelle der Ansicht mit ihnen. Die Analyse-Datenbank ist nur offen, solange eine Ansicht lädt, so kann daneben ein `build` laufen; `r` lädt neu.

![Analyse-TUI: Events je Projekt und Woche über alle Hosts des Pools](../assets/analytics-screenshots/analytics-usage.png)

*Analyse-TUI: Events je Projekt und Woche über alle Hosts des Pools*

Oben stehen sechs Zeilen, in denen die gewählte Möglichkeit in Klammern auf farbigem Grund steht. Jede Möglichkeit ist anklickbar und hat eine Taste:

| Zeile | Möglichkeiten | Taste |
|---|---|---|
| `show` | `events` (eigene Prompts und Agent-Events), `human`, `agent`, `sessions`, `tool calls`, `tokens` (Eingabe und Ausgabe), `raw hours` (Arbeitszeit, roh; die gebuchte Zeit steht daneben, siehe unten; `--show hours`) | `m`, zurück `M` |
| `by` | `project`, `host`, `model`, `tool`, `account`; bei `raw hours` `category`, `project`, `host` | `b` |
| `period` | `day`, `week` (ISO), `month` | `p` |
| `host` | `all` oder ein Host des Pools | `h` |
| `span` | der Zeitraum: `fit` (so viele Perioden, wie passen) oder genau eine Kalenderwoche (ISO), ein Kalendermonat oder ein Kalenderjahr | `s` |
| `range` | der gezeigte Zeitraum: `←` und `→` verschieben ihn, bei `fit` um ein halbes Fenster, sonst um eine Woche, einen Monat oder ein Jahr | ++left++ / ++right++, ++home++ / ++end++, Mausrad |

Darunter das gestapelte Balkendiagramm des Fensters: die sechs größten Schlüssel einzeln, der Rest als `other`, die Farben bleiben beim Umschalten gleich. Bei Tagen sind Wochenenden auf der Achse blass. Die Tabelle darunter zeigt die Summen des Fensters je Schlüssel und in der Zeile `all` über alle; Sessions zählen dort einmal je Fenster, nicht je Periode, wie bei `usage --since --until`. Die Fußzeile nennt zuerst die Tasten der Ansicht, dann Hilfe und Beenden; jeder Eintrag ist anklickbar. `?` öffnet die Hilfe mit allen Tasten, ++esc++ oder `?` schließt sie, `q` beendet.

Ein Klick auf `host-b` in der Zeile `host` zeigt nur diesen Host:

![Analyse-TUI: dieselbe Auswertung nur für host-b, per Klick in der Zeile host](../assets/analytics-screenshots/analytics-host.png)

*Analyse-TUI: dieselbe Auswertung nur für host-b, per Klick in der Zeile host*

Ein Klick auf `host` in der Zeile `by` teilt nach Host:

![Analyse-TUI: Events je Host und Woche, per Klick in der Zeile by](../assets/analytics-screenshots/analytics-by-host.png)

*Analyse-TUI: Events je Host und Woche, per Klick in der Zeile by*

`tokens` nach `model` und `month`; im Demo-Pool wechseln die Hauptsessions im August das Modell. Am Kopf der Tabelle stehen die Sessions, die in den Tokens fehlen, weil ihre Events keine tragen (`not counted, no tokens per event: claude-ai 3, crush 4, vibe 4 sessions`; passt der Hinweis nicht mehr neben das Zeitfenster, wie hier bei 120 Spalten, steht er in einer eigenen Zeile darunter, siehe [Sessions ohne Tokens je Event](#ohne-tokens)); bei den anderen Kennzahlen fehlt der Zusatz:

![Analyse-TUI: Tokens je Modell und Monat; der Modellwechsel im August ist zu sehen, im Kopf der Tabelle die Sessions ohne Tokens je Event](../assets/analytics-screenshots/analytics-tokens.png)

*Analyse-TUI: Tokens je Modell und Monat; der Modellwechsel im August ist zu sehen, im Kopf der Tabelle die Sessions ohne Tokens je Event*

`raw hours` zeigt die Arbeitszeit, über alle Hosts zusammen gerechnet wie bei `worktime`. Diagramm und Spalte `RAW HOURS` sind die **Rohzeit** (`raw_seconds`), in ganzen Minuten wie bei `worktime`. Die **gebuchte Zeit** (`rounded_seconds`, je Arbeitstag und Kategorie gerundet, wie `worktime --by category`) steht in der Spalte `BOOKED`, nach `category` und mit `all` in der Zeile `host`:

![Analyse-TUI: Arbeitszeit je Kategorie und Woche über alle Hosts, roh und gebucht](../assets/analytics-screenshots/analytics-hours.png)

*Analyse-TUI: Arbeitszeit je Kategorie und Woche über alle Hosts, roh und gebucht*

Nach `project` oder `host`, oder mit einem einzelnen Host, gibt es keine gebuchte Zeit, weil die Rundung je Tag und Kategorie über alle Hosts geschieht. Die Kopfzeile der Tabelle sagt dann, wo sie steht (`booked: by category, all hosts`):

![Analyse-TUI: Arbeitszeit je Projekt; die gebuchte Zeit gibt es nur je Kategorie über alle Hosts](../assets/analytics-screenshots/analytics-hours-project.png)

*Analyse-TUI: Arbeitszeit je Projekt; die gebuchte Zeit gibt es nur je Kategorie über alle Hosts*

Mit `day` passt nur ein Teil der Tage ins Fenster (`35 of 181 days`); `←` in der Zeile `range` geht ein halbes Fenster zurück:

![Analyse-TUI: Tage, mit dem Pfeil in der Zeile range zwei halbe Fenster zurück](../assets/analytics-screenshots/analytics-days.png)

*Analyse-TUI: Tage, mit dem Pfeil in der Zeile range zwei halbe Fenster zurück*

**Kalenderzeitraum.** Mit `week`, `month` oder `year` in der Zeile `span` zeigt die Ansicht genau diese Kalendereinheit, beginnend mit der des letzten Tages der Datenbank. Die Zeile `range` nennt ihre Tage und ihren Namen (`2026-W44`, `2026-09`, `2026`); `←`/`→`, die Pfeile und das Mausrad gehen eine Einheit weiter, ++home++ / ++end++ zur ersten oder letzten Einheit mit Daten. Diagramm und Tabelle zählen nur die Tage der Einheit: Eine Woche, die über den Monatsanfang reicht, zählt im Monat nur mit ihren Tagen darin, wie `usage --since --until`. So zeigt `month` mit `day` genau einen Monat Tag für Tag:

![Analyse-TUI: genau ein Kalendermonat, September nach Tagen, per Klick in der Zeile span](../assets/analytics-screenshots/analytics-month.png)

*Analyse-TUI: genau ein Kalendermonat, September nach Tagen, per Klick in der Zeile span*

Passen die Perioden der Einheit nicht in die Breite (ein Jahr nach Wochen), nimmt die Ansicht die nächst gröbere Periode, markiert sie in der Zeile `period` und sagt es in der Zeile `range` (`by month: weeks do not fit`); mit `fit` gilt wieder die gewählte Periode:

![Analyse-TUI: das Kalenderjahr; Wochen passen nicht, deshalb nach Monaten](../assets/analytics-screenshots/analytics-year.png)

*Analyse-TUI: das Kalenderjahr; Wochen passen nicht, deshalb nach Monaten*

Einen freien Zeitraum (von einem Tag bis zu einem anderen) gibt es in der Kommandozeile mit `usage`, `tokens` und `worktime` und `--since`/`--until`.

**Was der nächste build laden würde.** Hat das Archiv neue Events über dem Wasserstand oder [geänderte Sessions](#geanderte-sessions), oder liegt im Pool eine neuere Kopie, nennt die Kopfzeile das gleich hinter dem Programmnamen, gezählt wie [`status`](#status) über alle Quellen (`12 new events, 102 sessions changed, 1 new pool copy`). Ein Klick auf `B build` oder die Taste `B` startet den build: für das Archiv der Konfiguration, oder `build --pool`, wenn die Quellen aus dem Pool kommen und `pool_dir` gesetzt ist. Während er läuft, steht dort `building…`; danach lädt die Ansicht neu, und die Kopfzeile nennt den Lauf. Ist nichts offen, steht dort nichts. Beim Start steht `loading…`, bis die Daten da sind.

![Analyse-TUI: die Kopfzeile nennt, was der nächste build laden würde; B oder ein Klick auf den Hinweis startet ihn](../assets/analytics-screenshots/analytics-pending.png)

*Analyse-TUI: die Kopfzeile nennt, was der nächste build laden würde; B oder ein Klick auf den Hinweis startet ihn*

Ein neues Backup im Pool zählt die Kopfzeile, ohne es zu entpacken; was darin neu ist, weiß sie erst nach dem `build --pool`:

![Analyse-TUI: eine neue Kopie im Pool, die der nächste build --pool entpackt und lädt](../assets/analytics-screenshots/analytics-pending-pool.png)

*Analyse-TUI: eine neue Kopie im Pool, die der nächste build --pool entpackt und lädt*

![Analyse-TUI: nach dem build aus der Kopfzeile; die Ansicht ist neu geladen](../assets/analytics-screenshots/analytics-built.png)

*Analyse-TUI: nach dem build aus der Kopfzeile; die Ansicht ist neu geladen*

![Analyse-TUI: die Hilfe mit allen Tasten](../assets/analytics-screenshots/analytics-help.png)

*Analyse-TUI: die Hilfe mit allen Tasten*

| Option | Bedeutung |
|---|---|
| `--show WAS` | was gezählt wird, wie in der Zeile `show` (`raw hours` heißt hier `hours`); Standard `events` |
| `--by GRUPPE` | Aufteilung; Standard die erste der Zeile `by` |
| `--period P` | `day`, `week` (Standard) oder `month` |
| `--span S` | `fit` (Standard), `week`, `month` oder `year`: der Zeitraum, wie in der Zeile `span` |
| `--host HOST` | nur dieser Host |
| `--no-mouse` | keine Mausmeldungen vom Terminal anfordern (dann markiert das Terminal Text wie gewohnt) |

Ohne Analyse-Datenbank endet `tui` mit dem Hinweis, erst `build` auszuführen.

**Was es nur in der Kommandozeile gibt.** Die TUI zeigt die Auswertungen von `usage`, `tokens` (in Summe von Eingabe und Ausgabe; die Aufteilung des Caches nur in `tokens`) und `worktime`. Laden (`build`), prüfen (`status`, `check`, `views`), eigenes SQL (`query`), `export` und `version` haben kein Gegenstück in der TUI; die Kopfzeile der TUI nennt die Analyse-Datenbank, die Zahl der Rechner und die Zone, also das, was `status` zuerst zeigt. Die Screenshots entstehen mit `mise run analytics:screenshots` gegen den Demo-Pool; ein Test vergleicht ihren Text mit `analytics/internal/shots/testdata/frames`.
