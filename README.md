# Feuerwehr Berichte

Lokale Feuerwehr-Dokumentation in Go mit nativer WebView und einer gemeinsamen HTML/CSS/JavaScript-Oberfläche.

## iPhone und iPad

```bash
open FFW-Einsatzbericht.xcodeproj
```

Eigenes Apple-Entwicklerteam in `native/ios/Signing.local.xcconfig` konfigurieren (siehe iOS-Build-Anleitung). Zielgerät auswählen und mit `⌘R` bauen und installieren. Die neutrale Bundle-ID und der neue lokale Datenordner halten vorhandene Installationen und Daten unverändert.

## macOS

```bash
go run .
```

Alternativ das App-Bundle bauen und öffnen:

```bash
./tools/build-macos.sh
open "dist/macos/Feuerwehr Berichte.app"
```

Für einen privaten Test mit eigenen lokalen Stammdaten (`local-data/` wird nicht veröffentlicht):

```bash
FFW_DATA_DIR="$PWD/local-data" go run .
```

## Build Online

GitHub Actions kann die App für sechs Zielplattformen kompilieren. Der Workflow ist ausschließlich manuell startbar; ein Commit, Push oder Tag löst keinen Build aus.

1. `.github/workflows/build.yml` muss im Standardbranch des GitHub-Repositorys liegen.
2. Auf GitHub **Actions → Build Feuerwehr Berichte → Run workflow** öffnen.
3. Unter **Branch** den gewünschten Quellcode-Stand wählen.
4. Unter **Zielplattform** (`platform`) `all` oder eine einzelne Plattform auswählen.
5. Mit **Run workflow** starten. Die ausgewählten Builds laufen unabhängig voneinander.
6. Nach erfolgreichem Lauf unter **Artifacts** das gewünschte ZIP-Paket herunterladen und entpacken. Die Artifacts bleiben 14 Tage verfügbar.

| Auswahl | Ziel | Artifact-Inhalt |
| --- | --- | --- |
| `all` | Alle sechs Plattformen | Sechs einzelne Pakete |
| `ios` | iOS/iPadOS ARM64 | `.tar.gz` mit unsignierter `.app` |
| `android` | Android ARM64 | Unsignierte `.apk` |
| `macos-intel` | macOS Intel AMD64 | `.tar.gz` mit Ad-hoc-signierter `.app` |
| `macos-arm` | macOS Apple Silicon ARM64 | `.tar.gz` mit Ad-hoc-signierter `.app` |
| `windows` | Windows AMD64 | `.exe` |
| `linux-amd64` | Linux AMD64 | `.tar.gz` mit Binary, PNG und Desktop-Datei |

Die heruntergeladenen iOS- und Android-Builds müssen vor der Installation lokal signiert werden. Private Signaturschlüssel werden nicht auf GitHub hochgeladen. Die Anleitungen stehen unter [iOS-Installation](docs/INSTALL-ONLINE-IOS.md) und [Android-Installation](docs/INSTALL-ONLINE-ANDROID.md). Alle lokalen Build-Verfahren bleiben verfügbar.

Der Workflow ist vorbereitet, aber auf GitHub noch nicht ausgeführt. Die Geräteabnahme steht aus. [GitHub: Workflow manuell starten](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).

## Funktionen

Einsatzbericht, Sicherheitswache, Übungsdokumentation, versionsgenau verwaltete lokale `.ffwt`-Berichtsvorlagen, Stammdaten mit konfigurierbarem Feuerwehrnamen und Feuerwehrwappen, Berichtsliste und Suche, lokale automatische Speicherung, Entwürfe, Duplikate, Löschen, Canvas-Unterschriften, Fotoimport, native mobile Foto/GPS-Adapter und Go-PDF-Erzeugung mit Teilen/Drucken. Die drei Core-Vorlagen sind mitgeliefert und zunächst aktiv; zusätzliche offline geprüfte Vorlagen können mehrere Formulare pro Bundle enthalten. Das konfigurierte Feuerwehrwappen und der Feuerwehrname erscheinen auf der Startseite und in erzeugten PDFs; ohne Konfiguration bleiben „Feuerwehr“ und das mitgelieferte Standardwappen. Optional verschlüsselt die App geteilte PDFs nativ für ein öffentliches X.509-Empfängerzertifikat. Der private Schlüssel verbleibt beim Empfänger. Die vorhandenen JSON-Datenformate bleiben erhalten. Es gibt keine automatische Serverübertragung. Geräte- und Plattformprüfungen siehe [Vergleich](docs/COMPARISON.md).

## Dokumentation

- [Berichtsvorlagen und `.ffwt`-Format](docs/TEMPLATES.md)
- [Anforderungen](docs/REQUIREMENTS.md)
- [Architektur](docs/ARCHITECTURE.md)
- [Entwicklung](docs/DEVELOPMENT.md)
- [Datenschutz](docs/DATA-PRIVACY.md)
- [iOS-Build](docs/BUILD-LOCAL-IOS.md)
- [Android-Build](docs/BUILD-LOCAL-ANDROID.md)
- [Desktop-Builds](docs/BUILD-DESKTOP.md)
- [iOS: GitHub-Build lokal signieren und installieren](docs/INSTALL-ONLINE-IOS.md)
- [Android: GitHub-Build lokal signieren und installieren](docs/INSTALL-ONLINE-ANDROID.md)
- [GitHub-Workflow und Übergabe](docs/GITHUB.md)
- [Vergleich und Prüfstatus](docs/COMPARISON.md)

Die frühere Fyne-Version ist nicht Teil dieses Projekts. Historische Messwerte stehen in [COMPARISON-FYNE.md](docs/COMPARISON-FYNE.md). Projektlizenz: [MIT](LICENSE). Drittanbieterhinweise: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Stammdaten und eigene Anpassungen

Bei der ersten Verwendung sind Ort, Ersteller, Mannschaft und Fahrzeugliste leer. Die Daten lassen sich unter Stammdaten eingeben oder aus einer JSON-Datei importieren. Beim Import werden nur vorhandene Schlüssel übernommen; nicht enthaltene Bereiche bleiben unverändert. Ein vorhandener leerer Wert oder eine leere Liste leert den jeweiligen Bereich bewusst.

Die [Beispiel-JSON](examples/settings.example.json) enthält einen fiktiven Feuerwehrnamen und ein kompaktes Beispielwappen. In der extern gehandhabten JSON-Datei steht das Bild vollständig als Base64 im Schlüssel `feuerwehrwappen`; alternativ akzeptiert der Import eine PNG-/JPEG-Data-URL. Damit bleibt die übertragbare Konfiguration einschließlich Bild eine einzige Datei. Intern prüft und normalisiert die App das Bild und speichert es aus Gründen der Plattformkompatibilität als lokale `feuerwehrwappen.png`. Base64 vergrößert die komprimierten Bilddaten um etwa ein Drittel. Private Daten gehören nicht in das Repository.

Unter **Stammdaten → PDF-Sicherheit** lassen sich Empfängerverschlüsselung und digitale PDF-Signatur unabhängig ein- und ausschalten. Beide sind standardmäßig eingeschaltet. Schloss und Stift in der Kopfzeile zeigen, ob die jeweilige Funktion aktiviert und einsatzbereit ist. Ein Tipp auf das Symbol erklärt den Status.

- **PDF-Verschlüsselung:** Das öffentliche Empfängerzertifikat kann im PEM-Format als `pdfZertifikat` in der Stammdaten-JSON stehen. Fehlt der Schlüssel, bleibt das Zertifikat unverändert; `""` oder `null` entfernt es. Die App akzeptiert RSA ab 2048 Bit mit `keyEncipherment`, wenn eine Key-Usage angegeben ist. Ein zeitlich ungültiges, technisch nutzbares Zertifikat verschlüsselt nach Bestätigung weiterhin. Der Empfänger benötigt seinen eigenen privaten Schlüssel und einen Reader mit `Adobe.PubSec`-Unterstützung.
- **PDF-Signatur:** Beim ersten Start verwendet die App **Mein Name**, fragt ihn bei Bedarf ab und erzeugt lokal ein selbstsigniertes Signaturzertifikat. Ein PKCS#12-Import (`.p12` oder `.pfx`) kann es ersetzen. Zum Gerätewechsel dient ein passwortgeschütztes `.p12`-Backup. Weitergegeben wird zur Prüfung nur das öffentliche PEM-Zertifikat; der Empfänger kann dessen SHA-256-Fingerabdruck über einen unabhängigen Kanal abgleichen. Ein selbstsigniertes Zertifikat bestätigt den eingetragenen Namen nicht durch eine externe Stelle. Zur Prüfung die empfangene Originaldatei verwenden, nicht eine neu gespeicherte oder gedruckte Kopie.

Schlägt eine eingeschaltete Funktion fehl, zeigt die App vor der Freigabe den tatsächlichen Schutz an. **Trotzdem teilen** erhält die jeweils funktionierende Schutzart; **Abbrechen** bricht nur den aktuellen Teilvorgang ab. Eine absichtlich ausgeschaltete Funktion löst bei einem neuen Teilvorgang keine Warnung aus. Auch bei einem verschlüsselten PDF bleibt der Name im öffentlichen Signaturzertifikat lesbar. **Vorschau / Drucken** bleibt unverschlüsselt und unsigniert.

Die Grafiken liegen in [`img/`](img/README.md). Der [GitHub-Vorbereitungsstand](docs/TODO.md), [Übergabehinweise](docs/GITHUB.md) und [offene Plattformabnahmen](docs/PLATFORM-VALIDATION.md) werden separat dokumentiert.
