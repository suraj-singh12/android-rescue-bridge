# R0.11 security and reliability review (R0.6–R0.11 integration)

A focused self-review of the whole experimental Companion after R0.11, by the agent that wrote it (not independent). Earlier reviews stand: [R0.6](../preserved-evidence-r06/SECURITY.md), [R0.7](../preserved-evidence-r07/SECURITY.md), [R0.8](../preserved-evidence-r08/SECURITY.md), [R0.9](../preserved-evidence-r09/SECURITY.md), [R0.10](../preserved-evidence-r010/SECURITY.md). Defects found here were fixed and have regression tests ([qualification](QUALIFICATION.md#defects-found-and-fixed-during-r011)).

## What R0.11 changes

The experimental debug variant may hold Android's **All files access**. It is used only when all of these hold, each enforced on the phone:

1. The owner chose **All shared storage** in My Devices after reading what it includes and excludes (`StorageAccess.chooseAll`), and Android currently grants the permission (`Environment.isExternalStorageManager`). Every install and update starts at **Folders I choose**.
2. The Mac sent a `manage` request, the check-in only *asked*, and the owner chose **Where: All shared storage** on the approval screen, with or without changes, for 15–60 minutes. `NewBroadSession` refuses anything else: no paired computer, no mailbox job, an end time over 61 minutes, relative paths, a file manager or a folder approval in the same window.
3. `SharedSource` hides and refuses Android's protected locations and refuses to move, rename, copy or trash any folder that contains one.

Unattended recovery is unchanged: authorised ∩ granted SAF read folders only (`existingInstallsNeverGainBroadAccess`).

## Review by topic

| Topic | Finding | Status |
|---|---|---|
| **Read and write separation** | Read windows refuse every change (`read_only`); change windows need `phone.Change`; broad windows are view-only unless the owner ticks changes (`TestR011BroadViewOnly`). The Mac page checks first, the phone decides. Folder operations are made of the same checked single operations. | Holds |
| **Broad storage boundaries** | Paths stay inside each volume (`os.Root`, no link escapes); `Android/data`, `Android/obb`, `Android/media/.thumbnails-private`, `.android_secure`, `lost+found`, `LOST.DIR` hidden and refused case-insensitively; their parents cannot move (`TestR011SharedStorageKeepsAndroidBoundaries`, `TestR011NoSilentLossOnMoves`). Android enforces the same; this is a second line. | Holds |
| **Revocation during transfers** | Stop, Stop allowing changes, Remove computer, the end time, the emergency stop and (new) turning off All files access end the window; the permission is checked every 2 s (`turningOffAllFilesAccessEndsTheWindowAtOnce`). In-flight uploads stay hidden parts; downloads resume later. | Holds |
| **Expired and stale sessions** | Approvals carry an end time enforced in Go; requests are asked once and expire; closed sessions are not reused (R0.10 fix); a group whose window ends stays queued and continues only in a new approved window. | Holds |
| **Reinstall and enrolment migration** | Updates keep the pairing (same package and key, D-89) and never change the storage choice; reinstalling clears the choice and Android clears its grant. Downgrades are impossible by version code: keep the R0.10 APK only for reference. | Holds |
| **Path confinement** | Names from the Mac pass `SafeName` on the phone; folder plans are validated on the Mac (`safeRelPath`) and every folder is created by the phone's checked `mkdir`; downloads land through `os.Root` under the phone's folder on the Mac. | Holds |
| **Accidental data loss** | No permanent delete; replace is an explicit choice on the page (with a second confirmation for copy and move), land-then-swap and space-checked; folders never replaced; self-merge and into-itself refused; cross-volume folder moves copy, then trash; merge-moves trash the source only when every file moved. **Fixed:** self-merge trashing the source, replace order, replace on a full phone, cross-volume link loss. | Fixed, tested |
| **Interrupted replacement and recovery** | Every replace leaves both files if interrupted; trash records origin; Put back recreates folders. **Fixed:** concurrent handlers of the same upload id. | Fixed, tested |
| **Older clients** | `HelloOK.Caps` gates paging, replace and restore; R0.11 Macs treat cut listings from R0.10 phones as incomplete; R0.10 Macs ignore the new fields; the R0.10 kit passes 19/19 with R0.11 programs. | Holds |
| **Credentials and logging** | Unchanged: Keychain for pairings and saved-copy keys, recovery code never stored, history without file names (`manage_approved` records only "all,view,30"). The Mac's receipts list names and checksums by design, in the owner's data folder. | Holds |
| **Desktop page and loopback** | New endpoints sit behind the same token, Host and Origin checks; plan bodies limited to 64 MiB, uploads 16 GiB; CSP unchanged. Probes 403 ([log](results/desktop-capture.txt)). | Holds |
| **Backup integrity** | Saved copies untouched by R0.11; the R0.9 rehearsal passes 14/14 with R0.11 programs. Saved copies cover only folders served by scheduled copies (chosen folders), not broad windows. | Holds |

## Residual risks

- During an approved **broad** window with changes, a compromised Mac can rename, move and copy across all shared storage, fill it down to a 32 MiB margin and place files the owner may later open. Everything stays recoverable on the phone; nothing is erased. View-only windows limit this to reading all shared storage for up to an hour.
- All files access is a powerful Android permission. Granting it to Companion also means a future Companion bug could reach shared storage outside approved windows; the code paths that use paths are limited to `NewBroadSession`, which needs an approval.
- Real document providers and removable cards are untested on devices.
- Hidden upload parts and Mac staging files can remain after a crash until the next attempt or session close.

## Distribution and Google Play

Google Play allows `MANAGE_EXTERNAL_STORAGE` only for apps whose core purpose needs it (permitted uses include file managers and backup and restore apps), after a Permissions Declaration Form and review, and expects the Storage Access Framework where it suffices ([Google Play policy](https://support.google.com/googleplay/android-developer/answer/10467955), read 28 Dec 2026). Companion's experimental variant would need that declaration and approval; the restricted variant and release do not declare the permission. Neither is published; release remains gated (see the [integration-readiness report](../docs/INTEGRATION_READINESS_R011.md)).

## Non-goals kept

No rooting, restricted-data access, hidden operation, remote shell, arbitrary command execution, remote ADB or Android security bypass. Visible notification with Stop, authentication, encryption and session expiry are unchanged.
