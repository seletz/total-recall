---
title: Datenschutz
icon: lucide/shield-check
---
# Datenschutz

Das Archiv enthält alles, was du mit deinen Agenten besprochen hast. Es bleibt auf deinem Rechner. Diese Seite erklärt, was gespeichert wird, was maskiert wird und wo die Dateien liegen.

## Was gespeichert wird

Je **Session**:

- ID, Harness und Version, Name bzw. Titel,
- Arbeitsverzeichnis, Git-Root, Remote-URL (ohne Zugangsdaten) und Branch,
- verwendetes Modell,
- Start und Ende.

Je **Event** (Nachricht, Tool-Aufruf, Tool-Ergebnis):

- Zeitpunkt, Art, Rolle, Actor,
- der lesbare Text. Tool-Ergebnisse werden auf 4 KiB gekürzt.
- Tool-Name, Modell, Token-Zahlen,
- die vollständige Original-JSON-Zeile (`raw`), ebenfalls maskiert und komprimiert gespeichert ([Schema](../reference/40-schema.md#raw)); seit v1.3.0 ohne Größengrenze, damit das Archiv ohne die Transkripte auskommt. Abschaltbar mit `ingest.store_raw = false`, begrenzbar mit `ingest.raw_max_bytes`.
- Bilder und Dokumente, die du in eine Session einfügst oder die ein Werkzeug liest (Screenshots, PDFs), als [Blobs](../reference/40-schema.md#blobs), einmal je Inhalt. **Sie werden nicht maskiert**: Ein Bild lässt sich nicht nach Geheimnissen durchsuchen, ohne es zu zerstören. Ein Screenshot mit einem Passwort oder Token darin liegt also unverändert im Archiv. Abschaltbar mit `ingest.store_blobs = false`; dann bleibt nur der Hash als Verweis.

Je **Meta-Record** (seit Schema v7, Tabelle [`session_meta`](../reference/40-schema.md)): Records der Harness, die keine Nachricht sind, aber zur Session gehören, als ganze JSON-Zeile, maskiert und komprimiert. Bei Claude Code sind das vor allem: der Kontext, den die Harness in eine Runde eingefügt hat (die geladenen `CLAUDE.md`-Dateien, mit `@` erwähnte Dateien, Ausgaben der Hooks, Hinweise auf außerhalb geänderte Dateien, Umgebung), Text, den du getippt hast, während der Agent arbeitete (auch wieder entfernter), Modus und Pull Request der Session, Kosten und Dauer je Modell, der Index der Datei-Historie und das Workflow-Journal. Dateiinhalte stehen damit so im Archiv, wie der Agent sie gesehen hat. Dazu der **System-Prompt und die Tool-Definitionen** jeder Runde (`api-request-shape`, Attachment `prompt_snapshot`): einmal je Inhalt über alle Sessions als [Blob](../reference/40-schema.md#blobs), **maskiert** wie die Zeile (anders als Bilder; `ingest.store_blobs = false` lässt sie deshalb nicht aus). Der System-Prompt enthält, was die Harness beim Start geladen hat: Instruktionsdateien, Umgebung, Pfade, Git-Zustand. Abschaltbar mit `ingest.store_raw = false` (dann gar keine Meta-Records) oder je Typ mit `harness.claude.skip_record_types` (`"api-request-shape"`, `"attachment/prompt_snapshot"`).

**Sicherungskopien bearbeiteter Dateien** (seit v1.3.0): Bevor Claude Code eine Datei ändert, legt es eine Kopie unter `~/.claude/file-history` ab und löscht sie später mit dem Transkript. `total-recall` liest diese Kopien beim Ingest und legt sie einmal je Inhalt als [Blob](../reference/40-schema.md#session_meta) ab. Damit steht der **Quelltext jeder Datei, die ein Agent bearbeitet hat**, im Stand vor der Änderung im Archiv, auch Konfigurationsdateien, `.env`-Dateien und alles, was ein Agent anfasst. Textdateien werden **maskiert** wie der übrige Text (bekannte Token-Formate, Zuweisungen wie `password=…`, private Schlüssel); ein Geheimnis ohne erkennbares Format bleibt stehen. Binärdateien werden nicht maskiert und nur mit `ingest.store_blobs = true` gespeichert. Abschaltbar mit `ingest.store_file_history = false`; dann bleibt nur der Index (Pfad, Version, Zeitpunkt). `total-recall` schreibt nie in `~/.claude`.

Nicht gespeichert werden der API-Request-Cache der Harness (`api-request`, `api-request-blob`: wiederholt nur die Nachrichten), `last-prompt` und die Kataloge und Erinnerungen der Harness (sieben Attachment-Subtypen, siehe [Design](design.md#session_meta)).

### Mistral Vibe { #vibe }

Aus [Vibe](../how-to/29-vibe-anbinden.md) (standardmäßig aus) werden nur die Sessions gelesen: Nachrichten, Tool-Aufrufe mit Ergebnis, eingefügte Bilder, als Meta-Records die Denkblöcke des Modells und der Stand der Session (Titel, Verzeichnisse, Modell, Herkunft, Summe der verbrauchten Tokens). Text und Rohzeilen werden maskiert wie bei jeder Harness, mit denselben Grenzen.

**Nicht übernommen wird**, was Vibe daneben speichert:

- **Zugangsdaten:** `~/.vibe/.env` mit den API-Schlüsseln wird nie geöffnet. Aus `config.toml` und `config.d` verwendet `total-recall` nur den Abschnitt `[session_logging]` (wo die Sessions liegen), sonst nichts, und die Setup-Prüfung liest `hooks.toml`.
- **Systemprompt und Einstellungen** (`runtime-state.json`) sowie der **Benutzername** (`meta.json`): Sie stehen in Dateien, die gelesen werden, kommen aber nicht ins Archiv.
- **Modellkontext** (`checkpoint.json`): Die Datei wird nicht geöffnet.
- **Arbeitsprotokoll** im [Log-Layout](vibe-format.md#log-layout) (`logs/*.jsonl`): Die Datei wird gelesen, weil der Verlauf darin fortgeschrieben wird. Aus ihren Sätzen kommt nur, was den Verlauf, die Summe der Tokens und die Verzeichnisse ändert; die übrigen (Anfragen an das Modell, Tool-Läufe, Freigaben) kommen nicht ins Archiv.

Ein Test im Quellcode prüft das. Der Benutzername kann trotzdem in Pfaden stehen (`/home/<name>/…`), und was in einer Nachricht oder einer Tool-Ausgabe steht, wird archiviert: Gibt ein Agent eine `.env`-Datei aus, schützt nur die [Maskierung](#maskierung-von-geheimnissen).

### Projekt-Gedächtnis { #gedaechtnis }

Das **Projekt-Gedächtnis** der Harness (seit Schema v8, [`memory`](../reference/10-befehle.md#memory)): bei Claude Code die Markdown-Dateien in `~/.claude/projects/<projekt>/memory/`, die der Agent über dich, deine Vorlieben, Korrekturen und die Projekte anlegt. **Sie enthalten oft persönliche Notizen**: wie du arbeitest, wem du was zugesagt hast, Namen von Kollegen und Kunden, Einschätzungen. total-recall archiviert jede Fassung und auch gelöschte Dateien; was der Agent vergessen soll und deshalb löscht, bleibt im Archiv (und in seinen Backups). Der Inhalt wird vor dem Speichern **maskiert** wie der Text der Events, mit denselben Grenzen; ein Passwort in Fließtext erkennt die Maskierung nicht. Durchsuchbar ist nur die aktuelle Fassung (`memory --grep`), ältere bleiben über `memory --history` und `blob` lesbar. Abschaltbar mit `ingest.store_memory = false`; was schon archiviert ist, bleibt dann im Archiv.

## MCP-Server { #mcp }

[`total-recall mcp`](../how-to/55-mcp-anbinden.md) macht das Archiv für Agenten über Tools lesbar. Er öffnet das Archiv schreibgeschützt, hört auf keinem Port und ändert nichts; es gibt kein Tool zum Schreiben und keins für `sql`. Er liefert, was in der Datenbank steht (also maskiert, mit dem Stand von `ingest`), nicht mehr als die CLI. Aber: Was ein Tool zurückgibt, steht danach im Kontext der Session und geht an den Modellanbieter der Harness, und jede Session mit eingetragenem Server kann das **ganze** Archiv durchsuchen, auch Sessions aus anderen Repositories. Wer nach Kunden trennen muss, [legt den Server je Projekt fest](../how-to/55-mcp-anbinden.md#festlegen) (`total-recall mcp --project NAME` oder `--tenant NAME`): Dann sieht jedes Tool nur diesen Ausschnitt. Ein Agent mit Shell erreicht über die CLI trotzdem das ganze Archiv.

## Übergabe an einen anderen Agenten { #handoff }

[`total-recall handoff`](../reference/10-befehle.md#handoff) fasst ein Projekt für den nächsten Agenten zusammen, mit Zitaten aus Sessions und den Notizen des alten. Wer sie weitergibt, gibt sie auch dem Modellanbieter der neuen Harness. Dasselbe gilt für das MCP-Tool `handoff`: Ruft der Agent es auf, gehen Zitate und Notizen an seinen Anbieter, ohne dass du sie vorher liest. Der Befehl schreibt auf stdout oder, mit [`--save` und `--out`](../reference/10-befehle.md#handoff-save), in eine Datei mit den Rechten `0600`, in einem Git-Repository nur in eine dort ignorierte. Er maskiert jeden Text noch einmal mit den heutigen Regeln; die Grenzen unten gelten weiter. Notizen über die Person (Typ `user`) zählt er nur, bis man sie mit `--include-user` verlangt. Gehören die Sessions eines Projekts mehreren Mandanten, verlangt er `--tenant` und lässt das Gedächtnis weg. Mit `--tenant` gibt er auch sonst nur Gedächtnis aus, das selbst diesem Mandanten gehört. Die Übersicht gehört nicht ins Repository; verhindern kann total-recall das bei einer Umleitung (`>`) nicht, der Kopf der Übersicht sagt es. Gesicherte Dateien bleiben liegen, bis man sie löscht; `backup` und `prune` fassen sie nicht an.

## Maskierung von Geheimnissen

Vor dem Schreiben werden `text` und `raw` durchsucht, auch das `raw` der Meta-Records, ihre JSON-Blobs und die Text-Kopien der Datei-Historie sowie der Inhalt der Gedächtnis-Dateien (die Bilder, Dokumente und binären Kopien nicht, siehe oben). Treffer werden ersetzt durch `«redacted:<art>»`. Das betrifft unter anderem:

- private Schlüssel (PEM-Blöcke),
- Tokens von AWS, GitHub, Slack, OpenAI, Anthropic,
- JWTs,
- Zuweisungen wie `password=…`, `passwort: …`, `token: …`,
- Zugangsdaten in URLs (`https://user:pass@…`),
- lange, zufällig aussehende Zeichenketten in Zuweisungen.

Nicht maskiert werden zum Beispiel Git-SHAs, UUIDs und `op://`-Referenzen. Die sind keine Geheimnisse.

!!! warning "Grenzen"
    Die Maskierung ist nicht umkehrbar. Sie fängt typische Formate, aber nicht alles. Ein Passwort in Fließtext („das Passwort ist Sommer2026“) erkennt sie nicht. Behandle die Datenbank deshalb wie vertrauliche Daten.

Eigene Muster und Ausnahmen: `[redact]` in der [Konfiguration](../reference/20-konfiguration.md#redact).

## Wo die Dateien liegen

| Was | Ort (macOS) |
|---|---|
| Datenbank | `~/Library/Application Support/total-recall/archive.db` |
| Log | `total-recall.log` neben der Datenbank |
| Backups | `~/Documents/total-recall/archive-YYYY-MM-DD.db.zst`, weitere Kopien eines Tages mit Uhrzeit im Namen |
| Config | `~/.config/total-recall/config.toml` |

Auf Linux liegt die Datenbank unter `$XDG_DATA_HOME/total-recall/`.

## Warum die Datenbank nicht in iCloud liegt

SQLite schreibt im WAL-Modus. Neben `archive.db` liegen dann `archive.db-wal` und `archive.db-shm`. iCloud synchronisiert diese Dateien unabhängig voneinander und zu beliebigen Zeiten. Das kann die Datenbank beschädigen. Deshalb liegt die laufende Datenbank lokal in `Application Support`.

## Backups in iCloud

`total-recall backup` schreibt mit `VACUUM INTO` eine **konsistente** Kopie, komprimiert sie mit zstd und legt sie als einzelne Datei ab. Die ist sicher für iCloud. Zurückholen mit [`total-recall restore`](../reference/10-befehle.md#restore). Der Default-Ordner `~/Documents/total-recall` wird über iCloud Drive synchronisiert, wenn „Schreibtisch- & Dokumente-Ordner“ aktiv ist.

Aufbewahrt werden die letzten 7 Tageskopien und die letzte Kopie jedes Monats.

Beachte: Damit liegen die Backups auch bei Apple. iCloud Drive ist nur Ende-zu-Ende-verschlüsselt, wenn der „Erweiterte Datenschutz“ aktiv ist. Willst du das nicht, setze `backup.dir` auf einen lokalen Ordner.

## Pool und Analyse-Tool { #pool }

Wer mehrere Rechner auswertet, legt ihre Backups in ein [Pool-Verzeichnis](../how-to/69-pool-verzeichnis.md). Die Kopien dort sind **vollständige Archive**, mit allen Nachrichten, Rohzeilen und Anhängen, so wie die Backups selbst. Wer den Pool lesen kann, kann alles lesen, was die Agenten aller Rechner im Archiv haben. Das Pool-Verzeichnis gehört deshalb auf eine Freigabe, die nur du (oder dein Team, wenn alle alles sehen dürfen) lesen kann, nicht in einen öffentlich geteilten Ordner.

Das [Analyse-Tool](../reference/15-analyse.md) entpackt jede Kopie in einen Cache (Standard `~/.cache/total-recall/pool`, auf macOS `~/Library/Caches/total-recall/pool`); auch dort liegen vollständige Archive. Die Analyse-Datenbank selbst enthält **keinen Text**: keine Nachrichten, Titel, Tool-Argumente, Rohzeilen oder Anhänge, nur IDs, Namen aus der Konfiguration, Modell- und Tool-Namen, Branch, Remote-URL und Pfade mit `~`. Sie lässt sich deshalb eher weitergeben als ein Archiv; Projektnamen, Hostnamen und Arbeitszeiten verrät sie trotzdem.

## Live-Abgleich mit einer Zentrale (experimentell) { #live-abgleich }

Mit dem Live-Abgleich ([#369](https://github.com/seletz/total-recall/issues/369), noch nicht freigegeben) **verlassen die Daten den Rechner**: `total-recall push` schickt die neuen Zeilen des Archivs an die Zentrale eines Pools, mit Text, Rohzeilen, Meta-Records, Gedächtnis und Anhängen. Wer die Zentrale betreibt, sieht alles, was die Agenten aller Hosts im Archiv haben.

- **Was reist**: die gespeicherten Zeilen, also so, wie die Maskierung des Hosts sie hinterlassen hat. Unmaskiertes verlässt den Host nicht. Anhänge (Bilder, PDFs, Binärdateien der Datei-Historie) werden nie maskiert und reisen als Daten.
- **Transport**: HTTPS; das Token des Hosts steht in einer Datei, die nur der Besitzer lesen darf (`chmod 600`), und erscheint nie im Log. Die Zentrale speichert nur seinen SHA-256 und nimmt den Namen des Hosts daraus, nie aus der Anfrage.
- **Zweite Maskierung auf der Zentrale**: Die Regeln können je Host verschieden sein; ohne Zweitprüfung ist die Zentrale nur so gut wie der schwächste Host. `receive --redact` (auch `receive import --redact`) wendet die `[redact]`-Regeln der Zentrale beim Import zusätzlich auf Text und Rohzeilen der Events und auf die Rohzeilen der Meta-Records an. Anhänge und die JSON-Werte der Meta-Records (Blobs) bleiben davon unberührt.
- **Anhänge ablehnen**: `receive --refuse-binary` nimmt keine Binärdaten an, die keine Maskierung prüfen kann (alles außer Text und JSON). Die Zentrale fragt sie gar nicht erst an; der Verweis in der Rohzeile bleibt, die Daten fehlen dort, wie mit `store_blobs = false` auf einem Host.
- **Löschen**: Was ein Host geliefert hat, bleibt in der Zentrale, auch wenn der Host mit `receive host rm` widerrufen wird.

## Löschen

Es gibt keinen Löschbefehl. Willst du alles entfernen, lösche die Datenbank, das Log und die Backups, mit Pool auch die Kopie des Rechners im Pool-Verzeichnis (`<pool_dir>/<host>/`), den Cache des Analyse-Tools und die Analyse-Datenbank (`analytics.duckdb`). Das gilt auch für das Projekt-Gedächtnis: Eine Datei, die du oder der Agent löschst, bleibt mit allen Fassungen im Archiv. `sql` ist nur lesend und kann nichts löschen.
