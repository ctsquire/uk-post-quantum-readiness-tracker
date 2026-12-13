"""Synthetic offline register tests and reviewed snapshot invariants."""
import csv
from datetime import date
import importlib.util
import io
import json
from pathlib import Path
import unittest

HERE = Path(__file__).resolve().parent
SPEC = importlib.util.spec_from_file_location("transport_refresh", HERE / "refresh.py")
t = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(t)


def table(rows):
    stream = io.StringIO()
    csv.writer(stream).writerows(rows)
    stream.seek(0)
    return stream


def road_table(*rows):
    head = ["GeographicRegion", "LicenceNumber", "", "OperatorName", "OperatorType"]
    head += [""] * 8 + ["LicenceStatus", "", "CompanyRegNumber"]
    return table([head, *rows])


def licence(key, kind="Limited Company", status="lsts_valid", name="Example Ltd"):
    return ["Wales", key, "", name, kind] + [""] * 8 + [status, "", "00123456"]


class Transport(unittest.TestCase):
    def test_dvsa_region_repetition_and_filters(self):
        rows = {}
        first = licence("OG0000001")
        source = road_table(first, first, licence("PG0000002", "Limited Liability Partnership"),
                            licence("OG0000003", "Sole Trader"),
                            licence("OG0000004", status="lsts_suspended"),
                            licence("OG0000005", status="lsts_curtailed"))
        self.assertEqual(t.road(source, rows, "Wales"), 6)
        self.assertEqual(len(rows), 5)
        self.assertEqual(set(t.corporate(rows)), {"OG0000001", "PG0000002"})
        with self.assertRaisesRegex(ValueError, "wrong region"):
            t.road(road_table(first), {}, "Scotland")
        with self.assertRaisesRegex(ValueError, "inconsistent"):
            t.road(road_table(licence("OG0000001", name="Other Ltd")), rows, "Wales")

    def test_sic_all_columns_and_continuation(self):
        head = ["CompanyName", " CompanyNumber"] + [""] * 9 + ["CompanyStatus"]
        head += [""] * 14 + [f"SICCode.SicText_{i}" for i in range(1, 5)]
        row = ["Test Ltd", "NI000001"] + [""] * 9 + ["Active"] + [""] * 14
        row += ["", "49100 - rail", "49100 - rail", "50100 - sea"]
        other = row.copy()
        other[1] = "00000001"
        records = {}
        self.assertEqual(t.companies(table([head, row[:15], [""] + row[15:], other]),
                                     set(), records), (2, 1))
        self.assertEqual(records["NI000001"][2], ["49100", "50100"])
        self.assertEqual(records["00000001"][2], ["50100"])
        with self.assertRaisesRegex(ValueError, "duplicate"):
            t.companies(table([head, row, row]), set(), {})

    def test_orr_labels(self):
        page = ('<article><h2><span>A &amp; B</span></h2><p>trading as Example</p>'
                '<a>Non-passenger train licence</a><a>Network licence</a>'
                '<h2>C</h2><a>European freight licence</a><a>GB freight SNRP</a>'
                '<a>Passenger licence</a></article>')
        self.assertEqual(t.rail(page), {"A & B": ["network", "non-passenger"],
                                       "C": ["freight", "passenger"]})
        with self.assertRaises(ValueError):
            t.rail("<article><h2>Missing links</h2></article>")

    def test_aviation_drift(self):
        reviewed = [{"name": "UK Ltd", "id": "ch-00000001", "reason": "Type B.", "status": "pending"}]
        page = "<h3>Type B licence holders</h3><h4>UK&nbsp;Ltd</h4>"
        self.assertEqual(t.aviation(page, reviewed), {"ch-00000001": "Type B"})
        with self.assertRaises(ValueError):
            t.aviation(page.replace("Type B", "Type A"), reviewed)

    def test_unresolved_links_and_overlaps(self):
        records = {k: ("Example", "Active", []) for k in t.NI}
        records["00123456"] = ("Example Limited", "Active", ["52211"])
        records["00000001"] = ("Other", "Liquidation", ["50100"])
        links = {"OG001": ("00123456", "Example Ltd"), "PG002": ("00123456", "Example Ltd"),
                 "OG003": ("00123456", "Group Ltd"), "OG004": ("", "Example Ltd"),
                 "OG005": ("00000001", "Other")}
        rows = t.reconcile({}, {"Example Ltd": ["freight"]}, {"Example Ltd": "ch-00123456"},
                           links, records, {"ch-00123456"})
        self.assertEqual(rows["ch-00123456"], ["included", [
            "CH:Active", "DVSA:OG001", "DVSA:PG002", "ORR:freight", "SIC:52211"]])
        self.assertEqual(rows["ch-00000001"][0], "excluded")
        self.assertEqual(sum(v[0] == "unresolved" for v in rows.values()), 3)
        self.assertNotIn("Group Ltd", json.dumps(rows))

    def test_snapshot(self):
        report = json.loads((HERE / "manifest.json").read_text("utf8"))
        counts = report["counts"]
        self.assertEqual(sum(counts[k] for k in t.STATES), counts["candidates"])
        self.assertEqual(counts["candidates"], 56136)
        self.assertEqual(report["included_ids"], ["ch-01777777"])
        self.assertEqual(report["outside_frame_directory_ids"], ["ch-03034606"])
        self.assertEqual(t.transport_directory(), {"ch-01777777", "ch-03034606"})
        with (HERE / "rail.csv").open(encoding="utf8", newline="") as f:
            links = list(csv.DictReader(f))
        self.assertEqual(len({r["id"] for r in links}), 76)
        self.assertEqual(sum(r["id"].startswith("orr-") for r in links), 4)
        sources = report["sources"]
        self.assertEqual(len({s["url"] for s in sources}), 21)
        for s in sources:
            self.assertRegex(s["sha256"], "^[a-f0-9]{64}$")
        self.assertEqual(sum(s.get("rows", 0) for s in sources if s["name"].startswith("DVSA")), 179643)

    def test_easyjet_and_ba(self):
        data = json.loads((t.ROOT / "data/coverage/airlines.json").read_text("utf8"))
        air = {m["id"]: m["reason"].split(".")[0] for m in data["cohorts"][0]["members"]
               if m["status"] != "excluded"}
        records = {n: ("", "Active", []) for n in t.NI | {k[3:].upper() for k in air}}
        rows = t.reconcile(air, {}, {}, {}, records, t.transport_directory())
        self.assertEqual(rows["ch-10886978"][0], "pending")
        self.assertNotIn("ch-03034606", rows)
        self.assertEqual(rows["ch-01777777"][0], "included")
        del records["10886978"]
        with self.assertRaisesRegex(ValueError, "CAA company"):
            t.reconcile(air, {}, {}, {}, records, set())

    def test_comparison_and_freshness(self):
        a, b = {"x": 1, "y": 2, "z": 3}, {"x": 1, "y": 4, "w": 5}
        self.assertEqual(t.compare(a, b), {"y": [2, 4], "z": [3, None], "w": [None, 5]})
        self.assertEqual(t.digest(a), t.digest(dict(reversed(list(a.items())))))
        for day in ("2026-10-01", "2026-12-14"):
            with self.assertRaises(ValueError):
                t.recent(day, date(2026, 12, 13))
