"""One reviewed inventory bridge for the January 2027 customer transfer.

The collector still uses current main. Only old release *publication* uses
the previous compatible inventory to avoid publishing a mismatched data set.
No raw record is converted, and unexpected identity changes fail closed.
"""
import argparse
import html
import json
from pathlib import Path
import re
import subprocess

from scripts.matched import git, register

BEFORE_TRANSFER = "80c7038af55c2c365ac30a684fc9c282a389110b"
OLD_ID = "co-operative-bank"
NEW_ID = "coventry-building-society"
OLD = ("banks-and-building-societies", "FRN 121885")
NEW = ("banks-and-building-societies", "FRN 150892")
SOURCE = "https://www.co-operativebank.co.uk/coventry-transfer/"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def ancestry(repo, parent, child):
    return subprocess.run(["git", "merge-base", "--is-ancestor", parent, child],
                          cwd=repo, check=False).returncode == 0


def banks(repo, revision):
    path = "data/organisations/banks-and-building-societies.json"
    return {o["id"]: o for o in json.loads(git(repo, "show", f"{revision}:{path}"))["organisations"]}


def transfer_matches(repo, revision, prior):
    old, new = banks(repo, prior), banks(repo, revision)
    require(OLD_ID in old and OLD_ID not in new and NEW_ID in old and NEW_ID in new,
            "unexpected transfer identity")
    require(old[OLD_ID]["register"]["identifier"] == OLD[1] and
            new[NEW_ID]["register"]["identifier"] == NEW[1], "unexpected transfer identifier")
    prior_hosts = {e["host"]: e for e in old[OLD_ID]["endpoints"]}
    login_sources = {
        "bank.co-operativebank.co.uk": "https://www.co-operativebank.co.uk/help-and-support/ways-to-bank/online-banking/",
        "bank.smile.co.uk": "https://www.smile.co.uk/",
    }
    expected = set(login_sources)
    require(set(prior_hosts) == expected | {"www.co-operativebank.co.uk"} and
            all(prior_hosts[h]["role"] == "login" for h in expected),
            "unexpected pre-transfer service inventory")
    current_hosts = {e["host"]: e for e in new[NEW_ID]["endpoints"]}
    original = {e["host"]: e for e in old[NEW_ID]["endpoints"]}
    require(set(original) == {"www.coventrybuildingsociety.co.uk", "secure.coventrybuildingsociety.co.uk"}
            and set(current_hosts) == set(original) | expected and
            all(current_hosts[h] == original[h] for h in original),
            "unexpected change to Coventry's existing endpoints")
    for host, source in login_sources.items():
        e = current_hosts.get(host, {})
        require(e.get("role") == "login" and e.get("source") == source and SOURCE in e.get("note", "") and
                all(not e.get(field) for field in ("shared", "operator", "operator_source", "own_operator_source")),
                f"unreviewed transfer assignment: {host}")
    require("https://www.co-operativebank.co.uk/" in new[NEW_ID].get("notes", "") and
            SOURCE in new[NEW_ID]["notes"], "missing branded website or source")
    require(not any(e["host"] in expected for key, org in new.items() if key != NEW_ID
                    for e in org["endpoints"]), "duplicated transferred endpoint")


def select(repo, release, current, prior=BEFORE_TRANSFER):
    released, selected = register(repo, release), register(repo, current)
    changed = {key for key in released.keys() & selected.keys()
               if released[key] != selected[key]}
    require(not changed, f"changed released identities: {sorted(changed)}")
    missing = released.keys() - selected.keys()
    if not missing:
        return current
    require(missing == {OLD_ID} and released[OLD_ID] == OLD and selected.get(NEW_ID) == NEW,
            f"unexpected missing released identity: {sorted(missing)}")
    require(ancestry(repo, prior, current), "pre-transfer revision is outside current history")
    previous = register(repo, prior)
    require(released.items() <= previous.items(), "pre-transfer snapshot is incompatible with this release")
    # Compare against the entire prior inventory, not just an older release's
    # subset: an unrelated removal, re-identification or addition must not
    # be hidden by this narrowly approved fallback.
    require(previous.get(OLD_ID) == OLD and selected == {k: v for k, v in previous.items() if k != OLD_ID},
            "unexpected unrelated identity change since pre-transfer snapshot")
    transfer_matches(repo, current, prior)
    return prior


def notice(site, current, selected):
    path = site / "data/inventory-transition.json"
    require(not path.exists(), "unexpected previous inventory notice")
    if current == selected:
        return
    require(selected == BEFORE_TRANSFER and re.fullmatch(r"[0-9a-f]{40}", current),
            "unexpected inventory transition")
    build = json.loads((site / "data/build.json").read_bytes())
    require(build["org_list_commit"] == selected, "transition provenance mismatch")
    message = ("This publication uses the last verified pre-transfer assessment register while the "
               "current register awaits a compatible release. The Co-operative Bank and smile "
               "transferred their customer business to Coventry Building Society on 1 January 2027. "
               "The Co-operative Bank row belongs to that earlier register, not an independent "
               "current provider. Recent observations under Coventry are not reassigned to the old "
               "firm and may not be scored by this release. Missing observations remain unknown.")
    metadata = {
        "schema_version": 1, "reason": "reviewed-customer-provider-transfer",
        "effective_from": "2027-01-01", "retired_id": OLD_ID,
        "retired_register_id": OLD[1], "successor_id": NEW_ID,
        "successor_register_id": NEW[1], "source": SOURCE,
        "assessment_register": selected, "current_register": current,
        "notice": message,
    }
    banner = (
        '<aside role="note" id="inventory-transition" style="padding:1rem;'
        'background:#fff3cd;color:#252525;border:2px solid #8d6800">'
        '<strong>Earlier assessment register: customer transfer</strong><p>'
        + html.escape(message) + ' <a style="color:#154c79" href="' + SOURCE
        + '">Official transfer notice</a>.</p></aside>'
    )
    pages = sorted(site.rglob("*.html"))
    require(pages, "missing generated pages")
    for page in pages:
        contents = page.read_text(encoding="utf8")
        require(contents.count('id="inventory-transition"') == 0, "unexpected existing banner")
        # Exact match avoids modifying scripts, head elements or unrelated text.
        contents, count = re.subn(r"<body(?:\s[^>]*)?>", lambda m: m.group(0) + banner,
                                  contents, count=1, flags=re.I)
        require(count == 1, f"no body in generated page {page.name}")
        page.write_text(contents, encoding="utf8", newline="\n")
    path.write_text(json.dumps(metadata, indent=2) + "\n", encoding="utf8", newline="\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    choose = sub.add_parser("select")
    choose.add_argument("release")
    choose.add_argument("current")
    warn = sub.add_parser("notice")
    warn.add_argument("site", type=Path)
    warn.add_argument("current")
    warn.add_argument("selected")
    args = parser.parse_args()
    if args.command == "select":
        print(select(Path("."), args.release, args.current))
    else:
        notice(args.site, args.current, args.selected)


if __name__ == "__main__":
    main()
