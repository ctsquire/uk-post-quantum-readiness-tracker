"""Admit only the first scheduled Daily scan created on this UTC date."""

import json
import os
import subprocess
import time
from datetime import datetime, timezone
from pathlib import Path


def scheduled_runs(day):
    repo = os.environ["GITHUB_REPOSITORY"]
    query = (f"repos/{repo}/actions/workflows/scan.yml/runs"
             f"?event=schedule&branch=main&created={day}&per_page=100")
    return json.loads(subprocess.check_output(["gh", "api", query], timeout=30))


def check(day, run_id, attempt):
    if attempt != 1:
        raise SystemExit("Scheduled reruns cannot collect again")
    # The list endpoint may lag the start of this job. Never infer permission
    # to collect from an empty, truncated or unavailable response.
    for delay in (0, 5, 15):
        if delay:
            time.sleep(delay)
        response = scheduled_runs(day)
        runs = response["workflow_runs"]
        if response["total_count"] != len(runs):
            raise SystemExit("Incomplete scheduled run list")
        if any(r["event"] != "schedule" or r["head_branch"] != "main"
               or r["created_at"][:10] != day for r in runs):
            raise SystemExit("Unexpected run in the scheduled UTC date query")
        current = next((r for r in runs if r["id"] == run_id), None)
        if current is None:
            continue
        if current["run_attempt"] != 1:
            raise SystemExit("Scheduled reruns cannot collect again")
        first = min(runs, key=lambda r: (r["created_at"], r["run_number"]))
        if first["id"] != run_id:
            raise SystemExit(f"Duplicate schedule for {day} UTC. First run was {first['id']}. "
                             "Collection stopped. The date still fails the reliability audit.")
        return
    raise SystemExit(f"Cannot verify run {run_id} on {day} UTC. It may have crossed midnight.")


def main():
    day = datetime.now(timezone.utc).date().isoformat()
    check(day, int(os.environ["GITHUB_RUN_ID"]), int(os.environ["GITHUB_RUN_ATTEMPT"]))
    with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
        print(f"day={day}", file=output)


if __name__ == "__main__":
    main()
