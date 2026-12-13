"""Decide whether an enrolment merge may be released and promoted without review.

The weekly enrolment refresh merges itself (see .github/workflows/enrolment.yml).
The scanner embeds the enrolled list, so the change reaches the daily scan only
after a release is promoted. That release is made automatically only when,
compared with the active production revision, every changed file is data that
is not compiled code: the generated enrolment files, register inputs that
production already reads from main, and documentation. Any other change on
main (code, workflows, scripts, embedded coverage data) needs the maintainer's
own release.

    git diff --name-only ACTIVE CANDIDATE | python3 -B -m scripts.auto_release scope
    gh release list ... | python3 -B -m scripts.auto_release next
"""

import argparse
import re
import sys

# Exact files, and folders whose whole contents qualify.
ALLOWED_FILES = {
    "internal/dashboard/enrolled.json",
    "data/enrolment/summary.json",
    "data/enrolment/opt-out.txt",
    "README.md",
}
ALLOWED_FOLDERS = (
    "data/organisations/",  # register snapshot is read from main by each scan
    "data/daily/",          # membership lists are read from main
    "docs/",
    "research/",
)
STABLE = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")


def outside_scope(paths):
    """Return the changed paths an automatic release may not include."""
    out = set()
    for p in paths:
        p = p.strip()
        if not p:
            continue
        parts = p.split("/")
        if ".." in parts or "" in parts or p.endswith(".go"):
            out.add(p)
        elif p not in ALLOWED_FILES and not p.startswith(ALLOWED_FOLDERS):
            out.add(p)
    return sorted(out)


def next_version(tags):
    """Return the next patch version after the highest stable vX.Y.Z tag."""
    versions = [tuple(map(int, m.groups())) for t in tags if (m := STABLE.fullmatch(t.strip()))]
    if not versions:
        raise SystemExit("no stable vX.Y.Z release to follow")
    major, minor, patch = max(versions)
    return f"v{major}.{minor}.{patch + 1}"


def main(argv=None, stdin=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("command", choices=("scope", "next"))
    args = parser.parse_args(argv)
    lines = (stdin or sys.stdin).read().splitlines()
    if args.command == "next":
        print(next_version(lines))
        return 0
    if not any(line.strip() for line in lines):
        print("No changes since the active release.", file=sys.stderr)
        return 1
    extra = outside_scope(lines)
    if extra:
        print("Changes on main outside enrolment data need a maintainer release:", file=sys.stderr)
        for p in extra[:50]:
            print(f"  {p}", file=sys.stderr)
        if len(extra) > 50:
            print(f"  ... and {len(extra) - 50} more", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
