import tempfile
import unittest
from pathlib import Path

from rescue_app import apk, outbound
from synthetic_apk import write


class OutboundTests(unittest.TestCase):
    def test_literal_mac_paths(self):
        command = 'push "/Users/Test/旅行 album" "/sdcard/Download/"'
        self.assertEqual(outbound.command_scope(command, 9)["paths"], ["/Users/Test/旅行 album"])
        for line in ('install -r "/app.apk"', 'push /file /sdcard/ ; pwd', 'install-multiple /base.apk'):
            with self.assertRaises(ValueError):
                outbound.command_scope(line, 9)
        self.assertIsNone(outbound.command_scope("sh -c pwd", 9))

    def test_inspect_describes_without_reading(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            (root / "Album/Day 1").mkdir(parents=True)
            (root / "Album/Empty").mkdir()
            (root / "Album/Day 1/海辺 beach.jpg").write_bytes(b"12345")
            (root / "Album/.hidden").write_bytes(b"12")
            (root / "Album/link").symlink_to(root / "Album/.hidden")
            (root / "note.txt").write_bytes(b"123")
            result = outbound.inspect({"paths": [str(root / "Album"), str(root / "note.txt"), str(root / "gone"),
                                                 "relative", str(root / "Album/../note.txt"), "/"]})
            album, note, *missing = result["items"]
            self.assertEqual((album["kind"], album["files"], album["folders"], album["links"], album["size"]), ("folder", 2, 2, 1, 7))
            self.assertEqual([(row["name"], row["kind"]) for row in album["children"]],
                             [(".hidden", "file"), ("Day 1", "folder"), ("Empty", "folder"), ("link", "unsupported")])
            self.assertEqual((note["kind"], note["size"]), ("file", 3))
            self.assertEqual([item["kind"] for item in missing], ["missing"] * 4)
            self.assertFalse(result["partial"])
            for bad in ({"paths": "x"}, {"paths": [1]}, {"paths": ["/x"] * 501}, {"paths": [], "extra": 1}):
                with self.assertRaises(ValueError):
                    outbound.inspect(bad)

    def test_inspect_is_bounded(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            for index in range(outbound.LISTED + 30):
                (root / f"{index:04}.txt").write_bytes(b"1")
            limit, outbound.INSPECT_LIMIT = outbound.INSPECT_LIMIT, 220
            try:
                result = outbound.inspect({"paths": [str(root)]})
            finally:
                outbound.INSPECT_LIMIT = limit
            self.assertTrue(result["partial"])
            self.assertEqual(len(result["items"][0]["children"]), outbound.LISTED)
            self.assertEqual(result["items"][0]["entries"], outbound.LISTED + 30)

    def test_occupied_reports_names_in_use(self):
        class Result:
            def __init__(self, stdout, code=0):
                self.stdout, self.returncode = stdout, code

        class Phone:
            def __init__(self, code=0):
                self.calls, self.code = [], code

            def shell(self, command, timeout=None):
                self.calls.append(command)
                return Result("/sdcard/Download/it's here.txt\n/sdcard/Download/a\u2028b\n" if "it" in command else "", self.code)

        files = [{"target": "/sdcard/Download/it's here.txt"}, {"target": "/sdcard/Download/$(reboot).txt"},
                 {"target": "/sdcard/Download/settled.txt", "reconcile": True}] + [{"target": f"/sdcard/Download/{n}"} for n in range(150)]
        phone = Phone()
        self.assertEqual(outbound.occupied(phone, {"files": files}), ["/sdcard/Download/it's here.txt", "/sdcard/Download/a\u2028b"])
        self.assertEqual(len(phone.calls), 2)
        self.assertIn("'/sdcard/Download/$(reboot).txt'", phone.calls[0])
        self.assertIn("""'/sdcard/Download/it'"'"'s here.txt'""", phone.calls[0])
        self.assertNotIn("settled.txt", "".join(phone.calls))
        with self.assertRaises(ValueError):
            outbound.occupied(Phone(1), {"files": files})

    def test_storage_boundaries(self):
        for path in ["/sdcard/Android/data", "/sdcard/ANDROID/obb", "/data", "/sdcard/foo/../x",
                     "/sdcard//x", "/sdcard/a\nb", "/sdcard2"]:
            with self.assertRaises(ValueError):
                outbound.phone_path(path)
        self.assertEqual(outbound.phone_path("/storage/emulated/0/Download/"), "/sdcard/Download")

    def test_base_and_split_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()

            def item(name, split="", package="org.example.app", version=8):
                path = root / name
                write(path, package, split, version)
                return outbound.snapshot(path, package=True)

            base = item("app.apk")
            split = item("lang.apk", "config.en")
            self.assertEqual(apk.plans([split, base], True)[0]["version"], 8)
            for files in ([base], [split, split], [base, item("old.apk", "config.en", version=7)],
                          [base, item("other.apk", "x", "org.example.other")]):
                with self.assertRaises(ValueError):
                    apk.plans(files, True)
            with self.assertRaises(ValueError):
                apk.plans([base, split], False)

    def test_changed_missing_or_redirected(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp).resolve() / "test"
            path.write_bytes(b"abcdef")
            old = outbound.snapshot(path)
            path.write_bytes(b"ABCDEF")
            with self.assertRaises(ValueError):
                outbound.snapshot(path, expected=old)
            path.unlink()
            with self.assertRaises(FileNotFoundError):
                outbound.snapshot(path, expected=old)
            other = path.with_name("other")
            other.write_bytes(b"abcdef")
            path.symlink_to(other)
            with self.assertRaises(ValueError):
                outbound.snapshot(path, expected=old)

    def test_settle_separates_unpublished_from_unconfirmed(self):
        rows = [dict(label="a", status="running", source="/a", stage="pushing"),
                dict(label="b", status="running", source="/b", stage="publishing"),
                dict(label="c", status="running"),
                dict(label="d", status="completed", detail="kept")]
        outbound.settle({"items": rows}, "The phone disconnected")
        self.assertEqual([row["status"] for row in rows], ["pending", "uncertain", "uncertain", "completed"])
        self.assertEqual(rows[3]["detail"], "kept")
        self.assertTrue(all("stage" not in row for row in rows))

    def test_retry_keeps_confirmed_and_never_expands(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            files = []
            for name in ("done", "lost", "unsure", "edited", "gone"):
                path = root / name
                path.write_text(name)
                files.append(dict(path=str(path), target="/sdcard/Download/" + name,
                                  signature=outbound.signature(path.lstat())))
            (root / "added later").write_text("not reviewed")
            (root / "edited").write_text("different bytes now")
            (root / "gone").unlink()
            status = dict(done="completed", lost="pending", unsure="uncertain", edited="failed", gone="failed")
            result = {"items": [dict(label="/sdcard/Download/" + name, status=state,
                                     **({"staging": "/sdcard/Download/.rescue-" + "0" * 32} if name == "lost" else {}))
                                for name, state in status.items()]}
            todo, carried, cleanup, order = outbound.remaining(dict(files=files), result)
            self.assertEqual([Path(item["path"]).name for item in todo], ["lost", "unsure"])
            self.assertEqual([item.get("reconcile", False) for item in todo], [False, True])
            self.assertEqual({row["label"].rsplit("/", 1)[1]: row["status"] for row in carried},
                             dict(done="completed", edited="failed", gone="failed"))
            self.assertEqual(cleanup, ["/sdcard/Download/.rescue-" + "0" * 32])
            self.assertEqual(len(order), 5)
            # A second retry still shows the rows the first retry left out and still sends nothing new.
            second = {"items": [dict(row, carried=True) for row in carried] +
                      [dict(label="/sdcard/Download/lost", status="completed"),
                       dict(label="/sdcard/Download/unsure", status="conflict")]}
            todo, carried, _, _ = outbound.remaining(dict(files=todo, carried=carried, order=order), second)
            self.assertEqual([Path(item["path"]).name for item in todo], ["unsure"])
            self.assertEqual(sorted(row["label"].rsplit("/", 1)[1] for row in carried), ["done", "edited", "gone", "lost"])

    def test_retry_survives_repeated_stops_and_keeps_split_sets_whole(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()

            def item(name, **extra):
                path = root / name
                path.write_text(name)
                return dict(path=str(path), signature=outbound.signature(path.lstat()), **extra)

            files = [item("a", target="/p/a"), item("b", target="/p/b")]
            first = {"items": [dict(label="/p/a", status="completed"), dict(label="/p/b", status="uncertain")]}
            todo, carried, _, order = outbound.remaining(dict(files=files), first)
            scope = dict(files=todo, carried=carried, order=order)
            # The retry was cancelled while queued, then one stopped before it reached the file.
            for result in ({}, {"items": [dict(label="/p/a", status="completed", carried=True),
                                          dict(label="/p/b", status="pending")]}):
                todo, carried, _, _ = outbound.remaining(scope, result)
                self.assertEqual([(entry["target"], entry["reconcile"]) for entry in todo], [("/p/b", True)])
                self.assertEqual([(row["label"], row["status"]) for row in carried], [("/p/a", "completed")])
                scope = dict(files=todo, carried=carried, order=order)

            parts = [item("base.apk", apk=["org.test", 1, ""]), item("split.apk", apk=["org.test", 1, "config.en"]),
                     item("other.apk", apk=["org.other", 1, ""])]
            (root / "split.apk").write_text("rebuilt since the review")
            failed = {"items": [dict(label="org.test", status="failed"), dict(label="org.other", status="failed")]}
            todo, carried, _, _ = outbound.remaining(dict(files=parts), failed)
            self.assertEqual([entry["apk"][0] for entry in todo], ["org.other"])
            self.assertEqual([(row["label"], row["status"]) for row in carried], [("org.test", "failed")])


if __name__ == "__main__":
    unittest.main()
