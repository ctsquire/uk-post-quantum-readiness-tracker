"""Compare GOV.UK organisation listings with the reviewed central government register."""

import argparse
import csv
import hashlib
import io
import json
import sys
from datetime import date, datetime, timezone
from http.client import HTTPException
from pathlib import Path
from urllib.request import urlopen
from uuid import UUID

HERE = Path(__file__).resolve().parent
TRACKER = HERE.parents[1] / "data/organisations/central-government.json"
API = "https://www.gov.uk/api/organisations"
DEVOLVED = "Devolved government"
FORMATS = {"Ministerial department", "Non-ministerial department", DEVOLVED}
EXECUTIVES = {
    "2aecc4c9-6ef3-43fb-9a82-987e3321db25": "Northern Ireland",
    "f4eaf4ab-3bf0-4c6e-b35c-852eaaa695d9": "Scotland",
    "cb0a039c-a89d-4143-8277-67e18c16c6bf": "Wales",
}
FIELDS = ("content_id", "slug", "title", "format", "govuk_status", "decision", "tracker_id")
DECISIONS = ("included", "pending", "excluded", "unresolved")


def page_url(number):
    return f"{API}?page={number}"


def required(obj, key):
    value = obj[key]
    if not isinstance(value, str) or not value.strip():
        raise ValueError(f"missing {key}")
    return value


def directory(read):
    """Validate the full directory before filtering, including out-of-scope records."""
    seen, slugs, candidates = set(), set(), {}
    fingerprint = hashlib.sha256()
    number = 1
    while True:
        raw = read(number)
        fingerprint.update(hashlib.sha256(raw).digest())
        page = json.loads(raw)
        if number == 1:
            total, size = page["total"], page["page_size"]
            if any(type(x) is not int or x <= 0 for x in (total, size)):
                raise ValueError("invalid directory size")
            pages = (total + size - 1) // size
        expected = dict(current_page=number, total=total, pages=pages,
                        page_size=size, start_index=len(seen) + 1)
        following = page_url(number + 1) if number < pages else None
        if (any(page[k] != v for k, v in expected.items())
                or page.get("next_page_url") != following
                or len(page["results"]) != min(size, total - len(seen))):
            raise ValueError(f"inconsistent or partial page {number}")

        for org in page["results"]:
            details = org["details"]
            key = str(UUID(required(details, "content_id")))
            slug = required(details, "slug")
            if key in seen or slug in slugs or org["id"] != f"{API}/{slug}":
                raise ValueError(f"duplicate or inconsistent identity {slug}")
            seen.add(key)
            slugs.add(slug)
            kind = required(org, "format")
            if kind in FORMATS:
                candidates[key] = dict(content_id=key, slug=slug, title=required(org, "title"),
                                       format=kind, govuk_status=required(details, "govuk_status"))
        if not following:
            break
        number += 1

    if len(seen) != total or not FORMATS.issubset({r["format"] for r in candidates.values()}):
        raise ValueError("incomplete directory or missing format")
    if {k for k, r in candidates.items() if r["format"] == DEVOLVED} != set(EXECUTIVES):
        raise ValueError("devolved government identities changed, review required")
    return candidates, dict(records=total, pages=pages, sha256=fingerprint.hexdigest())


def counts_for(rows):
    return dict(candidates=len(rows), **{
        k: sum(r["decision"] == k for r in rows.values()) for k in DECISIONS
    })


def reconcile(rows, tracker, previous=None):
    identities = {row["slug"]: key for key, row in (previous or {}).items()}
    by_slug = {}
    ids = set()
    for org in tracker["organisations"]:
        reg = org["register"]
        slug, code = required(reg, "identifier"), required(org, "id")
        if slug in by_slug or code in ids or reg["url"] != f"{API}/{slug}":
            raise ValueError(f"ambiguous tracker link {slug}")
        by_slug[slug] = code
        ids.add(code)

    for key, row in rows.items():
        if identities.get(row["slug"], key) != key:
            raise ValueError(f"GOV.UK slug reused by a different content ID: {row['slug']}")
        code = by_slug.pop(row["slug"], "")
        status = row["govuk_status"]
        if status == "live":
            decision = "included" if code else "pending"
        elif status == "exempt":
            decision = "pending"
        elif status == "closed":
            decision = "excluded"
        else:
            decision = "unresolved"
        row.update(decision=decision, tracker_id=code)
    if by_slug:
        raise ValueError(f"tracker identifiers missing from frame {sorted(by_slug)}")
    return counts_for(rows)


def evidence(rows):
    stream = io.StringIO(newline="")
    writer = csv.DictWriter(stream, FIELDS, lineterminator="\n")
    writer.writeheader()
    writer.writerows(sorted(rows.values(), key=lambda r: r["slug"]))
    return stream.getvalue().encode()


def load_json(path):
    return json.loads(path.read_bytes())


def reviewed(baseline):
    with (HERE / "decisions.csv").open(encoding="utf-8", newline="") as f:
        records = list(csv.DictReader(f))
    before = {r["content_id"]: r for r in records}
    if (len(before) != len(records) or len({r["slug"] for r in records}) != len(records)
            or counts_for(before) != baseline["counts"]
            or hashlib.sha256(evidence(before)).hexdigest() != baseline["evidence_sha256"]):
        raise ValueError("reviewed evidence does not match manifest")
    return before


def changes(before, after):
    for key in sorted(before.keys() | after.keys()):
        if key not in before:
            yield f"added {key} {after[key]['slug']}"
        elif key not in after:
            yield f"removed {key} {before[key]['slug']}"
        else:
            for field in FIELDS:
                old, new = before[key][field], after[key][field]
                if old != new:
                    yield f"{key} {after[key]['slug']} {field} {old!r} -> {new!r}"


def compare(output, replay):
    today = datetime.now(timezone.utc).date()
    baseline = load_json(HERE / "manifest.json")
    before = reviewed(baseline)
    if replay:
        saved = load_json(replay / "manifest.json")
        as_of = date.fromisoformat(saved["as_of"])
    else:
        as_of = today
    if output:
        output.mkdir(parents=True, exist_ok=False)

    def read(number):
        filename = f"{number}.json"
        if replay:
            raw = (replay / filename).read_bytes()
        else:
            with urlopen(page_url(number), timeout=30) as response:
                raw = response.read()
        if output:
            (output / filename).write_bytes(raw)
        return raw

    rows, source = directory(read)
    if replay and saved["sources"][0]["sha256"] != source["sha256"]:
        raise ValueError("replay fingerprint mismatch")
    counts = reconcile(rows, load_json(TRACKER), before)
    data = evidence(rows)
    manifest = dict(baseline, as_of=as_of.isoformat(), counts=counts,
                    evidence_sha256=hashlib.sha256(data).hexdigest())
    manifest["sources"] = [dict(baseline["sources"][0], **source)]
    if output:
        (output / "decisions.csv").write_bytes(data)
        (output / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n",
                                              encoding="utf-8", newline="\n")

    print(as_of, source, counts)
    issues = list(changes(before, rows))
    for label, stamp in (("review", date.fromisoformat(baseline["as_of"])), ("source", as_of)):
        if not 0 <= (today - stamp).days <= 35:
            issues.append(f"{label} stale or future-dated {stamp}")
    if source["sha256"] != baseline["sources"][0]["sha256"]:
        print("Full directory fingerprint changed")
    if counts["unresolved"] or any(r["tracker_id"] and r["decision"] != "included"
                                   for r in rows.values()):
        issues.append("unresolved status or tracker conflict")
    for issue in issues:
        print(issue)
    return int(bool(issues))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, help="new local directory for pages and proposed review")
    parser.add_argument("--replay", type=Path, help="read a saved download offline")
    args = parser.parse_args()
    try:
        return compare(args.out, args.replay)
    except (OSError, HTTPException, ValueError, KeyError, TypeError, IndexError, csv.Error) as exc:
        print(f"Comparison unavailable: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
