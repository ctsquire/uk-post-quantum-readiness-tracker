"""Build a local education reconciliation from saved public lists. No network access."""

import argparse
from collections import Counter, defaultdict
import csv
from datetime import date
import hashlib
import json
from pathlib import Path
import re
import sys

from sources import memberships, provider_index, require

HERE = Path(__file__).resolve().parent
DIRECTORY = HERE.parents[1] / "internal/dashboard/directory.json"
PILOTS = {"10031982": "02609100", "10039956": "07933838"}
STATES = ("included", "pending", "excluded", "unresolved")
FIELDS = ("id", "status", "tracker_id", "role", "name", "basis", "category", "company",
          "charity", "trading", "embedded", "awards", "removal")


def read_csv(path):
    with path.open(encoding="utf-8", newline="") as f:
        return list(csv.DictReader(f))


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def text_digest(path):
    # The same tracked file may have CRLF on Windows and LF on Linux.
    return hashlib.sha256(path.read_bytes().replace(b"\r\n", b"\n")).hexdigest()


def directory():
    entries = json.loads(DIRECTORY.read_text(encoding="utf-8"))
    pairs = [(e["number"], e["name"]) for e in entries if e["sector"] == "education"]
    require(sorted(k for k, _ in pairs) == sorted(PILOTS.values()), "Review directory change")
    return dict(pairs)


def reconcile(records, reviews, index, websites):
    mapping = {(r["role"], r["name"]): r for r in reviews}
    require(len(mapping) == len(reviews), "Duplicate review key")
    groups = defaultdict(list)
    seen = set()
    for record in records:
        row = record.copy()
        role, name = row["role"], row["name"]
        number = row.pop("number", "")
        if re.fullmatch("[0-9]{8}", number):
            basis = "provider" if role == "ofs" else "removed"
        else:
            require(number in {"", "Not applicable"}, f"Invalid UKPRN for {name}")
            review = mapping.pop((role, name), None)
            require(review, f"Review missing for {role} / {name}")
            number, basis = review["id"], review["basis"]
            if number.isdigit():
                require(re.fullmatch("[0-9]{8}", number) and index.get(number) == review["index_name"],
                        f"Check provider index for {number} / {name}")
            else:
                require(re.fullmatch("(ni|wa)-[a-z]+", number) and not review["index_name"],
                        f"Bad local key for {name}")
            require(basis in {"provider", "removed", "award", "uncertain"}, f"Bad basis for {name}")
        require((role, number) not in seen, f"Duplicate {role} / {number}")
        seen.add((role, number))
        groups[number].append(dict(row, id=number, basis=basis))
    require(not mapping, f"Review obsolete entries {sorted(mapping)}")
    result = []
    matched = set()
    for number, rows in sorted(groups.items()):
        bases = {r["basis"] for r in rows}
        roles = {r["role"] for r in rows}
        require("ofs" not in roles or "removed" not in bases, f"Conflicting OfS rows {number}")
        tracker = PILOTS.get(number, "")
        if tracker:
            require(any(r["role"] == "ofs" and r["name"] == websites[tracker] for r in rows),
                    f"Review pilot link {tracker}")
            matched.add(tracker)
            status = "included"
        elif "uncertain" in bases:
            status = "unresolved"
        elif "provider" in bases:
            status = "pending"
        else:
            status = "excluded"
        for row in sorted(rows, key=lambda r: r["role"]):
            result.append(dict(row, status=status, tracker_id=tracker))
    require(matched == set(websites), "Unmatched Education directory entry")
    return result


def counts(rows):
    by_id = {}
    for r in rows:
        state = r["status"]
        require(state in STATES and by_id.setdefault(r["id"], state) == state, "Invalid status")
    totals = Counter(by_id.values())
    return {"candidates": len(by_id), **{state: totals[state] for state in STATES}}


def compare(before, after):
    def group(rows):
        groups = defaultdict(dict)
        for r in rows:
            groups[r["id"]][r["role"]] = tuple(r.get(k, "") for k in FIELDS)
        return groups

    old, new = group(before), group(after)
    return {"added": sorted(new.keys() - old.keys()), "removed": sorted(old.keys() - new.keys()),
            "changed": sorted(i for i in old.keys() & new.keys() if old[i] != new[i])}


def build(raw, out, as_of, previous):
    meta = json.loads((HERE / "manifest.json").read_text(encoding="utf-8"))
    old = json.loads((previous / "manifest.json").read_text(encoding="utf-8"))
    require(old["sector"] == "education" and old["schema_version"] == 1, "Invalid baseline")
    prior_date = date.fromisoformat(old["as_of"])
    require(prior_date <= as_of <= date.today(), "Check snapshot dates")
    inputs = meta["sources"]
    for source in inputs:
        path = raw / source["file"]
        require(path.is_file(), f"Missing input {path}")
        fingerprint = digest(path)
        if source["file"] == "ids.xlsx":
            require(fingerprint == source["sha256"], "Review new UKPRN index")
        else:
            source["retrieved"] = as_of.isoformat()
        if as_of == prior_date:
            expected = next(s for s in old["sources"] if s["file"] == source["file"])
            require(fingerprint == expected["sha256"], f"Snapshot hash mismatch for {path}")
        source["sha256"] = fingerprint
    records = list(memberships(raw))
    require(all(r.get("removal", "") <= as_of.isoformat() for r in records),
            "Review a future removal before excluding it")
    rows = reconcile(records, read_csv(HERE / "review.csv"),
                     provider_index(raw / "ids.xlsx"), directory())
    meta.update(as_of=as_of.isoformat(), counts=counts(rows),
                memberships=dict(sorted(Counter(r["role"] for r in rows).items())))
    meta["directory_sha256"] = text_digest(DIRECTORY)
    meta["review_sha256"] = text_digest(HERE / "review.csv")
    prior = read_csv(previous / "evidence.csv")
    require(counts(prior) == old["counts"] and text_digest(previous / "evidence.csv")
            == old["evidence_sha256"], "Prior snapshot does not reconcile")
    changes = compare(prior, rows)
    hashes = {s["file"]: s["sha256"] for s in old["sources"]}
    changes["unchanged_files"] = [s["file"] for s in inputs if hashes.get(s["file"]) == s["sha256"]]
    if (as_of - prior_date).days > 35:
        changes["warning"] = "More than 35 days since previous snapshot"
    out.mkdir(parents=True, exist_ok=False)
    with (out / "evidence.csv").open("w", encoding="utf-8", newline="") as f:
        writer = csv.DictWriter(f, FIELDS, lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    meta["evidence_sha256"] = text_digest(out / "evidence.csv")
    for name, data in (("manifest", meta), ("changes", changes)):
        (out / f"{name}.json").write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n",
                                          encoding="utf-8", newline="\n")
    print(meta["counts"], changes)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--as-of", required=True, type=date.fromisoformat)
    parser.add_argument("--previous", type=Path, default=HERE)
    args = parser.parse_args()
    try:
        build(args.raw, args.out, args.as_of, args.previous)
    except (ValueError, OSError, KeyError, IndexError) as error:
        sys.exit(f"Education refresh failed. Retain the last snapshot and flag it as stale. {error}")
