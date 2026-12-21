"""Exercise the enrolment workflow's CI gate and notifications offline."""

import os
from pathlib import Path
import re
import subprocess
import tempfile
import textwrap
import unittest


WORKFLOW = Path(__file__).resolve().parents[1] / ".github/workflows/enrolment.yml"
RUN_URL = "https://github.com/owner/tracker/actions/runs/123"
TITLE = "Website enrolment automation needs attention"
BASH = Path(os.environ["ProgramFiles"], "Git/bin/bash.exe") if os.name == "nt" else "bash"


def workflow_script(name):
    workflow = WORKFLOW.read_text(encoding="utf8")
    step = workflow.split(f"- name: {name}\n", 1)[1].split("        run: |\n", 1)[1]
    return textwrap.dedent(re.split(r"(?m)^ {0,9}\S", step, maxsplit=1)[0])


class ChecksTest(unittest.TestCase):
    def gate(self, pr, checks="success", after=None):
        script = workflow_script("Wait for pull request CI and all required checks")
        stub = r"""
        gh() {
            case "$1" in
                run)
                    [[ "$*" == "run list --workflow ci.yml --branch proposal --event pull_request --commit abc "* ]] || return 2
                    echo "$PR_STATE" ;;
                api)
                    [[ "$2" == repos/owner/tracker/commits/abc/check-runs* ]] || return 2
                    [[ "$CHECKS" != api_error ]] || return 3
                    echo "$CHECKS" ;;
                *) return 2 ;;
            esac
        }
        # Two polls exercise both a transition and an expired wait.
        seq() { echo "1 2"; }
        sleep() { PR_STATE=$AFTER; }
        """
        with tempfile.TemporaryDirectory() as directory:
            env = dict(BRANCH="proposal", SHA="abc", GITHUB_REPOSITORY="owner/tracker",
                       GITHUB_OUTPUT="outputs", CHECKS=checks, PR_STATE=pr,
                       AFTER=pr if after is None else after)
            result = subprocess.run([BASH, "-e", "-c", stub + script], cwd=directory,
                                    env=env, capture_output=True, encoding="utf8")
            output = Path(directory, "outputs")
            return result, output.read_text() if output.exists() else ""

    def test_held_pr_has_no_jobs_even_when_dispatch_passed(self):
        result, output = self.gate("action_required")
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertEqual(output, "approval_needed=true\n")
        self.assertEqual(result.stdout.count("::notice::"), 1)

    def test_approval_or_pending_ci_can_finish(self):
        for state in ("action_required", "pending", "success"):
            with self.subTest(state=state):
                result, output = self.gate(state, after="success")
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(output, "")

    def test_missing_failed_or_unreadable_ci_blocks_merge(self):
        for pr, checks in (("", "success"), ("failure", "success"), ("success", "failure"),
                           ("success", "api_error"), ("success", "success\nfailure")):
            with self.subTest(pr=pr, checks=checks):
                result, output = self.gate(pr, checks)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(output, "")


def notify(refresh, merge, *, issue="", limit="", refresh_id="111", merge_id="222", approval=""):
    script = workflow_script("Open, update or close the tracking issue")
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
               GITHUB_REPOSITORY_OWNER="owner", RUN_URL=RUN_URL, APPROVAL_NEEDED=approval)
    output = subprocess.check_output([BASH, "-e", "-c", stub + script], env=env, encoding="utf8")
    return output.removesuffix("\0").split("\0") if output else []


class NotifyTest(unittest.TestCase):
    def test_held_ci_gives_approval_instructions(self):
        args = notify("success", "failure", approval="true")
        body = args[args.index("--body") + 1]
        self.assertIn("approve its workflows", body)
        self.assertIn(f"{RUN_URL}/job/222", body)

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
