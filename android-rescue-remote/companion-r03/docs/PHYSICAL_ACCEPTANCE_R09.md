# Android Rescue R0.9 · owner testing guide

R0.9 adds **saved copies**: every automatic copy your Mac makes becomes a dated, encrypted saved copy, so files can be recovered when the phone is lost, broken or switched off. Optional extras keep a second encrypted copy away from the Mac (USB drive, NAS, or storage you already have) and keep folders continuously up to date with Syncthing. Everything uses synthetic test files.

[Evidence](../preserved-evidence-r09/README.md) · [Engines compared](../preserved-evidence-r09/ENGINES.md) · [Security](../preserved-evidence-r09/SECURITY.md) · [Qualification](../preserved-evidence-r09/QUALIFICATION.md) · [R0.8 guide](PHYSICAL_ACCEPTANCE_R08.md)

## What you need

* The Apple Silicon Mac and the test phone used for R0.8. No sudo, no global installs, no account and no payment.
* Apple Command Line Tools (the kit asks for `xcode-select --install` if they are missing). They compile two small Keychain helpers.
* Your existing R0.8 pairing keeps working. R0.9 needs no phone setup beyond one switch ("Allow scheduled copies") if it is not on yet.

## Shortest test (about 10 minutes)

Verify the ZIP against the SHA-256 delivered with it, extract it in Downloads, then double-click **Rescue-R09.command** and choose the smoke test, or run:

```bash
cd ~/Downloads/Rescue-R09 && bash accept-r09.sh smoke
```

The smoke test:

1. Checks the kit, restic and the Keychain (about 1 minute, no phone).
2. Rehearses saved copies with a simulated phone: turn on, automatic copy, test recovery, the phone disappears, recover everything, and recover again on a "new computer" with only the recovery code (about 1 minute, automatic).
3. If you answer yes, uses the real phone: one automatic copy becomes a saved copy, you switch the phone off, and the Mac recovers every synthetic file with the phone off (about 5–8 minutes).

When to touch the phone: once to allow scheduled copies (if not already on), and once to switch it off. Write down the recovery code the Mac shows; it is shown only once.

If macOS blocks a program from the kit, allow it in **System Settings → Privacy & Security** and run again. For restic the kit can instead download the official release and check its published SHA-256. Do not disable Gatekeeper.

## Further phases

| Command | What it shows | Phone actions |
|---|---|---|
| `bash accept-r09.sh saved` | Saved copy, then recovery with the phone off, then recovery with the recovery code alone | Allow scheduled copies once; switch the phone off |
| `bash accept-r09.sh offmac` | A second encrypted copy on a USB drive or NAS folder, recovered with the code | None (one automatic copy runs) |
| `bash accept-r09.sh providers` | Installs Syncthing and rclone for Android Rescue only, in `~/Android Rescue R07/tools`, checked against pinned SHA-256 | None |
| `bash accept-r09.sh syncthing` | Continuous copies with Syncthing-Fork, including on networks where direct copies fail | Install Syncthing-Fork, scan the Mac's QR code, share the test folder as Send only |
| `bash accept-r09.sh cloud` | Off-Mac copy to storage you already have, through rclone's own setup | None |
| `bash accept-r09.sh install` | Installs Companion R0.9 beside R0.8 so the phone shows "Last copy checked on your Mac" | Pair R0.9 as a new phone if you want to use it |
| `independent`, `wake`, `reboot`, `unavailable`, `extended`, `fallback` | The R0.8 live-recovery checks, unchanged | As in the [R0.8 guide](PHYSICAL_ACCEPTANCE_R08.md) |
| `rehearse-saved` · `rehearse` | No phone: automatic saved-copy check, or simulated phones in the browser | None |
| `status` · `export` · `cleanup` | Results, one reviewed ZIP, remove the synthetic folder from the phone | None |

Repeat any phase to retry only that phase. Each run writes `results.md` and a reviewed ZIP without file names, addresses, keys, codes or invitations.

## One-time setup per recovery method

| Method | Setup | Accounts | Extra apps |
|---|---|---|---|
| Rescue now (live, R0.8) | Already done: pairing and ongoing recovery | None | None |
| Saved copies on this Mac | Turn on saved copies; write down the recovery code; allow scheduled copies on the phone | None | None (restic is in the kit) |
| Copy on a USB drive or NAS folder | Type the folder path once; replace the written code with the new one | None | None |
| Copy to storage you already have | Run rclone's setup once for that storage | Your existing one only | rclone on the Mac (kit downloads it) |
| Continuous copies with Syncthing | Install Syncthing-Fork, add the Mac (QR), share folders as Send only, accept them on the Mac | None | Syncthing-Fork on the phone, Syncthing on the Mac (kit downloads it) |

Google Drive through rclone now requires creating your own Google Cloud project and OAuth client, so it is not recommended for this test (see [engines](../preserved-evidence-r09/ENGINES.md#cloud-storage-through-rclone)).

## Acceptance criteria

Accept R0.9 when, with synthetic files:

* the smoke test reports PASS for the simulated phone and, with the real phone, "saved copy from the phone", "recover with the phone off" and "recovery code alone";
* the Mac page shows the saved copy's date and "test recovery passed", and a restore is labelled "From the saved copy of …, not the phone's current files";
* after deleting a synthetic file on the phone and one more automatic copy, the earlier saved copy still restores it;
* optionally, the USB copy and Syncthing phases pass, and the networks used are recorded.

## Ending access and removing test data

* On the phone: My Devices → Remove computer. On the Mac: My Devices → Forget this phone.
* Saved copies stay in `~/Android Rescue R07/Saved copies` (and any off-Mac location) until you delete those folders. Their keys are the Keychain items "com.androidrescue.r09.saved"; delete them in Keychain Access when you delete the folders.
* Continuous copies: in the phone's card choose Stop continuous copies; remove the Mac in Syncthing-Fork.
