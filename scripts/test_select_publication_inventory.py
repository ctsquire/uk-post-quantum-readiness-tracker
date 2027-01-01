"""Offline publication bridge tests; no GitHub calls or published files."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import select_publication_inventory as bridge


class InventoryTests(unittest.TestCase):
    def setUp(self):
        self.repo = Path(".")
        self.other = ("nhs-trusts", "ODS EXAMPLE")
        self.previous = {bridge.OLD_ID: bridge.OLD, bridge.NEW_ID: bridge.NEW, "other": self.other}
        self.released = dict(self.previous)
        self.current = {bridge.NEW_ID: bridge.NEW, "other": self.other}
        self.transfer = {
            bridge.OLD_ID: {"register": {"identifier": bridge.OLD[1]}, "endpoints": [
                {"host": "www.co-operativebank.co.uk", "role": "website"},
                {"host": "bank.co-operativebank.co.uk", "role": "login"},
                {"host": "bank.smile.co.uk", "role": "login"},
            ]},
            bridge.NEW_ID: {"register": {"identifier": bridge.NEW[1]}, "endpoints": [
                {"host": "www.coventrybuildingsociety.co.uk", "role": "website"},
                {"host": "secure.coventrybuildingsociety.co.uk", "role": "login"},
            ]},
        }
        self.retired = {bridge.NEW_ID: {
            "register": {"identifier": bridge.NEW[1]},
            "notes": "https://www.co-operativebank.co.uk/ " + bridge.SOURCE,
            "endpoints": self.transfer[bridge.NEW_ID]["endpoints"] + [
                {"host": "bank.co-operativebank.co.uk", "role": "login", "note": bridge.SOURCE,
                 "source": "https://www.co-operativebank.co.uk/help-and-support/ways-to-bank/online-banking/"},
                {"host": "bank.smile.co.uk", "role": "login", "note": bridge.SOURCE,
                 "source": "https://www.smile.co.uk/"},
            ],
        }}

    def select(self):
        inventories = {"release": self.released, "current": self.current, "prior": self.previous}
        data = {"current": self.retired, "prior": self.transfer}
        with patch.object(bridge, "register", side_effect=lambda repo, rev: inventories[rev]), \
             patch.object(bridge, "banks", side_effect=lambda repo, rev: data[rev]), \
             patch.object(bridge, "ancestry", return_value=True):
            return bridge.select(self.repo, "release", "current", prior="prior")

    def test_exact_transfer_can_pin_old_inventory(self):
        self.assertEqual(self.select(), "prior")

    def test_normal_or_new_release_keeps_current(self):
        self.current = dict(self.released)
        self.assertEqual(self.select(), "current")
        self.released.pop(bridge.OLD_ID)
        self.current.pop(bridge.OLD_ID)
        self.assertEqual(self.select(), "current")

    def test_unreviewed_missing_or_changed_identity_blocks(self):
        self.current.pop("other")
        with self.assertRaisesRegex(ValueError, "unexpected missing"):
            self.select()
        self.current["other"] = ("central-government", "other")
        with self.assertRaisesRegex(ValueError, "changed released"):
            self.select()
        self.current["other"] = self.other
        self.released[bridge.OLD_ID] = ("banks-and-building-societies", "FRN 999999")
        with self.assertRaisesRegex(ValueError, "unexpected missing"):
            self.select()

    def test_older_release_cannot_hide_other_changes_since_prior_inventory(self):
        # An organisation introduced after this selected release still must
        # not disappear or be relabelled silently during the one-ID bridge.
        self.released.pop("other")
        self.current.pop("other")
        with self.assertRaisesRegex(ValueError, "unrelated identity change"):
            self.select()
        self.current["other"] = ("nhs-trusts", "ODS CHANGED")
        with self.assertRaisesRegex(ValueError, "unrelated identity change"):
            self.select()
        self.current["other"] = self.other
        self.current["addition"] = ("banks-and-building-societies", "FRN 999999")
        with self.assertRaisesRegex(ValueError, "unrelated identity change"):
            self.select()
        self.current.pop("addition")
        self.assertEqual(self.select(), "prior")

    def test_existing_coventry_endpoints_and_verified_login_sources_required(self):
        self.retired[bridge.NEW_ID]["endpoints"] = self.retired[bridge.NEW_ID]["endpoints"][1:]
        with self.assertRaisesRegex(ValueError, "existing endpoints"):
            self.select()
        self.retired[bridge.NEW_ID]["endpoints"].insert(0, self.transfer[bridge.NEW_ID]["endpoints"][0])
        self.retired[bridge.NEW_ID]["endpoints"][2]["source"] = "https://example.test"
        with self.assertRaisesRegex(ValueError, "unreviewed transfer assignment"):
            self.select()

    def test_incompatible_pin_or_transfer_blocks(self):
        self.previous.pop("other")
        with self.assertRaisesRegex(ValueError, "snapshot is incompatible"):
            self.select()
        self.previous["other"] = self.other
        self.retired[bridge.NEW_ID]["endpoints"][2]["own_operator_source"] = "https://example.test"
        with self.assertRaisesRegex(ValueError, "unreviewed transfer assignment"):
            self.select()
        self.retired[bridge.NEW_ID]["endpoints"][2].pop("own_operator_source")
        self.retired["other"] = {"endpoints": [{"host": "bank.smile.co.uk"}]}
        with self.assertRaisesRegex(ValueError, "duplicated transferred endpoint"):
            self.select()


class NoticeTests(unittest.TestCase):
    def test_prior_snapshot_notice_is_visible_and_machine_readable(self):
        with tempfile.TemporaryDirectory() as temp:
            site = Path(temp)
            (site / "data").mkdir()
            doc = json.dumps({"org_list_commit": bridge.BEFORE_TRANSFER}).encode()
            build = site / "data/build.json"
            build.write_bytes(doc)
            detail = site / "org"
            detail.mkdir()
            for p in (site / "index.html", detail / "co-operative-bank.html"):
                p.write_text("<html><body class='example'><h1>Previous assessment</h1></body></html>")
            bridge.notice(site, "c" * 40, bridge.BEFORE_TRANSFER)
            self.assertEqual(build.read_bytes(), doc)
            for p in site.rglob("*.html"):
                text = p.read_text()
                self.assertIn('id="inventory-transition"', text)
                self.assertIn("not an independent current provider", text)
                self.assertIn("Missing observations remain unknown", text)
            data = json.loads((site / "data/inventory-transition.json").read_bytes())
            self.assertEqual(data["assessment_register"], bridge.BEFORE_TRANSFER)
            self.assertEqual(data["current_register"], "c" * 40)
            self.assertEqual(data["retired_register_id"], "FRN 121885")

    def test_current_inventory_has_no_notice(self):
        with tempfile.TemporaryDirectory() as temp:
            site = Path(temp)
            bridge.notice(site, "c" * 40, "c" * 40)
            self.assertEqual(list(site.iterdir()), [])

    def test_mismatched_provenance_stops(self):
        with tempfile.TemporaryDirectory() as temp:
            site = Path(temp)
            (site / "data").mkdir()
            (site / "data/build.json").write_text(json.dumps({"org_list_commit": "c" * 40}))
            with self.assertRaisesRegex(ValueError, "provenance mismatch"):
                bridge.notice(site, "c" * 40, bridge.BEFORE_TRANSFER)


if __name__ == "__main__":
    unittest.main()
