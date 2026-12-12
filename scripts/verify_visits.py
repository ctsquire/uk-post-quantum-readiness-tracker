"""Compare a full candidate to its own collector directory before append."""
import json
import sys
from collections import Counter
from datetime import datetime
from pathlib import Path


def identity(entry):
    return entry.get("number") or f"planning:{entry['planningID']}"


def verify(meta, directory):
    expected = Counter((identity(e), e["source"]) for e in directory)
    visits = meta.get("website_visits", [])
    recorded = Counter((v["id"], v["url"]) for v in visits)
    if meta["schema"] < 3:
        raise ValueError("pre-collection run cannot prove daily visits")
    if not expected or len({key for key, _ in expected}) != len(directory):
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
    return dict(expected=len(directory), recorded=len(visits), conclusive=conclusive,
                unknown=len(visits) - conclusive)


if __name__ == "__main__":
    meta, directory = [json.loads(Path(p).read_bytes()) for p in sys.argv[1:]]
    print(json.dumps(verify(meta, directory)))
