"""Persistent PTY-backed interactive Android shell sessions."""
from __future__ import annotations

import base64
import codecs
import errno
import fcntl
import os
import re
import select
import signal
import struct
import subprocess
import termios
import threading
import time
import uuid
from contextlib import nullcontext
from dataclasses import dataclass, field
from enum import Enum
from typing import Callable, Dict, List, Optional, Sequence


class TerminalState(str, Enum):
    STARTING = "starting"
    READY = "ready"
    DISCONNECTED = "disconnected"
    CLOSED = "closed"
    FAILED = "failed"


CSI_RE = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")
OSC_RE = re.compile(r"\x1b\].*?(?:\x07|\x1b\\)", re.DOTALL)
CONTROL_RE = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
INCOMPLETE_CSI_TAIL_RE = re.compile(r"\x1b(?:\[[0-?]*[ -/]*)?\Z")
MAX_PENDING_ESCAPE_CHARS = 4096
OUTPUT_CAPACITY = 512 * 1024
OUTPUT_HIGH = 128 * 1024
OUTPUT_LOW = 32 * 1024
OUTPUT_CHUNK = 16 * 1024
SESSION_LIMIT = 8


def sanitize_output(text: str) -> str:
    """Remove terminal control sequences before host rendering.

    The remote shell still receives a real PTY, so line editing and tab
    completion can work on the device. This sanitizer only protects the host's
    text widget from escape-sequence side effects; it is not a shell sandbox.
    """
    text = OSC_RE.sub("", text)
    text = CSI_RE.sub("", text)
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    return CONTROL_RE.sub("", text)


@dataclass
class TerminalSession:
    serial: str
    adb_path: str = "adb"
    id: str = field(default_factory=lambda: uuid.uuid4().hex[:12])
    title: str = "Device shell"
    generation: int = 0
    state: TerminalState = TerminalState.STARTING
    created_at: float = field(default_factory=time.time)
    ended_at: Optional[float] = None
    scrollback: str = ""
    truncated: bool = False
    error: str = ""
    pid: Optional[int] = None
    process: Optional[subprocess.Popen] = field(default=None, repr=False)
    master_fd: Optional[int] = field(default=None, repr=False)
    reader: Optional[threading.Thread] = field(default=None, repr=False)
    command_history: List[str] = field(default_factory=list)
    _input_line: str = field(default="", repr=False)
    _pending_input: bytearray = field(default_factory=bytearray, repr=False)
    _history_decoder: codecs.IncrementalDecoder = field(default_factory=lambda: codecs.getincrementaldecoder("utf-8")("replace"), repr=False)
    _pending_escape: str = field(default="", repr=False)
    _raw: bytearray = field(default_factory=bytearray, repr=False)
    _offset: int = 0
    _ack: int = 0
    _ack_at: float = 0
    _backpressured: bool = False
    _wake: Optional[int] = field(default=None, repr=False)
    _lock: threading.RLock = field(default_factory=threading.RLock, repr=False)

    def append_raw(self, data: bytes) -> None:
        with self._lock:
            self._raw.extend(data)
            self._offset += len(data)
            if len(self._raw) > OUTPUT_CAPACITY:
                del self._raw[:-OUTPUT_CAPACITY]

    def read_output(self, offset: int) -> dict:
        with self._lock:
            start = self._offset - len(self._raw)
            if not start <= offset <= self._offset:
                return {"id": self.id, "gap": True, "offset": self._offset, "state": self.state.value}
            if offset > self._ack or offset == self._offset or not self._ack_at:
                self._ack = max(offset, self._ack)
                self._ack_at = time.monotonic()
                if self._backpressured:
                    self.wake()
            data = self._raw[offset - start:offset - start + OUTPUT_CHUNK]
            return {"id": self.id, "offset": offset + len(data), "state": self.state.value,
                    "head": self._offset, "data": base64.b64encode(data).decode("ascii")}

    def pause_output(self) -> bool:
        with self._lock:
            # A stalled or absent browser cannot wedge an interactive shell.
            # The replay buffer then rolls over, with explicit gap detection.
            limit = OUTPUT_LOW if self._backpressured else OUTPUT_HIGH
            self._backpressured = (time.monotonic() - self._ack_at < 1.0
                                   and self._offset - self._ack >= limit)
            return self._backpressured

    def wake(self) -> None:
        if self._wake is not None:
            try:
                os.write(self._wake, b"\0")
            except BlockingIOError:
                pass

    def append(self, text: str, *, max_chars: int = 500_000) -> None:
        # PTY reads can split ESC from the remainder of a CSI sequence. Hold an
        # incomplete trailing sequence until the next chunk so `[K`-style control
        # fragments are not misrendered as user-visible text.
        raw = self._pending_escape + text
        incomplete = INCOMPLETE_CSI_TAIL_RE.search(raw)
        if incomplete:
            pending = incomplete.group(0)
            raw = raw[: incomplete.start()]
            # A malformed/compromised shell can emit an endless unfinished CSI.
            # Real CSI sequences are tiny; beyond a small bound, discard the
            # control tail instead of letting it grow host memory without limit.
            self._pending_escape = pending if len(pending) <= MAX_PENDING_ESCAPE_CHARS else ""
        else:
            self._pending_escape = ""
        clean = sanitize_output(raw)
        if not clean:
            return
        with self._lock:
            combined = self.scrollback + clean
            if len(combined) > max_chars:
                self.scrollback = combined[-max_chars // 2 :]
                self.truncated = True
            else:
                self.scrollback = combined

    def write_input(self, data: str) -> bool:
        encoded = data.encode("utf-8", "replace")
        with self._lock:
            if self.state != TerminalState.READY or len(self._pending_input) + len(encoded) > 64 * 1024:
                return False
            self._pending_input.extend(encoded)
            self.wake()
            return True

    def flush_input(self, fd: int) -> None:
        # Caller holds the connection guard. Nonblocking writes keep that guard short.
        with self._lock:
            if self.state != TerminalState.READY or not self._pending_input:
                return
            try:
                written = os.write(fd, self._pending_input)
            except BlockingIOError:
                return
            text = self._history_decoder.decode(bytes(self._pending_input[:written]))
            del self._pending_input[:written]
            for ch in text:
                if ch in ("\r", "\n"):
                    line = self._input_line.strip()
                    if line:
                        self.command_history.append(line)
                        self.command_history = self.command_history[-200:]
                    self._input_line = ""
                elif ch == "\x03":
                    self._input_line = ""
                elif ch in ("\x7f", "\b"):
                    self._input_line = self._input_line[:-1]
                elif ch >= " " or ch == "\t":
                    self._input_line = (self._input_line + ch)[-4096:]

    def resize(self, columns: int, rows: int) -> bool:
        with self._lock:
            if self.state != TerminalState.READY or self.master_fd is None:
                return False
            if not (0 < columns <= 65535 and 0 < rows <= 65535):
                return False
            try:
                fcntl.ioctl(self.master_fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
                # ADB runs in its own session with inherited PTY descriptors.
                # It may have no controlling terminal to deliver SIGWINCH.
                if self.process is not None:
                    self.process.send_signal(signal.SIGWINCH)
                return True
            except OSError:
                return False

    def finish(self, state: TerminalState, error: str = "") -> bool:
        with self._lock:
            if self.state not in (TerminalState.STARTING, TerminalState.READY):
                return False
            self.state = state
            self.error = error
            self.ended_at = time.time()
            self._pending_input.clear()
            self._input_line = ""
            self._history_decoder.reset()
            self.wake()
            return True

    def snapshot(self, *, transcript=True) -> dict:
        with self._lock:
            result = {
                "id": self.id, "title": self.title, "state": self.state.value, "serial": self.serial,
                "connection_generation": self.generation, "error": self.error,
                "created_at": self.created_at, "truncated": self.truncated,
            }
            if transcript:
                result.update(scrollback=self.scrollback[-120000:],
                              command_history=list(self.command_history[-100:]))
            return result


OutputCallback = Callable[[TerminalSession, str], None]
StateCallback = Callable[[TerminalSession], None]
CommandFactory = Callable[[Sequence[str], int], subprocess.Popen]


def popen_with_slave(command: Sequence[str], slave_fd: int) -> subprocess.Popen:
    return subprocess.Popen(
        list(command),
        stdin=slave_fd,
        stdout=slave_fd,
        stderr=slave_fd,
        close_fds=True,
        start_new_session=True,
    )


class TerminalManager:
    """Owns independent terminal sessions and their subprocess lifecycles."""

    def __init__(
        self,
        *,
        output_callback: Optional[OutputCallback] = None,
        state_callback: Optional[StateCallback] = None,
        command_factory: CommandFactory = popen_with_slave,
        startup_timeout: float = 8.0,
        input_guard: Callable = lambda _generation: nullcontext(),
    ):
        self.sessions: Dict[str, TerminalSession] = {}
        self.output_callback = output_callback
        self.state_callback = state_callback
        self.command_factory = command_factory
        self.startup_timeout = startup_timeout
        self.input_guard = input_guard
        self._lock = threading.RLock()
        self._output = threading.Condition()
        self._output_revision = 0
        self._poll_slots = threading.BoundedSemaphore(4)

    def _notify_output(self) -> None:
        with self._output:
            self._output_revision += 1
            self._output.notify_all()

    def poll_output(self, cursors):
        if not self._poll_slots.acquire(blocking=False):
            return None
        try:
            deadline = time.monotonic() + 0.8
            while True:
                with self._output:
                    revision = self._output_revision
                rows = []
                for cursor in cursors:
                    session = self.sessions.get(cursor["id"])
                    if session is None or session.generation != cursor["generation"]:
                        rows.append({"id": cursor["id"], "gap": True, "state": "closed"})
                        continue
                    row = session.read_output(cursor["offset"])
                    if row.get("data") or row.get("gap") or row["state"] != cursor["state"]:
                        rows.append(row)
                if rows or time.monotonic() >= deadline:
                    return rows
                with self._output:
                    if revision == self._output_revision:
                        self._output.wait(max(0, deadline - time.monotonic()))
        finally:
            self._poll_slots.release()

    def create_session(
        self, serial: str, *, adb_path: str = "adb", title: Optional[str] = None,
        generation: int = 0, transport_id: Optional[str] = None,
        command: Optional[Sequence[str]] = None, startup_marker: Optional[str] = None,
    ) -> TerminalSession:
        import pty

        session = TerminalSession(serial=serial, adb_path=adb_path, title=title or f"Shell — {serial}", generation=generation)
        with self._lock:
            if len(self.sessions) >= SESSION_LIMIT:
                raise ValueError("Remove an ended Phone Shell before opening another one (limit: eight)")
            self.sessions[session.id] = session
        if command is None:
            startup_marker = "android_rescue_" + uuid.uuid4().hex
            # This runs in the new remote PTY. The same remote process then execs
            # Android's interactive shell, without relying on a particular prompt.
            bootstrap = f"export TERM=xterm-256color; printf '%s\\n' '{startup_marker}'; exec /system/bin/sh -i"
            target = ["-t", transport_id] if transport_id else ["-s", serial]
            command = [adb_path, *target, "shell", "-tt", bootstrap]
        master = slave = wake = None
        try:
            master, slave = pty.openpty()
            wake = os.pipe()
            for descriptor in wake:
                os.set_blocking(descriptor, False)
            os.set_blocking(master, False)
            fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
            session.process = self.command_factory(command, slave)
        except (OSError, subprocess.SubprocessError) as exc:
            if master is not None:
                os.close(master)
            if wake:
                for descriptor in wake:
                    os.close(descriptor)
            session.finish(TerminalState.FAILED, f"Could not start Phone Shell: {exc}")
            self._emit_state(session)
            return session
        finally:
            if slave is not None:
                os.close(slave)
        session.pid = session.process.pid
        session.master_fd = master
        session._wake = wake[1]
        if not startup_marker:
            session.state = TerminalState.READY
        session.reader = threading.Thread(target=self._reader_loop, args=(session, startup_marker, wake[0]),
                                          name=f"rescue-terminal-{session.id}", daemon=True)
        self._emit_state(session)
        session.reader.start()
        return session

    def close_session(self, session_id: str) -> bool:
        session = self.sessions.get(session_id)
        if session is None:
            return False
        if session.finish(TerminalState.CLOSED):
            self._emit_state(session)
        return True

    def disconnect_generation(self, generation: int) -> None:
        for session in self.list():
            if session.generation == generation and session.finish(
                TerminalState.DISCONNECTED, "Connection changed; open a fresh shell after verification"
            ):
                self._emit_state(session)

    def remove_session(self, session_id: str) -> bool:
        with self._lock:
            session = self.sessions.get(session_id)
            if not session or session.state in (TerminalState.STARTING, TerminalState.READY):
                return False
            del self.sessions[session_id]
        self._notify_output()
        return True

    def interrupt(self, session_id: str, generation: Optional[int] = None) -> bool:
        return self.write(session_id, "\x03", generation)

    def write(self, session_id: str, data: str, generation: Optional[int] = None) -> bool:
        session = self.sessions.get(session_id)
        return bool(session and (generation is None or session.generation == generation) and session.write_input(data))

    def resize(self, session_id: str, columns: int, rows: int, generation: Optional[int] = None) -> bool:
        session = self.sessions.get(session_id)
        return bool(session and (generation is None or session.generation == generation) and session.resize(columns, rows))

    def list(self) -> List[TerminalSession]:
        with self._lock:
            return sorted(self.sessions.values(), key=lambda s: s.created_at)

    def shutdown(self) -> None:
        sessions = self.list()
        for session in sessions:
            self.close_session(session.id)
        deadline = time.monotonic() + 3
        for session in sessions:
            if session.reader and session.reader.is_alive():
                session.reader.join(max(0, deadline - time.monotonic()))

    def export_scrollback(self, session_id: str, destination: str) -> bool:
        session = self.sessions.get(session_id)
        if not session:
            return False
        with open(destination, "w", encoding="utf-8", errors="replace") as fp:
            fp.write(session.scrollback)
        return True

    def search_scrollback(self, session_id: str, query: str) -> List[str]:
        session = self.sessions.get(session_id)
        if not session or not query:
            return []
        return [line for line in session.scrollback.splitlines() if query.lower() in line.lower()]

    def clear_history(self, session_id: str) -> bool:
        session = self.sessions.get(session_id)
        if not session:
            return False
        with session._lock:
            session.command_history.clear()
        return True

    def _reader_loop(self, session: TerminalSession, marker: Optional[str], wake: int) -> None:
        fd = session.master_fd
        proc = session.process
        assert fd is not None and proc is not None
        decoder = codecs.getincrementaldecoder("utf-8")("replace")
        deadline = time.monotonic() + self.startup_timeout
        startup = b""
        marker_bytes = marker.encode("ascii") if marker else None

        def output(data: bytes, *, final=False) -> None:
            if data:
                session.append_raw(data)
                self._notify_output()
            text = decoder.decode(data, final=final)
            if text:
                session.append(text)
                if self.output_callback:
                    try:
                        self.output_callback(session, sanitize_output(text))
                    except Exception:
                        pass

        try:
            while session.state in (TerminalState.STARTING, TerminalState.READY):
                if session.state == TerminalState.STARTING and time.monotonic() >= deadline:
                    session.finish(TerminalState.FAILED, "Phone Shell did not respond before startup timed out")
                    break
                with session._lock:
                    pending = bool(session._pending_input)
                paused = session.pause_output()
                readers = [wake] if paused else [wake, fd]
                wait = 0.1 if paused or session.state == TerminalState.STARTING else 0.8
                readable, writable, _ = select.select(readers, [fd] if pending else [], [], wait)
                if wake in readable:
                    os.read(wake, 4096)
                if fd in readable:
                    try:
                        data = os.read(fd, OUTPUT_CHUNK)
                    except BlockingIOError:
                        continue
                    if not data:
                        break
                    if session.state == TerminalState.STARTING and marker_bytes:
                        lines = (startup + data).split(b"\n")
                        startup = lines.pop()
                        for line in lines:
                            if marker_bytes and line.rstrip(b"\r") == marker_bytes:
                                marker_bytes = None
                                with session._lock:
                                    if session.state == TerminalState.STARTING:
                                        session.state = TerminalState.READY
                                self._emit_state(session)
                            else:
                                output(line + b"\n")
                        if marker_bytes is None or len(startup) > 4096:
                            output(startup)
                            startup = b""
                    else:
                        output(data)
                if writable:
                    try:
                        with self.input_guard(session.generation):
                            session.flush_input(fd)
                    except ValueError:
                        session.finish(TerminalState.DISCONNECTED, "Connection changed before pending input could be delivered")
                        break
        except OSError as exc:
            if exc.errno not in (errno.EIO, errno.EBADF):
                state = TerminalState.FAILED if session.state == TerminalState.STARTING else TerminalState.DISCONNECTED
                session.finish(state, str(exc))
        finally:
            output(startup, final=True)
            rc = proc.poll()
            if rc is None and session.state in (TerminalState.STARTING, TerminalState.READY):
                try:
                    rc = proc.wait(timeout=0.2)
                except subprocess.TimeoutExpired:
                    pass
            if session.state == TerminalState.STARTING:
                session.finish(TerminalState.FAILED, "Phone Shell exited before confirming readiness")
            elif session.state == TerminalState.READY:
                if rc == 0:
                    session.finish(TerminalState.CLOSED)
                else:
                    session.finish(TerminalState.DISCONNECTED, "Phone Shell transport ended; open a fresh shell")
            with session._lock:
                os.close(fd)
                os.close(wake)
                os.close(session._wake)
                session._wake = None
                session.master_fd = None
                session._pending_escape = ""
            if proc.poll() is None:
                try:
                    proc.terminate()
                    proc.wait(timeout=0.5)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
                except ProcessLookupError:
                    proc.wait()
            self._emit_state(session)

    def _emit_state(self, session: TerminalSession) -> None:
        self._notify_output()
        if self.state_callback:
            try:
                self.state_callback(session)
            except Exception:
                pass
