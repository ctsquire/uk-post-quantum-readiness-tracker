"""Run with python -B -m unittest discover -s registers/telecommunications."""

import json
import tempfile
import unittest
from collections import Counter
from datetime import date
from pathlib import Path
from zipfile import ZipFile

if __package__:
    from . import refresh as r
else:
    import refresh as r


class Sources(unittest.TestCase):
    def test_two_columns_and_different_mobile_roles(self):
        text = """Fixed network and service providers
•   Example 8                •   Sample
Wireless internet service providers
•   Example 11               •   Wireless
Mobile network operators
•   Group
Satellite providers
•   Provider
Mobile network operators
•   Group 12
O2 Business also supplied data for use in this report.
Neutral host providers
•   Cornerstone Telecommunications      •   Host
    Infrastructure
A3 - Glossary
•   ignored"""
        self.assertEqual(r.annex(text), [
            ("Example", "fixed"), ("Sample", "fixed"), ("Example", "wisp"),
            ("Wireless", "wisp"), ("Group", "mobile-fwa"), ("Provider", "satellite"),
            ("Group", "mno"), ("O2 Business", "additional"),
            ("Cornerstone Telecommunications Infrastructure", "neutral"), ("Host", "neutral")])
        with self.assertRaises(ValueError):
            r.annex(text.replace("Satellite providers", "Changed"))

    def test_quarter_is_local_to_table(self):
        rows = []
        for title in r.RETAIL:
            mobile = title.startswith("Mobile")
            rows.extend([[title + " complaints per 100,000"],
                         ["", "2026 Q2", ""] if mobile else ["", "2026 Q1", "2026 Q2"],
                         [r.EE, "0", ""] if mobile else ["EE", "1", "2"],
                         ["Former", "", ""] if mobile else ["Former", "9", ""],
                         ["Industry Average", "1", "2"]])
        self.assertEqual(r.retail(rows, "2026 Q2"),
                         [("EE", "landline"), ("EE", "broadband"), ("EE", "mobile")])
        with self.assertRaises(ValueError):
            r.retail(rows, "2026 Q1")
        with self.assertRaises(ValueError):
            r.retail(rows[:-1], "2026 Q2")

    def test_fee_reference_cannot_be_swapped_with_another_on_same_page(self):
        row = dict(id="tel-one", label="One", reference="fees-1", company="ONE LTD")
        pages = ["• ONE LTD\n• TWO LIMITED"]
        r.check_fee(row, pages)
        with self.assertRaises(ValueError):
            r.check_fee(dict(row, company="TWO LIMITED"), pages)

    def test_all_parts_and_continuation(self):
        with tempfile.TemporaryDirectory() as td:
            folder = Path(td)
            for i in (1, 2):
                path = folder / f"BasicCompanyData-2026-12-12-part{i}_2.zip"
                with ZipFile(path, "w") as z:
                    z.writestr(path.stem + ".csv",
                               "CompanyName, CompanyNumber," + "x,"*9 + "CompanyStatus\n"
                               f"EXAMPLE,0000000{i},\n," + ","*8 + "Active\n")
                if i == 1:
                    with self.assertRaisesRegex(ValueError, "missing"):
                        r.companies(folder, "2026-12-12", {"00000001"})
            result, parts = r.companies(folder, "2026-12-12", {"00000001"})
            self.assertEqual(result, {"00000001": ["EXAMPLE", "Active"]})
            self.assertEqual([p["joined_lines"] for p in parts], [1, 1])
            with self.assertRaisesRegex(ValueError, "duplicate"):
                r.read_part(folder / "BasicCompanyData-2026-12-12-part1_2.zip", result, result)

    def test_stale_dates(self):
        pins = ("2026-12-12", "2026-12-01", "2026 Q2", "2026/27")
        self.assertFalse(r.freshness(date(2026, 12, 13), *pins))
        self.assertEqual(len(r.freshness(date(2027, 1, 31), *pins)), 2)


class Review(unittest.TestCase):
    def test_classify(self):
        row = dict(number="NI000001", company="EXAMPLE LTD", memberships="fixed mobile")
        directory = {"NI000001": "Example Ltd"}
        found = {"NI000001": ["EXAMPLE LTD", "Active"]}
        self.assertEqual(r.classify(row, found, directory)[0], "included")
        self.assertEqual(r.classify(row, found, {"NI000002": "Example Ltd"})[0], "pending")
        self.assertEqual(r.classify(dict(row, memberships="neutral"), {}, {})[0], "excluded")
        for record in (["NEW LTD", "Active"], ["EXAMPLE LTD", "Active - Proposal to Strike off"]):
            self.assertEqual(r.classify(row, {"NI000001": record}, directory)[0], "unresolved")
        self.assertEqual(r.classify(row, {}, directory)[0], "unresolved")
        self.assertEqual(r.classify(dict(row, number=""), found, directory)[0], "unresolved")

    def test_snapshot(self):
        manifest = json.loads((r.HERE / "manifest.json").read_text(encoding="utf8"))
        rows = r.review()
        self.assertEqual(manifest["sector"], "telecommunications")
        self.assertEqual(manifest["schema_version"], 1)
        self.assertEqual(r.counts({v["id"]: v for v in rows}), manifest["counts"])
        self.assertEqual(Counter(g for row in rows for g in row["memberships"].split()),
                         manifest["memberships"])
        directory = {v["number"]: v["name"] for v in json.loads(r.DIRECTORY.read_text(encoding="utf8"))
                     if v["sector"] == "telecommunications"}
        for row in rows:
            found = {row["number"]: [row["company"], "Active"]}
            self.assertEqual(row["status"], r.classify(row, found, directory)[0], row["id"])

    def test_monthly_delta(self):
        diff = r.compare({"a": 1, "b": 2, "d": 3}, {"b": 3, "c": 4, "d": 3})
        self.assertEqual(diff, {"a": {"before": 1, "after": None},
                                "b": {"before": 2, "after": 3},
                                "c": {"before": None, "after": 4}})
