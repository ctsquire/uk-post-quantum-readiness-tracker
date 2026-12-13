"""Run with python -B -m unittest discover -s registers/education."""

from collections import Counter
from datetime import date
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from zipfile import ZipFile

import refresh as app
from sources import england, northern_ireland


class EducationTests(unittest.TestCase):
    def setUp(self):
        self.rows = app.read_csv(app.HERE / "evidence.csv")
        self.reviews = app.read_csv(app.HERE / "review.csv")
        self.meta = json.loads((app.HERE / "manifest.json").read_text(encoding="utf-8"))

    def test_manifest(self):
        self.assertEqual((self.meta["schema_version"], self.meta["sector"]), (1, "education"))
        self.assertEqual(app.counts(self.rows), self.meta["counts"])
        self.assertEqual(sum(self.meta["counts"][s] for s in app.STATES),
                         self.meta["counts"]["candidates"])
        self.assertEqual(Counter(r["role"] for r in self.rows), self.meta["memberships"])
        for source in self.meta["sources"]:
            self.assertRegex(source["sha256"], r"^[0-9a-f]{64}$")
            self.assertLessEqual(source["retrieved"], self.meta["as_of"])
        for name in ("review", "evidence"):
            self.assertEqual(app.text_digest(app.HERE / f"{name}.csv"), self.meta[f"{name}_sha256"])

    def test_replay_review_from_compact_evidence(self):
        reviewed = {(r["role"], r["name"]) for r in self.reviews}
        index = {r["id"]: r["index_name"] for r in self.reviews if r["index_name"]}
        records = []
        for r in self.rows:
            record = {k: v for k, v in r.items() if k not in {"id", "status", "tracker_id", "basis"}}
            if (r["role"], r["name"]) not in reviewed:
                self.assertIn(r["role"], {"ofs", "s18", "s22"})
                record["number"] = r["id"]
            records.append(record)
        self.assertEqual(app.reconcile(records, self.reviews, index, app.directory()), self.rows)
        self.assertEqual({r["id"]: r["tracker_id"] for r in self.rows if r["status"] == "included"},
                         {"10031982": "02609100", "10039956": "07933838"})

    def test_overlap_and_awards(self):
        roles = {r["role"] for r in self.rows if r["id"] == "10007773"}
        self.assertEqual(roles, {"ofs", "sfc", "ni-recognised", "wales-recognised"})
        by_id = {r["id"]: r["status"] for r in self.rows}
        self.assertEqual(by_id["ni-ptfi"], "excluded")
        self.assertEqual(by_id["ni-union"], "pending")
        self.assertEqual(by_id["ni-qubisc"], "pending")
        self.assertEqual(by_id["ni-leadership"], "pending")
        self.assertTrue(all(not r["tracker_id"] for r in self.rows
                            if r["id"] in {"ni-qubisc", "ni-leadership"}))
        self.assertEqual(by_id["10038772"], "excluded")

    def test_centre_without_operator_evidence_remains_unresolved(self):
        record = dict(name="An unnamed centre", role="ni-listed")
        review = dict(record, id="ni-centre", index_name="", basis="uncertain")
        rows = app.reconcile([record], [review], {}, {})
        self.assertEqual(rows[0]["status"], "unresolved")
        self.assertEqual(rows[0]["tracker_id"], "")

    def test_names_do_not_merge_providers(self):
        row = dict(number="00000001", role="ofs", name="A", trading="B", embedded="C")
        other = dict(row, number="00000002")
        result = app.reconcile([row, other], [], {}, {})
        self.assertEqual([r["id"] for r in result], ["00000001", "00000002"])
        self.assertEqual(app.counts(result)["pending"], 2)
        for bad in (row, dict(row, role="s22"), dict(row, number="123")):
            with self.assertRaises(ValueError):
                app.reconcile([row, bad], [], {}, {})

    def test_changed_name_or_index_requires_review(self):
        row = dict(name="A", role="sfc")
        review = dict(row, id="10000001", index_name="The A", basis="provider")
        for reviews, index in (([], {}), ([review], {"10000001": "The B"}),
                               ([review, review], {})):
            with self.assertRaises(ValueError):
                app.reconcile([row], reviews, index, {})

    def test_monthly_changes(self):
        a, b, c = self.rows[:3]
        self.assertEqual(app.compare([a, b], [dict(a, name="New name"), c]),
                         {"added": [c["id"]], "removed": [b["id"]], "changed": [a["id"]]})
        self.assertEqual(app.compare([a], [a, dict(a, role="sfc")])["changed"], [a["id"]])

    def test_input_failures(self):
        with TemporaryDirectory() as tmp:
            raw = Path(tmp)
            with self.assertRaisesRegex(ValueError, "Missing input"):
                app.build(raw, raw / "out", date.fromisoformat(self.meta["as_of"]), app.HERE)
            self.assertFalse((raw / "out").exists())
            page = raw / "ni"
            page.write_text("missing list", encoding="utf-8")
            with self.assertRaises(ValueError):
                list(northern_ireland(page))

    def test_canonical_repository_hash(self):
        with TemporaryDirectory() as tmp:
            path = Path(tmp) / "test"
            path.write_bytes(b"abc\r\n")
            raw, canonical = app.digest(path), app.text_digest(path)
            path.write_bytes(b"abc\n")
            self.assertNotEqual(raw, app.digest(path))
            self.assertEqual(canonical, app.text_digest(path))

    def test_xlsx_cached_values_and_aliases(self):
        with TemporaryDirectory() as tmp:
            path = Path(tmp) / "fixture.xlsx"
            with ZipFile(path, "w") as book:
                book.writestr("xl/workbook.xml", '<workbook xmlns:r="rel"><sheets>'
                              '<sheet name="Register" r:id="a"/></sheets></workbook>')
                book.writestr("xl/_rels/workbook.xml.rels", '<rels><rel Id="a" Target="r.xml"/></rels>')
                book.writestr("xl/sharedStrings.xml", "<sst><si><t>Provider</t></si></sst>")
                book.writestr("xl/r.xml", """<sheet>
                    <row><c r="A1"><v>Register</v></c></row>
                    <row><c r="A2"><v>Note</v></c></row>
                    <row><c r="A3"><v>legal name</v></c><c r="B3"><v>Embedded</v></c>
                    <c r="C3"><v>trading</v></c><c r="D3"><v>UKPRN</v></c>
                    <c r="I3"><v>Category</v></c><c r="N3"><v>degree awarding</v></c></row>
                    <row><c r="A4" t="s"><v>0</v></c><c r="B4"><v>Campus</v></c>
                    <c r="C4"><v>Brand 1&#10;Brand 2</v></c><c r="D4"><v>00000001</v></c>
                    <c r="I4"><v>Approved</v></c></row></sheet>""")
            row = next(england(path))
            self.assertEqual((row["name"], row["number"], row["embedded"], row["trading"]),
                             ("Provider", "00000001", "Campus", "Brand 1 | Brand 2"))
