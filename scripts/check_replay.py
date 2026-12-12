"""Verify that the candidate build rendered every run in the pinned raw tree."""
import argparse
import gzip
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
    print(f"Verified candidate output for {len(expected)} stored runs")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("site", type=Path)
    parser.add_argument("--empty", action="store_true", help="no scan-results branch exists")
    parser.add_argument("--register", type=Path, default=Path("data/organisations"))
    args = parser.parse_args()
    check(args.raw, args.site, args.empty, args.register)
