"""Run with python -B -m unittest discover -s registers/commodity-trading."""
import csv
import io
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

import build
import review


DAY = "2026-12-12"
AS_OF = "2026-12-13"
HEADER = ["Registration Code", "Name of Market Participant", "Person Type", "Country of Residence"]
PERSON = ["OFG0000001", "PRIVATE", "Natural Person", "United Kingdom"]
LEGAL = ["A0000001X.UK", "EXAMPLE LTD", "Legal Person", "England"]


def workbook(path, *rows):
    strings, xml = [], []
    for i, row in enumerate((HEADER, *rows), 1):
        cells = []
        for col, value in zip("ABCD", row):
            cells.append(f'<c r="{col}{i}" t="s"><v>{len(strings)}</v></c>')
            strings.append(f"<si><t>{value}</t></si>")
        xml.append("<row>" + "".join(cells) + "</row>")
    with ZipFile(path / "ofgem.xlsx", "w") as z:
        z.writestr("xl/sharedStrings.xml", "<sst>" + "".join(strings) + "</sst>")
        z.writestr("xl/worksheets/sheet1.xml",
                   "<worksheet><sheetData>" + "".join(xml) + "</sheetData></worksheet>")


def row(number, codes, status="Active", name="Example Ltd"):
    fields = [""] * 30
    fields[0], fields[1], fields[11] = name, number, status
    for i, code in enumerate(codes):
        fields[26+i] = code
    return fields


def companies(path, *rows, total=1):
    h = row("CompanyNumber", [f"SICCode.SicText_{i}" for i in range(1, 5)], "CompanyStatus", "CompanyName")
    stream = io.StringIO(newline="")
    csv.writer(stream).writerows((h, *rows))
    part = path / f"BasicCompanyData-{DAY}-part1_{total}.zip"
    with ZipFile(part, "w") as z:
        z.writestr(part.stem + ".csv", stream.getvalue())


class RegisterTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.src = Path(tmp.name)
        companies(self.src, row("00000001", ["46711", "46711", "50200", "66120 - dealing"]),
                  row("SC000002", ["66120"], "Active - Proposal to Strike off"),
                  row("00000003", ["661200"]))
        workbook(self.src, PERSON, LEGAL)

    def run_build(self, out, previous=None, as_of=AS_OF):
        return build.build(self.src, self.src / out, DAY, DAY, as_of, previous, refresh=True)

    def test_end_to_end(self):
        result = self.run_build("out")
        self.assertEqual(result["counts"], dict(candidates=3, included=0, pending=0, excluded=1, unresolved=2))
        self.assertEqual(result["multiple_selected_codes"], 1)
        self.assertEqual(result["sic_66120"], 1)
        out = self.src / "out"
        ledger = review.load(out / "ledger.json")
        self.assertEqual(ledger["ch-00000001"]["matching"], "46711 | 66120")
        self.assertEqual(ledger["remit-" + LEGAL[0]]["leads"], ["ch-00000001"])
        self.assertEqual(ledger["remit-" + LEGAL[0]]["reason"], "uk-wholesale-registration")
        for file in out.iterdir():
            contents = file.read_text(encoding="utf-8-sig")
            self.assertNotIn("PRIVATE", contents)
            self.assertNotIn(PERSON[0], contents)
        self.assertNotIn("United Kingdom", (out / "gb-remit.csv").read_text(encoding="utf-8-sig"))
        self.assertEqual((out / "companies-house.csv").read_bytes(), (out / "sic-66120.csv").read_bytes())
        self.assertEqual(review.load(out / "sources.json")["companies_house"]["matched_status_counts"],
                         {"Active": 1, "Active - Proposal to Strike off": 1})

    def test_changes_and_staleness(self):
        self.run_build("a")
        companies(self.src, row("00000001", ["66120"]), row("NI000002", ["46120"], name="=test"))
        workbook(self.src, LEGAL)
        result = self.run_build("b", self.src / "a", "2027-02-01")
        self.assertEqual(result["stale"], ["companies_house", "gb_remit"])
        diff = review.load(self.src / "b/changes.json")
        self.assertEqual(diff["added"], ["ch-NI000002"])
        self.assertEqual(len(diff["removed"]), 1)
        self.assertRegex(diff["removed"][0], "^remit-individual-[a-f0-9]{64}$")
        self.assertEqual(diff["changed"], {"ch-00000001": ["declared", "matching"]})
        self.assertIn("'=test", (self.src / "b/companies-house.csv").read_text(encoding="utf-8-sig"))
        review.save(self.src / "a/ledger.json", {})
        with self.assertRaisesRegex(ValueError, "digest"):
            self.run_build("c", self.src / "a")

    def test_exact_replay_rejects_substitute(self):
        with self.assertRaisesRegex(ValueError, "fingerprint"):
            build.build(self.src, self.src / "out", DAY, DAY, AS_OF)
        self.assertFalse((self.src / "out").exists())

    def test_missing_inputs_and_duplicates(self):
        with self.assertRaises(FileNotFoundError):
            build.read_remit(self.src / "absent.xlsx")
        workbook(self.src, LEGAL, LEGAL)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            build.read_remit(self.src / "ofgem.xlsx")
        a = row("00000001", ["66120"])
        companies(self.src, a, a)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            build.read_ch(self.src, DAY)
        companies(self.src, a, total=2)
        with self.assertRaisesRegex(ValueError, "parts"):
            build.read_ch(self.src, DAY)

    def test_split_record(self):
        a = row("SC111111", ["35230"])
        companies(self.src, a[:16], ["", *a[16:]])
        ch, _, files, _ = build.read_ch(self.src, DAY)
        self.assertIn("SC111111", ch)
        self.assertEqual(files[0]["joined_lines"], 1)
        companies(self.src, a[:16], a)
        with self.assertRaisesRegex(ValueError, "continuation"):
            build.read_ch(self.src, DAY)

    def test_empty_screen(self):
        companies(self.src, row("00000002", ["99999"]))
        with self.assertRaisesRegex(ValueError, "empty Companies House screen"):
            self.run_build("out")

    def test_residence(self):
        for country in ("England", "United KIngdom"):
            self.assertEqual(review.remit_decision("Legal Person", country)[1], "uk-wholesale-registration")
        for country in ("", "new label"):
            self.assertEqual(review.remit_decision("Legal Person", country)[1], "residence-unknown")
        self.assertEqual(review.remit_decision("Legal Person", "Jersey"), ("excluded", "overseas"))

    def test_company_reviews(self):
        reviews = review.load(build.HERE / "reviews.json")
        rows = {k: (v["name"], "", v["sic"], "") for k, v in reviews.items()}
        rows["00000000"] = rows["08177676"]
        ledger = review.classify(rows, {}, reviews, {"01170825", "00525037"})
        for number, item in reviews.items():
            self.assertIn("/company/" + number + "/filing-history/", item["url"])
            self.assertRegex(item["sha256"], r"^[a-f0-9]{64}$")
        for number, expected in {"00525037": "included", "08177676": "pending", "01170825": "excluded",
                                 "03769991": "excluded", "01850105": "excluded", "04542769": "pending",
                                 "00000000": "unresolved"}.items():
            self.assertEqual(ledger["ch-" + number]["state"], expected)
        self.assertNotIn("ch-03704235", ledger)
        self.assertEqual(review.company_decision(rows["01170825"], reviews["08177676"], True)[1],
                         "review-mismatch")

    def test_pins(self):
        report = review.load(build.HERE / "sources.json")
        manifest = review.load(build.HERE / "manifest.json")
        self.assertEqual(manifest["sources_digest"], review.fingerprint(report))
        self.assertEqual(manifest["reviews_digest"], review.fingerprint(review.load(build.HERE / "reviews.json")))
        reviews = review.load(build.HERE / "reviews.json")
        for key, record in reviews.items():
            expected, _ = review.company_decision((record["name"], "", record["sic"]), record,
                                                   key in manifest["directory"])
            self.assertEqual(manifest["review_states"][key], expected)
        counts = manifest["counts"]
        self.assertEqual(counts["candidates"], sum(counts[s] for s in review.STATES))
        self.assertEqual(counts["candidates"], sum(manifest["reasons"].values()))
        self.assertEqual(report["companies_house"]["source_rows"], 5696130)
        self.assertEqual(set(report["companies_house"]["sic"]), build.CODES)
        self.assertEqual((manifest["sic_66120"], counts["candidates"]), (2253, 20947))


if __name__ == "__main__":
    unittest.main()
