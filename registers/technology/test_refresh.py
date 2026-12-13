"""Offline fixtures for the Technology register. Run with unittest discover."""
import csv
import io
import json
import unittest
from contextlib import redirect_stdout
from pathlib import Path
from tempfile import TemporaryDirectory
from zipfile import ZipFile

if __package__:
    from . import refresh as r
else:
    import refresh as r


def row(number, *codes, status="Active"):
    values = [""] * 55
    values[0:2] = ["Private detail", number]
    values[11] = status
    for i, code in enumerate(codes):
        if code:
            values[26 + i] = code + " - description"
    return values


class RegisterTest(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.directory = self.root / "directory.json"
        self.directory.write_text(json.dumps([
            {"sector": "technology", "number": "00000001"},
            {"sector": "technology", "number": "00000008"},
            {"sector": "technology", "number": "00000009"},
            {"sector": "other", "number": "SC000002"},
        ]))
        self.header = [""] * 55
        self.header[1] = " CompanyNumber"
        self.header[11] = "CompanyStatus"
        self.header[26:30] = r.SLOTS
        self.header[52] = "PreviousName_10.CompanyName"

    def part(self, rows, day="2000-01-01", part="1_1"):
        path = self.root / f"BasicCompanyData-{day}-part{part}.zip"
        s = io.StringIO(newline="")
        csv.writer(s).writerows([self.header, *rows])
        with ZipFile(path, "w") as z:
            z.writestr(path.stem + ".csv", s.getvalue().encode("utf-8-sig"))
        return path

    def build(self, day="2000-01-01", previous=None):
        with redirect_stdout(io.StringIO()):
            return r.refresh(self.root, day, self.root / day, previous, self.directory)

    def test_all_slots_exact_ids_and_exclusive_decisions(self):
        self.part([
            row("00000001", "58290", "58290", "62020"),
            row("SC000002", "61100", "", "", "63110"),
            row("00000003", "", "62012", status="Active - Proposal to Strike off"),
            row("00000004", "99999", "", "62011"),
            row("00000005", "62030", status=""),
            row("00000006", "7220"),
            row("00000007"),
            row("00000008", "26200", "63120"),
            row("00000010", "26200", "62090", "74990"),
        ])
        m = self.build()
        self.assertEqual(m["source_rows"], 9)
        self.assertEqual(m["source_gaps"], {"legacy_only": 1, "no_numeric_sic": 1})
        self.assertEqual(m["counts"], dict(candidates=6, included=1, pending=1,
                                           excluded=1, unresolved=3))
        self.assertEqual(m["candidate_sic"]["58290"], 1)
        self.assertEqual(m["candidate_overlaps"], dict(secondary_only=4, multiple_selected=1,
                         other_codes=3, telecoms=1, computer_manufacture=1))
        self.assertEqual(m["directory"]["ch-00000008"]["decision"], "outside")
        self.assertIsNone(m["directory"]["ch-00000009"])
        data = (self.root / m["as_of"] / "candidates.csv").read_text()
        self.assertIn("ch-00000001,included", data)
        self.assertIn("ch-SC000002,pending,Active,61100,,,63110", data)
        self.assertNotIn("Private detail", data)

    def test_parts_and_duplicates(self):
        one = row("00000001", "58210")
        self.part([one], part="1_2")
        with self.assertRaisesRegex(ValueError, "missing"):
            self.build()
        self.part([one], part="2_2")
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.build()
        self.part([row("SC000002", "61100")], part="1_2")
        self.part([row("SC000002", "62020")], part="2_2")
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.build()
        self.part([], part="2_2")
        with self.assertRaisesRegex(ValueError, "empty"):
            self.build()

    def test_split_and_short_rows(self):
        one = row("00000001", "58210")
        self.part([one[:52], ["", "old name", "", ""]])
        self.assertEqual(self.build()["sources"][0]["parts"][0]["joined_lines"], 1)
        self.part([one[:52], one], day="2000-02-01")
        with self.assertRaisesRegex(ValueError, "continuation"):
            self.build("2000-02-01")

    def test_reject_malformed_sources(self):
        for bad in [row("", "62020"), row("00000001", "620200"), ["short"]]:
            self.part([bad])
            with self.assertRaises(ValueError):
                self.build()
        self.header[29] = "wrong"
        self.part([row("00000001", "62020")])
        with self.assertRaisesRegex(ValueError, "header"):
            self.build()

    def test_monthly_diff_and_integrity(self):
        same = row("00000001", "62020")
        self.part([same, row("00000002", "63110"), row("00000003", "62012")])
        old = self.root / self.build()["as_of"]
        self.part([same, row("00000002", "63110", status="Liquidation"),
                   row("00000004", "62030")], day="2000-03-01")
        new = self.root / self.build("2000-03-01", old)["as_of"]
        diff = json.loads((new / "comparison.json").read_bytes())
        self.assertEqual(diff["missing_months"], 1)
        self.assertEqual(diff["changes"], dict(added=1, removed=1, changed=1, unchanged=1))
        self.assertIn("ch-00000002,changed,pending,Active,63110,,,,excluded,Liquidation",
                      (new / "changes.csv").read_text())
        (old / "candidates.csv").write_bytes(b"")
        self.part([same], day="2000-04-01")
        with self.assertRaisesRegex(ValueError, "incompatible"):
            self.build("2000-04-01", old)
        self.assertFalse((self.root / "2000-04-01" / "manifest.json").exists())

    def test_committed_totals(self):
        m = json.loads((r.HERE / "manifest.json").read_bytes())
        parts = m["sources"][0]["parts"]
        self.assertEqual(sum(p["rows"] for p in parts), m["source_rows"])
        self.assertEqual(set(m["candidate_sic"]), r.CODES)
        counts = m["counts"]
        self.assertEqual(sum(counts[d] for d in r.DECISIONS), counts["candidates"])
        self.assertEqual(sum(m["candidate_status"].values()), counts["candidates"])
        self.assertEqual(sum(bool(v) and v["decision"] == "included"
                             for v in m["directory"].values()), counts["included"])
