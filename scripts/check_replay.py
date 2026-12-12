"""Verify that the candidate build rendered every run in the pinned raw tree."""
import argparse
import gzip
import html
import re
import json
from collections import Counter
from pathlib import Path


def check_export(records, meta, base, summary, organisations):
    count = 0
    hosts = set()
    opener = gzip.open if records.suffix == ".gz" else open
    with opener(records, "rb") as stream:
        for line in stream:
            if not line.strip():
                continue
            observation = json.loads(line)
            if observation["run_id"] != base or observation["schema"] != meta["schema"]:
                raise ValueError(f"{records}: observation identity or schema differs from metadata")
            count += 1
            if observation["role"] != "mail":
                hosts.add(observation["host"])
    if count != meta["endpoints"]:
        raise ValueError(f"{records}: expected {meta['endpoints']} observations, found {count}")
    result = json.loads(summary.read_bytes())
    if result.get("run_id") != base:
        raise ValueError(f"{summary}: missing or incorrect run identity")
    if result.get("website_visits", []) != meta.get("website_visits", []):
        raise ValueError(f"{summary}: website_visits differ from run metadata")
    if result["web_hosts"]["total"] != len(hosts):
        raise ValueError(f"{summary}: web host count differs from observations")
    if Counter(org["id"] for org in result["organisations"]) != organisations:
        raise ValueError(f"{summary}: assessed organisations differ from the selected register")


def visit_status(visit):
    if visit is None:
        return "missing"
    if not visit["connected"] or not visit.get("key_exchange", "").strip():
        return "unknown"
    if visit["key_exchange"] in {"X25519MLKEM768", "SecP256r1MLKEM768", "SecP384r1MLKEM1024"}:
        return "hybrid"
    return "non_hybrid"


def check_pages(site, entries):
    """Compare the actual human-readable rows with the reconciled data."""
    labels = {"hybrid": "Hybrid key exchange observed",
              "non_hybrid": "Hybrid key exchange not observed on this visit",
              "missing": "No visit recorded for this run"}
    for sector in {e["sector"] for e in entries}:
        page = (site / "sector" / (sector + ".html")).read_text(encoding="utf-8")
        sections = re.findall(r'<section class="entry">(.*?)</section>', page, re.S)
        members = [e for e in entries if e["sector"] == sector]
        if len(sections) != len(members):
            raise ValueError(f"incorrect rendered directory for {sector}")
        for entry in members:
            matches = [s for s in sections if f"<h2>{entry['name']}</h2>" in html.unescape(s)
                       and f'href="{entry["source"]}"' in html.unescape(s)]
            if len(matches) != 1:
                raise ValueError(f"incorrect rendered identity for {entry['id']}")
            rows = re.findall(r'<tr><th scope="row">(.*?)</tr>', matches[0], re.S)
            for row, record in zip(rows, entry["history"], strict=True):
                visit = record["visit"] or {}
                label = labels.get(record["status"])
                if record["status"] == "unknown":
                    label = "Unknown · " + ("Key exchange unavailable" if visit["connected"] else "Could not connect")
                if (f'>{record["run_id"]}</a>' not in row or
                        f"<td>{label}</td><td>{visit.get('key_exchange') or '—'}</td>" not in html.unescape(row)):
                    raise ValueError(f"incorrect rendered outcome for {entry['id']}")


def check_index(site, run_ids):
    """Reconcile the public time series against individual assessments and visits."""
    data = site / "data"
    build = json.loads((data / "build.json").read_bytes())
    path = data / "index.json"
    # The publisher can still rebuild releases from before the index existed.
    if not path.exists() and build.get("release", "").startswith("v0."):
        return
    index = json.loads(path.read_bytes())
    directory = json.loads((data / "directory.json").read_bytes())
    for doc in (index, directory):
        if doc["schema_version"] != 1 or any(doc.get(k) != v for k, v in build.items()):
            raise ValueError("index schema or build provenance mismatch")
    if [r["run_id"] for r in index["runs"]] != run_ids:
        raise ValueError("index history differs from published runs")

    assessed = {s["id"] for s in directory["sectors"] if s["assessed"]}
    sample = {(e["id"], e["source"]) for e in directory["entries"]}
    other = {e["sector"] for e in directory["entries"]}
    if (len(sample) != len(directory["entries"]) or assessed & other or
            index["assessment_sectors"] != len(assessed) or index["website_sectors"] != len(other)):
        raise ValueError("inconsistent index populations")
    for sector in directory["sectors"]:
        if [r["run_id"] for r in sector["history"]] != run_ids:
            raise ValueError("sector history differs from published runs")

    for i, row in enumerate(index["runs"]):
        run = json.loads((data / "runs" / (row["run_id"] + ".json")).read_bytes())
        if "visits_collected" in row and row["visits_collected"] is not bool(run.get("website_visits")):
            raise ValueError("index totals misstate visit collection")
        orgs = run["organisations"]
        exact = sum(o["level"] is not None and not o["at_least"] for o in orgs)
        minimum = sum(o["at_least"] for o in orgs)
        unknown = sum(o["level"] is None for o in orgs)
        confirmed = sum((o["level"] or 0) >= 2 for o in orgs)
        counts = Counter()
        observed = {(v["id"], v["url"]): v for v in run.get("website_visits", [])}
        by_sector = {}
        for entry in directory["entries"]:
            visit = observed.get((entry["id"], entry["source"]))
            status = visit_status(visit)
            record = entry["history"][i]
            if (record["run_id"] != row["run_id"] or record["visit"] != visit or record["status"] != status):
                raise ValueError(f"incorrect visit history for {entry['id']}")
            by_sector.setdefault(entry["sector"], Counter())[status] += 1
        for sector in directory["sectors"]:
            history = sector["history"][i]
            if sector["assessed"]:
                members = [o for o in orgs if o["sector"] == sector["id"]]
                levels = [sum(o["level"] == n for o in members) for n in (0, 1, 2, 3, 4, None)]
                bounds = [sum(o["at_least"] and o["level"] == n for o in members) for n in range(5)]
                if history["level_counts"] != levels or history["level_at_least_counts"] != bounds:
                    raise ValueError(f"sector counts differ for {sector['id']} in {row['run_id']}")
            else:
                outcomes = by_sector.get(sector["id"], Counter())
                expected_counts = {k: outcomes[k] for k in ("hybrid", "non_hybrid", "unknown", "missing")}
                if history["visit_counts"] != expected_counts:
                    raise ValueError(f"incorrect visit counts for {sector['id']}")
                counts.update(outcomes)
        visits = sum((v["id"], v["url"]) in sample for v in run.get("website_visits", []))
        expected = dict(organisations=len(orgs), exact=exact, minimum=minimum, unknown=unknown,
                        level_2_or_higher=confirmed, sample=len(sample), visits=visits,
                        hybrid=counts["hybrid"], other=counts["non_hybrid"],
                        inconclusive=counts["unknown"], date=run["date"])
        if (any(row[k] != v for k, v in expected.items()) or exact + minimum + unknown != len(orgs)
                or visits + counts["missing"] != len(sample) or sum(counts.values()) != len(sample)):
            raise ValueError(f"index totals differ from observations for {row['run_id']}")


    check_pages(site, directory["entries"])


def check(raw, site, empty=False, register=Path("data/organisations")):
    if empty:
        if raw.exists() and any(raw.rglob("*")):
            raise ValueError("expected an absent or empty raw tree")
    elif not raw.is_dir():
        raise ValueError(f"missing raw directory: {raw}")

    expected = []
    organisations = Counter(org["id"] for path in register.glob("*.json")
                            for org in json.loads(path.read_bytes())["organisations"])
    if not organisations:
        raise ValueError(f"missing or empty assessment register: {register}")
    paired = set()
    for meta in raw.rglob("*.run.json"):
        base = meta.name.removesuffix(".run.json")
        metadata = json.loads(meta.read_bytes())
        if metadata["run_id"] != base:
            raise ValueError(f"metadata identity differs from {meta}")
        records = [meta.with_name(base + ext) for ext in (".jsonl", ".jsonl.gz")]
        present = [p for p in records if p.is_file()]
        if len(present) != 1:
            raise ValueError(f"{meta} requires one observation file")
        expected.append(base)
        paired.update(present)
        check_export(present[0], metadata, base, site / "data/runs" / (base + ".json"), organisations)
    observations = set(raw.rglob("*.jsonl")) | set(raw.rglob("*.jsonl.gz"))
    if paired != observations:
        raise ValueError(f"unpaired observations: {observations - paired}")

    exported = [row["run_id"] for row in json.loads((site / "data/history.json").read_bytes())]
    files = [p.stem for p in (site / "data/runs").glob("*.json")]
    if Counter(expected) != Counter(exported) or Counter(expected) != Counter(files):
        raise ValueError(f"expected {sorted(expected)}, history {sorted(exported)}, files {sorted(files)}")
    if exported:
        latest = site / "data/latest.json"
        summary = site / "data/runs" / (exported[-1] + ".json")
        if json.loads(latest.read_bytes()) != json.loads(summary.read_bytes()):
            raise ValueError(f"{latest}: differs from {summary}")
    check_index(site, exported)
    print(f"Verified candidate output for {len(expected)} stored runs")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("site", type=Path)
    parser.add_argument("--empty", action="store_true", help="no scan-results branch exists")
    parser.add_argument("--register", type=Path, default=Path("data/organisations"))
    args = parser.parse_args()
    check(args.raw, args.site, args.empty, args.register)
