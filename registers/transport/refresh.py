"""Offline reconciliation of transport register snapshots. See README for inputs."""
import argparse
from collections import Counter, defaultdict
import csv
from datetime import date, timedelta
import hashlib
import html
import io
import json
from pathlib import Path
import re
from urllib.parse import quote
from zipfile import ZipFile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
ORR = "https://www.orr.gov.uk/rail/access-and-licences/operator-licences-and-exemptions/current-licences/"
DVSA = "https://content.mgmt.dvsacloud.uk/olcs.app.prod.dvsa.aws/data-gov-uk-export/"
AREAS = ("East of England", "London and the South East of England", "North East of England",
         "North West of England", "Scotland", "Wales", "West Midlands", "West of England")
NI = {"NI009039", "NI006724", "NI006725", "NI006673", "NI017638", "NI006929", "NI021091"}
UK_CODES = {"50100", "50200", "52211", "52212", "52213", "52220"}
NI_CODES = {"49100", "49200", "49311", "49319", "49390", "49410"}
STATES = ("included", "pending", "excluded", "unresolved")


def check(ok, message):
    if not ok:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def plain(fragment):
    return " ".join(html.unescape(re.sub(r"<[^>]*>", "", fragment)).split())


def aviation(page, reviewed):
    headings = re.findall(r"<h([34])\b[^>]*>(.*?)</h\1>", page, re.S)
    found = []
    category = None
    for level, raw in headings:
        title = plain(raw)
        if level == "3":
            match = re.search(r"(Type A|Type B|Air transport) licence holders$", title)
            category = match[1] if match else None
        elif category:
            found.append((category, title))
    expected = []
    for m in reviewed:
        label = "Air transport" if m["status"] == "excluded" else m["reason"].split(".")[0]
        expected.append((label, m["name"]))
    check(sorted(found) == sorted(expected) and found, "CAA headings changed, review airlines.json")
    check(len({m["id"] for m in reviewed}) == len(found), "duplicate CAA identifier")
    return {m["id"]: label for m, (label, _) in zip(reviewed, expected)}


def rail(page):
    # Read the link labels, not the filenames or the former/trading names.
    body = page.split("<article")[-1].split("page__related-wrapper")[0]
    pieces = re.split(r"<h2\b[^>]*>(.*?)</h2>", body, flags=re.S)
    result = {}
    for raw, block in zip(pieces[1::2], pieces[2::2]):
        name = plain(raw)
        roles = set()
        for link in re.findall(r"<a\b[^>]*>(.*?)</a>", block, re.S):
            label = plain(link).lower().replace("non passenger", "non-passenger")
            if label.startswith("modification notice") or label == "licence":  # continuation of Liverpool South Parkway station link
                continue
            role = next((word for word in ("non-passenger", "passenger", "freight",
                                           "station", "network", "depot") if word in label), None)
            check(role, f"unknown ORR link for {name}: {label}")
            roles.add(role)
        check(roles and name and name not in result, f"missing roles or duplicate heading: {name}")
        result[name] = sorted(roles)
    check(result, "no ORR headings")
    return result


def road(stream, licences, area):
    rows = csv.reader(stream, strict=True)
    fields = next(rows)
    keep = (1, 3, 4, 13, 15)
    check(len(fields) == 16 and fields[0] == "GeographicRegion" and [fields[i] for i in keep] == [
        "LicenceNumber", "OperatorName", "OperatorType", "LicenceStatus", "CompanyRegNumber"
    ], "DVSA columns changed")
    count = 0
    for row in rows:
        count += 1
        check(len(row) == len(fields), f"bad DVSA record {count}")
        check(row[0] == area, f"wrong region in {area} file")
        licence, name, kind, status, number = (row[i].strip() for i in keep)
        check(re.fullmatch("[OP][A-Z][0-9]+", licence), f"unexpected licence {licence}")
        check(status in {"lsts_valid", "lsts_curtailed", "lsts_suspended"}, "new licence status")
        entity = (kind, status, number.upper(), name)
        check(licences.setdefault(licence, entity) == entity, f"inconsistent licence {licence}")
    check(count, "empty DVSA file")
    return count


def corporate(licences):
    return {lic: (num, name) for lic, (kind, status, num, name) in licences.items()
            if status == "lsts_valid" and kind in ("Limited Company", "Limited Liability Partnership")}


def companies(stream, wanted, records):
    rows = csv.reader(stream)
    header = [x.strip() for x in next(rows)]
    check(header[:2] == ["CompanyName", "CompanyNumber"] and header[11] == "CompanyStatus"
          and header[26:30] == [f"SICCode.SicText_{i}" for i in range(1, 5)], "CH columns changed")
    count = joined = 0
    for row in rows:
        if not row:
            continue
        count += 1
        while len(row) < len(header):
            tail = next(rows, [])
            check(len(tail) > 1 and tail[0] == "", f"bad CH continuation at {rows.line_num}")
            row.extend(tail[1:])
            joined += 1
        check(len(row) == len(header), f"bad CH row at {rows.line_num}")
        number = row[1].strip()
        codes = {s.strip()[:5] for s in row[26:30]}
        selected = codes & UK_CODES
        if number.startswith(("NI", "NC")):
            selected.update(codes & NI_CODES)
        if selected or number in wanted:
            check(number and number not in records, f"duplicate CH number {number}")
            records[number] = (row[0].strip(), row[11].strip(), sorted(selected))
    check(count, "empty Companies House part")
    return count, joined


def normal(name):
    name = re.sub(r"[^A-Z0-9]", "", name.upper().replace("&", "AND"))
    return re.sub(r"(LIMITED|LTD)$", "", name)


def ch(number):
    return "ch-" + number.lower()



def load_sources(folder, ch_dir, day, retrieved):
    sources = []

    def source(path, name, url, as_of=retrieved):
        item = dict(name=name, url=url, as_of=as_of, sha256=sha(path))
        sources.append(item)
        return item

    cohort = json.loads((ROOT / "data/coverage/airlines.json").read_text("utf8"))["cohorts"][0]
    path = folder / "caa.html"
    source(path, "CAA airline licence holders", cohort["source"])
    air = aviation(path.read_text("utf8"), cohort["members"])
    headings = {}
    for group in ("a-e", "f-j", "k-r", "s-z"):
        path = folder / (group + ".html")
        item = source(path, "ORR current licences " + group, ORR + group)
        entries = rail(path.read_text("utf8"))
        check(headings.keys().isdisjoint(entries), "duplicate ORR heading across pages")
        headings.update(entries)
        item["headings"] = len(entries)

    with (HERE / "rail.csv").open(encoding="utf8", newline="") as stream:
        links = list(csv.DictReader(stream))
    rail_ids = {r["heading"]: r["id"] for r in links}
    check(len(set(rail_ids.values())) == len(links) and all(
        re.fullmatch(r"ch-[a-z0-9]{8}|orr-[a-z-]+", key) for key in rail_ids.values()
    ), "review duplicate or invalid ORR links")
    check(len(links) == len(rail_ids) and headings.keys() == rail_ids.keys(),
          f"review ORR headings: {headings.keys() ^ rail_ids.keys()}")
    path = folder / "translink.html"
    source(path, "Translink legal information", "https://www.translink.co.uk/legal-information")
    check(Counter(re.findall(r"NI\d{6}", path.read_text("utf8"))) == Counter(NI),
          "review NI subsidiary numbers")

    licences = {}
    for area in AREAS:
        path = folder / f"OLBSLicenceReport_{area}.csv"
        item = source(path, "DVSA " + area, DVSA + quote(path.name))
        with path.open(encoding="utf-8-sig", newline="") as stream:
            item["rows"] = road(stream, licences, area)

    selected = corporate(licences)
    wanted = NI | {n for n, _ in selected.values()}
    wanted.update(k[3:].upper() for k in [*air, *rail_ids.values()] if k.startswith("ch-"))
    parts = sorted(ch_dir.glob(f"BasicCompanyData-{day}-part*_*.zip"))
    check(parts and {p.name for p in parts} == {
        f"BasicCompanyData-{day}-part{i}_{len(parts)}.zip" for i in range(1, len(parts)+1)
    }, "missing or mixed Companies House parts")
    records = {}
    for path in parts:
        item = source(path, "Companies House " + path.stem,
                      "https://download.companieshouse.gov.uk/" + path.name, day)
        with ZipFile(path) as z:
            check(z.namelist() == [path.stem + ".csv"], f"bad member in {path.name}")
            with io.TextIOWrapper(z.open(z.namelist()[0]), encoding="utf-8-sig", newline="") as stream:
                item["rows"], item["joined_lines"] = companies(stream, wanted, records)
    return sources, air, headings, rail_ids, licences, records


def rail_name(name):
    return normal(name.upper().removeprefix("THE ")).replace("COMPANY", "CO")


def reconcile(air, headings, rail_ids, road_links, records, directory):
    evidence = defaultdict(set)
    eligible = set()
    unknown = set()
    for key, category in air.items():
        evidence[key].add("CAA:" + category)
        if category != "Air transport":
            check(records.get(key[3:].upper(), (None, None))[1] == "Active",
                  "review CAA company " + key)
            eligible.add(key)
    for heading, roles in headings.items():
        key = rail_ids[heading]
        evidence[key].update("ORR:" + role for role in roles)
        if key.startswith("orr-"):
            unknown.add(key)
        else:
            name, status, _ = records[key[3:].upper()]
            check(status == "Active" and rail_name(name) == rail_name(heading),
                  "review rail company " + heading)
            eligible.add(key)
    for licence, (number, name) in road_links.items():
        # Do not attribute a mismatched ID to a real company, even if listed elsewhere.
        record = records.get(number)
        if record and record[1] == "Active" and normal(name) and normal(record[0]) == normal(name):
            key = ch(number)
            eligible.add(key)
        else:
            key = "dvsa-" + licence.lower()
            unknown.add(key)
            reason = "unmatched number" if not record else (
                "status other than Active" if record[1] != "Active" else "name mismatch")
            evidence[key].add("Review:" + reason)
        evidence[key].add("DVSA:" + licence)
    for number, (_, status, codes) in records.items():
        if codes or number in NI:
            key = ch(number)
            evidence[key].add("CH:" + status)
            evidence[key].update("SIC:" + code for code in codes)
            if number in NI:
                evidence[key].add("Translink")
            if codes and status == "Active":
                eligible.add(key)
    check(NI <= records.keys(), "missing Translink company")
    check(unknown.isdisjoint(eligible), "conflicting identity evidence")
    rows = {}
    for key, items in sorted(evidence.items()):
        if key in unknown:
            state = "unresolved"
        elif key not in eligible:
            state = "excluded"
        elif key in directory:
            state = "included"
        else:
            state = "pending"
        rows[key] = [state, sorted(items)]
    return rows


def digest(rows):
    return hashlib.sha256(json.dumps(rows, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def transport_directory():
    data = json.loads((ROOT / "internal/dashboard/directory.json").read_text("utf8"))
    return {ch(d["number"]) for d in data if d["sector"] == "transport"}


def summary(rows, sources, day, licence_count, selected_count):
    counts = Counter(state for state, _ in rows.values())
    directory = transport_directory()
    membership = Counter()
    for state, tags in rows.values():
        membership.update({tag[:6] if tag.startswith("DVSA:") else tag for tag in tags})
    return dict(
        schema_version=1, sector="transport", as_of=day,
        scope="Union of CAA headings, ORR GB licence headings, valid GB corporate road licences, "
              "Translink subsidiaries and selected UK and NI company activity codes.",
        limitations="No sector denominator. Activity codes are self-reported. NI coverage differs "
                    "from GB. Unresolved licences or headings may overlap companies. Included "
                    "means a matching directory entry only, with no assessment implied.",
        counts={"candidates": len(rows), **{k: counts[k] for k in STATES}},
        included_ids=sorted(k for k, (state, _) in rows.items() if state == "included"),
        outside_frame_directory_ids=sorted(directory - rows.keys()),
        dvsa_licences=licence_count, dvsa_selected=selected_count,
        memberships=dict(sorted(membership.items())), candidates_sha256=digest(rows),
        sources=sources)


def compare(before, after):
    return {key: [before.get(key), after.get(key)] for key in sorted(before.keys() | after.keys())
            if before.get(key) != after.get(key)}


def recent(as_of, today):
    age = today - date.fromisoformat(as_of)
    check(timedelta(0) <= age <= timedelta(days=45), f"stale or future input: {as_of}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="downloaded HTML and DVSA files")
    parser.add_argument("companies_house", type=Path, help="monthly ZIP directory")
    parser.add_argument("output", type=Path, help="new local output directory")
    parser.add_argument("--snapshot", required=True, type=date.fromisoformat)
    parser.add_argument("--retrieved", required=True, type=date.fromisoformat)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--verify", action="store_true")
    mode.add_argument("--baseline", action="store_true", help="new unreviewed baseline, no comparison")
    mode.add_argument("--previous", type=Path, help="previous local output directory")
    args = parser.parse_args()
    day = args.retrieved.isoformat()
    recent(args.snapshot.isoformat(), args.retrieved)
    if not args.verify:
        recent(day, date.today())
    sources, air, headings, rail_ids, licences, records = load_sources(
        args.folder, args.companies_house, args.snapshot.isoformat(), day)
    selected = corporate(licences)
    directory = transport_directory()
    rows = reconcile(air, headings, rail_ids, selected, records, directory)
    report = summary(rows, sources, day, len(licences), len(selected))
    files = {"manifest.json": report, "candidates.json": rows}
    if args.verify:
        check(report == json.loads((HERE / "manifest.json").read_text("utf8")),
              "snapshot differs from reviewed manifest")
    elif args.previous:
        prior = json.loads((args.previous / "manifest.json").read_text("utf8"))
        before = json.loads((args.previous / "candidates.json").read_text("utf8"))
        check(digest(before) == prior["candidates_sha256"], "previous candidates changed")
        check(day > prior["as_of"], "comparison must move forward")
        prior_hashes = {item["sha256"] for item in prior["sources"]}
        for item in sources:
            if item["sha256"] in prior_hashes:
                print("Unchanged source, check freshness:", item["name"])
        files["changes.json"] = compare(before, rows)
        print(len(files["changes.json"]), "changed candidates")
    else:
        print("Unreviewed baseline. Previous membership comparison unavailable.")
    args.output.mkdir(parents=True, exist_ok=False)
    for filename, data in files.items():
        (args.output / filename).write_text(json.dumps(data, indent=2) + "\n", encoding="utf8")
    print(report["counts"])


if __name__ == "__main__":
    main()
