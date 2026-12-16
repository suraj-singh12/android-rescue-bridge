"""Execute an immutable outbound review on one pinned transport."""
from __future__ import annotations

import os
import re
import subprocess
import tempfile
import uuid
from pathlib import Path
from shlex import quote

from . import apk
from .backend import load_engine, probe_identity
from .outbound import folder_identity, signature, snapshot


def checked(result):
    if result.returncode:
        raise ValueError((result.stderr or result.stdout or "Android refused the operation").strip()[:400])
    return result.stdout.strip()


def directory(adb, path, create=False):
    arg = quote(path)
    if create:
        checked(adb.shell("mkdir -p " + arg))
    actual = checked(adb.shell("readlink -f " + arg))
    if actual != "/storage/emulated/0" + path[len("/sdcard"):]:
        raise ValueError("Destination is unavailable or redirected. Choose a primary storage folder.")
    checked(adb.shell("test -d " + arg))


def verify(adb, path, item):
    if checked(adb.shell("stat -c %s " + quote(path))) != str(item["size"]):
        raise ValueError("Phone size differs from reviewed source")
    result = adb.shell("sha256sum " + quote(path), timeout=3600)
    if result.returncode and ("not found" in result.stderr or result.returncode == 127):
        return "Size matched only · SHA-256 unavailable"
    if checked(result).split(" ", 1)[0] != item["sha256"]:
        raise ValueError("Phone SHA-256 differs from reviewed source")
    return "Size and SHA-256 matched · " + item["sha256"]


def spool(item, path):
    with path.open("xb") as output:
        snapshot(Path(item["path"]), expected=item, output=output)
    return str(path)


def send(adb, item, temp, scope):
    base = scope["phone"]
    if folder_identity(adb, base) != scope["folder_id"]:
        raise ValueError("The reviewed destination changed. Select the folder again.")
    target = item["target"]
    directory(adb, base)
    folder = base
    for part in target[len(base) + 1:].split("/")[:-1]:
        folder += "/" + part
        directory(adb, folder, True)
    dest = quote(target)
    vacant = f"test ! -e {dest} && test ! -L {dest}"
    if adb.shell(vacant).returncode:
        raise ValueError("Destination already exists or is inaccessible. Choose another folder.")
    if item.get("directory"):
        source = Path(item["path"])
        if source.resolve(strict=True) != source or signature(source.lstat()) != item["signature"] or any(source.iterdir()):
            raise ValueError("Folder changed after review")
        checked(adb.shell("mkdir " + dest))
        directory(adb, target)
        return "Folder created"
    local = spool(item, temp / "payload")
    staging = folder + "/.rescue-" + uuid.uuid4().hex
    remote = staging + "/payload"
    checked(adb.shell("mkdir " + quote(staging)))
    try:
        checked(adb.run(["push", local, remote], timeout=86400))
        verify(adb, remote, item)
        directory(adb, folder)
        if folder_identity(adb, base) != scope["folder_id"]:
            raise ValueError("Destination changed before publication")
        checked(adb.shell(f"{vacant} && mv -n {quote(remote)} {dest} && test ! -e {quote(remote)}"))
        return verify(adb, target, item)
    finally:
        adb.shell(f"rm -f {quote(remote)}; rmdir {quote(staging)}", timeout=5)


def install(adb, group, temp):
    name, parts = group["package"], group["parts"]
    paths = [spool(parts[key], temp / f"part{i}.apk") for i, key in enumerate(sorted(parts))]
    packages = checked(adb.shell("pm list packages -u"))
    if not packages.startswith("package:"):
        raise ValueError("Cannot verify existing packages. Installation blocked.")
    if "package:" + name in packages.splitlines():
        raise ValueError("Already installed or retained by Android. Replacement is disabled.")
    verb = "install-multiple" if len(parts) > 1 else "install"
    result = adb.run([verb, "-R", *paths], timeout=1800)
    message = (result.stdout + "\n" + result.stderr).strip()
    if result.returncode or "Success" not in message.splitlines():
        reasons = {
            "USER_RESTRICTED": "Android or device policy denied installation",
            "VERSION_DOWNGRADE": "Android refused an older version",
            "UPDATE_INCOMPATIBLE": "Signing certificate conflict",
            "INCONSISTENT_CERTIFICATES": "APK signatures disagree",
            "MISSING_SPLIT": "Include all required splits",
            "NO_MATCHING_ABIS": "Unsupported CPU architecture",
            "INSUFFICIENT_STORAGE": "Free space on the phone",
            "ALREADY_EXISTS": "Replacement is disabled",
        }
        reason = next((v for k, v in reasons.items() if k in message),
                      "Installation unconfirmed. Check Android before retrying")
        raise ValueError(reason + " · " + message[-500:])
    paths = checked(adb.shell("pm path " + name)).splitlines()
    info = checked(adb.shell("dumpsys package " + name))
    version = re.search(r"\bversionCode=(\d+)", info)
    splits = re.search(r"\bsplits=\[([^\]]*)\]", info)
    if (len(paths) != len(parts) or not all(p.startswith("package:") for p in paths)
            or not version or int(version[1]) != group["version"]
            or len(parts) > 1 and (not splits or set(splits[1].split(", ")) != (set(parts) - {""}) | {"base"})):
        raise ValueError("Android reported success but package, version or splits are unconfirmed. Check the phone.")
    return f"Package Manager verified version {version[1]} · {len(paths)} APK(s)"


def execute(scope, serial, result):
    engine = load_engine()
    sending = scope["action"] == "send"
    jobs = scope["files"] if sending else apk.plans(scope["files"], scope["split"])
    rows = []
    report = dict(items=rows, state="running", total_categories=len(jobs), completed_categories=0)
    passed = 0
    try:
        binary, _ = probe_identity(engine, serial)
        adb = engine.Adb(binary, serial, None, transport_id=os.environ["ANDROID_RESCUE_EXPECTED_TRANSPORT_ID"])
        for job in jobs:
            label = job["target"] if sending else job["package"]
            row = dict(label=label, status="running", detail="Staging and verifying" if sending else
                       "Installation pending · if interrupted check Android before retrying")
            rows.append(row)
            engine.atomic_json(result, report)
            try:
                with tempfile.TemporaryDirectory(prefix="rescue-send-") as folder:
                    detail = (send(adb, job, Path(folder), scope) if sending else
                              install(adb, job, Path(folder)))
                row.update(status="completed", detail=detail)
                passed += 1
            except (OSError, ValueError, subprocess.TimeoutExpired) as exc:
                row.update(status="failed", detail=str(exc) if not isinstance(exc, subprocess.TimeoutExpired)
                           else "Timed out. Check the destination or installed apps before retrying.")
            report["completed_categories"] = len(rows)
            engine.atomic_json(result, report)
            engine.progress_line("Sending files" if sending else "Installing apps", len(rows), len(jobs))
        code = 0 if passed == len(jobs) else 2 if passed else 1
        report.update(state=("completed", "failed", "partial")[code],
                      detail="" if not code else f"{passed} of {len(jobs)} confirmed. Check individual results.")
    except KeyboardInterrupt:
        if rows and rows[-1]["status"] == "running":
            rows[-1].update(status="interrupted", detail="Outcome unconfirmed. Check the phone before retrying.")
        report.update(state="interrupted")
        code = 1
    except (RuntimeError, OSError, ValueError, subprocess.TimeoutExpired) as exc:
        report.update(state="failed", detail=str(exc))
        code = 1
    engine.atomic_json(result, report)
    return code
