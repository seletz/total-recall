---
title: Release-Assets
icon: lucide/package
---
# Release-Assets

Was ein [Release auf GitHub](https://github.com/seletz/total-recall/releases) als Dateien trägt und wie man sie prüft. Die Dateinamen folgen alle dem Schema `total-recall-<tag>-<os>-<arch>`; `<os>` ist `darwin` oder `linux`, `<arch>` `amd64` oder `arm64`.

| Datei | Inhalt |
|---|---|
| `total-recall-<tag>-<os>-<arch>.tar.gz` | Das statische Binary `total-recall` und die Shell-Vervollständigungen für bash, zsh und fish. Das darwin-Binary ist ab v1.0.2 [signiert und notarisiert](#signatur-der-macos-binaries). |
| `total-recall-<tag>-<os>-<arch>.cdx.json` | Die [SBOM](#sbom) des Binarys aus demselben Archiv. |
| `checksums-<tag>.txt` | SHA-256 aller Archive und SBOMs im Format von `sha256sum`. |
| `total-recall-analytics-<tag>-<os>-<arch>.tar.gz` | Das [Analyse-Tool](15-analyse.md) für `darwin-arm64`, `darwin-amd64` und `linux-amd64`, siehe [Analyse-Tool](#analyse-tool). |
| `total-recall-analytics-<tag>-<os>-<arch>.cdx.json` | Die SBOM des Analyse-Tools aus demselben Archiv. |
| `checksums-total-recall-analytics-<tag>-<os>.txt` | SHA-256 der Archive und SBOMs des Analyse-Tools, eine Datei je Betriebssystem (`darwin`, `linux`). |

Die Dateien von `total-recall` entstehen in einem Lauf von goreleaser aus dem getaggten Commit (`.goreleaser.yml`, Workflow `release.yml`), die des Analyse-Tools danach in zwei weiteren Läufen ([Analyse-Tool](#analyse-tool)). `mise run release:snapshot` baut dieselben Dateien lokal nach `dist/`, ohne etwas zu veröffentlichen; die Version heißt dann `<letzter Tag>-SNAPSHOT-<commit>`. Der Snapshot signiert nicht, weil die [Secrets](#secrets-des-release-laufs) lokal fehlen; einen signierten Snapshot baut der Workflow [`signed-snapshot.yml`](#signatur-ohne-release-testen).

## Checksummen prüfen

Archiv, SBOM und Checksummen-Datei in ein Verzeichnis laden, dann:

```sh
sha256sum --ignore-missing -c checksums-v1.0.0.txt
```

Auf macOS ohne coreutils: `shasum -a 256 --ignore-missing -c checksums-v1.0.0.txt`.

## SBOM

Jedes Archiv hat eine Software Bill of Materials im Format [CycloneDX](https://cyclonedx.org/) 1.6 als JSON: die Liste aller Go-Module, die in genau dieses Binary gelinkt sind, mit Version und Hash, dazu die Go-Toolchain und die Build-Einstellungen. Die Module unterscheiden sich je Plattform (Linux und macOS linken verschiedene Systemschichten), deshalb gibt es eine SBOM je Archiv.

Erzeugt wird sie mit [cyclonedx-gomod](https://github.com/CycloneDX/cyclonedx-gomod) im Modus `bin` aus dem fertigen Binary, nicht aus dem Quellcode: Die Modulliste ist die, die der Go-Linker in das Binary geschrieben hat. Die Version des Werkzeugs ist in `mise.toml` festgelegt und in der CI dieselbe, siehe [Werkzeuge des Release-Laufs](#werkzeuge-des-release-laufs).

Aufbau der Datei:

- `metadata.component`: die Hauptkomponente, Name `total-recall`, Version ohne `v` (`1.0.0`), purl mit Modulpfad, Version und Plattform (`pkg:golang/github.com/seletz/total-recall@v1.0.0?goarch=arm64&goos=darwin&type=module#cmd/total-recall`), Verweis auf das Repository.
- `metadata.properties`: Hashes des Binarys, Compiler, `CGO_ENABLED`, `GOOS`, `GOARCH` und die übrigen Build-Einstellungen aus den Build-Infos des Binarys (`cdx:gomod:build:…`).
- `components`: je Modul Name, Version, SHA-256-Hash (derselbe Wert wie der `h1:`-Hash in `go.sum`, nur hexadezimal statt Base64), purl mit Plattform und, soweit erkannt, die Lizenz als `evidence`. Die Lizenzerkennung ist heuristisch; wo sie eine veraltete SPDX-Kennung liefert (etwa `GPL-2.0+` für `github.com/golang/freetype`, das wahlweise unter FreeType-Lizenz oder GPL steht), steht die Kennung als Lizenzname statt als `id`, damit die Datei dem Schema entspricht. Die Go-Standardbibliothek steht als Modul `std` mit der Go-Version.
- `dependencies`: der Abhängigkeitsgraph über die purls.

Serial Number und Zeitstempel sind je Lauf neu; zwei Läufe ergeben deshalb keine byte-gleichen Dateien. Maßgeblich ist die Datei, die im Release hängt und in `checksums-<tag>.txt` steht.

### SBOM prüfen

Formal gegen das CycloneDX-Schema mit der [CycloneDX CLI](https://github.com/CycloneDX/cyclonedx-cli):

```sh
cyclonedx validate --input-file total-recall-v1.0.0-darwin-arm64.cdx.json --input-version v1_6 --fail-on-errors
```

Inhaltlich gegen das Repository mit dem Prüfwerkzeug der Releases. Es braucht den Quellcode des getaggten Commits, weil es die Modulhashes mit `go.sum` vergleicht:

```sh
git clone https://github.com/seletz/total-recall.git
cd total-recall
git checkout v1.0.0
go run ./tools/sbom check -version 1.0.0 /pfad/zu/total-recall-v1.0.0-darwin-arm64.cdx.json
```

Geprüft wird: Dateiname nach dem Schema, gültiges JSON, `bomFormat` `CycloneDX` und `specVersion` `1.6`, Hauptkomponente `total-recall` in der angegebenen Version mit Repository-Verweis, Plattform in jeder purl gleich der im Dateinamen, jedes Modul mit Version und Hash genau so in `go.sum`, Standardbibliothek vorhanden. Bei Erfolg eine Zeile je Datei:

```
total-recall-v1.0.0-darwin-arm64.cdx.json: darwin/arm64, 39 modules, go1.27.3
```

Ein ganzes `dist/`-Verzeichnis aus `mise run release:snapshot` prüft `go run ./tools/sbom check dist` zusätzlich darauf, dass jedes Archiv eine SBOM hat und jede SBOM mit passender Prüfsumme in der Checksummen-Datei steht; `mise run sbom:check` baut den Snapshot und prüft ihn in einem Schritt. Die CI tut dasselbe bei jedem Pull Request, und der Release-Lauf prüft jede SBOM, bevor goreleaser Prüfsummen bildet und hochlädt.

## Signatur der macOS-Binaries

Die darwin-Binaries (amd64 und arm64) sind ab v1.0.2 mit einem Developer-ID-Application-Zertifikat signiert, mit Hardened Runtime und Apple-Zeitstempel, und von Apples Notary Service notarisiert. macOS startet sie deshalb ohne Gatekeeper-Dialog, auch aus einem Archiv, das der Browser mit Quarantäne-Attribut abgelegt hat. Die Linux-Binaries sind unverändert unsigniert.

Signiert wird im Release-Lauf auf dem Linux-Runner mit [quill](https://github.com/anchore/quill) über den Block `notarize.macos` in `.goreleaser.yml`. Der Schritt gehört zur Build-Phase von goreleaser: Er schreibt die Signatur in die Binaries in `dist/`, bevor Archive, SBOMs und Prüfsummen entstehen. Archiv, SBOM (`cdx:gomod:binary:hash:…`) und `checksums-<tag>.txt` beschreiben also das signierte Binary, das auch ausgeliefert wird. Der Lauf wartet auf Apples Antwort (höchstens 20 Minuten); eine abgelehnte Einreichung bricht das Release ab, bevor etwas hochgeladen wird.

Ein Notarisierungs-Ticket lässt sich nur an Bundles, Disk-Images und Installer-Pakete heften (`stapler`), nicht an ein nacktes Mach-O-Binary. Beim ersten Start holt macOS das Ticket deshalb bei Apple; ohne Netz prüft Gatekeeper nur die Signatur.

Der Homebrew-Cask verlässt sich seit v1.3.0 auf diese Signatur und entfernt das Quarantäne-Attribut nicht mehr; `xattr -l "$(brew --prefix)/bin/total-recall"` zeigt es nach der Installation weiterhin, `spctl` meldet das Binary trotzdem als `accepted`. Der `postflight`-Schritt bis v1.2.1 war die Übergangslösung für Releases ohne Signatur. Ein Release, das ohne die Secrets gebaut wurde, startet aus dem Cask also nicht ohne Gatekeeper-Dialog; der Workflow [`signed-snapshot.yml`](#signatur-ohne-release-testen) prüft die Secrets vorher.

### Signatur prüfen

Nach dem Entpacken des Archivs:

```sh
codesign -dv --verbose=2 ./total-recall
```

Erwartet sind in der Ausgabe eine Zeile `Authority=Developer ID Application: …`, darunter `Authority=Developer ID Certification Authority` und `Authority=Apple Root CA`, sowie `flags=0x10000(runtime)` für die Hardened Runtime und ein `Timestamp=…`. Ein unsigniertes Binary meldet `code object is not signed at all`; ein nur ad-hoc signiertes zeigt `Signature=adhoc` und keine `Authority`-Zeilen.

Die Gatekeeper-Bewertung samt Notarisierung:

```sh
spctl -a -vv -t install ./total-recall
```

Erwartet: `./total-recall: accepted` mit `source=Notarized Developer ID`. `-t install` ist die passende Bewertung für ein einzelnes Kommandozeilen-Binary; `-t exec` bewertet App-Bundles und meldet hier auch bei korrekt notarisiertem Binary `rejected (the code is valid but does not seem to be an app)`. Nur `source=Developer ID` heißt signiert, aber nicht notarisiert (oder das Ticket war offline nicht erreichbar); `rejected` heißt, dass die Datei so nicht startet. Wer den Quarantäne-Fall nachstellen will, lädt das Archiv über den Browser statt mit `curl`, entpackt es und ruft `./total-recall --version` auf; mit einem notarisierten Binary erscheint kein Dialog.

### Signatur ohne Release testen

Der Workflow `signed-snapshot.yml` prüft Signatur und Notarisierung, ohne ein Release zu veröffentlichen: etwa nach dem Einrichten oder Erneuern der [Secrets](#secrets-des-release-laufs) oder nach einer Änderung an `notarize.macos`. Er läuft nur auf Anstoß (`workflow_dispatch`), mit demselben Setup und derselben goreleaser-Version wie `release.yml`, und ruft `goreleaser release --snapshot --clean` mit den fünf Secrets auf. goreleaser signiert und notarisiert dabei wie im Release-Lauf, denn der Notarisierungs-Schritt gehört zur Build-Phase und wird im Snapshot-Modus nicht übersprungen; `--snapshot` lässt nur Veröffentlichung und Validierung aus. Der Lauf legt keinen Tag an, erzeugt kein GitHub-Release, hat nur Leserechte auf das Repository und bekommt den Token für den Homebrew-Tap nicht.

Der Lauf bricht ab, wenn eines der fünf Secrets fehlt, statt unsigniert zu bauen. Nach dem Bau liest er die Signatur jedes darwin-Binarys mit `quill describe` zurück und schlägt fehl, wenn ein Binary unsigniert oder nur ad hoc signiert ist, kein Team-ID trägt oder die Hardened Runtime fehlt; die Antwort von Apple hat goreleaser zuvor abgewartet (`wait: true`), eine Ablehnung bricht den Lauf schon dort ab. Die darwin-Archive, ihre SBOMs und die Checksummen-Datei hängen sieben Tage als Workflow-Artefakt `signed-snapshot-darwin` am Lauf. Die Archive heißen wie im Release nach dem letzten Tag (`total-recall-<tag>-darwin-<arch>.tar.gz`), das Binary meldet aber `<letzter Tag>-SNAPSHOT-<commit>`.

Starten, auf dem Default-Branch oder einem anderen Branch (`--ref`), und auf das Ende warten:

```sh
gh workflow run signed-snapshot.yml --ref develop
gh run watch "$(gh run list --workflow signed-snapshot.yml --limit 1 --json databaseId --jq '.[0].databaseId')"
```

Das Artefakt holen und auf dem Mac prüfen:

```sh
gh run download --name signed-snapshot-darwin --dir snapshot
cd snapshot
tar -xzf total-recall-*-darwin-arm64.tar.gz
codesign -dv --verbose=2 ./total-recall
spctl -a -vv -t install ./total-recall
./total-recall --version
```

Erwartet ist dieselbe Ausgabe wie bei einem Release, siehe [Signatur prüfen](#signatur-prufen): die Developer-ID in den `Authority`-Zeilen, `flags=0x10000(runtime)`, ein `Timestamp` und `accepted` mit `source=Notarized Developer ID`. Für amd64 entsprechend das zweite Archiv. `gh run download` ohne `--name` lädt die Artefakte des zuletzt gewählten Laufs; mit `gh run download <run-id>` einen bestimmten.

Ein `workflow_dispatch`-Workflow lässt sich erst starten, wenn er im Default-Branch liegt; `--ref` auf einen anderen Branch geht danach.

### Secrets des Release-Laufs

Der Workflow `release.yml` reicht fünf Repository-Secrets als Umgebungsvariablen an goreleaser durch. Fehlt `MACOS_SIGN_P12` oder ist es leer, überspringt goreleaser den Schritt und die darwin-Binaries bleiben unsigniert; alles andere am Release läuft wie bisher. Snapshot-Builds, die CI und Forks ohne Secrets sind davon nicht betroffen.

| Secret | Inhalt |
|---|---|
| `MACOS_SIGN_P12` | Das Developer-ID-Application-Zertifikat samt privatem Schlüssel als PKCS#12-Datei (`.p12`), base64-kodiert. |
| `MACOS_SIGN_PASSWORD` | Das Passwort der `.p12`-Datei. |
| `MACOS_NOTARY_KEY` | Der private Schlüssel des App-Store-Connect-API-Keys (`.p8`), base64-kodiert. |
| `MACOS_NOTARY_KEY_ID` | Die Key-ID des API-Keys (zehn Zeichen, steht in App Store Connect neben dem Key). |
| `MACOS_NOTARY_ISSUER_ID` | Die Issuer-ID des Teams (UUID, steht auf derselben Seite über der Key-Liste). |

Einrichten, einmalig durch den Maintainer:

1. **Zertifikat.** In der Apple-Developer-Konsole ein Zertifikat vom Typ „Developer ID Application" ausstellen und in der Schlüsselbund-Verwaltung installieren. Dort das Zertifikat zusammen mit dem privaten Schlüssel als `.p12` exportieren und ein Passwort vergeben. Kodieren und als Secret setzen:

    ```sh
    base64 -i developer-id-application.p12 | tr -d '\n' | gh secret set MACOS_SIGN_P12
    gh secret set MACOS_SIGN_PASSWORD
    ```

2. **API-Key.** In App Store Connect unter „Users and Access“ → „Integrations“ → „App Store Connect API“ einen Team-Key mit der Rolle „Developer“ anlegen. Die `.p8`-Datei gibt es nur einmal zum Download. Kodieren und mit Key-ID und Issuer-ID als Secrets setzen:

    ```sh
    base64 -i AuthKey_XXXXXXXXXX.p8 | tr -d '\n' | gh secret set MACOS_NOTARY_KEY
    gh secret set MACOS_NOTARY_KEY_ID
    gh secret set MACOS_NOTARY_ISSUER_ID
    ```

3. **Prüfen.** `gh secret list` zeigt die fünf Namen. Ein Lauf von [`signed-snapshot.yml`](#signatur-ohne-release-testen) zeigt, ob die Secrets stimmen, ohne ein Release zu machen. Das nächste Release signiert; die Schritte `signing` und `notarizing` erscheinen im Log des Workflows, und die [Prüfung](#signatur-prufen) am heruntergeladenen Archiv muss die Developer-ID zeigen.

Das `-i` von `base64` ist die macOS-Schreibweise; auf Linux `base64 -w0 datei`. Die kodierten Dateien nie ins Repository legen; `gh secret set` liest den Wert von der Standardeingabe, sodass er nicht in der Shell-History landet.

Das Developer-ID-Zertifikat gilt fünf Jahre, der Zeitstempel hält bestehende Signaturen darüber hinaus gültig. Ein neues Zertifikat heißt nur `MACOS_SIGN_P12` und `MACOS_SIGN_PASSWORD` neu setzen; die API-Keys verfallen nicht, lassen sich aber in App Store Connect widerrufen.

## Analyse-Tool

Das [Analyse-Tool](15-analyse.md) `total-recall-analytics` braucht cgo (DuckDB) und lässt sich deshalb nicht wie `total-recall` vom Linux-Runner für alle Plattformen bauen. `release.yml` baut es nach dem Lauf von `total-recall` in zwei eigenen Jobs mit derselben goreleaser-Version und der Konfiguration `.goreleaser-analytics.yml`; die Umgebungsvariable `ANALYTICS_OS` wählt die Builds:

| Job | Runner | baut |
|---|---|---|
| `analytics-darwin` | `macos-15` (arm64) | `darwin-arm64` nativ, `darwin-amd64` mit `clang -arch x86_64`; beide signiert und notarisiert; Cask `total-recall-analytics` |
| `analytics-linux` | `ubuntu-latest` im Container `golang:<go-version>-bookworm` | `linux-amd64`, gegen glibc und libstdc++ von Debian 12 |

Jeder Lauf hängt seine Archive, SBOMs und seine Checksummen-Datei an das bestehende Release und lässt dessen Text stehen (`release.mode: keep-existing`, kein eigenes Changelog). Die CI baut bei jedem Pull Request dieselben Snapshots auf denselben Runnern (`analytics-release-snapshot-darwin`, `analytics-release-snapshot-linux`), prüft die SBOMs und startet die Binaries; `mise run analytics:release:snapshot` baut den Snapshot für das eigene Betriebssystem nach `dist-analytics/`.

**DuckDB aus dem Quellcode:** Vor dem Go-Build baut `scripts/analytics-duckdb.sh` (goreleaser-Hook, `mise run analytics:duckdb`) DuckDB im Commit aus `analytics/duckdb/duckdb.lock` als statische Bibliotheken je Zielplattform, mit den Erweiterungen aus `analytics/duckdb/extensions.cmake` fest eingebaut (`sqlite_scanner` im Commit, den DuckDB selbst für diese Version festlegt) und ohne die Fähigkeit, Erweiterungen zur Laufzeit zu laden. Go linkt sie mit dem Build-Tag `duckdb_use_static_lib` des Treibers (`analytics/internal/duck/cgo_<os>_<arch>.go`) statt der fertigen DuckDB-Bibliothek, der `sqlite_scanner` fehlt. Ein Build ohne das Tag startet nicht (`built without the static DuckDB …`). Der DuckDB-Build dauert je Plattform einige Minuten; die Workflows legen das Ergebnis in den Actions-Cache, Schlüssel ist der Hash von Lock, Erweiterungsliste und Skript.

Warum nicht die Erweiterung von `extensions.duckdb.org` beilegen: DuckDB lädt sie mit `dlopen`. Die Hardened Runtime eines signierten Binarys lädt aber nur Bibliotheken, die Apple oder dasselbe Team signiert hat (`mapping process and mapped file (non-platform) have different Team IDs`). Mit unserer Developer-ID signieren lässt sich die Datei nicht: `codesign` lehnt sie ab (`main executable failed strict validation`), weil DuckDB hinter das Mach-O einen eigenen Signatur-Block hängt. Übrig bliebe die Berechtigung `com.apple.security.cs.disable-library-validation`, die die Prüfung für das ganze Binary abschaltet. Eingebaut braucht es nichts davon.

**Signatur:** genau wie bei `total-recall` (Developer ID, Hardened Runtime, Zeitstempel, notarisiert), ohne Berechtigungen (Entitlements). Prüfen wie unter [Signatur prüfen](#signatur-prufen); `codesign -d --entitlements - ./total-recall-analytics` gibt nichts aus. Der Workflow `signed-snapshot.yml` hat dafür den Job `analytics`: Er baut den signierten Snapshot auf einem Mac, prüft Hardened Runtime, Team-ID und das Fehlen von Berechtigungen mit `codesign` und startet das signierte arm64-Binary mit `version`. Das Artefakt heißt `signed-snapshot-analytics-darwin`.

**SBOM:** wie bei `total-recall`, geprüft gegen `analytics/go.sum`:

```sh
go run ./tools/sbom check -name total-recall-analytics -version 1.11.0 -sum analytics/go.sum total-recall-analytics-v1.11.0-darwin-arm64.cdx.json
```

Das Modul `analytics` bindet `total-recall` über eine `replace`-Direktive auf das Verzeichnis darüber ein (`replace github.com/seletz/total-recall => ../`). cyclonedx-gomod führt so ein Modul als Komponente `../` ohne Version und Hash; `tools/sbom` entfernt sie, weil es Quellcode desselben Commits wie die Hauptkomponente ist. DuckDB und seine Erweiterungen sind keine Go-Module und stehen deshalb nicht in der SBOM; Version und Commits stehen in `analytics/duckdb/duckdb.lock` und `extensions.cmake` des getaggten Commits, und `total-recall-analytics version` zeigt sie.

**Neue DuckDB-Version:** Renovate fasst `github.com/duckdb/duckdb-go/v2` und die Bindings zu einem Pull Request zusammen. Darin müssen `analytics/duckdb/duckdb.lock` (Version und Commit aus `duckdb-release.json` der Bindings) und der Commit von `sqlite_scanner` in `extensions.cmake` (aus `.github/config/extensions/sqlite_scanner.cmake` von DuckDB) nachgezogen werden; bis dahin schlägt `TestLinkedDuckDBMatchesLock` fehl.

## Werkzeuge des Release-Laufs

Die Werkzeuge, die ein Release bauen, sind auf feste Versionen gepinnt, damit Release, signierter Snapshot und CI reproduzierbar dasselbe tun, und ihr Download wird geprüft.

| Werkzeug | Version | Festgelegt in | Prüfung des Downloads |
|---|---|---|---|
| goreleaser | 2.20.3 | `mise.toml` (`[tools]`), in den Workflows `version: v2.20.3` | Prüfsumme und Sigstore-Signatur mit cosign |
| cosign | Standard von `sigstore/cosign-installer@v4.1.2` (3.0.6) | Workflows | SHA-256 aus der Action selbst |
| cyclonedx-gomod | 1.12.0 | `mise.toml` (Task `release:snapshot`), in den Workflows `go install …@v1.12.0` | Go-Checksummendatenbank (`go install`) |
| quill | 0.7.1 | `signed-snapshot.yml` (`go install …@v0.7.1`); goreleaser signiert mit quill als eingebauter Bibliothek | Go-Checksummendatenbank (`go install`) |

Maßgeblich ist `mise.toml`: `goreleaser = "2.20.3"` unter `[tools]` und der cyclonedx-gomod-Pin am Task `release:snapshot`. `mise run tools:check` (Skript `scripts/tool-versions-check.sh`) prüft, dass jeder `goreleaser-action`-Schritt in `.github/workflows/` dieselbe Version pinnt, jedes `go install` von cyclonedx-gomod denselben Tag nennt und jeder Workflow mit goreleaser cosign zuvor installiert; die CI führt den Check bei jedem Pull Request aus. Eine neue goreleaser-Version heißt also: `mise.toml` und die `version:`-Zeilen aller `goreleaser-action`-Schritte (derzeit neun) ändern, sonst schlägt der Check fehl. Vorher lokal `goreleaser check` mit der neuen Version laufen lassen und bei Änderungen am Signieren einen [signierten Snapshot](#signatur-ohne-release-testen) bauen.

### Signatur des goreleaser-Downloads

`goreleaser/goreleaser-action` lädt das goreleaser-Archiv von GitHub und vergleicht es mit `checksums.txt` desselben Releases. Diese Checksummen-Datei ist von goreleasers Release-Workflow mit Sigstore signiert (`checksums.txt.sigstore.json`), die Action prüft die Signatur aber nur, wenn `cosign` im `PATH` liegt; sonst steht im Log `cosign not found in PATH, skipping signature verification`, und das Werkzeug, das unsere Binaries baut, signiert und notarisiert, wäre selbst nicht kryptografisch verifiziert. Deshalb läuft vor jedem goreleaser-Schritt `sigstore/cosign-installer`, gepinnt auf v4.1.2; die Action installiert die in ihr hinterlegte cosign-Version und prüft deren SHA-256 gegen eine Liste in der Action selbst.

Mit cosign ruft die Action (Quelltext `src/goreleaser.ts`, `verifyCosignSignature`) auf:

```sh
cosign verify-blob \
  --certificate-identity https://github.com/goreleaser/goreleaser/.github/workflows/release.yml@refs/tags/v2.20.3 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --bundle checksums.txt.sigstore.json checksums.txt
```

Die Identität bindet die Signatur an den Release-Workflow von goreleaser für genau den gepinnten Tag. Schlägt die Prüfung fehl, endet `cosign` mit Exit-Code ungleich null, und die Action bricht ab, weil sie das Kommando über `exec.exec` aus dem GitHub-Actions-Toolkit ohne `ignoreReturnCode` aufruft; der Lauf bleibt also ohne goreleaser stehen. Nur ein fehlender Download des Bundles wird als Warnung durchgereicht und fällt auf die reine Prüfsummenprüfung zurück. Im Log eines erfolgreichen Laufs stehen nacheinander:

```
Checksum verified for goreleaser_Linux_x86_64.tar.gz
Verifying checksums.txt signature with cosign (identity: https://github.com/goreleaser/goreleaser/.github/workflows/release.yml@refs/tags/v2.20.3)
Verified OK
cosign signature verified
```

Lokal installiert mise goreleaser über seine aqua-Registry in derselben Version 2.20.3, sodass `mise run release:snapshot` und `goreleaser check` dasselbe Werkzeug nutzen wie der Release-Lauf.

## Release durchführen

1. **Doku prüfen:** Die Doku muss zum Release passen, ein externer Nutzer liest sie. Alle Seiten, die der Meilenstein berührt (Referenz, How-tos, Tutorial, `internal/skill/SKILL.md`), gegen den Release-Build lesen: jedes dokumentierte Beispiel gegen das Demo-Archiv (`mise run build`, `mise run demo:db`) ausführen, Ausgaben und Flags müssen stimmen. Dann `mise run docs:screenshots` und `mise run analytics:screenshots` (alle Aufnahmen neu gerendert, die des Analyse-Tools gegen den Demo-Pool; geänderte Bilder und Goldens mit committen, `mise run docs:screenshots:check` und die Tests in `analytics/` müssen bestehen) und `mise run docs:build` (strict). Jedes Feature des Meilensteins steht in **zwei Teilen** in der Doku: (1) CLI-Nutzung mit Befehl, Optionen und einem Beispiel mit echter Ausgabe; (2) die Bedienung in der Terminal-UI: wo man es findet, wie man es mit Maus und Tasten bedient, mit Screenshots aus `internal/screenshot/frames.go` (ein `Shot` je Bedienschritt und Zustand, gerendert gegen das Demo-Archiv; Text allein genügt nicht). Fehlt ein Teil, ist die Doku unvollständig. Gibt es in der TUI kein Gegenstück (rein maschinenlesbares JSON), steht in der Doku, wie man dasselbe in der TUI sieht, sonst nennt die PR die Lücke. Das geht vor der Änderungs- und Release-PR.
2. Abschnitt `## <tag>` in [Änderungen](90-aenderungen.md) anlegen oder den Zusatz „(unveröffentlicht)“ entfernen; `scripts/release.sh` taggt sonst nicht, und der Workflow bricht ohne Abschnitt ab. Den Abschnitt liest `scripts/release-notes.sh`, das relative Links und Anker der Seite auf die veröffentlichte Doku umschreibt; `mise run release:notes:check` testet das Skript gegen einen synthetischen Changelog, die CI mit `go test`.
3. `mise run sbom:check` lokal: baut den Snapshot und prüft die SBOMs so, wie es die CI tut; `mise run tools:check` prüft die [Werkzeug-Pins](#werkzeuge-des-release-laufs).
4. `mise run release`: wählt die Versionsnummer nach den Regeln der [Versionierung](60-versionierung.md) (ein Bruch an der stabilen Schnittstelle ist Major, ein neues Schema Minor), taggt und pusht den Tag; der Workflow baut, signiert, notarisiert, erzeugt SBOMs und Prüfsummen, legt das GitHub-Release an und aktualisiert den Cask.
5. Nach dem Lauf: das darwin-Archiv laden und die [Signatur prüfen](#signatur-prufen); `brew upgrade --cask total-recall` auf einem Mac und `total-recall --version`, ohne Gatekeeper-Dialog.

## Abhängigkeiten aktualisieren (Renovate)

[Renovate](https://docs.renovatebot.com/) hält Go-Module, GitHub Actions und die Werkzeuge in `mise.toml` aktuell und öffnet dafür Pull Requests gegen `develop`. Er läuft selbst gehostet im Workflow `renovate.yml`; die Regeln stehen in `renovate.json5`.

Die Zeile `go` in `go.mod` bestimmt die Go-Version, mit der Release und CI bauen (`setup-go` liest sie). Renovate hebt sie mit jedem neuen Go-Release an, damit Sicherheitsfixes ins Release kommen; `mise.toml` führt dieselbe Version und kommt im selben PR (Gruppe *go*).

- **Takt:** alle 8 Stunden (cron `17 */8 * * *`), dazu von Hand über *Actions → Renovate → Run workflow*. Zwei Läufe überschneiden sich nie (`concurrency: renovate`). Es gibt keine Zeitfenster; Sicherheits-Updates (GitHub-Advisories und OSV) warten nie und zählen nicht gegen die Limits.
- **Regeln:** höchstens 2 neue PRs pro Stunde und 5 offene gleichzeitig. Die Charm-Module (`charm.land/*`, `github.com/charmbracelet/*`) kommen in einem gemeinsamen PR. Major-Updates öffnet Renovate erst, wenn sie im Dependency-Dashboard (einem Issue im Repository) angehakt sind. Commits heißen `chore(deps): …`, die PRs tragen das Label `dependencies`.
- **Trockenlauf:** Beim manuellen Start `dry_run` setzen (und bei Bedarf `log_level` auf `debug`). Renovate protokolliert dann, was er täte, und legt keine Branches oder PRs an.
- **Secret `RENOVATE_TOKEN`:** ein fein granulares Personal Access Token, das als Repository-Secret `RENOVATE_TOKEN` gespeichert ist, mit Lese- und Schreibrecht auf *Contents*, *Pull requests*, *Issues* und *Workflows*. Mit dem `GITHUB_TOKEN` ginge es nicht: PRs, die damit entstehen, lösen keine weiteren Workflows aus (die CI würde auf den Update-PRs nie laufen), und er darf keine Dateien unter `.github/workflows` ändern. Läuft das Token ab, schlägt der Workflow fehl; dann ein neues Token anlegen und das Secret ersetzen.
- **Lokal prüfen:** `mise x npm:renovate@44.239.1 -- renovate-config-validator renovate.json5` prüft die Konfiguration.
