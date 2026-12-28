# Shared functions for the R0.6 physical acceptance run (sourced, not run).
# Compatible with macOS /bin/bash 3.2. No secrets are printed: the relay key
# and the invite are written to files readable only by the current user and
# removed by cleanup().
#
# Overridable for the host rehearsal (rehearse-host.sh): ARR_WORK, ARR_DESKTOP,
# ARR_LAN_IP, ARR_RELAY_PORT, ARR_SCOPE, ARR_BIG_MIB, ARR_INVITE_SOURCE.

ARR_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORK="${ARR_WORK:-$HOME/arr-r06-acceptance}"
DESKTOP="${ARR_DESKTOP:-$ARR_DIR/arr-desktop-darwin-arm64}"
# relay-worker/ sits next to this script in the delivery package and one
# level up in the repository.
RELAY_DIR="${ARR_RELAY_DIR:-$ARR_DIR/relay-worker}"
[ -d "$RELAY_DIR" ] || RELAY_DIR="$(cd "$ARR_DIR/../relay-worker" 2>/dev/null && pwd || echo "$RELAY_DIR")"
PORT="${ARR_RELAY_PORT:-8787}"
SCOPE="${ARR_SCOPE:-ARR-Test}"
BIG_MIB="${ARR_BIG_MIB:-512}"
BIG="big-${BIG_MIB}MiB.bin"
RESULTS="$WORK/results.md"
RELAY_PID=""
WATCHER=""
# The relay listens only on this address (set to the Mac's Wi-Fi IPv4).
RELAY_BIND="${RELAY_BIND:-127.0.0.1}"

say()  { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
die()  { printf '\nSTOPPED: %s\n' "$*" >&2; exit 1; }

# record STEP RESULT DETAIL  -> one row in results.md
record() {
  printf '| %s | %s | %s |\n' "$1" "$2" "$(printf '%s' "$3" | tr '|\n' '/ ')" >> "$RESULTS"
  info "recorded: $1 = $2"
}

sha256_of() { if command -v shasum >/dev/null; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }

verify_delivery() {
  (cd "$ARR_DIR" && if command -v shasum >/dev/null; then shasum -a 256 -c SHA256SUMS; else sha256sum -c SHA256SUMS; fi)
}

lan_ip() {
  if [ -n "${ARR_LAN_IP:-}" ]; then echo "$ARR_LAN_IP"; return; fi
  local ip=""
  if command -v ipconfig >/dev/null; then
    for i in en0 en1 en2 en3 en4 en5 en6 en7 en8; do ip="$(ipconfig getifaddr "$i" 2>/dev/null || true)"; [ -n "$ip" ] && break; done
  fi
  [ -n "$ip" ] || ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  echo "$ip"
}

# direct_to IP: the test client and local checks must reach the LAN relay
# directly, never through an HTTP proxy configured in the environment.
direct_to() {
  local l="localhost,127.0.0.1,::1,$1"
  export NO_PROXY="${NO_PROXY:+$NO_PROXY,}$l" no_proxy="${no_proxy:+$no_proxy,}$l"
}

# Private IPv4 only: the debug app accepts ws:// for 10/8, 172.16/12, 192.168/16.
private_ipv4() {
  case "$1" in
    10.*|192.168.*) return 0 ;;
    172.1[6-9].*|172.2[0-9].*|172.3[0-1].*) return 0 ;;
  esac
  return 1
}

# make_test_files DIR: synthetic files only (random bytes, synthetic names).
make_test_files() {
  local d="$1/$SCOPE"
  mkdir -p "$d"
  local i n
  for i in $(seq 1 20); do
    n="$(printf 'IMG_%04d.jpg' "$i")"
    [ -f "$d/$n" ] || head -c $(( (200 + i * 37) * 1024 )) /dev/urandom > "$d/$n"
  done
  [ -f "$d/notes.txt" ] || printf 'Synthetic test file for Android Rescue Companion R0.6 acceptance.\n' > "$d/notes.txt"
  if [ ! -f "$d/$BIG" ] || [ "$(wc -c < "$d/$BIG" | tr -d ' ')" != "$((BIG_MIB * 1048576))" ]; then
    info "creating $BIG (synthetic, $BIG_MIB MiB) ..."
    head -c $((BIG_MIB * 1048576)) /dev/urandom > "$d/$BIG"
  fi
}

relay_install() {
  (cd "$RELAY_DIR" && node -e 'process.exit(require("miniflare/package.json").version===require("./package-lock.json").packages["node_modules/miniflare"].version?0:1)' 2>/dev/null) && return 0
  info "installing the local relay's pinned dependencies (npm ci, free, about 1-2 minutes) ..."
  (cd "$RELAY_DIR" && npm ci --no-audit --no-fund >"$WORK/npm-ci.log" 2>&1) || die "npm ci failed, see $WORK/npm-ci.log"
}

relay_start() {
  [ ! -e "$WORK/relay.key" ] || die "Another run owns this work folder"
  (umask 077; set -C; head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > "$WORK/relay.key")
  KEY_OWNED=1
  rm -f "$WORK/ready"
  (cd "$RELAY_DIR" && exec node "$ARR_DIR/lan.mjs" "$RELAY_BIND" "$PORT" "$WORK") >"$WORK/relay.log" 2>&1 &
  RELAY_PID=$!
  local t=0
  until [ "$(cat "$WORK/ready" 2>/dev/null || true)" = "$RELAY_PID" ]; do
    kill -0 "$RELAY_PID" 2>/dev/null || die "Relay unavailable. Check the port and relay.log"
    sleep 1; t=$((t + 1))
    [ "$t" -lt 45 ] || die "Local relay startup timed out"
  done
}

relay_stop() {
  [ -n "$RELAY_PID" ] || return 0
  kill "$RELAY_PID" 2>/dev/null || true
  wait "$RELAY_PID" 2>/dev/null || true
  RELAY_PID=""
}

cleanup() {
  [ -n "$WATCHER" ] && kill "$WATCHER" 2>/dev/null || true
  relay_stop
  if [ "${KEY_OWNED:-}" = 1 ]; then
    rm -f "$WORK/relay.key" "$WORK/ready"
    KEY_OWNED=0
  fi
  [ "${INVITE_OWNED:-}" != 1 ] || rm -f "$WORK/invite.txt"
}

# read_invite: from the clipboard (macOS) or ARR_INVITE_SOURCE (rehearsal).
read_invite() {
  local s
  if [ -n "${ARR_INVITE_SOURCE:-}" ]; then s="$(cat "$ARR_INVITE_SOURCE")"; else s="$(pbpaste 2>/dev/null || true)"; fi
  s="$(printf '%s' "$s" | tr -d ' \r\n\t')"
  case "$s" in
    ARR1-*|ARRP-*) ;;
    *) return 1 ;;
  esac
  printf '%s' "${s#ARR?-}" | grep -Eq '^[A-Za-z0-9_-]+$' || return 1
  # Each session has a new invite; refuse the previous one (only its hash is kept).
  local h; h="$(printf '%s' "$s" | { shasum -a 256 2>/dev/null || sha256sum; } | cut -c1-64)"
  if [ "$h" = "$(cat "$WORK/last-invite.sha" 2>/dev/null)" ]; then INVITE_REUSED=1; return 1; fi
  INVITE_REUSED=0
  printf '%s\n' "$h" > "$WORK/last-invite.sha"
  INVITE_OWNED=1
  (umask 077; printf '%s\n' "$s" > "$WORK/invite.txt")
}

# desktop NAME ARGS...: runs the test client from $WORK with a relative --out,
# so reports contain no home-directory paths. The code banner and logs go
# to the terminal. The code line is excluded from NAME.log.
desktop() {
  local name="$1"; shift
  local rc
  set +e
  (cd "$WORK" && "$DESKTOP" --relay "$URL" --invite-file invite.txt --relay-key-file relay.key --out "out-$name" "$@") \
    2>&1 >"$WORK/$name.json" | while IFS= read -r line; do
      printf '%s\n' "$line" >&2
      case "$line" in *"CODE FOR THE PHONE OWNER"*) ;; *) printf '%s\n' "$line";; esac
    done >"$WORK/$name.log"
  rc=${PIPESTATUS[0]}
  if ! node -e 'JSON.parse(require("fs").readFileSync(process.argv[1]))' "$WORK/$name.json" 2>/dev/null; then
    printf '{"event":"result","ok":false,"stage":"process","reason":"no_report","exit":%d}\n' "$rc" > "$WORK/$name.json"
    rc=1
  fi
  set -e
  return "$rc"
}

# report NAME: prints a summary of NAME.json; exit 0 if every download verified.
report() {
  node -e '
    const fs = require("fs");
    let r; try { r = JSON.parse(fs.readFileSync(process.argv[1], "utf8")); } catch { console.log("  no result report"); process.exit(2); }
    const d = r.downloads || [];
    const ok = d.length > 0 && d.every((x) => !x.error && x.result && x.result.verified);
    const paths = [...new Set((r.paths_used || []).map((p) => p.kind))].join("+") || "none";
    console.log(`  path: ${paths}; connect ${r.connect_ms} ms; files ${d.filter((x) => x.result && x.result.verified).length}/${d.length} verified`);
    for (const x of d) if (x.error) console.log(`  error: ${x.get}: ${x.error}`);
    const big = d.filter((x) => /big-/.test(x.get) && x.result && x.result.verified);
    for (const b of big) console.log(`  ${b.get}: ${b.mib_per_s.toFixed(1)} MiB/s, reconnects ${b.result.reconnects}, resumed from ${JSON.stringify(b.result.resumed_from)}`);
    if (r.list) console.log(`  listing: ${r.list.entries.length} entries${r.list.truncated ? " (truncated)" : ""}`);
    process.exit(ok ? 0 : 1);
  ' "$WORK/$1.json"
}

# json_get NAME EXPR: evaluates a JS expression over the report object r.
json_get() {
  node -e 'const r = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8")); console.log(eval(process.argv[2]));' "$WORK/$1.json" "$2" 2>/dev/null || echo ""
}

# partial_kb OUTDIR: KiB currently held in OUTDIR/.arr-partial (0 if absent).
partial_kb() {
  local v
  v="$(du -sk "$1/.arr-partial" 2>/dev/null | cut -f1 || true)"
  echo "${v:-0}"
}

# redact_evidence: replace the home directory in copied logs.
redact_evidence() {
  local f
  for f in "$@"; do [ -f "$f" ] && sed -i.bak "s#$HOME#~#g" "$f" && rm -f "$f.bak"; done
}

# ---- sessions: the same commands and checks for the device run and the host rehearsal ----
# Each *_check prints one detail line and returns 0 (pass) or 1 (fail).

# watch_partial OUTDIR KIB [REQUIRE_FILE] CALLBACK...: runs CALLBACK once OUTDIR holds
# at least KIB KiB of partial data (and REQUIRE_FILE exists, if not "-").
watch_partial() {
  local out="$1" kib="$2" req="$3"; shift 3
  ( cd "$WORK"
    while { [ "$req" != - ] && [ ! -f "$req" ]; } || [ "$(partial_kb "$out")" -lt "$kib" ]; do sleep 0.5; done
    date +%s > "$WORK/$out.now"; "$@" ) &
  WATCHER=$!
}

s1_run() {
  mkdir -p "$WORK/out-s1/$SCOPE"
  printf 'existing file on the Mac - must stay unchanged\n' > "$WORK/out-s1/$SCOPE/IMG_0002.jpg"
  sha256_of "$WORK/out-s1/$SCOPE/IMG_0002.jpg" > "$WORK/s1.planted"
  local gets=() i
  for i in $(seq 1 20); do gets+=(--get "$SCOPE:$(printf 'IMG_%04d.jpg' "$i")"); done
  S1_RC=0
  desktop s1 --list "$SCOPE:" "${gets[@]}" --get "$SCOPE:IMG_0001.jpg" --get "$SCOPE:notes.txt" --get "$SCOPE:$BIG" --lanes 4 || S1_RC=$?
}
s1_check() {
  local o="$WORK/out-s1/$SCOPE" sum
  sum="$(report s1 | tr '\n' ' ')"
  if [ "$S1_RC" = 0 ] && report s1 >/dev/null && [ "$(sha256_of "$o/IMG_0002.jpg")" = "$(cat "$WORK/s1.planted")" ] \
     && [ -f "$o/IMG_0002 (1).jpg" ] && [ -f "$o/IMG_0001 (1).jpg" ] \
     && [ "$(sha256_of "$o/$BIG")" = "$(sha256_of "$WORK/files/$SCOPE/$BIG")" ]; then
    echo "$sum; planted IMG_0002.jpg unchanged; copies saved as 'IMG_0002 (1).jpg' and 'IMG_0001 (1).jpg'"; return 0
  fi
  echo "exit $S1_RC; $sum"; return 1
}
s1_path() { json_get s1 '[...new Set(r.paths_used.map(p=>p.kind+" "+p.detail))].join(", ")'; }

# A9: a second computer (new key) with the same invite must be refused.
second_run() { SECOND_RC=0; desktop "$1" --list "$SCOPE:" --reconnect-window 15s || SECOND_RC=$?; }
second_check() { local reason; reason="$(json_get "$1" 'r.reason')"
  case "$1:$reason" in s3-late:expired|s1-second:certificate_refused|s1-second:not_approved) echo "$reason"; return 0;; esac
  echo "refusal not established ($reason)"; return 1; }

# A7: relay path, large file three times; CALLBACK runs once 20 MiB arrived.
s2_run() {
  watch_partial out-s2 20480 - "$@"
  S2_RC=0
  desktop s2 --p2p=false --get "$SCOPE:IMG_0003.jpg" --get "$SCOPE:$BIG" --get "$SCOPE:$BIG" --get "$SCOPE:$BIG" \
    --lanes 1 --reconnect-window 20s || S2_RC=$?
  S2_END="$(date +%s)"
  kill "$WATCHER" 2>/dev/null || true
  wait "$WATCHER" 2>/dev/null || true
  WATCHER=""
}
s2_check() {
  local rev path src bad=0 pub=0 f now
  rev="$(json_get s2 'r.downloads.filter(x=>/^revoked/.test(x.error||"")).length')"
  path="$(json_get s2 '[...new Set(r.paths_used.map(p=>p.kind))].join("+")')"
  src="$(sha256_of "$WORK/files/$SCOPE/$BIG")"
  for f in "$WORK/out-s2/$SCOPE"/big-*; do [ -f "$f" ] || continue; pub=$((pub + 1)); [ "$(sha256_of "$f")" = "$src" ] || bad=$((bad + 1)); done
  now="$(cat "$WORK/out-s2.now" 2>/dev/null || echo "$S2_END")"
  if [ "$S2_RC" != 0 ] && [ "${rev:-0}" -gt 0 ] && [ "$bad" = 0 ] && [ "$pub" -lt 3 ]; then
    echo "path $path; $pub complete copies before Stop, no partial file published; ended $((S2_END - now)) s after the prompt (includes reaction time)"; return 0
  fi
  echo "exit $S2_RC, files refused as revoked ${rev:-?}, published $pub, wrong hash $bad, path $path"; return 1
}
s2_relay_check() {
  local path; path="$(json_get s2 '[...new Set(r.paths_used.map(p=>p.kind))].join("+")')"
  if [ "$path" = relay ] && [ "$(sha256_of "$WORK/out-s2/$SCOPE/IMG_0003.jpg" 2>/dev/null)" = "$(sha256_of "$WORK/files/$SCOPE/IMG_0003.jpg")" ]; then
    echo "path $path, IMG_0003.jpg identical"; return 0
  fi
  echo "path ${path:-none}"; return 1
}

# A6 + A5-LAN: stay connected WAIT, copy the large file, then a second copy;
# CALLBACK runs once the first copy is saved and 20 MiB of the second arrived.
s3_run() {
  local wait="$1"; shift
  watch_partial out-s3 20480 "out-s3/$SCOPE/$BIG" "$@"
  S3_RC=0
  desktop s3 --wait-before "$wait" --get "$SCOPE:IMG_0004.jpg" --get "$SCOPE:$BIG" --get "$SCOPE:$BIG" \
    --lanes 1 --reconnect-window 180s || S3_RC=$?
  kill "$WATCHER" 2>/dev/null || true
  wait "$WATCHER" 2>/dev/null || true
  WATCHER=""
}
S3_BIG='r.downloads.filter(x=>/big-/.test(x.get)).sort((a,b)=>(a.result.saved_as||"").length-(b.result.saved_as||"").length)'
# A6 passes when the small file and the first large copy are verified with
# the screen off; the detail says whether the connection stayed up through
# the 5-minute wait (reconnects on the small file) and the first copy.
s3_a6_check() {
  local v; v="$(json_get s3 "const d=$S3_BIG, s=r.downloads.find(x=>/IMG_0004/.test(x.get)); (s&&s.result.verified&&d[0]&&d[0].result.verified)?'verified, '+d[0].mib_per_s.toFixed(1)+' MiB/s; connection '+((s.result.reconnects+d[0].result.reconnects)===0?'stayed up':'was re-established '+(s.result.reconnects+d[0].result.reconnects)+' time(s)')+' during the wait and first copy':'not verified'")"
  case "$v" in verified*) echo "$v"; return 0 ;; esac
  echo "exit $S3_RC; ${v:-no report}"; return 1
}
s3_a5_check() {
  local n; n="$(json_get s3 "const d=$S3_BIG; d[1]&&d[1].result.verified?d[1].result.reconnects:-1")"
  if [ "${n:--1}" -ge 1 ] 2>/dev/null; then
    echo "resumed and verified after $n reconnect(s); reconnect times (ns) $(json_get s3 "JSON.stringify(${S3_BIG}[1].result.reconnect_ns)")"; return 0
  fi
  echo "exit $S3_RC; second copy reconnects ${n:-?} (-1 = not verified, 0 = no interruption seen)"; return 1
}
