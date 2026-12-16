"""Execute an immutable advanced request using the Local acquisition engine."""
from __future__ import annotations

import csv
import hashlib
import json
import os
import re
import shutil
import sqlite3
import stat
import subprocess
from pathlib import Path

from .advanced import ACTIONS, PROVIDERS
from .backend import close_context, finalize_context, load_engine, prepare_context, probe_identity
from .transfers import directory_identity, open_dir

ARTIFACT_ROOTS = {"storage", "apps", "providers", "metadata", "bugreport"}


def item(label, status, detail="", artifacts=(), **fields):
    return {"label": label, "status": status, "detail": detail, "artifacts": list(artifacts), **fields}


def operation_state(items):
    bad = {"failed", "partial", "unavailable", "restricted", "changed", "missing", "unreadable"}
    states = {row["status"] for row in items}
    if not states & bad:
        return "completed"
    if any(row["status"] in {"exported", "matched", "partial"} for row in items):
        return "partial"
    return "failed" if states & {"failed", "changed", "missing", "unreadable"} else "unavailable"


def fingerprints(root):
    csv_file = root / "manifests/files.csv"
    if csv_file.exists():
        with open_safe(csv_file) as stream:
            for row in csv.DictReader(line.decode("utf-8") for line in stream):
                yield row["relative_path"], int(row["size_bytes"]), row["sha256"], "Manifest"
    sums = root / "manifests/SHA256SUMS.txt"
    if sums.exists() and not csv_file.exists():
        with open_safe(sums) as stream:
            for line in stream:
                digest, name = line.decode("utf-8").rstrip("\n").split("  ", 1)
                yield name, None, digest, "Manifest"
    db = root / ".state/rescue.sqlite3"
    if db.exists():
        with open_safe(db):
            connection = sqlite3.connect(db.as_uri() + "?mode=ro", uri=True)
            try:
                has_receipts = connection.execute(
                    "SELECT 1 FROM sqlite_master WHERE type='table' AND name='file_integrity'"
                ).fetchone()
                if has_receipts:
                    for name, size, digest, comparison in connection.execute(
                        "SELECT local_rel,size_bytes,sha256,verification_status FROM file_integrity"
                    ):
                        label = "Saved receipt · source compared during acquisition" if comparison == "source-verified" else "Saved local receipt"
                        yield name, size, digest, label
            finally:
                connection.close()


def open_safe(path):
    with open_dir(path.parent) as fd:
        handle = os.open(path.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fd)
    if not stat.S_ISREG(os.fstat(handle).st_mode):
        os.close(handle)
        raise ValueError("Expected a regular file")
    return os.fdopen(handle, "rb")


def verify_case(scope):
    root = Path(scope["destination"])
    if directory_identity(root) != scope["case_identity"]:
        raise ValueError("The selected case moved before verification")
    checks = {}
    for name, size, digest, label in fingerprints(root):
        path = Path(name)
        if path.is_absolute() or len(path.parts) < 2 or path.parts[0] not in ARTIFACT_ROOTS or ".." in path.parts:
            raise ValueError("A saved verification record has an unsafe case-relative path")
        if not re.fullmatch(r"[a-fA-F0-9]{64}", digest):
            raise ValueError("A saved verification record has an invalid SHA-256")
        checks.setdefault(name, []).append((size, digest.lower(), label))
    if not checks:
        return [item("Saved integrity records", "unavailable",
                     "This case has no saved SHA-256 baseline. No source comparison was run.")]
    engine = load_engine()
    counts = {}
    examples = {}
    file_set = set()
    for count, (name, expectations) in enumerate(sorted(checks.items()), 1):
        status = "matched"
        try:
            with open_safe(root / name) as fp:
                checksum = hashlib.sha256()
                for block in iter(lambda: fp.read(1024 * 1024), b""):
                    checksum.update(block)
                digest = checksum.hexdigest()
                size = os.fstat(fp.fileno()).st_size
            if any(expected != digest or (expected_size is not None and size != expected_size)
                   for expected_size, expected, _ in expectations):
                status = "changed"
        except FileNotFoundError:
            status = "missing"
        except (OSError, ValueError):
            status = "unreadable"
        for _size, _digest, label in expectations:
            key = status, label
            if (key, name) in file_set:
                continue
            file_set.add((key, name))
            counts[key] = counts.get(key, 0) + 1
            sample = examples.setdefault(key, [])
            if status != "matched" and len(sample) < 30:
                sample.append(name)
        engine.progress_line("Local verification", count, len(checks))
    engine.end_progress()
    return [item(label, status, count=counts[status, label], examples=examples[status, label])
            for status, label in sorted(counts)]


def collect_storage(engine, adb, db, case, logger, scope, timeout):
    results = []
    approved = scope["roots"]
    if not approved:
        return [item("Shared storage", "unavailable", "No readable Android storage roots were available during review")]
    current = engine.discover_storage_roots(adb, None, logger)
    for root in approved:
        remote = root["remote"]
        if root not in current:
            results.append(item(remote, "unavailable", "This reviewed storage root changed or became unreadable"))
            continue
        issues = len(logger.issues)
        indexed = engine.discover_storage_files(adb, db, case, root, logger)
        if not indexed:
            results.append(item(remote, "unavailable", "Android could not provide a safe file inventory for this root"))
            continue
        engine.acquire_storage_root(adb, db, case, root, timeout, logger)
        rows = db.storage_rows(root["label"])
        files = [rel for _remote, rel, status in rows if status == "done"]
        incomplete = len(files) != len(rows) or len(logger.issues) != issues
        status = ("partial" if files else "failed") if incomplete else ("exported" if files else "empty")
        results.append(item(remote, status, f"{len(files)} of {len(rows)} indexed files saved",
                            files[:20], count=len(files)))
    return results


def export_category(action, scope, context, timeout):
    engine, adb, db, case, logger, _identity = context
    if action == "apks":
        results = engine.acquire_apks(adb, db, case, "all", timeout, logger, packages=scope["packages"])
        return [item(name, result["status"], result["detail"], result["artifacts"]) for name, result in results.items()] or [
            item("App installers", "empty", "No installed apps were returned during review")]
    if action == "appdata":
        packages = scope.get("appdata_packages", scope.get("packages"))
        results = engine.archive_debuggable_private_data(adb, case, timeout, logger, packages=packages)
        return [item(name, "exported" if result.get("archived") else result.get("status", "failed"),
                     result.get("reason", ""), [result["path"]] if result.get("archived") else [])
                for name, result in results.items()] or [item("App data", "empty", "No app data was recovered")]
    if action == "providers":
        results = engine.export_content_providers(adb, case, logger, categories=scope["providers"])
        return [item(PROVIDERS[name], result["status"], result.get("detail", ""), result.get("artifacts", []))
                for name, result in results.items()]
    if action == "metadata":
        path = "metadata/device-information.txt"
        values = dict(scope["device"])
        if not values.get("Security patch"):
            values["Security patch"] = adb.getprop("ro.build.version.security_patch")
        lines = ["Android Rescue Local device information", ""]
        lines.extend(f"{label}: {value or 'Unavailable'}" for label, value in values.items())
        engine.write_text(case / path, "\n".join(lines) + "\n")
        db.remember_file(path)
        db.commit()
        return [item("Device information", "exported", artifacts=[path], information=values)]
    if action == "bugreport":
        result = engine.run_bugreport(adb, case, timeout, logger)
        return [item(ACTIONS[action], result["status"], result.get("detail", ""), result.get("artifacts", []))]
    if action == "storage":
        return collect_storage(engine, adb, db, case, logger, scope, timeout)
    raise ValueError("Unknown acquisition category")


def execute(scope, serial, result_path, timeout):
    engine = load_engine()
    result = {"items": [], "state": "running", "artifact_count": 0}

    def persist():
        result["artifact_count"] = sum(row.get("count", len(row["artifacts"])) for row in result["items"]
                                       if row.get("category") != "hash" or row["artifacts"])
        engine.atomic_json(result_path, result)

    context = None
    try:
        action = scope["action"]
        if action == "hash":
            result["items"] = verify_case(scope)
            for row in result["items"]:
                row["category"] = "hash"
        elif action == "scrcpy":
            adb_path, _identity = probe_identity(engine, serial)
            executable = shutil.which("scrcpy")
            if not executable:
                result.update(state="unavailable", detail="Install scrcpy to use Screen control")
                persist()
                return 3
            os.environ["ADB"] = adb_path
            os.execv(executable, [executable, "--serial", serial, "--verbosity", "info"])
        else:
            case = Path(scope["destination"])
            context = prepare_context(serial, reviewed_case=case, parent_identity=scope["destination_parent"])
            result["destination_identity"] = directory_identity(case)
            acquisition = case / "metadata/acquisition.json"
            meta = json.loads(acquisition.read_text(encoding="utf-8"))
            meta.update(operation=action, reviewed_scope=scope["labels"])
            engine.atomic_json(acquisition, meta)
            persist()
            categories = [key for key in scope["categories"] if key != "hash"] if action == "auto" else [action]
            result["total_categories"] = len(categories)
            result["completed_categories"] = 0
            for index, category in enumerate(categories, 1):
                if len(categories) > 1:
                    engine.progress_line("Acquisition categories", index - 1, len(categories), ACTIONS.get(category, "Shared storage"))
                    engine.end_progress()
                try:
                    rows = export_category(category, scope, context, timeout)
                except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
                    rows = [item(ACTIONS.get(category, "Shared storage"), "failed", str(exc))]
                for row in rows:
                    row["category"] = category
                    for path in row["artifacts"]:
                        if category in {"bugreport", "appdata", "providers"}:
                            context[2].remember_file(path)
                context[2].commit()
                result["items"].extend(rows)
                result["completed_categories"] = index
                persist()
            if len(categories) > 1:
                engine.progress_line("Acquisition categories", len(categories), len(categories))
                engine.end_progress()
        result["state"] = operation_state(result["items"])
        if context:
            finalize_context(engine, context[2], context[3], context[4], context[5],
                             status={"completed": "complete", "partial": "complete_with_errors"}.get(result["state"], result["state"]))
        if "hash" in scope.get("categories", []):
            count, _size = engine.generate_hash_manifest(context[3], context[4])
            result["items"].append(item("Local SHA-256 manifest", "exported",
                                        f"{count} files hashed locally", ["manifests/files.csv", "manifests/SHA256SUMS.txt"],
                                        category="hash"))
        persist()
        if context:
            engine.atomic_json(context[3] / "reports/advanced-results.json", result)
        return {"completed": 0, "partial": 2, "unavailable": 3}.get(result["state"], 1)
    except KeyboardInterrupt:
        result["detail"] = "Collection stopped. Completed results are listed where available."
        result["state"] = "interrupted"
        persist()
        if context:
            finalize_context(engine, context[2], context[3], context[4], context[5], status="interrupted")
        return 130
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, sqlite3.Error) as exc:
        result.update(state="failed", detail=str(exc))
        persist()
        if context:
            finalize_context(engine, context[2], context[3], context[4], context[5], status="failed")
        return 1
    finally:
        if context:
            close_context(context[2], context[4])
