#!/bin/bash
# R0.12: build the Syncthing engine for Companion from upstream source.
# Pinned: syncthing-source-v2.2.0.tar.gz (MPL-2.0) from the v2.2.0 GitHub
# release, SHA-256 checked against Syncthing's signed sha256sum.txt.asc
# value below. Built with upstream build.go for android/arm64 and
# android/amd64 with the NDK, cgo SQLite (vendored), no upgrade code,
# 16 KiB-aligned segments, as Syncthing-Fork's build-syncthing.py does.
# Output: <out>/<abi>/libsyncthingnative.so (an executable named like a
# library so Android extracts it to nativeLibraryDir, the only place an
# app may execute its own binaries).
# usage: build-syncthing.sh SOURCE_TARBALL OUT_DIR
set -euo pipefail
SRC_SHA=52c5d17cb293e491485f284f4148cb9d0379c68c087179d350ee7bbb993b5540
VERSION=v2.2.0
src="$1"; out="$2"
[ "$(sha256sum "$src" | cut -d' ' -f1)" = "$SRC_SHA" ] || { echo "syncthing source checksum mismatch" >&2; exit 1; }
: "${ANDROID_NDK_HOME:?set ANDROID_NDK_HOME (scripts/env.sh)}"
work="$(mktemp -d "${TMPDIR:-/tmp}/arr-st-XXXXXX")"
trap 'rm -rf "$work"' EXIT
tar xzf "$src" -C "$work"
cd "$work/syncthing"
bin="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/$(uname -s | tr A-Z a-z)-x86_64/bin"
# Build stamp: the time of the official v2.2.0 release builds (their
# "syncthing --version" line), so the version string matches upstream and
# repeated builds are byte-identical (build.go ignores SOURCE_DATE_EPOCH=0).
export CGO_ENABLED=1 GOFLAGS="-mod=vendor -buildvcs=false" SOURCE_DATE_EPOCH=1796723494 BUILD_USER=android-rescue BUILD_HOST=reproducible
export EXTRA_LDFLAGS="-checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384"
for t in "arm64 aarch64-linux-android31-clang arm64-v8a" "amd64 x86_64-linux-android31-clang x86_64"; do
  set -- $t
  go run build.go -goos android -goarch "$1" -cc "$bin/$2" -version "$VERSION" -no-upgrade build
  mkdir -p "$out/$3"
  mv syncthing "$out/$3/libsyncthingnative.so"
  chmod 755 "$out/$3/libsyncthingnative.so"
done
