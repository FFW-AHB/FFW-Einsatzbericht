# Lokale PDF-Signaturidentität

Die App speichert das Signaturzertifikat, die optionale Zertifikatskette und den **exportierbaren privaten Schlüssel** getrennt von den Stammdaten. Der private Schlüssel wird lokal nicht mit einem zusätzlichen Passwort verschlüsselt, liegt nicht im OS-Schlüsselspeicher und ist nicht hardwaregebunden.

- **Android:** `no_backup/pdf-signing/identity.der` im privaten Datenverzeichnis der App, getrennt von `files/ffw-einsatzbericht`. Android schließt `no_backup` von den automatischen App-Datensicherungen aus.
- **iOS:** `Documents/ffw-einsatzbericht/pdf-signing/identity.der` im App-Container. Die App markiert und prüft das Verzeichnis vor dem Schreiben als vom OS-Backup ausgeschlossen. Bei einem Fehler schreibt sie keine Schlüsseldatei.
- **Desktop:** `pdf-signing/identity.der` unter dem App-Datenverzeichnis. Auf Unix-Systemen verwendet die App `0700` für das Verzeichnis und `0600` für die Datei; unter Windows gelten die vom Benutzerprofil bzw. vom Zielverzeichnis übernommenen ACLs. Es gibt keine automatische Desktop-Backupausschlussregel und keinen zusätzlichen Schutz vor Administratoren oder Prozessen mit Zugriff auf das Benutzerkonto. Ein abweichendes Datenverzeichnis muss der Benutzer selbst entsprechend schützen.

Die PKCS#12-Sicherung (`.p12` oder `.pfx`) enthält den privaten Schlüssel. Verwenden Sie für die Sicherung ein starkes, eigenes Passwort und verwahren Sie es getrennt von der Datei. Das Passwort wird nicht gespeichert. Ein Export des öffentlichen PEM-Zertifikats enthält keinen Schlüssel.

Der Import prüft die zeitliche Gültigkeit, das zusammengehörige Schlüsselpaar und die Verwendbarkeit zum Signieren. Er stellt keine Vertrauenswürdigkeit einer Zertifizierungsstelle fest. Eine abgelaufene Identität kann zur Anzeige, zum Export des öffentlichen Zertifikats oder zur Sicherung gelesen, aber nicht mehr zum Signieren verwendet oder neu importiert werden. Änderungen am persönlichen Namen ändern kein bestehendes Zertifikat.
