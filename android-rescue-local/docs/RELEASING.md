# Branch and release policy

## Branch ownership

| Ref | Purpose and gate |
| --- | --- |
| `dev` | Active integration. Create one branch per issue from current `dev` and use a reviewed PR back into `dev`. Require the CI checks below on the PR candidate. |
| `main` | Stable owner-approved integration. Promote `dev` through a separate PR only after explicit owner authorization and qualification. |
| `release-X.Y.Z` | Cut from the exact approved `main` commit. Keep the branch at that commit through publication. The pipeline requires exact equality with current `main`. |
| `vX.Y.Z` | Immutable tag for the qualified release commit. The publication workflow creates the tag and GitHub Release. |

Keep release fixes on issue branches through `dev`, review them, then promote through the same gates. A released fix takes a new patch version. Leave published tags and assets intact. If an unreleased branch must be abandoned, record the original SHA and reason, qualify the corrected source through stable promotion, and have the owner retire or reconcile the abandoned ref before cutting again. Revert a bad change on `dev` and promote the qualified revert or fix. For operator rollback, select the previous verified release and check case compatibility before using it with newer journals. After promotion, keep subsequent `dev` work based on the shared stable history and reconcile any owner-approved hotfix through `dev`.

## Versions and notes

The product version in `rescue_app/__init__.py` supplies the bundle, artifact names, provenance and expected tag. The first planned version is 3.0.0, the former bundle identifier. There were no Local release tags or GitHub Releases at the consolidation baseline. The compatibility CLI retains its independent `2.1.1` engine identifier for scripts and legacy case metadata. Its compatibility behavior is tested separately from product release versioning.

Use [Semantic Versioning](https://semver.org/) for stable product releases. Increment patch for compatible fixes, minor for compatible functionality and major for breaking public behavior or case/API contracts. Keep the numeric components within the macOS bundle fields (four, two, two digits) with no leading zeros. Integrate version changes through `dev` and stable promotion. Maintain `Unreleased` notes during development, then move the release changes into an exact `## X.Y.Z` heading in [CHANGELOG.md](CHANGELOG.md). Describe operator impact and migrations. The build uses that section for release notes and adds the SHA and installation prerequisites.

## Repository settings for the owner

At the 2026-12-13 audit, GitHub's branch summary reported `dev` and `main` as unprotected. No repository rulesets or deployment environments were visible. The integration credential received HTTP 403 for detailed classic protection settings. Configure these controls in GitHub before promotion/publication and verify them with owner access.

- Require PR review, resolution of conversations and up-to-date passing checks on `dev`, `main` and applicable `release-*` branches. Require owner approval on stable promotion. Restrict direct writes, deletions and force pushes, including bypass authority. Keep permissions for the owner to create the exact release branch.
- Require **Android Rescue Local checks**, **Android Rescue Local browser and Android shell**, and **Android Rescue Remote syntax checks** from GitHub Actions. The workflow runs on all changes targeting those refs.
- Restrict mutation of `v*` tags and release publishing to trusted owner-approved automation. Protect workflow-file changes with the same reviewer gates. Enable GitHub immutable releases if available.
- Create the `production-release` environment, restrict deployments to `main` and configure required reviewer approval. Set its environment variable `RELEASE_PUBLICATION` to `enabled` once the controls are in place. The workflow also requires the repository owner's GitHub account to dispatch from the exact approved main SHA. Configure a separate designated reviewer if enforcing a self-review ban. No publishing secret is needed. Keep PR credentials read-only.
- Confirm intended Local distribution terms before wider publication. Vendored xterm.js MIT notices ship in every distribution. The Local tree has no separate project-wide license declaration. Remote has its own license.

## Qualify without publishing

Every successful CI run builds the macOS app ZIP and portable ZIP from its immutable Git commit. It verifies both archives after extraction, runs both launchers against a disposable stateful ADB fixture, checks offline assets and uploads `local-distributions-<attempt>`. PR artifacts are qualification evidence. Publication accepts only an artifact from a successful push run on the exact approved release branch.

For local qualification from a clean checkout of the candidate, use Python 3.12 or newer. Choose a new output directory for each build.

```bash
cd android-rescue-local
candidate="$(git rev-parse HEAD)"
artifacts="/tmp/android-rescue-${candidate:0:12}"
python3 -B scripts/release.py build --commit "$candidate" "$artifacts"
python3 -B scripts/release.py verify --commit "$candidate" --smoke "$artifacts"
(cd "$artifacts" && shasum -a 256 -c SHA256SUMS.txt)
```

Both ZIPs retain executable launchers, offline resources, license notices and the installation guide. Inputs come from an explicit tracked source allowlist and the exact commit. ZIP ordering, timestamps and modes are normalized. Provenance records source/version, environment and CI run/attempt. The bundle is unsigned and unnotarized and uses operator-installed Python and ADB. [Installation](INSTALLATION.md)

## Subsequent owner-authorized release

1. Confirm the release version and notes are integrated in `dev`. Require passing CI, review and the owner physical checks for the intended candidate. Open a separate promotion PR from `dev` to `main` only on explicit owner authorization. Wait for stable CI on the resulting commit.
2. Verify the live stable SHA and create the release branch from that exact commit. Run these commands from the repository root after approval.

   ```bash
   git fetch origin main
   approved="$(git rev-parse FETCH_HEAD)"
   version="$(git show "$approved:android-rescue-local/rescue_app/__init__.py" |
     sed -n 's/^APP_VERSION = "\([^"]*\)"/\1/p')"
   git push origin "$approved:refs/heads/release-$version"
   gh run list --workflow ci.yml --branch "release-$version" --event push
   ```

3. Record the successful push run ID and attempt for that SHA. Download the distribution artifact and verify checksums. Complete any outstanding physical and clean-install checks on the extracted app before publication approval. [Physical checklist](TESTING.md#physical-device-owner-checklist)

   ```bash
   gh run watch "$run_id" --exit-status
   gh run download "$run_id" --name "local-distributions-$run_attempt" --dir "/tmp/rescue-release-$run_id"
   (cd "/tmp/rescue-release-$run_id" && shasum -a 256 -c SHA256SUMS.txt)
   ```

4. With the same two refs still pointing at the approved SHA, the owner dispatches **Publish Android Rescue Local** from `main` and approves the deployment environment.

   ```bash
   gh workflow run publish-local.yml --ref main \
     -f "version=$version" -f "commit=$approved" -f "qualification_run=$run_id"
   ```

5. The read-only validation job checks actor, refs, exact CI jobs, attempt and archive provenance. The gated write job repeats those checks, claims an unused tag, uploads to a draft release and publishes after upload succeeds. Verify the published tag, release notes and asset checksums. A failure after claiming a tag can leave a tag or draft awaiting reconciliation. The owner should inspect the exact SHA and assets before removing an **unpublished** failed attempt. A published tag or release is permanent and a repair uses a new version.
