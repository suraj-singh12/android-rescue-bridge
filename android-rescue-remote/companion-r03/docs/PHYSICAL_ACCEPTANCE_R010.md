# R0.10 owner testing guide: live recovery and file management

Use a **test phone and synthetic files only**. Everything here costs ₹0 and needs no account. Results so far are host simulations; this guide is what turns them into device evidence.

## What you need

- An Apple Silicon Mac (8 GB RAM is enough) with Apple Command Line Tools (`xcode-select --install` once).
- The Android test phone with Companion R0.9 already paired (if not, the kit pairs it once), a USB cable, and USB debugging allowed for this Mac. USB is used only to install the update, copy synthetic files and check results.
- About 15 minutes for the shortest run below.

Unzip `Rescue-R010.zip`, then either double-click **Rescue-R010.command** (a menu) or run the phases in Terminal from the kit folder. Each phase writes `results.md` and a reviewed zip without file names, addresses, keys, codes or invitations.

## Shortest acceptance (about 15 minutes)

```bash
bash accept-r010.sh smoke
```

1. **This Mac:** checks the kit, the Keychain helpers, and runs live recovery and file management against a simulated phone (no phone needed, about 1 minute).
2. **Your phone:** answer `y` when asked whether the phone is connected.
   - **Update:** Companion R0.10 installs over R0.9 with the same signing key. Pairing, folders and history stay. Nothing to tap.
   - **Live recovery:** lock the phone and leave it. The Mac connects at the next check-in (answer `y` to force one check through adb if you are in a hurry), browses, reads storage, downloads files and checks each SHA-256, and proves the phone refuses every change. **No tap on the phone.**
   - **File management, once:** in Companion open **My Devices → Changes from my Mac → Choose a folder for changes → Download → ARR-R07-Test → Use this folder → Allow**.
   - **File management, each time:** the phone shows **"Your Mac asks to change files"**. Tap it, check the folder, keep **30 minutes**, tap **Allow changes**. The Mac then creates a test folder, uploads a 64 MiB file and a small one, uploads the same name again (kept as `note (1).txt`), replaces a file (the old one goes to the trash), renames, copies, moves, deletes to the trash, tries six unsafe names and 100 small uploads, and checks everything back.
   - Answer two questions about what the phone showed (notification with Stop, activity history).

## Phases you can run on their own

| Command | What it proves | Phone actions |
|---|---|---|
| `install` | R0.10 updates R0.9 in place; no broad storage or accessibility permission | none |
| `live` | Read-only live recovery from the folders you already shared | none (phone locked) |
| `manage` | Owner-approved changes: upload, collision, replace, folders, rename, copy, move, trash | Allow changes |
| `manage-stop` | Tapping **Stop** in the notification (or **Stop changes now** in My Devices) during a 512 MiB upload ends it at once; no partial file appears | Allow, then Stop when asked |
| `decline` | Declining a request leaves everything unchanged and the Mac reports it | Decline |
| `reboot` | Requests still reach the phone after restart and first unlock (as R0.8) | restart, unlock once |
| `independent` | Phone on mobile data, Mac on home Wi-Fi (as R0.8) | none |
| `rehearse-live` | The kit's own checks with a simulated phone | none |
| `saved`, `syncthing`, `offmac` | R0.9 saved copies and optional Syncthing, unchanged | as R0.9 |
| `status`, `export`, `cleanup` | Results so far, one combined zip, removal of synthetic files (asks first) | none |

Repeat any phase to retry only that phase. Passed phases are kept in `~/Android Rescue R07/acceptance-r010/state/history.txt`.

## In the Mac app (optional, by hand)

Double-click **Rescue-R010.command → Open My Devices**. On the phone's card:

- **Open files** shows the phone's shared folders with free space, a folder browser, filter and search, previews of pictures and text, multi-select download with progress, retry and SHA-256 receipts (`Receipts/` in the phone's folder on the Mac).
- **Manage files…** asks the owner. After **Allow changes**, the page shows **Changes allowed until …** and the buttons Upload files, New folder, Rename, Copy, Move, Paste here and Move to trash. Folders not opened for changes show **read only**.

## Acceptance criteria

- Live recovery completes with the phone locked and untouched; every downloaded file matches its SHA-256; every change attempt in that session is refused.
- No change happens before **Allow changes**; Decline changes nothing; Stop ends an upload at once.
- Uploaded files on the phone match the Mac's files (the kit checks through adb); names never clash; deleted and replaced files are in `ARR-R07-Test/.Android Rescue trash/`.
- The notification with Stop is visible while changes are allowed; Activity lists requests, approvals and counts without file names.
- **Stop allowing changes** under **Changes from my Mac**, or removing the computer, ends write access at once.

## Afterwards

`bash accept-r010.sh cleanup` removes `Download/ARR-R07-Test` (with the test folders and its trash) from the phone and the test downloads from the Mac, each only after you confirm. To end access: on the phone **My Devices → Remove computer**, on the Mac **Forget this phone**.

## What is not covered

Other phones and Android versions, storage providers other than the phone's own storage (SD cards, cloud document providers), multi-gigabyte uploads, and battery use over days. Report what you see in `results.md`.
