#!/usr/bin/env python3
"""Quantitative performance validation against the stateful ADB simulator.

This measures the real loopback application, scheduler, terminal manager and
worker subprocesses. It is synthetic simulator evidence only: it does not
represent physical-device throughput, USB/wireless transport behavior or Android
kernel/filesystem performance.
"""
from __future__ import annotations

import argparse
import json
import os
import secrets
import shutil
import statistics
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path

LOCAL_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(LOCAL_ROOT / "scripts"))
import run_stateful_acceptance as acceptance  # noqa: E402


def write_repeated(path: Path, size: int) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    block = os.urandom(min(1024 * 1024, size))
    with path.open("wb") as fp:
        remaining = size
        while remaining:
            chunk = block[: min(len(block), remaining)]
            fp.write(chunk)
            remaining -= len(chunk)


class ProcessSampler:
    def __init__(self, marker: str):
        self.marker = marker
        self.samples = []
        self.stop = threading.Event()
        self.thread = threading.Thread(target=self._run, daemon=True)

    def start(self):
        self.thread.start()

    def _run(self):
        while not self.stop.is_set():
            try:
                out = subprocess.check_output(["ps", "-axo", "pid=,rss=,%cpu=,command="], text=True, stderr=subprocess.DEVNULL)
                rows = []
                commands = []
                for line in out.splitlines():
                    parts = line.split(None, 3)
                    if len(parts) < 4:
                        continue
                    try:
                        pid = int(parts[0])
                    except ValueError:
                        continue
                    if self.marker not in line and pid != os.getpid():
                        continue
                    try:
                        rows.append((pid, float(parts[1]), float(parts[2])))
                        commands.append(parts[3][:180])
                    except ValueError:
                        pass
                self.samples.append({
                    "at": time.time(),
                    "processes": len(rows),
                    "worker_processes": sum(1 for x in rows if x[0] != os.getpid()),
                    "rss_mb": round(sum(x[1] for x in rows) / 1024, 2),
                    "cpu_percent_sum": round(sum(x[2] for x in rows), 1),
                    "commands": commands[:12],
                })
            except Exception:
                pass
            self.stop.wait(0.2)

    def finish(self):
        self.stop.set()
        self.thread.join(timeout=2)
        if not self.samples:
            return {"processes": 0, "rss_mb": 0, "cpu_percent_sum": 0, "samples": 0, "final_processes": 0}
        peak_rss = max(self.samples, key=lambda x: x["rss_mb"])
        peak_cpu = max(self.samples, key=lambda x: x["cpu_percent_sum"])
        return {
            "peak_processes": max(x["processes"] for x in self.samples),
            "peak_rss_mb": peak_rss["rss_mb"],
            "peak_cpu_percent_sum": peak_cpu["cpu_percent_sum"],
            "samples": len(self.samples),
            "final_processes": self.samples[-1]["processes"],
            "final_worker_processes": self.samples[-1].get("worker_processes", 0),
            "final_commands": self.samples[-1].get("commands", []),
        }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True)
    parser.add_argument("--catalog-files", type=int, default=12000)
    parser.add_argument("--small-files", type=int, default=100)
    parser.add_argument("--large-mib", type=int, default=32)
    parser.add_argument("--keep-work", action="store_true")
    args = parser.parse_args()
    out = Path(args.output).expanduser().resolve()
    out.mkdir(parents=True, exist_ok=True)
    work = Path(tempfile.mkdtemp(prefix="android-rescue-perf-")).resolve()
    started = time.time()
    measurements = []
    sampler = ProcessSampler(str(work))

    def measure(name, **values):
        row = {"name": name, "at": time.time(), **values}
        measurements.append(row)
        print(json.dumps(row, default=str), flush=True)

    try:
        fixture = work / "fixture"
        home = work / "home"
        fixture.mkdir(); home.mkdir()
        acceptance.make_fixture(fixture, small_files=8)
        sd = fixture / "device" / "sdcard"
        for rel, count in [("Catalog", args.catalog_files), ("Many", args.small_files)]:
            (sd / rel).mkdir(parents=True, exist_ok=True)
            for i in range(count):
                (sd / rel / f"file-{i:05d}.txt").write_text(f"synthetic-{rel}-{i}\n", encoding="utf-8")
        large_size = args.large_mib * 1024 * 1024
        write_repeated(sd / "Large" / "large-a.bin", large_size)
        write_repeated(sd / "LargeB" / "large-b.bin", large_size)
        write_repeated(sd / "LargeC" / "large-c.bin", large_size)
        write_repeated(sd / "Recovery" / "recover.bin", large_size)
        many_bytes = sum(p.stat().st_size for p in (sd / "Many").iterdir())

        fakebin = work / "bin"; fakebin.mkdir()
        shutil.copy2(LOCAL_ROOT / "tests" / "stateful_adb.py", fakebin / "adb")
        os.chmod(fakebin / "adb", 0o755)
        os.environ["HOME"] = str(home)
        os.environ["PATH"] = str(fakebin) + os.pathsep + os.environ.get("PATH", "")
        os.environ["ANDROID_RESCUE_SIM_ROOT"] = str(fixture / "device")
        os.environ["ANDROID_RESCUE_SIM_STATE"] = str(fixture / "device" / "sim-state.json")
        os.environ["PYTHONPATH"] = str(LOCAL_ROOT)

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
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        base = f"http://127.0.0.1:{port}"
        sampler.start()

        def req(method, path, payload=None, ok=True, timeout=30):
            data = None if payload is None else json.dumps(payload).encode()
            request = urllib.request.Request(base + path, data=data, method=method, headers={"X-Rescue-Token": token, "Content-Type": "application/json"})
            try:
                with urllib.request.urlopen(request, timeout=timeout) as response:
                    body = response.read()
                    return json.loads(body) if response.headers.get_content_type() == "application/json" else body.decode("utf-8", "replace")
            except urllib.error.HTTPError as exc:
                if ok:
                    raise AssertionError(f"{method} {path}: {exc.code} {exc.read().decode('utf-8', 'replace')}")
                return {"error": exc.read().decode("utf-8", "replace")}

        def state():
            return req("GET", "/api/state")

        def copy(remote):
            generation = state()["connection_generation"]
            review = req("POST", "/api/transfers/review", {"generation": generation, "paths": [remote]}, timeout=120)
            return req("POST", "/api/transfers/start",
                       {"generation": generation, "review": review["review"], "acknowledged": True})

        max_queued = 0

        def snapshot_queue():
            nonlocal max_queued
            ops = state()["operations"]
            queued = sum(1 for x in ops if x["state"] == "queued")
            max_queued = max(max_queued, queued)
            return ops

        def wait_op(opid, timeout=180):
            end = time.time() + timeout
            while time.time() < end:
                ops = snapshot_queue()
                op = next((x for x in ops if x["id"] == opid), None)
                if op and op["state"] in {"completed", "failed", "partial", "cancelled", "interrupted"}:
                    return op
                time.sleep(0.1)
            raise AssertionError(f"operation {opid} did not finish")

        req("POST", "/api/scan_devices", {})
        req("POST", "/api/connect", {"serial": "SIMULATOR-001"})
        measure("connection", seconds=0, state=state()["state"])

        # Large shallow-directory browse.
        t0 = time.monotonic()
        entries = req("GET", "/api/storage/list?path=/storage/emulated/0/Catalog", timeout=60)["entries"]
        browse_seconds = time.monotonic() - t0
        measure("large-catalog-browse", seconds=round(browse_seconds, 3), entries=len(entries), requested=args.catalog_files)

        # Streaming scan with time-to-first-result.
        scan_start = time.monotonic()
        scan = req("POST", "/api/scan/start", {"path": "/storage/emulated/0/Catalog"})
        first = None
        while True:
            rows = req("GET", "/api/scan/results")["rows"]
            if rows and first is None:
                first = time.monotonic() - scan_start
            op = next((x for x in snapshot_queue() if x["id"] == scan["id"]), None)
            if op and op["state"] in {"completed", "failed", "partial", "cancelled", "interrupted"}:
                break
            if time.monotonic() - scan_start > 90:
                raise AssertionError("catalog scan timed out")
            time.sleep(0.05)
        scan_seconds = time.monotonic() - scan_start
        scan_results = req("GET", "/api/scan/results")
        scan_files = int(scan_results["stats"].get("files") or 0)
        measure("large-catalog-scan", seconds=round(scan_seconds, 3), time_to_first_result=round(first or scan_seconds, 3), files=scan_files, rows_reported=len(scan_results["rows"]), complete=scan_results["stats"].get("complete"))
        expected_browse = min(args.catalog_files, 2000)
        if len(entries) != expected_browse:
            raise AssertionError(f"catalog browse returned {len(entries)} entries, expected {expected_browse}")
        if scan_files < args.catalog_files or not scan_results["stats"].get("complete"):
            raise AssertionError("catalog scan did not completely enumerate the fixture")
        expected_rows = min(args.catalog_files, 10000)
        if len(scan_results["rows"]) != expected_rows:
            raise AssertionError(f"scan row cap returned {len(scan_results['rows'])} rows, expected {expected_rows}")

        # Many-small-files transfer while a scan and terminal activity run concurrently.
        generation = req("GET", "/api/state")["connection_generation"]
        term = req("POST", "/api/terminal/new", {"generation": generation})["id"]
        deadline = time.monotonic() + 8
        while time.monotonic() < deadline:
            sessions = req("GET", "/api/terminal/list")["sessions"]
            if any(session["id"] == term and session["state"] == "ready" for session in sessions):
                break
            time.sleep(0.05)
        else:
            raise AssertionError("Synthetic Phone Shell did not become ready")
        transfer_start = time.monotonic()
        transfer = copy("/sdcard/Many")
        time.sleep(0.15)
        concurrent_scan = req("POST", "/api/scan/start", {"path": "/storage/emulated/0/Documents"})
        terminal_latencies = []
        for i in range(4):
            marker = f"perf-marker-{i}-{time.time_ns()}"
            one = time.monotonic()
            req("POST", "/api/terminal/input", {"id": term, "generation": generation, "data": "echo " + marker + "\n"})
            deadline = time.monotonic() + 8
            while time.monotonic() < deadline:
                sessions = {x["id"]: x for x in req("GET", "/api/terminal/list")["sessions"]}
                if sessions.get(term, {}).get("scrollback", "").count(marker) >= 2:
                    terminal_latencies.append(time.monotonic() - one)
                    break
                time.sleep(0.05)
            snapshot_queue()
        transfer_op = wait_op(transfer["operation"])
        scan_op = wait_op(concurrent_scan["id"])
        many_seconds = time.monotonic() - transfer_start
        measure("many-small-files-transfer", seconds=round(many_seconds, 3), files=args.small_files, bytes=many_bytes, files_per_second=round(args.small_files / max(many_seconds, 0.001), 2), synthetic_mib_per_second=round(many_bytes / max(many_seconds, 0.001) / 1024 / 1024, 2), state=transfer_op["state"], concurrent_scan_state=scan_op["state"], max_queued_operations=max_queued)
        measure("terminal-responsiveness-during-transfer", samples=len(terminal_latencies), median_seconds=round(statistics.median(terminal_latencies), 3) if terminal_latencies else None, max_seconds=round(max(terminal_latencies), 3) if terminal_latencies else None)
        if transfer_op["state"] != "completed":
            raise AssertionError("many-small-files transfer failed")
        req("POST", "/api/terminal/close", {"id": term})

        # Large-file and sustained concurrent large-file transfers.
        t0 = time.monotonic()
        large = copy("/sdcard/Large/large-a.bin")
        large_op = wait_op(large["operation"])
        large_seconds = time.monotonic() - t0
        measure("large-file-transfer", seconds=round(large_seconds, 3), bytes=large_size, synthetic_mib_per_second=round(large_size / max(large_seconds, 0.001) / 1024 / 1024, 2), state=large_op["state"])

        t0 = time.monotonic()
        # large-a already exists in a different case because each worker creates a fresh case.
        a = copy("/sdcard/Large/large-a.bin")
        b = copy("/sdcard/LargeB/large-b.bin")
        c = copy("/sdcard/LargeC/large-c.bin")
        snapshot_queue()
        ops = [wait_op(a["operation"]), wait_op(b["operation"]), wait_op(c["operation"])]
        sustained_seconds = time.monotonic() - t0
        measure("sustained-concurrent-transfers", seconds=round(sustained_seconds, 3), bytes=large_size * 3, synthetic_mib_per_second=round((large_size * 3) / max(sustained_seconds, 0.001) / 1024 / 1024, 2), states=[x["state"] for x in ops], max_queued_operations=max_queued)
        if any(x["state"] != "completed" for x in ops + [large_op]):
            raise AssertionError("large transfer did not complete")

        # Cancellation, process cleanup and explicit retry recovery.
        cancel = copy("/sdcard/Recovery/recover.bin")
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            op = next((x for x in snapshot_queue() if x["id"] == cancel["operation"]), None)
            if op and op["state"] == "running":
                break
            time.sleep(0.05)
        req("POST", "/api/operation/cancel", {"id": cancel["operation"]})
        cancelled = wait_op(cancel["operation"])
        time.sleep(1.0)
        cleanup_sample = sampler.samples[-1] if sampler.samples else {"processes": 0}
        retry = req("POST", "/api/transfers/resume", {"id": cancel["id"], "generation": state()["connection_generation"]}, ok=False)
        retried = None
        if retry.get("operation"):
            retried = wait_op(retry["operation"])
        measure("cancellation-and-recovery", cancelled_state=cancelled["state"], cleanup_processes=cleanup_sample.get("worker_processes", 0), retry_accepted=bool(retry.get("operation")), retry_state=(retried or {}).get("state"))
        if cancelled["state"] not in {"cancelled", "interrupted", "failed"}:
            raise AssertionError("cancellation did not reach a terminal non-complete state")
        if not retry.get("operation") or not retried or retried.get("state") != "completed":
            raise AssertionError("retry recovery was rejected or did not complete")

        time.sleep(1.0)
        process_summary = sampler.finish()
        httpd.shutdown(); httpd.server_close()
        result = {
            "boundary": "Stateful local ADB simulation only. Throughput is synthetic host-file copy throughput, not physical-device/USB/wireless throughput.",
            "parameters": {"catalog_files": args.catalog_files, "small_files": args.small_files, "large_mib": args.large_mib},
            "measurements": measurements,
            "processes": process_summary,
            "queue_growth": {"max_queued_operations": max_queued, "scheduler_limit": 3, "per_device_limit": 2},
            "duration_seconds": round(time.time() - started, 3),
            "result": "pass",
        }
        (out / "performance-results.json").write_text(json.dumps(result, indent=2), encoding="utf-8")
        print("PERFORMANCE_VALIDATION_PASS")
        print(json.dumps(result, indent=2))
        return 0
    finally:
        if not args.keep_work:
            shutil.rmtree(work, ignore_errors=True)
        else:
            print(f"WORK_DIR={work}")


if __name__ == "__main__":
    raise SystemExit(main())
