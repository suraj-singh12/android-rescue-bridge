# R0.8 · security review of the reliability and availability changes

Focused review by the implementing agent, with synthetic negative tests. Not an independent audit. Everything stays debug-only; the release manifest is unchanged and enforced by `checkReleaseManifestPolicy`. The [R0.7 review](../preserved-evidence-r07/SECURITY.md) remains in force for consent, the mailbox protocol, revocation and the desktop app; this record covers what R0.8 adds or changes.

## What still authorises a read

Unchanged from R0.7: pairing with code comparison, a separate consent record, and per window a signed request from the pinned computer key, notifications visible, grants still held, folders narrowed to authorised ∩ granted ∩ requested, and approval prompts denied. R0.8 adds no new way to start serving. A wake, a fast check or a fallback request only leads to the same check-in and the same checks.

## New surfaces

| Surface | What an attacker could try | Containment | Residual risk |
|---|---|---|---|
| **Exported UnifiedPush receiver** (debug manifest, required by AND_3) | Another app sends `MESSAGE`, `NEW_ENDPOINT`, `UNREGISTERED` or `REGISTRATION_FAILED` | Every intent must carry the random registration token (UUID, kept in app preferences). Unknown tokens are ignored. `MESSAGE` only schedules the normal check-in, merged within 30 s, so it cannot read or approve anything and cannot run checks faster than every 30 s. `NEW_ENDPOINT` accepts only `https://` URLs up to 1000 characters. The policy check allows exactly this receiver with exactly these four actions. | An app that learns the token (for example the distributor itself) can cause extra check-ins or end instant wake. Neither exposes data. |
| **Exported `RaiseService`** | Bind to it | Returns a binder only for the RAISE_TO_FOREGROUND action and does nothing else | A binder lets Companion start a visible foreground service, which still shows Stop |
| **Wake endpoint** | Use the push URL to wake the phone repeatedly | The endpoint is a capability URL. The phone sends it to the Mac only inside a sealed, signed check-in message. The desktop page never receives it (`v.Wake = nil`); logs and diagnostics omit it. Payload is the fixed byte `w`, RFC 8291-encrypted, with a TTL no longer than the request's validity. The phone keeps no decryption key because it never reads the payload. | The distributor and its push server see wake timing. A leaked endpoint allows wake spam, limited to one check-in per 30 s. Turn off instant wake to rotate it. |
| **Distributor choice** | A malicious distributor app | Companion lists installed distributors and the owner picks one. The distributor learns only that a wake arrived. | The owner must trust the chosen app as they would any push service |
| **Fast checks while charging** | — | Same check-in, only while charging | None new |
| **Mailbox fallback** | Read or alter file data stored on ntfy.sh; replay chunks; push file data without consent | Off by default; requires `Consent.fallback` on the phone **and** `Spec.Fallback` on the job. Chunks use AES-256-GCM with a key derived from the pairing (label "arr-r08 attachment key v1"); additional data binds the job, scope, path and offset, so chunks cannot be moved between files or jobs. The ciphertext's SHA-256 is signed in the sealed message. The Mac verifies the full-file hash before publishing and never overwrites. Phone-enforced budgets (16 MiB per 3 h, 96 MiB and 120 messages per day, 64 MiB per file). | ntfy.sh stores ciphertext for up to 3 hours and sees sizes, timing and IP addresses. File sizes are visible in chunk counts. This narrows the R0.7 invariant "the mailbox never carries file data" for debug builds and only with consent (D-59). |
| **Router port mapping** (Mac) | A stranger connects to the mapped port | Only the Mac's own ICE ports are mapped, only during a recovery window, and removed at the end (one-hour lifetime as a backstop). Anything arriving must complete ICE with the session credentials and pinned QUIC/TLS 1.3, so unauthenticated traffic is dropped. Mapped addresses that are private, CGNAT, loopback or link-local are not offered. | Port scanners can see an open UDP or TCP port for the window. UPnP on some routers is itself insecure; the Mac only uses it and changes no router setting beyond the mapping. `--no-portmap` disables it. |
| **ICE-TCP listener** (Mac) | Connect to the passive TCP port | Same ICE and pinned TLS checks as UDP; only open per window | Exposure equals the mapped port above |
| **IPv6 candidates** | Learn the phone's or Mac's global IPv6 address | Candidates travel only in sealed offers | The peer and observers on the path see the address; global IPv6 addresses can be more identifying than NATed IPv4. Android normally uses temporary (privacy) addresses. |

## Revocation and stale requests

* **Stale requests.** A request whose signed timestamp is older than the current consent's start (`Since`) is ignored and counted (`Result.Ignored`). Turning recovery off and on, or re-pairing, therefore discards every queued request. Requests still expire after their signed validity (at most 7 days, re-posted for 3).
* **Revocation beyond the cache (closes R7-1).** On Forget the Mac pre-seals forget notices for the next 30 daily topics and reposts them every 6 hours, so a phone offline for longer than the 12-hour ntfy cache still sees one when it returns. The emergency stop is kept and reposted for 7 days. Removal on the phone stays authoritative and immediate.
* **Instant wake ends with consent.** Turn off, Remove computer, expiry and the emergency stop all unregister from the distributor and clear the token and endpoint.
* **Low battery.** Preventive copies are refused below 30 % when not charging. Owner-requested recovery is still served, because that is the point of a rescue.

## Negative tests (synthetic)

New in R0.8:

* Fallback refused without the phone's consent (`TestR08Fallback`, reason "the phone's owner has not allowed the mailbox fallback"; `AvailabilityTest.fallbackNeedsOwnerConsentAndTheRequest`).
* Fallback chunks rejected for another job, file, offset or pairing, a hash mismatch, tampering with a recomputed hash, and truncation (`TestFileAttachmentRejections`).
* Per-window, per-day and per-message budgets enforced and rolled over (`TestFallbackBudget`).
* Requests older than the current consent ignored, and forget notices outliving the cache (`TestR08ForgetOutlivesCache`).
* Mapped addresses that are private, CGNAT, loopback or link-local rejected (`TestUsable`).
* Wake encryption matches the RFC 8291 vector (`TestRFC8291Vector`).
* Wake receiver ignores wrong tokens and plain-HTTP endpoints, merges a burst into one check-in, and ignores the old token after revocation (`AvailabilityTest.instantWakeRegistersAndOnlyHonoursOurToken`).
* Debug and release manifest policies pass with only the components listed above.

Not unit tested: refusal of files over 64 MiB by mailbox (code path in `personal.Fallback.get`).

All R0.7 negative tests still pass.

## Gates

Keep R0.8 debug-only. Before wider use, physical acceptance must also cover: instant wake with the real ntfy app while locked and dozing, the expedited-job path when a foreground start is refused, fast checks while charging, the fallback on a real UDP-blocking network with ntfy.sh, port mapping on at least one real router, IPv6 between two real networks, and reboot plus first unlock with instant wake on. G2–G4 (public relay) stay closed.
