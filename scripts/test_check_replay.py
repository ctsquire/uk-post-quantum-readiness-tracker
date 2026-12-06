import gzip
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from scripts.check_replay import check


class CandidateReplay(unittest.TestCase):
    def test_candidate_reads_mixed_history(self):
        fixture = Path("cmd/pqtracker/testdata/raw/2026")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            raw, site = root / "raw", root / "site"
            year = raw / "2026"
            year.mkdir(parents=True)
            for path in fixture.iterdir():
                data = path.read_bytes()
                (year / path.name).write_bytes(data)
                # A second stored run uses schema 1, without newer optional fields.
                older = json.loads(data.replace(b"2026-12-01", b"2026-11-30"))
                older["schema"] = 1
                data = json.dumps(older).encode()
                name = path.name.replace("2026-12-01", "2026-11-30")
                if name.endswith(".jsonl"):
                    name += ".gz"
                    data = gzip.compress(data)
                (year / name).write_bytes(data)
            subprocess.run(["go", "run", "./cmd/pqtracker", "build", "-raw", raw, "-out", site], check=True)
            check(raw, site)
            summary = next((site / "data/runs").glob("*.json"))
            saved_summary = summary.read_bytes()
            summary.write_text("{}")
            with self.assertRaisesRegex(ValueError, "run identity"):
                check(raw, site)
            summary.write_bytes(saved_summary)
            for records in year.glob("*.jsonl*"):
                with self.subTest(records=records.name):
                    original = records.read_bytes()
                    records.write_bytes(gzip.compress(b"") if records.suffix == ".gz" else b"")
                    with self.assertRaisesRegex(ValueError, "expected 1 observations, found 0"):
                        check(raw, site)
                    records.write_bytes(original)
            (site / "data/history.json").write_text("[]")
            with self.assertRaisesRegex(ValueError, "expected"):
                check(raw, site)
