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
