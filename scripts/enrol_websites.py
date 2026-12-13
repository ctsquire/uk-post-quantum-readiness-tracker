"""Enrol eligible register members' official websites for the daily HTTPS visit.

Only members of the reviewed data/daily lists are considered. A website is
enrolled only when a public source links the member's own identifier to an
official website. Nothing is matched by name, brand or parent company.

    python3 -B -m scripts.enrol_websites            # fetch sources and rewrite outputs
    python3 -B -m scripts.enrol_websites --check    # fail if outputs are stale (offline)

The FCA register needs FCA_API_EMAIL and FCA_API_KEY in the environment. They
are sent only as request headers. Without them the FCA source is skipped and
existing insurance entries are kept.
"""

import argparse
from collections import Counter, defaultdict
from datetime import date
import gzip
import hashlib
from http.client import HTTPException
import ipaddress
import json
import os
from pathlib import Path
import re
import sys
import time
from urllib.error import HTTPError
from urllib.parse import urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener, urlopen

from scripts import daily_membership

ROOT = Path(__file__).resolve().parents[1]
DAILY = ROOT / "data/daily"
ENROLMENT = ROOT / "data/enrolment"
ENROLLED = ROOT / "internal/dashboard/enrolled.json"
DIRECTORY = ROOT / "internal/dashboard/directory.json"
AGENT = ("uk-post-quantum-readiness-tracker-enrolment/1 "
         "(+https://github.com/ctsquire/uk-post-quantum-readiness-tracker)")
WIKIDATA = "https://query.wikidata.org/sparql"
PLANNING = "https://www.planning.data.gov.uk/entity.json?dataset=local-authority&limit=500"
FCA = "https://register.fca.org.uk/services/V0.1"
# Public register search for one firm reference number. The API itself needs a key.
FCA_REGISTER = "https://register.fca.org.uk/s/search?q={frn}&type=Companies"
FCA_INTERVAL = 0.25  # 40 requests per 10 seconds, under the published limit of 50.
FCA_BLOCKED = 61     # HTTP 429 blocks requests for one minute.
FCA_STREAK = 5       # consecutive failed lookups before the register counts as unavailable.

# Sectors with full assessments keep them. They are not enrolled here.
MEASURED = {"banks-and-building-societies", "central-government", "nhs-trusts"}
COMPANY = re.compile(r"(?:[A-Z]{2}|[0-9]{2})[0-9]{6}")
UKPRN = re.compile(r"1[0-9]{7}")
GSS = re.compile(r"[A-Z][0-9]{8}")
PLANNING_KEY = re.compile(r"planning:[1-9][0-9]*")
PRA_KEY = re.compile(r"pra-([1-9][0-9]*)")
PROPERTIES = {"company": "P2622", "ukprn": "P4971", "gss": "P836"}

# Hosts run for many customers or by publishers say nothing about the member's
# own TLS service. Refuse the host and any subdomain.
REFUSED = (
    "facebook.com", "twitter.com", "x.com", "linkedin.com", "instagram.com",
    "youtube.com", "tiktok.com", "wikipedia.org", "wikidata.org", "wikimedia.org",
    "google.com", "goo.gl", "blogspot.com", "wordpress.com", "wixsite.com",
    "weebly.com", "squarespace.com", "github.io", "github.com", "medium.com",
    "company-information.service.gov.uk", "find-and-update.company-information.service.gov.uk",
    "web.archive.org", "archive.org", "bit.ly",
)


def lookup(sector, key):
    """Return (source scheme, source value, directory key) or None when no source applies."""
    if sector in MEASURED:
        return None
    if sector == "local-government":
        if PLANNING_KEY.fullmatch(key):
            return "planning", key, key
        if key.startswith("gss:") and GSS.fullmatch(key[4:]):
            return "gss", key[4:], key
        return None
    if sector == "education":
        return ("ukprn", key, "ukprn:" + key) if UKPRN.fullmatch(key) else None
    if sector == "insurance":
        frn = PRA_KEY.fullmatch(key)
        return ("fca", frn.group(1), key) if frn else None
    if sector in daily_membership.COMPANY_SECTORS and COMPANY.fullmatch(key):
        return "company", key, key
    return None


def origin(url):
    """Normalise a published website to the HTTPS origin visited, or None if refused."""
    try:
        parts = urlsplit(url.strip())
        host = (parts.hostname or "").rstrip(".").lower()
        port = parts.port
    except ValueError:
        return None
    if parts.scheme not in ("http", "https") or parts.username or parts.password:
        return None
    if port not in (None, 80, 443) or "." not in host:
        return None
    try:
        ipaddress.ip_address(host)
        return None
    except ValueError:
        pass
    try:
        host = host.encode("idna").decode("ascii")
    except UnicodeError:
        return None
    if not re.fullmatch(r"[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+", host):
        return None
    if any(host == d or host.endswith("." + d) for d in REFUSED):
        return None
    return f"https://{host}/"


def bare(host_url):
    host = urlsplit(host_url).hostname
    return host[4:] if host.startswith("www.") else host


def choose(urls):
    """One origin per member. Variants differing only by www. are the same site."""
    origins = {o for o in map(origin, urls) if o}
    if not origins:
        return None, "refused" if urls else "no_source"
    if len({bare(o) for o in origins}) > 1:
        return None, "ambiguous"
    return sorted(origins, key=lambda o: (not urlsplit(o).hostname.startswith("www."), o))[0], "ok"


def members(folder=DAILY):
    """Read each reviewed list and check it against the index digest."""
    index = json.loads((folder / "index.json").read_bytes())
    lists = {}
    for sector, meta in sorted(index.items()):
        files = list(folder.glob(sector + ".txt*"))
        if len(files) != 1:
            raise ValueError(f"{sector}: expected one member list")
        data = files[0].read_bytes()
        if files[0].suffix == ".gz":
            data = gzip.decompress(data)
        data = data.replace(b"\r\n", b"\n")
        if hashlib.sha256(data).hexdigest() != meta["sha256"]:
            raise ValueError(f"{sector}: digest mismatch")
        lists[sector] = data.decode("ascii").splitlines()
        if len(lists[sector]) != meta["members"]:
            raise ValueError(f"{sector}: member count mismatch")
    return lists


def reviewed_keys():
    entries = json.loads(DIRECTORY.read_bytes())
    keys = set()
    for e in entries:
        if e["sector"] == "local-government" and e.get("planningID"):
            keys.add(f"planning:{e['planningID']}")
        elif e.get("number"):
            keys.add(e["number"])
    return keys


def opt_outs(path=ENROLMENT / "opt-out.txt"):
    """Read mandatory withdrawals. Malformed rules must not silently lose protection."""
    hosts, keys = set(), set()
    for number, raw in enumerate(path.read_text(encoding="utf-8-sig").splitlines(), 1):
        item = raw.partition("#")[0].strip().lower()
        if not item:
            continue
        if "." in item:
            host = item.removesuffix(".").removeprefix("www.")
            if "." in host and all(re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", label)
                                   for label in host.split(".")):
                hosts.add(host)
                continue
        elif COMPANY.fullmatch(item.upper()):
            keys.add(item.upper())
            continue
        elif item.startswith("ukprn:") and UKPRN.fullmatch(item[6:]):
            keys.add(item)
            continue
        elif item.startswith("gss:") and GSS.fullmatch(item[4:].upper()):
            keys.add("gss:" + item[4:].upper())
            continue
        elif PLANNING_KEY.fullmatch(item) or PRA_KEY.fullmatch(item):
            keys.add(item)
            continue
        raise ValueError(f"invalid website opt-out on line {number}")
    return hosts, keys


def key_opted_out(entry_key, keys):
    # Education lists use the bare number. Stored entries use a namespace.
    return entry_key in keys or entry_key.removeprefix("ukprn:") in keys


def build(lists, sources, reviewed, opted, checked, skipped=None, previous=()):
    """Pure enrolment step. sources maps (scheme, value) to [{url, name, evidence}].

    skipped maps a scheme whose source could not be read this run to the reason.
    Members under that scheme keep their entry from previous (the committed
    list) and are otherwise counted as not checked."""
    hosts_out, keys_out = opted
    skipped = skipped or {}
    previous = {e["key"]: e for e in previous}
    enrolled, summary = {}, {}
    for sector in sorted(lists):
        counts = Counter()
        methods = set()
        for key in lists[sector]:
            rule = lookup(sector, key)
            if rule is None:
                counts["no_source_rule"] += 1
                continue
            scheme, value, entry_key = rule
            methods.add(scheme)
            if entry_key in reviewed or (sector, key) in daily_membership.VISIT_KEYS:
                counts["reviewed_links"] += 1
                continue
            if key_opted_out(entry_key, keys_out):
                counts["opted_out"] += 1
                continue
            old = None
            if scheme in skipped:
                old = previous.get(entry_key)
                if not old or old.get("sector") != sector or origin(old.get("source", "")) != old.get("source"):
                    counts["not_checked"] += 1
                    continue
                url = old["source"]
            else:
                rows = sources.get((scheme, value), [])
                url, state = choose([r["url"] for r in rows])
                if state != "ok":
                    counts[state] += 1
                    continue
            if bare(url) in hosts_out:
                counts["opted_out"] += 1
                continue
            counts["enrolled_memberships"] += 1
            if entry_key in enrolled:
                continue  # Shared membership: one directory entry, counted in each sector.
            if old:  # Kept unchanged, with the date it was last confirmed.
                enrolled[entry_key] = {k: old[k] for k in ("sector", "key", "name", "source", "evidence", "checked")}
                continue
            row = sorted((r for r in rows if origin(r["url"]) and bare(origin(r["url"])) == bare(url)),
                         key=lambda r: r["evidence"])[0]
            enrolled[entry_key] = {
                "sector": sector, "key": entry_key, "name": row["name"].strip() or entry_key,
                "source": url, "evidence": row["evidence"], "checked": checked,
            }
        summary[sector] = {"members": len(lists[sector]), "method": "+".join(sorted(methods)) or "none",
                           **{k: counts[k] for k in ("enrolled_memberships", "reviewed_links", "ambiguous", "refused",
                                                     "opted_out", "no_source", "no_source_rule")}}
        reasons = sorted({skipped[m] for m in methods if m in skipped})
        if reasons:
            summary[sector].update(status="skipped: " + "; ".join(reasons), not_checked=counts["not_checked"])
    entries = sorted(enrolled.values(), key=lambda e: (e["sector"], e["key"]))
    primary = Counter(e["sector"] for e in entries)
    for sector in summary:
        summary[sector]["primary_entries"] = primary[sector]
    shared = Counter(e["source"] for e in entries)
    for e in entries:
        if shared[e["source"]] > 1:
            e["shared"] = True
    return entries, summary


def _get(url, accept, attempts=3):
    for attempt in range(attempts):
        try:
            with urlopen(Request(url, headers={"User-Agent": AGENT, "Accept": accept}), timeout=120) as r:
                return r.read()
        except OSError:
            if attempt == attempts - 1:
                raise
            time.sleep(10 * (attempt + 1))
    raise AssertionError


def _sparql(query, accept="text/csv"):
    return _get(WIKIDATA + "?" + urlencode({"query": query}), accept)


def wikidata(scheme):
    """Exact identifier to official website rows. A stream cut off by a query
    timeout is not valid JSON, so it is retried rather than used. The separate
    count can differ by a row or two between query plans, so it only guards
    against a materially short result."""
    prop = PROPERTIES[scheme]
    where = f"?i wdt:{prop} ?n ; wdt:P856 ?w ."
    for _ in range(4):
        try:
            total = int(json.loads(_sparql(f"SELECT (COUNT(*) AS ?c) WHERE {{ {where} }}",
                                           "application/sparql-results+json"))
                        ["results"]["bindings"][0]["c"]["value"])
            rows = json.loads(_sparql(f"SELECT ?i ?n ?w WHERE {{ {where} }}",
                                      "application/sparql-results+json"))["results"]["bindings"]
        except ValueError:
            rows, total = [], 1
        if rows and len(rows) >= total * 0.99 and all(
                r["i"]["value"].startswith("http://www.wikidata.org/entity/Q") for r in rows):
            break
        time.sleep(30)
    else:
        raise RuntimeError(f"Wikidata {prop}: incomplete result")
    found = defaultdict(list)
    for r in rows:
        item = r["i"]["value"].rsplit("/", 1)[1]
        found[(scheme, r["n"]["value"].strip())].append(
            {"url": r["w"]["value"], "name": "", "evidence": f"https://www.wikidata.org/wiki/{item}"})
    return found


def wikidata_names(entries):
    """Fill English labels for enrolled Wikidata items, 50 per request."""
    prefix = "https://www.wikidata.org/wiki/"
    items = sorted({e["evidence"][len(prefix):] for e in entries if e["evidence"].startswith(prefix)})
    labels = {}
    for i in range(0, len(items), 50):
        query = urlencode({"action": "wbgetentities", "ids": "|".join(items[i:i + 50]),
                           "props": "labels", "languages": "en", "format": "json"})
        data = json.loads(_get("https://www.wikidata.org/w/api.php?" + query, "application/json"))
        for item, entity in data["entities"].items():
            label = entity.get("labels", {}).get("en", {}).get("value", "").strip()
            if label:
                labels[item] = label
    for e in entries:
        if e["evidence"].startswith(prefix):
            e["name"] = labels.get(e["evidence"][len(prefix):], e["key"])


def planning():
    entities, url, total = [], PLANNING, None
    while url:
        data = json.loads(_get(url, "application/json"))
        if data.get("count_is_capped"):
            raise RuntimeError("Planning Data local-authority count is capped")
        total = data["count"] if total is None else total
        entities += data["entities"]
        url = (data.get("links") or {}).get("next")
        if url and not url.startswith("https://www.planning.data.gov.uk/"):
            raise RuntimeError("unexpected Planning Data pagination link")
    if len(entities) != total or len({e["entity"] for e in entities}) != total:
        raise RuntimeError("Planning Data local-authority result is incomplete")
    found = defaultdict(list)
    for e in entities:
        if e.get("organisation-entity") and e.get("website") and not e.get("end-date"):
            found[("planning", f"planning:{e['organisation-entity']}")].append(
                {"url": e["website"], "name": e["name"],
                 "evidence": f"https://www.planning.data.gov.uk/entity/{e['entity']}"})
    return found


class FcaUnavailable(Exception):
    """The register refused the credentials or kept failing. Messages never carry credentials."""


def fca_credentials(env=None):
    """Return ((email, key), None) or (None, reason). Values are never echoed."""
    env = os.environ if env is None else env
    email, key = env.get("FCA_API_EMAIL", "").strip(" "), env.get("FCA_API_KEY", "").strip(" ")
    if not email or not key:
        return None, "no FCA credentials"
    if not all(re.fullmatch(r"[\x21-\x7e]+", v) for v in (email, key)):
        return None, "FCA credentials are not plain printable text"
    return (email, key), None


class _NoFcaRedirects(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


_FCA_OPENER = build_opener(_NoFcaRedirects())


def _fca_request(url, headers):
    """One GET. Returns (HTTP status, body), or (None, b"") when no response arrived.
    Exceptions are reduced to a status so no message can carry a header value."""
    if not url.startswith(FCA + "/"):
        raise FcaUnavailable("Unexpected FCA endpoint")
    try:
        request = Request(url)
        for name, value in headers.items():
            request.add_unredirected_header(name, value)
        with _FCA_OPENER.open(request, timeout=60) as r:
            return r.status, r.read()
    except HTTPError as e:
        e.close()
        return e.code, b""
    except (OSError, HTTPException, ValueError):
        return None, b""


class FcaRegister:
    """Paced client for the FCA Financial Services Register API."""

    def __init__(self, credentials):
        email, key = credentials
        self._headers = {"User-Agent": AGENT, "Accept": "application/json",
                         "X-AUTH-EMAIL": email, "X-AUTH-KEY": key}
        self._next = 0.0
        self._streak = 0

    def __repr__(self):
        return "FcaRegister()"

    def data(self, path, attempts=4):
        """The response's Data list, or None when the register gives no usable answer.
        HTTP 429, server errors and dropped connections are retried with backoff."""
        for attempt in range(attempts):
            wait = self._next - time.monotonic()
            if wait > 0:
                time.sleep(wait)
            status, body = _fca_request(FCA + path, self._headers)
            self._next = time.monotonic() + FCA_INTERVAL
            if status in (401, 403):
                raise FcaUnavailable("FCA register rejected the credentials")
            if status == 429 or status is None or status >= 500:
                if attempt < attempts - 1:
                    time.sleep(FCA_BLOCKED if status == 429 else 5 * 2 ** attempt)
                continue
            if 300 <= status < 400:
                raise FcaUnavailable("FCA register redirected the request")
            if status != 200:
                return None
            try:
                doc = json.loads(body)
            except (ValueError, RecursionError):
                break
            rows = doc.get("Data") if isinstance(doc, dict) else None
            if isinstance(rows, list) and all(isinstance(r, dict) for r in rows):
                self._streak = 0
                return rows
            break
        # A maintenance page can return HTTP 200. Only usable data proves recovery.
        self._streak += 1
        if self._streak >= FCA_STREAK:
            raise FcaUnavailable("FCA register unavailable")
        return None


def _same_firm(row, frn):
    """A row that names a register resource must name this firm reference number."""
    link = str(row.get("URL") or "")
    number = str(row.get("FRN") or "").strip()
    return (not link or f"/Firm/{frn}/" in link + "/") and (not number or number == frn)


def fca(frns, credentials):
    """Firm reference number to the website of the firm's principal place of
    business. The firm's name comes from its register details."""
    register = FcaRegister(credentials)
    found = defaultdict(list)
    for frn in sorted(set(frns), key=int):
        sites = []
        for row in register.data(f"/Firm/{frn}/Address") or []:
            if (str(row.get("Address Type") or "").strip().lower() == "principal place of business"
                    and _same_firm(row, frn)):
                for site in re.split(r"[\s,;]+", str(row.get("Website Address") or "").strip()):
                    if site:
                        sites.append(site if "://" in site else "https://" + site)
        if not sites:
            continue
        details = [r for r in register.data(f"/Firm/{frn}") or [] if _same_firm(r, frn)]
        name = str(details[0].get("Organisation Name") or "").strip() if details else ""
        found[("fca", frn)] = [{"url": s, "name": name, "evidence": FCA_REGISTER.format(frn=frn)}
                               for s in sites]
    return found


def fca_sources(frns, env=None):
    """Return (sources, None) or ({}, reason) when the FCA source is skipped."""
    credentials, reason = fca_credentials(env)
    if credentials is None:
        return {}, reason
    try:
        return fca(frns, credentials), None
    except FcaUnavailable as e:
        return {}, str(e)


def fetch(lists, env=None):
    """Read every source. Returns (sources, skipped schemes with the reason)."""
    sources, skipped = {}, {}
    sources.update(planning())
    for scheme in PROPERTIES:
        sources.update(wikidata(scheme))
    frns = [rule[1] for key in lists.get("insurance", []) if ("insurance", key) not in daily_membership.VISIT_KEYS
            for rule in [lookup("insurance", key)] if rule and rule[0] == "fca"]
    found, reason = fca_sources(frns, env)
    sources.update(found)
    if reason:
        skipped["fca"] = reason
    return sources, skipped


def keep_dates(entries, report, old_entries, old_report):
    """Keep earlier dates where nothing else changed, so an unchanged week
    produces no diff and a proposal shows only real link changes.

    An entry's checked date is when its current link and evidence were first
    found; the summary's is when its figures last changed.
    """
    def link(e):
        return e["sector"], e["key"], e["source"], e["evidence"]

    def figures(r):
        return {k: v for k, v in r.items() if k != "checked"}

    before = {link(e): e["checked"] for e in old_entries}
    entries = [dict(e, checked=before.get(link(e), e["checked"])) for e in entries]
    if old_report.get("checked") and figures(report) == figures(old_report):
        # Keep the committed document as it is, key order included, so a
        # quiet week leaves the file byte-for-byte unchanged.
        report = old_report
    return entries, report


def totals(entries, sectors):
    """Three different units. Never present one as another, or any as observed visits.

    entries: distinct directory entries (one per member key, listed under one sector).
    distinct_urls: origins actually requested; group companies can share one.
    enrolled_memberships: sector memberships linked, counting a key in each of its sectors.
    """
    return {"entries": len(entries), "distinct_urls": len({e["source"] for e in entries}),
            "enrolled_memberships": sum(v["enrolled_memberships"] for v in sectors.values())}


def dump(doc):
    return json.dumps(doc, indent=1, ensure_ascii=False) + "\n"


EVIDENCE = re.compile(r"https://www\.wikidata\.org/wiki/Q[1-9][0-9]*|https://www\.planning\.data\.gov\.uk/entity/[1-9][0-9]*")
HELD_BACK = ("ambiguous", "refused", "opted_out", "no_source")


def valid_evidence(rule, evidence):
    scheme, value = rule
    if scheme == "fca":
        return evidence == FCA_REGISTER.format(frn=value)
    planning = "https://www.planning.data.gov.uk/entity/"
    return bool(EVIDENCE.fullmatch(evidence)) and (scheme == "planning") == evidence.startswith(planning)


def check(lists, opted, entries=None, report=None):
    """Offline: rebuild the enrolment from the committed entries as the only
    source, and require the same entries and summary.

    The rebuild applies every rule the refresh applies (membership, primary
    sector, reviewed and VISIT_KEYS exclusions, opt-outs, refused hosts), so a
    hand edit that breaks one fails here. Counts that depend on what the
    sources held (ambiguous, refused, opted out by host, no website) cannot be
    recomputed offline; their total must still match, and every sector's
    counts must add up to its members.
    """
    entries = json.loads(ENROLLED.read_bytes()) if entries is None else entries
    report = json.loads((ENROLMENT / "summary.json").read_bytes()) if report is None else report
    rules = {}
    for sector in lists:
        for key in lists[sector]:
            rule = lookup(sector, key)
            if rule:
                rules[rule[2]] = rule[:2]
    sources = defaultdict(list)
    for e in entries:
        if (e["key"] not in rules or origin(e["source"]) != e["source"]
                or not valid_evidence(rules[e["key"]], e.get("evidence", ""))):
            raise SystemExit(f"enrolled entry outside membership or invalid: {e['key']}")
        if key_opted_out(e["key"], opted[1]) or bare(e["source"]) in opted[0]:
            raise SystemExit(f"opted-out entry still enrolled: {e['key']}")
        sources[rules[e["key"]]].append({"url": e["source"], "name": e["name"], "evidence": e["evidence"]})
    skipped = {}
    if "insurance" in lists:
        source = report.get("sources", {}).get("fca-register")
        if not source:
            raise SystemExit("missing FCA source in insurance summary")
        if source.startswith("skipped: "):
            skipped["fca"] = source.removeprefix("skipped: ")
    rebuilt, summary = build(lists, sources, reviewed_keys(), opted, "", skipped, entries)
    fields = ("sector", "key", "source", "evidence", "shared")
    if [{f: e.get(f) for f in fields} for e in rebuilt] != [{f: e.get(f) for f in fields} for e in entries]:
        raise SystemExit("enrolled.json differs from a rebuild under the enrolment rules "
                         "(sector, reviewed or VISIT_KEYS overlap, duplicate, opt-out or order)")
    sectors = report.get("sectors", {})
    if set(sectors) != set(lists):
        raise SystemExit("enrolment summary does not match the member lists")
    for sector, got in sectors.items():
        want = summary[sector]
        if "status" in want:
            # Removed hosts are absent from the offline input. Their members
            # rebuild as not_checked, while key withdrawals remain visible.
            unchecked = got.get("not_checked")
            if opted[0] and type(unchecked) is int and 0 <= unchecked <= want["not_checked"]:
                removed = want["not_checked"] - unchecked
                want = dict(want, opted_out=want["opted_out"] + removed, not_checked=unchecked)
            if got != want:
                raise SystemExit(f"skipped {sector} summary does not match the retained entries")
        elif "status" in got or "not_checked" in got:
            raise SystemExit(f"{sector} summary disagrees with source status")
        exact = ("members", "method", "enrolled_memberships", "primary_entries", "reviewed_links", "no_source_rule")
        if (any(got.get(k) != want[k] for k in exact)
                or sum(got.get(k, 0) for k in HELD_BACK) != sum(want[k] for k in HELD_BACK)
                or any(not isinstance(got.get(k), int) or got[k] < 0 for k in HELD_BACK)):
            raise SystemExit(f"enrolment summary for {sector} does not match enrolled.json")
    expected = totals(entries, summary)
    if {k: report.get(k) for k in expected} != expected:
        raise SystemExit("enrolment summary totals do not match enrolled.json")
    print(f"ok: {expected['entries']} enrolled entries, {expected['distinct_urls']} distinct URLs, "
          f"{expected['enrolled_memberships']} sector memberships (no visits are implied)")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--check", action="store_true", help="offline: verify outputs match the member lists")
    args = parser.parse_args(argv)
    hosts_out, keys_out = opt_outs()
    lists = members()
    if args.check:
        check(lists, (hosts_out, keys_out))
        return
    checked = date.today().isoformat()
    previous = json.loads(ENROLLED.read_bytes()) if ENROLLED.exists() else []
    sources, skipped = fetch(lists)
    entries, summary = build(lists, sources, reviewed_keys(), (hosts_out, keys_out), checked, skipped, previous)
    wikidata_names(entries)
    report = {"checked": checked, "sources": {
        "planning-data": PLANNING,
        "wikidata": {scheme: f"{WIKIDATA} ({prop} with P856)" for scheme, prop in PROPERTIES.items()},
        "fca-register": (f"skipped: {skipped['fca']}" if "fca" in skipped else
                         f"{FCA}/Firm/{{FRN}}/Address (Website Address, principal place of business)"),
    }, **totals(entries, summary), "sectors": summary}
    summary_path = ENROLMENT / "summary.json"
    entries, report = keep_dates(entries, report, previous,
                                 json.loads(summary_path.read_bytes()) if summary_path.exists() else {})
    ENROLLED.write_text(dump(entries), encoding="utf8", newline="\n")
    ENROLMENT.mkdir(exist_ok=True)
    summary_path.write_text(dump(report), encoding="utf8", newline="\n")
    t = report
    print(f"{t['entries']} entries, {t['distinct_urls']} distinct URLs, {t['enrolled_memberships']} memberships")
    for sector, s in summary.items():
        print(f"  {sector:30} {s['enrolled_memberships']:6} of {s['members']:7} memberships "
              f"({s['primary_entries']} entries, {s['method']})"
              + (f" {s['status']}" if "status" in s else ""))


if __name__ == "__main__":
    sys.exit(main())
