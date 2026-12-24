# Android Rescue Companion — R0.3 prototype

R0.3 is an installable Android Companion prototype, with a desktop test client, a hardened zero-cost relay and the transport qualification. It sits at the **prototype acceptance gate** and is not integrated with Android Rescue Local, which is unchanged.

> All results come from simulations and host builds. Nothing ran on a physical phone, an emulator (none available) or a Mac. See [TEST_REPORT.md](TEST_REPORT.md).

| Directory | Contents |
|---|---|
| `core/` | Go module. Recovery protocol, session security, ICE+QUIC direct path, relay client, the gomobile `mobile` package, `arr-desktop` (macOS/Linux/Windows test client), `arr-phone` (host simulator), `arr-qualify` (suites) |
| `android/` | Java app `com.androidrescue.remote.companion`, Gradle build, Robolectric tests, TEST-ONLY signing, gomobile pipeline |
| `relay-worker/` | Cloudflare Worker + SQLite Durable Objects relay v0.3: fail-closed, admission tokens, quota governor, rate limit. **Deployment disabled.** |
| `bench/transport/` | Identical-condition comparison of Pion, tuned Pion, ICE+QUIC and iroh |
| `spec/mobile_api.go` | Go ↔ Android contract |
| `docs/` | This documentation |

| Document | Purpose |
|---|---|
| [TRANSPORT_SELECTION.md](TRANSPORT_SELECTION.md) | Comparison and final transport recommendation |
| [ARCHITECTURE.md](ARCHITECTURE.md) | How the Companion, core, desktop and relay fit together |
| [THREAT_MODEL.md](THREAT_MODEL.md) | Updated threat model |
| [DECISIONS.md](DECISIONS.md) | D-23…D-36 |
| [ROADMAP.md](ROADMAP.md) | Gates and next items |
| [TEST_REPORT.md](TEST_REPORT.md) | Results, defects fixed, limits |
| [PHYSICAL_ACCEPTANCE.md](PHYSICAL_ACCEPTANCE.md) | Minimal device procedure |
| [REPRODUCE.md](REPRODUCE.md) | Commands |
| `relay-worker/docs/` | Relay design, wire protocol, terms review |
| `android/docs/` | Android test environment, core integration notes |
