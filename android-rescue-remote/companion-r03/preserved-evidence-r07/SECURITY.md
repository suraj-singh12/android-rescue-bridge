# R0.7 · security review of ongoing personal recovery

Focused review by the implementing agent, with synthetic negative tests. Not an independent audit. Ongoing recovery is a significant change: a computer that holds the pairing can now ask for files when the owner is absent. It stays debug-only; the release manifest is unchanged and enforced by `checkReleaseManifestPolicy`. [R0.6 review](../preserved-evidence-r06/SECURITY.md) remains in force for windows, assisted rescue and file output.

## What authorises a read now

1. **Pairing** (unchanged trust ritual). The owner chooses folders, confirms the screen lock, sends the invitation to their own Mac and compares the six-digit TLS-exporter code before tapping Trust. In R0.7 the invitation names a mailbox (`mbox:https://ntfy.sh`) instead of a LAN address; the computer's key is unknown until the code comparison, so pairing-channel offers are sealed with the invitation secret only.
2. **Consent**, separate from pairing. "Turn on ongoing recovery" requires a fresh screen-lock confirmation, then a dialog naming the computer, the folders, the Stop notification, the mailbox operator and the 90-day end. Only then is an encrypted consent record written under its own Keystore key (`arr.r07.persistent`). R0.6 pairings are never upgraded silently: their panel explains the change and needs the same consent.
3. **Each serving window** requires: consent present and not expired or paused, notifications enabled with the session channel visible, at least one folder grant still persisted, and a request signed by the pinned computer key. The phone then serves only folders that were authorised at pairing *and* still granted *and* requested. Approval prompts are denied automatically, so nothing new can be approved while the owner is away.

## Mailbox protocol

* Keys: `HKDF-SHA256(pairing secret, salt = phone pin ‖ computer pin)` gives an AES-256-GCM key and a topic seed. Both pins are exchanged only inside TLS 1.3 (QUIC encrypts client certificates), so an observer of the invitation alone cannot derive them.
* Each message carries a header (type, sender role, random ID, timestamp, expiry, job) signed with the sender's pinned Ed25519 device key, inside AEAD bound to the topic. The reader rejects any of: a wrong key or pin, a tampered body, a message moved to another topic, wrong direction or reflection, expiry, more than 5 minutes in the future, validity beyond the type's limit (signals 5 min, requests 7 days), oversize, or a duplicate ID.
* Topics are 128-bit derived names rotating daily, so the operator cannot link days without the secret. Requests are bound to a job ID; a finished, stopped or expired job is never revived by a replay. A stranger signing with the real channel key is rejected (`TestR07ScopeAndRevocation`).
* The mailbox can delay, drop, duplicate or reorder messages and can see sizes, times, IP addresses and topics. It cannot read, forge or authorise. File data never passes through it.

## Threats

| Threat | Containment in R0.7 | Residual risk and next step |
|---|---|---|
| **Stolen or compromised trusted Mac** | Keys in a non-synchronising Keychain item (`WhenUnlockedThisDeviceOnly`). The phone shows a notification with Stop during every copy and records it in Activity. Remove computer on the phone, or the **emergency stop code** from any computer, ends ongoing recovery at the next check-in. Consent lapses after 90 days. | A thief with the unlocked Mac account can copy authorised folders until one of these happens, including while the owner sleeps. The stop code works only if the owner kept it. A local process running as the user can call the helper. Hardware-bound keys and a per-use Mac prompt are future work. |
| **Lost phone** | The finder cannot read the Keystore-wrapped consent or pairing without the device unlocked. Turn off or removal stops checks. | A lost, unlocked phone can be used directly; out of scope. |
| **Revocation while the phone is offline** | Forget on the Mac and the emergency stop are sealed or MAC'd messages that wait in the mailbox. The stop topic is polled from consent time. | The ntfy cache lasts 12 hours. A phone offline longer than that misses the notice unless it is reposted; the app does not yet repost it. Remove on the phone is authoritative. |
| **Replayed or expired requests** | Job IDs, signed expiry, duplicate filter and per-type limits | — |
| **Credential storage and backup** | `allowBackup=false` and data-extraction rules cover the R0.7 preferences too. Separate Keystore aliases. Activity history holds counts and reasons only (`historyNeverContainsFileNames`). | No StrongBox or user-authentication binding: a key must work while the phone is locked to allow recovery. |
| **Reinstallation or replacement phone** | Reinstall clears Keystore and preferences, so pairing and consent are gone. A new phone needs new pairing. | The Mac keeps a dead record until forgotten. |
| **Untrusted mailbox or network** | AEAD, signatures and pinned TLS on the data path. An ICE path cannot be hijacked without the pinned keys. | The operator, network observers and STUN servers see addresses and timing. Denial of service by flooding a leaked topic is possible but needs the secret-derived name. |
| **Folder grants change** | Each check-in re-reads persisted grants. Revoked folders drop out; none left means no serving. New folders are never added without re-pairing. | — |
| **Recovery request authorisation** | Only the pinned computer key; no other role. Backup requests also obey the phone's own Wi-Fi and charging preferences. | Stop ends one job. A thief can create a new job; use Pause, Turn off or Remove. |
| **Metadata and logs** | Presence holds battery, charging, network class and folder count, readable only by the Mac. Public results contain no addresses, names, keys or invitations. | Kit diagnostics are filtered but still need the owner's review before sharing. |
| **Desktop app as an attack surface** | Loopback only, per-launch token in a SameSite=Strict HttpOnly cookie, exact Host check (DNS rebinding), Origin check on POST, 1 MiB bodies, strict CSP, no third-party code, text inserted with `textContent`. Measured: no token, wrong token and foreign Origin all return 403. | The insecure file store exists only for Linux evaluation and is labelled in the UI. |
| **Hidden operation** | No boot receiver, no accessibility service, no device admin, no exact alarms, no storage permission, no wake locks. Check-ins show nothing; any read shows the ongoing notification with Stop. The My Devices panel shows status, restrictions, next check and history. | Check-ins themselves are silent by design to save battery. The panel and the "Ongoing recovery ended" notice are the visible record. |

## Negative tests (synthetic)

Rendezvous: tampered, other pair key, other topic, unpinned sender, phone key claiming Mac role, wrong role, expired, future, overlong validity, garbage, oversized and duplicate across servers. Lifecycle: no check-in without consent; paused and blocked do not serve; forget, emergency stop and expiry end ongoing recovery; a stopped or done job is not served again; an idle job is spaced 30 minutes; unauthorised folder requests narrow to authorised ones; hidden notifications and revoked grants block; approval prompts are denied; history omits file names. Desktop: token, Host and Origin checks.

## Gates

Keep R0.7 debug-only until physical acceptance covers: consent, reboot plus first unlock, force-stop repair, Doze with and without Unrestricted, Samsung sleeping-app lists, Stop from the notification while locked, revoked folder, notifications off, emergency stop, and independent-network attempts in both directions. Repost forget and stop notices beyond the 12-hour cache before wider use. G2–G4 (public relay) stay closed.
