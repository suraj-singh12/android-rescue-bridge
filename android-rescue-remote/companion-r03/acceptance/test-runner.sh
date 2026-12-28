#!/bin/bash
# Synthetic command-boundary test. No device or system ADB calls.
set -euo pipefail
umask 077
HERE=$(cd "$(dirname "$0")" && pwd)
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
cd "$sandbox"
export HOME="$sandbox/home" ARR_WORK="$sandbox/work" ARR_LAN_IP=192.168.1.1
export ADB="$sandbox/mock-adb" PATH="$sandbox:$PATH"
unset ANDROID_SERIAL
mkdir -p "$HOME" "$ARR_WORK/files/ARR-Test"
cp "$HERE"/{accept-mac.sh,lib.sh,evidence.mjs} .
printf 'demo' > Companion-R06.apk
printf '#!/bin/bash\ncase "$1" in -s) echo Darwin;; -m) echo arm64;; esac\n' > uname
printf '#!/bin/bash\nexit 0\n' > pbpaste
printf '#!/bin/bash\n[ "$1" = -h ]\n' > arr-desktop-darwin-arm64
cat > mock-adb <<'SCRIPT'
#!/bin/bash
case "$*" in
  devices) printf 'List of devices attached\nTEST device\n';;
  get-state) echo device;;
  get-serialno) echo TEST;;
  'shell getprop ro.build.version.sdk') echo 37;;
  'shell pm path '*) echo package:/data/app/~~ABC-x/abc123==/base.apk;;
  'shell sha256sum '*) shasum -a 256 "$HOME/../Companion-R06.apk";;
  'shell cd /sdcard/ARR-Test'*) cat local.sums;;
  *) echo unexpected >> "$HOME/adb-mutation"; exit 5;;
esac
SCRIPT
chmod +x uname pbpaste mock-adb arr-desktop-darwin-arm64
shasum -a 256 Companion-R06.apk arr-desktop-darwin-arm64 lib.sh > SHA256SUMS
cd "$ARR_WORK/files/ARR-Test"
for i in $(seq 1 20); do echo "$i" > "$(printf 'IMG_%04d.jpg' "$i")"; done
echo test > notes.txt
dd if=/dev/zero of=big-512MiB.bin count=0 bs=1 seek=536870912 2>/dev/null
shasum -a 256 IMG_00??.jpg notes.txt big-512MiB.bin > "$sandbox/expected"
cd "$sandbox"
state="$ARR_WORK/$( { printf TEST; cat expected SHA256SUMS; } | shasum -a 256 | cut -c1-40)"
mkdir "$state"
touch "$state"/A{5,6,7}
bash accept-mac.sh --resume > log
grep -q 'targeted checks already passed' log
[ ! -f "$HOME/adb-mutation" ]
# Deliberately stop before network startup. Selection must only reset A7.
printf '\nrelay_install(){ die "fixture boundary"; }\n' >> lib.sh
# Keep the kit checksum and state consistent after installing the test hook.
shasum -a 256 Companion-R06.apk arr-desktop-darwin-arm64 lib.sh > SHA256SUMS
second="$ARR_WORK/$( { printf TEST; cat expected SHA256SUMS; } | shasum -a 256 | cut -c1-40)"
mkdir "$second"
touch "$second"/A{5,6,7}
if bash accept-mac.sh --check A7 > log2 2>&1; then exit 1; fi
grep -q "fixture boundary" log2
[ ! -f "$second/A7" ] && [ -f "$second/A6" ] && [ -f "$second/A5" ] || exit 1
grep -q BLOCKED "$ARR_WORK"/run-*/results.md
[ ! -f "$HOME/adb-mutation" ]
printf '{"reason":"secret","stage":"secret","downloads":[{"error":"secret"}]}' > s1.json
: > s2.json
node evidence.mjs
! grep -q secret diagnostics.json || exit 1
grep -q no_report diagnostics.json
echo "PASS mock ADB reuse, checkpoint isolation, blocked prerequisites, empty report and redaction"
