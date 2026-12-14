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

![Quick Rescue category choices in Android Rescue Local.](images/quick-rescue.webp)

*Quick Rescue category choices in v3.0.0, using synthetic device data.*

Basic has **Rescue**, **Files** and **Transfers**. Switch to **Power** in the same header for a full-window Terminal. Switching layouts and opening or hiding the drawer preserve Basic navigation and drafts, the current transfer, live terminal tabs and unsubmitted input.

In **Rescue → Quick Rescue**, choose categories and select **Discover files**. Audio includes music and recordings. Downloads includes every file type in the supported download folders. App media includes every file type in Android/media and the supported shared app folders. The live scan shows the location, entries checked, matches and known bytes. Use **Cancel discovery** to stop it.

Open a matching folder to see its files and matching subfolders. A folder’s count and size cover unique matching descendants, with unknown sizes shown separately. Use the breadcrumb or Up button to move between folders. **Select files on this page** applies to visible file rows on a paged list. A folder checkbox or **Select matches in this folder** includes the discovered matches inside that folder and its subfolders. The **Select All** switch beside **Review selection** includes the entire catalog for the categories you just discovered. It shows a mixed position when some files are selected. Switching it off clears those matches across folders. Filtering only changes the list you see. **View selected** shows your accumulated files and lets you remove any file. Your selection follows you across Basic, Power and the drawer.

Choose **Review selection** for detailed checks on your picks. Open the exact file list and check the destination and exclusions. If discovery or review was incomplete, acknowledge the coverage notice to copy the listed files. Choose **Start copy** to approve the reviewed list and destination. Changing the selection or destination requires a new review. Discover again after a phone change, expired catalog or source changes. Changing categories or discovering again clears the old selection.

Use **Browse files** when you already know the path. **Tools → Rescue History** lets you choose an existing case, and **Settings** controls the default output. The review can choose a separate destination for that draft.

## 3. Files and search

- Navigate shared storage using folder names, breadcrumbs, Back and Up. Use **Go to path** to open a literal folder or review a pasted file or folder.
- Filter the current folder, or choose **Search subfolders** for a scoped, cancellable search. Partial results are marked as partial. Search card entries are checked for readability during review.
- Click a row or use its checkbox. Use Command-click to toggle an item and Shift-click to select a range. With keyboard focus on a checkbox, use Space or Shift plus Up/Down.
- **Select All** applies to the current displayed rows. Switching it off clears explicit selections in that list and keeps picks from other folders. Known unreadable rows are disabled. Folder descendants and aliases are deduplicated by the server at review.
- **View selected** opens the checked files and folders in the same window. Filter or sort them, uncheck an item to remove it, or choose **Copy path** to paste its exact phone path into Mac ADB. Return to the folder or search results to add more.
- **Review selection** includes all remaining picks across folders, even those hidden by a filter. **Clear** removes all picks.

## 4. Transfers

Use **Transfers** to see what saved, failed, remains pending or was excluded. Open a file row in **Transfer report** for exact paths, a local SHA-256 receipt and the phone comparison status. **Attempt history** includes copy and reuse totals and recorded evidence from past attempts. **Open in Finder** reveals the registered output. After the original phone is verified again, **Resume copy** checks saved receipts and restarts incomplete files from the beginning.

## 5. Operations

Open **Tools → Operations** to monitor independent work.

- Operations can run concurrently within the configured worker bound.
- Pause/resume is available only where the operation type supports it. Cancellation terminates the selected operation's process group, not unrelated jobs or terminals.
- Use **Resume copy** in Transfers after an interrupted reviewed copy. Advanced worker operations retain their existing retry control in Operations.
- Output is bounded in the UI; consult reports/logs for complete evidence.
- Closing the workspace browser does not by itself prove a subprocess stopped. Use operation state and process cleanup evidence.

## 6. Terminal

![The Power workspace shows an active Phone Shell and the result of listing the synthetic Documents folder.](images/phone-shell.webp)

*Phone Shell in Power mode, connected to the synthetic ADB fixture.*

Choose **Terminal** on any Basic view to open the drawer. Drag its handle up or down, or press Up/Down while the handle has focus. Power uses the same tabs in a full-window terminal.

- Choose **New tab → Phone Shell** after verifying the phone. Type at the Android prompt. Use arrows, Backspace, Delete, Up/Down history and Tab completion as supported by the shell. Typed text stays in the active shell across Basic and Power.
- Ctrl+C affects the focused tab’s foreground command. Command+C copies selection and Command+V pastes. F6 or Shift+Tab moves focus to the tabs. **Terminal options** opens a menu with search, a second-transcript preview, recorded input history clearing and output export. Use arrows to move through the menu and Escape to return to its button. Android’s own shell history stays on the phone when you clear the app’s recorded input history.
- An ended or disconnected tab retains a read-only transcript. Disconnect clears pending input. Open a new tab after reconnecting and verifying the phone.
- Choose **New tab → Mac ADB** and type `yes` to authorize the tab. Try `pull "/sdcard/DCIM/Camera/Photo.jpg" "~/Downloads/Rescue/"` with an existing destination directory. The tab shows the exact source, size and destination filename. At **Proceed with copy? [y/N]**, type `y` or `yes` to copy, or press Enter or type `no` to cancel. Use `help` for the syntax and `exit` to end the session. Ctrl+C stops checking, cancels pending approval or interrupts that tab’s copy. The tab shows the saved path and the available integrity evidence, and the result is recorded in Transfers.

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
