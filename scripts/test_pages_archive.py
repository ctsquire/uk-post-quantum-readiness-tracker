import io
import json
import os
import subprocess
import tarfile
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path
from unittest.mock import patch

from scripts import pages_archive as archive


class PublicationHistory(unittest.TestCase):
    def test_archive_and_recovery(self):
        with tempfile.TemporaryDirectory() as directory:
            self.root = Path(directory)
            previous = Path.cwd()
            os.chdir(directory)
            try:
                archive.git("init", "--bare", "remote")
                archive.git("init", "writer")
                os.chdir("writer")
                archive.git("remote", "add", "origin", str(self.root / "remote"))
                self.exercise_history()
            finally:
                os.chdir(previous)

    def writer(self):
        with tempfile.NamedTemporaryFile(dir=self.root, delete=False) as name:
            path = Path(name.name)
        path.unlink()
        return archive.Archive(path)

    def snapshot(self):
        # Read only the public branch, in a fresh directory on every lookup.
        dest = Path(tempfile.mkdtemp(dir=self.root))
        data = subprocess.check_output(["git", "--git-dir", str(self.root / "remote"),
                                        "archive", archive.REF])
        with tarfile.open(fileobj=io.BytesIO(data)) as tar:
            tar.extractall(dest, filter="data")
        return dest

    def exercise_history(self):
        for run, number, minute, level, success in [
                (10, 1, 10, 3, True), (11, 1, 20, 2, False), (11, 2, 30, 2, True)]:
            key = archive.attempt(run, number)
            start = datetime(2026, 12, 6, 14, minute, tzinfo=timezone.utc)
            page = f"<tr><td>scan-1</td><td>at least {level}: control evidence</td></tr>".encode()
            with tarfile.open("artifact.tar", "w") as tar:
                for filename, content in [("org/test.html", page), ("style.css", b"body{}"),
                                          ("data/runs/scan-1.json", b"{}")]:
                    info = tarfile.TarInfo(filename)
                    info.size = len(content)
                    tar.addfile(info, io.BytesIO(content))
            with patch.object(archive, "datetime") as clock:
                clock.now.return_value = start
                archive.prepare(self.writer(), key, Path("artifact.tar"), {
                    "run": run, "attempt": number, "release": f"v{level}.0.0",
                    "register": "c" * 40, "raw": "a" * 40, "code": str(level) * 40,
                    "workflow_sha": "b" * 40})
            when = start.replace(second=30).isoformat()
            log = f"https://example.test/runs/{run}/job/{minute}"
            job = dict(id=minute, html_url=log, completed_at=when,
                       conclusion="success" if success else "failure",
                       steps=[dict(name=archive.DEPLOY_STEP, started_at=start.isoformat(), completed_at=when,
                                   conclusion="success" if success else "failure")])
            replies = [[{"jobs": [job]}], [[dict(id=100 + minute, created_at=start.isoformat())]],
                       [[dict(log_url=log, created_at=start.replace(second=33).isoformat(), state="success")]]]

            def confirm():
                with patch.object(archive, "api", side_effect=replies):
                    archive.confirm(self.writer(), key, "owner/repo")

            if not success:
                with self.assertRaisesRegex(ValueError, "no unique successful"):
                    confirm()
                self.assertFalse((self.snapshot() / key / "success.json").exists())
                continue
            if number == 2:
                archive.git("remote", "set-url", "--push", "origin", str(self.root / "unavailable"))
                with self.assertRaises(subprocess.CalledProcessError):
                    confirm()
                with self.assertRaisesRegex(ValueError, "archive gap"):
                    archive.lookup(self.snapshot(), archive.instant(when), self.root / "gap")
                archive.git("remote", "set-url", "--push", "origin", str(self.root / "remote"))
            confirm()
            head = archive.git("ls-remote", "origin", archive.REF)
            confirm()
            self.assertEqual(archive.git("ls-remote", "origin", archive.REF), head)
        public = self.snapshot()
        archive.lookup(public, archive.instant("2026-12-06T14:30:31Z"), self.root / "post-deploy")
        self.assertIn("at least 2", (self.root / "post-deploy/org/test.html").read_text())
        with self.assertRaisesRegex(ValueError, "exact origin switch"):
            archive.lookup(public, archive.instant("2026-12-06T14:30:25Z"), self.root / "transition")
        for minute, level in [(15, 3), (35, 2)]:
            out = self.root / str(level)
            archive.lookup(public, archive.instant(f"2026-12-06T14:{minute}:00Z"), out)
            self.assertIn(f"at least {level}: control evidence", (out / "org/test.html").read_text())
        record = json.loads((public / key / "candidate.json").read_bytes())
        (public / "chunks" / (record["chunks"][0] + ".gz")).write_bytes(b"damaged")
        with self.assertRaisesRegex(ValueError, "damaged archive chunk"):
            archive.lookup(public, archive.instant(when), self.root / "damaged")
