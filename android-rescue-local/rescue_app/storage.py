"""Storage browsing and scan services for the operator workspace."""
from __future__ import annotations

import os
import shutil
import subprocess
import tempfile
import threading
import time
from contextlib import closing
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
            roots = self.readable_roots()
            if roots:
                return roots
        except Exception:
            pass
        return [{"label": "primary", "remote": "/sdcard"}]

    def readable_roots(self) -> List[Dict[str, str]]:
        return self.engine.discover_storage_roots(self.adb, Path(self._temp.name), self.logger)

    def list_directory(self, remote: str, *, limit: int = 2000, workspace_status=None) -> List[StorageEntry]:
        errors: List[str] = []
        def sink(rc: int, err: str) -> None:
            if rc or err:
                errors.append(err or f"find returned {rc}")
        paths = []
        with closing(self.adb.iter_shallow(remote, sink)) as iterator:
            for path in iterator:
                if len(paths) >= limit:
                    if workspace_status is not None:
                        workspace_status["truncated"] = True
                    break
                paths.append(path)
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
                    rows = self.adb.metadata_batch(chunk) if workspace_status is None else self.adb.metadata_batch(chunk, readable=True)
                except Exception:
                    rows = None
            for index, path in enumerate(chunk):
                name = PurePosixPath(path).name or path
                entry = StorageEntry(path=path, name=name)
                try:
                    if rows is not None:
                        entry.kind, entry.size, entry.modified = rows[index]
                    elif workspace_status is not None:
                        entry.kind, entry.size, entry.modified = scoped_metadata(self.adb, self.engine, path)
                        if entry.kind == "Q":
                            entry.kind = "P"
                    else:
                        entry.kind, entry.size, entry.modified = fallback_metadata(path)
                except Exception as exc:
                    entry.error = str(exc)
                entries.append(entry)
        if workspace_status is not None:
            workspace_status.update(partial=bool(workspace_status.get("truncated") or errors),
                                    errors=errors[-4:])
        elif errors:
            # Surface partial-list truth on every row set rather than pretending completeness.
            for entry in entries:
                entry.error = errors[-1][:300]
        return entries

    def workspace_folder(self, requested: str):
        roots = [item["remote"] for item in self.readable_roots()]
        if not roots:
            raise ValueError("No readable shared storage is available")
        remote = self.adb.canonical_path(literal_phone_path(requested), strict=True) if requested else roots[0]
        if not any(remote == root or remote.startswith(root.rstrip("/") + "/") for root in roots):
            raise ValueError("That folder is outside the phone’s readable shared storage")
        kind, _, _ = scoped_metadata(self.adb, self.engine, remote)
        if kind != "D":
            raise ValueError("That path is missing, unreadable, or is not a folder")
        status = {}
        entries = self.list_directory(remote, workspace_status=status)
        return {"path": remote, "roots": roots, "entries": [vars(entry) for entry in entries], **status}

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


def literal_phone_path(path: str) -> str:
    if not isinstance(path, str) or not path.startswith("/") or "\0" in path or len(os.fsencode(path)) > 4096:
        raise ValueError("Use an absolute literal phone path")
    if any(part in {".", ".."} for part in path.split("/")):
        raise ValueError("Phone path traversal is unavailable")
    return "/" + "/".join(part for part in path.split("/") if part)


def scoped_metadata(adb, engine, path):
    """Distinguish unreadable entries from missing paths and failed probes."""
    q = engine.shell_quote(path)
    probe = adb.shell(
        f"p={q}; if [ -L \"$p\" ]; then k=L; elif [ -d \"$p\" ]; then "
        'if [ -r "$p" ] && [ -x "$p" ]; then k=D; else k=Q; fi; '
        'elif [ -f "$p" ]; then if [ -r "$p" ]; then k=F; else k=P; fi; '
        'elif [ -e "$p" ]; then k=O; else '
        'case "$(LC_ALL=C ls -d -- "$p" 2>&1)" in *"Permission denied"*) k=P;; *) k=M;; esac; fi; '
        's=$(stat -c %s "$p" 2>/dev/null); m=$(stat -c %y "$p" 2>/dev/null); '
        "printf 'android_rescue_scope:%s|%s|%s\\n' \"$k\" \"$s\" \"$m\"",
        timeout=10,
    )
    if probe.returncode or not (probe.stdout or "").startswith("android_rescue_scope:"):
        raise RuntimeError("Phone path metadata could not be verified")
    kind, size, modified = probe.stdout.strip().split(":", 1)[1].split("|", 2)
    return kind, int(size) if size.isdecimal() else None, modified


def transfer_scope(service, paths, categories, *, exact=False, limit=10000, timeout=90):
    from .worker import CATEGORY_EXTENSIONS, NAMED_CATEGORIES

    adb, engine = service.adb, service.engine
    roots = service.readable_roots()
    roots = sorted(roots, key=lambda row: -len(row["remote"]))
    exclusions, found = [], {}
    deadline = time.monotonic() + timeout
    verifier = engine.SourceVerifier(adb, service.logger)
    inspected = 0
    partial = False
    catalog_roots = set()

    def within(path, base):
        return path == base or path.startswith(base.rstrip("/") + "/")

    def exclude(path, reason, detail=""):
        exclusions.append({"path": path, "reason": reason, "detail": detail})

    def inspect(path, filters=None, *, nested=False):
        nonlocal inspected, partial
        if inspected >= limit or time.monotonic() >= deadline:
            partial = True
            return
        inspected += 1
        try:
            # Known aliases are resolved explicitly. A direct foreign alias is
            # never accepted merely because it happens to point into storage.
            alias = next((a for a in ("/sdcard", "/storage/self/primary") if within(path, a)), None)
            base = adb.canonical_path(alias, strict=True) if alias else ""
            logical = base + path[len(alias):] if base else path
            allowed = next((r for r in roots if within(logical, r["remote"])), None)
            if not allowed:
                if not roots:
                    partial = True
                exclude(path, "outside-readable-roots" if roots else "no-readable-roots")
                return
            kind, size, modified = scoped_metadata(adb, engine, logical)
            real = adb.canonical_path(logical, strict=True) if kind in {"F", "D", "L"} else ""
            if real and literal_phone_path(real) != real:
                exclude(path, "unsafe-canonical-path")
                return
            if kind == "L":
                if exact or not real or not within(real, allowed["remote"]):
                    exclude(path, "unsafe-symlink")
                    return
                kind, size, modified = scoped_metadata(adb, engine, real)
            if kind == "M":
                exclude(path, "missing")
                return
            if kind in {"P", "Q"}:
                if kind == "Q":
                    partial = True
                exclude(path, "permission-denied")
                return
            if kind not in {"F", "D"}:
                exclude(path, "not-regular")
                return
            if not real or not within(real, allowed["remote"]) or exact and real != logical:
                exclude(path, "unsafe-canonical-path")
                return
            if kind == "D":
                if exact:
                    exclude(path, "exact-file-required")
                    return
                if nested:
                    exclude(path, "directory-symlink")
                    return
                if real in catalog_roots:
                    return
                catalog_roots.add(real)
                errors = []
                quoted = engine.shell_quote(real)
                iterator = adb._iter_nul_command(
                    f"find {quoted} -mindepth 1 \\( -type f -o -type l \\) -print0",
                    lambda rc, msg: errors.append(msg[:400] or f"find returned {rc}"),
                    timeout=max(.1, deadline - time.monotonic()),
                )
                seen = False
                with closing(iterator):
                    for child in iterator:
                        if not within(child, real) or child == real:
                            errors.append("Unexpected path in device enumeration")
                            continue
                        seen = True
                        inspect(child, filters, nested=True)
                        if partial and (inspected >= limit or time.monotonic() >= deadline):
                            break
                for error in errors:
                    partial = True
                    exclude(path, "enumeration-incomplete", error)
                if not seen and not errors:
                    exclude(path, "empty")
                return
            if filters and PurePosixPath(real).suffix.lower().lstrip(".") not in filters:
                return
            if real in found:
                return
            observation = verifier.begin(real)
            found[real] = {
                "path": real, "requested_path": path, "root": allowed, "size": size,
                "modified": modified, "review_sha256": observation.get("before"),
                "comparison": "source-observed" if observation.get("before") else observation.get("status"),
            }
        except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
            partial = True
            exclude(path, "unverified", str(exc)[:400])

    for path in paths:
        inspect(path)
    if categories:
        filters = {
            ext.lower().lstrip(".")
            for category in categories if category in CATEGORY_EXTENSIONS
            for ext in getattr(engine, CATEGORY_EXTENSIONS[category])
        }
        # Explicit named categories may override the extension filter for files
        # in those subtrees. Enumerate them first, then scan once for extensions.
        for root in roots:
            for category in categories:
                for name in NAMED_CATEGORIES.get(category, []):
                    inspect(root["remote"].rstrip("/") + "/" + name)
        if filters:
            for root in roots:
                inspect(root["remote"], filters)
        if not roots:
            partial = True
            exclude("", "no-readable-roots")
        if not found:
            exclude("", "no-category-matches")
    if inspected >= limit or time.monotonic() >= deadline:
        partial = True
        exclude("", "truncated", f"Preflight exceeded its {limit}-entry or time limit")
    return {"files": sorted(found.values(), key=lambda row: row["path"]),
            "exclusions": exclusions, "partial": partial}
