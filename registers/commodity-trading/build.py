#!/usr/bin/env python3
"""Build two separate, auditable review lists from public register downloads."""
import argparse
import csv
import hashlib
import io
import re
from collections import Counter
from datetime import date
from pathlib import Path
from xml.etree import ElementTree as ET
from zipfile import BadZipFile, ZipFile

from review import classify, compare, load, save, summary

HERE = Path(__file__).resolve().parent
CODES = set("35140 35230 46110 46120 46210 46240 46360 46370 46711 46719 46720 66120".split())
CH = "https://download.companieshouse.gov.uk/"
REMIT = "https://www.ofgem.gov.uk/data/public-version-gb-remit-registration-database"


def require(test, message):
    if not test:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def read_remit(path):
    with ZipFile(path) as z:
        sheets = [x for x in z.namelist() if re.fullmatch(r"xl/worksheets/sheet[0-9]+.xml", x)]
        require(sheets == ["xl/worksheets/sheet1.xml"], "check Ofgem sheets")
        strings = ["".join(si.itertext()) for si in ET.fromstring(z.read("xl/sharedStrings.xml"))]
        sheet = ET.fromstring(z.read("xl/worksheets/sheet1.xml"))
    records = {}
    header = None
    for row in sheet.findall(".//{*}sheetData/{*}row"):
        vals = {}
        for cell in row.findall("{*}c"):
            require(cell.get("t") in ("s", "n", None), "unexpected Ofgem cell type")
            val = cell.findtext("{*}v")
            if val is not None:
                vals[re.sub(r"\d+", "", cell.get("r"))] = strings[int(val)] if cell.get("t") == "s" else val
        if not vals:
            continue
        fields = [vals.get(k, "").strip() for k in "ABCD"]
        if header is None:
            header = fields
            require(header == ["Registration Code", "Name of Market Participant",
                               "Person Type", "Country of Residence"], "unexpected Ofgem format")
            continue
        code, name, kind, country = fields
        require(re.fullmatch(r"[A-Z0-9.]+", code) and name and code not in records,
                "invalid or duplicate Ofgem ID, or missing participant")
        require(kind.lower() in ("legal person", "natural person"), "unrecognised Ofgem person type")
        records[code] = (name if kind.lower() == "legal person" else "", kind, country)
    require(records, "empty Ofgem register")
    return records


def read_ch(src, day):
    parts = sorted(src.glob(f"BasicCompanyData-{day}-part*_*.zip"))
    require(parts, "no Companies House parts")
    size = int(parts[0].stem.split("_")[-1])
    expected = {f"BasicCompanyData-{day}-part{i}_{size}.zip" for i in range(1, size + 1)}
    require({p.name for p in parts} == expected, "missing or mixed parts")
    candidates, counts, input_files, labels = {}, Counter(), [], {}
    for part in parts:
        n = joined = 0
        with ZipFile(part) as z:
            require(z.namelist() == [part.stem+".csv"], "unexpected archive member")
            with io.TextIOWrapper(z.open(z.namelist()[0]), encoding="utf-8-sig", newline="") as stream:
                rows = csv.reader(stream)
                h = [x.strip() for x in next(rows, [])]
                require(len(h) >= 30 and
                        [h[0], h[1], h[11]] == ["CompanyName", "CompanyNumber", "CompanyStatus"] and
                        h[26:30] == [f"SICCode.SicText_{i}" for i in range(1, 5)], "unexpected CSV fields")
                for row in rows:
                    if not row:
                        continue
                    n += 1
                    while len(row) < len(h):
                        tail = next(rows, [])
                        require(len(tail) > 1 and not tail[0], f"invalid continuation in {part.name}, line {rows.line_num}")
                        row.extend(tail[1:])
                        joined += 1
                    if len(row) != len(h):
                        raise ValueError(f"column count mismatch in {part.name}, line {rows.line_num}")
                    sectors = [v.strip() for v in row[26:30] if v.strip().split(" ", 1)[0] in CODES]
                    if not sectors:
                        continue
                    status = row[11].strip()
                    counts[status] += 1
                    if status != "Active":
                        continue
                    key = row[1].strip()
                    require(re.fullmatch(r"[A-Z0-9]{8}", key) and key not in candidates and row[0].strip(),
                            "invalid or duplicate company number")
                    selected = sorted({s[:5] for s in sectors})
                    for s in sectors:
                        labels[s[:5]] = s[5:].lstrip(" -")
                    declared = " | ".join(x.strip()[:5] for x in row[26:30] if x.strip())
                    url = "https://find-and-update.company-information.service.gov.uk/company/" + key
                    candidates[key] = (row[0].strip(), " | ".join(selected), declared, url)
        require(n, "empty Companies House part")
        input_files.append(dict(source=CH+part.name, rows=n, joined_lines=joined, sha256=sha(part)))
    require(candidates, "empty Companies House screen")
    return candidates, counts, input_files, labels


def save_csv(path, header, rows):
    def safe(v):
        return "'" + v if v.startswith(("=", "-", "+", "@", "\t", "\r")) else v
    with path.open("w", newline="", encoding="utf-8-sig") as f:
        w = csv.writer(f)
        w.writerow(header)
        for key, values in sorted(rows.items(), key=lambda pair: (pair[1][0].casefold(), pair[0])):
            w.writerow([safe(v) for v in (key, *values)])


def extract(src, day, published):
    xlsx = src / "ofgem.xlsx"
    remit = read_remit(xlsx)
    companies, counts, files, labels = read_ch(src, day)
    sic = Counter(code for row in companies.values() for code in row[1].split(" | "))
    report = {
        "companies_house": {
            "snapshot": day,
            "inputs": files,
            "source_rows": sum(f["rows"] for f in files),
            "selection": "CompanyStatus exactly Active and one or more of four declared SIC fields matches a selected code",
            "matched_status_counts": counts,
            "unique_candidates": len(companies),
            "sic": {k: dict(description=labels.get(k), count=sic[k]) for k in sorted(CODES)},
        },
        "gb_remit": {
            "source": REMIT, "published": published, "sha256": sha(xlsx),
            "registrations": len(remit),
            "uk_resident": sum(v[2] == "United Kingdom" for v in remit.values()),
            "types": Counter(v[1].lower() for v in remit.values()),
        },
    }
    # Preserve the source's exact UK label count above, then minimise local exports.
    for key, (_, kind, _) in list(remit.items()):
        if kind.casefold() == "natural person":
            del remit[key]
            token = hashlib.sha256(("gb-remit:" + key).encode()).hexdigest()
            remit["individual-" + token] = ("", kind, "")
    return companies, remit, report


def build(src, out, day, published, as_of, previous=None, refresh=False):
    require(not out.exists(), "choose a new output directory")
    for stamp in (day, published, as_of):
        require(date.fromisoformat(stamp).isoformat() == stamp and stamp <= as_of,
                "use ISO dates no later than the review date")
    companies, remit, sources = extract(src, day, published)
    if not refresh:
        require(sources == load(HERE / "sources.json"), "source fingerprint or counts changed")
    directory = load(HERE / "../../internal/dashboard/directory.json")
    represented = {r["number"] for r in directory if r["sector"] == "commodity-trading"}
    reviews = load(HERE / "reviews.json")
    ledger = classify(companies, remit, reviews, represented)
    manifest = summary(ledger, sources, as_of, reviews, represented)
    if not refresh:
        require(manifest == load(HERE / "manifest.json"), "review differs from pinned manifest")
    changes = compare(previous, ledger, manifest) if previous else None

    out.mkdir(parents=True)
    header = ["company_number", "company_name", "matching_sic", "all_declared_sic", "company_record"]
    save_csv(out / "companies-house.csv", header, companies)
    save_csv(out / "sic-66120.csv", header,
             {key: row for key, row in companies.items() if "66120" in row[1].split(" | ")})
    save_csv(out / "gb-remit.csv", ["registration_code", "participant", "person_type", "residence"], remit)
    save(out / "sources.json", sources)
    save(out / "ledger.json", ledger)
    if changes is not None:
        save(out / "changes.json", changes)
    save(out / "manifest.json", manifest)
    return manifest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--previous", type=Path)
    parser.add_argument("--day")
    parser.add_argument("--remit-published")
    parser.add_argument("--as-of")
    args = parser.parse_args()
    dates = (args.day, args.remit_published, args.as_of)
    if any(dates) and not all(dates):
        parser.error("for a refresh specify --day, --remit-published and --as-of together")
    try:
        if all(dates):
            result = build(args.input, args.output, *dates, args.previous, refresh=True)
        else:
            pins = load(HERE / "sources.json")
            result = build(args.input, args.output, pins["companies_house"]["snapshot"],
                           pins["gb_remit"]["published"], load(HERE / "manifest.json")["as_of"],
                           args.previous)
    except (OSError, ValueError, KeyError, IndexError, csv.Error, ET.ParseError, BadZipFile) as exc:
        parser.error(f"register unavailable: {exc}")
    print(result["counts"], "source ages (days)", result["age_days"], "stale", result["stale"])


if __name__ == "__main__":
    main()
