#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
source tools/git-build-flags.sh
ffw_set_git_build_flags '-s -w'
mkdir -p dist/desktop
case "$(go env GOOS)" in
 windows)
  # The matching MinGW toolchain provides windres for linking the executable icon.
  windres=${WINDRES:-windres}
  command -v "$windres" >/dev/null || { echo 'MinGW windres fehlt (WINDRES ggf. setzen).' >&2; exit 1; }
  arch=$(go env GOARCH)
  case "$arch" in amd64) target=pe-x86-64;; 386) target=pe-i386;; *) echo "Windows-Icon-Build für $arch nicht konfiguriert" >&2; exit 1;; esac
  resource="ffw_icon_windows_${arch}.syso"
  [[ ! -e "$resource" ]] || { echo "Vorhandene Datei $resource wird nicht überschrieben" >&2; exit 1; }
  trap 'rm -f "$resource"' EXIT
  "$windres" -F "$target" -I . -i native/windows/app-icon.rc -O coff -o "$resource"
  go mod download -modfile=go.desktop.mod github.com/webview/webview_go
  CGO_ENABLED=1 go build -mod=readonly -modfile=go.desktop.mod -trimpath "${ffw_git_build_flags[@]}" -o dist/desktop/FFW-Einsatzbericht.exe .
  ;;
 linux)
  CGO_ENABLED=1 go build -mod=readonly -trimpath "${ffw_git_build_flags[@]}" -o dist/desktop/FFW-Einsatzbericht .
  cp img/AppIcon-Linux.png dist/desktop/ffw-einsatzbericht.png
  cp native/linux/ffw-einsatzbericht.desktop dist/desktop/ffw-einsatzbericht.desktop
  ;;
 *) echo 'Dieses Skript auf Windows oder Linux ausführen';exit 1;;
esac
