#!/bin/bash
# Double-click in Finder. Opens My Devices or runs an acceptance step.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
cd "$KIT"
CHOICE="$(osascript <<'APPLESCRIPT'
set options to {"Open My Devices", "Quick acceptance (10–15 minutes)", "Check this Mac only", "Extended · all shared storage", "Extended · end access during a session", "Extended · interrupted transfer", "Extended · background recovery", "Extended · restart and first unlock", "Extended · independent networks", "Extended · saved copy, then recover with the phone off", "Extended · owner declines a change request", "Rehearse without a phone (2 minutes)", "Show results", "Export results", "Remove synthetic test files"}
set c to choose from list options with title "Android Rescue R0.11" with prompt "Evaluation preview with synthetic files only." default items {"Open My Devices"} OK button name "Continue"
if c is false then return "cancel"
return item 1 of c
APPLESCRIPT
)"
case "$CHOICE" in
  "Open My Devices")
    (cd "$KIT" && shasum -a 256 -c SHA256SUMS >/dev/null) || { echo "Kit checksum mismatch."; exit 1; }
    ROOT="$HOME/Android Rescue R07"; TOOLS="$ROOT/tools"; mkdir -p "$TOOLS"
    build() {
      local out="$ROOT/$1-$(shasum -a 256 "$KIT/$1.swift" | cut -c1-12)"
      if [ ! -x "$out" ]; then
        xcrun --find swiftc >/dev/null 2>&1 || { echo "Install Apple Command Line Tools: xcode-select --install"; exit 1; }
        xcrun swiftc "$KIT/$1.swift" -o "$ROOT/.helper.tmp" && mv "$ROOT/.helper.tmp" "$out"
      fi
      printf '%s' "$out"
    }
    H="$(build device7)"; V="$(build vault9)"
    R="$KIT/restic-darwin-arm64"; [ -x "$TOOLS/restic" ] && R="$TOOLS/restic"
    EXTRA=(); [ -x "$TOOLS/syncthing" ] && EXTRA=(--syncthing "$TOOLS/syncthing")
    export PATH="$TOOLS:$PATH"
    exec /usr/bin/caffeinate -i "$KIT/arr-desktop-darwin-arm64" --mode app --keychain "$H" --vault-keychain "$V" --restic "$R" "${EXTRA[@]}" ;;
  Quick*) exec bash "$KIT/accept-r011.sh" quick ;;
  "Check this Mac"*) exec bash "$KIT/accept-r011.sh" doctor ;;
  *"all shared storage") exec bash "$KIT/accept-r011.sh" storage-all ;;
  *"end access"*) exec bash "$KIT/accept-r011.sh" revoke ;;
  *interrupted*) exec bash "$KIT/accept-r011.sh" interrupted ;;
  *background*) exec bash "$KIT/accept-r011.sh" background ;;
  *restart*) exec bash "$KIT/accept-r011.sh" reboot ;;
  *independent*) exec bash "$KIT/accept-r011.sh" independent ;;
  *"saved copy"*) exec bash "$KIT/accept-r011.sh" saved ;;
  *declines*) exec bash "$KIT/accept-r011.sh" decline ;;
  Rehearse*) exec bash "$KIT/accept-r011.sh" rehearse ;;
  "Show results") exec bash "$KIT/accept-r011.sh" status ;;
  "Export results") exec bash "$KIT/accept-r011.sh" export ;;
  Remove*) exec bash "$KIT/accept-r011.sh" cleanup ;;
esac
