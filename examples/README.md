# Beispielstammdaten und öffentliches PDF-Testmaterial

> **NUR FÜR TESTS – NIEMALS FÜR ECHTE BERICHTE ODER PERSONENDATEN.** Der private Testschlüssel und das PKCS#12-Kennwort sind öffentlich. Jeder kann damit für dieses Zertifikat verschlüsselte Berichte lesen. Auch ein gültiges Zertifikat und ein geschlossenes Schloss bedeuten hier keinen Schutz.

| Datei | Inhalt und Verwendung |
| --- | --- |
| [`settings.example.json`](settings.example.json) | Fiktive Stammdaten mit drei anpassbaren Fahrzeugen, 20 Aktiven und fünf Jugendlichen. Enthält unter `pdfZertifikat` ausschließlich das öffentliche PEM-Zertifikat. Import in einer Testinstallation unter **Stammdaten → Datenverwaltung**. |
| [`public-test-pdf-cert.pem`](public-test-pdf-cert.pem) | Selbstsigniertes öffentliches X.509-Empfängerzertifikat (RSA, rund 20 Jahre gültig); kann auch separat für die PDF-Verschlüsselung hinterlegt werden. |
| [`public-test-pdf-key.pem`](public-test-pdf-key.pem) | Passender privater Testschlüssel (PEM/PKCS#8), absichtlich veröffentlicht. Nicht in die App importieren. |
| [`public-test-pdf.p12`](public-test-pdf.p12) | Zertifikat und privater Testschlüssel für einen PDF-Reader mit Zertifikatsunterstützung. Öffentlicher Alias: `public-test-fixture-never-real-data`; öffentliches Kennwort: `public-test-only`. |

Zum Ausprobieren die JSON in einer Testinstallation importieren, einen fiktiven Bericht **teilen** und das verschlüsselte PDF mit dem PKCS#12-Container im Reader öffnen. Die Vorschau und die Druckfunktion sind kein Verschlüsselungstest. Vor der Arbeit mit echten Daten dieses Zertifikat entfernen oder durch ein eigenes Zertifikat ersetzen, dessen privater Schlüssel nicht öffentlich ist.
