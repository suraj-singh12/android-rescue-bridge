# Working on the Companion prototype through R0.11

Read the [programme tracker](../../docs/programme/PROGRAMME_TRACKER.md), [handoff](../../docs/HANDOFF.md), [R0.6 review](preserved-evidence-r06/SECURITY.md) and [R0.7 review](preserved-evidence-r07/SECURITY.md) and [R0.8 review](preserved-evidence-r08/SECURITY.md) and [R0.9 review](preserved-evidence-r09/SECURITY.md) and [R0.10 review](preserved-evidence-r010/SECURITY.md) and [R0.11 review](preserved-evidence-r011/SECURITY.md) and the [integration-readiness report](docs/INTEGRATION_READINESS_R011.md) before work. When touching storage access, whole-folder operations, capabilities, replace or restore, run `TestR011*` (`internal/e2e`, `internal/deskapp`), `TestBroadSessionValidation` (`mobile`), the Android `StorageAccessTest`, `ManifestSyncTest` and `ManageActivityTest`, the three manifest policies (`debug`, `restricted`, `release`) and `acceptance/r011/rehearse-host-r011.sh`. When touching file management, live sessions, the write protocol, ManageStore, SafFileManager or the desktop live page, run `TestR010*` and `TestScopeConfinementAndReadOnly` (`internal/e2e`, `internal/deskapp`), `internal/phone`, `TestManage*` (`mobile`), the Android `ManageTest`, `ManageActivityTest`, `SafFileManagerTest` and `GalleryTest`, and `acceptance/r010/rehearse-host-r010.sh` ([commands](preserved-evidence-r010/PROVENANCE.md#rerun-from-companion-r03)). When touching saved copies, the restic driver, Syncthing or restores, run the `TestR09*`, `internal/vault`, `internal/saved` and `internal/stsync` tests with the real programs (`ARR_RESTIC`, `ARR_REST_SERVER`, `ARR_RCLONE`, `ARR_SYNCTHING`, `ARR_STRELAYSRV`) and `acceptance/r09/rehearse-host-r09.sh` ([commands](preserved-evidence-r09/PROVENANCE.md#rerun-from-companion-r03)). When touching the mailbox, check-in, runner, transport candidates, port mapping, wake or fallback, run `acceptance/r08/rehearse-host-r08.sh` and the `TestR07*` and `TestR08*` simulations ([commands](preserved-evidence-r08/PROVENANCE.md#rerun-from-companion-r03)). Apply the root evidence and post-main documentation rules. The first Hello wait is a distinct human decision deadline. Never extend general idle timeouts to accommodate it. Do not promote LAN test capacity into a public relay. Run both acceptance harnesses and the affected Go and Android checks when changing these boundaries.

Scope: `android-rescue-remote/companion-r03/` only. This is a prototype at an acceptance gate. Do not integrate it into Android Rescue Local or the ADB-tunnel Rescue Bridge, and do not publish APKs.

## Invariants

- **Read-only unless the owner allows changes.**
  - Recovery uses the closed read set hello, list, get, space and ping.
  - R0.10 adds one closed change set: put, mkdir, rename, copy, move and trash (`proto.WriteOps`); R0.11 adds restore (out of the trash only, D-87). The phone accepts a change only in a file-management window that its owner approved on the phone for that request (kind `manage`), only in folders the owner opened for changes, and only until the approval ends. A check-in never serves a `manage` request (action `ask`), assisted sessions never get changes, and a read-only window refuses every change with `read_only`.
  - Never add permanent or recursive delete, overwrite in place, install, shell, ADB, accessibility, root or permission-changing paths.
  - **All files access (R0.11, D-81–D-83):** only the experimental `debug` variant may declare `MANAGE_EXTERNAL_STORAGE`; `restricted` and `release` never. It is used only after the owner chose All shared storage in My Devices, while Android grants it, and only inside a window the owner approves on the phone (`NewBroadSession`, at most 60 minutes, view-only unless changes are allowed). Never use it for unattended recovery, never turn it on for an existing install, never request it from a check-in, and keep `SharedSource`'s protected locations (`Android/data`, `Android/obb` and the others) refused. Withdrawing the permission must end the window. Delete and replace move the item to the folder's dated `.Android Rescue trash`. Uploads become visible only after the phone has checked their SHA-256; names never clash (`name (1).ext`), and a name the storage provider changed is undone.
- **Owner control.**
  - Assisted access and first pairing require explicit approval and code confirmation. Only the exact paired key may reconnect without comparison inside a distinct owner-started personal window. Keep this experiment debug-only.
  - The session is visible as a foreground notification with a countdown and Stop.
  - Sessions are time-limited (≤ 2 h), use `START_NOT_STICKY`, and have no boot receiver.
  - R0.7 ongoing recovery is debug-only and needs its own consent record. Its check-in is a persisted JobScheduler job (debug manifest only, `RECEIVE_BOOT_COMPLETED` solely for `setPersisted`). Never add a boot receiver, exact alarms, wake locks or a resident service. Never serve without the notification with Stop, beyond authorised ∩ granted ∩ requested folders, or with approval prompts. The mailbox carries sealed signalling only, except the R0.8 small-file fallback, which needs the phone owner's consent and the job flag, encrypts every attachment and stays within the phone-enforced budgets (D-59).
  - R0.8 debug exceptions, enforced by the manifest policy: exactly one exported UnifiedPush receiver with exactly the four connector actions, one exported `RaiseService` for RAISE_TO_FOREGROUND only, and `<queries>` for the distributor REGISTER action. A wake carries no instruction and only triggers the normal check-in; ignore unknown tokens. Keep the wake endpoint out of the desktop page, logs and listings. Port mapping runs on the Mac only, during a window, and is removed after. Release builds contain none of these.
  - R0.9 saved copies live on the Mac only. Never delete or replace the local copies a job made; never let a phone-side change remove an earlier saved copy (only the owner's retention rule, never the newest copy, never `keep-before-change`). Never store or log the recovery code; pass repository passwords only through pipes. Never upload anywhere the owner did not type; never accept a Syncthing folder automatically; never start Syncthing unless linked or asked. Label every restore as a saved copy of a date, not current phone contents.
  - Assisted rescue never persists SAF grants. Only My Devices may persist read grants after Trust Mac, and read and write grants for the folders the owner opens for changes (`ManageStore`, kept apart from the recovery folders). Recheck them per window and release on removal; removing the pairing releases both. Apart from All files access in the experimental debug variant (D-81), the app requests no storage permissions; the manifest policy check enforces this per variant.
  - Package continuity: the debug and restricted packages stay `.r09`, signed with the R0.9 debug key, so each release updates the last in place (D-79, D-89). Never commit a keystore.
  - Folder operations (D-84–D-86): report a group as done only when every file arrived and every folder was listed completely; replace is explicit and land-then-swap; never move folders between volumes in one step; never use a phone feature that `HelloOK.Caps` does not list.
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
