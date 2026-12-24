#!/usr/bin/env bash
# Single-host demonstration of Android Rescue Remote R0.2 with synthetic data.
# Starts the local relay (workerd), a simulated phone and a simulated desktop,
# then shows: approval with SAS, listing, a verified download, an interrupted
# and resumed 64 MiB download, no-clobber on a repeated download, a relay-only
# session, and owner revocation mid-transfer.
#
# Run from the prototype directory:   bash scripts/demo.sh
# Requirements: Go 1.25+, Node 20+, `npm ci` done in relay-worker/.
set -euo pipefail
cd "$(dirname "$0")/.."
go build -o bin/ ./cmd/...
W=$(mktemp -d)
PORT=${ARR_DEMO_PORT:-8787}
export WRANGLER_SEND_METRICS=false DO_NOT_TRACK=1 CI=1 XDG_CONFIG_HOME="$PWD/relay-worker/.wrangler-home"
mkdir -p "$XDG_CONFIG_HOME"
(cd relay-worker && exec ./node_modules/.bin/wrangler dev --local --port "$PORT" --ip 127.0.0.1 --inspector-port 0 \
   --persist-to "$W/relay-state" --var TEST_MODE:1 --log-level warn > "$W/relay.log" 2>&1) &
RELAY=$!
cleanup() { kill "$PHONE" 2>/dev/null || true; pkill -P "$RELAY" 2>/dev/null || true; kill "$RELAY" 2>/dev/null || true; rm -rf "$W"; }
trap cleanup EXIT
for _ in $(seq 1 120); do curl -sf "http://127.0.0.1:$PORT/healthz" >/dev/null && break; sleep 0.5; done
echo "== relay ready on ws://127.0.0.1:$PORT (local workerd; no Cloudflare account)"

start_phone() {
  ./bin/arr-phone --synthetic "$W/phone" --big-file-mib 64 --approve auto --relay "ws://127.0.0.1:$PORT" \
    --loopback --invite-file "$W/invite" "$@" > "$W/phone.out" 2> "$W/phone.err" &
  PHONE=$!
  for _ in $(seq 1 100); do [ -s "$W/invite" ] && break; sleep 0.05; done
}

summ() { python3 -c '
import json,re,sys
d=json.load(sys.stdin)
print("   path:", d["path"]["kind"], d["path"]["detail"], "| connect", d["connect_ms"], "ms | SAS", d["sas"], "| rtt ms", d["rtt_ms"][:3])
if "list" in d: print("   list:", [e["name"] for e in d["list"]["entries"]])
for x in d["downloads"]:
    r=x["result"]; print("   get %-28s verified=%s sha256=%s… %.1f MiB/s reconnects=%d resumed_from=%s saved_as=%s err=%s" % (x["get"], r["verified"], (r["sha256"] or "")[:16], x["mib_per_s"], r["reconnects"], r["resumed_from"], re.split(r"/recovered[0-9]*/", r["saved_as"])[-1] if r["saved_as"] else "-", x["error"] or "none"))
'; }

echo "== 1. phone owner starts a 30-minute session sharing DCIM, Documents and Bench"
start_phone
echo "   invite: $(cut -c1-48 "$W/invite")…  (shared by the owner out of band)"
echo "== 2. desktop connects (direct preferred), lists, downloads; a 64 MiB copy is cut at 40% and resumed;"
echo "      the photo is requested twice: the second copy gets a new name, the first is never overwritten"
./bin/arr-desktop --invite-file "$W/invite" --loopback --out "$W/recovered" --list DCIM:Camera \
  --get DCIM:Camera/IMG_0001.jpg --get Bench:big.bin --get DCIM:Camera/IMG_0001.jpg --interrupt-at 26843545 2> "$W/desk1.err" | summ
echo "== 3. a different desktop presents the same invite: refused (session is bound to the approved desktop)"
if ./bin/arr-desktop --invite-file "$W/invite" --loopback --out "$W/other" --get DCIM:Camera/IMG_0001.jpg > /dev/null 2> "$W/desk-other.err"; then
  echo "   UNEXPECTED: second desktop was accepted"; else echo "   refused: $(tail -1 "$W/desk-other.err" | cut -c1-110)"; fi
kill "$PHONE"; wait "$PHONE" 2>/dev/null || true; rm -f "$W/invite"

echo "== 4. relay-only session (as when UDP is blocked)"
start_phone
./bin/arr-desktop --invite-file "$W/invite" --p2p=false --out "$W/recovered2" --get Bench:big.bin 2> "$W/desk2.err" | summ
kill "$PHONE"; wait "$PHONE" 2>/dev/null || true; rm -f "$W/invite"

echo "== 5. owner taps Stop sharing 1.5 s into a slow transfer: access ends immediately"
# A 16 KiB relay window slows the phone's sending so revocation lands mid-transfer.
ARR_RELAY_WINDOW_KIB=16 start_phone --revoke-after 1500ms
./bin/arr-desktop --invite-file "$W/invite" --p2p=false --out "$W/recovered3" --get Bench:big.bin > "$W/desk3.out" 2> "$W/desk3.err" || true
if [ -s "$W/desk3.out" ]; then summ < "$W/desk3.out"; else echo "   desktop: $(tail -1 "$W/desk3.err")"; fi
grep -E "revoked|Stop sharing" "$W/phone.err" "$W/desk3.err" | sed 's/^/   /' | head -4
cat "$W/desk3.err" | sed "s/^/   desk: /" | tail -8
echo "   partial file published? $( [ -e "$W/recovered3/Bench/big.bin" ] && echo yes || echo no )"
python3 -c "import json;print(\"   phone bytes served before revocation:\", [json.loads(l) for l in open(\"$W/phone.out\") if \"stopped\" in l] or \"(phone still lingering)\")"
echo "== demo complete (synthetic data, single host, simulated endpoints)"
