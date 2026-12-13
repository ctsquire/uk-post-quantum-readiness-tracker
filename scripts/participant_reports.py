"""Collect optional, participant-supplied daily evidence from reviewed GitHub repositories."""

from datetime import date
from hashlib import sha256
from http.client import HTTPException, HTTPSConnection
import json
from pathlib import Path
import re
from time import monotonic
from urllib.parse import urlsplit

MAX_BYTES = 4096
TIMEOUT = 5
BUDGET = 60


def _unique(pairs):
    result = dict(pairs)
    if len(pairs) != len(result):
        raise ValueError("duplicate JSON field")
    return result


def participants(path: Path):
    rows = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_unique)
    if not isinstance(rows, list):
        raise ValueError("expected a participant list")
    keys, repos = set(), set()
    for row in rows:
        if not isinstance(row, dict) or set(row) != {"sector", "id", "repository_id", "evidence"}:
            raise ValueError("incorrect participant fields")
        sector, key, repo, evidence = (row[k] for k in ("sector", "id", "repository_id", "evidence"))
        if (not isinstance(sector, str) or not re.fullmatch(r"[a-z]+(?:-[a-z]+)*", sector)
                or not isinstance(key, str) or not key or key.strip() != key or not key.isprintable()
                or type(repo) is not int or not 0 < repo < 2**63
                or not isinstance(evidence, str) or any(c.isspace() for c in evidence)):
            raise ValueError("invalid participant registration")
        url = urlsplit(evidence)
        if url.scheme != "https" or not url.hostname or url.username is not None or url.port is not None:
            raise ValueError("expected a public HTTPS evidence link")
        if (sector, key) in keys or repo in repos:
            raise ValueError("duplicate participant or repository")
        keys.add((sector, key))
        repos.add(repo)
    return rows


def _read(repo):
    # Only the reviewed numeric ID enters the request. No token, redirects or proxy.
    conn = HTTPSConnection("api.github.com", timeout=TIMEOUT)
    try:
        conn.request("GET", f"/repositories/{repo}/contents/pqtracker.json", headers={
            "User-Agent": "uk-post-quantum-readiness-tracker",
            "Accept": "application/vnd.github.raw+json",
        })
        response = conn.getresponse()
        if response.status != 200:
            raise ValueError("participant report unavailable")
        raw = response.read(MAX_BYTES + 1)
        if len(raw) > MAX_BYTES or response.length:
            raise ValueError("oversized or incomplete participant report")
        return raw
    finally:
        conn.close()


def _observation(raw, row, day):
    data = json.loads(raw.decode("utf-8"), object_pairs_hook=_unique)
    if (not isinstance(data, dict) or set(data) != {"schema_version", "sector", "id", "date", "observation"}
            or type(data["schema_version"]) is not int or data["schema_version"] != 1
            or data["sector"] != row["sector"] or data["id"] != row["id"]
            or data["date"] != day or data["observation"] not in ("hybrid", "classical", "unknown")):
        raise ValueError("invalid or mismatched daily report")
    return data["observation"]


def collect(path: Path, day: str):
    """Return one independent result per participant, never carrying results forward."""
    if date.fromisoformat(day).isoformat() != day:
        raise ValueError("expected ISO calendar date")
    rows = participants(path)
    deadline = monotonic() + BUDGET
    results = []
    for row in rows:
        result = {k: row[k] for k in ("sector", "id", "repository_id")}
        result.update(status="unavailable", sha256=None)
        if monotonic() + TIMEOUT <= deadline:
            try:
                raw = _read(row["repository_id"])
                status = _observation(raw, row, day)
                result.update(status=status, sha256=sha256(raw).hexdigest())
            except (HTTPException, OSError, ValueError, RecursionError):
                pass  # A missing report must not block other participants.
        results.append(result)
    return results
