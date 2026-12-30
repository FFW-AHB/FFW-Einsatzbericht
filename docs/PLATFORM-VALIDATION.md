# Plattformabnahme nach der GitHub-Vorbereitung

Diese Tests erfordern gültige Signaturen, SDKs und/oder die jeweiligen Zielsysteme. Sie gehören nicht zur Bereinigung und Veröffentlichung des Quellcodes. Kein ungeprüfter Plattform-Build wird als bestanden ausgewiesen.

| Plattform | Implementierung | Build-/Abnahmestatus |
| --- | --- | --- |
| macOS Intel | ICNS im App-Bundle | Build und Ad-hoc-Signatur erfolgreich; UI-Geräteprüfung offen |
| iOS/iPadOS | Gerätetarget und PNG-Icons | ARM64-Debug- und Release-Build ohne Signierung sowie TAR-Verpackung lokal erfolgreich; gültige Apple-Signaturidentität in der aktuellen Umgebung nicht verfügbar |
| Android | Native WebView und Launcher-PNG | SDK/NDK fehlen; Build und Geräteprüfung offen |
| Windows | Mehrgrößen-ICO und Ressourcencompiler im Build | ICO-Format automatisiert geprüft; Windows-Build und Darstellung offen |
| Linux | GTK-Fenster-Icon und Desktop-Launcher | PNG geprüft; GTK/WebKitGTK-Build und Darstellung offen |

## Abnahmeliste

- [ ] iOS: eigenes Entwicklerteam/Entwicklungszertifikat und Provisioning für die neue Bundle-ID konfigurieren, signieren und auf einem iPhone/iPad installieren; Icon, Kamera, GPS, Signatur und PDF-Funktionen prüfen.
- [ ] Android: SDK/NDK und Keystore bereitstellen, APK bauen/installieren; Icon und native Funktionen prüfen.
- [ ] Windows: mit passender MinGW-Toolchain und `windres` bauen; EXE-Icon, WebView und PDF-Ausgabe prüfen.
- [ ] Linux: mit GTK3/WebKitGTK 4.1 bauen; Fenster-Icon und Desktop-Launcher installieren/prüfen; PDF-Ausgabe prüfen.
- [ ] macOS: Fenster öffnen und Oberfläche/PDF visuell prüfen.

Build-Anleitungen: [iOS](BUILD-LOCAL-IOS.md), [Android](BUILD-LOCAL-ANDROID.md), [Desktop](BUILD-DESKTOP.md).

Der manuelle Online-Workflow ist vorbereitet. YAML, Plattform-Auswahl und der lokale iOS-Artefaktbuild wurden geprüft; die Ausführung auf GitHub und Nachsignierung am Gerät stehen noch aus. Installationsanleitungen: [iOS](INSTALL-ONLINE-IOS.md), [Android](INSTALL-ONLINE-ANDROID.md).
