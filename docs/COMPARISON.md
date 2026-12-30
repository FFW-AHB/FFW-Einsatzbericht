# Vergleich TypeScript/Expo und Go/WebView (22.12.2026)

Messung auf dem Intel Mac Pro 2019 mit Go 1.25.5 und Xcode/iOS SDK 26.5. Die Original-App wurde ausschließlich gelesen; ihr vorhandener Release-Build und das zugehörige Xcode-Protokoll wurden ausgewertet. Für Go/WebView wurde ein neuer Release-Build erzeugt. Die historische Go/Fyne-Messung steht separat in [COMPARISON-FYNE.md](COMPARISON-FYNE.md).

| Messgröße | TypeScript/Expo | Go/WebView |
| --- | ---: | ---: |
| Eigener Anwendungsquellcode (physische Zeilen, ohne Tests) | 3.852 | 3.720 |
| Eigene Anwendungsquelldateien | 26 | 29 |
| Direkte Anforderungen, Laufzeit / Entwicklung | 22 npm / 2 npm | 1 Go / 0 separate Dev-Module (iOS) |
| Abhängigkeiten im Lockfile bzw. Modulgraph ohne Hauptmodul | 581 npm-Pakete | 2 Go-Module (iOS) |
| Externe für iOS tatsächlich importierte Go-Module / Packages | nicht anwendbar | 1 / 2 |
| CocoaPods-Einträge inkl. Subspecs | 190 | 0 |
| `node_modules` | 676,4 MiB | nicht benötigt |
| CocoaPods-Verzeichnis | 686,0 MiB | nicht benötigt |
| iOS-Release-App-Bundle | 52,28 MiB, signiert | 3,12 MiB, unsigniert |
| iOS-Release-Mach-O (Dateigröße) | 13,65 MiB | 3,00 MiB |
| iOS-Release-Build-Dauer | 328,70 s (historisch) | 11,12 s (neuer Go-Cache, ohne Signierung) |
| Erneuter iOS-Release-Build | nicht erneut gemessen | 3,83 s (warm) |
| Buildwarnungen laut Xcode-UI (Screenshot des Auftraggebers) | 230 | 4 vor Korrektur; siehe Nachmessung unten |
| Historische Buildwarnungen im Rohprotokoll | 934 `warning:`-Marker, davon 808 mit Zeilen-/Spaltenposition | 4 `warning:`-Zeilen vor Korrektur |
| macOS Release-Appbundle | kein entsprechender Build gemessen | 3,93 MiB |
| iOS-UI | React Native | Apple WKWebView, HTML/CSS/JS |

## Messmethode

- Expo: `git ls-files` für eigene `.ts`, `.tsx`, `.js`, `.jsx`, `.css`, `.html`; 17 TSX mit 2.770 Zeilen und 9 TS mit 1.082 Zeilen. `feuerwehr-app/package.json`: 22 dependencies, 2 devDependencies; `package-lock.json`: 582 Einträge unter `packages` inklusive Root. `ios/Podfile.lock`: 190 oberste Listeneinträge im Abschnitt PODS. Der bisherige Referenzwert von 22 direkten Anforderungen umfasst tatsächlich nur die `dependencies`.
- Go: eigene Go-, C-, Objective-C-, Java-, HTML-, CSS- und JS-Quelldateien, ohne Tests, Buildwerkzeuge (`tools`), Dokumentation, Konfiguration, Drittanbieter-Icons und generierte Dateien. 17 Go-Dateien (1.978 Zeilen), 3 JS (962), 1 CSS (432), 1 HTML (1), 3 Java (134), 3 Objective-C (200), 1 C (13). Unterschiedliche Formatierung und zusätzliche Plattformadapter begrenzen die Aussagekraft der Zeilenzählung. Der eigentliche Go-Code allein wäre kein fairer Vergleich.
- `go list -mod=readonly -m all`: zwei externe Go-Module (`golang.org/x/image`, `golang.org/x/text`). `GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go list -mod=readonly -deps`: 122 Packages insgesamt einschließlich Anwendung und Standardbibliothek, davon zwei Packages aus `golang.org/x/image`; `x/text` steht im Modulgraph, wird aber für diesen Build nicht importiert. Windows benötigt laut `go.desktop.mod` ein zusätzliches Wrapper-Modul; noch nicht gebaut. npm-Pakete und Go-Module sind unterschiedliche Einheiten.
- Speicherplatz: `du -sk` / 1024 (MiB belegter Platz), Release-Executables: `stat` / 1.048.576 (MiB Dateigröße). Expo-App aus vorhandenen Xcode DerivedData im Release-Gerätebuild. Go-App aus temporären DerivedData unter `Build/Products/Release-iphoneos/FFW-Einsatzbericht.app`. In der Expo-App entfallen 30,36 MiB auf `Frameworks` und 3,28 MiB auf `main.jsbundle`. Die Go-App verwendet das vom Betriebssystem bereitgestellte WKWebView; dessen Systemdateien sind nicht Teil des App-Bundles. Der belegte Speicherplatz der Bundles ist keine komprimierte IPA-Größe oder RAM-Messung.
- Go-Build: `/usr/bin/time -p xcodebuild -project FFW-Einsatzbericht.xcodeproj -scheme FFW-Einsatzbericht -configuration Release -destination 'generic/platform=iOS' -derivedDataPath <neuer temporärer Ordner> CODE_SIGNING_ALLOWED=NO build`. Neuer temporärer `GOCACHE`, Module und System-SDKs bereits lokal. Zweiter Durchlauf mit denselben Ordnern. Expo-Dauer aus `LogStoreManifest.plist` des Xcode-Builds `27E964E4-0D90-4D40-939B-F3039611B5DF.xcactivitylog`, Differenz aus Start- und Stoppzeit: 328,70 s. Expo enthält Signierung, Go nicht; Cachezustand des alten Expo-Builds nicht gesichert. Der gemessene Zeitfaktor 29,6 ist ein Vergleich der konkreten Läufe, kein kontrollierter Benchmark.
- Warnungen: Expo-Aktivitätslog gzip-dekomprimiert, Anzahl der textuellen `warning:`-Marker und der Treffer `:[Zeile]:[Spalte]: warning:`. Wiederholungen und die Xcode-interne Serialisierung können Mehrfachzählungen verursachen. Go-Textlog: `grep -c 'warning:'`. Deshalb kein exakter Vergleich eindeutiger Warnungen. Go-Warnungen: veralteter Headermap-Stil, veraltete CoreLocation-API `authorizationStatus`, Null-Argument für `UIApplicationMain` und doppelte `-lobjc`-Angabe. Warnungen wurden bei dieser Messung nicht unterdrückt.

## Funktionalität und Plattformen

| Bereich | Expo-Referenz | Go/WebView |
| --- | --- | --- |
| Drei Berichtstypen, Formularfelder, Stammdaten, Berichtsverwaltung | vorhanden | implementiert; Go-Kern und RPC getestet |
| Offline-Datenhaltung | lokale Dateien | lokale JSON-Dateien, bisherige Go-Datenpfade erhalten |
| Unterschriften | React-Native-Komponente | Web Component mit Canvas, Touch-Gerätetest offen |
| Kamera / Galerie / GPS | Expo-Adapter | native mobile Adapter; Geräteabnahme offen, Galerie nur Einzelbild; keine automatische Adressauflösung |
| PDF | HTML-Templates und Expo Print | Go-PDF-Engine; alle drei Typen als PDF automatisiert erzeugt; exakte Layoutparität und Unicode außerhalb WinAnsi offen |
| Drucken / Teilen | Expo-Adapter | native mobile Aktionen und Desktop-Fallbacks; nicht auf allen Zielsystemen geprüft |
| Benutzerdefinierte Formulare | fest programmierte Formulare | HTML/CSS/JS getrennt; generischer Formulareditor noch nicht vorhanden |
| iOS/iPadOS | vorhanden | iOS-Build erfolgreich, Geräteabnahme offen |
| Android | vorgesehen | Adapter vorhanden, Build und Geräteabnahme offen |
| macOS | kein eigenständiger Desktop-Build gemessen | Intel-macOS-Build erfolgreich, grafische Ausführung nicht verifiziert |
| Windows/Linux | kein eigenständiger Desktop-Build gemessen | Adapter vorhanden, Builds und Abnahme offen |
| Datenschutz | lokale Daten, personenbezogene Stammdaten im ursprünglichen Quellcode | personenbezogene Stammdaten separat; kein verpflichtender Server und keine automatische externe Adressauflösung |

Die Go-Variante benötigt weniger externe Bibliotheken und keine npm-/CocoaPods-Verzeichnisse. Dafür müssen die eigenen nativen Plattformadapter und der Go-PDF-Renderer gewartet werden. Beide Ansätze verwenden einen großen vom System oder von der App bereitgestellten UI-Unterbau. Die Größenersparnis des Go-Bundles bedeutet nicht automatisch geringeren RAM-Verbrauch oder kürzere Eingabelatenz. Startzeit, RAM, CPU, Touch-/Scroll-/Signatur-Latenz und visuelle Übereinstimmung sind nicht gemessen. Keine funktionale Gleichwertigkeit auf allen fünf Plattformen behauptet. Für den produktiven Einsatz bleiben die Geräteabnahme und der PDF-Abgleich erforderlich.

## Build-Komplexität und ausgelieferter Programmcode

| Messgröße | Expo | Go/WebView |
| --- | ---: | ---: |
| Xcode-Ziele laut Target dependency graph | 125 | 1 |
| C/Objective-C/C++-Objektdatei-Ziele aus `CompileC` | 563 | keine separaten Xcode-`CompileC`-Tasks; native Kompilierung via CGO |
| Xcode `ScanDependencies` mit eindeutigen `.o`-Zielpfaden | 70 | 0 |
| Xcode `PrecompileModule` mit eindeutigen `.scan`-Pfaden | 506 | 0 |
| Go-Compiler-Aufrufe bei neuem Cache | nicht anwendbar | 121 |
| Go-Assembler-Aufrufe | nicht anwendbar | 70 |
| CGO-Aufrufe | nicht anwendbar | 6 |
| direkt im Go-Trace sichtbare Clang-Aufrufe | nicht anwendbar | 10 |
| Go-Linker-Aufrufe | nicht anwendbar | 1 |
| Eigene mitgelieferte dynamische Frameworks im iOS-Bundle | 17 | 0 |
| Direkte dynamische Referenzen der Hauptdatei (`otool -L`) | 70 (17 @rpath, 53 System/sonstige) | 9 (alle System) |
| Platzbedarf mitgelieferter Frameworks | 30,36 MiB | 0 MiB |
| JavaScript-Bundle bzw. eingebettete HTML/CSS/JS-Quelldateien | 3,28 MiB (`main.jsbundle`, belegter Platz) | 44.391 Bytes (43,35 KiB Quellressourcen, bereits in der Hauptdatei enthalten) |

Die Expo-Buildstatistik stammt aus dem Xcode-Aktivitätslog. `CompileC`-, `PrecompileModule`- und `ScanDependencies`-Zielpfade wurden dedupliziert, da derselbe Task mehrfach im Log steht. Die Target-Anzahl ist direkt aus `Target dependency graph (125 targets)` entnommen. Go: separater iOS-Release-Linkbuild mit `go build -mod=readonly -x -trimpath -ldflags='-s -w'` und frischem Go-Cache, System-SDK und Module lokal. Die genannten Aufrufe sind im Trace sichtbare direkte Werkzeugaufrufe und enthalten auch Standardbibliothek; es handelt sich nicht um die Gesamtzahl interner Prozesse. Xcode-Build-Ziele und Go-Compiler-Aufrufe sind nicht dieselbe Einheit.

Die mitgelieferten Expo-Frameworks enthalten u. a. React, Hermes, ExpoModulesCore, ExpoPrint und Bildbibliotheken. Bei Go ist die WebKit-Engine bereits Bestandteil von iOS. Auch bei Go werden Systemframeworks dynamisch verwendet; die Go-Laufzeit und weitere statisch verlinkte Bestandteile befinden sich in der Hauptdatei. `otool -L` zeigt die direkten Mach-O-Abhängigkeiten, nicht alle tatsächlich zur Laufzeit geladenen Bibliotheken einschließlich transitiver Abhängigkeiten oder WebKit-Hilfsprozesse. RAM, ausführbare Speicherseiten und tatsächlich geladene Bibliotheken wurden auf dem iPhone nicht gemessen.

Erneute Go-Tests und `go vet` nach der Bereinigung erfolgreich. Aus der Deduplizierung der Expo-Warnungen nach Basename, Zeile, Spalte und Meldung ergaben sich 344 unterschiedliche Kombinationen; dies ist keine von Xcode ausgewiesene eindeutige Gesamtzahl.

## Nachmessung: Warnungen und erste iPhone-Laufzeitwerte (22.12.2026)

Der Auftraggeber meldet anhand der Xcode-Oberfläche 230 Buildwarnungen bei Expo und 4 bei Go/WebView vor der Korrektur. Die vier Go-Warnungen wurden an ihrer Ursache behoben: `ALWAYS_SEARCH_USER_PATHS = NO` in Debug und Release; aktuelle CoreLocation-Instanz-API (Mindestziel iOS 15); gültiger Argumentvektor für `UIApplicationMain`; gemeinsame Apple-CGO-Bridge in `internal/platform`, sodass Go `-lobjc` nicht mehr separat aus zwei Packages einbindet. Keine Warning-Filter oder Unterdrückungsoptionen hinzugefügt.

| Prüfung nach Korrektur | Ergebnis | Warnungszeilen |
| --- | --- | ---: |
| iOS Debug, ohne Signierung | erfolgreich | 0 |
| iOS Release, ohne Signierung | erfolgreich | 0 |
| Intel-macOS-Build | erfolgreich | 0 |
| Go-Tests und go vet | erfolgreich | 0 |

Die Geräteausführung nach der Korrektur wurde noch nicht erneut abgenommen. Im eingeschränkten Build-Kontext erschienen separate CoreSimulator-Dienstmeldungen, die den erfolgreichen physischen Gerätebuild nicht beeinträchtigten und keine Compilerwarnungen sind. Die bewusst bei jedem Xcode-Build ausgeführte Go-Scriptphase bleibt erhalten.

Die vom Auftraggeber gezeigten Xcode-Snapshots vor der Korrektur: Expo CPU 0 %, RAM 58,8 MB, Energy Impact High; Go/WebView CPU 2 %, RAM 54,1 MB, Energy Impact Low. Beide Disk und Netzwerk 0 KB/s. Momentaufnahmen; kein quantitativer Akkuvergleich, WebKit-Hilfsprozesse möglicherweise nicht im angezeigten Hauptprozess enthalten.
