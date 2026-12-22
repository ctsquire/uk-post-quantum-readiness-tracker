"""Verify that the candidate build rendered every run in the pinned raw tree."""
import argparse
import csv
import gzip
import html
import json
import math
import re
from collections import Counter
from datetime import date, datetime, timezone
from pathlib import Path


def check_export(records, meta, base, summary, organisations):
    count = 0
    hosts = set()
    opener = gzip.open if records.suffix == ".gz" else open
    with opener(records, "rb") as stream:
        for line in stream:
            if not line.strip():
                continue
            observation = json.loads(line)
            if observation["run_id"] != base or observation["schema"] != meta["schema"]:
                raise ValueError(f"{records}: observation identity or schema differs from metadata")
            count += 1
            if observation["role"] != "mail":
                hosts.add(observation["host"])
    if count != meta["endpoints"]:
        raise ValueError(f"{records}: expected {meta['endpoints']} observations, found {count}")
    result = json.loads(summary.read_bytes())
    if result.get("run_id") != base:
        raise ValueError(f"{summary}: missing or incorrect run identity")
    if result.get("website_visits", []) != meta.get("website_visits", []):
        raise ValueError(f"{summary}: website_visits differ from run metadata")
    if result["web_hosts"]["total"] != len(hosts):
        raise ValueError(f"{summary}: web host count differs from observations")
    if Counter(org["id"] for org in result["organisations"]) != organisations:
        raise ValueError(f"{summary}: assessed organisations differ from the selected register")


def visit_status(visit):
    if visit is None:
        return "missing"
    if not visit["connected"] or not visit.get("key_exchange", "").strip():
        return "unknown"
    if visit["key_exchange"] in {"X25519MLKEM768", "SecP256r1MLKEM768", "SecP384r1MLKEM1024"}:
        return "hybrid"
    return "non_hybrid"


def check_pages(site, entries):
    """Compare the actual human-readable rows with the reconciled data."""
    labels = {"hybrid": "Hybrid key exchange observed",
              "non_hybrid": "Hybrid key exchange not observed on this visit",
              "missing": "No visit recorded for this run"}
    for sector in {e["sector"] for e in entries}:
        page = (site / "sector" / (sector + ".html")).read_text(encoding="utf-8")
        sections = re.findall(r'<section class="entry">(.*?)</section>', page, re.S)
        members = [e for e in entries if e["sector"] == sector]
        if len(sections) != len(members):
            raise ValueError(f"incorrect rendered directory for {sector}")
        for entry in members:
            matches = [s for s in sections if f"<h2>{entry['name']}</h2>" in html.unescape(s)
                       and f'href="{entry["source"]}"' in html.unescape(s)]
            if len(matches) != 1:
                raise ValueError(f"incorrect rendered identity for {entry['id']}")
            rows = re.findall(r'<tr><th scope="row">(.*?)</tr>', matches[0], re.S)
            for row, record in zip(rows, entry["history"], strict=True):
                visit = record["visit"] or {}
                label = labels.get(record["status"])
                if record["status"] == "unknown":
                    label = "Unknown · " + ("Key exchange unavailable" if visit["connected"] else "Could not connect")
                if (f'>{record["run_id"]}</a>' not in row or
                        f"<td>{label}</td><td>{visit.get('key_exchange') or '—'}</td>" not in html.unescape(row)):
                    raise ValueError(f"incorrect rendered outcome for {entry['id']}")


def comparison(orgs):
    """Reconstruct paired outcomes from the published individual assessments."""
    website = dict(yes=0, no=0, unknown=0)
    mail = website.copy()
    both_hosts = set()
    counts = dict(total=len(orgs), paired=0, both=0, website_only=0, mail_only=0,
                  neither=0, no_mail=0, inconclusive=0, both_all_mail=0)
    outcomes = {("yes", "yes"): "both", ("yes", "no"): "website_only",
                ("no", "yes"): "mail_only", ("no", "no"): "neither"}
    for org in orgs:
        web = org["coverage"]["website_pq"]
        website[web] += 1
        if not org["coverage"]["has_mail_listed"]:
            counts["no_mail"] += 1
            continue
        # Keep the missing-domain placeholders. Only an all-negative set settles "no".
        states = {e["pq"] for e in org["endpoints"] if e["role"] == "mail"}
        mx = "yes" if "yes" in states else "no" if states == {"no"} else "unknown"
        mail[mx] += 1
        outcome = outcomes.get((web, mx), "inconclusive")
        counts[outcome] += 1
        counts["paired"] += outcome != "inconclusive"
        if outcome == "both":
            counts["both_all_mail"] += states == {"yes"}
            main = next(e for e in reversed(org["endpoints"]) if e["role"] == "website")
            both_hosts.add(main["host"].strip().removesuffix(".").lower())
    return dict(counts, website=website, mail=mail), len(both_hosts)


SCAN_FIELDS = ("run_id", "date", "finished_at", "scanner_version", "scan_org_list_commit")
BUILD_FIELDS = ("release", "build_commit", "org_list_commit", "raw_commit")
RESEARCH_FIELDS = ("method_version", *SCAN_FIELDS, *BUILD_FIELDS, "total", "paired", "both",
                   "website_only", "mail_only", "neither", "no_mail", "inconclusive", "both_all_mail",
                   "website_yes", "website_no", "website_unknown", "mail_yes", "mail_no", "mail_unknown")


def research_rows(site, build, run_ids):
    """The publisher also replays releases that predate the research page."""
    page = site / "research.html"
    report = site / "data/research.json"
    table = site / "data/research.csv"
    linked = 'href="research.html"' in (site / "index.html").read_text(encoding="utf-8")
    if not linked and not any(p.exists() for p in (page, report, table)):
        return None
    if not linked or not all(p.is_file() for p in (page, report, table)):
        raise ValueError("incomplete research publication")
    doc = json.loads(report.read_bytes())
    if doc["method_version"] != "1" or doc["build"] != build:
        raise ValueError("research method or build provenance mismatch")
    with table.open(newline="", encoding="utf-8") as stream:
        reader = csv.DictReader(stream)
        if reader.fieldnames != list(RESEARCH_FIELDS):
            raise ValueError("incorrect research CSV header")
        rows = list(reader)
    for history in (doc["runs"], rows):
        if [r["run_id"] for r in history] != run_ids:
            raise ValueError("research history differs from published runs")
    return list(zip(doc["runs"], rows, strict=True))


def check_services(row):
    """Check host denominators and changes before publishing a replay."""
    ident = row["run_id"]
    protocols = ["HTTPS", "SMTP"]
    if [s["protocol"] for s in row["services"]] != protocols:
        raise ValueError(f"incomplete research services for {ident}")
    for service in row["services"]:
        hosts = service["hosts"]
        total = sum(hosts.values())
        providers = sorted((p["hosts"]["yes"] for p in service["providers"]), reverse=True)
        named = sum(providers)
        hhi = service["hhi"]
        if (named != service["attributed"] or named != service["positive_cdn"] + service["positive_hosted"]
                or named + service["positive_unattributed"] + service["positive_own"] != hosts["yes"]
                or service["top_one"] != sum(providers[:1]) or service["top_three"] != sum(providers[:3])
                or (hhi is None) != (named == 0)
                or named and not math.isclose(hhi, sum((100 * n / named) ** 2 for n in providers))):
            raise ValueError(f"inconsistent provider concentration for {ident}")
        groups = service["algorithms"]
        if ([g["group"] for g in groups] != ["X25519MLKEM768", "SecP256r1MLKEM768", "SecP384r1MLKEM1024"]
                or any(sum(g["targeted"].values()) != total for g in groups)
                or sum(g["negotiated"] for g in groups) + service["baseline_unknown"] + service["baseline_other"] != total):
            raise ValueError(f"inconsistent research algorithm counts for {ident}")
    expected = protocols if row.get("previous_run_id") else []
    if [c["protocol"] for c in row["changes"]] != expected:
        raise ValueError(f"incomplete research intervals for {ident}")
    for c in row["changes"]:
        if (c["matched"] != c["gains"] + c["losses"] + c["stable_yes"] + c["stable_no"]
                or c["gain_hosts"] > c["gains"] or c["loss_hosts"] > c["losses"]
                or c["provider_switches"] > c["matched"]):
            raise ValueError(f"inconsistent matched changes for {ident}")


def check_research(run, build, previous, row, csv_row):
    ident = run["run_id"]
    if row.get("previous_run_id") != previous or any(row.get(k) != run.get(k) for k in SCAN_FIELDS):
        raise ValueError(f"research run provenance mismatch for {ident}")
    orgs = run["organisations"]
    expected, both_hosts = comparison(orgs)
    sectors = {}
    for org in orgs:
        sectors.setdefault(org["sector"], []).append(org)
    groups = [{"id": k, "comparison": comparison(sectors[k])[0]} for k in sorted(sectors)]
    if row["comparison"] != expected or row["both_website_hosts"] != both_hosts or row["sectors"] != groups:
        raise ValueError(f"research outcomes differ from assessments for {ident}")
    check_services(row)
    if None in csv_row:
        raise ValueError(f"unexpected research CSV fields for {ident}")
    fields = dict(method_version="1", **build, **{k: run.get(k, "") for k in SCAN_FIELDS})
    for key, value in expected.items():
        if key in ("website", "mail"):
            fields.update({f"{key}_{state}": n for state, n in value.items()})
        else:
            fields[key] = value
    for key in RESEARCH_FIELDS:
        if csv_row[key] != csv_text(fields.get(key, "")):
            raise ValueError(f"research CSV mismatch for {ident} in {key}")


def csv_text(value):
    text = str(value)
    return "'" + text if re.match(r"^[\s\x00-\x1f\x7f-\x9f\ufeff]*[=+@-]", text) else text


def counts_valid(row, keys):
    return all(type(row.get(k)) is int and row[k] >= 0 for k in keys)


def mail_approvals(register, members, reviews):
    path = register / "evidence/mail-authorisations.csv"
    if not path.is_file():
        return []
    documented = {r["org_id"] for r in reviews if r["confidence"] == "documented"}
    identities = {o["id"]: o["register"]["identifier"] for o in members}
    with path.open(newline="", encoding="utf-8") as stream:
        approvals = list(csv.DictReader(stream))
    for row in approvals:
        if row["org_id"] not in documented or identities.get(row["org_id"]) != row["register_id"]:
            raise ValueError("paired coverage approval differs from register")
    return approvals


def authorised_services(study, approvals):
    """A dated approval must cover the entire run in UTC, including its last day."""
    if not approvals or not study.get("finished_at"):
        return {}
    try:
        start = datetime.strptime(study["run_id"], "%Y-%m-%dT%H%M%SZ").replace(tzinfo=timezone.utc)
        # Discard sub-second precision for Python 3.10. Run IDs have whole seconds.
        finish = datetime.fromisoformat(re.sub(r"\.\d+", "", study["finished_at"]).replace("Z", "+00:00"))
    except ValueError:
        return {}
    if (start.strftime("%Y-%m-%dT%H%M%SZ") != study["run_id"] or start.date().isoformat() != study["date"]
            or finish.tzinfo is None or finish < start):
        return {}
    end = finish.astimezone(timezone.utc).date()
    return {r["org_id"]: r["service_id"] for r in approvals
            if date.fromisoformat(r["valid_from"]) <= start.date() and end <= date.fromisoformat(r["valid_until"])}


def check_expanded_hosts(run, expanded):
    # Existing host names remain in scope. Conflicting observations can
    # change a known result to unknown, but cannot resolve an unknown.
    before, after = run["infrastructure"], expanded["infrastructure"]
    observed = expanded["observed"]
    if (len(after) != 2 or after[0] != before[0] or (not observed and after != before)):
        raise ValueError("paired coverage expanded infrastructure mismatch")
    old, new = before[1], after[1]
    fields = ("largest_host", "shared_hosts", "shared_organisations")
    if (new["protocol"] != "SMTP" or new["controlled_hosts"] is not None
            or not counts_valid(new, fields) or any(new[k] < old[k] for k in fields)
            or new["hosts"].keys() != old["hosts"].keys() or not counts_valid(new["hosts"], old["hosts"])):
        raise ValueError("paired coverage expanded SMTP mismatch")
    hosts = sum(new["hosts"].values())
    largest, shared, users = (new[k] for k in fields)
    in_scope = run["comparison"]["total"] - run["comparison"]["no_mail"] + observed
    if ((expanded["added"] and not hosts) or hosts < sum(old["hosts"].values())
            or new["hosts"]["unknown"] < old["hosts"]["unknown"]
            or not old["shared_hosts"] <= shared <= hosts or bool(hosts) != bool(largest)
            or largest > min(in_scope, old["largest_host"] + observed)
            or bool(shared) != (largest > 1) or bool(users) != bool(shared)
            or not (largest if shared else 0) <= users <= min(in_scope, largest * shared)):
        raise ValueError("paired coverage expanded SMTP counts inconsistent")


def check_expanded(run, expanded, doc, authorised, sector_ids):
    """Only previously unlisted mail can add outcomes. Existing pairs stay intact."""
    ident = run["run_id"]
    base = run["comparison"]
    causes = run.get("causes", {})
    labels = {"missing", "dns", "smtp", "ambiguous", "timeout", "mixed", "collector", "other"}
    if (not isinstance(causes, dict) or causes.keys() != labels or not counts_valid(causes, labels)
            or sum(causes.values()) != base["inconclusive"]):
        raise ValueError(f"paired coverage causes differ for {ident}")
    counts = ("authorised", "observed", "added", "services", "observed_services", "shared_pairs", "gap", "stretch_gap")
    c = expanded["comparison"]
    users = Counter(authorised.values())
    single = sum(n == 1 for n in users.values())
    if (expanded.get("run_id") != ident or not counts_valid(expanded, counts)
            or expanded["authorised"] != len(authorised) or expanded["services"] != len(users)
            or not expanded["added"] <= expanded["observed"] <= expanded["authorised"] <= doc["register"]["documented"]
            or expanded["services"] > expanded["authorised"]
            or expanded["observed_services"] > min(expanded["services"], expanded["observed"])
            or bool(expanded["observed_services"]) != bool(expanded["observed"])
            or not expanded["added"] - single <= expanded["shared_pairs"] <= min(expanded["added"], len(authorised) - single)
            or expanded["authorised"] != base["no_mail"] - c["no_mail"]
            or expanded["added"] != c["paired"] - base["paired"]
            or expanded["gap"] != max(0, doc["target"] - c["paired"])
            or expanded["stretch_gap"] != max(0, doc["stretch_target"] - c["paired"])):
        raise ValueError(f"paired coverage expansion mismatch for {ident}")
    if not authorised and any(expanded[k] != run[k] for k in ("comparison", "sectors", "infrastructure")):
        raise ValueError(f"paired coverage changed without authorisation for {ident}")
    check_expanded_hosts(run, expanded)

    by_sector = Counter(sector_ids[org_id] for org_id in authorised)
    totals = Counter()
    mail = Counter()
    website = Counter()
    outcomes = ("both", "website_only", "mail_only", "neither")
    fields = (*outcomes, "both_all_mail", "paired", "inconclusive")
    for old, new in zip(run["sectors"], expanded["sectors"], strict=True):
        a, b = old["comparison"], new["comparison"]
        # A new pair requires an independently verifiable same-run website.
        # This can demote an unverified result to unknown, never the reverse.
        if (old["id"] != new["id"] or a["total"] != b["total"]
                or a["no_mail"] - b["no_mail"] != by_sector[old["id"]]
                or not counts_valid(b["website"], a["website"]) or sum(b["website"].values()) != b["total"]
                or any(b["website"][k] > a["website"][k] for k in ("yes", "no"))
                or b["website"]["unknown"] - a["website"]["unknown"] > a["no_mail"] - b["no_mail"]
                or not counts_valid(b, (*fields, "total", "no_mail")) or any(b[k] < a[k] for k in fields)
                or not counts_valid(b["mail"], a["mail"]) or any(b["mail"][k] < a["mail"][k] for k in a["mail"])
                or b["both_all_mail"] > b["both"] or sum(b[k] for k in outcomes) != b["paired"]
                or b["paired"] + b["inconclusive"] != b["total"] - b["no_mail"]
                or sum(b["mail"].values()) != b["total"] - b["no_mail"]):
            raise ValueError(f"paired coverage expanded sector mismatch for {ident}")
        delta = {k: b[k] - a[k] for k in fields}
        if (delta["both"] + delta["mail_only"] > b["mail"]["yes"] - a["mail"]["yes"]
                or delta["website_only"] + delta["neither"] > b["mail"]["no"] - a["mail"]["no"]
                or b["both"] + b["website_only"] > b["website"]["yes"]
                or b["neither"] + b["mail_only"] > b["website"]["no"]
                or delta["both_all_mail"] > delta["both"]):
            raise ValueError(f"paired coverage impossible expanded outcomes for {ident}")
        totals.update({k: b[k] for k in (*fields, "total", "no_mail")})
        mail.update(b["mail"])
        website.update(b["website"])
    if (c["website"] != dict(website) or not counts_valid(c["website"], website) or not counts_valid(c, totals)
            or any(c[k] != n for k, n in totals.items()) or not counts_valid(c["mail"], mail)
            or not expanded["added"] <= sum(mail[k] - base["mail"][k] for k in ("yes", "no")) <= expanded["observed"]
            or c["mail"] != dict(mail)):
        raise ValueError(f"paired coverage expanded totals differ for {ident}")


def check_paired(site, build, research, register, members):
    """Reconcile supplementary reviews and paired exports only on releases carrying them."""
    page = site / "paired-coverage.html"
    report = site / "data/paired-coverage.json"
    table = site / "data/paired-coverage.csv"
    linked = 'href="paired-coverage.html"' in (site / "index.html").read_text(encoding="utf-8")
    if not linked and not any(p.exists() for p in (page, report, table)):
        return
    if not linked or research is None or not all(p.is_file() for p in (page, report, table)):
        raise ValueError("incomplete paired coverage publication")
    doc = json.loads(report.read_bytes())
    version = doc["schema_version"]
    if (type(version) is not int or version not in (1, 2) or doc["method_version"] != "1"
            or doc["build"] != build or doc["target"] != 300
            or version == 2 and (doc.get("stretch_target") != 340 or not isinstance(doc.get("expanded"), list)
                                 or len(doc["expanded"]) != len(doc["runs"]))):
        raise ValueError("paired coverage metadata mismatch")
    source = register / "evidence/mail.json"
    reviews = json.loads(source.read_bytes()) if source.is_file() else []
    for review in reviews:
        for key in ("service", "identity_source", "register_id"):
            if review.get(key) == "":
                del review[key]  # Optional empty values are omitted on export.
    summary = doc["register"]
    dates = [r["reviewed"] for r in reviews]
    services = Counter((r["category"], r["service"].lower()) for r in reviews
                       if r["confidence"] == "documented" and r.get("service"))
    published = {(s["category"], s["service"].lower()): s["organisations"] for s in summary["services"]}
    if (published != dict(services) or len(published) != len(summary["services"])
            or summary.get("oldest_review") != min(dates, default=None)
            or summary.get("newest_review") != max(dates, default=None)):
        raise ValueError("paired coverage service or review date mismatch")
    categories = ("in_scope", "reference_only", "missing", "documented", "unverified")
    total = len(members)
    unlisted = {o["id"] for o in members if not o.get("mail_domains")}
    reviewed = {r["org_id"] for r in reviews}
    if (doc["evidence"] != reviews or summary["total"] != total
            or len(reviewed) != len(reviews) or not reviewed <= unlisted or summary["missing"] != len(unlisted - reviewed)
            or sum(summary[k] for k in categories) != total or min(summary[k] for k in categories) < 0
            or summary["documented"] != sum(r["confidence"] == "documented" for r in reviews)
            or summary["documented"] + summary["unverified"] != len(reviews)):
        raise ValueError("paired coverage register or evidence mismatch")

    rows = [["schema_version", "method_version", "run_id", "date", *BUILD_FIELDS, "sector", "total",
             "website_conclusive", "mail_conclusive", "paired", "no_mail", "inconclusive", "target", "gap"]]
    if version == 2:
        rows[0].extend(["expanded_paired", "added", "expanded_gap", "stretch_gap"])
        approvals = mail_approvals(register, members, reviews)
        sector_ids = {o["id"]: o["sector"] for o in members}
    for i, (run, (study, _)) in enumerate(zip(doc["runs"], research, strict=True)):
        gaps = run["gaps"]
        if (any(run[k] != study[k] for k in ("run_id", "date", "comparison", "sectors"))
                or summary["in_scope"] != total - run["comparison"]["no_mail"]
                or sum(gaps[k] for k in ("website_only_unknown", "mail_only_unknown", "both_unknown"))
                != run["comparison"]["inconclusive"]):
            raise ValueError(f"paired coverage outcomes differ for {run['run_id']}")
        for dep, service in zip(run["infrastructure"], study["services"], strict=True):
            if (dep["protocol"], dep["hosts"], dep["shared_hosts"]) != (
                    service["protocol"], service["hosts"], service["shared"]):
                raise ValueError(f"paired coverage host counts differ for {run['run_id']}")
        if version == 2:
            expanded = doc["expanded"][i]
            check_expanded(run, expanded, doc, authorised_services(study, approvals), sector_ids)
            pairs = {s["id"]: s["comparison"]["paired"] for s in expanded["sectors"]}
            pairs["all"] = expanded["comparison"]["paired"]
        for group in [dict(id="all", comparison=run["comparison"]), *run["sectors"]]:
            c = group["comparison"]
            goal = [doc["target"], max(0, doc["target"] - c["paired"])] if group["id"] == "all" else ["", ""]
            values = [version, "1", run["run_id"], run["date"], *(build.get(k, "") for k in BUILD_FIELDS),
                      group["id"], c["total"], c["website"]["yes"] + c["website"]["no"],
                      c["mail"]["yes"] + c["mail"]["no"], c["paired"], c["no_mail"], c["inconclusive"], *goal]
            if version == 2:
                n = pairs[group["id"]]
                goals = [expanded["gap"], expanded["stretch_gap"]] if group["id"] == "all" else ["", ""]
                values.extend([n, n - c["paired"], *goals])
            rows.append([csv_text(v) for v in values])
    with table.open(newline="", encoding="utf-8") as stream:
        if list(csv.reader(stream)) != rows:
            raise ValueError("paired coverage CSV mismatch")


def check_index(site, run_ids, register, inventory):
    """Reconcile the public time series against individual assessments and visits."""
    data = site / "data"
    build = json.loads((data / "build.json").read_bytes())
    research = research_rows(site, build, run_ids)
    path = data / "index.json"
    # The publisher can still rebuild releases from before the index existed.
    if not path.exists() and build.get("release", "").startswith("v0."):
        return
    index = json.loads(path.read_bytes())
    directory = json.loads((data / "directory.json").read_bytes())
    for doc in (index, directory):
        if doc["schema_version"] != 1 or any(doc.get(k) != v for k, v in build.items()):
            raise ValueError("index schema or build provenance mismatch")
    if [r["run_id"] for r in index["runs"]] != run_ids:
        raise ValueError("index history differs from published runs")

    assessed = {s["id"] for s in directory["sectors"] if s["assessed"]}
    sample = {(e["id"], e["source"]) for e in directory["entries"]}
    other = {e["sector"] for e in directory["entries"]}
    if (len(sample) != len(directory["entries"]) or assessed & other or
            index["assessment_sectors"] != len(assessed) or index["website_sectors"] != len(other)):
        raise ValueError("inconsistent index populations")
    for sector in directory["sectors"]:
        if [r["run_id"] for r in sector["history"]] != run_ids:
            raise ValueError("sector history differs from published runs")

    for i, row in enumerate(index["runs"]):
        run = json.loads((data / "runs" / (row["run_id"] + ".json")).read_bytes())
        if research is not None:
            check_research(run, build, run_ids[i - 1] if i else None, *research[i])
        if "visits_collected" in row and row["visits_collected"] is not bool(run.get("website_visits")):
            raise ValueError("index totals misstate visit collection")
        orgs = run["organisations"]
        exact = sum(o["level"] is not None and not o["at_least"] for o in orgs)
        minimum = sum(o["at_least"] for o in orgs)
        unknown = sum(o["level"] is None for o in orgs)
        confirmed = sum((o["level"] or 0) >= 2 for o in orgs)
        counts = Counter()
        observed = {(v["id"], v["url"]): v for v in run.get("website_visits", [])}
        by_sector = {}
        for entry in directory["entries"]:
            visit = observed.get((entry["id"], entry["source"]))
            status = visit_status(visit)
            record = entry["history"][i]
            if (record["run_id"] != row["run_id"] or record["visit"] != visit or record["status"] != status):
                raise ValueError(f"incorrect visit history for {entry['id']}")
            by_sector.setdefault(entry["sector"], Counter())[status] += 1
        for sector in directory["sectors"]:
            history = sector["history"][i]
            if sector["assessed"]:
                members = [o for o in orgs if o["sector"] == sector["id"]]
                levels = [sum(o["level"] == n for o in members) for n in (0, 1, 2, 3, 4, None)]
                bounds = [sum(o["at_least"] and o["level"] == n for o in members) for n in range(5)]
                if history["level_counts"] != levels or history["level_at_least_counts"] != bounds:
                    raise ValueError(f"sector counts differ for {sector['id']} in {row['run_id']}")
            else:
                outcomes = by_sector.get(sector["id"], Counter())
                expected_counts = {k: outcomes[k] for k in ("hybrid", "non_hybrid", "unknown", "missing")}
                if history["visit_counts"] != expected_counts:
                    raise ValueError(f"incorrect visit counts for {sector['id']}")
                counts.update(outcomes)
        visits = sum((v["id"], v["url"]) in sample for v in run.get("website_visits", []))
        expected = dict(organisations=len(orgs), exact=exact, minimum=minimum, unknown=unknown,
                        level_2_or_higher=confirmed, sample=len(sample), visits=visits,
                        hybrid=counts["hybrid"], other=counts["non_hybrid"],
                        inconclusive=counts["unknown"], date=run["date"])
        # Releases before this field did not separate organisations added later.
        if "not_scanned" in row:
            expected["not_scanned"] = sum(o.get("no_address_records", False) for o in orgs)
        if (any(row[k] != v for k, v in expected.items()) or exact + minimum + unknown != len(orgs)
                or visits + counts["missing"] != len(sample) or sum(counts.values()) != len(sample)):
            raise ValueError(f"index totals differ from observations for {row['run_id']}")

    check_paired(site, build, research, register, inventory)
    check_pages(site, directory["entries"])


def check(raw, site, empty=False, register=Path("data/organisations")):
    if empty:
        if raw.exists() and any(raw.rglob("*")):
            raise ValueError("expected an absent or empty raw tree")
    elif not raw.is_dir():
        raise ValueError(f"missing raw directory: {raw}")

    expected = []
    members = []
    for path in register.glob("*.json"):
        sector = json.loads(path.read_bytes())
        members.extend(dict(o, sector=sector["sector"]) for o in sector["organisations"])
    organisations = Counter(org["id"] for org in members)
    if not organisations:
        raise ValueError(f"missing or empty assessment register: {register}")
    paired = set()
    for meta in raw.rglob("*.run.json"):
        base = meta.name.removesuffix(".run.json")
        metadata = json.loads(meta.read_bytes())
        if metadata["run_id"] != base:
            raise ValueError(f"metadata identity differs from {meta}")
        records = [meta.with_name(base + ext) for ext in (".jsonl", ".jsonl.gz")]
        present = [p for p in records if p.is_file()]
        if len(present) != 1:
            raise ValueError(f"{meta} requires one observation file")
        expected.append(base)
        paired.update(present)
        check_export(present[0], metadata, base, site / "data/runs" / (base + ".json"), organisations)
    observations = set(raw.rglob("*.jsonl")) | set(raw.rglob("*.jsonl.gz"))
    if paired != observations:
        raise ValueError(f"unpaired observations: {observations - paired}")

    exported = [row["run_id"] for row in json.loads((site / "data/history.json").read_bytes())]
    files = [p.stem for p in (site / "data/runs").glob("*.json")]
    if Counter(expected) != Counter(exported) or Counter(expected) != Counter(files):
        raise ValueError(f"expected {sorted(expected)}, history {sorted(exported)}, files {sorted(files)}")
    if exported:
        latest = site / "data/latest.json"
        summary = site / "data/runs" / (exported[-1] + ".json")
        if json.loads(latest.read_bytes()) != json.loads(summary.read_bytes()):
            raise ValueError(f"{latest}: differs from {summary}")
    check_index(site, exported, register, members)
    print(f"Verified candidate output for {len(expected)} stored runs")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("raw", type=Path)
    parser.add_argument("site", type=Path)
    parser.add_argument("--empty", action="store_true", help="no scan-results branch exists")
    parser.add_argument("--register", type=Path, default=Path("data/organisations"))
    args = parser.parse_args()
    check(args.raw, args.site, args.empty, args.register)
