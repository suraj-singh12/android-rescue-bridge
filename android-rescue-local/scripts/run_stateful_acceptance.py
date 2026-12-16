#!/usr/bin/env python3
"""Run the real loopback application against the stateful ADB simulator.

The harness is deliberately explicit about its boundary: it validates application
and ordinary-ADB interaction logic, not Android hardware, USB, wireless transport,
Android permission behavior or forensic source immutability.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import secrets
import shutil
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

LOCAL_ROOT = Path(__file__).resolve().parents[1]


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fp:
        for chunk in iter(lambda: fp.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def make_fixture(root: Path, small_files: int = 180) -> None:
    sd = root / "device" / "sdcard"
    for rel in ["Documents", "DCIM/Camera", "Downloads", "Pictures"]:
        (sd / rel).mkdir(parents=True, exist_ok=True)
    (sd / "Documents" / "report.txt").write_text("synthetic incident report\n" * 80, encoding="utf-8")
    (sd / "Documents" / "notes for operator.txt").write_text("path with spaces\n", encoding="utf-8")
    (sd / "Documents" / "trailing-name.txt ").write_text("filename ending in space\n", encoding="utf-8")
    (sd / "Documents" / "carriage\rreturn.txt").write_text("filename containing carriage return\n", encoding="utf-8")
    (sd / "Documents" / "linked-report.txt").symlink_to(sd / "Documents" / "report.txt")
    (sd / "Documents" / "linked-folder").symlink_to(sd / "DCIM" / "Camera", target_is_directory=True)
    (sd / "DCIM" / "Camera" / "photo one.jpg").write_bytes(b"JPEGSIM" + bytes(range(256)) * 40)
    (sd / "DCIM" / "Camera" / "Photo One.JPG").write_bytes(b"collision-case-variant")
    (sd / "Downloads" / "large-video.mp4").write_bytes(os.urandom(4 * 1024 * 1024))
    (sd / "Pictures" / "diagram.png").write_bytes(b"PNGSIM" * 2048)
    (root / "device" / "private").mkdir(parents=True, exist_ok=True)
    (root / "device" / "private" / "secret.txt").write_text("outside shared storage\n", encoding="utf-8")
    (sd / "Documents" / "outside-link.txt").symlink_to(root / "device" / "private" / "secret.txt")
    for i in range(small_files):
        (sd / "Documents" / f"small-{i:03d}.txt").write_text(f"synthetic small file {i}\n", encoding="utf-8")
    (root / "device" / "sim-state.json").write_text(json.dumps({"visible": True, "authorized": True}), encoding="utf-8")


def set_online(sim_state: Path, online: bool, *, transport_id: int = 1, **extra) -> None:
    temp = sim_state.with_suffix(".tmp")
    temp.write_text(json.dumps({"visible": online, "authorized": True, "transport_id": transport_id, **extra}), encoding="utf-8")
    os.replace(temp, sim_state)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True, help="Evidence output directory")
    parser.add_argument("--keep-work", action="store_true")
    parser.add_argument("--small-files", type=int, default=180)
    args = parser.parse_args()
    out = Path(args.output).expanduser().resolve()
    out.mkdir(parents=True, exist_ok=True)
    work = Path(tempfile.mkdtemp(prefix="android-rescue-stateful-")).resolve()
    transcript = []

    def note(step: str, **values):
        row = {"step": step, "at": time.time(), **values}
        transcript.append(row)
        print(json.dumps(row, default=str), flush=True)

    try:
        fixture = work / "fixture"
        home = work / "home"
        fixture.mkdir(); home.mkdir()
        make_fixture(fixture, small_files=args.small_files)
        fakebin = work / "bin"; fakebin.mkdir()
        shutil.copy2(LOCAL_ROOT / "tests" / "stateful_adb.py", fakebin / "adb")
        os.chmod(fakebin / "adb", 0o755)
        os.environ["HOME"] = str(home)
        os.environ["PATH"] = str(fakebin) + os.pathsep + os.environ.get("PATH", "")
        os.environ["ANDROID_RESCUE_SIM_ROOT"] = str(fixture / "device")
        os.environ["ANDROID_RESCUE_SIM_STATE"] = str(fixture / "device" / "sim-state.json")
        os.environ["PYTHONPATH"] = str(LOCAL_ROOT)

        # HOME and PATH must be prepared before importing the application because
        # it intentionally resolves local settings and adb at construction time.
        sys.path.insert(0, str(LOCAL_ROOT))
        from http.server import ThreadingHTTPServer
        from rescue_app.webapp import Handler, RescueServer

        app = RescueServer()
        app.settings["output_dir"] = str(work / "cases")
        httpd = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        port = httpd.server_address[1]
        httpd.app = app
        token = secrets.token_urlsafe(24)
        httpd.token = token
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        base = f"http://127.0.0.1:{port}"

        def req(method: str, path: str, payload=None, ok=True):
            data = None if payload is None else json.dumps(payload).encode()
            request = urllib.request.Request(base + path, data=data, method=method, headers={"X-Rescue-Token": token, "Content-Type": "application/json"})
            try:
                with urllib.request.urlopen(request, timeout=20) as response:
                    body = response.read()
                    ctype = response.headers.get_content_type()
                    return json.loads(body) if ctype == "application/json" else body.decode("utf-8", "replace")
            except urllib.error.HTTPError as exc:
                if ok:
                    raise AssertionError(f"{method} {path} failed: {exc.code} {exc.read().decode('utf-8', 'replace')}")
                return {"error": exc.read().decode("utf-8", "replace"), "status": exc.code}

        def state():
            return req("GET", "/api/state")

        def wait_op(opid: str, terminal=True, timeout=90):
            end = time.time() + timeout
            while time.time() < end:
                ops = state()["operations"]
                op = next((x for x in ops if x["id"] == opid), None)
                if op and (not terminal or op["state"] in {"completed", "failed", "partial", "cancelled", "interrupted"}):
                    return op
                time.sleep(0.15)
            raise AssertionError(f"operation {opid} did not finish")

        def get_job(job):
            return req("GET", "/api/transfers?id=" + job)

        def review(paths, **extra):
            return req("POST", "/api/transfers/review",
                       {"generation": state()["connection_generation"], "paths": paths, **extra})

        def start_reviewed(reviewed, **options):
            return req("POST", "/api/transfers/start",
                       {"review": reviewed["review"], "generation": reviewed["generation"], **options})

        note("boundary", simulation="stateful local adb", not_evidence_of="physical device/emulator, USB, wireless, Android permissions")

        # Initial and repeat verified connection.
        req("POST", "/api/scan_devices", {})
        first = req("POST", "/api/connect", {"serial": "SIMULATOR-001"})
        note("initial-connection", response=first, state=state()["state"])
        repeat = req("POST", "/api/connect", {"serial": "SIMULATOR-001"})
        note("repeat-connection", response=repeat, state=state()["state"])

        # Storage browsing and metadata rows.
        roots = req("GET", "/api/storage/roots")["roots"]
        listing = req("GET", "/api/storage/list?path=/storage/emulated/0")["entries"]
        docs = req("GET", "/api/storage/list?path=/storage/emulated/0/Documents")["entries"]
        note("storage-browsing", roots=roots, root_entries=len(listing), document_entries=len(docs), report_visible=any(x["name"] == "report.txt" for x in docs))

        sim_state = fixture / "device" / "sim-state.json"
        phone_files = sim_state.parent / "sdcard"
        (phone_files / "Empty").mkdir()
        (phone_files / "Review").mkdir()
        (phone_files / "Review" / "changed.txt").write_text("before review")
        (phone_files / "Review" / "denied.txt").write_text("inaccessible")
        set_online(sim_state, True, denied=["/storage/emulated/0/Review/denied.txt"],
                   partial_roots=["/storage/emulated/0/Review"])
        partial = review(["/sdcard/Review", "/sdcard/Missing", "/sdcard/Empty"])
        exclusions = {item["reason"] for item in partial["scope"]["exclusions"]}
        assert partial["scope"]["partial"] and exclusions == {"enumeration-incomplete", "missing", "empty", "permission-denied"}, partial
        assert [file["path"].rsplit("/", 1)[-1] for file in partial["files"]] == ["changed.txt"]
        coverage_start = {"review": partial["review"], "generation": partial["generation"]}
        assert req("POST", "/api/transfers/start", coverage_start, ok=False)["status"] == 400
        second_review = review(["/sdcard/Review/changed.txt"])
        bad_start = {"review": partial["review"], "generation": partial["generation"]}
        assert req("POST", "/api/transfers/start", bad_start, ok=False)["status"] == 409
        assert req("POST", "/api/transfers/start", {**bad_start, "review": second_review["review"], "paths": []}, ok=False)["status"] == 400
        (phone_files / "Review" / "changed.txt").write_text("changed after review")
        changed_job = start_reviewed(second_review)
        wait_op(changed_job["operation"])
        changed = get_job(changed_job["id"])
        assert changed["state"] == "failed" and changed["files"][0]["result"]["comparison"] == "source-changed"
        assert changed["unique_saved"] == 0
        retried = req("POST", "/api/transfers/resume", {"id": changed_job["id"], "generation": state()["connection_generation"]})
        wait_op(retried["operation"])
        assert [a["counts"]["failed"] for a in get_job(changed_job["id"])["attempts"]] == [1, 1]
        set_online(sim_state, True)
        # The historical field is accepted without gating copy admission.
        partial_copy = start_reviewed(review(["/sdcard/Documents/report.txt", "/sdcard/Missing"]), acknowledged=False)
        assert wait_op(partial_copy["operation"])["state"] == "partial"
        recorded_partial = get_job(partial_copy["id"])
        assert recorded_partial["state"] == "partial" and recorded_partial["unique_saved"] == 1
        assert recorded_partial["excluded"] == 1 and recorded_partial["failed"] == 0
        note("review-integrity", exclusions=sorted(exclusions), partial=True, stale_review=409,
             mutation_rejected=400, changed_source="failed", durable_failed_attempts=2,
             partial_saved=recorded_partial["unique_saved"], partial_excluded=recorded_partial["excluded"])

        # Verify overlap and canonical alias deduplication before file admission.
        planned = review(["/sdcard/Documents/report.txt", "/sdcard/Documents/trailing-name.txt ",
                          "/sdcard/Documents/carriage\rreturn.txt", "/sdcard/Documents/linked-report.txt",
                          "/sdcard/Documents/linked-folder", "/sdcard/DCIM/Camera"])
        # The synthetic source uses the host filesystem. A case-insensitive
        # volume exposes one camera file for the two case-variant fixture names.
        camera_sources = list((phone_files / "DCIM/Camera").iterdir())
        expected_files = 3 + len(camera_sources)
        if len(planned["files"]) != expected_files:
            raise AssertionError(f"Expected {expected_files} distinct canonical files: {planned}")
        scan = req("POST", "/api/scan/start", {"path": "/storage/emulated/0"})
        transfer = start_reviewed(planned)
        assert start_reviewed(planned) == transfer
        mid = state()
        note("concurrent-submission", scan_id=scan["id"], transfer_id=transfer["id"], operations_seen=len(mid["operations"]))
        scan_op = wait_op(scan["id"])
        transfer_op = wait_op(transfer["operation"])
        scan_results = req("GET", "/api/scan/results")
        note("scan-complete", state=scan_op["state"], files=scan_results["stats"].get("files"), complete=scan_results["stats"].get("complete"))
        job = get_job(transfer["id"])
        note("transfer-complete", state=job["state"], counts=job["attempts"][0]["counts"])
        if transfer_op["state"] != "completed" or job["unique_saved"] != expected_files:
            raise AssertionError("reviewed transfer did not complete: " + str(job))

        cases = state()["cases"]
        if not cases:
            raise AssertionError("Rescue History did not expose the completed case")
        case = Path(cases[0]["path"])
        copied = case / "storage" / "user_0_primary" / "Documents" / "report.txt"
        trailing_copied = case / "storage" / "user_0_primary" / "Documents" / "trailing-name.txt "
        carriage_copied = case / "storage" / "user_0_primary" / "Documents" / "carriage\rreturn.txt"
        source = fixture / "device" / "sdcard" / "Documents" / "report.txt"
        copied_hash = sha256(copied)
        source_hash = sha256(source)
        collision_copy = case / "storage" / "user_0_primary" / "DCIM" / "Camera"
        note("copied-data-verification", copied=str(copied), source_sha256=source_hash, copied_sha256=copied_hash, match=copied_hash == source_hash, collision_entries=len(list(collision_copy.glob('*'))))
        if copied_hash != source_hash:
            raise AssertionError("copied report hash mismatch")
        if not trailing_copied.is_file():
            raise AssertionError("targeted file whose name ends in a space was not copied")
        if not carriage_copied.is_file():
            raise AssertionError("targeted file whose name contains a carriage return was not copied")
        expected_camera = sorted(sha256(path) for path in camera_sources)
        if sorted(sha256(path) for path in collision_copy.iterdir()) != expected_camera:
            raise AssertionError("Case-variant files did not keep distinct bytes")

        def wait_for(read, predicate, label, timeout=12):
            deadline = time.monotonic() + timeout
            while time.monotonic() < deadline:
                result = read()
                if predicate(result):
                    return result
                time.sleep(0.05)
            raise AssertionError(f"Timed out waiting for {label}: {result}")

        def terms():
            return {item["id"]: item for item in req("GET", "/api/terminal/list")["sessions"]}

        def shell(generation):
            tab = req("POST", "/api/terminal/new", {"generation": generation})["id"]
            wait_for(terms, lambda rows: rows.get(tab, {}).get("state") == "ready", "new PTY readiness")
            return tab

        def send(tab, generation, text):
            return req("POST", "/api/terminal/input", {"id": tab, "generation": generation, "data": text})

        generation = state()["connection_generation"]
        t1, t2 = shell(generation), shell(generation)
        send(t1, generation, "pwd\nsleep 30\n")
        send(t2, generation, "cd Documents\nls\n")
        wait_for(terms, lambda rows: "sim-sleep-started" in rows[t1]["scrollback"] and
                 "\nreport.txt\n" in rows[t2]["scrollback"], "independent shell output")
        # Interrupt an in-flight copy after the ADB child writes a partial file.
        sim_state = fixture / "device" / "sim-state.json"
        marker = sim_state.parent / "copy-checkpoint.json"
        set_online(sim_state, True, hold_file="large-video.mp4")
        large = start_reviewed(review(["/sdcard/Downloads/large-video.mp4"]))
        wait_for(marker.exists, bool, "partial staged copy")
        req("POST", "/api/terminal/interrupt", {"id": t1, "generation": generation})
        send(t1, generation, "echo first-shell-returned\n")
        send(t2, generation, "pwd\n")
        observed = wait_for(terms, lambda rows: "\nfirst-shell-returned\n" in rows[t1]["scrollback"] and
                            "\n/storage/emulated/0/Documents\n" in rows[t2]["scrollback"], "Ctrl-C isolation")
        running = any(op["id"] == large["operation"] and op["state"] in {"running", "verifying"} for op in state()["operations"])
        if not running or "^C" in observed[t2]["scrollback"]:
            raise AssertionError("Interrupt leaked to the second shell or the concurrent transfer")
        note("terminal-isolation", first=t1, second=t2, command_interrupted=True,
             second_cwd="/storage/emulated/0/Documents", transfer_still_active=running)

        set_online(sim_state, False)
        lost = wait_for(state, lambda row: row["state"] == "reconnecting", "automatic loss state")
        blocked_start = req("POST", "/api/terminal/new", {"generation": generation}, ok=False)
        blocked_worker = req("POST", "/api/transfers/review", {"generation": generation, "paths": ["/sdcard/Documents/report.txt"]}, ok=False)
        lost_terms = wait_for(terms, lambda rows: all(rows[tab]["state"] == "disconnected" for tab in (t1,t2)), "old shells read-only")
        stopped = wait_op(large["operation"])
        if get_job(large["id"])["state"] != "interrupted" or blocked_start.get("status") != 409 or blocked_worker.get("status") != 409:
            raise AssertionError(f"Loss: transfer={stopped['state']}, shell={blocked_start.get('status')}, "
                                 f"worker={blocked_worker.get('status')}")
        retained = "first-shell-returned" in lost_terms[t1]["scrollback"]
        if not retained:
            raise AssertionError("Disconnected transcript was not retained")
        set_online(sim_state, True, transport_id=2)
        returned = wait_for(state, lambda row: row["state"] == "connected", "automatic verified return")
        fresh_generation = returned["connection_generation"]
        old_requests = {}
        for route, data in {
            "input": {"data": "echo must-not-replay\n"},
            "interrupt": {},
            "resize": {"columns": 80, "rows": 24},
        }.items():
            old_requests[route] = [
                req("POST", "/api/terminal/" + route, {"id": t1, "generation": gen, **data}, ok=False).get("status")
                for gen in (generation, fresh_generation)
            ]
        automatic_tabs = set(terms())
        if automatic_tabs != {t1, t2} or generation >= fresh_generation or any(codes != [409, 409] for codes in old_requests.values()):
            raise AssertionError("Reconnect reused an old generation, created a shell or accepted stale input")
        fresh = shell(fresh_generation)
        send(fresh, fresh_generation, "pwd\n")
        fresh_terms = wait_for(terms, lambda rows: "\n/storage/emulated/0\n" in rows[fresh]["scrollback"], "explicit fresh shell")
        if "must-not-replay" in fresh_terms[fresh]["scrollback"]:
            raise AssertionError("Pending terminal input was replayed")
        req("POST", "/api/terminal/close", {"id": fresh})
        wait_for(terms, lambda rows: rows[fresh]["state"] == "closed", "explicit shell closure")
        note("automatic-reconnect", loss=lost["state"], previous_generation=generation,
             verified_state=returned["state"], verified_generation=fresh_generation, manual_refresh_used=False,
             old_sessions="disconnected and read-only", transcript_retained=retained, stale_requests=old_requests,
             operation=stopped["state"], explicit_new_shell=fresh, clean_cwd="/storage/emulated/0", replay=False)

        retry = req("POST", "/api/transfers/resume", {"id": large["id"], "generation": fresh_generation})
        wait_op(retry["operation"])
        retried = get_job(large["id"])
        if retried["state"] != "complete":
            raise AssertionError(f"Explicit retry failed: {retried}")
        note("explicit-operation-retry", state=retried["state"], attempts=len(retried["attempts"]))

        # Exercise both three-file recoveries; use the real HTTP API, worker
        # subprocess, SQLite receipts and files on disk for every assertion.
        for index, corrupt in enumerate((False, True), start=3):
            source_dir = sim_state.parent / "sdcard" / ("Corrupt" if corrupt else "Normal")
            source_dir.mkdir()
            names = ["a.txt", "b.txt", "c.bin"]
            for name, content in zip(names, (b"first saved", b"second saved", b"third" * 120000)):
                (source_dir / name).write_bytes(content)
            set_online(sim_state, True, transport_id=index-1, hold_file="c.bin")
            marker.unlink(missing_ok=True)
            planned = review(["/sdcard/" + source_dir.name])
            started = start_reviewed(planned)
            (source_dir / "added-later.txt").write_text("not in the review")
            wait_for(marker.exists, bool, "third file checkpoint")
            checkpoint = json.loads(marker.read_text())
            assert checkpoint["file"] == "c.bin" and 0 < checkpoint["bytes"] < checkpoint["size"], checkpoint
            before = get_job(started["id"])
            assert before["unique_saved"] == 2 and before["attempts"][0]["counts"]["copied"] == 2
            set_online(sim_state, False, transport_id=index-1)
            wait_op(started["operation"])
            interrupted = get_job(started["id"])
            assert interrupted["state"] == "interrupted", interrupted
            before_receipt = interrupted["files"][0]["result"]["receipt"]
            old_path = Path(interrupted["scope"]["destination"]) / interrupted["files"][0]["result"]["local_rel"]
            assert sha256(old_path) == before_receipt["sha256"]
            if corrupt:
                old_path.write_bytes(b"corruption!")
                assert sha256(old_path) != before_receipt["sha256"]
                # Reopen the real workspace against the same journal.
                app.shutdown()
                app = RescueServer()
                httpd.app = app
                assert get_job(started["id"])["attempts"][0]["counts"]["copied"] == 2
                set_online(sim_state, True, transport_id=index, props={"ro.serialno": "OTHER-PHONE"})
                req("POST", "/api/connect", {"serial":"SIMULATOR-001"})
                denied = req("POST", "/api/transfers/resume", {"id": started["id"], "generation": state()["connection_generation"]}, ok=False)
                assert denied.get("status") == 409, denied
                set_online(sim_state, True, transport_id=index+1)
                req("POST", "/api/connect", {"serial":"SIMULATOR-001"})
            else:
                wait_for(state, lambda row: row["state"] == "reconnecting", "recovery detection")
                set_online(sim_state, True, transport_id=index)
                wait_for(state, lambda row: row["state"] == "connected", "same phone")
            assert len(get_job(started["id"])["attempts"]) == 1
            recovery = req("POST", "/api/transfers/resume", {"id": started["id"], "generation": state()["connection_generation"]})
            wait_op(recovery["operation"])
            result = get_job(started["id"])
            counts = result["attempts"][-1]["counts"]
            assert result["state"] == "complete" and result["unique_saved"] == 3, result
            assert counts == {"copied": 2 if corrupt else 1, "reused": 1 if corrupt else 2, "failed": 0, "pending": 0}, counts
            assert result["attempts"][0]["state"] == "interrupted" and result["attempts"][0]["counts"]["copied"] == 2
            byte_evidence = []
            for source_name, final in zip(names, result["files"]):
                received = Path(result["scope"]["destination"]) / final["result"]["local_rel"]
                source = source_dir / source_name
                receipt = final["result"]["receipt"]
                assert received.read_bytes() == source.read_bytes()
                assert receipt["sha256"] == sha256(source) and receipt["size"] == source.stat().st_size
                assert receipt["inode"] == [received.stat().st_dev, received.stat().st_ino]
                byte_evidence.append({"file": source_name, "size": receipt["size"], "sha256": receipt["sha256"],
                                      "status": final["result"]["status"], "phone_comparison": final["result"]["comparison"]})
            assert len(result["files"]) == 3 and not list(Path(result["scope"]["destination"]).rglob("added-later.txt"))
            if corrupt:
                assert old_path.read_bytes() == b"corruption!", "Changed file was overwritten"
            note("file-level-resume", corrupted=corrupt, checkpoint=checkpoint, counts=counts, unique_saved=3,
                 history=[{"attempt": a["number"], "state": a["state"], "counts": a["counts"]} for a in result["attempts"]],
                 actual_bytes_and_receipts=byte_evidence, wrong_device_refused=corrupt, restart=corrupt)

        # Unsuccessful review preserves excluded paths and permits no start.
        refused = review(["/system/private", "/sdcard/Documents/outside-link.txt", "/sdcard/Missing"])
        assert not refused["files"]
        reasons = {item["reason"] for item in refused["scope"]["exclusions"]}
        assert reasons == {"outside-readable-roots", "unsafe-symlink", "missing"}, reasons
        note("unsuccessful-workflow", reasons=sorted(reasons))

        # The exact Mac file goes through the same review, scheduler and receipt store.
        destination = work / "mac-output"
        destination.mkdir()
        generation = state()["connection_generation"]
        tab = req("POST", "/api/mac-adb/new", {"generation": generation, "authorized": True})["id"]
        bad = req("POST", "/api/mac-adb/command", {"generation": generation, "tab": tab, "command": "adb -s evil shell"}, ok=False)
        assert bad["status"] == 400
        manual = req("POST", "/api/mac-adb/command", {"generation": generation, "tab": tab,
                     "command": f'pull "/sdcard/Documents/notes for operator.txt" "{destination}/"'})
        accepted = req("POST", "/api/transfers/start", {"generation": generation, "review": manual["review"], "tab": tab})
        wait_op(accepted["operation"])
        pulled = get_job(accepted["id"])
        actual = destination / "notes for operator.txt"
        assert pulled["state"] == "complete" and pulled["unique_saved"] == 1
        assert actual.read_bytes() == (sim_state.parent / "sdcard/Documents/notes for operator.txt").read_bytes()
        assert sha256(actual) == pulled["files"][0]["result"]["receipt"]["sha256"]
        note("mac-exact-pull", saved_name=actual.name, receipt_sha256=sha256(actual), rejected_host_command=True)

        # Execute the generated metadata shell protocol for the reported size
        # and Android timestamp through catalog, approval and both copy routes.
        metadata_dir = phone_files / "Metadata"
        metadata_dir.mkdir()
        large, small = metadata_dir / "unchanged.mp4", metadata_dir / "small '|\n.mp4"
        size, mtime_ns = 23131228, 1797095959775999947
        stamp = "2026-12-12 22:49:19.775999947 +0530"
        large.write_bytes((bytes(range(256)) * (size // 256 + 1))[:size])
        small.write_bytes(b"unchanged source bytes")
        for src in (large, small):
            os.utime(src, ns=(mtime_ns, mtime_ns))
        remote_large = "/sdcard/Metadata/" + large.name
        transport = json.loads(sim_state.read_text())["transport_id"]

        def metadata_mode(**extra):
            set_online(sim_state, True, transport_id=transport, metadata_shell=True, **extra)

        def finish_copy(accepted):
            wait_op(accepted["operation"])
            return get_job(accepted["id"])

        def check_saved(job, src, comparison):
            row = next(row for row in job["files"] if row["path"].endswith("/" + src.name))
            result = row["result"]
            target = Path(job["scope"]["destination"]) / result["local_rel"]
            digest = sha256(src)
            assert target.read_bytes() == src.read_bytes()
            assert (result["receipt"]["size"], result["receipt"]["sha256"]) == (src.stat().st_size, digest)
            assert result["comparison"] == comparison and result["local_integrity"] == "verified", result
            assert result["remote_sha256"] == (digest if comparison == "source-verified" else None)
            return result

        metadata_mode()
        catalog = req("POST", "/api/catalog/start", {"generation": generation, "categories": ["videos"]})
        catalog_url = f'/api/catalog?id={catalog["id"]}&generation={generation}'
        wait_for(lambda: req("GET", catalog_url), lambda row: row["state"] == "ready", "metadata catalog")
        selected = req("POST", "/api/catalog/select", {**catalog, "revision": 0, "checked": True,
                       "folder": "/storage/emulated/0/Metadata"})
        calls = sim_state.parent / "adb-calls.log"
        offset = len(calls.read_text().splitlines())
        scan = req("POST", "/api/preflight/start", {"generation": generation,
                   "catalog": {**selected, "id": catalog["id"]}})
        planned = wait_for(lambda: req("GET", f'/api/preflight?id={scan["id"]}&generation={generation}'),
                           lambda row: row["state"] == "ready", "metadata review")
        probes = [line for line in calls.read_text().splitlines()[offset:] if "scope-v2" in line]
        assert len(probes) == 1 and all(name in probes[0] for name in (large.name, "small")), probes
        assert planned["file_count"] == 2 and not planned["scope"]["partial"], planned
        assert {(row["size"], row["modified"]) for row in planned["files"]} == {
            (size, stamp), (small.stat().st_size, stamp)}
        assert next(row for row in planned["files"] if row["size"] == size)["review_sha256"] is None
        case_copy = finish_copy(start_reviewed(planned))
        assert (case_copy["state"], case_copy["unique_saved"]) == ("complete", 2), case_copy
        large_receipt = check_saved(case_copy, large, "locally-verified")["receipt"]
        small_result = check_saved(case_copy, small, "source-verified")

        # Model an old failed job containing the recorded malformed value plus
        # an already saved file. The resume gate must leave its journal intact.
        store = app.transfers.store
        legacy_id = "legacy-metadata"
        legacy_rows = [row["spec"] for row in store.iter_file_rows(case_copy["id"])]
        legacy_large = next(i for i, row in enumerate(legacy_rows) if row["size"] == size)
        legacy_rows[legacy_large]["modified"] = f"{size}|{stamp}"
        scope = store.spec(case_copy["id"])
        store.start(legacy_id, scope, legacy_rows, generation, lambda _scope: scope["destination_key"])
        store.outcome(legacy_id, 1, legacy_large, {"status": "failed", "comparison": "source-changed",
                      "detail": "Size or modification time differs from the reviewed file", "local_integrity": "not-saved"})
        store.outcome(legacy_id, 1, 1 - legacy_large, small_result)
        store.set_attempt(legacy_id, 1, "partial")
        legacy = get_job(legacy_id)
        refused = req("POST", "/api/transfers/resume", {"id": legacy_id, "generation": generation}, ok=False)
        assert refused["status"] == 400 and "Start a fresh review" in refused["error"], refused
        assert legacy == get_job(legacy_id)
        check_saved(legacy, small, "source-verified")

        # Independently re-probe a rejected combined record and make a fresh,
        # authorized Mac copy of the same file through inline confirmation.
        metadata_mode(metadata_faults={large.name: "combined"})
        mac = req("POST", "/api/mac-adb/command", {"generation": generation, "tab": tab,
                  "request": str(uuid.uuid4()), "command": f'pull "{remote_large}" "{destination}/"'})
        assert mac["files"][0]["modified"] == stamp
        mac_copy = finish_copy(req("POST", "/api/mac-adb/confirm", {"generation": generation, "tab": tab,
                                  "review": mac["review"], "response": "yes"}))
        assert (mac_copy["state"], mac_copy["unique_saved"]) == ("complete", 1), mac_copy
        mac_receipt = check_saved(mac_copy, large, "locally-verified")["receipt"]
        assert mac_receipt["sha256"] == large_receipt["sha256"]
        note("android-metadata-copies", size=size, modified=stamp, basic_sha256=large_receipt["sha256"],
             mac_sha256=mac_receipt["sha256"], small_phone_sha256=small_result["remote_sha256"],
             selected_metadata_batches=len(probes), legacy_resume_refused_unchanged=True)

        for fault in ("malformed", "missing", "inconsistent"):
            metadata_mode()
            planned = review([remote_large])
            metadata_mode(metadata_faults={large.name: fault})
            unavailable = finish_copy(start_reviewed(planned))
            assert unavailable["unique_saved"] == 0
            assert unavailable["files"][0]["result"]["comparison"] == "source-unavailable", unavailable
            refused = review([remote_large])
            assert not refused["files"] and refused["scope"]["exclusions"][0]["reason"] == "unverified", refused

        metadata_mode()
        planned = review([remote_large])
        os.utime(large, ns=(mtime_ns, mtime_ns + 1))
        changed = finish_copy(start_reviewed(planned))
        assert changed["unique_saved"] == 0 and changed["files"][0]["result"]["comparison"] == "source-changed", changed

        planned = review(["/sdcard/Metadata/" + small.name])
        small.write_bytes(b"X" + small.read_bytes()[1:])
        os.utime(small, ns=(mtime_ns, mtime_ns))
        changed = finish_copy(start_reviewed(planned))
        assert changed["unique_saved"] == 0 and "SHA-256 differs" in changed["files"][0]["result"]["detail"], changed

        marker = sim_state.parent / "copy-checkpoint.json"
        marker.unlink(missing_ok=True)
        metadata_mode(hold_file=large.name)
        pulling = start_reviewed(review([remote_large]))
        wait_for(marker.exists, bool, "metadata mutation during pull checkpoint")
        os.utime(large, ns=(mtime_ns, mtime_ns + 2))
        metadata_mode()
        changed = finish_copy(pulling)
        assert changed["unique_saved"] == 0 and changed["files"][0]["result"]["comparison"] == "source-changed", changed
        note("android-metadata-refusals", unavailable=["malformed", "missing", "inconsistent"],
             mutation_rejected=["one nanosecond", "same size and mtime with changed SHA-256", "during pull"])
        set_online(sim_state, True, transport_id=transport)

        # Two active Mac tabs, both pumping partial bytes. Ctrl+C on one tab
        # cannot cancel the other or a queued scan. Both tabs use the same
        # exact phone filename but distinct destination directories.
        one_dir, two_dir = work / "mac-one", work / "mac-two"
        one_dir.mkdir(); two_dir.mkdir()
        tab_b = req("POST", "/api/mac-adb/new", {"generation": generation, "authorized": True})["id"]
        tab_c = req("POST", "/api/mac-adb/new", {"generation": generation, "authorized": True})["id"]
        set_online(sim_state, True, transport_id=transport, hold_file="large-video.mp4")

        def mac_review(tab_id, directory):
            return req("POST", "/api/mac-adb/command", {"generation": generation, "tab": tab_id,
                       "command": f'pull "/sdcard/Downloads/large-video.mp4" "{directory}/"'})

        def mac_start(reviewed, tab_id, ok=True):
            return req("POST", "/api/transfers/start", {"generation": generation, "review": reviewed["review"],
                        "tab": tab_id}, ok=ok)

        one = mac_start(mac_review(tab, one_dir), tab)
        collision = mac_start(mac_review(tab_c, one_dir), tab_c, ok=False)
        assert collision["status"] == 400, collision
        two = mac_start(mac_review(tab_b, two_dir), tab_b)
        staging = home / "Library" / "Application Support" / "AndroidRescue"
        wait_for(lambda: list(staging.glob("copy-*/data.part")),
                 lambda rows: len([p for p in rows if p.stat().st_size]) == 2, "both Mac pulls writing bytes")
        queued = req("POST", "/api/scan/start", {"path":"/sdcard/Documents"})
        assert wait_op(queued["id"], terminal=False)["state"] == "queued"
        assert not req("POST", "/api/mac-adb/interrupt", {"generation": generation, "tab": tab_c})["ok"]
        assert req("POST", "/api/mac-adb/interrupt", {"generation": generation, "tab": tab})["ok"]
        wait_op(one["operation"])
        assert wait_op(two["operation"], terminal=False)["state"] == "running"
        set_online(sim_state, True, transport_id=transport)
        wait_op(two["operation"])
        assert wait_op(queued["id"])["state"] == "completed"
        assert get_job(one["id"])["unique_saved"] == 0 and get_job(two["id"])["unique_saved"] == 1
        assert not (one_dir / "large-video.mp4").exists()
        assert sha256(two_dir / "large-video.mp4") == sha256(phone_files / "Downloads/large-video.mp4")
        note("mac-isolation", competing_destination_refused=400, unrelated_tab_untouched=True,
             interrupted_tab_published=False, queued_scan_completed=True)

        req("POST", "/api/settings", {"output_dir": str(work / "cases"), "active_case": str(case)})

        # Hash/verification report and Rescue History inspection.
        verification = req("POST", "/api/advanced/review", {"action": "hash", "case": str(case)})
        hashop = req("POST", "/api/advanced/start", {"review": verification["review"]})
        hash_op = wait_op(hashop["id"])
        assert hash_op["state"] in {"completed", "partial"}, hash_op
        final_cases = state()["cases"]
        reports = final_cases[0].get("reports", []) if final_cases else []
        manifest = case / "manifests" / "SHA256SUMS.txt"
        verification_summary_path = case / "reports" / "source-verification-summary.json"
        verification_summary = json.loads(verification_summary_path.read_text(encoding="utf-8")) if verification_summary_path.exists() else {}
        if os.environ.get("ANDROID_RESCUE_SOURCE_VERIFY_MAX_FILES", "250") != "0" and not verification_summary.get("source-verified"):
            raise AssertionError("stateful source-side verification produced no source-verified files")
        note("rescue-history-verification", hash_state=hash_op["state"], verification=final_cases[0].get("verification") if final_cases else None, reports=reports, manifest_exists=manifest.exists(), source_verification=verification_summary)

        summary = {
            "boundary": "Stateful local ADB simulation only; not physical-device or emulator evidence.",
            "application": "real loopback RescueServer HTTP application and isolated worker subprocesses",
            "checks": transcript,
            "result": "pass",
            "case": str(case),
        }
        (out / "stateful-acceptance.json").write_text(json.dumps(summary, indent=2), encoding="utf-8")
        (out / "stateful-transcript.jsonl").write_text("\n".join(json.dumps(x, default=str) for x in transcript) + "\n", encoding="utf-8")
        print("STATEFUL_ACCEPTANCE_PASS", flush=True)
        return 0
    finally:
        try:
            app.shutdown()  # type: ignore[name-defined]
            httpd.shutdown()  # type: ignore[name-defined]
            httpd.server_close()  # type: ignore[name-defined]
        except Exception:
            pass
        if not args.keep_work:
            shutil.rmtree(work, ignore_errors=True)
        else:
            print(f"WORK_DIR={work}")


if __name__ == "__main__":
    raise SystemExit(main())
