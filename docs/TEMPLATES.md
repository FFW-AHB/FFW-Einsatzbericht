# Berichtsvorlagen (`.ffwt`)

Berichtsvorlagen sind lokale ZIP-Bundles mit der Endung `.ffwt`. Ein Bundle kann mehrere logisch unabhängige Vorlagen und mehrere Versionen enthalten. Die App führt keinen Code aus Vorlagen aus und benötigt für Import, Formular oder PDF keine Netzwerkverbindung.

## Verwaltung

Unter **Stammdaten → Vorlagen → Vorlagen verwalten** können Vorlagen importiert, pro Version aktiviert oder deaktiviert, sortiert und entfernt werden. Die drei mitgelieferten Core-Vorlagen **Einsatzbericht**, **Sicherheitswache** und **Übungsdokumentation** sind zunächst aktiv. Sie können deaktiviert, aber nicht gelöscht werden.

Mehrere Versionen derselben importierten Vorlage dürfen gleichzeitig installiert und aktiv sein. Historische Core-Versionen bleiben für bestehende Berichte verfügbar, sind aber nicht für neue Berichte aktivierbar. Die Startseite zeigt Name und Version getrennt und verwendet die gespeicherte Reihenfolge. Ein erneuter Import installiert aus einem Bundle nur fehlende Versionen; bereits identische Versionen bleiben unverändert. Dieselbe ID und Version mit anderem Digest wird als Konflikt abgelehnt.

Jeder Bericht speichert Vorlagen-ID, semantische Version, SHA-256-Digest und einen Namens-Snapshot. Beim Löschen einer importierten Version bleiben referenzierende Berichte in der Liste, sind aber als **Template fehlt** weder zu öffnen noch als PDF auszugeben. Nur die exakte Neuinstallation von ID, Version und Digest stellt sie wieder her. Die Löschbestätigung nennt deshalb die Anzahl betroffener Berichte.

## Bundle-Aufbau

```text
manifest.json
templates/neutral/
  schema.json
  form.html
  form.css
  validation.json
  pdf.json
  presentation.json  # optional, Darstellung der Vorlage
  mapping.json       # optional
  translations/de.json # optional, Zeichenfolgenkatalog
  assets/wappen.png    # optional, lokales PNG/JPEG
```

`manifest.json` verwendet `formatVersion: 1` und eine `templates`-Liste. Jeder Eintrag enthält:

- `id`: stabile, reverse-DNS-artige ID, zum Beispiel `org.example.neutral`
- `version`: strikte semantische Version, zum Beispiel `1.2.0` oder `2.0.0-beta.1`
- `name`, optional `description`
- `path`: relatives Verzeichnis dieser Vorlage im Bundle
- `digest`: `sha256:` plus Digest der sortierten Inhaltsdateien

Der Digest wird über jede Datei als `name + NUL + byte-length + NUL + bytes + NUL` in lexikografischer Dateireihenfolge berechnet. `schema.json` definiert Seiten, Gruppen, Grid/Flex/Stack-Layout, Felder, Defaults und Standardconstraints. Unterstützt werden Text, Mehrzeilentext, Zahl, Stepper, Datum, Uhrzeit, Checkbox, Auswahl, Liste, Mehrfachauswahl, Stammdaten-Personen/-Fahrzeuge, strukturierte Repeater, Unterschrift und die App-Fotoverwaltung. Repeater deklarieren ihre Zeilenspalten mit `rowFields`; `required` gilt auch pro Zeilenfeld, `minRows` setzt die nicht unterschreitbare Mindestzeilenzahl und `addLabel` setzt eine konkrete Hinzufügen-Beschriftung. Die optionalen Feldangaben `helpers` und `action` akzeptieren ausschließlich die dokumentierte, fest in der App implementierte Helfer-/Aktionsauswahl (zum Beispiel Anwesenheitsauswahl, Checklistenfortschritt oder Standort-Einfügen) und führen niemals Vorlagencode aus. `heading` fügt eine deklarative Zwischenüberschrift ein. Feld- und Gruppenbedingungen verwenden dieselben geprüften Datenpfade. `form.html` ist die maßgebliche Reihenfolge und Verschachtelung; jede Seite, Gruppe und Feldbindung muss genau einmal vorkommen. Die App parst die Datei inert, baut nur freigegebene Knoten neu auf und ersetzt `data-bind` durch App-Widgets. `validation.json` enthält deklarative Quervergleiche, Bedingung, Schweregrad und Auslösezeitpunkt; Warnungen werden angezeigt, blockieren aber nicht den Abschluss. `pdf.json` ordnet dieselben Datenpfade deterministischen PDF-Blöcken zu. PDF-Werte können mit `format` unter anderem als Datum, Uhrzeit, Dauer, bereinigte Liste, Kommaliste, Ja/Nein oder Anzahl ausgegeben und über `paths`, `separator`, `prefix` und `suffix` zusammengesetzt werden. `subtitle` unterstützt dieselben Werte; `footerDatePath` und `footerStand` ergänzen Berichtsdatum und Stand-Zeitpunkt. `mapping.json` ist ausschließlich für deklarativ berechnete Werte vorgesehen.

Die neutrale, fiktive Beispieldatei [`examples/neutral-templates.ffwt`](../examples/neutral-templates.ffwt) enthält zwei Vorlagen, darunter Seiten, Gruppen, Grid/Flex, Regexvalidierung und PDF-Mapping.

Optionale Übersetzungskataloge werden nach Locale erhalten und über `data-i18n="schluessel"` auf freigegebenen HTML-Knoten verwendet. Lokale PNG-/JPEG-Assets bleiben digestgebunden im installierten Template: `<img data-asset="wappen.png" .../>` rendert sie ausschließlich als intern erzeugte Data-URL; `pdf.json` kann mit `logoAsset: "wappen.png"` dasselbe Asset als PDF-Kopfzeichen wählen. Direkte `src`- oder externe Ressourcenangaben bleiben verboten.

Jede Vorlage kann in der optionalen, digestgebundenen `presentation.json` ihr eigenes Icon auswählen:

```json
{"iconAsset":"template-icon.png"}
```

`iconAsset` verweist auf eine vorhandene PNG- oder JPEG-Datei unter `assets/`. Das Icon wird auf der Startseite, in den Berichtslisten und oben links im geöffneten Formular angezeigt. Fehlt `presentation.json` oder `iconAsset`, verwendet die App weiterhin das eingebaute Symbol des Core-Typs beziehungsweise ein generisches Vorlagensymbol. Empfohlen wird ein quadratisches Bild mit transparentem Hintergrund; es gelten dieselben geprüften Bild- und Größenlimits wie für alle anderen Template-Assets.

## Sicherheitsgrenzen

Beim Import gelten feste Grenzen für Archivgröße, Eintragszahl, Einzeldateien, entpackte Gesamtgröße und Kompressionsverhältnis. Absolute Pfade, `..`, Backslashes, doppelte Einträge, Symlinks und andere nicht reguläre Einträge werden abgelehnt. Manifest, JSON-Schemata, alle GUI-/PDF-/Mapping-Bindungen, semantische Version und Digest werden vor einer Installation vollständig geprüft.

Nicht erlaubt sind insbesondere JavaScript, WebAssembly, Event-Handler, Form-Aktionen, externe oder Data-URLs, `@import`, CSS-`url()`, `expression()`, eingebettete Objekte und nicht freigegebene HTML-Elemente oder Attribute. HTML muss wohlgeformt und vollständig geschlossen sein. CSS wird nach dem Entfernen und Prüfen von Kommentaren als enger Deklarationssatz validiert: erlaubt sind ungefährliche Layout-/Typografieeigenschaften wie Grid, Flex, Gap, Reihenfolge und Breiten; `:host`, `::slotted`, Ressourcenregeln sowie `position`, `z-index`, Insets (`top`, `right`, `bottom`, `left`) und `transform` werden auch in kommentierten oder durch Leerraum verschleierten Schreibweisen abgelehnt. Vorlagen-CSS liegt zusätzlich zusammen mit dem App-Basisstil in einem Shadow DOM. Reguläre Ausdrücke müssen in der gemeinsamen Browser-/Go-Teilmenge liegen; Inline-Flags, Lookarounds, Rückreferenzen und possessive Quantifizierer sind unzulässig. Browser und Backend wenden Volltreffer-Semantik an. Die bestehende CSP bleibt unverändert; es gibt keine externen Runtime-Abhängigkeiten.

## PDF

Der Fotos-Block verwendet bei aktuellen Standardvorlagen und importierten Vorlagen ein größeres, seitenbreites Layout für Fotos mit zugehöriger Bildunterschrift. Das gilt auch beim erneuten Export vorhandener Berichte aus importierten Vorlagen. Die mitgelieferten historischen Standardvorlagen (1.0.0) behalten das bisherige Fotolayout.

Die Go-PDF-Engine unterstützt für Vorlagen Kopf-/Fußzeilen, Abschnitte, Label-Wert-Zeilen mit variablen Spalten, Absätze, Tabellen und Repeater, Checklisten, Bedingungen, Signaturen, Fotos, Seitenumbrüche und seitenübergreifende Aufteilung. Wiederverwendbare deklarative Blöcke umfassen außerdem `itemTable` (nur belegte Zeilen), `numberedList`, `listSummary`, `checkboxSummary` sowie nummerierte Repeater mit optionalem Kennzeichnungs-Suffix. PDF-Elemente dürfen aus mehreren Pfaden zusammengesetzt werden; die freigegebenen Formate decken Datum, Zeit, Dauer/Zeitraum, Schutzvorhang-Zeitpunkte, Optionsbeschriftungen, Listen, Zählwerte und Kontrollkästchen ab. `when` und `whenAny` blenden Elemente beziehungsweise Blöcke datenabhängig ein. `keepTogether` fordert vor einem Block ausreichend Platz an. GUI und PDF verwenden dieselben stabilen Datenpfade; Mapping erzeugt nur berechnete Werte. Die vorhandene X.509-PDF-Verschlüsselung wird auch für importierte Vorlagen unverändert verwendet.

### Beginn und Ende

Die Core-Vorlagen ab `1.1.0` speichern das Startdatum unter `datum` und das Enddatum unter `endeDatum`. Bei der Sicherheitswache beziehen sich diese Felder auf den Wachdienst; die Veranstaltung verwendet `beginnVeranstaltungDatum` und `endeVeranstaltungDatum`. Die Uhrzeitfelder bleiben getrennt. Bestehende Berichte behalten ihre Vorlage und Daten.

PDF-Autoren können eines der Kalenderfelder mit `{"path":"datum","format":"date"}` oder `{"path":"endeDatum","format":"date"}` einzeln ausgeben. Für beide Datumswerte in einer Zeile kann `mapping.json` zum Beispiel `{"computed":{"pdf.datumsbereich":{"op":"dateRange","paths":["datum","endeDatum"]}}}` definieren; `pdf.json` bindet dann `{"label":"Datum","path":"pdf.datumsbereich"}`. `dateRange` zeigt bei gleichem Start- und Enddatum das Datum nur einmal. Sind beide Daten vorhanden und unterschiedlich, trennt sie ` - `; ist nur eines eingetragen, erscheint nur dieses. `dateTime` kombiniert ein Datums- und ein Uhrzeitfeld, sobald beide gültig ausgefüllt sind; `dateTimeDuration` erwartet Startdatum, Startzeit, Enddatum und Endzeit und berechnet die Dauer auch über Mitternacht hinweg.

`validation.json` kann die Reihenfolge mit `kind: "dateTimeOrder"` und `op: ">="` prüfen. `leftDate` und `left` verweisen auf Enddatum und Endzeit, `rightDate` und `right` auf Startdatum und Startzeit. `message` enthält die Erklärung für das Endzeitfeld. Bei unterschiedlichen gültigen Daten entscheidet zuerst das Datum; am selben Tag werden beide gültigen Uhrzeiten verglichen.
