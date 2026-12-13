"""Offline monthly register comparisons, including a local month-boundary history."""

from datetime import date
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch

from scripts import register_changes as changes

TODAY = date(2027, 1, 11)


def manifest(day="2026-12-12", included=1):
    return dict(schema_version=1, sector="retail", as_of=day, scope="SIC", limitations="Test",
                sources=[dict(name="Company data", url=changes.LANDING)],
                counts=dict(candidates=4, included=included, excluded=1, pending=3-included, unresolved=0))


class RegisterChanges(unittest.TestCase):
    def test_utc_month_end_classification_and_source_changes(self):
        def commit(when):
            env = dict(os.environ, GIT_AUTHOR_DATE=when, GIT_COMMITTER_DATE=when)
            subprocess.run(["git", "add", "registers"], check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.test",
                            "commit", "-qm", "snapshot"], env=env, check=True)

        with tempfile.TemporaryDirectory() as folder:
            before = Path.cwd()
            try:
                os.chdir(folder)
                subprocess.run(["git", "init", "-q", "-b", "main"], check=True)
                path = Path("registers/retail/manifest.json")
                path.parent.mkdir(parents=True)
                path.write_text(json.dumps(manifest()))
                commit("2026-12-31T23:59:59Z")
                latest = manifest("2027-01-02", 2)
                latest["sources"].append(dict(name="Other evidence", url="https://example.test/file"))
                path.write_text(json.dumps(latest))
                commit("2027-01-03T00:00:00Z")
                report = changes.review(TODAY, lambda: TODAY)
            finally:
                os.chdir(before)
        self.assertEqual(report["baseline_date"], "2026-12-31")
        row = report["sectors"]["retail"]
        self.assertEqual(row["delta"], dict(candidates=0, included=1, pending=-1, excluded=0, unresolved=0))
        self.assertIn("sources", row["changed"])
        self.assertEqual(row["bulk"], "newer")
        self.assertEqual(report["sectors"]["insurance"]["current"]["status"], "missing")
        self.assertIsNone(report["sectors"]["insurance"]["delta"])
        self.assertIn("newer", changes.summary(report))

    def test_unavailable_history_and_listing_never_imply_zero(self):
        with patch.object(changes, "baseline", return_value=(None, set())), \
                patch.object(Path, "read_bytes", return_value=json.dumps(manifest()).encode()):
            report = changes.review(TODAY, Mock(side_effect=TimeoutError))
        row = report["sectors"]["retail"]
        self.assertIsNone(row["delta"])
        self.assertEqual(row["bulk"], "unavailable")
        self.assertEqual(row["previous"]["status"], "unavailable")
        self.assertEqual(report["sectors"]["insurance"]["current"]["status"], "invalid")

    def test_stale_threshold_and_bulk_input_date(self):
        for day, stale in (("2026-10-13", False), ("2026-10-12", True)):
            data = manifest(day)
            data["sources"][0]["parts"] = [
                dict(url=f"https://{changes.HOST}/BasicCompanyData-2026-10-10-part1_7.zip")]
            current = changes.read_manifest(json.dumps(data), "retail", TODAY)
            row = changes.comparison(current, dict(status="missing"), TODAY, "2026-10-11")
            self.assertEqual(row["stale"], stale)
            self.assertEqual(row["bulk"], "newer")
        data["counts"]["included"] = 20
        self.assertEqual(changes.read_manifest(json.dumps(data), "retail", TODAY)["status"], "invalid")

    @patch.object(changes, "HTTPSConnection")
    def test_single_fixed_listing_only(self, connection):
        response = connection.return_value.getresponse.return_value
        response.status = 200
        link = b'<a href="BasicCompanyDataAsOneFile-2027-01-10.zip">Download</a>'
        response.read.return_value = link + b'<a href="https://example.test/company">Other</a>'
        self.assertEqual(changes.landing_date(), date(2027, 1, 10))
        connection.assert_called_once_with("download.companieshouse.gov.uk", timeout=25)
        connection.return_value.request.assert_called_once_with("GET", "/en_output.html")
        for status, data in ((301, link), (200, b""), (200, link + link.replace(b"01-10", b"01-11"))):
            response.status, response.read.return_value = status, data
            with self.assertRaises(ValueError):
                changes.landing_date()
