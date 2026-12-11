# Operator guide

This guide describes the browser workspace. For installation see `INSTALLATION.md`; for exact trust boundaries see `SECURITY.md`; for output interpretation see `TRANSFER_INTEGRITY.md` and `SOURCE_VERIFICATION.md`.

## Before you start

1. Install `adb` and optionally `scrcpy`.
2. Enable developer options and USB or wireless debugging on the device.
3. Connect only a device you own or are explicitly authorized to access.
4. Approve Android's authorization prompt on the device. The product cannot and must not bypass it.
5. Start the workspace with `./android-rescue.command`. Use the browser page opened by the launcher; it contains the per-launch token.

The workspace is local-only. The token protects the loopback control API during that launch. Closing a browser tab does not necessarily stop an already running worker; use **Operations** for authoritative state.

## 1. Connection

After a cable or wireless interruption, wait for automatic verification of the selected phone. Refresh remains available if discovery needs another attempt. A disconnected Phone Shell keeps its output read-only. Choose **New tab → Phone Shell** after verification to type again.

Open **Rescue** in Basic and inspect discovery state.

- If several devices appear, select the intended endpoint explicitly.
- A device row by itself is not treated as connected. Android Rescue verifies the selected endpoint with an ordinary shell round trip.
- Confirm the displayed model/serial/fingerprint matches the intended device before starting sensitive work.
- USB and already reachable wireless ADB endpoints use the same verified connection model. Wireless pairing and connection ports are separate; enter each exactly as Android displays it.
- If the transport disconnects, reconnect the same device deliberately. The product must not silently substitute another device.

## 2. Basic workspace

Basic has **Rescue**, **Files** and **Transfers**. Switch to **Power** in the same header for a full-window Terminal. Switching layouts and opening or hiding the drawer preserve Basic navigation and drafts, the current transfer, live terminal tabs and unsubmitted input.

In **Rescue**, choose **Quick Rescue** to select categories or **Browse files** for exact paths. Watch the review scan report the last checked location, entries examined, matches and known bytes. Use **Cancel scan** to stop device enumeration. You can switch views while the scan runs and return through **View review**. Open the exact file list, page through large results, and check the destination and known exclusions. If folders could only be checked partially, also acknowledge that unknown files may remain. Acknowledge permission to enable **Start copy**. Changing the selection or the draft destination requires renewed acknowledgement. Use **Tools → Rescue History** to choose an existing case or **Settings** for the default output. The review can choose a separate destination for just that phone’s draft.

## 3. Files and search

- Navigate shared storage using folder names, breadcrumbs, Back and Up. Use **Go to path** to open a literal folder or review a pasted file or folder.
- Filter the current folder, or choose **Search subfolders** for a scoped, cancellable search. Partial results are marked as partial. Search card entries are checked for readability during review.
- Click a row or use its checkbox. Use Command-click to toggle an item and Shift-click to select a range. With keyboard focus on a checkbox, use Space or Shift plus Up/Down.
- **Select all** applies to the current displayed rows. Switching it off clears explicit selections in that list and keeps picks from other folders. Known unreadable rows are disabled. Folder descendants and aliases are deduplicated by the server at review.

## 4. Transfers

Use **Transfers** to revisit saved files, failures and attempt history. The job view shows unique files saved, copied and reused this attempt, and exclusions. Reports distinguish checking saved copies locally from comparing their bytes with the phone. Choose **Open in Finder** to reveal the registered output. After a verified return of the same phone, **Resume copy** checks saved receipts and restarts incomplete files from the beginning.

## 5. Operations

Open **Tools → Operations** to monitor independent work.

- Operations can run concurrently within the configured worker bound.
- Pause/resume is available only where the operation type supports it. Cancellation terminates the selected operation's process group, not unrelated jobs or terminals.
- Use **Resume copy** in Transfers after an interrupted reviewed copy. Advanced worker operations retain their existing retry control in Operations.
- Output is bounded in the UI; consult reports/logs for complete evidence.
- Closing the workspace browser does not by itself prove a subprocess stopped. Use operation state and process cleanup evidence.

## 6. Terminal

Choose **Terminal** on any Basic view to open the drawer. Drag its handle up or down, or press Up/Down while the handle has focus. Power uses the same tabs in a full-window terminal.

- Choose **New tab → Phone Shell** after verifying the phone. Type at the Android prompt. Use arrows, Backspace, Delete, Up/Down history and Tab completion as supported by the shell. Typed text stays in the active shell across Basic and Power.
- Ctrl+C affects the focused tab’s foreground command. Command+C copies selection and Command+V pastes. F6 or Shift+Tab moves focus to the tabs. Terminal options provide a text search, a second-transcript preview, recorded history clearing and output export. Remove ended tabs when you no longer need the retained text.
- An ended or disconnected tab retains a read-only transcript. Disconnect clears pending input. Open a new tab after reconnecting and verifying the phone.
- Choose **New tab → Mac ADB** for an exact-file pull, then authorize the tab. Enter `pull "/sdcard/DCIM/Camera/Photo.jpg" "~/Downloads/Rescue/"` with an existing destination directory. Review and approve the copy inside Terminal. Mac ADB also accepts `help` and `exit`. Its Ctrl+C targets the tab’s transfer, and its saved path and receipt are recorded in Transfers.

Android permissions apply to Phone Shell. Mac ADB uses the [reviewed transfer contract](TRANSFER_INTEGRITY.md).

## 7. Rescue History

Open **Tools → Rescue History** to inspect previous cases.

The table shows case path, device association, operation type, status, failure count, pending count and verification summary. Source verification counts are shown separately because local hashing and source-side comparison are different evidence classes.

Use **Open in Finder** to reveal a case or **Use this case** to choose it for future work. The workspace checks case identity before reviewed copies. Existing compatibility CLI case options remain available.

## 8. Advanced operations

Open **Tools → Advanced acquisition** for bounded Android-permitted operations:

- APK/split APK export;
- run-as app data only where Android permits it;
- provider exports (permission-dependent and sensitive);
- device/package/user/settings metadata;
- bugreport;
- local hash manifest;
- optional scrcpy screen control.

These operations do not bypass Android permissions. Inaccessible providers or apps are explicit failures or unavailable results, not hidden omissions. scrcpy interaction can change device state.

## 9. Diagnostics

Open **Tools → Diagnostics** for connection and operation troubleshooting.

- Refresh for current operator-readable state.
- Export the redacted copy when sharing logs.
- Review it before sharing anyway: Android inventory and paths can still be sensitive.

## 10. Interruption, retry and resume

If an operation is interrupted or fails:

1. Read the failure reason in Operations and reports.
2. Correct the cause: reconnect/authorize the device, free disk space, narrow the selection or resolve a permission issue.
3. Resume the reviewed copy in Transfers or retry an eligible advanced operation in Operations.
4. Android Rescue skips only files whose local size and SHA-256 match the recorded integrity state. Missing, modified, corrupt or unverified files are copied again.
5. Treat `verification-failed` files as untrusted until recopied and verified.

Resume is file-level, not byte-offset continuation. Source files may have changed on a live device; consult the source-verification status for the bounded comparison actually performed.

## 11. Reading output and reports

A case contains storage/apps/providers/metadata/bugreport/manifests/reports/logs and `.state/rescue.sqlite3` as applicable. Important reports include:

- `manifests/remote_to_local.csv` — exact source-to-destination mapping;
- `manifests/SHA256SUMS.txt` — local SHA-256 manifest when enabled;
- `reports/failures.csv` — incomplete, denied and failed items;
- `reports/SUMMARY.txt` — acquisition status and counts;
- `reports/source-verification.csv` — bounded source-side comparison rows when available.

Completion never means every possible phone byte was recovered. Check pending/error rows and open critical rescued files independently before retiring the source device.

## 12. If something goes wrong

Use `TROUBLESHOOTING.md` for concrete recovery steps. Do not repeatedly start broad jobs against a failing device; reduce scope, preserve what is already copied and diagnose the connection first.
