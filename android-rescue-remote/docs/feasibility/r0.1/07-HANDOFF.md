# R0.1-7. Handoff for Codex

Part of the [R0.1 addendum](README.md). Stops at the R0.1 architecture review gate. No product code, push, PR, merge or tag exists.

## State

| Item | Value |
| --- | --- |
| Branch | `kiro/remote-r0.1`, from `kiro/remote-r0` at `3f1788a11909e3a57ee192383a823e27d6969bea` |
| R0.1 commit | see the final report and `git log kiro/remote-r0.1` (a document cannot contain its own hash) |
| ZIP | `dist/r0.1/android-rescue-remote-R0.1-feasibility.zip` and `.sha256` (gitignored) |
| Rebuild the ZIP | `git archive --format=zip -o dist/r0.1/android-rescue-remote-R0.1-feasibility.zip kiro/remote-r0.1 android-rescue-remote/docs/feasibility/r0.1` plus each revised R0 file listed below |
| Revised R0 files | `README.md`, `01-EXECUTIVE_SUMMARY.md`, `04-ARCHITECTURE_OPTIONS.md`, `05-CONNECTIVITY_AND_COST.md`, `06-THREAT_MODEL.md`, `08-ROADMAP.md`, `09-PHYSICAL_VALIDATION_PLAN.md`, `12-HANDOFF.md` (all under `android-rescue-remote/docs/feasibility/`) |
| Unchanged | R0 experiments, R0 sources, application code, tests, scripts, workflows |

## Gates

Each gate is a small test the owner or Codex runs on their own accounts and hardware. None was run here.

| Gate | Question | Pass |
| --- | --- | --- |
| G1 | Can iroh run on Android (NDK build or a published artifact) and move 1 GiB between a phone and the Mac? | Builds on a clean machine; transfer byte-exact; path type recorded |
| G2 | Can libwebrtc on Android keep a persistent DTLS certificate and open a pinned channel to aiortc (or libdatachannel) on the Mac over Wi-Fi and a mobile network? | Channel opens; swapped fingerprint refused; 1 GiB byte-exact |
| G3 | Does a Free-plan Worker with a Durable Object relay ciphertext for a 2 hour session without hitting the CPU limit, and what does Cloudflare do at the quota? | Documented numbers; no card prompt; fail-closed at quota; resume works |
| G4 | Is a Tor onion service usable as a last-resort transport? | Optional; throughput and setup recorded |

## Next tasks

1. Review this addendum at the R0.1 gate. Answer O4 (revised), O12 (revised), O15 to O18.
2. M1 specification: write `PROTOCOL.md` with the three layers and the corrected pairing flow. Send the [reviewer questions](03-PAIRING_AND_TRANSPORT.md#5-questions-for-the-cryptography-reviewer) to the reviewer.
3. Run G2 first (cheapest, decides the main transport), then G3.
4. Investigate the X3b stalls (0 of 6 with real adapters) before choosing aiortc.
5. Run the physical tests P-C1 to P-C5 in the [validation plan](../09-PHYSICAL_VALIDATION_PLAN.md).

## What was and was not shown

See [evidence](05-EVIDENCE.md#summary-of-what-has-and-has-not-been-proven). In short: SIM for pairing and the two-transport file protocol, NET for one STUN and one iroh run on one network, nothing physical, no relay run, no Android build.

## Rules for the continuation

Keep the R0 boundaries: no custom cryptography, no paid or card-gated service, no SentriFace infrastructure, no change to Local, synthetic data in all tests. Re-read every provider term before relying on it ([sources](06-SOURCES.md)).
