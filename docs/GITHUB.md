# GitHub-Übergabe

## Repository

Name: `FFW-Einsatzbericht`

Beschreibung: Lokale Feuerwehr-Dokumentation mit Go und nativer WebView. Einsatzberichte, Sicherheitswachen und Übungen offline erfassen und als PDF exportieren.

Vorgeschlagene Topics: `go`, `firefighter`, `fire-department`, `offline-first`, `webview`, `pdf`, `ios`, `android`, `cross-platform`.

## Welche Dateien gehören ins Repository?

| Pfad | Inhalt |
| --- | --- |
| `README.md`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, `.gitignore` | Übersicht, Projekt- und Drittanbieterlizenzen, Ausschlussregeln |
| `go*.mod`, `go*.sum`, `*.go` | Go-Abhängigkeiten, Einstieg, Tests, eingebettete Ressourcen |
| `frontend/`, `internal/` | Anwendungslogik und Oberfläche |
| `img/` | Endgültige Originalgrafiken, App-Icons, Funktionssymbole und Lizenzhinweise |
| `examples/`, `docs/` | Neutrale Konfiguration, Dokumentation und Prüfstatus |
| `native/`, `AndroidManifest.xml`, `FFW-Einsatzbericht.xcodeproj/` | Plattformintegration, öffentliche Xcode-Konfiguration und gemeinsame Scheme |
| `tools/` | Build-, Icon-, Signier- und Kopierwerkzeuge |
| `.github/workflows/build.yml`, `.gitattributes` | Manueller Build-Workflow und plattformübergreifende Dateiformate |

Nicht übernehmen: `local-data/`, `dist/`, `generated_images/`, Xcode-Benutzerdaten, lokale Signing-Konfiguration, Schlüssel und Zertifikate. Die Ausschlussregeln gelten auch für neue Dateien; vor dem Commit trotzdem jeden Pfad prüfen.

## Initiale Übernahme

1. Ein leeres Repository auf GitHub erstellen, ohne automatisch erzeugte README oder Lizenz. Lokal klonen.
2. In diesem Projekt die genaue Dateiliste anzeigen lassen (den Pfad dabei ersetzen):

```bash
./tools/copy-to-repo.sh /pfad/zum/geklonten/repository
```

3. Nach Prüfung der Dateiliste kopieren:

```bash
./tools/copy-to-repo.sh /pfad/zum/geklonten/repository --copy
```

Das Werkzeug verwendet Git-Ausschlussregeln und lehnt ein nicht leeres Ziel ab. Es erzeugt keinen Commit und führt keinen Netzwerkzugriff aus.

4. Im Ziel-Repository:

```bash
git status --short
git add .
git diff --cached --stat
git diff --cached --name-only
git commit -m "Initial import of FFW-Einsatzbericht"
git push -u origin HEAD
```

Vor `git commit` prüfen, dass keine private Konfiguration, tatsächlichen Stammdaten oder Dokumente enthalten sind. Erst danach veröffentlichen.

## GitHub Actions

Der Workflow [build.yml](../.github/workflows/build.yml) enthält ausschließlich `workflow_dispatch`. Die Auswahl erfolgt über **Actions → Build Feuerwehr Berichte → Run workflow** und `platform` (alle oder eine einzelne Zielplattform). Siehe [Build Online](../README.md#build-online). Die lokalen Builds bleiben unabhängig davon möglich. Der Workflow ist noch nicht auf GitHub ausgeführt.

iOS- und Android-Pakete werden ohne Signatur erzeugt und lokal signiert; es werden keine Code-Signing-Secrets benötigt. Keine privaten Signaturdaten oder realen Einsatzberichte als CI-Eingabe hinterlegen. Die Desktop-Pakete sind Testartefakte, keine notarisierten bzw. Windows-signierten Releases.

- [iOS-Installation](INSTALL-ONLINE-IOS.md)
- [Android-Installation](INSTALL-ONLINE-ANDROID.md)
