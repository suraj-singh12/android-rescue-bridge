#!/usr/bin/env python3
"""Validate the owner-approved candidate and publish only from protected main."""

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

from release import CHECKSUMS, LOCAL, NOTES, PROVENANCE, distribution_names, git, product_version, require

REPO = "suraj-singh12/android-rescue-bridge"
OWNER = REPO.split("/")[0]
REQUIRED_JOBS = {
    "Android Rescue Local checks",
    "Android Rescue Local browser and Android shell",
    "Android Rescue Remote syntax checks",
}


def gh(*args, capture=True):
    result = subprocess.run(["gh", *args], stdout=subprocess.PIPE if capture else None, check=True, text=True)
    return result.stdout


def api(endpoint, *args):
    return json.loads(gh("api", f"repos/{REPO}/{endpoint}", *args))


def validate_run(run, branch, commit):
    require(run["path"] == ".github/workflows/ci.yml" and run["event"] == "push" and
            run["repository"]["full_name"] == REPO and run["head_repository"]["full_name"] == REPO and
            run["head_branch"] == branch and run["head_sha"] == commit and
            run["status"] == "completed" and run["conclusion"] == "success",
            "Use a successful CI push run from the exact approved release branch and commit")
    return str(run["run_attempt"])


def validate_jobs(jobs):
    successful = {job["name"] for job in jobs
                  if job["status"] == "completed" and job["conclusion"] == "success"}
    require(REQUIRED_JOBS <= successful, "The exact run attempt is missing a successful required check")


def validate_dispatch(environment, commit):
    require(environment.get("GITHUB_REPOSITORY") == REPO and environment.get("GITHUB_REF") == "refs/heads/main"
            and environment.get("GITHUB_SHA") == commit and environment.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
            and environment.get("GITHUB_ACTOR") == OWNER and environment.get("GITHUB_TRIGGERING_ACTOR") == OWNER,
            "Publication requires an owner dispatch from the exact approved main commit")


def validate_refs(branch, commit):
    for ref in ("main", branch):
        require(api(f"git/ref/heads/{ref}")["object"]["sha"] == commit,
                f"{ref} must point to the explicitly approved commit")


def require_unused_tag(tag):
    # Only creation can claim a tag. A second dispatch cannot reuse that claim.
    tags = api(f"git/matching-refs/tags/{tag}")
    require(not any(ref["ref"] == f"refs/tags/{tag}" for ref in tags), f"Release tag {tag} already exists")
    release = subprocess.run(["gh", "api", f"repos/{REPO}/releases/tags/{tag}", "--include"],
                             capture_output=True, text=True)
    require(release.returncode == 1 and re.match(r"HTTP/[\d.]+ 404\b", release.stdout),
            f"Release {tag} already exists or GitHub could not confirm its absence")
    drafts = gh("api", f"repos/{REPO}/releases?per_page=100", "--paginate", "--jq",
                f'.[] | select(.tag_name == "{tag}") | .id')
    require(not drafts.strip(), f"Release {tag} already has a draft")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("check", "publish"))
    parser.add_argument("version")
    parser.add_argument("commit")
    parser.add_argument("run")
    args = parser.parse_args()

    require(re.fullmatch(r"[0-9a-f]{40}", args.commit) and re.fullmatch(r"[1-9][0-9]*", args.run),
            "Use a full commit SHA and a numeric CI run ID")
    require(args.version == product_version(LOCAL), "Version must match the approved source")
    validate_dispatch(os.environ, args.commit)
    require(git("rev-parse", "HEAD").decode().strip() == args.commit, "Checkout must match the dispatch commit")
    if args.mode == "publish":
        require(os.getenv("RELEASE_ENV_ENABLED") == "enabled", "The production-release environment is not enabled")

    branch, tag = f"release-{args.version}", f"v{args.version}"
    validate_refs(branch, args.commit)
    attempt = validate_run(api(f"actions/runs/{args.run}"), branch, args.commit)
    validate_jobs(api(f"actions/runs/{args.run}/attempts/{attempt}/jobs?per_page=100")["jobs"])
    require_unused_tag(tag)

    with tempfile.TemporaryDirectory(prefix="rescue-publication-") as temp:
        directory = Path(temp)
        gh("run", "download", args.run, "--repo", REPO, "--name", f"local-distributions-{attempt}",
           "--dir", temp, capture=False)
        verification_env = {key: value for key, value in os.environ.items() if key != "GH_TOKEN"}
        subprocess.run([sys.executable, LOCAL / "scripts/release.py", "verify", "--commit", args.commit,
                        "--qualification", args.run, attempt, directory], check=True, env=verification_env)
        if args.mode == "check":
            print(f"Qualified {tag} at {args.commit}")
            return

        validate_refs(branch, args.commit)
        require_unused_tag(tag)
        api("git/refs", "--method", "POST", "-f", f"ref=refs/tags/{tag}", "-f", f"sha={args.commit}")
        names = [*distribution_names(args.version), CHECKSUMS, PROVENANCE, NOTES]
        gh("release", "create", tag, "--repo", REPO, "--verify-tag", "--draft",
           "--title", f"Android Rescue Local {args.version}", "--notes-file", str(directory / NOTES),
           *(str(directory / name) for name in names), capture=False)
        draft = json.loads(gh("release", "view", tag, "--repo", REPO, "--json", "tagName,isDraft,assets"))
        require(draft["isDraft"] and draft["tagName"] == tag and
                {asset["name"]: asset["size"] for asset in draft["assets"]} ==
                {name: (directory / name).stat().st_size for name in names},
                "Staged release assets do not match the qualified files")
        validate_refs(branch, args.commit)
        require(api(f"git/ref/tags/{tag}")["object"]["sha"] == args.commit, "The release tag moved")
        gh("release", "edit", tag, "--repo", REPO, "--draft=false", capture=False)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Release gate refused: {exc}")
