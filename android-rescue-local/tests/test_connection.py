"""Synthetic connection-manager tests; never contact a real device."""
import subprocess
import tempfile
import threading
import time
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
        if len(tail) >= 4 and tail[0] == "-t" and tail[2] == "shell":
            if self.health:
                return cp(self.identity + "\n__android_rescue_ok__\n")
            return cp("", rc=1)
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
        self.assertEqual(manager.state, ConnectionState.AMBIGUOUS)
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
                return cp("Enter pairing code: Successfully paired to synthetic phone\n")
            return runner(args, timeout=timeout, input_text=input_text)
        manager.runner = pair_success
        self.assertTrue(manager.pair("192.0.2.10:37000", "123456"))
        pair_calls = [c for c in calls if len(c[0]) > 2 and c[0][1] == "pair"]
        self.assertEqual(pair_calls[0][1], "123456\n")

    def test_pair_failure_redacts_and_preserves_active_usb(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        generation = manager.snapshot()["connection_generation"]
        def fault(args, timeout, input_text):
            if args[1] == "pair":
                return cp(stderr="protocol fault " + input_text, rc=1)
            return runner(args, timeout, input_text)
        manager.runner = fault
        code = "234567"
        self.assertFalse(manager.pair("192.168.1.10:37000", code))
        self.assertIn("handshake", manager.wireless_detail)
        self.assertNotIn(code, str(manager.snapshot()) + manager.config_path.read_text())
        with manager.verified(generation) as binding:
            self.assertEqual(binding.serial, "SERIAL123")
        for address in ("", "127.0.0.1:1234", "192.168.1.1:0", "8.8.8.8:4444", "phone.local:65536"):
            with self.assertRaises(ValueError):
                manager.connect(endpoint=address)

    def test_verified_transport_grouping_and_connection_failure(self):
        runner = FakeRunner()
        runner.rows += "192.168.1.10:37100 device model:Pixel_8 transport_id:2\n"
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        self.assertTrue(all(row["related"] for row in manager.snapshot()["devices"]))
        runner.connect_out = "failed to connect: Connection refused"
        self.assertFalse(manager.connect(endpoint="192.168.1.10:37100"))
        self.assertIn("network", manager.wireless_detail)
        self.assertEqual(manager.selected_serial, "SERIAL123")
        self.assertEqual(manager.wireless_discovery()["endpoints"], [])

    def test_pair_timeout_keeps_exception_data_private(self):
        manager = self.make_manager(FakeRunner())
        manager.start_server()
        def timeout_runner(args, timeout, input_text):
            raise subprocess.TimeoutExpired(args, timeout, output=input_text)
        manager.runner = timeout_runner
        self.assertFalse(manager.pair("192.168.1.10:37000", "765432"))
        self.assertIn("time", manager.wireless_detail)
        self.assertNotIn("765432", manager.wireless_detail)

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

    def test_monitor_returns_same_phone_without_refresh_and_retires_old_binding(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        manager.poll_interval = 0.02
        events = []
        manager.callback = events.append
        self.assertTrue(manager.connect("SERIAL123"))
        old = manager.snapshot()["connection_generation"]
        manager.start_monitoring()
        self.addCleanup(manager.stop_monitoring)

        def wait(predicate):
            deadline = time.monotonic() + 2
            while not predicate():
                if time.monotonic() >= deadline:
                    self.fail(f"Unexpected state: {manager.snapshot()}")
                time.sleep(0.01)

        runner.rows = ""
        wait(lambda: manager.state == ConnectionState.RECONNECTING)
        self.assertIn(old, [event.retired_generation for event in events])
        runner.rows = "SERIAL123 device transport_id:7\n"
        wait(lambda: manager.state == ConnectionState.CONNECTED)
        with manager.verified() as binding:
            self.assertGreater(binding.generation, old)
            self.assertEqual(binding.transport_id, "7")
        self.assertTrue(any(call[:3] == ["adb", "-t", "7"] for call, _ in runner.calls))

    def test_visibility_and_missing_identity_cannot_become_ready(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        runner.identity = "ro.product.model=Pixel 8\n"
        self.assertFalse(manager.connect("SERIAL123"))
        self.assertEqual(manager.state, ConnectionState.IDENTITY_UNVERIFIED)
        manager.scan(verify_active=False)
        self.assertEqual(manager.state, ConnectionState.IDENTITY_UNVERIFIED)
        with self.assertRaises(ValueError), manager.verified():
            self.fail("Missing stable identity authorized work")

    def test_transport_replacement_rechecks_identity_within_health_window(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        runner.identity = runner.identity.replace("hardware-one", "hardware-other")
        runner.rows = "SERIAL123 device transport_id:2\n"
        for _ in range(3):
            manager.scan(verify_active=False)
            self.assertEqual(manager.state, ConnectionState.DEVICE_MISMATCH)
        self.assertTrue(manager.connect("SERIAL123"))  # Explicit selection starts a distinct binding.

    def test_offline_and_uncertain_return_revoke_binding_until_verified(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        generation = manager.snapshot()["connection_generation"]
        manager.scan()
        self.assertEqual(manager.snapshot()["connection_generation"], generation)
        runner.rows = "SERIAL123 offline transport_id:1\n"
        manager.scan(verify_active=False)
        self.assertEqual(manager.state, ConnectionState.UNRESPONSIVE)
        runner.rows = "SERIAL123 device transport_id:2\n"
        identity = runner.identity
        runner.identity = identity.replace("hardware-one", "unknown")
        manager.scan(verify_active=False)
        self.assertEqual(manager.state, ConnectionState.IDENTITY_UNVERIFIED)
        runner.identity = identity
        manager.scan(verify_active=False)
        self.assertEqual(manager.state, ConnectionState.CONNECTED)
        self.assertGreater(manager.snapshot()["connection_generation"], generation)

    def test_late_probe_cannot_override_operator_disconnect(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        self.assertTrue(manager.connect("SERIAL123"))
        entered, release = threading.Event(), threading.Event()

        def delayed(args, **kwargs):
            if args[1] == "-t":
                entered.set()
                release.wait(2)
            return runner(args, **kwargs)

        manager.runner = delayed
        thread = threading.Thread(target=manager.scan)
        thread.start()
        try:
            self.assertTrue(entered.wait(2))
            manager.disconnect()
        finally:
            release.set()
            thread.join(2)
        self.assertEqual(manager.state, ConnectionState.DISCONNECTED)
        self.assertIsNone(manager.selected_serial)

    def test_diagnostics_redacts_serial(self):
        runner = FakeRunner()
        manager = self.make_manager(runner)
        manager.scan(verify_active=False)
        text = manager.diagnostics()
        self.assertNotIn("SERIAL123", text)
        self.assertIn("central state", text)


if __name__ == "__main__":
    unittest.main()
