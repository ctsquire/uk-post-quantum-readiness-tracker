"""Compare consecutive PRA insurer CSVs with the reviewed insurance cohort."""

import argparse
from collections import Counter
import csv
from datetime import date, timedelta
from hashlib import sha256
import io
import json
from pathlib import Path
import re

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
HEADINGS = {
    "Insurers incorporated in the UK authorised to carry out contracts of insurance": "uk",
    "Insurers incorporated outside the UK authorised to carry out contracts of insurance "
    "through a branch in the UK": "overseas_branch",
    "Insurers incorporated in Gibraltar authorised to carry out contracts of insurance "
    "through a branch or service in the UK": "gibraltar",
    "Insurers incorporated in the EEA entitled to carry out contracts of insurance "
    "through a branch in the UK while in Supervised Run Off (SRO)": "eea_run_off",
    "Insurance Special Purpose Vehicles (ISPVs) authorised to undertake risk "
    "transformation in the UK": "ispv",
}
EXCLUSIONS = {
    "UK branch of an overseas insurer.": "overseas_branch",
    "Gibraltar insurer with branch or service rights.": "gibraltar",
    "EEA branch in supervised run-off.": "eea_run_off",
    "Risk transformation vehicle.": "ispv",
}
MONTHS = "January February March April May June July August September October November December".split()


def parse(raw, expected):
    """Require the dated three-column layout, including the last section."""
    rows = csv.reader(io.StringIO(raw.decode("utf-8-sig"), newline=""), strict=True)
    title = f"List of PRA-regulated Insurers as at 01 {MONTHS[expected.month - 1]} {expected.year}"
    preamble = [next(rows, None) for _ in range(4)]
    if (preamble[0] != ["BANK OF ENGLAND (PRA)", "", ""]
            or not preamble[1] or not preamble[1][0].startswith("This document provides a list")
            or preamble[1][1:] != ["", ""] or preamble[2] != ["", "", ""]
            or preamble[3] != [title, "", ""]):
        raise ValueError(f"missing, stale or unexpected PRA header for {expected}")

    firms = {}
    sections = Counter()
    section = None
    header = continuation = False
    for row in rows:
        if len(row) != 3:
            raise ValueError(f"expected three columns at line {rows.line_num}")
        name, frn, activity = row
        if not any(row):
            continuation = False
        elif name in HEADINGS and not frn and not activity:
            section = HEADINGS[name]
            if section in sections:
                raise ValueError(f"duplicate section {section}")
            sections[section] = 0
            header = continuation = False
        elif section and not header and row == ["Firm Name", "FRN", "Regulated Activities"]:
            header = True
        elif not name and not frn and continuation and activity.strip():
            continue
        elif header and name.strip() and re.fullmatch(r"[0-9]{6,}", frn):
            key = "pra-" + frn
            if key in firms:
                raise ValueError(f"duplicate or overlapping FRN {frn}")
            firms[key] = {"name": name, "section": section}
            sections[section] += 1
            continuation = True
        else:
            raise ValueError(f"unexpected insurer row at line {rows.line_num}")
    if any(not sections[s] for s in HEADINGS.values()):
        raise ValueError("missing or empty PRA section")
    return firms


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def review(manifest):
    data = read_json(ROOT / "data/coverage/regulated.json")
    cohort, = [c for c in data["cohorts"] if c["sector"] == "insurance"]
    if (not cohort["complete"] or cohort["as_of"] != manifest["as_of"]
            or cohort["source"] != manifest["sources"][0]["url"]):
        raise ValueError("insurance review and manifest disagree on source")
    firms, links = {}, {}
    for m in cohort["members"]:
        key = m["id"]
        if key in firms or not re.fullmatch(r"pra-[0-9]{6,}", key):
            raise ValueError(f"duplicate or invalid review ID {key}")
        section = "uk"
        if m["status"] == "excluded":
            section = EXCLUSIONS[m["reason"]]
        elif m["status"] == "website":
            links[key] = m["tracker_id"]
        elif m["status"] != "pending":
            raise ValueError(f"unknown review status for {key}")
        firms[key] = {"name": m["name"], "section": section}
    return firms, links


def classify(firms, reviewed, links, directory):
    """Only carry over an explicit, unambiguous FRN to company link."""
    names = Counter(f["name"].casefold() for f in firms.values())
    counts = dict(candidates=len(firms), included=0, pending=0, excluded=0, unresolved=0)
    records = []
    for key, firm in sorted(firms.items()):
        row = {"id": key, **firm}
        if firm["section"] != "uk":
            status = "excluded"
        elif key not in links:
            status = "pending"
        else:
            name = firm["name"].casefold()
            matches = [d for d in directory if d.get("number") == links[key]
                       or (d["sector"] == "insurance" and d["name"].casefold() == name)]
            if (reviewed[key] == firm and names[name] == 1 and len(matches) == 1
                    and matches[0]["sector"] == "insurance"
                    and matches[0]["name"].casefold() == name
                    and matches[0].get("number") == links[key]):
                status = "included"
                row["tracker_id"] = links[key]
            else:
                status = "unresolved"
        counts[status] += 1
        records.append({**row, "status": status})
    return counts, records


def changes(before, after):
    return [{"id": key, "before": before.get(key), "after": after.get(key)}
            for key in sorted(before.keys() | after.keys()) if before.get(key) != after.get(key)]


def snapshot(path, expected, manifest, reviewed):
    raw = path.read_bytes()
    digest = sha256(raw).hexdigest()
    stamp = expected.isoformat()
    source = next((s for s in manifest["sources"] if s["as_of"] == stamp), None)
    if source and digest != source["sha256"]:
        raise ValueError(f"{path} differs from the pinned {stamp} CSV")
    firms = parse(raw, expected)
    sections = Counter(f["section"] for f in firms.values())
    if stamp == manifest["as_of"] and (firms != reviewed or sections != manifest["sections"]):
        raise ValueError(f"{stamp} FRNs, names or sections disagree with the review")
    return firms, {"as_of": stamp, "sha256": digest, "pinned": bool(source),
                   "candidates": len(firms), "sections": sections}


def compare(previous, current, month, full=False):
    manifest = read_json(HERE / "manifest.json")
    reviewed, links = review(manifest)
    prior = (month - timedelta(days=1)).replace(day=1)
    before, old = snapshot(previous, prior, manifest, reviewed)
    firms, new = snapshot(current, month, manifest, reviewed)
    directory = read_json(ROOT / "internal/dashboard/directory.json")
    counts, records = classify(firms, reviewed, links, directory)
    if new["as_of"] == manifest["as_of"] and counts != manifest["counts"]:
        raise ValueError("directory links or counts disagree with the manifest")
    result = {"previous": old, "current": new, "counts": counts,
              "monthly_changes": changes(before, firms),
              "review_as_of": manifest["as_of"], "review_changes": changes(reviewed, firms)}
    if full:
        result["records"] = records
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("previous", type=Path)
    parser.add_argument("current", type=Path)
    parser.add_argument("--month", help="expected current YYYY-MM (default this month)",
                        default=date.today().isoformat()[:7])
    parser.add_argument("--full", action="store_true", help="include classified current records")
    args = parser.parse_args()
    try:
        month = date.fromisoformat(args.month + "-01")
        result = compare(args.previous, args.current, month, args.full)
    except (ValueError, KeyError, OSError, csv.Error) as error:
        parser.error(f"insurance comparison unavailable: {error}")
    print(json.dumps(result, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
