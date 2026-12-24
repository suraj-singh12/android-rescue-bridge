# Android Rescue Bridge operating procedure

[Instructions](../AGENTS.md) · [Handoff](HANDOFF.md) · [State](PROJECT_STATE.md) · [Owner guides](../user-docs/README.md)

## Work on one issue at a time

1. Fetch and compare `main` and `dev`. Check open work and read the affected component instructions. Start an issue branch from current `dev`.
2. Follow [Local development](../android-rescue-local/docs/DEVELOPMENT.md) and [testing](../android-rescue-local/docs/TESTING.md) or the [Remote validation record](../android-rescue-remote/VALIDATION.md). Check the relevant contracts, launchers and regression cases. For guides, resolve links, compare commands to their entry points and inspect the rendered pages.
3. Review the PR to `dev`. Require Local checks, Local browser and Android shell, and Remote syntax checks. Compare the landed tree to the reviewed one. Check protection and the complete promotion diff before a separate owner-authorized PR to `main`. Verify stable CI.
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
