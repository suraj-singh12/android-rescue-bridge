"""Execute one immutable workspace attempt in the existing scheduler."""
from __future__ import annotations

import argparse
import json
import os
import shutil
import signal
import stat
import subprocess
import tempfile
import threading
from pathlib import Path

from .backend import close_context, finalize_context, load_engine
from .connection import ConnectionManager, StaleConnection
from .storage import FRESH_METADATA_REVIEW, candidate_metadata, valid_reviewed_metadata
from .transfers import (CASE_IDENTITY, TransferStore, destination_dir, directory_identity, file_receipt,
                        inode, lstat_at, matches, name_key, open_dir, receipt_at)


class FileFailure(Exception):
    def __init__(self, detail, comparison=None):
        super().__init__(detail)
        self.comparison = comparison


def check_identity(adb_path, transport, expected):
    probe = ConnectionManager(adb_path)
    actual = probe._probe_identity(transport)
    if not actual or any(actual.get(key) != value for key, value in expected.items()):
        raise StaleConnection("The transport no longer verifies as the reviewed phone")


def check_path(adb, engine, item):
    if not valid_reviewed_metadata(item):
        raise FileFailure(FRESH_METADATA_REVIEW, "source-unavailable")
    path = item["path"]
    try:
        kind, size, modified, canonical = candidate_metadata(
            adb, engine, [path], item["root"]["remote"], threading.Event())[0]
    except (RuntimeError, TimeoutError) as exc:
        raise FileFailure("Phone file metadata could not be verified", "source-unavailable") from exc
    if kind in {"P", "Q"} or (kind in {"F", "D", "L"} and not canonical):
        raise FileFailure("Reviewed file could not be read or resolved", "source-unavailable")
    if kind != "F" or canonical != path:
        raise FileFailure("Reviewed file is missing or no longer a regular file at that path", "source-changed")
    if size is None or not modified:
        raise FileFailure("Phone file size or modification time could not be verified", "source-unavailable")
    if (item["size"], item["modified"]) != (size, modified):
        raise FileFailure("Size or modification time differs from the reviewed file", "source-changed")
    return size, modified


def check_parent(path, fd, destination, identity):
    if directory_identity(destination) != identity or directory_identity(path) != inode(os.fstat(fd)):
        raise OSError("The reviewed destination directory moved or was replaced")


def finalize_publication(store, job, number, seq, reserved, fd, parent, destination, identity):
    """Prove ownership of a published inode, commit receipt, then retire its stage."""
    stage, name = reserved["stage"], Path(reserved["result"]["local_rel"]).name
    expected = reserved["result"]["receipt"]
    checked = file_receipt(fd, name)
    if not matches(checked, expected) or checked["inode"] != expected.get("inode"):
        return False
    check_parent(parent, fd, destination, identity)
    os.fsync(fd)
    store.outcome(job, number, seq, reserved["result"], keep_stage=True)
    stage_stat = lstat_at(fd, stage)
    if stage_stat and inode(stage_stat) == expected["inode"]:
        os.unlink(stage, dir_fd=fd)
        os.fsync(fd)
    store.publication(job, seq, None)
    return True


def reconcile_publication(store, job, row, scope):
    """Resolve either side of a crash at the no-clobber publication boundary."""
    reserved = row["publication"]
    if not reserved:
        return
    destination = Path(scope["destination"])
    parent = (destination / reserved["result"]["local_rel"]).parent
    with open_dir(parent) as fd:
        check_parent(parent, fd, destination, scope["destination_inode"])
        if finalize_publication(store, job, reserved["number"], row["seq"], reserved, fd, parent,
                                destination, scope["destination_inode"]):
            return
        stage_stat = lstat_at(fd, reserved["stage"])
        if stage_stat and inode(stage_stat) == reserved.get("stage_inode"):
            os.unlink(reserved["stage"], dir_fd=fd)
            os.fsync(fd)
        store.publication(job, row["seq"], None)


def choose_name(fd, desired, mode, job, seq, number):
    occupied = {name_key(name) for name in os.listdir(fd)}
    if name_key(desired) not in occupied and not lstat_at(fd, desired):
        return desired
    if mode == "mac":
        raise FileFailure("Destination already exists. Choose another directory for a new exact pull")
    base = Path(desired)
    for index in range(1000):
        suffix = f".__android_rescue_{job[:8]}_{seq}_{number}_{index}"
        candidate = base.with_name(base.name[:100] + suffix + base.suffix).name
        if name_key(candidate) not in occupied and not lstat_at(fd, candidate):
            return candidate
    raise FileFailure("Could not allocate a collision-safe filename in the case")


def publish(store, job, number, seq, item, scope, pulled, result, check):
    destination = Path(scope["destination"])
    parent = (destination / item["local_rel"]).parent
    with destination_dir(destination, scope["destination_inode"], parent.relative_to(destination),
                         create=scope["mode"] == "case") as fd:
        check_parent(parent, fd, destination, scope["destination_inode"])
        name = choose_name(fd, Path(item["local_rel"]).name, scope["mode"], job, seq, number)
        stage = f".android-rescue-{job}-{number}-{seq}.partial"
        stage_fd = os.open(stage, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=fd)
        with os.fdopen(stage_fd, "wb") as target:
            stage_inode = inode(os.fstat(target.fileno()))
            result["local_rel"] = str((parent / name).relative_to(destination))
            reservation = {"number": number, "stage": stage, "stage_inode": stage_inode, "result": result}
            # Record the owned stage before copying to it. Until the digest and
            # link commit, this stage is never eligible for reuse.
            store.publication(job, seq, reservation)
            with pulled.open("rb") as source:
                shutil.copyfileobj(source, target, 1024 * 1024)
            target.flush()
            os.fsync(target.fileno())
        checked = receipt_at(fd, stage)
        if not matches(checked, result["receipt"]) or checked["inode"] != stage_inode:
            raise FileFailure("Destination staging did not match verified bytes", "verification-failed")
        reservation["result"]["receipt"] = checked
        store.publication(job, seq, reservation)
        check()
        check_parent(parent, fd, destination, scope["destination_inode"])
        if any(name_key(entry) == name_key(name) for entry in os.listdir(fd)):
            raise FileFailure("Destination filename appeared during copying")
        # linkat is atomic and cannot replace an existing directory entry.
        os.link(stage, name, src_dir_fd=fd, dst_dir_fd=fd, follow_symlinks=False)
        try:
            check_parent(parent, fd, destination, scope["destination_inode"])
        except OSError:
            installed = lstat_at(fd, name)
            if installed and inode(installed) == stage_inode:
                os.unlink(name, dir_fd=fd)
                os.fsync(fd)
            raise
        if not finalize_publication(store, job, number, seq, reservation, fd, parent,
                                    destination, scope["destination_inode"]):
            raise OSError("Publication could not be verified")


def saved_receipt(scope, outcome):
    if not outcome or not outcome.get("receipt") or not outcome.get("local_rel"):
        return None
    path = Path(scope["destination"]) / outcome["local_rel"]
    try:
        with open_dir(path.parent) as fd:
            check_parent(path.parent, fd, Path(scope["destination"]), scope["destination_inode"])
            return file_receipt(fd, path.name)
    except OSError:
        return None


def case_context(engine, scope):
    case = Path(scope["destination"])
    # Existing legacy case metadata is accepted only after the server compared
    # a complete identity at review and admission.
    for name in (".state", "metadata", "reports", "logs"):
        with destination_dir(case, scope["destination_inode"], Path(name), create=True) as fd:
            # Legacy report/SQLite writers use path APIs. Reject pre-existing
            # symlinks before opening those known internal files.
            for entry in os.listdir(fd):
                if stat.S_ISLNK(os.stat(entry, dir_fd=fd, follow_symlinks=False).st_mode):
                    raise ValueError("Case metadata must not contain symlinks")
    return engine.StateDB(case / ".state" / "rescue.sqlite3")


def mirror_case(engine, db, scope, item, outcome):
    if not db:
        return
    label, path = item["root"]["label"], item["path"]
    local = outcome.get("local_rel") or item["local_rel"]
    saved = outcome["status"] in {"copied", "reused"}
    if not saved and db.storage_status(label, path) == "done":
        # A scoped failure cannot invalidate an independent older acquisition.
        return
    with db.conn:
        db.add_storage(label, path, local)
        if saved:
            db.conn.execute("UPDATE storage_files SET local_rel=?,status='done',error=NULL,updated_at=? WHERE root_label=? AND remote_path=?",
                            (local, engine.now_iso(), label, path))
            receipt = outcome["receipt"]
            db.conn.execute("INSERT OR REPLACE INTO file_integrity(local_rel,size_bytes,sha256,verification_status,remote_sha256,verification_detail,verified_at) VALUES(?,?,?,?,?,?,?)",
                            (local, receipt["size"], receipt["sha256"], outcome["comparison"],
                             outcome.get("remote_sha256"), outcome.get("detail"), engine.now_iso()))
        else:
            db.set_storage(label, path, "error", outcome["detail"])


def case_metadata(engine, root, scope, serial, status):
    path = root / "metadata" / "acquisition.json"
    meta = json.loads(path.read_text(encoding="utf-8")) if path.exists() else {}
    identity = dict(meta.get("device_identity") or {})
    identity.update({out: scope["identity"][key] for key, out in CASE_IDENTITY.items()})
    identity.update(manufacturer=scope["device"].get("manufacturer", ""), adb_serial=serial)
    meta.update(operation="reviewed-transfer", device_identity=identity, status=status,
                last_run_started=engine.now_iso())
    engine.atomic_json(path, meta)
    return identity


def execute(store, job, number, adb_bin, serial, transport, parent_pid, timeout=3600):
    scope = store.spec(job)
    if not scope:
        raise ValueError("Unknown transfer scope")
    root = Path(scope["destination"])
    expected = scope["identity"]
    engine = load_engine()
    db = logger = adb = None
    identity = None

    def check():
        if os.getppid() != parent_pid:
            raise StaleConnection("The workspace process ended")
        check_identity(adb_bin, transport, expected)

    try:
        store.set_attempt(job, number, "preparing")
        check()
        if directory_identity(root) != scope["destination_inode"]:
            raise ValueError("The reviewed destination changed")
        if scope["mode"] == "case":
            db = case_context(engine, scope)
            identity = case_metadata(engine, root, scope, serial, "running")
        with tempfile.TemporaryDirectory(prefix=f"copy-{job}-", dir=store.path.parent) as directory:
            spool = Path(directory)
            logger = engine.Logger(spool / "copy.log")
            adb = engine.Adb(adb_bin, serial, logger, transport_id=transport)
            verifier = engine.SourceVerifier(adb, logger)
            for row in store.iter_file_rows(job, staged_only=True):
                reconcile_publication(store, job, row, scope)
            for row in store.iter_file_rows(job):
                seq, item, old = row["seq"], row["spec"], row["current"]
                check()
                result = None
                retained_integrity = "unchecked" if old and old.get("receipt") else "not-saved"
                try:
                    store.set_attempt(job, number, "checking")
                    before = check_path(adb, engine, item)
                    observed = verifier.begin(item["path"])
                    original_hash = item["review_sha256"]
                    comparable = observed.get("before")
                    if original_hash and comparable and comparable != original_hash:
                        raise FileFailure("Phone SHA-256 differs from the reviewed file", "source-changed")
                    prior = saved_receipt(scope, old)
                    if matches(prior, old and old.get("receipt")):
                        retained_integrity = "verified"
                        if (comparable or original_hash) and (comparable or original_hash) != prior["sha256"]:
                            raise FileFailure("Saved bytes differ from the current reviewed phone file", "source-changed")
                        result = {
                            "status": "reused", "receipt": prior, "local_rel": old["local_rel"],
                            "local_integrity": "verified", "remote_sha256": comparable,
                            "comparison": "source-verified" if comparable else observed.get("status", "source-unavailable"),
                            "detail": "Saved size and SHA-256 matched the durable receipt",
                        }
                        check()
                        store.outcome(job, number, seq, result)
                    else:
                        if old and old.get("receipt"):
                            retained_integrity = "invalid"
                            store.outcome(job, number, seq, {
                                "status": "pending", "detail": "Saved file is missing or failed its receipt check",
                                "local_integrity": "invalid", "previous_local_rel": old.get("local_rel"),
                            })
                        store.set_attempt(job, number, "copying")
                        pulled = spool / "data.part"
                        pulled.unlink(missing_ok=True)
                        ok, detail = adb.pull_one(item["path"], pulled, timeout)
                        check()
                        if not ok:
                            raise FileFailure("ADB pull failed: " + detail[:400])
                        store.set_attempt(job, number, "checking")
                        after = check_path(adb, engine, item)
                        if before != after or pulled.stat().st_size != after[0]:
                            raise FileFailure("Phone file metadata or copy size changed during copying", "source-changed")
                        verification = verifier.finish(observed, item["path"], pulled)
                        comparison = verification["status"]
                        if comparison in {"source-changed", "verification-failed"}:
                            raise FileFailure(verification["detail"], comparison)
                        digest = engine.sha256_file(pulled)
                        if original_hash and digest != original_hash:
                            raise FileFailure("Copied bytes differ from the reviewed SHA-256", "source-changed")
                        result = {
                            "status": "copied", "receipt": {"size": pulled.stat().st_size, "sha256": digest},
                            "local_integrity": "verified", "comparison": comparison,
                            "remote_sha256": verification.get("remote_sha256"), "detail": verification["detail"],
                            "previous_local_rel": old.get("local_rel") if old else None,
                        }
                        publish(store, job, number, seq, item, scope, pulled, result, check)
                except (FileFailure, OSError, subprocess.TimeoutExpired) as exc:
                    check()
                    result = {
                        "status": "failed", "detail": str(exc),
                        "comparison": getattr(exc, "comparison", None) or (result or {}).get("comparison") or "source-unavailable",
                        "local_integrity": retained_integrity,
                        "retained": old if old and old.get("receipt") else None,
                    }
                    store.outcome(job, number, seq, result, keep_stage=True)
                    reconcile_publication(store, job, store.file_row(job, seq), scope)
                    result = store.file_row(job, seq)["current"]
                mirror_case(engine, db, scope, item, result)
            info = store.job(job, include_files=False)
            status = ("partial" if info["unique_saved"] else "failed") if info["failed"] else (
                "partial" if scope["partial"] or scope["exclusions"] else "complete")
            if db:
                finalize_context(engine, db, root, logger, identity,
                                 status="complete" if status == "complete" else "complete_with_errors")
            store.set_attempt(job, number, status)
            return {"complete": 0, "partial": 2, "failed": 1}[status]
    except (KeyboardInterrupt, StaleConnection) as exc:
        for row in store.iter_file_rows(job, staged_only=True):
            reconcile_publication(store, job, row, scope)
        if identity and directory_identity(root) == scope["destination_inode"]:
            case_metadata(engine, root, scope, serial, "interrupted")
        store.set_attempt(job, number, "interrupted", str(exc) or "Transfer was interrupted")
        return 130
    except Exception as exc:
        store.set_attempt(job, number, "failed", str(exc))
        raise
    finally:
        close_context(db, logger)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("journal", type=Path)
    parser.add_argument("job")
    parser.add_argument("attempt", type=int)
    parser.add_argument("adb")
    parser.add_argument("serial")
    parser.add_argument("transport")
    parser.add_argument("workspace", type=int)
    args = parser.parse_args()

    def interrupt(_sig, _frame):
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        raise KeyboardInterrupt

    signal.signal(signal.SIGTERM, interrupt)
    done = threading.Event()

    def watch_workspace():
        while not done.wait(.5):
            if os.getppid() != args.workspace:
                os.killpg(os.getpgrp(), signal.SIGTERM)
                return

    store = TransferStore(args.journal)
    with store.lock(args.job):
        threading.Thread(target=watch_workspace, daemon=True).start()
        try:
            return execute(store, args.job, args.attempt, args.adb, args.serial, args.transport, args.workspace)
        finally:
            done.set()


if __name__ == "__main__":
    raise SystemExit(main())
