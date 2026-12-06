"""Centralized Android device connection management.

The GUI and compatibility services must use this module instead of inventing
independent connection state.  It deliberately uses ordinary ADB commands only:
there is no authorization bypass, hidden access or internet-facing exposure.
"""
from __future__ import annotations

import json
import os
import re
import subprocess
import threading
import time
from dataclasses import dataclass, field
from enum import Enum
from pathlib import Path
from typing import Callable, Dict, List, Optional, Sequence


class ConnectionState(str, Enum):
    NO_DEVICE = "no_device"
    DETECTING = "detecting"
    AUTHORIZATION_REQUIRED = "authorization_required"
    PAIRING_REQUIRED = "pairing_required"
    CONNECTING = "connecting"
    CONNECTED = "connected"
    UNRESPONSIVE = "unresponsive"
    DISCONNECTED = "disconnected"
    RECONNECTING = "reconnecting"
    CONNECTION_FAILED = "connection_failed"
    DEVICE_MISMATCH = "device_mismatch"


@dataclass
class DeviceInfo:
    serial: str
    adb_state: str
    model: str = ""
    device: str = ""
    transport_id: str = ""
    connection_kind: str = "usb"
    identity: Dict[str, str] = field(default_factory=dict)

    @property
    def display_name(self) -> str:
        label = self.model or self.device or self.serial
        return f"{label} ({self.serial})"


@dataclass
class ConnectionEvent:
    state: ConnectionState
    detail: str = ""
    serial: Optional[str] = None
    device: Optional[DeviceInfo] = None
    at: float = field(default_factory=time.time)


CommandRunner = Callable[..., subprocess.CompletedProcess]
EventCallback = Callable[[ConnectionEvent], None]


def default_runner(args: Sequence[str], timeout: int = 30, input_text: Optional[str] = None) -> subprocess.CompletedProcess:
    return subprocess.run(
        list(args),
        input=input_text,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        timeout=timeout,
    )


def parse_devices(output: str) -> List[DeviceInfo]:
    """Parse `adb devices -l` output without treating unauthorized rows as usable."""
    devices: List[DeviceInfo] = []
    for line in output.splitlines():
        line = line.strip()
        if not line or line.startswith("List of devices") or line.startswith("*"):
            continue
        parts = line.split()
        if len(parts) < 2:
            continue
        serial, adb_state = parts[0], parts[1]
        attrs: Dict[str, str] = {}
        for token in parts[2:]:
            if ":" in token:
                key, value = token.split(":", 1)
                attrs[key] = value
        kind = "wireless" if re.match(r"^\d+\.\d+\.\d+\.\d+:\d+$", serial) or serial.startswith("adb-") else "usb"
        devices.append(
            DeviceInfo(
                serial=serial,
                adb_state=adb_state,
                model=attrs.get("model", ""),
                device=attrs.get("device", ""),
                transport_id=attrs.get("transport_id", ""),
                connection_kind=kind,
            )
        )
    return devices


class ConnectionManager:
    """Single owner of discovery, identity binding, verification and recovery.

    The manager never switches the active physical device merely because another
    device appears.  A selected serial must pass a shell round-trip before the
    state may become CONNECTED.  Monitoring is bounded and does not restart the
    global ADB server after initialization.
    """

    HEALTH_MARKER = "__android_rescue_ok__"
    IDENTITY_PROPS = (
        "ro.product.manufacturer",
        "ro.product.model",
        "ro.product.device",
        "ro.build.version.release",
        "ro.build.version.sdk",
        "ro.build.fingerprint",
        "ro.serialno",
    )

    def __init__(
        self,
        adb_path: str = "adb",
        *,
        runner: CommandRunner = default_runner,
        callback: Optional[EventCallback] = None,
        config_path: Optional[Path] = None,
        poll_interval: float = 2.0,
        health_interval: float = 8.0,
        reconnect_attempts: int = 3,
    ):
        self.adb_path = adb_path
        self.runner = runner
        self.callback = callback
        self.poll_interval = poll_interval
        self.health_interval = health_interval
        self.reconnect_attempts = reconnect_attempts
        self.config_path = config_path or Path.home() / "Library" / "Application Support" / "AndroidRescue" / "connection.json"
        self.state = ConnectionState.NO_DEVICE
        self.detail = "No device selected"
        self.devices: Dict[str, DeviceInfo] = {}
        self.selected_serial: Optional[str] = None
        self.active_identity: Dict[str, str] = {}
        self.last_error = ""
        self._lock = threading.RLock()
        self._stop = threading.Event()
        self._monitor: Optional[threading.Thread] = None
        self._server_started = False
        self._last_health = 0.0
        self._reconnect_count = 0
        self._next_reconnect_at = 0.0
        self.known_devices = self._load_known_devices()

    def _argv(self, args: Sequence[str]) -> List[str]:
        return [self.adb_path] + list(args)

    def _run(self, args: Sequence[str], timeout: int = 30, input_text: Optional[str] = None) -> subprocess.CompletedProcess:
        return self.runner(self._argv(args), timeout=timeout, input_text=input_text)

    def _emit(self, event: ConnectionEvent) -> None:
        if self.callback:
            try:
                self.callback(event)
            except Exception:
                # UI callback failures must not kill connection monitoring.
                pass

    def _set_state(self, state: ConnectionState, detail: str = "", device: Optional[DeviceInfo] = None) -> None:
        with self._lock:
            changed = state != self.state or detail != self.detail
            self.state = state
            self.detail = detail
            serial = self.selected_serial
        if changed:
            self._emit(ConnectionEvent(state=state, detail=detail, serial=serial, device=device))

    def start_server(self) -> bool:
        if self._server_started:
            return True
        try:
            result = self._run(["start-server"], timeout=20)
            self._server_started = result.returncode == 0
            if result.returncode != 0:
                self.last_error = (result.stderr or result.stdout or "adb start-server failed").strip()
            return self._server_started
        except Exception as exc:
            self.last_error = str(exc)
            return False

    def scan(self, *, verify_active: bool = True) -> List[DeviceInfo]:
        """Refresh device rows and update the central state once."""
        if self.state not in (ConnectionState.CONNECTED, ConnectionState.RECONNECTING):
            self._set_state(ConnectionState.DETECTING, "Looking for authorized Android devices")
        try:
            result = self._run(["devices", "-l"], timeout=15)
        except Exception as exc:
            self.last_error = str(exc)
            self._set_state(ConnectionState.CONNECTION_FAILED, f"ADB is unavailable: {exc}")
            return []
        if result.returncode != 0:
            self.last_error = (result.stderr or result.stdout or "adb devices failed").strip()
            self._set_state(ConnectionState.CONNECTION_FAILED, self.last_error)
            return []

        found = {device.serial: device for device in parse_devices(result.stdout or "")}
        with self._lock:
            self.devices = found
            selected = self.selected_serial

        if not found and not selected:
            self._set_state(ConnectionState.NO_DEVICE, "No Android device is currently visible to ADB")
            return []

        if selected:
            row = found.get(selected)
            if row is None:
                if self.state == ConnectionState.CONNECTED:
                    self._set_state(ConnectionState.RECONNECTING, "Device disappeared; waiting for the same device")
                elif self.state not in (ConnectionState.RECONNECTING, ConnectionState.CONNECTION_FAILED):
                    self._set_state(ConnectionState.DISCONNECTED, "Selected device is not currently visible")
                self._maybe_reconnect()
                return list(found.values())
            if row.adb_state == "unauthorized":
                self._set_state(ConnectionState.AUTHORIZATION_REQUIRED, "Unlock the phone and approve the USB debugging prompt", row)
                return list(found.values())
            if row.adb_state == "offline":
                self._set_state(ConnectionState.UNRESPONSIVE, "Device is visible but offline; reconnect it or revoke/retry authorization", row)
                return list(found.values())
            if row.adb_state != "device":
                self._set_state(ConnectionState.UNRESPONSIVE, f"Device ADB state is {row.adb_state}", row)
                return list(found.values())
            if verify_active and time.monotonic() - self._last_health >= self.health_interval:
                if self.verify_usable(selected):
                    row.identity = self.read_identity(selected, refresh=False)
                    if not self.identity_matches(row.identity):
                        self._set_state(ConnectionState.DEVICE_MISMATCH, "The visible device identity does not match the active case", row)
                    else:
                        self._set_state(ConnectionState.CONNECTED, "Device verified and ready", row)
                else:
                    self._set_state(ConnectionState.UNRESPONSIVE, "The selected device did not answer a bounded ADB health check", row)
            elif self.state not in (ConnectionState.CONNECTED, ConnectionState.DEVICE_MISMATCH):
                self._set_state(ConnectionState.CONNECTED, "Device is visible", row)
            return list(found.values())

        online = [d for d in found.values() if d.adb_state == "device"]
        unauthorized = [d for d in found.values() if d.adb_state == "unauthorized"]
        if unauthorized and not online:
            self._set_state(ConnectionState.AUTHORIZATION_REQUIRED, "Approve the Android USB debugging authorization prompt", unauthorized[0])
        elif len(online) == 1:
            self._set_state(ConnectionState.NO_DEVICE, "One device is available; select it to connect", online[0])
        elif len(online) > 1:
            self._set_state(ConnectionState.NO_DEVICE, "Multiple devices are available; explicit selection is required")
        else:
            self._set_state(ConnectionState.NO_DEVICE, "No usable device is currently visible")
        return list(found.values())

    def connect(self, serial: Optional[str] = None, *, endpoint: Optional[str] = None) -> bool:
        """Connect to an explicit or unambiguous device and verify usability."""
        self._set_state(ConnectionState.CONNECTING, "Starting ADB and verifying device access")
        if not self.start_server():
            self._set_state(ConnectionState.CONNECTION_FAILED, self.last_error or "ADB server could not be started")
            return False
        if endpoint:
            try:
                result = self._run(["connect", endpoint], timeout=20)
            except Exception as exc:
                self._set_state(ConnectionState.CONNECTION_FAILED, f"Wireless connection failed: {exc}")
                return False
            text = ((result.stdout or "") + "\n" + (result.stderr or "")).lower()
            if result.returncode != 0 or "failed" in text or "cannot" in text:
                self._set_state(ConnectionState.CONNECTION_FAILED, (result.stdout or result.stderr or "adb connect failed").strip())
                return False
            serial = serial or endpoint
        rows = self.scan(verify_active=False)
        if serial:
            candidates = [d for d in rows if d.serial == serial]
        else:
            candidates = [d for d in rows if d.adb_state == "device"]
        if not candidates:
            state = ConnectionState.PAIRING_REQUIRED if endpoint else ConnectionState.NO_DEVICE
            detail = "Wireless endpoint is not connected; pair/connect may be required" if endpoint else "No authorized online device was found"
            self._set_state(state, detail)
            return False
        if len(candidates) > 1 and not serial:
            self._set_state(ConnectionState.CONNECTION_FAILED, "Multiple online devices found; select the intended device explicitly")
            return False
        device = candidates[0]
        if device.adb_state == "unauthorized":
            with self._lock:
                self.selected_serial = device.serial
            self._set_state(ConnectionState.AUTHORIZATION_REQUIRED, "Unlock the phone and approve the USB debugging prompt", device)
            return False
        if device.adb_state != "device":
            self._set_state(ConnectionState.UNRESPONSIVE, f"Device state is {device.adb_state}", device)
            return False
        if not self.verify_usable(device.serial):
            with self._lock:
                self.selected_serial = device.serial
            self._set_state(ConnectionState.UNRESPONSIVE, "ADB returned a device row but the device failed a shell round-trip", device)
            return False
        identity = self.read_identity(device.serial, refresh=True)
        device.identity = identity
        with self._lock:
            self.selected_serial = device.serial
            self.active_identity = identity
            self._reconnect_count = 0
            self._next_reconnect_at = 0.0
        self._remember_device(device)
        self._set_state(ConnectionState.CONNECTED, "Device verified and ready", device)
        return True

    def pair(self, endpoint: str, pairing_code: str) -> bool:
        """Run Android's standard wireless pairing flow with an operator-entered code."""
        if not endpoint or not pairing_code:
            self._set_state(ConnectionState.PAIRING_REQUIRED, "Pairing endpoint and code are both required")
            return False
        self._set_state(ConnectionState.PAIRING_REQUIRED, f"Pairing with {endpoint}; approve any prompt shown on the phone")
        try:
            result = self._run(["pair", endpoint], timeout=45, input_text=pairing_code.strip() + "\n")
        except Exception as exc:
            self._set_state(ConnectionState.CONNECTION_FAILED, f"Pairing command failed: {exc}")
            return False
        text = ((result.stdout or "") + "\n" + (result.stderr or "")).strip()
        if result.returncode == 0 and ("success" in text.lower() or "paired" in text.lower()):
            self._set_state(ConnectionState.PAIRING_REQUIRED, "Pairing succeeded; now connect to the wireless debugging endpoint")
            return True
        self._set_state(ConnectionState.PAIRING_REQUIRED, text or "Pairing failed; check the endpoint and code")
        return False

    def verify_usable(self, serial: str) -> bool:
        try:
            result = self._run(["-s", serial, "shell", f"echo {self.HEALTH_MARKER}"], timeout=8)
            self._last_health = time.monotonic()
        except Exception:
            return False
        return result.returncode == 0 and self.HEALTH_MARKER in (result.stdout or "")

    def read_identity(self, serial: str, *, refresh: bool = True) -> Dict[str, str]:
        with self._lock:
            if not refresh and self.active_identity and self.selected_serial == serial:
                return dict(self.active_identity)
        script = "; ".join(f"printf '%s=' '{key}'; getprop {key}" for key in self.IDENTITY_PROPS)
        try:
            result = self._run(["-s", serial, "shell", script], timeout=15)
        except Exception:
            return {}
        if result.returncode != 0:
            return {}
        identity: Dict[str, str] = {}
        for line in (result.stdout or "").splitlines():
            if "=" in line:
                key, value = line.split("=", 1)
                identity[key.strip()] = value.strip()
        identity["adb_serial"] = serial
        return identity

    def identity_matches(self, identity: Dict[str, str]) -> bool:
        """Compare stable identity fields without requiring all fields to exist."""
        with self._lock:
            baseline = dict(self.active_identity)
        if not baseline or not identity:
            return True
        for key in ("ro.build.fingerprint", "ro.serialno", "ro.product.model"):
            old = baseline.get(key, "")
            new = identity.get(key, "")
            if old and new and old != new:
                return False
        return True

    def validate_active_device(self, serial: str) -> bool:
        """Ensure an operation remains bound to the intended physical device."""
        with self._lock:
            selected = self.selected_serial
        if not selected or serial != selected:
            self._set_state(ConnectionState.DEVICE_MISMATCH, "Operation device does not match the selected device")
            return False
        if not self.verify_usable(serial):
            self._set_state(ConnectionState.UNRESPONSIVE, "Active device failed a bounded health check")
            return False
        identity = self.read_identity(serial, refresh=True)
        if not self.identity_matches(identity):
            self._set_state(ConnectionState.DEVICE_MISMATCH, "Device identity changed during operation")
            return False
        return True

    def disconnect(self) -> None:
        with self._lock:
            serial = self.selected_serial
            self.selected_serial = None
            self.active_identity = {}
        if serial and ":" in serial:
            try:
                self._run(["disconnect", serial], timeout=10)
            except Exception:
                pass
        self._set_state(ConnectionState.DISCONNECTED, "Disconnected by operator")

    def _maybe_reconnect(self) -> None:
        with self._lock:
            serial = self.selected_serial
            now = time.monotonic()
            if not serial or self._reconnect_count >= self.reconnect_attempts or now < self._next_reconnect_at:
                if self._reconnect_count >= self.reconnect_attempts:
                    self._set_state(ConnectionState.CONNECTION_FAILED, "Automatic reconnection stopped after bounded retries; reconnect manually")
                return
            self._reconnect_count += 1
            self._next_reconnect_at = now + min(8.0, 1.5 * (2 ** self._reconnect_count))
        if ":" in serial:
            try:
                self._run(["connect", serial], timeout=12)
            except Exception:
                pass

    def start_monitoring(self) -> None:
        with self._lock:
            if self._monitor and self._monitor.is_alive():
                return
            self._stop.clear()
            self._monitor = threading.Thread(target=self._monitor_loop, name="rescue-connection-monitor", daemon=True)
            self._monitor.start()

    def stop_monitoring(self) -> None:
        self._stop.set()
        monitor = self._monitor
        if monitor and monitor.is_alive():
            monitor.join(timeout=2)

    def _monitor_loop(self) -> None:
        while not self._stop.is_set():
            try:
                self.scan(verify_active=True)
            except Exception as exc:
                self.last_error = str(exc)
                self._set_state(ConnectionState.UNRESPONSIVE, f"Connection monitor error: {exc}")
            self._stop.wait(self.poll_interval)

    def discover_mdns_services(self) -> List[str]:
        """Return raw non-secret `adb mdns services` rows where supported."""
        try:
            result = self._run(["mdns", "services"], timeout=10)
        except Exception:
            return []
        if result.returncode != 0:
            return []
        return [line.strip() for line in (result.stdout or "").splitlines() if line.strip() and not line.startswith("List of")]

    def redact_identifier(self, value: str) -> str:
        if len(value) <= 4:
            return "••••"
        return value[:2] + "••••" + value[-2:]

    def diagnostics(self) -> str:
        """Collect concise redacted diagnostics useful without exposing device identifiers."""
        sections = []
        for label, args in (
            ("adb version", ["version"]),
            ("adb devices", ["devices", "-l"]),
            ("adb mdns services", ["mdns", "services"]),
        ):
            try:
                result = self._run(args, timeout=10)
                text = (result.stdout or "") + (("\n" + result.stderr) if result.stderr else "")
            except Exception as exc:
                text = str(exc)
            for device in self.devices.values():
                text = text.replace(device.serial, self.redact_identifier(device.serial))
            sections.append(f"## {label}\n{text.strip()}")
        with self._lock:
            sections.append(f"## central state\nstate={self.state.value}\ndetail={self.detail}\nselected={self.redact_identifier(self.selected_serial or '') if self.selected_serial else 'none'}")
        return "\n\n".join(sections)

    def _load_known_devices(self) -> Dict[str, Dict[str, str]]:
        try:
            data = json.loads(self.config_path.read_text(encoding="utf-8"))
            return data.get("known_devices", {}) if isinstance(data, dict) else {}
        except Exception:
            return {}

    def _remember_device(self, device: DeviceInfo) -> None:
        identity = device.identity or self.active_identity
        # Prefer the hardware serial when Android exposes it: many devices of the
        # same model run an identical build fingerprint, so fingerprint-first
        # keys would overwrite one phone's repeat-connection metadata with another's.
        device_key = identity.get("ro.serialno") or identity.get("ro.build.fingerprint") or device.serial
        self.known_devices[device_key] = {
            "last_serial": device.serial,
            "model": identity.get("ro.product.model", device.model),
            "connection_kind": device.connection_kind,
            "last_seen": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        }
        try:
            self.config_path.parent.mkdir(parents=True, exist_ok=True)
            payload = {"known_devices": self.known_devices}
            tmp = self.config_path.with_suffix(".tmp")
            tmp.write_text(json.dumps(payload, indent=2), encoding="utf-8")
            os.replace(tmp, self.config_path)
        except Exception:
            pass

    @staticmethod
    def first_time_guidance() -> List[str]:
        return [
            "Install Android platform-tools so the `adb` command is available.",
            "On the phone, enable Developer options and USB debugging.",
            "Connect by USB, unlock the phone, and approve the authorization prompt for this Mac.",
            "For wireless debugging, keep phone and Mac on the same local network, open Android Wireless debugging, pair once with the displayed pairing endpoint/code, then connect to the separate connection endpoint.",
            "If several devices are visible, choose the intended device explicitly; Android Rescue never switches active work to another device silently.",
        ]
