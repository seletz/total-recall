---
title: Agenten-Pool auswerten
icon: lucide/chart-network
---
# Agenten-Pool auswerten

Arbeiten Agenten auf mehreren Rechnern, zeigt das [Analyse-Tool](../reference/15-analyse.md) `total-recall-analytics`, wie sie über alle Rechner genutzt werden: je Projekt, Host, Modell und Tool über die Zeit, mit Tokens und Arbeitszeit. Dieses Rezept führt vom ersten Rechner bis zur ersten Auswertung. Die Ausgaben stammen aus dem Demo-Pool: zwei erfundene Rechner, `host-a` (Notebook) und `host-b` (ein Rechner für Agenten), und ein gemeinsames Verzeichnis `/srv/pool/total-recall`.

Es gibt keinen Dienst: Jeder Rechner legt sein neuestes Backup in einen gemeinsamen Ordner, das Analyse-Tool liest von dort. Der Ordner kann eine Netzfreigabe (SMB, NFS) oder ein synchronisierter Ordner sein. Er enthält vollständige Archive, also auch alle Nachrichten; wer ihn lesen kann, kann alles lesen ([Datenschutz](../explanation/datenschutz.md#pool)).

## 1. Jeden Rechner benennen

Auf **jedem** Rechner mit `total-recall` ab v1.11.0: einmal migrieren, damit das Archiv seine Kennung bekommt, und prüfen, welchen Namen der Rechner trägt.

```sh
total-recall backup
total-recall migrate
total-recall status
```

In der Zeile `host` steht der Name, Standard ist der Hostname bis zum ersten Punkt. Passt er nicht (zwei Rechner heißen gleich, der Hostname ist nichtssagend), setzt `total-recall config set host <name>` einen eigenen. In der TUI geht das auf der Seite Settings der Ansicht Config. Einzelheiten mit Screenshots: [Rechner im Pool benennen](68-host-benennen.md).

## 2. Backups ins Pool-Verzeichnis legen

Auf jedem Rechner den gemeinsamen Ordner eintragen und einmal sichern:

```sh
total-recall config set backup.pool_dir /srv/pool/total-recall
total-recall backup
```

```text
backup written: /home/host-a/Documents/total-recall/archive-2026-11-28.db.zst
pool copy: /srv/pool/total-recall/host-a/archive-2026-11-28.db.zst
```

Ab dann hält das tägliche Backup aus dem Hook die Kopie aktuell; im Pool liegt je Rechner genau eine, die neueste. Prüfen auf einem Rechner, der den Ordner sieht:

```text
$ total-recall pool
HOST    BACKUP                     AGE     SIZE       ARCHIVE HOST  ARCHIVE                           SCHEMA  SESSIONS  EVENTS  NOTE
host-a  archive-2026-11-28.db.zst  0s ago  1.9 MiB    host-a        de00000000000000000000000000b00a  v16     654       15142   ok
host-b  archive-2026-11-28.db.zst  0s ago  945.7 KiB  host-b        de00000000000000000000000000b00b  v16     301       6912    ok
```

In der TUI zeigt die Seite Status der Ansicht Config die Zeile `pool` mit der Kopie dieses Rechners. Einzelheiten mit Screenshots: [Pool-Verzeichnis einrichten](69-pool-verzeichnis.md).

## 3. Das Analyse-Tool installieren

Nur auf dem Rechner, der auswertet. Es ist ein eigenes Programm mit DuckDB ([warum](../explanation/analyse-schema.md#warum-duckdb-und-ein-eigenes-programm)), mit Homebrew:

```sh
brew install --cask seletz/tap/total-recall-analytics
total-recall-analytics version
```

Ausgabe auf Linux (auf macOS steht `osx_arm64` oder `osx_amd64`):

```text
total-recall-analytics  1.11.0
DuckDB                  v2.0.1 (8d78114e90, linux_amd64)
extensions              core_functions, icu, json, parquet, sqlite_scanner (compiled in)
```

Release-Archive und der Bau aus dem Quellcode stehen unter [Installieren](10-installieren.md#analyse-tool). Das Tool liest dieselbe Konfiguration wie `total-recall`; auf einem Rechner, der nur auswertet, genügt darin `[backup] pool_dir` (oder `--pool-dir`).

## 4. Laden und auswerten

```sh
total-recall-analytics build --pool
```

```text
/home/mara/.local/share/total-recall/analytics.duckdb: pool /srv/pool/total-recall, 2 archives
  batch 1 (full) from host-a (host host-a), seq 0..15142: 15142 events in 654 sessions (0 without human or agent events), 40 models, 9 tests passed, 1.334s
  batch 2 (full) from host-b (host host-b), seq 0..6912: 6912 events in 301 sessions (0 without human or agent events), 40 models, 9 tests passed, 450ms
```

Jeder Rechner ist eine eigene Quelle. Spätere Läufe laden nur, was neu ist; liegt dieselbe Kopie zweimal im Pool, zählt sie einmal ([Pool](../reference/15-analyse.md#pool)). `build --pool` gehört deshalb gut in einen täglichen Lauf auf dem auswertenden Rechner.

Ob seit dem letzten Lauf ein Rechner ein neues Backup in den Pool gelegt hat, zeigt `status`, ohne es zu entpacken:

```text
$ total-recall-analytics status
/home/mara/.local/share/total-recall/analytics.duckdb: 10.5 MiB, 11 views, zone Europe/Berlin

SOURCE  HOST    EVENTS  SESSIONS  LAST SEQ  BACKLOG   CHANGED  LAST BATCH                   ARCHIVE
host-a  host-a  15142   654       15142     new copy  0        1 full 2026-12-01T13:56:20Z  /home/mara/.cache/total-recall/pool/host-a/archive-2026-12-01.db
host-b  host-b  6912    301       6912      0         0        2 full 2026-12-01T13:56:20Z  /home/mara/.cache/total-recall/pool/host-b/archive-2026-12-01.db

host-a: new copy in the pool, archive-2026-12-01-1457.db.zst: run total-recall-analytics build --pool

$ total-recall-analytics build --pool
/home/mara/.local/share/total-recall/analytics.duckdb: pool /srv/pool/total-recall, 2 archives
  batch 3 (incremental) from host-a (host host-a), seq 15142..15252: 110 new events, 16 sessions reloaded (220 events, 0 without human or agent events), 40 models, 9 tests passed, 209ms
  batch 4 (incremental) from host-b (host host-b), seq 6912..6912: 0 new events, 0 sessions reloaded (0 events, 0 without human or agent events), 40 models, 9 tests passed, 180ms
```

In der TUI nennt die Kopfzeile dasselbe (`1 new pool copy`), ++shift+b++ oder ein Klick auf `B build` startet den `build --pool` ([TUI](../reference/15-analyse.md#tui)).

### In der CLI

```text
$ total-recall-analytics usage --by host
TOTAL  HOST    SESSIONS  HUMAN  AGENT  TOOL CALLS  TOKENS IN  TOKENS OUT
total  host-a       654   2087   7569        5333   99391648     1236020
total  host-b       301   1039   3457        2360   45018319      563130

not in these sums, sessions with agent events but no tokens per event:
  claude-ai: 3 sessions
  crush: 4 sessions (Crush keeps no tokens per event; total-recall show names its cost and the last step's tokens)
  vibe: 4 sessions (Vibe keeps no tokens per event; total-recall show names the sums of the session)

$ total-recall-analytics worktime --by host
TOTAL  HOST    DAYS   HOURS
total  host-a   122  301:05
total  host-b    94  141:16
```

Weiter mit `--by project|model|tool`, `--period day|week|month`, `--host`, `tokens` für die Aufteilung des Caches, `query` für eigenes SQL über die Views und `export` für Parquet oder CSV: [Befehle](../reference/15-analyse.md#befehle). Die Zahlen je Rechner sind dieselben wie `total-recall stats --json` auf dessen Archiv; die Arbeitszeit rechnet über alle Rechner zusammen, weil eine Lücke der Person gehört.

### In der TUI

```sh
total-recall-analytics tui
```

![Analyse-TUI: Events je Projekt und Woche über alle Hosts des Pools](../assets/analytics-screenshots/analytics-usage.png)

*Events je Projekt und Woche über alle Rechner*

Oben wählen sechs Zeilen, was gezeigt wird: `show` (Events, eigene Prompts, Agent, Sessions, Tool-Aufrufe, Tokens, Stunden), `by` (Projekt, Host, Modell, Tool, Login), `period`, `host`, `span` (so viele Perioden, wie passen, oder genau eine Kalenderwoche, ein Kalendermonat oder ein Kalenderjahr) und `range`, der gezeigte Zeitraum. Ein Klick auf einen Eintrag wählt ihn, ebenso die Tasten `m`, `b`, `p`, `h` und `s`; ++left++ / ++right++, die Pfeile in der Zeile `range` und das Mausrad verschieben den Zeitraum. Ein Klick auf `host` in der Zeile `by` teilt nach Rechner:

![Analyse-TUI: Events je Host und Woche, per Klick in der Zeile by](../assets/analytics-screenshots/analytics-by-host.png)

*Events je Rechner und Woche*

Alle Ansichten, Tasten und weiteren Screenshots: [TUI](../reference/15-analyse.md#tui).
