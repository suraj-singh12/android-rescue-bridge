#!/bin/bash
# Android Rescue R0.8 · guided acceptance on an Apple Silicon Mac.
#   bash accept-r08.sh smoke        essential check, about 15 minutes
#   bash accept-r08.sh independent  phone on mobile data or elsewhere
#   bash accept-r08.sh fallback     UDP-blocking network: slow mailbox copy
#   bash accept-r08.sh wake         instant wake through a UnifiedPush app
#   bash accept-r08.sh reboot       recovery after restart and first unlock
#   bash accept-r08.sh unavailable  request while the phone is offline
#   bash accept-r08.sh extended     unattended check-ins and copies (hours)
#   bash accept-r08.sh rehearse     no phone: simulated phones on this Mac
#   bash accept-r08.sh status       show recorded results
#   bash accept-r08.sh export       one reviewed ZIP of all phase results
#   bash accept-r08.sh cleanup      remove synthetic files from the phone
# Repeat any phase to retry only that phase; passed phases are kept.
# No sudo, no global installs, no firewall change, no reboot by the script.
# Synthetic files only. macOS /bin/bash 3.2 compatible.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
PKG=com.androidrescue.remote.companion.r07
APK="$KIT/Companion-R08.apk"
DESKTOP="${ARR_DESKTOP:-$KIT/arr-desktop-darwin-arm64}"
SIM="${ARR_SIM:-$KIT/arr-r07-sim-darwin-arm64}"
ROOT="${ARR_ROOT:-$HOME/Android Rescue R07}"
ACC="$ROOT/acceptance"
STATE="$ACC/state"
FIX="$ACC/fixtures/ARR-R07-Test"
PHONE_DIR=/sdcard/Download/ARR-R07-Test
RUN="$ACC/run-$(date +%Y%m%d-%H%M%S)"
PHASE="${1:-menu}"

say()  { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
die()  { printf '\nSTOPPED: %s\n' "$*" >&2; exit 1; }
ask()  { printf '\n  → %s ' "$1"; read -r REPLY </dev/tty || REPLY=""; }
pause(){ ask "$1 Press Return when done."; }
sha()  { shasum -a 256 "$1" | cut -d' ' -f1; }
now()  { date +%s; }

mkdir -p "$STATE" "$RUN"
RESULTS="$RUN/results.md"
DIAG="$RUN/diagnostics.json"
printf '# Android Rescue R0.8 · %s · %s\n\nKit %s\n\n| Check | Result | Detail |\n|---|---|---|\n' \
  "$PHASE" "$(date '+%Y-%m-%d %H:%M')" "$(sha "$KIT/SHA256SUMS" | cut -c1-12)" > "$RESULTS"
DIAGS=""
record() {
  printf '| %s | %s | %s |\n' "$1" "$2" "$(printf '%s' "$3" | tr '|\n' '/ ')" >> "$RESULTS"
  printf '%s %s\n' "$1" "$2" >> "$STATE/history.txt"
  info "recorded: $1 = $2"
}
diag() { DIAGS="${DIAGS}${DIAGS:+,}\"$1\":$2"; }
finish() {
  printf '{%s}\n' "$DIAGS" > "$DIAG"
  (cd "$RUN" && /usr/bin/zip -q "R08-$PHASE-$(basename "$RUN").zip" results.md diagnostics.json) 2>/dev/null || true
  say "Results: $RESULTS"
  info "Share only the reviewed zip in $RUN. It has no file names, addresses, keys or invitations."
}
trap 'finish' EXIT

# ---- prerequisites -------------------------------------------------------

verify_kit() {
  (cd "$KIT" && shasum -a 256 -c SHA256SUMS >/dev/null) || die "Kit checksum mismatch. Download it again."
  [ "$(uname -s)/$(uname -m)" = Darwin/arm64 ] || [ -n "${ARR_ALLOW_HOST:-}" ] || die "Apple Silicon Mac required."
  "$DESKTOP" -h >/dev/null 2>&1 || die "macOS blocked the test client. Allow it in System Settings → Privacy & Security, then run again. Do not disable Gatekeeper."
}

ADB=""
find_adb() {
  if command -v adb >/dev/null 2>&1; then ADB="$(command -v adb)"; return; fi
  if [ -x "$ROOT/tools/platform-tools/adb" ]; then ADB="$ROOT/tools/platform-tools/adb"; return; fi
  say "Android platform tools are needed for installing the test app and synthetic files."
  ask "Download Google's platform tools into $ROOT/tools (about 15 MB, no admin rights)? [y/N]"
  [ "$REPLY" = y ] || die "Install Android platform tools, or answer y."
  mkdir -p "$ROOT/tools"
  /usr/bin/curl -fL --proto '=https' -o "$ROOT/tools/pt.zip" https://dl.google.com/android/repository/platform-tools-latest-darwin.zip
  (cd "$ROOT/tools" && /usr/bin/unzip -q -o pt.zip && rm pt.zip)
  ADB="$ROOT/tools/platform-tools/adb"
  /usr/bin/codesign --verify --strict "$ADB" 2>/dev/null || die "Downloaded adb failed signature verification."
  /usr/bin/codesign -dv "$ADB" 2>&1 | grep -q "Google" || die "Downloaded adb is not signed by Google."
}

phone() {
  local n
  n="$("$ADB" devices | awk 'NR>1 && $2=="device"' | wc -l | tr -d ' ')"
  [ "$n" = 1 ] || die "Connect exactly one test phone with USB debugging allowed for this Mac (found $n)."
  "$ADB" shell getprop ro.build.version.sdk | tr -d '\r'
}

HELPER=""
helper() {
  HELPER="$ROOT/device7-$(sha "$KIT/device7.swift" | cut -c1-12)"
  [ -x "$HELPER" ] && return
  xcrun --find swiftc >/dev/null 2>&1 || die "My Devices keeps keys in the macOS Keychain and needs Apple Command Line Tools. Run: xcode-select --install, then try again."
  xcrun swiftc "$KIT/device7.swift" -o "$ROOT/.helper.tmp" && mv "$ROOT/.helper.tmp" "$HELPER" || die "Keychain helper could not be built."
}

install_app() {
  local want have
  want="$(sha "$APK")"
  if [ -f "$STATE/apk.sha" ] && [ "$(cat "$STATE/apk.sha")" = "$want" ] && "$ADB" shell pm path "$PKG" | grep -q package:; then
    info "Companion R0.8 already installed from this kit."
    return
  fi
  info "Installing Companion R0.8 (updates R0.7 in place, keeping its pairing; R0.6 stays installed) ..."
  "$ADB" install -r "$APK" >/dev/null || die "Install failed. Do not uninstall any app holding real data."
  echo "$want" > "$STATE/apk.sha"
  record install PASS "Companion R0.8 debug installed"
}

fixtures() {
  mkdir -p "$FIX/Photos" "$FIX/Documents"
  local i
  if [ ! -f "$FIX/.done" ]; then
    info "Creating synthetic files ..."
    for i in $(seq 1 40); do head -c $(( (60 + i * 23) * 1024 )) /dev/urandom > "$FIX/Photos/IMG_$(printf %04d "$i").jpg"; done
    for i in $(seq 1 120); do head -c $(( 900 + i * 13 )) /dev/urandom > "$FIX/Documents/note-$(printf %03d "$i").txt"; done
    head -c $((96 * 1048576)) /dev/urandom > "$FIX/Documents/large-96MiB.bin"
    (cd "$FIX" && find . -type f ! -name .done ! -name SUMS | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) > "$ACC/fixtures/SUMS"
    touch "$FIX/.done"
  fi
  if [ "$("$ADB" shell "cat $PHONE_DIR/.sums 2>/dev/null" | tr -d '\r' | head -1)" != "$(sha "$ACC/fixtures/SUMS")" ]; then
    info "Copying synthetic files to the phone (once) ..."
    "$ADB" shell "mkdir -p $PHONE_DIR" >/dev/null
    "$ADB" push "$FIX/." "$PHONE_DIR/" >/dev/null
    sha "$ACC/fixtures/SUMS" | "$ADB" shell "cat > $PHONE_DIR/.sums"
  fi
}

# verify_copy DEST: every recovered fixture must hash-match.
verify_copy() {
  local dest="$1" ok=0 bad=0 f want got
  while read -r want f; do
    f="${f#./}"
    got=""
    [ -f "$dest/$f" ] && got="$(sha "$dest/$f")"
    if [ "$got" = "$want" ]; then ok=$((ok + 1)); else bad=$((bad + 1)); fi
  done < "$ACC/fixtures/SUMS"
  echo "$ok $bad"
}

device_id() {
  "$DESKTOP" --mode devices --keychain "$HELPER" 2>/dev/null | /usr/bin/python3 -c 'import json,sys
d=json.load(sys.stdin)["devices"]
print(d[0]["id"] if d else "")' 2>/dev/null || true
}

job_present() { ! "$ADB" shell cmd jobscheduler get-job-state "$PKG" 7001 2>/dev/null | tr -d '\r' | grep -qi "unknown"; }
unrestricted() { "$ADB" shell dumpsys deviceidle whitelist 2>/dev/null | tr -d '\r' | grep -q "$PKG"; }

# recover LABEL FILTER WAIT -> runs one Mac-side request and records it.
recover() {
  local label="$1" filter="$2" wait="$3" dest="$RUN/$label" t0 t1 out okbad extra="${4:-}"
  t0="$(now)"
  out="$("$DESKTOP" --mode recover --keychain "$HELPER" --device "$DEV" --filter "$filter" --wait "$wait" --out "$dest" $extra 2>>"$RUN/client.log" | tail -1 || true)"
  t1="$(now)"
  okbad="$(verify_copy "$dest/ARR-R07-Test" 2>/dev/null || echo "0 0")"
  printf '%s\n' "$out" | /usr/bin/python3 -c 'import json,sys
r=json.loads(sys.stdin.read() or "{}")
print(json.dumps({k:r.get(k) for k in ("ok","stage","totals","windows","connects","mailbox_files","wakes","portmaps","last_error")} | {"paths":[p.split(":")[0]+":"+p.split(":")[1].split("+")[0] if ":" in p else p for p in (r.get("paths") or [])]}))' > "$RUN/$label.json" 2>/dev/null || echo '{}' > "$RUN/$label.json"
  diag "$label" "$(cat "$RUN/$label.json" | sed "s/}\$/,\"seconds\":$((t1 - t0))}/")"
  if printf '%s' "$out" | grep -q '"ok":true'; then
    record "$label" PASS "$((t1 - t0)) s after request; verified files in this run: ${okbad% *}"
  else
    record "$label" FAIL "$(printf '%s' "$out" | sed -n 's/.*"stage":"\([a-z]*\)".*"reason":"\([^"]*\)".*/\1 · \2/p') after $((t1 - t0)) s"
  fi
}

# ---- phases ------------------------------------------------------------

smoke() {
  verify_kit
  say "Step 1 · Phone and test app"
  find_adb
  local sdk; sdk="$(phone)"
  [ "$sdk" -ge 31 ] || die "Android 12 or later is required."
  install_app
  fixtures
  helper
  say "Step 2 · Pair once (the only time you compare codes)"
  DEV="$(device_id)"
  if [ -z "$DEV" ]; then
    info "On the phone: open Companion → My Devices → Add trusted computer."
    info "Add folder → Download → ARR-R07-Test → Use this folder → Allow. Tap Start pairing and confirm your screen lock."
    info "Tap Copy, send the invitation to this Mac privately (for example Messages to yourself), then copy it here."
    pause "When the invitation is on this Mac's clipboard,"
    /usr/bin/pbpaste > "$RUN/.invite" && chmod 600 "$RUN/.invite"
    grep -q '^ARRP-' "$RUN/.invite" || die "The clipboard does not hold a My Devices invitation."
    "$DESKTOP" --mode pair --keychain "$HELPER" --invite-file "$RUN/.invite" --name "Test phone" 2>&1 | grep -v '^[0-9:]* ' || true
    rm -f "$RUN/.invite"; /usr/bin/pbcopy </dev/null
    DEV="$(device_id)"
    [ -n "$DEV" ] && record pairing PASS "codes compared by owner; Keychain record saved" || die "Pairing did not finish. Start again on the phone."
  else
    info "Using the phone already paired with this Mac."
  fi
  say "Step 3 · Turn on ongoing recovery (once)"
  info "On the phone: My Devices → Turn on ongoing recovery → confirm screen lock → Allow."
  info "Write down the emergency stop code, then tap I've saved it."
  info "Recommended: tap Battery settings → Battery → Unrestricted, so checks run while the phone sleeps."
  pause "When ongoing recovery shows On,"
  job_present && record "check-in scheduled" PASS "persisted JobScheduler job present" || record "check-in scheduled" FAIL "no Companion job in dumpsys jobscheduler"
  unrestricted && record "battery unrestricted" PASS "Companion is on the battery allowlist" || record "battery unrestricted" INFO "optimised: check-ins may wait for Android maintenance windows"
  say "Step 4 · Recover without touching the phone"
  info "Lock the phone and put it down. Do not open Companion. Leave USB connected or not, as you like."
  ask "Speed up with one forced check (adb, development only)? Answer n to wait for the natural schedule (up to about 20 minutes). [y/N]"
  local forced="$REPLY"
  ( sleep 5; [ "$forced" = y ] && "$ADB" shell cmd jobscheduler run -f "$PKG" 7001 >/dev/null 2>&1 || true ) &
  recover smoke-recover-all all 45m
  [ "$forced" = y ] && record "check-in trigger" INFO "forced once with adb" || record "check-in trigger" INFO "natural schedule"
  ask "Did you touch the phone during step 4? [y/N]"
  [ "$REPLY" = y ] && record "zero phone actions" FAIL "owner touched the phone" || record "zero phone actions" PASS "owner reports no interaction"
  ask "Did the phone show a 'Your Mac can copy files' notification with Stop while copying? [y/N]"
  [ "$REPLY" = y ] && record "visible indicator" PASS "notification with Stop observed" || record "visible indicator" FAIL "not observed"
  say "Step 5 · Stop on the phone"
  info "The Mac now asks for Documents again. When the phone shows the notification, tap Stop."
  ( sleep 5; [ "$forced" = y ] && "$ADB" shell cmd jobscheduler run -f "$PKG" 7001 >/dev/null 2>&1 || true ) &
  local out; out="$("$DESKTOP" --mode recover --keychain "$HELPER" --device "$DEV" --filter documents --wait 30m --out "$RUN/smoke-stop" 2>>"$RUN/client.log" | tail -1 || true)"
  printf '%s' "$out" | grep -q '"stage":"stopped"' && record "stop on phone" PASS "Mac reports stopped on the phone; nothing replaced" || record "stop on phone" FAIL "$(printf '%s' "$out" | sed -n 's/.*"stage":"\([a-z]*\)".*/\1/p')"
}

extended() {
  verify_kit; find_adb; phone >/dev/null; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  local hours="${ARR_HOURS:-6}" every="${ARR_EVERY_MIN:-45}" end i=0
  say "Unattended run for $hours h, one request every $every min"
  info "Unplug the phone, lock it and leave it alone. Keep this Mac awake and on power; this script keeps it awake."
  info "Each request waits for the phone's natural check-in. Nothing is forced."
  ask "Also simulate deep Doze with adb for the first request (needs USB, development only)? [y/N]"
  local doze="$REPLY"
  if [ "$doze" = y ]; then "$ADB" shell dumpsys battery unplug >/dev/null; "$ADB" shell dumpsys deviceidle force-idle >/dev/null; record "doze" INFO "forced idle with adb"; fi
  /usr/bin/caffeinate -i -w $$ &
  end=$(( $(now) + hours * 3600 ))
  while [ "$(now)" -lt "$end" ]; do
    i=$((i + 1))
    if [ $((i % 3)) = 0 ]; then recover "extended-$i-documents" documents 3h; else recover "extended-$i-photos" photos 3h; fi
    [ "$doze" = y ] && [ "$i" = 1 ] && { "$ADB" shell dumpsys deviceidle unforce >/dev/null 2>&1 || true; "$ADB" shell dumpsys battery reset >/dev/null 2>&1 || true; doze=n; }
    sleep $((every * 60))
  done
  info "Optional: export the phone's battery use for Companion (System Settings on the phone) and note it below."
  ask "Battery use reported for Companion over the run (for example 1%), or leave blank:"
  [ -n "$REPLY" ] && record "battery use" INFO "$REPLY (owner reading)"
}

independent() {
  verify_kit; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  say "Independent networks"
  info "Disconnect USB. On the phone turn Wi-Fi off and use mobile data. Keep this Mac on your home network (or the reverse)."
  info "Better still: take the phone to another place. Lock it and do not open Companion."
  pause "When the phone is on a different network,"
  ask "Which networks? (for example: phone Jio 5G, Mac home fibre)"
  record "networks" INFO "$REPLY"
  recover independent-photos photos 2h
  info "A FAIL with 'no direct path between these networks' is a real and expected limit for some carriers (see the guide)."
}

reboot_phase() {
  verify_kit; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  say "Restart and first unlock"
  info "Restart the phone yourself. When it starts, unlock it once with your PIN, then lock it and put it down."
  info "Do not open Companion."
  pause "After the first unlock,"
  local t0; t0="$(now)"
  recover reboot-photos photos 90m
  if find_adb && phone >/dev/null 2>&1; then job_present && record "job after restart" PASS "check-in job still scheduled" || record "job after restart" FAIL "job missing after restart"; fi
}

unavailable() {
  verify_kit; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  say "Phone unavailable when the Mac asks"
  info "Turn on airplane mode on the phone now."
  pause "When the phone is offline,"
  info "The Mac sends the request now. Wait at least 10 minutes, then turn airplane mode off. Do not open Companion."
  recover unavailable-documents documents 2h
}

rehearse() {
  verify_kit
  say "Rehearsal with simulated phones on this Mac (no phone, no internet)"
  [ -x "$SIM" ] || die "Simulator missing from the kit."
  local url
  "$SIM" --work "$RUN/sim" > "$RUN/sim.url" 2>"$RUN/sim.log" &
  local pid=$!
  sleep 2
  url="$(head -1 "$RUN/sim.url")"
  [ -n "$url" ] || die "Simulator did not start."
  /usr/bin/open "$url"
  info "A browser shows My Devices with a simulated phone. Try Quick Rescue, Browse folders and Add a phone (use $RUN/sim/invite.txt)."
  pause "When you have tried it,"
  kill "$pid" 2>/dev/null || true
  record rehearsal INFO "simulated phones only"
}

fallback_phase() {
  verify_kit; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  say "Slow mailbox fallback (only if you want to test it)"
  info "On the phone: My Devices → Slow fallback for small files → Allow slow fallback."
  info "Then put the phone on a network that blocks direct connections (for example a guest or office Wi-Fi), or leave it where independent failed."
  pause "When ready,"
  recover fallback-documents documents 3h --fallback
  info "Expect minutes, not seconds: about 16 MB every 3 hours within ntfy.sh's free limits. Large files wait for a direct connection."
}

wake_phase() {
  verify_kit; find_adb; phone >/dev/null; helper; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run smoke first."
  say "Instant wake (optional, no account)"
  info "Install the free ntfy app from Google Play or F-Droid on the phone. Open it once; no account is needed."
  info "In Companion: My Devices → Faster response → Instant wake. It should say 'On through ntfy'."
  pause "When it says On,"
  info "Unplug the phone so the 5-minute charging checks do not apply, lock it and put it down."
  ask "Wait 2 minutes before the request (lets the phone sleep). Press Return."
  local t0; t0="$(now)"
  recover wake-photos photos 30m
  diag wake_seconds "$(( $(now) - t0 ))"
  info "With instant wake the copy should start within about a minute; without it, up to 15–20 minutes."
}

export_all() {
  trap - EXIT
  local out="$ACC/R08-results-$(date +%Y%m%d-%H%M%S).zip"
  (cd "$ACC" && find . -name 'results.md' -o -name 'diagnostics.json' | /usr/bin/zip -q "$out" -@) && info "Combined reviewed results: $out" || info "No results yet."
  rm -rf "$RUN"
}

status() { [ -f "$STATE/history.txt" ] && cat "$STATE/history.txt" || echo "No results yet."; trap - EXIT; rm -rf "$RUN"; }

cleanup() {
  find_adb
  ask "Remove the synthetic folder ARR-R07-Test from the phone? Real files are not touched. [y/N]"
  [ "$REPLY" = y ] && "$ADB" shell "rm -rf $PHONE_DIR" && record cleanup PASS "synthetic folder removed"
  info "To end access: on the phone My Devices → Remove computer; on this Mac open My Devices → Forget this phone."
}

case "$PHASE" in
  smoke) smoke ;;
  extended) extended ;;
  independent) independent ;;
  reboot) reboot_phase ;;
  unavailable) unavailable ;;
  rehearse) rehearse ;;
  fallback) fallback_phase ;;
  wake) wake_phase ;;
  export) export_all ;;
  status) status ;;
  cleanup) cleanup ;;
  menu|*) trap - EXIT; rm -rf "$RUN"; sed -n '2,14p' "$0"; exit 0 ;;
esac
