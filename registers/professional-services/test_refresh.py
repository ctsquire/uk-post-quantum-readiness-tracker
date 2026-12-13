"""Offline tests with synthetic records and the checked-in evidence."""
import csv
import io
import json
import tempfile
import unittest
from datetime import date
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch
from zipfile import ZipFile

import refresh as r


HERE = Path(__file__).resolve().parent
DAY = "2026-12-12"


class RegisterTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def archive(self, records, parts=1):
        header = ["CompanyName", " CompanyNumber"] + [""] * 8
        header += ["CompanyCategory", "CompanyStatus"] + [""] * 14
        header += [f"SICCode.SicText_{i}" for i in range(1, 5)]
        data = io.StringIO()
        writer = csv.writer(data)
        writer.writerow(header)
        for number, status, codes in records:
            row = [""] * 30
            row[:2] = ["Example Ltd", number]
            row[10:12] = ["Private Limited Company", status]
            row[26:30] = codes
            writer.writerow(row)
        stem = f"BasicCompanyData-{DAY}-part1_{parts}"
        with ZipFile(self.root / (stem + ".zip"), "w") as z:
            z.writestr(stem + ".csv", data.getvalue())

    def test_all_fields_and_overlaps(self):
        self.archive([
            ("00000001", "Active", ["69101", "69203", "69101", "70229 - Consulting"]),
            ("00000002", "Active - Proposal to Strike off", ["", "", "", "69102"]),
            ("00000003", "Active", ["691010", "62020", "", ""]),
        ])
        inputs, selected = r.companies(self.root, DAY, {})
        self.assertEqual(inputs[0]["rows"], 3)
        records, stats = r.classify(selected, {})
        self.assertEqual(records["ch-00000001"][:3],
                         ("pending", "accountancy consulting legal", "69101 69203 70229"))
        self.assertEqual(records["ch-00000002"][0], "excluded")
        self.assertEqual(stats["counts"]["candidates"], 2)
        self.assertEqual(stats["sic"]["69101"], 1)

    def test_duplicate_number(self):
        self.archive([("00000001", "Active", ["69101", "", "", ""])] * 2)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            r.companies(self.root, DAY, {})

    def test_missing_part(self):
        self.archive([], parts=2)
        with self.assertRaisesRegex(ValueError, "missing"):
            r.companies(self.root, DAY, {})

    def test_leads_never_confer_membership(self):
        names = {"ABC": ["slab-civil-key"] * 2, "OTHER": ["frc-0274"]}
        selected = {k: ("ABC", "LLP", "Active", []) for k in ["SO000001", "OC000001"]}
        with patch.object(r, "REVIEWED", {}):
            ledger, stats = r.reconcile(selected, names)
            self.assertEqual(ledger["slab-civil-key"], ("2", "ambiguous", "OC000001 SO000001"))
            self.assertEqual(stats["slab-civil"]["repeat_rows"], 1)
            self.assertEqual(stats["frc"]["unmatched"], 1)
            self.assertEqual(r.classify(selected, names)[1]["counts"]["unresolved"], 2)
        with self.assertRaisesRegex(ValueError, "pilot"):
            r.reconcile(selected, names)

    def test_frc_check_total_and_leading_zero(self):
        path = self.root / "frc.html"
        table = ("<table>PIE Auditor Register Firms List<tr><td>A &amp; B</td>"
                 "<td>0274</td><td>4</td><td>Registered</td></tr></table>Firms: ")
        path.write_text(table + "1")
        self.assertEqual(r.frc(path), {"0274": "A & B"})
        path.write_text(table + "2")
        with self.assertRaisesRegex(ValueError, "total"):
            r.frc(path)

    def test_slab_ignores_other_columns_and_checks_rows(self):
        cells = [(52, "Civil register at 1 October 2026"), (52, "Firm Name"),
                 (285, "Address"), (52, "Example"), (285, "Ignored"), (700, "Ignored")]

        def extract_text(visitor_text):
            for x, text in cells:
                visitor_text(text, [1, 0, 0, 1, 0], [1, 0, 0, 1, x])

        page = SimpleNamespace(extract_text=extract_text)
        module = SimpleNamespace(PdfReader=lambda _: SimpleNamespace(pages=[page]))
        with patch.dict("sys.modules", pypdf=module):
            self.assertEqual(r.slab("fixture", "Civil"), (date(2026, 10, 1), ["EXAMPLE"]))
            cells.append((52, "New row"))
            with self.assertRaisesRegex(ValueError, "page"):
                r.slab("fixture", "Civil")

    def test_comparison_detects_stale_and_modified_files(self):
        old, new = self.root / "a", self.root / "b"
        for folder, day, keys in [(old, "2026-10-01", "ab"), (new, "2026-12-01", "bc")]:
            folder.mkdir()
            hashes = {f: r.save(folder / f, "key value", {k: [day] for k in keys})
                      for f in ("companies.csv", "practices.csv")}
            sources = [dict(name="dated", effective="2026-09-01"), dict(name="undated", sha256="x")]
            data = dict(as_of=day, schema_version=1, sector=r.SECTOR, sources=sources,
                        warnings=[], extracts_sha256=hashes)
            (folder / "manifest.json").write_text(json.dumps(data))
        result = r.compare(old, new)
        self.assertEqual(result["companies.csv"], dict(added=1, removed=1, changed=1, unchanged=0))
        self.assertEqual(len(result["warnings"]), 3)
        (new / "companies.csv").write_text("replaced")
        with self.assertRaisesRegex(ValueError, "changed extract"):
            r.compare(old, new)

    def test_snapshot_and_directory(self):
        data = r.read_manifest(HERE)
        directory = HERE.parents[1] / "internal/dashboard/directory.json"
        pilots = {row["number"]: r.normal(row["name"])
                  for row in json.loads(directory.read_text(encoding="utf-8"))
                  if row["sector"] == r.SECTOR}
        self.assertEqual(pilots, {k: v[1] for k, v in r.REVIEWED.items()})
        self.assertEqual(data["included_links"], {"ch-" + k: "frc-" + v[0]
                                                 for k, v in r.REVIEWED.items()})
        counts = data["counts"]
        self.assertEqual(counts["included"], len(pilots))
        total = counts["candidates"]
        self.assertEqual(total, sum(counts[k] for k in ("pending", "included", "excluded", "unresolved")))
        for field in ("statuses", "intersections"):
            self.assertEqual(sum(data[field].values()), total)
        ch, frc, bsb, *slab = data["sources"]
        self.assertEqual(ch["rows"], sum(p["rows"] for p in ch["parts"]))
        current = frc["rows"] + bsb["rows"]["authorised"] + bsb["rows"]["licensed"]
        self.assertEqual(sum(sum(s.values()) for s in data["practice_links"].values()),
                         current + sum(s["rows"] for s in slab))
