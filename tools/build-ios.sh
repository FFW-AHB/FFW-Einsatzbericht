#!/bin/bash
# Builds the physical iOS target, optionally without signing for CI.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -gt 1 || ( $# -eq 1 && $1 != --unsigned ) ]]; then
  echo "Usage: $0 [--unsigned]" >&2; exit 1
fi
build_dir="$PWD/dist/ios"
if [[ $# -eq 1 ]]; then build_dir="$PWD/dist/ios-unsigned"; fi
mkdir -p "$build_dir"
args=(-project FFW-Einsatzbericht.xcodeproj -scheme FFW-Einsatzbericht -configuration Release -destination 'generic/platform=iOS' -derivedDataPath "$build_dir/DerivedData" "CONFIGURATION_BUILD_DIR=$build_dir" "GO_EXECUTABLE=$(command -v go)")
if [[ $# -eq 1 ]]; then
  xcodebuild "${args[@]}" CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO build
else
  : "${FFW_IOS_CERTIFICATE:?Name oder SHA-1 der installierten iOS-Signaturidentität setzen}"
  : "${FFW_IOS_PROFILE:?Name des passenden Provisioning Profiles setzen}"
  xcodebuild "${args[@]}" CODE_SIGN_STYLE=Manual CODE_SIGN_IDENTITY="$FFW_IOS_CERTIFICATE" PROVISIONING_PROFILE_SPECIFIER="$FFW_IOS_PROFILE" build
  codesign --verify --strict --verbose=2 "$build_dir/FFW-Einsatzbericht.app"
fi
# Verify the processed plist, not the source template or Xcode product name.
plist="$build_dir/FFW-Einsatzbericht.app/Info.plist"
if [[ $(plutil -extract CFBundleDisplayName raw -o - "$plist") != 'Feuerwehr-Berichte' ]]; then
  echo 'Unerwarteter Wert für CFBundleDisplayName im iOS-App-Bundle.' >&2
  exit 1
fi
if [[ $(plutil -extract CFBundleName raw -o - "$plist") != 'Feuerwehr Berichte' ]]; then
  echo 'Unerwarteter Wert für CFBundleName im iOS-App-Bundle.' >&2
  exit 1
fi
