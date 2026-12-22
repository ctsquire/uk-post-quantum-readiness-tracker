"""Join reviewed sector memberships to a single published run, without collecting targets."""

import argparse
from collections import Counter
import csv
from datetime import date
import gzip
import hashlib
from html import escape
import json
from pathlib import Path
import re

from scripts import check_coverage, participant_reports

TRADING = "commodity-trading"
ROOT = Path(__file__).resolve().parents[1]
SOURCE = "https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/"
MEMBER_ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9:_-]{0,99}")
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


def roster(folder, sector):
    files = list(folder.glob(sector + ".txt*"))
    require(len(files) == 1 and files[0].suffix in (".gz", ".txt"), f"{sector}: file mismatch")
    return files[0]


def membership(folder, sector, metadata, register):
    path = roster(folder, sector)
    data = path.read_bytes()
    if path.suffix == ".gz":
        data = gzip.decompress(data)
    data = data.replace(b"\r\n", b"\n")
    require(hashlib.sha256(data).hexdigest() == metadata["sha256"], f"{sector}: digest mismatch")
    ids = data.decode("ascii").splitlines()
    require(all(MEMBER_ID.fullmatch(i) for i in ids)
            and all(x < y for x, y in zip(ids, ids[1:])), f"{sector}: invalid, duplicate or unsorted keys")
    counts = register["counts"]
    held = metadata["pending_review"]
    require(metadata["as_of"] == register["as_of"] and type(held) is int and 0 <= held <= counts["pending"]
            and type(metadata["members"]) is int and metadata["members"] == len(ids)
            and len(ids) + held == counts["included"] + counts["pending"], f"{sector}: roster mismatch")
    return ids


def assessment_keys(released, selected):
    path = ROOT / "registers/central-government/decisions.csv"
    with path.open(encoding="utf8", newline="") as source:
        slugs = unique(csv.DictReader(source), "slug")
    unique(slugs.values(), "content_id")
    for slug, decision in slugs.items():
        tracker = decision["tracker_id"]
        if tracker:
            require(released.get(tracker) == ("central-government", slug),
                    f"conflicting government link for {tracker}")
    keys = {}
    for ident, (sector, source) in selected.items():
        if sector == "banks-and-building-societies":
            key = source.removeprefix("FRN ")
        elif sector == "central-government":
            decision = slugs.get(source)
            if decision is None:
                # A slug alone cannot establish the released GOV.UK content ID.
                require(ident not in released, f"missing released decision for {ident}")
                continue
            require(decision["tracker_id"] == (ident if ident in released else ""),
                    f"conflicting government link for {ident}")
            key = decision["content_id"]
        elif sector == "nhs-trusts":
            key = "ods-" + source.removeprefix("ODS ").lower()
        else:
            raise ValueError(f"unreviewed assessment sector {sector}")
        pair = (sector, key)
        require(pair not in keys, f"ambiguous assessment {pair}")
        keys[pair] = ident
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
    released, selected = check_coverage.inventories(inventory)
    keys = assessment_keys(released, selected)
    results = unique(latest["organisations"]) if latest else {}
    for ident, result in results.items():
        require(ident in selected and selected[ident][0] == result["sector"], f"unexpected assessment {ident}")
    visits = unique(directory["entries"])
    statuses = {key: visit_status(entry, latest) for key, entry in visits.items()}
    recorded = {key for key, status in statuses.items() if status != "missing"}
    registration = inventory / "daily/participants.json"
    participants = participant_reports.participants(registration)
    for row in participants:
        require(row["sector"] in SECTORS and MEMBER_ID.fullmatch(row["id"]), "invalid participant membership")
    outside = {(r["sector"], r["id"]) for r in participants}
    summaries = {}
    missing = set(released)
    matched = set()
    visited = set()
    for sector in sorted(index):
        ids = membership(folder, sector, index[sector], by_sector[sector])
        links, counts = [], Counter()
        for key in ids:
            pair = (sector, key)
            outside.discard(pair)
            assessment = keys.get(HEALTH if pair == PROVIDER else pair)
            visit = visit_key(sector, key)
            row = {"id": key}
            if assessment:
                # A shared link cannot stand in for the original sector membership.
                if pair != PROVIDER:
                    missing.discard(assessment)
                obs = results.get(assessment)
                row["assessment_id"] = assessment
                if obs is not None:
                    matched.add(assessment)
                    counts["assessed"] += 1
                    counts["unknown_levels"] += obs["level"] is None
                    row.update(level=obs["level"], at_least=obs["at_least"])
            if visit in visits:
                status = statuses[visit]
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
            **index[sector], "list": "data/daily/" + roster(folder, sector).name, "links": links,
            **{k: counts[k] for k in ("assessed", "unknown_levels", "visit_links", "visits",
                                       "inconclusive_visits", "without_tracker_record")},
        }
        if sector == TRADING:
            # Only this register defines included as represented by company number.
            review = by_sector[sector]["counts"]
            summaries[sector]["source_records"] = review["candidates"]
            summaries[sector]["awaiting_directory"] = review["pending"] - index[sector]["pending_review"]
    # The inventory on main can gain an organisation before a release adds its
    # key to a membership list. Report it instead of blocking publication.
    unmatched = sorted(set(results) - matched)
    require(not missing, f"missing released assessment membership: {sorted(missing)}")
    eligible = [r for r in participants if (r["sector"], r["id"]) not in outside]
    supplied = participant_reports.collect(eligible, day) if online and day and eligible else []
    for sector, info in summaries.items():
        info["skipped_participants"] = sorted(key for s, key in outside if s == sector)
        info["participant_reports"] = [r for r in supplied if r["sector"] == sector]
    return {**build, "schema_version": 1, "date": day, "run_id": latest["run_id"] if latest else None,
            "distinct_assessments": len(matched), "unmatched_assessments": unmatched,
            "recorded_visits": len(recorded), "inconclusive_visits": sum(s == "unknown" for s in statuses.values()),
            "distinct_visits": len(visited), "unmatched_visits": sorted(recorded - visited),
            "sectors": summaries}


def national_visits(report):
    if not report["date"]:
        return ""
    unmatched = report["unmatched_visits"]
    text = (f'<p><strong>{report["recorded_visits"]:,} recorded website visits nationwide</strong> '
            f'({report["inconclusive_visits"]:,} inconclusive). '
            f'{report["distinct_visits"]:,} match at least one approved register membership. '
            'We count each directory ID once across sectors. Inconclusive attempts count as visits. '
            'Missing visits do not.</p>')
    if unmatched:
        text += (f'<p><strong>{len(unmatched):,} recorded outside the registers</strong> · '
                 + ", ".join(map(escape, unmatched))
                 + '. These directory IDs have no eligible match. Visits never transfer to affiliates.</p>')
    return text


def trading_summary(info, day):
    pending = info["awaiting_directory"] + info["pending_review"]
    text = (f'<p><strong>Trading register · {info["as_of"]}</strong><br>'
            f'{info["source_records"]:,} overlapping source records. The number of UK traders is unknown.<br>'
            f'<strong>{info["members"]:,} eligible companies</strong> · '
            f'{info["members"] - info["awaiting_directory"]:,} included in the directory.<br>'
            f'{pending:,} pending records · {info["awaiting_directory"]:,} awaiting a directory entry '
            f'after qualifying · {info["pending_review"]:,} awaiting eligibility review.</p>')
    if day:
        text += (f'<p><strong>Eligible companies · run {day}</strong><br>'
                 f'{info["visits"]:,} with a matching visit ({info["inconclusive_visits"]:,} inconclusive) · '
                 f'{info["assessed"]:,} assessed. Only a visit linked by company number counts here.</p>')
    return text


def list_link(info, commit):
    """Link the exact IDs behind the counts. Local builds without a pinned commit have no link."""
    if not re.fullmatch(r"[0-9a-f]{40}", commit or ""):
        return ""
    return (f'<p><a href="{SOURCE}{commit}/{escape(info["list"])}">Approved identifiers for this release</a>. '
            'An identifier on this list with no entry in the daily matches has no linked assessment or website.</p>')


def fill_panels(page, panels):
    html = page.read_text(encoding="utf8")
    for name, content in panels.items():
        marker = f'<template id="daily-{name}"></template>'
        require(html.count(marker) == 1, f"missing daily marker {name}")
        html = html.replace(marker, content)
    page.write_text(html, encoding="utf8", newline="\n")


def render(site, report):
    day = report["date"] or "No published run"
    intro = (f'<h2>Daily evidence · {day}</h2>'
             + national_visits(report)
             + f'<p>{report["distinct_assessments"]:,} distinct assessment records match these lists. '
             'Sector memberships overlap. A missing record says nothing about readiness. '
             'Participant reports are shown separately and never change scores.</p>'
             + (f'<p>{len(report["unmatched_assessments"]):,} published assessment records are not yet '
                'in a released membership list.</p>' if report["unmatched_assessments"] else '')
             + '<p><a href="data/daily.json">Download daily matches (JSON)</a></p>')
    coverage = load(site / "data/coverage.json")
    require(coverage.get("run_id") == report["run_id"] and
            all(coverage.get(k) == v for k, v in load(site / "data/build.json").items()),
            "coverage run mismatch")
    pilot, = (c for c in coverage["cohorts"] if c["sector"] == TRADING)
    summary = trading_summary(report["sectors"][TRADING], report["date"])
    sample = (f'<p><strong>Unscored pilot · {escape(pilot["as_of"])}</strong><br>'
              f'{pilot["website"]:,} websites selected separately from register eligibility. ')
    if report["date"]:
        sample += (f'Run {day} · {pilot["recorded"]:,} pilot visits recorded '
                   f'({pilot["recorded"] - pilot["conclusive"]:,} inconclusive).'
                   if coverage["visits_collected"] else f'Run {day} · Visits not collected.')
    sample += '</p>'
    panels = {"overview": intro}
    for sector, info in report["sectors"].items():
        reports = info["participant_reports"]
        skipped = len(info["skipped_participants"])
        supplied = sum(r["status"] != "unavailable" for r in reports)
        evidence = (
            f'<p>Matched against {info["members"]:,} approved memberships. '
            f'{info["pending_review"]:,} pending records still require eligibility review.</p>'
            f'<p><strong>{info["assessed"]:,} assessments</strong> ({info["unknown_levels"]:,} unknown levels) · '
            f'<strong>{info["visits"]:,} recorded visits</strong> from {info["visit_links"]:,} website links '
            f'({info["inconclusive_visits"]:,} inconclusive). '
            f'{info["without_tracker_record"]:,} memberships have no tracker record for this run.</p>')
        panels[sector] = (
            f'<div class="daily"><h3>Daily evidence · {day}</h3>'
            + (summary + sample if sector == TRADING else evidence)
            + list_link(info, report.get("build_commit"))
            + f'<p>Participant reports received {supplied:,} · unavailable {len(reports)-supplied:,}</p>'
            + (f'<p>Registrations skipped because the ID is outside this list · {skipped:,}</p>' if skipped else '')
            + '</div>')
    fill_panels(site / "registers.html", panels)
    fill_panels(site / "coverage.html", {"trading": summary})
    fill_panels(site / "sector" / f"{TRADING}.html", {"trading": summary + sample})
    (site / "data/daily.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf8", newline="\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    parser.add_argument("--inventory", type=Path, default=ROOT / "data")
    parser.add_argument("--collect", action="store_true", help="read approved participant reports")
    args = parser.parse_args()
    report = reconcile(args.site, args.inventory, args.collect)
    render(args.site, report)
    print("Reconciled", len(report["sectors"]), "sectors for", report["date"])
