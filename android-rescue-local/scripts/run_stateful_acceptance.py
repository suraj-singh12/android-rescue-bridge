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


def set_online(sim_state: Path, online: bool, *, transport_id: int = 1) -> None:
    temp = sim_state.with_suffix(".tmp")
    temp.write_text(json.dumps({"visible": online, "authorized": True, "transport_id": transport_id}), encoding="utf-8")
    os.replace(temp, sim_state)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True, help="Evidence output directory")
    parser.add_argument("--keep-work", action="store_true")
    parser.add_argument("--small-files", type=int, default=180)
    args = parser.parse_args()
    out = Path(args.output).expanduser().resolve()
    out.mkdir(parents=True, exist_ok=True)
    work = Path(tempfile.mkdtemp(prefix="android-rescue-stateful-"))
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
                if op and (not terminal or op["state"] in {"completed", "failed", "cancelled", "interrupted"}):
                    return op
                time.sleep(0.15)
            raise AssertionError(f"operation {opid} did not finish")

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

        # Concurrent scan and targeted transfer; query application state while both are active.
        scan = req("POST", "/api/scan/start", {"path": "/storage/emulated/0"})
        transfer = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/sdcard/Documents/report.txt", "--remote", "/sdcard/Documents/trailing-name.txt ", "--remote", "/sdcard/Documents/carriage\rreturn.txt", "--remote", "/sdcard/Documents/linked-report.txt", "--remote", "/sdcard/Documents/linked-folder", "--remote", "/sdcard/DCIM/Camera"]})
        mid = state()
        note("concurrent-submission", scan_id=scan["id"], transfer_id=transfer["id"], operations_seen=len(mid["operations"]))
        scan_op = wait_op(scan["id"])
        transfer_op = wait_op(transfer["id"])
        scan_results = req("GET", "/api/scan/results")
        note("scan-complete", state=scan_op["state"], files=scan_results["stats"].get("files"), complete=scan_results["stats"].get("complete"))
        note("transfer-complete", state=transfer_op["state"], progress=transfer_op.get("progress", {}), error=transfer_op.get("error"))
        if transfer_op["state"] != "completed":
            raise AssertionError("targeted transfer did not complete: " + str(transfer_op))

        cases = state()["cases"]
        if not cases:
            raise AssertionError("Rescue History did not expose the completed case")
        case = Path(cases[0]["path"])
        copied = case / "storage" / "user_0_primary" / "Documents" / "report.txt"
        trailing_copied = case / "storage" / "user_0_primary" / "Documents" / "trailing-name.txt "
        carriage_copied = case / "storage" / "user_0_primary" / "Documents" / "carriage\rreturn.txt"
        linked_copied = case / "storage" / "user_0_primary" / "Documents" / "linked-report.txt"
        linked_folder = case / "storage" / "user_0_primary" / "Documents" / "linked-folder"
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
        if not linked_copied.is_file() or sha256(linked_copied) != source_hash:
            raise AssertionError("same-root symlink fetch did not preserve the selected filename/content")
        expected_linked = sorted(sha256(path) for path in (fixture / "device" / "sdcard" / "DCIM" / "Camera").iterdir())
        if sorted(sha256(path) for path in linked_folder.iterdir()) != expected_linked:
            raise AssertionError("same-root folder symlink fetch did not preserve the selected folder and file content")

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
        # Keep a genuine worker active through the terminal interrupt and the simulated loss.
        os.environ["ANDROID_RESCUE_SIM_COPY_DELAY"] = "0.5"
        large = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/sdcard/Downloads/large-video.mp4"]})
        wait_for(state, lambda row: any(op["id"] == large["id"] and op["state"] == "running"
                                       for op in row["operations"]), "concurrent transfer")
        os.environ.pop("ANDROID_RESCUE_SIM_COPY_DELAY", None)
        req("POST", "/api/terminal/interrupt", {"id": t1, "generation": generation})
        send(t1, generation, "echo first-shell-returned\n")
        send(t2, generation, "pwd\n")
        observed = wait_for(terms, lambda rows: "\nfirst-shell-returned\n" in rows[t1]["scrollback"] and
                            "\n/storage/emulated/0/Documents\n" in rows[t2]["scrollback"], "Ctrl-C isolation")
        running = any(op["id"] == large["id"] and op["state"] in {"running", "verifying"} for op in state()["operations"])
        if not running or "^C" in observed[t2]["scrollback"]:
            raise AssertionError("Interrupt leaked to the second shell or the concurrent transfer")
        note("terminal-isolation", first=t1, second=t2, command_interrupted=True,
             second_cwd="/storage/emulated/0/Documents", transfer_still_active=running)

        # The simulator keeps copying after an offline toggle. Wait for bytes to
        # enter staging so this exercises the manager's process interruption.
        def staged_bytes():
            return next((item.stat().st_size for item in (work / "cases").glob("*/.staging/**/large-video.mp4")), 0)

        wait_for(staged_bytes, lambda count: 0 < count < 4 * 1024 * 1024, "partial staged copy")
        sim_state = fixture / "device" / "sim-state.json"
        set_online(sim_state, False)
        lost = wait_for(state, lambda row: row["state"] == "reconnecting", "automatic loss state")
        blocked_start = req("POST", "/api/terminal/new", {"generation": generation}, ok=False)
        blocked_worker = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/sdcard/Documents/report.txt"]}, ok=False)
        lost_terms = wait_for(terms, lambda rows: all(rows[tab]["state"] == "disconnected" for tab in (t1,t2)), "old shells read-only")
        stopped = wait_op(large["id"])
        if stopped["state"] != "interrupted" or blocked_start.get("status") != 409 or blocked_worker.get("status") != 409:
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

        req("POST", "/api/operation/retry", {"id": large["id"]})
        retried = wait_op(large["id"])
        if retried["state"] != "completed":
            raise AssertionError(f"Explicit retry on the original verified identity failed: {retried}")
        note("explicit-operation-retry", state=retried["state"], attempts=retried["attempt"])

        # Resume the same case: already verified files must be skipped rather than recopied.
        req("POST", "/api/settings", {"active_case": str(case)})
        resume = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/sdcard/Documents/report.txt"]})
        resume_op = wait_op(resume["id"])
        note("file-level-resume", operation=resume["id"], state=resume_op["state"], output_tail=resume_op.get("output_tail", "")[-500:])
        if resume_op["state"] != "completed":
            raise AssertionError("resume operation did not complete")

        # Unsuccessful workflows: direct and symlinked paths outside readable storage roots must fail truthfully.
        bad = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/system/private"]})
        bad_op = wait_op(bad["id"])
        symlink_bad = req("POST", "/api/worker", {"action": "fetch", "extra": ["--remote", "/sdcard/Documents/outside-link.txt"]})
        symlink_bad_op = wait_op(symlink_bad["id"])
        note("unsuccessful-workflow", operation=bad["id"], state=bad_op["state"], error=bad_op.get("error", "")[:300], symlink_operation=symlink_bad["id"], symlink_state=symlink_bad_op["state"])
        if bad_op["state"] == "completed" or symlink_bad_op["state"] == "completed":
            raise AssertionError("out-of-root direct or symlink fetch unexpectedly completed")

        # Hash/verification report and Rescue History inspection.
        hashop = req("POST", "/api/worker", {"action": "hash", "extra": []})
        hash_op = wait_op(hashop["id"])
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
