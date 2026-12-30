# Lokaler iOS-/iPadOS-Build

## Voraussetzungen

macOS, Go 1.25.5, Xcode mit iOS SDK und Command Line Tools. Kein Fyne-CLI, Node.js oder Homebrew erforderlich. Für Geräteinstallation Apple Development-Zertifikat, gültiges Provisioning und registriertes Gerät. Die neutrale Bundle-ID lautet `de.feuerwehr.einsatzbericht.go`. Für eine Installation ist ein dazu passendes Provisioning erforderlich.

## Xcode

1. `open FFW-Einsatzbericht.xcodeproj` aus dem Projektstamm ausführen.
2. Das eigene Team in `native/ios/Signing.local.xcconfig` als `DEVELOPMENT_TEAM = TEAMID` eintragen. Das Projekt lädt diese ignorierte Datei optional. Automatische Signierung ist voreingestellt.
3. Entsperrtes iPhone oder iPad verbinden, Gerätevertrauen und Entwicklermodus bei Bedarf bestätigen.
4. Geräteziel auswählen, `⌘R` ausführen. Der Go-Build-Schritt kompiliert die WebView-App für ARM64, erzeugt die Icon-PNGs und Xcode signiert das Bundle. Für Debug bleiben Symbole erhalten; im Release werden sie entfernt.

Das gemeinsame Scheme `FFW-Einsatzbericht` erfasst vor dem Build auch Go-Version und Git-Stand. Xcode kann den Go-Schritt überspringen, wenn Quellcode, eingebettete Ressourcen und Build-Eingaben unverändert sind und alle Ausgaben vorliegen. Verwende deshalb auch auf der Kommandozeile das Scheme (`-scheme`), nicht nur das Target (`-target`).

Die Deployment-Version ist iOS/iPadOS 15 oder neuer. Das Target verwendet `FFWWebSceneDelegate` und WKWebView; der frühere Fyne-Patch wird nicht mehr angewendet. Physische Geräte sind konfiguriert, Simulator-Builds noch nicht. Die neue App speichert unter `Documents/ffw-einsatzbericht` in ihrer eigenen Sandbox. Bisherige App-Installationen und deren Daten werden nicht geändert.

## Kommandozeile

```bash
export FFW_IOS_CERTIFICATE='Apple Development: NAME (TEAMID)'
export FFW_IOS_PROFILE='NAME DES PROVISIONING PROFILES'
./tools/build-ios.sh
```

Das Skript verwendet das gleiche Xcode-Target in Release-Konfiguration und legt das signierte Bundle unter `dist/ios/FFW-Einsatzbericht.app` ab. Der Debug-Gerätebuild ohne Signierung ist verifiziert; Signatur und Ausführung der WebView-Version auf einem physischen Gerät stehen zur Abnahme aus.

Referenzen: [Apple: Run auf einem Gerät](https://developer.apple.com/documentation/Xcode/running-your-app-on-simulated-or-physical-devices), [WKWebView](https://developer.apple.com/documentation/webkit/wkwebview).

Alternativ `./tools/build-ios.sh --unsigned` für einen unsignierten Gerätebuild unter `dist/ios-unsigned/FFW-Einsatzbericht.app` verwenden. Die lokale Nachsignierung eines bereits kompilierten Bundles ist in [INSTALL-ONLINE-IOS.md](INSTALL-ONLINE-IOS.md) beschrieben.

## Name auf dem Home-Bildschirm

Der [Anzeigename für den Home-Bildschirm (`CFBundleDisplayName`)](https://developer.apple.com/documentation/bundleresources/information-property-list/cfbundledisplayname) lautet `Feuerwehr-Berichte`. Das Buildskript prüft ihn und den unveränderten `CFBundleName` im fertigen Bundle. Ob der Anzeigename vollständig sichtbar ist, entscheidet iOS.
