# Android Rescue Bridge operating procedure

**Codex and Kiro continuity.** Every agent reads the live tracker before starting and reconciles it with GitHub. Before finishing, update it, the handoff and state. Each milestone needs a versioned record of relevant engineering decisions, sanitised checks, visual and media evidence, build identity, known failures and next acceptance steps. Link corrections without replacing originals. Mark reported observations, simulation, emulator, hardware, independent networks and release separately. After each main merge review all relevant technical and owner guides against the landed commit. Record the outcome even when no edits are needed. Keep the record sufficient for a new agent without the chat.

[Instructions](../AGENTS.md) · [Handoff](HANDOFF.md) · [State](PROJECT_STATE.md) · [Owner guides](../user-docs/README.md)

## Live Project Tracker Standard

The [programme tracker](programme/PROGRAMME_TRACKER.md) is the milestone index. [Project state](PROJECT_STATE.md) records current baselines, remaining gates and decisions. The [handoff](HANDOFF.md) tells the next agent where and how to continue. These records must be sufficient without chat history.

### Before starting

Every agent reads the [required records](../AGENTS.md), tracker, state, handoff, [system map](../user-docs/SYSTEM_MAP.md), owner guides and relevant component instructions. Compare them with the actual tree, live branch tips, open PRs, issues and checks. Identify the intended base and target, current owner, approvals, evidence and outstanding risks. Record the reason for revisiting a decision. An explicitly assigned experimental branch and PR keep their assigned target.

### At each milestone

1. Add a dated tracker entry with the source revision, scope, decision and rationale, status, evidence links, risks and next owner. Keep planned work and proposals distinct from completed work and approvals.
2. Preserve relevant engineering findings, design decisions, screenshots, recordings, walkthroughs and qualification records in a versioned directory beside the owning project. Include a browsable Markdown index, environment, commands or procedure, inputs, expected and observed results, failures, retries, skipped checks and exclusions. Explain missing media. Reuse unchanged originals by linking them. Never silently replace historical files. Give a correction or rerun its own record and cross-reference the original.
3. Label host builds, simulations, native renders, emulators and physical tests separately. Record exact revisions and artifact digests. Distinguish implementation, merge, publication, deployment, installation, owner acceptance and independent verification. A successful build does not establish any later stage.
4. Use synthetic fixtures. Inspect media and metadata, keep only safe fields from results, and omit private data, credentials, private keys, raw logs, signed test packages, executables and caches. Preserve checksums and provenance for excluded artifacts. Avoid duplicate archives and generated noise.
5. List paths and SHA-256 digests for the snapshot except the manifest itself. Check coverage, open the media, inspect rendered Markdown, validate links and compare the historical trees with the prior commit. After pushing, verify the remote commit, PR target, assets and checksums from a fresh fetch. Record any verification gap.

### Before completing work

Every agent updates the tracker, state and handoff before reporting completion. Include the tested revision, decisions, current status, dependencies, blockers, responsible person, exact next safe action and its acceptance criterion. Link the evidence and affected guides. Record changes and verification separately. After every main merge, follow the review below and record the landed revision, technical and user documentation reviewed, corrections or clean outcome and remaining follow-up.

## Work on one issue at a time

1. Fetch and compare `main` and `dev`. Check open work and read the affected component instructions. For the default workflow, start an issue branch from current `dev`.
2. Follow [Local development](../android-rescue-local/docs/DEVELOPMENT.md) and [testing](../android-rescue-local/docs/TESTING.md) or the [Remote validation record](../android-rescue-remote/VALIDATION.md). Check the relevant contracts, launchers and regression cases. For guides, resolve links, compare commands to their entry points and inspect the rendered pages.
3. For the default workflow, review the PR to `dev`. Require Local checks, Local browser and Android shell, and Remote syntax checks. Compare the landed tree to the reviewed one. Check protection and the complete promotion diff before a separate owner-authorized PR to `main`. Verify stable CI.
4. Use the [release policy](../android-rescue-local/docs/RELEASING.md) for a separately authorized publication. Record exact source, CI attempt, archive checksums, platform and physical evidence separately. Preserve published tags and assets.

## When something goes wrong

Stop the affected operation and retain private receipts. Follow [troubleshooting](../android-rescue-local/docs/TROUBLESHOOTING.md) before retrying. For a regression, check journal compatibility before using a prior verified build. Route a fix through the same branches. For suspected disclosure, stop access and follow [security reporting](../android-rescue-local/docs/SECURITY.md).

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
