# R0.1-4. Decision records

Part of the [R0.1 addendum](README.md). These records supersede or amend R0 records. The R0 text stays in place, marked "Superseded in R0.1" with a link here.

## ADR-3b: Direct-first, with an optional bounded relay

- **Status.** Proposed for the R0.1 review gate. Supersedes [ADR-3](../04-ARCHITECTURE_OPTIONS.md#adr-3-relay-first-direct-paths-later).
- **Context.** The budget is zero. R0's relay was a paid VPS or an Oracle trial; both now fail ([addendum §5](01-ADDENDUM.md#5-is-there-a-reliable-zero-cost-fallback)). A direct path costs nothing. No free relay found is reliable for production.
- **Decision.**
  1. Three layers: identity (pinned keys), transport (an ordered byte stream), file protocol (unchanged). See [pairing and transport](03-PAIRING_AND_TRANSPORT.md).
  2. The first transport tried is a **direct path**: WebRTC data channel (ICE with host, IPv6 and free STUN candidates, pinned DTLS fingerprint). iroh QUIC is a gated alternative (G1).
  3. A **relay is optional and off by default**. It may be an operator-owned Cloudflare Worker with a Durable Object on the Free plan, only after gate G3 passes, with self-imposed caps ([operating model](01-ADDENDUM.md#6-restricted-operating-model-what-the-product-can-honestly-promise-at-zero-cost)).
  4. If no path exists, the product says so and points to Local (USB or Wi-Fi).
- **Evidence.** SIM X3 (two transports, one file protocol, pinned fingerprints), SIM X4 (pairing), NET X1 (STUN works on one network), NET X2 (iroh works on one network). Nothing physical.
- **Consequences.** Internet recovery is best effort and cannot be promised on hard-NAT networks. The Mac component gains a third-party dependency (O15). Resume is mandatory.
- **Revisit when.** G1 to G4 and the P-C tests report, or any free-service term changes.

## ADR-2 amendment

[ADR-2](../04-ARCHITECTURE_OPTIONS.md#adr-2-blind-relay-with-end-to-end-mutual-tls-13-and-pinned-self-generated-keys) stays for the relayed transport. Corrections (roles, first-contact flow, fingerprint pins, invite proof, short string) are in [pairing and transport](03-PAIRING_AND_TRANSPORT.md#1-the-mismatches). The claim "E2 proved the pairing design" is withdrawn: E2 proved mutual TLS with pre-shared certificates; X4 covers first contact (SIM).

## O4 revised: relay provision at zero cost

- **Supersedes.** R0 O4 "Owner-run small VPS, with an Oracle Always Free trial".
- **Question.** Who provides a relay when the budget is zero?
- **Options.** (a) none, direct only; (b) operator-owned Cloudflare Worker on the Free plan; (c) a machine the owner already has, with a reachable address; (d) a paid service (excluded).
- **Recommendation.** (a) as the baseline. (b) as an optional add-on after G3. (c) for operators who have it. No paid or card-gated service in any path.
- **Blocks.** M2 design, M7.

## O12 revised: direct path is first

- **Supersedes.** R0 O12 "Defer until measured".
- **Recommendation.** The direct path is the first transport, because it is the only zero-cost path that scales. Relay support is the deferred part.
- **Blocks.** M2.

## New decisions

| ID | Decision | Recommendation | Blocks |
| --- | --- | --- | --- |
| O15 | Third-party dependencies on the Mac (aiortc or iroh) and Python 3.11 or newer, isolated in the Internet component | Yes; Local core stays stdlib | M2 |
| O16 | Who creates the Cloudflare account and runs G3 | The owner, Free plan, no card, no paid add-on | G3 |
| O17 | Accept "no path" on hard-NAT networks as an honest limit | Yes, unless G3 or G4 succeeds | M1 |
| O18 | Android library: libwebrtc AAR (about 49 MB) or NDK-built libdatachannel or iroh | libwebrtc AAR for the prototype | M3 |
| O8 (amended) | Short string length | At least 32 bits, reviewer to confirm | M1 |

## Unchanged

O1 to O3, O5 to O7, O9 to O11, O13 and O14 keep their [R0 recommendations](../12-HANDOFF.md#open-decisions). O13 interacts with O15: Local keeps Python 3.9; the Internet component may need 3.11.
