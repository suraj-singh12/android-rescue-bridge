# My Devices · experimental pairing on matching builds

Start pairing on the phone. Type the eight letters and numbers into the Mac's Pair field within two minutes. The dash is optional and letter case does not matter. In quick acceptance the input is hidden. Compare the **next** code on the phone and Mac. Choose Trust Mac only if every digit matches. If either screen is blank or different, stop. Restart pairing for a fresh code after a failed attempt. Never send either code in a report.

Old kits still use a private clipboard invitation. The standalone script from 3b016bd corrects an output filter that discarded indented comparison and approval lines. The short-code script needs the new desktop and phone together. Existing trusted devices, assisted invitations and custom mailbox or local simulations keep their original paths.

## Design and review boundary

The default My Devices mailbox is unchanged. The first three random symbols route the exchange publicly. The remaining five provide roughly 25 private bits. One response per window limits online attempts. A collision, mistype or hostile mailbox can consume an attempt. Never rely on this code as authorization. The Mac uses a fresh CPace request. The phone returns the existing full invitation protected with the exchange key via standard HKDF-SHA256 and AES-GCM, bound to that request. The Mac accepts only the configured server. Original device keys, random secret, pinned TLS, confirmation, explicit consent and Stop still apply. The mailbox sees timing, routing and opaque messages. It may retain them.

The experimental filippo.io/cpace dependency implements an early draft with ristretto255. This is a prototype exception proposed for review because Go has no standard PAKE. Require security and dependency review before integration. No signing, publishing or device acceptance is implied.

## Repeatable checks

From companion-r03 run bash acceptance/r012/test-pairing.sh and the Go checks in AGENTS.md. The paircode package tests shape, case, incorrect input, one-shot use and cancellation. The mobile persistent lifecycle test resolves a short code through a synthetic mailbox before comparing both TLS codes. Host loopback fixtures include macOS lo0 and Linux lo. On matching hardware check wrong code, fresh retry, Stop, mismatch rejection, successful enrollment and existing-device reconnect. Keep results separate from simulations.
