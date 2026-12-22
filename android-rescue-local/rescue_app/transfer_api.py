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
from dataclasses import dataclass, field

from .backend import load_engine
from .catalog import CategoryCatalog
from .connection import ConnectionManager, StaleConnection
from .operations import ACTIVE_STATES, OperationState
from .storage import FRESH_METADATA_REVIEW, literal_phone_path, transfer_scope, valid_reviewed_metadata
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


@dataclass
class Preflight:
    id: str
    generation: int
    cancel: threading.Event = field(default_factory=threading.Event)
    progress: dict = field(default_factory=dict)
    state: str = "running"
    detail: str = ""
    started: float = field(default_factory=time.monotonic)
    catalog: CategoryCatalog | None = None
    expires: float = 0
    categories: list = field(default_factory=list)


def quick_categories(values):
    if not isinstance(values, list) or any(not isinstance(value, str)
            or value not in CATEGORY_EXTENSIONS.keys() | NAMED_CATEGORIES.keys() for value in values):
        raise ValueError("Unknown Quick Rescue category")
    return sorted(set(values))


class TransferAPI:
    def __init__(self, app, path):
        self.app = app
        self.store = TransferStore(path)
        self.instance = self.store.lock("workspace-transfers")
        self.lock = threading.RLock()
        self.sync_lock = threading.Lock()
        self.reviews = {}
        self.preflight = None
        self.discovery = None
        self.scan_slots = threading.BoundedSemaphore(2)
        self.scanners = set()
        self.tabs = {}
        self.cancelled = set()
        self.sync()

    def close(self):
        with self.lock:
            self.cancel_scope()
            self.cancel_catalog()
            for review in self.reviews.values():
                if review.get("cancel"):
                    review["cancel"].set()
            scanners = tuple(self.scanners)
        for worker in scanners:
            worker.join(timeout=2)
        try:
            self.sync()
        finally:
            self.instance.close()

    def sync(self):
        with self.sync_lock:
            self._sync()

    def _sync(self):
        for op in self.app.ops.list():
            if op.kind == "reviewed-transfer" and op.state == OperationState.CANCELLED and op.id not in self.cancelled:
                self.store.settle_cancelled(op.id, op.error)
                self.cancelled.add(op.id)
        for attempt in self.store.outstanding():
            with self.lock:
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
                    for row in self.store.iter_file_rows(job, staged_only=True):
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

    def cancel_scope(self, generation=None, token=None, detail="Scan cancelled"):
        with self.lock:
            job = self.preflight
            if (job and (generation is None or job.generation == generation) and
                    (token is None or job.id == token)):
                job.detail = detail
                job.cancel.set()
                job.state = "cancelling" if job.state == "running" else "cancelled"
            current = self.reviews.get(None)
            if (current and (generation is None or current["generation"] == generation) and
                    (token is None or current["id"] == token)):
                if current.get("cancel"):
                    current["cancel"].set()
                del self.reviews[None]
            if generation is not None and token is None:
                for key, review in list(self.reviews.items()):
                    if key and review["generation"] == generation:
                        if review.get("cancel"):
                            review["cancel"].set()
                        del self.reviews[key]

    def start_preflight(self, data):
        exact_fields(data, {"generation", "paths", "categories", "destination", "catalog"})
        generation = generation_of(data)
        with self.lock, self.app.conn.verified(generation):
            selection = data.get("catalog")
            catalog = selected = None
            if selection is not None:
                if not isinstance(selection, dict) or set(selection) != {"id", "revision"} or "paths" in data or "categories" in data:
                    raise ValueError("Review only entries from the current catalog")
                catalog = self.current_catalog(selection["id"], generation, require_ready=True).catalog
                selected = catalog.snapshot(selection["revision"])
            if not self.scan_slots.acquire(blocking=False):
                raise ValueError("Previous scans are still stopping. Try again in a moment")
            self.cancel_scope()
            job = self.preflight = Preflight(uuid.uuid4().hex, generation)
            self.reviews[None] = {"id": job.id, "generation": generation, "expires": 0,
                                  "catalog": selection["id"] if catalog is not None else None}
            settings = self.settings_key()

        return self.dispatch_scan(job, lambda: self._review(
            data, job=job, settings=settings, catalog=catalog, selected=selected))

    def dispatch_scan(self, job, work):
        def run():
            try:
                work()
            except Exception as exc:
                with self.lock:
                    if not job.cancel.is_set():
                        job.state, job.detail = "failed", str(exc)
            finally:
                with self.lock:
                    if job.cancel.is_set():
                        job.state = "cancelled"
                    self.scanners.discard(threading.current_thread())
                self.scan_slots.release()

        worker = threading.Thread(target=run, name="rescue-preflight-" + job.id[:8], daemon=True)
        with self.lock:
            self.scanners.add(worker)
            worker.start()
        return {"id": job.id, "generation": job.generation}

    def cancel_catalog(self, generation=None, token=None):
        with self.lock:
            job = self.discovery
            if job and (generation is None or job.generation == generation) and (token is None or job.id == token):
                job.cancel.set()
                job.state = "cancelling" if job.state == "running" else "cancelled"
                job.catalog = None
                if self.reviews.get(None, {}).get("catalog") == job.id:
                    self.cancel_scope()

    def start_catalog(self, data):
        exact_fields(data, {"generation", "categories"})
        generation = generation_of(data)
        categories = quick_categories(data.get("categories"))
        if not categories:
            raise ValueError("Choose what to discover")
        with self.lock, self.app.conn.verified(generation):
            if not self.scan_slots.acquire(blocking=False):
                raise ValueError("Previous scans are still stopping. Try again in a moment")
            self.cancel_catalog()
            self.cancel_scope()
            job = self.discovery = Preflight(uuid.uuid4().hex, generation, categories=categories)

        def discover():
            self.fresh(generation)
            with self.app.conn.verified(generation) as binding:
                service = self.app.storage(binding)
            try:
                def progress(snapshot):
                    with self.lock:
                        job.progress = snapshot

                result = transfer_scope(service, [], categories, cancel=job.cancel, progress=progress, discover=True)
            finally:
                service.close()
            if job.cancel.is_set():
                return
            catalog = CategoryCatalog(result)
            self.fresh(generation)
            with self.lock, self.app.conn.verified(generation):
                if self.discovery is job and not job.cancel.is_set():
                    job.catalog, job.state, job.expires = catalog, "ready", time.monotonic() + 1800

        return self.dispatch_scan(job, discover)

    def current_catalog(self, token, generation, *, require_ready=False):
        job = self.discovery
        if not job or job.id != token or job.generation != generation:
            raise StaleConnection("This catalog was replaced. Discover files again")
        if job.expires and job.expires <= time.monotonic():
            self.cancel_catalog(generation, token)
            raise StaleConnection("This catalog expired. Discover files again")
        if require_ready and job.state != "ready":
            raise StaleConnection("Discover files before choosing a selection")
        return job

    def catalog_page(self, token, generation, folder, query, sort, offset, section):
        if section not in {"browse", "selected", "coverage", "exclusions"} or sort not in {"name", "size"} or offset < 0:
            raise ValueError("Invalid catalog page")
        folder = literal_phone_path(folder)
        with self.lock:
            with self.app.conn.verified(generation):
                pass
            job = self.current_catalog(token, generation)
            result = {"id": token, "generation": generation, "state": job.state,
                      "detail": job.detail, "categories": job.categories, **job.progress}
            if job.catalog:
                result.update(job.catalog.page(folder, query[:255].casefold(), sort, offset, section))
        with self.app.conn.verified(generation):
            return result

    def select_catalog(self, data):
        exact_fields(data, {"id", "generation", "revision", "file", "folder", "files", "checked"})
        generation = generation_of(data)
        if type(data.get("checked")) is not bool:
            raise ValueError("Choose whether to include these matches")
        folder = literal_phone_path(data["folder"]) if "folder" in data else None
        with self.lock, self.app.conn.verified(generation):
            job = self.current_catalog(data.get("id"), generation, require_ready=True)
            job.catalog.change(data.get("revision"), file_id=data.get("file"), folder=folder,
                               file_ids=data.get("files"), checked=data["checked"])
            if self.reviews.get(None, {}).get("catalog") == job.id:
                self.cancel_scope()
            return {"revision": job.catalog.revision}

    def stop_catalog(self, data):
        exact_fields(data, {"id", "generation"})
        generation = generation_of(data)
        if not isinstance(data.get("id"), str):
            raise ValueError("A discovery ID is required")
        self.cancel_catalog(generation, data["id"])
        return {"ok": True}

    def preflight_status(self, token, generation, *, offset=0, section=None):
        with self.lock:
            job = self.preflight
            if not job or job.id != token or job.generation != generation:
                raise StaleConnection("This scan was replaced. Review the current selection")
            result = {"id": token, "generation": generation, "state": job.state,
                      "detail": job.detail, **job.progress}
            if job.state != "ready":
                if job.progress and job.state in {"running", "cancelling"}:
                    result["elapsed"] = time.monotonic() - job.started
                return result
            current = self.reviews.get(None)
            if not current or current["id"] != token or current["expires"] <= time.monotonic():
                raise StaleConnection("This review has expired")
            scope = current["scope"]
            page_size = 50
            groups = {"files": current["files"], "exclusions": scope["exclusions"], "coverage": scope["coverage"]}
            if section:
                if section not in groups or offset < 0:
                    raise ValueError("Invalid review page")
                return {"offset": offset, "total": len(groups[section]),
                        "rows": groups[section][offset:offset + page_size]}
            return {**result, "review": token, "scope": {key: val for key, val in scope.items()
                                                       if key not in ("exclusions", "coverage", "identity")},
                    "file_count": len(groups["files"]), "exclusion_count": len(groups["exclusions"]),
                    "coverage_count": len(groups["coverage"]),
                    **{name: rows[:page_size] for name, rows in groups.items()}}

    def review(self, data, *, mac_tab=None, reservation=None):
        if not self.scan_slots.acquire(blocking=False):
            raise ValueError("Previous scans are still stopping. Try again in a moment")
        try:
            return self._review(data, mac_tab=mac_tab, reservation=reservation)
        finally:
            self.scan_slots.release()

    def _review(self, data, *, mac_tab=None, job=None, settings=None, catalog=None, selected=None, reservation=None):
        exact_fields(data, {"generation", "command"} if mac_tab
                     else {"generation", "paths", "categories", "destination", "catalog"} if catalog is not None
                     else {"generation", "paths", "categories", "destination"})
        generation = generation_of(data)
        token = reservation["id"] if reservation else job.id if job else uuid.uuid4().hex
        cancel = reservation["cancel"] if reservation else job.cancel if job else threading.Event()
        with self.lock:
            if reservation:
                if self.reviews.get(mac_tab) is not reservation or cancel.is_set():
                    raise StaleConnection("This Mac ADB request was cancelled")
            elif not job:
                if not mac_tab:
                    self.cancel_scope()
                old = self.reviews.get(mac_tab)
                if old and old.get("cancel"):
                    old["cancel"].set()
                self.reviews[mac_tab] = {"id": token, "generation": generation, "expires": 0, "cancel": cancel}
            elif job.cancel.is_set() or settings != self.settings_key():
                raise StaleConnection("The selection or destination changed")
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
            if not isinstance(paths, list) or len(paths) > 10000:
                raise ValueError("Use a bounded list of phone paths or categories")
            categories = quick_categories(categories)
            if catalog is None and bool(paths) == bool(categories):
                raise ValueError("Select phone paths or Quick Rescue categories")
            settings_key = settings if job else self.settings_key()
            destination, reviewed_inode, existing = self.case_destination(data.get("destination"))
        paths = list(dict.fromkeys(literal_phone_path(path) for path in paths))
        categories = sorted(set(categories))
        service = self.app.storage(binding)
        try:
            def progress(snapshot):
                with self.lock:
                    if job:
                        job.progress = snapshot

            result = transfer_scope(service, paths, categories, exact=bool(mac_tab), selected=selected,
                                    cancel=cancel, progress=progress if job else None)
        finally:
            service.close()
        if result["cancelled"]:
            raise StaleConnection("Scan was cancelled or the verified connection changed")
        files = result["files"]
        if catalog is not None:
            result["coverage"] = catalog.coverage + result["coverage"]
            result["partial"] |= catalog.partial
        for item in files:
            if mac_tab:
                item["local_rel"] = item["path"].rsplit("/", 1)[-1]
            else:
                item["local_rel"] = str(Path("storage") / item["root"]["label"]
                                        / item["path"][len(item["root"]["remote"]):].lstrip("/"))
        if mode == "case" and existing:
            self.case_identity(destination, identity)
        scope = {
            "mode": mode, "device": device, "identity": identity, "tab": mac_tab,
            "paths": paths, "categories": categories, "destination": str(destination),
            "reviewed_inode": reviewed_inode, "existing": existing,
            "exclusions": result["exclusions"], "coverage": result["coverage"], "partial": result["partial"],
            "known_bytes": sum(item["size"] or 0 for item in files),
            "unknown_sizes": sum(item["size"] is None for item in files),
        }
        self.fresh(generation)
        with self.lock, self.app.conn.verified(generation):
            if self.reviews.get(mac_tab, {}).get("id") != token:
                raise StaleConnection("A newer selection replaced this preflight")
            if mac_tab:
                self.tab(mac_tab, generation)
            elif settings_key != self.settings_key():
                raise StaleConnection("Destination settings changed during preflight")
            if catalog is not None:
                selection = data["catalog"]
                current = self.current_catalog(selection["id"], generation, require_ready=True)
                if current.catalog is not catalog or catalog.revision != selection["revision"]:
                    raise StaleConnection("The matching file selection changed. Review it again")
                scope["categories"] = current.categories
                scope["catalog_selection"] = len(selected)
            self.reviews[mac_tab] = {
                "id": token, "scope": scope, "files": files, "settings": settings_key,
                "generation": generation, "expires": time.monotonic() + 1800,
                "catalog": data["catalog"]["id"] if catalog is not None else None,
                "request": reservation["request"] if reservation else None,
            }
            if job:
                job.state = "ready"
                return None
            # The original synchronous endpoint keeps the historical exclusion
            # shape for existing local automation. Stored counts are distinct.
            compatible = {**scope, "exclusions": scope["exclusions"] + scope["coverage"]}
            return {"review": token, "generation": generation, "scope": compatible, "files": files,
                    "expires_in": 1800}

    def invalidate(self, data):
        exact_fields(data, {"review", "generation", "tab"})
        generation = generation_of(data)
        tab = data.get("tab")
        if tab is not None and not isinstance(tab, str):
            raise ValueError("Unknown Mac ADB tab")
        with self.lock:
            if tab is None:
                self.cancel_scope(generation, data.get("review", ""))
            if self.reviews.get(tab, {}).get("id") == data.get("review"):
                current = self.reviews[tab]
                if current.get("cancel"):
                    current["cancel"].set()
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
            if (destination_key and op.progress.get("transfer_destination_key") == destination_key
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

    def start(self, data, *, inline=False):
        exact_fields(data, {"review", "generation", "acknowledged", "accept_partial", "tab"})
        # Older clients may still send acknowledged. A current review and an
        # explicit start (or affirmative inline response) admit an ordinary copy.
        if not isinstance(data.get("review"), str):
            raise ValueError("A review token is required to start a copy")
        job, tab_id = data["review"], data.get("tab")
        if tab_id is not None and not isinstance(tab_id, str):
            raise ValueError("Unknown Mac ADB tab")
        generation = generation_of(data)
        prior = self.store.spec(job)
        if prior:
            if inline:
                raise StaleConnection("That Mac ADB approval was already used")
            return self.existing_start(job, generation, tab_id, prior)
        self.fresh(generation)
        self.sync()
        with self.lock:
            with self.app.conn.verified(generation) as binding:
                pass
            prior = self.store.spec(job)
            if prior:
                if inline:
                    raise StaleConnection("That Mac ADB approval was already used")
                return self.existing_start(job, generation, tab_id, prior)
            review = self.reviews.get(tab_id)
            if (not review or job != review["id"] or review["expires"] <= time.monotonic()
                    or generation != review["generation"] or bool(review.get("request")) != inline):
                raise StaleConnection("Review expired or was replaced. Preflight the current draft again")
            if "outbound" in review:
                raise ValueError("Use Mac ADB confirmation")
            if review.get("catalog"):
                self.current_catalog(review["catalog"], generation, require_ready=True)
            scope, files = review["scope"], review["files"]
            if scope["partial"] and data.get("accept_partial") is not True:
                raise ValueError("Acknowledge incomplete scan coverage before starting this copy")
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
            try:
                with self.app.conn.verified(generation):
                    if tab_id:
                        tab["operation"] = op_id
                        tab["transfer"] = job
                        tab["copy_request"] = review.get("request")
                    return self.enqueue(binding, job, 1, op_id, scope)
            except StaleConnection:
                self.store.set_attempt(job, 1, "interrupted", "Phone connection changed before copy started")
                raise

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
                if any(not valid_reviewed_metadata(row["spec"]) for row in self.store.iter_file_rows(job)):
                    raise ValueError(FRESH_METADATA_REVIEW)
                op_id, number = self.store.retry(job, generation, available=lambda: self.check_available(
                    scope["destination_key"], case if scope["mode"] == "case" else None))
            if tab:
                tab["operation"], tab["transfer"] = op_id, job
                tab["copy_request"] = None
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
        from . import outbound
        exact_fields(data, {"generation", "tab", "command", "request"})
        generation, tab_id, command = generation_of(data), data.get("tab"), data.get("command")
        request = data.get("request")
        if "request" in data and (not isinstance(request, str) or len(request) != 36):
            raise ValueError("Invalid Mac ADB request ID")
        reservation = None
        with self.lock, self.app.conn.verified(generation):
            tab = self.tab(tab_id, generation)
            pending = self.reviews.get(tab_id, {})
            if request in tab.get("retired_requests", []):
                raise StaleConnection("This Mac ADB request was cancelled")
            if pending.get("request") and ("cancel" in pending or pending["expires"] > time.monotonic()):
                raise ValueError("Answer the pending approval or press Ctrl+C first")
            if command == "help":
                return {"message": PULL_USAGE + " · " + outbound.USAGE + " · help · exit"}
            self.require_idle(tab)
            if command == "exit":
                tab["closed"] = True
                self.reviews.pop(tab_id, None)
                return {"closed": True}
            if request:
                reservation = {"id": uuid.uuid4().hex, "generation": generation, "expires": 0,
                               "cancel": threading.Event(), "request": request}
                self.reviews[tab_id] = reservation
        try:
            spec = outbound.command_scope(command, generation) if isinstance(command, str) else None
            if spec:
                if not reservation:
                    raise ValueError("Open a Mac ADB request first")
                scope = outbound.plan(self.app, spec, reservation["cancel"])
                with self.lock, self.app.conn.verified(generation):
                    if self.reviews.get(tab_id) is not reservation:
                        raise StaleConnection("Review cancelled")
                    self.reviews[tab_id] = dict(id=reservation["id"], generation=generation, request=request,
                                                expires=time.monotonic() + 300, outbound=scope)
                    return dict(review=reservation["id"], expires_in=300, **{k: scope[k] for k in
                                ("action", "device", "selection", "labels", "total")})
            return self.review({"generation": generation, "command": command}, mac_tab=tab_id,
                               reservation=reservation)
        finally:
            with self.lock:
                if reservation and self.reviews.get(tab_id) is reservation:
                    self.reviews.pop(tab_id)

    def confirm_mac(self, data):
        exact_fields(data, {"generation", "tab", "review", "response"})
        generation, tab_id, token = generation_of(data), data.get("tab"), data.get("review")
        response = data.get("response")
        if not isinstance(response, str):
            raise ValueError("Type y or yes to proceed, or press Enter to cancel")
        response = response.strip().lower()
        with self.lock, self.app.conn.verified(generation):
            self.tab(tab_id, generation)
            review = self.reviews.get(tab_id)
            if not review or not review.get("request") or review["id"] != token or review["expires"] <= time.monotonic():
                raise StaleConnection("This approval expired or was already used. Run the command again")
            if response in {"", "n", "no"}:
                self.reviews.pop(tab_id)
                return {"cancelled": True}
            if response not in {"y", "yes"}:
                return {"pending": True}
        try:
            if "outbound" in review:
                self.fresh(generation)
                with self.lock, self.app.conn.verified(generation):
                    tab = self.tab(tab_id, generation)
                    if self.reviews.get(tab_id) is not review or review["expires"] <= time.monotonic():
                        raise StaleConnection("Approval expired")
                    self.require_idle(tab)
                    op = self.app.advanced._submit(review["outbound"])
                    tab.update(operation=op.id, copy_request=review["request"])
                    self.reviews.pop(tab_id)
                    return {"id": op.id, "outbound": True}
            return self.start({"generation": generation, "tab": tab_id, "review": token}, inline=True)
        except Exception:
            self.invalidate({"generation": generation, "tab": tab_id, "review": token})
            raise

    def interrupt_tab(self, data):
        exact_fields(data, {"generation", "tab", "request"})
        generation = generation_of(data)
        with self.lock, self.app.conn.verified(generation):
            tab_id, request = data.get("tab"), data.get("request")
            tab = self.tab(tab_id, generation)
            pending = self.reviews.get(tab_id)
            if isinstance(request, str) and len(request) == 36:
                retired = tab.setdefault("retired_requests", [])
                retired.append(request)
                del retired[:-24]
            if pending and request and request == pending.get("request"):
                self.invalidate({"generation": generation, "tab": tab_id, "review": pending["id"]})
                return True
            if request is not None and request != tab.get("copy_request"):
                return False
            op = self.app.ops.get(tab.get("operation"))
            if not op or op.connection_generation != generation or op.state not in ACTIVE_STATES:
                return False
            # Cancel is deliberate; passing generation here would label it a transport loss.
            return self.app.ops.cancel(op.id)

    def close_mac(self, data):
        exact_fields(data, {"generation", "tab"})
        generation = generation_of(data)
        with self.lock, self.app.conn.verified(generation):
            tab_id = data.get("tab")
            tab = self.tab(tab_id, generation)
            pending = self.reviews.get(tab_id)
            if pending:
                self.invalidate({"generation": generation, "tab": tab_id, "review": pending["id"]})
            self.interrupt_tab(data)
            tab["closed"] = True
        return {"ok": True}

    def open_result(self, data):
        exact_fields(data, {"id", "seq"})
        job = self.store.job(data.get("id"), include_files=False)
        root = Path(job["scope"]["destination"])
        if directory_identity(root) != job["scope"]["destination_inode"]:
            raise ValueError("The reviewed destination moved or changed")
        seq = data.get("seq")
        if seq is None and job["scope"]["mode"] == "case" and job["unique_saved"]:
            subprocess.Popen(["/usr/bin/open", str(root)])
            return {"ok": True}
        outcome = self.store.file_row(job["id"], seq)["current"] if type(seq) is int else None
        if type(seq) is not int or not outcome or outcome["status"] not in {"copied", "reused"}:
            raise ValueError("Only a registered saved file can be revealed")
        result = root / outcome["local_rel"]
        with open_dir(result.parent) as fd:
            final = lstat_at(fd, result.name)
            if not final or not stat.S_ISREG(final.st_mode) or inode(final) != outcome["receipt"]["inode"]:
                raise ValueError("The saved file moved or changed")
        subprocess.Popen(["/usr/bin/open", "-R", str(result)])
        return {"ok": True}
