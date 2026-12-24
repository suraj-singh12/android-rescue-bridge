# 6. Security threat model

Part of the [feasibility package](README.md). Scope: the recommended Companion, blind relay and Local Internet provider ([options](04-ARCHITECTURE_OPTIONS.md)), compared with the existing Remote prototype. This is a design-stage model. No control below is implemented.

## Assets

| Asset | Why it matters |
| --- | --- |
| Phone files and the phone owner's privacy | The data being recovered |
| The phone owner's consent | Without it nothing may be read |
| Mac enrollment key and phone enrollment key | Identify the two endpoints |
| Case data on the Mac | Personal data, already covered by Local's rules |
| Relay availability | Sessions depend on it |
| Reputation of the tool | A misuse looks like spyware |

## Actors

| Actor | Capability assumed |
| --- | --- |
| Network attacker | Reads and alters traffic on any path |
| Relay operator or intruder | Full control of the relay host and its logs |
| Stranger with a leaked invite or credential | Holds one secret |
| Malicious operator | A person with a legitimate Mac who tries to exceed the phone owner's consent |
| Malicious phone or fake device | Answers as a phone |
| Local malware on the Mac | Reads files the user can read |
| Social engineer | Persuades the phone owner to approve |

## Trust boundaries

```mermaid
flowchart LR
    subgraph Phone[Phone: Companion app]
        S[Scope and consent UI]
        F[File service]
        K[Keystore key]
    end
    subgraph Net[Untrusted network]
        R[Blind relay]
    end
    subgraph Mac[Mac: Local]
        T[Internet provider]
        W[Review, receipts, verify]
        C[Case data on disk]
    end
    S --> F
    K --> F
    F <-->|mutual TLS 1.3, pinned| T
    F -.ciphertext.-> R
    T -.ciphertext.-> R
    T --> W --> C
```

Boundaries: phone app to phone OS (Android permissions), phone to Mac through the untrusted relay, Mac provider to Local's existing review and publication code, relay host to its operator.

## Threats and controls

"Now" describes the existing Remote prototype. "Evidence" says how the claim is known. Test ids refer to the [physical plan](09-PHYSICAL_VALIDATION_PLAN.md) or the [experiments](10-EXPERIMENTS.md).

| ID | Threat | Now | Proposed control | Residual risk | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | **Unauthorized enrollment**: a stranger enrolls a Mac against a phone, or enrolls their own phone to the operator | Anyone who can run `rescue_admin.py` and has the relay registry makes a token pair. No phone-side approval of who connects. `README.md` Part C | One-use, short-lived invite with a secret. Enrollment completes only after the phone owner compares fingerprint words and presses Approve, and the operator confirms. Invite burned after use. | A user who approves anything. See T11. | CODE (now), SIM E2 for pinned identity and replay refusal; invite flow is design only |
| T2 | **Impersonating the operator** to the phone | Phone trusts the relay by pin or CA. Whoever holds the token and relay path is accepted. The relay cannot be told apart from the operator. | Phone accepts only the pinned Mac key. TLS client certificate required. | Mac key theft (T4) | SIM E2 check 3 |
| T3 | **Impersonating the phone** to the Mac, so the Mac receives hostile files or answers | The Mac-side token can register as the phone (E1 check 2). Mac then runs `adb connect` to an attacker. | Mac accepts only the pinned phone key. Files are untrusted input: names sanitized, paths confined, no automatic open, size and count limits, receipts record the key fingerprint. | A phone with a valid key that sends hostile content | SIM E1 (now), SIM E2 (control) |
| T4 | **Compromised credentials** | One 256-bit bearer token in two plaintext JSON files (`.phone.json`, `.mac.json`). Phone copy encrypted by Keystore after import. Mac copy is a 0600 file. | No shared secret. Phone private key generated in Android Keystore, not exportable. Mac private key in the macOS Keychain or a 0600 file (O decision in roadmap M2). Public pins are not secrets. | Mac-side key theft by local malware | CODE, DOC |
| T5 | **Relay compromise or curiosity** | Relay terminates TLS and reads ADB plaintext. It can inject commands. SIM E1 check 8. | Blind relay. Content is end-to-end encrypted and integrity-protected. Relay sees metadata only (addresses, times, byte counts, rendezvous ids). | Denial of service, traffic analysis | SIM E1 (now), SIM E2 (control) |
| T6 | **Replay** | Handshake carries a static token; replay of the handshake works anywhere the token is valid | One-use rendezvous ids. TLS 1.3 per-session keys. No 0-RTT. Session ids in receipts. | None known at design level | SIM E2 check 5 |
| T7 | **Session hijack, slot squatting** | A second `agent` registration with the same token replaces the live agent (E1 check 3) | Squatter cannot complete mutual TLS. Relay may still waste the slot: caps and short wait. | Denial of service | SIM E1 |
| T8 | **Wrong device identity**: operator thinks they are on phone A, are on phone B, or a case mixes devices | ADB path binds serial, fingerprint and model, with a generation counter. Remote adds nothing. | Enrolled key fingerprint is the identity. Show model and a friendly name the phone owner typed. Refuse resume across different key. Mark the identity class in the UI and in case metadata. | Phone owner reuses a name | CODE (Local identity), design |
| T9 | **Interrupted sessions leave partial or corrupt data** | ADB pull to a case directory; resume is file-level | Chunk and file hashes, `.part` files, no-clobber publish, source generation check, Local receipts. | Source file changes between sessions are detected only by the generation token | SIM E3 |
| T10 | **Operator exceeds the owner's consent** | With ADB: everything the shell can do | Scope chosen on the phone for each session. The protocol has no shell, no write (R1), no operation outside scope. Phone enforces, not the Mac. | A bug in scope enforcement | design; P-S1 |
| T11 | **Phone owner manipulated into approving** | Not addressed | Approval screen names the Mac, shows fingerprint words, scope and expiry in plain language. Words are read out over a call. Cooling text, no one-tap "Allow all" in the invite. | Human error | design |
| T12 | **Forgotten or stuck session** | Service runs until turned off | Default 2 hour limit measured on the phone's monotonic clock, 15 minute idle stop, ongoing notification with Stop, `START_NOT_STICKY`, no boot start. | The user ignores the notification | CODE for notification and `START_NOT_STICKY` (`BridgeService.java:51-64`); limits are design |
| T13 | **Denial of service on the relay** | No cap before authentication. 100 idle sockets accepted (E1 check 6). | Connection caps, 10 s hello timeout, per-source rate, byte and time caps | A determined flood | SIM E1, design |
| T14 | **Malicious APK or tampered update** | Not addressed. No release process for the APK. | Release build signed with the owner's offline key. Publish SHA-256 of the APK and the signing certificate fingerprint on a trusted page. Phone owner verifies the fingerprint shown in the app against the operator's message. No auto-update in R1. | Phone owner installs a lookalike | design |
| T15 | **Metadata and privacy leakage at the relay** | Registry stores device names. Logs record device ids and addresses (`relay_server.py` logging) | Log only aggregate counts. No device names. Rendezvous ids are random. Outer TLS hides them from passive observers. | Operator sees timing and volume | CODE, design |
| T16 | **Hostile filenames or content reach the Mac** | Not relevant for ADB, which Local already treats as bytes | Use Local's byte-preserving names and descriptor-relative publishing. Phone side rejects `..` and absolute path escapes as well. | Parser bugs | CODE (Local), design |
| T17 | **User force-stops, hides or revokes permission mid-session** | Service stops, tunnel ends | Treat as normal end. Mac shows "stopped by phone". No retry loop that opens the app. | None | DOC |
| T18 | **Downgrade or misconfiguration to plaintext or no verification** | `tls:false` and `tlsVerify:none` are valid (`TlsUtil.java:20-25,31-39`); an unrecognized Mac mode disables checks (`rescue_mac.py:26-31`) | No insecure modes in release builds. TLS 1.3 only. Strict config validation. Relay refuses non-TLS. | Debug builds | CODE |
| T19 | **Clock manipulation to extend a session** | n/a | Phone enforces expiry with elapsed-realtime, not wall clock. Relay time is not trusted. | None known | design |
| T20 | **Local malware on the Mac reads case data or keys** | Out of scope for Local today | Keep key in Keychain. Case data rules unchanged. Do not store tokens in case files. | Same as any Mac app | design |
| T21 | **Stolen ADB signing oracle (ADB tunnel only)**: a fake phone behind the tunnel receives the Mac's ADB public key and a signature over its chosen challenge | Applies to the prototype. ADB authentication has no channel binding, and an in-path relay can relay a challenge to a real phone it also reaches. | Not applicable to the Companion. Reason enough to keep ADB over Internet out of R1 (O6). | n/a | INF from the ADB design (DOC: AOSP describes the challenge-signature pairing) |
| T22 | **Tunnel keeps running after revocation** | Yes (E1 checks 4 and 5) | Endpoints hold the keys. Revoke on the phone closes the session at once. Operator revoke removes the phone pin and closes. Relay holds no authority. | An endpoint that is offline | SIM E1 |

## Controls evaluated

| Control | Decision | Notes |
| --- | --- | --- |
| Explicit phone-owner approval | **Required**, twice: at pairing and at each session start | Preserves Android's authorization model in spirit. The file permission itself is also a user grant in Android settings. |
| Separate endpoint identities and credentials | **Required** | SIM E2 |
| End-to-end encryption | **Required** | SIM E2. Needs expert review of the pairing proof. |
| Time-limited sessions and immediate revocation | **Required** | Revocation latency target in roadmap M4 |
| Visible Android notification and Stop | **Required** | DOC: Task Manager lets users stop foreground services; design must treat this as normal. |
| Scoped file access | **Required**, enforced on the phone | Categories and folders chosen per session |
| Secure credential storage | **Required** | Android Keystore, macOS Keychain |
| Transfer integrity | **Required** | Chunk and file SHA-256, receipts |
| Minimal, redacted audit records | **Required** | Phone keeps a local session log (start, stop, scope, bytes). Mac uses Local's journal. Neither stores file contents or full paths in diagnostics exports. |

## Never do (carried from the owner's rules)

Expose ADB or port 5555 to the internet. Add hidden persistence, boot start or sticky restart. Bypass any Android permission or the debugging authorization. Offer a shell, arbitrary command execution or screen control over Internet in R1. Extract credentials or session tokens. Add lock-screen bypass, root or sandbox escape.

## Open security questions for the reviewer

1. Is binding certificate fingerprints into an invite-secret proof enough, given Python's `ssl` has no exporter API? Alternatives: a short-authentication-string comparison only, or a PAKE from a vetted library (adds a dependency).
2. Should the Mac key live in the Keychain with access control, or in a 0600 file like Local's other private state?
3. Is the "All files access" permission acceptable to the owner's threat model if scope is enforced in-app (O2)?
4. What revocation latency is acceptable when the phone is offline?

## R0.1 additions (T23 to T30)

Added by the [R0.1 addendum](r0.1/README.md). Design-stage; nothing is implemented. Evidence labels as above.

| ID | Threat | Control | Residual | Evidence |
| --- | --- | --- | --- | --- |
| T23 | Leaked invite lets an attacker complete pairing | Single use, short life, short string compared by two humans (at least 32 bits proposed) | Human error; string strength unreviewed | SIM X4 check 5 |
| T24 | Direct path shows each peer's IP address to the other; STUN and signaling see addresses | Disclose in the pairing screen; use only after phone owner approval | Location inference | INF |
| T25 | Signaling server (Worker or other) swaps SDP or fingerprints | Fingerprint pinned at pairing, checked before `setRemoteDescription`; DTLS fails on mismatch | Denial of service | SIM X3 |
| T26 | Free relay or Cloudflare account suspended or throttled mid-session | Fail closed, resume, direct path, USB fallback | Availability lost | DOC, SIM E3 |
| T27 | Free-service abuse by us (bulk relay breaches terms) | Operator-owned account, caps, no promise, gate G3 | Terms read as prohibiting bulk relay | DOC, INF |
| T28 | Third-party library (aiortc, libwebrtc, iroh) vulnerability | Isolated Internet component; pinned versions; review at M2 | Supply chain | INF |
| T29 | WebRTC leaks local network addresses in SDP | Only after owner approval; gather policy chosen in M2 | Local address disclosure | SIM X3 |
| T30 | Fallback to an unauthenticated path on failure | No fallback transport skips the pin check; tested per transport | Implementation error | SIM X3, X4 |
