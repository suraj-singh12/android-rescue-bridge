#!/usr/bin/env python3
"""R0.11 host measurements: regression against R0.10 and folder stress.

1. Re-runs the R0.10 workload (bench/r010/bench.py: live-test, manage-test
   with 256 MiB and 1,000 small uploads) with the given binaries.
2. Folder stress: the simulated phone and the Mac app in one process
   (arr-r07-sim), driven through the page API by acceptance/r011/folders.py:
   a tree of SMALL files in 41 folders (12 levels deep, Unicode names, empty
   folders) plus one BIG MiB file, uploaded, downloaded back and compared
   byte for byte, uploaded again with skip, copied and moved on the phone.
   Records wall time, CPU seconds and peak memory of that process.
Linux host, loopback: overhead, not Android or Wi-Fi speed.

usage: bench.py ARR_DESKTOP ARR_SIM NTFY WORK OUT.csv [SMALL] [BIG_MIB]
"""
import csv, json, os, subprocess, sys, time

here = os.path.dirname(os.path.abspath(__file__))
desk, sim, ntfy, work, out = sys.argv[1:6]
small = sys.argv[6] if len(sys.argv) > 6 else "5000"
big = sys.argv[7] if len(sys.argv) > 7 else "256"
os.makedirs(work, exist_ok=True)
reg = os.path.join(work, "r010-workload.csv")
subprocess.run([sys.executable, os.path.join(here, "..", "r010", "bench.py"), desk, sim, ntfy, os.path.join(work, "r010"), reg], check=True,
               stdout=subprocess.DEVNULL)


def stat(pid):
    with open(f"/proc/{pid}/stat") as f:
        p = f.read().rsplit(")", 1)[1].split()
    cpu = (int(p[11]) + int(p[12])) / os.sysconf("SC_CLK_TCK")
    hwm = 0
    with open(f"/proc/{pid}/status") as f:
        for line in f:
            if line.startswith("VmHWM:"):
                hwm = int(line.split()[1]) // 1024
    return cpu, hwm


fw = os.path.join(work, "folders")
s = subprocess.Popen([sim, "--work", fw, "--interval", "2s", "--second-offline=false"], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
url = s.stdout.readline().strip()
time.sleep(1)
c0, _ = stat(s.pid)
t0 = time.time()
p = subprocess.run([sys.executable, os.path.join(here, "..", "..", "acceptance", "r011", "folders.py"), url, "Pixel", "--small", small, "--big-mib", big,
                    "--wait", "120"], capture_output=True, text=True)
wall = time.time() - t0
c1, hwm = stat(s.pid)
s.terminate()
res = json.loads(p.stdout.strip().splitlines()[-1])
rows = []
with open(reg) as f:
    for r in csv.DictReader(f):
        rows.append({"workload": "r010-" + r["mode"], "ok": r["ok"], "wall_s": r["wall_s"], "cpu_s": r["mac_cpu_s"], "peak_mib": r["mac_peak_mib"],
                     "phone_cpu_s": r["phone_sim_cpu_s"], "phone_peak_mib": r["phone_sim_peak_mib_after"],
                     "detail": f'download {r["download_mb_s"]} MB/s, upload {r["upload_mb_s"]} MB/s; {r["detail"]}'})
f = res["facts"]
rows.append({"workload": f"folder-stress-{small}-files-{big}MiB", "ok": res["ok"], "wall_s": round(wall, 1), "cpu_s": round(c1 - c0, 1), "peak_mib": hwm,
             "phone_cpu_s": "same process", "phone_peak_mib": "same process",
             "detail": f'upload {f.get("upload_s")} s, download+compare {f.get("download_s")} s; ' +
                       "; ".join(c["name"] + ": " + c["detail"] for c in res["checks"] if c["detail"])})
with open(out, "w", newline="") as fh:
    w = csv.DictWriter(fh, fieldnames=list(rows[0].keys()))
    w.writeheader()
    w.writerows(rows)
for r in rows:
    print(json.dumps(r))
