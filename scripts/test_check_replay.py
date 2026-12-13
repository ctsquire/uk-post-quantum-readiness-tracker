import gzip
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from scripts.check_replay import check, check_paired, comparison, research_rows


class CandidateReplay(unittest.TestCase):
    def test_research_pairs(self):
        def org(web, *mail):
            endpoints = [dict(role="website", host="shared.example"), dict(role="login", pq="yes")]
            return dict(coverage=dict(website_pq=web, has_mail_listed=bool(mail)),
                        endpoints=endpoints + [dict(role="mail", pq=v) for v in mail])

        orgs = [org("yes", "yes", "yes"), org("yes", "no", "yes"), org("yes", "yes", "unknown"),
                org("yes", "no"), org("no", "yes"), org("no", "no", "no"),
                org("unknown"), org("unknown", "no"), org("yes", "no", "unknown")]
        orgs[0]["endpoints"][0]["host"] = "SHARED.example."
        counts, both_hosts = comparison(orgs)
        self.assertEqual(both_hosts, 1)
        self.assertEqual(counts, dict(
            total=9, paired=6, both=3, both_all_mail=1, website_only=1, mail_only=1, neither=1,
            no_mail=1, inconclusive=2, website=dict(yes=5, no=2, unknown=2), mail=dict(yes=4, no=3, unknown=1)))

    def test_research_legacy_build(self):
        with tempfile.TemporaryDirectory() as directory:
            site = Path(directory)
            (site / "index.html").write_text("<h1>Previous release</h1>")
            self.assertIsNone(research_rows(site, {}, []))
            (site / "research.html").touch()
            with self.assertRaisesRegex(ValueError, "incomplete research"):
                research_rows(site, {}, [])
            check_paired(site, {}, [], site, [])
            (site / "paired-coverage.html").touch()
            with self.assertRaisesRegex(ValueError, "incomplete paired coverage"):
                check_paired(site, {}, [], site, [])

    def test_candidate_reads_mixed_history(self):
        fixture = Path("cmd/pqtracker/testdata/raw/2026")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            raw, site = root / "raw", root / "site"
            year = raw / "2026"
            year.mkdir(parents=True)
            example = json.loads(Path("internal/dashboard/directory.json").read_bytes())[0]
            visits = [
                {"id": "example", "url": "https://example.test/", "at": "2026-12-01T03:00:00Z",
                 "connected": True, "key_exchange": "X25519"},
                {"id": example["number"], "url": example["source"], "at": "2026-12-01T03:00:01Z",
                 "connected": False},
            ]
            for path in fixture.iterdir():
                data = path.read_bytes()
                current = json.loads(data)
                current["schema"] = 3
                if path.name.endswith(".run.json"):
                    current["website_visits"] = visits
                    current["org_list_commit"] = "a" * 40
                    current["scanner_version"] = "v1.0.1+" + "b" * 40
                (year / path.name).write_text(json.dumps(current) + "\n")
                # A second stored run uses schema 1, without newer optional fields.
                older = json.loads(data.replace(b"2026-12-01", b"2026-11-30"))
                older["schema"] = 1
                data = json.dumps(older).encode()
                name = path.name.replace("2026-12-01", "2026-11-30")
                if name.endswith(".jsonl"):
                    name += ".gz"
                    data = gzip.compress(data)
                (year / name).write_bytes(data)
            subprocess.run(["go", "run", "./cmd/pqtracker", "build", "-raw", raw, "-out", site], check=True)
            check(raw, site)
            coverage = site / "data/paired-coverage.json"
            saved = coverage.read_bytes()
            for change, message in (
                (lambda d: d.update(target=1), "metadata"),
                (lambda d: d["register"].update(missing=-1), "register"),
                (lambda d: d["register"].update(oldest_review="2000-01-01"), "service or review date"),
                (lambda d: d["register"]["services"].append(
                    dict(category="group", service="Example", organisations=2)), "service or review date"),
                (lambda d: d["evidence"].append({}), "register or evidence"),
                (lambda d: d["runs"].reverse(), "outcomes"),
                (lambda d: d["runs"][0]["comparison"].update(paired=100), "outcomes"),
                (lambda d: d["runs"][1]["gaps"].update(both_unknown=999), "outcomes"),
                (lambda d: d["runs"][0]["infrastructure"][0].update(shared_hosts=999), "host counts"),
            ):
                with self.subTest(coverage=message):
                    doc = json.loads(saved)
                    change(doc)
                    coverage.write_text(json.dumps(doc))
                    with self.assertRaisesRegex(ValueError, "paired coverage " + message):
                        check(raw, site)
            coverage.write_bytes(saved)
            table = site / "data/paired-coverage.csv"
            saved = table.read_bytes()
            table.write_bytes(saved.replace(b",all,", b",wrong,"))
            with self.assertRaisesRegex(ValueError, "paired coverage CSV mismatch"):
                check(raw, site)
            table.write_bytes(saved)
            report = site / "data/research.json"
            saved = report.read_bytes()
            for change, message in (
                (lambda d: d["build"].update(raw_commit="wrong"), "build provenance"),
                (lambda d: d["runs"].reverse(), "research history"),
                (lambda d: d["runs"][0].update(scanner_version="invented"), "run provenance"),
                (lambda d: d["runs"][1].pop("scan_org_list_commit"), "run provenance"),
                (lambda d: d["runs"][1].pop("previous_run_id"), "run provenance"),
                (lambda d: d["runs"][0]["comparison"].update(paired=1), "research outcomes"),
                (lambda d: d["runs"][0].update(both_website_hosts=1), "research outcomes"),
                (lambda d: d["runs"][1]["sectors"][0]["comparison"].update(total=0), "research outcomes"),
                (lambda d: d["runs"][0]["services"].pop(), "research services"),
                (lambda d: d["runs"][0]["services"][0].update(hhi=10000), "provider concentration"),
                (lambda d: d["runs"][0]["services"][1].update(baseline_unknown=999), "algorithm counts"),
                (lambda d: d["runs"][1]["changes"].clear(), "research intervals"),
                (lambda d: d["runs"][1]["changes"][0].update(gains=999), "matched changes"),
            ):
                with self.subTest(message=message):
                    doc = json.loads(saved)
                    change(doc)
                    report.write_text(json.dumps(doc))
                    with self.assertRaisesRegex(ValueError, message):
                        check(raw, site)
            report.write_bytes(saved)
            table = site / "data/research.csv"
            saved = table.read_bytes()
            table.write_bytes(saved.replace(b"a" * 40, b"b" * 40))
            with self.assertRaisesRegex(ValueError, "research CSV mismatch"):
                check(raw, site)
            table.write_bytes(saved)
            html = site / "sector" / (example["sector"] + ".html")
            original = html.read_bytes()
            html.write_bytes(original.replace(b"Could not connect", b"Wrong outcome"))
            with self.assertRaisesRegex(ValueError, "incorrect rendered outcome"):
                check(raw, site)
            html.write_bytes(original)
            for name in ("index", "directory"):
                path = site / "data" / (name + ".json")
                saved = path.read_bytes()
                doc = json.loads(saved)
                if name == "index":
                    doc["runs"][0]["level_2_or_higher"] += 1
                else:
                    sector = next(s for s in doc["sectors"] if s["assessed"])
                    sector["history"][0]["level_counts"][0] += 1
                path.write_text(json.dumps(doc))
                with self.assertRaisesRegex(ValueError, "index totals|sector counts"):
                    check(raw, site)
                path.write_bytes(saved)
            # Even matching sector and national totals must agree with the original visit.
            index_path, directory_path = site / "data/index.json", site / "data/directory.json"
            index_bytes, directory_bytes = index_path.read_bytes(), directory_path.read_bytes()
            idx, directory = json.loads(index_bytes), json.loads(directory_bytes)
            idx["runs"][-1].update(hybrid=1, inconclusive=0)
            sector = next(s for s in directory["sectors"] if s["id"] == example["sector"])
            sector["history"][-1]["visit_counts"].update(hybrid=1, unknown=0)
            index_path.write_text(json.dumps(idx))
            directory_path.write_text(json.dumps(directory))
            with self.assertRaisesRegex(ValueError, "incorrect visit counts"):
                check(raw, site)
            index_path.write_bytes(index_bytes)
            directory_path.write_bytes(directory_bytes)
            old, summary = sorted((site / "data/runs").glob("*.json"))
            latest = site / "data/latest.json"
            for path in (old, summary, latest):
                with self.subTest(path=path.name):
                    saved = path.read_bytes()
                    result = json.loads(saved)
                    if path == old:
                        result["website_visits"] = visits
                    else:
                        del result["website_visits"]
                    path.write_text(json.dumps(result))
                    with self.assertRaisesRegex(ValueError, "latest.json" if path == latest else "website_visits"):
                        check(raw, site)
                    path.write_bytes(saved)
            saved_summary = summary.read_bytes()
            summary.write_text("{}")
            with self.assertRaisesRegex(ValueError, "run identity"):
                check(raw, site)
            summary.write_bytes(saved_summary)
            for records in year.glob("*.jsonl*"):
                with self.subTest(records=records.name):
                    original = records.read_bytes()
                    records.write_bytes(gzip.compress(b"") if records.suffix == ".gz" else b"")
                    with self.assertRaisesRegex(ValueError, "expected 1 observations, found 0"):
                        check(raw, site)
                    records.write_bytes(original)
            (site / "data/history.json").write_text("[]")
            with self.assertRaisesRegex(ValueError, "expected"):
                check(raw, site)
