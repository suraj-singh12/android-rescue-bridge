#!/usr/bin/env python3
"""R0.1 experiment X4 (SIMULATION, loopback): the corrected pairing flow over TLS 1.3 and a blind relay.

R0's pairing sketch needed things experiment E2 never exercised (see ../05-ADDENDUM section 6):
a phone key unknown to the Mac at first contact, fingerprint pins instead of full certificates,
a proof bound to "both pins" without a TLS exporter, EC keys, revocation. This script runs the
corrected design using only TLS 1.3 from the Python standard library plus HMAC-SHA-256 and
SHA-256 from `hashlib`/`hmac`. No primitive is invented.

Roles: Mac = TLS server, phone = TLS client (the phone dials out, as Android requires).
Phase 1 pairing : server-authenticated TLS. Phone checks the Mac certificate fingerprint taken
                  from the invite. Inside the channel the phone sends its certificate and an
                  HMAC proof that it holds the invite secret. Both sides show a short string
                  derived from both fingerprints; humans compare it; the Mac then stores the cert.
Phase 2 sessions: mutual TLS 1.3. The Mac trusts exactly the stored phone cert; the phone checks
                  the Mac fingerprint again.

Run from the repository root:  python3 -B android-rescue-remote/docs/feasibility/r0.1/experiments/exp_pairing_tls.py
Needs `openssl` on PATH. Reuses (does not modify) the R0 blind relay in ../../experiments/_feas.py.
"""
from __future__ import annotations

import hashlib
import hmac
import json
import os
import secrets
import socket
import ssl
import struct
import subprocess
import sys
import tempfile
import threading
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "experiments"))
from _feas import BlindRelay, rendezvous  # noqa: E402

results = []


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail else ""))


def gen_ec_cert(d: Path, cn: str):
    """Self-signed P-256 certificate (the key type Android Keystore offers). Returns (cert, key)."""
    cert, key = d / f"{cn}.crt", d / f"{cn}.key"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
                    "-sha256", "-nodes", "-days", "36500", "-keyout", str(key), "-out", str(cert),
                    "-subj", f"/CN={cn}"], check=True, capture_output=True)
    return cert, key


def fp_of_pem(pem: str) -> str:
    return hashlib.sha256(ssl.PEM_cert_to_DER_cert(pem)).hexdigest()


def send(tls, obj, blob=b""):
    h = json.dumps(obj).encode()
    tls.sendall(struct.pack("!II", len(h), len(blob)) + h + blob)


def recv_n(tls, n):
    buf = b""
    while len(buf) < n:
        c = tls.recv(n - len(buf))
        if not c:
            raise ConnectionError("closed")
        buf += c
    return buf


def recv(tls):
    hl, bl = struct.unpack("!II", recv_n(tls, 8))
    return json.loads(recv_n(tls, hl)), recv_n(tls, bl)


def sas(fp_mac: str, fp_phone: str) -> str:
    """Short authentication string: 8 decimal digits (about 26 bits) from both fingerprints.
    Product proposal: 4 to 6 words from a fixed word list (>= 32 bits). Same construction."""
    v = int.from_bytes(hashlib.sha256(bytes.fromhex(fp_mac) + bytes.fromhex(fp_phone)).digest()[:4], "big")
    return f"{v % 10**8:08d}"


def proof(secret: bytes, fp_mac: str, fp_phone: str, nonce: bytes) -> bytes:
    return hmac.new(secret, b"pair-v1|" + fp_mac.encode() + b"|" + fp_phone.encode() + b"|" + nonce,
                    hashlib.sha256).digest()


class Mac:
    """Mac = TLS server behind the relay. State: cert/key, outstanding invites, paired phone certs."""

    def __init__(self, d: Path):
        self.cert, self.key = gen_ec_cert(d, "mac")
        self.fp = fp_of_pem(self.cert.read_text())
        self.invites = {}        # rdv id -> secret (burned on first use)
        self.paired = {}         # fp -> PEM
        self.last_sas = None

    def ctx(self, mutual: bool) -> ssl.SSLContext:
        c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        c.minimum_version = ssl.TLSVersion.TLSv1_3
        c.load_cert_chain(str(self.cert), str(self.key))
        if mutual:
            c.verify_mode = ssl.CERT_REQUIRED
            for pem in self.paired.values():
                c.load_verify_locations(cadata=pem)
            if not self.paired:                      # CERT_REQUIRED with an empty store refuses everyone
                c.load_verify_locations(cadata=self.cert.read_text())
        return c

    def serve_pairing(self, port, rdv, out):
        try:
            secret = self.invites.pop(rdv, None)     # burn on first use, even if the attempt fails
            raw = rendezvous(port, rdv)
            with self.ctx(False).wrap_socket(raw, server_side=True) as tls:
                hdr, blob = recv(tls)
                phone_pem = blob.decode()
                fp_phone = fp_of_pem(phone_pem)
                nonce = bytes.fromhex(hdr["nonce"])
                ok = secret is not None and hmac.compare_digest(
                    bytes.fromhex(hdr["proof"]), proof(secret, self.fp, fp_phone, nonce))
                self.last_sas = sas(self.fp, fp_phone)
                send(tls, {"ok": ok, "sas": self.last_sas if ok else None})
                out["phone_pem"], out["accepted"] = phone_pem, ok
        except Exception as exc:
            out["error"] = type(exc).__name__

    def serve_session(self, port, rdv, out):
        try:
            raw = rendezvous(port, rdv)
            with self.ctx(True).wrap_socket(raw, server_side=True) as tls:
                hdr, _ = recv(tls)
                send(tls, {"echo": hdr["msg"]})
                out["fp_peer"] = hashlib.sha256(tls.getpeercert(True)).hexdigest()
                out["version"] = tls.version()
        except Exception as exc:
            out["error"] = type(exc).__name__


def phone_ctx(cert=None, key=None) -> ssl.SSLContext:
    c = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    c.minimum_version = ssl.TLSVersion.TLSv1_3
    c.check_hostname = False
    c.verify_mode = ssl.CERT_NONE                    # identity is checked by fingerprint below
    if cert:
        c.load_cert_chain(str(cert), str(key))
    return c


def phone_connect(port, rdv, ctx, pinned_mac_fp):
    """Returns the TLS socket, or raises if the Mac certificate fingerprint is not the pinned one."""
    tls = ctx.wrap_socket(rendezvous(port, rdv), server_side=False)
    seen = hashlib.sha256(tls.getpeercert(True)).hexdigest()
    if not hmac.compare_digest(seen, pinned_mac_fp):
        tls.close()
        raise ValueError("pin mismatch")
    return tls


def run_pairing(mac, relay, rdv, phone_cert, phone_key, phone_pem, secret_used, pin):
    out = {}
    t = threading.Thread(target=mac.serve_pairing, args=(relay.port, rdv, out))
    t.start()
    res = {"phone": None}
    try:
        tls = phone_connect(relay.port, rdv, phone_ctx(), pin)
        nonce = secrets.token_bytes(16)
        fp_phone = fp_of_pem(phone_pem)
        send(tls, {"nonce": nonce.hex(), "proof": proof(secret_used, pin, fp_phone, nonce).hex()}, phone_pem.encode())
        reply, _ = recv(tls)
        res["phone"] = reply
        tls.close()
    except (ValueError, ssl.SSLError, OSError, ConnectionError) as exc:
        res["error"] = type(exc).__name__ + ":" + str(exc)[:30]
    t.join(timeout=10)
    return res, out


def main():
    d = Path(tempfile.mkdtemp(prefix="x4-", dir=os.environ.get("FEAS_SCRATCH", ".feasibility-scratch")))
    relay = BlindRelay()
    mac = Mac(d)
    ph_cert, ph_key = gen_ec_cert(d, "phone")
    ph_pem = ph_cert.read_text()
    ph_fp = fp_of_pem(ph_pem)

    # The invite carries: relay address, rendezvous id, Mac fingerprint (pin), invite secret.
    # The relay sees only the rendezvous id. The secret never goes to the relay.
    rdv = secrets.token_hex(16).encode()
    secret = secrets.token_bytes(32)
    mac.invites[rdv] = secret

    # 1. Happy path, first contact: Mac knew nothing about the phone key beforehand.
    res, out = run_pairing(mac, relay, rdv, ph_cert, ph_key, ph_pem, secret, mac.fp)
    check("1 pairing completes with a phone key the Mac had never seen", out.get("accepted") and res["phone"]["ok"])
    check("1 both screens show the same short string", res["phone"].get("sas") == sas(mac.fp, ph_fp) == mac.last_sas,
          f"{len(mac.last_sas)} digits")
    mac.paired[ph_fp] = out["phone_pem"]            # stored only after the operator confirms the string
    check("1 relay tap holds no certificate bytes or secret",
          ph_pem.encode() not in bytes(relay.tap) and secret not in bytes(relay.tap) and secret.hex().encode() not in bytes(relay.tap))

    # 2. Replay of the burned invite.
    res, out = run_pairing(mac, relay, rdv, ph_cert, ph_key, ph_pem, secret, mac.fp)
    check("2 burned rendezvous id refused", "error" in res and "session_used" in res["error"], res.get("error", ""))

    # 3. Attacker with the rendezvous id but not the secret.
    rdv2 = secrets.token_hex(16).encode(); mac.invites[rdv2] = secrets.token_bytes(32)
    res, out = run_pairing(mac, relay, rdv2, ph_cert, ph_key, ph_pem, secrets.token_bytes(32), mac.fp)
    check("3 wrong invite secret rejected by Mac", out.get("accepted") is False and res["phone"]["ok"] is False)

    # 4. Relay in the middle presents its own certificate: phone pin check refuses.
    rogue_c, rogue_k = gen_ec_cert(d, "rogue")
    rdv3 = secrets.token_hex(16).encode()
    srv = socket.socket(); srv.bind(("127.0.0.1", 0)); srv.listen(1)

    def rogue():
        c, _ = srv.accept()
        while not c.recv(1) == b"\n":      # consume the phone's "RDV <id>" line, as a relay would
            pass
        c.sendall(b"GO\n")
        x = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); x.load_cert_chain(str(rogue_c), str(rogue_k))
        try:
            x.wrap_socket(c, server_side=True).recv(1)
        except (ssl.SSLError, OSError):
            pass
    threading.Thread(target=rogue, daemon=True).start()
    try:
        phone_connect(srv.getsockname()[1], rdv3, phone_ctx(), mac.fp)
        check("4 relay-in-the-middle certificate refused by phone pin", False)
    except ValueError as exc:
        check("4 relay-in-the-middle certificate refused by phone pin", str(exc) == "pin mismatch", str(exc))
    except (ConnectionError, OSError) as exc:
        check("4 relay-in-the-middle certificate refused by phone pin", False, "transport error " + type(exc).__name__)
    srv.close()

    # 5. Attacker holds the invite (leak) and enrols a different key first: Mac accepts the proof,
    #    but the short strings on the two screens differ, so the humans reject it.
    atk_c, atk_k = gen_ec_cert(d, "attacker")
    atk_pem = atk_c.read_text()
    rdv4 = secrets.token_hex(16).encode(); sec4 = secrets.token_bytes(32); mac.invites[rdv4] = sec4
    res, out = run_pairing(mac, relay, rdv4, atk_c, atk_k, atk_pem, sec4, mac.fp)
    real_phone_would_show = sas(mac.fp, ph_fp)
    check("5 leaked-invite attacker passes the proof but the short strings differ",
          out.get("accepted") and res["phone"]["sas"] != real_phone_would_show,
          "residual risk: only the human comparison stops this; see addendum")

    # 6. Phase 2: mutual TLS 1.3 with the stored phone cert; revocation.
    def session(client_cert, client_key, pin):
        rid = secrets.token_hex(16).encode(); o = {}
        t = threading.Thread(target=mac.serve_session, args=(relay.port, rid, o)); t.start()
        try:
            tls = phone_connect(relay.port, rid, phone_ctx(client_cert, client_key), pin)
            send(tls, {"msg": "hello"}); r, _ = recv(tls); tls.close()
            ok = r.get("echo") == "hello"
        except (ssl.SSLError, OSError, ConnectionError, ValueError):
            ok = False
        t.join(timeout=10)
        return ok, o

    ok, o = session(ph_cert, ph_key, mac.fp)
    check("6 paired phone gets a mutual TLS 1.3 session", ok and o.get("version") == "TLSv1.3" and o.get("fp_peer") == ph_fp)
    ok, o = session(atk_c, atk_k, mac.fp)
    check("6 unpaired key refused in session phase", not ok)
    mac.paired.pop(ph_fp)
    ok, o = session(ph_cert, ph_key, mac.fp)
    check("6 revoked phone key refused at once on the next session", not ok)

    # 7. Facts about the Python stdlib that drove the design (recorded, not pass/fail design claims).
    has_exporter = hasattr(ssl.SSLSocket, "export_keying_material")
    check("7 stdlib ssl exposes no TLS exporter (RFC 5705/8446), so no exporter-based channel binding",
          not has_exporter, f"python {sys.version.split()[0]}, {ssl.OPENSSL_VERSION}")

    relay.close()
    for p in d.iterdir():
        p.unlink()
    d.rmdir()
    bad = results.count(False)
    print(f"\nSIMULATED result: {len(results) - bad}/{len(results)} checks passed "
          "(loopback, synthetic, temporary EC P-256 keys; Android Keystore and real networks not exercised)")
    return 1 if bad else 0


if __name__ == "__main__":
    raise SystemExit(main())
