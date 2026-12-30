# Desktop-Builds

## macOS

Go und Xcode/Command Line Tools. Keine zusätzlichen Frameworks oder Homebrew-Pakete. Der native Host verwendet Cocoa und WKWebView. Das lokale Bundle verwendet eine Ad-hoc-Signatur (für Distribution sind ggf. Apple-Signierung und Notarisierung erforderlich).

```bash
./tools/build-macos.sh
open "dist/macos/Feuerwehr Berichte.app"
```

`go run .` funktioniert ebenfalls. Intel-Mac-Binary und App-Bundle sind gebaut; GUI-Ausführung ist in der eingeschränkten Testerumgebung nicht verifiziert.

## Linux

Go, C-Compiler, `pkg-config`, GTK 3 und WebKitGTK 4.1 Entwicklungsbibliotheken. Unter Debian/Ubuntu sind dies typischerweise `build-essential`, `pkg-config`, `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`.

```bash
./tools/build-desktop.sh
```

Ergebnis: `dist/desktop/FFW-Einsatzbericht` sowie `ffw-einsatzbericht.desktop` und `ffw-einsatzbericht.png`. Es wird eine lokale GTK/WebKitGTK-Session benötigt. Der GTK-Host setzt das Fenster-Icon aus der eingebetteten PNG-Datei. Der Build ist auf dem Intel-Mac nicht verifiziert.

Optional nur für den eigenen Linux-Benutzer installieren (der Ordner `~/.local/bin` muss im PATH der Desktop-Sitzung liegen):

```bash
install -Dm755 dist/desktop/FFW-Einsatzbericht "$HOME/.local/bin/FFW-Einsatzbericht"
install -Dm644 dist/desktop/ffw-einsatzbericht.png "$HOME/.local/share/icons/hicolor/256x256/apps/ffw-einsatzbericht.png"
install -Dm644 dist/desktop/ffw-einsatzbericht.desktop "$HOME/.local/share/applications/ffw-einsatzbericht.desktop"
```

## Windows

Go, C/C++-Compiler mit CGO und passendes MinGW-`windres` (amd64 oder 386; optional über `WINDRES` setzen), [WebView2 Runtime](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution). In einer Bash-Umgebung (z. B. Git Bash, mit Compiler im PATH):

```bash
./tools/build-desktop.sh
```

Das Skript integriert `img/AppIcon-Windows.ico` über ein temporäres Windows-Ressourcenobjekt in die EXE. Es verwendet die in `go.desktop.mod` gepinnte Bibliothek `webview_go` und prüft sie mit `go.desktop.sum`. Die App wurde für Windows/amd64 mit MinGW cross-kompiliert; ein Laufzeittest mit WebView2 steht aus.

Auf Desktop-Plattformen können Fotos über Dateiauswahl importiert und Orte manuell angegeben werden. Native Webcam-/GPS-Adapter wie auf den Mobilgeräten sind nicht umgesetzt. PDF-Teilen öffnet unter macOS, Windows und Linux eine native Dateispeicherung; **Vorschau / Drucken** öffnet die PDF-Standardanwendung.

## Fenstergröße zurücksetzen

Die Desktop-App merkt sich die zuletzt manuell eingestellte Fenstergröße, nicht die Fensterposition. Beim nächsten Start begrenzt sie die Größe auf den verfügbaren Bildschirmbereich. Die Einstellung liegt separat als `window-size.json` im App-Datenverzeichnis (bzw. im mit `FFW_DATA_DIR` gewählten Profil).

App zuerst schließen, damit eine noch offene Instanz keine neue Größe speichert. Danach mit `--reset-window-size` starten:

```bash
# Linux
./dist/desktop/FFW-Einsatzbericht --reset-window-size

# macOS-App-Bundle
open "dist/macos/Feuerwehr Berichte.app" --args --reset-window-size
```

```powershell
# Windows (PowerShell)
.\dist\desktop\FFW-Einsatzbericht.exe --reset-window-size
```

Der Start löscht nur die gespeicherte Fenstergröße und verwendet die an den verfügbaren Bildschirmbereich angepasste Standardgröße (bis zu 1000 × 850 logische Einheiten). Berichte, Stammdaten und Zertifikate bleiben unverändert. Unter iOS und Android gibt es diese Einstellung nicht.

Referenzen zur Icon-Integration: [Microsoft Win32 Icons](https://learn.microsoft.com/en-us/windows/win32/menurc/about-icons), [GdkPixbufLoader](https://docs.gtk.org/gdk-pixbuf/class.PixbufLoader.html), [GNU windres](https://sourceware.org/binutils/docs/binutils/windres.html).
