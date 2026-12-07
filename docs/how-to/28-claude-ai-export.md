---
title: claude.ai-Export importieren
icon: lucide/file-down
---
# claude.ai-Export importieren

Chats in claude.ai, und seit Cowork in der Cloud läuft auch dessen Sessions, hinterlassen kein lokales Transkript. Der Weg ins Archiv ist der Datenexport von claude.ai: `total-recall import claude-ai` liest ihn ein, jeder Chat wird eine Session der Harness `claude-ai`. Das geht nur von Hand: Den Export stößt du in claude.ai an, und ein späterer Export bringt beim nächsten Import nur das Neue.

## 1. Export anfordern

In claude.ai: **Einstellungen**, **Datenschutz**, **Daten exportieren**. claude.ai schickt nach einer Weile eine Mail mit einem Link auf eine ZIP-Datei, etwa `data-2026-10-08.zip`. Darin stehen `conversations.json` (die Chats), `projects.json` (die Projekte in claude.ai) und `users.json`. Entpacken musst du nichts.

## 2. Importieren

```sh
total-recall import claude-ai ~/Downloads/data-2026-10-08.zip
```

Ausgabe gegen einen synthetischen Export mit zwei Chats:

```text
scanned 1 files: 1 changed, 0 unchanged, 0 locked; 6 new events, 1 meta records, 2 sessions touched (32ms)
```

- **Chats:** Jeder Chat wird eine Session mit seinem Namen als Titel, jede Nachricht ein Event; bei Antworten eines je Text, Tool-Aufruf (Websuche, Code) und Tool-Ergebnis. Das Nachdenken des Modells bleibt im Rohtext, ist aber kein Event.
- **Anhänge:** Hat claude.ai aus einem Dokument den Text ausgelesen, steht er als Meta-Record im Archiv, maskiert wie alles andere; die Nachricht nennt ihn als `[attachment: NAME]`. Von hochgeladenen Bildern und Dateien enthält der Export nur den Namen: `[file: NAME]`.
- **Tokens:** Der Export nennt keine. `stats --tokens` nennt die Chats unter den Sessions ohne Tokens je Event (`claude-ai: 3 sessions` im Demo-Archiv).
- **Wiederholen:** Derselbe Export noch einmal ändert nichts. Ein späterer Export (neue Datei) fügt nur neue Nachrichten an, auch an fortgesetzte Chats. Was du in claude.ai löschst, bleibt im Archiv.

Danach erscheinen die Chats wie andere Sessions, hier gegen das Demo-Archiv:

```sh
total-recall sessions --harness claude-ai
```

```text
START             DUR  ID        NAME                                REPO              BRANCH  HUMAN  AGENT
2026-10-06 12:15  4m   c3e6a9d2  Rezept für sechs Personen           claude.ai                 1      2
2026-09-17 21:10  8m   b7d2f5a8  Herbstwanderung planen              Reiseplanung              1      1
2026-09-15 19:30  12m  a1c4e7f0  Fahrtkosten in der Steuererklärung  mara/fahrtenbuch          2      2
```

```sh
total-recall show b7d2f5a8
```

```text
Herbstwanderung planen
claude-ai:b7d2f5a8-3c6e-4f9b-8a1d-7e2c5f8b3d46
time    2026-09-17 21:10 – 2026-09-17 21:18  (8m)
repo    /claude.ai/Reiseplanung
branch  
cwd     /claude.ai/Reiseplanung

── 2026-09-17 21:10:00  human (typed)
Plane drei Tage im Schwarzwald mit dieser Karte.

[attachment: etappen.txt]
[file: karte.jpg]

── 2026-09-17 21:11:05  agent
Drei Etappen von 14, 17 und 19 km. Am dritten Tag lohnt der frühe Start, Alpirsbach hat abends wenig Busse.
```

## 3. Projekte zuordnen

Der Export sagt nicht, in welchem Ordner auf deinem Rechner ein Chat zu Hause ist, und oft nicht einmal, zu welchem Projekt in claude.ai er gehört. Ohne Zuordnung zählt ein Chat eines Projekts in claude.ai unter `/claude.ai/<Projektname>`, ein Chat ohne Projekt unter `/claude.ai`. Das sind keine Verzeichnisse, aber Projekte in `stats --by project`:

```sh
total-recall stats --since 2026-09-01 --until 2026-10-31 --by project
```

```text
PERIOD      KEY                      SESSIONS  HUMAN  AGENT
…
total       /claude.ai               1         1      2
total       /claude.ai/Reiseplanung  1         1      1
…
```

Zwei Wege, sie deinen Projekten zuzuordnen:

- **Zuordnungsdatei** beim Import: ein JSON-Objekt von der UUID eines Chats, der UUID eines Projekts in claude.ai oder dessen Namen auf einen Ordner. Die UUID eines Chats steht hinter `claude-ai:` in `show`.

    ```json
    {
      "a1c4e7f0-2b5d-4e8a-9c3f-6d0b1e4a7c25": "~/src/fahrtenbuch",
      "Reiseplanung": "~/notizen/reisen"
    }
    ```

    ```sh
    total-recall import claude-ai --projects ~/projekte.json ~/Downloads/data-2026-10-08.zip
    ```

    Der Ordner wird das Arbeitsverzeichnis des Chats, Repo und Projekt folgen daraus. Die Datei gilt auch für Chats, die schon im Archiv sind: `import` liest den Export dann noch einmal und meldet `projects: N chats assigned`.
- **[`[[project]]`](../reference/20-konfiguration.md#project)** ordnet die Pfade unter `/claude.ai` einem Projekt zu, jederzeit und ohne Import:

    ```toml
    [[project]]
    name = "reisen"
    match = ["~/notizen/reisen", "/claude.ai/Reiseplanung"]
    ```

Alle Varianten mit echter Ausgabe: [`import`](../reference/10-befehle.md#import).

## 4. Prüfen

Das Format des Exports ist nicht dokumentiert. Ändert claude.ai es, merkt `import` das nicht von selbst; `doctor` prüft die importierten Exporte auf Felder und Inhaltstypen, die `total-recall` nicht kennt (ohne Inhalte auszugeben):

```sh
total-recall doctor --harness claude-ai
```

```text
harness claude-ai: 1 sources, 8 lines
versions (newest first): none
no unknown record types, content blocks or missing fields
```

Findet es etwas, bleibt nichts verloren: Unbekanntes steht im Rohtext jedes Events. Melde den Befund dann als Issue.

## 5. In der TUI

Die Chats stehen überall, wo Sessions stehen. In der **Suche** (`total-recall tui`, Ansicht **1 search**) findest du sie wie andere; die Vorschau rechts zeigt die ID mit Präfix `claude-ai:` und das Projekt:

![Suche: Treffer in einem importierten Chat von claude.ai, die ID mit Präfix claude-ai:, das Projekt aus der Zuordnungsdatei](../assets/screenshots/search-claude-ai.png)

*Suche nach `Pendlerpauschale`: Treffer in einem Chat, den die Zuordnungsdatei dem Projekt fahrtenbuch zugeordnet hat*

++enter++ (oder ein Doppelklick) öffnet den Chat:

![Ein Chat aus dem Export von claude.ai: die Nachricht nennt Anhang und hochgeladene Datei, das Projekt ist das Projekt Reiseplanung in claude.ai](../assets/screenshots/session-claude-ai.png)

*Ein Chat aus dem Projekt „Reiseplanung“ in claude.ai: die Nachricht nennt den Anhang und das hochgeladene Bild*

In der Ansicht **2 stats** stehen die Chats mit `a` (je Agent) als `claude-ai main`, mit `p` (je Projekt) unter ihrem Projekt bzw. `/claude.ai`. Die Seite **projects** der Ansicht **4 config** listet `/claude.ai` und `/claude.ai/<Projektname>` unter den Pfaden ohne Projekt; ++m++ legt daraus ein Muster für eine Definition an ([Projekte definieren](67-projekte-definieren.md)).
