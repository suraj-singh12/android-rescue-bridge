"""Admission and results for the workspace's reviewed advanced operations."""
from __future__ import annotations

import json
import shutil
import stat
import sys
import tempfile
import threading
import time
import uuid
from pathlib import Path

from . import outbound
from .backend import load_engine
from .connection import StaleConnection
from .operations import ACTIVE_STATES
from .transfer_api import exact_fields, generation_of
from .transfers import directory_identity, directory_path, open_dir

ACTIONS = {
    "apks": "App installers",
    "appdata": "App data",
    "providers": "Android exports",
    "metadata": "Device information",
    "bugreport": "Android bug report",
    "hash": "Verification report",
    "auto": "Comprehensive acquisition",
    "scrcpy": "Screen control",
}
CATEGORIES = {
    "storage": "Shared storage",
    "apks": ACTIONS["apks"],
    "appdata": ACTIONS["appdata"],
    "providers": ACTIONS["providers"],
    "metadata": ACTIONS["metadata"],
    "bugreport": ACTIONS["bugreport"],
    "hash": "Local SHA-256 manifest",
}
PROVIDERS = {
    "call_log": "Call history", "sms": "SMS messages", "mms": "MMS messages",
    "contacts_phones": "Contact phone numbers", "calendar_events": "Calendar events",
}
DEVICE_FIELDS = {
    "ro.product.manufacturer": "Manufacturer", "ro.product.model": "Model",
    "ro.product.device": "Device", "ro.build.version.release": "Android version",
    "ro.build.version.sdk": "API level", "ro.build.version.security_patch": "Security patch",
    "ro.build.fingerprint": "Build fingerprint",
}

REVIEW_SECONDS = 15 * 60


def device_summary(identity):
    return {label: identity.get(prop, "") for prop, label in DEVICE_FIELDS.items()}


def read_case_file(case, relative, limit):
    """Read a regular case file without following any symlink in the path."""
    import os
    path = case / relative
    with open_dir(path.parent) as fd:
        raw = os.open(path.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fd)
    with os.fdopen(raw, "rb") as stream:
        if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
            raise ValueError("The saved result is not a regular file")
        return stream.read(limit)


class AdvancedAPI:
    def __init__(self, app, directory):
        self.app = app
        self.directory = directory
        self.reviews = {}
        self.inventory_slots = threading.BoundedSemaphore(2)

    def fresh(self, generation):
        self.app.transfers.fresh(generation)

    def inventory(self, data):
        exact_fields(data, {"action", "generation"})
        action = data.get("action")
        if not isinstance(action, str) or action not in ACTIONS or action == "hash":
            raise ValueError("Choose an advanced workflow")
        generation = generation_of(data)
        if not self.inventory_slots.acquire(blocking=False):
            raise ValueError("An inventory is already loading. Try again shortly")
        try:
            return self._inventory(action, generation)
        finally:
            self.inventory_slots.release()

    def _inventory(self, action, generation):
        self.fresh(generation)
        engine = load_engine()
        with self.app.conn.verified(generation) as binding:
            identity = dict(binding.identity)
        payload = {"inventory": uuid.uuid4().hex, "action": action,
                   "generation": generation, "device": device_summary(identity)}
        with tempfile.TemporaryDirectory(prefix="rescue-inventory-") as temp:
            logger = engine.Logger(Path(temp) / "probe.log")
            try:
                adb = engine.Adb(self.app.adb_path, binding.serial, logger, transport_id=binding.transport_id)
                if action in {"apks", "appdata", "auto"}:
                    all_apps = engine.get_packages(adb, False)
                    third_party = set(engine.get_packages(adb, True))
                    rows = [{"id": pkg, "third_party": pkg in third_party} for pkg in all_apps]
                    if action == "appdata":
                        for row in rows:
                            with self.app.conn.verified(generation):
                                pass
                            row.update(engine.probe_app_data(adb, row["id"]))
                    payload["apps"] = rows
                if action == "auto":
                    payload["roots"] = engine.discover_storage_roots(adb, None, logger)
                if action == "metadata":
                    payload["device"]["Security patch"] = adb.getprop("ro.build.version.security_patch")
                if action == "scrcpy":
                    payload["available"] = bool(shutil.which("scrcpy"))
            finally:
                logger.close()
        with self.app.transfers.lock, self.app.conn.verified(generation):
            self._remember(payload["inventory"], payload)
        return payload

    def _remember(self, token, payload):
        now = time.monotonic()
        self.reviews = {key: row for key, row in self.reviews.items() if row["expires"] > now}
        if len(self.reviews) >= 32:
            self.reviews.pop(next(iter(self.reviews)))
        self.reviews[token] = {"expires": now + REVIEW_SECONDS, "payload": payload}

    def _recall(self, token):
        row = self.reviews.get(token) if isinstance(token, str) else None
        if not row or row["expires"] <= time.monotonic():
            raise ValueError("This review expired. Open the workflow and review the scope again")
        return row["payload"]

    @staticmethod
    def _selection(values, choices):
        if (not isinstance(values, list) or not values or len(values) > len(choices)
                or any(not isinstance(value, str) or value not in choices for value in values)
                or len(set(values)) != len(values)):
            raise ValueError("Choose one or more items from the available list")
        return values

    def _destination(self, raw, action):
        base = directory_path(raw)
        parent = directory_identity(base, create=True)
        case = base / f"{action}-{time.strftime('%Y%m%d-%H%M%S')}-{uuid.uuid4().hex[:10]}"
        return {"destination": str(case), "destination_parent": parent}

    def review(self, data):
        exact_fields(data, {"inventory", "action", "generation", "selected", "destination", "case"})
        action = data.get("action")
        if not isinstance(action, str) or action not in ACTIONS:
            raise ValueError("Choose an advanced workflow")
        if action == "hash":
            with self.app.transfers.lock:
                case = self.app.registered_case(directory_path(data.get("case")))
                scope = {"action": action, "destination": str(case),
                         "case_identity": directory_identity(case), "labels": ["Local SHA-256 verification"]}
                return self._review(scope)
        generation = generation_of(data)
        with self.app.transfers.lock, self.app.conn.verified(generation) as binding:
            inventory = self._recall(data.get("inventory"))
            if inventory.get("action") != action or inventory.get("generation") != generation or "inventory" not in inventory:
                raise StaleConnection("Review the scope on the intended verified connection")
            scope = {"action": action, "generation": generation, "device": inventory["device"],
                     "identity": {key: binding.identity[key] for key in self.app.conn.MATCH_PROPS}}
            if action != "scrcpy":
                scope.update(self._destination(data.get("destination"), action))
            selected = data.get("selected")
            if action in {"apks", "appdata"}:
                packages = {row["id"] for row in inventory["apps"]
                            if action == "apks" or row["status"] == "accessible"}
                scope["packages"] = self._selection(selected, packages)
                scope["labels"] = scope["packages"]
            elif action == "providers":
                scope["providers"] = self._selection(selected, PROVIDERS)
                scope["labels"] = [PROVIDERS[key] for key in scope["providers"]]
            elif action == "auto":
                scope["categories"] = self._selection(selected, CATEGORIES)
                if scope["categories"] == ["hash"]:
                    raise ValueError("Choose data to save or use Verification report for an existing case")
                scope["labels"] = [CATEGORIES[key] for key in scope["categories"]]
                if "apks" in scope["categories"]:
                    scope["packages"] = [row["id"] for row in inventory["apps"]]
                    scope["labels"].append(f"All {len(scope['packages'])} inventoried apps, including system apps")
                if "appdata" in scope["categories"]:
                    scope["appdata_packages"] = [row["id"] for row in inventory["apps"]]
                    scope["labels"].append("All inventoried apps that allow run-as")
                if "providers" in scope["categories"]:
                    scope["providers"] = list(PROVIDERS)
                    scope["labels"].extend(PROVIDERS.values())
                if "storage" in scope["categories"]:
                    scope["roots"] = inventory["roots"]
                    scope["labels"] += [root["remote"] for root in scope["roots"]]
            elif selected:
                raise ValueError("This workflow does not take a selection")
            else:
                scope["labels"] = [ACTIONS[action]]
            if action == "scrcpy" and not inventory["available"]:
                raise ValueError("Install scrcpy and reopen Screen control")
            return self._review(scope)

    def outbound_review(self, data):
        scope = outbound.plan(self.app, data)
        with self.app.transfers.lock, self.app.conn.verified(scope["generation"]):
            return self._review(scope)

    def _review(self, scope):
        token = uuid.uuid4().hex
        self._remember(token, scope)
        return {"review": token, **{key: scope[key] for key in
                                    ("action", "generation", "device", "labels", "destination", "phone", "selection", "total",
                                     "attempt", "kept", "skipped", "items", "conflicts") if key in scope}}

    def start(self, data):
        exact_fields(data, {"review"})
        with self.app.transfers.lock:
            scope = self._recall(data.get("review"))
            if "labels" not in scope:
                raise ValueError("Review the exact scope and destination before starting")
        if "generation" in scope:
            self.fresh(scope["generation"])
        with self.app.transfers.lock:
            if self._recall(data.get("review")) is not scope:
                raise ValueError("This review was already used")
            op = self._submit(scope)
            del self.reviews[data["review"]]
        return {"id": op.id}

    def _submit(self, scope):
        action = scope["action"]
        if action == "hash":
            root = self.app.registered_case(directory_path(scope["destination"]))
            if directory_identity(root) != scope["case_identity"]:
                raise ValueError("The selected case moved or changed after review")
            self.app.transfers.check_available(None, root)
            return self._submit_process(scope)
        with self.app.conn.verified(scope["generation"]) as binding:
            if action in outbound.TITLES:
                if any(binding.identity[k] != v for k, v in scope["identity"].items()):
                    raise StaleConnection("Review again on the original phone")
                if any(op.kind in outbound.TITLES and op.state in ACTIVE_STATES for op in self.app.ops.list()):
                    raise ValueError("Wait for the current send or installation to finish")
                return self._submit_process(scope, binding)
            if action == "scrcpy":
                if not shutil.which("scrcpy"):
                    raise ValueError("scrcpy is no longer available")
                if any(op.kind == "scrcpy" and op.state in ACTIVE_STATES for op in self.app.ops.list()):
                    raise ValueError("Stop the existing screen control session first")
            else:
                root = directory_path(scope["destination"])
                if directory_identity(root.parent) != scope["destination_parent"] or root.exists():
                    raise ValueError("The reviewed destination moved or is already in use")
            return self._submit_process(scope, binding)

    def _submit_process(self, scope, binding=None):
        op_id = uuid.uuid4().hex
        result = self.directory / f"{op_id}.json"
        request = self.directory / f"{op_id}.request"
        self.directory.mkdir(mode=0o700, parents=True, exist_ok=True)
        load_engine().atomic_json(request, scope)
        env = self.app.worker_environment(binding) if binding else {"PYTHONPATH": str(Path(__file__).resolve().parents[1])}
        command = [sys.executable, "-m", "rescue_app.worker", "--reviewed", str(request),
                   "--result", str(result)]
        if binding:
            command += ["--serial", binding.serial]
        action = scope["action"]
        title = outbound.TITLES[action] if action in outbound.TITLES else ACTIONS[action]
        return self.app.ops.submit_process(
            action, binding.serial if binding else "", title, command,
            case_path="case:" + scope["destination"] if "destination" in scope else "",
            env=env, operation_id=op_id, connection_generation=scope.get("generation"),
            initial_progress={"advanced_scope": scope, "advanced_result": str(result)},
        )

    def retry(self, data):
        exact_fields(data, {"id", "generation"})
        op = self.app.ops.get(data.get("id")) if isinstance(data.get("id"), str) else None
        if not op or op.state.value not in {"failed", "partial", "interrupted", "cancelled", "unavailable"}:
            raise ValueError("Choose an ended activity that can be retried")
        old = op.progress.get("advanced_scope")
        if not old:
            raise ValueError("Open the workflow to review a fresh request")
        with self.app.transfers.lock:
            scope = dict(old)
            if "generation" in scope:
                generation = generation_of(data)
                with self.app.conn.verified(generation) as binding:
                    if any(binding.identity[key] != value for key, value in scope["identity"].items()):
                        raise StaleConnection("Retry requires the original verified phone and build")
                scope["generation"] = generation
                if scope["action"] in outbound.TITLES:
                    files, carried, cleanup, order = outbound.remaining(scope, self.results(op))
                    if not files:
                        raise ValueError("Nothing is left to retry. Start a new send for changed files."
                                         if any(row["status"] != "completed" for row in carried) else
                                         "All items already confirmed")
                    scope.update(files=files, carried=carried, cleanup=cleanup, order=order,
                                 attempt=scope.get("attempt", 1) + 1, previous=op.id)
                    if "phone" in scope:
                        adb = load_engine().Adb(self.app.adb_path, binding.serial, None, transport_id=binding.transport_id)
                        try:
                            same = outbound.folder_identity(adb, scope["phone"]) == scope["folder_id"]
                        except ValueError:
                            same = False
                        if not same:
                            raise ValueError("The phone folder changed or is no longer available. Start a new send.")
                        scope["conflicts"] = outbound.occupied(adb, scope)
                    outbound.describe(scope)
                if "destination" in scope:
                    base = str(Path(scope["destination"]).parent)
                    if directory_identity(directory_path(base)) != scope["destination_parent"]:
                        raise ValueError("The previous output folder moved or changed")
                    scope.update(self._destination(base, scope["action"]))
            return self._review(scope)

    def results(self, op):
        path = op.progress.get("advanced_result")
        if path:
            try:
                return json.loads(Path(path).read_text(encoding="utf-8"))
            except (OSError, ValueError):
                pass
        return {}

    def artifact(self, data):
        exact_fields(data, {"id", "path"})
        op = self.app.ops.get(data.get("id")) if isinstance(data.get("id"), str) else None
        if not op or not op.case_path.startswith("case:"):
            raise ValueError("Choose an activity with a saved case")
        root = directory_path(op.case_path[5:])
        result = self.results(op)
        if not result.get("destination_identity") or directory_identity(root) != result["destination_identity"]:
            raise ValueError("The saved case moved or changed")
        relative = data.get("path")
        if relative is None:
            return root, False
        artifacts = {name for row in result.get("items", []) for name in row.get("artifacts", [])}
        if not isinstance(relative, str) or relative not in artifacts or Path(relative).is_absolute() or ".." in Path(relative).parts:
            raise ValueError("Choose a file from the saved results")
        read_case_file(root, relative, 0)
        return root / relative, True
