# Android Rescue Companion · R0.10 evidence

**Host-qualified debug prototype.** The real Go phone agent, the desktop app and the Android app code ran on a Linux host (loopback, Robolectric, headless Chromium, simulated owner taps); no emulator, physical phone, macOS or real-network result. Owner acceptance pending.

| Start here | What it contains |
|---|---|
| [Owner testing guide](../docs/PHYSICAL_ACCEPTANCE_R010.md) | Shortest acceptance (one command, about 15 minutes), phases, phone actions, criteria |
| [Qualification](QUALIFICATION.md) | Capability matrix by evidence class, results, measurements, setup actions, defects fixed, not run |
| [Security and privacy](SECURITY.md) | What changes are allowed and when, threats (compromised Mac, tricked owner, replay, names, uploads, providers, revocation, local page, logs), residual risks |
| [Syncthing embedding](SYNCTHING_EMBEDDING.md) | Primary sources, measurements and the decision not to embed |
| [Dependencies and licences](NOTICES.md) | Shipped, downloaded and test-only components; no new dependency |
| [Mind maps](MINDMAP.md) | Access modes, decisions, request flow |
| [Provenance](PROVENANCE.md) · [SHA256SUMS](SHA256SUMS) | Private artifact digests, signing continuity, toolchain, rerun commands |
| [Desktop captures](gallery/desktop/README.md) · [Android renders](gallery/android/README.md) | 19 desktop captures, 4 new phone screens in 5 configurations |
| [Sanitised results](results/) | Go package lists, race, vet, R0.10 tests, Android tests, lint, policies, APK verification, benchmark, kit rehearsal, R0.8 and R0.9 regressions, capture log |
| [Decisions D-73–D-80](../docs/DECISIONS.md) · [Architecture](../docs/ARCHITECTURE.md) · [Roadmap](../docs/ROADMAP.md) | Engineering rationale and next items |
| [R0.9 evidence](../preserved-evidence-r09/README.md) | Unchanged history |

No runtime screen recording was possible. Raw logs, journals, receipts, keys, APKs, binaries and the debug keystore are excluded; their digests are in the provenance record. All files shown are synthetic; the preview picture is generated.
