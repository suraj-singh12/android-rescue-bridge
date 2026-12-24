# Supported network conditions and fallback strategy

Universal zero-cost connectivity is not possible. Some network pairs cannot be traversed without a relay, and the only zero-cost relay identified depends on a free quota and on an unresolved terms question. This page states what is supported, by which path, and what happens otherwise. "Simulated" means Pion vnet models of RFC 4787 NAT behaviours; physical confirmation is pending.

## Matrix (phone × desktop)

| Phone network | Desktop: open / IPv6-like | Desktop: home router (port-restricted) | Desktop: symmetric NAT | Desktop: double NAT | Desktop: UDP blocked |
|---|---|---|---|---|---|
| Open, full-cone | direct | direct | direct | direct | relay |
| Home router (port-restricted) | direct | direct | relay | direct | relay |
| Carrier NAT, endpoint-independent (RFC 6888) | direct | direct | relay | direct | relay |
| Carrier NAT, symmetric | direct | relay | relay | relay | relay |
| Double NAT behind symmetric carrier NAT | direct | relay | relay | relay | relay |
| Symmetric NAT | direct | relay | relay | relay | relay |
| UDP blocked (TCP/443 allowed) | relay | relay | relay | relay | relay |

All 120 simulated sessions (40 cells × 3 trials) connected on the predicted path ([TEST_REPORT.md](TEST_REPORT.md)).

## Conditions outside support or untested

| Condition | Status |
|---|---|
| TCP/443 to `*.workers.dev` (or the chosen domain) blocked or filtered | Relay unusable. Direct only if both networks allow it. |
| HTTPS-intercepting corporate proxies, captive portals | Untested. The inner TLS stays end-to-end, but the WebSocket upgrade may be blocked. |
| Explicit HTTP proxy required | Untested. The desktop client would need proxy configuration. |
| IPv6-only or dual-stack carriers | Untested. ICE is restricted to IPv4 in this prototype. Enabling UDP6 is likely to raise direct-path success on mobile and is a validation item. |
| High random loss (5–10%) on the direct path | Works but slowly (0.11 / 0.03 MiB/s simulated). The relay path is preferable there. |
| Phone screen off, Doze, battery saver | Untested. Needs an Android foreground service; see the physical plan. |
| Relay daily quota exhausted | Relay paused until 00:00 UTC. Direct path and manual signaling still work. |
| Cloudflare terms disallow the use | Relay unavailable by policy. Same as relay-down below. |

## Fallback ladder

1. **Direct P2P** (WebRTC, free STUN), preferred when it connects within 1.5 s of the relay.
2. **Relay** (WSS/443, Workers Free + Durable Object), for symmetric/CGNAT pairs and UDP-blocked networks.
3. **Manual signaling.** If the relay is unreachable or out of quota, the owner and helper exchange the offer and answer as text (messaging app). This restores direct connections for every pair marked "direct" above. Simulated: port-restricted pair 3/3; symmetric pair 0/3 as expected.
4. **Pause and resume.** Partial files are kept. Transfers continue when any path returns, with the same session and no new approval while the session is valid.
5. **Android Rescue Local.** USB or local Wi-Fi, no internet dependency, unchanged by R0.2.

## Capacity expectations for the relay (per Cloudflare account)

The conservative capacity is about 19.5 GiB of relayed data per day. If the documented 20:1 message ratio also applies to free-limit enforcement, it is about 390 GiB/day. See [CLOUDFLARE_RELAY.md](CLOUDFLARE_RELAY.md). Direct sessions use only signaling.
