"""Packaging and documentation regression checks."""
import re
import subprocess
import unittest
from pathlib import Path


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

    def test_app_bundle_build_script_declares_unsigned_prerequisites(self):
        text = (ROOT / "scripts" / "build_macos_app.sh").read_text()
        self.assertIn("unsigned local app bundle", text)
        self.assertIn("android-platform-tools", text)


if __name__ == "__main__":
    unittest.main()
