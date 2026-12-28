#!/bin/bash
# Android Rescue R0.9 · guided acceptance on an Apple Silicon Mac.
#   bash accept-r09.sh smoke        essential check, about 10 minutes (phone optional)
#   bash accept-r09.sh saved        saved copy, then recover with the phone switched off
#   bash accept-r09.sh offmac       also keep an encrypted copy on a USB drive or NAS folder
#   bash accept-r09.sh providers    optional: install Syncthing and rclone for Android Rescue
#   bash accept-r09.sh syncthing    optional: continuous copies with Syncthing-Fork on the phone
#   bash accept-r09.sh cloud        optional: off-Mac copy to storage you already have (rclone)
#   bash accept-r09.sh install      optional: install Companion R0.9 beside R0.8
#   bash accept-r09.sh independent | wake | reboot | unavailable | extended | fallback   (as R0.8)
#   bash accept-r09.sh rehearse     no phone: simulated phones in the browser
#   bash accept-r09.sh rehearse-saved   no phone: automatic saved-copy check (2 minutes)
#   bash accept-r09.sh status | export | cleanup
# Repeat any phase to retry only that phase; passed phases are kept.
# No sudo, no global installs, no firewall change, no reboot by the script.
# Synthetic files only. macOS /bin/bash 3.2 compatible.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
PKG9=com.androidrescue.remote.companion.r09
PKG8=com.androidrescue.remote.companion.r07
APK="$KIT/Companion-R09.apk"
DESKTOP="${ARR_DESKTOP:-$KIT/arr-desktop-darwin-arm64}"
SIM="${ARR_SIM:-$KIT/arr-r07-sim-darwin-arm64}"
# The data folder and Keychain items stay those of R0.7/R0.8, so an
# existing pairing keeps working without touching the phone.
ROOT="${ARR_ROOT:-$HOME/Android Rescue R07}"
TOOLS="$ROOT/tools"
ACC="$ROOT/acceptance-r09"
STATE="$ACC/state"
FIX="$ACC/fixtures/ARR-R07-Test"
OLDFIX="$ROOT/acceptance/fixtures"
PHONE_DIR=/sdcard/Download/ARR-R07-Test
RUN="$ACC/run-$(date +%Y%m%d-%H%M%S)"
PHASE="${1:-menu}"
# Pinned engines (official releases; SHA-256 from each project's signed sums).
RESTIC_VER=0.20.0
RESTIC_BZ2_SHA=0962c515acd9fb6937a658e9d8505200f72a6a0c6a2d334c0290b8002377dfb7
RESTIC_BIN_SHA=9263cc41641f056b32a09ac133974bed8359d3310d2f42f9e9e46b19760d80bf
ST_VER=v2.2.0
ST_ZIP_SHA=03b1a6e64ee32d953d3f4739e6e5134eb8ad6595045a55c1961427e47f3b73c4
RCLONE_VER=v1.76.1
RCLONE_ZIP_SHA=f8a11796fca19cf93e8f2ea9975c63ce976b48975af3f3ccf734441479eac292

say()  { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
die()  { printf '\nSTOPPED: %s\n' "$*" >&2; exit 1; }
ask()  { printf '\n  → %s ' "$1"; read -r REPLY </dev/tty || REPLY=""; }
pause(){ ask "$1 Press Return when done."; }
sha()  { shasum -a 256 "$1" | cut -d' ' -f1; }
now()  { date +%s; }
json() { /usr/bin/python3 -c "import json,sys
try: d=json.loads(sys.stdin.read().strip().splitlines()[-1])
except Exception: d={}
v=d
for k in sys.argv[1].split('.'):
    v=v.get(k) if isinstance(v,dict) else None
print('' if v is None else (json.dumps(v) if isinstance(v,(dict,list,bool)) else v))" "$1"; }

mkdir -p "$STATE" "$RUN" "$TOOLS"
RESULTS="$RUN/results.md"
DIAG="$RUN/diagnostics.json"
printf '# Android Rescue R0.9 · %s · %s\n\nKit %s\n\n| Check | Result | Detail |\n|---|---|---|\n' \
  "$PHASE" "$(date '+%Y-%m-%d %H:%M')" "$(sha "$KIT/SHA256SUMS" | cut -c1-12)" > "$RESULTS"
DIAGS=""
record() {
  printf '| %s | %s | %s |\n' "$1" "$2" "$(printf '%s' "$3" | tr '|\n' '/ ')" >> "$RESULTS"
  printf '%s %s %s\n' "$(date +%F)" "$1" "$2" >> "$STATE/history.txt"
  info "recorded: $1 = $2"
}
diag() { DIAGS="${DIAGS}${DIAGS:+,}\"$1\":$2"; }
SIMPID=""
finish() {
  [ -n "$SIMPID" ] && kill "$SIMPID" 2>/dev/null || true
  printf '{%s}\n' "$DIAGS" > "$DIAG"
  (cd "$RUN" && /usr/bin/zip -q "R09-$PHASE-$(basename "$RUN").zip" results.md diagnostics.json) 2>/dev/null || true
  say "Results: $RESULTS"
  info "Share only the reviewed zip in $RUN. It has no file names, addresses, keys, codes or invitations."
}
trap 'finish' EXIT

# ---- prerequisites -------------------------------------------------------

verify_kit() {
  (cd "$KIT" && shasum -a 256 -c SHA256SUMS >/dev/null) || die "Kit checksum mismatch. Download it again."
  [ "$(uname -s)/$(uname -m)" = Darwin/arm64 ] || [ -n "${ARR_ALLOW_HOST:-}" ] || die "Apple Silicon Mac required."
  "$DESKTOP" -h >/dev/null 2>&1 || die "macOS blocked the test client. Allow it in System Settings → Privacy & Security, then run again. Do not disable Gatekeeper."
}

# restic: a verified copy in tools/ is reused; otherwise the kit's copy;
# if macOS blocks that, the official release is downloaded and checked.
RESTIC=""
find_restic() {
  if [ -x "$TOOLS/restic" ] && [ "$(sha "$TOOLS/restic")" = "$RESTIC_BIN_SHA" ]; then RESTIC="$TOOLS/restic"; return; fi
  if "$KIT/restic-darwin-arm64" version >/dev/null 2>&1; then RESTIC="$KIT/restic-darwin-arm64"; return; fi
  say "macOS blocked the restic program in the kit."
  ask "Download restic $RESTIC_VER from GitHub into $TOOLS (about 12 MB, checked against its published SHA-256)? [y/N]"
  [ "$REPLY" = y ] || die "Allow restic-darwin-arm64 in System Settings → Privacy & Security, or answer y."
  /usr/bin/curl -fL --proto '=https' -o "$TOOLS/restic.bz2" "https://github.com/restic/restic/releases/download/v$RESTIC_VER/restic_${RESTIC_VER}_darwin_arm64.bz2"
  [ "$(sha "$TOOLS/restic.bz2")" = "$RESTIC_BZ2_SHA" ] || { rm -f "$TOOLS/restic.bz2"; die "restic download failed its checksum."; }
  /usr/bin/bunzip2 -f "$TOOLS/restic.bz2" && chmod 755 "$TOOLS/restic"
  [ "$(sha "$TOOLS/restic")" = "$RESTIC_BIN_SHA" ] || die "restic failed its checksum after unpacking."
  RESTIC="$TOOLS/restic"
}

ADB=""
find_adb() {
  if command -v adb >/dev/null 2>&1; then ADB="$(command -v adb)"; return; fi
  if [ -x "$TOOLS/platform-tools/adb" ]; then ADB="$TOOLS/platform-tools/adb"; return; fi
  say "Android platform tools are needed for the synthetic files on the phone."
  ask "Download Google's platform tools into $TOOLS (about 15 MB, no admin rights)? [y/N]"
  [ "$REPLY" = y ] || die "Install Android platform tools, or answer y."
  /usr/bin/curl -fL --proto '=https' -o "$TOOLS/pt.zip" https://dl.google.com/android/repository/platform-tools-latest-darwin.zip
  (cd "$TOOLS" && /usr/bin/unzip -q -o pt.zip && rm pt.zip)
  ADB="$TOOLS/platform-tools/adb"
  /usr/bin/codesign --verify --strict "$ADB" 2>/dev/null || die "Downloaded adb failed signature verification."
  /usr/bin/codesign -dv "$ADB" 2>&1 | grep -q "Google" || die "Downloaded adb is not signed by Google."
}

phone_count() { "$ADB" devices 2>/dev/null | awk 'NR>1 && $2=="device"' | wc -l | tr -d ' '; }
phone() {
  [ "$(phone_count)" = 1 ] || die "Connect exactly one test phone with USB debugging allowed for this Mac (found $(phone_count))."
  "$ADB" shell getprop ro.build.version.sdk | tr -d '\r'
}
PKG=""
pick_pkg() {
  PKG=""
  "$ADB" shell pm path "$PKG9" 2>/dev/null | grep -q package: && PKG="$PKG9"
  [ -z "$PKG" ] && "$ADB" shell pm path "$PKG8" 2>/dev/null | grep -q package: && PKG="$PKG8"
  return 0
}

HELPER=""; VHELPER=""
build_helper() { # NAME.swift -> path
  local src="$KIT/$1.swift" out="$ROOT/$1-$(sha "$KIT/$1.swift" | cut -c1-12)"
  if [ ! -x "$out" ]; then
    xcrun --find swiftc >/dev/null 2>&1 || die "Android Rescue keeps keys in the macOS Keychain and needs Apple Command Line Tools. Run: xcode-select --install, then try again."
    xcrun swiftc "$src" -o "$ROOT/.helper.tmp" && mv "$ROOT/.helper.tmp" "$out" || die "Keychain helper $1 could not be built."
  fi
  printf '%s' "$out"
}
helpers() { HELPER="$(build_helper device7)"; VHELPER="$(build_helper vault9)"; }
D() { "$DESKTOP" --keychain "$HELPER" --vault-keychain "$VHELPER" --restic "$RESTIC" --root "$ROOT" "$@"; }

keychain_selftest() {
  printf 'arr-selftest-%s' "$RANDOM" > "$RUN/.st" && chmod 600 "$RUN/.st"
  "$VHELPER" put selftest < "$RUN/.st" && [ "$("$VHELPER" get selftest | cat)" = "$(cat "$RUN/.st")" ] && "$VHELPER" delete selftest \
    && record "keychain for saved-copy keys" PASS "store, read and delete of a test item" \
    || record "keychain for saved-copy keys" FAIL "the helper could not use the Keychain (unlock the Mac and allow access)"
  rm -f "$RUN/.st"
}

fixtures() {
  # Reuse the R0.8 synthetic files if present, so the phone copy is not repeated.
  if [ -f "$OLDFIX/SUMS" ] && [ -d "$OLDFIX/ARR-R07-Test" ]; then FIX="$OLDFIX/ARR-R07-Test"; SUMS="$OLDFIX/SUMS"; else SUMS="$ACC/fixtures/SUMS"; fi
  mkdir -p "$FIX/Photos" "$FIX/Documents"
  local i
  if [ ! -f "$SUMS" ]; then
    info "Creating synthetic files ..."
    for i in $(seq 1 40); do head -c $(( (60 + i * 23) * 1024 )) /dev/urandom > "$FIX/Photos/IMG_$(printf %04d "$i").jpg"; done
    for i in $(seq 1 120); do head -c $(( 900 + i * 13 )) /dev/urandom > "$FIX/Documents/note-$(printf %03d "$i").txt"; done
    head -c $((96 * 1048576)) /dev/urandom > "$FIX/Documents/large-96MiB.bin"
    (cd "$FIX" && find . -type f ! -name .done ! -name SUMS | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) > "$SUMS"
  fi
  if [ "$("$ADB" shell "cat $PHONE_DIR/.sums 2>/dev/null" | tr -d '\r' | head -1)" != "$(sha "$SUMS")" ]; then
    info "Copying synthetic files to the phone (once) ..."
    "$ADB" shell "mkdir -p $PHONE_DIR" >/dev/null
    "$ADB" push "$FIX/." "$PHONE_DIR/" >/dev/null
    sha "$SUMS" | "$ADB" shell "cat > $PHONE_DIR/.sums"
  fi
}

# verify_copy DEST SUMS: every fixture must hash-match.
verify_copy() {
  local dest="$1" ok=0 bad=0 f want got
  while read -r want f; do
    f="${f#./}"; got=""
    [ -f "$dest/$f" ] && got="$(sha "$dest/$f")"
    if [ "$got" = "$want" ]; then ok=$((ok + 1)); else bad=$((bad + 1)); fi
  done < "$2"
  echo "$ok $bad"
}

device_id() {
  "$DESKTOP" --mode devices --keychain "$HELPER" --root "$ROOT" 2>/dev/null | /usr/bin/python3 -c 'import json,sys
d=json.load(sys.stdin)["devices"]
print(d[-1]["id"] if d else "")' 2>/dev/null || true
}
job_present() { ! "$ADB" shell cmd jobscheduler get-job-state "$PKG" 7001 2>/dev/null | tr -d '\r' | grep -qi "unknown"; }
unrestricted() { "$ADB" shell dumpsys deviceidle whitelist 2>/dev/null | tr -d '\r' | grep -q "$PKG"; }
force_checkin() { [ "${FORCED:-n}" = y ] && ( sleep 5; "$ADB" shell cmd jobscheduler run -f "$PKG" 7001 >/dev/null 2>&1 || true ) & }

# recover LABEL FILTER WAIT [extra] -> one live Mac-side request (as R0.8).
recover() {
  local label="$1" filter="$2" wait="$3" dest="$RUN/$label" t0 t1 out okbad extra="${4:-}"
  t0="$(now)"
  out="$("$DESKTOP" --mode recover --keychain "$HELPER" --root "$ROOT" --device "$DEV" --filter "$filter" --wait "$wait" --out "$dest" $extra 2>>"$RUN/client.log" | tail -1 || true)"
  t1="$(now)"
  okbad="$(verify_copy "$dest/ARR-R07-Test" "$SUMS" 2>/dev/null || echo "0 0")"
  diag "$label" "{\"ok\":$(printf '%s' "$out" | grep -q '"ok":true' && echo true || echo false),\"seconds\":$((t1 - t0))}"
  if printf '%s' "$out" | grep -q '"ok":true'; then
    record "$label" PASS "$((t1 - t0)) s after request; verified files: ${okbad% *}"
  else
    record "$label" FAIL "$(printf '%s' "$out" | json stage) · $(printf '%s' "$out" | json reason) after $((t1 - t0)) s"
  fi
}

# ---- saved copies with a simulated phone (no phone, no internet) ----------

sim_rehearsal() {
  say "Saved copies with a simulated phone (automatic, about 2 minutes)"
  [ -x "$SIM" ] || die "Simulator missing from the kit."
  local W="$RUN/sim" url base t0 code out snap sums okbad
  mkdir -p "$W"
  "$SIM" --work "$W" --interval 3s --restic "$RESTIC" --dead-file "$W/DEAD" --second-offline=false > "$W/url" 2>"$W/log" &
  SIMPID=$!
  for _ in 1 2 3 4 5 6 7 8 9 10; do sleep 1; [ -s "$W/url" ] && break; done
  url="$(head -1 "$W/url")"; base="${url%%/?t=*}"
  [ -n "$url" ] || die "Simulator did not start."
  local C=(-s -b "$W/cj" -c "$W/cj" -H "Origin: $base")
  /usr/bin/curl -s -c "$W/cj" -L "$url" -o /dev/null
  t0="$(now)"
  code="$(/usr/bin/curl "${C[@]}" -X POST "$base/api/saved/enable" -d '{"policy":"1y"}' | json code)"
  [ -n "$code" ] && record "sim: turn on saved copies" PASS "recovery code shown once" || { record "sim: turn on saved copies" FAIL "no code"; return; }
  local dev; dev="$(/usr/bin/curl "${C[@]}" "$base/api/state" | /usr/bin/python3 -c 'import json,sys;print([d["id"] for d in json.load(sys.stdin)["devices"] if d["name"].startswith("Pixel")][0])')"
  /usr/bin/curl "${C[@]}" -X POST "$base/api/jobs" -d "{\"device\":\"$dev\",\"kind\":\"backup\",\"filter\":\"all\"}" >/dev/null
  local i last=""
  for i in $(seq 1 90); do
    sleep 2
    last="$(/usr/bin/curl "${C[@]}" "$base/api/state" | /usr/bin/python3 -c 'import json,sys
d=[x for x in json.load(sys.stdin)["devices"] if x["name"].startswith("Pixel")][0].get("saved") or {}
print(d.get("last_verified",""))')"
    [ -n "$last" ] && break
  done
  [ -n "$last" ] && record "sim: automatic saved copy and test recovery" PASS "$(( $(now) - t0 )) s" || { record "sim: automatic saved copy" FAIL "no verified saved copy after 3 minutes"; return; }
  (cd "$W/phone" && find DCIM Documents -type f | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) > "$W/SUMS"
  touch "$W/DEAD"; rm -rf "$W/phone"
  snap="$(/usr/bin/curl "${C[@]}" "$base/api/devices/$dev/saved" | /usr/bin/python3 -c 'import json,sys;print(json.load(sys.stdin)["versions"][0]["id"])')"
  t0="$(now)"
  /usr/bin/curl "${C[@]}" -X POST "$base/api/devices/$dev/restore" -d "{\"source\":\"mac\",\"snapshot\":\"$snap\"}" >/dev/null
  local dest=""
  for i in $(seq 1 60); do
    sleep 2
    dest="$(/usr/bin/curl "${C[@]}" "$base/api/state" | /usr/bin/python3 -c 'import json,sys
j=[x for x in json.load(sys.stdin)["jobs"] if x["kind"]=="restore" and x["phase"]=="complete"]
print(j[0]["dest"] if j else "")')"
    [ -n "$dest" ] && break
  done
  okbad="$(verify_copy "$dest" "$W/SUMS")"
  [ "${okbad#* }" = 0 ] && [ "${okbad% *}" -gt 0 ] && record "sim: recover with the phone gone" PASS "${okbad% *} files verified in $(( $(now) - t0 )) s" \
    || record "sim: recover with the phone gone" FAIL "verified ${okbad% *}, wrong or missing ${okbad#* }"
  printf '%s' "$code" > "$W/.code"
  out="$("$DESKTOP" --mode restore --repo "$W/Android Rescue R07/Saved copies" --recovery-code-file "$W/.code" --restic "$RESTIC" --out "$W/newmac" 2>/dev/null | tail -1 || true)"
  rm -f "$W/.code"
  okbad="$(verify_copy "$W/newmac" "$W/SUMS")"
  [ "${okbad#* }" = 0 ] && [ "${okbad% *}" -gt 0 ] && record "sim: new computer with only the recovery code" PASS "${okbad% *} files verified" \
    || record "sim: new computer with only the recovery code" FAIL "$(printf '%s' "$out" | json reason)"
  kill "$SIMPID" 2>/dev/null || true; SIMPID=""
}

# ---- saved copies with the real phone ------------------------------------

paired_or_pair() {
  DEV="$(device_id)"
  [ -n "$DEV" ] && { info "Using the phone already paired with this Mac (no phone setup needed)."; return; }
  say "Pair once (the only time you compare codes)"
  info "On the phone: open Companion → My Devices → Add trusted computer. Add folder → Download → ARR-R07-Test → Use this folder → Allow."
  info "Tap Start pairing, confirm your screen lock, tap Copy and send the invitation to this Mac privately."
  pause "When the invitation is on this Mac's clipboard,"
  /usr/bin/pbpaste > "$RUN/.invite" && chmod 600 "$RUN/.invite"
  grep -q '^ARRP-' "$RUN/.invite" || die "The clipboard does not hold a My Devices invitation."
  "$DESKTOP" --mode pair --keychain "$HELPER" --root "$ROOT" --invite-file "$RUN/.invite" --name "Test phone" 2>&1 | grep -v '^[0-9:]* ' || true
  rm -f "$RUN/.invite"; /usr/bin/pbcopy </dev/null
  DEV="$(device_id)"
  [ -n "$DEV" ] && record pairing PASS "codes compared by owner" || die "Pairing did not finish. Start again on the phone."
  info "On the phone: My Devices → Turn on ongoing recovery → Allow. Write down the emergency stop code."
  pause "When ongoing recovery shows On,"
}

saved_on() {
  if [ -f "$STATE/saved-on" ] && D --mode saved --device "$DEV" >/dev/null 2>&1; then info "Saved copies are already on for this Mac."; return; fi
  say "Turn on saved copies on this Mac (once)"
  D --mode saved-on --policy 1y 2>"$RUN/.saved-on" | tail -1 > "$RUN/saved-on.json" || true
  local code; code="$(sed -n 's/.*RECOVERY CODE: *//p' "$RUN/.saved-on" | tr -d ' ')"
  rm -f "$RUN/.saved-on"
  [ -n "$code" ] || die "Saved copies could not be turned on: $(json error < "$RUN/saved-on.json")"
  printf '\n    RECOVERY CODE:  %s\n\n' "$code"
  info "Write it down on paper. It opens the saved copies on any computer, even without this Mac. It is not stored."
  printf '%s' "$code" > "$STATE/.code-for-test" && chmod 600 "$STATE/.code-for-test"
  info "(For the 'new computer' check only, the kit keeps it until that check passes, then deletes it.)"
  touch "$STATE/saved-on"
  record "saved copies on" PASS "encrypted folder on this Mac; key in the Keychain"
}

saved_phase() {
  verify_kit; find_restic; find_adb; phone >/dev/null; pick_pkg; helpers
  [ -n "$PKG" ] || die "Companion R0.8 or R0.9 is not installed. Run the R0.8 smoke first, or: bash accept-r09.sh install"
  fixtures; paired_or_pair; saved_on
  say "Automatic copy becomes a saved copy"
  info "On the phone (once): My Devices → Keep a copy on my Mac → Allow scheduled copies. Wi-Fi only is fine."
  pause "When scheduled copies are allowed,"
  ask "Speed up with one forced check (adb, development only)? Answer n to wait for the natural schedule (up to about 20 minutes). [y/N]"
  FORCED="$REPLY"; force_checkin
  local t0 out; t0="$(now)"
  out="$(D --mode backup --device "$DEV" --wait 45m 2>>"$RUN/client.log" | tail -1 || true)"
  diag backup "{\"seconds\":$(( $(now) - t0 )),\"ok\":$(printf '%s' "$out" | grep -q '"ok":true' && echo true || echo false)}"
  if [ "$(printf '%s' "$out" | json saved.ok)" = true ] && [ "$(printf '%s' "$out" | json saved.verified)" = true ]; then
    record "saved copy from the phone" PASS "$(printf '%s' "$out" | json saved.files) files in $(( $(now) - t0 )) s; test recovery passed"
  else
    record "saved copy from the phone" FAIL "$(printf '%s' "$out" | json stage) $(printf '%s' "$out" | json reason) $(printf '%s' "$out" | json saved.error)"
    return
  fi
  [ "$PKG" = "$PKG9" ] && { ask "Does Companion R0.9 show 'Last copy checked on your Mac' under Keep a copy on my Mac? [y/N]"; [ "$REPLY" = y ] && record "phone shows saved copy" PASS "owner observed" || record "phone shows saved copy" FAIL "not shown"; }
  say "The phone is gone"
  info "Turn the phone off (or airplane mode). Disconnect USB."
  pause "When the phone is off,"
  t0="$(now)"
  out="$(D --mode restore --device "$DEV" --out "$RUN/from-saved" 2>>"$RUN/client.log" | tail -1 || true)"
  local okbad; okbad="$(verify_copy "$RUN/from-saved/ARR-R07-Test" "$SUMS")"
  [ "${okbad#* }" = 0 ] && record "recover with the phone off" PASS "${okbad% *} files verified in $(( $(now) - t0 )) s" \
    || record "recover with the phone off" FAIL "verified ${okbad% *}, wrong or missing ${okbad#* }; $(printf '%s' "$out" | json reason)"
  if [ -f "$STATE/.code-for-test" ]; then
    out="$("$DESKTOP" --mode restore --repo "$ROOT/Saved copies" --recovery-code-file "$STATE/.code-for-test" --restic "$RESTIC" --out "$RUN/new-computer" 2>/dev/null | tail -1 || true)"
    okbad="$(verify_copy "$RUN/new-computer/ARR-R07-Test" "$SUMS")"
    if [ "${okbad#* }" = 0 ]; then record "recovery code alone" PASS "${okbad% *} files verified without the Keychain"; rm -f "$STATE/.code-for-test"
    else record "recovery code alone" FAIL "$(printf '%s' "$out" | json reason)"; fi
  fi
  info "Turn the phone on again when you like. Nothing else is needed."
}

smoke() {
  verify_kit
  say "Step 1 · This Mac"
  find_restic; record restic PASS "$("$RESTIC" version | cut -d' ' -f1-2)"
  helpers; keychain_selftest
  sim_rehearsal
  say "Step 2 · Your test phone (optional now)"
  ask "Is the test phone connected by USB with USB debugging allowed? [y/N]"
  if [ "$REPLY" = y ]; then saved_phase; else info "Later, connect the phone and run: bash accept-r09.sh saved"; fi
}

offmac_phase() {
  verify_kit; find_restic; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."
  say "Also keep an encrypted copy away from this Mac"
  info "Plug in a USB drive (or mount a NAS folder). Any files already on it are left alone."
  ask "Folder to use (for example /Volumes/USB/Android Rescue):"
  local dest="$REPLY"; [ -n "$dest" ] || die "No folder given."
  D --mode saved-offmac --repo "$dest" 2>"$RUN/.om" | tail -1 > "$RUN/offmac.json" || true
  local code; code="$(sed -n 's/.*NEW RECOVERY CODE: *//p' "$RUN/.om" | tr -d ' ')"; rm -f "$RUN/.om"
  [ -n "$code" ] || { record "off-Mac location" FAIL "$(json error < "$RUN/offmac.json")"; return; }
  printf '\n    NEW RECOVERY CODE:  %s\n\n' "$code"; info "Replace the old code you wrote down. The old one no longer works."
  record "off-Mac location" PASS "encrypted; recovery code replaced"
  info "Now one more automatic copy (phone on, check-in as before)."
  find_adb; pick_pkg; ask "Force one check (adb)? [y/N]"; FORCED="$REPLY"; force_checkin
  local out; out="$(D --mode backup --device "$DEV" --wait 45m 2>>"$RUN/client.log" | tail -1 || true)"
  [ "$(printf '%s' "$out" | json saved.offmac)" = true ] && record "copied away from this Mac" PASS "" || record "copied away from this Mac" FAIL "$(printf '%s' "$out" | json saved.offmac_error)"
  printf '%s' "$code" > "$RUN/.c"
  out="$("$DESKTOP" --mode restore --repo "$dest" --recovery-code-file "$RUN/.c" --restic "$RESTIC" --out "$RUN/from-usb" 2>/dev/null | tail -1 || true)"; rm -f "$RUN/.c"
  local okbad; okbad="$(verify_copy "$RUN/from-usb/ARR-R07-Test" "$SUMS" 2>/dev/null || echo "0 1")"
  [ "${okbad#* }" = 0 ] && record "recover from the USB copy with the code" PASS "${okbad% *} files verified" || record "recover from the USB copy" FAIL "$(printf '%s' "$out" | json reason)"
}

providers() {
  say "Optional programs for Android Rescue only (in $TOOLS, no admin rights)"
  if [ ! -x "$TOOLS/syncthing" ]; then
    ask "Download Syncthing $ST_VER (about 14 MB, MPL-2.0) from GitHub? [y/N]"
    if [ "$REPLY" = y ]; then
      /usr/bin/curl -fL --proto '=https' -o "$TOOLS/st.zip" "https://github.com/syncthing/syncthing/releases/download/$ST_VER/syncthing-macos-arm64-$ST_VER.zip"
      [ "$(sha "$TOOLS/st.zip")" = "$ST_ZIP_SHA" ] || { rm -f "$TOOLS/st.zip"; die "Syncthing download failed its checksum."; }
      (cd "$TOOLS" && /usr/bin/unzip -q -o st.zip && mv "syncthing-macos-arm64-$ST_VER/syncthing" syncthing && rm -rf st.zip "syncthing-macos-arm64-$ST_VER")
      record "syncthing installed" PASS "$("$TOOLS/syncthing" --version | cut -d' ' -f1-2)"
    fi
  fi
  if [ ! -x "$TOOLS/rclone" ]; then
    ask "Download rclone $RCLONE_VER (about 30 MB, MIT) from GitHub? Only needed for cloud storage you already have. [y/N]"
    if [ "$REPLY" = y ]; then
      /usr/bin/curl -fL --proto '=https' -o "$TOOLS/rc.zip" "https://github.com/rclone/rclone/releases/download/$RCLONE_VER/rclone-$RCLONE_VER-osx-arm64.zip"
      [ "$(sha "$TOOLS/rc.zip")" = "$RCLONE_ZIP_SHA" ] || { rm -f "$TOOLS/rc.zip"; die "rclone download failed its checksum."; }
      (cd "$TOOLS" && /usr/bin/unzip -q -o rc.zip && mv "rclone-$RCLONE_VER-osx-arm64/rclone" rclone && rm -rf rc.zip "rclone-$RCLONE_VER-osx-arm64")
      record "rclone installed" PASS "$("$TOOLS/rclone" version | head -1)"
    fi
  fi
}

syncthing_phase() {
  verify_kit; find_restic; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."
  [ -x "$TOOLS/syncthing" ] || die "Run: bash accept-r09.sh providers"
  say "Continuous copies with Syncthing (optional)"
  info "On the phone install Syncthing-Fork (F-Droid, Google Play or its GitHub page). No account is needed."
  info "My Devices opens in the browser. In the phone's card open Keep a copy and settings → Continuous copies."
  /usr/bin/caffeinate -i "$DESKTOP" --mode app --keychain "$HELPER" --vault-keychain "$VHELPER" --restic "$RESTIC" --root "$ROOT" --syncthing "$TOOLS/syncthing" 2>>"$RUN/app.log" &
  SIMPID=$!
  info "1. In Syncthing-Fork: Devices → + → scan the QR code shown on the Mac."
  info "2. Copy the phone's own device ID (Syncthing-Fork → menu → Show device ID) into the Mac page and click Link."
  info "3. In Syncthing-Fork share Download/ARR-R07-Test with the Mac as Send only."
  info "4. On the Mac page click Keep copies of this folder, and wait until it says up to date."
  pause "When the Mac page says up to date,"
  local f; f="$(find "$ROOT" -path '*/Synced/*' -name 'note-001.txt' 2>/dev/null | head -1)"
  if [ -n "$f" ]; then
    local okbad; okbad="$(verify_copy "$(dirname "$(dirname "$f")")" "$SUMS")"
    [ "${okbad#* }" = 0 ] && record "syncthing continuous copy" PASS "${okbad% *} files verified" || record "syncthing continuous copy" FAIL "${okbad#* } files missing or different"
  else record "syncthing continuous copy" FAIL "no synced files found"; fi
  ask "Which networks were the phone and Mac on? (for example: phone Jio 5G, Mac home Wi-Fi)"; record "syncthing networks" INFO "$REPLY"
  kill "$SIMPID" 2>/dev/null || true; SIMPID=""
}

cloud_phase() {
  verify_kit; find_restic; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."
  [ -x "$TOOLS/rclone" ] || die "Run: bash accept-r09.sh providers"
  say "Off-Mac copy to storage you already have (optional)"
  info "rclone's own setup opens next. Choose New remote, give it a short name, and pick storage you already use."
  info "Do not create a new account for this test. Google Drive now needs your own Google Cloud project; OneDrive, Dropbox, WebDAV/Nextcloud and SFTP do not."
  pause "Ready?"
  "$TOOLS/rclone" config </dev/tty
  ask "Name of the remote you just made:"
  local r="$REPLY"; [ -n "$r" ] || die "No remote name."
  PATH="$TOOLS:$PATH" D --mode saved-offmac --repo "rclone:$r:AndroidRescue" 2>"$RUN/.om" | tail -1 > "$RUN/cloud.json" || true
  local code; code="$(sed -n 's/.*NEW RECOVERY CODE: *//p' "$RUN/.om" | tr -d ' ')"; rm -f "$RUN/.om"
  [ -n "$code" ] && { printf '\n    NEW RECOVERY CODE:  %s\n\n' "$code"; record "cloud location" PASS "rclone remote (type not recorded)"; } || record "cloud location" FAIL "$(json error < "$RUN/cloud.json")"
  info "The next automatic copy also goes there, encrypted. Run 'saved' again to see it."
}

install_app() {
  verify_kit; find_adb; phone >/dev/null
  say "Install Companion R0.9 beside R0.8"
  info "R0.9 is a separate app (the R0.8 test signing key was not kept). R0.8 and its pairing stay as they are."
  "$ADB" install -r "$APK" >/dev/null || die "Install failed. Do not uninstall any app holding real data."
  record install PASS "Companion R0.9 debug installed as a separate app"
  info "To use R0.9 on the phone, pair it as a new phone (bash accept-r09.sh saved pairs it if R0.8 is not paired)."
}

extended() {
  verify_kit; find_adb; phone >/dev/null; pick_pkg; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."
  fixtures >/dev/null 2>&1 || true
  local hours="${ARR_HOURS:-6}" every="${ARR_EVERY_MIN:-45}" end i=0
  say "Unattended run for $hours h, one request every $every min"
  info "Unplug the phone, lock it and leave it alone. Keep this Mac awake and on power; this script keeps it awake."
  /usr/bin/caffeinate -i -w $$ &
  end=$(( $(now) + hours * 3600 ))
  while [ "$(now)" -lt "$end" ]; do
    i=$((i + 1))
    if [ $((i % 3)) = 0 ]; then recover "extended-$i-documents" documents 3h; else recover "extended-$i-photos" photos 3h; fi
    sleep $((every * 60))
  done
  ask "Battery use reported for Companion over the run (for example 1%), or leave blank:"
  [ -n "$REPLY" ] && record "battery use" INFO "$REPLY (owner reading)"
}

independent() {
  verify_kit; find_adb; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."; SUMS="${SUMS:-$OLDFIX/SUMS}"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Independent networks"
  info "Disconnect USB. Phone on mobile data, Mac on home Wi-Fi (or the reverse). Lock the phone."
  pause "When the phone is on a different network,"
  ask "Which networks? (for example: phone Jio 5G, Mac home fibre)"; record "networks" INFO "$REPLY"
  recover independent-photos photos 2h
  info "If this failed with 'no direct path', saved copies and Syncthing still work: see the guide."
}

reboot_phase() {
  verify_kit; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."; SUMS="$OLDFIX/SUMS"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Restart and first unlock"
  info "Restart the phone, unlock it once, lock it and put it down. Do not open Companion."
  pause "After the first unlock,"
  recover reboot-photos photos 90m
}

unavailable() {
  verify_kit; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."; SUMS="$OLDFIX/SUMS"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Phone unavailable when the Mac asks"
  info "Turn on airplane mode now. The Mac asks; after 10 minutes turn airplane mode off. Do not open Companion."
  pause "When the phone is offline,"
  recover unavailable-documents documents 2h
}

fallback_phase() {
  verify_kit; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."; SUMS="$OLDFIX/SUMS"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Slow mailbox fallback (only where independent failed)"
  info "On the phone: My Devices → Slow fallback for small files → Allow slow fallback."
  pause "When ready,"
  recover fallback-documents documents 3h --fallback
}

wake_phase() {
  verify_kit; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."; SUMS="$OLDFIX/SUMS"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Instant wake (optional, no account)"
  info "Install the free ntfy app, open it once. In Companion: Faster response → Instant wake. Unplug, lock, wait 2 minutes."
  pause "When ready,"
  recover wake-photos photos 30m
}

rehearse() {
  verify_kit; find_restic
  say "Rehearsal with simulated phones on this Mac (no phone, no internet)"
  "$SIM" --work "$RUN/sim" --restic "$RESTIC" --dead-file "$RUN/sim/DEAD" > "$RUN/sim.url" 2>"$RUN/sim.log" &
  SIMPID=$!
  sleep 2
  /usr/bin/open "$(head -1 "$RUN/sim.url")"
  info "Try Turn on saved copies, then Recover from saved copies. To 'kill' the simulated phone: touch \"$RUN/sim/DEAD\""
  pause "When you have tried it,"
  record rehearsal INFO "simulated phones only"
}

export_all() {
  trap - EXIT
  local out="$ACC/R09-results-$(date +%Y%m%d-%H%M%S).zip"
  (cd "$ACC" && find . -name 'results.md' -o -name 'diagnostics.json' | /usr/bin/zip -q "$out" -@) && info "Combined reviewed results: $out" || info "No results yet."
  rm -rf "$RUN"
}

status() { [ -f "$STATE/history.txt" ] && cat "$STATE/history.txt" || echo "No results yet."; trap - EXIT; rm -rf "$RUN"; }

cleanup() {
  find_adb
  ask "Remove the synthetic folder ARR-R07-Test from the phone? Real files are not touched. [y/N]"
  [ "$REPLY" = y ] && "$ADB" shell "rm -rf $PHONE_DIR" && record cleanup PASS "synthetic folder removed"
  info "Saved copies of the synthetic files stay in $ROOT/Saved copies until you delete that folder."
  info "To end access: on the phone My Devices → Remove computer; on this Mac open My Devices → Forget this phone."
}

case "$PHASE" in
  smoke) smoke ;;
  saved) saved_phase ;;
  offmac) offmac_phase ;;
  providers) providers ;;
  syncthing) syncthing_phase ;;
  cloud) cloud_phase ;;
  install) install_app ;;
  extended) extended ;;
  independent) independent ;;
  reboot) reboot_phase ;;
  unavailable) unavailable ;;
  rehearse) rehearse ;;
  rehearse-saved) verify_kit; find_restic; sim_rehearsal ;;
  fallback) fallback_phase ;;
  wake) wake_phase ;;
  export) export_all ;;
  status) status ;;
  cleanup) cleanup ;;
  menu|*) trap - EXIT; rm -rf "$RUN"; sed -n '2,16p' "$0"; exit 0 ;;
esac
