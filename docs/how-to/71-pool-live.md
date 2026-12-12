---
title: Agenten-Pool live abgleichen
icon: lucide/radio-tower
---
# Agenten-Pool live abgleichen

!!! warning "Experimentell"
    Der Live-Abgleich ist noch nicht freigegeben. Die Befehle `push` und `receive` stehen nicht in der Hilfe und laufen nur mit der Umgebungsvariable `TOTAL_RECALL_EXPERIMENTAL=sync`. Format und Optionen können sich bis zur Freigabe ändern.

Mit dem [Pool-Verzeichnis](69-pool-verzeichnis.md) liefert jeder Rechner einmal am Tag eine Kopie seines Archivs ab. Der Live-Abgleich liefert laufend: Jeder Host schickt nach jedem Hook, was in seinem Archiv neu ist, an eine **Zentrale**. Die Zentrale schreibt alles in ein eigenes Archiv und merkt sich je Session, von welchem Host sie kam. Dort lässt sich der ganze Pool mit denselben Befehlen und derselben TUI auswerten wie ein einzelnes Archiv.

- Die Hosts bleiben, wie sie sind: Die Hooks schreiben ins lokale Archiv, das lokale Archiv ist der Puffer. Ist die Zentrale nicht erreichbar, geht nichts verloren; der nächste Push liefert nach.
- Auf der Zentrale läuft ein Dienst, `total-recall receive`. Er ist der einzige Netzdienst von total-recall und nur dort nötig.
- Übertragen wird über HTTPS. Jeder Host hat ein eigenes Token; die Zentrale speichert nur dessen SHA-256.

Was dabei den Rechner verlässt, steht unter [Datenschutz](../explanation/datenschutz.md#live-abgleich).

## Voraussetzungen

- Auf allen Rechnern dieselbe Version von total-recall, Schema v13 oder neuer (`total-recall status`, Zeile `schema`). Bei einem Update immer **zuerst die Zentrale** aktualisieren: Sie lehnt Lieferungen eines neueren Schemas ab, die Hosts liefern dann nach.
- Jeder Host hat einen eigenen Namen ([Host benennen](68-host-benennen.md)).
- Die Uhren aller Rechner laufen synchron (NTP). Die Zentrale erkennt Eingaben, die eine Session auf einem Host an eine Session auf einem anderen Host geschickt hat, über ein Zeitfenster von 120 s; sie warnt ab 30 s Abweichung.
- Für HTTPS ein Zertifikat für den Namen der Zentrale, oder ein TLS-Proxy davor (Caddy, nginx).

## Zentrale einrichten

Auf dem Rechner, der die Zentrale wird, für jeden Host ein Token erzeugen. `--token-file` schreibt es in eine neue Datei mit Modus 0600, ohne die Option zeigt der Befehl es einmal an:

```sh
export TOTAL_RECALL_EXPERIMENTAL=sync
total-recall receive host add host-a --token-file host-a.token
total-recall receive host add host-b
```

```text
host-a: token written to host-a.token (mode 0600); copy it to the host as its [central] token_file
host-b: WI9pAA_ctJULVOFxfxMqGU_i1Vtm-WMAQjL1wlGXFBg
The token is shown this once. Put it on the host in the file of [central] token_file (mode 0600).
```

Die Tokens stehen nur als Hash in der Hosts-Datei (`~/.config/total-recall/hosts`, mit `--hosts` eine andere):

```sh
total-recall receive host list
```

```text
HOST    TOKEN SHA-256
host-a  dc2d00f4392b…
host-b  7141ccc9b697…
```

Dann den Empfänger starten, mit Zertifikat und Schlüssel:

```sh
total-recall receive --listen 0.0.0.0:8787 --tls-cert /etc/total-recall/cert.pem --tls-key /etc/total-recall/key.pem
```

```text
receive: listening on https://[::]:8787 for 2 hosts, archive /home/mara/.local/share/total-recall/archive.db (schema v16)
```

Steht ein TLS-Proxy davor, lauscht `receive` nur lokal und ohne eigenes TLS: `--listen 127.0.0.1:8787 --no-tls`. Ob er antwortet, zeigt der Health-Endpunkt (ohne Token):

```sh
curl https://central.example:8787/v1/health
```

```json
{"status":"ok","protocol":1,"schema":16}
```

Die Zentrale schreibt in ihr normales Archiv (Konfiguration `db`). Sie kann zugleich selbst Host sein und ihre eigenen Sessions einlesen; diese gehören dann zu ihrem eigenen Host-Namen.

### Als Dienst

`receive` läuft im Vordergrund und endet auf SIGINT oder SIGTERM, nachdem laufende Lieferungen fertig sind. Als Dienst unter Linux (systemd, Benutzer `agent`):

```ini title="/etc/systemd/system/total-recall-receive.service"
[Unit]
Description=total-recall receive (live sync of the agent pool)
After=network-online.target
Wants=network-online.target

[Service]
User=agent
Environment=TOTAL_RECALL_EXPERIMENTAL=sync
ExecStart=/usr/local/bin/total-recall receive --listen 0.0.0.0:8787 --tls-cert /etc/total-recall/cert.pem --tls-key /etc/total-recall/key.pem
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Unter macOS (launchd, `~/Library/LaunchAgents`):

```xml title="~/Library/LaunchAgents/example.total-recall.receive.plist"
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>example.total-recall.receive</string>
  <key>ProgramArguments</key>
  <array>
    <string>/opt/homebrew/bin/total-recall</string>
    <string>receive</string>
    <string>--listen</string><string>0.0.0.0:8787</string>
    <string>--tls-cert</string><string>/Users/agent/.config/total-recall/cert.pem</string>
    <string>--tls-key</string><string>/Users/agent/.config/total-recall/key.pem</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict><key>TOTAL_RECALL_EXPERIMENTAL</key><string>sync</string></dict>
  <key>KeepAlive</key><true/>
</dict>
</plist>
```

Jede Lieferung und jede Ablehnung steht im Log (`total-recall.log` neben dem Archiv):

```text
receive: host-a: 206229 bytes, 86 sessions, 2000 events, 12 meta records, 0 memory versions, 0 blobs new, 0 updated, 0 renamed, 0 reclassified, 0 redacted, 0 blobs refused in 208ms
```

Hosts verwalten, ohne den Dienst neu zu starten: `receive host rotate HOST` gibt ein neues Token (das alte gilt ab der nächsten Anfrage nicht mehr), `receive host rm HOST` widerruft einen Host; seine Sessions bleiben im Archiv. Die Optionen `--redact` und `--refuse-binary` wenden die eigenen Regeln der Zentrale an ([Datenschutz](../explanation/datenschutz.md#live-abgleich)).

## Host anbinden

Auf jedem Host das Token in eine Datei legen, die nur der Besitzer lesen darf, und `[central]` eintragen:

```sh
install -m 600 /dev/stdin ~/.config/total-recall/central.token   # Token einfügen, Strg-D
```

```toml title="~/.config/total-recall/config.toml"
[central]
url = "https://central.example:8787"
token_file = "~/.config/total-recall/central.token"
ca = ""            # PEM der CA, wenn das Zertifikat nicht von einer öffentlichen CA stammt
push = "manual"    # nach dem ersten Push: "hook"
```

Der erste Push liefert den ganzen Bestand, in Batches zu 2 000 Events:

```sh
export TOTAL_RECALL_EXPERIMENTAL=sync
total-recall push
```

```text
                 SENT
target           https://central.example:8787
changesets       9
sessions         650
events           15114
meta records     13
memory versions  0
blobs            2 (1.2 KiB)
new centrally    15114 events, 650 sessions
```

Ein zweiter Push findet nichts Neues und schickt nur ein leeres Changeset; damit prüft er Token und Erreichbarkeit:

```text
                 SENT
target           https://central.example:8787
changesets       1
sessions         0
events           0
meta records     0
memory versions  0
blobs            0 (0 B)
new centrally    0 events, 0 sessions
```

Danach `push = "hook"` setzen (`total-recall config set central.push hook`). Ab dann pusht jeder Hook nach dem Einlesen im Hintergrund, höchstens 20 s lang. Der Hook selbst wartet nicht; ein Fehlschlag steht nur im Log, und nach Fehlschlägen wartet der Hook 1 Minute, dann doppelt so lange, höchstens eine Stunde. Ein manueller `push` wartet nie. Die Umgebungsvariable `TOTAL_RECALL_EXPERIMENTAL=sync` muss auch im Hook gelten, etwa in der Shell-Umgebung, aus der die Harness startet.

### Ohne Netzweg zur Zentrale

Ein Host, der die Zentrale nicht erreicht, schreibt Changeset-Dateien in ein Verzeichnis (`url` oder `--to` ein absoluter Pfad), die man zur Zentrale trägt:

```sh
total-recall push --to /media/stick/outbox
total-recall receive import --host host-c /media/stick/outbox     # auf der Zentrale
```

`push --to` meldet `new centrally 0 events, 0 sessions`, weil noch niemand die Dateien gelesen hat. `receive import` zeigt je Datei, was neu ins Archiv kam:

```text
FILE                                                    HOST    NEW SESSIONS  NEW EVENTS  NEW BLOBS
20261202T203851.033898460Z-host-c-000001.changeset.zst  host-c  0             0           3
20261202T203851.040333876Z-host-c-000002.changeset.zst  host-c  91            2000        0
20261202T203851.054607418Z-host-c-000003.changeset.zst  host-c  85            2000        0
20261202T203851.068327126Z-host-c-000004.changeset.zst  host-c  87            2000        0
20261202T203851.076736585Z-host-c-000005.changeset.zst  host-c  38            912         0
```

Jede Datei nennt ihren Host; `--host` lehnt Dateien eines anderen ab. Zweimal einlesen ändert nichts: Alle Spalten stehen dann auf 0.

## Prüfen

Auf dem Host zeigt `status` je Ziel den letzten Push und den Rückstand:

```sh
total-recall status
```

```text
push                     https://central.example:8787  last 2026-12-01 15:09  (0s ago), no backlog
```

Auf der Zentrale je Host zuletzt gesehen, Lieferungen, Events und die Abweichung der Uhr:

```text
sessions                 951
events                   22026
pool host                host-a  seen 0s ago, 8 deliveries, 15114 events, clock 0s
pool host                host-b  seen 0s ago, 4 deliveries, 6912 events, clock 0s
```

`doctor` meldet als Befund (Exit-Code 2): Pushes, die scheitern, Zeilen, die seit einem Tag nicht geliefert wurden, und auf der Zentrale Hosts mit Konflikten (dieselbe Session von zwei Hosts) oder einer Uhr, die mehr als 30 s abweicht. Details: [`status`](../reference/10-befehle.md#status), [`doctor`](../reference/10-befehle.md#doctor).

In der TUI zeigt die Ansicht Config die Seite **pool**, sobald der Live-Abgleich in Gebrauch ist. Auf einem Host: Ziel, letzter Push, bestätigter Stand, Rückstand und Fehlschläge.

![Seite pool eines Hosts](../assets/screenshots/config-pool-push.png)

Auf der Zentrale: je Host zuletzt gesehen, letzte Lieferung, Lieferungen, Events, Konflikte und Uhr; Konflikte und eine falsche Uhr in der Warnfarbe.

![Seite pool der Zentrale](../assets/screenshots/config-pool-receiver.png)

Zur Seite: Taste `4` (Config), dann `shift+tab` oder ein Klick auf `pool` in der Seitenzeile.

## Auswerten

Auf der Zentrale wirken alle Lesebefehle über den ganzen Pool. `--host` hält einen Host, `stats --by host` teilt nach Hosts; die Hosts ergeben zusammen die Summe:

```sh
total-recall stats --since 2026-10-01 --until 2026-10-31 --period month --by host
```

```text
PERIOD   KEY     SESSIONS  HUMAN  AGENT
2026-10  host-a  117       371    1269
2026-10  host-b  70        226    808
total    host-a  117       371    1269
total    host-b  70        226    808
total    *       187       597    2077
```

```sh
total-recall sessions --host host-b --limit 3
```

```text
START             DUR  ID        NAME                            REPO              BRANCH  HUMAN  AGENT
2026-10-30 21:00  2m   c4a1c003  Grafana-Panel für Niederschlag  mara/wetterwarte          1      3
2026-10-29 21:20  10m  c4a1b002  CSV-Export der Messwerte        mara/wetterwarte          2      4
2026-10-28 17:26  32m  7d1e02cd  Zeitzone im Chart               mara/wetterwarte  main    3      6
```

In der TUI erscheint der Host, sobald das Archiv Sessions mehrerer Hosts hält. In der Suche schaltet `H` (oder ein Klick auf `host:` im Filterlabel) den Host-Filter weiter:

![Suche mit Host-Filter](../assets/screenshots/pool-search.png)

Der Kopf einer Session nennt ihren Host:

![Session mit Host](../assets/screenshots/pool-session.png)

Die Statistik teilt mit `o` (oder einem Klick auf `host`) nach Host:

![Statistik nach Host](../assets/screenshots/pool-stats.png)

Die Aktivität filtert mit `H` (oder einem Klick auf `host:`) auf einen Host:

![Aktivität eines Hosts](../assets/screenshots/pool-activity.png)

Das [Analyse-Tool](../reference/15-analyse.md#build) liest das zentrale Archiv als eine Quelle und gibt jedem Event den Host seiner Session (`usage --by host`, `--host`); je Host stimmen die Zahlen mit `stats --json --host` überein.
