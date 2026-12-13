"""Reconcile the public sector summaries with the release and its frozen sources."""
import json
from collections import Counter
import sys
from datetime import date
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1] / "registers"
FIELDS = ("candidates", "included", "pending", "excluded", "unresolved")


class SectorPage(HTMLParser):
    def __init__(self):
        super().__init__()
        self.rows = {}
        self.row = None
        self.in_number = False

    def handle_starttag(self, tag, attrs):
        if tag == "section":
            key = dict(attrs)["id"]
            if key in self.rows:
                raise ValueError(f"duplicate section {key}")
            self.row = self.rows[key] = []
        if tag == "dd":
            self.in_number = True

    def handle_endtag(self, tag):
        if tag == "section":
            self.row = None
        if tag == "dd":
            self.in_number = False

    def handle_data(self, text):
        if self.in_number and self.row is not None:
            self.row.append(int(text))


def load(path):
    return json.loads(path.read_bytes())


def validate(sector, item):
    if item.get("sector") != sector or item.get("schema_version") != 1:
        raise ValueError(f"{sector}: invalid manifest identity")
    day = date.fromisoformat(item["as_of"])
    if day.isoformat() != item["as_of"] or not item["scope"].strip() or not item["limitations"].strip():
        raise ValueError(f"{sector}: incomplete definition")
    values = [item["counts"][key] for key in FIELDS]
    if any(type(v) is not int or v < 0 for v in values) or sum(values[1:]) != values[0]:
        raise ValueError(f"{sector}: inconsistent classification counts")
    if not item["sources"] or any(not s["name"].strip() or not s["url"].startswith(("https://", "http://"))
                                  for s in item["sources"]):
        raise ValueError(f"{sector}: missing source")
    return values


def check(site):
    data = site / "data"
    doc = load(data / "registers.json")
    build = load(data / "build.json")
    if doc["schema_version"] != 1 or any(doc.get(k) != v for k, v in build.items()):
        raise ValueError("sector report provenance mismatch")
    directory = load(data / "directory.json")
    sectors = {s["id"] for s in directory["sectors"]}
    represented = Counter(e["sector"] for e in directory["entries"])
    if (data / "latest.json").exists():
        represented.update(o["sector"] for o in load(data / "latest.json")["organisations"])
    else:
        for path in (ROOT.parent / "data/organisations").glob("*.json"):
            sector_file = load(path)
            represented[sector_file["sector"]] += len(sector_file["organisations"])
    rendered = SectorPage()
    rendered.feed((site / "registers.html").read_text(encoding="utf-8"))
    if (set(rendered.rows) != sectors or {r["sector"] for r in doc["registers"]} != sectors
            or len(doc["registers"]) != len(sectors)):
        raise ValueError("registers, rendered sections and directory sectors differ")
    for item in doc["registers"]:
        sector = item["sector"]
        base = ROOT / sector
        raw = load(base / "manifest.json")
        expected = validate(sector, raw)
        if raw["counts"]["included"] > represented[sector]:
            raise ValueError(f"{sector}: more included records than tracker identities")
        if expected != rendered.rows[sector]:
            raise ValueError(f"{sector}: page totals differ from release")
        if any(raw[k] != item[k] for k in ("as_of", "scope", "limitations", "counts")):
            raise ValueError(f"{sector}: published summary differs from release")
        if [{"name": s["name"], "url": s["url"]} for s in raw["sources"]] != item["sources"]:
            raise ValueError(f"{sector}: incorrect source list")
        if sector == "commodity-trading":
            filings = load(base / "reviews.json")
            wanted = {number: {k: r[k] for k in ("name", "finding", "period_end", "url")}
                      for number, r in filings.items()}
            if item.get("filings") != wanted or item.get("review_states") != raw["review_states"]:
                raise ValueError("filing evidence differs from the source")
        revision = build.get("build_commit") or "main"
        if not item["evidence"].endswith(f"/tree/{revision}/registers/{sector}") or not (base / "README.md").is_file():
            raise ValueError(f"{sector}: missing evidence")
        page = (site / "sector" / (sector + ".html")).read_text(encoding="utf-8")
        if f'href="../registers.html#{sector}"' not in page:
            raise ValueError(f"{sector}: missing register link")
    print(f"Verified {len(sectors)} register summaries against sources, JSON and HTML")


if __name__ == "__main__":
    check(Path(sys.argv[1]))
