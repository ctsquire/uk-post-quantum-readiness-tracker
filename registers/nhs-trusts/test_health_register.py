"""Offline register reconciliation and simulated monthly checks."""

from collections import Counter
from datetime import date
from importlib.util import module_from_spec, spec_from_file_location
import json
from pathlib import Path
import unittest

spec = spec_from_file_location("health_refresh", Path(__file__).with_name("refresh.py"))
r = module_from_spec(spec)
spec.loader.exec_module(r)
TODAY = date(2026, 12, 13)


def listing(code="R01"):
    return dict(OrgId=code, Name="EXAMPLE NHS TRUST", PrimaryRoleId="RO197", Status="Active")


def detail(code):
    return dict(OrgId=dict(extension=code), Name="EXAMPLE NHS TRUST", Status="Active",
                GeoLoc=dict(Location=dict(Country="ENGLAND")),
                Date=[dict(Type="Operational", End="2025-10-10")],
                Roles=dict(Role=[dict(id="RO197", primaryRole=True, Status="Active"),
                                 dict(id="RO57", Status="Inactive")]))


class HealthRegister(unittest.TestCase):
    def setUp(self):
        self.as_of, self.rows, self.expected = r.snapshot()
        self.facts = self.expected[r.ODS]
        self.cohorts = [c for c in r.read_json(r.ROOT / "data/coverage/health.json")["cohorts"]
                        if c["sector"] == "nhs-trusts"]
        self.orgs = r.read_json(r.ROOT / "data/organisations/nhs-trusts.json")["organisations"]

    def reconcile(self):
        return r.reconcile(self.cohorts, self.orgs, self.facts, TODAY)

    def test_reviewed_population_and_sources(self):
        self.assertEqual(self.as_of, TODAY)
        self.assertEqual(len({row[0] for row in self.rows}), 287)
        self.assertEqual(Counter(row[4] for row in self.rows),
                         dict(included=199, pending=40, excluded=48))
        self.assertEqual({s: len(rows) for s, rows in self.expected.items()},
                         {r.ODS: 247, r.SCOT: 22, r.WALES: 13, r.NI: 6})
        counts = Counter((row[2], row[4]) for row in self.rows)
        self.assertEqual(counts, {
            (r.ENGLISH, "included"): 61, (r.ENGLISH, "excluded"): 29,
            (r.FOUNDATION, "included"): 138, (r.FOUNDATION, "excluded"): 16,
            (r.TERRITORIAL, "pending"): 14, (r.NATIONAL, "pending"): 8,
            (r.NATIONAL, "excluded"): 2, (r.BOARDS, "pending"): 7,
            (r.ODS, "pending"): 3, (r.SPECIAL, "pending"): 2,
            (r.SPECIAL, "excluded"): 1, (r.HSC, "pending"): 6,
        })

    def test_boundaries(self):
        rows = {row[0]: row for row in self.rows}
        self.assertEqual({key for key, _, country, *_ in self.facts if country == "WALES"},
                         {"ods-rqf", "ods-rt4", "ods-ryt"})
        for key in r.WELSH_CODES:
            self.assertEqual(rows[key][1:3], ("Wales", r.ODS))
        for key in ("scot-mwc", "scot-psds"):
            self.assertEqual(rows[key][2:5:2], (r.NATIONAL, "pending"))
        self.assertEqual(rows["hsc-nias"][2:5:2], (r.HSC, "pending"))
        for key in ("scot-nss", "scot-nes", "wales-nwssp"):
            self.assertEqual(rows[key][4], "excluded")
        self.assertEqual(r.review.fingerprint(self.expected[r.SCOT]),
                         "90c5fd82f815362b492dfbceb4c924977aa4c85aa71b2c04bf40f887a486bed4")

    def test_duplicate_candidates_codes_and_links_fail_closed(self):
        self.orgs.append(self.orgs[0])
        with self.assertRaisesRegex(ValueError, "duplicate register"):
            self.reconcile()
        self.orgs.pop()
        self.facts.append(self.facts[0])
        with self.assertRaisesRegex(ValueError, "duplicate ODS"):
            self.reconcile()
        self.facts.pop()
        members = self.cohorts[0]["members"]
        members.append(members[0])
        with self.assertRaisesRegex(ValueError, "duplicate candidate"):
            self.reconcile()

    def test_unmatched_assessment_or_altered_role_fails(self):
        org = self.orgs.pop()
        with self.assertRaises(ValueError):
            self.reconcile()
        self.orgs.append(org)
        key, name, country, active, end = self.facts[0]
        self.facts[0] = key, name, country, not active, end
        with self.assertRaisesRegex(ValueError, "RO57"):
            self.reconcile()

    def test_legal_end_inclusive_and_active_role_only(self):
        org = detail("R01")
        fact = r.ods_fact(listing(), org)
        self.assertEqual(fact, ("ods-r01", "EXAMPLE NHS TRUST", "ENGLAND", False, ""))
        org["Roles"]["Role"][1]["Status"] = "Active"
        org["Date"].append(dict(Type="Legal", End="2026-12-13"))
        fact = r.ods_fact(listing(), org)
        self.assertTrue(fact[3])
        self.assertEqual(r.decision(fact[0], fact, None, date(2026, 12, 12)), "pending")
        self.assertEqual(r.decision(fact[0], fact, None, TODAY), "excluded")
        self.assertEqual(r.decision(fact[0], fact, None, date(2026, 12, 14)), "excluded")
        org["Date"].append(dict(Type="Legal", End="2026-12-14"))
        with self.assertRaises(ValueError):
            r.ods_fact(listing(), org)

    def test_invalid_list_or_mislinked_detail(self):
        for rows in ([], [listing()] * 1000, [listing()] * 2, [listing("../invalid")],
                     [dict(listing(), Status="Inactive")], [dict(listing(), PrimaryRoleId="RO57")]):
            with self.assertRaises(ValueError):
                r.ods_rows(json.dumps(dict(Organisations=rows)), detail)
        with self.assertRaises(ValueError):
            r.ods_fact(listing(), detail("R02"))
        org = detail("R01")
        org["GeoLoc"]["Location"]["Country"] = "WALES"
        fact = r.ods_fact(listing(), org)
        self.assertEqual(r.decision(fact[0], fact, None, TODAY), "unresolved")

    def test_directory_repetitions_and_drift(self):
        with self.assertRaises(ValueError):
            r.directory(r.WALES, '<span class="from-area">A</span><span class="from-area">B</span>')
        self.assertEqual(r.directory(r.WALES, '<span class="from-area">Board A</span>' * 2),
                         ["Board A"])
        with self.assertRaises(ValueError):
            r.directory(r.SCOT, "<h3>Board A</h3>" * 2)
        result = r.compare(["A", "B"], ["B", "C"])
        self.assertEqual((result["status"], result["added"], result["removed"]),
                         ("changed", ["C"], ["A"]))

    def test_unavailable_source_is_not_a_removal(self):
        def fetch(url):
            if url == r.review.SOURCES[r.SCOT]:
                raise TimeoutError()
            return json.dumps(dict(Organisations=[listing()]))

        expected = {r.SCOT: ["Board A"], r.ODS: [r.ods_fact(listing(), detail("R01"))]}
        result = r.live(expected, fetch, detail)
        self.assertEqual(result[r.SCOT], dict(status="unavailable", error="TimeoutError"))
        self.assertEqual(result[r.ODS]["status"], "matched")

    def test_truncated_lists_are_unavailable(self):
        def partial(url):
            if url == r.review.SOURCES[r.SCOT]:
                return "<h3>Board A</h3>"
            return json.dumps(dict(Organisations=[listing()]))

        result = r.live(self.expected, partial, detail)
        for source in (r.SCOT, r.ODS):
            self.assertEqual(result[source]["status"], "unavailable")
            self.assertNotIn("removed", result[source])


if __name__ == "__main__":
    unittest.main()
