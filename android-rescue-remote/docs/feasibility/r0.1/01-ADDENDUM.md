# R0.1-1. Zero-cost connectivity feasibility addendum

Part of the [R0.1 addendum](README.md). Written 2026-12-23 on branch `kiro/remote-r0.1`, from `kiro/remote-r0` (`3f1788a`). Status: **for the R0.1 architecture review gate. No product code exists or is proposed for merge.**

## 1. The new rule and what it changes

The owner's new requirement: the infrastructure budget is **zero**. No paid VPS, subscription, card requirement, paid trial, automatic overage or purchase. Prefer mature open source and genuinely free services. Do not use SentriFace production infrastructure.

R0 recommended a relay on a small paid VPS (about EUR 6 to 17 per month) or, as a trial, Oracle Always Free. Both now fail: the VPS costs money, Oracle needs a card to sign up (official FAQ). R0's security principles are unchanged: visible Android companion, phone-owner initiated and approved sessions, explicit folder and category permissions, immediate revocation, end-to-end authenticated encryption, read-only first release, no remote ADB or shell, no hidden persistence, no permission bypass, no cloud storage of rescued files.

## 2. Short answers

| Question | Answer |
| --- | --- |
| Is a zero-cost Internet option feasible? | **Partly.** A direct peer-to-peer path costs nothing and is feasible. The relay for networks where no direct path exists is the problem. |
| Is there a reliable zero-cost production fallback relay? | **No, not unconditionally.** Every free relay found is development-only (n0 public relays), card-gated (Oracle, Cloudflare TURN), test-only (Quick Tunnels), capped far below a recovery (ngrok 1 GB per month), or needs a reachable machine the owner may not have. One candidate, Cloudflare Workers Free with Durable Objects, is plausible on quotas and unproven on terms and CPU limits. Details in [section 5](#5-is-there-a-reliable-zero-cost-fallback). |
| What is recommended? | A **direct-first, key-pinned** design with a transport-independent file protocol: WebRTC data channels first, iroh QUIC as a gated alternative, free signaling on Cloudflare Workers or by QR code, and an **optional, bounded, blind relay** that is disabled until the owner passes gate G3. |
| What happens when no direct path exists and no relay is configured? | The session reports "no path" and offers the Local USB or Wi-Fi route. Internet recovery is then **not available on that network**. This is the honest cost of zero budget. |
| Can pairing and the TLS experiments be made consistent? | Yes. See [pairing and transport](03-PAIRING_AND_TRANSPORT.md): ten mismatches named, corrected flow simulated in X4 (11 of 11 checks), no custom cryptography. |

## 3. Recommended architecture

Three layers, each replaceable without touching the others.

```text
Layer 3  File protocol   frames, list, stat, read range, hash, cancel, generation token   (unchanged from R0, SIM E3, X3)
            |   one ordered, reliable byte stream (write, readexactly)
Layer 2  Transport       ordered stream carried by one of:
            a. WebRTC data channel (ICE, DTLS, SCTP)               pin = DTLS certificate fingerprint
            b. iroh QUIC (gated alternative)                        pin = endpoint public key
            c. Relay stream with inner mutual TLS 1.3 (optional)    pin = certificate / fingerprint
Layer 1  Identity        keys made on each device, exchanged at pairing (invite plus short string), pinned both ways
Rendezvous (signaling only, a few KB per session): Cloudflare Worker + Durable Object on the Free plan, or QR / typed code
```

Properties:

- **Direct first.** ICE gathers host, IPv6, STUN-reflexive candidates. Public STUN costs nothing (`stun.cloudflare.com` is "free and unlimited" per Cloudflare). A direct path moves bytes with no third party and no bandwidth bill.
- **Nothing trusted but the pinned key.** Signaling servers, STUN, relays and Cloudflare can deny service and see metadata; they cannot read or inject content (SIM X3, X4, E2).
- **Transport-independent file protocol.** The same serve and fetch code ran over a data channel and over TCP (SIM X3). That is what lets a later transport (QUIC, relayed TLS, Tor) be added without changing the recovery protocol, resume ledger or Local's review flow.
- **Relay is a replaceable, optional component.** It carries ciphertext. Its absence reduces availability, not security.
- **No cloud storage of files.** Nothing in this design stores files anywhere but the phone and the Mac.
- **Phone-owner control unchanged.** The phone starts the session, shows scope and short string, and can stop and revoke at once.

## 4. Candidates ranked, and why each lost

Full detail: [comparison matrix](02-COMPARISON_MATRIX.md).

| Rank | Candidate | Role in the recommendation | Why it is not higher or why it was dropped |
| --- | --- | --- | --- |
| 1 | WebRTC data channels with pinned DTLS fingerprints (libwebrtc AAR on Android, aiortc on Mac) | First direct transport | Not unconditionally first: aiortc needs Python 3.11 or newer (Local says 3.9), is not stdlib, and in X3b opened the channel only 0 of 6 times on this dual-stack Mac with real adapters. No zero-cost TURN exists for hard NAT. |
| 2 | iroh (QUIC, key-addressed) | Gated alternative; better protocol (migration, key identity) | No published Android artifact found (NDK build from source), Python wheel is macOS arm64 only, free relays are development-only and rate limited (about 37 KiB/s in one run). |
| 3 | Cloudflare Workers Free + Durable Objects | Signaling (use) and bounded blind relay (gate G3) | Terms allow Cloudflare to limit "undue burden"; Free CPU limit (10 ms) versus Durable Object limit (30 s) conflict unresolved; never deployed; needs one human to create an account. |
| 4 | Direct IPv6 | Extra candidates, no component | Not a fallback on its own: IPv6 availability and firewalls vary; inbound reachability untested. |
| 5 | Self-hosted relay on owner hardware (coturn, `iroh-relay`, R0 relay) | Conditional operator option | Needs a reachable public address and an always-on machine. Many home networks have neither. |
| 6 | Tor onion service | Research gate G4 | Not tested. Heavy component, slow, volunteer network, blocked in places. |
| 7 | libdatachannel | Alternative WebRTC library | MPL-2.0, no official Python or Kotlin binding, no Android prebuilt in releases. |
| 8 | Tailscale Personal | Expert overlay | Account, one VPN at a time on Android, "not intended for business use". |
| rejected | n0 public relays, Cloudflare Realtime TURN, Oracle Always Free, Quick Tunnels, ngrok free, Magic Wormhole, public signaling services | none | See the [rejection table](02-COMPARISON_MATRIX.md#9-to-14-rejected-candidates). |

## 5. Is there a reliable zero-cost fallback?

**No.** A reliable fallback would need all of: no payment details, no overage, no quota that a 10 GB recovery exhausts, terms that permit bulk encrypted relaying, and availability without owner hardware. No candidate meets every point.

| Relay candidate | Fails on |
| --- | --- |
| n0 public relays | Their terms: development and hobby use only; rate limited; no SLA |
| Cloudflare Realtime TURN | Card reported; automatic USD 0.05 per GB after 1,000 GB |
| Oracle Always Free | Card required at sign-up |
| Quick Tunnels, ngrok free | Testing only; 1 GB per month |
| Self-hosted on owner hardware | Reachability not guaranteed |
| Tor | Untested; heavy; volunteer capacity |
| **Cloudflare Workers Free + Durable Objects** | Not failing on any documented rule. **Unproven**: never deployed, CPU limit conflict, "undue burden" clause, account suspension risk. Quotas by arithmetic: about 30 GiB per day at 16 KiB frames (INF). Over quota the relay errors until 00:00 UTC; no charge on the Free plan; transfer resumes (SIM E3). |

Cloudflare Workers Free is the **best conditional candidate** and the only one that could give a no-hardware, no-card relay. The R0.1 position is: treat it as a hypothesis, test it at gate G3 with the owner's own account, and do not promise Internet recovery on hard-NAT networks until G3 passes.

## 6. Restricted operating model (what the product can honestly promise at zero cost)

1. **Attended sessions only.** The phone owner presses Allow; a human at the Mac confirms the short string. Unchanged from R0 ADR-4.
2. **Direct-first, best effort.** The Mac tries a direct path (IPv6 and IPv4 hole punching with free STUN). If it works, no third party carries data.
3. **Optional relay, off by default.** If, and only if, the operator has deployed their own Cloudflare Worker (own free account) and passed gate G3, the session may fall back to it, with self-imposed limits: at most 2 hours per session (existing O9), a daily byte cap well under the quota (proposal: 10 GiB per day), one active session per Worker, and automatic stop and resume-later when the Worker returns errors.
4. **Clear failure.** If neither path works, the Mac says so and points to USB or Wi-Fi Local. No retry loop that hammers a free service.
5. **Resume is mandatory** (SIM E3): sessions end by design (time limit, quota reset, Cloudflare runtime updates cutting sockets after up to 20 minutes, network changes).
6. **No secret in the Worker.** It stores nothing, holds no keys, and sees only metadata.
7. **No promise of throughput.** The phone's uplink bounds speed; a relayed path adds a hop and a rate limit that has not been measured.
8. **Scope.** Large recoveries (tens of GB) are expected to need direct paths or multiple sessions across days. The product should say so before a session starts.

## 7. Costs and quotas, one table

| Item | Cost | Quota or limit (DOC) | At limit | Card needed | Automatic overage |
| --- | --- | --- | --- | --- | --- |
| Public STUN (`stun.cloudflare.com`, `stun.l.google.com`) | EUR 0 | Cloudflare: "free and unlimited". Google: none published | n/a | No | No |
| Workers Free: Worker | EUR 0 | 100,000 requests per day; 10 ms CPU per invocation | Error 1027 or bypass; resets 00:00 UTC | Not stated for Free; not exercised | No (paid plan only on upgrade) |
| Workers Free: Durable Object | EUR 0 | 100,000 requests per day (WebSocket messages 20:1); 13,000 GB-s per day; 32 MiB per message | Operations "may fail with an error" | Same | No on Free |
| iroh public relays | EUR 0 | Unpublished, per-connection rate limit | Throttled | No | No |
| Oracle, Cloudflare TURN, any VPS | not zero | | | Yes | Yes |
| Android signing, builds | EUR 0 | Sideloaded APK (R0 O2) | | No | No |
| Independent security review | not estimated | | | | Owner decision O11 |

## 8. Principal risks

1. **No reliable relay.** Hard-NAT networks (many carrier networks) may have no zero-cost path. Unmeasured: success rate is unknown until physical tests P-C1 to P-C5.
2. **Free-service terms and suspension.** Cloudflare may limit or suspend; a suspended Worker breaks the relay at the worst moment. Resume mitigates; it cannot remove.
3. **Android integration unproven for every candidate.** libwebrtc AAR is mature but 49 MB; iroh needs an NDK build; persistent DTLS certificates and Keystore-backed TLS client keys are INF.
4. **aiortc dependency and reliability.** Python 3.11 floor, third-party code in a security-sensitive path, ICE stalls in X3b.
5. **Metadata exposure.** Direct paths reveal each peer's IP address to the other; STUN and signaling see addresses. For a rescue session this is normally acceptable; it must be disclosed (T24).
6. **Pairing design not reviewed by a cryptographer.** X4 is a simulation.
7. **Phone background behaviour** (R0 risk 1) is unchanged and untested.

## 9. Owner decisions that change the design

Full list and recommendations in the [decision records](04-DECISION_RECORDS.md) and [handoff](07-HANDOFF.md). The ones that move architecture:

| ID | Decision | Recommendation |
| --- | --- | --- |
| O4 (revised) | Who provides the relay at zero cost | No paid relay. Optional operator-owned Cloudflare Worker, gated by G3. Otherwise direct-only. |
| O12 (revised) | Direct path timing | Direct path is the first transport, not a later optimization |
| O15 (new) | Allow third-party dependencies on the Mac (aiortc, or the iroh wheel or binary) and Python 3.11 or newer for the Internet component | Yes, isolated in the Internet component; Local core stays stdlib |
| O16 (new) | Who creates the Cloudflare account and runs gate G3 | The owner, personally, on the Free plan; no card; no paid add-on |
| O17 (new) | Accept "no path" on hard-NAT networks as an honest limit | Yes, unless G3 or G4 succeeds |
| O18 (new) | Android library: libwebrtc AAR (about 49 MB) or an NDK-built libdatachannel or iroh | libwebrtc AAR for the prototype; revisit after G1 |
| O8 (amended) | Pairing user experience | Keep invite plus short string; length at least 32 bits (reviewer to confirm) |

## 10. What this addendum revises in R0

| R0 item | R0.1 status |
| --- | --- |
| ADR-3 Relay-first, direct later | **Superseded** by [ADR-3b](04-DECISION_RECORDS.md#adr-3b-direct-first-with-an-optional-bounded-relay) |
| ADR-2 Blind relay with end-to-end mutual TLS | **Amended**: kept for the relayed transport, roles and first-contact flow corrected ([pairing](03-PAIRING_AND_TRANSPORT.md)) |
| O4 Who runs the relay | **Superseded** by [O4 revised](04-DECISION_RECORDS.md#o4-revised-relay-provision-at-zero-cost) |
| O12 Timing of direct path | **Superseded** by [O12 revised](04-DECISION_RECORDS.md#o12-revised-direct-path-is-first) |
| Cost assessment (VPS and Oracle recommended) | **Superseded**: [connectivity and cost](../05-CONNECTIVITY_AND_COST.md) |
| Roadmap M2, M9 | **Revised**: [roadmap](../08-ROADMAP.md#r01-revisions) |
| Threat model | **Extended**: T23 to T30 |
| Physical validation plan | **Extended**: P-C group; relay row superseded |

R0 experiments E1 to E3, R0 sources and R0's "what was and was not verified" record are unchanged.
