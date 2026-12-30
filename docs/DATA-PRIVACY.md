# Datenschutz und Datenhaltung

Die Anwendung besitzt keine Anmeldung, keine Telemetrie und kein externes Backend. Berichte werden lokal verarbeitet. Die Android-Konfiguration fordert keine Internet-Berechtigung; für iOS ist die lokale GPS-Abfrage vorgesehen. Es wird keine automatische Reverse-Geocoding-Anfrage an externe Dienste gestellt. Betriebssystemdienste, manuell ausgewählte Freigabeziele und Druckdienste sind außerhalb der Kontrolle der Anwendung.

## Dateien

Der lokale Datenordner `ffw-einsatzbericht` enthält:

- `settings.json`: aktuelle Stammdaten (Feuerwehrname, Ersteller, Standard-Ort, aktive Mannschaft, Jugend, Fahrzeuge und optionales öffentliches PDF-Empfängerzertifikat).
- `settings-defaults.json`: lokal importierte Ausgangsliste zum Zurücksetzen.
- `feuerwehrwappen.png`: optional ausgewähltes oder aus einer monolithischen Import-JSON übernommenes Feuerwehrwappen; ohne diese Datei wird das mitgelieferte Standardwappen verwendet.
- `reports/<id>.json`: Bericht, mit denselben JSON-Schlüsseln und Typ-/Statuswerten der Expo-App.
- `photos/<id>.jpg`: JPEG-Fotodateien, nur relativ im Bericht referenziert.
- `export/<bericht-id>/`: PDF-Ausgaben, einschließlich privater Freigabe-Zwischendateien. Unverschlüsselte Exporte, Vorschauen und Druckausgaben enthalten dieselben vertraulichen Angaben wie Berichte.
- Die digitale PDF-Signatur verwendet eine getrennte lokale Identität mit privatem Schlüssel. Der Schlüssel ist nicht Teil der Stammdaten-JSON. Nur der ausdrücklich angeforderte, passwortgeschützte PKCS#12-Export enthält eine Kopie des privaten Schlüssels; der öffentliche PEM-Export enthält sie nicht. Die [plattformabhängige Schlüsselablage](../internal/pdfidentity/README.md) nutzt keinen hardwaregebundenen Schlüsselspeicher.

Die Dateien werden mit privaten Dateiberechtigungen angelegt. Eine separate Datenbankverschlüsselung oder eine vollständige Datenschutzprüfung ist nicht umgesetzt. Auf mobilen Plattformen kommt der Betriebssystem-Sandbox-Schutz hinzu. Android `allowBackup=false`; auf iOS versucht die App, den Datenordner vom Backup auszuschließen und meldet einen Fehler, falls dies nicht gelingt. Prüfungen auf Geräten stehen aus. Desktop-Systembackups sind gesondert zu konfigurieren.

## Migration

Private Stammdaten können in `local-data/` abgelegt werden. Dieses Verzeichnis ist über `.gitignore` ausgeschlossen und nicht Teil des veröffentlichten Projekts. Keine privaten Daten dürfen mit `go:embed` eingebunden werden. Eine Vorlage mit ausschließlich fiktivem Feuerwehrnamen und Beispielwappen liegt unter `examples/settings.example.json`.

Einmalig über Stammdaten → Datenverwaltung → JSON importieren. Nur vorhandene Schlüssel werden importiert und als lokal wiederherstellbarer Standard hinterlegt; nicht enthaltene Bereiche bleiben unverändert. Vorhandene leere Werte oder Listen leeren den jeweiligen Bereich bewusst. Der optionale Schlüssel `feuerwehrName` setzt den Namen. Der optionale Schlüssel `feuerwehrwappen` akzeptiert kompakte PNG-Base64-Daten oder eine PNG-/JPEG-Data-URL; eine leere Zeichenfolge oder `null` stellt das Standardwappen wieder her. Fehlt der Schlüssel, bleibt das vorhandene Wappen unverändert. `pdfZertifikat` akzeptiert ein öffentliches X.509-Zertifikat als PEM-Zeichenfolge; `""` oder `null` entfernt es, ein fehlender Schlüssel bewahrt es. Die extern gehandhabte JSON bleibt damit einschließlich Bild und Zertifikat eine einzige Datei. Das Zertifikat enthält keinen privaten Schlüssel. Intern prüft und normalisiert die App das Bild und speichert es als lokale `feuerwehrwappen.png`, damit die Ablage auf den unterstützten Betriebssystemen kompatibel bleibt. Base64 vergrößert die komprimierten Bilddaten um etwa ein Drittel. Als Entwicklungsalternative `FFW_DATA_DIR` auf einen privaten Ordner setzen. Für eine vorhandene Expo-Ablage auf Desktop die Verzeichnisse `reports/`, `photos/` und `settings.json` in einen separaten Arbeitsordner kopieren und mit `FFW_DATA_DIR` öffnen. Vorher sichern und stichprobenartig prüfen. Auf Mobilgeräten ist eine manuelle Übertragung zwischen den getrennten App-Sandboxes erforderlich; ein vollständiger Import-Assistent für eine bestehende Berichtsablage ist noch nicht implementiert.

Geteilte Dokumente sind eine bewusste Datenweitergabe. Verschlüsselung und Signatur sind standardmäßig an und unabhängig abschaltbar. Falls eine eingeschaltete Schutzart ausfällt, wird vor der Freigabe gewarnt; die andere bleibt nach Möglichkeit erhalten. Ist ein zeitlich ungültiges Empfängerzertifikat technisch noch nutzbar, verschlüsselt die App nach Bestätigung weiterhin. Der private Entschlüsselungsschlüssel verbleibt ausschließlich beim Empfänger. Nicht jeder PDF-Reader unterstützt `Adobe.PubSec`. Die App versendet selbst keine Berichte. Native Android-Bridge-Zwischendateien bleiben bis zur Verwendung bzw. Bereinigung im privaten App-Verzeichnis und werden nur beim expliziten Share-/Kamera-Aufruf über zeitlich vom OS gewährte URI-Zugriffsrechte freigegeben.

Auch bei verschlüsselten und signierten PDFs bleibt das eingebettete **öffentliche Signaturzertifikat** lesbar. Das betrifft insbesondere den darin eingetragenen Namen; der Berichtstext bleibt verschlüsselt.

## WebView

Der Renderer lädt nur die eingebetteten HTML/CSS/JS-Ressourcen. Keine externen Fonts, Skripte oder Dienste, kein lokaler HTTP-Server, keine WebView-Netzwerkkommunikation. Apple verwendet nichtpersistenten WebView-Speicher; die Berichte stammen ausschließlich aus der Go-Persistenz. Die JavaScript-Bridge gibt nur definierte Funktionen frei und die Eingaben werden im DOM als Text behandelt. Der Windows-Adapter ist noch nicht auf dem Zielsystem sicherheitsgetestet. Ein expliziter Server-Upload wurde nicht hinzugefügt.

## Datenpfade der neutralen App

| Plattform | Standardpfad |
| --- | --- |
| iOS/iPadOS | `Documents/ffw-einsatzbericht` innerhalb der App-Sandbox |
| Android | `files/ffw-einsatzbericht` innerhalb der App-Sandbox |
| macOS | `~/Library/Preferences/ffw-einsatzbericht` |
| Linux | Benutzerkonfigurationsordner (`XDG_CONFIG_HOME` oder `~/.config`) / `ffw-einsatzbericht` |
| Windows | Benutzerkonfigurationsordner (`%APPDATA%`) / `ffw-einsatzbericht` |

Die neue Kennung und Pfade werden bewusst ohne automatische Migration eingeführt. Alte Datenordner werden nicht gelesen, verändert oder gelöscht. Für Desktop-Tests kann `FFW_DATA_DIR` einen separaten Ordner festlegen.
