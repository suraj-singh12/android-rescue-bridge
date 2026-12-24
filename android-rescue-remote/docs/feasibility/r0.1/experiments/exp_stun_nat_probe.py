#!/usr/bin/env python3
"""R0.1 experiment X1 (NETWORK PROBE, this Mac only): STUN binding requests and IPv6 presence.

Sends a handful of RFC 8489 STUN Binding requests (no payload, no data) from one UDP
socket to two public STUN servers, per address family, and reports ONLY classes, never
addresses or ports:
  - did a reflexive address come back (UDP egress works)
  - is the mapped address equal to the local one (no NAT) or in 100.64.0.0/10 (CGNAT)
  - does the mapped port stay the same across two servers (endpoint-independent mapping,
    the property UDP hole punching needs) or change (address/port-dependent mapping)
  - does this host have a global IPv6 address and does STUN over IPv6 work

It proves facts about ONE network (this Mac's), not about phones or carriers. Needs only
the Python standard library. Total traffic: under 1 KB per request.
"""
from __future__ import annotations

import ipaddress
import os
import secrets
import socket
import struct

MAGIC = 0x2112A442
SERVERS = [("stun.cloudflare.com", 3478), ("stun.l.google.com", 19302)]


def binding_request():
    tid = secrets.token_bytes(12)
    return struct.pack("!HHI", 0x0001, 0, MAGIC) + tid, tid


def parse_mapped(data, tid):
    mtype, mlen, magic = struct.unpack("!HHI", data[:8])
    if mtype != 0x0101 or magic != MAGIC or data[8:20] != tid:
        return None
    pos = 20
    found = None
    while pos + 4 <= 20 + mlen:
        atype, alen = struct.unpack("!HH", data[pos:pos + 4])
        val = data[pos + 4:pos + 4 + alen]
        if atype in (0x0020, 0x0001):  # XOR-MAPPED-ADDRESS preferred, MAPPED-ADDRESS fallback
            fam = val[1]
            port = struct.unpack("!H", val[2:4])[0]
            raw = val[4:]
            if atype == 0x0020:
                port ^= MAGIC >> 16
                key = struct.pack("!I", MAGIC) + data[8:20]
                raw = bytes(b ^ key[i] for i, b in enumerate(raw))
            ip = ipaddress.ip_address(raw[:4] if fam == 1 else raw[:16])
            if found is None or atype == 0x0020:
                found = (ip, port)
        pos += 4 + ((alen + 3) & ~3)
    return found


def probe(family):
    sock = socket.socket(family, socket.SOCK_DGRAM)
    sock.settimeout(3)
    sock.bind(("::" if family == socket.AF_INET6 else "0.0.0.0", 0))
    out = []
    for host, port in SERVERS:
        try:
            addr = socket.getaddrinfo(host, port, family, socket.SOCK_DGRAM)[0][4]
        except socket.gaierror:
            out.append((host, "no-dns-record"))
            continue
        req, tid = binding_request()
        try:
            sock.sendto(req, addr)
            data, _ = sock.recvfrom(2048)
            out.append((host, parse_mapped(data, tid)))
        except (socket.timeout, OSError) as exc:
            out.append((host, type(exc).__name__))
    sock.close()
    return out


def local_ip(family):
    s = socket.socket(family, socket.SOCK_DGRAM)
    try:
        s.connect(("2001:4860:4860::8888" if family == socket.AF_INET6 else "192.0.2.1", 9))
        return ipaddress.ip_address(s.getsockname()[0])
    except OSError:
        return None
    finally:
        s.close()


def report(label, family):
    res = probe(family)
    ok = [(h, r) for h, r in res if isinstance(r, tuple)]
    print(f"{label}: servers answered {len(ok)}/{len(res)}  "
          f"({', '.join(h + '=' + (('ok') if isinstance(r, tuple) else str(r)) for h, r in res)})")
    if not ok:
        return
    loc = local_ip(family)
    ip0 = ok[0][1][0]
    print(f"{label}: mapped address equals local address (no NAT on path): {loc == ip0}")
    if family == socket.AF_INET:
        print(f"{label}: mapped address in CGNAT range 100.64.0.0/10: {ip0 in ipaddress.ip_network('100.64.0.0/10')}")
        print(f"{label}: mapped address is private (double NAT upstream): {ip0.is_private}")
    if len(ok) >= 2:
        same = ok[0][1][1] == ok[1][1][1] and ok[0][1][0] == ok[1][1][0]
        print(f"{label}: same mapped address+port seen by both servers "
              f"(endpoint-independent mapping): {same}")
    else:
        print(f"{label}: mapping behavior not determined (fewer than two answers)")


def main():
    print("X1 STUN/NAT/IPv6 probe (this Mac only, no addresses printed)")
    v6 = local_ip(socket.AF_INET6)
    print(f"host has an IPv6 route/address toward the internet: {v6 is not None}")
    if v6 is not None:
        print(f"host IPv6 source address is global (not ULA/link-local): {v6.is_global}")
    report("IPv4", socket.AF_INET)
    if v6 is not None:
        report("IPv6", socket.AF_INET6)
    print("NOT tested: inbound reachability, other networks, carrier NAT, phones.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
