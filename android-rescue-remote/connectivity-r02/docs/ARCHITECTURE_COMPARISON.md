# Connectivity architecture comparison and recommendation

All measurements were taken on one Linux x86_64 host (8 cores) over loopback or simulated networks. None are physical-device results. Licensing, maintenance and terms were checked on 2026-12-23 (`research/candidates.md`, `research/cloudflare.md`).

## Requirements used for the comparison

1. Works across separate networks, including carrier NAT and UDP-blocking firewalls.
2. Strictly zero-cost fallback with no card, subscription or billing.
3. End-to-end authenticated encryption that does not trust any relay.
4. Credible Android path with an acceptable licence and maintenance record.
5. Throughput, CPU and memory adequate for multi-GiB photo and video recovery.
6. Resumable, verifiable transfers. Bounded engineering for the next phase.

## Candidates

| Candidate | Licence | Maintenance (latest) | Android path | NAT traversal | Zero-cost relay available? |
|---|---|---|---|---|---|
| Pion WebRTC (Go) | MIT | v4.2.30, 2026-12-13; very active | Go core; **built for android/arm64 in R0.2** (`-checklinkname=0` for `wlynxg/anet`); not run on a device | ICE/STUN/TURN | No free TURN. **Pairs with the Durable Object relay.** |
| libdatachannel (C++) | MPL-2.0 | v0.25.0, 2026-11-29; one primary maintainer | NDK; community Java AAR (single maintainer) | ICE (libjuice) | Same as Pion |
| Google libwebrtc | BSD-3 | No official Android prebuilts; community AARs (`io.github.webrtc-sdk:android` 2026-12-08) | Java/Kotlin AAR, large | ICE | Same as Pion |
| iroh (Rust) | MIT or Apache-2.0 | 1.7.0, 2026-12-10; 1.0 shipped 2026-06-15; very active | iroh-ffi 2.0.0 and `computer.iroh:iroh-android` (2026-12-21; very new) | QUIC hole punching plus relay | **No.** n0 public relays are "development and hobby use only", with no SLA and unpublished rate limits. Self-hosting needs a server. |
| go-libp2p / rust-libp2p | MIT | Active | gomobile / NDK | DCUtR, AutoNAT | No. Circuit relay v2 defaults are 2 min and 128 KiB, unusable for files. |
| Tailscale / Headscale | BSD-3 | Active | Official app; no embeddable SDK | WireGuard plus DERP | Tailscale needs an SSO account per user. Headscale needs a server. |
| ZeroTier | Mixed MPL-2.0 / source-available | Active | Official app | Own | Needs an account or controller; licence restrictions |
| Magic Wormhole transit | MIT | Low | None first-party | TCP hints | Maintainer's personal server; not for product use |
| TURN fallback (Cloudflare Realtime) | Service | – | Standard WebRTC | – | 1,000 GB/month free, but needs an account and TURN key. Card requirement UNVERIFIED (community says yes). |
| **WSS relay on Workers Free + Durable Objects (built in R0.2)** | Own code, MIT-compatible | – | Plain WebSocket on Android | TCP/443 | **Yes, within the free quota**, subject to the terms gate ([CLOUDFLARE_RELAY.md](CLOUDFLARE_RELAY.md)) |

## Measurements

### Connectivity coverage (simulated, 120 sessions per mode, RFC 4787 NAT models)

| Mode | Sessions connected | Notes |
|---|---|---|
| WebRTC, STUN only (R0.1-like) | 51/120 (42%) | Fails for symmetric/CGNAT against port-restricted filters, and for any UDP-blocked side |
| WebRTC, STUN + TURN/UDP | 84/120 (70%) | Fails only where UDP is blocked. TURN over TLS/443 would cover those, but no zero-cost TURN exists. |
| **WebRTC + WSS relay (R0.2)** | **120/120 (100%)** | 51 direct, 69 relayed. Every cell matched the theoretical prediction. |

The matrix weighs NAT combinations equally. It does not reflect how often each combination occurs in the field. ICE semantics are standard, so the result transfers to libdatachannel and libwebrtc. iroh could not be simulated here: it needs network namespaces, and this environment has none.

### Throughput and resources (loopback)

| Path | Throughput | Peak RSS per endpoint | Notes |
|---|---|---|---|
| Pion data channel, raw | 107 MiB/s | – | in-process, no protocol |
| Pion + R0.2 stack, 1 GiB, two processes | 80–88 MiB/s | 43–50 MiB | **CPU ≈ 30 s per GiB on each endpoint** (SCTP/DTLS plus inner TLS and hashing) |
| WSS relay, raw (local workerd) | 207 MiB/s | – | not representative of the edge |
| WSS relay + R0.2 stack, 1 GiB | 176–201 MiB/s | 16–31 MiB | CPU ≈ 3 s/GiB phone, ≈ 5.5 s/GiB desktop |
| libdatachannel direct / TURN | 122 / 36 MiB/s | 86 / 143 MiB (Node process) | node-datachannel 0.33.7 (libdatachannel 0.24.6) |
| iroh direct / local relay | 571 / 134 MiB/s | 16–23 MiB | iroh 1.7.0; plain-HTTP dev relay |

The benchmark harnesses differ (process layout, hashing), so read the comparison as an order of magnitude. iroh is about 5× faster than Pion on direct paths and uses far less memory. The Pion stack's CPU cost matters on a phone (battery and heat) and must be measured on hardware.

### Behaviour under impairment (simulated, direct path versus relay path)

| Condition | Direct (Pion SCTP over vnet) | Relay (TCP via proxy) |
|---|---|---|
| RTT 100 ms | 6.4 MiB/s | 24.4 MiB/s |
| RTT 300 ms | 2.2 MiB/s | 8.6 MiB/s |
| 1% / 5% / 10% random loss, RTT 50 ms | 0.38 / 0.11 / 0.03 MiB/s (all completed) | not modelled (userspace proxy cannot drop TCP segments) |
| 10 Mbit/s cap | 1.04 MiB/s (87% of link) | 1.21 MiB/s (≈ line rate) |

A direct path is not always faster. Pion's SCTP congestion control is window- and loss-limited, consistent with Reno-like behaviour (Mathis bound about 0.28 MiB/s at 1% loss and 50 ms RTT). Path selection should eventually use measured goodput, not only reachability. This is a physical-validation item.

## Recommendation

**Selected architecture (qualified in simulation, gated for deployment):**

> Direct WebRTC data channel (Pion, standard ICE, free public STUN) **raced against** an opaque, bounded **WSS relay on Cloudflare Workers Free + SQLite Durable Objects**, which also carries signaling. The **same end-to-end layer** runs on every path: TLS 1.3 with mutually pinned Ed25519 keys, an owner approval bound to a session SAS, and a closed read-only protocol with resume, SHA-256 verification and no-clobber saving. Fallbacks when the relay is unavailable are manual copy-paste signaling for direct-capable networks, then pause and resume, then Android Rescue Local.

Reasons:

- It is the only evaluated design that reaches 100% of the simulated network matrix with a fallback that is zero-cost in money. The relay also carries signaling, so no other service is needed.
- Security does not depend on the path. The relay sees only ciphertext, verified by tapping 3+ MiB of relayed traffic for plaintext markers. Impostors on the room are rejected by the pin.
- Every component is MIT or Go-standard-library code, plus our own worker. There are no new paid dependencies.
- A Go core cross-compiles for `android/arm64` today.

Conditions before any deployment or Android build:

| Gate | Condition |
|---|---|
| G1 | Physical-device validation per [PHYSICAL_VALIDATION_PLAN.md](PHYSICAL_VALIDATION_PLAN.md) |
| G2 | Owner or legal confirmation that the relay use is permitted under Cloudflare's terms (proxy and large-file clauses) |
| G3 | The owner creates a free Cloudflare account and confirms that no payment method is required. Not done in R0.2 by design. |
| G4 | Real-platform measurement of Durable Object memory, throughput, quota enforcement and the 1027 / Durable Object error behaviour |

**Watch item / R0.3 candidate: iroh as the direct-path engine.** iroh showed about 5× throughput, lower memory and a maintained Android AAR. The transport interface (`net.Conn`) and the E2E layer would stay unchanged. What blocks it now is the relay. iroh's hole-punch coordination normally uses an iroh relay. The free n0 relays are not licensed for production, and an iroh-relay-compatible Durable Object is unproven. An experiment would run iroh direct with our signaling and fall back to our Durable Object relay.

**Not selected:**
- libdatachannel: same ICE coverage as Pion, NDK build and single-maintainer Java binding, no zero-cost relay of its own.
- libwebrtc: heavy, no official Android artifacts.
- libp2p: relay limits rule out file transfer.
- Tailscale and ZeroTier: accounts per user.
- TURN-based fallback: no verified zero-cost, card-free TURN.
