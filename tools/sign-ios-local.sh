#!/bin/bash
# Sign a compiled single-executable iOS device app locally, without rebuilding.
set -euo pipefail
if [[ $# -ne 4 ]]; then
  echo "Usage: $0 INPUT.app PROFILE.mobileprovision IDENTITY OUTPUT.app" >&2
  exit 1
fi
input=$1; profile=$2; identity=$3; output=$4
[[ $(uname -s) == Darwin ]] || { echo 'macOS erforderlich' >&2; exit 1; }
[[ -d "$input" && -f "$input/Info.plist" && -f "$profile" && "$output" == *.app && ! -e "$output" && ! -L "$output" ]] || { echo 'Eingaben prüfen: App/Profil müssen existieren, Ausgabe darf noch nicht existieren.' >&2; exit 1; }
[[ "$identity" != '-' && -n "$identity" ]] || { echo 'Gültige Apple Development-Signaturidentität erforderlich.' >&2; exit 1; }
# Only this project's simple app bundle is supported; nested code needs its own signing.
for sub in Frameworks PlugIns Watch AppClips; do
  [[ ! -e "$input/$sub" ]] || { echo "Verschachtelter Code: $sub; separat signieren." >&2; exit 1; }
done
bundle=$(plutil -extract CFBundleIdentifier raw -o - "$input/Info.plist")
[[ "$bundle" == de.feuerwehr.einsatzbericht.go ]] || { echo 'Unerwartete Bundle-ID.' >&2; exit 1; }
exe=$(plutil -extract CFBundleExecutable raw -o - "$input/Info.plist")
[[ "$exe" == FFW-Einsatzbericht && -f "$input/$exe" ]] || { echo 'Unerwartetes Executable.' >&2; exit 1; }
xcrun lipo -verify_arch arm64 "$input/$exe"
xcrun vtool -show-build "$input/$exe" | grep -Eq 'platform[[:space:]]+IOS[[:space:]]*$' || { echo 'Kein iOS-Gerätebuild (iphoneos).' >&2; exit 1; }
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
security cms -D -i "$profile" > "$tmp/profile.plist"
get_task=$(plutil -extract Entitlements.get-task-allow raw -o - "$tmp/profile.plist")
[[ "$get_task" == true ]] || { echo 'Ein Development-Provisioning-Profile ist erforderlich.' >&2; exit 1; }
# Development profiles must authorize specific devices.
plutil -extract ProvisionedDevices.0 raw -o - "$tmp/profile.plist" >/dev/null
profile_app=$(plutil -extract Entitlements.application-identifier raw -o - "$tmp/profile.plist")
team=$(/usr/libexec/PlistBuddy -c 'Print :Entitlements:com.apple.developer.team-identifier' "$tmp/profile.plist")
prefix=${profile_app%%.*}
app_id="$prefix.$bundle"
# The profile may authorize an exact or wildcard bundle ID; the signature may not contain the wildcard.
case "$profile_app" in
  *\*) [[ "$app_id" == "${profile_app%\*}"* ]] || { echo 'Provisioning Profile passt nicht zur Bundle-ID.' >&2; exit 1; };;
  *) [[ "$app_id" == "$profile_app" ]] || { echo 'Provisioning Profile passt nicht zur Bundle-ID.' >&2; exit 1; };;
esac
# Claim only the entitlements required for this app and development testing.
entitlements="$tmp/entitlements.plist"
plutil -create xml1 "$entitlements"
/usr/libexec/PlistBuddy -c "Add :application-identifier string $app_id" "$entitlements"
/usr/libexec/PlistBuddy -c "Add :com.apple.developer.team-identifier string $team" "$entitlements"
/usr/libexec/PlistBuddy -c 'Add :get-task-allow bool true' "$entitlements"
app="$tmp/FFW-Einsatzbericht.app"
ditto "$input" "$app"
cp "$profile" "$app/embedded.mobileprovision"
codesign --force --sign "$identity" --entitlements "$entitlements" --generate-entitlement-der --timestamp=none "$app"
codesign --verify --strict --verbose=2 "$app"
mkdir -p "$(dirname "$output")"
ditto "$app" "$output"
codesign --verify --strict --verbose=2 "$output"
echo "Lokal signiert: $output"
echo 'Gerätezuordnung, Zertifikatszulassung und Profilgültigkeit werden beim Installieren abschließend geprüft.'
