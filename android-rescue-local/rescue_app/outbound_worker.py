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
from .outbound import STAGING, folder_identity, settle, signature, snapshot


class Refused(ValueError):
    """An item outcome with a plain explanation and an optional row status."""

    def __init__(self, detail, status="failed"):
        super().__init__(detail)
        self.status = status


def checked(result):
    if result.returncode:
        raise ValueError((result.stderr or result.stdout or "Android refused the operation").strip()[:400])
    return result.stdout.strip()


def alive(adb):
    """Ask the pinned transport itself. An error message alone never proves a disconnect."""
    try:
        result = adb.run(["get-state"], timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return False
    return not result.returncode and result.stdout.strip() == "device"


def directory(adb, path, create=False):
    arg = quote(path)
    if create:
        checked(adb.shell("mkdir -p " + arg))
    actual = checked(adb.shell("readlink -f " + arg))
    if actual != "/storage/emulated/0" + path[len("/sdcard"):]:
        raise ValueError("Destination is unavailable or redirected. Choose a primary storage folder.")
    checked(adb.shell("test -d " + arg))


def verify(adb, path, item):
    """Return the strength of the phone-side evidence: sha256 or size."""
    if checked(adb.shell("stat -c %s " + quote(path))) != str(item["size"]):
        raise ValueError("Phone size differs from reviewed source")
    result = adb.shell("sha256sum " + quote(path), timeout=3600)
    if result.returncode and ("not found" in result.stderr or result.returncode == 127):
        return "size"
    if checked(result).split(" ", 1)[0] != item["sha256"]:
        raise ValueError("Phone SHA-256 differs from reviewed source")
    return "sha256"


def spool(item, path):
    with path.open("xb") as output:
        snapshot(Path(item["path"]), expected=item, output=output)
    return str(path)


def existing(adb, target, item):
    """Reconcile a write whose outcome was never confirmed. Never replaces anything."""
    arg = quote(target)
    if item.get("directory"):
        if adb.shell("test -d " + arg + " && test ! -L " + arg).returncode:
            raise Refused("Something else already uses this name on the phone. Nothing was replaced.", "conflict")
        return "folder"
    try:
        evidence = verify(adb, target, item)
    except ValueError:
        evidence = ""
    if evidence != "sha256":
        raise Refused("A file with this name is on the phone but couldn’t be confirmed as this copy. "
                      "Nothing was replaced. Check it on the phone.", "conflict")
    return evidence


def send(adb, item, temp, scope, mark=lambda **_: None):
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
        if item.get("reconcile") and alive(adb):
            return existing(adb, target, item), True
        if not alive(adb):
            raise ValueError("The phone stopped responding before this file was checked")
        raise Refused("A file with this name is already in the phone folder. Nothing was replaced.", "conflict")
    if item.get("directory"):
        source = Path(item["path"])
        if source.resolve(strict=True) != source or signature(source.lstat()) != item["signature"] or any(source.iterdir()):
            raise ValueError("Folder changed after review")
        mark(stage="publishing")
        checked(adb.shell("mkdir " + dest))
        directory(adb, target)
        return "folder", False
    local = spool(item, temp / "payload")
    staging = folder + "/" + STAGING + uuid.uuid4().hex
    remote = staging + "/payload"
    mark(stage="staging", staging=staging)
    checked(adb.shell("mkdir " + quote(staging)))
    try:
        checked(adb.run(["push", local, remote], timeout=86400))
        mark(stage="checking")
        verify(adb, remote, item)
        directory(adb, folder)
        if folder_identity(adb, base) != scope["folder_id"]:
            raise ValueError("Destination changed before publication")
        mark(stage="publishing")
        checked(adb.shell(f"{vacant} && mv -n {quote(remote)} {dest} && test ! -e {quote(remote)}"))
        return verify(adb, target, item), False
    finally:
        adb.shell(f"rm -f {quote(remote)}; rmdir {quote(staging)}", timeout=5)


EVIDENCE = {
    "sha256": "Size and SHA-256 matched",
    "size": "Size matched only · SHA-256 unavailable on this phone",
    "folder": "Folder created",
}
REASONS = (
    ("Source changed", "This file changed on the Mac after review. It was not sent."),
    ("Folder changed after review", "This folder changed on the Mac after review. It was not created."),
    ("No such file", "This file is no longer on the Mac. It was not sent."),
    ("differs from reviewed source", "The copy on the phone didn’t match the reviewed file, so it was not published."),
    ("destination changed", "The phone folder changed after review. Choose the folder again."),
    ("Destination changed", "The phone folder changed after review. Choose the folder again."),
    ("redirected", "The phone folder is unavailable. Choose a primary storage folder."),
    ("existing accessible shared folder", "The phone folder is no longer available."),
    ("Permission denied", "Android didn’t allow writing to this folder."),
    ("No space left", "The phone is out of storage space."),
    ("Read-only file system", "The phone folder is read-only."),
)


def explain(error):
    text = str(error)
    if isinstance(error, subprocess.TimeoutExpired):
        return "The phone took too long to respond."
    if isinstance(error, FileNotFoundError):
        return "This file is no longer on the Mac. It was not sent."
    return next((plain for needle, plain in REASONS if needle in text), "Android couldn’t complete this file.")


def unsettled(row, cause):
    row["status"] = "running"
    settle({"items": [row]}, cause)


def clean(adb, scope):
    """Remove staging left by an earlier interrupted attempt. Only names this app recorded."""
    for staging in scope.get("cleanup", []):
        if re.fullmatch(re.escape(scope["phone"]) + r"(/[^/]+)*/" + re.escape(STAGING) + "[0-9a-f]{32}", staging):
            adb.shell(f"rm -f {quote(staging + '/payload')}; rmdir {quote(staging)}", timeout=15)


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
    return f"Package Manager verified version {version[1]} · {len(paths)} {'APK' if len(paths) == 1 else 'APKs'}"


def execute(scope, serial, result):
    engine = load_engine()
    sending = scope["action"] == "send"
    jobs = scope["files"] if sending else apk.plans(scope["files"], scope["split"])
    name = (lambda job: job["target"]) if sending else (lambda job: job["package"])
    waiting = "Waiting to send" if sending else "Waiting to install"
    fresh = [dict(label=name(job), status="pending", detail=waiting,
                  **({"source": job["path"], "size": job["size"], "directory": bool(job.get("directory"))} if sending else {})) for job in jobs]
    carried = [dict(row, carried=True) for row in scope.get("carried", [])]
    order = {label: index for index, label in enumerate(scope.get("order", []))}
    rows = sorted(carried + fresh, key=lambda row: order.get(row["label"], len(order)))
    report = dict(items=rows, state="running", total_categories=len(jobs), completed_categories=0,
                  attempt=scope.get("attempt", 1))

    def save():
        report["confirmed"] = sum(row["status"] == "completed" for row in rows)
        engine.atomic_json(result, report)

    passed, row, code = 0, None, 1
    try:
        binary, _ = probe_identity(engine, serial)
        adb = engine.Adb(binary, serial, None, transport_id=os.environ["ANDROID_RESCUE_EXPECTED_TRANSPORT_ID"])
        if sending:
            clean(adb, scope)
        lost = False
        for job, row in zip(jobs, fresh):
            row.update(status="running", detail="Sending and verifying" if sending else
                       "Installation pending · if interrupted check Android before retrying")
            save()

            def mark(**values):
                row.update(values)
                save()
            try:
                with tempfile.TemporaryDirectory(prefix="rescue-send-") as folder:
                    if sending:
                        evidence, found = send(adb, job, Path(folder), scope, mark)
                        row.update(detail="Already on the phone · " + EVIDENCE[evidence] if found else EVIDENCE[evidence],
                                   verification=evidence, **({"sha256": job["sha256"]} if evidence == "sha256" else {}))
                    else:
                        row.update(detail=install(adb, job, Path(folder)))
                row.update(status="completed")
                row.pop("staging", None)
                passed += 1
            except (OSError, ValueError, subprocess.TimeoutExpired) as exc:
                if sending and not alive(adb):
                    row["technical"] = str(exc)[:600]
                    unsettled(row, "The phone disconnected")
                    lost = True
                elif isinstance(exc, Refused):
                    row.update(status=exc.status, detail=str(exc))
                elif sending:
                    row.update(status="uncertain" if row.get("stage") == "publishing" else "failed",
                               detail=explain(exc), technical=str(exc)[:600])
                else:
                    reason, _, technical = str(exc).partition(" · ")
                    row.update(status="failed", detail=reason if not isinstance(exc, subprocess.TimeoutExpired) else
                               "Timed out. Check installed apps before retrying.",
                               **({"technical": technical} if technical else {}))
            row.pop("stage", None)
            report["completed_categories"] += 1
            save()
            engine.progress_line("Sending files" if sending else "Installing apps",
                                 report["completed_categories"], len(jobs))
            if lost:
                break
        if lost:
            for later in fresh:
                if later["status"] == "pending" and later is not row:
                    later["detail"] = "Not sent. The phone disconnected first."
            report.update(state="interrupted", reason="connection-lost",
                          detail="The phone disconnected. Nothing more was written.")
            code = 4
        else:
            kept = sum(row["status"] == "completed" for row in carried)
            code = 0 if passed == len(jobs) and kept == len(carried) else 2 if passed or kept else 1
            report.update(state=("completed", "failed", "partial")[code],
                          detail="" if not code else "Some items need attention.")
    except KeyboardInterrupt:
        if row and row["status"] == "running":
            if sending:
                unsettled(row, "Work stopped")
            else:
                row.update(status="uncertain", detail="Outcome unconfirmed. Check the phone before retrying.")
        report.update(state="interrupted")
    except (RuntimeError, OSError, ValueError, subprocess.TimeoutExpired) as exc:
        report.update(state="failed", detail=str(exc))
    save()
    return code
