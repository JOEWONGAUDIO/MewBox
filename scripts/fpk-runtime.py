#!/usr/bin/env python3
"""Stage Concord and its private Linux musl runtime, without Docker or root."""

import argparse
import hashlib
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile

SCRIPTS = Path(__file__).resolve().parent
ROOT = SCRIPTS.parent
CACHE = ROOT / ".local/fpk-runtime"
ALPINE = "https://dl-cdn.alpinelinux.org/alpine/v3.23/main"
CONCORD = "https://github.com/concord-net/concord"
APORTS = "https://gitlab.alpinelinux.org/alpine/aports/-/tree"
ARCH = {"amd64": "x86_64", "arm64": "aarch64"}

# Original APK, member to read, runtime filename, then per-architecture
# SHA-256 of the original package and of the unmodified ELF payload.
PACKAGES = (
    ("musl-1.2.5-r24.apk", "lib/ld-musl-{cpu}.so.1", "ld-musl-{cpu}.so.1", {
        "amd64": ("d49d703392f1a6d2fe822db1b57e61735063077e1ad846d5f40d79fe507ec727",
                  "01e3b793ecda1146c4853dfa350e0515f2137f380fb9fa2370428f7bf9481148"),
        "arm64": ("d7043c549029c98d438e9bc94213b006e5c88540eb58d1f5b0f0d1d56dbf9c98",
                  "652a04bcb0326733f762eca799887bbc9e070df0a0d6668238769f6dfcdc77c2"),
    }),
    ("libgcc-15.2.0-r2.apk", "usr/lib/libgcc_s.so.1", "libgcc_s.so.1", {
        "amd64": ("4279d14cbf43311312d3a7d43619f4c15ede2e46d5608ba421ed157ded57c700",
                  "0f3c933942935150d3864bcd3b20b7922c8d95a66959fe1da5e2da73ba986e8a"),
        "arm64": ("eaaafda78fde1c904e1741680ddea91649f051e29a343152c8a4327605704b0f",
                  "fd240181fecbb70409aa70ccb76671a96ac22be540e6398fe66d6800a16b2b18"),
    }),
    ("libstdc++-15.2.0-r2.apk", "usr/lib/libstdc++.so.6.0.34", "libstdc++.so.6", {
        "amd64": ("d4be2967a06d78b499f5e136323f4ebe51ad367b381933b3369539499c4f5752",
                  "ae81a1dd9b4fbab42a1014dda6b9ed13834610583781fe562f84e3cf65ea669b"),
        "arm64": ("10d72e25f6fcc0f3d9fdd801c9bdaed81d6e836aa2b65b63f25d2d97f860a7d1",
                  "bafcd4d332533ba4b30d09e8e59fd305818abb633742f68151a1efcdc24be213"),
    }),
)

WRAPPER = """#!/bin/sh
set -eu
unset LD_PRELOAD LD_LIBRARY_PATH
app=$(CDPATH= cd -P "${0%/*}/.." && pwd -P)
case "$app" in *:*) echo "Invalid library path" >&2; exit 1;; esac
exec "$app/lib/ld-musl-@CPU@.so.1" --library-path "$app/lib" "$app/bin/concord.real" "$@"
"""


def verified(data, digest, label):
    if hashlib.sha256(data).hexdigest() != digest:
        raise SystemExit(f"SHA-256 mismatch for {label}")
    return data


def package(cache, cpu, name, digest, url, offline):
    path = cache / f"{cpu}-{name}"
    if path.is_file():
        return verified(path.read_bytes(), digest, path)
    if offline:
        raise SystemExit(f"Missing offline package: {path}")
    cache.mkdir(parents=True, exist_ok=True)
    print(f"Downloading {name} ({cpu})", flush=True)
    with tempfile.TemporaryDirectory(dir=cache) as temp:
        tmp = Path(temp) / name
        subprocess.run(["curl", "-q", "-fsSL", "--proto", "=https", "--proto-redir", "=https",
                        "--retry", "3", "--connect-timeout", "15", "--max-time", "180",
                        "--max-filesize", "2097152", "-o", str(tmp), url], check=True)
        data = verified(tmp.read_bytes(), digest, name)
        tmp.replace(path)
        return data


def payload(data, member, digest):
    # APK v2 archives concatenate gzipped tar streams. Do not install the APK,
    # execute hooks, extract links, or trust package-provided output paths.
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz", ignore_zeros=True) as archive:
        info = archive.getmember(member)
        if not info.isfile() or info.size > 4 << 20:
            raise SystemExit(f"Unexpected package member: {member}")
        return verified(archive.extractfile(info).read(), digest, member)


def stage(args):
    cpu = ARCH[args.arch]
    release = f"concord-v0.1.1.3-{cpu}-unknown-linux-musl"
    checks = [line.split()[0] for line in (SCRIPTS / "checksums.txt").read_text().splitlines()
              if line.split()[1:] == [release]]
    if len(checks) != 1:
        raise SystemExit(f"Missing or ambiguous core checksum for {release}")
    binary = (args.core_dir or ROOT / f"dist/linux-{args.arch}") / "concord"
    files = {
        "bin/concord.real": verified(binary.read_bytes(), checks[0], binary),
        "licenses/concord-runtime/LICENSES.txt": (SCRIPTS / "fpk-runtime.licenses").read_bytes(),
    }
    sources = [
        f"Concord v0.1.1+3 ({cpu}), Alpine Linux 3.23 runtime",
        "",
        "Sources and build recipes",
        f"{CONCORD}/tree/v0.1.1%2B3",
        "https://musl.libc.org/releases/musl-1.2.5.tar.gz",
        f"{APORTS}/fd05fc094264bce4fb76efc6c7f61ba4abfcb609/main/musl",
        "https://ftp.gnu.org/gnu/gcc/gcc-15.2.0/gcc-15.2.0.tar.xz",
        f"{APORTS}/7fa6e7fd3465c5ff89cc33a56d20bf4d59105aaf/main/gcc",
        "",
        "Original downloads (SHA-256)",
        f"{checks[0]}  {CONCORD}/releases/download/v0.1.1%2B3/{release}",
    ]
    for name, member, dest, hashes in PACKAGES:
        url = f"{ALPINE}/{cpu}/{name}"
        apk_hash, elf_hash = hashes[args.arch]
        data = package(args.cache, cpu, name, apk_hash, url, args.offline)
        files["lib/" + dest.format(cpu=cpu)] = payload(data, member.format(cpu=cpu), elf_hash)
        sources.append(f"{apk_hash}  {url}")
    files["bin/concord"] = WRAPPER.replace("@CPU@", cpu).encode()
    sources += ["", "Bundled files relative to app/ (SHA-256)"]
    for name, data in files.items():
        sources.append(f"{hashlib.sha256(data).hexdigest()}  {name}")
    files["licenses/concord-runtime/SOURCES.txt"] = ("\n".join(sources) + "\n").encode()

    # Validate all inputs first. Replace files atomically, leaving other app
    # binaries and licenses untouched.
    args.app.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=args.app) as temp:
        for name, data in files.items():
            dest = args.app / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            if args.app.resolve() not in dest.parent.resolve().parents:
                raise SystemExit(f"Output directory escapes app: {dest.parent}")
            tmp = Path(temp) / dest.name
            tmp.write_bytes(data)
            tmp.chmod(0o755 if name.startswith(("bin/", "lib/ld-musl-")) else 0o644)
            tmp.replace(dest)
    print(f"Concord and musl runtime ready ({args.arch}): {args.app}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("arch", choices=ARCH)
    parser.add_argument("app", type=Path, help="FPK application staging directory")
    parser.add_argument("--core-dir", type=Path, help="existing directory containing concord (default: dist/linux-ARCH)")
    parser.add_argument("--cache", type=Path, default=CACHE, help="directory for pinned APKs")
    parser.add_argument("--offline", action="store_true", help="never download missing packages")
    try:
        stage(parser.parse_args())
    except (OSError, subprocess.CalledProcessError, tarfile.TarError) as exc:
        raise SystemExit(f"Cannot stage Concord: {exc}")
