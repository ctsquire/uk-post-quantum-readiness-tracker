"""Replay pinned PRA files or compare a bank-review report and its CSVs offline."""

import argparse
from collections import Counter
import csv
from datetime import date, datetime, timedelta, timezone
from hashlib import sha256
import io
import json
from pathlib import Path
import re
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SECTOR = "banks-and-building-societies"
TABLES = {
    "bank": "Banks incorporated in the UK authorised to accept deposits",
    "overseas_branch": "Banks incorporated outside the UK authorised to accept deposits through a branch in the UK",
    "gibraltar": "Banks incorporated in Gibraltar authorised to accept deposits through a branch or service in the UK",
    "eea_run_off": "Banks incorporated in the EEA authorised to accept deposits through a branch in the UK while in Supervised Run Off (SRO)",
    "society": "Building Societies incorporated in the UK",
}
PUBLICATIONS = (("banks", "Banks", "bank"), ("building_societies", "Building Societies", "society"))
MONTHS = "January February March April May June July August September October November December".split()
FIELDS = ("frn", "kind", "pra_name", "lei", "decision", "tracker_id")


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def parse(raw, title, kind, day, expected, seen):
    """Read all sections in published order. Never infer UK membership from a name."""
    reader = csv.reader(io.StringIO(raw.decode("utf-8-sig"), newline=""), strict=True)
    sections = ["society"] if kind == "society" else list(TABLES)[:-1]
    prefix = f"List of PRA-regulated {title} as at "
    dated = False
    section = None
    counts = Counter()
    uk = {}
    for row in reader:
        require(len(row) == 3, f"{title} line {reader.line_num}: expected three fields")
        name, frn, lei = (s.strip() for s in row)
        if not (name or frn or lei):
            continue
        if not dated:
            require(not frn and not lei, f"{title}: unexpected data before date")
            if name.startswith(prefix):
                d = f"{day.day:02} {MONTHS[day.month - 1]} {day.year}"
                require(name[len(prefix):].strip() in (d, d.lstrip("0")), f"wrong date: {name}")
                dated = True
            continue
        if sections and name == TABLES[sections[0]] and not frn and not lei:
            section = sections.pop(0)
            header = next((r for r in reader if any(r)), None)
            label = "Head Office LEI" if section == "overseas_branch" else "LEI"
            require(header == ["Firm Name", "FRN", label], f"{section}: unexpected header")
            continue
        require(section and name and re.fullmatch(r"[1-9][0-9]{5,}", frn),
                f"{title} line {reader.line_num}: invalid firm or unexpected section")
        require(frn not in seen, f"duplicate FRN {frn}")
        seen.add(frn)
        counts[section] += 1
        if section == kind:
            uk[frn] = dict(frn=frn, kind=kind, pra_name=name, lei=lei)
    require(not sections and counts[kind] == expected and uk, f"{title}: missing section or wrong UK count")
    del counts[kind]
    return uk, counts


def publications(directory, sources, day):
    firms, outside, seen, fingerprints = {}, Counter(), set(), {}
    for source, (key, title, kind) in zip(sources, PUBLICATIONS, strict=True):
        url = source["url"]
        filename = url.rsplit("/", 1)[-1]
        require(re.fullmatch(key.replace("_", "-") + r"-list-" + day.strftime("%y%m") + r"\.csv", filename)
                and url.startswith("https://www.bankofengland.co.uk/-/media/boe/files/"),
                f"unexpected {title} URL {url}")
        raw = (directory / filename).read_bytes()
        digest = sha256(raw).hexdigest()
        if "sha256" in source:
            require(digest == source["sha256"], f"SHA-256 mismatch for {filename}")
        fingerprints[url] = digest
        rows, extra = parse(raw, title, kind, day, source["firm_count"], seen)
        firms.update(rows)
        outside.update(extra)
    return firms, dict(outside), fingerprints


def index(rows, identifier):
    result = {}
    for row in rows:
        key = identifier(row)
        require(re.fullmatch(r"FRN [1-9][0-9]{5,}", key) and key[4:] not in result,
                f"invalid or duplicate identifier {key}")
        result[key[4:]] = row
    return result


def reconcile(firms, manifest):
    """Use reviewed decisions only. Require exact FRN and tracker ID agreement."""
    cohort, = read_json(ROOT / "data/coverage/banks.json")["cohorts"]
    data = read_json(ROOT / "data/organisations" / f"{SECTOR}.json")
    require(cohort["sector"] == data["sector"] == SECTOR and cohort["as_of"] == manifest["as_of"],
            "coverage sector or date mismatch")
    decisions = index(cohort["members"], lambda m: m["id"])
    tracked = index(data["organisations"], lambda o: o["register"]["identifier"])
    notes = (ROOT / "docs/bank-source-gaps.md").read_text(encoding="utf-8")
    evidence = re.findall(r"^\| ([0-9]+) \| ([^|]+) \| .*https://", notes, re.M)
    require(decisions.keys() == firms.keys(), f"unmatched FRNs: {sorted(decisions.keys() ^ firms.keys())}")
    excluded = []
    result = {}
    for frn, firm in firms.items():
        member = decisions[frn]
        tracker = member.get("tracker_id", "")
        if member["status"] == "excluded":
            require(firm["kind"] == "bank" and not tracker and frn not in tracked
                    and member["reason"].strip() and member["name"] == firm["pra_name"],
                    f"conflicting exclusion {frn}")
            excluded.append((frn, firm["pra_name"]))
            decision = "excluded"
        else:
            org = tracked.pop(frn, None)
            require(member["status"] == "assessed" and org and tracker and tracker == org["id"]
                    and member["name"] == org["name"], f"unmatched tracker link {frn}")
            decision = "included"
        result[frn] = dict(firm, decision=decision, tracker_id=tracker)
    require(not tracked and sorted(excluded) == sorted(evidence), "unmatched tracker or exclusion evidence")
    return result


def counts(rows):
    totals = Counter(r["decision"] for r in rows.values())
    statuses = ("included", "pending", "excluded", "unresolved")
    require(set(totals).issubset(statuses), "unknown decision")
    return {"candidates": len(rows), **{k: totals[k] for k in statuses}}


def render(rows):
    out = io.StringIO()
    writer = csv.DictWriter(out, FIELDS, lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows[k] for k in sorted(rows))
    return out.getvalue()


def reviewed(manifest):
    content = (HERE / "review.csv").read_text(encoding="utf-8")
    require(sha256(content.encode()).hexdigest() == manifest["review_sha256"], "review.csv hash mismatch")
    previous = index(csv.DictReader(io.StringIO(content)), lambda r: "FRN " + r["frn"])
    require(counts(previous) == manifest["counts"], "review.csv counts differ")
    return previous


def compare(previous, firms):
    added = sorted(firms.keys() - previous.keys())
    removed = sorted(previous.keys() - firms.keys())
    changed = {}
    current = {}
    for frn, firm in firms.items():
        old = previous.get(frn)
        if old is None:
            decision = "pending" if firm["kind"] == "society" else "unresolved"
        elif any(old[k] != value for k, value in firm.items()):
            changed[frn] = {k: [old[k], v] for k, v in firm.items() if old[k] != v}
            decision = "unresolved"
        else:
            current[frn] = old
            continue
        current[frn] = dict(firm, decision=decision, tracker_id="")
    return current, {"added": added, "removed": removed, "changed": changed}


def latest(report, baseline, today):
    checked = date.fromisoformat(report["checked_on"])
    sources = [report[key] for key, _, _ in PUBLICATIONS]
    day = date.fromisoformat(sources[0]["as_of"])
    require(sources[0]["as_of"] == sources[1]["as_of"], "PRA dates differ")
    require(sources[0]["firm_count"] >= 100 and sources[1]["firm_count"] >= 25, "incomplete PRA lists")
    previous_month = (today.replace(day=1) - timedelta(days=1)).replace(day=1)
    require(previous_month <= day <= checked <= today and day >= baseline,
            "stale, regressed or future PRA report")
    return day, sources


def findings(report, day, today):
    summary = {"checked_on": report["checked_on"], "previous_month_only": day.month != today.month}
    for key in ("tracked_frns_absent_from_uk_lists", "tracked_name_differences",
                "untracked_building_societies"):
        summary[key] = [entry["frn"] for entry in report[key]]
    summary["due_reviews"] = [n["issue"] for n in report["transfer_and_ownership_watch"]
                              if date.fromisoformat(n["review_on"]) <= today]
    return summary


def run(directory, report_path, output):
    manifest = read_json(HERE / "manifest.json")
    baseline = date.fromisoformat(manifest["as_of"])
    day, sources = baseline, manifest["sources"]
    summary = {}
    if report_path:
        report = read_json(report_path)
        today = datetime.now(timezone.utc).date()
        day, sources = latest(report, baseline, today)
        summary = findings(report, day, today)
    firms, outside, hashes = publications(directory, sources, day)
    if day == baseline:
        require(hashes == {s["url"]: s["sha256"] for s in manifest["sources"]},
                "publication differs from pinned sources")
        require(outside == manifest["outside_frame"], "outside-frame totals differ")
    if report_path:
        current, differences = compare(reviewed(manifest), firms)
        summary.update(differences, baseline=str(baseline), outside_changed=outside != manifest["outside_frame"])
    else:
        current = reconcile(firms, manifest)
        require(counts(current) == manifest["counts"], "manifest counts differ")
        if not output:
            require(reviewed(manifest) == current, "review.csv differs")
    if output:
        with output.open("x", encoding="utf-8", newline="") as f:
            f.write(render(current))
    summary.update(as_of=str(day), counts=counts(current), outside_frame=outside, sha256=hashes)
    return summary


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="directory containing the two original PRA CSVs")
    parser.add_argument("--report", type=Path, help="compare the latest import banks JSON against review.csv")
    parser.add_argument("--output", type=Path, help="write a new, local review CSV")
    args = parser.parse_args()
    try:
        print(json.dumps(run(args.directory, args.report, args.output), indent=2))
    except (OSError, ValueError, KeyError, TypeError, csv.Error) as exc:
        sys.exit(f"Bank reconciliation failed: {exc}")
