#!/usr/bin/env python3
"""R0.10 host measurements: live recovery and file management.

Runs the real arr-desktop acceptance modes (live-test, manage-test) against
the simulated phone (arr-r07-sim, the same Go phone agent Companion uses)
through a real ntfy server on loopback. Records wall time, transfer speed,
CPU seconds and peak memory of the Mac process (arr-desktop) and of the
simulated phone process. Linux host, loopback network: these are host
simulation numbers, not Android or Wi-Fi measurements.

usage: bench.py ARR_DESKTOP ARR_SIM NTFY WORK OUT.csv
"""
import csv
import json
import os
import resource
import shutil
import subprocess
import sys
import time


def proc(pid, field):
    try:
        with open(f"/proc/{pid}/status") as f:
            for line in f:
                if line.startswith(field + ":"):
                    return int(line.split()[1])
    except OSError:
        pass
    return -1


def cpu(pid):
    try:
        with open(f"/proc/{pid}/stat") as f:
            p = f.read().rsplit(")", 1)[1].split()
        return (int(p[11]) + int(p[12])) / os.sysconf("SC_CLK_TCK")
    except OSError:
        return -1.0


def main():
    desk, sim, ntfy, work, out = sys.argv[1:6]
    shutil.rmtree(work, ignore_errors=True)
    os.makedirs(work)
    port = "18097"
    n = subprocess.Popen([ntfy, "serve", "--listen-http", "127.0.0.1:" + port, "--base-url", "http://127.0.0.1:" + port,
                          "--cache-duration", "12h", "--cache-file", os.path.join(work, "cache.db")],
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    time.sleep(1)
    s = subprocess.Popen([sim, "--work", os.path.join(work, "sim"), "--mailbox", "http://127.0.0.1:" + port, "--interval", "2s",
                          "--second-offline=false"], stdout=subprocess.DEVNULL, stderr=open(os.path.join(work, "sim.log"), "w"))
    time.sleep(2)
    env = dict(os.environ, ARR_REHEARSAL_LOOPBACK="1")
    common = ["--store-file", os.path.join(work, "sim", "devices.json"), "--insecure-file-store", "--root", os.path.join(work, "mac")]
    devs = json.loads(subprocess.run([desk, "--mode", "devices"] + common, capture_output=True, text=True, env=env).stdout)
    dev = devs["devices"][0]["id"]
    rows = []
    runs = [
        ("live-test", ["--count", "16"]),
        ("manage-test", ["--big-mib", "256", "--many", "1000"]),
    ]
    for mode, extra in runs:
        c0, m0 = cpu(s.pid), proc(s.pid, "VmHWM")
        t0 = time.time()
        r0 = resource.getrusage(resource.RUSAGE_CHILDREN)
        p = subprocess.run([desk, "--mode", mode, "--device", dev, "--wait", "2m", "--out", os.path.join(work, "out-" + mode)] + common + extra,
                           capture_output=True, text=True, env=env)
        r1 = resource.getrusage(resource.RUSAGE_CHILDREN)
        wall = time.time() - t0
        res = json.loads(p.stdout.strip().splitlines()[-1])
        rows.append({
            "mode": mode, "ok": res["ok"], "wall_s": round(wall, 2),
            "mac_cpu_s": round((r1.ru_utime - r0.ru_utime) + (r1.ru_stime - r0.ru_stime), 2),
            "mac_peak_mib": round(r1.ru_maxrss / 1024, 1),
            "phone_sim_cpu_s": round(cpu(s.pid) - c0, 2),
            "phone_sim_peak_mib_before": round(m0 / 1024, 1), "phone_sim_peak_mib_after": round(proc(s.pid, "VmHWM") / 1024, 1),
            "download_mb_s": round(res["facts"].get("download_mb_s", 0), 1), "upload_mb_s": round(res["facts"].get("upload_mb_s", 0), 1),
            "seconds_to_connect": res["facts"].get("seconds_to_connect", ""),
            "checks_passed": sum(1 for c in res["checks"] if c["ok"]), "checks": len(res["checks"]),
            "detail": "; ".join(f'{c["name"]}: {c.get("detail", "")}' for c in res["checks"] if "many" in c["name"] or "download" in c["name"] or "browse" in c["name"]),
        })
        print(json.dumps(rows[-1]))
    s.terminate()
    n.terminate()
    with open(out, "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
        w.writeheader()
        w.writerows(rows)


if __name__ == "__main__":
    main()
