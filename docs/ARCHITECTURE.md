# Architektur

| Verzeichnis | Verantwortung |
| --- | --- |
| `main.go`, `main_android.go`, `resources.go` | Einstieg, Android-JNI, eingebettete HTML/CSS/JS-Ressourcen |
| `frontend/` | Startseite, Navigation, Konfiguration, Berichte, Formular-Widgets und Canvas-Unterschriften |
| `internal/webapp` | JSON-RPC, Berichtszugriffe, lokale Dateiaktionen, Vorlagenverwaltung und PDF-Export |
| `internal/reporttemplate` | Sichere `.ffwt`-Prüfung, Core-/Importvorlagen, Versionen, Aktivierung, Reihenfolge und deklarative Validierung |
| `internal/webhost` | Gemeinsame Host-Schnittstelle, Apple-Weiterleitung, WebKitGTK für Linux und WebView2 für Windows |
| `internal/model` | Berichtstypen, JSON-Felder, Kataloge, Präferenzen, Validierung und Dateinamen |
| `internal/store` | JSON-Persistenz, atomare Dateien, Fotos, Duplizieren, Löschen, Stammdaten-Import |
| `internal/certificate`, `internal/pdfidentity`, `internal/pdf` | X.509-Empfängerprüfung, lokale Signaturidentität und A4-PDF-Erzeugung mit unabhängig schaltbarer Empfängerverschlüsselung und digitaler PDF-Signatur |
| `internal/platform`, `native/android` | Native Aktionen, Apple-WKWebView-Bridge und Android-WebView-Host |
| `img/` | Logo und SVG-Icons mit zugehörigen Lizenzhinweisen |

Die HTML-Assets werden zur Compilezeit eingebettet und als lokales Dokument geladen. Kein HTTP-Listener, keine externen HTML-Ressourcen. Die Schnittstelle nimmt ein JSON-Objekt mit `id`, `method`, `params` entgegen und beantwortet es mit `id`, `result`, optional `error`. Nur erlaubte Methoden werden ausgeführt. Die Apple-Bridge akzeptiert Nachrichten des Hauptdokuments; die Android-Bridge lädt nur lokale Assets und sperrt Netzwerk und Navigation. Windows verwendet zusätzlich einen zufälligen Capability-Token. Die Linux-WebView sperrt externe Navigation.

Die Fachlogik und die Kataloge bleiben in Go. Einsatzbericht, Sicherheitswache und Übungsdokumentation sind vollständige, unveränderliche Core-Vorlagen mit Schema, `form.html`, Constraints und PDF-Blöcken. Neue und bestehende Core-Berichte verwenden denselben generischen Formular-, Validierungs- und PDF-Pfad wie importierte Vorlagen; `frontend/forms.js` wird nicht mehr in die Anwendung eingebettet. `form.html` ist die maßgebliche GUI-Struktur: Die App parst sie inert, baut ausschließlich freigegebene Elemente und Attribute mit `createElement`/`textContent` neu auf und ersetzt jede geprüfte `data-bind`-Position durch ein App-Widget. Das Formular läuft in einem Shadow DOM mit App-Basisstil und geprüftem Vorlagen-CSS. Die App führt weder Vorlagen-JavaScript noch fremde Ressourcen aus. Das eigene Element `ffw-signature` zeichnet mit Pointer Events inkrementell auf Canvas; beim Übernehmen werden kompatible SVG-Pfade, Breite, Höhe und Signaturdatum gespeichert.

Der JavaScript-Editor bündelt Eingaben für 250 ms, speichert über eine asynchrone, geordnete Queue und leert diese bei Navigation, Export und Wechsel in den Hintergrund. Bei einem abrupten Prozessabbruch vor dem nächsten Speichervorgang können zuletzt eingegebene Zeichen fehlen. Die Go-Persistenz verwendet weiterhin atomare Dateien mit `fsync`.

## Abhängigkeiten

Der gemeinsame Go-Build verwendet `golang.org/x/image` für die Bildskalierung; dessen Modulgraph enthält `golang.org/x/text`. Die nativen Apple-/Android-/Linux-Hosts verwenden System-SDKs. Windows benötigt die in `go.desktop.mod` separat festgelegte `webview_go`-Version. Fyne, der eigene OpenGL-Renderer und die frühere Fyne-iOS-Patchlogik wurden aus dem Projekt entfernt.

## PDF

Die Go-PDF-Erzeugung verwendet A4, Helvetica/Helvetica-Bold mit WinAnsi-Kodierung, Vektortext, Tabellen, rote Titelbalken, JPEG-Bilder und vektorisierte Signaturen. Die PDF-Engine ist nicht an die WebView gebunden. Beim geschützten Teilen erzeugt sie PDF 1.6 mit `Adobe.PubSec`, `adbe.pkcs7.s5`, CMS-RSA-Empfängerschutz und AESV2-Objektverschlüsselung. Der private Empfängerschlüssel ist nie Teil der Anwendung oder Konfiguration. Vorschau und Druck verwenden weiterhin die unverschlüsselte Darstellung im privaten App-Datenbereich. Andere Unicode-Schriften außerhalb der WinAnsi-Zeichentabelle können bislang nicht vollständig wiedergegeben werden. Layoutgleichheit mit den ursprünglichen Expo-PDFs ist weiterhin gesondert abzunehmen.

Die digitale Signatur ist von gezeichneten Unterschriften und der Empfängerverschlüsselung getrennt. Sie bindet die endgültigen PDF-Bytes, auch wenn sie verschlüsselt sind, mit einer eingebetteten CMS-Signatur. Die Signatur entsteht offline ohne externen Zeitstempel. Der Backend-Export erzeugt die Datei zuerst im Speicher und schaltet bei einem Fehler nur die betroffene Schutzart zurück. Eine Bestätigung gilt einmalig für den Bericht, den aktuellen Zertifikatsstatus, die angebotenen Schutzarten und Warnungen. Ändert sich der Schutz, muss der Nutzer erneut bestätigen, bevor die Datei an die native Freigabe geht. Dieselben Schlüssel dürfen nicht für beide Rollen konfiguriert werden, auch nicht unter verschiedenen Zertifikaten.

Referenzen: [Apple WKWebView](https://developer.apple.com/documentation/webkit/wkwebview), [Android WebView](https://developer.android.com/develop/ui/views/layout/webapps/load-local-content), [WebKitGTK](https://webkitgtk.org/), [webview_go](https://github.com/webview/webview_go).

`examples/` enthält ausschließlich neutrale Konfigurationsvorlagen, `tools/` die lokal ausgeführten Build- und Icon-Werkzeuge. `native/ios/Signing.xcconfig` lädt die private Team-Konfiguration optional. `local-data/`, `dist/` und `generated_images/` sind lokale, bewusst ausgeschlossene Verzeichnisse.
