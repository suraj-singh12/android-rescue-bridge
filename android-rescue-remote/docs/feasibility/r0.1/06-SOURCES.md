# R0.1-6. Sources

Part of the [R0.1 addendum](README.md). Every external page used, the date read (all **2026-12-23**) and how. "Fetched" = page text retrieved and the relevant part read. "API" = read through the public GitHub, PyPI or Maven Central metadata API. "Snippet" = only a search excerpt was seen, so re-check before relying on it. Paraphrase only. R0 sources stay in [R0 sources](../11-SOURCES.md).

## Cloudflare (Workers Free, Durable Objects, TURN, tunnels)

| Topic | URL | How read | What it gave |
| --- | --- | --- | --- |
| Durable Objects pricing and free tier | <https://developers.cloudflare.com/durable-objects/platform/pricing/> | Fetched in full | Workers Free: only SQLite-backed objects. Free quotas: 100,000 requests per day and 13,000 GB-s per day (duration billed at 128 MB). Incoming WebSocket messages count at 20:1 as requests. Outgoing messages and protocol pings are not charged. Daily limits reset at 00:00 UTC. "If you exceed any one of the free tier limits, further operations on your Durable Objects may fail with an error." An object that is idle and eligible for hibernation is not billed for duration. A spending limit can be set on paid plans. |
| Durable Objects limits | <https://developers.cloudflare.com/durable-objects/platform/limits/> | Fetched in full | 32 MiB maximum received WebSocket message. Free: 5 GB total storage. Soft limit of 1,000 requests per second per object. CPU per request 30 s default (see conflict note in [matrix](02-COMPARISON_MATRIX.md#3-cloudflare-workers-free-and-durable-objects)). Overloaded objects return an error. |
| Workers limits | <https://developers.cloudflare.com/workers/platform/limits/> | Fetched | Free plan: 100,000 requests per day, 10 ms CPU per invocation, 128 MB memory, 50 subrequests per request. Over the daily limit Cloudflare returns Error 1027 (fail closed) or bypasses the Worker (fail open). No enforced response body limit. No hard wall-clock limit for HTTP requests while the client stays connected. Runtime updates give existing connections up to 20 minutes before they may be cut. |
| Workers pricing | <https://developers.cloudflare.com/workers/platform/pricing/> | Fetched | "By default, users have access to the Workers Free plan." Paid plan has a USD 5 per month minimum. No charge for data transfer or bandwidth. A WebSocket connection counts as one request (the upgrade); messages through a Worker are not requests. |
| Developer Platform service-specific terms | <https://www.cloudflare.com/service-specific-terms-developer-platform/> | Fetched (relevant sections) | Section "Cloudflare Developer Platform", items 1, 3 and 8: Cloudflare may temporarily limit requests that put an undue burden on its network, may limit or suspend access for suspected violations, and may block content it judges illegal or harmful. No explicit rule on bulk encrypted relaying and no HTML versus non-HTML clause in this section. The older network-wide clause is discussed in [R0 sources](../11-SOURCES.md#provider-terms-and-prices). |
| Realtime (SFU and TURN) pricing | <https://developers.cloudflare.com/realtime/sfu/pricing/> | Fetched | USD 0.05 per GB egress. The first 1,000 GB per month is free, shared by SFU and TURN. |
| Realtime TURN FAQ | <https://developers.cloudflare.com/realtime/turn/faq/> | Fetched in full | `stun.cloudflare.com` STUN is "free and unlimited". TURN is billed on data sent from the edge to the client. No TURN over TCP relaying (RFC 6062 not implemented). IPv4 relay addresses only. Credentials last at most 48 hours. Cloudflare cannot read WebRTC data channel content because DTLS is end to end. It sees IP addresses, ports and timing. |
| Card requirement for TURN | <https://community.cloudflare.com/t/no-cc-turn-free-tier/846152> | Snippet (community post, not official) | A user reports that using the free TURN tier requires a credit card or billing setup. Billing profile page <https://developers.cloudflare.com/billing/get-started/create-billing-profile/> (snippet): a primary payment method is required to purchase products. Treated as card-gated until Cloudflare says otherwise. |
| Quick Tunnels | <https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/> and <https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/index.md> | Snippet | No account needed. Intended for testing and development only. The 200 in-flight request cap comes from a third-party blog (<https://expose.dev/blog/cloudflare-quick-tunnels>, snippet). |

## iroh and QUIC

| Topic | URL | How read | What it gave |
| --- | --- | --- | --- |
| iroh repository | <https://github.com/n0-computer/iroh> | API and README | Apache-2.0 or MIT. Release v1.7.0 on 2026-12-10. Last push 2026-12-22. Built on QUIC ("noq"). Prebuilt `iroh-relay` server binaries for macOS and Linux in releases. |
| iroh relays | <https://docs.iroh.computer/concepts/relays> | Fetched in full | Relays route encrypted traffic until a direct path exists, cannot read traffic. "Roughly 9 out of 10" networks allow a direct connection (vendor statement, not verified). Production relays are a paid plan (Pro shared, dedicated). Self-hosting the open-source relay is allowed. |
| iroh public relays | <https://docs.iroh.computer/iroh-services/relays/public> | Fetched in full | Free, no authentication, "development and hobby use only". No SLA. Only the latest stable release supported. Traffic is rate-limited. The relays see source and destination IP addresses, times and volume. |
| iroh rate limiting | <https://docs.iroh.computer/relays/rate-limiting> | Fetched in full | Public relay limits are not published. The limit is per connection and applies only while traffic is relayed. A self-hosted `iroh-relay` has rate limiting off by default. |
| iroh DNS address lookup | <https://docs.iroh.computer/connecting/dns-address-lookup> | Snippet | Public lookup servers are rate-limited with no guaranteed uptime. |
| iroh bindings | <https://github.com/n0-computer/iroh-ffi> | API and README files | Release v2.0.0 (2026-12-21), Apache-2.0 or MIT. Swift, Kotlin, Python and JS generated with UniFFI. PyPI package `iroh` 2.0.0 ships wheels for macOS arm64 (no x86_64 macOS wheel), Linux and Windows. The Kotlin README describes building for Android with the NDK. No Maven Central artifact was found. |
| dumbpipe | <https://github.com/n0-computer/dumbpipe> (release v0.40.4, 2026-12-11) | API, README, release asset | Official prebuilt macOS arm64 binary used in experiment X2. Licence files are Apache-2.0 and MIT. Tickets carry an endpoint id plus addresses; the connection is encrypted with TLS. |

## WebRTC stacks

| Topic | URL | How read | What it gave |
| --- | --- | --- | --- |
| libdatachannel | <https://github.com/paullouisageneau/libdatachannel> | API and README | MPL-2.0 since 0.18. v0.25.0 (2026-11-29), last push 2026-12-21. C++ with C API. Lists Android, macOS and Linux. Release assets contain only Windows prebuilt libraries. Bindings listed: Rust, Node.js. Android wrapper listed: <https://github.com/swarm-cloud/datachannel-native> (not examined). Configuration has certificate type (ECDSA or RSA) and certificate and key fields. Interoperates with browsers and "other WebRTC libraries". |
| aiortc and aioice | <https://github.com/aiortc/aiortc>, PyPI `aiortc` 1.18.0, `aioice` 0.15.1 | API, installed in scratch venv | BSD-3-Clause. Both require Python 3.11 or newer. Active (pushes in December 2026). Depends on `av`, `cryptography`, `pylibsrtp`, `pyee`, `dnspython`, `ifaddr`. Default configuration contains a public Google STUN server. |
| Android libwebrtc builds | Maven Central `io.github.webrtc-sdk:android:150.7871.10` (updated 2026-12-08, source <https://github.com/webrtc-sdk/android>, MIT) and `io.getstream:stream-webrtc-android` (<https://github.com/GetStream/webrtc-android>, Apache-2.0) | API (Maven metadata, repository listing, HTTP HEAD) | Maintained prebuilt AARs. The webrtc-sdk AAR is about 49 MB. The Google-published `org.webrtc:google-webrtc` was not found as a maintained artifact. Licences of the wrapped libwebrtc not re-read (upstream is BSD-3). |
| WebRTC data channels | <https://www.rfc-editor.org/rfc/rfc8831.txt> | Fetched | Senders should keep messages to 16 KB without interleaving. Larger single messages need negotiated limits. |
| WebRTC security architecture | <https://www.rfc-editor.org/rfc/rfc8827.txt> | Fetched | Peers know the other side's identity only as far as the signaling path can be trusted, unless an identity assertion binds the DTLS fingerprint. This is why the design pins fingerprints at pairing. |
| TLS exporter and channel bindings | <https://www.rfc-editor.org/rfc/rfc9266.txt> | Fetched (header) | `tls-exporter` channel binding for TLS 1.3. Needs an exporter API. Python 3.15.2 `ssl` has none (checked in experiment X4 check 7). |
| Other RFCs | RFC 8445 (ICE), 8489 (STUN), 8656 (TURN), 9000 and 9001 (QUIC), 7250 (raw public keys) | Not read | Cited by subject only. |

## Other candidates

| Topic | URL | How read | What it gave |
| --- | --- | --- | --- |
| Oracle Cloud Free Tier | <https://www.oracle.com/in/cloud/free/faq/> and <https://docs.oracle.com/iaas/Content/FreeTier/freetier.htm> | Snippet (official pages) | Credit or debit card used for identity verification; "Your credit card will not be charged unless you upgrade your account." A card and a mobile number are needed to sign up. Idle compute reclaim and 10 TB egress figures remain secondary (see R0 sources). |
| Tor onion services | <https://community.torproject.org/onion-services/overview/> | Snippet (official) | Onion services need no open ports and only make outgoing connections. Android embedding: <https://github.com/guardianproject/tor-android> (licence field not asserted by GitHub; not examined). |
| Tailscale Personal | <https://tailscale.com/kb/1251/pricing-faq/> | Snippet (official) | Up to 3 users and 100 devices; "not intended for business use". |
| Magic Wormhole | <https://github.com/magic-wormhole/magic-wormhole>, <https://github.com/magic-wormhole/magic-wormhole-transit-relay/blob/master/docs/running.md>, <https://magic-wormhole.readthedocs.io/en/latest/welcome.html> | Snippet and API | MIT. The default transit relay is run by the author. Bulk data goes direct or through a transit relay. Python and Rust only; no Android library examined. |
| ntfy | <https://github.com/binwiederhier/ntfy>, <https://github.com/binwiederhier/ntfy/issues/1265> | API and snippet | Apache-2.0. Public server free tier reported at 250 messages per day (issue thread, not official docs). |
| coturn, Syncthing, headscale, aioquic, quinn, Pion | GitHub repositories | API (licence and last push only) | coturn (licence not asserted by GitHub; BSD-style per project, verify), Syncthing MPL-2.0, headscale BSD-3-Clause, aioquic BSD-3-Clause, quinn Apache-2.0, Pion WebRTC MIT. All pushed within days of 2026-12-23. Not examined further. |
| Firebase, other free signaling services | none | Not researched | Excluded for time. Not recommended as a dependency. |

## Network probes run from this Mac (no pages)

| Probe | What it contacted | Data |
| --- | --- | --- |
| X1 | `stun.cloudflare.com:3478` and `stun.l.google.com:19302` over UDP, IPv4 and IPv6, 2 Binding requests each | STUN Binding requests only. No payload. |
| X2 | iroh default public relay and discovery services (n0.computer), through the official `dumbpipe` binary, four connect attempts (two exploratory, one script run that timed out while carrying a 4 MiB file, one final run) | Roughly 7 MB of synthetic random bytes in total (upper estimate from the observed rates), plus handshakes. Under the 10 MB limit. The route used (relay or direct) was not observed. |
| X3 | Nothing beyond loopback (an exploratory debug run with aiortc's default configuration contacted Google's public STUN once; that run is not part of the committed experiment) | none |
| Downloads | `dumbpipe` v0.40.4 macOS arm64 (2.6 MB), Python packages for aiortc (about 105 MB with cache) | Deleted with the scratch folder |
