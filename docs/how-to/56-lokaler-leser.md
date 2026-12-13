---
title: Einen lokalen Leser anbinden
icon: lucide/plug-zap
---
# Einen lokalen Leser anbinden

Ein Werkzeug auf demselben Rechner, etwa ein persönlicher Assistent oder eine Statusleiste, soll je Auftraggeber sehen, welche Sessions es gibt und wie viel Zeit angefallen ist. Dieses Rezept richtet dafür Mandanten ein, startet die lesende [Web-API](../reference/17-web-api.md) und zeigt, wie ein Leser sie abfragt. Das *Warum* (Prüfliste, Revisionen, Austrittsvermerke) steht in [Mandanten und lokale Leser](../explanation/mandanten-leser.md). Alle Ausgaben stammen aus dem Demo-Archiv mit seinen Mandanten.

## 1. Mandanten einrichten

Ein Mandant kommt aus Regeln (`[[tenant]]`, Muster wie bei [`[[project]]`](../reference/20-konfiguration.md#project)) oder aus dem Login (`tenant` in [`[[account]]`](../reference/20-konfiguration.md#account)). Im Demo-Archiv:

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

Das nächste `total-recall ingest --all` (oder der nächste Hook) ordnet alle Sessions zu, auch die alten. Danach:

```console
$ total-recall tenant list
TENANT    SESSIONS  
acme      414       
globex    274       
hooli     0         
privat    261       
(review)  2         tenant review lists them
total     951       
$ total-recall tenant review
START             ID        NAME                       REPO          REASON     CANDIDATES
2026-10-06 12:15  c3e6a9d2  Rezept für sechs Personen  claude.ai     no_match   
2026-09-17 21:10  b7d2f5a8  Herbstwanderung planen     Reiseplanung  ambiguous  hooli, privat
```

Zwei Sessions stehen auf der Prüfliste: Der Chat „Herbstwanderung planen“ passt zu den Regeln von hooli und privat, der Chat ohne Projekt zu keiner. Ein Leser sieht sie nur als Zahl (`review`) und hält sie zurück, bis sie zugeordnet sind. Zuordnen geht nur im Archiv, von Hand mit [`tenant set`](../reference/10-befehle.md#tenant-set) oder in der TUI (siehe unten):

```sh
total-recall tenant set b7d2f5a8 privat
```

Wer die Regeln ändert, ordnet danach alle Sessions neu zu: `total-recall tenant recompute`. Zuordnungen von Hand bleiben dabei.

## 2. `serve` starten

```console
$ total-recall serve
serve: listening on unix:/home/mara/.local/share/total-recall/serve.sock, archive /home/mara/.local/share/total-recall/archive.db (schema v17)
```

`serve` läuft, bis ++ctrl+c++ oder `SIGTERM` kommt; es öffnet das Archiv nur lesend, Hooks und Wartung laufen daneben weiter. Den Socket kann nur der eigene Benutzer öffnen. Ein Werkzeug, das keinen Unix-Socket öffnen kann, bekommt per Konfiguration zusätzlich eine Adresse auf `127.0.0.1` mit Token: [Über TCP mit Token](../reference/17-web-api.md#tcp). Dauerhaft läuft `serve` am besten als Benutzerdienst des Systems (launchd unter macOS, ein systemd-User-Dienst unter Linux), mit derselben Befehlszeile.

## 3. Den Server prüfen

Ein Leser fragt zuerst `health`:

```console
$ curl --unix-socket ~/.local/share/total-recall/serve.sock http://localhost/v1/health
{
  "status": "ok",
  "protocol": 1,
  "version": "1.17.1",
  "schema": 16,
  "archive_id": "de00000000000000000000000000a001",
  "revision": 2885,
  "timezone": "Europe/Berlin",
  "day_start": "04:00",
  "features": [
    "changes",
    "tenants",
    "worktime"
  ],
  "config_hash": "5e53062292c576789caf8f59382204bc063b2db22f2957bd30fd031ed58b1573"
}
```

- `features` sagt, welche Endpunkte es gibt. Ohne `tenants` sind keine Mandanten konfiguriert; der Leser zeigt dann keine Mandanten an statt eines Fehlers. `worktime` steht immer da.
- `archive_id` merkt sich der Leser. Ändert sie sich, ist es ein anderes Archiv (etwa nach einem Umzug auf einen neuen Rechner), und alles Gemerkte gilt nicht mehr.
- `timezone` und `day_start` sagen, wie das Archiv Tage zählt: Ein Tag beginnt hier um 04:00 in Europe/Berlin. Wer Tage anfragt, meint diese Tage.
- `config_hash` merkt sich der Leser ebenfalls. Er ändert sich, wenn jemand die Regeln für Projekte oder Mandanten, die Logins, die Zeitzone, die Tagesgrenze oder die Einstellungen der Arbeitszeit ändert (und `serve` neu startet): Dann ändern sich Antworten, ohne dass eine Revision steigt. Der Leser verwirft dann alles Gemerkte, auch die Cursor, und liest von vorn.

## 4. Die Mandanten lesen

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
      "name": "hooli",
      "sessions": 0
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

Die Zahlen sind dieselben wie bei `tenant list`, auch hooli steht da, mit 0 Sessions: Er ist konfiguriert, hat aber noch keine. So unterscheidet ein Leser einen frisch eingetragenen Mandanten von einem Tippfehler im Namen, den die Liste nicht kennt. `review` ist die Prüfliste, `unassigned` sind Sessions, über die noch nichts entschieden ist. Ein Leser zeigt `review` und `unassigned` als Hinweis an, nicht als Fehler.

## 5. Die Sessions eines Mandanten abholen

`/v1/changes` liefert die Sessions eines Mandanten in Seiten, und danach nur noch, was sich geändert hat. Der erste Abruf ohne Cursor (hier mit `jq` gekürzt auf die Felder, die der Ablauf braucht):

```console
$ curl -s --unix-socket ~/.local/share/total-recall/serve.sock 'http://localhost/v1/changes?tenant=globex&limit=2' \
    | jq -c '{has_more, revision, changes: [.changes[] | {op, revision, session_id, title: .session.title}]}'
{"has_more":true,"revision":2885,"changes":[{"op":"upsert","revision":1918,"session_id":"claude:7d1e0001-0001-4000-8000-000000000001","title":"Sensorwerte glätten"},{"op":"upsert","revision":1919,"session_id":"claude:7d1e0002-0002-4000-8000-000000000002","title":"Dashboard-Layout"}]}
```

Jeder Eintrag ist ein `upsert` (die Session mit ihrem Stand: Titel, Login, Projekt, Zeiten) oder ein `remove` (sie gehört nicht mehr zum Mandanten). Der Leser wendet sie in ihrer Reihenfolge an und fragt mit `next_cursor` weiter, solange `has_more` `true` ist. Für globex sind es im Demo-Archiv 274 Einträge, je Session einer. Danach merkt er sich den letzten `next_cursor`. Ist nichts Neues da, kommt eine leere Seite mit demselben Cursor zurück:

```console
$ curl -s --unix-socket ~/.local/share/total-recall/serve.sock "http://localhost/v1/changes?tenant=globex&cursor=$CURSOR" \
    | jq -c '{changes, has_more}'
{"changes":[],"has_more":false}
```

Ordnet jemand eine Session von globex einem anderen Mandanten zu, während `serve` läuft:

```console
$ total-recall tenant set 7d1e0001-0001-4000-8000-000000000001 acme
claude:7d1e0001-0001-4000-8000-000000000001: acme (manual) (was globex (rule))
```

bekommt der Leser von globex beim nächsten Abruf mit seinem Cursor einen Austrittsvermerk und der Leser von acme die Session:

```console
$ curl -s --unix-socket ~/.local/share/total-recall/serve.sock "http://localhost/v1/changes?tenant=globex&cursor=$CURSOR" \
    | jq -c '{has_more, changes: [.changes[] | {op, reason, revision, session_id, session}]}'
{"has_more":false,"changes":[{"op":"remove","reason":"tenant_changed","revision":2887,"session_id":"claude:7d1e0001-0001-4000-8000-000000000001","session":null}]}
$ curl -s --unix-socket ~/.local/share/total-recall/serve.sock "http://localhost/v1/changes?tenant=acme&cursor=$ACME_CURSOR" \
    | jq -c '{has_more, changes: [.changes[] | {op, reason, revision, session_id, tenant: .session.tenant, tenant_source: .session.tenant_source}]}'
{"has_more":false,"changes":[{"op":"upsert","reason":null,"revision":2886,"session_id":"claude:7d1e0001-0001-4000-8000-000000000001","tenant":"acme","tenant_source":"manual"}]}
```

Der Cursor ist undurchsichtig; der Leser speichert ihn unverändert je Mandant und gibt ihn so zurück. Er überlebt Neustarts von `serve` und Pausen des Rechners. Die Sessions der Prüfliste holt der Leser genauso mit `review=true` statt `tenant=…`, in seine Quarantäne. Alle Felder und Regeln des Cursors: [`/v1/changes`](../reference/17-web-api.md#changes).

## 6. Die Arbeitszeit eines Mandanten lesen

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
  "revision": 2885,
  "days": [
    {
      "day": "2026-10-27",
      "raw_seconds": 11325,
      "rounded_seconds": 11700,
      "revision": 2851,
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
      "revision": 2658,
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

Die Werte sind dieselben wie `total-recall stats --worktime --tenant acme --since 2026-10-27 --until 2026-10-28` (3h08m roh und 3h15m gerundet am 27.). Die Zeit gilt für diesen Mandanten allein: Wer die Zeiten aller Mandanten addiert, bekommt nicht die Arbeitszeit des Tages ohne Filter ([nicht additiv](../explanation/mandanten-leser.md#die-zeit-je-mandant-ist-nicht-additiv)). Höchstens 92 Tage je Anfrage; für einen längeren Zeitraum fragt der Leser in Stücken. Jeder gültige Name wird beantwortet: Ein Mandant ohne Sessions, auch einer, der aus der Konfiguration gestrichen wurde, hat Tage mit 0.

**Nachladen nach Revision.** Der Leser merkt sich je Mandant und Tag die `revision` aus `days`. Beim nächsten Abruf (etwa alle paar Minuten, oder wenn `revision` in `health` gestiegen ist) fragt er denselben Zeitraum und übernimmt nur die Tage, deren Revision höher ist als gemerkt. Steigt sie, kann sich die Zeit des Tages geändert haben: eine neue Nachricht an diesem Tag, eine Korrektur der Akteure (`reindex --actors`), eine Session mit Events an dem Tag, die den Mandanten oder das Projekt gewechselt hat. Wechselt eine Session von acme zu privat, steigt die Revision ihrer Tage bei **beiden**, die Zeit sinkt bei acme und steigt bei privat. Ein neuer Titel oder ein neues Ende einer Session hebt keinen Tag (seit Schema v17, [#561](https://github.com/seletz/total-recall/issues/561)): Eine lange Session, an der jemand über Wochen weiterarbeitet, lässt bei jeder neuen Nachricht nur deren Tag neu lesen, nicht alle Tage, an denen sie Events hat. Eine geänderte Regel für Projekte hebt keine Revision; dafür ändert sich `config_hash` (siehe oben).

## 7. Fehler behandeln

| Antwort | Was der Leser tut |
|---|---|
| `503` `busy` | das Archiv ist gerade gesperrt (Wartung); in einigen Sekunden erneut |
| `503` `schema` | eine Migration steht an (oder `total-recall` ist älter als das Archiv); später erneut, `serve` muss nicht neu starten |
| `404` `not_found` bei `/v1/tenants` | keine Mandanten konfiguriert; `features` in `health` nennt dann `tenants` nicht |
| `410` `cursor_expired` | der Cursor lässt sich nicht fortsetzen (ein anderes Archiv, eine Wartung hat Austrittsvermerke aufgeräumt, die er noch gebraucht hätte); den gemerkten Stand des Mandanten verwerfen und ohne Cursor von vorn lesen |
| `400` `usage` | ein Fehler im Aufruf (Tag im falschen Format, mehr als 92 Tage, unbekannter Parameter); nicht wiederholen |

Jeder Fehler ist ein Objekt `{"error":{"kind":…,"message":…}}`; die vollständige Liste steht unter [Fehler](../reference/17-web-api.md#fehler).

## In der TUI

Die API selbst ist für Programme und hat kein Gegenstück in der TUI. Die Mandanten und die Prüfliste stehen in der Ansicht **4 config** auf der Seite **tenants** (++tab++ wechselt die Seiten, oder ein Klick auf `tenants` in der Umschaltzeile unter dem Kopf): je Mandant die Zahl seiner Sessions, darunter die Prüfliste mit Grund und Kandidaten, dieselben Zahlen wie `tenant list` und `/v1/tenants`.

![Config, Seite Tenants: die Mandanten mit ihren Sessions, darunter die Prüfliste mit Grund und Kandidaten](../assets/screenshots/config-tenants.png)

*Seite Tenants: die Mandanten mit ihren Sessions, darunter die Prüfliste*

++down++ (`j`), das Mausrad oder ein Klick markiert eine Session der Prüfliste; ++enter++ oder ein zweiter Klick öffnet die Wahl des Mandanten, die Kandidaten zuerst; ++left++/++right++ oder ein Klick wählt einen Namen, ++enter++ nimmt ihn:

![Config, Seite Tenants: enter auf dem mehrdeutigen Chat wählt den Mandanten, die Kandidaten zuerst](../assets/screenshots/config-tenants-pick.png)

*Die Wahl des Mandanten für „Herbstwanderung planen“*

Vor dem Schreiben fragt die Seite nach; `y` ordnet zu wie `tenant set`, ++esc++ bricht ab:

![Config, Seite Tenants: vor dem Schreiben ins Archiv fragt die Seite nach](../assets/screenshots/config-tenants-confirm.png)

*Die Rückfrage vor dem Schreiben ins Archiv*

Danach steht die Session unter `SET BY HAND`, und `review` in `/v1/tenants` ist um eins kleiner. Die Zeit je Mandant zeigt die TUI in der Statistik (Dimension `tenant`, wie `stats --by tenant`) und in der Aktivität mit dem Filter `tenant:` (`T`); die Tagesansicht rechnet die gebuchte Zeit dann wie `/v1/worktime` erst gefiltert, dann gerechnet ([Mandanten in der TUI](../reference/30-tui.md#mandanten)).
