"""Storage browsing and scan services for the operator workspace."""
from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
import tempfile
import threading
import time
from contextlib import closing
from dataclasses import dataclass
from datetime import date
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

    def unavailable_roots(self, roots):
        probes = json.loads((Path(self._temp.name) / "metadata" / "storage_root_probe.json").read_text())
        available_users = {str(root["user_id"]) for root in roots if root["kind"] == "emulated"}
        reported_users = set()
        for item in probes:
            if item["readable"]:
                continue
            if item["kind"] == "emulated":
                user = str(item["user_id"])
                if user in available_users or user in reported_users:
                    continue
                reported_users.add(user)
            yield item["candidate"]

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
        count = 0
        batch: List[str] = []
        started = time.monotonic()
        first_result_at: Optional[float] = None
        iterator = nul_fields(self.adb, f"find {self.engine.shell_quote(remote)} -type f -print0", cancel, timeout=None)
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
        finally:
            iterator.close()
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
        return {"files": count, "complete": complete, "cancelled": cancel.is_set(),
                "errors": errors, "duration": time.monotonic() - started}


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
    """Legacy single-path probe for shallow storage browsing."""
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


SOURCE_MTIME = re.compile(
    r"([0-9]{4}-[0-9]{2}-[0-9]{2}) (?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]"
    r"(?:\.[0-9]{1,9})? [+-](?:[01][0-9]|2[0-3])[0-5][0-9]"
)
MAX_SOURCE_SIZE = (1 << 63) - 1
FRESH_METADATA_REVIEW = (
    "Reviewed file metadata is invalid or unavailable. Start a fresh review and approve a new copy. "
    "For Mac ADB, choose a different destination directory."
)


def valid_source_timestamp(value):
    match = SOURCE_MTIME.fullmatch(value) if isinstance(value, str) else None
    if match:
        try:
            date.fromisoformat(match[1])
            return True
        except ValueError:
            pass
    return False


def valid_reviewed_metadata(item):
    size = item.get("size")
    return type(size) is int and 0 <= size <= MAX_SOURCE_SIZE and valid_source_timestamp(item.get("modified"))


# Review preflight has a byte budget for retained evidence, independent of the
# number of entries walked or elapsed time. Unmatched names are never retained.
SCOPE_EVIDENCE_BYTES = 64 * 1024 * 1024


def nul_fields(adb, command, cancel, *, timeout=30):
    tail = b""
    with closing(adb.stream_shell(command, cancel, timeout=timeout)) as chunks:
        for data in chunks:
            records = (tail + data).split(b"\0")
            tail = records.pop()
            if len(tail) > 8192:
                raise RuntimeError("Device returned an oversized discovery record")
            for record in records:
                yield os.fsdecode(record)
    if tail and not cancel.is_set():
        raise RuntimeError("Device returned an incomplete discovery record")


def _candidate_metadata(adb, engine, paths, root, cancel, *, separate):
    # Positional result records need no filename escaping. A sentinel preserves
    # paths ending in a newline through shell command substitution.
    words = " ".join(engine.shell_quote(path) for path in paths)
    # Toybox accepts a literal newline in the format. Keep its output intact
    # until Python parses it: mksh treats unquoted | in parameter patterns as alternation.
    stat_command = (
        's=$(LC_ALL=C stat -c %s "$r" 2>/dev/null) || s=; '
        'm=$(LC_ALL=C stat -c %y "$r" 2>/dev/null) || m=; v="$s\n$m"; '
        if separate else
        'v=$(LC_ALL=C stat -c \'%s\n%y\' "$r" 2>/dev/null) || v=; '
    )
    command = (
        "root=" + engine.shell_quote(root) + "; for p in " + words + "; do "
        'r=; v=; if [ -L "$p" ]; then k=L; '
        'elif [ -d "$p" ]; then if [ -r "$p" ] && [ -x "$p" ]; then k=D; else k=Q; fi; '
        'elif [ -f "$p" ]; then if [ -r "$p" ]; then k=F; else k=P; fi; '
        'elif [ -e "$p" ]; then k=O; else '
        'case "$(LC_ALL=C ls -d -- "$p" 2>&1)" in *"Permission denied"*) k=P;; *) k=M;; esac; fi; '
        'case "$k" in F|D|L) r=$(readlink -f "$p" 2>/dev/null && printf .) || r=; '
        'r=${r%?}; r=${r%?};; esac; '
        'case "$r" in "$root"|"$root"/*) if [ "$k" = F ]; then ' + stat_command +
        'fi;; esac; printf "scope-v2\\000%s\\000%s\\000%s\\000" "$k" "$v" "$r"; done'
    )
    rows = list(nul_fields(adb, command, cancel))
    if cancel.is_set():
        return []
    if len(rows) != 4 * len(paths) or any(
        rows[i] != "scope-v2" or rows[i + 1] not in {"F", "D", "L", "P", "Q", "M", "O"}
        for i in range(0, len(rows), 4)
    ):
        raise RuntimeError("Device returned incomplete candidate metadata")
    results = []
    for index in range(0, len(rows), 4):
        _, kind, metadata, real = rows[index:index + 4]
        size, _, modified = metadata.partition("\n")
        size = int(size) if re.fullmatch(r"[0-9]{1,19}", size) else None
        if size is not None and size > MAX_SOURCE_SIZE:
            size = None
        results.append((kind, size, modified if valid_source_timestamp(modified) else "", real))
    return results


def candidate_metadata(adb, engine, paths, root, cancel):
    rows = _candidate_metadata(adb, engine, paths, root, cancel, separate=False)
    incomplete = [i for i, (kind, size, modified, real) in enumerate(rows)
                  if kind == "F" and (real == root or real.startswith(root.rstrip("/") + "/"))
                  and (size is None or not modified)]
    if incomplete:
        # One bounded re-probe for the affected rows. Recheck their kind and
        # path and take both fields from this observation.
        fallback = _candidate_metadata(adb, engine, [paths[i] for i in incomplete], root, cancel, separate=True)
        if cancel.is_set():
            return []
        for i, (kind, size, modified, real) in zip(incomplete, fallback):
            _, old_size, old_modified, old_real = rows[i]
            if (kind == "F" and real == old_real
                    and ((old_size is not None and size is not None and size != old_size)
                         or (old_modified and modified and modified != old_modified))):
                size, modified = None, ""
            rows[i] = kind, size, modified, real
    return rows


def walk_candidates(adb, engine, root, cancel, *, typed):
    quoted = engine.shell_quote(root)
    # Fast path tags links in one physical walk. Some Toybox releases lack
    # batched -exec. The compatibility path walks files and links separately.
    if typed:
        command = (f"find {quoted} -mindepth 1 -type f -print0 -o -type l -exec "
                   """sh -c 'printf "L%s\\000" "$@"' sh {} +""")
        for record in nul_fields(adb, command, cancel, timeout=None):
            yield record.removeprefix("L"), record.startswith("L")
    else:
        for kind in ("f", "l"):
            command = f"find {quoted} -mindepth 1 -type {kind} -print0"
            for record in nul_fields(adb, command, cancel, timeout=None):
                yield record, kind == "l"


def transfer_scope(service, paths, categories, *, exact=False, cancel=None, progress=None,
                   discover=False, selected=None):
    from .worker import CATEGORY_EXTENSIONS, NAMED_CATEGORIES

    cancel = cancel or threading.Event()
    progress = progress or (lambda _status: None)
    adb, engine = service.adb, service.engine
    adb.cancel_event = cancel
    started = time.monotonic()
    status = dict(phase="Checking readable storage", examined=0, matches=0, known_bytes=0,
                  unknown_sizes=0, location="", roots_checked=0, exclusions=0, coverage=0)
    exclusions, gaps, found, aliases, walked = [], [], {}, {}, {}
    evidence = 0
    typed = None
    sent_at = 0.0
    verifier = None if discover else engine.SourceVerifier(adb, service.logger)

    def publish(phase=None, *, force=False):
        nonlocal sent_at
        now = time.monotonic()
        if phase:
            status["phase"] = phase
        if force or now - sent_at >= 0.2:
            progress({**status, "elapsed": now - started})
            sent_at = now

    def within(path, base):
        return path == base or path.startswith(base.rstrip("/") + "/")

    def reserve(row):
        nonlocal evidence
        evidence += len(json.dumps(row, ensure_ascii=True)) + 512
        if evidence > SCOPE_EVIDENCE_BYTES:
            raise OverflowError("Review reached the local evidence memory budget")

    def exclude(path, reason, detail=""):
        row = {"path": path, "reason": reason, "detail": detail}
        reserve(row)
        exclusions.append(row)
        status["exclusions"] += 1

    def gap(path, reason, detail=""):
        row = {"path": path, "reason": reason, "detail": detail}
        reserve(row)
        gaps.append(row)
        status["coverage"] += 1

    def matches(path, filters):
        return filters is None or PurePosixPath(path).suffix.lower() in filters

    def verify(items, allowed, filters, *, nested=False):
        if not items or cancel.is_set():
            return
        root = allowed["remote"]
        phase = "Reading file details" if discover else "Verifying files"
        publish(phase)
        try:
            rows = candidate_metadata(adb, engine, [logical for _, logical in items], root, cancel)
        except (RuntimeError, TimeoutError) as exc:
            if cancel.is_set():
                return
            gap(str(PurePosixPath(items[0][0]).parent) if nested else items[0][0],
                "metadata-incomplete", str(exc)[:400])
            if selected is not None:
                for path, _ in items:
                    exclude(path, "unverified", "Couldn’t check the selected file")
            return
        targets = list(dict.fromkeys(real for kind, _, _, real in rows if kind == "L" and not exact and selected is None
                                     and real and within(real, root) and literal_phone_path(real) == real))
        resolved = dict(zip(targets, candidate_metadata(adb, engine, targets, root, cancel))) if targets else {}
        for (path, logical), (kind, size, modified, real) in zip(items, rows):
            if cancel.is_set():
                break
            if kind in {"F", "D", "L"} and (not real or literal_phone_path(real) != real or not within(real, root)
                                          or exact and real != logical):
                exclude(path, "unsafe-symlink" if kind == "L" else "unsafe-canonical-path")
                continue
            if kind == "L":
                if exact or selected is not None:
                    exclude(path, "unsafe-symlink")
                    continue
                if real not in resolved:
                    break
                kind, size, modified, observed = resolved[real]
                if kind in {"F", "D", "L"} and (observed != real or kind == "L"):
                    exclude(path, "unsafe-symlink")
                    continue
            if kind in {"P", "Q"}:
                exclude(path, "permission-denied")
                if kind == "Q":
                    gap(path, "enumeration-incomplete", "Folder could not be read")
            elif kind == "M":
                exclude(path, "missing")
            elif kind == "D":
                if exact or nested or selected is not None:
                    exclude(path, "exact-file-required" if exact or selected is not None else "directory-symlink")
                else:
                    walk(path, real, allowed, filters)
            elif kind != "F":
                exclude(path, "not-regular")
            elif matches(real, filters) and real not in found:
                if not discover and (size is None or not modified):
                    exclude(path, "unverified", "Couldn’t verify file size and modification time")
                    continue
                if selected is not None:
                    previous = selected[path]
                    if real != path or any(previous[key] not in (None, "") and previous[key] != value
                                           for key, value in (("size", size), ("modified", modified))):
                        exclude(path, "source-changed", "The file changed since discovery. Discover it again to select it.")
                        continue
                item = {"path": real, "requested_path": path, "root": allowed, "size": size,
                        "modified": modified}
                if verifier is not None:
                    if verifier.used < verifier.max_files and size is not None and size <= verifier.max_bytes:
                        publish("Checking source hashes")
                    observation = verifier.begin(real, known_size=size)
                    digest = observation.get("before")
                    item.update(review_sha256=digest, comparison="source-observed" if digest else observation.get("status"))
                reserve(item)
                found[real] = item
                status["matches"] += 1
                status["known_bytes"] += size or 0
                status["unknown_sizes"] += size is None
                publish(phase)

    def batches(items):
        batch, batch_bytes = [], 0
        for path in items:
            batch.append((path, path))
            batch_bytes += len(os.fsencode(path)) * 4 + 4
            if len(batch) >= 100 or batch_bytes >= 16000:
                yield batch
                batch, batch_bytes = [], 0
        if batch:
            yield batch

    def walk(path, real, allowed, filters):
        nonlocal typed
        if any(key == allowed["remote"] and within(real, previous)
               and (old_filters is None or filters is not None and old_filters >= filters)
               for (key, previous), old_filters in walked.items()):
            return
        status["location"] = real
        publish("Enumerating shared storage", force=True)
        if typed is None:
            # Exercise the exact Toybox syntax on the root alone.
            try:
                probe = f"find {engine.shell_quote(real)} -maxdepth 0 -type d -print0 -o -type l -exec echo {{}} +"
                typed = list(nul_fields(adb, probe, cancel)) == [real]
            except (RuntimeError, TimeoutError):
                typed = False
        batch = []
        batch_bytes = 0
        seen = False
        failed = False
        try:
            with closing(walk_candidates(adb, engine, real, cancel, typed=typed)) as iterator:
                for child, link in iterator:
                    if cancel.is_set():
                        break
                    status["examined"] += 1
                    if status["examined"] % 64 == 1:
                        status["location"] = str(PurePosixPath(child).parent)
                        publish("Enumerating shared storage")
                    if child == real or not within(child, real) or literal_phone_path(child) != child:
                        raise RuntimeError("Unexpected path in device enumeration")
                    seen = True
                    if not link and not matches(child, filters):
                        continue
                    if child in found and not link:
                        continue
                    batch.append((child, child))
                    batch_bytes += len(os.fsencode(child)) * 4 + 4
                    if len(batch) >= 100 or batch_bytes >= 16000:
                        verify(batch, allowed, filters, nested=True)
                        batch.clear()
                        batch_bytes = 0
        except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
            if not cancel.is_set():
                gap(path, "enumeration-incomplete", str(exc)[:400])
            failed = True
        verify(batch, allowed, filters, nested=True)
        if not failed and not cancel.is_set():
            if not seen:
                exclude(path, "empty")
            walked[(allowed["remote"], real)] = filters
            status["roots_checked"] += 1

    def explicit(path, filters=None):
        if cancel.is_set():
            return
        status["location"] = path
        status["examined"] += 1
        publish("Checking selection")
        try:
            alias = next((a for a in ("/sdcard", "/storage/self/primary") if within(path, a)), None)
            if alias and alias not in aliases:
                aliases[alias] = adb.canonical_path(alias, strict=True)
            base = aliases.get(alias)
            logical = base + path[len(alias):] if base else path
            allowed = next((root for root in roots if within(logical, root["remote"])), None)
            if not allowed:
                exclude(path, "outside-readable-roots")
                return
            verify([(path, logical)], allowed, filters)
        except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
            if not cancel.is_set():
                gap(path, "unverified", str(exc)[:400])

    publish(force=True)
    try:
        roots = sorted(service.readable_roots(), key=lambda row: -len(row["remote"]))
        if not roots and not cancel.is_set():
            gap("", "no-readable-roots", "No shared storage root could be verified")
        if selected is None:
            for path in paths:
                explicit(path)
        else:
            by_root = {}
            for path, item in selected.items():
                by_root.setdefault(item["root"]["remote"], []).append(path)
            for wanted, selected_paths in by_root.items():
                allowed = next((root for root in roots if root["remote"] == wanted), None)
                for batch in batches(selected_paths):
                    if cancel.is_set():
                        break
                    status["location"] = str(PurePosixPath(batch[-1][0]).parent)
                    status["examined"] += len(batch)
                    if allowed:
                        verify(batch, allowed, None, nested=True)
                    else:
                        for path, _ in batch:
                            exclude(path, "outside-readable-roots")
        if categories and not cancel.is_set():
            for path in service.unavailable_roots(roots):
                gap(path, "root-unavailable", "This shared storage candidate could not be opened")
            filters = {ext.lower() for category in categories if category in CATEGORY_EXTENSIONS
                       for ext in getattr(engine, CATEGORY_EXTENSIONS[category])}
            for root in roots:
                for category in categories:
                    for name in NAMED_CATEGORIES.get(category, []):
                        explicit(root["remote"].rstrip("/") + "/" + name)
            if filters:
                for root in roots:
                    explicit(root["remote"], filters)
    except (OSError, RuntimeError, OverflowError, ValueError, subprocess.SubprocessError) as exc:
        if not cancel.is_set():
            gaps.append({"path": status["location"], "reason": "scan-stopped", "detail": str(exc)[:400]})
            status["coverage"] += 1
    finally:
        adb.cancel_event = None
    if discover and any(row["size"] is None or not row["modified"] for row in found.values()):
        gaps.append({"path": "", "reason": "metadata-incomplete",
                     "detail": "Some matching files have no verifiable size or modification time"})
        status["coverage"] += 1
    publish("Cancelled" if cancel.is_set() else "Discovery ready" if discover else "Review ready", force=True)
    return {"files": sorted(found.values(), key=lambda row: row["path"]), "exclusions": exclusions,
            "coverage": gaps, "partial": bool(gaps) or cancel.is_set(), "cancelled": cancel.is_set()}
