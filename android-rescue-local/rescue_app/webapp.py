"""Offline-capable local web operator application for Android Rescue Local.

The server binds only to loopback and uses a per-launch token. It is a local
operator console, not a network service or remote-access relay.
"""
from __future__ import annotations

import json
import os
import secrets
import shutil
import subprocess
import sys
import threading
import time
import traceback
import uuid
import urllib.parse
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any, Dict, Optional

from .connection import ConnectionManager
from .operations import ACTIVE_STATES, OperationManager, OperationState
from .terminal import TerminalManager
from .storage import StorageService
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


class RescueServer:
    def __init__(self) -> None:
        self.settings = load_json(SETTINGS_PATH, {"output_dir": "~/AndroidRescue", "max_workers": 3, "case_name": "", "active_case": ""})
        self.adb_path = shutil.which("adb") or "adb"
        self.conn = ConnectionManager(self.adb_path)
        self.ops = OperationManager(max_workers=int(self.settings.get("max_workers", 3)))
        self.terms = TerminalManager()
        self.lock = threading.Lock()
        self.scan_rows = []
        self.scan_status = "No scan has run."
        self.scan_stats = {}
        self.scan_operation = None
        self.scan_cancel = threading.Event()
        self.transfer_manifests = {}
        self.storage_error = ""
        self.stop_event = threading.Event()
        orphaned = SETTINGS_PATH.parent / "transfer-requests"
        if orphaned.is_dir():
            cutoff = time.time() - 24 * 3600
            for stale in orphaned.glob("*.json"):
                try:
                    if stale.stat().st_mtime < cutoff:
                        stale.unlink()
                except OSError:
                    pass
        threading.Thread(target=self._monitor, daemon=True).start()

    def _cleanup_transfer_manifests(self) -> None:
        for op_id, path_text in list(self.transfer_manifests.items()):
            op = self.ops.get(op_id)
            if op and op.state in ACTIVE_STATES:
                continue
            try:
                Path(path_text).unlink()
            except OSError:
                pass
            self.transfer_manifests.pop(op_id, None)

    def _monitor(self) -> None:
        while not self.stop_event.is_set():
            if self.conn.selected_serial is None:
                try:
                    self.conn.scan(verify_active=False)
                except Exception:
                    pass
            else:
                try:
                    if self.conn.selected_serial and not self.conn.verify_usable(self.conn.selected_serial):
                        self.conn.scan(verify_active=True)
                except Exception:
                    pass
            self._cleanup_transfer_manifests()
            self.stop_event.wait(4.0)

    def _refresh_worker_case_paths(self) -> None:
        for op in self.ops.list():
            if op.case_path.startswith("case:") or op.kind in {"storage-scan", "scrcpy"}:
                continue
            for line in op.output_tail.splitlines():
                if line.startswith("Case: "):
                    op.case_path = "case:" + json.loads(line[6:].strip())
                    break

    def state(self) -> Dict[str, Any]:
        self._refresh_worker_case_paths()
        conn = self.conn
        active = conn.active_identity or {}
        device_label = None
        if conn.selected_serial:
            device_label = active.get("ro.product.model") or active.get("ro.product.device") or conn.selected_serial
        return {
            "state": conn.state.value,
            "detail": conn.detail,
            "guidance": conn.first_time_guidance(),
            "device_label": device_label,
            "devices": [d.__dict__ for d in conn.devices.values()],
            "active_case": self.settings.get("active_case", ""),
            "settings": self.settings,
            "operations": [op.public_dict() for op in self.ops.list()],
            "cases": self.cases(),
        }

    def cases(self):
        root = Path(os.path.expanduser(str(self.settings.get("output_dir") or "~/AndroidRescue")))
        rows = []
        try:
            for meta in sorted(root.glob("*/metadata/acquisition.json"), key=lambda p: p.stat().st_mtime, reverse=True)[:50]:
                case = meta.parent.parent
                item = {"path": str(case), "device": "", "status": "unknown", "failures": 0}
                try:
                    data = json.loads(meta.read_text(encoding="utf-8"))
                    ident = data.get("device_identity") or {}
                    item["device"] = data.get("device") or ident.get("model") or ident.get("ro.product.model", "")
                    item["status"] = data.get("status", item["status"])
                    item["failures"] = int(data.get("failure_count") or 0)
                    item["pending"] = int(data.get("pending_count") or 0)
                    item["operation"] = data.get("operation", "")
                    item["completed"] = data.get("completed", "")
                    item["resumable"] = bool(item["pending"] or item["failures"] or data.get("status") in {"interrupted", "failed", "complete_with_errors", "selective_complete_with_open_items"})
                    manifest = case / "manifests" / "SHA256SUMS.txt"
                    item["verification"] = "not-run"
                    if manifest.exists():
                        # Metadata is rewritten when a worker finalizes new work; using it
                        # keeps Rescue History O(1) instead of walking large acquired trees.
                        item["verification"] = "stale-hash-manifest" if meta.stat().st_mtime > manifest.stat().st_mtime else "hash-manifest"
                    item["source_verification"] = data.get("source_verification") or {}
                    item["reports"] = sorted(p.name for p in (case / "reports").glob("*")) if (case / "reports").is_dir() else []
                except Exception:
                    pass
                rows.append(item)
        except Exception:
            pass
        return rows

    def storage(self) -> StorageService:
        return StorageService(self.require_serial(), self.adb_path)

    def require_serial(self) -> str:
        if not self.conn.selected_serial or self.conn.state.value != "connected":
            raise ValueError("No verified connected device")
        return self.conn.selected_serial

    def worker_command(self, action: str, extra=None):
        serial = self.require_serial()
        cmd = [sys.executable, "-m", "rescue_app.worker", "--serial", serial, "--authorized", "--action", action]
        out = os.path.expanduser(str(self.settings.get("output_dir") or "~/AndroidRescue"))
        cmd += ["--output", out]
        case_name = str(self.settings.get("case_name") or "").strip()
        if case_name:
            cmd += ["--case-name", case_name]
        active_case = str(self.settings.get("active_case") or "").strip()
        if active_case:
            cmd += ["--resume", active_case]
        elif not case_name:
            cmd += ["--case-name", "operator-" + time.strftime("%Y%m%d-%H%M%S") + "-" + secrets.token_hex(2)]
        cmd += list(extra or [])
        return cmd

    def submit_worker(self, action: str, extra=None):
        serial = self.require_serial()
        extra = list(extra or [])
        if "--remote-list" in extra:
            raise ValueError("Remote-list manifests are generated by the server, not accepted from clients")
        flag_options = {"--no-hash", "--no-debuggable-data", "--no-providers", "--no-bugreport"}
        value_options = {"--apk-mode": {"none", "third-party", "all"}}
        i = 0
        while i < len(extra):
            item = str(extra[i])
            if item in flag_options:
                i += 1
                continue
            if item == "--remote" and action == "fetch" and i + 1 < len(extra):
                i += 2
                continue
            if item in value_options and i + 1 < len(extra) and str(extra[i + 1]) in value_options[item]:
                i += 2
                continue
            raise ValueError(f"Unsupported worker option from client: {item}")
        active_case = str(self.settings.get("active_case") or "").strip()
        case_name = str(self.settings.get("case_name") or "").strip()
        if action == "hash" and not active_case:
            raise ValueError("Hash manifest requires an explicit active case; open or resume the intended case first")
        requested_case = "case:" + str(Path(active_case).expanduser().resolve()) if active_case else ("name:" + case_name if case_name else "")
        self._refresh_worker_case_paths()
        active_writes = [op for op in self.ops.list() if op.state in ACTIVE_STATES and op.device_serial == serial and op.kind not in {"storage-scan", "scrcpy"} and requested_case and op.case_path == requested_case]
        if active_writes:
            raise ValueError("Another acquisition is already writing this case; wait for it or cancel it first")
        if action == "fetch":
            remotes = [str(extra[i + 1]) for i in range(len(extra) - 1) if extra[i] == "--remote"]
            if remotes:
                request_dir = SETTINGS_PATH.parent / "transfer-requests"
                request_dir.mkdir(parents=True, exist_ok=True)
                request_path = request_dir / (uuid.uuid4().hex + ".json")
                request_path.write_text(json.dumps(remotes), encoding="utf-8")
                extra = ["--remote-list", str(request_path)]
        cmd = self.worker_command(action, extra)
        identity = self.conn.active_identity or {}
        env = {
            "PYTHONPATH": str(LOCAL_ROOT),
            "ANDROID_RESCUE_EXPECTED_FINGERPRINT": str(identity.get("ro.build.fingerprint") or ""),
            "ANDROID_RESCUE_EXPECTED_SERIALNO": str(identity.get("ro.serialno") or ""),
            "ANDROID_RESCUE_EXPECTED_MODEL": str(identity.get("ro.product.model") or ""),
        }
        op = self.ops.submit_process(action, serial, action.replace("-", " ").title(), cmd, case_path=requested_case, env=env)
        if "--remote-list" in extra:
            manifest_text = extra[extra.index("--remote-list") + 1]
            self.transfer_manifests[op.id] = manifest_text
            try:
                op.progress["remote_paths"] = json.loads(Path(manifest_text).read_text(encoding="utf-8"))
            except Exception:
                op.progress["remote_paths"] = []
        return {"id": op.id, "state": op.state.value}

    def start_scan(self, remote: str):
        serial = self.require_serial()
        if self.scan_operation and self.scan_operation.state in {OperationState.QUEUED, OperationState.RUNNING, OperationState.PREPARING}:
            raise ValueError("A scan is already active")
        self.scan_rows = []
        self.scan_stats = {}
        self.scan_status = "Starting scan…"

        self.scan_cancel.clear()

        def target(op, cancel_event, operation_progress):
            def propagate_cancel():
                cancel_event.wait()
                self.scan_cancel.set()
            threading.Thread(target=propagate_cancel, daemon=True).start()
            service = self.storage()

            def progress(message, payload):
                batch = payload.get("batch") or []
                if batch:
                    with self.lock:
                        self.scan_rows.extend(batch)
                        if len(self.scan_rows) > 10000:
                            del self.scan_rows[10000:]
                count = int(payload.get("files") or 0)
                try:
                    operation_progress(message, {"files": count})
                except Exception:
                    pass
                self.scan_status = f"{message}: {count} files"

            try:
                result = service.scan_files(remote, cancel=self.scan_cancel, progress=progress)
                complete = bool(result.get("complete"))
                count = int(result.get("files") or 0)
                self.scan_stats = dict(result)
                self.scan_status = ("Complete: " if complete else "Partial or interrupted: ") + f"{count} files"
                errors = result.get("errors") or []
                if errors and not complete:
                    raise RuntimeError(str(errors[-1]))
            finally:
                service.close()

        op = self.ops.submit_callable("storage-scan", serial, "Scan " + remote, target)
        self.scan_operation = op
        return {"id": op.id}

    def cancel_scan(self):
        self.scan_cancel.set()
        if self.scan_operation:
            self.ops.cancel(self.scan_operation.id)

    def terminal_payload(self):
        rows = []
        for s in self.terms.list():
            rows.append({"id": s.id, "title": s.title, "state": s.state.value, "scrollback": s.scrollback[-120000:], "created_at": s.created_at, "command_history": list(s.command_history[-100:]), "truncated": s.truncated})
        return {"sessions": rows}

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
            "Operations:",
        ]
        for op in self.ops.list():
            lines.append(f"- {op.id} {op.kind} {op.state.value}: {op.error or op.description}")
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

    @staticmethod
    def redact_diagnostics(text: str) -> str:
        import re
        text = re.sub(r"\[[0-9A-Fa-f:]+\](?::\d+)?", "[endpoint-redacted]", text)
        text = re.sub(r"\b(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?\b", "[endpoint-redacted]", text)
        text = re.sub(r"\b(?=[A-Za-z0-9._-]*[A-Za-z.])[A-Za-z0-9._-]+:\d{2,5}\b", "[endpoint-redacted]", text)
        text = re.sub(r"(?i)\b(?=[A-Za-z0-9_-]*\d)(?=[A-Za-z0-9_-]*[A-Za-z])[A-Za-z0-9_-]{8,}\b", "[identifier-redacted]", text)
        return text


    def shutdown(self):
        self.stop_event.set()
        self.terms.shutdown()


class Handler(BaseHTTPRequestHandler):
    server_version = "AndroidRescueLocal/3.0"

    @property
    def app(self) -> RescueServer:
        return self.server.app  # type: ignore[attr-defined]

    def log_message(self, fmt, *args):
        return

    def authorized(self) -> bool:
        host = (self.headers.get("Host") or "").split("@")[-1].lower()
        host_name = host.rsplit(":", 1)[0].strip("[]") if ":" in host else host
        if host_name not in {"127.0.0.1", "localhost", "::1"}:
            return False
        origin = self.headers.get("Origin") or ""
        if origin:
            origin_host = urllib.parse.urlsplit(origin).hostname or ""
            if origin_host.lower() not in {"127.0.0.1", "localhost", "::1"}:
                return False
        if self.headers.get("X-Rescue-Token") == self.server.token:  # type: ignore[attr-defined]
            return True
        qs = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
        return qs.get("token", [""])[0] == self.server.token  # type: ignore[attr-defined]

    def send(self, data: bytes, status=200, ctype="text/plain; charset=utf-8"):
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def json(self, obj, status=200):
        self.send(json.dumps(obj).encode(), status, "application/json; charset=utf-8")

    def error(self, exc: Exception):
        self.json({"error": str(exc)}, 400)

    def body(self) -> Dict[str, Any]:
        length = int(self.headers.get("Content-Length") or 0)
        if not length:
            return {}
        return json.loads(self.rfile.read(length).decode("utf-8"))

    def do_GET(self):
        try:
            if not self.authorized():
                self.send(b"Forbidden", 403)
                return
            path = urllib.parse.urlsplit(self.path).path
            qs = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
            if path in ("/", "/index.html"):
                html = INDEX_HTML.replace("__RESCUE_TOKEN__", json.dumps(self.server.token), 1)  # type: ignore[attr-defined]
                self.send(html.encode(), ctype="text/html; charset=utf-8")
            elif path == "/api/state":
                self.json(self.app.state())
            elif path == "/api/storage/roots":
                service = self.app.storage()
                roots = [r.get("remote") or r.get("path") for r in service.roots()]
                service.close()
                self.json({"roots": roots})
            elif path == "/api/storage/list":
                service = self.app.storage()
                import posixpath
                requested = posixpath.normpath(qs.get("path", ["/sdcard"])[0])
                if not requested.startswith("/"):
                    raise ValueError("Storage path must be absolute")
                entries = service.list_directory(requested)
                partial = any(e.error for e in entries)
                service.close()
                self.json({"entries": [e.__dict__ for e in entries], "partial": partial})
            elif path == "/api/scan/results":
                with self.app.lock:
                    rows = list(self.app.scan_rows)
                self.json({"rows": rows, "status": self.app.scan_status, "stats": self.app.scan_stats})
            elif path == "/api/terminal/list":
                self.json(self.app.terminal_payload())
            elif path == "/api/terminal/search":
                session_id = qs.get("id", [""])[0]
                query = qs.get("q", [""])[0]
                self.json({"matches": self.app.terms.search_scrollback(session_id, query)[:200]})
            elif path == "/api/diagnostics":
                self.send(self.app.diagnostics().encode())
            elif path == "/api/diagnostics/export":
                self.send(self.app.redact_diagnostics(self.app.diagnostics()).encode())
            else:
                self.send(b"Not found", 404)
        except Exception as exc:
            self.error(exc)

    def do_POST(self):
        try:
            if not self.authorized():
                self.send(b"Forbidden", 403)
                return
            path = urllib.parse.urlsplit(self.path).path
            data = self.body()
            app = self.app
            if path == "/api/scan_devices":
                app.conn.scan(verify_active=True)
                self.json({"ok": True})
            elif path == "/api/connect":
                endpoint = str(data.get("endpoint") or "").strip() or None
                serial = str(data.get("serial") or "").strip() or None
                ok = app.conn.connect(serial, endpoint=endpoint)
                self.json({"ok": ok, "detail": app.conn.detail}, 200 if ok else 400)
            elif path == "/api/pair":
                ok = app.conn.pair(str(data.get("endpoint") or ""), str(data.get("code") or ""))
                self.json({"ok": ok, "detail": app.conn.detail}, 200 if ok else 400)
            elif path == "/api/disconnect":
                app.conn.disconnect()
                self.json({"ok": True})
            elif path == "/api/worker":
                self.json(app.submit_worker(str(data.get("action")), data.get("extra") or []))
            elif path == "/api/scan/start":
                self.json(app.start_scan(str(data.get("path") or "/sdcard")))
            elif path == "/api/scan/cancel":
                app.cancel_scan(); self.json({"ok": True})
            elif path in ("/api/operation/cancel", "/api/operation/pause", "/api/operation/resume", "/api/operation/retry"):
                opid = str(data.get("id") or "")
                if path.endswith("cancel"):
                    ok = app.ops.cancel(opid)
                elif path.endswith("pause"):
                    ok = app.ops.pause(opid)
                elif path.endswith("resume"):
                    ok = app.ops.resume(opid)
                else:
                    op = app.ops.get(opid)
                    cmd = list((op.progress.get("command") if op else []) or [])
                    if op and op.case_path.startswith("case:"):
                        resume_path = op.case_path[5:]
                        while "--case-name" in cmd:
                            idx = cmd.index("--case-name")
                            del cmd[idx:idx + 2]
                        if "--resume" not in cmd:
                            cmd += ["--resume", resume_path]
                        op.progress["command"] = cmd
                    if "--remote-list" in cmd:
                        idx = cmd.index("--remote-list") + 1
                        manifest = Path(cmd[idx])
                        paths = (op.progress.get("remote_paths") if op else None) or []
                        manifest.parent.mkdir(parents=True, exist_ok=True)
                        manifest.write_text(json.dumps(paths), encoding="utf-8")
                        app.transfer_manifests[opid] = str(manifest)
                    if op and op.case_path.startswith("case:"):
                        conflict = any(
                            other.id != opid and other.state in ACTIVE_STATES and other.case_path == op.case_path
                            for other in app.ops.list()
                        )
                    else:
                        conflict = False
                    ok = False if conflict else app.ops.retry(opid)
                self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/terminal/new":
                serial = app.require_serial()
                s = app.terms.create_session(serial, adb_path=app.adb_path, command=[app.adb_path, "-s", serial, "shell"])
                self.json({"id": s.id})
            elif path == "/api/terminal/input":
                if not app.terms.write(str(data.get("id") or ""), str(data.get("data") or "")):
                    raise ValueError("Terminal session unavailable")
                self.json({"ok": True})
            elif path == "/api/terminal/interrupt":
                ok = app.terms.interrupt(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/terminal/resize":
                session_id = str(data.get("id") or "")
                columns = int(data.get("columns") or 0)
                rows = int(data.get("rows") or 0)
                if session_id not in {s.id for s in app.terms.list()} or columns <= 0 or rows <= 0:
                    raise ValueError("Valid terminal session and positive dimensions are required")
                app.terms.resize(session_id, columns, rows)
                self.json({"ok": True})
            elif path == "/api/terminal/close":
                ok = app.terms.close_session(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/terminal/clear_history":
                ok = app.terms.clear_history(str(data.get("id") or "")); self.json({"ok": ok}, 200 if ok else 400)
            elif path == "/api/settings":
                app.settings.update({k: v for k, v in data.items() if k in {"output_dir", "case_name", "max_workers", "active_case"}})
                save_json(SETTINGS_PATH, app.settings)
                self.json({"ok": True})
            elif path == "/api/open_case":
                subprocess.Popen(["open", str(data.get("path") or "")])
                self.json({"ok": True})
            elif path == "/api/scrcpy":
                serial = app.require_serial()
                exe = shutil.which("scrcpy")
                if not exe:
                    raise ValueError("scrcpy is not installed")
                op = app.ops.submit_process("scrcpy", serial, "Screen control (scrcpy)", [exe, "-s", serial])
                self.json({"id": op.id})
            else:
                self.send(b"Not found", 404)
        except Exception as exc:
            self.error(exc)


def find_port(start=8765):
    import socket
    for port in range(start, start + 50):
        with socket.socket() as sock:
            try:
                sock.bind(("127.0.0.1", port))
                return port
            except OSError:
                continue
    raise RuntimeError("No local port available")


def main() -> int:
    token = secrets.token_urlsafe(24)
    app = RescueServer()
    port = find_port()
    httpd = ThreadingHTTPServer(("127.0.0.1", port), Handler)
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
