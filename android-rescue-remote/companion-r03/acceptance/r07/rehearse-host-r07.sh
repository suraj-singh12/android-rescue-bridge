#!/bin/bash
# Host rehearsal of the R0.7 kit command lines: a simulated phone and the
# real arr-desktop binary exchange messages through a real ntfy server on
# loopback. Simulation only; no phone, Mac or public service involved.
# usage: rehearse-host-r07.sh ARR_DESKTOP ARR_R07_SIM NTFY_BINARY WORK
set -euo pipefail
desk="$1"; sim="$2"; ntfy="$3"; work="$4"
mkdir -p "$work"
port=18091
"$ntfy" serve --listen-http 127.0.0.1:$port --base-url http://127.0.0.1:$port \
  --visitor-message-daily-limit 250 --message-size-limit 4k --cache-duration 12h >"$work/ntfy.log" 2>&1 &
npid=$!
trap 'kill $npid ${spid:-} 2>/dev/null || true' EXIT
sleep 1
"$sim" --work "$work/sim" --mailbox http://127.0.0.1:$port --interval 10s --second-offline=false >"$work/sim.url" 2>"$work/sim.log" &
spid=$!
sleep 2
export ARR_REHEARSAL_LOOPBACK=1
common=(--store-file "$work/sim/devices.json" --insecure-file-store --root "$work/root")
pass=0; fail=0
check() { if eval "$2"; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1"; fail=$((fail+1)); fi; }
"$desk" --mode devices "${common[@]}" >"$work/devices.json" 2>/dev/null
dev="$(python3 -c 'import json;print(json.load(open("'"$work/devices.json"'"))["devices"][0]["id"])')"
check "devices lists the phone online" 'grep -q "\"state\":\"online\"" "$work/devices.json"'
t0=$(date +%s)
"$desk" --mode recover "${common[@]}" --device "$dev" --filter photos --wait 2m --out "$work/out-photos" >"$work/photos.json" 2>"$work/photos.log"
check "quick rescue photos verified ($(( $(date +%s) - t0 )) s)" 'grep -q "\"ok\":true" "$work/photos.json"'
check "recovered photo hashes match" 'for f in $(cd "$work/sim/phone/DCIM" && find . -name "*.jpg"); do cmp -s "$work/sim/phone/DCIM/$f" "$work/out-photos/DCIM/$f" || exit 1; done'
"$desk" --mode backup "${common[@]}" --device "$dev" --wait 2m --out "$work/backup" >"$work/b1.json" 2>/dev/null
"$desk" --mode backup "${common[@]}" --device "$dev" --wait 2m --out "$work/backup" >"$work/b2.json" 2>/dev/null
check "second backup copies nothing unchanged" 'python3 -c "import json,sys;t=json.load(open(\"$work/b2.json\"))[\"totals\"];sys.exit(0 if t[\"done\"]==0 and t[\"skipped\"]>0 else 1)"'
check "backup receipts written" '[ "$(ls "$work/backup/.arr-backup/receipts" | wc -l)" -ge 2 ]'
"$desk" --mode recover "${common[@]}" --device "$dev" --filter photos --wait 2m --out "$work/out-photos" >"$work/again.json" 2>/dev/null || true
check "repeat recovery never overwrites (new names)" 'ls "$work/out-photos/DCIM/Camera" | grep -q " (1)"'
"$desk" --mode forget "${common[@]}" --device "$dev" >"$work/forget.json" 2>"$work/forget.log" || true
check "forget removes the pairing here" '! grep -q "$dev" "$work/sim/devices.json"'
echo "pass=$pass fail=$fail"
[ "$fail" = 0 ]
