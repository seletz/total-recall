---
title: Vibe anbinden
icon: lucide/wind
---
# Vibe anbinden

Die [Mistral Vibe CLI](https://github.com/mistralai/mistral-vibe) (`vibe`) ist eine weitere Harness neben Claude Code, Crush und OpenCode. `total-recall` archiviert ihre Sessions genauso, mit Harness `vibe`. Standardmäßig ist das aus. Geprüft mit Vibe 3.2.8.

## Wo Vibe seine Sessions ablegt

Jede Session ist ein Verzeichnis unter `~/.vibe/logs/session/unified` (mit `$VIBE_HOME` unter dessen `logs/session/unified`), auch die eines Subagenten. `total-recall` liest dort nur und schreibt nie in das Verzeichnis von Vibe, auch nicht in seine Konfiguration. Was gelesen wird, steht im [Design](../explanation/design.md#vibe).

## 1. Einschalten

```sh
total-recall config set harness.vibe.enabled true
```

Hast du mehrere Konten mit eigenem `VIBE_HOME`, nenne alle in `homes` (Referenz: [`[harness.vibe]`](../reference/20-konfiguration.md#harness-vibe)). Dann einmal alles einlesen:

```sh
total-recall ingest --all
```

## 2. Hooks eintragen

Damit neue Sessions laufend ins Archiv kommen, ruft Vibe `total-recall` über Hooks auf. Die Einträge gibt `hooks print` aus:

```sh
total-recall hooks print --harness vibe
```

```toml
# total-recall: archive the sessions (total-recall hooks print --harness vibe)
[[hooks]]
name = "total-recall-start"
type = "session_start"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-turn"
type = "notification"
match = "turn_completed"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-end"
type = "session_end"
command = "total-recall ingest --hook --detach"

[[hooks]]
name = "total-recall-backup"
type = "session_end"
command = "total-recall backup --if-older 24h --detach"
```

Sie gehören ans Ende von `~/.vibe/hooks.toml` (bzw. `$VIBE_HOME/hooks.toml`). Gibt es die Datei noch nicht, lege sie damit an; vorhandene Hooks bleiben stehen:

```sh
total-recall hooks print --harness vibe >> ~/.vibe/hooks.toml
```

Führe das nur einmal aus: Jeder Name darf nur einmal vorkommen, einen zweiten Hook gleichen Namens übergeht Vibe mit einer Warnung. Findet Vibe `total-recall` nicht im `PATH`, setze einen absoluten Pfad: `total-recall hooks print --harness vibe --binary "$(command -v total-recall)"`. Bei mehreren Konten braucht jedes `VIBE_HOME` seine eigene `hooks.toml`.

Was die Hooks tun:

| Ereignis | Wirkung |
|---|---|
| `session_start` | liest alle Quellen nach (`--all`), auch was nach einem Absturz fehlte |
| `notification` mit `turn_completed` | liest die Session und ihre Subagenten, sobald ein Turn fertig ist |
| `session_end` | liest ein letztes Mal und legt höchstens einmal am Tag ein Backup an |

Die Hooks bremsen Vibe nicht: `--detach` kehrt sofort zurück, und Fehler landen im Log. Lass `--detach` stehen: Vibe bricht Hooks beim Beenden nach 2 s ab, ohne `--detach` kann der letzte Turn dann bis zum nächsten Nachlesen fehlen ([Einlesen über Hooks](../explanation/hooks.md#vibe)).

## 3. Prüfen

[`doctor --setup`](../reference/10-befehle.md#doctor-setup) sagt in den Zeilen `hooks vibe` und `data vibe`, ob die Hooks eingetragen sind und was Vibe gespeichert hat:

```sh
total-recall doctor --setup | grep vibe
```

```text
hooks vibe   fail   ~/.vibe/hooks.toml lacks notification, session_end; add the hook block (c copies it)
data vibe    ok     ~/.vibe: 2 sessions, 1 subagent
```

Mit allen Hooks:

```text
hooks vibe   ok     ~/.vibe/hooks.toml: session_start, notification, session_end
data vibe    ok     ~/.vibe: 2 sessions, 1 subagent
```

Geprüft wird die globale `hooks.toml`, nicht die eines Projekts (`.vibe/hooks.toml`) und nicht zentral verwaltete Hooks. Jedes weitere Konto aus `homes` hat eine eigene Zeile (`hooks vibe 2`), mit `!` statt `×`, wenn die Hooks dort fehlen.

## 4. In der TUI

Dieselbe Prüfung ist die Seite **setup** der Ansicht **4 config** (`total-recall tui`, dann ++4++ und ++shift+tab++ oder ein Klick auf `setup`). ++down++ oder ein Klick markiert die Zeile `hooks vibe`; darunter erscheinen die Einträge für `hooks.toml`, und ++c++ kopiert sie in die Zwischenablage. Eintragen musst du sie selbst.

![Config, Seite setup mit Vibe: die Zeile hooks vibe meldet, dass in ~/.vibe/hooks.toml die Hooks nach jedem Turn und am Ende fehlen, darunter der Block zum Kopieren (c); data vibe zählt die Sessions und Subagenten](../assets/screenshots/config-setup-vibe.png)

*Seite setup mit eingeschaltetem Vibe: `hooks vibe` ist markiert und meldet, dass `notification` und `session_end` fehlen; darunter der Block, den ++c++ kopiert. `data vibe` zählt die Sessions und Subagenten*

Einschalten lässt sich Vibe auch hier: Seite **settings**, Zeile `harness.vibe.enabled`, ++enter++, `true` ([Einstellungen in der TUI ändern](65-einstellungen-tui.md)).
