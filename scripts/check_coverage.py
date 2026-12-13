"""Verify the public coverage report against this release's frozen source files."""
import json
import sys
from collections import Counter
from datetime import date, timedelta
from pathlib import Path


def read(path):
    return json.loads(path.read_bytes())


def require(condition, message):
    if not condition:
        raise ValueError(message)


def check(site):
    data = site / "data"
    report = read(data / "coverage.json")
    build = read(data / "build.json")
    require(report["schema_version"] == 1 and all(report.get(k) == v for k, v in build.items()),
            "coverage build provenance mismatch")
    directory = read(data / "directory.json")
    latest = read(data / "latest.json") if (data / "latest.json").exists() else {}
    require(report.get("run_id") == latest.get("run_id") and
            report["visits_collected"] is bool(latest.get("website_visits")), "coverage run mismatch")
    orgs = {o["id"]: o for o in latest.get("organisations", [])}
    entries = {e["id"]: e for e in directory["entries"]}
    expected = [c for path in sorted(Path("data/coverage").glob("*.json"))
                for c in read(path)["cohorts"]]
    expected.sort(key=lambda c: (c["sector"], c["nation"]))
    linked = Counter()
    require({c["sector"] for c in expected} == {s["id"] for s in directory["sectors"]},
            "missing or unexpected sector")
    for c, public in zip(expected, report["cohorts"], strict=True):
        require(all(public.get(k) == v for k, v in c.items()), f"changed snapshot {c['scope']}")
        day = date.fromisoformat(c["as_of"])
        require(c["source"].startswith("https://") and c["note"] and
                public["review_by"] == (day + timedelta(days=90)).isoformat(), "invalid provenance")
        ids = set()
        counts = Counter()
        for member in c["members"]:
            key, status = member["id"], member["status"]
            require(key and member["name"] and key not in ids, f"duplicate or empty ID {key}")
            ids.add(key)
            counts[status] += 1
            if status in ("excluded", "pending"):
                require("tracker_id" not in member, f"unreviewed link {key}")
                continue
            tracker = member["tracker_id"]
            linked[tracker] += 1
            if status == "website":
                entry = entries[tracker]
                require(entry["sector"] == c["sector"], f"incorrect website sector {key}")
                outcome = entry["history"][-1]["status"] if entry["history"] else "missing"
                counts["recorded"] += outcome != "missing"
                counts["conclusive"] += outcome in ("hybrid", "non_hybrid")
            else:
                require(status == "assessed", f"invalid status {key}")
                org = orgs.get(tracker, {})
                require(not latest or org.get("sector") == c["sector"], f"incorrect assessment link {key}")
                counts["unknown" if org.get("level") is None else "minimum" if org["at_least"] else "exact"] += 1
        counts["included"] = counts["assessed"] + counts["website"]
        for k in ("assessed", "website", "excluded", "pending", "included", "recorded",
                  "conclusive", "exact", "minimum", "unknown"):
            require(public[k] == counts[k], f"{c['scope']} incorrect {k}")
        require(public["eligible"] == (counts["included"] + counts["pending"] if c["complete"] else None),
                "unsupported denominator")
    if latest:
        # Enrolled websites carry an evidence link and are accounted for by
        # data/enrolment and daily.json rather than the dated coverage lists.
        reviewed = [k for k, e in entries.items() if not e.get("evidence")]
        require(not any(entries[k].get("evidence") for k in linked if k in entries),
                "enrolled website listed in a coverage cohort")
        require(linked == Counter([*orgs, *reviewed]), "duplicate or missing tracker membership")
    print(f"Verified {len(expected)} dated lists and {len(linked)} unique tracker links")


if __name__ == "__main__":
    check(Path(sys.argv[1]))
