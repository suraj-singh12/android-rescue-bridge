# R0.1-2. Comparison matrix

Part of the [R0.1 addendum](README.md). Evidence labels as in the [R0 index](../README.md#evidence-labels-used-throughout): CODE, SIM, DOC, INF. New in R0.1: **NET** = a network probe from this one Mac ([experiment X1 or X2](05-EVIDENCE.md)); it is never a phone, carrier or physical result. URLs and read dates: [sources](06-SOURCES.md). Zero-cost test used throughout: no paid service, no card, no paid trial, no automatic overage, no use of SentriFace infrastructure.

## 1. Summary

Verdicts: **Use** (part of the recommended design), **Gate** (use only after a named test passes), **Conditional** (works only if the owner has a specific resource), **Reject** (fails the zero-cost rule or the security rules).

| # | Candidate | Role it could play | Zero-cost clean? | Reliable fallback on hard NAT? | Verdict |
| --- | --- | --- | --- | --- | --- |
| 1 | WebRTC data channel (ICE, DTLS, SCTP) with pinned DTLS fingerprints | Direct transport | Yes (needs only free STUN) | No (needs a relay for hard NAT) | **Use** as first direct transport |
| 2 | iroh (QUIC, key-addressed, built-in relay protocol) | Direct transport | Yes, but the free public relay is development-only | No | **Gate**: Android build and physical test first |
| 3 | Cloudflare Workers Free + Durable Objects | Signaling (small) and bounded blind relay (large) | Yes if the owner stays on the Free plan (card not required by the docs read; sign-up not exercised) | Plausible, unproven, terms ambiguous | Signaling: **Use**. Bulk relay: **Gate** |
| 4 | Direct IPv6 | Makes direct paths succeed more often | Yes | No | **Use** (candidate gathering, no extra component) |
| 5 | Self-hosted relay on existing hardware (coturn, `iroh-relay`, the R0 blind relay) | Relay | Yes if hardware and a public address exist | Only where the host is reachable | **Conditional** |
| 6 | Tor onion service (Mac hosts, phone connects through Tor) | Relay-free fallback | Yes (no account) | Yes in principle, slow, new component | **Gate** (research spike), not in R1 |
| 7 | libdatachannel | Alternative WebRTC implementation | Yes | n/a | Keep as alternative to libwebrtc and aiortc; not first choice |
| 8 | Tailscale Personal overlay | Expert option | Yes (free plan) but account and personal-use clause | DERP relays, "limited quality of service" | **Conditional** (expert, not default) |
| 9 | n0 public relays | Relay | Free, no card | Rate limited, development and hobby use only by their own terms | **Reject for production**; fine in tests |
| 10 | Cloudflare Realtime TURN | Relay | **No**: card reported, USD 0.05 per GB after 1,000 GB | Yes technically | **Reject** |
| 11 | Oracle Cloud Always Free VM | Relay | **No**: card needed for sign-up (official) | Yes while the account lives | **Reject** |
| 12 | Cloudflare Tunnel, Quick Tunnels, ngrok free | Relay | Quick Tunnels no account but "testing and development only"; ngrok 1 GB per month | n/a | **Reject** |
| 13 | Magic Wormhole | Pairing idea, transit relay | Free, volunteer-run default relay | Author-run relay, no SLA | **Reject** as transport. Short-code PAKE pairing is a possible later alternative |
| 14 | Public signaling services (ntfy.sh, MQTT brokers) | Signaling | Free, rate limited, third party | n/a | **Reject** as dependency. Use Workers or manual QR |
| 15 | Manual signaling (QR or typed code, no server) | Signaling with zero infrastructure | Yes | n/a | **Use** as the always-available mode |

## 2. Per-candidate detail

Each block answers the ten required questions. "INF" lines are explicit about what has not been seen.

### 1. WebRTC data channels, ICE, STUN, TURN

- **What it is.** ICE finds a path (host, server-reflexive via STUN, relayed via TURN). DTLS secures it. SCTP over DTLS carries reliable ordered messages (data channel). Standardised (RFC 8445, 8831, 8261).
- **Licence and maintenance.** Implementations: libwebrtc builds for Android (MIT wrapper `io.github.webrtc-sdk:android` 150.7871.10, updated 2026-12-08, about 49 MB; Apache-2.0 `stream-webrtc-android`) and aiortc 1.18.0 for Python (BSD-3-Clause, active, 2026-12). DOC.
- **Android and macOS.** libwebrtc AAR is a mature Android route (DOC). aiortc runs on macOS in Python (SIM X3). aiortc needs **Python 3.11 or newer**; Local's stated minimum is 3.9 (DOC PyPI metadata, R0 [O13](../12-HANDOFF.md#open-decisions)). aiortc is not standard-library-only, so it breaks Remote's "no unnecessary dependencies" rule and needs an owner decision (O15 below).
- **Python integration.** `RTCPeerConnection` in asyncio; Local is threaded. A bridge thread with its own event loop is needed. INF.
- **NAT, CGNAT and firewalls.** Hole punching succeeds on most consumer NATs, not on symmetric NATs and many CGNATs; TURN (UDP, TCP or TLS on 443) is the standard answer. Cloudflare's TURN offers no TCP relaying (DOC). Success rates on real carrier networks: **not measured** (physical tests P-C1 to P-C5).
- **Large files.** SCTP is reliable and ordered, so head-of-line blocking exists; RFC 8831 recommends 16 KB messages. SIM X3: 16 MiB through aiortc on loopback at 9.5 MB/s (pure-Python, CPU-bound, one core). Not a network figure; enough for any phone uplink, a limit for a fast LAN.
- **Encryption and endpoint authentication.** DTLS with certificate fingerprints in SDP. Authentication holds only if the fingerprint came over a trusted path (DOC RFC 8827). With the fingerprint **pinned at pairing**, signaling and TURN carry no trust: SIM X3 shows a swapped fingerprint refused by the pin check, an impostor offer refused, and DTLS failing when the real certificate differs from the SDP fingerprint (ICE completed, connection failed).
- **Persistent identity.** aiortc has no public API for a persistent certificate (the experiment sets a private attribute, flagged as a shortcut). libdatachannel has certificate settings in its configuration header (CODE, read); libwebrtc on Android: believed to support a supplied certificate, **not verified** (INF).
- **Privacy and metadata.** ICE candidates expose each peer's LAN, public IPv4 and global IPv6 addresses to the other peer and to whoever carries the signaling (SIM X3 debug run showed LAN, IPv6 and a public mapped address in one SDP; not committed). A relay path hides peer addresses from each other but not from the relay.
- **Quotas and terms.** STUN: Cloudflare's `stun.cloudflare.com` is "free and unlimited" (DOC). Google's public STUN has no published guarantee (no official page found). TURN: see candidates 10 and 5.
- **Payment and billing.** None for STUN. TURN depends on provider (candidate 10 needs a card).
- **When free quotas end.** STUN has none stated. No TURN means no fallback: the session reports "no direct path".
- **Verdict.** Use as first direct transport behind the transport interface.

### 2. iroh (QUIC) and open-source QUIC alternatives

- **What it is.** Endpoints are Ed25519-style public keys; connections are QUIC with TLS, hole punching, and a relay protocol for fallback and coordination. Release 1.7.0 (2026-12-10). Apache-2.0 or MIT. DOC.
- **Android and macOS.** macOS: the official `dumbpipe` arm64 binary ran (NET X2). Python: `iroh` 2.0.0 wheels, **macOS arm64 only** (no Intel macOS wheel) (DOC). Android: Kotlin binding via UniFFI; the README describes an NDK build; **no published Android artifact found**. Whether it builds and runs on a phone is **untested here**.
- **Python integration.** pip wheel with a native library; same dependency-rule issue as aiortc. Alternative: run the `dumbpipe` binary as a subprocess (stdin/stdout or TCP forward), which isolates it from Python versions. INF.
- **NAT, CGNAT and firewalls.** Vendor claims about 9 in 10 networks connect directly (DOC, vendor statement, not verified). Falls back to a relay over HTTPS. Free public relays are for development only (below).
- **Large files.** QUIC streams, loss recovery per stream, connection migration across network changes (helps phones). NET X2: 1 MiB took 27.6 s (about 37 KiB/s) between two processes on this Mac using the default public relay and discovery. The route was not observed; the number is consistent with a rate-limited relay path. At that rate 1 GiB takes about 8 hours. **Do not extrapolate**: one run, one network.
- **Encryption and authentication.** Authentication is by public key (the address is the key), so "pin at pairing" means exchanging endpoint ids. X2 shows a ticket for key A is not answered by a listener with key B. The cryptography is a maintained library, not ours (DOC README says TLS; deeper audit not read).
- **Privacy and metadata.** Public relays see source and destination IPs, times and volume (DOC). Discovery by DNS names reveals which key is being looked up.
- **Quotas and terms.** Public relays: free, no authentication, "development and hobby use only", no SLA, rate limited, limits unpublished, latest version only (DOC). Production relays are a paid plan (DOC). Self-hosting the relay is allowed and free (DOC); self-hosted rate limiting is off by default.
- **Payment and billing.** Public relays: none. Paid plan: card, not used.
- **When quotas end.** Throttling, not refusal ("not an error", data is slowed). DOC.
- **Alternatives.** aioquic (BSD-3, Python), quinn (Apache-2.0, Rust), msquic and quiche (not examined) give QUIC without iroh's NAT traversal and relay; we would build those parts. Android's platform has no QUIC server API (INF). Not pursued.
- **Verdict.** Gate. It has the better protocol (migration, key identity) but the least proven Android route. Run spike G1 ([handoff](07-HANDOFF.md#gates)).

### 3. Cloudflare Workers Free and Durable Objects

- **What it is.** A Worker accepts WebSocket upgrades and hands them to a Durable Object, which pairs two sockets by a rendezvous id and forwards binary frames. The relay sees only ciphertext if inner TLS or DTLS runs end to end. Design only; **nothing was deployed** (no account allowed).
- **Licence and maintenance.** Proprietary managed service; the runtime (`workerd`) is open source (not examined). Pricing pages updated 2026-12 (DOC).
- **Android and macOS.** Any WebSocket client works. Android: OkHttp or the platform. Mac: Python stdlib has no WebSocket client; a small hand-written framing layer or one dependency is needed. INF.
- **Python integration.** Moderate: a WebSocket stream wrapped as the byte-stream interface used by X3 (`ChannelStream` is the pattern). Not built.
- **NAT, CGNAT and firewalls.** Outbound HTTPS on 443 from both sides, so it passes nearly every NAT and most firewalls. INF.
- **Large files, with the arithmetic.** Free limits (DOC): 100,000 requests per day; incoming WebSocket messages count 20:1; 13,000 GB-s per day of duration at 128 MB (about 28.9 hours of active time); 32 MiB per received message; no stated bandwidth cap; Workers pricing says no charge for data transfer.
  - Request budget: with 16 KiB frames, one GiB is 65,536 incoming messages, which is about 3,277 request-equivalents, so 100,000 requests allow about **30 GiB per day**. With 64 KiB frames about 120 GiB per day. Each session also costs about two upgrade requests. INF (arithmetic from the DOC numbers).
  - Duration: an actively forwarding object is not hibernating. If billed continuously, 28.9 hours per day covers a full day of one session, so duration does not bind before requests do. INF.
  - **Conflict in the documents.** The Workers Free table says 10 ms CPU per invocation; the Durable Objects page says 30 seconds per request by default and does not say the free plan differs. Whether a Free-plan object can forward 16 KiB frames within 10 ms each is **unverified**. Copying a frame should take well under 1 ms (INF) but only a deployment test settles it.
- **Encryption and authentication.** None by Cloudflare that we rely on. Inner mutual TLS 1.3 with pinned keys, as in [X4](05-EVIDENCE.md#x4-corrected-pairing-and-session-flow-sim), makes the Durable Object a blind relay (the R0 design, SIM E2 and E3).
- **Privacy and metadata.** Cloudflare sees IP addresses, timing, byte counts and the rendezvous id. Content stays encrypted end to end. No file is stored.
- **Terms.** Developer Platform terms: Cloudflare may temporarily limit requests that put an undue burden on its network and may suspend for suspected violations (DOC items 1 and 3). No clause on encrypted relaying was found; none was found forbidding it either. A multi-gigabyte relay for one owner is within quotas but is exactly what "undue burden" language can be applied to. **Ambiguous.** The owner should read the live terms and may ask Cloudflare support (a human action).
- **Payment and billing.** The default plan is Free (DOC). The documents read do not say a card is required for Workers Free; **account creation was not exercised** (INF). The paid plan has a USD 5 per month minimum and is entered only by upgrading. Never upgrade, and do not enable any paid add-on.
- **When quotas end.** "Further operations ... may fail with an error", reset at 00:00 UTC; Workers return Error 1027 or bypass (DOC). The relay stops. No charge on the Free plan. A transfer in progress breaks and, with resume (SIM E3), continues after the reset or on a direct path. This is fail-closed and resumable.
- **Operational risk.** Cloudflare may cut WebSocket connections up to 20 minutes after a runtime update (DOC): resume must work. A Free account can be suspended for any term violation.
- **Verdict.** Signaling (kilobytes per session): use. Bulk relay: gate G3, a deployment test by the owner within the Free plan, with a self-imposed daily cap.

### 4. Direct IPv6

- **What it is.** Global IPv6 addresses remove the NAT; stateful firewalls still drop unsolicited inbound packets, so both sides must send first (hole punching works without address translation). ICE already gathers IPv6 host candidates.
- **Evidence.** NET X1: this Mac has a global IPv6 source address; STUN over IPv6 to two servers worked; the reflexive address equals the local address (no NAT on the path); the mapping is endpoint-independent. This Mac was on a network whose IPv4 side looked like a private LAN behind a public mapping (details not recorded). **Inbound reachability and the phone's side were not tested.**
- **Limits.** Many home routers and some carriers filter or do not provide IPv6 (INF). SIM X3 `--real-interfaces`: with this Mac's IPv4 and IPv6 host candidates aiortc opened the channel 5 of 6 times in one run and 0 of 6 in another; cause unknown. See [X3b](05-EVIDENCE.md#x3-webrtc-data-channel-with-pinned-fingerprints-sim).
- **Cost, billing, quotas.** None.
- **Verdict.** Use. It is free extra candidates, not a component. Measure in P-C3.

### 5. Self-hosted relays on existing hardware

- **Options.** coturn (TURN, licence not asserted by GitHub; project is BSD-style, verify), `iroh-relay` (prebuilt macOS and Linux binaries, Apache-2.0 or MIT, DOC), R0's blind relay (standard library, in this repository).
- **Requirements.** A machine that stays on, a **publicly reachable IPv4 or IPv6 address** and an open port (443 preferred), and for HTTPS-based relays a domain and certificate. The owner's Mac is typically behind home NAT or CGNAT and may not be reachable (INF). A free dynamic DNS name would be needed; no provider was researched.
- **Privacy.** Owner controls the host; the blind relay sees metadata only.
- **Cost and billing.** Zero if the hardware and a reachable address exist. Electricity and the owner's time are the cost.
- **When it fails.** Host off, address changed, ISP blocks inbound: sessions fall back to "no path".
- **Verdict.** Conditional. A good path for an operator who has such a machine. Not something the product can assume.

### 6. Tor onion service

- **What it is.** The Mac (or the phone) publishes an onion service; the other side connects through Tor. No open ports needed; both sides make outgoing connections only (DOC, Tor Project). Works behind CGNAT.
- **Licence and maintenance.** Tor is open source and actively maintained; Android embedding via Guardian Project's `tor-android` (licence field unasserted on GitHub; not examined).
- **Cost and billing.** Free, no account, no card. Volunteer network: fair use.
- **Concerns.** Adds a large component to the Mac and the APK. Throughput and latency are far lower than direct paths (INF, not measured). Some networks block Tor. Using volunteer capacity for tens of gigabytes is poor etiquette. The Tor circuit reveals nothing about content but the Tor entry node sees the phone's IP.
- **Authentication.** The onion address is a public key; with a pinned address, authentication is built in. Inner TLS or the file-protocol-independent pin from X4 still applies.
- **Verdict.** Gate G4, research only. It is the only candidate here that is both zero-cost and reachable from behind any NAT without a third-party account. It was **not tested**.

### 7. libdatachannel and other maintained WebRTC implementations

- libdatachannel: MPL-2.0 (file-level copyleft; modifications to its own files must be shared; linking from a proprietary or MIT-licensed app is allowed), v0.25.0, active, C++ with C API, Android and macOS supported. Official bindings listed: Rust and Node.js; no official Python or Kotlin binding. `pylibdatachannel` 0.2.0 on PyPI is a one-person wrapper (not examined). No Android prebuilt in releases. INF: building it with the NDK is routine for CMake projects but was not tried.
- Pion (Go, MIT) and aiortc (Python, BSD-3): other maintained stacks; Pion needs Go, absent here.
- **Verdict.** Alternative for the Mac or Android side if aiortc's Python 3.11 floor or libwebrtc's 49 MB size becomes a problem.

### 8. Tailscale Personal (overlay)

- Free plan: up to 3 users and 100 devices, "not intended for business use" (DOC snippet). Needs an identity-provider sign-in on both devices; no card stated. Traffic is WireGuard end to end; DERP relays are described as limited quality of service (R0 sources). One Android VPN at a time (INF). Metadata held by a third-party control plane.
- When quotas end: none stated; the plan limits are on users, not bytes (secondary sources; not verified).
- **Verdict.** Conditional expert option. Not the default because it adds an account, a VPN slot conflict, and a personal-use clause that may not fit a tool run by a business.

### 9 to 14. Rejected candidates

| Candidate | Why it fails | Evidence |
| --- | --- | --- |
| n0 public relays | "Development and hobby use only"; no SLA; limits unpublished; throttled. NET X2 saw about 37 KiB/s once. | DOC, NET |
| Cloudflare Realtime TURN | A card is reported to be needed; USD 0.05 per GB after 1,000 GB is an automatic overage; no TCP relaying. | DOC, community report |
| Oracle Always Free | A credit or debit card and a mobile number are needed for sign-up. | DOC (official) |
| Quick Tunnels, Tunnel public hostnames, ngrok free | Testing only; large-file terms in R0; ngrok 1 GB per month. | DOC |
| Magic Wormhole | Default transit relay run by one person; no Android library found. | DOC snippet |
| ntfy.sh and similar public signaling | Free tier reported at 250 messages per day; third party sees metadata; no benefit over Workers or QR. | issue thread (not official) |

### 15. Manual (serverless) signaling

The phone shows a QR code or short text containing what the Mac needs (for WebRTC: an SDP offer with candidates, a few hundred bytes to about 2 KB; for iroh: a ticket of about 250 characters, as dumbpipe printed); the operator pastes it; for WebRTC the answer goes back the same way. No server, no account, no cost. Works only when a direct path exists. It is slow for the human, so it is the fallback mode, not the everyday mode. INF, not built.

## 3. Direct comparison of the two transports

| Aspect | WebRTC data channel | iroh QUIC |
| --- | --- | --- |
| Standards | IETF and W3C (RFC 8445, 8831, 8261) | QUIC RFC 9000; iroh's own relay and discovery protocols |
| Android artifact | Maintained AAR (about 49 MB) | UniFFI Kotlin binding built from source with the NDK; nothing published found |
| Mac / Python | aiortc (Python 3.11 or newer), SIM X3 works | `iroh` wheel (arm64 macOS only) or `dumbpipe` binary, NET X2 works |
| Identity | DTLS fingerprint pin in SDP | Endpoint id = public key |
| Signaling | Must be supplied (Workers, QR or typed) | Ticket plus relay and discovery |
| Network change on the phone | ICE restart needed | Connection migration |
| Head-of-line blocking | Whole channel (SCTP ordered) | Per stream |
| Relay when direct fails | TURN (none zero-cost found) | `iroh-relay` (self-host) or n0 public (development only) |
| Observed here | 9.5 MB/s loopback, pinning works | about 37 KiB/s via public relay path |
