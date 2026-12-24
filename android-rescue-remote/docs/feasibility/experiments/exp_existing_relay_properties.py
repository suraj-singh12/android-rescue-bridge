#!/usr/bin/env python3
"""SIMULATED experiment E1: observable properties of the EXISTING Remote relay.

Imports android-rescue-remote/relay/relay_server.py unmodified and runs it on
loopback with a temporary certificate, a temporary registry and a random token.
It checks claims made in ARCHITECTURE.md and the code review in this package.

Run from android-rescue-remote/docs/feasibility/experiments/:
    python3 exp_existing_relay_properties.py
Needs `openssl`. Loopback only. 8 MiB synthetic payload. Not a physical test.
"""
from __future__ import annotations

import asyncio
import hashlib
import json
import os
import secrets
import shutil
import ssl
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "relay"))
import relay_server  # noqa: E402  (existing code, imported read-only)
from _feas import gen_cert, scratch_dir  # noqa: E402

PAYLOAD = 8 * 1024 * 1024
results = []


def check(name, ok, detail=""):
    results.append(ok)
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail else ""))


def client_ctx():
    c = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    c.check_hostname = False
    c.verify_mode = ssl.CERT_NONE        # relay behaviour is under test, not pinning
    return c


async def hello(port, role, dev, token):
    r, w = await asyncio.open_connection("127.0.0.1", port, ssl=client_ctx())
    w.write((json.dumps({"v": 1, "role": role, "device_id": dev, "token": token}) + "\n").encode())
    await w.drain()
    return r, w


async def line(r, t=5):
    return (await asyncio.wait_for(r.readline(), t)).decode().strip()


async def open_tunnel(port, dev, token):
    """Phone and Mac complete the handshake; returns (agent_r, agent_w, mac_r, mac_w)."""
    ar, aw = await hello(port, "agent", dev, token)
    assert await line(ar) == "WAIT"
    mr, mw = await hello(port, "client", dev, token)
    assert await line(ar) == "PREPARE"
    aw.write(b"READY\n"); await aw.drain()
    assert await line(mr) == "GO"
    return ar, aw, mr, mw


async def run(d: Path):
    cert, key, _ = gen_cert(d, "relay")
    token, dev = secrets.token_urlsafe(32), "synthetic-dev"
    reg = d / "devices.json"
    reg.write_text(json.dumps({"version": 1, "devices": {dev: {"name": "x", "token_sha256": relay_server.token_hash(token)}}}))
    sctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); sctx.load_cert_chain(str(cert), str(key))
    relay = relay_server.Relay(relay_server.Registry(reg))
    srv = await asyncio.start_server(relay.handle, "127.0.0.1", 0, ssl=sctx)
    port = srv.sockets[0].getsockname()[1]

    # 1. Wrong token refused.
    r, w = await hello(port, "status", dev, "wrong-token-value")
    check("wrong token refused", await line(r) == "ERROR authentication_failed"); w.close()

    # 2. One credential grants both roles: the Mac-side token can register as the phone.
    ar, aw = await hello(port, "agent", dev, token)
    check("same token accepted for role=agent (no separate endpoint credentials)", await line(ar) == "WAIT")

    # 3. A second registration with the same token replaces the first agent.
    ar2, aw2 = await hello(port, "agent", dev, token)
    await line(ar2)
    try:
        replaced = (await asyncio.wait_for(ar.read(1), 3)) == b""
    except asyncio.TimeoutError:
        replaced = False
    check("second agent registration silently replaces the first", replaced)
    aw2.close(); await asyncio.sleep(0.2)

    # 4. Revocation: registry edit blocks new handshakes but not an active tunnel.
    ar, aw, mr, mw = await open_tunnel(port, dev, token)
    reg.write_text(json.dumps({"version": 1, "devices": {}}))
    mw.write(b"after-revocation\n"); await mw.drain()
    still = (await asyncio.wait_for(ar.readline(), 3)) == b"after-revocation\n"
    r2, w2 = await hello(port, "status", dev, token)
    refused = await line(r2) == "ERROR authentication_failed"
    check("revocation refuses new handshakes", refused)
    check("revocation does not end the already-active tunnel", still)
    for w_ in (aw, mw, w2): w_.close()
    reg.write_text(json.dumps({"version": 1, "devices": {dev: {"name": "x", "token_sha256": relay_server.token_hash(token)}}}))
    await asyncio.sleep(0.3)

    # 5. Pre-authentication connection holding: no cap in code; show 100 idle sockets are all held.
    idle = []
    for _ in range(100):
        idle.append(await asyncio.open_connection("127.0.0.1", port, ssl=client_ctx()))
    rr, ww = await hello(port, "status", dev, token)
    check("100 idle unauthenticated TLS connections held; real client still served",
          (await line(rr)).startswith("STATUS"), "no per-IP or global cap observed")
    for _, w_ in idle: w_.close()

    # 6. Byte-exact relay and loopback throughput (8 MiB, TLS on both legs).
    ar, aw, mr, mw = await open_tunnel(port, dev, token)
    data = os.urandom(PAYLOAD)
    async def sink():
        h, n = hashlib.sha256(), 0
        while n < PAYLOAD:
            b = await ar.read(131072)
            if not b: break
            h.update(b); n += len(b)
        return h.hexdigest()
    t0 = time.time()
    st = asyncio.create_task(sink())
    mw.write(data); await mw.drain()
    got = await asyncio.wait_for(st, 60)
    dt = time.time() - t0
    check("8 MiB crosses relay byte-exact", got == hashlib.sha256(data).hexdigest())
    print(f"INFO loopback-only: {PAYLOAD / 1e6 / dt:.1f} MB/s, two TLS legs, one process; not a network figure")
    for w_ in (aw, mw): w_.close()

    # 7. The relay terminates TLS: its copy loop handles plaintext ADB bytes.
    #    Observed here by wrapping Relay.pipe, as a relay operator could.
    seen = bytearray()
    orig = relay.pipe
    async def tap(reader, writer):
        try:
            while True:
                c = await reader.read(relay_server.COPY_CHUNK)
                if not c: return
                seen.extend(c[:4096]); writer.write(c); await writer.drain()
        except (ConnectionError, asyncio.CancelledError):
            return
    relay.pipe = tap
    ar, aw, mr, mw = await open_tunnel(port, dev, token)
    marker = b"CNXN-synthetic-adb-plaintext-marker"
    mw.write(marker + b"\n"); await mw.drain(); await asyncio.wait_for(ar.readline(), 3)
    check("relay operator can read tunnelled bytes after TLS termination", marker in bytes(seen))
    relay.pipe = orig
    for w_ in (aw, mw): w_.close()
    srv.close()


def main():
    d = scratch_dir("relay")
    try:
        asyncio.run(run(d))
    finally:
        shutil.rmtree(d, ignore_errors=True)
    print(f"\nSIMULATED result: {sum(results)}/{len(results)} checks passed (loopback, synthetic, unmodified relay code)")
    return 0 if all(results) else 1


if __name__ == "__main__":
    raise SystemExit(main())
