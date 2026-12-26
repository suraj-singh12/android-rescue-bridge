# Physical acceptance — R0.5 (gate G1)

**Status: pending.** Nothing here has run on a phone or a Mac yet. See the R0.5 [handoff](../docs/HANDOFF_R05.md) for host evidence.

One script on the Mac runs the whole check. You answer a few yes/no questions about what the phone shows. It takes about 45 minutes, mostly waiting. Everything stays on your Wi-Fi: nothing is deployed, no account is created and nothing costs money. Only synthetic files are used.

Use the private R0.5 Mac kit whose digest appears in [provenance](PROVENANCE.md). The [script in source](../acceptance/accept-mac.sh) alone lacks the two binaries and kit manifest.

## Needs

- **Phone:** an Android 12 or newer phone with **USB debugging** allowed for this Mac. This is the same setup Android Rescue Local uses.
- **Mac:** an Apple-silicon Mac on **the same Wi-Fi** as the phone. Guest networks that isolate devices do not work. The Mac needs:
  - `adb` (Android Platform-Tools), as for Android Rescue Local;
  - **Node.js 20 or newer** (free, from nodejs.org). It runs the local relay.
- **Internet**, once, for `npm ci` (about 1–2 minutes the first time). Nothing else is downloaded.
- **About 2 GB** free on the Mac and **600 MB** free on the phone.
- A way to send a line of text from the phone to the Mac, for example email to yourself or any messaging app.

Use a test phone with no existing ARR-Test folder. The script writes synthetic files there. A previous debug build may have a different test signature. If Android reports INSTALL_FAILED_UPDATE_INCOMPATIBLE, uninstall only the previous debug Companion before retrying.

## Visual checks

Try light and dark mode, large type, TalkBack and rotation. Check that folder removal is spoken by name, the timer and Stop remain reachable, and the keyboard leaves Done accessible. Before the scripted run try denying notification permission and returning from Settings. During approval make sure Allow stays disabled until confirmation. Record device, Android version and any clipping or confusing wording. Never include real invites or keys in screenshots.

## Run

1. Extract the delivery ZIP. Open Terminal in the `acceptance` folder.
2. Connect the phone by USB, unlock it and allow USB debugging if asked.
3. Run:

   ```bash
   ./accept-mac.sh
   ```

4. Follow the prompts. The script performs the following checks and setup.
   - checks the delivery checksums;
   - installs the TEST app `arr-companion-0.5.0-proto-debug.apk` over USB;
   - copies 22 synthetic files, including a 512 MiB one, to `/sdcard/ARR-Test`;
   - starts a relay on the Mac for your Wi-Fi only;
   - prints the **relay URL** to type into the app.

   In Rescue Companion tap the sliders at top right (**Connection settings**), enter that URL, then tap **Done**. Tap **Add folder**, select only **ARR-Test**, allow access, choose **15 min** and tap **Start sharing**. Allow notifications. The timer includes the wait for approval. On each new request compare every digit with the Mac before checking the box and tapping **Allow**. Deny any mismatch. After Stop, tap **Review folders** to reuse the selection.

   Each session needs a new invite. Tap **Share invite** or **Copy invite**, send it to the Mac and copy it there. The script reads it from the clipboard.
5. At the end, let the script uninstall the TEST app. It writes `~/arr-r05-acceptance/results.md` and an evidence ZIP that contains no invite, key or token.

If macOS asks whether `node` or `workerd` may accept incoming connections on your trusted test network, click **Allow**. Without it the phone cannot reach the relay.

## What is checked

| # | Check | How it passes |
|---|---|---|
| A1 | Start sharing | A notification with a countdown and Stop appears. There is no storage or photo permission request. You answer. |
| A2 | Approval | The phone shows the same 6-digit code that the Mac prints in a box. Allow stays disabled until you tick the box. You answer. |
| A3 | Recovery | 23 files, including 512 MiB, are verified by SHA-256 against the phone. A file that already exists on the Mac is unchanged, and the duplicate is saved as `name (1)`. Checked by the script. |
| A9 | Second computer | A new key using the same invite is refused, and the phone shows no second request. The script checks the refusal and you answer about the phone. |
| A7 | Stop during a transfer (relay path) | When the script says NOW, tap Stop sharing. The Mac reports `revoked`, no partial file is published and the notification disappears. Checked by the script and you. |
| A6 | Screen off | The Mac stays connected for 5 minutes with the screen off, then copies 512 MiB. Checked by the script. |
| A5-LAN | Wi-Fi off and on during a transfer | The transfer resumes and verifies. The script records reconnect times. |
| A8 | Expiry | The 15-minute session ends without Stop and the Mac is refused afterwards. Checked by you and the script. |
| A10 | Reboot | After `adb reboot` no Companion service runs, and the app is idle with no folders. Checked by the script and you. |
| A11 | Mac runs the unsigned client | The script records whether macOS had quarantined the binary. It removes the quarantine after the checksum check. The binary is ad-hoc signed for arm64. |

## Not covered before gates G2 and G3

These checks need a relay on the internet. That waits for the Cloudflare terms decision ([terms review](../relay-worker/docs/TERMS_REVIEW.md)) and a free account with no card:

- phone on mobile data with the Mac on another network (path, speed, battery; R0.3 A4);
- Wi-Fi to mobile-data handover (R0.3 A5);
- a second phone on Android 15 or 16.

## If a check fails

Keep `results.md` and the evidence ZIP and record the failure in a new dated physical evidence record linked from the [live tracker](../../../docs/programme/PROGRAMME_TRACKER.md). `adb logcat` is allowed for your own diagnosis; do not attach logs that contain personal data. Never distribute the TEST APK: it uses a disposable debug signature.

## Developer rehearsal

`acceptance/rehearse-host.sh` runs the same session commands and checks with the simulated phone `arr-phone` in place of the app. It is a **simulation**: on 24 December 2026 every scripted check passed on Linux ([R0.4 qualification](../docs/QUALIFICATION_R04.md)). It cannot answer the questions about what the phone shows.
