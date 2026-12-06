#!/usr/bin/env bash
# Exercise the same candidate checks, append and raw snapshot used by Actions.
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
fixture=$PWD/cmd/pqtracker/testdata/raw/2026
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TAG=v1.0.0 REVISION=1111111111111111111111111111111111111111
export INVENTORY=2222222222222222222222222222222222222222
export GITHUB_OUTPUT="$tmp/output"
go build -o "$tmp/pqtracker" ./cmd/pqtracker
git init -q --bare -b main "$tmp/origin.git"
git init -q -b main "$tmp/seed"
cd "$tmp/seed"
git -c user.name=Test -c user.email=test@example.invalid commit -qm main --allow-empty
git push -q "$tmp/origin.git" main

fresh() {
  git clone -q "$tmp/origin.git" "$tmp/$1"
  cd "$tmp/$1"
  : > "$GITHUB_OUTPUT"
}

candidate="$tmp/candidate"
run=2026-12-01T030000Z
mkdir -p "$candidate/2026"
meta="$candidate/2026/$run.run.json"
records="$candidate/2026/$run.jsonl.gz"
python3 - "$fixture/$run.run.json" "$meta" <<'PY'
import json, os, sys
from pathlib import Path
data = json.loads(Path(sys.argv[1]).read_bytes())
data.update(scanner_version=os.environ["TAG"] + "+" + os.environ["REVISION"],
            org_list_commit=os.environ["INVENTORY"])
Path(sys.argv[2]).write_text(json.dumps(data), encoding="utf-8")
PY
gzip -c "$fixture/$run.jsonl" > "$records"

fresh empty
bash "$here/snapshot-raw.sh" ''
test ! -s "$GITHUB_OUTPUT"
if bash "$here/snapshot-raw.sh" "$REVISION"; then exit 1; fi

# Full collection handoff, then retry with the same immutable artifact.
"$tmp/pqtracker" validate-run "$(python3 "$here/raw-candidate.py" "$candidate" "$TAG" "$REVISION" "$INVENTORY")"
fresh writer
bash "$here/append-run.sh" "$candidate"
raw=$(git --git-dir="$tmp/origin.git" rev-parse refs/heads/scan-results)
grep -Fx "raw_revision=$raw" "$GITHUB_OUTPUT"
fresh retry
bash "$here/append-run.sh" "$candidate"
grep -Fx "raw_revision=$raw" "$GITHUB_OUTPUT"

# If a newer run is saved before publication, the refresh includes both.
next=2026-12-02T030000Z
mkdir -p "$tmp/next/2026"
sed 's/2026-12-01/2026-12-02/g' "$meta" > "$tmp/next/2026/$next.run.json"
sed 's/2026-12-01/2026-12-02/g' "$fixture/$run.jsonl" | gzip > "$tmp/next/2026/$next.jsonl.gz"
"$tmp/pqtracker" validate-run "$(python3 "$here/raw-candidate.py" "$tmp/next" "$TAG" "$REVISION" "$INVENTORY")"
fresh second
bash "$here/append-run.sh" "$tmp/next"
latest=$(git --git-dir="$tmp/origin.git" rev-parse refs/heads/scan-results)
test "$(git --git-dir="$tmp/origin.git" rev-parse "$latest^")" = "$raw"

fresh refresh
bash "$here/snapshot-raw.sh" "$raw"
grep -Fx "raw_revision=$latest" "$GITHUB_OUTPUT"
cmp "$meta" "raw/data/raw/2026/$run.run.json"
cmp "$records" "raw/data/raw/2026/$run.jsonl.gz"
cmp "$tmp/next/2026/$next.jsonl.gz" "raw/data/raw/2026/$next.jsonl.gz"

# An unrelated commit cannot fulfil the refresh request.
fresh unrelated
if bash "$here/snapshot-raw.sh" "$(git rev-parse HEAD)"; then exit 1; fi
test ! -d raw

# Refuse a revision mismatch, an unexpected third file, and an attempt to
# replace an observation. The previously accepted pair remains readable.
fresh bad
if INVENTORY=$REVISION bash "$here/append-run.sh" "$candidate"; then exit 1; fi
touch "$candidate/extra"
if bash "$here/append-run.sh" "$candidate"; then exit 1; fi
rm "$candidate/extra"
printf 'invalid' > "$records"
if "$tmp/pqtracker" validate-run "$meta"; then exit 1; fi
if bash "$here/append-run.sh" "$candidate"; then exit 1; fi
test "$(git --git-dir="$tmp/origin.git" rev-parse refs/heads/scan-results)" = "$latest"
"$tmp/pqtracker" validate-run "$tmp/refresh/raw/data/raw/2026/$run.run.json"
echo "Raw artifact validation, append, retry and refresh fixtures passed."
