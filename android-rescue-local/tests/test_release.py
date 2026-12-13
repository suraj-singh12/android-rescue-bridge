"""Release guard regressions. The tests never create GitHub refs or releases."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
with patch.object(sys, "path", [str(ROOT / "scripts"), *sys.path]):
    import publish_release
    import release


class ReleaseGuards(unittest.TestCase):
    def setUp(self):
        self.commit = "a" * 40
        self.branch = "release-3.0.0"
        repository = {"full_name": publish_release.REPO}
        self.run_info = dict(path=".github/workflows/ci.yml", event="push", repository=repository,
                             head_repository=repository, head_branch=self.branch, head_sha=self.commit,
                             status="completed", conclusion="success", run_attempt=2)

    def test_dispatch_must_come_from_owner_on_approved_main(self):
        env = dict(GITHUB_REPOSITORY=publish_release.REPO, GITHUB_SHA=self.commit,
                   GITHUB_REF="refs/heads/main", GITHUB_EVENT_NAME="workflow_dispatch",
                   GITHUB_ACTOR=publish_release.OWNER, GITHUB_TRIGGERING_ACTOR=publish_release.OWNER)
        publish_release.validate_dispatch(env, self.commit)
        for key in env:
            with self.subTest(key=key), self.assertRaisesRegex(ValueError, "owner dispatch"):
                publish_release.validate_dispatch(dict(env, **{key: "other"}), self.commit)

    def test_qualification_requires_exact_repository_ref_attempt_and_success(self):
        validate = publish_release.validate_run
        self.assertEqual(validate(self.run_info, self.branch, self.commit), "2")
        diffs = dict(path=".github/workflows/other.yml", event="pull_request", head_branch="main",
                     head_sha="b" * 40, conclusion="cancelled", head_repository={"full_name": "other/fork"})
        for key, value in diffs.items():
            with self.subTest(key=key), self.assertRaisesRegex(ValueError, "successful CI push"):
                validate(dict(self.run_info, **{key: value}), self.branch, self.commit)
        jobs = [dict(name=name, status="completed", conclusion="success") for name in publish_release.REQUIRED_JOBS]
        publish_release.validate_jobs(jobs)
        jobs[0]["conclusion"] = "skipped"
        with self.assertRaisesRegex(ValueError, "required check"):
            publish_release.validate_jobs(jobs)

    def test_candidate_refs_must_match_at_publication(self):
        with patch.object(publish_release, "api", side_effect=[
                {"object": {"sha": self.commit}}, {"object": {"sha": "b" * 40}}]):
            with self.assertRaisesRegex(ValueError, self.branch):
                publish_release.validate_refs(self.branch, self.commit)

    def test_existing_tag_is_refused_before_release_mutations(self):
        with patch.object(publish_release, "api", return_value=[{"ref": "refs/tags/v3.0.0"}]) as api:
            with self.assertRaisesRegex(ValueError, "already exists"):
                publish_release.require_unused_tag("v3.0.0")
        api.assert_called_once_with("git/matching-refs/tags/v3.0.0")


class DistributionContract(unittest.TestCase):
    def test_release_version_has_notes_and_pinned_bundled_licenses(self):
        version = release.product_version(ROOT)
        self.assertIn(version, release.release_notes(ROOT, version, "a" * 40))
        release.verify_vendor(ROOT)
        files = set(release.source_files(ROOT))
        self.assertIn(Path("rescue_app/ui/vendor/xterm.LICENSE"), files)
        self.assertIn(Path("rescue_app/ui/vendor/addon-fit.LICENSE"), files)
        self.assertIn(Path("android-rescue.command"), files)
        self.assertFalse(any(path.suffix in {".pyc", ".sqlite3", ".log"} or path.parts[0] in {"tests", "scripts"}
                             for path in files))

    def test_distribution_source_can_resolve_macos_style_temp_alias(self):
        with tempfile.TemporaryDirectory() as directory:
            alias = Path(directory) / "local"
            alias.symlink_to(ROOT, target_is_directory=True)
            self.assertEqual(release.source_files(alias), release.source_files(ROOT))

    def test_bundle_build_protects_an_existing_output(self):
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "Existing.app"
            target.mkdir()
            marker = target / "keep"
            marker.write_text("existing bytes", encoding="utf-8")
            result = subprocess.run(["bash", ROOT / "scripts/build_macos_app.sh", target], capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(marker.read_text(encoding="utf-8"), "existing bytes")


if __name__ == "__main__":
    unittest.main()
