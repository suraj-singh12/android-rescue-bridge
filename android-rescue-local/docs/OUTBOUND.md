# Send to phone and Install apps

[Local issue #67](https://github.com/suraj-singh12/android-rescue-bridge/issues/67) follows the [corrective milestone](ACCEPTANCE_63.md). These operations write to the selected Android phone. Check the connected phone and transport before confirming.

## Send to phone

1. Choose **Send to phone** on the connected screen or in **Files**. Add files or folders with the Mac picker or enter absolute paths, one per line. Selecting a folder includes its children, including hidden files. Use regular files and folders without symbolic links or control characters.
2. Select an existing folder with **Browse phone**, or enter its full path. Files starts in the current folder. Choose primary shared storage outside Android, such as `/sdcard/Download`. Secondary users, removable media and private app directories are unsupported.
3. Review the names, total bytes and every destination. Use the header chevron to edit. Choose **Send to phone** to start. Files are checked individually for conflicts before upload. A conflict leaves the original in place.
4. Follow progress by completed items. Open the phone folder from the result while still connected. **Transfers** links to **Activity** for sends and installations. Recovery receipts and case manifests apply to inbound copies only.

A new review records local metadata and SHA-256, phone folder identity and the verified connection generation. Execution streams each reviewed source to a private temporary file and checks its identity and digest again. Keep enough Mac space for the largest file or current APK set. The worker uploads to a unique staging directory, compares size and available SHA-256, uses Android’s no-clobber move and checks the final path again. Size alone cannot prove matching content. Avoid concurrent edits on the phone. The Android filesystem controls rename behavior. An interruption may leave a hidden .rescue- directory if Android cannot be reached for cleanup.

**Cancel** or Ctrl-C stops the current operation. Reconnect the original phone and use **Activity → Retry** to review unconfirmed items. Each file starts from the beginning. Previously confirmed items are excluded. If a final file appeared just before disconnect, inspect it before selecting a new destination. For changed sources, moved folders or changed phone builds, make a new selection.

## Install apps

Choose **Tools → Install apps**. Select one or more trusted standalone APKs. For a single split application select the base and all of its exported splits together and enable the split option. Review the package ID, version code and every input, then choose **Install apps**. Honor any Android prompts. Package files must have a readable Android binary manifest. Archive bundles such as XAPK and APKS are unsupported.

The worker checks for existing or retained packages, requests a new-only install and checks Package Manager paths, version and split names after success. No update, downgrade, data clearing, uninstall or permission grant is offered. Android verifies signatures, required splits, architecture and policy. An interrupted installation may have completed on Android. Inspect Settings → Apps before retrying. An unconfirmed result or an unsupported Package Manager command cannot establish success.

## Mac ADB

In Basic Terminal or Power choose **New tab → Mac ADB**. Try these commands with your own absolute paths.

```text
push "/Users/me/Trip photos" "/sdcard/Download/"
push "/Users/me/Notes.txt" "/sdcard/Documents/"
install "/Users/me/Downloads/example.apk"
install-multiple "/Users/me/base.apk" "/Users/me/split_config.en.apk"
```

Type **yes** or **y** after checking the exact inline review. Enter or **no** declines. Outbound approvals expire after five minutes. Only the current tab can confirm or interrupt its request. Phone Shell runs on Android and cannot resolve Mac paths. Use the graphical workflow for selections too long for the transcript.
