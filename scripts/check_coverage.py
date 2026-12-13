"""Verify the public coverage report against this release's frozen source files."""
import argparse
import json
import re
from collections import Counter
from datetime import date, timedelta
from pathlib import Path

RELEASE = Path(__file__).resolve().parents[1] / "data"


def read(path):
    return json.loads(path.read_bytes())


def require(condition, message):
    if not condition:
        raise ValueError(message)


def assessments(folder):
    """Keep the source identifier as well as the tracker ID when comparing inventories."""
    identities = {}
    sources = set()
    for path in sorted((folder / "organisations").glob("*.json")):
        group = read(path)
        sector = group["sector"]
        for org in group["organisations"]:
            ident, register = org["id"], org["register"]
            source = register["identifier"]
            require(re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", ident) and ident not in identities,
                    f"invalid or duplicate assessment ID {ident}")
            if sector == "central-government":
                require(re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", source)
                        and register["url"] == f"https://www.gov.uk/api/organisations/{source}",
                        f"invalid government slug for {ident}")
            elif sector == "banks-and-building-societies":
                require(re.fullmatch(r"FRN [0-9]+", source), f"invalid FRN for {ident}")
            elif sector == "nhs-trusts":
                require(re.fullmatch(r"ODS [A-Za-z0-9]+", source), f"invalid ODS code for {ident}")
            else:
                raise ValueError(f"unreviewed assessment sector {sector}")
            key = (sector, source.lower())
            require(key not in sources, f"duplicate assessment identifier {source}")
            sources.add(key)
            identities[ident] = (sector, source)
    require(identities, f"empty assessment inventory in {folder}")
    return identities


def inventories(inventory):
    released = assessments(RELEASE)
    selected = assessments(inventory)
    require(released.items() <= selected.items(), "missing or changed released assessment identity")
    return released, selected


def check(site, inventory=RELEASE):
    data = site / "data"
    report = read(data / "coverage.json")
    build = read(data / "build.json")
    require(report["schema_version"] == 1 and all(report.get(k) == v for k, v in build.items()),
            "coverage build provenance mismatch")
    directory = read(data / "directory.json")
    latest = read(data / "latest.json") if (data / "latest.json").exists() else {}
    require(report.get("run_id") == latest.get("run_id") and
            report["visits_collected"] is bool(latest.get("website_visits")), "coverage run mismatch")
    released, selected = inventories(inventory)
    orgs = {o["id"]: o for o in latest.get("organisations", [])}
    if latest:
        require(len(orgs) == len(latest["organisations"]) and orgs.keys() == selected.keys(),
                "duplicate or missing assessment result")
        require(all(org["sector"] == selected[ident][0] for ident, org in orgs.items()),
                "incorrect assessment sector")
    entries = {e["id"]: e for e in directory["entries"]}
    require(len(entries) == len(directory["entries"]) and entries.keys().isdisjoint(selected),
            "duplicate tracker ID")
    expected = [c for path in sorted((RELEASE / "coverage").glob("*.json"))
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
                require(tracker in released, f"unreleased assessment link {key}")
                sector, source = released[tracker]
                if sector == "central-government":
                    source = "govuk-" + source
                elif sector == "nhs-trusts":
                    source = "ods-" + source[4:].lower()
                require((c["sector"], key) == (sector, source), f"incorrect assessment link {key}")
                counts["unknown" if org.get("level") is None else "minimum" if org["at_least"] else "exact"] += 1
        counts["included"] = counts["assessed"] + counts["website"]
        for k in ("assessed", "website", "excluded", "pending", "included", "recorded",
                  "conclusive", "exact", "minimum", "unknown"):
            require(public[k] == counts[k], f"{c['scope']} incorrect {k}")
        require(public["eligible"] == (counts["included"] + counts["pending"] if c["complete"] else None),
                "unsupported denominator")
    # Cohorts are frozen with the release. Only independently verified additions
    # to the selected inventory may lack a link in this snapshot.
    # Enrolled websites carry an evidence link and are accounted for by
    # data/enrolment and daily.json rather than the dated coverage lists.
    reviewed = [k for k, e in entries.items() if not e.get("evidence")]
    require(not any(entries[k].get("evidence") for k in linked if k in entries),
            "enrolled website listed in a coverage cohort")
    require(linked == Counter([*released, *reviewed]), "duplicate or missing tracker membership")
    if added := sorted(selected.keys() - released.keys()):
        print("Assessments added since the coverage snapshot:", ", ".join(added))
    print(f"Verified {len(expected)} dated lists and {len(linked)} unique tracker links")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    parser.add_argument("--inventory", type=Path, default=RELEASE)
    args = parser.parse_args()
    check(args.site, args.inventory)
