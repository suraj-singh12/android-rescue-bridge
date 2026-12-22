"""Controlled concurrent operation engine for Android Rescue Local."""
from __future__ import annotations

import json
import os
import re
import signal
import subprocess
import threading
import time
import uuid
from collections import deque
from contextlib import nullcontext
from dataclasses import dataclass, field
from enum import Enum
from pathlib import Path
from typing import Callable, Deque, Dict, Optional, Sequence

from rescue_app.connection import StaleConnection
from rescue_app.terminal import INCOMPLETE_CSI_TAIL_RE, sanitize_output


class OperationState(str, Enum):
    QUEUED = "queued"
    PREPARING = "preparing"
    RUNNING = "running"
    VERIFYING = "verifying"
    COMPLETED = "completed"
    PAUSED = "paused"
    INTERRUPTED = "interrupted"
    RETRYING = "retrying"
    FAILED = "failed"
    PARTIAL = "partial"
    UNAVAILABLE = "unavailable"
    ENDED = "ended"
    CANCELLED = "cancelled"


ACTIVE_STATES = {OperationState.QUEUED, OperationState.PREPARING, OperationState.RUNNING, OperationState.PAUSED, OperationState.RETRYING, OperationState.VERIFYING}
TERMINAL_STATES = {OperationState.COMPLETED, OperationState.FAILED, OperationState.PARTIAL, OperationState.CANCELLED, OperationState.INTERRUPTED, OperationState.UNAVAILABLE, OperationState.ENDED}


@dataclass
class Operation:
    kind: str
    device_serial: str
    description: str
    id: str = field(default_factory=lambda: uuid.uuid4().hex[:12])
    state: OperationState = OperationState.QUEUED
    created_at: float = field(default_factory=time.time)
    started_at: Optional[float] = None
    ended_at: Optional[float] = None
    progress: Dict[str, object] = field(default_factory=dict)
    error: str = ""
    case_path: str = ""
    pid: Optional[int] = None
    attempt: int = 0
    output_tail: str = ""
    output_truncated: bool = False
    output_escape_pending: str = field(default="", repr=False)
    cancel_event: threading.Event = field(default_factory=threading.Event, repr=False)
    process: Optional[subprocess.Popen] = field(default=None, repr=False)
    worker: Optional[threading.Thread] = field(default=None, repr=False)
    callable_func: object = field(default=None, repr=False)
    env_overlay: Optional[Dict[str, str]] = field(default=None, repr=False)
    connection_generation: Optional[int] = None
    cancel_state: OperationState = field(default=OperationState.CANCELLED, repr=False)

    def public_dict(self) -> Dict[str, object]:
        return {
            "id": self.id,
            "kind": self.kind,
            "device_serial": self.device_serial,
            "connection_generation": self.connection_generation,
            "description": self.description,
            "state": self.state.value,
            "created_at": self.created_at,
            "started_at": self.started_at,
            "ended_at": self.ended_at,
            "progress": dict(self.progress),
            "error": self.error,
            "case_path": self.case_path,
            "pid": self.pid,
            "attempt": self.attempt,
            "output_tail": self.output_tail[-4000:],
            "output_truncated": self.output_truncated,
        }


ProgressCallback = Callable[[str, Dict[str, object]], None]
CallableOperation = Callable[[Operation, threading.Event, ProgressCallback], object]
EventCallback = Callable[[Operation], None]


class OperationManager:
    """FIFO bounded scheduler with independent subprocess/callable contexts.

    `max_workers` bounds total subprocess growth and `max_per_device` avoids
    overloading one ADB transport. Output capture is bounded; excess output is
    discarded after preserving a tail rather than growing memory indefinitely.
    """

    def __init__(
        self,
        *,
        max_workers: int = 3,
        max_per_device: int = 2,
        callback: Optional[EventCallback] = None,
        journal_path: Optional[Path] = None,
        output_limit: int = 200_000,
        connection_guard: Callable = lambda _generation: nullcontext(),
    ):
        self.max_workers = max_workers
        self.max_per_device = max_per_device
        self.callback = callback
        self.journal_path = journal_path or Path.home() / "Library" / "Application Support" / "AndroidRescue" / "operations.json"
        self.output_limit = output_limit
        self.connection_guard = connection_guard
        self.operations: Dict[str, Operation] = {}
        self._queue: Deque[str] = deque()
        self._lock = threading.RLock()
        self._persist_lock = threading.Lock()
        self._wake = threading.Condition(self._lock)
        self._shutdown = False
        self._scheduler = threading.Thread(target=self._schedule_loop, name="rescue-operation-scheduler", daemon=True)
        self._restore_interrupted_journal()
        self._scheduler.start()

    def submit_process(
        self,
        kind: str,
        device_serial: str,
        description: str,
        command: Sequence[str],
        *,
        case_path: str = "",
        env: Optional[Dict[str, str]] = None,
        initial_progress: Optional[Dict[str, object]] = None,
        connection_generation: Optional[int] = None,
        operation_id: Optional[str] = None,
    ) -> Operation:
        op = Operation(kind=kind, device_serial=device_serial, description=description, case_path=case_path,
                       connection_generation=connection_generation)
        if operation_id:
            op.id = operation_id
        op.env_overlay = dict(env or {})
        op.progress.update(initial_progress or {})
        with self._wake:
            self.operations[op.id] = op
            self._queue.append(op.id)
            op.progress["command"] = list(command)
            op.progress["env_overlay"] = sorted((env or {}).keys())
            self._persist(op)
            self._wake.notify_all()
        self._emit(op)
        return op

    def submit_callable(
        self,
        kind: str,
        device_serial: str,
        description: str,
        func: CallableOperation,
        *,
        case_path: str = "",
        connection_generation: Optional[int] = None,
    ) -> Operation:
        op = Operation(kind=kind, device_serial=device_serial, description=description, case_path=case_path,
                       connection_generation=connection_generation)
        op.callable_func = func
        op.progress["callable"] = getattr(func, "__name__", "operation")
        with self._wake:
            self.operations[op.id] = op
            self._queue.append(op.id)
            self._persist(op)
            self._wake.notify_all()
        self._emit(op)
        return op

    def get(self, operation_id: str) -> Optional[Operation]:
        with self._lock:
            return self.operations.get(operation_id)

    def list(self) -> list:
        with self._lock:
            return sorted(self.operations.values(), key=lambda op: op.created_at, reverse=True)

    def interrupt_generation(self, generation: int, reason: str) -> None:
        for op in self.list():
            self.cancel(op.id, reason=reason, generation=generation)

    def cancel(self, operation_id: str, *, reason: str = "Cancelled by operator",
               generation: Optional[int] = None) -> bool:
        with self._wake:
            op = self.operations.get(operation_id)
            if not op or op.state in TERMINAL_STATES or op.cancel_event.is_set():
                return False
            if generation is not None and op.connection_generation != generation:
                return False
            op.error = reason
            op.cancel_state = OperationState.INTERRUPTED if generation is not None else OperationState.CANCELLED
            op.cancel_event.set()
            if op.state == OperationState.QUEUED:
                try:
                    self._queue.remove(operation_id)
                except ValueError:
                    pass
                op.state = op.cancel_state
                op.ended_at = time.time()
                self._persist(op)
                self._wake.notify_all()
                self._emit(op)
                return True
            proc = op.process
            paused = op.state == OperationState.PAUSED
        if proc and proc.poll() is None:
            try:
                os.killpg(proc.pid, signal.SIGTERM)
                if paused:
                    os.killpg(proc.pid, signal.SIGCONT)
            except Exception:
                try:
                    proc.terminate()
                except Exception:
                    pass
        return True

    def pause(self, operation_id: str) -> bool:
        """Pause a process operation with SIGSTOP where macOS supports it."""
        with self._lock:
            op = self.operations.get(operation_id)
            proc = op.process if op else None
            if not op or op.cancel_event.is_set() or op.state != OperationState.RUNNING or not proc or proc.poll() is not None:
                return False
            try:
                os.killpg(proc.pid, signal.SIGSTOP)
            except Exception as exc:
                op.error = f"Pause unavailable: {exc}"
                return False
            op.state = OperationState.PAUSED
            self._persist(op)
        self._emit(op)
        return True

    def resume(self, operation_id: str) -> bool:
        with self._wake:
            op = self.operations.get(operation_id)
            proc = op.process if op else None
            if not op or op.cancel_event.is_set() or op.state != OperationState.PAUSED or not proc or proc.poll() is not None:
                return False
            try:
                os.killpg(proc.pid, signal.SIGCONT)
            except Exception as exc:
                op.error = f"Resume failed: {exc}"
                return False
            op.state = OperationState.RUNNING
            self._persist(op)
            self._wake.notify_all()
        self._emit(op)
        return True

    def retry(self, operation_id: str, *, connection_generation: Optional[int] = None,
              env: Optional[Dict[str, str]] = None) -> bool:
        """Manually requeue a terminal process operation once; repeated manual retries are allowed."""
        with self._wake:
            op = self.operations.get(operation_id)
            if not op or op.state not in TERMINAL_STATES or not op.progress.get("command"):
                return False
            op.state = OperationState.QUEUED
            op.error = ""
            op.started_at = None
            op.ended_at = None
            op.process = None
            op.pid = None
            op.cancel_event.clear()
            op.cancel_state = OperationState.CANCELLED
            op.output_tail = ""
            op.output_truncated = False
            op.output_escape_pending = ""
            for key in ("exit_code", "phase", "percent", "files_completed", "files_total", "detail", "output_bytes_observed"):
                op.progress.pop(key, None)
            if connection_generation is not None:
                op.connection_generation = connection_generation
                op.env_overlay = dict(env or {})
            op.progress["manual_retry_requested"] = int(op.progress.get("manual_retry_requested", 0)) + 1
            self._queue.append(op.id)
            self._persist(op)
            self._wake.notify_all()
        self._emit(op)
        return True

    def shutdown(self, timeout: float = 5.0) -> None:
        with self._wake:
            self._shutdown = True
            ids = [op.id for op in self.operations.values() if op.state in ACTIVE_STATES]
            self._wake.notify_all()
        for op_id in ids:
            self.cancel(op_id, reason="Application shutdown")
        deadline = time.time() + timeout
        while time.time() < deadline:
            with self._lock:
                if not any(op.state in ACTIVE_STATES for op in self.operations.values()):
                    break
            time.sleep(0.05)

    def _active_counts(self) -> tuple:
        total = 0
        per_device: Dict[str, int] = {}
        for op in self.operations.values():
            if op.state in ACTIVE_STATES and op.state != OperationState.QUEUED:
                total += 1
                per_device[op.device_serial] = per_device.get(op.device_serial, 0) + 1
        return total, per_device

    def _schedule_loop(self) -> None:
        while True:
            with self._wake:
                while not self._shutdown and not self._queue:
                    self._wake.wait(timeout=1)
                if self._shutdown:
                    return
                total, per_device = self._active_counts()
                started = False
                for op_id in list(self._queue):
                    op = self.operations.get(op_id)
                    if not op or op.state != OperationState.QUEUED:
                        try:
                            self._queue.remove(op_id)
                        except ValueError:
                            pass
                        continue
                    if total >= self.max_workers or per_device.get(op.device_serial, 0) >= self.max_per_device:
                        continue
                    self._queue.remove(op_id)
                    op.state = OperationState.PREPARING
                    op.started_at = time.time()
                    self._persist(op)
                    worker = threading.Thread(target=self._run_operation, args=(op,), name=f"rescue-op-{op.id}", daemon=True)
                    op.worker = worker
                    worker.start()
                    total += 1
                    per_device[op.device_serial] = per_device.get(op.device_serial, 0) + 1
                    started = True
                    self._emit(op)
                if not started:
                    self._wake.wait(timeout=0.2)

    def _run_operation(self, op: Operation) -> None:
        command = op.progress.get("command")
        try:
            if command:
                self._run_process(op, list(command))
            else:
                with self._admission(op):
                    if op.cancel_event.is_set():
                        return
                self._run_callable(op)
        except StaleConnection:
            with self._lock:
                op.state = OperationState.INTERRUPTED
                op.error = op.error or "Verified connection changed before the operation could start"
                op.ended_at = time.time()
        except Exception as exc:
            if op.state not in TERMINAL_STATES:
                op.state = op.cancel_state if op.cancel_event.is_set() else OperationState.FAILED
                op.error = op.error or str(exc)
                op.ended_at = time.time()
        finally:
            if op.state not in TERMINAL_STATES:
                op.state = op.cancel_state if op.cancel_event.is_set() else OperationState.COMPLETED
                op.ended_at = time.time()
            self._persist(op)
            self._emit(op)
            with self._wake:
                self._wake.notify_all()

    def _admission(self, op: Operation):
        return nullcontext() if op.connection_generation is None else self.connection_guard(op.connection_generation)

    def _run_process(self, op: Operation, command: Sequence[str]) -> None:
        child_env = os.environ.copy()
        child_env.update(op.env_overlay or {})
        with self._admission(op), self._lock:
            if op.cancel_event.is_set():
                return
            proc = subprocess.Popen(
                list(command),
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                stdin=subprocess.DEVNULL,
                text=True,
                errors="replace",
                bufsize=1,
                start_new_session=True,
                env=child_env,
            )
            op.process = proc
            op.pid = proc.pid
            op.state = OperationState.PREPARING if op.kind == "scrcpy" else OperationState.RUNNING
            op.attempt += 1
        self._emit(op)
        self._persist(op)
        pump = threading.Thread(target=self._pump_output, args=(op, proc), name=f"rescue-output-{op.id}", daemon=True)
        pump.start()
        sigterm_at: Optional[float] = None
        startup_deadline = time.monotonic() + 30
        while proc.poll() is None:
            screen_timeout = op.kind == "scrcpy" and op.state == OperationState.PREPARING and time.monotonic() > startup_deadline
            if (op.cancel_event.is_set() or screen_timeout) and sigterm_at is None:
                sigterm_at = time.time()
                try:
                    os.killpg(proc.pid, signal.SIGTERM)
                except Exception:
                    pass
            if sigterm_at is not None and time.time() - sigterm_at > 2.0:
                try:
                    os.killpg(proc.pid, signal.SIGKILL)
                except Exception:
                    pass
            time.sleep(0.05)
        pump.join(timeout=1)
        rc = proc.returncode
        outcome = {}
        if op.progress.get("advanced_result"):
            try:
                outcome = json.loads(Path(op.progress["advanced_result"]).read_text(encoding="utf-8"))
            except (OSError, ValueError):
                pass
        with self._lock:
            if op.cancel_event.is_set():
                op.state = op.cancel_state
                op.error = op.error or "Cancelled by operator"
            elif op.kind == "scrcpy":
                if rc == 0 and op.progress.get("screen_ready"):
                    op.state = OperationState.ENDED
                elif rc == 3 and outcome.get("state") == "unavailable":
                    op.state = OperationState.UNAVAILABLE
                    op.error = outcome.get("detail", "scrcpy is unavailable")
                else:
                    op.state = OperationState.FAILED
                    op.error = outcome.get("detail") or ("The screen control session ended with an error"
                                                         if op.progress.get("screen_ready") else
                                                         "scrcpy did not display the phone screen. Check scrcpy, the phone and the selected transport")
            elif op.progress.get("advanced_result"):
                expected = {0: OperationState.COMPLETED, 1: OperationState.FAILED,
                            2: OperationState.PARTIAL, 3: OperationState.UNAVAILABLE,
                            4: OperationState.INTERRUPTED}.get(rc)
                if expected and outcome.get("state") == expected.value:
                    op.state = expected
                    op.error = outcome.get("detail", "")
                else:
                    op.state = OperationState.FAILED
                    op.error = "The worker stopped before recording a verified result"
            elif rc == 0:
                op.state = OperationState.COMPLETED
            elif rc == 2 and op.kind == "reviewed-transfer":
                op.state = OperationState.PARTIAL
            else:
                op.state = OperationState.FAILED
                op.error = op.error or f"Process exited with status {rc}"
            op.progress["exit_code"] = rc
            op.ended_at = time.time()

    def _run_callable(self, op: Operation) -> None:
        func_name = str(op.progress.get("callable", "operation"))
        op.state = OperationState.RUNNING
        op.attempt += 1
        self._emit(op)
        # The callable was supplied at submission time through a private attribute
        # inserted by submit_callable callers in-process. Keeping it out of the
        # serializable progress dictionary prevents accidental persistence of code.
        func = op.callable_func
        if func is None:
            raise RuntimeError(f"Callable operation {func_name} is not available in this process")
        def progress(message: str, values: Optional[Dict[str, object]] = None) -> None:
            op.progress["message"] = message
            if values:
                op.progress.update(values)
            self._persist(op)
            self._emit(op)
        result = func(op, op.cancel_event, progress)
        if op.cancel_event.is_set():
            op.state = op.cancel_state
            op.error = op.error or "Cancelled by operator"
        else:
            op.state = OperationState.COMPLETED
            if result is not None:
                op.progress["result"] = repr(result)
        op.ended_at = time.time()

    # submit_callable cannot store a function in the public dataclass because it
    # must remain serializable; attach it after construction.
    def submit_callable_operation(self, *args, **kwargs) -> Operation:  # pragma: no cover - compatibility shim
        return self.submit_callable(*args, **kwargs)

    def _pump_output(self, op: Operation, proc: subprocess.Popen) -> None:
        if proc.stdout is None:
            return
        try:
            for chunk in iter(proc.stdout.readline, ""):
                if not chunk:
                    break
                self._append_output(op, chunk)
        except Exception:
            pass
        finally:
            try:
                proc.stdout.close()
            except Exception:
                pass

    def _append_output(self, op: Operation, chunk: str) -> None:
        raw = op.output_escape_pending + chunk
        incomplete = INCOMPLETE_CSI_TAIL_RE.search(raw)
        if incomplete:
            op.output_escape_pending = incomplete.group(0)[:4096]
            raw = raw[: incomplete.start()]
        else:
            op.output_escape_pending = ""
        chunk = sanitize_output(raw)
        if not chunk:
            return
        with self._lock:
            combined = op.output_tail + chunk
            if len(combined) > self.output_limit:
                op.output_tail = combined[-self.output_limit // 2 :]
                op.output_truncated = True
            else:
                op.output_tail = combined
            if op.kind == "scrcpy" and op.state == OperationState.PREPARING and re.search(r"(?m)^INFO: Texture: \d+x\d+", chunk):
                op.progress["screen_ready"] = True
                op.state = OperationState.RUNNING
            matches = re.findall(r"([A-Za-z0-9 _-]+): \[#+-*\]\s+([0-9.]+)%\s+([0-9,]+)/([0-9,]+)(?:\s{2}([^\r\n]+))?", chunk)
            if matches:
                label, pct, done, total, detail = matches[-1]
                op.progress.update({
                    "phase": label.strip(),
                    "percent": float(pct),
                    "files_completed": int(done.replace(",", "")),
                    "files_total": int(total.replace(",", "")),
                    "detail": (detail or "").strip()[:160],
                })
                low = chunk.lower()
                if op.state == OperationState.RUNNING and ("hash" in low or "verifying" in low or "verification" in low):
                    op.state = OperationState.VERIFYING
            op.progress["output_bytes_observed"] = int(op.progress.get("output_bytes_observed", 0)) + len(chunk.encode("utf-8", "replace"))
        self._emit(op)

    def _persist(self, op: Operation) -> None:
        try:
            # Snapshot and replace the journal as one serialized critical section.
            # Without this ordering, two operations finishing together can write
            # overlapping whole-file snapshots and an older snapshot can win.
            with self._persist_lock:
                self.journal_path.parent.mkdir(parents=True, exist_ok=True)
                records = {op_id: item.public_dict() for op_id, item in self.operations.items()}
                tmp = self.journal_path.with_suffix(".tmp")
                tmp.write_text(json.dumps(records, indent=2), encoding="utf-8")
                os.replace(tmp, self.journal_path)
        except Exception:
            pass

    def _restore_interrupted_journal(self) -> None:
        try:
            data = json.loads(self.journal_path.read_text(encoding="utf-8"))
        except Exception:
            return
        if not isinstance(data, dict):
            return
        restored = {}
        for op_id, raw in data.items():
            if not isinstance(raw, dict):
                continue
            op = Operation(
                id=op_id,
                kind=str(raw.get("kind", "unknown")),
                device_serial=str(raw.get("device_serial", "")),
                description=str(raw.get("description", "restored operation")),
                case_path=str(raw.get("case_path", "")),
            )
            try:
                old_state = OperationState(str(raw.get("state", "interrupted")))
            except ValueError:
                old_state = OperationState.INTERRUPTED
            op.state = old_state if old_state in TERMINAL_STATES else OperationState.INTERRUPTED
            op.error = str(raw.get("error", ""))
            if op.state == OperationState.INTERRUPTED and not op.error:
                op.error = "Application exited before this operation completed; inspect the case and retry eligible work"
            op.created_at = float(raw.get("created_at", time.time()))
            op.started_at = raw.get("started_at")
            op.ended_at = raw.get("ended_at") or time.time()
            op.progress = raw.get("progress", {}) if isinstance(raw.get("progress"), dict) else {}
            op.output_tail = str(raw.get("output_tail", ""))[-4000:]
            op.output_truncated = bool(raw.get("output_truncated"))
            restored[op_id] = op
        self.operations = restored

    def _emit(self, op: Operation) -> None:
        if self.callback:
            try:
                self.callback(op)
            except Exception:
                pass
