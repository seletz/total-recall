---
title: Analyse-Schema
icon: lucide/chart-network
---
# Analyse-Schema

Wie das [Analyse-Tool](../reference/15-analyse.md) `total-recall-analytics` die Archive eines Agenten-Pools für Auswertungen aufbereitet und warum so. Die Spalten der Schnittstelle stehen in der Referenz unter [Views](../reference/15-analyse.md#views-vertrag-v1).

## Das Archiv bleibt die Quelle

Die Analyse-Datenbank ist eine DuckDB-Datei neben den Archiven, keine zweite Wahrheit. Jedes Archiv wird nur gelesen (`ATTACH … READ_ONLY`), und alles in der Analyse-Datenbank lässt sich jederzeit mit einem vollständigen Lauf neu bauen. Deshalb gibt es keine Historie von Dimensionen (kein SCD 2) und keine Sicherung der Analyse-Datenbank: Das Archiv ist der Audit-Trail.

## Korn

| Fakt | Korn | natürlicher Schlüssel | Kennzahlen |
|---|---|---|---|
| `fact_event` | ein Event des Archivs (Nachricht, Tool-Aufruf, Tool-Ergebnis) | `events.id` | Anzahl, Tokens: Input, frisch, Cache-Lesen, Cache-Schreiben, ohne Aufteilung, Output |
| `fact_session` | eine Session | `sessions.id` | Beginn und Ende (erstes und letztes Event, UTC), Dauer, Events, human/agent, Tool-Aufrufe, Modelle, Modellwechsel, Tokens, Subagent |

`fact_session` wird für jede Session, die ein Lauf berührt, aus `fact_event` neu gerechnet; beide Fakten stimmen deshalb immer überein (Test `relationships_fact_session`).

## Arbeitszeit

Die Arbeitszeit ist keine Summe über Events, sondern eine Schätzung aus den Lücken zwischen eigenen Prompts, mit Höchstlücke, Mindestgutschrift, Rundung und Kategorien aus `[worktime]`. Sie wird nicht in SQL nachgebaut: Jeder Lauf ruft dieselbe Go-Funktion wie `total-recall stats --worktime` (`internal/worktime`) mit den human-Events aus `fact_event` auf und schreibt zwei weitere Fakten:

| Fakt | Korn | Kennzahlen |
|---|---|---|
| `fact_work_slice` | Arbeitstag × Kategorie × Session | gutgeschriebene Sekunden |
| `fact_work_day` | Arbeitstag × Kategorie | gutgeschriebene und zu buchende (gerundete) Sekunden |

Gerechnet wird über **alle Quellen zusammen**, nicht je Host: Eine Lücke gehört zur Person. Wer zwischen zwei Rechnern wechselt oder auf beiden gleichzeitig Agenten laufen lässt, bekommt die Zeit dazwischen einmal gutgeschrieben, nicht je Host. Je Host aufteilen lässt sich die Zeit trotzdem: Jede Scheibe gehört zu einer Session und damit zu deren Host und Projekt. Die Summe je Host im Pool ist deshalb nicht dieselbe wie `stats --worktime` auf dem Archiv eines einzelnen Hosts, wenn sich die Arbeit zeitlich überlappt. Gerundet wird wie in `stats` je Arbeitstag und Kategorie; je Projekt oder Host gibt es nur die gutgeschriebene Zeit. Die Fakten werden bei jedem Lauf ganz neu gerechnet, weil eine neue Quelle die Lücken aller anderen verändern kann.

## Modell

```
                     dim_host      dim_harness     dim_account (Name, Gruppe aus der Konfiguration)
                         \              |              /
 bridge_time_slot ─── fact_event ─── dim_model (Familie)
 (Zone × UTC-¼h →     /  |  |  \
  lokaler Tag,       /   |  |   dim_tool (builtin | mcp, MCP-Server)
  Stunde, Wochentag)/    |  |
   │      dim_session ───┘  |  dim_actor (human, agent, peer, automation, tool)
 dim_date (Eltern, Fortsetzung, dim_event_type (kind × role × input_kind)
           Subagent, Branch) |
                       fact_session ─── dim_project (Name wie stats --by project) ── dim_repo
                             |
 Marts:  mart_daily · mart_project_week · mart_tool_month · mart_session_month · mart_tokens_day · mart_weekhour
                             |
 Arbeitszeit:  fact_work_slice (Tag × Kategorie × Session) · fact_work_day (Tag × Kategorie, gerundet)
                             |
 Views (Vertrag): analytics_{sessions,events,daily,project_week,tool_month,session_month,tokens_day,weekhour,time_slot,worktime,worktime_day}_v1
```

- **Gemeinsame Dimensionen:** Beide Fakten teilen sich die Dimensionen, deshalb lassen sich Session- und Event-Kennzahlen nach denselben Merkmalen schneiden (Host, Projekt, Modell, Konto …).
- **Schlüssel sind Hashes**, keine fortlaufenden Nummern: die ersten 8 Byte von MD5 über Dimension und natürlichen Schlüssel (`tr_key`). Jeder Lauf, jeder Host und jede Datenbank (DuckDB, PostgreSQL mit demselben Ausdruck) erzeugt dieselben Schlüssel, ohne beim Einfügen nachzuschlagen.
- **Joins sind LEFT**, und jede Dimension hat ein Mitglied „unbekannt“ (leerer natürlicher Schlüssel): Kein Fakt fällt aus einer Auswertung, weil ein Merkmal fehlt. Der Test `relationships_fact_event` findet trotzdem jeden hängenden Schlüssel.
- **Dimensionen wachsen nur.** Ein Lauf trägt die Schlüssel ein, die er sieht, und löscht nie welche; ein Tool, das nicht mehr vorkommt, behält seinen Schlüssel, und ältere Fakten bleiben gültig. Attribute werden überschrieben.
- **Projekt wie `stats --by project`:** Schlüssel ist der Git-Root der Session (Subagenten: der Eltern-Session), sonst das Arbeitsverzeichnis, mit dem Home-Verzeichnis als `~`. Der Name kommt aus den [Projekt-Definitionen](../how-to/67-projekte-definieren.md) oder wird abgeleitet wie in `stats`; er wird bei jedem Lauf neu berechnet, eine neue Definition benennt also um, ohne ein Fakt anzufassen. **Repo** ist wie `stats` `by_repo` die Remote-URL, sonst der Git-Root, sonst das Arbeitsverzeichnis der Session selbst.

## Zeit

Fakten tragen nur UTC: den Zeitpunkt und die UTC-Viertelstunde (`slot_key`). Lokale Tage, Stunden und Wochentage kommen aus der Brücke `bridge_time_slot`, eine Zeile je Zeitzone und Viertelstunde. Jeder reale Zonenversatz ist ein Vielfaches von 15 Minuten, deshalb sind die Tagesgrenzen exakt, auch über die Sommerzeit. Hosts in verschiedenen Zonen verfälschen so keine Tagessummen: Ausgewertet wird in einer Zone, die primäre Zone der Marts und Views ist die des Laufs, weitere Zonen stehen in der Brücke.

## Laden

Ein Lauf lädt ein Archiv (eine *Quelle*) in einer Transaktion:

1. **Stage:** alle Events jeder Session, die ein Event über dem Wasserstand der Quelle hat (`events.seq`) oder sich seit dem letzten Lauf geändert hat (Änderungszähler des Archivs, siehe unten). Die ganze berührte Session wird neu geladen, damit nachträglich geänderte Session-Attribute (Git-Root aufgelöst, Login nachgetragen, Eltern-Session später archiviert) alle ihre Events erreichen; `build` nennt die neuen Events und die neu geladenen getrennt ([Neu geladene Sessions](../reference/15-analyse.md#neu-geladene-sessions)). `kind`, `actor` und `input_kind` behalten ihre Werte aus dem Wertebereich des Archivs (`kind`: `message`, `tool_use`, `tool_result`, `system`, `meta`); ein unbekannter Wert, etwa aus einer neueren Version von `total-recall`, wird `unknown`, mit einer Warnung statt eines Abbruchs ([Unbekannte Werte](../reference/15-analyse.md#unbekannte-werte)).
2. **Dimensionen, Namen, Fakten:** Dimensionen und `fact_event` werden auf ihren Schlüssel ersetzt (löschen und einfügen). Ein erneut geladenes Event, auch dasselbe von einem zweiten Host, ersetzt seine Zeile: Jeder Lauf ist idempotent. Projekt- und Login-Namen rechnet Go aus der Konfiguration.
3. **Kalender, Marts, Views:** werden bei jedem Lauf ganz neu gebaut; sie sind nie die einzige Kopie von etwas.
4. **Prüfen:** Vertrag der Views und Datentests (eindeutige und gesetzte Schlüssel, Beziehungen, erlaubte Werte, Token-Aufteilung, Abdeckung der Brücke, Marts = Fakten). Schlägt etwas fehl, wird die ganze Transaktion verworfen.
5. **Wasserstand** der Quelle und Batch-Zeile (`etl_batch`, `etl_watermark`).

Jede Quelle hat ihren eigenen Wasserstand, weil `seq` je Archiv zählt; mehrere Hosts laden in eine Datenbank. Ein vollständiger Lauf ersetzt nur die Fakten seiner Quelle. Der Wasserstand merkt sich auch die ID des Archivs (`archive_id` aus `archive_meta`, ab Schema v11 von total-recall): Lädt ein Archiv, das schon unter einem anderen Quellnamen geladen war (umbenannter Host), ersetzt es diese Quelle; hat eine Quelle plötzlich ein anderes Archiv (neu aufgesetzter Rechner, `seq` beginnt von vorn), lädt der Lauf sie ganz. So zählt kein Archiv doppelt, und kein Wasserstand gilt für ein fremdes Archiv. Welche Kopien eines Pools zählen, entscheidet `pool.Select` vorher ([Pool](../reference/15-analyse.md#pool)). Änderungen ohne neues Event (ein `reindex --actors`, ein nachgetragener Git-Root) sieht ein inkrementeller Lauf über den [Änderungszähler](../reference/40-schema.md#changed_rev) des Archivs (ab Schema v12): Der Wasserstand merkt sich auch die Revision des Archivs (`archive_rev`), und der nächste Lauf lädt jede Session mit einer Zeile darüber neu, dazu Sessions, die Werte von einer geänderten Session übernehmen (Subagenten: Projekt und Login; Verweise über `parent_id` und `continued_in`: archiviert oder nicht). Go liest diese Sessions mit SQLite über die Indizes auf `changed_rev` und gibt sie dem Lauf zusammen mit den Sessions mit neuen Events als Seed `seed_touched_session` (siehe [Was SQLite liest](#was-sqlite-liest)). Wo der Lauf nicht wissen kann, was sich geändert hat (erster Lauf nach der Migration, gelöschte Zeilen, ältere Kopie des Archivs), lädt er die Quelle ganz und sagt, warum. Ein Archiv vor Schema v12 sieht solche Änderungen nur mit dem vollständigen Lauf. Geladen wird jede Session mit mindestens einem Event mit Zeitstempel, auch eine, die nur Automation-, Peer- oder Tool-Events hat; Sessions ganz ohne Event bleiben im Archiv. Die Auswertungen (`usage`, die TUI) zählen dagegen wie `stats` nur Sessions mit einem human- oder agent-Event; `build` nennt beide Zahlen ([Sessions zählen](../reference/15-analyse.md#sessions-zahlen)).

Geprüft an einer Kopie des Demo-Archivs (948 Sessions, 22 016 Events): Ein zweiter Lauf ohne neue Events lädt nichts und ändert nichts; ein Archiv, das zwischen zwei Läufen wächst, endet genau dort, wo ein vollständiger Lauf endet; aufgeteilt auf zwei Hosts (213 und 735 Sessions) ergeben beide zusammen dasselbe wie das ganze Archiv.

### Was SQLite liest { #was-sqlite-liest }

DuckDB liest das angehängte Archiv über seinen SQLite-Scanner. Der gibt eine Bedingung wie `seq > X` nicht an SQLite weiter, sondern liest die Tabelle `events` ganz: Gemessen an einer Kopie mit 369 000 Events kostet `WHERE seq > max` so viel wie ein Scan ohne Bedingung (rund 50 ms), SQLite selbst beantwortet dieselbe Frage über die rowid sofort. Was ein Lauf vor dem Staging wissen muss, liest Go deshalb mit SQLite, in einer lesenden Transaktion: die höchste `seq` (der neue Wasserstand), die Sessions mit neuen Events, die geänderten Sessions (über die Indizes auf `changed_rev`), die Sessions ohne Event (über den Index auf `events(session_id, ts)`) und die unbekannten Werte der neuen Events (ein Durchgang über den rowid-Bereich). Ein inkrementeller Lauf gibt die Sessions dann als Seed `seed_touched_session` an `stg_event`; DuckDB liest damit nur deren Events. Ein vollständiger Lauf findet seine Sessions weiter über `seq` (`var('scan_new')`), ebenso dbt.

Gemessen an der Kopie der Vorschau (1,3 GiB, 369 000 Events), Median aus drei Runden: Ein inkrementeller Lauf ohne Änderungen braucht rund 400 statt 500 ms, mit 1000 neuen Events rund 520 statt 630 ms. Der Rest sind Marts, Views, Datentests und die Arbeitszeit; er hängt an der Größe der Analyse-Datenbank, nicht an der des Archivs. Den Teil, der mit dem Archiv wächst, liest ein inkrementeller Lauf jetzt nur noch für das, was neu oder geändert ist.

## Pool und Herkunft { #pool }

Die Archive mehrerer Rechner kommen über ein [Pool-Verzeichnis](../how-to/69-pool-verzeichnis.md): Jeder Rechner legt mit `total-recall backup` seine neueste Kopie unter `<pool>/<host>/` ab, `build --pool` lädt sie. Kein Dienst, kein Netzprotokoll, nur Dateien; ein Rechner muss nicht erreichbar sein, wenn ausgewertet wird, es zählt sein letzter Stand.

**Herkunft je Archiv, nicht je Session.** Ein Archiv gehört genau einem Rechner. Es trägt seit Schema v11 seine Kennung selbst ([`archive_meta`](../reference/40-schema.md#archive_meta)): eine zufällige ID, die jede Kopie behält, und den Host aus der Konfiguration. Das Analyse-Tool lädt jedes Archiv als eigene Quelle und gibt jedem seiner Events diesen Host (`dim_host`); eine Session gehört so immer zu dem Rechner, auf dem sie lief. Der Ordnername im Pool ist nur der Ort, die Kennung im Archiv entscheidet.

**Zentrales Archiv (Live-Abgleich, experimentell).** Ein zentrales Archiv, in das die Hosts eines Pools mit `push` liefern ([#442](https://github.com/seletz/total-recall/issues/442)), hält Sessions vieler Rechner und kennt die Herkunft je Session (`sessions.host`, Schema v13). `build` auf diesem Archiv lädt es als eine Quelle und gibt jedem Event den Host seiner Session; nur Sessions, die die Zentrale selbst eingelesen hat, bekommen den Host der Quelle. `usage --by host` und `--host` trennen die Hosts dann wie beim Pool aus Backups. Events sind über ihre ID verknüpft: Lädt man das zentrale Archiv und dazu die Backups der Hosts, ersetzt eine Ladung die andere, nichts zählt doppelt.

**Jedes Archiv zählt einmal.** Vor dem Laden wählt das Tool die Kopien aus: Kopien desselben Archivs (gleiche ID, etwa nach dem Umbenennen eines Rechners) zählen einmal, die neueste; zwei verschiedene Archive mit demselben Host-Namen werden beide übersprungen, statt unter einem Namen zu verschmelzen; ein Archiv ohne Kennung wird übersprungen, bis es migriert ist. Der Wasserstand je Quelle merkt sich die Archiv-ID (siehe [Laden](#laden)).

## Aufbewahrung

Das Analyse-Tool löscht nichts aus der Analyse-Datenbank: Was einmal geladen ist, bleibt, auch wenn ein Rechner aus dem Pool verschwindet oder sein Archiv neu aufgesetzt wird (dann lädt die Quelle ganz neu). Die Analyse-Datenbank ist eine Ableitung: Sie lässt sich jederzeit löschen und mit `build --pool` aus dem Pool neu bauen; Zahlen von Rechnern, deren Kopie nicht mehr im Pool liegt, fehlen danach. Im Pool liegt je Rechner nur die neueste Kopie, `backup` ersetzt die ältere; die Aufbewahrung der Backups selbst regelt jeder Rechner mit `keep_daily` und `keep_monthly`. Der Cache des Analyse-Tools hält je Rechner eine entpackte Kopie und wird beim nächsten Laden ersetzt.

## Warum DuckDB und ein eigenes Programm

Die Auswertungen sind Gruppierungen über alle Events aller Rechner, über Monate. Das ist die Stärke einer spaltenorientierten Datenbank: DuckDB liest die SQLite-Archive direkt (`sqlite_scanner`), baut das Sternschema in einer Datei und beantwortet die Abfragen der TUI auch bei 2,2 Millionen Events in unter einer Fünftelsekunde ([Leistung](../reference/15-analyse.md#pool)). Ein Dienst wie PostgreSQL wäre für einen Pool aus wenigen Rechnern zu viel Betrieb; das Schema ist so geschrieben, dass es dort trotzdem laufen könnte (gleiche Schlüssel, gleiche SQL-Modelle).

DuckDB ist eine C++-Bibliothek und braucht cgo. `total-recall` selbst bleibt rein in Go, statisch gebaut und ohne C-Abhängigkeit, weil es in jedem Hook läuft und auf jedem Rechner einfach installierbar sein soll. Deshalb ist das Analyse-Tool ein eigenes Programm mit eigener Release-Matrix; es wird nur auf dem Rechner gebraucht, der auswertet. Die Erweiterungen sind in die Binary eingebaut statt nachgeladen: kein Netzzugriff, und die signierte macOS-Binary braucht keine Ausnahme von der Hardened Runtime ([Release](../reference/50-release.md#analyse-tool)).

## Summe gleich Teile

Die Views liefern dieselben Zahlen wie `total-recall stats --json` auf demselben Archiv: Sessions, human- und agent-Events gesamt, je Tag, je Repo, je Wochentag und Stunde; Tokens gesamt, je Tag und je Modell in allen Teilen (frisch, Cache-Lesen, Cache-Schreiben, ohne Aufteilung); Tool-Aufrufe je Tool und je Projekt; Arbeitszeit gesamt, je Tag und Kategorie (gutgeschrieben und gerundet) und je Tag und Projekt wie `stats --worktime --json`. Ein Test vergleicht das bei jedem Build. Eine gewollte Abweichung: `stats --json` gibt ein Projekt ohne Repository mit vollem Pfad aus, die Analyse-Datenbank mit `~`.

## Modelle als SQL-Dateien

Die Modelle sind einfache SQL-Dateien (`analytics/internal/star/project/models/`), je Datei eine Abfrage, in der Schreibweise von [dbt](https://www.getdbt.com/): `{{ config(materialized=…) }}`, `{{ ref('…') }}`, `{{ source('tr', '…') }}`, `{{ var('…') }}`. Das Analyse-Tool baut sie selbst, ohne Python und ohne dbt: Es ordnet die Modelle nach ihren `ref`, ersetzt nur diese vier Konstrukte und lehnt alles andere (Makros, `{% %}`) ab, statt stilles Fehl-SQL zu erzeugen. Datentests sind Abfragen in `tests/`, die die verletzenden Zeilen liefern. `dbt_project.yml` legt dieselben Dateien als dbt-Projekt an, für Lineage und generierte Doku mit dbt-duckdb.

## Datenschutz

Die Analyse-Datenbank enthält keinen Text: keine Nachrichten, keine Titel, keine Tool-Argumente, keine Rohzeilen, keine Anhänge, und keine Volltextsuche. Die einzigen Zeichenketten sind IDs, Namen aus der Konfiguration, Modell- und Tool-Namen, Branch, Remote-URL und Pfade mit `~` statt des Home-Verzeichnisses. Wer Text sucht, nutzt `total-recall search` auf dem Archiv.
