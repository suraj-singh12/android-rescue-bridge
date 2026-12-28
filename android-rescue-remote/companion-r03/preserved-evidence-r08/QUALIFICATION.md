# R0.8 · what works, what was tested, what remains

28 December 2026, Linux amd64 host, no Android emulator (no `/dev/kvm`), no phone, no Mac, no public internet beyond package mirrors and GitHub. Host IPv6 is disabled and kernel network namespaces are not permitted, so every network result below comes from pion's virtual network (`vnet`) or loopback. Implementation [`6b876ed8`](https://github.com/suraj-singh12/android-rescue-bridge/commit/6b876ed8d373cd90a3b542239190fbae84787719), [`98946a87`](https://github.com/suraj-singh12/android-rescue-bridge/commit/98946a876abbcd1bf5ea61df28d5cd84d8d8aaaf) and review fixes [`e30c8b2f`](https://github.com/suraj-singh12/android-rescue-bridge/commit/e30c8b2f81d45c1cb14398e2806302510d28d36f) on `feature/r08-internet-reliability`. Long simulations ran on `98946a87`; the suite, race detector, Android checks, rehearsal and every delivered artifact were rerun or rebuilt on `e30c8b2f`, whose code changes affect only error text, the device listing, tests and lint metadata. [Build identity](PROVENANCE.md) · [Connectivity](CONNECTIVITY.md) · [Security](SECURITY.md) · [Owner guide](../docs/PHYSICAL_ACCEPTANCE_R08.md)

## Inherited from R0.7 and verified before building

R0.7's tip `6d429ebd` (draft [#86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86), stacked on #85 and #84) was the newest work. No newer branch, PR or commit existed. Its suite rebuilt here and passed. The R0.7 failures were then diagnosed from ICE pair statistics before any change ([diagnosis](results/r07-failure-diagnosis.txt), [connectivity](CONNECTIVITY.md#why-r07-failed)).

## Capability matrix

`✓` done, `—` not possible here, `n/a` not applicable. "Host simulated" means real code on virtual networks or loopback. Simulation never substitutes for the last three columns.

| Capability | Implemented | Unit tested | Host simulated | Emulator | Physical | Independent internet |
|---|---|---|---|---|---|---|
| Dual-stack ICE (UDP6, TCP6), IPv6 candidate ranking | ✓ | ✓ `TrimOffer` order | ✓ 7/8 R0.7 cells with IPv6 on both ends | — | — | — |
| Mac router port mapping (PCP, NAT-PMP, UPnP IGD) | ✓ Mac only | ✓ fake routers, parallel probe, CGNAT rejection | ✓ symmetric phones connect (mapped Mac candidate) | n/a | — (no router) | — |
| ICE-TCP (Mac passive, phone active) | ✓ | ✓ | ✓ loopback only (vnet has no TCP) | — | — | — |
| Opt-in encrypted mailbox fallback for small files | ✓ needs phone consent and job flag | ✓ AEAD, labels, budgets | ✓ 4/4 failing cells; real ntfy v2.39.0 attachments | — | — | — (ntfy.sh unreachable) |
| Fast checks every 5 min while charging | ✓ `JOB_FAST` with `setRequiresCharging` | ✓ `AvailabilityTest` | — | — | — | — |
| Optional UnifiedPush instant wake (AND_3) | ✓ debug only | ✓ token, gap, RFC 8291 vector | ✓ wake to first file in 7 ms (in-process) | — | — | — |
| Expedited wake job when a foreground start is refused | ✓ `JOB_WAKE` | ✓ job shape | — | — | — | — |
| Stale requests ignored after re-consent | ✓ | ✓ | ✓ | — | — | n/a |
| Forget and stop notices kept and reposted beyond the cache | ✓ 30 daily topics, stop 7 days, every 6 h | ✓ `TestR08ForgetOutlivesCache` | ✓ kit rehearsal | — | — | — |
| Low battery (< 30 %, not charging) blocks preventive copies; Battery Saver reported | ✓ | ✓ | — | — | — | n/a |
| Signal retry after HTTP 429; ntfy 5xx and network retries | ✓ | ✓ | ✓ real ntfy | — | — | — |
| R0.7 capabilities (consent, check-in, Stop, scope, revocation, journal, resume, preventive copy, desktop app) | ✓ unchanged | ✓ | ✓ | — | — | — |
| Desktop app: fallback option, instant and fast facts | ✓ | — | ✓ Chromium, 11 captures | n/a | — (macOS) | — |
| Mac acceptance kit R0.8 | ✓ | bash syntax | ✓ 9/9 rehearsed | n/a | — | — |

## Results

| Check | R0.7 | R0.8 | Record |
|---|---|---|---|
| Go vet and full suite (`-short`) | 62 pass, 6 skip | 76 pass, 10 skip (environment-gated simulations, run separately below), 0 failures | [go.tsv](results/go.tsv) |
| Go race detector (`-short`) | 0 races | 0 races, after fixing one test-only race | [race.txt](results/race.txt) |
| Android unit and Robolectric (debug) | 64/64 | 68/68 (4 new `AvailabilityTest`) | [android.tsv](results/android.tsv) |
| Android lint (debug) | 0 issues | 0 issues, after the fixes below | — |
| Manifest policy | pass | Debug: one exported UnifiedPush receiver with exactly the four connector actions, one exported `RaiseService`, distributor `<queries>`. Release: unchanged R0.6 permission set and none of these. | [debug](results/android-policy-debug.txt) · [release](results/android-policy-release.txt) |
| Debug APK | v2, 16 KiB aligned | v2, 16 KiB aligned, same signer and package as R0.7, version code 8 | [Provenance](PROVENANCE.md) |
| Renders | 36 states × 5 | 38 states × 5; 46 new or changed preserved | [Android gallery](gallery/android/README.md) |
| Desktop app | 11 captures, 403 checks pass | 11 captures. Unnamed visible controls 0. No token, wrong token and foreign Origin all return 403. | [Desktop gallery](gallery/desktop/README.md) · [log](results/desktop-capture.txt) |
| Real ntfy server (loopback) | 3/3, connect 106–109 ms | 3/3 twice, connect 133–139 ms | [real-ntfy.txt](results/real-ntfy.txt) |
| Real ntfy fallback (5 MiB + 20 × 8 KiB, UDP-blocked phone) | n/a | pass, 160.2 s, with 5 s pacing | [real-ntfy.txt](results/real-ntfy.txt) |
| Kit command lines (simulated phone, real ntfy) | 7/7 | 9/9 (adds fallback still prefers direct, forget notices kept for 30 days) | [rehearsal.txt](results/rehearsal.txt) |

### Network matrix, mailbox signalling

Same harness and parameters as R0.7: one trial per cell, 4 MiB, 50 ms one-way delay, 250 ms mailbox delay, 75 s budget. "Connect" is from request to the first authenticated byte, including the simulated phone's check-in. `v6-fw` means an IPv6 address behind a stateful firewall that admits replies to outbound traffic, the usual home and carrier default. In failing cells the harness stops the job at the budget, which is why the CSV reason reads "paused on this computer". [CSV](results/r08.csv) · [log](results/r08-sim.txt)

| Phone | Mac | R0.7 | R0.8 IPv4 only | R0.8 + Mac port mapping | R0.8 + IPv6 both ends | R0.8 mailbox fallback (owner allowed) |
|---|---|---|---|---|---|---|
| port-restricted | port-restricted | ✓ 3.37 s | ✓ 3.37 s | ✓ 3.81 s | ✓ 2.86 s | not needed |
| CGNAT endpoint-independent | port-restricted | ✓ 3.36 s | ✓ 3.36 s | ✓ 3.82 s | ✓ 2.86 s | not needed |
| full cone | symmetric | ✓ 3.36 s | ✓ 3.36 s | not run | ✓ 3.06 s | not needed |
| open | symmetric | ✓ 2.86 s | ✓ 2.86 s | not run | ✓ 2.86 s | not needed |
| symmetric | port-restricted | ✗ | ✗ | **✓ 3.81 s** | **✓ 2.86 s** | ✓ small files, 50 s |
| CGNAT symmetric | port-restricted | ✗ | ✗ | **✓ 3.82 s** | **✓ 2.86 s** | ✓ small files, 50 s |
| double NAT, symmetric outer | double NAT | ✗ | ✗ | ✗ (router has no public address) | **✓ 2.86 s** | ✓ small files, 50 s |
| UDP blocked | port-restricted | ✗ | ✗ | ✗ | ✗ (UDP6 blocked too) | ✓ small files, 50 s |
| **Direct success** | | **4/8** | **4/8** | **4/6 run** | **7/8** | **4/4 of the failing cells** |

The exact R0.7 cells give the same 4/8 with IPv4 only. R0.8 does not change IPv4-only outcomes without help from the router. The gains come from IPv6 when both networks offer it, from port mapping when the Mac's router offers it and has a public IPv4 address, and from the fallback when the owner allows it.

Additional cells and focused tests:

| Test | Result |
|---|---|
| IPv6-only phone (no IPv4) → dual-stack Mac | ✓ 2.81 s, `host/host/ipv6` |
| IPv6-only phone → IPv4-only Mac | ✗ (NAT64 not modelled; needs a real carrier) |
| CGNAT symmetric phone with IPv6 → IPv4-only double-NAT Mac | ✗ |
| CGNAT symmetric phone → double-NAT Mac, open IPv6 on both | ✓ 2.86 s |
| `TestR08MapperCandidates`: same cell without and with the mapper | ✗ without, ✓ with (`host/prflx`) |
| `TestR08UDPBlockedOverTCP`: UDP-blocked phone, Mac passive TCP, loopback | ✓ 1157 ms, 160 MiB/s, `host/prflx/tcp` |
| `TestR08Fallback` with the owner's consent missing | ✗ as designed, reason "the phone's owner has not allowed the mailbox fallback" |
| `TestR08TimeToFirstFile` (interval scaled to 6 s) | scheduled 5.06 s, push wake 7 ms with 1 wake sent |
| `TestR08ForgetOutlivesCache` | pass |

Fallback runs carried 4 MiB plus 10 × 20 KiB through the in-memory mailbox with pacing off (about 50 s each) and 5 MiB plus 20 × 8 KiB through the real ntfy server with 5 s pacing (160 s).

### R0.7 and R0.8 side by side

| Measure | R0.7 | R0.8 | Evidence class |
|---|---|---|---|
| Direct success, exact R0.7 cells | 4/8 | 4/8 IPv4 only · 6/8 taking the better of the IPv4 and port-mapping runs per cell · 7/8 with IPv6 | Simulation |
| Any recovery of small files on those cells | 4/8 | 8/8 when the owner allows the fallback | Simulation |
| Time to availability, unplugged | next 15-minute check-in (15–20 min) | same, or seconds with instant wake | Design and in-process test |
| Time to availability, charging | 15–20 min | about 5 min | Design; quota rule source-verified |
| Time to first file after the phone answers | 2.9–3.4 s (4 MiB total) | 2.8–3.8 s direct; about 50 s small-file fallback | Simulation |
| Throughput, 64 MiB clean | 92 MiB/s | 95.1 MiB/s | Simulation (loopback-speed) |
| 400 small files | 1.7 s | 1.71 s | Simulation |
| 2 % loss, 16 MiB | 99 s | 91.9 s | Simulation |
| 4 Mbit/s, 8 MiB | 19.7 s | 19.7 s | Simulation |
| Phone link down 20 s | 62 s, resumed | 61.9 s, resumed | Simulation |
| Wi-Fi → carrier NAT | 23.6 s, resumed | 23.6 s, resumed | Simulation |
| Mailbox outage when asked | 8.6 s | 8.6 s | Simulation |
| Interruption recovery | 7/7 | 7/7 | Simulation |
| CPU and heap per recovery (both ends in one test process) | not recorded | 4 MiB cells: CPU 131–314 ms, heap 4.5–14.5 MiB. 64 MiB: CPU 1748 ms, heap 9.1 MiB. Fallback: 229–251 ms, heap ≤ 36 MiB. | Host measurement |
| Idle check-in cost | 1 GET, about 730 B down, about 330 B up | 1 GET, 733 B down measured, about 334 B up estimated | Real ntfy, loopback |
| Battery on a phone | not measured | not measured. Estimated: unchanged when unplugged; fast checks only while charging; one extra check-in per wake. | Estimate |
| Required infrastructure | ntfy.sh, public STUN | the same | — |
| Optional infrastructure | none | Mac's own router (port mapping), ntfy app and its push server (wake), ntfy.sh attachments (fallback) | — |
| Expenditure | ₹0 | ₹0, no account, card or deployment | By construction |

The 2 % loss time varies run to run on vnet; the 7 s difference is not a tuned improvement.

### Defects found and fixed during qualification

* The fake router in the port-mapping tests read a shared field without a lock; the race detector found it. Test-only.
* Back-to-back rehearsal groups from one address exhausted ntfy's 60-request burst, and an ICE signal post failed with HTTP 429. `MailboxSignaler.Send` now retries 429 up to four times, waiting at most 10 s each.
* The real ntfy server returned HTTP 500 "database table is locked" during fallback attachment reads (first record in [r08.csv](results/r08.csv), reason "no request"). Fetch now retries 5xx and network errors three times, like Post. The qualification server now uses a cache file, as ntfy.sh does.
* A fallback job without the phone's consent ended with an unclear reason. It now says the owner has not allowed it.
* Fallback chunks posted without pacing hit the request burst. Chunks are now spaced 5 s apart (`FbGap`).
* Security review: a failed wake post returned Go's URL error, which contains the push endpoint, into the Mac's log. Errors now omit the URL (`TestSendErrorHidesEndpoint`, which fails on the earlier code). `--mode devices` now reports only that a wake endpoint is set.
* Lint flagged the exported UnifiedPush receiver and raise service. Both must accept any distributor (AND_3), so the warnings are acknowledged in the debug manifest with the reason. An unused duplicate string was removed.
* Two checks were missing for the fallback: attachment rejection cases (`TestFileAttachmentRejections`) and budgets (`TestFallbackBudget`). Both added.
* Gradle served cached render results, so changed screens kept old images. Renders were regenerated with `--rerun`.

### Not run, and why

| Test | Reason |
|---|---|
| Emulator: JobScheduler, charging constraint, expedited jobs in Doze, reboot, Keystore | No `/dev/kvm`. Robolectric checks job shape only. |
| UnifiedPush with the real ntfy app | No device. The protocol follows AND_3 @eaa0fc5 and the encryption reproduces the RFC 8291 test vector. |
| Physical Android, battery, OEM sleeping lists | No device. The kit records owner observations. |
| macOS: Keychain helper, Gatekeeper, `caffeinate`, router port mapping on a real router | No Mac and no router. Darwin binaries were cross-compiled and checked as Mach-O arm64. |
| Real IPv6, NAT64, carriers, captive portals | Host IPv6 disabled, no independent networks. |
| ICE-TCP across NAT | vnet does not support TCP (`ErrNotSupported` in pion transport v5.1.7). Loopback only. |
| ntfy.sh and any public network | Egress allows package mirrors and GitHub only. The same server software ran locally with ntfy.sh's published limits. |

## Broken-phone and offline expectations

Assumes ongoing recovery is on and battery use is Unrestricted. Without Unrestricted, scheduled checks may wait for an Android maintenance window, possibly hours.

| Situation | What happens | Phone action needed |
|---|---|---|
| Online, locked, in a pocket | Next check-in answers; within seconds with instant wake, about 5 min while charging, 15–20 min otherwise. A notification with Stop shows while copying. | None |
| Broken touch or black screen, powered and online | Same. Stop needs a working screen. | None |
| Restarted, not yet unlocked | Credential-encrypted storage stays locked. No check-in, no wake. | One unlock |
| Restarted and unlocked once | Persisted jobs and the wake registration resume. | None |
| Force-stopped | Android cancels jobs and blocks broadcasts until Companion is opened. | Open Companion once |
| Offline or switched off | Request waits up to three days. | Restore power and network |
| Turned off, removed or re-consented while a request waits | The old request is never served (`Since` check); instant wake is unregistered on turn-off and removal. | — |
| Phone on a network with no direct path | With fallback allowed on both sides, small files arrive through the mailbox, about 16 MiB per 3 h; files over 64 MiB wait. Otherwise the Mac explains. | None, or change network |
| Battery under 30 % and not charging | Recovery still works; preventive copies wait. | None |
| Mac lost or stolen | Remove computer on the phone, or send the emergency stop code from any computer. | Code use only |
