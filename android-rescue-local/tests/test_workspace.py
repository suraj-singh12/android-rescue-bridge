import threading
import unittest

from rescue_app.storage import StorageService, parent_within
from rescue_app.web_ui import INDEX_HTML
from rescue_app.webapp import bind_workspace


class FakeAdb:
    def __init__(self, paths):
        self.paths = list(paths)

    def stream_shell(self, command, cancel, *, timeout):
        for path in self.paths:
            if cancel.is_set():
                return
            yield path.encode() + b"\0"

    def iter_shallow(self, remote, sink):
        yield from self.paths

    def path_kind(self, path):
        return "D" if path.endswith("dir") else "F"

    def file_size(self, path):
        return 12


class WorkspaceTests(unittest.TestCase):
    def test_workspaces_hold_distinct_loopback_ports(self):
        with bind_workspace() as first, bind_workspace() as second:
            self.assertEqual(first.server_address[0], "127.0.0.1")
            self.assertEqual(second.server_address[0], "127.0.0.1")
            self.assertGreater(first.server_address[1], 0)
            self.assertGreater(second.server_address[1], 0)
            self.assertNotEqual(first.server_address[1], second.server_address[1])
            self.assertEqual(first.socket.getsockname(), first.server_address)
            self.assertEqual(second.socket.getsockname(), second.server_address)

    def service(self, paths):
        svc = object.__new__(StorageService)
        svc.adb = FakeAdb(paths)
        from rescue_app.backend import load_engine
        svc.engine = load_engine()
        return svc

    def test_embedded_workspace_contains_required_operator_surfaces(self):
        for text in ("Basic", "Power", "Quick Rescue", "Files", "Transfers", "Select all visible items",
                     "Advanced acquisition", "Rescue History", "Diagnostics", "Export redacted diagnostics",
                     "const TOKEN=__RESCUE_TOKEN__", "Activity", "/api/advanced/start", "Reviewed scope"):
            self.assertIn(text, INDEX_HTML)
        for text in ("I own this device", "I own this phone", "https://cdn", "Prototype controls", "loadPreset", "simulated destination"):
            self.assertNotIn(text, INDEX_HTML)

    def test_incremental_scan_reports_batches_and_completion(self):
        svc = self.service(["/sdcard/a.jpg", "/sdcard/b.jpg"])
        batches = []
        result = svc.scan_files("/sdcard", threading.Event(), lambda msg, payload: batches.append(dict(payload)), batch_size=1)
        self.assertTrue(result["complete"])
        self.assertEqual(result["files"], 2)
        self.assertGreaterEqual(sum(len(x.get("batch", [])) for x in batches), 2)
        self.assertIn("time_to_first_result", batches[0])

    def test_scan_cancellation_is_explicitly_partial(self):
        svc = self.service(["/sdcard/a", "/sdcard/b"])
        cancel = threading.Event()
        cancel.set()
        result = svc.scan_files("/sdcard", cancel, lambda msg, payload: None)
        self.assertFalse(result["complete"])
        self.assertTrue(result["cancelled"])

    def test_shallow_listing_preserves_kind_and_size(self):
        svc = self.service(["/sdcard/dir", "/sdcard/file.txt"])
        entries = svc.list_directory("/sdcard")
        self.assertEqual([e.kind for e in entries], ["D", "F"])
        self.assertEqual(entries[1].size, 12)


    def test_shallow_listing_uses_batched_metadata_when_available(self):
        class BatchingAdb(FakeAdb):
            def __init__(self, paths):
                super().__init__(paths)
                self.metadata_calls = 0
            def metadata_batch(self, paths):
                self.metadata_calls += 1
                return [("D" if p.endswith("dir") else "F", 12, "2026-01-01 00:00:00") for p in paths]
        svc = object.__new__(StorageService)
        svc.adb = BatchingAdb(["/sdcard/dir", "/sdcard/file.txt"])
        entries = svc.list_directory("/sdcard")
        self.assertEqual(svc.adb.metadata_calls, 1)
        self.assertEqual(entries[1].modified, "2026-01-01 00:00:00")
        self.assertEqual(entries[1].size, 12)

    def test_parent_navigation_cannot_escape_storage_root(self):
        self.assertEqual(parent_within("/sdcard", "/sdcard"), "/sdcard")
        self.assertEqual(parent_within("/sdcard", "/sdcard/DCIM/Camera"), "/sdcard/DCIM")
        self.assertEqual(parent_within("/sdcard", "/"), "/sdcard")

    def test_workspace_folder_normalizes_scope_and_preserves_partial_metadata(self):
        from unittest.mock import patch

        class ScopedAdb(FakeAdb):
            def canonical_path(self, path, *, strict):
                return path.replace("/sdcard", "/storage/emulated/0", 1)

            def metadata_batch(self, paths, *, readable):
                self.assert_readable = readable
                return [("P" if path.endswith("denied") else "F", 12, "") for path in paths]

            def iter_shallow(self, path, sink):
                yield path + "/denied"
                yield path + "/file"
                sink(1, "Unreadable subtree")

        service = self.service([])
        service.engine = object()
        service.adb = ScopedAdb([])
        service.readable_roots = lambda: [{"remote": "/storage/emulated/0"}]
        with patch("rescue_app.storage.scoped_metadata", return_value=("D", None, "")):
            folder = service.workspace_folder("/sdcard/Documents")
            self.assertEqual(folder["path"], "/storage/emulated/0/Documents")
            self.assertTrue(folder["partial"])
            self.assertEqual([row["kind"] for row in folder["entries"]], ["P", "F"])
            self.assertTrue(service.adb.assert_readable)
            with self.assertRaisesRegex(ValueError, "outside"):
                service.workspace_folder("/system")

    def test_legacy_browse_routes_close_service_when_metadata_fails(self):
        from unittest.mock import Mock
        from rescue_app.webapp import Handler

        for route, probe in (("/api/storage/roots", "roots"), ("/api/storage/list", "list_directory")):
            with self.subTest(route=route):
                handler = Handler.__new__(Handler)
                handler.path = route
                handler.authorized = Mock(return_value=True)
                handler.error = Mock()
                handler.server = Mock()
                service = handler.app.storage.return_value
                failure = OSError("metadata query failed")
                getattr(service, probe).side_effect = failure
                handler.do_GET()
                service.close.assert_called_once_with()
                handler.error.assert_called_once_with(failure)

    def test_device_rows_escape_values_and_use_delegated_controls(self):
        self.assertNotIn("onclick=", INDEX_HTML)
        self.assertIn('value: row.serial, key: "device-" + row.serial', INDEX_HTML)
        self.assertIn('data-value="${escape(value)}"', INDEX_HTML)

    def test_terminal_workspace_retains_the_native_prompt_and_pty_routes(self):
        for text in ("api/terminal/resize", "api/terminal/output", "Search output", "Clear recorded command history",
                     "Split view", "ResizeObserver", "new Terminal(", 'id="direct-command"', "api/mac-adb/command",
                     'data-form="terminal-command"'):
            self.assertIn(text, INDEX_HTML)
        import rescue_app.webapp as webapp
        from pathlib import Path
        source = Path(webapp.__file__).read_text(encoding="utf-8")
        self.assertIn('path == "/api/terminal/search"', source)
        self.assertIn('host_name not in {"127.0.0.1", "localhost", "::1"}', source)
        self.assertNotIn('line.startswith("Case: ")', source)
        self.assertIn('self.app.activity(', source)
        self.assertIn('app.advanced.start(data)', source)

    def test_operator_errors_are_humanized_and_export_redaction_preserves_time(self):
        from rescue_app.webapp import RescueServer
        self.assertIn("body.error || body.detail", INDEX_HTML)
        redacted = RescueServer.redact_diagnostics("time: 2026-12-06 10:43:37\nendpoint 192.168.1.20:5555 serial ABCD12345")
        self.assertIn("10:43:37", redacted)
        self.assertNotIn("192.168.1.20:5555", redacted)
        self.assertNotIn("ABCD12345", redacted)
        self.assertNotIn("phone.local:555", RescueServer.redact_diagnostics("connect phone.local:555 failed"))


if __name__ == "__main__":
    unittest.main()
