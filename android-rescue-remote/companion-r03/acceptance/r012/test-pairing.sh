#!/bin/bash
# Exercise the real quick prompt with synthetic input and a fake desktop.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
python3 - "$here/accept-r012.sh" <<'PY'
import pathlib, subprocess, sys
script = pathlib.Path(sys.argv[1]).read_text()
body = script.split("paired_or_pair() {", 1)[1].split("\n}", 1)[0]
assert "pbpaste" not in body and ".invite" not in body
stub = """
set -eu
device_id() { :; }
info() { :; }
say() { :; }
die() { exit 1; }
desktop() {
  [[ "$*" == *"--invite-file -"* && "$*" != *A7K2* ]] || exit 1
  read -r code
  [[ "$code" == A7K2-M9XP ]] || exit 1
  printf '\\n  CODE:  123456\\n  Tap Trust Mac only if it matches.\\n' >&2
}
HELPER=dummy ROOT=dummy DESKTOP=desktop
"""
run = subprocess.run(["/bin/bash", "-c", stub + "pair() {\n" + body.replace("</dev/tty", "") + "\n}\npair"],
                     input="A7K2-M9XP\n", capture_output=True, text=True)
assert "  CODE:  123456" in run.stderr and "Tap Trust Mac" in run.stderr
assert "A7K2" not in run.stdout + run.stderr
assert run.returncode == 1  # no stored pairing in this simulation
print("PASS: comparison and trust instructions visible, invitation hidden")
PY
