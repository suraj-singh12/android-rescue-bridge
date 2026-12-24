# 4. Architecture options and decision record

Part of the [feasibility package](README.md). Status of every decision below: **Proposed, awaiting owner review.** Nothing here is implemented.

## Requirements used to judge the options

From the owner's mission and the repository rules:

1. Authorized, visible, owner-approved access only. No hidden persistence, no permission bypass, no public ADB, no unrestricted internet-facing command execution.
2. Keep Local's identity, generation, path confinement, review, receipts, redaction, Basic and Power modes.
3. Work behind NAT, CGNAT and firewalls with no inbound port on the phone or the Mac.
4. Large files, interrupted transfers, network changes.
5. Lowest sustainable cost. Standard-library Python on the Mac. No new runtime dependency without a reason.
6. Understandable setup for a non-technical phone owner.

## Options considered

| ID | Option | Summary |
| --- | --- | --- |
| A | **Companion app, end-to-end secured file protocol over a blind relay** | New Android app serves scoped file operations. Mac and phone authenticate each other with pinned keys inside TLS 1.3 carried through a relay that only splices bytes. |
| B | ADB tunnel through an end-to-end secured relay | Keep the "tunnel ADB bytes" idea but wrap them in the same end-to-end TLS so the relay cannot read or inject. |
| C | Remote prototype as it is | Shared token, relay terminates TLS, plaintext legacy ADB, `adb tcpip 5555`. |
| D | Overlay network (Tailscale or similar WireGuard mesh) | Both devices join a private network. Run the companion or ADB over it. |
| E | Direct peer-to-peer (ICE, WebRTC, QUIC) with relay fallback | Hole punching first, relay when it fails. |
| F | Sharesheet or cloud hand-off | The phone owner uploads files through standard Android sharing to a third-party store; the Mac downloads. |

## Comparison

Scores: **++** strong, **+** adequate, **-** weak, **--** fails a requirement.

| Criterion | A Companion + blind relay | B ADB + E2E relay | C Prototype as is | D Overlay | E P2P + fallback | F Cloud hand-off |
| --- | --- | --- | --- | --- | --- | --- |
| No unrestricted command execution | ++ | -- (shell is the product) | -- | ++ if companion, -- if ADB | ++ with companion | ++ |
| Confidentiality against relay or provider | ++ SIM E2 | ++ (INF) | -- SIM E1 | ++ WireGuard | ++ | -- (third party holds files) |
| Separate identities per endpoint | ++ SIM E2 | + | -- SIM E1 | + (account-based) | ++ | -- |
| Phone owner setup | + install APK, approve invite | -- USB and computer once for `tcpip`, resets on reboot | -- | -- extra app, account, and Android allows one VPN at a time (INF) | + same as A | ++ |
| Local feature parity | - (file features only) | ++ | ++ | A: -, ADB: ++ | - | -- (no browse, no Quick Rescue) |
| Fits Local identity (serial) | - needs identity class | ++ | ++ | A: -, ADB: ++ | - | -- |
| Large files and resume | ++ (SIM E3) | + (adb has no resume) | + | + | ++ | - (upload limits, provider caps) |
| Cost | ++ about EUR 0 to 6 per month | ++ | ++ | ++ free plan (3 users, 100 devices, personal use) | + more engineering | - |
| Third-party dependency or account | ++ none | ++ none | ++ none | -- account and control plane | + STUN/TURN only if used | -- |
| Engineering size | + medium | + small | ++ exists | + small | -- large | + small |
| Evidence available now | SIM | none | SIM (historic) | DOC | DOC | DOC |

Notes on the less obvious cells:

- D, "one VPN at a time": Android supports a single active VPN service at once; a phone already using a VPN conflicts. INF, not verified here.
- D, "account": Tailscale's Personal plan needs a sign-in identity and is not intended for business use (DOC: Tailscale pricing FAQ). The Remote prototype's stated goal is "no account".
- E: Direct paths succeed in most but not all NAT combinations; hard NAT and CGNAT force a relay (DOC: Tailscale NAT traversal articles). A relay is needed anyway, so direct paths are an optimization, not a replacement.
- F: Quick Rescue and browsing do not exist in a share flow, and files pass through a third party.

## Decision records

### ADR-1: Use a Companion app, not an ADB tunnel, for the Internet connection

- **Context.** The owner prohibits unrestricted internet-facing command execution and wants authorization preserved. An ADB tunnel gives a full shell to whoever holds the credentials, requires `adb tcpip` (USB once, resets), and the legacy TCP transport is unencrypted (DOC: AOSP `adb_wifi.md`).
- **Decision.** Build a visible Companion app with a fixed, small set of file operations.
- **Consequences.** Local-only features remain Local-only ([matrix](03-CAPABILITY_MATRIX.md)). Coverage is narrower than ADB on some paths. The phone owner installs an APK. The identity model changes (ADR-5).
- **Rejected.** B and C for the first release. B is kept as an **optional expert mode decision (O6)** for after security qualification, since it would reuse the same end-to-end channel.

### ADR-2: Blind relay with end-to-end mutual TLS 1.3 and pinned self-generated keys

- **Context.** The prototype relay authenticates with a shared bearer token and reads all traffic (SIM E1 checks 2 and 8). A compromised or curious relay operator must not be able to read, alter or impersonate.
- **Decision.** The relay only matches two outbound connections on a one-use rendezvous id and copies bytes. Mac and phone run **mutual TLS 1.3** inside that byte pipe. Each side pins the other's public-key certificate learned at pairing. No CA, no domain, no account. This is stdlib-only on the Mac (`ssl`). On Android it uses the platform TLS stack (TLS 1.3 is supported from API 29, DOC).
- **Evidence.** SIM E2: round trip, TLS 1.3 negotiated end to end, no plaintext in the relay's tap, replayed rendezvous id refused, impostor client refused, in-path relay with its own certificate refused.
- **Consequences.** The relay can still deny service and see metadata (addresses, timing, volume, rendezvous ids). Key custody and revocation move to the endpoints. Needs expert review (O11).
- **Alternatives kept in reserve.** Noise or QUIC with raw keys avoid X.509 but add dependencies the standard library does not provide. Revisit only if TLS pinning shows a practical problem (certificate parsing on Android, Keystore signing).

### ADR-3: Relay-first, direct paths later

> **Superseded in R0.1** by [ADR-3b: direct-first with an optional bounded relay](r0.1/04-DECISION_RECORDS.md#adr-3b-direct-first-with-an-optional-bounded-relay), because the infrastructure budget is now zero. The R0 text below is kept unchanged. The claim under ADR-2 that E2 proved the pairing design is amended in [R0.1 pairing](r0.1/03-PAIRING_AND_TRANSPORT.md#1-the-mismatches).

- **Context.** CGNAT, hairpinning and hard NAT mean a relay is always required as fallback (DOC: Tailscale). The simplest viable system has one path.
- **Decision.** First release uses the relay for all traffic. The protocol treats the transport as an ordered byte stream so a direct TCP or UDP-based path can be added without changing the file protocol.
- **Consequences.** Relay bandwidth equals recovered data. Cost stays small at this scale ([connectivity and cost](05-CONNECTIVITY_AND_COST.md)). Throughput is limited by phone uplink, which a direct path would not improve either.
- **Revisit when.** Measured relay throughput or cost fails the targets in the [roadmap](08-ROADMAP.md#provisional-performance-targets).

### ADR-4: Phone-initiated, time-limited sessions with owner-chosen scope

- **Decision.** The phone owner presses **Allow access** in the app. That starts a foreground service with an ongoing notification and Stop action, a default two-hour limit (O9), and a scope chosen on the phone (categories and folders). `START_NOT_STICKY`, no boot start, as in [Remote AGENTS](../../AGENTS.md). The Mac cannot start a session by itself.
- **Consequences.** A support session always needs someone at the phone. That is the point. Unattended access is not offered.

### ADR-5: Separate identity class for Internet devices

- **Context.** Local binds work to `ro.serialno`, build fingerprint and model (`connection.py:515`). A normal app cannot read the hardware serial (DOC: `Build.getSerial`).
- **Decision.** Internet devices are identified by an **enrolled key fingerprint** plus model and build fingerprint reported by the app. Local labels this class in the UI and in case metadata. An optional one-time link to a USB-verified serial may be added (O7).
- **Consequences.** Case resume across USB and Internet is blocked unless linked. Local's strict identity rules stay unchanged for ADB devices.

### ADR-6: Storage access through All files access, scoped inside the app

- **Context.** Documents and arbitrary files need broad access. SAF cannot grant the storage root or `Download` (DOC). The permission is granted by the user in system settings (DOC) and is restricted on Google Play but allowed when sideloaded.
- **Decision.** Request All files access. Enforce the session scope inside the app, so that granting the Android permission does not grant the Mac everything. Offer a narrower mode (MediaStore and SAF pickers) for owners who decline.
- **Consequences.** Distribution is by signed APK, not Google Play (O2). Android 14's Selected photos mode can narrow photo and video access further; the app must report it.

### ADR-7: Local gets a transport interface; the relay server stays out of Local

- **Decision.** Add a narrow source interface (list, stat batch, walk, read range, hash, cancel) used by the catalog and the transfer worker, with two implementations: today's ADB engine and a new Internet provider. The relay, pairing server and Android app live under `android-rescue-remote/`. Local contains only the outbound client.
- **Consequences.** Needs owner approval to amend Local wording (O1). A large share of the work sits in the interface boundary; see [integration](07-PRODUCT_INTEGRATION.md).

### ADR-8: Keep the Remote prototype as reference and legacy lab tool

See [assessment §8](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md#8-keep-refactor-or-replace).

## Option B in detail

Option B is a serious alternative because it would give full Local parity. It becomes acceptable only if: the relay is blind (E2-style end-to-end channel), ADB runs over Android 11 and later Wireless debugging or `tcpip` on loopback only, the session is phone-initiated and time-limited, and the owner explicitly accepts that a stolen Mac ADB key plus a valid pairing equals a remote shell. The risk that remains even then is that ADB's authentication gives no integrity on the legacy TCP transport, which only the outer end-to-end channel repairs. The Android 11 Wireless debugging port is random and published by mDNS on the local network; a phone app cannot start or read it through this prototype's code. Bridging it would need a different, unproven mechanism, so it is out of scope for R1.

## Protocol sketch (non-normative)

Goal: show the shape and cost, not fix the wire format. The experiment scripts use the same framing.

- Outer: one TCP stream from the relay, after a one-line rendezvous (`RDV <id>` then `GO`). Then TLS 1.3, mutual, pinned.
- Frames: 4-byte header length, 4-byte payload length, JSON header, binary payload. Maximum frame about 1 MiB.
- Operations: `hello` (protocol version, app version, model, build fingerprint, key fingerprint, granted scope, coverage notes), `list` (page), `stat` (batch of up to 100 paths), `walk` (stream names under a root for a category), `read` (path, offset, length, generation token), `hash` (whole file, streaming), `cancel`, `bye`. Every response carries an error code from a small closed set.
- File generation token: size, modified time and file id, so resume refuses a changed source. SIM E3 uses a mock token.
- No operation executes commands or opens paths outside the session scope. Path handling uses canonical paths and rejects traversal on the phone as well as on the Mac.

### Pairing sketch

```mermaid
sequenceDiagram
    participant O as Mac operator
    participant M as Mac (Local)
    participant R as Blind relay
    participant P as Phone app
    participant U as Phone owner
    O->>M: Add Internet device
    M->>M: Make Mac key and one-time invite (secret, relay address, Mac pin, expiry)
    M-->>U: Invite by QR, link or typed code (out of band)
    U->>P: Install app, open invite
    P->>P: Make phone key in Android Keystore
    P->>R: Rendezvous with id derived from invite
    M->>R: Rendezvous with same id
    R-->>P: GO (bytes spliced)
    P->>M: TLS 1.3, phone checks Mac pin from invite
    P->>M: Phone certificate, proof of invite secret bound to both pins
    M->>O: Show words from both fingerprints
    O-->>U: Read words aloud, phone call
    U->>P: Compare words, press Approve
    M->>M: Store phone pin, burn invite
```

Why this shape: the phone learns the Mac's pin from the invite, so a relay cannot substitute a key. The Mac learns the phone's key inside that authenticated channel, tied to the invite secret. The words let two humans catch an invite that leaked. An attacker who steals the invite still needs the operator's confirmation and the phone owner's approval. This is a design for review, not a proven protocol. Python's `ssl` module offers no exporter-key API, so the proof binds the two certificate fingerprints rather than TLS exporter output (CODE: the `ssl` module surface; INF on sufficiency).
