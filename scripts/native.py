"""Shared native builds for fnOS and Synology DSM. Stage only reviewed files."""

import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
FNOS = ROOT / "packaging/fnos"
LOCAL = ROOT / ".local"
OUT = ROOT / "dist"
ignore = shutil.ignore_patterns(".DS_Store", "._*", "__pycache__", "*.test", "*.tmp")


def run(*args, cwd=ROOT, **settings):
    subprocess.run(args, cwd=cwd, check=True, env={**os.environ, **settings})


def bundle_script(source, dest):
    # Uninstall callbacks outlive the package target. Embed the same cleanup
    # functions in them and the installer without runtime file dependencies.
    include = 'source "$(dirname "$0")/../../native/cleanup.sh"'
    helper = ROOT / "packaging/native/cleanup.sh"
    body = source.read_text()
    if helper.is_symlink() or body.count(include) != 1:
        raise SystemExit(f"Invalid native cleanup include in {source}")
    dest.write_text(body.replace(include, helper.read_text()))
    run("bash", "-n", dest)
    dest.chmod(0o755)


def prepare(work, target):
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
    (src / "web").mkdir()
    for item in ("package.json", "version.go"):
        shutil.copy2(web / item, src / "web")
    run("pnpm", "install", "--frozen-lockfile", cwd=web)
    run("pnpm", "run", "build", "--outDir", cmd / "ui", "--emptyOutDir", cwd=web, VITE_TARGET=target)
    html = (cmd / "ui/index.html").read_text()
    if "<title>MewBox</title>" not in html or "安装向导" not in html or "admin-password.txt" in html:
        raise SystemExit("Incorrect native UI")
    return src


def ui_test(src, target):
    run("go", "build", "-o", LOCAL / "ui-test-bin", "./cmd/mewbox", cwd=src)
    platform = subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True).splitlines()
    cores = LOCAL / "cores" / "-".join(platform)
    if not all((cores / name).is_file() for name in ("mihomo", "concord")):
        run("sh", "scripts/fetch-cores.sh")
    run("pnpm", "run", "test", cwd=ROOT / "web", CORE_DIR=str(cores), VITE_TARGET=target, FPK_NATIVE="1")


def stage_native(work, src, arch, app):
    # Both NAS platforms use the same service and private core runtime.
    for name in ("licenses/COMPONENTS.txt", "licenses/GPL-3.0.txt"):
        dest = app / name
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(FNOS / "app" / name, dest)
    bundle_script(FNOS / "app/service", app / "service")
    cores = work / ("cores-" + arch)
    run("sh", "scripts/fetch-cores.sh", "linux-" + arch, cores)
    run(sys.executable, "scripts/fpk-runtime.py", arch, app, "--core-dir", cores)
    shutil.copy2(cores / "mihomo", app / "bin/mihomo")
    run("go", "build", "-trimpath", "-ldflags=-s -w", "-o", app / "bin/mewbox",
        "./cmd/mewbox", cwd=src, CGO_ENABLED="0", GOOS="linux", GOARCH=arch)


def write_sums(paths, filename):
    sums = "".join(f"{hashlib.sha256(item.read_bytes()).hexdigest()}  {item.name}\n" for item in paths)
    (OUT / filename).write_text(sums)
    print(sums, end="")
