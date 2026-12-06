"""Prepare the daily collector's input from the published organisation register."""

import json
from pathlib import Path
import sys


def prepare(source, destination):
    destination.mkdir()
    for path in source.glob("*.json"):
        sector = json.loads(path.read_text(encoding="utf-8"))
        for org in sector["organisations"]:
            if org["id"] == "monzo-bank":
                org["endpoints"] = [
                    entry for entry in org["endpoints"]
                    if (entry["role"], entry["host"]) != ("api", "openbanking.monzo.com")
                ]
                org["mail_domains"] = [
                    entry for entry in org["mail_domains"] if entry["domain"] != "monzo.com"
                ]
        (destination / path.name).write_text(json.dumps(sector), encoding="utf-8")


if __name__ == "__main__":
    prepare(Path(sys.argv[1]), Path(sys.argv[2]))
