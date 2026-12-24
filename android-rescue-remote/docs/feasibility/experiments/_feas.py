"""Shared helpers for the SIMULATED feasibility experiments (loopback only).

Everything here is synthetic: temporary self-generated certificates, random
one-use tokens and in-memory mock devices. Nothing leaves 127.0.0.1 and nothing
here is a physical-device or emulator result.
"""
from __future__ import annotations

import hashlib
import os
import socket
import ssl
import subprocess
import tempfile
import threading
from pathlib import Path


def scratch_dir(prefix: str = "feas") -> Path:
    """Scratch folder: $FEAS_SCRATCH if set, else under $TMPDIR/tempfile default."""
    base = os.environ.get("FEAS_SCRATCH")
    if base:
        Path(base).mkdir(parents=True, exist_ok=True)
    return Path(tempfile.mkdtemp(prefix=prefix + "-", dir=base or None))


def gen_cert(directory: Path, cn: str):
    """Create a throw-away self-signed RSA-2048 cert. Returns (cert, key, sha256_hex)."""
    cert, key = directory / f"{cn}.crt", directory / f"{cn}.key"
    subprocess.run(
        ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-sha256", "-nodes",
         "-days", "1", "-keyout", str(key), "-out", str(cert), "-subj", f"/CN={cn}"],
        check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    der = ssl.PEM_cert_to_DER_cert(cert.read_text())
    return cert, key, hashlib.sha256(der).hexdigest()


def pinned_context(server: bool, cert: Path, key: Path, peer_cert: Path) -> ssl.SSLContext:
    """TLS 1.3 only, mutual authentication, trust anchor = the one peer certificate."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER if server else ssl.PROTOCOL_TLS_CLIENT)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_3
    ctx.load_cert_chain(str(cert), str(key))
    ctx.check_hostname = False          # identity is the pinned certificate, not a DNS name
    ctx.verify_mode = ssl.CERT_REQUIRED
    ctx.load_verify_locations(cadata=peer_cert.read_text())
    return ctx


def recv_line(sock: socket.socket, limit: int = 256) -> bytes:
    """Read one newline-terminated control line without over-reading (raw bytes follow)."""
    buf = bytearray()
    while len(buf) < limit:
        b = sock.recv(1)
        if not b:
            raise ConnectionError("closed")
        if b == b"\n":
            return bytes(buf)
        buf += b
    raise ValueError("control line too long")


class BlindRelay:
    """Minimal rendezvous relay: pairs two TCP peers by a one-use session id, then
    splices raw bytes. It never parses, terminates or authenticates the payload.

    EXPERIMENT CODE, not a proposed implementation. It records the first
    `tap_limit` bytes it forwards so tests can prove what a relay operator sees.
    """

    def __init__(self, tap_limit: int = 1 << 20, wait_s: float = 5.0):
        self.srv = socket.socket()
        self.srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        self.srv.bind(("127.0.0.1", 0))
        self.srv.listen(16)
        self.port = self.srv.getsockname()[1]
        self.waiting = {}          # session id -> socket
        self.used = set()          # ids already paired or expired (replay refused)
        self.lock = threading.Lock()
        self.tap = bytearray()
        self.tap_limit = tap_limit
        self.wait_s = wait_s
        self.pairs = []            # (sock_a, sock_b) for fault injection
        self._stop = False
        threading.Thread(target=self._accept, daemon=True).start()

    def _accept(self):
        while not self._stop:
            try:
                c, _ = self.srv.accept()
            except OSError:
                return
            threading.Thread(target=self._hello, args=(c,), daemon=True).start()

    def _hello(self, c):
        try:
            c.settimeout(self.wait_s)
            parts = recv_line(c).split()
            if len(parts) != 2 or parts[0] != b"RDV" or len(parts[1]) < 16:
                c.sendall(b"ERR bad_request\n"); c.close(); return
            sid = parts[1]
            with self.lock:
                if sid in self.used:
                    c.sendall(b"ERR session_used\n"); c.close(); return
                other = self.waiting.pop(sid, None)
                if other is None:
                    self.waiting[sid] = c
                else:
                    self.used.add(sid)
            if other is None:
                threading.Timer(self.wait_s, self._expire, args=(sid, c)).start()
                return
            for s in (c, other):
                s.sendall(b"GO\n"); s.settimeout(None)
            self.pairs.append((c, other))
            for a, b in ((c, other), (other, c)):
                threading.Thread(target=self._splice, args=(a, b), daemon=True).start()
        except Exception:
            try: c.close()
            except OSError: pass

    def _expire(self, sid, c):
        with self.lock:
            if self.waiting.get(sid) is c:
                del self.waiting[sid]; self.used.add(sid)
                try: c.sendall(b"ERR timeout\n"); c.close()
                except OSError: pass

    def _splice(self, a, b):
        try:
            while True:
                d = a.recv(65536)
                if not d:
                    break
                if len(self.tap) < self.tap_limit:
                    self.tap += d[: self.tap_limit - len(self.tap)]
                b.sendall(d)
        except OSError:
            pass
        finally:
            for s in (a, b):
                try: s.shutdown(socket.SHUT_RDWR)
                except OSError: pass
                try: s.close()
                except OSError: pass

    def drop_all(self):
        """Fault injection: abruptly close every paired connection (network loss)."""
        for a, b in self.pairs:
            for s in (a, b):
                try: s.shutdown(socket.SHUT_RDWR)
                except OSError: pass
                try: s.close()
                except OSError: pass
        self.pairs = []

    def close(self):
        self._stop = True
        try: self.srv.close()
        except OSError: pass


def rendezvous(port: int, sid: bytes) -> socket.socket:
    s = socket.create_connection(("127.0.0.1", port), timeout=10)
    s.sendall(b"RDV " + sid + b"\n")
    line = recv_line(s)
    if line != b"GO":
        s.close()
        raise ConnectionError(line.decode())
    s.settimeout(30)
    return s
