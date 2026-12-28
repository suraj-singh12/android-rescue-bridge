#!/bin/bash
# Package the R0.8 Mac evaluation kit from prebuilt artifacts.
# usage: package-r08.sh APK DARWIN_DESKTOP DARWIN_SIM NEW_DIRECTORY
set -euo pipefail
umask 022
[ "$#" = 4 ] || { echo "usage: package-r08.sh APK DESKTOP SIM NEW_DIRECTORY" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
mkdir "$4"
out="$(cd "$4" && pwd)"
kit="$out/Rescue-R08"
mkdir "$kit"
cp "$1" "$kit/Companion-R08.apk"
cp "$2" "$kit/arr-desktop-darwin-arm64"
cp "$3" "$kit/arr-r07-sim-darwin-arm64"
cp "$here"/{accept-r08.sh,Rescue-R08.command,device7.swift} "$kit/"
cp "$here/../../docs/PHYSICAL_ACCEPTANCE_R08.md" "$kit/OWNER-GUIDE.md"
chmod 755 "$kit"/{accept-r08.sh,Rescue-R08.command,arr-desktop-darwin-arm64,arr-r07-sim-darwin-arm64}
cd "$kit"
find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while read -r f; do
  if command -v shasum >/dev/null; then shasum -a 256 "$f"; else sha256sum "$f"; fi
done > SHA256SUMS
cd "$out"
zip -q -r -X Rescue-R08.zip Rescue-R08
