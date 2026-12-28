# R0.7 · what works, what was tested, what remains

27 December 2026, Linux amd64 host, no Android emulator (no `/dev/kvm`), no phone, no Mac, no public internet beyond package mirrors. Implementation [`40595158`](https://github.com/suraj-singh12/android-rescue-bridge/commit/40595158ac799f73daffb2ebb6dbc7699a907ad1) on `feature/r07-persistent-recovery`. [Build identity](PROVENANCE.md) · [Connectivity](CONNECTIVITY.md) · [Security](SECURITY.md) · [Owner guide](../docs/PHYSICAL_ACCEPTANCE_R07.md)

## Inherited from R0.6 and verified before building

The R0.6 branch tip `45e015c9` was the newest work (open draft #85 stacked on #84). No newer branch, PR or commit existed. Its stated limits were confirmed against the code. My Devices sat behind `BuildConfig.DEBUG` and needed an owner-started 30-minute window (`MainActivity.startSharing`, `ttlMinutes(devices ? 30 : …)`). There was no scheduler, alarm or boot path; the manifest policy forbade `RECEIVE_BOOT_COMPLETED`. Trusted mode required the saved `ws://` LAN address (`r.address.equals(relay_url)`). The baseline rebuilt from source here and its 51 Android tests passed.

Reused unchanged: ICE + QUIC transport, pinned TLS identities, the read-only agent, SAF bridge, verified no-clobber receiver with resume, Keystore record, LAN relay and the assisted two-message flow. Not repeated: the R0.6 approval-delay study, the provider review and the ICE vs iroh comparison. Their code paths are unchanged and their regression tests still pass in the suite below.

## Capability matrix

`✓` done, `—` not possible here, `n/a` not applicable. "Host simulated" means real code on virtual networks or loopback. Simulation never substitutes for the last two columns.

| Capability | Implemented | Unit tested | Host simulated | Emulator | Physical | Independent internet |
|---|---|---|---|---|---|---|
| Explicit consent separate from R0.6 pairing, screen lock first | ✓ | ✓ Robolectric | n/a | — | — | n/a |
| Persisted 15-minute check-in, restored after reboot and first unlock | ✓ | ✓ job is persisted, periodic, needs network | — | — | — | — |
| Force-stop repair when the owner opens Companion | ✓ | ✓ | — | — | — | n/a |
| Doze or idle check-ins (battery Unrestricted) | ✓ uses platform rule | source-verified in AOSP | — | — | — | — |
| Sealed mailbox (encrypt, sign, daily topics, replay, direction) | ✓ | ✓ 10 rejection cases | ✓ real ntfy v2.39.0 | — | — | — (ntfy.sh unreachable here) |
| Presence and last seen on the Mac | ✓ | ✓ | ✓ | — | — | — |
| Mailbox pairing without a local listener, same code on both ends | ✓ | ✓ through the mobile binding | ✓ loopback | — | — | — |
| ICE over the mailbox, zero phone interaction | ✓ | ✓ | ✓ 4/8 NAT cells direct | — | — | — |
| Visible window with Stop (foreground service or job-hosted) | ✓ | ✓ notification, Stop, fallback | ✓ Stop ends copy < 10 s, nothing published | — | — | n/a |
| Never widen scope; drop revoked folders; block without notifications | ✓ | ✓ | ✓ | — | — | n/a |
| Pause, turn off, remove, Mac forget, emergency stop code, 90-day expiry | ✓ | ✓ | ✓ | — | — | — |
| Deferred request while phone offline; mailbox outage retry | ✓ | ✓ | ✓ | — | — | — |
| Network change, blackout, loss, low bandwidth, large and many small files | ✓ | — | ✓ 7/7 | — | — | — |
| Persistent journal, resume after Mac restart, retry failed | ✓ | ✓ | ✓ | — | — | n/a |
| Destination space check, backup storage limit | ✓ | — | ✓ code path | — | — | n/a |
| Preventive backup: incremental, versioned, receipts, Wi-Fi or charging enforced on phone | ✓ | ✓ | ✓ | — | — | — |
| Desktop app: My Devices, Quick Rescue, browse, progress, pause, retry | ✓ | — | ✓ Chromium, 11 captures | n/a | — (macOS) | — |
| macOS Keychain helper (multi-device, R0.6 import) | ✓ | Swift parse only | — | n/a | — | n/a |
| Mac acceptance kit | ✓ | bash syntax | ✓ command lines rehearsed, 7/7 | n/a | — | — |

## Results

| Check | Result | Record |
|---|---|---|
| Go vet, full suite (`-short`) | 62 test results pass, 6 skips (environment-gated). 0 failures. | [go.tsv](results/go.tsv) |
| Go race detector (`-short`) and R0.7 network-change runs | All packages pass, 0 races | [race.txt](results/race.txt) |
| Android unit and Robolectric (debug) | 64/64 (51 inherited, 13 new) | [android.tsv](results/android.tsv) |
| Android lint (debug) | 0 issues, after fixing 5 new warnings | — |
| Manifest policy | Debug: `RECEIVE_BOOT_COMPLETED`, check-in job and serving service present. Release: none of them; unchanged R0.6 permission set. | [debug](results/android-policy-debug.txt) · [release](results/android-policy-release.txt) |
| Release APK inspection | `aapt2` shows no boot permission or experimental component | — |
| Debug APK | v2 signature verified, 16 KiB alignment | [Provenance](PROVENANCE.md) |
| Renders | 36 states × 5 configurations; 56 new or changed preserved | [Android gallery](gallery/android/README.md) |
| Desktop app | 11 Chromium captures. Unnamed visible controls 0. Without the token, with a wrong token and with a foreign Origin all return 403. | [Desktop gallery](gallery/desktop/README.md) · [log](results/desktop-capture.txt) |
| Real ntfy server (loopback) | Stream delivery 1.3 ms. 3/3 complete recoveries (50 × 256 KiB, Photos filter), connection 106–109 ms after request. | [real-ntfy.txt](results/real-ntfy.txt) |
| Kit command lines against simulated phone and real ntfy | 7/7: status online, Quick Rescue verified with matching hashes, incremental backup skips unchanged files, receipts, no overwrite on repeat, forget | [rehearsal.txt](results/rehearsal.txt) |

### Virtual NAT matrix, mailbox signalling

Single trial per cell: 4 MiB, 50 ms one-way delay, 250 ms mailbox delay, 75 s budget. "Connect" is from request to first authenticated connection, including the simulated phone's check-in. [CSV](results/r07.csv) · [log](results/r07-sim.txt)

| Phone | Mac | Direct | Connect | Total |
|---|---|---|---|---|
| port-restricted | port-restricted | yes, srflx/srflx | 2.11 s | 3.36 s |
| CGNAT endpoint-independent | port-restricted | yes | 2.11 s | 3.36 s |
| full cone | symmetric | yes | 2.11 s | 3.36 s |
| open | symmetric | yes, host/host | 1.61 s | 2.86 s |
| symmetric | port-restricted | no | — | budget |
| CGNAT symmetric | port-restricted | no | — | budget |
| double NAT, symmetric outer | double NAT | no | — | budget |
| UDP blocked | port-restricted | no | — | budget |

R0.6's direct-only matrix reported 1/6 on a different, harder cell set and used its local relay for 6/6. These numbers are not comparable populations. Neither is a field success rate.

### Resilience (port-restricted both sides)

| Scenario | Result | Time | Throughput | Connections |
|---|---|---|---|---|
| 64 MiB clean | verified | 2.1 s | 92 MiB/s (loopback-speed vnet) | 1 |
| 400 small files (4 KiB) | verified | 1.7 s | 5.3 MiB/s | 1 |
| 2 % loss, 40 ms, 16 MiB | verified | 99 s | 0.16 MiB/s | 1 |
| 4 Mbit/s, 80 ms, 8 MiB | verified | 19.7 s | 0.45 MiB/s | 1 |
| Phone link down 20 s during 48 MiB | verified, resumed | 62 s | 0.79 MiB/s | 2 |
| Phone Wi-Fi → carrier NAT during 48 MiB | verified, resumed | 23.6 s | 2.2 MiB/s | 2 |
| Mailbox down when the Mac asks | verified after retry | 8.6 s | — | 1 |

The 2 % loss case is slow because a single QUIC lane on vnet suffers; parallel lanes (D-26) help with many files, not with one large file. Recorded as a limitation, not tuned this round.

### Defects found and fixed during qualification

* The phone counted its own presence messages as rejected. Direction mismatches are now a distinct, uncounted error.
* A single duplicate filter per channel hid messages from a second subscriber. Each subscription now keeps its own.
* The in-memory mailbox could miss a post between snapshot and subscription. It now registers under one lock.
* Simulations left journals being written after cleanup. The runner now finishes before the test returns.
* A request posted while the mailbox was down waited for the next repost (formerly 6 h). It now retries from 15 s doubling to 10 min, and reposts hourly.
* A real ntfy server returned HTTP 500 ("database table is locked") under concurrent posts and a serving notice was lost, stranding a job. Posts now retry 5xx and network errors three times, and the phone re-announces serving each idle minute.
* A serving window stayed open after the Mac finished. The Mac's "done" now ends it at once on the phone.
* Emergency stop used a second HTTP request per check-in. It now shares the single poll.
* Lint: commit intent documented, plural for days, application context only in the static window holder.

### Not run, and why

| Test | Reason |
|---|---|
| Emulator: JobScheduler, reboot, Doze, foreground start from background, Keystore | No `/dev/kvm` and no emulator image. Robolectric does not implement JobScheduler execution, Doze, force-stop or Keystore; a test-only in-memory key store stands in. |
| Physical Android, battery, OEM sleeping lists (Samsung) | No device. The kit records owner observations. |
| macOS: Keychain helper, Gatekeeper, `caffeinate`, Finder launch, Safari | No Mac. Swift was parsed only; Darwin binaries were cross-compiled and checked as Mach-O arm64. |
| ntfy.sh and any public network | Egress here allows package mirrors only (ntfy.sh, Nostr relays and STUN returned no connection). The same server software was run locally instead. |
| Independent networks, carriers, IPv6, captive portals | Requires two real networks. |
| R0.6 approval-delay study, relay concurrency, provider review | Unchanged code; regression tests pass. Not repeated. |
| CPU and battery on a phone | Requires hardware. Host check-in cost is measured instead ([connectivity](CONNECTIVITY.md#measured-and-estimated-cost)). |

## Broken-phone and offline expectations

Assumes ongoing recovery is on and battery use is Unrestricted. Without Unrestricted, add "may wait for an Android maintenance window, possibly hours" to every "next check-in".

| Situation | What happens | Phone action needed |
|---|---|---|
| Working phone, online, locked or in a pocket | Next check-in (≤ about 15–20 min) answers. A notification with Stop shows during copying. | None |
| Broken touch or black screen, still powered and online | Same as above. The notification still exists; Stop needs a working screen or external input. | None |
| Restarted, not yet unlocked | Credential-encrypted storage and Companion stay locked. No check-in. | One unlock (PIN) by someone |
| Restarted and unlocked once, then locked | Persisted job resumes. | None |
| Force-stopped | Android cancels jobs until Companion is opened. | Open Companion once |
| Offline or switched off | Request waits up to three days (re-posted hourly). | Restore power and network |
| Notifications turned off for Companion | Refused (must be visible). The Mac shows "Needs attention". | Turn notifications on |
| Folder permission revoked | That folder drops out. If none remain, serving is refused. | Re-pair to choose folders |
| Phone on symmetric carrier NAT or UDP-blocked network | Checks in, but no direct path. The Mac explains it. | Change network, or wait |
| Mac asleep or offline when the phone checks in | Phone serves for 5 minutes idle, ends, and retries the job after 30 minutes. | None |
| Owner taps Stop | Job ends, the Mac shows "Stopped on the phone" and does not retry it. | — |
| Mac lost or stolen | Remove computer on the phone, or send the emergency stop code from any computer. | Code use only |
