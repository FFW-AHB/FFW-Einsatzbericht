#!/bin/bash
# Invoked by the iOS Xcode target, before Xcode signs the application bundle.
set -euo pipefail
cd "${SRCROOT:?Xcode project root missing}"
export PATH="/usr/local/go/bin:/usr/local/bin:$HOME/go/bin:$PATH"
GO_BIN=${GO_EXECUTABLE:-go}
command -v "$GO_BIN" >/dev/null || { echo 'error: Go wurde nicht gefunden. GO_EXECUTABLE in den Xcode Build Settings setzen.' >&2; exit 1; }
if [[ ${PLATFORM_NAME:-} != iphoneos ]]; then
  echo 'error: Dieses Target unterstützt physische iOS-Geräte (iphoneos), nicht den Simulator.' >&2
  exit 1
fi
sdk=$(xcrun --sdk iphoneos --show-sdk-path)
clang=$(xcrun --sdk iphoneos --find clang)
source tools/git-build-flags.sh
if [[ ${1:-} == --record-inputs ]]; then
  # Capture inputs that are not ordinary Xcode source paths (including a
  # newly added root-level Go file or a tag on an unchanged commit).
  stamp="${DERIVED_FILE_DIR:?Xcode derived files directory missing}/ffw-go-inputs"
  mkdir -p "$(dirname "$stamp")"
  temp=$(mktemp "$stamp.XXXXXX")
  trap 'rm -f "$temp"' EXIT
  ffw_set_git_build_flags
  {
    printf '%s\n' "${ffw_git_build_flags[@]}" "$sdk" "$clang" "${IPHONEOS_DEPLOYMENT_TARGET:-15.0}" "${CONFIGURATION:-Debug}" "${XCODE_PRODUCT_BUILD_VERSION:-}" "${GOFLAGS:-}"
    command -v "$GO_BIN"
    "$GO_BIN" version
    LC_ALL=C shasum -a 256 ./*.go
  } >"$temp"
  if ! cmp -s "$temp" "$stamp"; then mv -f "$temp" "$stamp"; fi
  exit 0
fi
export CGO_ENABLED=1 GOOS=ios GOARCH=arm64
export CC="$clang -isysroot $sdk -arch arm64 -miphoneos-version-min=${IPHONEOS_DEPLOYMENT_TARGET:-15.0}"
output="${TARGET_BUILD_DIR:?}/${EXECUTABLE_PATH:?}"
mkdir -p "$(dirname "$output")"
strip_flags=''
if [[ ${CONFIGURATION:-Debug} == Release ]]; then
  strip_flags='-s -w'
fi
ffw_set_git_build_flags "$strip_flags"
"$GO_BIN" build -mod=readonly -trimpath "${ffw_git_build_flags[@]}" -o "$output" .

# Local-device installation: bundle opaque PNG icons directly instead of invoking actool.
bundle="$TARGET_BUILD_DIR/${UNLOCALIZED_RESOURCES_FOLDER_PATH:?Xcode resources path missing}"
mkdir -p "$bundle"
for spec in '120 AppIcon60x60@2x.png' '180 AppIcon60x60@3x.png' '76 AppIcon76x76.png' '152 AppIcon76x76@2x.png' '167 AppIcon83.5x83.5@2x.png'; do
  read -r size name <<< "$spec"
  /usr/bin/sips -z "$size" "$size" img/AppIcon-iOS.png --out "$bundle/$name" >/dev/null
  if [[ $(/usr/bin/sips -g hasAlpha "$bundle/$name") != *"hasAlpha: no"* ]]; then
    echo "error: Das iOS-App-Icon $name muss ohne Alphakanal gespeichert sein." >&2
    exit 1
  fi
done
