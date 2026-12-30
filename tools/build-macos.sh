#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
source tools/git-build-flags.sh
ffw_set_git_build_flags '-s -w'
app="dist/macos/Feuerwehr Berichte.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
go build -mod=readonly -trimpath "${ffw_git_build_flags[@]}" -o "$app/Contents/MacOS/FFW-Einsatzbericht" .
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleName</key><string>Feuerwehr Berichte</string><key>CFBundleDisplayName</key><string>Feuerwehr Berichte</string><key>CFBundleExecutable</key><string>FFW-Einsatzbericht</string><key>CFBundleIdentifier</key><string>de.feuerwehr.einsatzbericht.go</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>1.0.0</string><key>CFBundleVersion</key><string>7</string><key>CFBundleIconFile</key><string>icon.icns</string><key>NSHighResolutionCapable</key><true/></dict></plist>
PLIST
tmp=$(mktemp -d);trap 'rm -rf "$tmp"' EXIT
for size in 32 64 128 256 512 1024; do sips -z "$size" "$size" img/FFW-Einsatzbericht-Schild.png --out "$tmp/$size.png" >/dev/null; done
go run ./tools/iconpack "$app/Contents/Resources/icon.icns" icp5 "$tmp/32.png" icp6 "$tmp/64.png" ic07 "$tmp/128.png" ic08 "$tmp/256.png" ic09 "$tmp/512.png" ic10 "$tmp/1024.png"
codesign --force --sign - "$app"
