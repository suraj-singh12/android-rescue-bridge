#!/bin/bash
# Host rehearsal of the R0.10 kit on Linux: checks the kit's syntax and
# menu, runs its own automatic phases against a simulated phone
# (rehearse-live for R0.10, rehearse-saved for the R0.9 regression), then
# the kit's command lines (live-test, manage-test, decline) through a real
# ntfy server on loopback. Simulation only; no phone, Mac or public service.
# usage: rehearse-host-r010.sh ARR_DESKTOP ARR_R07_SIM RESTIC NTFY WORK
set -euo pipefail
desk="$1"; sim="$2"; restic="$3"; ntfy="$4"; work="$5"
here="$(cd "$(dirname "$0")" && pwd)"
rm -rf "$work"; mkdir -p "$work/kit" "$work/shim" "$work/home"
cp "$here"/accept-r010.sh "$here"/Rescue-R010.command "$here"/device7.swift "$here"/vault9.swift "$work/kit/"
cp "$desk" "$work/kit/arr-desktop-darwin-arm64"; cp "$sim" "$work/kit/arr-r07-sim-darwin-arm64"; cp "$restic" "$work/kit/restic-darwin-arm64"
printf '#!/bin/sh\n[ "$1" = -a ] && shift 2\nif [ "$1" = -c ]; then shift; exec sha256sum -c "$@"; fi\nexec sha256sum "$@"\n' > "$work/shim/shasum"
chmod 755 "$work/shim/shasum"
(cd "$work/kit" && sha256sum $(ls | grep -v SHA256SUMS) > SHA256SUMS)
pass=0; fail=0
check() { if eval "$2"; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1"; fail=$((fail+1)); fi; }
K=(env PATH="$work/shim:$PATH" HOME="$work/home" ARR_ALLOW_HOST=1 bash "$work/kit/accept-r010.sh")
check "accept-r010.sh syntax" 'bash -n "$work/kit/accept-r010.sh"'
check "Rescue-R010.command syntax" 'bash -n "$work/kit/Rescue-R010.command"'
check "menu lists live, manage and rehearse-live" '"${K[@]}" | grep -q "rehearse-live" && "${K[@]}" | grep -q " manage "'
check "unknown phase prints the menu" '"${K[@]}" nonsense | grep -q "smoke"'
"${K[@]}" rehearse-live > "$work/rehearse-live.log" 2>&1 || true
res="$(ls -t "$work"/home/"Android Rescue R07"/acceptance-r010/run-*/results.md | head -1)"
cat "$res"
for c in "sim: live session connects" "sim: live session is read-only" "sim: download and verify" "sim: changes refused in a read-only session" \
  "sim: owner allows changes" "sim: upload twice keeps both, verified" "sim: delete goes to the phone's trash" "sim: folder not opened for changes is refused" "sim: owner declines"; do
  check "$c" 'grep -q "| $c | PASS" "$res"'
done
check "reviewed zip written" 'ls "$(dirname "$res")"/R010-rehearse-live-*.zip >/dev/null'
"${K[@]}" rehearse-saved > "$work/rehearse-saved.log" 2>&1 || true
res="$(ls -t "$work"/home/"Android Rescue R07"/acceptance-r010/run-*/results.md | head -1)"
check "R0.9 regression: saved copy and recover with the phone gone" 'grep -q "sim: recover with the phone gone | PASS" "$res" && grep -q "sim: new computer with only the recovery code | PASS" "$res"'
check "results contain no recovery code" '! grep -Eq "[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}" "$res"'
# The kit's command lines through a real ntfy server on loopback.
port=18096; mkdir -p "$work/ntfy"
"$ntfy" serve --listen-http 127.0.0.1:$port --base-url http://127.0.0.1:$port --cache-duration 12h --cache-file "$work/ntfy/cache.db" >"$work/ntfy.log" 2>&1 &
npid=$!
: > "$work/ALLOW"
"$sim" --work "$work/cli-sim" --mailbox http://127.0.0.1:$port --interval 3s --approve "$work/ALLOW" --second-offline=false >"$work/cli-sim.url" 2>"$work/cli-sim.log" &
spid=$!
trap 'kill $npid $spid 2>/dev/null || true' EXIT
sleep 2
export ARR_REHEARSAL_LOOPBACK=1
c=(--store-file "$work/cli-sim/devices.json" --insecure-file-store --root "$work/mac")
"$desk" --mode devices "${c[@]}" >"$work/devices.json" 2>/dev/null
dev="$(python3 -c 'import json;print(json.load(open("'"$work/devices.json"'"))["devices"][0]["id"])')"
ok() { python3 -c 'import json,sys;d=json.loads(open(sys.argv[1]).read().strip().splitlines()[-1]);sys.exit(0 if d["ok"] else 1)' "$1"; }
"$desk" --mode live-test "${c[@]}" --device "$dev" --wait 2m --out "$work/live" >"$work/live.json" 2>"$work/live.log" || true
check "cli: live-test, every check passes" 'ok "$work/live.json"'
"$desk" --mode manage-test "${c[@]}" --device "$dev" --wait 2m --big-mib 32 --many 50 >"$work/manage.json" 2>"$work/manage.log" || true
check "cli: manage-test, every check passes" 'ok "$work/manage.json"'
rm -f "$work/ALLOW"
"$desk" --mode manage-test "${c[@]}" --device "$dev" --wait 2m >"$work/decline.json" 2>"$work/decline.log" || true
check "cli: declined request reported" 'grep -q "\"declined\":true" "$work/decline.json"'
python3 - "$work" <<'PY'
import json, sys
for n in ("live", "manage"):
    d = json.loads(open(f"{sys.argv[1]}/{n}.json").read().strip().splitlines()[-1])
    for c in d["checks"]:
        print(("  ok   " if c["ok"] else "  FAIL ") + c["name"] + " · " + c.get("detail", ""))
PY
echo "pass=$pass fail=$fail"
[ "$fail" = 0 ]
