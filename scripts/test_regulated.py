"""Offline checks for the 12 December 2026 review, independent of live services."""

from collections import Counter
from hashlib import sha256
import json
from pathlib import Path
import re
import unittest
from urllib.parse import urlsplit


ROOT = Path(__file__).resolve().parents[1]
DIRECTORY = json.loads((ROOT / "internal/dashboard/directory.json").read_text(encoding="utf-8"))
DATA = json.loads((ROOT / "data/coverage/regulated.json").read_text(encoding="utf-8"))
COHORTS = {c["nation"]: c for c in DATA["cohorts"]}


class RegulatedReview(unittest.TestCase):
    def test_dated_sources(self):
        self.assertEqual(DATA["schema_version"], 1)
        expected = {
            "United Kingdom": ("insurance", "2026-12-01", "www.bankofengland.co.uk", True),
            "Great Britain": ("energy-utilities", "2026-09-30", "www.ofgem.gov.uk", False),
            "Northern Ireland": ("energy-utilities", "2026-12-12", "www.uregni.gov.uk", True),
        }
        self.assertCountEqual([c["nation"] for c in DATA["cohorts"]], expected.keys())
        for nation, (sector, date, host, complete) in expected.items():
            c = COHORTS[nation]
            self.assertEqual((c["sector"], c["as_of"]), (sector, date))
            self.assertIs(c["complete"], complete)
            self.assertTrue(c["scope"].strip() and c["note"].strip())
            source = urlsplit(c["source"])
            self.assertEqual((source.scheme, source.netloc), ("https", host))
            self.assertIn(c["source"], (ROOT / "docs/coverage-regulated.md").read_text(encoding="utf-8"))

    def test_reviewed_identities(self):
        # Pin each reviewed set independently of JSON formatting and source row order.
        expected = {
            "United Kingdom": "47ca9c98d51d56035b77edabfedf56d7bfdbdb7152e27ca4679cd1d18cef45b1",
            "Great Britain": "ff6c2500db193c4b95961c9acc76e5e760f368b4ace6c9c631c3a9256149e30e",
            "Northern Ireland": "31ab67f5fb1ba1d2c9e578b8dfb79c5b9980e7456ccf50e0b0523eb9bff9aa56",
        }
        for nation, digest in expected.items():
            members = COHORTS[nation]["members"]
            self.assertEqual(len({m["id"] for m in members}), len(members))
            records = sorted(f"{m['id']}\t{m['name']}\t{m['status']}\n" for m in members)
            self.assertEqual(sha256("".join(records).encode()).hexdigest(), digest, nation)

    def test_directory_links(self):
        links = {}
        for cohort in COHORTS.values():
            for m in cohort["members"]:
                if m["status"] != "website":
                    self.assertNotIn("tracker_id", m)
                    continue
                number = m["tracker_id"]
                entries = [d for d in DIRECTORY if d.get("number") == number]
                self.assertEqual(len(entries), 1)
                self.assertEqual(entries[0]["sector"], cohort["sector"])
                name = re.sub(r" ltd\.$", " limited", m["name"].casefold())
                self.assertEqual(entries[0]["name"].casefold(), name)
                links[m["id"]] = number
        self.assertEqual(links, {
            "pra-121849": "00084638", "pra-202153": "SC002116",
            "ch-02228297": "02228297", "ch-09263424": "09263424",
        })

    def test_insurer_sections(self):
        firms = COHORTS["United Kingdom"]["members"]
        self.assertEqual(Counter(m["status"] for m in firms),
                         {"website": 2, "pending": 270, "excluded": 225})
        self.assertEqual(Counter(m["reason"] for m in firms if m["status"] == "excluded"), {
            "UK branch of an overseas insurer.": 123,
            "Gibraltar insurer with branch or service rights.": 54,
            "EEA branch in supervised run-off.": 45,
            "Risk transformation vehicle.": 3,
        })

    def test_supplier_populations(self):
        gb = COHORTS["Great Britain"]["members"]
        ni = COHORTS["Northern Ireland"]["members"]
        self.assertEqual(Counter(m["status"] for m in gb), {"website": 2, "pending": 104})
        self.assertEqual(Counter(m["status"] for m in ni), {"pending": 20})
        gb_ids = {m["id"] for m in gb}
        ni_ids = {m["id"] for m in ni}
        self.assertEqual(gb_ids & ni_ids, {"de-hrb37885"})
        self.assertEqual(len(gb_ids | ni_ids), 125)
        self.assertEqual({m["id"] for m in ni if "Go Power" in m.get("reason", "")},
                         {"ch-ni031142", "ch-ni608111"})

    def test_original_council_decisions(self):
        review = (ROOT / "docs/council-assessment-review.md").read_text(encoding="utf-8")
        rows = [line for line in review.splitlines() if line.startswith("| [")]
        self.assertEqual(len(rows), 36)
        ids = set()
        for row in rows:
            authority = int(re.search(r"https://www.planning.data.gov.uk/entity/(\d+)\)", row)[1])
            ids.add(authority)
            entries = [d for d in DIRECTORY if d.get("planningID") == authority]
            self.assertEqual(len(entries), 1)
            self.assertEqual(entries[0]["sector"], "local-government")
            self.assertIn(f"[{entries[0]['name']}]", row)
            self.assertIn(f"[{urlsplit(entries[0]['source']).hostname}](https://www.gov.uk/find-local-council/", row)
            self.assertIn("| Website only", row)
            self.assertEqual("(address differs)" in row, authority in {202, 242, 325, 373})
        self.assertEqual(len(ids), 36)


if __name__ == "__main__":
    unittest.main()
