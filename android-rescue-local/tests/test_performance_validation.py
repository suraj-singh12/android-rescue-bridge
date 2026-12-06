import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class PerformanceValidationHarnessTest(unittest.TestCase):
    def test_reduced_stateful_performance_harness_passes(self):
        with tempfile.TemporaryDirectory() as td:
            out = Path(td) / "performance"
            result = subprocess.run(
                [
                    sys.executable,
                    str(ROOT / "scripts" / "run_performance_validation.py"),
                    "--output", str(out),
                    "--catalog-files", "300",
                    "--small-files", "20",
                    "--large-mib", "4",
                ],
                cwd=ROOT,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                text=True,
                timeout=90,
            )
            self.assertEqual(result.returncode, 0, result.stdout[-4000:])
            data = json.loads((out / "performance-results.json").read_text())
            self.assertEqual(data["result"], "pass")
            names = {row["name"] for row in data["measurements"]}
            self.assertIn("large-catalog-scan", names)
            self.assertIn("many-small-files-transfer", names)
            self.assertIn("terminal-responsiveness-during-transfer", names)
            self.assertIn("cancellation-and-recovery", names)
            self.assertGreaterEqual(data["processes"]["peak_rss_mb"], 0)


if __name__ == "__main__":
    unittest.main()
