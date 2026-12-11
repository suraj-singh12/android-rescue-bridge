"""Admission and typed workspace API for reviewed transfers."""
from __future__ import annotations

import json
import os
import stat
import subprocess
import sys
import threading
import time
import uuid
from pathlib import Path

from .backend import load_engine
from .connection import ConnectionManager, StaleConnection
from .operations import ACTIVE_STATES, OperationState
from .storage import literal_phone_path, scoped_metadata, transfer_scope
from .transfer_worker import reconcile_publication
from .transfers import (CASE_IDENTITY, PULL_USAGE, TransferStore, directory_identity,
                        inode, lstat_at, name_key, open_dir, parse_pull, directory_path)
from .worker import CATEGORY_EXTENSIONS, NAMED_CATEGORIES


def generation_of(data):
    generation = data.get("generation")
    if type(generation) is not int:
        raise ValueError("A verified generation is required")
    return generation


def exact_fields(data, allowed):
    if set(data) - set(allowed):
        raise ValueError("Unsupported fields for this transfer action")


class TransferAPI:
    def __init__(self, app, path):
        self.app = app
        self.store = TransferStore(path)
        self.instance = self.store.lock("workspace-transfers")
        self.lock = threading.RLock()
        self.reviews = {}
        self.tabs = {}
        self.cancelled = set()
        self.sync()

    def close(self):
        try:
            self.sync()
        finally:
            self.instance.close()

    def sync(self):
        with self.lock:
            self._sync()

    def _sync(self):
        for op in self.app.ops.list():
            if op.kind == "reviewed-transfer" and op.state == OperationState.CANCELLED and op.id not in self.cancelled:
                self.store.settle_cancelled(op.id, op.error)
                self.cancelled.add(op.id)
        for attempt in self.store.outstanding():
            op = self.app.ops.get(attempt["operation"])
            if op and op.state in ACTIVE_STATES:
                continue
            job = attempt["job"]
            try:
                lock = self.store.lock(job)
            except BlockingIOError:
                continue
            with lock:
                state = "interrupted"
                detail = "The workspace stopped before this attempt ended"
                if op and op.state == OperationState.CANCELLED:
                    state, detail = "cancelled", op.error
                elif op and op.state == OperationState.FAILED:
                    state, detail = "failed", op.error
                try:
                    scope = self.store.spec(job)
                    for row in self.store.file_rows(job):
                        reconcile_publication(self.store, job, row, scope)
                except (OSError, ValueError) as exc:
                    state, detail = "failed", f"Could not reconcile destination: {exc}"
                self.store.set_attempt(job, attempt["number"], state, detail)

    def fresh(self, generation):
        with self.app.conn.verified(generation):
            pass
        self.app.conn.scan()

    def case_destination(self, draft_output=None):
        engine = load_engine()
        settings = self.app.settings.copy()
        active = str(settings.get("active_case") or "") if draft_output is None else ""
        if active:
            root = directory_path(active)
            self.app.registered_case(root)
            return root, directory_identity(root), True
        base = directory_path(str(settings.get("output_dir") or "~/AndroidRescue") if draft_output is None else draft_output)
        name = str(settings.get("case_name") or "").strip() if draft_output is None else ""
        name = engine.safe_name(name) if name else "operator-" + uuid.uuid4().hex[:12]
        return base / name, directory_identity(base, create=True), False

    def review(self, data, *, mac_tab=None):
        exact_fields(data, {"generation", "command"} if mac_tab
                     else {"generation", "paths", "categories", "destination"})
        generation = generation_of(data)
        token = uuid.uuid4().hex
        with self.lock:
            self.reviews[mac_tab] = {"id": token, "expires": 0}
        self.fresh(generation)
        with self.app.conn.verified(generation) as binding:
            identity = {key: binding.identity[key] for key in ConnectionManager.MATCH_PROPS}
            device = {"serial": binding.serial, "model": identity["ro.product.model"],
                      "manufacturer": binding.identity.get("ro.product.manufacturer", "")}
        mode = "mac" if mac_tab else "case"
        if mac_tab:
            requested, raw_destination = parse_pull(data.get("command"))
            paths, categories = [requested], []
            destination = directory_path(raw_destination)
            reviewed_inode, existing = directory_identity(destination), True
            settings_key = None
        else:
            paths, categories = data.get("paths", []), data.get("categories", [])
            if not isinstance(paths, list) or not isinstance(categories, list) or len(paths) > 10000:
                raise ValueError("Use a bounded list of phone paths or categories")
            if any(not isinstance(value, str) or value not in CATEGORY_EXTENSIONS.keys() | NAMED_CATEGORIES.keys()
                   for value in categories):
                raise ValueError("Unknown Quick Rescue category")
            if bool(paths) == bool(categories):
                raise ValueError("Select phone paths or Quick Rescue categories")
            settings_key = self.settings_key()
            destination, reviewed_inode, existing = self.case_destination(data.get("destination"))
        paths = list(dict.fromkeys(literal_phone_path(path) for path in paths))
        categories = sorted(set(categories))
        service = self.app.storage(binding)
        try:
            result = transfer_scope(service, paths, categories, exact=bool(mac_tab))
        finally:
            service.close()
        self.fresh(generation)
        with self.lock, self.app.conn.verified(generation):
            if self.reviews.get(mac_tab, {}).get("id") != token:
                raise StaleConnection("A newer selection replaced this preflight")
            if mac_tab:
                self.tab(mac_tab, generation)
            elif settings_key != self.settings_key():
                raise StaleConnection("Destination settings changed during preflight")
            if mode == "case" and existing:
                self.case_identity(destination, identity)
            files = result["files"]
            for item in files:
                if mac_tab:
                    item["local_rel"] = item["path"].rsplit("/", 1)[-1]
                else:
                    item["local_rel"] = str(Path("storage") / item["root"]["label"]
                                            / item["path"][len(item["root"]["remote"]):].lstrip("/"))
            scope = {
                "mode": mode, "device": device, "identity": identity, "tab": mac_tab,
                "paths": paths, "categories": categories, "destination": str(destination),
                "reviewed_inode": reviewed_inode, "existing": existing,
                "exclusions": result["exclusions"], "partial": result["partial"],
                "known_bytes": sum(item["size"] or 0 for item in files),
                "unknown_sizes": sum(item["size"] is None for item in files),
            }
            self.reviews[mac_tab] = {
                "id": token, "scope": scope, "files": files, "settings": settings_key,
                "generation": generation, "expires": time.monotonic() + 1800,
            }
            return {"review": token, "generation": generation, "scope": scope, "files": files}

    def invalidate(self, data):
        exact_fields(data, {"review", "generation", "tab"})
        generation_of(data)
        tab = data.get("tab")
        if tab is not None and not isinstance(tab, str):
            raise ValueError("Unknown Mac ADB tab")
        with self.lock:
            if self.reviews.get(tab, {}).get("id") == data.get("review"):
                self.reviews.pop(tab, None)
        return {"ok": True}

    def case_identity(self, path, identity):
        with open_dir(path / "metadata") as fd:
            meta = os.open("acquisition.json", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fd)
            with os.fdopen(meta, "rb") as fp:
                if not stat.S_ISREG(os.fstat(fp.fileno()).st_mode):
                    raise ValueError("Case acquisition metadata is not a regular file")
                old = json.load(fp).get("device_identity") or {}
        if any(old.get(field) != identity[key] for key, field in CASE_IDENTITY.items()):
            raise StaleConnection("The existing case lacks a matching complete phone identity. Choose a new case and review")

    def settings_key(self):
        return tuple(self.app.settings.get(key) for key in ("output_dir", "case_name", "active_case"))

    def check_available(self, destination_key, case):
        for op in self.app.ops.list():
            if op.state not in ACTIVE_STATES:
                continue
            if (op.progress.get("transfer_destination_key") == destination_key
                    or case and op.case_path == "case:" + str(case)):
                raise ValueError("Another transfer is writing this destination")

    def prepare_destination(self, scope, files):
        dest = Path(scope["destination"])
        mode = scope["mode"]
        if mode == "mac":
            with open_dir(dest) as fd:
                identity = inode(os.fstat(fd))
                name = files[0]["local_rel"]
                if identity != scope["reviewed_inode"]:
                    raise ValueError("Mac directory moved or changed after review")
                if lstat_at(fd, name) or any(name_key(entry) == name_key(name) for entry in os.listdir(fd)):
                    raise ValueError("Mac destination filename already exists")
            key = f"{identity[0]}:{identity[1]}:{name_key(name)}"
            self.check_available(key, None)
        elif scope["existing"]:
            identity = directory_identity(dest)
            if identity != scope["reviewed_inode"]:
                raise ValueError("Case directory moved or changed after review")
            self.case_identity(dest, scope["identity"])
            key = f"{identity[0]}:{identity[1]}"
            self.check_available(key, dest)
        else:
            name = dest.name
            for op in self.app.ops.list():
                if op.state in ACTIVE_STATES and op.case_path == "name:" + name:
                    raise ValueError("Another operation has reserved this case name")
            with open_dir(dest.parent) as fd:
                if inode(os.fstat(fd)) != scope["reviewed_inode"]:
                    raise ValueError("The reviewed case parent moved or changed")
                os.mkdir(name, mode=0o700, dir_fd=fd)
                os.fsync(fd)
                with open_dir(dest) as case_fd:
                    stat_at = lstat_at(fd, name)
                    identity = inode(os.fstat(case_fd))
                    if not stat_at or inode(stat_at) != identity:
                        raise ValueError("The case directory was replaced during creation")
            key = f"{identity[0]}:{identity[1]}"
        scope["destination_inode"] = identity
        return key

    def enqueue(self, binding, job, number, op_id, scope):
        command = [
            sys.executable, "-m", "rescue_app.transfer_worker", str(self.store.path), job, str(number),
            self.app.adb_path, binding.serial, binding.transport_id, str(os.getpid()),
        ]
        try:
            self.app.ops.submit_process(
                "reviewed-transfer", binding.serial, "Mac ADB exact pull" if scope["mode"] == "mac" else "Reviewed transfer",
                command, connection_generation=binding.generation, operation_id=op_id,
                case_path="case:" + scope["destination"] if scope["mode"] == "case" else "",
                initial_progress={"transfer_id": job, "transfer_attempt": number,
                                  "transfer_destination_key": scope["destination_key"]},
                env=self.app.worker_environment(binding),
            )
        except Exception as exc:
            self.store.set_attempt(job, number, "failed", f"Could not enqueue attempt: {exc}")
            raise
        return {"id": job, "operation": op_id, "attempt": number}

    def start(self, data):
        exact_fields(data, {"review", "generation", "acknowledged", "tab"})
        if data.get("acknowledged") is not True or not isinstance(data.get("review"), str):
            raise ValueError("Acknowledge the reviewed scope and device-owner authorization")
        job, tab_id = data["review"], data.get("tab")
        if tab_id is not None and not isinstance(tab_id, str):
            raise ValueError("Unknown Mac ADB tab")
        generation = generation_of(data)
        prior = self.store.spec(job)
        if prior:
            return self.existing_start(job, generation, tab_id, prior)
        self.fresh(generation)
        self.sync()
        with self.lock, self.app.conn.verified(generation) as binding:
            prior = self.store.spec(job)
            if prior:
                return self.existing_start(job, generation, tab_id, prior)
            review = self.reviews.get(tab_id)
            if (not review or job != review["id"] or review["expires"] <= time.monotonic()
                    or generation != review["generation"]):
                raise StaleConnection("Review expired or was replaced. Preflight the current draft again")
            scope, files = review["scope"], review["files"]
            if not files:
                raise ValueError("The review contains no recoverable files")
            if tab_id:
                tab = self.tab(tab_id, generation)
                self.require_idle(tab)
            elif review["settings"] != self.settings_key():
                raise StaleConnection("Destination settings changed. Review again")
            op_id, created = self.store.start(job, scope, files, generation,
                                              lambda spec: self.prepare_destination(spec, files))
            if not created:
                return self.existing_start(job, generation, tab_id, scope)
            del self.reviews[tab_id]
            if tab_id:
                tab["operation"] = op_id
                tab["transfer"] = job
            return self.enqueue(binding, job, 1, op_id, scope)

    def existing_start(self, job, generation, tab, scope):
        with self.app.conn.verified(generation):
            if scope.get("tab") != tab:
                raise ValueError("Use the original Mac ADB tab for this review")
        first = self.store.job(job, include_files=False)["attempts"][0]
        if first["generation"] != generation:
            raise StaleConnection("Use Resume copy for the existing transfer after reconnect")
        return {"id": job, "operation": first["operation"], "attempt": 1}

    def resume(self, job, data):
        exact_fields(data, {"generation", "tab"})
        generation = generation_of(data)
        self.fresh(generation)
        self.sync()
        with self.lock, self.app.conn.verified(generation) as binding:
            scope = self.store.spec(job)
            if not scope or any(binding.identity.get(key) != value for key, value in scope["identity"].items()):
                raise StaleConnection("Resume requires the same verified phone")
            tab = None
            if scope["mode"] == "mac":
                tab = self.tab(data.get("tab"), generation)
                self.require_idle(tab)
            case = Path(scope["destination"])
            if directory_identity(case) != scope["destination_inode"]:
                raise ValueError("The reviewed destination moved or changed")
            with self.store.lock(job):
                op_id, number = self.store.retry(job, generation, available=lambda: self.check_available(
                    scope["destination_key"], case if scope["mode"] == "case" else None))
            if tab:
                tab["operation"], tab["transfer"] = op_id, job
            return self.enqueue(binding, job, number, op_id, scope)

    def tab(self, tab_id, generation):
        tab = self.tabs.get(tab_id) if isinstance(tab_id, str) else None
        if not tab or tab["generation"] != generation or tab["closed"]:
            raise StaleConnection("Open a Mac ADB tab for the verified phone")
        return tab

    def require_idle(self, tab):
        op = self.app.ops.get(tab.get("operation"))
        if op and op.state in ACTIVE_STATES:
            raise ValueError("This tab already has an active transfer")

    def create_tab(self, data):
        exact_fields(data, {"generation", "authorized"})
        if data.get("authorized") is not True:
            raise ValueError("Confirm authorization to open Mac ADB")
        generation = generation_of(data)
        self.fresh(generation)
        with self.lock, self.app.conn.verified(generation) as binding:
            for tab_id, tab in list(self.tabs.items()):
                if tab["closed"] or tab["generation"] != generation:
                    del self.tabs[tab_id]
                    self.reviews.pop(tab_id, None)
            if sum(t["generation"] == generation and not t["closed"] for t in self.tabs.values()) >= 6:
                raise ValueError("Close an existing Mac ADB tab first")
            tab_id = uuid.uuid4().hex
            self.tabs[tab_id] = {"id": tab_id, "generation": generation,
                                 "phone": binding.identity["ro.product.model"], "closed": False}
            return self.tabs[tab_id]

    def mac_command(self, data):
        exact_fields(data, {"generation", "tab", "command"})
        generation, tab_id, command = generation_of(data), data.get("tab"), data.get("command")
        with self.lock, self.app.conn.verified(generation):
            tab = self.tab(tab_id, generation)
            if command == "help":
                return {"message": PULL_USAGE + " · help · exit"}
            self.require_idle(tab)
            if command == "exit":
                tab["closed"] = True
                self.reviews.pop(tab_id, None)
                return {"closed": True}
        return self.review({"generation": generation, "command": command}, mac_tab=tab_id)

    def interrupt_tab(self, data):
        exact_fields(data, {"generation", "tab"})
        generation = generation_of(data)
        with self.lock, self.app.conn.verified(generation):
            tab = self.tab(data.get("tab"), generation)
            op = self.app.ops.get(tab.get("operation"))
            if not op or op.connection_generation != generation or op.state not in ACTIVE_STATES:
                return False
            # Cancel is deliberate; passing generation here would label it a transport loss.
            return self.app.ops.cancel(op.id)

    def open_result(self, data):
        exact_fields(data, {"id", "seq"})
        job = self.store.job(data.get("id"))
        root = Path(job["scope"]["destination"])
        if directory_identity(root) != job["scope"]["destination_inode"]:
            raise ValueError("The reviewed destination moved or changed")
        seq = data.get("seq")
        if seq is None and job["scope"]["mode"] == "case" and job["unique_saved"]:
            subprocess.Popen(["/usr/bin/open", str(root)])
            return {"ok": True}
        outcome = next((f["result"] for f in job["files"] if f["seq"] == seq), None)
        if type(seq) is not int or not outcome or outcome["status"] not in {"copied", "reused"}:
            raise ValueError("Only a registered saved file can be revealed")
        result = root / outcome["local_rel"]
        with open_dir(result.parent) as fd:
            final = lstat_at(fd, result.name)
            if not final or not stat.S_ISREG(final.st_mode) or inode(final) != outcome["receipt"]["inode"]:
                raise ValueError("The saved file moved or changed")
        subprocess.Popen(["/usr/bin/open", "-R", str(result)])
        return {"ok": True}
