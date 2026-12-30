# Android: Installation eines GitHub-Builds

GitHub kompiliert und paketiert die ARM64-App als **unsignierte, bereits mit zipalign ausgerichtete APK**. Lokal sind keine Go- oder NDK-Kompilierung erforderlich. Die APK muss vor der Installation mit einem lokalen Android-Signaturschlüssel signiert werden.

## Voraussetzungen

- Android-Gerät mit ARM64-Prozessor und API 23 oder neuer (Android 6.0+).
- [Android SDK](https://developer.android.com/studio) mit Platform Tools (`adb`) und Build Tools 36.0.0 (`apksigner`, `zipalign`).
- JDK mit `keytool` und Java für `apksigner`.
- Privater lokaler Keystore. Bei einer vorhandenen Installation derselben Paket-ID muss derselbe Signaturschlüssel verwendet werden, damit die Aktualisierung die Daten erhält.

## 1. Build starten und herunterladen

In GitHub unter **Actions → Build Feuerwehr Berichte → Run workflow** den Branch und `android` (oder `all`) wählen. Nach erfolgreichem Lauf das Artifact `FFW-Einsatzbericht-android` herunterladen. Den ZIP-Download entpacken. Er enthält `FFW-Einsatzbericht-android-arm64-unsigned.apk`.

Beispiel aus dem Projektstamm:

```bash
mkdir -p artifacts/android
cp "$HOME/Downloads/FFW-Einsatzbericht-android-arm64-unsigned.apk" artifacts/android/
```

## 2. Lokalen Signaturschlüssel konfigurieren

Wenn bereits ein eigener Keystore für die Paket-ID `de.feuerwehr.einsatzbericht.go` vorhanden ist, diesen weiterverwenden. Nur für eine neue Testinstallation ohne vorhandenen Schlüssel einmalig einen neuen erstellen. Auf macOS oder Linux zum Beispiel:

```bash
mkdir -p "$HOME/.local/share/ffw-einsatzbericht"
keytool -genkeypair -keystore "$HOME/.local/share/ffw-einsatzbericht/dev-signing.jks" -alias ffw-test -keyalg RSA -keysize 2048 -validity 3650
```

Ein sicheres Passwort eingeben und den Keystore sichern. Keystore und Passwort niemals in GitHub ablegen oder bei Updates austauschen. Die Passwortabfrage erfolgt lokal; keine Kennwörter in der Shell-Historie speichern.

## 3. APK signieren

Beispiel für den auf einem Mac üblichen SDK-Pfad, anpassen falls erforderlich:

```bash
export ANDROID_HOME="$HOME/Library/Android/sdk"
export ANDROID_BUILD_TOOLS=36.0.0
export FFW_KEYSTORE="$HOME/.local/share/ffw-einsatzbericht/dev-signing.jks"
export FFW_KEY_ALIAS=ffw-test
```

Ausrichtung des bereits fertigen Pakets prüfen:

```bash
"$ANDROID_HOME/build-tools/$ANDROID_BUILD_TOOLS/zipalign" -c -P 16 4 artifacts/android/FFW-Einsatzbericht-android-arm64-unsigned.apk
```

Signieren, ohne das ursprüngliche Artifact zu überschreiben:

```bash
"$ANDROID_HOME/build-tools/$ANDROID_BUILD_TOOLS/apksigner" sign --ks "$FFW_KEYSTORE" --ks-key-alias "$FFW_KEY_ALIAS" --out artifacts/android/FFW-Einsatzbericht.apk artifacts/android/FFW-Einsatzbericht-android-arm64-unsigned.apk
```

```bash
"$ANDROID_HOME/build-tools/$ANDROID_BUILD_TOOLS/apksigner" verify --verbose artifacts/android/FFW-Einsatzbericht.apk
```

Wenn die Prüfung fehlschlägt, nicht installieren. Die signierte APK danach nicht mehr verändern. Sie ist nun für die direkte Installation vorbereitet.

## 4. Auf Android installieren

Entwickleroptionen und USB-Debugging am Gerät aktivieren. Gerät über USB verbinden, entsperren und die ADB-Vertrauensabfrage bestätigen.

```bash
"$ANDROID_HOME/platform-tools/adb" devices
```

```bash
"$ANDROID_HOME/platform-tools/adb" install -r artifacts/android/FFW-Einsatzbericht.apk
```

`-r` aktualisiert eine vorhandene Installation mit demselben Signaturschlüssel und der gleichen Paket-ID, ohne deren App-Daten zu löschen. Bei einer Erstinstallation wird die App neu angelegt. Bei mehreren Geräten mit `adb -s <SERIENNUMMER> install -r ...` das gewünschte auswählen.

Bei `INSTALL_FAILED_UPDATE_INCOMPATIBLE` den bisherigen Signaturschlüssel prüfen. Nicht unüberlegt deinstallieren, da dabei die lokal gespeicherten Berichte verloren gehen können. Bei Versionskonflikten zuerst Version und Paket-ID prüfen.

Alternativ die signierte APK auf das Android-Gerät übertragen und nach Bestätigung der Installation aus dieser Quelle öffnen. USB-Debugging wird dafür nicht benötigt.

Der vollständige Android-Build und die Geräteinstallation sind noch nicht praktisch verifiziert. Falls der GitHub-Build nicht erfolgreich ist, siehe [lokaler Android-Build](BUILD-LOCAL-ANDROID.md).

Referenzen: [Android apksigner](https://developer.android.com/tools/apksigner), [zipalign](https://developer.android.com/tools/zipalign), [ADB](https://developer.android.com/tools/adb), [App signieren](https://developer.android.com/studio/publish/app-signing).
