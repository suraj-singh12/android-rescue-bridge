# R0.8 · internet reliability and faster availability at ₹0

28 December 2026. Root causes of the R0.7 failures, options compared, the three prototypes built, wake options, costs and the remaining unsupported networks. [Qualification](QUALIFICATION.md) · [Security](SECURITY.md) · [Decisions D-56–D-63](../docs/DECISIONS.md) · [R0.7 record](../preserved-evidence-r07/CONNECTIVITY.md)

## Why R0.7 failed

Each failing R0.7 cell was rerun with ICE pair statistics on both sides (`ARR_DIAG=1 go test -run TestDiagnoseCells ./internal/netsim`). [Sanitised output](results/r07-failure-diagnosis.txt) (documentation address ranges only).

| Cell | What the statistics show | Root cause |
|---|---|---|
| Symmetric phone → port-restricted Mac | Every pair: `req_sent=8`, `resp_recv=0`, `req_recv=0`, state failed. No peer-reflexive candidate learned on either side. | The phone's NAT gives a new external port for each destination, so the address STUN reported to the phone is not the one the Mac sees. The Mac's port-restricted NAT drops packets from the unknown port. Neither side can learn the other's real mapping. |
| Symmetric carrier NAT phone → port-restricted Mac | Same pattern | Same cause, at the carrier |
| Double NAT with symmetric outer → double NAT | Same pattern | Same cause; the Mac's router also has no public address |
| UDP-blocked phone → any | Phone gathers only a host candidate (STUN fails); all pairs fail | No UDP leaves the network, so no UDP path can exist |

Two conclusions follow. Better IPv4 hole punching cannot fix these cells by itself: one side needs an endpoint that does not depend on the destination. That can be a global IPv6 address, a port mapped on a router with a public address, a TCP listener the other side can reach, or a store-and-forward path.

## Options evaluated

Criteria from the brief: does it fix a diagnosed cause, account or billing need, permitted use, metadata exposure, battery and bandwidth, Android compatibility, maintenance. Sources were read on 27–28 December 2026 at the commit shown.

| Option | Fixes | Account or cost | Decision |
|---|---|---|---|
| **IPv6 / dual-stack ICE** | Symmetric and CGNAT IPv4 when both networks have IPv6. Many mobile carriers and home fibre routers now hand out IPv6 (not measured here). Stateful firewalls admit simultaneous outbound packets, so host-to-host works. | None | **Prototype 1, built.** Gather UDP6 (and TCP6 when TCP is on); rank srflx/prflx, then global IPv6 host (not ULA), then IPv4 host. |
| **Mac router port mapping** (PCP [RFC 6887](https://www.rfc-editor.org/rfc/rfc6887), NAT-PMP [RFC 6886](https://www.rfc-editor.org/rfc/rfc6886), UPnP IGD) | Symmetric phone NAT, when the Mac's router supports one of them and has a public IPv4 address | None; owner's own router | **Prototype 2, built**, Mac only. Phones on carrier networks never get mappings. |
| **ICE-TCP** (RFC 6544 style, pion `TCPMux`) | UDP-blocked phone, when the Mac is reachable on TCP (port mapping or public address) | None | **Built with prototype 2.** Loopback-verified only. |
| **Owner-authorised store-and-forward** through ntfy attachments ([publish.md @d161f29](https://github.com/binwiederhier/ntfy/blob/d161f291be8e4bba71e7e99726b343ef633018a0/docs/publish.md), [config.md @cf43366](https://github.com/binwiederhier/ntfy/blob/cf43366c70c33e63ef145a9478cef8b8929605de/docs/config.md), [terms @668bd34](https://github.com/binwiederhier/ntfy/blob/668bd3434917a168832fd9dcb4a3e74c265ee3eb/docs/terms.md)) | Every remaining cell, for small files only | None. ntfy.sh's published attachment feature, used within its limits. | **Prototype 3, built**, off by default, needs both the phone owner's consent and the job flag |
| Connection migration | Network changes (already handled by fresh offers and resume) | — | No change needed: 7/7 resilience, network change resumes in 23.6 s |
| ICE restarts, more STUN servers, aggressive port prediction | Not the diagnosed cause; port prediction against symmetric NAT is unreliable and adds traffic | — | Not built |
| Cloudflare TURN or Workers relay | All cells | Account; TURN metered after 1,000 GB; permission to relay files unverified | Rejected (account, billing exposure, terms) |
| Public TURN lists, Tailscale DERP, iroh, Syncthing relays | All cells | No entitlement to relay this traffic | Rejected (terms) |
| Nostr relays | Mailbox only | None | Rejected again (R0.7 reasons; does not carry files) |
| Disguising traffic (TCP 443 masquerade, domain fronting) | Restrictive firewalls | — | Excluded by the brief |

## The three prototypes

### 1. Dual-stack ICE

`transport` gathers `udp6` (and `tcp6` with TCP) on real adapters and, in simulations, when the virtual network exposes IPv6 (`netsim.Net.HasIPv6`). `icequic.TrimOffer` keeps the offer under the mailbox's 4 KiB limit and orders candidates: server and peer reflexive, then global IPv6 host (unique-local excluded), then IPv4 host, then others, with duplicates removed. Measured: 7/8 R0.7 cells connect when both ends have IPv6 behind ordinary stateful firewalls, in 2.86–3.06 s total. An IPv6-only phone reaches a dual-stack Mac. An IPv6-only phone cannot reach an IPv4-only Mac (that needs NAT64, not modelled).

### 2. Port mapping and ICE-TCP on the Mac

`internal/portmap` implements PCP with NAT-PMP fallback and UPnP IGD using the standard library. Probes run in parallel and give up after about 2.5 s when no router answers, then back off for 5 minutes. Only the Mac's private IPv4 host candidates are mapped, through its own default gateway, during a recovery window; mappings are deleted when the window ends (lifetime one hour if deletion fails). A returned external address is ignored if it is private, CGNAT (100.64.0.0/10), loopback or link-local, because then the router itself sits behind another NAT. The mapped address is offered as an extra candidate. Measured: symmetric and symmetric-CGNAT phones connect in about 3.8 s (`srflx/prflx`). Double NAT on the Mac side and UDP-blocked phones still fail. 

When port mapping is on (the default; `--no-portmap` turns both off), the Mac also opens a passive `TCPMux` per window and the phone uses active TCP candidates. A UDP-blocked phone then connects if it can reach the Mac's TCP port, which needs port mapping or a public address. Loopback: 1157 ms, 160 MiB/s, path `host/prflx/tcp`.

### 3. Mailbox fallback for small files

When no direct path forms in a serving window, and only if the phone's consent includes "Allow slow fallback" and the Mac's job was started with the fallback option, the Mac asks for a listing and then files by mailbox. The phone encrypts each chunk (AES-256-GCM key derived as "arr-r08 attachment key v1", additional data binding the job and a label of scope, path and offset), signs the ciphertext's SHA-256 in the sealed message and uploads the chunk as an ntfy attachment. The Mac verifies, reassembles, checks the final hash and publishes without overwriting, exactly like a direct copy.

| Limit (phone-enforced) | Value | ntfy.sh limit it respects |
|---|---|---|
| Chunk | 1.5 MiB plaintext | 2 MB per attachment |
| Per 3 hours | 16 MiB | 20 MB stored per visitor, 3 h expiry |
| Per day | 96 MiB and 120 messages | 200 MB bandwidth, 250 messages |
| Largest file | 64 MiB; larger files wait for a direct path | — |
| Pacing | one chunk every 5 s | 60-request burst, one per 5 s refill |

Measured: 4/4 previously failing cells recover 4 MiB plus 10 small files in about 50 s on the in-memory mailbox, and 5 MiB plus 20 small files in 160 s through the real ntfy server. Without the phone's consent the job ends with a clear reason. ntfy.sh's terms forbid circumventing rate limits; the budgets stay under the published limits and the client never parallelises uploads. At about 16 MiB per 3 hours this is for documents and a few photos, not videos.

## Faster availability

| Option | Wake time | Account | Android cost | Decision |
|---|---|---|---|---|
| R0.7 15-minute persisted job | 15–20 min (hours when optimised and idle) | None | Lowest | Kept as the baseline |
| **Fast checks while charging** | about 5 min | None | No job quota while charging (AOSP [`QuotaController.isQuotaFreeLocked`](https://github.com/aosp-mirror/platform_frameworks_base/blob/1cdfff555f4a21f71ccc978290e2e212e2f8b168/apex/jobscheduler/service/java/com/android/server/job/controllers/QuotaController.java)); battery not drawn | **Built**, automatic |
| **UnifiedPush through the ntfy app** ([AND_3 @eaa0fc5](https://github.com/UnifiedPush/specifications/blob/eaa0fc50c3dd37c4937da1161abeaf2d50f96760/specifications/android.md), 2025-05-06) | seconds | None (free app, uses ntfy.sh by default) | The ntfy app keeps its own connection; Companion runs only when woken | **Built**, optional, off by default |
| Firebase Cloud Messaging | seconds | Owner's Google account and Firebase project, Play services SDK | Lowest | Rejected for this milestone: needs an account and a proprietary SDK |
| Exact alarms | minutes | None | `SCHEDULE_EXACT_ALARM` denied by default on Android 14+ | Rejected |
| Resident foreground service | instant | None | Constant notification and battery | Rejected (invariant) |

A wake carries no instruction. The Mac sends the one-byte payload `w`, encrypted per [RFC 8291](https://www.rfc-editor.org/rfc/rfc8291) (`internal/wakepush`; the [test vector @ffc7521](https://github.com/webpush-wg/webpush-encryption/tree/ffc7521ea77ff38e4da6a64e1882f5499615cf05) is reproduced byte for byte), with a TTL bounded by the request's validity. On a delivery with the right registration token Companion runs its normal authenticated check-in: as a visible foreground service while the distributor has raised it, otherwise as an expedited job, which Android runs even in Doze (AOSP [`JobStatus.canRunInDoze`](https://github.com/aosp-mirror/platform_frameworks_base/blob/1cdfff555f4a21f71ccc978290e2e212e2f8b168/apex/jobscheduler/service/java/com/android/server/job/controllers/JobStatus.java)). Wakes within 30 s of each other are merged. The Mac learns the push endpoint only from a sealed check-in message.

In-process measurement with the check interval scaled to 6 s: first file 5.06 s after the request without wake, 7 ms with one wake. On a real phone the wake adds the distributor's delivery time and the check-in round trip.

## Measured and estimated cost

Against the open-source ntfy server v2.39.0 on loopback with ntfy.sh's published limits. [Raw](results/real-ntfy.txt).

| Item | Value | Source |
|---|---|---|
| Idle check-in | 1 GET, 733 B down measured, about 334 B up estimated, 1.04 ms on loopback | 24 check-ins |
| Presence | about 4 messages per idle day in this run, at most hourly | Measured |
| One direct recovery | about 5 messages plus 2 per reconnect, plus one wake if enabled | Measured |
| Fallback | up to 120 messages and 96 MiB per day, only for jobs that use it | Design limits |
| Forget notices | 30 pre-sealed messages, reposted every 6 hours while kept | Design |
| Fast checks | up to 12 GETs per hour, only while charging | Design |
| Expenditure | ₹0 | By construction |

**Shared public address.** ntfy counts limits per visitor IP. A phone and Mac on the same home network share one budget, and rapid repeated tests from one address produced HTTP 429 here. The client honours `Retry-After`, retries ICE signals up to four times and never polls faster than its schedule.

## Supported and unsupported networks

| Phone network | Mac network | Expected result |
|---|---|---|
| Home router, endpoint-independent carrier NAT | Home router | Direct (as R0.7) |
| Any, with IPv6 | Any, with IPv6 | Direct over IPv6 (new) |
| Symmetric or symmetric carrier NAT | Home router with PCP, NAT-PMP or UPnP and a public IPv4 address | Direct through the mapped port (new) |
| UDP blocked | Mac reachable on TCP (mapped or public) | Direct over TCP (new; loopback only) |
| Double NAT with symmetric outer, no IPv6 | Double NAT | **No direct path.** Small files by fallback if allowed. |
| UDP blocked, no IPv6 | Mac without a mapped TCP port | **No direct path.** Small files by fallback if allowed. |
| Symmetric carrier NAT with IPv6 | IPv4-only Mac behind double NAT | **No direct path.** Small files by fallback if allowed. |
| IPv6-only (NAT64) | IPv4-only | Untested; expected to fail direct |
| Network that blocks ntfy.sh, or a captive portal | any | Nothing works until the network changes |

The exact remaining blocker: when neither side has IPv6, the Mac's router cannot map a public port, and the phone's network uses symmetric mapping or blocks UDP, there is no permitted zero-cost relay for file data. Only the slow small-file fallback helps; large files wait until either device changes network. Real carriers, real routers, IPv6 and NAT64 are **untested** here.
