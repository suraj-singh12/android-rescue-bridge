#!/usr/bin/env python3
"""Stateful local ADB simulator used only for authorized application testing.

It implements the small ordinary-ADB surface Android Rescue needs, backed by a
host directory supplied in ANDROID_RESCUE_SIM_ROOT. It is not an emulator and
must never be represented as physical-device evidence.
"""
from __future__ import annotations

import hashlib
import fcntl
import json
import os
import re
import select
import shlex
import shutil
import signal
import subprocess
import sys
import termios
import time
import tty
import zipfile
from pathlib import Path, PurePosixPath

SERIAL = os.environ.get("ANDROID_RESCUE_SIM_SERIAL", "SIMULATOR-001")
ROOT = Path(os.environ.get("ANDROID_RESCUE_SIM_ROOT", "/tmp/android-rescue-sim-device")).resolve()
STATE_PATH = Path(os.environ.get("ANDROID_RESCUE_SIM_STATE", str(ROOT / "sim-state.json")))

PROPS = {
    "ro.product.manufacturer": "StatefulSim",
    "ro.product.model": "Rescue Simulator",
    "ro.product.device": "statefulsim",
    "ro.build.version.release": "14",
    "ro.build.version.sdk": "34",
    "ro.build.fingerprint": "StatefulSim/statefulsim/statefulsim:14/UP1A/1:userdebug/test-keys",
    "ro.serialno": "SIMSERIAL0001",
}


def state() -> dict:
    try:
        return json.loads(STATE_PATH.read_text())
    except Exception:
        return {"visible": True, "authorized": True}


def connected() -> bool:
    st = state()
    return bool(st.get("visible", True) and st.get("authorized", True))


def drop() -> None:
    """Simulate the transport disappearing part-way through a command."""
    current = state()
    current.update(visible=False, drop_on_push=0, drop_on_publish=False)
    STATE_PATH.write_text(json.dumps(current))


def fail(msg: str, rc: int = 1) -> int:
    print(msg, file=sys.stderr)
    return rc


def host_path(remote: str) -> Path:
    remote = remote
    aliases = ("/storage/emulated/0", "/sdcard", "/storage/self/primary")
    for alias in aliases:
        if remote == alias or remote.startswith(alias + "/"):
            rel = remote[len(alias):].lstrip("/")
            p = Path(os.path.abspath(ROOT / "sdcard" / rel))
            base = Path(os.path.abspath(ROOT / "sdcard"))
            if p == base or base in p.parents:
                return p
            raise ValueError("path escapes simulated storage")
    if remote == "/":
        return ROOT / "sdcard"
    return ROOT / "system" / remote.lstrip("/")


def canonical(remote: str) -> str:
    if remote.startswith("/data/app/"):
        return remote
    if remote in ("/sdcard", "/storage/self/primary", "/storage/emulated/0"):
        normalized = "/storage/emulated/0"
    else:
        normalized = remote
        for alias in ("/sdcard", "/storage/self/primary"):
            if remote.startswith(alias + "/"):
                normalized = "/storage/emulated/0" + remote[len(alias):]
                break
    try:
        hp = host_path(normalized)
        rp = Path(os.path.realpath(hp))
        base = (ROOT / "sdcard").resolve()
        if rp == base:
            return "/storage/emulated/0"
        if base in rp.parents:
            return "/storage/emulated/0/" + rp.relative_to(base).as_posix()
        # A symlink escaping simulated shared storage has no shared-storage alias.
        return "/" + rp.relative_to(ROOT).as_posix() if ROOT in rp.parents else normalized
    except Exception:
        return normalized


def unquote_path(token: str) -> str:
    try:
        return shlex.split(token)[0]
    except Exception:
        return token.strip("'\"")


def extract_quoted_path(command: str) -> str:
    m = re.search(r"(?:if \[ -[drfe] |stat -c [^ ]+ |readlink -f )((?:'[^']*')|(?:\"[^\"]*\")|(?:/[^ ]+))", command)
    return unquote_path(m.group(1)) if m else "/sdcard"


def prop_value(key: str) -> str:
    if os.environ.get("ANDROID_RESCUE_SIM_EMPTY_PROPS") == "1":
        return ""
    return state().get("props", {}).get(key, PROPS.get(key, ""))


def android_mtime(ns):
    seconds, nanoseconds = divmod(ns, 1_000_000_000)
    clock = time.strftime("%Y-%m-%d %H:%M:%S", time.gmtime(seconds + 19800))
    return f"{clock}.{nanoseconds:09d} +0530"


def metadata_stat(fmt, path):
    """Fixture stat for executable protocol tests, including macOS CI."""
    source = Path(path)
    fault = state().get("metadata_faults", {}).get(source.name)
    if toybox := os.environ.get("ANDROID_RESCUE_TEST_TOYBOX"):
        if not fault:
            os.execv(toybox, [toybox, "stat", "-c", fmt, path])
    st = source.stat()
    size, modified = st.st_size, android_mtime(st.st_mtime_ns)
    if fault == "missing" and "%y" in fmt:
        return 1
    if fault == "malformed" or (fault in {"combined", "inconsistent"} and fmt == "%s\n%y"):
        modified = f"{size}|{modified}"
        if fault == "inconsistent":
            size += 1
    print(fmt.replace("%s", str(size)).replace("%y", modified))
    return 0


def metadata_shell(root, paths, body):
    # Run the generated command body unchanged against the local fixture tree.
    # Only map the command's input paths and the canonical output fields.
    test_adb = shlex.join([sys.executable, __file__])
    command = (
        f'stat() {{ {test_adb} --metadata-stat "$2" "$3"; }}; '
        f'readlink() {{ {test_adb} --metadata-readlink "$2"; }}; '
        f'root={shlex.quote(str(host_path(root)))}; for p in '
        + shlex.join(str(host_path(path)) for path in paths) + "; do" + body
    )
    shell = os.environ.get("ANDROID_RESCUE_TEST_SHELL", "/bin/sh")
    proc = subprocess.run([shell, "-c", command], capture_output=True,
                          env={**os.environ, "TZ": "IST-5:30"})
    fields = proc.stdout.split(b"\0")
    base = os.fsencode(ROOT / "sdcard")
    for i in range(3, len(fields) - 1, 4):
        if fields[i] == base or fields[i].startswith(base + b"/"):
            fields[i] = b"/storage/emulated/0" + fields[i][len(base):]
    sys.stdout.buffer.write(b"\0".join(fields))
    sys.stderr.buffer.write(proc.stderr)
    return proc.returncode


def shell_once(command: str) -> int:
    if not connected():
        return fail("error: device offline")
    command = command.strip()
    if command.startswith("for p in ") and "; do if [ -e " in command and "stat -c" not in command:
        for name in shlex.split(command[len("for p in "):command.index("; do if")]):
            if host_path(name).exists() or host_path(name).is_symlink():
                print(name)
        return 0
    if command.startswith(("test -d ", "test ! -e ", "mkdir ", "rm -f ", "readlink -f /sdcard")):
        parts = shlex.split(command)
        if parts[0] == "readlink":
            print(canonical(parts[2]))
        elif parts[:2] == ["test", "-d"]:
            if "stat" in parts:
                info = host_path(parts[2]).stat()
                print(f"{info.st_dev}:{info.st_ino}")
            return int(not host_path(parts[2]).is_dir())
        elif parts[0] == "test":
            dest = host_path(parts[3])
            if dest.exists():
                return 1
            if "mv" in parts:
                host_path(parts[parts.index("mv") + 2]).rename(dest)
                if state().get("drop_on_publish"):
                    drop()
                    return fail("error: closed")
        elif parts[0] == "mkdir":
            if state().get("deny_send"):
                return fail("Permission denied")
            host_path(parts[-1]).mkdir(exist_ok="-p" in parts)
        elif parts[0] == "rm":
            staged = host_path(parts[2].rstrip(";"))
            if staged.name == "payload" and staged.parent.name.startswith(".rescue-"):
                staged.unlink(missing_ok=True)
                staged.parent.rmdir()
        return 0
    if command.startswith("dumpsys package org.fixture."):
        info = state()["installed"][command.split()[-1]]
        print("versionCode=" + str(info[0]) + " splits=[" + ", ".join(info[1]) + "]")
        return 0
    if command == "pm list packages -u":
        print("package:android")
    if command.startswith("sha256sum ") and state().get("no_sha"):
        return 127
    if command.startswith("root=") and ("scope-v1" in command or "scope-v2" in command):
        current = state()
        if delay := current.get("metadata_delay"):
            time.sleep(delay)
        root_word, words = command.split("; for p in ", 1)
        root = shlex.split(root_word)[0][5:]
        words, body = words.split("; do", 1)
        paths = shlex.split(words)
        legacy = "scope-v1" in body
        if current.get("metadata_shell") and not legacy:
            return metadata_shell(root, paths, body)
        denied = set(current.get("denied", []))
        for raw in paths:
            p = host_path(raw)
            real = ""
            if raw in denied:
                kind = "Q" if p.is_dir() else "P"
            elif p.is_symlink():
                kind = "L"
            else:
                kind = "D" if p.is_dir() else "F" if p.is_file() else "O" if p.exists() else "M"
            if kind in {"F", "D", "L"}:
                real = canonical(raw)
            size = modified = ""
            if kind == "F" and (real == root or real.startswith(root + "/")):
                st = p.stat()
                size = "" if raw in current.get("unknown_sizes", []) else str(st.st_size)
                modified = android_mtime(st.st_mtime_ns)
            # The browser qualification can run a pre-#49 checkout.
            fields = (("scope-v1", kind, size, modified, real) if legacy else
                      ("scope-v2", kind, f"{size}\n{modified}" if size or modified else "", real))
            sys.stdout.buffer.write(b"".join(os.fsencode(item) + b"\0" for item in fields))
        return 0
    if command.startswith("p=") and "android_rescue_scope:" in command:
        raw = shlex.split(command.split("; if [", 1)[0])[0][2:]
        p = host_path(raw)
        kind = ("P" if raw in state().get("denied", []) else "L" if p.is_symlink() else
                "D" if p.is_dir() else "F" if p.is_file() else "O" if p.exists() else "M")
        size, modified = (p.stat().st_size, android_mtime(p.stat().st_mtime_ns)) if p.exists() else ("", "")
        print(f"android_rescue_scope:{kind}|{size}|{modified}")
        return 0
    if "echo __android_rescue_ok__" in command:
        print("__android_rescue_ok__")
        return 0
    if command.startswith("for p in ") and "stat -c %s" in command and "printf" in command:
        try:
            words = command[len("for p in "):].split("; do", 1)[0]
            for raw in shlex.split(words):
                p = host_path(raw)
                kind = "D" if p.is_dir() else "F" if p.is_file() else "O" if p.exists() else "M"
                if 'k=P;' in command and raw in state().get("denied", []):
                    kind = "P"
                if p.exists():
                    size = str(p.stat().st_size)
                    modified = time.strftime("%Y-%m-%d %H:%M:%S +0000", time.gmtime(p.stat().st_mtime))
                else:
                    size = modified = ""
                sys.stdout.write("" + kind + "" + size + "" + modified)
            return 0
        except Exception:
            return 1
    if command.strip() == "command -v sha256sum":
        print("/system/bin/sha256sum")
        return 0
    if command.startswith("sha256sum "):
        try:
            parts = shlex.split(command.split("2>/dev/null")[0])
            if len(parts) < 2:
                return 1
            p = host_path(parts[1])
            if not p.is_file():
                return 1
            print(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {parts[1]}")
            return 0
        except Exception:
            return 1
    if command.startswith("printf '%s='") and "getprop" in command:
        for key in re.findall(r"getprop\s+([A-Za-z0-9._-]+)", command):
            print(f"{key}={prop_value(key)}")
        if "__android_rescue_ok__" in command:
            print("__android_rescue_ok__")
        return 0
    if command.startswith("getprop"):
        parts = command.split()
        if len(parts) == 1:
            for k, v in sorted(PROPS.items()):
                print(f"[{k}]: [{v}]")
        else:
            print(prop_value(parts[1].strip("'\"")))
        return 0
    if re.match(r"if \[ -d .+ \] && \[ -r .+ \]; then echo YES; fi", command):
        p = host_path(extract_quoted_path(command))
        if p.is_dir() and os.access(p, os.R_OK):
            print("YES")
        return 0
    if command.startswith("if [ -d ") and "echo D" in command:
        p = host_path(extract_quoted_path(command))
        print("D" if p.is_dir() else "F" if p.is_file() else "O" if p.exists() else "M")
        return 0
    if command.startswith("stat -c"):
        p = host_path(shlex.split(command)[3])
        if not p.exists():
            return 1
        if "%s|%y" in command:
            print(f"{p.stat().st_size}|{time.strftime('%Y-%m-%d %H:%M:%S +0000', time.gmtime(p.stat().st_mtime))}")
        else:
            print(p.stat().st_size)
        return 0
    if "readlink -f" in command:
        raw = extract_quoted_path(command)
        if "|| exit 1" in command and not host_path(raw).exists():
            return 1
        resolved = canonical(raw)
        if "printf" in command and "\\037" in command:
            sys.stdout.write("\x1f" + resolved + "\n\x1f")
        else:
            print(resolved)
        return 0
    if command.startswith("cmd user list"):
        print("UserInfo{0:Owner:13} running")
        return 0
    if command.startswith("ls -1A /storage"):
        print("\n".join(["emulated", "self", *state().get("extra_storage", [])]))
        return 0
    if command.startswith("pm list packages"):
        for package in state().get("packages", {}):
            if "-3" not in command or package != "org.test.system":
                print("package:" + package)
        return 0
    if command.startswith("pm path"):
        package = shlex.split(command)[-1]
        for name in state()["packages"][package]:
            print(f"package:/data/app/{package}/{name}")
        return 0
    if command.startswith("run-as "):
        package = command.split()[1]
        if package != "org.test.notes":
            return fail("run-as: package not debuggable")
        print("/data/user/0/" + package)
        return 0
    if command.startswith("content query"):
        if "call_log" in command:
            return fail("Permission denial")
        if "mms" in command:
            print("No result found.")
        elif "calendar" in command:
            return fail("Unknown URI")
        else:
            print("Row: 0 body=synthetic message")
        return 0
    if command.startswith("settings list"):
        return 0
    if command.startswith("uname"):
        print("Linux localhost 6.6.0-stateful-sim #1 SMP PREEMPT x86_64")
        return 0
    if command == "id":
        print("uid=2000(shell) gid=2000(shell) groups=2000(shell)")
        return 0
    if command == "date":
        print(time.strftime("%a %b %d %H:%M:%S GMT %Y", time.gmtime()))
        return 0
    if command.startswith("ls -la /storage"):
        print("drwxr-xr-x 3 root everybody 4096 2026-01-01 00:00 emulated")
        print("lrwxrwxrwx 1 root root 11 2026-01-01 00:00 self -> emulated/0")
        return 0
    if command.startswith("df"):
        print("Filesystem Size Used Avail Use% Mounted on\n/dev/statefulsim 64G 1G 63G 2% /storage/emulated")
        return 0
    if command.startswith("mount"):
        print("/dev/statefulsim on /storage/emulated type ext4 (rw,seclabel)")
        return 0
    if command.startswith("dumpsys battery"):
        print("Current Battery Service state:\n  level: 100\n  status: 5")
        return 0
    if command.startswith("wm size"):
        print("Physical size: 1080x2400")
        return 0
    if command.startswith("wm density"):
        print("Physical density: 420")
        return 0
    if command.startswith("getenforce"):
        print("Enforcing")
        return 0
    if command.startswith("sm list"):
        print("private mounted null\nemulated mounted null")
        return 0
    # Unknown inventory/provider commands succeed empty, matching ordinary ADB
    # permission variance without pretending protected data exists.
    return 0


def list_remote(remote: str, recursive: bool, kind: str = "", mindepth=None, maxdepth=None) -> list[str]:
    base_remote = canonical(remote).rstrip("/") or "/"
    base = host_path(base_remote)
    rows = []
    if not base.exists():
        return rows
    base_depth = len(base.parts)
    if recursive:
        walker = os.walk(base)
        for root, dirs, files in walker:
            dirs.sort(); files.sort()
            depth = len(Path(root).parts) - base_depth
            names = files if kind == "f" else dirs if kind == "d" else dirs + files
            for name in names:
                p = Path(root) / name
                rel = p.relative_to(ROOT / "sdcard").as_posix()
                rows.append("/storage/emulated/0/" + rel)
    else:
        for p in sorted(base.iterdir(), key=lambda x: x.name):
            if kind == "f" and not p.is_file():
                continue
            if kind == "d" and not p.is_dir():
                continue
            rel = p.relative_to(ROOT / "sdcard").as_posix()
            rows.append("/storage/emulated/0/" + rel)
    return rows


def exec_out(argv: list[str]) -> int:
    if not connected():
        return fail("error: device offline")
    cmd = argv[2] if len(argv) > 2 and argv[0] == "sh" and argv[1] == "-c" else " ".join(argv)
    if "find" not in cmd or "-print0" not in cmd:
        return 0
    tokens = shlex.split(cmd)
    try:
        idx = tokens.index("find")
        remote = tokens[idx + 1]
    except Exception:
        remote = "/sdcard"
    recursive = "-type" in tokens
    kind = ""
    if "-maxdepth" in tokens and tokens[tokens.index("-maxdepth") + 1] == "0" and "-exec" in tokens:
        if state().get("no_typed_find"):
            return fail("find: batched -exec unavailable")
        sys.stdout.buffer.write(os.fsencode(remote) + b"\0")
        return 0
    if "-type" in tokens:
        try:
            kind = tokens[tokens.index("-type") + 1]
        except Exception:
            kind = ""
    scoped = "-o" in tokens and "-type" in tokens
    if scoped:
        recursive = True
        kind = ""
    elif "-maxdepth" in tokens:
        recursive = False
    delay = state().get("find_delay", 0)
    if delay:
        (ROOT / "find-pid").write_text(str(os.getpid()))
        time.sleep(delay)
    typed = "-exec" in tokens
    if recursive and (scoped or kind in {"f", "l"}):
        base = ROOT / "sdcard"
        for folder, dirs, files in os.walk(host_path(canonical(remote))):
            dirs.sort()
            prefix = "/storage/emulated/0/" + os.path.relpath(folder, base).removeprefix("./")
            if prefix.endswith("/."):
                prefix = prefix[:-1]
            else:
                prefix += "/"
            rows = []
            for name in sorted(files + [name for name in dirs if os.path.islink(os.path.join(folder, name))]):
                local = os.path.join(folder, name)
                link = os.path.islink(local)
                if link and (scoped or kind == "l") or not link and kind != "l" and os.path.isfile(local):
                    rows.append((b"L" if typed and link else b"") + os.fsencode(prefix + name) + b"\0")
            if rows:
                sys.stdout.buffer.write(b"".join(rows))
                sys.stdout.buffer.flush()
    else:
        rows = list_remote(remote, recursive=recursive, kind=kind)
        sys.stdout.buffer.write(b"".join(os.fsencode(row) + b"\0" for row in rows))
    if remote in state().get("partial_roots", []):
        return fail("find: permission denied in an unenumerated subtree")
    return 0


def copy_one(src: Path, dst: Path) -> None:
    if src.is_dir():
        if dst.exists() and dst.is_dir():
            dst = dst / src.name
        shutil.copytree(src, dst, dirs_exist_ok=True)
        return
    dst.parent.mkdir(parents=True, exist_ok=True)
    delay = float(os.environ.get("ANDROID_RESCUE_SIM_COPY_DELAY", "0") or 0)
    with src.open("rb") as inp, dst.open("wb") as out:
        while True:
            chunk = inp.read(1024 * 256)
            if not chunk:
                break
            out.write(chunk)
            out.flush()
            current = state()
            if current.get("hold_file") == src.name:
                checkpoint = ROOT / "copy-checkpoint.json"
                temporary = checkpoint.with_name(f"checkpoint-{os.getpid()}.tmp")
                temporary.write_text(json.dumps({"file": src.name, "bytes": out.tell(), "size": src.stat().st_size}))
                os.replace(temporary, checkpoint)
                while connected() and state().get("hold_file") == src.name:
                    time.sleep(.025)
            if not connected():
                raise OSError("device disconnected during copy")
            if delay:
                time.sleep(delay)


def pull(args: list[str]) -> int:
    if not connected():
        return fail("error: device offline")
    if args and args[0] == "-a":
        args = args[1:]
    if len(args) < 2:
        return fail("adb pull requires source and destination")
    local = Path(args[-1])
    try:
        for remote in args[:-1]:
            src = host_path(canonical(remote))
            if not src.exists():
                return fail(f"adb: error: remote object '{remote}' does not exist")
            target = local
            if len(args[:-1]) == 1 and not (local.exists() and local.is_dir()) and local.suffix == ".part":
                target = local
            elif local.exists() and local.is_dir() or len(args[:-1]) > 1:
                target = local / src.name
            copy_one(src, target)
            print(f"{remote}: 1 file pulled, 0 skipped.")
        return 0
    except Exception as exc:
        return fail(f"adb pull failed: {exc}")


def repl(marker=None) -> int:
    if not connected():
        return fail("error: device offline")
    cwd = "/storage/emulated/0"
    fd = sys.stdin.fileno()
    if os.environ.get("ANDROID_RESCUE_SIM_NATIVE_SHELL") == "1":
        # Dev fixture only. Production never invokes a host shell for Phone Shell.
        fcntl.ioctl(fd, termios.TIOCSCTTY, 0)
        if marker:
            print(marker, flush=True)
        os.chdir(ROOT / "sdcard")
        os.environ.update(PS1="rescue:\\W $ ", PS2="> ", TERM="xterm-256color", HISTFILE="/dev/null")
        os.execv("/bin/bash", ["bash", "--noprofile", "--norc", "-i"])
    if os.isatty(fd):
        tty.setraw(fd)
        attrs = termios.tcgetattr(fd)
        attrs[1] |= termios.OPOST | termios.ONLCR
        termios.tcsetattr(fd, termios.TCSANOW, attrs)
    if marker:
        print(marker)
    print("/ $ ", end="", flush=True)
    pending = bytearray()
    while True:
        typed = bytearray()
        while True:
            if not pending:
                chunk = os.read(fd, 4096)
                if not chunk:
                    return 0
                pending.extend(chunk)
            key = pending.pop(0)
            if key in (10, 13):
                break
            if key in (8, 127):
                if typed:
                    typed.pop()
            elif key == 3:
                typed.clear()
                print("^C", flush=True)
            else:
                typed.append(key)
        line = typed.decode("utf-8", "replace")
        print(line, flush=True)
        line = line.strip()
        if line in {"exit", "logout"}:
            return 0
        parts = shlex.split(line) if line else []
        cmd = parts[0] if parts else ""
        try:
            if cmd == "pwd":
                print(cwd)
            elif cmd == "cd" and len(parts) > 1:
                target = parts[1]
                if target == "..":
                    target = str(PurePosixPath(cwd).parent)
                elif not target.startswith("/"):
                    target = str(PurePosixPath(cwd) / target)
                if host_path(canonical(target)).is_dir():
                    cwd = canonical(target)
                else:
                    print(f"cd: {parts[1]}: No such file or directory")
            elif cmd == "ls":
                target = canonical(parts[1]) if len(parts) > 1 else cwd
                p = host_path(target)
                print("\n".join(sorted(x.name for x in p.iterdir())) if p.is_dir() else f"ls: {target}: No such file or directory")
            elif cmd == "echo":
                print(" ".join(parts[1:]))
            elif cmd == "sha256sum" and len(parts) > 1:
                p = host_path(canonical(parts[1]))
                print(hashlib.sha256(p.read_bytes()).hexdigest() + "  " + parts[1] if p.is_file() else f"sha256sum: {parts[1]}: No such file")
            elif cmd == "sleep":
                deadline = time.monotonic() + (float(parts[1]) if len(parts) > 1 else 1)
                print("sim-sleep-started", flush=True)
                while time.monotonic() < deadline:
                    if 3 in pending:
                        pending.remove(3)
                        print("^C")
                        break
                    if not select.select([fd], [], [], max(0, deadline - time.monotonic()))[0]:
                        break
                    chunk = os.read(fd, 4096)
                    if not chunk:
                        return 0
                    pending.extend(chunk)
            elif cmd:
                print(f"sh: {cmd}: inaccessible or not found")
        except KeyboardInterrupt:
            print("^C")
        except Exception as exc:
            print(f"sh: {exc}")
        sys.stdout.write(cwd + " $ "); sys.stdout.flush()
    return 0


def main(argv: list[str]) -> int:
    if argv[:1] == ["--metadata-stat"]:
        return metadata_stat(*argv[1:])
    if argv[:1] == ["--metadata-readlink"]:
        print(Path(argv[1]).resolve())
        return 0
    try:
        with (ROOT / "adb-calls.log").open("a", encoding="utf-8") as log:
            log.write(json.dumps(argv) + "\n")
    except Exception:
        pass
    if argv[:1] == ["start-server"] or argv[:1] == ["kill-server"]:
        return 0
    current = state()
    serial = current.get("endpoint") or SERIAL
    if argv[:2] == ["devices", "-l"]:
        if connected():
            print("List of devices attached")
            print(f"{serial} device product:statefulsim model:Rescue_Simulator device:statefulsim transport_id:{current.get('transport_id', 1)}")
            if current.get("second_device"):
                print("SIMULATOR-002 device product:statefulsim model:Other_Android device:statefulsim transport_id:99")
        elif state().get("visible", True):
            print("List of devices attached")
            print(f"{SERIAL} unauthorized transport_id:1")
        else:
            print("List of devices attached")
        return 0
    if argv[:1] == ["pair"] and current.get("pairing_address") == (argv[1] if len(argv) > 1 else None):
        if sys.stdin.readline().strip() != "123456":
            return fail("Incorrect synthetic pairing code")
        print("Successfully paired")
        return 0
    if argv and argv[0] in {"connect", "disconnect", "pair"}:
        print("connected" if argv[0] != "disconnect" else "disconnected")
        return 0
    if len(argv) >= 2 and argv[0] in {"-s", "-t"}:
        target = serial if argv[0] == "-s" else str(current.get("transport_id", 1))
        if argv[1] != target:
            return fail(f"error: device '{argv[1]}' not found")
        argv = argv[2:]
    if not argv:
        return 0
    if argv[0] == "get-state":
        if not connected():
            return fail("error: device offline")
        print("device")
        return 0
    if argv[0] == "push":
        if current.get("eof_push"):
            return fail("adb: error: failed to read copy response: EOF")
        if current.get("drop_on_push"):
            current["drop_on_push"] -= 1
            STATE_PATH.write_text(json.dumps(current))
            if not current["drop_on_push"]:
                host_path(argv[2]).write_bytes(b"incomplete")
                drop()
                return fail("adb: error: failed to read copy response: EOF")
        if current.get("push_delay"):
            host_path(argv[2]).write_bytes(b"incomplete")
        time.sleep(current.get("push_delay", 0))
        if not connected():
            return fail("offline")
        shutil.copyfile(argv[1], host_path(argv[2]))
        if current.get("corrupt_push"):
            host_path(argv[2]).write_bytes(b"corrupt")
        return 0
    if argv[0] in ("install", "install-multiple"):
        assert argv[1] == "-R"
        assert (argv[0] == "install") == (len(argv) == 3)
        records = []
        for apk in argv[2:]:
            with zipfile.ZipFile(apk) as archive:
                records.append(json.loads(archive.comment))
        package, version, _ = records[0]
        if package.endswith(".denied") or current.get("reject_install"):
            return fail(current.get("reject_install", "INSTALL_FAILED_USER_RESTRICTED"))
        packages = current.setdefault("packages", {})
        if package in packages:
            return fail("INSTALL_FAILED_ALREADY_EXISTS")
        parts = [part or "base" for _, _, part in records]
        packages[package] = [part + ".apk" for part in parts]
        current.setdefault("installed", {})[package] = [0 if current.get("wrong_version") else version, parts]
        STATE_PATH.write_text(json.dumps(current))
        print("Success")
        return 0
    if argv[0] == "shell":
        if len(argv) == 1:
            return repl()
        if argv[1] == "-T" and len(argv) == 3:
            if argv[2].startswith("find "):
                return exec_out(["sh", "-c", argv[2]])
            return shell_once(argv[2])
        if argv[1] == "-tt" and len(argv) == 3:
            marker = re.search(r"'(android_rescue_[0-9a-f]+)'; exec /system/bin/sh -i$", argv[2])
            return repl(marker.group(1)) if marker else fail("Unexpected synthetic PTY bootstrap")
        return shell_once(" ".join(argv[1:]))
    if argv[:3] == ["exec-out", "run-as", "org.test.notes"]:
        import tarfile
        with tarfile.open(fileobj=sys.stdout.buffer, mode="w|") as archive:
            archive.add(ROOT / "note.txt", arcname="files/note.txt")
        return 0
    if argv[0] == "exec-out":
        return exec_out(argv[1:])
    if argv[0] == "pull":
        return pull(argv[1:])
    if argv[0] == "bugreport":
        time.sleep(current.get("report_delay", 0))
        if not current.get("missing_report"):
            with zipfile.ZipFile(Path(argv[1]) / "report.zip", "w") as report:
                report.writestr("bugreport-test.txt", "synthetic diagnostics")
        return 0
    return 0


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda signum, frame: sys.exit(143))
    raise SystemExit(main(sys.argv[1:]))
