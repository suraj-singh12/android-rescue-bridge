"""Synthetic connection-manager tests; never contact a real device."""
import subprocess
import tempfile
import unittest
from pathlib import Path

from rescue_app.connection import ConnectionManager, ConnectionState, DeviceInfo, parse_devices


def cp(stdout="", stderr="", rc=0):
    return subprocess.CompletedProcess([], rc, stdout, stderr)


class FakeRunner:
    def __init__(self):
        self.rows = "SERIAL123 device usb:1 model:Pixel_8 device:shiba transport_id:1\n"
        self.health = True
        self.identity = (
            "ro.product.manufacturer=Google\n"
            "ro.product.model=Pixel 8\n"
            "ro.product.device=shiba\n"
            "ro.build.version.release=15\n"
            "ro.build.version.sdk=35\n"
            "ro.build.fingerprint=fingerprint-one\n"
            "ro.serialno=hardware-one\n"
        )
        self.calls = []
        self.connect_rc = 0
        self.connect_out = "connected to 192.0.2.10:5555\n"

    def __call__(self, args, timeout=30, input_text=None):
        self.calls.append((list(args), input_text))
        tail = list(args[1:]) if args and args[0] == "adb" else list(args)
        if tail[:2] == ["devices", "-l"]:
            return cp(self.rows)
        if tail[:1] == ["start-server"]:
            return cp("")
        if tail[:2] == ["connect", "192.0.2.10:5555"]:
            self.rows = "192.0.2.10:5555 device model:Pixel_8 device:shiba transport_id:2\n"
            return cp(self.connect_out, rc=self.connect_rc)
        if tail[:1] == ["connect"]:
            return cp(self.connect_out, rc=self.connect_rc)
        if len(tail) >= 4 and tail[0] == "-s" and tail[2] == "shell":
            command = tail[3]
            if "echo" in command:
                return cp("__android_rescue_ok__\n" if self.health else "", rc=0 if self.health else 1)
            if "getprop" in command:
                return cp(self.identity)
        if tail[:2] == ["mdns", "services"]:
            return cp("adb-service\t192.0.2.10:5555\n")
        if tail[:1] == ["version"]:
            return cp("Android Debug Bridge version 1.0.41\n")
        return cp("", rc=1)


class ConnectionTests(unittest.TestCase):
    def make_manager(self, runner):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        return ConnectionManager("adb", runner=runner, config_path=Path(tmp.name) / "connection.json")

    def test_parse_devices_distinguishes_unauthorized_and_wireless(self):
        rows = parse_devices(
            "List of devices attached\n"
            "ABC unauthorized usb:1 model:Pixel\n"
            "192.0.2.10:5555 device model:Pixel_8 device:shiba transport_id:2\n"
        )
        self.assertEqual(rows[0].adb_state, "unauthorized")
        self.assertEqual(rows[1].connection_kind, "wireless")

    def test_connect_requires_shell_round_trip_and_binds_identity(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        self.assertEqual(manager.state, ConnectionState.CONNECTED)
        self.assertEqual(manager.active_identity["ro.serialno"], "hardware-one")
        self.assertTrue(manager.validate_active_device("SERIAL123"))

    def test_successful_devices_row_alone_is_not_connected(self):
        runner = FakeRunner()
        runner.health = False
        manager = self.make_manager(runner)
        self.assertFalse(manager.connect("SERIAL123"))
        self.assertEqual(manager.state, ConnectionState.UNRESPONSIVE)

    def test_multiple_devices_require_explicit_selection(self):
        runner = FakeRunner()
        runner.rows = (
            "ONE device model:A device:a transport_id:1\n"
            "TWO device model:B device:b transport_id:2\n"
        )
        manager = self.make_manager(runner)
        self.assertFalse(manager.connect())
        self.assertEqual(manager.state, ConnectionState.CONNECTION_FAILED)
        self.assertIn("Multiple", manager.detail)

    def test_unauthorized_device_is_not_reported_connected(self):
        runner = FakeRunner()
        runner.rows = "SERIAL123 unauthorized usb:1 model:Pixel_8\n"
        manager = self.make_manager(runner)
        self.assertFalse(manager.connect("SERIAL123"))
        self.assertEqual(manager.state, ConnectionState.AUTHORIZATION_REQUIRED)

    def test_identity_mismatch_is_explicit(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        runner.identity = runner.identity.replace("fingerprint-one", "fingerprint-two")
        self.assertFalse(manager.validate_active_device("SERIAL123"))
        self.assertEqual(manager.state, ConnectionState.DEVICE_MISMATCH)

    def test_pair_uses_standard_adb_pair_with_operator_code(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        calls = []
        def pair_success(args, timeout=30, input_text=None):
            calls.append((list(args), input_text))
            if list(args[1:])[:2] == ["pair", "192.0.2.10:37000"]:
                return cp("Successfully paired\n")
            return runner(args, timeout=timeout, input_text=input_text)
        manager.runner = pair_success
        self.assertTrue(manager.pair("192.0.2.10:37000", "123456"))
        pair_calls = [c for c in calls if len(c[0]) > 2 and c[0][1] == "pair"]
        self.assertEqual(pair_calls[0][1], "123456\n")

    def test_disappearance_does_not_silently_switch_to_another_device(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        runner.rows = "OTHER999 device model:Other device:other transport_id:9\n"
        manager.scan(verify_active=False)
        self.assertIn(manager.state, (ConnectionState.RECONNECTING, ConnectionState.DISCONNECTED, ConnectionState.CONNECTION_FAILED))
        self.assertNotEqual(manager.selected_serial, "OTHER999")

    def test_wireless_endpoint_connect_is_verified(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect(endpoint="192.0.2.10:5555"))
        self.assertEqual(manager.selected_serial, "192.0.2.10:5555")
        self.assertEqual(manager.state, ConnectionState.CONNECTED)
        self.assertEqual(manager.devices[manager.selected_serial].connection_kind, "wireless")

    def test_same_build_devices_do_not_overwrite_repeat_metadata(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        base_identity = {
            "ro.build.fingerprint": "same-build",
            "ro.product.model": "Pixel 8",
        }
        first_identity = dict(base_identity); first_identity["ro.serialno"] = "hardware-a"
        second_identity = dict(base_identity); second_identity["ro.serialno"] = "hardware-b"
        first = DeviceInfo("SERIAL-A", "device", identity=first_identity)
        second = DeviceInfo("SERIAL-B", "device", identity=second_identity)
        manager._remember_device(first)
        manager._remember_device(second)
        self.assertEqual(manager.known_devices["hardware-a"]["last_serial"], "SERIAL-A")
        self.assertEqual(manager.known_devices["hardware-b"]["last_serial"], "SERIAL-B")

    def test_diagnostics_redacts_serial(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        manager.scan(verify_active=False)
        text = manager.diagnostics()
        self.assertNotIn("SERIAL123", text)
        self.assertIn("central state", text)


if __name__ == "__main__":
    unittest.main()
