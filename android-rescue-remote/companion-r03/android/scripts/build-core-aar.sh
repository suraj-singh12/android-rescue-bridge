#!/usr/bin/env bash
# Build the gomobile AAR for the Companion core.
#
#   scripts/build-core-aar.sh <go-module-dir> <out.aar>
#
# <go-module-dir> must contain a package ./mobile implementing
# r03/spec/mobile_api.go. The same script builds the stub (core-stub/) and the
# real core. Installs gomobile/gobind (pinned) into $GOBIN if missing.
#
# Deviation from the baseline command: -extldflags=-Wl,-z,max-page-size=16384
# is added so libgojni.so has 16 KB-aligned LOAD segments (required on
# Android 15+ devices with 16 KB pages and by Play for targetSdk 35+; NDK r27
# still links with 4 KB alignment by default). The script fails otherwise.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
. "$HERE/env.sh"

if [ $# -ne 2 ]; then
  echo "usage: $0 <go-module-dir> <out.aar>" >&2
  exit 2
fi
MOD_DIR="$(cd "$1" && pwd)"
OUT="$2"
case "$OUT" in /*) ;; *) OUT="$PWD/$OUT" ;; esac
mkdir -p "$(dirname "$OUT")"

[ -d "$MOD_DIR/mobile" ] || { echo "error: $MOD_DIR/mobile not found" >&2; exit 1; }
[ -d "$ANDROID_NDK_HOME" ] || { echo "error: NDK not found at $ANDROID_NDK_HOME (sdkmanager \"ndk;$ANDROID_NDK_VERSION\")" >&2; exit 1; }

if ! command -v gomobile >/dev/null || ! command -v gobind >/dev/null; then
  echo "installing gomobile/gobind $GOMOBILE_VERSION into $GOBIN"
  go install "golang.org/x/mobile/cmd/gomobile@$GOMOBILE_VERSION" "golang.org/x/mobile/cmd/gobind@$GOMOBILE_VERSION"
fi

cd "$MOD_DIR"
# gomobile bind needs golang.org/x/mobile/bind resolvable from the module.
if ! go list -m golang.org/x/mobile >/dev/null 2>&1; then
  go get "golang.org/x/mobile/bind@$GOMOBILE_VERSION"
fi

# R0.4 (SR-12): never bind the phone library with an unsupported or
# vulnerable standard library, even with GOTOOLCHAIN=local.
GOMIN="${GOMIN:-go1.26.12}"
GOV="$(go env GOVERSION)"
if [ "$(printf '%s\n%s\n' "$GOMIN" "$GOV" | sort -V | head -1)" != "$GOMIN" ]; then
  echo "error: $GOV is older than $GOMIN (core/go.mod toolchain); install $GOMIN" >&2
  exit 1
fi
echo "== go:        $(go version)"
echo "== gomobile:  $(go version -m "$(command -v gomobile)" | awk '$1=="mod"{print $3}')"
echo "== NDK:       $(grep Pkg.Revision "$ANDROID_NDK_HOME/source.properties" | cut -d= -f2 | tr -d ' ')"
echo "== module:    $(go list -m) in $MOD_DIR"

set -x
gomobile bind \
  -target=android/arm64,android/amd64 \
  -androidapi 31 \
  -javapkg com.androidrescue.core \
  -ldflags="-s -w -checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" \
  -trimpath \
  -o "$OUT" \
  ./mobile
set +x

echo "== AAR: $OUT"
echo "size: $(stat -c %s "$OUT") bytes ($(du -h "$OUT" | cut -f1))"
echo "sha256: $(sha256sum "$OUT" | cut -d' ' -f1)"
echo "ABIs (size, minimum ELF LOAD alignment):"
READELF="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/llvm-readelf"
TMPD="$(mktemp -d)"
trap 'rm -rf "$TMPD"' EXIT
unzip -q "$OUT" 'jni/*' -d "$TMPD"
bad=0
for so in "$TMPD"/jni/*/*.so; do
  rel="${so#"$TMPD"/}"
  align="$("$READELF" -lW "$so" | awk '$1=="LOAD"{print $NF}' | sort -u | tr '\n' ' ')"
  echo "  $rel  $(stat -c %s "$so") bytes  align: $align"
  for a in $align; do [ $((a)) -ge 16384 ] || bad=1; done
done
[ "$bad" = 0 ] || { echo "error: a .so is not 16 KB aligned" >&2; exit 1; }
echo "Java classes:"
unzip -Z1 "$OUT" classes.jar >/dev/null 2>&1 && \
  unzip -p "$OUT" classes.jar > "${OUT%.aar}.classes.jar.tmp" && \
  unzip -Z1 "${OUT%.aar}.classes.jar.tmp" | grep '\.class$' | sed 's/^/  /' && \
  rm -f "${OUT%.aar}.classes.jar.tmp"
