# R0.12 security and reliability review: the embedded Syncthing engine

Self-review by the implementing agent, 28 December 2026, of the R0.12 increment over R0.11. Earlier reviews ([R0.11](../preserved-evidence-r011/SECURITY.md) and before) still apply. An independent review remains a release blocker (R11-3).

## What changed in the attack surface

| Area | Before (R0.11) | R0.12 |
|---|---|---|
| Code on the phone | Companion's Go core and Java | + the Syncthing v2.2.0 engine (≈ 41.7 MB, 62 Go modules, cgo SQLite), a separate process started by Companion |
| Network on the phone | Companion's QUIC/TLS sessions in visible windows; mailbox polls | + during a visible sync window: Syncthing's BEP over TLS 1.3 to the paired Mac's engine only; Syncthing's global discovery announcements and lookups; local discovery broadcasts; relay connections; NAT-PMP/UPnP probes |
| Local interfaces | none | the engine's REST/GUI on a Unix socket in app-private storage |
| Files written into the owner's folders | none outside approved changes | one `.stignore` per synchronised folder while synchronisation is on |
| Mac | My Devices on loopback; optional owner-run Syncthing | + the kit's Syncthing, started by My Devices when a phone has synchronised folders, GUI on a Unix socket under `~/Android Rescue R07/.state` |
| Messages | mailbox types of R0.7–R0.11 | + `sync_offer`, `sync_link`, request kind `sync` |

## Threats and controls

| Threat | Control | Evidence |
|---|---|---|
| Another app on the phone drives the engine (reads folders, adds a device, shares data out) | GUI/REST only on a Unix socket inside the app's private home (other apps cannot open it); per-start random 192-bit API key held in memory; random GUI password at generation; loopback TCP only if the socket path would exceed 100 bytes (not the case on Android: ≈ 70 bytes) | `TestSyncEngineLifecycle` checks the socket and that no TCP control address is used |
| A stranger's Syncthing device connects | The phone's engine knows exactly one device, the paired Mac's ID received in a sealed, signed `sync_link`; every other device is removed at each start; `autoAcceptFolders` off; Syncthing authenticates devices by certificate | `configure()` in `mobile/sync.go`; `TestR012*` |
| A compromised Mac changes or deletes phone files | Phone folders are send-only: Syncthing never applies remote changes to them | `TestR012SyncSetupDirectDeletionAndOff` writes into the Mac's copy and checks the phone |
| A compromised Mac learns more than chosen folders | Only the folders in the owner's selection are configured; paths never leave the phone; ignore rules keep the trash, partial uploads, Android's pending/trashed media and `Android/data|obb` out | `SyncTest`, `TestR012SyncSetupDirectDeletionAndOff` (trash and `.arr-*` absent on the Mac) |
| A compromised phone, or malware on it, destroys the Mac's copies (mass deletion or encryption) | Mac folders are receive-only with staggered versions for a year; saved copies (restic) snapshot complete states and are never pruned by synchronisation; the R0.9 unusual-change guard applies to saved copies | `TestR012…` checks versions for a deletion and an edit; R0.9 tests |
| A second paired phone hijacks another phone's folders | The Mac refuses an offered folder id that belongs to another phone; each phone has its own device entry and `Synced` folder | `syncOffer` |
| Replay of an old offer re-enables synchronisation after "off" | Offers carry the phone's time; the Mac keeps the newest time even after off and ignores older ones; the phone ignores older `sync_link` answers | `TestSyncGatingOnPhone`; `syncDrop` |
| Unattended use beyond consent | Off by default; separate dialog naming folders and Mac; sync windows only while on, after the Mac answered, within Wi-Fi/charging/battery; turning ongoing recovery off turns synchronisation off; remove computer deletes the engine identity | `SyncTest` |
| Engine keeps running invisibly | Runs only inside `PersistentService` with the notification and Stop; ends at done/idle/Stop/off/permission withdrawn/60 min/Android; `STMONITORED=1` (no restarting monitor); a pid file lets the next window end an orphan; `START_NOT_STICKY`, no boot receiver, no new permission | `SyncTest`, `TestSyncEngineLifecycle` (orphan ended) |
| Withdrawn All files access | Checked every 2 s during a window; ends with cause `permission`; no window starts without it | `SyncTest.turningOffOrWithdrawingAccessEndsARunningWindow` |
| Supply chain of the engine | Built from the official source archive (SHA-256 matches the release's signed sum list), vendored modules, upstream `build.go`, no modification, reproducible; the APK build refuses any other file | [engine-build.txt](results/engine-build.txt), `verifySyncthingEngine` |
| Mac kit engine | Official release program, pinned SHA-256 checked by the kit before use; if macOS blocks it the kit downloads the official zip and checks both hashes | `find_syncthing` |
| Metadata exposure through Syncthing's public services | Syncthing's global discovery learns each engine's device ID and addresses; relays see encrypted traffic and both device IDs. Content is end-to-end TLS 1.3 between the two engines. Disclosed in the consent text ("through Syncthing's public relays, which cannot read them") and guide | D-97 |
| Logs reveal file names or paths | The engine logs at WARN to `/dev/null` (`ARR_SYNCTHING_LOGDIR` only in tests); Companion's history records counts, causes and sizes only; the Mac page shows its own folder paths to its owner only; advanced details show 7-character ID prefixes | review of `stsync.Start`, `OngoingPanel.describe` |
| The engine's own data | Keys, settings and its SQLite index (file names, sizes, block hashes of the synchronised folders) live in Companion's private storage (`files/syncthing`, excluded from backup like all app data: `allowBackup=false`); Remove computer deletes them | `SyncTest.removingTheComputerForgetsTheEngineIdentity` |
| Unbounded protocol input | Offers ≤ 12 folders, ids ≤ 32 (no `/`, `\`, NUL), labels ≤ 48, ≤ 4 addresses, device 50–80 characters; Mac folder names sanitised (`safeFolderName`, never hidden or `..`) | `SyncOffer.Validate`, `TestSyncOfferJSON` |
| Disk filling on the Mac | No application limit (D-99); Syncthing's `minDiskFree` (1 %) stops pulling and reports an error shown in plain language | not tested (see qualification) |

## Reliability

- **Data loss paths checked:** deletion on the phone (versions kept), edit (old version kept), Mac write (never reaches the phone), off (Mac keeps files), phone removal and Mac forget (files kept), interrupted transfer (resumes from temporary data), engine kill (SQLite recovers; the pid file ends orphans).
- **Races:** two found by the race detector and fixed (journal counters read without lock, a test accessor).
- **Known gaps:** one 10 s stop observed once (killed at the grace limit, not reproduced); windows are capped at 60 minutes so very large first synchronisations over slow relays take several windows (each resumes).

## Permissions and Google Play

No new Android permission (policies identical to R0.11). Synchronisation depends on All files access in the debug variant, so the R0.11 Play assessment applies unchanged (declaration needed; restricted variant has no engine). Executing a bundled program from `nativeLibraryDir` is allowed by Android for apps targeting API 29+ and is what Syncthing-Fork does; Play's policy on downloading executable code does not apply because nothing is downloaded at runtime.
