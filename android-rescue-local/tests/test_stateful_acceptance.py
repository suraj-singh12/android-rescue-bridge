import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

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
                timeout=150,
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
                "terminal-isolation",
                "automatic-reconnect",
                "explicit-operation-retry",
                "file-level-resume",
                "review-integrity",
                "mac-exact-pull",
                "android-metadata-copies",
                "android-metadata-refusals",
                "mac-isolation",
                "unsuccessful-workflow",
                "rescue-history-verification",
            }:
                self.assertIn(required, steps)
            recoveries = [row for row in summary["checks"] if row["step"] == "file-level-resume"]
            self.assertEqual([(r["unique_saved"], r["counts"]["copied"], r["counts"]["reused"]) for r in recoveries],
                             [(3, 1, 2), (3, 2, 1)])

    def test_worker_refuses_changed_connected_device_identity(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td) / "device"
            (root / "sdcard").mkdir(parents=True)
            (root / "sim-state.json").write_text('{"visible":true,"authorized":true}')
            fake = Path(td) / "adb"
            fake.write_text((ROOT / "tests" / "stateful_adb.py").read_text())
            fake.chmod(0o755)
            env = {
                "ANDROID_RESCUE_SIM_ROOT": str(root),
                "ANDROID_RESCUE_SIM_STATE": str(root / "sim-state.json"),
                "ANDROID_RESCUE_EXPECTED_FINGERPRINT": "different-build",
                "ANDROID_RESCUE_SIM_EMPTY_PROPS": "1",
            }
            from rescue_app.backend import prepare_context
            with patch("rescue_app.backend.shutil.which", return_value=str(fake)), patch.dict(os.environ, env):
                with self.assertRaisesRegex(RuntimeError, "Device identity changed"):
                    prepare_context("SIMULATOR-001", output=str(Path(td) / "cases"), case_name="identity")


if __name__ == "__main__":
    unittest.main()
