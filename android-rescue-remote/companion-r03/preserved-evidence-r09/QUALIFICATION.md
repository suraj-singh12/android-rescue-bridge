# R0.9 · what works, what was tested, what remains

28 December 2026, Linux amd64 host (no `/dev/kvm`, no phone, no Mac, IPv6 disabled, egress limited to package mirrors and GitHub). Every result below is host-only: unit tests, real programs on loopback, or the R0.8 virtual-network simulations. [Engines](ENGINES.md) · [Security](SECURITY.md) · [Provenance](PROVENANCE.md) · [Owner guide](../docs/PHYSICAL_ACCEPTANCE_R09.md)

## Inherited from R0.8 and verified before building

R0.8's tip `df84794f` on `feature/r08-internet-reliability` (draft [#87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87)) was the newest work: no newer branch, PR or commit existed. Its Go suite passed unchanged on Go 1.26.12 before any edit. R0.9 starts from that commit on `feature/r09-recovery-engines`.

## Capability matrix

`✓` done, `—` not possible here, `n/a` not applicable. "Loopback" means the real program on this host; it never substitutes for the last three columns.

| Capability | Implemented | Source review | Unit | Real software, loopback | Simulated network | Emulator | Physical | Independent internet |
|---|---|---|---|---|---|---|---|---|
| Saved copies: dated encrypted snapshots of verified copies (restic 0.20.0) | ✓ Mac | ✓ | ✓ | ✓ | n/a | n/a | — (no Mac) | n/a |
| Restore with the phone gone, checked against the phone's SHA-256 | ✓ | ✓ | ✓ | ✓ 342/342 files | n/a | n/a | — | n/a |
| Recovery code opens copies on another computer without the app's key | ✓ | ✓ | ✓ | ✓ (also through rclone WebDAV) | n/a | n/a | — | n/a |
| Previous versions, deleted and renamed files | ✓ | ✓ | ✓ | ✓ | n/a | n/a | — | n/a |
| Unusual-change hold and protected copy | ✓ | — | ✓ | ✓ | n/a | n/a | — | n/a |
| Partial saved copy after an interrupted copy | ✓ | — | ✓ | ✓ 328/342 | n/a | n/a | — | n/a |
| Interrupted restore resumes without duplicates | ✓ | ✓ | — | ✓ | n/a | n/a | — | n/a |
| Corruption detected; damaged files never published | ✓ | ✓ | — | ✓ | n/a | n/a | — | n/a |
| Storage exhaustion (owner limit; HTTP 507) | ✓ | ✓ | — | ✓ rest-server `--max-size` | n/a | n/a | — | n/a |
| Retention (3 months / 1 year / 2 years / always) | ✓ | ✓ | — | ✓ | n/a | n/a | — | n/a |
| Off-Mac copy: folder (USB stand-in), append-only rest-server, rclone WebDAV | ✓ | ✓ | ✓ | ✓ | n/a | n/a | — (no USB, NAS) | — (no provider) |
| Wi-Fi-only, charging-only, low-battery rules for copies | ✓ phone (R0.7/R0.8) | ✓ | ✓ | — | ✓ (R0.8) | — | — | — |
| Saved-copy notice shown on the phone (R0.9 app) | ✓ | — | ✓ 3 tests | ✓ render | n/a | — | — | — |
| Optional Syncthing: receive-only folders with versions, QR, link, accept | ✓ Mac | ✓ | ✓ | ✓ v2.2.0 | n/a | — | — (no Syncthing-Fork run) | — |
| Syncthing through a relay when no direct path exists | uses Syncthing's own | ✓ | — | ✓ private strelaysrv, 4 MiB/s | — (vnet cannot host Syncthing) | — | — | — (public relays unreachable here) |
| Phone and Mac never online together (untrusted encrypted helper, beta) | owner's own helper | ✓ | — | ✓ | n/a | — | — | — |
| Private-network (Tailscale/Headscale) addresses kept in offers | ✓ | ✓ | ✓ | — (no tailnet) | — | — | — | — |
| Desktop: saved copies, versions, browse, restore, off-Mac, Syncthing panel | ✓ | — | — | ✓ Chromium, 14 captures | n/a | n/a | — (macOS) | — |
| Mac kit R0.9 | ✓ | — | bash syntax | ✓ 14/14 rehearsed | n/a | n/a | — | — |
| R0.8 capabilities | ✓ unchanged | | ✓ | ✓ | ✓ rerun subset | — | — | — |

## Results

| Check | R0.8 | R0.9 | Record |
|---|---|---|---|
| Go vet and suite (`-short`, real restic, rest-server, rclone, Syncthing and workerd available) | 76 pass, 10 skip | 87 pass, 11 skip (environment-gated simulations, run separately), 0 fail | [go.tsv](results/go.tsv) |
| Go race detector (`-short`) | 0 races | 0 races, 15 packages ok, after one start-up fix | [race.txt](results/race.txt) |
| R0.9 saved-copy simulations and real Syncthing | n/a | 8 + 3 pass | [r09-sim.txt](results/r09-sim.txt), [r09.csv](results/r09.csv) |
| Inherited simulations (`TestR07Resilience`, `TestR08Fallback`, `TestR08TimeToFirstFile`, `TestR08ForgetOutlivesCache`, real ntfy) | pass | pass; one real-ntfy fallback run failed back to back and passed on a fresh server (160.2 s, as R0.8) | [inherited-simulations.txt](results/inherited-simulations.txt) |
| Relay worker `npm test` | 25 | 25/25 | — |
| Android unit and Robolectric (debug) | 68/68 | 71/71 (3 new `SavedCopyTest`) | [android.tsv](results/android.tsv) |
| Android lint (debug) | 0 | 0 (a plural warning was fixed) | — |
| Manifest policy | pass | pass, debug and release, permission sets unchanged | [debug](results/android-policy-debug.txt) · [release](results/android-policy-release.txt) |
| Debug APK | `.r07`, v8 | `.r09`, version code 9, v2 signature, 16 KiB aligned | [apk-verification.txt](results/apk-verification.txt) |
| R0.8 kit command lines with R0.9 binaries | 9/9 | 9/9 | [rehearsal-r08-regression.txt](results/rehearsal-r08-regression.txt) |
| R0.9 kit rehearsal (kit script's own automatic phase, then CLI through real ntfy) | n/a | 14/14 | [rehearsal-r09.txt](results/rehearsal-r09.txt), [kit log](results/rehearsal-r09-kit.txt) |
| Desktop captures | 11 | 14 new, unnamed controls 0, new endpoints 403 without token and from a foreign origin, no recovery code left in the page | [gallery](gallery/desktop/README.md), [log](results/desktop-capture.txt) |
| Android renders | 38 states × 5 | 39 states × 5; 15 new or changed preserved | [gallery](gallery/android/README.md) |
| Engine comparison | n/a | restic, restic over rclone WebDAV, rclone crypt, Syncthing direct and relayed | [ENGINES](ENGINES.md), [bench-engines.csv](results/bench-engines.csv), [bench-syncthing.csv](results/bench-syncthing.csv) |

### R0.8 and R0.9 side by side

| Question | R0.8 | R0.9 | Evidence class |
|---|---|---|---|
| Recover when the phone is dead, lost or off | ✗ | ✓ from the newest saved copy (or any earlier date) | Loopback, real restic |
| Recover when the Mac is also lost | ✗ | ✓ with an off-Mac copy and the recovery code | Loopback |
| Large files where no direct path exists | ✗ (small files only, about 16 MiB per 3 h) | ✓ with optional Syncthing through its relays, at relay speed (4.0 MiB/s through a limited private relay); otherwise saved copies cover files copied earlier | Loopback relay; public relay speeds not measured |
| Deleted or overwritten on the phone | new names only; nothing showed history | dated versions, labelled "not on the phone now", restorable | Loopback |
| Direct success in the 8 simulated network pairs | 4/8 IPv4, 6/8 with mapping, 7/8 with IPv6 | unchanged (live path unchanged) | Simulation (R0.8) |
| Time to first recovered file, phone gone | n/a | 1.39 s for 342 files (85.9 MiB); one document 0.69 s | Loopback |
| Expenditure | ₹0 | ₹0; no account, card or deployment; optional storage is the owner's own | By construction |

### Defects found and fixed during qualification

See [Security](SECURITY.md#defects-found-during-review-and-qualification-fixed) for the six engine and Syncthing defects. Also fixed: `arr-r07-sim` with a relative `--work` produced relative job folders (rejected); the restore page kept an earlier status line; `[hidden]` rows stayed visible because `.row` set `display:flex`; the "no saved copy yet" text did not say when automatic copies were off.

### Not run, and why

| Test | Reason |
|---|---|
| macOS: Keychain helper `vault9.swift`, Gatekeeper, `bunzip2` and `codesign` paths in the kit | No Mac. The Swift code mirrors the R0.7 helper; it was not compiled (Apple's Security framework is not on Linux). |
| Real phone: scheduled copy into saved copies, phone switched off, R0.9 notice | No device, no KVM. Robolectric renders only. |
| Syncthing-Fork on Android, battery cost, run conditions | No device. The same Syncthing program ran on loopback. |
| Public Syncthing relays and discovery | Not reachable here, and not used by tests on purpose. |
| Any storage provider (OneDrive, Dropbox, Nextcloud) | No accounts, by rule. rclone's WebDAV server stood in; this proves rclone and restic interoperate, not any provider. |
| USB drive, NAS, APFS hard links | Folders on Linux ext4/xfs stood in. On a volume without hard links the snapshot step copies files instead (code path present, not exercised). |
| Tailscale or Headscale | No account or server. Unit test of the offer ranking only. |
| Full R0.7/R0.8 NAT matrices | ICE and NAT code unchanged except one offer-ranking case; matrices not rerun. |

## Broken-phone and offline expectations (R0.9)

| Situation | What works | Owner action |
|---|---|---|
| Phone online, any network | R0.8 live recovery; saved copies | None |
| Phone on a network with no direct path | Saved copies (from earlier copies); Syncthing via relays if set up; small-file fallback if allowed | None |
| Phone switched off, broken, lost | Saved copies, newest or any earlier date | Recover on the Mac |
| Phone and Mac both lost | Off-Mac copy with the recovery code and restic on any computer | Recovery code |
| Phone never online with the Mac | Only with an owner's always-on Syncthing helper (untrusted encrypted device, beta). The built-in path and saved copies need both online at copy time | Owner infrastructure |
| Files deleted or encrypted by malware on the phone | Earlier saved copies; unusual change flagged and protected | Recover from the date before |
| Mac storage full | Existing saved copies stay; new ones wait with a message | Free space or raise the limit |
