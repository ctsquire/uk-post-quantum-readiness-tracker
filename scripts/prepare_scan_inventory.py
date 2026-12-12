"""Prepare the daily collector's input from the published organisation register."""

import json
from pathlib import Path
import sys


POLICY = Path(__file__).resolve().parents[1] / "internal/orgs/reference_only.json"


def prepare(source, destination):
    reference_only = json.loads(POLICY.read_bytes())
    destination.mkdir()
    for path in source.glob("*.json"):
        sector = json.loads(path.read_text(encoding="utf-8"))
        for org in sector["organisations"]:
            rules = reference_only.get(org["id"])
            if not rules:
                continue
            org["endpoints"] = [
                entry for entry in org["endpoints"]
                if entry["host"] not in rules.get(entry["role"], [])
            ]
            if "mail_domains" in org:
                org["mail_domains"] = [
                    entry for entry in org["mail_domains"] if entry["domain"] not in rules.get("mail", [])
                ]
        (destination / path.name).write_text(json.dumps(sector), encoding="utf-8")


if __name__ == "__main__":
    prepare(Path(sys.argv[1]), Path(sys.argv[2]))
