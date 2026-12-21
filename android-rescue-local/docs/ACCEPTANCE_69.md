# Send recovery and dialog acceptance

[Issue #69](https://github.com/suraj-singh12/android-rescue-bridge/issues/69) · [Operator guide](OUTBOUND.md) · [Test commands](TESTING.md) · [Previous outbound record](ACCEPTANCE_67.md)

The implementation PR records the exact candidate and CI run. The branch point is dev at 65fd0d0bd2a30b24ba7ed84386846112f3a02a98.

## Evidence class

Every result below is controlled evidence. Chromium drives the real loopback routes, scheduler and outbound worker against the host-backed ADB simulator. Files are read back from the simulated phone folder on the host filesystem. Disconnections are simulated by removing the transport from the simulator. None of this is physical-device or emulator evidence. The native macOS picker, Finder, Safari and Android transport behavior remain [physical checks](#outstanding-physical-checks).

## Controlled checks

`scripts/check_send_recovery.cjs` runs as part of the standard browser command.

| Area | Controlled check |
| --- | --- |
| Folder workflow | Combine a folder and a file, reject a duplicate pick, remove and re-add a pick, browse to the phone folder, review, go Back with both picks intact, then send. Read back nested folders, an empty folder, a hidden file, a Unicode name and a long name from the simulated phone. |
| Result | Five of five confirmed. Mac paths and SHA-256 are absent from the summary and present under Details. |
| Verified loss | The simulator drops the transport during the second of three pushes. Exactly two pushes are issued. The first item stays verified, the others are not sent, and the summary contains no ADB text or temporary Mac path. |
| Same-phone retry | Retry is refused for the old generation and disabled until the phone is verified again. It then enables itself. A file added to the folder afterwards is not listed. Two pushes are issued, three files match byte for byte and no staging directory remains. The interrupted attempt is not offered again. |
| Unconfirmed final write | The transport drops after the no-clobber move. Retry confirms the existing file without another push. With different bytes at that name the retry reports a name in use and leaves those bytes untouched. |
| Error without loss | An ADB end-of-file while the phone still answers fails those items only, keeps the raw text under Details and leaves retry available. A source changed afterwards is left out of the retry and reported. |
| Result banner | The close control sits beside View result. Dismissal survives navigation, polling and reload, and leaves Transfers history intact. Later outcomes appear again. |
| Terminal tabs | See below. |
| Dialogs | Every captured dialog keeps a viewport margin, has no horizontal overflow and has one scrolling region. Result actions clear the following divider by 12 to 18 px. Activity is at most 80% of the window height at 1280×800, 800×800 and 660×600. |

### Share workspace

The owner review replaced the Send to phone dialog with **Share**, a page beside Files. `scripts/check_send_recovery.cjs` now drives the journey above through Share, and `scripts/check_share.cjs` adds the checks below. Share reuses the reviewed scope, scheduler, worker and retry rules without change.

| Area | Controlled check |
| --- | --- |
| Navigation | Rescue, Files, Share, Transfers in that order. Send to phone on the connected screen and in Files opens Share. No dialog opens. |
| No phone and approval pending | The selection can be built and is kept. Review and Change are disabled with the reason. The page follows disconnection, pending USB approval and reconnection. |
| Selection | Mixed files and folders, nested and empty folders, hidden, Unicode and spaced names. Folder contents expand on demand. A symbolic link and a missing file are marked and block review until removed. Remove and Clear all. No drag-and-drop affordance is shown. Where the Mac offers the native chooser, its buttons add the returned paths once. The chooser response is stubbed. |
| Destination | Browse from Phone storage into DCIM › Camera and back to Download with the selection intact. Android is not offered. Reviews for `/data`, `/sdcard/Android/data` and a parent traversal are refused by the server. |
| Names in use | The review counts and marks one occupied name. After sending, four items are verified, the occupied file keeps its bytes and the result reads Sent with issues. |
| Result actions | Open phone folder shows the destination in Files. Share more returns to an empty selection. |
| Large folder | A 1,500-file folder is summarised. Its expanded contents and the review stay bounded. |
| Active send | A double click starts one operation. Progress names the current item. Files, Transfers and Terminal are opened during the send, the banner follows it, and a reload returns to it. One operation exists afterwards and four files match byte for byte. |
| Cancel | Cancel send stops before the next item. The confirmed count matches the files in the phone folder. |
| Layout | Every Share screenshot has no horizontal overflow, no nested scrolling and no clipped action at the four sizes. |
| Narrow rows | At 680 px and below a row stacks its details under the name. Every selection, folder-content, review and retry-review row is measured at each size. A name that wraps while it holds under half of its row fails. So does an icon, detail line or Remove control out of position. Long Russian and Japanese names are checked in the selection, an open folder and a review with names in use. At 800×800 and 660×600 this is repeated with Terminal docked, where **Send** must stay clickable above the dock. |

`tests/test_outbound.py` covers the bounded selection listing and the destination name check. It also covers the separation of not-sent and not-confirmed items and the retry selection rules without a browser.

### Review corrections

- **Collapsed names at 660×600.** In the first Share candidate the narrow layout fixed the name's row but not its column, so the browser placed it in the 28 px control column and names wrapped a character at a time. The existing checks measured overflow only and passed. Each part of a row now has an explicit position, and the Narrow rows check above fails on the earlier stylesheet.
- **Retry pressed straight after reconnection.** The final regression run failed once here. **Retry remaining** enables from the operation as soon as the server has verified the returned phone, which can be before the page's own connection poll has seen it. When that poll arrived, the page discarded the retry review as if the phone had changed, and the press appeared to do nothing. Share now discards a review only when it belongs to a different connection than the current one. The server's own check of identity and connection at retry and at start is unchanged. The recovery check holds the page's connection poll back to force this order and fails on the earlier script.
- **Terminal Ctrl-C test.** `test_ctrl_c_interrupts_only_current_shell_command` failed intermittently on one development machine, including once in a unit run with nothing else running. The cause is test timing in the shell, not Terminal. Between taking the terminal and running the command, a `/bin/sh` child still has the shell's own handling of Ctrl-C, so an interrupt that lands in that interval does not stop the command. A probe using only `/bin/sh` in a PTY, with no application code, lost 38 of 40 interrupts sent the instant the child owned the terminal and none of 40 sent 20 ms later. The test's fixed 0.2 s pause, and an intermediate version that waited only for terminal ownership, could both land in that interval. The test now waits for output printed by the command itself, then requires the shell to regain the terminal after Ctrl-C, and prints the session output if it fails. In every run the second shell was unaffected. No isolation defect was found and Terminal code is unchanged.

### Terminal tabs

Each Phone Shell and Mac ADB tab has a visible close control in Basic and Power, including inactive, read-only and disconnected tabs. The confirmation names the tab, explains what stops and offers **Cancel** and **Close Tab**. Focus starts on Cancel and Escape cancels. Delete or Backspace on a focused tab opens the same confirmation. Asking does not switch tabs. Closing one tab leaves the other sessions, their drafts and their work running. The controlled check closes an inactive shell, a disconnected shell and the last tab, and reads the session list after each.

## Outstanding physical checks

- [ ] On macOS open **Share**, add files and a folder with the native picker over USB. Send a large nested folder. Compare names, bytes and empty folders on the phone.
- [ ] Unplug the cable during a multi-file send. Confirm the result lists verified and not-sent items and that nothing is written after the unplug.
- [ ] Reconnect the same phone. Confirm **Retry remaining** enables itself in Share, lists only unconfirmed items and finishes without duplicates or replaced files. Connect a different phone and confirm retry is refused.
- [ ] Repeat one interruption over Wi-Fi debugging.
- [ ] Dismiss a result banner, switch pages and confirm it stays hidden until a new outcome.
- [ ] Close an idle tab, a tab with a running command and a disconnected tab in Basic and Power. Confirm other tabs keep running.
- [ ] Start a send in Share, open Files, Transfers and Terminal, reload the window and confirm one send continues.
- [ ] Review Share, Tools, Activity, results and Install apps at a small window size with Terminal open, in Safari.

## Limitations

- A send has no byte-level resume. Each remaining file starts again.
- On a phone without a SHA-256 command, items are size checked only, including the check of an unconfirmed item.
- A hidden `.rescue-` staging directory can remain when the phone never returns for the retry.
- Activity entries recorded by earlier versions keep only a process status. They are shown as ended with an error and no recorded cause.
- An interrupted installation is never retried automatically. Check Settings → Apps first.
