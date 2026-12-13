"""Offline pagination, comparison and register checks."""

import csv
import hashlib
import importlib.util
import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from datetime import date, timedelta
from pathlib import Path
from unittest.mock import patch
from uuid import UUID

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("central_government", HERE / "refresh.py")
gov = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gov)


class RegisterTests(unittest.TestCase):
    def test_reviewed_evidence(self):
        manifest = gov.load_json(HERE / "manifest.json")
        with (HERE / "decisions.csv").open(encoding="utf-8", newline="") as stream:
            records = list(csv.DictReader(stream))
        rows = {str(UUID(r["content_id"])): r for r in records}
        self.assertEqual(len(records), len(rows))
        self.assertEqual(len(rows), len({r["slug"] for r in records}))
        self.assertEqual(manifest["counts"], dict(candidates=83, included=34, pending=12,
                                                  excluded=37, unresolved=0))
        source = manifest["sources"][0]
        self.assertEqual((source["pages"], source["records"]), (64, 1274))
        self.assertRegex(source["sha256"], "^[0-9a-f]{64}$")
        counts = gov.reconcile(rows, gov.load_json(gov.TRACKER))
        self.assertEqual(counts, manifest["counts"])
        self.assertEqual(sum(counts[k] for k in gov.DECISIONS), len(rows))
        self.assertEqual(hashlib.sha256(gov.evidence(rows)).hexdigest(), manifest["evidence_sha256"])

        health = gov.load_json(gov.TRACKER.parents[1] / "coverage/health.json")
        members = {"govuk-" + r["slug"]: r for r in records}
        for cohort in health["cohorts"]:
            if cohort["sector"] != "central-government":
                continue
            for member in cohort["members"]:
                r = members.pop(member["id"])
                nation = gov.EXECUTIVES.get(r["content_id"], "United Kingdom")
                self.assertEqual(nation, cohort["nation"])
                self.assertEqual(r["format"], cohort["scope"].removesuffix("s"))
                self.assertEqual(r["title"], member["name"])
                self.assertEqual(r["tracker_id"], member.get("tracker_id", ""))
                status = "included" if member["status"] == "assessed" else member["status"]
                self.assertEqual(r["decision"], status)
        self.assertFalse(members)

    def setUp(self):
        self.pages = {}
        # Include two irrelevant records, one at each end of the directory.
        ids = [str(UUID(int=i)) for i in range(1, 4)] + list(gov.EXECUTIVES) + [str(UUID(int=4))]
        kinds = ["Other", "Ministerial department", "Non-ministerial department",
                 gov.DEVOLVED, gov.DEVOLVED, gov.DEVOLVED, "Executive office"]
        for index, (key, kind) in enumerate(zip(ids, kinds)):
            number = index // 3 + 1
            page = self.pages.setdefault(number, dict(total=7, pages=3, page_size=3,
                current_page=number, start_index=index + 1, results=[]))
            if number < 3:
                page["next_page_url"] = gov.page_url(number + 1)
            slug = f"org-{index}"
            details = dict(slug=slug, content_id=key, govuk_status="live")
            page["results"].append(dict(id=f"{gov.API}/{slug}", title="Same title",
                                        format=kind, details=details))

    def read(self, number):
        return json.dumps(self.pages[number]).encode()

    def test_complete_pages_and_unrepresented(self):
        rows, source = gov.directory(self.read)
        self.assertEqual((len(rows), source["records"], source["pages"]), (5, 7, 3))
        rows[str(UUID(int=2))]["govuk_status"] = "joining"
        counts = gov.reconcile(rows, {"organisations": []})
        self.assertEqual(counts, dict(candidates=5, included=0, pending=4, excluded=0, unresolved=1))

    def test_reused_slug_does_not_inherit_tracker_match(self):
        rows, _ = gov.directory(self.read)
        org = dict(id="one", register=dict(identifier="org-1", url=f"{gov.API}/org-1"))
        previous = {"previous-id": dict(slug="org-1")}
        with self.assertRaisesRegex(ValueError, "slug reused"):
            gov.reconcile(rows, dict(organisations=[org]), previous)

    def test_duplicate_review_does_not_pass_fingerprint_check(self):
        baseline = gov.load_json(HERE / "manifest.json")
        data = (HERE / "decisions.csv").read_bytes()
        with tempfile.TemporaryDirectory() as folder, patch.object(gov, "HERE", Path(folder)):
            (gov.HERE / "decisions.csv").write_bytes(data + data.splitlines(keepends=True)[1])
            with self.assertRaisesRegex(ValueError, "reviewed evidence"):
                gov.reviewed(baseline)

    def test_page_gaps_and_drift(self):
        for change in [dict(current_page=1), dict(pages=2), dict(total=8), dict(page_size=2),
                       dict(start_index=3), dict(results=[]), dict(next_page_url=None)]:
            with self.subTest(change=change), patch.dict(self.pages[2], change):
                with self.assertRaises(ValueError):
                    gov.directory(self.read)

    def test_duplicates_outside_frame(self):
        last = self.pages[3]["results"][0]
        first = self.pages[1]["results"][0]
        last["details"]["content_id"] = first["details"]["content_id"]
        with self.assertRaisesRegex(ValueError, "duplicate"):
            gov.directory(self.read)

    def test_office_cannot_replace_government(self):
        self.pages[2]["results"][0]["format"] = "Ministerial department"
        self.pages[3]["results"][0]["format"] = gov.DEVOLVED
        with self.assertRaisesRegex(ValueError, "devolved"):
            gov.directory(self.read)

    def test_tracker_gaps_and_duplicates(self):
        rows, _ = gov.directory(self.read)
        org = dict(id="one", register=dict(identifier="org-1", url=f"{gov.API}/org-1"))
        with self.assertRaisesRegex(ValueError, "ambiguous"):
            gov.reconcile(rows, dict(organisations=[org, org]))
        with self.assertRaisesRegex(ValueError, "missing"):
            gov.reconcile({}, dict(organisations=[org]))

    def test_compare_by_content_id(self):
        old, _ = gov.directory(self.read)
        new, _ = gov.directory(self.read)
        for records in (old, new):
            gov.reconcile(records, dict(organisations=[]))
        new[str(UUID(int=2))]["slug"] = "rename"
        new["new"] = new.pop(str(UUID(int=3)))
        diff = list(gov.changes(old, new))
        self.assertEqual(len(diff), 3)
        for word in ("slug", "removed", "added"):
            self.assertTrue(any(word in line for line in diff))

    def test_replay_detects_stale_and_corrupt_pages(self):
        with tempfile.TemporaryDirectory() as folder:
            cache = Path(folder)
            for number in self.pages:
                (cache / f"{number}.json").write_bytes(self.read(number))
            _, source = gov.directory(self.read)
            stamp = (date.today() - timedelta(days=45)).isoformat()
            (cache / "manifest.json").write_text(json.dumps(dict(as_of=stamp, sources=[source])))
            output = io.StringIO()
            with patch.object(gov, "TRACKER", cache / "tracker.json"), redirect_stdout(output):
                gov.TRACKER.write_text('{"organisations":[]}')
                self.assertEqual(gov.compare(None, cache), 1)
                self.assertIn("source stale", output.getvalue())
                (cache / "3.json").write_bytes(self.read(3) + b" ")
                with self.assertRaisesRegex(ValueError, "fingerprint"):
                    gov.compare(None, cache)


if __name__ == "__main__":
    unittest.main()
