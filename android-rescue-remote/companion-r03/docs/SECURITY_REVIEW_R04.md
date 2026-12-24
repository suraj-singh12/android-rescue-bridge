# R0.4 independent security review

Scope: `android-rescue-remote/companion-r03/` at baseline `06f1faa737317ff715f1564625891bccaf4d734c` (branch `experimental/rescue-remote`): Go core, Android Companion, desktop test client and relay v0.3. Android Rescue Local was not touched. Review date: 24 December 2026.

> **Evidence class: source review, host tests and simulation.** No phone, emulator, Mac or Cloudflare deployment was used. Physical validation is **pending** (`PHYSICAL_ACCEPTANCE.md`).

Paths under `evidence/` refer to the R0.4 delivery archive (`android-rescue-remote-R0.4.zip`); evidence is not committed, as in earlier rounds. The qualification record is `QUALIFICATION_R04.md`.

## Method

1. Read every security-relevant source file end to end: `secure`, `proto`, `phone`, `desktop`, `transport`, `icequic`, `mobile`, the Android `session`, `saf` and `ui` packages, the manifest, and relay `index.js`, `token.js`, `governor.js` and the deploy guard.
2. Re-ran the preserved R0.3 suites on the baseline (`evidence/baseline/`) before changing anything. This found SR-07.
3. Scanned dependencies: `govulncheck` against a local copy of the Go vulnerability database (`golang/vulndb` commit `f764e30d5e27e614a783fcc8692f29c18c7a55e5`, 4,999 entries), `npm audit`, and the Gradle wrapper checksums.
4. For each confirmed defect, wrote a regression test and ran it against the **baseline** first. Every test that can compile against the baseline failed there (`evidence/baseline/regression-tests-on-baseline.txt`). Then fixed the defect and re-ran all suites.

The **ICE + QUIC architecture is kept.** No finding is a defect of the transport choice. All fixes are local to the component that had the defect.

## Findings

Severity is for this prototype's threat model (owner-started, time-limited, read-only sharing to one approved helper).

| ID | Severity | Area | Finding | Status | Regression test |
|---|---|---|---|---|---|
| SR-01 | **High** | Consent | The helper never saw the 6-digit code while the owner was deciding. `arr-desktop` printed the code only after approval, in the "connected" log line and the final JSON. The owner must tick "the helper read me this same code" before Allow, so the comparison that defends against a leaked invite could not take place. In practice the owner either denies every request or ticks the box without comparing. | **Fixed.** `desktop.Config.OnSAS` is called right after the TLS handshake and before the client waits for approval, only while the key is not yet approved. `arr-desktop` prints the code in a box. | `TestSASShownToHelperBeforeOwnerDecides`: the owner allows only if the desktop already showed the same code |
| SR-02 | Medium | Consent (Android) | `CompanionSessionService` removed the approval screen on any core `state` event. `waiting` is also emitted when an unrelated connection ends, such as the losing side of the direct/relay race or a closed lane, up to the 12–15 s idle timeout later. The prompt could vanish while the owner was comparing codes. The core then timed out, denied and ended the session. The R0.3 tests encoded a core behaviour that does not exist (`waiting` after a timeout; the real core sends `approval_closed` and ends the session). | **Fixed.** Only `connected` clears the prompt; timeout uses `approval_closed`; denial and stop end the session. | `ApprovalActivityTest.staysOpenWhenAnotherConnectionReturnsToWaiting`; `CompanionSessionServiceTest` updated |
| SR-03 | Medium | Quota (phone) | The phone accepted an unlimited number of extra QUIC lanes per direct session. Each lane holds a QUIC connection with 16–64 MiB receive windows and goroutines. An invite holder could open lanes before approval, and they would queue behind the prompt. This was roadmap item R-6. | **Fixed.** `transport.MaxExtraLanes = 3`, so 4 lanes in total, matching the desktop's maximum. Extra lanes are closed at once and a freed slot can be reused. | `TestPhoneCapsExtraLanes` (baseline: the 4th lane was served) |
| SR-04 | Low–Medium | Consent UI | The helper-chosen desktop name reached the prompt unfiltered and was cut at byte 64, which can split a UTF-8 character. Bidi overrides (`U+202E`), zero-width characters, newlines and escape sequences could make the prompt misleading, for example by placing a fake code under the name. | **Fixed.** `phone.DisplayName`: valid UTF-8; control, format, private-use and line/paragraph separators removed; whitespace collapsed; at most 40 characters; empty becomes "unnamed computer". | `TestDesktopNameSanitizedForPrompt` |
| SR-05 | Medium | Confinement (desktop) | `Download` joined the scope name into the destination path without validation. The relative path was checked, but the scope was not. A malicious or modified phone that announces and serves a scope `..` makes `--get ..:Library/LaunchAgents/x.plist --out ~/recovered` create `~/Library/LaunchAgents/x.plist`. A new file is never an overwrite, but that is enough for login persistence on macOS. The CLI needs the helper to type the path. A GUI that walks the phone's listing would do it automatically. | **Fixed.** `safeScope` accepts one plain path component only: not empty, `.`, `..`, slash, backslash, NUL or `.arr-partial*`. | `TestDesktopRejectsEscapingScopeNames` with a malicious simulated phone (baseline: `..` accepted, file written outside the destination) |
| SR-06 | Low | Integrity | The desktop accepted an `End` frame whose size and SHA-256 matched the bytes received even when fewer bytes than announced in `GetStart` had arrived. A buggy or malicious phone could get a truncated file published as "verified". | **Fixed.** The size must also equal the announced size; otherwise the file is quarantined. | `TestTruncatedTransferIsNotPublished` (baseline: published) |
| SR-07 | Low | Relay tokens; test defect | The relay accepted non-canonical base64url tokens. The 54th character carries 4 padding bits, so 16 strings decode to the same token. The R0.3 test `flipped_mac_bit` changed only that character. The token decoded unchanged in 511 of 2,000 trials (25.6 %), so the test was flaky. It failed on the first baseline re-run (`evidence/baseline/relay-npm-test.log`). R0.3 had reported 25/25. | **Fixed.** `verifyToken` re-encodes the decoded token and requires an exact match, returning `malformed` otherwise. The test now flips a data character, and new canonicalisation cases were added. | `02-token` (unit and HTTP cases), 3 consecutive runs 25/25 |
| SR-08 | Low | Secret hygiene | When a relay dial failed, the error string quoted the request URL including `&tok=<admission token>`. That string reaches stderr logs and the JSON `dials[].relay_err` report, which testers attach as evidence. | **Fixed.** The token is replaced by `REDACTED` in dial errors. | `TestRelayDialErrorDoesNotLeakAdmissionToken` (baseline: token in the message) |
| SR-09 | Low | Availability | A folder whose JSON listing exceeded 1 MiB failed with `listing too large`, even though up to 10,000 entries were allowed. That is about 6,000 long camera names. The R0.3 acceptance step A2 lists `DCIM`. | **Fixed.** The largest prefix that fits is returned with `truncated: true`. | `TestLargeListingIsTruncatedToFitOneFrame` (baseline e2e: 10,000-file folder failed; fixed: 5,991 entries, truncated) |
| SR-10 | Low | Resources (Android) | When a document provider answered `OpenFd` after the 30 s timeout, the detached descriptor was never closed. Go owns detached descriptors, so it leaked for the life of the process. | **Fixed.** A late descriptor is closed. | `TestLateSAFDescriptorIsClosed` |
| SR-11 | Low | Consent UI (Android) | The approval checkbox and Allow button accepted taps through other apps' overlays. Android 12+ already blocks most untrusted overlays, so this is defence in depth only. | **Fixed.** `filterTouchesWhenObscured` on both controls. | `ApprovalActivityTest.allowOnlyAfterConfirmation` |
| SR-12 | **High** | Dependencies | Go 1.25.1 is out of support. `govulncheck` reported that the code is **affected by 42 standard-library vulnerabilities**, among them `crypto/tls`, `crypto/x509`, `net/http`, `net/url` and `encoding/asn1`. It also found 8 vulnerabilities in imported packages and 20 in required modules, `golang.org/x/net` v0.58.0 and `golang.org/x/crypto` v0.55.0, that the code does not call. The phone's `libgojni.so` and the desktop binary embed this standard library. Several fixes exist only in Go 1.26.x. | **Fixed.** Go 1.26.12 is pinned with `toolchain go1.26.12`; the tarball checksum matched Google's published SHA-256. `x/net` is now v0.65.0, `x/crypto` v0.62.0 and `x/sys` v0.51.0. pion, quic-go and coder/websocket had no known vulnerabilities and are unchanged. Source scan and binary scans of `libgojni.so` and `arr-desktop-darwin-arm64` found none. `npm audit` found 0; wrangler 4.177.0 is the current release. | `evidence/final/govulncheck*.txt` |
| SR-13 | Low | Supply chain | The Gradle wrapper did not pin the distribution checksum. | **Fixed.** `distributionSha256Sum` is set to the official value. The wrapper JAR already matched the official checksum. | Build log |
| SR-14 | Low | Quota (relay) | The governor meters requests, upgrades and rows, but not Durable Object **duration** (Free plan: 13,000 GB-s/day, billed as 128 MB while active). One continuously active room uses 460.8 GB-s per hour, so about 28 room-hours of relaying per day exhaust it. On Workers Free the platform then fails requests rather than billing (§ "Cloudflare" below), so the zero-cost property holds. The governor's "below the Free limits" claim does not hold for duration. | **Open**, required before G3. Proposed: rooms add active seconds per batch (gap between messages, capped at 10 s) and the governor budgets 80 %. | — |
| SR-15 | Low | Relay client | The receiver does not enforce the flow-control window it advertised. A malicious relay can make an endpoint buffer about 256 × (256 KiB + 4 KiB) ≈ 65 MiB before back-pressure. | **Accepted.** The memory is bounded, and a malicious relay can always drop traffic. On the roadmap. | — |
| SR-16 | Info | Revocation | When the owner taps Stop during a relayed bulk transfer, the in-band `revoked` notice can be queued behind flow-controlled data and lost. The desktop then learns `revoked` from the authenticated refusal on its immediate reconnect. The phone keeps answering for 5 s. Data stops at once either way. Host rehearsal: refusal 0.12 s after Stop. | Accepted; covered by acceptance check A7 | rehearsal A7 |
| SR-17 | Info | Procedure | R0.3 acceptance step A3 asked for "a second run" to show `name (1)`. A second `arr-desktop` process has a new key and is refused by design (A9). | Fixed in the R0.4 procedure: the duplicate is requested within one run | rehearsal A3 |
| SR-18 | Info | Relay (residual) | Phone-role relay sockets need no token. Anyone who knows a route, which is derived from the invite secret and known to the relay operator, can displace the phone socket or spend the 5 bad-secret attempts that end a session. | Accepted (denial of service only; route is 128-bit) | — |
| SR-19 | Info | Desktop | After a fatal `revoked` on one item, `DownloadMany` still tries the remaining items. Each attempt is refused. | Not fixed (no security effect) | — |

### Areas checked without a new defect

- **Pairing.**
  - The invite carries the phone's SPKI pin, a 128-bit secret, the expiry and the relay URL.
  - The route is HKDF of the secret, so the relay cannot derive the secret.
  - The secret is compared in constant time and only inside TLS.
  - After 5 bad secrets the session is revoked.
- **Endpoint authentication.**
  - TLS 1.3 only, with ephemeral Ed25519 identities.
  - The desktop pins the phone on both paths: in the signaling answer, in the QUIC handshake, and again in `Connect`.
  - The phone binds the approved key at the TLS layer, both in `acceptClient` and on QUIC lanes through `pinVerifier`.
  - The SAS comes from the TLS exporter on both paths.
- **Consent.**
  - One prompt at a time.
  - Denial or timeout ends the whole session.
  - Allow requires the confirmation box; Deny is always available.
- **Scope confinement on the phone.**
  - `cleanRel` rejects `..`, absolute paths, backslashes and NUL.
  - Simulation uses `os.Root`.
  - On Android, `PathValidator` checks each segment, children are resolved by display name inside the picked tree only, and files open as read-only descriptors.
  - There are no storage permissions; the manifest policy check enforces this.
- **Session lifecycle.**
  - Core TTL 60 s–2 h; the UI offers 15, 30 or 60 min.
  - A watchdog timer, `START_NOT_STICKY`, `onTimeout`, `onTaskRemoved` and no boot receiver.
- **Revocation.**
  - State changes first, so new connections are refused at once.
  - Live connections close within 100 ms.
  - Refusals continue for 5 s, then all sockets close.
- **Relay.**
  - Fail-closed guard.
  - The admission header is always overwritten by the Worker.
  - Tokens are route-bound and valid for at most 24 h; desktops are required to present one.
  - Rooms with only a phone never forward.
  - Forwarding is synchronous, and per-room byte, time and message bounds apply.
- **Transfer integrity.**
  - Whole-file SHA-256 from the phone.
  - Resume requires the same size and mtime, and the phone re-hashes the prefix.
  - Files that grow or shrink are refused.
  - Saving never overwrites: `link`, or exclusive create.
  - A tampered file is quarantined.

## Cloudflare terms and zero-billing (item 3)

Re-checked on 24 December 2026; details in `relay-worker/docs/TERMS_REVIEW.md` § R0.4.

- **Permitted use: not established.**
  - All five cloudflare.com legal pages again returned HTTP 403 (`web_fetch`) or no connection (`curl`).
  - Search snippets and new secondary sources point the other way, for example a December 2026 community answer that proxy/VPN-like use of the CDN is prohibited.
- **Zero-billing operation.** Supported by the official documentation source (`cloudflare/cloudflare-docs` commit `2991f688b26724c882b1ab07957539b6069e6ae8`):
  - On Workers Free, exceeding the daily request limit returns Error 1027.
  - Exceeding any Durable Object free-tier limit makes operations fail.
  - Limits reset at 00:00 UTC.

  This is documentation of behaviour, not a contractual term.
- **Decision:** relay deployment **stays disabled**. `RELAY_ENABLED="0"` and the deploy guard are unchanged. The physical acceptance uses a relay on the helper's Mac, on the local network only.
