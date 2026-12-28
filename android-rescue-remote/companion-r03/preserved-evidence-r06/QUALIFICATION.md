# R0.6 · what works, what remains open

27 December 2026 · synthetic qualification on Linux amd64. [Build identity](PROVENANCE.md) · [Security review](SECURITY.md) · [Owner procedure](../docs/PHYSICAL_ACCEPTANCE.md)

## Observation boundaries

| Class | Observed | Limits |
|---|---|---|
| Source inspection | Prior work, lifecycle, pins, permission policy, listener, storage, Mac packaging and focused security review | No independent audit. Original repair attachments unavailable. |
| Automated | Go vet, 38 top-level tests (48 including subtests) in ordinary and race runs, then two additional mobile binding tests under race. 51 Android unit/render tests, lint clean, merged manifest policy passed. APK signature and alignment verified. | [Go](results/go.tsv), [race](results/race.tsv), [additional mobile](results/mobile-modes.txt), [Android](results/android.txt), [policy](results/android-policy.txt). Packages without tests excluded. |
| Host execution | Local workerd, Node, real Go endpoints, synthetic content, forced relay with 16 s decision, code excluded, port collision and restart, mock ADB reuse and checkpoint isolation. | [Runner](results/acceptance.txt), [host rehearsal](results/host.md). Bash and Node syntax passed. No Darwin binary or Swift execution here. |
| Simulation | Private-message exchange over loopback and port-restricted virtual networks at 50 ms configured one-way delay. Separate virtual NAT and interruption suites below. | No public rendezvous or file relay exercised. Virtual cases are single trials. |
| Android graphics | 135 native Robolectric renders of the real activities at API 36 across five configurations, including dark and 150% text. Reviewed representative screens. | [Browse](gallery/README.md). No emulator, real TalkBack, system IME, power, Keystore or physical rotation qualification. |
| Physical | [Owner's R0.5 observations](R05-PHYSICAL.md) only | R0.6 physical, macOS privacy prompts, Keychain, Samsung battery restrictions and walkthrough recording unavailable. |
| Independent internet | **Zero verified runs** | No claim of real Wi-Fi ↔ cellular, cellular ↔ cellular, IPv6, different homes, carriers or cities. |

## Defects and checks

Real elapsed seconds, identical host approval harness on the R0.5 sources and with the fix. The six delays run concurrently in isolated sessions. Default regression runs scale time down. [Before](results/baseline-delays.txt) · [after](results/after-delays.txt)

| Planned | 5 | 10 | 15 | 30 | 60 | 90 |
|---|---|---|---|---|---|---|
| R0.5 | pass 5.11 | pass 10.04 | closed 12.51 | closed 12.51 | closed 12.51 | closed 12.52 |
| R0.6 | pass 5.04 | pass 10.05 | pass 15.09 | pass 30.03 | pass 60.03 | pass 90.03 |

The desktop's initial pending read tripped the 10 s idle watchdog on a polling tick before the 120 s phone decision. Bound just that first response by the earlier of invite expiry and 125 s. Keep idle protection for handshake, data and reconnect. Separate tests cover denial, expiry, interruption, late approval and overlapping requests. This reproduces a plausible cause of the two failed physical runs. It cannot establish the phone's cause. Check A7 and A6 on the owner hardware.

Connection and listing errors now produce structured stage and reason. The runner creates a failure record for empty process output, marks dependent checks BLOCKED and shares only filtered metrics. The archive prefix is R06. Installed package and both copies of all 22 synthetic files must hash-match before reuse. Local checkpoints are scoped to build, fixtures and phone. One targeted retry invalidates only its own pass. No reboot or automatic uninstall. The listener checks private clients, strips untrusted headers, preserves both upgrade buffers, streams with backpressure and shuts down the workerd it owns. The local adapter uses the existing pinned Miniflare via its compatibility API. A fresh extraction installed its locked dependencies and passed local listener startup and teardown. No firewall modification.

Regression work also addressed lost relay budget errors at reconnect deadline, a zero-work download path and a timing-sensitive expiry assertion. On the Linux rehearsal, 23/23 synthetic requests verified, including 96 MiB at 49.9 MiB/s via local relay. The simulated phone reported 16.12 MiB peak RSS in that session. Stop ended the interrupted transfer in about a second with no partial publication. The five-second wait is a host check only. A no-interruption control correctly could not certify Wi-Fi recovery. No new 512 MiB hardware throughput, CPU, battery, real low-storage or extensive small-file profile. Preserve earlier benchmarks as historical.

## Connectivity decision

Keep ICE and pinned QUIC. Send two short-lived messages via an owner-selected private channel for direct assisted rescue. This replaces manual server setup for that path. STUN discovers mappings and cannot forward files. Both participants must be reachable in time. Direct mode has no server for exchanging new candidates after path loss. Retry with fresh messages. My Devices still needs a reachable local kit at its saved address and an active phone window. No automatic wake.

* [NAT matrix](results/nat.csv) used the existing signaled harness, 3 MiB per successful copy. Direct-only succeeded for port-restricted peers in 1.038 s. Five configurations involving symmetric NAT, simulated CGNAT or blocked UDP exhausted the roughly ten-second budget. Enabling local fallback connected 6/6, one direct and five relayed in 1.003–2.026 s. These are selected stress cases, not a population probability. The new two-message path was tested separately.
* [Interruption matrix](results/resilience.csv) verified 8/8 synthetic 8 MiB transfers. A two-second blackout stayed connected. A 15-second blackout resumed at byte 2,031,616. Simulated changes with a callback completed in 6.05–6.17 s versus 11.41–12.26 s without. A relay cut resumed at byte 65,536. A twelve-second relay blackhole recovered with a zero offset. A verified retry does not always save bytes. Positive-offset resume is required for physical A5.
* UDP4 and UDP6 gathering is enabled on physical interfaces. IPv6-only/NAT64, long message delivery, restrictive TCP proxies, captive portals, roaming, sleeping radios, high latency and Doze still need targeted field trials. Connection receipts and freshness matter more than an indicator. No relay-free algorithm guarantees reachability through two independently filtering networks.

### ₹0 comparison and evidence

Criteria are cross-network discovery, UDP-blocked fallback, authenticated read scope, Android availability, explicit permission for file traffic, no operator, card, billing or account creation. Provider repositories were checked at these revisions. Several live product and legal pages returned 403 in this environment. Platform references below are guidance for follow-up. No new terms or quota assurances are assumed.

| Option | Decision |
|---|---|
| [Cloudflare STUN and TURN FAQ](https://github.com/cloudflare/cloudflare-docs/blob/f49b5fc508f04a2397764b2a5e27b3d723f01464/src/content/docs/realtime/turn/faq.mdx) and [pricing](https://github.com/cloudflare/cloudflare-docs/blob/f49b5fc508f04a2397764b2a5e27b3d723f01464/src/content/docs/realtime/turn/index.mdx) | Free unlimited STUN is for discovery only. TURN is metered after 1,000 GB with usage pricing. Reject automatic exposure. The legacy mobile defaults also include Google STUN. Validate provider policies before broader distribution. |
| [Workers limits](https://github.com/cloudflare/cloudflare-docs/blob/f49b5fc508f04a2397764b2a5e27b3d723f01464/src/content/docs/workers/platform/limits.mdx) | Free request ceilings do not grant permission to run a file relay. No account, no deployment. G2–G4 and duration accounting remain open. Even a free signaling mailbox would not unblock restricted data paths. |
| [iroh](https://github.com/n0-computer/iroh/blob/8c8b4be4f95fda1309dbd78e74f050322cac2b6f/iroh/src/lib.rs) | Maintained NAT traversal with home relay and direct upgrade. No verified sustainable entitlement to public file relaying under these constraints. Keep the [existing controlled comparison](../docs/TRANSPORT_SELECTION.md). |
| [Tailscale DERP](https://github.com/tailscale/tailscale/blob/b3c6c81757947c70eb17104a2c5403dfbf3580a5/derp/README.md) | WireGuard-specific infrastructure. An existing permitted private routed network might help, subject to testing. No general public relay entitlement or new account. |
| [Syncthing relaying](https://github.com/syncthing/docs/blob/7cec241392ccefbf16e1ec0de8d8c084b7d0e604/users/relaying.rst), [folder roles](https://github.com/syncthing/docs/blob/7cec241392ccefbf16e1ec0de8d8c084b7d0e604/users/foldertypes.rst) and [untrusted storage](https://github.com/syncthing/docs/blob/7cec241392ccefbf16e1ec0de8d8c084b7d0e604/users/untrusted.rst) | Protocol-specific volunteer capacity. An explicit separate preventive copy to one's own encrypted Mac with retained versions improves post-damage recovery. A mirror can propagate deletion. No sync engine, cloud backup or third-party storage enabled. |

The sustainable present choice is direct best effort and a previously verified local copy. General fallback needs an authorised operator offering sustained traffic, documented permitted use, a hard zero-cost cutoff and no card, plus independent network trials. No such dependency was established here. A relay alone cannot wake a force-stopped phone.

## Damaged phone matrix

| Phone state | Paired and already available | Unpaired, or availability has ended |
|---|---|---|
| Working, online | Zero phone actions during an active reachable window | Paired idle requires opening Companion, My Devices, Make available and screen-lock confirmation. Unpaired needs interactive consent or pairing. |
| Locked after first unlock | Possible if foreground service, provider and network stay available | Unlock and start visibly. No remote unlock. |
| Broken touch | Possible until the window ends | Owner may use a supported USB mouse or keyboard to authorise. |
| Broken or black display | Same conditional access, no extra capability | A supported external display plus input or physical repair may help. Never approve unseen. |
| Rebooted before first unlock | No active window, credential-encrypted storage unavailable | Physical first unlock and explicit restart required. |
| Doze, OEM restrictions or low battery | May stall or stop. Restore power and network, retry if still active. | Start in foreground while charging. No exemption or boot receiver. |
| Task removed, process killed or force-stopped | Access ends | Open normally and start again. Pairing may survive, the session does not. |
| Grant revoked or provider missing | Affected reads fail. Stop. Existing open descriptors can outlive a grant change. | Re-authorise by removing and re-pairing, or choose a readable folder for assisted rescue. |
| Offline or powered off | No live recovery. Bounded retries can survive brief loss. | Restore power and connectivity, unlock if rebooted. Only prior copies are otherwise available. |
| Missing or damaged media | Only readable, authorised files | No deleted-data reconstruction, app-private data extraction or storage bypass. Use a previous verified backup or seek physical repair. |

Platform background reading covers [SAF and persistent grants](https://developer.android.com/training/data-storage/shared/documents-files), [Direct Boot](https://developer.android.com/privacy-and-security/direct-boot), [Doze](https://developer.android.com/training/monitoring-device-state/doze-standby), [foreground launch restrictions](https://developer.android.com/develop/background-work/services/fgs/restrictions-bg-start) and [dataSync time limits](https://developer.android.com/develop/background-work/services/fgs/timeout). Android 15+ limits background dataSync service time for applicable targets to six hours per 24 hours. A continuous listener is unsuitable. No claim of 24-hour availability. Battery thresholds and automatic scheduled backup are deferred. Test charging and unmetered operation first.
