#!/usr/bin/env python3
"""Stage, build and verify Local distributions. This script has no publishing capability."""

import argparse
import ast
import hashlib
import io
import json
import os
import platform
import plistlib
import re
import shutil
import signal
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
import zipfile
from contextlib import suppress
from pathlib import Path

LOCAL = Path(__file__).resolve().parents[1]
APP = "Android Rescue Local.app"
EXECUTABLE = "MacOS/Android Rescue Local"
VERSION = r"[1-9][0-9]{0,3}\.(?:0|[1-9][0-9]?)\.(?:0|[1-9][0-9]?)"
VENDOR = "rescue_app/ui/vendor"
VENDOR_FILES = ("xterm.js", "xterm.css", "xterm.LICENSE", "addon-fit.js", "addon-fit.LICENSE")
NOTES, PROVENANCE, CHECKSUMS = "RELEASE_NOTES.md", "PROVENANCE.json", "SHA256SUMS.txt"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def git(*args):
    return subprocess.check_output(["git", "-C", LOCAL.parent, *args])


def product_version(root):
    tree = ast.parse((root / "rescue_app/__init__.py").read_text(encoding="utf-8"))
    assignment = next(node for node in tree.body if isinstance(node, ast.Assign)
                      and any(isinstance(target, ast.Name) and target.id == "APP_VERSION" for target in node.targets))
    version = ast.literal_eval(assignment.value)
    require(isinstance(version, str) and re.fullmatch(VERSION, version), "Invalid product release version")
    return version


def source_files(root):
    root = root.resolve()
    files = [root / name for name in ("android-rescue.command", "android_rescue.py", "README.md",
                                     "ANDROID_RESCUE_README.md", "ARCHITECTURE.md")]
    files += [root / name for name in ("LICENSE", "NOTICE") if (root / name).is_file()]
    for pattern in ("rescue_app/*.py", "rescue_app/ui/*.js", "rescue_app/ui/*.css", "docs/**/*.md"):
        files.extend(root.glob(pattern))
    files.extend(root / VENDOR / name for name in VENDOR_FILES)
    for file in files:
        require(file.is_file() and not file.is_symlink() and root in file.resolve().parents,
                f"Unsafe or missing distribution file: {file.name}")
    return sorted(file.relative_to(root) for file in files)


def stage(root, destination):
    for relative in source_files(root):
        target = destination / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(root / relative, target)


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def verify_vendor(root):
    contract = (root / "docs/TERMINAL_DEPENDENCIES.md").read_text(encoding="utf-8")
    for name in VENDOR_FILES:
        match = re.search(r"^\| `" + re.escape(name) + r"` \| `([a-f0-9]{64})` \|$", contract, re.M)
        require(match and sha256((root / VENDOR / name).read_bytes()) == match[1],
                f"Bundled asset does not match its pinned SHA-256: {name}")


def release_notes(root, version, commit):
    changelog = (root / "docs/CHANGELOG.md").read_text(encoding="utf-8")
    heading = f"## {version}\n"
    require(changelog.count(heading) == 1, f"Expected one changelog entry for {version}")
    notes = changelog.split(heading, 1)[1].split("\n## ", 1)[0].strip()
    require(notes, f"Missing release notes for {version}")
    return (f"# Android Rescue Local {version}\n\n{notes}\n\n"
            f"Source commit `{commit}`.\n\n"
            "Requires macOS, Python and Android platform-tools (ADB). The app is unsigned and unnotarized. "
            "The portable archive includes the compatibility CLI and launches the same local workspace. "
            "See the bundled installation guide.\n")


def distribution_names(version):
    prefix = f"android-rescue-local-{version}"
    return f"{prefix}-macos-app.zip", f"{prefix}-portable.zip"


def zip_tree(directory, target, timestamp):
    with zipfile.ZipFile(target, "x", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for file in sorted(directory.rglob("*")):
            if file.is_file():
                info = zipfile.ZipInfo(file.relative_to(directory).as_posix(), time.gmtime(timestamp)[:6])
                mode = 0o755 if file.stat().st_mode & 0o111 else 0o644
                info.external_attr = (stat.S_IFREG | mode) << 16
                archive.writestr(info, file.read_bytes(), zipfile.ZIP_DEFLATED, compresslevel=9)


def checksums(directory, assets):
    return "".join(f"{sha256((directory / name).read_bytes())}  {name}\n" for name in sorted(assets))


def build(output, commit):
    require(re.fullmatch(r"[0-9a-f]{40}", commit), "Use the full source commit SHA")
    timestamp = int(git("show", "-s", "--format=%ct", commit))
    with tempfile.TemporaryDirectory(prefix="rescue-build-") as temp:
        work = Path(temp)
        snapshot = git("archive", commit, "android-rescue-local")
        with tarfile.open(fileobj=io.BytesIO(snapshot)) as archive:
            archive.extractall(work, filter="data")
        root = work / "android-rescue-local"
        version = product_version(root)
        notes = release_notes(root, version, commit)
        verify_vendor(root)
        output.mkdir(parents=True, exist_ok=False)
        app_zip, portable_zip = distribution_names(version)

        mac = work / "mac"
        subprocess.run(["bash", root / "scripts/build_macos_app.sh", mac / APP], check=True)
        zip_tree(mac, output / app_zip, timestamp)
        portable = work / "portable"
        stage(root, portable / f"Android Rescue Local {version}")
        zip_tree(portable, output / portable_zip, timestamp)

        (output / NOTES).write_text(notes, encoding="utf-8")
        provenance = {"version": version, "source_commit": commit, "source_epoch": timestamp,
                      "os": platform.system(), "os_release": platform.release(), "macos_version": platform.mac_ver()[0],
                      "architecture": platform.machine(),
                      "python": platform.python_version(), "workflow_run": os.getenv("GITHUB_RUN_ID"),
                      "workflow_attempt": os.getenv("GITHUB_RUN_ATTEMPT"),
                      "event": os.getenv("GITHUB_EVENT_NAME"), "ref": os.getenv("GITHUB_REF")}
        (output / PROVENANCE).write_text(json.dumps(provenance, indent=2) + "\n", encoding="utf-8")
        (output / CHECKSUMS).write_text(checksums(output, [app_zip, portable_zip, NOTES, PROVENANCE]), encoding="utf-8")
    print(f"Built {version} distributions from {commit}")


def extract_checked(archive_file, directory, expected):
    with zipfile.ZipFile(archive_file) as archive:
        require(sorted(archive.namelist()) == sorted(expected), f"Unexpected archive contents: {archive_file.name}")
        for entry in archive.infolist():
            mode = entry.external_attr >> 16
            source, executable = expected[entry.filename]
            require(stat.S_ISREG(mode) and stat.S_IMODE(mode) == (0o755 if executable else 0o644),
                    f"Invalid file or mode: {entry.filename}")
            data = archive.read(entry)
            if source:
                require(data == source.read_bytes(), f"Payload differs from source: {entry.filename}")
            dest = directory / entry.filename
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(data)
            dest.chmod(stat.S_IMODE(mode))


LOOPBACK_READY = re.compile(rb"Android Rescue Local: (http://127\.0\.0\.1:[1-9][0-9]{0,4}/\?token=[A-Za-z0-9_-]+)")
TOKEN_QUERY = re.compile(rb"(token=)[^\s&\"'<>]+", re.IGNORECASE)


def await_loopback(process, stdout, timeout=20):
    deadline = time.monotonic() + timeout
    remainder = b""
    while time.monotonic() < deadline:
        chunk = stdout.read(4096)
        if chunk:
            *lines, remainder = (remainder + chunk).split(b"\n")
            for line in lines:
                match = LOOPBACK_READY.fullmatch(line.rstrip(b"\r"))
                if match:
                    return match[1].decode("ascii")
                if line.startswith(b"Android Rescue Local:"):
                    raise ValueError("Invalid loopback readiness announcement")
            require(len(remainder) <= 8192, "Launcher emitted an oversized startup line")
        elif process.poll() is not None:
            raise ValueError(f"Launcher exited with status {process.returncode} before announcing loopback readiness")
        else:
            time.sleep(0.02)
    raise ValueError("Timed out waiting for a complete loopback readiness announcement")


def startup_log(path, token):
    with path.open("rb") as stream:
        # Include enough lookbehind to redact a token that crosses the output cutoff.
        stream.seek(max(0, path.stat().st_size - 4608))
        data = stream.read(4608)
    data = TOKEN_QUERY.sub(rb"\1[redacted]", data)
    if token:
        data = data.replace(token.encode("ascii"), b"[redacted]")
    return data[-4096:].decode("utf-8", errors="replace").strip() or "(empty)"


def stop_launcher(process):
    with suppress(ProcessLookupError):
        os.killpg(process.pid, signal.SIGINT)
    try:
        process.wait(timeout=10)
    except subprocess.TimeoutExpired:
        with suppress(ProcessLookupError):
            os.killpg(process.pid, signal.SIGKILL)
        process.wait(timeout=5)


def smoke_launch(launcher, resources, scratch):
    # Isolate the test launcher from the runner's browser, ADB and case state.
    scratch.mkdir()
    adb = scratch / "adb"
    shutil.copy2(LOCAL / "tests/stateful_adb.py", adb)
    adb.chmod(0o755)
    (scratch / "sitecustomize.py").write_text(
        "import os, pathlib, shutil, webbrowser\n"
        "pathlib.Path.home = classmethod(lambda cls: cls(os.environ['RESCUE_SMOKE_PROFILE']))\n"
        "webbrowser.open = lambda *_args, **_kwargs: False\n"
        "which = shutil.which\n"
        "shutil.which = lambda cmd, *args, **kwargs: os.environ['RESCUE_SMOKE_ADB'] "
        "if cmd == 'adb' else which(cmd, *args, **kwargs)\n",
        encoding="utf-8",
    )
    env = {key: value for key, value in os.environ.items()
           if not key.startswith("PYTHON") and key not in {"__PYVENV_LAUNCHER__", "BASH_ENV"}}
    profile = scratch / "profile"
    profile.mkdir()
    env.update(HOME=str(profile), PYTHONPATH=str(scratch), PYTHONDONTWRITEBYTECODE="1",
               RESCUE_SMOKE_PROFILE=str(profile), RESCUE_SMOKE_ADB=str(adb),
               ANDROID_RESCUE_SIM_ROOT=str(scratch), ANDROID_RESCUE_SIM_SERIAL="PACKAGE-SMOKE")
    stdout_path, stderr_path = scratch / "stdout.log", scratch / "stderr.log"
    token = None
    # Regular files let readiness poll partial output without blocking on a pipe
    # line or stalling the child when an unread pipe fills.
    with stdout_path.open("wb") as output, stderr_path.open("wb") as errors, subprocess.Popen(
            [launcher], cwd=scratch, env=env, stdin=subprocess.DEVNULL,
            stdout=output, stderr=errors, start_new_session=True) as process:
        try:
            with stdout_path.open("rb", buffering=0) as stdout:
                url = await_loopback(process, stdout)
            token = url.split("token=", 1)[1]
            opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            with opener.open(url, timeout=15) as response:
                page = response.read().decode()
                policy = response.headers.get("Content-Security-Policy", "")
            require("connect-src 'self'" in policy and 'default-src' in policy, "Missing loopback content policy")
            for name in ("xterm.js", "xterm.css", "addon-fit.js"):
                require((resources / VENDOR / name).read_text(encoding="utf-8") in page,
                        f"Extracted app did not serve its bundled {name}")
            try:
                opener.open(url.split("?")[0] + "api/state", timeout=15)
            except urllib.error.HTTPError as exc:
                require(exc.code == 403, "Expected token enforcement on the extracted app")
            else:
                raise ValueError("Extracted app accepted an unauthenticated API call")
        except (OSError, ValueError, OverflowError) as exc:
            # HTTP and launcher errors can include the full readiness URL.
            detail = TOKEN_QUERY.sub(rb"\1[redacted]", str(exc).encode("utf-8"))
            if token:
                detail = detail.replace(token.encode("ascii"), b"[redacted]")
            raise ValueError(
                f"{launcher.name}: {detail.decode('utf-8', errors='replace')}\n"
                f"stdout: {startup_log(stdout_path, token)}\n"
                f"stderr: {startup_log(stderr_path, token)}"
            ) from None
        finally:
            stop_launcher(process)


def verify(args):
    directory, commit = args.directory, args.commit
    require(re.fullmatch(r"[0-9a-f]{40}", commit) and git("rev-parse", "HEAD").decode().strip() == commit,
            "Checkout the exact candidate before verifying its distribution")
    version = product_version(LOCAL)
    app, portable = distribution_names(version)
    assets = [app, portable, NOTES, PROVENANCE]
    require({file.name for file in directory.iterdir()} == set(assets + [CHECKSUMS]) and
            all(file.is_file() and not file.is_symlink() for file in directory.iterdir()),
            "Unexpected release artifact files")
    require((directory / CHECKSUMS).read_text(encoding="utf-8") == checksums(directory, assets),
            "Release checksum manifest does not match the artifacts")
    provenance = json.loads((directory / PROVENANCE).read_text(encoding="utf-8"))
    require(provenance["version"] == version and provenance["source_commit"] == commit and
            provenance["source_epoch"] == int(git("show", "-s", "--format=%ct", commit)),
            "Release provenance does not match the source version or commit")
    if args.qualification:
        run, attempt = args.qualification
        require(provenance["workflow_run"] == run and provenance["workflow_attempt"] == attempt and
                provenance["ref"] == f"refs/heads/release-{version}" and provenance["event"] == "push" and
                provenance["os"] == "Darwin", "Artifact did not come from the approved macOS qualification run")
    require((directory / NOTES).read_text(encoding="utf-8") == release_notes(LOCAL, version, commit),
            "Release notes do not match the source changelog")
    verify_vendor(LOCAL)
    with tempfile.TemporaryDirectory(prefix="rescue-verify-") as temp:
        work = Path(temp)
        payload = {rel.as_posix(): (LOCAL / rel, bool((LOCAL / rel).stat().st_mode & 0o111))
                   for rel in source_files(LOCAL)}
        app_root = f"{APP}/Contents"
        mac_assets = {f"{app_root}/Resources/{rel}": entry for rel, entry in payload.items()}
        mac_assets[f"{app_root}/Info.plist"] = (None, False)
        mac_assets[f"{app_root}/{EXECUTABLE}"] = (None, True)
        extract_checked(directory / app, work, mac_assets)
        portable_root = f"Android Rescue Local {version}"
        extract_checked(directory / portable, work, {f"{portable_root}/{rel}": entry for rel, entry in payload.items()})
        package = work / app_root
        plist = plistlib.loads((package / "Info.plist").read_bytes())
        require(all(plist[key] == version for key in ("CFBundleVersion", "CFBundleShortVersionString")) and
                plist["CFBundleExecutable"] == Path(EXECUTABLE).name and
                plist["CFBundleIdentifier"] == "local.androidrescue.operator", "Invalid macOS application metadata")
        for launcher, resources in ((package / EXECUTABLE, package / "Resources"),
                                    (work / portable_root / "android-rescue.command", work / portable_root)):
            subprocess.run(["bash", "-n", launcher], check=True)
            if args.smoke:
                expected = subprocess.check_output([sys.executable, LOCAL / "android_rescue.py", "--version"])
                actual = subprocess.check_output([resources / "android-rescue.command", "--cli", "--version"])
                require(actual == expected, "Extracted CLI version differs from the compatibility engine")
                smoke_launch(launcher, resources, work / ("app-smoke" if resources.name == "Resources" else "portable-smoke"))
    print(f"Verified {version} artifacts and provenance for {commit}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("version")
    staging = commands.add_parser("stage")
    staging.add_argument("directory", type=Path)
    for command in ("build", "verify"):
        operation = commands.add_parser(command)
        operation.add_argument("--commit", required=True)
        operation.add_argument("directory", type=Path)
        if command == "verify":
            operation.add_argument("--smoke", action="store_true")
            operation.add_argument("--qualification", nargs=2, metavar=("RUN", "ATTEMPT"))
    args = parser.parse_args()
    if args.command == "version":
        print(product_version(LOCAL))
    elif args.command == "stage":
        stage(LOCAL, args.directory)
    elif args.command == "build":
        build(args.directory.resolve(), args.commit)
    else:
        verify(args)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError, zipfile.BadZipFile) as exc:
        sys.exit(f"Release verification failed: {exc}")
