# Threat model — Android Rescue Companion (R0.3)

This updates the R0.2 model (`connectivity-r02/docs/THREAT_MODEL.md`); its threats T1–T16 still apply. The changes are a new direct transport (QUIC over ICE), an Android app, relay admission tokens and quota governance, parallel lanes and network-change signaling.

## Assets and actors

Assets and actors are unchanged from R0.2. Two items are added:
- **A7: the relay operator's RELAY_KEY.**
- **The Android app's grants:** SAF tree permissions and the foreground service.

## Changed or new threats

| # | Threat | Mitigation | Evidence (simulation/host only) |
|---|---|---|---|
| T1' | Content read on the direct path | QUIC TLS 1.3 with ephemeral Ed25519 identities. The desktop requires the phone's key to equal the invite pin (`DialDirect` and `desktop.Connect`). The phone binds the approved desktop key. | `TestImpostorPhoneRejectedByPin`, mobile e2e (SAS equal on both ends) |
| T3' | Impostor phone answers ICE offers through the relay room | The answer's SPKI must equal the invite pin before QUIC starts, and is checked again after the handshake | `DialDirect` pin check; `impostor-phone-on-route` (relay path) |
| T6' | A second desktop uses parallel lanes or the `moved` channel to piggyback | Lanes are full QUIC connections with the same pinned TLS and each runs `hello` with the invite secret. The phone's `acceptClient` rejects keys other than the approved one. `moved` only makes the desktop redial. | Demo step 2 (second key refused); mobile e2e (8 files, 4 lanes, 1 prompt) |
| T13' | Strangers use the relay as a free pipe, causing terms exposure and quota theft | Desktop admission tokens (HMAC-SHA256 with the operator's key, ≤ 24 h, route-bound). Phone-only rooms never forward. Per-IP rate limit. Daily governor at 80 % of Free limits. Fail closed when misconfigured. | relay-worker `npm test` 25/25; qualification `relay-wrong-admission-key`, `relay-rate-limited-ip`, `relay-governor-daily-budget-exhausted`, `relay-disabled-by-operator` |
| T17 | RELAY_KEY leak (A7) | The key stays with the relay operator (helper) and is never placed in the invite or the phone. A leak allows only relay use, not data access (E2E is unaffected). Rotate with `wrangler secret`. | Design |
| T18 | Relay accidentally deployed or enabled | `RELAY_ENABLED=0` by default, `workers_dev`/`preview_urls` off, no routes, no deploy script, guard script in tests | `01-guard` tests (13 mutated configs rejected) |
| T19 | Malicious desktop exhausts phone resources with many lanes or connections | The phone answers at most 3 pending direct offers. Lanes only start after the desktop key is approved. Lanes stop with the session. | Code; *a per-session lane cap on the phone is a roadmap item (R-6)* |
| T20 | Android: access persists after the session | SAF grants are not persisted. `START_NOT_STICKY`, no boot receiver. Stop, expiry and Android 15 `onTimeout` end the session. The core keeps nothing on disk. | Robolectric tests (Stop, ended, onTimeout); manifest policy check |
| T21 | Android: hostile or slow document provider (cloud folders, pipes) | 30 s timeout per SAF call. Size and mtime are checked before and after a read; growth is refused; sources may be non-seekable (the prefix is re-read for resume). Names containing `/`, `\`, NUL, `.` or `..` are dropped. | `mobile` tests with a SAF-like source |
| T22 | ws:// downgrade | The core accepts `ws://` only for loopback/emulator hosts and otherwise requires `wss://`. Android's network security config does not cover Go sockets, so the core enforces this itself. | `TestConfigValidation` |
| T23 | Shoulder-surfing or misreading the approval code | Allow stays disabled until the owner confirms the code matches. Deny is always available. A 2-minute timeout denies. | Robolectric approval test; **UX validation needed on devices** |

## Residual risks

- **R1–R6 from R0.2 remain.** R4 (CPU) is reduced: 11 s/GiB instead of 30 s/GiB on the host.
- **R7:** Cloudflare terms for this use are unconfirmed (`relay-worker/docs/TERMS_REVIEW.md`). The relay stays disabled.
- **R8:** gomobile JNI, SAF descriptors, the foreground service and Doze behaviour have never run on Android, because there is no device or emulator here (`android/docs/ANDROID_TEST_ENV.md`).
- **R9:** Parallel lanes are more aggressive than a single flow on shared bottlenecks. They are capped at 4 and used only for multi-file recovery on the direct path; no harm was measured at 20 Mbit/s.
