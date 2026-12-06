import threading
import unittest

from rescue_app.storage import StorageService, parent_within
from rescue_app.web_ui import INDEX_HTML


class FakeAdb:
    def __init__(self, paths):
        self.paths = list(paths)

    def iter_find(self, remote, kind, sink):
        for path in self.paths:
            yield path

    def iter_shallow(self, remote, sink):
        yield from self.paths

    def path_kind(self, path):
        return "D" if path.endswith("dir") else "F"

    def file_size(self, path):
        return 12


class WorkspaceTests(unittest.TestCase):
    def service(self, paths):
        svc = object.__new__(StorageService)
        svc.adb = FakeAdb(paths)
        return svc

    def test_embedded_workspace_contains_required_operator_surfaces(self):
        for text in ("Connection", "Quick Rescue", "Storage", "Scan & Search", "Operation Centre", "Terminal", "Rescue History", "Diagnostics"):
            self.assertIn(text, INDEX_HTML)
        self.assertIn("I own this device or have explicit authorization", INDEX_HTML)
        self.assertNotIn("https://cdn", INDEX_HTML)
        for text in ("Select visible", "Export visible", "storageBack()", "storageForward()", "Modified", "data-crumb", "not proof of source immutability", "Export redacted diagnostics", "const TOKEN=__RESCUE_TOKEN__", "runAdvanced", "data-serial"):
            self.assertIn(text, INDEX_HTML)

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

    def test_device_rows_do_not_embed_serials_in_inline_javascript(self):
        from rescue_app.web_ui import INDEX_HTML
        self.assertNotIn("onclick=\"selectDevice(", INDEX_HTML)
        self.assertIn("tr[data-serial]", INDEX_HTML)

    def test_terminal_workspace_exposes_resize_search_history_and_split_controls(self):
        for text in ("api/terminal/resize", "Search output", "Command history", "Split view", "ResizeObserver", "command_history", "source_verification", "Number.isFinite(Number(r.stats.time_to_first_result))", "await refresh();show('rescue')", "let draft=document.getElementById('termCommandInput')?.value"):
            self.assertIn(text, INDEX_HTML)
        import rescue_app.webapp as webapp
        source = open(webapp.__file__, encoding="utf-8").read()
        self.assertIn('path == "/api/terminal/search"', source)
        self.assertIn('host_name not in {"127.0.0.1", "localhost", "::1"}', source)
        self.assertIn('json.loads(line[6:].strip())', source)

    def test_operator_errors_are_humanized_and_export_redaction_preserves_time(self):
        from rescue_app.web_ui import INDEX_HTML
        from rescue_app.webapp import RescueServer
        self.assertIn("function humanError", INDEX_HTML)
        self.assertIn("x.error||x.detail||t", INDEX_HTML)
        redacted = RescueServer.redact_diagnostics("time: 2026-12-06 10:43:37\nendpoint 192.168.1.20:5555 serial ABCD12345")
        self.assertIn("10:43:37", redacted)
        self.assertNotIn("192.168.1.20:5555", redacted)
        self.assertNotIn("ABCD12345", redacted)
        self.assertNotIn("phone.local:555", RescueServer.redact_diagnostics("connect phone.local:555 failed"))


if __name__ == "__main__":
    unittest.main()
