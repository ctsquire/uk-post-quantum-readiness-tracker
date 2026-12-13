"""Compare reviewed sector manifests with the preceding UTC month-end on main."""

from datetime import date, datetime, timedelta, timezone
from http.client import HTTPException, HTTPSConnection
import json
import os
from pathlib import Path
import re
import subprocess

SECTORS = """banks-and-building-societies central-government commodity-trading education
energy-utilities insurance local-government manufacturing nhs-trusts pharmaceuticals
professional-services retail technology telecommunications transport""".split()
FIELDS = ("candidates", "included", "pending", "excluded", "unresolved")
HOST = "download.companieshouse.gov.uk"
LANDING = f"https://{HOST}/en_output.html"
ZIP = r"BasicCompanyData(?:AsOneFile)?-(\d{4}-\d{2}-\d{2})(?:-part\d+_\d+)?\.zip"


def landing_date():
    # One fixed request. No redirects, archive downloads or URLs from manifests.
    conn = HTTPSConnection(HOST, timeout=25)
    try:
        conn.request("GET", "/en_output.html")
        response = conn.getresponse()
        data = response.read(250001)
        if response.status != 200 or len(data) > 250000:
            raise ValueError("unavailable listing")
        dates = set(re.findall(r'href="BasicCompanyDataAsOneFile-(\d{4}-\d{2}-\d{2})\.zip"',
                               data.decode("utf-8")))
        if len(dates) != 1:
            raise ValueError("no unique published snapshot")
        return date.fromisoformat(dates.pop())
    finally:
        conn.close()


def bulk_snapshot(manifest):
    dates = set()
    listing = False
    for source in manifest["sources"]:
        url = source["url"]
        if url == LANDING:
            listing = True
            if source.get("snapshot"):
                dates.add(date.fromisoformat(source["snapshot"]))
        for entry in [source, *source.get("parts", [])]:
            match = re.fullmatch(re.escape(f"https://{HOST}/") + ZIP, entry.get("url") or entry.get("source", ""))
            if match:
                dates.add(date.fromisoformat(match[1]))
    if dates:
        return min(dates)  # Flag the oldest input when dates are mixed.
    if listing:
        return date.fromisoformat(manifest["as_of"])
    return None


def git(*args):
    return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL)


def baseline(end):
    try:
        rev = git("rev-list", "--first-parent", "-1", f"--until={end}T23:59:59Z", "HEAD").decode().strip()
        if rev:
            return rev, set(git("ls-tree", "-r", "--name-only", rev, "registers").decode().splitlines())
    except (OSError, subprocess.CalledProcessError):
        pass
    return None, set()


def read_manifest(raw, sector, cutoff):
    try:
        data = json.loads(raw)
        counts = data["counts"]
        if (data["schema_version"] != 1 or data["sector"] != sector
                or date.fromisoformat(data["as_of"]) > cutoff
                or not data["sources"] or not all(s["name"] and s["url"] for s in data["sources"])
                or any(type(counts[k]) is not int or counts[k] < 0 for k in FIELDS)
                or counts["candidates"] != sum(counts[k] for k in FIELDS[1:])):
            raise ValueError("invalid manifest")
        bulk = bulk_snapshot(data)
        if bulk and bulk > cutoff:
            raise ValueError("future bulk snapshot")
        sources = sorted(data["sources"], key=lambda s: (s["url"], s["name"]))
        return dict(status="available", as_of=data["as_of"], counts=counts, sources=sources,
                    scope=data["scope"], limitations=data["limitations"],
                    bulk_date=bulk.isoformat() if bulk else None)
    except (KeyError, TypeError, ValueError, AttributeError):
        return dict(status="invalid")


def comparison(current, previous, today, published):
    row = dict(current=current, previous=previous, delta=None)
    if current["status"] != "available":
        return row
    cutoff = (today - timedelta(days=90)).isoformat()
    row["stale"] = current["as_of"] < cutoff
    row["stale_sources"] = [s["url"] for s in current["sources"]
                            if any(isinstance(s.get(k), str) and re.fullmatch(r"\d{4}-\d{2}-\d{2}", s[k])
                                   and s[k] < cutoff for k in ("as_of", "effective", "date", "snapshot"))]
    if current["bulk_date"]:
        row["bulk"] = ("unavailable" if published is None else
                       "newer" if published > current["bulk_date"] else
                       "matched" if published == current["bulk_date"] else "older listing")
    if previous["status"] == "available":
        row["delta"] = {k: current["counts"][k] - previous["counts"][k] for k in FIELDS}
        row["changed"] = [k for k in ("as_of", "sources", "scope", "limitations", "counts")
                          if current[k] != previous[k]]
    return row


def review(today, fetch=landing_date):
    end = today.replace(day=1) - timedelta(days=1)
    rev, paths = baseline(end)
    try:
        snapshot = fetch()
        published = snapshot.isoformat() if snapshot <= today else None
    except (HTTPException, OSError, ValueError):
        published = None
    rows = {}
    for sector in SECTORS:
        path = f"registers/{sector}/manifest.json"
        try:
            current = read_manifest(Path(path).read_bytes(), sector, today)
        except FileNotFoundError:
            current = dict(status="missing")
        except OSError:
            current = dict(status="unavailable")
        previous = dict(status="missing" if rev else "unavailable")
        if path in paths:
            try:
                previous = read_manifest(git("show", f"{rev}:{path}"), sector, end)
            except (OSError, subprocess.CalledProcessError):
                previous = dict(status="unavailable")
        rows[sector] = comparison(current, previous, today, published)
    return dict(schema_version=1, checked_on=today.isoformat(), baseline_date=end.isoformat(),
                baseline_commit=rev, listing=LANDING, published=published, sectors=rows)


def summary(report):
    lines = ["## Reviewed sector changes", "",
             f"Compared with {report['baseline_date']} UTC. Companies House listing {report['published'] or 'unavailable'}.",
             "", "Sector | Reviewed | Previous | Candidates | Δ candidates / included / pending / excluded / unresolved | Changes | Bulk listing",
             "---|---|---|---:|---|---|---"]
    for sector, row in report["sectors"].items():
        now, old = row["current"], row["previous"]
        reviewed = now.get("as_of", now["status"]) + (" (stale)" if row.get("stale") else "")
        if row.get("stale_sources"):
            reviewed += f" ({len(row['stale_sources'])} stale sources)"
        delta = " / ".join(f"{row['delta'][k]:+d}" for k in FIELDS) if row["delta"] else "unavailable"
        changes = ", ".join(row.get("changed", [])) or ("none" if row["delta"] else "—")
        lines.append(f"{sector} | {reviewed} | {old.get('as_of', old['status'])} | "
                     f"{now.get('counts', {}).get('candidates', '—')} | {delta} | {changes} | {row.get('bulk', '—')}")
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    report = review(datetime.now(timezone.utc).date())
    Path("register-changes.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf8")
    text = summary(report)
    print(text, end="")
    if "GITHUB_STEP_SUMMARY" in os.environ:
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf8") as out:
            out.write(text)
