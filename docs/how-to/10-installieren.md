---
title: Installieren
icon: lucide/download
---
# Installieren

Unterstützt werden macOS und Linux auf amd64 und arm64. Das Binary ist statisch gebaut und braucht keine weiteren Bibliotheken. Drei Wege: das Release-Archiv von GitHub, Homebrew oder der Quellcode.

## Release-Archiv

Jedes [Release auf GitHub](https://github.com/seletz/total-recall/releases) trägt je Plattform ein Archiv `total-recall-<tag>-<os>-<arch>.tar.gz` mit dem Binary und den Shell-Vervollständigungen, dazu eine SBOM und die Datei `checksums-<tag>.txt` mit den SHA-256-Summen aller Dateien. Was die Dateien enthalten und wie man die SBOM prüft, steht unter [Release-Assets](../reference/50-release.md).

Archiv und Checksummen laden, prüfen, entpacken und das Binary an einen Ort im `PATH` legen. Beispiel für macOS auf Apple Silicon (`darwin-arm64`; für Linux `linux-amd64` oder `linux-arm64`):

```sh
tag=v1.2.0
curl -LO https://github.com/seletz/total-recall/releases/download/$tag/total-recall-$tag-darwin-arm64.tar.gz
curl -LO https://github.com/seletz/total-recall/releases/download/$tag/checksums-$tag.txt
shasum -a 256 --ignore-missing -c checksums-$tag.txt
tar -xzf total-recall-$tag-darwin-arm64.tar.gz
install -m 0755 total-recall ~/.local/bin/
```

Auf Linux heißt der Prüfbefehl `sha256sum --ignore-missing -c checksums-$tag.txt`. Prüfen:

```sh
total-recall --version
```

Das macOS-Binary ist ab v1.0.2 mit einer Developer-ID signiert und von Apple notarisiert; Gatekeeper lässt es auch dann ohne Nachfrage starten, wenn das Archiv aus dem Browser kam und die Quarantäne gesetzt ist. Beim ersten Start holt macOS das Notarisierungs-Ticket bei Apple, dafür braucht es kurz Netz. Prüfen lässt sich die Signatur mit `codesign` und `spctl`, siehe [Release-Assets](../reference/50-release.md#signatur-der-macos-binaries). Ältere Releases sind nicht signiert; dort blockiert macOS den ersten Start einer aus dem Browser geladenen Datei (bei `curl` nicht). Abhilfe: `xattr -d com.apple.quarantine ~/.local/bin/total-recall`.

Die Vervollständigungen liegen im Archiv unter `completions/` (`total-recall.bash`, `_total-recall`, `total-recall.fish`); sie lassen sich auch jederzeit mit [`total-recall completion`](../reference/10-befehle.md#completion) erzeugen.

## Mit Homebrew

Ab v1.0.0 kommt `total-recall` als Cask aus dem Tap `seletz/homebrew-tap`:

```sh
brew install --cask seletz/tap/total-recall
```

Der Cask installiert die Shell-Vervollständigung für bash, zsh und fish und wird mit jedem Release aktualisiert. Er verlässt sich auf die Signatur und Notarisierung des Binarys: Das Quarantäne-Attribut, das Homebrew beim Laden setzt, bleibt stehen, und Gatekeeper startet das Binary trotzdem ohne Dialog. Bis v1.2.1 entfernte der Cask das Attribut beim Installieren zusätzlich; das war die Übergangslösung aus der Zeit vor der Signatur.

```sh
brew upgrade --cask total-recall
```

## Aus dem Quellcode

Voraussetzungen: Go (Version laut `go.mod`) und [mise](https://mise.jdx.dev/).

```sh
git clone https://github.com/seletz/total-recall.git
cd total-recall
mise install
mise run build
```

Das Ergebnis ist `./total-recall` im Repo. Kopiere es an einen Ort in deinem `PATH`, zum Beispiel:

```sh
install -m 0755 total-recall ~/.local/bin/
```

Ohne mise geht es auch direkt mit Go:

```sh
CGO_ENABLED=0 go install github.com/seletz/total-recall/cmd/total-recall@latest
```

Die Version zeigt dann `dev`, weil sie beim Release-Build gesetzt wird.

## Analyse-Tool

Das [Analyse-Tool](../reference/15-analyse.md) `total-recall-analytics` ist ein eigenes Programm mit DuckDB und kommt mit demselben Release, als eigenes Archiv je Plattform: macOS arm64 und amd64 (signiert und notarisiert) sowie Linux amd64. Anders als `total-recall` ist es nicht statisch gebaut: Unter Linux braucht es glibc und libstdc++ von Debian 12 oder neuer (Ubuntu ab 22.04; Alpine geht nicht). Es ist rund 70 MB groß, weil es DuckDB samt der SQLite-Erweiterung von DuckDB enthält. Für `total-recall` selbst wird es nicht gebraucht.

Release-Archiv, Beispiel für macOS auf Apple Silicon; die Prüfsummen stehen in einer eigenen Datei je Betriebssystem:

```sh
tag=v1.11.0
curl -LO https://github.com/seletz/total-recall/releases/download/$tag/total-recall-analytics-$tag-darwin-arm64.tar.gz
curl -LO https://github.com/seletz/total-recall/releases/download/$tag/checksums-total-recall-analytics-$tag-darwin.txt
shasum -a 256 --ignore-missing -c checksums-total-recall-analytics-$tag-darwin.txt
tar -xzf total-recall-analytics-$tag-darwin-arm64.tar.gz
install -m 0755 total-recall-analytics ~/.local/bin/
```

Für Linux `linux-amd64` und `checksums-total-recall-analytics-$tag-linux.txt`. Mit Homebrew gibt es einen eigenen Cask:

```sh
brew install --cask seletz/tap/total-recall-analytics
```

Aus dem Quellcode braucht es zusätzlich einen C++-Compiler (Xcode Command Line Tools bzw. `g++`), `cmake` und `python3`: Der DuckDB-Treiber nutzt cgo, und DuckDB wird mit der SQLite-Erweiterung aus dem Quellcode gebaut. `mise run analytics:build` baut zuerst DuckDB in der Version aus `analytics/duckdb/duckdb.lock` (einige Minuten, danach nur noch bei einer neuen DuckDB-Version) und dann `./total-recall-analytics`:

```sh
mise run analytics:build
install -m 0755 total-recall-analytics ~/.local/bin/
```

Prüfen, dass DuckDB läuft und die SQLite-Erweiterung eingebaut ist; die Ausgabe ist unter [`version`](../reference/15-analyse.md#version) beschrieben:

```sh
total-recall-analytics version
```

Das Programm nimmt keine Verbindung ins Netz auf und lädt keine Erweiterungen nach, siehe [Aufbau](../reference/15-analyse.md#aufbau).

## Aktualisieren

Ein neues Binary einspielen wie beim Installieren (`brew upgrade --cask total-recall`, Release-Archiv oder Build). Innerhalb einer Major-Version bleiben Befehle, Flags, JSON-Ausgabe, Config-Schlüssel und Hooks gültig; ein neues Datenbankschema kann auch eine Minor-Version bringen, weil die Migration ohnehin nur von Hand läuft ([Versionierung](../reference/60-versionierung.md)). Deshalb nach jedem Update prüfen, ob eines anliegt:

```sh
total-recall status
```

Steht in der Zeile `schema` ein `MIGRATION PENDING`, migriert nichts von selbst: Die Hooks schreiben nichts mehr (eine `WARN`-Zeile im Log, einmal am Tag), bis du migriert hast; lesende Befehle und die TUI laufen weiter, soweit sie das alte Schema erlauben, die TUI zeigt `migration pending` in der Kopfzeile. Es geht nichts verloren: Nach der Migration liest jeder Hook sein Transkript ab dem gespeicherten Lesestand weiter, und der Hook `SessionStart` (Beginn einer Session) liest mit `ingest --all` alles nach; wer nicht warten will, ruft `total-recall ingest --all` selbst auf. In dieser Reihenfolge:

```sh
total-recall backup                               # 1. sichern
total-recall migrate                              # 2. Plan ansehen, bestätigen, migrieren
total-recall ingest --all --reread --rewrite-raw  # 3. nach v1.3.0: Rohzeilen und Bilder nachtragen, siehe unten
total-recall maintenance                          # 4. Datei neu aufbauen (nach v1.2.0 und v1.3.0 nötig, siehe unten)
total-recall status                               # 5. prüfen: schema ohne Hinweis
```

**v1.20.0 (Schema v18)** gibt dem [Projekt-Gedächtnis](../reference/10-befehle.md#memory) einen Mandanten ([#589](https://github.com/seletz/total-recall/issues/589)). Die Migration legt nur Spalten, einen Index und Trigger an und dauert Millisekunden; Schritt 3 und 4 entfallen. Zugeordnet wird danach: beim nächsten `ingest --all` oder Hook von selbst, sofort mit `total-recall tenant recompute`. Ohne Mandanten in der Konfiguration entfällt das. Unabhängig davon stehen die weiteren Schritte dieser Version, etwa [`reindex --actors`](../reference/10-befehle.md#reindex), im Kasten „Upgrade“ unter [Änderungen](../reference/90-aenderungen.md). Gegen eine Kopie des Demo-Archivs, die v1.19.0 angelegt hat:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (11.2 MiB)
schema    v17 -> v18, 1 pending migration:
  v18   tenants of the project memory: memory_projects.tenant, tenant_source, tenant_review and tenant_candidates, and change tracking for memory_projects; moves no data, the next `ingest --all` or `tenant recompute` assigns the tenants
backup    /home/mara/.local/share/total-recall/archive.db.pre-v17.bak
space     about 13.9 MiB free needed next to the database (copy and migration)
store: schema v17 -> v18: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v17.bak
store: migration v18 applied (3ms)
migrated v17 -> v18 (52ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v17.bak can be removed once everything works
$ total-recall tenant recompute
955 sessions checked, 0 changed, 0 manual left alone
8 memory projects checked, 8 changed
```

**v1.18.0 (Schema v17)** gibt jeder Session eine eigene Revision ihrer Zuordnung zu Mandant und Projekt (`assign_rev`, [Änderungszähler](../reference/40-schema.md#changed_rev), [#561](https://github.com/seletz/total-recall/issues/561)). Ein [lokaler Leser](56-lokaler-leser.md) der Arbeitszeit liest danach bei einer neuen Nachricht in einer langen Session nur noch deren Tag neu, nicht alle Tage der Session. Die Migration schreibt nur die Zeilen von `sessions` (Startwert ist ihr `changed_rev`) und dauert Millisekunden (auf einer Kopie mit 1,9 GB: 6 ms, mit der Sicherungskopie 1,8 s); Schritt 3 und 4 entfallen. Gegen eine Kopie des Demo-Archivs, die v1.17.1 angelegt hat:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (11.1 MiB)
schema    v16 -> v17, 1 pending migration:
  v17   sessions.assign_rev: the revision of a session's tenant and project, so the revision of a day in /v1/worktime no longer rises with every new message of a long session; writes the sessions rows only (start value: their changed_rev), seconds even on a large archive
backup    /home/mara/.local/share/total-recall/archive.db.pre-v16.bak
space     about 13.9 MiB free needed next to the database (copy and migration)
store: schema v16 -> v17: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v16.bak
store: migration v17 applied (5ms)
migrated v16 -> v17 (47ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v16.bak can be removed once everything works
```

**v1.17.0 (Schemata v15 und v16)** macht mit v15 das Gedächtnis eindeutig je projects-Ordner ([#530](https://github.com/seletz/total-recall/issues/530)): Hat dasselbe Projekt in den Ordnern zweier Konten ein Gedächtnis, sind das zwei Gedächtnisse, statt dass das Projekt bei jedem Lauf zwischen den Ordnern umzieht. Die Migration baut nur die kleine Tabelle `memory_projects` neu auf, mit ihren IDs und Ordnern, und dauert Millisekunden; Zeilen, Fassungen und Inhalte bleiben, wie sie sind. Schritt 3 und 4 entfallen. Wer mehrere Konten mit eigenen Ordnern nutzt, liest danach [Mehrere Konten mit eigenen Ordnern](21-mehrere-konten.md). v16 fügt für die [Mandanten](../reference/20-konfiguration.md#tenant) vier Spalten an `sessions` und die Tabelle `tenant_exits` an und bewegt keine Daten (auf einer Kopie mit 1,8 GB und 482 000 Events: v15 298 ms, v16 7 ms, mit der Sicherungskopie 2,2 s); ohne `[[tenant]]` und ohne `tenant` in `[[account]]` bleiben sie leer und es ändert sich nichts. Eine Migration hebt von v14 auf v16. Gegen eine Kopie des Demo-Archivs, die v1.16.0 angelegt hat:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (11.1 MiB)
schema    v14 -> v16, 2 pending migrations:
  v15   memory per projects dir, part 2: memory_projects unique per root, so the same project in two projects dirs (one per account) keeps two memories; rebuilds memory_projects with its ids and roots, moves no other data, seconds even on a large archive
  v16   tenants: sessions.tenant, tenant_source, tenant_review and tenant_candidates, and tenant_exits for the sessions that leave a tenant; moves no data, the next ingest or `tenant recompute` assigns the tenants
backup    /home/mara/.local/share/total-recall/archive.db.pre-v14.bak
space     about 13.8 MiB free needed next to the database (copy and migration)
store: schema v14 -> v16: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v14.bak
store: migration v15 applied (9ms)
store: migration v16 applied (5ms)
migrated v14 -> v16 (51ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v14.bak can be removed once everything works
```

**v1.16.0 (Schema v14)** merkt sich je Gedächtnis-Projekt, in welchem `projects_dir` es lag ([#495](https://github.com/seletz/total-recall/issues/495)). Vorher markierte ein Lauf über ein anderes Verzeichnis, etwa ein Hook unter einem zweiten Konto mit eigenem `CLAUDE_CONFIG_DIR`, das Gedächtnis aller übrigen Projekte als gelöscht, und der nächste normale Lauf legte es als neue Fassung wieder an. Die Migration fügt nur eine Spalte an und dauert Millisekunden (auf einer Kopie mit 1,6 GB: 2,3 s, fast alles für die Sicherungskopie); Schritt 3 und 4 entfallen. Der nächste Lauf trägt das Verzeichnis nach. Gegen eine Kopie des Demo-Archivs, die v1.15.0 angelegt hat:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (11.0 MiB)
schema    v13 -> v14, 1 pending migration:
  v14   memory per projects dir: memory_projects.root, so a scan of another projects dir (a second account) marks no memory deleted; moves no data, the next memory scan fills it
backup    /home/mara/.local/share/total-recall/archive.db.pre-v13.bak
space     about 13.8 MiB free needed next to the database (copy and migration)
store: schema v13 -> v14: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v13.bak
store: migration v14 applied (1ms)
migrated v13 -> v14 (41ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v13.bak can be removed once everything works
```

In der TUI migriert die Aktion `migrate` auf der Seite **actions** des Reiters config dasselbe, mit demselben Plan vor der Bestätigung ([TUI: anstehende Migration](../reference/30-tui.md#actions)):

![Config, Seite Actions bei anstehender Migration: der Plan wartet auf die Bestätigung](../assets/screenshots/config-migrate.png)

*Config, Seite Actions bei anstehender Migration: der Plan wartet auf die Bestätigung*

Wer schon falsche Löschungen hat, sieht sie mit `total-recall memory --timeline` oder in der TUI in der [Zeitleiste](../reference/30-tui.md#memory-viewer) eines Projekts (Reiter memory, Projekt mit ++enter++ öffnen, dann `t`): eine Löschung (`✗`), auf die bald dieselbe Datei wieder als hinzugefügt (`+`) folgt. Sie bleiben in der Historie; der Stand jetzt stimmt.

**v1.15.0 (Schema v13)** bereitet das Archiv auf den [Live-Abgleich eines Agenten-Pools](71-pool-live.md) vor, der noch experimentell ist: Jede Session kann einen Host tragen, von dem sie kam, und zwei kleine Tabellen halten den Stand des Abgleichs ([Herkunft im Pool](../reference/40-schema.md#herkunft)). Die Migration kopiert nur die Tabellen `sources` und `memory_projects` und dauert auch bei einem großen Archiv Sekunden; Schritt 3 und 4 entfallen. Wer den Live-Abgleich nicht nutzt, merkt danach keinen Unterschied. Gegen eine Kopie des Demo-Archivs, die v1.14.0 angelegt hat:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (11.0 MiB)
schema    v12 -> v13, 1 pending migration:
  v13   live sync of a pool: sessions.host, sources and memory_projects unique per host (rebuilt, ids and offsets kept), push_state and pool_hosts; copies the sources and memory_projects rows only, seconds even on a large archive
backup    /home/mara/.local/share/total-recall/archive.db.pre-v12.bak
space     about 13.8 MiB free needed next to the database (copy and migration)
store: schema v12 -> v13: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v12.bak
store: migration v13 applied (18ms)
migrated v12 -> v13 (126ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v12.bak can be removed once everything works
```

**v1.14.0 (Schema v12)** legt den [Änderungszähler](../reference/40-schema.md#changed_rev) an: eine Spalte `changed_rev` in fünf Tabellen und Trigger, die sie pflegen. Die Migration schreibt keine Zeile um und dauert auch bei einem großen Archiv nur Sekunden, meist für die Sicherungskopie (gemessen an einem Archiv mit 1,3 GiB: 141 ms für die Migration, 1,6 s insgesamt); Schritt 3 und 4 entfallen. Danach sieht das [Analyse-Tool](../reference/15-analyse.md#geanderte-sessions) auch Änderungen ohne neues Event, etwa nach `reindex --actors`; sein erster `build` nach der Migration lädt einmal alles. Gegen eine Kopie des Demo-Archivs:

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (10.7 MiB)
schema    v11 -> v12, 1 pending migration:
  v12   change tracking: a revision counter in archive_meta and changed_rev in sessions, events, session_meta, memory_files and memory_versions, kept by triggers, so an incremental analytics build (and push) sees changed rows (reindex --actors); moves no data
backup    /home/mara/.local/share/total-recall/archive.db.pre-v11.bak
space     about 13.3 MiB free needed next to the database (copy and migration)
store: schema v11 -> v12: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v11.bak
store: migration v12 applied (6ms)
migrated v11 -> v12 (61ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v11.bak can be removed once everything works
```

**v1.11.0 (Schema v11)** legt nur die kleine Tabelle [`archive_meta`](../reference/40-schema.md#archive_meta) an. Sie hält eine zufällige ID des Archivs und den Host aus [`host`](../reference/20-konfiguration.md#host). `migrate` dauert Millisekunden und speichert den Host gleich mit; Schritt 3 und 4 entfallen. Danach zeigt `status` die Zeile `host` mit Name und ID ([Rechner im Pool benennen](68-host-benennen.md)). Gegen eine Kopie des Demo-Archivs (10,7 MiB):

```text
$ total-recall migrate --yes
database  /home/mara/.local/share/total-recall/archive.db  (10.7 MiB)
schema    v10 -> v11, 1 pending migration:
  v11   archive_meta: a random archive_id and the host name (config key host) that identify the archive in a pool of hosts; moves no data, migrate records the host right away
backup    /home/mara/.local/share/total-recall/archive.db.pre-v10.bak
space     about 13.3 MiB free needed next to the database (copy and migration)
store: schema v10 -> v11: backup written to /home/mara/.local/share/total-recall/archive.db.pre-v10.bak
store: migration v11 applied (5ms)
migrated v10 -> v11 (34ms); the copy /home/mara/.local/share/total-recall/archive.db.pre-v10.bak can be removed once everything works
```

**v1.4.0 (Schema v8)** legt nur die Tabellen für das [Projekt-Gedächtnis](../reference/10-befehle.md#memory) an, `migrate` dauert Sekunden, Schritt 3 und 4 entfallen. Das Gedächtnis nimmt der nächste Hook auf oder sofort ein `total-recall ingest --all`, in weniger als einer Sekunde. Frühere Stände gibt es nicht; ab dann ist jede Fassung im Archiv, auch gelöschte Dateien ([Datenschutz](../explanation/datenschutz.md#gedaechtnis)).

**v1.3.0 (Schema v7)** legt nur vier Tabellen an, `migrate` dauert Sekunden. Was das Release ändert, steckt im dritten Schritt: `raw` wird wieder die **vollständige** Transkriptzeile ohne Größengrenze, eingefügte Bilder und Dokumente kommen als Blobs ins Archiv, und die [Meta-Records](../reference/40-schema.md#session_meta) (Anhänge wie die geladenen `CLAUDE.md`-Dateien, System-Prompts, Modus, Pull Request, Datei-Historie, …) werden gespeichert ([Änderungen](../reference/90-aenderungen.md)). Alles drei holt `ingest --all --reread --rewrite-raw` für den Altbestand aus den Transkripten, und zwar **nur, solange Claude Code die noch hat** (`cleanupPeriodDays`, standardmäßig 30 Tage): Was schon gelöscht ist, bleibt der Auszug von v1.2. Deshalb den Schritt bald nach dem Update ausführen; er dauert etwa so lange wie das erste Einlesen, lässt sich abbrechen und wiederholen. Zahlen von einer Kopie eines echten Archivs stehen in den [Änderungen](../reference/90-aenderungen.md). `maintenance` danach gibt den Platz der ersetzten Zeilen frei.

**v1.2.0 (Schema v5)** schreibt jedes Event neu: `raw` wird ein komprimierter Auszug, Events verweisen per ID auf ihre Quelle ([Änderungen](../reference/90-aenderungen.md)). Auf einer Kopie eines echten Archivs mit 233 000 Events (1,1 GiB) dauerte `migrate` 27 Sekunden und brauchte neben der Datenbank rund 2 GiB frei (Kopie und WAL; `migrate` prüft das vorher). Direkt danach ist die Datei **größer** als vorher (1,5 GiB, die alten Seiten stehen auf der Freiliste); erst [`maintenance`](60-wartung.md) baut sie neu auf, in dem Beispiel in 11 Sekunden auf 438 MiB. Dafür muss neben der Datenbank noch einmal etwa das Doppelte der Dateigröße frei sein und im Backup-Ordner die Hälfte. Die lesenden Befehle liefern vorher und nachher dieselben Ergebnisse.

Zwei Dinge fallen nach dem Update auf: Die Kopie `archive.db.pre-v4.bak` liegt unkomprimiert neben der Datenbank, bis du sie löschst. Und die gzip-Backups in `~/Documents/total-recall` werden **größer**, obwohl die Datenbank kleiner ist, in dem Beispiel von 187 auf 244 MiB: `raw` ist jetzt schon mit zstd komprimiert, und gzip kann diese Blöcke nicht weiter packen. Ab v1.3.0 schreibt `backup` deshalb `.db.zst` statt `.db.gz` (kleiner und deutlich schneller); die alten `.db.gz` bleiben lesbar und zählen bei der Aufbewahrung mit, siehe [Backup wiederherstellen](60-wartung.md#backup-wiederherstellen).

`migrate` zeigt vorher, was es tut: die Versionen, jede ausstehende Migration mit einer Zeile Beschreibung, wo die Kopie `archive.db.pre-v<N>.bak` liegt und wie viel Platz frei sein muss. `--dry-run` zeigt nur den Plan, `--yes` fragt nicht nach. Bei einer langen Migration läuft eine Fortschrittsanzeige; Hooks, die währenddessen feuern, überspringen ihren Lauf und holen danach nach. Referenz: [`migrate`](../reference/10-befehle.md#migrate). Was sich je Version ändert und ob ein Update migrieren muss, steht in den [Änderungen](../reference/90-aenderungen.md).

Die Kopie neben der Datenbank ist die Rückfalloption: Läuft nach der Migration alles, kann sie weg. Wer zurück will, kopiert sie über die Datenbank und installiert das alte Binary.

Dasselbe geht in der TUI: Die Ansicht [Config](../reference/30-tui.md#config) (`4`) zeigt auf der Seite **status** `migration pending`, die Seite **actions** führt `backup`, `migrate` (mit demselben Plan vor der Bestätigung) und `maintenance` aus, und die Seite **setup** prüft nach dem Einspielen eines neuen Binarys, ob das im `PATH` liegende dieselbe Version ist wie das laufende und ob die Hooks noch vollständig sind. Rezept: [Die Datenbank migrieren](65-einstellungen-tui.md#die-datenbank-migrieren).

## Nächste Schritte

1. [Hooks einrichten](20-hooks-einrichten.md) und einmal alles nachlesen: `total-recall ingest --all`.
2. Optional eine [Konfiguration](../reference/20-konfiguration.md) anlegen; die Defaults passen meist.

Wer das Ganze einmal von vorn bis hinten durchspielen will, nimmt das Tutorial [Erste Schritte](../tutorials/erste-schritte.md).
