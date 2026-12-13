"""Offline reconciliation tests. No participant or web requests."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import daily_membership as dm


class DailyTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.site = Path(tmp.name)
        self.data = self.site / "data"
        self.data.mkdir()
        self.inventory = dm.ROOT / "data"
        self.folder = self.inventory / "daily"
        self.build = {"release": "test"}
        self.write("build", self.build)
        self.write("registers", dict(self.build, registers=[
            dm.load(p) for p in sorted((dm.ROOT / "registers").glob("*/manifest.json"))
        ]))
        self.latest = dict(self.build, date="2026-12-12", run_id="run", organisations=[
            {"sector": "nhs-trusts", "id": "north-london-nhs-foundation-trust", "level": None, "at_least": False},
            {"sector": "banks-and-building-societies", "id": "leek-building-society", "level": 2, "at_least": True},
        ])
        self.write("latest", self.latest)
        self.record = dict(run_id="run", date="2026-12-12", status="missing", visit=None)
        self.directory = dict(self.build, entries=[dict(id="01471587", history=[self.record])])
        self.write("directory", self.directory)

    def write(self, name, doc):
        (self.data / (name + ".json")).write_text(json.dumps(doc), encoding="utf8")

    def report(self):
        return dm.reconcile(self.site, self.inventory)

    def test_exact_keys_shared_membership_and_missing(self):
        report = self.report()
        self.assertEqual(report["distinct_assessments"], 2)
        self.assertEqual(report["distinct_visits"], 0)
        sectors = report["sectors"]
        self.assertEqual(len(sectors), 15)
        for key in ("education", "nhs-trusts"):
            self.assertEqual(sectors[key]["unknown_levels"], 1)
        for key in ("manufacturing", "telecommunications"):
            self.assertEqual(sectors[key]["visit_links"], 1)
            self.assertEqual(sectors[key]["without_tracker_record"], sectors[key]["members"])
        link = next(row for row in sectors["banks-and-building-societies"]["links"] if row["id"] == "100014")
        self.assertTrue(link["at_least"])
        self.assertEqual(link["level"], 2)
        self.assertEqual(sectors["commodity-trading"]["assessed"], 0)

    def test_shared_visit_and_no_carry_forward(self):
        for state in ("hybrid", "unknown", "non_hybrid"):
            self.record.update(status=state, visit={"connected": state != "unknown"})
            self.write("directory", self.directory)
            report = self.report()
            self.assertEqual(report["distinct_visits"], 1)
            for sector in ("telecommunications", "manufacturing"):
                data = report["sectors"][sector]
                self.assertEqual(data["visits"], 1)
                self.assertEqual(data["inconclusive_visits"], int(state == "unknown"))
        self.record["run_id"] = "old"
        self.write("directory", self.directory)
        with self.assertRaisesRegex(ValueError, "run mismatch"):
            self.report()

    def test_empty_history(self):
        (self.data / "latest.json").unlink()
        with patch.object(dm.participant_reports, "collect") as call:
            report = dm.reconcile(self.site, self.inventory, True)
        call.assert_not_called()
        self.assertIsNone(report["date"])
        self.assertEqual(report["distinct_assessments"], 0)

    def test_invalid_roster(self):
        register = {"as_of": "2026-12-01", "counts": {"included": 1, "pending": 1}}
        for body in (b"001\n001\n", b"002\n001\n", b"001\n=02\n", b"001\n"):
            (self.data / "example.txt").write_bytes(body)
            meta = dict(as_of=register["as_of"], members=2, pending_review=0,
                        sha256=hashlib.sha256(body).hexdigest())
            with self.assertRaises(ValueError):
                dm.membership(self.data, "example", meta, register)
        (self.data / "example.txt").write_bytes(b"001\n002\n")
        with self.assertRaisesRegex(ValueError, "digest"):
            dm.membership(self.data, "example", meta, register)

    def test_duplicates_and_mixed_snapshots(self):
        self.latest["organisations"] *= 2
        self.write("latest", self.latest)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.report()
        self.latest["release"] = "different"
        self.write("latest", self.latest)
        with self.assertRaisesRegex(ValueError, "provenance"):
            self.report()

    def test_withdrawal_in_inventory_overrides_release(self):
        inventory = self.site / "inventory"
        (inventory / "daily").mkdir(parents=True)
        registration = inventory / "daily/participants.json"
        registration.write_text("[]", encoding="utf8")
        with patch.object(dm, "assessment_keys", return_value=dm.assessment_keys(self.inventory)), \
                patch.object(dm.participant_reports, "collect", return_value=[]) as call:
            dm.reconcile(self.site, inventory, True)
        call.assert_called_once_with(registration, "2026-12-12")

    def test_unapproved_participant_never_fetched(self):
        with patch.object(dm.participant_reports, "participants", return_value=[dict(sector="education", id="fake")]), \
                patch.object(dm.participant_reports, "collect") as call:
            with self.assertRaisesRegex(ValueError, "outside reviewed membership"):
                dm.reconcile(self.site, self.inventory, True)
            call.assert_not_called()

    def test_participant_does_not_change_independent_counts(self):
        row = dict(sector="commodity-trading", id="08177676", repository_id=17)
        with patch.object(dm.participant_reports, "participants", return_value=[row]), \
                patch.object(dm.participant_reports, "collect", return_value=[dict(row, status="hybrid")]) as call:
            report = dm.reconcile(self.site, self.inventory, True)
        call.assert_called_once_with(self.folder / "participants.json", "2026-12-12")
        sector = report["sectors"]["commodity-trading"]
        self.assertEqual(len(sector["participant_reports"]), 1)
        self.assertEqual(sector["assessed"], 0)
        self.assertEqual(sector["visits"], 0)
        self.assertEqual(sector["without_tracker_record"], sector["members"])

    def test_inventory_ahead_of_release_is_reported_not_fatal(self):
        self.latest["organisations"].append(
            {"sector": "banks-and-building-societies", "id": "added-on-main", "level": 1, "at_least": False})
        self.write("latest", self.latest)
        report = self.report()
        self.assertEqual(report["unmatched_assessments"], ["added-on-main"])
        self.assertEqual(report["distinct_assessments"], 2)
        self.assertEqual(report["sectors"]["banks-and-building-societies"]["assessed"], 1)

    def test_company_keys_follow_directory_rule(self):
        self.assertEqual(dm.visit_key("manufacturing", "SC123456"), "SC123456")
        self.assertEqual(dm.visit_key("manufacturing", "01234567"), "01234567")
        self.assertIsNone(dm.visit_key("manufacturing", "0A123456"))

    def test_enrolled_key_namespaces(self):
        self.assertEqual(dm.visit_key("education", "10000055"), "ukprn:10000055")
        self.assertEqual(dm.visit_key("education", "10031982"), "02609100")
        self.assertEqual(dm.visit_key("local-government", "gss:S12000005"), "gss:S12000005")
        self.assertEqual(dm.visit_key("insurance", "pra-1000986"), "pra-1000986")
        self.assertEqual(dm.visit_key("insurance", "pra-121849"), "00084638")  # VISIT_KEYS exception first
        self.assertIsNone(dm.visit_key("insurance", "pra-01"))
        self.assertIsNone(dm.visit_key("manufacturing", "pra-1000986"))
        self.directory["entries"].append(dict(id="ukprn:10000055", history=[dict(self.record, status="hybrid",
                                                                                   visit={"connected": True})]))
        self.write("directory", self.directory)
        education = self.report()["sectors"]["education"]
        self.assertEqual((education["visit_links"], education["visits"]), (1, 1))
