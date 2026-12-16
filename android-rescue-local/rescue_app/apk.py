"""Read only the manifest identity needed for new-only Package Manager installs."""
from __future__ import annotations

import re
import struct
import zipfile


def strings(pool):
    count, _, flags, start = struct.unpack_from("<4I", pool, 8)
    header = struct.unpack_from("<H", pool, 2)[0]

    def read(index):
        if index >= count:
            raise ValueError
        pos = start + struct.unpack_from("<I", pool, header + index * 4)[0]
        if flags & 256:
            pos += 2 if pool[pos] & 128 else 1
            size = pool[pos]
            if size & 128:
                pos += 1
                size = ((size & 127) << 8) | pool[pos]
            pos += 1
            encoding = "utf8"
        else:
            size = struct.unpack_from("<H", pool, pos)[0] * 2
            pos += 2
            encoding = "utf-16le"
        if pos + size >= len(pool):
            raise ValueError
        return pool[pos:pos + size].decode(encoding)
    return read


def manifest(data):
    kind, pos, end = struct.unpack_from("<HHI", data)
    if kind != 3 or pos != 8 or end != len(data):
        raise ValueError
    read = None
    while pos < end:
        kind, header, length = struct.unpack_from("<HHI", data, pos)
        if not 8 <= header <= length <= end - pos:
            raise ValueError
        chunk = data[pos:pos + length]
        pos += length
        if kind == 1:
            read = strings(chunk)
        if kind != 0x102:
            continue
        name, offset, stride, count = struct.unpack_from("<IHHH", chunk, header + 4)
        if not read or read(name) != "manifest" or stride != 20:
            raise ValueError
        values = {}
        for i in range(count):
            ns, key, _, _, _, fmt, value = struct.unpack_from("<IIIHBBI", chunk, header + offset + stride * i)
            key = read(key)
            if key not in {"package", "split", "versionCode", "versionCodeMajor"}:
                continue
            if key in values or fmt not in (3, 16, 17):
                raise ValueError
            if key in {"package", "split"}:
                if ns != 0xffffffff or fmt != 3:
                    raise ValueError
            elif read(ns) != "http://schemas.android.com/apk/res/android":
                raise ValueError
            values[key] = read(value) if fmt == 3 else value
        package = values["package"]
        split = values.get("split", "")
        if not re.fullmatch(r"[A-Za-z]\w*(?:\.[A-Za-z]\w*)+", package, re.ASCII):
            raise ValueError
        if not re.fullmatch(r"[a-zA-Z0-9_.]*", split):
            raise ValueError
        version = int(values["versionCode"]) + (int(values.get("versionCodeMajor", 0)) << 32)
        return package, version, split
    raise ValueError


def identify(stream):
    try:
        with zipfile.ZipFile(stream) as archive:
            name = "AndroidManifest.xml"
            if archive.namelist().count(name) != 1 or archive.getinfo(name).file_size > 8 << 20:
                raise ValueError
            return manifest(archive.read(name))
    except (zipfile.BadZipFile, IndexError, KeyError, ValueError, RuntimeError, struct.error, TypeError) as exc:
        raise ValueError("Choose a valid .apk with a readable Android binary manifest and version code") from exc


def plans(files, split_set):
    groups = {}
    for item in files:
        package, version, split = item["apk"]
        group = groups.setdefault(package, {"package": package, "version": version, "parts": {}})
        if version != group["version"] or split in group["parts"]:
            raise ValueError("Duplicate APK or conflicting versions for " + package)
        group["parts"][split] = item
    if split_set and (len(groups) != 1 or len(files) < 2):
        raise ValueError("Select one base and its splits for a single application")
    for group in groups.values():
        if "" not in group["parts"] or (not split_set and len(group["parts"]) != 1):
            raise ValueError("Select the base and all required splits together in split mode")
    return list(groups.values())
