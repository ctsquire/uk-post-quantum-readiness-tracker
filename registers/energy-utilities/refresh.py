"""Replay approved membership decisions, audit downloads and compare snapshots."""
import argparse
import csv
import hashlib
import json
import re
import sys
from collections import Counter, defaultdict
from datetime import date
from pathlib import Path

from extract import extract

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SOURCES = {"gbe", "gbg", "nie", "nig", "niw", "englanda", "walesa", "sc", "sc2", "scw"}
SUPPLY = {"dual", "business", "supply"}
GAP = "gap-ofgem-electricity-p25"
UNRESOLVED = {
    GAP: "No name or number between Yu Energy Retail and E.ON UK.",
    "ofgem-eneco-30167836": "Registration jurisdiction unverified. Retain the Ofgem key.",
}
FIELDS = ["source", "role", "label", "printed_id", "id"]


def load(path):
    return json.loads(path.read_text(encoding="utf8"))


def read_rows(path, expected):
    digest = hashlib.sha256(path.read_text(encoding="utf8").encode()).hexdigest()
    if digest != expected:
        raise ValueError(f"review changed membership mapping SHA-256 {digest}")
    with path.open(encoding="utf8", newline="") as stream:
        reader = csv.reader(stream, strict=True)
        if next(reader, None) != FIELDS:
            raise ValueError("unexpected membership columns")
        return [tuple(row) for row in reader]


def build(rows, directory, cohorts):
    grouped = defaultdict(list)
    seen = set()
    for source, role, label, printed, key in rows:
        record = (source, role, label, printed)
        if source not in SOURCES or record in seen or not role or not re.fullmatch("[a-z0-9-]+", key):
            raise ValueError(f"unknown source, duplicate or incomplete row {record}")
        if key == GAP or not label:
            if key != GAP or record != ("gbe", "business", "", ""):
                raise ValueError("unreviewed blank record")
        if source.startswith("gb") and key.startswith("ch-") and key[3:] != printed.lower().zfill(8):
            raise ValueError(f"number mismatch {key}")
        seen.add(record)
        grouped[key].append(dict(zip(FIELDS, record)))
    if {r[0] for r in rows} != SOURCES or not UNRESOLVED.keys() <= grouped.keys():
        raise ValueError("missing cohort or unresolved record")

    for region, region_name in (("gbe", "Great Britain"), ("nie", "Northern Ireland")):
        cohort, = [c for c in cohorts if c["sector"] == "energy-utilities" and c["nation"] == region_name]
        expected = Counter(m["id"] for m in cohort["members"])
        observed = Counter(k for s, r, label, _, k in rows if s == region and r in SUPPLY and label)
        if expected != observed:
            raise ValueError(f"review {region} against regulated.json: {expected - observed}, {observed - expected}")

    represented = {"ch-" + d["number"].lower(): d for d in directory if d["sector"] == "energy-utilities"}
    if not represented.keys() <= grouped.keys() or represented.keys() & UNRESOLVED.keys():
        raise ValueError("review unlinked directory entries")
    candidates = {}
    counts = dict.fromkeys(("included", "pending", "excluded", "unresolved"), 0)
    for key, memberships in sorted(grouped.items()):
        item = {"memberships": sorted(memberships, key=lambda m: tuple(m.values()))}
        if key in UNRESOLVED:
            status = "unresolved"
            item["reason"] = UNRESOLVED[key]
        elif key in represented:
            status = "included"
            item["directory_number"] = represented[key]["number"]
        else:
            status = "pending"
        counts[status] += 1
        item["status"] = status
        candidates[key] = item
    return {"counts": {"candidates": len(candidates), **counts}, "candidates": candidates}


def replay():
    manifest = load(HERE / "manifest.json")
    rows = read_rows(HERE / "memberships.csv", manifest["memberships_sha256"])
    snapshot = build(rows, load(ROOT / "internal/dashboard/directory.json"),
                     load(ROOT / "data/coverage/regulated.json")["cohorts"])
    if snapshot["counts"] != manifest["counts"]:
        raise ValueError(f"manifest counts differ from {snapshot['counts']}")
    snapshot.update(as_of=manifest["as_of"], sector=manifest["sector"],
                    sources={s["key"]: s for s in manifest["sources"]})
    return rows, snapshot


def compare(old, new):
    if old["sector"] != new["sector"] or date.fromisoformat(old["as_of"]) > date.fromisoformat(new["as_of"]):
        raise ValueError("wrong sector or later comparison baseline")
    result = {}
    for section in ("candidates", "sources"):
        a, b = old[section], new[section]
        result[section] = {
            "added": sorted(b.keys() - a.keys()),
            "removed": sorted(a.keys() - b.keys()),
            "changed": sorted(k for k in a.keys() & b.keys() if a[k] != b[k]),
        }
    return result


def audit(folder, sources, rows, companies=None):
    errors = []
    for key, source in sources.items():
        path = (companies if companies and key.endswith(".zip") else folder) / key
        if not path.is_file():
            errors.append(f"missing {key}")
            continue
        with path.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        if digest != source["sha256"]:
            errors.append(f"changed {key} SHA-256 {digest}")
    if not any(s.startswith("missing ") for s in errors):
        original = Counter(row[:4] for row in rows)
        observed = Counter(extract(folder))
        for change, records in [("absent", original - observed), ("new", observed - original)]:
            for row, n in sorted(records.items()):
                errors.append(f"{change} x{n} {row}")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, help="write reviewed snapshot JSON")
    parser.add_argument("--previous", type=Path, help="earlier snapshot JSON")
    parser.add_argument("--inputs", type=Path, help="verify saved regulator files and Companies House parts")
    parser.add_argument("--companies", type=Path, help="separate folder for the seven ZIPs")
    parser.add_argument("--on", type=date.fromisoformat, default=date.today(), help="freshness date YYYY-MM-DD")
    args = parser.parse_args()
    rows, snapshot = replay()
    print(snapshot["as_of"], snapshot["counts"])
    if args.previous:
        print(json.dumps(compare(load(args.previous), snapshot), indent=2))
    if args.inputs:
        errors = audit(args.inputs, snapshot["sources"], rows, args.companies)
        if errors:
            print("\n".join(errors), file=sys.stderr)
            return 1
        print("Hashes and extracted memberships match.")
    age = (args.on - date.fromisoformat(snapshot["as_of"])).days
    if not 0 <= age <= 40:
        print(f"Review stale or future-dated ({age} days old).", file=sys.stderr)
        return 1
    if args.output:
        args.output.write_text(json.dumps(snapshot, indent=2, ensure_ascii=False) + "\n", encoding="utf8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
