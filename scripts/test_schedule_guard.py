"""Exercise scheduling without invoking collection or contacting GitHub."""

from datetime import date
import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

from scripts import schedule_guard as guard
from scripts.reliability import window


def run_row(number, run_id, created):
    return dict(event="schedule", head_branch="main", run_number=number, id=run_id,
                created_at=created, run_attempt=1, conclusion="success")


def listing(*runs):
    return dict(total_count=len(runs), workflow_runs=list(runs))


class ScheduleGuard(unittest.TestCase):
    day = "2026-12-16"
    early = run_row(13, 49683468965, "2026-12-16T00:27:02Z")
    later = run_row(14, 49832681871, "2026-12-16T15:26:38Z")

    def test_delayed_pair_is_not_collected_twice_or_reassigned(self):
        with patch.object(guard, "scheduled_runs", return_value=listing(self.later, self.early)):
            guard.check(self.day, self.early["id"], 1)
            with self.assertRaisesRegex(SystemExit, "Duplicate schedule.*49683468965"):
                guard.check(self.day, self.later["id"], 1)
        audit = window([self.early, dict(self.later, conclusion="failure")],
                       date(2026, 12, 16), lambda _: {})
        self.assertEqual([row["status"] for row in audit["days"][:2]], ["ambiguous", "missing"])
        self.assertEqual(audit["consecutive"], 0)

    def test_distinct_day_and_api_scope(self):
        following = run_row(15, 50037215180, "2026-12-17T10:59:59Z")
        with patch.dict(guard.os.environ, GITHUB_REPOSITORY="owner/example"), patch.object(
                subprocess, "check_output", return_value=json.dumps(listing(following))) as api:
            guard.check("2026-12-17", following["id"], 1)
        api.assert_called_once_with(["gh", "api", "repos/owner/example/actions/workflows/scan.yml/runs"
                                    "?event=schedule&branch=main&created=2026-12-17&per_page=100"], timeout=30)

    def test_equal_timestamps_and_failed_first_run(self):
        earlier = dict(self.early, conclusion="failure")
        tied = dict(self.later, created_at=self.early["created_at"])
        with patch.object(guard, "scheduled_runs", return_value=listing(tied, earlier)):
            with self.assertRaisesRegex(SystemExit, "Duplicate"):
                guard.check(self.day, tied["id"], 1)

    def test_missing_wrong_or_partial_metadata_stops_collection(self):
        for response in (dict(listing(self.early), total_count=2),
                         listing(dict(self.early, head_branch="other")),
                         listing(dict(self.early, event="workflow_dispatch")),
                         listing(dict(self.early, created_at="2026-12-15T23:59:00Z")),
                         listing(dict(self.early, run_attempt=2)), listing()):
            with self.subTest(response=response), patch.object(guard, "scheduled_runs", return_value=response), \
                    patch.object(guard.time, "sleep"), self.assertRaises(SystemExit):
                guard.check(self.day, self.early["id"], 1)
        with patch.object(guard, "scheduled_runs") as api, self.assertRaisesRegex(SystemExit, "reruns"):
            guard.check(self.day, self.early["id"], 2)
        api.assert_not_called()

    def test_waits_for_current_run_to_appear(self):
        with patch.object(guard, "scheduled_runs", side_effect=[listing(), listing(self.early)]), \
                patch.object(guard.time, "sleep") as wait:
            guard.check(self.day, self.early["id"], 1)
        wait.assert_called_once_with(5)

    def test_schedule_checks_leave_manual_dispatch_alone(self):
        workflow = (Path(__file__).resolve().parents[1] / ".github/workflows/scan.yml").read_text(encoding="utf8")
        self.assertEqual(workflow.count("- cron:"), 1)
        self.assertIn('cron: "17 0 * * *"', workflow)
        steps = workflow.split("      - name: ")
        for text in ("scripts.schedule_guard", "GITHUB_RUN_ATTEMPT"):
            step, = [s for s in steps if text in s]
            self.assertIn("if: github.event_name == 'schedule'", step)
            self.assertLess(workflow.index(text), workflow.index("- name: Scan\n"))
        self.assertIn("workflow_dispatch:", workflow)
