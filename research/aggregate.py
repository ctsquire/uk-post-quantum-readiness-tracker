#!/usr/bin/env python3
"""Summarise certificate observations in a tracker JSONL scan on stdin."""
import collections
import json
import sys


def aggregate(lines):
    counts = collections.Counter()
    records = 0
    missing_certs = 0
    run_ids = set()
    for line in lines:
        if not line.strip():
            continue
        record = json.loads(line)
        records += 1
        run_ids.add(record.get("run_id"))
        certs = record.get("certs") or []
        if not certs:
            missing_certs += 1
        for cert in certs:
            position = cert.get("position")
            label = "leaf" if position == 0 else "chain" if isinstance(position, int) and position > 0 else "unknown"
            key = (cert.get("key_algorithm") or "unknown", cert.get("key_bits"), cert.get("curve") or None, label)
            counts[key] += 1
    if len(run_ids) != 1 or None in run_ids:
        raise ValueError("input must contain exactly one identified scan run")
    return {"run_id": next(iter(run_ids)), "records": records, "records_without_certificates": missing_certs,
            "count_unit": "certificate observations, including repeated certificates across records and chains",
            "counts": [{"key_algorithm": a, "key_bits": b, "curve": c, "position": p, "count": n}
                       for (a, b, c, p), n in sorted(counts.items(), key=lambda item: tuple(str(v) for v in item[0]))]}


if __name__ == "__main__":
    json.dump(aggregate(sys.stdin), sys.stdout, indent=2)
    print()
