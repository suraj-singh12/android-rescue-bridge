"""Shared bridge to the proven `android_rescue.py` acquisition engine."""
from __future__ import annotations

import importlib.util
import json
import os
import shutil
import sys
import tempfile
from pathlib import Path
from typing import Dict, Optional, Tuple


def load_engine():
    """Load the adjacent compatibility CLI as a module without executing main."""
    path = Path(__file__).resolve().parents[1] / "android_rescue.py"
    spec = importlib.util.spec_from_file_location("android_rescue_engine", path)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


def probe_identity(engine, serial):
    adb_bin = shutil.which("adb")
    if not adb_bin:
        raise RuntimeError("Required program not found: adb")
    transport_id = os.environ.get("ANDROID_RESCUE_EXPECTED_TRANSPORT_ID") or None
    temp_dir = Path(tempfile.mkdtemp(prefix="android_rescue_case_"))
    temp_logger = engine.Logger(temp_dir / "acquisition.log")
    try:
        probe = engine.Adb(adb_bin, serial, temp_logger, transport_id=transport_id)
        identity = engine.case_identity(probe)
        expected = {
            "build_fingerprint": os.environ.get("ANDROID_RESCUE_EXPECTED_FINGERPRINT", ""),
            "ro_serialno": os.environ.get("ANDROID_RESCUE_EXPECTED_SERIALNO", ""),
            "model": os.environ.get("ANDROID_RESCUE_EXPECTED_MODEL", ""),
        }
        mismatches = [
            f"{key}: connected identity changed before worker start"
            for key, wanted in expected.items()
            if wanted and identity.get(key) != wanted
        ]
        if mismatches:
            raise RuntimeError("Device identity changed before operation start; refusing to bind work to a different device")
    finally:
        temp_logger.close()
        shutil.rmtree(temp_dir, ignore_errors=True)

    return adb_bin, identity


def prepare_context(
    serial: str,
    *,
    output: str = "~/AndroidRescue",
    case_name: Optional[str] = None,
    resume: Optional[str] = None,
    force_resume: bool = False,
    reviewed_case: Optional[Path] = None,
    parent_identity: Optional[list] = None,
):
    """Create/open a case and return `(engine, adb, db, case, logger, identity)`.

    The worker subprocess owns the returned SQLite/logger handles and must close
    them. This mirrors the compatibility CLI's case identity protections.
    """
    engine = load_engine()
    adb_bin, identity = probe_identity(engine, serial)
    transport_id = os.environ.get("ANDROID_RESCUE_EXPECTED_TRANSPORT_ID") or None
    if reviewed_case is not None:
        from .transfers import inode, open_dir
        case = reviewed_case
        with open_dir(case.parent) as fd:
            if inode(os.fstat(fd)) != parent_identity:
                raise RuntimeError("The reviewed output folder moved before operation start")
            os.mkdir(case.name, mode=0o700, dir_fd=fd)
    elif resume:
        case = Path(resume).expanduser().resolve()
        if not case.is_dir():
            raise RuntimeError(f"Resume directory does not exist: {case}")
    else:
        case = engine.make_case_dir(Path(output), identity, case_name)
        case.mkdir(parents=True, exist_ok=False)

    logger = engine.Logger(case / "logs" / "acquisition.log")
    adb = engine.Adb(adb_bin, serial, logger, transport_id=transport_id)
    db = engine.StateDB(case / ".state" / "rescue.sqlite3")
    acquisition_path = case / "metadata" / "acquisition.json"
    existing: Dict[str, object] = {}
    if acquisition_path.exists():
        try:
            existing = json.loads(acquisition_path.read_text(encoding="utf-8"))
        except Exception:
            existing = {}
    if resume:
        mismatches = engine.compare_resume_identity(existing, identity)
        if mismatches and not force_resume:
            db.close()
            logger.close()
            raise RuntimeError("Resume safety check found a different device/build: " + "; ".join(mismatches))
    started = engine.now_iso()
    meta = dict(existing) if isinstance(existing, dict) else {}
    meta.update({
        "tool": "android-rescue-operator-worker",
        "tool_version": engine.VERSION,
        "started": meta.get("started", started),
        "last_run_started": started,
        "status": "running",
        "device_identity": identity,
        "safety": "Read/query/pull only toward the source within ordinary authorized ADB permissions.",
    })
    engine.atomic_json(acquisition_path, meta)
    return engine, adb, db, case, logger, identity


def finalize_context(engine, db, case, logger, identity, provider_status=None, do_hash=False, status=None) -> Tuple[int, int]:
    """Write standard mappings/reports and update acquisition metadata."""
    provider_status = provider_status or {}
    if not provider_status:
        status_path = case / "providers" / "status.json"
        try:
            import json as _json
            loaded = _json.loads(status_path.read_text(encoding="utf-8"))
            if isinstance(loaded, dict):
                provider_status = loaded
        except Exception:
            pass
    engine.write_storage_path_map(db, case)
    engine.write_source_verification_report(db, case)
    failures = engine.write_failures_report(db, case, logger)
    completed = engine.now_iso()
    counts = db.counts()
    hash_count = hash_bytes = None
    acquisition_path = case / "metadata" / "acquisition.json"
    try:
        meta = json.loads(acquisition_path.read_text(encoding="utf-8"))
    except Exception:
        meta = {}
    pending = counts.get("storage_pending", 0) + counts.get("app_pending", 0)
    meta.update({
        "status": status or ("complete_with_errors" if failures or pending else "complete"),
        "completed": completed,
        "counts": counts,
        "failure_count": failures,
        "pending_count": pending,
        "source_verification": db.verification_counts(),
    })
    engine.atomic_json(acquisition_path, meta)
    if do_hash:
        hash_count, hash_bytes = engine.generate_hash_manifest(case, logger)
    engine.write_summary(case, identity, db, provider_status, hash_count, hash_bytes, failures, "", completed)
    return failures, pending


def close_context(db, logger) -> None:
    try:
        db.close()
    except Exception:
        pass
    try:
        logger.close()
    except Exception:
        pass
