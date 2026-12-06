"""Select the exact successful Release run attempt from GitHub's REST response."""
import json
import os
import sys

tag, revision, *pinned = sys.argv[1:]
repo = os.environ["GITHUB_REPOSITORY"]
response = json.load(sys.stdin)
runs = [response] if pinned else (
    run for page in response for run in page["workflow_runs"]
)
for run in runs:
    identity = [str(run["id"]), str(run["run_attempt"])]
    if (
        run["path"] == ".github/workflows/release.yml"
        and run["repository"]["full_name"] == repo
        and (run.get("head_repository") or {}).get("full_name") == repo
        and run["event"] == "push"
        and run["head_branch"] == tag
        and run["head_sha"] == revision
        and run["status"] == "completed"
        and run["conclusion"] == "success"
        and all(number.isascii() and number.isdigit() and int(number) > 0 for number in identity)
        and (not pinned or identity == pinned)
    ):
        print(*identity)
        break
else:
    sys.exit(f"No qualifying Release run for {tag} at {revision}")
