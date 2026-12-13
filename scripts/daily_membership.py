"""Join reviewed sector memberships to a single published run, without collecting targets."""

import argparse
from collections import Counter
import csv
from datetime import date
import gzip
import hashlib
import json
from pathlib import Path
import re

from scripts import participant_reports

ROOT = Path(__file__).resolve().parents[1]
SECTORS = {p.parent.name for p in (ROOT / "registers").glob("*/manifest.json")}
# These exceptions require explicit identity evidence in docs/daily-membership.md.
PROVIDER = ("education", "10099196")
HEALTH = ("nhs-trusts", "ods-g6v2s")
VISIT_KEYS = {
    ("education", "10031982"): "02609100",
    ("education", "10039956"): "07933838",
    ("insurance", "pra-121849"): "00084638",
    ("insurance", "pra-202153"): "SC002116",
}
COMPANY_SECTORS = {
    "commodity-trading", "energy-utilities", "manufacturing", "pharmaceuticals",
    "professional-services", "retail", "technology", "telecommunications", "transport",
}


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def load(path):
    return json.loads(path.read_bytes())


def unique(rows, key="id"):
    result = {}
    for row in rows:
        k = row[key]
        require(k and k not in result, f"duplicate or empty {key}: {k}")
        result[k] = row
    return result


def membership(folder, sector, metadata, register):
    files = list(folder.glob(sector + ".txt*"))
    require(len(files) == 1 and files[0].suffix in (".gz", ".txt"), f"{sector}: file mismatch")
    data = files[0].read_bytes()
    if files[0].suffix == ".gz":
        data = gzip.decompress(data)
    data = data.replace(b"\r\n", b"\n")
    require(hashlib.sha256(data).hexdigest() == metadata["sha256"], f"{sector}: digest mismatch")
    ids = data.decode("ascii").splitlines()
    require(all(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9:_-]{0,99}", i) for i in ids)
            and all(x < y for x, y in zip(ids, ids[1:])), f"{sector}: invalid, duplicate or unsorted keys")
    counts = register["counts"]
    held = metadata["pending_review"]
    require(metadata["as_of"] == register["as_of"] and type(held) is int and 0 <= held <= counts["pending"]
            and type(metadata["members"]) is int and metadata["members"] == len(ids)
            and len(ids) + held == counts["included"] + counts["pending"], f"{sector}: roster mismatch")
    return ids


def assessment_keys(inventory):
    path = ROOT / "registers/central-government/decisions.csv"
    with path.open(encoding="utf8", newline="") as source:
        slugs = unique(csv.DictReader(source), "slug")
    keys = {}
    seen = set()
    for path in sorted((inventory / "organisations").glob("*.json")):
        group = load(path)
        sector = group["sector"]
        for org in group["organisations"]:
            source = org["register"]["identifier"]
            if sector == "banks-and-building-societies" and re.fullmatch(r"FRN [0-9]+", source):
                key = source[4:]
            elif sector == "central-government" and source in slugs:
                key = slugs[source]["content_id"]
            elif sector == "nhs-trusts" and re.fullmatch(r"ODS [A-Za-z0-9]+", source):
                key = "ods-" + source[4:].lower()
            else:
                raise ValueError(f"unreviewed assessment identifier in {sector}")
            pair = (sector, key)
            require(pair not in keys and org["id"] not in seen, f"ambiguous assessment {pair}")
            keys[pair] = org["id"]
            seen.add(org["id"])
    return keys


def visit_key(sector, key):
    """Directory identity for a member. Enrolled UKPRNs are namespaced (scripts/enrol_websites.py);
    insurers enrolled from the FCA register keep their pra-<FRN> key."""
    if sector == "local-government" and re.fullmatch(r"planning:[1-9][0-9]*|gss:[A-Z][0-9]{8}", key):
        return key
    if sector in COMPANY_SECTORS and re.fullmatch(r"(?:[A-Z]{2}|[0-9]{2})[0-9]{6}", key):
        return key
    if (sector, key) in VISIT_KEYS:
        return VISIT_KEYS[(sector, key)]
    if sector == "education" and re.fullmatch(r"1[0-9]{7}", key):
        return "ukprn:" + key
    if sector == "insurance" and re.fullmatch(r"pra-[1-9][0-9]*", key):
        return key
    return None


def visit_status(entry, latest):
    if latest is None:
        return "missing"
    record = unique(entry["history"], "run_id").get(latest["run_id"])
    require(record and record["date"] == latest["date"], "directory run mismatch")
    state = record["status"]
    require(state in ("hybrid", "non_hybrid", "unknown", "missing")
            and (record["visit"] is None) == (state == "missing"), "invalid visit evidence")
    return state


def reconcile(site, inventory, online=False, folder=ROOT / "data/daily"):
    data = site / "data"
    build = load(data / "build.json")
    directory = load(data / "directory.json")
    registers = load(data / "registers.json")
    latest = load(data / "latest.json") if (data / "latest.json").exists() else None
    for doc in (directory, registers, latest):
        if doc is not None:
            require(all(doc.get(k) == v for k, v in build.items()), "inconsistent build provenance")
    day = latest["date"] if latest else None
    if latest is not None:
        require(day == date.fromisoformat(day).isoformat() and latest["run_id"], "invalid run")
    index = load(folder / "index.json")
    by_sector = unique(registers["registers"], "sector")
    require(set(index) == set(by_sector) == SECTORS and len(SECTORS) == 15, "sector set mismatch")
    keys = assessment_keys(inventory)
    results = unique(latest["organisations"]) if latest else {}
    for (sector, _), ident in keys.items():
        if ident in results:
            require(results[ident]["sector"] == sector, "assessment sector changed")
    visits = unique(directory["entries"])
    registration = inventory / "daily/participants.json"
    expected = {(r["sector"], r["id"]) for r in participant_reports.participants(registration)}
    summaries = {}
    matched = set()
    visited = set()
    for sector in sorted(index):
        ids = membership(folder, sector, index[sector], by_sector[sector])
        links, counts = [], Counter()
        for key in ids:
            pair = (sector, key)
            expected.discard(pair)
            assessment = keys.get(HEALTH if pair == PROVIDER else pair)
            visit = visit_key(sector, key)
            row = {"id": key}
            if assessment:
                obs = results.get(assessment)
                row["assessment_id"] = assessment
                if obs is not None:
                    matched.add(assessment)
                    counts["assessed"] += 1
                    counts["unknown_levels"] += obs["level"] is None
                    row.update(level=obs["level"], at_least=obs["at_least"])
            if visit in visits:
                status = visit_status(visits[visit], latest)
                row.update(visit_id=visit, visit_status=status)
                counts["visit_links"] += 1
                if status != "missing":
                    visited.add(visit)
                    counts["visits"] += 1
                    counts["inconclusive_visits"] += status == "unknown"
            if len(row) > 1:
                links.append(row)
            if "level" not in row and row.get("visit_status", "missing") == "missing":
                counts["without_tracker_record"] += 1
        summaries[sector] = {
            **index[sector], "links": links,
            **{k: counts[k] for k in ("assessed", "unknown_levels", "visit_links", "visits",
                                       "inconclusive_visits", "without_tracker_record")},
        }
    require(not expected, "participant outside reviewed membership")
    # The inventory on main can gain an organisation before a release adds its
    # key to a membership list. Report it instead of blocking publication.
    unmatched = sorted(set(results) - matched)
    supplied = participant_reports.collect(registration, day) if online and day else []
    for sector, info in summaries.items():
        info["participant_reports"] = [r for r in supplied if r["sector"] == sector]
    return {**build, "schema_version": 1, "date": day, "run_id": latest["run_id"] if latest else None,
            "distinct_assessments": len(matched), "unmatched_assessments": unmatched,
            "distinct_visits": len(visited), "sectors": summaries}


def render(site, report):
    page = site / "registers.html"
    html = page.read_text(encoding="utf8")
    day = report["date"] or "No published run"
    intro = (f'<aside id="daily"><h2>Daily evidence · {day}</h2>'
             f'<p>{report["distinct_assessments"]:,} distinct assessment records and '
             f'{report["distinct_visits"]:,} recorded website visits match these lists. '
             'Sector memberships overlap. A missing record says nothing about readiness. '
             'Participant reports are shown separately and never change scores.</p>'
             + (f'<p>{len(report["unmatched_assessments"]):,} published assessment records are not yet '
                'in a released membership list.</p>' if report["unmatched_assessments"] else '')
             +              '<p><a href="data/daily.json">Download daily matches (JSON)</a></p></aside>')
    panels = {"overview": intro}
    for sector, info in report["sectors"].items():
        reports = info["participant_reports"]
        supplied = sum(r["status"] != "unavailable" for r in reports)
        panels[sector] = (
            f'<div class="daily"><h3>Daily evidence · {day}</h3>'
            f'<p>Matched against {info["members"]:,} approved memberships. '
            f'{info["pending_review"]:,} pending records still require eligibility review.</p>'
            f'<p><strong>{info["assessed"]:,} assessments</strong> ({info["unknown_levels"]:,} unknown levels) · '
            f'<strong>{info["visits"]:,} recorded visits</strong> from {info["visit_links"]:,} website links '
            f'({info["inconclusive_visits"]:,} inconclusive). '
            f'{info["without_tracker_record"]:,} memberships have no tracker record for this run.</p>'
            f'<p>Participant reports received {supplied:,} · unavailable {len(reports)-supplied:,}</p></div>')
    for name, content in panels.items():
        marker = f'<template id="daily-{name}"></template>'
        require(html.count(marker) == 1, f"missing daily marker {name}")
        html = html.replace(marker, content)
    (site / "data/daily.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf8", newline="\n")
    page.write_text(html, encoding="utf8", newline="\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    parser.add_argument("--inventory", type=Path, default=ROOT / "data")
    parser.add_argument("--collect", action="store_true", help="read approved participant reports")
    args = parser.parse_args()
    report = reconcile(args.site, args.inventory, args.collect)
    render(args.site, report)
    print("Reconciled", len(report["sectors"]), "sectors for", report["date"])
