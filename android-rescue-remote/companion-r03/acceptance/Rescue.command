#!/bin/bash
# Interactive recovery, separate from the automated physical acceptance run.
set -euo pipefail
umask 077
ROOT="$HOME/Android Rescue R06"
mkdir -p "$ROOT"
export ARR_WORK="$(mktemp -d "$ROOT/Attempt-XXXXXXXX")"
. "$(cd "$(dirname "$0")" && pwd)/lib.sh"
cd "$WORK"
trap cleanup EXIT
trap 'exit 130' INT TERM
[ "$(uname -s)/$(uname -m)" = Darwin/arm64 ] || die "Apple Silicon required."
verify_delivery >/dev/null || die "Kit checksum mismatch."
"$DESKTOP" -h >/dev/null 2>&1 || die "Allow the verified test client in Privacy & Security."
MODE="$(osascript <<'APPLESCRIPT'
set action to choose from list {"Help by private message", "Pair my Mac", "Recover from my phone", "Forget this phone"} with title "Android Rescue" with prompt "Use synthetic folders for this preview. Recovery copies all authorised files." default items {"Help by private message"} OK button name "Continue"
if action is false then return "cancel"
return item 1 of action
APPLESCRIPT
)"
case "$MODE" in
  "Help by private message") mode=direct ;;
  "Pair my Mac") mode=pair ;;
  "Recover from my phone") mode=personal ;;
  "Forget this phone") mode=remove ;;
  *) exit 0 ;;
esac
args=()
if [ "$mode" != direct ]; then
  command -v xcrun >/dev/null && xcode-select -p >/dev/null 2>&1 || die "My Devices needs Apple Command Line Tools for the Keychain helper."
  key="$ROOT/keychain-$(sha256_of "$ARR_DIR/device.swift")"
  if [ ! -x "$key" ]; then
    xcrun swiftc "$ARR_DIR/device.swift" -o "$WORK/helper" && mv "$WORK/helper" "$key" || die "Keychain helper could not be built."
  fi
  if [ "$mode" = remove ]; then
    "$key" remove
    info "Mac key removed. On your phone stop sharing and remove this computer too."
    exit 0
  fi
  node -e 'let [a,b]=process.versions.node.split(".").map(Number);process.exit((a===22&&b>=19)||a>=24?0:1)' || die "Install Node 24 LTS."
  IP="$(lan_ip)"
  private_ipv4 "$IP" || die "Connect to your private network."
  URL="ws://$IP:$PORT"
  RELAY_BIND="$IP"
  direct_to "$IP"
  relay_install
  relay_start
  args+=(--keychain "$key" --relay "$URL" --relay-key-file "$WORK/relay.key")
  if [ "$mode" = pair ]; then
    info "On the phone open My Devices, add your Mac and select test folders."
    info "For Local test setup use $URL. Start pairing, then privately send and copy the invite on this Mac."
    printf "Press Return when copied. "; read -r _
    read_invite && grep -q '^ARRP-' invite.txt || die "Expected a My Devices invite."
    args+=(--invite-file invite.txt)
  fi
fi
if [ "$mode" != pair ]; then
  printf "Copy all files in the authorised folders? Existing files stay intact. [y/N] "
  read -r answer
  [ "$answer" = y ] || exit 0
  args+=(--recover-all)
fi
dest=Recovered
[ "$mode" != personal ] || dest="$ROOT/My phone"
if "$DESKTOP" --mode "$mode" --out "$dest" "${args[@]}" >"$WORK/receipt.json"; then
  if [ "$mode" = pair ]; then
    info "Check that your Mac appears in My Devices on the phone. Stop sharing, then start a fresh window to test recovery."
  else
    info "Recovery complete. Keep receipt.json private."
    if [ -d "$dest" ]; then open "$dest"; else open "$WORK"; fi
  fi
else
  info "Recovery interrupted. Keep verified copies and the private receipt. Check the phone window and connection."
  exit 1
fi
