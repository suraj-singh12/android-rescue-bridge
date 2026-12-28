#!/usr/bin/env python3
"""R0.11 folder checks through the running Mac app (simulated or real phone).

Asks the phone's owner to allow changes, then uploads a synthetic folder
tree (deep nesting, Unicode names, empty folders, many small files, one
larger file), downloads it back and compares every byte, uploads it again
with "skip", copies and moves it on the phone, deletes to the trash and
puts it back. Prints one JSON line: {"ok":..., "checks":[...], "facts":{...}}.
Synthetic files only. Python 3 standard library (macOS /usr/bin/python3).

usage: folders.py URL_WITH_TOKEN DEVICE_NAME_PREFIX [--base PATH] [--wait SECONDS] [--small N] [--big-mib N]
"""
import hashlib
import http.cookiejar
import json
import os
import shutil
import sys
import tempfile
import time
import urllib.parse
import urllib.request

args = sys.argv[1:]
url, prefix = args[0], args[1]
opt = {"--base": "", "--wait": "900", "--small": "300", "--big-mib": "16"}
for i in range(2, len(args) - 1, 2):
    opt[args[i]] = args[i + 1]
base_url = url.split("/?t=")[0]
jar = http.cookiejar.CookieJar()
op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
op.open(url).read()
checks, facts = [], {}


def check(name, ok, detail=""):
    checks.append({"name": name, "ok": bool(ok), "detail": detail})
    print(("PASS " if ok else "FAIL ") + name + (" · " + detail if detail else ""), file=sys.stderr)
    return ok


def api(path, body=None, raw=None, status=False):
    data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
    req = urllib.request.Request(base_url + path, data=data, method="POST" if data is not None else "GET",
                                 headers={"Origin": base_url, "Content-Type": "application/json"})
    try:
        with op.open(req, timeout=120) as r:
            out = json.loads(r.read() or b"{}")
            return (r.status, out) if status else out
    except urllib.error.HTTPError as e:
        out = json.loads(e.read() or b"{}")
        if status:
            return e.code, out
        raise RuntimeError(out.get("error", str(e)))


def view(job):
    return api("/api/live/" + job)


def wait_group(job, gid, budget=1800):
    t0 = time.time()
    while time.time() - t0 < budget:
        for g in view(job)["groups"]:
            if g["id"] == gid and g.get("finished"):
                return g
        time.sleep(0.5)
    return {"state": "timeout"}


def make_tree(root, small, big):
    deep = "deep/" + "/".join("level %02d" % i for i in range(12))
    files = {deep + "/bottom.txt": b"bottom", "Ünïcødé 名前/トラック #1 (final) [v2].txt": "unicode".encode(),
             "spaces and 'quotes'/a & b.txt": b"odd"}
    for i in range(small):
        files["many/%02d/note-%04d.txt" % (i % 20, i)] = ("synthetic note %d\n" % i).encode() * (1 + i % 7)
    if big:
        files["video/large.bin"] = bytes(range(256)) * (big << 12)
    for rel, b in files.items():
        p = os.path.join(root, *rel.split("/"))
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "wb") as f:
            f.write(b)
    dirs = ["empty", "many/empty inside", deep + "/empty at the bottom"]
    for d in dirs:
        os.makedirs(os.path.join(root, *d.split("/")), exist_ok=True)
    return files, dirs


def tree(root):
    out = {}
    for d, subs, fs in os.walk(root):
        rel = os.path.relpath(d, root).replace(os.sep, "/")
        if not subs and not fs and rel != ".":
            out[rel + "/"] = "dir"
        for f in fs:
            p = os.path.join(d, f)
            with open(p, "rb") as h:
                out[(rel + "/" + f if rel != "." else f)] = hashlib.sha256(h.read()).hexdigest()
    return out


def upload(job, scope, path, root_name, local, files, dirs, conflict, folder):
    all_dirs = set(dirs)
    for rel in files:
        parts = rel.split("/")[:-1]
        for i in range(1, len(parts) + 1):
            all_dirs.add("/".join(parts[:i]))
    plan = api("/api/live/%s/upload-plan" % job, {"scope": scope, "path": path, "root": root_name, "Dirs": sorted(all_dirs),
               "conflict": conflict, "folder": folder, "files": [{"rel": r, "size": len(b)} for r, b in files.items()]})
    for rel, tid in plan["ids"].items():
        with open(os.path.join(local, *rel.split("/")), "rb") as f:
            body = f.read()
        api("/api/live/%s/upload?%s" % (job, urllib.parse.urlencode({"tid": tid, "size": len(body)})), raw=body)
    return plan, wait_group(job, plan["group"])


def main():
    state = api("/api/state")
    devs = [d for d in state["devices"] if d["id"] == prefix or d["name"].startswith(prefix)]
    if not check("phone paired", devs, prefix):
        return
    dev = devs[0]
    t0 = time.time()
    job = api("/api/devices/%s/live" % dev["id"], {"manage": True})["id"]
    print("Asked the phone. On the phone: tap 'Your Mac asks to change files', check the folder, tap Allow changes.", file=sys.stderr)
    v = {}
    while time.time() - t0 < float(opt["--wait"]):
        v = view(job)
        if v.get("connected") or v.get("phase") in ("stopped", "failed", "removed"):
            break
        time.sleep(1)
    if not check("owner allowed changes", v.get("connected") and v.get("write"), v.get("reason", "")):
        return
    facts["seconds_to_approval"] = int(time.time() - t0)
    facts["storage"] = v.get("storage") or "folders"
    scope = v["write"][0]
    base = opt["--base"]
    if facts["storage"] == "shared":
        ls = api("/api/live/%s/list?%s" % (job, urllib.parse.urlencode({"scope": scope, "path": "Android"})))
        names = {e["name"].lower() for e in ls.get("entries", [])}
        code, _ = api("/api/live/%s/list?%s" % (job, urllib.parse.urlencode({"scope": scope, "path": "Android/data"})), status=True)
        check("Android/data and Android/obb stay out of reach", not ({"data", "obb"} & names) and code != 200, "listing of Android: " + ", ".join(sorted(names)))
    check("phone supports folder features", {"list_offset", "restore"} <= set(v.get("caps", [])), ",".join(v.get("caps", [])))
    work = tempfile.mkdtemp(prefix="arr-r011-")
    try:
        local = os.path.join(work, "ARR-R011 tree")
        files, dirs = make_tree(local, int(opt["--small"]), int(opt["--big-mib"]))
        want = tree(local)
        name = "ARR-R011 tree " + time.strftime("%H%M%S")
        t1 = time.time()
        plan, g = upload(job, scope, base, name, local, files, dirs, "keep", "rename")
        facts["upload_s"] = round(time.time() - t1, 1)
        check("upload a folder tree", g["state"] == "done" and g["files"] == len(files),
              "%d files, %d folders, %s in %.1f s" % (g.get("files", 0), g.get("dirs", 0), g["state"], time.time() - t1))
        root = (base + "/" if base else "") + plan["root"]
        t1 = time.time()
        g = api("/api/live/%s/download-tree" % job, {"items": [{"scope": scope, "path": root, "dir": True}], "conflict": "keep"})
        g = wait_group(job, g["group"])
        facts["download_s"] = round(time.time() - t1, 1)
        got = tree(os.path.join(dev["folder"], "Recovered", scope, *root.split("/")))
        same = got == want
        check("download it back, every byte and empty folder", g["state"] == "done" and same,
              "%s, %d of %d entries match" % (g["state"], sum(1 for k in want if got.get(k) == want[k]), len(want)))
        _, g = upload(job, scope, base, name, local, files, dirs, "skip", "merge")
        check("upload again with skip: nothing replaced", g["state"] == "done" and g["skipped"] == len(files), "%d skipped" % g.get("skipped", 0))
        g = wait_group(job, api("/api/live/%s/tree" % job, {"op": "copy", "items": [{"scope": scope, "path": root, "dir": True}],
                                                           "dst_scope": scope, "dst_path": base, "conflict": "keep", "folder": "rename"})["group"])
        check("copy the folder on the phone", g["state"] == "done" and g["files"] == len(files), g["state"])
        copy = root + " (1)"
        g = wait_group(job, api("/api/live/%s/tree" % job, {"op": "move", "items": [{"scope": scope, "path": copy, "dir": True}],
                                                           "dst_scope": scope, "dst_path": root + "/many", "conflict": "keep", "folder": "rename"})["group"])
        check("move the copy into another folder", g["state"] == "done", g["state"])
        g = wait_group(job, api("/api/live/%s/tree" % job, {"op": "move", "items": [{"scope": scope, "path": root, "dir": True}],
                                                           "dst_scope": scope, "dst_path": root + "/many", "conflict": "keep", "folder": "rename"})["group"])
        check("moving a folder into itself is refused", g["state"] == "incomplete" and "inside itself" in g.get("error", ""), g.get("error", ""))
        code, tr = api("/api/live/%s/op" % job, {"op": "trash", "scope": scope, "path": root + "/many/" + os.path.basename(copy)}, status=True)
        check("delete the moved copy to the trash", code == 200 and tr.get("trashed", "").startswith(".Android Rescue trash/"), tr.get("trashed", tr.get("error", "")))
        if code == 200:
            code, rs = api("/api/live/%s/op" % job, {"op": "restore", "scope": scope, "path": tr["trashed"]}, status=True)
            check("put it back from the trash", code == 200, rs.get("trashed", rs.get("error", "")))
        facts["test_folder"] = scope + "/" + root
        facts["files"] = len(files)
    finally:
        shutil.rmtree(work, ignore_errors=True)
        api("/api/live/%s/close" % job, {})


try:
    main()
except Exception as e:  # report, never hide
    check("folder checks ran", False, str(e))
ok = bool(checks) and all(c["ok"] for c in checks)
print(json.dumps({"event": "result", "ok": ok, "checks": checks, "facts": facts}))
sys.exit(0 if ok else 2)
