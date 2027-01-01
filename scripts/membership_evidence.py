"""Compare the released membership lists with the reviewed evidence stored beside them.

The index digest shows that a list has not changed. It cannot show that the IDs
are the reviewed ones, because swapping one ID for another keeps every count.
Run from the repository root. This check makes no network requests.
"""
import argparse
from collections import Counter
import csv
import hashlib
import json
from pathlib import Path
import re

from scripts import daily_membership as dm

# These lists come from bulk downloads that are not kept in Git. Only the
# separately reviewed members below can be checked here. Replay the rest with
# refresh.py in the sector's register folder and the source files it names.
PARTIAL = {"manufacturing", "transport"}
DECISIONS = ("included", "pending", "excluded", "unresolved")
# Match the source refresh format, which includes legacy R and suffix identifiers.
COMPANY_NUMBER = re.compile(r"[A-Z0-9]{8}")


def manifest(sector):
    return dm.load(dm.ROOT / "registers" / sector / "manifest.json")


def decided(links):
    """Company links reviewed in a sector register. A pilot website alone is not eligibility."""
    return [key for key, link in links.items() if link["decision"] == "included"]


def rows(sector, name):
    with (dm.ROOT / "registers" / sector / name).open(encoding="utf8", newline="") as source:
        return list(csv.DictReader(source))


def cohorts(name, sector):
    """Members of a coverage list, omitting those reviewed as ineligible."""
    doc = dm.load(dm.ROOT / "data/coverage" / (name + ".json"))
    return [m["id"] for c in doc["cohorts"] if c["sector"] == sector
            for m in c["members"] if m["status"] != "excluded"]


def company(ident):
    """Evidence files write company numbers as ch-<number>, sometimes in lower case."""
    return ident[3:].upper() if ident.startswith("ch-") else ident


def expected():
    """Reviewed IDs for each sector, following docs/daily-membership.md."""
    eligible = ("included", "pending")
    reviews = json.loads((dm.ROOT / "registers/commodity-trading/reviews.json").read_text(encoding="utf8"))
    # Two energy rows are unresolved: a blank row in the Ofgem list and Eneco.
    unresolved = {"gap-ofgem-electricity-p25", "ofgem-eneco-30167836"}
    found = {
        "banks-and-building-societies": [r["frn"] for r in rows("banks-and-building-societies", "review.csv")
                                         if r["decision"] == "included"],
        "central-government": [r["content_id"] for r in rows("central-government", "decisions.csv")
                               if r["decision"] in eligible],
        "commodity-trading": [key for key, r in reviews.items() if r["role"] in
                              ("trading-manager", "commodity-dealer", "market-intermediation")],
        "education": [r["id"] for r in rows("education", "evidence.csv") if r["status"] in eligible],
        "energy-utilities": [r["id"] for r in rows("energy-utilities", "memberships.csv")
                             if r["id"] not in unresolved],
        "insurance": cohorts("regulated", "insurance"),
        "local-government": [r["id"] for r in rows("local-government", "councils.csv")
                             if r["status"] in eligible],
        "manufacturing": [key for key, link in manifest("manufacturing")["pilot"].items() if link[0] == "included"],
        "nhs-trusts": cohorts("health", "nhs-trusts"),
        "pharmaceuticals": [r["id"] for r in rows("pharmaceuticals", "review.csv")
                            if r["decision"] == "included"],
        # A label found only among fixed providers still needs its role confirmed.
        "telecommunications": [r["number"] for r in rows("telecommunications", "review.csv")
                               if r["status"] in eligible and r["memberships"] != "fixed"],
        # An orr- key marks a rail heading without a confirmed company.
        "transport": [r["id"] for r in rows("transport", "rail.csv") if not r["id"].startswith("orr-")]
        + [m["id"] for m in dm.load(dm.ROOT / "data/coverage/airlines.json")["cohorts"][0]["members"]
           if m["status"] != "excluded"],
    }
    found["professional-services"] = list(manifest("professional-services")["included_links"])
    found["retail"] = decided(dm.load(dm.ROOT / "registers/retail/evidence.json")["directory"])
    found["technology"] = decided(manifest("technology")["directory"])
    return {sector: {company(i) for i in ids} for sector, ids in found.items()}


def ineligible():
    """Transport website entries that the register places outside its population."""
    return {"transport": {company(i) for i in manifest("transport")["outside_frame_directory_ids"]}}


def reconcile_counts(sector, decisions, register):
    counts = register["counts"]
    dm.require(sum(decisions.values()) == counts["candidates"]
               and all(decisions[key] == counts[key] for key in DECISIONS),
               f"{sector}: candidate decision counts differ from manifest")


def manufacturing_members(path, register):
    """Recompute the eligible IDs from the fingerprinted, private candidate extract."""
    with path.open("rb") as stream:
        fingerprint = hashlib.file_digest(stream, "sha256").hexdigest()
    dm.require(fingerprint == register["candidates_sha256"], "manufacturing: candidate fingerprint mismatch")
    seen, members, decisions = set(), set(), Counter()
    with path.open(encoding="utf8", newline="") as stream:
        rows = csv.DictReader(stream, strict=True)
        dm.require(rows.fieldnames == ["company_number", "decision", "sic_1", "sic_2", "sic_3", "sic_4"],
                   "manufacturing: invalid candidate header")
        for row in rows:
            key, decision = row["company_number"], row["decision"]
            dm.require(None not in row and None not in row.values() and COMPANY_NUMBER.fullmatch(key)
                       and key not in seen and decision in DECISIONS, "manufacturing: invalid or duplicate candidate")
            seen.add(key)
            decisions[decision] += 1
            if decision in ("included", "pending"):
                members.add(key)
    reconcile_counts("manufacturing", decisions, register)
    return members


def unique_fields(pairs):
    result = dict(pairs)
    dm.require(len(result) == len(pairs), "transport: duplicate candidate field")
    return result


def transport_members(path, register):
    """Only reviewed CAA, ORR and DVSA licence-linked company IDs count as members.

    The wider activity-screen candidates remain pending, not licence evidence.
    Canonical hashing matches registers/transport/refresh.py.
    """
    candidates = json.loads(path.read_bytes(), object_pairs_hook=unique_fields)
    fingerprint = hashlib.sha256(json.dumps(candidates, sort_keys=True, separators=(",", ":")).encode()).hexdigest()
    dm.require(fingerprint == register["candidates_sha256"], "transport: candidate fingerprint mismatch")
    dm.require(isinstance(candidates, dict), "transport: invalid candidate extract")
    members, decisions = set(), Counter()
    for key, row in candidates.items():
        dm.require(isinstance(row, list) and len(row) == 2 and row[0] in DECISIONS
                   and isinstance(row[1], list) and all(isinstance(tag, str) for tag in row[1]),
                   "transport: invalid candidate decision")
        decision, evidence = row
        decisions[decision] += 1
        if key.startswith("ch-"):
            number = company(key)
            dm.require(COMPANY_NUMBER.fullmatch(number), "transport: invalid company number")
            if decision in ("included", "pending") and any(tag.startswith(("CAA:", "ORR:", "DVSA:")) for tag in evidence):
                dm.require(number not in members, "transport: duplicate company membership")
                members.add(number)
    reconcile_counts("transport", decisions, register)
    return members


def compare(sector, listed, reviewed, barred=frozenset(), complete=None):
    """Stop on any reviewed ID missing from the list, or any listed ID without evidence."""
    listed = set(listed)
    dm.require(reviewed, f"{sector}: no reviewed evidence")
    missing = sorted(reviewed - listed)
    dm.require(not missing, f"{sector}: reviewed IDs missing from the list: {missing[:5]}")
    wrong = sorted(listed & barred)
    dm.require(not wrong, f"{sector}: listed IDs reviewed as ineligible: {wrong[:5]}")
    extra = sorted(listed - reviewed)
    if complete is None:
        complete = sector not in PARTIAL
    if complete:
        dm.require(not extra, f"{sector}: listed IDs without reviewed evidence: {extra[:5]}")
    return len(reviewed), len(listed)


def check(folder=None, bulk=None):
    folder = folder or dm.ROOT / "data/daily"
    index = dm.load(folder / "index.json")
    evidence, barred = expected(), ineligible()
    dm.require(set(evidence) == set(index) == dm.SECTORS, "sector set mismatch")
    if bulk is not None:
        dm.require(set(bulk) == PARTIAL, "provide both bulk candidate extracts for a full evidence check")
        reconciled = {
            "manufacturing": manufacturing_members(bulk["manufacturing"], manifest("manufacturing")),
            "transport": transport_members(bulk["transport"], manifest("transport")),
        }
        for sector, members in reconciled.items():
            dm.require(evidence[sector] <= members, f"{sector}: reviewed identifiers missing from bulk evidence")
        evidence.update(reconciled)
    result = {}
    for sector, metadata in sorted(index.items()):
        listed = dm.membership(folder, sector, metadata, manifest(sector))
        result[sector] = compare(sector, listed, evidence[sector], barred.get(sector, set()),
                                 complete=bulk is not None or sector not in PARTIAL)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manufacturing-extract", type=Path, help="manifest-pinned local candidates.csv")
    parser.add_argument("--transport-extract", type=Path, help="manifest-pinned local candidates.json")
    args = parser.parse_args()
    if bool(args.manufacturing_extract) != bool(args.transport_extract):
        parser.error("provide both bulk candidate extracts for a full evidence check")
    bulk = ({"manufacturing": args.manufacturing_extract, "transport": args.transport_extract}
            if args.manufacturing_extract else None)
    for name, (reviewed, listed) in check(bulk=bulk).items():
        print(f"{name}: {reviewed:,} of {listed:,} listed IDs checked against stored evidence")
