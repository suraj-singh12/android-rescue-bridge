#!/usr/bin/env python3
"""SIMULATED experiment E3: verified, resumable chunked transfer over a flaky relay.

Mock phone serves a synthetic in-memory file over mutual TLS 1.3 through the blind
relay. The relay drops the connection mid-transfer. The Mac reconnects, resumes
from its last verified chunk, checks every chunk and the whole-file SHA-256, and
publishes with no-overwrite semantics. A second run changes the source between
sessions and must restart instead of splicing two versions.

Run from android-rescue-remote/docs/feasibility/experiments/:
    python3 exp_chunked_resume.py            # 16 MiB synthetic file by default
    python3 exp_chunked_resume.py --mib 32
Loopback only. Throughput is a loopback figure, not a network or phone figure.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import secrets
import shutil
import struct
import threading
import time
from pathlib import Path

from _feas import BlindRelay, gen_cert, pinned_context, rendezvous, scratch_dir

CHUNK = 256 * 1024


def synth(version: int, size: int) -> bytes:
    """Deterministic pseudo-random bytes; `version` changes the content."""
    out, i = bytearray(), 0
    while len(out) < size:
        out += hashlib.sha256(f"{version}:{i}".encode()).digest() * 1024
        i += 1
    return bytes(out[:size])


def send_msg(tls, header: dict, payload: bytes = b""):
    h = json.dumps(header).encode()
    tls.sendall(struct.pack(">II", len(h), len(payload)) + h + payload)


def recv_exact(tls, n):
    buf = bytearray()
    while len(buf) < n:
        b = tls.recv(n - len(buf))
        if not b:
            raise ConnectionError("closed")
        buf += b
    return bytes(buf)


def recv_msg(tls):
    hl, pl = struct.unpack(">II", recv_exact(tls, 8))
    return json.loads(recv_exact(tls, hl)), recv_exact(tls, pl)


class Phone:
    """Mock device. Holds a file generation token (stands in for size+mtime+inode)."""
    def __init__(self, data, gen):
        self.data, self.gen = data, gen

    def serve(self, port, sid, ctx):
        try:
            with ctx.wrap_socket(rendezvous(port, sid), server_side=True) as tls:
                while True:
                    h, _ = recv_msg(tls)
                    if h["op"] == "stat":
                        send_msg(tls, {"size": len(self.data), "gen": self.gen,
                                       "sha256": hashlib.sha256(self.data).hexdigest()})
                    elif h["op"] == "read":
                        c = self.data[h["off"]: h["off"] + h["len"]]
                        send_msg(tls, {"sha256": hashlib.sha256(c).hexdigest()}, c)
        except Exception:
            pass


def pull(relay, ctxs, phone_ctx, phone, dest: Path, ledger: Path, kill_at=None):
    """One Mac session. Returns (status, bytes_received)."""
    sid = secrets.token_hex(16).encode()
    threading.Thread(target=phone.serve, args=(relay.port, sid, phone_ctx), daemon=True).start()
    part = dest.with_suffix(".part")
    got = 0
    with ctxs.wrap_socket(rendezvous(relay.port, sid)) as tls:
        send_msg(tls, {"op": "stat"})
        st, _ = recv_msg(tls)
        led = json.loads(ledger.read_text()) if ledger.exists() else None
        off = 0
        if led and led["gen"] == st["gen"] and part.exists():
            off = min(led["verified"], part.stat().st_size)
            off -= off % CHUNK                      # re-fetch the partial tail chunk
        else:                                       # source changed or no ledger: restart
            part.write_bytes(b"")
        with open(part, "r+b" if part.exists() else "wb") as f:
            f.truncate(off); f.seek(off)
            try:
                while off < st["size"]:
                    send_msg(tls, {"op": "read", "off": off, "len": CHUNK})
                    h, c = recv_msg(tls)
                    if hashlib.sha256(c).hexdigest() != h["sha256"]:
                        return "chunk-hash-mismatch", got
                    f.write(c); f.flush(); off += len(c); got += len(c)
                    ledger.write_text(json.dumps({"gen": st["gen"], "verified": off}))
                    if kill_at and off >= kill_at:
                        relay.drop_all(); kill_at = None
            except (ConnectionError, OSError):
                return "interrupted", got
    h = hashlib.sha256(part.read_bytes()).hexdigest()
    if h != st["sha256"]:
        return "final-hash-mismatch", got
    try:
        os.link(part, dest)                          # no-clobber publish: fails if dest exists
    except FileExistsError:
        return "name-in-use", got
    part.unlink(); ledger.unlink()
    return "verified", got


def main():
    ap = argparse.ArgumentParser(); ap.add_argument("--mib", type=int, default=16)
    size = ap.parse_args().mib * 1024 * 1024
    assert size <= 64 * 1024 * 1024, "keep synthetic data small (host disk is nearly full)"
    d = scratch_dir("resume")
    try:
        mac_c, mac_k, _ = gen_cert(d, "mac"); ph_c, ph_k, _ = gen_cert(d, "phone")
        mac_ctx = pinned_context(False, mac_c, mac_k, ph_c)
        ph_ctx = pinned_context(True, ph_c, ph_k, mac_c)
        relay = BlindRelay(tap_limit=1024)
        ok = True

        def report(name, cond, detail=""):
            nonlocal ok
            ok &= bool(cond); print(("PASS " if cond else "FAIL ") + name + (f"  [{detail}]" if detail else ""))

        # A. Drop at ~40%, resume, verify, publish.
        phone = Phone(synth(1, size), gen="g1")
        dest, ledger = d / "out.bin", d / "out.ledger"
        t0 = time.time()
        s1, n1 = pull(relay, mac_ctx, ph_ctx, phone, dest, ledger, kill_at=int(size * 0.4))
        s2, n2 = pull(relay, mac_ctx, ph_ctx, phone, dest, ledger)
        dt = time.time() - t0
        report("first session interrupted by relay drop", s1 == "interrupted", f"{n1} bytes before drop")
        report("second session resumed and verified", s2 == "verified", f"{n2} bytes re-requested")
        report("published file equals source", dest.exists() and hashlib.sha256(dest.read_bytes()).hexdigest()
               == hashlib.sha256(phone.data).hexdigest())
        waste = (n1 + n2 - size) / size * 100
        report("re-sent overhead under 2 chunks", (n1 + n2 - size) <= 2 * CHUNK, f"{waste:.2f}% extra")
        print(f"INFO loopback-only: {size / 1e6 / dt:.1f} MB/s incl. TLS, one drop and handshake (not a network figure)")

        # B. No-clobber: a second pull of the same name must not replace the published file.
        s3, _ = pull(relay, mac_ctx, ph_ctx, phone, dest, d / "out2.ledger")
        report("existing destination not overwritten", s3 == "name-in-use" and dest.stat().st_size == size, s3)
        (dest.with_suffix(".part")).unlink(missing_ok=True)

        # C. Source changes between sessions: resume must restart, never splice versions.
        dest2, ledger2 = d / "chg.bin", d / "chg.ledger"
        phone = Phone(synth(2, size), gen="g2")
        pull(relay, mac_ctx, ph_ctx, phone, dest2, ledger2, kill_at=int(size * 0.5))
        phone = Phone(synth(3, size), gen="g3")     # file replaced on the phone
        s5, n5 = pull(relay, mac_ctx, ph_ctx, phone, dest2, ledger2)
        report("changed source restarts from zero", s5 == "verified" and n5 == size, f"{n5} bytes")
        report("result matches the new version only", hashlib.sha256(dest2.read_bytes()).hexdigest()
               == hashlib.sha256(phone.data).hexdigest())
        relay.close()
    finally:
        shutil.rmtree(d, ignore_errors=True)
    print("\nSIMULATED result:", "all checks passed" if ok else "FAILURES", "(loopback, synthetic, mock device)")
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
