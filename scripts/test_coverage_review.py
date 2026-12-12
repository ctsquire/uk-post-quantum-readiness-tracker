"""Offline tests only. No source downloads or issue writes."""

from datetime import date
import json
import unittest
from unittest.mock import Mock, patch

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

    def test_pra_uses_listing_and_compares_month(self):
        c = [cohort("Insurers"), cohort("Banks and building societies")]
        fake = Mock(return_value="/banks-list-2612.csv /building-societies-list-2612.csv "
                                 "/insurers-list-2612.csv /insurers-list-2701.csv")
        rows = cr.review(c, TODAY, fake)["rows"]
        fake.assert_called_once_with(cr.PRA)
        self.assertEqual(rows["Insurers"]["added"], ["insurers-2701"])
        self.assertEqual(rows["Banks and building societies"]["status"], "matched")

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
