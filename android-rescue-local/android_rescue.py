#!/usr/bin/env python3
"""
Android Rescue for macOS
========================
Read-only, best-effort Android acquisition over ADB (including wireless ADB).

Goals:
- Preserve all ADB-readable shared/external storage, including dotfiles/.nomedia media.
- Enumerate Android users/profiles and attempt readable emulated-storage roots.
- Inventory installed packages and optionally preserve APK/split APK files.
- Best-effort export of content providers that the ADB shell is permitted to read.
- Best-effort archive of private data ONLY for packages Android explicitly permits
  via `run-as` (normally debuggable apps). No root or security bypass is attempted.
- Two modes: Auto Fetch Everything and Priority/Selective Fetch with interactive storage browsing.
- Optional scrcpy launch for owner-authorized interactive actions/exports.
- Resume interrupted acquisitions using a local SQLite state database.
- Generate SHA-256 manifests and a human-readable acquisition summary.

This tool does NOT bypass screen locks, vault passwords, Android Private Space,
Samsung Secure Folder, app sandboxing, hardware-backed Keystore, or other access
controls. Use only on devices you own or are explicitly authorized to inspect.
"""

from __future__ import annotations

import argparse
import csv
import datetime as dt
import hashlib
import json
import os
import re
import select
import selectors
import shlex
import shutil
import signal
import sqlite3
import subprocess
import sys
import tarfile
import zipfile
import tempfile
import textwrap
import time
from collections import defaultdict
from pathlib import Path, PurePosixPath
from typing import Dict, Iterable, Iterator, List, Optional, Sequence, Tuple

VERSION = "2.1.1"
BATCH_SIZE = 32
HASH_CHUNK = 4 * 1024 * 1024
SOURCE_VERIFY_MAX_BYTES = int(os.environ.get("ANDROID_RESCUE_SOURCE_VERIFY_MAX_BYTES", str(8 * 1024 * 1024)))
SOURCE_VERIFY_MAX_FILES = int(os.environ.get("ANDROID_RESCUE_SOURCE_VERIFY_MAX_FILES", "250"))

IMAGE_EXTENSIONS = {
    ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".bmp",
    ".tif", ".tiff", ".dng", ".raw", ".cr2", ".nef", ".arw", ".avif",
}
VIDEO_EXTENSIONS = {
    ".mp4", ".m4v", ".mov", ".3gp", ".3g2", ".mkv", ".webm", ".avi",
    ".wmv", ".flv", ".mpeg", ".mpg", ".mts", ".m2ts", ".ts",
}
AUDIO_EXTENSIONS = {
    ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".opus", ".amr",
    ".3ga", ".wma", ".mid", ".midi", ".aiff", ".caf",
}
DOCUMENT_EXTENSIONS = {
    ".pdf", ".txt", ".rtf", ".md", ".csv", ".tsv", ".doc", ".docx",
    ".xls", ".xlsx", ".xlsm", ".ppt", ".pptx", ".odt", ".ods", ".odp", ".odf", ".odg", ".odb",
    ".pages", ".numbers", ".key", ".epub", ".mobi", ".html", ".htm",
    ".xml", ".json", ".yaml", ".yml", ".tex", ".log",
}
BACKUP_ARCHIVE_EXTENSIONS = {
    ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".zst",
    ".bak", ".backup", ".ab", ".db", ".sqlite", ".sqlite3", ".crypt",
    ".crypt12", ".crypt14", ".crypt15",
}


def human_bytes(value: int) -> str:
    n = float(max(0, value))
    units = ["B", "KiB", "MiB", "GiB", "TiB"]
    for unit in units:
        if n < 1024.0 or unit == units[-1]:
            return f"{n:.0f} {unit}" if unit == "B" else f"{n:.1f} {unit}"
        n /= 1024.0
    return f"{value} B"


def progress_line(label: str, done: int, total: int, extra: str = "") -> None:
    if total <= 0:
        text = f"{label}: {done:,}"
    else:
        pct = min(100.0, (done / total) * 100.0)
        width = 26
        filled = min(width, int(width * done / total))
        bar = "#" * filled + "-" * (width - filled)
        text = f"{label}: [{bar}] {pct:6.2f}%  {done:,}/{total:,}"
    if extra:
        text += f"  {extra}"
    # Clear to end of line so shorter updates do not leave stale characters.
    sys.stdout.write("\r" + text[:220] + "\033[K")
    sys.stdout.flush()


def end_progress(message: Optional[str] = None) -> None:
    if message:
        sys.stdout.write("\r" + message[:220] + "\033[K\n")
    else:
        sys.stdout.write("\n")
    sys.stdout.flush()


def run_cancellable_passthrough(cmd: Sequence[str], *, timeout: int) -> int:
    """Run an interactive/passthrough child and guarantee it is stopped on cancel/timeout."""
    proc = subprocess.Popen(list(cmd))
    started = time.monotonic()
    try:
        while True:
            rc = proc.poll()
            if rc is not None:
                return int(rc)
            if timeout > 0 and (time.monotonic() - started) > timeout:
                proc.terminate()
                try:
                    proc.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
                raise subprocess.TimeoutExpired(cmd, timeout)
            time.sleep(0.15)
    except KeyboardInterrupt:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        raise


def run_stream_to_file_with_progress(
    cmd: Sequence[str],
    out_path: Path,
    *,
    label: str,
    timeout: int,
) -> Tuple[int, str]:
    """Run a command whose stdout is a file, showing liveness/bytes when total size is unknown."""
    out_path.parent.mkdir(parents=True, exist_ok=True)
    started = time.monotonic()
    spinner = "|/-\\"
    with out_path.open("wb") as fp, tempfile.TemporaryFile() as err_fp:
        proc = subprocess.Popen(list(cmd), stdout=fp, stderr=err_fp)
        try:
            tick = 0
            while proc.poll() is None:
                elapsed = time.monotonic() - started
                if elapsed > timeout:
                    proc.terminate()
                    try:
                        proc.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                    raise subprocess.TimeoutExpired(cmd, timeout)
                size = fp.tell()
                sys.stdout.write(
                    f"\r{label}: {spinner[tick % len(spinner)]}  written {human_bytes(size)}  elapsed {int(elapsed)}s\033[K"
                )
                sys.stdout.flush()
                tick += 1
                time.sleep(0.2)
            rc = int(proc.returncode or 0)
        except BaseException:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    proc.kill()
            raise
        finally:
            sys.stdout.write("\n")
            sys.stdout.flush()
        err_fp.seek(0)
        err = err_fp.read().decode("utf-8", "replace").strip()
    return rc, err


def now_iso() -> str:
    return dt.datetime.now(dt.timezone.utc).astimezone().isoformat(timespec="seconds")


def safe_name(value: str, default: str = "unknown") -> str:
    value = value.strip()
    value = re.sub(r"[^A-Za-z0-9._-]+", "_", value)
    value = value.strip("._-")
    return value[:120] or default


def shell_quote(value: str) -> str:
    return shlex.quote(value)


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        while True:
            chunk = f.read(HASH_CHUNK)
            if not chunk:
                break
            h.update(chunk)
    return h.hexdigest()


def write_text(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8", errors="replace")


def atomic_json(path: Path, data: object) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")
    tmp.replace(path)


def batched(items: Sequence[Tuple[str, str]], n: int) -> Iterator[Sequence[Tuple[str, str]]]:
    for i in range(0, len(items), n):
        yield items[i : i + n]


class Logger:
    def __init__(self, log_path: Path):
        log_path.parent.mkdir(parents=True, exist_ok=True)
        self.issues: List[str] = []
        self.log_path = log_path
        self.fp = log_path.open("a", encoding="utf-8", buffering=1)

    def log(self, message: str, level: str = "INFO") -> None:
        if level == "ERROR":
            self.issues.append(message)
        line = f"[{now_iso()}] [{level}] {message}"
        print(line, flush=True)
        self.fp.write(line + "\n")

    def close(self) -> None:
        try:
            self.fp.close()
        except Exception:
            pass


class Adb:
    def __init__(self, adb_bin: str, serial: str, logger: Logger, *, transport_id: Optional[str] = None):
        self.adb_bin = adb_bin
        self.serial = serial
        self.logger = logger
        self.transport_id = transport_id
        self.cancel_event = None

    @property
    def prefix(self) -> List[str]:
        if self.transport_id is not None:
            return [self.adb_bin, "-t", self.transport_id]
        return [self.adb_bin, "-s", self.serial]

    def run(
        self,
        args: Sequence[str],
        *,
        timeout: Optional[int] = 120,
        text: bool = True,
        capture: bool = True,
        check: bool = False,
    ) -> subprocess.CompletedProcess:
        cmd = self.prefix + list(args)
        if self.cancel_event is not None:
            if not capture:
                raise ValueError("Cancellable ADB probes require captured output")
            deadline = time.monotonic() + timeout if timeout is not None else float("inf")
            with subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=text) as proc:
                try:
                    while not self.cancel_event.is_set():
                        remaining = deadline - time.monotonic()
                        if remaining <= 0:
                            raise subprocess.TimeoutExpired(cmd, timeout)
                        try:
                            out, err = proc.communicate(timeout=min(remaining, 0.1))
                        except subprocess.TimeoutExpired:
                            continue
                        result = subprocess.CompletedProcess(cmd, proc.returncode, out, err)
                        if check:
                            result.check_returncode()
                        return result
                    raise InterruptedError("Device scan cancelled")
                finally:
                    if proc.poll() is None:
                        proc.kill()
        kwargs = {
            "timeout": timeout,
            "text": text,
            "check": check,
        }
        if capture:
            kwargs["stdout"] = subprocess.PIPE
            kwargs["stderr"] = subprocess.PIPE
        return subprocess.run(cmd, **kwargs)  # type: ignore[arg-type]

    def shell(self, command: str, timeout: int = 120) -> subprocess.CompletedProcess:
        return self.run(["shell", command], timeout=timeout, text=True, capture=True)

    def shell_text(self, command: str, timeout: int = 120) -> str:
        p = self.shell(command, timeout=timeout)
        out = p.stdout or ""
        err = p.stderr or ""
        if p.returncode != 0:
            self.logger.log(f"shell command returned {p.returncode}: {command}: {err.strip()}", "ERROR")
        return out

    def getprop(self, key: str) -> str:
        return self.shell_text(f"getprop {shell_quote(key)}").strip()

    def pull_one(self, remote: str, local: Path, timeout: int) -> Tuple[bool, str]:
        local.parent.mkdir(parents=True, exist_ok=True)
        p = self.run(["pull", "-a", remote, str(local)], timeout=timeout, text=True, capture=True)
        msg = ((p.stdout or "") + ("\n" + p.stderr if p.stderr else "")).strip()
        return p.returncode == 0 and local.exists(), msg

    def pull_many(self, remotes: Sequence[str], local_dir: Path, timeout: int) -> Tuple[bool, str]:
        local_dir.mkdir(parents=True, exist_ok=True)
        p = self.run(["pull", "-a", *remotes, str(local_dir)], timeout=timeout, text=True, capture=True)
        msg = ((p.stdout or "") + ("\n" + p.stderr if p.stderr else "")).strip()
        return p.returncode == 0, msg

    def pull_one_live(self, remote: str, local: Path, timeout: int) -> Tuple[bool, str]:
        """Pull one item while letting adb display its own transfer progress."""
        local.parent.mkdir(parents=True, exist_ok=True)
        try:
            rc = run_cancellable_passthrough(self.prefix + ["pull", "-a", remote, str(local)], timeout=timeout)
            return rc == 0 and local.exists(), f"adb pull returned {rc}"
        except subprocess.TimeoutExpired:
            return False, f"adb pull timed out after {timeout}s"

    def pull_many_live(self, remotes: Sequence[str], local_dir: Path, timeout: int) -> Tuple[bool, str]:
        """Pull multiple items while letting adb display its own transfer progress."""
        local_dir.mkdir(parents=True, exist_ok=True)
        try:
            rc = run_cancellable_passthrough(self.prefix + ["pull", "-a", *remotes, str(local_dir)], timeout=timeout)
            return rc == 0, f"adb pull returned {rc}"
        except subprocess.TimeoutExpired:
            return False, f"adb pull timed out after {timeout}s"

    def readable_dir(self, remote: str) -> bool:
        p = self.shell(f"if [ -d {shell_quote(remote)} ] && [ -r {shell_quote(remote)} ]; then echo YES; fi")
        return "YES" in (p.stdout or "")

    def path_kind(self, remote: str) -> str:
        p = self.shell(
            f"if [ -d {shell_quote(remote)} ]; then echo D; "
            f"elif [ -f {shell_quote(remote)} ]; then echo F; "
            f"elif [ -e {shell_quote(remote)} ]; then echo O; else echo M; fi",
            timeout=30,
        )
        return (p.stdout or "M").strip()[:1] or "M"

    def file_size(self, remote: str) -> Optional[int]:
        p = self.shell(f"stat -c %s {shell_quote(remote)} 2>/dev/null", timeout=30)
        text = (p.stdout or "").strip().splitlines()
        if not text:
            return None
        try:
            return int(text[0])
        except ValueError:
            return None

    def metadata_batch(self, paths: Sequence[str], *, readable: bool = False) -> List[Tuple[str, Optional[int], str]]:
        """Return `(kind, size, modified)` for paths using one shell round trip per batch.

        Unit separators preserve whitespace-significant names because paths are not
        emitted at all: result order is the caller's input order.
        """
        if not paths:
            return []
        words = " ".join(shell_quote(p) for p in paths)
        access = ('if [ "$k" = D ] && { [ ! -r "$p" ] || [ ! -x "$p" ]; }; then k=P; '
                  'elif [ "$k" = F ] && [ ! -r "$p" ]; then k=P; fi; ') if readable else ""
        script = (
            "for p in " + words + "; do "
            'if [ -d "$p" ]; then k=D; elif [ -f "$p" ]; then k=F; elif [ -e "$p" ]; then k=O; else k=M; fi; '
            + access +
            's=$(stat -c %s "$p" 2>/dev/null); m=$(stat -c %y "$p" 2>/dev/null); '
            "printf '\\036%s\\036%s\\036%s' \"$k\" \"$s\" \"$m\"; "
            "done"
        )
        proc = self.run(["shell", script], timeout=max(30, len(paths) * 2), text=False, capture=True)
        data = proc.stdout or b""
        parts = data.split(b"\x1e")
        values = [x.decode("utf-8", "surrogateescape") for x in parts[1:]]
        rows: List[Tuple[str, Optional[int], str]] = []
        for i in range(0, len(values), 3):
            group = values[i:i + 3]
            if len(group) < 3:
                break
            try:
                size = int(group[1]) if group[1].isdigit() else None
            except Exception:
                size = None
            rows.append((group[0][:1] or "M", size, group[2].strip()[:32]))
        if len(rows) != len(paths):
            raise RuntimeError("metadata batch returned incomplete results")
        return rows

    def canonical_path(self, remote: str, *, strict: bool = False) -> str:
        """Resolve a device path without corrupting whitespace-significant names.

        Android shell output is line-oriented, so a bare readlink cannot distinguish
        a filename ending in a newline from the newline emitted by readlink itself.
        Unit-separator delimiters preserve the payload; exactly one terminator newline
        is removed because readlink/printf adds it after the path bytes.
        """
        quoted = shell_quote(remote)
        marker = "\x1f"
        fallback = 'exit 1' if strict else f"printf '%s\\n' {quoted}"
        cmd = f"printf '\\037'; readlink -f {quoted} 2>/dev/null || {fallback}; printf '\\037'"
        # Capture bytes and decode manually: text-mode subprocess pipes normalize
        # a carriage return in a legitimate filename to a newline before Python
        # can distinguish it.
        p = self.run(["shell", cmd], timeout=30, text=False, capture=True)
        out = (p.stdout or b"").decode("utf-8", "surrogateescape")
        if not p.returncode and marker in out:
            parts = out.split(marker)
            if len(parts) >= 3:
                payload = marker.join(parts[1:-1])
                if payload.endswith("\n"):
                    payload = payload[:-1]
                return payload or ('' if strict else remote)
        # If a very limited shell cannot produce the delimiter, fail closed to the
        # caller-visible textual path rather than stripping or truncating it.
        return '' if strict else remote

    def supports_find_print0(self, remote: str) -> bool:
        cmd = f"find {shell_quote(remote)} -maxdepth 0 -print0 2>/dev/null"
        p = self.run(["exec-out", "sh", "-c", cmd], timeout=30, text=False, capture=True)
        data = p.stdout or b""
        return p.returncode == 0 and b"\x00" in data

    def _iter_nul_command(self, cmd: str, error_sink, *, timeout: Optional[float] = None) -> Iterator[str]:
        """Stream NUL-delimited stdout and always terminate adb if the consumer cancels."""
        with tempfile.TemporaryFile() as err_fp:
            proc = subprocess.Popen(
                self.prefix + ["exec-out", "sh", "-c", cmd],
                stdout=subprocess.PIPE,
                stderr=err_fp,
            )
            assert proc.stdout is not None
            buf = b""
            rc: Optional[int] = None
            deadline = time.monotonic() + timeout if timeout is not None else None
            try:
                while True:
                    if deadline is not None and not select.select([proc.stdout], [], [], max(0, deadline - time.monotonic()))[0]:
                        error_sink(1, "enumeration timed out")
                        return
                    chunk = os.read(proc.stdout.fileno(), 1024 * 1024)
                    if not chunk:
                        break
                    buf += chunk
                    parts = buf.split(b"\x00")
                    buf = parts.pop()
                    for raw in parts:
                        if raw:
                            yield os.fsdecode(raw)
                if buf:
                    if deadline is None:
                        yield os.fsdecode(buf)
                    else:
                        error_sink(1, "incomplete path in enumeration output")
                rc = proc.wait(timeout=max(0, deadline - time.monotonic()) if deadline is not None else None)
            finally:
                try:
                    proc.stdout.close()
                except Exception:
                    pass
                if proc.poll() is None:
                    proc.terminate()
                    try:
                        proc.wait(timeout=2)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                        proc.wait()
                if rc is None:
                    rc = proc.returncode
                err_fp.seek(0)
                err = err_fp.read().decode("utf-8", "replace").strip()
                if rc not in (None, 0) or err:
                    error_sink(int(rc or 0), err)

    def iter_find(self, remote: str, kind: str, error_sink) -> Iterator[str]:
        # Stream NUL-delimited paths so huge trees do not have to fit in memory.
        cmd = f"find {shell_quote(remote)} -type {kind} -print0"
        yield from self._iter_nul_command(cmd, error_sink)

    def iter_shallow(self, remote: str, error_sink) -> Iterator[str]:
        """Yield direct children of a directory using NUL delimiters."""
        cmd = f"find {shell_quote(remote)} -mindepth 1 -maxdepth 1 -print0"
        yield from self._iter_nul_command(cmd, error_sink)

    def stream_shell(self, command, cancel, *, timeout=30, idle=30):
        """Yield binary stdout with bounded diagnostics and cancellable ADB waits.

        Shell v2 with no PTY preserves NULs and separates stderr and exit status.
        The deadline may be disabled for traversal, where inactivity is the limit.
        """
        if cancel.is_set():
            return
        with subprocess.Popen(self.prefix + ["shell", "-T", command], stdout=subprocess.PIPE,
                              stderr=subprocess.PIPE) as proc, selectors.DefaultSelector() as selector:
            last = started = time.monotonic()
            error = bytearray()
            selector.register(proc.stdout, selectors.EVENT_READ)
            selector.register(proc.stderr, selectors.EVENT_READ)
            try:
                while not cancel.is_set():
                    now = time.monotonic()
                    if now - last > idle or (timeout is not None and now - started > timeout):
                        raise TimeoutError("Device command stopped making progress or exceeded its per-command timeout")
                    if not selector.get_map() and proc.poll() is not None:
                        if proc.returncode or error:
                            raise RuntimeError(error.decode("utf-8", "replace").strip() or
                                               f"ADB shell returned {proc.returncode}")
                        return
                    for key, _ in selector.select(0.1):
                        data = os.read(key.fileobj.fileno(), 32768)
                        if not data:
                            selector.unregister(key.fileobj)
                        else:
                            last = time.monotonic()
                            if key.fileobj is proc.stdout:
                                yield data
                                # Consumer processing is outside subprocess inactivity.
                                last = time.monotonic()
                            else:
                                error.extend(data[:max(0, 1024 - len(error))])
            finally:
                if proc.poll() is None:
                    proc.terminate()
                    try:
                        proc.wait(timeout=0.5)
                    except subprocess.TimeoutExpired:
                        proc.kill()
                        proc.wait()


_UNMEASURED = object()


class SourceVerifier:
    """Bounded best-effort source hashing through ordinary shell-visible sha256sum.

    This is intentionally scoped: very large files and files beyond the per-pass
    budget remain locally verified rather than imposing unbounded device cost.
    """

    def __init__(self, adb: Adb, logger: Logger, max_bytes: int = SOURCE_VERIFY_MAX_BYTES, max_files: int = SOURCE_VERIFY_MAX_FILES):
        self.adb = adb
        self.logger = logger
        self.max_bytes = max_bytes
        self.max_files = max_files
        self.used = 0
        self._supported: Optional[bool] = None

    def supported(self) -> bool:
        if self._supported is None:
            try:
                p = self.adb.shell("command -v sha256sum", timeout=15)
                self._supported = p.returncode == 0 and bool((p.stdout or "").strip())
            except Exception:
                self._supported = False
            if not self._supported:
                self.logger.log("Source-side sha256sum is unavailable; copied files will use local verification only", "WARN")
        return self._supported

    def remote_sha256(self, remote: str, size: int) -> Tuple[Optional[str], str]:
        timeout = max(30, min(180, 20 + int(size / (256 * 1024))))
        try:
            p = self.adb.shell(f"sha256sum {shell_quote(remote)} 2>/dev/null", timeout=timeout)
        except Exception as exc:
            return None, f"source hash command failed: {exc}"
        text = (p.stdout or "").strip()
        if p.returncode != 0 or not text:
            return None, ((p.stderr or "").strip() or "sha256sum produced no result")
        digest = text.split()[0].lower()
        if not re.fullmatch(r"[0-9a-f]{64}", digest):
            return None, "sha256sum output was not a SHA-256 digest"
        return digest, ""

    def begin(self, remote: str, *, known_size=_UNMEASURED) -> Dict[str, object]:
        if not self.supported():
            return {"status": "source-unavailable", "detail": "sha256sum is not available in the device shell"}
        if self.used >= self.max_files:
            return {"status": "locally-verified", "detail": f"outside source-verification file budget ({self.max_files} per pass)"}
        size = known_size
        if size is _UNMEASURED:
            try:
                size = self.adb.file_size(remote)
            except Exception:
                size = None
        if size is None:
            return {"status": "source-unavailable", "detail": "source file size was not readable before copying"}
        if size > self.max_bytes:
            return {"status": "locally-verified", "detail": f"outside source-verification size scope ({human_bytes(self.max_bytes)} maximum)"}
        self.used += 1
        before, error = self.remote_sha256(remote, size)
        if before is None:
            return {"status": "source-unavailable", "detail": f"source hash unavailable before copy: {error[:180]}"}
        return {"pending": True, "before": before, "size": size}

    def finish(self, state: Dict[str, object], remote: str, local: Path) -> Dict[str, Optional[str]]:
        if not state.get("pending"):
            return {
                "status": str(state.get("status") or "locally-verified"),
                "remote_sha256": None,
                "detail": str(state.get("detail") or "local SHA-256 recorded"),
            }
        before = str(state["before"])
        size = int(state["size"])
        after, error = self.remote_sha256(remote, size)
        if after is None:
            return {"status": "source-unavailable", "remote_sha256": before, "detail": f"source hash unavailable after copy: {error[:180]}"}
        try:
            local_digest = sha256_file(local)
        except OSError as exc:
            return {"status": "verification-failed", "remote_sha256": after, "detail": f"local digest failed: {exc}"}
        if before != after:
            return {"status": "source-changed", "remote_sha256": after, "detail": "source SHA-256 changed during acquisition"}
        if after != local_digest:
            return {"status": "verification-failed", "remote_sha256": after, "detail": "local SHA-256 does not match unchanged source hash"}
        return {"status": "source-verified", "remote_sha256": after, "detail": "unchanged source hash matches local copy"}


def write_source_verification_report(db: "StateDB", case: Path) -> None:
    report = case / "reports" / "source-verification.csv"
    report.parent.mkdir(parents=True, exist_ok=True)
    with report.open("w", encoding="utf-8", newline="") as fp:
        writer = csv.writer(fp)
        writer.writerow(["local_path", "size_bytes", "local_sha256", "verification_status", "remote_sha256", "detail"])
        writer.writerows(db.verification_rows())
    atomic_json(case / "reports" / "source-verification-summary.json", db.verification_counts())



class StateDB:
    def __init__(self, path: Path):
        path.parent.mkdir(parents=True, exist_ok=True)
        self.case = path.parent.parent
        self.conn = sqlite3.connect(path)
        self.conn.execute("PRAGMA journal_mode=WAL")
        self.conn.execute("PRAGMA synchronous=NORMAL")
        self.conn.executescript(
            """
            CREATE TABLE IF NOT EXISTS storage_files (
                root_label TEXT NOT NULL,
                remote_path TEXT NOT NULL,
                local_rel TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'pending',
                error TEXT,
                updated_at TEXT,
                PRIMARY KEY (root_label, remote_path)
            );
            CREATE TABLE IF NOT EXISTS storage_aliases (
                root_label TEXT NOT NULL,
                remote_path TEXT NOT NULL,
                source_remote TEXT NOT NULL,
                PRIMARY KEY (root_label, remote_path)
            );
            CREATE TABLE IF NOT EXISTS file_integrity (
                local_rel TEXT PRIMARY KEY,
                size_bytes INTEGER NOT NULL,
                sha256 TEXT NOT NULL,
                verification_status TEXT NOT NULL DEFAULT 'locally-verified',
                remote_sha256 TEXT,
                verification_detail TEXT,
                verified_at TEXT
            );
            CREATE INDEX IF NOT EXISTS idx_storage_status ON storage_files(status);

            CREATE TABLE IF NOT EXISTS app_artifacts (
                kind TEXT NOT NULL,
                package_name TEXT NOT NULL,
                remote_path TEXT NOT NULL,
                local_rel TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'pending',
                error TEXT,
                updated_at TEXT,
                PRIMARY KEY (kind, package_name, remote_path)
            );
            CREATE INDEX IF NOT EXISTS idx_app_status ON app_artifacts(status);
            """
        )
        existing_columns = {row[1] for row in self.conn.execute("PRAGMA table_info(file_integrity)")}
        migrations = {
            "verification_status": "ALTER TABLE file_integrity ADD COLUMN verification_status TEXT NOT NULL DEFAULT 'locally-verified'",
            "remote_sha256": "ALTER TABLE file_integrity ADD COLUMN remote_sha256 TEXT",
            "verification_detail": "ALTER TABLE file_integrity ADD COLUMN verification_detail TEXT",
            "verified_at": "ALTER TABLE file_integrity ADD COLUMN verified_at TEXT",
        }
        for column, statement in migrations.items():
            if column not in existing_columns:
                self.conn.execute(statement)
        self.conn.commit()

    def remember_file(
        self,
        local_rel: str,
        verification: Optional[Dict[str, Optional[str]]] = None,
    ) -> None:
        local = self.case / local_rel
        verification = verification or {}
        self.conn.execute(
            "INSERT OR REPLACE INTO file_integrity(local_rel,size_bytes,sha256,verification_status,remote_sha256,verification_detail,verified_at) VALUES(?,?,?,?,?,?,?)",
            (
                local_rel,
                local.stat().st_size,
                sha256_file(local),
                verification.get("status") or "locally-verified",
                verification.get("remote_sha256"),
                verification.get("detail"),
                now_iso(),
            ),
        )

    def verified_file(self, local_rel: str) -> bool:
        row = self.conn.execute(
            "SELECT size_bytes,sha256 FROM file_integrity WHERE local_rel=?", (local_rel,)
        ).fetchone()
        try:
            local = self.case / local_rel
            return bool(row and local.is_file() and local.stat().st_size == row[0]
                        and sha256_file(local) == row[1])
        except OSError:
            return False

    def verification_counts(self) -> Dict[str, int]:
        return {
            str(status): int(count)
            for status, count in self.conn.execute(
                "SELECT verification_status,COUNT(*) FROM file_integrity GROUP BY verification_status"
            )
        }

    def verification_rows(self) -> List[Tuple[str, int, str, str, Optional[str], str]]:
        return [
            (str(a), int(b), str(c), str(d), None if e is None else str(e), str(f or ""))
            for a, b, c, d, e, f in self.conn.execute(
                "SELECT local_rel,size_bytes,sha256,verification_status,remote_sha256,verification_detail FROM file_integrity ORDER BY local_rel"
            )
        ]

    def add_storage(self, root_label: str, remote: str, local_rel: str) -> None:
        self.conn.execute(
            "INSERT OR IGNORE INTO storage_files(root_label,remote_path,local_rel,status,updated_at) VALUES(?,?,?,?,?)",
            (root_label, remote, local_rel, "pending", now_iso()),
        )

    def add_storage_alias(self, root_label: str, remote: str, source_remote: str) -> None:
        self.conn.execute(
            "INSERT OR REPLACE INTO storage_aliases(root_label,remote_path,source_remote) VALUES(?,?,?)",
            (root_label, remote, source_remote),
        )

    def clear_storage_alias(self, root_label: str, remote: str) -> None:
        self.conn.execute(
            "DELETE FROM storage_aliases WHERE root_label=? AND remote_path=?",
            (root_label, remote),
        )

    def storage_source(self, root_label: str, remote: str) -> str:
        row = self.conn.execute(
            "SELECT source_remote FROM storage_aliases WHERE root_label=? AND remote_path=?",
            (root_label, remote),
        ).fetchone()
        return str(row[0]) if row else remote

    def safe_local_rel(self, root_label: str, remote: str, proposed: str) -> str:
        """Keep a stable local path and avoid common case-insensitive macOS collisions."""
        existing = self.conn.execute(
            "SELECT local_rel FROM storage_files WHERE root_label=? AND remote_path=?",
            (root_label, remote),
        ).fetchone()
        if existing:
            return str(existing[0])

        candidate = proposed
        salt = hashlib.sha256(remote.encode("utf-8", "surrogateescape")).hexdigest()[:10]
        attempt = 0
        while True:
            collision = self.conn.execute(
                "SELECT remote_path FROM storage_files WHERE root_label=? AND local_rel=? COLLATE NOCASE LIMIT 1",
                (root_label, candidate),
            ).fetchone()
            if not collision or str(collision[0]) == remote:
                return candidate
            p = Path(proposed)
            suffix = p.suffix
            stem = p.name[: -len(suffix)] if suffix else p.name
            marker = f".__android_rescue_collision_{salt}" + (f"_{attempt}" if attempt else "")
            candidate = str(p.with_name(stem + marker + suffix))
            attempt += 1

    def set_storage(self, root_label: str, remote: str, status: str, error: Optional[str] = None, verification: Optional[Dict[str, Optional[str]]] = None) -> None:
        if status == "done":
            row = self.storage_row(root_label, remote)
            if row:
                self.remember_file(row[1], verification)
        self.conn.execute(
            "UPDATE storage_files SET status=?,error=?,updated_at=? WHERE root_label=? AND remote_path=?",
            (status, error, now_iso(), root_label, remote),
        )

    def storage_rows(self, root_label: str) -> List[Tuple[str, str, str]]:
        return list(
            self.conn.execute(
                "SELECT remote_path,local_rel,status FROM storage_files WHERE root_label=? ORDER BY local_rel",
                (root_label,),
            )
        )

    def storage_status(self, root_label: str, remote: str) -> Optional[str]:
        row = self.conn.execute(
            "SELECT status FROM storage_files WHERE root_label=? AND remote_path=?",
            (root_label, remote),
        ).fetchone()
        return str(row[0]) if row else None

    def storage_row(self, root_label: str, remote: str) -> Optional[Tuple[str, str, str]]:
        row = self.conn.execute(
            "SELECT remote_path,local_rel,status FROM storage_files WHERE root_label=? AND remote_path=?",
            (root_label, remote),
        ).fetchone()
        if not row:
            return None
        return str(row[0]), str(row[1]), str(row[2])

    def add_artifact(self, kind: str, package: str, remote: str, local_rel: str) -> None:
        self.conn.execute(
            "INSERT OR IGNORE INTO app_artifacts(kind,package_name,remote_path,local_rel,status,updated_at) VALUES(?,?,?,?,?,?)",
            (kind, package, remote, local_rel, "pending", now_iso()),
        )

    def set_artifact(self, kind: str, package: str, remote: str, status: str, error: Optional[str] = None) -> None:
        if status == "done":
            row = self.conn.execute(
                "SELECT local_rel FROM app_artifacts WHERE kind=? AND package_name=? AND remote_path=?",
                (kind, package, remote),
            ).fetchone()
            if row:
                self.remember_file(row[0])
        self.conn.execute(
            "UPDATE app_artifacts SET status=?,error=?,updated_at=? WHERE kind=? AND package_name=? AND remote_path=?",
            (status, error, now_iso(), kind, package, remote),
        )

    def commit(self) -> None:
        self.conn.commit()

    def counts(self) -> Dict[str, int]:
        out: Dict[str, int] = {}
        for status, n in self.conn.execute("SELECT status,COUNT(*) FROM storage_files GROUP BY status"):
            out[f"storage_{status}"] = n
        for status, n in self.conn.execute("SELECT status,COUNT(*) FROM app_artifacts GROUP BY status"):
            out[f"app_{status}"] = n
        return out

    def failures(self) -> List[Tuple[str, str, str, str]]:
        rows: List[Tuple[str, str, str, str]] = []
        for root, remote, local, error in self.conn.execute(
            "SELECT root_label,remote_path,local_rel,COALESCE(error,'') FROM storage_files WHERE status='error'"
        ):
            rows.append(("storage:" + root, remote, local, error))
        for kind, package, remote, local, error in self.conn.execute(
            "SELECT kind,package_name,remote_path,local_rel,COALESCE(error,'') FROM app_artifacts WHERE status='error'"
        ):
            rows.append((f"{kind}:{package}", remote, local, error))
        return rows

    def storage_path_map(self) -> List[Tuple[str, str, str, str]]:
        return list(
            self.conn.execute(
                "SELECT root_label,remote_path,local_rel,status FROM storage_files ORDER BY root_label,remote_path"
            )
        )

    def close(self) -> None:
        self.conn.commit()
        self.conn.close()


def adb_global(adb_bin: str, args: Sequence[str], timeout: int = 60) -> subprocess.CompletedProcess:
    return subprocess.run([adb_bin, *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)


def require_program(name: str) -> str:
    path = shutil.which(name)
    if not path:
        raise RuntimeError(f"Required program not found: {name}")
    return path


def parse_devices(adb_bin: str) -> List[Tuple[str, str, str]]:
    p = adb_global(adb_bin, ["devices", "-l"])
    devices: List[Tuple[str, str, str]] = []
    for line in (p.stdout or "").splitlines()[1:]:
        line = line.strip()
        if not line:
            continue
        parts = line.split()
        serial = parts[0]
        state = parts[1] if len(parts) > 1 else "unknown"
        details = " ".join(parts[2:])
        devices.append((serial, state, details))
    return devices


def choose_device(adb_bin: str, requested: Optional[str]) -> str:
    """Select a device through the centralized connection manager.

    The CLI remains compatible with the historical interactive serial picker,
    but a row in `adb devices` is no longer treated as proof of usability: the
    manager performs a bounded shell round-trip before returning the serial.
    """
    from rescue_app.connection import ConnectionManager

    manager = ConnectionManager(adb_bin)
    devices = manager.scan(verify_active=False)
    if requested:
        if manager.connect(requested):
            return requested
        raise RuntimeError(f"Device {requested} is not ready: {manager.detail}")

    ready = [d for d in devices if d.adb_state == "device"]
    blocked = [(d.serial, d.adb_state) for d in devices if d.adb_state != "device"]
    if not ready:
        detail = ", ".join(f"{s}({st})" for s, st in blocked) or "none"
        raise RuntimeError(
            "No authorized ADB device passed discovery. Other states: "
            + detail
            + ". Unlock the phone, approve authorization if prompted, and check USB debugging/local network reachability."
        )
    if len(ready) == 1:
        serial = ready[0].serial
        if manager.connect(serial):
            return serial
        raise RuntimeError(f"Device {serial} failed verification: {manager.detail}")
    if not sys.stdin.isatty():
        raise RuntimeError("Multiple ADB devices are connected. Re-run with --serial DEVICE_SERIAL; active work is never switched implicitly.")
    print("Multiple authorized devices are connected; choose explicitly:")
    for i, device in enumerate(ready, 1):
        details = " ".join(x for x in [device.model, device.device, device.transport_id] if x)
        print(f"  {i}. {device.serial}  {details}")
    while True:
        choice = input("Select device number: ").strip()
        if choice.isdigit() and 1 <= int(choice) <= len(ready):
            serial = ready[int(choice) - 1].serial
            if manager.connect(serial):
                return serial
            raise RuntimeError(f"Device {serial} failed verification: {manager.detail}")


def capture_command(adb: Adb, out: Path, command: str, timeout: int = 120) -> Dict[str, object]:
    p = adb.shell(command, timeout=timeout)
    body = p.stdout or ""
    if p.stderr:
        body += "\n--- STDERR ---\n" + p.stderr
    write_text(out, body)
    return {"path": str(out), "returncode": p.returncode, "ok": p.returncode == 0}


def collect_metadata(adb: Adb, case: Path, logger: Logger) -> None:
    logger.log("Collecting device metadata and package inventories")
    meta = case / "metadata" / "device"
    commands = {
        "getprop.txt": "getprop",
        "uname.txt": "uname -a",
        "identity.txt": "id",
        "date.txt": "date",
        "android_version.txt": "getprop ro.build.version.release; getprop ro.build.version.sdk; getprop ro.build.version.security_patch",
        "build_fingerprint.txt": "getprop ro.build.fingerprint",
        "users_cmd.txt": "cmd user list -v 2>/dev/null || cmd user list",
        "users_pm.txt": "pm list users",
        "storage_volumes.txt": "sm list-volumes all 2>/dev/null; echo '--- disks ---'; sm list-disks 2>/dev/null",
        "storage_listing.txt": "ls -la /storage 2>&1",
        "df.txt": "df -h 2>&1",
        "mounts.txt": "mount 2>&1",
        "battery.txt": "dumpsys battery 2>&1",
        "display.txt": "wm size 2>&1; wm density 2>&1",
        "selinux.txt": "getenforce 2>&1",
        "packages_all.txt": "pm list packages -f -i",
        "packages_third_party.txt": "pm list packages -3 -f -i",
        "packages_disabled.txt": "pm list packages -d -f",
        "features.txt": "pm list features",
        "libraries.txt": "pm list libraries",
        "settings_global.txt": "settings list global",
        "settings_system.txt": "settings list system",
        "settings_secure.txt": "settings list secure",
    }
    total = len(commands)
    for idx, (name, cmd) in enumerate(commands.items(), 1):
        progress_line("Metadata", idx - 1, total, name)
        try:
            result = capture_command(adb, meta / name, cmd)
            if not result["ok"]:
                logger.log(f"Metadata command failed for {name}: return code {result['returncode']}", "ERROR")
        except Exception as exc:
            logger.log(f"Metadata command failed for {name}: {exc}", "ERROR")
            write_text(meta / name, f"ERROR: {exc}\n")
        progress_line("Metadata", idx, total, name)
    end_progress(f"Metadata: COMPLETE ({total} inventories/queries)")


def parse_user_ids(text: str) -> List[int]:
    ids = {0}
    for match in re.finditer(r"UserInfo\{(\d+):", text):
        ids.add(int(match.group(1)))
    return sorted(ids)


def discover_storage_roots(adb: Adb, case: Optional[Path], logger: Logger) -> List[Dict[str, str]]:
    roots: List[Dict[str, str]] = []
    probes: List[Dict[str, object]] = []
    seen_canonical = set()

    users_text = adb.shell_text("cmd user list -v 2>/dev/null || cmd user list")
    user_ids = parse_user_ids(users_text)
    for uid in user_ids:
        candidates = [f"/storage/emulated/{uid}"]
        if uid == 0:
            candidates += ["/sdcard", "/storage/self/primary"]
        for candidate in candidates:
            readable = adb.readable_dir(candidate)
            probes.append({"kind": "emulated", "user_id": uid, "candidate": candidate, "readable": readable})
            if not readable:
                continue
            canonical = adb.canonical_path(candidate)
            if canonical in seen_canonical:
                continue
            seen_canonical.add(canonical)
            label = "user_0_primary" if uid == 0 else f"user_{uid}_emulated"
            roots.append({"label": label, "remote": canonical, "kind": "emulated", "user_id": str(uid)})
            break

    # Physical/removable volumes normally appear as /storage/XXXX-XXXX.
    p = adb.shell("ls -1A /storage 2>/dev/null")
    for name in (p.stdout or "").splitlines():
        name = name.strip()
        if not name or name in {"emulated", "self"}:
            continue
        remote = f"/storage/{name}"
        readable = adb.readable_dir(remote)
        probes.append({"kind": "external", "candidate": remote, "readable": readable})
        if not readable:
            continue
        canonical = adb.canonical_path(remote)
        if canonical in seen_canonical:
            continue
        seen_canonical.add(canonical)
        roots.append({"label": "external_" + safe_name(name), "remote": canonical, "kind": "external", "user_id": ""})

    if case is not None:
        atomic_json(case / "metadata" / "storage_roots.json", roots)
        atomic_json(case / "metadata" / "storage_root_probe.json", probes)
    if roots:
        for r in roots:
            logger.log(f"Readable storage root: {r['label']} -> {r['remote']}")
    else:
        logger.log("No readable shared/external storage roots discovered", "ERROR")
    return roots


def relative_remote(root: str, path: str) -> str:
    root_clean = root.rstrip("/")
    if path == root_clean:
        return ""
    prefix = root_clean + "/"
    if path.startswith(prefix):
        return path[len(prefix) :]
    # Defensive fallback; never allow an absolute path to escape the case dir.
    return path.lstrip("/")


def register_storage_file(
    db: StateDB,
    root: Dict[str, str],
    remote: str,
    *,
    map_remote: Optional[str] = None,
) -> Tuple[str, str, str]:
    """Register an acquisition source, optionally preserving a selected alias in layout."""
    key_remote = map_remote or remote
    rel = relative_remote(root["remote"], key_remote)
    proposed = str(Path("storage") / root["label"] / rel)
    local_rel = db.safe_local_rel(root["label"], key_remote, proposed)
    db.add_storage(root["label"], key_remote, local_rel)
    if remote != key_remote:
        db.add_storage_alias(root["label"], key_remote, remote)
    else:
        # A later registration may observe that a former symlink is now a regular
        # file or directory. Do not let its stale pinned target redirect repair.
        db.clear_storage_alias(root["label"], key_remote)
    status = db.storage_status(root["label"], key_remote) or "pending"
    return key_remote, local_rel, status


def queue_subtree(
    adb: Adb,
    db: StateDB,
    case: Path,
    root: Dict[str, str],
    remote_path: str,
    logger: Logger,
    *,
    label: str,
) -> List[Tuple[str, str, str]]:
    """Register one file or all files below a directory while preserving original structure."""
    # Scan/copy the resolved target so later retargeting of a selected symlink
    # cannot redirect this queued operation. Preserve the operator-selected path
    # only as the case-layout base.
    scan_path = adb.canonical_path(remote_path) or remote_path
    kind = adb.path_kind(scan_path)
    if kind == "M":
        logger.log(f"{label}: path no longer exists: {remote_path}", "WARN")
        return []
    if kind == "F":
        row = register_storage_file(db, root, scan_path, map_remote=remote_path)
        db.commit()
        return [row]
    if kind != "D":
        logger.log(f"{label}: unsupported/non-regular item skipped: {remote_path}", "WARN")
        return []

    local_base = case / "storage" / root["label"] / relative_remote(root["remote"], remote_path)
    local_base.mkdir(parents=True, exist_ok=True)
    rows: List[Tuple[str, str, str]] = []
    dir_count = 0
    file_count = 0

    def scan_err(rc: int, err: str) -> None:
        if rc != 0 or err:
            logger.log(f"{label}: subtree scan was partial (rc={rc}): {err[:500]}", "ERROR")

    def mapped_path(source: str) -> str:
        sub = relative_remote(scan_path, source)
        if not sub:
            return remote_path
        return remote_path.rstrip("/") + "/" + sub

    try:
        for d in adb.iter_find(scan_path, "d", scan_err):
            rel = relative_remote(root["remote"], mapped_path(d))
            (case / "storage" / root["label"] / rel).mkdir(parents=True, exist_ok=True)
            dir_count += 1
            if dir_count % 1000 == 0:
                progress_line(f"Scan {label}", dir_count, 0, f"directories; {file_count:,} files")
        for f in adb.iter_find(scan_path, "f", scan_err):
            rows.append(register_storage_file(db, root, f, map_remote=mapped_path(f)))
            file_count += 1
            if file_count % 500 == 0:
                db.commit()
                progress_line(f"Scan {label}", file_count, 0, Path(f).name)
        db.commit()
    except KeyboardInterrupt:
        db.commit()
        end_progress(f"Scan {label}: INTERRUPTED — {file_count:,} files registered so far")
        raise
    except Exception as exc:
        db.commit()
        logger.log(f"{label}: scan failed: {exc}", "ERROR")

    if dir_count >= 1000 or file_count >= 500:
        end_progress(f"Scan {label}: COMPLETE — {file_count:,} files, {dir_count:,} directories")
    else:
        print(f"Scan {label}: COMPLETE — {file_count:,} files, {dir_count:,} directories")
    return rows


def scan_root_catalog(adb: Adb, root: Dict[str, str], logger: Logger, display_label: str) -> List[str]:
    """Enumerate all regular files in one storage root for selective extension filtering."""
    files: List[str] = []

    def scan_err(rc: int, err: str) -> None:
        if rc != 0 or err:
            logger.log(f"Catalog scan for {root['remote']} was partial (rc={rc}): {err[:500]}", "ERROR")

    try:
        for path in adb.iter_find(root["remote"], "f", scan_err):
            files.append(path)
            if len(files) % 1000 == 0:
                progress_line(f"Scan {display_label}", len(files), 0, Path(path).name)
    except KeyboardInterrupt:
        end_progress(f"Scan {display_label}: INTERRUPTED — {len(files):,} paths seen")
        raise
    if len(files) >= 1000:
        end_progress(f"Scan {display_label}: COMPLETE — {len(files):,} files indexed for this session")
    else:
        print(f"Scan {display_label}: COMPLETE — {len(files):,} files indexed for this session")
    return files


def queue_extension_category(
    adb: Adb,
    db: StateDB,
    roots: Sequence[Dict[str, str]],
    extensions: set[str],
    logger: Logger,
    category_name: str,
    catalog_cache: Dict[str, List[str]],
) -> Dict[str, List[Tuple[str, str, str]]]:
    selected: Dict[str, List[Tuple[str, str, str]]] = {}
    for root in roots:
        label = root["label"]
        catalog = catalog_cache.get(label)
        if catalog is None:
            catalog = scan_root_catalog(adb, root, logger, f"{category_name}/{label}")
            catalog_cache[label] = catalog
        rows: List[Tuple[str, str, str]] = []
        for path in catalog:
            suffix = Path(path).suffix.lower()
            if suffix in extensions:
                rows.append(register_storage_file(db, root, path))
        db.commit()
        selected[label] = rows
        print(f"{category_name}: {label} — {len(rows):,} matching file(s)")
    return selected


def queue_named_subtrees(
    adb: Adb,
    db: StateDB,
    case: Path,
    roots: Sequence[Dict[str, str]],
    relative_candidates: Sequence[str],
    logger: Logger,
    category_name: str,
) -> Dict[str, List[Tuple[str, str, str]]]:
    selected: Dict[str, List[Tuple[str, str, str]]] = defaultdict(list)
    seen: set[Tuple[str, str]] = set()
    for root in roots:
        for rel in relative_candidates:
            remote = root["remote"].rstrip("/") + "/" + rel.strip("/")
            if not adb.readable_dir(remote):
                continue
            canonical = adb.canonical_path(remote)
            key = (root["label"], canonical)
            if key in seen:
                continue
            seen.add(key)
            rows = queue_subtree(adb, db, case, root, canonical, logger, label=f"{category_name}/{rel}")
            selected[root["label"]].extend(rows)
    return dict(selected)


def discover_storage_files(adb: Adb, db: StateDB, case: Path, root: Dict[str, str], logger: Logger) -> bool:
    label, remote_root = root["label"], root["remote"]
    local_root = case / "storage" / label
    local_root.mkdir(parents=True, exist_ok=True)

    if not adb.supports_find_print0(remote_root):
        logger.log(f"Device find(1) lacks usable -print0 for {remote_root}; will use whole-tree fallback pull", "WARN")
        return False

    logger.log(f"Indexing directories under {remote_root}")
    dir_count = 0

    def dir_err(rc: int, err: str) -> None:
        if rc != 0 or err:
            logger.log(f"Directory scan for {remote_root} was partial (rc={rc}): {err[:500]}", "ERROR")

    try:
        for d in adb.iter_find(remote_root, "d", dir_err):
            rel = relative_remote(remote_root, d)
            (local_root / rel).mkdir(parents=True, exist_ok=True)
            dir_count += 1
            if dir_count % 1000 == 0:
                progress_line(f"Index dirs {label}", dir_count, 0, Path(d).name)
    except Exception as exc:
        logger.log(f"Directory discovery failed for {remote_root}: {exc}", "ERROR")
    if dir_count >= 1000:
        end_progress(f"Index dirs {label}: {dir_count:,} found")

    logger.log(f"Indexing files under {remote_root}")
    file_count = 0

    def file_err(rc: int, err: str) -> None:
        if rc != 0 or err:
            logger.log(f"File scan for {remote_root} was partial (rc={rc}): {err[:500]}", "ERROR")

    try:
        for f in adb.iter_find(remote_root, "f", file_err):
            register_storage_file(db, root, f)
            file_count += 1
            if file_count % 1000 == 0:
                db.commit()
                progress_line(f"Index files {label}", file_count, 0, Path(f).name)
        db.commit()
    except Exception as exc:
        logger.log(f"File discovery failed for {remote_root}: {exc}", "ERROR")
        db.commit()

    if file_count >= 1000:
        end_progress(f"Index files {label}: {file_count:,} found")

    logger.log(f"Indexed {file_count:,} files and {dir_count:,} directories in {label}")
    return True


def fallback_pull_root(adb: Adb, case: Path, root: Dict[str, str], timeout: int, logger: Logger) -> None:
    label, remote = root["label"], root["remote"]
    dest = case / "storage" / label
    dest.mkdir(parents=True, exist_ok=True)
    logger.log(f"Fallback recursive pull: {remote} -> {dest}")
    # Pull contents by appending /. so the destination remains the root label.
    if sys.stdout.isatty():
        print(f"Fallback pull {label}: adb will display transfer progress where supported")
        ok, msg = adb.pull_one_live(remote.rstrip("/") + "/.", dest, timeout)
    else:
        ok, msg = adb.pull_one(remote.rstrip("/") + "/.", dest, timeout)
    if ok:
        logger.log(f"Fallback pull completed for {label}, but per-file indexing and completeness were not verified", "ERROR")
    else:
        logger.log(f"Fallback pull failed/partial for {label}: {msg[-1000:]}", "ERROR")



def promote_staged_file(staged: Path, final: Path) -> bool:
    """Atomically promote a completed pull within the case; leave partials out of final view."""
    if not staged.exists() or not staged.is_file():
        return False
    final.parent.mkdir(parents=True, exist_ok=True)
    try:
        os.replace(staged, final)
        return True
    except OSError:
        return False


def cleanup_staging(case: Path) -> None:
    root = case / ".staging"
    if root.is_dir():
        shutil.rmtree(root, ignore_errors=True)


def acquire_storage_rows(
    adb: Adb,
    db: StateDB,
    case: Path,
    root: Dict[str, str],
    rows: Sequence[Tuple[str, str, str]],
    timeout: int,
    logger: Logger,
    *,
    operation_name: Optional[str] = None,
    live: bool = False,
) -> Dict[str, int]:
    """Acquire only the supplied storage rows and update resume state."""
    label = root["label"]
    operation = operation_name or label
    # Deduplicate while preserving deterministic local-path ordering.
    unique: Dict[str, Tuple[str, str, str]] = {remote: (remote, local_rel, status) for remote, local_rel, status in rows}
    ordered = sorted(unique.values(), key=lambda x: x[1])

    pending: List[Tuple[str, str]] = []
    skipped = 0
    for remote, local_rel, status in ordered:
        local = case / local_rel
        # The row may have been queued earlier in this session; consult SQLite again
        # so a completed copy is never recopied merely because the in-memory row is stale.
        current_status = db.storage_status(label, remote) or status
        if current_status == "done" and db.verified_file(local_rel):
            skipped += 1
            continue
        pending.append((remote, local_rel))

    logger.log(f"{operation}: {len(pending):,} files pending, {skipped:,} already complete")
    if not pending:
        end_progress(f"{operation}: COMPLETE — nothing pending ({skipped:,} already present)")
        return {"copied": 0, "failed": 0, "skipped": skipped, "attempted": 0}

    groups: Dict[str, List[Tuple[str, str]]] = defaultdict(list)
    exact_name_items: List[Tuple[str, str]] = []
    for remote, local_rel in pending:
        # adb pull REMOTE... LOCAL_DIR always writes each source basename. If a
        # collision-safe or symlink-selected filename differs, force an exact pull.
        source_remote = db.storage_source(label, remote)
        if Path(local_rel).name != PurePosixPath(source_remote).name:
            exact_name_items.append((remote, local_rel))
        else:
            groups[str(Path(local_rel).parent)].append((remote, local_rel))

    completed = 0
    errors = 0
    attempted = 0
    total = len(pending)
    batch_number = 0
    total_batches = sum((len(items) + BATCH_SIZE - 1) // BATCH_SIZE for items in groups.values()) + len(exact_name_items)
    staging_root = case / ".staging" / operation.replace(" ", "-")
    cleanup_staging(case)
    staging_root.mkdir(parents=True, exist_ok=True)
    verifier = SourceVerifier(adb, logger)

    def record_copy_result(remote: str, local_rel: str, local: Path, verification: Dict[str, Optional[str]]) -> bool:
        if verification.get("status") == "verification-failed":
            # Preserve the evidence/status but do not mark the row done: a later
            # retry must replace a copy whose bytes do not match an unchanged source.
            db.remember_file(local_rel, verification)
            detail = verification.get("detail") or "source verification failed"
            db.set_storage(label, remote, "error", detail)
            logger.log(f"Verification failed for {remote}: {detail}", "WARN")
            return False
        db.set_storage(label, remote, "done", None, verification=verification)
        return True

    for parent_rel in sorted(groups):
        items = groups[parent_rel]
        for raw_batch in batched(items, BATCH_SIZE):
            batch_number += 1
            batch = list(raw_batch)
            local_parent = case / parent_rel
            stage_dir = staging_root / f"batch-{batch_number}"
            remotes = [db.storage_source(label, r) for r, _ in batch]
            extra = f"batch {batch_number}/{total_batches}: {Path(parent_rel).name or parent_rel}"
            progress_line(operation, attempted, total, extra)
            verify_states = {remote: verifier.begin(db.storage_source(label, remote)) for remote, _ in batch}

            if live and sys.stdout.isatty():
                end_progress(f"{operation}: copying batch {batch_number}/{total_batches} ({len(batch)} file(s))")
                ok, msg = adb.pull_many_live(remotes, stage_dir, timeout)
            else:
                ok, msg = adb.pull_many(remotes, stage_dir, timeout)

            retry: List[Tuple[str, str]] = []
            if ok:
                for remote, local_rel in batch:
                    local = case / local_rel
                    staged = stage_dir / PurePosixPath(db.storage_source(label, remote)).name
                    if promote_staged_file(staged, local):
                        verification = verifier.finish(verify_states.get(remote, {}), db.storage_source(label, remote), local)
                        if record_copy_result(remote, local_rel, local, verification):
                            completed += 1
                        else:
                            errors += 1
                        attempted += 1
                    else:
                        retry.append((remote, local_rel))
                db.commit()
                if retry:
                    logger.log(
                        f"{operation}: batch reported success but {len(retry)} expected files were absent; retrying individually",
                        "WARN",
                    )
            else:
                retry = batch
                logger.log(f"{operation}: batch pull failed; retrying individually: {msg[-500:]}", "WARN")

            for remote, local_rel in retry:
                local = case / local_rel
                progress_line(operation, attempted, total, f"retry: {Path(local_rel).name}")
                staged_one = staging_root / f"single-{batch_number}-{len(str(local_rel))}.part"
                pull_target = staged_one
                try:
                    pull_target.unlink()
                except FileNotFoundError:
                    pass
                if remote not in verify_states:
                    verify_states[remote] = verifier.begin(db.storage_source(label, remote))
                if live and sys.stdout.isatty():
                    end_progress(f"{operation}: copying {remote}")
                    ok1, msg1 = adb.pull_one_live(db.storage_source(label, remote), pull_target, timeout)
                else:
                    ok1, msg1 = adb.pull_one(db.storage_source(label, remote), pull_target, timeout)
                if ok1:
                    ok1 = promote_staged_file(pull_target, local)
                if ok1:
                    verification = verifier.finish(verify_states.get(remote, {}), db.storage_source(label, remote), local)
                    if record_copy_result(remote, local_rel, local, verification):
                        completed += 1
                    else:
                        errors += 1
                else:
                    err = msg1[-2000:] if msg1 else "adb pull failed"
                    db.set_storage(label, remote, "error", err)
                    errors += 1
                    logger.log(f"Could not acquire {remote}: {err[-300:]}", "WARN")
                attempted += 1
                db.commit()

            progress_line(operation, attempted, total, f"copied={completed:,} failed={errors:,}")

    # Collision-safe/renamed destinations must be copied to their exact local path.
    for remote, local_rel in exact_name_items:
        batch_number += 1
        local = case / local_rel
        progress_line(operation, attempted, total, f"exact {batch_number}/{total_batches}: {Path(local_rel).name}")
        staged_one = staging_root / f"exact-{batch_number}.part"
        pull_target = staged_one
        try:
            pull_target.unlink()
        except FileNotFoundError:
            pass
        verify_state = verifier.begin(db.storage_source(label, remote))
        if live and sys.stdout.isatty():
            end_progress(f"{operation}: copying {remote} -> {Path(local_rel).name}")
            ok1, msg1 = adb.pull_one_live(db.storage_source(label, remote), pull_target, timeout)
        else:
            ok1, msg1 = adb.pull_one(db.storage_source(label, remote), pull_target, timeout)
        if ok1:
            ok1 = promote_staged_file(pull_target, local)
        if ok1:
            verification = verifier.finish(verify_state, db.storage_source(label, remote), local)
            if record_copy_result(remote, local_rel, local, verification):
                completed += 1
            else:
                errors += 1
        else:
            err = msg1[-2000:] if msg1 else "adb pull failed"
            db.set_storage(label, remote, "error", err)
            errors += 1
            logger.log(f"Could not acquire {remote}: {err[-300:]}", "WARN")
        attempted += 1
        db.commit()
        progress_line(operation, attempted, total, f"copied={completed:,} failed={errors:,}")

    end_progress(
        f"{operation}: COMPLETE — copied={completed:,}, failed={errors:,}, skipped={skipped:,}, considered={len(ordered):,}"
    )
    cleanup_staging(case)
    logger.log(f"{operation}: acquisition pass complete; copied={completed:,}, errors={errors:,}, skipped={skipped:,}")
    return {"copied": completed, "failed": errors, "skipped": skipped, "attempted": attempted}


def acquire_storage_root(adb: Adb, db: StateDB, case: Path, root: Dict[str, str], timeout: int, logger: Logger) -> None:
    rows = db.storage_rows(root["label"])
    acquire_storage_rows(
        adb,
        db,
        case,
        root,
        rows,
        timeout,
        logger,
        operation_name=f"Shared storage {root['label']}",
        live=sys.stdout.isatty(),
    )

def parse_package_names(text: str) -> List[str]:
    packages = []
    for line in text.splitlines():
        line = line.strip()
        if line.startswith("package:"):
            # pm list packages may emit package:/path/base.apk=com.pkg when -f is used.
            payload = line[len("package:") :]
            if "=" in payload:
                pkg = payload.rsplit("=", 1)[1].split()[0]
            else:
                pkg = payload.split()[0]
            if re.fullmatch(r"[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)*", pkg):
                packages.append(pkg)
    return sorted(set(packages))


def get_packages(adb: Adb, third_party_only: bool) -> List[str]:
    cmd = "pm list packages -3" if third_party_only else "pm list packages"
    result = adb.shell(cmd, timeout=180)
    if result.returncode:
        raise RuntimeError("Android package inventory could not be read")
    return parse_package_names(result.stdout or "")


def valid_apk(path: Path) -> bool:
    try:
        with zipfile.ZipFile(path) as archive:
            return "AndroidManifest.xml" in archive.namelist() and archive.testzip() is None
    except (OSError, ValueError, RuntimeError, zipfile.BadZipFile, NotImplementedError):
        return False


def acquire_apks(adb: Adb, db: StateDB, case: Path, mode: str, timeout: int, logger: Logger,
                 *, packages: Optional[Sequence[str]] = None) -> Dict[str, Dict[str, object]]:
    if mode == "none":
        logger.log("APK acquisition disabled")
        return {}
    scoped = packages is not None
    previous = {}
    if packages is None:
        packages = get_packages(adb, mode == "third-party")
        for pkg, remote, local in db.conn.execute(
            "SELECT package_name,remote_path,local_rel FROM app_artifacts WHERE kind='apk'"
        ):
            previous.setdefault(pkg, {})[remote] = local
        packages = sorted(set(packages) | previous.keys())
    results = {}
    for index, pkg in enumerate(packages, 1):
        progress_line("APK export", index - 1, len(packages), pkg)
        files, errors = [], []
        try:
            result = adb.shell(f"pm path {shell_quote(pkg)}", timeout=60)
            paths = sorted({line[8:].strip() for line in (result.stdout or "").splitlines()
                            if line.startswith("package:/") and line.strip().endswith(".apk")})
            recorded = previous.get(pkg, {})
            if result.returncode or not paths:
                if not recorded:
                    raise RuntimeError("Android did not return installer paths for this app")
                paths = sorted(recorded)
            if len(paths) > 1 and not any(Path(remote).name == "base.apk" for remote in paths):
                errors.append("Android did not identify a base APK in the split set")
            for remote in paths:
                name = Path(remote).name
                local_rel = str(Path("apps") / "apks" / pkg / name)
                if sum(Path(other).name == name for other in paths) > 1:
                    suffix = hashlib.sha256(remote.encode()).hexdigest()[:12]
                    local_rel = str(Path(local_rel).parent / f"{Path(name).stem}-{suffix}.apk")
                local_rel = recorded.get(remote, local_rel)
                db.add_artifact("apk", pkg, remote, local_rel)
                if not scoped and db.verified_file(local_rel):
                    files.append(local_rel)
                    continue
                local = case / local_rel
                staged = local.with_suffix(".apk.partial")
                try:
                    pull = adb.pull_one_live if sys.stdout.isatty() else adb.pull_one
                    ok, detail = pull(remote, staged, timeout)
                    if not ok:
                        raise RuntimeError((detail or "ADB could not read the APK")[-500:])
                    if not valid_apk(staged):
                        raise RuntimeError("Saved APK is missing or failed ZIP validation")
                    staged.replace(local)
                    db.set_artifact("apk", pkg, remote, "done")
                    files.append(local_rel)
                except (RuntimeError, OSError, subprocess.SubprocessError) as exc:
                    db.set_artifact("apk", pkg, remote, "error", str(exc))
                    errors.append(f"{name}: {exc}")
                finally:
                    staged.unlink(missing_ok=True)
        except (RuntimeError, OSError, subprocess.SubprocessError) as exc:
            errors.append(str(exc))
        db.commit()
        if errors:
            logger.log(f"APK export for {pkg}: {'; '.join(errors)}", "ERROR")
        results[pkg] = {"status": ("partial" if files else "failed") if errors else "exported",
                        "artifacts": files, "detail": "; ".join(errors)}
        progress_line("APK export", index, len(packages), pkg)
    end_progress(f"APK export: {len(packages):,} package(s) processed")
    return results


def probe_app_data(adb: Adb, package: str) -> Dict[str, object]:
    try:
        probe = adb.run(["shell", "run-as", package, "pwd"], timeout=20, text=True, capture=True)
    except (OSError, subprocess.SubprocessError):
        return {"status": "failed", "detail": "The Android run-as check did not finish"}
    body = (probe.stderr or probe.stdout or "").strip()
    if probe.returncode == 0 and re.fullmatch(r"/data/(?:data/|user(?:_de)?/\d+/)" + re.escape(package), body):
        return {"status": "accessible", "detail": "Android allows run-as for this app"}
    low = body.lower()
    if any(word in low for word in ("not debuggable", "permission denied", "not allowed", "is not an application")):
        return {"status": "restricted", "detail": body[:500]}
    if any(word in low for word in ("unknown package", "not installed", "not found", "inaccessible")):
        return {"status": "unavailable", "detail": body[:500]}
    return {"status": "failed", "detail": body[:500] or "Android did not confirm app data access"}


def archive_debuggable_private_data(adb: Adb, case: Path, timeout: int, logger: Logger,
                                    *, packages: Optional[Sequence[str]] = None) -> Dict[str, Dict[str, object]]:
    if packages is None:
        packages = get_packages(adb, third_party_only=True)
    out_dir = case / "apps" / "debuggable_private"
    out_dir.mkdir(parents=True, exist_ok=True)
    status: Dict[str, Dict[str, object]] = {}
    logger.log(f"Testing {len(packages):,} third-party packages for Android-authorized run-as access")

    for idx, pkg in enumerate(packages, 1):
        progress_line("App data probe", idx - 1, len(packages), pkg)
        probe = probe_app_data(adb, pkg)
        if probe["status"] != "accessible":
            status[pkg] = {**probe, "accessible": False, "reason": probe["detail"]}
            progress_line("App data probe", idx, len(packages), pkg)
            continue

        tar_path = out_dir / f"{safe_name(pkg)}.tar"
        receipt = tar_path.with_suffix(".tar.complete.json")
        try:
            saved = json.loads(receipt.read_text())
            reusable = (saved.get("size") == tar_path.stat().st_size
                        and saved.get("sha256") == sha256_file(tar_path))
        except (OSError, ValueError):
            reusable = False
        if reusable:
            status[pkg] = {"accessible": True, "archived": True, "path": str(tar_path.relative_to(case)), "resumed": True}
            progress_line("App data probe", idx, len(packages), f"{pkg} (verified archive)")
            continue
        receipt.unlink(missing_ok=True)
        partial_path = tar_path.with_suffix(".tar.partial")
        if tar_path.exists():
            # An old archive without a valid success receipt must not look final.
            tar_path.replace(partial_path)

        logger.log(f"run-as permitted for {pkg}; archiving its private app directory")
        try:
            rc, err = run_stream_to_file_with_progress(
                adb.prefix + ["exec-out", "run-as", pkg, "tar", "-cf", "-", "."],
                partial_path,
                label=f"App data archive {pkg}",
                timeout=timeout,
            )
        except subprocess.TimeoutExpired:
            rc, err = 124, f"archive timed out after {timeout}s"
        valid = False
        has_files = False
        if rc == 0 and partial_path.exists() and partial_path.stat().st_size > 0:
            try:
                # Stream every member and payload; a readable first header is insufficient.
                with tarfile.open(partial_path, "r|*") as tf:
                    for member in tf:
                        if member.isfile():
                            has_files = True
                            fp = tf.extractfile(member)
                            if fp is not None:
                                while fp.read(HASH_CHUNK):
                                    pass
                valid = True
            except Exception as exc:
                err = f"Archive validation failed: {exc}; {err}".strip()
        if valid and has_files:
            partial_path.replace(tar_path)
            atomic_json(receipt, {"size": tar_path.stat().st_size, "sha256": sha256_file(tar_path)})
            status[pkg] = {"accessible": True, "archived": True, "path": str(tar_path.relative_to(case))}
        else:
            try:
                partial_path.unlink(missing_ok=True)
            except Exception:
                pass
            if valid:
                status[pkg] = {"status": "empty", "accessible": True, "archived": False,
                               "reason": "The archive contained no regular files"}
            else:
                status[pkg] = {"status": "failed", "accessible": True, "archived": False,
                               "reason": err or f"Android did not produce a readable archive (exit {rc})"}
                logger.log(f"Private archive failed for {pkg}: {status[pkg]['reason']}", "ERROR")

        if idx % 50 == 0:
            atomic_json(out_dir / "status.json", status)
        progress_line("App data probe", idx, len(packages), pkg)

    atomic_json(out_dir / "status.json", status)
    successful = sum(1 for v in status.values() if v.get("archived"))
    end_progress(f"App data probe: COMPLETE — {successful} package(s) archived through Android run-as")
    logger.log(f"Private app-data pass complete: {successful} package(s) archived through run-as; other release apps remain sandboxed")


    return status


PROVIDER_QUERIES = {
    "call_log": "content query --uri content://call_log/calls",
    "sms": "content query --uri content://sms/",
    "mms": "content query --uri content://mms/",
    "contacts_phones": "content query --uri content://com.android.contacts/data/phones",
    "calendar_events": "content query --uri content://com.android.calendar/events",
}


def export_content_providers(adb: Adb, case: Path, logger: Logger, *,
                             categories: Optional[Sequence[str]] = None) -> Dict[str, Dict[str, object]]:
    out_dir = case / "providers"
    categories = list(PROVIDER_QUERIES if categories is None else categories)
    status = {}
    try:
        previous = json.loads((out_dir / "status.json").read_text())
        if isinstance(previous, dict):
            status = previous
    except (OSError, ValueError):
        pass
    results = {}
    for idx, name in enumerate(categories, 1):
        progress_line("Android exports", idx - 1, len(categories), name)
        try:
            response = adb.shell(PROVIDER_QUERIES[name], timeout=180)
            body = (response.stdout or "").strip()
            error = (response.stderr or "").strip()
            combined = (body + "\n" + error).lower()
            if any(marker in combined for marker in ("permission denial", "permission denied", "securityexception", "not allowed")):
                state, detail = "restricted", "Android denied the shell permission to read this category"
            elif any(marker in combined for marker in ("unknown uri", "no content provider", "could not find provider", "failed to find provider", "unknown authority")):
                state, detail = "unavailable", "This Android build did not expose a supported provider"
            elif response.returncode or error or "exception" in combined or "error while accessing provider" in combined:
                state, detail = "failed", "The provider query did not finish successfully"
            elif not body or body.casefold().rstrip(".") == "no result found":
                state, detail = "empty", "The provider returned no rows"
            elif re.match(r"^Row: \d+ ", body):
                state, detail = "exported", ""
            else:
                state, detail = "failed", "The provider returned an unrecognized response"
            result = {"status": state, "detail": detail, "ok": state in {"exported", "empty"},
                      "returncode": response.returncode}
            if state == "exported":
                path = out_dir / f"{name}.txt"
                write_text(path, body + "\n")
                result.update(bytes=path.stat().st_size, artifacts=[str(path.relative_to(case))])
        except (OSError, subprocess.SubprocessError) as exc:
            result = {"status": "failed", "detail": str(exc), "ok": False}
        if not result.get("ok"):
            logger.log(f"Provider {name}: {result['detail']}", "ERROR")
        results[name] = status[name] = result
        atomic_json(out_dir / "status.json", status)
        progress_line("Android exports", idx, len(categories), name)
    end_progress()
    return results


def run_bugreport(adb: Adb, case: Path, timeout: int, logger: Logger) -> Dict[str, object]:
    dest = case / "bugreport"
    dest.mkdir(parents=True, exist_ok=True)
    before = {path.name for path in dest.iterdir()}
    logger.log("Generating Android diagnostics. The report may contain sensitive data")
    try:
        rc = run_cancellable_passthrough(adb.prefix + ["bugreport", str(dest)], timeout=timeout)
        if rc:
            raise RuntimeError(f"ADB could not collect a report (exit {rc})")
        for path in sorted(dest.iterdir()):
            if path.name in before or not path.is_file() or path.is_symlink() or path.suffix.lower() != ".zip":
                continue
            with zipfile.ZipFile(path) as report:
                if any(Path(name).name.startswith("bugreport") and name.endswith(".txt")
                       and report.getinfo(name).file_size > 0 for name in report.namelist()) and report.testzip() is None:
                    return {"status": "exported", "artifacts": [str(path.relative_to(case))]}
        raise RuntimeError("Android did not save a readable ZIP containing a bug report")
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError, zipfile.BadZipFile) as exc:
        logger.log(f"Bug report failed: {exc}", "ERROR")
        return {"status": "failed", "detail": str(exc)}


def launch_scrcpy(serial: str, case: Path, logger: Logger) -> Optional[subprocess.Popen]:
    scrcpy = shutil.which("scrcpy")
    if not scrcpy:
        logger.log("--scrcpy requested but scrcpy is not installed/found in PATH", "WARN")
        return None
    log_path = case / "logs" / "scrcpy.log"
    log_path.parent.mkdir(parents=True, exist_ok=True)
    fp = log_path.open("ab", buffering=0)
    logger.log("Launching scrcpy for interactive, owner-authorized access; acquisition continues independently")
    try:
        proc = subprocess.Popen([scrcpy, "-s", serial], stdout=fp, stderr=subprocess.STDOUT, start_new_session=True)
        return proc
    except Exception as exc:
        fp.close()
        logger.log(f"Could not launch scrcpy: {exc}", "WARN")
        return None


def generate_hash_manifest(case: Path, logger: Logger) -> Tuple[int, int]:
    manifest_dir = case / "manifests"
    manifest_dir.mkdir(parents=True, exist_ok=True)
    csv_path = manifest_dir / "files.csv"
    sums_path = manifest_dir / "SHA256SUMS.txt"

    roots_to_hash = ["storage", "apps", "providers", "metadata", "bugreport"]
    files: List[Path] = []
    for root_name in roots_to_hash:
        root = case / root_name
        if root.exists():
            files.extend(p for p in root.rglob("*") if p.is_file() and not p.name.endswith(".partial"))
    files = sorted(set(files), key=lambda p: str(p.relative_to(case)))

    logger.log(f"Hashing {len(files):,} acquired files with SHA-256")
    total_bytes = 0
    with csv_path.open("w", newline="", encoding="utf-8") as csv_fp, sums_path.open("w", encoding="utf-8") as sum_fp:
        writer = csv.writer(csv_fp)
        writer.writerow(["relative_path", "size_bytes", "mtime_local", "sha256"])
        for i, path in enumerate(files, 1):
            progress_line("SHA-256", i - 1, len(files), str(path.relative_to(case)))
            try:
                stat = path.stat()
                digest = sha256_file(path)
                rel = str(path.relative_to(case))
                writer.writerow([rel, stat.st_size, int(stat.st_mtime), digest])
                sum_fp.write(f"{digest}  {rel}\n")
                total_bytes += stat.st_size
            except Exception as exc:
                raise RuntimeError(f"Could not hash {path}: {exc}") from exc
            progress_line("SHA-256", i, len(files), str(path.relative_to(case)))
    end_progress(f"SHA-256: COMPLETE — {len(files):,} files, {human_bytes(total_bytes)}")
    logger.log(f"Hash manifest complete: {len(files):,} files, {total_bytes / (1024**3):.2f} GiB")
    return len(files), total_bytes


def write_failures_report(db: StateDB, case: Path, logger: Optional[Logger] = None) -> int:
    failures = db.failures()
    if logger is not None:
        failures.extend(("operation", "", "", issue) for issue in logger.issues)
    path = case / "reports" / "failures.csv"
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as fp:
        writer = csv.writer(fp)
        writer.writerow(["category", "remote_path", "local_path", "error"])
        writer.writerows(failures)
    return len(failures)


def write_storage_path_map(db: StateDB, case: Path) -> int:
    """Record source Android paths and their exact local destinations/status."""
    rows = db.storage_path_map()
    path = case / "manifests" / "remote_to_local.csv"
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as fp:
        writer = csv.writer(fp)
        writer.writerow(["storage_root", "remote_android_path", "local_relative_path", "status"])
        writer.writerows(rows)
    return len(rows)


def case_identity(adb: Adb) -> Dict[str, str]:
    return {
        "adb_serial": adb.serial,
        "manufacturer": adb.getprop("ro.product.manufacturer"),
        "model": adb.getprop("ro.product.model"),
        "device": adb.getprop("ro.product.device"),
        "android_version": adb.getprop("ro.build.version.release"),
        "sdk": adb.getprop("ro.build.version.sdk"),
        "build_fingerprint": adb.getprop("ro.build.fingerprint"),
        "ro_serialno": adb.getprop("ro.serialno"),
    }


def make_case_dir(base: Path, identity: Dict[str, str], case_name: Optional[str]) -> Path:
    stamp = dt.datetime.now().strftime("%Y%m%d_%H%M%S")
    if case_name:
        name = safe_name(case_name)
    else:
        mfr = safe_name(identity.get("manufacturer", "android"), "android")
        model = safe_name(identity.get("model", "device"), "device")
        serial = safe_name(identity.get("ro_serialno") or identity.get("adb_serial", "unknown"), "unknown")
        name = f"{mfr}_{model}_{serial}_{stamp}"
    return base.expanduser().resolve() / name


def compare_resume_identity(existing: Dict[str, object], current: Dict[str, str]) -> List[str]:
    mismatches = []
    old = existing.get("device_identity") if isinstance(existing, dict) else None
    if not isinstance(old, dict):
        return mismatches
    for key in ["build_fingerprint", "ro_serialno", "model"]:
        ov = str(old.get(key, ""))
        nv = str(current.get(key, ""))
        if ov and nv and ov != nv:
            mismatches.append(f"{key}: existing={ov!r}, current={nv!r}")
    return mismatches


def write_summary(
    case: Path,
    identity: Dict[str, str],
    db: StateDB,
    provider_status: Dict[str, Dict[str, object]],
    hash_count: Optional[int],
    hash_bytes: Optional[int],
    failures: int,
    started: str,
    completed: str,
) -> None:
    counts = db.counts()
    provider_lines = []
    for name, info in provider_status.items():
        provider_lines.append(f"  - {name}: {'readable/exported' if info.get('ok') else 'not available/denied'}")
    if not provider_lines:
        provider_lines = ["  - provider export was disabled"]

    text = f"""ANDROID RESCUE ACQUISITION SUMMARY
==================================
Tool version: {VERSION}
Started:      {started}
Completed:    {completed}

DEVICE
------
Manufacturer: {identity.get('manufacturer','')}
Model:        {identity.get('model','')}
Android:      {identity.get('android_version','')} (SDK {identity.get('sdk','')})
ADB serial:   {identity.get('adb_serial','')}
Build:        {identity.get('build_fingerprint','')}

RESULTS
-------
Storage files complete: {counts.get('storage_done', 0):,}
Storage files failed:   {counts.get('storage_error', 0):,}
Storage files pending:  {counts.get('storage_pending', 0):,}
App artifacts complete: {counts.get('app_done', 0):,}
App artifacts failed:   {counts.get('app_error', 0):,}
Recorded failures:      {failures:,}
Hashed files:           {(f'{hash_count:,}' if hash_count is not None else 'hashing disabled')}
Hashed bytes:           {(f'{hash_bytes / (1024**3):.2f} GiB' if hash_bytes is not None else 'hashing disabled')}
Source verified:        {db.verification_counts().get('source-verified', 0):,}
Source changed:         {db.verification_counts().get('source-changed', 0):,}
Verification failed:    {db.verification_counts().get('verification-failed', 0):,}
Source hash unavailable:{db.verification_counts().get('source-unavailable', 0):,}
Locally verified only:  {db.verification_counts().get('locally-verified', 0):,}

CONTENT PROVIDERS (best effort; varies by Android/OEM policy)
----------------------------------------------------------
{os.linesep.join(provider_lines)}

IMPORTANT LIMITATIONS
---------------------
- This is an ADB-readable rescue/acquisition, not a bit-for-bit physical image.
- Normal release-app private data under /data/user/* or /data/data/* is sandboxed.
- apps/debuggable_private contains data only where Android itself permitted `run-as`.
- Private Space, Secure Folder, encrypted vaults, screen locks, and vault passwords are not bypassed.
- Hardware-backed Android Keystore secrets generally cannot be cloned into an emulator.
- A file copied from an encrypted/private app does not guarantee that the app can decrypt it on another device.
- Keep the source phone until critical rescued data has been opened and verified elsewhere.
- The acquisition is live: files may change while the phone is in use; this is not a frozen forensic snapshot.

LAYOUT
------
storage/                    Readable shared/emulated/removable storage
apps/apks/                  APK and split APK files selected for preservation
apps/debuggable_private/    Private app archives only when Android run-as allowed access
providers/                  Best-effort call/SMS/MMS/contacts/calendar provider exports
metadata/                   Device, package, user/profile, settings and storage metadata
manifests/                  SHA-256 integrity manifests
reports/failures.csv        Items that could not be acquired
logs/acquisition.log        Acquisition log
.state/rescue.sqlite3       Resume state (local bookkeeping only)

For owner-authorized protected content, use scrcpy to open the relevant app/profile,
use its legitimate export/move/share function, then rerun this tool with --resume so
newly exported files are discovered and acquired.
"""
    write_text(case / "reports" / "SUMMARY.txt", text)


def choose_mode(requested: Optional[str]) -> str:
    if requested:
        return requested
    if not sys.stdin.isatty():
        return "auto"
    print(
        textwrap.dedent(
            """
            ACQUISITION MODE
              1. Auto Fetch Everything
                 Comprehensive pass: shared/removable storage, APKs, Android-authorized
                 debuggable app data, provider exports, metadata, bugreport and hashes.

              2. Priority / Selective Fetch
                 Choose what to rescue first. Return to the menu after each operation.
                 Ideal when battery, device stability, or available time is limited.
            """
        ).strip()
    )
    while True:
        choice = input("Select mode [1/2]: ").strip().lower()
        if choice in {"1", "auto", "a"}:
            return "auto"
        if choice in {"2", "selective", "priority", "s"}:
            return "selective"


def acquire_selected_map(
    adb: Adb,
    db: StateDB,
    case: Path,
    roots: Sequence[Dict[str, str]],
    selected: Dict[str, List[Tuple[str, str, str]]],
    timeout: int,
    logger: Logger,
    operation_name: str,
) -> Dict[str, int]:
    root_by_label = {r["label"]: r for r in roots}
    totals = {"copied": 0, "failed": 0, "skipped": 0, "attempted": 0}
    total_candidates = sum(len(rows) for rows in selected.values())
    if total_candidates == 0:
        print(f"{operation_name}: nothing matching was found in ADB-readable storage.")
        return totals
    print(f"{operation_name}: {total_candidates:,} file(s) selected across {len(selected)} storage root(s).")
    for label, rows in selected.items():
        root = root_by_label.get(label)
        if not root or not rows:
            continue
        result = acquire_storage_rows(
            adb,
            db,
            case,
            root,
            rows,
            timeout,
            logger,
            operation_name=f"{operation_name}/{label}",
            live=sys.stdout.isatty(),
        )
        for key in totals:
            totals[key] += result.get(key, 0)
    print(
        f"{operation_name}: DONE — copied={totals['copied']:,}, failed={totals['failed']:,}, "
        f"already complete={totals['skipped']:,}."
    )
    return totals


def manual_browser(
    adb: Adb,
    db: StateDB,
    case: Path,
    roots: Sequence[Dict[str, str]],
    timeout: int,
    logger: Logger,
) -> None:
    if not roots:
        print("No ADB-readable storage roots are available.")
        return

    if len(roots) == 1:
        root = roots[0]
    else:
        print("\nStorage roots:")
        for idx, item in enumerate(roots, 1):
            print(f"  {idx}. {item['label']}: {item['remote']}")
        while True:
            raw = input("Choose storage root (or q): ").strip().lower()
            if raw == "q":
                return
            if raw.isdigit() and 1 <= int(raw) <= len(roots):
                root = roots[int(raw) - 1]
                break

    root_path = root["remote"].rstrip("/") or "/"
    current = root_path
    page = 0
    page_size = 30

    def list_current() -> List[str]:
        errors: List[str] = []
        sys.stdout.write(f"\rReading {current} ...\033[K")
        sys.stdout.flush()

        def sink(rc: int, err: str) -> None:
            if rc != 0 or err:
                errors.append(err or f"find returned {rc}")

        entries = list(adb.iter_shallow(current, sink))
        entries.sort(key=lambda x: Path(x).name.casefold())
        sys.stdout.write(f"\rRead {len(entries):,} item(s) from {current}\033[K\n")
        sys.stdout.flush()
        if errors:
            logger.log(f"Browser listing for {current} was partial: {errors[-1][:500]}", "ERROR")
        return entries

    while True:
        try:
            entries = list_current()
            max_page = max(0, (len(entries) - 1) // page_size)
            page = min(page, max_page)
            start = page * page_size
            visible = entries[start : start + page_size]
            print("\n" + "=" * 78)
            print(f"PHONE STORAGE BROWSER  [{root['label']}]")
            print(f"Path: {current}")
            print(f"Entries: {len(entries):,}   Page: {page + 1}/{max_page + 1}")
            print("-" * 78)
            for offset, remote in enumerate(visible, start + 1):
                kind = adb.path_kind(remote)
                marker = "/" if kind == "D" else ""
                size_text = ""
                if kind == "F":
                    size = adb.file_size(remote)
                    if size is not None:
                        size_text = f"  [{human_bytes(size)}]"
                print(f"{offset:>4}. {Path(remote).name}{marker}{size_text}")
            print("-" * 78)
            print("Enter N = open directory / copy file")
            print("c N     = copy that file or whole directory")
            print("c .     = copy current directory")
            print("..      = parent directory   n/p = next/previous page   r = refresh")
            print("q       = leave browser")
            raw = input("browser> ").strip()
            if not raw:
                continue
            low = raw.lower()
            if low == "q":
                return
            if low == "n":
                if page < max_page:
                    page += 1
                continue
            if low == "p":
                if page > 0:
                    page -= 1
                continue
            if low == "r":
                continue
            if low == "..":
                if current != root_path:
                    parent = str(PurePosixPath(current).parent)
                    if parent == "." or not parent.startswith(root_path):
                        parent = root_path
                    current = parent
                    page = 0
                continue

            copy_target: Optional[str] = None
            if low == "c .":
                copy_target = current
            elif low.startswith("c "):
                token = low[2:].strip()
                if token.isdigit() and 1 <= int(token) <= len(entries):
                    copy_target = entries[int(token) - 1]
                else:
                    print("Invalid item number.")
                    continue
            elif low.isdigit() and 1 <= int(low) <= len(entries):
                chosen = entries[int(low) - 1]
                kind = adb.path_kind(chosen)
                if kind == "D":
                    current = chosen.rstrip("/")
                    page = 0
                    continue
                if kind == "F":
                    copy_target = chosen
                else:
                    print("That item is not a regular file or readable directory.")
                    continue
            else:
                print("Unknown command.")
                continue

            if copy_target:
                print(f"\nSelected for copy: {copy_target}")
                rows = queue_subtree(
                    adb,
                    db,
                    case,
                    root,
                    copy_target,
                    logger,
                    label=f"manual:{Path(copy_target).name or root['label']}",
                )
                if not rows:
                    print("Nothing copyable was found at that path.")
                    continue
                acquire_storage_rows(
                    adb,
                    db,
                    case,
                    root,
                    rows,
                    timeout,
                    logger,
                    operation_name=f"Manual copy {Path(copy_target).name or root['label']}",
                    live=True,
                )
                print(f"Manual copy completed. Saved under: {case / 'storage' / root['label']}")
        except KeyboardInterrupt:
            db.commit()
            print("\nCurrent browser/copy operation interrupted safely. Partial completed files remain resumable.")
            continue
        except EOFError:
            return


def selective_menu(
    adb: Adb,
    db: StateDB,
    case: Path,
    roots: Sequence[Dict[str, str]],
    timeout: int,
    logger: Logger,
    provider_status: Dict[str, Dict[str, object]],
    scrcpy_proc: Optional[subprocess.Popen],
) -> Tuple[Dict[str, Dict[str, object]], Optional[subprocess.Popen], Optional[int], Optional[int]]:
    catalog_cache: Dict[str, List[str]] = {}
    last_hash_count: Optional[int] = None
    last_hash_bytes: Optional[int] = None

    app_media_candidates = [
        "Android/media",
        "WhatsApp",
        "Telegram",
        "Signal",
        "Viber",
        "LINE",
        "Kik",
        "WeChat",
    ]
    download_candidates = ["Download", "Downloads"]

    while True:
        counts = db.counts()
        print(
            textwrap.dedent(
                f"""
                \nPRIORITY / SELECTIVE FETCH
                Case: {case}
                Completed storage files: {counts.get('storage_done', 0):,}   Failed: {counts.get('storage_error', 0):,}

                  1. Photos / images
                  2. Videos
                  3. Audio / music / voice recordings
                  4. Documents / text / spreadsheets / presentations
                  5. Downloads folder(s)
                  6. Messaging & app media (Android/media + common messenger folders)
                  7. Backups / archives / shared-storage databases
                  8. Installed APKs and split APKs
                  9. Private app data where Android explicitly permits run-as
                 10. Call logs / SMS / MMS / Contacts / Calendar (best effort)
                 11. Device metadata / package / user / settings inventories
                 12. Android bugreport
                 13. ALL ADB-readable shared/removable storage
                 14. Manually navigate device storage

                 S. Launch scrcpy
                 H. Generate/refresh SHA-256 manifests now
                 R. Refresh selective file catalog (use after exporting new files)
                 F. Finish selective session

                Ctrl-C interrupts the current operation and returns here where possible.
                """
            ).strip()
        )
        try:
            choice = input("Select what to fetch: ").strip().lower()
        except KeyboardInterrupt:
            print("\nUse F to finish cleanly, or select another item.")
            continue
        except EOFError:
            choice = "f"

        try:
            if choice == "1":
                selected = queue_extension_category(adb, db, roots, IMAGE_EXTENSIONS, logger, "Photos", catalog_cache)
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Photos")
            elif choice == "2":
                selected = queue_extension_category(adb, db, roots, VIDEO_EXTENSIONS, logger, "Videos", catalog_cache)
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Videos")
            elif choice == "3":
                selected = queue_extension_category(adb, db, roots, AUDIO_EXTENSIONS, logger, "Audio", catalog_cache)
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Audio")
            elif choice == "4":
                selected = queue_extension_category(adb, db, roots, DOCUMENT_EXTENSIONS, logger, "Documents", catalog_cache)
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Documents")
            elif choice == "5":
                selected = queue_named_subtrees(adb, db, case, roots, download_candidates, logger, "Downloads")
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Downloads")
            elif choice == "6":
                selected = queue_named_subtrees(adb, db, case, roots, app_media_candidates, logger, "App media")
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "App media")
            elif choice == "7":
                selected = queue_extension_category(
                    adb, db, roots, BACKUP_ARCHIVE_EXTENSIONS, logger, "Backups/archives", catalog_cache
                )
                acquire_selected_map(adb, db, case, roots, selected, timeout, logger, "Backups/archives")
            elif choice == "8":
                acquire_apks(adb, db, case, "all", timeout, logger)
            elif choice == "9":
                archive_debuggable_private_data(adb, case, timeout, logger)
            elif choice == "10":
                provider_status.update(export_content_providers(adb, case, logger))
            elif choice == "11":
                collect_metadata(adb, case, logger)
            elif choice == "12":
                run_bugreport(adb, case, timeout, logger)
            elif choice == "13":
                for root in roots:
                    indexed = discover_storage_files(adb, db, case, root, logger)
                    if indexed:
                        acquire_storage_root(adb, db, case, root, timeout, logger)
                    else:
                        fallback_pull_root(adb, case, root, timeout, logger)
            elif choice == "14":
                manual_browser(adb, db, case, roots, timeout, logger)
            elif choice == "s":
                if scrcpy_proc is not None and scrcpy_proc.poll() is None:
                    print("scrcpy is already running.")
                else:
                    scrcpy_proc = launch_scrcpy(adb.serial, case, logger)
            elif choice == "h":
                last_hash_count, last_hash_bytes = generate_hash_manifest(case, logger)
            elif choice == "r":
                catalog_cache.clear()
                print("Selective file catalog cleared. The next Photos/Videos/Audio/Documents/Backups choice will rescan the phone.")
            elif choice == "f":
                return provider_status, scrcpy_proc, last_hash_count, last_hash_bytes
            else:
                print("Invalid selection.")
        except KeyboardInterrupt:
            db.commit()
            print("\nOperation interrupted safely. Completed files remain recorded; returning to the selective menu.")
        except Exception as exc:
            logger.log(f"Selective operation failed: {exc}", "ERROR")
            print(f"Operation failed: {exc}\nReturning to the menu; other rescue options remain available.")


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(
        formatter_class=argparse.RawDescriptionHelpFormatter,
        description="Read-only Android rescue/acquisition over ADB for macOS.",
        epilog=textwrap.dedent(
            """
            Examples:
              python3 android_rescue.py --scrcpy
              python3 android_rescue.py --mode auto --serial 192.168.1.20:40211 --scrcpy
              python3 android_rescue.py --mode selective --serial 192.168.1.20:40211 --scrcpy
              python3 android_rescue.py --pair 192.168.1.20:37123 --connect 192.168.1.20:40211
              python3 android_rescue.py --resume ~/AndroidRescue/MyPhone_20260913_101500 --mode selective

            Wireless pairing ports and connection ports shown by Android may differ.
            This tool does not require internet access; ADB and the Mac only need network reachability.
            """
        ),
    )
    p.add_argument("--serial", help="ADB device serial, e.g. 192.168.1.20:40211")
    p.add_argument("--mode", choices=["auto", "selective"], help="Acquisition mode; if omitted an interactive menu is shown")
    p.add_argument("--pair", metavar="HOST:PORT", help="Run `adb pair` first; pairing code is requested interactively by adb")
    p.add_argument("--connect", metavar="HOST:PORT", help="Run `adb connect HOST:PORT` before selecting the device")
    p.add_argument("--output", default="~/AndroidRescue", help="Base directory for new cases (default: ~/AndroidRescue)")
    p.add_argument("--case-name", help="Optional name for a new acquisition directory")
    p.add_argument("--resume", type=Path, help="Resume/re-scan an existing acquisition directory")
    p.add_argument("--force-resume", action="store_true", help="Resume even if stored device identity does not match")
    p.add_argument("--authorized", action="store_true", help=argparse.SUPPRESS)
    p.add_argument("--scrcpy", action="store_true", help="Launch scrcpy while the acquisition runs")
    p.add_argument("--apk-mode", choices=["none", "third-party", "all"], default="all", help="APK preservation mode (default: all)")
    p.add_argument("--no-debuggable-data", action="store_true", help="Do not attempt run-as archives for debuggable third-party apps")
    p.add_argument("--no-providers", action="store_true", help="Do not attempt call/SMS/MMS/contacts/calendar content-provider exports")
    p.add_argument(
        "--bugreport",
        action="store_true",
        help="Force a bugreport at the end of Selective mode; Auto mode already includes one unless --no-bugreport",
    )
    p.add_argument("--no-bugreport", action="store_true", help="Skip bugreport in Auto Fetch Everything mode")
    p.add_argument("--no-hash", action="store_true", help="Skip SHA-256 manifests")
    p.add_argument("--pull-timeout", type=int, default=3600, help="Seconds allowed for each ADB pull/archive operation (default: 3600)")
    p.add_argument("--version", action="version", version=f"%(prog)s {VERSION}")
    return p.parse_args()


def main() -> int:
    args = parse_args()
    started = now_iso()
    if args.bugreport and args.no_bugreport:
        raise RuntimeError("Use either --bugreport or --no-bugreport, not both.")

    adb_bin = require_program("adb")
    adb_global(adb_bin, ["start-server"], timeout=30)

    if args.pair:
        if not sys.stdin.isatty():
            raise RuntimeError("--pair requires an interactive terminal so adb can request the pairing code.")
        print(f"Pairing with {args.pair} ...")
        rc = subprocess.call([adb_bin, "pair", args.pair])
        if rc != 0:
            raise RuntimeError("adb pair failed")

    if args.connect:
        p = adb_global(adb_bin, ["connect", args.connect], timeout=30)
        print((p.stdout or p.stderr or "").strip())
        if p.returncode != 0 or "failed" in (p.stdout or "").lower():
            raise RuntimeError(f"adb connect failed for {args.connect}")

    requested_serial = args.serial or args.connect
    serial = choose_device(adb_bin, requested_serial)

    temp_dir = Path(tempfile.mkdtemp(prefix="android_rescue_"))
    temp_logger = Logger(temp_dir / "acquisition.log")
    adb_temp = Adb(adb_bin, serial, temp_logger)
    identity = case_identity(adb_temp)

    if args.resume:
        case = args.resume.expanduser().resolve()
        if not case.exists() or not case.is_dir():
            raise RuntimeError(f"Resume directory does not exist: {case}")
    else:
        case = make_case_dir(Path(args.output), identity, args.case_name)
        case.mkdir(parents=True, exist_ok=False)

    temp_logger.close()
    shutil.rmtree(temp_dir, ignore_errors=True)
    logger = Logger(case / "logs" / "acquisition.log")
    adb = Adb(adb_bin, serial, logger)
    db = StateDB(case / ".state" / "rescue.sqlite3")

    acquisition_path = case / "metadata" / "acquisition.json"
    existing: Dict[str, object] = {}
    if acquisition_path.exists():
        try:
            existing = json.loads(acquisition_path.read_text(encoding="utf-8"))
        except Exception:
            existing = {}
    if args.resume:
        mismatches = compare_resume_identity(existing, identity)
        if mismatches and not args.force_resume:
            raise RuntimeError(
                "Resume safety check found a different device/build:\n  "
                + "\n  ".join(mismatches)
                + "\nUse --force-resume only if this is intentional."
            )

    mode = choose_mode(args.mode)
    acquisition_meta = {
        "tool": "android_rescue.py",
        "tool_version": VERSION,
        "started": existing.get("started", started),
        "last_run_started": started,
        "status": "running",
        "mode": mode,
        "device_identity": identity,
        "options": {
            "apk_mode": args.apk_mode,
            "debuggable_data": not args.no_debuggable_data,
            "providers": not args.no_providers,
            "bugreport_forced": args.bugreport,
            "bugreport_skipped_in_auto": args.no_bugreport,
            "hash": not args.no_hash,
            "scrcpy": args.scrcpy,
        },
        "safety": "Read/query/pull only toward the source, except interactive actions the authorized operator performs manually through scrcpy.",
    }
    atomic_json(acquisition_path, acquisition_meta)

    logger.log(f"Android Rescue v{VERSION}")
    logger.log(f"Mode: {mode}")
    logger.log(f"Device: {identity.get('manufacturer')} {identity.get('model')} / {serial}")
    logger.log(f"Case directory: {case}")
    logger.log("Source policy: read/query/pull only; no rooting, deletion, app clearing, remounting, or lock/vault bypass")

    scrcpy_proc: Optional[subprocess.Popen] = None
    provider_status: Dict[str, Dict[str, object]] = {}
    provider_status_path = case / "providers" / "status.json"
    if provider_status_path.exists():
        try:
            raw_status = json.loads(provider_status_path.read_text(encoding="utf-8"))
            if isinstance(raw_status, dict):
                provider_status = raw_status
        except Exception:
            pass
    hash_count: Optional[int] = None
    hash_bytes: Optional[int] = None
    do_hash = not args.no_hash

    def handle_signal(signum, _frame):
        logger.log(f"Received signal {signum}; committing local resume state", "WARN")
        try:
            db.commit()
        except Exception:
            pass
        raise KeyboardInterrupt

    signal.signal(signal.SIGINT, handle_signal)
    signal.signal(signal.SIGTERM, handle_signal)

    try:
        if args.scrcpy:
            scrcpy_proc = launch_scrcpy(serial, case, logger)

        if mode == "auto":
            print("\nAUTO FETCH EVERYTHING — starting comprehensive acquisition. Ctrl-C stops safely and leaves a resumable case.\n")
            collect_metadata(adb, case, logger)
            roots = discover_storage_roots(adb, case, logger)

            for root in roots:
                indexed = discover_storage_files(adb, db, case, root, logger)
                if indexed:
                    acquire_storage_root(adb, db, case, root, args.pull_timeout, logger)
                else:
                    fallback_pull_root(adb, case, root, args.pull_timeout, logger)

            acquire_apks(adb, db, case, args.apk_mode, args.pull_timeout, logger)

            if not args.no_debuggable_data:
                archive_debuggable_private_data(adb, case, args.pull_timeout, logger)
            else:
                logger.log("Android-authorized run-as app-data archive pass disabled by --no-debuggable-data")

            if not args.no_providers:
                provider_status = export_content_providers(adb, case, logger)
            else:
                logger.log("Content-provider export pass disabled by --no-providers")

            if not args.no_bugreport:
                run_bugreport(adb, case, args.pull_timeout, logger)
            else:
                logger.log("Bugreport skipped by --no-bugreport")

        else:
            print("\nPRIORITY MODE — discovering readable storage roots only; no bulk copy has started yet.\n")
            roots = discover_storage_roots(adb, case, logger)
            provider_status, scrcpy_proc, menu_hash_count, menu_hash_bytes = selective_menu(
                adb,
                db,
                case,
                roots,
                args.pull_timeout,
                logger,
                provider_status,
                scrcpy_proc,
            )
            if menu_hash_count is not None:
                hash_count, hash_bytes = menu_hash_count, menu_hash_bytes

            if args.bugreport:
                run_bugreport(adb, case, args.pull_timeout, logger)

            if not args.no_hash:
                do_hash = True
                if sys.stdin.isatty():
                    try:
                        answer = input("Generate/refresh final SHA-256 manifests before finishing? [Y/n]: ").strip().lower()
                        do_hash = answer not in {"n", "no"}
                    except KeyboardInterrupt:
                        print("\nFinal hashing skipped.")
                        do_hash = False
                if not do_hash:
                    logger.log("Final hashing skipped at operator request")

        write_storage_path_map(db, case)
        write_source_verification_report(db, case)
        failures = write_failures_report(db, case, logger)
        completed = now_iso()
        write_summary(
            case,
            identity,
            db,
            provider_status,
            hash_count,
            hash_bytes,
            failures,
            str(acquisition_meta["started"]),
            completed,
        )
        counts = db.counts()
        pending = counts.get("storage_pending", 0) + counts.get("app_pending", 0)
        if mode == "auto":
            final_status = "complete_with_errors" if failures or pending else "complete"
        else:
            final_status = "selective_complete_with_open_items" if failures or pending else "selective_complete"
        acquisition_meta["status"] = final_status
        acquisition_meta["completed"] = completed
        acquisition_meta["counts"] = counts
        acquisition_meta["failure_count"] = failures
        acquisition_meta["pending_count"] = pending
        atomic_json(acquisition_path, acquisition_meta)
        # Discard any earlier selective hashes: metadata and acquired data may have changed.
        if do_hash:
            hash_count, hash_bytes = generate_hash_manifest(case, logger)
        else:
            hash_count = hash_bytes = None
            for name in ("files.csv", "SHA256SUMS.txt"):
                (case / "manifests" / name).unlink(missing_ok=True)
        write_summary(case, identity, db, provider_status, hash_count, hash_bytes,
                      failures, str(acquisition_meta["started"]), completed)

        print("\n" + "=" * 78)
        print("ANDROID RESCUE SESSION COMPLETE")
        print(f"Case:    {case}")
        print(f"Summary: {case / 'reports' / 'SUMMARY.txt'}")
        print(f"Copied storage files recorded complete: {counts.get('storage_done', 0):,}")
        print(f"Failed items: {failures:,}   Pending/resumable items: {pending:,}")
        print("=" * 78)
        logger.log(f"Finished. Summary: {case / 'reports' / 'SUMMARY.txt'}")
        if failures or pending:
            logger.log(
                "Open items remain; inspect reports/failures.csv and rerun with --resume after restoring connectivity/access",
                "WARN",
            )
        return 2 if failures or pending else 0

    except KeyboardInterrupt:
        completed = now_iso()
        write_storage_path_map(db, case)
        write_source_verification_report(db, case)
        failures = write_failures_report(db, case, logger)
        write_summary(
            case,
            identity,
            db,
            provider_status,
            hash_count,
            hash_bytes,
            failures,
            str(acquisition_meta["started"]),
            completed,
        )
        for name in ("files.csv", "SHA256SUMS.txt"):
            (case / "manifests" / name).unlink(missing_ok=True)
        acquisition_meta["status"] = "interrupted"
        acquisition_meta["completed"] = completed
        acquisition_meta["counts"] = db.counts()
        atomic_json(acquisition_path, acquisition_meta)
        logger.log(
            f"Interrupted safely. Resume with: python3 {Path(__file__).name} --resume {shlex.quote(str(case))} --serial {shlex.quote(serial)}",
            "WARN",
        )
        print(f"\nInterrupted safely. Resume case: {case}")
        return 130
    except Exception as exc:
        completed = now_iso()
        logger.log(f"Fatal error: {exc}", "ERROR")
        for name in ("files.csv", "SHA256SUMS.txt"):
            (case / "manifests" / name).unlink(missing_ok=True)
        try:
            write_storage_path_map(db, case)
            write_source_verification_report(db, case)
            failures = write_failures_report(db, case, logger)
            write_summary(
                case,
                identity,
                db,
                provider_status,
                hash_count,
                hash_bytes,
                failures,
                str(acquisition_meta["started"]),
                completed,
            )
            acquisition_meta["status"] = "failed"
            acquisition_meta["completed"] = completed
            acquisition_meta["fatal_error"] = str(exc)
            acquisition_meta["counts"] = db.counts()
            atomic_json(acquisition_path, acquisition_meta)
        except Exception:
            pass
        return 1
    finally:
        db.close()
        logger.close()
        _ = scrcpy_proc


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except RuntimeError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        raise SystemExit(1)
