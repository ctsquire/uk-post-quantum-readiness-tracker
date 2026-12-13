"""Offline fixtures. Run from the repository root."""
import csv
import io
import json
import subprocess
import sys
import tempfile
import unittest
from datetime import date
from pathlib import Path
from zipfile import ZipFile

from registers.manufacturing import refresh as reg


DAY = date(2026, 12, 12)
NEXT = date(2027, 1, 5)


def row(number, *codes, status="Active"):
    fields = [""] * 55
    fields[0], fields[1], fields[11] = "omit me", number, status
    fields[26:26 + len(codes)] = codes
    return fields


class TestRegister(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.out = self.folder / "result"

    def part(self, rows, day=DAY, suffix="1_1"):
        stem = f"BasicCompanyData-{day}-part{suffix}"
        header = row(" CompanyNumber", status="CompanyStatus")
        header[26:30] = [f"SICCode.SicText_{n}" for n in range(1, 5)]
        data = io.StringIO()
        csv.writer(data).writerows([header, *rows])
        with ZipFile(self.folder / (stem + ".zip"), "w") as archive:
            archive.writestr(stem + ".csv", data.getvalue())

    def test_screen(self):
        a = row("SC000001", "21100", "10110 - food", "10110", "33200")
        b = row("01261512", "62012", "", "", "30920")
        self.part([a, b[:52], ["", *b[52:]], row("00000001", "21200", "62012"),
                   row("00000002", "2852 - old"), row("00000003", "None Supplied")],
                  suffix="1_2")
        self.part([a, row("00000004", "10110", status="Active - Proposal to Strike off"),
                   row("00000005", "62012"), row("00000006", "", "", "29100")],
                  suffix="2_2")
        m = reg.refresh(self.folder, DAY, self.out)
        self.assertEqual(m["counts"], dict(candidates=5, included=1, excluded=1,
                                           pending=2, unresolved=1))
        self.assertEqual(m["qualifying_companies"], 3)
        self.assertEqual(m["source_rows"], 9)
        self.assertEqual(m["inputs"][0]["joined_lines"], 1)
        self.assertEqual(set(m["other_rows"].values()), {1})
        self.assertEqual(m["candidates_by_current_division"]["10"], 1)
        self.assertEqual(m["qualifying_overlaps"], dict(
            also_division_21=1, multiple_qualifying_divisions=1, also_outside_section_c=1,
            qualify_only_in_slots_2_to_4=3))
        extract = (self.out / "candidates.csv").read_text(encoding="utf-8")
        self.assertIn("01261512,included,62012,,,30920", extract)
        self.assertNotIn("omit me", extract)

    def test_code_review(self):
        self.assertEqual(len(reg.SECTION_C), 259)
        self.assertEqual({int(c[:2]) for c in reg.SECTION_C}, set(range(10, 34)))
        for code in reg.SECTION_C:
            self.assertEqual(reg.classify("SC000001", [code]),
                             "excluded" if code in reg.PHARMA else "pending")
        for code in ("101100", "10110extra", "19999", "unknown"):
            with self.assertRaises(ValueError):
                reg.parse_sic(code)
        self.assertEqual(reg.classify("01261512", ["21100", "3612"]), "unresolved")
        self.assertIsNone(reg.classify("01261512", ["1011", "39000"]))

    def test_exact_website_ids_only(self):
        path = Path(reg.__file__).parents[2] / "data/coverage/samples.json"
        source = json.loads(path.read_text(encoding="utf-8"))
        cohort, = [c for c in source["cohorts"] if c["sector"] == "manufacturing"]
        ids = {m["tracker_id"] for m in cohort["members"]
               if m["status"] == "website" and m["id"] == "ch-" + m["tracker_id"]}
        self.assertEqual(ids, set(reg.PILOT))
        for number in ids:
            self.assertEqual(reg.classify(number, ["29100"]), "included")
            self.assertEqual(reg.classify(number, ["21100"]), "excluded")
        self.assertEqual(reg.classify("11261512", ["30920"]), "pending")

    def test_missing_part(self):
        self.part([row("00000001", "29100")], suffix="2_2")
        with self.assertRaisesRegex(ValueError, "missing"):
            reg.refresh(self.folder, DAY, self.out)

    def test_bad_input(self):
        a = row("00000001", "29100")
        for rows in ([], [a, a[:-1]], [a, a[:52], a], [a, row("00000001", "21100")],
                     [row("", "29100")]):
            self.part(rows)
            with self.assertRaises(ValueError):
                reg.refresh(self.folder, DAY, self.out)
            self.assertFalse(self.out.exists())

    def test_monthly_comparison(self):
        a = row("00000001", "29100")
        b = row("00000002", "21100")
        self.part([a, b, row("00000003", "33200")])
        self.part([a, row("00000002", "30920"), row("00000004", "3612")], NEXT)
        old = self.folder / "old"
        reg.refresh(self.folder, DAY, old)
        reg.refresh(self.folder, NEXT, self.out)
        diff = reg.compare(old, self.out, NEXT)
        self.assertEqual(diff, dict(previous=str(DAY), as_of=str(NEXT),
                                    consecutive_months=True, added=1, changed=1,
                                    removed=1, unchanged=1))
        with (self.out / "changes.csv").open(encoding="utf-8") as f:
            changes = list(csv.DictReader(f))
        self.assertEqual(changes[0]["old_decision"], "excluded")
        self.assertEqual(changes[0]["new_decision"], "pending")
        self.assertFalse(reg.compare(old, self.out, date(2027, 2, 5))["consecutive_months"])
        with self.assertRaises(ValueError):
            reg.previous_extract(old, DAY)
        (old / "candidates.csv").write_bytes(b"bad")
        with self.assertRaisesRegex(ValueError, "fingerprint"):
            reg.previous_extract(old, NEXT)

    def test_verify_round_trip(self):
        day = date(2020, 1, 1)
        self.part([row("01261512", "30920")], day)
        reg.refresh(self.folder, day, self.out)
        args = [sys.executable, "-B", reg.__file__, self.folder, str(day),
                self.folder / "again", "--verify", self.out / "manifest.json"]
        result = subprocess.run(args, capture_output=True, check=True)
        self.assertIn(b"STALE", result.stdout)
        self.assertIn(b"unavailable", result.stdout)
        self.part([row("01261512", "29100")], day)
        args[5] = self.folder / "changed"
        self.assertIn(b"manifest mismatch", subprocess.run(args, capture_output=True).stderr)

    def test_published_reconciliation(self):
        m = json.loads(Path(reg.__file__).with_name("manifest.json").read_text(encoding="utf-8"))
        counts = m["counts"]
        self.assertEqual(sum(counts[d] for d in reg.DECISIONS), counts["candidates"])
        self.assertEqual(sum(m["other_rows"].values()) + counts["candidates"], m["source_rows"])
        self.assertEqual(sum(p["rows"] for p in m["inputs"]), m["source_rows"])
        self.assertEqual(set(m["pilot"]), set(reg.PILOT))
        self.assertEqual(counts["included"], sum(r[0] == "included" for r in m["pilot"].values()))
        self.assertEqual(counts["included"] + counts["pending"], m["qualifying_companies"])
        for i, part in enumerate(m["inputs"], 1):
            self.assertTrue(part["url"].endswith(
                f'BasicCompanyData-{m["as_of"]}-part{i}_{len(m["inputs"])}.zip'))
            self.assertRegex(part["sha256"], "^[0-9a-f]{64}$")
