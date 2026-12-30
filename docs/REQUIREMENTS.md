# Anforderungen und Bestandsaufnahme

Die Quellreferenz war eine lokale TypeScript/Expo-Anwendung. Analysiert wurden README, docs, App-Konfiguration, Datenmodelle, Stammdaten, Berichts-Fabrik, Speicherlogik, Screens, Formulare, Komponenten, Farbschema und PDF-Templates. Die Original-PDF-Dateien aus `Austausch_GF_FT` sind nicht Teil des sichtbaren Git-Projekts; deswegen dienen die vorhandenen implementierten Formulare und PDF-Vorlagen als Referenz.

| Referenz in `feuerwehr-app/src` | Umsetzung |
| --- | --- |
| `app/index.tsx`, `theme.ts` | Roter Logo-Kopf, drei Berichtskarten, Stammdaten-Hinweis, letzte fünf Berichte |
| `app/berichte.tsx`, `ReportCard.tsx`, `ActionMenu.tsx` | Suche nach Titel/Ort/Datum, Filter Typ/Status, Datumssortierung, Bearbeiten/Teilen/Duplizieren/Löschen |
| `app/bericht/[id].tsx`, `ui.tsx` | Aufklappbare Abschnitte, Pflichteingaben mit Übersteuerung, automatische Sicherung, Statuswechsel |
| `forms/EinsatzForm.tsx` | Alle Hauptfelder, vier Einsatzarten; Haftungsschein nur THL Freiw.; vier Berichtstexte; Fahrzeuge, 18 Geräte, fünf Wasserpositionen, vier Rettungspositionen, Beteiligte, Brandumfang, Anwesenheit, sonstige Stellen, interner Vermerk |
| `forms/SicherheitswacheForm.tsx` | 30 Checklistenpunkte in vier Gruppen, Hinweise zum Schadensereignis, Veranstaltung/Zeiten, fünf initiale und dynamische Posten, eingesetzte Mittel, Schutzvorhang, neun Vorkommnisse, Kontrolle, drei Signaturen |
| `forms/UebungForm.tsx` | Thema, Datum, Beginn/Ende, dynamische Leiter, Beschreibung, Themen, UVV |
| `AttendanceList.tsx`, `DateTimeField.tsx` | Namenssuche, aktive/Jugend/ehemalige, Mehrfachauswahl, Datumskalender, 24h-Zeitauswahl, Heute/Jetzt/Leeren |
| `SignatureField.tsx` | Zeichenfläche mit Finger/Maus, SVG-Pfade, Löschen, neu unterschreiben |
| `PhotoSection.tsx`, `LocationButton.tsx` | JPEG-Fotos mit Bildunterschrift, 1600 px, native mobile Fotoaufnahme/Galerie und Koordinaten; Geräteprüfung offen |
| `model/factory.ts`, `types.ts` | Vorbelegungen, Pflichtfelder, Titel, Status, bekannte JSON-Struktur, Dateinamen |
| `storage/files.ts`, `store.tsx` | JSON-Berichte, Einstellungen und Fotos separat, Duplikat mit Kopie der Fotos und ohne Unterschriften |
| `pdf/html.ts`, `templates.ts`, `export.ts` | Go-PDF-Erzeugung mit A4, Logo, farbigen Abschnittsüberschriften, Tabellen, Signaturen, Bildern und Übungsfußzeile |

## Fachliche Entscheidungen

- `zEN Bericht` und `MP-Feuer` bleiben entsprechend der Referenz Textfelder.
- Alarmplan und Übungsplanung bleiben außerhalb des Umfangs.
- Der Status „fertig“ kann trotz fehlender Angaben nach expliziter Bestätigung gesetzt werden. Beim Duplizieren entsteht ein neuer Entwurf.
- Keine zwangsweise Online-Adressauflösung der GPS-Koordinaten. Dies vermeidet die Übermittlung des Einsatzortes an einen externen Geocoding-Dienst. Koordinaten werden offline erfasst; Adressen können von Hand ergänzt werden.
- Lokale Datensätze bleiben durch die neue App-ID von der installierten Expo-App getrennt.

## Noch offen

- Geräteprüfung sämtlicher iOS-/Android-Schnittstellen, insbesondere Kamera, Galerie, GPS, Touch, Teilen und Drucken.
- Galerie derzeit Einzelbildauswahl. Mehrfachauswahl, exakte Abschnitts-Zustandshinweise und native Desktop-Kamera/GPS sind noch nicht gleichwertig.
- PDF-Abgleich mit einem vollständigen anonymisierten Originalexport und Feinschliff der Layouts auf echten Smartphones und Tablets.
- Die WebView-Implementierung bündelt Eingaben für 250 ms und speichert asynchron. Die PDF- und Speicherlogik des bisherigen Go-Projekts bleiben bestehen.
