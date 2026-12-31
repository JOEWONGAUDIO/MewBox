#!/usr/bin/env python3
"""Inspect project FPKs without installing them. This is not a signature verifier."""

import argparse
import io
import json
from pathlib import Path, PurePosixPath
import struct
import tarfile


def require(ok, what):
    if not ok:
        raise SystemExit("Invalid FPK: " + what)


def files(archive):
    entries = {}
    for item in archive:
        path = PurePosixPath(item.name)
        require(not path.is_absolute() and not any(p.startswith(".") for p in path.parts), item.name)
        require(item.isfile() or item.isdir(), item.name)
        if item.isfile():
            require(item.name not in entries and item.size < 120 << 20, item.name)
            entries[item.name] = item
    return entries


def read(archive, entry):
    return archive.extractfile(entry).read()


def inspect(path, arch, signed):
    package_json = Path(__file__).resolve().parent.parent / "web/package.json"
    version = json.loads(package_json.read_text())["version"]
    platform, machine, cpu = {"amd64": ("x86", 62, "x86_64"), "arm64": ("arm", 183, "aarch64")}[arch]
    with tarfile.open(path) as outer:
        meta = files(outer)
        manifest = dict(line.split("=", 1) for line in read(outer, meta["manifest"]).decode().splitlines()
                        if "=" in line)
        info = {k.strip(): v.strip() for k, v in manifest.items()}
        require(info["appname"] == "mewbox" and info["platform"] == platform, "target")
        require(info["display_name"] == "MewBox" and info["version"] == version, "product or version")
        require(info["maintainer"] == "JoeWongAudio", "developer name")
        require(info["desktop_applaunchname"] == "mewbox.Application", "desktop app identifier")
        require(info.get("install_dep_apps", "") == "" and info["service_port"] ==
                "${wizard_web_port},${wizard_proxy_port}", "dependencies or ports")
        require(("META-INF/signature.json" in meta) == signed, "signature presence")
        privilege = json.loads(read(outer, meta["config/privilege"]))
        require(privilege["defaults"]["run-as"] == "package" and
                privilege["username"] == privilege["groupname"] == info["appname"], "user")
        require(json.loads(read(outer, meta["config/resource"])) == {}, "resources")
        for script in ["main"] + [f"{action}_{step}" for action in ("install","config","upgrade","uninstall")
                                  for step in ("init","callback")]:
            require(meta["cmd/" + script].mode & 0o111, script)
        notice = json.loads(read(outer, meta["wizard/uninstall"]))[0]["items"][0]
        require(notice["type"] == "tips" and notice["helpText"], "uninstall notice")
        require(b"purge_native()" in read(outer, meta["cmd/uninstall_callback"]), "uninstall cleanup")
        for name in ("install", "config"):
            items = json.loads(read(outer, meta["wizard/" + name]))[0]["items"]
            fields = {item["field"]: item for item in items if "field" in item}
            for kind, port in (("web", "9090"), ("proxy", "7890")):
                field = fields.get(f"wizard_{kind}_port", {})
                require(field.get("initValue") == port, f"{name} default {kind} port")
            require((fields.get("wizard_admin_password", {}).get("type") == "password") ==
                    (name == "install"), "initial credentials")
        with tarfile.open(fileobj=io.BytesIO(read(outer, meta["app.tgz"])), mode="r:gz") as inner:
            app = files(inner)
            entry = json.loads(read(inner, app["ui/config"]))[".url"][info["desktop_applaunchname"]]
            require(entry["title"] == info["display_name"] and
                    entry["port"] == "${wizard_web_port}" and not entry["allUsers"] and
                    entry["type"] == "url" and entry["url"] == "/", "desktop entry")
            for size, icon in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
                data = read(outer, meta[icon])
                require(data[:8] == b"\x89PNG\r\n\x1a\n" and struct.unpack(">II", data[16:24]) ==
                        (size, size) and data == read(inner, app[f"ui/images/icon_{size}.png"]), icon)
            for name in ("service", "bin/concord"):
                require(app[name].mode & 0o111, name)
            for name in ("bin/mewbox", "bin/mihomo", "bin/concord.real", f"lib/ld-musl-{cpu}.so.1",
                         "lib/libgcc_s.so.1", "lib/libstdc++.so.6"):
                header = inner.extractfile(app[name]).read(20)
                require(header[:6] == b"\x7fELF\x02\x01" and int.from_bytes(header[18:20], "little") == machine,
                        name)
                if ".so" not in name or "ld-musl" in name:
                    require(app[name].mode & 0o111, name)
            require(not any(n.startswith("docker/") or n.endswith(("admin.json", "password.txt", ".key"))
                            for n in app), "unexpected payload")
    print(f"FPK verified: {arch}, version {info['version']}, {len(app)} application files")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    parser.add_argument("arch", choices=("amd64", "arm64"))
    parser.add_argument("--signed", action="store_true")
    opts = parser.parse_args()
    inspect(opts.package, opts.arch, opts.signed)
