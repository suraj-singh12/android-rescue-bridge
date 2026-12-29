# My Devices · experimental pairing on matching builds

Start pairing on the phone. It shows one **Pairing code** of eight letters and numbers (`XXXX-XXXX`). Type it into the Mac's **Pairing code** field within two minutes. The dash is optional and letter case does not matter; the Mac page groups it as you type and the terminal kit reads it hidden. Both screens then ask **Do these match?** next to a second code derived from the pinned TLS connection. That is a visual check only: never type it anywhere. Choose Trust Mac only if every digit matches. If either screen is blank or different, stop. Restart pairing for a fresh code after a failed attempt. Never send either code in a report.

Old kits still use a private clipboard invitation. The standalone script from 3b016bd corrects an output filter that discarded indented comparison and approval lines. The short-code script needs the new desktop and phone together. Existing trusted devices, assisted invitations and custom mailbox or local simulations keep their original paths.

## Design and review boundary

The default My Devices mailbox is unchanged. The first three random symbols route the exchange publicly. The remaining five provide roughly 25 private bits. One response per window limits online attempts. A collision, mistype or hostile mailbox can consume an attempt. Never rely on this code as authorization. The Mac uses a fresh CPace request. The phone returns the existing full invitation protected with the exchange key via standard HKDF-SHA256 and AES-GCM, bound to that request. The Mac accepts only the configured server. Original device keys, random secret, pinned TLS, confirmation, explicit consent and Stop still apply. The mailbox sees timing, routing and opaque messages. It may retain them.

The experimental filippo.io/cpace dependency implements an early draft with ristretto255. This is a prototype exception proposed for review because Go has no standard PAKE. Require security and dependency review before integration. No signing, publishing or device acceptance is implied.

## Repeatable checks

From companion-r03 run bash acceptance/r012/test-pairing.sh and the Go checks in AGENTS.md. The paircode package tests shape, case, incorrect input, one-shot use and cancellation. The mobile persistent lifecycle test resolves a short code through a synthetic mailbox before comparing both TLS codes. Host loopback fixtures include macOS lo0 and Linux lo. On matching hardware check wrong code, fresh retry, Stop, mismatch rejection, successful enrollment and existing-device reconnect. Keep results separate from simulations.

## Automatic update before pairing

Use the current acceptance launcher. It reads the private repository name from the Mac's Android Rescue R07/private-kit-repository file. An authenticated GitHub CLI fetches deliveries/companion-r012.json from main for each new pairing run. The private delivery record must explicitly approve the short-v1 pair. An unavailable or held manifest stops the run before phone changes. A stale local bundle alone never qualifies.

The record pins package, version, the R0.9 signer fingerprint and a SHA-256 for each of apk and desktop. The build operator must verify the actual APK certificate, permissions, package and protocol before approving hashes. Only matching bytes from the kit or cache are reused. Otherwise each asset_id must identify an approved private GitHub release asset in that repository. No public APK discovery. The launcher checks both artifacts before device setup, runs adb install -r only when needed and reads back the base APK SHA-256 even after ADB reports success. It never uninstalls to resolve a signing conflict. USB authorization and Android confirmation prompts remain under owner control.

Run bash acceptance/r012/test-install.sh and bash acceptance/r012/test-pairing.sh from companion-r03 to exercise the fake GitHub and ADB paths without touching a phone. A passing simulation does not establish that an approved private build exists.

## A1-03 audit (issue #93)

Audited at `623b1984`. Corrections on `fix/93-short-pairing-delivery`:

- The comparison is labelled **Do these match?** and called a visual check on the phone's trust screen, the Mac page and the terminal (`comparisonText`, `TestComparisonTextIsAVisualCheck`). The phone labels the typed value **Pairing code**.
- The kit's `device_id` no longer treats a locked or unavailable Keychain, a helper error or damaged output as "no paired phone". It stops with "No new pairing was started" (`test-pairing.sh` case 2). A saved phone is reused without a code (case 3). The phone already refuses to save a pairing over an existing one (`PersonalStore.save`), and the Mac store refuses duplicates (`ErrExists`).
- `TestShortCodeTrustSurvivesCompleteRestart` pairs with a short code, rebuilds both sides only from their persisted records, and proves the next authorised recovery uses the same pinned key with no invitation, code, comparison or approval prompt and without changing the stored trust.

Unchanged and still open for independent review: `filippo.io/cpace v0.0.0-20210101143347-24d601e2e469` implements an early CPace draft (draft-irtf-cfrg-cpace-01) over ristretto255 (`gtank/ristretto255 v0.1.2`). It is an unreleased pseudo-version, has had no published audit, and the CFRG draft has changed since. The design does not depend on it for authorisation: the transferred invitation still carries the phone's pinned key and secret, and first trust still needs the TLS-exporter comparison and Trust Mac on the phone. The privacy trade-offs above (routing prefix, mailbox metadata and retention, about 25 private bits per two-minute window, one attempt per window) are unchanged. A security review of the dependency and protocol binding is required before integration.
