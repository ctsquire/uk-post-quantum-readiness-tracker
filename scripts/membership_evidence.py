"""Compare the released membership lists with the reviewed evidence stored beside them.

The index digest shows that a list has not changed. It cannot show that the IDs
are the reviewed ones, because swapping one ID for another keeps every count.
Run from the repository root. This check makes no network requests.
"""
import csv
import json

from scripts import daily_membership as dm

# These lists come from bulk downloads that are not kept in Git. Only the
# separately reviewed members below can be checked here. Replay the rest with
# refresh.py in the sector's register folder and the source files it names.
PARTIAL = {"manufacturing", "transport"}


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


def compare(sector, listed, reviewed, barred=frozenset()):
    """Stop on any reviewed ID missing from the list, or any listed ID without evidence."""
    listed = set(listed)
    dm.require(reviewed, f"{sector}: no reviewed evidence")
    missing = sorted(reviewed - listed)
    dm.require(not missing, f"{sector}: reviewed IDs missing from the list: {missing[:5]}")
    wrong = sorted(listed & barred)
    dm.require(not wrong, f"{sector}: listed IDs reviewed as ineligible: {wrong[:5]}")
    extra = sorted(listed - reviewed)
    if sector not in PARTIAL:
        dm.require(not extra, f"{sector}: listed IDs without reviewed evidence: {extra[:5]}")
    return len(reviewed), len(listed)


def check(folder=None):
    folder = folder or dm.ROOT / "data/daily"
    index = dm.load(folder / "index.json")
    evidence, barred = expected(), ineligible()
    dm.require(set(evidence) == set(index) == dm.SECTORS, "sector set mismatch")
    result = {}
    for sector, metadata in sorted(index.items()):
        listed = dm.membership(folder, sector, metadata, manifest(sector))
        result[sector] = compare(sector, listed, evidence[sector], barred.get(sector, set()))
    return result


if __name__ == "__main__":
    for name, (reviewed, listed) in check().items():
        print(f"{name}: {reviewed:,} of {listed:,} listed IDs checked against stored evidence")
