#!/bin/bash
# Apple Silicon, Bash 3.2. Private scratch per attempt, verified fixtures across runs.
set -euo pipefail
umask 077
BASE="${ARR_WORK:-$HOME/arr-r06-acceptance}"
mkdir -p "$BASE"
export ARR_WORK="$(mktemp -d "$BASE/run-XXXXXXXX")"
. "$(cd "$(dirname "$0")" && pwd)/lib.sh"
cd "$WORK"
ADB="${ADB:-adb}"
PKG=com.androidrescue.remote.companion.debug
APK="$ARR_DIR/Companion-R06.apk"
MODE="${1:---resume}"
case "$MODE" in --resume|--full|--check) ;; *) die "Use --resume, --full or --check A7|A6|A5|A3";; esac
CHECK="${2:-}"
if [ "$MODE" = --check ]; then case "$CHECK" in A3|A7|A6|A5) ;; *) die "Choose A3, A7, A6 or A5";; esac; fi
printf '# R0.6 guided physical run\n\n| Check | Result | Detail |\n|---|---|---|\n' > "$RESULTS"
PHASE=preflight
finish_run() {
  local rc=$?
  trap - EXIT INT TERM
  set +e
  cleanup
  if [ "$rc" -ne 0 ]; then record "$PHASE" FAIL "runner stopped, exit $rc"; record "remaining checks" BLOCKED "prerequisite incomplete"; fi
  node "$ARR_DIR/evidence.mjs" && zip -q "R06-physical-${WORK##*/}.zip" results.md diagnostics.json && info "Share only $WORK/R06-physical-${WORK##*/}.zip"
  exit "$rc"
}
trap finish_run EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
say "Rescue Companion · R0.6     Private network evaluation"
[ "$(uname -s)/$(uname -m)" = Darwin/arm64 ] || die "Run on Apple Silicon."
for c in "$ADB" node npm shasum zip pbpaste; do command -v "$c" >/dev/null || die "Missing $c. See OWNER.md."; done
node -e 'let [a,b]=process.versions.node.split(".").map(Number);process.exit((a===22&&b>=19)||a>=24?0:1)' || die "Use Node 24 LTS or 22.19+ LTS."
verify_delivery >/dev/null || die "Kit checksum mismatch. Extract again."
"$DESKTOP" -h >/dev/null 2>&1 || die "Allow the verified desktop test client in Privacy & Security. Firewall settings stay unchanged."
record A11 PASS "Apple Silicon client launched"
[ "$("$ADB" devices | awk 'NR>1 && NF {n++} END {print n+0}')" = 1 ] && [ "$("$ADB" get-state)" = device ] || die "Connect one authorised test phone by USB."
export ANDROID_SERIAL="$("$ADB" get-serialno)"
[ -n "$ANDROID_SERIAL" ] && [ "$ANDROID_SERIAL" != unknown ] || die "Phone identity unavailable"
sdk="$("$ADB" shell getprop ro.build.version.sdk | tr -d '\r')"
[[ "$sdk" =~ ^[0-9]+$ ]] && [ "$sdk" -ge 31 ] || die "Android 12 or newer required."
record platform INFO "API $sdk"
IP="$(lan_ip)"
private_ipv4 "$IP" || die "Join the phone’s private Wi-Fi."
URL="ws://$IP:$PORT"; RELAY_BIND="$IP"; direct_to "$IP"
PHASE=installation
verify_apk() {
  local path
  path="$("$ADB" shell pm path "$PKG" | tr -d '\r' | sed -n '1s/^package://p')" || return 1
  [[ "$path" =~ ^/data/app/[A-Za-z0-9_./=+~-]+/base\.apk$ ]] || return 1
  [ "$("$ADB" shell sha256sum "$path" | awk '{print $1}')" = "$(sha256_of "$APK")" ]
}
if verify_apk; then info "Installed APK verified. Skipping installation."
else
  "$ADB" install -r "$APK" >/dev/null || die "Install failed. Check signature and storage. No uninstall attempted."
  verify_apk || die "Could not confirm the installed APK hash."
fi
PHASE=fixtures
# A previously verified, complete R0.5 synthetic set may be reused in place.
[ "$SCOPE" = ARR-Test ] && [ "$BIG_MIB" = 512 ] || die "Use default physical fixtures."
fixture_match() {
  local root="$1"
  [ -d "$root/$SCOPE" ] && [ -f "$root/$SCOPE/$BIG" ] || return 1
  [ "$(wc -c <"$root/$SCOPE/$BIG" | tr -d ' ')" = 536870912 ] || return 1
  [ "$(find "$root/$SCOPE" -mindepth 1 | wc -l | tr -d ' ')" = 22 ] || return 1
  (cd "$root/$SCOPE" && shasum -a 256 IMG_00??.jpg notes.txt "$BIG") > local.sums || return 1
  "$ADB" shell "cd /sdcard/$SCOPE && [ \"\$(ls -A | wc -l)\" = 22 ] && sha256sum IMG_00??.jpg notes.txt $BIG" 2>/dev/null | tr -d '\r' > phone.sums || return 1
  cmp -s local.sums phone.sums
}
if fixture_match "$BASE/files"; then SOURCE="$BASE/files"
elif fixture_match "$HOME/arr-r05-acceptance/files"; then SOURCE="$HOME/arr-r05-acceptance/files"
else
  "$ADB" shell test ! -e "/sdcard/$SCOPE" || die "ARR-Test exists but its hashes or contents differ. Move it aside in Files first."
  SOURCE="$BASE/files"
  [ ! -d "$SOURCE/$SCOPE" ] || [ -f "$BASE/generated" ] || die "Unrecognised fixture folder."
  make_test_files "$SOURCE"
  touch "$BASE/generated"
  "$ADB" shell mkdir "/sdcard/$SCOPE" >/dev/null
  "$ADB" push "$SOURCE/$SCOPE/." "/sdcard/$SCOPE/" >/dev/null
  fixture_match "$SOURCE" || die "Fixture verification failed."
fi
ln -s "$SOURCE" "$WORK/files"
record setup PASS "APK and 22 synthetic files verified by SHA-256"
STATE="$BASE/$( { printf '%s' "$ANDROID_SERIAL"; cat local.sums "$ARR_DIR/SHA256SUMS"; } | shasum -a 256 | cut -c1-40)"
mkdir -p "$STATE"
wanted() {
  case "$MODE" in
    --full) return 0 ;;
    --check) [ "$CHECK" = "$1" ] ;;
    --resume) [ "$1" != A3 ] && [ ! -f "$STATE/$1" ] ;;
  esac
}
todo=""
for check in A3 A7 A6 A5; do if wanted "$check"; then todo="$todo $check"; rm -f "$STATE/$check"; fi; done
[ -n "$todo" ] || { info "All targeted checks already passed for this build and phone."; exit 0; }
PHASE=relay
relay_install
relay_start
info "Run:$todo. No reboot. Keep this Mac awake."
info "On the phone choose connection settings, enter $URL and tap Done."
info "Choose only ARR-Test. Use 15 min. Allow notifications. Stop any previous session first."
begin_session() {
  PHASE="$1"
  say "$1 · $2"
  info "Start sharing. Send the new invite privately to this Mac and copy it."
  while true; do
    printf 'Press Return when copied. '; read -r _
    if read_invite && grep -q '^ARR1-' invite.txt; then break; fi
    info "Need a fresh assisted invite."
  done
  info "Compare both codes, tick only if identical, then Allow."
}
passed() { record "$1" PASS "$2"; touch "$STATE/$1"; }
blocked() { record "$1" BLOCKED "$2"; }
confirm() { local ans; printf '%s [y/N] ' "$1"; read -r ans; case "$ans" in y|Y|yes) return 0;; *) return 1;; esac; }
connected() { [ "$(json_get "$1" 'Boolean(r.path && r.connect_ms>=0)')" = true ]; }
failed_connect() {
  record "$1 connection" FAIL "$(json_get "$1" 'r.stage') / $(json_get "$1" 'r.reason')"
  info "Connection failed. Stop sharing on the phone. Use --check to retry."
}
now_stop() { printf '\n>>> NOW tap Stop sharing in the notification. <<<\n' >&2; }
now_wifi() { printf '\n>>> NOW turn Wi-Fi off, wait 10 seconds and turn it on. <<<\n' >&2; }
if wanted A3; then
  begin_session A3 "Direct recovery, comparison and second key"
  s1_run
  if connected s1; then
    if confirm "Countdown and Stop visible, codes matched and Allow required confirmation?"; then record A1-A2 PASS "owner observed"; else record A1-A2 FAIL "owner check"; fi
    if d="$(s1_check)" && [ "$(json_get s1 'r.path.kind')" = p2p ]; then passed A3 "23 verified direct copies and no overwrite"; else record A3 FAIL "Check direct path and hashes"; fi
    second_run s1-second
    if second_check s1-second >/dev/null && confirm "No second approval request appeared?"; then record A9 PASS "new key refused"; else record A9 FAIL "refusal unconfirmed"; fi
  else failed_connect s1; blocked A1-A3,A9 "no approved connection"; fi
  info "Stop sharing before the next check."
fi
if wanted A7; then
  begin_session A7 "Forced relay · wait for NOW before tapping Stop"
  s2_run now_stop
  if connected s2; then
    if s2_relay_check >/dev/null; then record relay PASS "small file verified"; else record relay FAIL "relay copy unverified"; fi
    if [ ! -f out-s2.now ]; then blocked A7 "transfer never reached the Stop prompt"
    elif s2_check >/dev/null && s2_relay_check >/dev/null && confirm "Did sharing end and the notification disappear?"; then passed A7 "revoked during relay transfer, no partial publication"
    else record A7 FAIL "revocation, relay or phone stop unconfirmed"; fi
  else failed_connect s2; blocked A7 "no approved connection"; blocked relay "transfer not reached"; fi
fi
if wanted A6 || wanted A5; then
  wait_time=0s
  if wanted A6; then wait_time=5m; fi
  begin_session "Network" "After approval lock the phone for $wait_time. If prompted, interrupt Wi-Fi only at NOW."
  if wanted A6 && wanted A5; then s3_run 5m now_wifi
  elif wanted A6; then
    S3_RC=0; desktop s3 --wait-before 5m --get "$SCOPE:IMG_0004.jpg" --get "$SCOPE:$BIG" --lanes 1 || S3_RC=$?
  else
    watch_partial out-s3 20480 - now_wifi
    S3_RC=0; desktop s3 --get "$SCOPE:$BIG" --lanes 1 --reconnect-window 180s || S3_RC=$?
    kill "$WATCHER" 2>/dev/null || true; wait "$WATCHER" 2>/dev/null || true; WATCHER=""
  fi
  if ! connected s3; then
    failed_connect s3
    if wanted A6; then blocked A6 "no approved connection"; fi
    if wanted A5; then blocked A5 "no approved connection"; fi
  else
    if wanted A6; then
      if s3_a6_check >/dev/null && confirm "Did the screen stay off through the wait and first copy?"; then passed A6 "small and large copies verified"; else record A6 FAIL "screen-off copy unconfirmed"; fi
    fi
    if wanted A5; then
      if [ ! -f out-s3.now ]; then blocked A5 "interruption point not reached"
      elif [ "$(json_get s3 'const x=r.downloads.at(-1).result; Boolean(x.verified && x.reconnects && x.resumed_from.some(n=>n>0))')" = true ] && confirm "Did you switch Wi-Fi off and on at NOW?"; then passed A5 "resumed from positive offset, verified"
      else record A5 FAIL "interruption or verified resume unconfirmed"; fi
    fi
  fi
fi
info "Tap Stop if still sharing. Keep the synthetic files for retries or delete ARR-Test after testing."
cat "$RESULTS"
if grep -Eq ' (FAIL|BLOCKED) ' "$RESULTS"; then info "Incomplete. Run --resume or --check A7, A6, A5 or A3."; fi
