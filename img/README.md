# Grafiken

`FFW-Einsatzbericht-Schild.svg` ist die Vektorvorlage. Die zugehörige PNG-Datei (1254 × 1254 Pixel, transparent) wird für das Logo in der Benutzeroberfläche und in PDF-Berichten verwendet und dient als Quelle für die Plattform-Icons.

Nach einer Änderung des Motivs SVG und PNG gemeinsam aktualisieren und im Projektverzeichnis ausführen:

```bash
go run ./tools/appicons
```

Das Werkzeug erzeugt aus derselben PNG-Quelle:

| Datei | Verwendung | Auflösung |
| --- | --- | --- |
| `AppIcon-iOS.png` | iOS, schieferblauer Hintergrund ohne Alphakanal; iOS formt die Ecken | 1024 × 1024 |
| `AppIcon-Android.png` | Android, transparenter Rand; das Schild passt auch in eine kreisrunde Launcher-Maske | 192 × 192 |
| `AppIcon-Linux.png` | Linux-Menüeintrag, transparent | 256 × 256 |
| `AppIcon-Windows.ico` | Windows-Programmressource, transparent | 16, 24, 32, 48, 64, 128, 256 px |

Der iOS-Build skaliert das RGB-PNG in die im `Info.plist` referenzierten App-Icon-Dateien im Bundle; er verwendet keinen Asset-Katalog. Der macOS-Build erzeugt aus der zentralen PNG-Datei die ICNS-Datei im App-Bundle. Unter Linux setzt der GTK-Host das Fenster-Icon aus der bereits eingebetteten PNG-Originaldatei; der Desktop-Build liefert PNG und Desktop-Datei zur Installation mit. Unter Windows kompiliert `windres` die ICO-Datei als Ressourcenobjekt und der Go-Build bindet es in die EXE ein. Siehe [Desktop-Build](../docs/BUILD-DESKTOP.md).

Die SVG-Funktionssymbole unter `icons/` bleiben separat; die Lizenz- und Urheberhinweise befinden sich im selben Verzeichnis. Siehe auch [Drittanbieterhinweise](../THIRD_PARTY_NOTICES.md).
