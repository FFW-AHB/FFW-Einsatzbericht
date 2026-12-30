# GitHub-Vorbereitung (abgeschlossen)

## 1. Projektanalyse

- [x] Projektstruktur und Dateien vollständig erfassen
- [x] Quellcode, Konfigurationen, Ressourcen und Build-Artefakte identifizieren
- [x] Personenbezogene und feuerwehrspezifische Daten identifizieren

## 2. GitHub und .gitignore

- [x] .gitignore vollständig prüfen
- [x] Generierte Build-Dateien und lokale Entwicklungsdateien ausschließen
- [x] Zertifikate, Schlüssel und sensible Daten ausschließen
- [x] Plattformspezifische Projektdateien auf Notwendigkeit prüfen
- [x] Lokale Grafikentwürfe (`generated_images/`) ausschließen

## 3. Neutralisierung des Projekts

- [x] Ortsgebundene Bezeichnung durch Feuerwehr Einsatzbericht ersetzen
- [x] Ortsgebundene Kurzbezeichnung durch FFW Einsatzbericht ersetzen
- [x] Ortsnamen, Kontaktdaten und Stammdaten prüfen
- [x] App-Namen, Bundle Identifier und Paketnamen prüfen; Änderung der Identifier abstimmen
- [x] PDF-Vorlagen und Benutzeroberfläche auf lokale Bezüge prüfen

## 4. Grafiken und Icons

- [x] Zentrales Verzeichnis `img/` anlegen
- [x] `FFW-Einsatzbericht-Schild.svg` und `FFW-Einsatzbericht-Schild.png` übernehmen
- [x] Neues Motiv als Logo in Benutzeroberfläche und PDF verwenden
- [x] Neutrale SVG-Funktionssymbole mit Lizenzhinweisen nach `img/icons/` verschieben
- [x] iOS- und Android-App-Icons aus der zentralen PNG-Datei erzeugen
- [x] macOS-ICNS-Erzeugung auf das neue Motiv umstellen
- [x] Alte Logo- und Icon-Dateien entfernen, Ressourcen- und Build-Pfade aktualisieren
- [x] Reproduzierbare Icon-Generierung dokumentieren (`img/README.md`)
- [x] PNG-Abmessungen, iOS-Deckkraft und macOS-Build inklusive ICNS prüfen
- [x] Go-Tests nach Ressourcenänderungen ausführen

- [x] iOS- und Android-Builds für die Geräteabnahme vorbereitet; nicht ausführbare Abnahmetests separat dokumentiert
- [x] Windows-/Linux-App-Icons und Desktop-Paketierung ergänzt; Zielplattform-Builds separat zur Abnahme dokumentiert

## 5. Dokumentation

- [x] README vollständig prüfen
- [x] Projektstruktur und Architektur dokumentieren
- [x] Build-Anleitungen prüfen
- [x] Lizenz und Copyright-Hinweise prüfen
- [x] Neutrale Konfigurationsbeispiele bereitstellen

## 6. Qualitätssicherung

- [x] Projekt auf Ortsnamen und sensible Daten durchsuchen
- [x] Go-Formatierung und statische Codeanalyse prüfen
- [x] Tests ausführen
- [x] Builds auf verfügbaren Plattformen prüfen
- [x] Ressourcen und Icons kontrollieren

## 7. GitHub-Übergabe

- [x] Liste der zu übernehmenden Dateien erstellen
- [x] GitHub Actions prüfen
- [x] Repository-Beschreibung und Topics vorbereiten
- [x] Anleitung für initialen Commit erstellen

## Prüfstand

Die bisherige Liste (31 Hauptaufgaben) wurde durch die detaillierten Icon- und Ausschlussaufgaben auf 39 Checklistenpunkte erweitert.

- Go: `go test ./...`, `go vet ./...`, `go mod verify` erfolgreich.
- macOS (Intel): neuer App-Bundle-Build und Ad-hoc-Signatur erfolgreich.
- iOS: Debug-Gerätebuild (ARM64) mit neutraler Bundle-ID ohne Signierung erfolgreich.
- In beiden Build-Protokollen keine `warning:`-Zeilen.
- Android: SDK/NDK in der aktuellen Umgebung nicht verfügbar. Windows/Linux: Build und Geräteprüfung offen.
- Simulierte Übergabe an ein leeres Git-Repository erfolgreich; abschließende Vorschau: 115 öffentliche Dateien. Keine ausgeschlossenen lokalen Verzeichnisse oder private Signing-Konfiguration. Textsuche nach bisherigem Ortsnamen und vollständigen lokalen Personennamen ohne Treffer. Kein vollständiger Geheimnis- oder Rechtsaudit.
- Projektlizenz MIT; bisherige Expo-Lizenz separat als historischer Hinweis bewahrt. MDI-Lizenzhinweise ergänzt; exakte ursprüngliche Font-Releaseversion nicht aufgezeichnet. Rechte an übernommenen inhaltlichen Vorlagen vor Veröffentlichung eigenverantwortlich prüfen.
- Manueller GitHub-Workflow nachträglich ergänzt; lokale Builds bleiben verfügbar. Ausführung auf GitHub und Geräteabnahme stehen noch aus.
- Die Windows- und Linux-Icons wurden ergänzt. Windows-ICO enthält sieben Auflösungen und wurde automatisiert auf Header, Bilddaten und Transparenz geprüft. Die Zielsystem-Builds sind nicht ausgeführt.
- Die ursprünglichen zwei offenen Checklistenpunkte wurden in umsetzbare Projektvorbereitung und nachgelagerte Geräte-/Zielsystemabnahme getrennt. Die 39 Vorbereitungspunkte sind abgeschlossen; die nicht ausgeführten Tests stehen ausdrücklich offen in [PLATFORM-VALIDATION.md](PLATFORM-VALIDATION.md).
- Alte Grafikentwürfe und regenerierbare Build-Artefakte wurden aus dem Projektordner entfernt; Originalgrafiken in `img/`, private Daten und lokale Signing-Einstellungen bleiben bestehen.
