#!/bin/bash
# Android Rescue Companion R0.5 — physical acceptance on one Android phone and
# one Apple-silicon Mac on the same Wi-Fi. Run from this folder:
#
#   ./accept-mac.sh
#
# The script installs the TEST-ONLY app over USB, copies synthetic test files
# to the phone, runs a relay on this Mac for the local network only (nothing
# is deployed, no account is used), and walks through each check. It writes
# results.md and an evidence ZIP to ~/arr-r05-acceptance. See
# PHYSICAL_ACCEPTANCE.md for what each step proves.
set -euo pipefail
export ARR_WORK="${ARR_WORK:-$HOME/arr-r05-acceptance}"
. "$(cd "$(dirname "$0")" && pwd)/lib.sh"

PKG="com.androidrescue.remote.companion.debug"
APK="$ARR_DIR/arr-companion-0.5.0-proto-debug.apk"
ADB="${ADB:-adb}"

pause() { printf '\n  -> %s\n     Press Enter when done. ' "$*"; read -r _; }
ask() { # ask STEP "question" -> records PASS/FAIL with an optional note
  local a note
  while true; do
    printf '\n  ? %s [y/n] ' "$2"; read -r a
    case "$a" in y|Y|yes) a=PASS; break ;; n|N|no) a=FAIL; break ;; esac
  done
  printf '    optional note (Enter to skip): '; read -r note
  record "$1" "$a" "$note"
}
get_invite() {
  while true; do
    pause "On the phone tap 'Share invite' (or Copy invite), send it to this Mac with any app, and copy the ARR1-... text here."
    read_invite && return 0
    if [ "${INVITE_REUSED:-0}" = 1 ]; then info "That is the previous session's invite. Copy the new one shown in the app."
    else info "The clipboard does not hold an invite (it must start with ARR1-). Try again."; fi
  done
}

mkdir -p "$WORK"
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
cd "$WORK"

say "Android Rescue Companion R0.5 — physical acceptance (about 45 minutes, mostly waiting)"
info "Work folder: $WORK  (synthetic data only; uninstall the TEST app at the end)"

# ---- 0. preflight -----------------------------------------------------------
say "0. Checks on this Mac"
[ "$(uname -s)/$(uname -m)" = "Darwin/arm64" ] || die "this script is for an Apple-silicon Mac (found $(uname -s)/$(uname -m))"
for c in "$ADB" node npm curl shasum pbpaste; do command -v "$c" >/dev/null || die "missing '$c' (see PHYSICAL_ACCEPTANCE.md, Needs)"; done
node -e 'process.exit(+process.versions.node.split(".")[0] >= 20 ? 0 : 1)' || die "Node.js 20 or newer is needed (node --version)"
verify_delivery >/dev/null || die "SHA256SUMS does not match this folder; do not continue"
info "delivery checksums OK"
quarantined=no
if xattr -p com.apple.quarantine "$DESKTOP" >/dev/null 2>&1; then quarantined=yes; xattr -d com.apple.quarantine "$DESKTOP"; fi
chmod +x "$DESKTOP"
gk="runs"; "$DESKTOP" -h >/dev/null 2>&1 || [ $? -eq 2 ] || gk="blocked"
{
  echo "# R0.5 physical acceptance results"
  echo
  echo "Date: $(date -u +%Y-%m-%dT%H:%MZ). Mac: $(sw_vers -productVersion 2>/dev/null || uname -r), $(uname -m)."
  echo "Delivery: $(sha256_of "$ARR_DIR/SHA256SUMS" | cut -c1-16) (SHA256SUMS hash prefix)."
  echo
  echo "| Step | Result | Detail |"
  echo "|---|---|---|"
} > "$RESULTS"
record "A11 Mac runs the unsigned test client" "$([ "$gk" = runs ] && echo PASS || echo FAIL)" "quarantine attribute present: $quarantined (removed by this script after the checksum check); ad-hoc signed arm64 binary $gk"

devs="$("$ADB" devices | awk 'NR>1 && $2=="device"' | wc -l | tr -d ' ')"
[ "$devs" = 1 ] || die "connect exactly one phone by USB with USB debugging allowed ('$ADB devices' shows $devs)"
model="$("$ADB" shell getprop ro.product.model | tr -d '\r')"; rel="$("$ADB" shell getprop ro.build.version.release | tr -d '\r')"; sdk="$("$ADB" shell getprop ro.build.version.sdk | tr -d '\r')"
[ "${sdk:-0}" -ge 31 ] || die "Android 12 (API 31) or newer is needed; this phone reports API $sdk"
echo "Phone: $model, Android $rel (API $sdk). Serial not recorded." >> "$WORK/device.txt"
info "phone: $model, Android $rel (API $sdk)"

IP="$(lan_ip)"
[ -n "$IP" ] && private_ipv4 "$IP" || die "this Mac has no private Wi-Fi/LAN IPv4 address ($IP); join the same Wi-Fi as the phone"
URL="ws://$IP:$PORT"
RELAY_BIND="$IP"
direct_to "$IP"

# ---- 1. install and test files ---------------------------------------------
say "1. Install the TEST app and copy synthetic files to the phone (USB)"
"$ADB" install -r "$APK" >/dev/null || die "Installation failed. If Android reports a signature conflict, remove only the previous debug Companion from the test phone and retry."
make_test_files "$WORK/files"
"$ADB" shell mkdir -p "/sdcard/$SCOPE" >/dev/null
"$ADB" push "$WORK/files/$SCOPE/." "/sdcard/$SCOPE/" >/dev/null || die "adb push failed"
info "installed $PKG and copied 22 synthetic files ($BIG_MIB MiB) to /sdcard/$SCOPE"

say "2. Start the local relay on this Mac"
relay_install
relay_start
info "relay running for this Wi-Fi only. macOS may ask whether 'workerd' or 'node' may accept incoming connections: click Allow."
info "RELAY URL FOR THE PHONE:  $URL"

# ---- session 1: consent, recovery, integrity, binding --------------------------
now_stop() { printf '\n\n  >>> NOW tap Stop sharing in the phone notification <<<\n\n' >&2; }
now_wifi() { printf '\n\n  >>> NOW unlock the phone, turn Wi-Fi OFF, wait about 10 s, turn Wi-Fi ON <<<\n\n' >&2; }
pass_fail() { local step="$1" d; shift; if d="$("$@")"; then record "$step" PASS "$d"; else record "$step" FAIL "$d"; fi; }

say "Session 1 — consent, recovery and no-clobber (checks A1, A2, A3, A9)"
pause "On the phone open 'Rescue Companion'. Tap the sliders at the top right. Enter $URL in 'Relay URL' and tap Done. Tap 'Add folder', open the $SCOPE folder and tap 'Use this folder' / Allow. Choose 15 min and tap 'Start sharing' (allow notifications if asked)."
ask "A1 Start: notification with countdown and Stop; no storage-permission prompt" "Did a notification with a countdown and a Stop button appear, with no request for storage or photo permission?"
get_invite
info "The phone now shows an approval request, and the code is printed below in a box."
info "Check that both codes are the same. Allow must stay greyed out until you tick the box. Then tick it and tap Allow."
s1_run
ask "A2 Approval: same code on phone and Mac; Allow disabled until the box was ticked" "Was the phone's code exactly the code in the box, and was Allow disabled until you ticked the box?"
pass_fail "A3 Recovery: 23 files incl. $BIG_MIB MiB verified by SHA-256; existing file untouched; duplicate saved as 'name (1)'" s1_check
record "Session 1 path" INFO "$(s1_path)"
info "A second computer (new key) now tries the same invite."
second_run s1-second
ask "A9 Same invite, other key: no second approval request on the phone" "Did the phone show NO new approval request just now?"
pass_fail "A9 desktop side: second key refused" second_check s1-second

# ---- session 2: relay path and Stop mid-transfer ------------------------------
say "Session 2 — relay path and Stop during a transfer (check A7)"
pause "On the phone tap Stop sharing, then Review folders and Start sharing again (same folder and relay URL, 15 min). Each session has a new invite."
get_invite
info "This run forces the relay path and copies the large file three times in a row."
info "Approve as before (compare the code). When the script says NOW, tap Stop sharing in the phone notification."
s2_run now_stop
pass_fail "A7 Stop mid-transfer: desktop told 'revoked', no partial file published" s2_check
pass_fail "Relay path: file recovered through the relay and identical" s2_relay_check
ask "A7 phone side: sharing ended and the notification disappeared" "Did the sharing notification disappear and the app show that sharing ended?"

# ---- session 3: screen off, network loss, expiry ------------------------------
say "Session 3 — screen off, Wi-Fi loss and expiry (checks A6, A5-LAN, A8)"
pause "On the phone tap Review folders, then Start sharing again (same folder, 15 min)."
s3_start="$(date +%s)"
get_invite
info "Approve as before. Then LOCK THE PHONE (screen off) and do not touch it until the script says NOW."
info "The Mac stays connected for 5 minutes, copies the large file with the screen off, then starts a second copy."
s3_run 5m now_wifi
pass_fail "A6 Screen off: 5 min wait, then small and large file copied with the screen off" s3_a6_check
pass_fail "A5-LAN Wi-Fi off/on during a transfer: resumed and verified" s3_a5_check
left=$(( s3_start + 15 * 60 + 30 - $(date +%s) ))
if [ "$left" -gt 0 ]; then info "Waiting $((left / 60)) min $((left % 60)) s for the 15-minute session to expire. Leave the phone alone."; sleep "$left"; fi
ask "A8 Expiry: the session ended by itself after 15 minutes" "Has the sharing notification disappeared without you tapping Stop?"
second_run s3-late
pass_fail "A8 desktop refused after expiry" second_check s3-late

# ---- reboot -------------------------------------------------------------------
say "Reboot (check A10)"
relay_stop
info "Rebooting the phone over USB ..."
"$ADB" reboot; "$ADB" wait-for-device
until [ "$("$ADB" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; do sleep 2; done
sleep 20
svc="$("$ADB" shell dumpsys activity services "$PKG" | tr -d '\r' | grep -c 'ServiceRecord' || true)"
[ "$svc" = 0 ] && record "A10 after reboot: no Companion service running" PASS "dumpsys shows no ServiceRecord" || record "A10 after reboot: no Companion service running" FAIL "$svc service record(s)"
pause "Unlock the phone and open the app."
ask "A10 after reboot: app not sharing, folder list empty" "Is the app idle (not sharing) with no folders selected?"

# ---- wrap up --------------------------------------------------------------------
say "Finished"
printf '\nUninstall the TEST app and delete the synthetic files from the phone now? [Y/n] '; read -r a
if [ "$a" != n ] && [ "$a" != N ]; then
  "$ADB" uninstall "$PKG" >/dev/null || true
  "$ADB" shell rm -r "/sdcard/$SCOPE" >/dev/null || true
  record "Clean-up" DONE "test app uninstalled, synthetic files removed from the phone"
fi
cleanup
ev="$WORK/arr-r04-physical-evidence-$(date -u +%Y%m%dT%H%MZ).zip"
for f in "$WORK"/*.log "$WORK"/*.json; do redact_evidence "$f"; done
(cd "$WORK" && zip -q "$ev" results.md device.txt ./*.json ./*.log)
cat "$RESULTS"
say "Results: $RESULTS"
say "Evidence: $ev  (synthetic data only; contains no invite, key or token)"
