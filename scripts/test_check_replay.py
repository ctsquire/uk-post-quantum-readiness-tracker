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
            example = json.loads(Path("internal/dashboard/directory.json").read_bytes())[0]
            visits = [
                {"id": "example", "url": "https://example.test/", "at": "2026-12-01T03:00:00Z",
                 "connected": True, "key_exchange": "X25519"},
                {"id": example["number"], "url": example["source"], "at": "2026-12-01T03:00:01Z",
                 "connected": False},
            ]
            for path in fixture.iterdir():
                data = path.read_bytes()
                current = json.loads(data)
                current["schema"] = 3
                if path.name.endswith(".run.json"):
                    current["website_visits"] = visits
                (year / path.name).write_text(json.dumps(current) + "\n")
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
            html = site / "sector" / (example["sector"] + ".html")
            original = html.read_bytes()
            html.write_bytes(original.replace(b"Could not connect", b"Wrong outcome"))
            with self.assertRaisesRegex(ValueError, "incorrect rendered outcome"):
                check(raw, site)
            html.write_bytes(original)
            for name in ("index", "directory"):
                path = site / "data" / (name + ".json")
                saved = path.read_bytes()
                doc = json.loads(saved)
                if name == "index":
                    doc["runs"][0]["level_2_or_higher"] += 1
                else:
                    sector = next(s for s in doc["sectors"] if s["assessed"])
                    sector["history"][0]["level_counts"][0] += 1
                path.write_text(json.dumps(doc))
                with self.assertRaisesRegex(ValueError, "index totals|sector counts"):
                    check(raw, site)
                path.write_bytes(saved)
            # Even matching sector and national totals must agree with the original visit.
            index_path, directory_path = site / "data/index.json", site / "data/directory.json"
            index_bytes, directory_bytes = index_path.read_bytes(), directory_path.read_bytes()
            idx, directory = json.loads(index_bytes), json.loads(directory_bytes)
            idx["runs"][-1].update(hybrid=1, inconclusive=0)
            sector = next(s for s in directory["sectors"] if s["id"] == example["sector"])
            sector["history"][-1]["visit_counts"].update(hybrid=1, unknown=0)
            index_path.write_text(json.dumps(idx))
            directory_path.write_text(json.dumps(directory))
            with self.assertRaisesRegex(ValueError, "incorrect visit counts"):
                check(raw, site)
            index_path.write_bytes(index_bytes)
            directory_path.write_bytes(directory_bytes)
            old, summary = sorted((site / "data/runs").glob("*.json"))
            latest = site / "data/latest.json"
            for path in (old, summary, latest):
                with self.subTest(path=path.name):
                    saved = path.read_bytes()
                    result = json.loads(saved)
                    if path == old:
                        result["website_visits"] = visits
                    else:
                        del result["website_visits"]
                    path.write_text(json.dumps(result))
                    with self.assertRaisesRegex(ValueError, "latest.json" if path == latest else "website_visits"):
                        check(raw, site)
                    path.write_bytes(saved)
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
