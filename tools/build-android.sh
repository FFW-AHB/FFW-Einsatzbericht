#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ANDROID_HOME:?Android SDK-Verzeichnis setzen}"
: "${ANDROID_NDK_HOME:?Android NDK-Verzeichnis setzen}"
: "${ANDROID_PLATFORM:?z.B. android-36}"
: "${ANDROID_BUILD_TOOLS:?Version der installierten Build Tools setzen}"
if [[ $# -gt 1 || ( $# -eq 1 && $1 != --unsigned ) ]]; then
  echo "Usage: $0 [--unsigned]" >&2; exit 1
fi
if [[ $# -eq 0 ]]; then
  : "${FFW_KEYSTORE:?Pfad zum Android-Signaturschlüssel setzen}"
  : "${FFW_KEY_ALIAS:?Alias des Android-Signaturschlüssels setzen}"
fi
bt="$ANDROID_HOME/build-tools/$ANDROID_BUILD_TOOLS"
jar="$ANDROID_HOME/platforms/$ANDROID_PLATFORM/android.jar"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
mkdir -p dist "$tmp/classes" "$tmp/dex" "$tmp/lib/arm64-v8a" "$tmp/res/mipmap" "$tmp/compiled"
# Android NDK toolchain: API 23 minimum, 64-bit ARM phone/tablet.
case "$(uname -s)" in Darwin) host=darwin-x86_64;; Linux) host=linux-x86_64;; *) echo 'Android-Build auf macOS oder Linux ausführen';exit 1;; esac
cc="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/$host/bin/aarch64-linux-android23-clang"
source tools/git-build-flags.sh
ffw_set_git_build_flags '-s -w'
CGO_ENABLED=1 GOOS=android GOARCH=arm64 CC="$cc" go build -mod=readonly -trimpath -buildmode=c-shared "${ffw_git_build_flags[@]}" -o "$tmp/lib/arm64-v8a/libffw_einsatzbericht.so" .
cp img/AppIcon-Android.png "$tmp/res/mipmap/ic_launcher.png"
cp -R native/android/res/values "$tmp/res/"
"$bt/aapt2" compile --dir "$tmp/res" -o "$tmp/compiled/resources.zip"
"$bt/aapt2" link -I "$jar" --manifest AndroidManifest.xml --min-sdk-version 23 --target-sdk-version "${ANDROID_PLATFORM#android-}" -o "$tmp/base.apk" "$tmp/compiled/resources.zip"
# Keep the JDK's Java 8 compiler APIs (including LambdaMetafactory); D8 desugars lambdas for Android.
javac --release 8 -classpath "$jar" -d "$tmp/classes" $(find native/android/src -name '*.java')
"$bt/d8" --lib "$jar" --min-api 23 --output "$tmp/dex" $(find "$tmp/classes" -name '*.class')
cp "$tmp/dex/classes.dex" "$tmp/classes.dex"
(cd "$tmp"; zip -q base.apk classes.dex; zip -q -0 base.apk lib/arm64-v8a/libffw_einsatzbericht.so)
"$bt/zipalign" -f -P 16 4 "$tmp/base.apk" "$tmp/aligned.apk"
# Check resolved metadata in the APK used for both signed and unsigned builds.
badging=$("$bt/aapt2" dump badging "$tmp/aligned.apk")
if ! grep -Fxq "application-label:'Feuerwehr-Berichte'" <<< "$badging" ||
   ! grep -Eq "^launchable-activity: name='de[.]feuerwehr[.]einsatzbericht[.]bridge[.]WebActivity' +label='Feuerwehr-Berichte' " <<< "$badging"; then
  echo 'Unerwarteter App- oder Launcher-Name in der APK.' >&2
  exit 1
fi
if [[ $# -eq 1 ]]; then
  "$bt/zipalign" -c -P 16 4 "$tmp/aligned.apk"
  cp "$tmp/aligned.apk" dist/FFW-Einsatzbericht-unsigned.apk
else
  "$bt/apksigner" sign --ks "$FFW_KEYSTORE" --ks-key-alias "$FFW_KEY_ALIAS" --out dist/FFW-Einsatzbericht.apk "$tmp/aligned.apk"
  "$bt/apksigner" verify --verbose dist/FFW-Einsatzbericht.apk
fi
