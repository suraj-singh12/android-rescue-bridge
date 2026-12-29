# My Devices · experimental pairing on matching builds

Start pairing on the phone. Type the eight letters and numbers into the Mac's Pair field within two minutes. The dash is optional and letter case does not matter. In quick acceptance the input is hidden. Compare the **next** code on the phone and Mac. Choose Trust Mac only if every digit matches. If either screen is blank or different, stop. Restart pairing for a fresh code after a failed attempt. Never send either code in a report.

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
