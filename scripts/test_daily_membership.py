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

    def test_documented_recipe_lists_every_member_without_a_record(self):
        """docs/daily-membership.md says how to find the members behind the count."""
        for sector, info in self.report()["sectors"].items():
            path = self.inventory.parent / info["list"]
            register = dm.load(dm.ROOT / "registers" / sector / "manifest.json")
            ids = dm.membership(path.parent, sector, info, register)
            links = {row["id"]: row for row in info["links"]}
            absent = [i for i in ids if i not in links or ("level" not in links[i] and
                      links[i].get("visit_status", "missing") == "missing")]
            with self.subTest(sector=sector):
                self.assertEqual(len(absent), info["without_tracker_record"])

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

    def test_pilot_and_distinct_national_visits(self):
        # The first entry matches two sectors. The excluded pilot company
        # and the airline still count nationally, even if inconclusive.
        self.record.update(status="unknown", visit={"connected": False})
        for ident in ("00525037", "01170825", "03034606"):
            record = dict(self.record, status="hybrid", visit={"connected": True})
            self.directory["entries"].append(dict(id=ident, history=[record]))
        self.write("directory", self.directory)
        report = self.report()
        self.assertEqual(report["recorded_visits"], 4)
        self.assertEqual(report["inconclusive_visits"], 1)
        self.assertEqual(report["distinct_visits"], 2)
        self.assertEqual(report["unmatched_visits"], ["01170825", "03034606"])
        trading = report["sectors"][dm.TRADING]
        self.assertEqual([r["visit_id"] for r in trading["links"]], ["00525037"])
        self.assertEqual((trading["visits"], trading["assessed"]), (1, 0))
        review = dm.load(dm.ROOT / "registers" / dm.TRADING / "manifest.json")
        self.assertEqual(trading["members"], len((self.folder / "commodity-trading.txt").read_text().splitlines()))
        self.assertEqual(trading["awaiting_directory"], trading["members"] - review["counts"]["included"])
        self.assertNotIn("awaiting_directory", report["sectors"]["retail"])
        self.assertGreater(report["sectors"]["retail"]["pending_review"], 0)

        self.directory["entries"][1]["history"][0].update(status="missing", visit=None)
        self.directory["entries"].pop()
        self.write("directory", self.directory)
        changed = self.report()
        self.assertEqual((changed["recorded_visits"], changed["distinct_visits"]), (2, 1))
        self.assertEqual(changed["unmatched_visits"], ["01170825"])
        self.assertEqual(changed["sectors"][dm.TRADING]["visits"], 0)
        self.assertEqual(changed["sectors"][dm.TRADING]["awaiting_directory"], trading["awaiting_directory"])

    def test_pending_review_is_not_approved(self):
        before = self.report()["sectors"][dm.TRADING]
        registers = dm.load(self.data / "registers.json")
        trading = next(r for r in registers["registers"] if r["sector"] == dm.TRADING)
        trading["counts"]["pending"] += 1
        self.write("registers", registers)
        index = dm.load(self.folder / "index.json")
        index[dm.TRADING]["pending_review"] += 1
        original = dm.load
        with patch.object(dm, "load", lambda p: index if p == self.folder / "index.json" else original(p)):
            changed = self.report()["sectors"][dm.TRADING]
        self.assertEqual(changed["members"], before["members"])
        self.assertEqual(changed["awaiting_directory"], before["awaiting_directory"])
        self.assertEqual(changed["pending_review"], before["pending_review"] + 1)
        self.assertIn(f'{changed["pending_review"]} awaiting eligibility review', dm.trading_summary(changed, None))

    def test_empty_history(self):
        (self.data / "latest.json").unlink()
        with patch.object(dm.participant_reports, "collect") as call:
            report = dm.reconcile(self.site, self.inventory, True)
        call.assert_not_called()
        self.assertIsNone(report["date"])
        self.assertEqual(report["unmatched_visits"], [])
        self.assertEqual(report["recorded_visits"], 0)
        self.assertEqual(dm.national_visits(report), "")
        self.assertNotIn("matching visit", dm.trading_summary(report["sectors"][dm.TRADING], None))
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

    def test_shared_link_cannot_hide_missing_health_membership(self):
        original = dm.membership

        def omit_health(folder, sector, metadata, register):
            ids = original(folder, sector, metadata, register)
            if sector == dm.HEALTH[0]:
                ids.remove(dm.HEALTH[1])
            return ids

        with patch.object(dm, "membership", omit_health):
            with self.assertRaisesRegex(ValueError, "missing released assessment membership.*north-london"):
                self.report()

    def test_unapproved_participant_never_fetched(self):
        row = dict(sector="education", id="00000007")
        with patch.object(dm.participant_reports, "participants", return_value=[row]), \
                patch.object(dm.participant_reports, "collect") as call:
            report = dm.reconcile(self.site, self.inventory, True)
            call.assert_not_called()
        self.assertEqual(report["sectors"]["education"]["skipped_participants"], ["00000007"])

    def test_participant_does_not_change_independent_counts(self):
        row = dict(sector="commodity-trading", id="08177676", repository_id=17)
        with patch.object(dm.participant_reports, "participants", return_value=[row]), \
                patch.object(dm.participant_reports, "collect", return_value=[dict(row, status="hybrid")]) as call:
            report = dm.reconcile(self.site, self.inventory, True)
        call.assert_called_once_with([row], "2026-12-12")
        sector = report["sectors"]["commodity-trading"]
        self.assertEqual(len(sector["participant_reports"]), 1)
        self.assertEqual(sector["assessed"], 0)
        self.assertEqual(sector["visits"], 0)
        self.assertEqual(sector["without_tracker_record"], sector["members"])

    def test_result_outside_selected_inventory_is_not_drift(self):
        self.latest["organisations"].append(
            {"sector": "banks-and-building-societies", "id": "added-on-main", "level": 1, "at_least": False})
        self.write("latest", self.latest)
        with self.assertRaisesRegex(ValueError, "unexpected assessment"):
            self.report()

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
