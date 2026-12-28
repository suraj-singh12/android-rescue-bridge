# Android Rescue Companion · R0.11 evidence

**Host-qualified debug prototype.** The real Go phone agent, the desktop app and the Android app code ran on a Linux host (loopback, Robolectric, headless Chromium, simulated owner taps, real Syncthing for the embedding prototype); no emulator, physical phone, macOS or real-network result. Owner acceptance pending.

| Start here | What it contains |
|---|---|
| [Owner testing guide](../docs/PHYSICAL_ACCEPTANCE_R011.md) | Quick acceptance in one command (10–15 minutes), extended phases, criteria |
| [Qualification](QUALIFICATION.md) | Capability matrix by evidence class, results, R0.10 comparison, defects fixed, not run |
| [Security and reliability review](SECURITY.md) | R0.6–R0.11 self-review: privileges, broad storage, revocation, data loss, older clients, Google Play |
| [Integration readiness](../docs/INTEGRATION_READINESS_R011.md) | Branch dependencies, merge sequence, superseded decisions, blockers, rollback |
| [Syncthing decision](SYNCTHING_INTEGRATION.md) | On-demand prototype, packaging measurement, decision not to embed |
| [Dependencies and licences](NOTICES.md) | No new dependency |
| [Mind maps](MINDMAP.md) | Reach, folder operations, the stack |
| [Provenance](PROVENANCE.md) · [SHA256SUMS](SHA256SUMS) | Private artifact digests, signing continuity, rerun commands |
| [Desktop captures](gallery/desktop/README.md) · [Android renders](gallery/android/README.md) | 13 desktop captures, 5 new phone screens in 5 configurations |
| [Sanitised results](results/) | Go, race, vet, R0.11 tests, Android tests, lint, three policies, APKs, benchmarks, Syncthing measurements, kit and regression rehearsals, capture log |
| [Decisions D-81–D-89](../docs/DECISIONS.md) · [Architecture](../docs/ARCHITECTURE.md) · [Roadmap](../docs/ROADMAP.md) | Engineering rationale and next items |
| [R0.10 evidence](../preserved-evidence-r010/README.md) | Unchanged history |

Raw logs, receipts, keys, APKs, binaries and the debug keystore are excluded; their digests are in the provenance record. All files are synthetic.
