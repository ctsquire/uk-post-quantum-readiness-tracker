"""Offline checks for national administrative coverage and change detection."""

from collections import Counter
import json
import unittest

from scripts import review_councils as review


class CouncilSnapshot(unittest.TestCase):
    def test_reconciliation(self):
        snapshot = json.loads(review.SNAPSHOT.read_bytes())
        counts = {
            "England": {"excluded": 62, "pending": 281, "website": 36},
            "Scotland": {"pending": 32},
            "Wales": {"pending": 22},
            "Northern Ireland": {"pending": 11},
        }
        self.assertEqual(snapshot["schema_version"], 1)
        self.assertCountEqual([c["nation"] for c in snapshot["cohorts"]], counts.keys())
        ids, eligible, tracked = set(), set(), {}
        exclusions = Counter()
        for cohort in snapshot["cohorts"]:
            nation = cohort["nation"]
            self.assertEqual(cohort["sector"], "local-government")
            self.assertEqual(cohort["as_of"], "2026-12-12")
            self.assertEqual(cohort["scope"], review.SCOPES[nation])
            self.assertEqual(cohort["source"], review.SOURCES[nation])
            self.assertIs(cohort["complete"], True)
            self.assertIn("Pending", cohort["note"])
            rows = cohort["members"]
            self.assertEqual(Counter(m["status"] for m in rows), counts[nation])
            for m in rows:
                key = m["id"]
                pattern = r"^planning:[1-9][0-9]*$" if nation == "England" else rf"^gss:{nation[0]}[0-9]{{8}}$"
                self.assertRegex(key, pattern)
                self.assertNotIn(key, ids)
                ids.add(key)
                fields = {"name", "status", "id"}
                self.assertTrue(m["name"].strip() and m["name"].isprintable())
                if m["status"] == "excluded":
                    fields.add("reason")
                    exclusions[m["reason"].split()[0]] += 1
                else:
                    self.assertNotIn(m["name"], eligible)
                    eligible.add(m["name"])
                if m["status"] == "website":
                    fields.add("tracker_id")
                    self.assertEqual(m["tracker_id"], key)
                    tracked[key] = m["name"]
                self.assertEqual(set(m), fields)
        self.assertEqual(exclusions, {"Ended": 50, "Combined": 11, "Regional": 1})
        self.assertEqual(tracked, review.websites())
        self.assertEqual(len(eligible), 382)
        for name in ("City of London Corporation", "Council of the Isles of Scilly",
                     "Surrey County Council", "Guildford Borough Council"):
            self.assertIn(name, eligible)

    def test_effective_dates(self):
        def reason(start="", end=""):
            return review.check_dates({"start-date": start, "end-date": end}, "2026-12-12")

        self.assertFalse(reason())
        self.assertFalse(reason("2026-12-12", "2026-12-13"))
        self.assertTrue(reason(end="2026-12-12"))
        self.assertTrue(reason("2026-12-13"))
        with self.assertRaises(ValueError):
            reason("2025-09-12", "2025-09-11")
        with self.assertRaises(ValueError):
            reason("2026-02-29")

    def test_reject_partial_registers(self):
        with self.assertRaisesRegex(ValueError, "Incomplete Planning"):
            review.england({"entities": [], "count": 379}, {}, "2026-12-12", {})
        with self.assertRaisesRegex(ValueError, "Incomplete ONS"):
            review.areas({"exceededTransferLimit": True})

    def test_national_directory_changes(self):
        cases = [
            ("Scotland", "S12000013", "Na h-Eileanan Siar",
             '<option data-id="x">Comhairle nan Eilean Siar</option>'),
            ("Wales", "W06000011", "Swansea", "<h2>City and County of Swansea</h2>"),
            ("Northern Ireland", "N09000003", "Belfast",
             '<div class="views-field-title"><a href="https://example.test">Belfast City Council</a></div>'),
        ]
        for nation, code, area, html in cases:
            with self.subTest(nation=nation):
                codes = {code: area}
                row, = review.devolved(nation, html, codes)
                self.assertEqual(row["id"], f"gss:{code}")
                self.assertEqual(row["status"], "pending")
                for changed in ("", html * 2, html.replace("</", " renamed</", 1)):
                    with self.assertRaisesRegex(ValueError, "unmatched"):
                        review.devolved(nation, changed, codes)


if __name__ == "__main__":
    unittest.main()
