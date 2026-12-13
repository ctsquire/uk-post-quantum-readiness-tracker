"""Offline checks. Run unittest discover with this directory as the start."""
import subprocess
import sys
import tempfile
import unittest
from collections import Counter
from pathlib import Path
from unittest.mock import patch

import refresh
from extract import between, links, ofgem


class EnergyRegister(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows, cls.snapshot = refresh.replay()
        cls.candidates = cls.snapshot["candidates"]

    def ids(self, source, roles):
        return {k for s, r, label, _, k in self.rows if s == source and r in roles and label}

    def test_classifications(self):
        counts = self.snapshot["counts"]
        self.assertEqual(counts, dict(candidates=349, included=2, pending=345, excluded=0, unresolved=2))
        statuses = Counter(d["status"] for d in self.candidates.values())
        self.assertEqual(sum(statuses.values()), counts["candidates"])
        for status in ("included", "pending", "unresolved", "excluded"):
            self.assertEqual(statuses[status], counts[status])
        self.assertEqual({k for k, d in self.candidates.items() if d["status"] == "included"},
                         {"ch-02228297", "ch-09263424"})
        for key in ("ch-05070887", "ch-14415312", "gb-nuclear-decommissioning-authority"):
            self.assertEqual(self.candidates[key]["status"], "pending")
        self.assertEqual(self.candidates["ofgem-eneco-30167836"]["status"], "unresolved")
        self.assertEqual(self.candidates[refresh.GAP]["memberships"][0]["label"], "")

    def test_sources(self):
        self.assertEqual(len(self.rows), 423)
        self.assertEqual(Counter(row[0] for row in self.rows),
                         dict(gbe=203, gbg=114, nie=25, nig=29, niw=1,
                              englanda=25, walesa=3, sc=12, sc2=10, scw=1))
        sources = self.snapshot["sources"]
        self.assertTrue(refresh.SOURCES <= sources.keys())
        self.assertEqual(len(sources), 23)
        for source in sources.values():
            self.assertRegex(source["sha256"], "^[a-f0-9]{64}$")
            self.assertTrue(source["url"].startswith("https://"))
            self.assertTrue(source.get("retrieved") or source.get("effective"))

    def test_electricity(self):
        gb = self.ids("gbe", refresh.SUPPLY)
        ni = self.ids("nie", refresh.SUPPLY)
        self.assertEqual((len(gb), len(ni), len(gb | ni)), (106, 20, 125))
        self.assertEqual(gb & ni, {"de-hrb37885"})
        self.assertEqual(self.ids("gbe", {"interconnector"}) & self.ids("nie", {"transmission"}),
                         {"ch-ni036562", "ch-12300898"})

    def test_gas(self):
        gb = self.ids("gbg", refresh.SUPPLY | {"private"})
        ni = self.ids("nig", {"supply"})
        self.assertEqual((len(gb), len(ni), len(gb | ni)), (86, 21, 103))
        self.assertEqual(gb & ni, {"ch-03078711", "ch-06490828", "ie-376223", "ch-03757502"})
        labels = {label: key for s, _, label, _, key in self.rows if s == "nig"}
        self.assertEqual(labels["Go Power"], "ch-ni031142")
        self.assertEqual(labels["Electric Ireland"], "ie-252609")
        self.assertEqual(labels["ESB Gas Supply Licence"], "ni-electricity-supply-board")
        self.assertEqual(Counter(labels.values())["ch-05369108"], 2)

    def test_water_areas(self):
        def codes(key):
            return {m["printed_id"] for m in self.candidates[key]["memberships"]}
        self.assertEqual(codes("ch-02662742"), {"CAM", "SST"})
        self.assertEqual(codes("ch-02366665"), {"BRL", "SWB"})
        self.assertEqual(codes("ch-02490118"), {"VWP", ""})

    def test_changed_or_missing_files(self):
        with tempfile.TemporaryDirectory() as path:
            folder = Path(path)
            pins = {"gbe": {"sha256": "0" * 64}}
            self.assertEqual(refresh.audit(folder, pins, []), ["missing gbe"])
            (folder / "gbe").write_bytes(b"changed")
            with patch.object(refresh, "extract", return_value=[]):
                errors = refresh.audit(folder, pins, self.rows[:1])
            self.assertIn("changed gbe", errors[0])
            self.assertIn("absent x1", errors[1])
            with self.assertRaisesRegex(ValueError, "mapping"):
                refresh.read_rows(folder / "gbe", "0" * 64)

    def test_compare_membership_and_source_changes(self):
        old = dict(self.snapshot, candidates={"removed": {}, "ch-02228297": {}}, sources={})
        delta = refresh.compare(old, self.snapshot)
        self.assertEqual(delta["candidates"]["removed"], ["removed"])
        self.assertIn("ch-09263424", delta["candidates"]["added"])
        self.assertEqual(delta["candidates"]["changed"], ["ch-02228297"])
        self.assertIn("gbe", delta["sources"]["added"])
        self.assertFalse(any(refresh.compare(old, old)["candidates"].values()))

    def test_stale_snapshot(self):
        with tempfile.TemporaryDirectory() as path:
            out = Path(path) / "snapshot.json"
            result = subprocess.run([sys.executable, "-B", refresh.__file__, "--on", "2027-02-01",
                                     "--output", str(out)], capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("stale", result.stderr)
            self.assertFalse(out.exists())

    def test_extraction(self):
        sample = ("ELECTRICITY DISTRIBUTION\n(INDEPENDENT)    GRID LTD.   01234567\n"
                  "ELECTRICITY SUPPLY (NON-DOMESTIC)\n"
                  "GAS SHIPPER    OTHER LTD.    99887766\n"
                  "GAS SUPPLIER (NON-DOMESTIC)    EXAMPLE GMBH    HRB 12345")
        self.assertEqual(list(ofgem(sample)), [
            ("independent-distribution", "GRID LTD.", "01234567"), ("business", "", ""),
            ("business", "EXAMPLE GMBH", "HRB 12345")])
        self.assertEqual(links(between('From<a href="#"><span>A &amp; B</span></a>To', "From", "To")),
                         ["A & B"])
        with self.assertRaises(ValueError):
            between("From", "From", "To")


if __name__ == "__main__":
    unittest.main()
