"""Offline participant intake tests."""

import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from scripts import participant_reports as reports

DAY = "2026-12-13"
ROW = dict(sector="education", id="00000007", repository_id=42, evidence="https://example.org/report")
REPORT = dict(schema_version=1, date=DAY, sector="education", id="00000007", observation="hybrid")


class ParticipantReports(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "participants.json"
        mock = patch.object(reports, "HTTPSConnection")
        self.conn = mock.start()
        self.addCleanup(mock.stop)
        self.response = self.conn.return_value.getresponse.return_value
        self.response.status = 200
        self.response.length = 0

    def collect(self, *rows):
        self.path.write_text(json.dumps(rows), encoding="utf-8")
        return reports.collect(reports.participants(self.path), DAY)

    def test_no_participants_no_network(self):
        self.assertEqual(self.collect(), [])
        self.conn.assert_not_called()

    def test_invalid_config_stops_before_fetching(self):
        for changes in (dict(repository_id=True), dict(repository_id=-1), dict(repository_id=0),
                        dict(repository_id="42"), dict(evidence="http://example.org/"),
                        dict(evidence="https://user@example.org/"), dict(url="https://other.test"),
                        dict(id=""), dict(id=1234), dict(sector="a/b")):
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                self.collect(dict(ROW, **changes))
        for duplicate in (dict(ROW, repository_id=66), dict(ROW, id="00000008")):
            with self.assertRaises(ValueError):
                self.collect(ROW, duplicate)
        self.conn.assert_not_called()

    def test_only_numeric_repository_id_and_raw_contents(self):
        for status in ("hybrid", "classical", "unknown"):
            raw = json.dumps(dict(REPORT, observation=status)).encode()
            self.response.read.return_value = raw
            self.assertEqual(self.collect(ROW), [dict(sector="education", id="00000007",
                             repository_id=42, status=status, sha256=hashlib.sha256(raw).hexdigest())])
        self.conn.assert_called_with("api.github.com", timeout=reports.TIMEOUT)
        self.conn.return_value.request.assert_called_with(
            "GET", "/repositories/42/contents/pqtracker.json",
            headers={"User-Agent": "uk-post-quantum-readiness-tracker",
                     "Accept": "application/vnd.github.raw+json"})
        self.response.read.assert_called_with(reports.MAX_BYTES + 1)
        self.conn.return_value.close.assert_called()

    def test_bad_reports_have_no_result_or_digest(self):
        raw = json.dumps(REPORT).encode()
        invalid = [b"null", b"[]", b"{", b"\xff", raw + b" " * reports.MAX_BYTES,
                   raw[:-1] + b', "schema_version":1}']
        for field, value in (("schema_version", True), ("schema_version", 2), ("date", "2026-12-12"),
                             ("date", "2026-12-14"), ("id", "7"), ("id", 7), ("sector", "retail"),
                             ("observation", "ready"), ("observation", []), ("extra", 1)):
            invalid.append(json.dumps(dict(REPORT, **{field: value})).encode())
        for payload in invalid:
            with self.subTest(payload=payload[:100]):
                self.response.read.return_value = payload
                result, = self.collect(ROW)
                self.assertEqual(result["status"], "unavailable")
                self.assertIsNone(result["sha256"])

    def test_no_redirect_and_skip_budget_exhaustion(self):
        self.response.status = 302
        self.assertEqual(self.collect(ROW)[0]["status"], "unavailable")
        self.response.read.assert_not_called()
        self.conn.return_value.request.assert_called_once()
        with patch.object(reports, "monotonic", side_effect=[0, reports.BUDGET + 1]):
            self.assertEqual(self.collect(ROW)[0]["status"], "unavailable")
        self.conn.return_value.request.assert_called_once()

    def test_timeout_does_not_mask_another_participant(self):
        self.response.read.side_effect = [TimeoutError, json.dumps(REPORT).encode()]
        result = self.collect(dict(ROW, repository_id=55, id="different"), ROW)
        self.assertEqual([r["status"] for r in result], ["unavailable", "hybrid"])
