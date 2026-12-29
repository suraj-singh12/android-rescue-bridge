# R0.12 owner testing guide

**R0.12 pairing follow-up · 29 December 2026.** The Mac acceptance filter suppressed the comparison code. The [short-code prototype and test procedure](SHORT_PAIRING.md) require matching builds and review. The acceptance launcher now checks the latest private approval, updates the APK in place and verifies installed bytes before pairing. Physical acceptance remains open.


Use a **test phone and synthetic files only**. Everything costs ₹0 and needs no account. All R0.12 results so far come from a Linux host: no phone, emulator or Mac has run this release. This guide turns them into device evidence.

R0.12 puts synchronisation inside Companion. There is no Syncthing-Fork app to install, no device ID to copy, no QR code and no Syncthing web page. You turn it on in Companion, choose folders, and your Mac sets itself up.

## What you need

- An Apple Silicon Mac (8 GB RAM is enough), Apple Command Line Tools (`xcode-select --install` once), 4 GB free (the 1 GiB test needs room for the copy and its earlier versions).
- The Android test phone, a USB cable, USB debugging allowed for this Mac. USB is used only to install, copy synthetic files and check results.
- An existing R0.9–R0.11 pairing is reused with no code. Without one, the kit pairs once: type the phone's eight-character **Pairing code** (hidden input), then answer **Do these match?** by comparing the second code on both screens by eye. If the Mac cannot read its Keychain, the kit stops instead of pairing again.

Unzip `Rescue-R012.zip`. Double-click **Rescue-R012.command** for a menu, or run phases in Terminal from the kit folder. Each phase writes `results.md` and a reviewed zip without file names, addresses, keys, codes or invitations. `bash accept-r012.sh doctor` checks the Mac alone. If macOS blocks a program in the kit, allow it in **System Settings → Privacy & Security**, or let the kit download the official release (it checks the published SHA-256). If macOS asks whether `syncthing` may accept incoming connections, **Allow** gives direct connections on your network; **Don't Allow** still works through relays.

## Which app

| File | What it does |
|---|---|
| `Companion-R012.apk` (recommended) | Everything in R0.11, plus **Keep selected files synchronised**. Universal build (arm64 and x86_64), 42.7 MB. |
| `Companion-R012-arm64-v8a.apk` (download page) | The same app for 64-bit ARM phones only, 20.7 MB. |
| `Companion-R012-restricted.apk` | Folders you choose only, no All files access, **no synchronisation** (the engine reads folders by path, which needs All files access). |

All use the R0.9–R0.11 package and signing key, so they install over R0.11 and keep the pairing. Synchronisation is off after the update until you turn it on.

## Quick acceptance (15–20 minutes)

```bash
bash accept-r012.sh quick
```

1. **This Mac:** kit checksums, the pinned synchronisation engine, Keychain helpers, restic.
2. **Update:** Companion R0.12 installs over R0.11. The kit checks that the update turned nothing on.
3. **Live browsing and folder operations** as in R0.11 (lock the phone; later approve changes once).
4. **Quick synchronisation test.** The kit copies a synthetic folder (300 small notes, nested and empty folders, a duplicate, a 64 MiB video) into `Download/ARR-R07-Test/Sync-R012` on the phone. If All files access is off, it asks you to turn it on (My Devices → *What your Mac can reach* → **All shared storage**).
   - On the phone: **My Devices → Keep selected files synchronised** → tick it → choose **ARR-R07-Test** → OK → read the text → **Turn on**. Then tap **Synchronise now**.
   - The notification *Synchronising with your Mac* shows what is left, the speed, the time left and **Stop**. It ends by itself about 3 seconds after your Mac has everything.
   - The kit checks every file's SHA-256 on the Mac, deletes one note on the phone through adb and checks that the Mac keeps it as an earlier version, then copies a 512 MiB file: tap **Stop** when the notification shows it sending, then **Synchronise now** again; the kit checks the file completes without starting over.

## Synchronisation phases

| Command | What it proves | Phone actions |
|---|---|---|
| `sync` | The quick test above on its own | as above |
| `sync-relay` | Large files arrive when no direct path exists, through Syncthing's public relays (256 MiB of mobile data) | Wi-Fi off, mobile data on; untick **Only on Wi‑Fi**; tap **Synchronise now** |
| `sync-1gib` | One representative 1 GiB video: time and speed on your networks; battery reading | **Synchronise now** |
| `sync-off` | Turning synchronisation off stops it, and the Mac stops receiving and keeps its files | untick **Keep selected files synchronised** |

Relays are run by Syncthing's volunteers. Speed varies and is not guaranteed; if the engines find a direct path, `sync-relay` records that no relay was needed.

## Extended phases (as R0.11)

`storage-all`, `revoke`, `decline`, `interrupted`, `background`, `reboot`, `independent`, `saved` work as in the [R0.11 guide](PHYSICAL_ACCEPTANCE_R011.md). `rehearse` runs the kit's own checks with a simulated phone, including synchronisation (about 3 minutes, no phone). `status`, `export` and `cleanup` as before.

## In the apps (by hand)

**Phone · My Devices → Keep selected files synchronised**

- Off by default. Only folders you already chose for recovery that are on the phone's internal storage can be picked (up to 12).
- **Only on Wi‑Fi** (on by default) and **Only while charging**. Below 20 % battery it waits unless charging.
- It runs only inside the visible notification: when your Mac asks (about every 6 hours, or when you click **Synchronise now** on the Mac) at the phone's next check-in, or when you tap **Synchronise now**. **Stop** ends it at once. Unticking ends a running synchronisation within about 2 seconds.
- Your Mac never changes or deletes anything on the phone. Files you change or delete on the phone stay on the Mac as earlier versions for a year, and in saved copies if they are on.
- Turning ongoing recovery off, or **Remove computer**, also turns synchronisation off (removal also forgets the engine's keys).

**Mac · My Devices → the phone's card → Synchronised files**

- Status in plain words, what is left, speed and time left while receiving, each folder and where it is on this Mac (`~/Android Rescue R07/<phone>/Synced/<folder>`).
- **Synchronise now** asks the phone. If a recovery cannot reach the phone directly, the recovery card shows which folders are already on this Mac and offers **Synchronise now**.
- **Advanced** shows the engine's short identities and connection type, and **Stop receiving from this phone** (files stay).

## Acceptance criteria

- Nothing about synchronisation needs another app, a device ID, a QR code, a Syncthing page or a Terminal command (the kit's adb steps are for testing only).
- Files arrive with matching SHA-256, including nested and empty folders and duplicates; a deletion on the phone stays on the Mac as an earlier version; Stop followed by **Synchronise now** resumes.
- The notification with Stop is visible whenever the engine runs; it ends by itself when done; nothing runs while synchronisation is off.
- Through relays, large files still arrive (any speed); the Mac labels it *through a relay (slower)*.
- Activity on the phone lists turning on, requests and each synchronisation's end and size, without file names.

## Afterwards

`bash accept-r012.sh cleanup` removes the synthetic folders from the phone and the test files from the Mac after you confirm. Synchronised copies stay in `~/Android Rescue R07/<phone>/Synced` until you delete them. To end everything: untick **Keep selected files synchronised**, then **Remove computer** on the phone and **Forget this phone** on the Mac.

## Not covered

Battery over days, Android 15's daily limit for `dataSync` services with long windows, phones with 4 GB RAM or less, SD cards, Wi-Fi roaming during a window, and Google Play distribution (see the [integration-readiness report](INTEGRATION_READINESS_R012.md)).
