# Codex handoff — Android Rescue Remote R0.3

## State

R0.3 stopped at the **prototype acceptance gate**, before any Local integration. Nothing was pushed, merged, released or deployed, and no account was created.

**Evidence class: simulation and host builds.** No physical device, emulator (no KVM), Mac or Cloudflare deployment was used.

## Integration

| Item | Value |
|---|---|
| Baseline | `origin/dev` = `7209f44f5d311475224cb8ee5754e470293ce02b` |
| Patch 0001 | R0.2 `android-rescue-remote/connectivity-r02/` (unchanged content from the R0.2 delivery) |
| Patch 0002 | R0.3 `android-rescue-remote/companion-r03/` (163 files) |
| Scope | 0 files outside these two directories; Android Rescue Local untouched |
| Verified on a fresh dev checkout | `git am` both; relay 25/25; core vet + tests; APK build with tests, lint and policy; R0.2 tests; Local 110 tests OK; remote CI checks OK (`evidence/integration-verify.log`) |
| Apply | `integration/APPLY.md` |

## What was built

1. **Transport decision: ICE + QUIC.**
   - pion/ice v4.4.10 handles NAT traversal with free STUN; quic-go v0.61.0 carries the data.
   - Four candidates were compared under identical userspace network conditions (`source/docs/TRANSPORT_SELECTION.md`).
   - iroh is the fastest per byte but needs an iroh relay with UDP to cross NATs, which can't be run at ₹0. It was not selected.
2. **Go core (`source/core`).**
   - Recovery protocol independent of transport.
   - Mutually pinned TLS 1.3 on both paths: QUIC TLS on the direct path, with no inner TLS.
   - Up to 4 parallel QUIC lanes for multi-file recovery.
   - Network-change handling: the Android callback plus a `moved` notice through the relay room.
   - gomobile `mobile` package implementing `source/spec/mobile_api.go`.
3. **Android Companion (`source/android`).**
   - Java app with SAF read-only scopes and a dataSync foreground service showing a countdown and Stop.
   - Approval that requires confirming the code.
   - `START_NOT_STICKY`, no boot receiver, no storage permissions.
   - 45 JVM/Robolectric tests per variant; lint clean.
   - Installable APKs in `apk/`. The release APK is signed with a **public TEST-ONLY key**: never distribute it.
4. **Desktop test client.** `arr-desktop` in Go, cross-compiled for macOS arm64/amd64 (`desktop/`). It has not been run on a Mac.
5. **Relay v0.3 (`source/relay-worker`).**
   - Fail-closed deployment guard.
   - HMAC admission tokens for desktops.
   - Quota governor at 80 % of the Free limits, failing closed.
   - Per-IP rate limit.
   - 25/25 local tests.
   - **Deployment disabled:** the official terms pages returned HTTP 403 here, so permitted use is unconfirmed.

## Key numbers (simulation)

- **Connectivity:** 80/80 vnet sessions with direct + relay (34 direct, 46 relay); 34/80 direct-only, every result as predicted.
- **CPU:** 1 GiB direct took 11.3 / 11.0 s on phone / desktop (R0.2: 30 / 26 s).
- **Memory:** 16–17 MiB RSS (R0.2: 43–50 MiB).
- **Throughput:** 188 MiB/s on loopback.
- **Packet loss with 4 lanes:** 1 % loss 1.68 MiB/s (R0.2: 0.38); 10 % loss 0.38 (R0.2: 0.03); no change at a 20 Mbit/s bottleneck.
- **Network switch with callback:** 0.87–1.53 s to resume (R0.2: 6.9–7.6 s).
- **Relay outages:** relay cut 0.1 s; platform quota reset 1.6–2.0 s; relay restart about 2 s.

## Defects fixed in R0.3 (do not regress)

1. The desktop control socket must yield the room's single desktop signaling slot while dialing.
2. Wrappers around direct-path connections must forward `secure.Channel` and `OpenLane`.
3. One writer per partial file (`lockPart`) when parallel lanes request the same file.
4. On Android 12, POST_NOTIFICATIONS is checked as "notifications enabled".
5. `libgojni.so` must be linked with 16 KB page alignment (`-z max-page-size=16384`).

## Open gates and next steps

| Gate | Status |
|---|---|
| G1 | Physical acceptance (`source/docs/PHYSICAL_ACCEPTANCE.md`, about 60 min; the debug APK supports a LAN relay before G2) |
| G2 | Owner or legal confirmation of the Cloudflare terms |
| G3 | The relay operator creates a free account with no card |
| G4 | Real-platform quota and memory |

The roadmap is in `source/docs/ROADMAP.md`. Next in order:
- manual signaling in the app (R-2);
- UDP6 (R-3);
- minSdk 29 (R-4);
- lane cap on the phone (R-6).

## Environment notes for the next agent

- **Sandbox:** no outbound UDP, no network namespaces, no KVM. Background processes die between shell calls, so the test runners start workerd themselves.
- **Writable locations:** HOME is read-only. Use `android/scripts/env.sh`, which sets ANDROID_USER_HOME and GRADLE_USER_HOME; it defaults to `/projects/sandbox/r03` for the SDK and NDK.
- **Toolchain pins:**
  - Go 1.25.1, so quic-go is pinned at v0.61.0 and gomobile at `v0.0.0-20260821151724-5c0595f4cdbb` (both newer releases need Go 1.26).
  - Pion/anet needs `-ldflags=-checklinkname=0`.
- **Local relay settings:**
  - Every concurrent `wrangler dev` needs its own `--name`.
  - The relay's per-IP rate limit throttles single-host tests. `relayproc` raises the limits unless a test sets them.
- **Test keystore:** not committed. `build-apk.sh` generates a fresh one when it is missing (a different certificate from the delivered APKs; the original is in `apk/signing/`).
