"""Offline checks that a changed list or decision cannot pass on counts and digests alone."""
import hashlib
import json
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch

from scripts import daily_membership as dm
from scripts import membership_evidence as me


class EvidenceTests(unittest.TestCase):
    def test_released_lists_match_reviewed_evidence(self):
        result = me.check()
        self.assertEqual(set(result), dm.SECTORS)
        for sector, (reviewed, listed) in result.items():
            with self.subTest(sector=sector):
                self.assertGreater(reviewed, 0)
                if sector in me.PARTIAL:
                    self.assertLess(reviewed, listed)
                else:
                    self.assertEqual(reviewed, listed)

    def swapped(self, sector, old, new):
        """Replace one ID and refresh the digest, so the count and digest checks still pass."""
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        folder = Path(tmp.name) / "daily"
        shutil.copytree(dm.ROOT / "data/daily", folder)
        path = folder / (sector + ".txt")
        ids = path.read_text(encoding="ascii").split()
        ids[ids.index(old)] = new
        body = "".join(i + "\n" for i in sorted(ids)).encode()
        path.write_bytes(body)
        index = dm.load(folder / "index.json")
        index[sector]["sha256"] = hashlib.sha256(body).hexdigest()
        (folder / "index.json").write_text(json.dumps(index), encoding="utf8")
        register = dm.load(dm.ROOT / "registers" / sector / "manifest.json")
        self.assertEqual(len(dm.membership(folder, sector, index[sector], register)), len(ids))
        return folder

    def test_substituted_id_is_rejected(self):
        for sector, old, new in (("banks-and-building-societies", "100014", "100016"),
                                 ("retail", "00519500", "00519501"),
                                 ("insurance", "pra-121849", "pra-121850")):
            with self.subTest(sector=sector), self.assertRaisesRegex(ValueError, f"{sector}: reviewed IDs missing.*{old}"):
                me.check(self.swapped(sector, old, new))

    def test_changed_decision_is_rejected(self):
        original = me.rows

        def exclude(sector, name):
            result = original(sector, name)
            if sector == "banks-and-building-societies":
                result[0]["decision"] = "excluded"
            return result

        with patch.object(me, "rows", exclude):
            with self.assertRaisesRegex(ValueError, "banks.*without reviewed evidence.*100014"):
                me.check()

    def test_bulk_sectors_still_require_reviewed_members(self):
        self.assertEqual(me.compare("transport", ["01777777", "00000001"], {"01777777"}), (1, 2))
        with self.assertRaisesRegex(ValueError, "transport: reviewed IDs missing"):
            me.compare("transport", ["00000001"], {"01777777"})
        with self.assertRaisesRegex(ValueError, "no reviewed evidence"):
            me.compare("transport", ["00000001"], set())

    def test_complete_bulk_comparison_rejects_unreviewed_extra(self):
        with self.assertRaisesRegex(ValueError, "transport: listed IDs without reviewed evidence.*00000001"):
            me.compare("transport", ["01777777", "00000001"], {"01777777"}, complete=True)
        with self.assertRaisesRegex(ValueError, "provide both bulk candidate extracts"):
            me.check(bulk={"transport": Path("missing.json")})

    def test_manufacturing_extract_fingerprint_and_duplicate_validation(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "candidates.csv"
        header = b"company_number,decision,sic_1,sic_2,sic_3,sic_4\n"
        rows = b"00000001,included,30920,,,\nR0000002,pending,29100,,,\n00000003,excluded,21100,,,\n"
        path.write_bytes(header + rows)
        register = {"counts": {"included": 1, "pending": 1, "excluded": 1, "unresolved": 0, "candidates": 3},
                    "candidates_sha256": hashlib.sha256(path.read_bytes()).hexdigest()}
        self.assertEqual(me.manufacturing_members(path, register), {"00000001", "R0000002"})
        path.write_bytes(header + rows.replace(b"R0000002", b"00000001"))
        with self.assertRaisesRegex(ValueError, "fingerprint mismatch"):
            me.manufacturing_members(path, register)
        register["candidates_sha256"] = hashlib.sha256(path.read_bytes()).hexdigest()
        with self.assertRaisesRegex(ValueError, "invalid or duplicate candidate"):
            me.manufacturing_members(path, register)

    def test_transport_extract_excludes_unlicensed_and_unresolved(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "candidates.json"
        rows = {"ch-00000001": ["included", ["CAA:Type A"]],
                "ch-00000002": ["pending", ["CH:Active", "SIC:50100"]],
                "ch-sc000003": ["pending", ["ORR:passenger", "DVSA:P"]],
                "ch-00000004": ["excluded", ["CAA:Air transport"]],
                "orr-unresolved": ["unresolved", ["ORR:passenger"]]}
        register = {"counts": {"included": 1, "pending": 2, "excluded": 1, "unresolved": 1, "candidates": 5},
                    "candidates_sha256": hashlib.sha256(json.dumps(rows, sort_keys=True, separators=(",", ":")).encode()).hexdigest()}
        path.write_text(json.dumps(rows, indent=2), encoding="utf8")
        self.assertEqual(me.transport_members(path, register), {"00000001", "SC000003"})
        rows["ch-00000002"][1].append("DVSA:O")
        path.write_text(json.dumps(rows), encoding="utf8")
        with self.assertRaisesRegex(ValueError, "fingerprint mismatch"):
            me.transport_members(path, register)
        path.write_text('{"ch-00000001": ["included", []], "ch-00000001": ["pending", []]}', encoding="utf8")
        with self.assertRaisesRegex(ValueError, "duplicate candidate field"):
            me.transport_members(path, register)

    def test_pilot_website_is_not_eligibility(self):
        """Glencore UK is in the pilot sample and excluded by the trading register."""
        original = dm.load

        def add_pilot(path):
            doc = original(path)
            if path.name == "samples.json":
                cohort, = (c for c in doc["cohorts"] if c["sector"] == "retail")
                cohort["members"].append(dict(id="ch-01170825", name="Glencore UK Ltd.", status="website"))
            return doc

        before = me.expected()
        self.assertNotIn("01170825", before["commodity-trading"])
        with patch.object(dm, "load", add_pilot):
            self.assertEqual(me.expected(), before)

    def test_known_ineligible_transport_company_is_rejected(self):
        barred = me.ineligible()["transport"]
        self.assertEqual(barred, {"03034606"})
        with self.assertRaisesRegex(ValueError, "transport: listed IDs reviewed as ineligible.*03034606"):
            me.compare("transport", ["01777777", "03034606"], {"01777777"}, barred)

    def test_list_link_needs_a_pinned_commit(self):
        info = {"list": "data/daily/retail.txt"}
        self.assertIn("/blob/" + "a" * 40 + "/data/daily/retail.txt", dm.list_link(info, "a" * 40))
        for commit in (None, "", "main", "A" * 40):
            self.assertEqual(dm.list_link(info, commit), "")


if __name__ == "__main__":
    unittest.main()
