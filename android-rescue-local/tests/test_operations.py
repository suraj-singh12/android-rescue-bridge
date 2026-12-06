"""Synthetic operation-engine tests; no Android device is contacted."""
import sys
import tempfile
import time
import unittest
from pathlib import Path

from rescue_app.operations import OperationManager, OperationState


def wait_state(manager, op, states, timeout=5):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if op.state in states:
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


if __name__ == "__main__":
    unittest.main()
