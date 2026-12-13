"""Review administrative records by source ID. A name match is only a lead."""
import hashlib
import json
from collections import Counter, defaultdict
from datetime import date

STATES = ("included", "pending", "excluded", "unresolved")
ELIGIBLE = {"trading-manager", "commodity-dealer", "market-intermediation"}
EXCLUDED = {"holding-and-support", "securities-only"}
UK = {"united kingdom", "england", "wales", "scotland", "northern ireland"}
# Only classify recognised foreign labels. New spellings go to review.
OVERSEAS = {
    "australia", "bahamas", "bermuda", "canada", "cayman islands", "china", "denmark",
    "ghana", "guernsey", "hong kong", "israel", "japan", "jersey", "mexico", "netherlands",
    "nigeria", "norway", "singapore", "switzerland", "uganda", "united arab emirates",
    "united states", "united states of america (usa)", "virgin islands, british",
}


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def save(path, data):
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")


def fingerprint(data):
    raw = json.dumps(data, sort_keys=True, separators=(",", ":")).encode()
    return hashlib.sha256(raw).hexdigest()


def company_decision(row, review, listed):
    if review is None:
        return "unresolved", "activity-unverified"
    if (row[0], row[2]) != (review["name"], review["sic"]):
        return "unresolved", "review-mismatch"
    role = review["role"]
    if role in EXCLUDED:
        return "excluded", role
    if role not in ELIGIBLE:
        raise ValueError(f"unknown review role {role}")
    return ("included" if listed else "pending"), role


def remit_decision(kind, country):
    if kind.casefold() == "natural person":
        return "excluded", "individual"
    if country.casefold() in OVERSEAS:
        return "excluded", "overseas"
    if country.casefold() in UK:
        return "unresolved", "uk-wholesale-registration"
    return "unresolved", "residence-unknown"


def classify(companies, remit, reviews, represented):
    ledger = {}
    names = defaultdict(list)
    for key, row in sorted(companies.items()):
        name, matching, declared, _ = row
        names[name.casefold()].append("ch-" + key)
        listed = key in represented
        state, reason = company_decision(row, reviews.get(key), listed)
        ledger["ch-" + key] = dict(state=state, reason=reason, listed=listed,
                                   name=name, matching=matching, declared=declared)
    for code, (name, kind, country) in sorted(remit.items()):
        state, reason = remit_decision(kind, country)
        entry = dict(state=state, reason=reason)
        if reason != "individual":
            entry.update(name=name, residence=country, leads=names.get(name.casefold(), []))
        ledger["remit-" + code] = entry
    return ledger


def summary(ledger, sources, as_of, reviews, represented):
    ch, remit = sources["companies_house"], sources["gb_remit"]
    states = Counter(row["state"] for row in ledger.values())
    counts = {"candidates": len(ledger), **{s: states[s] for s in STATES}}
    if sum(counts[s] for s in STATES) != len(ledger) or len(ledger) != ch["unique_candidates"] + remit["registrations"]:
        raise ValueError("candidate counts do not reconcile")
    ages = {name: (date.fromisoformat(as_of) - date.fromisoformat(stamp)).days
            for name, stamp in (("companies_house", ch["snapshot"]), ("gb_remit", remit["published"]))}
    return {
        "schema_version": 1,
        "sector": "commodity-trading",
        "as_of": as_of,
        "scope": "Active Companies House numbers in 12 SIC codes and all GB REMIT codes, counted as distinct source records. Inclusion requires a verified trading, management or intermediation role and representation by company number in the sector directory.",
        "limitations": "UK trader denominator unknown. Activity codes mix businesses and omit others. Ofgem supplies no common company key or trading role. Source records can overlap. No assessment inferred.",
        "sources": [
            {"name": "Companies House basic company data", "url": "https://download.companieshouse.gov.uk/en_output.html",
             "snapshot": ch["snapshot"]},
            {"name": "Ofgem public GB REMIT register", "url": remit["source"],
             "published": remit["published"], "sha256": remit["sha256"]},
            {"name": "Companies House accounts (filings in reviews.json)",
             "url": "https://find-and-update.company-information.service.gov.uk/"},
        ],
        "counts": counts,
        "denominator": None,
        "age_days": ages,
        "stale": [k for k, v in ages.items() if v > 45],
        "reasons": dict(sorted(Counter(r["reason"] for r in ledger.values()).items())),
        "sic_66120": ch["sic"]["66120"]["count"],
        "multiple_selected_codes": sum(" | " in r.get("matching", "") for r in ledger.values()),
        "registrations_with_name_leads": sum(bool(r.get("leads")) for r in ledger.values()),
        "directory": {k: ledger.get("ch-" + k, {}).get("state", "outside-screen") for k in sorted(represented)},
        "review_states": {k: ledger.get("ch-" + k, {}).get("state", "outside-screen") for k in sorted(reviews)},
        "reviews_outside_screen": sorted(k for k in reviews if "ch-" + k not in ledger),
        "sources_digest": fingerprint(sources),
        "reviews_digest": fingerprint(reviews),
        "ledger_digest": fingerprint(ledger),
    }


def compare(previous, ledger, manifest):
    old = load(previous / "ledger.json")
    baseline = load(previous / "manifest.json")
    if (baseline["sector"], baseline["schema_version"], baseline["ledger_digest"]) != (
            "commodity-trading", 1, fingerprint(old)):
        raise ValueError("invalid previous register or ledger digest")
    if baseline["as_of"] > manifest["as_of"]:
        raise ValueError("previous review is newer")
    actual = Counter(r["state"] for r in old.values())
    if baseline["counts"] != {"candidates": len(old), **{s: actual[s] for s in STATES}}:
        raise ValueError("previous counts differ from ledger")
    added = sorted(ledger.keys() - old.keys())
    removed = sorted(old.keys() - ledger.keys())
    changed = {k: sorted(f for f in old[k].keys() | ledger[k].keys() if old[k].get(f) != ledger[k].get(f))
               for k in sorted(old.keys() & ledger.keys()) if old[k] != ledger[k]}
    return {
        "from": baseline["as_of"], "to": manifest["as_of"],
        "sources_changed": baseline["sources_digest"] != manifest["sources_digest"],
        "reviews_changed": baseline["reviews_digest"] != manifest["reviews_digest"],
        "count_delta": {k: v - baseline["counts"][k] for k, v in manifest["counts"].items()},
        "added": added, "removed": removed, "changed": changed,
    }
