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

`tests/test_outbound.py` covers the separation of not-sent and not-confirmed items and the retry selection rules without a browser.

### Terminal tabs

Each Phone Shell and Mac ADB tab has a visible close control in Basic and Power, including inactive, read-only and disconnected tabs. The confirmation names the tab, explains what stops and offers **Cancel** and **Close Tab**. Focus starts on Cancel and Escape cancels. Delete or Backspace on a focused tab opens the same confirmation. Asking does not switch tabs. Closing one tab leaves the other sessions, their drafts and their work running. The controlled check closes an inactive shell, a disconnected shell and the last tab, and reads the session list after each.

## Outstanding physical checks

- [ ] On macOS add files and a folder with the native picker over USB. Send a large nested folder. Compare names, bytes and empty folders on the phone.
- [ ] Unplug the cable during a multi-file send. Confirm the result lists verified and not-sent items and that nothing is written after the unplug.
- [ ] Reconnect the same phone. Confirm **Retry remaining** enables itself, lists only unconfirmed items and finishes without duplicates or replaced files. Connect a different phone and confirm retry is refused.
- [ ] Repeat one interruption over Wi-Fi debugging.
- [ ] Dismiss a result banner, switch pages and confirm it stays hidden until a new outcome.
- [ ] Close an idle tab, a tab with a running command and a disconnected tab in Basic and Power. Confirm other tabs keep running.
- [ ] Review Tools, Activity, results and Install apps at a small window size with Terminal open, in Safari.

## Limitations

- A send has no byte-level resume. Each remaining file starts again.
- On a phone without a SHA-256 command, items are size checked only, including the check of an unconfirmed item.
- A hidden `.rescue-` staging directory can remain when the phone never returns for the retry.
- Activity entries recorded by earlier versions keep only a process status. They are shown as ended with an error and no recorded cause.
- An interrupted installation is never retried automatically. Check Settings → Apps first.
