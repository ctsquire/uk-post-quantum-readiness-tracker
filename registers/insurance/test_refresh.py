"""Offline insurance tests. The two original CSV downloads are optional for a replay."""

from datetime import date
from collections import Counter
import csv
import io
from pathlib import Path
import tempfile
import unittest

if __package__:
    from . import refresh as r
else:
    import refresh as r


MONTH = date(2026, 12, 1)
MANIFEST = r.read_json(r.HERE / "manifest.json")
REVIEWED, LINKS = r.review(MANIFEST)
DIRECTORY = r.read_json(r.ROOT / "internal/dashboard/directory.json")


def fixture(firms=REVIEWED, month="December 2026"):
    text = io.StringIO()
    out = csv.writer(text)
    for line in ["BANK OF ENGLAND (PRA)", "This document provides a list of firms", "",
                 "List of PRA-regulated Insurers as at 01 " + month]:
        out.writerow([line, "", ""])
    for heading, section in r.HEADINGS.items():
        out.writerow([heading, "", ""])
        out.writerow(["", "", ""])
        out.writerow(["Firm Name", "FRN", "Regulated Activities"])
        for key, firm in firms.items():
            if firm["section"] == section:
                out.writerow([firm["name"], key[4:], ""])
                out.writerow(["", "", "Sickness"])
    return text.getvalue().encode("utf-8-sig")


class Insurance(unittest.TestCase):
    def test_all_reviewed_decisions(self):
        firms = r.parse(fixture(), MONTH)
        self.assertEqual(firms, REVIEWED)
        counts, rows = r.classify(firms, REVIEWED, LINKS, DIRECTORY)
        self.assertEqual(counts, MANIFEST["counts"])
        self.assertEqual(counts, dict(candidates=497, included=2, pending=270,
                                      excluded=225, unresolved=0))
        self.assertEqual(sum(counts.values()) - counts["candidates"], len(rows))
        self.assertEqual(Counter(f["section"] for f in rows), MANIFEST["sections"])
        self.assertEqual({f["id"]: f["tracker_id"] for f in rows if "tracker_id" in f},
                         {"pra-121849": "00084638", "pra-202153": "SC002116"})
        self.assertEqual(firms["pra-202761"]["section"], "uk")  # Society of Lloyd's
        self.assertEqual(firms["pra-812610"]["section"], "overseas_branch")
        self.assertEqual(firms["pra-1054056"]["section"], "overseas_branch")

    def test_duplicate_frn_and_bad_rows(self):
        for extra in [b"Different section,121849,Life", b"Missing number,,Accident",
                      b",123456,Accident", b"Name,1234x6,", b"Unknown section,,",
                      b"Name,123456,Accident,extra", b",,\r\n,,Orphan"]:
            with self.subTest(extra=extra), self.assertRaises(ValueError):
                r.parse(fixture() + extra, MONTH)

    def test_missing_empty_and_repeated_sections(self):
        raw = fixture()
        start = raw.index(b"Insurance Special Purpose Vehicles")
        for broken in [raw[:start], raw[:raw.index(b"London Bridge Risk")],
                       raw + raw[start:], raw.replace(b"Firm Name", b"Name", 1)]:
            with self.assertRaises(ValueError):
                r.parse(broken, MONTH)

    def test_missing_stale_and_replaced_download(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "missing.csv"
            with self.assertRaises(FileNotFoundError):
                r.compare(path, path, MONTH)
            path.write_bytes(fixture())
            with self.assertRaisesRegex(ValueError, "pinned"):
                r.snapshot(path, MONTH, MANIFEST, REVIEWED)
            with self.assertRaisesRegex(ValueError, "stale"):
                r.snapshot(path, date(2027, 1, 1), MANIFEST, REVIEWED)

    def test_consecutive_months_and_review_drift(self):
        previous = dict(REVIEWED)
        previous.pop("pra-1054056")
        current = dict(previous)
        current.pop("pra-202761")
        current["pra-000023"] = {"name": "Example, Limited", "section": "uk"}
        current["pra-121849"] = {"name": "Changed name", "section": "uk"}
        current["pra-202153"] = {**current["pra-202153"], "section": "eea_run_off"}
        with tempfile.TemporaryDirectory() as folder:
            old, new = Path(folder) / "old", Path(folder) / "new"
            old.write_bytes(fixture(previous, "January 2027"))
            new.write_bytes(fixture(current, "February 2027"))
            report = r.compare(old, new, date(2027, 2, 1), full=True)
        self.assertFalse(report["current"]["pinned"])
        self.assertEqual(len(report["review_changes"]), 5)
        diff = {d["id"]: d for d in report["monthly_changes"]}
        self.assertEqual(len(diff), 4)
        self.assertIsNone(diff["pra-000023"]["before"])
        self.assertIsNone(diff["pra-202761"]["after"])
        self.assertEqual(diff["pra-202153"]["before"]["section"], "uk")
        self.assertEqual(diff["pra-121849"]["after"]["name"], "Changed name")
        status = {f["id"]: f["status"] for f in report["records"]}
        self.assertEqual(status["pra-000023"], "pending")
        self.assertEqual(status["pra-121849"], "unresolved")
        self.assertEqual(status["pra-202153"], "excluded")
        self.assertEqual(report["counts"]["included"], 0)

    def test_no_implicit_group_or_name_links(self):
        key = "pra-121849"
        firms = {key: REVIEWED[key], "pra-000001": {"name": "Allianz", "section": "uk"}}
        counts, _ = r.classify(firms, REVIEWED, LINKS, DIRECTORY)
        self.assertEqual((counts["included"], counts["pending"]), (1, 1))
        for directory in [[], DIRECTORY * 2]:
            counts, _ = r.classify(firms, REVIEWED, LINKS, directory)
            self.assertEqual(counts["unresolved"], 1)
        firms["pra-000001"] = firms[key]
        counts, _ = r.classify(firms, REVIEWED, LINKS, DIRECTORY)
        self.assertEqual((counts["unresolved"], counts["pending"]), (1, 1))


if __name__ == "__main__":
    unittest.main()
