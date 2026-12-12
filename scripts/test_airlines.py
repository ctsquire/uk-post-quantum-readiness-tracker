"""Check the reviewed CAA snapshot and its directory link without network access."""

from collections import Counter
from hashlib import sha256
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]
SOURCE = "https://www.caa.co.uk/commercial-industry/airlines/licensing/licence-types/airline-licence-holders/"
DATA = json.loads((ROOT / "data/coverage/airlines.json").read_text(encoding="utf-8"))
COHORT, SAMPLE = DATA["cohorts"]
HOLDERS = COHORT["members"]


class AirlineReview(unittest.TestCase):
    def test_source_boundary(self):
        self.assertEqual(DATA["schema_version"], 1)
        self.assertEqual(COHORT["sector"], "transport")
        self.assertEqual(COHORT["nation"], "United Kingdom")
        self.assertEqual(COHORT["as_of"], "2026-12-12")
        self.assertEqual(COHORT["source"], SOURCE)
        self.assertIs(COHORT["complete"], True)
        self.assertEqual(len(HOLDERS), len({m["id"] for m in HOLDERS}))
        self.assertEqual(Counter(m["status"] for m in HOLDERS),
                         {"website": 1, "pending": 85, "excluded": 1})
        self.assertEqual([m["name"] for m in HOLDERS if m["status"] == "excluded"],
                         ["Aurigny Air Services Limited"])

    def test_operating_licences(self):
        # Pin each reviewed set independently of the order of headings on the page.
        for category, count, digest in [
            ("Type A", 22, "fd24fc40ec2f745a375f5490fafe4a574062bbde3c2881d3dbef6524dc770c3c"),
            ("Type B", 64, "2d71ae1ffec96d6d2037a14fb636a3de254b3d34ef74d22aacfd8ae53abb76d6"),
        ]:
            rows = [m for m in HOLDERS if m["reason"].startswith(category + ".")]
            self.assertEqual(len(rows), count)
            records = sorted(f"{m['id']}\t{m['name']}\n" for m in rows)
            self.assertEqual(sha256("".join(records).encode()).hexdigest(), digest, category)
            for row in rows:
                self.assertRegex(row["id"], r"^ch-(?:[a-z]{2}|[0-9]{2})[0-9]{6}$")
                self.assertNotEqual(row["status"], "excluded")

    def test_transport_links(self):
        directory = json.loads((ROOT / "internal/dashboard/directory.json").read_text(encoding="utf-8"))
        transport = {d["number"]: d["name"] for d in directory if d["sector"] == "transport"}
        links = {}
        for m in HOLDERS:
            if m["status"] == "website":
                number = m["tracker_id"]
                self.assertEqual(transport[number], m["name"])
                self.assertEqual(m["id"], "ch-" + number.lower())
                links[number] = m["name"]
            else:
                self.assertNotIn("tracker_id", m)
        self.assertEqual(links, {"01777777": "British Airways plc"})
        self.assertEqual(SAMPLE["sector"], "transport")
        self.assertEqual(SAMPLE["nation"], "United Kingdom")
        self.assertIs(SAMPLE["complete"], False)
        self.assertEqual(SAMPLE["as_of"], "2026-12-12")
        self.assertEqual(SAMPLE["source"], "https://find-and-update.company-information.service.gov.uk/company/03034606")
        self.assertEqual(transport["03034606"], "easyJet Airline Company Limited")
        self.assertEqual(SAMPLE["members"], [{
            "id": "ch-03034606", "name": transport["03034606"],
            "status": "website", "tracker_id": "03034606",
        }])
        by_id = {m["id"]: m for m in HOLDERS}
        self.assertNotIn("ch-03034606", by_id)
        self.assertEqual(by_id["ch-10886978"]["name"], "EasyJet UK Limited")
        self.assertEqual(by_id["ch-10886978"]["status"], "pending")


if __name__ == "__main__":
    unittest.main()
