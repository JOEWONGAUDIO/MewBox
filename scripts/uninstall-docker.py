#!/usr/bin/env python3
"""Remove the local MewBox Compose deployment and erase only its own data files."""

import argparse
import json
import os
from pathlib import Path
import re
import stat
import subprocess


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


def bind(mounts, target, source, kind):
    data = [m for m in mounts if m[target] == "/data"]
    require(len(data) == 1 and data[0][kind] == "bind", "Expected a single /data bind mount.")
    return Path(data[0][source])


def deployment():
    endpoint = docker("context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
    require(endpoint.startswith("unix:///") and os.getenv("DOCKER_HOST", endpoint).startswith("unix:///"),
            "Run this on the Docker host using a local Unix socket.")
    config = json.loads(docker("compose", "config", "--format", "json"))
    services = config["services"]
    require(set(services) == {"mewbox"} and services["mewbox"]["image"].startswith("mewbox:"),
            "Run this from the standalone MewBox Compose project.")
    path = bind(services["mewbox"]["volumes"], "target", "source", "type")
    require(path.is_absolute() and path.resolve() == path and path != Path.home()
            and path != Path.cwd() and path not in Path.cwd().parents,
            "Expected a dedicated directory without symbolic links.")
    ids = docker("compose", "ps", "--all", "--quiet").splitlines()
    require(len(ids) <= 1, "Unexpected containers in this Compose project.")
    if ids:
        info = json.loads(docker("container", "inspect", ids[0]))[0]
        labels = info["Config"]["Labels"]
        require(labels.get("com.docker.compose.service") == "mewbox"
                and labels.get("com.docker.compose.project.working_dir") == str(Path.cwd())
                and info["Config"]["Image"].startswith("mewbox:")
                and bind(info["Mounts"], "Destination", "Source", "Type") == path,
                "Project or mount mismatch. Use the original project directory and DATA_PATH.")
    elif path != Path.cwd() / "data":
        require(os.environ.get("DATA_PATH") and Path(os.environ["DATA_PATH"]).absolute() == path,
                "No container found. Explicitly set DATA_PATH to the original directory.")
    return path, bool(ids)


def update_record(doc):
    # Match the private release cache, including its canonical version strings.
    version = r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}"
    return (set(doc) == {"frequency", "ignored", "latest", "checkedAt", "attemptedAt"}
            and doc["frequency"] in ("daily", "weekly", "monthly", "never")
            and type(doc["checkedAt"]) is int and type(doc["attemptedAt"]) is int
            and 0 <= doc["checkedAt"] <= doc["attemptedAt"]
            and all(isinstance(v, str) and len(v) <= 64 and (not v or re.fullmatch(version, v))
                    for v in (doc["ignored"], doc["latest"])))


def inventory(fd, attached):
    # Older releases use text passwords. Never treat a generic filename as
    # evidence of a MewBox installation after the container has been removed.
    files = []
    recognized = False
    for name in os.listdir(fd):
        temporary = re.fullmatch(r"\.(?:init-admin|pending)-[0-9]+", name)
        if not temporary and name not in {"admin.json", "config.json", "consent.json", "updates.json",
                                           "verification.json", "admin-password.txt", "proxy-password.txt"}:
            continue
        meta = os.stat(name, dir_fd=fd, follow_symlinks=False)
        require(stat.S_ISREG(meta.st_mode) and meta.st_nlink == 1, "Unexpected link or special file.")
        with os.fdopen(os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fd), "rb") as stream:
            require(os.path.samestat(meta, os.fstat(stream.fileno())), "Data changed. No files removed.")
            if name.endswith(".txt"):
                value = stream.read(131).rstrip(b"\r\n")
                require(8 <= len(value) <= 128 and b"\n" not in value and b"\r" not in value,
                        "Unrecognized credential file. No files removed.")
                files.append(name)
                continue
            doc = json.load(stream)
            require(isinstance(doc, dict), "Unrecognized data. No files removed.")
            known = {
                "admin.json": {"Salt", "Digest"} <= doc.keys() <= {"Salt", "Digest", "Username"}
                              and isinstance(doc["Salt"], str) and len(doc["Salt"]) >= 16
                              and isinstance(doc["Digest"], str) and len(doc["Digest"]) == 44,
                "config.json": doc.get("Engine") in ("mihomo", "concord")
                               and {"Profiles", "Active", "Mode", "Rules"} <= doc.keys(),
                "consent.json": doc == {"version": 1},
                "updates.json": update_record(doc),
                "verification.json": set(doc) == {"origin", "started", "platform", "steps", "passed"},
            }
            require(any(known.values()) if temporary else known[name], "Unrecognized data. No files removed.")
            recognized |= name in ("admin.json", "config.json", "verification.json")
        files.append(name)
    require(recognized or attached, "No container or identifiable MewBox data. Nothing removed.")
    return files


def uninstall():
    path, attached = deployment()
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        inventory(fd, attached)
        if attached:
            docker("compose", "down")
        require(os.path.samestat(os.fstat(fd), path.lstat()), "Mount changed. Data retained.")
        # A second instance must not lose its data after this one stops.
        active = docker("container", "ls", "--all", "--quiet").splitlines()
        if active:
            mounts = docker("container", "inspect", "--format", "{{json .Mounts}}", *active)
            require(not any(m.get("Source") == str(path) for row in mounts.splitlines() for m in (json.loads(row) or [])),
                    "Another container uses this directory. Data retained.")
        files = inventory(fd, attached)
        for name in files:
            os.unlink(name, dir_fd=fd)
        print(f"MewBox removed. Deleted {len(files)} application files from {path}.")
        if os.listdir(fd):
            print("Other files were left in place.")
    finally:
        os.close(fd)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--purge", action="store_true", required=True,
                        help="permanently delete MewBox settings, subscriptions and credentials")
    parser.parse_args()
    try:
        uninstall()
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as error:
        raise SystemExit(f"Uninstall incomplete ({type(error).__name__}). Check Docker, paths and permissions.")
