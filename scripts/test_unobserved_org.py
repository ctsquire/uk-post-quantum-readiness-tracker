"""Check Barclays Bank Plc in the dashboard built from the stored CI run."""

import csv
import json
from pathlib import Path
import re
import sys


site = Path(sys.argv[1])
org_id = "barclays-bank"
run_id = "2026-12-01T030000Z"
empty_message = "This run has no address records for this organisation."

for filename in ("latest.json", f"runs/{run_id}.json"):
    run = json.loads((site / "data" / filename).read_text(encoding="utf-8"))
    org = next(org for org in run["organisations"] if org["id"] == org_id)
    assert run["run_id"] == run_id
    assert org["coverage"]["has_website_listed"]
    assert org["level"] is None, (filename, org["level"])
    assert org["coverage"]["any_legacy_tls"] == "unknown", filename

with (site / "data/latest.csv").open(encoding="utf-8", newline="") as rows:
    row = next(row for row in csv.DictReader(rows) if row["id"] == org_id)
    assert row["level"] == "" and row["any_legacy_tls"] == "unknown", row

page = (site / "index.html").read_text(encoding="utf-8")
link = f'href="org/{org_id}.html"'
before, after = page.split(link)
headers = before.rsplit("<th>Organisation</th>", 1)[1].split("</thead>", 1)[0]
columns = ["Organisation", *re.findall(r"<th>(.*?)</th>", headers)]
row_html, following = (before.rsplit("<tr>", 1)[1] + link + after).split("</tr>", 1)
cells = [re.sub(r"<[^>]+>", "", cell).strip()
         for _, cell in re.findall(r"<(th|td)\b[^>]*>(.*?)</\1>", row_html, re.S)]
row = dict(zip(columns, cells, strict=True))
assert row["Level"] == "No level" and row["Retired TLS accepted on any web address"] == "Unknown", row
assert empty_message in following.split("</details>", 1)[0]

history = (site / f"org/{org_id}.html").read_text(encoding="utf-8")
assert run_id in history and empty_message in history
