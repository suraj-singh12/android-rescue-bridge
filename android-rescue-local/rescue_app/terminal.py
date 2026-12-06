"""Persistent PTY-backed interactive Android shell sessions."""
from __future__ import annotations

import codecs
import errno
import fcntl
import os
import re
import shlex
import struct
import subprocess
import termios
import threading
import time
import uuid
from dataclasses import dataclass, field
from enum import Enum
from typing import Callable, Dict, List, Optional, Sequence


class TerminalState(str, Enum):
    STARTING = "starting"
    ACTIVE = "active"
    INTERRUPTED = "interrupted"
    EXITED = "exited"
    FAILED = "failed"


CSI_RE = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")
OSC_RE = re.compile(r"\x1b\].*?(?:\x07|\x1b\\)", re.DOTALL)
CONTROL_RE = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
INCOMPLETE_CSI_TAIL_RE = re.compile(r"\x1b(?:\[[0-?]*[ -/]*)?\Z")
MAX_PENDING_ESCAPE_CHARS = 4096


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
    _pending_escape: str = field(default="", repr=False)
    _lock: threading.RLock = field(default_factory=threading.RLock, repr=False)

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
        if self.state not in (TerminalState.ACTIVE, TerminalState.STARTING) or self.master_fd is None:
            return False
        try:
            os.write(self.master_fd, data.encode("utf-8", "replace"))
        except OSError as exc:
            self.error = str(exc)
            return False
        # Best-effort local command history. Control keys are not commands.
        for ch in data:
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
                self._input_line += ch
        return True

    def interrupt(self) -> bool:
        """Send Ctrl-C to this shell only; unrelated operations are unaffected."""
        return self.write_input("\x03")

    def resize(self, columns: int, rows: int) -> None:
        if self.master_fd is None or columns <= 0 or rows <= 0:
            return
        try:
            fcntl.ioctl(self.master_fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
        except Exception:
            pass

    def terminate(self) -> None:
        self.state = TerminalState.EXITED if self.state == TerminalState.ACTIVE else self.state
        self.ended_at = self.ended_at or time.time()
        proc = self.process
        if proc and proc.poll() is None:
            try:
                proc.terminate()
                proc.wait(timeout=2)
            except Exception:
                try:
                    proc.kill()
                except Exception:
                    pass
        if self.master_fd is not None:
            try:
                os.close(self.master_fd)
            except OSError:
                pass
            self.master_fd = None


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
    ):
        self.sessions: Dict[str, TerminalSession] = {}
        self.output_callback = output_callback
        self.state_callback = state_callback
        self.command_factory = command_factory
        self._lock = threading.RLock()

    def create_session(self, serial: str, *, adb_path: str = "adb", title: Optional[str] = None, command: Optional[Sequence[str]] = None) -> TerminalSession:
        import pty

        session = TerminalSession(serial=serial, adb_path=adb_path, title=title or f"Shell — {serial}")
        master, slave = pty.openpty()
        shell_command = list(command) if command else [adb_path, "-s", serial, "shell"]
        try:
            proc = self.command_factory(shell_command, slave)
        except Exception as exc:
            os.close(master)
            os.close(slave)
            session.state = TerminalState.FAILED
            session.error = str(exc)
            session.ended_at = time.time()
            raise
        finally:
            try:
                os.close(slave)
            except OSError:
                pass
        session.process = proc
        session.pid = proc.pid
        session.master_fd = master
        session.state = TerminalState.ACTIVE
        with self._lock:
            self.sessions[session.id] = session
        session.reader = threading.Thread(target=self._reader_loop, args=(session,), name=f"rescue-terminal-{session.id}", daemon=True)
        session.reader.start()
        self._emit_state(session)
        return session

    def close_session(self, session_id: str) -> bool:
        session = self.sessions.get(session_id)
        if not session:
            return False
        session.terminate()
        self._emit_state(session)
        return True

    def remove_session(self, session_id: str) -> bool:
        session = self.sessions.get(session_id)
        if not session:
            return False
        self.close_session(session_id)
        with self._lock:
            self.sessions.pop(session_id, None)
        return True

    def interrupt(self, session_id: str) -> bool:
        session = self.sessions.get(session_id)
        return bool(session and session.interrupt())

    def write(self, session_id: str, data: str) -> bool:
        session = self.sessions.get(session_id)
        return bool(session and session.write_input(data))

    def resize(self, session_id: str, columns: int, rows: int) -> None:
        session = self.sessions.get(session_id)
        if session:
            session.resize(columns, rows)

    def list(self) -> List[TerminalSession]:
        with self._lock:
            return sorted(self.sessions.values(), key=lambda s: s.created_at)

    def shutdown(self) -> None:
        for session in list(self.sessions.values()):
            session.terminate()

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
        session.command_history.clear()
        return True

    def _reader_loop(self, session: TerminalSession) -> None:
        fd = session.master_fd
        if fd is None:
            return
        decoder = codecs.getincrementaldecoder("utf-8")("replace")
        while True:
            try:
                data = os.read(fd, 65536)
            except OSError as exc:
                if exc.errno not in (errno.EIO, errno.EBADF):
                    session.error = str(exc)
                break
            if not data:
                break
            # PTY reads have no regard for UTF-8 character boundaries. An
            # incremental decoder retains a partial trailing sequence until the
            # next read instead of corrupting both fragments.
            text = decoder.decode(data, final=False)
            if text:
                session.append(text)
                if self.output_callback:
                    try:
                        self.output_callback(session, sanitize_output(text))
                    except Exception:
                        pass
        trailing = decoder.decode(b"", final=True)
        if trailing:
            session.append(trailing)
            if self.output_callback:
                try:
                    self.output_callback(session, sanitize_output(trailing))
                except Exception:
                    pass
        # At transport end an incomplete escape has no completion coming; discard
        # it rather than exposing control residue as printable text.
        session._pending_escape = ""
        proc = session.process
        rc = proc.poll() if proc else None
        if rc is None and proc:
            try:
                rc = proc.wait(timeout=0.2)
            except Exception:
                rc = None
        with session._lock:
            if session.state != TerminalState.EXITED:
                # A terminated transport means the previous remote process is gone;
                # never pretend it may still be running or replay prior input.
                session.state = TerminalState.EXITED if rc is not None and rc == 0 else TerminalState.INTERRUPTED
                if session.state == TerminalState.INTERRUPTED and not session.error:
                    session.error = "Shell transport closed or device disconnected; start a fresh shell after reconnecting"
            session.ended_at = session.ended_at or time.time()
            if session.master_fd is not None:
                try:
                    os.close(session.master_fd)
                except OSError:
                    pass
                session.master_fd = None
        self._emit_state(session)

    def _emit_state(self, session: TerminalSession) -> None:
        if self.state_callback:
            try:
                self.state_callback(session)
            except Exception:
                pass
