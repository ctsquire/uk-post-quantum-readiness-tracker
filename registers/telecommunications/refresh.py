"""Offline reconciliation of the Ofcom frame and reviewed legal links (Python 3.11+)."""

import argparse
import csv
import hashlib
import io
import json
import re
import subprocess
from collections import Counter
from datetime import date
from pathlib import Path
from zipfile import ZipFile

HERE = Path(__file__).resolve().parent
DIRECTORY = HERE.parents[1] / "internal/dashboard/directory.json"
RETAIL = {"Landline": "landline", "Fixed broadband": "broadband", "Mobile pay monthly": "mobile"}
EE = "EE (aggregrate of T-Mobile, Orange & 4GEE)"  # spelling in the release
STATUSES = ("included", "pending", "excluded", "unresolved")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def pdf_text(path):
    return subprocess.check_output(
        ["pdftotext", "-layout", "-enc", "UTF-8", str(path.resolve()), "-"],
        encoding="utf8")


def annex(text):
    """Read both columns of pdftotext -layout, retaining A2's own group boundaries."""
    headings = [
        ("Fixed network and service providers", "fixed"),
        ("Wireless internet service providers", "wisp"),
        ("Mobile network operators", "mobile-fwa"),
        ("Satellite providers", "satellite"),
        ("Mobile network operators", "mno"),
        ("Neutral host providers", "neutral"),
    ]
    lines = [line.strip() for line in text.splitlines()]
    entries = []
    group = None
    for line in lines:
        if line == "A3 - Glossary" and group:
            break
        if headings and line == headings[0][0]:
            _, group = headings.pop(0)
        elif group and line.startswith("O2 Business also supplied data"):
            entries.append(("O2 Business", "additional"))
        elif group and line.startswith("(including County Broadband)"):
            require(entries[-2] == ("Freedom Truespeed Group", "wisp"), "changed wireless wrap")
            entries[-2] = ("Freedom Truespeed Group (including County Broadband)", "wisp")
        elif group and line == "Infrastructure":
            require(entries[-2] == ("Cornerstone Telecommunications", "neutral"), "changed host wrap")
            entries[-2] = ("Cornerstone Telecommunications Infrastructure", "neutral")
        if group:
            for item in line.split("•")[1:]:
                entries.append((re.sub(r" (8|9|10|11|12)$", "", item.strip()), group))
    require(not headings, "incomplete A2 headings")
    return entries


def retail(rows, quarter):
    entries = []
    for title, group in RETAIL.items():
        matches = [i for i, r in enumerate(rows) if r and r[0].startswith(title + " complaints per ")]
        require(len(matches) == 1, f"missing or repeated {title}")
        i = matches[0]
        header = rows[i+1]
        require(header.count(quarter) == 1 and list(filter(None, header))[-1] == quarter,
                f"wrong quarter for {title}")
        column = header.index(quarter)
        for row in rows[i+2:]:
            require(len(row) > column and row[0], f"incomplete {title}")
            if row[0] == "Industry Average":
                break
            if row[column].strip():
                require(row[column].strip().isdigit(), f"unexpected value for {row[0]}")
                entries.append(("EE" if row[0] == EE else row[0], group))
        else:
            raise ValueError(f"missing end of {title}")
    return entries


def read_part(path, wanted, found):
    count = joined = 0
    with ZipFile(path) as z:
        require(z.namelist() == [path.stem + ".csv"], f"unexpected contents of {path}")
        with io.TextIOWrapper(z.open(z.namelist()[0]), encoding="utf-8-sig", newline="") as f:
            rows = csv.reader(f)
            header = [s.strip() for s in next(rows)]
            require(header[:2] == ["CompanyName", "CompanyNumber"] and
                    header[11] == "CompanyStatus", f"schema changed in {path}")
            for row in rows:
                if not row:
                    continue
                while len(row) < len(header):
                    tail = next(rows, [])
                    require(len(tail) > 1 and not tail[0], f"broken row in {path} line {rows.line_num}")
                    row.extend(tail[1:])
                    joined += 1
                if len(row) != len(header):
                    raise ValueError(f"wrong width in {path} line {rows.line_num}")
                count += 1
                number = row[1].strip()
                if number in wanted:
                    require(number not in found, f"duplicate number {number}")
                    found[number] = [row[0].strip(), row[11].strip()]
    require(count, f"empty part {path}")
    return dict(rows=count, joined_lines=joined)


def companies(folder, snapshot, wanted):
    files = sorted(folder.glob(f"BasicCompanyData-{snapshot}-part*.zip"))
    n = len(files)
    expected = {f"BasicCompanyData-{snapshot}-part{i}_{n}.zip" for i in range(1, n+1)}
    require(files and {p.name for p in files} == expected, f"missing or mixed parts for {snapshot}")
    found, parts = {}, []
    for path in files:
        parts.append(dict(source="https://download.companieshouse.gov.uk/" + path.name,
                          sha256=sha(path), **read_part(path, wanted, found)))
    return found, parts


def review():
    with (HERE / "review.csv").open(encoding="utf8", newline="") as f:
        rows = list(csv.DictReader(f))
    for field in ("id", "label", "number"):
        values = [r[field] for r in rows if r[field] or field != "number"]
        require(len(values) == len(set(values)), f"duplicate {field}")
    for r in rows:
        groups = r["memberships"].split()
        require(re.fullmatch(r"tel-[a-z0-9-]+", r["id"]) and r["label"] and groups and
                len(groups) == len(set(groups)), f"invalid candidate {r}")
        require(r["mobile_role"] in (("network", "hosted") if "mobile" in groups else ("",)),
                f"check mobile role {r['id']}")
        if r["number"]:
            require(re.fullmatch(r"[A-Z0-9]{8}", r["number"]) and r["company"] and
                    r["reference"] in {"fees-1", "fees-2", "fees-3", "directory", "srn", "decision"},
                    f"missing legal evidence {r['id']}")
        else:
            require(not r["company"] and not r["reference"], f"partial link {r['id']}")
    return rows


def classify(row, found, directory):
    if row["memberships"] == "neutral":
        return "excluded", "neutral host only"
    number = row["number"]
    if not number:
        return "unresolved", "legal link unverified"
    if number not in found:
        return "unresolved", "number absent"
    name, status = found[number]
    if name != row["company"] or status != "Active":
        return "unresolved", "check name or status"
    if number not in directory:
        return "pending", "awaiting review for representation"
    if directory[number].upper() != name:
        return "unresolved", "directory name mismatch"
    return "included", "website directory"


def counts(records):
    totals = Counter(r["status"] for r in records.values())
    return dict(candidates=len(records), **{k: totals[k] for k in STATUSES})


def compare(old, new):
    return {key: {"before": old.get(key), "after": new.get(key)}
            for key in sorted(old.keys() | new.keys()) if old.get(key) != new.get(key)}


def freshness(today, snapshot, publication, quarter, year):
    start = date(int(quarter[:4]), int(quarter[-1])*3, 1)
    ages = {"Companies House": (date.fromisoformat(snapshot), 45),
            "Connected Nations": (date.fromisoformat(publication), 400),
            "complaints": (start, 215),
            "charges": (date(int(year[:4]), 4, 1), 400)}
    return [f"{key} stale or future ({day})" for key, (day, limit) in ages.items()
            if not 0 <= (today-day).days <= limit]


def check_fee(row, pages):
    page = pages[int(row["reference"][-1])-1]
    label = re.sub(r" (?:LIMITED|LTD)$", "", row["company"])
    require(label == row["label"].upper() and
            row["company"] in [s.strip(" •\t") for s in page.splitlines()],
            f"check fee link {row['id']}")


def reconcile(args):
    manifest = json.loads((HERE / "manifest.json").read_text(encoding="utf8"))
    cn, complaints, fees, ch, _ = manifest["sources"]
    for src in (cn, complaints, fees):
        path = args.ofcom / src["file"]
        require(sha(path) == src["sha256"], f"changed {path}, review release first")
    rows = review()
    entries = annex(pdf_text(args.ofcom / cn["file"]))
    with (args.ofcom / "complaints.csv").open(encoding="utf-8-sig", newline="") as f:
        entries.extend(retail(list(csv.reader(f)), complaints["quarter"]))
    expected = Counter((r["label"], g) for r in rows for g in r["memberships"].split())
    actual = Counter(entries)
    require(expected == actual, f"review missing {actual-expected}, removed {expected-actual}")
    memberships = Counter(group for _, group in entries)
    require(memberships == manifest["memberships"], "update membership totals")
    fee_pages = pdf_text(args.ofcom / fees["file"]).upper().split("\f")
    for row in rows:
        if row["reference"].startswith("fees-"):
            check_fee(row, fee_pages)

    snapshot = args.snapshot or ch["snapshot"]
    date.fromisoformat(snapshot)
    found, parts = companies(args.ch, snapshot, {r["number"] for r in rows if r["number"]})
    if snapshot == ch["snapshot"]:
        require(parts == ch["parts"], "Companies House fingerprint or row count changed")
    directory = {r["number"]: r["name"] for r in json.loads(DIRECTORY.read_text(encoding="utf8"))
                 if r["sector"] == "telecommunications"}
    records = {}
    for row in rows:
        status, reason = classify(row, found, directory)
        records[row["id"]] = dict(row, status=status, reason=reason,
                                  company_record=found.get(row["number"]))
    result = dict(snapshot=snapshot, parts=parts, counts=counts(records), records=records,
                  ofcom={src["file"]: src["sha256"] for src in (cn, complaints, fees)},
                  warnings=freshness(args.today, snapshot, cn["published"], complaints["quarter"],
                                     fees["year"]))
    baseline = {r["id"]: r["status"] for r in rows}
    result["review_changes"] = compare(baseline, {k: v["status"] for k, v in records.items()})
    if args.previous:
        old = json.loads(args.previous.read_text(encoding="utf8"))
        require(old["snapshot"] <= snapshot, "previous snapshot is newer")
        result["changes"] = compare(old["records"], records)
        result["source_changes"] = compare(old["ofcom"], result["ofcom"])
    args.output.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf8")
    print(snapshot, result["counts"], "warnings:", result["warnings"],
          "review changes:", sorted(result["review_changes"]))
    if args.previous:
        print("comparison:", sorted(result["changes"]), "Ofcom changes:", sorted(result["source_changes"]))
    require(not result["review_changes"] and result["counts"] == manifest["counts"],
            "classification change, inspect output before updating review")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ofcom", type=Path, required=True, help="folder with Ofcom PDFs and CSV")
    parser.add_argument("--ch", type=Path, required=True, help="folder with monthly ZIPs")
    parser.add_argument("--snapshot", help="Companies House date for a new comparison")
    parser.add_argument("--today", type=date.fromisoformat, default=date.today())
    parser.add_argument("--previous", type=Path)
    parser.add_argument("--output", type=Path, required=True)
    reconcile(parser.parse_args())
