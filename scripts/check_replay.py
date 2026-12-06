"""Verify that the candidate build rendered every run in the pinned raw tree."""
import argparse
import json
from collections import Counter
from pathlib import Path


def check(raw, site, empty=False):
    if empty:
        if raw.exists() and any(raw.rglob("*")):
            raise ValueError("expected an absent or empty raw tree")
    elif not raw.is_dir():
        raise ValueError(f"missing raw directory: {raw}")

    expected = []
    paired = set()
    for meta in raw.rglob("*.run.json"):
        base = meta.name.removesuffix(".run.json")
        if json.loads(meta.read_bytes())["run_id"] != base:
            raise ValueError(f"metadata identity differs from {meta}")
        records = [meta.with_name(base + ext) for ext in (".jsonl", ".jsonl.gz")]
        present = [p for p in records if p.is_file()]
        if len(present) != 1:
            raise ValueError(f"{meta} requires one observation file")
        expected.append(base)
        paired.update(present)
    observations = set(raw.rglob("*.jsonl")) | set(raw.rglob("*.jsonl.gz"))
    if paired != observations:
        raise ValueError(f"unpaired observations: {observations - paired}")

    exported = [row["run_id"] for row in json.loads((site / "data/history.json").read_bytes())]
    files = [p.stem for p in (site / "data/runs").glob("*.json")]
    if Counter(expected) != Counter(exported) or Counter(expected) != Counter(files):
        raise ValueError(f"expected {sorted(expected)}, history {sorted(exported)}, files {sorted(files)}")
    print(f"Verified candidate output for {len(expected)} stored runs")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("site", type=Path)
    parser.add_argument("--empty", action="store_true", help="no scan-results branch exists")
    args = parser.parse_args()
    check(args.raw, args.site, args.empty)
