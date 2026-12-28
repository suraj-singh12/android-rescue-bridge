# Working on the Companion prototype through R0.9

Read the [programme tracker](../../docs/programme/PROGRAMME_TRACKER.md), [handoff](../../docs/HANDOFF.md), [R0.6 review](preserved-evidence-r06/SECURITY.md) and [R0.7 review](preserved-evidence-r07/SECURITY.md) and [R0.8 review](preserved-evidence-r08/SECURITY.md) and [R0.9 review](preserved-evidence-r09/SECURITY.md) before work. When touching saved copies, the restic driver, Syncthing or restores, run the `TestR09*`, `internal/vault`, `internal/saved` and `internal/stsync` tests with the real programs (`ARR_RESTIC`, `ARR_REST_SERVER`, `ARR_RCLONE`, `ARR_SYNCTHING`, `ARR_STRELAYSRV`) and `acceptance/r09/rehearse-host-r09.sh` ([commands](preserved-evidence-r09/PROVENANCE.md#rerun-from-companion-r03)). When touching the mailbox, check-in, runner, transport candidates, port mapping, wake or fallback, run `acceptance/r08/rehearse-host-r08.sh` and the `TestR07*` and `TestR08*` simulations ([commands](preserved-evidence-r08/PROVENANCE.md#rerun-from-companion-r03)). Apply the root evidence and post-main documentation rules. The first Hello wait is a distinct human decision deadline. Never extend general idle timeouts to accommodate it. Do not promote LAN test capacity into a public relay. Run both acceptance harnesses and the affected Go and Android checks when changing these boundaries.

Scope: `android-rescue-remote/companion-r03/` only. This is a prototype at an acceptance gate. Do not integrate it into Android Rescue Local or the ADB-tunnel Rescue Bridge, and do not publish APKs.

## Invariants

- **Read-only recovery.** The closed op set is hello, list, get and ping. Never add write, delete, install, shell, ADB, accessibility, root or permission-changing paths.
- **Owner control.**
  - Assisted access and first pairing require explicit approval and code confirmation. Only the exact paired key may reconnect without comparison inside a distinct owner-started personal window. Keep this experiment debug-only.
  - The session is visible as a foreground notification with a countdown and Stop.
  - Sessions are time-limited (≤ 2 h), use `START_NOT_STICKY`, and have no boot receiver.
  - R0.7 ongoing recovery is debug-only and needs its own consent record. Its check-in is a persisted JobScheduler job (debug manifest only, `RECEIVE_BOOT_COMPLETED` solely for `setPersisted`). Never add a boot receiver, exact alarms, wake locks or a resident service. Never serve without the notification with Stop, beyond authorised ∩ granted ∩ requested folders, or with approval prompts. The mailbox carries sealed signalling only, except the R0.8 small-file fallback, which needs the phone owner's consent and the job flag, encrypts every attachment and stays within the phone-enforced budgets (D-59).
  - R0.8 debug exceptions, enforced by the manifest policy: exactly one exported UnifiedPush receiver with exactly the four connector actions, one exported `RaiseService` for RAISE_TO_FOREGROUND only, and `<queries>` for the distributor REGISTER action. A wake carries no instruction and only triggers the normal check-in; ignore unknown tokens. Keep the wake endpoint out of the desktop page, logs and listings. Port mapping runs on the Mac only, during a window, and is removed after. Release builds contain none of these.
  - R0.9 saved copies live on the Mac only. Never delete or replace the local copies a job made; never let a phone-side change remove an earlier saved copy (only the owner's retention rule, never the newest copy, never `keep-before-change`). Never store or log the recovery code; pass repository passwords only through pipes. Never upload anywhere the owner did not type; never accept a Syncthing folder automatically; never start Syncthing unless linked or asked. Label every restore as a saved copy of a date, not current phone contents.
  - Assisted rescue never persists SAF grants. Only My Devices may persist read grants after Trust Mac. Recheck them per window and release on removal. The app requests no storage permissions; the manifest policy check enforces this.
- **Security.**
  - Mutually pinned TLS 1.3 on every path: QUIC on direct, TLS-over-relay otherwise.
  - The SAS comes from the TLS exporter. The helper's client must show it before the owner decides (`desktop.Config.OnSAS`, R0.4 SR-01). The Android prompt is cleared only by `connected`, `approval_closed` or the end of the session.
  - The phone serves at most `transport.MaxExtraLanes` (3) extra lanes per direct session. The desktop accepts a scope only as one plain path component.
  - No custom cryptography. Use Go's standard library; relay tokens are HMAC-SHA256.
- **Relay.**
  - Deployment stays disabled: `RELAY_ENABLED=0`, and `npm test` runs the deploy guard first.
  - `webSocketMessage` must stay synchronous.
  - Tokens are accepted only in canonical base64url.
  - Desktops need admission tokens.
  - The governor fails closed.
- **Data and spend.**
  - Synthetic data only.
  - ₹0: no accounts, deployments, paid services or billing.
  - Never present simulation or host-build results as device evidence.

## Checks

The Go module requires Go 1.26 (`toolchain go1.26.12`). Physical acceptance: `docs/PHYSICAL_ACCEPTANCE.md`. Its simulation: `acceptance/rehearse-host.sh`.

```bash
(cd relay-worker && npm ci && npm test)
(cd core && go vet ./... && go test ./... && go test -race ./...)
(cd android && . scripts/env.sh && scripts/build-apk.sh ../core)
```
