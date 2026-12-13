"""Offline reconciliation using the compact crosswalk and synthetic official responses."""

from collections import Counter
from contextlib import redirect_stdout
import csv
from datetime import date, timedelta
from importlib import import_module
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

refresh = import_module("registers.local-government.refresh")


class Register(unittest.TestCase):
    def setUp(self):
        with (refresh.HERE / "councils.csv").open(encoding="utf-8", newline="") as stream:
            self.rows = list(csv.DictReader(stream))
        self.manifest = json.loads((refresh.HERE / "manifest.json").read_bytes())
        self.day = self.manifest["as_of"]

    def test_each_decision(self):
        snapshot = json.loads(refresh.review.SNAPSHOT.read_bytes())
        prior = {m["id"]: (c["nation"], m["name"], m["status"], m.get("reason", ""))
                 for c in snapshot["cohorts"] for m in c["members"]}
        counts = Counter(row["status"] for row in self.rows)
        self.assertEqual(self.manifest["counts"], dict(candidates=444, included=36, pending=346,
                                                       excluded=62, unresolved=0))
        self.assertEqual(counts, {"included": 36, "pending": 346, "excluded": 62})
        for row in self.rows:
            status = "website" if row["status"] == "included" else row["status"]
            self.assertEqual(prior.pop(row["id"]), (row["nation"], row["name"], status, row["reason"]))
            self.assertEqual(bool(row["ons_code"]), status != "excluded")
            self.assertEqual(bool(row["finder_slug"]), status == "website")
        self.assertFalse(prior)
        eligible = [r for r in self.rows if r["ons_code"]]
        self.assertEqual(len({r["ons_code"] for r in eligible}), 382)
        self.assertEqual(Counter(r["nation"] for r in eligible),
                         {"England": 317, "Wales": 22, "Scotland": 32, "Northern Ireland": 11})
        self.assertEqual(sum(r["county_code"] == "E10000030" for r in eligible), 11)
        self.assertEqual({r["id"] for r in eligible if r["planning_host_match"] == "no"},
                         {"planning:202", "planning:242", "planning:325", "planning:373"})
        self.assertEqual(sum(r["finder_scheme"] == "http" for r in eligible), 8)
        self.assertEqual({r["type"] for r in eligible if r["finder_slug"]}, {"MD"})
        self.assertEqual(Counter(r["reason"].split()[0] for r in self.rows if r["reason"]),
                         {"Ended": 50, "Combined": 11, "Regional": 1})

    def fixture(self, folder):
        areas, lookup, entities = [], [], []
        names = {r["ons_code"]: r["ons_name"] for r in self.rows}
        tags = {"Scotland": '<option data-id="x">{}</option>', "Wales": "<h2>{}</h2>",
                "Northern Ireland": '<div class="views-field-title">{}</div>'}
        pages = refresh.finder_pages()
        for row in self.rows:
            code = row["ons_code"]
            if code and row["type"] != "CTY":
                area = dict(LAD26CD=code, LAD26NM=names[code])
                areas.append(area)
                if code[0] in "EW":
                    parent = row["county_code"] or code
                    lookup.append(dict(area, CTYUA26CD=parent, CTYUA26NM=names[parent]))
            if row["nation"] != "England":
                continue
            key = int(row["id"].split(":")[1])
            item = {"entity": key, "dataset": "local-authority", "name": row["name"],
                    "local-authority-type": row["type"], "statistical-geography": row["planning_area"],
                    "start-date": row["start"], "end-date": row["end"]}
            if key in pages:
                host, slug = pages[key]
                self.assertEqual(row["finder_slug"], slug)
                item["website"] = "https://" + (host if row["planning_host_match"] == "yes" else "a.invalid")
                name = "Wirral Council" if key == 384 else row["name"]
                link = f'<a href="{row["finder_scheme"]}://{host}/">Go to {name} website</a>'
                (folder / f"{key}.html").write_text(link, encoding="utf-8")
            entities.append(item)
        for nation, filename in zip(tags, ("scotland", "wales", "ni"), strict=True):
            labels = [tags[nation].format(r["name"]) for r in self.rows if r["nation"] == nation]
            (folder / f"{filename}.txt").write_text("".join(labels), encoding="utf-8")
        england = dict(entities=entities, count=len(entities), count_is_capped=False, links={})
        (folder / "england.txt").write_text(json.dumps(england))
        old = [dict(LAD25CD=a["LAD26CD"], LAD25NM=a["LAD26NM"]) for a in areas]
        for filename, rows in (("gss", old), ("lad", areas), ("lookup", lookup)):
            data = {"features": [{"attributes": a} for a in rows]}
            (folder / f"{filename}.txt").write_text(json.dumps(data))
        (folder / "structure.html").write_text("317 local authorities in England")
        (folder / "changes.html").write_text("East Surrey Council and West Surrey Council, from 1 April 2027")

    def test_refresh_and_comparison(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            self.fixture(folder)
            current, candidate, manifest = refresh.build(folder, self.day, refresh.finder_pages())
            self.assertEqual(list(csv.DictReader(io.StringIO(candidate))), self.rows)
            self.assertEqual(manifest["counts"], self.manifest["counts"])
            self.assertFalse(refresh.compare(current, candidate, self.manifest))
            with redirect_stdout(io.StringIO()):
                self.assertTrue(refresh.compare(current, candidate, manifest))
            planning = folder / "england.txt"
            planning.write_text(planning.read_text().replace("a.invalid", "b.invalid"))
            _, _, changed = refresh.build(folder, self.day, refresh.finder_pages())
            self.assertNotEqual(manifest["sources"][-1], changed["sources"][-1])
            page = folder / "202.html"
            page.write_text(page.read_text().replace("liverpool.gov.uk", "changed.invalid"))
            with self.assertRaisesRegex(ValueError, "destination"):
                refresh.build(folder, self.day, refresh.finder_pages())

    def test_stale_replay(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            self.fixture(folder)
            (folder / "retrieved.txt").write_text(self.day)
            with (patch.object(refresh, "compare", return_value=False),
                  redirect_stdout(io.StringIO()) as output):
                today = date.fromisoformat(self.day) + timedelta(days=36)
                self.assertEqual(refresh.replay(folder, refresh.finder_pages(), today), 1)
                self.assertIn("Stale", output.getvalue())

    def test_gaps_and_reorganisation(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            self.fixture(folder)
            pages = refresh.finder_pages()
            with self.assertRaisesRegex(ValueError, "Surrey"):
                refresh.build(folder, "2027-04-01", pages)
            (folder / "scotland.txt").write_text("")
            with self.assertRaisesRegex(ValueError, "Scotland"):
                refresh.build(folder, self.day, pages)
            lookup = folder / "lookup.txt"
            data = json.loads(lookup.read_bytes())
            data["features"][0] = data["features"][1]
            lookup.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "duplicate"):
                refresh.geography(folder)


if __name__ == "__main__":
    unittest.main()
