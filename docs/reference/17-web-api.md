---
title: Web-API
icon: lucide/plug
---
# Web-API

`total-recall serve` beantwortet HTTP-Anfragen mit JSON unter `/v1`, für Werkzeuge auf demselben Rechner, etwa einen persönlichen Assistenten oder eine Statusleiste ([#521](https://github.com/seletz/total-recall/issues/521)). Das Archiv ist dabei **nur lesend** geöffnet; die API schreibt nichts, Hooks, `ingest` und `maintenance` laufen daneben weiter. Nachrichten, Tool-Aufrufe und Rohzeilen gibt sie nicht heraus.

Seit v1.17.0. Die Endpunkte: `/v1/health`, `/v1/tenants` (die [Mandanten](20-konfiguration.md#tenant)), `/v1/changes` (was sich je Mandant geändert hat, mit Cursor) und `/v1/worktime` (die Arbeitszeit je Mandant), über einen Unix-Socket oder, nur per Konfiguration, über TCP mit Token ([#522](https://github.com/seletz/total-recall/issues/522)). Welche Endpunkte ein Server beantwortet, nennt `features` in der Antwort von `health`.

## Starten

```sh
total-recall serve
total-recall serve --socket ~/run/total-recall.sock
```

`serve` lauscht auf einem **Unix-Socket mit den Rechten `0600`**: Nur der eigene Benutzer kann sich verbinden, ein Token braucht es nicht. Der Pfad ist `--socket`, sonst [`[serve] socket`](20-konfiguration.md#serve), sonst `serve.sock` im Verzeichnis der Datenbank. Liegt dort ein Socket, den kein laufender Server mehr bedient, ersetzt `serve` ihn; antwortet einer, bricht `serve` ab (`serve runs already`). Beim Beenden (++ctrl+c++, `SIGTERM`) entfernt `serve` den Socket. Gegen das Demo-Archiv:

```text
$ total-recall serve
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock, archive /home/mara/.local/share/total-recall/archive.db (schema v17)
```

Abfragen, etwa mit `curl`:

```sh
curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/health
```

Der Host-Teil der URL ist bei einem Unix-Socket beliebig. Abgelehnte Anfragen schreibt `serve` ins Log (`total-recall.log`) und auf stderr, etwa `serve: refused POST /v1/health: POST is not allowed, only GET (method)`.

### Über TCP mit Token { #tcp }

Für Werkzeuge, die keinen Unix-Socket öffnen können, lauscht `serve` zusätzlich auf einer Loopback-Adresse, aber nur, wenn die Konfiguration es sagt ([`[serve] listen`](20-konfiguration.md#serve) oder `--listen`). Erlaubt sind nur `127.0.0.1`, eine andere Adresse aus `127.0.0.0/8`, `::1` und `localhost`, jeweils mit Port; jede andere Adresse lehnt `serve` beim Start ab. Der Socket bleibt daneben bestehen.

Jede Anfrage über TCP, auch `health`, braucht

- das **Token** aus [`token_file`](20-konfiguration.md#serve) als `Authorization: Bearer <token>`. Die Datei darf nur für den Besitzer lesbar sein (Modus `0600`), sonst startet `serve` nicht. Verglichen wird in konstanter Zeit (über den SHA-256 beider Werte). Ohne oder mit falschem Token ist die Antwort `401` mit `kind` `unauthorized`;
- einen **`Host`-Header**, der die Adresse nennt, auf der `serve` lauscht (`127.0.0.1:8788`), oder `localhost` mit demselben Port. Jeder andere Name ergibt `403` mit `kind` `forbidden`, auch mit richtigem Token: So erreicht eine Webseite im Browser die API nicht über einen Namen, der auf `127.0.0.1` zeigt (DNS-Rebinding).

`total-recall serve token` schreibt ein zufälliges Token in die Datei (Modus `0600`, ein vorhandenes ersetzt es nie; zum Wechseln die Datei löschen, neu schreiben und `serve` neu starten). Das Token erscheint nie in Ausgabe oder Log. Einrichten und prüfen, gegen das Demo-Archiv:

```console
$ total-recall config set serve.listen 127.0.0.1:8788
serve.listen = 127.0.0.1:8788 (file)
$ total-recall config set serve.token_file ~/.config/total-recall/serve.token
serve.token_file = /home/mara/.config/total-recall/serve.token (file)
$ total-recall serve token
token written to /home/mara/.config/total-recall/serve.token (mode 0600)
$ total-recall serve
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock and http://127.0.0.1:8788 (token), archive /home/mara/.local/share/total-recall/archive.db (schema v17)
```

```console
$ curl -H "Authorization: Bearer $(cat ~/.config/total-recall/serve.token)" http://127.0.0.1:8788/v1/health
{
  "status": "ok",
  "protocol": 1,
  …
}
$ curl http://127.0.0.1:8788/v1/health
{
  "error": {
    "kind": "unauthorized",
    "message": "missing or wrong token (Authorization: Bearer <token from serve.token_file>)"
  }
}
$ curl -H "Authorization: Bearer $(cat ~/.config/total-recall/serve.token)" -H "Host: evil.example:8788" http://127.0.0.1:8788/v1/health
{
  "error": {
    "kind": "forbidden",
    "message": "host \"evil.example:8788\" is not allowed; use 127.0.0.1:8788"
  }
}
```

Die Verbindung ist unverschlüsselt; sie verlässt den Rechner nicht.

**Wartung und Migration.** `serve` läuft über beide hinweg. Vor jeder Anfrage prüft es das Archiv: Hat [`maintenance`](10-befehle.md#maintenance) die Datei durch eine neu aufgebaute ersetzt, öffnet es die neue. Hat das Archiv ein anderes Schema als das Programm, beantwortet es jede Anfrage, die das Archiv liest (auch `health`), mit `503` und `kind` `schema`: vor [`migrate`](10-befehle.md#migrate) mit dem Hinweis, zu sichern und zu migrieren, nach einem Update des Archivs durch ein neueres Programm mit dem Hinweis, `total-recall` zu aktualisieren und `serve` neu zu starten. Nach der Migration antwortet derselbe Server ohne Neustart. Hält ein Schreiber das Archiv länger als zehn Sekunden gesperrt, ist die Antwort `503` mit `kind` `busy`; ein Client versucht es später noch einmal.

## Endpunkte

Alle Endpunkte nehmen `GET` (und `HEAD`, ohne Rumpf). Antworten haben `Content-Type: application/json` und `Cache-Control: no-store`.

### `GET /v1/health` { #health }

Zustand des Servers und des Archivs. Gegen das Demo-Archiv:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/health
{
  "status": "ok",
  "protocol": 1,
  "version": "1.17.1",
  "schema": 16,
  "archive_id": "de00000000000000000000000000a001",
  "revision": 2898,
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "features": [
    "changes",
    "worktime"
  ],
  "config_hash": "7d9d2004c775ff7e34f9561d3076678a8d0fe4c18d390bb85750351ddc825be8"
}
```

| Feld | Bedeutung |
|---|---|
| `status` | `ok` |
| `protocol` | Version der API, `1` für `/v1` |
| `version` | Version des Programms |
| `schema` | Schema-Version des Archivs (dieselbe wie bei [`status`](10-befehle.md#status)) |
| `archive_id` | Kennung des Archivs ([`archive_meta`](40-schema.md#archive_meta)); ändert sie sich, ist es ein anderes Archiv |
| `revision` | Stand des [Änderungszählers](40-schema.md#changed_rev); er steigt mit jeder Änderung |
| `timezone`, `day_start` | Zeitzone und Tagesgrenze aus der [Konfiguration](20-konfiguration.md), nach denen die Tage gezählt werden |
| `features` | die Endpunkte neben `health`, die dieser Server beantwortet, nach Name: immer `changes` und `worktime`, `tenants` nur, wenn Mandanten konfiguriert sind |
| `config_hash` | SHA-256 über alles in der Konfiguration, was Antworten ändert, ohne dass die Revision steigt: [`[[project]]`](20-konfiguration.md#project) (Name und Muster, in Reihenfolge), [`[[tenant]]`](20-konfiguration.md#tenant), [`[[account]]`](20-konfiguration.md#account) und `[accounts]`, `timezone`, `day_start` und [`[worktime]`](20-konfiguration.md#worktime) (`grid`, `rounding`, `scope`, die Kategorien, `max_gap`, `min_credit`). Farben, Beschreibungen und alles andere zählen nicht. Gerechnet über die gelesenen Werte in fester Form, darum gleich nach einem Neustart und unabhängig von Formatierung, Kommentaren und Reihenfolge der Schlüssel in der Datei; `serve` liest die Konfiguration beim Start, eine Änderung wirkt nach einem Neustart von `serve` |

Mit konfigurierten Mandanten nennt `features` auch den Endpunkt `tenants` (gegen das Demo-Archiv mit seinen Mandanten aus dem nächsten Abschnitt):

```json
  "features": [
    "changes",
    "tenants",
    "worktime"
  ]
```

`changes` steht immer da, auch ohne Mandanten in der Konfiguration: Ein Leser muss die Austrittsvermerke eines Mandanten auch dann noch abholen können, wenn der Mandant aus der Konfiguration gestrichen ist.

### `GET /v1/tenants` { #tenants }

Die Mandanten mit der Zahl ihrer Sessions, dazu die Prüfliste. Nur mit konfigurierten Mandanten ([`[[tenant]]`](20-konfiguration.md#tenant) oder `tenant` in [`[[account]]`](20-konfiguration.md#account)); ohne ist die Antwort `404` mit `kind` `not_found`, und `features` in `health` nennt `tenants` nicht. Keine Parameter.

Gegen das Demo-Archiv mit seinen Mandanten, dieselben Zahlen wie [`tenant list`](10-befehle.md#tenant-list):

```toml
[[account]]
id = "bbbbbbbb-0000-4000-8000-00000000000b"
tenant = "privat"

[[tenant]]
name = "acme"
match = ["~/src/kompass*"]

[[tenant]]
name = "globex"
match = "~/src/wetterwarte"

[[tenant]]
name = "privat"
match = ["~/dotfiles", "~/notizen", "~/src/fahrtenbuch", "/claude.ai/Reiseplanung"]

[[tenant]]
name = "hooli"
match = "/claude.ai/*"
```

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/tenants
{
  "tenants": [
    {
      "name": "acme",
      "sessions": 417
    },
    {
      "name": "globex",
      "sessions": 274
    },
    {
      "name": "hooli",
      "sessions": 0
    },
    {
      "name": "privat",
      "sessions": 262
    }
  ],
  "review": 2,
  "unassigned": 0,
  "revision": 2898
}
```

Der Chat im claude.ai-Projekt Reiseplanung passt zu Regeln von privat und hooli und steht deshalb auf der Prüfliste (`ambiguous`), ebenso der Chat ohne Projekt, zu dem keine Regel passt und dessen Login keinen Mandanten nennt (`no_match`). hooli hat keine eigene Session und steht mit `sessions` 0 in der Liste, wie bei `tenant list`.

| Feld | Bedeutung |
|---|---|
| `tenants` | je Mandant `name` und `sessions`, nach Name: jeder konfigurierte ([`[[tenant]]`](20-konfiguration.md#tenant) und `tenant` in [`[[account]]`](20-konfiguration.md#account)), auch ohne Session (dann 0), dazu jeder, der Sessions trägt, ohne konfiguriert zu sein (von Hand gesetzt oder aus der Konfiguration gestrichen); seit v1.17.1 auch die konfigurierten ohne Session ([#556](https://github.com/seletz/total-recall/issues/556)) |
| `review` | Sessions auf der Prüfliste: ohne Mandant, weil Regeln verschiedener Mandanten passen (`ambiguous`) oder nichts passt (`no_match`) |
| `unassigned` | Sessions weder zugeordnet noch auf der Prüfliste: noch nicht zugeordnet (vor dem ersten Einlesen mit Mandanten) oder von einem Host ohne Mandanten empfangen |
| `revision` | Stand des Änderungszählers, gelesen vor den Zahlen; sie sind mindestens so neu |

Die `sessions` der Mandanten, `review` und `unassigned` ergeben zusammen alle Sessions des Archivs (hier 955).

### `GET /v1/changes` { #changes }

Was sich bei einem Mandanten oder auf der Prüfliste geändert hat, in Seiten mit Cursor. Ein Leser holt damit alle Sessions eines Mandanten einmal ab und danach nur noch, was dazukam, sich änderte oder den Mandanten verließ; nach einer Pause des Rechners macht er am Cursor weiter.

| Parameter | Bedeutung |
|---|---|
| `tenant=NAME` | die Sessions dieses Mandanten; ein gültiger Name, den die Konfiguration nicht (mehr) kennt, liefert, was es von ihm gibt (auch nichts), keinen Fehler |
| `review=true` | stattdessen die Sessions der Prüfliste |
| `cursor=C` | weiter nach dem Cursor einer früheren Antwort; ohne: von vorn |
| `limit=N` | Einträge je Seite, Default 500, höchstens 5000 |

Genau eins von `tenant` und `review=true` ist Pflicht; beide, keins, `review` mit einem anderen Wert als `true`, ein ungültiger Name, ein `limit` außerhalb von 1–5000 oder ein Cursor, der nicht von dieser API stammt, sind `400` mit `kind` `usage`.

Die erste Seite von globex im Demo-Archiv, zwei Einträge:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock 'http://localhost/v1/changes?tenant=globex&limit=2'
{
  "tenant": "globex",
  "review": false,
  "changes": [
    {
      "op": "upsert",
      "reason": null,
      "revision": 1927,
      "session_id": "claude:7d1e0001-0001-4000-8000-000000000001",
      "session": {
        "id": "claude:7d1e0001-0001-4000-8000-000000000001",
        "harness": "claude",
        "parent_id": null,
        "title": "Sensorwerte glätten",
        "account": null,
        "tenant": "globex",
        "tenant_source": "rule",
        "review_reason": null,
        "review_candidates": [],
        "project": "wetterwarte",
        "project_key": "/home/mara/src/wetterwarte",
        "project_source": "git_root",
        "repo_path": "/home/mara/src/wetterwarte",
        "git_remote_url": "https://git.invalid/mara/wetterwarte",
        "started_at": "2026-05-04T07:02:00.000Z",
        "ended_at": "2026-05-04T08:36:00.000Z"
      }
    },
    {
      "op": "upsert",
      "reason": null,
      "revision": 1928,
      "session_id": "claude:7d1e0002-0002-4000-8000-000000000002",
      "session": {
        "id": "claude:7d1e0002-0002-4000-8000-000000000002",
        "harness": "claude",
        "parent_id": null,
        "title": "Dashboard-Layout",
        "account": null,
        "tenant": "globex",
        "tenant_source": "rule",
        "review_reason": null,
        "review_candidates": [],
        "project": "wetterwarte",
        "project_key": "/home/mara/src/wetterwarte",
        "project_source": "git_root",
        "repo_path": "/home/mara/src/wetterwarte",
        "git_remote_url": "https://git.invalid/mara/wetterwarte",
        "started_at": "2026-05-04T09:06:00.000Z",
        "ended_at": "2026-05-04T10:15:00.000Z"
      }
    }
  ],
  "next_cursor": "eyJ2IjoxLCJhIjoiZGUwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMGEwMDEiLCJyIjoxOTI4LCJzIjoiY2xhdWRlOjdkMWUwMDAyLTAwMDItNDAwMC04MDAwLTAwMDAwMDAwMDAwMiIsImIiOjI4OTh9",
  "has_more": true,
  "revision": 2898
}
```

| Feld | Bedeutung |
|---|---|
| `tenant` | der gelesene Mandant; `null` bei `review=true` |
| `review` | `true` bei der Prüfliste |
| `changes` | die Einträge, nach `revision`, dann `session_id`; eine leere Liste, wenn nichts Neues da ist |
| `next_cursor` | der Cursor für die nächste Anfrage; er geht nie zurück |
| `has_more` | `true`: es gibt weitere Einträge, sofort weiterlesen |
| `revision` | Stand des Änderungszählers, aus derselben Lesetransaktion wie die Seite |

Ein Eintrag hat `op`, `reason`, `revision`, `session_id` und `session`:

- `op` `upsert`: Die Session gehört jetzt zum Mandanten (bzw. steht auf der Prüfliste), `session` ist ihr Stand. `revision` ist ihre letzte Änderung, die der Session oder eines ihrer Events: neue Events, eine Korrektur (`reindex --actors`), ein neuer Titel oder eine neue Zuordnung lassen sie wieder erscheinen. `reason` ist `null`.
- `op` `remove`: Die Session hat den Mandanten (bzw. die Prüfliste) zur `revision` verlassen, `session` ist `null`. `reason` ist `tenant_changed` (neue Zuordnung, von Hand oder durch geänderte Regeln) oder `deleted` (die Session wurde gelöscht; das Archiv löscht heute keine Sessions, der Grund steht für später im Format).

Ein Leser wendet die Einträge in ihrer Reihenfolge an: `upsert` ersetzt seinen Stand der Session, `remove` entfernt ihn. Eine Session, die den Mandanten verlässt und später zurückkommt, erscheint als `remove` und danach als `upsert`.

Das Objekt `session` enthält keine Nachrichten und keine Rohzeilen. Ein unbekannter Wert ist `null`, `review_candidates` ist immer eine Liste.

| Feld | Bedeutung |
|---|---|
| `id`, `harness`, `parent_id` | ID der Session, Harness, bei einem Subagenten die Eltern-Session |
| `title` | der Titel wie in [`sessions`](10-befehle.md#sessions) (eigener Name, sonst KI-Titel, sonst Agent-Name) |
| `account` | das Login: sein Name aus der [Konfiguration](20-konfiguration.md#account), sonst `<account_id>/<organization_id>`; ein Subagent hat das seiner Eltern-Session; `null` ohne Login |
| `tenant`, `tenant_source` | Mandant und Herkunft (`rule`, `account`, `manual`); ein [Subagent](10-befehle.md#tenant-subagents) hat den Mandanten seiner Eltern-Session |
| `review_reason`, `review_candidates` | auf der Prüfliste der Grund (`ambiguous`, `no_match`) und bei `ambiguous` die Kandidaten |
| `project` | der Projektname wie bei [`stats --by project --json`](10-befehle.md#stats-period) (ein Verzeichnis ohne Repository als voller Pfad); `null` ohne Arbeitsverzeichnis und für [temporäre Verzeichnisse](20-konfiguration.md#temp-dirs), dann sind auch `project_key` und `project_source` `null` |
| `project_key` | die Identität des Projekts: der Name der [`[[project]]`](20-konfiguration.md#project)-Regel, die passt, sonst `repo_path`. Eine Regel über mehrere Roots ist ein Projekt, wie bei `stats --by project` |
| `project_source` | woher `project_key` kommt: `rule` (eine Regel), `git_root` oder `cwd` (ohne Repository) |
| `repo_path`, `git_remote_url` | Git-Root (ohne Repository das Arbeitsverzeichnis) und Remote-URL |
| `started_at`, `ended_at` | Start und Ende (UTC) |

Mit einer Regel über zwei Roots (`[[project]]` `name = "outdoor"`, `match = ["~/src/wetterwarte", "~/src/fahrtenbuch"]`) tragen die Sessions beider Repositories dasselbe Projekt, ohne Regel ist es der Pfad (je Session `repo_path`, `project`, `project_key`, `project_source`, gegen das Demo-Archiv):

```text
/home/mara/src/wetterwarte  outdoor             outdoor             rule
/home/mara/src/fahrtenbuch  outdoor             outdoor             rule
/home/mara/dotfiles         dotfiles            /home/mara/dotfiles  git_root
/home/mara/notizen          /home/mara/notizen  /home/mara/notizen  cwd
```

Subagenten erscheinen als eigene Einträge, denn sie haben einen eigenen Mandanten. Sessions, die weder einem Mandanten zugeordnet sind noch auf der Prüfliste stehen, erscheinen nirgends.

**Cursor.** Der Cursor ist ein undurchsichtiger Text; er nennt das Archiv, die Position (Revision und Session-ID des letzten Eintrags) und die Basis, den Stand, an dem der Durchlauf des Lesers begann. Ein Durchlauf ist die Folge von Seiten bis `has_more: false`; ohne Cursor ist die Basis die Revision der Antwort, und jeder Folgecursor behält sie. Endet ein Durchlauf, wird die Basis des `next_cursor` die Revision dieser Antwort. Das gilt auch für eine leere Seite: Sie behält die Position, ihr `next_cursor` ist trotzdem ein anderer Text als der übergebene. Wer regelmäßig nachfragt, hält damit seine Basis aktuell, auch wenn bei seinem Mandanten nichts passiert:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock 'http://localhost/v1/changes?tenant=globex&cursor=…'
{
  "tenant": "globex",
  "review": false,
  "changes": [],
  "next_cursor": "eyJ2IjoxLCJhIjoiZGUwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMGEwMDEiLCJyIjoyODcwLCJzIjoiY3J1c2g6Y2FsbC1yYWluLTMiLCJiIjoyODk4fQ",
  "has_more": false,
  "revision": 2898
}
```

Ordnet jemand eine Session von globex einem anderen Mandanten zu (hier `tenant set 7d1e02cd acme`), bekommt der Leser von globex mit seinem Cursor einen Austrittsvermerk, der Leser von acme ein `upsert` der Session:

```json
{
  "tenant": "globex",
  "review": false,
  "changes": [
    {
      "op": "remove",
      "reason": "tenant_changed",
      "revision": 2900,
      "session_id": "claude:7d1e02cd-02cd-4000-8000-0000000002cd",
      "session": null
    }
  ],
  "next_cursor": "eyJ2IjoxLCJhIjoiZGUwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMGEwMDEiLCJyIjoyOTAwLCJzIjoiY2xhdWRlOjdkMWUwMmNkLTAyY2QtNDAwMC04MDAwLTAwMDAwMDAwMDJjZCIsImIiOjI5MDB9",
  "has_more": false,
  "revision": 2900
}
```

**Abgelaufener Cursor.** Die Antwort ist `410` mit `kind` `cursor_expired`, und der Leser liest von vorn (ohne Cursor), wenn

- der Cursor von einem anderen Archiv stammt (eine andere `archive_id`),
- seine Position über der aktuellen Revision liegt (das Archiv wurde aus einem älteren Backup zurückgeholt), oder
- seine Basis unter dem Stand liegt, bis zu dem die Austrittsvermerke aufgeräumt wurden ([`maintenance --prune-tenant-exits`](10-befehle.md#maintenance)): Der Durchlauf begann, bevor Vermerke gelöscht wurden, die er vielleicht noch nicht gesehen hat.

```json
{
  "error": {
    "kind": "cursor_expired",
    "message": "the exits up to revision 2900 were pruned after this pass began (2898); read from the beginning"
  }
}
```

Ein Lesen von vorn läuft nach einem Aufräumen nie ab, denn seine Basis ist der Stand der ersten Antwort. Die Austrittsvermerke hält das Archiv unbefristet; nur die Wartung räumt sie auf.
### `GET /v1/worktime` { #worktime }

Die Arbeitszeit **eines Mandanten** je Tag und Projekt, für einen Zeitraum von höchstens 92 Tagen. Gerechnet wird wie bei [`stats --worktime --tenant NAME`](10-befehle.md#stats-worktime): erst nach dem Mandanten gefiltert, dann aus den eigenen Nachrichten in seinen Sessions, mit den Einstellungen aus [`[worktime]`](20-konfiguration.md#worktime); beide rufen dieselbe Funktion, die Zahlen sind gleich (ein Test vergleicht sie). Sessions anderer Mandanten zählen weder für die Zeit noch für die Revision. Darum ist die Zeit je Mandant [nicht additiv](../explanation/mandanten-leser.md#die-zeit-je-mandant-ist-nicht-additiv): Die Antworten aller Mandanten zusammen ergeben nicht die Arbeitszeit ohne Filter. Den Endpunkt gibt es immer (ab Schema v16), auch ohne konfigurierte Mandanten.

| Parameter | Bedeutung |
|---|---|
| `tenant` | Pflicht: der Name des Mandanten, Buchstaben, Ziffern, `.`, `_` und `-` (sonst `400` `usage`). Jeder gültige Name wird beantwortet: Ein Mandant ohne Sessions, auch einer, den die Konfiguration nicht oder nicht mehr kennt, hat Tage mit 0, so wie `/v1/changes` für ihn nichts liefert; wer einen Mandanten aus der Konfiguration streicht, sieht seine Tage weiter, bis die Sessions anderswo liegen |
| `from`, `to` | Pflicht: erster und letzter Tag, `YYYY-MM-DD` in der konfigurierten Zeitzone, ein Tag beginnt um `day_start`; `to` nicht vor `from`, höchstens 92 Tage (sonst `400` `usage`) |

Gegen das Demo-Archiv mit seinen Mandanten:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock 'http://localhost/v1/worktime?tenant=acme&from=2026-10-27&to=2026-10-28'
{
  "tenant": "acme",
  "from": "2026-10-27",
  "to": "2026-10-28",
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "grid_seconds": 900,
  "rounding": "up",
  "rounding_scope": "category",
  "revision": 2898,
  "days": [
    {
      "day": "2026-10-27",
      "raw_seconds": 11325,
      "rounded_seconds": 11700,
      "revision": 2860,
      "projects": [
        {
          "project": "kompass",
          "project_key": "/home/mara/src/kompass",
          "project_source": "git_root",
          "repo_path": "/home/mara/src/kompass",
          "repo_paths": [
            "/home/mara/src/kompass"
          ],
          "sessions": 5,
          "raw_seconds": 11325,
          "rounded_seconds": 11700
        }
      ]
    },
    {
      "day": "2026-10-28",
      "raw_seconds": 10335,
      "rounded_seconds": 10800,
      "revision": 2667,
      "projects": [
        {
          "project": "kompass",
          "project_key": "/home/mara/src/kompass",
          "project_source": "git_root",
          "repo_path": "/home/mara/src/kompass",
          "repo_paths": [
            "/home/mara/src/kompass"
          ],
          "sessions": 8,
          "raw_seconds": 10335,
          "rounded_seconds": 10800
        }
      ]
    }
  ],
  "raw_seconds": 21660,
  "rounded_seconds": 22500
}
```

Dieselben Tage in der CLI:

```console
$ total-recall stats --worktime --tenant acme --since 2026-10-27 --until 2026-10-28
2026-10-27 04:00 – 2026-10-29 03:59 (Europe/Berlin, day starts 04:00, human events of tenant acme only)
gaps up to 20m count in full, longer ones 3m · rounded up to 15m per category and day · holidays Baden-Württemberg
a lower bound: meetings and work without an agent leave no messages

DATE        DAY  CATEGORY  RAW    ROUNDED  HOLIDAY
2026-10-27  Tue  kompass   3h08m  3h15m    -
2026-10-28  Wed  kompass   2h52m  3h00m    -

CATEGORY  RAW    ROUNDED  DAYS
kompass   6h01m  6h15m    2
total     6h01m  6h15m    2
```

| Feld | Bedeutung |
|---|---|
| `tenant`, `from`, `to` | wie angefragt |
| `timezone`, `day_start` | Zeitzone und Tagesgrenze, nach denen die Tage gezählt werden |
| `grid_seconds`, `rounding`, `rounding_scope` | das Raster der Rundung (0 = keine), die Richtung (`up`, `down`, `nearest`) und was gerundet wird (`category`: die Summe je Kategorie und Tag; `project`: jedes Projekt) |
| `revision` | Stand des Änderungszählers, gelesen vor allem anderen |
| `days` | jeder Tag des Zeitraums in Reihenfolge, auch ohne Zeit (dann `raw_seconds` und `rounded_seconds` 0, keine Projekte und, ohne Events und Austrittsvermerke an dem Tag, `revision` 0) |
| `days[].raw_seconds`, `rounded_seconds` | die angerechnete und die zu buchende Zeit des Tages, gleich dem Tag von `stats --worktime --tenant` |
| `days[].revision` | die höchste Revision dessen, woraus der Tag des Mandanten gerechnet ist: der Events des Tages in Sessions, die jetzt beim Mandanten sind, der Zuordnung dieser Sessions (Einfügen, Wechsel von Mandant oder Projekt, bei Subagenten auch der Eltern-Session; seit Schema v17 nicht mehr ein neuer Titel oder ein neues Ende, [#561](https://github.com/seletz/total-recall/issues/561)), und der Austrittsvermerke des Mandanten für Sessions mit Events an dem Tag (die Session gehört inzwischen woanders hin). 0 für einen Tag ohne all das. Ein Leser, der für einen Tag eine kleinere Revision kennt, liest ihn neu; ein Wechsel des Mandanten erhöht sie beim alten und beim neuen |
| `days[].projects` | je Projekt mit Zeit am Tag `project` (Name wie bei `stats --by project`), `project_key`, `project_source`, `repo_path`, `repo_paths`, `sessions` (Sessions mit eigenen Nachrichten), `raw_seconds` und `rounded_seconds` (das Projekt allein gerundet) |
| `project_key` | die **Identität** des Projekts: der Name der [`[[project]]`](20-konfiguration.md#project)-Definition, die trifft, sonst `repo_path`. Eine Definition über mehrere Verzeichnisse ist ein Projekt, wie bei `stats --by project` |
| `project_source` | woher `project_key` kommt: `rule` (eine Definition), `git_root` (das Git-Root der Sessions) oder `cwd` (ihr Arbeitsverzeichnis, ohne Repository) |
| `repo_path` | das Git-Root, sonst das Arbeitsverzeichnis; `null` bei `project_source` `rule`, denn eine Definition kann mehrere Verzeichnisse umfassen |
| `repo_paths` | die Git-Roots bzw. Arbeitsverzeichnisse, die an dem Tag Zeit beigetragen haben, sortiert; bei `git_root` und `cwd` genau eines, dasselbe wie `repo_path`, bei einer Definition eines oder mehrere |
| `raw_seconds`, `rounded_seconds` | die Summe der Tage |

Zeit ohne Projekt (ohne Arbeitsverzeichnis oder in [`temp_dirs`](20-konfiguration.md#temp-dirs)) steht als ein Eintrag mit `project` `(no project)`, leerem `project_key` und `project_source` und `repo_path` `null`; `repo_paths` nennt die Verzeichnisse, die beigetragen haben.

Die `raw_seconds` der Projekte ergeben die des Tages. Ihre `rounded_seconds` ergeben die des Tages nur mit `rounding_scope` `project`; mit `category` wird die Summe je Kategorie einmal gerundet, dann zählt `rounded_seconds` des Tages.

**Konfiguration geändert.** Eine neue Regel für Projekte oder Mandanten, andere `temp_dirs`, eine andere Zeitzone oder Tagesgrenze, andere Einstellungen der Arbeitszeit ändern Antworten, ohne dass die Revision des Archivs steigt: Ein Projekt heißt anders, eine Session gehört zu einem anderen Tag, eine Rundung fällt anders aus. Ein Leser merkt sich darum auch `config_hash` aus `health`; ändert er sich, verwirft er, was er sich gemerkt hat, und liest von vorn. Das gilt besonders für die Regeln aus [`[[project]]`](20-konfiguration.md#project): Sie wirken beim Lesen, die Revision eines Tages steigt durch sie nie.

## Fehler { #fehler }

Ein Fehler ist ein Objekt mit `kind` und `message`, der HTTP-Status folgt aus `kind`:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/sessions
{
  "error": {
    "kind": "not_found",
    "message": "no endpoint /v1/sessions"
  }
}
```

| `kind` | Status | Wann |
|---|---|---|
| `usage` | 400 | ungültige oder unbekannte Parameter (`unknown parameter "tenant" for /v1/tenants`) |
| `unauthorized` | 401 | Token fehlt oder falsch (nur über TCP) |
| `forbidden` | 403 | `Host`-Header nicht erlaubt (nur über TCP) |
| `not_found` | 404 | unbekannter Pfad oder unbekanntes Objekt |
| `method` | 405 | eine andere Methode als `GET` oder `HEAD`; die Antwort hat `Allow: GET, HEAD` |
| `cursor_expired` | 410 | ein Cursor, der sich nicht fortsetzen lässt |
| `busy` | 503 | das Archiv ist von einem Schreiber gesperrt (Wartung, Migration); später erneut versuchen |
| `schema` | 503 | das Archiv hat ein anderes Schema als das Programm, siehe oben |
| `internal` | 500 | alles andere; die Einzelheiten stehen nur im Log von `serve` |

## Stabilität

Innerhalb von `/v1` kommen Felder und Endpunkte nur dazu; ein Client ignoriert Felder, die er nicht kennt. Ein Bruch bekommt `/v2` neben `/v1` ([Versionierung](60-versionierung.md)).

## In der TUI

Die API hat kein Gegenstück in der TUI, sie ist für Programme. Was `health` meldet, zeigt die TUI in der Ansicht **4 config** auf der Seite **status**: Schema, Archiv-ID und Host (Zeile `host`), Zeitzone und Tagesgrenze stehen auf der Seite **settings**. Die Zahlen von `tenants`, die Prüfliste und die Zuordnungen von Hand zeigt die Seite [**tenants**](30-tui.md#tenants); was `changes` einem Leser liefert, sind dieselben Sessions mit ihrem Änderungsstand, den die TUI nicht zeigt. Die Zeit, die `worktime` je Tag liefert, zeigt die Tagesansicht der Aktivität mit dem Filter `tenant:` ([Mandanten in der TUI](30-tui.md#mandanten)). Das Aufräumen der Austrittsvermerke (`maintenance --prune-tenant-exits`) gibt es nur auf der Kommandozeile.
