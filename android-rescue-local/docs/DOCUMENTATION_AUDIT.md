# Documentation audit

Date: 2026-12-06. Scope: repository documentation closure for the Android Rescue Local inspection candidate.

## Closure actions completed

| Gap | Resolution |
| --- | --- |
| Repository-root `AGENTS.md` missing | Added root instructions covering project separation, authorization boundaries, evidence labelling, workflow and repository-wide checks |
| Local `AGENTS.md` described mostly the original v2.1.1 engine | Rewritten for the current workspace + compatibility-engine architecture, stateful simulation, source verification and documentation maintenance rules |
| Project-understanding document missing | Added `PROJECT_UNDERSTANDING.md` with product model, trust boundaries, evidence classes, reliability semantics and limitations |
| Development document missing | Added `DEVELOPMENT.md` with setup, layout, commands, harnesses, coding conventions, debugging and branch workflow |
| Operator guide too brief | Expanded `USER_GUIDE.md` into a task-oriented guide for connection, cases, storage, scan/search, operations, terminals, history, advanced operations, diagnostics, interruption and reports |
| Testing document not comprehensive | Rewrote `TESTING.md` with test inventory, evidence labels, stateful/performance reproduction, failure injection, migration/security checks and owner physical-device checklist |
| Root README inadequate | Rewritten to explain repository purpose, project separation, quick start, safety boundaries and validation position |
| Architecture documents inconsistent/outdated | Consolidated current implementation truth in `../ARCHITECTURE.md`; historical Tkinter/v2.1.1 material is explicitly historical or confined to audit/ADR documents |
| Source-verification docs contradicted older statements | Updated architecture, local README, CLI operator README and agent rules to distinguish bounded source verification from local-only verification and byte-offset resume |
| Storage performance documentation stale | Updated `STORAGE_OPERATIONS.md` for batched metadata with per-entry fallback |

## Link and command verification

Performed from the repository checkout on 2026-12-06:

```bash
python3 -B -m unittest tests.test_packaging -v
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command scripts/build_macos_app.sh
python3 android_rescue.py --help
python3 android_rescue.py --version
```

Results: all packaging/documentation-index tests passed (3/3); Python and shell syntax checks passed; CLI help executed; CLI version executed and reported `android_rescue.py 2.1.1` as the compatibility engine version.

A repository Markdown link scan resolved all local file links at the time of this audit. External links were not network-fetched as part of the documentation-only check.

## Documentation-only onboarding assessment

Assessment method: read the repository as a new operator/contributor in this order: root `README.md`, root `AGENTS.md`, local `README.md`, `docs/PROJECT_UNDERSTANDING.md`, `docs/INSTALLATION.md`, `docs/USER_GUIDE.md`, `docs/DEVELOPMENT.md` and `../ARCHITECTURE.md`.

Findings after the rewrite:

1. A new operator can determine what the product does, what it does not do, how to install it, how to start it and where output/reports go without reading source code.
2. A new contributor can determine branch workflow, prohibited scope, test commands, simulation boundaries and documentation ownership without inferring them from prior PRs.
3. Evidence labels are consistent: synthetic/stateful results are not represented as emulator or physical-device evidence.
4. Version terminology is explicit: `android_rescue.py` retains compatibility engine version `2.1.1`, while the current product includes the later operator workspace and closure hardening.
5. Duplication is reduced by making `ARCHITECTURE.md` the architectural authority, `TESTING.md` the validation authority and topic documents subsystem-specific rather than parallel copies.

Remaining documentation constraints:

- Documentation cannot substitute for physical-device validation; the owner checklist remains in `TESTING.md`.
- `M0_BASELINE_AUDIT.md` and ADR 0001 intentionally retain historical decision context. Where superseded, current architecture and ADR 0002 control.
- The remote project is documented separately and is not validated as part of this Local closure.
