# 3. Capability feasibility matrix

Part of the [feasibility package](README.md). The recommended transport is the Rescue Companion described in [options](04-ARCHITECTURE_OPTIONS.md). Evidence labels are defined in the index.

## Classes

| Class | Meaning |
| --- | --- |
| **A** | Feasible with standard Android APIs in a normal, user-installed app. No debugging authorization needed. |
| **B** | Needs authorized ADB (the `shell` identity). Not available to a normal app. |
| **C** | Technically constrained. Possible in part, or only with a per-use user action. |
| **D** | Unsuitable for remote exposure by the owner's rules or by risk. Stays Local-only. |

## Matrix

"Release" is the recommended slot: **R1** first release, **R2** later, **Local** stays exclusive to USB and local Wi-Fi.

| ID | Local capability (where it lives) | Class | What the companion can and cannot do | Release | Evidence |
| --- | --- | --- | --- | --- | --- |
| C1 | **Quick Rescue and file discovery**: category catalog over readable roots (`rescue_app/catalog.py`, `storage.py`, engine `iter_find`, `android_rescue.py:501-510`) | A with a coverage caveat | Needs **All files access** (`MANAGE_EXTERNAL_STORAGE`) for documents and arbitrary files, or `READ_MEDIA_*` for photos and video (Android 14 lets the user choose Selected photos, which silently narrows coverage). It cannot read `Android/data` or other apps' directories, which the ADB shell user can often read. Local's incomplete-coverage acknowledgement must stay and must name these gaps. | **R1** | DOC (storage pages), CODE (Local), INF for ADB-vs-app coverage difference. Test P-S1, P-S2. |
| C2 | **File and folder browsing** (`storage.py`, `GET /api/storage/folder`) | A | List, stat and canonicalize paths with `java.io.File` under all-files access, or MediaStore and Storage Access Framework (SAF) with narrower grants. The SAF tree picker cannot grant the storage root or the `Download` folder (Android 11 and later). Returned rows must match Local's shape: name bytes, kind, size, modified time with timezone. | **R1** | DOC, CODE |
| C3 | **File and folder recovery** (reviewed copy: `transfer_api.py`, `transfers.py`, `transfer_worker.py`) | A | Read file ranges and stream them. Folder recovery is a list-then-read loop already done on the Mac. | **R1** | DOC; SIM E3 for the chunked, resumable path |
| C4 | **Transfer verification and receipts** (`TRANSFER_INTEGRITY.md`, `SourceVerifier` in `android_rescue.py:560-650`) | A, and stronger than ADB | Today the phone-side SHA-256 depends on `sha256sum` existing in the device shell. The companion computes SHA-256 itself with `MessageDigest`, so `source-verified` is available on every phone. The caveat is unchanged: the hash proves the bytes read, not that a live file was unchanged. Receipts, journals and no-clobber publication stay on the Mac. | **R1** | CODE, SIM E3 |
| C5 | **Cancellation** (`operations.py`, process-group kill) | A | Cooperative: the Mac closes the stream or sends cancel; the phone stops reading. Local's scheduler needs a cancel hook for a socket source. | **R1** | CODE, INF |
| C6 | **Recovery after disconnection** (same-phone retry, receipts, "Retry remaining") | A | Chunk ledger with per-chunk and whole-file hashes, restart if the source generation changed. Local's retry rules (new review, no replay, same verified identity) apply unchanged. | **R1** | SIM E3 (resume, no-clobber, changed-source restart) |
| C7 | **Share: send files and folders to the phone** (`outbound.py`, `outbound_worker.py`) | A for the `Download` folder; C elsewhere | Writing to `Download` via MediaStore needs no storage permission on Android 10 and later. Writing into arbitrary folders needs all-files access. No-clobber, staging and verification must be re-implemented on the phone (rename-if-absent is not an atomic primitive in MediaStore). 19 ADB call sites in the worker to abstract. | **R2** | DOC, CODE |
| C8 | **Install apps** (`apk.py`, `outbound_worker.py`) | C | A normal app can hand an APK to `PackageInstaller`, but Android requires the phone user to confirm every install and the app needs the "install unknown apps" permission. No silent install. The Mac cannot approve for the user. | **Later, optional.** "Send APK, the phone owner taps Install". | DOC (PackageInstaller behavior, INF for details) |
| C9 | **App installer exports** (pull base and split APKs, `android_rescue.py`) | A (INF) | `PackageManager` exposes `sourceDir` and split paths; base APKs are normally world-readable. Package visibility needs `QUERY_ALL_PACKAGES` (restricted on Google Play, fine when sideloaded). | **R2** | INF. Test P-S4. |
| C10 | **Private app data through `run-as`** (`android_rescue.py:1659-1757`) | B | Needs the debuggable-app rule that only the ADB shell can use. A normal app cannot read other apps' private directories. | **Local only** | CODE, DOC |
| C11 | **Provider data**: call log, SMS, MMS, contacts, calendar | C and D | Each needs a runtime permission the phone owner must grant to the companion (`READ_SMS` and similar), and these are among the most sensitive data classes. Remote exposure of them should need its own review. | **Local only** until the owner decides otherwise | DOC, INF |
| C12 | **Bug report and `dumpsys` diagnostics** (`advanced.py`, `android_rescue.py:997`) | B | Needs shell identity. `BugreportManager` is for privileged callers. A small device-info subset from `Build` and `PackageManager` is possible and useful for identity (C16). | **Local only** | CODE, INF |
| C13 | **Phone Shell terminal** (`terminal.py`) | B and D | Unrestricted command execution on the phone. Excluded by the owner's rules for internet exposure. | **Local only, permanently** | CODE |
| C14 | **Screen control, scrcpy** (`advanced.py:118,171,249`; `webapp.py:365`) | B and D | scrcpy drives the phone and can change state. A `MediaProjection` view-only mirror exists as a standard API but needs consent per session and is a separate product. Not requested. | **Local only** | CODE, DOC (INF) |
| C15 | **Mac ADB tab** (push, install, install-multiple; `outbound.py:179`) | B and D | A command interface over ADB. | **Local only** | CODE |
| C16 | **Connection and identity** (`connection.py:515` match properties `ro.serialno`, `ro.build.fingerprint`, `ro.product.model`; `:658`) | C | A normal app **cannot** read the hardware serial: `Build.getSerial()` needs a privileged permission or carrier or device-owner status (DOC). The companion can report model, build fingerprint and an app-generated key. So Internet needs an **enrolled-key identity class**. Optional one-time binding to a USB-verified serial is possible and is decision O7. | **R1** | DOC, CODE |
| C17 | **Case manifests, resume, history, diagnostics export** | A | Mac-side. Case schema and compatibility CLI unchanged. A case started over Internet records the identity class so a later USB resume cannot silently treat it as the same device unless linked. Diagnostics redaction must add relay address, mailbox ids and key fingerprints. | **R1** | CODE |
| C18 | **Wireless pairing and USB discovery** (`connection.py`, CONNECTION.md) | B | Local-network ADB. Not applicable to Internet. Stays as is. | **Local only** | CODE |
| C19 | **Basic and Power UI** (`webapp.py`, `ui/`) | A | Reuse. One new connection option, new status strings. | **R1** | CODE |
| C20 | **Terminal-style status or logs** | n/a | The Activity page continues to work from scheduler records. | **R1** | CODE |

## What falls out of the matrix

**First release**: C1 to C6, C16, C17, C19, C20. Read-only toward the phone. The phone owner chooses scope at session start.

**Second release candidates**: C7 (Share, `Download` only at first), C9 (APK exports).

**Stays Local-only**: C10 to C15 and C18. These need the shell identity, or are unrestricted command execution, or are sensitive data classes the owner has not asked to expose.

**Optional later, owner decides**: C8 (phone-confirmed APK send), C11 (provider data), ADB over Internet (see [options](04-ARCHITECTURE_OPTIONS.md#option-b-in-detail)).

## Coverage difference to tell the user

An Internet recovery cannot claim the same coverage as a USB recovery. Local already distinguishes complete, partial, unavailable, failed and interrupted states and requires an acknowledgement for incomplete coverage. The Internet provider should always start from "partial" for the categories that need `Android/data`, other users, or private storage, and say why. The size of this gap on real phones is unmeasured: [P-S2](09-PHYSICAL_VALIDATION_PLAN.md#storage-and-permissions).
