#!/usr/bin/env bash
set -euo pipefail
check=$(cd -- "$(dirname -- "$0")" && pwd)/check-raw-append.py
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q -b scan-results "$tmp"
cd "$tmp"
git config user.name Test
git config user.email test@example.invalid
mkdir -p data/raw/2026
first=data/raw/2026/2026-12-01T000000Z
second=data/raw/2026/2026-12-02T000000Z
check_pair() { python3 "$check"; }
reject() { if check_pair; then echo 'Accepted invalid raw append' >&2; exit 1; fi; }
touch "$first.run.json" "$first.jsonl.gz"
git add .
check_pair # unborn branch
git commit -qm first
touch "$second.run.json"
git add .
reject # incomplete pair
touch "$second.jsonl.gz"
git add .
check_pair
echo changed > "$first.run.json"
git add .
reject # editing an earlier observation while adding a new run
git restore --source=HEAD --staged --worktree "$first.run.json"
git rm -q "$first.jsonl.gz"
reject
git restore --source=HEAD --staged --worktree "$first.jsonl.gz"
git update-index --chmod=+x "$second.run.json"
reject
git update-index --chmod=-x "$second.run.json"
check_pair
git reset -q
touch "$second.jsonl"
git add "$second.jsonl"
git commit -qm 'Existing legacy observation'
git add "$second.jsonl.gz" "$second.run.json"
reject
echo 'Raw-history staged append policy passed.'
