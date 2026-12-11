import hashlib
import os
import tempfile
import threading
import time
import unittest
from contextlib import contextmanager
from pathlib import Path
from unittest.mock import Mock, patch

from rescue_app.connection import ConnectionBinding, StaleConnection
from rescue_app.operations import OperationManager, OperationState, TERMINAL_STATES
from rescue_app.transfer_api import TransferAPI
from rescue_app.transfer_worker import FileFailure, publish, reconcile_publication
from rescue_app.transfers import TransferStore, directory_identity, parse_pull
from rescue_app.webapp import RescueServer


class InlineApprovalTests(unittest.TestCase):
    def test_expired_token_cannot_admit_copy(self):
        @contextmanager
        def verified(generation):
            self.assertEqual(generation, 3)
            yield

        api = TransferAPI.__new__(TransferAPI)
        api.app = Mock()
        api.app.conn.verified = verified
        api.lock = threading.RLock()
        api.tabs = {"tab": {"generation": 3, "closed": False}}
        api.reviews = {"tab": {"request": "request", "id": "review", "expires": time.monotonic() - 1}}
        with patch.object(api, "start") as start:
            with self.assertRaisesRegex(StaleConnection, "expired"):
                api.confirm_mac({"generation": 3, "tab": "tab", "review": "review", "response": "yes"})
            start.assert_not_called()


class DurableTransferTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.workspace = Path(self.temp.name).resolve()
        self.destination = self.workspace / "destination"
        self.destination.mkdir()
        self.journal = self.workspace / "state.sqlite3"
        self.store = TransferStore(self.journal)
        self.job = "1234deadbeef"
        self.scope = {"mode": "mac", "destination": str(self.destination),
                      "destination_inode": directory_identity(self.destination), "exclusions": []}
        self.file = {"path": "/sdcard/notes.txt", "local_rel": "notes.txt"}
        self.store.start(self.job, self.scope, [self.file], 1, lambda scope: "exact-target")
        self.source = self.workspace / "pull.part"
        self.source.write_bytes(b"synthetic payload")
        self.result = {"status": "copied", "receipt": {
            "size": self.source.stat().st_size, "sha256": hashlib.sha256(self.source.read_bytes()).hexdigest(),
        }}

    def publish(self, check=lambda: None):
        publish(self.store, self.job, 1, 0, self.file, self.scope, self.source, self.result, check)

    def reopen_and_reconcile(self):
        reopened = TransferStore(self.journal)
        row = reopened.file_rows(self.job)[0]
        reconcile_publication(reopened, self.job, row, self.scope)
        return reopened.job(self.job)

    def test_reconcile_after_destination_link_before_record(self):
        with patch("rescue_app.transfer_worker.finalize_publication", side_effect=SystemExit):
            with self.assertRaises(SystemExit):
                self.publish()
        self.assertEqual(self.store.job(self.job)["unique_saved"], 0)
        result = self.reopen_and_reconcile()
        self.assertEqual(result["unique_saved"], 1)
        self.assertEqual(result["attempts"][0]["counts"]["copied"], 1)
        self.assertEqual((self.destination / "notes.txt").read_bytes(), self.source.read_bytes())
        self.assertEqual([p.name for p in self.destination.iterdir()], ["notes.txt"])

    def test_reconcile_unlinked_verified_stage_does_not_adopt_it(self):
        def exit_before_link():
            raise SystemExit()
        with self.assertRaises(SystemExit):
            self.publish(exit_before_link)
        self.assertEqual(len(list(self.destination.iterdir())), 1)
        result = self.reopen_and_reconcile()
        self.assertEqual(result["unique_saved"], 0)
        self.assertEqual(result["pending"], 1)
        self.assertEqual(list(self.destination.iterdir()), [])

    def test_reconcile_incomplete_stage_does_not_adopt_it(self):
        with patch("rescue_app.transfer_worker.shutil.copyfileobj", side_effect=SystemExit):
            with self.assertRaises(SystemExit):
                self.publish()
        result = self.reopen_and_reconcile()
        self.assertEqual(result["pending"], 1)
        self.assertEqual(list(self.destination.iterdir()), [])

    def test_competing_exact_reservation_remains_durable(self):
        with self.assertRaisesRegex(ValueError, "already reserved"):
            TransferStore(self.journal).start("other", dict(self.scope), [self.file], 2, lambda scope: "exact-target")
        self.assertIsNone(self.store.spec("other"))

    def test_an_existing_or_racing_exact_file_is_never_overwritten(self):
        result = self.destination / "notes.txt"
        with self.assertRaisesRegex(FileFailure, "appeared"):
            self.publish(lambda: result.write_bytes(b"unrelated"))
        self.assertEqual(self.reopen_and_reconcile()["unique_saved"], 0)
        self.assertEqual(result.read_bytes(), b"unrelated")
        with self.assertRaisesRegex(FileFailure, "exists"):
            self.publish()

    def test_case_publication_keeps_case_variant_collision_bytes(self):
        original = self.destination / "NOTES.txt"
        original.write_bytes(b"unrelated existing case file")
        self.scope["mode"] = "case"
        self.publish()
        result = self.store.job(self.job)["files"][0]["result"]
        self.assertNotEqual(result["local_rel"].casefold(), original.name.casefold())
        self.assertEqual((self.destination / result["local_rel"]).read_bytes(), self.source.read_bytes())
        self.assertEqual(original.read_bytes(), b"unrelated existing case file")

    def test_reconcile_never_adopts_unrelated_identical_bytes(self):
        def crash_with_unrelated_target():
            (self.destination / "notes.txt").write_bytes(self.source.read_bytes())
            raise SystemExit()
        with self.assertRaises(SystemExit):
            self.publish(crash_with_unrelated_target)
        self.assertEqual(self.reopen_and_reconcile()["unique_saved"], 0)
        self.assertEqual((self.destination / "notes.txt").read_bytes(), self.source.read_bytes())

    def test_destination_replacement_and_path_symlinks_are_rejected(self):
        moved = self.workspace / "moved"
        other = self.workspace / "other"
        other.mkdir()

        def swap():
            self.destination.rename(moved)
            self.destination.symlink_to(other, target_is_directory=True)
        with self.assertRaises(OSError):
            self.publish(swap)
        self.assertEqual(list(other.iterdir()), [])
        self.assertFalse((moved / "notes.txt").exists())
        with self.assertRaises(OSError):
            self.publish()

    def test_legacy_receipt_cannot_supply_a_missing_case_identity(self):
        from rescue_app.transfer_api import TransferAPI
        import json

        path = self.destination / "metadata"
        path.mkdir()
        (path / "acquisition.json").write_text(json.dumps({"device_identity": {"ro_serialno": "same"}}))
        api = object.__new__(TransferAPI)
        with self.assertRaises(StaleConnection):
            api.case_identity(self.destination, {
                "ro.serialno": "same", "ro.product.model": "known", "ro.build.fingerprint": "hash",
            })

    def test_exact_command_grammar_is_literal_and_narrow(self):
        self.assertEqual(parse_pull('pull "/sdcard/2; 3.txt" "~/Downloads/Rescue/"'),
                         ("/sdcard/2; 3.txt", "~/Downloads/Rescue/"))
        for command in [
            "ls", "adb -s active pull", "pull -a /sdcard/f /tmp/",
            'pull "/sdcard/a" "/tmp/" ; id', 'pull "/sdcard/a" "/tmp/" "/tmp/b"',
            'pull "/sdcard/a" "/tmp/result.txt"', 'pull "/sdcard/a" "relative/"',
            'pull "/sdcard/a" "/tmp/"\n', "ssh host",
        ]:
            with self.subTest(command=command), self.assertRaises(ValueError):
                parse_pull(command)


class QueuedScanTests(unittest.TestCase):
    def test_queued_scan_cannot_start_on_the_new_generation(self):
        app = object.__new__(RescueServer)
        app.scan_operation = None
        app.storage = Mock()
        generation = 1

        @contextmanager
        def verified(expected=None):
            if expected is not None and expected != generation:
                raise StaleConnection("changed")
            yield ConnectionBinding("phone", str(generation), generation, {})

        with tempfile.TemporaryDirectory() as root:
            app.conn = Mock(verified=verified)
            app.ops = OperationManager(max_per_device=1, journal_path=Path(root) / "operations.json",
                                       connection_guard=verified)
            gate = threading.Event()
            blocker = app.ops.submit_callable("other", "phone", "jobs", lambda *_: gate.wait(4))
            try:
                scan = app.ops.get(app.start_scan("/sdcard")["id"])
                self.assertEqual(scan.state, OperationState.QUEUED)
                generation = 2
                gate.set()
                deadline = time.monotonic() + 5
                while scan.state not in TERMINAL_STATES and time.monotonic() < deadline:
                    time.sleep(.02)
                self.assertEqual(scan.state, OperationState.INTERRUPTED)
                app.storage.assert_not_called()
                self.assertEqual(blocker.state, OperationState.COMPLETED)
            finally:
                gate.set()
                app.ops.shutdown()


if __name__ == "__main__":
    unittest.main()
