"""Offline verification of the Linux update logic. No system services used."""
import hashlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "deploy"))
import update


class Updates(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        paths = patch.multiple(update, STATE=root / "state", BIN=root / "bin", BACKUP=root / "old")
        paths.start()
        self.addCleanup(paths.stop)
        update.BIN.write_bytes(b"previous")

    def check(self, platform=update.PLATFORM, corrupt=False):
        sha = "a" * 40
        run = dict(id=7, head_sha=sha, event="push", head_branch="main", conclusion="success",
                   head_repository={"full_name": update.REPO})
        stream = io.BytesIO()
        with ZipFile(stream, "w") as archive:
            archive.writestr("platform.sha256", platform)
            archive.writestr("adminport-linux-amd64", b"test")
            archive.writestr("SHA256SUMS", hashlib.sha256(b"test").hexdigest() + "  adminport-linux-amd64")
        raw = stream.getvalue()
        item = dict(name="adminport-linux-amd64", expired=False,
                    digest="sha256:" + hashlib.sha256(raw).hexdigest())
        with patch.object(update, "fetch", side_effect=[
            json.dumps(dict(workflow_runs=[run])), json.dumps(dict(artifacts=[item])),
            raw + b"x" if corrupt else raw, json.dumps(dict(object=dict(sha=sha)))
        ]):
            return update.candidate()

    def test_candidate(self):
        self.assertEqual(self.check(), ("a" * 40, b"test"))
        with self.assertRaisesRegex(ValueError, "archive"):
            self.check(corrupt=True)
        with self.assertRaisesRegex(ValueError, "reviewed upgrade"):
            self.check(platform="new platform")

    @unittest.skipUnless(sys.platform == "linux", "Linux file replacement")
    def test_rollback(self):
        with patch.object(update, "restart", side_effect=[RuntimeError("failed"), None]) as restart:
            with self.assertRaisesRegex(RuntimeError, "failed"):
                update.install(b"bad")
            self.assertEqual(restart.call_count, 2)
            self.assertEqual(update.BIN.read_bytes(), b"previous")
        with patch.object(update, "restart") as restart:
            update.install(b"good")
            update.install(b"good")
            restart.assert_called_once()
            self.assertEqual(update.BACKUP.read_bytes(), b"previous")


if __name__ == "__main__":
    unittest.main()
