# R0.3 recommendation: direct transport

**Recommendation: adopt ice-quic (the `icequic` package: pion/ice v4 + quic-go v0.61.0) as the direct transport.**
Keep the R0.2 relay as the fallback. Before shipping, raise QUIC `MaxIdleTimeout` (and the ICE failed timeout to match) if
blackouts longer than 15 s must survive, and treat random-loss performance as an open item.

## Evidence

All numbers are from `results/SUMMARY.md`: medians of 3 trials, with the same udpem seeds for every candidate.

| | pion-dc (R0.2) | pion-dc-tuned | ice-quic | iroh |
|---|---|---|---|---|
| Baseline goodput, 256 MiB | 86 MiB/s | 80 MiB/s | 161 MiB/s | **319 MiB/s** |
| rtt100 / rtt300 goodput | 20.5 / 9.6 | 29.5 / 11.6 | 80 / 28 | **96 / 43** |
| loss1 / loss5 / loss10 (rtt50) | 0.36 / 0.11 / 0.02 | **4.7 / 4.3 / 3.8** ⚠ | 0.39 / 0.17 / 0.12 | 0.33 / 0.14 / 0.09 |
| burst (GE ≈2%, rtt50) | 0.42 | **4.6** ⚠ | 0.64 | 0.60 |
| rate20 (line ≈2.3 MiB/s payload) | 2.05 | 2.18 | **2.26** | 2.25 |
| Connect at rtt50 (spawn → stream ready) | 346 ms | 345 ms | 188 ms | **88 ms** |
| Sender CPU per GiB (baseline) | 30.0 s | 29.5 s | 11.4 s | **4.7 s** |
| Receiver CPU per GiB | 24.4 s | 23.9 s | 9.4 s | **4.6 s** |
| Peak RSS sender / receiver (baseline) | 45 / 23 MiB | 45 / 42 MiB | **18 / 18 MiB** | 56 / 19 MiB |
| blackout5: survived, recovery | 3/3, 2.8 s | 3/3, **0.4 s** | 3/3, 4.4 s | 3/3, 2.4 s |
| blackout20: survived | 0/3 (dies at 9.4 s) | 0/3 (15.1 s) | 0/3 (15.2 s, idle timeout) | **3/3, 2.7 s** |
| rebind: survived, recovery | 0/3 (dies at 9.4 s) | 3/3, **1.5 s** | 3/3, 2.4 s | 0/3 (stalls, no error by cap) |
| Integrity (SHA or verified prefix) | 33/33 | 33/33 | 33/33 | 33/33 |

The ⚠ marks pion-dc-tuned's loss numbers; the reason is explained under "Why not pion-dc-tuned".

## Why ice-quic

- **Throughput and cost against Pion:**
  - It moves about 2× Pion's bytes on a clean path and 3–4× on long-RTT paths.
  - It uses about one third of the CPU per GiB. This matters on a phone: about 11 s against about 30 s of CPU per GiB.
  - It has the smallest memory footprint (18 MiB RSS).
- **Rebind survival:** it is the only one of the two fast candidates that survives the phone's NAT rebinding without application reconnect. ICE learns the new address from authenticated binding requests, and `SwitchOnStale` selects it. QUIC never sees a migration.
  - iroh, without a relay, did not recover: the QUIC client kept sending to the old server address while the phone's packets arrived from the new one.
  - In production iroh would re-holepunch through its relay, but that path is exactly what is not free to deploy (below).
- **Deployment:** NAT traversal uses free public STUN (e.g. stun.cloudflare.com) and the signaling channel R0.2 already has.
  - iroh 1.7.0 discovers its public address only through QAD probes to iroh relays over UDP, with no STUN client (`android/ANDROID.md`). It therefore needs a UDP-capable iroh relay, which Cloudflare Workers cannot host. n0's public relays are not for production use; that is R0.2's finding and was not re-verified here.
- **Android:** a pure-Go cross-build for android/arm64 links (it needs `-ldflags=-checklinkname=0` because of `wlynxg/anet`, the same as Pion). It ships through the same gomobile path as the rest of the Go core.
  - It adds no JNA and no 23.6 MB multi-ABI AAR. iroh's arm64 `.so` alone is 13.2 MB.
- **Security model:** TLS 1.3 with mutual SPKI pinning carried in the signaled Offer. `ExportKeyingMaterial` is available for channel binding (`Session.ExportKeyingMaterial`). DTLS plus a second inner TLS layer, as in R0.2, is not needed.

## Why not the others

- **iroh** is the fastest and cheapest on CPU in every clean or delayed scenario. It connects in about 1.75 RTT and survived the 20 s blackout, because its default idle timeout is 30 s.
  - Its weaknesses for this product are deployment ones: NAT traversal depends on iroh relays with UDP (QAD), and it added a large native AAR plus JNA.
  - Its lossy-link behaviour is no better than ice-quic's.
  - It did not survive REBIND on a direct-only path.
  - If a self-hosted iroh relay becomes acceptable later, it is the strongest alternative.
- **pion-dc (R0.2)** is slowest, costs the most CPU, collapses under loss, and dies on rebind.
- **pion-dc-tuned** wins every random-loss scenario, but only because of `SetSCTPMinCwnd(256 KiB)`.
  - That floor stops the congestion window from shrinking below about 5 MiB/s at 50 ms RTT, so it partly ignores loss as a congestion signal.
  - It works on this bench because udpem loss is random and not caused by congestion.
  - On a congested link the floor is a liability. In the search, a 512 KiB floor collapsed rate20 to 1.09 MiB/s (`results/tune/tune.txt`, variant K).
  - Without the floor, Pion is no better than QUIC under loss. On clean and long-RTT paths it remains 2–4× slower and about 3× more CPU-hungry than ice-quic.

## Caveats

- **Loopback only:**
  - udpem is a userspace forwarder on 127.0.0.1. Its own ceiling and timer granularity (about 1 ms delay overshoot) apply, along with kernel loopback buffers.
  - Baseline numbers are CPU-bound process-to-process rates, not radio rates.
  - No NAT behaviour is emulated: there is no mapping timeout, filtering or symmetric NAT. REBIND models only "the phone's address as seen by the desktop changes".
- **Same conditions, different defaults:** all candidates saw the same seeded impairments, but their liveness settings differ. Death times in blackout20 and rebind reflect configuration:
  - Pion R0.2 fails after ICE 3+6 s.
  - pion-dc-tuned and ice-quic fail after 15 s, set to match each other.
  - iroh uses its defaults: 30 s idle, 15 s per-path idle.
  - A 30 s QUIC idle timeout would most likely let ice-quic survive blackout20. This was not measured.
- **Lossy links are unsolved for QUIC:** at 1% random loss every loss-based congestion controller lands near the Reno/Mathis bound, about 0.33 MiB/s at 50 ms RTT. quic-go v0.61 offers no BBR. Use the relay fallback or accept slow progress on very lossy direct paths. Evaluating a loss-tolerant controller is a follow-up.
- **ice-quic recovery after a 5 s blackout is slow (4.4 s):** QUIC's PTO backoff causes this. Making ICE consent or keepalives trigger an immediate QUIC probe after connectivity returns could shorten it; this is untested.
- **iroh is not entirely stock:** its flow-control windows were raised to 64 MiB to match ice-quic. Stock windows gave 10.7 / 3.1 MiB/s at rtt100 / rtt300. Its QNT holepunch probes to the peer's real loopback port were dropped with an LD_PRELOAD shim, because otherwise iroh bypassed udpem.
- **Not physical devices:** there was no Android device, no radio, and no battery or thermal effects. gomobile bind was not run, only the Go android/arm64 cross-link.
- **Shortened caps:** time caps of 12–32 s were used for impaired scenarios, against the suggested 30 s. Goodput figures for lossy runs are therefore over short windows, which include slow start.
