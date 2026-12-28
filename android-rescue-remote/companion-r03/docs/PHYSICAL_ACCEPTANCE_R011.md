# R0.11 owner testing guide

Use a **test phone and synthetic files only**. Everything costs ₹0 and needs no account. All R0.11 results so far come from a host: no phone, emulator or Mac has run this release. This guide turns them into device evidence.

## What you need

- An Apple Silicon Mac (8 GB RAM is enough), Apple Command Line Tools (`xcode-select --install` once), 2 GB free.
- The Android test phone, a USB cable, USB debugging allowed for this Mac. USB is used only to install, copy synthetic files and check results.
- An existing R0.9/R0.10 pairing is reused. Without one, the kit pairs once (you compare a code).

Unzip `Rescue-R011.zip`. Double-click **Rescue-R011.command** for a menu, or run phases in Terminal from the kit folder. Each phase writes `results.md` and a reviewed zip without file names, addresses, keys, codes or invitations. `bash accept-r011.sh doctor` checks the Mac alone.

## Which app

| File | Storage your Mac can reach |
|---|---|
| `Companion-R011.apk` (recommended for this test) | Folders you choose, or, if you turn it on, all shared storage, each time you approve |
| `Companion-R011-restricted.apk` | Folders you choose only (no All files access at all) |

Both use the R0.9/R0.10 package and signing key, so either installs over the other or over R0.10 and keeps the pairing.

## Quick acceptance (10–15 minutes)

```bash
bash accept-r011.sh quick
```

1. **This Mac:** kit checksums, Keychain helpers, restic.
2. **Update:** Companion R0.11 installs over R0.10. The kit checks that All files access is *not* turned on by the update.
3. **Live browsing (no tap on the phone):** lock the phone. The Mac connects at the next check-in, browses, reads storage use, downloads and checks every file's SHA-256, and proves the phone refuses every change.
4. **Approved folder operations:** once (if not done in R0.10), choose `Download/ARR-R07-Test` under **My Devices → Changes from my Mac**. When the phone shows *Your Mac asks to change files*, tap it, keep 30 minutes, tap **Allow changes**. The Mac uploads a synthetic folder tree (12 levels, Unicode names, empty folders, 300 small files and a 16 MiB file), downloads it back and compares every byte and empty folder, uploads it again with *Skip*, copies and moves it on the phone, refuses moving a folder into itself, deletes to the trash and puts it back. The kit counts the files on the phone through adb.

## Extended phases (any order, each on its own)

| Command | What it proves | Phone actions |
|---|---|---|
| `storage-all` | All shared storage works, only after your choice, and `Android/data` and `Android/obb` stay out of reach | My Devices → *What your Mac can reach* → **All shared storage** → read → **Continue to Android setting** → turn it on; then on the request choose **Where: All shared storage** and Allow |
| `revoke` | Turning off All files access in Android settings, or tapping **Stop**, ends the session at once | Allow, then end it as asked |
| `decline` | Declining changes nothing; the Mac says so | Decline |
| `interrupted` | A folder download survives airplane mode for 20 seconds; every file verified | Airplane mode on and off when asked |
| `background` | Recovery with the phone locked and unplugged for 20 minutes | none |
| `reboot` | Requests still arrive after restart and the first unlock | Restart, unlock once |
| `independent` | Phone on mobile data, Mac on home Wi-Fi | none |
| `saved` | Saved copy, then recovery with the phone switched off (R0.9) | Allow scheduled copies once; phone off when asked |
| `rehearse` | The kit's own checks with simulated phones (no phone) | none |
| `status`, `export`, `cleanup` | Results so far, one combined zip, removal of synthetic files (asks first) | none |

Phases you already passed in R0.9 or R0.10 need not be repeated unless you want fresh results.

## In the Mac app (optional, by hand)

**Rescue-R011.command → Open My Devices.** On the phone's card, **Open files** (read-only, no phone tap) or **Manage files…** (asks the phone). In the file browser:

- Select files *and folders*; **Download** keeps the folder structure and empty folders, and asks whether to keep both or skip files already on this Mac (files on the Mac are never replaced).
- **Upload folder**, or drag folders from Finder onto the list (dragging also keeps empty folders).
- **Copy** or **Move**, then **Paste here** in the destination. When names are taken you choose: keep both, skip, or replace (the old file goes to the phone's trash); for folders: keep both or merge.
- **Transfers** shows each folder operation with overall progress, Pause, Resume, Cancel and Retry. *Incomplete* means some files did not arrive; nothing partial is shown as done.
- Open **Trash** (`.Android Rescue trash`), select an item and **Put back**.

## Acceptance criteria

- Live browsing and download work with the phone locked and untouched, every file verified; every change is refused there.
- Nothing changes before **Allow changes**; Decline changes nothing.
- Folder upload and download match byte for byte, including empty folders; a folder cannot be moved into itself; Put back restores where the item was.
- All shared storage is used only after your choice and Android's setting, never by the update itself; `Android/data` and `Android/obb` never appear; turning the setting off or tapping Stop ends access at once.
- The notification with Stop is visible during every session; Activity lists requests, approvals and counts without file names.

## Afterwards

`bash accept-r011.sh cleanup` removes `Download/ARR-R07-Test` (with test folders and its trash) from the phone and the test downloads from the Mac, each only after you confirm. To switch All files access off for good: My Devices → **Folders I choose**, and turn the Android setting off. To end all access: **Remove computer** on the phone, **Forget this phone** on the Mac.

## Not covered

Other phones and Android versions, SD-card and cloud document providers, multi-gigabyte folders over mobile networks, battery over days, and Google Play distribution (see the integration-readiness report).
