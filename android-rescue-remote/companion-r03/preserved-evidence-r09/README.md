# Android Rescue Companion · R0.9 evidence

**Host-qualified debug prototype.** Real restic, rest-server, rclone and Syncthing ran on loopback with simulated phones; no emulator, physical, macOS, provider or independent-internet result. Owner acceptance pending.

| Start here | What it contains |
|---|---|
| [Owner testing guide](../docs/PHYSICAL_ACCEPTANCE_R09.md) | One command, phases, phone actions, one-time setup per method, acceptance criteria |
| [Engines compared](ENGINES.md) | Six candidates, three prototypes, equal-workload measurements, primary sources, decisions, recommended architecture |
| [Qualification](QUALIFICATION.md) | Capability matrix by evidence class, results, R0.8 vs R0.9, defects fixed, not run, broken-phone expectations |
| [Security and privacy](SECURITY.md) | Boundaries, secrets, threat review (lost phone, compromised Mac, stolen credentials, malicious storage, revocation, key loss, retention, logs), negative tests |
| [Dependencies and licences](NOTICES.md) | Shipped, downloaded and test-only components with versions, digests and licences |
| [Mind maps](MINDMAP.md) | Recovery methods and decisions |
| [Provenance](PROVENANCE.md) · [SHA256SUMS](SHA256SUMS) | Private artifact digests, signing continuity, toolchain, rerun commands |
| [Desktop captures](gallery/desktop/README.md) · [Android renders](gallery/android/README.md) | 14 desktop captures, 15 phone renders |
| [Sanitised results](results/) | Go and Android test lists, race summary, R0.9 simulation log and CSV, engine benchmarks, rehearsals, inherited simulations, policies, APK verification, capture log |
| [Decisions D-64–D-72](../docs/DECISIONS.md) · [Architecture](../docs/ARCHITECTURE.md) · [Roadmap](../docs/ROADMAP.md) | Engineering rationale and next items |
| [R0.8 evidence](../preserved-evidence-r08/README.md) | Unchanged history |

No runtime screen recording was possible. Raw logs, journals, keys, APKs, binaries and the debug keystore are excluded; their digests are in the provenance record. The recovery code visible in one capture belongs to a deleted throwaway test repository.
