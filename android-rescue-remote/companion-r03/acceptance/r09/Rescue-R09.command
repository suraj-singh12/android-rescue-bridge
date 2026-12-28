#!/bin/bash
# Double-click in Finder. Opens My Devices or runs an acceptance step.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
cd "$KIT"
CHOICE="$(osascript <<'APPLESCRIPT'
set options to {"Open My Devices", "Acceptance · essential smoke test (about 10 minutes)", "Acceptance · saved copy, then recover with the phone off", "Acceptance · copy to a USB drive or NAS folder", "Optional · install Syncthing and rclone", "Optional · continuous copies with Syncthing", "Optional · cloud storage you already have", "Install Companion R0.9 beside R0.8", "Acceptance · independent networks", "Acceptance · unattended extended run", "Rehearse saved copies without a phone", "Rehearse in the browser without a phone", "Show results", "Export results", "Remove synthetic test files"}
set c to choose from list options with title "Android Rescue R0.9" with prompt "Evaluation preview with synthetic files only." default items {"Open My Devices"} OK button name "Continue"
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
  *smoke*) exec bash "$KIT/accept-r09.sh" smoke ;;
  *"phone off"*) exec bash "$KIT/accept-r09.sh" saved ;;
  *USB*) exec bash "$KIT/accept-r09.sh" offmac ;;
  *"install Syncthing"*) exec bash "$KIT/accept-r09.sh" providers ;;
  *"continuous copies"*) exec bash "$KIT/accept-r09.sh" syncthing ;;
  *cloud*) exec bash "$KIT/accept-r09.sh" cloud ;;
  Install*) exec bash "$KIT/accept-r09.sh" install ;;
  *independent*) exec bash "$KIT/accept-r09.sh" independent ;;
  *extended*) exec bash "$KIT/accept-r09.sh" extended ;;
  "Rehearse saved"*) exec bash "$KIT/accept-r09.sh" rehearse-saved ;;
  "Rehearse in"*) exec bash "$KIT/accept-r09.sh" rehearse ;;
  "Show results") exec bash "$KIT/accept-r09.sh" status ;;
  "Export results") exec bash "$KIT/accept-r09.sh" export ;;
  Remove*) exec bash "$KIT/accept-r09.sh" cleanup ;;
esac
