"""Offline checks for the 12 December 2026 administrative lists."""
from collections import Counter
from datetime import date
import json
from pathlib import Path
import unittest


DATA = Path(__file__).resolve().parents[1] / "data"
HEALTH = "nhs-trusts"
GOV = "central-government"
UK = "United Kingdom"
SOURCES = {
    "England": "https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations?PrimaryRoleId=RO197&Status=Active&Limit=1000",
    "Scotland": "https://www.gov.scot/publications/national-public-bodies-directory/pages/health-bodies/",
    "Wales": "https://www.gov.wales/nhs-wales-health-boards-and-trusts",
    "Northern Ireland": "https://www.nidirect.gov.uk/contacts/health-and-social-care-trusts",
    UK: "https://www.gov.uk/api/organisations",
}


def read(path):
    return json.loads((DATA / path).read_text(encoding="utf-8"))


class HealthTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.cohorts = read("coverage/health.json")["cohorts"]

    def test_population_by_jurisdiction_and_type(self):
        # Assessed, pending, excluded. Exclusions never contribute to eligibility.
        expected = {
            (HEALTH, "England", "NHS trusts without foundation status"): (61, 0, 29),
            (HEALTH, "England", "NHS foundation trusts"): (138, 0, 16),
            (HEALTH, "Scotland", "Territorial NHS boards"): (0, 14, 0),
            (HEALTH, "Scotland", "National health bodies"): (0, 8, 2),
            (HEALTH, "Wales", "Local health boards"): (0, 7, 0),
            (HEALTH, "Wales", "NHS trusts"): (0, 3, 0),
            (HEALTH, "Wales", "Special health authorities"): (0, 2, 1),
            (HEALTH, "Northern Ireland", "Health and Social Care trusts"): (0, 6, 0),
            (GOV, UK, "Ministerial departments"): (23, 0, 33),
            (GOV, UK, "Non-ministerial departments"): (11, 9, 4),
            (GOV, "Scotland", "Devolved government"): (0, 1, 0),
            (GOV, "Wales", "Devolved government"): (0, 1, 0),
            (GOV, "Northern Ireland", "Devolved government"): (0, 1, 0),
        }
        seen = set()
        for c in self.cohorts:
            key = c["sector"], c["nation"], c["scope"]
            self.assertEqual(c["source"], SOURCES[UK if c["sector"] == GOV else c["nation"]])
            self.assertEqual(c["as_of"], "2026-12-12")
            self.assertIs(c["complete"], True)
            counts = Counter(m["status"] for m in c["members"])
            self.assertEqual(tuple(counts[s] for s in ("assessed", "pending", "excluded")), expected.pop(key))
            for m in c["members"]:
                self.assertNotIn(m["id"], seen)
                seen.add(m["id"])
                self.assertEqual("tracker_id" in m, m["status"] == "assessed")
                if m["status"] == "excluded":
                    self.assertTrue(m["reason"].strip())
                if m["status"] == "pending":
                    self.assertIn("pending", c["note"].lower())
                self.assertIn(m["status"], {"assessed", "pending", "excluded"})
        self.assertFalse(expected)

    def test_all_assessed_records_match_the_original_register_once(self):
        for sector in (HEALTH, GOV):
            register = read(f"organisations/{sector}.json")["organisations"]
            expected = {}
            for org in register:
                source_id = org["register"]["identifier"]
                key = "ods-" + source_id.removeprefix("ODS ").lower() if sector == HEALTH else "govuk-" + source_id
                expected[key] = (org["id"], org["name"])
            actual = {
                m["id"]: (m["tracker_id"], m["name"])
                for c in self.cohorts if c["sector"] == sector
                for m in c["members"] if m["status"] == "assessed"
            }
            self.assertEqual(len(expected), len(register))
            self.assertEqual(actual, expected)

    def test_ods_cross_border_and_legal_end_rules(self):
        welsh = {"ods-rqf", "ods-ryt", "ods-rt4"}
        ods = set()
        for c in self.cohorts:
            for m in c["members"]:
                if not m["id"].startswith("ods-"):
                    continue
                ods.add(m["id"])
                if m["id"] in welsh:
                    self.assertEqual((c["nation"], c["scope"], m["status"]), ("Wales", "NHS trusts", "pending"))
                    continue
                self.assertEqual(c["nation"], "England")
                self.assertEqual(c["scope"] == "NHS foundation trusts", m["name"].endswith("Foundation Trust"))
                if m["status"] == "excluded":
                    end = m["reason"].removeprefix("ODS legal end date ").removesuffix(".")
                    self.assertLessEqual(date.fromisoformat(end), date.fromisoformat(c["as_of"]))
        self.assertEqual(len(ods), 247)
        self.assertTrue(welsh <= ods)

    def test_government_offices_and_executives_are_distinct(self):
        entries = {m["id"]: (c["nation"], m["status"]) for c in self.cohorts
                   if c["sector"] == GOV for m in c["members"]}
        for nation, slug, office in (
            ("Scotland", "the-scottish-government", "scotland-office"),
            ("Wales", "welsh-government", "wales-office"),
            ("Northern Ireland", "northern-ireland-executive", "northern-ireland-office"),
        ):
            self.assertEqual(entries["govuk-" + slug], (nation, "pending"))
            self.assertEqual(entries["govuk-" + office], (UK, "assessed"))
        exempt = {key.removeprefix("govuk-") for key, pair in entries.items() if pair == (UK, "pending")}
        self.assertEqual(exempt, {
            "crown-prosecution-service", "national-crime-agency", "nsandi", "office-of-rail-and-road",
            "ofgem", "the-water-services-regulation-authority", "supreme-court-of-the-united-kingdom",
            "the-national-archives", "uk-statistics-authority",
        })


if __name__ == "__main__":
    unittest.main()
