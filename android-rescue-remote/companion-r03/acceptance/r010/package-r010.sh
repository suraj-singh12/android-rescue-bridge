#!/bin/bash
# Package the R0.10 Mac evaluation kit from prebuilt artifacts.
# usage: package-r010.sh APK DARWIN_DESKTOP DARWIN_SIM DARWIN_RESTIC NEW_DIRECTORY
set -euo pipefail
umask 022
[ "$#" = 5 ] || { echo "usage: package-r010.sh APK DESKTOP SIM RESTIC NEW_DIRECTORY" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
mkdir "$5"
out="$(cd "$5" && pwd)"
kit="$out/Rescue-R010"
mkdir "$kit"
cp "$1" "$kit/Companion-R010.apk"
cp "$2" "$kit/arr-desktop-darwin-arm64"
cp "$3" "$kit/arr-r07-sim-darwin-arm64"
cp "$4" "$kit/restic-darwin-arm64"
cp "$here"/{accept-r010.sh,Rescue-R010.command,device7.swift,vault9.swift} "$kit/"
cp "$here/../../docs/PHYSICAL_ACCEPTANCE_R010.md" "$kit/OWNER-GUIDE.md"
cp "$here/../../preserved-evidence-r010/NOTICES.md" "$kit/NOTICES.md"
chmod 755 "$kit"/{accept-r010.sh,Rescue-R010.command,arr-desktop-darwin-arm64,arr-r07-sim-darwin-arm64,restic-darwin-arm64}
cd "$kit"
find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while read -r f; do
  if command -v shasum >/dev/null; then shasum -a 256 "$f"; else sha256sum "$f"; fi
done > SHA256SUMS
cd "$out"
zip -q -r -X Rescue-R010.zip Rescue-R010
