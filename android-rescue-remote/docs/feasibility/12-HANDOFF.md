# 12. Handoff and continuation

Part of the [feasibility package](README.md). Read this first if you are the next engineering agent. It lists the state, the open decisions, what to do next, what was checked, and the text for the pull request.

## State

| Item | Value |
| --- | --- |
| Branch | `kiro/remote-r0`, one commit past `dev` |
| Base | `dev` at `7209f44f5d311475224cb8ee5754e470293ce02b` (equal to `origin/dev` when read, 2026-12-23) |
| Other refs read | `main` 29bd1317, tag `v3.1.0` ab2d211, no open PRs, issue #71 open |
| Pushed | **No.** The owner's instruction was to leave the work local for review and integration. Nothing was pushed or posted to GitHub. |
| Changed outside the package | One sentence in [`../../README.md`](../../README.md) and one section appended to the [programme tracker](../../../docs/programme/PROGRAMME_TRACKER.md). No application code, test, script, workflow or release record changed. |
| Scratch | `.feasibility-scratch/` was deleted before commit |

## What the package concludes

Read the [executive summary](01-EXECUTIVE_SUMMARY.md). In one paragraph: build a visible Companion app and a blind relay with end-to-end mutual TLS 1.3, add an outbound-only Internet source to Local behind a new source interface, ship a read-only first release (Quick Rescue, browse, recover, verify, resume), keep shell, scrcpy, install, advanced and sensitive provider data Local-only, and keep the Remote prototype as reference and legacy tool.

## Open decisions

Each needs an owner answer. "Blocks" says which milestone cannot start without it. Recommendations are mine and are proposals only.

| ID | Decision | Recommendation | Blocks |
| --- | --- | --- | --- |
| O1 | Amend Local's "not a remote access service or relay" wording and the root AGENTS boundary so Local may contain an **outbound** Internet source. The relay server and app stay in Remote. | Yes | M4 |
| O2 | Permission posture: All files access with scope enforced in the app, or narrower pickers only. Distribution by signed APK, not Google Play. | All files access | M1, M3 |
| O3 | Minimum Android version | API 29 (Android 10): TLS 1.3 and scoped-storage baseline | M1 |
| O4 | Who runs the relay, and where | Owner-run small VPS, with an Oracle Always Free trial. **Superseded in R0.1** (zero budget): see [O4 revised](r0.1/04-DECISION_RECORDS.md#o4-revised-relay-provision-at-zero-cost) | M2 (testing), M7 |
| O5 | First-release scope: read-only, or read plus Share | Read-only | M1 |
| O6 | ADB over Internet, ever | Not in R1. Revisit after M6 as M9 | M9 |
| O7 | Identity continuity: separate class, or optional one-time link to a USB-verified serial | Separate class now, optional link later | M1, M4 |
| O8 | Pairing user experience: QR, link, typed code, fingerprint words read aloud | Link and typed code first, words required | M1 |
| O9 | Session defaults: duration, idle stop, extend rules | 2 hours, 15 minutes idle, extend on the phone only | M1 |
| O10 | Acceptable relay metadata and logging policy | Counts only, no content, no names | M2 |
| O11 | Independent security review before release | Yes | M6 |
| O12 | Timing of a direct peer-to-peer path | Defer until measured (ADR-3). **Superseded in R0.1**: see [O12 revised](r0.1/04-DECISION_RECORDS.md#o12-revised-direct-path-is-first). New decisions O15 to O18 are in [R0.1](r0.1/04-DECISION_RECORDS.md#new-decisions) | M9 |
| O13 | Python minimum for the new Mac code: keep 3.9 (Local's stated minimum) or raise it | Keep 3.9, test on 3.9 in M2 | M2 |
| O14 | Whether to add Android build verification to CI | Yes, in M3, with the owner's approval of a new required check | M3 |

## First tasks for the next agent

1. Ask the owner (or Codex) for answers to O1, O2, O3, O5 and O7. Record them in an addendum to this file.
2. Start M1: write `PROTOCOL.md` from the [sketch](04-ARCHITECTURE_OPTIONS.md#protocol-sketch-non-normative), and resolve the [open security questions](06-THREAT_MODEL.md#open-security-questions-for-the-reviewer). Do not write product code first.
3. In parallel, verify the Android toolchain on a machine the owner provides (Android Studio, working Gradle). The prototype's AGP 9.4.0 and Gradle 9.6.0 are unverified.
4. Reproduce E1 to E3 on Python 3.9 and on the CI Python (3.12 on macOS).
5. Open one issue per milestone from the [roadmap](08-ROADMAP.md). One issue, one branch, one reviewed PR to `dev`.

## Rules for the continuation

- Follow the [root AGENTS](../../../AGENTS.md), [Remote AGENTS](../../AGENTS.md) and [Local AGENTS](../../../android-rescue-local/AGENTS.md). In particular: no ADB exposure to the internet, no hidden persistence, no permission bypass, no shell over Internet in R1, no real data, tokens or keys in Git, synthetic fixtures only.
- Do not change Local's behavior in the same PR that introduces a seam. The first M4 PR is a pure refactor and must leave the whole Local suite unchanged.
- Protocol changes must account for the phone, the relay and the Mac together, as the Remote AGENTS file requires.
- Do not present any simulated result as physical. Use the labels in the [index](README.md#evidence-labels-used-throughout).
- Do not merge, promote, tag or publish without explicit owner authorization.
- Keep host load small. Check the host before heavy steps. Synthetic data for experiments stays under 100 MB and is deleted after each run.

## Which claims rest on code and which on inference

CODE means read at a cited path and line, not run. INF means inference.

**Capability rows** ([matrix](03-CAPABILITY_MATRIX.md)):

| Rows | Basis |
| --- | --- |
| C1, C2 (Local behavior side) | CODE: `rescue_app/catalog.py`, `storage.py`, `android_rescue.py:501-510`, `:379`. The companion side is DOC (Android storage pages) and INF for real coverage. |
| C3, C4, C6 | CODE for Local (`transfer_worker.py:242,282`, `android_rescue.py:560-650`), SIM E3 for the proposed resumable path |
| C5 | CODE (`operations.py` process-group cancel), INF for the socket hook |
| C7 | CODE (`outbound_worker.py`, 19 ADB call sites by count), DOC |
| C8 | INF about `PackageInstaller` behavior; not fetched |
| C9 | INF |
| C10 | CODE `android_rescue.py:1659-1757` |
| C11 | CODE for what Local reads; INF for runtime permission requirements |
| C12 | CODE `advanced.py`, `android_rescue.py:997`; INF for `BugreportManager` |
| C13 to C15 | CODE `terminal.py`, `advanced.py:118,171,249`, `outbound.py:179` |
| C16 | CODE `connection.py:515,658`; DOC `Build.getSerial` |
| C17 to C20 | CODE, design |

**Threat entries** ([threat model](06-THREAT_MODEL.md#threats-and-controls)):

| Entries | Basis |
| --- | --- |
| T1 to T3, T5 to T7, T13, T22 "Now" column | CODE and SIM E1 |
| T2, T3, T5, T6 controls | SIM E2 |
| T4, T12, T15, T18 "Now" column | CODE (`SecureStore.java`, `BridgeService.java:51-64`, `TlsUtil.java:20-39`, `rescue_mac.py:26-31`, `README.md`) |
| T9 | SIM E3 |
| T8, T10, T11, T14, T16, T19, T20 controls | Design. No test exists. |
| T17 | DOC (Task Manager) |
| T21 | INF from ADB's authentication design |

Every control column is a proposal. None is implemented.

## Experiments run and pending

| Experiment | Status |
| --- | --- |
| E1 existing relay | **Run**, SIM, 8 of 8 |
| E2 end-to-end mutual TLS through a blind relay | **Run**, SIM, 8 of 8 |
| E3 chunked resumable transfer | **Run**, SIM, 7 of 7 |
| All P-N, P-B, P-S, P-T, P-L, P-I tests | **Pending physical.** See the [plan](09-PHYSICAL_VALIDATION_PLAN.md). |
| Android build or emulator | Not run. Toolchain not available and not to be installed here. |
| Any real relay, provider account or network | Not run, by instruction |

## Repository checks

Run once on 2026-12-23 from the directories named, on macOS with Python 3.15.2, after a host resource check showed ample memory. Temporary files were pointed at a repository-local scratch folder because `/tmp` had 4% free.

| Command (directory) | Result |
| --- | --- |
| `python3 -B -m unittest discover -s tests` (`android-rescue-local`) | 110 tests ran in 232 s. **108 passed, 2 errors.** Both errors are 150 s subprocess timeouts of the heavy stateful harnesses: `test_stateful_acceptance.StatefulAcceptanceHarnessTest.test_stateful_full_stack_acceptance_smoke` and `test_performance_validation.PerformanceValidationHarnessTest.test_reduced_stateful_performance_harness_passes`. A second run of just those three tests gave the same two errors. |
| `python3 -B -m py_compile rescue_app/*.py android_rescue.py` (`android-rescue-local`) | Passed |
| `bash -n android-rescue.command` (`android-rescue-local`) | Passed |
| `bash -n scripts/build_macos_app.sh` (`android-rescue-local`) | Passed |
| `python3 -B -m py_compile relay/*.py mac/*.py` and `bash -n mac/remote_rescue.command` (`android-rescue-remote`, the checks CI runs for Remote) | Passed |
| Relative links and anchors in the new and edited documents (a throwaway script, deleted) | Passed after fixing one anchor |
| Sample commands in this package | The three experiment commands in [experiments](10-EXPERIMENTS.md#how-to-run) were run from `android-rescue-remote/docs/feasibility/experiments/` |

How to read the two errors: this branch changes no application code, test, script or workflow, so the two timeouts are properties of this host and Python, not of the documents. They were **not** shown to be pre-existing on a clean checkout, and they were **not** reproduced on CI's Python 3.12 and Ubuntu or macOS runners. I did not investigate further. The next agent should re-run those two tests on the CI configuration before M4 relies on the stateful harness. Candidate causes, all unchecked: Python 3.15 against CI's 3.12, a loaded or nearly full disk, the 150 s fixed timeout.

## Not done, and risks

- No Android compile, emulator or physical run. All Android behavior is DOC or INF.
- The Oracle Always Free figures come from secondary sources because the official page returned no text.
- The Hetzner plans were listed as "not available" when read, and prices changed twice in 2026.
- The Cloudflare large-transfer terms for a relay use were not found explicitly. The conclusion "not for R1" rests on that uncertainty and on needing an account.
- RFCs were cited by subject only and were not read in this session.
- The pairing proof is a design. A cryptography-competent reviewer has not seen it.
- Python 3.9 compatibility of the experiment scripts is untested.

## Pull request text (not opened)

Base: `dev`. Head: `kiro/remote-r0`. **Do not open without the owner's instruction.**

**Title:** `Add internet-support feasibility package for Android Rescue (docs only)`

**Body:**

```markdown
## What
Adds a documentation-only feasibility package at `android-rescue-remote/docs/feasibility/`: executive summary and recommendation, current-implementation assessment, capability matrix, architecture options and decision record, connectivity and cost, threat model, product integration and user journeys, roadmap, physical validation plan, simulated experiments with scripts, sources, and an agent handoff. Adds one pointer line to the Remote README and one section to the programme tracker.

## Why
The owner asked whether and how the macOS workspace can support authorized Android devices over the internet while keeping Local v3.1.0 stable.

## Not changed
No application code, tests, scripts, workflows or release records in Local, Remote or `.github/`. No feature is implemented. Experiments are loopback-only, synthetic and labelled simulated. They are not physical-device results.

## Recommendation
Visible Companion app plus a blind relay with end-to-end mutual TLS 1.3. Outbound-only Internet source in Local behind a source interface. Read-only first release. Keep the ADB tunnel prototype as reference. Details and open decisions: `android-rescue-remote/docs/feasibility/README.md`.

## Verification
- Links and anchors checked.
- `python3 -B -m py_compile` and `bash -n` checks pass.
- Local suite: 108 of 110 pass; two stateful-harness subprocess timeouts on this host, unrelated to the change, not yet re-run on CI. See `12-HANDOFF.md`.
- Experiments E1 to E3 run on loopback. Android build, devices and real networks not exercised.

## Needs owner decisions
O1 to O14 in `12-HANDOFF.md`.
```

## File list

```text
android-rescue-remote/docs/feasibility/README.md
android-rescue-remote/docs/feasibility/01-EXECUTIVE_SUMMARY.md
android-rescue-remote/docs/feasibility/02-CURRENT_IMPLEMENTATION_ASSESSMENT.md
android-rescue-remote/docs/feasibility/03-CAPABILITY_MATRIX.md
android-rescue-remote/docs/feasibility/04-ARCHITECTURE_OPTIONS.md
android-rescue-remote/docs/feasibility/05-CONNECTIVITY_AND_COST.md
android-rescue-remote/docs/feasibility/06-THREAT_MODEL.md
android-rescue-remote/docs/feasibility/07-PRODUCT_INTEGRATION.md
android-rescue-remote/docs/feasibility/08-ROADMAP.md
android-rescue-remote/docs/feasibility/09-PHYSICAL_VALIDATION_PLAN.md
android-rescue-remote/docs/feasibility/10-EXPERIMENTS.md
android-rescue-remote/docs/feasibility/11-SOURCES.md
android-rescue-remote/docs/feasibility/12-HANDOFF.md
android-rescue-remote/docs/feasibility/experiments/_feas.py
android-rescue-remote/docs/feasibility/experiments/exp_existing_relay_properties.py
android-rescue-remote/docs/feasibility/experiments/exp_e2e_blind_relay.py
android-rescue-remote/docs/feasibility/experiments/exp_chunked_resume.py
android-rescue-remote/README.md          (one sentence added)
docs/programme/PROGRAMME_TRACKER.md      (one section appended)
```
