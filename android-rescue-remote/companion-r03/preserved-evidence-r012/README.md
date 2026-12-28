# Android Rescue Companion · R0.12 evidence

**Host-qualified debug prototype.** Companion now carries the Syncthing engine and configures synchronisation with the paired Mac by itself. The real phone engine code, the desktop app, real Syncthing v2.2.0 programs and the Android app code ran on a Linux host (loopback TCP, a private loopback relay, Robolectric, headless Chromium, simulated owner taps). The Android engine binary was built and packaged but has not run on Android: no emulator, physical phone, macOS or public-relay result. Owner acceptance pending.

| Start here | What it contains |
|---|---|
| [Owner testing guide](../docs/PHYSICAL_ACCEPTANCE_R012.md) | Quick acceptance with the quick synchronisation test (15–20 minutes), sync phases, criteria |
| [Qualification](QUALIFICATION.md) | Capability matrix by evidence class, results, defects fixed, not run |
| [R0.11 and R0.12 compared](PERFORMANCE.md) | Live recovery regression, synchronisation direct and relayed, 1 GiB, memory, CPU, APK and install size |
| [Security and reliability review](SECURITY.md) | The engine's attack surface, controls, data-loss paths |
| [Integration readiness](../docs/INTEGRATION_READINESS_R012.md) | Stack, superseded decisions, blockers, rollback |
| [Dependencies and licences](NOTICES.md) · [MPL-2.0](LICENSE-Syncthing-MPL-2.0.txt) · [module licences](syncthing-v2.2.0-module-licences.txt) · [corresponding source](CORRESPONDING_SOURCE.md) | Syncthing v2.2.0 inventory and redistribution obligations |
| [Mind map](MINDMAP.md) | Setup, a window, recovery order |
| [Provenance](PROVENANCE.md) · [SHA256SUMS](SHA256SUMS) | Private artifact digests, signing continuity, rerun commands |
| [Desktop captures](gallery/desktop/README.md) · [Android renders](gallery/android/README.md) | 5 synchronisation captures, 4 new phone screens in 5 configurations |
| [Sanitised results](results/) | Go, race, vet, R0.12 tests, Android tests, lint, policies, APKs, engine build, benchmarks, kit and regression rehearsals, capture logs |
| [Decisions D-90–D-101](../docs/DECISIONS.md) · [Architecture](../docs/ARCHITECTURE.md) · [Roadmap](../docs/ROADMAP.md) | Engineering rationale and next items |
| [R0.11 evidence](../preserved-evidence-r011/README.md) | Unchanged history, including the superseded Syncthing decision |

Raw logs, receipts, keys, APKs, binaries, the engine, source archives and the debug keystore are excluded; their digests are in the provenance record. All files are synthetic.
