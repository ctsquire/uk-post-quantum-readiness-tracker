"""Offline tests only. No source downloads or issue writes."""

from datetime import date, datetime, timezone
from http.client import IncompleteRead
import json
import unittest
from unittest.mock import Mock, patch
from urllib.error import HTTPError

from scripts import coverage_review as cr

TODAY = date(2026, 12, 12)


def cohort(name="Scottish councils", as_of="2026-12-12"):
    return dict(source=cr.SOURCES[name], as_of=as_of,
                members=[dict(name="Example Council", id="gss:S12000000", status="pending")])


class Registers(unittest.TestCase):
    def test_only_exact_sources_no_redirect(self):
        with patch.object(cr, "build_opener") as opener, self.assertRaises(ValueError):
            cr.download(cr.GOV + "?page=3&unexpected=1")
        opener.assert_not_called()
        self.assertIsNone(cr.NoRedirect().redirect_request())
        request = Mock()
        report = cr.review([dict(cohort(), source="https://example.test/member")], TODAY, request)
        request.assert_not_called()
        self.assertEqual(report["skipped"], 1)

    def test_names_markup_outage_and_dates(self):
        def compare(page, as_of="2026-12-12"):
            source = cohort(as_of=as_of)
            return cr.review([source], TODAY, lambda url: page)["rows"]["Scottish councils"]

        tag = '<option data-id="x"> Example   Council </option>'
        self.assertEqual(compare(tag + "<script>noise</script>")["status"], "matched")
        self.assertFalse(compare(tag, "2026-09-13")["stale"])
        self.assertTrue(compare(tag, "2026-09-12")["stale"])
        change = compare(tag.replace("Example", "Changed"))
        self.assertEqual(change["removed"], ["Example Council"])
        self.assertEqual(change["added"], ["Changed Council"])
        self.assertEqual(compare(tag * 2)["status"], "changed")
        self.assertEqual(compare("<html>temporary error</html>")["status"], "unavailable")
        rows = cr.review([cohort()], TODAY, Mock(side_effect=TimeoutError))["rows"]
        self.assertEqual(rows["Scottish councils"]["status"], "unavailable")

    def fetch(self, status, headers=None, body=b""):
        """Run the real download against a stubbed response from the approved source."""
        response = Mock(status=status, headers=headers or {})
        response.read.return_value = body
        opener = Mock()
        opener.open.return_value.__enter__ = Mock(return_value=response)
        opener.open.return_value.__exit__ = Mock(return_value=False)
        if status >= 300:
            opener.open.side_effect = HTTPError("https://example.test", status, "private text", headers or {}, None)
        with patch.object(cr, "build_opener", return_value=opener):
            report = cr.review([cohort()], TODAY)
        self.assertEqual(opener.open.call_count, 1)  # A refusal is never retried.
        return report

    def test_unavailable_response_is_explained_without_content(self):
        for status, headers, body, error, detail in (
            (202, {"x-amzn-waf-action": "challenge"}, b"", "Unavailable",
             "HTTP 202, 0 bytes, site asked for a browser check"),
            (202, {}, b"<b>secret</b>", "Unavailable", "HTTP 202, 13 bytes"),
            (200, {}, b"", "Unavailable", "HTTP 200, 0 bytes"),
            (200, {"x-amzn-waf-action": "challenge"}, b'<option data-id="x">Example Council</option>',
             "Unavailable", "HTTP 200, 44 bytes, site asked for a browser check"),
            (200, {}, b"<b>secret</b>", "ValueError", "13 characters read, not recognised as the register"),
            (405, {"x-amzn-waf-action": "captcha"}, b"", "HTTPError", "HTTP 405, site asked for a browser check"),
            (403, {"x-amzn-waf-action": "<script>"}, b"", "HTTPError", "HTTP 403"),
        ):
            with self.subTest(status=status, headers=headers, body=body):
                report = self.fetch(status, headers, body)
                row = report["rows"]["Scottish councils"]
                self.assertEqual((row["status"], row["error"], row["detail"]), ("unavailable", error, detail))
                self.assertEqual(cr.reasons(report), ["- Scottish councils · " + detail])
                self.assertNotIn("secret", json.dumps(report))
                self.assertNotIn("private", json.dumps(report))

    def test_connection_failures_are_not_called_layout_changes(self):
        first = json.dumps(dict(current_page=1, pages=2, total=2, results=[]))
        for error in (TimeoutError, ConnectionResetError, IncompleteRead(b"private")):
            name = getattr(error, "__name__", type(error).__name__)
            with self.subTest(error=name):
                rows = cr.review([cohort()], TODAY, Mock(side_effect=error))["rows"]
                self.assertEqual(rows["Scottish councils"]["detail"], f"no complete response ({name})")
                # The second GOV.UK page fails after the first has loaded.
                rows = cr.review([dict(cohort("Governments"), scope="Departments")], TODAY, Mock(side_effect=[first, error]))["rows"]
                self.assertEqual(rows["Governments"]["detail"], f"no complete response ({name})")
        report = self.fetch(200, body=b"\xff")
        self.assertEqual(cr.reasons(report), ["- Scottish councils · no complete response (UnicodeDecodeError)"])

    def test_reason_does_not_change_the_issue_finding(self):
        first = self.fetch(202, {"x-amzn-waf-action": "challenge"})
        later = self.fetch(503)
        self.assertNotEqual(cr.reasons(first), cr.reasons(later))
        self.assertEqual(cr.issue_change(first, [], "run"), cr.issue_change(later, [], "run"))
        page = '<option data-id="x">Example Council</option>'
        self.assertEqual(cr.reasons(cr.review([cohort()], TODAY, lambda url: page)), [])

    def test_scottish_supplement_is_separate_and_restricted(self):
        source = cohort("Scottish health")
        source["members"][0]["name"] = "Example Health Board"
        sources = [cohort(), source, cohort("Governments")]
        fetch = Mock(side_effect=['<option data-id="x">Example Council</option>',
                                  '<h3>Example Health Board</h3>'])
        checked = datetime(2026, 12, 12, 13, tzinfo=timezone.utc)
        report = cr.scottish_review(sources, checked, fetch)
        self.assertEqual(report["checked_at"], "2026-12-12T13:00:00+00:00")
        self.assertEqual(report["kind"], "supplementary-scottish-register-review")
        self.assertEqual(set(report["rows"]), set(cr.SCOTTISH))
        self.assertNotIn("skipped", report)
        self.assertEqual([call.args[0] for call in fetch.call_args_list],
                         [cr.SOURCES[name] for name in cr.SCOTTISH])
        for name in cr.SCOTTISH:
            row = report["rows"][name]
            self.assertEqual((row["status"], row["observed_count"], row["snapshot_count"]),
                             ("matched", 1, 1))
            self.assertEqual(row["source"], cr.SOURCES[name])
            self.assertEqual(row["dates"], ["2026-12-12"])
            self.assertTrue(row["digest"])
        with self.assertRaises(ValueError):
            cr.summary(report)
        with patch.object(cr.subprocess, "check_output") as query, self.assertRaises(ValueError):
            cr.sync(report)
        query.assert_not_called()
        with self.assertRaises(ValueError):
            cr.review(sources, TODAY, fetch, names=("unapproved",))
        with self.assertRaises(ValueError):
            cr.scottish_review(sources, datetime(2026, 12, 12), fetch)

    def test_scottish_supplement_does_not_hide_refusals_or_changes(self):
        source = cohort("Scottish health", as_of="2026-09-12")
        source["members"][0]["name"] = "Example Health Board"
        fetch = Mock(side_effect=[cr.Unavailable("HTTP 202, 0 bytes, site asked for a browser check"),
                                  '<h3>Example Health Board</h3><h3>New Health Board</h3>'])
        report = cr.scottish_review([cohort(), source], datetime(2026, 12, 12, tzinfo=timezone.utc), fetch)
        unavailable = report["rows"]["Scottish councils"]
        self.assertEqual(unavailable["status"], "unavailable")
        self.assertNotIn("observed_count", unavailable)
        self.assertNotIn("digest", unavailable)
        changed = report["rows"]["Scottish health"]
        self.assertEqual((changed["status"], changed["added"], changed["removed"], changed["observed_count"]),
                         ("changed", ["New Health Board"], [], 2))
        self.assertTrue(changed["stale"])
        self.assertEqual(changed["dates"], ["2026-09-12"])
        self.assertEqual(fetch.call_count, 2)

    def test_pra_uses_listing_and_compares_month(self):
        c = [cohort("Insurers"), cohort("Banks and building societies")]
        fake = Mock(return_value="/banks-list-2612.csv /building-societies-list-2612.csv "
                                 "/insurers-list-2612.csv /insurers-list-2701.csv")
        rows = cr.review(c, TODAY, fake)["rows"]
        fake.assert_called_once_with(cr.PRA)
        self.assertEqual(rows["Insurers"]["added"], ["insurers-2701"])
        self.assertEqual(rows["Banks and building societies"]["status"], "matched")

    def test_unchanged_ofgem_listing_cannot_renew_effective_date(self):
        source = cohort("GB electricity", as_of="2026-09-30")
        link = cr.SOURCES["GB electricity"].removeprefix("https://www.ofgem.gov.uk")
        page = f'<time datetime="{cr.OFGEM_UPDATE}T00:00:00Z"></time><a href="{link}">PDF</a>'
        fetch = Mock(return_value=page)
        report = cr.review([source], date(2027, 1, 1), fetch)
        row = report["rows"]["GB electricity"]
        self.assertEqual((row["status"], row["stale"], row["dates"]),
                         ("matched", True, ["2026-09-30"]))
        fetch.assert_called_once_with(cr.OFGEM)
        self.assertTrue(any("GB electricity" in line and "over 90 days old" in line
                            for line in cr.summary(report)))

    def test_licence_class_and_separate_sample(self):
        source = cohort("Airlines")
        source["members"][0].update(reason="Type A.", name="Example Air")
        sample = dict(cohort(), source="https://example.test/company/12345678")
        fetch = Mock(return_value="Type A licence holders Type B licence holders <h4>Example Air</h4>"
                                  "Air transport licence holders <h4>Outside</h4>")
        result = cr.review([source, sample], TODAY, fetch)
        self.assertEqual(result["skipped"], 1)
        self.assertEqual(result["rows"]["Airlines"]["added"], [("Type B", "Example Air")])
        fetch.assert_called_once_with(cr.SOURCES["Airlines"])

    def test_government_pagination_cannot_redirect_or_silently_truncate(self):
        org = dict(id="example", format="Ministerial department", title="Office",
                   details=dict(slug="office", govuk_status="live"))
        page = dict(current_page=1, pages=2, total=2, next_page_url="https://example.test/",
                    results=[org])
        fetch = Mock(return_value=json.dumps(dict(page, current_page=2, results=[dict(org, id="second")])))
        self.assertEqual(len(cr.government(json.dumps(page), fetch)), 2)
        fetch.assert_called_once_with(cr.GOV + "?page=2")
        for rows in ([], [org]):
            with self.assertRaises(ValueError):
                cr.government(json.dumps(page), lambda url: json.dumps(dict(page, current_page=2, results=rows)))

    def test_single_issue_even_after_manual_close(self):
        report = dict(rows={name: dict(status="matched", stale=False, dates=["2026-12-12"])
                            for name in cr.SOURCES})
        self.assertIsNone(cr.issue_change(report, [], "run"))
        row = report["rows"]["NHS trusts"]
        row.update(status="changed", digest="123", added=["@untrusted"])
        suffix, payload = cr.issue_change(report, [], "run")
        self.assertEqual(suffix, "")
        self.assertNotIn("@untrusted", payload["body"])
        issue = dict(user={"login": "github-actions[bot]"}, state="closed", number=123,
                     body="Keep\n" + payload["body"] + "\nNotes")
        self.assertIsNone(cr.issue_change(report, [issue], "rerun"))
        row.update(status="unavailable")
        suffix, update = cr.issue_change(report, [issue], "run")
        self.assertEqual((suffix, update["state"]), ("/123", "open"))
        self.assertTrue(update["body"].startswith("Keep") and update["body"].endswith("Notes"))
        row.update(status="matched")
        self.assertEqual(cr.issue_change(report, [issue], "run")[1]["state"], "closed")
        with self.assertRaises(ValueError):
            cr.issue_change(report, [issue, issue], "run")
        del report["rows"]["NHS trusts"]
        with self.assertRaises(ValueError):
            cr.issue_change(report, [issue], "run")


# Temporary branch-only diagnostic. Never used by main/PR/scheduled runs.
# This deliberately exercises the exact approved downloader from the same
# GitHub-hosted context, without any report/sync or issue-write permissions.
import os
from pathlib import Path


@unittest.skipUnless(
    os.environ.get("GITHUB_ACTIONS") == "true"
    and os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
    and os.environ.get("GITHUB_REF") == "refs/heads/probe-186-hosted-scotland-20270101",
    "manual temporary branch hosted probe only",
)
class HostedScottishProbe(unittest.TestCase):
    def test_original_approved_sources(self):
        cohorts = [c for p in sorted(Path("data/coverage").glob("*.json"))
                   for c in json.loads(p.read_bytes())["cohorts"]]
        checked_at = datetime.now(timezone.utc)
        report = cr.scottish_review(cohorts, checked_at)
        print("HOSTED_SCOTTISH_READ_ONLY", json.dumps(report, sort_keys=True), flush=True)
        for name in cr.SCOTTISH:
            with self.subTest(name=name):
                row = report["rows"][name]
                self.assertEqual(row["status"], "matched")
                self.assertFalse(row["stale"])
                self.assertEqual(row["snapshot_count"], row["observed_count"])
