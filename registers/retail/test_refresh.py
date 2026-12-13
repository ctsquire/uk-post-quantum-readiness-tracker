"""Offline ZIP fixtures and checks on the committed aggregate evidence."""
import csv
import io
import json
from pathlib import Path
import tempfile
import unittest
from zipfile import ZipFile

from registers.retail import refresh as r

DAY = "2026-11-01"
HEADER = ["unused"] * 33
HEADER[1], HEADER[11] = " CompanyNumber", "CompanyStatus"
HEADER[26:30] = [f"SICCode.SicText_{i}" for i in range(1, 5)]


def row(number, *codes, status="Active"):
    values = [""] * len(HEADER)
    values[0], values[1], values[11] = "Never export me", number, status
    for index, code in enumerate(codes, 26):
        values[index] = code + " - activity" if code else ""
    return values


class Retail(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name)

    def part(self, *rows, name="1_1", header=HEADER):
        path = self.folder / f"BasicCompanyData-{DAY}-part{name}.zip"
        data = io.StringIO()
        csv.writer(data).writerows([header, *rows])
        with ZipFile(path, "w") as archive:
            archive.writestr(path.stem + ".csv", data.getvalue())

    def scan(self):
        return r.scan(self.folder, DAY, {"ch-00000001": {}})

    def test_frame_and_priority(self):
        self.part(row("00000001", "45200", "45111", "47110", "47110"),
                  row("SC000002", "", "47910"),
                  row("NI000003", "62020", "", "", "47890"),
                  row("00000004", "45320"),
                  row("00000005", "45400"),
                  row("00000006", "45310", "45200"),
                  row("00000007", "47990", status="Active - Proposal to Strike off"),
                  row("00000008", "4511"), row("00000009", "5211"),
                  row("00000010", "52110"), row("00000011"),
                  row("BR000012", "47730"), row("00000013", "47990"))
        rows, audit = self.scan()
        self.assertEqual(audit["counts"], dict(candidates=9, included=1, pending=4,
                                               excluded=2, unresolved=2))
        self.assertEqual(rows["ch-00000001"][:2], ("included", "directory"))
        self.assertEqual(rows["ch-00000009"][1], "legacy")
        self.assertEqual(audit["active_by_code"]["47110"], 1)
        self.assertEqual(audit["retail_only_in_later_slots"], 3)
        self.assertEqual(audit["active_without_sic"], 1)
        self.assertEqual(audit["active_outside_frame"], 3)
        self.assertEqual(audit["rows"], 13)
        self.assertEqual(audit["screened_by_status"]["Active - Proposal to Strike off"], 1)

    def test_all_current_codes(self):
        self.assertEqual(len(r.RETAIL), 45)
        for code in r.RETAIL:
            self.assertEqual(r.classify("ch-00000001", {code}, {})[0], "pending")
        for code in r.MOTOR:
            self.assertEqual(r.classify("ch-00000001", {code}, {})[0], "unresolved")

    def test_split_record_and_directory_gap(self):
        record = row("00000002", "47730")
        self.part(record[:-3], ["", *record[-3:]])
        _, audit = self.scan()
        self.assertEqual(audit["inputs"][0]["joined_lines"], 1)
        self.assertEqual(audit["directory"]["ch-00000001"]["decision"], "outside_frame")

    def test_missing_part_and_duplicate_across_parts(self):
        with self.assertRaisesRegex(ValueError, "missing Companies"):
            self.scan()
        self.part(row("00000001", "47110"), name="2_2")
        with self.assertRaisesRegex(ValueError, "mixed parts"):
            self.scan()
        self.part(row("00000001", "47910"), name="1_2")
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.scan()

    def test_bad_input(self):
        self.part(header=HEADER[:-5])
        with self.assertRaisesRegex(ValueError, "header"):
            self.scan()
        for bad in [(), (["short"],), (row("", "47910"),), (row("00000001", "479100"),)]:
            self.part(*bad)
            with self.assertRaises(ValueError):
                self.scan()

    def test_comparison(self):
        self.part(*(row(f"{n:08}", "47110") for n in range(1, 4)))
        old, audit = self.scan()
        path = self.folder / "candidates.csv"
        r.write_csv(path, old)
        self.assertNotIn("Never export", path.read_text())
        audit["candidates_sha256"] = r.digest(path)
        r.save(self.folder / "evidence.json", audit)
        new = dict(old)
        new["ch-00000004"] = new.pop("ch-00000003")
        new["ch-00000002"] = ("unresolved", "motor", "45111", "", "", "")
        dest = self.folder / "changes.csv"
        report = r.compare(self.folder, "2026-12-12", new, dest)
        self.assertEqual(report["changes"], dict(added=1, removed=1, changed=1, unchanged=1))
        self.assertTrue(report["consecutive_months"])
        self.assertFalse(r.compare(self.folder, "2027-01-10", new, dest)["consecutive_months"])
        with self.assertRaisesRegex(ValueError, "earlier"):
            r.compare(self.folder, DAY, new, dest)
        path.write_text("truncated")
        with self.assertRaisesRegex(ValueError, "fingerprint"):
            r.compare(self.folder, "2026-12-12", new, dest)

    def test_release(self):
        evidence = json.loads((r.HERE / "evidence.json").read_text())
        manifest = json.loads((r.HERE / "manifest.json").read_text())
        self.assertEqual(manifest, r.manifest(evidence))
        counts = manifest["counts"]
        self.assertEqual(counts["candidates"], sum(counts[k] for k in r.CLASSES))
        self.assertEqual(counts["candidates"], evidence["screened_by_status"]["Active"])
        self.assertEqual(sum(p["rows"] for p in evidence["inputs"]), evidence["rows"])
        self.assertEqual(evidence["active"], counts["candidates"] + evidence["active_outside_frame"])
        self.assertEqual(evidence["directory"].keys(), r.pilot().keys())
