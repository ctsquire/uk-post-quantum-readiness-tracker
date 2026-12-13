"""Reconcile public firm lists and Companies House, without collecting endpoints."""
import argparse
import csv
import hashlib
import io
import json
import re
from collections import Counter, defaultdict
from datetime import date, datetime
from html import unescape
from pathlib import Path
from xml.etree import ElementTree as ET
from zipfile import ZipFile

SECTOR = "professional-services"
CH = "https://download.companieshouse.gov.uk/"
FRC = "https://www.frc.org.uk/library/supervision/audit-firm-supervision/pie-auditor-register-firms-list/"
BSB = "https://www.barstandardsboard.org.uk/for-the-public/search-a-barristers-record/the-entities-register.html"
SLAB = "https://www.slab.org.uk/app/uploads/"
TITLES = {"civil": "Civil", "criminal": "Criminal", "children": "Children's"}
CODES = {
    "legal": {"69101", "69102", "69109"},
    "accountancy": {"69201", "69202", "69203"},
    "consulting": {"70221", "70229"},
}
SCREEN = set.union(*CODES.values())
# Reviewed pairs only. Never transfer representation via names or groups.
REVIEWED = {
    "OC303675": ("C009201919", "DELOITTE LLP"),
    "OC303525": ("C001004062", "PRICEWATERHOUSECOOPERS LLP"),
}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def normal(name):
    return " ".join(name.upper().split())


def frc(path):
    html = path.read_text(encoding="utf-8")
    tables = re.findall(r"<table\b.*?</table>", html, re.S)
    require(len(tables) == 1 and "PIE Auditor Register Firms List" in tables[0],
            "unexpected FRC table")
    firms = {}
    for row in re.findall(r"<tr\b.*?</tr>", tables[0], re.S):
        if "<th " in row:
            continue
        cells = [unescape(re.sub("<[^>]+>", "", v)).strip()
                 for v in re.findall(r"<td\b[^>]*>(.*?)</td>", row, re.S)]
        name, number, _, status = cells
        require(re.fullmatch(r"[A-Z0-9]+", number) and number not in firms
                and name and status.startswith("Registered"), "check FRC firm or status")
        firms[number] = normal(name)
    total = re.search(r"Firms:\s*(\d+)", html)
    require(total and firms and len(firms) == int(total[1]), "FRC total mismatch")
    return firms


def bsb(path):
    with ZipFile(path) as book:
        tabs = ET.fromstring(book.read("xl/workbook.xml")).findall(".//{*}sheet")
        require([s.get("name").strip() for s in tabs] == [
            "BSB Authorised Bodies Register", "BSB Licensed Bodies Register",
            "Previously Authorised Bodies"], "check BSB tabs")
        strings = ["".join(e.itertext()).strip()
                   for e in ET.fromstring(book.read("xl/sharedStrings.xml"))]
        rels = ET.fromstring(book.read("xl/_rels/workbook.xml.rels"))
        targets = {r.get("Id"): r.get("Target") for r in rels}
        for i, kind in enumerate(("authorised", "licensed", "previous"), 1):
            rid = tabs[i - 1].get("{http://schemas.openxmlformats.org/officeDocument/"
                                  "2006/relationships}id")
            require(targets[rid] == f"worksheets/sheet{i}.xml", "check BSB sheet mapping")
            firms = []
            header = "BSB Licensed Body" if i == 2 else "BSB Authorised Body"
            with book.open(f"xl/worksheets/sheet{i}.xml") as stream:
                for _, row in ET.iterparse(stream):
                    if not row.tag.endswith("}row") or int(row.get("r")) < 3:
                        continue
                    cells = {c.get("r"): c for c in row if c.findtext("{*}v")}
                    if cells:
                        cell = cells["A" + row.get("r")]
                        require(cell.get("t") == "s", "check BSB name column")
                        name = strings[int(cell.findtext("{*}v"))]
                        require(name, "empty BSB name")
                        firms.append(name)
                    row.clear()
            require(len(firms) > 1 and firms.pop(0) == header, "check BSB headers")
            yield kind, [normal(name) for name in firms]


def slab(path, title):
    from pypdf import PdfReader

    firms = []
    for index, page in enumerate(PdfReader(path).pages):
        first, second = [], []

        def capture(text, cm, tm, *_):
            # Check one firm per control column row without retaining any address.
            x = tm[4] * cm[0] + cm[4]
            if text.strip() and 51 < x < 54:
                first.append(text.strip())
            if text.strip() and abs(x - {'Civil': 285, 'Criminal': 594, "Children's": 574}[title]) < 1:
                second.append(True)

        page.extract_text(visitor_text=capture)
        if not index:
            stamp = first.pop(0)
            require(stamp.startswith(title + " register at "), "check Scottish register")
            effective = datetime.strptime(stamp.split(" at ")[1], "%d %B %Y").date()
            require(first.pop(0) == "Firm Name", "check Scottish columns")
            second.pop(0)
        require(first and len(first) == len(second), f"check {title} page {index + 1}")
        firms.extend(map(normal, first))
    require(firms, "empty Scottish register")
    return effective, firms


def practices(src, retrieved):
    sources, names = [], defaultdict(list)
    audit = frc(src / "frc.html")
    sources.append(dict(name="Financial Reporting Council – PIE auditor firms", url=FRC,
                        retrieved=str(retrieved), sha256=sha(src / "frc.html"), rows=len(audit)))
    for number, name in audit.items():
        names[name].append("frc-" + number)

    path = src / "bsb.xlsx"
    tabs = dict(bsb(path))
    sources.append(dict(name="Bar Standards Board – entities", url=BSB,
                        retrieved=str(retrieved), sha256=sha(path),
                        rows={k: len(v) for k, v in tabs.items()}))
    lists = {"bsb-" + k: v for k, v in tabs.items() if k != "previous"}
    for key, title in TITLES.items():
        path = src / (key + ".pdf")
        day, firms = slab(path, title)
        require(day <= retrieved, "future register")
        lists["slab-" + key] = firms
        url = SLAB + title.replace("'", "") + "-Legal-Assistance-Register.pdf"
        sources.append(dict(name="Scottish Legal Aid Board – " + title, url=url,
                            retrieved=str(retrieved), effective=str(day), rows=len(firms),
                            sha256=sha(path)))
    for key, firms in lists.items():
        for name in firms:
            names[name].append(key + "-" + hashlib.sha256(name.encode()).hexdigest())
    return sources, names


def companies(src, day, names):
    parts = sorted(src.glob(f"BasicCompanyData-{day}-part*_*.zip"))
    require(parts, "missing Companies House snapshot")
    size = int(parts[0].stem.split("_")[-1])
    require({p.name for p in parts} == {
        f"BasicCompanyData-{day}-part{i}_{size}.zip" for i in range(1, size + 1)
    }, "missing or mixed Companies House parts")
    selected, inputs = {}, []
    for part in parts:
        count = joined = 0
        with ZipFile(part) as z:
            require(z.namelist() == [part.stem + ".csv"], "unexpected ZIP contents")
            with io.TextIOWrapper(z.open(z.namelist()[0]), encoding="utf-8-sig",
                                  newline="") as stream:
                rows = csv.reader(stream)
                h = [v.strip() for v in next(rows)]
                require(h[:2] == ["CompanyName", "CompanyNumber"]
                        and h[10:12] == ["CompanyCategory", "CompanyStatus"]
                        and h[26:30] == [f"SICCode.SicText_{i}" for i in range(1, 5)],
                        "check company fields")
                for row in rows:
                    if not row:
                        continue
                    count += 1
                    while len(row) < len(h):
                        tail = next(rows, [])
                        require(len(tail) > 1 and not tail[0], "invalid continuation")
                        row.extend(tail[1:])
                        joined += 1
                    require(len(row) == len(h), "wrong company column count")
                    name = normal(row[0])
                    number = row[1].strip()
                    codes = SCREEN.intersection(v.strip().split(" ", 1)[0] for v in row[26:30])
                    if codes or name in names or number in REVIEWED:
                        require(name and number and number not in selected and row[11].strip(),
                                "missing data or duplicate company number")
                        selected[number] = (name, row[10].strip(), row[11].strip(), sorted(codes))
        require(count, "empty company part")
        inputs.append(dict(url=CH + part.name, sha256=sha(part), rows=count, joined_lines=joined))
    return inputs, selected


def reconcile(selected, names):
    links = defaultdict(set)
    for number, (name, *_) in selected.items():
        for key in names.get(name, []):
            links[key].add(number)
    reviewed = {}
    for number, (audit_id, expected) in REVIEWED.items():
        key = "frc-" + audit_id
        require(links.get(key) == {number} and selected[number][0] == expected
                and selected[number][2] == "Active", f"review pilot {number}")
        reviewed[key] = number

    ledger, summary = {}, defaultdict(Counter)
    for memberships in names.values():
        for key, rows in Counter(memberships).items():
            source = key.rsplit("-", 1)[0]
            hits = sorted(links[key])
            state = "confirmed" if key in reviewed else (
                "unmatched" if not hits else "lead" if len(hits) == 1 else "ambiguous")
            summary[source][state] += 1
            summary[source]["repeat_rows"] += rows - 1
            ledger[key] = (str(rows), state, " ".join(hits))
    return ledger, summary


def classify(selected, names):
    counts = Counter(dict.fromkeys(["included", "pending", "excluded", "unresolved"], 0))
    by_cohort = {k: Counter() for k in CODES}
    by_code, statuses, combinations = Counter(), Counter(), Counter()
    candidates = {}
    for number, (name, form, status, codes) in selected.items():
        cohorts = {k for k, choices in CODES.items() if choices.intersection(codes)}
        if number in REVIEWED:
            cohorts.add("accountancy")
            state = "included"
        elif status != "Active":
            state = "excluded"
        elif not codes:
            state = "unresolved"
        else:
            state = "pending"
        for cohort in cohorts:
            by_cohort[cohort][state] += 1
        counts[state] += 1
        statuses[status] += 1
        by_code.update(codes)
        label = " ".join(sorted(cohorts))
        combinations[label or "name only"] += 1
        candidates["ch-" + number] = (state, label, " ".join(codes), status, form,
                                       " ".join(sorted(set(names.get(name, [])))))
    return candidates, dict(counts=dict(candidates=len(candidates), **counts),
                            cohorts=by_cohort, intersections=combinations,
                            sic=by_code, statuses=statuses)


def save(path, header, records):
    with path.open("w", newline="", encoding="utf-8") as stream:
        writer = csv.writer(stream, lineterminator="\n")
        writer.writerow(header.split())
        for key in sorted(records):
            writer.writerow((key, *records[key]))
    return sha(path)


def report(src, registers, day, retrieved, out):
    require(day <= retrieved <= date.today(), "check snapshot and retrieval dates")
    sources, names = practices(registers, retrieved)
    inputs, selected = companies(src, day, names)
    sources.insert(0, dict(name="Companies House – Basic Company Data", url=CH + "en_output.html",
                           effective=str(day), rows=sum(p["rows"] for p in inputs), parts=inputs))
    ledger, summary = reconcile(selected, names)
    candidates, stats = classify(selected, names)
    out.mkdir(parents=True, exist_ok=False)
    hashes = {
        "companies.csv": save(out / "companies.csv",
                              "id decision cohorts sic status form practice_keys", candidates),
        "practices.csv": save(out / "practices.csv", "key rows link company_numbers", ledger),
    }
    warnings = []
    for source in sources:
        effective = source.get("effective")
        if effective and (retrieved - date.fromisoformat(effective)).days > 45:
            warnings.append("Over 45 days old – " + source["name"])
    data = dict(
        schema_version=1, sector=SECTOR, as_of=str(retrieved),
        scope="Distinct Companies House numbers with selected legal, accountancy or management "
              "consultancy codes or exact practice-name leads, plus reviewed UK audit LLPs.",
        limitations="No UK denominator. Names can collide or change. Codes do not establish "
                    "practice or authorisation. Unincorporated practices and individuals are "
                    "outside the company count. Legal registers cover only selected schemes.",
        sources=sources, **stats, practice_links=summary,
        distinct_practice_labels=len(names), extracts_sha256=hashes, warnings=warnings,
        included_links={"ch-" + num: "frc-" + pair[0] for num, pair in REVIEWED.items()},
    )
    (out / "manifest.json").write_text(json.dumps(data, indent=2, ensure_ascii=False,
                                                  sort_keys=True) + "\n", encoding="utf-8", newline="\n")
    return data


def read_manifest(folder):
    data = json.loads((folder / "manifest.json").read_text(encoding="utf-8"))
    require(data["sector"] == SECTOR and data["schema_version"] == 1, "wrong manifest")
    return data


def records(folder, data, filename):
    path = folder / filename
    require(sha(path) == data["extracts_sha256"][filename], f"changed extract {path}")
    with path.open(encoding="utf-8", newline="") as f:
        reader = csv.reader(f)
        next(reader)
        return {row[0]: row[1:] for row in reader}


def compare(previous, current):
    old, new = map(read_manifest, (previous, current))
    before, after = (date.fromisoformat(m["as_of"]) for m in (old, new))
    require(before < after, "expected a later retrieval")
    warnings = list(new["warnings"])
    if (after - before).days > 45:
        warnings.append("Gap over 45 days between refreshes")
    prior = {s["name"]: s for s in old["sources"]}
    require(prior.keys() == {s["name"] for s in new["sources"]}, "changed source set")
    for source in new["sources"]:
        name = source["name"]
        if "effective" in source:
            if source["effective"] <= prior[name]["effective"]:
                warnings.append("Snapshot did not advance – " + name)
        elif source["sha256"] == prior[name]["sha256"]:
            warnings.append("Unchanged file, confirm retrieval – " + name)
    result = dict(previous=str(before), current=str(after), warnings=warnings)
    for filename in ("companies.csv", "practices.csv"):
        left = records(previous, old, filename)
        right = records(current, new, filename)
        changes = Counter(added=0, removed=0, changed=0, unchanged=0)
        with (current / ("changes-" + filename)).open("w", encoding="utf-8", newline="") as f:
            writer = csv.writer(f, lineterminator="\n")
            writer.writerow(("key", "change", "before", "after"))
            for key in sorted(left.keys() | right.keys()):
                a, b = left.get(key), right.get(key)
                change = ("added" if a is None else "removed" if b is None else
                          "changed" if a != b else "unchanged")
                changes[change] += 1
                if change != "unchanged":
                    writer.writerow((key, change, json.dumps(a), json.dumps(b)))
        result[filename] = changes
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    build = commands.add_parser("build")
    build.add_argument("companies", type=Path)
    build.add_argument("registers", type=Path)
    build.add_argument("output", type=Path)
    build.add_argument("--day", required=True, type=date.fromisoformat)
    build.add_argument("--retrieved", required=True, type=date.fromisoformat)
    diff = commands.add_parser("compare")
    diff.add_argument("previous", type=Path)
    diff.add_argument("current", type=Path)
    args = parser.parse_args()
    if args.command == "build":
        data = report(args.companies, args.registers, args.day, args.retrieved, args.output)
        print(json.dumps(dict(counts=data["counts"], warnings=data["warnings"]), indent=2))
    else:
        print(json.dumps(compare(args.previous, args.current), indent=2))


if __name__ == "__main__":
    main()
