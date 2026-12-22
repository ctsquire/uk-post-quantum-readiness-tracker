"""Compare local copies of four official council lists with the reviewed snapshot."""

import argparse
from collections import Counter
from datetime import date
from difflib import unified_diff
from html.parser import HTMLParser
import json
from pathlib import Path
import re

SNAPSHOT = Path("data/coverage/councils.json")
SOURCES = {
    "England": "https://www.planning.data.gov.uk/entity.json?dataset=local-authority&period=all&limit=500",
    "Scotland": "https://www.mygov.scot/contact-local-council",
    "Wales": "https://www.gov.wales/local-authority-council-tax-contacts",
    "Northern Ireland": "https://www.nidirect.gov.uk/contacts/local-councils-in-northern-ireland",
}
SCOPES = {
    "England": "Active principal councils, counting county and district tiers separately, including the City of London and Isles of Scilly",
    "Scotland": "Councils for the 32 Scottish council areas",
    "Wales": "County and county borough councils responsible for council tax",
    "Northern Ireland": "District councils, including those styled as cities or boroughs",
}
TYPES = {"CTY": 21, "NMD": 164, "UA": 63, "MD": 36, "LBO": 32, "CC": 1}
# Planning still supplies earlier statistical geography codes for these areas.
GEOGRAPHY = {"E08000016": "E08000038", "E08000019": "E08000039"}
# Area names in ONS LAD April 2025 V2 where the national directory differs.
ALIASES = {
    "Edinburgh Council": "City of Edinburgh",
    "Comhairle nan Eilean Siar": "Na h-Eileanan Siar",
    "City and County of Swansea": "Swansea",
    "City of Cardiff Council": "Cardiff",
}


def websites():
    rows = json.loads(Path("internal/dashboard/directory.json").read_bytes())
    councils = [row for row in rows if row["sector"] == "local-government"]
    result = {f"planning:{row['planningID']}": row["name"] for row in councils}
    if len(councils) != len(result):
        raise ValueError("Duplicate council in website directory")
    return result


def areas(data):
    codes = {}
    if data.get("exceededTransferLimit"):
        raise ValueError("Incomplete ONS table")
    for feature in data["features"]:
        fields = feature["attributes"]
        code = fields["LAD25CD"]
        if not re.fullmatch(r"[ESWN][0-9]{8}", code) or code in codes:
            raise ValueError(f"Unexpected or duplicate ONS code {code}")
        codes[code] = fields["LAD25NM"]
    if Counter(code[0] for code in codes) != {"E": 296, "S": 32, "W": 22, "N": 11}:
        raise ValueError("Review ONS area counts")
    return codes


def check_dates(row, day):
    start = row["start-date"]
    end = row["end-date"]
    for value in (start, end):
        if value != "" and date.fromisoformat(value).isoformat() != value:
            raise ValueError(f"Invalid date {value}")
    if end and end < start:
        raise ValueError("Inconsistent council dates")
    if start > day:
        return f"Starts on {start}."
    if end and end <= day:
        return f"Ended on {end}."
    return ""


def england(data, codes, day, directory):
    rows = data["entities"]
    if (data["count"] != len(rows) or data["count_is_capped"] or data["links"].get("next")
            or len(rows) < 379):
        raise ValueError("Incomplete Planning Data register")
    names = {}
    counts = Counter()
    districts = []
    members = []
    for row in rows:
        entity = row["entity"]
        key = f"planning:{entity}"
        name = row["name"]
        if (row["dataset"] != "local-authority" or type(entity) is not int or entity <= 0
                or key in names or not name.strip() or not name.isprintable()):
            raise ValueError(f"Review Planning Data identity {key}")
        names[key] = name
        member = {"id": key, "name": name}
        kind = row["local-authority-type"]
        reason = check_dates(row, day)
        if not reason and kind in ("COMB", "SRA"):
            reason = "Combined authority." if kind == "COMB" else "Regional authority."
        if reason:
            member.update(status="excluded", reason=reason)
        else:
            counts[kind] += 1
            if kind != "CTY":
                code = row["statistical-geography"]
                districts.append(GEOGRAPHY.get(code, code))
            if key in directory:
                if name != directory[key] or kind != "MD":
                    raise ValueError(f"Website identity changed {key} {name}")
                member.update(status="website", tracker_id=key)
            else:
                member.update(status="pending")
        members.append(member)
    if counts != TYPES:
        raise ValueError(f"Review active council types {counts}")
    if Counter(districts) != Counter(code for code in codes if code.startswith("E")):
        raise ValueError("Review English district boundaries against ONS")
    tracked = {m["id"] for m in members if m["status"] == "website"}
    if tracked != directory.keys():
        raise ValueError(f"Missing or inactive website identities {directory.keys() - tracked}")
    return members


class Directory(HTMLParser):
    """Read only council label text. Ignore link destinations and contact details."""

    def __init__(self, nation):
        super().__init__()
        self.nation = nation
        self.tag = None
        self.names = []

    def handle_starttag(self, tag, attrs):
        attributes = dict(attrs)
        if ((self.nation == "Scotland" and tag == "option" and "data-id" in attributes)
                or (self.nation == "Wales" and tag == "h2" and not attrs)
                or (self.nation == "Northern Ireland" and tag == "div"
                    and "views-field-title" in attributes.get("class", "").split())):
            self.tag = tag
            self.label = ""

    def handle_data(self, data):
        if self.tag:
            self.label += data

    def handle_endtag(self, tag):
        if tag == self.tag:
            label = " ".join(self.label.split())
            if self.nation != "Wales" or label not in ("Contents", "Share this page"):
                self.names.append(label)
            self.tag = None


def devolved(nation, html, codes):
    parser = Directory(nation)
    parser.feed(html)
    parser.close()
    remaining = {area: code for code, area in codes.items() if code.startswith(nation[0])}
    members = []
    unmatched = []
    for name in parser.names:
        suffix = r" (?:County Borough |County |City |District |Borough )?Council$"
        area = ALIASES.get(name, re.sub(suffix if nation != "Scotland" else r" Council$", "", name))
        code = remaining.pop(area, None)
        if not code:
            unmatched.append(name)
        else:
            members.append({"id": f"gss:{code}", "name": name, "status": "pending"})
    if unmatched or remaining:
        raise ValueError(f"{nation} unmatched or duplicate labels {unmatched}, missing areas {remaining}")
    return members


def reconcile(folder, day):
    codes = areas(json.loads((folder / "gss.txt").read_bytes()))
    cohorts = []
    for nation, filename in zip(SOURCES, ("england", "scotland", "wales", "ni"), strict=True):
        raw = (folder / f"{filename}.txt").read_text(encoding="utf-8")
        if nation == "England":
            members = england(json.loads(raw), codes, day, websites())
        else:
            members = devolved(nation, raw, codes)
        cohorts.append({
            "sector": "local-government", "nation": nation, "scope": SCOPES[nation],
            "as_of": day, "source": SOURCES[nation], "complete": True,
            "note": "Pending councils await an assessment review. Some already have daily website visits. No readiness conclusion follows from a council listing.",
            "members": sorted(members, key=lambda member: member["id"]),
        })
    return {"schema_version": 1, "cohorts": cohorts}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="Local copies of the registers")
    parser.add_argument("--as-of", required=True, type=date.fromisoformat)
    args = parser.parse_args()
    result = reconcile(args.folder, args.as_of.isoformat())
    candidate = json.dumps(result, ensure_ascii=False, indent=2) + "\n"
    output = Path("work/councils.json")
    output.parent.mkdir(exist_ok=True)
    output.write_text(candidate, encoding="utf-8", newline="\n")
    previous = SNAPSHOT.read_text(encoding="utf-8") if SNAPSHOT.exists() else ""
    print("".join(unified_diff(previous.splitlines(True), candidate.splitlines(True),
                               str(SNAPSHOT), str(output))), end="")
    raise SystemExit(int(previous != candidate))
