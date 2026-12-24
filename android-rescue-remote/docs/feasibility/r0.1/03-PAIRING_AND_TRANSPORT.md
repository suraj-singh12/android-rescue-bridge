# R0.1-3. Pairing, authenticated transport and the file protocol

Part of the [R0.1 addendum](README.md). This document resolves the inconsistency between R0's [pairing sketch](../04-ARCHITECTURE_OPTIONS.md#pairing-sketch) and what [`exp_e2e_blind_relay.py`](../experiments/exp_e2e_blind_relay.py) (R0 experiment E2) actually proved. It uses only TLS 1.3, DTLS, QUIC-TLS, HMAC-SHA-256 and SHA-256 as implemented by maintained libraries. **No primitive is invented.** The corrected flow is checked in [X4](05-EVIDENCE.md#x4-corrected-pairing-and-session-flow-sim) (simulation only).

## 1. The mismatches

E2 proved: with both certificates **already known to both sides**, mutual TLS 1.3 over a blind relay gives confidentiality against the relay, refuses an impostor certificate and refuses a relay that substitutes its own certificate. R0 then described a pairing flow in which those preconditions are not met.

| # | R0 pairing sketch says | What E2 did | Why it matters | R0.1 correction |
| --- | --- | --- | --- | --- |
| M1 | Phone is the TLS **client** and checks the Mac pin; Mac is the server. | Mac was the TLS client, phone the server. | The roles are reversed, so E2's impostor and rogue-relay checks were run in the opposite direction. | Fix the roles: **phone = client, Mac = server** in every phase (the phone dials out, as Android requires). X4 checks 1, 4 and 6 run this way. |
| M2 | At first contact the Mac does not know the phone key; the phone proves possession of the invite secret. | Both certificates were generated first and each side loaded the other's full certificate as its only trust anchor. | **First contact was never exercised.** A server that requires a client certificate verified against a fixed anchor cannot accept an unknown key. | Pairing phase uses server-authenticated TLS only (Mac does not request a client certificate). The phone sends its certificate **inside** the authenticated channel. Stored full certificate then becomes the anchor for session phase. X4 check 1. |
| M3 | Pins are **fingerprints** in the invite. | Pins were full certificates loaded with `load_verify_locations`; E2 check 5 only confirms that fingerprints are 64 hex characters. | A fingerprint cannot be loaded as a trust anchor. | Phone checks `sha256(DER)` of the presented Mac certificate against the invite (constant-time compare), with chain verification off. Mac keeps the whole phone certificate and uses it as the anchor. X4 checks 4 and 6. |
| M4 | A proof "binds the two pins" to the TLS session. | No proof existed. Python's `ssl` has no exporter API. | The sketch could not be implemented as written. | Not needed for relay-MITM defence, because the phone has already authenticated the Mac certificate before sending anything. The remaining job of the proof is **invite possession** (access control), done with `HMAC-SHA-256(invite_secret, "pair-v1" ‖ mac_fp ‖ phone_fp ‖ nonce)` sent inside the channel. A TLS exporter channel binding (RFC 9266) remains an optional hardening where both libraries expose it. X4 checks 3 and 7 (confirms Python 3.15.2 has no exporter). |
| M5 | Words from both fingerprints are compared by two humans. | Not implemented. | This is the only control against a **leaked invite**. | Specified and tested for existence: X4 check 5 shows an attacker who holds the invite and passes the HMAC proof yields a different short string than the real phone. See residual risk below. |
| M6 | The rendezvous id is "derived from invite". | The id was random and independent. | If the id is derived from the secret, the relay learns something about the secret. | Invite carries two independent random values: the **rendezvous id** (the relay sees it) and the **invite secret** (never leaves the two endpoints). X4 check 1: relay tap holds no secret bytes. |
| M7 | Keys: Keystore key, certificate generated on the phone. | RSA 2048 certificates made by `openssl`, valid one day. | Android Keystore normally offers EC P-256; one-day validity would break pins. | X4 uses EC P-256 certificates valid 100 years and ignores expiry in the pin check. **Keystore signing as a TLS client key is not exercised** (needs a custom key manager on Android; INF). |
| M8 | Outer TLS to the relay hides rendezvous ids from passive observers. | E2's relay is plain TCP. | The outer layer was never tested; it is a hygiene control, not a security one, because the inner channel authenticates. | Keep as optional. When the relay is a Cloudflare Worker, HTTPS provides it for free. |
| M9 | Replay is refused by a burned rendezvous id. | The burn set lived in relay memory. | A relay restart forgets it. Replay then yields a hung session, not a break, because the Mac side burns the invite too. | The **Mac** burns the invite on first use (X4 `pop`). The relay's set is only a courtesy. |
| M10 | Revocation "removes the phone pin and closes". | Not tested. | | X4 check 6: after the Mac removes the stored certificate, the phone's next session is refused. A live session must be closed explicitly (not tested here). |

## 2. Corrected flow

```mermaid
sequenceDiagram
    participant O as Operator
    participant M as Mac server
    participant R as Blind relay or direct path
    participant P as Phone client
    participant U as Phone owner
    O->>M: Add Internet device
    M->>M: Make Mac key, rendezvous id, invite secret
    M-->>U: Invite by QR or typed code, out of band: rendezvous id, Mac fingerprint, invite secret, relay address
    U->>P: Open invite. Phone makes its key in Keystore
    P->>R: Dial using rendezvous id
    M->>R: Dial using the same id
    P->>M: TLS 1.3. Phone checks Mac fingerprint equals the invite
    P->>M: Phone certificate, nonce, HMAC of invite secret and both fingerprints
    M->>M: Check HMAC, burn the invite, compute short string from both fingerprints
    M-->>O: Show short string
    P-->>U: Show short string
    O-->>U: Read aloud
    U->>P: Approve only if equal
    O->>M: Confirm. Mac stores the phone certificate
    Note over M,P: Later sessions: mutual TLS 1.3. Mac trusts only the stored phone certificate. Phone checks the Mac fingerprint again.
```

Residual risks (carried to the [threat model](../06-THREAT_MODEL.md#r01-additions-t23-to-t30)):

1. **Leaked invite.** Whoever holds the invite can complete the HMAC proof, so the Mac cannot tell them from the real phone. Defences: the invite is single use (the real phone then sees "already used"), short lived, and the short string differs. The string is only as strong as its length and the humans' discipline. The proposal is at least 32 bits (X4 uses 8 decimal digits, about 26 bits, for readability only). An attacker cannot pre-compute a matching certificate, because the real phone's certificate is made after the invite is opened (INF; a reviewer should confirm there is no ordering that lets an attacker see it first).
2. **Mac key theft** lets an attacker impersonate the Mac to already paired phones (T4).
3. **No exporter binding.** If a future library change lets a relay replay the HMAC proof from a different channel, the Mac certificate check still protects the phone. The Mac side is protected by the stored-certificate check in session phase, not by the proof.

## 3. One pin, three transports

The security of every path reduces to one fact: **each endpoint holds the other's public key from pairing and refuses anything else.** Only the way the key is expressed differs.

| Transport | What is pinned | Where the check happens | Evidence |
| --- | --- | --- | --- |
| Relay stream (TCP or WebSocket) with inner TLS 1.3 | Certificate (phone, anchor) and certificate fingerprint (Mac, from invite) | TLS handshake, then fingerprint compare | SIM E2, X4 |
| WebRTC data channel | DTLS certificate fingerprint carried in SDP | Application compares the fingerprint in the remote SDP with the pin **before** `setRemoteDescription`; DTLS then refuses a peer whose certificate differs from the SDP | SIM X3 |
| iroh QUIC | Endpoint id (public key) | iroh dials by key; a listener with another key cannot answer | NET X2 (one check) |

Consequences:

- Signaling servers, STUN, TURN, relays and Cloudflare carry no authority. Any of them can deny service or read metadata; none can read or inject content (SIM X3 checks 4 to 6, SIM E2).
- The **file protocol is independent of the transport.** In [X3](05-EVIDENCE.md#x3-webrtc-data-channel-with-pinned-fingerprints-sim) the same `serve()` and `fetch()` functions, with the R0 style frames (header length, payload length, JSON header, payload) and per-chunk SHA-256, moved 16 MiB byte-exactly over an aiortc data channel and over a plain TCP stream through one two-method `write`, `readexactly` interface. Message size on the channel was 16 KiB, per RFC 8831.
- What is **not** independent: resume across transports. A session that broke on one path continues on another only if the file generation token and chunk ledger (SIM E3) are transport-neutral. They are, by design, but no experiment crossed transports.

## 4. What this proves and does not prove

| Claim | Basis | Not shown |
| --- | --- | --- |
| First contact with an unknown phone key can complete over a blind relay with a pinned Mac and an invite proof. | SIM X4 checks 1 to 3 | Android Keystore, Android TLS stack, real networks |
| A relay presenting its own certificate is refused by the phone. | SIM X4 check 4 | Android pinning code |
| A leaked-invite attacker is detectable by the short string. | SIM X4 check 5 | Human behaviour, short-string strength (T11, T23) |
| Revocation takes effect on the next session. | SIM X4 check 6 | Revocation of a live session, an offline phone |
| WebRTC pinned-fingerprint authentication works without trusting signaling. | SIM X3 | libwebrtc, libdatachannel, persistent certificates on Android, NAT |
| The file protocol runs unchanged over two transports. | SIM X3 | QUIC, a relay, a real network, resume across transports |
| No standard-library TLS exporter exists on the Mac side. | SIM X4 check 7 (Python 3.15.2, OpenSSL 4.1.1 only) | Other Python versions and OpenSSL builds |
| A cryptographer reviewed the flow. | **No.** | Required before release (O11). |

## 5. Questions for the cryptography reviewer

1. Is HMAC-SHA-256 over both fingerprints and a nonce, sent inside an authenticated TLS channel, an acceptable invite-possession proof, or should the invite secret feed a PAKE from a vetted library (SPAKE2 as in Magic Wormhole, or OPAQUE) instead?
2. How long must the short string be, given one attempt per invite and an attacker who cannot see the real phone's certificate in advance?
3. Does storing the full phone certificate and ignoring its validity period create any problem compared with fingerprint-only checks?
4. For WebRTC: is pinning the DTLS fingerprint in the application, before `setRemoteDescription`, equivalent to RFC 8827's identity binding for this two-party, pre-shared-key case?
5. Should the TLS exporter binding (RFC 9266) be required when both libraries support it?
