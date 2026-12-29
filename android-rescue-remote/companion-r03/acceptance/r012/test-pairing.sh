#!/bin/bash
# Exercise the real quick prompt with synthetic input and a fake desktop.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
python3 - "$here/accept-r012.sh" <<'PY'
import pathlib, subprocess, sys, tempfile
script = pathlib.Path(sys.argv[1]).read_text()
def function(name):
    return script.split(name + "() {", 1)[1].split("\n}", 1)[0]
body = function("paired_or_pair")
lookup = function("device_id")
assert "pbpaste" not in body and ".invite" not in body
assert "grep" not in body and "| tail" not in body and "2>/dev/null" not in body.split("--mode pair7", 1)[1].split("\n", 1)[0], \
    "the pairing command's output must reach the owner unfiltered"
stub = """
set -eu
info() { :; }
say() { :; }
die() { printf '%s\\n' "$*" >&2; exit 1; }
record() { :; }
HELPER=dummy ROOT=dummy DESKTOP=desktop
"""
# 1. First pairing: the code is read hidden from the terminal, passed on
#    stdin only, and the comparison lines reach the owner unfiltered.
pair = stub + """
device_id() { :; }
desktop() {
  [[ "$*" == *"--invite-file -"* && "$*" != *A7K2* ]] || exit 1
  read -r code
  [[ "$code" == A7K2-M9XP ]] || exit 1
  printf '\\n  Do these match?  123 456\\n  Visual check only: compare it with the phone and never type it anywhere.\\n  Tap Trust Mac on the phone only if every digit matches. Otherwise tap Deny.\\n' >&2
}
"""
run = subprocess.run(["/bin/bash", "-c", pair + "pair() {\n" + body.replace("</dev/tty", "") + "\n}\npair"],
                     input="A7K2-M9XP\n", capture_output=True, text=True)
assert "  Do these match?  123 456" in run.stderr and "Visual check only" in run.stderr and "Tap Trust Mac" in run.stderr
assert "A7K2" not in run.stdout + run.stderr
assert run.returncode == 1  # no stored pairing in this simulation
print("PASS: comparison and trust instructions visible, pairing code hidden")
# 2. A locked or unavailable Keychain must stop the run. It is never read as
#    "no paired phone", so no fresh pairing (and no new trust) can start.
with tempfile.TemporaryDirectory() as tmp:
    marker = pathlib.Path(tmp) / "paired"
    locked = stub + f"""
desktop() {{
  case "$*" in
    *"--mode devices"*) exit 1;;
    *"--mode pair7"*) touch '{marker}'; exit 0;;
  esac
}}
device_id() {{
{lookup}
}}
"""
    run = subprocess.run(["/bin/bash", "-c", locked + "pair() {\n" + body.replace("</dev/tty", "") + "\n}\npair"],
                         input="A7K2-M9XP\n", capture_output=True, text=True)
    assert run.returncode != 0 and "No new pairing was started" in run.stderr, run.stderr
    assert not marker.exists(), "a Keychain failure started a new pairing"
    print("PASS: unavailable Keychain stops the run without pairing")
    # 3. An existing trusted phone is reused: no prompt, no pairing command.
    known = stub + f"""
desktop() {{
  case "$*" in
    *"--mode devices"*) printf '{{"event":"devices","devices":[{{"id":"abcd1234"}}]}}\\n';;
    *"--mode pair7"*) touch '{marker}'; exit 0;;
  esac
}}
device_id() {{
{lookup}
}}
"""
    run = subprocess.run(["/bin/bash", "-c", known + "pair() {\n" + body.replace("</dev/tty", "") + "\n}\npair; echo DEV=$DEV"],
                         input="", capture_output=True, text=True)
    assert run.returncode == 0 and "DEV=abcd1234" in run.stdout, run.stdout + run.stderr
    assert not marker.exists(), "an existing pairing asked for a new code"
    print("PASS: saved pairing reused without a code or comparison")
PY
