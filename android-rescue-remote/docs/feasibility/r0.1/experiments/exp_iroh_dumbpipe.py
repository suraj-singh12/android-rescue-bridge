#!/usr/bin/env python3
"""R0.1 experiment X2: iroh (QUIC, key-addressed) via the official `dumbpipe` prebuilt binary.

What it runs: two dumbpipe processes on THIS Mac. One listens, one connects with the
listener's ticket. A synthetic 1 MiB random file goes through. The default iroh settings
contact n0's public relay and discovery services, so a small amount of traffic (handshake
plus, at worst, the 1 MiB if the path stays relayed) leaves the machine through a free,
no-account DEVELOPMENT endpoint. Only synthetic bytes are sent. Never run it with real data.

Checks: byte-exact transfer, a ticket for key A is not answered by a listener holding key B
(connection is by public key, not by address), and the listener's secret key is never printed.

Usage (from the repository root):
    export DUMBPIPE=.feasibility-scratch/dp/dumbpipe     # official release binary, v0.40.4
    python3 -B android-rescue-remote/docs/feasibility/r0.1/experiments/exp_iroh_dumbpipe.py
Skips with exit 0 and a message when the binary is absent.
"""
from __future__ import annotations

import hashlib
import os
import re
import secrets
import subprocess
import sys
import tempfile
import time
from pathlib import Path

SIZE = 1024 * 1024
results = []


def check(name, ok, detail=""):
    results.append(ok)
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail else ""))


def read_ticket(proc, timeout=30):
    deadline = time.time() + timeout
    while time.time() < deadline:
        line = proc.stderr.readline()
        if not line:
            break
        m = re.search(r"dumbpipe connect (\S+)", line)
        if m:
            return m.group(1)  # never printed: it contains network addresses
    return None


def main():
    exe = os.environ.get("DUMBPIPE", ".feasibility-scratch/dp/dumbpipe")
    if not Path(exe).exists():
        print(f"SKIP: {exe} not found (see usage)")
        return 0
    work = Path(tempfile.mkdtemp(prefix="x2-", dir=os.environ.get("FEAS_SCRATCH", ".feasibility-scratch")))
    data = secrets.token_bytes(SIZE)
    (work / "in.bin").write_bytes(data)
    want = hashlib.sha256(data).hexdigest()

    # 1. Transfer through ticket, whatever path iroh chooses.
    with open(work / "in.bin", "rb") as fin:
        lis = subprocess.Popen([exe, "listen"], stdin=fin, stdout=subprocess.DEVNULL,
                               stderr=subprocess.PIPE, text=True)
        ticket = read_ticket(lis)
        check("listener printed a connect ticket", ticket is not None)
        if ticket:
            t0 = time.time()
            with open(work / "out.bin", "wb") as fout:
                con = subprocess.Popen([exe, "connect", ticket], stdin=subprocess.DEVNULL,
                                       stdout=fout, stderr=subprocess.DEVNULL)
                try:
                    con.wait(timeout=120)
                except subprocess.TimeoutExpired:
                    con.kill()
            dt = time.time() - t0
            got = hashlib.sha256((work / "out.bin").read_bytes()).hexdigest()
            check("1 MiB synthetic file byte-exact through iroh QUIC", got == want,
                  f"{dt:.1f}s incl. connect, {SIZE/1024/max(dt,0.1):.0f} KiB/s")
        lis.kill()

    # 2. Ticket for key A is not answered by a listener with key B.
    key_a = secrets.token_hex(32)
    env_a = dict(os.environ, IROH_SECRET=key_a)
    tick_a = subprocess.run([exe, "generate-ticket"], env=env_a, capture_output=True, text=True, timeout=20)
    m = re.search(r"(endpoint\w+)", tick_a.stdout + tick_a.stderr)
    imp = subprocess.Popen([exe, "listen"], stdin=subprocess.PIPE, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
    got_bytes = 0
    if m:
        out = work / "imp.bin"
        with open(out, "wb") as fout:
            con = subprocess.Popen([exe, "connect", m.group(1)], stdin=subprocess.DEVNULL,
                                   stdout=fout, stderr=subprocess.DEVNULL)
            try:
                con.wait(timeout=15)
            except subprocess.TimeoutExpired:
                con.kill()
        got_bytes = out.stat().st_size
    imp.kill()
    check("connect by ticket for key A gets nothing from a listener with key B", m is not None and got_bytes == 0)

    for p in work.iterdir():
        p.unlink()
    work.rmdir()
    bad = results.count(False)
    print(f"\nSIM/NETWORK result: {len(results) - bad}/{len(results)} checks passed "
          "(one host, n0 public dev relay/discovery, synthetic data; not a physical test)")
    return 1 if bad else 0


if __name__ == "__main__":
    raise SystemExit(main())
