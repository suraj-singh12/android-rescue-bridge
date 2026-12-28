#!/bin/bash
# Package two prebuilt artifacts using only the runtime dependency sources.
set -euo pipefail
umask 077
[ "$#" = 3 ] || { echo "usage: package.sh APK DARWIN_ARM64 NEW_DIRECTORY" >&2; exit 2; }
cd_root="$(cd "$(dirname "$0")/.." && pwd)"
mkdir "$3"
out="$(cd "$3" && pwd)"
kit="$out/Rescue-R06"
mkdir -p "$kit/relay-worker/src"
cp "$1" "$kit/Companion-R06.apk"
cp "$2" "$kit/arr-desktop-darwin-arm64"
cd "$cd_root"
cp docs/PHYSICAL_ACCEPTANCE.md "$kit/OWNER.md"
cp acceptance/{accept-mac.sh,lib.sh,Rescue.command,device.swift,lan.mjs,evidence.mjs} "$kit/"
cp relay-worker/{package.json,package-lock.json,wrangler.toml} "$kit/relay-worker/"
cp relay-worker/src/*.js "$kit/relay-worker/src/"
chmod +x "$kit"/{accept-mac.sh,Rescue.command,arr-desktop-darwin-arm64}
cd "$kit"
find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done > SHA256SUMS
shasum -a 256 -c SHA256SUMS
cd "$out"
zip -q -r Rescue-R06.zip Rescue-R06
