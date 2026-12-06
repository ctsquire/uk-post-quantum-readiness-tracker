"""Check a downloaded raw artifact and print the only metadata path it contains."""

import json
import re
import sys
from pathlib import Path


def metadata_path(root, tag, revision, inventory):
    if not re.fullmatch(r"v[0-9][0-9A-Za-z.+-]*", tag) or not all(
        re.fullmatch("[0-9a-f]{40}", value) for value in (revision, inventory)
    ):
        raise ValueError("invalid expected source revisions")

    years = list(root.iterdir())
    if len(years) != 1:
        raise ValueError("expected one year directory")
    year = years[0]
    if year.is_symlink() or not year.is_dir() or not re.fullmatch("[0-9]{4}", year.name):
        raise ValueError("invalid year directory")
    files = list(year.iterdir())
    if len(files) != 2 or any(f.is_symlink() or not f.is_file() for f in files):
        raise ValueError("expected two regular files")
    meta = next((f for f in files if f.name.endswith(".run.json")), None)
    if meta is None:
        raise ValueError("missing run metadata")
    run_id = meta.name.removesuffix(".run.json")
    if not re.fullmatch(year.name + r"-[0-9]{2}-[0-9]{2}T[0-9]{6}Z", run_id):
        raise ValueError("invalid run filename")
    if year / (run_id + ".jsonl.gz") not in files:
        raise ValueError("missing matching compressed records")
    data = json.loads(meta.read_bytes())
    if (
        not isinstance(data, dict)
        or data.get("run_id") != run_id
        or data.get("scanner_version") != f"{tag}+{revision}"
        or data.get("org_list_commit") != inventory
    ):
        raise ValueError("candidate metadata does not match the expected run and sources")
    return meta


if __name__ == "__main__":
    root, tag, revision, inventory = sys.argv[1:]
    try:
        print(metadata_path(Path(root), tag, revision, inventory).as_posix())
    except (OSError, ValueError) as error:
        sys.exit(f"Invalid raw artifact: {error}")
