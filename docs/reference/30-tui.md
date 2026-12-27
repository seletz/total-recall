---
title: TUI
icon: lucide/keyboard
---
# TUI

`total-recall tui` öffnet das Archiv in einer Vollbild-Oberfläche im Terminal: Volltextsuche mit Vorschau beim Tippen, eine Detailansicht je Session, eine Statistik der Aktivität als Chart, Tabelle und Heatmap, die erste und letzte Aktivität je Tag und eine Ansicht [Memory](#memory) für das archivierte Projekt-Gedächtnis und eine Ansicht [Config](#config) mit Status, Einstellungen, Wartungsaktionen und Prüfung der Installation. Die Datenbank wird nur lesend geöffnet; allein die Aktionen der Ansicht Config schreiben, nach Bestätigung und wie die gleichnamigen Befehle.

!!! note "Herkunft"
    Die TUI ist das Ergebnis eines Spikes und seit v0.2.0 fester Bestandteil von `total-recall`. Entwurf, Abweichungen, Messwerte und die Entscheidung zur Übernahme stehen in [Spike: TUI](../explanation/spike-tui.md). Die Oberfläche ist Englisch wie die übrige CLI-Ausgabe. Die Textbeispiele auf dieser Seite sind erfunden, ebenso die Bilder: Sie zeigen das synthetische Demo-Archiv (`mise run demo:db`), eine erfundene Entwicklerin mit erfundenen Projekten und Sessions von Mai bis Oktober 2026. Erzeugt werden sie mit `mise run docs:screenshots`; wer die TUI ändert, erzeugt sie neu, und `mise run docs:screenshots:check` prüft, ob sie noch stimmen, siehe [Design](../explanation/design.md#technik).

## Aufruf

```sh
total-recall tui                          # startet in der Suche
total-recall tui stats                    # startet in der Statistik
total-recall tui activity                 # startet in der Aktivität je Tag
total-recall tui config                   # startet in Status, Einstellungen, Aktionen, Setup
total-recall tui memory                   # startet in der Liste der Projekte mit Gedächtnis
total-recall tui --query "goreleaser"     # Suche mit vorbelegtem Suchtext
total-recall tui stats --graphics text    # Chart als Text, kein Bild
```

| Argument / Option | Bedeutung |
|---|---|
| `search` \| `stats` \| `activity` \| `config` \| `memory` | Ansicht beim Start, Default `view` aus `[tui]`, sonst `search` |
| `--query TEXT` | Suchtext vorbelegen; die Suche läuft sofort beim Start |
| `--graphics auto\|text\|kitty` | Chart-Darstellung in der Statistik, Default `graphics` aus `[tui]`, sonst `auto`; siehe [Grafikmodi](#grafikmodi) |
| `--no-mouse` | Maus dem Terminal überlassen: kein Mausrad, keine Klicks, dafür Textauswahl durch einfaches Ziehen; siehe [Maus](#maus). Default `mouse` aus `[tui]`; `--no-mouse=false` schaltet die Maus für einen Aufruf wieder ein |
| `--reload DAUER` | Intervall, in dem die TUI das Archiv auf Änderungen prüft und die sichtbare Ansicht neu lädt, etwa `--reload 2s`; `--reload 0` schaltet das Neuladen ab, mindestens `1s`. Default `reload` aus `[tui]`, sonst `5s`; siehe [Neuladen](#neuladen) |

Die [globalen Optionen](10-befehle.md#globale-optionen) `--db`, `--tz` und `--config` gelten wie überall; `--tz` bzw. `timezone` aus der Config bestimmt Tages-, Wochen- und Monatsgrenzen, `day_start` die Tagesgrenze der Aktivitätsansicht. Der Abschnitt [`[tui]`](20-konfiguration.md#tui) der Konfiguration setzt die Defaults von Ansicht, Grafikmodus und Maus sowie Periode und Dimension der Statistik und das Fenster der Aktivität; Flags und Argument gehen vor. Beenden mit `q` oder ++ctrl+c++ (++ctrl+c++ immer, `q` nur, solange kein Eingabefeld den Fokus hat).

Alle Tasten auf dieser Seite sind die Standardbelegung. Sie ist auf ein deutsches Mac-Layout ausgelegt und lässt sich über den Abschnitt `[keys]` der Konfiguration ändern, siehe [Tastenbelegung anpassen](#tastenbelegung-anpassen).

Die Oberfläche braucht mindestens 80×24 Zeichen; die Bilder auf dieser Seite zeigen 120×36 Zeichen, die kompakten Layouts 80×24. Bei weniger Platz werden Fußzeile und Tabellen abgeschnitten (`…`), die Heatmap wechselt in ein kompaktes Layout und blendet sich darunter aus.

![Aktivität bei 80×24: Kopf- und Fußzeile werden gekürzt, die Zeitachse wird schmaler](../assets/screenshots/compact.png)

*Aktivität bei 80×24: Kopf- und Fußzeile werden gekürzt, die Zeitachse wird schmaler*


## Aufbau

Alle Ansichten teilen denselben Rahmen:

- **Kopfzeile:** links der Programmname in einem Farbverlauf, in der Mitte gedämpft der Stand der Daten (`updated 14:03:12`, siehe [Neuladen](#neuladen)), rechts die Ansichten als Tabs. Die aktive steht in eckigen Klammern auf der Akzentfarbe (`[1 search]  2 stats  3 activity  4 config  5 memory`), damit sie auch ohne Farbe erkennbar ist. Ist eine Session geöffnet, hängt ihr Name an der Suche: `[1 search] › session`. Wird es eng, weicht der Stand den Tabs, bei 80 Spalten mit einer offenen Ebene (`[1 search] › session › attachments`) verlieren die anderen Tabs ihre Namen und zeigen nur die Nummer (`2  3  4  5`); die Nummern und ein Klick darauf bleiben.
- **Fußzeile:** die Aktionen der aktuellen Ansicht zuerst, dann die globalen (siehe [Fußzeile](#fusszeile)) (`1 search • 2 stats • 3 activity • ? help • q quit`; `4 config` und `5 memory` stehen nur in der Hilfe, damit die Zeile bei 100 Spalten passt), die Tasten in der Akzentfarbe, die Beschreibungen gedämpft. Hat ein Eingabefeld den Fokus, steht dort nur noch `ctrl+c quit`, weil alle anderen Tasten in das Feld gehen.
- **Hilfe:** `?` legt ein Overlay mit allen Tasten der aktuellen Ansicht und den globalen Tasten über den Inhalt, in einem abgerundeten Rahmen in der Akzentfarbe. ++esc++ oder `?` schließt es. Das Overlay wird aus derselben Tastenbelegung erzeugt wie die Fußzeile.
- **Farben:** alle Ansichten teilen ein Theme, siehe [Farben](#farben).
- **Maus:** ein Klick auf einen Tab in der Kopfzeile wechselt die Ansicht, das Mausrad blättert im Inhalt; siehe [Maus](#maus).

![Hilfe-Overlay in der Statistik: die Tasten der Ansicht, dann die globalen Tasten](../assets/screenshots/help.png)

*Hilfe-Overlay (`?`) in der Statistik: die Tasten der Ansicht, dann die globalen Tasten*

## Neuladen { #neuladen }

Die Hooks schreiben weiter ins Archiv, während die TUI offen ist. Damit neue Sessions und Events ohne Neustart erscheinen, prüft die TUI alle fünf Sekunden (`reload` in [`[tui]`](20-konfiguration.md#tui), `--reload`), ob sich die Datenbank geändert hat, und lädt dann die sichtbare Ansicht neu:

- **Nur bei Änderung.** Die Prüfung ist eine einzige Abfrage (`PRAGMA data_version` auf einer eigenen Verbindung, dazu ein `stat` der Datei); solange niemand schreibt, löst sie keine weitere Abfrage aus. Ein offenes Archiv im Leerlauf erzeugt also keine Last.
- **Nur die sichtbare Ansicht.** Die Suche läuft mit der aktuellen Abfrage und den aktuellen Filtern erneut, die Statistik und die Aktivität laden ihr Fenster neu (die Caches der anderen Fenster werden verworfen), eine offene Session liest ihre Events nach. Die anderen Ansichten merken sich die Änderung und laden, sobald sie wieder sichtbar werden.
- **Zustand bleibt.** Markierung, Scrollposition, Fokus und Eingabe bleiben erhalten; in der Suche bleibt die Markierung auf demselben Treffer, auch wenn neue Treffer davor einsortiert werden. In der Session kommen neue Events unten hinzu, ohne dass die Ansicht springt; steht sie am Ende, läuft sie mit wie `tail -f`.
- **Stand in der Kopfzeile.** `updated 14:03:12` ist die Uhrzeit, zu der die Daten zuletzt geladen wurden (Zeitzone `timezone`). Schlägt eine Prüfung fehl, steht dort stattdessen der Fehler in Rot bis zur nächsten erfolgreichen Prüfung.
- **`R` lädt sofort** (`global_reload`), auch mit `reload = "0"`; solange ein Eingabefeld den Fokus hat, ist `R` Text wie jede andere Taste.
- **Wartung.** Tauscht [`maintenance`](10-befehle.md#maintenance) die Datei aus, bemerkt die nächste Prüfung die neue Datei, öffnet sie und lädt alles neu. Zwischen zwei Prüfungen hält die TUI keine Lesetransaktion offen, deshalb blockiert ein offenes Archiv den WAL-Checkpoint der Wartung nicht.

Mit `--reload 0` bzw. `reload = "0"` lädt die TUI nur beim Start, beim Wechsel von Ansicht oder Fenster und mit `R`.

## Farben

Alle Ansichten zeichnen mit demselben Theme. Die Farbtöne sind die Reihenfarben der Statistik-Charts; das Theme weist ihnen Rollen zu:

| Rolle | Farbe | Wo |
|---|---|---|
| Akzent | Blau | Programmname (Verlauf von Blau über Türkis nach Violett), aktiver Tab und aktive Umschalter (weiß auf Blau), Trennlinien, Rahmen der Hilfe, Tasten der Fußzeile, Überschriften, Spaltenköpfe, Markierungen `▸` und `◄` |
| Mensch | Orange | Actor `human` in Trefferliste, Vorschau und Session, Zähler im Session-Kopf, Kachel `human` |
| Agent | Blau | Actor `agent`, Zähler, Kachel `agent` |
| Peer | Violett | Actor `peer` |
| Tool | Türkis | Trennzeilen von Tool-Aufrufen und -Ergebnissen; ihr Text ist gedämpft |
| Treffer | Gelb | Suchwörter in Textausschnitt, Vorschau und Session (fett und unterstrichen); der gewählte Treffer ist invertiert |
| Auswahl | Hinterlegung | der markierte Treffer, solange die Liste den Fokus hat |
| Bewertung | Türkis, Grün, Orange | Spanne und Saldo der Aktivität unter, im und über dem Rahmen |
| Wochenende, Feiertag | Violett, Magenta | Zeilen und Namen in Aktivität und Statistik |
| Projekt | Reihenfarben | Segmente und Legende der Aktivität mit `p`; ein Projekt hat in Statistik und Aktivität dieselbe Farbe |
| Fehler | Rot | Fehlermeldungen in den Statuszeilen |

Das Theme folgt dem Terminalhintergrund: beim Start fragt die TUI das Terminal nach seiner Hintergrundfarbe; auf hellem Hintergrund werden die Farben abgedunkelt, die Heatmap läuft dort von Hellblau nach Blau, auf dunklem von Dunkelblau nach Hellblau. Bis die Antwort kommt, gilt das dunkle Theme. Mit `NO_COLOR` oder in einem Terminal ohne Farben bleibt alles lesbar: jede farbige Stelle unterscheidet sich auch in Zeichen, Schriftschnitt oder Position (Klammern um den aktiven Tab, `▸` und `◄`, Unterstreichung der Treffer, Schattierungen in Heatmap und Aktivitätsbalken, ein eigenes Zeichen je Projekt in den Projektbalken der Aktivität).

Die Projektfarben kommen zuerst aus den Definitionen [`[[project]]`](20-konfiguration.md#project): Ein Projekt mit `color` hat diese Farbe in Chart, Legende und Aktivitätsbalken. Die übrigen Farben vergibt die TUI in der Reihenfolge, in der sie die Projekte zum ersten Mal zeigt, Statistik und Aktivität gemeinsam: Das erste Projekt ohne feste Farbe bekommt die erste freie Reihenfarbe (Blau, Orange, Grün, Rot, Violett, Türkis; die fest vergebenen werden übersprungen), das nächste die nächste; sind sie aufgebraucht, beginnt es von vorn. Ein Projekt behält seine Farbe, solange die TUI läuft, auch wenn Periode, Fenster oder Ansicht wechseln.

## Maus

Die TUI fordert Mausmeldungen vom Terminal an (Cell Motion: Klicks und Rad, keine Bewegung). Klickbar ist, was es auch per Taste gibt, und ein Klick tut genau das, was die Taste tut; nichts geht nur mit der Maus. Überall gilt:

| Maus | Wirkung |
|---|---|
| Rad | blättert, was unter dem Zeiger liegt: die Trefferliste (bewegt die Markierung wie ++up++/++down++), die Vorschau, den Verlauf einer Session, die Tage der Aktivität (wie ++up++/++down++ dort: am Rand einen Tag weiter in der Zeit) |
| Klick auf einen Tab in der Kopfzeile | wechselt die Ansicht wie `1` bis `5`; schließt eine offene Session oder den Memory-Viewer. Das Klickziel ist breiter als der Name: die Lücke zwischen zwei Tabs gehört dem linken, vor dem ersten Tab zählen drei Spalten, hinter dem letzten der Rest der Zeile |
| Klick auf einen Tastenhinweis in der Fußzeile | drückt die Taste: `? help` öffnet die Hilfe, `esc back` schließt die Session oder die Hilfe, `q quit` beendet, `T tools` blendet die Tool-Events ein. Bei einem Hinweis mit mehreren Tasten (`d/w/m period`, `↑/↓ scroll`) ist jede Taste einzeln klickbar, die Beschreibung nicht; bei einem Hinweis mit einer Taste der ganze Hinweis. Was die Fußzeile abschneidet (`…`), ist nicht klickbar |
| Klick außerhalb der Hilfe | schließt sie wie ++esc++; ein Klick in das Fenster tut nichts |

In den Ansichten:

| Maus | Wirkung |
|---|---|
| Klick auf einen Treffer | markiert ihn und gibt der Liste den Fokus; ein zweiter Klick auf den markierten Treffer öffnet die Session wie ++enter++ |
| Klick auf die Vorschau | öffnet den markierten Treffer wie ++enter++, egal ob Eingabe oder Liste den Fokus hat |
| Klick auf ein Projekt im Reiter memory | markiert es; ein zweiter Klick auf das markierte Projekt öffnet sein Gedächtnis wie ++enter++ |
| Klick auf eine Datei, Version oder Änderung im Memory-Viewer | markiert sie; ein zweiter Klick auf die markierte Datei oder Änderung öffnet ihren Verlauf wie ++enter++ |
| Klick auf einen Reiter im Anhang-Viewer | markiert den Anhang wie ++left++/++right++ |
| Klick auf die Eingabezeile der Suche | gibt der Eingabe den Fokus |
| Klick auf `actor:`, `since:`, `attach:` oder `raw` rechts in der Eingabezeile | schaltet den Filter weiter wie `a`, `t`, `i` bzw. `raw` aus; ein Klick auf `repo:` öffnet die Eingabe wie `r`, siehe [Filter](#filter) |
| Klick auf die Kacheln `human+agent`, `human` oder `sessions` in der Statistik | wählt die Kennzahl des Charts wie `e`; `agent`, `peer`, `automation` und die Kachel der aktiven Perioden tun nichts |
| Klick auf `heatmap` in der Statistik | blendet die Heatmap ein oder aus wie `h` |
| Klick auf einen Typ in der Typ-Zeile der Suche (`event`, `input`, `answer`, `tool_call`, `tool_result`, `image`, `document`, `file`, `session`, `memory`) | wählt **nur diesen Typ** (die Treffer kommen in der Gruppe dieses Typs); ein Klick mit ++ctrl++, ++shift++ oder ++alt++ fügt den Typ zur Auswahl hinzu oder nimmt ihn heraus wie seine Taste (`e`, `u`, `g`, `c`, `o`, `I`, `D`, `f`, `s`, `m`). Die Statuszeile nennt es nach dem Klick (`ctrl+click adds a type`) |
| Klick auf `project:` in der Linie der Suche | öffnet die Liste der Projekte wie `P`; ein Klick auf ein Projekt pinnt es |
| Klick auf das `✕` hinter dem Pin | hebt den Pin auf wie `p` |
| Klick auf `day`, `week`, `month` oder `project`, `agent`, `directory` in der Statistik | wählt die Periode wie `d`/`w`/`m` bzw. die Dimension wie `p`/`a`/`v` |
| Klick auf `day`, `week`, `month` oder `all`, `human` in der Aktivität | wählt das Fenster wie `d`/`w`/`m` bzw. die Zählweise wie `h` |
| Klick auf die Kennzahlen der Aktivität | blendet sie aus wie `s`; `s` oder der Hinweis `s summary figures` in der Fußzeile blendet sie wieder ein |
| Klick auf einen Seitennamen in der Config | wechselt die Seite wie ++tab++ / ++shift+tab++ |
| Klick auf eine Zeile in der Config | markiert den Schlüssel, die Definition, die Aktion oder die Prüfung wie ++up++/++down++; ändert und startet nichts |

Klicks anderswo (Chart, Tabelle und Heatmap der Statistik, die Tage der Aktivität, der Verlauf einer Session, Linien und Statuszeilen) tun nichts. Früher/später und Zoom der Statistik und der Aktivität, Kennzahl, Heatmap und Grafikmodus der Statistik, die Treffer in einer Session und alles Weitere erreicht die Maus über die Hinweise in der Fußzeile; was dort nicht steht (`e`, `h`, `g` der Statistik), nur über die Taste. Das Mausrad in der Vorschau verschiebt den Austausch zeilenweise; mit dem nächsten Treffer springt die Vorschau wieder an die automatische Position mit dem Treffer im oberen Drittel.

**Textauswahl:** Solange die Maus an das Programm geht, wählt einfaches Ziehen keinen Text mehr aus. Die Terminals erlauben die Auswahl trotzdem mit einer Zusatztaste: ++shift++ und Ziehen in Ghostty und kitty, ++option++ und Ziehen in Terminal.app und iTerm2. In herdr und tmux kommen die Mausmeldungen beim Programm an, die Auswahl mit Zusatztaste geht an das äußere Terminal. Wer ganz ohne Maus arbeiten will, startet mit `--no-mouse` oder setzt `mouse = false` im Abschnitt [`[tui]`](20-konfiguration.md#tui) der Konfiguration; dann bleibt die Maus beim Terminal und die Bedienung ist rein über die Tastatur. `--no-mouse=false` schaltet sie für einen Aufruf wieder ein.

## Suche

![Suche mit Vorschau: Trefferliste links, der Austausch um den markierten Treffer rechts](../assets/screenshots/search.png)

*Suche mit Vorschau: Trefferliste links, der Austausch um den markierten Treffer rechts*

- **Eingabe** oben, mit dem Fokus beim Start. Jede Änderung startet nach 150 ms Ruhe eine Suche wie `search`: ohne Rohsyntax wird jedes Wort in Anführungszeichen gesetzt, alle Wörter müssen vorkommen. Höchstens 200 Treffer je Typ werden geholt; die Statuszeile sagt `200 of 1234 hits, limit reached`, wenn es mehr gäbe. Rechts in der Eingabezeile stehen die aktiven Filter.
- **Typ-Zeile** unter der Eingabe: die [Typ-Umschalter](#typen-und-projekt), jeder mit seiner Taste, anklickbar. Darunter die **Linie** mit dem Projekt-Pin rechts.
- **Trefferliste** links, zwei Zeilen je Treffer, im Format des Typs (siehe [Typen und Projekt](#typen-und-projekt)). Beim Typ `event`: Zeit (gedämpft), Session-Name und Actor (in seiner Farbe, siehe [Farben](#farben)), darunter der Textausschnitt mit den Suchwörtern gelb, fett und unterstrichen. Sortierung wie `search`: Rang, dann Zeit. Der markierte Treffer trägt `▸`; hat die Liste den Fokus, ist seine Kopfzeile zusätzlich hinterlegt.
- **Vorschau** rechts, folgt der Markierung (nach 100 ms Ruhe) und zeigt den [Viewer](#viewer) des Treffertyps. Beim Typ `event` und einer Nachricht: der Session-Kopf (Name in der Akzentfarbe, ID und Repo gedämpft, Zeitraum und Branch), dann der Austausch um den Treffer, also die menschliche Nachricht davor und die Antwort des Agenten danach. Die Trennzeilen nennen Zeit und Actor in seiner Farbe, der Treffer-Event ist mit `◄` markiert, die Suchwörter sind hervorgehoben wie in der Liste.
- **Fokus:** ++tab++ wechselt zwischen Eingabe und Liste, siehe [Fokus](#fokus). In der Liste bewegen ++up++/++down++ und `k`/`j`, ++enter++ öffnet die Session des markierten Treffers (auch direkt aus der Eingabe; bei einer Memory-Datei den Memory-Viewer, bei einem Treffer vom Typ `file` die Session, in der die Datei bearbeitet wurde). Mit der [Maus](#maus): das Rad über der Liste bewegt die Markierung, ein Klick markiert den Treffer, ein zweiter Klick öffnet ihn.
- **Statuszeile:** Trefferzahl und Dauer der Abfrage (`5 hits (12 ms)`), beim Typ `event` dahinter die Treffer **je Actor** in eckigen Klammern (`10 hits [human 3, agent 6, tool 1] (0 ms)`, mit mehreren Typen `event 10 [human 3, agent 6, tool 1], session 0, memory 1 (0 ms)`); `peer` und `automation` sind kein Typ der Typ-Zeile, aber `event` enthält sie, und so ist die Summe prüfbar: die Zahlen in den Klammern ergeben die Zahl der Treffer (auch über das Limit hinaus, `200 of 315 hits … [human 104, agent 178, peer 32, automation 1]`). Mit mehreren Typen die Zahl je Typ (`event 12, session 0, memory 1 (3 ms)`), sonst `type to search`, `searching…` mit einem drehenden Spinner davor, solange die Abfrage läuft, `no hits` oder die Fehlermeldung.

### Typen und Projekt { #typen-und-projekt }

Die Suche durchsucht die Objekttypen des Archivs, dieselben wie [`search --type`](10-befehle.md#search-types). Sie stehen alle sichtbar in der **Typ-Zeile** direkt unter der Eingabe, jeder mit der Taste davor:

| Typ | Taste | findet |
|---|---|---|
| `event` | `e` | alles, was in einer Session passiert (Default) |
| `input` | `u` | was du getippt oder eingefügt hast |
| `answer` | `g` | Antworten des Agenten |
| `tool_call` | `c` | Tool-Aufrufe |
| `tool_result` | `o` | Tool-Ergebnisse |
| `image` | `I` | Events mit einem Bild, ohne Suchwort die neuesten |
| `document` | `D` | Events mit einem Dokument, ohne Suchwort die neuesten |
| `file` | `f` | Sicherungskopien bearbeiteter Dateien (Datei-Historie), nach Inhalt |
| `session` | `s` | Name, Titel, Agentenname |
| `memory` | `m` | aktueller Inhalt der Gedächtnis-Dateien |

Der Default ist `event`; solange nichts umgeschaltet wird, sucht und zeigt die Ansicht wie bisher. `input`, `answer`, `tool_call` und `tool_result` teilen `event` auf: Wer nur wissen will, was er selbst geschrieben hat, schaltet `u` ein und `e` aus.

**Schritt 1: die Typ-Zeile.** Ein gewählter Typ steht in Klammern und hell (`[u input]`), ein ausgeschalteter gedämpft ohne Klammern (`u input`). In einem schmalen Terminal entfallen die Tasten, die Namen bleiben:

![Alle Typen der Typ-Zeile: jeder Umschalter zeigt seine Taste, ausgewählte stehen in Klammern; die Treffer kommen in einer Gruppe je Typ](../assets/screenshots/search-types-all.png)

*Alle Typen der Typ-Zeile: jeder Umschalter zeigt seine Taste, ausgewählte stehen in Klammern; die Treffer kommen in einer Gruppe je Typ*

**Schritt 2: umschalten.** Mit der Maus: ein Klick auf den Namen wählt **nur diesen Typ** (wer `input` anklickt, sucht in `input` und nicht mehr in `event`); ein Klick mit ++ctrl++ (oder ++shift++, ++alt++) fügt den Typ hinzu oder nimmt ihn heraus. Nach dem Klick sagt die Statuszeile `ctrl+click adds a type`. Mit der Tastatur schalten die Tasten dagegen immer einzeln um: die Taste in der Liste (++tab++ aus der Eingabe, dort wären die Buchstaben Suchtext). Mehrfachauswahl ist möglich (Tasten, ++ctrl++-Klick), der letzte gewählte Typ bleibt immer stehen. Jede Änderung sucht sofort neu. Die Tasten sind die Aktionen `search_type_event`, `search_type_input`, `search_type_answer`, `search_type_tool_call`, `search_type_tool_result`, `search_type_image`, `search_type_document`, `search_type_file`, `search_type_session` und `search_type_memory`.

![Klick auf `input`: nur dieser Typ ist gewählt, `event` ist aus; die Statuszeile nennt ctrl+Klick zum Hinzufügen](../assets/screenshots/search-type-click.png)

*Klick auf `input` in der Typ-Zeile: nur dieser Typ ist gewählt, die Statuszeile nennt ctrl+Klick zum Hinzufügen*

![ctrl+Klick auf `answer` fügt den Typ hinzu: input und answer sind gewählt, die Treffer kommen in einer Gruppe je Typ](../assets/screenshots/search-type-click-add.png)

*ctrl+Klick auf `answer` fügt den Typ zur Auswahl hinzu*

![Die Statuszeile nennt die Treffer des Typs event je Actor, auch peer und automation: 104 + 178 + 32 + 1 = 315](../assets/screenshots/search-actors.png)

*Suche nach `Doku`: die Statuszeile zählt die Treffer je Actor, `peer` und `automation` eingeschlossen*

Dieselbe Zählung auf der Kommandozeile: `search --json` trägt sie als Feld `actors` in jedem Treffer des Typs `event` (alle fünf Schlüssel immer; es sind alle Treffer gezählt, auch die, die `--limit` abschneidet, die Summe ist also die Zahl der Treffer mit `--limit 0`; bei den feineren Typen ist das Feld `null`). Gegen das Demo-Archiv, mit denselben Zahlen wie die Statuszeile oben:

```sh
total-recall search Doku --limit 1 --json | jq -c '.[0] | {type, actors}'
```

```text
{"type":"event","actors":{"human":104,"agent":178,"peer":32,"automation":1,"tool":0}}
```

**Schritt 3: die Zustände.**

![Nur Eingaben des Menschen (`u`, Event aus): Treffer in dem, was getippt oder eingefügt wurde](../assets/screenshots/search-input.png)

*Nur Eingaben des Menschen (`u`, Event aus): Treffer in dem, was getippt oder eingefügt wurde, nicht in den Antworten des Agenten*

![Nur Antworten des Agenten (`g`, Event aus)](../assets/screenshots/search-answers.png)

*Nur Antworten des Agenten (`g`, Event aus)*

![Tool-Aufrufe (`c`) und Tool-Ergebnisse (`o`) getrennt: eine Gruppe je Typ, rechts Aufruf und Ausgabe](../assets/screenshots/search-tool-calls.png)

*Tool-Aufrufe (`c`) und Tool-Ergebnisse (`o`) getrennt: eine Gruppe je Typ, rechts Aufruf und Ausgabe*

Bild (`I`) und Dokument (`D`) brauchen kein Suchwort: Bei leerer Eingabe listen sie die neuesten Events mit einem Bild oder einem Dokument, mit der Markierung `▣` und der Zahl der Anhänge; `v` öffnet den [Anhang-Viewer](#anhaenge).

![Typen Bild und Dokument ohne Suchwort: die neuesten Events mit einem Bild oder einem Dokument](../assets/screenshots/search-images.png)

*Typen Bild (`I`) und Dokument (`D`) ohne Suchwort: die neuesten Events mit einem Bild oder einem Dokument, Markierung ▣ mit der Zahl der Anhänge*

Der Typ `file` (`f`) durchsucht die Sicherungskopien, die Claude Code vor jeder Bearbeitung einer Datei anlegt. Der Treffer zeigt Zeit, Pfad der Datei (bei langen Pfaden ohne den Anfang) und Session, rechts steht die Kopie als Codeblock. ++enter++ öffnet die Session, in der die Datei bearbeitet wurde.

![Typ Datei (`f`): Sicherungskopien bearbeiteter Dateien, nach Inhalt gesucht; rechts die Kopie](../assets/screenshots/search-file.png)

*Typ Datei (`f`): die Sicherungskopien bearbeiteter Dateien, nach Inhalt gesucht; rechts die Kopie*

**Schritt 4: die Hilfe.** `?` nennt die Tasten der Typen in einer eigenen Spalte:

![Hilfe der Suche: die Tasten der Typen stehen in einer eigenen Spalte](../assets/screenshots/search-help.png)

*Hilfe der Suche (`?`): die Tasten der Typen stehen in einer eigenen Spalte*

Dieselben Typen mit der CLI: [`search --type`](10-befehle.md#search-types).

Mit mehreren Typen und dem Projekt gilt:

- **Gruppen:** Mit mehr als einem Typ steht vor jeder Gruppe eine Kopfzeile mit dem Typ und der Zahl der Treffer, auch bei 0. Wurde die Gruppe vom Limit gekürzt, steht dort `200 of 1234, limit reached`; die Statuszeile nennt es ebenso. Die Typen haben keinen gemeinsamen Rang, weil bm25 aus verschiedenen Indizes nicht vergleichbar ist; die Gruppen stehen in der Reihenfolge der Typ-Zeile, und die Markierung läuft durch alle. Ein Treffer kann in mehreren Gruppen stehen: Die Nachricht mit einem Bild steht unter `input` und unter `image`.
- **Formate:** `event` und seine Verfeinerungen (`input`, `answer`, `tool_call`, `tool_result`, `image`, `document`) wie oben beschrieben. `file`: Zeit des Datei-Historie-Eintrags, Pfad und Session, darunter der Ausschnitt aus der Kopie. `session`: Startzeit, der Name, der gepasst hat, mit den Suchwörtern hervorgehoben; darunter die Zahl der Events und das Projekt. `memory`: Zeit der Fassung, Projekt und Dateipfad; darunter der Ausschnitt aus der Datei.
- **Projekt-Pin:** Rechts in der Linie steht `project: all`. Ein Pin schränkt **jeden** Typ auf ein Projekt ein, mit demselben Namen wie `stats --by project` und `search --project`. `p` pinnt das Projekt des markierten Treffers (bei einer Memory-Datei auch dann, wenn nur ihr Gedächtnis-Projekt bekannt ist), nochmal `p` hebt den Pin auf. `P` oder ein Klick auf das Wort öffnet die Liste der Projekte des Archivs: ++up++/++down++ bewegen, ++enter++ pinnt das Projekt unter der Markierung (`all projects` hebt den Pin auf), ++esc++ lässt alles, wie es war. Ein Klick auf das `✕` hebt den Pin ebenfalls auf.

![Projekt-Pin: das Projekt des markierten Treffers schränkt alle Typen ein, der Pin steht rechts in der Linie](../assets/screenshots/search-pin.png)

*Projekt-Pin: das Projekt des markierten Treffers schränkt alle Typen ein, der Pin steht rechts in der Linie*

Nicht jeder [Filter](#filter) gilt für jeden Typ: Actor für `event`, `image` und `document` (die anderen Typen legen den Actor selbst fest), Rohsyntax für die Event-Typen und `memory`, Zeitraum und Repo für alle. Wo ein Typ einen Filter nicht anwendet, sucht die TUI für diesen Typ ohne ihn und **sagt es**: Der Filter in der Eingabezeile nennt die Typen, die ihn übergehen, etwa `actor: agent (not input)`. So steht nie `actor: agent` oben, während `input` Treffer des Menschen zeigt, ohne dass ein Hinweis da wäre.

![Actor-Filter agent bei gewähltem Typ input: die Eingabezeile nennt, dass input den Filter nicht anwendet](../assets/screenshots/search-actor-ignored.png)

*Actor-Filter `agent` bei gewähltem Typ `input`: die Eingabezeile sagt `(not input)`; `input` legt den Actor selbst fest*

![Actor-Filter automation: nur die Events der Automatik](../assets/screenshots/search-actor-automation.png)

*Actor-Filter `automation` (viermal `a`): nur die Events der Automatik; `a` geht weiter über `tool` zurück zu `all`*

**CLI.** Die CLI weist denselben Aufruf mit einem `usage`-Fehler ab (Exit 1):

```sh
total-recall search goreleaser --type input --actor agent
```

```text
total-recall: --actor does not apply to type input
```

### Viewer { #viewer }

Die Vorschau wählt den Viewer nach dem Typ des markierten Treffers. Alle Viewer haben dieselbe Schnittstelle (`internal/tui/viewer`): Sie bekommen Daten, die die Suche geladen hat, und liefern Kopfzeilen, die stehen bleiben, und Zeilen, die das Mausrad verschiebt; ein Viewer für einen weiteren Typ (Bild, Diff) hängt sich dort ein.

| Treffer | Viewer |
|---|---|
| `event`, Nachricht | der Austausch um den Treffer, wie oben beschrieben |
| `event`, Tool-Aufruf oder Tool-Ergebnis | **Eingabe und Ausgabe getrennt**, je unter einer Trennzeile (Tool, Zeit); der Treffer ist mit `◄` markiert. Ist der Text ein JSON-Objekt oder -Array, wird er eingerückt. Das Gegenstück steht dabei: zum Ergebnis der Aufruf davor, zum Aufruf das Ergebnis danach |
| `file` | die Sicherungskopie als Codeblock; im Kopf der Pfad der Datei, die Session und die Zeit des Eintrags |
| `session` | der Kopf der Session, die Zahl der Events (menschlich, Agent) und die ersten fünf Nachrichten, je höchstens sechs Zeilen |
| `event` mit Anhang | wie die anderen Event-Viewer, unter dem Text jedes Events mit Anhängen eine Zeile `▣ image/png 34,2 KiB` je Anhang; `v` öffnet den [Anhang-Viewer](#anhaenge) |
| `memory` | die Datei als lesbares Markdown: Front Matter und Codeblöcke gedämpft, Überschriften in der Akzentfarbe ohne `#`, Aufzählungen als `•`, Absätze umbrochen, ohne die Zeichen für fett und Code. Im Kopf stehen der Pfad, das Projekt mit dem Harness und die Zeit der Fassung. Liegt der erste Treffer tief in der Datei, springt die Vorschau dorthin, sonst steht die Datei am Anfang |

![Treffer in einer Tool-Ausgabe: rechts Aufruf und Ausgabe getrennt, das JSON eingerückt](../assets/screenshots/search-tool.png)

*Treffer in einer Tool-Ausgabe: rechts Aufruf und Ausgabe getrennt, das JSON eingerückt*

![Suche nur im Gedächtnis: Treffer mit Projekt und Datei, rechts die Datei als lesbares Markdown](../assets/screenshots/search-memory.png)

*Suche nur im Gedächtnis: Treffer mit Projekt und Datei, rechts die Datei als lesbares Markdown*

### Fokus

Innerhalb der Suche können zwei Elemente den Fokus haben: die **Eingabe** und die **Trefferliste**. Die Vorschau ist reine Anzeige und folgt der Markierung. Der Repo-Filter ist ein modales Feld, das `r` aus der Liste öffnet; er gehört nicht zur Reihenfolge.

- ++tab++ und ++shift+tab++ wechseln zwischen Eingabe und Liste, in beide Richtungen, und bleiben dabei in der Suche. Die Ansichten wechseln nur `1` bis `5`; ++tab++ ist dafür nicht belegt.
- ++esc++ geht eine Ebene zurück: aus dem Repo-Filter in die Liste (die Änderung wird verworfen), aus der Liste in die Eingabe. In der Eingabe tut ++esc++ nichts.
- Hat die **Eingabe** den Fokus, sind alle Tasten Suchtext. Ausnahmen sind nur ++tab++/++shift+tab++ (Fokus), ++enter++ (markierten Treffer öffnen), ++ctrl+r++ (Rohsyntax) und ++ctrl+c++ (beenden). `a`, `t`, `r`, die Typ-Tasten, `p`, `P`, `q`, `?`, `R` und `1` bis `5` landen im Suchtext und lösen nichts aus.
- Hat die **Liste** den Fokus, gelten ihre Tasten (bewegen, öffnen, Filter) und die globalen Tasten der App: `1` bis `5`, `R`, `?`, `q`.
- Im **Repo-Filter** übernehmen ++enter++ und ++tab++ den Wert, ++esc++ verwirft ihn; alles andere ist Text.
- Die **Projektliste** (`P`) ist ebenfalls modal: ++up++/++down++ bewegen, ++enter++ pinnt, ++esc++ bricht ab.
- Die **Maus** folgt derselben Ordnung: ein Klick auf einen Treffer gibt der Liste den Fokus, ein Klick auf die Eingabezeile der Eingabe; das Rad ändert den Fokus nicht. Solange der Repo-Filter offen ist, tut die Maus nichts.
- Sichtbar ist der Fokus am Cursor und an der Markierung: in der Eingabe und im Repo-Filter steht der Cursor des Terminals im Feld; hat die Liste den Fokus, ist der markierte Treffer hinterlegt. Das `▸` vor dem markierten Treffer bleibt in jedem Fall, weil ++enter++ ihn aus beiden Elementen öffnet und die Vorschau ihn zeigt. Die Fußzeile nennt die Tasten des fokussierten Elements.

Der Fokus bleibt beim Wechsel der Ansicht und beim Öffnen einer Session erhalten; ++esc++ aus der Session führt dorthin zurück, wo man war.

### Filter

Die Filter stehen rechts in der Eingabezeile mit ihrem Wert (`actor: all  since: all  repo: *`). Ein Klick auf den Namen schaltet den Filter weiter, auch aus der Eingabe heraus; mit der Tastatur geht es in der **Liste** (in der Eingabe wären die Buchstaben Suchtext). Jede Änderung sucht sofort neu.

![Filter in der Eingabezeile: actor, since und repo sind klickbar und zeigen ihren Wert](../assets/screenshots/search-filter.png)

*Filter in der Eingabezeile: actor, since und repo sind klickbar und zeigen ihren Wert; ein Klick schaltet weiter wie a und t, auf repo öffnet er die Eingabe wie r*

**CLI.** Dieselben Filter sind die Optionen `--actor`, `--since` und `--repo` von [`search`](10-befehle.md#search) (Demo-Archiv):

```sh
total-recall search goreleaser --actor human --since 2026-10-15 --repo kompass --limit 2
```

```text
2026-10-31 22:14  Release v0.3.0  mara/kompass  claude:7d1e4c20-0001-4000-8000-000000000001  [human]
    Lade den Homebrew-Cask mit [goreleaser] in den Tap hoch.
2026-10-15 11:05  Homebrew-Tap einrichten  mara/kompass  claude:7d1e4c20-0005-4000-8000-000000000005  [human]
    Richte den Homebrew-Tap ein, damit [goreleaser] den Cask dorthin pusht.
event: 2 of 3 hits, --limit 0 for all
```


| Taste | Filter | Werte |
|---|---|---|
| `a` | Actor | `all` → `human` → `agent` → `peer` → `automation` → `tool` → `all` (`automation`: Meldungen und Aufträge der Automatik, zum Beispiel die Worker-Meldungen im Demo-Archiv) |
| `i` | nur mit Anhang | `off` → `any` → `image` → `document` → `off`; aktiv steht `attach: …` in der Eingabezeile. Siehe [Anhänge finden](#anhaenge-finden) |
| `t` | Zeitraum (Zeit des Events) | `all` → `7d` → `30d` → `90d` → `all` |
| `T` | Mandant | `*` (alle) → jeder Mandant des Archivs → `*`; steht als `tenant: …` in der Eingabezeile, nur auf einem [Archiv mit Mandanten](#mandanten) |
| `C` | Harness | `*` (alle) → jede Harness des Archivs → `*`; steht als `harness: …` in der Eingabezeile, nur bei mehreren Harnesses ([Harness-Filter](#harness-filter)) |
| `r` | Repo | Teilstring von Remote-URL, Git-Root oder Arbeitsverzeichnis. Öffnet ein Eingabefeld in der Statuszeile: ++enter++ oder ++tab++ übernimmt, ++esc++ verwirft. Leer löscht den Filter |
| ++ctrl+r++ | Rohsyntax | FTS5-Syntax unverändert durchreichen (`AND`, `OR`, `NOT`, `"Phrase"`, `präfix*`), wie `search --raw`. Geht auch aus der Eingabe |

Die Hervorhebung in Vorschau und Detailansicht nimmt die Wörter der Eingabe; in Rohsyntax ohne Operatoren, Anführungszeichen und Sterne.

### Anhänge finden { #anhaenge-finden }

`i` schränkt die Suche auf das ein, was einen [Anhang](#anhaenge) hat: bei `event` die Events, die ein Bild oder Dokument tragen, und der Text-Event einer Nachricht mit Bildern (`[Image #1] …`, dieselbe Paarung wie bei `attachment_count`), bei `session` die Sessions mit mindestens einem solchen Event. `image` nimmt nur Bilder, `document` alles andere (PDF, Text). Der Actor-Filter `a` gilt dann auch für den Anhang: `human` sind die Bilder, die man selbst eingefügt hat, `tool` die Bilder aus Tool-Ergebnissen (Screenshots und Ähnliches), davon liegt im Archiv der größte Teil. `memory` hat keine Anhänge und bleibt mit dem Filter leer. Ohne Suchwort listet der Filter **die neuesten Anhänge**: Die leere Suche ist dann kein Hinweis mehr, sondern die Liste der neuesten Events (Zeit, Session, Text-Anfang, `▣` mit der Zahl) beziehungsweise Sessions mit Anhang, damit man ohne Stichwort einsteigen kann; mit Suchwort schränkt der Filter die Treffer ein. Zeitraum, Repo und Projekt-Pin gelten wie sonst. `i` steht in der Fußzeile (`i attached`) und ist dort mit der Maus klickbar wie jeder Hinweis; die Taste ist als `search_has_attachment` über `[keys]` änderbar. Auf der Kommandozeile entspricht dem `search --has-attachment`, siehe [Befehle](10-befehle.md#search).

![Filter „nur mit Anhang“ bei leerer Suche: die neuesten Events und Sessions mit Anhang, der Filter rechts in der Eingabezeile](../assets/screenshots/search-attachment-filter.png)

*Filter „nur mit Anhang“ (`i`) bei leerer Suche: die neuesten Events und Sessions mit Anhang, ohne Suchwort; der Filter steht rechts in der Eingabezeile*

## Bedienung im Überblick { #bedienung }

Was die TUI kann, ist auf oberster Ebene sichtbar und mit der Maus erreichbar; die Taste steht neben dem Element oder in der Fußzeile und bleibt die Abkürzung. Die Tabelle ist die Bestandsaufnahme je Ansicht: **Element** ist ein Name, ein Umschalter oder eine Zeile auf dem Bildschirm, **Fußzeile** ein klickbarer Tastenhinweis, **Taste** eine Funktion, die nur über die Taste (und die Hilfe `?`) erreichbar ist.

| Ansicht | Funktion | Sichtbar und klickbar als |
|---|---|---|
| überall | Ansicht wechseln (`1` bis `5`) | Element: Tab in der Kopfzeile |
| überall | Hilfe, beenden, zurück, neu laden | Fußzeile: `? help`, `q quit`, `esc back`; neu laden (`R`) nur Taste |
| Suche | Typen (`e u g c o I D f s m`) | Element: Typ-Zeile, Zustand in Klammern, Taste davor |
| Suche | Filter Actor, Zeitraum, Repo | Element: `actor:`, `since:`, `repo:` in der Eingabezeile mit ihrem Wert; Fußzeile (`a`, `t`, `r`) |
| Suche | Filter Anhang, Rohsyntax | Element: `attach: …` und `raw` in der Eingabezeile, solange sie an sind; Fußzeile (`i`, `^r`) |
| Suche | Projekt pinnen, Projekt wählen | Element: `project:` und `✕` in der Linie |
| Suche | Treffer öffnen, Fokus wechseln | Element: Treffer und Vorschau; Fußzeile (`enter`, `tab/esc`) |
| Suche, Statistik, Aktivität | Filter Harness (`C`) | Element: `harness:` mit seinem Wert, nur bei [mehreren Harnesses](#harness-filter) |
| Session | Treffer, Tools, ID kopieren, Anhänge, Gedächtnis, zurück | Fußzeile: `n/N`, `T`, `y`, `v`, `M`, `esc` |
| Session | Anfang, Ende, halbe Seiten (`g`, `G`, `u`, `d`) | Taste; Blättern auch mit dem Mausrad |
| Memory | Projekt öffnen | Element: Zeile im Reiter; Fußzeile `enter` |
| Memory | Verlauf, Diff, Basis, Zeitleiste | Element: Datei, Version, Änderung; Fußzeile (`enter`, `d`, `c`, `t`) |
| Anhänge | Anhang wechseln, öffnen | Element: Reiter der Anhänge; Fußzeile (`←/→`, `o`) |
| Statistik | Periode, Dimension | Element: Umschalter oben |
| Statistik | Kennzahl (`e`) | Element: Kacheln `human+agent`, `human`, `sessions`, die gewählte in Akzentfarbe; Fußzeile `e metric` |
| Statistik | Heatmap (`h`) | Element: `heatmap` in der Umschalterzeile, an in Klammern; Fußzeile `h heatmap` |
| Statistik | Zeitfenster, Zoom | Fußzeile: `←/→/-/+ range` |
| Statistik | Grafikmodus (`g`) | Taste; die Statuszeile nennt den Modus |
| Aktivität | Fenster, Zählweise, Balken | Element: Umschalter oben |
| Aktivität | Zeitfenster, heute/zuletzt, Tag wählen und öffnen | Fußzeile (`←/→`, `c/l`, `K/J`, `enter`); Tag auch per Klick |
| Aktivität | Kennzahlen, Reihenfolge | Element: Kennzahlen und die Spalte `day ↓` |
| Tagesansicht | Tag wechseln, Session öffnen, Sessions ein/aus, Zählweise | Fußzeile (`←/→`, `enter`, `space`, `h`) |
| Config | Seiten, Zeilen, Aktionen | Element: Seitennamen, Zeilen; Fußzeile |

Die Funktionen mit **Taste** sind bewusst so: Sie sind Zugriffe, die ein Mensch selten oder nur im Fluss braucht (Blättern, Grafikmodus, neu laden), und die Hilfe (`?`) listet sie mit ihren Aktionsnamen. Eine Funktion, die eine Entscheidung ist (ein Filter, ein Typ, eine Kennzahl), hat ein Element mit sichtbarem Zustand.

### Fußzeile { #fusszeile }

Die Fußzeile zeigt **zuerst die Aktionen der Ansicht**, in der Reihenfolge ihrer Wichtigkeit, danach die globalen Tasten (`1 search • 2 stats • 3 activity • ? help • q quit`). Reicht die Breite nicht, fallen zuerst die Tab-Tasten `3 activity`, `1 search` und `2 stats` weg (die Tabs in der Kopfzeile sind klickbar), `? help` und `q quit` bleiben. Reicht auch das nicht, gibt die Ansicht Hinweise ab, deren Tasten weiter gelten und in der Hilfe stehen: in der Suche (Trefferliste) `↑/↓ move`, `i attached` und `^r raw fts`, in der Session `↑/↓ scroll` und `n/N next/prev hit`, in der Übergabe `↑/↓ scroll` und `u notes about you` (die Kopfzeile schaltet die Notizen per Klick), in der Aktivität `o order`, `p projects`, `s summary figures`, `h` und `c/l this/last`, in der Tagesansicht `↑/↓ move` und `h`. In jeder anderen Ansicht fallen die hinteren Hinweise zuerst weg. So stehen `? help` und `q quit` in jeder Ansicht; erst wenn selbst diese beiden nicht passen, zeigt `…` den abgeschnittenen Rest an. In der Statistik stehen `e metric` und `h heatmap` hinter den Gruppen für Periode, Dimension und Zeitfenster. Die Beschreibungen sind kurz gehalten (`T tools`, `y copy id`, `M memory`), damit die Zeile bei 100 Spalten reicht: In der Session stehen bei 100 Spalten `M memory` und `esc back` vor den globalen Tasten. Hat ein Eingabefeld den Fokus, gehen `?` und `q` in das Feld; statt `? help` und `q quit` steht dort `ctrl+c quit`.

### Leere Zustände { #leere-zustaende }

Wo nichts zu sehen ist, steht, was man tun kann: die Suche ohne Eingabe `type to search`, ohne Treffer `no hits`; der Reiter `memory` ohne Gedächtnis nennt die Quelle (die Hooks und `total-recall ingest --all`, `ingest.store_memory`); ohne Datenbank sagt jede Ansicht `no database`.

## Session

++enter++ auf einem Treffer öffnet die Session als Ebene über der Suche. Die Suche bleibt darunter erhalten: ++esc++ führt mit Eingabe, Treffern, Markierung und Fokus zurück. `1` bis `5` schließen die Detailansicht ebenfalls. `M` springt zum [Gedächtnis des Projekts](#memory-aus-session) der Session.

![Session-Detail mit Treffer, Tool-Aufrufe eingeblendet (`T`)](../assets/screenshots/session.png)

*Session-Detail mit Treffer, Tool-Aufrufe eingeblendet (`T`)*

- **Kopf:** Name (Akzentfarbe) und volle Session-ID (gedämpft), darunter Repo, Branch, Zeitraum mit Dauer, Anzahl menschlicher und Agenten-Events in den Farben der Actors, bei Subagent-Sessions die Eltern-ID. Wurde die Session fortgesetzt oder setzt sie eine andere fort, folgt eine dritte Zeile mit `continued from` bzw. `continued in` und der jeweiligen Session-ID (im Screenshot: die Release-Session setzt „Signierte Releases“ fort). In schmalen Fenstern gewinnt der Name, die ID wird gekürzt.
- **Trennlinie mit Status:** der oberste sichtbare Event (`3/17 events`), der gewählte Treffer (`hit 1/4`), die Position im Verlauf, wenn er länger als das Fenster ist (`top`, `42%`, `bot`), `tools`, wenn Tool-Events eingeblendet sind, und kurz `copied` nach dem Kopieren.
- **Verlauf** wie `show`: eine Trennzeile je Event mit Zeit (gedämpft) und Actor in seiner Farbe, Tool-Aufrufe mit dem Werkzeugnamen in Türkis und gedämpftem Text, damit sie hinter dem Gespräch zurücktreten; Text am Wortende umbrochen. Die Suchwörter sind gelb, fett und unterstrichen, der gewählte Treffer ist invertiert, der markierte Event trägt `◄`. Beim Öffnen steht der Treffer-Event oben; ist er ein Tool-Event, werden Tools automatisch eingeblendet.
- **Blättern** mit ++up++/++down++, ++pgup++/++pgdn++ oder dem Mausrad (drei Zeilen je Schritt).
- `n`/`N` springen zum nächsten/vorigen Treffer, am Ende wieder von vorn. `T` blendet Tool-Aufrufe, Ergebnisse und Automatik ein und aus (wie `show --all`); die Position bleibt am markierten Event. `y` kopiert die Session-ID über OSC 52 in die Zwischenablage, für `show`, `sql` oder Agenten.

## Memory { #memory }

Das Gedächtnis hat einen **Reiter** in der Kopfzeile (`5 memory`, Taste `5`, `total-recall tui memory`) und einen **Viewer** je Projekt. Auf drei Wegen kommt man in den Viewer: aus dem Reiter, aus einem Treffer der Suche und aus einer Session. Die Daten kommen aus dem archivierten [Projekt-Gedächtnis](../explanation/design.md#memory), dieselben wie beim Befehl [`memory`](10-befehle.md#memory); gelesen wird nur, geschrieben nichts.

### Reiter memory { #memory-reiter }

Der Reiter listet die **Projekte mit Gedächtnis**, nach Name sortiert, mit demselben Namen wie `stats --by project` (Definitionen `[[project]]` zuerst). Je Zeile stehen der Name, der **Pfad** des Verzeichnisses (Arbeitsverzeichnis oder Repository einer Session; `~` für das Home-Verzeichnis), der Harness, auf einem [Archiv mit Mandanten](#mandanten) der Mandant, die Zahl der Dateien (bei gelöschten mit Zusatz, `3 files, 1 deleted`) und der Zeitpunkt der letzten Änderung (`-`, wenn es keinen gibt). Ein Projekt mit mehreren Gedächtnis-Verzeichnissen steht mehrfach, der Pfad unterscheidet die Zeilen. Hat dasselbe Verzeichnis ein Gedächtnis in den projects-Ordnern mehrerer Konten ([`projects_dirs`](20-konfiguration.md#projects_dirs)), steht hinter dem Namen das Konto in Klammern, der Name des Ordners, der den projects-Ordner enthält: `kompass (.claude)` und `kompass (arbeit)` im Demo-Archiv; die beiden Zeilen stehen nebeneinander, der Viewer nennt das Konto im Kopf. Ein Projekt ohne Session im Archiv kennt nur den Schlüssel der Harness, und der ist verlustbehaftet (jedes Zeichen außer Buchstaben und Ziffern ist ein `-`): Sein Pfad wird nur gezeigt, wenn er auf diesem Rechner existiert und der einzige ist, der zum Schlüssel passt. Sonst steht `(path unknown)` und der Name ist der Schlüssel (`-home-mara-src-archiv-alt` im Demo-Archiv); solche Zeilen stehen am Ende der Liste. Ein falscher Pfad erscheint nie als sicher. Die Spalten stehen untereinander, ein zu langer Pfad wird links gekürzt (`…`), denn sein Ende unterscheidet. Verzeichnisse ganz ohne Datei blendet der Reiter aus; die Statuszeile zählt sie (`(1 without files)`) und nennt Projekte, Dateien und Versionen. Das ist die Liste, die der Befehl [`memory`](10-befehle.md#memory) je Projekt zusammenfasst.

![Reiter memory: die Projekte mit Gedächtnis, je Verzeichnis Name, Pfad, Harness, Zahl der Dateien und letzte Änderung (`kompass` dreimal: in den projects-Ordnern zweier Konten und als Worktree; ein Projekt ohne bekannten Pfad am Ende, ein leeres Verzeichnis ist ausgeblendet); Enter oder ein zweiter Klick öffnet das Gedächtnis](../assets/screenshots/memory-tab.png)

*Reiter memory: die Projekte mit Gedächtnis, je Verzeichnis Name, Pfad, Harness, Zahl der Dateien und letzte Änderung (`kompass` dreimal: in den projects-Ordnern zweier Konten und als Worktree; ein Projekt ohne bekannten Pfad am Ende, ein leeres Verzeichnis ist ausgeblendet); Enter oder ein zweiter Klick öffnet das Gedächtnis*

**Bedienung.** Mit der Maus: ein Klick auf `5 memory` in der Kopfzeile öffnet den Reiter, das Rad oder ein Klick auf eine Zeile bewegt die Markierung, ein zweiter Klick auf die markierte Zeile öffnet das Gedächtnis des Projekts. Mit der Tastatur: `5`, ++up++/++down++ (`k`/`j`) oder ++pgup++/++pgdn++, ++enter++ öffnet, `T` filtert nach [Mandanten](#mandanten). Der Viewer liegt als Ebene über dem Reiter, die Kopfzeile zeigt `[5 memory] › kompass`; ++esc++ führt zurück in die Projektliste, die Markierung bleibt.

![Der Memory-Viewer aus dem Reiter: der Kopf nennt das Projekt, esc führt zurück in die Projektliste](../assets/screenshots/memory-tab-viewer.png)

*Der Memory-Viewer aus dem Reiter: der Kopf nennt das Projekt, esc führt zurück in die Projektliste*

![Das Gedächtnis von kompass im projects-Ordner des zweiten Kontos arbeit: eigene Dateien, der Kopf nennt das Konto in Klammern](../assets/screenshots/memory-tab-account.png)

*Die Zeile `kompass (arbeit)` mit ++enter++ geöffnet: dasselbe Projekt im projects-Ordner des zweiten Kontos, mit eigenen Dateien und Fassungen; Kopf und Kopfzeile nennen das Konto*

### Viewer { #memory-viewer }

Der **Memory-Viewer** eines Projekts ist eine Ebene neben der Session: Wer von einem Treffer des Typs `memory` kommt (++enter++ in der [Suche](#suche)), findet die Suche darunter erhalten, ++esc++ führt zurück, `1` bis `5` schließen die Ebene. Der Tab in der Kopfzeile zeigt dann `› memory`.

### Aus der Session { #memory-aus-session }

`M` im Session-Detail (Hinweis `M memory` in der Fußzeile, mit der Maus klickbar) öffnet das Gedächtnis des **Projekts der Session**: das Git-Repository der Session, sonst ihr Arbeitsverzeichnis, gefunden über dieselbe Projektzuordnung wie die Suche. Hat das Projekt Gedächtnis in mehreren projects-Ordnern, ist es das im Ordner, in dem das Transkript der Session liegt (symbolische Links aufgelöst). ++esc++ führt zurück in die Session. Hat das Projekt kein Gedächtnis, bleibt die Session stehen und die Trennlinie sagt `no memory for kompass`; eine Session ohne Verzeichnis meldet `no project for this session`.

![Taste M im Session-Detail: das Gedächtnis des Projekts der Session, esc führt zurück in die Session](../assets/screenshots/session-memory.png)

*Taste M im Session-Detail: das Gedächtnis des Projekts der Session, esc führt zurück in die Session*

![Memory-Viewer eines Projekts: links die Dateien mit MEMORY.md als Index, die gelöschte Datei zuletzt, rechts der Inhalt als lesbares Markdown](../assets/screenshots/memory.png)

*Memory-Viewer eines Projekts: links die Dateien mit MEMORY.md als Index, die gelöschte Datei zuletzt, rechts der Inhalt als lesbares Markdown*

Der Viewer hat drei Seiten; ++esc++ geht immer eine Seite zurück, von den Dateien schließt es die Ebene.

- **Dateien:** links die Dateien des Projekts, `MEMORY.md` (der Index) zuerst, dann die übrigen nach Pfad, **gelöschte Dateien zuletzt**, gedämpft und mit `✗`. Rechts steht der Inhalt der markierten Datei wie in der Vorschau der Suche, als lesbares Markdown; die Suchwörter sind hervorgehoben, liegt der erste Treffer tief in der Datei, steht die Ansicht dort. Die Datei des Treffers ist beim Öffnen markiert. Je Zeile steht die Zahl der Versionen (`3×`). Die Statuszeile zählt Dateien und Löschungen.
- **Verlauf:** ++enter++ auf einer Datei listet ihre Versionen, die neueste oben: Zeitpunkt, Größe, `now` für den heutigen Stand, `✗ … deleted` für eine Löschung. Rechts steht der Inhalt der markierten Version, im Kopf `version 2 of 3`: so zeigt die Ansicht einen **früheren Stand**. Bei einer Löschung steht dort ein Hinweis; die Version darunter zeigt, was die Datei zuletzt enthielt.

![Verlauf einer Memory-Datei: links die Versionen, neueste zuerst, rechts ein früherer Stand](../assets/screenshots/memory-history.png)

*Verlauf einer Memory-Datei: links die Versionen, neueste zuerst, rechts ein früherer Stand*

- **Diff:** `d` schaltet die rechte Spalte des Verlaufs auf den **Zeilendiff** um, zuerst gegen die Version davor (die erste Version gegen nichts, alle Zeilen sind neu). `c` merkt die markierte Version als **Basis** (`base` in der Liste): Der Diff läuft dann von der Basis zur markierten Version, egal in welcher Reihenfolge, bis ein zweites `c` auf derselben Version die Basis wieder löst. So lassen sich zwei beliebige Versionen vergleichen. Hinzugefügte Zeilen stehen grün hinter `+`, entfernte rot hinter `-`, je Änderung ein Block mit drei Zeilen Kontext und der Kopfzeile `@@ -alt +neu @@`; die Farben sind nur die Zugabe, `+` und `-` tragen die Information. Der Kopf nennt beide Versionen mit Zeit und die Zahl der Zeilen (`+8 -3`). Eine Löschung hat keinen Diff; die Version nach einer Löschung gilt als neu.
- **Zeitleiste:** `t` (auf den Dateien oder im Verlauf) zeigt, **was im Projekt wann geschah**: eine Zeile je Version einer Datei, die neueste oben, mit Zeit, Zeichen (`+` hinzugefügt, `~` geändert, `✗` gelöscht), Pfad und der Änderung der Größe. Eine Datei, die nach einer Löschung wiederkommt, gilt als hinzugefügt. Rechts steht der Diff der markierten Änderung, bei einer Ergänzung der Inhalt, bei einer Löschung ein Hinweis. ++enter++ öffnet den Verlauf der Datei auf dieser Version; ++esc++ führt von dort in die Zeitleiste zurück.

![Diff zweier Versionen einer Memory-Datei: hinzugefügte Zeilen grün mit +, entfernte rot mit -, je Änderung ein Block mit Kontext](../assets/screenshots/memory-diff.png)

*Diff zweier Versionen einer Memory-Datei: hinzugefügte Zeilen grün mit +, entfernte rot mit -, je Änderung ein Block mit Kontext*

![Zeitleiste eines Projekts: was wann hinzukam, sich änderte oder gelöscht wurde, rechts der Diff der markierten Änderung](../assets/screenshots/memory-timeline.png)

*Zeitleiste eines Projekts: was wann hinzukam, sich änderte oder gelöscht wurde, rechts der Diff der markierten Änderung*

![Verlauf einer gelöschten Memory-Datei: die Löschung steht als eigene Version oben](../assets/screenshots/memory-deleted.png)

*Verlauf einer gelöschten Memory-Datei: die Löschung steht als eigene Version oben*

Der Zeitpunkt einer Version ist die Änderungszeit der Datei, bei einer Löschung der Zeitpunkt des Scans, der sie vermisst hat. Gesehen wird nur, was ab dem ersten Lauf nach [Migration 8](../explanation/design.md#memory) archiviert wurde; frühere Stände gibt es nicht. Der Zeitpunkt in der Zeitleiste ist der der Version. Blättern im Text mit `b`/`f` (++pgup++/++pgdn++) oder dem Mausrad über der rechten Spalte, die Markierung mit ++up++/++down++ oder dem Mausrad über der Liste.

## Übergabe { #handoff }

Die Ansicht **Übergabe** zeigt die Übersicht **eines** Projekts für den nächsten Agenten: genau das Markdown von [`total-recall handoff`](10-befehle.md#handoff), lesbar dargestellt, mit Kopieren und Sichern. Anleitung: [Projekt übergeben](../how-to/57-projekt-uebergeben.md), je Harness: [Claude Code](../how-to/58-uebergabe-claude-code.md), [Crush](../how-to/58-uebergabe-crush.md), [OpenCode](../how-to/58-uebergabe-opencode.md), [Vibe](../how-to/58-uebergabe-vibe.md).

**Öffnen.** `h` im Session-Detail (Projekt der Session) oder im Reiter [`5 memory`](#memory-reiter) (markiertes Projekt); mit der Maus ein Klick auf `h handoff` in der Fußzeile. Ist der Reiter nach Mandant gefiltert, übernimmt die Ansicht den Mandanten. ++esc++ führt zurück, `1` bis `5` schließen die Ebene. Ein Projekt ohne Gedächtnis erreichst du über eine seiner Sessions.

![Die Übersicht von wetterwarte, aus dem Reiter memory geöffnet: oben Größe, Mandant, Notizen über die Person und Ziel-Harness](../assets/screenshots/handoff.png)

*Die Übersicht von wetterwarte, aus dem Reiter memory geöffnet: oben Größe, Mandant, Notizen über die Person und Ziel-Harness*

![Dieselbe Ansicht aus einer Session: die Kopfzeile zeigt den Weg](../assets/screenshots/handoff-session.png)

*Dieselbe Ansicht aus einer Session: die Kopfzeile zeigt den Weg*

**Lesen.** Scrollen mit ++up++/++down++ (`k`/`j`), ++pgup++/++pgdn++, `g`/`G` oder dem Mausrad. Kopiert und gesichert wird immer das unveränderte Markdown, mit derselben Grenze von 16384 Bytes und derselben zweiten Maskierung wie beim Befehl.

![Ende der Übersicht (G)](../assets/screenshots/handoff-end.png)

*Ende der Übersicht (G)*

**Kopieren und Sichern.** `c` (oder `y`) legt die Übersicht in die Zwischenablage (über OSC 52, das Terminal muss es erlauben). `s` sichert sie wie [`handoff --save`](10-befehle.md#handoff-save): `handoff/<projekt>/AGENTS.md` neben dem Archiv, Datei `0600`, Ordner `0700`, mit Mandanten-Wahl `<projekt>@<mandant>`. Es gelten dieselben Sperren: in einem Git-Repository nur, wenn die Datei ignoriert ist, und nur eine frühere Übersicht wird ersetzt. Sonst steht `not saved: …` mit dem Grund darunter.

![Mit c kopiert](../assets/screenshots/handoff-copied.png)

*Mit c kopiert*

![Mit s gesichert: darunter der Pfad](../assets/screenshots/handoff-saved.png)

*Mit s gesichert: darunter der Pfad*

**Ziel-Harness.** `C` (oder Klick auf `harness:`) schaltet weiter: keine → `crush` → `opencode` → `vibe` → `claude`. Nach dem Sichern stehen darunter die Zeilen zum Einbinden wie bei `--harness`; das Home-Verzeichnis ist als `~` gekürzt. `w` kopiert die Zeilen allein, mit vollem Pfad. total-recall schreibt sie in keine Datei.

![Ziel gewählt, noch nicht gesichert](../assets/screenshots/handoff-harness-unsaved.png)

*Ziel gewählt, noch nicht gesichert*

![Ziel Crush, gesichert](../assets/screenshots/handoff-crush.png)

*Ziel Crush, gesichert*

![Ziel OpenCode](../assets/screenshots/handoff-opencode.png)

*Ziel OpenCode*

![Ziel Vibe](../assets/screenshots/handoff-vibe.png)

*Ziel Vibe*

![Ziel Claude Code](../assets/screenshots/handoff-claude.png)

*Ziel Claude Code*

![Mit w die Zeilen kopiert](../assets/screenshots/handoff-lines-copied.png)

*Mit w die Zeilen kopiert*

**Mandanten und Notizen über die Person.** `u` (oder Klick auf `notes about you:`) nimmt Gedächtnis-Dateien vom Typ `user` mit (`--include-user`). Gehören die Sessions mehreren [Mandanten](#mandanten), gibt es ohne Wahl keine Übersicht: `T` (oder Klick auf `tenant:`) schaltet die Mandanten durch (`--tenant`); das Gedächtnis bleibt dann weg. Die Wahl der Notizen und der Harness bleibt, solange die TUI läuft, auch nach einem Ansichtswechsel und für das nächste Projekt.

![Mit u: notes about you: on](../assets/screenshots/handoff-user.png)

*Mit u: notes about you: on*

![Mehrere Mandanten: zuerst wählen](../assets/screenshots/handoff-tenants.png)

*Mehrere Mandanten: zuerst wählen*

![Ein Mandant gewählt: nur seine Sessions](../assets/screenshots/handoff-tenant.png)

*Ein Mandant gewählt: nur seine Sessions*

![Hilfe der Übergabe (?)](../assets/screenshots/handoff-help.png)

*Hilfe der Übergabe (?)*

![Bei 80×24](../assets/screenshots/handoff-narrow.png)

*Bei 80×24*

**Nur im Befehl:** `--out`, `--sessions`, `--max-bytes` und `--json`.

## Anhänge { #anhaenge }

Bilder und Dokumente, die Claude Code in einer Nachricht oder einem Tool-Ergebnis mitschickt, liegen als Blob im Archiv ([`blobs`](../explanation/design.md#blobs), Schema v5, aufgenommen seit v1.3.0). Die TUI zeigt sie an drei Stellen:

- **Markierung in der Trefferliste:** Ein Event-Treffer mit Anhang trägt hinter der Zeit `▣` und die Zahl der Anhänge (`▣2`); die Vorschau nennt unter dem Text des Events jeden Anhang mit Typ und Größe, die Fußzeile den Hinweis `v view attachments`. Sessions und Treffer ohne Anhänge bleiben unverändert. Eine Nachricht mit Bildern besteht im Archiv aus mehreren Events derselben Transkriptzeile: erst der Text (`[Image #1] …`), dann je ein Event pro Bild oder Dokument. Eine Textsuche trifft meist den Text; damit man von dort zum Bild kommt, trägt auch das Text-Event die Anhänge seiner Nachricht (die der anderen Events derselben Zeile), und `v` öffnet das erste dieser Bilder. Ein `[Image #n]` ohne Blob im Archiv (nicht gespeichert, nicht mitgeliefert) bleibt unmarkiert.
- **Markierung in der Session:** Die Trennzeile eines Events mit Anhängen endet auf `▣` und der Zahl; die Fußzeile nennt `v` nur in einer Session, die Anhänge hat. Mit ausgeblendeten Tools zählen nur die Events, die zu sehen sind.
- **Anhang-Viewer:** `v` öffnet ihn als dritte Ebene neben Session und Memory: Er blättert durch **alle Anhänge der Session** in der Reihenfolge des Verlaufs, beginnend beim Anhang des Events, bei dem man war (in der Session: der markierte Event, sonst der erste Event mit Anhang ab der obersten sichtbaren Zeile). Der Tab zeigt `› attachments`, aus der Session `› session › attachments`; ++esc++ führt dorthin zurück, wo man herkam, `1` bis `5` schließen die Ebene. Über dem Inhalt stehen die Reiter der Anhänge (Nummer, Typ, Größe, der markierte in Klammern); ++left++/++right++ oder ein Klick auf einen Reiter wechseln, ++up++/++down++ und ++pgup++/++pgdn++ scrollen, was länger ist als das Fenster.

![Treffer mit Anhang: in der Liste die Markierung ▣ mit der Zahl der Anhänge, in der Vorschau eine Zeile je Anhang, in der Fußzeile die Taste v](../assets/screenshots/search-attachment.png)

*Treffer mit Anhang: in der Liste die Markierung ▣ mit der Zahl der Anhänge, in der Vorschau eine Zeile je Anhang, in der Fußzeile die Taste v*

Was der Viewer zeigt, richtet sich nach dem Medientyp (`internal/docmeta`):

| Typ | Darstellung |
|---|---|
| PNG, JPEG, GIF, WebP | das **Bild als Text** (`internal/imgtext`): eine Zelle je Block von Pixeln, ein Schattenzeichen (` ░▒▓█`) nach der Helligkeit des Blocks, in der Farbe des Blocks. Das Zeichen trägt das Bild allein, es bleibt deshalb auch mit `NO_COLOR` lesbar; auf einem hellen Terminal ist die Schattierung umgekehrt. Das Bild wird an Breite und Höhe des Fensters angepasst, ohne es zu verzerren (eine Zelle ist doppelt so hoch wie breit), und nie größer gezeichnet als es ist. Über 40 Millionen Pixel wird es nicht dekodiert |
| PDF | die **Metadaten**: Version, Seitenzahl, Titel, Autor, Erzeuger. Sie werden aus den Bytes der Datei gelesen (keine PDF-Bibliothek); steht der Seitenbaum in einem komprimierten Objektstrom, fehlt die Seitenzahl, und ein Titel in Hex-Schreibweise wird nicht angezeigt |
| Text (`text/*`, JSON, SVG) | der **Anfang des Textes** (höchstens 64 KiB), umbrochen; Daten, die kein UTF-8 sind, zeigt der Viewer nicht |
| anderes | der Medientyp, die Größe und der Hash |

Zu jedem Anhang gehört der Kopf (Typ, Größe, Position unter den Anhängen, die ersten zwölf Zeichen des Hashes) und am Ende der Befehl, der die Daten in eine Datei schreibt: `total-recall blob HASH --out DATEI` ([`blob`](10-befehle.md#blob)); das ist die Rückfallebene für alles, was die TUI nicht zeigt, und für Terminals, die gar nichts zeigen.

**Extern öffnen:** `o` oder ++enter++ schreibt den Anhang in eine Datei in einem privaten Verzeichnis (`total-recall-…` im temporären Verzeichnis, Modus 0700, Datei 0600, Name aus Hash und Endung des Medientyps) und übergibt sie dem Programm des Systems: `open` unter macOS, `xdg-open` unter Linux und den BSDs, `start` unter Windows. Die Statuszeile nennt den Pfad. Geht es nicht (kein Programm, Daten nicht gespeichert), steht dort der Grund und der Befehl `total-recall blob`. Das Verzeichnis bleibt stehen, weil das Programm die Datei noch lesen kann, wenn die TUI endet; das System räumt sein temporäres Verzeichnis selbst auf.

**Ohne Daten:** Mit `[ingest] store_blobs = false` bleibt der Verweis im Archiv, die Daten nicht; der Viewer zeigt dann `data not stored` und lässt das Öffnen aus.

**Bilder über das Terminal-Protokoll:** In einem Terminal mit Kitty Graphics (Ghostty, kitty, herdr) zeigt der Viewer ein Bild als echtes Bild statt als Text. Die Erkennung ist die der Charts (siehe [Grafikmodi](#grafikmodi)): Beim Start wird das Terminal einmal sondiert, mit Zeitlimit, und ein Bild gibt es nur, wenn die Sondierung beantwortet wird und die Umgebung ein Terminal mit Unicode-Platzhaltern nennt; sonst bleibt es beim Text-Bild. Die Einstellung steht in `[tui] images` ([Konfiguration](20-konfiguration.md#tui)): `auto` (Default), `text` (nie ein Bild, nichts wird gesendet, auch keine Sondierung) oder `kitty` (erzwingen, ohne Sondierung). **`NO_COLOR` schaltet auf Text**, auch bei `kitty`: Die Platzhalter tragen die Bild-ID in ihrer Vordergrundfarbe, ein Renderer ohne Farben zerstört sie. Die Statuszeile sagt, was gerade gilt: `image: kitty`, oder `image: text` mit dem Grund (`probing…`, `not detected`, `no answer`, `NO_COLOR`, `no placeholders in …`). Das Bild passt in Breite und Höhe des Fensters (nie verzerrt) und wird mit dem Blättern ausgetauscht; beim Wechsel zu einem Dokument, bei einer Größenänderung, mit ++esc++ und beim Wechsel der Ansicht wird es sauber aus dem Terminal entfernt (Kitty-Löschbefehl für die eigene Bild-ID `47`, die der Charts ist eine andere). Die Bilder gehen als PNG in Stücken (Direktübertragung); in tmux braucht es wie bei den Charts `allow-passthrough`.

![Anhang-Viewer: ein Bild als Text (Schattierung und Farbe je Zelle), oben die Reiter der Anhänge der Session, unten der Befehl total-recall blob](../assets/screenshots/attachment-image.png)

*Anhang-Viewer: ein Bild als Text (Schattierung und Farbe je Zelle), oben die Reiter der Anhänge der Session, unten der Befehl total-recall blob*

![Anhang-Viewer: ein Dokument mit seinen Metadaten (PDF: Seiten, Titel, Autor)](../assets/screenshots/attachment-document.png)

*Anhang-Viewer: ein Dokument mit seinen Metadaten (PDF: Seiten, Titel, Autor)*

![Anhang-Viewer in einem schmalen Terminal: das Bild wird an Breite und Höhe angepasst](../assets/screenshots/attachment-narrow.png)

*Anhang-Viewer in einem schmalen Terminal (80×24): das Bild wird an Breite und Höhe angepasst*

![Session mit Anhängen: hinter dem Kopf eines Events mit Bild oder Dokument steht ▣ mit der Zahl, v öffnet den Viewer](../assets/screenshots/session-attachment.png)

*Session mit Anhängen: hinter dem Kopf eines Events mit Bild oder Dokument steht ▣ mit der Zahl, `v` öffnet den Viewer*

## Statistik

![Statistik: gestapeltes Chart je Tag und Projekt, Kacheln mit Kennzahlen, Tabelle; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) in den Farben aus `[[project]]`](../assets/screenshots/stats.png)

*Statistik: gestapeltes Chart je Tag und Projekt, Kacheln mit Kennzahlen, Tabelle; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) tragen ihre Farbe aus `[[project]]`, die übrigen Projekte die freien Reihenfarben*

- **Umschalter** oben: Periode (`d` Tage, `w` Wochen, `m` Monate) und Dimension (`p` Projekt, `a` Agent, `v` Verzeichnis; auf einem Archiv mit [Mandanten](#mandanten) auch `t` Mandant, dazu der Filter `tenant:`), der aktive Wert in Klammern. Bei mehreren Harnesses dazu der Filter [`harness:`](#harness-filter). Rechts der gezeigte Zeitraum. Die Dimension Agent trennt je Harness Hauptsessions und Subagenten (`claude main`, `claude subagent`, `crush main`, `crush subagent`, `opencode main`, `opencode subagent`, `vibe main`, `vibe subagent`); so steht jede weitere Harness wie [Crush](../how-to/25-crush-anbinden.md), [OpenCode](../how-to/26-opencode-anbinden.md) oder [Vibe](../how-to/29-vibe-anbinden.md#6-auswerten) als eigene Reihe da.

![Statistik je Agent: Hauptsessions und Subagenten je Harness, claude, crush und opencode getrennt](../assets/screenshots/stats-agent.png)

*Statistik je Agent (`a` oder ein Klick auf `agent`): je Harness Hauptsessions und Subagenten; die Zeilen der Tabelle ergeben zusammen die Kacheln. Auf der Kommandozeile: `total-recall stats --period day --by agent`*
- **Zeitfenster:** Standard sind die letzten 28 Tage, 16 Wochen oder 12 Monate bis heute. ++left++ und ++right++ (ebenso `,` und `.` oder `[` und `]`) verschieben um ein ganzes Fenster, `-` und `+` halbieren bzw. verdoppeln die Anzahl Perioden (mindestens eine, höchstens das Achtfache des Standardfensters). Ein Periodenwechsel springt auf das Standardfenster, das die zuletzt gezeigte Periode enthält. Periode und Dimension beim Start: `stats_period` und `stats_dimension` in [`[tui]`](20-konfiguration.md#tui).
- **Kacheln** unter den Umschaltern: die Summe aus menschlichen und Agenten-Events (`human+agent`; der Name sagt, was gezählt wird: in der Suche ist `event` dagegen **jedes** Event, auch von `peer`, `automation` und `tool`), davon `human` und `agent` in den Farben der Actors, danach `peer` und `automation` als eigene Zahlen (Events dieser Actors im Fenster, nur wenn es welche gibt; sie sind **nicht** in `human+agent` enthalten, aber so ist die Summe prüfbar: `human+agent + peer + automation` zusammen mit den Tool- und System-Events ergeben die Events des Archivs im Fenster), die eindeutigen Sessions und die Perioden mit Aktivität, jede Zahl fett hinter einem Akzentbalken. Bei wenig Breite fällt zuerst die Kachel der aktiven Perioden weg, die Zahlen der Summe bleiben. Dasselbe Zählen auf der Kommandozeile: `total-recall sql "select actor, count(*) from events where actor in ('human','agent','peer','automation') and ts >= … and ts < … group by actor"` (Zeitgrenzen des Fensters in UTC); gegen das Demo-Archiv und das Fenster des Screenshots oben ergibt es `agent 1864`, `human 531`, `peer 28`, `automation 7`, genau die Kacheln. Die Zeile weicht, wenn das Chart sonst unter seine Mindesthöhe von acht Zeilen fiele, etwa mit Heatmap bei 80×24.
- **Kennzahl:** `e` wechselt zwischen `human+agent` (menschliche plus Agenten-Events), `human` und `sessions`, ebenso ein Klick auf die Kachel `human+agent`, `human` bzw. `sessions`; die gewählte steht in der Akzentfarbe, der Titel über dem Chart nennt sie.

![Statistik mit der Kennzahl human: die Kachel human ist hervorgehoben, das Chart zählt nur menschliche Events](../assets/screenshots/stats-metric.png)

*Kennzahl human: die Kachel ist hervorgehoben, das Chart zählt nur menschliche Events; ein Klick auf eine Kachel wählt die Kennzahl wie e*

**CLI.** Die Zahlen hinter dem Chart liefert [`stats --period … --by project`](10-befehle.md#stats-period): je Periode und Projekt Sessions, menschliche und Agenten-Events (`HUMAN`, `AGENT`); ihre Summe ist die Kachel `human+agent` (Demo-Archiv, gekürzt):

```sh
total-recall stats --period week --by project --since 2026-10-05 --until 2026-11-01 | head -6
```

```text
PERIOD    KEY                 SESSIONS  HUMAN  AGENT
2026-W41  kompass             21        73     217
2026-W41  wetterwarte         9         35     110
2026-W41  fahrtenbuch         2         10     50
2026-W41  /home/mara/notizen  2         8      22
2026-W41  dotfiles            1         4      14
```
- **Chart:** eine gestapelte Säule je Periode, Segmente sind die sechs größten Werte der Dimension über das ganze Fenster plus `other`. Die Legende steht darunter; die Farben bleiben beim Umschalten stabil. Farben unterscheiden die Segmente. Perioden ohne Aktivität bleiben leer, die Achse ist lückenlos. Bei Periode Tag sind die Achsenbeschriftungen von Feiertagen (aus `bundesland` in [`[work]`](20-konfiguration.md#work)) magenta und die des Wochenendes blass, nur im Text-Chart.
- **Tabelle** (Spaltenköpfe in der Akzentfarbe): dieselben Reihen mit zwei Session-Zahlen, menschlichen und Agenten-Events und Anteil an allen Events. `sessions` zählt die eindeutigen Sessions im ganzen Zeitfenster, jede einmal. `session-days`, `session-weeks` bzw. `session-months` (je nach Periode) summiert die Sessions je Periode, so wie das Chart sie zeigt: eine Session, die an drei Tagen aktiv war, zählt bei Tagen dreimal. Die Differenz der beiden Spalten zeigt, wie viele Sessions über Periodengrenzen liefen.
- **Statuszeile:** Grafikmodus, Anzahl Perioden, Dauer der Abfrage, Zustand der Heatmap. Ergebnisse werden je Kombination gecacht; Zurückschalten ist sofort.

Die Dimensionen:

| Dimension | Schlüssel | Anzeige |
|---|---|---|
| `project` | Git-Root der Session, sonst ihr Arbeitsverzeichnis; Subagent-Sessions zählen zur Eltern-Session, Worktrees zum Hauptrepo | Basisname des Pfads. Gleiche Basisnamen bekommen das Elternverzeichnis dazu (`a/tools`, `b/tools`) |
| `agent` | `claude main` (Session ohne Eltern) oder `claude subagent` | unverändert |
| `directory` | Arbeitsverzeichnis der Session, bei Subagents das der Eltern-Session | voller Pfad |
| `tenant` | [Mandant](20-konfiguration.md#tenant) der Session; die Sessions der Prüfliste unter `(review)`, die ohne Mandanten unter `(none)` (nur auf einem [Archiv mit Mandanten](#mandanten)) | unverändert |

### Heatmap

`h` oder ein Klick auf `heatmap` in der Umschalterzeile (an: `[heatmap]`) blendet unter dem Chart die Heatmap Wochentag × Stunde für das Zeitfenster ein (Daten wie `stats`, Kennzahl wie das Chart). Je voller die Zelle (`░▒▓█`), desto näher am Maximum, das der Titel nennt; die Farbe läuft dazu von blass nach kräftig, auf dunklem Hintergrund von Dunkel- nach Hellblau, auf hellem umgekehrt. Leere Zellen bleiben frei.

![Heatmap Wochentag × Stunde unter dem Chart](../assets/screenshots/heatmap.png)

*Heatmap Wochentag × Stunde unter dem Chart*

**CLI.** `stats` ohne `--period` und `--by` druckt dieselbe Tabelle als Zahlen, am Ende des Aufrufs (Demo-Archiv, `--since 2026-10-05 --until 2026-11-01`):

```text
human events per weekday × hour
     00  01  02  03  04  05  06  07  08  09  10  11  12  13  14  15  16  17  18  19  20  21  22  23
Mon  .   .   .   .   .   .   .   .   .   7   10  13  9   14  10  13  12  12  3   .   .   .   .   .
Tue  .   .   .   .   .   .   .   .   5   9   13  11  14  11  12  12  10  9   1   .   5   4   2   .
```

Die Heatmap braucht zehn Zeilen. Bleibt dem Chart daneben weniger als seine Mindesthöhe von acht Zeilen, wechselt sie in ein **kompaktes Layout** mit neun Zeilen: die Stundenbeschriftung rückt in die Achsenzeile, die Legende der Schattierungen von leer bis Maximum (`░▒▓█`) steht im Titel. Bei 80×24 passen so Chart und Heatmap untereinander; die Tabelle bleibt dafür ausgeblendet. In beiden Layouts werden die Zellen schmaler, bis jede Stunde eine Spalte hat, dann steht nur noch jede zweite Stunde dran.

![Statistik mit Heatmap bei 80×24: kompaktes Layout, Stunden in der Achsenzeile, Legende im Titel, Tabelle ausgeblendet](../assets/screenshots/heatmap-compact.png)

*Statistik mit Heatmap bei 80×24: kompaktes Layout, Stunden in der Achsenzeile, Legende im Titel, Tabelle ausgeblendet*

Reichen auch neun Zeilen nicht (Terminal unter 24 Zeilen), bleibt die Heatmap ausgeblendet und die Statuszeile sagt `heatmap needs more rows`.

## Aktivität

Die dritte Ansicht (`3`, `total-recall tui activity`) zeigt je Tag die **erste und letzte Aktivität**: ein Notnagel für vergessenes Ein- und Ausstempeln. Dieselben Daten liefert [`stats --workday`](10-befehle.md#stats-workday) als Text und JSON.

![Eine Woche: Kernzeit 09–17 als Band, Balken je Tag, Feiertag, Wochenarbeitszeit und Kennzahlen](../assets/screenshots/activity-week.png)

*Eine Woche: Kernzeit 09–17 als Band, Balken je Tag, Feiertag, Wochenarbeitszeit und Kennzahlen*

![Ein Monat (`m`): Monatsarbeitszeit gegen das Soll der Arbeitstage, Feiertag ohne Soll](../assets/screenshots/activity-month.png)

*Ein Monat (`m`): Monatsarbeitszeit gegen das Soll der Arbeitstage, Feiertag ohne Soll*

![Mit ++up++ drei Tage zurückgeblättert: ein gleitendes Fenster von sieben Tagen, Freitag bis Donnerstag, mit Kopfzeile und Kennzahlen für genau diese Tage; die Tage davor füllen den Bildschirm, gedämpft](../assets/screenshots/activity-days.png)

*Mit ++up++ drei Tage zurückgeblättert: ein gleitendes Fenster von sieben Tagen, Freitag bis Donnerstag, mit Kopfzeile und Kennzahlen für genau diese Tage; die Tage davor füllen den Bildschirm, gedämpft*

![Mit `o` der neueste Tag oben: die Woche steht markiert am Anfang, die Tage davor folgen darunter](../assets/screenshots/activity-top.png)

*Mit `o` der neueste Tag oben: die Woche steht markiert am Anfang, die Tage davor folgen darunter*

![Mit `p` die Balken in Projektfarben: jedes Segment zeigt das Projekt mit den meisten Nachrichten in dieser Zeit, Lücken bleiben gedämpft, die Legende nennt die Projekte der Woche mit Farbe, Zeichen und Zahl der Nachrichten; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) haben ihre Farbe aus `[[project]]`, die übrigen die freien Reihenfarben](../assets/screenshots/activity-projects.png)

*Mit `p` die Balken in Projektfarben: jedes Segment zeigt das Projekt mit den meisten Nachrichten in dieser Zeit, Lücken bleiben gedämpft, die Legende nennt die Projekte der Woche mit Farbe, Zeichen und Zahl der Nachrichten; kompass (blau), wetterwarte (violett) und fahrtenbuch (türkis) haben ihre Farbe aus `[[project]]`, die übrigen die freien Reihenfarben*

- **Umschalter** oben: Zeitfenster (`d` ein Tag, `w` eine ISO-Woche ab Montag, `m` ein Monat), was zählt (`human`, der Standard: nur eigene Nachrichten, denn Agent-Events laufen nachts weiter und dehnen die Spanne; `h` schaltet auf `all`, eigene Nachrichten und Agent-Events wie in der Statistik; den Standard setzt `count` in [`[work]`](20-konfiguration.md#work)) und was die Balken färbt (`bars: hours` nach Kernzeit, der Standard; `p` schaltet auf `projects`, siehe [Projektfarben](#aktivitat); den Standard setzt `activity_projects` in [`[tui]`](20-konfiguration.md#tui)). Rechts das Fenster: `this week`/`last week` (bzw. `today`/`yesterday`, `this month`/`last month`), Kalenderwoche oder Monat und der erste und letzte Tag; ein Feiertag steht bei einem einzelnen Tag mit Namen dahinter. Wird die Zeile zu schmal, entfallen rechts zuerst `this week` und die Kalenderwoche, dann stehen Kalenderwoche oder Monat allein.
- **Kopfzeile** bei Woche und Monat: die Arbeitszeit der Periode (Summe der Spannen, fett und gefärbt: türkis unter, grün im Rahmen, orange über dem Wochenrahmen `weekly_low`–`weekly_high`, bei einer Woche mit fünf Arbeitstagen 32–48 h, sonst anteilig), die Tage mit Aktivität, das Soll (Tagessoll × Arbeitstage der Periode) mit dem Saldo dagegen und die Feiertage der Periode mit Namen. Arbeitstage sind Montag bis Freitag ohne Feiertage, mit oder ohne Aktivität, aber nur bis heute: in der laufenden Woche oder dem laufenden Monat zählen künftige Tage noch nicht. Ein vergessener Tag oder Urlaub drückt den Saldo also, ein Feiertag nicht.
- **Zeitfenster:** Start ist die aktuelle Woche (`activity_window` in [`[tui]`](20-konfiguration.md#tui)). Die Periode (`d`, `w`, `m`) bestimmt, **welche Tage Kopfzeile, Soll, Saldo, Kennzahlen und Legende zusammenfassen**, nicht die Länge der Liste: Die Zeilen füllen immer die ganze Höhe zwischen Kopf- und Fußzeile. Vor der Periode stehen so viele frühere Tage, wie Platz ist, gedämpft; die Tage der Periode tragen links die Markierung `▎`. Auf einem hohen Terminal sind das viele Tage, auf einem kleinen wenige, nach einer Größenänderung passt sich die Liste sofort an. Ist die Periode länger als der Platz (ein Monat auf 24 Zeilen), scrollen ihre Zeilen. ++left++ und ++right++ (ebenso `,` und `.` oder `[` und `]`) verschieben die Periode um eine ganze Periode: einen Tag, eine Woche oder einen Monat. `c` springt in die aktuelle Periode (heute, diese Woche, dieser Monat), `l` in die vorige (gestern, letzte Woche, letzter Monat). Ein Periodenwechsel behält den zuletzt gezeigten Tag bei: aus der letzten Woche führt `m` in den Monat, der ihren letzten Tag enthält.
- **Tageweise blättern:** ++up++ und ++down++ (`k`/`j`, ebenso das Mausrad) zeigen die Zeile über der obersten bzw. unter der untersten. Passen nicht alle Zeilen der Periode auf den Bildschirm, scrollen sie erst; sonst rückt die Periode um einen Tag, und mit ihr die ganze Liste. Woche und Monat werden so zu einem **gleitenden Fenster**, das seine Länge behält: sieben Tage bzw. die Tage des Monats, in dem es begann (Dezember: 31, auch über den Jahreswechsel). Kopfzeile, Soll, Saldo und Kennzahlen gelten für genau die markierten Tage; die Kalenderwoche bzw. der Monat stehen rechts oben nur, wenn das Fenster wieder eine ganze Woche (Montag bis Sonntag) oder einen ganzen Monat zeigt. `c`, `l`, `d`, `w` und `m` richten wieder am Kalender aus. Das Fenster endet nie nach der laufenden Periode: in dieser Woche oder diesem Monat führt der Schritt Richtung Gegenwart nicht weiter, weiter zurück führt er bis in die laufende Periode; ++right++ springt eine Periode vor, höchstens bis dahin.
- **Reihenfolge:** Der neueste Tag steht unten, wie in einem Protokoll; `o` (oder ein Klick auf `day` im Spaltenkopf) stellt ihn nach oben und zurück. Der Pfeil im Spaltenkopf zeigt, wohin die Zeit läuft: `day ↓` neuester Tag unten, `day ↑` neuester Tag oben. ++up++ und ++down++ zeigen immer die Zeile darüber bzw. darunter: mit dem neuesten Tag oben führt ++down++ also in die Vergangenheit und ++up++ Richtung heute. Beim Umschalten bleiben die sichtbaren Zeilen dieselben. Den Start setzt `activity_newest` in [`[tui]`](20-konfiguration.md#tui), Default `bottom`.
- **Zeilen:** je Tag Wochentag und Datum, erste und letzte Aktivität als Uhrzeit, die Spanne dazwischen, die Differenz zum Tagessoll und ein Balken auf einer Zeitachse. Tage ohne Aktivität stehen mit `-` und leerem Balken da, damit Lücken auffallen. Die Tage vor der Periode sind ganz gedämpft: Datum, Uhrzeiten, Spanne, Differenz und Balken grau, nur das Kernzeit-Band bleibt; ohne Farben (`NO_COLOR`) unterscheidet die Markierung `▎`.
- **Normalarbeitszeit:** Kernzeit und Tagessoll kommen aus `[work]` in der [Konfiguration](20-konfiguration.md#work), Standard 09:00–17:00 und 8 h. Die Kernzeit liegt als Band mit Linien an Anfang und Ende auf der Achse jedes Werktags (`│───│`, farbig hinterlegt). Der Balken ist innerhalb der Kernzeit blau (`█`), davor und danach orange (`▓`), nach Mitternacht rot (`▒`); am Wochenende violett ohne Band. Ohne Farben (`NO_COLOR`) unterscheiden die Zeichen.
- **Spanne und Differenz:** Die Spanne eines Arbeitstags wird gegen `daily_low`/`daily_high` bewertet und mit der Differenz zum Soll (`+1h15m`, `-2h35m`) gefärbt: türkis unter, grün im Rahmen, orange deutlich über Soll. Wochenende und Feiertage haben kein Soll, ihre ganze Spanne ist die Differenz; ein Tag ohne Aktivität hat keine (`-`), zählt bei Woche und Monat aber als Arbeitstag mit (siehe Kopfzeile).
- **Feiertage** kommen aus `bundesland` in [`[work]`](20-konfiguration.md#work) (Standard Baden-Württemberg, unbekannt oder leer: nur die bundesweiten). Ein Feiertag ist magenta: Datum, Spanne und Balken; die Zeitachse hat kein Band, und der Name steht auf ihr, links vorn oder hinter dem Balken, wo Platz ist. Ein Feiertag am Wochenende zählt als Feiertag. Die Statuszeile zählt die Feiertage des Fensters.
- **Tagesgrenze:** Ein Tag beginnt um `day_start` aus der [Konfiguration](20-konfiguration.md#day_start), Standard 04:00 Ortszeit. Aktivität davor zählt zum Vortag und wird als `01:30 (+1)` angezeigt; die Zeitachse läuft entsprechend von 04 bis 04 Uhr. Die Spanne ist die tatsächlich verstrichene Zeit, auch über eine Zeitumstellung hinweg.
- **Kennzahlen** unter der Linie bei Woche und Monat: Median, Mittelwert, Minimum und Maximum von erster Aktivität, letzter Aktivität (als Uhrzeit, nach Mitternacht mit `(+1)`) und Spanne über die Tage mit Aktivität; die Spannen sind nach der Tagesbewertung gefärbt. `s` blendet den Block aus und ein; er weicht von selbst, wenn sonst weniger als drei Tageszeilen blieben.
- **Projektfarben:** `p` färbt die Balken statt nach der Kernzeit nach **Projekt**: Die Zeitachse eines Tags ist in Zeichenzellen geteilt, und jede Zelle zeigt das Projekt mit den meisten gezählten Events in dieser Zeit (eigene Nachrichten bei `human`, eigene und Agent-Events bei `all`), in derselben Farbe wie das Projekt im Chart der [Statistik](#statistik) und mit derselben Zuordnung: zuerst die Definitionen [`[[project]]`](20-konfiguration.md#project) (Name und `color`; mehrere Repositories einer Definition sind ein Projekt), sonst Git-Root bzw. Arbeitsverzeichnis; Subagenten zählen zur Eltern-Session. Zellen der Spanne ohne Event bleiben als gedämpfte Lücke (`░`) stehen, damit sichtbar ist, wo nicht gearbeitet wurde; bei `human` sind die Lücken zahlreicher als bei `all`. Darunter steht eine **Legende** mit den Projekten der Periode nach Volumen: Zeichen in der Projektfarbe, Name wie in der Statistik und Zahl der gezählten Events. Die sechs größten Projekte bekommen Reihenfarben und je ein eigenes Zeichen (`█ ▓ ▒ ▞ ▚ ▌`), alle weiteren sind grau als `other` zusammengefasst (`▪`), wie in der Statistik. Die Tage vor der Periode sind ebenso gefärbt, nur zählt die Legende sie nicht; ein Projekt, das in der Periode nicht vorkommt, erscheint dort grau wie `other`. Ohne Farben (`NO_COLOR`) unterscheiden die Zeichen die Projekte, die Legende ordnet sie zu. Kernzeit-Band und Linien bleiben im Hintergrund, Datum, Spanne und Differenz behalten ihre Farben. Die Projektdaten holt dieselbe Abfrage wie die Tage, mit demselben Vorlauf, und sie werden wie die Tage je Tag und Zählweise gecacht; beim Blättern wechselt der Bildschirm erst, wenn Tage und Projekte des Fensters da sind, und flackert nicht. Start mit `activity_projects` in [`[tui]`](20-konfiguration.md#tui), Default aus.
- **Farben** kommen aus dem gemeinsamen [Theme](#farben) und folgen damit dem Terminalhintergrund; Magenta ist den Feiertagen vorbehalten, die Projektfarben sind die der Statistik.
- **Statuszeile:** Anzahl Tage der Periode und der Tage davor (`7 days + 11 before`), Dauer der Abfrage, Zählweise (`human only` oder `all events`) und Feiertage der Periode. Passt ein Monat nicht in die Höhe, zeigt sie die sichtbaren Zeilen (`rows 1–21 of 31`); ++up++/++down++ bzw. `k`/`j` und das Mausrad scrollen erst durch die Zeilen und blättern dann tageweise weiter. Die Tage werden je Zählweise einzeln gecacht; eine Abfrage holt die Zeilen samt einer Periode (mindestens sieben Tagen) Vorlauf und Nachlauf, sodass Tagesschritte und die Nachbarperioden ohne neue Abfrage erscheinen. Bis die Antwort da ist, bleibt der bisherige Inhalt stehen, auch nach einer Größenänderung.

- **Tag wählen und öffnen:** Eine Zeile ist gewählt, markiert mit `▸` vor dem Datum; am Anfang ist es der neueste Tag der Periode. `K`/`J` (++shift+up++/++shift+down++) bewegen die Wahl über die Zeilen und scrollen, wenn sie den Bildschirm verlässt; ++enter++ oder ein Klick auf eine Tageszeile öffnet die [Tagesansicht](#tagesansicht) für diesen Tag.

Der Balken ist immer Text (Blockzeichen), unabhängig vom [Grafikmodus](#grafikmodi); bei weniger als etwa 65 Spalten entfällt er (und mit ihm der Feiertagsname auf der Achse), die Uhrzeiten, Spanne und Differenz bleiben. Die Kopfzeile wird bei schmalen Fenstern rechts abgeschnitten (`…`); die Feiertage stehen dann noch in den Zeilen.

## Tagesansicht { #tagesansicht }

Ein Klick auf einen Tag der [Aktivität](#aktivitat) oder ++enter++ auf dem gewählten Tag öffnet die **Tagesansicht**: ein Tag in zeitlicher Reihenfolge, mit dem, was `stats` zu diesem Tag sagt. Im Tab steht sie als Ebene (`[3 activity] › day`), ++esc++ führt zurück zur Aktivität, die dann auf dem zuletzt gezeigten Tag steht. Dieselben Zahlen liefert [`stats --day`](10-befehle.md#stats-day) als Text und JSON.

![Tagesansicht: eine ruhige Kopfzeile, der Tag als Zeitstrahl, die Blöcke als Liste, darunter Projekte und Kategorien](../assets/screenshots/day.png)

*Tagesansicht: eine ruhige Kopfzeile, der Tag als Zeitstrahl (der gewählte Block in Projektfarben), die Blöcke als Liste mit Projekten, darunter Projekte und Kategorien mit Zeit*

![Tagesansicht mit aufgeklappten Sessions des gewählten Blocks](../assets/screenshots/day-sessions.png)

*Tagesansicht mit aufgeklappten Sessions des gewählten Blocks (Leertaste oder Enter)*

![Mit `h` über alle Events: die Agent-Events kommen zu den eigenen Nachrichten hinzu, Blöcke und Zeiten ändern sich](../assets/screenshots/day-all.png)

*Mit `h` über alle Events: die Agent-Events kommen zu den eigenen Nachrichten hinzu, Blöcke und Zeiten ändern sich*

![Tagesansicht bei 80×24: ohne Zeitstrahl, Zeilen werden gekürzt](../assets/screenshots/day-compact.png)

*Tagesansicht bei 80×24: ohne Zeitstrahl, Zeilen werden gekürzt*

- **Keine zweite Rechnung.** Die Ansicht rechnet nichts selbst: Kopf, Blöcke und Pausen sind die Zahlen von [`stats --workday --blocks`](10-befehle.md#stats-workday), die Zeit je Projekt die von [`stats --worktime`](10-befehle.md#stats-worktime), die Events die der [Zeitleiste](10-befehle.md#timeline), alles für denselben Tag und unter denselben Regeln (`day_start`, `count` bzw. `h`, `block_gap`, `[worktime]`, `[[project]]`). Zusammengeführt werden sie in `internal/dayreport`, das auch `stats --day` benutzt. Ein Test prüft auf dem Demo-Archiv, dass die gezeigten Zahlen denen von `stats` entsprechen und aufgehen.
- **Kopf:** Datum und Wochentag mit Pfeilen zum vorigen und nächsten Tag (anklickbar), bei einem Feiertag sein Name, am Wochenende `weekend`; die Zählweise (`human events only` oder `all events`, `h` schaltet um und übernimmt am Anfang die der Aktivität). Darunter eine gedämpfte Zeile: erste und letzte Aktivität (nach Mitternacht mit `(+1)`), Spanne, `work` (Summe der Blöcke) und `breaks` (Summe der Pausen, zusammen die Spanne), die Differenz zum Soll, die geschätzte Arbeitszeit (`booked`, roh und gerundet) und die Zahl der Events. Die Aufteilung der Events nach Mensch und Agent steht in der Summenzeile der Projekte.
- **Zeitstrahl:** der Tag von der ersten bis zur letzten Aktivität als zwei Zeilen voller Blöcke, die Uhrzeiten an den Enden darunter. Jeder Block ist grau, der gewählte in den Zeichen und Farben seiner Projekte (Anteile nach Sekunden); die Pausen sind blasse Punkte. Unter etwa 24 Spalten entfällt er.
- **Blöcke:** je Block eine Zeile mit der Nummer, Start und Ende, der Dauer, der Zahl der Events und der Zahl der Sessions; rechts die Projekte mit ihrer Zeit im Block. Die Sekunden eines Blocks verteilen sich auf die Projekte seiner Events: das Intervall vor einem Event zählt für dessen Projekt, so wie `--worktime` die Lücke der späteren Nachricht gibt. Ein einzelnes Event ist ein Block von 0 s und trägt `*`. Eine Lücke über `block_gap` beendet einen Block; zwischen den Blöcken steht die Pause als blasse Zeile. Die Sessions eines Blocks sind zugeklappt; aufgeklappt stehen sie in der Reihenfolge ihres ersten Events darunter, mit Zeitspanne, Titel, Projekt und Events (`h` eigene, `a` Agent).
- **Projekte:** unter den Blöcken je Projekt des Tages die Zeit roh und gerundet (wie `--worktime`), die eigenen Nachrichten und die Agent-Events, absteigend nach Zeit, und eine Summenzeile. Darunter stehen die **Kategorien** des Tages (die Regeln `[[worktime.category]]`, ohne Regel heißt die Kategorie wie das Projekt) mit Zeit roh und gerundet wie in `--worktime`: **sie ergeben die gerundete Tageszeit.** Bei `rounding_scope = "category"` (Standard) wird eine Kategorie einmal gerundet, die gerundeten Zeiten ihrer Projekte ergeben deshalb mehr und sind nicht summierbar; die Summenzeile der Projekte lässt sie aus (`-`). Die Titel `projects` und `categories` stehen in der Akzentfarbe des Themes. Projekte haben dieselbe Farbe und Zuordnung wie in Statistik und Aktivität; ohne Farben (`NO_COLOR`) unterscheiden sie sich durch ihr Zeichen (`█ ▓ ▒ ▞ ▚ ▌`, danach `▪`).
- **Navigation:** ++up++/`k` und ++down++/`j` (und das Mausrad) wählen Blöcke (und die Sessions aufgeklappter Blöcke); am Ende scrollen sie weiter zu den Projekten. ++space++ klappt die Sessions des gewählten Blocks auf oder zu. ++enter++ (oder ein Klick) klappt einen zugeklappten Block mit mehreren Sessions auf, sonst öffnet es die **Session**, bei einem Block die erste, jeweils am ersten Event des Blocks bzw. Abschnitts; ++esc++ in der Session führt zurück in den Tag. ++left++/`[` und ++right++/`]` wechseln zum vorigen und nächsten Tag, nicht über heute hinaus. Ein Tag ohne Aktivität zeigt nur den Kopf und `no activity on this day`.
- **Ohne gültige Einstellungen:** Fehlt der Ansicht ein gültiges `block_gap` oder `[worktime]`, zeigt sie einen Hinweis statt der Zahlen; `config show` und `doctor` nennen den Fehler.

## Mehrere Hosts { #hosts }

Hält das Archiv Sessions mehrerer Hosts, etwa das zentrale Archiv eines [live abgeglichenen Pools](../how-to/71-pool-live.md) (experimentell), zeigen die Ansichten den Host. Auf dem Archiv eines einzelnen Hosts erscheint nichts davon.

- **Suche:** Das Filterlabel hat das Segment `host:`; `H` oder ein Klick darauf schaltet weiter (alle → jeder Host). Es gilt für Events, Dateien und Sessions, nicht für das Gedächtnis.

    ![Suche mit Host-Filter](../assets/screenshots/pool-search.png)

- **Session:** Die zweite Kopfzeile nennt `host …`.

    ![Session mit Host](../assets/screenshots/pool-session.png)

- **Statistik:** Die Umschaltzeile hat die Dimension `host` (`o` oder Klick); Diagramm und Tabelle teilen nach Host, die Hosts ergeben zusammen die Summe.

    ![Statistik nach Host](../assets/screenshots/pool-stats.png)

- **Aktivität:** Die Umschaltzeile hat `host:` (`H` oder Klick); die Tage zeigen dann nur die Sessions dieses Hosts.

    ![Aktivität eines Hosts](../assets/screenshots/pool-activity.png)

## Mandanten { #mandanten }

Sind Sessions des Archivs einem [Mandanten](20-konfiguration.md#tenant) zugeordnet (seit v1.17.0, Schema v16), werten die Ansichten nach Mandanten aus und filtern nach ihnen. Angeboten werden die Mandanten, denen Sessions zugeordnet sind; ohne solche erscheint nichts davon. Ordnet man die ersten Sessions zu (Seite [Tenants](#tenants) der Config-Ansicht, [`tenant recompute`](10-befehle.md#tenant-recompute)), erscheinen Dimension und Filter mit dem nächsten [Neuladen](#neuladen), ohne Neustart. Der Filter steht in der Umschaltzeile bzw. Eingabezeile als `tenant: *` (alle) oder mit dem Namen. Ist die Zeile zu schmal, weicht `tenant: *` dem Zeitraum; ein gewählter Mandant steht immer da und zusätzlich in der Statuszeile (`· tenant acme`).

**Statistik.** `t` oder ein Klick auf `tenant` wählt die Dimension Mandant: je Mandant eine Reihe, dazu `(review)` für die Sessions der Prüfliste und `(none)` für die ohne Mandanten; zusammen ergeben sie die Kacheln.

![Statistik nach Mandant](../assets/screenshots/stats-tenant.png)

*Statistik nach Mandant (`t` oder Klick auf `tenant`): je Mandant, dazu `(review)` und `(none)`; zusammen die Summe wie `stats --by tenant`*

Dieselben Zahlen auf der Kommandozeile mit [`stats --by tenant`](10-befehle.md#stats-period) (Demo-Archiv, Fenster des Screenshots); `total *` ist die Kachel `human+agent` (537 + 1 881 = 2 418) mit 170 Sessions:

```sh
total-recall stats --period month --by tenant --since 2026-10-05 --until 2026-11-01
```

```text
PERIOD   KEY       SESSIONS  HUMAN  AGENT
2026-10  acme      93        301    1026
2026-10  globex    52        156    588
2026-10  privat    24        79     265
2026-10  (review)  1         1      2
total    acme      93        301    1026
total    globex    52        156    588
total    privat    24        79     265
total    (review)  1         1      2
total    *         170       537    1881
```

`T` oder ein Klick auf den Wert von `tenant:` schaltet den Filter weiter (alle → jeder Mandant). Chart, Tabelle, Kacheln und Heatmap zählen dann nur die Sessions dieses Mandanten, in jeder Dimension.

![Statistik gefiltert auf einen Mandanten, mit Heatmap](../assets/screenshots/stats-tenant-filter.png)

*Statistik gefiltert auf `acme` (`T`), mit Heatmap (`h`): nur die Sessions des Mandanten*

Auf der Kommandozeile ist das [`stats --tenant`](10-befehle.md#stats-period); die Summe ist wieder die Kachel (301 + 1 026 = 1 327, 93 Sessions):

```sh
total-recall stats --period month --by project --tenant acme --since 2026-10-05 --until 2026-11-01
```

```text
PERIOD   KEY      SESSIONS  HUMAN  AGENT
2026-10  kompass  93        301    1026
total    kompass  93        301    1026
total    *        93        301    1026
```

**Suche.** Das Filterlabel hat das Segment `tenant:`; `T` in der Liste oder ein Klick darauf schaltet weiter (alle → jeder Mandant). Es gilt für Events, Dateien und Sessions, seit v1.20.0 auch für das Gedächtnis. Die Treffer vom Typ `session` nennen ihren Mandanten (`tenant acme`, auf der Prüfliste `tenant (review)`), ebenso die zweite Kopfzeile der [Session](#session).

![Suche mit Mandanten-Filter](../assets/screenshots/search-tenant.png)

*Suche nach Sessions (`s`, `e` aus) mit Mandanten-Filter (`T`): nur Sessions von `acme`, jede nennt ihren Mandanten*

Auf der Kommandozeile [`search --tenant`](10-befehle.md#search):

```sh
total-recall search Streaming --type session --tenant acme --limit 3
```

```text
session  2026-10-31 11:58  Streaming-Parser  kompass  claude:7d1e02d7-02d7-4000-8000-0000000002d7
    [Streaming]-Parser
session  2026-10-28 09:02  Streaming-Parser  kompass  claude:7d1e02c7-02c7-4000-8000-0000000002c7
    [Streaming]-Parser
session  2026-10-23 10:26  Streaming-Parser  kompass  claude:7d1e02b6-02b6-4000-8000-0000000002b6
    [Streaming]-Parser
session: 3 of 30 hits, --limit 0 for all
```

**Memory.** Im Reiter `5 memory` steht der Mandant jedes Projekts in einer Spalte vor der Zahl der Dateien, `(review)` für ein Gedächtnis, dem die Regeln keinen eindeutigen Mandanten geben (seit v1.20.0, Schema v18). Die Kopfzeile hat `tenant:`; `T` oder ein Klick auf den Wert schaltet weiter (alle → jeder Mandant). Angeboten werden die Mandanten, denen ein Gedächtnis zugeordnet ist; ohne solche fehlt der Filter. Er bleibt beim Neuladen, die Markierung bleibt auf ihrem Projekt, solange es gezeigt wird.

![Reiter memory, gefiltert auf den Mandanten globex: nur dessen Projekte, die Spalte vor der Zahl der Dateien nennt den Mandanten](../assets/screenshots/memory-tab-tenant.png)

*Reiter memory gefiltert auf `globex` (`T` oder Klick auf `tenant:`): nur die Projekte des Mandanten, die Statuszeile nennt ihn*

Auf der Kommandozeile [`memory --tenant`](10-befehle.md#memory), je Datei eine Zeile:

```sh
total-recall memory --tenant globex
```

```text
PROJECT      PATH                        FILE        CHANGED           SIZE   VERSIONS  TENANT
wetterwarte  /home/mara/src/wetterwarte  MEMORY.md   2026-10-14 18:05  155 B  1         globex
wetterwarte  /home/mara/src/wetterwarte  about-mara.md2026-10-10 19:30  224 B  1         globex
wetterwarte  /home/mara/src/wetterwarte  sensors.md  2026-10-14 18:00  323 B  1         globex
```

**Aktivität und Tagesansicht.** Die Umschaltzeile der Aktivität hat `tenant:`; `T` oder ein Klick darauf schaltet weiter. Die Tage zeigen dann nur die Events der Sessions dieses Mandanten: erste und letzte Aktivität, Spanne, Woche und Kennzahlen.

![Aktivität eines Mandanten](../assets/screenshots/activity-tenant.png)

*Aktivität gefiltert auf `acme` (`T` oder Klick auf `tenant:`)*

++enter++ auf einem Tag öffnet die [Tagesansicht](#tagesansicht) mit diesem Filter; die Titelzeile nennt ihn (`· tenant acme`). Blöcke, Projekte, Kategorien und die gebuchte Zeit zählen nur die Sessions des Mandanten. Die gebuchte Zeit wird wie bei `stats --worktime --tenant` und der Web-API [`/v1/worktime`](17-web-api.md#worktime) erst gefiltert und dann gerechnet: aus den eigenen Nachrichten in Sessions des Mandanten, Lücken zu Nachrichten anderer Mandanten zählen nicht. Sie ist darum kein Anteil der ungefilterten Zeit des Tages.

![Tagesansicht eines Mandanten](../assets/screenshots/day-tenant.png)

*Tagesansicht von `acme` am 2026-06-02: gebucht 34m, gerundet 45m*

Dieselbe Zeit auf der Kommandozeile mit [`stats --worktime --tenant`](10-befehle.md#stats-worktime):

```sh
total-recall stats --worktime --tenant acme --since 2026-06-02 --until 2026-06-02
```

```text
2026-06-02 04:00 – 2026-06-03 03:59 (Europe/Berlin, day starts 04:00, human events of tenant acme only)
gaps up to 20m count in full, longer ones 3m · rounded up to 15m per category and day · holidays Baden-Württemberg
a lower bound: meetings and work without an agent leave no messages

DATE        DAY  CATEGORY  RAW  ROUNDED  HOLIDAY
2026-06-02  Tue  kompass   34m  45m      -

CATEGORY  RAW  ROUNDED  DAYS
kompass   34m  45m      1
total     34m  45m      1
```

Die Tage der Aktivität mit Mandanten-Filter liefert [`stats --workday --tenant`](10-befehle.md#stats-workday); es ist die Woche des Screenshots oben, Tag für Tag dieselben Zeiten und dieselbe Summe (4h44m an 4 Tagen):

```sh
total-recall stats --workday --tenant acme --since 2026-06-01 --until 2026-06-07
```

```text
2026-06-01 04:00 – 2026-06-08 03:59 (Europe/Berlin, day starts 04:00, human events of tenant acme only)
core hours 09:00-17:00, target 8h00m per workday, holidays Baden-Württemberg

DATE        DAY  FIRST  LAST   SPAN   DIFF    HOLIDAY
2026-06-01  Mon  14:21  15:51  1h30m  -6h30m  -
2026-06-02  Tue  16:17  18:20  2h03m  -5h57m  -
2026-06-03  Wed  13:21  14:02  41m    -7h19m  -
2026-06-04  Thu  -      -      -      -       Fronleichnam
2026-06-05  Fri  12:45  13:15  30m    -7h30m  -
2026-06-06  Sat  -      -      -      -       -
2026-06-07  Sun  -      -      -      -       -

total: 4 days with activity, 4h44m · target 32h00m (4 workdays × 8h00m) · balance -27h16m · 1 holiday
```

## Harness-Filter { #harness-filter }

Stehen im Archiv Sessions mehrerer Harnesses (Claude Code, [Crush](../how-to/25-crush-anbinden.md), [OpenCode](../how-to/26-opencode-anbinden.md), [Cowork](../how-to/27-cowork-einlesen.md), [Vibe](../how-to/29-vibe-anbinden.md), [claude.ai](../how-to/28-claude-ai-export.md)), filtern Suche, Statistik und Aktivität nach einer davon (seit v1.20.0). Mit nur einer Harness erscheint der Filter nicht; kommt die zweite dazu, erscheint er mit dem nächsten [Neuladen](#neuladen).

**Bedienung.** `C` oder ein Klick auf den Filter `harness:` schaltet weiter: `*` (alle) → jede Harness des Archivs, alphabetisch (`claude`, `claude-ai`, `cowork`, `crush`, `opencode`, `vibe`) → `*`. In der Suche gilt die Taste in der Trefferliste (in der Eingabe wäre `C` Suchtext), ein Klick geht auch aus der Eingabe. Jede Ansicht hat ihren eigenen Filter; er wirkt zusammen mit den Filtern [Mandant](#mandanten) und [Host](#hosts). Ist die Zeile von Statistik oder Aktivität zu schmal, erscheint `harness: *` nicht (die Taste wirkt trotzdem); eine gewählte Harness steht immer da und zusätzlich in der Statuszeile (`· harness crush`). Die Taste ist über [`[keys]`](#tastenbelegung-anpassen) änderbar (`search_harness`, `stats_harness`, `activity_harness`).

**Suche.** Der Filter gilt für alle Typen, auch für `memory`.

![Suche mit Harness-Filter auf crush](../assets/screenshots/search-harness.png)

*Suche mit Harness-Filter (`C` oder Klick auf `harness`): nur Treffer in Sessions von Crush*

Auf der Kommandozeile [`search --harness`](10-befehle.md#search) (ebenso [`sessions --harness`](10-befehle.md#sessions)), Demo-Archiv:

```sh
total-recall search Regensensor --harness crush --limit 2
```

```text
2026-10-27 20:10  Regensensor kalibrieren  mara/wetterwarte  crush:c4a1a001-0001-4000-8000-000000000001  [human]
    Der [Regensensor] auf dem Dach meldet bei Sonne 0,2 mm. Kalibriere den Nullpunkt.
2026-10-30 21:02  Grafana-Panel für Niederschlag  mara/wetterwarte  crush:c4a1c003-0003-4000-8000-000000000003  [agent]
    Das Panel ist drin; der [Regensensor] vom Dach steht jetzt bei 0,0 mm, wenn es…
```

**Statistik.** Chart, Tabelle, Kacheln und Heatmap zählen nur die Sessions der Harness, in jeder Dimension. Die Harnesses zusammen ergeben die Zahlen ohne Filter.

![Statistik gefiltert auf crush](../assets/screenshots/stats-harness.png)

*Statistik gefiltert auf Crush (`C` oder Klick auf den Wert von `harness:`)*

Auf der Kommandozeile [`stats --harness`](10-befehle.md#stats-period), dieselben Zahlen wie die Kacheln:

```sh
total-recall stats --period month --by project --harness crush --since 2026-10-05 --until 2026-11-01
```

```text
PERIOD   KEY          SESSIONS  HUMAN  AGENT
2026-10  wetterwarte  4         6      15
total    wetterwarte  4         6      15
total    *            4         6      15
```

**Aktivität und Tagesansicht.** Die Tage zeigen nur die Events der Sessions dieser Harness: erste und letzte Aktivität, Spanne, Woche und Kennzahlen.

![Aktivität gefiltert auf crush](../assets/screenshots/activity-harness.png)

*Aktivität gefiltert auf Crush (`C` oder Klick auf `harness:`)*

++enter++ auf einem Tag öffnet die [Tagesansicht](#tagesansicht) mit diesem Filter; die Titelzeile nennt ihn. Blöcke, Projekte, Kategorien und die gebuchte Zeit zählen nur die Sessions der Harness. Die Zeit wird erst gefiltert und dann gerechnet (wie beim Mandanten), Lücken zu Nachrichten in anderen Harnesses zählen nicht; die Zeiten je Harness ergeben darum nicht die Zeit ohne Filter.

![Tagesansicht mit Harness-Filter](../assets/screenshots/day-harness.png)

*Tagesansicht mit dem Filter der Aktivität: nur die Sessions von Crush*

Auf der Kommandozeile liefern [`stats --workday --harness`](10-befehle.md#stats-workday) und [`stats --worktime --harness`](10-befehle.md#stats-worktime) dieselben Zahlen:

```sh
total-recall stats --workday --harness crush --since 2026-10-26 --until 2026-11-01
```

```text
2026-10-26 04:00 – 2026-11-02 03:59 (Europe/Berlin, day starts 04:00, human events of harness crush only)
core hours 09:00-17:00, target 8h00m per workday, holidays Baden-Württemberg

DATE        DAY  FIRST  LAST   SPAN  DIFF    HOLIDAY
2026-10-26  Mon  -      -      -     -       -
2026-10-27  Tue  20:10  20:15  5m    -7h54m  -
2026-10-28  Wed  -      -      -     -       -
2026-10-29  Thu  21:20  21:30  10m   -7h50m  -
2026-10-30  Fri  21:00  21:00  0s    -8h00m  -
2026-10-31  Sat  -      -      -     -       -
2026-11-01  Sun  -      -      -     -       Allerheiligen

total: 3 days with activity, 15m · target 40h00m (5 workdays × 8h00m) · balance -39h44m · 1 holiday
```

```sh
total-recall stats --worktime --harness crush --since 2026-10-27 --until 2026-10-27
```

```text
2026-10-27 04:00 – 2026-10-28 03:59 (Europe/Berlin, day starts 04:00, human events of harness crush only)
gaps up to 20m count in full, longer ones 3m · rounded up to 15m per category and day · holidays Baden-Württemberg
a lower bound: meetings and work without an agent leave no messages

DATE        DAY  CATEGORY     RAW  ROUNDED  HOLIDAY
2026-10-27  Tue  wetterwarte  8m   15m      -

CATEGORY     RAW  ROUNDED  DAYS
wetterwarte  8m   15m      1
total        8m   15m      1
```

## Config { #config }

Die vierte Ansicht (`4`, `total-recall tui config`) bündelt, was sonst `status`, `doctor`, `config show`, `backup`, `maintenance`, `reindex` und `hooks print` erledigen, auf sechs Seiten: **status**, **settings**, **projects**, **tenants**, **actions** und **setup**; ist der Live-Abgleich eines Pools in Gebrauch, kommt als siebte **pool** dazu ([Pool](#pool)). Die Seiten wechseln mit ++tab++ / ++shift+tab++ (ebenso ++right++ / ++left++) oder einem Klick auf den Namen in der Umschaltzeile; rechts in dieser Zeile steht die Config-Datei. Auf jeder Seite bewegen ++up++/++down++ (`k`/`j`) und das Mausrad die Markierung, ein Klick auf eine Zeile markiert sie. Die Fußzeile zeigt die Tasten der aktiven Seite.

Es ist die einzige Ansicht, die schreibt: in die Config-Datei (Settings, Projects, Setup) und über die Aktionen und die Seite Tenants in das Archiv. Jede schreibende Aktion fragt vorher nach (`y` bestätigt, ++esc++ bricht ab) und nimmt dieselben Sperren wie der gleichnamige Befehl; außer der eigenen Config-Datei und dem Backup-Verzeichnis schreibt die Ansicht in keine Datei, insbesondere nie in `~/.claude/settings.json`.

### Status

![Config, Seite Status: Archiv, Host, Schema, Zähler, letztes Backup, Fehler des Logs](../assets/screenshots/config-status.png)

*Seite Status: Archiv, Schema, Zähler, letztes Backup, Fehler des Logs*

Was [`status`](10-befehle.md#status) ausgibt, als Tabelle: Pfad des Archivs, der Host mit der ID des Archivs (`host-a  archive de00000000000000000000000000a001`; rot mit dem Grund, solange das Archiv einen anderen oder noch keinen Host gespeichert hat, siehe [`host`](20-konfiguration.md#host)), Größe mit Seitenzahl, Seitengröße (mit Hinweis, solange sie unter 16384 liegt), Schema der Datenbank und der Binary (`v4, binary v5` mit `migration pending: back up, then run migrate (actions)`, wenn die Datenbank hinter der Binary liegt), `raw` (die komprimierte Größe aller Rohzeilen und die Zahl der Events mit und ohne `raw`, siehe [Schema](40-schema.md#raw); bis zur Migration `unknown until the migration ran`; das Kompressionsverhältnis, das `status` aus einer Stichprobe schätzt, fehlt hier), Sessions, Events, Quellen, letztes Einlesen je Harness, letztes Backup, mit [`[backup] pool_dir`](20-konfiguration.md#pool_dir) die Kopie dieses Hosts im Pool-Verzeichnis (`pool`, rot, solange keine da ist), Log- und Config-Datei. Darunter die Probleme der Konfiguration, die nur die TUI und `stats` betreffen (siehe [Prüfung](20-konfiguration.md#pruefung)), und die `ERROR`-Zeilen des Logs der letzten 24 Stunden, neueste zuerst; ältere nur als Zahl (`status --all-errors` zeigt sie). Die Seite lädt mit dem [Neuladen](#neuladen) der TUI nach, nach jeder Aktion sofort.

### Settings

![Config, Seite Settings: das Backup-Verzeichnis wird in der Eingabezeile bearbeitet](../assets/screenshots/config-settings.png)

*Seite Settings: das Backup-Verzeichnis wird in der Eingabezeile bearbeitet*

![Seite Settings: alle Schlüssel mit Wert und Herkunft, unter der Linie Hilfetext, Default und der Hinweis zur Wirkung des markierten Schlüssels](../assets/screenshots/config-settings-list.png)

*Seite Settings: alle Schlüssel mit Wert und Herkunft, unter der Linie Hilfetext, Default und der Hinweis zur Wirkung des markierten Schlüssels*

Jeder Schlüssel der Konfiguration mit Wert und Herkunft (`default`, `file`, `env`, `flag`), nach Tabellen gruppiert wie [`config show`](10-befehle.md#config). Unter der Linie stehen zum markierten Schlüssel der Hilfetext, bei Aufzählungen die erlaubten Werte, und der Default. ++up++/++down++ (`k`/`j`), das Mausrad und ein Klick bewegen die Markierung.

++enter++ (`config_select`) ändert den markierten Wert: Ein Wahrheitswert kippt, eine Aufzählung (`view`, `rounding`, `count`, …) nimmt den nächsten Wert, alles andere öffnet eine Eingabezeile mit dem aktuellen Wert; ++enter++ übernimmt, ++esc++ verwirft. Der Text wird wie in der Datei gelesen: Zahlen (auch Dezimalzahlen wie `chart.scale`), Dauern (`20m`, `1h30m`, `0`), Uhrzeiten (`04:00`), Pfade, Listen als TOML-Array (`["a", "b"]`) oder durch Kommas getrennte Wörter (die Farbskala `chart.heatmap`). `d` (`config_default`) setzt den Schlüssel auf den Default zurück: die Zeile wird in der Datei auskommentiert.

![Ein abgelehnter Wert: Die Meldung steht in der Eingabezeile, die Datei bleibt unverändert](../assets/screenshots/config-settings-invalid.png)

*Ein abgelehnter Wert: Die Meldung steht in der Eingabezeile, die Datei bleibt unverändert*

Geschrieben wird nur, was die Prüfung besteht: Der neue Wert muss zum Typ passen und darf keinen neuen Fehler erzeugen, den `config show` melden würde; die Datei wird dazu so geladen wie beim Start. Ein abgelehnter Wert lässt die Datei unverändert, die Meldung steht in der Eingabezeile. Beim Schreiben bleiben alle Kommentare und die übrigen Zeilen erhalten, nur die eine Zeile ändert sich; ein in der Vorlage auskommentierter Schlüssel (`# reload = "5s"`) wird an seiner Stelle aktiviert, ein fehlender Schlüssel ans Ende seiner Tabelle gesetzt, eine fehlende Tabelle angelegt, eine fehlende Datei aus der Vorlage geschrieben. Vor jedem Schreiben entsteht `config.toml.bak`, geschrieben wird atomar (temporäre Datei, dann umbenannt). Hat die Datei mehrere harte Links, etwa in einem Dotfiles-Verzeichnis, wird sie stattdessen an Ort und Stelle überschrieben, damit alle Namen denselben Stand sehen; Näheres steht bei [`config set`](10-befehle.md#config). Wirkung: Die Zeile `default` unter der Linie sagt zu jedem Schlüssel, was eine Änderung tut, und die Meldung nach dem Schreiben wiederholt es.

- `applied at once`: Die laufende TUI übernimmt den Wert sofort, ohne Neustart und ohne Verlust von Markierung, Scrollposition und Eingabe. Das gilt für `reload` und `mouse`, die Tastenbelegung `[keys]` (Tasten, Fußzeile und Hilfe wechseln in allen Ansichten), `day_start` und die ganze Tabelle `[work]` (die Aktivität zeichnet ihre Zeilen mit den neuen Kernzeiten, dem neuen Ziel und den neuen Grenzen neu; eine neue Tagesgrenze oder ein anderes Bundesland lädt das Fenster neu, und die Statistik markiert die Feiertage neu; `count` schaltet die Zählweise um wie `h`), `tui.activity_projects` (schaltet die Projektfarben um wie `p`), `tui.activity_newest` (stellt den neuesten Tag nach oben oder unten wie `o`) und die Liste `[[project]]` (siehe [Projects](#projects)).
- `takes effect at the next start`: `db`, `timezone`, `view`, `graphics`, `stats_period`, `stats_dimension` und `activity_window` liest die TUI nur beim Start; sie bestimmen das Archiv und die Fenster der Ansichten, die bei einem Wechsel verloren gingen.
- `used by the next command or action`: alles andere nutzt die TUI nicht selbst. Hooks und Befehle lesen die Datei bei jedem Lauf, die [Aktionen](#actions) dieser Ansicht arbeiten mit dem Stand nach dem Schreiben.

Hat eine Tabelle nach einer Änderung im Editor (`E`) einen Fehler, den erst die Prüfung meldet (etwa ein Tastenkonflikt oder Kernzeiten vor `day_start`), behält die TUI die bisherigen Werte; der Status nennt das Problem.

Nicht auf dieser Seite änderbar: Werte, die eine Umgebungsvariable oder ein Flag setzt (die Datei wäre wirkungslos; die Meldung nennt die Quelle) und die Tabellen `[accounts]`, `[[account]]` und `[[worktime.category]]` (die Zeile zeigt je Kategorie Name, Muster und Farbe); dafür öffnet `E` (`config_editor`) die Datei in `$EDITOR`, nach dem Schließen liest die TUI die Konfiguration neu. Die Liste `[[project]]` steht hier ebenfalls als eine Zeile und wird auf der Seite [Projects](#projects) gepflegt.

### Projects

![Config, Seite Projects: die Projektdefinitionen der Datei mit Farbe, Beschreibung, Sessions und Mustern, darunter die Pfade des Archivs ohne Definition](../assets/screenshots/config-projects.png)

*Seite Projects: die Definitionen aus `[[project]]` mit Farbe, Beschreibung, Sessions und Mustern, darunter die Pfade des Archivs ohne Definition*

Die Projektdefinitionen der Konfiguration ([`[[project]]`](20-konfiguration.md#project)) in Dateireihenfolge, je Zeile ein Farbfeld in der konfigurierten Farbe (`·` ohne Farbe: das Projekt nimmt die nächste freie der Palette), Name, Beschreibung, die Zahl der Sessions des Archivs, die die Definition trifft, und die Muster. Darunter `UNMATCHED`: die Git-Roots und Verzeichnisse des Archivs, die keine Definition trifft, so wie die Statistik sie ohne Definition nennt, mit Sessionzahl, letzter Aktivität, Pfad und Remote-URL. Die Namen stehen in der Projektfarbe, der Definitionen wie der Pfade, genau wie in Statistik und Aktivität: die konfigurierte Farbe, sonst die automatische; in der markierten Zeile wird eine Farbe, die auf dem Hintergrund der Markierung schlecht lesbar wäre, heller oder dunkler, und im Formular folgt der Name der gewählten Farbe, ein neues Projekt bekommt seine automatische Farbe erst beim Speichern. Ohne Farben (`NO_COLOR`) bleibt der Name normal. Unter der Linie steht zur markierten Definition der Farbwert (`#4e79a7`), was sie trifft (`matches 2 paths · 57 sessions: kompass, kompass-api`) und was eine frühere Definition ihr wegnimmt (`kompass-api goes to kompass (earlier)`); zu einem Pfad seine Sessions und die Tasten, die etwas aus ihm machen. Hat die Liste einen Fehler (doppelter Name, unbekannte Farbe, Muster fehlt), steht er rot in der untersten Zeile, die Einträge bleiben bearbeitbar; `stats` und die Statistik der TUI arbeiten dann mit den abgeleiteten Namen. Ohne Definitionen erklärt die Kopfzeile, wie Sessions sonst heißen.

Verzeichnisse unter [`temp_dirs`](20-konfiguration.md#temp-dirs) sind kein Projekt und stehen nicht unter `UNMATCHED`; gibt es welche, zählt die Zeile `TEMPORARY` darunter ihre Sessions und Pfade. Sie ist nur eine Anzeige, weder Tasten noch Klicks wählen sie an. Die Liste der Präfixe ändert man auf der Seite [Settings](#settings).

![Config, Seite Projects mit `temp_dirs`: unten die Zeile TEMPORARY](../assets/screenshots/config-projects-temp.png)

*Config, Seite Projects mit `temp_dirs`: unten die Zeile `TEMPORARY`*

Tasten der Liste: ++enter++ (`config_select`) öffnet die markierte Definition im Formular, auf einem Pfad unter `UNMATCHED` ein neues Projekt aus ihm (Name wie abgeleitet, Muster die Remote-URL, ohne Repository der Pfad mit `~`); `a` (`config_add`) ebenso, auf einer Definition ein leeres Projekt; `x` (`config_remove`) entfernt die markierte Definition nach Rückfrage (`y` bestätigt, ++esc++ bricht ab); `K` / `J` (`config_move_up`, `config_move_down`) verschieben sie um eine Stelle, denn die erste passende Definition gewinnt; `m` (`config_pattern`) nimmt den markierten Pfad als Muster und fragt mit ++up++/++down++ und ++enter++, welche Definition es bekommt; `E` (`config_editor`) öffnet die Datei in `$EDITOR`.

![Config, Seite Projects: das Formular von kompass mit offener Farbwahl und der Vorschau, was die Definition im Archiv trifft](../assets/screenshots/config-projects-edit.png)

*Das Formular einer Definition mit offener Farbwahl; die Zeile `preview` sagt, was die Definition im Archiv trifft*

**Formular.** Eine Definition wird als Ganzes bearbeitet und mit `y` (`config_confirm`) geschrieben. Die Zeilen: `name`, `description`, `color`, je Muster `match`, zuletzt `+ pattern`. ++up++/++down++ bewegen die Markierung, ++enter++ öffnet beim Namen, der Beschreibung und einem Muster die Eingabezeile unten (++enter++ übernimmt den Text, ++esc++ verwirft ihn; ein leer gelassenes neues Muster verschwindet), bei `+ pattern` ein neues Muster, bei `color` die Farbwahl: eine Zeile mit `automatic`, den sechs Palettenfarben mit Farbfeld und `custom #rrggbb`; ++left++/++right++ (auch ++tab++, ++up++/++down++) wählen, ++enter++ nimmt die Wahl, `custom` öffnet die Eingabe für einen Wert `#rrggbb` (ein Palettenname geht dort auch), ++esc++ schließt die Farbwahl. `a` fügt ein Muster an, `x` entfernt das markierte, `d` (`config_default`) leert die Beschreibung bzw. setzt die Farbe auf automatisch. ++esc++ verlässt das Formular; bei ungesicherten Änderungen erst beim zweiten Mal, die Meldung sagt es. Im Formular nimmt die Seite jede Taste, auch ++tab++; die Fußzeile zeigt nur ihre Tasten.

![Config, Seite Projects: ein neues Projekt aus dem Repository dotfiles der Liste; das Muster (die Remote-URL) wird bearbeitet, die Vorschau zeigt, was es trifft](../assets/screenshots/config-projects-pattern.png)

*Ein Muster in der Eingabezeile: die Zeile `pattern` zeigt beim Tippen, was es trifft*

![`m` auf einem Pfad ohne Definition: Die Rückfrage nennt das Muster und das Projekt, das es bekommt](../assets/screenshots/config-projects-assign.png)

*`m` auf einem Pfad ohne Definition: Die Rückfrage nennt das Muster und das Projekt, das es bekommt*

![`x` auf einer Definition: Die Rückfrage nennt die Datei, `y` löscht, ++esc++ bricht ab](../assets/screenshots/config-projects-delete.png)

*`x` auf einer Definition: Die Rückfrage nennt die Datei, `y` löscht, ++esc++ bricht ab*

**Vorschau.** Die Zeile unter der Linie rechnet den Entwurf gegen das Archiv: Ist ein Muster markiert oder in der Eingabezeile, zeigt `pattern <muster>` die Pfade, die genau dieses Muster trifft, mit ihrer Sessionzahl und den Namen, die sie ohne Definition hätten; sonst zeigt `preview` dasselbe für alle Muster der Definition. Ein Pfad, den eine frühere Definition bekommt, steht als `… goes to <name> (earlier)` dabei. Fehlt noch der Name oder ein Muster, sagt die Zeile das; ein doppelter Name erscheint hier, bevor er geschrieben wird. Die Vorschau zählt wie `UNMATCHED` Sessions der obersten Ebene, Subagenten zählen zur Eltern-Session.

**Schreiben.** Jede Änderung geht wie auf der Seite Settings in die Config-Datei: Anlegen hängt eine Tabelle `[[project]]` ans Ende der Liste (ein Muster als Text, mehrere als Liste), Bearbeiten ändert die Schlüssel der Tabelle und kommentiert eine geleerte Beschreibung oder Farbe aus, Löschen entfernt die Tabelle, Verschieben setzt sie an die andere Stelle; Kommentare und alle übrigen Zeilen bleiben, vorher entsteht `config.toml.bak`, geschrieben wird atomar (bei einer hart verlinkten Datei an Ort und Stelle, siehe [Settings](#settings)) und nur, was die Prüfung beim Laden besteht. Ein abgelehnter Entwurf (ohne Namen, ohne Muster, leeres Muster, unbekannte Farbe, doppelter Name) lässt die Datei unverändert, die Meldung steht in der untersten Zeile. Nach dem Schreiben übernimmt die TUI die Definitionen sofort: Statistik und Aktivität tauschen die Zuordnung aus, vergeben die Farben neu (konfigurierte zuerst, dann die freien der Palette in der Reihenfolge des Erscheinens) und laden neu; ein Neustart ist nicht nötig, die Meldung sagt `stats and activity reload`. Rezept: [Projekte definieren](../how-to/67-projekte-definieren.md).

### Tenants { #tenants }

![Config, Seite Tenants: die Mandanten mit ihren Sessions, darunter die Prüfliste mit Grund und Kandidaten](../assets/screenshots/config-tenants.png)

*Seite Tenants: die Mandanten mit ihren Sessions, darunter die Prüfliste mit Grund und Kandidaten*

Die [Mandanten](20-konfiguration.md#tenant) des Archivs wie [`tenant list`](10-befehle.md#tenant-list): je Mandant die Zahl seiner Sessions, konfigurierte ohne Session mit 0, ein nur von Hand vergebener Name mit `set by hand, not in the config`. Darunter `REVIEW LIST`, die Sessions ohne Mandanten wie [`tenant review`](10-befehle.md#tenant-review), neueste zuerst: Start, Kurz-ID, Titel, Repository, Grund (`ambiguous`, `no_match`) und bei `ambiguous` die Kandidaten. Gibt es Zuordnungen von Hand, folgen sie unter `SET BY HAND` mit ihrem Mandanten. Unter der Linie steht zur markierten Zeile, warum die Session auf der Prüfliste steht (`ambiguous: rules of hooli and privat match`) und was die Tasten mit ihr tun. Die Marke steht beim Öffnen auf der ersten Session der Prüfliste. Ohne Mandanten in der Konfiguration sagt die Seite, wie man welche einträgt.

++up++/++down++ (`k`/`j`), das Mausrad und ein Klick bewegen die Markierung. ++enter++ (`config_select`) auf einer Session der Prüfliste oder unter `SET BY HAND`, ebenso ein zweiter Klick, öffnet die Wahl des Mandanten in der untersten Zeile: zuerst die Kandidaten, dann die übrigen konfigurierten Mandanten, zuletzt `other…` für einen anderen Namen.

![Config, Seite Tenants: enter auf dem mehrdeutigen Chat wählt den Mandanten, die Kandidaten zuerst](../assets/screenshots/config-tenants-pick.png)

*++enter++ auf dem mehrdeutigen Chat: die Kandidaten zuerst, `other…` für einen anderen Namen*

In der Wahl wählen ++left++/++right++ (auch ++tab++/++shift+tab++, ++up++/++down++) oder ein Klick auf einen Namen; ++enter++ nimmt ihn, ++esc++ schließt die Wahl. `other…` öffnet eine Eingabezeile; ein ungültiger Name (erlaubt sind Buchstaben, Ziffern, `.`, `_` und `-`) wird mit der Meldung darüber abgelehnt. Vor dem Schreiben fragt die Seite nach:

![Config, Seite Tenants: vor dem Schreiben ins Archiv fragt die Seite nach](../assets/screenshots/config-tenants-confirm.png)

*Vor dem Schreiben: `y` ordnet von Hand zu, ++esc++ bricht ab*

Subagenten haben den [Mandanten ihrer Eltern-Session](10-befehle.md#tenant-subagents): Ordnet man hier eine Session mit Subagenten zu oder gibt sie mit `x` an die Regeln zurück, ziehen sie mit, und die Zahlen oben ändern sich um alle zusammen. Ein Subagent auf der Prüfliste verschwindet von ihr, sobald seine Eltern-Session zugeordnet ist.

Mit `g` / ++home++ (`config_top`) und `G` / ++end++ (`config_bottom`) springt die Markierung auf die erste und die letzte Zeile der Seite; die Fußzeile nennt sie als `g/G top/bottom`. Die ID-Spalte der Prüfliste ist so breit, dass auch die Kurz-ID eines Subagents (`agent-` und 8 Zeichen) vollständig dasteht; ohne Titel zeigt `NAME` den Projektnamen, ohne Startzeit steht `(no start)` da. Das Bild zeigt eine Prüfliste mit allen drei Fällen (ein Subagent, eine Session ohne Titel, eine ohne Startzeit; erfundene Sessions eines eigenen kleinen Archivs, nicht die des Demo-Archivs), die Markierung steht nach `G` auf der letzten Zeile.

![Config, Seite Tenants: Prüfliste mit Subagent, Session ohne Titel und Session ohne Startzeit](../assets/screenshots/config-tenants-review.png)

*Prüfliste mit einem Subagent (`agent-a3f9c2d1`), einer Session ohne Titel (Projektname statt Titel) und einer ohne Startzeit (`(no start)`)*

`y` (`config_confirm`) schreibt die Zuordnung von Hand ins Archiv wie [`tenant set`](10-befehle.md#tenant-set): Die Session verlässt die Prüfliste und erscheint unter `SET BY HAND`, die Meldung bestätigt es (`b7d2f5a8 "Herbstwanderung planen" assigned to privat by hand`). `x` (`config_remove`) auf einer Session unter `SET BY HAND` gibt sie nach derselben Rückfrage an die Regeln zurück wie [`tenant unset`](10-befehle.md#tenant-set); die Meldung nennt die neue Zuordnung (`manual assignment dropped, now review: ambiguous (hooli, privat)`). Während des Schreibens pausiert das automatische Neuladen der TUI, danach lädt die Seite neu.

Geschrieben wird nur, wenn das Archiv bereit ist: Wartet es auf seine Migration (Status `migration pending`), öffnet ++enter++ die Wahl nicht, die Zeile sagt `the archive needs a migration first (actions page, migrate)`. Läuft gerade eine Wartung oder hat das Archiv ein älteres Schema, schreibt die Seite nichts und meldet `the archive is in maintenance; nothing written, try again when it is done` bzw. den Hinweis auf die Migration. `tenant recompute` hat keine Taste auf dieser Seite; nach einer Änderung der Regeln ruft man es auf der Kommandozeile auf.

### Actions

![Config, Seite Actions: Backup wartet auf die Bestätigung](../assets/screenshots/config-actions.png)

*Seite Actions: Backup wartet auf die Bestätigung*

Die Wartungsbefehle, im Prozess der TUI mit denselben Funktionen, Sperren und Logs wie in der CLI:

| Aktion | Entspricht | Schreibt |
|---|---|---|
| `backup` | [`backup`](10-befehle.md#backup) | ja: eine komprimierte Kopie in `dir` aus `[backup]`, ältere nach `keep_daily`/`keep_monthly` entfernt |
| `maintenance (dry run)` | [`maintenance --dry-run`](10-befehle.md#maintenance) | nein: misst den Neuaufbau |
| `maintenance` | [`maintenance`](10-befehle.md#maintenance) | ja: Backup, Neuaufbau mit 16-KiB-Seiten, Austausch; Hooks überspringen ihren Lauf |
| `migrate` | [`migrate`](10-befehle.md#migrate) | ja: nur anwählbar, solange der Status `migration pending` zeigt; legt `archive.db.pre-v<N>.bak` neben die Datenbank und migriert; Hooks überspringen ihren Lauf |
| `reindex actors (dry run)` | [`reindex --actors --dry-run`](10-befehle.md#reindex) | nein |
| `reindex actors` | [`reindex --actors`](10-befehle.md#reindex) | ja |
| `ingest all` | [`ingest --all`](10-befehle.md#ingest) | ja |
| `merge sources (dry run)` | [`maintenance --merge-linked-sources --dry-run`](10-befehle.md#merge-linked-sources) | nein: zählt die Quellen unter verlinkten Pfaden |
| `merge sources` | [`maintenance --merge-linked-sources`](10-befehle.md#merge-linked-sources) | ja: Backup, dann die Quellen unter verlinkten Pfaden mit den gelisteten zusammenführen; Hooks überspringen ihren Lauf |
| `doctor` | [`doctor`](10-befehle.md#doctor) | nein: Formatprüfung der Transkripte; nennt auch die Zahl der verlinkten Quellen |

++enter++ startet die markierte Aktion. Eine schreibende Aktion zeigt erst, was sie tun wird (`backup: write archive-2026-11-02-1000.db.zst to ~/Documents/total-recall and prune older backups`), und wartet auf `y` (`config_confirm`); ++esc++ bricht ab. Während eine Aktion läuft, stehen ihre Zeilen unter der Liste (die Schritte von `maintenance`, die Fehler von `ingest`, der Bericht von `doctor`, die Pool-Kopie von `backup`); sie bleiben nach dem Ende stehen. Darunter steht, was die Aktion gerade tut (`writing archive-2026-11-02-1000.db.zst …`, `migration v5: 120000/233000 (51 %)`); diese Fortschrittszeile verschwindet mit dem Ende. ++esc++ bricht eine laufende Aktion ab, und das automatische Neuladen der TUI pausiert, damit kein Leser die Wartung stört. Am Ende steht die Zusammenfassung des Befehls mit der Dauer, der Status lädt neu, und ein ausgetauschtes Archiv wird neu geöffnet. Fehlt das Archiv noch, sind nur `ingest all` und `doctor` anwählbar.

![Config, Seite Actions: reindex actors (dry run) ist durchgelaufen; das Ergebnis steht unter der Liste, die Dauer der Aktion dahinter](../assets/screenshots/config-reindex-actors.png)

*Seite Actions: `reindex actors (dry run)` ist durchgelaufen; Ergebnis und Dauer stehen unter der Liste*

#### Verlinkte Quellen zusammenführen { #merge-sources }

Transkripte, die früher über den verlinkten projects-Ordner eines Kontos eingelesen wurden, stehen doppelt in `sources` ([Hintergrund](10-befehle.md#merge-linked-sources)). Auf der Seite **actions** mit ++down++ oder einem Mausklick `merge sources (dry run)` markieren, ++enter++ oder ein zweiter Klick startet es: Es zählt nur.

![Config, Seite Actions: merge sources (dry run) zählt die Quellen unter verlinkten Pfaden](../assets/screenshots/config-merge-sources-dry.png)

*`merge sources (dry run)`: drei Quellen, und was an ihnen hängt*

Eine Zeile tiefer fragt `merge sources` nach; `y` startet, ++esc++ bricht ab.

![Config, Seite Actions: merge sources wartet auf die Bestätigung](../assets/screenshots/config-merge-sources.png)

*`merge sources` wartet auf die Bestätigung*

Danach stehen das Backup und das Ergebnis unter der Liste. Gibt es nichts zusammenzuführen, sagt die Aktion `no linked sources to merge` und schreibt auch kein Backup.

![Config, Seite Actions: merge sources ist durchgelaufen](../assets/screenshots/config-merge-sources-done.png)

*`merge sources` ist durchgelaufen*

![Config, Seite Actions bei anstehender Migration: der Plan wartet auf die Bestätigung](../assets/screenshots/config-migrate.png)

*Seite Actions bei anstehender Migration: der Plan wartet auf die Bestätigung*

**Anstehende Migration.** Liegt die Datenbank hinter dem Schema der Binary (Status: `migration pending`), schreibt außer `backup` nichts ins Archiv: `maintenance`, `reindex actors`, `ingest all` und die Probeläufe stehen mit `migrate first` da, wie die Befehle in der CLI. `migrate` ist dann anwählbar und zeigt vor der Bestätigung denselben Plan wie [`migrate`](10-befehle.md#migrate): die Versionen (`schema v4 -> v5, 1 pending migration`), je ausstehender Migration ihre Beschreibung, den Pfad der Kopie `archive.db.pre-v<N>.bak` und wie viel Platz neben der Datenbank frei sein muss (`space about 2.1 GiB …`). Gibt es noch kein Backup, sagt die Zeile `no backup yet, run backup first`. Nach `y` legt die Aktion die Kopie an, prüft den Platz, sperrt das Archiv wie `maintenance` und migriert; eine lange Migration meldet alle paar Sekunden ihren Fortschritt (`migration v5: 120000/233000 (51 %)`), ++esc++ bricht ab, die Datenbank bleibt dann, wie sie war. Danach lädt der Status neu, die Kopfzeile verliert ihren Hinweis, und der nächste Hook liest nach. Wie in der CLI ist die Datei direkt nach der Migration größer als vorher; `maintenance` baut sie neu auf, siehe [Aktualisieren](../how-to/10-installieren.md#aktualisieren).

### Setup

![Config, Seite Setup: Prüfungen der Installation und der Hook-Block](../assets/screenshots/config-setup.png)

*Seite Setup: Prüfungen der Installation und der Hook-Block*

![Config, Seite Setup: die Zeile mcp markiert; darunter der Eintrag für den MCP-Server von Claude Code](../assets/screenshots/config-setup-mcp.png)

*Seite Setup: Die Zeile `mcp` ist markiert, darunter steht der Eintrag für den MCP-Server*

Acht Prüfungen der Installation, je Zeile `√`, `!` (in Ordnung, mit Hinweis) oder `×`, dazu je weiterer eingeschalteter Harness eigene Zeilen und eine je weiterem Konto von Claude Code (siehe unten):

- **config:** Die Config-Datei ist geladen; Anzahl der Probleme, falls welche. Fehlt sie, bietet ++enter++ an, die kommentierte Vorlage zu schreiben (wie `config init`).
- **hooks:** `~/.claude/settings.json` (bzw. `$CLAUDE_CONFIG_DIR/settings.json`) hat für `SessionStart`, `Stop`, `SubagentStop` und `SessionEnd` einen Hook mit `total-recall ingest --hook`, `SessionEnd` zusätzlich das Backup; fehlende Ereignisse werden genannt. Die Datei wird nur gelesen.
- **mcp:** Der MCP-Server ist bei Claude Code eingetragen ([Archiv per MCP anbinden](../how-to/55-mcp-anbinden.md)): Die Seite liest nur den Schlüssel `mcpServers` aus `~/.claude.json` (bzw. `$CLAUDE_CONFIG_DIR/.claude.json`) und aus der `.mcp.json` im Arbeitsverzeichnis, sucht einen Eintrag `total-recall mcp` und prüft, dass sein Befehl existiert. Ohne Eintrag ist die Zeile ein `!` (optional). Beide Dateien werden nie geschrieben, und nichts sonst aus ihnen wird gelesen oder gezeigt. Ist die Zeile markiert, zeigt die Seite statt des Hook-Blocks den Befehl `claude mcp add …` und den JSON-Eintrag; ++c++ kopiert den Befehl.
- **skill:** ob der Skill in `~/.claude/skills` (bzw. `$CLAUDE_CONFIG_DIR/skills`) liegt; wenn nicht, ein `!` (optional). Jede eingeschaltete andere Harness hat nach den `mcp`-Zeilen ihre eigene Zeile, `skill crush`, `skill opencode`, `skill vibe`, für die [Orte](../how-to/50-agenten-anbinden.md#als-skill-installieren), die sie liest. ++c++ kopiert die Befehle zum Installieren.
- **mcp crush, mcp opencode, mcp vibe:** dasselbe für die eingeschalteten anderen Harnesses, gelesen aus deren Konfiguration. Ohne Eintrag ist die Zeile ein `!` (optional). ++c++ kopiert die Zeile der jeweiligen Harness; Screenshots und Dateien in [Archiv per MCP anbinden](../how-to/55-mcp-anbinden.md#andere-harnesses).
- **crush, opencode, vibe** (nach `hooks`): Das Programm ist auf `PATH`, die Harness aber nicht eingeschaltet, ihre Sessions werden also nicht eingelesen. Ein `!` (optional); ++c++ kopiert `total-recall config set harness.<name>.enabled true`.
- **binary:** `total-recall` liegt im `PATH`; ist es eine andere Datei als die laufende, wird ihre Version verglichen (`is 1.1.0, this is 1.2.0`).
- **backups:** Das Backup-Verzeichnis existiert und wann das letzte Backup war. Fehlt es, legt ++enter++ es nach Bestätigung an.
- **transcripts:** Das Transkript-Verzeichnis der Harness (`projects_dir`) existiert. Mit weiteren projects-Ordnern ([`projects_dirs`](20-konfiguration.md#projects_dirs), [`projects_from_registry`](20-konfiguration.md#projects_from_registry)) nennt die Zeile alle, jeden Ordner einmal (ein Link auf einen schon genannten zählt nicht doppelt); fehlt einer davon, ein `!`.
- **hooks** *Konto* (nur mit weiteren projects-Ordnern, nach `transcripts`): je weiterem Konfigurationsordner (dem Ordner, der den projects-Ordner enthält, etwa `hooks arbeit` für `~/.claude-accounts/arbeit`) die Hooks in dessen `settings.json`, wie bei `hooks`. Fehlen sie, ein `!`: Die Sessions dieses Kontos kommen dann erst mit dem nächsten `ingest --all` (oder einem `SessionStart`-Hook eines anderen Kontos) ins Archiv. Unter der Zeile steht der Hook-Block für diese Datei, `c` kopiert ihn.
- **archive:** Die Datenbank existiert.
- **hooks crush** (nur mit `harness.crush.enabled`, nach `hooks`): Crushs globale Konfiguration (`~/.config/crush/crush.json` und die Shell-Konfiguration `crushrc` daneben, zusammen wie Crush sie liest; bzw. unter `$CRUSH_GLOBAL_CONFIG` oder `$XDG_CONFIG_HOME/crush`) führt bei `SessionStart`, `TurnEnd` und `SessionEnd` `total-recall ingest --hook` aus, `SessionEnd` zusätzlich das Backup; Event-Namen zählen wie bei Crush ohne Rücksicht auf Groß- und Kleinschreibung und Unterstriche. Die Zeile nennt die Dateien, die es gibt. Mit nur einer `crushrc` sind Block und ++c++ die Hook-Zeilen in deren Syntax (`hooks print --harness crush --crushrc`), sonst der Block für `crush.json`. Beide Dateien werden nur gelesen.
- **data crush** (nur mit `harness.crush.enabled`, nach `transcripts`): `projects.json` im Datenverzeichnis von Crush (`harness.crush.data_dir`) und wie viele seiner Projekte eine `crush.db` haben. Ohne `projects.json` ein `!`: Crush legt sie mit der ersten Session an.
- **plugin opencode** (nur mit `harness.opencode.enabled`, nach `hooks`): das Plugin `~/.config/opencode/plugins/total-recall.js` (bzw. unter `$XDG_CONFIG_HOME/opencode/plugins`) liegt, ist das von `total-recall` (Markierung in der ersten Zeile) und nennt die Datenbank aus `harness.opencode.db`. Die Datei wird nur gelesen.
- **data opencode** (nur mit `harness.opencode.enabled`, nach `transcripts`): die Datenbank von OpenCode (`harness.opencode.db`). Fehlt sie, ein `!`: OpenCode legt sie mit der ersten Session an.
- **hooks vibe** (nur mit `harness.vibe.enabled`, nach `hooks`): `hooks.toml` im Home von Vibe (`~/.vibe` bzw. `$VIBE_HOME`) führt bei `session_start`, `notification` (mit `turn_completed`) und `session_end` `total-recall ingest --hook` aus, `session_end` zusätzlich das Backup. Gelesen wird die Datei wie von Vibe: Einträge ohne Namen und doppelte Namen zählen nicht. Je weiterem Home in `harness.vibe.homes` folgt eine Zeile `hooks vibe 2` usw.; fehlen dort die Hooks, ein `!`. Die Datei wird nur gelesen.
- **data vibe** (nur mit `harness.vibe.enabled`, nach `transcripts`): die Homes von Vibe und wie viele Sessions und Subagenten dort liegen. Ein `!`, wenn ein Home fehlt oder es noch keine Session gibt.
- **data cowork** (nur mit `harness.cowork.enabled`, nach `transcripts`): das Sitzungsverzeichnis von Claude Desktop (`harness.cowork.dir`), wie viele Sessions es dort gibt und wie viele davon ein lokales Transkript haben. Ein `!`, wenn das Verzeichnis fehlt oder keine Session ein lokales Transkript hat (neuere Sessions von Cowork laufen in der Cloud). Cowork kennt keine Hooks, darum gibt es keine Zeile dafür.

Die Spalte der Namen ist so breit wie der längste, damit `plugin opencode` neben den kurzen Namen in der Flucht steht.

Unter den Prüfungen steht der Block der markierten Zeile, sonst der Hook-Block für Claude Code, wie ihn [`hooks print`](10-befehle.md#hooks-print) ausgibt; `c` (`config_copy`) kopiert ihn in die Zwischenablage (über das Terminal, OSC 52). Bei `hooks crush` ist es der Block für `crush.json` (`hooks print --harness crush`), bei `plugin opencode` das Plugin (`hooks print --harness opencode`), bei `hooks vibe` sind es die Einträge für `hooks.toml` (`hooks print --harness vibe`). Eintragen muss man ihn selbst, siehe [Hooks einrichten](../how-to/20-hooks-einrichten.md), [Crush anbinden](../how-to/25-crush-anbinden.md#3-hooks-eintragen), [OpenCode anbinden](../how-to/26-opencode-anbinden.md#3-plugin-eintragen) und [Vibe anbinden](../how-to/29-vibe-anbinden.md#2-hooks-eintragen); die TUI schreibt weder in die Einstellungen von Claude Code noch in die von Crush, OpenCode oder Vibe.

![Config, Seite setup: Vibe ist installiert, aber nicht eingeschaltet; die Zeile vibe nennt das, darunter der Befehl zum Einschalten](../assets/screenshots/config-setup-not-enabled.png)

*Vibe ist installiert, aber nicht eingeschaltet: Die Zeile `vibe` ist markiert, darunter der Befehl, den ++c++ kopiert*

![Config, Seite setup mit dem projects-Ordner eines zweiten Kontos: transcripts nennt beide Ordner, die Zeile hooks arbeit meldet, dass in dessen settings.json die Hooks fehlen, darunter der Hook-Block zum Kopieren (c)](../assets/screenshots/config-setup-accounts.png)

*Seite setup mit `projects_dirs = ["~/.claude-accounts/arbeit/projects"]`: `transcripts` nennt beide projects-Ordner, `hooks arbeit` ist markiert und meldet, dass `~/.claude-accounts/arbeit/settings.json` fehlt; darunter der Hook-Block für diese Datei, den ++c++ kopiert. Anleitung: [Mehrere Konten mit eigenen Ordnern](../how-to/21-mehrere-konten.md)*

![Config, Seite setup mit Crush: die Zeile hooks crush meldet fehlende Hooks in ~/.config/crush/crushrc, darunter die Zeilen zum Kopieren (c); data crush nennt die Projekte von Crush](../assets/screenshots/config-setup-crush.png)

*Seite setup mit eingeschaltetem Crush, dessen Konfiguration eine `crushrc` ist: `hooks crush` ist markiert und meldet, dass dort `TurnEnd` und `SessionEnd` fehlen; darunter die Zeilen in `crushrc`-Syntax, die ++c++ kopiert (mit einer `crush.json` der JSON-Block). `data crush` zählt die Projekte und Datenbanken von Crush*

![Config, Seite setup mit OpenCode: die Zeile plugin opencode meldet, dass das Plugin fehlt, darunter das Plugin zum Kopieren (c); data opencode nennt die Datenbank](../assets/screenshots/config-setup-opencode.png)

*Seite setup mit eingeschaltetem OpenCode: `plugin opencode` ist markiert, das Plugin fehlt noch; darunter das Plugin, das ++c++ kopiert*

![Config, Seite setup mit Vibe: die Zeile hooks vibe meldet fehlende Hooks in ~/.vibe/hooks.toml, darunter der Block zum Kopieren (c); data vibe zählt die Sessions und Subagenten](../assets/screenshots/config-setup-vibe.png)

*Seite setup mit eingeschaltetem Vibe: `hooks vibe` ist markiert und meldet, dass `notification` und `session_end` fehlen; darunter der Block für `hooks.toml`, den ++c++ kopiert*

![Config, Seite setup mit Cowork: die Zeile data cowork nennt das Sitzungsverzeichnis von Claude Desktop und wie viele Sessions dort ein lokales Transkript haben](../assets/screenshots/config-setup-cowork.png)

*Seite setup mit eingeschaltetem Cowork: `data cowork` zählt die Sessions im Sitzungsverzeichnis von Claude Desktop und die mit lokalem Transkript*


### Pool { #pool }

Nur wenn der Live-Abgleich in Gebrauch ist (`[central] push` ist `manual` oder `hook`, oder das Archiv hat gepusht oder empfangen), als letzte Seite: ++shift+tab++ von status oder ein Klick auf `pool`. Oben der Push dieses Hosts je Ziel: Modus und URL, letzter Push, bestätigter Stand, Rückstand, Fehlschläge. Darunter, auf einer Zentrale, je Host zuletzt gesehen, letzte Lieferung, Lieferungen, Events, Konflikte und die Abweichung der Uhr; Konflikte und eine Uhr, die mehr als 30 s abweicht, in der Warnfarbe. Dieselben Zahlen zeigen [`status` und `doctor`](10-befehle.md#status).

![Config, Seite pool eines Hosts: Ziel, letzter Push, Stand, Rückstand](../assets/screenshots/config-pool-push.png)

![Config, Seite pool der Zentrale: die Hosts mit Lieferungen, Konflikten und Uhr](../assets/screenshots/config-pool-receiver.png)

## Tasten

Die Standardbelegung ist für ein deutsches Mac-Layout gewählt: Keine Aktion hängt an einer Taste, die dort nur mit ++option++ erreichbar ist (`[ ] { } | \ ~ @`). Wo `[` und `]` naheliegen, sind sie Zweitbelegung hinter ++left++/++right++ und `,`/`.`. Die Fußzeile und die Hilfe (`?`) zeigen immer die tatsächlich wirksamen Tasten. Jede Aktion lässt sich umbelegen, siehe [Tastenbelegung anpassen](#tastenbelegung-anpassen); die Aktionsnamen stehen in den Tabellen.

### Überall

| Taste | Aktion | Wirkung |
|---|---|---|
| `1` / `2` / `3` / `4` / `5` | `global_search` / `global_stats` / `global_activity` / `global_config` / `global_memory` | Suche / Statistik / Aktivität / Config / Memory; schließt eine offene Session oder den Memory-Viewer |
| ++tab++ / ++shift+tab++ | `search_focus` | Fokus innerhalb der Ansicht wechseln: in der Suche Eingabe ↔ Liste. Wechselt nie die Ansicht |
| `?` | `global_help` | Hilfe ein/aus |
| ++esc++ | `global_back` | eine Ebene zurück: Session → Suche, Hilfe schließen, Liste → Eingabe, Repo-Filter abbrechen |
| `q` | `global_quit` | beenden (nicht, solange Eingabe oder Repo-Filter den Fokus haben; eine Belegung mit ++ctrl++ beendet auch dort) |
| `R` | `global_reload` | die sichtbare Ansicht sofort neu laden, siehe [Neuladen](#neuladen) |
| ++ctrl+c++ | – | beenden, immer; nicht umbelegbar |
| Maus | – | Rad blättert, Klick auf einen Tab wechselt die Ansicht, Klick auf einen Tastenhinweis in der Fußzeile drückt die Taste; siehe [Maus](#maus) |

### Suche

| Taste | Aktion | Eingabe hat den Fokus | Liste hat den Fokus |
|---|---|---|---|
| ++tab++ / ++shift+tab++ | `search_focus` | in die Liste | in die Eingabe |
| ++esc++ | `global_back` | – | in die Eingabe |
| ++enter++ | `search_open` | markierten Treffer öffnen | markierten Treffer öffnen |
| ++up++ / `k`, ++down++ / `j` | `search_up`, `search_down` | – | Markierung bewegen |
| `a`, `t`, `r` | `search_actor`, `search_time`, `search_repo` | Suchtext | Filter Actor, Zeitraum, Repo |
| `i` | `search_has_attachment` | Suchtext | Filter „nur mit Anhang“: aus → jeder Anhang → Bild → Dokument |
| `H` | `search_host` | Suchtext | Filter Host: alle → jeder Host des Pools (nur auf einem [Archiv mehrerer Hosts](#hosts)) |
| `T` | `search_tenant` | Suchtext | Filter Mandant: alle → jeder Mandant (nur auf einem [Archiv mit Mandanten](#mandanten)) |
| `C` | `search_harness` | Suchtext | Filter Harness: alle → jede Harness ([Harness-Filter](#harness-filter)) |
| `e`, `u`, `g`, `c`, `o`, `I`, `D`, `f`, `s`, `m` | `search_type_event`, `search_type_input`, `search_type_answer`, `search_type_tool_call`, `search_type_tool_result`, `search_type_image`, `search_type_document`, `search_type_file`, `search_type_session`, `search_type_memory` | Suchtext | Typ `event`, `input`, `answer`, `tool_call`, `tool_result`, `image`, `document`, `file`, `session`, `memory` ein/aus |
| `p`, `P` | `search_pin`, `search_project` | Suchtext | Projekt des markierten Treffers pinnen oder den Pin aufheben; Liste der Projekte öffnen |
| `v` | `search_attach` | Suchtext | Anhänge des markierten Events ansehen (nur bei einem Treffer mit Anhang) |
| ++ctrl+r++ | `search_raw` | Rohsyntax ein/aus | Rohsyntax ein/aus |

Im Repo-Filter: ++enter++ (`search_open`) oder ++tab++ (`search_focus`) übernimmt, ++esc++ (`global_back`) verwirft; siehe [Fokus](#fokus). In der Projektliste: ++up++/++down++ (`search_up`, `search_down`) bewegen, ++enter++ (`search_open`) pinnt, ++esc++ (`global_back`) bricht ab.

### Session

| Taste | Aktion | Wirkung |
|---|---|---|
| ++up++ / `k`, ++down++ / `j` | `session_up`, `session_down` | eine Zeile |
| `b` / ++pgup++, `f` / ++pgdn++ / ++space++ | `session_page_up`, `session_page_down` | eine Seite |
| `u` / ++ctrl+u++, `d` / ++ctrl+d++ | `session_half_up`, `session_half_down` | eine halbe Seite |
| `g` / ++home++, `G` / ++end++ | `session_top`, `session_bottom` | Anfang / Ende |
| `n` / `N` | `session_next`, `session_prev` | nächster / voriger Treffer |
| `T` | `session_tools` | Tool-Events ein/aus |
| `y` | `session_copy` | Session-ID kopieren |
| `v` | `session_attach` | Anhänge der Session ansehen (nur in einer Session mit Anhängen) |
| `M` | `session_memory` | Gedächtnis des Projekts der Session öffnen |
| `h` | `session_handoff` | [Übergabe](#handoff) des Projekts der Session öffnen |
| ++esc++ | `global_back` | zurück zur Suche |

### Memory

Reiter (Liste der Projekte): ++up++ / `k`, ++down++ / `j` (`memory_up`, `memory_down`) und ++pgup++/++pgdn++ (`memory_page_up`, `memory_page_down`) bewegen die Markierung, ++enter++ (`memory_open`) öffnet das Gedächtnis des Projekts, `T` (`memory_tenant`) schaltet den Filter Mandant weiter: alle → jeder Mandant (nur auf einem [Archiv mit Mandanten](#mandanten)), `h` (`memory_handoff`) öffnet die [Übergabe](#handoff) des Projekts. Im Viewer:

| Taste | Aktion | Wirkung |
|---|---|---|
| ++up++ / `k`, ++down++ / `j` | `memory_up`, `memory_down` | Markierung bewegen (Dateien oder Versionen) |
| ++enter++ | `memory_open` | Verlauf der markierten Datei; in der Zeitleiste der Verlauf der Datei auf der markierten Version |
| `d` | `memory_diff` | im Verlauf: Diff statt Inhalt, ein/aus |
| `c` | `memory_base` | im Verlauf: die markierte Version als Basis des Diffs merken oder lösen |
| `t` | `memory_timeline` | Zeitleiste des Projekts |
| `b` / ++pgup++, `f` / ++pgdn++ / ++space++ | `memory_page_up`, `memory_page_down` | den Text blättern |
| ++esc++ | `global_back` | eine Seite zurück, von den Dateien zu dem, woher man kam (Projektliste, Suche oder Session) |

### Übergabe

| Taste | Aktion | Wirkung |
|---|---|---|
| ++up++ / `k`, ++down++ / `j` | `handoff_up`, `handoff_down` | eine Zeile |
| `b` / ++pgup++, `f` / ++pgdn++ / ++space++ | `handoff_page_up`, `handoff_page_down` | eine Seite |
| `g` / ++home++, `G` / ++end++ | `handoff_top`, `handoff_bottom` | Anfang / Ende |
| `c` / `y` | `handoff_copy` | Übersicht kopieren |
| `s` | `handoff_save` | neben dem Archiv sichern |
| `C` | `handoff_harness` | Ziel-Harness weiterschalten |
| `w` | `handoff_lines` | Zeilen der Harness kopieren (nach dem Sichern) |
| `T` | `handoff_tenant` | Mandant wählen |
| `u` | `handoff_user` | Notizen über die Person ein/aus |
| ++esc++ | `global_back` | zurück zur Session oder zum Reiter |

### Anhänge

| Taste | Aktion | Wirkung |
|---|---|---|
| ++left++ / `p`, ++right++ / `n` | `attach_prev`, `attach_next` | voriger / nächster Anhang der Session |
| ++up++ / `k`, ++down++ / `j` | `attach_up`, `attach_down` | den Inhalt zeilenweise scrollen |
| `b` / ++pgup++, `f` / ++pgdn++ / ++space++ | `attach_page_up`, `attach_page_down` | den Inhalt seitenweise scrollen |
| `o` / ++enter++ | `attach_open` | den Anhang mit dem Programm des Systems öffnen |
| ++esc++ | `global_back` | zurück zur Suche bzw. zur Session |

### Statistik

| Taste | Aktion | Wirkung |
|---|---|---|
| `d` / `w` / `m` | `stats_days`, `stats_weeks`, `stats_months` | Periode Tag / Woche / Monat |
| `p` / `a` / `v` | `stats_project`, `stats_agent`, `stats_directory` | Dimension Projekt / Agent / Verzeichnis |
| ++left++ / ++right++, `,` / `.`, `[` / `]` | `stats_earlier`, `stats_later` | ein Fenster zurück / vor |
| `-` / `+` | `stats_zoom_out`, `stats_zoom_in` | Fenster halbieren / verdoppeln (`=` wie `+`) |
| `e` | `stats_metric` | Kennzahl: human+agent → human → sessions |
| `h` | `stats_heatmap` | Heatmap ein/aus |
| `g` | `stats_graphics` | Grafikmodus: auto → text → kitty → auto |
| `o` | `stats_host` | Dimension Host (nur auf einem [Archiv mehrerer Hosts](#hosts)) |
| `t` | `stats_tenant` | Dimension Mandant (nur auf einem [Archiv mit Mandanten](#mandanten)) |
| `T` | `stats_tenant_filter` | Filter Mandant: alle → jeder Mandant (nur auf einem [Archiv mit Mandanten](#mandanten)) |
| `C` | `stats_harness` | Filter Harness: alle → jede Harness ([Harness-Filter](#harness-filter)) |

### Aktivität

| Taste | Aktion | Wirkung |
|---|---|---|
| `d` / `w` / `m` | `activity_day`, `activity_week`, `activity_month` | Fenster ein Tag / eine Woche / ein Monat |
| ++left++ / ++right++, `,` / `.`, `[` / `]` | `activity_earlier`, `activity_later` | eine Periode zurück / vor (nicht über die laufende hinaus) |
| `c` | `activity_current` | heute / diese Woche / dieser Monat |
| `l` | `activity_last` | gestern / letzte Woche / letzter Monat |
| `h` | `activity_human` | Zählweise: nur eigene Nachrichten ↔ alle Events |
| `s` | `activity_figures` | Kennzahlen (Median, Mittelwert, Min/Max) ein/aus |
| `p` | `activity_projects` | Balken nach Projekt statt nach Kernzeit färben, mit Legende |
| `o` | `activity_order` | neuester Tag unten ↔ oben |
| `H` | `activity_host` | Filter Host: alle → jeder Host des Pools (nur auf einem [Archiv mehrerer Hosts](#hosts)) |
| `T` | `activity_tenant` | Filter Mandant: alle → jeder Mandant; die Tagesansicht übernimmt ihn (nur auf einem [Archiv mit Mandanten](#mandanten)) |
| `C` | `activity_harness` | Filter Harness: alle → jede Harness; die Tagesansicht übernimmt ihn ([Harness-Filter](#harness-filter)) |
| `K` / `J`, ++shift+up++ / ++shift+down++ | `activity_select_up`, `activity_select_down` | den gewählten Tag (`▸`) nach oben / unten bewegen |
| ++enter++ | `activity_open` | die [Tagesansicht](#tagesansicht) des gewählten Tages öffnen (ein Klick auf die Zeile tut dasselbe) |
| ++up++ / `k`, ++down++ / `j` | `activity_up`, `activity_down` | die Zeile darüber / darunter: erst durch die Zeilen der Periode scrollen, dann die Periode um einen Tag rücken (mit dem neuesten Tag unten ist ++up++ zurück, ++down++ vor; oben umgekehrt) |

### Tagesansicht

| Taste | Aktion | Wirkung |
|---|---|---|
| ++up++ / `k`, ++down++ / `j` | `day_up`, `day_down` | Block oder Session wählen, am Ende zu den Projekten scrollen |
| ++space++ | `day_toggle` | die Sessions des gewählten Blocks auf- oder zuklappen |
| ++enter++ | `day_open` | zugeklappten Block mit mehreren Sessions aufklappen, sonst die Session des gewählten Blocks oder Abschnitts öffnen |
| ++left++ / ++right++, `,` / `.`, `[` / `]` | `day_prev`, `day_next` | voriger / nächster Tag (nicht über heute hinaus) |
| `h` | `day_human` | Zählweise: nur eigene Nachrichten ↔ alle Events |
| ++esc++ | `global_back` | zurück zur Aktivität (aus der Session zurück in den Tag) |

### Config

| Taste | Aktion | Wirkung |
|---|---|---|
| ++tab++ / ++right++, ++shift+tab++ / ++left++ | `config_next`, `config_prev` | nächste / vorige Seite |
| ++up++ / `k`, ++down++ / `j` | `config_up`, `config_down` | Markierung bewegen |
| `g` / ++home++, `G` / ++end++ | `config_top`, `config_bottom` | Markierung an den Anfang / das Ende der Liste (Tenants) |
| ++enter++ | `config_select` | Wert ändern (Settings), Aktion starten (Actions), Korrektur anbieten (Setup); in der Eingabezeile übernehmen |
| `d` | `config_default` | markierten Schlüssel auf den Default zurücksetzen (Settings) |
| `y` | `config_confirm` | schreibende Aktion oder Korrektur bestätigen |
| `c` | `config_copy` | Hook-Block in die Zwischenablage (Setup) |
| `E` | `config_editor` | Config-Datei in `$EDITOR` öffnen, danach neu laden (Settings, Projects) |
| `a` | `config_add` | Projekt anlegen, aus dem markierten Pfad oder leer; im Formular ein Muster anfügen (Projects) |
| `x` | `config_remove` | markierte Definition nach Rückfrage entfernen; im Formular das markierte Muster (Projects) |
| `K` / `J` | `config_move_up`, `config_move_down` | markierte Definition in der Datei nach oben / unten verschieben (Projects) |
| `m` | `config_pattern` | markierten Pfad als Muster einer Definition hinzufügen (Projects) |
| ++esc++ | `global_back` | Eingabe verwerfen, Bestätigung abbrechen, laufende Aktion abbrechen, Meldung löschen |

### Tastenbelegung anpassen { #tastenbelegung-anpassen }

Im Abschnitt `[keys]` der [Konfiguration](20-konfiguration.md#keys) steht je Aktion eine Taste oder eine Liste von Tasten. Nur genannte Aktionen ändern sich, alle anderen behalten die Standardbelegung aus den Tabellen oben. Die Aktionsnamen tragen die Ansicht als Präfix (`global_`, `search_`, `session_`, `memory_`, `attach_`, `stats_`, `activity_`, `day_`, `config_`, `handoff_`). Auf der Seite [Settings](#settings) der Ansicht Config steht jede Aktion als `keys.<aktion>`; eine dort geänderte Belegung gilt sofort in allen Ansichten, in der Fußzeile und in der Hilfe.

```toml
[keys]
global_quit = ["q", "ctrl+q"]      # Liste: jede Taste löst aus
stats_earlier = "<"                # oder eine einzelne Taste
stats_later = ">"
activity_earlier = "<"
activity_later = ">"
```

**Tastennamen.** Ein einzelnes Zeichen (`a`, `G`, `?`, `,`, `ü`) oder ein Name: `up`, `down`, `left`, `right`, `enter`, `tab`, `esc`, `space`, `backspace`, `delete`, `insert`, `home`, `end`, `pgup`, `pgdown`, `f1` bis `f20`. Davor `ctrl+`, `alt+` oder `shift+` (`ctrl+r`, `shift+tab`, `ctrl+shift+up`). Groß- und Kleinschreibung ist bei Namen egal; ein einzelnes Zeichen mit ++shift++ schreibt man als Großbuchstaben (`G`, nicht `shift+g`), `ctrl+R` und `ctrl+r` sind dieselbe Taste.

**Regeln.**

- Innerhalb einer Ansicht gehört jede Taste zu höchstens einer Aktion, und die globalen Tasten (`global_*`) dürfen in keiner Ansicht noch einmal vorkommen. Verschiedene Ansichten dürfen dieselbe Taste nutzen (`a` ist in der Suche der Actor-Filter und in der Statistik die Dimension Agent).
- ++ctrl+c++ beendet immer und lässt sich nicht belegen. Eine Belegung von `global_quit` mit ++ctrl++ (etwa `ctrl+q`) beendet auch, während ein Eingabefeld den Fokus hat.
- Eingabefelder fangen nichts ab: Solange die Suche oder der Repo-Filter den Fokus hat, ist jedes Zeichen Text, egal wie es belegt ist. Der [Fokusvertrag](#fokus) gilt unverändert; `search_focus` und `global_back` sind die einzigen Tasten, die dort etwas anderes tun.
- Ein unbekannter Aktionsname, eine unbekannte Taste oder ein Konflikt ist ein Fehler, aber nur für die Befehle, die die Belegung brauchen: `total-recall tui` bricht beim Start ab, `total-recall config show` und `total-recall doctor` melden ihn. Hooks, Ingest und die übrigen Befehle laufen weiter, damit ein Tippfehler in `[keys]` nie die Archivierung stoppt:

```text
config: [keys] "e" is bound to both stats_days and stats_metric
```

**Neue Standardtasten** (seit v1.20.0, die Aktionen der [Übergabe](#handoff): `session_handoff`, `memory_handoff`, `handoff_*`) machen eine bestehende `[keys]`-Tabelle nie ungültig: Liegt eine davon auf einer Taste, die du selbst vergeben hast, gewinnt deine Belegung. Die neue Aktion verliert diese Taste; bleibt ihr keine, nennt die Fußzeile und die Hilfe sie mit `click` (etwa `click handoff`), und ein Klick darauf löst sie aus. `doctor` nennt das als Hinweis, ohne Befund:

```console
$ total-recall doctor
keys (hint, no finding):
  keys.session_handoff has no key h: it is your keys.session_memory; set keys.session_handoff, or click it in the TUI
```

Mit eigener Belegung, etwa `session_handoff = "H"`, ist sie wieder per Taste erreichbar. `config show` zeigt die wirksamen Tasten.

`total-recall config show` listet jede Aktion als `keys.<aktion>` mit ihrer wirksamen Belegung und der Herkunft (`default` oder `file`).

## Grafikmodi

Das Chart der Statistik gibt es als Text (Blockzeichen, überall) und als Bild über das Kitty-Graphics-Protokoll. Umschalter, Legende, Tabelle und Heatmap bleiben in jedem Fall Text.

| Modus | Verhalten |
|---|---|
| `auto` (Default) | Beim Start wird das Terminal einmal sondiert. Ein Bild gibt es nur, wenn die Sondierung beantwortet wird **und** die Umgebung ein Terminal nennt, das Bilder über Unicode-Platzhalter darstellen kann: Ghostty, kitty oder herdr. Bis dahin und sonst: Text. |
| `text` | Nie sondieren, nie ein Bild. Es geht keine Abfrage ans Terminal. |
| `kitty` | Bild erzwingen, ohne Sondierung. Für Terminals, die die Erkennung nicht überstehen (etwa hinter ssh oder tmux), zeigt in anderen Terminals aber nur Platzhalterzeichen. |

`g` wechselt zur Laufzeit `auto` → `text` → `kitty` → `auto`. Die Statuszeile nennt den Modus und bei `auto` den Grund, wenn kein Bild gezeigt wird:

| Statuszeile | Bedeutung |
|---|---|
| `image chart (kitty)` | Bild wird gezeigt |
| `image chart (kitty, forced)` | Bild erzwungen (`--graphics kitty` oder `g`) |
| `text chart` | Modus `text` |
| `text chart (kitty: probing…)` | Sondierung läuft |
| `text chart (kitty: rendering…)` | Bild entschieden, aber noch nicht platziert |
| `text chart (kitty: not detected)` | Umgebung nennt kein Kitty-fähiges Terminal; es wurde nichts gesendet |
| `text chart (kitty: no answer)` | Abfrage ohne Antwort innerhalb von 250 ms |
| `text chart (kitty: no answer; tmux allow-passthrough?)` | dasselbe in tmux: meist fehlt `allow-passthrough` |
| `text chart (kitty: no answer; herdr kitty_graphics off?)` | dasselbe in herdr: `terminal.kitty_graphics` ist aus oder das äußere Terminal kann keine Kitty Graphics |
| `text chart (kitty: outer terminal unknown)` | tmux hat geantwortet, aber nichts weist auf Ghostty hin |
| `text chart (kitty: no placeholders in …)` | das Terminal antwortet, kann aber keine Unicode-Platzhalter (WezTerm, Konsole) |
| `text chart (kitty: ghostty 1.3.x in tmux needs 1.4)` | Ghostty vor 1.4 zeigt Platzhalter in tmux fehlerhaft |
| `text chart (kitty: not probed)` | zurück auf `auto`, aber die Sondierung kann in diesem Prozess nicht mehr laufen |
| `text chart (kitty: render error)` | das Bild konnte nicht gerendert werden |

### Voraussetzungen

| Umgebung | Ergebnis |
|---|---|
| Ghostty ≥ 1.0, nativ | Bild |
| kitty | Bild |
| Ghostty in tmux ≥ 3.3 | Bild, wenn `allow-passthrough` an ist, der tmux-Server aus Ghostty gestartet wurde und Ghostty ≥ 1.4 ist; sonst Text mit Grund |
| herdr in Ghostty | Bild, wenn herdr die Sondierung beantwortet: `terminal.kitty_graphics` an und ein äußeres Terminal mit Kitty Graphics; sonst Text mit Grund |
| tmux ohne Passthrough, Zellij | Text, Hinweis in der Statuszeile |
| WezTerm, Konsole, Warp | Text: sie beantworten die Sondierung, zeigen Platzhalter aber als Zeichensalat |
| Terminal.app, iTerm2, Alacritty, Windows Terminal | Text |
| ssh | Bild, wenn die entfernte Shell `TERM=xterm-ghostty` sieht (ssh reicht `TERM` standardmäßig durch) und `COLORTERM=truecolor` gesetzt ist; sonst Text, `g` `g` erzwingt |

**tmux.** Die Bildsequenzen werden in DCS-Passthrough verpackt; dafür muss tmux ≥ 3.3 sie durchlassen:

```text
# ~/.tmux.conf
set -g allow-passthrough on
```

tmux ersetzt in seinen Panes `TERM` und `TERM_PROGRAM`, daher erkennt die TUI Ghostty dort an `GHOSTTY_RESOURCES_DIR` bzw. `GHOSTTY_BIN_DIR`. Die Variablen hat nur ein tmux-Server, der aus Ghostty heraus gestartet wurde (`tmux show-environment -g | grep GHOSTTY`). Fehlen sie, meldet die Statuszeile `outer terminal unknown`; dann hilft ein Neustart des tmux-Servers aus Ghostty, die Variable beim Aufruf (`GHOSTTY_RESOURCES_DIR=1 total-recall tui stats`) oder `g` `g` zum Erzwingen.

**herdr.** herdr setzt in seinen Panes `TERM_PROGRAM=herdr` und `TERM=xterm-256color` und reicht die Ghostty-Variablen nicht durch. Die Chart-Bibliothek würde dort gar nicht sondieren, deshalb schickt die TUI die Kitty-Abfrage (`a=q`) selbst und wartet 250 ms. herdr zeichnet Platzhalter selbst und reicht das Bild an das äußere Terminal weiter; es antwortet nur, solange `terminal.kitty_graphics` an ist und das äußere Terminal Kitty Graphics kann. Bleibt die Antwort aus, meldet die Statuszeile `no answer; herdr kitty_graphics off?`, `g` `g` erzwingt. `NTCHARTS_KITTY=supported|unsupported` gilt auch in herdr und ersetzt die Abfrage.

**ssh.** Die Sondierung läuft durch ssh hindurch, die Umgebungsvariablen nicht alle: `TERM` kommt an, `TERM_PROGRAM` und `COLORTERM` normalerweise nicht. Ohne Truecolor gehen die Platzhalter kaputt (die Bild-ID steckt in der Vordergrundfarbe), also auf der Gegenseite `COLORTERM=truecolor` setzen oder per `SendEnv`/`AcceptEnv` durchreichen.

**Wie das Bild entsteht.** Das Chart wird außerhalb der Hauptschleife als PNG gerendert, einmal je Änderung an das Terminal übertragen und über Unicode-Platzhalterzellen platziert; der Hintergrund ist transparent, Terminalfarben scheinen durch. Die Bildgröße folgt der Zellenzahl des Chart-Bereichs mal Zellgröße in Pixeln, die das Terminal auf Anfrage meldet (Rückfall 10×20 px). Ein Wechsel von Periode, Dimension, Kennzahl, Fenster oder Größe ersetzt das Bild; die Heatmap verkleinert den Chart-Bereich.

!!! warning "Noch nicht in echten Terminals geprüft"
    Der Bildpfad ist bisher nur in einem Pseudo-Terminal mit nachgestellten Ghostty-Antworten getestet. Die manuelle Prüfung in Ghostty (nativ, in tmux mit und ohne Passthrough), Terminal.app und bei 80×24 steht aus ([#40](https://github.com/seletz/total-recall/issues/40)); der Textpfad ist davon unabhängig.

## Bekannte Grenzen

- **Suche:** höchstens 200 Treffer je Abfrage, sortiert nach Rang. Der Zeitfilter startet bei `all`, nicht bei 90 Tagen. Die Filter `a`, `t`, `r` wirken nur, wenn die Liste den Fokus hat.
- **Projektnamen** kommen zuerst aus den Definitionen [`[[project]]`](20-konfiguration.md#project): Die erste passende Definition gibt Name und Farbe, mehrere Repositories mit derselben Definition sind ein Projekt. Sessions ohne Definition behalten die Heuristik: Repositories heißen wie der Basisname ihres Git-Roots (bei gleichen Namen mit so vielen übergeordneten Verzeichnissen wie nötig), Verzeichnisse ohne Repository erscheinen als Pfad, das Home-Verzeichnis darin als `~` (`~/notes`). Eine konfigurierte Farbe gilt in Chart und Legende, die übrigen Projekte nehmen die freien Farben der Palette. Gepflegt werden die Definitionen auf der Seite [Projects](#projects) der Ansicht Config oder in der Datei.
- **Heatmap** nur ab etwa 25 Terminalzeilen.
- **Aktivität:** der Balken ist nur Text, kein Bild; die Tagesgrenze kommt aus der Config, nicht aus der Ansicht; kein Sprung aus einem Tag in die Session. Feiertage kennt nur Deutschland (je Bundesland); Urlaub und Krankheit sind der Ansicht unbekannt und zählen als Arbeitstage ohne Aktivität.
- **Statistik:** Feiertage markiert nur das Text-Chart in der Achse; das Bild (Kitty Graphics) hat keine farbigen Achsenbeschriftungen.
- **Bilder** nur in Ghostty, kitty und herdr; andere Terminals mit Kitty Graphics, aber ohne Platzhalter, bekommen Text. Sixel und das iTerm2-Protokoll werden nicht angeboten.
- **Anhänge:** Bilder als Kitty-Grafik nur in Ghostty, kitty und herdr, sonst als Text (und immer mit `NO_COLOR`); ein PDF zeigt nur Metadaten, keine Seite; der Anhang-Viewer blättert durch die Anhänge **einer Session**, nicht über Sessions hinweg. Anhänge aus Tool-Ergebnissen erscheinen in der Session nur mit eingeblendeten Tools.
- **Maus:** Klicks schalten Umschalter, Tabs, Treffer und Zeilen (siehe [Maus](#maus)); kein Ziehen in Listen, kein Klick in die Vorschau, auf einen Balken oder in die Heatmap. Textauswahl nur mit Zusatztaste des Terminals oder mit `--no-mouse`.
- **Zwischenablage** über OSC 52; das Terminal muss es erlauben (in tmux `set -g set-clipboard on`).
- **Neuladen** lädt die Daten, nicht die Uhr: Das Fenster der Statistik und der Aktivität bleibt an dem Tag hängen, an dem die TUI gestartet wurde; nach Mitternacht hilft `c` bzw. ein Neustart.
- **Große Sessions:** Vorschau und Detail laden den Verlauf vollständig; bei Sessions mit mehreren zehntausend Events dauert das Einblenden der Tools einen Moment (gemessen unter 0,1 s).
