#!/bin/bash
# Double-click in Finder. Opens My Devices or runs an acceptance step.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
cd "$KIT"
CHOICE="$(osascript <<'APPLESCRIPT'
set options to {"Open My Devices", "Acceptance · essential smoke test", "Acceptance · unattended extended run", "Acceptance · independent networks", "Acceptance · instant wake", "Acceptance · slow fallback", "Acceptance · after restart", "Acceptance · phone unavailable", "Rehearse without a phone", "Show results", "Export results", "Remove synthetic test files"}
set c to choose from list options with title "Android Rescue R0.8" with prompt "Evaluation preview with synthetic files only." default items {"Open My Devices"} OK button name "Continue"
if c is false then return "cancel"
return item 1 of c
APPLESCRIPT
)"
case "$CHOICE" in
  "Open My Devices")
    (cd "$KIT" && shasum -a 256 -c SHA256SUMS >/dev/null) || { echo "Kit checksum mismatch."; exit 1; }
    ROOT="$HOME/Android Rescue R07"; mkdir -p "$ROOT"
    HELPER="$ROOT/device7-$(shasum -a 256 "$KIT/device7.swift" | cut -c1-12)"
    if [ ! -x "$HELPER" ]; then
      xcrun --find swiftc >/dev/null 2>&1 || { echo "Install Apple Command Line Tools: xcode-select --install"; exit 1; }
      xcrun swiftc "$KIT/device7.swift" -o "$ROOT/.helper.tmp" && mv "$ROOT/.helper.tmp" "$HELPER"
    fi
    exec /usr/bin/caffeinate -i "$KIT/arr-desktop-darwin-arm64" --mode app --keychain "$HELPER" ;;
  *smoke*) exec bash "$KIT/accept-r08.sh" smoke ;;
  *extended*) exec bash "$KIT/accept-r08.sh" extended ;;
  *independent*) exec bash "$KIT/accept-r08.sh" independent ;;
  *wake*) exec bash "$KIT/accept-r08.sh" wake ;;
  *fallback*) exec bash "$KIT/accept-r08.sh" fallback ;;
  *restart*) exec bash "$KIT/accept-r08.sh" reboot ;;
  *unavailable*) exec bash "$KIT/accept-r08.sh" unavailable ;;
  Rehearse*) exec bash "$KIT/accept-r08.sh" rehearse ;;
  "Show results") exec bash "$KIT/accept-r08.sh" status ;;
  "Export results") exec bash "$KIT/accept-r08.sh" export ;;
  Remove*) exec bash "$KIT/accept-r08.sh" cleanup ;;
esac
