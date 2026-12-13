"""Audit the last seven UTC schedule dates using published, read-only evidence."""
import json
import os
import re
import subprocess
import sys
from datetime import date, datetime, timedelta, timezone
from pathlib import Path
from urllib.request import urlopen

from scripts.verify_visits import verify

REPO = "ctsquire/uk-post-quantum-readiness-tracker"
SITE = "https://ctsquire.github.io/uk-post-quantum-readiness-tracker/"


def api(path):
    return json.loads(subprocess.check_output([
        "gh", "api", f"repos/{REPO}/{path}", "-H", "Accept: application/vnd.github.raw+json"
    ], timeout=40))


def read(path, revision):
    return api(f"contents/{path}?ref={revision}")


def enrolled(revision):
    """Enrolled websites shipped with a collector revision. Older releases have none."""
    names = {item["name"] for item in api(f"contents/internal/dashboard?ref={revision}")}
    return read("internal/dashboard/enrolled.json", revision) if "enrolled.json" in names else []


def proof(run):
    prefix = f"attempts/{run['id']}-{run['run_attempt']}/"
    publication = read(prefix + "candidate.json", "pages-archive")
    success = read(prefix + "success.json", "pages-archive")
    if (publication["run"] != str(run["id"]) or publication["attempt"] != str(run["run_attempt"])
            or publication["sha256"] != success["sha256"] or not success["succeeded_at"]):
        raise ValueError("unmatched publication receipts")
    raw = publication["raw"]
    files = api(f"commits/{raw}")["files"]
    paths = [f["filename"] for f in files if f["status"] == "added" and f["filename"].endswith(".run.json")]
    if len(paths) != 1:
        raise ValueError("expected one new raw pair")
    records = paths[0].removesuffix(".run.json") + ".jsonl.gz"
    if len(files) != 2 or not any(f["status"] == "added" and f["filename"] == records for f in files):
        raise ValueError("missing paired observations")
    meta = read(paths[0], raw)
    key = meta["run_id"]
    if (not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{6}Z", key)
            or paths[0] != f"data/raw/{key[:4]}/{key}.run.json"
            or not run["created_at"] <= meta["started_at"][:19] + "Z" <= run["updated_at"]
            or meta["schema"] < 3):
        raise ValueError("unrelated or pre-collection metadata")
    revision = meta["scanner_version"].split("+")[-1]
    if not re.fullmatch("[0-9a-f]{40}", revision):
        raise ValueError("unpinned collector")
    counts = verify(meta, read("internal/dashboard/directory.json", revision), enrolled(revision))
    with urlopen(f"{SITE}data/runs/{key}.json", timeout=30) as response:
        public = json.load(response)
    if (public["run_id"] != key or public["scanner_version"] != meta["scanner_version"]
            or public["scan_org_list_commit"] != meta["org_list_commit"]
            or public["website_visits"] != meta["website_visits"]):
        raise ValueError("published run differs from archive")
    return dict(raw=raw, collector=revision, run_id=key, archive=prefix, **counts)


def window(runs, end, check=proof):
    rows = []
    streak = 0
    for age in range(7):
        day = (end - timedelta(days=age)).isoformat()
        matches = [r for r in runs if r["event"] == "schedule" and r["head_branch"] == "main"
                   and r["created_at"][:10] == day]
        row = dict(date=day)
        if day < "2026-12-13":
            row["status"] = "before monitoring"
        elif len(matches) != 1:
            row["status"] = "missing" if not matches else "ambiguous"
        else:
            run = matches[0]
            row["action"] = run["id"]
            if run["conclusion"] != "success" or run["run_attempt"] != 1:
                row["status"] = "unsuccessful or rerun"
            else:
                try:
                    row.update(check(run))
                    row["status"] = "verified"
                    if streak == age:
                        streak += 1
                except (ValueError, KeyError, OSError, subprocess.SubprocessError) as exc:
                    row.update(status="unverified", error=str(exc))
        rows.append(row)
    return dict(consecutive=streak, days=rows)


def main():
    now = datetime.now(timezone.utc).date()
    end = date.fromisoformat(sys.argv[1]) if len(sys.argv) > 1 else now - timedelta(days=1)
    if end > now:
        raise ValueError("future evidence is unavailable")
    runs = api("actions/workflows/scan.yml/runs?event=schedule&branch=main&per_page=50")["workflow_runs"]
    report = window(runs, end)
    Path("daily-proof.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    lines = [f"## {report['consecutive']}/7 consecutive scheduled publications verified", "",
             "UTC date | Status | Run | Recorded / expected | Conclusive | Unknown",
             "---|---|---|---|---|---"]
    for r in report["days"]:
        lines.append(f"{r['date']} | {r['status']} | {r.get('run_id','–')} | "
                     f"{r.get('recorded','–')} / {r.get('expected','–')} | "
                     f"{r.get('conclusive','–')} | {r.get('unknown','–')}")
    summary = "\n".join(lines) + "\n"
    print(summary)
    if "GITHUB_STEP_SUMMARY" in os.environ:
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as out:
            out.write(summary)
    return int(report["days"][0]["status"] not in ("verified", "before monitoring"))


if __name__ == "__main__":
    sys.exit(main())
