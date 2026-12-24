#!/bin/bash
# Host rehearsal of the R0.4 acceptance sessions (developer check, not a
# device result). Runs the same lib.sh session commands and checks as
# accept-mac.sh, with arr-phone (the same Go core on host directories) in
# place of the Android app and automatic approval. Linux or macOS.
#
#   ./rehearse-host.sh                      (relay on 127.0.0.1)
#   ARR_LAN_IP=<private IPv4> ./rehearse-host.sh
#
# Evidence class: SIMULATION. The owner-only questions (codes match, Allow
# disabled, notification shown) cannot be answered here and are not recorded.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
CORE="$HERE/../core"
export ARR_WORK="${ARR_WORK:-$HERE/../core/evidence/rehearsal}"
export ARR_BIG_MIB="${ARR_BIG_MIB:-128}"
export ARR_INVITE_SOURCE="$ARR_WORK/phone-invite.txt"
BIN="$ARR_WORK/bin"
export ARR_DESKTOP="$BIN/arr-desktop"
. "$HERE/lib.sh"

PHONE_PID=""
stop_phone() { [ -n "$PHONE_PID" ] || return 0; kill -INT "$PHONE_PID" 2>/dev/null || true; wait "$PHONE_PID" 2>/dev/null || true; PHONE_PID=""; }
tap_stop() { kill -USR1 "$PHONE_PID"; }  # the owner taps Stop: revoke, keep answering reconnects briefly
no_op() { :; }
# start_phone TTL NAME: a simulated phone session with a fresh invite.
start_phone() {
  rm -f "$ARR_INVITE_SOURCE"
  "$BIN/arr-phone" --synthetic "$WORK/synth" --scope "$SCOPE=$WORK/files/$SCOPE" --relay "$URL" --approve auto \
    --invite-file "$ARR_INVITE_SOURCE" --ttl "$1" --linger 5s >"$WORK/phone-$2.json" 2>"$WORK/phone-$2.log" &
  PHONE_PID=$!
  local t=0; until [ -s "$ARR_INVITE_SOURCE" ]; do sleep 0.2; t=$((t + 1)); [ "$t" -lt 100 ] || die "arr-phone did not start"; done
  read_invite || die "invalid invite"
  sleep 1
}

rm -rf "$WORK"; mkdir -p "$WORK" "$BIN"
trap 'stop_phone; cleanup' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd "$CORE" && CGO_ENABLED=0 go build -trimpath -o "$BIN/arr-desktop" ./cmd/arr-desktop && CGO_ENABLED=0 go build -trimpath -o "$BIN/arr-phone" ./cmd/arr-phone)
# Default: loopback (sandboxes often block other local addresses). On a real
# host set ARR_LAN_IP to its private IPv4 to exercise the LAN binding too.
IP="${ARR_LAN_IP:-127.0.0.1}"
[ "$IP" = 127.0.0.1 ] || private_ipv4 "$IP" || die "ARR_LAN_IP must be a private IPv4 of this host (found '$IP')"
URL="ws://$IP:$PORT"
RELAY_BIND="$IP"
direct_to "$IP"
{ echo "# R0.4 acceptance rehearsal on a host (SIMULATION, not device evidence)"; echo
  echo "Date $(date -u +%Y-%m-%dT%H:%MZ); $(uname -s)/$(uname -m); $(go version | cut -d' ' -f3); relay $URL; large file $BIG_MIB MiB."; echo
  echo "| Step | Result | Detail |"; echo "|---|---|---|"; } > "$RESULTS"
pass_fail() { local step="$1" d; shift; if d="$("$@")"; then record "$step" PASS "$d"; else record "$step" FAIL "$d"; fi; }

make_test_files "$WORK/files"
relay_install
relay_start
record "Relay: local workerd bound to $IP, key from .dev.vars" PASS "$(curl --noproxy '*' -fsS "http://$IP:$PORT/healthz")"
grep -q "$(cat "$WORK/relay.key")" <<< "$(ps -o args= -p "$RELAY_PID")" && record "Relay key absent from the command line" FAIL "visible in ps" \
  || record "Relay key absent from the command line" PASS "not in ps args"

start_phone 15m s1
s1_run
pass_fail "A3 Recovery (23 files, $BIG_MIB MiB, no-clobber)" s1_check
record "Session 1 path" INFO "$(s1_path)"
second_run s1-second
pass_fail "A9 Second key refused" second_check s1-second
stop_phone
record "A9 phone side: one prompt in session 1" "$(grep -q '"prompts":1' "$WORK/phone-s1.json" && echo PASS || echo FAIL)" "$(tail -1 "$WORK/phone-s1.json")"

start_phone 15m s2
s2_run tap_stop
pass_fail "A7 Stop mid-transfer (relay path)" s2_check
pass_fail "Relay path: file identical" s2_relay_check
stop_phone

start_phone 75s s3
s3_start="$(date +%s)"
s3_run 5s no_op
pass_fail "A6 5 s wait, then small and large file" s3_a6_check
if d="$(s3_a5_check)"; then record "A5-LAN (no interruption simulated: expect the FAIL branch)" UNEXPECTED "$d"
else record "A5-LAN (no interruption simulated: expect the FAIL branch)" "PASS (negative)" "$d"; fi
left=$(( s3_start + 80 - $(date +%s) )); [ "$left" -gt 0 ] && sleep "$left"
second_run s3-late
pass_fail "A8 Refused after expiry" second_check s3-late
stop_phone

for f in "$WORK"/*.log "$WORK"/*.json; do redact_evidence "$f"; done
grep -l "$(cat "$WORK/relay.key")" "$WORK"/*.log "$WORK"/*.json "$WORK"/*.md 2>/dev/null && record "No relay key in evidence" FAIL "found" || record "No relay key in evidence" PASS "grep found none"
inv="$(sed 's/^ARR1-//' "$WORK/invite.txt" | cut -c1-24)"
grep -l "$inv" "$WORK"/*.log "$WORK"/*.json 2>/dev/null | grep -v phone- && record "No invite in desktop evidence" FAIL "found" || record "No invite in desktop evidence" PASS "grep found none outside the simulated phone's own output"
cleanup
cat "$RESULTS"
