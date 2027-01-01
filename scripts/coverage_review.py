"""Read only approved public registers. Never use members' contact details."""

from collections import Counter, defaultdict
from datetime import date, datetime, timezone
import hashlib
from html import unescape
from http.client import HTTPException
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from urllib.error import HTTPError
from urllib.request import build_opener, HTTPRedirectHandler, Request

PRA = "https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate"
OFGEM = "https://www.ofgem.gov.uk/data/list-all-electricity-licensees-including-suppliers"
GOV = "https://www.gov.uk/api/organisations"
SOURCES = {
    "English councils": "https://www.planning.data.gov.uk/entity.json?dataset=local-authority&period=all&limit=500",
    "Scottish councils": "https://www.mygov.scot/contact-local-council",
    "Welsh councils": "https://www.gov.wales/local-authority-council-tax-contacts",
    "NI councils": "https://www.nidirect.gov.uk/contacts/local-councils-in-northern-ireland",
    "NHS trusts": "https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations?PrimaryRoleId=RO197&Status=Active&Limit=1000",
    "Scottish health": "https://www.gov.scot/publications/national-public-bodies-directory/pages/health-bodies/",
    "Welsh health": "https://www.gov.wales/nhs-wales-health-boards-and-trusts",
    "NI health": "https://www.nidirect.gov.uk/contacts/health-and-social-care-trusts",
    "Governments": GOV,
    "Banks and building societies": PRA,
    "Insurers": "https://www.bankofengland.co.uk/-/media/boe/files/prudential-regulation/authorisations/which-firms-does-the-pra-regulate/2026/insurers-list-2612.csv",
    "GB electricity": "https://www.ofgem.gov.uk/sites/default/files/2026-06/List%20of%20all%20electricity%20licensees%20including%20suppliers.pdf",
    "NI electricity": "https://www.uregni.gov.uk/electricity-licences",
    "Airlines": "https://www.caa.co.uk/commercial-industry/airlines/licensing/licence-types/airline-licence-holders/",
}
# Check the latest publication listing instead of re-reading an old file.
LISTINGS = {"Insurers": PRA, "GB electricity": OFGEM}
# Utility Regulator trading labels can differ from the legal names in the snapshot.
NI_SUPPLIERS = "d72e51aeaa7c07359dc36993dcd1ee9be2453914ed0e12fb51c4c3800a4d1621"
OFGEM_UPDATE = "2026-10-08"
REPORT = Path("coverage-review.json")
SCOTTISH_REPORT = Path("work/coverage-review-scotland.json")
SCOTTISH = ("Scottish councils", "Scottish health")
MARKER = "<!-- pqtracker:coverage:v1 -->"
END = "<!-- pqtracker:coverage:end -->"


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


class Unavailable(ValueError):
    """A response that is not the register, described without any page content."""


def browser_check(headers):
    return (headers.get("x-amzn-waf-action") or "").lower() in ("challenge", "captcha")


def describe(status, headers, size=None):
    """Record only the status, body size and a recognised AWS WAF action."""
    text = f"HTTP {int(status)}"
    if size is not None:
        text += f", {size} bytes"
    # Amazon's web firewall answers suspected bots with this header. A challenge
    # is HTTP 202, so it opens like a page. See docs/coverage-review.md.
    if browser_check(headers):
        text += ", site asked for a browser check"
    return text


def download(url):
    if (url not in {*SOURCES.values(), OFGEM}
            and not re.fullmatch(re.escape(GOV) + r"\?page=[1-9][0-9]?", url)):
        raise ValueError("unapproved register")
    request = Request(url, headers={"User-Agent": "UK-readiness-register-review/1.0"})
    with build_opener(NoRedirect).open(request, timeout=18) as response:
        data = response.read(4_000_001)
        if (response.status != 200 or browser_check(response.headers)
                or not data or len(data) > 4_000_000):
            raise Unavailable(describe(response.status, response.headers, len(data)))
        return data.decode("utf-8-sig")


def fingerprint(rows):
    return hashlib.sha256(json.dumps(sorted(rows)).encode()).hexdigest()


def government(text, fetch):
    first = json.loads(text)
    records = {}
    if not 1 <= first["pages"] <= 99:
        raise ValueError("unexpected pagination")
    for number in range(1, first["pages"] + 1):
        page = first if number == 1 else json.loads(fetch(f"{GOV}?page={number}"))
        if (page["current_page"] != number or page["pages"] != first["pages"]
                or page["total"] != first["total"]):
            raise ValueError("page mismatch")
        for org in page["results"]:
            if org["id"] in records:
                raise ValueError("duplicate GOV.UK identity")
            records[org["id"]] = org
    if len(records) != first["total"]:
        raise ValueError("partial GOV.UK directory")
    types = {"Ministerial department", "Non-ministerial department", "Devolved government"}
    return [(r["details"]["slug"], r["title"], r["format"], r["details"]["govuk_status"])
            for r in records.values() if r["format"] in types]


def labels(name, text):
    if name == "NI health":
        text = text.split("<article", 1)[1].split("<ul>", 1)[1].split("</ul>", 1)[0]
    if name == "NI electricity":
        text, _ = text.split("Supply Licences", 1)[1].split("Generation Licences", 1)
    pattern = {
        "Airlines": r"<h4[^>]*>(.*?)</h4>",
        "Scottish councils": r"<option data-id=[^>]+>(.*?)</option>",
        "Welsh councils": r"<h2>(.*?)</h2>",
        "NI councils": r'<div class="views-field views-field-title">(.*?)</div>',
        "Scottish health": r"<h3[^>]*>(.*?)</h3>",
        "Welsh health": r'<span\s+class="from-area">(.*?)</span>',
        "NI health": r"<a\s[^>]*>(.*?)</a>",
        "NI electricity": r"<a\s[^>]*>(.*?)</a>",
    }[name]
    values = [" ".join(unescape(re.sub("<[^>]*>", "", s)).split())
              for s in re.findall(pattern, text, re.S)]
    return [s for s in values if s and s not in ("Contents", "Share this page", "Contact")]


def compare(name, cohorts, text, fetch, today, all_members):
    members = [m for c in cohorts for m in c["members"]]
    expected = [m["name"] for m in members if m["status"] != "excluded"]
    if name == "English councils":
        data = json.loads(text)
        if data["count"] != len(data["entities"]) or data["links"].get("next") or data["count_is_capped"]:
            raise ValueError("partial Planning Data response")
        expected = [(m["id"], m["name"], m["status"] == "excluded") for m in members]
        observed = []
        for row in data["entities"]:
            if row["dataset"] != "local-authority":
                raise ValueError("wrong dataset")
            if row["local-authority-type"] not in {"MD", "NMD", "CTY", "UA", "CC", "LBO", "COMB", "SRA"}:
                raise ValueError("unexpected authority type")
            start, end = row["start-date"], row["end-date"]
            excluded = (row["local-authority-type"] in ("COMB", "SRA")
                        or bool(start and date.fromisoformat(start) > today)
                        or bool(end and date.fromisoformat(end) <= today))
            observed.append((f"planning:{row['entity']}", row["name"], excluded))
    elif name == "NHS trusts":
        expected = [(m["id"], m["name"].upper()) for m in all_members if m["id"].startswith("ods-")]
        expected = [(k, "VELINDRE NHS TRUST" if (k, v) == ("ods-rqf", "VELINDRE UNIVERSITY NHS TRUST") else v)
                    for k, v in expected]
        rows = json.loads(text)["Organisations"]
        if len(rows) >= 1000 or any(r["Status"] != "Active" or r["PrimaryRoleId"] != "RO197" for r in rows):
            raise ValueError("unexpected ODS page")
        observed = [("ods-" + r["OrgId"].lower(), r["Name"].upper()) for r in rows]
    elif name == "Governments":
        status = {"assessed": "live", "excluded": "closed", "pending": "exempt"}
        expected = [(m["id"].removeprefix("govuk-"), m["name"], c["scope"].removesuffix("s"), status[m["status"]])
                    for c in cohorts for m in c["members"]]
        observed = government(text, fetch)
    elif name in ("Banks and building societies", "Insurers"):
        kinds = ["insurers"] if name == "Insurers" else ["banks", "building-societies"]
        month = date.fromisoformat(cohorts[0]["as_of"]).strftime("%y%m")
        expected = [kind + "-" + month for kind in kinds]
        observed = [kind + "-" + max(re.findall(r"/" + kind + r"-list-([0-9]{4})\.csv", text))
                    for kind in kinds]
    elif name == "Airlines":
        sections = text.rsplit("Type A licence holders", 1)[1].split("Air transport licence holders", 1)[0]
        a, b = sections.split("Type B licence holders", 1)
        expected = [(m["reason"].split(".")[0], m["name"]) for m in members if m["status"] != "excluded"]
        observed = [(kind, label) for kind, section in (("Type A", a), ("Type B", b))
                    for label in labels(name, section)]
    elif name == "GB electricity":
        expected = [OFGEM_UPDATE, SOURCES[name]]
        updated = max(re.findall(r'<time datetime="([0-9-]{10})T', text))
        links = re.findall(r'href="(/sites/default/files/[^"]+\.pdf)"', text)
        if not links:
            raise ValueError("missing PDF listing")
        observed = [updated] + ["https://www.ofgem.gov.uk" + link for link in links]
    else:
        observed = labels(name, text)
        if name == "Welsh health":
            aliases = {"Velindre NHS Trust": "Velindre University NHS Trust",
                       "Public Health Wales": "Public Health Wales NHS Trust"}
            expected = [m["name"] for m in members]
            observed = sorted({aliases.get(s, s) for s in observed})
    if not observed or (name != "GB electricity" and len(observed) < len(expected) / 2):
        raise ValueError("empty or incomplete register")
    digest = fingerprint(observed)
    if name == "NI electricity":
        return dict(status="matched" if digest == NI_SUPPLIERS else "changed",
                    digest=digest, labels=sorted(observed))
    added = sorted((Counter(observed) - Counter(expected)).elements())
    removed = sorted((Counter(expected) - Counter(observed)).elements())
    return dict(status="changed" if added or removed else "matched", digest=digest,
                added=added, removed=removed)


def review(cohorts, today, fetch=download, *, names=None):
    # The separate local comparison can request a subset of the exact approved
    # sources; the scheduled report still always visits every source.
    requested = tuple(SOURCES) if names is None else tuple(names)
    if not requested or len(set(requested)) != len(requested) or not set(requested) <= set(SOURCES):
        raise ValueError("invalid register scope")
    grouped = defaultdict(list)
    for cohort in cohorts:
        grouped[cohort["source"]].append(cohort)
    members = [m for c in cohorts for m in c["members"]]
    rows = {}
    cache = {}
    for name in requested:
        source = SOURCES[name]
        groups = grouped.pop(source, [])
        dates = sorted({c["as_of"] for c in groups})
        age = (today - date.fromisoformat(dates[0])).days if dates else None
        row = rows[name] = dict(dates=dates, stale=age is not None and age > 90, status="unavailable")
        if not groups or dates[-1] > today.isoformat():
            continue
        url = LISTINGS.get(name, source)
        try:
            if url not in cache:
                cache[url] = fetch(url)
            row.update(compare(name, groups, cache[url], fetch, today, members))
        except (ValueError, KeyError, TypeError, IndexError, HTTPException, OSError) as error:
            row["error"] = type(error).__name__
            if isinstance(error, HTTPError):
                row["detail"] = describe(error.code, error.headers)
            elif isinstance(error, Unavailable):
                row["detail"] = str(error)
            elif url not in cache or isinstance(error, (OSError, HTTPException)):
                # Includes a later page of a list whose first page loaded.
                row["detail"] = f"no complete response ({type(error).__name__})"
            else:
                row["detail"] = f"{len(cache[url])} characters read, not recognised as the register"
    return dict(checked=today.isoformat(), rows=rows, skipped=sum(map(len, grouped.values())))


def scottish_review(cohorts, checked_at, fetch=download):
    """Supplementary direct evidence, never a complete hosted review or issue input."""
    if checked_at.tzinfo is None:
        raise ValueError("missing timezone")
    checked_at = checked_at.astimezone(timezone.utc)
    report = review(cohorts, checked_at.date(), fetch, names=SCOTTISH)
    del report["skipped"]  # Not a measure of coverage; only two sources were requested.
    report["kind"] = "supplementary-scottish-register-review"
    report["checked_at"] = checked_at.isoformat()
    for name in SCOTTISH:
        row = report["rows"][name]
        row["source"] = SOURCES[name]
        row["snapshot_count"] = sum(
            m["status"] != "excluded" for c in cohorts if c["source"] == SOURCES[name]
            for m in c["members"])
        if row["status"] != "unavailable":
            row["observed_count"] = row["snapshot_count"] + len(row["added"]) - len(row["removed"])
    return report


def summary(report):
    if report.get("kind") == "supplementary-scottish-register-review" or set(report["rows"]) != set(SOURCES):
        raise ValueError("incomplete report")
    lines = []
    for name in SOURCES:
        row = report["rows"][name]
        if row["status"] not in ("matched", "changed", "unavailable"):
            raise ValueError("invalid comparison")
        dates = ", ".join(date.fromisoformat(d).isoformat() for d in row["dates"])
        if row["status"] != "matched" or row["stale"]:
            stale = " (over 90 days old)" if row["stale"] else ""
            lines.append(f"- {name} · {dates or 'no snapshot'} · {row['status']}{stale}")
    return lines


def reasons(report):
    """Explain unavailable sources in the job summary. The issue keeps the finding alone."""
    return [f"- {name} · {row['detail']}" for name, row in report["rows"].items() if row.get("detail")]


def issue_change(report, issues, run):
    lines = summary(report)
    matches = [i for i in issues if not i.get("pull_request") and i["user"]["login"] == "github-actions[bot]"
               and MARKER in (i["body"] or "")]
    if len(matches) > 1:
        raise ValueError("ambiguous review issues")
    previous = matches[0] if matches else None
    if not lines and not previous:
        return None
    # The date of the run and temporary network errors do not change the finding.
    signals = [r.get("digest", "") for r in report["rows"].values() if r["status"] == "changed"]
    marker = f"<!-- findings:{fingerprint(lines + signals)} -->"
    body = "\n".join([MARKER, marker, "Review changes before updating the coverage snapshot.", "",
                      *(lines or ["No outstanding findings."]), "",
                      f"[Download the register comparison]({run})", END])
    if not previous:
        return "", dict(title="Review monthly coverage register changes", body=body)
    old = previous["body"]
    if old.count(MARKER) != 1 or old.count(END) != 1 or old.index(END) < old.index(MARKER):
        raise ValueError("invalid review markers")
    before, after = old.split(MARKER)
    block, tail = after.split(END)
    if marker in block:
        return None
    return f"/{previous['number']}", dict(body=before + body + tail, state="open" if lines else "closed")


def sync(report):
    summary(report)  # Reject incomplete or supplementary reports before any GitHub call.
    repo = os.environ["GITHUB_REPOSITORY"]
    run = f"https://github.com/{repo}/actions/runs/{os.environ['GITHUB_RUN_ID']}/attempts/{os.environ['GITHUB_RUN_ATTEMPT']}"
    path = f"repos/{repo}/issues"
    pages = json.loads(subprocess.check_output(["gh", "api", "--paginate", "--slurp",
                                               path + "?state=all&creator=github-actions%5Bbot%5D&per_page=100"]))
    change = issue_change(report, [i for page in pages for i in page], run)
    if change:
        suffix, payload = change
        subprocess.run(["gh", "api", path + suffix, "--method", "PATCH" if suffix else "POST",
                        "--input", "-", "--silent"], input=json.dumps(payload).encode(), check=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["sync"]:
        sync(json.loads(REPORT.read_bytes()))
    elif sys.argv[1:] == ["check-scottish"]:
        if os.environ.get("GITHUB_ACTIONS"):
            sys.exit("Supplementary comparison is for manual local review, not hosted jobs.")
        cohorts = [c for p in sorted(Path("data/coverage").glob("*.json"))
                   for c in json.loads(p.read_bytes())["cohorts"]]
        result = scottish_review(cohorts, datetime.now(timezone.utc))
        SCOTTISH_REPORT.parent.mkdir(exist_ok=True)
        SCOTTISH_REPORT.write_text(json.dumps(result, indent=2) + "\n", encoding="utf8")
        print("Supplementary Scottish register review (not hosted evidence)")
        for name, row in result["rows"].items():
            print(f"- {name}: {row['status']}", row.get("observed_count", "unavailable"),
                  row.get("digest", row.get("detail", "")))
        print(SCOTTISH_REPORT)
        sys.exit(int(any(row["status"] != "matched" or row["stale"] for row in result["rows"].values())))
    elif sys.argv[1:] == ["check"]:
        cohorts = [c for p in sorted(Path("data/coverage").glob("*.json"))
                   for c in json.loads(p.read_bytes())["cohorts"]]
        result = review(cohorts, datetime.now(timezone.utc).date())
        REPORT.write_text(json.dumps(result, indent=2) + "\n", encoding="utf8")
        details = reasons(result)
        lines = ["## Monthly coverage comparison", "",
                 *(summary(result) or ["No outstanding findings."]), "",
                 *(["Responses from unavailable sources", "", *details, ""] if details else []),
                 f"{result['skipped']} cohorts outside the approved feeds were skipped."]
        print("\n".join(lines))
        if "GITHUB_STEP_SUMMARY" in os.environ:
            with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf8") as out:
                out.write("\n".join(lines) + "\n")
        sys.exit(int(any(row["status"] == "unavailable" for row in result["rows"].values())))
    else:
        sys.exit("Expected check, check-scottish or sync")
