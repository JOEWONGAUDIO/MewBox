#!/usr/bin/env python3
"""Check a MewBox SPK layout and CPU type without installing the package."""

import argparse
import hashlib
import io
import json
import re
import struct
import tarfile
from pathlib import Path, PurePosixPath

from native import ROOT


def require(valid, what):
    if not valid:
        raise SystemExit("Invalid SPK: " + what)


def inspect_files(tar, expected):
    files = {}
    seen = set()
    for item in tar:
        name = PurePosixPath(item.name)
        require(not name.is_absolute() and item.name == str(name) and item.name not in seen and
                not any(p.startswith(".") for p in name.parts), item.name)
        seen.add(item.name)
        require(item.uid == item.gid == 0 and not item.mode & 0o7022, item.name)
        if item.isdir():
            continue
        require(item.isfile() and 0 < item.size <= 120 << 20, item.name)
        files[item.name] = item
    require(set(files) == expected, f"unexpected or missing files {set(files) ^ expected}")
    return files


def png(data, size):
    require(data[:8] == b"\x89PNG\r\n\x1a\n" and struct.unpack(">II", data[16:24]) == (size, size), f"icon {size}")


def inspect(path, arch):
    family, cpu, machine = {"amd64": ("x86_64", "x86_64", 62), "arm64": ("armv8", "aarch64", 183)}[arch]
    version = json.loads((ROOT / "web/package.json").read_text())["version"]
    scripts = {"scripts/" + name for name in ("preinst", "postinst", "preupgrade", "postupgrade",
                                              "preuninst", "postuninst", "start-stop-status")}
    wizards = {"WIZARD_UIFILES/install_uifile" + suffix for suffix in ("", "_chs", "_cht", "_krn", "_jpn")}
    notices = {name.replace("/install_", "/uninstall_") for name in wizards}
    icons = {64: "PACKAGE_ICON.PNG", 256: "PACKAGE_ICON_256.PNG"}
    with tarfile.open(path, mode="r:") as outer:
        expected = {"INFO", "package.tgz", "conf/privilege", "conf/resource"} | set(icons.values())
        files = inspect_files(outer, expected | scripts | wizards | notices)
        info = {}
        for line in outer.extractfile("INFO").read().decode().splitlines():
            match = re.fullmatch(r'([A-Za-z_0-9]+)="([^"]*)"', line)
            require(match and match[1] not in info, "INFO syntax")
            info[match[1]] = match[2]
        require(info["package"] == "MewBox" and info["maintainer"] == "JoeWongAudio" and
                re.fullmatch(re.escape(version) + r"-[0-9]+", info["version"]), "version or identity")
        require(info["arch"] == family and info["os_min_ver"] == "7.0-41890", "target")
        require(info["adminport"] == "9090" and info["adminprotocol"] == "http" and
                info["ctl_stop"] == "yes" and info["dsmuidir"] == "ui", "settings")
        require(json.load(outer.extractfile("conf/privilege")) == {"defaults": {"run-as": "package"}}
                and json.load(outer.extractfile("conf/resource")) == {}, "privileges")
        for name in scripts:
            require(files[name].mode == 0o755 and outer.extractfile(name).read(2) == b"#!", name)
        for name in wizards:
            item = json.load(outer.extractfile(name))[0]["items"][0]
            field = item["subitems"][0]
            require(item["type"] == "password" and field["key"] == "wizard_admin_password"
                    and field["validator"]["allowBlank"] is False and "defaultValue" not in field, name)
        for name in notices:
            item = json.load(outer.extractfile(name))[0]["items"][0]
            require(item["type"] == "singleselect" and item["desc"] and
                    item["subitems"][0]["defaultValue"] is True, name)
        require(b"purge_native()" in outer.extractfile("scripts/postuninst").read(), "uninstall cleanup")
        payload = outer.extractfile("package.tgz").read()
        require(hashlib.md5(payload, usedforsecurity=False).hexdigest() == info["checksum"], "payload checksum")
        with tarfile.open(fileobj=io.BytesIO(payload), mode="r:gz") as inner:
            binaries = {"bin/mewbox", "bin/mihomo", "bin/concord.real", f"lib/ld-musl-{cpu}.so.1",
                        "lib/libgcc_s.so.1", "lib/libstdc++.so.6"}
            sizes = (16, 24, 32, 48, 64, 72, 256)
            app = inspect_files(inner, binaries | {"service", "dsm-service", "bin/concord", "ui/config",
                "licenses/COMPONENTS.txt", "licenses/GPL-3.0.txt", "licenses/concord-runtime/LICENSES.txt",
                "licenses/concord-runtime/SOURCES.txt"} | {f"ui/images/icon_{n}.png" for n in sizes})
            for name in binaries:
                header = inner.extractfile(name).read(20)
                require(header[:6] == b"\x7fELF\x02\x01" and int.from_bytes(header[18:20], "little") == machine, name)
            for name in {"service", "dsm-service", "bin/concord"} | binaries:
                if not name.startswith("lib/lib"):
                    require(app[name].mode == 0o755, name)
            entry = json.load(inner.extractfile("ui/config"))[".url"][info["dsmappname"]]
            require(info["dsmapplaunchname"] == info["dsmappname"] and entry["port"] == info["adminport"]
                    and entry["type"] == "url" and entry["url"] == "/" and not entry["allUsers"], "shortcut")
            for size in sizes:
                data = inner.extractfile("ui/" + entry["icon"].format(size)).read()
                png(data, size)
                if size in icons:
                    require(data == outer.extractfile(icons[size]).read(), icons[size])
    print(f"SPK verified: {family}, version {info['version']}, {len(app)} application files")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    parser.add_argument("arch", choices=("amd64", "arm64"))
    args = parser.parse_args()
    inspect(args.package, args.arch)
