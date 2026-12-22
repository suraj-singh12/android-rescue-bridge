"""Offline-capable local web operator application for Android Rescue Local.

The server binds only to loopback and uses a per-launch token. It is a local
operator console, not a network service or remote-access relay.
"""
from __future__ import annotations

import json
import os
import secrets
import shutil
import stat
import subprocess
import sys
import threading
import time
import traceback
import urllib.parse
import webbrowser
from contextlib import closing
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any, Dict, Optional

from . import APP_VERSION
from . import outbound
from .advanced import ACTIONS, AdvancedAPI, read_case_file
from .connection import ConnectionManager, StaleConnection
from .operations import ACTIVE_STATES, OperationManager, OperationState
from .terminal import SESSION_LIMIT, TerminalManager, TerminalState
from .storage import StorageService, literal_phone_path
from .transfer_api import TransferAPI
from .transfers import directory_identity, directory_path, open_dir
from .web_ui import INDEX_HTML

LOCAL_ROOT = Path(__file__).resolve().parents[1]
SETTINGS_PATH = Path.home() / "Library" / "Application Support" / "AndroidRescue" / "settings.json"


def load_json(path: Path, default: Dict[str, Any]) -> Dict[str, Any]:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except Exception:
        return dict(default)


def save_json(path: Path, data: Dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(data, indent=2), encoding="utf-8")
    os.replace(tmp, path)


CONNECTION_LOST = "Verified device connection lost or changed"


class RescueServer:
    def __init__(self) -> None:
        self.settings = load_json(SETTINGS_PATH, {"output_dir": "~/AndroidRescue", "max_workers": 3, "case_name": "", "active_case": ""})
        self.adb_path = shutil.which("adb") or "adb"
        self.conn = ConnectionManager(self.adb_path, callback=self._connection_changed)
        self.ops = OperationManager(max_workers=int(self.settings.get("max_workers", 3)),
                                    connection_guard=self.conn.verified)
        self.terms = TerminalManager(input_guard=self.conn.verified)
        self.lock = threading.Lock()
        self.scan_rows = []
        self.scan_status = "No scan has run."
        self.scan_stats = {}
        self.scan_operation = None
        self.scan_generation = None
        self.storage_error = ""
        self.transfers = TransferAPI(self, SETTINGS_PATH.parent / "transfers.sqlite3")
        self.advanced = AdvancedAPI(self, SETTINGS_PATH.parent / "advanced-results")
        orphaned = SETTINGS_PATH.parent / "transfer-requests"
        if orphaned.is_dir():
            cutoff = time.time() - 24 * 3600
            for stale in orphaned.glob("*.json"):
                try:
                    if stale.stat().st_mtime < cutoff:
                        stale.unlink()
                except OSError:
                    pass
        self.conn.start_monitoring()

    def _connection_changed(self, event):
        if event.retired_generation is not None:
            self.terms.disconnect_generation(event.retired_generation)
            self.transfers.cancel_catalog(event.retired_generation)
            self.transfers.cancel_scope(event.retired_generation, detail="Phone connection changed during the scan")
            self.ops.interrupt_generation(event.retired_generation, CONNECTION_LOST)

    def state(self, *, compact=False) -> Dict[str, Any]:
        if compact:
            return {
                **self.conn.snapshot(),
                "settings": self.settings,
                "finder": sys.platform == "darwin",
                "operations": [{"id": op.id, "state": op.state.value, "connection_generation": op.connection_generation}
                               for op in self.ops.list() if op.kind == "reviewed-transfer"],
            }
        return {
            **self.conn.snapshot(),
            "guidance": self.conn.first_time_guidance(),
            "active_case": self.settings.get("active_case", ""),
            "settings": self.settings,
            "operations": self.activity(),
            "cases": self.cases(),
        }

    def activity(self, op_id=None):
        rows = []
        for op in self.ops.list():
            if op_id and op.id != op_id:
                continue
            row = op.public_dict()
            scope = op.progress.get("advanced_scope") or {}
            row["description"] = ACTIONS.get(op.kind, op.description)
            row["scope"] = scope.get("labels", [])
            row["device"] = scope.get("device", {}).get("Model") or op.device_serial
            row["reviewed"] = bool(scope)
            row["phone"] = scope.get("phone")
            row["destination"] = op.case_path[5:] if op.case_path.startswith("case:") else ""
            if scope:
                row["result"] = self.advanced.results(op)
                if op.kind in outbound.TITLES:
                    row["attempt"] = scope.get("attempt", 1)
                    if op.state not in ACTIVE_STATES:
                        items = outbound.settle(row["result"]).get("items", [])
                        row["result"]["confirmed"] = sum(item["status"] == "completed" for item in items)
                        # The server can stop the worker for a lost phone before the worker records the cause itself.
                        if op.state.value == "interrupted" and op.error == CONNECTION_LOST:
                            row["result"].setdefault("reason", "connection-lost")
                        left = sum(item["status"] != "completed" and not item.get("carried") for item in items)
                        superseded = any((other.progress.get("advanced_scope") or {}).get("previous") == op.id
                                         for other in self.ops.list())
                        if op.state.value in outbound.RETRYABLE and (left or not items) and not superseded:
                            try:
                                with self.conn.verified() as binding:
                                    same = all(binding.identity[k] == v for k, v in scope["identity"].items())
                                    row["retry_generation"] = binding.generation
                                    # After a verified loss, only a fresh verification of the same phone counts.
                                    if row["result"].get("reason") == "connection-lost":
                                        same = same and binding.generation != op.connection_generation
                            except ValueError:
                                same = False
                            row["retry"] = "ready" if same else "reconnect"
                    row["result"]["item_count"] = len(row["result"].get("items", []))
                if not op_id:
                    row["result"] = {key: row["result"][key] for key in
                                     ("artifact_count", "detail", "destination_identity", "completed_categories", "total_categories",
                                      "confirmed", "item_count", "reason") if key in row["result"]}
            if op.kind == "reviewed-transfer" and op.progress.get("transfer_id"):
                row["transfer"] = op.progress["transfer_id"]
            row["progress"] = {key: value for key, value in row["progress"].items()
                               if key not in {"command", "advanced_scope", "advanced_result", "env_overlay"}}
            if not op_id:
                row.pop("output_tail", None)
            rows.append(row)
        return rows

    def case_metadata(self, case):
        metadata = read_case_file(case, "metadata/acquisition.json", 2 * 1024 * 1024)
        value = json.loads(metadata)
        if not isinstance(value, dict):
            raise ValueError("Invalid acquisition metadata")
        return value

    def case_reports(self, case):
        try:
            with open_dir(case / "reports") as fd:
                return sorted(name for name in os.listdir(fd) if not name.startswith(".")
                              and Path(name).suffix in {".json", ".csv", ".txt", ".md"}
                              and stat.S_ISREG(os.stat(name, dir_fd=fd, follow_symlinks=False).st_mode))
        except FileNotFoundError:
            return []

    def registered_activity_paths(self):
        return {Path(op.case_path[5:]) for op in self.ops.list() if op.case_path.startswith("case:")}

    def cases(self):
        root = directory_path(str(self.settings.get("output_dir") or "~/AndroidRescue"))
        paths = self.registered_activity_paths() | set(root.glob("*/metadata/acquisition.json"))
        paths = {path.parent.parent if path.name == "acquisition.json" else path for path in paths}
        if self.settings.get("active_case"):
            paths.add(directory_path(self.settings["active_case"]))
        rows = []
        for case in paths:
            try:
                data = self.case_metadata(case)
                ident = data.get("device_identity") or {}
                rows.append({
                    "path": str(case), "device": ident.get("model") or data.get("device", ""),
                    "status": data.get("status", "unknown"), "failures": data.get("failure_count", 0),
                    "pending": data.get("pending_count", 0), "operation": data.get("operation", ""),
                    "completed": data.get("completed", data.get("last_run_started", "")),
                    "source_verification": data.get("source_verification") or {},
                    "reports": self.case_reports(case),
                })
            except (OSError, ValueError):
                continue
        return sorted(rows, key=lambda row: (row["completed"], row["path"]), reverse=True)[:50]

    def update_settings(self, data):
        allowed = {"output_dir", "case_name", "max_workers", "active_case"}
        if set(data) - allowed:
            raise ValueError("Unknown workspace setting")
        with self.transfers.lock:
            previous = self.transfers.settings_key()
            candidate = {**self.settings, **data}
            output = directory_path(candidate["output_dir"])
            workers = candidate["max_workers"]
            name = candidate.get("case_name", "")
            active = candidate.get("active_case", "")
            if type(workers) is not int or not 1 <= workers <= 12:
                raise ValueError("Choose a worker limit from 1 to 12")
            if not isinstance(name, str) or len(name) > 100 or any(c in name for c in "/\x00\r\n"):
                raise ValueError("Use a case name of up to 100 characters without path separators")
            if active:
                case = directory_path(active)
                self.case_metadata(case)
                candidate["active_case"] = str(case)
            elif active != "":
                raise ValueError("Choose an existing case or leave the case field empty")
            directory_identity(output, create=True)
            candidate["output_dir"] = str(output)
            save_json(SETTINGS_PATH, candidate)
            self.settings = candidate
            if previous != self.transfers.settings_key():
                self.transfers.cancel_scope(detail="Destination changed during the scan")

    @staticmethod
    def finder(path, reveal=False):
        if sys.platform != "darwin" or not Path("/usr/bin/open").is_file():
            raise ValueError("Finder is available when Android Rescue Local runs on macOS")
        args = ["/usr/bin/open", *(["-R"] if reveal else []), str(path)]
        result = subprocess.run(args, capture_output=True, timeout=10)
        if result.returncode:
            raise ValueError("macOS could not reveal the saved item in Finder")

    def storage(self, binding=None) -> StorageService:
        if binding is not None:
            return StorageService(binding.serial, self.adb_path, transport_id=binding.transport_id)
        with self.conn.verified() as binding:
            return StorageService(binding.serial, self.adb_path, transport_id=binding.transport_id)

    @staticmethod
    def worker_environment(binding):
        return {
            "PYTHONPATH": str(LOCAL_ROOT),
            "ANDROID_RESCUE_EXPECTED_FINGERPRINT": binding.identity["ro.build.fingerprint"],
            "ANDROID_RESCUE_EXPECTED_SERIALNO": binding.identity["ro.serialno"],
            "ANDROID_RESCUE_EXPECTED_MODEL": binding.identity["ro.product.model"],
            "ANDROID_RESCUE_EXPECTED_TRANSPORT_ID": binding.transport_id,
        }

    def start_scan(self, remote: str):
        with self.conn.verified() as binding:
            return self._start_scan(binding, remote)

    def _start_scan(self, binding, remote: str, query=None):
        remote = literal_phone_path(remote)
        if query is not None and (not isinstance(query, str) or not query.strip() or len(query) > 512):
            raise ValueError("Use a file name filter up to 512 characters")
        if self.scan_operation and self.scan_operation.state in {OperationState.QUEUED, OperationState.RUNNING, OperationState.PREPARING}:
            raise ValueError("A scan is already active")
        self.scan_rows = []
        self.scan_stats = {}
        self.scan_status = "Starting scan…"
        self.scan_generation = binding.generation

        def target(op, cancel_event, operation_progress):
            self.conn.scan()
            with self.conn.verified(binding.generation):
                if cancel_event.is_set():
                    return
            service = self.storage(binding)
            service.adb.cancel_event = cancel_event
            matched, stored_bytes = 0, 0
            folded = query.casefold() if query is not None else None
            last_update = 0.0

            def progress(message, payload):
                nonlocal matched, stored_bytes, last_update
                batch = payload.get("batch") or []
                if batch:
                    with self.lock:
                        for row in batch:
                            if folded is not None and folded not in row.rsplit("/", 1)[-1].casefold():
                                continue
                            matched += 1
                            if (folded is None and len(self.scan_rows) >= 10000) or stored_bytes >= 32 * 1024 * 1024:
                                continue
                            self.scan_rows.append(row)
                            stored_bytes += len(os.fsencode(row)) + 128
                count = int(payload.get("files") or 0)
                now = time.monotonic()
                self.scan_stats = {"files": count, "matches": matched}
                if now - last_update >= 0.25:
                    operation_progress(message, {"files": count})
                    self.scan_status = f"{message}: {count} files"
                    last_update = now

            try:
                canonical = service.adb.canonical_path(remote, strict=True)
                roots = service.readable_roots()
                if not canonical or not any(canonical == r["remote"] or canonical.startswith(r["remote"].rstrip("/") + "/") for r in roots):
                    raise ValueError("Scan path is outside the phone's readable shared storage")
                result = service.scan_files(canonical, cancel=cancel_event, progress=progress)
                complete = bool(result.get("complete"))
                count = int(result.get("files") or 0)
                self.scan_stats = {**result, "matches": matched}
                self.scan_status = ("Complete: " if complete else "Partial or interrupted: ") + f"{count} files"
                errors = result.get("errors") or []
                if errors and not complete:
                    raise RuntimeError(str(errors[-1]))
            finally:
                service.close()

        op = self.ops.submit_callable("storage-scan", binding.serial, "Scan " + remote, target,
                                      connection_generation=binding.generation)
        self.scan_operation = op
        return {"id": op.id}

    def cancel_scan(self, operation=None):
        if self.scan_operation and (operation is None or self.scan_operation.id == operation):
            self.ops.cancel(self.scan_operation.id)

    def terminal_payload(self, *, transcript=True):
        return {"sessions": [session.snapshot(transcript=transcript) for session in self.terms.list()]}

    def diagnostics(self) -> str:
        lines = [
            "Android Rescue Local diagnostics",
            f"time: {time.strftime('%Y-%m-%d %H:%M:%S')}",
            f"python: {sys.version.split()[0]}",
            f"adb: {self.adb_path}",
            f"connection: {self.conn.state.value} — {self.conn.detail}",
            "",
            json.dumps(self.conn.diagnostics(), indent=2),
            "",
            "Activity:",
        ]
        for op in self.ops.list():
            lines.append(f"- {ACTIONS.get(op.kind, op.description)} ({op.state.value}): {op.error or op.description}")
        detail = "\n".join(lines).lower()
        guidance = []
        if "unauthorized" in detail:
            guidance.append("The phone is visible but not authorized: unlock it and accept the USB debugging prompt for this Mac.")
        if "offline" in detail:
            guidance.append("The ADB transport went offline: reconnect the cable or wireless endpoint, then use Scan devices.")
        if "no devices" in detail or "no verified" in detail:
            guidance.append("No verified device is available: connect USB or pair wireless debugging, then confirm authorization.")
        if "permission" in detail or "inaccessible" in detail:
            guidance.append("Some Android data is permission-protected; ordinary authorized ADB cannot bypass that restriction.")
        if "not installed" in detail:
            guidance.append("An optional helper is missing; install it only if that feature is needed.")
        if guidance:
            lines.extend(["", "Operator guidance:"] + ["- " + x for x in guidance])
        return "\n".join(lines)

    def export_diagnostics(self):
        snapshot = self.conn.snapshot()
        lines = ["Android Rescue Local diagnostics", f"Python {sys.version.split()[0]}",
                 f"Connection {snapshot['state']}", f"ADB available: {bool(shutil.which('adb'))}",
                 f"Screen control available: {bool(shutil.which('scrcpy'))}"]
        for row in snapshot["devices"]:
            lines.append(f"{row['connection_kind']} transport: {row['adb_state']}")
        for op in self.ops.list():
            lines.append(f"{ACTIONS.get(op.kind, 'File operation')}: {op.state.value}")
        return self.redact_diagnostics("\n".join(lines))

    @staticmethod
    def redact_diagnostics(text: str) -> str:
        import re
        text = re.sub(r"\[[0-9A-Fa-f:]+\](?::\d+)?", "[endpoint-redacted]", text)
        text = re.sub(r"\b(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?\b", "[endpoint-redacted]", text)
        text = re.sub(r"\b(?=[A-Za-z0-9._-]*[A-Za-z.])[A-Za-z0-9._-]+:\d{2,5}\b", "[endpoint-redacted]", text)
        text = re.sub(r"(?i)\b(?=[A-Za-z0-9_-]*\d)(?=[A-Za-z0-9_-]*[A-Za-z])[A-Za-z0-9_-]{8,}\b", "[identifier-redacted]", text)
        return text


    def shutdown(self):
        self.conn.stop_monitoring()
        self.conn.disconnect()
        self.terms.shutdown()
        self.ops.shutdown()
        self.transfers.close()

    def registered_case(self, path):
        base = directory_path(str(self.settings.get("output_dir") or "~/AndroidRescue"))
        active = str(self.settings.get("active_case") or "")
        if path.parent != base and path not in self.registered_activity_paths() and (not active or directory_path(active) != path):
            raise ValueError("Select a registered case from Rescue History")
        self.case_metadata(path)
        return path


class Handler(BaseHTTPRequestHandler):
    server_version = f"AndroidRescueLocal/{APP_VERSION}"

    @property
    def app(self) -> RescueServer:
        return self.server.app  # type: ignore[attr-defined]

    def log_message(self, fmt, *args):
        return

    def authorized(self) -> bool:
        host = (self.headers.get("Host") or "").lower()
        host_name = host.rsplit(":", 1)[0].strip("[]") if ":" in host else host
        if host_name not in {"127.0.0.1", "localhost", "::1"}:
            return False
        origin = self.headers.get("Origin") or ""
        if origin:
            if origin.lower() != "http://" + host:
                return False
        if self.headers.get("X-Rescue-Token") == self.server.token:  # type: ignore[attr-defined]
            return True
        qs = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
        return qs.get("token", [""])[0] == self.server.token  # type: ignore[attr-defined]

    def send(self, data: bytes, status=200, ctype="text/plain; charset=utf-8", headers=()):
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        for name, value in headers:
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def json(self, obj, status=200):
        self.send(json.dumps(obj).encode(), status, "application/json; charset=utf-8")

    def error(self, exc: Exception):
        self.json({"error": str(exc)}, 400)

    def body(self, limit=2 * 1024 * 1024) -> Dict[str, Any]:
        length = int(self.headers.get("Content-Length") or 0)
        if not length:
            return {}
        if length < 0 or length > limit:
            raise ValueError("Request is outside the local workspace size limit")
        data = json.loads(self.rfile.read(length).decode("utf-8"))
        if not isinstance(data, dict):
            raise ValueError("Expected a JSON object")
        return data

    def do_GET(self):
        try:
            if not self.authorized():
                self.send(b"Forbidden", 403)
                return
            path = urllib.parse.urlsplit(self.path).path
            qs = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
            if path in ("/", "/index.html"):
                nonce = secrets.token_urlsafe(24)
                html = INDEX_HTML.replace("__RESCUE_NONCE__", nonce)
                html = html.replace("__RESCUE_TOKEN__", json.dumps(self.server.token), 1)  # type: ignore[attr-defined]
                policy = (f"default-src 'none'; script-src 'nonce-{nonce}'; style-src 'unsafe-inline'; "
                          "connect-src 'self'; img-src data: blob:; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
                self.send(html.encode(), ctype="text/html; charset=utf-8",
                          headers=(("Content-Security-Policy", policy), ("Referrer-Policy", "no-referrer")))
            elif path == "/api/state":
                self.json(self.app.state(compact=qs.get("compact") == ["1"]))
            elif path == "/api/operations":
                self.json({"operations": self.app.activity(qs.get("id", [None])[0])})
            elif path == "/api/cases":
                self.json({"cases": self.app.cases()})
            elif path == "/api/case/report":
                app = self.app
                case = app.registered_case(directory_path(qs.get("case", [None])[0]))
                report = qs.get("report", [""])[0]
                if report not in app.case_reports(case):
                    raise ValueError("Choose a report from the selected case")
                content = read_case_file(case, "reports/" + report, 256 * 1024 + 1)
                truncated = len(content) > 256 * 1024
                self.json({"report": report, "content": content[:256 * 1024].decode("utf-8", errors="replace"),
                           "truncated": truncated})
            elif path == "/api/wireless/discovery":
                self.json(self.app.conn.wireless_discovery())
            elif path == "/api/storage/folder":
                generation = int(qs.get("generation", [""])[0])
                with self.app.conn.verified(generation) as binding:
                    service = self.app.storage(binding)
                try:
                    payload = service.workspace_folder(qs.get("path", [""])[0])
                finally:
                    service.close()
                with self.app.conn.verified(generation):
                    pass
                self.json(payload)
            elif path == "/api/storage/roots":
                with closing(self.app.storage()) as service:
                    roots = [r.get("remote") or r.get("path") for r in service.roots()]
                self.json({"roots": roots})
            elif path == "/api/storage/list":
                import posixpath
                requested = posixpath.normpath(qs.get("path", ["/sdcard"])[0])
                if not requested.startswith("/"):
                    raise ValueError("Storage path must be absolute")
                with closing(self.app.storage()) as service:
                    entries = service.list_directory(requested)
                partial = any(e.error for e in entries)
                self.json({"entries": [e.__dict__ for e in entries], "partial": partial})
            elif path == "/api/scan/results":
                with self.app.lock:
                    paged = "offset" in qs
                    offset = int(qs.get("offset", ["0"])[0])
                    if offset < 0:
                        raise ValueError("Invalid search page")
                    listed = len(self.app.scan_rows)
                    rows = self.app.scan_rows[offset:offset + 100] if paged else list(self.app.scan_rows)
                    op = self.app.scan_operation
                self.json({"rows": rows, "status": self.app.scan_status, "stats": self.app.scan_stats,
                           "generation": self.app.scan_generation, "listed": listed,
                           "operation": op.id if op else None, "running": bool(op and op.state in ACTIVE_STATES)})
            elif path == "/api/scan/export":
                generation = int(qs.get("generation", ["-1"])[0])
                with self.app.lock, self.app.conn.verified(generation):
                    op = self.app.scan_operation
                    if not op or op.id != qs.get("id", [""])[0] or self.app.scan_generation != generation:
                        raise StaleConnection("Search has changed. Open the current results")
                    rows = list(self.app.scan_rows)
                self.send("\n".join(rows).encode("utf-8", "backslashreplace"))
            elif path == "/api/terminal/list":
                self.json(self.app.terminal_payload(transcript=qs.get("summary") != ["1"]))
            elif path == "/api/terminal/transcript":
                session = self.app.terms.sessions.get(qs.get("id", [""])[0])
                if session is None or str(session.generation) != qs.get("generation", [""])[0]:
                    raise StaleConnection("Phone Shell transcript does not match its session generation")
                self.json(session.snapshot())
            elif path == "/api/transfers":
                self.app.transfers.sync()
                job = qs.get("id", [""])[0]
                compact = qs.get("compact") == ["1"]
                section = qs.get("section", [""])[0]
                if job and section:
                    attempt = int(qs.get("attempt", ["0"])[0]) if section == "attempt" else None
                    self.json(self.app.transfers.store.job_page(job, section, int(qs.get("offset", ["0"])[0]), attempt))
                elif job:
                    self.json(self.app.transfers.store.job(job, include_files=not compact, compact=compact))
                else:
                    self.json({"transfers": self.app.transfers.store.list(compact=compact)})
            elif path == "/api/catalog":
                def query(name, default=""):
                    return qs.get(name, [default])[0]

                self.json(self.app.transfers.catalog_page(query("id"), int(query("generation")),
                    query("folder", "/"), query("query"), query("sort", "name"),
                    int(query("offset", "0")), query("section", "browse")))
            elif path == "/api/preflight":
                self.json(self.app.transfers.preflight_status(
                    qs.get("id", [""])[0], int(qs.get("generation", ["-1"])[0]),
                    offset=int(qs.get("offset", ["0"])[0]), section=qs.get("section", [None])[0]))
            elif path == "/api/terminal/search":
                session_id = qs.get("id", [""])[0]
                query = qs.get("q", [""])[0]
                self.json({"matches": self.app.terms.search_scrollback(session_id, query)[:200]})
            elif path == "/api/diagnostics":
                self.send(self.app.diagnostics().encode())
            elif path == "/api/diagnostics/export":
                self.send(self.app.export_diagnostics().encode())
            else:
                self.send(b"Not found", 404)
        except StaleConnection as exc:
            self.json({"error": str(exc)}, 409)
        except (BrokenPipeError, ConnectionResetError):
            pass
        except Exception as exc:
            self.error(exc)

    def do_POST(self):
        try:
            if not self.authorized():
                self.send(b"Forbidden", 403)
                return
            path = urllib.parse.urlsplit(self.path).path
            data = self.body(128 * 1024 if path.startswith("/api/terminal/") else 2 * 1024 * 1024)
            app = self.app
            if path == "/api/scan_devices":
                app.conn.scan(verify_active=True)
                self.json({"ok": True})
            elif path == "/api/connect":
                endpoint = str(data.get("endpoint") or "").strip() or None
                serial = str(data.get("serial") or "").strip() or None
                ok = app.conn.connect(serial, endpoint=endpoint)
                self.json({"ok": ok, "detail": app.conn.wireless_detail if endpoint else app.conn.detail}, 200 if ok else 400)
            elif path == "/api/pair":
                ok = app.conn.pair(str(data.get("endpoint") or ""), str(data.get("code") or ""))
                self.json({"ok": ok, "detail": app.conn.wireless_detail}, 200 if ok else 400)
            elif path == "/api/disconnect":
                app.conn.disconnect()
                self.json({"ok": True})
            elif path == "/api/transfers/review":
                self.json(app.transfers.review(data))
            elif path == "/api/preflight/start":
                self.json(app.transfers.start_preflight(data), 202)
            elif path == "/api/catalog/start":
                self.json(app.transfers.start_catalog(data), 202)
            elif path == "/api/catalog/select":
                self.json(app.transfers.select_catalog(data))
            elif path == "/api/catalog/cancel":
                self.json(app.transfers.stop_catalog(data))
            elif path == "/api/transfers/start":
                self.json(app.transfers.start(data))
            elif path == "/api/transfers/invalidate":
                self.json(app.transfers.invalidate(data))
            elif path == "/api/transfers/resume":
                job = data.pop("id", None)
                self.json(app.transfers.resume(job, data))
            elif path == "/api/transfers/reveal":
                self.json(app.transfers.open_result(data))
            elif path == "/api/mac-adb/new":
                self.json(app.transfers.create_tab(data))
            elif path == "/api/mac-adb/command":
                self.json(app.transfers.mac_command(data))
            elif path == "/api/mac-adb/interrupt":
                self.json({"ok": app.transfers.interrupt_tab(data)})
            elif path == "/api/mac-adb/confirm":
                self.json(app.transfers.confirm_mac(data))
            elif path == "/api/mac-adb/close":
                self.json(app.transfers.close_mac(data))
            elif path == "/api/outbound/choose":
                self.json(outbound.choose(data))
            elif path == "/api/outbound/inspect":
                self.json(outbound.inspect(data))
            elif path == "/api/outbound/review":
                self.json(app.advanced.outbound_review(data))
            elif path == "/api/advanced/inventory":
                self.json(app.advanced.inventory(data))
            elif path == "/api/advanced/review":
                self.json(app.advanced.review(data))
            elif path == "/api/advanced/start":
                self.json(app.advanced.start(data), 202)
            elif path == "/api/advanced/retry":
                self.json(app.advanced.retry(data))
            elif path == "/api/advanced/reveal":
                app.finder(*app.advanced.artifact(data))
                self.json({"ok": True})
            elif path == "/api/scan/start":
                remote = str(data.get("path") or "/sdcard")
                if "generation" in data:
                    generation = data["generation"]
                    if type(generation) is not int:
                        raise ValueError("A verified connection generation is required")
                    with app.conn.verified(generation) as binding:
                        result = app._start_scan(binding, remote, data.get("query"))
                else:
                    result = app.start_scan(remote)
                self.json(result)
            elif path == "/api/scan/cancel":
                app.cancel_scan(data.get("id")); self.json({"ok": True})
            elif path in ("/api/operation/cancel", "/api/operation/resume"):
                opid = str(data.get("id") or "")
                if path.endswith("cancel"):
                    ok = app.ops.cancel(opid)
                else:
                    op = app.ops.get(opid)
                    if not op or op.kind != "reviewed-transfer" or op.connection_generation is None:
                        raise StaleConnection("No running process on a verified connection to resume")
                    with app.conn.verified(op.connection_generation):
                        ok = app.ops.resume(opid)
                if ok:
                    self.json({"ok": True})
                else:
                    self.json({"error": "This activity has already ended or changed"}, 409)
            elif path == "/api/terminal/output":
                cursors = data.get("cursors")
                if not isinstance(cursors, list) or not 0 < len(cursors) <= SESSION_LIMIT or any(
                    not isinstance(row, dict) or not isinstance(row.get("id"), str)
                    or type(row.get("generation")) is not int or type(row.get("offset")) is not int
                    or row["offset"] < 0 or row.get("state") not in {state.value for state in TerminalState}
                    for row in cursors
                ):
                    raise ValueError("Invalid Phone Shell output cursors")
                rows = app.terms.poll_output(cursors)
                if rows is None:
                    self.json({"error": "Too many concurrent Phone Shell output requests"}, 429)
                else:
                    self.json({"sessions": rows})
            elif path in {"/api/terminal/new", "/api/terminal/input", "/api/terminal/interrupt", "/api/terminal/resize"}:
                generation = data.get("generation")
                if type(generation) is not int:
                    raise ValueError("A verified connection generation is required")
                if path.endswith("/new"):
                    with app.conn.verified(generation):
                        pass
                    app.conn.scan()
                with app.conn.verified(generation) as binding:
                    session_id = str(data.get("id") or "")
                    if path.endswith("/new"):
                        session = app.terms.create_session(binding.serial, adb_path=app.adb_path,
                                                           generation=binding.generation, transport_id=binding.transport_id)
                        result = {"id": session.id, "connection_generation": binding.generation}
                    else:
                        if path.endswith("/input"):
                            payload = data.get("data")
                            if not isinstance(payload, str) or len(payload.encode("utf-8")) > 16 * 1024:
                                raise ValueError("Phone Shell input exceeds the 16 KiB request limit")
                            ok = app.terms.write(session_id, payload, generation)
                        elif path.endswith("/interrupt"):
                            ok = app.terms.interrupt(session_id, generation)
                        else:
                            ok = app.terms.resize(session_id, int(data.get("columns") or 0),
                                                  int(data.get("rows") or 0), generation)
                        if not ok:
                            raise StaleConnection("Phone Shell is not ready, is read-only, or cannot accept this input")
                        result = {"ok": True}
                self.json(result)
            elif path == "/api/terminal/close":
                ok = app.terms.close_session(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/terminal/remove":
                ok = app.terms.remove_session(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/terminal/clear_history":
                ok = app.terms.clear_history(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/settings":
                app.update_settings(data)
                self.json({"ok": True})
            elif path == "/api/open_case":
                destination = app.registered_case(directory_path(data.get("path")))
                report = data.get("report")
                if report:
                    if report not in app.case_reports(destination):
                        raise ValueError("Choose a report from the selected case")
                    destination = destination / "reports" / report
                app.finder(destination, reveal=bool(report))
                self.json({"ok": True})
            else:
                self.send(b"Not found", 404)
        except StaleConnection as exc:
            self.json({"error": str(exc)}, 409)
        except (BrokenPipeError, ConnectionResetError):
            pass
        except Exception as exc:
            self.error(exc)


def bind_workspace() -> ThreadingHTTPServer:
    # Ask the kernel to assign an available port to the socket that serves
    # requests, so no other process can claim it after a separate probe.
    return ThreadingHTTPServer(("127.0.0.1", 0), Handler)


def main() -> int:
    token = secrets.token_urlsafe(24)
    app = RescueServer()
    httpd = bind_workspace()
    port = httpd.server_address[1]
    httpd.app = app  # type: ignore[attr-defined]
    httpd.token = token  # type: ignore[attr-defined]
    url = f"http://127.0.0.1:{port}/?token={token}"
    print(f"Android Rescue Local: {url}", flush=True)
    threading.Thread(target=lambda: (time.sleep(0.4), webbrowser.open(url)), daemon=True).start()
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        app.shutdown()
        httpd.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
