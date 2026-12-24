# Minimal physical acceptance procedure (R0.3 prototype gate)

This is the smallest set of checks that turns the simulation evidence into physical evidence. Record every result as **physical**, kept separate from simulation results. Use synthetic files only: copy the set from `core/internal/synth` or any non-personal test photos.

## Needs

- **Phones:** one Android 12+ phone (arm64), ideally a second one on Android 15/16. Install by sideloading `arr-companion-0.3.0-proto-release-TESTKEY.apk`. This is a public test key: uninstall afterwards and never distribute it.
- **Computers:** one Mac (Apple Silicon or Intel) with `arr-desktop-darwin-arm64` or `-amd64`. A Linux PC is also fine.
- **Networks:** home Wi-Fi, the phone's mobile data, and one other network for the desktop (for example a phone hotspot).
- **Relay.** Two options; record which one was used.
  - **Before gate G2 (no deployment):** run the relay on the helper's computer on the same Wi-Fi, and use the **debug APK**. Debug builds accept `ws://` to a private LAN IPv4 address; release builds never do.
    - Start the relay from `relay-worker/`: `npx wrangler dev --local --ip 0.0.0.0 --port 8787 --var RELAY_ENABLED:1 --var RELAY_KEY:<key>`.
    - In the app, set the relay URL to `ws://<computer-LAN-IP>:8787`.
    - Run the desktop with `ARR_RELAY_KEY=<key>`.
    - This covers A1–A3 and A7–A10. A4–A6 need the internet.
  - **After G2 and G3:** the helper deploys the relay to their own free account (`wrangler secret put RELAY_KEY`, `RELAY_ENABLED=1`), and the app uses the `wss://…workers.dev` URL.

## Procedure (about 60 minutes)

| # | Check | Pass criterion |
|---|---|---|
| A1 | Install, open, add two folders, choose 15 min, Start | A notification with countdown and Stop appears. No storage permission prompt. |
| A2 | Desktop: `arr-desktop --invite-file invite.txt --list DCIM: --out ~/arr-test` (invite shared through a messaging app) | The phone shows the approval screen. Allow stays disabled until the code-match box is ticked. The codes on phone and desktop are identical. |
| A3 | Recover 20 photos and one file of at least 500 MB with `--get` (several) | Every file reports `verified=true`. A second run saves "name (1)". Existing desktop files are untouched. |
| A4 | Phone on mobile data, desktop on another network | Connects. Record `path` (p2p/relay), connect time, MiB/s, phone CPU% and battery drop for the 500 MB file. |
| A5 | During a large transfer, switch the phone between Wi-Fi and mobile data twice | The transfer resumes and verifies. Resume time ≤ 3 s after the new network is up. |
| A6 | Screen off for 5 minutes during a transfer | The transfer continues or resumes, and the notification stays visible. |
| A7 | Tap Stop in the notification mid-transfer | The desktop reports `revoked` within 1 s. No partial file is published. The service is gone. |
| A8 | Let a session expire (15 min) | The session ends by itself and the desktop is refused afterwards. |
| A9 | Second computer uses the same invite after approval | Refused; no second prompt |
| A10 | Reboot the phone after a session | No service starts and nothing is shared. The folders must be picked again. |
| A11 | Mac: run the unsigned binary | Record the Gatekeeper behaviour and the steps needed (`xattr -d com.apple.quarantine`). |

## Exit criteria

All of A1–A3 and A7–A10 must pass. A4–A6 must pass on at least one phone, with the numbers recorded. Any failure goes into `TEST_REPORT.md` as physical evidence together with logs: `adb logcat` is allowed only for the tester's own diagnostics, with no remote ADB.
