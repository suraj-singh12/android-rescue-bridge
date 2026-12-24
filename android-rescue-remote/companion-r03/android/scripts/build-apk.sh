#!/usr/bin/env bash
# One-command build of the Android Rescue Companion (R0.3 prototype, R0.4 fixes).
#
#   scripts/build-apk.sh [core.aar | go-module-dir]
#
#   (no argument)   use companion/libs/arrcore.aar as is (stub unless replaced)
#   path/to/x.aar   copy that AAR to companion/libs/arrcore.aar first
#   path/to/module  build the AAR from a Go module (./mobile) via build-core-aar.sh
#
# Runs: manifest policy checks, unit tests (JVM + Robolectric), lint,
# assembleRelease, assembleDebug; then verifies the APKs and copies APKs,
# reports and logs to out/.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
. "$HERE/env.sh"
cd "$ROOT"

OUT="$ROOT/out"
mkdir -p "$OUT/logs" "$OUT/apk" "$OUT/reports"
# The TEST-ONLY keystore is not committed (it is a private key, even if its
# password is public). Generate a fresh throwaway one when it is missing and
# no real key is supplied through ARR_KEYSTORE. Its certificate digest then
# differs from the delivered R0.3 APKs.
if [ -z "${ARR_KEYSTORE:-}" ] && [ ! -f "$ROOT/signing/test-release.jks" ]; then
  echo "generating a new TEST-ONLY keystore at signing/test-release.jks"
  keytool -genkeypair -keystore "$ROOT/signing/test-release.jks" -storetype PKCS12 \
    -storepass arr-test-only-not-secret -keypass arr-test-only-not-secret \
    -alias arr-test -keyalg RSA -keysize 2048 -validity 730 \
    -dname "CN=Android Rescue Companion TEST ONLY, O=R0.3 prototype" >/dev/null 2>&1
fi
LIB="$ROOT/companion/libs/arrcore.aar"

if [ $# -ge 1 ]; then
  if [ -d "$1" ]; then
    "$HERE/build-core-aar.sh" "$1" "$LIB" 2>&1 | tee "$OUT/logs/build-core-aar.log"
  elif [ -f "$1" ]; then
    [ "$(cd "$(dirname "$1")" && pwd)/$(basename "$1")" = "$LIB" ] || cp "$1" "$LIB"
  else
    echo "error: $1 is neither an AAR nor a Go module directory" >&2
    exit 2
  fi
fi
[ -f "$LIB" ] || { echo "error: $LIB missing; run scripts/build-core-aar.sh core-stub $LIB" >&2; exit 1; }
echo "core AAR: $LIB sha256=$(sha256sum "$LIB" | cut -d' ' -f1)"

[ -f local.properties ] || echo "sdk.dir=$ANDROID_HOME" > local.properties

./gradlew --no-daemon --console=plain \
  :companion:checkDebugManifestPolicy :companion:checkReleaseManifestPolicy \
  :companion:testDebugUnitTest :companion:testReleaseUnitTest \
  :companion:lint \
  :companion:assembleRelease :companion:assembleDebug \
  2>&1 | tee "$OUT/logs/gradle-build.log"

# ---- collect outputs ----
REL="$ROOT/companion/build/outputs/apk/release/companion-release.apk"
DBG="$ROOT/companion/build/outputs/apk/debug/companion-debug.apk"
VER="$(sed -n 's/^ *versionName "\(.*\)"/\1/p' companion/build.gradle)"
rm -f "$OUT"/apk/*.apk
cp "$REL" "$OUT/apk/arr-companion-$VER-release-TESTKEY.apk"
cp "$DBG" "$OUT/apk/arr-companion-$VER-debug.apk"
rm -rf "$OUT/reports/tests" "$OUT/reports/lint" "$OUT/reports/manifest-policy"
mkdir -p "$OUT/reports/tests" "$OUT/reports/lint"
cp -r companion/build/reports/tests/* "$OUT/reports/tests/"
cp -r companion/build/test-results "$OUT/reports/tests/xml"
cp companion/build/reports/lint-results-debug.* "$OUT/reports/lint/"
cp -r companion/build/reports/manifest-policy "$OUT/reports/manifest-policy"
[ -f companion/build/outputs/mapping/release/mapping.txt ] && cp companion/build/outputs/mapping/release/mapping.txt "$OUT/reports/r8-mapping-release.txt"

# ---- verify ----
BT="$ANDROID_HOME/build-tools/36.0.0"
{
  cd "$OUT/apk"
  for apk in *.apk; do
    echo "=================== $apk"
    echo "size: $(stat -c %s "$apk") bytes"
    echo "sha256: $(sha256sum "$apk" | cut -d' ' -f1)"
    echo "--- apksigner verify --verbose --print-certs"
    "$BT/apksigner" verify --verbose --print-certs "$apk" 2>&1 | grep -v '^WARNING: META-INF' || true
    echo "--- aapt2 dump badging (selected)"
    "$BT/aapt2" dump badging "$apk" | grep -E "^(package|sdkVersion|targetSdkVersion|minSdkVersion|uses-permission|native-code|application-label|launchable-activity)" || true
    echo "--- zipalign -c -P 16 -v 4 (16 KB .so alignment)"
    "$BT/zipalign" -c -P 16 -v 4 "$apk" | grep -E "lib/|Verification" || true
    echo "--- native libs"
    unzip -lv "$apk" | grep -E "lib/.*\.so" || true
  done
} 2>&1 | tee "$OUT/apk-verification.txt"

( cd "$OUT/apk" && sha256sum *.apk > SHA256SUMS )
echo
echo "APKs:"; cat "$OUT/apk/SHA256SUMS"
echo "Reports: $OUT/reports  Logs: $OUT/logs  Verification: $OUT/apk-verification.txt"
