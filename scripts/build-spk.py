#!/usr/bin/env python3
"""Build native DSM packages for Package Center, without a running NAS."""

import argparse
import gzip
import hashlib
import json
import shutil
import sys
import tarfile
import tempfile
from pathlib import Path

from native import FNOS, LOCAL, OUT, ROOT, bundle_script, prepare, run, stage_native, ui_test, write_sums

DSM = ROOT / "packaging/synology"
ARCH = {"amd64": "x86_64", "arm64": "armv8"}
# DSM compares package build numbers during upgrades.
BUILD = "0001"


def archive(folder, stream):
    # Stable owner and timestamps, including on macOS. Never bundle xattrs.
    with tarfile.open(fileobj=stream, mode="w", format=tarfile.USTAR_FORMAT) as tar:
        for path in sorted(folder.rglob("*")):
            if path.is_symlink() or path.name.startswith(".") or not (path.is_dir() or path.is_file()):
                raise SystemExit(f"Unexpected SPK entry: {path.name}")
            meta = tar.gettarinfo(str(path), str(path.relative_to(folder)))
            meta.uid = meta.gid = meta.mtime = 0
            meta.uname = meta.gname = "root"
            meta.mode = 0o755 if path.is_dir() or meta.mode & 0o111 else 0o644
            if path.is_dir():
                tar.addfile(meta)
            else:
                with path.open("rb") as data:
                    tar.addfile(meta, data)


def wizard(folder):
    folder.mkdir()
    for lang, strings in json.loads((DSM / "wizard.json").read_text()).items():
        title, text, label = strings["install"]
        field = {"key": "wizard_admin_password", "desc": label,
                 "validator": {"allowBlank": False, "minLength": 12, "maxLength": 128}}
        steps = [{"step_title": title, "items": [{"type": "password", "desc": text, "subitems": [field]}]}]
        suffix = "" if lang == "enu" else "_" + lang
        (folder / ("install_uifile" + suffix)).write_text(json.dumps(steps, ensure_ascii=False, indent=2) + "\n")
        title, text, label = strings["uninstall"]
        notice = {"key": "wizard_remove_data", "desc": label, "defaultValue": True}
        steps = [{"step_title": title, "items": [{"type": "singleselect", "desc": text, "subitems": [notice]}]}]
        (folder / ("uninstall_uifile" + suffix)).write_text(json.dumps(steps, ensure_ascii=False, indent=2) + "\n")


def package(work, src, arch, version):
    app, outer = work / f"app-{arch}", work / f"spk-{arch}"
    (outer / "scripts").mkdir(parents=True)
    (outer / "conf").mkdir()
    for name in ("privilege", "resource"):
        shutil.copyfile(DSM / "conf" / name, outer / "conf" / name)
    for name in ("preinst", "postinst", "start-stop-status", "preupgrade", "postupgrade", "preuninst", "postuninst"):
        source = name if name in ("preinst", "postinst", "postuninst", "start-stop-status") else "noop"
        script = outer / "scripts" / name
        if name == "postuninst":
            bundle_script(DSM / "scripts" / source, script)
            continue
        shutil.copyfile(DSM / "scripts" / source, script)
        run("bash", "-n", script)
        script.chmod(0o755)
    wizard(outer / "WIZARD_UIFILES")
    stage_native(work, src, arch, app)
    shutil.copyfile(DSM / "dsm-service", app / "dsm-service")
    run("bash", "-n", app / "dsm-service")
    (app / "dsm-service").chmod(0o755)
    icons = app / "ui/images"
    icons.mkdir(parents=True)
    shutil.copyfile(DSM / "ui/config", app / "ui/config")
    for size, filename in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
        shutil.copyfile(FNOS / filename, outer / ("PACKAGE_" + filename))
        shutil.copyfile(FNOS / filename, icons / f"icon_{size}.png")
    for size in (16, 24, 32, 48, 72):
        name = f"icon_{size}.png"
        shutil.copyfile(DSM / "ui/images" / name, icons / name)

    payload = outer / "package.tgz"
    with payload.open("wb") as out, gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0, compresslevel=6) as gz:
        archive(app, gz)
    # The legacy INFO field is defined by DSM. Ship SHA-256 for the entire SPK.
    checksum = hashlib.md5(payload.read_bytes(), usedforsecurity=False).hexdigest()
    info = (DSM / "INFO.in").read_text().replace("@VERSION@", version).replace("@ARCH@", ARCH[arch])
    (outer / "INFO").write_text(info.replace("@CHECKSUM@", checksum))
    result = work / f"MewBox-{version}-{ARCH[arch]}.spk"
    with result.open("wb") as out:
        archive(outer, out)
    run(sys.executable, "scripts/check-spk.py", result, arch)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ui-test", action="store_true", help="test the DSM dashboard instead of packaging")
    args = parser.parse_args()
    for tree in (DSM, FNOS):
        if tree.is_symlink() or any(p.is_symlink() for p in tree.rglob("*")):
            raise SystemExit(f"No symlinks allowed in {tree}")
    LOCAL.mkdir(exist_ok=True)
    OUT.mkdir(exist_ok=True)
    version = json.loads((ROOT / "web/package.json").read_text())["version"] + "-" + BUILD
    with tempfile.TemporaryDirectory(dir=LOCAL, prefix="dsm-") as tmp:
        work = Path(tmp)
        src = prepare(work, "synology")
        if args.ui_test:
            ui_test(src, "synology")
            return
        packages = [package(work, src, arch, version) for arch in ARCH]
        write_sums([p.replace(OUT / p.name) for p in packages], "SHA256SUMS-spk")


if __name__ == "__main__":
    main()
