#!/bin/bash
# Host rehearsal of the R0.9 kit on Linux: runs the kit's own automatic
# saved-copy phase (simulated phone, real restic, the real arr-desktop
# restore with only the recovery code) and checks the kit's syntax.
# Simulation only; no phone, Mac or public service involved.
# With NTFY it also runs the kit's command lines for saved copies against a
# simulated phone through a real ntfy server on loopback.
# usage: rehearse-host-r09.sh ARR_DESKTOP ARR_R07_SIM RESTIC WORK [NTFY]
set -euo pipefail
desk="$1"; sim="$2"; restic="$3"; work="$4"; ntfy="${5:-}"
here="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$work/kit" "$work/shim" "$work/home"
cp "$here"/accept-r09.sh "$here"/Rescue-R09.command "$here"/device7.swift "$here"/vault9.swift "$work/kit/"
cp "$desk" "$work/kit/arr-desktop-darwin-arm64"; cp "$sim" "$work/kit/arr-r07-sim-darwin-arm64"; cp "$restic" "$work/kit/restic-darwin-arm64"
printf '#!/bin/sh\n[ "$1" = -a ] && shift 2\nif [ "$1" = -c ]; then shift; exec sha256sum -c "$@"; fi\nexec sha256sum "$@"\n' > "$work/shim/shasum"
chmod 755 "$work/shim/shasum"
(cd "$work/kit" && sha256sum $(ls | grep -v SHA256SUMS) > SHA256SUMS)
pass=0; fail=0
check() { if eval "$2"; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1"; fail=$((fail+1)); fi; }
check "accept-r09.sh syntax" 'bash -n "$work/kit/accept-r09.sh"'
check "Rescue-R09.command syntax" 'bash -n "$work/kit/Rescue-R09.command"'
check "menu prints" 'PATH="$work/shim:$PATH" HOME="$work/home" bash "$work/kit/accept-r09.sh" | grep -q "rehearse-saved"'
PATH="$work/shim:$PATH" HOME="$work/home" ARR_ALLOW_HOST=1 bash "$work/kit/accept-r09.sh" rehearse-saved > "$work/rehearse.log" 2>&1 || true
res="$(ls -t "$work"/home/"Android Rescue R07"/acceptance-r09/run-*/results.md | head -1)"
cat "$res"
check "sim: turn on saved copies" 'grep -q "sim: turn on saved copies | PASS" "$res"'
check "sim: automatic saved copy and test recovery" 'grep -q "sim: automatic saved copy and test recovery | PASS" "$res"'
check "sim: recover with the phone gone" 'grep -q "sim: recover with the phone gone | PASS" "$res"'
check "sim: new computer with only the recovery code" 'grep -q "sim: new computer with only the recovery code | PASS" "$res"'
check "results contain no recovery code" '! grep -Eq "[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}" "$res"'
check "reviewed zip written" 'ls "$(dirname "$res")"/R09-rehearse-saved-*.zip >/dev/null'
if [ -n "$ntfy" ]; then
  port=18093; mkdir -p "$work/ntfy"
  "$ntfy" serve --listen-http 127.0.0.1:$port --base-url http://127.0.0.1:$port --visitor-message-daily-limit 250 --message-size-limit 4k \
    --cache-duration 12h --cache-file "$work/ntfy/cache.db" >"$work/ntfy.log" 2>&1 &
  npid=$!
  sleep 1
  "$sim" --work "$work/cli-sim" --mailbox http://127.0.0.1:$port --interval 10s --second-offline=false >"$work/cli-sim.url" 2>"$work/cli-sim.log" &
  spid=$!
  trap 'kill $npid $spid 2>/dev/null || true' EXIT
  sleep 2
  export ARR_REHEARSAL_LOOPBACK=1
  c=(--store-file "$work/cli-sim/devices.json" --insecure-file-store --root "$work/mac" --restic "$restic")
  "$desk" --mode devices "${c[@]}" >"$work/devices.json" 2>/dev/null
  dev="$(python3 -c 'import json;print(json.load(open("'"$work/devices.json"'"))["devices"][0]["id"])')"
  "$desk" --mode saved-on "${c[@]}" >"$work/saved-on.json" 2>"$work/saved-on.err"
  check "cli: saved-on prints the code to the terminal only" 'grep -q "RECOVERY CODE:" "$work/saved-on.err" && ! grep -q "RECOVERY" "$work/saved-on.json"'
  "$desk" --mode backup "${c[@]}" --device "$dev" --wait 2m >"$work/b1.json" 2>"$work/b1.log"
  check "cli: backup records a verified saved copy" 'python3 -c "import json,sys;s=json.load(open(\"$work/b1.json\"))[\"saved\"];sys.exit(0 if s[\"ok\"] and s[\"verified\"] and s[\"files\"]>0 else 1)"'
  (cd "$work/cli-sim/phone" && find DCIM Documents -type f | LC_ALL=C sort | while read -r f; do sha256sum "$f"; done) > "$work/cli.sums"
  kill $spid; rm -rf "$work/cli-sim/phone"
  "$desk" --mode saved "${c[@]}" --device "$dev" >"$work/saved.json" 2>/dev/null
  check "cli: saved lists the copy with the phone gone" 'grep -q "\"versions\":\[{" "$work/saved.json"'
  "$desk" --mode restore "${c[@]}" --device "$dev" --out "$work/cli-restored" >"$work/restore.json" 2>/dev/null
  check "cli: restore with the phone gone verifies every file" '(cd "$work/cli-restored" && sha256sum -c --quiet "$work/cli.sums")'
  "$desk" --mode saved-verify "${c[@]}" >"$work/verify.json" 2>/dev/null
  check "cli: full check of saved copies" 'grep -q "\"ok\":true" "$work/verify.json"'
fi
echo "pass=$pass fail=$fail"
[ "$fail" = 0 ]
