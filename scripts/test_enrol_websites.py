"""Offline enrolment tests. No requests leave the machine."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import enrol_websites as ew


def row(url, item="Q1", name="Example"):
    return {"url": url, "name": name, "evidence": f"https://www.wikidata.org/wiki/{item}"}


class OriginTests(unittest.TestCase):
    def test_normalises_to_https_origin(self):
        self.assertEqual(ew.origin("http://WWW.Example.co.uk/about?x=1"), "https://www.example.co.uk/")
        self.assertEqual(ew.origin("https://example.ac.uk:443/"), "https://example.ac.uk/")
        self.assertEqual(ew.origin("https://bücher.example/"), "https://xn--bcher-kva.example/")

    def test_refuses_platforms_addresses_and_odd_forms(self):
        for url in ("https://www.facebook.com/example", "https://example.wordpress.com/",
                    "https://en.wikipedia.org/wiki/X", "https://192.0.2.1/", "https://localhost/",
                    "ftp://example.org/", "https://user@example.org/", "https://example.org:8443/",
                    "not a url", "https://exa_mple.org/"):
            self.assertIsNone(ew.origin(url), url)

    def test_choose(self):
        self.assertEqual(ew.choose(["http://example.org", "https://www.example.org/x"]),
                         ("https://www.example.org/", "ok"))
        self.assertEqual(ew.choose(["https://a.example/", "https://b.example/"]), (None, "ambiguous"))
        self.assertEqual(ew.choose(["https://twitter.com/x"]), (None, "refused"))
        self.assertEqual(ew.choose([]), (None, "no_source"))


class BuildTests(unittest.TestCase):
    lists = {
        "banks-and-building-societies": ["100014"],
        "education": ["10000001", "10000002", "10031982"],
        "insurance": ["pra-1000986"],
        "local-government": ["gss:S12000005", "planning:26", "planning:27"],
        "manufacturing": ["01234567", "SC123456", "02000000", "03000000"],
        "transport": ["01234567"],
    }
    sources = {
        ("ukprn", "10000001"): [row("https://www.college.ac.uk", "Q10")],
        ("ukprn", "10000002"): [row("https://a.ac.uk"), row("https://b.ac.uk")],
        ("ukprn", "10031982"): [row("https://reviewed.example")],
        ("gss", "S12000005"): [row("http://www.council.scot/")],
        ("planning", "planning:26"): [{"url": "https://www.adur-worthing.gov.uk", "name": "Adur",
                                       "evidence": "https://www.planning.data.gov.uk/entity/26"}],
        ("planning", "planning:27"): [{"url": "https://www.adur-worthing.gov.uk", "name": "Worthing",
                                       "evidence": "https://www.planning.data.gov.uk/entity/27"}],
        ("company", "01234567"): [row("https://maker.example/", "Q20")],
        ("company", "SC123456"): [row("https://www.linkedin.com/company/x")],
        ("company", "03000000"): [row("https://opted.example/")],
        ("company", "100014"): [row("https://bank.example/")],
    }

    def build(self, reviewed=(), opted=(set(), set())):
        return ew.build(self.lists, self.sources, set(reviewed), opted, "2026-12-13")

    def test_enrols_only_sourced_unambiguous_members(self):
        entries, summary = self.build(reviewed={"planning:27"}, opted=({"opted.example"}, set()))
        keys = [e["key"] for e in entries]
        self.assertEqual(keys, ["ukprn:10000001", "gss:S12000005", "planning:26", "01234567"])
        council = next(e for e in entries if e["key"] == "gss:S12000005")
        self.assertEqual(council["source"], "https://www.council.scot/")
        self.assertTrue(council["evidence"].startswith("https://www.wikidata.org/wiki/"))
        self.assertEqual(summary["education"]["ambiguous"], 1)
        self.assertEqual(summary["education"]["reviewed_links"], 1)  # VISIT_KEYS exception
        self.assertEqual(summary["local-government"]["reviewed_links"], 1)
        self.assertEqual(summary["manufacturing"]["refused"], 1)
        self.assertEqual(summary["manufacturing"]["opted_out"], 1)
        self.assertEqual(summary["manufacturing"]["no_source"], 1)
        self.assertEqual(summary["insurance"]["no_source_rule"], 1)
        self.assertEqual(summary["insurance"]["method"], "none")

    def test_measured_sectors_are_never_enrolled(self):
        entries, summary = self.build()
        self.assertNotIn("banks-and-building-societies", {e["sector"] for e in entries})
        self.assertEqual(summary["banks-and-building-societies"]["no_source_rule"], 1)

    def test_shared_membership_and_shared_hosts(self):
        entries, summary = self.build()
        company = [e for e in entries if e["key"] == "01234567"]
        self.assertEqual(len(company), 1)
        self.assertEqual(company[0]["sector"], "manufacturing")
        self.assertEqual(summary["transport"]["enrolled_memberships"], 1)
        self.assertEqual(summary["transport"]["primary_entries"], 0)
        self.assertEqual(summary["manufacturing"]["primary_entries"], 2)  # 01234567 and 03000000
        self.assertEqual(ew.totals(entries, summary),
                         {"entries": len(entries), "distinct_urls": len({e["source"] for e in entries}),
                          "enrolled_memberships": sum(v["enrolled_memberships"] for v in summary.values())})
        councils = [e for e in entries if e["key"].startswith("planning:")]
        self.assertTrue(all(e.get("shared") for e in councils))
        self.assertEqual(len({e["source"] for e in councils}), 1)

    def test_key_opt_out(self):
        entries, summary = self.build(opted=(set(), {"ukprn:10000001"}))
        self.assertNotIn("ukprn:10000001", [e["key"] for e in entries])
        self.assertEqual(summary["education"]["opted_out"], 1)

    def test_opt_out_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "opt-out.txt"
            path.write_text("# comment\nWWW.Example.org  # host\n01234567\nplanning:26\n\n", encoding="utf8")
            self.assertEqual(ew.opt_outs(path), ({"example.org"}, {"01234567", "planning:26"}))
            with self.assertRaises(FileNotFoundError):
                ew.opt_outs(Path(tmp) / "absent")
            for bad in ("https://example.org/", "ukprn:abc", "www.example..org"):
                path.write_text(bad, encoding="utf8")
                with self.subTest(bad=bad), self.assertRaises(ValueError):
                    ew.opt_outs(path)

    def test_opt_out_aliases_in_build_and_check(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            policy = folder / "opt-out.txt"
            entries = folder / "entries.json"
            lists = {"education": ["10000001"]}
            (folder / "summary.json").write_text(json.dumps({"entries": 1, "distinct_urls": 1, "enrolled_memberships": 1,
                "sectors": {"education": {"members": 1, "enrolled_memberships": 1, "primary_entries": 1}}}), encoding="utf8")
            for item in ("10000001", "ukprn:10000001", "UKPRN:10000001",
                         "WWW.Example.org.", "example.org"):
                policy.write_text(item + " # withdrawal", encoding="utf-8-sig")
                blocked = ew.opt_outs(policy)
                for url in ("https://www.example.org/", "https://example.org/"):
                    with self.subTest(item=item, url=url):
                        sources = {("ukprn", "10000001"): [row(url)]}
                        result, summary = ew.build(lists, sources, set(), blocked, "2026-12-13")
                        self.assertEqual(result, [])
                        self.assertEqual(summary["education"]["opted_out"], 1)
                        entries.write_text(json.dumps([dict(key="ukprn:10000001", source=url, sector="education")]),
                                           encoding="utf8")
                        with patch.object(ew, "ENROLMENT", folder), patch.object(ew, "ENROLLED", entries), \
                                patch.object(ew, "members", return_value=lists), \
                                patch.object(ew, "opt_outs", return_value=blocked), \
                                self.assertRaisesRegex(SystemExit, "opted-out"):
                            ew.main(["--check"])


class FetchTests(unittest.TestCase):
    @staticmethod
    def bindings(*rows):
        return json.dumps({"results": {"bindings": [
            {"i": {"value": f"http://www.wikidata.org/entity/{i}"}, "n": {"value": n}, "w": {"value": w}}
            for i, n, w in rows]}}).encode()

    def count(self, n):
        return json.dumps({"results": {"bindings": [{"c": {"value": str(n)}}]}}).encode()

    def test_truncated_wikidata_result_is_rejected(self):
        cut = self.bindings(("Q1", "01234567", "https://a.example/"))[:-10]
        short = self.bindings(("Q1", "01234567", "https://a.example/"))
        with patch.object(ew, "_sparql", side_effect=[self.count(3), cut, self.count(3), short] * 2), \
                patch.object(ew.time, "sleep"):
            with self.assertRaisesRegex(RuntimeError, "incomplete"):
                ew.wikidata("company")

    def test_complete_wikidata_result(self):
        body = self.bindings(("Q1", "01234567", "https://a.example/"), ("Q2", "01234567", "https://www.a.example/"))
        with patch.object(ew, "_sparql", side_effect=[self.count(2), body]):
            found = ew.wikidata("company")
        self.assertEqual(len(found[("company", "01234567")]), 2)

    def test_planning_rejects_capped_or_short_results(self):
        page = {"count": 2, "count_is_capped": False, "links": {},
                "entities": [{"entity": 1, "organisation-entity": 5, "website": "https://a.gov.uk", "name": "A"}]}
        with patch.object(ew, "_get", return_value=json.dumps(page).encode()):
            with self.assertRaisesRegex(RuntimeError, "incomplete"):
                ew.planning()


class CommittedOutputTests(unittest.TestCase):
    def test_committed_enrolment_matches_member_lists(self):
        ew.main(["--check"])


if __name__ == "__main__":
    unittest.main()


class SummaryTotalsTests(unittest.TestCase):
    def test_check_rejects_totals_that_disagree_with_entries(self):
        summary = json.loads((ew.ENROLMENT / "summary.json").read_bytes())
        for field, value in (("entries", summary["entries"] + 1), ("distinct_urls", summary["entries"]),
                             ("enrolled_memberships", summary["entries"])):
            with tempfile.TemporaryDirectory() as tmp, self.subTest(field=field):
                folder = Path(tmp)
                (folder / "summary.json").write_text(json.dumps(dict(summary, **{field: value})), encoding="utf8")
                (folder / "opt-out.txt").write_text("", encoding="utf8")
                with patch.object(ew, "ENROLMENT", folder), self.assertRaisesRegex(SystemExit, "totals"):
                    ew.main(["--check"])
