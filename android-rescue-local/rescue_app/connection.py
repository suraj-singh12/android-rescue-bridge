"""Centralized Android device connection management.

The GUI and compatibility services must use this module instead of inventing
independent connection state.  It deliberately uses ordinary ADB commands only:
there is no authorization bypass, hidden access or internet-facing exposure.
"""
from __future__ import annotations

import ipaddress
import json
import os
import re
import subprocess
import sys
import threading
import time
from contextlib import contextmanager
from dataclasses import dataclass, field
from enum import Enum
from pathlib import Path
from types import MappingProxyType
from typing import Callable, Dict, List, Mapping, Optional, Sequence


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
    IDENTITY_UNVERIFIED = "identity_unverified"
    AMBIGUOUS = "ambiguous"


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
    retired_generation: Optional[int] = None


@dataclass(frozen=True)
class ConnectionBinding:
    serial: str
    transport_id: str
    generation: int
    identity: Mapping[str, str]


class StaleConnection(ValueError):
    pass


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


def wireless_endpoint(value: str, *, pairing=False) -> str:
    purpose = "pairing dialog" if pairing else "main Wireless debugging screen"
    endpoint = value.strip()
    match = re.fullmatch(r"(\[[A-Za-z0-9_.:%-]+\]|[A-Za-z0-9.-]+):([0-9]{1,5})", endpoint)
    if match and 1 <= int(match[2]) <= 65535:
        host = match[1].strip("[]")
        if re.fullmatch(r"(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+local", host, re.I):
            return endpoint
        try:
            address = ipaddress.ip_address(host)
            if (address.is_private and not (address.is_unspecified or address.is_loopback or address.is_multicast)
                    and (address.version == 6) == match[1].startswith("[")):
                return endpoint
        except ValueError:
            pass
    raise ValueError(f"Enter the local address and port shown in Android’s {purpose}, such as 192.168.1.10:37123")


def wireless_guidance(detail: str, *, pairing=False) -> str:
    text = detail.casefold()
    purpose = "pairing dialog" if pairing else "main Wireless debugging screen"
    if "not found" in text and ("adb" in text or "no such file" in text):
        return "ADB is unavailable. Install or update Android platform-tools, then try again."
    if pairing and any(hint in text for hint in ("protocol fault", "read status", "wrong code", "incorrect", "expired", "authentication", "password")):
        return "ADB could not complete the pairing handshake. Open a fresh pairing dialog on the phone and use its new address, port and code. Update Android platform-tools if it repeats."
    if "timeout" in text or "timed out" in text:
        return f"ADB did not respond in time. Keep Wireless debugging open and retry with the address and port from the {purpose}."
    if "permission denied" in text or "operation not permitted" in text:
        base = "ADB reported a network permission error. Check that the Mac and phone can reach each other on the same network."
        if sys.platform == "darwin":
            return base + " Check System Settings → Privacy & Security → Local Network for the app or terminal that launched ADB."
        return base
    if any(hint in text for hint in ("refused", "unreachable", "no route", "cannot", "failed", "unable")):
        return f"ADB could not reach the phone. Check the local network and the address and port in the {purpose}."
    if pairing:
        return "ADB did not confirm pairing. Open a fresh pairing dialog and use its current address, port and six-digit code."
    return "ADB did not confirm the Wi-Fi connection. Enter the connection address and port from the main Wireless debugging screen."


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
        kind = "wireless" if re.search(r":\d+$", serial) or serial.startswith("adb-") else "usb"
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
        self.wireless_detail = ""
        self._related = {}
        self._lock = threading.RLock()
        self._probe_lock = threading.Lock()
        self._epoch = 0
        self._generation = 0
        self._binding: Optional[ConnectionBinding] = None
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

    def _publish(
        self, epoch: int, state: ConnectionState, detail: str, *,
        device: Optional[DeviceInfo] = None,
        rows: Optional[Dict[str, DeviceInfo]] = None,
    ) -> bool:
        """Publish one coherent snapshot, unless the operator changed targets."""
        with self._lock:
            if epoch != self._epoch:
                return False
            if rows is not None:
                self.devices = rows
            retired = None
            changed = state != self.state or detail != self.detail
            if state == ConnectionState.CONNECTED:
                assert device is not None
                if self._binding is None:
                    self._generation += 1
                    self._binding = ConnectionBinding(
                        device.serial, device.transport_id, self._generation,
                        MappingProxyType(dict(device.identity)),
                    )
                    self.active_identity = dict(device.identity)
                    changed = True
                self._last_health = time.monotonic()
                self._reconnect_count = 0
                self._next_reconnect_at = 0
            elif self._binding is not None:
                retired = self._binding.generation
                self._binding = None
                self._generation += 1
            self.state, self.detail = state, detail
            event = ConnectionEvent(state=state, detail=detail, serial=self.selected_serial,
                                    device=device, retired_generation=retired)
        if changed or retired is not None:
            self._emit(event)
        return True

    def snapshot(self) -> dict:
        with self._lock:
            active = self.active_identity
            return {
                "state": self.state.value,
                "detail": self.detail,
                "devices": [dict(vars(row), identity=dict(row.identity),
                                 related=bool(self._binding and (row.serial == self._binding.serial or
                                              self._related.get((row.serial, row.transport_id), (0, False))[1])))
                            for row in self.devices.values()],
                "wireless_detail": self.wireless_detail,
                "selected_serial": self.selected_serial,
                "connection_generation": self._generation,
                "device_label": active.get("ro.product.model") or self.selected_serial,
            }

    @contextmanager
    def verified(self, generation: Optional[int] = None):
        """Guard a short admission or PTY I/O action; never run a probe here."""
        with self._lock:
            binding = self._binding
            if binding is None or (generation is not None and generation != binding.generation):
                raise StaleConnection("No matching verified connection; reconnect or select the intended device")
            yield binding

    def start_server(self) -> bool:
        if self._server_started:
            return True
        try:
            result = self._run(["start-server"], timeout=20)
            self._server_started = result.returncode == 0
            if not self._server_started:
                self.last_error = (result.stderr or result.stdout or "adb start-server failed").strip()
        except (OSError, subprocess.SubprocessError) as exc:
            self.last_error = str(exc)
        return self._server_started

    def _discover(self) -> Dict[str, DeviceInfo]:
        result = self._run(["devices", "-l"], timeout=8)
        if result.returncode:
            raise RuntimeError((result.stderr or result.stdout or "adb devices failed").strip())
        return {device.serial: device for device in parse_devices(result.stdout or "")}

    def scan(self, *, verify_active: bool = True) -> List[DeviceInfo]:
        """Monitor and manual refresh use the same serialized probe path."""
        with self._probe_lock:
            with self._lock:
                epoch = self._epoch
            try:
                rows = self._discover()
            except (OSError, subprocess.SubprocessError, RuntimeError) as exc:
                self._publish(epoch, ConnectionState.CONNECTION_FAILED, f"ADB discovery failed: {exc}", rows={})
                return []
            self._apply_discovery(epoch, rows, force=verify_active)
            self._group_transports(epoch, rows)
            return list(rows.values())

    def _apply_discovery(self, epoch, rows, *, force=False):
        with self._lock:
            if epoch != self._epoch:
                return False
            target = self.selected_serial
            binding = self._binding
            baseline = self.active_identity
            state = self.state
            health_due = time.monotonic() - self._last_health >= self.health_interval

        if not target:
            online = [row for row in rows.values() if row.adb_state == "device"]
            if len(online) > 1:
                status, detail = ConnectionState.AMBIGUOUS, "Multiple devices are available; choose the intended device"
            elif state == ConnectionState.DISCONNECTED:
                status, detail = state, "Disconnected by operator; choose a device to reconnect"
            elif state == ConnectionState.PAIRING_REQUIRED:
                with self._lock:
                    detail = self.detail
                status = state
            elif not online and any(row.adb_state == "unauthorized" for row in rows.values()):
                status, detail = ConnectionState.AUTHORIZATION_REQUIRED, "Approve Android USB debugging on the phone"
            else:
                status = ConnectionState.NO_DEVICE
                detail = "Choose the intended device" if online else "No usable Android device is visible"
            self._publish(epoch, status, detail, rows=rows)
            return False

        device = rows.get(target)
        if device is None:
            if self._publish(epoch, ConnectionState.RECONNECTING, "Waiting for the selected device to return", rows=rows):
                self._maybe_reconnect(epoch, target)
            return False
        if device.adb_state != "device":
            unauthorized = device.adb_state == "unauthorized"
            status = ConnectionState.AUTHORIZATION_REQUIRED if unauthorized else ConnectionState.UNRESPONSIVE
            detail = "Unlock the phone and approve USB debugging" if unauthorized else f"Device ADB state is {device.adb_state}"
            self._publish(epoch, status, detail, device=device, rows=rows)
            return False
        if not device.transport_id.isdecimal() or not device.transport_id.isascii():
            self._publish(epoch, ConnectionState.UNRESPONSIVE, "ADB did not provide a usable transport ID", rows=rows)
            return False

        if binding and device.transport_id == binding.transport_id and not (force or health_due):
            # Refresh discovery metadata without turning row visibility into readiness.
            with self._lock:
                if epoch == self._epoch:
                    device.identity = dict(binding.identity)
                    self.devices = rows
                    return True
            return False
        if not binding or device.transport_id != binding.transport_id:
            if not self._publish(epoch, ConnectionState.CONNECTING, "Checking selected device and identity", device=device, rows=rows):
                return False

        identity = self._probe_identity(device.transport_id)
        if identity is None:
            self._publish(epoch, ConnectionState.UNRESPONSIVE, "The selected transport did not answer a bounded shell check", device=device, rows=rows)
            return False
        if not self._sufficient_identity(identity):
            self._publish(epoch, ConnectionState.IDENTITY_UNVERIFIED, "Android did not supply the identity required to verify this device", device=device, rows=rows)
            return False
        if baseline and any(baseline[key] != identity[key] for key in self.MATCH_PROPS):
            self._publish(epoch, ConnectionState.DEVICE_MISMATCH, "The selected endpoint now identifies a different device or build", device=device, rows=rows)
            return False
        device.identity = identity
        if not self._publish(epoch, ConnectionState.CONNECTED, "Device verified and ready", device=device, rows=rows):
            return False
        if not binding or device.transport_id != binding.transport_id:
            self._remember_device(device)
        return True

    def _new_intent(self, state, detail, *, target=None):
        with self._lock:
            self._epoch += 1
            epoch = self._epoch
            previous = self.selected_serial
            self.selected_serial = target
            self.active_identity = {}
            self._related.clear()
            self._reconnect_count = 0
            self._next_reconnect_at = 0
            retired = self._binding.generation if self._binding else None
            if retired is not None:
                self._binding = None
                self._generation += 1
            self.state, self.detail = state, detail
        self._emit(ConnectionEvent(state=state, detail=detail, serial=target, retired_generation=retired))
        return epoch, previous

    def connect(self, serial: Optional[str] = None, *, endpoint: Optional[str] = None) -> bool:
        """Explicit selection may establish a new identity; polling never does."""
        if endpoint is not None:
            endpoint = wireless_endpoint(endpoint)
            if serial and serial != endpoint:
                raise ValueError("Choose a listed transport or enter a connection endpoint")
            with self._probe_lock:
                with self._lock:
                    intent = self._epoch
                try:
                    if not self.start_server():
                        raise RuntimeError(self.last_error)
                    result = self._run(["connect", endpoint], timeout=12)
                    detail = ((result.stdout or "") + "\n" + (result.stderr or "")).strip()
                    if result.returncode or not re.search(r"(?im)^(?:already )?connected(?: to |$)", detail):
                        raise RuntimeError(detail)
                except (OSError, subprocess.SubprocessError, RuntimeError) as exc:
                    self.wireless_detail = wireless_guidance(str(exc))
                    return False
                with self._lock:
                    if self._epoch != intent:
                        return False
            serial = endpoint
        epoch, _ = self._new_intent(ConnectionState.CONNECTING, "Starting ADB and verifying device access", target=serial)
        with self._probe_lock:
            with self._lock:
                if epoch != self._epoch:
                    return False
            try:
                if not self.start_server():
                    raise RuntimeError(self.last_error or "ADB server could not be started")
                rows = self._discover()
            except (OSError, subprocess.SubprocessError, RuntimeError):
                self._publish(epoch, ConnectionState.CONNECTION_FAILED, "ADB could not discover the phone. Check Android platform-tools and refresh.")
                return False
            if serial is None:
                candidates = [row.serial for row in rows.values() if row.adb_state == "device"]
                if len(candidates) != 1:
                    return self._apply_discovery(epoch, rows)
                with self._lock:
                    if epoch != self._epoch:
                        return False
                    self.selected_serial = candidates[0]
            verified = self._apply_discovery(epoch, rows, force=True)
            if endpoint:
                self.wireless_detail = ("Wi-Fi transport verified and ready" if verified else
                                        "ADB connected to the endpoint. Android still needs to verify the selected transport. " + self.detail)
            self._group_transports(epoch, rows)
            return verified

    def pair(self, endpoint: str, pairing_code: str) -> bool:
        endpoint = wireless_endpoint(endpoint, pairing=True)
        code = pairing_code.strip()
        if not re.fullmatch(r"[0-9]{6}", code):
            raise ValueError("Enter the six-digit code currently displayed in Android’s pairing dialog")
        with self._probe_lock:
            try:
                if not self.start_server():
                    raise RuntimeError(self.last_error)
                result = self._run(["pair", endpoint], timeout=25, input_text=code + "\n")
                output = ((result.stdout or "") + "\n" + (result.stderr or "")).strip()
                success = not result.returncode and bool(re.match(r"(?im)^(?:enter pairing code:\s*)?successfully paired\b", output))
            except (OSError, subprocess.SubprocessError, RuntimeError) as exc:
                output, success = str(exc), False
            detail = ("Paired. Connect using the separate port on the main Wireless debugging screen."
                      if success else wireless_guidance(output, pairing=True))
            with self._lock:
                self.wireless_detail = detail
            return success

    def _group_transports(self, epoch, rows):
        """Probe a few other transport rows without selecting or binding any of them."""
        with self._lock:
            binding = self._binding
            if epoch != self._epoch or not binding or binding.serial not in rows:
                return
            kind = rows[binding.serial].connection_kind
            now = time.monotonic()
            previous = self._related
            self._related = {}
            candidates = [(row.serial, row.transport_id) for row in rows.values()
                          if row.adb_state == "device" and row.connection_kind != kind
                          and row.transport_id.isascii() and row.transport_id.isdecimal()][:4]
        observed = {}
        for key in candidates:
            checked, matched = previous.get(key, (0, False))
            if now - checked >= self.health_interval or not checked:
                identity = self._probe_identity(key[1])
                checked = now
                matched = bool(identity and all(identity.get(prop) == binding.identity[prop] for prop in self.MATCH_PROPS))
            observed[key] = checked, matched
        with self._lock:
            if self._binding is binding:
                self._related = observed

    MATCH_PROPS = ("ro.serialno", "ro.build.fingerprint", "ro.product.model")

    @classmethod
    def _sufficient_identity(cls, identity):
        return all(identity.get(key, "").casefold() not in {"", "unknown", "null", "none", "n/a", "0"}
                   for key in cls.MATCH_PROPS)

    def _probe_identity(self, transport_id: str) -> Optional[Dict[str, str]]:
        script = "; ".join(f"printf '%s=' '{key}'; getprop {key}" for key in self.IDENTITY_PROPS)
        script += f"; printf '\\n%s\\n' '{self.HEALTH_MARKER}'"
        try:
            result = self._run(["-t", transport_id, "shell", script], timeout=8)
        except (OSError, subprocess.SubprocessError):
            return None
        lines = (result.stdout or "").splitlines()
        if result.returncode or self.HEALTH_MARKER not in lines:
            return None
        return {key: value.strip() for key, _sep, value in (line.partition("=") for line in lines)
                if key in self.IDENTITY_PROPS}

    def validate_active_device(self, serial: str) -> bool:
        try:
            with self.verified() as before:
                if before.serial != serial:
                    return False
            self.scan()
            with self.verified(before.generation):
                return True
        except StaleConnection:
            return False

    def disconnect(self) -> None:
        epoch, serial = self._new_intent(ConnectionState.DISCONNECTED, "Disconnected by operator")
        if serial and ":" in serial:
            with self._probe_lock:
                with self._lock:
                    if epoch != self._epoch:
                        return
                try:
                    self._run(["disconnect", serial], timeout=8)
                except (OSError, subprocess.SubprocessError):
                    pass

    def _maybe_reconnect(self, epoch: int, serial: str) -> None:
        # Continue passive discovery even after the bounded wireless attempts.
        if ":" not in serial:
            return
        with self._lock:
            now = time.monotonic()
            if epoch != self._epoch or self._reconnect_count >= self.reconnect_attempts or now < self._next_reconnect_at:
                return
            self._reconnect_count += 1
            self._next_reconnect_at = now + min(8.0, 1.5 * (2 ** self._reconnect_count))
        try:
            self._run(["connect", serial], timeout=8)
        except (OSError, subprocess.SubprocessError):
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
            self.scan(verify_active=False)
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

    def wireless_discovery(self):
        try:
            result = self._run(["mdns", "services"], timeout=6)
            if result.returncode:
                raise RuntimeError("ADB mDNS command failed")
        except (OSError, subprocess.SubprocessError, RuntimeError):
            return {"endpoints": [], "detail": "Discovery is unavailable. Enter the address and connection port manually."}
        endpoints = []
        for row in (result.stdout or "").splitlines():
            parts = row.split()
            if len(parts) < 3 or parts[-2].rstrip(".") != "_adb-tls-connect._tcp":
                continue
            try:
                endpoints.append(wireless_endpoint(parts[-1]))
            except ValueError:
                continue
        return {"endpoints": sorted(set(endpoints)), "detail": "" if endpoints else
                "No paired Wi-Fi transports were discovered. Enter the connection address and port manually."}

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
