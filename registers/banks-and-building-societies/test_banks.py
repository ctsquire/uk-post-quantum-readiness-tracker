"""Offline tests for the pinned reconciliation and future PRA publications."""

from collections import Counter
from datetime import date
from pathlib import Path
import importlib.util
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("bank_refresh", Path(__file__).with_name("refresh.py"))
banks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(banks)


DAY = date(2026, 12, 1)
SOCIETIES = """List of PRA-regulated Building Societies as at 01 December 2026,,
,,
Building Societies incorporated in the UK,,
,,
Firm Name,FRN,LEI
"Example, Society",123456,0000123456789ABCDEFG
"""
BANKS = f"""List of PRA-regulated Banks as at  1 December 2026,,
{banks.TABLES['bank']},,
Firm Name,FRN,LEI
First,1004742,01234567891234567890
,,
{banks.TABLES['overseas_branch']},,
Firm Name,FRN,Head Office LEI
First,123457,
{banks.TABLES['gibraltar']},,
Firm Name,FRN,LEI
Second,123458,
{banks.TABLES['eea_run_off']},,
Firm Name,FRN,LEI
Third,123459,
"""


class Review(unittest.TestCase):
    def setUp(self):
        self.manifest = banks.read_json(banks.HERE / "manifest.json")
        self.rows = banks.reviewed(self.manifest)

    def test_full_review(self):
        firms = {frn: {k: row[k] for k in banks.FIELDS[:4]} for frn, row in self.rows.items()}
        self.assertEqual(banks.reconcile(firms, self.manifest), self.rows)
        self.assertEqual(banks.render(self.rows), (banks.HERE / "review.csv").read_text(encoding="utf-8"))
        self.assertEqual(Counter((r["kind"], r["decision"]) for r in self.rows.values()), {
            ("bank", "included"): 109, ("bank", "excluded"): 36, ("society", "included"): 42})
        self.assertEqual(len({r["tracker_id"] for r in self.rows.values() if r["tracker_id"]}), 151)
        self.assertEqual(banks.compare(self.rows, firms)[0], self.rows)
        self.assertEqual(self.rows["121873"]["decision"], "excluded")
        self.assertNotEqual(self.rows["114216"]["tracker_id"], self.rows["765112"]["tracker_id"])

    def test_conflicting_evidence(self):
        self.rows["121873"]["kind"] = "society"
        with self.assertRaisesRegex(ValueError, "conflicting exclusion"):
            banks.reconcile(self.rows, self.manifest)
        self.rows.pop("121873")
        with self.assertRaisesRegex(ValueError, "unmatched FRNs"):
            banks.reconcile(self.rows, self.manifest)

    def test_changes_are_not_automatic_decisions(self):
        old = {k: self.rows[k] for k in ("121873", "206026", "765112")}
        firms = {
            "121873": dict(frn="121873", kind="bank", pra_name="Changed"),
            "206026": dict(frn="206026", kind="bank", pra_name=old["206026"]["pra_name"]),
            "111111": dict(frn="111111", kind="society", pra_name="New"),
            "222222": dict(frn="222222", kind="bank", pra_name="New"),
        }
        current, diff = banks.compare(old, firms)
        self.assertEqual(diff["removed"], ["765112"])
        self.assertEqual(diff["added"], ["111111", "222222"])
        self.assertEqual(set(diff["changed"]), {"121873", "206026"})
        self.assertEqual(current["111111"]["decision"], "pending")
        self.assertEqual(banks.counts(current), dict(candidates=4, included=0, excluded=0,
                                                      pending=1, unresolved=3))
        self.assertFalse(any(row["tracker_id"] for row in current.values()))

    def test_missing_or_modified_publication(self):
        sources = self.manifest["sources"]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            with self.assertRaises(FileNotFoundError):
                banks.publications(path, sources, DAY)
            (path / "banks-list-2612.csv").write_bytes(BANKS.encode())
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                banks.publications(path, sources, DAY)
        self.manifest["review_sha256"] = "0" * 64
        with self.assertRaisesRegex(ValueError, "hash mismatch"):
            banks.reviewed(self.manifest)

    def test_freshness_and_minimum_size(self):
        report = dict(checked_on="2026-12-13", banks=dict(as_of=str(DAY), firm_count=145),
                      building_societies=dict(as_of=str(DAY), firm_count=42))
        self.assertEqual(banks.latest(report, DAY, date(2027, 1, 1))[0], DAY)
        for today in (date(2027, 2, 1), date(2026, 12, 12)):
            with self.assertRaisesRegex(ValueError, "stale"):
                banks.latest(report, DAY, today)
        report["banks"]["firm_count"] = 99
        with self.assertRaisesRegex(ValueError, "incomplete"):
            banks.latest(report, DAY, date(2026, 12, 13))
        report["banks"]["as_of"] = "2026-11-01"
        with self.assertRaisesRegex(ValueError, "dates differ"):
            banks.latest(report, DAY, date(2026, 12, 13))

    def test_saved_report_rechecks_due_dates(self):
        report = dict(checked_on="2026-12-13", banks=dict(as_of=str(DAY), firm_count=145),
                      building_societies=dict(as_of=str(DAY), firm_count=42),
                      tracked_frns_absent_from_uk_lists=[], tracked_name_differences=[],
                      untracked_building_societies=[],
                      transfer_and_ownership_watch=[dict(review_on="2027-01-01", issue="transfer",
                                                         review_state="scheduled")])
        summary = banks.findings(report, DAY, date(2027, 1, 1))
        self.assertTrue(summary["previous_month_only"])
        self.assertEqual(summary["due_reviews"], ["transfer"])


class Tables(unittest.TestCase):
    def test_boundaries_and_strings(self):
        seen = set()
        firms, outside = banks.parse(BANKS.encode(), "Banks", "bank", DAY, 1, seen)
        self.assertEqual(list(firms), ["1004742"])
        self.assertEqual(firms["1004742"]["lei"], "01234567891234567890")
        self.assertEqual(outside, dict(overseas_branch=1, gibraltar=1, eea_run_off=1))
        societies, _ = banks.parse(SOCIETIES.encode("utf-8-sig"), "Building Societies", "society", DAY, 1, seen)
        self.assertEqual(societies["123456"]["pra_name"], "Example, Society")

    def test_reject_duplicates_and_bad_rows(self):
        for data in (SOCIETIES, SOCIETIES.replace("123456", "12345X"), SOCIETIES.replace("FRN", "ID"),
                     SOCIETIES.replace("01 December", "02 December"), SOCIETIES + "Broken,row\n",
                     SOCIETIES + "Duplicate,123456,\n"):
            with self.subTest(data=data), self.assertRaises(ValueError):
                seen = {"123456"} if data == SOCIETIES else set()
                banks.parse(data.encode(), "Building Societies", "society", DAY, 1, seen)

    def test_reject_truncated_tables(self):
        for raw, count in ((BANKS.split("Banks incorporated outside")[0], 1), (BANKS, 2)):
            with self.assertRaisesRegex(ValueError, "missing section or wrong UK count"):
                banks.parse(raw.encode(), "Banks", "bank", DAY, count, set())


if __name__ == "__main__":
    unittest.main()
