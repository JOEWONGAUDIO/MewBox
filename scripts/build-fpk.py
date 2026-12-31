#!/usr/bin/env python3
"""Build fnOS packages in a fresh tree, without modifying the Docker UI or binaries."""

import argparse
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile

from native import FNOS as TEMPLATE, LOCAL, OUT, ROOT, bundle_script, prepare, run, stage_native, ui_test, write_sums

PLATFORMS = {"amd64": "x86", "arm64": "arm"}


def build(work, src, arch, tool, signed):
    platform = PLATFORMS[arch]
    project = work / arch
    project.mkdir()
    manifest = (TEMPLATE / "manifest.in").read_text().replace("@PLATFORM@", platform)
    version = json.loads((ROOT / "web/package.json").read_text())["version"]
    if "version=" + version not in manifest.splitlines():
        raise SystemExit("Version mismatch between UI and FPK")
    (project / "manifest").write_text(manifest)
    # Copy only reviewed package inputs. Never include developer files or keys.
    inputs = ["cmd/main", "config/privilege", "config/resource", "wizard/install",
              "wizard/config", "wizard/uninstall", "app/ui/config"]
    inputs += [f"cmd/{name}_{step}" for name in ("install", "upgrade", "uninstall", "config")
               for step in ("init", "callback")]
    for name in inputs:
        target = project / name
        target.parent.mkdir(parents=True, exist_ok=True)
        if name == "cmd/uninstall_callback":
            bundle_script(TEMPLATE / name, target)
        else:
            shutil.copy2(TEMPLATE / name, target)
    app = project / "app"
    icons = app / "ui/images"
    icons.mkdir(exist_ok=True)
    for size, name in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
        shutil.copy2(TEMPLATE / name, project / name)
        shutil.copy2(TEMPLATE / name, icons / f"icon_{size}.png")
    for script in (project / "cmd").iterdir():
        run("bash", "-n", script)
        script.chmod(0o755)
    stage_native(work, src, arch, app)
    for entry in project.rglob("*"):
        if entry.is_symlink() or entry.name.startswith("."):
            raise SystemExit(f"Unexpected packaging input: {entry}")
    run(tool, "build", *([] if signed else ["--nosign"]), cwd=project)
    suffix = "" if signed else "-debug"
    destination = OUT / f"MewBox-{version}-{arch}{suffix}.fpk"
    artifact = project / "mewbox.fpk"
    run(sys.executable, "scripts/check-fpk.py", artifact, arch, *(["--signed"] if signed else []))
    artifact.replace(destination)
    return destination


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ui-test", action="store_true", help="exercise local native UI instead of packaging")
    parser.add_argument("--signed", action="store_true", help="use a developer certificate imported into fnpack")
    args = parser.parse_args()
    os.chdir(ROOT)
    if TEMPLATE.is_symlink() or any(p.is_symlink() for p in TEMPLATE.rglob("*")):
        raise SystemExit("The FPK template must not contain symbolic links")
    tool = os.getenv("FNPACK_BIN") or shutil.which("fnpack") or LOCAL / "fpk/bin/fnpack"
    tool = Path(tool).resolve()
    if not args.ui_test and not tool.is_file():
        raise SystemExit("Set FNPACK_BIN to the official fnpack executable")
    LOCAL.mkdir(exist_ok=True)
    OUT.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=LOCAL, prefix="fnos-") as directory:
        work = Path(directory)
        src = prepare(work, "fnos")
        if args.ui_test:
            return ui_test(src, "fnos")
        results = [build(work, src, arch, tool, args.signed) for arch in PLATFORMS]
        write_sums(results, "SHA256SUMS-fpk-signed" if args.signed else "SHA256SUMS-fpk")


if __name__ == "__main__":
    main()
