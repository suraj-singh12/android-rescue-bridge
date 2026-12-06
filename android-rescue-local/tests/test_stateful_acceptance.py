import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class StatefulAcceptanceHarnessTest(unittest.TestCase):
    def test_stateful_full_stack_acceptance_smoke(self):
        with tempfile.TemporaryDirectory() as td:
            out = Path(td) / "evidence"
            result = subprocess.run(
                [sys.executable, str(ROOT / "scripts" / "run_stateful_acceptance.py"), "--output", str(out), "--small-files", "12"],
                cwd=ROOT,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                text=True,
                timeout=60,
            )
            self.assertEqual(result.returncode, 0, result.stdout[-4000:])
            summary = json.loads((out / "stateful-acceptance.json").read_text())
            self.assertEqual(summary["result"], "pass")
            steps = {row["step"] for row in summary["checks"]}
            for required in {
                "initial-connection",
                "repeat-connection",
                "storage-browsing",
                "concurrent-submission",
                "copied-data-verification",
                "multiple-terminals",
                "disconnect-reconnect",
                "file-level-resume",
                "unsuccessful-workflow",
                "rescue-history-verification",
            }:
                self.assertIn(required, steps)


if __name__ == "__main__":
    unittest.main()
