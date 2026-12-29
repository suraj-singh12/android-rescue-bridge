#!/bin/bash
# Android Rescue R0.12 · guided acceptance on an Apple Silicon Mac (8 GB is enough).
# Quick (15–20 minutes, one command):
#   bash accept-r012.sh quick        checks this Mac, then: update, pairing (reused), live browsing,
#                                    download and verify, approved folder operations, and a quick
#                                    synchronisation test with the built-in engine
# Synchronisation (each on its own):
#   bash accept-r012.sh sync         direct: turn it on on the phone, files arrive verified, a deletion
#                                    stays as an earlier version, Stop part-way then resume
#   bash accept-r012.sh sync-relay   phone on mobile data: through Syncthing's public relays
#   bash accept-r012.sh sync-1gib    one representative 1 GiB video (time and speed)
#   bash accept-r012.sh sync-off     turn synchronisation off on the phone: this Mac stops receiving
# Extended (each on its own, any order; passed phases are kept):
#   bash accept-r012.sh storage-all | revoke | decline | background | reboot | independent | interrupted | saved
# Helpers:
#   bash accept-r012.sh doctor       prerequisites only (no phone)
#   bash accept-r012.sh rehearse     no phone: simulated phone, live, folders, synchronisation (3 minutes)
#   bash accept-r012.sh status | export | cleanup
# Repeat any phase to retry only that phase. No sudo, no global installs, no firewall change,
# no reboot by the script. Synthetic files only. macOS /bin/bash 3.2 compatible.
set -euo pipefail
umask 077
KIT="$(cd "$(dirname "$0")" && pwd)"
PKG9=com.androidrescue.remote.companion.r09   # R0.10–R0.12 keep this package and signing key
PKG8=com.androidrescue.remote.companion.r07
APK="$KIT/Companion-R012.apk"
R012_VERSION=0.12.0-proto-debug
DESKTOP="${ARR_DESKTOP:-$KIT/arr-desktop-darwin-arm64}"
SIM="${ARR_SIM:-$KIT/arr-r07-sim-darwin-arm64}"
# The data folder and Keychain items stay those of R0.7/R0.8, so an
# existing pairing keeps working without touching the phone.
ROOT="${ARR_ROOT:-$HOME/Android Rescue R07}"
TOOLS="$ROOT/tools"
ACC="$ROOT/acceptance-r012"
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
# R0.12: the kit carries this exact program (from the official zip above).
ST_BIN_SHA=ff0f569eeb6e82a2db779d43db168b55ba3fe9af56e40147426b7519ce0f6f73
# Host rehearsals on Linux only: the Linux build of the same version.
[ -n "${ARR_ALLOW_HOST:-}" ] && [ -n "${ARR_ST_BIN_SHA:-}" ] && ST_BIN_SHA="$ARR_ST_BIN_SHA"
SYNC_DIR="$PHONE_DIR/Sync-R012"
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
printf '# Android Rescue R0.12 · %s · %s\n\nKit %s\n\n| Check | Result | Detail |\n|---|---|---|\n' \
  "$PHASE" "$(date '+%Y-%m-%d %H:%M')" "$(sha "$KIT/SHA256SUMS" | cut -c1-12)" > "$RESULTS"
DIAGS=""
record() {
  printf '| %s | %s | %s |\n' "$1" "$2" "$(printf '%s' "$3" | tr '|\n' '/ ')" >> "$RESULTS"
  printf '%s %s %s\n' "$(date +%F)" "$1" "$2" >> "$STATE/history.txt"
  info "recorded: $1 = $2"
  if [ "$2" = FAIL ]; then info "Reason: $3"; fi
}
diag() { DIAGS="${DIAGS}${DIAGS:+,}\"$1\":$2"; }
SIMPID=""
finish() {
  local status=$?
  if [ "$status" != 0 ]; then printf '| Phase %s stopped | ERROR | exit %s |\n' "$PHASE" "$status" >> "$RESULTS"; fi
  [ -n "$SIMPID" ] && kill "$SIMPID" 2>/dev/null || true
  printf '{%s}\n' "$DIAGS" > "$DIAG"
  (cd "$RUN" && /usr/bin/zip -q "R012-$PHASE-$(basename "$RUN").zip" results.md diagnostics.json) 2>/dev/null || true
  say "Results: $RESULTS"
  info "Share only the reviewed zip in $RUN. It has no file names, addresses, keys, codes or invitations."
}
trap 'finish' EXIT
trap 'printf "Stopped in %s at script line %s (exit %s)\n" "$PHASE" "$LINENO" "$?" >&2' ERR

# ---- prerequisites -------------------------------------------------------

# A version label is not a build identity. Resolve the approved pair once per
# run, before touching the phone. Never fall back to the obsolete bundled pair.
LATEST_READY=""
latest_pair() {
  [ -z "$LATEST_READY" ] || return 0
  local selected
  selected="$(/usr/bin/python3 - "$ROOT" "$KIT" <<'PY'
import hashlib, json, os, pathlib, re, shutil, subprocess, sys, tempfile
root, kit = map(pathlib.Path, sys.argv[1:])
config = root / 'private-kit-repository'
if not config.is_file():
    sys.exit("Private kit channel is not configured. No changes made.")
repo = config.read_text().strip()
if not re.fullmatch(r'[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+', repo):
    sys.exit("Invalid kit channel.")
def api(path, media, output=None):
    return subprocess.run(['gh','api','--hostname','github.com','-H','Accept: '+media,
                           'repos/'+repo+'/'+path], check=True, timeout=180,
                          stdout=output or subprocess.PIPE).stdout
def digest(p):
    h = hashlib.sha256()
    with p.open('rb') as f:
        for block in iter(lambda:f.read(1048576), b''):
            h.update(block)
    return h.hexdigest()
try:
    if json.loads(subprocess.check_output(
            ['gh','api','--hostname','github.com','repos/'+repo], timeout=30)).get('private') is not True:
        sys.exit("A private kit repository is required.")
    raw = api('contents/deliveries/companion-r012.json?ref=main','application/vnd.github.raw+json')
    m = json.loads(raw)
    if m.get('status') != 'approved' or m.get('protocol') != 'short-v1':
        sys.exit("No approved eight-character build is available. Old kit blocked.")
    if (m.get('package') != 'com.androidrescue.remote.companion.r09' or
        m.get('version') != '0.12.0-proto-debug' or
        m.get('signer') != '4f160394d978f8ec3ae3977c1a56481a99bb33ea3cf60021827ef549e53261b1'):
        sys.exit("Unexpected package, version or signer in private approval.")
    cache = root / 'tools' / 'approved-pairs' / hashlib.sha256(raw).hexdigest()
    cache.mkdir(mode=0o700, parents=True, exist_ok=True)
    for key,name in [('apk','Companion-R012.apk'),('desktop','arr-desktop-darwin-arm64')]:
        item = m[key]
        expected = item['sha256']
        if not re.fullmatch('[a-f0-9]{64}',expected) or expected in (
            '2e504ae54ef9da91ddc897fc6c54026e3b5b2c4b01fa9244cf83bf43278d60f3',
            '91ce0f9f9662ebe798bf85fe1ca77b0d4d13cbb5bf8b8468c44ebf285dbb5f1d'):
            sys.exit("Invalid or obsolete build digest.")
        target = cache / name
        if target.is_file() and not target.is_symlink() and digest(target)==expected:
            continue
        with tempfile.TemporaryDirectory(dir=cache) as tmp:
            staged = pathlib.Path(tmp) / name
            if (kit/name).is_file() and digest(kit/name)==expected:
                shutil.copyfile(kit/name, staged)
            else:
                asset = item['asset_id']
                if type(asset) != int or asset <= 0:
                    sys.exit("Missing approved private asset.")
                with staged.open('xb') as f:
                    api('releases/assets/'+str(asset),'application/octet-stream',f)
            if digest(staged)!=expected:
                sys.exit("Downloaded build checksum mismatch.")
            staged.chmod(0o700 if key=='desktop' else 0o600)
            os.replace(staged,target)
    print(cache)
except (ValueError, TypeError, KeyError, AttributeError, OSError, subprocess.SubprocessError):
    sys.exit("Could not verify the private approved kit. Check GitHub access and connectivity.")
PY
)" || die "Cannot confirm latest Companion and Mac client. Pairing stopped."
  APK="$selected/Companion-R012.apk"
  DESKTOP="$selected/arr-desktop-darwin-arm64"
  LATEST_READY=1
}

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

# R0.12: the built-in synchronisation engine for this Mac. The kit's copy;
# if macOS blocks it, the official release is downloaded and checked.
SYNCTHING=""
find_syncthing() {
  if [ -x "$TOOLS/syncthing" ] && [ "$(sha "$TOOLS/syncthing")" = "$ST_BIN_SHA" ]; then SYNCTHING="$TOOLS/syncthing"; return; fi
  [ "$(sha "$KIT/syncthing-darwin-arm64")" = "$ST_BIN_SHA" ] || die "The kit's synchronisation engine is not the pinned build. Download the kit again."
  if "$KIT/syncthing-darwin-arm64" --version >/dev/null 2>&1; then SYNCTHING="$KIT/syncthing-darwin-arm64"; return; fi
  say "macOS blocked the synchronisation engine in the kit."
  ask "Download Syncthing $ST_VER (about 14 MB, MPL-2.0) from GitHub into $TOOLS, checked against its published SHA-256? [y/N]"
  [ "$REPLY" = y ] || die "Allow syncthing-darwin-arm64 in System Settings → Privacy & Security, or answer y."
  /usr/bin/curl -fL --proto '=https' -o "$TOOLS/st.zip" "https://github.com/syncthing/syncthing/releases/download/$ST_VER/syncthing-macos-arm64-$ST_VER.zip"
  [ "$(sha "$TOOLS/st.zip")" = "$ST_ZIP_SHA" ] || { rm -f "$TOOLS/st.zip"; die "Syncthing download failed its checksum."; }
  (cd "$TOOLS" && /usr/bin/unzip -q -o st.zip && mv "syncthing-macos-arm64-$ST_VER/syncthing" syncthing && rm -rf st.zip "syncthing-macos-arm64-$ST_VER")
  [ "$(sha "$TOOLS/syncthing")" = "$ST_BIN_SHA" ] || die "Syncthing failed its checksum after unpacking."
  SYNCTHING="$TOOLS/syncthing"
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

# device_id prints the last paired phone, or nothing when none is saved. A
# locked or unavailable Keychain, a helper error or damaged output is not "no
# phone": stop, so a transient failure never leads to a fresh pairing.
device_id() {
  local out
  out="$("$DESKTOP" --mode devices --keychain "$HELPER" --root "$ROOT" 2>/dev/null)" \
    || die "Could not read the saved pairing from the Keychain. Unlock this Mac and run again. No new pairing was started."
  printf '%s' "$out" | /usr/bin/python3 -c 'import json,sys
d=json.loads(sys.stdin.read().strip().splitlines()[-1])["devices"]
print(d[-1]["id"] if d else "")' \
    || die "The saved pairing list could not be read. No new pairing was started."
}
job_present() { ! "$ADB" shell cmd jobscheduler get-job-state "$PKG" 7001 2>/dev/null | tr -d '\r' | grep -qi "unknown"; }
unrestricted() { "$ADB" shell dumpsys deviceidle whitelist 2>/dev/null | tr -d '\r' | grep -q "$PKG"; }
force_checkin() { [ "${FORCED:-n}" = y ] && ( sleep 5; "$ADB" shell cmd jobscheduler run -f "$PKG" 7001 >/dev/null 2>&1 || true ) & }

# recover LABEL FILTER WAIT [extra] -> one live Mac-side request (as R0.8).
recover() {
  local label="$1" filter="$2" wait="$3" t0 t1 out okbad extra="${4:-}"
  local dest="$RUN/$label"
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
  info "Start pairing and confirm your screen lock. Enter the phone’s eight-character code here. Input is hidden."
  local invitation
  IFS= read -r -s -p 'Pairing code (XXXX-XXXX): ' invitation </dev/tty || die "No code entered."
  printf '\n'
  info "Compare the next code on both screens before tapping Trust Mac."
  printf '%s\n' "$invitation" | "$DESKTOP" --mode pair7 --keychain "$HELPER" --root "$ROOT" --invite-file - --name "Test phone" || true
  unset invitation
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
  install_app; find_restic; pick_pkg; helpers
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
  [ "$PKG" = "$PKG9" ] && { ask "Does Companion show 'Last copy checked on your Mac' under Keep a copy on my Mac? [y/N]"; [ "$REPLY" = y ] && record "phone shows saved copy" PASS "owner observed" || record "phone shows saved copy" FAIL "not shown"; }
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

# ---- R0.10: live recovery and file management --------------------------

# sim_live: the kit's own checks against a simulated phone (no phone).
sim_live() {
  say "Live recovery and file management with a simulated phone (automatic, about 1 minute)"
  [ -x "$SIM" ] || die "Simulator missing from the kit."
  local W="$RUN/sim-live" url base i st job
  mkdir -p "$W"; : > "$W/ALLOW"
  "$SIM" --work "$W" --interval 2s --approve "$W/ALLOW" --second-offline=false > "$W/url" 2>"$W/log" &
  SIMPID=$!
  for _ in 1 2 3 4 5 6 7 8 9 10; do sleep 1; [ -s "$W/url" ] && break; done
  url="$(head -1 "$W/url")"; base="${url%%/?t=*}"
  [ -n "$url" ] || die "Simulator did not start."
  local C=(-s -b "$W/cj" -c "$W/cj" -H "Origin: $base")
  /usr/bin/curl -s -c "$W/cj" -L "$url" -o /dev/null
  local dev; dev="$(/usr/bin/curl "${C[@]}" "$base/api/state" | /usr/bin/python3 -c 'import json,sys;print([d["id"] for d in json.load(sys.stdin)["devices"] if d["name"].startswith("Pixel")][0])')"
  lv() { /usr/bin/curl "${C[@]}" "$base/api/live/$1" | json "$2"; }
  waitlive() { for i in $(seq 1 60); do [ "$(lv "$1" connected)" = true ] && return 0; sleep 1; done; return 1; }
  job="$(/usr/bin/curl "${C[@]}" -X POST "$base/api/devices/$dev/live" -d '{"manage":false}' | json id)"
  waitlive "$job" && record "sim: live session connects" PASS "read-only" || { record "sim: live session connects" FAIL "no connection in 60 s"; return; }
  [ "$(lv "$job" write)" = "[]" ] && record "sim: live session is read-only" PASS "" || record "sim: live session is read-only" FAIL "write scopes present"
  /usr/bin/curl "${C[@]}" -X POST "$base/api/live/$job/download" -d '{"items":[{"Scope":"DCIM","Path":"Camera/IMG_0001.jpg"},{"Scope":"Documents","Path":"notes.txt"}]}' >/dev/null
  for i in $(seq 1 30); do sleep 1; st="$(/usr/bin/curl "${C[@]}" "$base/api/live/$job" | /usr/bin/python3 -c 'import json,sys;t=json.load(sys.stdin)["transfers"];print(sum(1 for x in t if x["state"]=="done" and x["verified"]))')"; [ "$st" = 2 ] && break; done
  [ "$st" = 2 ] && record "sim: download and verify" PASS "2 files, SHA-256 checked" || record "sim: download and verify" FAIL "$st of 2"
  local code; code="$(/usr/bin/curl "${C[@]}" -o /dev/null -w '%{http_code}' -X POST "$base/api/live/$job/op" -d '{"op":"mkdir","scope":"DCIM","name":"x"}')"
  [ "$code" = 409 ] && [ ! -e "$W/phone/DCIM/x" ] && record "sim: changes refused in a read-only session" PASS "" || record "sim: changes refused in a read-only session" FAIL "HTTP $code"
  /usr/bin/curl "${C[@]}" -X POST "$base/api/live/$job/close" -d '{}' >/dev/null
  job="$(/usr/bin/curl "${C[@]}" -X POST "$base/api/devices/$dev/live" -d '{"manage":true}' | json id)"
  waitlive "$job" && record "sim: owner allows changes" PASS "simulated tap" || { record "sim: owner allows changes" FAIL "no approved session"; return; }
  head -c 3000000 /dev/urandom > "$W/up.bin"
  /usr/bin/curl "${C[@]}" -X POST --data-binary @"$W/up.bin" "$base/api/live/$job/upload?scope=DCIM&path=Camera&name=up.bin&size=3000000" >/dev/null
  /usr/bin/curl "${C[@]}" -X POST --data-binary @"$W/up.bin" "$base/api/live/$job/upload?scope=DCIM&path=Camera&name=up.bin&size=3000000" >/dev/null
  for i in $(seq 1 30); do sleep 1; [ -f "$W/phone/DCIM/Camera/up (1).bin" ] && break; done
  [ "$(sha "$W/phone/DCIM/Camera/up.bin" 2>/dev/null)" = "$(sha "$W/up.bin")" ] && [ "$(sha "$W/phone/DCIM/Camera/up (1).bin" 2>/dev/null)" = "$(sha "$W/up.bin")" ] \
    && record "sim: upload twice keeps both, verified" PASS "up.bin, up (1).bin" || record "sim: upload twice keeps both" FAIL ""
  /usr/bin/curl "${C[@]}" -X POST "$base/api/live/$job/op" -d '{"op":"trash","scope":"DCIM","path":"Camera/up (1).bin"}' >/dev/null
  [ ! -e "$W/phone/DCIM/Camera/up (1).bin" ] && ls "$W/phone/DCIM/.Android Rescue trash/"*/"up (1).bin" >/dev/null 2>&1 \
    && record "sim: delete goes to the phone's trash" PASS "" || record "sim: delete goes to the phone's trash" FAIL ""
  code="$(/usr/bin/curl "${C[@]}" -o /dev/null -w '%{http_code}' -X POST "$base/api/live/$job/op" -d '{"op":"trash","scope":"Documents","path":"notes.txt"}')"
  [ "$code" = 409 ] && [ -f "$W/phone/Documents/notes.txt" ] && record "sim: folder not opened for changes is refused" PASS "" || record "sim: folder not opened for changes is refused" FAIL "HTTP $code"
  /usr/bin/curl "${C[@]}" -X POST "$base/api/live/$job/close" -d '{}' >/dev/null
  rm -f "$W/ALLOW"
  job="$(/usr/bin/curl "${C[@]}" -X POST "$base/api/devices/$dev/live" -d '{"manage":true}' | json id)"
  for i in $(seq 1 40); do sleep 1; [ "$(lv "$job" phase)" = stopped ] && break; done
  [ "$(lv "$job" phase)" = stopped ] && record "sim: owner declines" PASS "$(lv "$job" reason)" || record "sim: owner declines" FAIL "$(lv "$job" phase)"
  kill "$SIMPID" 2>/dev/null || true; SIMPID=""
}

# checks_to_results OUT.json: one row per check reported by arr-desktop.
checks_to_results() {
  local f="$1" line name ok det
  if [ ! -s "$f" ]; then
    record "Client report" FAIL "Empty report. Inspect client.log locally."
    die "No client report. See $RUN/client.log if present. Keep raw logs private."
  fi
  /usr/bin/python3 -c 'import json,sys
d=json.loads(open(sys.argv[1]).read().strip().splitlines()[-1])
for c in d.get("checks",[]): print(("PASS" if c["ok"] else "FAIL")+"\t"+c["name"]+"\t"+c.get("detail",""))
print("INFO\tstage\t"+d.get("stage","")+" "+d.get("reason",""))
print("INFO\tfacts\t"+json.dumps(d.get("facts",{})))' "$f" 2>/dev/null | while IFS="$(printf '\t')" read -r ok name det; do record "$name" "$ok" "$det"; done
}

installed_version() {
  local dump
  dump="$("$ADB" shell dumpsys package "$PKG9" | tr -d '\r')" || die "Cannot read package details. Check USB authorisation."
  printf '%s\n' "$dump" | awk -F'versionName=' '/versionName=/ && !seen++ {sub(/[[:space:]]+$/, "", $2); print $2}'
}

require_version() {
  if [ "$1" != "$R012_VERSION" ]; then
    record install FAIL "Expected $R012_VERSION, found ${1:-no version}"
    die "Check the installed Companion package and kit. Keep the current app and pairing."
  fi
}

# The restricted APK can have the same version. Only reuse a byte-identical base APK.
same_apk() {
  local path digest
  path="$("$ADB" shell pm path "$PKG9" | tr -d '\r')" || return 1
  path="${path#package:}"
  [[ "$path" =~ ^/data/app/[a-zA-Z0-9_./=~-]+/base\.apk$ ]] || return 1
  digest="$("$ADB" shell sha256sum "$path" 2>/dev/null)" || return 1
  [ "${digest%% *}" = "$(sha "$APK")" ]
}

need_phone_ready() {
  if [ -z "$LATEST_READY" ] || ! same_apk; then install_app; fi
  PKG="$PKG9"; helpers
  fixtures; paired_or_pair
}

live_phase() {
  need_phone_ready
  say "Live recovery (no tap on the phone)"
  info "Keep USB connected for the test kit, lock the phone and leave it. Ongoing recovery must be On (it already is if you paired before)."
  ask "Speed up with one forced check (adb, development only)? [y/N]"; FORCED="$REPLY"; force_checkin
  local out="$RUN/live.json"
  "$DESKTOP" --mode live-test --keychain "$HELPER" --root "$ROOT" --device "$DEV" --wait 45m --out "$RUN/live" > "$out" 2>>"$RUN/client.log" || true
  checks_to_results "$out"
  local okbad; okbad="$(verify_copy "$RUN/live/ARR-R07-Test" "$SUMS" 2>/dev/null || echo "0 0")"
  info "Fixture files checked against this Mac's own list: ${okbad% *} matched (the rest were not chosen)."
  diag live "$(tail -1 "$out" 2>/dev/null || echo '{}')"
}

manage_phase() {
  need_phone_ready
  say "File management (the owner allows it on the phone)"
  info "Once: on the phone open Companion → My Devices → Changes from my Mac → Choose a folder for changes → Download → ARR-R07-Test → Use this folder → Allow."
  pause "When ARR-R07-Test is listed under Changes from my Mac,"
  info "This Mac now asks. On the phone tap the notification 'Your Mac asks to change files', check the folder, keep 30 minutes and tap Allow changes."
  ask "Speed up with one forced check (adb, development only)? [y/N]"; FORCED="$REPLY"; force_checkin
  local out="$RUN/manage.json" extra=""
  [ "${1:-}" = stop ] && extra="--stop-test"
  [ -n "$extra" ] && info "Near the end a 512 MiB upload starts. When asked, tap Stop in Companion's notification (or Stop changes now in My Devices)."
  "$DESKTOP" --mode manage-test --keychain "$HELPER" --root "$ROOT" --device "$DEV" --wait 30m --big-mib 64 --many 100 $extra > "$out" 2>>"$RUN/client.log" || true
  checks_to_results "$out"
  local folder; folder="$(printf '%s' "$(tail -1 "$out")" | json facts.test_folder)"
  if [ -n "$folder" ]; then
    local onphone="$PHONE_DIR/${folder#*/}"
    local n; n="$("$ADB" shell "ls '$onphone/Sub' 2>/dev/null | wc -l" | tr -d '\r ')"
    [ "$n" = 102 ] && record "phone holds the uploads (adb listing)" PASS "$n items" || record "phone holds the uploads (adb listing)" FAIL "$n items"
    "$ADB" shell "ls '$PHONE_DIR/.Android Rescue trash' >/dev/null 2>&1" && record "trash folder on the phone" PASS "" || record "trash folder on the phone" FAIL "missing"
    [ -z "$("$ADB" shell "ls -a '$onphone' | grep '^.arr-upload-'" | tr -d '\r')" ] && record "no partial uploads left visible" PASS "" || record "no partial uploads left visible" INFO "a hidden part file remains (expected only after Stop)"
  fi
  ask "Did the phone show a notification with Stop while changes were allowed? [y/N]"
  [ "$REPLY" = y ] && record "visible notification while changes allowed" PASS "owner observed" || record "visible notification while changes allowed" FAIL ""
  ask "In Companion → My Devices → Activity, are the change request, approval and change counts listed (no file names)? [y/N]"
  [ "$REPLY" = y ] && record "history shows the session" PASS "owner observed" || record "history shows the session" FAIL ""
  diag manage "$(tail -1 "$out" 2>/dev/null || echo '{}')"
}

decline_phase() {
  need_phone_ready
  say "The owner declines"
  info "This Mac asks to change files. On the phone tap the notification, then Decline."
  local out="$RUN/decline.json"
  "$DESKTOP" --mode manage-test --keychain "$HELPER" --root "$ROOT" --device "$DEV" --wait 30m > "$out" 2>>"$RUN/client.log" || true
  [ "$(printf '%s' "$(tail -1 "$out")" | json declined)" = true ] && record "decline ends the request" PASS "nothing changed" \
    || record "decline ends the request" FAIL "$(printf '%s' "$(tail -1 "$out")" | json stage) $(printf '%s' "$(tail -1 "$out")" | json reason)"
}

# ---- R0.12 -------------------------------------------------------------

doctor() {
  say "Checking this Mac"
  verify_kit
  local arch os mem free
  arch="$(uname -m)"; os="$(sw_vers -productVersion 2>/dev/null || uname -r)"
  mem="$(( $(sysctl -n hw.memsize 2>/dev/null || echo 0) / 1073741824 ))"
  free="$(df -k "$HOME" | awk 'NR==2 {print int($4/1048576)}')"
  record "this Mac" INFO "$arch, macOS $os, ${mem} GB memory, ${free} GB free"
  [ "${free:-0}" -ge 2 ] && record "free space for tests" PASS "${free} GB" || record "free space for tests" FAIL "needs 2 GB free in your home folder"
  /usr/bin/python3 -c 'import sys; sys.exit(0 if sys.version_info >= (3, 8) else 1)' 2>/dev/null && record "python3 (macOS)" PASS "$(/usr/bin/python3 -V 2>&1)" \
    || record "python3 (macOS)" FAIL "run xcode-select --install"
  xcrun --find swiftc >/dev/null 2>&1 && record "Apple Command Line Tools" PASS "" || record "Apple Command Line Tools" FAIL "run xcode-select --install, then again"
  find_syncthing && record "synchronisation engine" PASS "$("$SYNCTHING" --version | cut -d' ' -f1-2), pinned build" || true
  helpers; keychain_selftest
  find_restic && record restic PASS "$("$RESTIC" version | cut -d' ' -f1-2)" || true
  if command -v adb >/dev/null 2>&1 || [ -x "$TOOLS/platform-tools/adb" ]; then
    find_adb; local n; n="$(phone_count)"
    [ "$n" = 1 ] && record "test phone over USB" PASS "Android $("$ADB" shell getprop ro.build.version.release | tr -d '\r')" || record "test phone over USB" INFO "$n phones connected (connect one for the phone phases)"
  else
    record "adb" INFO "not installed yet; the phone phases offer to download Google's platform tools"
  fi
}

# with_app CMD...: runs My Devices in the background for scripted checks.
APPPID=""; APPURL=""
start_app() {
  [ -n "$SYNCTHING" ] || find_syncthing
  [ -n "$RESTIC" ] || find_restic
  "$DESKTOP" --mode app --no-browser --keychain "$HELPER" --vault-keychain "$VHELPER" --restic "$RESTIC" --root "$ROOT" --port 0 --syncthing "$SYNCTHING" 2>"$RUN/app.log" &
  APPPID=$!; SIMPID="$APPPID"
  local i; for i in $(seq 1 30); do sleep 1; APPURL="$(sed -n 's/^Open: //p' "$RUN/app.log" | head -1)"; [ -n "$APPURL" ] && return 0; done
  die "My Devices did not start (see $RUN/app.log)."
}
stop_app() { [ -n "$APPPID" ] && kill "$APPPID" 2>/dev/null || true; APPPID=""; SIMPID=""; }

folders_phase() { # [label] [--base path]
  local label="${1:-folders}"; shift || true
  start_app
  info "This Mac now asks the phone. On the phone tap 'Your Mac asks to change files', check what it shows, keep 30 minutes and tap Allow changes."
  ask "Speed up with one forced check (adb, development only)? [y/N]"; FORCED="$REPLY"; force_checkin
  /usr/bin/python3 "$KIT/folders.py" "$APPURL" "$DEV" --wait 1800 --small 300 --big-mib 16 "$@" > "$RUN/$label.json" 2>>"$RUN/client.log" || true
  stop_app
  checks_to_results "$RUN/$label.json"
  local folder files n; folder="$(tail -1 "$RUN/$label.json" | json facts.test_folder)"; files="$(tail -1 "$RUN/$label.json" | json facts.files)"
  if [ -n "$folder" ] && [ -n "$files" ]; then
    local onphone="$PHONE_DIR/${folder#*/}"
    case "$folder" in "Internal storage/"*) onphone="/sdcard/${folder#Internal storage/}";; esac
    n="$("$ADB" shell "find '$onphone' -type f 2>/dev/null | wc -l" | tr -d '\r ')"
    [ "$n" = "$((files * 2))" ] && record "phone holds the folder and its copy (adb)" PASS "$n files" || record "phone holds the folder and its copy (adb)" FAIL "$n files, expected $((files * 2))"
  fi
  diag "$label" "$(tail -1 "$RUN/$label.json" 2>/dev/null || echo '{}')"
}

quick() {
  local t0; t0="$(now)"
  say "Quick acceptance (about 15–20 minutes)"
  latest_pair; verify_kit; find_restic; helpers; keychain_selftest
  install_app
  live_phase
  say "Approved upload and whole-folder operations (only folders you opened for changes)"
  info "Once, if not done in R0.10: Companion → My Devices → Changes from my Mac → Choose a folder for changes → Download → ARR-R07-Test → Use this folder → Allow."
  pause "When ARR-R07-Test is listed under Changes from my Mac,"
  folders_phase folders
  sync_phase
  record "quick acceptance time" INFO "$(( ($(now) - t0) / 60 )) minutes"
}

storage_all_phase() {
  need_phone_ready
  say "All shared storage (experimental, your choice on the phone)"
  info "On the phone: My Devices → What your Mac can reach when you allow it → All shared storage → read the text → Continue to Android setting → turn on 'Allow access to manage all files' for Companion → back."
  pause "When My Devices says 'All shared storage can be offered',"
  local op
  op="$("$ADB" shell appops get "$PKG9" MANAGE_EXTERNAL_STORAGE | tr -d '\r')" || die "Could not inspect All files access."
  case "$op" in
    *allow*) record "All files access granted by the owner" PASS "";;
    *) record "All files access granted by the owner" FAIL "Android does not report it as allowed"; return;;
  esac
  info "When the request arrives, choose Where: All shared storage, keep 'Also allow changes', tap Allow changes."
  folders_phase storage-all --base "Download/ARR-R07-Test"
}

revoke_phase() {
  need_phone_ready
  say "Ending access during a session"
  start_app
  local job t0 t1 ph; job="$(/usr/bin/curl -s -b "$RUN/cj" -c "$RUN/cj" -L "$APPURL" -o /dev/null; /usr/bin/curl -s -b "$RUN/cj" -H "Origin: ${APPURL%%/?t=*}" -X POST "${APPURL%%/?t=*}/api/devices/$DEV/live" -d '{"manage":true}' | json id)"
  info "On the phone allow the request (All shared storage if you set it up, otherwise your folder)."
  for _ in $(seq 1 900); do sleep 2; [ "$(/usr/bin/curl -s -b "$RUN/cj" "${APPURL%%/?t=*}/api/live/$job" | json connected)" = true ] && break; done
  info "Now end it on the phone: turn off All files access for Companion in Android settings, or tap Stop in Companion's notification."
  t0="$(now)"
  for _ in $(seq 1 300); do sleep 1; [ "$(/usr/bin/curl -s -b "$RUN/cj" "${APPURL%%/?t=*}/api/live/$job" | json connected)" != true ] && break; done
  t1="$(now)"
  ph="$(/usr/bin/curl -s -b "$RUN/cj" "${APPURL%%/?t=*}/api/live/$job" | json connected)"
  ask "How did you end it? (setting / stop)"; local how="$REPLY"
  [ "$ph" != true ] && record "ending access on the phone ($how)" PASS "the Mac lost access $((t1 - t0)) s after the prompt" || record "ending access on the phone ($how)" FAIL "still connected after 5 minutes"
  stop_app
}

interrupted_phase() {
  need_phone_ready
  say "Interrupted transfer"
  start_app
  local base="${APPURL%%/?t=*}" job gid st
  /usr/bin/curl -s -b "$RUN/cj" -c "$RUN/cj" -L "$APPURL" -o /dev/null
  job="$(/usr/bin/curl -s -b "$RUN/cj" -H "Origin: $base" -X POST "$base/api/devices/$DEV/live" -d '{"manage":false}' | json id)"
  info "Lock the phone and leave it. This Mac connects at the next check-in (no tap)."
  ask "Speed up with one forced check (adb)? [y/N]"; FORCED="$REPLY"; force_checkin
  for _ in $(seq 1 900); do sleep 2; [ "$(/usr/bin/curl -s -b "$RUN/cj" "$base/api/live/$job" | json connected)" = true ] && break; done
  local scope; scope="$(/usr/bin/curl -s -b "$RUN/cj" "$base/api/live/$job" | /usr/bin/python3 -c 'import json,sys;print(json.load(sys.stdin)["scopes"][0])')"
  gid="$(/usr/bin/curl -s -b "$RUN/cj" -H "Origin: $base" -X POST "$base/api/live/$job/download-tree" -d "{\"items\":[{\"scope\":\"$scope\",\"path\":\"\",\"dir\":true}],\"conflict\":\"keep\"}" | json group)"
  info "While the download runs, turn on airplane mode for about 20 seconds, then turn it off again."
  pause "When airplane mode is off again,"
  for _ in $(seq 1 900); do sleep 2; st="$(/usr/bin/curl -s -b "$RUN/cj" "$base/api/live/$job" | /usr/bin/python3 -c "import json,sys
g=[x for x in json.load(sys.stdin)['groups'] if x['id']=='$gid']
print(g[0]['state'] if g and g[0].get('finished') else '')")"; [ -n "$st" ] && break; done
  [ "$st" = done ] && record "interrupted folder download finishes, every file verified" PASS "" || record "interrupted folder download" FAIL "state: ${st:-still running}"
  /usr/bin/curl -s -b "$RUN/cj" -H "Origin: $base" -X POST "$base/api/live/$job/close" -d '{}' >/dev/null
  stop_app
}

background_phase() {
  verify_kit; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run quick first."; SUMS="$OLDFIX/SUMS"; [ -f "$SUMS" ] || SUMS="$ACC/fixtures/SUMS"
  say "Background recovery"
  info "Unplug the phone, lock it and leave it for at least 20 minutes. Do not open Companion."
  pause "When the phone has been locked for a while,"
  recover background-documents documents 2h
}

rehearse_all() {
  verify_kit; find_restic
  sim_live
  say "Whole-folder operations with a simulated phone"
  local W="$RUN/simf"; mkdir -p "$W"
  "$SIM" --work "$W" --interval 2s --second-offline=false > "$W/url" 2>"$W/log" &
  SIMPID=$!
  for _ in 1 2 3 4 5 6 7 8 9 10; do sleep 1; [ -s "$W/url" ] && break; done
  /usr/bin/python3 "$KIT/folders.py" "$(head -1 "$W/url")" Pixel --wait 120 --small 300 --big-mib 16 > "$W/out.json" 2>>"$RUN/client.log" || true
  kill "$SIMPID" 2>/dev/null || true; SIMPID=""
  sed -i.bak 's/"name": "/"name": "sim: /g' "$W/out.json" 2>/dev/null || true
  checks_to_results "$W/out.json"
  sim_rehearsal
  sim_sync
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

# ---- R0.12: integrated synchronisation ---------------------------------

# api METHOD PATH [BODY]: My Devices' own page API (token cookie, loopback).
api() {
  local base="${APPURL%%/?t=*}"
  [ -f "$RUN/cj" ] || /usr/bin/curl -s -c "$RUN/cj" -L "$APPURL" -o /dev/null
  local body='{}'; [ -n "${3:-}" ] && body="$3"
  if [ "$1" = GET ]; then /usr/bin/curl -s -b "$RUN/cj" "$base$2"; else /usr/bin/curl -s -b "$RUN/cj" -H "Origin: $base" -X POST "$base$2" -d "$body"; fi
}
# synced FIELD: one value of this phone's synchronisation view.
synced() { api GET /api/state | /usr/bin/python3 -c 'import json,sys
d=[x for x in json.load(sys.stdin)["devices"] if x["id"]==sys.argv[1]]
v=(d[0].get("synced") or {}) if d else {}
f=sys.argv[2]
if f=="uptodate": print("yes" if v.get("connected") and v.get("folders") and all(x["state"]=="up to date" for x in v["folders"]) else "no")
elif f=="folder":
    fs=v.get("folders",[]); want=sys.argv[3] if len(sys.argv)>3 else "ARR-R07-Test"
    print(next((x["folder"] for x in fs if x.get("label")==want), fs[0]["folder"] if fs else ""))
else: print(v.get(f,""))' "$DEV" "$@"; }

# sync_fixture N_SMALL BIG_MIB: fresh synthetic files under Sync-R012 on the phone.
sync_fixture() {
  local d="$ACC/sync-fixture" i
  rm -rf "$d"; mkdir -p "$d/Sync-R012/Photos/Burst" "$d/Sync-R012/Notes/a/b/c" "$d/Sync-R012/Empty/Deeper"
  for i in $(seq 1 "$1"); do head -c $(( 2000 + i * 37 )) /dev/urandom > "$d/Sync-R012/Notes/note-$(printf %04d "$i").txt"; done
  for i in 1 2 3 4 5 6 7 8; do head -c $(( 700 * 1024 + i )) /dev/urandom > "$d/Sync-R012/Photos/Burst/BURST_$i.jpg"; done
  head -c 4096 /dev/urandom > "$d/Sync-R012/Notes/a/b/c/deep.txt"
  cp "$d/Sync-R012/Photos/Burst/BURST_1.jpg" "$d/Sync-R012/Photos/duplicate-of-burst-1.jpg"
  [ "$2" -gt 0 ] && head -c $(( $2 * 1048576 )) /dev/urandom > "$d/Sync-R012/Photos/VID_large.mp4"
  (cd "$d" && find Sync-R012 -type f | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) > "$ACC/sync-SUMS"
  "$ADB" shell "rm -rf '$SYNC_DIR'" >/dev/null 2>&1 || true
  "$ADB" push "$d/Sync-R012" "$PHONE_DIR/" >/dev/null
  SYNC_BYTES="$(du -sk "$d/Sync-R012" | cut -f1)"
}

# wait_synced SECONDS: until the Mac reports every folder up to date and
# the fixture hash-matches there. Sets SYNC_SECONDS and SYNC_OKBAD.
wait_synced() {
  local t0 i dest; t0="$(now)"; SYNC_OKBAD="0 0"
  for i in $(seq 1 $(( $1 / 3 ))); do
    sleep 3
    if [ "$(synced uptodate)" = yes ]; then
      dest="$(synced folder)"
      SYNC_OKBAD="$(verify_copy "$dest" "$ACC/sync-SUMS")"
      [ "${SYNC_OKBAD#* }" = 0 ] && break
    fi
  done
  SYNC_SECONDS=$(( $(now) - t0 ))
}

need_sync_ready() {
  need_phone_ready; find_syncthing; find_restic
  case "$("$ADB" shell appops get "$PKG9" MANAGE_EXTERNAL_STORAGE 2>/dev/null | tr -d '\r')" in
    *allow*) ;;
    *) info "Synchronisation reads the folders you choose directly, which Android allows only with All files access."
       info "On the phone: My Devices → What your Mac can reach when you allow it → All shared storage → Continue → allow Companion → back."
       pause "When All files access is on,";;
  esac
  "$ADB" shell appops get "$PKG9" MANAGE_EXTERNAL_STORAGE | grep -E '(^|[ :])allow([;[:space:]]|$)' >/dev/null || die "Sync needs All files access for the main Companion APK. Retry the sync phase after granting it."
  start_app
}

sync_on_phone() {
  if [ "$(synced linked)" = True ] || [ "$(synced linked)" = true ]; then info "Synchronisation is already set up with this Mac."; return; fi
  say "Turn on synchronisation on the phone (once)"
  info "Companion → My Devices → Keep selected files synchronised → tick it → choose ARR-R07-Test → OK → read the text → Turn on."
  info "Nothing to do on this Mac: it sets itself up from the phone's sealed message. The first run starts at the next check-in."
  ask "Speed up with one forced check (adb, development only)? [y/N]"; FORCED="$REPLY"; force_checkin
  local i; for i in $(seq 1 600); do sleep 3; [ "$(synced linked)" = True ] && break; done
  [ "$(synced linked)" = True ] && record "sync: set up from the phone, nothing typed on the Mac" PASS "" || { record "sync: set up from the phone" FAIL "the Mac received no offer in 30 minutes"; return 1; }
}

sync_phase() {
  need_sync_ready
  local t0
  say "Quick synchronisation test (built-in engine, direct)"
  info "Phone and Mac on the same Wi-Fi for this part. Companion's 'Only on Wi-Fi' can stay on."
  sync_fixture 300 64
  sync_on_phone || { stop_app; return 1; }
  info "On the phone tap Synchronise now (or wait for the Mac's request at the next check-in)."
  wait_synced 1800
  [ "${SYNC_OKBAD#* }" = 0 ] && [ "${SYNC_OKBAD% *}" -gt 0 ] \
    && record "sync: files arrive verified (nested, empty, duplicate, 64 MiB)" PASS "${SYNC_OKBAD% *} files, about $((SYNC_BYTES / 1024)) MiB in ${SYNC_SECONDS} s; $( [ "$(synced slow)" = True ] && echo relay || echo direct )" \
    || record "sync: files arrive verified" FAIL "verified ${SYNC_OKBAD% *}, missing or different ${SYNC_OKBAD#* } after ${SYNC_SECONDS} s"
  diag sync "{\"seconds\":$SYNC_SECONDS,\"kib\":$SYNC_BYTES,\"relay\":$( [ "$(synced slow)" = True ] && echo true || echo false )}"
  ask "Did the phone show 'Synchronising with your Mac' with progress and a Stop button? [y/N]"
  [ "$REPLY" = y ] && record "sync: visible notification with Stop" PASS "owner observed" || record "sync: visible notification with Stop" FAIL ""
  ask "Did the window end by itself within about a minute of being up to date? [y/N]"
  [ "$REPLY" = y ] && record "sync: the engine stops when done" PASS "owner observed" || record "sync: the engine stops when done" FAIL ""
  say "A deletion on the phone stays on this Mac as an earlier version"
  local dest gone; dest="$(synced folder)"
  "$ADB" shell "rm '$SYNC_DIR/Notes/note-0001.txt'"
  info "On the phone tap Synchronise now."
  for _ in $(seq 1 300); do sleep 3; [ ! -e "$dest/Sync-R012/Notes/note-0001.txt" ] && break; done
  gone="$(find "$dest/.stversions" -name 'note-0001*' 2>/dev/null | sed -n '1p' || true)"
  [ ! -e "$dest/Sync-R012/Notes/note-0001.txt" ] && [ -n "$gone" ] && record "sync: deleted on the phone, earlier version kept here" PASS "" \
    || record "sync: deleted on the phone, earlier version kept here" FAIL "$( [ -n "$gone" ] && echo 'mirror still has it' || echo 'no earlier version found')"
  say "Stop part-way, then resume"
  head -c $((512 * 1048576)) /dev/urandom > "$ACC/stop-512MiB.bin"
  "$ADB" push "$ACC/stop-512MiB.bin" "$SYNC_DIR/Photos/" >/dev/null
  info "On the phone tap Synchronise now. When the notification shows MB left to send, tap Stop."
  for _ in $(seq 1 600); do sleep 2; [ "$(synced need_bytes)" -gt 0 ] 2>/dev/null && [ "$(synced connected)" = True ] && break; done
  for _ in $(seq 1 300); do sleep 2; [ "$(synced connected)" = False ] && break; done
  [ "$(synced connected)" = False ] && record "sync: Stop ends the engine" PASS "this Mac lost the connection" || record "sync: Stop ends the engine" FAIL "still connected"
  info "Tap Synchronise now again."
  t0="$(now)"
  for _ in $(seq 1 900); do sleep 2; [ "$(sha "$dest/Sync-R012/Photos/stop-512MiB.bin" 2>/dev/null)" = "$(sha "$ACC/stop-512MiB.bin")" ] && break; done
  [ "$(sha "$dest/Sync-R012/Photos/stop-512MiB.bin" 2>/dev/null)" = "$(sha "$ACC/stop-512MiB.bin")" ] \
    && record "sync: resumes after Stop, 512 MiB verified" PASS "$(( $(now) - t0 )) s after the second start" || record "sync: resumes after Stop" FAIL "not complete after 30 minutes"
  rm -f "$ACC/stop-512MiB.bin"
  stop_app
}

sync_relay_phase() {
  need_sync_ready
  say "Synchronisation through Syncthing's public relays"
  info "Phone: turn Wi-Fi off (mobile data on). In Companion untick 'Only on Wi-Fi' under Keep selected files synchronised."
  info "Data use: about 256 MiB of mobile data. Relays are run by Syncthing volunteers: speed varies and is not guaranteed."
  ask "Continue? [y/N]"; [ "$REPLY" = y ] || { stop_app; return; }
  sync_fixture 50 256
  sync_on_phone || { stop_app; return 1; }
  info "On the phone tap Synchronise now."
  wait_synced 3600
  local path; [ "$(synced slow)" = True ] && path=relay || path=direct
  [ "${SYNC_OKBAD#* }" = 0 ] && [ "${SYNC_OKBAD% *}" -gt 0 ] \
    && record "sync over independent networks ($path)" PASS "$((SYNC_BYTES / 1024)) MiB in ${SYNC_SECONDS} s ($(( SYNC_BYTES / 1024 / (SYNC_SECONDS + 1) )) MiB/s)" \
    || record "sync over independent networks" FAIL "verified ${SYNC_OKBAD% *} of $(wc -l < "$ACC/sync-SUMS") after ${SYNC_SECONDS} s"
  [ "$path" = relay ] || record "relay path" INFO "the engines found a direct path, so no relay was needed"
  ask "Which networks? (for example: phone Jio 5G, Mac home fibre)"; record "sync networks" INFO "$REPLY"
  info "You can turn 'Only on Wi-Fi' back on."
  stop_app
}

sync_1gib_phase() {
  need_sync_ready
  say "One representative 1 GiB video"
  sync_fixture 0 1024
  sync_on_phone || { stop_app; return 1; }
  info "On the phone tap Synchronise now."
  wait_synced 7200
  [ "${SYNC_OKBAD#* }" = 0 ] && record "sync: 1 GiB verified ($( [ "$(synced slow)" = True ] && echo relay || echo direct ))" PASS "${SYNC_SECONDS} s ($(( 1024 / (SYNC_SECONDS + 1) )) MiB/s)" \
    || record "sync: 1 GiB" FAIL "not verified after ${SYNC_SECONDS} s"
  diag sync1g "{\"seconds\":$SYNC_SECONDS}"
  ask "Battery use reported for Companion afterwards (Settings → Battery), or leave blank:"; [ -n "$REPLY" ] && record "sync battery use" INFO "$REPLY (owner reading)"
  stop_app
}

sync_off_phase() {
  need_sync_ready
  say "Turning synchronisation off"
  info "On the phone untick Keep selected files synchronised."
  ask "Speed up with one forced check (adb, development only)? [y/N]"; FORCED="$REPLY"; force_checkin
  local i; for i in $(seq 1 600); do sleep 3; [ "$(synced linked)" != True ] && break; done
  [ "$(synced linked)" != True ] && record "sync off: this Mac stops receiving" PASS "files already here stay" || record "sync off" FAIL "still set up after 30 minutes"
  stop_app
}

# sim_sync: the kit's own synchronisation checks against a simulated phone
# that runs Companion's engine code with this kit's Syncthing (no phone).
sim_sync() {
  say "Synchronisation with a simulated phone (automatic, about 1 minute)"
  find_syncthing
  local W="$RUN/sim-sync" url base i t0
  mkdir -p "$W"
  "$SIM" --work "$W" --interval 2s --second-offline=false --sync-engine "$SYNCTHING" --sync-off-file "$W/OFF" > "$W/url" 2>"$W/log" &
  SIMPID=$!
  for _ in 1 2 3 4 5 6 7 8 9 10; do sleep 1; [ -s "$W/url" ] && break; done
  APPURL="$(head -1 "$W/url")"; [ -n "$APPURL" ] || die "Simulator did not start."
  DEV="$(api GET /api/state | /usr/bin/python3 -c 'import json,sys;print([d["id"] for d in json.load(sys.stdin)["devices"] if d["name"].startswith("Pixel")][0])')"
  t0="$(now)"
  for i in $(seq 1 60); do sleep 2; [ "$(synced uptodate)" = yes ] && break; done
  (cd "$W/phone/DCIM" && find . -type f ! -name .stignore | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) > "$W/SUMS"
  local okbad; okbad="$(verify_copy "$(synced folder Camera)" "$W/SUMS")"
  [ "$(synced auto)" = True ] && [ "${okbad#* }" = 0 ] && [ "${okbad% *}" -gt 0 ] \
    && record "sim: synchronisation sets itself up and copies, verified" PASS "${okbad% *} files in $(( $(now) - t0 )) s, nothing typed" \
    || record "sim: synchronisation sets itself up and copies" FAIL "verified ${okbad% *}, wrong or missing ${okbad#* }"
  local cam; cam="$(synced folder Camera)"
  rm -f "$W/phone/DCIM/Camera/IMG_0001.jpg"
  api POST "/api/devices/$DEV/sync/now" >/dev/null
  for i in $(seq 1 60); do sleep 2; [ ! -e "$cam/Camera/IMG_0001.jpg" ] && break; done
  [ ! -e "$cam/Camera/IMG_0001.jpg" ] && find "$cam/.stversions" -name 'IMG_0001*' | grep -q . \
    && record "sim: deletion kept here as an earlier version" PASS "" || record "sim: deletion kept here as an earlier version" FAIL ""
  : > "$W/OFF"
  for i in $(seq 1 60); do sleep 2; [ -z "$(synced linked)" ] && break; done
  [ -z "$(synced linked)" ] && [ -d "$cam/Camera" ] && record "sim: turning it off stops receiving, files stay" PASS "" || record "sim: turning it off stops receiving" FAIL ""
  kill "$SIMPID" 2>/dev/null || true; SIMPID=""; APPURL=""; rm -f "$RUN/cj"
}

cloud_phase() {
  verify_kit; find_restic; helpers; DEV="$(device_id)"; [ -n "$DEV" ] || die "Run saved first."
  [ -x "$TOOLS/rclone" ] || die "Run: bash accept-r012.sh providers"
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
  latest_pair; verify_kit; find_adb; phone >/dev/null
  say "Update Companion to R0.12"
  local have; have="$(installed_version)"
  if [ "$have" = "$R012_VERSION" ] && same_apk; then
    info "Installed APK matches the kit SHA-256. Skipping reinstall."
  else
    info "Installing the verified kit APK in place (previous version ${have:-none})."
    if ! "$ADB" install -r "$APK" >"$RUN/.install" 2>&1 || grep -Eq 'Failure \[|INSTALL_FAILED_' "$RUN/.install"; then
      record install FAIL "ADB rejected installation"
      grep -q INSTALL_FAILED_UPDATE_INCOMPATIBLE "$RUN/.install" && die "Signing key mismatch. Do not uninstall. Keep the original data."
      die "Install failed: $(tail -1 "$RUN/.install")"
    fi
    rm -f "$RUN/.install"
    have="$(installed_version)"
  fi
  require_version "$have"
  same_apk || { record install FAIL "Installed APK digest mismatch or unreadable"; die "Could not verify the installed APK. Keep existing data. Pairing stopped."; }
  record install PASS "Companion $have, verified $(sha "$APK" | cut -c1-12)"
  local perms dump
  dump="$("$ADB" shell dumpsys package "$PKG9")" || die "Could not inspect permissions over USB."
  [[ "$dump" = *versionName=* ]] || die "Missing package details during permission check."
  perms="$(echo "$dump" | tr -d '\r' | grep -Ec 'READ_EXTERNAL_STORAGE|WRITE_EXTERNAL_STORAGE|BIND_ACCESSIBILITY|SYSTEM_ALERT_WINDOW' || true)"
  [ "$perms" = 0 ] && record "no legacy storage, overlay or accessibility permission" PASS "" || { record "no legacy storage, overlay or accessibility permission" FAIL "$perms found"; die "Unexpected permissions. Stop testing this build."; }
  local op
  op="$("$ADB" shell appops get "$PKG9" MANAGE_EXTERNAL_STORAGE | tr -d '\r')" || die "Could not inspect All files access."
  case "$op" in
    *allow*) record "All files access after update" INFO "the owner had allowed it earlier";;
    *deny*|*ignore*|*default*|*"No operations"*) record "All files access after update" INFO "not granted";;
    *) record "All files access after update" INFO "unknown; verify in Android settings";;
  esac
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
  info "If this failed with 'no direct path', synchronised folders still arrive through relays (bash accept-r012.sh sync-relay) and saved copies still work."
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
  local out="$ACC/R012-results-$(date +%Y%m%d-%H%M%S).zip"
  (cd "$ACC" && find . -name 'results.md' -o -name 'diagnostics.json' | /usr/bin/zip -q "$out" -@) && info "Combined reviewed results: $out" || info "No results yet."
  rm -rf "$RUN"
}

status() { [ -f "$STATE/history.txt" ] && cat "$STATE/history.txt" || echo "No results yet."; trap - EXIT; rm -rf "$RUN"; }

cleanup() {
  find_adb
  ask "Remove the synthetic folder ARR-R07-Test from the phone, including the R0.10 test folders and its .Android Rescue trash? Real files are not touched. [y/N]"
  [ "$REPLY" = y ] && "$ADB" shell "rm -rf $PHONE_DIR" && record cleanup PASS "synthetic folder removed from the phone"
  ask "Remove this kit's test downloads and run folders on this Mac ($ACC)? Results you exported stay. [y/N]"
  if [ "$REPLY" = y ]; then
    find "$ACC" -maxdepth 1 -name 'run-*' ! -path "$RUN" -exec rm -rf {} + 2>/dev/null || true
    rm -rf "$ACC/fixtures"; record "mac cleanup" PASS "test downloads removed"
  fi
  info "Saved copies of the synthetic files stay in $ROOT/Saved copies until you delete that folder."
  rm -rf "$ACC/sync-fixture" "$ACC/sync-SUMS"
  info "Synchronised test files on this Mac stay under $ROOT/<phone>/Synced until you delete them."
  info "On the phone: My Devices → untick Keep selected files synchronised stops synchronisation at once."
  info "On the phone: My Devices → Changes from my Mac → Stop allowing changes ends write access at once."
  info "To end all access: on the phone My Devices → Remove computer; on this Mac open My Devices → Forget this phone."
}

case "$PHASE" in
  quick|smoke) quick ;;
  doctor) doctor ;;
  storage-all) storage_all_phase ;;
  revoke) revoke_phase ;;
  interrupted) interrupted_phase ;;
  background) background_phase ;;
  live) live_phase ;;
  manage) manage_phase ;;
  manage-stop) manage_phase stop ;;
  decline) decline_phase ;;
  rehearse-live) verify_kit; sim_live ;;
  rehearse-all) rehearse_all ;;
  saved) saved_phase ;;
  offmac) offmac_phase ;;
  providers) providers ;;
  sync) sync_phase ;;
  sync-relay) sync_relay_phase ;;
  sync-1gib) sync_1gib_phase ;;
  sync-off) sync_off_phase ;;
  rehearse-sync) verify_kit; sim_sync ;;
  cloud) cloud_phase ;;
  install) install_app ;;
  extended) extended ;;
  independent) independent ;;
  reboot) reboot_phase ;;
  unavailable) unavailable ;;
  rehearse) rehearse_all ;;
  rehearse-browser) rehearse ;;
  rehearse-saved) verify_kit; find_restic; sim_rehearsal ;;
  fallback) fallback_phase ;;
  wake) wake_phase ;;
  export) export_all ;;
  status) status ;;
  cleanup) cleanup ;;
  menu) trap - EXIT; rm -rf "$RUN"; sed -n '2,24p' "$0"; exit 0 ;;
  *) die "Unknown phase. Run without arguments for the menu." ;;
esac
