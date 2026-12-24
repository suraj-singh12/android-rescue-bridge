# 5. Connectivity, infrastructure and cost

Part of the [feasibility package](README.md). Prices and terms were read on 2026-12-23. URLs are in [Sources](11-SOURCES.md). No account was created and nothing was purchased or deployed. Provider pages change; re-read before relying on any number here.

> **Superseded in R0.1 for infrastructure and cost.** The owner's budget is now zero, so the VPS and Oracle recommendations below no longer apply. Current assessment: [R0.1 cost table](r0.1/01-ADDENDUM.md#7-costs-and-quotas-one-table), [comparison matrix](r0.1/02-COMPARISON_MATRIX.md), [fallback verdict](r0.1/01-ADDENDUM.md#5-is-there-a-reliable-zero-cost-fallback). Section 1 (network realities) still holds. R0 text is kept unchanged.

## 1. Network realities

| Topic | Finding | Evidence | Consequence |
| --- | --- | --- | --- |
| NAT and CGNAT | Both peers behind ordinary NATs can often connect directly by hole punching. Carrier-grade NAT adds a second NAT layer and depends on hairpinning, which many devices do not support. If hole punching and port mapping both fail, relaying is the only option. | DOC: Tailscale, "How NAT traversal works" | A relay is mandatory as fallback. Outbound connections from both sides to a reachable relay work through any of these NATs. |
| Firewalls | Many managed networks allow only outbound 80 and 443. The prototype uses 8443. | INF. Test P-N4 | Run the relay on 443 in R1. Plan an HTTP CONNECT or WebSocket-over-443 fallback only if P-N4 shows a need. |
| Idle NAT mappings | NATs drop idle TCP mappings. The prototype sends a `PING` after 25 s of silence. | CODE `BridgeService.java:78,91-97` | Keep an application keepalive of about 25 s while a session is open. Measure battery cost (P-B1). |
| Mobile network change | A TCP connection dies when the phone's IP changes. The prototype notices on the next write or read timeout. It has no `ConnectivityManager` callback. QUIC could migrate connections but is not in the Python standard library. | CODE; DOC for QUIC concept not read here | Use a network callback to reconnect early, and make every transfer resumable. SIM E3 shows resume costs under two chunks. Physical test P-N3. |
| Foreground service limits | Android 15 limits `dataSync` and `mediaProcessing` foreground services to 6 hours in 24 hours. The restriction currently applies only to those types. | DOC: foreground service timeouts | A `connectedDevice` service is not subject to the cap today. The session limit in [ADR-4](04-ARCHITECTURE_OPTIONS.md#adr-4-phone-initiated-time-limited-sessions-with-owner-chosen-scope) keeps the service short-lived anyway. Policy can change. |
| User stop | Since Android 13 the user can stop an app that has a foreground service from the notification drawer's Task Manager. | DOC: handle user-initiated stopping | Treat stop as normal. End the session, close sockets, no restart. |
| User-initiated data transfer jobs | Android 14 adds UIDT jobs for long user-started transfers. They suit an app that downloads or uploads as a client, scheduled while the app is visible. | DOC: UIDT | Not a fit for a long-lived serving connection. Reconsider for the Share direction, where the phone fetches. |
| TLS on old phones | TLS 1.3 is supported and enabled from Android 10 (API 29). Android 8 and 9 offer TLS 1.2 only. | DOC: `SSLSocket` | Recommended minimum API 29 (O3). The prototype's minimum API 26 would need TLS 1.2 with an ECDHE suite and pinning. |
| Doze, standby, OEM task killers | Not verified here. Known in practice to differ by vendor. | INF. Tests P-B1 to P-B4 | This is the largest unknown. It decides whether a phone owner can leave the phone untouched during a session. |
| Latency | Each list or stat round trip costs one RTT. Local's browse path batches metadata for up to 100 paths per round trip, which helps. | CODE `android_rescue.py:379` batch, [PERFORMANCE](../../../android-rescue-local/docs/PERFORMANCE.md) | Keep batches. Target in the roadmap is provisional. |

## 2. Transfer time by uplink speed

The phone's upload speed bounds everything. These numbers ignore protocol overhead (TLS adds a few percent) and assume steady throughput. Arithmetic, not a measurement.

| Data | 5 Mbit/s up | 20 Mbit/s up | 50 Mbit/s up |
| --- | --- | --- | --- |
| 1 GB | 27 min | 6.7 min | 2.7 min |
| 10 GB | 4.4 h | 67 min | 27 min |
| 100 GB | 44 h | 11 h | 4.4 h |

A 100 GB recovery over a typical mobile uplink spans several sessions. The two-hour default session limit therefore needs "extend" and "resume tomorrow" to be cheap. Resume behavior is the feature that matters most here.

## 3. Relay and connectivity options

"Account" means a sign-up with a third party. Limits are quoted from the provider pages listed in Sources.

| Option | Account | Free allowance read | Large non-HTML transfers | Privacy and trust | Operations | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| **Owner-run small VPS** (Hetzner example) | Yes, with the VPS provider | None. Listed at EUR 5.99 per month for CX23 and EUR 6.49 for CAX11, excluding VAT, 20 TB traffic included in the EU. Both showed "not available" when read. Reports say prices rose twice in 2026. | No content limits. Normal acceptable-use rules. | You control the host. The blind relay sees only metadata. | Patch the OS, run one small service. | **Recommended default.** Budget EUR 6 to 17 per month. |
| **Oracle Cloud Always Free** | Yes, needs a payment card | 10 TB outbound per month, Ampere A1 up to 2 OCPUs and 12 GB. Oracle can reclaim idle compute. Official page could not be fetched; figures are from secondary sources. | No content limit found | You control the host | Same as VPS. Reclaim and capacity risk. | **Good trial.** Verify at oracle.com. Do not depend on it alone. |
| **Home server or the owner's Mac as relay** | No | n/a | None | Fully yours | Needs inbound reachability. Fails behind CGNAT at home. | Only if the owner has a public IP or IPv6. |
| **Cloudflare Durable Objects (free Workers plan)** | Yes | 100,000 requests per day, WebSocket incoming messages count 20 to 1, 13,000 GB-s per day of duration at 128 MB (about 29 hours of wall time), 32 MiB maximum received WebSocket message. No egress or bandwidth figure on the pricing pages read. | The old Section 2.8 rule (no serving of video or a disproportionate share of non-HTML content) was moved into CDN-specific terms and removed as an HTML-versus-non-HTML test (Cloudflare blog). The Developer Platform terms allow Cloudflare to limit requests that put an undue burden on its network. No explicit large-transfer statement for this use was found. | Cloudflare sees traffic metadata. The blind design keeps content private. | JavaScript relay in a different runtime. | **Not for R1.** Plausible later. Needs a trial that only the owner can start (account). Large-transfer terms unconfirmed. |
| Cloudflare Tunnel with a public hostname | Yes | n/a | On Free, Pro and Business plans the terms require a specific paid service to serve video and other large files through public hostname routes. Private network routes are the documented alternative. | Cloudflare terminates TLS on public routes | Needs cloudflared on both ends for non-HTTP | **Reject** for this use. |
| **ngrok free** | Yes | 1 GB data transfer per month, 20,000 requests, 5,000 TCP connections per month, 3 endpoints | n/a | ngrok terminates or forwards TCP | Hosted | **Reject.** One GB per month is below one small recovery. |
| **Tailscale Personal** (overlay) | Yes, a sign-in identity | 3 users, 100 devices, "not intended for business use". No data cap listed. DERP relays are described as having limited quality of service. | No content limit found | Control plane is third party. Traffic is WireGuard end to end. | Install and sign in on both devices. One VPN at a time on Android (INF). | **Alternative, not recommended.** Conflicts with the no-account goal. Valid fallback for an expert who already uses it. |
| **Cloudflare Realtime TURN** (for WebRTC) | Yes | First 1,000 GB per month free, shared with SFU, then USD 0.05 per GB | TURN is traffic relaying for WebRTC | Third party relay | Needs a WebRTC stack on both ends. Not stdlib. | **Defer.** Relevant only if a WebRTC data-channel path is chosen later (ADR-3). |
| Public STUN (for example Google) | No | Free, no stated guarantee | n/a | Learns your public address | Needed only for direct paths | **Defer.** |

Conclusion: a single small relay process on a host you control is the simplest design that meets the requirements. The sustainable cost is the VPS fee, about EUR 6 to 17 per month, or zero if an existing server is available. No free tier read here gives unconditional large-transfer bandwidth.

## 4. Recommended relay design (summary)

- One asyncio process, standard library only, listening on 443.
- Outer TLS with a pinned self-signed relay certificate, so a passive observer cannot read rendezvous ids. Inner end-to-end mutual TLS between Mac and phone carries all data.
- Rendezvous by random 128-bit id. First arrival waits up to a short timeout. An id pairs once and is then burned (SIM E2: replay refused).
- Per-source and global connection caps before any parsing, a 10 s hello timeout, a per-session byte cap and an idle timeout, and no content logging. Log only counts.
- No registry of devices, no tokens, nothing to revoke on the relay. Revocation is done at the endpoints.
- Sizing: a 1 vCPU, 1 GB host is enough for single-digit concurrent sessions. The existing relay moved 8 MiB through two TLS legs at about 207 MB/s on loopback in one process (SIM E1, loopback only, not a network figure), so the CPU is not the limit.

## 5. Expected costs

| Scenario | Monthly | One-off | Notes |
| --- | --- | --- | --- |
| Relay on an existing owner server | EUR 0 incremental | none | Needs a public address and port 443 |
| New EU VPS (CX23 or CAX11 class) | EUR 6 to 17 excluding VAT | none | Check availability at order time |
| Oracle Always Free trial | EUR 0 | none | Card needed. Reclaim risk. |
| Domain name | EUR 0 | optional | Not needed with pinning. Useful for 443 certificates from a CA. |
| Android signing key and build | EUR 0 | none | Keep the key offline |
| Independent security review | not estimated | owner decision O11 | Recommended before release |
| Apple notarization of the Mac app | not in scope | existing release policy | Unchanged by this work |

Relay traffic equals recovered data. At 1 TB recovered per month the relay carries about 1 TB in and 1 TB out, inside every paid and free allowance above except ngrok.
