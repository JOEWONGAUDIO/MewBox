#!/usr/bin/env python3
"""Run the Docker cleanup path against a fake CLI and disposable data only."""

import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("uninstall", Path(__file__).with_name("uninstall-docker.py"))
script = importlib.util.module_from_spec(spec)
spec.loader.exec_module(script)
ADMIN = {"Salt": "sample-salt-for-testing", "Digest": "A" * 43 + "="}
UPDATES = dict(frequency="weekly", ignored="0.1.4", latest="0.1.4", checkedAt=1000, attemptedAt=1000)


class Uninstall(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory()
        self.addCleanup(workspace.cleanup)
        self.addCleanup(os.chdir, Path.cwd())
        os.chdir(workspace.name)
        self.data = Path.cwd() / "data"
        self.data.mkdir()
        self.attached, self.stopped = True, False
        self.mount, self.other = self.data, []
        for replacement in (patch.dict(os.environ, {}, clear=True), patch.object(script, "docker", self.docker)):
            replacement.start()
            self.addCleanup(replacement.stop)

    def docker(self, *args):
        if args[:2] == ("context", "inspect"):
            return "unix:///var/run/docker.sock"
        if args[:2] == ("compose", "config"):
            mount = dict(target="/data", type="bind", source=str(self.data))
            return json.dumps(dict(services=dict(mewbox=dict(image="mewbox:local", volumes=[mount]))))
        if args[:2] == ("compose", "ps"):
            return "fixture" if self.attached else ""
        if args == ("container", "inspect", "fixture"):
            labels = {"com.docker.compose.service": "mewbox", "com.docker.compose.project.working_dir": str(Path.cwd())}
            mount = dict(Type="bind", Source=str(self.mount), Destination="/data")
            return json.dumps([dict(Config=dict(Image="mewbox:local", Labels=labels), Mounts=[mount])])
        if args == ("compose", "down"):
            self.stopped = True
            return ""
        if args[:2] == ("container", "ls"):
            return "other" if self.other else ""
        if args[:2] == ("container", "inspect") and args[-1] == "other":
            return json.dumps(self.other)
        self.fail(args)

    def test_uninstall(self):
        for name, value in {"admin.json": ADMIN,
                            "config.json": dict(Engine="mihomo", Profiles=[], Active=0, Mode="rule", Rules=[]),
                            "updates.json": UPDATES, ".pending-456": UPDATES,
                            "consent.json": {"version": 1}, ".pending-123": {"version": 1}}.items():
            (self.data / name).write_text(json.dumps(value))
        (self.data / "proxy-password.txt").write_text("old-fixture-password")
        (self.data / "personal").mkdir()
        (self.data / "personal/config.json").write_text("{}")
        (self.data / "my-notes").write_text("keep")
        script.uninstall()
        self.assertTrue(self.stopped)
        self.assertEqual(set(os.listdir(self.data)), {"my-notes", "personal"})
        self.assertTrue((self.data / "personal/config.json").exists())

    def test_update_records(self):
        self.attached = False
        updates = self.data / "updates.json"
        updates.write_text(json.dumps(UPDATES))
        # A cache alone should not identify an unrelated directory as MewBox.
        self.assertRaises(SystemExit, script.uninstall)
        admin = self.data / "admin.json"
        admin.write_text(json.dumps(ADMIN))
        for invalid in (dict(extra=True), dict(frequency="hourly"), dict(checkedAt=True), dict(attemptedAt=0),
                        dict(ignored="0.01.4"), dict(latest="not-a-version")):
            with self.subTest(invalid=invalid):
                updates.write_text(json.dumps(dict(UPDATES, **invalid)))
                self.assertRaises(SystemExit, script.uninstall)
                self.assertTrue(admin.exists() and updates.exists())
        updates.write_text(json.dumps(UPDATES))
        pending = self.data / ".pending-123"
        pending.write_text('{"other":"app"}')
        self.assertRaises(SystemExit, script.uninstall)
        self.assertTrue(admin.exists() and updates.exists() and pending.exists())
        pending.unlink()
        backup = self.data / "updates.json.backup"
        backup.write_text("keep")
        updates.write_text(json.dumps(dict(frequency="never", ignored="", latest="", checkedAt=0, attemptedAt=0)))
        script.uninstall()
        self.assertEqual(os.listdir(self.data), [backup.name])

    def test_unsafe(self):
        password = self.data / "admin-password.txt"
        password.write_text("legacy-fixture-password")
        config = self.data / "config.json"
        config.symlink_to(password)
        self.assertRaises(SystemExit, script.uninstall)
        config.unlink()
        config.write_text('{"other":"app"}')
        self.assertRaises(SystemExit, script.uninstall)
        config.unlink()
        self.mount = self.data.parent
        self.assertRaises(SystemExit, script.uninstall)
        self.assertFalse(self.stopped)
        self.mount = self.data
        self.other = [dict(Source=str(self.data))]
        self.assertRaises(SystemExit, script.uninstall)
        self.assertTrue(password.exists())

    def test_after_down(self):
        self.attached = False
        self.assertRaises(SystemExit, script.uninstall)
        self.data = Path.cwd() / "custom data"
        self.data.mkdir()
        admin = self.data / "admin.json"
        admin.write_text(json.dumps(ADMIN))
        self.assertRaises(SystemExit, script.uninstall)
        os.environ["DATA_PATH"] = str(self.data)
        script.uninstall()
        self.assertFalse(self.stopped or admin.exists())


if __name__ == "__main__":
    unittest.main()
