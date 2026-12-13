"""Reconcile the reviewed health frame. No member URL is ever fetched."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import csv
from datetime import date
from http.client import HTTPException
import json
from pathlib import Path
import re
import sys
import time
from urllib.error import HTTPError
from urllib.request import Request, build_opener

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
import coverage_review as review

ODS, SCOT, WALES, NI = "NHS trusts", "Scottish health", "Welsh health", "NI health"
BASE = review.SOURCES[ODS].split("?")[0] + "/"
PUBLISHERS = {
    ODS: "NHS Organisation Data Service",
    SCOT: "Scottish Government",
    WALES: "Welsh Government",
    NI: "nidirect",
}
ENGLISH = "NHS trusts without foundation status"
FOUNDATION = "NHS foundation trusts"
TERRITORIAL = "Territorial NHS boards"
NATIONAL = "National health bodies"
BOARDS = "Local health boards"
SPECIAL = "Special health authorities"
HSC = "Health and Social Care trusts"
GROUPS = {
    "England": (ENGLISH, FOUNDATION),
    "Scotland": (TERRITORIAL, NATIONAL),
    "Wales": (BOARDS, ODS, SPECIAL),
    "Northern Ireland": (HSC,),
}
BY_NATION = {"England": ODS, "Wales": WALES, "Scotland": SCOT, "Northern Ireland": NI}
ODS_HEADER = ["id", "ods_name", "country", "active_ro57", "legal_end"]
FORMER = {"scot-nes", "scot-nss"}
HOSTED = "wales-nwssp"
WELSH_CODES = {"ods-rqf", "ods-rt4", "ods-ryt"}
STATUSES = ("included", "pending", "excluded", "unresolved")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def get_detail(code):
    request = Request(BASE + code, headers={"User-Agent": "UK-readiness-register-review/1.0"})
    for attempt in range(3):
        try:
            with build_opener(review.NoRedirect).open(request, timeout=30) as response:
                data = response.read(2_000_001)
                require(response.status == 200 and len(data) <= 2_000_000, "bad ODS detail")
                return json.loads(data)["Organisation"]
        except (OSError, HTTPException) as error:
            if attempt == 2 or (isinstance(error, HTTPError) and error.code < 500):
                raise
            time.sleep(2 ** attempt)


def ods_fact(row, org):
    code = row["OrgId"]
    require(org["OrgId"]["extension"] == code and org["Name"] == row["Name"]
            and org["Status"] == "Active", f"{code} list/detail mismatch")
    roles = org["Roles"]["Role"]
    require([r["id"] for r in roles if r.get("primaryRole") and r["Status"] == "Active"]
            == ["RO197"], f"{code} primary role")
    foundation = [r["Status"] for r in roles if r["id"] == "RO57"]
    require(all(s in ("Active", "Inactive") for s in foundation), f"{code} RO57 status")
    legal = [d for d in org["Date"] if d["Type"] == "Legal"]
    require(len(legal) <= 1, f"{code} ambiguous legal dates")
    end = legal[0].get("End", "") if legal else ""
    if end != "":
        date.fromisoformat(end)
    country = org["GeoLoc"]["Location"]["Country"]
    require(country in ("ENGLAND", "WALES"), f"{code} unexpected country")
    return ("ods-" + code.lower(), org["Name"].upper(), country, "Active" in foundation, end)


def ods_rows(text, detail=get_detail):
    rows = json.loads(text)["Organisations"]
    require(0 < len(rows) < 1000, "empty or capped ODS page")
    seen = set()
    for row in rows:
        code = row["OrgId"]
        require(re.fullmatch("[A-Z0-9]+", code) and code not in seen, "bad or duplicate ODS code")
        seen.add(code)
        require(row["Status"] == "Active" and row["PrimaryRoleId"] == "RO197", "wrong ODS list")
    with ThreadPoolExecutor(max_workers=4) as pool:
        return list(pool.map(lambda r: ods_fact(r, detail(r["OrgId"])), rows))


def directory(source, text):
    names = review.labels(source, text)
    require(names, "empty health directory")
    if source == WALES:
        # Desktop and mobile lists repeat the same organisations.
        half = len(names) // 2
        require(sorted(names[:half]) == sorted(names[half:]), "Welsh directory copies differ")
        names = names[:half]
    require(len(set(names)) == len(names), "duplicate directory name")
    return names


def compare(expected, observed):
    before, after = Counter(expected), Counter(observed)
    return dict(status="matched" if before == after else "changed",
                sha256=review.fingerprint(observed),
                added=sorted((after - before).elements()),
                removed=sorted((before - after).elements()))


def write_ods(path, facts):
    with path.open("x", encoding="utf-8", newline="") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(ODS_HEADER)
        for key, name, country, active, end in sorted(facts):
            writer.writerow((key, name, country, int(active), end))


def live(expected, fetch=review.download, detail=get_detail, ods_path=None):
    results = {}
    for source, rows in expected.items():
        try:
            text = fetch(review.SOURCES[source])
            observed = ods_rows(text, detail) if source == ODS else directory(source, text)
            require(len(observed) * 2 >= len(rows), "possibly truncated register")
            results[source] = compare(rows, observed)
        except (OSError, HTTPException, ValueError, KeyError, TypeError, IndexError, AttributeError) as error:
            results[source] = dict(status="unavailable", error=type(error).__name__)
        else:
            if source == ODS and ods_path:
                write_ods(ods_path, observed)
    return results


def read_json(path):
    return json.loads(path.read_bytes())


def decision(key, fact, link, as_of):
    if key in FORMER or key == HOSTED:
        return "excluded"
    if fact:
        _, _, country, _, end = fact
        if end and date.fromisoformat(end) <= as_of:
            return "excluded"
        if (country == "WALES") != (key in WELSH_CODES):
            return "unresolved"
    return "included" if link else "pending"


def reconcile(cohorts, organisations, facts, as_of):
    links = {}
    for org in organisations:
        identifier = org["register"]["identifier"]
        require(re.fullmatch("ODS [A-Z0-9]+", identifier), "invalid register code")
        key = "ods-" + identifier[4:].lower()
        require(key not in links, f"duplicate register code {key}")
        links[key] = (org["id"], org["name"])
    require(len({v[0] for v in links.values()}) == len(links), "duplicate tracker ID")

    ods = {row[0]: row for row in facts}
    require(len(ods) == len(facts), "duplicate ODS fact")
    groups = {(nation, scope) for nation, scopes in GROUPS.items() for scope in scopes}
    expected = {ODS: facts, SCOT: [], WALES: [], NI: []}
    records = {}
    for cohort in cohorts:
        nation, scope = cohort["nation"], cohort["scope"]
        require((nation, scope) in groups and cohort["complete"] is True and cohort["members"],
                f"missing, duplicate or incomplete group {scope}")
        groups.remove((nation, scope))
        source = BY_NATION[nation]
        require(cohort["source"] == review.SOURCES[source], f"unexpected source for {nation}")
        for member in cohort["members"]:
            key, name = member["id"], member["name"]
            require(key not in records, f"duplicate candidate {key}")
            fact = ods.pop(key, None)
            link = links.pop(key, None)
            status = decision(key, fact, link, as_of)
            require(status == {"assessed": "included"}.get(member["status"], member["status"]),
                    f"review decision differs for {key}")
            require((link is None and "tracker_id" not in member) or
                    (status == "included" and link == (member.get("tracker_id"), name)),
                    f"unverified tracker link {key}")
            reason = member.get("reason", "")
            require(bool(reason) == (status == "excluded"), f"exclusion evidence for {key}")
            if nation == "England" or scope == ODS:
                require(fact and fact[2] == nation.upper(), f"missing or misplaced ODS code {key}")
                ods_name = "VELINDRE NHS TRUST" if key == "ods-rqf" else name.upper()
                require(ods_name == fact[1], f"ODS name mismatch {key}")
                if nation == "England":
                    require(scope == (FOUNDATION if fact[3] else ENGLISH), f"RO57 mismatch {key}")
                else:
                    require(key in WELSH_CODES and status == "pending", f"Welsh overlap {key}")
                if status == "excluded":
                    require(reason == f"ODS legal end date {fact[4]}.", f"legal end mismatch {key}")
            else:
                require(not fact and not key.startswith("ods-"), f"misplaced ODS identity {key}")
            if source != ODS and key not in FORMER:
                aliases = {"ods-rqf": "Velindre NHS Trust", "ods-ryt": "Public Health Wales"}
                expected[source].append(aliases.get(key, name))
            records[key] = (key, nation, scope, name, status, member.get("tracker_id", ""), reason)
    require(not (groups or ods or links), "unmatched cohort, ODS or tracker records")
    require(FORMER | WELSH_CODES | {HOSTED} <= records.keys(), "missing boundary decisions")
    for names in expected.values():
        require(len(set(names)) == len(names), "ambiguous directory labels")
    return sorted(records.values()), expected


def snapshot():
    cohorts = [c for c in read_json(ROOT / "data/coverage/health.json")["cohorts"]
               if c["sector"] == "nhs-trusts"]
    organisations = read_json(ROOT / "data/organisations/nhs-trusts.json")["organisations"]
    with (HERE / "ods.csv").open(encoding="utf-8", newline="") as stream:
        facts = []
        reader = csv.reader(stream)
        require(next(reader, None) == ODS_HEADER, "unexpected ODS header")
        for key, name, country, active, end in reader:
            require(active in ("0", "1"), f"bad RO57 flag {key}")
            facts.append((key, name, country, active == "1", end))
    manifest = read_json(HERE / "manifest.json")
    as_of = date.fromisoformat(manifest["as_of"])
    records, expected = reconcile(cohorts, organisations, facts, as_of)
    counts = Counter(r[4] for r in records)
    require(manifest["counts"] == {"candidates": len(records), **{s: counts[s] for s in STATUSES}},
            "manifest counts differ")
    require(manifest["review_sha256"] == review.fingerprint(records), "review evidence changed")
    require(manifest["sources"] == [
        dict(name=PUBLISHERS[s], url=review.SOURCES[s], sha256=review.fingerprint(rows))
        for s, rows in expected.items()
    ], "source fingerprints differ")
    return as_of, records, expected


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", action="store_true", help="compare with current administrative sources")
    parser.add_argument("--ods", type=Path, help="save fresh ODS facts to a new CSV with --live")
    parser.add_argument("--csv", type=Path, help="write the reviewed snapshot to a new local CSV")
    args = parser.parse_args()
    if args.ods and not args.live:
        parser.error("--ods requires --live")
    as_of, records, expected = snapshot()
    if args.csv:
        with args.csv.open("x", newline="", encoding="utf-8") as stream:
            writer = csv.writer(stream)
            writer.writerow(["id", "nation", "scope", "name", "classification", "tracker_id", "reason"])
            writer.writerows(records)
    today = date.today()
    stale = not 0 <= (today - as_of).days <= 90
    counts = Counter(r[4] for r in records)
    report = dict(as_of=str(as_of), checked=str(today), stale=stale,
                  candidates=len(records), counts={s: counts[s] for s in STATUSES})
    if args.live:
        results = live(expected, ods_path=args.ods)
        report["sources"] = results
        report["ends_due"] = [row[0] for row in expected[ODS]
                              if row[4] and as_of < date.fromisoformat(row[4]) <= today]
    print(json.dumps(report, indent=2))
    if args.live and (stale or report["ends_due"] or
                      any(r["status"] != "matched" for r in results.values())):
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
