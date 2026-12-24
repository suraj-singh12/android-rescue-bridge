# Threat model — Android Rescue Remote (R0.2 connectivity)

This model covers the internet connectivity layer and the read-only recovery session. It extends the earlier Remote model (`../ARCHITECTURE.md`, trust boundaries). The R0.2 design removes ADB from the remote path entirely.

## Assets

- **A1** Files in owner-approved folders on the phone.
- **A2** Files outside approved folders, app-private data and device control.
- **A3** Integrity of recovered copies and of existing files on the desktop.
- **A4** Session credentials: invite secret, phone and desktop keys.
- **A5** Metadata: IP addresses, timing, volume, file names.
- **A6** Availability of the relay and its free quota.

## Actors and trust

| Actor | Trust |
|---|---|
| Phone owner | Trusted. Decides scope, approval, lifetime and revocation. |
| Helper (desktop) | Trusted only within the approved scope and session |
| Relay operator (Cloudflare, or whoever deploys the worker) | **Untrusted for content.** Trusted only to forward bytes. |
| Network attackers (Wi-Fi, ISP, carrier) | Untrusted |
| Someone who obtains the invite | Untrusted |
| Malware already on either endpoint | Out of scope (would control the endpoint) |

## Threats and mitigations

| # | Threat | Mitigation | Verified by |
|---|---|---|---|
| T1 | Relay or network reads content (A1) | TLS 1.3 end to end inside every path. The relay forwards ciphertext only. | `relay-sees-only-ciphertext`: no plaintext marker, path or scope name in 3+ MiB tapped |
| T2 | Relay or network modifies content (A3) | TLS AEAD per record; whole-file SHA-256 from the phone compared on the desktop; mismatch quarantines | `TestTamperingDetectedAndRecovered` (bit flip → TLS failure → resume → verified) |
| T3 | Impostor phone (route squatting, DNS/relay MITM) | Phone key pinned from the invite; TLS 1.3 CertificateVerify | `TestImpostorPhoneRejectedByPin`; `impostor-phone-on-route` (3/3 rejected, 0 prompts, 0 bytes) |
| T4 | Unknown desktop triggers owner prompts (prompt fatigue) | Invite secret proven inside TLS before any prompt; 5 bad secrets end the session | `TestWrongSecretRejectedWithoutPrompt` |
| T5 | Invite intercepted and used, or tampered in transit to MITM both sides | The owner must compare the 6-digit SAS, which is bound to the TLS session, with the helper over an independent channel (voice). A MITM yields different SAS values on its two legs. One prompt at a time. | Design; SAS derivation in `secure.SAS`. **Usability of SAS comparison needs a physical/UX test.** |
| T6 | A second desktop joins an approved session | Session binds to the first approved desktop key; others are rejected at the TLS handshake | `TestSessionBoundToApprovedDesktop`; demo step 3 |
| T7 | Access beyond approved folders (A2) | `os.Root` confinement (SAF tree URIs on Android); path validation; symlink escapes refused; closed op set | `TestScopeConfinementAndReadOnly` (traversal, absolute, unapproved scope, symlink escape, 9 write/exec/ADB ops refused) |
| T8 | Writes, shell, ADB or install on the phone | No such operations exist in the protocol; no ADB in the remote path | Same test; protocol source |
| T9 | Access continues after the owner stops sharing | Revoke closes live connections at once and refuses new ones; TTL expiry; authenticated refusal for 10 s afterwards | `TestRevocationIsImmediate` (94 ms), `TestExpiryClosesSession`, demo step 5 (drop observed 55 ms after revocation) |
| T10 | Hidden persistence | Session is in memory only, ephemeral keys, nothing at boot. Android build must keep a visible foreground notification with Stop (to verify). | Design; physical plan |
| T11 | Overwriting the helper's existing files (A3) | `link(2)` publish fails on an existing name; next free name chosen; never truncates | `TestApprovedDownloadVerifiedAndNoClobber`; demo step 2 |
| T12 | Source changes during resume produce a mixed file | Resume requires identical size and mtime; otherwise restart from 0; final SHA-256 check | `TestSourceChangeDuringResumeRestarts` |
| T13 | Relay quota exhaustion or denial of service (A6) | Room byte budget, lifetime, message cap, single-use pairing, back-off on socket replacement; clients classify the failure and pause | `relayfail` suite |
| T14 | Metadata exposure (A5) | Relay sees endpoint IPs, timing, volume and the route ID; not names or content. STUN servers see IPs. Direct paths reveal IPs to the peer. | Accepted residual; disclose in UI and privacy text |
| T15 | Cloud storage of recovered files | Relay stores no payload (two counters only); no cloud persistence anywhere | Worker source |
| T16 | Custom cryptography errors | Only Go standard-library TLS 1.3, Ed25519, SHA-256 and HKDF; signaling is not separately encrypted | Code review |

## Residual risks and open items

- **R1:** someone who knows the route can disrupt a room by replacing sockets. Availability only.
- **R2:** SAS comparison depends on the owner doing it. The UI must make approval impossible without showing the code, and should require typing or confirming it.
- **R3:** the relay terms question (CLOUDFLARE_RELAY.md, gate G2).
- **R4:** Pion CPU cost on phones: battery and thermal throttling.
- **R5:** the Android implementation must keep SAF scope, a visible foreground service, `START_NOT_STICKY` and no boot receiver. Not built in R0.2.
- **R6:** a desktop compromised during an approved session can read approved scopes until revocation or expiry. Keep default lifetimes short.
