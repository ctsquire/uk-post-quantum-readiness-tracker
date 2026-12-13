"""Offline enrolment tests. No requests leave the machine."""
import contextlib
from email.message import Message
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import AbstractHTTPHandler
from urllib.response import addinfourl

from scripts import daily_membership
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
        self.assertEqual(summary["insurance"]["no_source"], 1)
        self.assertEqual(summary["insurance"]["method"], "fca")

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
                        entries.write_text(json.dumps([dict(key="ukprn:10000001", source=url, sector="education", name="College",
                                                           evidence="https://www.wikidata.org/wiki/Q1")]),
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


EMAIL = "maintainer-test@example.invalid"
KEY = "test-key-5f2a9c1e"
CREDENTIALS = {"FCA_API_EMAIL": EMAIL, "FCA_API_KEY": KEY}


def fca_doc(*rows, status="FSR-API-02-01-00", message="Ok. Firm Found"):
    """Shaped like a Financial Services Register API response."""
    return json.dumps({"Status": status, "ResultInfo": {"page": "1", "per_page": "1", "total_count": "1"},
                       "Message": message, "Data": list(rows)}).encode()


def address(frn, website, kind="Principal Place of Business"):
    return {"URL": f"https://register.fca.org.uk/services/V0.1/Firm/{frn}/Address?Type=PPOB",
            "Website Address": website, "Phone Number": "+442070000000", "Country": "UNITED KINGDOM",
            "Postcode": "EC3M 1AA", "County": "", "Town": "London", "Address Line 4": "",
            "Address LIne 3": "", "Address Line 2": "", "Address Line 1": "1 Example Street",
            "Address Type": kind}


def firm(frn, name):
    return {"Name": f"https://register.fca.org.uk/services/V0.1/Firm/{frn}/Names", "FRN": frn,
            "Organisation Name": name, "Status": "Authorised", "Business Type": "Regulated"}


class FakeRegister:
    """Stands in for the HTTP layer. Maps an API path to a list of (status, body) replies."""

    def __init__(self, replies):
        self.replies = {k: list(v) for k, v in replies.items()}
        self.calls = []

    def __call__(self, url, headers):
        self.calls.append((url, dict(headers)))
        path = url[len(ew.FCA):]
        queue = self.replies.get(path)
        if not queue:
            return 404, b""
        return queue.pop(0) if len(queue) > 1 else queue[0]


class FcaTests(unittest.TestCase):
    def setUp(self):
        self.sleeps = []
        patcher = patch.object(ew.time, "sleep", side_effect=self.sleeps.append)
        patcher.start()
        self.addCleanup(patcher.stop)

    def run_fca(self, replies, frns=("1000986",), env=CREDENTIALS):
        fake = FakeRegister(replies)
        out = io.StringIO()
        with patch.object(ew, "_fca_request", fake), contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(out):
            found, reason = ew.fca_sources(list(frns), env)
        return found, reason, fake, out.getvalue()

    def test_lookup_maps_pra_keys_in_insurance_only(self):
        self.assertEqual(ew.lookup("insurance", "pra-1000986"), ("fca", "1000986", "pra-1000986"))
        for sector, key in (("insurance", "pra-01"), ("insurance", "1000986"), ("insurance", "pra-12a"),
                            ("manufacturing", "pra-1000986")):
            self.assertIsNone(ew.lookup(sector, key), (sector, key))

    def test_missing_credentials_skip_without_requests(self):
        for env in ({}, {"FCA_API_EMAIL": EMAIL}, {"FCA_API_KEY": KEY}, {"FCA_API_EMAIL": " ", "FCA_API_KEY": KEY}):
            found, reason, fake, _ = self.run_fca({}, env=env)
            self.assertEqual((found, reason, fake.calls), ({}, "no FCA credentials", []))

    def test_website_of_principal_place_of_business(self):
        replies = {"/Firm/1000986/Address": [(200, fca_doc(
                       address("1000986", "www.insurer.example"),
                       address("1000986", "www.claims-handler.example", "Complaints Contact")))],
                   "/Firm/1000986": [(200, fca_doc(firm("1000986", "Example Insurance Ltd")))]}
        found, reason, fake, _ = self.run_fca(replies)
        self.assertIsNone(reason)
        self.assertEqual(found[("fca", "1000986")], [{
            "url": "https://www.insurer.example", "name": "Example Insurance Ltd",
            "evidence": "https://register.fca.org.uk/s/search?q=1000986&type=Companies"}])
        url, headers = fake.calls[0]
        self.assertEqual(url, "https://register.fca.org.uk/services/V0.1/Firm/1000986/Address")
        self.assertEqual((headers["X-AUTH-EMAIL"], headers["X-AUTH-KEY"], headers["Accept"]),
                         (EMAIL, KEY, "application/json"))
        self.assertTrue(all(EMAIL not in u and KEY not in u for u, _ in fake.calls))

    def test_no_website_needs_no_name_lookup(self):
        replies = {"/Firm/1000986/Address": [(200, fca_doc(address("1000986", "")))]}
        found, reason, fake, _ = self.run_fca(replies)
        self.assertEqual((dict(found), reason, len(fake.calls)), ({}, None, 1))

    def test_rows_for_another_firm_are_ignored(self):
        replies = {"/Firm/1000986/Address": [(200, fca_doc(address("999999", "www.other.example")))]}
        found, _, _, _ = self.run_fca(replies)
        self.assertEqual(dict(found), {})

    def test_non_200_and_malformed_responses_are_no_source(self):
        replies = {"/Firm/1/Address": [(404, b"")],
                   "/Firm/2/Address": [(200, b"<html>maintenance</html>")],
                   "/Firm/3/Address": [(200, json.dumps({"Data": "none"}).encode())],
                   "/Firm/4/Address": [(200, b"[1, 2]")],
                   "/Firm/5/Address": [(200, fca_doc(address("5", "https://www.five.example/")))],
                   "/Firm/5": [(400, b"")]}
        found, reason, _, _ = self.run_fca(replies, frns=("1", "2", "3", "4", "5"))
        self.assertIsNone(reason)
        self.assertEqual(list(found), [("fca", "5")])
        self.assertEqual(found[("fca", "5")][0]["name"], "")  # build() falls back to the member key

    def test_rate_limit_is_retried_after_the_block(self):
        replies = {"/Firm/1000986/Address": [(429, b""), (200, fca_doc(address("1000986", "insurer.example")))],
                   "/Firm/1000986": [(503, b""), (200, fca_doc(firm("1000986", "Example")))]}
        found, reason, fake, _ = self.run_fca(replies)
        self.assertIsNone(reason)
        self.assertEqual(found[("fca", "1000986")][0]["url"], "https://insurer.example")
        self.assertEqual(len(fake.calls), 4)
        self.assertIn(ew.FCA_BLOCKED, self.sleeps)
        self.assertIn(5, self.sleeps)  # first server-error backoff

    def test_requests_are_paced(self):
        replies = {f"/Firm/{n}/Address": [(200, fca_doc())] for n in range(1, 4)}
        clock = iter(range(1000))
        with patch.object(ew.time, "monotonic", side_effect=lambda: next(clock) * 0.01):
            self.run_fca(replies, frns=("1", "2", "3"))
        self.assertEqual(len(self.sleeps), 2)
        self.assertTrue(all(0 < s <= ew.FCA_INTERVAL for s in self.sleeps))

    def test_lookup_that_keeps_failing_is_bounded(self):
        replies = {"/Firm/1/Address": [(500, b"")], "/Firm/2/Address": [(200, fca_doc(address("2", "two.example")))],
                   "/Firm/2": [(200, fca_doc(firm("2", "Two")))]}
        found, reason, fake, _ = self.run_fca(replies, frns=("1", "2"))
        self.assertIsNone(reason)
        self.assertEqual(list(found), [("fca", "2")])
        self.assertEqual(sum(u.endswith("/Firm/1/Address") for u, _ in fake.calls), 4)

    def test_rejected_or_unavailable_register_skips_the_source(self):
        found, reason, fake, _ = self.run_fca({"/Firm/1/Address": [(401, b"")]}, frns=("1", "2"))
        self.assertEqual((found, reason, len(fake.calls)), ({}, "FCA register rejected the credentials", 1))
        down = {f"/Firm/{n}/Address": [(None, b"")] for n in range(1, 10)}
        found, reason, fake, _ = self.run_fca(down, frns=[str(n) for n in range(1, 10)])
        self.assertEqual((found, reason), ({}, "FCA register unavailable"))
        self.assertEqual(len(fake.calls), ew.FCA_STREAK * 4)

    def test_redirect_does_not_forward_credentials_or_drop_source(self):
        headers = Message()
        headers["Location"] = "https://elsewhere.invalid/"
        response = addinfourl(io.BytesIO(), headers, ew.FCA, 302)
        response.msg = "Found"
        # Exercise urllib's actual redirect processing without opening a socket.
        with patch.object(AbstractHTTPHandler, "do_open", side_effect=[response]) as transport:
            found, reason = ew.fca_sources(["1"], CREDENTIALS)
        self.assertEqual((found, reason), ({}, "FCA register redirected the request"))
        transport.assert_called_once()
        request = transport.call_args.args[1]
        for header, value in (("X-auth-email", EMAIL), ("X-auth-key", KEY)):
            self.assertEqual(request.get_header(header), value)
            self.assertNotIn(header, request.headers)

    def test_reject_foreign_origins_and_header_controls(self):
        with patch.object(AbstractHTTPHandler, "do_open") as transport:
            for url in ("http://register.fca.org.uk/", "https://register.fca.org.uk.evil.invalid/"):
                with self.assertRaises(ew.FcaUnavailable):
                    ew._fca_request(url, {"X-AUTH-KEY": KEY})
            transport.assert_not_called()
        for value in (KEY + "\n", "\t" + KEY, KEY + "\r"):
            credentials, reason = ew.fca_credentials(dict(CREDENTIALS, FCA_API_KEY=value))
            self.assertIsNone(credentials)
            self.assertNotIn(KEY, reason)

    def test_malformed_successes_keep_last_verified_entries_and_apply_withdrawals(self):
        frns = [str(n) for n in range(1, 7)]
        previous = [dict(sector="insurance", key="pra-" + n, name="Example " + n,
                         source=f"https://insurer{n}.example/", evidence="https://evidence.example/",
                         checked="2026-12-06") for n in frns]
        lists = {"insurance": [e["key"] for e in previous]}
        for body in (b"<html>Maintenance</html>", b'{"Data": null}', b'{"Data": [1]}'):
            with self.subTest(body=body):
                replies = {f"/Firm/{n}/Address": [(200, body)] for n in frns}
                found, reason, fake, _ = self.run_fca(replies, frns)
                self.assertEqual((found, reason), ({}, "FCA register unavailable"))
                self.assertEqual(len(fake.calls), ew.FCA_STREAK)
                for opted, expected in [((set(), set()), previous),
                                        (({"insurer1.example"}, {"pra-2"}), previous[2:])]:
                    entries, stats = ew.build(lists, found, set(), opted, "2026-12-13", {"fca": reason}, previous)
                    self.assertEqual(entries, expected)
                    self.assertEqual(stats["insurance"]["opted_out"], len(previous) - len(expected))

    def test_valid_empty_data_resets_failure_count(self):
        client = ew.FcaRegister((EMAIL, KEY))
        invalid = [(200, b"bad")] * (ew.FCA_STREAK - 1)
        with patch.object(ew, "_fca_request", side_effect=invalid + [(200, fca_doc())] + invalid):
            for _ in invalid:
                self.assertIsNone(client.data("/"))
            self.assertEqual(client.data("/"), [])
            for _ in invalid:
                self.assertIsNone(client.data("/"))

    def test_credentials_never_appear_in_output_or_exceptions(self):
        def broken(request, timeout):
            if "/Firm/1/" in request.full_url:
                raise HTTPError(request.full_url, 500, "Server Error", {}, None)
            if "/Firm/2/" in request.full_url:
                raise ValueError(f"Invalid header value {request.get_header('X-auth-key')!r}")
            raise HTTPError(request.full_url, 401, "Unauthorized", {}, None)

        out = io.StringIO()
        with patch.object(ew._FCA_OPENER, "open", broken), contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(out):
            found, reason = ew.fca_sources(["1", "2", "3"], CREDENTIALS)
            self.assertEqual(reason, "FCA register rejected the credentials")
            register = ew.FcaRegister((EMAIL, KEY))
            with self.assertRaises(ew.FcaUnavailable) as raised:
                ew.fca(["3"], (EMAIL, KEY))
        text = out.getvalue() + reason + repr(register) + str(raised.exception) + repr(raised.exception)
        for secret in (EMAIL, KEY):
            self.assertNotIn(secret, text)
        self.assertEqual(ew.fca_credentials({"FCA_API_EMAIL": EMAIL, "FCA_API_KEY": "bad\nkey"}),
                         (None, "FCA credentials are not plain printable text"))


class FcaBuildTests(unittest.TestCase):
    lists = {"insurance": ["pra-1", "pra-121849", "pra-2", "pra-3", "pra-4", "pra-5"]}
    evidence = "https://register.fca.org.uk/s/search?q={}&type=Companies"

    def rows(self, frn, *urls, name="Insurer"):
        return [{"url": u, "name": name, "evidence": self.evidence.format(frn)} for u in urls]

    def test_fca_rows_go_through_the_usual_rules(self):
        sources = {("fca", "1"): self.rows("1", "https://www.one.example"),
                   ("fca", "121849"): self.rows("121849", "https://reviewed.example"),
                   ("fca", "2"): self.rows("2", "https://a.example", "https://b.example"),
                   ("fca", "3"): self.rows("3", "https://www.facebook.com/insurer"),
                   ("fca", "4"): self.rows("4", "https://opted.example")}
        entries, summary = ew.build(self.lists, sources, set(), ({"opted.example"}, set()), "2026-12-13")
        self.assertEqual(entries, [{"sector": "insurance", "key": "pra-1", "name": "Insurer",
                                    "source": "https://www.one.example/", "evidence": self.evidence.format(1),
                                    "checked": "2026-12-13"}])
        s = summary["insurance"]
        self.assertEqual((s["method"], s["enrolled_memberships"], s["reviewed_links"], s["ambiguous"], s["refused"],
                          s["opted_out"], s["no_source"]), ("fca", 1, 1, 1, 1, 1, 1))
        self.assertNotIn("status", s)

    def test_insurer_withdrawal_from_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "opt-out.txt"
            path.write_text("PRA-123\n", encoding="utf8")
            self.assertEqual(ew.opt_outs(path), (set(), {"pra-123"}))
            path.write_text("pra-01\n", encoding="utf8")
            with self.assertRaises(ValueError):
                ew.opt_outs(path)

    def test_key_opt_out(self):
        sources = {("fca", "1"): self.rows("1", "https://www.one.example")}
        entries, summary = ew.build(self.lists, sources, set(), (set(), {"pra-1"}), "2026-12-13")
        self.assertEqual((entries, summary["insurance"]["opted_out"]), ([], 1))

    def test_offline_rebuild_checks_insurer_evidence_and_skip_status(self):
        opted = (set(), set())
        previous = [dict(sector="insurance", key="pra-1", name="One", source="https://one.example/",
                         evidence=self.evidence.format(1), checked="2026-12-06")]
        for skipped in ({}, {"fca": "no FCA credentials"}):
            with self.subTest(skipped=skipped):
                entries, summary = ew.build(self.lists, {("fca", "1"): self.rows("1", "https://one.example")},
                                            set(), opted, "2026-12-13", skipped, previous)
                status = summary["insurance"].get("status", ew.FCA)
                report = dict(sectors=summary, sources={"fca-register": status}, **ew.totals(entries, summary))
                with contextlib.redirect_stdout(io.StringIO()):
                    ew.check(self.lists, opted, entries, report)
                for wrong in (self.evidence.format(2), "https://www.wikidata.org/wiki/Q1"):
                    with self.assertRaisesRegex(SystemExit, "invalid"):
                        ew.check(self.lists, opted, [dict(entries[0], evidence=wrong)], report)
                report["sources"]["fca-register"] = ew.FCA if skipped else "skipped: unavailable"
                with self.assertRaisesRegex(SystemExit, "summary"):
                    ew.check(self.lists, opted, entries, report)

    def test_skipped_source_keeps_previous_entries(self):
        previous = [{"sector": "insurance", "key": "pra-1", "name": "One", "source": "https://www.one.example/",
                     "evidence": self.evidence.format(1), "checked": "2026-12-06"},
                    {"sector": "insurance", "key": "pra-4", "name": "Four", "source": "https://opted.example/",
                     "evidence": self.evidence.format(4), "checked": "2026-12-06"},
                    {"sector": "education", "key": "ukprn:10000001", "name": "College",
                     "source": "https://college.example/", "evidence": "https://www.wikidata.org/wiki/Q1",
                     "checked": "2026-12-06"}]
        entries, summary = ew.build(self.lists, {}, set(), ({"opted.example"}, set()), "2026-12-13",
                                    {"fca": "no FCA credentials"}, previous)
        self.assertEqual(entries, previous[:1])
        report = dict(sectors=summary, sources={"fca-register": "skipped: no FCA credentials"},
                      **ew.totals(entries, summary))
        with contextlib.redirect_stdout(io.StringIO()):
            ew.check(self.lists, ({"opted.example"}, set()), entries, report)
        s = summary["insurance"]
        self.assertEqual(s["status"], "skipped: no FCA credentials")
        self.assertEqual((s["enrolled_memberships"], s["reviewed_links"], s["opted_out"], s["not_checked"], s["no_source"]),
                         (1, 1, 1, 3, 0))

    def test_refresh_without_credentials_exits_cleanly(self):
        """The whole refresh, with the other sources mocked: FCA is skipped and the run succeeds."""
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            enrolled = tmp / "enrolled.json"
            kept = {"sector": "insurance", "key": "pra-1000986", "name": "Kept Insurer",
                    "source": "https://www.kept.example/", "evidence": self.evidence.format(1000986),
                    "checked": "2026-12-06"}
            enrolled.write_text(json.dumps([kept]), encoding="utf8")
            out = io.StringIO()
            with patch.dict(ew.os.environ, {}, clear=True), patch.object(ew, "planning", return_value={}), \
                    patch.object(ew, "wikidata", return_value={}), patch.object(ew, "_fca_request") as http, \
                    patch.object(ew, "wikidata_names"), patch.object(ew, "ENROLLED", enrolled), \
                    patch.object(ew, "ENROLMENT", tmp / "enrolment"), contextlib.redirect_stdout(out):
                self.assertIsNone(ew.main([]))
            http.assert_not_called()
            report = json.loads((tmp / "enrolment/summary.json").read_text(encoding="utf8"))
            self.assertEqual(report["sources"]["fca-register"], "skipped: no FCA credentials")
            self.assertEqual(report["sectors"]["insurance"]["status"], "skipped: no FCA credentials")
            self.assertEqual(report["sectors"]["insurance"]["reviewed_links"], 2)
            self.assertEqual(json.loads(enrolled.read_text(encoding="utf8")), [kept])
            self.assertIn("skipped: no FCA credentials", out.getvalue())


class CommittedOutputTests(unittest.TestCase):
    def test_committed_enrolment_matches_member_lists(self):
        ew.main(["--check"])


class SummaryTotalsTests(unittest.TestCase):
    def test_check_rejects_missing_or_stale_insurance_reporting(self):
        summary = json.loads((ew.ENROLMENT / "summary.json").read_bytes())
        with tempfile.TemporaryDirectory() as tmp, patch.object(ew, "ENROLMENT", Path(tmp)):
            path = Path(tmp) / "summary.json"
            summary["sources"].pop("fca-register", None)
            path.write_text(json.dumps(summary), encoding="utf8")
            with self.assertRaisesRegex(SystemExit, "missing FCA source"):
                ew.main(["--check"])
            summary["sources"]["fca-register"] = "skipped: no FCA credentials"
            summary["sectors"]["insurance"]["not_checked"] = -1
            path.write_text(json.dumps(summary), encoding="utf8")
            with self.assertRaisesRegex(SystemExit, "skipped insurance summary"):
                ew.main(["--check"])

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


class CheckRebuildTests(unittest.TestCase):
    """Hand edits the reviewer showed slipping past the old --check."""

    def tamper(self, change_entries=None, change_summary=None):
        entries = json.loads(ew.ENROLLED.read_bytes())
        report = json.loads((ew.ENROLMENT / "summary.json").read_bytes())
        if change_entries:
            change_entries(entries)
        if change_summary:
            change_summary(report)
        ew.check(ew.members(), ew.opt_outs(), entries, report)

    def test_committed_outputs_pass(self):
        self.tamper()

    def test_rejects_hand_edits(self):
        def inflate(r):
            r["sectors"]["education"]["enrolled_memberships"] += 100
            r["enrolled_memberships"] += 100
        def held_back(r):
            r["sectors"]["education"]["ambiguous"] += 5
        def evidence(e):
            e[0]["evidence"] = "https://example.org/anything"
        def visit_key(e):
            (sector, key), _ = next(iter(sorted(daily_membership.VISIT_KEYS.items())))
            e.append(dict(e[0], sector=sector, key=ew.lookup(sector, key)[2]))
        def wrong_sector(e):
            e[0]["sector"] = "transport" if e[0]["sector"] != "transport" else "manufacturing"
        def evidence_scheme(e):
            e[0]["evidence"] = "https://www.planning.data.gov.uk/entity/1"
        def duplicate(e):
            e.append(dict(e[0]))
        def refused_host(e):
            e[0]["source"] = f"https://example.{ew.REFUSED[0]}/"
        for name, kwargs in (("inflated memberships", dict(change_summary=inflate)),
                             ("held-back counts", dict(change_summary=held_back)),
                             ("foreign evidence", dict(change_entries=evidence)),
                             ("VISIT_KEYS overlap", dict(change_entries=visit_key)),
                             ("wrong sector", dict(change_entries=wrong_sector)),
                             ("duplicate entry", dict(change_entries=duplicate)),
                             ("evidence from another scheme", dict(change_entries=evidence_scheme)),
                             ("refused platform host", dict(change_entries=refused_host))):
            with self.subTest(name), self.assertRaises(SystemExit):
                self.tamper(**kwargs)


class KeepDatesTests(unittest.TestCase):
    def test_unchanged_links_and_figures_keep_their_dates(self):
        old = [dict(sector="education", key="ukprn:10000001", source="https://a.example/",
                    evidence="https://www.wikidata.org/wiki/Q1", checked="2026-12-13", name="A")]
        old_report = {"checked": "2026-12-13", "entries": 1, "sectors": {}}
        new = [dict(old[0], checked="2026-12-20", name="A renamed"),
               dict(old[0], key="ukprn:10000002", checked="2026-12-20")]
        entries, report = ew.keep_dates(new, dict(old_report, checked="2026-12-20"), old, old_report)
        self.assertEqual([e["checked"] for e in entries], ["2026-12-13", "2026-12-20"])
        self.assertEqual(report["checked"], "2026-12-13")
        moved = [dict(old[0], source="https://b.example/", checked="2026-12-20")]
        entries, report = ew.keep_dates(moved, dict(old_report, entries=2, checked="2026-12-20"), old, old_report)
        self.assertEqual((entries[0]["checked"], report["checked"]), ("2026-12-20", "2026-12-20"))

    def test_unchanged_figures_in_a_different_key_order_leave_the_file_unchanged(self):
        old_report = {"checked": "2026-12-13", "sectors": {"education": {"members": 2, "enrolled_memberships": 1}}}
        new_report = {"checked": "2026-12-20", "sectors": {"education": {"enrolled_memberships": 1, "members": 2}}}
        _, report = ew.keep_dates([], new_report, [], old_report)
        self.assertEqual(ew.dump(report), ew.dump(old_report))


if __name__ == "__main__":
    unittest.main()
