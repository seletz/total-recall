---
title: Web-API
icon: lucide/plug
---
# Web-API

`total-recall serve` beantwortet HTTP-Anfragen mit JSON unter `/v1`, für Werkzeuge auf demselben Rechner, etwa einen persönlichen Assistenten oder eine Statusleiste ([#521](https://github.com/seletz/total-recall/issues/521)). Das Archiv ist dabei **nur lesend** geöffnet; die API schreibt nichts, Hooks, `ingest` und `maintenance` laufen daneben weiter. Nachrichten, Tool-Aufrufe und Rohzeilen gibt sie nicht heraus.

Seit v1.17.0. Dieser Stand hat `/v1/health` und `/v1/tenants` (die [Mandanten](20-konfiguration.md#tenant)), über einen Unix-Socket oder, nur per Konfiguration, über TCP mit Token; die Änderungsabfrage und die Arbeitszeit je Mandant folgen in v1.17.0 ([#522](https://github.com/seletz/total-recall/issues/522)). Welche Endpunkte ein Server beantwortet, nennt `features` in der Antwort von `health`.

## Starten

```sh
total-recall serve
total-recall serve --socket ~/run/total-recall.sock
```

`serve` lauscht auf einem **Unix-Socket mit den Rechten `0600`**: Nur der eigene Benutzer kann sich verbinden, ein Token braucht es nicht. Der Pfad ist `--socket`, sonst [`[serve] socket`](20-konfiguration.md#serve), sonst `serve.sock` im Verzeichnis der Datenbank. Liegt dort ein Socket, den kein laufender Server mehr bedient, ersetzt `serve` ihn; antwortet einer, bricht `serve` ab (`serve runs already`). Beim Beenden (++ctrl+c++, `SIGTERM`) entfernt `serve` den Socket. Gegen das Demo-Archiv:

```text
$ total-recall serve
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock, archive /home/mara/.local/share/total-recall/archive.db (schema v15)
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
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock and http://127.0.0.1:8788 (token), archive /home/mara/.local/share/total-recall/archive.db (schema v15)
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
  "version": "1.17.0",
  "schema": 15,
  "archive_id": "de00000000000000000000000000a001",
  "revision": 2885,
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "features": []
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
| `features` | die Endpunkte neben `health`, die dieser Server beantwortet, nach Name; `tenants` nur, wenn Mandanten konfiguriert sind. Leer: nur `health` |

Mit konfigurierten Mandanten nennt `features` den Endpunkt `tenants` (gegen das Demo-Archiv mit seinen Mandanten aus dem nächsten Abschnitt):

```json
  "features": [
    "tenants"
  ]
```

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
      "sessions": 414
    },
    {
      "name": "globex",
      "sessions": 274
    },
    {
      "name": "privat",
      "sessions": 261
    }
  ],
  "review": 2,
  "unassigned": 0,
  "revision": 2885
}
```

Der Chat im claude.ai-Projekt Reiseplanung passt zu Regeln von privat und hooli und steht deshalb auf der Prüfliste (`ambiguous`), ebenso der Chat ohne Projekt, zu dem keine Regel passt und dessen Login keinen Mandanten nennt (`no_match`). hooli hat keine eigene Session und fehlt deshalb in der Liste (anders als bei `tenant list`, das konfigurierte Mandanten mit 0 zeigt).

| Feld | Bedeutung |
|---|---|
| `tenants` | je Mandant mit mindestens einer Session `name` und `sessions`, nach Name; eine leere Liste, solange keiner eine hat |
| `review` | Sessions auf der Prüfliste: ohne Mandant, weil Regeln verschiedener Mandanten passen (`ambiguous`) oder nichts passt (`no_match`) |
| `unassigned` | Sessions weder zugeordnet noch auf der Prüfliste: noch nicht zugeordnet (vor dem ersten Einlesen mit Mandanten) oder von einem Host ohne Mandanten empfangen |
| `revision` | Stand des Änderungszählers, gelesen vor den Zahlen; sie sind mindestens so neu |

Die `sessions` der Mandanten, `review` und `unassigned` ergeben zusammen alle Sessions des Archivs (hier 951).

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

Die API hat kein Gegenstück in der TUI, sie ist für Programme. Was `health` meldet, zeigt die TUI in der Ansicht **4 config** auf der Seite **status**: Schema, Archiv-ID und Host (Zeile `host`), Zeitzone und Tagesgrenze stehen auf der Seite **settings**.
