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

## Live Project Tracker Standard

These standing orders apply to every agent, including Codex and Kiro, and to documentation and evidence work. Read the tracker before starting and update it before completing any milestone. Treat an owner account without reviewable originals as reported evidence. Record missing inputs and keep any later correction additive.

1. Before starting, follow the mandatory reading order above. Read the [live programme tracker](docs/programme/PROGRAMME_TRACKER.md), [project state](docs/PROJECT_STATE.md) and [system map](user-docs/SYSTEM_MAP.md). Reconcile the records with GitHub refs, open issues, PRs, checks, applicable decisions and approvals. Preserve unrelated work. Revisit a settled decision only for a recorded reason.
2. At every milestone, update the tracker and preserve the relevant engineering evidence, design decisions and rationale, screenshots, walkthroughs, recordings, qualification results and limitations. Follow the [evidence procedure](docs/SOP.md). Keep history intact. Add a new dated or versioned record for corrections and reruns and link it to the earlier evidence.
3. Before finishing, update the tracker, [handoff](docs/HANDOFF.md) and state with outcomes, known gaps, responsible person and the next action and acceptance criterion. A new agent must be able to resume from GitHub without chat history. Separate simulation, emulator and physical results. Record owner approval, implementation, merge, release, deployment, installation and independent verification separately.
4. After every merge into main, complete the technical and owner documentation review below and record the outcome in the tracker. Leave no milestone dependent on an ephemeral workspace.

## Change workflow

Use the default workflow below unless the owner has specified a different base and target. Keep an assigned experimental PR on its existing branch.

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
