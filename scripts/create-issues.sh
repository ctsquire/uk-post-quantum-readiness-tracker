#!/usr/bin/env bash
# Creates one GitHub issue per file in docs/backlog, using the GitHub CLI.
# Usage: scripts/create-issues.sh [owner/repo]
# Each file starts with "# Title", then "labels: a, b", then the body.
set -euo pipefail
repo="${1:-ctsquire/uk-post-quantum-readiness-tracker}"
dir="$(cd "$(dirname "$0")/.." && pwd)/docs/backlog"

for f in "$dir"/[0-9]*.md; do
  title="$(head -n1 "$f" | sed 's/^# //')"
  labels="$(sed -n '2s/^labels: //p' "$f" | tr -d ' ')"
  IFS=',' read -ra arr <<< "$labels"
  for l in "${arr[@]}"; do
    l="$(echo "$l" | xargs)"
    gh label create "$l" --repo "$repo" >/dev/null 2>&1 || true
  done
  body="$(tail -n +4 "$f")"
  if gh issue list --repo "$repo" --state all --search "\"$title\" in:title" --json title -q '.[].title' | grep -Fxq "$title"; then
    echo "exists: $title"
    continue
  fi
  gh issue create --repo "$repo" --title "$title" --label "$labels" --body "$body"
done
