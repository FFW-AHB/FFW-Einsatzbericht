# Lokaler Android-Build

## Voraussetzungen

Go 1.25.5, vollständiges JDK 17 oder neuer (GitHub Actions verwendet JDK 17), Android SDK (Platform, Build Tools), Android NDK und ein lokaler Signaturschlüssel. Die offizielle [Android Studio/SDK-Installation](https://developer.android.com/studio) funktioniert ohne Homebrew. Ein JDK mit `javac` ist nötig, eine alte Browser-Java-Runtime genügt nicht. Die Versionen müssen zueinander passen.

```bash
export ANDROID_HOME="$HOME/Library/Android/sdk"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/INSTALLIERTE_VERSION"
export ANDROID_PLATFORM=android-36
export ANDROID_BUILD_TOOLS=INSTALLIERTE_VERSION
export FFW_KEYSTORE=/pfad/zum/keystore
export FFW_KEY_ALIAS=mein-alias
./tools/build-android.sh
```

Das Skript kompiliert Go als ARM64-Shared-Library mit CGO/JNI, baut die kleine WebView-Activity und die bisherigen nativen Bridge-Klassen mit `javac` und `d8`, erzeugt eine APK mit `aapt2`, `zipalign` und `apksigner`. Ziel: ARM64 Android-Geräte ab API 23. Keine Gradle-/Expo-Cloud-Builds. Ergebnis: `dist/FFW-Einsatzbericht.apk`.

`javac --release 8` erzeugt Java-8-Bytecode mit dem Android-SDK als Klassenpfad. [D8](https://developer.android.com/tools/d8) übernimmt die Umwandlung von Java-8-Sprachmerkmalen wie Lambda-Ausdrücken für die Android-Zielplattform.

Das Buildskript prüft in der fertigen APK den Anzeigenamen `Feuerwehr-Berichte` sowohl für die Anwendung als auch für die Launcher-Aktivität. Wie viel davon unter dem Symbol sichtbar ist, hängt vom jeweiligen Launcher ab. Weitere CPU-Architekturen sind nicht konfiguriert.

Die neutrale Paket-ID lautet `de.feuerwehr.einsatzbericht.go`. Diese App wird getrennt von älteren Installationen eingerichtet; alte Daten werden nicht migriert.

Alternativ `./tools/build-android.sh --unsigned` ohne Keystore für die Kompilierung einer bereits ausgerichteten, unsignierten APK unter `dist/FFW-Einsatzbericht-unsigned.apk` verwenden. Die lokale Signierung und Installation eines GitHub-Builds sind in [INSTALL-ONLINE-ANDROID.md](INSTALL-ONLINE-ANDROID.md) beschrieben.
