"""Reconcile local Companies House monthly ZIPs. Python 3.11+."""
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

DOWNLOAD = "https://download.companieshouse.gov.uk/"
SOURCES = [
    {"name": "Companies House Free Company Data Product", "url": DOWNLOAD + "en_output.html"},
    {"name": "Companies House condensed SIC list", "url": "https://resources.companieshouse.gov.uk/sic/"},
    {"name": "Tracker manufacturing website sample, 2026-12-12",
     "url": "https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/"
            "3e83b15e1676b82aa5cea77f8e8cb093c46e3fba/data/coverage/samples.json"},
    {"name": "ONS UK SIC 2003, section D (legacy screen)",
     "url": "https://cy.ons.gov.uk/file?uri=%2Fmethodology%2Fclassificationsandstandards%2Fukstandardindustrialclassificationofeconomicactivities%2Fuksicarchive%2Fsicea200tcm77231995.pdf"},
]
# Companies House Section C, reviewed 2026-12-13. One line per division.
SECTION_C = frozenset("""
10110 10120 10130 10200 10310 10320 10390 10410 10420 10511 10512 10519 10520 10611 10612 10620 10710 10720 10730 10810 10821 10822 10831 10832 10840 10850 10860 10890 10910 10920
11010 11020 11030 11040 11050 11060 11070
12000
13100 13200 13300 13910 13921 13922 13923 13931 13939 13940 13950 13960 13990
14110 14120 14131 14132 14141 14142 14190 14200 14310 14390
15110 15120 15200
16100 16210 16220 16230 16240 16290
17110 17120 17211 17219 17220 17230 17240 17290
18110 18121 18129 18130 18140 18201 18202 18203
19100 19201 19209
20110 20120 20130 20140 20150 20160 20170 20200 20301 20302 20411 20412 20420 20510 20520 20530 20590 20600
21100 21200
22110 22190 22210 22220 22230 22290
23110 23120 23130 23140 23190 23200 23310 23320 23410 23420 23430 23440 23490 23510 23520 23610 23620 23630 23640 23650 23690 23700 23910 23990
24100 24200 24310 24320 24330 24340 24410 24420 24430 24440 24450 24460 24510 24520 24530 24540
25110 25120 25210 25290 25300 25400 25500 25610 25620 25710 25720 25730 25910 25920 25930 25940 25990
26110 26120 26200 26301 26309 26400 26511 26512 26513 26514 26520 26600 26701 26702 26800
27110 27120 27200 27310 27320 27330 27400 27510 27520 27900
28110 28120 28131 28132 28140 28150 28210 28220 28230 28240 28250 28290 28301 28302 28410 28490 28910 28921 28922 28923 28930 28940 28950 28960 28990
29100 29201 29202 29203 29310 29320
30110 30120 30200 30300 30400 30910 30920 30990
31010 31020 31030 31090
32110 32120 32130 32200 32300 32401 32409 32500 32910 32990
33110 33120 33130 33140 33150 33160 33170 33190 33200
""".split())
PHARMA = {"21100", "21200"}
PILOT = ("01261512", "01672070")
COLUMNS = ["company_number", "decision", "sic_1", "sic_2", "sic_3", "sic_4"]
DECISIONS = ("included", "pending", "excluded", "unresolved")
SIC = re.compile(r"([0-9]{4,5})(?: - .*)?", re.DOTALL)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def parts(folder, day):
    prefix = f"BasicCompanyData-{day}-part"
    files = sorted(folder.glob(prefix + "*.zip"))
    expected = [folder / f"{prefix}{i}_{len(files)}.zip" for i in range(1, len(files) + 1)]
    if not files or set(files) != set(expected):
        raise ValueError(f"{day}: missing or inconsistent Companies House parts")
    return expected


def parse_sic(value):
    value = value.strip()
    if value in ("", "None Supplied"):
        return ""
    match = SIC.fullmatch(value)
    if not match:
        raise ValueError("unexpected SIC format")
    code = match[1]
    if len(code) == 5 and "10" <= code[:2] <= "33" and code not in SECTION_C:
        raise ValueError(f"review new Section C code {code}")
    return code


def classify(number, codes):
    if any(c in SECTION_C and c not in PHARMA for c in codes):
        return "included" if number in PILOT else "pending"
    if any(len(c) == 4 and "15" <= c[:2] <= "37" for c in codes):
        return "unresolved"
    if any(c in PHARMA for c in codes):
        return "excluded"
    return None


def read_part(path, members, totals):
    count = joined = 0
    with ZipFile(path) as archive:
        if archive.namelist() != [path.stem + ".csv"]:
            raise ValueError(f"unexpected contents of {path.name}")
        with io.TextIOWrapper(archive.open(archive.namelist()[0]),
                              encoding="utf-8-sig", newline="") as stream:
            reader = csv.reader(stream, strict=True)
            header = [v.strip() for v in next(reader, [])]
            if (len(header) != 55 or header[1] != "CompanyNumber" or
                    header[11] != "CompanyStatus" or
                    header[26:30] != [f"SICCode.SicText_{i}" for i in range(1, 5)]):
                raise ValueError(f"unexpected header in {path.name}")
            for row in reader:
                if not row:
                    continue
                # Split in previous-name fields, beyond all fields used here.
                if len(row) == 52:
                    tail = next(reader, [])
                    if len(tail) != 4 or tail[0]:
                        raise ValueError(f"bad continuation in {path.name} at {reader.line_num}")
                    row.extend(tail[1:])
                    joined += 1
                if len(row) != len(header):
                    raise ValueError(f"bad width in {path.name} at {reader.line_num}")
                count += 1
                status = row[11].strip()
                if status != "Active":
                    totals["other_status"] += 1
                    continue
                codes = tuple(map(parse_sic, row[26:30]))
                if not any(codes):
                    totals["active_no_sic"] += 1
                    continue
                number = row[1].strip()
                decision = classify(number, codes)
                if decision is None:
                    totals["active_outside_screen"] += 1
                    continue
                if not re.fullmatch("[A-Z0-9]{8}", number):
                    raise ValueError(f"check company number in {path.name} at {reader.line_num}")
                record = (decision, *codes)
                if number in members:
                    if members[number] != record:
                        raise ValueError(f"conflicting candidate {number}")
                    totals["duplicate_candidates"] += 1
                else:
                    members[number] = record
    if not count:
        raise ValueError(f"empty part {path.name}")
    return dict(url=DOWNLOAD + path.name, rows=count, joined_lines=joined, sha256=digest(path))


def summarise(members):
    counts = Counter(dict.fromkeys(DECISIONS, 0))
    divisions = Counter()
    overlap = Counter()
    for decision, *codes in members.values():
        counts[decision] += 1
        current = {c for c in codes if c in SECTION_C}
        divisions.update({c[:2] for c in current})
        if decision in ("included", "pending"):
            if current & PHARMA:
                overlap["also_division_21"] += 1
            if any(len(c) == 5 and c not in SECTION_C for c in codes):
                overlap["also_outside_section_c"] += 1
            if len({c[:2] for c in current - PHARMA}) > 1:
                overlap["multiple_qualifying_divisions"] += 1
            if codes[0] not in SECTION_C or codes[0] in PHARMA:
                overlap["qualify_only_in_slots_2_to_4"] += 1
    counts["candidates"] = len(members)
    return counts, dict(sorted(divisions.items())), overlap


def refresh(folder, day, output):
    members = {}
    totals = Counter(dict.fromkeys(("other_status", "active_no_sic",
                                   "active_outside_screen", "duplicate_candidates"), 0))
    inputs = [read_part(p, members, totals) for p in parts(folder, day)]
    counts, divisions, overlap = summarise(members)
    rows = sum(p["rows"] for p in inputs)
    if not members or rows != sum(totals.values()) + len(members):
        raise ValueError("empty or unreconciled screen")
    output.mkdir(parents=True, exist_ok=False)
    extract = output / "candidates.csv"
    with extract.open("w", newline="", encoding="utf-8") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(COLUMNS)
        writer.writerows((n, *members[n]) for n in sorted(members))
    manifest = dict(
        schema_version=1, sector="manufacturing", as_of=str(day),
        scope="Active Companies House numbers declaring UK SIC Section C in any slot, "
              "plus possible legacy manufacturers. Divisions 10–20 and 22–33 qualify. "
              "Only exact manufacturing website sample IDs are included. Other matches await review.",
        limitations="Declared activity only. Division 21 alone does not qualify. Legacy-only "
                    "matches remain unresolved. Missing declarations, unregistered businesses "
                    "and actual UK production are not covered reliably. Total UK population unknown.",
        sources=SOURCES, counts=counts, source_rows=rows, inputs=inputs, other_rows=totals,
        candidates_by_current_division=divisions, qualifying_overlaps=overlap,
        qualifying_companies=counts["included"] + counts["pending"],
        pilot={n: list(members.get(n, ("outside screen",))) for n in PILOT},
        candidates_sha256=digest(extract),
    )
    (output / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2)
                                          + "\n", encoding="utf-8", newline="\n")
    return manifest


def previous_extract(folder, day):
    manifest = json.loads((folder / "manifest.json").read_text(encoding="utf-8"))
    old = date.fromisoformat(manifest["as_of"])
    if manifest["sector"] != "manufacturing" or manifest["schema_version"] != 1 or old >= day:
        raise ValueError("expected an earlier manufacturing snapshot (schema 1)")
    path = folder / "candidates.csv"
    if digest(path) != manifest["candidates_sha256"]:
        raise ValueError("previous extract fingerprint mismatch")
    records = {}
    with path.open(encoding="utf-8", newline="") as stream:
        reader = csv.reader(stream)
        if next(reader, []) != COLUMNS:
            raise ValueError("bad previous extract header")
        for number, decision, *codes in reader:
            if number in records or len(codes) != 4 or decision not in DECISIONS:
                raise ValueError("bad previous extract row")
            records[number] = (decision, *codes)
    if summarise(records)[0] != manifest["counts"]:
        raise ValueError("previous counts do not reconcile")
    return old, records


def compare(previous, output, day):
    old, before = previous_extract(previous, day)
    changes = Counter(added=0, removed=0, changed=0, unchanged=0)
    with (output / "candidates.csv").open(encoding="utf-8", newline="") as stream, \
            (output / "changes.csv").open("w", encoding="utf-8", newline="") as diff:
        writer = csv.writer(diff, lineterminator="\n")
        writer.writerow(["company_number", "change"] +
                        [prefix + c for prefix in ("old_", "new_") for c in COLUMNS[1:]])
        current = csv.reader(stream)
        next(current)
        blank = ("",) * 5
        for number, *record in current:
            earlier = before.pop(number, blank)
            if earlier == tuple(record):
                changes["unchanged"] += 1
                continue
            kind = "added" if earlier == blank else "changed"
            writer.writerow([number, kind, *earlier, *record])
            changes[kind] += 1
        for number, record in before.items():
            writer.writerow([number, "removed", *record, *blank])
            changes["removed"] += 1
    gap = (day.year - old.year) * 12 + day.month - old.month
    return dict(previous=str(old), as_of=str(day), consecutive_months=gap == 1, **changes)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("day", type=date.fromisoformat)
    parser.add_argument("output", type=Path)
    parser.add_argument("--previous", type=Path)
    parser.add_argument("--verify", type=Path, help="require an exact manifest match")
    args = parser.parse_args()
    age = (date.today() - args.day).days
    if age < 0:
        parser.error("future snapshot date")
    if age > 45:
        print(f"STALE: snapshot is {age} days old")
    manifest = refresh(args.folder, args.day, args.output)
    if args.verify and manifest != json.loads(args.verify.read_text(encoding="utf-8")):
        parser.error("manifest mismatch, check source hashes and decisions")
    print(json.dumps(manifest["counts"]))
    if args.previous:
        result = compare(args.previous, args.output, args.day)
        print(json.dumps(result))
        (args.output / "comparison.json").write_text(json.dumps(result, indent=2) + "\n",
                                                      encoding="utf-8")
    else:
        print("No previous extract supplied. Monthly changes unavailable.")


if __name__ == "__main__":
    main()
