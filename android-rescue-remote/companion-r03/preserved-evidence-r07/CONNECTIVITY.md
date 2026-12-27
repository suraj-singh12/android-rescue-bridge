# R0.7 · internet connectivity at ₹0

27 December 2026. Research, decision, verified costs and unsupported scenarios. [Qualification](QUALIFICATION.md) · [Security](SECURITY.md) · [Decisions D-47–D-55](../docs/DECISIONS.md)

## Five separate problems

| Problem | R0.6 | R0.7 implementation |
|---|---|---|
| Discovery and availability | None. The owner opened a 30-minute window on the phone. | The phone checks in through a sealed public mailbox. It reports encrypted presence about hourly, so the Mac shows online, offline, paused, restricted and last seen. |
| Connection signalling | A local listener, or two messages copied by hand | ICE offers and answers travel through the same mailbox, sealed per pairing. No hand copying, IP address, port forwarding or relay URL. |
| Direct data transport | ICE + pinned QUIC | Unchanged ICE + QUIC (D-23). Mailbox signalling allows a fresh offer on every reconnect, so network changes no longer need a new request. |
| Fallback transport | Local relay on the same private network only | **None on the internet.** No free service is permitted for relaying file data without an account. The local test listener stays available for LAN tests only. |
| Deferred recovery | None | Requests wait in the mailbox and are re-posted hourly for up to three days. The phone answers at its next check-in. A persistent journal resumes partial files. |

## Candidates compared

Criteria from the brief: cross-network reliability, Android compatibility, account needs, free-tier limits and permitted use, metadata exposure, battery and bandwidth, maintenance and risk of billing. "Fetched" sources were read on 27 December 2026 at the commit shown. Pages that returned HTTP 403 to this environment are marked; their content was taken from search summaries and the corroborating open source.

| Candidate | Role | Account or card | Terms for this use | Metadata seen by operator | Decision |
|---|---|---|---|---|---|
| **ntfy.sh** public server ([terms @668bd34](https://github.com/binwiederhier/ntfy/blob/668bd3434917a168832fd9dcb4a3e74c265ee3eb/docs/terms.md), [privacy @2b1881e](https://github.com/binwiederhier/ntfy/blob/2b1881e6f849b03009c05b218f9d470b9ea9c6f2/docs/privacy.md), [limits @d161f29](https://github.com/binwiederhier/ntfy/blob/d161f291be8e4bba71e7e99726b343ef633018a0/docs/config.md)) | Mailbox for presence, requests and ICE signalling | None. The terms allow use without an account, subject to rate limits. | Topic names are public and act as passwords. Users must not circumvent rate limits or load the service unreasonably. It is best effort with no delivery guarantee, and not for critical alerts. Small messages between one's own devices fit the described pub-sub use. | IP address, time, topic, message size and user agent are logged. Messages are cached for 12 hours and kept in backups for up to 14 days. | **Selected** as default, with no file data and well under limits. Self-hosted or other ntfy-compatible servers can be configured (up to three, used together). |
| Nostr public relays ([NIP-78 @6aeea60](https://github.com/nostr-protocol/nips/blob/6aeea6093786644e892dd2869fa5b642fddd271d/78.md)) | Alternative mailbox | None (key pair) | NIP-78 asks relays to require NIP-42 AUTH and serve app data only to its author. Policies differ per relay. Retention is undefined. | Relay sees pubkeys, times and IPs | Not implemented. It needs secp256k1 Schnorr signing and per-relay policy checks for little gain over ntfy. A candidate for a second operator later. |
| Firebase Cloud Messaging | Instant wake of a dozing phone | Owner Firebase project (Google account, no card on the Spark plan) | Permitted, but needs owner infrastructure and the Play services SDK | Google sees tokens and timing | Not implemented. This milestone may not create accounts. It is the documented next step if near-instant wake is required ([one-time owner setup](#what-would-improve-it)). |
| UnifiedPush via the ntfy Android app | Instant wake without Google | None | Distributor app required on the phone | ntfy operator | Not implemented. It adds a second app and a broadcast receiver; the receiver policy check forbids receivers. |
| Cloudflare TURN / Workers | File fallback | Account. TURN is metered after 1,000 GB ([R0.6 record](../preserved-evidence-r06/QUALIFICATION.md#0-comparison-and-evidence)). | Permission to relay files unverified (G2) | Cloudflare | **Rejected** (billing exposure, account, unverified terms). Deployment stays disabled. |
| Public STUN (Cloudflare, Google) | Address discovery for ICE | None | Discovery only, unchanged since R0.3 | Public address and timing | Kept |
| Tailscale DERP, iroh relays, Syncthing relays | Relaying | Account or protocol-specific | No general entitlement to relay this protocol ([R0.6 record](../preserved-evidence-r06/QUALIFICATION.md#0-comparison-and-evidence)) | — | Rejected, as in R0.6 |
| UPnP-IGD, NAT-PMP or PCP port mapping on the Mac's router | Raise direct success when the phone is behind symmetric CGNAT | None | Owner's own router | None external | **Not implemented this round.** It helps only when the router offers it and has a public IPv4 address. Recorded as the next connectivity improvement (R7-3). |

Android background rules were checked against current documentation and the AOSP source at [frameworks/base @1cdfff5](https://github.com/aosp-mirror/platform_frameworks_base/tree/1cdfff555f4a21f71ccc978290e2e212e2f8b168), because developer.android.com returned HTTP 403 here.

* Starting a foreground service from the background ([restrictions](https://developer.android.com/develop/background-work/services/fgs/restrictions-bg-start), 403) is exempt when the user turns battery optimisation off for the app. `ActivityManagerService.isAllowlistedForFgsStartLOSP` returns true for the device-idle "except idle" allowlist, which includes user-allowlisted apps. Otherwise Companion hosts the visible window inside the job.
* JobScheduler runs jobs of user-allowlisted apps during Doze (`DeviceIdleJobsController.updateTaskStateLocked`). Such apps sit in the EXEMPTED standby bucket (`AppStandbyController.getAppMinBucket`). Without the allowlist, Doze defers checks to maintenance windows, which can be hours apart, and the rare bucket allows about [10 minutes of jobs per 24 hours](https://developer.android.com/topic/performance/power/power-details).
* Persisted jobs (`setPersisted`) need `RECEIVE_BOOT_COMPLETED` and are restored after reboot. Companion is not direct-boot aware, so the first check-in waits for the first unlock. Android 15 forbids dataSync foreground starts from `BOOT_COMPLETED` (`FGS_BOOT_COMPLETED_RESTRICTIONS`); R0.7 has no boot receiver.
* Android 16 applies job runtime quotas even while a foreground service runs ([behaviour changes](https://developer.android.com/about/versions/16/behavior-changes-all)). Check-ins take well under a second of network time. Serving runs in a dataSync foreground service where allowed (6 h/24 h limit on Android 15+, handled by `onTimeout`).
* Exact alarms need `SCHEDULE_EXACT_ALARM`, denied by default from Android 14 ([change](https://developer.android.com/about/versions/14/changes/schedule-exact-alarms)). They are not used.

## Measured and estimated cost

All measured on loopback against the open-source ntfy server v2.39.0 (`052c9669`) configured with ntfy.sh's published limits: 250 messages per visitor per day, 60-request burst refilled one per 5 s, 4 KiB message body, 12-hour cache. [Raw results](results/real-ntfy.txt).

| Item | Value | Source |
|---|---|---|
| Idle check-in | 1 HTTP GET; about 730 B down measured, about 330 B up estimated from request line and headers; 0.45 ms on loopback | Measured, 24 check-ins |
| Presence report | 1 POST at most hourly, or on a state change | Measured: 1 post in 24 rapid checks with hourly spacing |
| One recovery | About 5 messages (request, serving, offer, answer, done), plus 2 per reconnect | Measured: 18 of 250 messages for three full recoveries and probes |
| Messages per idle day | About 24 presence plus 24 hourly re-posts while a request waits | Design (D-49) |
| Requests per idle day | About 96 at the 15-minute schedule | Design |
| Data per idle day over the internet | About 0.5–1 MB including TLS handshakes (one handshake per check-in) | Estimate, not measured on a public network |
| Expenditure | ₹0. No account, card, trial, deployment or paid service. | Verified by construction |

The 60-request burst is the tightest limit. Bursty use (many quick retries or simultaneous app windows) can briefly receive HTTP 429; the code honours `Retry-After` and backs off. ntfy.sh may also ban abusive IPs, so the client never polls faster than the schedule.

## Which networks work

From the virtual NAT matrix (single trials, 4 MiB, 50 ms delay, 250 ms mailbox latency). [Data](results/r07.csv).

| Phone | Mac | Result |
|---|---|---|
| Home router (port-restricted) | Home router | Direct, 3.4 s from request to complete |
| Mobile carrier NAT, endpoint-independent | Home router | Direct |
| Full-cone or public address | Symmetric | Direct |
| Public IPv4 (open) | Symmetric | Direct |
| Symmetric NAT or symmetric carrier NAT | Home router | **No path** |
| Double NAT with symmetric outer | Double NAT | **No path** |
| UDP blocked | any | **No path** |

**Unsupported today:** both sides behind address-dependent (symmetric) mapping, any side with UDP blocked, captive portals, and networks that block ntfy.sh. In these cases the phone still checks in and the Mac shows "no direct path between these networks"; recovery waits until either device changes network. IPv6, real carriers and real home routers have **not** been tested (no independent internet in this environment).

## What would improve it

1. **Port mapping on the Mac (R7-3).** NAT-PMP, PCP or UPnP on the home router gives the Mac a stable public endpoint, which defeats a symmetric phone NAT if the router has a public IPv4 address. Local code only; no account.
2. **Near-instant wake (owner infrastructure, optional).** The owner creates a free Firebase project with no card, or installs a UnifiedPush distributor. Companion would then start checking within seconds of a request instead of at the next 15-minute check-in. This milestone did not create accounts, so it is documented and not built.
3. **File fallback.** Only an operator who explicitly permits relaying file data at zero cost with a hard cut-off would qualify. None was found. Keep public fallback disabled (G2–G4).
