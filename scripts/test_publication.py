from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import tempfile
from unittest import TestCase, mock
from urllib.error import HTTPError

from scripts import check_publication as monitor


SITE = "https://tracker.example"
FINISHED = datetime(2026, 12, 1, 3, 0, 1, tzinfo=timezone.utc)
EXPORT = {"run_id": "2026-12-01T030000Z", "finished_at": "2026-12-01T03:00:01Z"}


class PublicationTest(TestCase):
    def test_public_exports_and_threshold(self):
        with mock.patch.object(monitor, "read_export", return_value=EXPORT) as read:
            before = FINISHED + timedelta(hours=48, microseconds=-1)
            self.assertEqual(monitor.check(SITE, before)["status"], "fresh")
            self.assertEqual(read.call_args_list, [
                mock.call(f"{SITE}/data/latest.json"),
                mock.call(f"{SITE}/data/runs/2026-12-01T030000Z.json"),
            ])
            self.assertEqual(monitor.check(SITE, FINISHED + timedelta(hours=48))["status"], "stale")
            self.assertEqual(monitor.check(SITE, FINISHED - timedelta(seconds=1))["status"], "unavailable")

    def test_missing_or_inconsistent_publication(self):
        not_found = HTTPError(SITE, 404, "Not found", {}, None)
        for responses in [
            [not_found],
            [{}],
            [dict(EXPORT, run_id="../outside")],
            [dict(EXPORT, run_id="2026-02-30T030000Z")],
            [dict(EXPORT, run_id="\uff12\uff10\uff12\uff16-12-01T030000Z")],
            [EXPORT, dict(EXPORT, run_id="2026-12-02T030000Z")],
            [EXPORT, not_found],
            [EXPORT, dict(EXPORT, finished_at="2026-12-01T03:00:02Z")],
        ]:
            with self.subTest(responses=responses):
                with mock.patch.object(monitor, "read_export", side_effect=responses):
                    result = monitor.check(SITE, FINISHED + timedelta(hours=1))
                    self.assertEqual(result["status"], "unavailable")

    def test_retry_deduplication_and_recovery(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / "state.json"
            observe = mock.Mock(return_value={"status": "stale"})
            deliver = mock.Mock(side_effect=OSError("delivery failed"))
            with self.assertRaises(OSError):
                monitor.notify(state, observe, deliver)
            first_attempt = deliver.call_args.args[0]

            deliver.side_effect = None
            monitor.notify(state, observe, deliver)
            self.assertEqual(deliver.call_args.args[0], first_attempt)
            observe.return_value = {"status": "unavailable"}
            monitor.notify(state, observe, deliver)
            self.assertEqual(deliver.call_count, 2)

            observe.return_value = {"status": "fresh"}
            deliver.side_effect = OSError("delivery failed again")
            with self.assertRaises(OSError):
                monitor.notify(state, observe, deliver)
            recovered = deliver.call_args.args[0]
            self.assertEqual(recovered["event"], "recovered")
            self.assertEqual(recovered["incident_id"], first_attempt["incident_id"])
            deliver.side_effect = None
            monitor.notify(state, observe, deliver)
            self.assertEqual(deliver.call_args.args[0], recovered)
            self.assertEqual(json.loads(state.read_text()), {})
            monitor.notify(state, observe, deliver)
            self.assertEqual(deliver.call_count, 4)

            observe.return_value = {"status": "stale"}
            monitor.notify(state, observe, deliver)
            self.assertNotEqual(deliver.call_args.args[0]["incident_id"], first_attempt["incident_id"])

    def test_delivery_uses_stable_event_key(self):
        event = {"event": "recovered", "incident_id": "example", "status": "fresh"}
        with mock.patch.object(monitor, "build_opener") as build:
            send = build.return_value.open
            send.return_value.__enter__.return_value.status = 202
            monitor.post_event("https://example.test/alerts", event)
            request = send.call_args.args[0]
            self.assertEqual(request.get_method(), "POST")
            self.assertEqual(request.get_header("Idempotency-key"), "example:recovered")
            self.assertEqual(json.loads(request.data), event)
            send.return_value.__enter__.return_value.status = 500
            with self.assertRaises(OSError):
                monitor.post_event("https://example.test/alerts", event)
