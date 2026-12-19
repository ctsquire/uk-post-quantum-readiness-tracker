"""Exercise the workflow's actual notification shell with an offline gh stub."""

import os
from pathlib import Path
import re
import subprocess
import textwrap
import unittest


WORKFLOW = Path(__file__).resolve().parents[1] / ".github/workflows/enrolment.yml"
RUN_URL = "https://github.com/owner/tracker/actions/runs/123"
TITLE = "Website enrolment automation needs attention"
BASH = Path(os.environ["ProgramFiles"], "Git/bin/bash.exe") if os.name == "nt" else "bash"


def notify(refresh, merge, *, issue="", limit="", refresh_id="111", merge_id="222"):
    workflow = WORKFLOW.read_text(encoding="utf8")
    step = workflow.split("- name: Open, update or close the tracking issue\n        run: |\n", 1)[1]
    script = textwrap.dedent(re.split(r"(?m)^ {0,9}\S", step, maxsplit=1)[0])
    # Keep multiline Markdown and each command argument intact.
    stub = r"""
    gh() {
        if [[ $1 == issue && $2 == list ]]; then
            printf '%s' "$ISSUE"
        else
            printf '%s\0' "$@"
        fi
    }
    """
    env = dict(ISSUE=issue, REFRESH=refresh, MERGE=merge, LIMIT_EXCEEDED=limit,
               REFRESH_ID=refresh_id, MERGE_ID=merge_id, TRACKING_TITLE=TITLE,
               GITHUB_REPOSITORY_OWNER="owner", RUN_URL=RUN_URL)
    output = subprocess.check_output([BASH, "-e", "-c", stub + script], env=env, encoding="utf8")
    return output.removesuffix("\0").split("\0") if output else []


class NotifyTest(unittest.TestCase):
    def test_merge_failure_gives_the_same_guidance_on_create_and_comment(self):
        create = notify("success", "failure")
        comment = notify("success", "failure", issue="236")
        body = create[create.index("--body") + 1]
        self.assertEqual(create, ["issue", "create", "--title", TITLE, "--body", body, "--assignee", "owner"])
        self.assertEqual(comment, ["issue", "comment", "236", "--body", body])
        self.assertIn("refresh **success**, merge **failure**", body)
        self.assertIn(f"{RUN_URL}/job/222", body)
        self.assertIn("pull request", body.lower())
        self.assertIn("checks", body.lower())
        self.assertIn("branch rules", body.lower())
        self.assertNotIn("source", body.lower())
        self.assertNotIn("opt-out", body.lower())

    def test_refresh_advice_requires_confirmed_change_limit(self):
        for issue, action in (("", "create"), ("236", "comment")):
            for limit in ("true", "", "false"):
                with self.subTest(issue=issue, limit=limit):
                    args = notify("failure", "skipped", issue=issue, limit=limit)
                    self.assertEqual(args[:2], ["issue", action])
                    body = args[args.index("--body") + 1]
                    self.assertIn(f"{RUN_URL}/job/111", body)
                    if limit != "true":
                        self.assertIn("failed refresh step", body)
                    for phrase in ("run summary", "source", "opt-out"):
                        self.assertEqual(phrase in body.lower(), limit == "true", body)

    def test_missing_or_invalid_job_id_links_to_run(self):
        for refresh, merge, ids in (
            ("failure", "skipped", {"refresh_id": ""}),
            ("success", "failure", {"merge_id": ""}),
            ("success", "failure", {"merge_id": "0"}),
            ("success", "failure", {"merge_id": "123abc"}),
            ("success", "failure", {"merge_id": "https://attacker.invalid/123"}),
        ):
            with self.subTest(ids=ids):
                args = notify(refresh, merge, **ids)
                body = args[args.index("--body") + 1]
                self.assertIn(f"({RUN_URL})", body)
                self.assertNotIn("/job/", body)
                self.assertNotIn("attacker.invalid", body)

    def test_cancellation_does_not_diagnose_a_failure(self):
        for refresh, merge in (("cancelled", "skipped"), ("success", "cancelled")):
            with self.subTest(refresh=refresh, merge=merge):
                args = notify(refresh, merge, issue="236")
                self.assertEqual(args[:3], ["issue", "comment", "236"])
                body = args[args.index("--body") + 1]
                self.assertIn(f"({RUN_URL})", body)
                self.assertIn("cancelled", body)
                self.assertNotIn("opt-out", body)
                self.assertNotIn("pull request", body)

    def test_success_and_no_change_close_only_an_existing_issue(self):
        for merge in ("success", "skipped"):
            with self.subTest(merge=merge):
                self.assertEqual(notify("success", merge), [])
                self.assertEqual(notify("success", merge, issue="236"), [
                    "issue", "close", "236", "--comment",
                    f"Resolved: {RUN_URL} completed (refresh success, merge {merge}).",
                ])


if __name__ == "__main__":
    unittest.main()
