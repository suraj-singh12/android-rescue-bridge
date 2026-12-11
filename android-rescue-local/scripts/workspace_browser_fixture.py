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
        destinations = root / "mac"
        destinations.mkdir()
        home = root / "home"
        home.mkdir()
        fakebin = root / "bin"
        fakebin.mkdir()
        shutil.copy2(LOCAL_ROOT / "tests/stateful_adb.py", fakebin / "adb")
        (fakebin / "adb").chmod(0o755)
        state = phone / "sim-state.json"
        os.environ.update(
            HOME=str(home), PATH=str(fakebin) + os.pathsep + os.environ["PATH"],
            ANDROID_RESCUE_SIM_ROOT=str(phone), ANDROID_RESCUE_SIM_STATE=str(state),
            PYTHONPATH=str(LOCAL_ROOT),
        )
        sys.path.insert(0, str(LOCAL_ROOT))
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
