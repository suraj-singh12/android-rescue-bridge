"""Synthetic operation-engine tests; no Android device is contacted."""
import json
import sys
import tempfile
import time
import unittest
from pathlib import Path

from rescue_app.operations import OperationManager, OperationState, TERMINAL_STATES


def wait_state(manager, op, states, timeout=5):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if op.state in states:
            if op.state not in TERMINAL_STATES or op.worker is None or not op.worker.is_alive():
                return True
        time.sleep(0.02)
    return False


class OperationTests(unittest.TestCase):
    def make_manager(self, **kwargs):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        manager = OperationManager(journal_path=Path(tmp.name) / "operations.json", **kwargs)
        self.addCleanup(manager.shutdown)
        return manager

    def test_process_completes_with_bounded_output(self):
        manager = self.make_manager()
        op = manager.submit_process(
            "diagnostic", "synthetic", "print output",
            [sys.executable, "-u", "-c", "print('operation-marker')"],
        )
        self.assertTrue(wait_state(manager, op, {OperationState.COMPLETED, OperationState.FAILED}))
        self.assertEqual(op.state, OperationState.COMPLETED)
        self.assertIn("operation-marker", op.output_tail)
        self.assertEqual(op.progress.get("exit_code"), 0)

    def test_cancel_process_does_not_cancel_unrelated_process(self):
        manager = self.make_manager(max_workers=2, max_per_device=2)
        slow = manager.submit_process("transfer", "synthetic", "slow", [sys.executable, "-u", "-c", "import time; time.sleep(30)"])
        other = manager.submit_process("terminal-support", "synthetic", "quick", [sys.executable, "-u", "-c", "print('other-ok')"])
        self.assertTrue(wait_state(manager, slow, {OperationState.RUNNING}))
        self.assertTrue(manager.cancel(slow.id))
        self.assertTrue(wait_state(manager, slow, {OperationState.CANCELLED, OperationState.FAILED}))
        self.assertTrue(wait_state(manager, other, {OperationState.COMPLETED, OperationState.FAILED}))
        self.assertEqual(slow.state, OperationState.CANCELLED)
        self.assertEqual(other.state, OperationState.COMPLETED)
        self.assertIn("other-ok", other.output_tail)

    def test_scheduler_bounds_concurrent_workers(self):
        manager = self.make_manager(max_workers=1, max_per_device=1)
        first = manager.submit_process("scan", "synthetic", "first", [sys.executable, "-u", "-c", "import time; time.sleep(.2)"])
        second = manager.submit_process("scan", "synthetic", "second", [sys.executable, "-u", "-c", "print('second')"])
        self.assertTrue(wait_state(manager, first, {OperationState.RUNNING, OperationState.COMPLETED}))
        if first.state == OperationState.RUNNING:
            self.assertEqual(second.state, OperationState.QUEUED)
        self.assertTrue(wait_state(manager, first, {OperationState.COMPLETED}))
        self.assertTrue(wait_state(manager, second, {OperationState.COMPLETED, OperationState.FAILED}, timeout=5))
        self.assertEqual(second.state, OperationState.COMPLETED)

    def test_callable_receives_cancellation_and_reports_progress(self):
        manager = self.make_manager()
        def work(op, cancel, progress):
            progress("half", {"done": 1})
            while not cancel.is_set():
                time.sleep(0.01)
            return "stopped"
        op = manager.submit_callable("scan", "synthetic", "callable", work)
        self.assertTrue(wait_state(manager, op, {OperationState.RUNNING}))
        self.assertTrue(manager.cancel(op.id))
        self.assertTrue(wait_state(manager, op, {OperationState.CANCELLED, OperationState.COMPLETED, OperationState.FAILED}))
        self.assertEqual(op.state, OperationState.CANCELLED)
        self.assertEqual(op.progress.get("done"), 1)

    def test_interrupted_journal_is_restored_without_fake_success(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        journal = Path(tmp.name) / "operations.json"
        manager = OperationManager(journal_path=journal)
        op = manager.submit_process("transfer", "synthetic", "slow", [sys.executable, "-u", "-c", "import time; time.sleep(30)"])
        self.assertTrue(wait_state(manager, op, {OperationState.RUNNING}))
        manager._persist(op)
        # Simulate a crash by abandoning the manager object and process cleanup.
        manager.cancel(op.id)
        restored = OperationManager(journal_path=journal)
        self.addCleanup(restored.shutdown)
        self.assertIn(op.id, restored.operations)
        self.assertNotEqual(restored.operations[op.id].state, OperationState.COMPLETED)
        manager.shutdown()

    def test_completed_concurrent_operations_are_not_restored_as_interrupted(self):
        manager = self.make_manager(max_workers=2, max_per_device=2)
        ops = [
            manager.submit_process("diagnostic", "synthetic", f"quick-{idx}", [sys.executable, "-u", "-c", "print('ok')"])
            for idx in range(2)
        ]
        for op in ops:
            self.assertTrue(wait_state(manager, op, {OperationState.COMPLETED, OperationState.FAILED}))
            self.assertEqual(op.state, OperationState.COMPLETED)
        deadline = time.time() + 2
        while time.time() < deadline:
            try:
                journal = json.loads(manager.journal_path.read_text())
                if all(journal.get(op.id, {}).get("state") == "completed" for op in ops):
                    break
            except Exception:
                pass
            time.sleep(0.02)
        restored = OperationManager(journal_path=manager.journal_path)
        self.addCleanup(restored.shutdown)
        self.assertTrue(all(restored.operations[op.id].state == OperationState.COMPLETED for op in ops))

    def test_restored_failed_operation_preserves_failure_reason(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        journal = Path(tmp.name) / "operations.json"
        journal.write_text(json.dumps({
            "failed-op": {
                "kind": "transfer", "device_serial": "synthetic", "description": "copy",
                "state": "failed", "error": "destination disk full", "created_at": 1,
                "progress": {}, "output_tail": "", "output_truncated": False,
            }
        }))
        restored = OperationManager(journal_path=journal)
        self.addCleanup(restored.shutdown)
        self.assertEqual(restored.operations["failed-op"].state, OperationState.FAILED)
        self.assertEqual(restored.operations["failed-op"].error, "destination disk full")

    def test_process_progress_is_structured_and_manual_retry_requeues(self):
        manager = self.make_manager()
        script = "print(chr(13)+'Transfer: [##----------]  20.00%  1/5  retry: photo.jpg'); raise SystemExit(1)"
        op = manager.submit_process("transfer", "synthetic", "copy", [sys.executable, "-u", "-c", script])
        self.assertTrue(wait_state(manager, op, {OperationState.FAILED, OperationState.COMPLETED}))
        self.assertEqual(op.state, OperationState.FAILED)
        self.assertEqual(op.progress.get("files_completed"), 1)
        self.assertEqual(op.progress.get("files_total"), 5)
        self.assertEqual(op.progress.get("phase"), "Transfer")
        self.assertTrue(manager.retry(op.id))
        self.assertTrue(wait_state(manager, op, {OperationState.FAILED, OperationState.COMPLETED}))
        self.assertEqual(op.progress.get("manual_retry_requested"), 1)

    def test_process_output_is_sanitized_across_split_csi_reads(self):
        manager = OperationManager(max_workers=1, journal_path=Path(tempfile.mkdtemp()) / "journal.json")
        self.addCleanup(manager.shutdown)
        op = manager.submit_process("test", "serial", "split control output", ["/bin/sh", "-c", "printf '\\033'; sleep 0.1; printf '[Kvisible\\n'"])
        deadline = time.time() + 5
        while op.state != OperationState.COMPLETED and time.time() < deadline:
            time.sleep(0.05)
        self.assertEqual(op.state, OperationState.COMPLETED)
        self.assertIn("visible", op.output_tail)
        self.assertNotIn("[Kvisible", op.output_tail)


if __name__ == "__main__":
    unittest.main()
