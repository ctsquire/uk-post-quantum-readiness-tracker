"""Compare a full candidate to its own collector directory before append."""
import json
import sys
from collections import Counter
from datetime import datetime
from pathlib import Path


def identity(entry):
    return entry.get("number") or f"planning:{entry['planningID']}"


def collector_entries(directory, enrolled=()):
    """The collector's exact visit list: reviewed entries, then enrolled websites.

    Enrolled entries (internal/dashboard/enrolled.json) carry their own
    namespaced member key and an evidence link. Reviewed entries must not.
    A release without enrolled.json supplies an empty list.
    """
    pairs = []
    for e in directory:
        if e.get("key") or e.get("evidence"):
            raise ValueError("reviewed directory entry has enrolment fields")
        pairs.append((identity(e), e["source"]))
    for e in enrolled:
        if not isinstance(e.get("key"), str) or not e["key"] or not e.get("evidence"):
            raise ValueError("enrolled website lacks a key or evidence")
        pairs.append((e["key"], e["source"]))
    return pairs


def verify(meta, directory, enrolled=()):
    pairs = collector_entries(directory, enrolled)
    expected = Counter(pairs)
    visits = meta.get("website_visits", [])
    recorded = Counter((v["id"], v["url"]) for v in visits)
    if meta["schema"] < 3:
        raise ValueError("pre-collection run cannot prove daily visits")
    if not expected or len({key for key, _ in pairs}) != len(pairs):
        raise ValueError("empty or duplicate collector directory")
    if recorded != expected:
        missing = sorted(k for k, _ in (expected - recorded).elements())
        extra = sorted(k for k, _ in (recorded - expected).elements())
        raise ValueError(f"missing or changed {missing}, extra or duplicate {extra}")
    start, end = (datetime.fromisoformat(meta[k]) for k in ("started_at", "finished_at"))
    conclusive = 0
    for v in visits:
        if not start <= datetime.fromisoformat(v["at"]) <= end:
            raise ValueError("stale visit")
        if type(v["connected"]) is not bool or (not v["connected"] and v.get("key_exchange")):
            raise ValueError("invalid visit outcome")
        if v["connected"] and v.get("key_exchange", "").strip():
            conclusive += 1
    return dict(expected=len(pairs), recorded=len(visits), conclusive=conclusive,
                unknown=len(visits) - conclusive)


if __name__ == "__main__":
    if len(sys.argv) not in (3, 4):
        raise SystemExit("usage: verify_visits.py RUN_META DIRECTORY [ENROLLED]")
    meta, directory, *enrolled = [json.loads(Path(p).read_bytes()) for p in sys.argv[1:]]
    print(json.dumps(verify(meta, directory, enrolled[0] if enrolled else ())))
