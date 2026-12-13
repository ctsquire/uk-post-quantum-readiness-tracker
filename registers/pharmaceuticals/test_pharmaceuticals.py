"""Offline source, reconciliation and committed evidence checks."""
import csv
import json
import tempfile
import unittest
import zipfile
from collections import Counter
from datetime import date
from pathlib import Path
from unittest.mock import patch

if __package__:
    from . import refresh as r
else:
    import refresh as r


def observation(number, category, name, feed="mia", site=""):
    return number, category, r.normal(name), feed, site, "", "", ""


class Identity(unittest.TestCase):
    def test_multiple_categories_sites_overlap_and_pilots(self):
        rows = [observation("004", "MIA", "Alpha Ltd"),
                observation("004", "MIA(IMP)", "ALPHA LIMITED"),
                observation("004", r.WDA, "Alpha Limited", "wda-sites", "01"),
                observation("004", r.WDA, "Alpha Limited", "wda-sites", "02"),
                observation("4", r.WDA, "Alpha UK Limited", "wda-sites", "01"),
                observation("5", r.WDA, "Beta Limited", "wda")]
        companies = {"00000001": ("ALPHA LIMITED", "Active", ["21100"]),
                     "00000002": ("BETA LIMITED", "Active", ["21200"]),
                     "00000003": ("GAMMA LIMITED", "Active", ["21200"])}
        results, links = r.reconcile(rows, companies, {"00000001"})
        self.assertEqual(links["mhra-004"], "ch-00000001")
        self.assertEqual(results["ch-00000001"][:3], ["included", "004", "MIA+MIA(IMP)+WDA(H)"])
        self.assertEqual(results["mhra-4"][0], "excluded")
        self.assertEqual(results["ch-00000002"][0], "pending")
        self.assertEqual(results["ch-00000003"][0], "pending")
        self.assertEqual(len(results), 4)
        self.assertEqual(r.reconcile(rows[::-1], companies, {"00000001"})[0], results)

    def test_hold_uncertain_identities_apart(self):
        rows = [observation(n, "MIA", name) for n, name in [
            ("1", "One"), ("1", "Two"), ("2", "Shared"), ("3", "Shared"),
            ("4", "Ambiguous"), ("5", "Inactive"), ("", "Unknown")]]
        companies = {"00000001": ("AMBIGUOUS", "Active", ["21100"]),
                     "00000002": ("AMBIGUOUS", "Active", []),
                     "00000003": ("INACTIVE", "Liquidation", ["21200"])}
        results, _ = r.reconcile(rows, companies, {})
        self.assertEqual(Counter(row[-1] for row in results.values() if row[0] == "unresolved"),
                         {"conflict": 1, "shared-name": 2, "ambiguous": 1,
                          "status": 1, "no-number": 1})
        self.assertEqual(results["ch-00000001"][0], "pending")
        self.assertNotIn("ch-00000003", results)


class Inputs(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)

    def test_snapshot_parts_and_fourth_code(self):
        with self.assertRaisesRegex(ValueError, "missing"):
            r.companies(self.folder, "2026-12-12", set(), {}, [])
        header = ["CompanyName", "CompanyNumber"] + [""] * 9 + ["CompanyStatus"] + [""] * 14
        header.extend(f"SICCode.SicText_{i}" for i in range(1, 5))
        for i, status in enumerate(["Active", "Liquidation"], 1):
            path = self.folder / f"BasicCompanyData-2026-12-12-part{i}_2.zip"
            row = ["Alpha", f"{i:08}"] + [""] * 9 + [status] + [""] * 17 + ["21200 - test"]
            with zipfile.ZipFile(path, "w") as archive:
                archive.writestr(path.stem + ".csv", ",".join(header) + "\n" + ",".join(row))
            if i == 1:
                with self.assertRaisesRegex(ValueError, "missing"):
                    r.companies(self.folder, "2026-12-12", set(), {}, [])
        selected, statuses = r.companies(self.folder, "2026-12-12", set(), {}, [])
        self.assertEqual(selected, {"00000001": ("ALPHA", "Active", ["21200"])})
        self.assertEqual(statuses, {"Active": 1, "Liquidation": 1})

    def test_export_total(self):
        path = self.folder / "wda.xlsx"
        rows = [["a"], ["b"], ["c"], ["Total Records: 2,  Sat Dec 12 2:00:22 GMT 2026"],
                ["Authorisation Number", "Authorisation Holder", "Site Details", "Authorisation Date"],
                ["UK WDA(H) 01", "Alpha", "● site", "01/01/2026"]]
        xml = "".join("<row>" + "".join(f"<c><v>{s}</v></c>" for s in row) + "</row>"
                      for row in rows)
        with zipfile.ZipFile(path, "w") as archive:
            archive.writestr("xl/sharedStrings.xml", "<sst/>")
            archive.writestr("xl/worksheets/sheet1.xml", f"<sheet>{xml}</sheet>")
        with self.assertRaisesRegex(ValueError, "incomplete"):
            r.export(path)

    def test_site_fields_and_explicit_gap(self):
        header = ["LICENCE_NUMBER", "ORGANIZATION_NAME", "COMPANY_ADDRESS", "SITE_ID",
                  "SITE_NAME", "SITE_ADDRESS", "Third Party Site"]
        spec = {"url": "https://assets.publishing.service.gov.uk/media/test", "date": "2026-12-04"}
        meta = {"wda": spec, "mansa": spec, "ms": None}
        for kind in ("mia", "wda"):
            (self.folder / (kind + ".xlsx")).touch()
        for kind, cat in [("wda", r.WDA), ("mansa", "MANSA")]:
            r.write_csv(self.folder / (kind + ".csv"), header,
                        [[cat + " 01", "Holder", "", "007", "Other", "", "Yes"], []])
        with patch.object(r, "export", side_effect=[
                ("2026-12-12", [["UK MIA 01", "Holder", "● site", "Human", "01/01/2026"]]),
                ("2026-12-12", [["UK WDA(H) 01", "Holder", "● site", "01/01/2026"]])]):
            rows = r.licences(self.folder, meta, [])
        self.assertEqual(rows[2][2:6], ("HOLDER", "wda-sites", "007", "Yes"))
        self.assertEqual(rows[3][1], "MANSA")

    def test_changes_and_staleness(self):
        self.assertEqual(r.freshness([{"date": "2026-10-01", "name": "missing month"}],
                                     date(2026, 12, 13)), ["missing month"])
        changes = list(r.compare({"a": [1], "b": [2]}, {"a": [3], "c": [4]}))
        self.assertEqual(changes, [["a", "[1]", "[3]"], ["b", "[2]", "null"], ["c", "null", "[4]"]])
        (self.folder / "manifest.json").write_text('{"counts":{"candidates":2,"pending":2}}')
        r.write_csv(self.folder / "review.csv", ["id", "state"], [["a", "pending"]])
        with self.assertRaisesRegex(ValueError, "incomplete"):
            r.read_baseline(self.folder, ["id", "state"])


class Snapshot(unittest.TestCase):
    def test_evidence(self):
        manifest = json.loads((r.HERE / "manifest.json").read_bytes())
        with (r.HERE / "review.csv").open(encoding="utf8", newline="") as stream:
            rows = list(csv.DictReader(stream))
        self.assertEqual(len(rows), len({x["id"] for x in rows}))
        counts = Counter(x["decision"] for x in rows)
        self.assertEqual(dict(counts, candidates=len(rows)), manifest["counts"])
        self.assertEqual({x["id"] for x in rows if x["decision"] == "included"},
                         {"ch-00711851", "ch-02723534"})
        numbers = [x["mhra_number"] for x in rows if x["mhra_number"]]
        self.assertEqual(len(numbers), len(set(numbers)))
        self.assertEqual(sum(bool(x["sic"]) for x in rows), manifest["sic_statuses"]["Active"])
        self.assertEqual(sum(bool(x["sic"] and x["mhra_number"]) for x in rows),
                         manifest["reconciliation"]["sic_overlap"])
        for x in rows:
            self.assertRegex(x["id"], r"^(ch-[A-Z0-9]{8}|mhra-\d+|missing-[a-f0-9]{16})$")
            self.assertEqual(bool(x["exception"]), x["decision"] == "unresolved")
            if x["decision"] == "excluded":
                self.assertEqual((x["categories"], x["sic"]), (r.WDA, ""))
        for source in manifest["sources"]:
            self.assertRegex(source["sha256"], r"^[0-9a-f]{64}$")
            self.assertGreater(source["rows"], 0)
        self.assertEqual(manifest["stale_sources"], [])


if __name__ == "__main__":
    unittest.main()
