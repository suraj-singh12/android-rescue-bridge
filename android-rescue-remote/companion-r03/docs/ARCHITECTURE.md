# Android Rescue Companion — R0.3 architecture

## R0.12 · integrated synchronisation (debug only)

```text
Phone (Companion .r09 v12, debug)                                Mac (deskapp + kit's syncthing)
 My Devices → Keep selected files synchronised (consent)          tracker → syncObserve
   SyncStore: folders (ids, labels, paths) · Wi-Fi · charging       sync_offer (sealed, signed) → syncOffer:
   check-in → personal.SyncInput → sync_offer when changed           AddDevice(phone) · AcceptFolder receive-only,
   sync_link ← Mac's engine ID; request kind "sync" → serve            staggered versions 1 y · ignore other phones' ids
 PersistentService (visible, Stop) → PersistentServer.createSync      sync_link → phone; request kind "sync" (setup,
   mobile.SyncEngine → libsyncthingnative.so (unmodified v2.2.0)        6 h schedule, Synchronise now, recovery hint)
     Unix-socket control, API key, STMONITORED=1, pid file        syncPoll (2 s): progress, speed, time left,
     send-only folders, Mac only device, ignore rules                 LastSync, TDone, Saved.AfterSync on complete
     events: state · sync (need, total, rate, eta, relayed)       engines: discovery + Syncthing relays (real use)
     ends: done (3 complete checks) · idle 5 min · Stop · off        loopback TCP or private strelaysrv (tests)
           · All files access withdrawn · 60 min · Android
```

- **Protocol** (`internal/rendezvous`, `internal/personal`, D-92): `TSyncOffer`/`TSyncLink` and job kind `sync`; offers are resent only when the owner's choice changes (hash in `State.SyncSent`); `State.SyncMac`/`SyncAt` hold the newest answer; `syncAllowed` gates sync requests.
- **Engine control** (`internal/stsync/embed.go`, `stsync.go`, D-95): `Identity` (keys without starting), `ShareSendOnly`, `SetIgnores`, `Completion`, `Link`, Unix-socket transport, random GUI password at generation, `Env` for Android (`HOME`, `TMPDIR`).
- **Phone window** (`core/mobile/sync.go`, D-91, D-93): `NewSyncEngine(config, listener)` validates (absolute existing folders, ≤ 120 min, Mac ID, loopback options only offline), `Start` configures exactly this window, `follow` reports once a second and ends the window; `SyncIdentity`, `SyncOfferJSON` and `SyncCleanFolders` for the app. Java: `session/SyncStore`, `PersistentServer.createSync`, `PersistentService.startSync`, `Notifications.syncText`, `ui/OngoingPanel` (section, folder chooser, consent).
- **Mac** (`internal/deskapp/sync.go`, D-92, D-98): one engine for all phones, started when a phone has synchronised folders; files under `<phone>/Synced/<label>`; `Stop receiving from this phone` sends an empty `sync_link`; removing the phone forgets its device and folders and keeps files. The page shows *Synchronised files* with state, speed, time left and folders; engine details only under Advanced.
- **Packaging** (`android/companion/build.gradle`, D-90, D-100): `build/syncthing-native/<abi>/libsyncthingnative.so` from `scripts/build-syncthing.sh`, checked by `verifySyncthingEngine`; ABI splits; debug extracts native code.
- **Simulation** (`internal/r07sim/sync.go`, `cmd/arr-r07-sim --sync-engine`): the simulated phone runs the same `mobile.SyncEngine` with a real Syncthing.

## R0.11 · storage access and whole-folder operations (debug only)

```text
Phone (Companion .r09 v11)                                   Mac (deskapp)
 My Devices: Folders I choose (default) | All shared storage (consent + Android's All files access)
 manage request → ask → ManageActivity: Where (folders | all) · view only | changes · 15–60 min
   folders → NewManageSession (SAF, R0.10)                    live page → groups of per-file items:
   all     → NewBroadSession → phone.SharedSource              download-tree · upload-plan + upload?tid · tree (copy | move)
             volumes from StorageManager, os.Root per volume   pause · resume · cancel · retry · receipts
             Android/data, Android/obb … hidden and refused    Done only when every file arrived and every folder listed
             All files access checked every 2 s                HelloOK.Caps: list_offset · replace_copy · restore
```

- **Storage choice** (`session/StorageAccess`, D-81–D-82): a mode and a consent time in `arr.r011.storage`; `available()` needs mode `all`, consent and Android's grant. `PersistentServer.createManage(…, all, changes, …)` builds a broad window only then, at most 61 minutes; `create()` (unattended) never does. The `restricted` build type (`src/restricted/AndroidManifest.xml`, `BuildConfig.ALL_FILES=false`) is the same app without the permission; `ManifestSyncTest` keeps the two manifests identical otherwise.
- **Phone protocol** (D-85–D-87): listings are name-sorted and paged by `Request.Offset`; copy and move honour `Replace` (land-then-swap); op `restore` reads `.arr-origin.json` in the dated trash folder; one handler per upload id; folders are not moved across scopes in one step.
- **Mac** (`internal/deskapp/tree.go`): planners walk phone folders with `ListAll` (one listing at a time on the session connection), create folders with checked `mkdir`, queue per-file downloads, uploads, copies or moves into the existing transfer worker, and settle each group; bounds 200,000 files, 50,000 folders, 64 levels. `web/live.js` adds folder selection, conflict choices, folder upload (picker and drag and drop) and group controls.
- **Kit** (`acceptance/r011`): `quick` and extended phases; `folders.py` drives the page API against the simulator or the real phone.

## R0.10 · live recovery and owner-approved file management (debug only)

```text
Mac page (127.0.0.1, token/Host/Origin, CSP)      Mac app (deskapp)                          Phone (Companion .r09, v10)
 Open files ──────────────────────────────▶ job kind recover, filter live ─ mailbox ─▶ check-in: serve (unattended, read-only)
 Manage files… ───────────────────────────▶ job kind manage ─────────────── mailbox ─▶ check-in: ask (never serve)
                                                                                         notification → ManageActivity
                                                                                         Allow 15/30/60 min │ Decline → TEnded "declined"
                                           Runner.Live keeps desktop.Client open ◀════ window (mutual TLS, QUIC or relay)
 browse/search/preview ── one request at a time on the session connection ──────▶ list · get · space
 download queue ───────── second lane when available ────────────────────────────▶ get (resume, SHA-256)
 upload (staged on Mac) ─ put + data + end (upload id, size, SHA-256) ───────────▶ hidden part → hash → final name (n)
 mkdir · rename · copy · move · trash ──────────────────────────────────────────▶ phone.Change{Writer, folders, until}
 Receipts/*.jsonl ◀─────── results with SHA-256, final names, trash paths          SafFileManager (SAF, write grants of
                                                                                     ManageStore folders only)
```

- **Two modes, one app** (D-73). A live session is an ordinary recovery window kept open by `Runner.Live`; nothing new is served unattended. A file-management window exists only after the owner taps Allow; it contains only the folders opened for changes and ends at the approval's end, on Stop, on removal of the folder or the computer, or when the Mac closes it. A manage job ends after its one window.
- **Protocol** (`internal/proto`): requests `put`, `mkdir`, `rename`, `copy`, `move`, `trash` and `space`; frames `TUpData`, `TUpEnd`; `HelloOK.Write`/`WriteUntil`; errors `read_only`, `exists`, `bad_name`, `no_space`, `integrity`, `protected`. A window without `phone.Change` answers every change with `read_only`.
- **Phone agent** (`internal/phone/agent_write.go`, `writer.go`): one mutex for all changes; `SafeName`; collision-safe names; trash in dated folders; replace moves the old file to the trash; uploads to `.arr-upload-<id>.part`, resumed at its length, checked against size and SHA-256, free space with a 32 MiB margin. `mobile.FileManager` maps the Writer onto Android (`CoreFileManager` → `SafFileManager`).
- **Android**: `ManageStore` (prefs `arr.r010.manage`, persisted read+write tree grants), `ManageActivity` (not exported), `PersistentServer.createManage`, `PersistentService.startManage` from the activity (foreground start allowed), `Notifications.notifyManageRequest`. `PersistentController` answers `ask` with a notification only.
- **Mac** (`internal/deskapp/live.go`, `web/live.js`): live sessions by job; transfer worker with retry, cancel and receipts; bounded search; previews of images and text only. Kit command lines `--mode live-test` and `--mode manage-test` (`cmd/arr-desktop/r010.go`). The simulator answers change requests as a simulated owner (`r07sim.Phone.Owner`).
- **Syncthing** is not embedded (D-78): path-based storage needs all-files access.

## R0.9 · saved copies and optional continuous copies (debug only)

```text
Phone (Companion .r07 or .r09)          Mac (arr-desktop)                                   Off-Mac (owner's choice)
 R0.8 check-in, scheduled copies ──▶ verified copies in <phone>/Backup (never replaced)
                                     │ hard-link tree + manifest (phone SHA-256)
                                     ▼
                                     restic repository "Saved copies" (encrypted, dated,  ── restic copy ─▶ folder / rest: (append-only) /
                                     deduplicated), test restore, retention + hold                         sftp: / rclone:remote
 "done" notice: SavedCopy ◀───────── counts and times only
 Syncthing-Fork (owner app) ──────▶  optional Syncthing: receive-only <phone>/Synced/<label>, versions ─▶ snapshotted like above
                                     Recover from saved copies: Source.Versions · Manifest · Restore → Recovered from saved copies/<date>
```

* Go: `internal/vault` (restic driver: init with an anonymous key, keys and recovery codes, backup, snapshots, ls, dump, restore with `--verify`, check, forget, copy, error classes; Keychain and file secrets), `internal/saved` (manifest from a job or synced folders, change comparison and unusual flag, `Save`, `VerifySample`, `Source`/`Repo` with resumable verified restores, `Manager` pipeline, retention, off-Mac and recovery-code rotation), `internal/stsync` (Syncthing process with privacy settings written before first start, REST client: device, pending folders, receive-only accept with staggered versioning, status, connections, QR), `deskapp/saved.go` and `deskapp/sync.go` (page API), `rendezvous.SavedCopy` in the `done` body, `personal.State.Saved`, `transport.TrimOffer` overlay ranking.
* Mac CLI: `--mode saved-on | saved | saved-offmac | saved-verify | restore` (restore also works on a new computer with `--repo` and `--recovery-code-file`); `--restic`, `--vault-keychain`, `--syncthing`. `backup` records a saved copy when saved copies are on.
* Android: `PersistentStore.savedCopy()` and one line in "Keep a copy on my Mac". No new permission, component or dependency.
* Kit: `acceptance/r09/accept-r09.sh` (smoke, saved, offmac, providers, syncthing, cloud, install, R0.8 phases, rehearse-saved), `vault9.swift`, pinned restic in the kit; Syncthing and rclone downloaded on request with pinned SHA-256.
* Job kinds share one journal: `recover` and `backup` (phone, `remote.Runner`) and `restore` (saved copies, `saved.Repo.Restore`). Same receipts, SHA-256 checks, no-clobber publication, pause, resume, cancel and job list.

## R0.8 · internet reliability and faster availability (debug only)

```text
Phone (Companion .r07, v8)                     ntfy.sh (sealed mailbox)               Mac (arr-desktop)
 check-in every ~15 min, ~5 min while charging ─▶ presence · request · signal ◀──────  Runner: request, then
 UnifiedPush MESSAGE "w" (token checked) ─┐       wake registration (sealed)          RFC 8291 wake to the
   └▶ visible check or expedited job      │       fb_* messages + encrypted           phone's push endpoint
 ntfy app (optional distributor) ◀────────┘       attachments (opt-in fallback)      Mapper: PCP/NAT-PMP/UPnP
 ICE: udp4 + udp6 host/srflx, active TCP ─────── direct ICE + pinned QUIC ─────────▶  mapped + IPv6 + passive TCP
```

* Go: `internal/portmap` (PCP, NAT-PMP, UPnP IGD, gateway discovery), `internal/wakepush` (RFC 8291 encryption and send), `remote.Mapper`, `remote` fallback runner and tombstones, `rendezvous` attachments (`SealFile`, `OpenFile`, `FileLabel`, budgets), `personal.Fallback` (phone side, budget-enforced), stale-request and low-battery rules in `personal.CheckIn`, dual-stack `netsim` profiles and `icequic.TrimOffer` ranking.
* Android: `session.UnifiedPush` (connector and receiver), `RaiseService`, `PersistentScheduler` jobs 7003 (fast, charging) and 7004 (expedited wake), `PersistentService.ACTION_CHECK`, consent field `fallback`, Faster response and Slow fallback sections in `OngoingPanel`. New components exist only in `src/debug/AndroidManifest.xml`.
* Mac: `acceptance/r08/accept-r08.sh` adds `fallback`, `wake` and `export` phases; data stays in `~/Android Rescue R07`.
* Order of attempts in a window: direct ICE over every candidate type (mapped, IPv6, IPv4, TCP); if none forms and both sides allowed it, the mailbox fallback for small files. The direct path is always preferred ([rehearsal](../preserved-evidence-r08/results/rehearsal.txt)).

## R0.7 · ongoing personal recovery (debug only)

```text
Phone (Companion .r07)                         Public mailbox (ntfy.sh)            Mac (arr-desktop --mode app)
 JobScheduler check-in every ~15 min ──GET──▶  sealed topic of the day  ◀──POST──  request (job, kind, filter)
   PersistentController: consent, grants,        presence · request · serving       Tracker: online/offline/last seen
   notifications, battery, paused                · signal · ended · done            Runner: journal, retry, resume
   core CheckIn → serve?                          (AES-GCM + Ed25519, ≤4 KB,
 PersistentService (FGS) or job-hosted window     no file data)
   notification with Stop ─ ICE offers/answers via mailbox ─▶ ICE + pinned QUIC direct ◀─ verified, no-clobber copy
```

* Go: `internal/rendezvous` (keys, envelope, ntfy client, memory and multi-server mailboxes, emergency stop), `internal/personal` (check-in decisions and job state), `internal/remote` (device store, tracker, pairing, jobs, backup manifest), `internal/deskapp` (loopback web app), `internal/r07sim` and `cmd/arr-r07-sim` (host phone simulator), `transport.MailboxSignaler` and `PhoneListener.SignalDial`.
* Android: `PersistentStore` (separate encrypted consent and history), `PersistentScheduler`, `CheckInJobService`, `PersistentController`, `PersistentServer`, `PersistentService`, `ui/OngoingPanel`. Components and the boot permission are declared only in `src/debug/AndroidManifest.xml`.
* Mac: `acceptance/r07/device7.swift` Keychain helper (one item per phone), `accept-r07.sh`, `Rescue-R07.command`.
* Pairing now runs over the mailbox when no LAN address is set. R0.6 local pairings, windows and assisted rescue are unchanged.


## R0.6 · current additions

Two independent entry points reuse the same foreground service, SAF adapter, pinned transport, listing and verified file receiver. The Java views preserve R0.5 typography, action placement, focus and dark palette. A deferred devices panel keeps the setup screen simple. The isolated AppleScript chooser in Rescue.command delegates to the Go endpoint. See the [workflow map](../../../user-docs/SYSTEM_MAP.md), [gallery](../preserved-evidence-r06/gallery/README.md) and [security boundaries](../preserved-evidence-r06/SECURITY.md).

* Assisted direct uses short-lived offers in core/internal/transport/exchange.go. The desktop holds sockets while the phone sends a reply. A five-minute exchange precedes session-bound approval. No room, alternate route or automatic ICE restart in this mode. ARR1 private LAN acceptance retains existing signaled direct and relay behaviour.
* My Devices persists only after explicit trust. PersonalStore wraps route, secret, pin, phone seed, folder names and read-only grants' URIs. device.swift stores Mac material. The service validates the precise record, notifications and optional metering policy. The phone agent recreates identities, authenticates both endpoints and admits the pinned key during an owner-started window. End the foreground session on Stop, expiry or task dismissal. No background scheduler.
* Diagnostics stay in acceptance. Node owns one private socket and upgrades only protocol routes to an ephemeral loopback workerd. No changes to deployed infrastructure. The owner controls the destination copies. Interrupted personal transfers can reuse valid partials. A completed copy is never replaced.

## Historical R0.3 baseline

The Companion is a separate Android app with a desktop test client. It is not part of Android Rescue Local (unchanged) or of the ADB-tunnel Rescue Bridge. It never uses ADB.

```text
Android Companion (Java UI + Go core AAR)                       Desktop test client (Go, macOS/Linux/Windows)
 SAF folder picker ─ SafFileSource ─┐                                   arr-desktop
 Foreground service, notification   │  mobile.Session (gomobile)              │
 with countdown and Stop            ├─ phone agent: approval, scopes,         ├─ recovery client: resume,
 Approval screen with 6-digit code  │   read-only list/get, TTL, revoke       │   SHA-256, no-clobber, lanes
 ConnectivityManager callback ──────┘                                         │
            │  direct: ICE (free STUN) + QUIC, TLS 1.3 pinned both ways ─────┤ preferred
            │  relay: WSS → Workers Free + Durable Object room, TLS 1.3 ─────┤ fallback (opaque, bounded,
            │          inside; also carries signaling and "moved" notices    │  token-admitted, fail-closed)
```

## Layers (transport independent of recovery)

| Layer | Package | Notes |
|---|---|---|
| Recovery protocol | `core/internal/proto`, `phone`, `desktop` | Closed op set: hello, list, get (offset resume), ping. Runs over any authenticated byte stream. |
| Session security | `core/internal/secure` | Ephemeral Ed25519 identities; phone key pinned from the invite; SAS from the TLS 1.3 exporter; desktop bound after approval |
| Secure channel | relay: TLS 1.3 over the relay stream; direct: QUIC's TLS 1.3 with the same identities (`secure.Channel`) | Same pin checks and SAS derivation on both paths; no double encryption on the direct path |
| Paths | `core/internal/transport`, `core/internal/icequic` | Race direct against relay; 1.5 s grace; sticky relay after a direct failure; up to 4 QUIC lanes per ICE pair, capped on the phone (R0.4) |
| Platform bridge | `core/mobile` (gomobile) ↔ `android/companion` (Java) | Contract `spec/mobile_api.go`; SAF reads arrive as detached read-only file descriptors |

## Session lifecycle

1. **Start.** The owner adds folders (SAF tree grants, not persisted), picks 15/30/60 min and taps Start. A foreground `dataSync` service starts with an ongoing notification showing a countdown and Stop. The core creates an ephemeral key and the invite `ARR1-…`.
2. **Reachable.**
   - The phone keeps one relay data socket and one signaling socket open if a relay URL is configured.
   - It answers ICE offers arriving through signaling.
   - With no relay URL there is no signaling channel and the phone is not reachable over the internet. Manual signaling is a roadmap item.
3. **Connect.** The desktop races direct ICE+QUIC against the relay. It requires the phone's QUIC/TLS key to equal the invite pin.
4. **Approve.** The desktop proves the invite secret and shows the helper the 6-digit code (R0.4). The phone shows the sanitised desktop name, key and code. The owner must tick "the helper read me this same code" before Allow is enabled. Denial or a 2-minute timeout ends the session.
5. **Recover.**
   - The desktop can only list and get files inside approved scopes.
   - Multi-file recovery on the direct path uses up to 4 lanes; the relay path uses 1.
   - Each file is verified against the phone's SHA-256 and saved under a new name if one exists.
6. **Network change.**
   - ConnectivityManager invokes `NetworkChanged()`. The phone drops live connections, redials its relay sockets on the new network and sends `moved`.
   - The desktop's control socket receives `moved`, drops its stale path and resumes.
   - QUIC/ICE also survives NAT rebinding without any of this.
7. **End.**
   - Stop, expiry or Android's dataSync timeout revokes at once: connections close and reconnects get an authenticated refusal for 5 s.
   - The service then stops (`START_NOT_STICKY`).
   - The app has no boot receiver and nothing persists.

## Relay v0.3 (relay-worker/)

The design and details are in `relay-worker/docs/RELAY.md` and `RELAY_PROTOCOL.md`.

- **Fail closed.**
  - `RELAY_ENABLED` defaults to `"0"`, which makes every route return 503.
  - `workers_dev` and `preview_urls` are off and there are no routes.
  - The check `scripts/check-deploy-disabled.mjs` enforces this and runs first in `npm test`.
- **Admission tokens.**
  - Desktops need `tok = base64url(u64be(exp) ‖ HMAC-SHA256(RELAY_KEY, "arr-relay-v1|route|exp"))`, valid for 24 h at most.
  - Without a valid `RELAY_KEY` the relay refuses desktops.
  - A room forwards nothing until a token-holding desktop joins.
- **Quota governor.**
  - It meters per UTC day, with defaults at 80 % of the Workers Free limits.
  - Incoming messages are counted 1:1, which is conservative.
  - When the budget is exhausted, new upgrades get 503 `quota_exhausted` with a retry time and data sockets close with 4029.
  - If the governor fails, the relay refuses.
- **Rate limit.** A per-IP token bucket allows 30 upgrades per minute with a burst of 10. Bucket keys are HMACs of the IP, so raw IPs are never stored.
- **R0.2 bounds kept:**
  - 1 MiB message cap, 4 GiB per room, 1 h room lifetime, 1 MiB signaling budget.
  - Single-use pairing and the hibernation API.
  - `webSocketMessage` stays synchronous.

## Android app (android/)

| Item | Value |
|---|---|
| Package | `com.androidrescue.remote.companion`, version 0.4.0-proto (R0.4) |
| SDK levels | minSdk 31, targetSdk/compileSdk 36. minSdk 31 was chosen for `SSLEngines.exportKeyingMaterial`. The Go core no longer needs it, so it could be lowered to 29 after device tests. |
| Permissions | INTERNET, ACCESS_NETWORK_STATE, FOREGROUND_SERVICE, FOREGROUND_SERVICE_DATA_SYNC, POST_NOTIFICATIONS. No storage permissions, no boot receiver (enforced by a Gradle manifest-policy check). |
| Native code | `libgojni.so` for arm64-v8a and x86_64, 16 KB-page aligned |
| Signing | Release is signed with a public TEST-ONLY key (`android/signing/README.md`); debug uses the debug key |
| Build | AGP 8.13.2, Gradle 8.14.9, NDK r27c, gomobile pinned (`android/README.md`) |

## Desktop test client

`core/cmd/arr-desktop` is pure Go (CGO off) and cross-compiles to darwin/arm64, darwin/amd64, linux and windows. Mach-O headers are recorded in `evidence/desktop-build/build.log`. It has never been run on a Mac.

Its options include:
- `--invite-file`;
- `--relay-key-file` or `ARR_RELAY_KEY` (the helper operates the relay and mints tokens);
- `--lanes`, `--get`, `--list` and `--out`.

`core/cmd/arr-phone` runs the same core on host directories for tests and demos.
