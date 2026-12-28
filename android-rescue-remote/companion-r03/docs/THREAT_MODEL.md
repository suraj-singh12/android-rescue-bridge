# Threat model — Android Rescue Companion (R0.3, updated in R0.4)

## R0.6 amendment

The [persistent access review](../preserved-evidence-r06/SECURITY.md) extends the baseline below. Add theft of a paired machine, local helper abuse, stale grants, crash consistency, clipboard exposure and personal-route linkability. The trust boundary includes the unlocked OS account on each end. Retain explicit code comparison for assistance and trust establishment, no implicit elevation from assistance, no background wake, and the same narrow read protocol in every window. Validate removal and screen lock on real devices before wider use.

## Historical assumptions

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
| T19 | Malicious desktop exhausts phone resources with many lanes or connections | The phone answers at most 3 pending direct offers. **R0.4:** at most 3 extra lanes per direct session (4 in total); further lanes are closed at once. Lanes stop with the session. | `TestPhoneCapsExtraLanes` (SR-03) |
| T20 | Android: access persists after the session | SAF grants are not persisted. `START_NOT_STICKY`, no boot receiver. Stop, expiry and Android 15 `onTimeout` end the session. The core keeps nothing on disk. | Robolectric tests (Stop, ended, onTimeout); manifest policy check |
| T21 | Android: hostile or slow document provider (cloud folders, pipes) | 30 s timeout per SAF call. Size and mtime are checked before and after a read; growth is refused; sources may be non-seekable (the prefix is re-read for resume). Names containing `/`, `\`, NUL, `.` or `..` are dropped. | `mobile` tests with a SAF-like source |
| T22 | ws:// downgrade | The core accepts `ws://` only for loopback/emulator hosts and otherwise requires `wss://`. Android's network security config does not cover Go sockets, so the core enforces this itself. | `TestConfigValidation` |
| T23 | Shoulder-surfing or misreading the approval code; a leaked invite used first | Allow stays disabled until the owner confirms the code matches. Deny is always available. A 2-minute timeout denies. **R0.4:** the helper's client shows the code before the owner decides (SR-01). The prompt stays up when unrelated connections end (SR-02). Taps through overlays are ignored (SR-11). | `TestSASShownToHelperBeforeOwnerDecides`, Robolectric approval tests; **UX validation pending on devices (A2)** |
| T24 | Malicious or modified phone attacks the helper's computer (new in R0.4) | The desktop accepts a scope only as one plain path component, and the path only as a cleaned relative path. Files are never overwritten. A file must have exactly the announced size and matching SHA-256 before it is published. | `TestDesktopRejectsEscapingScopeNames` (SR-05), `TestTruncatedTransferIsNotPublished` (SR-06) |
| T25 | Helper-controlled desktop name spoofs the prompt (bidi, newlines, control characters) (new in R0.4) | `phone.DisplayName` filters and bounds the name; the owner decides on the code, not the name | `TestDesktopNameSanitizedForPrompt` (SR-04) |
| T26 | Vulnerable toolchain or dependencies in the phone library or desktop binary (new in R0.4) | Supported Go 1.26.12 is pinned in `go.mod`; `govulncheck` runs on source and on the shipped binaries; `npm audit`; the Gradle distribution checksum is pinned | `evidence/final/govulncheck*.txt` (SR-12, SR-13) |
| T27 | Admission token leaks through logs or reports (new in R0.4) | Dial errors redact the token. Acceptance evidence is checked for key and invite strings. | `TestRelayDialErrorDoesNotLeakAdmissionToken` (SR-08); rehearsal checks |

## Residual risks

- **R1–R6 from R0.2 remain.** R4 (CPU) is reduced: 11 s/GiB instead of 30 s/GiB on the host.
- **R7:** Cloudflare terms for this use are unconfirmed (`relay-worker/docs/TERMS_REVIEW.md`). The relay stays disabled.
- **R8:** gomobile JNI, SAF descriptors, the foreground service and Doze behaviour have never run on Android, because there is no device or emulator here (`android/docs/ANDROID_TEST_ENV.md`).
- **R9:** Parallel lanes are more aggressive than a single flow on shared bottlenecks. They are capped at 4 and used only for multi-file recovery on the direct path; no harm was measured at 20 Mbit/s.
- **R10 (R0.4):** The relay governor does not meter Durable Object duration (SR-14). On Workers Free the platform fails closed instead of billing. This must be fixed before G3.
- **R11 (R0.4):** A malicious relay can make an endpoint buffer about 65 MiB (SR-15). A route-knower can displace the phone socket or end the session with bad secrets (SR-18). Both are denial of service only.
- **R12 (R0.4):** All R0.4 results are from host tests and simulation. Physical acceptance (G1) is pending.
