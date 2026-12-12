---
title: Mehrere Konten mit eigenen Ordnern
icon: lucide/users
---
# Mehrere Konten mit eigenen Ordnern

Claude Code legt Transkripte und Gedächtnis eines Logins in `$CLAUDE_CONFIG_DIR/projects` ab, ohne die Variable in `~/.claude/projects`. Wer mehrere Konten nutzt, etwa ein privates und eines für die Arbeit, gibt jedem einen eigenen Konfigurationsordner (`CLAUDE_CONFIG_DIR=~/.claude-accounts/arbeit`). Dieses Rezept stellt ein Konto, dessen `projects` bisher ein symbolischer Link auf `~/.claude/projects` war, auf einen eigenen Ordner um, ohne dass im Archiv etwas verloren geht oder doppelt zählt. Es braucht v1.17.0 (Schema v15).

## Was total-recall dafür braucht

- **Alle Ordner kennen.** Ein Hook unter dem Konto `arbeit` läuft mit dessen `CLAUDE_CONFIG_DIR`; ohne Angabe liest er nur dessen Ordner. Mit [`projects_dirs`](../reference/20-konfiguration.md#projects_dirs) oder [`projects_from_registry`](../reference/20-konfiguration.md#projects_from_registry) liest jeder Lauf alle, jeden Ordner einmal: Ein Link auf `~/.claude/projects` ist derselbe Ordner und zählt nicht doppelt.
- **Hooks in jedem Konto.** Jedes Konto hat seine eigene `settings.json`. Fehlen dort die Hooks, kommen die Sessions des Kontos erst mit dem nächsten `ingest --all` ins Archiv (oder mit einem `SessionStart`-Hook eines anderen Kontos, der alle Ordner liest).
- **Gedächtnis je Ordner.** Dasselbe Projekt kann in beiden Ordnern ein Gedächtnis haben. Seit Schema v15 sind das zwei Gedächtnisse mit eigenen Dateien und Fassungen; `memory` und der Reiter `5 memory` nennen das Konto in Klammern. Vorher (v1.16) zog das Projekt bei jedem Lauf zwischen den Ordnern um und bekam abwechselnd die Fassung des einen und des anderen.

## Umstellen, in dieser Reihenfolge

**1. Aktualisieren und migrieren.** Nach dem Update auf v1.17.0 sichern und migrieren, wie unter [Aktualisieren](10-installieren.md#aktualisieren) beschrieben:

```sh
total-recall backup
total-recall migrate
```

**2. Die Ordner eintragen, solange der Link noch besteht.** Stehen die Konten in einer Registry ([`account_registry`](../reference/20-konfiguration.md#account-registry), Eintrag `dir` je Login), reicht ein Schalter; sonst die Ordner einzeln:

```sh
total-recall config set harness.claude.projects_from_registry true
# oder ohne Registry:
total-recall config set harness.claude.projects_dirs '["~/.claude-accounts/arbeit/projects"]'
```

Solange `~/.claude-accounts/arbeit/projects` noch auf `~/.claude/projects` zeigt, ist es derselbe Ordner. Die Prüfung nennt ihn einmal:

```console
$ total-recall doctor --setup | grep -E 'hooks|transcripts'
hooks        ok     ~/.claude/settings.json: SessionStart, Stop, SubagentStop, SessionEnd
transcripts  ok     ~/.claude/projects
```

**3. Alles einlesen.** So ist alles bis hierher im Archiv, bevor sich ein Ordner ändert:

```sh
total-recall ingest --all
```

**4. Den Ordner des Kontos anlegen.** Die Sessions des Kontos beenden, dann den Link durch einen Ordner ersetzen. `rm` auf den Link entfernt nur den Link, nicht `~/.claude/projects`:

```sh
rm ~/.claude-accounts/arbeit/projects            # der Link
mkdir ~/.claude-accounts/arbeit/projects
```

Claude Code liest das Gedächtnis eines Projekts aus dem Ordner des Kontos. Ein Projekt, das unter `arbeit` mit seinem bisherigen Gedächtnis weiterlaufen soll, bekommt eine Kopie:

```sh
mkdir -p ~/.claude-accounts/arbeit/projects/-home-mara-src-kompass
cp -Rp ~/.claude/projects/-home-mara-src-kompass/memory ~/.claude-accounts/arbeit/projects/-home-mara-src-kompass/
```

Ab jetzt sind es zwei Gedächtnisse: Was der Agent unter `arbeit` ändert, ändert nur die Kopie. Das Archiv nimmt die Kopie beim nächsten Lauf als neues Gedächtnis mit eigenen Fassungen auf; das Original bleibt, wie es ist. Ohne Kopie beginnt das Konto ohne Gedächtnis.

Alte Transkripte bleiben in `~/.claude/projects` und im Archiv. Wer eine alte Session unter `arbeit` mit `--resume` fortsetzen will, kopiert ihr Transkript in den neuen Ordner (kopieren, nicht verschieben). Doppelt zählt dadurch nichts: total-recall erkennt Sessions und Events an ihrer ID, die Kopie bringt nur, was dazukommt. `file-history` kann als Link bleiben oder ein eigener Ordner werden; total-recall liest die Sicherungskopien aus dem Ordner `file-history` neben dem projects-Ordner des Transkripts.

**5. Hooks für das Konto.** Jetzt nennt die Prüfung beide Ordner und eine Zeile für die Hooks des Kontos:

```console
$ total-recall doctor --setup | grep -E 'hooks|transcripts'
hooks         ok     ~/.claude/settings.json: SessionStart, Stop, SubagentStop, SessionEnd
transcripts   ok     2 projects dirs: ~/.claude/projects, ~/.claude-accounts/arbeit/projects
hooks arbeit  warn   ~/.claude-accounts/arbeit/settings.json not found; its sessions arrive with ingest --all (c copies the hook block)
```

Den Block aus `total-recall hooks print` in `~/.claude-accounts/arbeit/settings.json` einfügen (eine vorhandene Datei ergänzen, nicht überschreiben; siehe [Hooks einrichten](20-hooks-einrichten.md)). Danach:

```console
$ total-recall doctor --setup | grep -E 'hooks|transcripts'
hooks         ok     ~/.claude/settings.json: SessionStart, Stop, SubagentStop, SessionEnd
transcripts   ok     2 projects dirs: ~/.claude/projects, ~/.claude-accounts/arbeit/projects
hooks arbeit  ok     ~/.claude-accounts/arbeit/settings.json: SessionStart, Stop, SubagentStop, SessionEnd
```

**6. Prüfen.** Der erste Lauf nimmt die Kopie des Gedächtnisses auf, der zweite schreibt nichts mehr:

```console
$ total-recall ingest --all
scanned 1 files: 0 changed, 1 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched, memory: 2 new versions, 0 deleted (2ms)
$ total-recall ingest --all
scanned 1 files: 0 changed, 1 unchanged, 0 locked; 0 new events, 0 meta records, 0 sessions touched (1ms)
```

(Ausgabe eines kleinen Beispiels mit einer Session und zwei Gedächtnis-Dateien.) `memory` zeigt beide Gedächtnisse mit dem Konto in Klammern, im Demo-Archiv:

```console
$ total-recall memory --project /home/mara/src/kompass
PROJECT            PATH                    FILE                CHANGED           SIZE   VERSIONS
kompass (.claude)  /home/mara/src/kompass  MEMORY.md           2026-10-31 22:40  177 B  4
kompass (.claude)  /home/mara/src/kompass  conventions.md      2026-10-28 09:30  308 B  1
kompass (.claude)  /home/mara/src/kompass  release-process.md  2026-10-31 22:35  695 B  3
kompass (arbeit)   /home/mara/src/kompass  MEMORY.md           2026-11-01 17:05  70 B   1
kompass (arbeit)   /home/mara/src/kompass  review.md           2026-11-01 17:00  238 B  1
```

Die Angabe mit dem Konto wählt eines aus: `total-recall memory --history MEMORY.md --project "kompass (arbeit)"`. In der Klammer steht der Name des Konfigurationsordners, `.claude` für den Standardordner.

## In der TUI

Die Prüfung aus Schritt 5 ist in der Ansicht **4 config** die Seite **setup** (++shift+tab++ vom Status aus, oder `total-recall tui config`). ++down++ markiert die Zeile `hooks arbeit`; darunter steht der Hook-Block für die `settings.json` des Kontos, ++c++ kopiert ihn in die Zwischenablage:

![Config, Seite setup mit dem projects-Ordner eines zweiten Kontos: transcripts nennt beide Ordner, die Zeile hooks arbeit meldet, dass in dessen settings.json die Hooks fehlen, darunter der Hook-Block zum Kopieren (c)](../assets/screenshots/config-setup-accounts.png)

*Seite setup: `transcripts` nennt beide projects-Ordner, `hooks arbeit` meldet die fehlenden Hooks des Kontos; ++c++ kopiert den Block*

Im Reiter **5 memory** (Taste `5`, ein Klick auf den Reiter oder `total-recall tui memory`) stehen die beiden Gedächtnisse von kompass nebeneinander, mit dem Konto in Klammern; ++up++/++down++ oder ein Klick markiert eine Zeile, ++enter++ oder ein zweiter Klick öffnet sie:

![Reiter memory: kompass (.claude) und kompass (arbeit) nebeneinander, derselbe Pfad, eigene Dateien](../assets/screenshots/memory-tab.png)

*Reiter `5 memory`: `kompass (.claude)` und `kompass (arbeit)` sind dasselbe Projekt in den Ordnern zweier Konten*

![Das Gedächtnis von kompass im projects-Ordner des zweiten Kontos arbeit: eigene Dateien, der Kopf nennt das Konto in Klammern](../assets/screenshots/memory-tab-account.png)

*`kompass (arbeit)` geöffnet: die Dateien des Kontos `arbeit`; ++esc++ führt zurück in die Liste*

Aus einer Session führt `M` zum Gedächtnis ihres Projekts in dem Ordner, in dem ihr Transkript liegt.

## Was nicht passiert

- **Keine Löschungen im anderen Konto.** Fehlt eine Datei im Ordner von `arbeit`, gilt sie nur dort als gelöscht. Ein Lauf, der nur einen Ordner liest (ein Hook unter einem Konto ohne `projects_dirs`), lässt die übrigen in Ruhe.
- **Kein Umzug zwischen den Ordnern.** Jeder Lauf schreibt für ein unverändertes Gedächtnis nichts, auch wenn er abwechselnd den einen und den anderen Ordner liest.
- **Nichts in den Ordnern von Claude Code.** total-recall liest die projects-Ordner, die `settings.json` und die Registry nur; anlegen, kopieren und Hooks eintragen bleibt bei dir.
