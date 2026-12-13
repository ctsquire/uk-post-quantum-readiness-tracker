"""Offline reconciliation of full MHRA exports and Companies House monthly files."""
import argparse
import csv
import hashlib
import io
import json
import re
import xml.etree.ElementTree as ET
import zipfile
from collections import Counter, defaultdict
from datetime import date, datetime
from pathlib import Path

HERE = Path(__file__).resolve().parent
CODES = {"21100", "21200"}
MANUFACTURING = {"MIA", "MIA(IMP)", "ManA", "MANSA", "MS"}
WDA = "WDA(H)"
CH = "https://download.companieshouse.gov.uk/"
GMDP = "https://cms.mhra.gov.uk/mhra/"
GOV = "https://www.gov.uk/government/publications/human-and-veterinary-medicines-register-of-licensed-"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def fingerprint(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def normal(name):
    return re.sub(r"\bLTD\.?$", "LIMITED", " ".join(name.upper().split()))


def companies(folder, snapshot, names, pilots, sources):
    parts = sorted(folder.glob(f"BasicCompanyData-{snapshot}-part*_*.zip"))
    expected = {f"BasicCompanyData-{snapshot}-part{i+1}_{len(parts)}.zip" for i in range(len(parts))}
    require(parts and {p.name for p in parts} == expected, "missing Companies House part")
    selected = {}
    statuses = Counter()
    for part in parts:
        count = joined = 0
        with zipfile.ZipFile(part) as archive:
            require(archive.namelist() == [part.stem + ".csv"], "unexpected archive contents")
            with archive.open(archive.namelist()[0]) as stream:
                reader = csv.reader(io.TextIOWrapper(stream, encoding="utf-8-sig", newline=""))
                header = [v.strip() for v in next(reader)]
                require(header[:2] == ["CompanyName", "CompanyNumber"] and
                        header[11] == "CompanyStatus" and
                        header[26:30] == [f"SICCode.SicText_{i}" for i in range(1, 5)],
                        "Companies House schema changed")
                for row in reader:
                    if not row:
                        continue
                    count += 1
                    while len(row) < len(header):
                        tail = next(reader, None)
                        require(tail and len(tail) > 1 and not tail[0], "bad continuation")
                        row.extend(tail[1:])
                        joined += 1
                    require(len(row) == len(header), "bad Companies House record")
                    name, number, status = normal(row[0]), row[1].strip(), row[11].strip()
                    codes = {v.strip().split(" ", 1)[0] for v in row[26:30]} & CODES
                    if codes:
                        statuses[status] += 1
                    if name in names or number in pilots or (codes and status == "Active"):
                        require(name and re.fullmatch("[A-Z0-9]{8}", number) and number not in selected,
                                "invalid or repeated Companies House identity")
                        selected[number] = (name, status, sorted(codes))
        require(count, "empty Companies House part")
        sources.append(dict(name="Companies House basic data " + part.stem, url=CH + part.name,
                            date=snapshot, sha256=fingerprint(part), rows=count, joined_lines=joined))
    return selected, statuses


def export(path):
    """Read the fixed MHRA shared-string worksheet, checking the embedded result total."""
    with zipfile.ZipFile(path) as book:
        strings = ["".join(c.itertext()) for c in ET.fromstring(book.read("xl/sharedStrings.xml"))]
        sheet = ET.fromstring(book.read("xl/worksheets/sheet1.xml"))
        rows = [[strings[int(c.findtext("{*}v"))] if c.get("t") == "s" else "".join(c.itertext())
                 for c in row] for row in sheet.findall(".//{*}row")]
    header = ["Authorisation Number", "Authorisation Holder", "Site Details"]
    if path.stem == "mia":
        header.append("Legal Basis")
    require(rows[4] == header + ["Authorisation Date"], "MHRA export schema changed")
    total = re.fullmatch(r"Total Records: (\d+),\s+(\w+ \w+ \d+ [\d:]+ GMT \d{4})", rows[3][0])
    records = [row for row in rows[5:] if any(row)]
    require(total and records and len(records) == int(total[1]), "incomplete MHRA export")
    stamp = datetime.strptime(total[2], "%a %b %d %H:%M:%S GMT %Y").date()
    return stamp.isoformat(), records


def licences(folder, meta, sources):
    observations = []
    for kind in ("mia", "wda"):
        path = folder / (kind + ".xlsx")
        stamp, rows = export(path)
        mentions = 0
        for row in rows:
            ref, holder, sites = row[:3]
            category, number = ref.removeprefix("UK ").rsplit(" ", 1)
            if ref == "UK No Data Found":
                category, number = "unknown", ""
            expected = {"MIA": "Human", "MIA(IMP)": "Investigational", "ManA": "Veterinary"}
            if kind == "mia":
                require(len(row) == 5 and (category == "unknown" or
                        (category in expected and row[3] == expected[category])), "unexpected MIA")
            else:
                require(len(row) == 4 and category == WDA, "unexpected WDA")
            require(category == "unknown" or number.isdigit(), "bad licence number")
            holder = holder.strip().removeprefix("●").strip()
            require(holder and sites.count("●"), "missing holder or site")
            mentions += sites.count("●")
            observations.append((number, category, normal(holder), kind, "", "", sites, row[-1]))
        sources.append(dict(name="MHRA-GMDP " + kind.upper(), url=GMDP + kind + "?_format=xlsx",
                            date=stamp, sha256=fingerprint(path), rows=len(rows), site_mentions=mentions))

    for kind, category in [("wda", WDA), ("mansa", "MANSA"), ("ms", "MS")]:
        path = folder / (kind + ".csv")
        if kind == "ms" and meta["ms"] is None:
            require(not path.exists(), "unaccounted MS file")
            continue
        spec = meta[kind]
        require(spec["url"].startswith("https://assets.publishing.service.gov.uk/media/"),
                "expected GOV.UK asset")
        records = blanks = 0
        pairs, sites, third = set(), set(), Counter()
        with path.open(encoding="utf-8-sig", newline="") as stream:
            reader = csv.reader(stream)
            header = next(reader)
            require(header[:6] == ["LICENCE_NUMBER", "ORGANIZATION_NAME", "COMPANY_ADDRESS",
                                   "SITE_ID", "SITE_NAME", "SITE_ADDRESS"] and
                    (kind != "wda" or header[6] == "Third Party Site"), "site schema changed")
            for row in reader:
                if not any(row):
                    blanks += 1
                    continue
                require(len(row) == len(header), "bad site row")
                cat, number = row[0].split()
                site = row[3]
                require(cat == category and number.isdigit() and site.isdigit() and normal(row[1]),
                        "bad site identity")
                flag = row[6] if kind == "wda" else ""
                if kind == "wda":
                    third[flag or "blank"] += 1
                records += 1
                pairs.add((number, site))
                sites.add(site)
                observations.append((number, category, normal(row[1]), kind + "-sites", site,
                                     flag, "", ""))
        require(records, "empty site list")
        page = "wholesale-distribution" if kind == "wda" else "manufacturing"
        sources.append(dict(name="MHRA " + category + " sites", url=spec["url"],
                            publication=GOV + page + "-sites", date=spec["date"],
                            sha256=fingerprint(path), rows=records, blank_rows=blanks,
                            site_ids=len(sites), licence_site_pairs=len(pairs), third_party=third))
    return observations


def reconcile(observations, companies, pilots):
    holders = defaultdict(list)
    by_name = defaultdict(set)
    company_names = defaultdict(set)
    for number, (name, status, codes) in companies.items():
        company_names[name].add(number)
    for row in observations:
        number, _, name = row[:3]
        key = "mhra-" + number
        if not number:
            key = "missing-" + hashlib.sha256(name.encode()).hexdigest()[:16]
        holders[key].append(row)
        by_name[name].add(key)

    results = {}
    links = {}
    for key, rows in sorted(holders.items()):
        names = {row[2] for row in rows}
        categories = {row[1] for row in rows}
        feeds = {row[3] for row in rows}
        possible = set().union(*(company_names[n] for n in names))
        problem = ""
        company = ""
        if key.startswith("missing-"):
            problem = "no-number"
        elif len(names) != 1:
            problem = "conflict"
        elif len(by_name[rows[0][2]]) > 1:
            problem = "shared-name"
        elif len(possible) > 1:
            problem = "ambiguous"
        elif possible:
            match = next(iter(possible))
            if companies[match][1] == "Active":
                company = match
            else:
                problem = "status"

        codes = companies[company][2] if company else []
        candidate = "ch-" + company if company else key
        require(candidate not in results, "repeated candidate")
        if problem:
            decision = "unresolved"
        elif categories & MANUFACTURING or codes:
            decision = "included" if company in pilots else "pending"
        else:
            decision = "excluded"
        links[key] = candidate
        results[candidate] = [decision, key.removeprefix("mhra-") if key.startswith("mhra-") else "",
                              "+".join(sorted(categories)), "+".join(sorted(feeds)),
                              "+".join(codes), problem]
    for number, (_, status, codes) in companies.items():
        if status == "Active" and codes:
            decision = "included" if number in pilots else "pending"
            results.setdefault("ch-" + number, [decision, "", "", "", "+".join(codes), ""])
    return results, links


def write_csv(path, header, rows):
    with path.open("w", encoding="utf-8", newline="") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(header)
        writer.writerows(rows)


def compare(before, after):
    for key in sorted(before.keys() | after.keys()):
        if before.get(key) != after.get(key):
            yield [key, json.dumps(before.get(key)), json.dumps(after.get(key))]


def freshness(sources, today):
    stale = []
    for source in sources:
        age = (today - date.fromisoformat(source["date"])).days
        require(age >= 0, "source after as_of")
        if age > 45:
            stale.append(source["name"])
    return stale


def read_baseline(previous, header):
    manifest = json.loads((previous / "manifest.json").read_bytes())
    baseline = {}
    with (previous / "review.csv").open(encoding="utf8", newline="") as stream:
        reader = csv.reader(stream)
        require(next(reader) == header, "comparison schema changed")
        for key, *values in reader:
            require(key not in baseline and len(values) == len(header) - 1, "bad baseline")
            baseline[key] = values
    counts = manifest["counts"]
    require(baseline and len(baseline) == counts["candidates"] and
            Counter(r[0] for r in baseline.values()) ==
            Counter({k: v for k, v in counts.items() if k != "candidates"}),
            "incomplete comparison baseline")
    return baseline


def compare_extract(previous, out, filename):
    def rows(path):
        with path.open(encoding="utf8", newline="") as stream:
            reader = csv.reader(stream)
            return next(reader), Counter(map(tuple, reader))

    if not (previous / filename).exists():
        print("No prior local extract for comparison:", filename)
        return
    header, before = rows(previous / filename)
    current, after = rows(out / filename)
    require(header == current, "extract schema changed")
    write_csv(out / ("changes-" + filename), [*header, "before", "after"],
              ([*key, before[key], after[key]] for key in sorted(before.keys() | after.keys())
               if before[key] != after[key]))


def build(folder, ch, meta, out, previous, check_date):
    as_of = date.fromisoformat(meta["as_of"])
    require(as_of <= check_date, "future snapshot")
    gap = meta.get("ms_gap", "")
    require(bool(gap) == (meta["ms"] is None), "document MS availability")
    directory = json.loads((HERE.parents[1] / "internal/dashboard/directory.json").read_bytes())
    pilots = {x["number"]: normal(x["name"]) for x in directory if x["sector"] == "pharmaceuticals"}
    sources = []
    obs = licences(folder, meta, sources)
    selected, statuses = companies(ch, meta["companies_house"], {row[2] for row in obs},
                                   pilots, sources)
    require(all(n in selected and selected[n][0] == name for n, name in pilots.items()),
            "review directory identity change")
    results, links = reconcile(obs, selected, pilots)
    decisions = Counter(row[0] for row in results.values())
    counts = {key: decisions[key] for key in ("included", "pending", "excluded", "unresolved")}
    require(sum(counts.values()) == len(results), "unclassified candidates")
    counts["candidates"] = len(results)
    feeds = {feed: {r[0] for r in obs if r[3] == feed and r[0]} for feed in {o[3] for o in obs}}
    wholesale = feeds["wda"] | feeds["wda-sites"]
    manufacturing = {r[0] for r in obs if r[1] in MANUFACTURING}
    stale = freshness(sources, as_of)
    manifest = dict(
        schema_version=1, sector="pharmaceuticals", as_of=meta["as_of"],
        scope="UK MHRA manufacturing/import and wholesale holder references plus active "
              "Companies House SIC 21100/21200 companies. Included means manufacturing evidence "
              "and a same-company Pharmaceuticals website directory entry.",
        limitations="Screening records, not a sector denominator. Name links are provisional. "
                    "Development-only organisations can be missed. Licences may cover import only. "
                    "No inference about website observations or readiness." + (" " + gap if gap else ""),
        sources=sources, counts=counts, stale_sources=stale,
        sic_statuses=statuses,
        directory={n: results.get("ch-" + n, ["outside"])[0] for n in sorted(pilots)},
        reconciliation=dict(
            mhra_buckets=len(links), numbered_manufacturing=len(manufacturing),
            numbered_wholesale=len(wholesale), both=len(manufacturing & wholesale),
            wholesale_export_only=len(wholesale - feeds["wda-sites"]),
            wholesale_sites_only=len(wholesale - feeds["wda"]),
            category_rows=Counter(r[1] for r in obs if r[3] in ("mia", "wda")),
            category_numbers={cat: len({r[0] for r in obs if r[1] == cat})
                              for cat in {r[1] for r in obs if r[0]}},
            active_name_links=sum(k.startswith("ch-") for k in links.values()),
            sic_overlap=sum(bool(results[k][4]) for k in links.values()),
            exceptions=Counter(r[-1] for r in results.values() if r[-1])))
    header = ["id", "decision", "mhra_number", "categories", "feeds", "sic", "exception"]
    baseline = read_baseline(previous, header)
    out.mkdir(parents=True, exist_ok=False)
    write_csv(out / "review.csv", header, ([k, *v] for k, v in sorted(results.items())))
    write_csv(out / "changes.csv", ["id", "before", "after"], compare(baseline, results))
    # Keep site IDs as strings. The export has site mentions but no site identifiers.
    write_csv(out / "sites.csv", ["category", "mhra_number", "site_id", "third_party"],
              sorted((r[1], r[0], r[4], r[5]) for r in obs if r[4]))
    write_csv(out / "authorisations.csv", ["category", "mhra_number", "date", "site_mentions"],
              sorted((r[1], r[0], r[-1], r[6].count("●")) for r in obs if not r[4]))
    for filename in ("sites.csv", "authorisations.csv"):
        compare_extract(previous, out, filename)
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n",
                                       encoding="utf8", newline="\n")
    print(counts)
    if gap:
        print(gap)
    expired = freshness(sources, check_date)
    if expired:
        raise SystemExit("Stale inputs: " + ", ".join(expired))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mhra", type=Path)
    parser.add_argument("companies_house", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--inputs", type=Path, default=HERE / "inputs.json")
    parser.add_argument("--previous", type=Path, default=HERE)
    parser.add_argument("--check-date", type=date.fromisoformat, default=date.today())
    args = parser.parse_args()
    build(args.mhra, args.companies_house, json.loads(args.inputs.read_bytes()),
          args.output, args.previous, args.check_date)
