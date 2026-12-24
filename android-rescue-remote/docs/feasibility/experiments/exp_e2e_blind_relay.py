#!/usr/bin/env python3
"""SIMULATED experiment E2: end-to-end mutual TLS 1.3 through a blind relay.

Question: can the Mac and the phone authenticate each other with pinned,
separate endpoint keys so that a relay (or someone who owns the relay) sees only
ciphertext and cannot impersonate either side?

Run from android-rescue-remote/docs/feasibility/experiments/:
    python3 exp_e2e_blind_relay.py
Needs: Python 3.9+, `openssl` on PATH. Loopback only, synthetic data.
"""
from __future__ import annotations

import ssl
import threading

from _feas import BlindRelay, gen_cert, pinned_context, rendezvous, scratch_dir
import secrets
import socket

MARKER = b"SYNTHETIC-MARKER-0123456789-not-a-real-secret"
results = []


def check(name, ok, detail=""):
    results.append((name, ok, detail))
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail else ""))


def phone_side(port, sid, ctx, out):
    """Mock phone = TLS server. Echoes the marker back in upper case."""
    try:
        raw = rendezvous(port, sid)
        with ctx.wrap_socket(raw, server_side=True) as tls:
            data = tls.recv(4096)
            out["phone_saw"] = data
            tls.sendall(data.upper())
            out["version"] = tls.version()
    except Exception as exc:  # recorded, asserted by the caller
        out["error"] = type(exc).__name__


def mac_side(port, sid, ctx):
    raw = rendezvous(port, sid)
    with ctx.wrap_socket(raw, server_side=False) as tls:
        tls.sendall(MARKER)
        return tls.recv(4096), tls.version()


def main():
    d = scratch_dir("e2e")
    mac_c, mac_k, mac_fp = gen_cert(d, "mac")
    ph_c, ph_k, ph_fp = gen_cert(d, "phone")
    imp_c, imp_k, _ = gen_cert(d, "impostor")
    relay = BlindRelay()

    # 1. Happy path: pinned mutual TLS 1.3 over the blind relay.
    sid = secrets.token_hex(16).encode()
    out = {}
    t = threading.Thread(target=phone_side, args=(relay.port, sid, pinned_context(True, ph_c, ph_k, mac_c), out))
    t.start()
    reply, ver = mac_side(relay.port, sid, pinned_context(False, mac_c, mac_k, ph_c))
    t.join()
    check("round trip through relay", reply == MARKER.upper() and out.get("phone_saw") == MARKER)
    check("TLS 1.3 negotiated end to end", ver == "TLSv1.3" and out.get("version") == "TLSv1.3", ver)
    check("relay tap holds no plaintext marker", MARKER not in bytes(relay.tap) and MARKER.upper() not in bytes(relay.tap),
          f"{len(relay.tap)} bytes observed")
    check("relay tap shows TLS records only", bytes(relay.tap[:2]) in (b"\x16\x03",), "first bytes " + bytes(relay.tap[:3]).hex())

    # 2. One-use rendezvous id: replaying the same id is refused by the relay.
    try:
        rendezvous(relay.port, sid)
        check("replayed rendezvous id refused", False)
    except ConnectionError as exc:
        check("replayed rendezvous id refused", "session_used" in str(exc), str(exc))

    # 3. Impostor Mac (valid TLS cert, but not the pinned one) is rejected by the phone.
    sid = secrets.token_hex(16).encode()
    out = {}
    t = threading.Thread(target=phone_side, args=(relay.port, sid, pinned_context(True, ph_c, ph_k, mac_c), out))
    t.start()
    try:
        mac_side(relay.port, sid, pinned_context(False, imp_c, imp_k, ph_c))
        rejected = False
    except (ssl.SSLError, ConnectionError, OSError):
        rejected = True
    t.join()
    check("impostor Mac certificate rejected by phone", rejected and "phone_saw" not in out, out.get("error", ""))

    # 4. Malicious relay that terminates TLS with its own key is rejected by the Mac.
    rogue = scratch_dir("rogue")
    rg_c, rg_k, _ = gen_cert(rogue, "rogue")
    srv = socket.socket(); srv.bind(("127.0.0.1", 0)); srv.listen(1)
    def rogue_server():
        c, _ = srv.accept()
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(str(rg_c), str(rg_k))
        try: ctx.wrap_socket(c, server_side=True)
        except (ssl.SSLError, OSError): pass
    threading.Thread(target=rogue_server, daemon=True).start()
    try:
        raw = socket.create_connection(("127.0.0.1", srv.getsockname()[1]), timeout=5)
        pinned_context(False, mac_c, mac_k, ph_c).wrap_socket(raw)
        mitm_rejected = False
    except (ssl.SSLError, OSError):
        mitm_rejected = True
    check("relay-in-the-middle with its own certificate rejected by Mac", mitm_rejected)

    # 5. Pin material: only the two fingerprints are needed, and they are public-key
    #    material (safe to show on screen / QR), unlike the existing shared bearer token.
    check("pins are 64-hex fingerprints", len(mac_fp) == len(ph_fp) == 64)

    relay.close(); srv.close()
    bad = [r for r in results if not r[1]]
    print(f"\nSIMULATED result: {len(results) - len(bad)}/{len(results)} checks passed (loopback, synthetic, not a physical test)")
    import shutil
    shutil.rmtree(d, ignore_errors=True); shutil.rmtree(rogue, ignore_errors=True)
    return 1 if bad else 0


if __name__ == "__main__":
    raise SystemExit(main())
