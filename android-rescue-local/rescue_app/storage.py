"""Storage browsing and scan services for the operator workspace."""
from __future__ import annotations

import shutil
import tempfile
import threading
import time
from dataclasses import dataclass
from pathlib import Path, PurePosixPath
from typing import Callable, Dict, Iterable, List, Optional

from .backend import load_engine


@dataclass
class StorageEntry:
    path: str
    name: str
    kind: str = "unknown"
    size: Optional[int] = None
    modified: str = ""
    error: str = ""

    @property
    def is_dir(self) -> bool:
        return self.kind == "D"


class StorageService:
    """Thin convenience layer over the proven engine's ADB enumeration methods."""

    def __init__(self, serial: str, adb_path: Optional[str] = None, *, transport_id: Optional[str] = None):
        self.serial = serial
        self.adb_path = adb_path or shutil.which("adb") or "adb"
        self.engine = load_engine()
        self._temp = tempfile.TemporaryDirectory(prefix="android_rescue_browse_")
        self.logger = self.engine.Logger(Path(self._temp.name) / "browse.log")
        self.adb = self.engine.Adb(self.adb_path, serial, self.logger, transport_id=transport_id)

    def close(self) -> None:
        try:
            self.logger.close()
        except Exception:
            pass
        try:
            self._temp.cleanup()
        except Exception:
            pass

    def roots(self) -> List[Dict[str, str]]:
        try:
            roots = self.engine.discover_storage_roots(self.adb, Path(self._temp.name), self.logger)
            if roots:
                return roots
        except Exception:
            pass
        return [{"label": "primary", "remote": "/sdcard"}]

    def list_directory(self, remote: str, *, limit: int = 2000) -> List[StorageEntry]:
        errors: List[str] = []
        def sink(rc: int, err: str) -> None:
            if rc or err:
                errors.append(err or f"find returned {rc}")
        paths = []
        for path in self.adb.iter_shallow(remote, sink):
            paths.append(path)
            if len(paths) >= limit:
                break
        ordered = sorted(paths, key=lambda p: PurePosixPath(p).name.casefold())
        entries: List[StorageEntry] = []

        def fallback_metadata(path: str) -> tuple:
            kind = self.adb.path_kind(path)
            size = self.adb.file_size(path) if kind == "F" else None
            modified = ""
            try:
                quoted = self.engine.shell_quote(path)
                stat = self.adb.shell(f"stat -c '%s|%y' {quoted} 2>/dev/null", timeout=15)
                text = (stat.stdout or "").strip().splitlines()
                if text and "|" in text[0]:
                    size_text, modified_text = text[0].split("|", 1)
                    size = int(size_text) if size_text.isdigit() else size
                    modified = modified_text.strip()[:32]
            except Exception:
                pass
            return kind, size, modified

        for offset in range(0, len(ordered), 100):
            chunk = ordered[offset:offset + 100]
            rows = None
            if hasattr(self.adb, "metadata_batch"):
                try:
                    rows = self.adb.metadata_batch(chunk)
                except Exception:
                    rows = None
            for index, path in enumerate(chunk):
                name = PurePosixPath(path).name or path
                entry = StorageEntry(path=path, name=name)
                try:
                    if rows is not None:
                        entry.kind, entry.size, entry.modified = rows[index]
                    else:
                        entry.kind, entry.size, entry.modified = fallback_metadata(path)
                except Exception as exc:
                    entry.error = str(exc)
                entries.append(entry)
        if errors:
            # Surface partial-list truth on every row set rather than pretending completeness.
            for entry in entries:
                entry.error = errors[-1][:300]
        return entries

    def scan_files(
        self,
        remote: str,
        cancel: threading.Event,
        progress: Callable[[str, Dict[str, object]], None],
        *,
        batch_size: int = 100,
    ) -> Dict[str, object]:
        """Incrementally scan files while honouring cancellation between entries."""
        errors: List[str] = []
        def sink(rc: int, err: str) -> None:
            if rc or err:
                errors.append(err or f"scan command returned {rc}")
        count = 0
        batch: List[str] = []
        started = time.monotonic()
        first_result_at: Optional[float] = None
        iterator = self.adb.iter_find(remote, "f", sink)
        try:
            for path in iterator:
                if cancel.is_set():
                    try:
                        iterator.close()
                    except Exception:
                        pass
                    progress("Scan cancelled", {"files": count, "complete": False, "partial": True})
                    return {"files": count, "complete": False, "cancelled": True, "errors": errors}
                count += 1
                if first_result_at is None:
                    first_result_at = time.monotonic() - started
                batch.append(path)
                if len(batch) >= batch_size:
                    progress("Scanning", {"files": count, "batch": list(batch), "partial": True, "time_to_first_result": first_result_at})
                    batch = []
            if batch:
                progress("Scanning", {"files": count, "batch": list(batch), "partial": True, "time_to_first_result": first_result_at})
        except Exception as exc:
            errors.append(str(exc))
        complete = not errors and not cancel.is_set()
        progress(
            "Scan complete" if complete else "Scan incomplete",
            {
                "files": count,
                "complete": complete,
                "partial": not complete,
                "errors": list(errors),
                "duration": time.monotonic() - started,
                "time_to_first_result": first_result_at,
            },
        )
        return {"files": count, "complete": complete, "errors": errors, "duration": time.monotonic() - started}


def parent_within(root: str, current: str) -> str:
    root = root.rstrip("/") or "/"
    current = current.rstrip("/") or "/"
    if current == root:
        return root
    parent = str(PurePosixPath(current).parent)
    if parent == "." or not (parent == root or parent.startswith(root.rstrip("/") + "/")):
        return root
    return parent
