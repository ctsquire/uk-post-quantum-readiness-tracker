"""Reconcile local Companies House parts with the Technology directory."""
import argparse
import csv
import hashlib
import io
import json
import re
from collections import Counter
from datetime import date
from pathlib import Path
from zipfile import ZipFile

HERE = Path(__file__).resolve().parent
CH = "https://download.companieshouse.gov.uk/"
DIRECTORY = "internal/dashboard/directory.json"
CODES = {"58210", "58290", "62011", "62012", "62020", "62030", "62090", "63110"}
TELECOMS = {"61100", "61200", "61300", "61900"}
SLOTS = [f"SICCode.SicText_{i}" for i in range(1, 5)]
FIELDS = ["id", "decision", "status", "sic1", "sic2", "sic3", "sic4"]
DECISIONS = ("included", "pending", "excluded", "unresolved")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def directory_ids(path):
    ids = [r["number"] for r in json.loads(path.read_bytes()) if r["sector"] == "technology"]
    require(ids and len(ids) == len(set(ids)) and
            all(re.fullmatch("[A-Z0-9]{8}", n) for n in ids), "invalid Technology directory")
    return set(ids)


def parts(folder, day):
    prefix = f"BasicCompanyData-{day}-part"
    files = sorted(folder.glob(prefix + "*.zip"))
    require(files, f"missing snapshot for {day}")
    total = int(files[0].stem.split("_")[-1])
    require(len(files) == total and {p.name for p in files} == {
        f"{prefix}{i}_{total}.zip" for i in range(1, total + 1)
    }, "missing or mixed snapshot parts")
    return files


def records(stream, stats):
    rows = csv.reader(stream, strict=True)
    header = [v.strip() for v in next(rows, [])]
    require(header[1:2] == ["CompanyNumber"] and header[11:12] == ["CompanyStatus"]
            and header[26:30] == SLOTS, "unexpected Companies House header")
    for row in rows:
        if not row:
            continue
        # In December one previous-name field was split after column 52.
        if len(row) == 52 and header[52:53] == ["PreviousName_10.CompanyName"]:
            tail = next(rows, [])
            require(len(tail) == 4 and tail[0] == "", "invalid continuation")
            row.extend(tail[1:])
            stats["joined_lines"] += 1
        require(len(row) == len(header), f"wrong width near line {rows.line_num}")
        stats["rows"] += 1
        yield row[1].strip(), row[11].strip(), row[26:30]


def classify(number, status, codes, represented):
    if not status:
        return "unresolved"
    if status != "Active":
        return "excluded"
    if codes & {"74990", "99999"}:
        return "unresolved"
    return "included" if number in represented else "pending"


def screen(files, represented):
    candidates = {}
    seen = set()
    links = {"ch-" + n: None for n in sorted(represented)}
    inputs = []
    gaps = Counter(no_numeric_sic=0, legacy_only=0)
    for path in files:
        stats = dict(url=CH + path.name, sha256=digest(path), rows=0, joined_lines=0)
        with ZipFile(path) as archive:
            member = path.stem + ".csv"
            require(archive.namelist() == [member], f"unexpected contents of {path.name}")
            with io.TextIOWrapper(archive.open(member), encoding="utf-8-sig", newline="") as f:
                for number, status, slots in records(f, stats):
                    require(number and number not in seen, f"missing or duplicate company number {number}")
                    seen.add(number)
                    sic = [s.strip().partition(" ")[0] if s.strip() != "None Supplied" else ""
                           for s in slots]
                    codes = set(sic) - {""}
                    require(all(c.isascii() and c.isdigit() and len(c) in (4, 5)
                                for c in codes), "unexpected SIC format")
                    if not codes:
                        gaps["no_numeric_sic"] += 1
                    elif all(len(c) == 4 for c in codes):
                        gaps["legacy_only"] += 1
                    match = not CODES.isdisjoint(codes)
                    if not match and number not in represented:
                        continue
                    key = "ch-" + number
                    require(re.fullmatch("[A-Z0-9]{8}", number), "invalid company number")
                    decision = classify(number, status, codes, represented) if match else "outside"
                    if number in represented:
                        links[key] = dict(decision=decision, status=status, sic=sic)
                    if match:
                        candidates[key] = (decision, status, *sic)
        require(stats["rows"], f"empty part {path.name}")
        inputs.append(stats)
    require(candidates, "no Technology candidates, check the source")
    return candidates, links, inputs, gaps


def summarise(candidates, links, inputs, gaps, day, extract):
    counts = dict.fromkeys(DECISIONS, 0)
    statuses = Counter()
    by_code = Counter()
    overlaps = Counter(secondary_only=0, multiple_selected=0, telecoms=0,
                       computer_manufacture=0, other_codes=0)
    for decision, status, *sic in candidates.values():
        counts[decision] += 1
        statuses[status] += 1
        codes = set(sic) - {""}
        selected = CODES & codes
        by_code.update(selected)
        overlaps["secondary_only"] += sic[0] not in CODES
        overlaps["multiple_selected"] += len(selected) > 1
        overlaps["telecoms"] += bool(codes & TELECOMS)
        overlaps["computer_manufacture"] += "26200" in codes
        overlaps["other_codes"] += bool(codes - CODES)
    return {
        "schema_version": 1, "sector": "technology", "as_of": day,
        "scope": "Distinct Companies House numbers declaring at least one selected software, "
                 "IT services or hosting code in any of four slots. Inclusion requires Active "
                 "status, no dormant or non-trading code and an exact Technology directory ID.",
        "limitations": "Self-reported activities cannot establish trading or cloud provision. "
                       "Missing or legacy-only codes, non-registered operators and other activities "
                       "leave the UK sector denominator unknown. Directory membership alone gives "
                       "no assessment or observation.",
        "sources": [
            {"name": "Companies House Free Company Data Product", "url": CH + "en_output.html",
             "parts": inputs},
            {"name": "Companies House condensed SIC list",
             "url": "https://resources.companieshouse.gov.uk/sic/"},
            {"name": "Tracker Technology directory numbers",
             "url": "https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/main/"
                    + DIRECTORY,
             "ids_sha256": hashlib.sha256("\n".join(sorted(links)).encode()).hexdigest()},
        ],
        "source_rows": sum(p["rows"] for p in inputs), "source_gaps": gaps,
        "counts": {"candidates": len(candidates), **counts},
        "candidate_status": dict(sorted(statuses.items())),
        "candidate_sic": {c: by_code[c] for c in sorted(CODES)},
        "candidate_overlaps": overlaps, "directory": links,
        "candidates_sha256": digest(extract),
    }


def compare(previous, candidates, manifest, output):
    old = json.loads((previous / "manifest.json").read_bytes())
    path = previous / "candidates.csv"
    require(old["sector"] == "technology" and old["schema_version"] == 1
            and old["candidate_sic"].keys() == manifest["candidate_sic"].keys()
            and old["candidates_sha256"] == digest(path), "incompatible previous extract")
    start, end = (date.fromisoformat(m["as_of"]) for m in (old, manifest))
    months = (end.year - start.year) * 12 + end.month - start.month
    require(months > 0, "expected an earlier month")
    changes = Counter(added=0, removed=0, changed=0, unchanged=0)
    seen = set()
    with path.open(encoding="utf-8", newline="") as f, output.open(
            "w", encoding="utf-8", newline="") as out:
        reader = csv.reader(f, strict=True)
        require(next(reader, []) == FIELDS, "unexpected previous columns")
        writer = csv.writer(out, lineterminator="\n")
        writer.writerow(["id", "change"] + [p + k for p in ("old_", "new_") for k in FIELDS[1:]])
        empty = ("",) * (len(FIELDS) - 1)
        for key, *values in reader:
            require(len(values) == len(empty) and key not in seen, "invalid previous record")
            seen.add(key)
            current = candidates.get(key, empty)
            if tuple(values) == current:
                changes["unchanged"] += 1
            else:
                kind = "removed" if current == empty else "changed"
                changes[kind] += 1
                writer.writerow([key, kind, *values, *current])
        require(len(seen) == old["counts"]["candidates"], "previous count mismatch")
        for key in sorted(candidates.keys() - seen):
            changes["added"] += 1
            writer.writerow([key, "added", *empty, *candidates[key]])
    return {
        "from": old["as_of"], "to": manifest["as_of"], "missing_months": months - 1,
        "previous_sha256": old["candidates_sha256"], "current_sha256": manifest["candidates_sha256"],
        "changes": changes, "changes_sha256": digest(output),
    }


def refresh(folder, day, output, previous=None, directory=HERE.parents[1] / DIRECTORY):
    require(date.fromisoformat(day).isoformat() == day, "use YYYY-MM-DD")
    require(not output.exists(), "choose a new output directory")
    data = screen(parts(folder, day), directory_ids(directory))
    candidates = data[0]
    output.mkdir(parents=True)
    extract = output / "candidates.csv"
    with extract.open("w", encoding="utf-8", newline="") as f:
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(FIELDS)
        writer.writerows((key, *values) for key, values in sorted(candidates.items()))
    manifest = summarise(*data, day, extract)
    pin = HERE / "manifest.json"
    if pin.exists():
        baseline = json.loads(pin.read_bytes())
        if baseline["as_of"] == day:
            require(manifest == baseline, "snapshot differs from committed manifest")
    if previous:
        delta = compare(previous, candidates, manifest, output / "changes.csv")
        (output / "comparison.json").write_bytes((json.dumps(delta, indent=2) + "\n").encode())
        print(json.dumps(delta))
    else:
        print("No comparison supplied. Monthly changes unknown.")
    (output / "manifest.json").write_bytes((json.dumps(manifest, indent=2) + "\n").encode())
    print(day, manifest["counts"])
    return manifest


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="local folder with all dated ZIP parts")
    parser.add_argument("day", help="snapshot label YYYY-MM-DD")
    parser.add_argument("output", type=Path, help="new local directory")
    parser.add_argument("--previous", type=Path, help="earlier month's output directory")
    args = parser.parse_args()
    if args.day[:7] < date.today().isoformat()[:7]:
        print("Historical snapshot. Check for a newer publication before using as current.")
    refresh(args.folder, args.day, args.output, args.previous)
