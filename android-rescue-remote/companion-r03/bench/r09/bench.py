#!/usr/bin/env python3
"""R0.9 comparative workload for the saved-copy engines (host only).

Same synthetic dataset as internal/stsync/bench_test.go: 40 photos,
1,000 small documents and one 256 MiB video (about 281 MiB). Runs the
real restic (saved copies, the selected engine) and the real rclone with
a crypt remote over a loopback WebDAV server (the rejected alternative)
under the same conditions and prints CSV rows:

  engine,step,seconds,cpu_s,max_rss_mib,detail

usage: bench.py RESTIC RCLONE WORKDIR
Loopback and local disk only: these are not network or provider results.
"""
import hashlib, os, random, shutil, signal, socket, subprocess, sys, time

restic, rclone, work = sys.argv[1:4]
shutil.rmtree(work, ignore_errors=True)
os.makedirs(work)
src = os.path.join(work, "phone")
rows = []


def wr(path, size, seed):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    r = random.Random(seed)
    with open(path, "wb") as f:
        left = size
        while left:
            n = min(left, 1 << 20)
            f.write(r.randbytes(n))
            left -= n


def dataset():
    for i in range(1, 41):
        wr(f"{src}/Camera/IMG_{i:04d}.jpg", (60 + i * 23) << 10, i)
    for i in range(1, 1001):
        wr(f"{src}/Documents/note-{i:04d}.txt", 1024 + (i * 37) % 7168, 5000 + i)
    wr(f"{src}/Camera/VID_0001.mp4", 256 << 20, 77)


def sums(root):
    out = {}
    for d, _, fs in os.walk(root):
        for f in fs:
            p = os.path.join(d, f)
            rel = os.path.relpath(p, root)
            if rel.startswith(".arr") or "/.arr" in rel:
                continue
            h = hashlib.sha256()
            with open(p, "rb") as fh:
                for b in iter(lambda: fh.read(1 << 20), b""):
                    h.update(b)
            out[rel] = h.hexdigest()
    return out


def run(engine, step, cmd, env=None, cwd=None, kill_after=None, detail=""):
    t0 = time.time()
    p = subprocess.Popen(cmd, env=env, cwd=cwd, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    if kill_after:
        time.sleep(kill_after)
        p.send_signal(signal.SIGINT)
    _, status, ru = os.wait4(p.pid, 0)
    p.returncode = os.waitstatus_to_exitcode(status)
    err = p.stderr.read().decode(errors="replace")
    el = time.time() - t0
    rows.append((engine, step, f"{el:.2f}", f"{ru.ru_utime + ru.ru_stime:.2f}", f"{ru.ru_maxrss / 1024:.0f}", detail))
    if p.returncode != 0 and not kill_after:
        print(f"# {engine} {step} failed: {err[-400:]}", file=sys.stderr)
    return p.returncode


def note(detail):
    """Sets the detail of the last row after the step ran."""
    e = rows[-1]
    rows[-1] = e[:5] + (detail,)


def du(path):
    t = 0
    for d, _, fs in os.walk(path):
        for f in fs:
            t += os.path.getsize(os.path.join(d, f))
    return t


dataset()
want = sums(src)
total = sum(os.path.getsize(os.path.join(d, f)) for d, _, fs in os.walk(src) for f in fs)
mib = total / (1 << 20)

# ---- restic (saved copies) -------------------------------------------------
pw = os.path.join(work, "pw")
open(pw, "w").write("bench-password")
repo = os.path.join(work, "restic-repo")
R = [restic, "-r", repo, "--password-file", pw, "--no-cache", "-q"]
subprocess.run(R + ["init"], check=True, capture_output=True)
run("restic", "first saved copy", R + ["backup", ".", "--host", "bench"], cwd=src, detail=f"{len(want)} files {mib:.0f} MiB")
rows.append(("restic", "stored size", "", "", "", f"{du(repo) / (1 << 20):.0f} MiB for {mib:.0f} MiB (random data does not compress)"))
run("restic", "unchanged saved copy", R + ["backup", ".", "--host", "bench"], cwd=src, detail="nothing new stored")
before = du(repo)
os.rename(f"{src}/Camera/IMG_0001.jpg", f"{src}/Camera/IMG_0001-renamed.jpg")
for i in range(1, 6):
    os.remove(f"{src}/Documents/note-{i:04d}.txt")
wr(f"{src}/Camera/IMG_0002.jpg", 300 << 10, 4242)
run("restic", "copy after rename, 5 deletions, 1 edit", R + ["backup", ".", "--host", "bench"], cwd=src)
note(f"stored {(du(repo) - before) / 1024:.0f} KiB more for a 300 KiB edit (the rename is deduplicated)")
out = os.path.join(work, "restic-out")
t0 = time.time()
run("restic", "time to first file (one document)", R + ["restore", "latest", "--target", out + "-one", "--include", "/Documents/note-0500.txt"])
run("restic", "restore everything (verified)", R + ["restore", "latest", "--target", out, "--verify"], detail="")
got = sums(out)
cur = sums(src)
rows.append(("restic", "restored content", "", "", "", "identical" if got == cur else f"DIFFERS ({len(set(got.items()) ^ set(cur.items()))})"))
# Interrupted restore: stop after 1.5 s, then run again on the same folder.
out2 = os.path.join(work, "restic-out2")
run("restic", "restore interrupted after 0.9 s", R + ["restore", "latest", "--target", out2], kill_after=0.9)
note(f"{du(out2) / (1 << 20):.0f} of {mib:.0f} MiB present when stopped" if os.path.exists(out2) else "nothing written yet")
run("restic", "restore resumed", R + ["restore", "latest", "--target", out2, "--overwrite", "if-changed", "--verify"])
rows.append(("restic", "resumed content", "", "", "", "identical" if sums(out2) == cur else "DIFFERS"))
first = subprocess.run(R + ["snapshots", "--json"], capture_output=True, text=True).stdout
ids = [x.split('"')[0] for x in first.split('"short_id":"')[1:]]
out3 = os.path.join(work, "restic-first")
run("restic", "restore the first copy (before deletions)", R + ["restore", ids[0], "--target", out3])
rows.append(("restic", "first copy still has deleted files", "", "", "", str(all(os.path.exists(f"{out3}/Documents/note-{i:04d}.txt") for i in range(1, 6)))))
run("restic", "full check (read all data)", R + ["check", "--read-data"])

# ---- rclone crypt over WebDAV (alternative) ---------------------------------
s = socket.socket(); s.bind(("127.0.0.1", 0)); port = s.getsockname()[1]; s.close()
dav = os.path.join(work, "dav")
os.makedirs(dav)
srv = subprocess.Popen([rclone, "serve", "webdav", dav, "--addr", f"127.0.0.1:{port}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
time.sleep(1.5)
conf = os.path.join(work, "rclone.conf")
obscured = subprocess.run([rclone, "obscure", "bench-password"], capture_output=True, text=True, check=True).stdout.strip()
open(conf, "w").write(f"[dav]\ntype = webdav\nurl = http://127.0.0.1:{port}\nvendor = other\n\n[sec]\ntype = crypt\nremote = dav:vault\npassword = {obscured}\n")
env = dict(os.environ, RCLONE_CONFIG=conf)
# Restore the original dataset first so both engines start from the same files.
shutil.rmtree(src); dataset()
# restic through the same rclone WebDAV server, for an equal destination.
RR = [restic, "-r", "rclone:dav:restic-vault", "--password-file", pw, "--no-cache", "-q", "-o", f"rclone.program={rclone}"]
subprocess.run(RR + ["init"], env=env, check=True, capture_output=True)
run("restic-over-rclone-webdav", "first saved copy", RR + ["backup", ".", "--host", "bench"], env=env, cwd=src, detail=f"{len(want)} files {mib:.0f} MiB")
run("restic-over-rclone-webdav", "restore everything (verified)", RR + ["restore", "latest", "--target", os.path.join(work, "rr-out"), "--verify"], env=env)
rows.append(("restic-over-rclone-webdav", "restored content", "", "", "", "identical" if sums(os.path.join(work, "rr-out")) == sums(src) else "DIFFERS"))
run("rclone-crypt", "first copy", [rclone, "copy", src, "sec:", "--transfers", "4"], env=env, detail=f"{len(want)} files {mib:.0f} MiB")
names = [f for _, _, fs in os.walk(dav) for f in fs]
rows.append(("rclone-crypt", "stored size", "", "", "", f"{du(os.path.join(dav, 'vault')) / (1 << 20):.0f} MiB; names readable on server: {any('IMG_' in n or 'note-' in n for n in names)}"))
run("rclone-crypt", "unchanged copy", [rclone, "copy", src, "sec:"], env=env)
before = du(os.path.join(dav, "vault"))
os.rename(f"{src}/Camera/IMG_0001.jpg", f"{src}/Camera/IMG_0001-renamed.jpg")
run("rclone-crypt", "copy after rename", [rclone, "copy", src, "sec:"], env=env)
note(f"stored {(du(os.path.join(dav, 'vault')) - before) / 1024:.0f} KiB more (renamed file uploaded again)")
run("rclone-crypt", "sync, mirror before deletions", [rclone, "sync", src, "sec:"], env=env)
for i in range(1, 6):
    os.remove(f"{src}/Documents/note-{i:04d}.txt")
run("rclone-crypt", "sync after 5 deletions (no --backup-dir)", [rclone, "sync", src, "sec:"], env=env)
left = subprocess.run([rclone, "lsf", "sec:Documents"], env=env, capture_output=True, text=True).stdout.split()
rows.append(("rclone-crypt", "deleted files kept on server", "", "", "", str(all(f"note-{i:04d}.txt" in left for i in range(1, 6)))))
rout = os.path.join(work, "rclone-out")
run("rclone-crypt", "time to first file (one document)", [rclone, "copy", "sec:Documents/note-0500.txt", rout + "-one"], env=env)
run("rclone-crypt", "restore everything", [rclone, "copy", "sec:", rout, "--transfers", "4"], env=env)
rows.append(("rclone-crypt", "restored content", "", "", "", "identical" if sums(rout) == sums(src) else "DIFFERS"))
# Interrupted upload of a new large file, then a rerun.
wr(f"{src}/Camera/VID_0002.mp4", 1024 << 20, 78)
run("rclone-crypt", "1 GiB upload interrupted after 0.5 s", [rclone, "copy", src, "sec:"], env=env, kill_after=0.5)
run("rclone-crypt", "upload rerun", [rclone, "copy", src, "sec:"], env=env)
note("completed; partial-upload reuse depends on the backend and was not measured")
before = du(repo)
run("restic", "1 GiB new video: copy stopped after 4 s", R + ["backup", ".", "--host", "bench"], cwd=src, kill_after=4.0)
mid = du(repo)
note(f"{(mid - before) / (1 << 20):.0f} MiB already stored when stopped")
run("restic", "saved copy rerun after the stop", R + ["backup", ".", "--host", "bench"], cwd=src)
note(f"stored {(du(repo) - mid) / (1 << 20):.0f} MiB more; {(du(repo) - before) / (1 << 20):.0f} MiB in total for 1,024 MiB of new data")
srv.terminate()

print("engine,step,seconds,cpu_s,max_rss_mib,detail")
for r in rows:
    print(",".join(str(x).replace(",", ";") for x in r))
shutil.rmtree(work, ignore_errors=True)
