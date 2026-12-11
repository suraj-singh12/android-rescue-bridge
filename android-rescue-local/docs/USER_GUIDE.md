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

After a cable or wireless interruption, wait for automatic verification of the selected phone. Refresh remains available if discovery needs another attempt. A disconnected Phone Shell keeps its output read-only. Choose **New shell** after verification to type again.

Open **Connection** and inspect discovery state.

- If several devices appear, select the intended endpoint explicitly.
- A device row by itself is not treated as connected. Android Rescue verifies the selected endpoint with an ordinary shell round trip.
- Confirm the displayed model/serial/fingerprint matches the intended device before starting sensitive work.
- USB and already reachable wireless ADB endpoints use the same verified connection model. Wireless pairing and connection ports are separate; enter each exactly as Android displays it.
- If the transport disconnects, reconnect the same device deliberately. The product must not silently substitute another device.

## 2. Rescue setup and case selection

Open **Rescue** before acquisition or sensitive advanced exports.

1. Tick the authorization acknowledgement only when it is true.
2. Choose an existing case or create a new case. A case is the unit of output, SQLite resume state, reports and verification records.
3. Prefer narrow scoped work first when the device is unstable: targeted fetch or selective categories before broad acquisition.

**Quick Rescue** reviews selected categories before starting a copy. Categories include photos, videos, audio, documents, downloads, app media and backups/archives.

**Advanced acquisition** retains the comprehensive workflow. The operator chooses optional APKs, run-as app data, provider exports, bugreport and local hash manifest generation.

## 3. Storage browsing

Open **Storage** for shallow, lazy browsing of readable device storage.

- Breadcrumbs show the current location. Parent navigation is confined to the storage root.
- Rows can be filtered and sorted by name, type, size or modified time when metadata is available.
- Very large directories are capped in the browser so the interface remains usable. Use Scan & Search for deeper discovery.
- Select specific files or folders and choose **Review selected**. To paste an exact path, use the path field and choose **Review this path**.
- A row error means that entry's metadata or accessibility could not be established; it is not silently treated as a successful copy.

Directory metadata is gathered with ordinary shell commands and batched where supported. Android filesystem permissions still decide what is visible.

## 4. Scan & Search

Open **Scan & Search** for recursive discovery.

1. Choose or confirm the source path.
2. Start a scan. Results stream incrementally rather than waiting for the entire scan.
3. Filter rows in the browser and select exact paths for targeted fetch.
4. Cancellation is explicit: a cancelled scan is partial and must not be represented as complete.
5. The browser caps displayed rows even when a larger scan has been indexed; use filtering/search rather than scrolling an unbounded catalog.

Scans discover ADB-readable paths only. Permission denial, disappearing storage and device disconnection can produce partial results.

## 5. Operations

Open **Operations** to monitor independent work.

- Operations can run concurrently within the configured worker bound.
- Pause/resume is available only where the operation type supports it. Cancellation terminates the selected operation's process group, not unrelated jobs or terminals.
- Use **Resume copy** in Transfers after an interrupted reviewed copy. Advanced worker operations retain their existing retry control in Operations.
- Output is bounded in the UI; consult reports/logs for complete evidence.
- Closing the workspace browser does not by itself prove a subprocess stopped. Use operation state and process cleanup evidence.

## 6. Terminal

Open **Terminal** for persistent independent PTY-backed device shells.

- Multiple terminal sessions are independent; closing one does not close another.
- Click the terminal and type directly, or use the command-history field and **Run command**.
- Ctrl-C interrupts only the current foreground command in that shell; it does not cancel transfers or other terminals.
- The pane is vertically resizable. Resize events are sent to the PTY where supported.
- Search filters the visible scrollback. Export output when evidence is needed.
- Split view can dock a second shell preview beside the active terminal.
- Commands are operator-initiated. Previously entered commands are not automatically replayed after reconnection.

The terminal is an operator shell surface, not a promise of full xterm compatibility. Android shell permissions still apply.

## 7. Rescue History

Open **Rescue History** to inspect previous cases.

The table shows case path, device association, operation type, status, failure count, pending count and verification summary. Source verification counts are shown separately because local hashing and source-side comparison are different evidence classes.

Use **Open** to reveal output and **Resume** only for eligible incomplete work against the correct verified device. Device/build identity protects against accidentally resuming into the wrong case. Do not use force-resume except as a deliberate owner-approved exception.

## 8. Advanced operations

Open **Advanced** for bounded Android-permitted operations:

- APK/split APK export;
- run-as app data only where Android permits it;
- provider exports (permission-dependent and sensitive);
- device/package/user/settings metadata;
- bugreport;
- local hash manifest;
- optional scrcpy screen control.

These operations do not bypass Android permissions. Inaccessible providers or apps are explicit failures or unavailable results, not hidden omissions. scrcpy interaction can change device state.

## 9. Diagnostics

Open **Diagnostics** for connection and operation troubleshooting.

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

## Review and recover a copy

Choose Quick Rescue categories or an exact Storage or Scan selection. Review the phone, expanded files, Mac destination and any exclusions. Confirm permission and choose **Start copy**. The Transfers view shows the committed file outcomes and every attempt.

After reconnecting the original verified phone, choose **Resume copy** on the interrupted transfer. The workspace checks saved copies and starts any incomplete file from the beginning. Choose a new review to change the selection or destination. **Unpause process** in Operations is for an already paused process.

To pull one exact file to an existing Mac folder, open **Mac ADB** and authorize a tab for the connected phone. Enter a literal command such as `pull "/sdcard/DCIM/Camera/Photo.jpg" "~/Downloads/Rescue/"`, then review and approve it. The result appears in Transfers. Ctrl+C in the command field affects only that tab's active copy. See [transfer integrity and recovery](TRANSFER_INTEGRITY.md).
