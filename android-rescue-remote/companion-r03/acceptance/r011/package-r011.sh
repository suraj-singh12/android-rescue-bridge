#!/bin/bash
# Package the R0.11 Mac evaluation kit from prebuilt artifacts.
# usage: package-r011.sh APK RESTRICTED_APK DARWIN_DESKTOP DARWIN_SIM DARWIN_RESTIC NEW_DIRECTORY
set -euo pipefail
umask 022
[ "$#" = 6 ] || { echo "usage: package-r011.sh APK RESTRICTED_APK DESKTOP SIM RESTIC NEW_DIRECTORY" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
mkdir "$6"
out="$(cd "$6" && pwd)"
kit="$out/Rescue-R011"
mkdir "$kit"
cp "$1" "$kit/Companion-R011.apk"
cp "$2" "$kit/Companion-R011-restricted.apk"
cp "$3" "$kit/arr-desktop-darwin-arm64"
cp "$4" "$kit/arr-r07-sim-darwin-arm64"
cp "$5" "$kit/restic-darwin-arm64"
cp "$here"/{accept-r011.sh,Rescue-R011.command,folders.py,device7.swift,vault9.swift} "$kit/"
cp "$here/../../docs/PHYSICAL_ACCEPTANCE_R011.md" "$kit/OWNER-GUIDE.md"
cp "$here/../../preserved-evidence-r011/NOTICES.md" "$kit/NOTICES.md"
chmod 755 "$kit"/{accept-r011.sh,Rescue-R011.command,folders.py,arr-desktop-darwin-arm64,arr-r07-sim-darwin-arm64,restic-darwin-arm64}
cd "$kit"
find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while read -r f; do
  if command -v shasum >/dev/null; then shasum -a 256 "$f"; else sha256sum "$f"; fi
done > SHA256SUMS
cd "$out"
zip -q -r -X Rescue-R011.zip Rescue-R011
