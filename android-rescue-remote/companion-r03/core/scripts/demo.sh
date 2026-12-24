#!/usr/bin/env bash
# Single-host demonstration of the R0.3 Companion core with synthetic data.
# Runs the hardened relay locally (workerd, deployment disabled), the same Go
# core the Android app embeds (arr-phone, host directories instead of SAF)
# and the desktop test client (arr-desktop).
#
# Shows: admission-token relay, approval with SAS, direct ICE+QUIC path with
# 4 parallel lanes, relay-only path, resume after interruption, no-clobber,
# second desktop refused, owner Stop mid-transfer, relay refusing without a token.
#
# The per-IP rate limit is raised for the demo because phone and desktop
# share 127.0.0.1 here (defaults: 30/min, burst 10 per client IP).
#
# Run from core/:   bash scripts/demo.sh
# Needs: Go 1.25+, Node 20+, `npm ci` in ../relay-worker.
set -euo pipefail
cd "$(dirname "$0")/.."
go build -o bin/ ./cmd/...
W=$(mktemp -d)
PORT=${ARR_DEMO_PORT:-8787}
KEY=AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8   # local test key only
RW=../relay-worker
export WRANGLER_SEND_METRICS=false DO_NOT_TRACK=1 CI=1 XDG_CONFIG_HOME="$PWD/$RW/.wrangler-home"
mkdir -p "$XDG_CONFIG_HOME"
(cd $RW && exec ./node_modules/.bin/wrangler dev --local --port "$PORT" --ip 127.0.0.1 --inspector-port 0 \
   --persist-to "$W/relay-state" --var RELAY_ENABLED:1 --var TEST_MODE:1 --var RELAY_KEY:$KEY \
   --var RATE_LIMIT_PER_MIN:600 --var RATE_LIMIT_BURST:100 --log-level warn > "$W/relay.log" 2>&1) &
RELAY=$!
PHONE=
cleanup() { [ -n "$PHONE" ] && kill "$PHONE" 2>/dev/null || true; pkill -P "$RELAY" 2>/dev/null || true; kill "$RELAY" 2>/dev/null || true; rm -rf "$W"; }
trap cleanup EXIT
for _ in $(seq 1 120); do curl -sf "http://127.0.0.1:$PORT/healthz" >/dev/null && break; sleep 0.5; done
echo "== relay v0.3 ready on ws://127.0.0.1:$PORT (local workerd, no account; $(curl -s http://127.0.0.1:$PORT/healthz))"
export ARR_RELAY_KEY=$KEY   # the helper operates the relay and mints admission tokens

start_phone() {
  rm -f "$W/invite"
  ./bin/arr-phone --synthetic "$W/phone" --big-file-mib 64 --approve auto --relay "ws://127.0.0.1:$PORT" \
    --loopback --invite-file "$W/invite" "$@" > "$W/phone.out" 2> "$W/phone.err" &
  PHONE=$!
  for _ in $(seq 1 100); do [ -s "$W/invite" ] && break; sleep 0.05; done
}
stop_phone() { kill "$PHONE" 2>/dev/null || true; wait "$PHONE" 2>/dev/null || true; PHONE=; }

summ() { python3 -c '
import json,re,sys
d=json.load(sys.stdin)
print("   path:", d["path"]["kind"], d["path"]["detail"], "| connect", d["connect_ms"], "ms | SAS", d["sas"])
for x in d["downloads"]:
    r=x["result"]; print("   lane %d %-26s verified=%s %6.1f MiB/s reconnects=%d resumed_from=%s saved_as=%s %s" % (x["lane"], x["get"], r["verified"], x["mib_per_s"], r["reconnects"], r["resumed_from"], re.split(r"/recovered[0-9]*/", r["saved_as"])[-1] if r["saved_as"] else "-", x["error"] or ""))
'; }

echo "== 1. owner starts a session (DCIM, Documents, Bench); invite shared out of band"
start_phone
echo "   invite: $(cut -c1-40 "$W/invite")…"
echo "== 2. direct path, 4 lanes: 8 burst photos, a 64 MiB file cut at 40% and resumed, one photo twice (no-clobber);"
echo "      then a different desktop key tries the same invite"
G=""; for i in 1 2 3 4 5 6 7 8; do G="$G --get DCIM:Burst/BURST_000$i.jpg"; done
./bin/arr-desktop --invite-file "$W/invite" --loopback --out "$W/recovered" $G --get Bench:big.bin \
  --get DCIM:Camera/IMG_0001.jpg --get DCIM:Camera/IMG_0001.jpg --interrupt-at 26843545 2> "$W/desk1.err" | summ
if ./bin/arr-desktop --invite-file "$W/invite" --loopback --out "$W/other" --get DCIM:Camera/IMG_0001.jpg >/dev/null 2>"$W/desk-other.err"; then
  echo "   UNEXPECTED: a second desktop key was accepted"; else echo "   second desktop key refused: $(tail -1 "$W/desk-other.err" | cut -c1-100)"; fi
stop_phone

echo "== 3. relay-only session (as when UDP is blocked), admission token minted from the relay key"
start_phone
./bin/arr-desktop --invite-file "$W/invite" --p2p=false --out "$W/recovered2" --get Bench:big.bin 2> "$W/desk2.err" | summ
stop_phone

echo "== 4. a desktop without the relay key is refused by the relay (403 bad_token)"
start_phone
if ARR_RELAY_KEY= ./bin/arr-desktop --invite-file "$W/invite" --p2p=false --out "$W/x" --get Bench:big.bin --reconnect-window 3s >/dev/null 2>"$W/desk3.err"; then
  echo "   UNEXPECTED: accepted"; else echo "   refused: $(tail -1 "$W/desk3.err" | cut -c1-120)"; fi
stop_phone

echo "== 5. owner taps Stop 1.5 s into a slow relayed transfer"
ARR_RELAY_WINDOW_KIB=16 start_phone --revoke-after 1500ms
./bin/arr-desktop --invite-file "$W/invite" --p2p=false --out "$W/recovered3" --get Bench:big.bin > "$W/desk4.out" 2> "$W/desk4.err" || true
summ < "$W/desk4.out" || true
grep -E "Stop sharing|revoked" "$W/phone.err" | head -2 | sed 's/^/   phone: /'
echo "   partial file published? $( [ -e "$W/recovered3/Bench/big.bin" ] && echo yes || echo no )"
stop_phone
echo "== demo complete (synthetic data, single host, Go core on host directories; not an Android device)"
