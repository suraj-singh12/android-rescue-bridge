"""Packaging and documentation regression checks."""
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from scripts import release


ROOT = Path(__file__).resolve().parents[1]


class PackagingTests(unittest.TestCase):
    def test_shell_entrypoints_are_syntax_valid(self):
        for rel in ("android-rescue.command", "scripts/build_macos_app.sh"):
            result = subprocess.run(["bash", "-n", str(ROOT / rel)], capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr.decode())

    def test_documentation_index_links_exist(self):
        index = (ROOT / "docs" / "README.md").read_text()
        for name in ("INSTALLATION.md", "USER_GUIDE.md", "SECURITY.md", "TESTING.md", "RELEASING.md",
                     "TROUBLESHOOTING.md", "TRANSFER_INTEGRITY.md", "ADVANCED_OPERATIONS.md"):
            self.assertIn(f"]({name})", index)
        for name in re.findall(r"\]\(([^)]+)\)", index):
            self.assertTrue((ROOT / "docs" / name).exists(), name)

    def test_readiness_accepts_banner_and_split_loopback_announcement(self):
        with tempfile.TemporaryDirectory() as temp:
            stdout = Path(temp) / "stdout"
            program = (
                "import sys,time; print('Python startup notice', flush=True); "
                "sys.stdout.write('Android Rescue Local: http://127.0.0.1:8765/'); "
                "sys.stdout.flush(); time.sleep(0.05); print('?token=fixture-token', flush=True)"
            )
            with stdout.open("wb") as output, subprocess.Popen(
                    [sys.executable, "-c", program], stdout=output) as process:
                with stdout.open("rb", buffering=0) as reader:
                    self.assertEqual(release.await_loopback(process, reader, timeout=3),
                                     "http://127.0.0.1:8765/?token=fixture-token")

    def test_incomplete_readiness_line_times_out_without_blocking(self):
        with tempfile.TemporaryDirectory() as temp:
            stdout = Path(temp) / "stdout"
            stdout.write_bytes(b"Android Rescue Local: http://127.0.0.1:8765/?token=fixture")
            with stdout.open("rb", buffering=0) as reader:
                with self.assertRaisesRegex(ValueError, "Timed out waiting"):
                    with subprocess.Popen([sys.executable, "-c", "import time; time.sleep(2)"]) as process:
                        try:
                            release.await_loopback(process, reader, timeout=0.06)
                        finally:
                            process.terminate()

    def test_early_exit_reports_status_and_redacts_both_streams(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            launcher = root / "fixture.command"
            launcher.write_text(
                "#!/bin/bash\n"
                "echo 'startup context http://127.0.0.1:8765/?token=stdout-secret'\n"
                "echo 'could not bind loopback; token=stderr-secret' >&2\n"
                "exit 17\n"
            )
            launcher.chmod(0o755)
            with self.assertRaisesRegex(ValueError, "fixture.command: Launcher exited with status 17") as err:
                release.smoke_launch(launcher, root, root / "scratch")
            diagnostic = str(err.exception)
            self.assertIn("could not bind loopback", diagnostic)
            self.assertEqual(diagnostic.count("token=[redacted]"), 2)
            self.assertNotIn("secret", diagnostic)

    def test_app_bundle_build_script_declares_unsigned_prerequisites(self):
        text = (ROOT / "scripts" / "build_macos_app.sh").read_text()
        self.assertIn("unsigned local app bundle", text)
        self.assertIn("android-platform-tools", text)


if __name__ == "__main__":
    unittest.main()
