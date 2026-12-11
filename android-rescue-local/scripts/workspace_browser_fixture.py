#!/usr/bin/env python3
"""Serve the real loopback workspace with disposable stateful ADB test data."""

import argparse
import json
import os
import secrets
import shutil
import sys
import tempfile
from http.server import ThreadingHTTPServer
from pathlib import Path

from run_stateful_acceptance import LOCAL_ROOT, make_fixture


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("control", type=Path, help="Private temporary connection descriptor")
    parser.add_argument("--app-root", type=Path, default=LOCAL_ROOT, help="Run another checkout with the same fixture")
    parser.add_argument("--native-shell", action="store_true", help="Use interactive host Bash on the synthetic PTY")
    parser.add_argument("--large-catalog", action="store_true", help="Add the issue #45 discovery fixtures")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="rescue-browser-") as directory:
        root = Path(directory).resolve()
        fixtures = root / "fixture"
        make_fixture(fixtures, small_files=6)
        phone = fixtures / "device"
        camera = phone / "sdcard/DCIM/Camera"
        for entry in camera.iterdir():
            entry.unlink()
        for name, sample, length, modified in (
            ("Alpine morning.jpg", b"synthetic alpine", 4_200_000, 1795276800),
            ("Lake at dusk.jpg", b"synthetic lake", 6_100_000, 1795363200),
            ("Trail video.mp4", b"synthetic trail", 34_700_000, 1795363200),
        ):
            file = camera / name
            with file.open("wb") as stream:
                stream.write(sample)
                stream.truncate(length)
            os.utime(file, (modified, modified))
        (phone / "sdcard/DCIM/Outside the camera.jpg").write_bytes(b"cross-folder")
        if args.large_catalog:
            catalog = phone / "sdcard/ZZ qualification"
            for batch in range(101):
                folder = catalog / f"a{batch:03}"
                folder.mkdir(parents=True)
                for index in range(1000 if batch < 100 else 10):
                    (folder / f"{index:03}.irrelevant").touch()
            tail = catalog / "z_late"
            tail.mkdir()
            for name in ("draft café.docx", "late.PDF", "open.odt", "sheet.xlsx", "slides.PpTx"):
                (tail / name).write_text(name, encoding="utf-8")
            for index in range(61):
                (tail / f"review {index:02}.txt").write_text("synthetic document", encoding="utf-8")
            (tail / "alias").symlink_to(tail / "late.PDF")
        destinations = root / "mac"
        destinations.mkdir()
        home = root / "home"
        home.mkdir()
        fakebin = root / "bin"
        fakebin.mkdir()
        shutil.copy2(LOCAL_ROOT / "tests/stateful_adb.py", fakebin / "adb")
        (fakebin / "adb").chmod(0o755)
        state = phone / "sim-state.json"
        app_root = args.app_root.resolve()
        os.environ.update(
            HOME=str(home), PATH=str(fakebin) + os.pathsep + os.environ["PATH"],
            ANDROID_RESCUE_SIM_ROOT=str(phone), ANDROID_RESCUE_SIM_STATE=str(state),
            PYTHONPATH=str(app_root), ANDROID_RESCUE_SIM_NATIVE_SHELL=str(int(args.native_shell)),
        )
        sys.path.insert(0, str(app_root))
        from rescue_app.webapp import Handler, RescueServer

        app = RescueServer()
        app.settings["output_dir"] = str(root / "Rescues")
        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as http:
            http.app, http.token = app, secrets.token_urlsafe(24)
            try:
                fd = os.open(args.control, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(fd, "w") as fp:
                    json.dump({"url": f"http://127.0.0.1:{http.server_port}", "token": http.token,
                               "state": str(state), "mac": str(destinations)}, fp)
                http.serve_forever()
            except KeyboardInterrupt:
                pass
            finally:
                app.shutdown()


if __name__ == "__main__":
    main()
