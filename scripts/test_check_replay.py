import csv
import gzip
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from scripts.check_replay import (authorised_services, check, check_expanded, check_paired,
                                  comparison, mail_approvals, research_rows)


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

    def test_approval_window(self):
        with tempfile.TemporaryDirectory() as directory:
            register = Path(directory)
            self.assertEqual(mail_approvals(register, [], []), [])
            path = register / "evidence/mail-authorisations.csv"
            path.parent.mkdir()
            path.write_text("org_id,register_id,service_id,valid_from,valid_until\n"
                            "example,123,shared,2026-12-01,2026-12-02\n")
            members = [dict(id="example", register=dict(identifier="123"))]
            with self.assertRaisesRegex(ValueError, "approval"):
                mail_approvals(register, members, [])
            reviews = [dict(org_id="example", confidence="documented")]
            approvals = mail_approvals(register, members, reviews)
            study = dict(run_id="2026-12-01T135419Z", date="2026-12-01", finished_at="2026-12-03T00:59:59.123456789+01:00")
            self.assertEqual(authorised_services(study, approvals), {"example": "shared"})
            for change in (dict(finished_at="2026-12-03T00:00:00Z"), dict(finished_at=""),
                           dict(finished_at="2026-12-01T13:54:18Z"), dict(run_id="invalid"),
                           dict(run_id="2026-11-30T235959Z"), dict(date="2026-12-02")):
                self.assertEqual(authorised_services(study | change, approvals), {})

    def test_expanded_pairs(self):
        def summary(*states):
            orgs = [dict(coverage=dict(website_pq="no", has_mail_listed=bool(state)),
                         endpoints=[dict(role="mail", pq=state)]) for state in states]
            counts, _ = comparison(orgs)
            hosts = int("no" in states)
            smtp = dict(protocol="SMTP", hosts=dict(yes=0, no=hosts, unknown=0), largest_host=hosts,
                        shared_hosts=0, shared_organisations=0, controlled_hosts=None)
            return dict(run_id="example", comparison=counts, sectors=[dict(id="sector", comparison=counts)],
                        infrastructure=[dict(protocol="HTTPS"), smtp])

        run = summary("", "")
        run["causes"] = dict(missing=0, dns=0, smtp=0, ambiguous=0, timeout=0, mixed=0, collector=0, other=0)
        doc = dict(target=300, stretch_target=340, register=dict(documented=2))
        services = {"first": "shared", "second": "shared"}
        sectors = dict.fromkeys(services, "sector")
        expanded = dict(summary("no", "unknown"), authorised=2, observed=1, added=1, services=1,
                        observed_services=1, shared_pairs=1, gap=299, stretch_gap=339)
        check_expanded(run, expanded, doc, services, sectors)
        expanded["comparison"]["website"].update(no=1, unknown=1)
        check_expanded(run, expanded, doc, services, sectors)
        for change in (dict(observed=0), dict(services=2), dict(added=True), dict(observed_services=2),
                       dict(shared_pairs=0), dict(shared_pairs=2), dict(added=-1), dict(gap=300), dict(stretch_gap=340)):
            with self.subTest(change=change), self.assertRaisesRegex(ValueError, "expansion"):
                check_expanded(run, expanded | change, doc, services, sectors)
        with self.assertRaisesRegex(ValueError, "expansion"):
            check_expanded(run, expanded, doc, {}, sectors)
        with self.assertRaisesRegex(ValueError, "expansion"):
            check_expanded(run, dict(expanded, services=2), doc, dict(services, second="different"), sectors)
        with self.assertRaisesRegex(ValueError, "sector"):
            check_expanded(run, expanded, doc, services, dict(sectors, second="other"))
        for outcome in ("both", "website_only", "mail_only"):
            invalid = dict(expanded["comparison"], neither=0, **{outcome: 1})
            with self.subTest(outcome=outcome), self.assertRaisesRegex(ValueError, "impossible"):
                check_expanded(run, dict(expanded, comparison=invalid, sectors=[dict(id="sector", comparison=invalid)]),
                               doc, services, sectors)
        web, smtp = expanded["infrastructure"]
        for deps in ([], run["infrastructure"], [{}, smtp], [web, dict(smtp, largest_host=2)], [web, dict(smtp, shared_hosts=1)],
                     [web, dict(smtp, controlled_hosts=1)], [web, dict(smtp, shared_organisations=3)]):
            with self.subTest(deps=deps), self.assertRaisesRegex(ValueError, "infrastructure|SMTP"):
                check_expanded(run, dict(expanded, infrastructure=deps), doc, services, sectors)
        missing = dict(summary("unknown", "unknown"), authorised=2, observed=0, added=0, services=1,
                       observed_services=0, shared_pairs=0, gap=300, stretch_gap=340)
        check_expanded(run, missing, doc, services, sectors)
        with self.assertRaisesRegex(ValueError, "infrastructure"):
            check_expanded(run, dict(missing, infrastructure=[web, smtp]), doc, services, sectors)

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
                (lambda d: d.update(stretch_target=1), "metadata"),
                (lambda d: d["expanded"].pop(), "metadata"),
                (lambda d: d["expanded"].reverse(), "expansion"),
                (lambda d: d["expanded"][0].update(authorised=1), "expansion"),
                (lambda d: d["expanded"][0]["infrastructure"].clear(), "changed without authorisation"),
                (lambda d: d["runs"][0]["causes"].update(other=-1), "causes"),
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
            # Reproduce the previous paired schema, with its shorter CSV and no expanded series.
            current = coverage.read_bytes()
            legacy = json.loads(current)
            legacy["schema_version"] = 1
            del legacy["stretch_target"], legacy["expanded"]
            for row in legacy["runs"]:
                del row["causes"]
            coverage.write_text(json.dumps(legacy))
            rows = list(csv.reader(saved.decode().splitlines()))
            with table.open("w", newline="") as stream:
                writer = csv.writer(stream)
                writer.writerow(rows[0][:-4])
                for row in rows[1:]:
                    writer.writerow(["1", *row[1:-4]])
            check(raw, site)
            coverage.write_bytes(current)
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
