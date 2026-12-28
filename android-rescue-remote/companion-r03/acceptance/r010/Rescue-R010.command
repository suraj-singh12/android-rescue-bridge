#!/bin/bash
# Double-click in Finder. Opens My Devices or runs an acceptance step.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
cd "$KIT"
CHOICE="$(osascript <<'APPLESCRIPT'
set options to {"Open My Devices", "Acceptance · one-command smoke test (about 15 minutes)", "Update Companion on the phone to R0.10", "Acceptance · live recovery (no tap on the phone)", "Acceptance · file management (allow on the phone)", "Acceptance · Stop on the phone during an upload", "Acceptance · owner declines a change request", "Rehearse live recovery and file management without a phone", "Rehearse in the browser without a phone", "Optional · saved copies (as R0.9)", "Optional · continuous copies with Syncthing", "Acceptance · independent networks", "Acceptance · restart and first unlock", "Show results", "Export results", "Remove synthetic test files"}
set c to choose from list options with title "Android Rescue R0.10" with prompt "Evaluation preview with synthetic files only." default items {"Open My Devices"} OK button name "Continue"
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
  *smoke*) exec bash "$KIT/accept-r010.sh" smoke ;;
  Update*) exec bash "$KIT/accept-r010.sh" install ;;
  *"live recovery ("*) exec bash "$KIT/accept-r010.sh" live ;;
  *"file management ("*) exec bash "$KIT/accept-r010.sh" manage ;;
  *Stop*) exec bash "$KIT/accept-r010.sh" manage-stop ;;
  *declines*) exec bash "$KIT/accept-r010.sh" decline ;;
  "Rehearse live"*) exec bash "$KIT/accept-r010.sh" rehearse-live ;;
  "Rehearse in"*) exec bash "$KIT/accept-r010.sh" rehearse ;;
  *"saved copies"*) exec bash "$KIT/accept-r010.sh" saved ;;
  *Syncthing*) exec bash "$KIT/accept-r010.sh" syncthing ;;
  *independent*) exec bash "$KIT/accept-r010.sh" independent ;;
  *restart*) exec bash "$KIT/accept-r010.sh" reboot ;;
  "Show results") exec bash "$KIT/accept-r010.sh" status ;;
  "Export results") exec bash "$KIT/accept-r010.sh" export ;;
  Remove*) exec bash "$KIT/accept-r010.sh" cleanup ;;
esac
