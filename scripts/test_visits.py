import unittest
from datetime import date

from unittest.mock import patch
from io import BytesIO
import json

from scripts.reliability import window, proof
from scripts.verify_visits import verify


class DailyProof(unittest.TestCase):
    directory = [{"number": "00123456", "source": "https://one.test/"},
                 {"planningID": 4, "source": "https://two.test/"}]
    meta = dict(schema=3, started_at="2026-12-13T04:30:00Z", finished_at="2026-12-13T05:00:00Z")
    first = dict(id="00123456", url="https://one.test/", at="2026-12-13T04:31:00Z", connected=False)
    second = dict(id="planning:4", url="https://two.test/", at="2026-12-13T04:32:00Z",
                  connected=True, key_exchange="X25519")

    def test_exact_inventory(self):
        self.assertEqual(verify(dict(self.meta, website_visits=[self.second, self.first]), self.directory),
                         dict(expected=2, recorded=2, conclusive=1, unknown=1))
        for visits in ([], [self.first], [self.second, self.second], [self.first, self.second, self.first],
                       [self.first, dict(self.second, id="planning:5")],
                       [self.first, dict(self.second, url="https://two.test/old")],
                       [self.first, dict(self.second, at="2026-12-12T04:32:00Z")]):
            with self.subTest(visits=visits), self.assertRaises(ValueError):
                verify(dict(self.meta, website_visits=visits), self.directory)
        with self.assertRaisesRegex(ValueError, "pre-collection"):
            verify(dict(self.meta, schema=2), self.directory)

    def test_paired_publication(self):
        key = "2026-12-13T043000Z"
        base = "data/raw/2026/" + key
        files = [dict(status="added", filename=base + ext) for ext in (".run.json", ".jsonl.gz")]
        run = dict(id=1, run_attempt=1, created_at="2026-12-13T04:29:00Z", updated_at="2026-12-13T05:30:00Z")
        meta = dict(self.meta, scanner_version="v1.0.1+" + "a"*40, run_id=key,
                    org_list_commit="b"*40, website_visits=[self.first, self.second])
        public = dict(meta, scan_org_list_commit=meta["org_list_commit"])
        success = dict(sha256="digest", succeeded_at=run["updated_at"])
        def receipts():
            return [dict(run="1", attempt="1", sha256="digest", raw="c"*40), success, meta, self.directory]
        with patch("scripts.reliability.read", side_effect=receipts()), patch(
                "scripts.reliability.api", return_value={"files": files}), patch(
                "scripts.reliability.urlopen", return_value=BytesIO(json.dumps(public).encode())):
            self.assertEqual(proof(run)["unknown"], 1)
        with patch("scripts.reliability.read", side_effect=receipts()), patch(
                "scripts.reliability.api", return_value={"files": files[:1]}):
            with self.assertRaisesRegex(ValueError, "paired observations"):
                proof(run)
        success["sha256"] = "changed"
        with patch("scripts.reliability.read", side_effect=receipts()):
            with self.assertRaisesRegex(ValueError, "unmatched publication"):
                proof(run)

    def test_only_consecutive_original_schedules(self):
        runs = [dict(event="schedule", head_branch="main", id=i, conclusion="success",
                     run_attempt=1, created_at=f"2026-12-{i}T19:34:00Z") for i in range(13, 20)]
        def count(items):
            return window(items, date(2026, 12, 19), lambda run: {})["consecutive"]
        self.assertEqual(count(runs), 7)
        self.assertEqual(count(runs + [runs[3]]), 3)
        self.assertEqual(count(runs[1:]), 6)
        for change in (dict(event="workflow_dispatch"), dict(run_attempt=2), dict(conclusion="failure")):
            self.assertEqual(count(runs[:-1] + [dict(runs[-1], **change)]), 0)
        self.assertEqual(window([], date(2026, 12, 12))["days"][0]["status"], "before monitoring")
