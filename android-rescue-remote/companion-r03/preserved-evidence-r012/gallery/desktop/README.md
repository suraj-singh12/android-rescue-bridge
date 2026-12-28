# R0.12 desktop captures

Headless Chromium against `arr-r07-sim --sync-engine` (the simulated phone runs Companion's `mobile.SyncEngine` with real Syncthing v2.2.0; the Mac app runs the same Syncthing), `acceptance/r012/desktop-gallery.mjs`. Synthetic files; loopback only.

| Capture | Shows |
|---|---|
| `s01-synchronised-up-to-date` | Synchronised files set up by itself: up to date, folders and where they are on this Mac |
| `s02-advanced-details` | Advanced: short engine identities, connection, last request; Stop receiving from this phone |
| `s03-recovery-waiting-offers-synchronised-copies` | Phone unreachable: the recovery waits and offers the synchronised folders and Synchronise now |
| `s04-receiving-through-relay` | Through a private loopback relay at 3 MiB/s: receiving, what is left, speed, time left, progress bar |
| `s05-narrow-dark` | Narrow, dark |

Capture log: 0 unnamed controls, 0 manual-link controls ([desktop-capture.txt](../../results/desktop-capture.txt)). R0.11's 13 captures were rerun with R0.12 programs ([log](../../results/desktop-capture-r011-screens.txt)); their images are in the R0.11 record.
