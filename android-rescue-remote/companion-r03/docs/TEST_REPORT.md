# R0.3 test report

> **Historical (R0.3).** R0.4 results: `QUALIFICATION_R04.md`. R0.4 found that the 25/25 relay result below was partly luck: one token test was flaky in 25.6 % of runs (SR-07).

> **Evidence class: SIMULATION and HOST BUILDS.**
> - **No physical device and no emulator** were used. `/dev/kvm` is absent and `emulator -accel-check` reports "KVM requires a CPU that supports vmx or svm" (`android/docs/ANDROID_TEST_ENV.md`).
> - Networks are Pion vnet models (RFC 4787 NAT behaviours), a userspace UDP forwarder, and a userspace TCP proxy.
> - The relay runs locally under workerd. Data is synthetic.

## Environment

- Linux 6.1 x86_64, 8 CPUs.
- Toolchain: Go 1.25.1; Node 24, wrangler 4.177.0; JDK 21; AGP 8.13.2; Gradle 8.14.9; NDK r27c; gomobile `v0.0.0-20260821151724-5c0595f4cdbb`.
- Libraries: pion/ice v4.4.10; quic-go v0.61.0 (v0.62+ needs Go 1.26); iroh 1.7.0 (benchmark only).

## Summary of automated results

| Area | Result | Evidence |
|---|---|---|
| Go core unit/integration tests | 21/21 pass, also with `-race` (security, mobile API, relay v0.3 integration, lanes, network change) | `evidence/qualification/go-test-*.log` |
| Android app tests | 45/45 per variant (debug, release): JVM and Robolectric (fake core); lint: no issues; manifest policy check | `android/out/reports/` |
| Relay v0.3 tests | 25/25 (guard, tokens, ordering of 32 MiB, limits, quota, fault, rate limit, persistence) | `relay-worker/evidence/` |
| Transport comparison | 132 runs, 4 candidates × 11 scenarios × 3 trials, all SHA-256 verified | `bench/transport/results/` |
| Qualification suites | 160 NAT sessions, 20 loss runs, 16 resilience, 25 relay-failure, 4 × 1 GiB, 70 concurrent pairs | `evidence/qualification/*.jsonl`, `SUMMARY.md` |
| APK build | Release (TEST key) 22,106,007 B, debug 27,205,882 B; minSdk 31, target 36; arm64-v8a + x86_64; 16 KB alignment OK; v3 signature verified | `android/out/apk-verification.txt` |
| macOS desktop client | Cross-compiled darwin/arm64 (9.47 MB) and darwin/amd64 (10.1 MB), Mach-O magic `cffaedfe`; **not executed on macOS** | `evidence/desktop-build/build.log` |

## Connectivity (vnet, 2 trials per cell, 8 phone × 5 desktop network models)

| Mode | Connected | Paths |
|---|---|---|
| Direct only (ICE+QUIC, free STUN) | 34/80 (42 %), every result as RFC 4787 predicts | srflx/srflx, median connect 622 ms |
| **Direct + relay** | **80/80 (100 %)** | 34 direct (median 633 ms), 46 relay (median 1,535 ms, grace-bound) |

This is the same coverage as R0.2's Pion stack, as expected: traversal is the same ICE.

## Packet loss on the full stack (8 × 1 MiB photos, RTT 50 ms, 2 trials)

| Condition | 1 lane | 4 lanes | R0.2 (8 MiB, one file) |
|---|---|---|---|
| No loss | 8.9 MiB/s | 11.0 | – |
| 1 % loss | 0.41 | **1.68** | 0.38 |
| 5 % loss | 0.16 | **0.63** | 0.11 |
| 10 % loss | 0.09 | **0.38** | 0.03 |
| 20 Mbit/s link | 2.16 | 2.08 | – |

All 8 files were verified in every run with one owner prompt per session.

## Network changes and outages (8 MiB at 16 Mbit/s, 2 trials; time from fault end to resumed transfer)

| Case | Path sequence | Resume |
|---|---|---|
| Wi-Fi → carrier symmetric NAT, **with Android callback** | direct → relay | **1.53 s** (R0.2: 7.5 s) |
| Wi-Fi → full-cone network, **with Android callback** | direct → direct | **0.87 s** (R0.2: 7.0 s) |
| Same two cases without the callback (timeout detection only) | as above | 7.6 s / 6.9 s |
| Phone link blackout 2 s | direct, no reconnect | survived in place |
| Phone link blackout 15 s | direct → direct | 0.78 s after restore |
| Relay connection cut | relay → relay | 0.08–0.10 s |
| Relay silent blackhole 12 s | relay → relay | 3.2 s after the blackhole ended |
| Mobile API: `NetworkChanged()` mid-transfer (host, loopback) | direct / relay | 20 ms / 124 ms reconnect, resumed from offset |

## Relay failure, quota and abuse (local workerd)

| Case | Result |
|---|---|
| Relay unreachable at start | `relay-unavailable`; manual signaling still connects port-restricted pairs (2/2) |
| Platform quota (simulated 1027) at start / mid-transfer then reset | `relay-quota`; resumed 1.6–2.0 s after reset, verified |
| Relay process killed mid-transfer | Resumed 2.0–2.1 s after restart |
| Room byte budget | Stopped with `relay-byte-budget`; partial kept |
| `RELAY_ENABLED=0` | `relay-disabled` (fail closed) |
| Wrong admission key | `relay-bad-token` |
| Governor daily budget (30 requests) | `relay-quota` |
| Per-IP rate limit (burst 1) | `relay-rate-limited` with retry advice |
| Ciphertext only | No plaintext marker, path or scope name in tapped bytes |
| Impostor phone on route | Pin rejections 3/3, 0 prompts, 0 bytes |

## Large files and resources (separate processes, loopback, 1 GiB, cut at 40 %)

| Path | Throughput | Resume | CPU phone / desktop | Peak RSS phone / desktop |
|---|---|---|---|---|
| Direct ICE+QUIC | 188 MiB/s (173 with cut) | 12.8 ms, SHA-256 OK | **11.3 s / 11.0 s** (R0.2: 30 / 26) | **16.8 / 17.3 MiB** (R0.2: 43 / 50) |
| Relay (local workerd) | 181 MiB/s (163 with cut) | 32.7 ms, SHA-256 OK | 3.5 s / 5.9 s | 16.5 / 18.0 MiB |

Concurrency: 10 and 25 parallel pairs all succeeded on both paths, with aggregates of 203–290 MiB/s and endpoint RSS of 14–17 MiB.

## Defects found and fixed in R0.3

1. **Control socket and dial signaling competed** for the single desktop signaling slot in a room, which pushed direct-capable sessions onto the relay. The watch now yields during dials.
2. **The desktop test interrupter hid the direct path's secure channel and lanes.** Fixed by forwarding both, which was needed for resume tests.
3. **The same file requested twice on parallel lanes shared a partial file.** Fixed with per-file locks; the second request saves a separate verified copy.
4. **The app could not start on Android 12** (SA finding): the POST_NOTIFICATIONS check always reported denied. Android 12 now checks whether notifications are enabled.
5. **`libgojni.so` was 4 KB aligned.** It is now linked with 16 KB pages for Android 15+.
6. **The relay rate limiter blocked the single-host demo,** because phone and desktop share 127.0.0.1. This is expected behaviour; the demo raises the limit and documents why.

## Not executed (environment limits)

- **Android runtime:**
  - JNI load of the Go core;
  - SAF on real providers;
  - foreground-service behaviour, Doze and app standby;
  - real Wi-Fi/mobile handover;
  - battery and thermal.
- **macOS execution** of the desktop client, including Gatekeeper behaviour of an unsigned binary.
- **Real carrier NATs, IPv6,** and a deployed Cloudflare relay with real quota enforcement.
