---
title: Änderungen
icon: lucide/history
---
# Änderungen

Was sich je Version geändert hat, aus Sicht der Benutzer. Die vollständige Liste der Commits steht bei jedem [Release auf GitHub](https://github.com/seletz/total-recall/releases); der Abschnitt zur jeweiligen Version dieser Seite bildet dort den Kopf der Release Notes.

## v1.20.0 (unveröffentlicht)

!!! note "Upgrade"
    **Neues Schema v18.** Erst sichern, dann migrieren; die Migration dauert Millisekunden und bewegt keine Daten:

    ```sh
    total-recall backup
    total-recall migrate
    total-recall tenant recompute   # nur mit Mandanten in der Konfiguration
    ```

    `tenant recompute` ordnet das vorhandene Projekt-Gedächtnis sofort zu. Ohne diesen Schritt tut es der nächste `ingest --all` oder Hook; bis dahin zeigt ein [mit `--tenant` festgelegter MCP-Server](../how-to/55-mcp-anbinden.md#festlegen) kein Gedächtnis, und vor der Migration startet er nicht.
    **Kein neues Schema, kein `migrate` für diese Änderung: Binaries aktualisieren genügt.**

    - **Wer [Mandanten](10-befehle.md#tenant) nutzt**, zieht die Subagenten im Bestand einmal nach ([`reindex --tenants`](10-befehle.md#reindex-tenants)). Erst sichern, dann zählen, dann ändern:

        ```sh
        total-recall backup
        total-recall reindex --tenants --dry-run
        total-recall reindex --tenants
        ```
    **Gespeicherte Akteure einmal nachziehen.** Erst sichern, dann zählen, dann ändern:

    ```sh
    total-recall backup
    total-recall reindex --actors --dry-run
    total-recall reindex --actors
    ```

### Neu

- **Temporäre Verzeichnisse sind keine Projekte mehr** ([#611](https://github.com/seletz/total-recall/issues/611)): Sessions unter [`temp_dirs`](20-konfiguration.md#temp-dirs) (Vorgabe: die Temp-Ordner des Systems) stehen ohne Projekt unter `(no project)`, Subagenten weiter beim Projekt der Eltern-Session, eine passende [`[[project]]`](20-konfiguration.md#project)-Regel geht vor. Die Regel wirkt beim Lesen, also sofort auch für alte Sessions; es wird nichts umgeschrieben. [`doctor`](10-befehle.md#doctor) und [`config projects`](10-befehle.md#config-projects) zählen sie, die Seite Projects der TUI zeigt die Zeile `TEMPORARY`, [`handoff`](10-befehle.md#handoff) führt sie nicht mehr als Kandidaten. Summen bleiben gleich. Sessions ohne Arbeitsverzeichnis heißen jetzt ebenfalls `(no project)` statt leer.
- **Hinweis auf gleiche Remote-URL unter mehreren Projekten** ([#590](https://github.com/seletz/total-recall/issues/590)): [`doctor`](10-befehle.md#doctor) und [`handoff`](10-befehle.md#handoff) nennen Repositories, deren Sessions unter mehreren Projekten stehen (etwa zwei Klone), mit der fertigen `[[project]]`-Regel; zusammengeführt wird nichts von selbst. JSON: `split_remotes` und `same_remote`. In der TUI gibt es den Hinweis nicht.
- **Gelöschte Worktrees von Vibe zählen beim Hauptrepository** ([#590](https://github.com/seletz/total-recall/issues/590)). Für Sessions, die schon im Archiv sind, einmal `total-recall ingest --regit` ([Worktrees von Vibe](../how-to/29-vibe-anbinden.md#worktrees)). Kein neues Schema.
- **MCP-Server auf Projekt oder Mandant festlegen** ([#588](https://github.com/seletz/total-recall/issues/588)). `total-recall mcp --project NAME` oder `--tenant NAME` schränkt jedes Tool ein, auch `memory` und `status`; ein anderes Projekt oder ein anderer Mandant ist ein Fehler, keine leere Liste. `mcp print` nimmt dieselben Optionen. Bei `--tenant` erscheint Projekt-Gedächtnis nur, wenn es selbst diesem Mandanten gehört und alle Sessions des Projekts auch. Anleitung: [Je Kundenprojekt einbinden](../how-to/55-mcp-anbinden.md#festlegen).
- **`handoff --save`, `--out` und `--harness`: die Übersicht sicher ablegen** ([#585](https://github.com/seletz/total-recall/issues/585)): [`--save`](10-befehle.md#handoff-save) schreibt sie nach `handoff/<projekt>/AGENTS.md` neben dem Archiv (Datei `0600`, Ordner `0700`), `--out DATEI` an einen anderen Ort; beide nennen den Pfad. In einem Git-Repository wird nur eine ignorierte Datei geschrieben, ohne Schalter zum Übergehen, und nur eine frühere Übersicht wird ersetzt. `--harness crush|opencode|vibe|claude` nennt die Zeilen zum Einbinden, schreibt sie aber nicht. In der TUI gibt es das noch nicht.
- **`total-recall handoff`: ein Projekt an den nächsten Agenten übergeben** ([#584](https://github.com/seletz/total-recall/issues/584)): [`handoff [PROJEKT]`](10-befehle.md#handoff) schreibt eine Übersicht als Markdown auf stdout, aus dem Archiv und ohne Modell: Projekt-Gedächtnis, die letzten Sessions mit Auftrag und letzter Antwort, möglicherweise Offenes, Dateien, Befehle, Referenzen. Höchstens 16 KiB (`--max-bytes`); was nicht passt, wird gezählt und genannt. `--json` liefert dieselben Teile ungekürzt. Es muss genau ein Projekt sein, bei mehreren Mandanten ist `--tenant` Pflicht. Texte werden noch einmal maskiert, Notizen über die Person kommen nur mit `--include-user` mit. Anleitung: [Projekt übergeben](../how-to/57-projekt-uebergeben.md). In der TUI gibt es die Übersicht noch nicht.
- **MCP-Tool `handoff`** ([#586](https://github.com/seletz/total-recall/issues/586)): Der Agent holt sich die Übergabe eines Projekts selbst, mit derselben Ausgabe wie der Befehl; ohne `project` ist es das Projekt, in dem der Server läuft, und ein [festgelegter Server](../how-to/55-mcp-anbinden.md#festlegen) zeigt nur sein eigenes. Der Skill (`llm --skill`) sagt, wann man es aufruft und wie man daraus eine `AGENTS.md` vorschlägt; wer ihn als Datei installiert hat, [legt ihn neu ab](../how-to/50-agenten-anbinden.md). Anleitung: [Ein Projekt übernehmen](../how-to/55-mcp-anbinden.md#handoff).
- **Filter nach Harness in der TUI, `stats --harness`** ([#603](https://github.com/seletz/total-recall/issues/603)): Suche, Statistik, Aktivität und Tagesansicht filtern nach einer Harness (`C` oder Klick auf `harness:`), sobald das Archiv Sessions mehrerer hat ([Harness-Filter](30-tui.md#harness-filter)). [`stats`](10-befehle.md#stats-period) nimmt `--harness`, auch mit `--workday` und `--worktime`; deren JSON hat dazu das Feld `harness` (ohne Filter `null`).
- **Subagenten erben den Mandanten der Eltern-Session** ([#599](https://github.com/seletz/total-recall/issues/599)), in jeder Harness, auch wenn sie in einem anderen Verzeichnis laufen; nur eine Zuordnung von Hand am Subagenten geht vor. `tenant set` und `tenant unset` nehmen die Subagenten mit. Siehe [Subagenten](10-befehle.md#tenant-subagents).
- **Vibe: Speicherformat Minor 12** ([#594](https://github.com/seletz/total-recall/issues/594)): Sessions im [Log-Layout](../explanation/vibe-format.md#log-layout) (`layout: "log"`) werden eingelesen, auch während ein Turn läuft. Bisher wurden sie übersprungen und von `doctor` gemeldet. Das Layout stammt aus dem Quelltext von Vibe 3.2.8, der es liest, aber noch nicht schreibt; geprüft ist es nur an erfundenen Sessions. Sessions im bisherigen Layout lesen sich wie vorher. Kein neues Schema.
- **MCP-Server für Crush, OpenCode und Vibe** ([#587](https://github.com/seletz/total-recall/issues/587)): [`mcp print --harness crush|opencode|vibe`](10-befehle.md#mcp) gibt den Eintrag in der Form der jeweiligen Harness aus, mit `--command` die Zeile, die ihn einträgt. [`doctor --setup`](10-befehle.md#doctor-setup) und die Seite [setup](30-tui.md#setup) der TUI prüfen den Eintrag bei eingeschalteter Harness (`mcp crush`, `mcp opencode`, `mcp vibe`) und zeigen ihn zum Kopieren; geschrieben wird nichts. Der Skill lässt sich für alle drei nach [`~/.agents/skills`](../how-to/50-agenten-anbinden.md#als-skill-installieren) legen; die Zeile `skill` der Setup-Prüfung sagt je eingeschalteter Harness, ob sie ihn an einem ihrer Orte findet. Anleitung: [Archiv per MCP anbinden](../how-to/55-mcp-anbinden.md#andere-harnesses).
- **Mandant am Projekt-Gedächtnis** ([#589](https://github.com/seletz/total-recall/issues/589)): Die Regeln aus [`[[tenant]]`](20-konfiguration.md#tenant) und der `tenant` des Logins gelten auch für das Gedächtnis der Projekte. [`memory --tenant NAME`](10-befehle.md#memory) zeigt nur das eines Mandanten, auch mit `--history`, `--timeline` und `--grep`; die Tabelle hat die Spalte `TENANT`, JSON die Felder `tenant`, `tenant_source`, `review_reason` und `review_candidates`. `search --type memory --tenant` ist kein Fehler mehr, das MCP-Tool `memory` hat das Argument `tenant`. In der TUI hat der [Reiter `5 memory`](30-tui.md#mandanten) die Spalte und den Filter (`T` oder Klick auf `tenant:`).
- [`tenant recompute`](10-befehle.md#tenant-recompute) ordnet auch das Gedächtnis neu zu und meldet es in einer zweiten Zeile (JSON `memory_checked`, `memory_changed`).

### Geändert

- **Für Mitwirkende: kürzerer CI-Lauf** ([#622](https://github.com/seletz/total-recall/issues/622)). `mise run test:race` und die CI lassen das Paket `internal/screenshot` ohne Race-Detector laufen; mit ihm dauerte es in der CI rund 13 Minuten und lief ins Zeitlimit. `internal/store` testet die CI in einem eigenen Job. Am Programm ändert sich nichts.
- `reindex --actors` meldet gesetzte (`input kinds set`) und entfernte (`input kinds cleared`) Eingabearten getrennt; bisher zählte `set` auch die entfernten.

### Behoben

- Einlesen und [`reindex --actors`](10-befehle.md) stufen den ersten Prompt eines gestarteten Agenten jetzt gleich ein. Die Spawn-Erkennung nahm den zuletzt gesehenen Branch der Session; wechselte der Agent den Branch, wurde aus `automation` beim nächsten `reindex` `human` oder umgekehrt, und beim Einlesen hing das Ergebnis davon ab, wann das Transkript gelesen wurde. Jetzt zählt der Branch, auf dem der Prompt ankam (Claude Code und Cowork). ([#605](https://github.com/seletz/total-recall/issues/605))
- Ein [mit `--tenant` festgelegter MCP-Server](../how-to/55-mcp-anbinden.md#festlegen) zeigt kein Projekt-Gedächtnis eines anderen Mandanten mehr. Er entschied nur nach den Sessions des Projekts: Waren sie alle von Hand diesem Mandanten zugeordnet, die Regel das Gedächtnis aber einem anderen, war es zu sehen, ebenso Gedächtnis auf der Prüfliste. Jetzt muss auch der Mandant des Gedächtnisses passen; gegen ein Archiv vor Schema v18 startet der Server nicht. In keiner Version veröffentlicht. ([#588](https://github.com/seletz/total-recall/issues/588), [#589](https://github.com/seletz/total-recall/issues/589))
- [`handoff --tenant NAME`](10-befehle.md#handoff) gibt nur noch Gedächtnis aus, das selbst diesem Mandanten gehört. Waren alle Sessions eines Projekts von diesem Mandanten, kam auch Gedächtnis mit, das einem anderen Mandanten, keinem oder der Prüfliste zugeordnet war. Die ausgelassenen Dateien werden gezählt (JSON `memory.other_tenant`). `handoff --tenant` braucht jetzt Schema v18. In keiner Version veröffentlicht. ([#584](https://github.com/seletz/total-recall/issues/584), [#589](https://github.com/seletz/total-recall/issues/589))

## v1.19.0

Die Mistral Vibe CLI ist eine weitere Harness: einlesen, Hooks, Subagenten und Forks, `doctor`, in Kommandozeile und TUI. Dazu einige Fehlerbehebungen, vor allem `stats --tools --path` für Crush und OpenCode.

!!! note "Upgrade"
    **Kein neues Schema, kein `migrate`: Binaries aktualisieren genügt.**

    - **Wer Sessions von Crush im Archiv hat**, zieht die Argumente der Tool-Aufrufe einmal nach ([`reindex --tool-input`](10-befehle.md#reindex-tool-input)); [`[harness.crush]`](20-konfiguration.md#harness-crush) muss eingeschaltet sein. Erst sichern, dann zählen, dann ändern:

        ```sh
        total-recall backup
        total-recall reindex --tool-input --dry-run
        total-recall reindex --tool-input
        ```

    - **Vibe ist standardmäßig aus.** Wer Vibe nutzt, schaltet es mit `total-recall config set harness.vibe.enabled true` ein und trägt die Hooks ein: [Vibe anbinden](../how-to/29-vibe-anbinden.md).

### Neu

- **Sessions der Mistral Vibe CLI** ([#574](https://github.com/seletz/total-recall/issues/574)): Mit [`[harness.vibe]`](20-konfiguration.md#harness-vibe) `enabled = true` (Standard: aus) liest `ingest --all` alle Sessions von Vibe mit, Subagenten eingeschlossen, aus `$VIBE_HOME` oder `~/.vibe`; `homes` nennt mehrere Konten, ein eigenes `save_dir` von Vibe wird beachtet. Gelesen wird nur. Vibe speichert Tokens nur als Summe je Session: [`show`](10-befehle.md#show) und der Session-Kopf der TUI zeigen sie, in den Token-Summen von `stats` fehlen diese Sessions. Aufträge an Subagenten zählen nicht als eigene Eingabe. Sessions im alten Format von Vibe und aus anderen Werkzeugen importierte Nachrichten werden ausgelassen.
- **Hooks für Vibe** ([#575](https://github.com/seletz/total-recall/issues/575)): [`hooks print --harness vibe`](10-befehle.md#hooks-print) gibt die Einträge für `~/.vibe/hooks.toml` aus. Damit liest `total-recall` beim Start einer Session alles nach, nach jedem Turn die Session mit ihren Subagenten und am Ende noch einmal. [`doctor --setup`](10-befehle.md#doctor-setup) und die Seite [setup](30-tui.md#setup) der TUI prüfen den Eintrag (`hooks vibe`, `data vibe`) und zeigen ihn zum Kopieren; geschrieben wird er nie. Anleitung: [Vibe anbinden](../how-to/29-vibe-anbinden.md).
- **Subagenten, Forks und Rewind von Vibe** ([#576](https://github.com/seletz/total-recall/issues/576)): Subagenten hängen mit Namen an ihrer Eltern-Session. Ein Fork (`/branch`, oder ein Rewind in eine neue Session) ist eine eigene Session; [`show`](10-befehle.md#show) und der Session-Kopf der TUI nennen seine Herkunft (`forked from`, JSON `forked_from`), und die übernommenen Nachrichten zählen nur einmal. Löscht `/rewind` Nachrichten, behält das Archiv, was es schon hatte. Kompaktierungen und Zusammenfassungen zählen nicht als eigene Eingabe, `/cd` ändert weder Projekt noch Mandant einer Session.
- **`doctor` prüft Vibe** ([#577](https://github.com/seletz/total-recall/issues/577)): [`doctor --harness vibe`](10-befehle.md#doctor-vibe) meldet unbekannte Typen und Werte, fehlende Felder und Speicherformate, die der Adapter nicht liest, zählt die ausgelassenen Sessions und sagt, wenn Vibe keine Sessions speichert oder ein `save_dir` verlegt ist. `doctor --json` hat dafür in jedem Bericht zwei neue Felder, `skipped` und `notes`, bei den anderen Harnesses `{}` und `[]`. In der TUI prüft die Aktion `doctor` Vibe mit.
- **Vibe im Demo-Archiv und in der Anleitung** ([#578](https://github.com/seletz/total-recall/issues/578)): [Vibe anbinden](../how-to/29-vibe-anbinden.md) beschreibt jetzt auch Suchen, Lesen, Forks, Tokens und Auswerten in CLI und TUI, und [Datenschutz](../explanation/datenschutz.md#vibe) sagt, was aus Vibe archiviert wird und was nicht. Das synthetische Demo-Archiv enthält dafür vier Sessions von Vibe, darunter ein Subagent und ein Fork. `usage` und `tokens` des [Analyse-Tools](15-analyse.md#ohne-tokens) sagen bei Vibe wie bei Crush, warum die Tokens fehlen.
- **`stats --tools --path` kennt die Datei- und Befehls-Tools von Vibe** ([#574](https://github.com/seletz/total-recall/issues/574)): `file_system.*` und `process.start` zählen wie `Read`, `Edit` und `Bash`.

### Geändert

- **`session_usage` in `show --json` hat drei neue Felder** ([#574](https://github.com/seletz/total-recall/issues/574)): `input_tokens`, `cached_input_tokens` und `output_tokens`, bei Crush `null`. Bei Vibe sind dafür `cost`, `cost_scope`, `context_tokens` und `last_output_tokens` `null`; `tokens_scope` sagt, was die Zahlen sind.

### Behoben

- **`doctor` endete mit Exit 2: Typ `call-started`** ([#571](https://github.com/seletz/total-recall/issues/571)): Claude Code schreibt seit dem 17.12.2026 je Werkzeugaufruf einen Record `call-started` mit dem Namen und der Eingabe des Werkzeugs. [`doctor`](10-befehle.md#doctor) meldete ihn als unbekannten Record-Typ. Jetzt ist er ein bekannter Meta-Record. Die Eingabe steht zwar auch im Aufruf der Antwort, der Record wird aber meist vor diesem geschrieben: Bricht die Session dazwischen ab, ist er die einzige Kopie, darum wird er behalten. Archiviert war er schon vorher, mit der ganzen Zeile; `reindex` oder neu einlesen ist nicht nötig.
- **`stats --tools --path` übersah Crush und OpenCode** ([#582](https://github.com/seletz/total-recall/issues/582)): Die Vorgabe kannte nur die Tool-Namen von Claude Code und Vibe, und der Crush-Adapter speicherte statt Pfad oder Befehl das JSON der Argumente. Jetzt zählen auch `bash`, `edit`, `view`, `grep` und die übrigen [Datei- und Befehls-Tools](10-befehle.md#stats-tools) beider Harnesses, und Crush speichert Pfad oder Befehl wie Claude Code. Wer Sessions von Crush im Archiv hat, zieht sie einmal mit [`total-recall reindex --tool-input`](10-befehle.md#reindex-tool-input) nach (vorher zählen: `--dry-run`); neu einlesen ist nicht nötig, für OpenCode ist gar nichts zu tun.
- **TUI: Die Fußzeile der Seite Tenants nennt `g/G`** ([#569](https://github.com/seletz/total-recall/issues/569)): `g` / Pos1 und `G` / Ende sprangen schon an Anfang und Ende der Liste, die Fußzeile der Seite [tenants](30-tui.md#tenants) sagte es aber nicht. Jetzt steht dort `g/G top/bottom`, und die Hilfe (`?`) nennt beide Tasten.
- **TUI: Farbe an der Spitze gestapelter Balken** ([#602](https://github.com/seletz/total-recall/issues/602)): War die letzte Reihe an einem Tag 0, bekam die Spitze des Balkens trotzdem ihre Farbe. Jetzt trägt sie die Farbe der obersten Reihe mit einem Wert, in der [Statistik](30-tui.md) und in den Diagrammen der [Analyse-TUI](15-analyse.md). Die Zahlen waren richtig.
- **Analyse-TUI: Hinweis zu Sessions ohne Tokens abgeschnitten**: Bei `show tokens` schnitt ein 120 Spalten breites Terminal den Hinweis auf die [Sessions ohne Tokens](15-analyse.md#ohne-tokens) am Ende ab. Passt er nicht neben das Zeitfenster, steht er jetzt in einer eigenen Zeile.

## v1.18.0

!!! note "Upgrade"
    **Neues Schema v17: Nach dem Update der Binaries erst sichern, dann migrieren.** Bis zur Migration schreiben die Hooks nichts; es geht nichts verloren: Nach der Migration liest jeder Hook sein Transkript ab dem gespeicherten Lesestand weiter, und der Hook `SessionStart` (Beginn einer Session) liest mit `ingest --all` alles nach; wer nicht warten will, ruft `total-recall ingest --all` selbst auf ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)). Ein Live-Archiv wird nur so migriert, nie von selbst.

    1. `total-recall backup` sichert das Archiv.
    2. `total-recall migrate` hebt es von Schema v16 auf v17 (in der TUI: Ansicht Config, Seite actions, `migrate`). Die Migration fügt `sessions.assign_rev` an und schreibt nur die Zeilen von `sessions`, keine Events: Millisekunden (gemessen bei 1,9 GB: 6 ms, mit der Sicherungskopie 1,8 s).
    3. Optional, wenn [`doctor`](10-befehle.md#doctor) von verlinkten Quellen spricht: [`total-recall maintenance --merge-linked-sources`](10-befehle.md#merge-linked-sources), einmal.

    Ein [lokaler Leser](../how-to/56-lokaler-leser.md) (`total-recall serve`) braucht nichts zu ändern; er liest nach der Migration seltener Tage neu.

### Neu

- **Verlinkte Quellen zusammenführen** ([#558](https://github.com/seletz/total-recall/issues/558)): Teilte sich ein Konto den projects-Ordner über einen symbolischen Link, stand dasselbe Transkript bis v1.17.0 unter zwei Pfaden in `sources`. [`maintenance --merge-linked-sources`](10-befehle.md#merge-linked-sources) hängt Events und Meta-Records nach einem Backup an die Zeile, die `ingest --all` liest; verloren geht nichts. Das klappt auch, wenn der Link inzwischen ein eigener Ordner ist: Dann entscheidet der Inhalt der Transkripte. Kopierte Transkripte sind eigene Dateien und bleiben. [`doctor`](10-befehle.md#doctor) nennt die Zahl (`linked_sources` mit `--json`), in der TUI heißen die Aktionen [`merge sources (dry run)` und `merge sources`](30-tui.md#merge-sources).

### Geändert

- **Feinschliff der Mandanten** ([#548](https://github.com/seletz/total-recall/issues/548)): `tenant unset` ohne manuelle Zuordnung sagt in einer Zeile, dass nichts zu tun war (Exit 0, JSON unverändert). Subagents zeigen in `tenant review`, `sessions` und der TUI-Prüfliste eine eindeutige Kurz-ID (`agent-` und 8 Zeichen statt `agent-a0`). Sessions ohne Titel zeigen in den Listen `subagent of ELTERN-ID`, das Projekt oder `(untitled)`; Sessions ohne Startzeit `(no start)`. Ursache: Von ihnen kennt das Archiv nur Hilfssätze (`launched`, `history-suppression`) ohne Zeitpunkt, kein Event, kein Verzeichnis. In der [TUI-Prüfliste](30-tui.md#tenants) springen `g`/++home++ und `G`/++end++ an Anfang und Ende (neue Tasten `config_top`, `config_bottom`). Die JSON-Ausgaben und die Web-API ändern sich nicht.
- **`config set`, `config unset` und `config project` trennen eine hart verlinkte `config.toml` nicht mehr vom Original** ([#555](https://github.com/seletz/total-recall/issues/555)): Die Datei wurde über eine Temp-Datei und `rename` geschrieben, dabei bekam der Pfad einen neuen Inode, und eine zweite Kopie (etwa im Dotfiles-Verzeichnis) blieb still auf dem alten Stand. Hat die Datei mehr als einen Link, wird sie jetzt nach der Prüfung der neuen Fassung an Ort und Stelle überschrieben; die Sicherung `config.toml.bak` wird vorher geschrieben und bleibt bei einem Abbruch daneben liegen. Ein Symlink auf die Datei bleibt erhalten (die Zieldatei wird geschrieben), ein Symlink auf das Verzeichnis ebenso. Die Einstellungsseite der TUI schreibt über dieselbe Funktion. Eine Datei mit nur einem Link wird wie bisher atomar ersetzt.
- **Die Revision eines Tages in `/v1/worktime` steigt nur noch, wenn sich seine Arbeitszeit ändern kann** ([#561](https://github.com/seletz/total-recall/issues/561)): Bisher hob jede Änderung einer Session die Revision aller Tage, an denen sie Events hat, auch ein neues Ende oder ein neuer Titel. Eine Session, die über Wochen fortgesetzt wird, ließ einen [lokalen Leser](../how-to/56-lokaler-leser.md) so bei jeder neuen Nachricht Dutzende Tage neu lesen. Jetzt hebt eine neue Nachricht nur ihren eigenen Tag; einen Tag der Session heben nur noch ein Wechsel von Mandant oder Projekt (Arbeitsverzeichnis, Git-Root, Remote, bei Subagenten die Eltern-Session) und, wie bisher, Korrekturen der Akteure an diesem Tag. Dafür führt das Archiv je Session eine eigene Revision der Zuordnung, `sessions.assign_rev` (Schema v17, [Änderungszähler](40-schema.md#changed_rev)); bestehende Sessions beginnen mit ihrem `changed_rev`, darum verpasst kein Leser etwas. Revisionen steigen seltener, nie zu selten; ein Leser muss nichts ändern. Geänderte Regeln für Projekte heben weiterhin keine Revision, sondern `config_hash` in [`/v1/health`](17-web-api.md#health). `/v1/changes` bleibt, wie es ist: Dort zeigt ein neuer Titel die Session zu Recht erneut an.

### Behoben

- **`doctor` endete mit Exit 2: Typ `relocated`** ([#566](https://github.com/seletz/total-recall/issues/566)): Claude Code (gesehen mit 2.1.345) schreibt einen Record `relocated` mit der Session-ID und einem absoluten Pfad, ohne Zeitstempel und ohne Text, oft mehrfach je Datei. [`doctor`](10-befehle.md#doctor) meldete ihn als unbekannten Record-Typ. Jetzt ist er ein bekannter Meta-Record; Verzeichnis und Projekt der Session ändern sich dadurch nicht.

## v1.17.1

Eine Fehlerbehebung für alle, die neben Claude Code eine zweite Harness eingeschaltet haben, dazu eine kleine Erweiterung der Web-API. Kein neues Schema, keine Migration: Binaries aktualisieren genügt.

!!! note "Hooks von Claude Code mit mehreren Harnesses"
    Seit v1.14.0 scheiterte jeder Hook von Claude Code, sobald mehr als eine Harness eingeschaltet war (Claude Code und Crush, OpenCode oder Cowork). Das Log zeigte `no harness adapter for …`, der Hook las nichts. Verloren ging nichts: Die Daten kamen beim nächsten `SessionStart` nach, denn dieser Hook liest mit `ingest --all` alles ein. Bis dahin fehlten die neuesten Nachrichten in Suche, Statistik und TUI. Mit v1.17.1 liest jeder Hook wieder sofort. Zu tun ist nichts.

### Geändert

- **`/v1/tenants` nennt auch konfigurierte Mandanten ohne Session** ([#556](https://github.com/seletz/total-recall/issues/556)): Die Liste der [Web-API](17-web-api.md#tenants) nennt jetzt jeden Mandanten aus `[[tenant]]` und `tenant` in `[[account]]`, auch wenn noch keine Session zu ihm gehört, mit `sessions` 0, wie [`tenant list`](10-befehle.md#tenant-list). Ein Leser unterscheidet so einen frisch eingetragenen Mandanten von einem Tippfehler. Die Felder bleiben dieselben, die Liste ist nur länger.

### Behoben

- **Hooks von Claude Code lasen nichts, sobald eine zweite Harness eingeschaltet war** ([#551](https://github.com/seletz/total-recall/issues/551)): Seit v1.14.0 schrieb jeder Hook von Claude Code mit Crush, OpenCode oder Cowork daneben nur `no harness adapter for …` ins Log und las nichts. Der Adapter von Claude Code beanspruchte keine Pfade, und bei mehreren Harnesses fand das Transkript keinen Adapter. Die Sessions kamen erst mit `ingest --all` ins Archiv, das der `SessionStart`-Hook der nächsten Session ausführt. Mit einer einzigen Harness trat der Fehler nicht auf. Jetzt gehört Claude Code jedes Transkript in einem seiner projects-Ordner, auch wenn der Hook es über einen symbolischen Link nennt, etwa über den projects-Ordner eines Kontos mit eigenem `CLAUDE_CONFIG_DIR`, der auf `~/.claude/projects` zeigt. Das Archiv führt die Datei unter dem Namen, den `ingest --all` liest, und liest sie so nicht doppelt.
- **`doctor` endete mit Exit 2: Typ `api-request-route`** ([#552](https://github.com/seletz/total-recall/issues/552)): Claude Code schreibt ab Version 2.1.337 je API-Anfrage einen Record `api-request-route` mit dem Anbieter und der Art der Anmeldung, ohne Zeitstempel, ohne Text und ohne Geheimnis. [`doctor`](10-befehle.md#doctor) meldete ihn als unbekannten Record-Typ und endete mit Exit 2. Jetzt ist er ein bekannter Meta-Record. Einlesen und Hooks waren nicht betroffen; archiviert war er schon vorher, mit der ganzen Zeile.

## v1.17.0

Zwei Themen: mehrere Konten von Claude Code auf einem Rechner und Mandanten. Wer mehrere Logins mit eigenem Konfigurationsordner (`CLAUDE_CONFIG_DIR`) nutzt, kann jedem Konto einen eigenen projects-Ordner geben; total-recall liest alle und hält das Projekt-Gedächtnis je Ordner getrennt. **Mandanten** ordnen jede Session einem Auftraggeber zu, etwa einem Kunden oder `privat`, nach Regeln in der Konfiguration; Kommandozeile, TUI und MCP-Server werten nach ihnen aus und filtern nach ihnen. Die neue, nur lesende **Web-API** `total-recall serve` gibt Werkzeugen auf demselben Rechner, etwa einem persönlichen Assistenten, die Sessions und die Arbeitszeit je Mandant, ohne dass sie das Archiv öffnen. Alles davon ist optional: Wer keine Mandanten einträgt und nur ein Konto nutzt, migriert einmal und merkt sonst nichts.

!!! note "Upgrade"
    Neue Schemata v15 und v16. Nach dem Update der Binaries:

    1. `total-recall backup` sichert das Archiv.
    2. `total-recall migrate` hebt es von Schema v14 auf v16 (in der TUI: Ansicht Config, Seite actions, `migrate`). v15 baut die Tabelle der Gedächtnis-Projekte neu auf, v16 fügt Spalten und eine Tabelle für die Mandanten an; keine der beiden bewegt Sessions oder Events (gemessen bei 1,8 GB und 482 000 Events: v15 0,3 s, v16 7 ms, mit der Sicherungskopie 2,2 s). Bis dahin schreiben die Hooks nichts; es geht nichts verloren, der erste Hook danach liest alles nach ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)).
    3. **Ohne `[[tenant]]` ändert sich nichts.** Solange die Konfiguration weder `[[tenant]]` noch `tenant` in `[[account]]` nennt, ordnet total-recall keine Session zu; Befehle, Ausgaben und TUI bleiben, wie sie waren. Wer Mandanten will, trägt Regeln ein ([`[[tenant]]`](20-konfiguration.md#tenant)); das nächste Einlesen ordnet dann alle Sessions zu, auch die alten. Jede bekommt dabei eine neue Revision, darum lädt der nächste `total-recall-analytics build` die Sessions einmal neu.
    4. **Mehrere Konten mit eigenen Ordnern** (optional): Wer Konten mit eigenem `CLAUDE_CONFIG_DIR` nutzt, deren projects-Ordner ein Link auf `~/.claude/projects` ist, und ihnen eigene Ordner geben will, folgt [Mehrere Konten mit eigenen Ordnern](../how-to/21-mehrere-konten.md): erst die Ordner eintragen und alles einlesen, dann den Link durch einen Ordner ersetzen. Wer nichts ändert, für den bleibt alles, wie es war.
    5. **`serve` ist optional.** Die Web-API läuft nur, wenn man `total-recall serve` startet, standardmäßig auf einem Unix-Socket, den nur der eigene Benutzer öffnen kann; einen TCP-Port öffnet sie nur, wenn die Konfiguration ihn nennt. Anleitung: [Einen lokalen Leser anbinden](../how-to/56-lokaler-leser.md).

    Das Analyse-Tool braucht sonst nichts: `total-recall-analytics build` liest das Archiv nach der Migration wie bisher.

### Neu: mehrere Konten

- **Mehrere projects-Ordner für Claude Code** ([#530](https://github.com/seletz/total-recall/issues/530)): Ein Konto mit eigenem Konfigurationsordner (`CLAUDE_CONFIG_DIR`) hat seinen eigenen projects-Ordner. [`[harness.claude] projects_dirs`](20-konfiguration.md#projects_dirs) nennt weitere Ordner, [`projects_from_registry`](20-konfiguration.md#projects_from_registry) nimmt `<dir>/projects` jedes Logins aus `account_registry` dazu. `ingest --all`, jeder Hook und `doctor` gehen über alle, jeden Ordner einmal (ein Link auf einen schon gelesenen zählt nicht doppelt); die Sicherungskopien bearbeiteter Dateien kommen aus dem `file-history` neben dem jeweiligen Ordner. `doctor --setup` und die Seite setup der TUI nennen in `transcripts` alle Ordner und prüfen in einer Zeile `hooks <Konto>` die Hooks jedes weiteren Kontos. Anleitung: [Mehrere Konten mit eigenen Ordnern](../how-to/21-mehrere-konten.md).
- **Gedächtnis je projects-Ordner** ([#530](https://github.com/seletz/total-recall/issues/530), Schema v15): Hat dasselbe Projekt in den Ordnern zweier Konten ein Gedächtnis, sind das jetzt zwei Gedächtnisse mit eigenen Dateien und Fassungen. Bisher zog es bei jedem Lauf zwischen den Ordnern um und bekam abwechselnd die Fassung des einen und des anderen. [`memory`](10-befehle.md#memory) und der Reiter `5 memory` nennen das Konto in Klammern (`kompass (arbeit)`), `--project "kompass (arbeit)"` wählt es, das JSON hat das neue Feld `memory_root`; `M` aus einer Session öffnet das Gedächtnis im Ordner ihres Transkripts. `push` und `receive` tragen den Ordner mit.

### Neu: Mandanten

- **Mandanten je Session** ([#523](https://github.com/seletz/total-recall/issues/523), Schema v16): Jede Session kann einem Mandanten gehören. Regeln [`[[tenant]]`](20-konfiguration.md#tenant) ordnen nach Repo-Pfad, Remote-URL oder Projekt zu (Muster wie bei `[[project]]`), `tenant` in [`[[account]]`](20-konfiguration.md#account) gibt den Standard je Login; eine Regel geht vor. Passen Regeln verschiedener Mandanten oder passt nichts, bekommt die Session keinen Mandanten, sondern steht auf einer **Prüfliste** (`ambiguous`, `no_match`), bis jemand sie zuordnet; einen Standard-Mandanten gibt es bewusst nicht. Das Einlesen ordnet zu und speichert den Mandanten in der Session; wechselt er, hält das Archiv einen Austrittsvermerk fest. Im Pool übernimmt die Zentrale den Mandanten vom Host. Warum das so gebaut ist: [Mandanten und lokale Leser](../explanation/mandanten-leser.md).
- **Mandanten auf der Kommandozeile** ([#524](https://github.com/seletz/total-recall/issues/524)): [`tenant list`](10-befehle.md#tenant-list) zeigt die Mandanten mit ihren Sessions und die Prüfliste, [`tenant review`](10-befehle.md#tenant-review) die Sessions der Prüfliste mit Grund und Kandidaten, [`tenant set` und `unset`](10-befehle.md#tenant-set) ordnen von Hand zu (keine Regel und keine Neuberechnung ändert eine Zuordnung von Hand), [`tenant recompute`](10-befehle.md#tenant-recompute) ordnet nach einer Änderung der Regeln alle neu zu. `sessions`, `search`, `timeline` und `stats` filtern mit `--tenant`, `stats --by tenant` teilt nach Mandanten (die Schlüssel ergeben die Summe). `sessions --json` hat `tenant`, `tenant_source`, `review_reason` und `review_candidates`, `show` nennt den Mandanten.
- **Arbeitszeit und Arbeitstag je Mandant** ([#527](https://github.com/seletz/total-recall/issues/527), [#546](https://github.com/seletz/total-recall/issues/546)): [`stats --worktime`](10-befehle.md#stats-worktime) und [`stats --workday`](10-befehle.md#stats-workday) nehmen `--tenant` (`--workday` auch mit `--blocks` und `--projects`). Es wird erst gefiltert, dann gerechnet: Nur die Nachrichten in den Sessions des Mandanten bilden die Zeitlinie, so dass die Zeit eines Kunden nicht von den Nachrichten eines anderen abhängt. Darum ergeben die Mandanten zusammen nicht die Arbeitszeit ohne Filter ([nicht additiv](../explanation/mandanten-leser.md#die-zeit-je-mandant-ist-nicht-additiv), mit Beispiel). Bei `--workday` nennt die Kopfzeile den Mandanten, das JSON hat das neue Feld `tenant` (ohne `--tenant` `null`).
- **Mandanten in der TUI** ([#524](https://github.com/seletz/total-recall/issues/524), [#540](https://github.com/seletz/total-recall/issues/540)): Die Config-Ansicht hat die Seite [Tenants](30-tui.md#tenants) mit den Mandanten, der Prüfliste (Grund und Kandidaten) und den Zuordnungen von Hand; ++enter++ ordnet eine Session von Hand zu (die Kandidaten zuerst, `other…` für einen anderen Namen), `x` gibt sie an die Regeln zurück, beides nach einer Rückfrage. Bei anstehender Migration oder laufender Wartung schreibt die Seite nicht und sagt warum. Die Seiten actions und setup rücken dadurch um eine Stelle nach rechts. Auf einem Archiv mit Mandanten hat die Statistik die Dimension `tenant` (`t`) und den Filter `tenant:` (`T`), die Suche und die Aktivität den Filter `tenant:` (`T`); die Session-Treffer und der Kopf einer Session nennen den Mandanten, die Tagesansicht rechnet die Zeit wie `stats --worktime --tenant`. Beschreibung: [Mandanten in der TUI](30-tui.md#mandanten).
- **Mandanten im MCP-Server** ([#524](https://github.com/seletz/total-recall/issues/524)): Die Tools `sessions`, `search`, `stats` und `timeline` nehmen das Argument `tenant` (`stats` auch mit `workday`), `stats` kennt `by: tenant` ([MCP-Server anbinden](../how-to/55-mcp-anbinden.md)). Die Tabelle dort nennt jetzt auch `host`, das die Tools seit v1.15.0 nehmen.

### Neu: Web-API für lokale Leser

- **`total-recall serve`** ([#525](https://github.com/seletz/total-recall/issues/525), [#528](https://github.com/seletz/total-recall/issues/528), Teil von [#522](https://github.com/seletz/total-recall/issues/522)): [`serve`](10-befehle.md#serve) beantwortet HTTP-Anfragen mit JSON unter `/v1`, für Werkzeuge auf demselben Rechner. Es öffnet das Archiv nur lesend und läuft über `maintenance` und `migrate` hinweg (bis zur Migration antwortet es `503 schema`). Standard ist ein Unix-Socket mit den Rechten `0600` ([`[serve] socket`](20-konfiguration.md#serve)). Nur wenn die Konfiguration es nennt, hört es zusätzlich auf einem TCP-Port einer Loopback-Adresse ([`[serve] listen`](20-konfiguration.md#serve)), dann mit Token (`total-recall serve token` schreibt es in eine Datei mit Modus `0600`) und strenger Prüfung des `Host`-Headers, damit keine Webseite im Browser die API über einen Umweg erreicht. Nachrichten und Rohzeilen gibt die API nicht heraus. Fehler kommen als `{"error":{"kind","message"}}` mit festem Status je Art.
- **Endpunkte** ([#526](https://github.com/seletz/total-recall/issues/526), [#527](https://github.com/seletz/total-recall/issues/527)): [`GET /v1/health`](17-web-api.md#health) nennt Version, Schema, Archiv-ID, Änderungszähler, Zeitzone, Tagesgrenze, die angebotenen Endpunkte und `config_hash`, eine Prüfsumme über die Teile der Konfiguration, die Antworten formen: Ändert sie sich, liest ein Leser von vorn. [`GET /v1/tenants`](17-web-api.md#tenants) zählt die Sessions je Mandant, der Prüfliste und die nicht zugeordneten (nur mit konfigurierten Mandanten). [`GET /v1/changes`](17-web-api.md#changes) liefert die Sessions eines Mandanten (oder der Prüfliste) in Seiten mit Cursor: `upsert` für jede neue oder geänderte Session (auch durch neue Events), `remove`, wenn sie den Mandanten verließ. [`GET /v1/worktime`](17-web-api.md#worktime) liefert die Arbeitszeit eines Mandanten je Tag und Projekt wie `stats --worktime --tenant`, je Tag mit einer Revision, an der ein Leser erkennt, welche Tage er neu laden muss. Ein Projekt trägt `project_key` (Name der `[[project]]`-Regel, sonst der Pfad) und `project_source` (`rule`, `git_root`, `cwd`).
- **Austrittsvermerke aufräumen** ([#526](https://github.com/seletz/total-recall/issues/526)): Die Vermerke, an denen ein Leser sieht, dass eine Session einen Mandanten verließ, laufen nicht ab. Nur [`maintenance --prune-tenant-exits REV`](10-befehle.md#prune-tenant-exits) räumt sie auf, nach einem Backup; ein Leser mit älterem Cursor bekommt danach `410 cursor_expired` und liest von vorn.
- **Doku** ([#529](https://github.com/seletz/total-recall/issues/529)): die Referenz [Web-API](17-web-api.md), die Erklärung [Mandanten und lokale Leser](../explanation/mandanten-leser.md) (warum der Mandant gespeichert wird, Prüfliste statt Standard, Revisionen, Austrittsvermerke, Cursor, die Revision je Tag der Arbeitszeit, `config_hash`) und die Anleitung [Einen lokalen Leser anbinden](../how-to/56-lokaler-leser.md), alles mit echter Ausgabe gegen das Demo-Archiv.

### Demo-Archiv

- Ein zweites Konto `arbeit` mit eigenem Gedächtnis von kompass (ohne Sessions; die Zahlen von Sessions und Events bleiben).
- Mandanten `acme`, `globex`, `privat` und `hooli` (ohne Session), dazu ein mehrdeutiger und ein ungeklärter Chat auf der Prüfliste. Neue Screenshots der Seiten setup und Tenants, des Gedächtnisses eines Kontos und der Filter nach Mandanten.

### Behoben

- **Aktivität: Host-Filter zeigte die Tage aller Hosts** ([#540](https://github.com/seletz/total-recall/issues/540)): Auf dem zentralen Archiv eines Pools (experimentell) zeigte die Aktivität nach `H` die Tage aus dem Zwischenspeicher, also die aller Hosts, obwohl `host:` einen Host nannte. Der Zwischenspeicher trennt die Tage jetzt nach Filter.

## v1.16.0

Zwei neue Quellen für das Archiv und eine Fehlerbehebung beim Projekt-Gedächtnis. `total-recall` liest jetzt auch die Sessions von **Cowork**, dem Agentenmodus von Claude Desktop, soweit Claude Desktop sie lokal abgelegt hat, und importiert den **Datenexport von claude.ai**: So kommen auch Chats aus claude.ai und Sessions von Cowork, die in der Cloud liefen, ins Archiv, durchsuchbar und in der Statistik wie die von Claude Code. Beides geschieht nur, wenn man es einschaltet oder aufruft. Das neue Schema v14 behebt einen Fehler, durch den ein Lauf unter einem zweiten Konto das Gedächtnis aller übrigen Projekte als gelöscht markierte. Wer nur Claude Code nutzt, migriert einmal und merkt sonst nichts davon.

!!! note "Upgrade"
    Neues Schema v14. Nach dem Update der Binaries:

    1. `total-recall backup` sichert das Archiv.
    2. `total-recall migrate` hebt es von Schema v13 auf v14 (in der TUI: Ansicht Config, Seite actions, `migrate`). Die Migration fügt nur eine Spalte an und dauert Millisekunden (gemessen: 1 ms; mit der Sicherungskopie 2,3 s bei 1,6 GB). Bis dahin schreiben die Hooks nichts; es geht nichts verloren, der erste Hook danach liest alles nach ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)).
    3. **Cowork** (optional, macOS und Windows): `total-recall config set harness.cowork.enabled true` schaltet es ein ([`[harness.cowork]`](20-konfiguration.md#harness-cowork)), `total-recall ingest --all` liest die Sessions. `total-recall doctor --setup` zählt in der Zeile `data cowork`, wie viele Sessions ein lokales Transkript haben. Anleitung: [Cowork-Sessions einlesen](../how-to/27-cowork-einlesen.md).
    4. **claude.ai-Export** (optional): den Export in claude.ai anfordern (Einstellungen, Datenschutz, Daten exportieren), dann `total-recall import claude-ai ~/Downloads/data-….zip`; `--projects DATEI` ordnet die Chats Ordnern zu. Anleitung: [claude.ai-Export importieren](../how-to/28-claude-ai-export.md).

    Das Analyse-Tool braucht nichts: Der nächste `total-recall-analytics build` lädt die neuen Sessions mit.

### Neu

- **Cowork als weitere Harness** ([#494](https://github.com/seletz/total-recall/issues/494), [#496](https://github.com/seletz/total-recall/issues/496)–[#499](https://github.com/seletz/total-recall/issues/499)): Claude Desktop hat die Sessions von Cowork eine Zeit lang lokal abgelegt, mit Transkripten im Format von Claude Code. `total-recall` archiviert sie als Harness `cowork`, nur lesend. Eine Session bekommt den Titel aus Claude Desktop und als Projekt den Ordner, den man mit ihr verbunden hat (nicht den Pfad in der virtuellen Maschine von Cowork); Subagenten und das Gedächtnis der Session kommen mit. Standardmäßig aus, einschalten mit [`[harness.cowork] enabled = true`](20-konfiguration.md#harness-cowork). Cowork ruft keine Hooks auf: Die Sessions liest `ingest --all` und jeder `SessionStart`-Hook von Claude Code. Neuere Sessions laufen in der Cloud und haben kein lokales Transkript; für sie gibt es den Export von claude.ai. `doctor --setup` und die Seite setup der TUI haben dafür die Zeile `data cowork`, `doctor --harness cowork` prüft das Format. Anleitung: [Cowork-Sessions einlesen](../how-to/27-cowork-einlesen.md).
- **Import des claude.ai-Exports** ([#500](https://github.com/seletz/total-recall/issues/500)): Der neue Befehl [`total-recall import claude-ai EXPORT`](10-befehle.md#import) liest den Datenexport von claude.ai ein (die ZIP-Datei, den entpackten Ordner oder `conversations.json`). Jeder Chat wird eine Session der Harness `claude-ai`, jede Nachricht ein Event; den Text angehängter Dokumente archiviert er mit, von hochgeladenen Bildern enthält der Export nur den Namen. Derselbe Export noch einmal ändert nichts, ein späterer bringt nur das Neue, auch in fortgesetzten Chats. Das Format des Exports ist nicht dokumentiert: `doctor --harness claude-ai` meldet Felder und Inhaltstypen, die `import` nicht kennt (in `doctor --json` das neue Feld `unknown_fields`). Anleitung: [claude.ai-Export importieren](../how-to/28-claude-ai-export.md).
- **Projekte für Chats aus claude.ai** ([#501](https://github.com/seletz/total-recall/issues/501)): Ein Chat hat kein Arbeitsverzeichnis. Ohne Zuordnung zählt ein Chat eines Projekts in claude.ai unter `/claude.ai/<Projektname>`, einer ohne Projekt unter `/claude.ai`. [`import claude-ai --projects DATEI`](10-befehle.md#import) ordnet Chats je Chat, Projekt-UUID oder Projektname einem Ordner zu, auch schon importierte; eine [`[[project]]`](20-konfiguration.md#project)-Definition tut dasselbe jederzeit ohne neuen Import.
- **`total-recall-analytics --version`** ([#489](https://github.com/seletz/total-recall/issues/489)): Wie bei `total-recall` gibt `--version` (kurz `-v`) dasselbe aus wie der Befehl [`version`](15-analyse.md#version); bisher war die Option unbekannt.
- **Demo-Archiv und Doku** ([#499](https://github.com/seletz/total-recall/issues/499), [#502](https://github.com/seletz/total-recall/issues/502)): Das synthetische Demo-Archiv enthält drei Sessions von Cowork (eine mit Subagent und Gedächtnis) und drei importierte Chats aus claude.ai, zusammen jetzt 951 Sessions und 22 026 Events. Zwei neue Anleitungen, die Referenz von CLI, Konfiguration und TUI und die Screenshots zeigen beides.

### Behoben

- **Gedächtnis bei mehreren Konten** ([#495](https://github.com/seletz/total-recall/issues/495)): Ein Lauf über ein anderes Transkript-Verzeichnis, etwa ein Hook unter einem zweiten Konto mit eigenem `CLAUDE_CONFIG_DIR` oder ein Einlesen mit einer zweiten Konfiguration, markierte das [Projekt-Gedächtnis](10-befehle.md#memory) aller übrigen Projekte als gelöscht; der nächste normale Lauf legte es als neue Fassung wieder an. Jetzt merkt sich das Archiv je Projekt das Verzeichnis und löscht nur dort; ein symbolischer Link auf denselben Ordner zählt als derselbe Ordner. Dafür ist Schema v14 da (siehe Upgrade). Falsche Löschungen von früher bleiben in der Historie (`memory --timeline`), der aktuelle Stand stimmt. Wer `store_memory = false` nur deshalb gesetzt hatte, kann es wieder einschalten.
- **`doctor --harness cowork` endete mit Exit 2** ([#517](https://github.com/seletz/total-recall/pull/517)): Ältere Versionen von Claude Code (2.1.34 bis 2.1.63) schrieben je Hook-Lauf einen Record `progress`, auch in die Transkripte von Subagenten alter Sessions von Cowork. [`doctor`](10-befehle.md#doctor) meldete ihn als unbekannten Record-Typ. Jetzt ist er ein bekannter Meta-Record; archiviert war er schon vorher, mit der ganzen Zeile.
- **`memory --history`: welches Projekt?** ([#511](https://github.com/seletz/total-recall/issues/511)): Liegt eine Datei in mehreren Projekten gleichen Namens, etwa in einem Repository und seinem Worktree, nannte der Fehler nur „several projects (kompass, kompass)“, und auch der Pfad als `--project` blieb mehrdeutig, weil der Worktree dasselbe Git-Root hat. Jetzt nennt der Fehler die Projekte mit Pfad (bei zwei Harnesses im selben Ordner mit dem Schlüssel), und ein genauer Treffer auf Pfad oder Schlüssel geht bei [`memory --project`](10-befehle.md#memory) vor.
- **`memory --project` mit Schrägstrich am Ende** ([#517](https://github.com/seletz/total-recall/pull/517)): Ein Pfad mit abschließendem `/`, wie ihn die Vervollständigung der Shell anhängt, fand kein Projekt (`not_found`). Jetzt wird `--project` wie ein Pfad bereinigt: `~/src/kompass/` wählt dasselbe Projekt wie `~/src/kompass`.
- **`receive`: „for 1 host“** ([#491](https://github.com/seletz/total-recall/issues/491)): Die Startzeile von [`receive`](10-befehle.md#receive) (experimenteller Live-Abgleich) schrieb bei einem Host „for 1 hosts“, jetzt „for 1 host“; ebenso die Warnung zur Hosts-Datei.
- **Demo-Archiv: Gedächtnis zur richtigen Zeit beobachtet** ([#515](https://github.com/seletz/total-recall/issues/515)): Im Demo-Archiv hatten die Gedächtnis-Dateien aller Projekte außer kompass als Beobachtungszeit (`OBSERVED` bei `memory --history`) den 12.10.2026, teils vor ihrer Änderung. Jetzt sieht sie erst der Lauf zur Demo-Zeit (2.11.2026). Nur das Demo-Archiv war betroffen, nicht das Einlesen echter Gedächtnisse.

## v1.15.0

Ein neues Schema für Pools aus mehreren Rechnern und zwei Fehlerbehebungen. Schema v13 merkt sich, von welchem Rechner eine Session stammt; das braucht der Live-Abgleich, bei dem jeder Rechner laufend an eine Zentrale liefert, statt einmal am Tag ein Backup in den [Pool-Ordner](../how-to/69-pool-verzeichnis.md) zu legen. Der Live-Abgleich ist enthalten, aber noch experimentell und abgeschaltet. Wer ihn nicht nutzt, migriert einmal und merkt sonst nichts davon: Befehle, Ausgaben und TUI auf einem einzelnen Rechner bleiben, wie sie waren.

!!! note "Upgrade"
    Neues Schema v13. Nach dem Update der Binaries:

    1. `total-recall backup` sichert das Archiv.
    2. `total-recall migrate` hebt es von Schema v12 auf v13 (in der TUI: Ansicht Config, Seite actions, `migrate`). Die Migration kopiert nur die Tabellen `sources` und `memory_projects` und dauert auch bei großen Archiven nur Sekundenbruchteile (gemessen: 0,2 s bei 1,3 GiB und 369 000 Events). Bis dahin schreiben die Hooks nichts; es geht nichts verloren, der erste Hook danach liest alles nach ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)).
    3. Der Live-Abgleich ist **experimentell**: `push` und `receive` laufen nur mit der Umgebungsvariable `TOTAL_RECALL_EXPERIMENTAL=sync` und stehen nicht in der Hilfe; Format und Optionen können sich bis zur Freigabe ändern. Wer ihn schon ausprobiert, aktualisiert **zuerst die Zentrale**, dann die Hosts: Die Zentrale lehnt Lieferungen eines neueren Schemas ab, die Hosts liefern nach dem Update nach.

### Schema v13

- **Herkunft im Pool** ([#432](https://github.com/seletz/total-recall/issues/432)): Ein Archiv kann jetzt Sessions mehrerer Rechner halten. `sessions.host` nennt den Host, von dem eine Session in ein zentrales Archiv kam (leer: auf diesem Rechner eingelesen). `sources` und `memory_projects` sind je Host eindeutig, weil Transkripte und Projektschlüssel auf jedem Host eines Pools gleich heißen. Neu sind `push_state` (bestätigter Stand des Pushs, bisher eine Datei `push-*.json` neben der DB; der nächste Push übernimmt sie und löscht sie nach dem ersten Erfolg) und `pool_hosts` (auf der Zentrale: je Host Lieferungen, Konflikte, Uhrenabweichung). Eine Session, die schon ein anderer Host geliefert hat, zählt jetzt als Konflikt; ihre Zeilen werden nicht geschrieben. Siehe [Herkunft im Pool](40-schema.md#herkunft).

### Experimentell: Live-Abgleich eines Agenten-Pools

Noch nicht freigegeben und nur mit `TOTAL_RECALL_EXPERIMENTAL=sync` nutzbar. Jeder Rechner (Host) schickt nach jedem Hook, was neu ist, über HTTPS an eine Zentrale (`total-recall push`); dort nimmt `total-recall receive` die Lieferungen an und schreibt sie in ein Archiv, das den ganzen Pool hält. Auf diesem zentralen Archiv wirken alle Lesebefehle, die TUI und das Analyse-Tool über alle Rechner. Anleitung: [Agenten-Pool live abgleichen](../how-to/71-pool-live.md).

- **Lesen je Host** ([#439](https://github.com/seletz/total-recall/issues/439)): In einem zentralen Archiv hält `--host HOST` in `sessions`, `search`, `timeline` und `stats` die Sessions eines Hosts; `stats --by host` teilt die Reihe nach Hosts, die Hosts ergeben zusammen die Summe. Eine hier eingelesene Session gehört zum Host des Archivs selbst. `sessions --json` hat den neuen Schlüssel `host`, `show` nennt den Host einer Session, die von einem anderen Host kam; im MCP haben `search`, `sessions`, `stats` und `timeline` das Argument `host`.
- **Demo-Zentrale** ([#443](https://github.com/seletz/total-recall/issues/443)): `mise run demo:pool` legt neben den Archiven der beiden Demo-Hosts und `all.db` jetzt `central.db` an, das zentrale Archiv, in das beide Hosts mit `push` geliefert haben (im selben Prozess, ohne Netz). Es hat genau die Zahlen von `all.db`; Tests und Screenshots der Pool-Ansichten nutzen es.
- **TUI im Pool** ([#440](https://github.com/seletz/total-recall/issues/440)): Auf einem zentralen Archiv mit mehreren Hosts hat die Suche den Filter `host` (`H` oder Klick), die Statistik die Aufteilung nach Host (`o` oder Klick auf `host`), die Aktivität einen Host-Filter (`H` oder Klick), und der Kopf einer Session nennt ihren Host. Die neue Config-Seite `pool` zeigt auf einem Host den Push (Ziel, letzter Push, bestätigter Stand, Rückstand, Fehlschläge) und auf der Zentrale je Host zuletzt gesehen, letzte Lieferung, Lieferungen, Events, Konflikte und Uhrenabweichung. Auf einem Archiv mit nur einem Host und ohne Live-Abgleich bleibt die TUI, wie sie war.
- **`status` und `doctor` kennen den Live-Abgleich** ([#441](https://github.com/seletz/total-recall/issues/441)): `status` zeigt je Ziel den letzten Push, den Rückstand und Fehlschläge (`push`), auf der Zentrale je Host zuletzt gesehen, Lieferungen, Konflikte und Uhrenabweichung (`pool host`); in `status --json` die neuen Felder `pushes`, `pool_hosts` und `sync_findings`. `doctor` meldet als Befund (Exit-Code 2): Pushes, die scheitern, Zeilen, die seit einem Tag nicht geliefert wurden, und auf der Zentrale Hosts mit Konflikten oder einer Uhr, die mehr als 30 s abweicht (`sync_findings` in `doctor --json`). Ohne Live-Abgleich ändert sich an beiden nichts.
- **Analyse-Tool liest das zentrale Archiv** ([#442](https://github.com/seletz/total-recall/issues/442)): `total-recall-analytics build` auf einem zentralen Archiv gibt jedem Event den Host, von dem seine Session kam, statt alles dem Host der Zentrale zuzuschreiben; `usage --by host`, `--host` und die Views trennen die Hosts wie beim Pool aus Backups, und je Host stimmen die Zahlen mit `stats --json --host` überein.
- **Doku** ([#444](https://github.com/seletz/total-recall/issues/444)): Anleitung „Agenten-Pool live abgleichen“ (Zentrale, Host, Prüfen, Auswerten, Dienste für systemd und launchd), Referenz für `push`, `receive`, `receive host`, `receive import`, `--host`, `stats --by host`, `[central]` und `TOTAL_RECALL_EXPERIMENTAL`, die TUI mit mehreren Hosts und die Config-Seite pool mit Screenshots, Hooks und Datenschutz.

### Behoben

- **`backup` ohne Archiv** ([#468](https://github.com/seletz/total-recall/issues/468)): Fehlt das Archiv, meldet `backup` jetzt wie `status` einen Fehler der Art `db` statt `internal`, mit derselben Meldung samt Hinweis auf `total-recall ingest --all`; ebenso, wenn sich das Archiv nicht öffnen lässt.
- **`push` zählte Sessions mehrfach:** Eine Session, deren Events in mehreren Changesets reisten, zählte in der Zusammenfassung von `push` (Zeile `sessions`, `--json` `summary.sessions`) einmal je Changeset; beim ersten Push eines großen Archivs standen dort etwa 1 246 statt 643 Sessions. Jetzt zählt jede Session einmal. Was die Zentrale empfängt, war nie betroffen.

## v1.14.0

Zwei weitere Harnesses und ein Archiv, das seine Änderungen mitzählt. `total-recall` archiviert jetzt auch die Sessions von [Crush](../how-to/25-crush-anbinden.md) und [OpenCode](../how-to/26-opencode-anbinden.md), mit Suche, Session-Ansicht und Statistik wie bei Claude Code; `doctor --setup` und die Seite setup der TUI prüfen die Anbindung jeder eingeschalteten Harness. Das neue Schema v12 zählt jede Änderung im Archiv: Das Analyse-Tool lädt damit auch Sessions neu, die sich ohne neues Event geändert haben (etwa nach `reindex --actors`), liest das Archiv dafür schneller und startet `build` auf Wunsch aus seiner TUI. `backup --json` nennt beim Konflikt im Pool die lokale Kopie. Ein Live-Abgleich mehrerer Hosts mit einer Zentrale ist enthalten, aber noch experimentell und abgeschaltet.

Die neuen Harnesses sind standardmäßig aus: Wer nur Claude Code nutzt, merkt von ihnen nichts. Einschalten und einrichten beschreiben die Anleitungen [Crush anbinden](../how-to/25-crush-anbinden.md) und [OpenCode anbinden](../how-to/26-opencode-anbinden.md).

!!! note "Upgrade"
    Neues Schema v12. Nach dem Update der Binaries:

    1. `total-recall backup` sichert das Archiv.
    2. `total-recall migrate` hebt es von Schema v11 auf v12. Die Migration schreibt keine Zeile um und dauert Sekunden. Bis dahin schreiben die Hooks nichts; es geht nichts verloren ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)).
    3. Wer das Analyse-Tool nutzt: einmal `total-recall-analytics build --full`, beim Pool nach dem nächsten Backup `build --pool --full`. Danach lädt ein normaler `build` neue und geänderte Sessions von selbst.

### Neu

- **Das Analyse-Tool sieht Änderungen ohne neues Event** ([#419](https://github.com/seletz/total-recall/issues/419)): Nach `total-recall reindex --actors` oder einem nachgetragenen Git-Root sah ein normaler `total-recall-analytics build` nichts, weil er nur Sessions mit neuen Events lud; es half nur `build --full`. Jetzt zählt das Archiv seine Änderungen mit ([Änderungszähler](40-schema.md#changed_rev), Schema v12), und `build` lädt die geänderten Sessions von selbst neu. Eine eigene Zeile sagt es: `archive changes: 102 sessions reloaded for changed rows (revision 0..108)`. `status` zeigt in der neuen Spalte `CHANGED`, wie viele Sessions der nächste `build` deswegen neu lädt. Muss `build` alles laden, weil er nicht wissen kann, was sich geändert hat (erster Lauf nach der Migration, gelöschte Zeilen, eine ältere Kopie des Archivs), nennt eine Zeile `full load:` den Grund. Neu in `build --json`: `full_reason`, `rev_from`, `rev_to`, `changed_sessions`; in `status --json`: `archive_rev`, `changed_sessions`. Siehe [Geänderte Sessions](15-analyse.md#geanderte-sessions). Das gilt auch für Subagenten, deren Eltern-Session erst nach ihnen ins Archiv kommt: Sie übernehmen dann deren Projekt und Login. Derselbe Zähler ist die Grundlage für den späteren Abgleich mit einer zentralen Datenbank ([#369](https://github.com/seletz/total-recall/issues/369)).
- **Analyse-TUI: offener build in der Kopfzeile**: Die Kopfzeile von `total-recall-analytics tui` nennt, was der nächste `build` laden würde (neue Events, geänderte Sessions, wie `status`), und startet ihn mit `B` oder einem Klick auf den Hinweis; danach lädt die Ansicht neu. Siehe [TUI](15-analyse.md#tui).
- **Crush-Hooks in der `crushrc`:** `hooks print --harness crush --crushrc` gibt die Hooks als Zeilen für Crushs Shell-Konfiguration aus. `doctor --setup` und die Seite setup lesen `crush.json` und `crushrc` zusammen wie Crush, nennen die Datei, die es gibt, und bieten bei einer `crushrc` die Zeilen in deren Syntax an; Event-Namen zählen wie bei Crush ohne Rücksicht auf Groß- und Kleinschreibung und Unterstriche (`session_start`). Siehe [Hooks eintragen](../how-to/25-crush-anbinden.md#3-hooks-eintragen).
- **Crush als zweite Harness** ([#429](https://github.com/seletz/total-recall/issues/429)): `total-recall` archiviert jetzt auch die Sessions von [Crush](https://github.com/charmbracelet/crush), geprüft mit Crush v0.104.0. Crush legt je Projekt eine SQLite-Datenbank `.crush/crush.db` an; `total-recall` findet sie über `projects.json` im Datenverzeichnis von Crush und öffnet sie nur lesend, auch während Crush läuft. Nachrichten, Tool-Aufrufe und -Ergebnisse, `!`-Befehle, Berichte von Subagenten und angehängte Bilder landen wie bei Claude Code im Archiv, mit Harness `crush`; eine Antwort, die Crush noch streamt, kommt beim nächsten Lauf. Standardmäßig aus: einschalten mit `total-recall config set harness.crush.enabled true`, Hooks für `~/.config/crush/crush.json` gibt `total-recall hooks print --harness crush` aus, `total-recall doctor --harness crush` prüft auf Format-Drift. Neue Schlüssel [`[harness.crush]`](20-konfiguration.md#harness-crush) `enabled` und `data_dir`. Crush speichert keine Tokens je Nachricht, deshalb zählen Crush-Sessions in den Token-Summen nicht (siehe den nächsten Punkt). Anleitung: [Crush anbinden](../how-to/25-crush-anbinden.md).
- **Kosten und Tokens von Crush-Sessions** ([#446](https://github.com/seletz/total-recall/issues/446)): Crush hält je Session nur die Kosten (Summe der Session) und die Tokens des letzten Schritts fest (Kontext und Ausgabe, bei jedem Schritt überschrieben), keine Tokens je Nachricht. `show` zeigt die drei Zahlen im Kopf einer Crush-Session, jeweils beschriftet (`cost … (sum of the session, Crush)`, `context …`/`last output … (last step, Crush)`), im JSON als neues Feld `session_usage` (`null` bei anderen Harnesses); die TUI zeigt sie im Kopf der Session. `stats --tokens` nennt nach den Tabellen je Harness die Sessions mit Agenten-Events, aber ohne Tokens je Event, `stats --json` als `tokens.without_event_tokens`; das Analyse-Tool tut dasselbe bei `usage` und `tokens` (mit `--json` auf stderr) und bei der Kennzahl `tokens` der TUI. Eine frühere Fassung dieser Doku nannte die Token-Zahlen von Crush Summen der Session; das stimmt nicht, nur die Kosten sind eine Summe. Siehe [Kosten und Tokens](../how-to/25-crush-anbinden.md#kosten-und-tokens).
- **Crush: bearbeitete Dateien und späte Titel** ([#455](https://github.com/seletz/total-recall/issues/455)): Die Fassungen der Dateien, die Crush je Session festhält, kommen wie die Datei-Historie von Claude Code ins Archiv (nach `ingest.store_file_history`) und sind mit `search --type file` und in der TUI unter dem Typ `file` zu finden. Titel und Kosten, die Crush nach der letzten Nachricht in eine Session schreibt, übernimmt der nächste Lauf jetzt auch ohne neue Nachricht. Nach dem Update liest der erste Lauf die Dateifassungen aller Crush-Projekte einmal nach, Nachrichten liest er nicht erneut. Siehe [Bearbeitete Dateien](../how-to/25-crush-anbinden.md#dateien).
- **Setup-Prüfung für jede Harness** ([#454](https://github.com/seletz/total-recall/issues/454)): `doctor --setup` und die Seite setup der TUI zeigen für jede weitere eingeschaltete Harness ihre Anbindung und ihre Daten, bei Crush die Zeilen `hooks crush` (Hooks in `~/.config/crush/crush.json` oder `crushrc`) und `data crush` (Projekte und Datenbanken aus `projects.json`). Markiert, zeigt die TUI den passenden Block darunter, ++c++ kopiert ihn. Behoben: `doctor --setup` kannte das Home-Verzeichnis nicht, wenn es außerhalb der Tests lief, und prüfte deshalb `.claude/settings.json` relativ zum Arbeitsverzeichnis; die Pfade standen ohne `~` da.
- **Demo-Archiv mit Crush:** Das synthetische Demo-Archiv enthält vier Sessions von Crush (Projekt wetterwarte, Ende Oktober); Suche, Session und Statistik je Agent zeigen sie in neuen Screenshots. Die Beispielzahlen der Doku, die aus dem Demo-Archiv stammen, sind entsprechend nachgezogen.
- **OpenCode als weitere Harness** ([#428](https://github.com/seletz/total-recall/issues/428)): `total-recall` archiviert jetzt auch die Sessions von [OpenCode](https://opencode.ai), geprüft mit OpenCode 2.4.3. OpenCode hält alle Sessions in einer SQLite-Datenbank (`~/.local/share/opencode/opencode.db`); `total-recall` öffnet sie nur lesend, auch während OpenCode läuft. Eingaben, Antworten, Tool-Aufrufe und -Ergebnisse, `!`-Befehle, Zusammenfassungen, Subagenten und angehängte Dateien landen wie bei Claude Code im Archiv, mit Harness `opencode`; eine Antwort, die OpenCode noch streamt, kommt beim nächsten Lauf. Anders als Crush speichert OpenCode die Tokens je Antwort, `stats` zählt sie mit (Cache lesen und schreiben getrennt). Standardmäßig aus: einschalten mit `total-recall config set harness.opencode.enabled true`. OpenCode kennt keine Hooks, deshalb gibt `total-recall hooks print --harness opencode` ein Plugin aus, das nach `~/.config/opencode/plugins/total-recall.js` gehört und nach jeder Runde einliest, ohne OpenCode aufzuhalten. `total-recall doctor --harness opencode` prüft auf Format-Drift, auch auf Schema-Änderungen von OpenCode. Die Prüfung der Installation (`total-recall doctor --setup`, in der TUI Ansicht config, Seite setup) hat mit eingeschaltetem OpenCode die Zeilen `plugin opencode` und `data opencode`; ++c++ kopiert dort das Plugin. Neue Schlüssel [`[harness.opencode]`](20-konfiguration.md#harness-opencode) `enabled` und `db`. Anleitung: [OpenCode anbinden](../how-to/26-opencode-anbinden.md).
- **Kurze IDs von OpenCode-Sessions:** In `sessions` und `timeline` ist die kurze ID einer OpenCode-Session 16 Zeichen lang (`ses_` und die Zeitmarke); 8 Zeichen hätten Sessions derselben Viertelstunde nicht unterschieden. `show` nimmt sie wie gewohnt. `timeline` zeigt bei Subagenten von Claude Code jetzt ebenfalls 14 Zeichen (`agent-` und 8), wie `sessions` schon bisher; 8 Zeichen (`agent-a1`) waren dort nicht eindeutig.
- **Demo-Archiv mit OpenCode:** Das synthetische Demo-Archiv enthält vier Sessions von OpenCode (Projekt fahrtenbuch, 28. und 30. Oktober, mit Tokens je Antwort); Suche, Session und Statistik je Agent zeigen sie in neuen Screenshots. Die Beispielzahlen der Doku, die aus dem Demo-Archiv stammen, sind nachgezogen.
- **Prüfung auf Konfliktmarken:** `mise run lint` und die CI suchen in Code, Doku und Konfiguration nach übrig gebliebenen Markierungen eines Merge-Konflikts (`scripts/conflict-markers-check.sh`).

### Geändert

- **`total-recall-analytics build` liest das Archiv nicht mehr ganz**: Was ein inkrementeller Lauf vor dem Laden wissen muss (höchste `seq`, berührte und geänderte Sessions, Sessions ohne Event, unbekannte Werte), liest er mit SQLite über rowid und Indizes, statt die Tabelle `events` über DuckDB mehrmals ganz zu lesen. An einem Archiv mit 369 000 Events: ohne Änderungen rund 400 statt 500 ms, mit 1000 neuen Events rund 520 statt 630 ms; `status` 0,20 statt 0,24 s. Die Ersparnis wächst mit dem Archiv und mit jedem Host im Pool. Siehe [Was SQLite liest](../explanation/analyse-schema.md#was-sqlite-liest).
- **`backup --json` nennt beim Pool-Konflikt die lokale Kopie** ([#422](https://github.com/seletz/total-recall/issues/422)): Hält der Pool-Ordner die Kopie eines anderen Archivs, schreibt `backup` die lokale Sicherung trotzdem und endet mit der Fehlerart `conflict`. Das JSON-Fehlerobjekt sagte bisher nicht, dass die Sicherung da ist. Jetzt nennt es sie: `backup` ist der Pfad der lokalen Kopie, `written` sagt, ob dieser Lauf sie geschrieben hat (`false`, wenn `--if-older` die vorhandene behalten hat). Die Fehlerobjekte aller anderen Fehler bleiben, wie sie waren. Siehe [Fremde Kopie im Pool](10-befehle.md#fremde-kopie-im-pool).

### Behoben

- **Ein Lauf ohne Änderung ändert nichts mehr.** Mit eingeschaltetem Crush meldete jedes `ingest --all` auf unveränderten Quellen `1 sessions touched` und zählte die Revision des Archivs hoch, sodass das Analyse-Tool und `push` nach Änderungen suchten, die es nicht gab. Ursache war der Store: Ein Batch nahm sich eine Revision, bevor er Zeilen einfügte, die es schon gab, und behielt sie auch, wenn nichts eingefügt wurde (bei Crush die Session-Zeile, die nach der letzten Nachricht wieder kommt; ebenso bei jedem erneuten Lesen). Jetzt gibt ein Batch, der nichts schreibt, seine Revision zurück, und eine Session, deren Zustand nur wieder geliefert wurde, zählt nicht als berührt.
- **`show --json`: Tokens `null`, wenn unbekannt.** `tokens_in` und `tokens_out` waren bei Events ohne Token-Angabe `0` statt `null`, wie der Ausgabevertrag es verlangt; das betraf alle Events von Crush (keine Tokens je Event) und die Eingaben des Menschen.
- **Crush: keine Dateien mehr im Verzeichnis von Crush** ([#466](https://github.com/seletz/total-recall/pull/466)): Beim Lesen einer Crush-Datenbank, die gerade kein Crush offen hat, legte SQLite `crush.db-wal` und `crush.db-shm` neben ihr an und ließ sie liegen (Crush stört das nicht, es ist aber ein Schreibzugriff). `total-recall` öffnet eine solche Datenbank jetzt als unveränderlich; läuft Crush, liest es wie bisher mit. Gefunden im Live-Test gegen echte Crush-Sessions.
- **Crush: Tool-Ergebnisse ohne `tool_name`** ([#460](https://github.com/seletz/total-recall/pull/460)): Im JSON von `search` trugen Tool-Ergebnisse von Crush den Namen des Tools; wie bei Claude Code ist `tool_name` nur bei einem Tool-Aufruf gesetzt, bei Ergebnissen `null`.
- **Analyse-Tool: neue Backups im Pool in `status` und TUI**: Hatte ein Rechner seit dem letzten `build --pool` ein neues Backup in den Pool gelegt, zeigten `status` und die Kopfzeile der TUI nichts an (`BACKLOG 0`), weil sie die zuletzt entpackte Kopie lasen; erst `build --pool` lud die neuen Events. Jetzt steht in `BACKLOG` `new copy` mit einer Zeile, die das Backup nennt, in `status --json` das neue Feld `newer_copy`, und die Kopfzeile der TUI nennt `1 new pool copy` mit `B build`. Dafür wird nichts entpackt. Beim Start zeigt die TUI `loading…` statt kurz `0 hosts` und `no data`. Siehe [Pool auswerten](../how-to/70-pool-auswerten.md#4-laden-und-auswerten).

### Experimentell: Live-Abgleich eines Agenten-Pools

Noch nicht freigegeben und nur mit `TOTAL_RECALL_EXPERIMENTAL=sync` nutzbar; die Befehle stehen nicht in der Hilfe. Die Doku folgt mit der Freigabe ([#369](https://github.com/seletz/total-recall/issues/369)).

- **`total-recall receive`** ([#434](https://github.com/seletz/total-recall/issues/434)): Sammeldienst für die Zentrale eines Pools. Hosts liefern ihre neuen Sessions per HTTPS, `receive` schreibt sie in das Archiv der Zentrale. Ein Token je Host, gespeichert nur als SHA-256 in einer Hosts-Datei (Änderungen wirken ohne Neustart); TLS mit `--tls-cert`/`--tls-key` oder `--no-tls` hinter einem TLS-Proxy; Größengrenze je Lieferung (`--max-body`); jede Lieferung und jede Ablehnung im Log; `GET /v1/health` ohne Token. Eine Lieferung eines neueren Schemas lehnt `receive` ab: die Zentrale wird zuerst aktualisiert.
- **`total-recall push`** ([#435](https://github.com/seletz/total-recall/issues/435)): liefert, was seit der letzten Bestätigung neu ist, an die Zentrale; der erste Push den ganzen Bestand in Batches. Neue Konfiguration `[central]`: `url`, `token_file` (nur für den Besitzer lesbar, Modus 0600), `ca` und `push` (`off`, `manual`, `hook`). Mit `push = "hook"` liefern die Hooks nach jedem Einlesen im Hintergrund nach; der Hook selbst wartet nie, ein Fehlschlag steht nur im Log und wird mit wachsendem Abstand wiederholt. Ist die Zentrale nicht erreichbar, geht nichts verloren: das lokale Archiv ist der Puffer. Für Hosts ohne Netzweg schreibt `push --to VERZEICHNIS` Changeset-Dateien, die Zentrale liest sie mit `receive import`.
- **Hosts verwalten** ([#436](https://github.com/seletz/total-recall/issues/436)): `receive host add HOST` erzeugt ein zufälliges Token und zeigt es genau einmal (oder schreibt es mit `--token-file` in eine neue Datei mit Modus 0600); die Hosts-Datei speichert nur den SHA-256. `receive host rotate HOST` gibt ein neues Token, das alte gilt ab der nächsten Anfrage nicht mehr; `receive host rm HOST` widerruft einen Host, seine Sessions bleiben im Archiv; `receive host list` zeigt die Hosts mit dem Anfang ihres Hashes. Ein laufender `receive` übernimmt jede Änderung ohne Neustart.
- **Zentral nachklassifizieren, Uhren prüfen** ([#437](https://github.com/seletz/total-recall/issues/437)): Nach jeder Lieferung (auch `receive import`) erkennt die Zentrale Eingaben, die eine Session auf einem anderen Host geschickt hat (Koordinator auf einem Host, Worker auf dem anderen), und zählt sie wie lokal als Automation statt als eigene Arbeit. Weil dabei Zeiten zweier Hosts verglichen werden, warnt `receive` im Log, wenn die Uhr eines Hosts um mehr als 30 s abweicht oder Events in der Zukunft liegen; die Hosts brauchen NTP.
- **Zweite Maskierung auf der Zentrale** ([#438](https://github.com/seletz/total-recall/issues/438)): `receive --redact` wendet die `[redact]`-Regeln der Zentrale zusätzlich auf jede Lieferung an (Text und Rohzeilen), `receive --refuse-binary` nimmt keine Bilder, PDFs oder Binärdateien an; beides auch für `receive import`. Siehe [Datenschutz](../explanation/datenschutz.md#live-abgleich).

## v1.13.1

### Behoben

- **`doctor` meldet den Record-Typ `agent-setting` nicht mehr als unbekannt** ([#424](https://github.com/seletz/total-recall/issues/424)). Claude Code 2.1.332 schreibt ihn; er hat weder Zeitstempel noch Text, `doctor` endete deshalb mit Exit-Code 2. Er bleibt als Meta-Record im Archiv: die Agent-Einstellung der Session (etwa `claude`). Einlesen und Hooks waren nicht betroffen.

## v1.13.0

Genauere Arbeitszeit bei mehreren Agenten, ein geschützter Pool und klarere Meldungen. Nachrichten, die eine andere Agenten-Session über das Terminal-Werkzeug `hc` schickt, zählen nicht mehr als deine eigene Arbeit. `backup` überschreibt im Pool-Verzeichnis keine Kopie eines anderen Archivs mehr. Das Analyse-Tool trennt neue und neu geladene Events und zeigt dieselben Minuten wie `total-recall stats`. Kein neues Schema, keine Migration.

!!! note "Nach dem Update"
    Wenn du Agenten-Sessions mit `hc` steuerst, ordne die schon archivierten Nachrichten einmal neu ein: `total-recall reindex --actors --dry-run` zeigt, wie viele sich ändern würden, `total-recall reindex --actors` schreibt es (in der TUI: Ansicht Config, Seite actions, `reindex actors`). Neue Nachrichten ordnet das Einlesen von selbst richtig ein. Nutzt du das Analyse-Tool, lade danach einmal vollständig, damit es die neuen Actors sieht: `total-recall-analytics build --full`, beim Pool nach dem nächsten Backup `build --pool --full`. Ein normaler `build` lädt nur Sessions mit neuen Events.

### Geändert

- **`build` nennt neue Events und neu geladene Sessions getrennt** ([#410](https://github.com/seletz/total-recall/issues/410)): Ein inkrementeller Lauf von `total-recall-analytics build` lädt jede Session mit einem neuen Event ganz neu, damit nachträglich geänderte Angaben der Session (etwa das Projekt) alle ihre Events erreichen. Bisher nannte die Zeile nur die neu geladenen Events (`52970 events in 9 sessions`) und sah nach viel mehr aus, als hinzugekommen war. Jetzt heißt sie zum Beispiel `940 new events, 9 sessions reloaded (52970 events, 0 without human or agent events)`. Ein vollständiger Lauf bleibt bei `N events in M sessions`. Neu in `build --json`: `new_events`; `events` und `sessions` bleiben, wie sie sind. Siehe [Neu geladene Sessions](15-analyse.md#neu-geladene-sessions).
- **Pool: keine fremde Kopie mehr ersetzen** ([#407](https://github.com/seletz/total-recall/issues/407)): `backup` legt eine Kopie des Archivs in den Ordner `<pool_dir>/<host>/`. Hatten zwei Rechner oder zwei Konfigurationen denselben [`host`](20-konfiguration.md#host), ersetzte jede die Kopie der anderen, und im Pool fehlte ein Archiv. Liegt dort jetzt die Kopie eines anderen Archivs (andere `archive_id`), schreibt `backup` nur die lokale Kopie und endet mit einem Fehler, der beide Archive und den Ausweg nennt (Exit-Code 1, in `--json` die neue Fehlerart `conflict`). Der Ausweg ist meist ein eigener Host-Name (`total-recall config set host NAME`); bewusst ersetzen geht mit der neuen Option `backup --replace-pool`. Dafür legt `backup` eine kleine Datei `.archive-id` in den Host-Ordner; bei einer Kopie älterer Versionen ohne diese Datei liest `backup` das Archiv beim ersten Mal selbst. Siehe [Fremde Kopie im Pool](10-befehle.md#fremde-kopie-im-pool).
- **Analyse-TUI:** Die Kennzahl der Arbeitszeit heißt in der Zeile `show` jetzt `raw hours`, wie Diagramm und Spalte `RAW HOURS`; die Option bleibt `tui --show hours` ([#407](https://github.com/seletz/total-recall/issues/407)).

### Behoben

- **Leere Inhalte blockierten eine ganze Session**: War die Sicherungskopie einer Datei in der Datei-Historie leer (die Kopie einer leeren Datei), eine Memory-Datei leer oder ein Anhang ohne Inhalt, scheiterte das Einlesen mit `store blob e3b0c442…: NOT NULL constraint failed: blobs.data`. Jeder Hook-Lauf dieser Session brach ab, ihre neuen Events fehlten im Archiv. Leere Inhalte werden jetzt als Blob mit 0 Bytes gespeichert. Außerdem lässt ein Blob, den das Archiv nicht annimmt, nie mehr den Rest der Session liegen: Die Events werden geschrieben, der Blob fehlt, und `ingest` meldet `N attachments left out (see log)` ([ingest](10-befehle.md#ingest)). Es ist nichts zu tun: Der gescheiterte Lauf hat den Lesestand des Transkripts nicht weitergesetzt, darum liest der nächste Hook-Lauf (oder `total-recall ingest --all`) die fehlenden Events nach.
- **Nachrichten über `hc` zählen nicht mehr als eigene Arbeit** ([#416](https://github.com/seletz/total-recall/issues/416)): `hc` ist ein Terminal-Werkzeug, mit dem Agenten-Sessions einander Nachrichten schicken und Worker starten. Was es zustellt, steht im Transkript wie eine Eingabe von dir: Nachrichten einer anderen Session (`<hc from=…>`) und Hinweise von `hc` selbst (`<hc>`) wurden deshalb als `actor = human` gespeichert und dehnten `stats --workday` und `stats --worktime`, manchmal bis nach Mitternacht. Eine eingebaute Regel macht sie zu `peer` bzw. `automation`, auch wenn sie als einziger eingefügter Block ankommen. Außerdem gehören `hc send` zum Standard von [`prompt_commands`](20-konfiguration.md#harnessclaudeactors) und `hc run` zu dem von `spawn_commands`: Aufträge, die ein Koordinator mit `hc` tippt oder beim Start mitgibt, werden wie die über `herdr` und `tmux` erkannt. Hast du eine der beiden Listen selbst gesetzt, ersetzt sie den Standard; nimm dann `hc send` bzw. `hc run` auf. Für schon archivierte Nachrichten siehe oben „Nach dem Update“. Auf der Kopie eines Archivs mit 22140 Nachrichten des Typs `user` änderten sich 901 (880 von `human` zu `peer`, 21 zu `automation`), die geschätzte Arbeitszeit über vier Tage sank von 23h17m auf 12h54m ([Stundenzettel, mehrere Agenten](../how-to/45-stundenzettel.md#mehrere-agenten)).
- **TUI, Ansicht Config, Seite actions: Fehlermeldungen ganz** ([#407](https://github.com/seletz/total-recall/issues/407)): Eine lange Meldung wurde nach einer Zeile abgeschnitten; beim Konflikt im Pool war nur `…, but pool copy: /…` zu sehen, ohne Archive und Ausweg. Die Seite bricht die Meldung jetzt über so viele Zeilen um wie nötig und schreibt Pfade unter dem Home-Verzeichnis als `~/…`. CLI und TUI nennen beim Konflikt denselben Ausweg. Neuer Screenshot `config-pool-conflict` ([Fremde Kopie im Pool](10-befehle.md#fremde-kopie-im-pool)).
- **TUI, Ansicht Config, Seite actions: keine hängende Fortschrittszeile** ([#414](https://github.com/seletz/total-recall/pull/414)): Nach einem Backup stand unter dem Ergebnis noch `writing archive-….db.zst …`, als liefe es noch. Fortschrittszeilen (das Backup, das gerade geschrieben wird, die Prozente einer Migration) stehen jetzt nur, solange die Aktion läuft; die nächste ersetzt die vorige. Was eine Aktion als Ergebnis meldet (die Pool-Kopie, der Bericht von `doctor`, das Protokoll der Wartung, die letzte Zeile einer Migration), bleibt stehen.
- **TUI, Ansicht Config, Seite actions: Dauer nur einmal** ([#416](https://github.com/seletz/total-recall/issues/416)): `reindex actors` und `ingest all` nannten die Dauer doppelt (`… 0 would change (41ms)  (42ms)`); jetzt steht nur die der ganzen Aktion. Neuer Screenshot `config-reindex-actors`.
- **Analyse-Tool, Minuten der Arbeitszeit** ([#407](https://github.com/seletz/total-recall/issues/407)): `worktime` und die TUI des Analyse-Tools rundeten die Rohzeit auf ganze Minuten, `total-recall stats --worktime` schneidet ab; so stand in der Analyse manchmal eine Minute mehr (`21:34` gegen `21h33m`). Beide schneiden jetzt ab und zeigen dieselbe Minute. Die Tabelle der TUI zeigte außerdem knapp unter einer vollen Stunde die falsche Stunde (`1:00` statt `1:59` für 1 h 59 min 36 s).

## v1.12.0

Feinschliff des Analyse-Tools aus v1.11.0 und `backup --json`. Die Analyse-TUI zeigt auf Wunsch genau eine Kalenderwoche, einen Kalendermonat oder ein Kalenderjahr, trennt bei der Arbeitszeit Rohzeit und gebuchte Zeit, und `build` erklärt, warum er mehr Sessions nennt als `usage` und `total-recall stats`. Kein neues Schema, keine Migration: Archiv und Analyse-Datenbank bleiben, wie sie sind, ein neuer Lauf von `build` ist nicht nötig.

### Hinzugefügt

- **Analyse-TUI, Kalenderzeitraum** ([#398](https://github.com/seletz/total-recall/issues/398)): Die neue Zeile `span` (Taste `s`, Option `tui --span`) wählt zwischen `fit` (wie bisher so viele Perioden, wie in die Breite passen) und genau einer Kalenderwoche, einem Kalendermonat oder einem Kalenderjahr, etwa „genau September“ Tag für Tag. Die Zeile `range` nennt die Einheit (`2026-W44`, `2026-09`, `2026`); `←`/`→`, die Pfeile und das Mausrad gehen eine Einheit weiter, ++home++ / ++end++ zur ersten oder letzten mit Daten. Diagramm und Tabelle zählen nur die Tage der Einheit, wie `usage --since --until`. Passen die Perioden nicht in die Breite (ein Jahr nach Wochen), nimmt die Ansicht die nächst gröbere und sagt es ([TUI](15-analyse.md#tui)). Einen freien Zeitraum von Tag zu Tag gibt es weiterhin in der Kommandozeile mit `--since`/`--until`.
- **`backup --json`** ([#398](https://github.com/seletz/total-recall/issues/398)): `backup` kennt jetzt `--json` (und `--format json`/`jsonl`) wie die übrigen Befehle: die Kopie, ob sie geschrieben oder wegen `--if-older` übersprungen wurde, Größe, Alter und die Kopie im Pool-Verzeichnis ([backup](10-befehle.md#backup)). Damit können Skripte und geplante Läufe das Ergebnis auswerten, statt Text zu lesen. Fehler kommen als JSON-Fehlerobjekt.

### Geändert

- **`build` erklärt die Zahl der Sessions** ([#402](https://github.com/seletz/total-recall/issues/402)): `total-recall-analytics build` lädt jede Session mit einem Event; `usage`, die TUI und `total-recall stats` zählen nur Sessions mit einem Event des Menschen oder des Agenten. Wer beide Zahlen verglich, fand deshalb ein paar Sessions mehr bei `build`. Die Differenz, Sessions, in denen nur Automation steht (etwa ein geplanter Prompt, auf den niemand geantwortet hat), nennt `build` jetzt in Klammern: `934 sessions (1 without human or agent events)`. Sessions des Archivs ganz ohne Event werden nicht geladen; eine eigene Zeile `archive: N sessions without events, not loaded` nennt sie. Neu in `build --json`: `sessions_acted` und `archive_sessions_without_events`. Siehe [Sessions zählen](15-analyse.md#sessions-zahlen).
- **Analyse-TUI, Arbeitszeit beschriftet** ([#398](https://github.com/seletz/total-recall/issues/398)): Unter `hours` heißen Diagramm und Tabelle jetzt `raw hours` bzw. `RAW HOURS`, denn sie zeigen die Rohzeit. Nach `category` über alle Hosts steht daneben die gebuchte, je Arbeitstag gerundete Zeit in der neuen Spalte `BOOKED`, mit denselben Zahlen wie `worktime --by category`; in den anderen Aufteilungen sagt die Kopfzeile der Tabelle, wo es sie gibt (`booked: by category, all hosts`).
- **`usage --by model` erklärt** ([#398](https://github.com/seletz/total-recall/issues/398)): Die Hilfe von `usage` und die [Doku](15-analyse.md#usage) sagen jetzt, warum die Sessions der Zeilen mehr ergeben als das Gesamt: Eine Session mit mehreren Modellen (oder Tools) zählt in jeder ihrer Zeilen. Die Eingaben des Menschen haben kein Modell und stehen in der Zeile `-`. Die übrigen Spalten summieren sich zum Gesamt.
- **`backup`:** Ein ungültiges `--if-older` ist jetzt ein Bedienfehler (Art `usage`, Exit-Code 1), ebenso `--detach` zusammen mit `--json`, weil `--detach` zurückkehrt, bevor das Backup geschrieben ist.

### Behoben

- **Analyse-TUI, Kopfzeile:** `1 host` statt `1 hosts`.
- **Analyse-Tool, leere Datenbank:** Vor dem ersten gelungenen `build` sagten die Befehle `run build first (run build first)`; der Hinweis steht jetzt einmal da.

### Dokumentation

- [Release-Assets](50-release.md#werkzeuge-des-release-laufs) nennt die goreleaser-Version, mit der Releases tatsächlich gebaut werden (2.20.3 statt 2.19.0).

## v1.11.1

### Behoben

- **Homebrew-Cask `total-recall-analytics` fehlte:** Im Release v1.11.0 brach der Schritt für den Cask ab (`expected {{ .Env.VAR_NAME }} only`), weil goreleaser für das Token des Taps nur eine reine Umgebungsvariable annimmt. Die signierten und notarisierten Programme und die Prüfsummen waren hochgeladen, der Cask im Tap fehlte. Ab v1.11.1 entsteht er wieder; `brew install --cask seletz/tap/total-recall-analytics` funktioniert dann wie beschrieben ([Installieren](../how-to/10-installieren.md#analyse-tool)). Wer v1.11.0 aus den Release-Archiven installiert hat, braucht nichts zu tun.

### Für Entwickler

- In `.goreleaser-analytics.yml` sind `repository.token` und `skip_upload` des Casks jetzt reine Env-Vorlagen (`{{ .Env.HOMEBREW_TAP_GITHUB_TOKEN }}`, `{{ .Env.ANALYTICS_SKIP_CASK }}`); ob der Cask hochgeladen wird, entscheidet der Workflow über `ANALYTICS_SKIP_CASK` (nur der darwin-Lauf des Releases mit Tap-Token setzt `false`). Ein Test in `scripts/` prüft beides für beide Konfigurationen, weil ein Snapshot den Upload nie erreicht.

## v1.11.0

Meilenstein v1.11.0: Auswerten über mehrere Rechner. Wer Agenten auf mehreren Rechnern laufen lässt, sieht jetzt, wie sie über alle Rechner genutzt werden: je Projekt, Rechner, Modell und Tool über die Zeit, mit Tokens und Arbeitszeit. Dafür gibt es ein neues, eigenes Programm, `total-recall-analytics`, und in `total-recall` zwei kleine Bausteine: eine Kennung je Archiv und ein gemeinsames Pool-Verzeichnis für die Backups. Wer nur einen Rechner nutzt, braucht nichts davon; die Migration auf Schema v11 ist trotzdem fällig (siehe [Upgrade](#upgrade-auf-v1110)). Der Einstieg: [Agenten-Pool auswerten](../how-to/70-pool-auswerten.md).

### Hinzugefügt

**Neues Programm `total-recall-analytics`** ([#360](https://github.com/seletz/total-recall/issues/360)–[#366](https://github.com/seletz/total-recall/issues/366)), nur auf dem Rechner nötig, der auswertet. Referenz: [Analyse-Tool](15-analyse.md), Hintergrund: [Analyse-Schema](../explanation/analyse-schema.md).

- **Installieren:** Release-Archive für macOS (arm64, amd64; signiert und notarisiert) und Linux amd64, je mit SBOM und Prüfsummen, und ein eigener Homebrew-Cask `total-recall-analytics` ([Installieren](../how-to/10-installieren.md#analyse-tool)). Es ist ein eigenes Programm, weil es [DuckDB](https://duckdb.org/) nutzt, eine Datenbank für Auswertungen; `total-recall` selbst bleibt ohne diese Abhängigkeit. Das Programm lädt nichts nach und nimmt keine Netzverbindung auf; `version` zeigt DuckDB und die eingebauten Erweiterungen.
- **Laden:** [`build`](15-analyse.md#build) liest ein Archiv in eine Analyse-Datenbank (`analytics.duckdb`), beim ersten Mal ganz, danach nur Neues. Events mit `kind` `system` oder `meta` werden mitgeladen; ein Wert, den das Tool nicht kennt (etwa aus einer neueren Version von `total-recall`), wird als `unknown` geladen und gemeldet, statt den Lauf abzubrechen ([Unbekannte Werte](15-analyse.md#unbekannte-werte)). Scheitert ein Datentest doch, nennt die Meldung Spalte und Wert. [`build --pool`](15-analyse.md#pool) lädt die Archive aller Rechner aus dem Pool-Verzeichnis, jeden Rechner einzeln; jedes Archiv zählt genau einmal, auch wenn eine Kopie doppelt im Pool liegt oder ein Rechner umbenannt wurde. Die Archive werden nur gelesen. 2,2 Millionen Events laden in rund 13 Sekunden.
- **Auswerten in der Kommandozeile:** [`usage`](15-analyse.md#usage) (Sessions, eigene Prompts, Agent-Events, Tool-Aufrufe, Tokens), [`tokens`](15-analyse.md#tokens) (mit Aufteilung in frische Eingabe, Cache und Ausgabe) und [`worktime`](15-analyse.md#worktime) (Arbeitszeit wie `stats --worktime`, über alle Rechner zusammen gerechnet), je nach Projekt, Rechner, Modell, Tool oder Login, je Tag, Woche oder Monat, mit `--host` für einzelne Rechner. Dazu [`query`](15-analyse.md#query) für eigenes SQL (nur lesend), [`export`](15-analyse.md#export) nach Parquet oder CSV, [`status`](15-analyse.md#status), [`check`](15-analyse.md#check) und [`views`](15-analyse.md#views). Alle Befehle haben `--json`. Die Zahlen sind dieselben wie `total-recall stats --json` auf demselben Archiv; Tests prüfen das.
- **Auswerten im Terminal:** [`tui`](15-analyse.md#tui) zeigt die Nutzung als Balkendiagramm über die Zeit mit den Summen darunter. Was gezählt wird, die Aufteilung, die Periode, der Rechner und der Zeitraum sind per Taste oder Klick wählbar, das Mausrad verschiebt den Zeitraum.
- **Für eigene Auswertungen:** elf Views `analytics_*_v1` mit festem Vertrag, auch für Notebooks und BI-Werkzeuge ([Views](15-analyse.md#views-vertrag-v1)). Die Analyse-Datenbank enthält keinen Text: keine Nachrichten, Titel oder Tool-Argumente ([Datenschutz](../explanation/datenschutz.md#pool)).

**In `total-recall`:**

- **Kennung je Archiv** ([#358](https://github.com/seletz/total-recall/issues/358)): Jedes Archiv weiß, zu welchem Rechner es gehört: eine zufällige ID und der Name aus dem neuen Konfigurationsschlüssel [`host`](20-konfiguration.md#host) (Standard: der Hostname bis zum ersten Punkt). Beides steckt auch in jedem Backup. [`status`](10-befehle.md#status) zeigt es in der Zeile `host` (JSON: `host`, `archive_host`, `archive_id`), ebenso die Seite Status der Ansicht Config in der TUI; den Namen ändert `config set host` oder die Seite Settings. Braucht Schema v11. Rezept: [Rechner im Pool benennen](../how-to/68-host-benennen.md).
- **Pool-Verzeichnis** ([#359](https://github.com/seletz/total-recall/issues/359)): Mit dem neuen Schlüssel [`[backup] pool_dir`](20-konfiguration.md#pool_dir) legt jedes Backup die neueste Kopie zusätzlich unter `<pool_dir>/<host>/` ab und räumt dort die ältere weg, auch aus der TUI und aus dem täglichen Hook. Der neue Befehl [`pool`](10-befehle.md#pool) zeigt je Rechner die neueste Kopie und meldet, was nicht passt; `status` und die TUI zeigen die eigene Kopie in der Zeile `pool`. Rezept: [Pool-Verzeichnis einrichten](../how-to/69-pool-verzeichnis.md).

### Upgrade auf v1.11.0

Schema v11 legt nur eine kleine Tabelle mit der Kennung des Archivs an. Wie jede Migration kommt sie nur auf ausdrücklichen Befehl. Bis dahin schreiben die Hooks nichts ins Archiv (eine `WARN`-Zeile im Log am Tag), lesende Befehle und die TUI laufen weiter. Auf jedem Rechner:

1. `total-recall status`: Die Zeile `schema` sagt `MIGRATION PENDING`, die Zeile `host` `the archive records it after migrate`.
2. `total-recall backup`: sichern.
3. `total-recall migrate`: Plan ansehen und bestätigen. Die Migration dauert Millisekunden und speichert den Rechnernamen gleich mit.
4. Optional: `total-recall config set host <name>`, wenn der Hostname nicht passt, etwa weil zwei Rechner gleich heißen. Das Archiv übernimmt den Namen beim nächsten Schreiben.
5. `total-recall status`: `schema v11` ohne Hinweis, `host <name>  archive <ID>`.

Dasselbe geht in der TUI: Ansicht Config (`4`), Seite actions mit `backup` und `migrate`. Ein `ingest --all --reread` oder `maintenance` ist nicht nötig. Siehe [Installieren, Aktualisieren](../how-to/10-installieren.md#aktualisieren).

Wer über mehrere Rechner auswerten will, richtet danach das Pool-Verzeichnis ein und installiert das Analyse-Tool auf einem Rechner: [Agenten-Pool auswerten](../how-to/70-pool-auswerten.md).

### Geändert

- **Peer und Automation in der TUI-Suche, klare Begriffe** ([#383](https://github.com/seletz/total-recall/issues/383)): Die Statuszeile der Suche nennt beim Typ `event` die Treffer je Actor (`10 hits [human 3, agent 6, tool 1]`, auch `peer` und `automation`); die Zahlen ergeben die Trefferzahl, auch über das Limit hinaus. Dieselben Zahlen liefert `search --json` als Feld `actors` in jedem Treffer des Typs `event` (`human`, `agent`, `peer`, `automation`, `tool`, alle Schlüssel immer da, Summe = Trefferzahl; ebenso im MCP-Tool `search`, neues Feld, kein Bruch). Der Actor-Zyklus (`a`) bietet jetzt auch `automation` an (`all` → `human` → `agent` → `peer` → `automation` → `tool`). In der Statistik heißt die Kachel und die Kennzahl, die bisher `events` hieß, `human+agent`: Sie zählt nur menschliche und Agenten-Events, während `event` in der Suche jedes Event meint. Neue Screenshots: `search-actors`, `search-actor-automation`; neu erzeugt: alle der Statistik und alle mit Statuszeile der Suche.  `stats` der Kommandozeile hat dafür die Spalten `human` und `agent`.
- **Gestapelte Balken ohne Lücken:** In den Balkendiagrammen der Statistik lagen die Teile eines Balkens oft nicht aufeinander; zwischen zwei Projekten blieb eine leere Zelle. Die Teile schließen jetzt nahtlos an, nur die Spitze eines Balkens kann eine halbe Zelle zeigen. Neu erzeugt: die Screenshots `stats`, `stats-metric`, `heatmap` und `heatmap-compact`.
- **Bestätigung von `migrate` in der TUI:** Bei einem langen Plan bleibt die Kopfzeile (`schema v1 -> v11, …`) sichtbar; die ältesten Schritte werden zu `… N more` zusammengefasst.
- **Beispiele in der Doku:** Die Ausgaben von `status` und `backup` stammen jetzt aus dem Demo-Archiv statt aus einem erfundenen Beispiel.

### Für Entwickler

- **Demo-Pool** ([#365](https://github.com/seletz/total-recall/issues/365)): `mise run demo:pool` verteilt die Sessions des Demo-Archivs auf zwei erfundene Rechner (`build/demo-pool/host-a.db`, `host-b.db`, dazu `all.db` mit beiden). Die Pool-Archive tragen Tokens und drei erfundene Modelle; das Demo-Archiv selbst bleibt unverändert. Tests und Doku des Analyse-Tools laufen dagegen.
- **Screenshots des Analyse-Tools:** `mise run analytics:screenshots` erzeugt sie gegen den Demo-Pool in `docs/assets/analytics-screenshots/`; die Tests in `analytics/` prüfen Text, Größe und Zeichen. `mise run analytics:pool-bench` misst `build --pool` und die Abfragen bei 1-, 10- und 100-facher Größe.

## v1.10.0

Meilenstein v1.10.0: Die Suche kennt feinere Objekttypen (CLI, TUI, MCP), das Projekt-Gedächtnis hat in der TUI einen eigenen Reiter, und alles Wichtige in der TUI ist sichtbar und mit der Maus bedienbar. Es gibt keinen Schema-Wechsel und keine Migration; die Befehle gewinnen nur Optionen und Felder.

### Hinzugefügt

- **Feinere Objekttypen der Suche** ([#344](https://github.com/seletz/total-recall/issues/344)): `search --type` kennt jetzt `input` (was der Mensch getippt oder eingefügt hat), `answer` (Antworten des Agenten), `tool_call`, `tool_result`, `image`, `document` und `file` (der Inhalt der Sicherungskopien bearbeiteter Dateien aus der Datei-Historie) neben `event`, `session` und `memory`. Die ersten sechs sind Verfeinerungen von `event` auf demselben Index; `image` und `document` brauchen kein Suchwort und listen dann die neuesten Events mit Bild oder Dokument. `--tool NAME` schränkt `tool_call` auf ein Tool ein. Ein Aufruf ohne `--type` liefert wie vorher `event`. Summe = Teile: `input`, `answer`, `tool_call` und `tool_result` ergeben zusammen die Treffer von `event` (dazu die Nachrichten von Peers und Automatisierung); ein Test prüft das gegen die `--json`-Ausgabe des Demo-Archivs. Neu in `search --json`: Treffer vom Typ `file` mit `meta_id`, `path`, `sha256`, `media_type` und `bytes`; das MCP-Tool `search` nimmt dieselben Typen und `tool`. Kein Schema-Wechsel. Die Typen sind ein Minor-Zuwachs, siehe [Versionierung](60-versionierung.md).
- **Typ-Zeile in der TUI** ([#344](https://github.com/seletz/total-recall/issues/344)): Die Suche hat unter der Eingabe eine eigene Zeile mit allen zehn Typen. Jeder Umschalter zeigt seine Taste (`e`, `u`, `g`, `c`, `o`, `I`, `D`, `f`, `s`, `m`) und seinen Zustand (ausgewählt in Klammern) und ist mit der Maus klickbar; die Hilfe (`?`) nennt die Tasten. Treffer vom Typ `file` zeigen rechts die Sicherungskopie als Codeblock, ++enter++ öffnet die Session. Neue Screenshots: `search-types-all`, `search-input`, `search-answers`, `search-tool-calls`, `search-images`, `search-file`, `search-help`.
- **Reiter `memory` in der TUI** ([#345](https://github.com/seletz/total-recall/issues/345)): Das Projekt-Gedächtnis hat einen eigenen Reiter in der Kopfzeile (`5 memory`, Taste `5`, `total-recall tui memory`, `tui.view = "memory"`). Er listet die Projekte mit Gedächtnis (Name wie bei `stats --by project`, Pfad, Harness, Zahl der Dateien, letzte Änderung; die Pfad-Spalte kam mit #375); ++enter++ oder ein zweiter Klick öffnet den Memory-Viewer, ohne Suche, ++esc++ führt zurück in die Liste. Die Kopfzeile zeigt `[5 memory] › kompass`. Neue Aktion `global_memory`.
- **`M` im Session-Detail** ([#345](https://github.com/seletz/total-recall/issues/345)): öffnet das Gedächtnis des Projekts der Session (Hinweis `M memory` in der Fußzeile, klickbar), ++esc++ führt in die Session zurück; hat das Projekt kein Gedächtnis, sagt die Trennlinie es. Neue Aktion `session_memory`. Neue Screenshots: `memory-tab`, `memory-tab-viewer`, `session-memory`.
- **Bedienung: alles Wichtige sichtbar und klickbar** ([#346](https://github.com/seletz/total-recall/issues/346)): Die Filter der Suche (`actor:`, `since:`, `repo:`, `attach:`, `raw`) in der Eingabezeile sind klickbar; in der Statistik wählen die Kacheln `events`, `human` und `sessions` die Kennzahl (die gewählte ist hervorgehoben), `heatmap` in der Umschalterzeile blendet die Heatmap ein und aus. Neue Seite „Bedienung im Überblick“ in der [TUI-Referenz](30-tui.md#bedienung): je Ansicht, ob eine Funktion als Element, in der Fußzeile oder nur per Taste erreichbar ist. Neue Screenshots: `search-filter`, `stats-metric`.
- **Fußzeile:** zeigt die Aktionen der Ansicht vor den globalen Tasten, mit kürzeren Beschreibungen (`T tools`, `y copy id`, `d diff`, `c compare`, `o/enter open externally`); in der Session stehen `M memory` und `esc back` bei 100 Spalten vor den globalen Tasten. Der Hinweis `e/u/… types` der Suche entfällt, die Typ-Zeile zeigt die Tasten. Der Reiter `memory` erklärt ohne Gedächtnis, woher es kommt.
- **Kopfzeile bei 80 Spalten:** Mit einer offenen Ebene (`[1 search] › session › attachments`) zeigen die anderen Tabs nur ihre Nummer, damit die Zeile nicht überläuft.
- **Demo-Archiv mit Datei-Historie:** Die Session „Höhenprofil prüfen“ hat zwei Sicherungskopien einer erfundenen Datei `route/elevation.go`.
- **Feinschliff der TUI** ([#376](https://github.com/seletz/total-recall/issues/376)): Ein Klick auf einen Typ in der Typ-Zeile der Suche wählt jetzt nur diesen Typ; ein Klick mit ++ctrl++, ++shift++ oder ++alt++ fügt hinzu oder nimmt heraus, die Tasten schalten weiter einzeln um, die Statuszeile nennt den Weg (`ctrl+click adds a type`). Die Statistik zeigt `peer` und `automation` als eigene Kacheln, damit die Summe prüfbar ist (bei wenig Breite weicht die Kachel der aktiven Perioden). Die Fußzeile der Statistik nennt `e metric` und `h heatmap`; wird die Zeile zu lang, fallen zuerst die Tab-Tasten `1`/`2`/`3` weg, `? help` und `q quit` bleiben. Die Klickziele der Tab-Leiste sind breiter (Lücken, drei Spalten links vom ersten Tab, der Rest rechts). Die Heatmap zeigt sich bei einem Terminal von 45 Zeilen vollständig (Test). Neue Screenshots: `search-type-click`, `search-type-click-add`; neu erzeugt: alle der Statistik und alle mit Fußzeile.

### Behoben

- **Pfad im Gedächtnis nie geraten** ([#382](https://github.com/seletz/total-recall/issues/382)): Für Projekte ohne Session im Archiv wurde `project_path` (Reiter `5 memory`, `memory`, `--json`) aus dem Schlüssel der Harness gebaut, jeder Bindestrich als `/`; bei Verzeichnissen mit Bindestrich im Namen entstanden Pfade, die es nicht gibt. Jetzt kommt der Pfad aus den Sessions (`cwd`, Repository) oder aus dem Schlüssel nur, wenn das Verzeichnis auf diesem Rechner existiert und das einzige ist, das zum Schlüssel passt. Sonst zeigen Reiter und Tabelle `(path unknown)`, der Name ist der Schlüssel, das JSON hat `project_path: null`. Neues Feld `project_path_source` (`cwd`, `git_root`, `key`, `unknown`). Das Demo-Archiv hat ein Projekt ohne Session, der Screenshot `memory-tab` zeigt es. Die Tabulatoren, die ein Mitschnitt der Statistik-Fußzeile zeigte, stammen vom Renderer (Cursor-Sprünge über Leerraum), nicht aus dem Inhalt; ein Test prüft, dass keine Fußzeile ein Tabulatorzeichen enthält.
- **Actor-Filter der TUI bei Typen mit festem Actor** ([#373](https://github.com/seletz/total-recall/issues/373)): Die TUI übergeht den Filter bei `input`, `answer`, `tool_call`, `tool_result` und `file` weiterhin (die CLI meldet dort einen `usage`-Fehler), sagt es aber jetzt: Die Eingabezeile zeigt `actor: agent (not input)`; dasselbe gilt für `attach:` und `raw`, wo ein gewählter Typ sie nicht anwendet. Neuer Screenshot: `search-actor-ignored`.
- **`search --tool`** ([#374](https://github.com/seletz/total-recall/issues/374)): Der Vergleich ignoriert jetzt Groß- und Kleinschreibung (`--tool bash` lieferte still 0 Treffer, `--tool Bash` viele); `--tool` ohne `--type` heißt `--type tool_call` (vorher ein `usage`-Fehler); der JSON-Treffer jedes Event-Typs hat das Feld `tool_name` (das Tool eines Aufrufs, sonst `null`; neues Feld, kein Bruch), in CLI und MCP.
- **Reiter `5 memory` mit echtem Archiv** ([#375](https://github.com/seletz/total-recall/issues/375)): Zeilen mit gleichem Projektnamen sind jetzt durch eine Pfad-Spalte unterscheidbar, rohe Schlüssel (`-Users-…`) erscheinen nicht mehr (Name und Pfad werden daraus zurückgerechnet), Verzeichnisse ohne Datei sind ausgeblendet (die Statuszeile zählt sie) und die Spalten stehen untereinander, ein fehlendes Datum zeigt `-`. `memory` der CLI hat dieselbe Pfad-Spalte (`PATH`, JSON-Feld `project_path`, auch bei `--history`, `--timeline` und `--grep`), auf demselben Weg berechnet. Das Demo-Archiv hat dafür ein zweites Gedächtnis-Verzeichnis von `kompass` und ein leeres; die Screenshots `memory-tab` und die Listen zeigen es.
- **Screenshots:** Das Kreuz bei gelöschten Dateien (`✗`), das `✕` des Pins und das `▣` der Anhänge fehlten im Font der Screenshots und erschienen als Kästchen. Der Renderer zeichnet sie jetzt selbst; ein Test prüft, dass jedes Zeichen jedes Bildes entweder gezeichnet wird oder im Font steht.

### Geändert

- **Tasten der Suche:** Neue Aktionen `search_type_input`, `search_type_answer`, `search_type_tool_call`, `search_type_tool_result`, `search_type_image`, `search_type_document` und `search_type_file` (Standard `u`, `g`, `c`, `o`, `I`, `D`, `f`). Die Typ-Zeile ist eine eigene Zeile unter der Eingabe (vorher teilte sie sich die Linie mit dem Projekt-Pin), die Trefferliste ist dadurch eine Zeile kürzer. Die Beschreibungen der Typ-Tasten in der Hilfe sind kürzer (`events` statt `events on/off`).
- **Der Typ `file`** ist nicht mehr reserviert, sondern durchsuchbar; `--type file` war bis v1.9 ein `usage`-Fehler.
- **Die TUI hat fünf Ansichten:** `total-recall tui memory` und `tui.view = "memory"` sind neu gültig; die Hilfe (`?`) und die Tastenbelegung (`[keys]`) kennen `global_memory` (`5`) und `session_memory` (`M`). Die Beschreibungen mehrerer Tasten in Fußzeile und Hilfe sind kürzer (`tools` statt `tools on/off`, `copy id` statt `copy session id`, `diff`, `compare`, `open externally`, `open day`); die Aktionsnamen und Standardtasten bleiben.

## v1.9.1

### Behoben

- **`doctor` meldet die Record-Typen `data-flow-records`, `data-flow-incomplete` und `derived-from` nicht mehr als unbekannt** ([#353](https://github.com/seletz/total-recall/issues/353)). Claude Code 2.1.33x schreibt sie; sie haben weder Zeitstempel noch Text, `doctor` endete deshalb mit Exit-Code 2. Sie bleiben als Meta-Record im Archiv: der Datenfluss der Session, der Hinweis auf einen unvollständigen Datenfluss und die Herkunft einer Session (etwa durch Fork).

## v1.9.0

Epic [#320](https://github.com/seletz/total-recall/issues/320): Was die TUI über Go-Funktionen kann, geht jetzt auch über die CLI, damit jede Oberfläche ein dünner Client bleibt.

### Hinzugefügt

- **`config set` und `config unset`** ([#321](https://github.com/seletz/total-recall/issues/321)): schreiben einen Schlüssel in `config.toml` bzw. setzen ihn auf den Default zurück, mit derselben Prüfung wie die Einstellungsseite der TUI, Kommentare und Reihenfolge bleiben. `--json` liefert `file`, `key`, `value`, `origin`, `default`, `changed`; neue Fehlerart `validation`. Das Archiv bleibt unberührt.
- **`config project add|set|rm|move`** ([#322](https://github.com/seletz/total-recall/issues/322)): pflegen die `[[project]]`-Definitionen in `config.toml` mit denselben Funktionen und derselben Prüfung wie die Seite Projects der TUI, je Name, mit `--json`. Kommentare und Reihenfolge bleiben, das Archiv bleibt unberührt.
- **`config show --json` mit Katalog und strukturierten Projekten** ([#323](https://github.com/seletz/total-recall/issues/323)): neue Listen `catalog` (je Schlüssel Art, erlaubte Werte, Default, Hilfetext, auch die Tastenbelegungen) und `projects` (die `[[project]]`-Definitionen mit `description`, `color` und `match`). Bestehende Schlüssel unverändert.
- **`config projects --json` mit Zuordnung und Vorschau** ([#324](https://github.com/seletz/total-recall/issues/324)): die Definitionen mit Pfaden und Sessions, die Projektschlüssel des Archivs mit ihrem Projekt, die Schlüssel ohne Projekt; `--preview` prüft den Entwurf einer Definition gegen das Archiv, ohne zu speichern. Summe = Teile: Sessions der Definitionen plus „kein Projekt“ sind alle Sessions; ein Test prüft das am Demo-Archiv. Die TUI nutzt dafür jetzt dieselben Funktionen (`project.Archive`, `Config.PageResolver`, `Config.DraftResolver`), ihre Ausgabe ist unverändert.
- **`doctor --setup --json`** ([#325](https://github.com/seletz/total-recall/issues/325)): die Setup-Prüfungen der Config-Seite der TUI (Config-Datei, Hooks, MCP-Eintrag, Binary, Backup-Verzeichnis, Transkripte, Archiv) mit denselben Texten, nur lesend. Die TUI ruft dafür jetzt dieselbe Funktion `ops.SetupChecks` auf; ihre Ausgabe ist unverändert.
- **`stats --workday --projects`** ([#326](https://github.com/seletz/total-recall/issues/326)): je Tag und im Zeitraum die gezählten Events je Projekt (und die Minuten mit Aktivität), dieselben Zahlen wie Farben und Legende der Aktivitätsansicht (`store.ProjectDays`). Summe = Teile je Tag: Die Events der Projekte ergeben `human` + `agent` des Tags; ein Test prüft das an der `--json`-Ausgabe des Demo-Archivs.
- **`memory --timeline --json`** ([#327](https://github.com/seletz/total-recall/issues/327)): alle Änderungen aller Dateien des Projekt-Gedächtnisses in einem Aufruf, neueste zuerst, mit derselben Funktion wie die Zeitleiste der TUI (statt eines `--history`-Aufrufs je Datei). Auch als Parameter `timeline` des MCP-Tools `memory`. Summe = Teile: Die Größenänderungen einer Datei ergeben ihre Größe jetzt, die Ereignisse ihre Fassungen; ein Test prüft das gegen `memory --json --deleted`.

### Dokumentation

- Jedes Feature von v1.9.0 steht jetzt in der Befehlsreferenz mit CLI-Beispiel und mit der Bedienung in der TUI samt Screenshots; neue Aufnahmen: Settings (Liste, abgelehnter Wert), Projects (Löschen, Pfad einem Projekt zuschlagen). Die How-tos [Einstellungen in der TUI ändern](../how-to/65-einstellungen-tui.md) und [Projekte definieren](../how-to/67-projekte-definieren.md) zeigen jeden Schritt und nennen den Weg über die Kommandozeile.

## v1.8.1

### Behoben

- **`doctor` meldet den Record-Typ `isolation-latch` nicht mehr als unbekannt** ([#301](https://github.com/seletz/total-recall/issues/301)). Claude Code 2.1.325 schreibt ihn mit `side` (`connectors` oder `web`) und der Session; er hat weder Zeitstempel noch Text. `doctor` endete deshalb mit Exit-Code 2. Er bleibt als Meta-Record im Archiv.

## v1.8.0

### Accounts nach Organisation unterscheiden und gruppieren ([#295](https://github.com/seletz/total-recall/issues/295))

Ein Account kann zu mehreren Organisationen gehören: Ein Einzel- und ein Team-Abo derselben Person haben dieselbe `account_id` und unterscheiden sich nur in der `organization_id`. Ein **Login** ist jetzt das Paar aus beiden.

- **Namen für Paare:** [`[accounts]`](20-konfiguration.md#accounts) nimmt auch Schlüssel `"<account_id>/<organization_id>"`; neu ist [`[[account]]`](20-konfiguration.md#account) mit `id`, `organization`, `name` und `group`. Bestehende `[accounts]`-Einträge (nur `account_id`) gelten unverändert. Das genauere Paar gewinnt vor dem Account vor der Organisation, `[[account]]` vor `[accounts]`.
- **Gruppen:** `sessions`, `search` und `stats` haben `--account-group GRUPPE`; `stats --by account-group` fasst die Logins einer Gruppe zusammen (`ungrouped` ohne Gruppe, `unknown` ohne Login). Im MCP heißt der Parameter `account_group` (Tools `sessions`, `search`, `stats`; `search` hat dazu `account`), `by` kennt `account-group`.
- **Anzeige:** `sessions` (Spalte `ACCOUNT`, sobald ein Login einen Namen hat), der Kopf von `show` (`account`, `organization`, `account group`), `stats --by account` und die JSON-Ausgabe (`account`, neu `organization` und `account_group`) zeigen die Namen.
- **Externe Registry:** [`account_registry`](20-konfiguration.md#account-registry) nennt eine JSON-Registry der Logins; die IDs liest total-recall aus `<dir>/.claude.json` (`oauthAccount.accountUuid`, `organizationUuid`), nur lesend. Einträge aus `config.toml` gehen vor.
- **Subagent-Sessions** übernehmen für Anzeige, Filter und Statistik das Login ihrer Eltern-Session (sie haben kein `session-owner`-Record), damit eine Gruppe ihre Subagenten nicht verliert und die Summen stimmen. `--account` filtert damit auch deren Subagenten. `account_id` und `organization_id` bleiben bei ihnen `null`.
- **Summe = Teile:** Die Schlüssel von `stats --by account` und `--by account-group` ergeben zusammen Sessions, human- und agent-Events von `stats` ohne `--by`; ein Test prüft das an der echten `--json`-Ausgabe des Demo-Archivs, das dafür eine zweite Organisation und Gruppen hat.
- Keine Schemaänderung.

### Behoben

- **Registry: der Standardordner liest `~/.claude.json`** ([#295](https://github.com/seletz/total-recall/issues/295)). Für einen Eintrag mit `dir = "~/.claude"` (ohne `CLAUDE_CONFIG_DIR`) las total-recall `~/.claude/.claude.json`, Claude Code hält die Login-Daten dort aber in `~/.claude.json`; eine veraltete Datei im Ordner benannte ein fremdes Paar. Jetzt gilt dieselbe Regel wie bei Claude Code.
- **Registry: Kollisionen werden gemeldet.** Zeigen zwei Einträge auf dasselbe Paar aus Account und Organisation, meldet total-recall das (nur in `doctor`, siehe unten).
- **Registry: Organisationsname.** `oauthAccount.organizationName` der `.claude.json` benennt die Organisation, wenn die Konfiguration keinen Namen vergibt. Die Organisations-ID erscheint im Kopf von `show` wie bisher, wenn es keinen Namen gibt; das JSON-Feld `organization` bleibt `null` (es nennt nur Namen, die ID steht in `organization_id`).
- **Vererbung an Subagenten abgesichert.** Ein Test hält fest: Subagenten übernehmen das Login der Eltern-Session eine Ebene hoch; ist es dort leer (Sessions vor Claude Code 2.1.317), bleibt der Subagent `unknown`, und die Summen über alle Logins ergeben alle Sessions.

### Registry und Herkunft der Logins ([#295](https://github.com/seletz/total-recall/issues/295))

- **`"pick": false` in der Registry:** Ein Eintrag mit `pick: false` ist ein Alias (im Auswahlwerkzeug nicht wählbar). Zeigen zwei Einträge auf dasselbe Login, gewinnt der ohne `pick: false`, ohne Warnung (`default` mit `pick: false` und `teams` ergibt `teams`); erst bei Gleichstand entscheidet der Name alphabetisch, mit Warnung.
- **Warnungen nur in `doctor`:** Übersprungene und kollidierende Registry-Einträge meldet nur noch `doctor` (Text und JSON-Feld `account_hints`), nicht mehr jeder Befehl auf stderr. Eine fehlende oder ungültige Registry ist ein Konfigurationsproblem (`doctor`, `config show`, TUI).
- **Welches Login zählt:** Enthält ein Transkript mehrere `session-owner`-Records, gewinnt der zuletzt gelesene; das ist jetzt in [Schema](40-schema.md) dokumentiert und durch einen Test festgehalten. Das Login der ersten Records geht verloren.
- **`unknown`:** Die Prüfung am Live-Archiv ergab keine Subagenten von Subagenten (Vererbung bleibt eine Ebene); alle `unknown`-Sessions sind Sessions ohne `session-owner`-Record (Claude Code 2.1.316) und deren Subagenten.

### Geändert

- **Der Schlüssel von `stats --by account` ist das Login**, nicht mehr die Account-ID allein: `<account_id>/<organization_id>` (ohne Organisation die Account-ID), sofern kein Name konfiguriert ist. Wer die Account-ID schon in `[accounts]` benannt hat, sieht denselben Namen, jetzt je Organisation getrennt, wenn ein `[[account]]` oder ein Paar-Schlüssel sie unterscheidet; ohne Namen erscheinen die Schlüssel mit angehängter Organisation. Das ist ein Minor, weil Skripte, die rohe Account-IDs als Schlüssel lesen, das anpassen müssen.

## v1.7.1

### Behoben

- **`doctor` meldet den Record-Typ `fork-context-ref` nicht mehr als unbekannt** (#292). Claude Code 2.1.322 schreibt ihn als erste Zeile in die Transkripte geforkter Subagenten; er nennt die Eltern-Session, deren letzte Nachricht und die Länge des übernommenen Kontexts. Er bleibt als Meta-Record im Archiv, die Verknüpfung zur Eltern-Session geht damit nicht verloren.

## v1.7.0

### Tagesansicht ([#276](https://github.com/seletz/total-recall/issues/276))

- **`stats --day DATUM`:** ein Tag chronologisch, als Text und als JSON: der Kopf wie bei `--workday --blocks` (Spanne, `block_seconds`, `break_seconds`, Soll, Saldo, Events nach Mensch und Agent), die Blöcke mit Start, Ende, Sekunden, Events und `single`, je Block die Projekte mit Sekunden und die Sessions, dazu die Projekte des Tags mit der Zeit von `--worktime`. Es gibt keine zweite Rechnung (neues Paket `internal/dayreport` über `store.Workday`, `store.Timeline` und `worktime.Compute`); die Invarianten prüft ein Test auf dem Demo-Archiv. `--all-events` wie bei `--workday`. Siehe [`--day`](10-befehle.md#stats-day). Neue Option, Minor.
- **MCP:** das Tool `stats` hat den Parameter `day`; die Seitenliste ist `blocks`.
- **Tagesansicht in der TUI:** Ein Klick auf einen Tag der Aktivität oder ++enter++ auf dem gewählten Tag öffnet einen Tag in zeitlicher Reihenfolge: Kopf mit Spanne, Arbeit, Pausen, Soll und Saldo, die Blöcke als ruhige Liste mit Projekten (Sessions zugeklappt, Leertaste oder ++enter++ klappt sie auf), darüber der Tag als Zeitstrahl aus vollen Blöcken (der gewählte Block in Projektfarben), unten die Projekte und Kategorien des Tages mit Zeit und Events nach Mensch und Agent. ++enter++ auf einem Block mit einer Session oder auf einer Session öffnet die Session (++esc++ führt in den Tag zurück), ++left++/++right++ wechseln den Tag, ++esc++ führt zur Aktivität. Die Zahlen sind die von `stats --day`. Siehe [Tagesansicht](30-tui.md#tagesansicht).
- **Gewählter Tag in der Aktivität:** `▸` markiert eine Tageszeile; `K`/`J` bewegen die Wahl, ++enter++ öffnet den Tag. ++up++/++down++ ändern sich nicht.
- **Tasten:** `activity_select_up` (`K`, ++shift+up++), `activity_select_down` (`J`, ++shift+down++), `activity_open` (++enter++) und die Gruppe `day_*` (`day_up`, `day_down`, `day_prev`, `day_next`, `day_open`, `day_toggle`, `day_human`), alle über `[keys]` änderbar.
- **Kategorien in `stats --day`** ([#276](https://github.com/seletz/total-recall/issues/276)): JSON und MCP haben `categories` (`category`, `raw_seconds`, `rounded_seconds`) und die Rundung unter `worktime`; die Kategorien ergeben die rohe und die gerundete Tageszeit von `--worktime`. Das gerundete `rounded_seconds` je Projekt ist bei `rounding_scope = "category"` nicht summierbar (die Kategorie wird einmal gerundet); das steht jetzt in der Referenz, im Text unter den Projekten und im SKILL. Die Textausgabe und die TUI-Tagesansicht zeigen die Kategorien mit Summenzeile; die Summenzeile der Projekte lässt die gerundete Zeit bei Kategorie-Rundung aus.

### Anhänge finden ([#272](https://github.com/seletz/total-recall/issues/272))

- **`search --has-attachment[=image|document]` und `sessions --has-attachment[=…]`** finden Events und Sessions mit einem Bild oder Dokument, kombinierbar mit `--actor`, `--since`/`--until` und `--project`. `sessions` hat dafür neu `--project` und `--actor` (mit `--has-attachment`). Die Art folgt mit `=`.
- **Ohne Suchwort:** `search --has-attachment` listet die neuesten Events mit Anhang (Event, Session, Typ, Größe).
- **JSON:** Event-Treffer haben `attachments` und `attachment_count`, Sessions und Session-Treffer `attachment_count` (nur neue Felder). Der Filter geht wie die TUI über die Transkriptzeile: Der Text einer Nachricht mit Bildern findet sich mit `--has-attachment` und zeigt die Anhänge der Nachricht (jeder Anhang nennt mit `event_id`, an welchem Event er hängt). Die eindeutigen Anhänge der Treffer sind genau die Zeilen von `event_blobs`, ein Paar aus Text- und Bild-Event zählt nicht doppelt; die Summe von `attachment_count` über die Sessions ist die Zahl der Zeilen von `event_blobs`.
- **MCP:** `search` und `sessions` haben `has_attachment`, `sessions` zusätzlich `actor` und `project`; `query` darf bei `search` mit `has_attachment` fehlen.
- **Store-API für die TUI:** `SessionFilter.Attachment`, `SessionInfo.Attachments`, `SearchHit.Attachments`, `SessionFilter.Projects` (siehe [Anhänge finden](10-befehle.md#anhaenge-finden)). Die TUI-Filter folgen darauf.
- **TUI:** `i` in der Suche schaltet den Filter „nur mit Anhang“ (aus → jeder Anhang → Bild → Dokument, Anzeige `attach: …` in der Eingabezeile). Er gilt für Events und Sessions, `a` wirkt als Actor des Anhangs (`human`, neu `tool`: die Screenshots aus Tool-Ergebnissen), `memory` bleibt leer. Eine leere Suche mit Filter zeigt die neuesten Anhänge. Die Taste heißt `search_has_attachment`, der Hinweis steht in der Fußzeile und ist klickbar. Der Actor-Filter kennt dafür den Wert `tool` auch ohne Anhangsfilter.

### Anhänge in der TUI ([#184](https://github.com/seletz/total-recall/issues/184))

- **Anhang-Viewer:** Bilder und Dokumente, die zu einem Event gehören, lassen sich in der TUI ansehen. `v` öffnet in der Suche (bei einem Treffer mit Anhang) und in der Session (mit Anhängen) eine dritte Ebene, die durch alle Anhänge der Session blättert. Bilder erscheinen als Text (Schattenzeichen in der Farbe des Bildes, auch mit `NO_COLOR` lesbar, an die Fenstergröße angepasst), PDFs mit Seitenzahl und Titel, Texte mit ihrem Anfang; `o` öffnet den Anhang mit dem Programm des Systems, `total-recall blob` bleibt die Rückfallebene. Die Kitty-Grafik für Bilder folgt.
- **Markierung:** Treffer mit Anhang tragen `▣` und die Zahl in der Liste, die Vorschau nennt jeden Anhang, die Trennzeile in der Session endet auf `▣`. Treffer und Sessions ohne Anhänge bleiben unverändert.
- **Tasten:** `search_attach` und `session_attach` (`v`) sowie die Gruppe `attach_*` (`attach_prev`, `attach_next`, `attach_up`, `attach_down`, `attach_page_up`, `attach_page_down`, `attach_open`), alle über `[keys]` änderbar.
- **Demo-Archiv:** Ein erfundenes Bild (96×48, ein Höhenprofil, synthetisch erzeugt) und ein kleines Dokument hängen an einer Session von kompass. Dadurch ändern sich die Zahlen des Demo-Archivs um vier Nachrichten (drei eigene, eine Antwort) am 28. Oktober, in den Beispiel-Charts und den Screenshots.
- **Store:** `SessionAttachmentList` und `EventsAttachments` lesen die Metadaten der Anhänge, ohne die Daten zu laden; kein Schema, keine Migration.
- **Bilder über Kitty Graphics:** Im Anhang-Viewer erscheint ein Bild in Ghostty, kitty und herdr als echtes Bild, sonst bleibt es beim Text-Bild. Erkennung wie bei den Charts (einmal sondieren, mit Zeitlimit); neu `[tui] images = "auto" | "text" | "kitty"`. `NO_COLOR` schaltet immer auf Text. Beim Blättern, bei einer Größenänderung, beim Verlassen und beim Wechsel der Ansicht wird das Bild aus dem Terminal entfernt. Die Statuszeile nennt `image: kitty` oder `image: text (Grund)`. In keinem echten Terminal geprüft, nur im Pseudo-Terminal.

### Koordinator-Prompts zählen nicht mehr als Eingabe des Menschen

- **Per Terminal eingetippte Aufträge werden `automation`** ([#265](https://github.com/seletz/total-recall/issues/265)). Ein Koordinator, der mit `herdr agent prompt <name> "…"` oder `tmux send-keys` Text in das Terminal eines Workers schickt, erschien im Transkript des Workers als Eingabe des Menschen (`actor = human`, `input_kind` `typed` oder `pasted`) und dehnte Arbeitstag, Blöcke und Arbeitszeit. Ein unmittelbareres Signal gibt es im Format nicht: `origin.kind`, `promptSource` und `entrypoint` sind dieselben wie bei echter Eingabe. Deshalb **gleicht die Erkennung den Text ab**: Eine Eingabe ist `automation`, wenn eine andere Session höchstens 120 s vorher einen Tool-Aufruf hatte, dessen Argument denselben Text enthält (ohne Leerraum und Anführungszeichen verglichen, bei langen Texten der Anfang). Kein Muster nötig.
- **Konfiguration:** `[harness.claude.actors] prompt_window` (Standard `"120s"`, `"0s"` schaltet aus) und `prompt_commands` (Standard `["herdr agent prompt", "tmux send-keys"]`): Nur mit einem solchen Befehl passt ein kurzer Text wie „ok“. Neue Schlüssel, Minor.
- **Beim Einlesen und im Bestand:** `ingest` markiert die Eingaben im Zeitraum der neuen Events nach jedem Lauf, in beiden Richtungen: auch wenn der Aufruf des Koordinators erst nach der Eingabe des Workers eingelesen wird. `reindex --actors` wendet die Erkennung auf den Bestand an und nennt die Zahl (`of them were typed in by another session`). Keine Migration: Es ändern sich nur Werte, kein Schema. Wer sie ausführt, sichert vorher (`total-recall backup`) und sieht mit `reindex --actors --dry-run`, was sich ändert.
- **Auch Spawn-Aufträge aus Datei oder Variable** ([#269](https://github.com/seletz/total-recall/issues/269)): Beim Starten eines Workers steht der erste Auftrag oft nicht im Befehl, sondern kommt aus einer Datei, einer Variablen oder einer Schleife. Die **erste** Eingabe einer Session ist jetzt auch dann `automation`, wenn eine andere Session höchstens `prompt_window` vorher einen Start-Befehl (`[harness.claude.actors] spawn_commands`, Standard `["herdr agent start"]`) ausgeführt hat, der das Arbeitsverzeichnis oder den Branch dieser Session nennt, und danach einen Prompt-Befehl derselben Session den Auftrag geliefert hat. Eine Session, die du selbst öffnest, und alle späteren Eingaben bleiben `human`. Neuer Schlüssel, Minor; wirkt beim Einlesen und mit `reindex --actors`, ohne Migration. Auf dem lokalen Archiv kamen so 57 von 318 ersten Eingaben zu den 166 hinzu, die der Textabgleich schon fand; die Gründe, warum der Abgleich mit Write-Inhalten und eine Schleifen-Heuristik fehlen, stehen im [Design](../explanation/design.md#actor-klassifikation-claude-code).
- **Die Arbeitszeit sinkt** um die umgestuften Eingaben, an Tagen mit Koordinatoren spürbar: `stats --workday`, `--worktime`, die Diagramme und jede Abfrage über `actor = 'human'`. Das Demo-Archiv hat dafür ein Koordinator-Paar; ein Test prüft auf seiner `--json`-Ausgabe, dass die menschlichen Events um genau die umgestuften fallen und die Summen von Arbeitstag und Arbeitszeit weiter zu ihren Teilen passen.

- **Spawn-Erkennung: lange Aufrufe, Shell-Funktionen, mehrere Ziele** (Nachtrag zu #269). Die Erkennung las bisher nur das gespeicherte Argument eines Tool-Aufrufs, und das ist auf 1 KiB gekürzt: Ziele und Texte dahinter blieben unsichtbar, etwa bei einem Aufruf, der mehrere Worker aus einer Schleife startet. Sie holt jetzt, wo das Argument gekürzt wurde, den ganzen Aufruf aus der Rohzeile (`raw`); ohne Rohzeile bleibt der gekürzte Text. Außerdem gilt ein Aufruf, der eine zuvor definierte Shell-Funktion aufruft (Definition derselben Session, höchstens 10 Minuten davor, mit `herdr agent start` oder `prompt` im Rumpf), als Start- und Prompt-Befehl. Wirkt beim Einlesen und mit `reindex --actors`, ohne Migration, keine neuen Schlüssel. Auf dem lokalen Archiv: 38 Eingaben mehr durch den Textabgleich, 63 mehr durch den Spawn-Bezug (von 318 ersten Eingaben).

### Zeitleiste: weniger Seiten

- **`timeline` im MCP braucht weniger Seiten** ([#259](https://github.com/seletz/total-recall/issues/259)): Gemessen an einem Tag des Demo-Archivs mit `all` kam die Seitengröße zu rund 85 % aus den Metadaten je Event (Session-ID und -Name, Repo, beide Zeiten, Zähler) und nur zu rund 14 % aus dem Text. Neu gibt es den Parameter `--fields` (CLI) und `fields` (MCP): die Schlüssel der Events, die man haben will. Im MCP ist der Default kompakt (ohne `ts`, `session_name`, `repo`, `text_chars`), eine Seite trägt damit etwa 45 % mehr Events; `fields=all` bringt alles zurück. Die CLI ohne `--fields` und alle bisherigen Felder bleiben unverändert. Alle Seiten zusammen sind weiter byte-gleich die CLI-Ausgabe mit denselben Parametern; der Hinweis jeder Seite nennt `fields`, `text_width` und das Fenster als Mittel, die Zahl der Seiten zu senken.

### Tool-Nutzung in `stats`

- **`stats --tools --top N` ohne `--by`** ([Befehle](10-befehle.md#stats-tools), #258): kürzt `by_tool` auf die N meistgenutzten Tools, der Rest steht als ein Eintrag `other`; die Einträge ergeben weiter genau `total`. Vorher war `--top` ohne `--by` ein Fehler. Mit `--by` ändert sich nichts. Im MCP-Tool `stats` gilt dasselbe für `top` mit `tools`.
- **Geänderter Standard: `stats --tools --path` prüft nur Pfad- und Befehlsargumente** ([Befehle](10-befehle.md#stats-tools), #257): Bisher (v1.6.0) wurde der Glob auf die Argumente *jedes* Aufrufs geprüft, auch auf Nachrichten an andere Sessions, Prompts, URLs und MCP-Tools, die einen Pfad nur im Text nennen; im Test waren über 15 % der Treffer für einen Pfad solche Nachrichten. Jetzt zählen standardmäßig nur `Bash`, `Read`, `Edit`, `MultiEdit`, `Write`, `Glob`, `Grep` und `LS`. Das alte Verhalten gibt es mit `--path-in all` (MCP: `path_in: "all"`); wer Zahlen aus v1.6.0 vergleicht, setzt es. `--path-in` ist neu, ebenso das Feld `path_in` in der JSON-Ausgabe (`paths`, `all` oder `null` ohne `--path`). Die Gruppen und Tools ergeben weiter genau `total`.

### Arbeitstage

- **Einzelne Nachrichten in `stats --workday --blocks` erkennbar** ([#256](https://github.com/seletz/total-recall/issues/256)). Jeder Block hat jetzt `events` (Zahl der gezählten Events) und `single` (`true` bei genau einem Event); eine einzelne Nachricht nach einer langen Pause ist so von einem echten Block zu unterscheiden. Die Sekunden bleiben, nichts fällt weg; die Felder sind additiv. Pro Tag ergeben die `events` der Blöcke `human` plus `agent`. Die Tabelle markiert einen einzelnen Block mit `*`, das MCP-Tool `stats` mit `blocks` liefert die Felder auf jeder Seite.

### Behoben

- **Suche: Treffer auf dem Text einer Nachricht mit Bild zeigt das Bild** ([#184](https://github.com/seletz/total-recall/issues/184)). Eine Nachricht mit Bildern besteht aus dem Text-Event (`[Image #1] …`, ohne Blob) und einem Event je Bild. Der Treffer lag meist auf dem Text, trug kein `▣`, und `v` öffnete nichts. Jetzt zeigt das Text-Event die Anhänge der anderen Events seiner Transkriptzeile (`store.EventsAttachments`, kein Schema), und `v` öffnet das Bild.
- **`stats --workday --blocks`: die Sekunden stimmen jetzt** ([#256](https://github.com/seletz/total-recall/issues/256), seit v1.6.0). Mit Bruchteilsekunden in den Zeitstempeln (das echte Archiv hat Millisekunden) rundete jeder Block einzeln ab, `block_seconds` aber aus der ungerundeten Summe: Die `seconds` der Blöcke eines Tags ergaben zum Beispiel 28166, `block_seconds` sagte 28169. Jetzt werden die Blockgrenzen auf ganze Sekunden nach der ersten Aktivität des Tags abgerundet, bevor die Dauern gebildet werden. Damit ist `block_seconds` genau die Summe der `blocks[].seconds`, und `block_seconds` plus `break_seconds` ergeben genau `span_seconds`. Im `total` stehen die Summen der Tage: `span_seconds` ist die Summe der `span_seconds` der Tage (es konnte um wenige Sekunden abweichen) und `balance_seconds` ist `span_seconds` minus `target_seconds`.
- **`status` und TUI: ein nicht lesbares Backup-Verzeichnis ist „unknown“, nicht „none“** ([#274](https://github.com/seletz/total-recall/issues/274)). Liegt `[backup] dir` unter `~/Documents` und fehlt dem lesenden Prozess die macOS-Freigabe, zeigten `status` und TUI „last backup: none“ (rot), obwohl die Backups da waren. Jetzt steht `unknown` mit Grund und Hinweis (Freigabe geben, **danach das Terminal bzw. die App neu starten**, oder das Verzeichnis verlegen). Jedes Backup schreibt neben die Datenbank die Statusdatei `<db>.backup.json` (Zeit, Datei, Größe), aus der `status` die Zeit des letzten Backups liest, wenn das Verzeichnis nicht lesbar ist. Im JSON von `status` sind `last_backup_state` (`ok`, `none`, `unknown`), `last_backup_reason` und `last_backup_hint` dazugekommen (additiv; `last_backup` und `last_backup_at` bleiben). Siehe [Archiv warten](../how-to/60-wartung.md#backup-unbekannt).
- **`status` bei nicht lesbarem Backup-Verzeichnis: genauerer Hinweis** ([#274](https://github.com/seletz/total-recall/issues/274)). Der Hinweis nennt die macOS-Datenschutz-Freigabe nur noch, wenn das Verzeichnis wirklich unter `~/Documents`, `~/Desktop` oder `~/Downloads` liegt (mit dem Ordner), sonst „Dateirechte prüfen“. „Die Backups sind in Ordnung“ steht nur noch darin, wenn `<db>.backup.json` ein Backup der letzten 48 Stunden belegt.
- **`stats --worktime`: die Rohsekunden summieren exakt** ([#238](https://github.com/seletz/total-recall/issues/238)). Mit Bruchteilsekunden in den Zeitstempeln (das echte Archiv hat Millisekunden) wurde jeder Teil einzeln abgeschnitten, die Summe aber ungerundet gebildet: Die `projects[].raw_seconds` eines Tags ergaben zum Beispiel 21113, `days[].raw_seconds` sagte 21117. Jetzt zählen die Zeitstempel auf die Sekunde abgerundet (der Fehler liegt unter einer Sekunde je Tag), und Projekte und Sessions ergeben ihre Zelle, die Zellen den Tag, die Tage `total` und die Kategoriesummen ihre Zellen, exakt. `rounded_seconds` eines Projekts ist mit `rounding_scope = "category"` nicht summierbar; das steht jetzt in der Befehlsreferenz und in der Skill-Anleitung.
- **`status`: der Hinweis zum nicht lesbaren Backup-Verzeichnis unterscheidet die Fehlerart** ([#274](https://github.com/seletz/total-recall/issues/274)). Jeder Fehler beim Lesen außer „nicht vorhanden“ (`operation not permitted`, `permission denied`, Ein-/Ausgabefehler) ergibt den Zustand `unknown`; nur ein fehlendes oder leeres Verzeichnis ist `none`. Der macOS-Hinweis zur Datenschutz-Freigabe kommt nur bei `operation not permitted` unter `~/Documents`, `~/Desktop` oder `~/Downloads`; ein `permission denied` in diesen Ordnern ist ein gewöhnliches Dateirechte-Problem („Dateirechte prüfen“).
- **`doctor` weist auf ein Backup-Verzeichnis in iCloud hin** ([#274](https://github.com/seletz/total-recall/issues/274)). Liegt `[backup] dir` in einer iCloud-/File-Provider-Domain (macOS: Attribut `com.apple.file-provider-domain-id` auf dem Verzeichnis oder einem Elternverzeichnis), wird jedes Backup mitsynchronisiert, bei einem großen Archiv mehrere hundert MiB pro Tag. `doctor` sagt das jetzt (Text auf stdout, mit `--json` auf stderr und als Feld `backup_hint`, sonst `null`), ohne Einfluss auf den Exit-Code; Konfiguration und How-to „Archiv warten“ nennen die Alternative `~/Library/Application Support/total-recall/backups`. Der Standardpfad bleibt `~/Documents/total-recall`.
- **`status`: ein vorhandenes, aber nicht benutzbares Backup-Verzeichnis ist nie `none`** ([#274](https://github.com/seletz/total-recall/issues/274)). Auch wenn die Auflistung eine leere Liste oder „nicht vorhanden“ meldet, entscheidet jetzt eine Zugriffsprüfung des Verzeichnisses (`stat`, `access(2)`, Öffnen und Lesen): Existiert es, aber kein Lesen oder Betreten ist möglich, ist der Zustand `unknown` mit Grund und Hinweis. Nur ein wirklich fehlendes oder lesbares leeres Verzeichnis ist `none`. Zur Fehlersuche gibt es `go run ./tools/dirprobe VERZEICHNIS`, das zeigt, was das Betriebssystem für das Verzeichnis antwortet und was `total-recall` daraus macht.

## v1.6.0

### Was dieses Update mit dem Archiv macht

Dieses Release bringt Schema **v10**: eine neue Spalte `events.input_kind`, die bei menschlichen Eingaben sagt, **wie** sie ankamen ([#236](https://github.com/seletz/total-recall/issues/236)). Bisher stand für alles `actor = human`, ob die Nachricht getippt, eingefügt, als `!cmd` oder über Remote Control kam. Wer Arbeitszeit nachbuchen wollte, musste das aus Textmustern raten.

- **Werte:** `typed` (getippt), `pasted` (enthält einen eingefügten Block oder ein eingefügtes Bild oder Dokument, auch als reiner Platzhalter wie `[Image #2]` oder `[image image/png 84.5 KiB]`, etwa ein Review, das von einer anderen Session weitergereicht wurde), `bash` (`!cmd`), `remote` (Remote Control). `NULL` heißt unbekannt oder keine menschliche Eingabe: Agent, Peer, Automation und Tool haben nie einen Wert. Diktat ins Eingabefeld zählt als `typed`, der Harness unterscheidet es nicht vom Tippen.
- **Wo man sie sieht:** `show --json`, `search --json` und `timeline --json` (damit auch das MCP-Tool `timeline`) haben das neue Feld `input_kind` (String oder `null`), `show` im Text schreibt die Art hinter den Actor (`human (pasted)`). Nur neue Felder, nichts Bestehendes ändert sich.
- **Neue Events** bekommen die Art beim Ingest.
- **`migrate` füllt den Bestand** für die menschlichen Nachrichten von Claude Code aus Text und Rohzeile (`raw`). Ohne Rohzeile bleibt `NULL`, außer bei `bash` und `pasted`, die der Text allein entscheidet: Ohne Rohzeile lässt sich `typed` nicht von `remote` unterscheiden, und eine Vermutung wäre falscher als ein Fehlen. Events anderer Harnesses bleiben `NULL`.
- **Danach nachfüllen:** `reindex --actors` setzt die Art aus Text und Rohzeile neu (auch nach einer geänderten Actor-Regel: wird eine Nachricht zu `peer`, verliert sie ihre Art); `ingest --all --reread --rewrite-raw` holt sie aus den Transkripten, solange diese noch da sind.
- **Remote Control ist nicht belegt.** Im Format von Claude Code erkennt die Erkennung `remote` an `entrypoint` oder `origin.kind` mit den Werten `remote`, `remote-control` oder `bridge`. Diese Werte sind aus keinem echten Transkript belegt (im untersuchten Archiv ist `entrypoint` durchweg `cli`). Wer Remote Control nutzt, sollte prüfen, ob solche Events als `remote` ankommen, und sich melden, wenn die Namen anders lauten.

**Was das kostet**, gemessen auf einer Kopie des Demo-Archivs (Stand v9, 21 898 Events, davon 3 093 menschliche Nachrichten, 11,5 MB; drei Läufe):

| | `migrate` (v10) |
|---|---|
| Dauer | 0,14 s, einschließlich der Sicherungskopie |
| Datei | + 0,2 MB (11,49 MB auf 11,69 MB) |
| Freier Platz | etwa 14 MiB neben der Datenbank (Kopie und Migration) |

Danach: 3 091 `typed`, 1 `pasted`, 1 `remote`, keine unbekannte Art, weil alle Events eine Rohzeile haben. Die Messung am echten Archiv steht noch aus; die Migration liest nur die menschlichen Nachrichten, nicht das ganze Archiv.

**Die Schritte** ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)):

```sh
total-recall backup     # 1. sichern
total-recall migrate    # 2. Sekunden: legt die Spalte an und füllt sie
```

### Zeitleiste

- **`timeline`:** die Events eines Zeitfensters über alle Sessions, älteste zuerst, standardmäßig die Nachrichten des Menschen ([Befehle](10-befehle.md#timeline), #235). Filter `--since`/`--until` mit Uhrzeit (`--since` muss vor `--until` liegen, sonst `usage`-Fehler), `--project` (Name wie bei `stats --by project`), `--repo`, `--actor` (ein unbekannter Wert ist ein `usage`-Fehler; mit `--all` und ohne `--actor` gilt `all`); je Event lokale und UTC-Zeit, Session, Projekt und ein gekürzter Text. Neuer Befehl, nichts Bestehendes ändert sich (Minor).
- **MCP-Tool `timeline`:** dasselbe als Tool ([MCP anbinden](../how-to/55-mcp-anbinden.md)), mit `cursor`: ein Abend über alle Sessions kommt in Seiten aus ganzen Events, jede Seite gültiges CLI-JSON, alle Seiten zusammen sind byte-gleich die Ausgabe des Befehls. Neues Tool, Minor.

### Tool-Nutzung in `stats`

- **`stats --tools`** ([Befehle](10-befehle.md#stats-tools), #239): Zahl der `tool_use`-Events je Tool, gruppierbar mit `--by day|session|repo|project` und `--top N`. Die Gruppen ergeben immer die Gesamtzahl. `--path GLOB` filtert auf die Argumente der Aufrufe (Dateipfad der Datei-Tools als Ganzes, Bash-Befehl an beliebiger Stelle); die Grenzen der Pfaderkennung stehen in der Befehlsreferenz. Neue Flags und neue JSON-Felder, nichts Bestehendes ändert sich.
- **MCP:** das Tool `stats` hat die Parameter `tools` und `path`, `by` dazu die Werte `day`, `session` und `repo` ([MCP anbinden](../how-to/55-mcp-anbinden.md)). Das Ergebnis kommt wie alle großen Ergebnisse seitenweise (Seitenliste `groups`), `total` und `by_tool` stehen auf jeder Seite.

### Arbeitstage

- **Aktivitätsblöcke:** `stats --workday --blocks` ([#237](https://github.com/seletz/total-recall/issues/237)) liefert je Tag die Blöcke `{start, end, seconds}` statt nur erster und letzter Aktivität, dazu die Summe der Blöcke und der Pausen je Tag und im Total; die Blöcke ergeben mit den Pausen immer die Spanne. Ein Block endet bei einer Lücke über `block_gap` in `[work]` (neu, Default `30m`). Zählweise, Tagesgrenze und Mitternacht wie bei `--workday`. Nur neue Felder und ein neuer Schlüssel, ohne `--blocks` bleibt die Ausgabe unverändert. Im MCP-Tool `stats` ist es der Parameter `blocks`; die Blöcke bleiben mit ihrem Tag auf einer Seite des [Pagings](../how-to/55-mcp-anbinden.md).

### Arbeitszeit

- **Projekte ohne Kategorie:** `stats --worktime` ([#238](https://github.com/seletz/total-recall/issues/238)) führt ein Projekt ohne `[[worktime.category]]` weiter als eigene Kategorie, weist es aber aus: das JSON hat die Liste `uncategorized` (Projekt, Schlüssel, Remote, `raw_seconds`), ein Teil der Zeit in `days`, `categories` und `total`, die Summen bleiben gleich. Die Tabelle meldet sie auf stderr, wenn Kategorien konfiguriert sind.
- **`doctor` mit Hinweis:** nennt Projekte mit Aktivität in den letzten `--days` Tagen (Default 30), die kein `[[project]]` oder keine Kategorie haben; ohne Einfluss auf Exit-Code und JSON.

### Behoben

- **`doctor` meldet den Record-Typ `launched` nicht mehr als unbekannt** (#247). Er steht im Workflow-Journal neben `started` und `result` und ist ein reiner Marker ohne Felder; er wird verworfen. Den Agenten tragen `started` und `result`, die als Meta-Records im Archiv bleiben.
- **`doctor --json` zeigt den Hinweis auf nicht eingerichtete Projekte** ([#238](https://github.com/seletz/total-recall/issues/238)). Er stand bisher nur im Text, Agenten lesen `--json` und sahen ihn nie. Jetzt hat jeder Bericht der Liste das Feld `hints` (`project`, `key`, `missing`: `project` und/oder `category`, `last_active`), getrennt von den Befunden, deren Felder gleich bleiben. Hinweise sind keine Befunde: Der Exit-Code bleibt 0, auch wenn es nur Hinweise gibt; Exit-Code 2 heißt weiter Befunde.


## v1.5.0

### Bruch

**Die Ergebnisse der MCP-Tools werden nicht mehr gekürzt, sondern in Seiten geliefert** ([#230](https://github.com/seletz/total-recall/issues/230)). Dieser Bruch kommt ausnahmsweise in einer Minor-Version, weil es noch keine externen Nutzer des MCP-Servers gibt (wie bei v1.3.0). Seit v1.4.0 ([#226](https://github.com/seletz/total-recall/issues/226)) schnitt jedes Tool bei 32 KiB Listen ab; bei `stats` mit `worktime` und `sessions` für einen Monat blieben so 62 von 66 Kategorien und 37 von 117 Projekten übrig, und die Summen passten nicht mehr zu ihren Teilen. Ein MCP-Tool lässt jetzt nie mehr still Teile einer Liste weg, über die eine Summe gebildet wird.

Was sich an den Ergebnissen ändert:

- Ist das Ergebnis größer als 32 KiB, ist der erste Inhalt **eine Seite**: gültiges CLI-JSON mit denselben Feldern, aber nur mit einem Teil der Seitenliste (`days` bei `stats` mit `worktime` oder `workday`, `buckets` bei `period`/`by`, sonst `by_day`; `events` bei `show`; die Zeilen bei `search`, `sessions`, `memory`). Eine Seite enthält ganze Einträge: bei `stats` ganze Tage mit allen Kategorien, Projekten, Referenzen und Sessions.
- **Alles andere steht vollständig auf jeder Seite**, vor allem `total` und die Summen je Kategorie über den Zeitraum. Alle Seiten zusammen sind byte-gleich die kompakte CLI-Ausgabe.
- Der zweite Inhalt ist der Hinweis `{"page":{"index":2,"of":5,"unit":"days","from":8,"to":16,"total":31},"next":{"cursor":"…"},"hint":"…"}`. Die letzte Seite hat kein `next`.
- **`next.offset` entfällt.** Auch `show` meldet nur noch `next.cursor`. Der Parameter `offset` von `show` bleibt, er wählt wie `--offset` das Fenster der CLI.
- **Neuer Parameter `cursor`** bei `search`, `sessions`, `show`, `stats` und `memory`. `truncated` steht nur noch im Hinweis, wenn wirklich etwas fehlt (siehe unten); `cut` und `shortened_strings` gibt es nur noch dann.
- Nur ein **einzelner Eintrag**, der allein über 32 KiB liegt (zum Beispiel ein Tag mit sehr vielen Sessions), verliert noch Einträge der Detail-Listen `refs` und `sessions` und lange Texte; `categories`, `projects` und alle Zahlen bleiben vollständig. Der Hinweis hat dann `truncated: true` und `cut`. Reicht das nicht, kommt ein `usage`-Fehler mit dem Hinweis, den Zeitraum zu verkleinern oder `sessions`/`summary` wegzulassen, statt einer falschen Teilsumme.

**So stellt ein Agent um:**

1. Bei jedem Ergebnis den zweiten Inhalt lesen. Hat er `next`, ist das Ergebnis nicht vollständig.
2. Dasselbe Tool mit **denselben Argumenten** und zusätzlich `cursor` = `next.cursor` (unverändert) aufrufen, bis `next` fehlt.
3. Summen über Seiten nie aus den Seitensummen bilden, sondern aus den Einträgen der Seitenliste (`total` steht ohnehin auf jeder Seite vollständig).
4. Ein Cursor-Fehler (`usage`, „the result changed …“) heißt: Das Archiv hat sich zwischen zwei Seiten geändert. Ohne `cursor` neu beginnen.
5. Wer `offset` aus `next.offset` von `show` weitergegeben hat, nimmt jetzt `cursor`.

Die Seiten sparen keine Tokens: Jede trägt die Summen und alle anderen Felder neu. Wer nur die Summen braucht, grenzt vorher ein (kleinerer Zeitraum, `sessions`/`summary` aus) und kommt oft mit einer Seite aus. Die Anleitung für Agenten (`total-recall llm --skill`) und das [How-to](../how-to/55-mcp-anbinden.md#seiten) beschreiben das neue Verhalten.

### Cursor-Fehler und Hinweis im zweiten Block

- **Drei Meldungen für einen Cursor, der nicht passt** ([#230](https://github.com/seletz/total-recall/issues/230)): `invalid cursor` (kaputt oder keine Seite dieses Ergebnisses), `cursor belongs to a different query` (andere Argumente, etwa `since=2026-09-01` statt `10-01`, oder ein anderes Tool) und nur bei gleichen Argumenten und geändertem Archiv `the result changed since this cursor was issued`. Dazu trägt der Cursor jetzt einen Hash der Argumente ohne `cursor`.
- **Wo `page`, `next` und `hint` stehen:** im **zweiten** Content-Block, nicht im Daten-JSON des ersten. Das steht jetzt in der Beschreibung jedes Tools (`tools/list`) und im [How-to](../how-to/55-mcp-anbinden.md#seiten).

### Memory in der TUI

- **Memory-Viewer:** ++enter++ auf einem Memory-Treffer der Suche öffnet das Gedächtnis des Projekts ([Memory](30-tui.md#memory), #193): links die Dateien mit `MEMORY.md` als Index, gelöschte zuletzt, rechts der Inhalt als lesbares Markdown, die Datei des Treffers markiert. ++esc++ führt zur Suche zurück.
- **Verlauf je Datei:** ++enter++ auf einer Datei listet ihre Versionen mit Zeitpunkt und Größe, eine Löschung als eigene Zeile, und zeigt einen früheren Stand. Maus und Tasten wie im Rest der TUI; die Tasten sind als `memory_*` in `[keys]` änderbar.
- **Diff:** `d` im Verlauf zeigt den Zeilendiff gegen die Version davor, hinzugefügte Zeilen grün, entfernte rot; mit `c` wird eine Basis gemerkt, so lassen sich zwei beliebige Versionen vergleichen (#194).
- **Zeitleiste:** `t` zeigt je Projekt, was wann hinzukam, sich änderte oder gelöscht wurde, mit dem Diff der markierten Änderung rechts; ++enter++ springt in den Verlauf der Datei. Gilt ab dem Zeitpunkt, ab dem total-recall das Gedächtnis archiviert.
- **Demo-Archiv:** das erfundene Gedächtnis von `kompass` hat jetzt mehrere Versionen, einen wechselnden Index und eine gelöschte Datei, damit Verlauf und Screenshots etwas zu zeigen haben.

### Behoben

- **`doctor` meldet drei Record-Typen von Claude Code nicht mehr als unbekannt** (#229). `frame-link` (Artifact-Rahmen einer Session mit URL und Titel) und `artifact-autoreact-ledger` (kann Kommentar-Threads tragen, die nicht sicher in den Events stehen) bleiben als Meta-Records im Archiv. `artifact-comment-monitor` ist reiner Prozesszustand (PID, Job, „armed“) und wird verworfen. Bereits archivierte Zeilen bleiben unberührt.

## v1.4.0

### Was dieses Update mit dem Archiv macht

Dieses Release bringt die Schemas **v8** und **v9**. v8 ist eine kurze Migration ohne Datenbewegung, v9 füllt neue Spalten aus den Rohzeilen (Sekunden, siehe unten). Neu im Archiv ist das **Projekt-Gedächtnis** von Claude Code: die Markdown-Dateien, die der Agent je Projekt unter `~/.claude/projects/<projekt>/memory/` anlegt, ändert und löscht. Bisher standen sie nirgends im Archiv; wer wissen wollte, was der Agent sich zu einem Projekt gemerkt hatte, sah nur den Stand auf der Platte.

- **Was gespeichert wird:** jede Fassung jeder Gedächtnis-Datei, **maskiert** wie der Text der Events, als Blob einmal je Inhalt; eine Löschung als eigener Eintrag. Nichts davon ist ein Event: Suche, Statistik und Arbeitszeit bleiben, wie sie sind.
- **Ab wann:** ab dem ersten `ingest --all` (oder Hook) nach der Migration. Frühere Stände gibt es nicht, auch nicht aus den Transkripten.
- **Datenschutz:** Das Gedächtnis enthält oft persönliche Notizen über dich, deine Arbeit und andere Menschen. Was der Agent löscht, bleibt im Archiv und in den Backups. Abschaltbar mit `ingest.store_memory = false` ([Datenschutz](../explanation/datenschutz.md#gedaechtnis)).

**Was das kostet**, gemessen auf einer Kopie eines echten Archivs (Stand v7, 803 MB, 35 Projekte mit Gedächtnis, 905 Dateien, 1,9 MiB):

| | `migrate` | erster `ingest --all` | Lauf ohne Änderung |
|---|---|---|---|
| Dauer | 0,9 s | 0,63 s für das Gedächtnis | 10 ms je Hook |
| Datei | + 0,2 MB | + 4,8 MiB | |

Die Inhalte liegen komprimiert mit 1,1 MiB in `blobs`, den Rest belegt der Volltextindex mit seiner Kopie des Texts. In 42 der 905 Dateien hat die Maskierung etwas ersetzt. 11 der 35 Projekte haben keine Transkripte mehr und keine passende Session im Archiv; sie heißen in `memory` wie ihr Verzeichnis bei Claude Code, bis eine Session dafür auftaucht.

**Die Schritte** ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)):

```sh
total-recall backup      # 1. sichern
total-recall migrate     # 2. Sekunden: legt die Tabellen für das Gedächtnis an und füllt die Token-Spalten
total-recall ingest --all  # 3. das Gedächtnis aufnehmen, wie es jetzt ist (sonst beim nächsten Hook)
```

Außerdem **teilt das Archiv die Eingabe-Token auf** ([#185](https://github.com/seletz/total-recall/issues/185)): `events.tokens_in` war die Summe aus frischer Eingabe, Cache-Schreiben und Cache-Lesen, in einem echten Archiv zu 97 % Cache-Lesen, und taugte so nicht für Kostenabschätzungen. Neu sind die Spalten `tokens_cache_read` und `tokens_cache_write` (Schema v9). `tokens_in` bleibt die Summe, bestehende Zahlen ändern sich nicht. `migrate` füllt die Spalten aus `usage` in `raw`; Events ohne Rohzeile bleiben `NULL` (unbekannt). Neue Events bekommen sie beim Ingest. `stats --json` hat die Aufteilung immer (Feld `tokens`, nur ein neues Feld), `stats --tokens` zeigt sie in der Tabelle ([Befehlsreferenz](10-befehle.md#stats-tokens)). Thinking-Tokens sind in `output_tokens` enthalten und nicht einzeln gespeichert.

**Was das kostet**, gemessen auf einer Kopie eines echten Archivs (Stand v7, 249 041 Events, 88 416 mit Token-Angaben):

| | `migrate` (v8 und v9) | davon v9 |
|---|---|---|
| Dauer | 4,8 s | 3,9 s |
| Datei | + 4 MB (786 MiB auf 790 MiB) | |

87 539 der 88 416 Events hatten eine Rohzeile mit `usage` und sind aufgeteilt; 877 bleiben `NULL` und zählen in `stats` als `unsplit`. Von 25,3 G Eingabe-Token waren 24,5 G Cache-Lesen, 0,54 G Cache-Schreiben und 1,7 M frische Eingabe.

Außerdem neu im Archiv sind die **Sicherungskopien bearbeiteter Dateien**: Bevor Claude Code eine Datei ändert, legt es eine Kopie unter `~/.claude/file-history` ab, und es löscht sie zusammen mit den Transkripten. Der normale Ingest liest sie jetzt mit und legt sie einmal je Inhalt als Blob ab; Textdateien werden dabei maskiert, Binärdateien folgen `ingest.store_blobs` ([#183](https://github.com/seletz/total-recall/issues/183), [Datenschutz](../explanation/datenschutz.md)). Wer das nicht will, setzt `ingest.store_file_history = false`.

Für den Bestand gilt dasselbe wie bei v1.3.0: Was Claude Code schon gelöscht hat, ist weg. Die Kopien, die noch da sind, holt ein Reread:

```sh
total-recall backup                               # 1. sichern
total-recall ingest --all --reread --rewrite-raw  # 2. Sicherungskopien aus den noch vorhandenen Transkripten nachtragen
total-recall maintenance                          # 3. Platz der ersetzten Zeilen freigeben
```

Schritt 2 lässt sich abbrechen und wiederholen. Ein späterer Reread verliert nichts, wenn die Kopien inzwischen gelöscht sind: Ein Meta-Record, dessen gespeicherte Zeile auf mehr Blobs verweist als die neue, bleibt, wie er ist (`N meta records kept` in der Zusammenfassung).

**Was die Datei-Historie kostet**, gemessen auf einer Kopie eines echten Archivs (Schema v7, 544 Sessions, 242 141 Events, 549 Transkripte):

| | vorher | nach Reread | nach `maintenance` |
|---|---|---|---|
| Datei | 762 MiB | 942 MiB | 914 MiB |
| Backup (`.db.zst`) | 476 MiB | | 596 MiB |
| Dauer | | 6 min 0 s | 8 s |

Dazu kamen 3 207 Sicherungskopien als Blobs, 199 MiB wie geliefert, 71 MiB gespeichert (zstd). 638 Kopien in 12 Transkripten waren schon gelöscht; ihre Records bleiben ohne Verweis, je Transkript steht eine Zeile im Log. Keine Kopie lag über der Grenze von 16 MiB. Die Zahlen enthalten auch, was seit dem letzten Ingest des Archivs neu war (345 Events, 1 648 Meta-Records).

### Grafiken

- **Neue Optik** ([#213](https://github.com/seletz/total-recall/issues/213)): `total-recall chart` zeichnet mit transparentem Hintergrund und mittelgrauem Text (`#8b8b8b`), kompakter, mit leicht gerundeten Ecken und Werten als Tooltip; die Grafiken passen in helle und dunkle Notizen. Neu in `[chart]`: `background`, `text`, `scale_orange`, `scale_blue`, `palette`; neu `--background`. `heatmap` ist jetzt ein optionaler Override (Default: leer, der Kalender nimmt `scale_orange`). Der Hintergrund ist nicht mehr weiß: wer ihn weiß will, setzt `background = "#ffffff"`.
- **`chart workday`** ([#214](https://github.com/seletz/total-recall/issues/214)): die Arbeitstage der TUI als Grafik, mit Kernzeit, Soll, Feiertagen und Überlauf nach Mitternacht; auch Teil von `chart all`.

### Agenten

- **MCP-Server `total-recall mcp`** ([#219](https://github.com/seletz/total-recall/issues/219)). Ein lokaler MCP-Server über stdio, den Claude Code als Unterprozess startet (kein Port, kein Daemon, nur lesend). Tools: `search` (mit `type` und `project` wie [`search`](10-befehle.md#search), `limit` gilt je Typ), `sessions`, `show`, `stats`, `memory`, `status`; jedes liefert die `--json`-Ausgabe des gleichnamigen Befehls, Fehler als dasselbe Fehlerobjekt mit `isError`. Die Ausgabe ist bei **jedem** Tool auf 32 KiB begrenzt (Claude Code nimmt etwa 25 000 Tokens an): Listen werden nach ganzen Einträgen gekürzt, bei Objekten wie `stats` zuerst die verschachtelten Listen (die Sessions je Tag und Kategorie), dann lange Texte; der erste Inhalt bleibt gültiges CLI-JSON, ein zweiter nennt die Kürzung (`cut`, `next.offset`) und wie man eingrenzt. Jeder Aufruf öffnet das Archiv neu, schreibgeschützt; ein älteres Schema meldet den Hinweis auf `migrate`, eine mit `maintenance` ausgetauschte Datei braucht keinen Neustart. Die Umsetzung ist klein und ohne neue Abhängigkeit. [`mcp print`](10-befehle.md#mcp) gibt den Eintrag aus (JSON oder die Zeile `claude mcp add`), die Seite Setup der TUI prüft ihn und zeigt ihn, geschrieben wird nichts. `llm --skill` beschreibt den Server. Die Tool-Namen und Parameter sind Teil der [stabilen Schnittstelle](60-versionierung.md). Anleitung: [Archiv per MCP anbinden](../how-to/55-mcp-anbinden.md), [Datenschutz](../explanation/datenschutz.md#mcp).

### Archiv

- **Datei-Historie von Claude Code** ([#183](https://github.com/seletz/total-recall/issues/183)). Die Records `file-history-snapshot` und `file-history-delta` verweisen jetzt mit `"blob":"blob:sha256:<hex>"` auf den Inhalt der Kopie, der einmal je Inhalt in `blobs` liegt (`text/plain` maskiert, sonst `application/octet-stream`), verknüpft über `meta_blobs` ([Schema](40-schema.md#session_meta)). Neuer Schlüssel `ingest.store_file_history` (Default `true`, [Konfiguration](20-konfiguration.md)). [`blob HASH`](10-befehle.md#blob) gibt eine Kopie aus, Text auch auf ein Terminal. [`status`](10-befehle.md#status) teilt die Blobs nach Art auf (`attachments`, `JSON values`, `files`; JSON `blob_kinds`), die TUI nennt die Kopien auf der Seite *status*.

- **[`memory`](10-befehle.md#memory)** zeigt das archivierte Projekt-Gedächtnis: je Projekt die Dateien, wie sie jetzt sind oder mit `--at DATUM` waren, mit `--deleted` auch gelöschte; `--history DATEI` listet alle Fassungen einer Datei, `--grep WÖRTER` sucht im aktuellen Inhalt (eigener Volltextindex, getrennt von `search`). `--project` schränkt auf Projekte ein, Namen wie bei `stats --by project`. Den Inhalt einer Fassung gibt [`blob`](10-befehle.md#blob) aus, `blob --json` nennt unter `memory` die Dateien, die ihn hatten ([#192](https://github.com/seletz/total-recall/issues/192)).
- [`status`](10-befehle.md#status) hat eine Zeile `memory` (Dateien, Projekte, Löschungen, Fassungen, Größe), JSON `memory_projects`, `memory_files`, `memory_deleted`, `memory_versions`, `memory_bytes`, `memory_stored_bytes`. Die [Ingest-Zusammenfassung](10-befehle.md#ingest) meldet `memory: N new versions, M deleted`, wenn sich etwas geändert hat.
- Neuer Schalter [`ingest.store_memory`](20-konfiguration.md#ingest) (Default `true`).

### Suche

- **Suche über Objekttypen** ([#196](https://github.com/seletz/total-recall/issues/196), Teil von [#195](https://github.com/seletz/total-recall/issues/195)). [`search --type T[,T…]`](10-befehle.md#search) sucht außer in Events (`event`, weiter der Default) auch in Sessions (`session`: Name, Titel, Agentenname) und im Projekt-Gedächtnis (`memory`: aktueller Inhalt, dieselben Dateien wie `memory --grep`). Die Treffer kommen nach Typ gruppiert in der Reihenfolge von `--type`; `--limit` gilt je Typ, und die Textausgabe meldet auf stderr, wie viele Treffer ein Typ hätte (`event: 20 of 134 hits`). `attachment`, `meta` und `file` sind als Namen reserviert und noch nicht durchsuchbar. Ein Filter, der für einen gewählten Typ nicht gilt (etwa `--actor` bei `memory`, `--raw` bei `session`), ist ein `usage`-Fehler. Ohne `--type` bleibt die Textausgabe, wie sie war.
- **`search --project P`** schränkt jeden Typ auf ein Projekt ein; der Name ist derselbe wie bei `stats --by project` (Definitionen `[[project]]` zuerst), sonst zählt ein Teil von Name, Pfad oder Remote-URL. Wirkt auch mit `--by-session`.
- **JSON:** Neue Felder an den Event-Treffern von `search --json`: `type` (immer `event`) und `project` (Projektname der Session, ein Subagent zählt zu seiner Eltern-Session; `null` ohne Verzeichnis). `rank` gab es schon. Die Treffer der Typen `session` und `memory` haben dieselben Kernfelder (`type`, `session_id`, `session_name`, `repo`, `project`, `ts`, `snippet`, `rank`) und eigene dazu, beschrieben in der [Befehlsreferenz](10-befehle.md#search). Die Zeilen von `--by-session` bleiben unverändert und haben kein `type`: Sie fassen Treffer zusammen, sie sind keine.
- Keine Migration: Jeder Typ sucht in seinem eigenen Index (`events_fts`, `memory_fts`, die Namensspalten von `sessions`). Gemessen auf einer Kopie eines echten Archivs (248 552 Events, 911 Gedächtnis-Dateien) war ein gemeinsamer Index nicht schneller (Top 20 über Events und Gedächtnis je 4–40 ms, getrennt ebenso), bei einem Typfilter langsamer (nur Gedächtnis: 0,1–0,5 ms getrennt, 3–30 ms gemeinsam) und hätte einen Neuaufbau als Migration (19 s, + 72 MB) gekostet.

### TUI

- **Suche über Objekttypen in der TUI** ([#197](https://github.com/seletz/total-recall/issues/197), Teil von [#195](https://github.com/seletz/total-recall/issues/195)). Die Suche hat einen **Typ-Umschalter** in der Linie unter der Eingabe: `event` (Default), `session` und `memory`, einzeln oder zusammen, per Klick oder mit `e`, `s`, `m` (`search_type_event`, `search_type_session`, `search_type_memory`). Mit mehreren Typen steht vor jeder Gruppe eine Kopfzeile mit der Zahl der Treffer, bei einem Treffer-Limit `200 of 1234`; jeder Typ hat sein eigenes Format (Event: Zeit, Session, Actor; Session: Name, Zahl der Events, Projekt; Memory: Projekt und Datei). Mit dem Default sieht die Liste aus wie bisher, nur die Linie trägt jetzt den Umschalter.
- **Projekt-Pin.** Rechts in derselben Linie steht `project: all`. `p` pinnt das Projekt des markierten Treffers (nochmal `p` hebt den Pin auf), `P` oder ein Klick auf das Wort öffnet die Liste der Projekte (`all projects` hebt auf), das `✕` löscht den Pin. Der Pin gilt für jeden Typ, mit demselben Projektnamen wie `search --project`. Filter, die ein Typ nicht anwendet (Actor bei Sessions und Memory, Rohsyntax bei Sessions), lässt die TUI für diesen Typ weg, statt einen Fehler zu zeigen.
- **Viewer in der Vorschau.** Die Vorschau wählt den Viewer nach dem Typ des markierten Treffers: den Austausch um eine Nachricht wie bisher; bei einem Tool-Aufruf oder einer Tool-Ausgabe **Eingabe und Ausgabe getrennt**, JSON eingerückt; bei einer Session den Kopf und die ersten Nachrichten; bei einer Memory-Datei den Inhalt als **lesbares Markdown** mit Projekt und Datei im Kopf. Die Viewer teilen eine Schnittstelle (`internal/tui/viewer`), in die spätere Viewer für Bilder und Diffs einhängen. Eine Session öffnet ++enter++ wie einen Event-Treffer; eine Memory-Datei hat noch keine Detailansicht.
- **Setup-Zeile `mcp`** ([#219](https://github.com/seletz/total-recall/issues/219)). Die Seite Setup der Ansicht Config prüft, ob der MCP-Server bei Claude Code eingetragen ist (Schlüssel `mcpServers` in `~/.claude.json` und `.mcp.json`, nur gelesen), und zeigt bei markierter Zeile den Befehl und den JSON-Eintrag; ++c++ kopiert den Befehl. Die Taste heißt jetzt „copy hook or MCP block“.
- **Projektnamen in der Projektfarbe** ([#210](https://github.com/seletz/total-recall/issues/210)). Die Seite Projects der Ansicht Config zeigt die Namen in Liste und Formular in derselben Farbe wie Statistik und Aktivität: die konfigurierte Farbe, sonst die automatische. Die markierte Zeile hat ihren Hintergrund jetzt über die ganze Breite, und zu dunkle oder zu helle Farben bleiben auf ihm lesbar. Ohne Farben (`NO_COLOR`) bleibt der Name normal.

### Behoben

- **Letztes Backup nach Zeitpunkt statt nach Dateiname** ([#209](https://github.com/seletz/total-recall/issues/209)). Lagen an einem Tag `archive-YYYY-MM-DD-1505.db.gz` (15:05) und ein späteres `archive-YYYY-MM-DD.db.zst` (22:03), galt das ältere als neuestes. `status`, Config-Seite, Setup, `backup --if-older` und die Aufbewahrung (die letzte Kopie eines Monats) bestimmen den Zeitpunkt jetzt einheitlich, in jedem Format: Datum und Uhrzeit aus dem Namen, ohne Uhrzeit im Namen die Änderungszeit der Datei. Liegt sie nicht auf dem Tag des Namens, etwa nach dem Kopieren auf einen neuen Rechner, zählt der Beginn dieses Tages. Dateien mit unmöglichem Datum im Namen (`archive-2026-13-01.db.zst`) gelten nicht mehr als Backup; die Aufbewahrung lässt sie liegen.
- **Text der Aktion `backup`** in der Config-Ansicht: Er nennt jetzt die Backups, und `keep_monthly = 0` heißt dort richtig `all monthly backups` statt `0 monthly`, denn `0` behält alle Monatskopien.
- **Markierte Zeile auf Settings, Actions und Setup** ([#216](https://github.com/seletz/total-recall/issues/216)). Der Hintergrund reißt hinter farbigem oder fettem Text nicht mehr ab, sondern läuft über die ganze Zeile, und farbige Schrift auf der Markierung bleibt lesbar.

## v1.3.1

### Behoben

- [`ingest`](10-befehle.md#ingest) meldet Meta-Records wieder richtig: Die Zusammenfassung zeigte immer `0 meta records`, die Records selbst wurden gespeichert ([#201](https://github.com/seletz/total-recall/issues/201)).
- `ingest --reread --rewrite-raw` zählt Zeilen der Tabellen statt Vorkommen im Transkript und trennt Events von Meta-Records: `N events and M meta records raw rewritten` statt `N raw rewritten`. Bisher zählte jeder Zustands-Record, den Claude Code jede Runde neu schreibt, bei jedem Vorkommen, auch wenn derselbe Lauf die Zeile eben erst angelegt hatte ([#201](https://github.com/seletz/total-recall/issues/201)).
- **`backup` ersetzt kein vorhandenes Backup mehr** ([#200](https://github.com/seletz/total-recall/issues/200)). Seit v1.3.0 löschte ein zweites Backup am selben Tag die `.db.gz` oder `.db` dieses Tages, frühere Versionen überschrieben die Kopie des Tages. Jetzt bleiben alle Kopien liegen: Hat der Tag schon eine, bekommt die neue die Uhrzeit in den Namen (`archive-YYYY-MM-DD-HHMM.db.zst`), in derselben Minute zusätzlich eine laufende Nummer. Das gilt auch für parallele Läufe und für das Backup von `maintenance`. `restore`, `status`, `backup --if-older`, die Config-Seite und das Setup der TUI kennen die neuen Namen.
- **Aufbewahrung nachvollziehbar.** Gelöscht wird nur noch über `keep_daily` und `keep_monthly`, die ältesten Kopien zuerst, und jede gelöschte Kopie steht als `backup: pruned …` im Log, auch beim Lauf von `maintenance`. `keep_daily` zählt jetzt Tage statt Dateien: Von den letzten sieben Tagen mit Backup bleiben alle Kopien, mehrere Backups an einem Tag verdrängen keine älteren Tage. Im Backup-Ordner können daher mehr Dateien liegen als `keep_daily` angibt.
- **Anonymisierte Kopie ohne Bilder und System-Prompts** ([#206](https://github.com/seletz/total-recall/issues/206)). `tools/anonymize` leerte seit v1.3.0 die Meta-Records, ließ aber `blobs` und `event_blobs` stehen: Eine anonymisierte Kopie enthielt weiter jeden Screenshot, jedes Dokument und jeden System-Prompt des Archivs. Jetzt sind alle Blobs und ihre Verknüpfungen in der Kopie leer. Das Archiv selbst war nie betroffen.

## v1.3.0

### Was dieses Update mit dem Archiv macht

Dieses Release bringt Schema **v7** (zwei kurze Migrationen, v6 und v7) und ändert, was im Archiv liegt. Grundsatz: Das Archiv soll ohne die Transkripte auskommen, die Claude Code nach einigen Wochen löscht; „lässt sich aus dem Transkript neu schreiben“ gilt nicht mehr als Sicherheitsnetz.

**Eine Ausnahme von der Regel, dass fertige Migrationen nicht geändert werden.** Migration 5 (v1.2.0) hat `raw` beim Umbau zum komprimierten BLOB auf einen Auszug entschlackt (ohne Buchhaltung der Harness, Token-Zahlen, Diffs). Dieser Schritt ist nachträglich entfernt worden: Migration 5 komprimiert jetzt nur noch. Das bricht die Forward-only-Regel einmal und mit Absicht, denn ein Archiv, das noch auf v4 steht, behält beim Update so alle Felder, statt sie erst zu verlieren und dann aus den Transkripten zurückzuholen. Es gibt noch keine fremden Benutzer, die ein v4-Archiv mit v1.2 migriert hätten; dokumentiert bleibt es trotzdem.

**Was je nach Ausgangslage passiert:**

- **Archiv auf v4** (bis v1.1.x): `migrate` komprimiert `raw` und behält alle Felder. Was damals wegen `raw_max_bytes` (16 KiB) nicht gespeichert wurde, holt der Reread aus den Transkripten.
- **Archiv auf v5** (v1.2.x): `raw` bleibt der Auszug von v1.2, bis `ingest --all --reread --rewrite-raw` gelaufen ist. Danach ist jede Zeile vollständig, deren Transkript noch da ist.
- **Transkript schon gelöscht:** Der Auszug (oder die leere Zeile) bleibt, wie er ist. Was weg ist, bleibt weg; deshalb den Reread bald nach dem Update ausführen (Claude Code löscht nach `cleanupPeriodDays`, standardmäßig 30 Tagen).

**Was neu gespeichert wird:**

- **Vollständige Rohzeilen**, ohne Größengrenze (`raw_max_bytes` ist jetzt 0): jede Transkriptzeile, wie sie war, maskiert und komprimiert ([#180](https://github.com/seletz/total-recall/issues/180)).
- **Bilder und Dokumente als Blobs**, einmal je Inhalt. Sie werden **nicht maskiert**, ein Screenshot mit einem Token darin liegt unverändert im Archiv; `ingest.store_blobs = false` verwirft sie ([#181](https://github.com/seletz/total-recall/issues/181), [Datenschutz](../explanation/datenschutz.md)).
- **Meta-Records**: Records, die keine Nachricht sind, aber zur Session gehören, darunter der **System-Prompt und die Tool-Definitionen** jeder Runde, die geladenen `CLAUDE.md`-Dateien, Hook-Ausgaben, während der Arbeit getippter Text, Modus, Pull Request, Kosten, Datei-Historie ([#182](https://github.com/seletz/total-recall/issues/182), [Datenschutz](../explanation/datenschutz.md)). System-Prompts und Tool-Definitionen liegen maskiert und einmal je Inhalt über alle Sessions als Blob; `store_blobs = false` lässt sie **nicht** aus, abschalten geht nur über `skip_record_types`.

**Was das kostet**, gemessen auf einer Kopie eines echten Archivs (Stand v5, 532 Sessions, 239 791 Events, 534 Transkripte, alle noch vorhanden):

| | vorher (v5) | nach `migrate` | nach Reread | nach `maintenance` |
|---|---|---|---|---|
| Datei | 453 MiB | 469 MiB | 854 MiB | 830 MiB |
| Backup (`.db.zst`) | 224 MiB | | | 526 MiB |
| Dauer | | 0,6 s | 4 min 36 s | 8 s |

Davon `raw` 271 MiB in 240 061 Events (komprimiert, Faktor 3,3), Bilder und Dokumente 904 Blobs mit 108 MiB, Meta-Records 49 MiB in 76 766 Zeilen, darin System-Prompts und Tool-Definitionen als 517 JSON-Blobs, 38 MiB roh, 13 MiB gespeichert (356 verschiedene Request-Formen aus 951 Records, 161 verschiedene System-Prompts und Tool-Listen aus 1 491 Snapshots). `migrate` braucht neben der Datenbank Platz für die Kopie `archive.db.pre-v5.bak` (566 MiB in dem Beispiel, es prüft das vorher); die Kopie kann weg, sobald alles läuft. Der Reread schreibt jede Zeile neu, die Datei wächst dabei bis `maintenance` auf ihre Endgröße plus Freiliste.

**Die Schritte, in dieser Reihenfolge** ([Aktualisieren](../how-to/10-installieren.md#aktualisieren)):

```sh
total-recall backup                               # 1. sichern
total-recall migrate                              # 2. Sekunden: legt vier Tabellen an
total-recall ingest --all --reread --rewrite-raw  # 3. Rohzeilen, Bilder und Meta-Records aus den Transkripten nachtragen
total-recall maintenance                          # 4. Platz der ersetzten Zeilen freigeben
```

Schritt 3 lässt sich abbrechen und wiederholen und funktioniert nur für Transkripte, die noch da sind; die Hooks füllen danach alles Neue von selbst.

Neu festgelegt ist, was bei total-recall im Sinne von Semantic Versioning stabil ist: Befehle, Flags, JSON-Ausgabe, Config-Schlüssel, Exit-Codes und Hooks. Schema, Views, `raw`, Backup-Format und TUI sind es nicht, und ein neues Schema ist eine Minor-Version, weil die Migration nur von Hand läuft; v1.2.0 hielt sich bereits daran. Die Seite [Versionierung](60-versionierung.md) sagt, was das für eigene Skripte heißt ([#190](https://github.com/seletz/total-recall/issues/190)).

### Archiv

- **Meta-Records (Schema v7).** Records der Harness, die keine Nachricht sind, aber zur Session gehören, landen in der neuen Tabelle `session_meta`: bei Claude Code der eingefügte Kontext (`attachment`: die geladenen `CLAUDE.md`-Dateien, @-erwähnte Dateien, Ausgaben der Hooks, der System-Prompt als `prompt_snapshot`, …), während der Arbeit getippter Text (`queue-operation`, auch entfernter), Modus und Pull Request (`pr-link`), Kosten je Modell (`cost-state`), System-Prompt und Tool-Definitionen je Request-Form (`api-request-shape`), der Index der Datei-Historie, das Workflow-Journal, und jeder Typ, den der Adapter nicht kennt. Je Record die ganze Zeile, maskiert und komprimiert wie `raw`; gleicher Inhalt je Session einmal; kein Event, nicht in Suche und Statistik. System-Prompts und Tool-Definitionen stehen nicht in der Zeile, sondern als JSON-Blob einmal je Inhalt über alle Sessions (`blobs`, `meta_blobs`; `blob HASH` gibt sie aus). Draußen bleiben der API-Request-Cache (`api-request`, `api-request-blob`: 1,25 GB auf einem lokalen Archiv, wiederholt nur die Nachrichten), `last-prompt` und sieben Attachment-Subtypen (Kataloge, Erinnerungen); `skip_record_types` nimmt jetzt auch `attachment/<subtyp>`. `status` zeigt Zahl und Größe (`meta records`), die Ingest-Zusammenfassung `N meta records`; die Zeile `blobs` zählt die JSON-Blobs mit. Messung und Entscheidung je Typ im [Design](../explanation/design.md#session_meta), was neu gespeichert wird unter [Datenschutz](../explanation/datenschutz.md) ([#182](https://github.com/seletz/total-recall/issues/182)).
- **Rohzeilen wieder vollständig, ohne Limit** ([#180](https://github.com/seletz/total-recall/issues/180)). `events.raw` ist die ganze Transkriptzeile, nicht mehr der Auszug von v1.2.0 (der Buchhaltung, Token-Zahlen und Diffs wegließ), und `ingest.raw_max_bytes` ist jetzt `0` (keine Grenze; bis v1.2 wurden Zeilen über 16 KiB ganz verworfen). Dafür gibt es ein zweites Kompressions-Wörterbuch, trainiert auf vollständigen Zeilen; Archive mit dem alten bleiben lesbar. Migration 5 beschneidet die Zeilen eines v4-Archivs nicht mehr.
- **Bilder und Dokumente als Blobs** ([#181](https://github.com/seletz/total-recall/issues/181)). Screenshots, die du in eine Session einfügst, und Bilder oder PDFs, die ein Werkzeug liest, kommen einmal je Inhalt (SHA-256) in die neue Tabelle `blobs`; in der Rohzeile steht an ihrer Stelle ein Verweis mit dem Hash, aus beidem lässt sich die Zeile Byte für Byte wiederherstellen ([Schema](40-schema.md#blobs)). PNG und JPEG liegen wie geliefert, PDF und Text zstd-komprimiert. `ingest.store_blobs = false` schaltet das ab. Bilder werden **nicht maskiert** ([Datenschutz](../explanation/datenschutz.md)).
- Eingefügte Bilder sind jetzt ein Event mit Platzhalter (`[image image/png 84.3 KiB]`), auch im Text eines Tool-Ergebnisses; frühere Versionen übersprangen diese Blöcke, `--reread` legt die Events nach.

### Behoben

- **Geheimnisse in JSON-Arrays wurden in `raw` nicht erkannt.** Ein String in einem Array hat keinen eigenen Schlüssel und bekam deshalb nur die Textregeln, nicht die Prüfung auf ein ganzes hochentropisches Token; ein Geheimnis ohne bekanntes Format hinter `"--api-key"` in einer Argumentliste blieb stehen. Jetzt gilt für Array-Elemente dieselbe Prüfung wie für Objektwerte, mit dem Schlüssel des Arrays: unter `"passwords": [...]` wird jedes Element maskiert, ein einzelnes hochentropisches Token ≥ 32 Zeichen wird `«redacted:high_entropy»` (nicht unter Bezeichner-Schlüsseln wie `messageIds`), und steht davor eine Option mit sensiblem Namen (`--token`, `--api-key`, `--password`, …), wird das Element auch dann `«redacted:secret»`, wenn es kurz ist. Prosa, Befehle, Pfade, Diffs, SHAs, UUIDs und Werkzeugnamen wie `mcp__server__tool` in Arrays bleiben erhalten; auf den Rohzeilen echter Transkripte änderte sich ein winziger Bruchteil der Array-Elemente, im gespeicherten Auszug praktisch keines. `text` war nie betroffen. Bestehende Archive bekommen die neu maskierten Rohzeilen mit dem Lauf `ingest --all --reread --rewrite-raw`, der ohnehin zu den Update-Schritten dieser Version gehört ([#179](https://github.com/seletz/total-recall/issues/179), siehe [`ingest`](10-befehle.md#ingest)); Transkripte, die inzwischen gelöscht sind, behalten ihre alte Rohzeile ([#162](https://github.com/seletz/total-recall/issues/162), [Design](../explanation/design.md#redaction)).

### TUI

- **Einstellungen wirken sofort.** Die Seite [Settings](30-tui.md#settings) der Ansicht Config übernimmt mehr Werte ohne Neustart: die Tastenbelegung `[keys]` (Tasten, Fußzeile und Hilfe aller Ansichten), `day_start` und die Tabelle `[work]` (Kernzeiten, Ziel und Grenzen zeichnen die Aktivität neu; Tagesgrenze und Bundesland laden das Fenster neu und markieren die Feiertage der Statistik neu; `count` schaltet die Zählweise um) sowie `tui.activity_projects`. Fenster, Markierung, Scrollposition und Eingabe bleiben dabei erhalten, wie schon bei `reload`, `mouse` und den Projektdefinitionen. Die Zeile `default` sagt zu jedem Schlüssel, was eine Änderung tut: `applied at once`, `takes effect at the next start` (`db`, `timezone` und die Startzustände der Ansichten) oder `used by the next command or action` (alles, was die TUI nicht selbst nutzt); die Meldung nach dem Schreiben wiederholt es. Eine im Editor geänderte Tabelle mit einem Fehler lässt die bisherigen Werte in Kraft ([#165](https://github.com/seletz/total-recall/issues/165)).

- **Die Aktivität je Tag füllt die Höhe.** Bisher zeigte die Ansicht genau die Tage der Periode, sieben bei einer Woche, und ließ den Rest des Bildschirms leer. Jetzt stehen immer so viele Tageszeilen, wie zwischen Kopf- und Fußzeile passen: vor der Periode die Tage davor, gedämpft, die Tage der Periode mit `▎` markiert. `d`, `w` und `m` bestimmen nur noch, welche Tage Kopfzeile, Soll, Saldo, Kennzahlen und Legende zusammenfassen; nach einer Größenänderung passt sich die Liste sofort an, ist die Periode länger als der Platz, scrollt sie wie bisher. Neu ist `o`: der neueste Tag unten (Default, wie ein Protokoll) oder oben, auch per Klick auf `day` im Spaltenkopf, dessen Pfeil die Richtung zeigt; ++up++ und ++down++ zeigen immer die Zeile darüber bzw. darunter. Start mit `activity_newest` in [`[tui]`](20-konfiguration.md#tui) ([Aktivität](30-tui.md#aktivitat), [#173](https://github.com/seletz/total-recall/issues/173)).

### Neu in der CLI

- **`blob HASH [--out DATEI]`** gibt ein Bild oder Dokument aus dem Archiv aus, `--json` nur die Metadaten samt Events; Binärdaten nie auf ein Terminal ([`blob`](10-befehle.md#blob)).
- **`show`** nennt unter jedem Event seine Anhänge mit Hash, Typ und Größe, im JSON `attachments` je Event. **`status`** zeigt Anzahl und Größe der Blobs (JSON `blobs`, `blob_bytes`, `blob_stored_bytes`), die TUI auf der Seite *status* ebenso. `ingest` meldet neue Anhänge (`N attachments (X MiB)`).
- **`ingest --all --reread --rewrite-raw`** schreibt jetzt auch Rohzeilen für Events, die bisher keine hatten, und trägt die Blobs nach; abbrechbar, wiederholbar, idempotent.
- Gemessen auf einer Kopie eines echten Archivs (530 Sessions, 239 000 Events, 451 MiB in Schema v5, 8 330 Events ohne Rohzeile): `migrate` auf v6 0,6 s, Datei unverändert. `ingest --all --reread --rewrite-raw` 3 min 50 s, 239 769 Rohzeilen neu geschrieben, 136 neue Events (eingefügte Bilder), keines mehr ohne Rohzeile; `raw` wächst komprimiert von 121 auf 269 MiB (Verhältnis 3,2), dazu 903 Blobs mit 108 MiB (864 PNG, 39 JPEG; 1 890 Verweise, 883 Blobs stehen mehrmals in den Zeilen, ohne Dedup wären es 229 MiB). Ein zweiter Lauf dauert gleich lang und ändert nichts. Nach `maintenance` (8 s) ist die Datei 740 MiB groß, das Backup (`.db.zst`) 467 MiB.

- **Deutsche Beschriftungen in `chart`.** `--lang de` bzw. `lang = "de"` in `[chart]` schaltet Titel, Legende, Achsen, Wochentage und Monatsnamen der Grafiken auf Deutsch um, samt Datums- und Zahlenformat (`KW 41`, `05.10.2026`, `7,5 h`, `Sonstige` statt `other`); die Dateinamen bleiben gleich. `--title TEXT` setzt eine eigene Überschrift statt `<Grafik> · <Zeitraum>`. Rezept: [Grafiken für einen Monatsbericht](../how-to/47-monatsbericht.md#deutsche-beschriftung-eigener-titel) ([#160](https://github.com/seletz/total-recall/issues/160)).

### Backup

- **Backups sind zstd-komprimiert** (`archive-YYYY-MM-DD.db.zst` statt `.db.gz`). Seit Schema v5 sind die Rohzeilen schon zstd-Blöcke, an denen gzip nichts mehr spart; auf einer Kopie eines echten Archivs (444 MiB) schrieb gzip 245 MiB in 6,3 s, zstd 220 MiB in rund 2 s, und das Entpacken dauert 0,4 statt 2 s. Alte `.db.gz` bleiben lesbar (`restore` erkennt das Format an der Endung) und zählen bei der Aufbewahrung weiter mit; `status`, `backup --if-older` und die Config-Seite der TUI nehmen die neueste Kopie in jedem Format. **Eigene Skripte, die das neueste Backup suchen oder mit `gunzip` entpacken, müssen angepasst werden**: auf `archive-*.db.zst` statt `archive-*.db.gz`, zum Entpacken `restore` oder `zstd -d`. Name und Format der Backups gehören nicht zur stabilen Schnittstelle ([Versionierung](60-versionierung.md)). Rezept: [Backup wiederherstellen](../how-to/60-wartung.md#backup-wiederherstellen) ([#163](https://github.com/seletz/total-recall/issues/163)).

### Installation

- Der Homebrew-Cask entfernt das Quarantäne-Attribut nicht mehr. Die macOS-Binaries sind seit v1.0.2 signiert und notarisiert, Gatekeeper startet sie auch mit gesetztem Attribut ohne Dialog; der `postflight`-Schritt war die Übergangslösung bis zur ersten verifizierten Notarisierung ([Installation](../how-to/10-installieren.md#mit-homebrew), [#161](https://github.com/seletz/total-recall/issues/161)).

### Intern

- `scripts/release-notes.sh`, das den Kopf der GitHub-Release-Notes aus dieser Seite baut, hat einen Test gegen einen synthetischen Changelog: Abschnitt finden, relative Links und Anker auf die veröffentlichte Doku umschreiben, fehlende Version abweisen. Neu abgewiesen wird auch ein Abschnitt, der noch „(unveröffentlicht)“ heißt; bisher nahm das Skript ihn als Release Notes an. `mise run release:notes:check`, in der CI über `go test` ([#164](https://github.com/seletz/total-recall/issues/164)).

## v1.2.1

### Behoben

- Claude Code schreibt in seltenen Fällen den neuen Record-Typ `history-suppression` (Grund und Account, gegen den die Unterdrückung entschieden wurde; `ts` statt `timestamp`). `doctor` meldete ihn als unbekannt und endete mit Exit 2. Der Adapter kennt ihn jetzt als Meta-Record: `doctor` meldet ihn nicht mehr, Ingest überspringt ihn ohne Meldung. Gespeichert wird nichts davon ([#167](https://github.com/seletz/total-recall/issues/167)).

## v1.2.0

Ab dieser Version **migriert kein Befehl die Datenbank mehr von selbst**, auch kein Hook. Bringt ein Update ein neues Schema, zeigt `total-recall status` in der Zeile `schema` ein `MIGRATION PENDING`; die Hooks schreiben dann nichts (eine `WARN`-Zeile im Log am Tag), bis du migriert hast, lesende Befehle und die TUI laufen weiter. Es geht nichts verloren.

Dieses Release bringt so ein neues Schema, **v5**: Die Rohzeilen (`events.raw`) werden zu einem entschlackten, komprimierten Auszug, und Events verweisen auf ihre Quelldatei per ID. Das Archiv wird dadurch etwa 60 % kleiner; die Migration schreibt dafür jedes Event einmal um.

**Nach dem Update einmal, in dieser Reihenfolge:**

1. `total-recall backup`: Sicherung vor allem anderen.
2. `total-recall migrate`: zeigt die Versionen und jede ausstehende Migration, fragt nach, legt `archive.db.pre-v<N>.bak` neben die Datenbank und migriert; der erste Hook danach liest alles nach. Für v5: rund eine Minute je 100 000 Events; frei sein muss etwa das Doppelte der Dateigröße neben der Datenbank (Kopie und WAL), `migrate` prüft das vorher. Rezept: [Aktualisieren](../how-to/10-installieren.md#aktualisieren).
3. `total-recall maintenance`: baut die Datei neu auf. Direkt nach der Migration ist sie **größer** als vorher (die alten Seiten stehen auf der Freiliste); erst der Neuaufbau macht sie klein, auf einer Kopie eines echten Archivs von 1,1 GiB auf 438 MiB.

### Archiv

- **`raw` ist ein Auszug, keine wortgetreue Kopie mehr.** Von der Transkriptzeile bleiben nur die Felder, die das Programm zum erneuten Einlesen und für [`reindex --actors`](10-befehle.md#reindex) braucht: Typ, IDs, Zeitstempel, die Flags der Actor-Klassifikation, `message` mit `content` und `model`, `toolUseResult` ohne die Diffs. Buchhaltung der Harness (`wire*`, `serverClassifier*`, Request-IDs) und alles, was schon in Spalten steht (Token-Zahlen, `cwd`, Session-ID), fehlt. Die Transkripte bleiben die Quelle; [`ingest --reread --rewrite-raw`](10-befehle.md#ingest) schreibt `raw` aus ihnen neu, auch im neuen Format. `ingest.raw_max_bytes` misst jetzt den Auszug. Auf einer Kopie eines echten Archivs halbierte das allein `raw` ([Schema](40-schema.md#raw), [#132](https://github.com/seletz/total-recall/issues/132)).
- **`raw` ist komprimiert**: ein zstd-BLOB mit einem eingebetteten, aus synthetischen Zeilen trainierten Wörterbuch (Dictionary-ID im Frame, ein späteres Wörterbuch liest alte Zeilen weiter). In eigenen SQL-Abfragen entpackt `raw_text(raw)`; `sql "SELECT raw …"` liefert sonst Binärdaten. Gemessen auf der Kopie: `raw` 645 → 118 MiB, Datei nach `maintenance` 1146 → 438 MiB, Backup 187 → 244 MiB (das Backup ist gzip-komprimiert, zstd-Blöcke lassen sich nicht weiter packen); `show`, `search`, `sessions` und `stats` liefern vorher und nachher dieselbe Ausgabe ([Design](../explanation/design.md#raw)).
- **`events.source_id` statt `source_path`**: Events verweisen auf `sources.id`, der Pfad steht einmal je Datei. Eigene Abfragen holen ihn mit `JOIN sources s ON s.id = e.source_id`.
- [`status`](10-befehle.md#status) zeigt in der Zeile `raw` die komprimierte Größe aller Rohzeilen, die Zahl der Events mit und ohne `raw` und das Kompressionsverhältnis (geschätzt aus einer Stichprobe, nichts wird entpackt); JSON: `raw_rows`, `raw_bytes`, `raw_truncated`, `raw_ratio`.
- Für Entwickler: `mise run dict:train` trainiert das Wörterbuch neu (nur aus dem Demo-Archiv und generierten Zeilen), `go run ./tools/rawdict measure -db …` misst die Kompression eines Archivs in Zahlen.

### Behoben

- **Flackern beim Blättern durch die Zeit in der Aktivität.** Jeder Tagesschritt (++up++/++down++, Mausrad) zeichnete bis zur Antwort seiner Abfrage einen Ladezustand ohne Zeilen, Kopfzeile und Kennzahlen; jetzt bleibt der alte Inhalt stehen, bis das neue Fenster vollständig da ist, die Tage werden einzeln gecacht und mit einer Periode (mindestens sieben Tagen) Vorlauf und Nachlauf abgefragt, Schritte innerhalb der laufenden Abfrage warten auf deren Antwort, und eine Antwort von vor einem Neuladen wird verworfen ([#147](https://github.com/seletz/total-recall/issues/147)).
- **`view = "config"` in `[tui]` war ein Konfigurationsfehler**, obwohl `total-recall tui config` die Ansicht kennt; der Wert ist jetzt erlaubt. Die Release-Notes auf GitHub verlinken Anker innerhalb der Änderungsseite (`#behoben`) jetzt absolut.

### Neu in der CLI

- **Neuer Befehl [`chart`](10-befehle.md#chart): Grafiken für Monatsberichte als SVG oder PNG.** `total-recall chart <calendar|projects|punchcard|worktime|all>` zeichnet den Kalender der eigenen Nachrichten je Tag (Monatsraster, vier Stufen), den Anteil je Projekt (zwei Balken: Agenten-Arbeit und eigene Aufmerksamkeit, Top 12), die Uhrzeiten als Punchcard (Wochentag × Stunde, eigene Nachrichten über der Agenten-Aktivität) und die Arbeitszeit je Woche und Kategorie (gestapelt, mit Wochensoll aus `[work]`). Zeitraum wie `stats` (`--month`, `--since`/`--until`, `--range`), gezählt wie `stats` (eingespeiste Aufträge anderer Agenten zählen nicht). SVG wird selbst erzeugt, PNG in reinem Go gerastert; `--format`, `--scale`, `--width`/`--height`, `--out DIR` mit den Dateinamen `<YYYY-MM>-<grafik>.<format>`, `--no-title`, `--no-legend`, `--transparent`, `--top`. Rezept mit Beispielbildern aus dem Demo-Archiv: [Grafiken für einen Monatsbericht](../how-to/47-monatsbericht.md) ([#155](https://github.com/seletz/total-recall/issues/155)).
- **Neuer Befehl [`migrate`](10-befehle.md#migrate), Schema-Migrationen laufen nicht mehr automatisch.** Bisher migrierte der erste schreibende Befehl nach einem Update die Datenbank unbemerkt, auch ein Hook. Eine Migration kann aber alle Events umschreiben und Minuten dauern; das entscheidet jetzt der Nutzer. `migrate` zeigt die Version der Datenbank und des Programms, je ausstehender Migration eine Beschreibung, den Pfad der Kopie und den nötigen freien Platz, fragt nach (`--yes` für Skripte, `--dry-run` zeigt nur), prüft den Platz, sperrt das Archiv wie `maintenance` gegen Hooks, schreibt wie bisher `archive.db.pre-v<N>.bak` und migriert mit Fortschrittsanzeige; `--json` für Skripte. Eine neue, leere Datenbank entsteht weiterhin direkt in der neuesten Version. Bei einer älteren Datenbank schreiben `ingest`, `reindex` und `maintenance` nichts und nennen den Weg (`total-recall backup`, dann `total-recall migrate`); im Hook ist das kein Fehler, sondern eine `WARN`-Zeile im Log, einmal am Tag, der Lesestand bleibt, der erste Hook nach der Migration liest nach. `backup` funktioniert ohne Migration. Lesende Befehle warnen auf stderr und laufen, soweit das Schema reicht; `status` zeigt `MIGRATION PENDING` und `migration_pending` im JSON, `doctor` meldet die ausstehende Migration als Befund, die [TUI](30-tui.md) zeigt `migration pending` in der Kopfzeile ([#145](https://github.com/seletz/total-recall/issues/145)).

### Konfiguration

- **`[chart]` und Farben der Kategorien.** Der neue Abschnitt [`[chart]`](20-konfiguration.md#chart) hält die Defaults von `chart`: `format`, `scale`, `title`, `legend`, `transparent`, `top` und die Farbstufen des Kalenders `heatmap`. Eine Regel in [`[[worktime.category]]`](20-konfiguration.md#worktime) bekommt optional `color` (Palettenname wie bei `[[project]]` oder `#rrggbb`) für `chart worktime`; ohne Farbe die nächste freie Reihenfarbe. Geprüft erst beim Gebrauch wie `[worktime]`: ein Fehler stoppt `chart`, nie die Hooks; `config show` und `doctor` melden ihn ([#155](https://github.com/seletz/total-recall/issues/155)).
- **Projekte mit Namen und Farbe.** Die neue Liste [`[[project]]`](20-konfiguration.md#project) definiert Projekte: `name` (Pflicht, eindeutig), `description`, `color` (Palettenname `blue`, `orange`, `green`, `red`, `purple`, `teal` oder `#rrggbb`) und `match`, Glob-Muster wie in `[[worktime.category]]` gegen den Git-Root bzw. das Arbeitsverzeichnis (als Pfad und mit `~`), die Remote-URL und den bisherigen abgeleiteten Namen. Die erste passende Definition gewinnt; Sessions ohne Treffer heißen wie bisher, ohne Konfiguration ändert sich nichts. Die Zuordnung wird bei jeder Abfrage berechnet, nicht gespeichert, und wirkt deshalb sofort auch rückwirkend: in [`stats --by project`](10-befehle.md#stats-period) (mehrere Repositories mit derselben Definition sind ein Schlüssel, auch vor `--top`), in [`stats --worktime`](10-befehle.md#stats-worktime) (die Kategorie-Regeln sehen den konfigurierten Namen) und in der Statistik der [TUI](30-tui.md#statistik), wo ein Projekt seine konfigurierte Farbe trägt und die automatischen Farben sie auslassen. Fehler in der Liste stoppen nur diese Befehle, nie die Hooks; `config show` zeigt die Definitionen unter `project`, `doctor` die Fehler. Die Pflege in der TUI: [Seite Projects](30-tui.md#projects), Rezept [Projekte definieren](../how-to/67-projekte-definieren.md) ([#4](https://github.com/seletz/total-recall/issues/4), [#146](https://github.com/seletz/total-recall/issues/146), [#148](https://github.com/seletz/total-recall/issues/148)).

### TUI

- **Ansicht Config** (`4`, `total-recall tui config`) mit fünf Seiten: **status** zeigt, was `status` ausgibt, mit der Zeile `raw` (komprimierte Größe der Rohzeilen, Events mit und ohne `raw`), dazu `migration pending`, wenn die Datenbank hinter dem Schema der Binary liegt, die Probleme der Konfiguration und die Fehler des Logs der letzten 24 Stunden; **settings** listet jeden Schlüssel mit Wert, Herkunft, Hilfetext und Default und ändert ihn in der Datei (++enter++: Wahrheitswert kippt, Aufzählung weiter, sonst Eingabezeile; `d` zurück auf den Default), mit erhaltenen Kommentaren, `config.toml.bak`, atomarem Schreiben und derselben Prüfung wie beim Laden; **projects** pflegt die Projektdefinitionen aus `[[project]]` (siehe unten); **actions** startet `backup`, `maintenance` (auch als Probelauf), `migrate`, `reindex --actors` (auch als Probelauf), `ingest --all` und `doctor` im Prozess der TUI, schreibende nur nach `y`, mit Fortschrittszeilen, Abbruch per ++esc++ und denselben Sperren wie in der CLI; bei anstehender Migration schreibt außer `backup` nichts (`migrate first`), und `migrate` zeigt vor der Bestätigung den Plan des Befehls (Versionen, Schritte, Kopie, nötiger Platz) und danach seinen Fortschritt; **setup** prüft Config-Datei, Hooks in `~/.claude/settings.json`, Binary im `PATH` samt Version, Backup-Verzeichnis, Transkript-Verzeichnis und Archiv, bietet für Vorlage und Backup-Verzeichnis eine Korrektur an und zeigt den Hook-Block zum Kopieren (`c`); in die Einstellungen von Claude Code schreibt sie nicht. Tasten mit Präfix `config_`: [Config](30-tui.md#config), Rezept: [Einstellungen in der TUI ändern](../how-to/65-einstellungen-tui.md) ([#146](https://github.com/seletz/total-recall/issues/146)).
- **Projekte in der TUI pflegen.** Die Seite [Projects](30-tui.md#projects) der Ansicht Config legt Definitionen `[[project]]` an, ändert, löscht und sortiert sie in der Config-Datei. Die Liste zeigt je Definition Farbe, Beschreibung, die Zahl der Sessions, die sie trifft, und die Muster; darunter unter `UNMATCHED` die Git-Roots und Verzeichnisse des Archivs ohne Definition mit Sessionzahl und letzter Aktivität: `a` macht aus einem Pfad ein Projekt (Name wie abgeleitet, Muster die Remote-URL, die auch Worktrees trifft), `m` ein Muster einer bestehenden Definition. Das Formular (++enter++) bearbeitet Name, Beschreibung, Farbe (Palette mit Farbfeld, `custom #rrggbb`, zurück auf automatisch) und die Muster; eine Vorschau sagt zum markierten oder gerade getippten Muster, welche Pfade und wie viele Sessions es trifft und welche frühere Definition einen Pfad wegnimmt, denn die erste passende gewinnt (`K`/`J` ändern die Reihenfolge). `y` schreibt, `x` löscht nach Rückfrage. Geschrieben wird wie auf der Seite Settings: Kommentare bleiben, `config.toml.bak`, atomar, nur was die Prüfung besteht; ein abgelehnter Entwurf lässt die Datei unverändert. Statistik und Aktivität übernehmen die Definitionen sofort und laden neu, ohne Neustart. Neue Tasten `config_add` (`a`), `config_remove` (`x`), `config_move_up` (`K`), `config_move_down` (`J`), `config_pattern` (`m`); Rezept: [Projekte definieren](../how-to/67-projekte-definieren.md) ([#4](https://github.com/seletz/total-recall/issues/4)).
- **Aktivität in Projektfarben.** In der Ansicht [Aktivität](30-tui.md#aktivitat) färbt `p` (`activity_projects`) die Balken nach Projekt statt nach Kernzeit: jede Zelle der Zeitachse zeigt das Projekt mit den meisten gezählten Events in dieser Zeit (`human` oder `all` wie die Ansicht), in derselben Farbe und mit derselben Zuordnung wie in der Statistik (Definitionen [`[[project]]`](20-konfiguration.md#project) mit `color` zuerst); Zellen ohne Event bleiben als gedämpfte Lücke stehen. Darunter eine Legende mit den Projekten des Fensters, Farbe, Zeichen und Zahl der Events; mehr als sechs Projekte werden grau als `other` zusammengefasst. Ohne Farben (`NO_COLOR`) unterscheidet je Projekt ein eigenes Zeichen. Der Umschalter `bars: hours projects` steht oben neben Fenster und Zählweise und ist klickbar; `activity_projects = true` in [`[tui]`](20-konfiguration.md#tui) startet so. Die Projektdaten sind Teil der einen Abfrage je Fenster und wie die Tage je Tag gecacht; beim Blättern bleiben die alten Balken bis zur Antwort stehen. Wird die obere Zeile zu schmal, verkürzt sich das Fenster rechts stufenweise, statt abgeschnitten zu werden ([#148](https://github.com/seletz/total-recall/issues/148)).
- **Mausklicks in allen Ansichten.** Klickbar ist, was es per Taste gibt, mit derselben Wirkung: die Tastenhinweise der Fußzeile (bei `d/w/m period` jede Taste einzeln, Abgeschnittenes nicht), Periode und Dimension der Statistik, Fenster, Zählweise und Kennzahlen der Aktivität, die Vorschau der Suche (öffnet die Session wie ++enter++) und ein Klick neben das Hilfe-Fenster (schließt es). Rad, Tabs, Trefferliste und Eingabezeile wie bisher; `--no-mouse` und `mouse = false` unverändert: [Maus](30-tui.md#maus) ([#140](https://github.com/seletz/total-recall/issues/140)).
- **Automatisches Neuladen.** Die [TUI](30-tui.md#neuladen) lädt ihre Daten neu, während die Hooks schreiben: Alle fünf Sekunden (`reload` in [`[tui]`](20-konfiguration.md#tui), `--reload`, `"0"` schaltet ab, mindestens `1s`) prüft sie mit einer einzigen Abfrage, ob sich das Archiv geändert hat, und lädt nur dann und nur die sichtbare Ansicht neu: Suche mit aktueller Abfrage, Statistik, Aktivität oder die offene Session. Markierung, Scrollposition, Fokus und Eingabe bleiben erhalten; in der Session kommen neue Events unten hinzu, am Ende läuft die Ansicht mit. Die Kopfzeile zeigt `updated 14:03:12`, `R` (`global_reload`) lädt sofort. Tauscht `maintenance` die Datei aus, öffnet die TUI sie von selbst neu; zwischen den Prüfungen hält sie keine Lesetransaktion offen, der WAL-Checkpoint der Wartung bleibt frei ([#141](https://github.com/seletz/total-recall/issues/141)).

## v1.1.0

Dieses Release behebt einen **Datenverlust** in der Rohzeile `raw` (siehe [Behoben](#behoben)) und hebt die Datenbank auf Schema v4: Fortsetzung und Account je Session. Ein schreibender Befehl (`ingest`, `backup`, `maintenance`) migriert beim ersten Lauf und legt vorher `archive.db.pre-v3.bak` an.

**Nach dem Update einmal, in dieser Reihenfolge:**

1. `total-recall backup`: Sicherung vor allem anderen.
2. `total-recall ingest --all --reread --rewrite-raw`: migriert auf Schema v4, liest alle noch vorhandenen Transkripte neu, füllt Fortsetzung und Account der bestehenden Sessions und schreibt die beschädigten Rohzeilen neu. Events werden dabei nicht verdoppelt; `raw` wird etwa doppelt so groß.
3. Optional, wer mit koordinierenden Agenten arbeitet: `peer_prefixes` bzw. `peer_paste_headers` in der [Konfiguration](20-konfiguration.md) setzen, dann `total-recall reindex --actors`, damit eingespeiste Aufträge nicht mehr als eigene Arbeitszeit zählen.
4. Optional: `total-recall maintenance` baut die Datei mit 16-KiB-Seiten neu und spart rund 14 %.

### Behoben

- **Datenverlust in `raw`.** Seit v0.1.0 hat die Maskierung beim Einlesen ganze Werte der Rohzeile (`events.raw`) durch `«redacted:high_entropy»` ersetzt, sobald sie 32 Zeichen oder länger waren: Shell-Befehle, Tool-Ausgaben und Nachrichtentexte. In einem realen Archiv fehlte so in fast der Hälfte aller Agent-Nachrichten der komplette Text in `raw`. **Nicht betroffen** ist die Spalte `text`, und damit `show`, `search`, `stats` und die TUI. Jetzt maskiert die Rohzeile wie der Text nur noch einzelne Tokens (bekannte Token-Formate, Private Keys, Zuweisungen, Bearer-Header); ganze Werte nur unter sensiblen Schlüsseln wie `password`, `token`, `secret`, `api_key` oder `authorization`, oder wenn der Wert selbst ein einzelnes zufälliges Token ist. **Reparatur:** zuerst ein Backup (`total-recall backup`), dann einmal `total-recall ingest --all --reread --rewrite-raw`. Das liest alle Transkripte neu und ersetzt nur `raw` der vorhandenen Events; Events, Volltextindex und Sessions bleiben zahlenmäßig gleich. Für Transkripte, die inzwischen gelöscht sind, ist der Verlust endgültig. `raw` wird danach etwa doppelt so groß ([#136](https://github.com/seletz/total-recall/issues/136), [#130](https://github.com/seletz/total-recall/issues/130)).

### Neu in der CLI

- Fortgesetzte Sessions sind verkettet: Claude Code schreibt seit 2.1.318 am Ende eines Transkripts, in welcher Session es weiterging (`continued-in`). Das Archiv speichert die Verkettung in `sessions.continued_in`; `sessions --json` und `show --json` haben `continued_in` und `continued_from`, der Kopf von `show` und der Session-Ansicht der [TUI](30-tui.md#session) nennt beide Richtungen. Die Zielsession darf später oder nie eingelesen werden, der Ingest scheitert daran nicht ([#113](https://github.com/seletz/total-recall/issues/113), Schritt 2).
- Account und Organisation je Session (Claude Code seit 2.1.317, Record `session-owner`) stehen in `sessions.account_id` und `organization_id`. `sessions --account` und `search --account` filtern danach (Name, ID oder ID-Präfix), [`stats --by account`](10-befehle.md#stats-period) zählt je Account (`unknown` für Sessions ohne), `show` zeigt beide im Kopf, JSON hat `account_id`, `organization_id` und `account` ([#97](https://github.com/seletz/total-recall/issues/97), Schritt 2).
- [`ingest --reread`](10-befehle.md#ingest) liest die angegebenen Dateien bzw. mit `--all` alle Quellen von Anfang an; Events bleiben eindeutig, Sessions bekommen die Felder, die ältere Versionen nicht gespeichert haben.
- [`ingest --reread --rewrite-raw`](10-befehle.md#ingest) ersetzt dabei zusätzlich die Rohzeile (`raw`, `raw_truncated`) vorhandener Events durch die neu maskierte; `text`, `actor` und der Volltextindex bleiben unverändert. Die Ausgabe nennt `N raw rewritten`. Braucht `ingest.store_raw = true` ([#130](https://github.com/seletz/total-recall/issues/130)).
- `stats --worktime --summary` liefert je Tag und Kategorie die Issue- und PR-Referenzen aus den Session-Titeln und deinen eigenen Nachrichten (`#31`, `PR #32`, `owner/repo#123`, auch aus Issue- und Pull-URLs; nie aus Antworten des Agenten oder Werkzeugausgaben), je Projekt gruppiert und dedupliziert, sowie einen Vorschlag für den Buchungstext `<projekt>: <titel> (<refs>), …`, gekürzt auf `summary_max_chars` in `[worktime]` (Default 200). Kombinierbar mit `--sessions`; `--json` enthält `refs` und `text` immer, auch je Projekt und Session. Rezept: [Stundenzettel füllen](../how-to/45-stundenzettel.md#referenzen-und-ein-vorschlag-fur-den-text) ([#108](https://github.com/seletz/total-recall/issues/108)).
- `search WORDS --by-session` fasst die Treffer je Session zusammen, Subagenten-Sessions eingeschlossen: eine Zeile mit `session_id`, `display_name`, `repo`, `first_hit`, `last_hit` (in JSON UTC, in der Tabelle lokale Zeit), `hits` und dem `snippet` des ersten Treffers, sortiert nach dem ersten Treffer als Zeitleiste oder mit `--order hits` nach Trefferzahl. Die Filter `--since`, `--until`, `--repo`, `--actor`, `--session`, `--raw` und die Ausgabeformate gelten wie bisher, `--limit` behält die Sessions mit den jüngsten Treffern. Die Kernabfrage 1 des Skills verweist jetzt auf diesen Befehl statt auf eine SQL-Abfrage: [`search`](10-befehle.md#search) ([#109](https://github.com/seletz/total-recall/issues/109)).
- Aufträge, die ein koordinierender Agent in eine Session tippt oder als Block einfügt, zählen nicht mehr als eigene Nachrichten. Neben `peer_prefixes` gibt es in `[harness.claude.actors]` die Liste `peer_paste_headers`: Eine Nachricht, die nur aus einem eingefügten Block besteht und deren erste Zeile mit einem der Einträge beginnt (etwa `# Task:` oder `Auftrag:`), bekommt `actor = 'peer'`. `stats --workday` und `stats --worktime` zählen weiterhin nur `human`, die Arbeitszeit endet damit wieder mit der eigenen letzten Nachricht ([#111](https://github.com/seletz/total-recall/issues/111)). Beispielkonfiguration: [Stundenzettel füllen](../how-to/45-stundenzettel.md#mehrere-agenten), Regeln: [`[harness.claude.actors]`](20-konfiguration.md#harnessclaudeactors).
- Neuer Befehl [`reindex --actors`](10-befehle.md#reindex): wendet die aktuellen Actor-Regeln auf alle gespeicherten User-Nachrichten an, ohne die Transkripte zu lesen; idempotent, `--dry-run` zeigt nur, wie viele Events sich ändern würden ([#111](https://github.com/seletz/total-recall/issues/111)).
- Neuer Befehl [`maintenance`](10-befehle.md#maintenance): baut die Datenbankdatei nach einem Backup mit größeren Seiten (`--page-size`, Default 16384) kompakt neu auf, prüft die Kopie (`PRAGMA integrity_check`, gleiche Zeilenzahlen) und tauscht sie atomar aus; bei Zeilen von 1 bis 4 KiB spart das rund ein Siebtel der Dateigröße ohne Schemaänderung. `--dry-run` misst nur. Laufende Hooks werden abgewartet (`--wait`), Hooks während des Austauschs überspringen ihren Lauf und lesen beim nächsten Hook weiter; jeder Fehler vor dem Austausch lässt das Archiv unverändert. `status` zeigt die Seitengröße (`page_size`) und einen Hinweis, solange sie unter 16384 liegt. Wann und wie: [Archiv warten](../how-to/60-wartung.md) ([#134](https://github.com/seletz/total-recall/issues/134)).
- `show`, `search`, `sessions`, `stats` und die TUI laden die Spalte `raw` der Events nicht mehr, die kein Lesebefehl ausgibt und die den Großteil des Archivs ausmacht; `show` einer großen Session ist damit um ein Vielfaches schneller. Nur `reindex --actors` und `backup` fassen `raw` weiter an ([#131](https://github.com/seletz/total-recall/issues/131)).

### TUI

- In der Ansicht **Aktivität** blättern ++up++/++down++ (`k`/`j`) und das Mausrad durch die Zeit: Passen nicht alle Tage auf den Bildschirm, scrollen sie wie bisher die Zeilen, am Rand rückt das Fenster um einen Tag zurück bzw. vor statt stehenzubleiben. Woche und Monat werden so zu einem gleitenden Fenster gleicher Länge; Kopfzeile, Soll, Saldo und Kennzahlen gelten für die sichtbaren Tage, Kalenderwoche oder Monat stehen nur bei einem ganzen. `c`, `l`, `d`, `w`, `m` richten wieder am Kalender aus. ++left++/++right++ springen weiter um eine ganze Periode, aber nicht mehr über die laufende hinaus; auch ++down++ endet dort. Die Hilfe nennt die Tasten `day back (scroll)` und `day forward (scroll)`: [TUI](30-tui.md#aktivitat) ([#125](https://github.com/seletz/total-recall/issues/125)).

### Konfiguration

- Neu: [`[accounts]`](20-konfiguration.md#accounts) ordnet Account- und Organisations-IDs Namen zu, die `sessions`, `show` und `stats --by account` anzeigen und als Filter annehmen.

### Release

- Der Release-Lauf prüft den Download von goreleaser jetzt kryptografisch: Vor jedem goreleaser-Schritt in `ci.yml`, `release.yml` und `signed-snapshot.yml` installiert `sigstore/cosign-installer` (v4.1.2) cosign, womit `goreleaser-action` die Sigstore-Signatur der Checksummen-Datei des goreleaser-Releases prüft statt nur die Prüfsumme; eine fehlgeschlagene Prüfung bricht den Lauf ab. goreleaser ist in allen Workflows auf v2.19.0 gepinnt, die Version steht in `mise.toml`, und `mise run tools:check` (auch in der CI) findet Abweichungen in den Workflows: [Release-Assets](50-release.md#werkzeuge-des-release-laufs) ([#121](https://github.com/seletz/total-recall/issues/121)).

### Dokumentation

- [Schema](40-schema.md) und [Design](../explanation/design.md#sessions) beschreiben die drei neuen Spalten, der [Skill](../how-to/50-agenten-anbinden.md) Fortsetzungsketten und Accounts.

## v1.0.2

Die macOS-Binaries sind ab dieser Version signiert und notarisiert. Sonst ändert sich nichts; die Datenbank bleibt bei Schema v3.

### Release

- Die macOS-Binaries (amd64, arm64) sind mit einer Developer-ID signiert (Hardened Runtime, Apple-Zeitstempel) und von Apple notarisiert. Gatekeeper startet sie ohne Dialog, auch aus einem über den Browser geladenen Archiv mit Quarantäne-Attribut; der Fehler „Apple konnte nicht überprüfen …“ nach `brew upgrade --cask total-recall`, wenn ein Hook das Binary vor dem `postflight`-Schritt des Casks aufrief, entfällt. Signiert wird im Release-Lauf vor Archiv, SBOM und Prüfsummen, sodass alle drei das ausgelieferte Binary beschreiben; ohne die Secrets im Repository (Snapshot, CI, Forks) bleibt das Binary wie bisher unsigniert. Prüfung mit `codesign` und `spctl` sowie die Einrichtung der Secrets: [Release-Assets](50-release.md#signatur-der-macos-binaries) ([#116](https://github.com/seletz/total-recall/issues/116)).
- Der manuell startbare Workflow `signed-snapshot.yml` baut einen signierten und notarisierten Snapshot der darwin-Binaries und hängt die Archive sieben Tage als Workflow-Artefakt an den Lauf, ohne Tag, Release oder Cask. So lassen sich die Secrets und die Signatur prüfen, bevor ein Release sie braucht: [Release-Assets](50-release.md#signatur-ohne-release-testen) ([#116](https://github.com/seletz/total-recall/issues/116)).

## v1.0.1

### Behoben

- Claude Code 2.1.318 schreibt den neuen Record-Typ `continued-in` (die Session, in der diese fortgesetzt wurde; einmal am Ende des Transkripts). Der Adapter kennt ihn jetzt als Meta-Record: `doctor` meldet ihn nicht mehr als unbekannt, Ingest überspringt ihn wie bisher ohne Meldung. Die Verkettung selbst wird noch nicht gespeichert, das folgt in v1.1.0 ([#113](https://github.com/seletz/total-recall/issues/113), Schritt 1).

## v1.0.0

Das erste öffentliche Release: das Repository ist ab dieser Version öffentlich, die Releases tragen eine SBOM je Plattform, die Installation geht über das Release-Archiv oder den Homebrew-Cask. Funktional ändert sich gegenüber v0.3.1 wenig; die Datenbank bleibt bei Schema v3, ein Update braucht keine Migration.

### Neu in der CLI

- `total-recall --version` (kurz `-v`) gibt die Version aus, gleich wie [`version`](10-befehle.md#version) ([#103](https://github.com/seletz/total-recall/issues/103)).

### Release

- Jedes Release trägt je Plattform eine SBOM im Format CycloneDX 1.6 als Asset neben dem Archiv (`total-recall-<tag>-<os>-<arch>.cdx.json`): alle in das Binary gelinkten Go-Module mit Version und Hash wie in `go.sum`, die Go-Toolchain und die Build-Einstellungen. Die SBOMs stehen in `checksums-<tag>.txt`; die CI prüft sie bei jedem Pull Request, der Release-Lauf vor dem Upload. Aufbau und Prüfung: [Release-Assets](50-release.md) ([#106](https://github.com/seletz/total-recall/issues/106)).
- Der Homebrew-Cask `seletz/tap/total-recall` wird ab dieser Version mit jedem Release aktualisiert; vorher konnte Homebrew die Archive des privaten Repositorys nicht laden.

### Dokumentation

- Die [TUI-Referenz](30-tui.md) zeigt alle Ansichten als Screenshots aus dem Demo-Archiv statt als ASCII-Skizzen; neu dazu das Hilfe-Overlay und das kompakte Layout der Heatmap bei 80×24. Die Entwurfsskizzen im [Spike](../explanation/spike-tui.md#bildschirme) sind als solche markiert. `mise run docs:screenshots:check` prüft, ob die eingecheckten Screenshots und Goldens zur TUI passen; die CI ruft es auf ([#99](https://github.com/seletz/total-recall/issues/99)).
- [Installieren](../how-to/10-installieren.md) beschreibt den Weg über das Release-Archiv mit Prüfsumme und SBOM; die README erklärt Zweck, Installation und Lizenz für Leser, die das Repository neu finden.

## v0.3.1

### Behoben

- Claude Code 2.1.317 schreibt den neuen Record-Typ `session-owner` (Account und Organisation der Session, mehrfach je Transkript, ohne Zeitstempel). Der Adapter kennt ihn jetzt als Meta-Record: `doctor` meldet ihn nicht mehr als unbekannt, Ingest überspringt ihn wie bisher ohne Meldung. Gespeichert wird nichts davon ([#97](https://github.com/seletz/total-recall/issues/97), Schritt 1).

## v0.3.0

### Neu in der CLI

- [`stats --worktime`](10-befehle.md#stats-worktime): die aktive Arbeitszeit je Tag und Kategorie, geschätzt aus den Lücken zwischen den eigenen Nachrichten über alle Sessions (bis 20 min voll, längere 3 min), je Kategorie und Tag auf 15 min aufgerundet; Zeitraum wie `--workday`, `--sessions` listet je Zelle die Sessions mit Titel als Vorlage für Buchungstexte, JSON mit Projekten und Sessions. Ersatz für das Skript über `sql`, das bisher den Stundenzettel gefüllt hat. Meetings und Arbeit ohne Agent sind nicht erfasst: die Werte sind eine Untergrenze. Rezept: [Stundenzettel füllen](../how-to/45-stundenzettel.md).

### Konfiguration

- Neu: [`[worktime]`](20-konfiguration.md#worktime) mit `max_gap`, `min_credit`, `grid`, `rounding` (`up`, `down`, `nearest`), `scope` (`category`, `project`) und den Regeln `[[worktime.category]]`, die Projekte per Glob auf Name, Git-Root oder Remote-URL Kategorien zuordnen. Wie `[work]` wird der Abschnitt erst beim Gebrauch geprüft; `config show` und `doctor` melden Fehler, Hooks laufen weiter.
- Der [Skill](../how-to/50-agenten-anbinden.md) beschreibt `stats --worktime` und seine JSON-Felder.

## v0.2.0

Die Terminal-Oberfläche aus dem [Spike](../explanation/spike-tui.md) ist übernommen, dazu Arbeitszeit und Feiertage in CLI und TUI, Zeitreihen in `stats`, ein fester Ausgabevertrag der lesenden Befehle für Skripte und Agenten, Zeitfenster in `show` und drei neue Config-Abschnitte. Die Datenbank bleibt bei Schema v3; ein Update braucht keine Migration.

### Neu: `total-recall tui`

Eine Vollbild-Oberfläche im Terminal, nur lesend. Bedienung: [TUI](30-tui.md).

- **Suche** mit Trefferliste beim Tippen, Vorschau des Austauschs um den Treffer, Filtern nach Actor, Zeitraum und Repo sowie Rohsyntax (++ctrl+r++). ++enter++ öffnet die Session.
- **Session** als Detailansicht: Verlauf mit Hervorhebung der Suchwörter, `n`/`N` von Treffer zu Treffer, `T` blendet Tool-Aufrufe ein und aus, `y` kopiert die Session-ID.
- **Statistik:** gestapeltes Chart je Tag, Woche oder Monat nach Projekt, Agent-Typ oder Verzeichnis, Kennzahlen Events, Mensch oder Sessions, Tabelle mit eindeutigen Sessions je Zeitfenster, Heatmap Wochentag × Stunde (auch bei 80×24). Das Chart gibt es als Text überall und als Bild über Kitty Graphics in Ghostty, kitty und herdr, mit Rückfall auf Text und Grund in der Statuszeile.
- **Aktivität:** erste und letzte Aktivität je Tag mit Kernzeit als Band, Tagessoll und Differenz, Arbeitszeit der Woche oder des Monats mit Soll und Saldo, Feiertage nach Bundesland, Kennzahlen (Median, Mittelwert, Minimum, Maximum).
- **Maus:** Rad blättert, Klick wechselt Tabs und wählt Treffer; `--no-mouse` lässt die Maus beim Terminal.
- **Farben:** ein gemeinsames Theme für alle Ansichten, folgt dem Terminalhintergrund, bleibt mit `NO_COLOR` lesbar.
- **Tasten:** Standardbelegung für ein deutsches Mac-Layout, jede Aktion über `[keys]` umbelegbar; `?` zeigt die wirksame Belegung.
- **Projektnamen:** Verzeichnisse ohne Repository erscheinen als Pfad mit `~` für das Home-Verzeichnis.

### Neu in der CLI

- [`stats --period day|week|month --by project|agent|directory --top N`](10-befehle.md#stats-period): eine Zeitreihe als Text oder JSON, Ersatz für externe Auswertungsskripte.
- [`stats --workday`](10-befehle.md#stats-workday): erste und letzte Aktivität je Tag mit Spanne, Soll, Differenz, Feiertagen und Saldo; `--range today|this-week|last-week|this-month|last-month`, `--all-events`, JSON.
- [Ausgabe der lesenden Befehle](10-befehle.md#ausgabe): `status`, `sessions`, `show`, `search`, `stats`, `sql`, `doctor` und `config show` haben `--format table|json|jsonl` (`sql` auch `csv`), `--json` als Kurzform und `--no-truncate`. `jsonl` schreibt ein kompaktes Objekt je Zeile, ungepuffert; `show --format jsonl` schreibt nur die Events. Mit JSON-Ausgabe geht ein Fehler als `{"error":{"kind":…,"message":…}}` auf stdout, Exit-Code 1; `kind` ist stabil (`usage`, `config`, `db`, `sql`, `not_found`, `ambiguous`, `internal`). Jeder dokumentierte Schlüssel ist immer vorhanden, ein leerer String ist `null`.
- [`show --since/--until/--limit/--offset/--from-event`](10-befehle.md#show): Zeitfenster in lokaler Zeit wie bei `search`, Blättern und Einstieg an einem Event, etwa der `event_id` eines Suchtreffers. Ohne Grenzen bleibt die Ausgabe vollständig; ab 2000 Events steht ein Hinweis auf stderr, wie sie sich begrenzen lässt.
- [`search --session ID`](10-befehle.md#search): nur in einer Session suchen; volle ID, native ID oder eindeutiges Präfix.
- [`llm --skill`](../how-to/50-agenten-anbinden.md): der Skill für Agenten ist für maschinelle Nutzung umgebaut: zuerst die vier Kernabfragen als Copy-Paste-Blöcke für `sql --json`, dann der Ausgabevertrag, Kostenhinweise, Schema und Fallstricke (etwa das Idiom für ein lokales Zeitfenster auf `ts`). Ein Test prüft die genannten Spalten gegen das Schema und die JSON-Felder gegen die echte Ausgabe.
- `config show` listet die Tastenbelegung als `keys.<aktion>` und meldet Probleme in `[work]`, `[tui]` und `[keys]`; `doctor` meldet sie als Befund.
- [`status`](10-befehle.md#status) zeigt nur noch Fehler der letzten 24 Stunden, mit lokaler Zeit und Alter; ältere erscheinen als Anzahl, `--all-errors` listet sie. Hook-Zeilen über noch nicht vorhandene Transkripte zählen nicht mehr als Fehler. In der JSON-Ausgabe ist `recent_errors` jetzt eine Liste von Objekten (`at`, `message`), neu sind `errors_window`, `errors_since`, `recent_errors_total` und `older_errors`.

### Konfiguration

Neu in der [Konfiguration](20-konfiguration.md): `day_start` (Tagesgrenze der Aktivität je Tag), `[work]` (Kernzeit, Tagessoll, Rahmen je Tag und Woche, Bundesland, Zählweise), `[tui]` (Startansicht, Grafikmodus, Maus, Startzustand von Statistik und Aktivität) und `[keys]` (Tastenbelegung). `config init` schreibt sie kommentiert in die Vorlage.

### Geändertes Verhalten

- **Nur eigene Nachrichten:** `stats --workday` und die Aktivitätsansicht zählen standardmäßig nur menschliche Nachrichten, weil Agent-Events nachts weiterlaufen und die Spanne dehnen. `--all-events`, die Taste `h` oder `count = "all"` in `[work]` zählen alles. `--human-only` ist veraltet und wird noch angenommen.
- **Fokus statt Ansicht:** ++tab++ und ++shift+tab++ wechseln in der Suche nur noch zwischen Eingabe und Liste. Die Ansichten wechseln `1`, `2` und `3`.
- **Prüfung der Config:** `[work]`, `[tui]` und `[keys]` werden erst geprüft, wenn ein Befehl sie braucht. Ein Fehler dort bricht `tui` und `stats --workday` ab, stoppt aber nie Hooks und `ingest`.
- **JSON-Fehler auf stdout:** Mit `--json` oder `--format json|jsonl` steht ein Fehler jetzt als Objekt auf stdout, nicht mehr nur als Text auf stderr. Ein Skript muss nur stdout lesen; der Exit-Code bleibt 1.
- **`null` statt fehlender Schlüssel:** Schlüssel ohne Wert fehlten in der JSON-Ausgabe bisher, jetzt stehen sie mit `null` darin, zum Beispiel `parent_id` einer Haupt-Session oder `holiday` an einem gewöhnlichen Tag. Zahlen und Listen sind nie `null`.
- **Kürzung nur im Terminal:** Tabellenzellen werden nur gekürzt, wenn stdout ein Terminal ist, und dann auf die Terminalbreite mit `…` und einem Hinweis auf stderr. In eine Pipe oder Datei geht immer der volle Text; `--no-truncate` erzwingt ihn auch im Terminal.

### Sonstiges

- Die Dokumentation liegt auf GitHub Pages: <https://seletz.github.io/total-recall/>. Sie ist nach Diátaxis gegliedert in Tutorials, How-To, Referenz und Erklärungen, mit Screenshots aller TUI-Ansichten.
- Ein synthetisches Demo-Archiv (`mise run demo:db`) ist die gemeinsame Grundlage von Tests und Screenshots; die Screenshots prüft die CI gegen eingecheckte Frames.
- Lizenz: MIT.
- Das Binary ist durch die TUI etwa 3,5 MiB größer.

### Bekannt

- Die TUI ist in herdr und über die gerenderten Screenshots geprüft. Andere Terminals (Ghostty, tmux, Terminal.app) sollten funktionieren, sind aber nicht einzeln getestet; Fehlerberichte sind willkommen.
- Feiertage gibt es nur für Deutschland; Urlaub und Krankheit kennt die Aktivitätsansicht nicht.

## v0.1.1 (2026-11-01)

- Hooks: eine vom Harness gemeldete, aber (noch) nicht vorhandene Transkript-Datei ist eine INFO-Zeile im Log, kein Fehler.

## v0.1.0 (2026-11-01)

Erste Version.

- Einlesen der Claude-Code-Transkripte über Hooks (`ingest --hook --detach`), inkrementell und mit Nachlesen beim Session-Start.
- SQLite-Archiv mit Volltextsuche, Schema-Versionierung und Backup vor jeder Migration.
- Befehle `status`, `sessions`, `show`, `search`, `stats`, `sql`, `backup`, `restore`, `doctor`, `hooks print`, `llm --skill`, `config show|init`, `version`, `completion`.
- Maskierung von Geheimnissen vor dem Speichern.
- Git-Root, Remote-URL und Branch je Session, auch für gelöschte Worktrees.
- Releases über goreleaser, Homebrew-Cask im Tap `seletz/homebrew-tap`.
