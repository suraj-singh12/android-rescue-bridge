# Direct-path transport selection (R0.3)

> **Evidence class: simulation.** Separate OS processes on one Linux host, connected through one userspace UDP impairment forwarder (`bench/transport/udpem`) with identical seeds per trial. There is no NAT emulation in this comparison and no physical device. Raw data: `bench/transport/results/raw/runs.jsonl` (132 runs, every one SHA-256 verified); tables: `bench/transport/results/SUMMARY.md`.

## Candidates

| Candidate | Stack | Android path |
|---|---|---|
| pion-dc | Pion WebRTC v4.2.30 data channel (SCTP over DTLS), R0.2 settings | Go core via gomobile |
| pion-dc-tuned | Same, with SCTP minimum congestion window 256 KiB, fast-retransmit window 128 KiB, RTO 200 ms–1 s | Go core via gomobile |
| ice-quic | pion/ice v4.4.10 for NAT traversal, quic-go v0.61.0 over the selected ICE pair, mutually pinned TLS 1.3 inside QUIC | Go core via gomobile |
| iroh | iroh 1.7.0 (QUIC with multipath), relay disabled | iroh-ffi `computer.iroh:iroh-android` 2.0.0 AAR (Kotlin, JNA) |

## Results (median of 3 trials; rtt50 = 25 ms one way)

| Scenario | pion-dc | pion-dc-tuned | ice-quic | iroh |
|---|---|---|---|---|
| Baseline throughput, 256 MiB | 86 MiB/s | 80 | 161 | **319** |
| RTT 100 / 300 ms | 20.5 / 9.6 | 29.5 / 11.6 | 80.2 / 28.2 | **96.2 / 43.2** |
| Loss 1 / 5 / 10 % (rtt50) | 0.36 / 0.11 / 0.02 | 4.68 / 4.30 / 3.81 * | 0.39 / 0.17 / 0.12 | 0.33 / 0.14 / 0.09 |
| Burst loss ≈ 2 % | 0.42 | 4.63 * | 0.64 | 0.60 |
| 20 Mbit/s link | 2.05 | 2.18 | 2.26 | 2.25 |
| Connect time at rtt50 | 346 ms | 345 | 188 | **88** |
| CPU s per GiB, sender / receiver | 30.0 / 24.4 | 29.5 / 23.9 | 11.4 / 9.4 | **4.7 / 4.6** |
| Peak RSS sender / receiver | 45 / 23 MiB | 45 / 42 | **18 / 18** | 56 / 19 |
| Survives 5 s blackout | 3/3 | 3/3 | 3/3 | 3/3 |
| Survives 20 s blackout | 0/3 (dies 9.4 s) | 0/3 (15 s) | 0/3 (15 s idle timeout) | **3/3** |
| Survives NAT rebinding | 0/3 | **3/3** | **3/3** (1.5–2.4 s) | 0/3 (stalls, no error) |

\* The tuned SCTP "wins" under loss only because a 256 KiB congestion-window floor partly ignores loss. That makes it unfair on congested paths. Every loss-respecting candidate sits near the TCP-friendly bound of about 0.33 MiB/s at 1 % loss and 50 ms RTT.

## Deployment facts that decide the choice

- **iroh needs an iroh relay to cross NATs.** iroh 1.7.0 learns its public address only through QUIC Address Discovery probes to iroh relay servers over UDP. It has no STUN client and runs no reports without relays (iroh-1.7.0 `src/net_report/probes.rs:25-34`, `src/net_report.rs:88-98, 494-530`, `src/socket.rs:1771-1778`).
  - n0's public relays are for "development and hobby use only" (R0.2 research).
  - Cloudflare Workers cannot serve UDP.
  - A self-hosted iroh relay therefore needs a paid or donated server, which breaks the ₹0 rule.
- **ICE needs only free public STUN** (`stun.cloudflare.com`, "free and unlimited") and any signaling channel. The R0.2 relay already provides that channel.
- **Android packaging:**
  - iroh would add a 23.6 MB AAR, JNA and Kotlin coroutines.
  - The Go core (ICE+QUIC, relay client, recovery protocol) is one 8.1 MB AAR. The resulting test-signed release APK is 22.1 MB with arm64-v8a and x86_64.

## Decision

**Direct path: ice-quic** (pion/ice + quic-go). Relay fallback: the R0.2/R0.3 Workers relay.

| Against | Reason |
|---|---|
| pion-dc (R0.2) | ice-quic gives 1.9× throughput, 3–4× on long RTT, 2.6× less CPU, 2.5× less memory, survives NAT rebinding, and is 6× better at 10 % loss |
| pion-dc-tuned | Its loss "gain" comes from ignoring congestion signals. CPU and memory remain the R0.2 cost. |
| iroh | Fastest and cheapest per byte, but its NAT traversal requires an iroh relay that cannot be run at ₹0. It is also a second language stack on Android (Kotlin + JNA beside the Go core). It did not survive rebinding on a direct-only path. |

iroh stays the benchmark to beat. Revisit it if a zero-cost iroh relay becomes available, or if the owner accepts a paid relay.

## R0.3 work on the selected transport (product stack, vnet simulation)

| R0.2 weakness | R0.3 remedy | Result (TEST_REPORT.md) |
|---|---|---|
| CPU ≈ 30 s/GiB per endpoint | QUIC replaces SCTP/DTLS. The direct path's QUIC TLS is the end-to-end layer, with no inner TLS, so it is not double-encrypted. | 1 GiB, two processes: phone 11.3 s, desktop 11.0 s CPU; RSS 16–17 MiB; 188 MiB/s |
| Packet loss | Up to 4 parallel QUIC "lanes" on one ICE pair, each with its own congestion controller, used for multi-file recovery | 8 × 1 MiB at 1 / 5 / 10 % loss: 0.41 → 1.68, 0.16 → 0.63, 0.09 → 0.38 MiB/s (≈ 4×). No change at a 20 Mbit/s bottleneck (2.16 vs 2.08). |
| Network switching ≈ 7 s | The Android ConnectivityManager callback drops stale paths and redials. The phone sends a `moved` notice through the relay room, and the desktop drops its stale path at once. | Wi-Fi → carrier symmetric NAT: 7.6 s → 1.5 s (direct → relay). Wi-Fi → full cone: 6.9 s → 0.87 s (direct → direct). |
| NAT rebinding kills the path | ICE "switch on stale" in icequic | Survives in 1.5–2.4 s with no reconnect |
