"""Reconcile one complete Companies House release with the retail directory."""
import argparse
from collections import Counter
import csv
from datetime import date
import hashlib
import io
import json
from pathlib import Path
import re
from zipfile import ZipFile

HERE = Path(__file__).resolve().parent
DIRECTORY = HERE.parents[1] / "internal/dashboard/directory.json"
BASE = "https://download.companieshouse.gov.uk/"
RETAIL = set("""
47110 47190 47210 47220 47230 47240 47250 47260 47290 47300 47410 47421
47429 47430 47510 47520 47530 47540 47591 47599 47610 47620 47630 47640
47650 47710 47721 47722 47730 47741 47749 47750 47760 47770 47781 47782
47789 47791 47799 47810 47820 47890 47910 47990 45320
""".split())
MOTOR = {"45111", "45112", "45190", "45400"}
NON_RETAIL = {"45200", "45310"}
CURRENT = RETAIL | MOTOR | NON_RETAIL
FIELDS = ["id", "classification", "reason", "sic1", "sic2", "sic3", "sic4"]
CLASSES = ("included", "pending", "excluded", "unresolved")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def parts(folder, day):
    files = sorted(folder.glob(f"BasicCompanyData-{day}-part*.zip"))
    require(files, f"missing Companies House release for {day}")
    expected = [f"BasicCompanyData-{day}-part{i+1}_{len(files)}.zip"
                for i in range(len(files))]
    require(sorted(expected) == [p.name for p in files], "missing or mixed parts")
    return [folder / name for name in expected]


def records(path, stats):
    with ZipFile(path) as archive:
        require(archive.namelist() == [path.stem + ".csv"], f"unexpected member in {path}")
        with io.TextIOWrapper(archive.open(path.stem + ".csv"),
                              encoding="utf-8-sig", newline="") as source:
            rows = csv.reader(source, strict=True)
            header = [v.strip() for v in next(rows, [])]
            require(header[1:2] == ["CompanyNumber"] and header[11:12] == ["CompanyStatus"]
                    and header[26:30] == [f"SICCode.SicText_{i}" for i in range(1, 5)],
                    f"unexpected header in {path}")
            for row in rows:
                if not row:
                    continue
                if len(row) < len(header):
                    # December 2026 has a line break before the last three fields.
                    tail = next(rows, [])
                    require(len(row) == len(header) - 3 and len(row) >= 30
                            and len(tail) == 4 and tail[0] == "",
                            f"unexpected split in {path} at {rows.line_num}")
                    row.extend(tail[1:])
                    stats["joined_lines"] += 1
                if len(row) != len(header):
                    raise ValueError(f"wrong field count in {path} at {rows.line_num}")
                stats["rows"] += 1
                yield row
    require(stats["rows"], f"empty part {path}")


def pilot():
    members = {}
    for item in json.loads(DIRECTORY.read_text(encoding="utf8")):
        if item["sector"] == "retail":
            key = "ch-" + item["number"]
            require(re.fullmatch(r"ch-[A-Z0-9]{8}", key) and key not in members,
                    "invalid or duplicate directory number")
            members[key] = {k: item[k] for k in ("group", "name", "checked")}
    require(members, "retail directory missing")
    return members


def classify(key, codes, members):
    if key.startswith("ch-BR"):
        return "excluded", "branch"
    if codes & RETAIL:
        if key in members:
            return "included", "directory"
        return "pending", "retail"
    if codes & MOTOR:
        return "unresolved", "motor"
    if codes & LEGACY:
        return "unresolved", "legacy"
    return "excluded", "repair_or_wholesale"


LEGACY = {str(n) for n in range(5000, 5300) if n // 100 in (50, 52)}
SCREEN = CURRENT | LEGACY


def scan(folder, day, members):
    candidates = {}
    inputs = []
    statuses, hits, reasons, classes = Counter(), Counter(), Counter(), Counter()
    active = no_code = secondary = mixed = 0
    for path in parts(folder, day):
        stats = dict(url=BASE + path.name, sha256=digest(path), rows=0, joined_lines=0)
        inputs.append(stats)
        for row in records(path, stats):
            status = row[11].strip()
            if status == "Active":
                active += 1
            slots = tuple(v.strip().split(" ", 1)[0] for v in row[26:30])
            codes = set(slots) - {"", "None"}
            if not codes:
                no_code += status == "Active"
                continue
            matched = codes & SCREEN
            if any(c.startswith(("45", "47")) and len(c) >= 5 and c not in CURRENT
                   for c in codes):
                raise ValueError(f"review unknown SIC in {path.name}, row {stats['rows']}")
            if not matched:
                continue
            statuses[status] += 1
            if status != "Active":
                continue
            key = "ch-" + row[1].strip()
            require(re.fullmatch(r"ch-[A-Z0-9]{8}", key) and key not in candidates,
                    f"invalid or duplicate candidate ID in {path.name}, row {stats['rows']}")
            require(all(re.fullmatch(r"[0-9]{4,5}", c) for c in codes),
                    f"unexpected SIC value for {key}")
            label, reason = classify(key, codes, members)
            candidates[key] = (label, reason, *slots)
            hits.update(matched)
            classes[label] += 1
            reasons[reason] += 1
            if codes & RETAIL:
                secondary += slots[0] not in RETAIL
                mixed += bool(codes - RETAIL)
    counts = {"candidates": len(candidates), **{k: classes[k] for k in CLASSES}}
    evidence = dict(as_of=day, inputs=inputs, rows=sum(p["rows"] for p in inputs),
                    active=active, active_without_sic=no_code,
                    active_outside_frame=active - len(candidates),
                    screened_by_status=statuses, active_by_code=hits, by_reason=reasons,
                    retail_only_in_later_slots=secondary, retail_with_other_codes=mixed,
                    directory={key: dict(item, decision=candidates.get(key, ("outside_frame",))[0])
                               for key, item in members.items()}, counts=counts)
    return candidates, evidence


def write_csv(path, rows):
    with path.open("w", encoding="utf8", newline="") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(FIELDS)
        writer.writerows((k, *rows[k]) for k in sorted(rows))


def save(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n",
                    encoding="utf8", newline="\n")


def compare(previous, day, rows, output):
    old = json.loads((previous / "evidence.json").read_text(encoding="utf8"))
    then = date.fromisoformat(old["as_of"])
    now = date.fromisoformat(day)
    require(then < now, "previous release must be earlier")
    source = previous / "candidates.csv"
    require(old["candidates_sha256"] == digest(source), "previous extract fingerprint mismatch")
    changes = Counter(added=0, removed=0, changed=0, unchanged=0)
    seen = set()
    with source.open(encoding="utf8", newline="") as stream, \
            output.open("w", encoding="utf8", newline="") as dest:
        reader = csv.reader(stream)
        require(next(reader, []) == FIELDS, "invalid previous header")
        writer = csv.writer(dest, lineterminator="\n")
        writer.writerow(["id", "change"] + [f"{side}_{k}" for side in ("old", "new")
                                            for k in FIELDS[1:]])
        blank = ("",) * (len(FIELDS) - 1)
        for key, *before in reader:
            require(key not in seen and len(before) == len(blank), "invalid previous record")
            seen.add(key)
            after = rows.get(key, blank)
            if tuple(before) == after:
                changes["unchanged"] += 1
                continue
            event = "changed" if key in rows else "removed"
            changes[event] += 1
            writer.writerow((key, event, *before, *after))
        require(len(seen) == old["counts"]["candidates"], "incomplete previous extract")
        for key in sorted(rows.keys() - seen):
            changes["added"] += 1
            writer.writerow((key, "added", *blank, *rows[key]))
    months = 12 * (now.year - then.year) + now.month - then.month
    return dict(previous=then.isoformat(), current=day, consecutive_months=months == 1,
                previous_sha256=old["candidates_sha256"], changes=changes)


def manifest(report):
    return {
        "schema_version": 1,
        "sector": "retail",
        "as_of": report["as_of"],
        "scope": ("Active Companies House registrations declaring current SIC divisions 47 or "
                  "45 or legacy four-digit 50/52 in any slot. Included means a current retail "
                  "code (47 or 45320) and an exact retail directory number match."),
        "limitations": ("Declared activities can be stale, mixed or missing. Broad motor sales "
                        "and legacy codes need review. No complete UK trader denominator, "
                        "nation breakdown, trading verification or assessment inference."),
        "sources": [
            {"name": "Companies House Free Company Data Product", "url": BASE + "en_output.html"},
            {"name": "Companies House condensed SIC list",
             "url": "https://resources.companieshouse.gov.uk/sic/"},
            {"name": "Tracker directory, retail entries",
             "url": "https://github.com/ctsquire/uk-post-quantum-readiness-tracker/"
                    "blob/main/internal/dashboard/directory.json"},
        ],
        "counts": report["counts"],
    }


def refresh(folder, day, out, previous=None):
    require(date.fromisoformat(day).isoformat() == day, "expected YYYY-MM-DD")
    if (date.today() - date.fromisoformat(day)).days > 45:
        print("Stale release (over 45 days old). Check the publisher for newer data.")
    pinned = json.loads((HERE / "evidence.json").read_text(encoding="utf8"))
    rows, report = scan(folder, day, pilot())
    require(rows, "empty candidate frame")
    out.mkdir(parents=True, exist_ok=False)
    extract = out / "candidates.csv"
    write_csv(extract, rows)
    report["candidates_sha256"] = digest(extract)
    summary = manifest(report)
    if day == pinned["as_of"]:
        require(report == pinned, "reproduction differs from pinned evidence")
        require(summary == json.loads((HERE / "manifest.json").read_text(encoding="utf8")),
                "manifest differs from pinned release")
    if previous:
        diff = compare(previous, day, rows, out / "changes.csv")
        save(out / "comparison.json", diff)
        print(json.dumps(diff))
    else:
        print("No previous release supplied. Monthly changes unavailable.")
    save(out / "manifest.json", summary)
    save(out / "evidence.json", report)
    print(day, json.dumps(report["counts"]))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path, help="folder containing all dated ZIP parts")
    parser.add_argument("output", type=Path, help="new local output folder")
    parser.add_argument("--day", required=True, help="release date YYYY-MM-DD")
    parser.add_argument("--previous", type=Path, help="previous output folder")
    args = parser.parse_args()
    refresh(args.input, args.day, args.output, args.previous)
