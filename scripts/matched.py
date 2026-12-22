"""Compare each scan's registered population with the same IDs across all scans."""
import argparse
import json
from pathlib import Path
import re
import subprocess


def git(repo, *args):
    return subprocess.check_output(["git", *args], cwd=repo)


def register(repo, commit):
    """Read data only. Never check out or run code from a historical commit."""
    if not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise ValueError(f"expected full register commit, got {commit!r}")
    tree = f"{commit}:data/organisations"
    members = {}
    for path in git(repo, "ls-tree", "--name-only", tree).decode().splitlines():
        if not path.endswith(".json"):
            continue
        sector = json.loads(git(repo, "show", f"{tree}/{path}"))
        for org in sector["organisations"]:
            key = org["id"]
            if not key or key in members:
                raise ValueError(f"{commit}: empty or duplicate ID {key!r}")
            members[key] = (sector["sector"], org["register"]["identifier"])
    if not members:
        raise ValueError(f"{commit}: empty assessment register")
    return members


def totals(ids, results):
    counts = dict(organisations=len(ids), level_2_or_higher=0, exact=0, minimum=0, unknown=0)
    for key in ids:
        org = results.get(key)
        if org is None or org["level"] is None:
            counts["unknown"] += 1
        else:
            counts["minimum" if org["at_least"] else "exact"] += 1
            counts["level_2_or_higher"] += int(org["level"] >= 2)
    return counts


def results_for(data, row, commit, identities, published):
    run_id = row["run_id"]
    run = json.loads((data / "runs" / f"{run_id}.json").read_bytes())
    if run["run_id"] != run_id or run["scan_org_list_commit"] != commit or run["date"] != row["date"]:
        raise ValueError(f"{run_id}: scan provenance mismatch")
    results = {}
    for org in run["organisations"]:
        key = org["id"]
        level = org["level"]
        if not key or key in results:
            raise ValueError(f"{run_id}: empty or duplicate result ID {key!r}")
        if key in identities and identities[key][0] != org["sector"]:
            raise ValueError(f"{run_id}: changed sector for {key}")
        if (type(org["at_least"]) is not bool or (level is None and org["at_least"]) or
                (level is not None and (type(level) is not int or level not in range(5)))):
            raise ValueError(f"{run_id}: invalid level for {key}")
        results[key] = org
    if published is not None and results.keys() != published.keys():
        raise ValueError(f"{run_id}: results differ from build register")
    if any(row[k] != v for k, v in totals(results, results).items()):
        raise ValueError(f"{run_id}: results differ from public index")
    return results


def build(raw, site, repo=Path(".")):
    data = site / "data"
    index = json.loads((data / "index.json").read_bytes())
    if index["schema_version"] != 1:
        raise ValueError("unsupported public index")
    scans = {}
    for path in raw.rglob("*.run.json"):
        meta = json.loads(path.read_bytes())
        key = meta["run_id"]
        if (not re.fullmatch(r"\d{4}-\d\d-\d\dT\d{6}Z", key) or
                path.name != f"{key}.run.json" or key in scans):
            raise ValueError(f"invalid or duplicate run metadata: {path}")
        scans[key] = meta["org_list_commit"]
    if [row["run_id"] for row in index["runs"]] != sorted(scans):
        raise ValueError("public index and raw metadata have different run histories")

    registers = {commit: register(repo, commit) for commit in sorted(set(scans.values()))}
    matched = set.intersection(*(set(r) for r in registers.values())) if registers else set()
    # A production build pins its own inventory, which may have changed since the last scan.
    published = None
    if index.get("org_list_commit"):
        revision = index["org_list_commit"]
        published = register(repo, revision) if revision not in registers else registers[revision]
    identities = {}
    for members in [*registers.values(), published or {}]:
        for key, identity in members.items():
            if identities.setdefault(key, identity) != identity:
                raise ValueError(f"sector or register identifier changed for {key}")

    runs = []
    previous = None
    for row in index["runs"]:
        key = row["run_id"]
        commit = scans[key]
        current = set(registers[commit])
        results = results_for(data, row, commit, identities, published)
        runs.append(dict(
            run_id=key, date=row["date"], org_list_commit=commit,
            current=totals(current, results), matched=totals(matched, results),
            missing_ids=sorted(current - results.keys()),
            added_ids=sorted(current - previous) if previous is not None else [],
            removed_ids=sorted(previous - current) if previous is not None else [],
        ))
        previous = current
    provenance = {k: index[k] for k in ("release", "build_commit", "org_list_commit", "raw_commit") if k in index}
    return dict(
        schema_version=1, **provenance,
        scope="Assessed organisations only. Current uses each scan register. Matched uses IDs in every scan register.",
        limitations="Published replay uses the build's assessment rules and service list. Missing IDs count as unknown. "
                    "Membership matching cannot hold service coverage constant.",
        registers={commit: sorted(members) for commit, members in registers.items()},
        matched_ids=sorted(matched), runs=runs,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("site", type=Path)
    args = parser.parse_args()
    result = build(args.raw, args.site)
    (args.site / "data/matched.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8", newline="\n")


if __name__ == "__main__":
    main()
