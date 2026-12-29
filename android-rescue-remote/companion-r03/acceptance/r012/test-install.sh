#!/bin/bash
# Offline regression, no phone or network needed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
cp "$here/accept-r012.sh" .
echo synthetic > Companion-R012.apk
shasum -a 256 Companion-R012.apk accept-r012.sh >SHA256SUMS
export ARR_ROOT="$tmp/Android Rescue R07" PATH="$tmp:$PATH" ARR_DESKTOP=/usr/bin/true ARR_ALLOW_HOST=1
cat >adb <<'ADB'
#!/bin/bash
case "$1 $2" in
  'devices ') printf 'List of devices attached\nfake\tdevice\n';;
  'shell getprop') echo 37;;
  'shell pm') echo 'package:/data/app/~~x-Y=/id/base.apk';;
  'shell sha256sum') if [ "$CASE" = different ]; then echo bad; else shasum -a 256 Companion-R012.apk; fi;;
  'shell dumpsys')
    if [ "$CASE" = broken ]; then exit 1; fi
    if [ "$CASE" = fresh ] && [ ! -e installed ]; then exit 0; fi
    v=0.12.0-proto-debug
    if [ "$CASE" = old ]; then v=0.11.0-proto-debug; fi
    printf '  versionName=%s\r\n' "$v"
    if [ "$CASE" = permission ]; then echo android.permission.SYSTEM_ALERT_WINDOW; fi;;
  'shell appops') echo 'MANAGE_EXTERNAL_STORAGE: allow';;
  'install -r')
    touch installed
    if [ "$CASE" = signature ]; then echo 'Failure [INSTALL_FAILED_UPDATE_INCOMPATIBLE]'; exit 1; fi
    echo Success;;
  *) exit 3;;
esac
ADB
chmod +x adb
check(){
  export CASE="$1"
  rm -f installed
  rc=0
  bash accept-r012.sh install >log 2>&1 || rc=$?
  if [ "$rc" != "$2" ] || ! grep -Fq "$3" log; then cat log; exit 1; fi
  echo "PASS $1"
}
check match 0 'install = PASS'
test ! -e installed
# Exercise the real quick -> install -> live -> need_phone_ready path up to fixtures.
sed '/^case "\$PHASE" in/,$d' accept-r012.sh > setup.sh
cat >> setup.sh <<'SETUP'
find_restic() { :; }
helpers() { :; }
keychain_selftest() { :; }
fixtures() { echo "Reached fixture setup"; exit 0; }
quick
SETUP
bash setup.sh quick >log 2>&1 || { cat log; exit 1; }
grep -q "Reached fixture setup" log
test ! -e installed
echo "PASS quick readiness"
check different 0 'install = PASS'
test -f installed
check fresh 0 'install = PASS'
check old 1 'install = FAIL'
check permission 1 'Unexpected permissions'
check broken 1 'Cannot read package'
sed 's/ = different/ = signature/' adb >adb2
mv adb2 adb; chmod +x adb
check signature 1 'Signing key mismatch'
echo corrupt >> Companion-R012.apk
check checksum 1 'Kit checksum mismatch'
