# Android Rescue R0.8 · owner testing guide

Use a test phone and synthetic files only. This debug preview **updates R0.7 in place** (same package `…companion.r07`, same debug signing key), so an R0.7 pairing and consent are kept. R0.6 stays installed beside it. The kit never changes your firewall, never needs `sudo`, never reboots anything itself and never uninstalls apps. [What was tested](../preserved-evidence-r08/QUALIFICATION.md) · [Connectivity](../preserved-evidence-r08/CONNECTIVITY.md) · [Security](../preserved-evidence-r08/SECURITY.md)

## What you need

* Apple Silicon Mac (an M3 with 8 GB is enough) with Apple Command Line Tools for the Keychain helper (`xcode-select --install`; macOS may ask for your password once). The helper is compiled on your Mac so keys never pass through command-line arguments.
* Android 12 or later test phone, USB debugging allowed for this Mac, a USB cable for the first run.
* Internet on both. No account, no payment, no Node or other global install. If `adb` is missing, the kit offers to download Google's platform tools into `~/Android Rescue R07/tools` and checks Google's signature.
* Optional, for instant wake: the free **ntfy** app from Google Play or F-Droid on the phone. No account.

## One command

Verify the ZIP against the delivered SHA-256, extract it in Downloads, then either double-click **Rescue-R08.command** or run:

```bash
cd ~/Downloads/Rescue-R08 && bash accept-r08.sh smoke
```

If macOS blocks a binary, allow it in System Settings → Privacy & Security. Do not disable Gatekeeper. Results stay in `~/Android Rescue R07` so R0.7 runs and the pairing are reused.

## Phases

| Phase | Command | Time | Your actions |
|---|---|---|---|
| Essential smoke test | `bash accept-r08.sh smoke` | about 15–30 min | If not paired in R0.7: pair once and compare codes, turn on ongoing recovery, save the stop code. Then lock the phone and put it down. Tap Stop once when asked. |
| Independent networks | `bash accept-r08.sh independent` | 5–120 min | Phone on mobile data or in another place, Mac at home. Do not touch the phone. |
| Instant wake (optional) | `bash accept-r08.sh wake` | about 10 min | Install the ntfy app, open it once, turn on **Faster response → Instant wake** in Companion, unplug and lock the phone. |
| Slow fallback (optional) | `bash accept-r08.sh fallback` | 10 min to 3 h | Turn on **Slow fallback for small files** in Companion. Put the phone on a network that failed in `independent`. |
| After restart | `bash accept-r08.sh reboot` | 5–90 min | Restart the phone yourself, unlock once, lock it. |
| Phone unavailable | `bash accept-r08.sh unavailable` | 15–60 min | Airplane mode on, wait 10 min, airplane mode off. |
| Unattended extended run | `bash accept-r08.sh extended` | 6 h default (`ARR_HOURS=12` for longer) | Unplug, lock and leave the phone. Keep the Mac on power. |
| No-phone rehearsal | `bash accept-r08.sh rehearse` | 5 min | Try the Mac app with simulated phones. |
| Results | `bash accept-r08.sh status` | — | — |
| One reviewed results ZIP | `bash accept-r08.sh export` | — | Review, then share. |
| Remove test files | `bash accept-r08.sh cleanup` | — | Confirm. |

Run smoke first. Every other phase reuses its pairing, installed app and synthetic files. To retry a failed phase, run only that phase again; passed phases are kept in `status`. Nothing large is transferred twice except the deliberate copies.

### When you must touch the phone

Android requires the owner to do these in person. Everything else starts from the Mac.

1. Allow USB debugging (first install only).
2. Pairing, once, if R0.7 was not paired: choose the folder, confirm your screen lock, send the invitation and compare the code.
3. Turn on ongoing recovery, once: screen lock, consent and saving the stop code.
4. Recommended: Battery → Unrestricted for Companion, so checks run while the phone sleeps.
5. Optional: install the ntfy app and turn on Instant wake; allow Slow fallback.
6. Unlock once after every restart. Android keeps app storage locked until then.

## How fast the phone answers

| Phone state | Typical wait before copying starts |
|---|---|
| Instant wake on, ntfy app running | Seconds (one push to the ntfy app) |
| Charging | About 5 minutes |
| Unplugged, battery Unrestricted | About 15–20 minutes |
| Unplugged, battery optimised, idle | Can be hours (Android maintenance windows) |
| Offline or switched off | When it is back; the request waits up to three days |

## Using it day to day

Double-click **Rescue-R08.command** → Open My Devices. The browser page shows each phone as Online, Offline, Paused, Needs attention or Reachable now, with last seen, battery, and whether instant wake and fast checks are on. Choose **Quick Rescue** or **Browse folders**. Tick **Allow slow fallback** only for small files on difficult networks. Keep the Mac awake and online; the launcher keeps it awake. Files appear in `~/Android Rescue R07/<phone>/Recovered`. Existing files are never replaced.

## Ending access

On the phone: My Devices → Turn off ongoing recovery, or Remove computer. Both also unregister instant wake. On the Mac: Keep a copy and settings → Forget this phone. The Mac keeps reposting the forget notice for 30 days so a phone that was offline still receives it. If the Mac is lost, enter the emergency stop code under Emergency stop on any Mac with the kit.

## What to send back

Each phase writes `~/Android Rescue R07/acceptance/run-…/R08-<phase>-….zip` with `results.md` and filtered `diagnostics.json` only (no file names, addresses, keys or invitations). `export` combines all of them. Review before sharing. Keep `client.log` private.

## Known limits

* Some network pairs still have no direct path: double NAT with a symmetric outer router, a UDP-blocking network without IPv6, or a symmetric carrier NAT when the Mac's router offers neither IPv6 nor port mapping. The Mac then says "no direct path between these networks". With Slow fallback allowed on both sides, small files (each up to 64 MiB, about 16 MiB per 3 hours) still arrive through the encrypted mailbox; large files wait.
* A Mac and phone behind the same public IP address share ntfy.sh's request budget. Rapid repeated tests can be rate-limited for a few minutes; the kit and app back off.
* A broken phone must still be powered, online and unlocked once since its last restart.
