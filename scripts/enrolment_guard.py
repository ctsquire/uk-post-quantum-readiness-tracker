"""Stop an automatic enrolment refresh that removes or changes too many websites.

The weekly refresh merges itself when CI passes. A broken upstream source
(an empty SPARQL result, a renamed property, a register returning errors as
data) could otherwise drop hundreds of verified websites in one merge. This
guard compares the committed list with the refreshed one and fails when the
number of removed or changed entries is above the allowance. Additions are
reported but not limited: every added entry already needs a public source
that links the member's own identifier to the website (see enrol_websites).

    python3 -B -m scripts.enrolment_guard OLD.json NEW.json [--report report.md]

The allowance is the larger of --min-allowance entries and --max-fraction of
the committed entries. A failure leaves the committed list in place; the
workflow then opens or updates one tracking issue for the maintainer.
"""

import argparse
import json
from pathlib import Path
import sys

MAX_FRACTION = 0.10
MIN_ALLOWANCE = 25


def _index(entries, label):
    if not isinstance(entries, list):
        raise SystemExit(f"{label}: expected a JSON list of entries")
    out = {}
    for e in entries:
        if not isinstance(e, dict) or not e.get("sector") or not e.get("key") or not e.get("source"):
            raise SystemExit(f"{label}: entry without sector, key or source: {e!r}")
        k = (e["sector"], e["key"])
        if k in out:
            raise SystemExit(f"{label}: duplicate entry {k[0]} {k[1]}")
        out[k] = e
    return out


def compare(old, new):
    """Return (added, removed, changed) lists of (sector, key) pairs, sorted."""
    a, b = _index(old, "committed list"), _index(new, "refreshed list")
    added = sorted(b.keys() - a.keys())
    removed = sorted(a.keys() - b.keys())
    changed = sorted(k for k in a.keys() & b.keys() if a[k]["source"] != b[k]["source"])
    return added, removed, changed


def allowance(old_count, max_fraction=MAX_FRACTION, min_allowance=MIN_ALLOWANCE):
    return max(min_allowance, int(old_count * max_fraction))


def report(old, new, added, removed, changed, limit):
    a, b = _index(old, "committed list"), _index(new, "refreshed list")
    lines = [f"{len(old):,} committed entries, {len(new):,} refreshed: "
             f"{len(added):,} added, {len(removed):,} removed, {len(changed):,} with a new website. "
             f"Removals and changes allowed without review: {limit:,}.", ""]

    def section(title, keys, fmt):
        if not keys:
            return
        lines.append(f"<details><summary>{title} ({len(keys):,})</summary>\n")
        lines.extend(fmt(k) for k in keys[:500])
        if len(keys) > 500:
            lines.append(f"- … and {len(keys) - 500:,} more")
        lines.append("\n</details>\n")

    section("Added", added, lambda k: f"- `{k[0]}` `{k[1]}` {b[k]['source']}")
    section("Removed", removed, lambda k: f"- `{k[0]}` `{k[1]}` {a[k]['source']}")
    section("New website", changed, lambda k: f"- `{k[0]}` `{k[1]}` {a[k]['source']} → {b[k]['source']}")
    return "\n".join(lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("old", type=Path, help="committed enrolled.json")
    parser.add_argument("new", type=Path, help="refreshed enrolled.json")
    parser.add_argument("--report", type=Path, help="write a Markdown change report here")
    parser.add_argument("--github-output", type=Path, help="append a step output if the change limit is exceeded")
    parser.add_argument("--max-fraction", type=float, default=MAX_FRACTION)
    parser.add_argument("--min-allowance", type=int, default=MIN_ALLOWANCE)
    args = parser.parse_args(argv)
    if not 0 <= args.max_fraction <= 1 or args.min_allowance < 0:
        raise SystemExit("--max-fraction must be within 0..1 and --min-allowance non-negative")
    old = json.loads(args.old.read_bytes())
    new = json.loads(args.new.read_bytes())
    added, removed, changed = compare(old, new)
    limit = allowance(len(old), args.max_fraction, args.min_allowance)
    text = report(old, new, added, removed, changed, limit)
    if args.report:
        args.report.write_text(text + "\n", encoding="utf8", newline="\n")
    print(text.splitlines()[0])
    if len(removed) + len(changed) > limit:
        if args.github_output:
            with args.github_output.open("a", encoding="utf8", newline="\n") as output:
                print("limit_exceeded=true", file=output)
        print(f"Refusing an automatic merge: {len(removed) + len(changed):,} removed or changed "
              f"entries exceed the allowance of {limit:,}.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
