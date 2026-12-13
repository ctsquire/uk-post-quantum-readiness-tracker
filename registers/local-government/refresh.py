"""Compare public council registers with both reviewed snapshots. Run from repo root."""

import argparse
from collections import Counter
import csv
from datetime import date
from difflib import unified_diff
import hashlib
from html import unescape
import io
import json
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1]))
from scripts import review_councils as review

ONS = "https://services1.arcgis.com/ESMARspQHYMw9BZ9/arcgis/rest/services/"
QUERY = "/FeatureServer/0/query?where=1%3D1&outFields="
GUIDANCE = "https://www.gov.uk/guidance/local-government-"
FINDER = "https://www.gov.uk/find-local-council/"
SOURCES = {
    "england.txt": ("Planning Data, England", review.SOURCES["England"]),
    "scotland.txt": ("Scottish Government, mygov.scot", review.SOURCES["Scotland"]),
    "wales.txt": ("Welsh Government, council tax contacts", review.SOURCES["Wales"]),
    "ni.txt": ("nidirect, Northern Ireland", review.SOURCES["Northern Ireland"]),
    "gss.txt": ("ONS, UK districts April 2025 v2",
                ONS + "LAD_APR_2025_UK_NC_v2" + QUERY + "LAD25CD%2CLAD25NM&returnGeometry=false&f=json"),
    "lad.txt": ("ONS, UK districts December 2026",
                ONS + "LAD_DEC_2026_UK_NC" + QUERY + "*&returnGeometry=false&f=json"),
    "lookup.txt": ("ONS, district to county and unitary lookup December 2026 (England and Wales rows)",
                   ONS + "LAD26_CTYUA26_EW_LU" + QUERY + "*&returnGeometry=false&f=json"),
    "structure.html": ("MHCLG, structure and elections", GUIDANCE + "structure-and-elections"),
    "changes.html": ("MHCLG, reorganisation announcements",
                     GUIDANCE + "reorganisation-list-of-programme-announcements"),
}
DIRECTORY = Path("internal/dashboard/directory.json")
FIELDS = ("id", "nation", "name", "status", "reason", "type", "start", "end", "planning_area",
          "ons_code", "ons_name", "county_code", "finder_slug", "finder_scheme", "planning_host_match")


def finder_pages():
    rows = re.findall(r"entity/(\d+)\) \| \[([^]]+)\]\(https://www.gov.uk/find-local-council/([a-z-]+)\)",
                      Path("docs/councils.md").read_text(encoding="utf-8"))
    pages = {int(key): (host, slug) for key, host, slug in rows}
    if (len(rows) != 36 or len(pages) != 36 or len({slug for _, slug in pages.values()}) != 36
            or len({host for host, _ in pages.values()}) != 36):
        raise ValueError("Review the 36 GOV.UK finder references")
    return pages


def fetch(folder, pages):
    folder.mkdir(parents=True)
    urls = {path: url for path, (_, url) in SOURCES.items()}
    urls.update({f"{key}.html": FINDER + slug for key, (_, slug) in pages.items()})
    for filename, url in urls.items():
        # Disable user curl configuration and never follow a redirect or council link.
        result = subprocess.run(["curl", "-q", "-fsS", "--max-time", "60", "-w", "%{http_code}",
                                 "-o", str(folder / filename), url], capture_output=True)
        if result.returncode or result.stdout != b"200":
            raise ValueError(f"{filename} unavailable at {url} (HTTP {result.stdout.decode()})")
    (folder / "retrieved.txt").write_text(date.today().isoformat(), encoding="ascii")


def geography(folder):
    codes = review.areas(json.loads((folder / "gss.txt").read_bytes()))
    counties = {}
    parents = {}
    for filename in ("lad.txt", "lookup.txt"):
        data = json.loads((folder / filename).read_bytes())
        if data.get("exceededTransferLimit"):
            raise ValueError(f"Truncated ONS {filename}")
        remaining = {code: name for code, name in codes.items()
                     if filename == "lad.txt" or code[0] in "EW"}
        for feature in data["features"]:
            row = feature["attributes"]
            code = row["LAD26CD"]
            if code not in remaining or remaining.pop(code) != row["LAD26NM"]:
                raise ValueError(f"Review duplicate or changed ONS district {code}")
            if filename == "lookup.txt":
                parent, name = row["CTYUA26CD"], row["CTYUA26NM"]
                if code.startswith("E07"):
                    if not re.fullmatch(r"E10\d{6}", parent) or counties.setdefault(parent, name) != name:
                        raise ValueError(f"Inconsistent county for {code}")
                    parents[code] = parent
                elif parent != code:
                    raise ValueError(f"Unexpected upper tier for {code}")
        if remaining:
            raise ValueError(f"Missing ONS areas in {filename}: {sorted(remaining)}")
    if len(parents) != 164 or len(counties) != 21:
        raise ValueError("Review county and district totals")
    return codes | counties, parents


def finder(folder, pages, planning):
    entries = {row["planningID"]: row for row in json.loads(DIRECTORY.read_bytes())
               if row["sector"] == "local-government"}
    if entries.keys() != pages.keys():
        raise ValueError("Directory and GOV.UK evidence identify different councils")
    evidence = {}
    links = []
    for key, (host, slug) in sorted(pages.items()):
        html = (folder / f"{key}.html").read_text(encoding="utf-8")
        matches = re.findall(r'href="([^"]+)">Go to ([^<]+) website</a>', html)
        name = "Wirral Council" if key == 384 else entries[key]["name"]
        if len(matches) != 1 or unescape(matches[0][1]) != name:
            raise ValueError(f"Review GOV.UK council name for {key}")
        url = unescape(matches[0][0])
        scheme = urlsplit(url).scheme
        if (scheme not in ("http", "https") or url.rstrip("/") != f"{scheme}://{host}"
                or entries[key]["source"] != f"https://{host}/"):
            raise ValueError(f"Review GOV.UK website destination for {key}")
        planning_host = urlsplit(planning[f"planning:{key}"]["website"]).hostname
        if not planning_host:
            raise ValueError(f"Missing Planning Data website for {key}")
        evidence[f"planning:{key}"] = dict(finder_slug=slug, finder_scheme=scheme,
                                            planning_host_match="yes" if planning_host == host else "no")
        links.append([key, slug, name, url, planning_host])
    return evidence, digest(json.dumps(links).encode())


def digest(data):
    return hashlib.sha256(data).hexdigest()


def fingerprints(folder, link_hash):
    sources = []
    for filename, (name, url) in SOURCES.items():
        raw = (folder / filename).read_bytes()
        source = dict(name=name, url=url, sha256=digest(raw))
        if filename.endswith(".html"):
            body = raw.decode().split('<div class="govspeak">', 1)[-1].split("</main>", 1)[0]
            text = " ".join(unescape(re.sub("<[^>]+>", " ", body)).split())
            expected = ("317 local authorities in England" if filename == "structure.html"
                        else "East Surrey Council and West Surrey Council, from 1 April 2027")
            if expected not in text:
                raise ValueError(f"Review government guidance: {filename}")
            source["text_sha256"] = digest(text.encode())
        sources.append(source)
    sources.append(dict(name="GOV.UK, 36 council finder pages", url=FINDER.rstrip("/"),
                        links_sha256=link_hash))
    return sources


def build(folder, day, pages):
    if day >= "2027-04-01":
        raise ValueError("Review Surrey successors and refresh geography before counting")
    current = review.reconcile(folder, day)
    codes, parents = geography(folder)
    planning = {f"planning:{row['entity']}": row for row in
                json.loads((folder / "england.txt").read_bytes())["entities"]}
    sites, link_hash = finder(folder, pages, planning)
    rows = []
    for cohort in current["cohorts"]:
        for member in cohort["members"]:
            key = member["id"]
            status = "included" if member["status"] == "website" else member["status"]
            row = dict(id=key, nation=cohort["nation"], name=member["name"], status=status,
                       reason=member.get("reason", ""), **sites.get(key, {}))
            if key in planning:
                source = planning[key]
                area = source["statistical-geography"]
                row.update(type=source["local-authority-type"], start=source["start-date"],
                           end=source["end-date"], planning_area=area)
                code = review.GEOGRAPHY.get(area, area)
            else:
                code = key.removeprefix("gss:")
            if status != "excluded":
                if (row.get("type") == "NMD") != (code in parents):
                    raise ValueError(f"District tier changed for {key}")
                row.update(ons_code=code, ons_name=codes.pop(code), county_code=parents.get(code, ""))
                if row.get("type") == "CTY" and row["name"] != row["ons_name"] + " County Council":
                    raise ValueError(f"County identity changed for {key}")
            rows.append(row)
    if codes or len({row["id"] for row in rows}) != len(rows):
        raise ValueError("Missing geography or duplicate candidate")
    counts = Counter(row["status"] for row in rows)
    manifest = {
        "schema_version": 1, "sector": "local-government", "as_of": day,
        "scope": "Serving UK principal councils, counting both county and district tiers. "
                 "Candidates include all English Planning Data records and three devolved lists.",
        "limitations": "Included councils have website entries only. Pending councils await service "
                       "review. Area codes do not establish legal continuity. Scottish hosted access "
                       "remains under review in #186.",
        "sources": fingerprints(folder, link_hash),
        "counts": dict(candidates=len(rows), included=counts["included"], pending=counts["pending"],
                       excluded=counts["excluded"], unresolved=0),
    }
    output = io.StringIO()
    writer = csv.DictWriter(output, FIELDS, lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    return current, output.getvalue(), manifest


def compare(current, csv_text, manifest):
    prior = json.loads(review.SNAPSHOT.read_bytes())
    for cohort in prior["cohorts"]:
        cohort["as_of"] = manifest["as_of"]
    changed = current != prior
    if changed:
        print("Coverage snapshot differs beyond review dates. Check scripts/review_councils.py.")
    previous = (HERE / "councils.csv").read_text(encoding="utf-8")
    if previous != csv_text:
        print("".join(unified_diff(previous.splitlines(True), csv_text.splitlines(True),
                                   "reviewed", "candidate")), end="")
        changed = True
    baseline = json.loads((HERE / "manifest.json").read_bytes())
    if manifest["as_of"] < baseline["as_of"]:
        raise ValueError("Inputs predate the reviewed register")
    for source in baseline["sources"]:
        if source not in manifest["sources"]:
            print("Source fingerprint changed:", source["name"])
    # HTML templates and API order can change independently of register content.
    def comparable(record):
        sources = [{k: v for k, v in source.items() if k != "sha256"} for source in record["sources"]]
        return dict(record, sources=sources, as_of=None)

    return changed or comparable(baseline) != comparable(manifest)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--fetch", action="store_true", help="Download official inputs to a new folder")
    args = parser.parse_args()
    folder = args.folder.resolve()
    if Path("work").resolve() not in folder.parents:
        parser.error("use a fresh folder under the repository's ignored work/ directory")
    pages = finder_pages()
    if args.fetch:
        fetch(folder, pages)
    return replay(folder, pages, date.today())


def replay(folder, pages, today):
    day = date.fromisoformat((folder / "retrieved.txt").read_text(encoding="ascii").strip())
    age = (today - day).days
    if age < 0:
        raise ValueError("Future retrieval date")
    current, csv_text, manifest = build(folder, day.isoformat(), pages)
    (folder / "councils.csv").write_text(csv_text, encoding="utf-8", newline="\n")
    (folder / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(day, manifest["counts"])
    changed = compare(current, csv_text, manifest)
    if age > 35:
        print("Stale inputs. Fetch fresh registers.")
    if changed:
        print("Review changes before updating the register.")
    return int(changed or age > 35)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
        print(f"Comparison unavailable. Retain prior review. See #186 for Scottish availability. {exc}",
              file=sys.stderr)
        sys.exit(2)
