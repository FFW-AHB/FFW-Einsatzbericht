# iOS / iPadOS: Installation eines GitHub-Builds

Die Kompilierung erfolgt auf GitHub. Ein unsignierter ARM64-Gerätebuild wird heruntergeladen und auf dem eigenen Mac mit einem Apple Development-Zertifikat signiert. Es ist keine erneute Go-Kompilierung erforderlich. Der unsignierte Release-Gerätebuild und die TAR-Verpackung sind lokal verifiziert. Der Ablauf zur Nachsignierung ist vorbereitet, muss aber mit einem gültigen Zertifikat und einem physischen Gerät erst vollständig abgenommen werden.

## Voraussetzungen

- Mac mit Xcode und Command Line Tools (`xcode-select -p` prüfen).
- iPhone oder iPad ab iOS/iPadOS 15, mit dem Mac gekoppelt; Entwicklermodus auf dem Gerät aktivieren.
- In Xcode unter Accounts angemeldeter Apple-Account, gültige Apple Development-Signaturidentität einschließlich privatem Schlüssel in der Schlüsselbundverwaltung.
- Passendes **Development-Provisioning-Profile** für `de.feuerwehr.einsatzbericht.go`, das das Zertifikat und die Geräte-ID zulässt. Automatische Signierung in Xcode kann ein Profil erzeugen; bei einem Personal Team gelten Apples Sieben-Tage-Fristen. Siehe [Apple: Development-Provisioning-Profile](https://developer.apple.com/help/account/provisioning-profiles/create-a-development-provisioning-profile) und [Personal Team](https://developer.apple.com/help/account/basics/about-your-developer-account/).

Die privaten Schlüssel und das Provisioning Profile verbleiben lokal. Sie werden weder in das Repository noch in GitHub-Secrets hochgeladen.

## 1. Build starten und herunterladen

In GitHub unter **Actions → Build Feuerwehr Berichte → Run workflow** den Branch auswählen und `ios` (oder `all`) starten. Nach erfolgreichem Lauf das Artifact `FFW-Einsatzbericht-ios` herunterladen. Den äußeren GitHub-ZIP-Download entpacken, sodass `FFW-Einsatzbericht-ios-arm64-unsigned.tar.gz` vorliegt. Das TAR-Archiv erhält die Ausführungsrechte des App-Bundles.

Beispiel aus dem Projektstamm (den Downloadpfad bei Bedarf anpassen):

```bash
mkdir -p artifacts/ios
tar -xzf "$HOME/Downloads/FFW-Einsatzbericht-ios-arm64-unsigned.tar.gz" -C artifacts/ios
```

Ergebnis: `artifacts/ios/FFW-Einsatzbericht.app`. Dieses Bundle ist noch nicht auf einem physischen Gerät installierbar.

## 2. Signaturidentität und Profil ermitteln

```bash
security find-identity -v -p codesigning
```

Die passende gültige `Apple Development`-Identität (Name oder SHA-1) verwenden. Falls keine gültige Identität angezeigt wird, in Xcode unter Settings → Accounts → Manage Certificates prüfen. Das passende `.mobileprovision` von Apple/Xcode lokal bereitstellen. Xcode kann Profile unter `~/Library/Developer/Xcode/UserData/Provisioning Profiles/` oder bei älteren Xcode-Versionen unter `~/Library/MobileDevice/Provisioning Profiles/` verwalten.

Profilinhalt lokal prüfen:

```bash
security cms -D -i "/pfad/zum/Development.mobileprovision"
```

Unter `Entitlements` muss die Anwendungskennung passen; das Profil muss gültig sein und die Geräte-ID enthalten. Dieses Profil nicht veröffentlichen.

## 3. App lokal signieren

Das Skript prüft Geräte-Architektur, Bundle-ID und Development-Profil, kopiert das Profil in ein neues Bundle und signiert dieses mit dem lokalen privaten Schlüssel. Es verwendet die für diese Anwendung erforderlichen Development-Entitlements und überschreibt weder das heruntergeladene Original noch eine vorhandene Ausgabe. Für Apps mit zusätzlichen Frameworks, Erweiterungen oder anderen Entitlements müsste es angepasst werden.

```bash
./tools/sign-ios-local.sh artifacts/ios/FFW-Einsatzbericht.app "/pfad/zum/Development.mobileprovision" "Apple Development: NAME (TEAMID)" artifacts/ios/FFW-Einsatzbericht-signed.app
```

Signatur optional erneut prüfen:

```bash
codesign --verify --strict --verbose=2 artifacts/ios/FFW-Einsatzbericht-signed.app
```

Bei einem Fehler im Profil, Zertifikat oder in den Entitlements das passende Profil bzw. Zertifikat verwenden. Die reine `codesign`-Prüfung ersetzt nicht die Geräteabnahme.

## 4. Installieren und starten

Das iPhone/iPad entsperrt anschließen. Falls erforderlich, die Vertrauensabfrage und den Entwicklermodus bestätigen. Gerätekennung anzeigen:

```bash
xcrun devicectl list devices
```

Die in der Ausgabe angezeigte Gerätekennung einsetzen:

```bash
xcrun devicectl device install app --device "<GERÄTEKENNUNG>" artifacts/ios/FFW-Einsatzbericht-signed.app
```

App auf dem Gerät öffnen oder per Terminal starten:

```bash
xcrun devicectl device process launch --device "<GERÄTEKENNUNG>" de.feuerwehr.einsatzbericht.go
```

Das GitHub-Artefakt ist ein Release-Build ohne vollständige Go-Debugsymbole. Für Quellcode-Debugging, Simulator oder als Alternative bei Problemen mit der Nachsignierung den [lokalen iOS-Build](BUILD-LOCAL-IOS.md) über Xcode verwenden.

Referenzen: [Apple: Geräte über die Kommandozeile verwalten](https://developer.apple.com/de/documentation/xcode/interacting-with-devices-using-the-command-line), [Apple TN3125: Provisioning Profiles](https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles).
