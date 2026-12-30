# Entwicklung und Qualitätssicherung

Go 1.25.5. HTML/CSS und JavaScript ohne Frontend-Build, Paketmanager oder Framework. Die Dateien in `frontend/` werden in die App eingebettet. Änderungen erfordern einen neuen Go-Build. Die native WebView-Implementierung verwendet auf Apple CGO und Xcode, auf Android die Java-/JNI-Bridge, auf Linux GTK/WebKitGTK und auf Windows die WebView2-Anbindung.

```bash
go test ./...
go vet ./...
go run .
```

Unter **Stammdaten → Build-Informationen** steht der Git-Commit (die ersten sieben Zeichen). Die Paket-Buildskripte zeigen zusätzlich einen lokal verfügbaren Git-Tag, wenn er genau auf diesen Commit zeigt; ältere Tags werden nicht angezeigt. Ein direkter `go build` oder `go run .` nutzt die Git-Metadaten des Go-Compilers und zeigt daher nur den Commit. Ohne Git-Metadaten meldet die App, dass keine Informationen verfügbar sind. Der Commit bezeichnet `HEAD` beim Build, nicht den Zustand uncommitteter Änderungen.

Die projektweiten Integrationstests liegen in [`tests/`](../tests/README.md); gezielt laufen sie mit `go test ./tests/...`. Paketinterne Tests bleiben beim jeweiligen Go-Paket. Die Tests prüfen den unveränderten Go-Kern sowie JSON-RPC, Stammdaten, Berichtserstellung, Speicherung, Duplikate, Löschen und tatsächliche PDF-Dateien aller drei Typen. Die UI benötigt eine funktionierende Session mit WebView. Optional auf macOS mit temporärem Datenordner:

```bash
FFW_DATA_DIR="$(mktemp -d)" FFW_WEB_SMOKE=1 go run .
```

Der Smoke-Test legt fiktive Entwürfe ausschließlich im angegebenen Testordner an und kontrolliert Startseite, Formularaufbau und Canvas. Nicht gegen den produktiven Datenordner ausführen. Die Ausführung in der eingeschränkten Entwicklungsumgebung war nicht möglich; die Geräteabnahme bleibt erforderlich.

Die alte Fyne-Oberfläche und ihre Buildhilfen wurden aus diesem Projekt entfernt. Verwende für Windows das separate `go.desktop.mod` wie in den Build-Dokumenten beschrieben.
