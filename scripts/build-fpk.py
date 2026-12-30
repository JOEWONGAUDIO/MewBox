#!/usr/bin/env python3
"""Build fnOS packages in a fresh tree, without modifying the Docker UI or binaries."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent.parent
TEMPLATE = ROOT / "packaging/fnos"
LOCAL = ROOT / ".local"
OUT = ROOT / "dist"
PLATFORMS = {"amd64": "x86", "arm64": "arm"}
ignore = shutil.ignore_patterns(".DS_Store", "._*", "__pycache__", "*.test", "*.tmp")


def run(*args, cwd=ROOT, **settings):
    subprocess.run(args, cwd=cwd, check=True, env={**os.environ, **settings})


def prepare(work):
    if (LOCAL / "toolchain/go/bin/go").is_file():
        os.environ.setdefault("GOCACHE", str(LOCAL / "cache/gobuild"))
        os.environ.setdefault("GOPATH", str(LOCAL / "cache/gopath"))
    paths = [str(LOCAL / "toolchain" / name / "bin") for name in ("go", "node")]
    os.environ["PATH"] = os.pathsep.join(paths + [os.environ["PATH"]])
    os.environ["COPYFILE_DISABLE"] = "1"
    if not os.getenv("CORE_ASSET_DIR") and (LOCAL / "downloads/assets").is_dir():
        os.environ["CORE_ASSET_DIR"] = str(LOCAL / "downloads/assets")
    src = work / "src"
    shutil.copytree(ROOT / "internal", src / "internal", ignore=ignore)
    cmd = src / "cmd/mewbox"
    shutil.copytree(ROOT / "cmd/mewbox", cmd, ignore=shutil.ignore_patterns("ui", ".*"))
    for item in ("go.mod", "go.sum"):
        shutil.copy2(ROOT / item, src)
    web = ROOT / "web"
    run("pnpm", "install", "--frozen-lockfile", cwd=web)
    run("pnpm", "run", "build", "--outDir", cmd / "ui", "--emptyOutDir", cwd=web, VITE_TARGET="fnos")
    html = (cmd / "ui/index.html").read_text()
    if "<title>MewBox</title>" not in html or "安装向导" not in html or "admin-password.txt" in html:
        raise SystemExit("Incorrect native UI")
    return src


def ui_test(src):
    target = LOCAL / "ui-test-bin"
    run("go", "build", "-o", target, "./cmd/mewbox", cwd=src)
    platform = subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True).splitlines()
    cores = LOCAL / "cores" / "-".join(platform)
    if not all((cores / name).is_file() for name in ("mihomo", "concord")):
        run("sh", "scripts/fetch-cores.sh")
    run("pnpm", "run", "test", cwd=ROOT / "web", CORE_DIR=str(cores), VITE_TARGET="fnos", FPK_NATIVE="1")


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
              "wizard/config", "app/ui/config", "app/service", "app/licenses/COMPONENTS.txt",
              "app/licenses/GPL-3.0.txt"]
    inputs += [f"cmd/{name}_{step}" for name in ("install", "upgrade", "uninstall", "config")
               for step in ("init", "callback")]
    for name in inputs:
        target = project / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(TEMPLATE / name, target)
    app = project / "app"
    icons = app / "ui/images"
    icons.mkdir(exist_ok=True)
    for size, name in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
        shutil.copy2(TEMPLATE / name, project / name)
        shutil.copy2(TEMPLATE / name, icons / f"icon_{size}.png")
    for script in [*(project / "cmd").iterdir(), app / "service"]:
        run("bash", "-n", script)
        script.chmod(0o755)
    cores = work / ("cores-" + arch)
    run("sh", "scripts/fetch-cores.sh", "linux-" + arch, cores)
    run(sys.executable, "scripts/fpk-runtime.py", arch, app, "--core-dir", cores)
    shutil.copy2(cores / "mihomo", app / "bin/mihomo")
    run("go", "build", "-trimpath", "-ldflags=-s -w", "-o", app / "bin/mewbox",
        "./cmd/mewbox", cwd=src, CGO_ENABLED="0", GOOS="linux", GOARCH=arch)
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
        src = prepare(work)
        if args.ui_test:
            return ui_test(src)
        results = [build(work, src, arch, tool, args.signed) for arch in PLATFORMS]
        sums = "".join(f"{hashlib.sha256(item.read_bytes()).hexdigest()}  {item.name}\n" for item in results)
        (OUT / ("SHA256SUMS-fpk-signed" if args.signed else "SHA256SUMS-fpk")).write_text(sums)
        print(sums, end="")


if __name__ == "__main__":
    main()
