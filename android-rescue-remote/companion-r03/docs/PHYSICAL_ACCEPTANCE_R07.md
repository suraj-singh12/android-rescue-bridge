# Android Rescue R0.7 · owner testing guide

Use a test phone and synthetic files only. This debug preview installs beside R0.6 as a separate app. It never changes your firewall, never reboots anything itself and never uninstalls apps. [What was tested](../preserved-evidence-r07/QUALIFICATION.md) · [Security](../preserved-evidence-r07/SECURITY.md)

## What you need

* Apple Silicon Mac (8 GB is enough) with Apple Command Line Tools for the Keychain helper (`xcode-select --install`; macOS may ask for your password once). This is the one system component the kit cannot avoid: the helper is compiled on your Mac so keys never pass through command-line arguments.
* Android 12 or later test phone, USB debugging allowed for this Mac, a USB cable for the first run.
* Internet on both. No account, no payment, no Node or other global install. If `adb` is missing, the kit offers to download Google's platform tools into `~/Android Rescue R07/tools` and checks Google's signature.

## One command

Verify the ZIP against the delivered SHA-256, extract it in Downloads, then either double-click **Rescue-R07.command** or run:

```bash
cd ~/Downloads/Rescue-R07 && bash accept-r07.sh smoke
```

If macOS blocks a binary, allow it in System Settings → Privacy & Security. Do not disable Gatekeeper.

## Phases

| Phase | Command | Time | Your actions |
|---|---|---|---|
| Essential smoke test | `bash accept-r07.sh smoke` | about 15–30 min | Pair once and compare codes, turn on ongoing recovery, save the stop code, then put the locked phone down. Tap Stop once when asked. |
| Unattended extended run | `bash accept-r07.sh extended` | 6 h default (`ARR_HOURS=12` for longer) | Unplug, lock and leave the phone. Keep the Mac on power. |
| Independent networks | `bash accept-r07.sh independent` | 5–60 min | Phone on mobile data (or another place), Mac at home. Do not touch the phone. |
| After restart | `bash accept-r07.sh reboot` | 5–30 min | Restart the phone yourself, unlock once, lock it. |
| Phone unavailable | `bash accept-r07.sh unavailable` | 15–60 min | Airplane mode on, wait 10 min, airplane mode off. |
| No-phone rehearsal | `bash accept-r07.sh rehearse` | 5 min | Try the Mac app with simulated phones. |
| Results | `bash accept-r07.sh status` | — | — |
| Remove test files | `bash accept-r07.sh cleanup` | — | Confirm. |

Run smoke first; later phases reuse its pairing, installed app and synthetic files and skip anything already verified. Nothing large is transferred twice except the deliberate copies.

### When you must touch the phone

These steps are technically unavoidable. Android requires the owner to grant them in person:

1. Allow USB debugging (first install only).
2. Choose the folder, confirm your screen lock, send the invitation and compare the code (pairing, once).
3. Turn on ongoing recovery: screen lock, consent and saving the stop code (once).
4. Optional but recommended: Battery → Unrestricted for Companion, so checks run while the phone sleeps.
5. Unlock once after a restart. Android keeps app storage locked until then.

After that, every recovery starts from the Mac.

## Using it day to day

Double-click **Rescue-R07.command** → Open My Devices. The browser page shows each phone as Online, Offline, Paused, Needs attention or Reachable now, with last seen and battery. Choose **Quick Rescue** (Photos, Videos, Documents, Audio or Everything) or **Browse folders** to pick files. The request waits until the phone's next check-in, usually within 15–20 minutes, and up to three days if the phone is offline. Keep the Mac awake and online; the launcher keeps it awake. Files appear in `~/Android Rescue R07/<phone>/Recovered`. Existing files are never replaced; repeats get names like `IMG_0001 (1).jpg`. **Keep a copy** schedules preventive copies into `…/Backup`, if you also allowed scheduled copies on the phone.

## Ending access

On the phone: My Devices → Turn off ongoing recovery, or Remove computer. On the Mac: Keep a copy and settings → Forget this phone. If the Mac is lost, open the kit on any Mac, enter the emergency stop code under Emergency stop, or run `bash -c 'echo CODE | ./arr-desktop-darwin-arm64 --mode stop-code'`.

## What to send back

Each phase writes `~/Android Rescue R07/acceptance/run-…/R07-<phase>-….zip` containing `results.md` and filtered `diagnostics.json` only (no file names, addresses, keys or invitations). Review it, then share it. Keep `client.log` private.

## Known limits

Some networks cannot connect directly (both sides behind symmetric NAT, or UDP blocked); the Mac then says "no direct path between these networks". Without Unrestricted battery use, Android may delay checks for hours while the phone is idle. A broken phone must still be powered, online and unlocked once since its last restart.
