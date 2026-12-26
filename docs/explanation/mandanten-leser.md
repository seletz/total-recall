---
title: Mandanten und lokale Leser
icon: lucide/building-2
---
# Mandanten und lokale Leser

Ein Archiv enthält die Sessions mehrerer Auftraggeber: die eines Kunden, die eines anderen, die privaten. Ein Werkzeug auf demselben Rechner, etwa ein persönlicher Assistent, soll je Auftraggeber sehen, was es Neues gibt und wie viel Zeit angefallen ist, ohne das Archiv selbst zu öffnen und ohne Nachrichten oder Rohzeilen zu bekommen. Diese Seite erklärt, wie Mandanten, Prüfliste, Revisionen und Austrittsvermerke dafür zusammenspielen. Was man einstellt und aufruft, steht in [Einen lokalen Leser anbinden](../how-to/56-lokaler-leser.md); die Felder stehen in der Referenz der [Web-API](../reference/17-web-api.md) und der [Konfiguration](../reference/20-konfiguration.md#tenant).

## Warum der Mandant gespeichert wird

Ein Projekt (`[[project]]`) ist nur ein Name für Pfade; die Statistik rechnet ihn bei jeder Abfrage neu aus. Ein Mandant dagegen steht in der Session (Spalten `tenant` und `tenant_source`, seit Schema v16). Das hat zwei Gründe. Erstens muss ein Leser erfahren, dass eine Session **nicht mehr** seine ist: Das geht nur, wenn das Archiv weiß, wem sie vorher gehörte. Zweitens darf eine Zuordnung von Hand (`tenant set`, Seite Tenants der TUI) nicht verloren gehen, wenn sich die Regeln ändern. Darum gilt der Vorrang `manual` vor `rule` vor `account`, und eine Neuberechnung fasst eine Zuordnung von Hand nie an.

## Subagenten gehören zur Eltern-Session

Ein Subagent arbeitet an dem Auftrag, den ihm seine Eltern-Session gegeben hat, auch wenn er in einem anderen Verzeichnis läuft. Darum hat er immer ihren Mandanten ([#599](https://github.com/seletz/total-recall/issues/599)): Sonst läge ein Teil einer Arbeit beim einen Kunden und der Rest beim anderen, und ein Leser sähe Sessions, deren Auftrag er nicht kennt. Nur eine Zuordnung von Hand am Subagenten geht vor. Die Vererbung wird wie jede Zuordnung gespeichert: Wechselt die Eltern-Session den Mandanten, wechseln die Subagenten im selben Schritt, mit Austrittsvermerk beim alten Mandanten und neuer Revision der Zuordnung beim neuen. Die Befehle stehen unter [`tenant`](../reference/10-befehle.md#tenant-subagents).

## Prüfliste statt Standard

Passen Regeln verschiedener Mandanten oder passt gar nichts, bekommt die Session **keinen** Mandanten, sondern kommt mit Grund (`ambiguous`, `no_match`) und Kandidaten auf die Prüfliste. Einen Standard-Mandanten gibt es nicht: Eine Session, die still beim falschen Kunden landet, fällt beim Abrechnen nicht auf; eine auf der Prüfliste schon. Der Leser legt sie in seine eigene Quarantäne, bis jemand sie im Archiv zuordnet. Die API ordnet nichts zu, sie bleibt lesend.

Daneben gibt es Sessions, die **gar nicht** zugeordnet sind (`unassigned`): solche vor dem ersten Einlesen mit Mandanten-Regeln und, in einer Zentrale, solche von einem Host ohne Mandanten. Sie stehen nicht auf der Prüfliste, weil niemand über sie entschieden hat.

## Revisionen: woran ein Leser Änderungen erkennt

Das Archiv zählt jede Änderung mit (Schema v12, der [Änderungszähler](../reference/40-schema.md#changed_rev)): `archive_meta.revision` steigt, und die geänderte Zeile bekommt die neue Revision in `changed_rev`. Ein Leser merkt sich die Revision, bis zu der er gelesen hat, und fragt danach nur, was darüber liegt. Das ist billig für das Archiv und braucht keine Zeitstempel, deren Uhr sich verstellen könnte.

Jede Antwort der API nennt die Revision, die sie **vor** ihren Zahlen gelesen hat. Kommt während der Antwort etwas dazu, sind die Zahlen eher neuer als die Revision, nie älter: Der Leser fragt beim nächsten Mal ab dieser Revision und verpasst nichts, schlimmstenfalls liest er etwas zweimal.

## Austrittsvermerke

Wechselt eine Session den Mandanten oder wird sie gelöscht, bleibt beim alten Mandanten nichts zurück, woran ein Leser den Wechsel sehen könnte: Die Session gehört jetzt woandershin. Dafür schreibt das Archiv einen **Austrittsvermerk** (`tenant_exits`): den alten Mandanten (oder die Prüfliste), die Session, eine eigene neue Revision und den Grund (`tenant_changed`, `deleted`). Ein Trigger schreibt ihn, gleich wer die Session ändert: das Einlesen, die Neuberechnung, eine Zuordnung von Hand.

Die Vermerke werden nicht befristet. Ein Leser, der lange nicht gefragt hat, bekommt sie beim nächsten Mal noch. Aufgeräumt werden sie nur durch eine ausdrückliche Wartung; das Archiv merkt sich dann in `tenant_exits_pruned_rev`, bis zu welcher Revision es aufgeräumt hat, und ein Leser, dessen Stand älter ist, bekommt `410 cursor_expired` und liest von vorn (siehe unten).

## Wenn sich die Konfiguration ändert

Revisionen zählen Änderungen im Archiv. Eine neue Regel für Projekte oder Mandanten, eine andere Zeitzone, Tagesgrenze oder Rundung ändert aber Antworten, ohne dass das Archiv sich ändert: Ein Projekt heißt anders, eine Nachricht fällt auf einen anderen Tag, eine Summe wird anders gerundet. Darum nennt `health` `config_hash`, eine Prüfsumme über genau diese Teile der Konfiguration. Ändert sie sich, liest ein Leser von vorn. Sie hängt nur am Inhalt, nicht an der Formatierung der Datei, und bleibt über Neustarts gleich; Farben und Beschreibungen zählen nicht, weil sie keine Antwort ändern.

## Der Cursor

`/v1/changes` liefert je Mandant zuerst alle Sessions und danach nur, was sich geändert hat: ein `upsert` mit dem neuen Stand der Session oder ein `remove` aus einem Austrittsvermerk. Die Einträge sind nach Revision und dann Session-ID geordnet; darum kann ein Leser in Seiten lesen und an jeder Stelle aufhören. Der Cursor hält genau diese Stelle fest, dazu die Kennung des Archivs und den Stand, an dem der Durchlauf begann. Er ist undurchsichtig: Der Leser speichert ihn und gibt ihn unverändert zurück; er geht nie zurück, und eine leere Seite gibt ihn unverändert zurück.

Ein Cursor lässt sich nicht fortsetzen, wenn er von einem anderen Archiv stammt, eine Revision nennt, die das Archiv noch gar nicht hat (ein zurückgespieltes Backup), oder älter ist als die Austrittsvermerke, die eine Wartung aufgeräumt hat: Dann fehlte dem Leser womöglich ein `remove`. Die Antwort ist dann `410 cursor_expired`, und der Leser beginnt ohne Cursor von vorn. Ein Neubeginn ist immer richtig, nur teurer.

## Die Arbeitszeit je Mandant und ihre Revision je Tag

Die Arbeitszeit kommt aus den Lücken zwischen den eigenen Nachrichten ([`stats --worktime`](../reference/10-befehle.md#stats-worktime)). Je Mandant wird **erst gefiltert, dann gerechnet**: Nur die Nachrichten in seinen Sessions bilden eine Zeitlinie. Das ist eine Entscheidung mit Folgen: Wer am Vormittag zwischen zwei Kunden wechselt, bekommt die Lücke beim Wechsel keinem der beiden voll angerechnet. Rechnete man erst über alle Sessions und verteilte danach, hinge die Zeit des einen Kunden von den Nachrichten des anderen ab, und ein Leser, der nur einen Mandanten sieht, könnte die Zahl nicht nachvollziehen.

Eine einzelne neue Nachricht kann die Zeit einer **anderen** Session desselben Tages verschieben: Die Lücke vor ihr zählt für sie, nicht mehr für die vorige. Darum hat nicht die Session, sondern der **Tag** eine Revision: die höchste aus

1. den Revisionen der Events des Tages in Sessions, die jetzt beim Mandanten sind,
2. den Revisionen der **Zuordnung** dieser Sessions: wann eine Session eingefügt wurde oder zuletzt Mandant oder Projekt gewechselt hat (bei einem Subagenten auch die seiner Eltern-Session, von der er das Projekt übernimmt),
3. den Revisionen der Austrittsvermerke des Mandanten für Sessions mit Events an diesem Tag.

Ein Leser merkt sich je Tag die Revision und liest einen Tag neu, sobald sie gestiegen ist. Der dritte Punkt sorgt dafür, dass auch der alte Mandant es merkt, wenn eine Session ihn verlässt: Seine Zeit an dem Tag sinkt, und die Revision steigt. Ein Austrittsvermerk hat keine eigene Zeit; er zählt für jeden Tag, an dem die Session Events hat. Sessions anderer Mandanten berühren weder Zeit noch Revision.

Der zweite Punkt nimmt bewusst nicht jede Änderung der Session, sondern nur die, die die Zeit eines Tages ändern kann ([#561](https://github.com/seletz/total-recall/issues/561), seit Schema v17). Eine Session, die über Wochen fortgesetzt wird, hat Events an vielen Tagen; mit jeder neuen Nachricht bekommt sie ein neues Ende, oft einen neuen Titel. Zählte das, stiege die Revision aller ihrer Tage, und ein Leser läse bei jeder Nachricht Dutzende Tage neu, deren Zeit sich nicht geändert hat. So hebt eine neue Nachricht nur ihren eigenen Tag (als Event, Punkt 1), eine Korrektur der Akteure (`reindex --actors`) ebenso nur die Tage der geänderten Nachrichten. Ein Wechsel des Mandanten oder des Projekts (Arbeitsverzeichnis, Git-Root, Remote, Eltern-Session) hebt dagegen jeden Tag mit Events der Session, beim alten Mandanten über den Austrittsvermerk, beim neuen über die Zuordnung. Revisionen steigen damit seltener, aber nie zu selten.

Was nicht im Archiv steht, hebt keine Revision: Die Regeln für Projekte (`[[project]]`) wirken beim Lesen; wer sie ändert, ändert `config_hash` (siehe oben).

### Die Zeit je Mandant ist nicht additiv

Weil jeder Mandant seine eigene Zeitlinie hat, ergeben die Zeiten aller Mandanten zusammen **nicht** die Arbeitszeit ohne Filter, weder roh noch gerundet. Die Summe kann größer oder kleiner sein. Zwei Regeln der [Rechnung](../reference/10-befehle.md#stats-worktime) wirken je Zeitlinie: Die Lücke vor einer Nachricht zählt für diese Nachricht, und die erste Nachricht des Tages (wie jede nach einer Lücke über `max_gap`) bekommt nur `min_credit`.

Im Demo-Archiv am 29.10.2026 gibt es fünf eigene Nachrichten, in Sessions von wetterwarte (globex) und kompass (acme):

| Zeit | Mandant | Projekt |
|---|---|---|
| 21:20 | globex | wetterwarte |
| 21:30 | acme | kompass |
| 21:30 | globex | wetterwarte |
| 21:41 | acme | kompass |
| 21:46 | acme | kompass |

```console
$ total-recall stats --worktime --since 2026-10-29 --until 2026-10-29 | sed -n '/^CATEGORY/,$p'
CATEGORY     RAW  ROUNDED  DAYS
kompass      26m  30m      1
wetterwarte  3m   15m      1
total        29m  45m      1
$ total-recall stats --worktime --since 2026-10-29 --until 2026-10-29 --tenant acme | sed -n '/^CATEGORY/,$p'
CATEGORY  RAW  ROUNDED  DAYS
kompass   19m  30m      1
total     19m  30m      1
$ total-recall stats --worktime --since 2026-10-29 --until 2026-10-29 --tenant globex | sed -n '/^CATEGORY/,$p'
CATEGORY     RAW  ROUNDED  DAYS
wetterwarte  13m  15m      1
total        13m  15m      1
```

Ohne Filter ist es eine Zeitlinie: 21:20 ist die erste Nachricht des Tages (3 min für wetterwarte), die zehn Minuten bis 21:30 bekommt kompass, danach 11 und 5 min: kompass 26 min, wetterwarte 3 min, zusammen 29 min. Je Mandant sind es zwei Zeitlinien: Für globex zählen die zehn Minuten von 21:20 bis 21:30 zu wetterwarte (3 + 10 = 13 min); für acme ist 21:30 die erste Nachricht des Tages und bekommt eigene 3 min (3 + 11 + 5 = 19 min). Zusammen 32 min, drei Minuten mehr als ohne Filter. Kleiner wird die Summe, wenn man zwischen Kunden hin- und herwechselt: Dann ist die Lücke zwischen zwei Nachrichten desselben Mandanten oft länger als `max_gap` und zählt nur `min_credit`, während sie ohne Filter in kurzen Stücken voll zählte. Am 26.10.2026 sind es ohne Filter 3h43m, acme, globex und privat zusammen nur 3h28m. Gerundet wird ebenfalls je Mandant.

Für ein Werkzeug, das je Kunde abrechnet, ist das gewollt: Die Zeit eines Kunden hängt nur von seinen Sessions ab und ändert sich nicht, wenn man für einen anderen arbeitet. Wer die Arbeitszeit des ganzen Tages braucht, nimmt sie ohne Filter und nicht als Summe der Mandanten.

Gebuchte Zeiten hält das Archiv nicht: Es liefert die angerechnete und die gerundete Zeit. Was davon gebucht wurde und wo die Buchung von einer neuen Rechnung abweicht, ist Sache des Lesers.

## Nur lesend, nur dieser Rechner

`serve` öffnet das Archiv schreibgeschützt und hält keine Sperre, die Wartung und Migration aufhalten würde. Standard ist ein Unix-Socket, den nur der eigene Benutzer öffnen kann; ein TCP-Port auf `127.0.0.1` kommt nur dazu, wenn die Konfiguration ihn nennt, und dann mit Token und Prüfung des `Host`-Headers, damit keine Webseite im Browser die API über einen Umweg erreicht. Inhalte von Nachrichten und Rohzeilen gibt es über die API nicht; ein Leser bekommt Titel, Projekte, Zeiten und Zahlen.
