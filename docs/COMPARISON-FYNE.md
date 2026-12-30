# Messbarer Vergleich (22.12.2026)

Referenzwerte: vom Auftraggeber angegebene Messung der Expo-App. Go-Messung am selben Intel-Mac unter Go 1.25.5 und Xcode/iOS SDK 26.5. Die Messmethoden unterscheiden sich teilweise; insbesondere ein iOS-Mach-O ist kein fertig signiertes iOS-Bundle.

| Messgröße | TypeScript/Expo | Go/Fyne |
| --- | ---: | ---: |
| Eigener Anwendungsquellcode (ohne Tests) | ca. 3.850 Zeilen | 2.529 Go-Zeilen + 183 Objective-C-/Java-Zeilen = 2.712 Zeilen |
| Eigene Hauptsprachdateien | 26 TypeScript-Dateien | 12 Go-Dateien + 3 native Quelldateien |
| Direkte Anforderungen | 22 npm-Abhängigkeiten inkl. Dev | 3 Go-Module |
| Transitiver Umfang | 581 npm-Lockfile-Pakete | 17 externe tatsächlich für iOS verwendete Go-Module inkl. direkte, 113 externe Go-Packages |
| Kompilierte iOS-Pakete | nicht vergleichbar | 321 Go-Packages inkl. Standardbibliothek und Anwendung |
| CocoaPods-Einträge | 190 | 0 |
| node_modules | 677 MiB | nicht benötigt |
| CocoaPods-Verzeichnis | 687 MiB | nicht benötigt |
| iOS-Release-Build-Dauer | 328,7 s inkl. nativer Paketierung | 41,38 s kalter Cache für ARM64-Linkbuild (vor letztem PDF-Layout-Feinschliff); 3,44 s inkrementeller finaler Build |
| iOS-Release-App | 53 MiB | 22,15 MiB Mach-O, ohne App-Bundle/Signierung; nicht direkt vergleichbar |
| macOS Release-Apppaket | nicht gemessen | ca. 25 MiB, enthaltenes Programm 24,69 MiB |
| Buildwarnungen iOS | nicht gezählt, zahlreiche laut Referenzlog | 71 Warnungszeilen beim ARM64-Build; 70 Warnungen in Fyne-Quellen, 1 Linkerwarnung zur doppelten Einbindung `-lobjc` |
| Buildwarnungen macOS | nicht gemessen | 1 Linkerwarnung zur doppelten Einbindung `-lobjc` |
| Zielplattformen | Android / iOS | gemeinsame Go-Codebasis für iOS, Android, macOS, Windows, Linux; Android/Windows/Linux noch nicht gebaut |

## Messmethode und Einschränkungen

- Zeilenzählung: `wc -l` für eigene `.go` ohne `*_test.go` sowie `.m` und `.java`. Buildskripte, Konfigurationen, Bilder, Dokumentation und Drittanbieter-Ressourcen sind ausgeschlossen.
- Module und Packages: `go list -deps` mit GOOS=ios/GOARCH=arm64, eindeutige externe Modulpfade ohne Hauptmodul. Das ist keine Zählung des gesamten Go-Modulcache; npm-Lockfile und Go-Packages sind nicht gleichartig.
- Build-Dauer: `/usr/bin/time -p`, reales Zeitintervall für `go build -ldflags='-s -w'`, neuer Go-Compiler-Cache, Abhängigkeiten bereits lokal. Der 41,38-s-Build lief parallel zum macOS-Build. Eine erste separate kalte ARM64-Messung ergab 30,85 s vor späteren Codeänderungen. Die inkrementelle Zeit umfasst keine Paketierung. Die Expo-Referenz enthält die native Release-Paketierung, daher keine belastbare prozentuale Gesamtzeit-Ersparnis ableiten.
- Dateigröße: Bytes/1.048.576, keine IPA-Kompression. Die iOS-Paketgröße bleibt offen. Der Mac-Build ist zusätzlich als Bundle gepackt.
- Warnungen gezählt durch `grep -c 'warning:'` im Buildlog; nach Kategorien: Fyne/OpenGLES und GLKit deprecations, Fyne/UIKit deprecations, Fyne interne Objective-C const-Qualifizierung sowie doppelte `-lobjc`-Verlinkung. Eigene Objective-C-Availability- und Linkfehler wurden im eigenen Code behoben. Die verbleibenden Warnungen wurden weder unterdrückt noch als behoben ausgegeben.
- Tests und `go vet` für die macOS-Codebasis erfolgreich. Keine vollständige Verifikation des Android-/iOS-Geräteverhaltens. Fyne-UI im Software-Renderer bei 390 × 844 geprüft; keine physische mobile Ansicht vermessen.
- Personenbezogene Stammdaten in lokalem JSON. Eine exakte Klartextsuche nach allen damaligen Namen in beiden finalen ausführbaren Dateien ergab 0 Treffer. Dies ist ein ergänzender Test, kein umfassender Datenschutznachweis.

## Funktionaler Abgleich und Wartbarkeit

| Funktion | Stand Go |
| --- | --- |
| Alle drei Berichtstypen, Eingaben, Kataloge, Status, lokale Speicherung | umgesetzt; Kernlogik automatisiert getestet |
| Berichtsliste, Filter, Duplikat, Löschen, Stammdaten | umgesetzt; UI gerendert und persistente Kernlogik getestet |
| Signaturen und Fotos in PDF | umgesetzt; End-to-End-Abnahme auf Touch-Gerät ausstehend |
| Mobile Kamera, Galerie, GPS, Teilen, Drucken | native Adapter implementiert; iOS kompiliert, Android nicht gebaut, Geräteprüfung offen |
| Mehrfachauswahl Galerie / Online-Adressauflösung | Einzelbildauswahl; Geocoding bewusst ausgelassen (Datenschutz) |
| Native Desktop-Kamera/GPS | nicht umgesetzt; Dateiimport und manuelle Ortsangabe vorhanden |
| Optik | Logo, Original-Icons, Farben, Startseitenaufbau und Abschnitte nachgebildet; exakte Parität nicht erreicht |
| PDF | lokal, unabhängig von HTML/Browser; Tabellenlayout angenähert; Unicode außerhalb WinAnsi noch Einschränkung |

Die reduzierte direkte Abhängigkeitszahl und der Wegfall von CocoaPods/Node.js reduzieren die Build-Komplexität. Die Plattformadapter und der selbst implementierte PDF-Renderer sind dafür zusätzlicher eigener Wartungsaufwand. Das iOS-Grafikbackend von Fyne ist ein technisches Risiko. Die finale Entscheidung für einen produktiven Einsatz sollte nach Geräteabnahme und einem vollständigen Vergleich der Formulare/PDFs erfolgen.
