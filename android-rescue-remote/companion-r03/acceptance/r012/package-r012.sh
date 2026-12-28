#!/bin/bash
# Package the R0.12 Mac evaluation kit from prebuilt artifacts.
# usage: package-r012.sh APK RESTRICTED_APK DARWIN_DESKTOP DARWIN_SIM DARWIN_RESTIC DARWIN_SYNCTHING NEW_DIRECTORY
# APK is the universal debug build with the built-in engine; DARWIN_SYNCTHING
# is the syncthing program from the official syncthing-macos-arm64-v2.2.0.zip.
set -euo pipefail
umask 022
[ "$#" = 7 ] || { echo "usage: package-r012.sh APK RESTRICTED_APK DESKTOP SIM RESTIC SYNCTHING NEW_DIRECTORY" >&2; exit 2; }
ST_BIN_SHA=ff0f569eeb6e82a2db779d43db168b55ba3fe9af56e40147426b7519ce0f6f73
h() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }
[ "$(h "$6")" = "$ST_BIN_SHA" ] || { echo "not the pinned Syncthing v2.2.0 macOS program" >&2; exit 1; }
here="$(cd "$(dirname "$0")" && pwd)"
mkdir "$7"
out="$(cd "$7" && pwd)"
kit="$out/Rescue-R012"
mkdir "$kit"
cp "$1" "$kit/Companion-R012.apk"
cp "$2" "$kit/Companion-R012-restricted.apk"
cp "$3" "$kit/arr-desktop-darwin-arm64"
cp "$4" "$kit/arr-r07-sim-darwin-arm64"
cp "$5" "$kit/restic-darwin-arm64"
cp "$6" "$kit/syncthing-darwin-arm64"
cp "$here"/{accept-r012.sh,Rescue-R012.command,folders.py,device7.swift,vault9.swift} "$kit/"
cp "$here/../../docs/PHYSICAL_ACCEPTANCE_R012.md" "$kit/OWNER-GUIDE.md"
cp "$here/../../preserved-evidence-r012/NOTICES.md" "$kit/NOTICES.md"
cp "$here/../../preserved-evidence-r012/LICENSE-Syncthing-MPL-2.0.txt" "$here/../../preserved-evidence-r012/syncthing-v2.2.0-module-licences.txt" "$here/../../preserved-evidence-r012/CORRESPONDING_SOURCE.md" "$kit/"
chmod 755 "$kit"/{accept-r012.sh,Rescue-R012.command,folders.py,arr-desktop-darwin-arm64,arr-r07-sim-darwin-arm64,restic-darwin-arm64,syncthing-darwin-arm64}
cd "$kit"
find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while read -r f; do
  if command -v shasum >/dev/null; then shasum -a 256 "$f"; else sha256sum "$f"; fi
done > SHA256SUMS
cd "$out"
zip -q -r -X Rescue-R012.zip Rescue-R012
