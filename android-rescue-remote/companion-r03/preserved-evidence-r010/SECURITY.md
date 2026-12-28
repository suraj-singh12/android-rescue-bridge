# R0.10 security and privacy review: file management

Scope: what changed in R0.10, the owner-approved change set, the live page and the Android write path. Everything from the [R0.9 review](../preserved-evidence-r09/SECURITY.md) and earlier still applies: mutually pinned TLS 1.3 on every path, SAS from the TLS exporter, paired-key reconnection only inside owner-started windows, sealed mailbox signalling, no storage permission.

## What R0.10 allows that R0.9 did not

A paired Mac may **change** files, but only when all of these hold, each enforced on the phone:

1. The window was opened from a `manage` request that the owner approved **on the phone** a moment ago (ManageActivity). A check-in never serves a `manage` request; it returns `ask`, shown once (`personal.askFor`, `Job.Asked`). `PersistentServer.create` refuses kind `manage`; only `createManage` builds a change window, and only from the approval screen.
2. The agent has a `Change` (writer, folders, end time) and a paired computer (`Window.Pin`). Assisted sessions cannot have one (`phone.New` refuses).
3. The folder is one the owner opened for changes (`ManageStore`, read+write persisted grant). A change window contains only those folders.
4. The approval has not ended (`Change.Until`, 15–60 minutes). Changes stop at the end even if a read session continues.
5. The operation is one of put, mkdir, rename, copy, move or trash, on safe names inside the folder.

The Mac's page and command lines check the same rules first (`CanWrite`), but the phone decides.

## Threats

| Threat | What limits it | Residual risk |
|---|---|---|
| **Compromised or stolen Mac, no approval** | Read-only: every change refused with `read_only` (`TestR010ReadOnlySessionRefusesEveryChange`, `TestScopeConfinementAndReadOnly`, kit `phone refuses every change`). Reading stays within authorised folders as in R0.7. | As R0.7: it can read the authorised folders during windows until the owner removes it. |
| **Compromised Mac during an approved window** | No delete, no overwrite in place, no recursive delete: trash and replace move items into the dated `.Android Rescue trash` in the same folder; the trash folder cannot be moved, renamed, trashed, written into or copied from (`TestR010TrashIsProtectedAndRestorable`). Only folders opened for changes; until the end time; Stop ends it at once. | It can rename and move files confusingly, fill storage down to the 32 MiB margin, and place files (for example an APK in Download) that the owner might open later. Everything it changed is reversible on the phone; nothing is erased. |
| **Owner tricked into approving** | The screen names the trusted computer (fingerprint), lists the folders and the duration, defaults to 30 minutes; Allow, Decline and the duration ignore taps through overlays (`filterTouchesWhenObscured`). Requests come only from the paired computer through the sealed mailbox; unknown or stale job ids close the screen (`ManageActivityTest`). | A determined social engineer with the Mac can still ask; the request shows the computer's name the owner gave it. |
| **Replay of an old request** | The job id must equal the pending request, which expires after 3 days and is cleared on answer, turn-off and removal; each request is asked once; requests older than the consent are ignored (R0.8). | — |
| **Malicious names and paths** | `SafeName`: no `/`, `\`, `:`, control or bidi-override characters, no leading or trailing space, ≤ 255 bytes, not `.`/`..`, not the trash or upload-part names. Paths are resolved inside the scope root (`os.Root` on hosts, document-tree walk on Android); the scope root cannot be renamed, moved or trashed (`TestR010MaliciousNamesAndPaths`, Android `SafFileManagerTest`). | — |
| **Damaged or partial upload** | A hidden part file named by a random upload id; the phone re-reads and hashes it and checks the size before giving it a name; a mismatch removes it (`TestR010UploadResumeAndIntegrity`). Free space checked before data is sent (`TestR010InsufficientStorage`). | A part file can stay hidden in the folder after Stop or a crash until the same upload resumes. Listings hide it. |
| **Storage provider renames on clash** | SafFileManager compares the provider's name with the requested one after create and undoes a mismatch (`providerChosenNamesAreUndoneAndReportedAsTaken`). Move without provider support falls back to copy, size check, delete. | Providers that report wrong sizes could defeat the copy check; real providers are untested here. |
| **Two writers at once** | Phone-side changes are serialised (`writeMu`); collision-safe naming happens under the lock (`TestR010ManyFilesAndConcurrentClients`). | — |
| **Revocation** | Stop in the notification or My Devices, Stop allowing changes, Turn off ongoing recovery, Remove computer, the end time, and the emergency stop all end changes; Remove computer releases read and write grants (`ManageTest`); a revoked session ends an upload in progress without a visible file (`TestR010ApprovalEndsAndRevocation`). | As R0.7, a Mac that is offline learns of removal later; the phone refuses it at once. |
| **Local web page** | 127.0.0.1 only; launch token cookie; Host must be the loopback address (DNS rebinding); POST Origin must match; strict CSP with no inline script; `nosniff`; previews only for images (not SVG) and plain text, ≤ 20 MiB; uploads ≤ 16 GiB per file. Probes: no token, foreign origin and foreign Host all 403 ([capture log](results/desktop-capture.txt)). | Any process of the same user on the Mac can already read the Mac's data folder. |
| **Privacy of logs** | Phone history records kinds and counts only (`manage_request`, `manage_approved` with folder count and minutes, `changed` counts), never names (`historyNeverContainsFileNames`, change events carry only the operation). Kit results contain check names and counts, no file names or addresses. | The Mac's `Receipts/*.jsonl` lists file names and checksums by design; it stays in the owner's data folder. Staged uploads live in `.state/uploads/<job>` until done or the session closes; a crash leaves them there. |

## Permissions and manifest

Unchanged from R0.9: INTERNET, ACCESS_NETWORK_STATE, FOREGROUND_SERVICE, FOREGROUND_SERVICE_DATA_SYNC, POST_NOTIFICATIONS, RECEIVE_BOOT_COMPLETED (debug, persisted job only). No storage, all-files, accessibility, install or overlay permission. ManageActivity is not exported. The manifest policy check passes for debug and release ([results](results/)).

## Syncthing embedding

Rejected partly for security: it would need all-files access and its own discovery and relays (D-78, [evaluation](SYNCTHING_EMBEDDING.md)).

## Open items

- Physical tests on real document providers, including SD cards and the case-insensitive behaviour of external storage.
- A restore button for the trash on the phone and on the Mac (today: move items back from `.Android Rescue trash`).
- Clean up stale hidden upload parts older than a few days on the phone.
