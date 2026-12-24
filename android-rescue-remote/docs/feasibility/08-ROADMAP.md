# 8. Development roadmap

Part of the [feasibility package](README.md). Follows the repository workflow in the [root AGENTS](../../../AGENTS.md): one issue, one issue branch and one reviewed PR to `dev` per milestone, exact-commit qualification, and no promotion or publication without explicit owner authorization. Milestones after M0 start only after the owner accepts the architecture ([handoff](12-HANDOFF.md#open-decisions)).

Sizes are relative (S, M, L) and are not schedules. They are not estimates in days because the Android toolchain and device access are unknown.

## Overview

| Milestone | Name | Size | Starts when | Key output |
| --- | --- | --- | --- | --- |
| M0 | Feasibility (this package) | done | now | Architecture for review |
| M1 | Protocol and security specification | S | owner accepts architecture | Wire spec, pairing proof, test vectors, expert review |
| M2 | Relay, Mac client and mock phone | M | M1 accepted | Standard-library relay, client and simulator with automated tests |
| M3 | Android Companion prototype | L | M1 accepted, toolchain verified | Installable app, read-only file service, first physical smoke test |
| M4 | Local integration behind a flag | L | M2 done | Source interface, Internet option, identity class, amended docs |
| M5 | Reliability on real phones and networks | M | M3 and M4 done | Measured results against targets, fixes |
| M6 | Security qualification | M | M5 done | Independent review, fuzzing, relay test, release signing process |
| M7 | Release candidate and owner acceptance | S | M6 done | User guide, exact-commit qualification, physical acceptance record |
| M8 | Optional: Share to phone | M | M7 released | Send files to `Download` with no-clobber |
| M9 | Optional: direct path or ADB expert mode | L | owner request | Separate decision records |

M2 and M3 can proceed in parallel after M1. M4 needs only the M2 simulator, not the Android app.

## M0. Feasibility

Done by this package. Exit: the owner (or Codex on the owner's behalf) accepts or amends the recommendation and answers at least O1, O2, O3, O5 and O7.

## M1. Protocol and security specification

- **Objective and scope.** Turn the sketches in [options](04-ARCHITECTURE_OPTIONS.md#protocol-sketch-non-normative) into a versioned specification and decide the open security questions in the [threat model](06-THREAT_MODEL.md#open-security-questions-for-the-reviewer). No product code.
- **Dependencies.** Owner decisions O1, O2, O3, O7, O8, O9.
- **Deliverables.** `PROTOCOL.md` in Remote docs: frames, operations, error codes, versioning, limits. Pairing and session state machines. Key custody decision. Test vectors. Updated threat model. An invite format.
- **Acceptance.** A reviewer who did not write it can implement a mock phone from the document alone. A named cryptography-competent reviewer signs off the pairing proof.
- **Required tests.** Review only. Vectors are checked by the M2 tests.
- **Risks and decisions.** Pairing proof choice (fingerprint binding or a PAKE library, which adds a dependency). Android minimum API.
- **Exit.** Specification merged to `dev`; open items listed with owners.

## M2. Relay, Mac client and mock phone

- **Objective and scope.** Standard-library blind relay with limits; Mac-side client library (pairing, mutual TLS, framing, resume ledger); a mock phone usable by tests. Lives under `android-rescue-remote/`. No Local changes yet.
- **Dependencies.** M1.
- **Deliverables.** Relay, client, mock phone, systemd example, CI job for these tests, a short operations note. Existing prototype files untouched.
- **Acceptance.**
  - Everything in experiments [E2](10-EXPERIMENTS.md#e2-end-to-end-mutual-tls-through-a-blind-relay) and [E3](10-EXPERIMENTS.md#e3-chunked-resumable-transfer-over-a-flaky-relay) is an automated test with the production code, plus relay caps, hello timeout, byte and idle caps, and concurrent session isolation.
  - Frame parser fuzzing for 1 hour without crash or hang (provisional).
  - Relay under 100 concurrent idle connections stays responsive and refuses beyond the cap (E1 shows today's relay has no cap).
- **Required tests.** Unit, loopback integration, fault injection (drop at random offsets, half-close, slow reader), TLS misconfiguration refusal.
- **Risks.** Python 3.9 `ssl` limits (no exporter API). Decide in M1.
- **Exit.** CI green, no live relay deployed.

## M3. Android Companion prototype

- **Objective and scope.** A new visible app: invite and pairing, session start with scope and duration, read-only file service (list, stat, walk, read, hash), foreground service with notification and Stop, `START_NOT_STICKY`, no boot receiver, Keystore key. No Share, no install, no shell.
- **Dependencies.** M1. A working Android toolchain, which the repository does not currently verify (the prototype's AGP 9.4.0 and Gradle 9.6.0 versions are untested; see [assessment](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md#6-unsupported-assumptions-in-remote)). The owner must provide a machine and phone.
- **Deliverables.** Source, build script that works from a clean checkout, signed debug APK, unit tests, instrumentation tests on an emulator, a pairing and session walkthrough.
- **Acceptance.**
  - Pairs with the M2 Mac client and serves a 100 MB synthetic file with matching SHA-256 on at least one physical phone and one emulator, recorded as such.
  - Notification and Stop work. Task Manager stop ends the session cleanly (P-B4).
  - No permission beyond what the [matrix](03-CAPABILITY_MATRIX.md) lists.
- **Required tests.** JVM unit tests for path confinement and scope; instrumentation tests; the first rows of the [physical plan](09-PHYSICAL_VALIDATION_PLAN.md).
- **Risks.** Keystore-backed TLS client certificates on varied devices. All files access flow differences by vendor.
- **Exit.** APK builds reproducibly. Physical smoke test recorded as PHYS only for the devices used.

## M4. Local integration behind a flag

- **Objective and scope.** Introduce the source interface, move the ADB path behind it with no behavior change, add the Internet source, the identity class, the connection option and states, and the document amendments (O1).
- **Dependencies.** M2 (simulator). M3 for end-to-end tests with a real app, not for the interface work.
- **Deliverables.** Interface and two implementations, UI option behind a setting that is off by default, Local docs amended and cross-linked, stateful-simulator extension with a mock Internet phone.
- **Acceptance.**
  - The complete existing Local suite (110 test methods today), Chromium workflow regression, native shell metadata probes and extracted-distribution start pass unchanged with the flag off. Refactor PR alone proves this before any Internet code lands.
  - With the flag on, Quick Rescue, browse, review, copy, receipts, cancel, interruption and retry pass against the mock Internet phone.
  - A USB case cannot be resumed against an Internet identity, and the reverse, unless linked (O7).
- **Required tests.** Existing suites plus new tests for identity classes, generation retirement on reconnect, cancel hook, coverage banner.
- **Risks.** The interface seam touches `storage.py`, `transfer_worker.py`, `connection.py` and `webapp.py`. Keep the first PR to a pure refactor. Compatibility CLI and case schema must not change.
- **Exit.** Merged to `dev`. Flag stays off in releases until M7.

## M5. Reliability on real phones and networks

- **Objective and scope.** Run the [physical validation plan](09-PHYSICAL_VALIDATION_PLAN.md) and fix what it finds.
- **Dependencies.** M3, M4, devices and networks listed in the plan.
- **Deliverables.** Result records with exact device, Android version, network, build and commit. Fixes. A compatibility table.
- **Acceptance.** Targets in the next section met, or each miss is recorded with an owner decision.
- **Required tests.** The plan's P-N, P-B, P-S, P-T and P-L groups.
- **Risks.** OEM background limits may require an in-app guide ("exclude this app from battery optimization") that must be honest and optional.
- **Exit.** Compatibility table accepted by the owner.

## M6. Security qualification

- **Objective and scope.** Verify the controls, not the intentions.
- **Dependencies.** M5.
- **Deliverables.** Independent review report (O11), relay denial-of-service and parser fuzz results, permissions audit, APK signing and verification process, privacy review of logs, re-baselined threat model with each T-item marked verified or accepted.
- **Acceptance.** No open high finding. Revocation takes effect within the target below. Keys cannot be extracted from the phone by the app's own backup or logs (`allowBackup=false` kept).
- **Required tests.** Threat-model test per T-item, adversarial tests for T1 to T7, T13, T16, T18, T21 (n/a).
- **Exit.** Signed-off report.

## M7. Release candidate and owner acceptance

- **Objective and scope.** Ship the Internet option as an explicit, off-by-default feature, with a user guide.
- **Dependencies.** M6.
- **Deliverables.** Internet user guide, release notes, exact-commit qualification record per [RELEASING](../../../android-rescue-local/docs/RELEASING.md), physical acceptance record, APK checksums and signing fingerprint on a trusted page.
- **Acceptance.** The owner accepts by name. Nothing in this milestone merges to `main` or publishes without explicit owner authorization.
- **Exit.** Owner-authorized release only.

## M8 and M9 (optional)

M8 adds Share to the phone (C7 in the matrix) with phone-side no-clobber and verification. M9 evaluates a direct path (ADR-3) or an ADB expert mode (O6). Each starts with its own decision record.

## Provisional performance targets

All targets are **provisional**. They come from arithmetic and from Local's simulated measurements, not from device or network measurements, and are to be replaced by M5 results.

| Metric | Target | Basis |
| --- | --- | --- |
| Connect after the phone owner presses Allow | 10 s on broadband to LTE, 95th percentile | Two TLS handshakes plus one relay hop. No measurement yet. |
| Throughput | At least 80% of the lower of phone uplink and Mac downlink, measured by a plain TCP baseline | Overhead is TLS and framing only. SIM E3 reached 126 MB/s on loopback, which says nothing about networks. |
| Browse 2,000 rows at 100 ms RTT | 3 s | Local simulated browse of 2,000 rows took 0.896 s ([PERFORMANCE](../../../android-rescue-local/docs/PERFORMANCE.md)); batching of 100 paths per round trip gives about 20 round trips, so 2 s of RTT plus compute. |
| Resume after a dropped connection | Reconnect and continue in under 30 s, re-send at most two chunks | SIM E3 re-sent 0 bytes beyond the verified offset with a 256 KiB chunk |
| Revocation latency, both online | Under 5 s | Close the socket and delete the pin. Design only. |
| Phone memory during a session | Under 100 MB | Guess. Measure. |
| Phone battery cost per idle hour with a session open | Measure and publish. No target until measured. | The keepalive interval trades battery for NAT mapping lifetime. |
| Relay capacity | 20 concurrent sessions on 1 vCPU and 1 GB | Guess. Measure in M2. |

## R0.1 revisions

From the [R0.1 addendum](r0.1/README.md). R0 text above is kept.

- **M2 (revised).** Build the transport-independent file protocol and Mac client first. Transports: a WebRTC data channel (direct, free STUN) and the TLS relay stream used for tests. A paid or hosted relay is **not** in scope. Spike gates G1 to G4 from the [handoff](r0.1/07-HANDOFF.md#gates) run before the transport choice is final. Investigate the aiortc stalls found in X3b.
- **M7 (revised).** "Deploy relay" becomes "optional operator-owned Cloudflare Worker relay", only if G3 passed. No other hosted component.
- **M9 (revised).** The direct path moves from M9 to M2 ([O12 revised](r0.1/04-DECISION_RECORDS.md#o12-revised-direct-path-is-first)). M9 keeps only optional ADB-over-Internet research.
- **New acceptance.** Every session ends cleanly with "no path" when neither a direct nor a relay path works, and Local USB or Wi-Fi remains the stated fallback.
