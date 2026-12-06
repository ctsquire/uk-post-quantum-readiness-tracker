"""Validate the exact staged raw-history tree before the writer commits it."""
import re
import subprocess
import sys


def git(*args):
    return subprocess.check_output(["git", *args])


# --cached also works on an unborn branch. --no-renames exposes both sides
# of a rename. NUL delimiters keep unusual filenames from hiding changes.
diff = git("diff", "--cached", "--raw", "--no-renames", "-z", "--no-abbrev").split(b"\0")
if len(diff) != 5:
    sys.exit("Expected exactly one new metadata and compressed observation pair")

bases = set()
suffixes = set()
for entry, path in zip(diff[::2], diff[1::2]):
    if not entry.startswith(b":000000 100644 ") or not entry.endswith(b" A"):
        sys.exit("Raw history accepts only new regular files")
    match = re.fullmatch(rb"(data/raw/(\d{4})/\2-\d{2}-\d{2}T\d{6}Z)\.(run\.json|jsonl\.gz)", path)
    if not match:
        sys.exit("Unexpected raw-history path")
    bases.add(match[1])
    suffixes.add(match[3])
if len(bases) != 1 or suffixes != {b"run.json", b"jsonl.gz"}:
    sys.exit("Raw metadata and observations must share one new run ID")
legacy_path = bases.pop().decode("ascii") + ".jsonl"
if git("ls-files", "--", legacy_path):
    sys.exit("A legacy observation already uses this run ID")
