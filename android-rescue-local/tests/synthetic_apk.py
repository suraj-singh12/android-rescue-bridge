"""Small binary XML manifest fixtures. No executable code or signatures."""
import json
import struct
import sys
import zipfile
from pathlib import Path


def write(path, package, split="", version=17):
    pack = struct.pack
    strings = ["manifest", "package", "versionCode", "split", package, split,
               "http://schemas.android.com/apk/res/android"]
    offsets = blob = b""
    for s in strings:
        offsets += pack("<I", len(blob))
        blob += bytes([len(s), len(s)]) + s.encode() + b"\0"
    blob += b"\0" * (-len(blob) % 4)
    start = 28 + len(offsets)
    pool = pack("<HH6I", 1, 28, start + len(blob), len(strings), 0, 256, start, 0) + offsets + blob
    null = 0xffffffff
    attrs = [(null, 1, 3, 4), (6, 2, 16, version)]
    if split:
        attrs.append((null, 3, 3, 5))
    root = pack("<HH5I6H", 0x102, 16, 36 + 20 * len(attrs), 1, null, null, 0, 20, 20, len(attrs), 0, 0, 0)
    for ns, key, fmt, val in attrs:
        root += pack("<IIIHBBI", ns, key, null, 8, 0, fmt, val)
    data = pool + root + pack("<HH5I", 0x103, 16, 24, 1, null, null, 0)
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr("AndroidManifest.xml", pack("<HHI", 3, 8, 8 + len(data)) + data)
        archive.comment = json.dumps([package, version, split]).encode()


if __name__ == "__main__":
    for name in ("one", "two", "three", "ambiguous", "base", "denied"):
        write(Path(sys.argv[1]) / (name + ".apk"), "org.fixture." + name)
    write(Path(sys.argv[1]) / "split.apk", "org.fixture.base", "config.en")
