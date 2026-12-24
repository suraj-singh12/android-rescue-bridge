#!/usr/bin/env python3
"""R0.1 experiment X3 (SIMULATION, loopback, one process): WebRTC data channel with a pinned DTLS
fingerprint, and the SAME file protocol over a data channel and over a plain TCP stream.

Questions
  Q1  Can both endpoints reject a signaling MITM by checking the remote SDP fingerprint against
      a pin made at pairing time (so the signaling path and any TURN relay need no trust)?
  Q2  Does DTLS itself refuse a peer whose real certificate differs from the SDP fingerprint?
  Q3  Can one framed file protocol run unchanged over a data channel and over TCP (authenticated
      transport independent of the recovery protocol)? Are the bytes identical, and how fast is
      this particular Python implementation?

Library under test: aiortc (pure-Python ICE/DTLS/SCTP on aioice, BSD-3-Clause). Not installed by
default. Run from the repository root with a scratch venv (Python 3.11+):
    python3.12 -m venv .feasibility-scratch/venv
    .feasibility-scratch/venv/bin/pip install aiortc
    .feasibility-scratch/venv/bin/python -B android-rescue-remote/docs/feasibility/r0.1/experiments/exp_webrtc_datachannel.py
Skips with exit 0 when aiortc is missing. No STUN or TURN server is used, so only host candidates
exist: this does NOT test NAT traversal. Data is synthetic and in memory.
"""
from __future__ import annotations

import asyncio
import hashlib
import json
import re
import secrets
import struct
import sys
import time

try:
    from aiortc import RTCConfiguration, RTCPeerConnection, RTCSessionDescription
    from aiortc.rtcdtlstransport import RTCCertificate
except ImportError:
    print("SKIP: aiortc not installed (see usage)")
    raise SystemExit(0)

import aioice.ice as _ice

if "--real-interfaces" not in sys.argv:
    # Deterministic runs: gather only a loopback host candidate. `--real-interfaces` instead uses
    # this Mac's real adapters and reports how often ICE opened the channel (see main_interfaces).
    _ice.get_host_addresses = lambda use_ipv4, use_ipv6: ["127.0.0.1"]

SIZE = 16 * 1024 * 1024
CHUNK = 256 * 1024
DC_MSG = 16 * 1024          # RFC 8831 recommends <= 16 KiB per message without interleaving
results = []


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail else ""))


# ---------- transport-independent byte stream + file protocol -----------------------------------
class TcpStream:
    def __init__(self, r, w):
        self.r, self.w = r, w

    async def write(self, b):
        self.w.write(b)
        await self.w.drain()

    async def readexactly(self, n):
        return await self.r.readexactly(n)


class ChannelStream:
    """Byte-stream view of a reliable ordered data channel."""

    def __init__(self, ch):
        self.ch, self.buf, self.q = ch, bytearray(), asyncio.Queue()
        ch.on("message", lambda m: self.q.put_nowait(m))

    async def write(self, b):
        for i in range(0, len(b), DC_MSG):
            while self.ch.bufferedAmount > 1 << 20:
                await asyncio.sleep(0.002)
            self.ch.send(b[i:i + DC_MSG])

    async def readexactly(self, n):
        while len(self.buf) < n:
            self.buf += await self.q.get()
        out, self.buf = bytes(self.buf[:n]), self.buf[n:]
        return out


async def send_frame(s, header, payload=b""):
    h = json.dumps(header).encode()
    await s.write(struct.pack("!II", len(h), len(payload)) + h + payload)


async def recv_frame(s):
    hl, pl = struct.unpack("!II", await s.readexactly(8))
    return json.loads(await s.readexactly(hl)), await s.readexactly(pl)


async def serve(s, data):
    """Phone side: answers read requests until bye. Knows nothing about the transport."""
    while True:
        req, _ = await recv_frame(s)
        if req["op"] == "bye":
            return
        chunk = data[req["off"]:req["off"] + req["len"]]
        await send_frame(s, {"ok": True, "sha": hashlib.sha256(chunk).hexdigest()}, chunk)


async def fetch(s, size):
    """Mac side: pulls the file chunk by chunk, verifies each chunk hash."""
    out = bytearray()
    for off in range(0, size, CHUNK):
        await send_frame(s, {"op": "read", "off": off, "len": CHUNK})
        hdr, body = await recv_frame(s)
        assert hdr["ok"] and hashlib.sha256(body).hexdigest() == hdr["sha"]
        out += body
    await send_frame(s, {"op": "bye"})
    return bytes(out)


# ---------- WebRTC plumbing -----------------------------------------------------------------------
def sdp_fingerprint(sdp):
    return re.search(r"a=fingerprint:sha-256 ([0-9A-Fa-f:]+)", sdp).group(1).upper()


def new_pc(cert):
    # aiortc's default configuration adds a public STUN server; this experiment uses none (host candidates only)
    pc = RTCPeerConnection(RTCConfiguration(iceServers=[]))
    pc._RTCPeerConnection__certificates = [cert]   # shortcut: aiortc has no public API for a persistent cert
    return pc


def pin_of(cert):
    return [f.value for f in cert.getFingerprints() if f.algorithm == "sha-256"][0].upper()


async def connect(phone_pc, mac_pc, tamper=None, mac_pin=None, phone_pin=None, timeout=15):
    """Offer from phone, answer from Mac. `tamper(answer_sdp)` models a hostile signaling path.
    Returns (phone_channel, mac_channel_future) or raises ValueError on a failed pin check."""
    chan_fut = asyncio.get_event_loop().create_future()
    mac_pc.on("datachannel", lambda ch: chan_fut.set_result(ch) if not chan_fut.done() else None)
    ch = phone_pc.createDataChannel("rescue")
    await phone_pc.setLocalDescription(await phone_pc.createOffer())
    offer_sdp = phone_pc.localDescription.sdp
    if mac_pin and sdp_fingerprint(offer_sdp) != mac_pin:
        raise ValueError("Mac refused: offer fingerprint is not the paired phone")
    await mac_pc.setRemoteDescription(RTCSessionDescription(offer_sdp, "offer"))
    await mac_pc.setLocalDescription(await mac_pc.createAnswer())
    answer_sdp = mac_pc.localDescription.sdp
    if tamper:
        answer_sdp = tamper(answer_sdp)
    if phone_pin and sdp_fingerprint(answer_sdp) != phone_pin:
        raise ValueError("phone refused: answer fingerprint is not the paired Mac")
    await phone_pc.setRemoteDescription(RTCSessionDescription(answer_sdp, "answer"))
    opened = asyncio.Event()
    if ch.readyState == "open":
        opened.set()
    ch.on("open", opened.set)
    await asyncio.wait_for(opened.wait(), timeout)
    return ch, await asyncio.wait_for(chan_fut, timeout)


async def main():
    phone_cert, mac_cert, evil_cert = (RTCCertificate.generateCertificate() for _ in range(3))
    phone_pin, mac_pin, evil_pin = pin_of(phone_cert), pin_of(mac_cert), pin_of(evil_cert)
    data = secrets.token_bytes(SIZE)
    want = hashlib.sha256(data).hexdigest()

    # Q1a: honest path, pins match on both sides, data channel opens.
    pa, pb = new_pc(phone_cert), new_pc(mac_cert)
    ch_p, ch_m = await connect(pa, pb, mac_pin=phone_pin, phone_pin=mac_pin)
    check("Q1 channel opens when both pinned fingerprints match", ch_p.readyState == "open")
    cands = re.findall(r"a=candidate:\S+ \d+ \w+ \d+ \S+ \d+ typ (\w+)", pa.localDescription.sdp)
    check("ICE candidate types gathered (no STUN/TURN configured)", set(cands) == {"host"}, ",".join(sorted(set(cands))))
    check("only the loopback address appears in the SDP", "127.0.0.1" in pa.localDescription.sdp)

    # Q3: same protocol over the data channel.
    sp, sm = ChannelStream(ch_p), ChannelStream(ch_m)
    t0 = time.time()
    srv = asyncio.create_task(serve(sp, data))
    got = await fetch(sm, SIZE)
    await srv
    dt = time.time() - t0
    check("Q3 16 MiB file byte-exact over data channel", hashlib.sha256(got).hexdigest() == want,
          f"{SIZE / 1e6 / dt:.1f} MB/s loopback, aiortc pure Python, not a network figure")
    await pa.close(); await pb.close()

    # Q3: identical serve()/fetch() over TCP on loopback.
    done = asyncio.Event()

    async def on_conn(r, w):
        await serve(TcpStream(r, w), data); w.close(); done.set()

    server = await asyncio.start_server(on_conn, "127.0.0.1", 0)
    r, w = await asyncio.open_connection("127.0.0.1", server.sockets[0].getsockname()[1])
    t0 = time.time()
    got = await fetch(TcpStream(r, w), SIZE)
    await done.wait()
    dt = time.time() - t0
    check("Q3 same serve()/fetch() code byte-exact over plain TCP", hashlib.sha256(got).hexdigest() == want,
          f"{SIZE / 1e6 / dt:.0f} MB/s loopback, plaintext, only to show the protocol is transport-agnostic")
    server.close()

    # Q1b: hostile signaling swaps in an evil peer's fingerprint; the phone's pin check refuses it.
    pa, pb = new_pc(phone_cert), new_pc(mac_cert)
    evil = lambda sdp: re.sub(r"(a=fingerprint:sha-256 )[0-9A-Fa-f:]+", r"\g<1>" + evil_pin, sdp)
    try:
        await connect(pa, pb, tamper=evil, mac_pin=phone_pin, phone_pin=mac_pin, timeout=5)
        check("Q1 swapped fingerprint refused by pin check", False)
    except ValueError as exc:
        check("Q1 swapped fingerprint refused by pin check", "answer fingerprint" in str(exc))
    await pa.close(); await pb.close()

    # Q1c: an impostor presents its own offer; the Mac's pin check refuses it.
    pa, pb = new_pc(evil_cert), new_pc(mac_cert)
    try:
        await connect(pa, pb, mac_pin=phone_pin, phone_pin=mac_pin, timeout=5)
        check("Q1 impostor phone refused by Mac pin check", False)
    except ValueError as exc:
        check("Q1 impostor phone refused by Mac pin check", "paired phone" in str(exc))
    await pa.close(); await pb.close()

    # Q2: with NO app-level pin check, SDP says Mac=evil fingerprint but the Mac really uses mac_cert.
    # DTLS must fail, so the channel never opens.
    pa, pb = new_pc(phone_cert), new_pc(mac_cert)
    try:
        await connect(pa, pb, tamper=evil, timeout=8)
        check("Q2 DTLS refuses certificate that differs from SDP fingerprint", False)
    except (asyncio.TimeoutError, Exception) as exc:
        await asyncio.sleep(1)
        # Failure alone could be an ICE problem; require ICE connected and DTLS failed.
        states = (pa.iceConnectionState, pa.connectionState)
        check("Q2 DTLS refuses certificate that differs from SDP fingerprint",
              not isinstance(exc, ValueError) and states[0] in ("completed", "connected")
              and states[1] == "failed", f"ice={states[0]} conn={states[1]}")
    await pa.close(); await pb.close()

    bad = results.count(False)
    print(f"\nSIMULATED result: {len(results) - bad}/{len(results)} checks passed "
          "(loopback, one process, synthetic data, host candidates only; not a physical or NAT test)")
    return 1 if bad else 0


async def main_interfaces(trials=6):
    """Open the channel `trials` times over this Mac's real adapters, host candidates only."""
    ok = 0
    for _ in range(trials):
        a, b = new_pc(RTCCertificate.generateCertificate()), new_pc(RTCCertificate.generateCertificate())
        try:
            await connect(a, b, timeout=6)
            ok += 1
        except Exception:
            pass
        await a.close()
        await b.close()
    print(f"INFO real adapters (IPv4 LAN + global IPv6 host candidates): channel opened {ok}/{trials} times")
    return 0


if __name__ == "__main__":
    sys.exit(asyncio.run(main_interfaces() if "--real-interfaces" in sys.argv else main()))
