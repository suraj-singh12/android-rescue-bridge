"""Freeze local selections for both Mac ADB and workspace reviews."""
from __future__ import annotations

import hashlib
import json
import os
import shlex
import stat
import subprocess
import sys
from pathlib import Path

from . import apk
from .backend import load_engine


TITLES = {"send": "Send to phone", "install": "Install apps"}
STAGING = ".rescue-"
RETRYABLE = {"failed", "partial", "interrupted", "cancelled"}


def name_of(item):
    return item["target"] if "target" in item else item["apk"][0]


def settle(result, cause="Work stopped"):
    """Describe items left in flight by a worker that could not finish its own report."""
    for row in result.get("items", []):
        if row.get("status") != "running":
            continue
        if "source" not in row or row.get("stage") == "publishing":
            row.update(status="uncertain", detail=cause + " before the result was confirmed. "
                       "Check the phone. Retry checks it before sending anything.")
        else:
            row.update(status="pending", detail=cause + " before this item was published. It is not in the phone folder.")
        row.pop("stage", None)
    return result


def unchanged(item):
    try:
        path = Path(item["path"])
        return path.resolve(strict=True) == path and signature(path.lstat()) == item["signature"]
    except OSError:
        return False


def remaining(scope, result):
    """Split a finished attempt into confirmed rows to keep and reviewed items still to do."""
    # A retry that never started has no report of its own. Its carried rows are still the record.
    rows = {row["label"]: row for row in scope.get("carried", [])}
    rows.update((row["label"], row) for row in settle(result).get("items", []))
    kept = [dict(row) for row in rows.values() if row["status"] == "completed"]
    done = {row["label"] for row in kept}
    # Rows an earlier retry left out stay visible; they are never sent by a retry.
    reviewed = {name_of(item) for item in scope["files"]}
    kept += [{k: v for k, v in row.items() if k != "carried"} for row in rows.values()
             if row["status"] != "completed" and row["label"] not in reviewed]
    # One changed APK leaves out its whole application. A reduced split set is never installed.
    stale = {name_of(item): item["path"] for item in reversed(scope["files"])
             if name_of(item) not in done and not unchanged(item)}
    changed = [dict(label=name, status="failed", source=source,
                    detail="Changed or missing on the Mac since the review. Start a new send for this item.")
               for name, source in reversed(list(stale.items()))]
    files = []
    for item in scope["files"]:
        name = name_of(item)
        if name in done or name in stale:
            continue
        item = dict(item)
        # The check stays until an attempt reaches this item, however often the phone drops first.
        if "target" in item and rows.get(name, {}).get("status") == "uncertain":
            item["reconcile"] = True
        files.append(item)
    cleanup = list(scope.get("cleanup", [])) + [row["staging"] for row in rows.values() if row.get("staging")]
    order = scope.get("order") or [name_of(item) for item in scope["files"]]
    return files, kept + changed, cleanup, order


USAGE = 'push "/absolute/Mac/path" "/sdcard/Download/" · install "/absolute/app.apk" · install-multiple "/absolute/base.apk" "/absolute/split.apk"'


def choose(data):
    from .transfer_api import exact_fields
    exact_fields(data, {"kind"})
    kind = data.get("kind")
    if sys.platform != "darwin" or kind not in ("file", "folder"):
        raise ValueError("Enter absolute local paths or use the native picker on macOS")
    script = """const app = Application.currentApplication()
app.includeStandardAdditions = true
JSON.stringify(app.%s({multipleSelectionsAllowed:true}).map(p => p.toString()))""" % (
        "chooseFolder" if kind == "folder" else "chooseFile")
    result = subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", script],
                            capture_output=True, text=True, timeout=300)
    if result.returncode and "-128" not in result.stderr:
        raise ValueError("Picker unavailable. Paste absolute paths instead.")
    return {"paths": json.loads(result.stdout) if not result.returncode else []}


def command_scope(command, generation):
    if command.lstrip().startswith("pull"):
        return None
    words = shlex.split(command)
    if not words or words[0] not in ("push", "install", "install-multiple"):
        return None
    verb = words.pop(0)
    if verb == "push" and len(words) == 2:
        return dict(action="send", generation=generation, paths=words[:1], phone=words[1])
    if (verb == "install" and len(words) == 1) or (verb == "install-multiple" and len(words) >= 2):
        return dict(action="install", generation=generation, paths=words, split=verb == "install-multiple")
    raise ValueError(USAGE)


def safe_name(name):
    if not name or name in (".", "..") or any(ord(c) < 32 or ord(c) == 127 for c in name):
        raise ValueError("Choose literal names without control characters or traversal")


def phone_path(path):
    if not isinstance(path, str):
        raise ValueError("Choose a shared storage folder")
    for root in ("/storage/emulated/0", "/storage/self/primary", "/sdcard"):
        if path == root or path.startswith(root + "/"):
            parts = path.rstrip("/").split("/")[len(root.split("/")):]
            for name in parts:
                safe_name(name)
            if parts and parts[0].lower() == "android":
                break
            return "/".join(["/sdcard", *parts])
    raise ValueError("Use primary shared storage outside Android, such as /sdcard/Download")


def signature(info):
    return [info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns]


def folder_identity(adb, path):
    arg = shlex.quote(path)
    result = adb.shell(f"test -d {arg} && stat -c %d:%i {arg}", timeout=15)
    value = result.stdout.strip()
    if result.returncode or not value or not all(n.isdigit() for n in value.split(":")):
        raise ValueError("Choose an existing accessible shared folder on the phone")
    return value


def snapshot(path, *, expected=None, output=None, package=False, cancel=None):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or path.resolve(strict=True) != path:
        raise ValueError("Choose regular files without symbolic links")
    digest = hashlib.sha256()
    with open(path, "rb", opener=lambda p, f: os.open(p, f | os.O_NOFOLLOW | os.O_NONBLOCK)) as stream:
        if signature(os.fstat(stream.fileno())) != signature(info):
            raise ValueError("Source changed during selection")
        while block := stream.read(1024 * 1024):
            if cancel and cancel.is_set():
                raise ValueError("Review cancelled")
            digest.update(block)
            if output:
                output.write(block)
        item = dict(path=str(path), size=info.st_size, signature=signature(info), sha256=digest.hexdigest())
        if package:
            if path.suffix.lower() != ".apk":
                raise ValueError("Select .apk files only")
            item["apk"] = list(apk.identify(stream))
        if signature(path.lstat()) != signature(info) or expected and any(expected[k] != v for k, v in item.items()):
            raise ValueError("Source changed. Review the files again.")
    return item


def plan(app, data, cancel=None):
    from .transfer_api import exact_fields, generation_of
    exact_fields(data, {"action", "paths", "phone", "split", "generation"})
    gen = generation_of(data)
    action, paths, split = data.get("action"), data.get("paths"), data.get("split", False)
    if action not in ("send", "install") or type(split) is not bool or not isinstance(paths, list) or not paths:
        raise ValueError("Choose files to send or APKs to install")
    app.transfers.fresh(gen)
    with app.conn.verified(gen) as binding:
        identity = {key: binding.identity[key] for key in app.conn.MATCH_PROPS}
        scope = dict(action=action, identity=identity, generation=gen, device={"Model": identity["ro.product.model"]},
                     files=[], labels=[], split=split)
    sending = action == "send"
    if (not sending and "phone" in data) or (sending and split):
        raise ValueError("Unexpected options for this operation")
    if sending:
        scope["phone"] = phone_path(data.get("phone"))
    seen = set()

    def visit(path, relative):
        safe_name(path.name)
        info = path.lstat()
        if stat.S_ISDIR(info.st_mode) and sending:
            children = sorted(path.iterdir())
            if not children:
                target = phone_path(scope["phone"] + "/" + relative)
                if target.casefold() in seen:
                    raise ValueError("Duplicate destination")
                seen.add(target.casefold())
                scope["files"].append(dict(path=str(path), target=target, directory=True,
                                           signature=signature(info), size=0))
            for child in children:
                visit(child, relative + "/" + child.name)
            return
        item = snapshot(path, package=not sending, cancel=cancel)
        if sending:
            item["target"] = phone_path(scope["phone"] + "/" + relative)
            if item["target"].casefold() in seen:
                raise ValueError("Two selected files have the same destination")
            seen.add(item["target"].casefold())
        scope["files"].append(item)

    for raw in paths:
        if not isinstance(raw, str) or not raw.startswith("/") or ".." in Path(raw).parts:
            raise ValueError("Use absolute Mac paths without traversal")
        path = Path(raw)
        if str(path) == "/" or path.resolve(strict=True) != path:
            raise ValueError("Choose a specific file or folder without symbolic links")
        visit(path, path.name)
    if sending:
        adb = load_engine().Adb(app.adb_path, binding.serial, None, transport_id=binding.transport_id)
        adb.cancel_event = cancel
        scope["folder_id"] = folder_identity(adb, scope["phone"])
        scope["order"] = [item["target"] for item in scope["files"]]
    return describe(scope)


def describe(scope):
    files = scope["files"]
    if scope["action"] == "install":
        groups = apk.plans(files, scope["split"])
        scope["labels"] = [f"{g['package']} · version {g['version']} · {len(g['parts'])} {'APK' if len(g['parts']) == 1 else 'APKs'}" for g in groups]
    else:
        count = sum(not f.get("directory") for f in files)
        empty = len(files) - count
        summary = f"{count} file" + ("" if count == 1 else "s")
        if empty:
            summary += f" · {empty} empty folder" + ("" if empty == 1 else "s")
        scope["labels"] = [summary, scope["phone"]]
    selection = []
    for item in files:
        detail = "empty folder" if item.get("directory") else f"{item['size']:,} bytes"
        label = f"{item['path']} ({detail})"
        if "target" in item:
            label += " → " + item["target"]
        else:
            package, _, split = item["apk"]
            label += f" · {package} / {split or 'base'}"
        selection.append(label)
    scope["selection"] = selection
    scope["items"] = [dict(name=name_of(item), source=item["path"], size=item["size"],
                           directory=bool(item.get("directory")), check=bool(item.get("reconcile"))) for item in files]
    scope["total"] = sum(f["size"] for f in files)
    carried = scope.get("carried", [])
    scope["kept"] = sum(row["status"] == "completed" for row in carried)
    scope["skipped"] = [row["label"] for row in carried if row["status"] != "completed"]
    return scope
