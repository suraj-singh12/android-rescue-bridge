# Advanced acquisition and Activity

Open **Tools → Advanced acquisition**. Choose a workflow, check the phone, select the data and review the destination. Each collection writes a new subfolder. The active case in Settings applies to reviewed copies. **Edit selection** returns to the draft. Starting consumes the review once. Reconnect or reopen an expired review to check it again.

| Workflow | Controls and evidence |
| --- | --- |
| App installers | Search by package identifier, filter by third-party or system and select individually or select all shown. Android package manager supplies the identifiers. Each returned APK must pass a ZIP check and contain AndroidManifest.xml. Check every split in Activity. |
| App data | Android checks run-as access per app, which can take time on a phone with many apps. Only accessible packages are selectable. A successful TAR contains regular files and has a local hash receipt. Release apps commonly deny access. |
| Android exports | Select call history, SMS, MMS, contact phone numbers or calendar events. Saved rows are plain text. Empty queries, denied access, unavailable providers and failures are listed separately. These exports can contain personal information. |
| Device information | Inspect model, Android version and build values. Save the displayed information as a text report. |
| Android bug report | Review the sensitive content notice. Collect a diagnostic ZIP and wait for Android. Cancel from Activity. A readable report requires a ZIP containing a nonempty bugreport text member. |
| Verification report | Choose an existing case, even with the phone disconnected. Compare recorded files against saved manifests or SQLite receipts. Missing, changed and unreadable files are listed with up to 30 examples per group. Download the result. A source comparison label describes the original acquisition. An absent baseline makes comparison unavailable. |
| Comprehensive acquisition | Each selection includes the whole named category. Shared storage includes the listed readable roots, including removable storage. Apps include the inventory at review. Android exports include all five providers. Select the manifest option to hash the new case. Use individual tools or Files for narrower choices. |
| Screen control | Install scrcpy with Homebrew and reopen the tool. Launch the verified transport and wait for the display initialization message. Stop from Activity. Interaction can change the phone. Versions that omit the texture message may time out after 30 seconds. |

**Tools → Activity** shows status, location, progress and results. A retry requests fresh confirmation and a new output subfolder. **Transfers → Resume copy** retains the original reviewed file list and checks saved receipts. Closing the browser leaves the server running.

**Rescue History** lists saved cases from the output folder, selected case and recorded activities. Choose a case to preview a report, verify files or use the case for future copies. Report previews are limited to 256 KiB. Finder actions require macOS.

**Diagnostics** displays local details. Its export includes capability and status summaries and omits raw ADB output, case paths and device identifiers. Keep case files, diagnostic ZIPs and local logs private.
