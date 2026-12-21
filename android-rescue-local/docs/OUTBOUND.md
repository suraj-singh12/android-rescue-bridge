# Share and Install apps

[Local issue #67](https://github.com/suraj-singh12/android-rescue-bridge/issues/67) follows the [corrective milestone](ACCEPTANCE_63.md). These operations write to the selected Android phone. Check the connected phone and transport before confirming.

## Share

**Share** is a workspace beside **Files** in the main navigation. It sends files and folders from this Mac to the phone and follows **Choose → Review → Send → Done** on one page. **Send to phone** on the connected screen and in **Files** opens it. From Files, the folder being browsed becomes the destination. [Issue #69](https://github.com/suraj-singh12/android-rescue-bridge/issues/69) completed folder selection, interruption handling, retry and the Share workspace. See its [acceptance record](ACCEPTANCE_69.md).

1. **Choose.** Use **Choose files** and **Add folder** as often as needed. Without the native picker, or under **Add by path instead**, add full paths one per line. Each item shows its name, size and file count with a remove control. Open a folder row to see what is inside it. A folder keeps its own name and includes its nested folders, empty folders and hidden files. Symbolic links, special files and missing items are marked and must be removed before review. You can build the selection before a phone is connected. Dragging files into the window is not supported.
2. **Destination.** The default is **Phone storage › Download**. **Change** browses the folders of primary shared storage on the verified phone. The selection is kept. Private app directories under Android, secondary users and removable media are unsupported.
3. **Review.** **Ready to send** shows the phone, the destination, the counts and the total size. **Every item** lists the exact reviewed paths. Names already in use in the destination are counted and marked. They are skipped, never replaced. **Back** returns to the selection with every item intact. Choose **Send** to start.
4. **Send.** The page shows the item being sent or checked and how many are confirmed. You can open Files, Transfers, Activity and Terminal meanwhile. A banner follows the work on other pages and its **View progress** returns to Share. Reloading the window returns to the running send. **Cancel send** stops before the next item.
5. **Done.** **Sent to your phone** states how the items were checked. **Open phone folder** shows the destination in Files and **Share more** starts a new selection. Anything that was not sent is listed first with the reason. The banner close control hides that one outcome. History, results and retry stay available under **Transfers** and **Tools → Activity**.

A phone that disconnects or changes while you choose keeps the selection and discards any review. Review again before sending.

Mac paths, sizes in bytes, SHA-256 values and Android’s own messages are under **View details** in each result. Recovery receipts and case manifests apply to inbound copies only.

A new review records local metadata and SHA-256, phone folder identity and the verified connection generation. Execution streams each reviewed source to a private temporary file and checks its identity and digest again. Keep enough Mac space for the largest file or current APK set. The worker uploads to a unique staging directory, compares size and available SHA-256, uses Android’s no-clobber move and checks the final path again. Size alone cannot prove matching content. Avoid concurrent edits on the phone. The Android filesystem controls rename behavior.

### Item states

| State | Meaning |
| --- | --- |
| Verified | Size and SHA-256 matched on the phone. |
| Size checked | The size matched. This phone cannot report SHA-256. |
| Created | An empty folder was created. |
| Not sent | Nothing for this item was published to the phone folder. |
| Not confirmed | The final step may or may not have completed. Retry checks the phone before sending anything. |
| Name in use | A different item already has this name. It was not replaced. |
| Failed | Android refused or the reviewed source changed. |

### Interruption and retry

After an item fails, the worker asks the pinned transport for its state. An error message alone, including an ADB end-of-file, is treated as a failure of that item and the remaining items continue. Only a transport that no longer answers is a disconnection. The worker then stops, issues no further writes and records which items are verified, not confirmed and not sent. **Cancel** and Ctrl-C stop the current operation in the same way.

Reconnect the same phone. Once it is verified again, **Retry remaining** becomes available in Share, in **Transfers** and in **Activity** without reopening anything. It opens **Ready to send the rest** in Share. A different phone, a changed build or an older approval is refused. Retry always opens a fresh review and needs a new confirmation. Nothing is replayed automatically.

- Only reviewed items that are not confirmed are listed. Confirmed items are kept and never sent again. Their rows stay in the new result.
- Files added to a selected folder after the first review are never included. A source that changed or disappeared is left out and reported. Start a new send for it.
- The phone folder must still be the same folder.
- An item that was not confirmed is checked on the phone first. A matching file is accepted without another write. A different file is reported as a name in use and is not replaced.
- Each remaining file starts from the beginning. No byte offset is resumed.
- Staging directories recorded by the interrupted attempt are removed before sending. If the phone never returns, a hidden `.rescue-` directory may remain in the phone folder.

## Install apps

Choose **Tools → Install apps**. Select one or more trusted standalone APKs. For a single split application select the base and all of its exported splits together and enable the split option. Review the package ID, version code and every input, then choose **Install apps**. Honor any Android prompts. Package files must have a readable Android binary manifest. Archive bundles such as XAPK and APKS are unsupported.

The worker checks for existing or retained packages, requests a new-only install and checks Package Manager paths, version and split names after success. No update, downgrade, data clearing, uninstall or permission grant is offered. Android verifies signatures, required splits, architecture and policy. An interrupted installation may have completed on Android. Inspect Settings → Apps before retrying. An unconfirmed result or an unsupported Package Manager command cannot establish success.

## Mac ADB

In Basic Terminal or Power choose **New tab → Mac ADB**. Every tab has its own close control, described in the [acceptance record](ACCEPTANCE_69.md#terminal-tabs). Try these commands with your own absolute paths.

```text
push "/Users/me/Trip photos" "/sdcard/Download/"
push "/Users/me/Notes.txt" "/sdcard/Documents/"
install "/Users/me/Downloads/example.apk"
install-multiple "/Users/me/base.apk" "/Users/me/split_config.en.apk"
```

Type **yes** or **y** after checking the exact inline review. Enter or **no** declines. Outbound approvals expire after five minutes. Only the current tab can confirm or interrupt its request. Phone Shell runs on Android and cannot resolve Mac paths. Use the graphical workflow for selections too long for the transcript.
