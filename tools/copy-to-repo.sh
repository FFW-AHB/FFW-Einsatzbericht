#!/bin/bash
# Preview or copy only files that would be added to a fresh Git repository.
set -euo pipefail
cd "$(dirname "$0")/.."
source_dir="$PWD"
if [[ $# -lt 1 || $# -gt 2 || ( $# -eq 2 && $2 != --copy ) ]]; then
  echo "Usage: $0 /path/to/empty-cloned-repository [--copy]" >&2
  exit 1
fi
dest=$(cd "$1" && pwd -P)
source_dir=$(pwd -P)
if [[ "$dest" == "$source_dir" || "$dest" == "$source_dir/"* || ! -d "$dest/.git" ]]; then
  echo 'Ziel muss ein separat geklontes, leeres Repository sein.' >&2
  exit 1
fi
if [[ -n $(find "$dest" -mindepth 1 -maxdepth 1 ! -name .git -print -quit) ]]; then
  echo 'Ziel enthält bereits Dateien. Kopie abgebrochen.' >&2
  exit 1
fi
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
git init --quiet --template= "$scratch"
git -c core.excludesFile=/dev/null --git-dir="$scratch/.git" --work-tree="$source_dir" ls-files --others --exclude-standard -z > "$scratch/files"
# Refuse unexpected paths instead of silently publishing them.
while IFS= read -r -d '' f; do
  case "$f" in
    .gitignore|.gitattributes|.github/workflows/build.yml|README.md|LICENSE|THIRD_PARTY_NOTICES.md|AndroidManifest.xml|go.mod|go.sum|go.desktop.mod|go.desktop.sum|main.go|main_android.go|resources.go|tests/*|docs/*|examples/*|img/*|frontend/*|internal/*|native/*|tools/*|FFW-Einsatzbericht.xcodeproj/*) ;;
    *) printf 'Unbekannter Pfad: %s\n' "$f" >&2; exit 1;;
  esac
  if [[ ! -f "$f" || -L "$f" ]]; then
    printf 'Kein reguläres File: %s\n' "$f" >&2; exit 1
  fi
  printf '%s\n' "$f"
done < "$scratch/files"
if [[ $# -eq 2 ]]; then
  while IFS= read -r -d '' f; do
    mkdir -p "$dest/$(dirname "$f")"
    cp -p "$f" "$dest/$f"
  done < "$scratch/files"
  printf '\nDateien kopiert. Vor dem Commit git status prüfen.\n'
else
  printf '\nVorschau: keine Dateien kopiert. Mit --copy übernehmen.\n'
fi
