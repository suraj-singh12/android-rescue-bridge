#!/bin/bash
# Host only. Run after npm ci. A real local relay, synthetic phone, no public STUN.
set -euo pipefail
umask 077
HERE="$(cd "$(dirname "$0")" && pwd)"
export ARR_WORK="$(mktemp -d)"
export ARR_DESKTOP="$ARR_WORK/desktop"
export ARR_INVITE_SOURCE="$ARR_WORK/from-phone"
. "$HERE/lib.sh"
PHONE=""
finish() {
  if [ -n "$PHONE" ]; then kill -INT "$PHONE" 2>/dev/null || true; wait "$PHONE" || true; fi
  cleanup
  rm -rf "$WORK"
}
trap finish EXIT
trap 'exit 130' INT TERM
(cd "$ARR_DIR/../core" && go build -o "$DESKTOP" ./cmd/arr-desktop && go build -o "$WORK/phone" ./cmd/arr-phone)
cd "$WORK"
URL="ws://127.0.0.1:$PORT"
direct_to 127.0.0.1
relay_start
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/test/state")" = 404 ]
mkdir other
cp relay.key other/
if (cd "$RELAY_DIR" && node "$ARR_DIR/lan.mjs" 127.0.0.1 "$PORT" "$WORK/other") 2>/dev/null; then exit 1; fi
kill -0 "$RELAY_PID"
echo "PASS reserved routes blocked and occupied port refused without stopping incumbent"
mkdir Docs
head -c 2097152 /dev/urandom >Docs/file
mkfifo decision
exec 3<>decision
"$WORK/phone" --scope "Docs=$WORK/Docs" --p2p=false --relay "$URL" --invite-file "$ARR_INVITE_SOURCE" <decision > /dev/null 2>phone-terminal &
PHONE=$!
for i in $(seq 1 100); do [ ! -s "$ARR_INVITE_SOURCE" ] || break; sleep .1; done
read_invite
( for i in $(seq 1 300); do
    if grep -q 'Confirm the code' phone-terminal; then sleep 16; echo y >&3; exit; fi
    sleep .1
  done; echo n >&3 ) &
WATCHER=$!
desktop s1 --p2p=false --recover-all 2>terminal
wait "$WATCHER"
WATCHER=""
cmp Docs/file out-s1/Docs/file
grep -q 'CODE FOR THE PHONE OWNER' terminal
if grep -Eq 'CODE FOR THE PHONE OWNER|ARR1-|"sas"' s1.log s1.json; then exit 1; fi
[ "$(json_get s1 'r.ok && r.path.kind==="relay" && r.connect_ms>=16000')" = true ]
echo "PASS local forced relay after 16 s human wait, verified recursive copy, code excluded from reports"
cleanup
[ ! -e relay.key ] && [ ! -e invite.txt ] || exit 1
node -e 'require("net").createServer().listen(+process.argv[1],"127.0.0.1",function(){this.close()})' "$PORT"
echo "PASS port reusable after shutdown and transient files cleaned"
