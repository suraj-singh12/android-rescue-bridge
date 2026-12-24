# Working on Android Rescue Bridge

## Mandatory reading order

Follow the repository instructions below, including any existing reading sequence. Before work, read the [README](README.md), [handoff](docs/HANDOFF.md) and [project state](docs/PROJECT_STATE.md) in order. Then read the [operating procedure](docs/SOP.md) and corresponding [owner guides](user-docs/README.md). Check for nested instructions. Reconcile the handoff with the current branch, working tree, remote main, open PRs and checks. Preserve unrelated edits and private files.

Follow [Local instructions](android-rescue-local/AGENTS.md) or [Remote instructions](android-rescue-remote/AGENTS.md) before entering the corresponding project. Check both for shared changes.

This repository contains two independent authorized-device tools. Keep their responsibilities separate.

| Area | Responsibility | Local instructions |
| --- | --- | --- |
| `android-rescue-local/` | Standard-library macOS local rescue workspace and compatibility CLI using ordinary authorized ADB | `android-rescue-local/AGENTS.md` — authoritative for local work |
| `android-rescue-remote/` | Self-hosted remote-access bridge and Android agent prototype | `android-rescue-remote/AGENTS.md` if present |

## Non-negotiable boundaries

- Work only on ordinary, authorized ADB capabilities. Do not add lock-screen/authentication bypasses, root exploits, sandbox escape, stealth collection, credential or session-token extraction, hidden background access, internet-facing ADB exposure, or new relay capabilities to Local.
- Preserve Android debugging authorization, verified device identity and generation, path confinement, redaction, loopback binding and per-launch token protection. Reviewed copies require an explicit start and coverage acknowledgement when incomplete. Keep Android authorization and deliberate operation review. Legacy --authorized remains accepted without a self-declaration.
- Do not represent mock, simulator or host-filesystem results as physical-device or emulator results.
- Do not commit retrieved personal data, logs, case databases, manifests containing real user paths/content, access tokens or credentials. Tests must use synthetic fixtures.
- Preserve CLI compatibility and existing case/resume compatibility unless a migration is explicit and tested.
- Treat `main` as the stable owner-approved baseline. Promotion and publication require explicit owner authorization and exact-commit qualification. [Branch and release policy](android-rescue-local/docs/RELEASING.md)

## Change workflow

1. Verify the live refs and branch from current `dev`. Develop on the issue branch.
2. Use one self-contained issue, one issue branch and one reviewed PR to `dev`.
3. Run focused checks and the relevant suite before integration. For documentation changes, verify links, sample commands and rendered pages.
4. Update user, contributor and validation documentation together when behavior changes. Do not duplicate prose across files; link to the authoritative document.
5. Keep commands copy-pasteable from the directory named in the text. Prefer standard-library Python and existing project utilities.

## Repository-wide checks before delivery

```bash
cd android-rescue-local
python3 -B -m unittest discover -s tests -v
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command
bash -n scripts/build_macos_app.sh
```

For remote-only syntax changes, use the checks documented by that project. For cross-cutting changes, state exactly which side was not exercised.

## Documentation maintenance after every merge into main

The developer or agent responsible for the merge must complete this review, including for documentation-only merges.

1. Inspect the actual landed `main` commit, its tree and the relevant diff against the previous tip.
2. Review affected engineering documents and the handoff against that implementation.
3. Review the corresponding owner guides in `user-docs/`.
4. Update affected architecture diagrams, system maps, commands, workflows, infrastructure descriptions and project state.
5. Correct outdated references and broken links. Check command names against the implementation and render changed diagrams.
6. Distinguish implemented, merged, released, deployed or installed, and verified states. Tie evidence to the revision and environment tested.
7. Record unresolved work, limitations and the next safe action.
8. Confirm the documentation review in the completion report before declaring the work complete.

Include foreseeable documentation changes in the original PR. After integration check consistency once more. If a discrepancy remains, make a focused documentation correction through the normal workflow. Leave accurate files alone. Record a clean review in the closeout without creating a follow-up commit just to record the review.

## Live Project Tracker Standard

**Before work**, read the mandatory records and [live tracker](docs/PROJECT_STATE.md), then [handoff](docs/HANDOFF.md), [SOP](docs/SOP.md), [system map](user-docs/SYSTEM_MAP.md) and the [owner guides](user-docs/README.md). Reconcile them with live refs, PRs, issues, the implementation and relevant evidence. Identify design intent, constraints, owners and approvals. Reopen a settled decision only with a recorded reason.

**At each meaningful milestone**, update the owning record. Date the outcome, link evidence and record the decision, rationale, remaining risk and next action. Preserve prior entries. Keep credentials and private data out of Git. Separate proposals from owner approvals, and planned, in progress, blocked and completed work. Track implementation, merge, release, deployment or installation and independent verification separately. Distinguish production from development and software checks from hardware or field acceptance.

**Before handoff**, record results, skipped checks, limitations, dependencies, responsible person and the exact next action with its acceptance criterion. The next agent must be able to resume from this repository alone. **A task is not complete until its relevant project records are current.**
