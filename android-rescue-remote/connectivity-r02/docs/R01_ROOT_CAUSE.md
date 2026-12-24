# R0.1 WebRTC failures (6/6): differential diagnosis

## Input limitation

The R0 and R0.1 feasibility packages were not present in the R0.2 workspace: they were not in the repository, its branches, its issues or the session files. Their logs and configuration could not be read. This analysis therefore does not assert R0.1's exact cause. It instead:

1. reproduces every plausible cause class in isolation, each next to a control that differs only in that factor;
2. records the observable signature of each class, so the R0.1 artifacts can be classified in minutes;
3. proves which class applies to this agent execution environment; and
4. removes every class in the R0.2 design.

Evidence: `evidence/qualification/doctor.jsonl` (63 records), produced by `arr-qualify --suites doctor`. Raw Pion WebRTC v4.2.30 was used, not the R0.2 transport, to keep the reproductions minimal.

## Results

| Cause class | Case (6 trials each) | Result | Signature |
|---|---|---|---|
| Control | complete SDP, loopback | 6/6 connect | – |
| Control | trickle both ways, loopback | 6/6 connect | – |
| **Implementation** | offer/answer sent before gathering, candidates never forwarded | **0/6** | `a=candidate` count in SDP = 0; ICE never leaves `checking`; fails **even on one machine** |
| Implementation | only the offerer's candidates forwarded | 6/6 connect | peer-reflexive discovery rescues it; not a 6/6 cause |
| **Implementation** | data channel `negotiated:true` on one side only | **0/6** | ICE/DTLS connected, channel "open" on one side, no application data; Pion logs "Payload Protocol Identifier … can't handle" |
| Control | STUN only, port-restricted ↔ port-restricted (vnet) | 6/6 connect | srflx/srflx pair |
| **Network** | STUN only, carrier symmetric NAT ↔ home router (vnet) | **0/6** | srflx gathered on both sides, checks never succeed, ICE `failed` after timeout |
| **Network** | STUN only, symmetric ↔ symmetric (vnet) | **0/6** | same as above |
| **Network / runtime** | UDP blocked on one side (vnet) | **0/6** | blocked side gathers **host only** (no srflx) |
| **Runtime (real, this environment)** | raw STUN binding to `stun.l.google.com:19302`, `stun.cloudflare.com:3478`, `global.stun.twilio.com:3478` | **0/3 reachable** | DNS resolves, no UDP response |
| **Runtime (real, this environment)** | cross-network attempt with public STUN; host candidates removed as unreachable across networks | **0/6** | gathered `{host: 2}`, no srflx, 0 candidates left in SDP |

The NAT matrix generalizes the network class. With STUN only, 51 of 120 simulated sessions (42%) connected. Every result matched the RFC 4787 prediction ([TEST_REPORT.md](TEST_REPORT.md)).

## Conclusion

- **The runtime cause is proven for agent environments like this one.**
  - Outbound UDP is blocked, so no server-reflexive candidates exist.
  - In that case any STUN-only WebRTC attempt across networks fails deterministically. This is the 6/6 pattern.
  - If R0.1's six attempts were executed by an agent in a comparable sandbox, this is the most probable cause. It sits together with the configuration cause: no TURN and no TCP relay.
- **If R0.1 attempts ran between real devices on real networks,** the most probable cause is symmetric or carrier NAT on at least one side with no relay. That is a network condition made fatal by the configuration.
- **An implementation cause is likely only if R0.1 also failed on one machine or one LAN.** The two implementation defects that produce 0/6 both fail on loopback.

### Classifying R0.1 from its artifacts

1. Did a same-host or same-LAN attempt succeed? If not, the cause is implementation; check SDP candidate lines and data-channel negotiation.
2. Did the local description contain `typ srflx` candidates? If none, outbound UDP or STUN was blocked: a runtime or network restriction.
3. If srflx existed on both sides and ICE reached `failed`, check the NAT mapping behaviour; symmetric or carrier NAT without TURN points to the network.
4. Was any TURN or TCP fallback configured? If not, this is the configuration amplifier for causes 2 and 3.

`arr-qualify --suites doctor`, run on the R0.1 host, produces the same probes and signatures.

## How R0.2 removes each class

| Class | R0.2 measure | Evidence |
|---|---|---|
| Implementation (candidate exchange) | Complete-SDP exchange, bounded gathering | NAT matrix 360/360 as predicted |
| Implementation (channel negotiation) | One in-band channel created by the offerer, `OnDataChannel` on the answerer | All P2P sessions open |
| Configuration (no relay) | Opaque WSS relay on TCP/443 raced with P2P | Product mode 120/120 sessions |
| Runtime and firewall (UDP blocked) | Relay over TCP/443 | `udp-blocked` row: 15/15 via relay |
| Network (symmetric/CGNAT) | Relay | `symmetric`, `cgnat-symmetric`, `double-nat-sym` rows via relay |
